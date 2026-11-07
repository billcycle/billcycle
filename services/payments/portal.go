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
	"errors"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
)

// Theirs is a payment as the portal lists it to the customer it came from:
// the payment, and the numbers of the invoices it paid, in the order it was
// shared between them.
type Theirs struct {
	Payment  models.Payment
	Invoices []string
}

// Paying is what the portal's Payments page shows a customer of their own:
// what they paid this year, in each currency, their own first, and in how
// many payments, how many of those autopay made, and what card fees came to
// in them; every payment whose money came in, the latest first; and their
// account credit, with the invoice it can be used on.
//
// What they paid is what they paid in all, a processing fee included, as the
// customer sees it go: admin's figures leave the fee out, as the business's
// money, but the customer paid it.
type Paying struct {
	PaidThisYear []Sum
	ThisYear     int64
	// AutopayThisYear is how many of this year's payments autopay made.
	AutopayThisYear int64
	// FeesThisYear is what the card fees on this year's payments came to,
	// in the customer's own currency first, as PaidThisYear is, nothing when
	// none was charged in it, then in each other one was charged in. PayPal's
	// fee is no card's: each payment says it, and the figure leaves it out.
	FeesThisYear []Sum
	Payments     []Theirs
	// Credit is the customer's account credit, with the payments it is held
	// on, the oldest first.
	Credit *Credit
	// UseOn is the invoice the credit can be used on, as the page offers it:
	// of theirs owed in the credit's currency, the one due first, as the
	// portal lists them, that can still be paid something now, which one a
	// bank payment clearing pays all of cannot. It is nil with no credit, or
	// with no invoice that can take any.
	UseOn *models.Invoice
}

// Portal is customer c's payments, as the portal's Payments page shows them
// (Paying). Only a payment whose money came in is theirs to see: one still
// clearing has no receipt yet, and a try that failed paid nothing. Every one
// is listed, however long ago, as the drawing's list has no pages: a
// customer's payments are a few a month at most.
func (s *Service) Portal(ctx context.Context, c models.Customer) (*Paying, error) {
	var ps []models.Payment
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND status IN ?", c.ID, collected).
		Order("received_on DESC").Order("id DESC").Find(&ps).Error; err != nil {
		return nil, fmt.Errorf("list the customer's payments: %w", err)
	}
	paid, err := invoicesPaid(ctx, s.db, ps)
	if err != nil {
		return nil, err
	}
	year, _ := s.since(WhenThisYear)
	sums, fees := map[string]int64{}, map[string]int64{}
	out := &Paying{Payments: make([]Theirs, 0, len(ps))}
	for _, p := range ps {
		if p.ReceivedOn >= year[0] && p.ReceivedOn <= year[1] {
			sums[p.Currency] += p.Gross()
			out.ThisYear++
			if p.Autopay {
				out.AutopayThisYear++
			}
			// Only a currency a card fee was charged in is named, so that
			// one paid in without a fee is no line of nothing.
			if p.Fee > 0 && p.Method == models.MethodCard {
				fees[p.Currency] += p.Fee
			}
		}
		// Never nil, so that a payment that went to no invoice (all of it to
		// account credit, say) lists none rather than nothing.
		out.Payments = append(out.Payments, Theirs{Payment: p, Invoices: append([]string{}, paid[p.ID]...)})
	}
	// A customer is billed in one currency, fixed at their first invoice;
	// one not billed yet has none, and is shown the business's.
	first := c.Currency
	if first == "" {
		first = s.settings.Current().General.Currency
	}
	out.PaidThisYear, out.FeesThisYear = inOrder(sums, first), inOrder(fees, first)
	if out.Credit, err = s.CreditOf(ctx, c); err != nil {
		return nil, err
	}
	if out.Credit.Amount > 0 {
		on, err := s.UseOn(ctx, []models.Customer{c})
		if err != nil {
			return nil, err
		}
		out.UseOn = on[c.ID]
	}
	return out, nil
}

