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

package invoices_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// item is a line of quantity at price, taxed or not.
func item(desc string, quantity, price int64, taxed bool) invoices.LineInput {
	return invoices.LineInput{Description: desc, Quantity: quantity, UnitPrice: price, Taxable: taxed}
}

// percentOff and amountOff are discounts.
func percentOff(percent int) invoices.LineInput {
	return invoices.LineInput{Kind: models.LineDiscount, Description: "Discount", DiscountPercent: percent}
}

func amountOff(amount int64) invoices.LineInput {
	return invoices.LineInput{Kind: models.LineDiscount, Description: "Discount", DiscountAmount: amount}
}

// worked is the part of a Worked a test compares, as text.
func worked(w invoices.Worked) string {
	ts := make([]string, 0, len(w.Taxes))
	for _, x := range w.Taxes {
		ts = append(ts, fmt.Sprintf("%s %s/%s%s %d on %d = %d", x.Kind, x.Region, x.Town, x.Name, x.Rate, x.Base, x.Amount))
	}
	return fmt.Sprintf("lines %v; subtotal %d; taxes %v = %d; total %d; none %q by %q; including %v",
		w.Lines, w.Subtotal, ts, w.TaxTotal, w.Total, w.None, w.By, w.IncludingTax)
}

// A draft's totals are its lines', with the tax its customer pays on the
// taxable part: each rate a line of its own, on what is taxable after the
// discounts' shares.
func TestWorkOut(t *testing.T) {
	tests := []struct {
		name string
		// setup changes the world before the draft is worked out, and
		// returns the slug of who it is to.
		setup func(t *testing.T, w *world) string
		lines []invoices.LineInput
		want  string
	}{
		{
			name:  "to a customer in Burlington, who pays Vermont's rate and the town's",
			setup: func(t *testing.T, w *world) string { return w.kestrel(t).Slug },
			want: "lines [120000 124000 -24400]; subtotal 219600; " +
				"taxes [state VT/ 6000 on 111600 = 6696 local VT/Burlington 1000 on 111600 = 1116] = 7812; total 227412; " +
				`none "" by "location"; including false`,
		},
		{
			name:  "before a customer is chosen, without tax",
			setup: func(*testing.T, *world) string { return "" },
			want:  `lines [120000 124000 -24400]; subtotal 219600; taxes [] = 0; total 219600; none "no_customer" by ""; including false`,
		},
		{
			name: "to an exempt customer",
			setup: func(t *testing.T, w *world) string {
				return w.customer(t, "Grange Hall", "Burlington", "VT", func(c *models.Customer) { c.TaxExempt = true }).Slug
			},
			want: `lines [120000 124000 -24400]; subtotal 219600; taxes [] = 0; total 219600; none "exempt" by "location"; including false`,
		},
		{
			name:  "to a customer in a state the business does not collect in",
			setup: func(t *testing.T, w *world) string { return w.customer(t, "Granite Works", "Concord", "NH").Slug },
			want:  `lines [120000 124000 -24400]; subtotal 219600; taxes [] = 0; total 219600; none "not_registered" by "location"; including false`,
		},
		{
			name: "to an archived customer, as their draft still has them",
			setup: func(t *testing.T, w *world) string {
				return w.customer(t, "Old Mill", "Burlington", "VT", func(c *models.Customer) { c.ArchivedAt = &now }).Slug
			},
			want: "lines [120000 124000 -24400]; subtotal 219600; " +
				"taxes [state VT/ 6000 on 111600 = 6696 local VT/Burlington 1000 on 111600 = 1116] = 7812; total 227412; " +
				`none "" by "location"; including false`,
		},
		{
			// The tax is taken out of the taxed 1,116.00 rather than added:
			// 1,042.99 and 73.01 of tax, the town's share what rounding
			// leaves after the state's.
			name: "with prices that include the tax",
			setup: func(t *testing.T, w *world) string {
				w.rules.v.Taxes.Prices = "including_tax"
				return w.kestrel(t).Slug
			},
			want: "lines [120000 124000 -24400]; subtotal 212299; " +
				"taxes [state VT/ 6000 on 104299 = 6258 local VT/Burlington 1000 on 104299 = 1043] = 7301; total 219600; " +
				`none "" by "location"; including true`,
		},
		{
			name: "rounded on each line, two quarters each taxed 1.5 cents",
			setup: func(t *testing.T, w *world) string {
				w.rules.v.Taxes.Rounding = "line"
				return w.customer(t, "Capitol Grounds", "Montpelier", "VT").Slug
			},
			lines: []invoices.LineInput{item("Sticker", 1000, 25, true), item("Sticker", 1000, 25, true)},
			want:  `lines [25 25]; subtotal 50; taxes [state VT/ 6000 on 50 = 4] = 4; total 54; none "" by "location"; including false`,
		},
		{
			name:  "rounded on the total, the same two quarters",
			setup: func(t *testing.T, w *world) string { return w.customer(t, "Capitol Grounds", "Montpelier", "VT").Slug },
			lines: []invoices.LineInput{item("Sticker", 1000, 25, true), item("Sticker", 1000, 25, true)},
			want:  `lines [25 25]; subtotal 50; taxes [state VT/ 6000 on 50 = 3] = 3; total 53; none "" by "location"; including false`,
		},
		{
			name: "the one-rate way",
			setup: func(t *testing.T, w *world) string {
				w.rules.v.Taxes.By = "one_rate"
				if _, err := w.taxes.AddRate(t.Context(), sam, taxes.RateInput{Name: "Sales tax", Rate: "8.25", Default: true}); err != nil {
					t.Fatal(err)
				}
				return w.customer(t, "Granite Works", "Concord", "NH").Slug
			},
			lines: []invoices.LineInput{item("Workstation", 1000, 10000, true)},
			want:  `lines [10000]; subtotal 10000; taxes [rate /Sales tax 8250 on 10000 = 825] = 825; total 10825; none "" by "one_rate"; including false`,
		},
		{
			name:  "a discount under one taxed line, that line's alone",
			setup: func(t *testing.T, w *world) string { return w.customer(t, "Capitol Grounds", "Montpelier", "VT").Slug },
			lines: []invoices.LineInput{item("Workstation", 1000, 10000, true), percentOff(10000), item("Design", 1000, 5000, false)},
			want:  `lines [10000 -1000 5000]; subtotal 14000; taxes [state VT/ 6000 on 9000 = 540] = 540; total 14540; none "" by "location"; including false`,
		},
		{
			name:  "a discount on untaxed lines, which lowers no tax",
			setup: func(t *testing.T, w *world) string { return w.customer(t, "Capitol Grounds", "Montpelier", "VT").Slug },
			lines: []invoices.LineInput{item("Design", 1000, 10000, false), percentOff(50000), item("Workstation", 1000, 10000, true)},
			want:  `lines [10000 -5000 10000]; subtotal 15000; taxes [state VT/ 6000 on 10000 = 600] = 600; total 15600; none "" by "location"; including false`,
		},
		{
			name:  "an amount off more than the lines above, which takes them to nothing",
			setup: func(*testing.T, *world) string { return "" },
			lines: []invoices.LineInput{item("Design", 1000, 5000, false), amountOff(9000), item("Hosting", 1000, 2000, false)},
			want:  `lines [5000 -5000 2000]; subtotal 2000; taxes [] = 0; total 2000; none "no_customer" by ""; including false`,
		},
		{
			name:  "a discount at the top, with nothing above it to take off",
			setup: func(*testing.T, *world) string { return "" },
			lines: []invoices.LineInput{percentOff(10000), item("Design", 1000, 5000, false)},
			want:  `lines [0 5000]; subtotal 5000; taxes [] = 0; total 5000; none "no_customer" by ""; including false`,
		},
		{
			name:  "a quantity in thousandths, rounded half up",
			setup: func(*testing.T, *world) string { return "" },
			lines: []invoices.LineInput{item("Support", 1500, 3333, false)},
			want:  `lines [5000]; subtotal 5000; taxes [] = 0; total 5000; none "no_customer" by ""; including false`,
		},
		{
			name: "no taxable lines, the rates on nothing",
			setup: func(t *testing.T, w *world) string {
				return w.kestrel(t).Slug
			},
			lines: []invoices.LineInput{item("Design", 1000, 5000, false)},
			want: "lines [5000]; subtotal 5000; " +
				"taxes [state VT/ 6000 on 0 = 0 local VT/Burlington 1000 on 0 = 0] = 0; total 5000; " +
				`none "" by "location"; including false`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			in := redesign(&models.Customer{Slug: tt.setup(t, w)})
			if tt.lines != nil {
				in.Lines = tt.lines
			}
			got, err := w.svc.WorkOut(t.Context(), in)
			if err != nil {
				t.Fatal(err)
			}
			if worked(got) != tt.want {
				t.Errorf("worked out\n%s\nwant\n%s", worked(got), tt.want)
			}
		})
	}
}

