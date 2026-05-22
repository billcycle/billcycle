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

package creditnotes

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// ListOptions narrow and page the list: Customer is a customer's slug, for
// their page's Credit tab, or "" for every customer's credit notes.
type ListOptions struct {
	Customer      string
	Limit, Offset int
}

// Listed is a credit note as a list shows it: the credit note, its customer,
// and the shares of its credit invoices took, and those that went back to
// the customer, each the first first.
type Listed struct {
	Note     models.CreditNote
	Customer models.Customer
	Applied  []Applied
	Refunds  []Refunded
}

// Applied is a share of a credit note's credit an invoice took: the invoice,
// by its number; the day and the moment it was applied, and how much; who
// applied it, by name; and how it came to be applied, as the trail says it
// (payments.CreditAtSend, CreditAtIssue, CreditByStaff, CreditByCustomer),
// "" when the trail does not say.
type Applied struct {
	Invoice string
	On      string
	At      time.Time
	Amount  int64
	By      string
	How     string
}

// List is the credit notes o asks for, the newest first, as Credit notes
// and the customer's Credit tab list them, and how many there are in all.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Listed, int64, error) {
	q := s.db.WithContext(ctx).Model(&models.CreditNote{})
	if o.Customer != "" {
		c, err := customerBySlug(ctx, s.db, o.Customer)
		if err != nil {
			return nil, 0, err
		}
		q = q.Where("customer_id = ?", c.ID)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the credit notes: %w", err)
	}
	var notes []models.CreditNote
	if err := q.Order("issued_on DESC").Order("id DESC").Limit(o.Limit).Offset(o.Offset).Find(&notes).
		Error; err != nil {
		return nil, 0, fmt.Errorf("list the credit notes: %w", err)
	}
	out := make([]Listed, len(notes))
	if len(notes) == 0 {
		return out, total, nil
	}
	ids, owners := make([]uint64, len(notes)), make([]uint64, len(notes))
	for i, n := range notes {
		ids[i], owners[i] = n.ID, n.CustomerID
	}
	customers, err := customersOf(ctx, s.db, owners)
	if err != nil {
		return nil, 0, err
	}
	shares, err := sharesOf(ctx, s.db, ids)
	if err != nil {
		return nil, 0, err
	}
	back, err := refundsOf(ctx, s.db, ids)
	if err != nil {
		return nil, 0, err
	}
	for i, n := range notes {
		out[i] = Listed{Note: n, Customer: customers[n.CustomerID], Applied: shares[n.ID], Refunds: back[n.ID]}
	}
	return out, total, nil
}

// Sum is an amount in one currency, by its code.
type Sum struct {
	Currency string
	Amount   int64
}

// Figure is one of the list's figures: how many there are, and what they
// come to in each currency, the business's first, even at nothing, so that
// a figure always has an amount to say, and the others by code.
type Figure struct {
	Count   int64
	Amounts []Sum
}

// Figures are Credit notes' figures, whatever the tab: what this year's
// credit notes credit with their tax (Issued), less what voiding took back,
// as a void invoice bills nothing, so that one voided before any of it was
// used is not counted; what of that invoices took (Applied), and what went
// back to the customers (Refunded), each counting credit notes; and the
// account credit every customer holds now, in the currency they are billed
// in, whatever it came from, a credit note or a payment that left some over,
// counting the customers holding it (Held).
type Figures struct {
	Issued, Applied, Refunded, Held Figure
}

