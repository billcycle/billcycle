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
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// withLateFees is the sample with the late fees BillCycle would have added
// to two of its invoices, which it then says they come to, under the rules
// they were sent under. INV-2026-0010, overdue since Dec 5 and sent under
// 1.5% and 25.00 at least, a day after the due date and every day after,
// three at most, took a fee of 25.00 on Dec 6, taxed as its firewall was,
// and another on Dec 7, which Alex Rivera removed that morning.
// INV-2026-0013, its prices taken to include the tax, due Dec 2 and sent
// under 25.00 two days after the due date and every three days after, two
// at most, took a fee of 25.00 on Dec 4, its tax within it, kept as adding
// up to its tax and what is left, and another on Dec 7, kept as adding its
// amount alone.
func withLateFees(t *testing.T) *importfile.File {
	t.Helper()
	f := sample(t)
	vet := invoiceOf(t, f, "inv-2026-0010")
	vet.LateFeeRule = &importfile.LateFeeRule{Rate: "1.5", Smallest: "25.00", After: 1, Every: 1, Most: 3}
	vet.LateFees = []importfile.LateFee{
		{Number: 1, AddedOn: "2026-12-06", AddedAt: "2026-12-06T06:00:00-05:00", Base: "1142.30", Rate: "1.5",
			Smallest: "25.00", Amount: "25.00", Tax: "1.75", Taxes: []importfile.LateFeeTax{
				{TaxRate: "tax-vt", Amount: "1.50"}, {TaxRate: "tax-vt-local", Amount: "0.25"},
			}, Total: "26.75"},
		{Number: 2, AddedOn: "2026-12-07", Base: "1142.30", Rate: "1.5", Smallest: "25.00", Amount: "25.00",
			Total: "25.00", RemovedAt: "2026-12-07T10:00:00-05:00", RemovedBy: "ALEX"},
	}
	vet.Total = "1169.05"
	harbor := invoiceOf(t, f, "inv-2026-0013")
	harbor.DueOn, harbor.TermsDays = "2026-12-02", 1
	harbor.Lines[1].UnitPrice, harbor.Lines[1].Amount = "654.10", "654.10"
	harbor.LateFeeRule = &importfile.LateFeeRule{Smallest: "25.00", After: 2, Every: 3, Most: 2}
	harbor.LateFees = []importfile.LateFee{
		{Number: 1, AddedOn: "2026-12-04", Amount: "23.70", Tax: "1.30",
			Taxes: []importfile.LateFeeTax{{TaxRate: "tax-me", Amount: "1.30"}}, Total: "25.00"},
		{Number: 2, AddedOn: "2026-12-07", AddedAt: "2026-12-07T06:00:00-05:00", Amount: "25.00", Tax: "1.30",
			Taxes: []importfile.LateFeeTax{{TaxRate: "tax-me", Amount: "1.30"}}, Total: "25.00"},
	}
	harbor.Total = "1654.10"
	f.Manifest.Totals.Invoices["USD"] = importfile.InvoiceTotals{Total: "21678.40", Outstanding: "9313.40", Open: 6}
	return f
}

// feeRow is what a test compares of a late fee as it was written.
type feeRow struct {
	no                           int
	on                           string
	at                           time.Time
	base                         int64
	rate                         int
	smallest, amount, tax, total int64
	taxes                        []models.LateFeeTax
	removedAt                    *time.Time
	removedBy                    string
}

// feesOf are the late fees tx holds of the invoice numbered number, in the
// order they were added.
func feesOf(t *testing.T, tx *gorm.DB, number string) []feeRow {
	t.Helper()
	var fees []models.LateFee
	if err := tx.Joins("JOIN invoices ON invoices.id = late_fees.invoice_id").Where("invoices.number = ?", number).
		Order("late_fees.fee_no").Find(&fees).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]feeRow, len(fees))
	for i, f := range fees {
		out[i] = feeRow{f.FeeNo, f.AddedOn, f.AddedAt.UTC(), f.Base, f.Rate, f.Smallest, f.Amount, f.Tax, f.Total,
			f.Taxes, f.RemovedAt, f.RemovedBy}
		if out[i].removedAt != nil {
			at := out[i].removedAt.UTC()
			out[i].removedAt = &at
		}
	}
	return out
}

