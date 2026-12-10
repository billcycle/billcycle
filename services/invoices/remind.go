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
	"errors"
	"fmt"
	"maps"
	"net/mail"
	"slices"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

const (
	// RemindEvery is how often the reminders worker looks whether the day's
	// reminders are due: how late after 7:00 they go at most, and how soon a
	// run that met trouble is tried again.
	RemindEvery = time.Minute
	// RemindDaily is how often the reminders go, which is what Settings ›
	// Server counts the worker late from: unlike the looks, only a run that
	// sends them is recorded.
	RemindDaily = 24 * time.Hour
	// remindHour is the hour where the business is from which the day's
	// reminders go: early enough to be read that morning, and late enough
	// not to arrive in the night.
	remindHour = 7
)

// The steps of reminding, as the trail names them and Coming up tells its
// rows apart: before the invoice is due, or after.
const (
	StepBefore = "before"
	StepAfter  = "after"
)

// reminder is a step of reminding that falls today, for the invoices due on
// dueOn: the one before the due date, days ahead of it, or one after it,
// days past it.
type reminder struct {
	step  string
	days  int
	dueOn string
}

// remindersOn are the steps Settings › Late fees sets that fall on day, a
// midnight where the business is, each for the invoices due on a day of its
// own: the days after are rising, so no two fall on one invoice.
func remindersOn(l settings.LateFees, day time.Time) []reminder {
	var out []reminder
	if l.RemindBefore && l.RemindBeforeDays > 0 {
		out = append(out, reminder{
			step: StepBefore, days: l.RemindBeforeDays, dueOn: day.AddDate(0, 0, l.RemindBeforeDays).Format(time.DateOnly),
		})
	}
	for _, d := range l.After() {
		out = append(out, reminder{step: StepAfter, days: d, dueOn: day.AddDate(0, 0, -d).Format(time.DateOnly)})
	}
	return out
}