// Figures are the list's figures.
func (s *Service) Figures(ctx context.Context) (Figures, error) {
	from := s.Today()[:4] + "-01-01"
	var issued, applied, refunded []struct {
		Currency string
		Count    int64
		Amount   int64
	}
	if err := s.db.WithContext(ctx).Model(&models.CreditNote{}).
		Select("currency, COUNT(*) AS count, SUM(total - taken_back) AS amount").
		Where("issued_on >= ? AND total > taken_back", from).Group("currency").Scan(&issued).Error; err != nil {
		return Figures{}, fmt.Errorf("add up this year's credit notes: %w", err)
	}
	if err := s.db.WithContext(ctx).Model(&models.CreditNoteAllocation{}).
		Select("credit_notes.currency, COUNT(DISTINCT credit_notes.id) AS count, "+
			"SUM(credit_note_allocations.amount) AS amount").
		Joins("JOIN credit_notes ON credit_notes.id = credit_note_allocations.credit_note_id").
		Where("credit_notes.issued_on >= ?", from).Group("credit_notes.currency").Scan(&applied).Error; err != nil {
		return Figures{}, fmt.Errorf("add up the credit this year's credit notes paid: %w", err)
	}
	if err := s.db.WithContext(ctx).Model(&models.Refund{}).
		Select("credit_notes.currency, COUNT(DISTINCT credit_notes.id) AS count, SUM(refunds.amount) AS amount").
		Joins("JOIN credit_notes ON credit_notes.id = refunds.credit_note_id").
		Where("credit_notes.issued_on >= ?", from).Group("credit_notes.currency").Scan(&refunded).Error; err != nil {
		return Figures{}, fmt.Errorf("add up what went back of this year's credit notes: %w", err)
	}
	held, err := s.holdings(ctx)
	if err != nil {
		return Figures{}, err
	}
	currency := s.settings.Current().General.Currency
	out := Figures{}
	sums := map[string]int64{}
	for _, x := range issued {
		out.Issued.Count += x.Count
		sums[x.Currency] += x.Amount
	}
	out.Issued.Amounts = sorted(sums, currency)
	sums = map[string]int64{}
	for _, x := range applied {
		out.Applied.Count += x.Count
		sums[x.Currency] += x.Amount
	}
	out.Applied.Amounts = sorted(sums, currency)
	sums = map[string]int64{}
	for _, x := range refunded {
		out.Refunded.Count += x.Count
		sums[x.Currency] += x.Amount
	}
	out.Refunded.Amounts = sorted(sums, currency)
	sums = map[string]int64{}
	holding := map[uint64]bool{}
	for _, h := range held {
		holding[h.Customer.ID] = true
		sums[h.Customer.Currency] += h.Amount
	}
	out.Held.Count, out.Held.Amounts = int64(len(holding)), sorted(sums, currency)
	return out, nil
}

// sorted are sums as a figure gives them: currency's first, nothing when
// there is none in it, then the others by code.
func sorted(sums map[string]int64, currency string) []Sum {
	out := []Sum{{Currency: currency, Amount: sums[currency]}}
	for _, code := range slices.Sorted(maps.Keys(sums)) {
		if code != currency {
			out = append(out, Sum{Currency: code, Amount: sums[code]})
		}
	}
	return out
}

// Holding is account credit a customer holds, as Account credit lists it: a
// credit note's, or what payments left over, as one; the customer, in whose
// currency it is; how much it is; their next invoice, which it comes off,
// nil when none is coming; and the open invoice it can be applied to now,
// nil when they have none.
type Holding struct {
	Customer models.Customer
	Note     *models.CreditNote
	Amount   int64
	Next     *Next
	UseOn    *models.Invoice
}

// Holdings are the account credit customers hold, by customer, by name,
// what payments left over first and then each credit note's, the oldest
// first, as the credit is spent.
func (s *Service) Holdings(ctx context.Context) ([]Holding, error) {
	out, err := s.holdings(ctx)
	if err != nil || len(out) == 0 {
		return out, err
	}
	seen := map[uint64]bool{}
	var cs []models.Customer
	for _, h := range out {
		if !seen[h.Customer.ID] {
			seen[h.Customer.ID] = true
			cs = append(cs, h.Customer)
		}
	}
	next, err := s.nextOf(ctx, s.db, cs)
	if err != nil {
		return nil, err
	}
	on, err := s.needs.Credit.UseOn(ctx, cs)
	if err != nil {
		return nil, err
	}
	for i := range out {
		id := out[i].Customer.ID
		if n, ok := next[id]; ok {
			out[i].Next = &n
		}
		out[i].UseOn = on[id]
	}
	return out, nil
}

// holdings are the account credit customers hold, as Holdings lists it,
// without their next invoices or the invoices it can be applied to. Credit
// held in a currency other than the one its customer is billed in now is
// left out, as it cannot be spent.
func (s *Service) holdings(ctx context.Context) ([]Holding, error) {
	var payments []models.Payment
	if err := s.db.WithContext(ctx).Where("status IN ? AND unapplied > give_back", models.HoldingCredit).
		Order("id").Find(&payments).Error; err != nil {
		return nil, fmt.Errorf("find the account credit payments hold: %w", err)
	}
	var notes []models.CreditNote
	if err := s.db.WithContext(ctx).Where("status = ? AND unused > 0", models.CreditNoteOpen).
		Order("issued_on").Order("issued_at").Order("id").Find(&notes).Error; err != nil {
		return nil, fmt.Errorf("find the credit notes holding credit: %w", err)
	}
	var ids []uint64
	for _, p := range payments {
		ids = append(ids, p.CustomerID)
	}
	for _, n := range notes {
		ids = append(ids, n.CustomerID)
	}
	out := []Holding{}
	if len(ids) == 0 {
		return out, nil
	}
	customers, err := customersOf(ctx, s.db, ids)
	if err != nil {
		return nil, err
	}
	left := map[uint64]int64{}
	for _, p := range payments {
		if c := customers[p.CustomerID]; p.Currency == c.Currency {
			left[c.ID] += p.Credit()
		}
	}
	for id, amount := range left {
		out = append(out, Holding{Customer: customers[id], Amount: amount})
	}
	for i, n := range notes {
		if c := customers[n.CustomerID]; n.Currency == c.Currency {
			out = append(out, Holding{Customer: c, Note: &notes[i], Amount: n.Unused})
		}
	}
	// Each customer's rows together, by name; the sort keeps the order they
	// were added in, what payments left first and then the credit notes,
	// the oldest first, as the credit is spent.
	slices.SortStableFunc(out, func(a, b Holding) int {
		return cmp.Or(cmp.Compare(a.Customer.Name, b.Customer.Name), cmp.Compare(a.Customer.ID, b.Customer.ID))
	})
	return out, nil
}