// sameFees reports whether a and b are the same fees.
func sameFees(a, b []feeRow) bool {
	return slices.EqualFunc(a, b, func(x, y feeRow) bool {
		return x.no == y.no && x.on == y.on && x.at.Equal(y.at) && x.base == y.base && x.rate == y.rate &&
			x.smallest == y.smallest && x.amount == y.amount && x.tax == y.tax && x.total == y.total &&
			slices.Equal(x.taxes, y.taxes) && x.removedBy == y.removedBy &&
			(x.removedAt == nil) == (y.removedAt == nil) && (x.removedAt == nil || x.removedAt.Equal(*y.removedAt))
	})
}

// Each invoice's late fees come as BillCycle kept them, those removed among
// them, each numbered by its place among the invoice's, with when it was
// added: the start of its day where the business is, where the file says
// not when. What those standing add is the invoice's AmountFees, which its
// Total counts and its Subtotal and TaxTotal do not, whether its prices
// included the tax or not. Each keeps the rule it was sent under.
func TestLateFeesComeAsKept(t *testing.T) {
	l := newLab(t)
	removed := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	vt := []models.LateFeeTax{
		{Kind: "rate", Name: "Vermont sales tax", Rate: 6000, Amount: 150},
		{Kind: "rate", Name: "Local option tax", Rate: 1000, Amount: 25},
	}
	me := []models.LateFeeTax{{Kind: "rate", Name: "Maine sales tax", Rate: 5500, Amount: 130}}
	w := l.workOut(t, fileOf(t, withLateFees(t)), Choices{}, func(tx *gorm.DB, w *work) {
		for _, tc := range []struct {
			number                           string
			subtotal, tax, fees, total, paid int64
			rule                             models.SentLateFee
			want                             []feeRow
		}{
			{"INV-2026-0010", 108000, 6230, 2675, 116905, 0, models.SentLateFee{
				Rate: 1500, Smallest: 2500, After: 1, Every: 1, Most: 3,
			}, []feeRow{
				{1, "2026-12-06", time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC), 114230, 1500, 2500, 2500, 175, 2675,
					vt, nil, ""},
				{2, "2026-12-07", time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC), 114230, 1500, 2500, 2500, 0, 2500,
					[]models.LateFeeTax{}, &removed, "Alex Rivera"},
			}},
			{"INV-2026-0013", 157000, 3410, 5000, 165410, 0, models.SentLateFee{
				Smallest: 2500, After: 2, Every: 3, Most: 2,
			}, []feeRow{
				{1, "2026-12-04", time.Date(2026, 12, 4, 5, 0, 0, 0, time.UTC), 0, 0, 0, 2370, 130, 2500, me, nil, ""},
				{2, "2026-12-07", time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC), 0, 0, 0, 2500, 130, 2500, me, nil, ""},
			}},
		} {
			inv := invoicesOf(t, tx)[tc.number]
			if inv.Subtotal != tc.subtotal || inv.TaxTotal != tc.tax || inv.AmountFees != tc.fees ||
				inv.Total != tc.total || inv.AmountPaid != tc.paid || inv.Status != models.InvoiceDue {
				t.Errorf("%s: %+v", tc.number, inv)
			}
			if got := feesOf(t, tx, tc.number); !sameFees(got, tc.want) {
				t.Errorf("%s's late fees:\n%+v\nwant\n%+v", tc.number, got, tc.want)
			}
			if inv.SentAs == nil || inv.SentAs.LateFee == nil || *inv.SentAs.LateFee != tc.rule {
				t.Errorf("%s was sent as %+v", tc.number, inv.SentAs)
			}
		}
		if n := len(w.wrote["late_fees"]); n != 4 {
			t.Errorf("%d late fees noted", n)
		}
	})
	if got := said(w); got != "" {
		t.Errorf("problems:\n%s", got)
	}
}

