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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/invoices"
)

// Each part of a draft that cannot be kept is refused, saying which part
// and why, so that the editor shows it under that field.
func TestADraftThatCannotBeKept(t *testing.T) {
	long := strings.Repeat("x", 256)
	tests := []struct {
		name  string
		edit  func(in *invoices.Input)
		field string
		says  string
	}{
		{"an address that is not one", func(in *invoices.Input) { in.SendTo = []string{"billing@kestrel"} },
			"send_to", `"billing@kestrel" is not an email address.`},
		{"an address too long to deliver to", func(in *invoices.Input) {
			in.SendTo = []string{strings.Repeat("a", 250) + "@kestrel.example"}
		}, "send_to", "That address is too long to be delivered to."},
		{"more addresses than an invoice goes to", func(in *invoices.Input) {
			in.SendTo = nil
			for i := range 21 {
				in.SendTo = append(in.SendTo, strings.Repeat("a", i+1)+"@kestrel.example")
			}
		}, "send_to", "An invoice can go to 20 addresses at most."},
		{"a title too long", func(in *invoices.Input) { in.Title = long }, "title", "That is too long: 255 characters at most."},
		{"a title that is not text", func(in *invoices.Input) { in.Title = "Web\xffsite" }, "title", "That is not text."},
		{"no date", func(in *invoices.Input) { in.IssuedOn = "  " }, "issued_on", "The invoice needs the day it is dated."},
		{"a date that is not one", func(in *invoices.Input) { in.IssuedOn = "12/08/2026" },
			"issued_on", `"12/08/2026" is not a date, written as 2026-12-31.`},
		{"terms below 0", func(in *invoices.Input) { in.TermsDays = -1 }, "terms_days", "Terms are 0 to 365 days."},
		{"terms past a year", func(in *invoices.Input) { in.TermsDays = 366 }, "terms_days", "Terms are 0 to 365 days."},
		{"a due date that is not one", func(in *invoices.Input) { in.DueOn = "soon" },
			"due_on", `"soon" is not a date, written as 2026-12-31.`},
		{"due before it is dated", func(in *invoices.Input) { in.DueOn = "2026-12-07" },
			"due_on", "An invoice cannot be due before the day it is dated."},
		{"a note too long", func(in *invoices.Input) { in.Note = strings.Repeat("x", 1001) }, "note", "That is too long: 1000 characters at most."},
		{"a note that is not text", func(in *invoices.Input) { in.Note = "\xff" }, "note", "That is not text."},
		{"terms text too long", func(in *invoices.Input) { in.TermsText = strings.Repeat("x", 1001) },
			"terms_text", "That is too long: 1000 characters at most."},
		{"more lines than anybody reads", func(in *invoices.Input) {
			in.Lines = slices.Repeat([]invoices.LineInput{item("Design", 1000, 100, false)}, 201)
		}, "lines", "An invoice can have 200 lines at most."},
		{"a line that says nothing of what it is for", func(in *invoices.Input) { in.Lines[1].Description = " " },
			"lines.1.description", "Say what line 2 is for."},
		{"a line's description too long", func(in *invoices.Input) { in.Lines[0].Description = long },
			"lines.0.description", "That is too long: 255 characters at most."},
		{"a line's details too long", func(in *invoices.Input) { in.Lines[0].Details = strings.Repeat("x", 2001) },
			"lines.0.details", "That is too long: 2000 characters at most."},
		{"a quantity of nothing", func(in *invoices.Input) { in.Lines[0].Quantity = 0 },
			"lines.0.quantity", "A quantity is above 0, and a million at most."},
		{"a quantity past a million", func(in *invoices.Input) { in.Lines[0].Quantity = 1_000_000_001 },
			"lines.0.quantity", "A quantity is above 0, and a million at most."},
		{"a price below 0", func(in *invoices.Input) { in.Lines[0].UnitPrice = -1 },
			"lines.0.unit_price", "A price is never below 0: take money off with a discount."},
		{"a price past what a product may cost", func(in *invoices.Input) { in.Lines[0].UnitPrice = 100_000_000_000 },
			"lines.0.unit_price", "That price is too large."},
		{"a discount of a percent and an amount", func(in *invoices.Input) { in.Lines[2].DiscountAmount = 500 },
			"lines.2.discount", "A discount is a percent or an amount, not both."},
		{"a discount past 100%", func(in *invoices.Input) { in.Lines[2].DiscountPercent = 100_001 },
			"lines.2.discount", "A discount is more than 0%, and 100% at most."},
		{"a discount below 0%", func(in *invoices.Input) { in.Lines[2].DiscountPercent = -1 },
			"lines.2.discount", "A discount is more than 0%, and 100% at most."},
		{"a discount of an amount below 0", func(in *invoices.Input) {
			in.Lines[2].DiscountPercent, in.Lines[2].DiscountAmount = 0, -1
		}, "lines.2.discount", "A discount is an amount above 0."},
		{"a discount of an amount too large", func(in *invoices.Input) {
			in.Lines[2].DiscountPercent, in.Lines[2].DiscountAmount = 0, 100_000_000_000
		}, "lines.2.discount", "That discount is too large."},
		{"a discount of nothing", func(in *invoices.Input) { in.Lines[2].DiscountPercent = 0 },
			"lines.2.discount", "Say how much the discount takes off."},
		{"a line of no kind there is", func(in *invoices.Input) { in.Lines[1].Kind = "subtotal" },
			"lines.1.kind", `There is no kind of line "subtotal".`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			in := redesign(w.kestrel(t))
			tt.edit(&in)
			_, err := w.svc.WorkOut(t.Context(), in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q (%s), want %q (%s)", e.Code, e.Message, field, tt.says, tt.field)
			}
		})
	}
}

