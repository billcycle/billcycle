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

package exports_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// statements draws documents as BillCycle does, and keeps each statement
// it is asked to draw, as the statement's builder made it.
type statements struct {
	*documents.Service
	drawn []documents.Statement
}

func (s *statements) Statement(st documents.Statement, opt documents.Options) (*documents.File, error) {
	s.drawn = append(s.drawn, st)
	return s.Service.Statement(st, opt)
}

// statementOf is the statement of w's customer called name from Nov 1, as
// BillCycle makes it today.
func statementOf(t *testing.T, w *world, name string) documents.Statement {
	t.Helper()
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	drawer := &statements{Service: docs}
	bills := invoices.New(w.db, w.rules, nil, invoices.Sending{Documents: drawer}, invoices.Options{Now: clock},
		testsupport.Logger())
	var c models.Customer
	if err := w.db.Where("name = ?", name).Take(&c).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := bills.Statement(ctx, c.Slug, "2026-11-01"); err != nil {
		t.Fatal(err)
	}
	return drawer.drawn[0]
}

// lateFeesOf are the late fees of w's invoice numbered number, the first
// added first, as a test compares them: every column but the IDs, each
// rate a fee was taxed at by the name and rate a document prints it with.
func lateFeesOf(t *testing.T, w *world, number string) []string {
	t.Helper()
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	var fees []models.LateFee
	if err := w.db.Joins("JOIN invoices ON invoices.id = late_fees.invoice_id").Where("invoices.number = ?", number).
		Order("late_fees.fee_no").Find(&fees).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(fees))
	for i, f := range fees {
		var taxed []string
		for _, x := range f.Taxes {
			taxed = append(taxed, fmt.Sprintf("%s at %d: %d", docs.TaxName("en", models.InvoiceTax{
				Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: x.Rate,
			}), x.Rate, x.Amount))
		}
		removed := "standing"
		if f.RemovedAt != nil {
			removed = "removed " + f.RemovedAt.UTC().Format(time.RFC3339) + " by " + f.RemovedBy
		}
		out[i] = fmt.Sprintf("%d on %s at %s: %d of %d, at least %d, %d and %d tax %q, %d, %s", f.FeeNo, f.AddedOn,
			f.AddedAt.UTC().Format(time.RFC3339), f.Rate, f.Base, f.Smallest, f.Amount, f.Tax, taxed, f.Total, removed)
	}
	return out
}

