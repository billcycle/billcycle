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
	"context"
	"fmt"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// StaffAutopay is a customer's autopay as staff see it, on the customer's
// page and in the subscription editor: the customer, and their autopay as
// the portal has it, with the agreement in force and how it was given, and
// why it waits while it is paused (GaveUp, LeftOut); and what its charges came to
// this year (ThisYear), which the customer's Autopay card says under its
// next charge.
//
// While it is not on, it has what turning it on with a support code takes:
// whether Settings lets staff (CodesOn), what a code would turn it on with
// (ByCode, nil while no saved method could be charged), and the code sent
// that still works (Code, nil while none does).
type StaffAutopay struct {
	Customer models.Customer
	*Autopay
	CodesOn  bool
	ByCode   *CodeOffer
	Code     *models.SupportCode
	ThisYear AutopayYear
}

// AutopayYear is how many charges autopay made at a customer's invoices this
// year, and how many of them failed. A charge is a try of autopay's that has
// had its outcome (models.PaymentTry.Settled): gone through, a bank payment
// clearing, or declined. One that moved no money failed: declined by the
// bank, or by the payment provider, or returned by the bank once it had
// started to clear. A try given up unanswered is no charge, as it is no try,
// until the provider says it went through after all (collectLate); and one
// still waiting for the provider's answer, a card the provider is still
// working on among them, is none until it has one.
type AutopayYear struct {
	Charges, Failed int64
}

// chargesMade are the states of a try autopay made that has had its outcome:
// gone through, or declined. One the provider is still processing has had it
// once it is a payment, clearing, as a bank payment is from the start.
var chargesMade = []string{models.TrySucceeded, models.TryFailed, models.TryCanceled}

// AutopayFor is the autopay of the customer whose slug is slug, archived or
// not, as staff see it. What its charges came to this year is said whether
// it is on or not: a customer who turned it off still had them.
func (s *Service) AutopayFor(ctx context.Context, slug string) (*StaffAutopay, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	a, err := s.AutopayOf(ctx, c)
	if err != nil {
		return nil, err
	}
	out := &StaffAutopay{Customer: c, Autopay: a, CodesOn: s.settings.Current().Autopay.SupportCode}
	if out.ThisYear, err = s.autopayYear(ctx, c.ID); err != nil {
		return nil, err
	}
	if a.Status == models.AutopayOn {
		return out, nil
	}
	out.ByCode = s.codeOffer(c, a.Methods)
	if out.Code, err = openCode(ctx, s.db, c.ID, s.now()); err != nil {
		return nil, err
	}
	return out, nil
}

// autopayYear counts the charges autopay made at the invoices of the customer
// with id this year (AutopayYear), by when each was made: from the first
// moment of January 1 where the business is to the first of the next, as
// every figure of this year in BillCycle counts it (since).
func (s *Service) autopayYear(ctx context.Context, id uint64) (AutopayYear, error) {
	loc := s.zone()
	from := time.Date(s.now().In(loc).Year(), time.January, 1, 0, 0, 0, 0, loc)
	var rows []struct {
		Status string
		N      int64
	}
	if err := s.db.WithContext(ctx).Model(&models.PaymentTry{}).Select("status, COUNT(*) AS n").
		Where("customer_id = ? AND autopay = ?", id, true).
		Where("(failure_code <> ? OR status = ?)", codeUnanswered, models.TrySucceeded).
		Where("(status IN ? OR (status = ? AND payment_id IS NOT NULL))", chargesMade, models.TryProcessing).
		Where("created_at >= ? AND created_at < ?", from.UTC(), from.AddDate(1, 0, 0).UTC()).
		Group("status").Scan(&rows).Error; err != nil {
		return AutopayYear{}, fmt.Errorf("count customer %d's autopay charges this year: %w", id, err)
	}
	var out AutopayYear
	for _, r := range rows {
		out.Charges += r.N
		if r.Status == models.TryFailed || r.Status == models.TryCanceled {
			out.Failed += r.N
		}
	}
	return out, nil
}

// TurnOffAutopayFor turns off the autopay of the customer whose slug is slug,
// as by, a member of staff, turned it off, with the customer or on their
// word (TurnOffAutopay): it ends their agreement, charges none of their
// subscriptions, and emails nobody. Turning it back on takes the customer,
// as it took their agreement to turn it on.
func (s *Service) TurnOffAutopayFor(ctx context.Context, by audit.Actor, slug string) (*StaffAutopay, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if _, err := s.TurnOffAutopay(ctx, by, c); err != nil {
		return nil, err
	}
	// The customer is read again, as turning autopay off left them.
	return s.AutopayFor(ctx, slug)
}

// AutopayDue is an invoice autopay is to charge: the subscription whose next
// run makes it, the run's day and the day the invoice is due, and what it
// comes to with its tax, in minor units of its currency.
type AutopayDue struct {
	Subscription uint64
	RunOn, DueOn string
	Total        int64
	Currency     string
}

// AutopayCharge is a charge autopay is to make: the invoice it pays
// (AutopayDue), the day it charges it, and the fee its method adds, in minor
// units of the invoice's currency.
type AutopayCharge struct {
	AutopayDue
	On  string
	Fee int64
}

// NextCharge is the soonest of dues that a, customer c's autopay, charges:
// on the day each is issued or on its due date, as a charges, with the fee
// its method adds, a card's or PayPal's, as paying online adds it, and none
// for a bank account, nor for a customer whose fees are waived. It is nil
// while autopay charges nothing, off or paused waiting for another method,
// and while nothing is due. Two on the same day are taken in the order
// given.
func (s *Service) NextCharge(c models.Customer, a *Autopay, dues []AutopayDue) *AutopayCharge {
	if a == nil || a.Status != models.AutopayOn || a.Method == nil {
		return nil
	}
	var next *AutopayCharge
	for _, d := range dues {
		on := d.RunOn
		if a.ChargeOn == models.ChargeOnDue {
			on = d.DueOn
		}
		if next == nil || on < next.On {
			next = &AutopayCharge{AutopayDue: d, On: on}
		}
	}
	if next != nil {
		next.Fee = FeeFor(s.paymentsFor(c), a.Method.Kind, next.Total)
	}
	return next
}