// A draft comes to ten billion at most, a line or the lines together; a
// draft that cannot be worked out says why.
func TestWorkOutRefuses(t *testing.T) {
	big := int64(99_999_999_999)
	tests := []struct {
		name  string
		in    func(c string) invoices.Input
		field string
		says  string
	}{
		{"a line past ten billion", func(c string) invoices.Input {
			return invoices.Input{Customer: c, IssuedOn: today, Lines: []invoices.LineInput{item("Everything", 1_000_000_000, big, false)}}
		}, "lines", "An invoice comes to 10,000,000,000.00 at most."},
		{"lines past ten billion together", func(c string) invoices.Input {
			ls := slices.Repeat([]invoices.LineInput{item("A lot", 1000, big, false)}, 11)
			return invoices.Input{Customer: c, IssuedOn: today, Lines: ls}
		}, "lines", "An invoice comes to 10,000,000,000.00 at most."},
		{"a customer nobody has", func(string) invoices.Input {
			return invoices.Input{Customer: "nobody", IssuedOn: today}
		}, "customer", `There is no customer "nobody".`},
		{"a draft with no date", func(c string) invoices.Input {
			return invoices.Input{Customer: c}
		}, "issued_on", "The invoice needs the day it is dated."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			_, err := w.svc.WorkOut(t.Context(), tt.in(w.kestrel(t).Slug))
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q (%s), want %q (%s)", e.Code, e.Message, field, tt.says, tt.field)
			}
		})
	}
}

