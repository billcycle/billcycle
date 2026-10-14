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
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// Coming is a day's reminders of one step, as Emails' Coming up lists them:
// when they go, at 7:00 where the business is that day; the step, and how
// many days the day is from the invoices' due date, which they share; the
// invoices, with their customers and where each one's reminder goes, the
// first numbered first; and how many emails go, one to each of those
// addresses.
type Coming struct {
	At       time.Time
	Step     string
	Days     int
	DueOn    string
	Invoices []Listed
	Emails   int
}

// RemindersComing is what the daily reminders will send within the time
// given from now, as things stand today, the soonest first: for each day
// whose reminders have not gone, today's while they have not, the invoices
// RemindDue would remind that day, in a Coming for each step.
//
// It is worked out from today's figures, so the days ahead can change: an
// invoice paid, voided, left out of reminders, or that Settings › Late fees
// leaves out by then (remindable), is not reminded then, and one sent since
// is. Today's leave out the invoices reminded today already, by hand, as the
// worker passes them over.
func (s *Service) RemindersComing(ctx context.Context, within time.Duration) ([]Coming, error) {
	out := []Coming{}
	type step struct {
		day int
		r   reminder
	}
	var (
		now     = s.now()
		today   = s.midnight()
		lf      = s.settings.Current().LateFees
		days    []time.Time
		byDue   = map[string][]step{}
		dueDays []string
	)
	for d := today; ; d = d.AddDate(0, 0, 1) {
		at := time.Date(d.Year(), d.Month(), d.Day(), remindHour, 0, 0, 0, d.Location())
		if at.After(now.Add(within)) {
			break
		}
		if d.Equal(today) && !at.After(now) {
			// Past 7:00, today's are coming only while the worker has yet
			// to send them: it looks every minute, and when it was down at
			// 7:00, as soon as it is back.
			gone, err := s.remindedSince(ctx, at)
			if err != nil {
				return nil, fmt.Errorf("find whether today's reminders went: %w", err)
			}
			if gone {
				continue
			}
		}
		days = append(days, d)
		for _, r := range remindersOn(lf, d) {
			if byDue[r.dueOn] == nil {
				dueDays = append(dueDays, r.dueOn)
			}
			// An invoice due on one day can be reminded on more than one
			// within the time: before it is due, and after.
			byDue[r.dueOn] = append(byDue[r.dueOn], step{day: len(days) - 1, r: r})
		}
	}
	if len(dueDays) == 0 {
		return out, nil
	}

	listed := s.db.WithContext(ctx).Model(&models.Customer{}).Select("id").
		Where("archived_at IS NULL AND reminders_off = ?", false)
	var invs []models.Invoice
	if err := remindableIn(s.db.WithContext(ctx), lf).
		Where("status = ? AND reminders_off = ? AND due_on IN ? AND sent_at IS NOT NULL",
			models.InvoiceDue, false, dueDays).
		Where("customer_id IN (?)", listed).Order("due_on, id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the invoices to be reminded: %w", err)
	}
	remindedToday, err := s.remindedToday(ctx, invs, today)
	if err != nil {
		return nil, err
	}
	all, err := s.withCustomers(ctx, invs)
	if err != nil {
		return nil, err
	}
	whose := make([]uint64, len(all))
	for i, l := range all {
		whose[i] = l.Invoice.CustomerID
	}
	members, err := people.OfCustomers(ctx, s.db, whose)
	if err != nil {
		return nil, err
	}
	for i := range all {
		all[i].RemindersTo = all[i].Invoice.RemindersTo(members[all[i].Invoice.CustomerID])
	}

	type key struct {
		day   int
		dueOn string
	}
	rows := map[key]*Coming{}
	for _, l := range all {
		for _, st := range byDue[l.Invoice.DueOn] {
			// As RemindDue: only from the day after an invoice was sent, and
			// once a day, today's reminder by hand counting. One that goes to
			// no address, or to none whose person is in reminders, sends
			// nothing, so nothing of it is coming.
			if d := days[st.day]; !l.Invoice.SentAt.Before(d) || (d.Equal(today) && remindedToday[l.Invoice.ID]) ||
				len(l.RemindersTo) == 0 {
				continue
			}
			k := key{st.day, st.r.dueOn}
			row := rows[k]
			if row == nil {
				d := days[st.day]
				row = &Coming{
					At:   time.Date(d.Year(), d.Month(), d.Day(), remindHour, 0, 0, 0, d.Location()),
					Step: st.r.step, Days: st.r.days, DueOn: st.r.dueOn,
				}
				rows[k] = row
			}
			row.Invoices = append(row.Invoices, l)
			row.Emails += len(l.RemindersTo)
		}
	}
	for _, row := range rows {
		out = append(out, *row)
	}
	// The soonest first; on one day the reminder before the due date first,
	// as it is the first of an invoice's, then the overdue emails, the least
	// late first.
	slices.SortFunc(out, func(a, b Coming) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(stepOrder(a.Step), stepOrder(b.Step)), cmp.Compare(a.Days, b.Days))
	})
	return out, nil
}

