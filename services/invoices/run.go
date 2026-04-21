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
type Run struct {
	Subscription uint64
	Name         string
	On           string
	Month        string
	TermsDays    int
	Lines        []models.InvoiceLine
	Send         bool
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
	issued := now.In(s.zone())
	// Every address c's invoices go to, which is never none for a customer
	// kept as the customers service keeps them; their email, should it be.
	to := append([]string{}, c.SendTo...)
	if len(to) == 0 {
		to = []string{c.Email}
	}
	d := draft{invoice: models.Invoice{
		CustomerID: c.ID, Status: models.InvoiceDraft, Title: run.Name, IssuedOn: issued.Format(time.DateOnly),
		TermsDays: run.TermsDays, DueOn: issued.AddDate(0, 0, run.TermsDays).Format(time.DateOnly),
		Currency: c.Currency, SendTo: to, CreatedBy: audit.System.Name,
		CreatedAt: now, UpdatedAt: now, SubscriptionID: &run.Subscription, RunOn: &run.On,
	}}
	for _, l := range run.Lines {
		l.ID, l.InvoiceID = 0, 0
		d.lines = append(d.lines, line{InvoiceLine: l})
	}
	worked, err := s.work(ctx, &c, d.invoice.IssuedOn, d.lines)
	if err != nil {
		return nil, err
	}
	inv := d.invoice
	totals(&inv, worked)
	if err := tx.WithContext(ctx).Create(&inv).Error; err != nil {
		return nil, fmt.Errorf("make the run's invoice: %w", err)
	}
	if _, err := writeParts(ctx, tx, inv, d, worked, &c); err != nil {
		return nil, err
	}
	ds := details(inv)
	ds["subscription"], ds["run_on"] = run.Name, run.On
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

// scheduleRun schedules the run's invoice inv to be sent at now, with the
// email the send window would offer for it, but for its subject, which
// names the run's month ("Your December invoice"), and written for the
// number it would be given now, which the send writes again should another
// invoice take that number first. Who scheduled it is nobody: the invoice's
// trail says it was sent, as for an invoice staff send.
func (s *Service) scheduleRun(ctx context.Context, tx *gorm.DB, inv models.Invoice, c models.Customer, run Run,
	now time.Time,
) error {
	number, err := s.sending.Counters.NextNumber(ctx, counterName)
	if err != nil {
		return err
	}
	out, err := s.outgoing(inv, c, number)
	if err != nil {
		return err
	}
	subject, err := s.sending.Words.Block(c.Language, mailer.TemplateInvoice, "run_subject",
		map[string]any{"month": run.Month})
	if err != nil {
		return err
	}
	send := models.ScheduledSend{
		InvoiceID: inv.ID, SendAt: now, SendTo: out.To, Subject: subject, Message: out.Message, WrittenFor: number,
		CreatedAt: now, AttachPDF: out.AttachPDF,
	}
	if err := tx.WithContext(ctx).Create(&send).Error; err != nil {
		return fmt.Errorf("schedule the run's invoice to be sent: %w", err)
	}
	return nil
}