// brokenTaxes is a tax engine whose database is gone.
type brokenTaxes struct{}

func (brokenTaxes) For(context.Context, taxes.Place, bool, string) (taxes.Result, error) {
	return taxes.Result{}, errors.New("the rates are unreadable")
}

// A tax engine that fails is a failure of the draft's totals, said as one,
// and nothing is saved.
func TestWorkOutWhenTheRatesCannotBeRead(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	svc := invoices.New(w.db, w.rules, brokenTaxes{}, w.sending, invoices.Options{}, testsupport.Logger())
	if _, err := svc.WorkOut(t.Context(), redesign(c)); err == nil || err.Error() != "find the tax rates: the rates are unreadable" {
		t.Errorf("WorkOut = %v, want the rates' failure", err)
	}
	before := w.snapshot(t)
	if _, err := svc.Create(t.Context(), sam, redesign(c)); err == nil || err.Error() != "find the tax rates: the rates are unreadable" {
		t.Errorf("Create = %v, want the rates' failure", err)
	}
	if w.snapshot(t) != before {
		t.Error("a draft whose totals failed was saved")
	}
}

// Today is the day it is where the business is, and in UTC when the
// business's time zone is not one.
func TestToday(t *testing.T) {
	w := newWorld(t)
	w.clock = time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	if got := w.svc.Today(); got != "2026-12-08" {
		t.Errorf("Today = %s in New York, want 2026-12-08", got)
	}
	w.rules.v.General.TimeZone = "Nowhere/Atlantis"
	if got := w.svc.Today(); got != "2026-12-09" {
		t.Errorf("Today = %s with no time zone, want 2026-12-09", got)
	}
}
