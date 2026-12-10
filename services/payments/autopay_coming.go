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

package payments

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/people"
)

// waitingTry is a try autopay will make at an invoice it waits to charge or
// is retrying: the invoice, its customer, the saved method it charges, and
// the day of the try (models.Invoice.NextAutopayTry).
type waitingTry struct {
	inv models.Invoice
	c   models.Customer
	m   models.PaymentMethod
	on  string
}

// waitingTries are the tries autopay will make at the invoices it waits to
// charge or is retrying, as claimCharge readies them on their days: none at
// an invoice with no try left, nor at one it would stop charging
// (autopayMethod), hold for a bank payment clearing for all it owes, or hold
// while the provider of the method it charges takes no payments.
func (s *Service) waitingTries(ctx context.Context) ([]waitingTry, error) {
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).Where("status = ? AND autopay_state IN ?", models.InvoiceDue,
		[]string{models.AutopayWaiting, models.AutopayRetrying}).Order("id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the invoices autopay charges: %w", err)
	}
	if len(invs) == 0 {
		return nil, nil
	}
	ids := make([]uint64, 0, len(invs))
	for _, inv := range invs {
		ids = append(ids, inv.CustomerID)
	}
	var cs []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&cs).Error; err != nil {
		return nil, fmt.Errorf("find the customers autopay charges: %w", err)
	}
	customers := make(map[uint64]models.Customer, len(cs))
	for _, c := range cs {
		customers[c.ID] = c
	}
	retries := s.settings.Current().Autopay.Retries()
	out := []waitingTry{}
	for _, inv := range invs {
		on, ok := inv.NextAutopayTry(retries)
		if !ok || inv.Payable() == 0 {
			continue
		}
		c := customers[inv.CustomerID]
		m, why, err := s.autopayMethod(ctx, s.db, c, inv)
		if err != nil {
			return nil, err
		}
		if why == nil && ready(s.through(m.Kind)) {
			out = append(out, waitingTry{inv: inv, c: c, m: m, on: on})
		}
	}
	return out, nil
}

// NextTry is the day autopay next tries a charge, as 2006-01-02, which
// Settings › Server says beside its last run: the soonest of the days of the
// tries it will make at the invoices it waits to charge or is retrying
// (waitingTries), and of the days it charges the invoices of runs to come
// (ComingCharges.AutopayFirst) that it will charge, as Emails' Coming up
// has them (chargesRun): not one whose customer's saved method it would not
// charge, nor one whose method's provider takes no payments. A day gone by
// is today's, as autopay makes such a try at its next pass. "" when none is
// to come.
func (s *Service) NextTry(ctx context.Context) (string, error) {
	tries, err := s.waitingTries(ctx)
	if err != nil {
		return "", err
	}
	next := ""
	for _, w := range tries {
		if next == "" || w.on < next {
			next = w.on
		}
	}
	if s.charging.Coming != nil {
		firsts, err := s.charging.Coming.AutopayFirst(ctx)
		if err != nil {
			return "", err
		}
		for _, r := range firsts {
			// A run no sooner than a try already to come could not change
			// the day, so its customer is not looked up: of runs the
			// soonest first, only those before the first that autopay
			// charges are.
			if next != "" && r.On >= next {
				continue
			}
			_, _, ok, err := s.chargesRun(ctx, r)
			if err != nil {
				return "", err
			}
			if ok {
				next = r.On
			}
		}
	}
	if today := s.Today(); next != "" && next < today {
		next = today
	}
	return next, nil
}

// ComingTry is a try autopay will make, as Emails' Coming up lists it: when,
// whose, and at which invoice, or at the invoice a run to come will issue
// (Run), with what it emails. Bank is a try at a bank account, whose payment
// starts when it goes through, which an email says to every address the
// customer's invoices go to, the receipt following once it clears; any other
// sends its receipt to every address their receipts go to. Emails are how
// many of these go; and Notice is whether the customer is emailed when it is
// declined, as Settings › Autopay says.
type ComingTry struct {
	At       time.Time
	Customer models.Customer
	Invoice  *models.Invoice
	Run      *ComingCharge
	Bank     bool
	Emails   int
	Notice   bool
}

