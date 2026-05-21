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
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/billcycle/billcycle/models"
)

// Account is where a customer stands with the business, as the portal's
// overview and its account card show it: what they owe, in each currency
// they owe it in, the invoices that make it up, the soonest due first, when
// the next falls due and since when any is late, and their balance over the
// last year.
//
// A sent invoice is open until it is paid or voided. Void invoices are left
// out, as the portal leaves them out, but for the balance's history, which
// they raised until they were voided.
type Account struct {
	// Today is the day it is where the business is, which says what is late
	// and how long until the next is due, so that the page and the server
	// agree on it wherever the customer is.
	Today string
	// Currency is the customer's own: the one the balance is written in when
	// nothing is owed, and the history is drawn in.
	Currency string
	// Owed is what is left to pay of the open invoices in each currency they
	// are in, the customer's own first and the rest by code; empty when
	// nothing is owed. A customer is billed in one currency, but one who
	// chooses may have changed it since an invoice was sent, and nothing is
	// converted.
	Owed []Owed
	// Late is what is left to pay of the overdue ones, and Billed what the
	// invoices dated this year that are not void come to, paid or not, in
	// the same order, for admin's page of the customer.
	Late, Billed []Owed
	// Open are the open invoices, the soonest due first, with what of each
	// bank payments still clearing bring.
	Open []models.Invoice
	// NextDue is the soonest due day of the open invoices that is today or
	// still to come, and OverdueSince the longest gone by; each is "" when
	// there is none.
	NextDue, OverdueSince string
	// Overdue is how many open invoices are late.
	Overdue int
	// Invoiced is whether they have been sent an invoice that was not voided,
	// which a customer new to the portal has not.
	Invoiced bool
	// History is the balance over the last year.
	History History
}

// History is a customer's balance over a year, drawn as the mark draws it: up
// on the day an invoice is dated, and down on the day one is voided and on
// the day a payment towards one came in. It is in the customer's own
// currency, and invoices in any other are left out of it, as nothing is
// converted.
type History struct {
	// From and To are the year's first and last days: a year ago, and today.
	From, To string
	// Opening is the balance as From began, from everything before it.
	Opening int64
	// Steps are the moves within the year, the earliest first, each with the
	// balance after it. On a day what rose comes before what fell, so that an
	// invoice sent and paid on one day, as autopay pays, is drawn as a pulse,
	// as the mark draws it.
	Steps []Step
}

// Step is the balance after a move on a day.
type Step struct {
	On      string
	Balance int64
}

// Account is where customer c stands now. It reads their invoices once and
// works the rest out here, rather than in sums the database would give in a
// different type on each engine; a customer's invoices are never so many that
// it matters.
func (s *Service) Account(ctx context.Context, c models.Customer) (*Account, error) {
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).
		Select("id", "number", "title", "status", "issued_on", "due_on", "currency", "total", "amount_paid",
			"amount_clearing", "voided_at").
		Where("customer_id = ? AND status <> ?", c.ID, models.InvoiceDraft).
		Order("due_on").Order("id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the customer's invoices: %w", err)
	}
	// A payment counts on the day its money came in: a bank payment's, the day
	// it cleared, not the day it started, as it paid nothing until then, and
	// one still clearing, or returned, paid nothing at all. Account credit
	// counts on the day it was applied.
	var paid []share
	if err := s.db.WithContext(ctx).Model(&models.PaymentAllocation{}).
		Select("payment_allocations.invoice_id, payment_allocations.amount, CASE WHEN payment_allocations.applied_on "+
			"<> '' THEN payment_allocations.applied_on WHEN payments.cleared_on <> '' THEN payments.cleared_on "+
			"ELSE payments.received_on END AS received_on").
		Joins("JOIN payments ON payments.id = payment_allocations.payment_id").
		Where("payments.customer_id = ? AND payments.status NOT IN ?", c.ID, uncollected).Scan(&paid).Error; err != nil {
		return nil, fmt.Errorf("find what the customer paid: %w", err)
	}
	// A credit note's credit counts on the day it was applied, as a
	// payment's credit does.
	var credited []share
	if err := s.db.WithContext(ctx).Model(&models.CreditNoteAllocation{}).
		Select("credit_note_allocations.invoice_id, credit_note_allocations.amount, "+
			"credit_note_allocations.applied_on AS received_on").
		Joins("JOIN credit_notes ON credit_notes.id = credit_note_allocations.credit_note_id").
		Where("credit_notes.customer_id = ?", c.ID).Scan(&credited).Error; err != nil {
		return nil, fmt.Errorf("find the credit applied from the customer's credit notes: %w", err)
	}
	paid = append(paid, credited...)
	// What went back is paid taken back: it comes off each invoice's share
	// below zero, on the day it was given.
	var back []share
	if err := s.db.WithContext(ctx).Model(&models.RefundAllocation{}).
		Select("refund_allocations.invoice_id, refund_allocations.amount, refunds.refunded_on AS received_on").
		Joins("JOIN refunds ON refunds.id = refund_allocations.refund_id").
		Joins("JOIN payments ON payments.id = refunds.payment_id").
		Where("payments.customer_id = ?", c.ID).Scan(&back).Error; err != nil {
		return nil, fmt.Errorf("find what went back to the customer: %w", err)
	}
	for _, b := range back {
		b.Amount = -b.Amount
		paid = append(paid, b)
	}
	zone := s.zone()
	local := s.now().In(zone)
	today := local.Format(time.DateOnly)
	from, to, _ := s.period(WhenThisYear)
	a := &Account{Today: today, Currency: c.Currency, Open: []models.Invoice{}}
	owed, late, billed := map[string]int64{}, map[string]int64{}, map[string]int64{}
	for _, inv := range invs {
		if inv.Status == models.InvoiceVoid {
			continue
		}
		a.Invoiced = true
		if inv.IssuedOn >= from && inv.IssuedOn <= to {
			billed[inv.Currency] += inv.Total
		}
		if inv.Status != models.InvoiceDue {
			continue
		}
		a.Open = append(a.Open, inv)
		owed[inv.Currency] += inv.Balance()
		if inv.DueOn < today {
			a.Overdue++
			late[inv.Currency] += inv.Balance()
		}
	}
	// The open invoices are the soonest due first, so the late ones lead and
	// the first after them is the next due.
	if a.Overdue > 0 {
		a.OverdueSince = a.Open[0].DueOn
	}
	if a.Overdue < len(a.Open) {
		a.NextDue = a.Open[a.Overdue].DueOn
	}
	a.Owed, a.Late, a.Billed = inOrder(owed, c.Currency), inOrder(late, c.Currency), inOrder(billed, c.Currency)
	a.History = history(invs, paid, c.Currency, local.AddDate(-1, 0, 0).Format(time.DateOnly), today, zone)
	return a, nil
}

