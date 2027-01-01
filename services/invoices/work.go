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
	"math/big"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/taxes"
)

// NoCustomer is why a draft has no tax before it has a customer, whose
// address says which rates it takes.
const NoCustomer = "no_customer"

// maxAmount is the most an invoice comes to: ten billion in major units, in
// minor units. Within it, the tax engine's sums of amount times rate never
// overflow.
const maxAmount int64 = 1_000_000_000_000

// Worked is a draft's totals as its lines and its customer's rates make
// them.
type Worked struct {
	// Lines are what each line comes to, in the order of the lines: a
	// discount's below zero.
	Lines []int64
	// Subtotal is what the lines come to before tax, TaxTotal the tax, and
	// Total the two together. With prices that include the tax, the tax is
	// taken out of the lines rather than added to them, so Subtotal is what
	// they come to without it.
	Subtotal int64
	Taxes    []Tax
	TaxTotal int64
	Total    int64
	// None is why there is no tax, as the tax engine says it, or NoCustomer
	// before the draft has a customer; "" when there are rates.
	None string
	// By is how the rates were found (taxes.tax_by), which the editor says
	// under them.
	By string
	// IncludingTax says the prices include the tax (taxes.tax_prices).
	IncludingTax bool
	// Monthly is what the items billed every month come to, before tax,
	// which none of the sums above count: a quote shows it as it is, and
	// each invoice that later bills it is taxed on its own day. An
	// invoice's lines are billed once, so it has none.
	Monthly int64
}

// Tax is one of the customer's rates on the taxable lines, each a line of
// its own under the subtotal: what it is named by (taxes.Applied), its rate
// in thousandths of a percent, what it is on, what it comes to, and the
// number it is collected under. With no taxable lines, it is on nothing and
// comes to nothing.
type Tax struct {
	Kind, Region, Town, Name string
	Rate                     int
	Base, Amount             int64
	Registration             string
}

// work works out the totals of lines, setting each line's Amount, for a
// draft to c dated issuedOn. c is nil before a customer is chosen, which
// leaves the tax to wait for one.
//
// An item comes to its quantity times its price. A discount takes a percent
// of everything above it, or an amount, never more than everything above it
// comes to; so a discount under one line, at the top, is that line's alone,
// and one at the foot is the whole invoice's. It lowers what is taxable by
// the same share it takes of everything above it. An item billed every month
// is apart from all of it, counted in Monthly alone: what is above a
// discount, what is taxed and the totals are the lines billed once.
func (s *Service) work(ctx context.Context, c *models.Customer, issuedOn string, lines []line) (Worked, error) {
	w := Worked{Lines: make([]int64, len(lines))}
	// above is everything above the line so far, and taxable its taxable
	// part; taxed are the taxable amounts the tax engine is given, a
	// discount's share as a line below zero.
	var above, taxable int64
	var taxed []int64
	for i := range lines {
		l := &lines[i].InvoiceLine
		if lines[i].monthly {
			amount, ok := mulDiv(l.Quantity, l.UnitPrice, 1000)
			if !ok || w.Monthly+amount > maxAmount {
				return Worked{}, tooMuch()
			}
			l.Amount = amount
			w.Monthly += amount
			w.Lines[i] = amount
			continue
		}
		switch l.Kind {
		case models.LineItem:
			amount, ok := mulDiv(l.Quantity, l.UnitPrice, 1000)
			if !ok {
				return Worked{}, tooMuch()
			}
			l.Amount = amount
			if l.Taxable {
				taxable += amount
				taxed = append(taxed, amount)
			}
		case models.LineDiscount:
			off := l.DiscountAmount
			if l.DiscountPercent != 0 {
				off, _ = mulDiv(above, int64(l.DiscountPercent), wholePercent)
			}
			off = min(off, above)
			if off > 0 && taxable > 0 {
				share, _ := mulDiv(off, taxable, above)
				taxable -= share
				taxed = append(taxed, -share)
			}
			l.Amount = -off
		}
		above += l.Amount
		if above > maxAmount {
			return Worked{}, tooMuch()
		}
		w.Lines[i] = l.Amount
	}
	w.Subtotal = above
	if c == nil {
		w.None = NoCustomer
	} else {
		place := taxes.Place{Country: c.Country, Region: c.Region, City: c.City, TaxID: c.TaxID}
		r, err := s.taxes.For(ctx, place, c.TaxExempt, issuedOn)
		if err != nil {
			return Worked{}, fmt.Errorf("find the tax rates: %w", err)
		}
		how := taxes.HowFor(s.settings.Current().Taxes)
		w.None, w.By, w.IncludingTax = r.None, r.By, how.IncludingTax
		rates := make([]int, len(r.Rates))
		for i, a := range r.Rates {
			rates[i] = a.Rate
		}
		worked := taxes.Amounts(taxed, rates, how)
		for i, a := range r.Rates {
			w.Taxes = append(w.Taxes, Tax{
				Kind: a.Kind, Region: a.Region, Town: a.Town, Name: a.Name, Rate: a.Rate,
				Base: worked.Net, Amount: worked.Taxes[i], Registration: a.Registration,
			})
			w.TaxTotal += worked.Taxes[i]
		}
	}
	w.Total = w.Subtotal + w.TaxTotal
	if w.IncludingTax {
		w.Total = w.Subtotal
		w.Subtotal -= w.TaxTotal
	}
	return w, nil
}

// tooMuch is the refusal of a draft whose lines come to more than an
// invoice can.
func tooMuch() error {
	return invalid("lines", "An invoice comes to 10,000,000,000.00 at most.")
}

// mulDiv is a times b divided by d, rounded half up as the tax engine
// rounds, worked out in as many digits as it needs; false when it comes to
// more than maxAmount. Neither a nor b is ever below zero, and d is above it.
func mulDiv(a, b, d int64) (int64, bool) {
	n := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	n.Add(n, big.NewInt(d/2)).Quo(n, big.NewInt(d))
	if n.Cmp(big.NewInt(maxAmount)) > 0 {
		return 0, false
	}
	return n.Int64(), true
}