// RunReminders adds the day's late fees and sends the day's reminders once a
// day (MorningPass), from 7:00 where the business is, looking every minute until
// ctx ends, and records how each run went for Settings › Server. A server
// that was down at 7:00 does both when it is back, that day; a day it is down
// throughout, its reminders are not sent, as one a day late would say the
// wrong thing, and its fees are added the next.
func (s *Service) RunReminders(ctx context.Context) {
	tick := time.NewTicker(RemindEvery)
	defer tick.Stop()
	// done is the day this instance knows the reminders went, so that it
	// does not ask the database again until the next.
	done := ""
	for {
		done = s.lookForReminders(ctx, done)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// lookForReminders adds today's late fees and sends today's reminders when
// they are due (MorningPass), unless they went already (done, or the job's last
// run says so), and records the run by the reminders it sent. It returns the
// day the reminders are known to have gone.
//
// Whether they went is the last run's to say, as it is kept for every
// instance: one that started after another sent them sends nothing. Two
// running at once send each reminder once still (remind), and record the
// same count.
func (s *Service) lookForReminders(ctx context.Context, done string) string {
	now := s.now().In(s.zone())
	today := now.Format(time.DateOnly)
	if today == done || now.Hour() < remindHour {
		return done
	}
	gone, err := s.remindedSince(ctx, time.Date(now.Year(), now.Month(), now.Day(), remindHour, 0, 0, 0, now.Location()))
	if err != nil {
		s.remindingFailed(ctx, err)
		return done
	}
	if gone {
		return today
	}
	m, err := s.MorningPass(ctx)
	if err != nil {
		s.remindingFailed(ctx, err)
		return done
	}
	s.log.Info("the day's reminders went", "invoices", m.Reminded, "late_fees", m.Fees, "quotes", m.Quotes)
	if s.runs != nil {
		s.runs.Counted(ctx, jobs.Reminders, m.Reminded)
	}
	return today
}

// Morning is what a morning's pass did: the late fees it added, the invoices
// it reminded, by this pass or one before it that day, and the quotes it
// reminded customers of.
type Morning struct {
	Fees     int
	Reminded int
	Quotes   int
}

// MorningPass is the day's pass of the reminders worker: it adds the late fees
// due (AddLateFees), then sends the reminders due (RemindDue), which say what
// is owed with them, then the reminders of quotes in their last week, and
// throws away the deposit drafts of the quotes that ran out, when it was
// given them (MorningWith). Each is safe to repeat the same day.
// Trouble with the fees or the quotes leaves the rest to go, and is returned
// once they have, so that the next look tries what met it again.
func (s *Service) MorningPass(ctx context.Context) (Morning, error) {
	var m Morning
	var trouble error
	m.Fees, trouble = s.AddLateFees(ctx)
	if ctx.Err() != nil {
		return m, ctx.Err()
	}
	var err error
	if m.Reminded, err = s.RemindDue(ctx); err != nil {
		return m, err
	}
	if s.quotes != nil {
		n, err := s.quotes.RemindDue(ctx)
		m.Quotes = n
		if err != nil {
			trouble = err
		}
		if err := s.quotes.DropLapsed(ctx); err != nil {
			trouble = err
		}
	}
	return m, trouble
}

// remindingFailed records a run that met trouble, which the next look tries
// again. One cut short as the server stops met none of its own, and is not
// recorded: the next start sends what it did not.
func (s *Service) remindingFailed(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	s.log.Error("could not send every reminder; trying again in a minute", "error", err)
	if s.runs != nil {
		s.runs.Failed(ctx, jobs.Reminders, err)
	}
}

// remindedSince reports whether the reminders went at or after from, today's
// 7:00: the job's last run, from then, met no trouble. Without the runs kept,
// nothing says so.
func (s *Service) remindedSince(ctx context.Context, from time.Time) (bool, error) {
	if s.runs == nil {
		return false, nil
	}
	last, ok, err := s.runs.Last(ctx, jobs.Reminders)
	if err != nil || !ok {
		return false, err
	}
	return last.FailingSince == nil && !last.LastRunAt.Before(from), nil
}

// RemindDue sends today's reminders, as Settings › Late fees sets them: for
// each invoice that one falls on today, an email to each address it was sent
// to. It says how many invoices were reminded today, by this run or one
// before it.
//
// An invoice is reminded while it is open, its customer is on the lists, and
// neither it nor its customer is left out of reminders; and only from the day
// after it was sent, so that a reminder never arrives with the invoice. Nor is
// one marked uncollectible after autopay's last try, which is no longer
// chased, nor those Settings › Late fees leaves out (remindable). Each goes to
// the addresses the invoice goes to but those of the customer's people who
// left themselves out of reminders (models.Invoice.RemindersTo), and one with
// none of its addresses left is not reminded. Each is its own transaction
// (remind). One that meets trouble, such as the database, is left to the
// next run, and the others still go; the last such trouble is returned.
func (s *Service) RemindDue(ctx context.Context) (int, error) {
	today := s.midnight()
	lf := s.settings.Current().LateFees
	steps := remindersOn(lf, today)
	if len(steps) == 0 {
		return 0, nil
	}
	byDue := make(map[string]reminder, len(steps))
	days := make([]string, 0, len(steps))
	for _, r := range steps {
		byDue[r.dueOn] = r
		days = append(days, r.dueOn)
	}
	listed := s.db.WithContext(ctx).Model(&models.Customer{}).Select("id").
		Where("archived_at IS NULL AND reminders_off = ?", false)
	invs, err := s.remindableOf(ctx, s.db.WithContext(ctx).
		Select("id", "customer_id", "subscription_id", "status", "autopay_state", "amount_clearing", "ways_off").
		Where("status = ? AND reminders_off = ? AND due_on IN ? AND sent_at < ?",
			models.InvoiceDue, false, days, today.UTC()).
		Where("customer_id IN (?)", listed).Order("due_on, id"), lf)
	if err != nil {
		return 0, fmt.Errorf("find the invoices to remind: %w", err)
	}
	reminded := 0
	var trouble error
	for _, inv := range invs {
		id := inv.ID
		ok, err := s.remind(ctx, id, byDue, today)
		if ctx.Err() != nil {
			return reminded, ctx.Err()
		}
		if err != nil {
			trouble = err
			s.log.Error("reminder not sent; trying again at the next run", "invoice", id, "error", err)
			continue
		}
		if ok {
			reminded++
		}
	}
	return reminded, trouble
}

// remind sends the invoice with id the reminder of steps that falls on the day
// it is due, and reports whether it was reminded today: now, or by a run
// before this one. One that is no longer to be reminded, being paid, void,
// or left out since it was found, is left alone.
//
// The invoice is locked first, and the trail read for a reminder since today
// began, which is written in the same transaction as the emails: so a second
// run, or another instance's, sends nothing more, whatever Settings came to
// meanwhile. Each email's dedupe key says the same to the outbox, should
// anything get past that.
func (s *Service) remind(ctx context.Context, id uint64, steps map[string]reminder, today time.Time) (bool, error) {
	var reminded bool
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		reminded = false
		var inv models.Invoice
		err := db.LockForUpdate(tx.WithContext(ctx)).Take(&inv, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the invoice to remind: %w", err)
		}
		r, ok := steps[inv.DueOn]
		if !ok || inv.Status != models.InvoiceDue || inv.RemindersOff || inv.SentAt == nil || !inv.SentAt.Before(today) {
			return nil
		}
		if err := s.autopayStands(ctx, tx, &inv); err != nil {
			return err
		}
		if !remindable(s.settings.Current().LateFees, &inv) {
			return nil
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		if c.ArchivedAt != nil || c.RemindersOff {
			return nil
		}
		to, err := remindersTo(ctx, tx, &inv)
		if err != nil || len(to) == 0 {
			return err
		}
		n, err := remindersSince(ctx, tx, &inv, today)
		if err != nil {
			return err
		}
		if n > 0 {
			reminded = true
			return nil
		}
		day := today.Format(time.DateOnly)
		key := func(at int, _ models.DocumentLink) string { return fmt.Sprintf("reminder:%d:%s:%d", inv.ID, day, at) }
		if err := s.queueReminder(ctx, tx, &inv, c, r, to, key); err != nil {
			return err
		}
		if err := s.recordReminder(ctx, tx, audit.System, &inv, r, to); err != nil {
			return err
		}
		reminded = true
		return nil
	})
	return reminded, err
}

// remindable reports whether the daily reminders may go to inv, a due
// invoice read as autopay stands with it now (autopayStands), as Settings ›
// Late fees, l, says. One marked uncollectible after autopay's last try never
// is, as it is no longer chased. Unless l says otherwise, nor is one autopay
// is collecting, waiting for the day it charges it or with tries left, whose
// customer is asked by autopay's own emails; nor one a bank payment towards
// it is clearing, whose customer paid what they meant to while the bank has
// yet to say whether it went through. One autopay was to charge, whose
// customer it charges nothing now, is reminded as any other, as nothing else
// asks them for it.
func remindable(l settings.LateFees, inv *models.Invoice) bool {
	switch {
	case inv.AutopayState == models.AutopayUncollectible:
		return false
	case l.SkipAutopay && inv.AutopayTrying():
		return false
	default:
		return !l.SkipClearing || inv.AmountClearing == 0
	}
}

// remindableOf are the invoices q finds, a query of due ones, that remindable
// says the daily reminders may go to, as Settings › Late fees, l, says, in
// q's order. Whether autopay is still collecting one is not in its state
// alone (autopayStands), so those it may be are read, and left out here.
func (s *Service) remindableOf(ctx context.Context, q *gorm.DB, l settings.LateFees) ([]models.Invoice, error) {
	q = q.Where("autopay_state <> ?", models.AutopayUncollectible)
	if l.SkipClearing {
		q = q.Where("amount_clearing = ?", 0)
	}
	var found []models.Invoice
	if err := q.Find(&found).Error; err != nil {
		return nil, err
	}
	if err := s.autopayStands(ctx, s.db, utils.Pointers(found)...); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(inv models.Invoice) bool { return !remindable(l, &inv) }), nil
}