// A draft is kept tidy: its words trimmed, each address once, its due date
// its terms after its date unless one is typed, and its empty lines left
// out, the rest numbered from 1.
func TestADraftIsKeptTidy(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	in := redesign(w.kestrel(t))
	w.product(t, "design-day", "Design, one day", 120000, false)
	in.SendTo = []string{" billing@kestrel.example ", "", "Billing@Kestrel.example", "maya@kestrel.example"}
	in.Title = "  Website   redesign "
	in.IssuedOn = " 2026-12-08 "
	in.Note = "  Thank you.   \r\n\r\nPaid by check?  \n\n"
	in.TermsText = "\n"
	in.Lines = append([]invoices.LineInput{{Quantity: 1000}}, in.Lines...)
	in.Lines = append(in.Lines, invoices.LineInput{Quantity: 1000, Details: "  "})

	d := w.make(t, in)
	inv := d.Invoice
	if want := []string{"billing@kestrel.example", "maya@kestrel.example"}; !slices.Equal(inv.SendTo, want) {
		t.Errorf("sent to %q, want %q", inv.SendTo, want)
	}
	if inv.Title != "Website redesign" || inv.IssuedOn != today || inv.DueOn != "2026-12-23" || inv.TermsDays != 15 {
		t.Errorf("kept %q dated %s, due %s on %d days", inv.Title, inv.IssuedOn, inv.DueOn, inv.TermsDays)
	}
	if inv.Note != "Thank you.\n\nPaid by check?" || inv.TermsText != "" {
		t.Errorf("note %q, terms text %q", inv.Note, inv.TermsText)
	}
	want := []string{"1 item Design, one day 120000", "2 item Desktop workstation 124000", "3 discount Loyalty discount -24400"}
	if got := lineWords(d.Lines); !slices.Equal(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}

	// A due date typed is kept, terms or not; one on the day it is dated is
	// due on receipt.
	in.DueOn = "2026-12-31"
	if d := w.make(t, in); d.Invoice.DueOn != "2026-12-31" {
		t.Errorf("due %s, want the day typed", d.Invoice.DueOn)
	}
	in.DueOn, in.TermsDays = "", 0
	if d := w.make(t, in); d.Invoice.DueOn != today {
		t.Errorf("due %s on receipt, want %s", d.Invoice.DueOn, today)
	}
}

// A draft may go to nobody yet, and have no lines yet: it comes to nothing
// until it has some.
func TestADraftOfNothingYet(t *testing.T) {
	w := newWorld(t)
	c := w.kestrel(t)
	d := w.make(t, invoices.Input{Customer: c.Slug, IssuedOn: today, Lines: []invoices.LineInput{{Quantity: 1000}}})
	if d.Invoice.SendTo == nil || len(d.Invoice.SendTo) != 0 || len(d.Lines) != 0 || d.Invoice.Total != 0 {
		t.Errorf("kept %+v with lines %v", d.Invoice, d.Lines)
	}
	got, err := w.svc.Get(t.Context(), d.Invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Invoice.SendTo == nil || len(got.Lines) != 0 || len(got.Taxes) != 0 {
		t.Errorf("read back %+v, lines %v, taxes %v", got.Invoice, got.Lines, got.Taxes)
	}
}