// TriesComing are the tries autopay will make within the time given from
// now, the soonest first: at the invoices it waits to charge or is retrying
// (waitingTries), and at the invoices runs to come will issue, which their
// customers' autopay charges as it stands now (ComingCharges.AutopayCharges).
// Each goes at autopay's hour on its day, where the business is, or now for
// one whose day has come, which the next pass makes, or when an invoice
// autopay holds is let go. A try that would email nobody is left out.
func (s *Service) TriesComing(ctx context.Context, within time.Duration) ([]ComingTry, error) {
	now := s.now().In(s.zone())
	end := now.Add(within)
	// The day autopay's pass makes the tries through now (lookAutopay).
	through := now.Format(time.DateOnly)
	if now.Hour() < AutopayHour {
		through = now.AddDate(0, 0, -1).Format(time.DateOnly)
	}
	at := func(on string) time.Time {
		day, err := time.ParseInLocation(time.DateOnly, on, now.Location())
		if err != nil || on <= through {
			return now
		}
		return autopayHour(day)
	}
	notice := s.settings.Current().Autopay.EmailFailed
	out := []ComingTry{}
	add := func(try ComingTry, kind string) error {
		if try.At.After(end) {
			return nil
		}
		var err error
		try.Bank, try.Notice = kind == models.MethodBankAccount, notice
		if try.Emails, err = s.triedEmails(ctx, try.Customer, kind); err != nil {
			return err
		}
		if try.Emails > 0 || notice {
			out = append(out, try)
		}
		return nil
	}
	waiting, err := s.waitingTries(ctx)
	if err != nil {
		return nil, err
	}
	for _, w := range waiting {
		when := at(w.on)
		if held := w.inv.AutopayHeldUntil; held != nil && held.After(when) {
			when = held.In(now.Location())
		}
		if err := add(ComingTry{At: when, Customer: w.c, Invoice: &w.inv}, w.m.Kind); err != nil {
			return nil, err
		}
	}
	if s.charging.Coming != nil {
		last := end.Format(time.DateOnly)
		if autopayHour(end).After(end) {
			last = end.AddDate(0, 0, -1).Format(time.DateOnly)
		}
		runs, err := s.charging.Coming.AutopayCharges(ctx, "", last)
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			c, m, ok, err := s.chargesRun(ctx, r)
			if err != nil {
				return nil, err
			}
			if !ok || r.Amount <= 0 {
				continue
			}
			if err := add(ComingTry{At: at(r.On), Customer: c, Run: &r}, m.Kind); err != nil {
				return nil, err
			}
		}
	}
	slices.SortStableFunc(out, func(a, b ComingTry) int { return a.At.Compare(b.At) })
	return out, nil
}

// chargesRun is the customer of the run to come r and the saved method
// autopay charges its invoice with, and whether it will: their autopay on
// with that method, the subscription still charged by it, and the method's
// provider taking payments, as claimCharge will find them.
func (s *Service) chargesRun(ctx context.Context, r ComingCharge) (models.Customer, models.PaymentMethod, bool, error) {
	var c models.Customer
	if err := s.db.WithContext(ctx).Take(&c, r.CustomerID).Error; err != nil {
		return c, models.PaymentMethod{}, false, fmt.Errorf("find customer %d: %w", r.CustomerID, err)
	}
	m, why, err := s.autopayMethod(ctx, s.db, c, models.Invoice{SubscriptionID: &r.SubscriptionID})
	if err != nil {
		return c, m, false, err
	}
	return c, m, why == nil && ready(s.through(m.Kind)), nil
}

// triedEmails are how many emails a try of autopay's that goes through sends
// customer c, charging a method of kind: the receipt, to each address their
// receipts go to (mailReceipt), or for a bank account the email that its
// payment started, to each address their invoices go to (mailStarted).
func (s *Service) triedEmails(ctx context.Context, c models.Customer, kind string) (int, error) {
	if kind == models.MethodBankAccount {
		return len(c.SendTo), nil
	}
	members, err := people.Of(ctx, s.db, c.ID)
	if err != nil {
		return 0, err
	}
	return len(c.ReceiptsTo(members)), nil
}

