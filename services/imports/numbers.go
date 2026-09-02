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

package imports

import (
	"cmp"
	"context"
	"slices"
	"strconv"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
)

// Numbered is what numberPayments gave: how many payments it numbered, and
// the first and last numbers.
type Numbered struct {
	Count int    `json:"count"`
	First string `json:"first,omitempty"`
	Last  string `json:"last,omitempty"`
}

// numberPayments gives each payment the file leaves without a number one,
// as Invoices & quotes writes a payment's, in the order the payments came
// in: by the day each was received, then as the file lists them. Each
// takes the year it was received in. Where counts start again each year, a
// year's numbers go on after the highest the file gives that year; else
// they go on after the highest it gives at all. Only numbers that fit the
// form count, so a number given never equals one the file holds.
func numberPayments(pays []importfile.Payment, in settings.Invoicing) Numbered {
	form, digits := in.PaymentFormat, in.PaymentDigits
	highest := map[int]int64{}
	var unnumbered []int
	for i, p := range pays {
		if p.Number == "" {
			unnumbered = append(unnumbered, i)
			continue
		}
		if year, seq, ok := counters.Fit(form, digits, p.Number); ok {
			if !in.RestartEachYear {
				year = 0
			}
			highest[year] = max(highest[year], seq)
		}
	}
	slices.SortStableFunc(unnumbered, func(a, b int) int {
		return cmp.Or(cmp.Compare(pays[a].ReceivedOn, pays[b].ReceivedOn), cmp.Compare(pays[a].At, pays[b].At))
	})
	var out Numbered
	for _, i := range unnumbered {
		year, _ := strconv.Atoi(pays[i].ReceivedOn[:4])
		count := year
		if !in.RestartEachYear {
			count = 0
		}
		highest[count]++
		pays[i].Number = counters.Format(form, digits, year, highest[count])
		if out.Count == 0 {
			out.First = pays[i].Number
		}
		out.Count, out.Last = out.Count+1, pays[i].Number
	}
	return out
}

// fitting are the numbers among numbers that fit form at digits, lowest
// first by year and place.
func fitting(numbers []string, form string, digits int) []string {
	type fit struct {
		number string
		year   int
		seq    int64
	}
	var fits []fit
	for _, n := range numbers {
		if year, seq, ok := counters.Fit(form, digits, n); ok {
			fits = append(fits, fit{n, year, seq})
		}
	}
	slices.SortFunc(fits, func(a, b fit) int { return cmp.Or(cmp.Compare(a.year, b.year), cmp.Compare(a.seq, b.seq)) })
	out := make([]string, len(fits))
	for i, f := range fits {
		out[i] = f.number
	}
	return out
}

// moveCounters moves the counts of the invoices', the quotes', the credit
// notes' and the payments' numbers on from those the import brought,
// through tx, in the order Settings › Invoices & quotes lists them, and
// says where each goes on from: a kind with no number among what came
// leaves its count alone. A quote has its number from the day it is
// drafted, so every quote's moves the count. What a CSV file brings comes
// beside what BillCycle numbered itself, which stays counted as it is
// (counters' Beside).
func (w *work) moveCounters(ctx context.Context, tx *gorm.DB) error {
	var invoices, quotes, notes, payments []counters.Held
	for _, inv := range w.invoices {
		if inv.row.Number != nil {
			invoices = append(invoices, counters.Held{Number: *inv.row.Number, On: inv.row.IssuedOn})
		}
	}
	for _, q := range w.quotes {
		quotes = append(quotes, counters.Held{Number: q.row.Number, On: q.row.IssuedOn})
	}
	for _, n := range w.creditNotes {
		notes = append(notes, counters.Held{Number: n.row.Number, On: n.row.IssuedOn})
	}
	// A CSV file's payments were numbered by the count itself
	// (numberBeside), which counted them.
	if w.batch.CSV == nil {
		for _, p := range w.payments {
			payments = append(payments, counters.Held{Number: p.row.Number, On: p.row.ReceivedOn})
		}
	}
	for _, kind := range []struct {
		name string
		held []counters.Held
	}{
		{models.CounterInvoice, invoices}, {models.CounterQuote, quotes}, {models.CounterCreditNote, notes},
		{models.CounterPayment, payments},
	} {
		if len(kind.held) == 0 {
			continue
		}
		moved, err := w.moveCounter(ctx, tx, kind.name, kind.held)
		if err != nil {
			return err
		}
		w.moved = append(w.moved, moved)
		w.warnNumbers(moved, len(kind.held))
	}
	return nil
}

// warnNumbers says where moved, the count of held numbers, goes on from:
// the next number after the highest that fits, or, when none does, the
// next as it was set; and how many did not fit, and which.
func (w *work) warnNumbers(moved counters.Moved, held int) {
	x := &Warning{Code: WarnNextNumber, Count: held, Values: map[string]string{
		"kind": moved.Kind, "last": moved.Last, "next": moved.Next,
	}}
	if moved.Last == "" {
		x.Code = WarnNoNumberFits
		delete(x.Values, "last")
	}
	if moved.Misfits > 0 {
		x.Values["misfits"] = strconv.Itoa(moved.Misfits)
		x.Values["first_misfit"], x.Values["last_misfit"] = moved.FirstMisfit, moved.LastMisfit
	}
	w.warnings = append(w.warnings, x)
}

// moveCounter moves the count of the kind named on from held, the numbers
// of that kind the import brought, through tx.
func (w *work) moveCounter(ctx context.Context, tx *gorm.DB, name string, held []counters.Held) (counters.Moved,
	error) {
	if w.batch.CSV == nil {
		return w.s.uses.Counters.Imported(ctx, tx, name, held)
	}
	moved, _, err := w.s.uses.Counters.Beside(ctx, tx, name, held, 0)
	return moved, err
}