// share is how much a payment paid of one invoice, and the day it came in;
// or, below zero, how much of that went back, and the day it was given.
type share struct {
	InvoiceID  uint64
	Amount     int64
	ReceivedOn string
}

// inOrder is sums, first's currency first and the rest by their codes; empty,
// not nil, when there are none.
func inOrder(sums map[string]int64, first string) []Owed {
	out := make([]Owed, 0, len(sums))
	if total, ok := sums[first]; ok {
		out = append(out, Owed{Currency: first, Total: total})
	}
	for _, cur := range slices.Sorted(maps.Keys(sums)) {
		if cur != first {
			out = append(out, Owed{Currency: cur, Total: sums[cur]})
		}
	}
	return out
}

// move is a change to a balance on a day.
type move struct {
	on string
	by int64
}

// history is the balance in currency from from to today that invs make, and
// what paid tells of the payments towards them, where the business is in
// zone.
//
// An invoice dated ahead is owed from when it was sent, which was today or
// before, so it rises today at the latest, and the history ends at what is
// owed. One voided on the day it rose, or with no time of voiding kept, as
// an old record might be, never stood on the balance at a day's end, so is
// left out, as the portal leaves void invoices out. A payment comes off on
// the day it came in, or the day its invoice rose when it is said to have
// come in before, so that the balance never dips below what was owed; and
// what went back of one goes back on, on the day it was given.
func history(invs []models.Invoice, paid []share, currency, from, today string, zone *time.Location) History {
	var moves []move
	rose := make(map[uint64]string, len(invs))
	for _, inv := range invs {
		if inv.Currency != currency {
			continue
		}
		rise := min(inv.IssuedOn, today)
		rose[inv.ID] = rise
		if inv.Status != models.InvoiceVoid {
			moves = append(moves, move{on: rise, by: inv.Total})
			continue
		}
		voided := ""
		if inv.VoidedAt != nil {
			voided = min(inv.VoidedAt.In(zone).Format(time.DateOnly), today)
		}
		if voided > rise {
			moves = append(moves, move{on: rise, by: inv.Total}, move{on: voided, by: -inv.Total})
		}
	}
	for _, p := range paid {
		if rise, ok := rose[p.InvoiceID]; ok {
			moves = append(moves, move{on: max(min(p.ReceivedOn, today), rise), by: -p.Amount})
		}
	}
	slices.SortStableFunc(moves, func(x, y move) int { return cmp.Or(cmp.Compare(x.on, y.on), cmp.Compare(y.by, x.by)) })
	h := History{From: from, To: today, Steps: []Step{}}
	balance := int64(0)
	for _, m := range moves {
		balance += m.by
		if m.on < from {
			h.Opening = balance
			continue
		}
		h.Steps = append(h.Steps, Step{On: m.on, Balance: balance})
	}
	return h
}