// stepOrder is where a step's reminders come among a day's: the one before the
// due date first.
func stepOrder(step string) int {
	if step == StepBefore {
		return 0
	}
	return 1
}

// remindedToday are those of invs reminded since today, a midnight where the
// business is: by hand, as the day's reminders have not gone when this is
// asked.
func (s *Service) remindedToday(ctx context.Context, invs []models.Invoice, today time.Time) (map[uint64]bool, error) {
	done := map[uint64]bool{}
	if len(invs) == 0 {
		return done, nil
	}
	ids := make([]uint64, 0, len(invs))
	for _, inv := range invs {
		ids = append(ids, inv.ID)
	}
	var rows []struct {
		SubjectID uint64 `gorm:"column:subject_id"`
	}
	if err := s.db.WithContext(ctx).Model(&models.Activity{}).Select("subject_id").
		Where("action = ? AND subject_kind = ? AND subject_id IN ? AND occurred_at >= ?",
			ActionReminded, models.SubjectInvoice, ids, today.UTC()).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("find the invoices reminded today: %w", err)
	}
	for _, r := range rows {
		done[r.SubjectID] = true
	}
	return done, nil
}

// ComingEmail is an email Coming up lists, as it will be sent with today's
// figures, for Coming up to open: the message to the first address it goes
// to, which every other is sent the same but for its link; when it goes; how
// many addresses it goes to; its invoice, which for a scheduled draft is the
// draft as it would be sent now, numbered as it would be; and the file it
// carries, when it carries one.
type ComingEmail struct {
	Message   mailer.Message
	At        time.Time
	Addresses int
	Invoice   models.Invoice
	Attached  *mailer.Attachment
}

// ComingReminder is the reminder of the invoice numbered number that goes on
// day, a date where the business is, as Coming up lists it within the time
// given from now: the reminder before its due date or the overdue email
// after it, with today's figures. Its link is made when it goes, so the
// message has none. One that Coming up does not list, because no reminder of
// that invoice goes then, is not found.
func (s *Service) ComingReminder(ctx context.Context, number, day string, within time.Duration) (ComingEmail, error) {
	coming, err := s.RemindersComing(ctx, within)
	if err != nil {
		return ComingEmail{}, err
	}
	zone := s.zone()
	for _, c := range coming {
		if c.At.In(zone).Format(time.DateOnly) != day {
			continue
		}
		for _, l := range c.Invoices {
			if *l.Invoice.Number == number {
				return s.comingEmail(ctx, c, l)
			}
		}
	}
	return ComingEmail{}, apierr.NotFound("No reminder of %s goes out on %s.", number, utils.LongDay(day))
}