// midnight is when today began where the business is, from which a reminder
// counts as today's.
func (s *Service) midnight() time.Time {
	loc := s.zone()
	now := s.now().In(loc)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
}

// remindersSince counts the reminders inv was sent from since on, by anybody,
// as the trail has them: read with the invoice locked, it is what a reminder
// written in the same transaction is checked against.
func remindersSince(ctx context.Context, tx *gorm.DB, inv *models.Invoice, since time.Time) (int64, error) {
	var n int64
	if err := tx.WithContext(ctx).Model(&models.Activity{}).
		Where("customer_id = ? AND action = ? AND subject_kind = ? AND subject_id = ? AND occurred_at >= ?",
			inv.CustomerID, ActionReminded, models.SubjectInvoice, inv.ID, since.UTC()).
		Count(&n).Error; err != nil {
		return 0, fmt.Errorf("find whether the invoice was reminded today: %w", err)
	}
	return n, nil
}

// remindersTo is where the daily reminders of inv go
// (models.Invoice.RemindersTo), its customer's people read through tx.
func remindersTo(ctx context.Context, tx *gorm.DB, inv *models.Invoice) ([]string, error) {
	members, err := people.Of(ctx, tx, inv.CustomerID)
	if err != nil {
		return nil, err
	}
	return inv.RemindersTo(members), nil
}