// Late fees come across whole, as BillCycle keeps them: a fee taxed on
// prices before tax, one staff removed, and two on an invoice whose prices
// included the tax, one kept as its tax and what is left, the other as
// its amount alone, the tax within it; and with them the rule each
// invoice was sent under, a percent and a smallest fee, or the smallest
// fee alone. Imported into a fresh BillCycle, each invoice owes what it
// did, its fees apart from its lines, under the same rule; the customer's
// statement shows each fee standing on the day it was added, with the
// rule beside it, and the next fee still to come on the day it was to,
// as late-fees.csv lists every fee as it did.
func TestLateFeesComeWhole(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	d := w.desk(t)
	id := func(number string) uint64 { return invoiceIn(t, w, number).ID }
	// ruled has the invoice with id sent under rule.
	ruled := func(id uint64, rule models.SentLateFee) {
		t.Helper()
		var inv models.Invoice
		if err := w.db.Take(&inv, id).Error; err != nil {
			t.Fatal(err)
		}
		inv.SentAs.LateFee = &rule
		if err := w.db.Model(&inv).Select("sent_as").Updates(&inv).Error; err != nil {
			t.Fatal(err)
		}
	}
	create := func(fee models.LateFee) {
		t.Helper()
		if err := w.db.Create(&fee).Error; err != nil {
			t.Fatal(err)
		}
		var inv models.Invoice
		if err := w.db.Take(&inv, fee.InvoiceID).Error; err != nil {
			t.Fatal(err)
		}
		if err := w.db.Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(map[string]any{
			"total": inv.Total + fee.Total, "amount_fees": inv.AmountFees + fee.Total,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	at := func(day string) time.Time {
		t.Helper()
		on, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		return on.Add(11 * time.Hour)
	}

	// INV-2026-0010, 1142.30 and overdue since Dec 5, was sent under a
	// rule of 1.5% and 25.00 at least, a day after the due date and every
	// day after, three at most. It took 25.00 on Dec 6 and on Dec 7, each
	// taxed at Vermont's 6% and the local 1%, and Sam Ortiz removed the
	// second that evening: its third is due on Dec 8, and said for Dec 9,
	// as the morning's pass of Dec 8 has come.
	vet := id("INV-2026-0010")
	ruled(vet, models.SentLateFee{Rate: 1500, Smallest: 2500, After: 1, Every: 1, Most: 3})
	vermont := []models.LateFeeTax{
		{Kind: "state", Region: "VT", Rate: 6000, Amount: 150}, {Kind: "rate", Name: "Local option tax", Rate: 1000,
			Amount: 25},
	}
	create(models.LateFee{InvoiceID: vet, FeeNo: 1, AddedOn: "2026-12-06", AddedAt: at("2026-12-06"), Base: 114230,
		Rate: 1500, Smallest: 2500, Amount: 2500, Tax: 175, Taxes: vermont, Total: 2675})
	create(models.LateFee{InvoiceID: vet, FeeNo: 2, AddedOn: "2026-12-07", AddedAt: at("2026-12-07"), Base: 114230,
		Rate: 1500, Smallest: 2500, Amount: 2500, Tax: 175, Taxes: vermont, Total: 2675})
	d.on("2026-12-07")
	if _, err := d.bills.RemoveLateFee(ctx, d.sam, "INV-2026-0010", 2); err != nil {
		t.Fatal(err)
	}
	// INV-2026-0013's prices included Maine's 5.5%, its workstation
	// 654.10 of it, and it was due Dec 2, sent under a rule of 25.00 two
	// days after the due date and every three days after, two at most: it
	// took 25.00 on Dec 4 and on Dec 7, 1.30 of each the tax, and takes no
	// more.
	harbor := id("INV-2026-0013")
	ruled(harbor, models.SentLateFee{Smallest: 2500, After: 2, Every: 3, Most: 2})
	var workstation models.InvoiceLine
	if err := w.db.Where("invoice_id = ? AND line_no = ?", harbor, 2).Take(&workstation).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&workstation).Updates(map[string]any{"unit_price": 65410, "amount": 65410}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Invoice{}).Where("id = ?", harbor).Updates(map[string]any{
		"due_on": "2026-12-02", "terms_days": 1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	maine := []models.LateFeeTax{{Kind: "state", Region: "ME", Rate: 5500, Amount: 130}}
	create(models.LateFee{InvoiceID: harbor, FeeNo: 1, AddedOn: "2026-12-04", AddedAt: at("2026-12-04"),
		Base: 160410, Smallest: 2500, Amount: 2370, Tax: 130, Taxes: maine, Total: 2500})
	create(models.LateFee{InvoiceID: harbor, FeeNo: 2, AddedOn: "2026-12-07", AddedAt: at("2026-12-07"),
		Base: 160410, Smallest: 2500, Amount: 2370, Tax: 130, Taxes: maine, Total: 2500})
	// Late fees are added, so that the statements say the next to come.
	w.rules.v.LateFees.AddFees = true

	files := w.everything(t)
	data, ok := files[imports.SampleName]
	if !ok {
		t.Fatalf("the export holds no %s", imports.SampleName)
	}
	// What there was is read before the fresh BillCycle is made: on
	// PostgreSQL, MySQL and MariaDB it is the same database, emptied.
	numbers := []string{"INV-2026-0010", "INV-2026-0013"}
	type stood struct {
		inv   models.Invoice
		fees  []string
		lines int
	}
	had := map[string]stood{}
	for _, n := range numbers {
		inv := invoiceIn(t, w, n)
		had[n] = stood{inv, lateFeesOf(t, w, n), len(linesOf(t, w, inv.ID))}
	}
	if fees := had["INV-2026-0010"].fees; len(fees) != 2 || had["INV-2026-0010"].inv.AmountFees != 2675 ||
		fees[1] != "2 on 2026-12-07 at 2026-12-07T11:00:00Z: 1500 of 114230, at least 2500, 2500 and 175 tax "+
			`["Vermont sales tax at 6000: 150" "Local option tax at 1000: 25"], 2675, removed `+
			"2026-12-07T20:00:00Z by Sam Ortiz" {
		t.Fatalf("INV-2026-0010 was not made as it should be: %+v", had["INV-2026-0010"])
	}
	customers := []string{"Juniper Ridge Veterinary", "Harbor & Pine Dental"}
	drawn := map[string]documents.Statement{}
	for _, name := range customers {
		drawn[name] = statementOf(t, w, name)
	}
	listed := lateFeesIn(t, w, "2026-12-01", "2026-12-08")

	fresh := newWorld(t, 0)
	fresh.rules.v.LateFees.AddFees = true
	run := fresh.importFile(t, data, false)
	if n := run.Result.Problems.Count(); n > 0 {
		t.Fatalf("%d problems importing it: %+v", n, run.Result.Problems.List)
	}

	t.Run("each invoice and its fees", func(t *testing.T) {
		for _, n := range numbers {
			inv := invoiceIn(t, fresh, n)
			was := had[n].inv
			if inv.Subtotal != was.Subtotal || inv.TaxTotal != was.TaxTotal || inv.AmountFees != was.AmountFees ||
				inv.Total != was.Total || inv.Status != was.Status {
				t.Errorf("%s was %+v, and is %+v", n, was, inv)
			}
			if lines := len(linesOf(t, fresh, inv.ID)); lines != had[n].lines {
				t.Errorf("%s had %d lines, and has %d", n, had[n].lines, lines)
			}
			if fees := lateFeesOf(t, fresh, n); !slices.Equal(fees, had[n].fees) {
				t.Errorf("%s's late fees were\n%q\nand are\n%q", n, had[n].fees, fees)
			}
			if rule := inv.SentAs.LateFee; rule == nil || *rule != *was.SentAs.LateFee {
				t.Errorf("%s was sent under %+v, and is under %+v", n, was.SentAs.LateFee, rule)
			}
		}
	})

	t.Run("the statements", func(t *testing.T) {
		for _, name := range customers {
			got := statementOf(t, fresh, name)
			if !reflect.DeepEqual(got, drawn[name]) {
				t.Errorf("%s's statement was\n%+v\nand is\n%+v", name, drawn[name], got)
			}
		}
		// Each fee standing is a line of its own, on the day it was added,
		// and the invoice is a line of what it came to without them.
		var lines []string
		for _, l := range statementOf(t, fresh, "Harbor & Pine Dental").Lines {
			if l.Number == "INV-2026-0013" {
				lines = append(lines, fmt.Sprintf("%s %d %v", l.Day, l.Amount, l.Fee))
			}
		}
		if want := []string{"2026-12-01 160410 false", "2026-12-04 2500 true", "2026-12-07 2500 true"}; !slices.Equal(
			lines, want) {
			t.Errorf("INV-2026-0013's lines: %q, want %q", lines, want)
		}
		lines = nil
		for _, l := range statementOf(t, fresh, "Juniper Ridge Veterinary").Lines {
			if l.Fee {
				lines = append(lines, fmt.Sprintf("%s %s %d", l.Day, l.Number, l.Amount))
			}
		}
		if want := []string{"2026-12-06 INV-2026-0010 2675"}; !slices.Equal(lines, want) {
			t.Errorf("Juniper Ridge's late fees: %q, want %q", lines, want)
		}
		// The next fee of each invoice still owed, by its rule: INV-2026-0016
		// was sent under none, and INV-2026-0013 has the most its rule adds.
		var next []string
		for _, name := range customers {
			for _, o := range statementOf(t, fresh, name).Open {
				next = append(next, fmt.Sprintf("%s %d on %s, every %d, %d at most", o.Number, o.Next, o.NextOn,
					o.Every, o.Most))
			}
		}
		if want := []string{
			"INV-2026-0010 2500 on 2026-12-09, every 1, 3 at most", "INV-2026-0016 0 on , every 0, 0 at most",
			"INV-2026-0013 0 on , every 0, 0 at most",
		}; !slices.Equal(next, want) {
			t.Errorf("the next fees: %q, want %q", next, want)
		}
	})

	t.Run("late-fees.csv", func(t *testing.T) {
		fresh.running(t)
		if got := lateFeesIn(t, fresh, "2026-12-01", "2026-12-08"); !slices.EqualFunc(got, listed, slices.Equal) ||
			len(got) != 5 {
			t.Errorf("late-fees.csv was\n%q\nand is\n%q", listed, got)
		}
	})
}