// ComingBefore are the emails before autopay's charges that go on a day, as
// Emails' Coming up lists them: when they go, at autopay's hour that day,
// the day of the charges, the customers they go to, each once, in the order
// they go, and how many there are, one for each invoice and each run to
// come, to its customer's account owner.
type ComingBefore struct {
	At        time.Time
	On        string
	Customers []models.Customer
	Emails    int
}

// BeforeComing are the emails before autopay's charges that go within the
// time given from now, the soonest first, while Settings › Autopay sends
// them: on each day, as tellBefore does, one for each invoice waiting to be
// charged the setting's days later, and one for each run to come whose
// invoice is charged then, while the customer's autopay still charges it.
// Today's go at the day's first pass from autopay's hour, unless it has
// gone. A day none go is left out.
func (s *Service) BeforeComing(ctx context.Context, within time.Duration) ([]ComingBefore, error) {
	ap := s.settings.Current().Autopay
	out := []ComingBefore{}
	if !ap.EmailBefore || s.receipts.Outbox == nil {
		return out, nil
	}
	now := s.now().In(s.zone())
	end := now.Add(within)
	first := now
	if now.Hour() >= AutopayHour && s.autopayRanSince(ctx, autopayHour(now)) {
		first = now.AddDate(0, 0, 1)
	}
	last := end
	if autopayHour(end).After(end) {
		last = end.AddDate(0, 0, -1)
	}
	if last.Format(time.DateOnly) < first.Format(time.DateOnly) {
		return out, nil
	}
	from := first.AddDate(0, 0, ap.EmailBeforeDays).Format(time.DateOnly)
	through := last.AddDate(0, 0, ap.EmailBeforeDays).Format(time.DateOnly)

	type told struct {
		on string
		c  models.Customer
	}
	var tells []told
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).
		Where("status = ? AND autopay_state = ? AND autopay_on BETWEEN ? AND ?", models.InvoiceDue,
			models.AutopayWaiting, from, through).
		Order("autopay_on").Order("id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the invoices autopay charges from %s: %w", from, err)
	}
	for _, inv := range invs {
		var c models.Customer
		if err := s.db.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return nil, fmt.Errorf("find the customer of invoice %d: %w", inv.ID, err)
		}
		_, why, err := s.autopayMethod(ctx, s.db, c, inv)
		if err != nil {
			return nil, err
		}
		if why == nil {
			tells = append(tells, told{on: inv.AutopayOn, c: c})
		}
	}
	if s.charging.Coming != nil {
		runs, err := s.charging.Coming.AutopayCharges(ctx, from, through)
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			var c models.Customer
			if err := s.db.WithContext(ctx).Take(&c, r.CustomerID).Error; err != nil {
				return nil, fmt.Errorf("find customer %d: %w", r.CustomerID, err)
			}
			_, why, err := s.autopayMethod(ctx, s.db, c, models.Invoice{SubscriptionID: &r.SubscriptionID})
			if err != nil {
				return nil, err
			}
			if why == nil {
				tells = append(tells, told{on: r.On, c: c})
			}
		}
	}
	// The invoices' first on each day, then the runs', as tellBefore sends
	// them.
	slices.SortStableFunc(tells, func(a, b told) int { return cmp.Compare(a.on, b.on) })
	for _, t := range tells {
		n := len(out)
		if n == 0 || out[n-1].On != t.on {
			on, _ := time.ParseInLocation(time.DateOnly, t.on, now.Location())
			at := autopayHour(on.AddDate(0, 0, -ap.EmailBeforeDays))
			if at.Before(now) {
				at = now
			}
			out = append(out, ComingBefore{At: at, On: t.on})
			n++
		}
		day := &out[n-1]
		day.Emails++
		if !slices.ContainsFunc(day.Customers, func(c models.Customer) bool { return c.ID == t.c.ID }) {
			day.Customers = append(day.Customers, t.c)
		}
	}
	return out, nil
}