// recordReminder writes on the trail that by sent inv r's reminder, to the
// addresses to.
func (s *Service) recordReminder(ctx context.Context, tx *gorm.DB, by audit.Actor, inv *models.Invoice, r reminder,
	to []string,
) error {
	ds := details(*inv)
	ds["number"], ds["step"], ds["days"], ds["to"] = *inv.Number, r.step, r.days, to
	return audit.Record(ctx, tx, s.now(), audit.Event{
		Actor: by, Action: ActionReminded, Details: ds, About: audit.Invoice(inv.ID, inv.CustomerID),
	})
}

// queueReminder queues r's email of inv, sent to c, to each address in to,
// each with a fresh link, through tx. Before the due date it is the
// reminder, which carries nothing, and says what autopay pays
// (autopayParams); after, the overdue email, which carries the PDF when
// Settings › Invoices & quotes says invoices do. Each says the late fees
// standing on it and the one it takes next, if any (lateFeeParams). Each is
// keyed by what key makes of the address's place among those in to and its
// link: the worker keys them by the invoice, the day and the place, so that
// each is queued once that day; one sent by hand, by its link, so that each
// is queued however many go.
func (s *Service) queueReminder(ctx context.Context, tx *gorm.DB, inv *models.Invoice, c models.Customer, r reminder,
	to []string, key func(at int, l models.DocumentLink) string,
) error {
	v := s.settings.Current()
	template, attach := mailer.TemplateReminder, false
	if r.step == StepAfter {
		template, attach = mailer.TemplateOverdue, v.Invoicing.AttachPDF
	}
	fees, err := s.lateFeeParams(ctx, tx, v, inv, &c)
	if err != nil {
		return err
	}
	if r.step == StepBefore {
		autopay, err := s.autopayParams(ctx, tx, *inv, c)
		if err != nil {
			return err
		}
		maps.Copy(fees, autopay)
	}
	_, err = s.mailEach(ctx, tx, inv, c, to, func(at int, who mail.Address, l models.DocumentLink) mailer.Message {
		params := s.emailParams(*inv, c, v.General.DateFormat, s.sending.Links.URL(l))
		reminderParams(params, c.Locale(), *inv, r)
		maps.Copy(params, fees)
		return mailer.Message{
			Template: template, Language: c.Language, To: who, Params: params, CustomerID: &c.ID,
			Document:  &mailer.Document{Kind: models.LinkInvoice, ID: inv.ID, AttachPDF: attach},
			DedupeKey: key(at, l),
		}
	})
	return err
}

// autopayParams are what a reminder of inv, to c, read through tx, says of
// autopay, as the drawing's does: while c's autopay pays a subscription of
// theirs, and inv can be paid online but is not one autopay is to charge,
// the method autopay charges, named as a receipt names it, which the email
// says pays the subscription, as the invoice is paid by the ways it can be
// paid online; nothing otherwise.
func (s *Service) autopayParams(ctx context.Context, tx *gorm.DB, inv models.Invoice, c models.Customer,
) (map[string]any, error) {
	if s.payable(inv, c) == nil || inv.AutopayTrying() {
		return nil, nil
	}
	a, err := s.autopayOf(ctx, tx, c)
	if err != nil || a == nil {
		return nil, err
	}
	m := a.Method
	return map[string]any{"autopay": s.sending.Documents.Method(c.Language, models.Payment{
		Method: m.Kind, CardBrand: m.CardBrand, BankName: m.BankName, Last4: m.Last4,
	})}, nil
}

// reminderParams adds to params, the invoice email's of inv, what r's email in
// l says beside: how many days until it is due or since it was, as text for the
// templates to compare ("0" is the day itself, which only a reminder sent by
// hand falls on), whether that is tomorrow or yesterday, and the due date as
// the overdue email writes it.
func reminderParams(params map[string]any, l utils.Locale, inv models.Invoice, r reminder) {
	params["days"] = strconv.Itoa(r.days)
	if r.step == StepBefore {
		params["tomorrow"] = r.days == 1
		return
	}
	params["yesterday"] = r.days == 1
	params["due_full"], params["due_short"] = l.FullDay(inv.DueOn), l.MonthDay(inv.DueOn)
}