// A file written before late fees had a place of their own, as an export
// of everything wrote them, carries each as a line of its invoice: it
// stays a line, as nothing tells a fee from words, and the invoice takes
// no late fee of its own.
func TestAnOlderFilesFeeLinesStayLines(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	vet := invoiceOf(t, f, "inv-2026-0010")
	vet.Lines = append(vet.Lines, importfile.Line{
		Kind: models.LineItem, Description: "Late fee, added Dec 6, 2026", Quantity: "1", UnitPrice: "25.00",
		Taxable: true, Amount: "25.00",
	})
	vet.Taxes = append(vet.Taxes, importfile.Tax{TaxRate: "tax-vt", Base: "25.00", Amount: "1.50"})
	vet.Subtotal, vet.Tax, vet.Total = "1105.00", "63.80", "1168.80"
	f.Manifest.Totals.Invoices["USD"] = importfile.InvoiceTotals{Total: "21628.15", Outstanding: "9263.15", Open: 6}
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
		inv := invoicesOf(t, tx)["INV-2026-0010"]
		if inv.Subtotal != 110500 || inv.TaxTotal != 6380 || inv.AmountFees != 0 || inv.Total != 116880 {
			t.Errorf("INV-2026-0010: %+v", inv)
		}
		var lines []models.InvoiceLine
		if err := tx.Where("invoice_id = ?", inv.ID).Order("line_no").Find(&lines).Error; err != nil {
			t.Fatal(err)
		}
		if len(lines) != 3 || lines[2].Description != "Late fee, added Dec 6, 2026" || lines[2].Amount != 2500 {
			t.Errorf("its lines: %+v", lines)
		}
		var n int64
		if err := tx.Model(&models.LateFee{}).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%d late fees (%v)", n, err)
		}
	})
	if got := said(w); got != "" {
		t.Errorf("problems:\n%s", got)
	}
}

