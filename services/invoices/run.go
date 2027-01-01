// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package invoices

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
)

// Run is the invoice a subscription's run makes: which subscription, and
// what it bills for, which titles the invoice; the run's day, and its month
// as the customer reads it, which the email's subject names; how long the
// invoice gives to pay it; its lines, their words filled in for the run; and
// whether it is sent as it is made.
//
// It is also the invoice a quote's approval makes, for a part of what the
// quote bills: Quote, QuoteNumber and Part name the quote and the part
// (models.QuotePart…) in place of the subscription and the day, and with no
// month the email's subject is an invoice's own. A run that bills a quote's
// one-time part with the subscription's names both.
type Run struct {
	Subscription uint64
	Name         string
	On           string
	Month        string
	TermsDays    int
	Lines        []models.InvoiceLine
	// Note is the subscription's note to the customer, printed under the
	// invoice's lines.
	Note        string
	Send        bool
	Quote       uint64
	QuoteNumber string
	Part        string
}

// MakeRun makes, through tx, the draft invoice a subscription's run makes
// for c: issued today, where the business is, whatever day the run was for,
// so that a run caught up after a day the server was down is due as long
// after it is made as any; taxed by c's rates today; and kept with the run
// that made it, which can make no other. Sent by itself, it is also
// scheduled to be sent now, in the same transaction, so that the run and its
// send are made together or not at all, and the scheduled sends send it
// (SendDue): numbered, worked out again and emailed to every address c's
// invoices go to, or kept with why it could not be.
func (s *Service) MakeRun(ctx context.Context, tx *gorm.DB, c models.Customer, run Run) (*models.Invoice, error) {
	now := s.now()
	inv, d, worked, err := s.runDraft(ctx, c, run, now.In(s.zone()), now)
	if err != nil {
		return nil, err
	}
	if err := tx.WithContext(ctx).Create(&inv).Error; err != nil {
		return nil, fmt.Errorf("make the run's invoice: %w", err)
	}
	if _, err := writeParts(ctx, tx, inv, d, worked, &c); err != nil {
		return nil, err
	}
	ds := details(inv)
	if run.Quote != 0 {
		ds["quote"] = run.QuoteNumber
	}
	if run.Subscription != 0 {
		ds["subscription"], ds["run_on"] = run.Name, run.On
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: audit.System, Action: ActionDraftMade, Details: ds, About: audit.Invoice(inv.ID, c.ID),
	}); err != nil {
		return nil, err
	}
	if run.Send {
		if err := s.scheduleRun(ctx, tx, inv, c, run, now); err != nil {
			return nil, err
		}
	}
	return &inv, nil
}

// RunSheet is the invoice a run would make, as WorkRun works it out: the
// invoice, its lines in their order, and what they come to, the tax with
// them.
type RunSheet struct {
	Invoice models.Invoice
	Lines   []models.InvoiceLine
	Worked  Worked
}

// WorkRun is the invoice run would make for c, worked out as MakeRun works
// it out but neither kept nor numbered: issued on the day it will be made,
// which is its own day or, for a run the worker has yet to catch up, today,
// and taxed by c's rates then. Its ID is 0.
func (s *Service) WorkRun(ctx context.Context, c models.Customer, run Run) (RunSheet, error) {
	inv, d, worked, err := s.runDraft(ctx, c, run, s.runMade(run.On), s.now())
	if err != nil {
		return RunSheet{}, err
	}
	lines := make([]models.InvoiceLine, 0, len(d.lines))
	for _, l := range d.lines {
		lines = append(lines, l.InvoiceLine)
	}
	return RunSheet{Invoice: inv, Lines: lines, Worked: worked}, nil
}

// runMade is the day a run on the day on is made, where the business is:
// that day, or today for a day gone by, which the worker catches up as soon
// as it looks.
func (s *Service) runMade(on string) time.Time {
	today := s.midnight()
	d, err := time.ParseInLocation(time.DateOnly, on, today.Location())
	if err != nil || d.Before(today) {
		return today
	}
	return d
}