// comingEmail is the email of c's step to l's invoice, as queueReminder would
// queue it to the first address its reminder goes to, with what it would say
// of its late fees, and of autopay, now.
func (s *Service) comingEmail(ctx context.Context, c Coming, l Listed) (ComingEmail, error) {
	v := s.settings.Current()
	inv, cust := l.Invoice, l.Customer
	template, attach := mailer.TemplateReminder, false
	if c.Step == StepAfter {
		template, attach = mailer.TemplateOverdue, v.Invoicing.AttachPDF
	}
	params := s.emailParams(inv, cust, v.General.DateFormat, "")
	reminderParams(params, inv, reminder{step: c.Step, days: c.Days, dueOn: c.DueOn})
	fees, err := s.lateFeeParams(ctx, s.db, v, &inv, &cust)
	if err != nil {
		return ComingEmail{}, err
	}
	maps.Copy(params, fees)
	if c.Step == StepBefore {
		autopay, err := s.autopayParams(ctx, s.db, inv, cust)
		if err != nil {
			return ComingEmail{}, err
		}
		maps.Copy(params, autopay)
	}
	to, err := addressedFirst(ctx, s.db, l.RemindersTo, cust)
	if err != nil {
		return ComingEmail{}, err
	}
	out := ComingEmail{
		Message: mailer.Message{
			Template: template, Language: cust.Language, To: to, Params: params,
			CustomerID: &cust.ID, Document: &mailer.Document{Kind: models.LinkInvoice, ID: inv.ID, AttachPDF: attach},
		},
		At: c.At, Addresses: len(l.RemindersTo), Invoice: inv,
	}
	if attach {
		a, err := s.Attachment(ctx, models.LinkInvoice, inv.ID)
		if err != nil {
			return ComingEmail{}, err
		}
		out.Attached = a
	}
	return out, nil
}

// ComingInvoice is the email the scheduled send of the draft with id will
// make, as Coming up lists it within the time given from now, written as the
// send would write it now: the subject and message it was scheduled with,
// written for the number the draft would be given now, over the draft's
// totals worked out again by the rules as they stand, less what of the
// customer's account credit would come off it now, with the PDF drawn so
// when it carries one. Nothing is kept or numbered.
//
// A draft that is not scheduled to go within that time is not found, and one
// whose customer was archived since, or that lacks a field required of it
// now, as when its customer's yes-or-no field turned yes, is refused, as its
// send would be: what the page shows is then why it will not be sent.
func (s *Service) ComingInvoice(ctx context.Context, id uint64, within time.Duration) (ComingEmail, error) {
	var inv models.Invoice
	if err := s.db.WithContext(ctx).Where("status = ?", models.InvoiceDraft).Take(&inv, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ComingEmail{}, noDraft(id)
		}
		return ComingEmail{}, fmt.Errorf("find the draft: %w", err)
	}
	var send models.ScheduledSend
	err := s.db.WithContext(ctx).Where("invoice_id = ? AND failed_at IS NULL AND send_at <= ?", id, s.now().Add(within)).
		Take(&send).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ComingEmail{}, apierr.NotFound("No send of draft invoice %d is coming up.", id)
	}
	if err != nil {
		return ComingEmail{}, fmt.Errorf("find the draft's scheduled send: %w", err)
	}
	c, err := billed(ctx, s.db, inv.CustomerID)
	if err != nil {
		return ComingEmail{}, err
	}
	if err := customfields.Missing(ctx, s.db, models.FieldOnInvoice, id, c); err != nil {
		return ComingEmail{}, err
	}
	rows, err := linesOf(ctx, s.db, id)
	if err != nil {
		return ComingEmail{}, err
	}
	// The lines are worked out again as the send works them, but kept as
	// they are: a scheduled draft's lines cannot change, while a rate can.
	ls := make([]line, len(rows))
	for i, r := range rows {
		ls[i] = line{InvoiceLine: r}
	}
	worked, err := s.work(ctx, &c, inv.IssuedOn, ls)
	if err != nil {
		return ComingEmail{}, err
	}
	number, err := s.sending.Counters.NextNumber(ctx, counterName)
	if err != nil {
		return ComingEmail{}, err
	}
	v := s.settings.Current()
	totals(&inv, worked)
	credit, err := s.creditFor(ctx, inv, c)
	if err != nil {
		return ComingEmail{}, err
	}
	inv = sentWith(inv, credit)
	inv.Number, inv.SendTo, inv.SentAt, inv.SentAs = &number, send.SendTo, &send.SendAt, s.sentAs(v, c, inv.Currency)
	if inv.SentAs.Fields, inv.SentAs.CustomerFields, err = customfields.Frozen(ctx, s.db, models.FieldOnInvoice, id,
		c); err != nil {
		return ComingEmail{}, err
	}
	s.underRule(v, &inv, c)
	e := email{to: send.SendTo, subject: send.Subject, message: send.Message, attach: send.AttachPDF}.
		renumbered(send.WrittenFor, number)
	params := s.emailParams(inv, c, v.General.DateFormat, "")
	params["subject"], params["message"] = e.subject, e.message
	to, err := addressedFirst(ctx, s.db, e.to, c)
	if err != nil {
		return ComingEmail{}, err
	}
	out := ComingEmail{
		Message: invoiceMessage(inv, c, to, params, 0, e.attach),
		At:      send.SendAt, Addresses: len(e.to), Invoice: inv,
	}
	if e.attach {
		drawn := make([]models.InvoiceLine, len(ls))
		for i, l := range ls {
			drawn[i] = l.InvoiceLine
		}
		f, err := s.draw(ctx, s.db, inv, drawn, taxRows(id, worked), nil)
		if err != nil {
			return ComingEmail{}, err
		}
		out.Attached = &mailer.Attachment{Name: f.Name, Type: "application/pdf", Data: f.Data, Pages: f.Pages}
	}
	return out, nil
}