func TestLateFeesThatStopTheImport(t *testing.T) {
	fee := func(f *importfile.File) *importfile.LateFee { return &invoiceOf(t, f, "inv-2026-0010").LateFees[0] }
	rule := func(f *importfile.File) *importfile.LateFeeRule { return invoiceOf(t, f, "inv-2026-0010").LateFeeRule }
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		says   string
	}{
		{"fees on a draft", func(f *importfile.File) {
			invoiceOf(t, f, "inv-summit-january").LateFees = []importfile.LateFee{*fee(f)}
		}, "inv-summit-january: late_fees are given, and a draft was never sent, so it takes none."},
		{"a number out of its place", func(f *importfile.File) { fee(f).Number = 2 },
			"inv-2026-0010: late_fees[1].number is 2: each fee is numbered by its place among the invoice's, from 1, " +
				"those removed counted."},
		{"a number twice", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0010").LateFees[1].Number = 1
		}, "late_fees[2].number is 1: each fee is numbered"},
		{"a fee of nothing", func(f *importfile.File) {
			fe := fee(f)
			fe.Amount, fe.Tax, fe.Taxes, fe.Total = "0.00", "", nil, "0.00"
			invoiceOf(t, f, "inv-2026-0010").Total = "1142.30"
		}, "late_fees[1].amount is 0.00: a late fee is above 0."},
		{"an amount with too many places", func(f *importfile.File) { fee(f).Amount = "25.001" },
			"late_fees[1].amount has more places than USD has."},
		{"a base below 0", func(f *importfile.File) { fee(f).Base = "-1.00" }, "late_fees[1].base is below 0."},
		{"a smallest fee below 0", func(f *importfile.File) { fee(f).Smallest = "-25.00" },
			"late_fees[1].smallest is below 0."},
		{"a tax below 0", func(f *importfile.File) { fee(f).Tax = "-1.75" }, "late_fees[1].tax is below 0."},
		{"a tax's amount below 0", func(f *importfile.File) { fee(f).Taxes[1].Amount = "-0.25" },
			"late_fees[1].taxes[2].amount is below 0."},
		{"taxes that do not come to its tax", func(f *importfile.File) { fee(f).Tax = "1.80" },
			"late_fees[1].taxes come to 1.75, not its tax of 1.80."},
		{"a total that is neither", func(f *importfile.File) {
			fee(f).Total = "27.00"
			invoiceOf(t, f, "inv-2026-0010").Total = "1169.30"
		}, "late_fees[1].total is 27.00: a fee comes to its amount and its tax, or to its amount alone where the " +
			"prices included the tax."},
		{"removed by somebody, and not removed", func(f *importfile.File) { fee(f).RemovedBy = "alex" },
			"late_fees[1].removed_by is given, and removed_at is missing: a fee removed says when."},
		{"too many standing", func(f *importfile.File) {
			inv := invoiceOf(t, f, "inv-2026-0010")
			inv.LateFees = nil
			for i := range 13 {
				inv.LateFees = append(inv.LateFees, importfile.LateFee{
					Number: i + 1, AddedOn: "2026-12-06", Amount: "1.00", Total: "1.00",
				})
			}
			inv.Total = "1155.30"
		}, "inv-2026-0010: it has 13 late fees standing, and an invoice takes 12 at most."},
		{"a total without its fees", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0010").Total = "1142.30" },
			"inv-2026-0010: its subtotal, tax and late fees standing come to 1169.05, not its total of 1142.30."},
		{"a total that counts a fee removed", func(f *importfile.File) {
			fe := fee(f)
			fe.RemovedAt, fe.RemovedBy = "2026-12-07T10:00:00-05:00", "alex"
		}, "inv-2026-0010: its subtotal and tax come to 1142.30, not its total of 1169.05."},
		{"lines that do not come to what the fees leave", func(f *importfile.File) {
			inv := invoiceOf(t, f, "inv-2026-0013")
			inv.Lines[1].UnitPrice, inv.Lines[1].Amount = "679.10", "679.10"
		}, "inv-2026-0013: its lines come to 1629.10, not its subtotal of 1570.00."},
		{"a rule on a draft", func(f *importfile.File) {
			invoiceOf(t, f, "inv-summit-january").LateFeeRule = rule(f)
		}, "inv-summit-january: late_fee_rule is given, and a draft was never sent under one."},
		{"a percent above what a rule takes", func(f *importfile.File) { rule(f).Rate = "25.5" },
			"inv-2026-0010: late_fee_rule.rate is 25.5, and a late fee's percent is from 0 to 25, to two places at " +
				"most."},
		{"a percent to three places", func(f *importfile.File) { rule(f).Rate = "1.125" },
			"late_fee_rule.rate is 1.125, and a late fee's percent is from 0 to 25"},
		{"a smallest fee below 0", func(f *importfile.File) { rule(f).Smallest = "-1.00" },
			"late_fee_rule.smallest is -1.00, and the smallest late fee is from 0 to 1000.00."},
		{"a smallest fee above what a rule takes", func(f *importfile.File) { rule(f).Smallest = "1000.01" },
			"late_fee_rule.smallest is 1000.01, and the smallest late fee is from 0 to 1000.00."},
		{"a smallest fee with too many places", func(f *importfile.File) { rule(f).Smallest = "25.001" },
			"late_fee_rule.smallest has more places than USD has."},
		{"a rule of nothing", func(f *importfile.File) { rule(f).Rate, rule(f).Smallest = "0", "0.00" },
			"inv-2026-0010: late_fee_rule adds nothing: its rate or its smallest fee is above 0."},
		{"the first fee on the due date", func(f *importfile.File) { rule(f).After = 0 },
			"late_fee_rule.after is 0, and it is from 1 to 365."},
		{"fees more than a year apart", func(f *importfile.File) { rule(f).Every = 366 },
			"late_fee_rule.every is 366, and it is from 1 to 365."},
		{"more fees than a rule adds", func(f *importfile.File) { rule(f).Most = 13 },
			"late_fee_rule.most is 13, and it is from 1 to 12."},
		{"more standing than its rule adds", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0013").LateFeeRule.Most = 1
		}, "inv-2026-0013: it has 2 late fees standing, and its rule adds 1 at most."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := withLateFees(t)
			tc.change(f)
			w := l.workOut(t, fileOf(t, f), Choices{}, func(*gorm.DB, *work) { t.Error("written") })
			if got := said(w); !strings.Contains(got, tc.says) {
				t.Errorf("problems:\n%s\nwant %q", got, tc.says)
			}
		})
	}
}

// A rule that adds no fee at all, with a fee standing, is noted as that,
// and not again as one that adds fewer fees than stand.
func TestARuleOfNoFeesIsNotedOnce(t *testing.T) {
	l := newLab(t)
	f := withLateFees(t)
	invoiceOf(t, f, "inv-2026-0010").LateFeeRule.Most = 0
	w := l.workOut(t, fileOf(t, f), Choices{}, func(*gorm.DB, *work) { t.Error("written") })
	if got := said(w); !strings.Contains(got, "inv-2026-0010: late_fee_rule.most is 0, and it is from 1 to 12.") ||
		strings.Contains(got, "standing") {
		t.Errorf("problems:\n%s", got)
	}
}