// Next is a customer's next invoice, as the pages say it: the day the
// subscription of theirs that runs next makes it, and what it bills before
// tax.
type Next struct {
	On     string
	Amount int64
}

// nextOf is the next invoice of each of cs whose subscriptions make one, in
// the currency they are billed in, read through tx: the first of their
// subscriptions to run next, a paused one from the day it runs again; of
// two that run the same day, the first made. A run the worker has yet to
// make is made at its next look, so is today's. An archived customer's
// subscriptions wait, and make none.
func (s *Service) nextOf(ctx context.Context, tx *gorm.DB, cs []models.Customer) (map[uint64]Next, error) {
	ids := make([]uint64, 0, len(cs))
	byID := make(map[uint64]models.Customer, len(cs))
	for _, c := range cs {
		ids, byID[c.ID] = append(ids, c.ID), c
	}
	out := map[uint64]Next{}
	var subs []models.Subscription
	if err := tx.WithContext(ctx).Where("customer_id IN ? AND status IN ? AND next_run_on IS NOT NULL", ids,
		[]string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}).
		Order("id").Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("find the customers' next invoices: %w", err)
	}
	today := s.Today()
	for _, sub := range subs {
		c := byID[sub.CustomerID]
		on := subscriptions.NextOn(sub)
		if on == nil || c.ArchivedAt != nil || sub.Currency != c.Currency {
			continue
		}
		day := max(*on, today)
		if was, ok := out[c.ID]; !ok || day < was.On {
			out[c.ID] = Next{On: day, Amount: sub.Amount}
		}
	}
	return out, nil
}

// customersOf are the customers with ids, by ID, read through tx.
func customersOf(ctx context.Context, tx *gorm.DB, ids []uint64) (map[uint64]models.Customer, error) {
	var cs []models.Customer
	if err := tx.WithContext(ctx).Where("id IN ?", unique(ids)).Find(&cs).Error; err != nil {
		return nil, fmt.Errorf("find the credit notes' customers: %w", err)
	}
	out := make(map[uint64]models.Customer, len(cs))
	for _, c := range cs {
		out[c.ID] = c
	}
	return out, nil
}

// sharesOf are the shares of the credit of the credit notes with ids that
// invoices took, by credit note, the first first, each with how it came to
// be applied as the trail says it, read through tx.
func sharesOf(ctx context.Context, tx *gorm.DB, ids []uint64) (map[uint64][]Applied, error) {
	var rows []models.CreditNoteAllocation
	if err := tx.WithContext(ctx).Where("credit_note_id IN ?", ids).Order("applied_at").Order("id").
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("find the credit applied from the credit notes: %w", err)
	}
	out := map[uint64][]Applied{}
	if len(rows) == 0 {
		return out, nil
	}
	invs := make([]uint64, len(rows))
	for i, r := range rows {
		invs[i] = r.InvoiceID
	}
	numbers, err := numbersOf(ctx, tx, invs)
	if err != nil {
		return nil, err
	}
	hows, err := howsOf(ctx, tx, rows)
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		out[r.CreditNoteID] = append(out[r.CreditNoteID], Applied{
			Invoice: numbers[r.InvoiceID], On: r.AppliedOn, At: r.AppliedAt, Amount: r.Amount, By: r.AppliedBy,
			How: hows[i],
		})
	}
	return out, nil
}

// numbersOf are the numbers of the invoices with ids, by ID, read through tx.
func numbersOf(ctx context.Context, tx *gorm.DB, ids []uint64) (map[uint64]string, error) {
	var invs []models.Invoice
	if err := tx.WithContext(ctx).Select("id", "number").Where("id IN ?", unique(ids)).Find(&invs).
		Error; err != nil {
		return nil, fmt.Errorf("find the invoices the credit went to: %w", err)
	}
	out := make(map[uint64]string, len(invs))
	for _, inv := range invs {
		out[inv.ID] = numberOf(inv)
	}
	return out, nil
}

// unique is ids, each once.
func unique(ids []uint64) []uint64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}