// runDraft is the draft invoice run makes for c, made at now and issued on
// the day issued, where the business is: titled by what the run bills for,
// due by its terms from that day, going to every address c's invoices go to,
// and kept with the run that made it, its lines worked out by c's rates on
// that day. Nothing is kept: the draft is returned with its lines, worked.
func (s *Service) runDraft(ctx context.Context, c models.Customer, run Run, issued, now time.Time,
) (models.Invoice, draft, Worked, error) {
	d := draft{invoice: models.Invoice{
		CustomerID: c.ID, Status: models.InvoiceDraft, Title: run.Name, IssuedOn: issued.Format(time.DateOnly),
		TermsDays: run.TermsDays, DueOn: issued.AddDate(0, 0, run.TermsDays).Format(time.DateOnly),
		Currency: c.Currency, SendTo: invoicedTo(c), Note: run.Note, CreatedBy: audit.System.Name,
		CreatedAt: now, UpdatedAt: now, SubscriptionID: &run.Subscription, RunOn: &run.On,
	}}
	if run.Quote != 0 {
		d.invoice.QuoteID, d.invoice.QuotePart = &run.Quote, run.Part
	}
	if run.Subscription == 0 {
		d.invoice.SubscriptionID, d.invoice.RunOn = nil, nil
	}
	for _, l := range run.Lines {
		l.ID, l.InvoiceID = 0, 0
		d.lines = append(d.lines, line{InvoiceLine: l})
	}
	worked, err := s.work(ctx, &c, d.invoice.IssuedOn, d.lines)
	if err != nil {
		return models.Invoice{}, draft{}, Worked{}, err
	}
	inv := d.invoice
	totals(&inv, worked)
	return inv, d, worked, nil
}

// invoicedTo is every address c's invoices go to, which is never none for a
// customer kept as the customers service keeps them; their email, should it
// be.
func invoicedTo(c models.Customer) []string {
	to := append([]string{}, c.SendTo...)
	if len(to) == 0 {
		to = []string{c.Email}
	}
	return to
}

// scheduleRun schedules the run's invoice inv to be sent at now, with the
// email runEmail writes for the number it would be given now, which the send
// writes again should another invoice take that number first. Who scheduled
// it is nobody: the invoice's trail says it was sent, as for an invoice staff
// send.
func (s *Service) scheduleRun(ctx context.Context, tx *gorm.DB, inv models.Invoice, c models.Customer, run Run,
	now time.Time,
) error {
	number, err := s.sending.Counters.NextNumber(ctx, counterName)
	if err != nil {
		return err
	}
	e, err := s.runEmail(inv, c, run, number)
	if err != nil {
		return err
	}
	send := models.ScheduledSend{
		InvoiceID: inv.ID, SendAt: now, SendTo: e.to, Subject: e.subject, Message: e.message, WrittenFor: number,
		CreatedAt: now, AttachPDF: e.attach,
	}
	if err := tx.WithContext(ctx).Create(&send).Error; err != nil {
		return fmt.Errorf("schedule the run's invoice to be sent: %w", err)
	}
	return nil
}

// runEmail is the email a run sends its invoice inv with, written for the
// number number: the one the send window would offer for it, to every address
// it goes to and carrying the PDF as Settings say, but for its subject, which
// names the run's month ("Your December invoice"). An invoice a quote's
// approval makes has no month, and keeps the window's subject.
func (s *Service) runEmail(inv models.Invoice, c models.Customer, run Run, number string) (email, error) {
	out, err := s.outgoing(inv, c, number)
	if err != nil {
		return email{}, err
	}
	subject := out.Subject
	if run.Month != "" {
		if subject, err = s.sending.Words.Block(c.Language, mailer.TemplateInvoice, "run_subject",
			map[string]any{"month": run.Month}); err != nil {
			return email{}, err
		}
	}
	return email{to: out.To, subject: subject, message: out.Message, attach: out.AttachPDF}, nil
}