// An invoice that came with the rule it was sent under takes its next late
// fee by that rule while late fees are added, numbered after those it came
// with, as it would have where it came from: INV-2026-0010's third is due
// the day after its second, removed or not, and INV-2026-0013 has the most
// its rule adds.
func TestTheRuleAddsTheNextFee(t *testing.T) {
	l := newLab(t)
	l.rules.v.LateFees.AddFees, l.rules.v.LateFees.TellCustomer, l.rules.v.LateFees.RemindAfter = true, false, ""
	l.importedFrom(t, fileOf(t, withLateFees(t)))
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	bills := invoices.New(l.db, l.rules, nil, invoices.Sending{}, invoices.Options{Now: func() time.Time { return at }},
		testsupport.Logger())
	if m, err := bills.MorningPass(context.Background()); err != nil || m != (invoices.Morning{Fees: 1}) {
		t.Fatalf("the pass did %+v (%v)", m, err)
	}
	fees := feesOf(t, l.db, "INV-2026-0010")
	if len(fees) != 3 || fees[2].no != 3 || fees[2].on != "2026-12-09" || fees[2].base != 114230 ||
		fees[2].rate != 1500 || fees[2].smallest != 2500 || fees[2].amount != 2500 || fees[2].removedAt != nil {
		t.Errorf("INV-2026-0010's late fees: %+v", fees)
	}
	if fees := feesOf(t, l.db, "INV-2026-0013"); len(fees) != 2 {
		t.Errorf("INV-2026-0013's late fees: %+v", fees)
	}
}

// Writing the late fees, or reading them back, that fails stops the import.
func TestWritingLateFeesFails(t *testing.T) {
	data := fileOf(t, withLateFees(t))
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"writing them", testsupport.Fault{Op: testsupport.Create, Table: "late_fees"}},
		{"reading them back", testsupport.Fault{Op: testsupport.Query, Table: "late_fees"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.tryWorkOut(data, Choices{}, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}

// An import's own late fees go with it. One removed since, or one added
// since to an invoice it brought, ends its undo, as BillCycle would then
// be taking back what was done here.
func TestUndoAndLateFees(t *testing.T) {
	later := testNow.Add(time.Hour)
	for _, tc := range []struct {
		name  string
		since func(t *testing.T, l *lab, imp models.Import)
		says  string
	}{
		{"nothing since", func(*testing.T, *lab, models.Import) {}, ""},
		{"a fee removed", func(t *testing.T, l *lab, imp models.Import) {
			var fee models.LateFee
			if err := l.db.Where("invoice_id = ? AND fee_no = ?", l.idOf(t, imp, "invoices", "inv-2026-0013"), 2).
				Take(&fee).Error; err != nil {
				t.Fatal(err)
			}
			l.change(t, "late_fees", fee.ID, "removed_at", later)
		}, "a late fee has changed since"},
		{"a fee added", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.LateFee{
				InvoiceID: l.idOf(t, imp, "invoices", "inv-2026-0010"), FeeNo: 3, AddedOn: "2026-12-08", AddedAt: later,
				Amount: 2500, Taxes: []models.LateFeeTax{}, Total: 2500,
			})
		}, "a late fee has been added to an invoice since"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.importedFrom(t, fileOf(t, withLateFees(t)))
			if n := l.rows(t, "late_fees"); n != 4 {
				t.Fatalf("%d late fees imported", n)
			}
			tc.since(t, l, imp)
			reason, err := l.svc.Refusal(context.Background(), &imp)
			if err != nil || reason != tc.says {
				t.Fatalf("Refusal = %q, %v, want %q", reason, err, tc.says)
			}
			if tc.says != "" {
				return
			}
			if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
				t.Fatal(err)
			}
			l.drain(context.Background())
			l.want(t, imp.ID, models.ImportUndone)
			for _, table := range []string{"late_fees", "invoices"} {
				if n := l.rows(t, table); n != 0 {
					t.Errorf("%s keeps %d rows", table, n)
				}
			}
		})
	}
}