// UseOn is the invoice each of the customers cs can use their account credit
// on now, by the customer's ID, as the portal's Payments page offers it
// (Paying.UseOn) and staff's pages offer to apply it: the one due first of
// those they owe in the currency they are billed in, which is the credit's,
// that can be paid any more of now. A customer with none is left out.
func (s *Service) UseOn(ctx context.Context, cs []models.Customer) (map[uint64]*models.Invoice, error) {
	out := map[uint64]*models.Invoice{}
	if len(cs) == 0 {
		return out, nil
	}
	billedIn := make(map[uint64]string, len(cs))
	ids := make([]uint64, len(cs))
	for i, c := range cs {
		billedIn[c.ID], ids[i] = c.Currency, c.ID
	}
	var owed []models.Invoice
	if err := s.db.WithContext(ctx).Where("customer_id IN ? AND status = ?", ids, models.InvoiceDue).
		Order("due_on").Order("id").Find(&owed).Error; err != nil {
		return nil, fmt.Errorf("find an invoice to use the credit on: %w", err)
	}
	for i := range owed {
		inv := &owed[i]
		if _, found := out[inv.CustomerID]; !found && inv.Currency == billedIn[inv.CustomerID] && inv.Payable() > 0 {
			out[inv.CustomerID] = inv
		}
	}
	return out, nil
}

// PortalReceipt is the receipt of the payment numbered number, drawn as its
// PDF, as the portal offers it to customer c: only one of theirs whose money
// came in, as Portal lists them. Any other number is not found, whoever's it
// is, so that a customer learns nothing of anybody else's payments.
func (s *Service) PortalReceipt(ctx context.Context, c models.Customer, number string) (*documents.File, error) {
	p, err := theirs(s.db.WithContext(ctx), c, number)
	if err != nil {
		return nil, err
	}
	return s.drawReceipt(ctx, s.db, p, 0)
}

// PortalPayment is customer c's payment numbered number as the page after
// paying shows it: what it paid, how, and where its receipt went. Only one
// they paid online has that page, as only it was made there: one staff
// recorded is on the portal's Payments page, with its receipt. A bank
// payment has it while it clears too, the page saying it is on its way; one
// the bank returned paid nothing, and has none. Any other number is not
// found, as PortalReceipt's is.
func (s *Service) PortalPayment(ctx context.Context, c models.Customer, number string) (*Found, error) {
	p, err := theirs(s.db.WithContext(ctx).Where("provider <> ?", ""), c, number, models.PaymentPending)
	if err != nil {
		return nil, err
	}
	return s.with(ctx, s.db, p)
}

// theirs is customer c's payment numbered number whose money came in, or
// whose status is one of also, found through q, which may narrow it further;
// not found when there is none.
func theirs(q *gorm.DB, c models.Customer, number string, also ...string) (models.Payment, error) {
	var p models.Payment
	statuses := append(slices.Clone(collected), also...)
	err := q.Where("number = ? AND customer_id = ? AND status IN ?", strings.TrimSpace(number), c.ID, statuses).
		Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, apierr.NotFound("There is no payment %s.", number)
	}
	if err != nil {
		return p, fmt.Errorf("find the payment: %w", err)
	}
	return p, nil
}

// invoicesPaid is the numbers of the invoices each of ps paid as it came in,
// by payment, in the order each was shared between them, read through tx in
// one statement for the lot, as its receipt names them: what its account
// credit paid later is not. A payment pays only invoices that were sent, and
// so numbered.
func invoicesPaid(ctx context.Context, tx *gorm.DB, ps []models.Payment) (map[uint64][]string, error) {
	out := make(map[uint64][]string, len(ps))
	if len(ps) == 0 {
		return out, nil
	}
	ids := make([]uint64, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	var rows []struct {
		PaymentID uint64
		Number    string
	}
	if err := tx.WithContext(ctx).Model(&models.PaymentAllocation{}).
		Select("payment_allocations.payment_id, invoices.number").
		Joins("JOIN invoices ON invoices.id = payment_allocations.invoice_id").
		Where("payment_allocations.payment_id IN ? AND payment_allocations.from_credit = ? AND "+
			"invoices.number IS NOT NULL", ids, false).
		Order("payment_allocations.id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find the invoices the payments paid: %w", err)
	}
	for _, r := range rows {
		out[r.PaymentID] = append(out[r.PaymentID], r.Number)
	}
	return out, nil
}