// ComingRun is the email the run of a subscription will send c, as Coming up
// lists it going at at, written as the run would write it now: its invoice
// as WorkRun works it out, numbered as it would be if it went now, less what
// of c's account credit would come off it now, with the PDF drawn so when it
// carries one. Nothing is kept or numbered. Whether the run is one Coming up
// lists is the caller's to know.
//
// A run whose invoice would be refused for a field required of it, which an
// invoice a run makes holds nothing in, is refused so, as its send would be,
// so that the page says why it will wait for staff.
func (s *Service) ComingRun(ctx context.Context, c models.Customer, run Run, at time.Time) (ComingEmail, error) {
	inv, d, worked, err := s.runDraft(ctx, c, run, s.runMade(run.On), s.now())
	if err != nil {
		return ComingEmail{}, err
	}
	if err := customfields.Missing(ctx, s.db, models.FieldOnInvoice, inv.ID, c); err != nil {
		return ComingEmail{}, err
	}
	number, err := s.sending.Counters.NextNumber(ctx, counterName)
	if err != nil {
		return ComingEmail{}, err
	}
	e, err := s.runEmail(inv, c, run, number)
	if err != nil {
		return ComingEmail{}, err
	}
	v := s.settings.Current()
	credit, err := s.creditFor(ctx, inv, c)
	if err != nil {
		return ComingEmail{}, err
	}
	inv = sentWith(inv, credit)
	inv.Number, inv.SentAt, inv.SentAs = &number, &at, s.sentAs(v, c, inv.Currency)
	// The run's invoice is not made yet, so it holds nothing in its own
	// fields, as one just made holds nothing when it is sent; its customer's
	// are as they are now.
	if inv.SentAs.Fields, inv.SentAs.CustomerFields, err = customfields.Frozen(ctx, s.db, models.FieldOnInvoice,
		inv.ID, c); err != nil {
		return ComingEmail{}, err
	}
	s.underRule(v, &inv, c)
	params := s.emailParams(inv, c, v.General.DateFormat, "")
	params["subject"], params["message"] = e.subject, e.message
	to, err := addressedFirst(ctx, s.db, e.to, c)
	if err != nil {
		return ComingEmail{}, err
	}
	out := ComingEmail{
		Message: invoiceMessage(inv, c, to, params, 0, e.attach),
		At:      at, Addresses: len(e.to), Invoice: inv,
	}
	if e.attach {
		drawn := make([]models.InvoiceLine, len(d.lines))
		for i, l := range d.lines {
			drawn[i] = l.InvoiceLine
		}
		f, err := s.draw(ctx, s.db, inv, drawn, taxRows(0, worked), nil)
		if err != nil {
			return ComingEmail{}, err
		}
		out.Attached = &mailer.Attachment{Name: f.Name, Type: "application/pdf", Data: f.Data, Pages: f.Pages}
	}
	return out, nil
}
