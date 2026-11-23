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
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// invoiceOf is the file's invoice with id.
func invoiceOf(t *testing.T, f *importfile.File, id string) *importfile.Invoice {
	t.Helper()
	for i := range f.Invoices {
		if f.Invoices[i].ID == id {
			return &f.Invoices[i]
		}
	}
	t.Fatalf("no invoice %s", id)
	return nil
}

// paymentOf is the file's payment with id.
func paymentOf(t *testing.T, f *importfile.File, id string) *importfile.Payment {
	t.Helper()
	for i := range f.Payments {
		if f.Payments[i].ID == id {
			return &f.Payments[i]
		}
	}
	t.Fatalf("no payment %s", id)
	return nil
}

// invoicesOf are the invoices tx holds, by their numbers, a draft by "".
func invoicesOf(t *testing.T, tx *gorm.DB) map[string]models.Invoice {
	t.Helper()
	var invs []models.Invoice
	if err := tx.Order("id").Find(&invs).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]models.Invoice{}
	for _, inv := range invs {
		number := ""
		if inv.Number != nil {
			number = *inv.Number
		}
		out[number] = inv
	}
	return out
}

func TestWriteTheSample(t *testing.T) {
	l := newLab(t)
	l.workOut(t, Sample(), Choices{}, func(tx *gorm.DB, w *work) {
		invs := invoicesOf(t, tx)
		if len(invs) != 20 {
			t.Fatalf("%d invoices", len(invs))
		}
		draft := invs[""]
		if draft.Status != models.InvoiceDraft || draft.SentAs != nil || draft.SentAt != nil ||
			len(draft.SendTo) != 1 || draft.CreatedBy != "Alex Rivera" {
			t.Errorf("the draft: %+v", draft)
		}
		// A sent invoice is frozen as one BillCycle sends is, with the
		// business as it is now and the customer as imported.
		harbor := invs["INV-2026-0013"]
		if as := harbor.SentAs; as == nil || as.Business.Name != "Northwind IT" ||
			as.Customer.Name != "Harbor & Pine Dental" || as.Language != "en" || as.LateFee != nil ||
			as.Paying != nil {
			t.Errorf("INV-2026-0013 as sent: %+v", as)
		}
		if harbor.Status != models.InvoiceDue || harbor.Subtotal != 157000 || harbor.TaxTotal != 3410 ||
			harbor.Total != 160410 || len(harbor.SendTo) != 3 || harbor.SentBy != "Alex Rivera" ||
			harbor.AmountPaid != 0 || harbor.PaidOn != "" {
			t.Errorf("INV-2026-0013: %+v", harbor)
		}
		// What payments paid, and on which day the last of it came.
		for _, tc := range []struct {
			number       string
			paid, credit int64
			on, status   string
		}{
			{"INV-2026-0006", 12000, 0, "2026-09-10", models.InvoicePaid},
			{"INV-2026-0011", 12000, 12000, "2026-10-01", models.InvoicePaid},
			{"INV-2026-0009", 45000, 0, "", models.InvoiceDue},
			{"INV-2026-0015", 0, 0, "", models.InvoiceVoid},
		} {
			inv := invs[tc.number]
			if inv.AmountPaid != tc.paid || inv.AmountCredit != tc.credit || inv.PaidOn != tc.on ||
				inv.Status != tc.status {
				t.Errorf("%s: paid %d, credit %d, on %q, %s", tc.number, inv.AmountPaid, inv.AmountCredit,
					inv.PaidOn, inv.Status)
			}
		}
		if void := invs["INV-2026-0015"]; void.VoidedAt == nil || void.VoidReason != "Billed twice" {
			t.Errorf("the void invoice: %+v", void)
		}
		var lines []models.InvoiceLine
		tx.Where("invoice_id = ?", invs["INV-2026-0012"].ID).Order("line_no").Find(&lines)
		if len(lines) != 3 || lines[1].ProductID == nil || lines[1].Quantity != 3500 || lines[1].UnitPrice != 13500 ||
			lines[2].Kind != models.LineDiscount || lines[2].DiscountPercent != 10000 || lines[2].Amount != -22725 {
			t.Errorf("INV-2026-0012's lines: %+v", lines)
		}
		var dev models.Product
		tx.Where("sku = ?", "DEV-HR").Take(&dev)
		if *lines[1].ProductID != dev.ID {
			t.Errorf("the line names product %d, not %d", *lines[1].ProductID, dev.ID)
		}
		var taxed []models.InvoiceTax
		tx.Where("invoice_id = ?", invs["INV-2026-0010"].ID).Order("line_no").Find(&taxed)
		if len(taxed) != 2 || taxed[0].Kind != "rate" || taxed[0].Name != "Vermont sales tax" ||
			taxed[0].Rate != 6000 || taxed[0].Base != 89000 || taxed[0].Amount != 5340 || taxed[1].Rate != 1000 {
			t.Errorf("INV-2026-0010's taxes: %+v", taxed)
		}

		var pays []models.Payment
		tx.Order("id").Find(&pays)
		if len(pays) != 13 {
			t.Fatalf("%d payments", len(pays))
		}
		byNumber := map[string]models.Payment{}
		var unapplied int64
		for _, p := range pays {
			byNumber[p.Number] = p
			unapplied += p.Unapplied
		}
		summit := byNumber["PAY-2026-0007"]
		if summit.Amount != 39000 || summit.Unapplied != 15000 || summit.LeftOver != models.LeftCredit ||
			summit.Status != models.PaymentSucceeded || summit.Provider != "" || unapplied != 15000 {
			t.Errorf("Summit Peak's payment: %+v; %d unapplied in all", summit, unapplied)
		}
		if harborCard := byNumber["PAY-2025-0388"]; harborCard.Method != models.MethodCard ||
			harborCard.LeftOver != "" || harborCard.Unapplied != 0 {
			t.Errorf("PAY-2025-0388: %+v", harborCard)
		}
		// The sample's payments say not when they were recorded, which is
		// then the import's moment, and credit is never applied before.
		var shares []models.PaymentAllocation
		tx.Where("payment_id = ?", summit.ID).Order("id").Find(&shares)
		if len(shares) != 2 || shares[0].FromCredit || shares[1].AppliedOn != "2026-10-01" ||
			shares[1].AppliedAt == nil || !shares[1].AppliedAt.Equal(testNow) || shares[1].AppliedBy != "Alex Rivera" {
			t.Errorf("what Summit Peak's payment paid: %+v", shares)
		}

		var counts []models.Counter
		tx.Order("kind").Find(&counts)
		next := map[string]int64{}
		for _, c := range counts {
			next[c.Kind] = c.Next
		}
		if next[models.CounterInvoice] != 18 || next[models.CounterQuote] != 9 || next[models.CounterCreditNote] != 4 ||
			next[models.CounterPayment] != 12 {
			t.Errorf("the counts go on at %v", next)
		}

		// Every row of every table is the import's, and noted. The
		// sample's invoices took no late fee, as a file of their own shows
		// (TestLateFeesComeAsKept).
		for _, tb := range carried {
			var n int64
			tx.Table(tb.name).Count(&n)
			if int(n) != len(w.wrote[tb.name]) || n == 0 && tb.name != "late_fees" {
				t.Errorf("%s holds %d rows, and %d were noted", tb.name, n, len(w.wrote[tb.name]))
			}
		}
	})
}

// The invoices subscriptions' runs made come as theirs, each with the day
// of its run, and the one a quote's approval made as the quote's, of what
// it bills once: the subscription's page and the quote's list them.
func TestInvoicesRunsAndQuotesMade(t *testing.T) {
	l := newLab(t)
	w := l.workOut(t, Sample(), Choices{}, func(tx *gorm.DB, w *work) {
		subs := map[uint64]string{}
		for id, s := range subsOf(t, tx, w) {
			subs[s.ID] = id
		}
		quotes := map[uint64]string{}
		for number, q := range quotesOf(t, tx) {
			quotes[q.ID] = number
		}
		runs, quoted := map[string][]string{}, map[string]string{}
		for number, inv := range invoicesOf(t, tx) {
			if inv.SubscriptionID != nil {
				id := subs[*inv.SubscriptionID]
				runs[id] = append(runs[id], orNil(inv.RunOn)+" "+number)
			}
			if inv.SubscriptionID == nil && inv.RunOn != nil {
				t.Errorf("%s runs on %s, of no subscription", number, *inv.RunOn)
			}
			if inv.QuoteID != nil {
				quoted[quotes[*inv.QuoteID]] = number + " " + inv.QuotePart
			}
		}
		for _, r := range runs {
			slices.Sort(r)
		}
		if want := map[string][]string{
			"sub-harbor-it":        {"2025-12-01 INV-2025-0431", "2026-01-01 INV-2026-0001", "2026-12-01 INV-2026-0013"},
			"sub-kestrel-it":       {"2025-12-01 INV-2025-0418", "2026-01-01 INV-2026-0002", "2026-12-01 INV-2026-0012"},
			"sub-copperline-fleet": {"2026-01-15 INV-2026-0003", "2026-11-15 INV-2026-0009"},
			"sub-summit-site":      {"2026-09-01 INV-2026-0006", "2026-10-01 INV-2026-0011"},
			"sub-mapleton-site":    {"2026-10-01 INV-2026-0007"},
			"sub-highline-it":      {"2026-07-01 INV-2026-0008"},
			"sub-bluebird-web":     {"2026-11-01 INV-2026-0014"},
		}; !reflect.DeepEqual(runs, want) {
			t.Errorf("runs: %v, want %v", runs, want)
		}
		if want := map[string]string{"QUO-2026-0005": "INV-2026-0016 " + models.QuotePartOneTime}; !reflect.DeepEqual(
			quoted, want) {
			t.Errorf("quoted: %v, want %v", quoted, want)
		}
	})
	if x := warning(w, WarnQuotesUninvoiced); x != nil {
		t.Errorf("uninvoiced: %+v", x)
	}
}

func TestRunsAndQuotesThatCouldNotHaveMadeAnInvoice(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		says   string
	}{
		{"a run without its day", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0013").RunOn = "" },
			"invoices.jsonl, line 15, inv-2026-0013: run_on is missing: an invoice a subscription's run made says " +
				"the day of the run."},
		{"a day without its run", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0004").RunOn = "2026-03-18" },
			"line 6, inv-2026-0004: run_on is given, and only an invoice a subscription's run made has one."},
		{"another customer's subscription", func(f *importfile.File) {
			inv := invoiceOf(t, f, "inv-2026-0004")
			inv.Subscription, inv.RunOn = "sub-harbor-it", "2026-03-01"
		}, "line 6, inv-2026-0004: subscription is Harbor & Pine Dental's, and the invoice is Juniper Ridge " +
			"Veterinary's: a run bills its subscription's customer."},
		{"a subscription that has not run", func(f *importfile.File) {
			inv := invoiceOf(t, f, "inv-2026-0009")
			inv.Subscription, inv.RunOn = "sub-copperline-it", "2026-11-15"
		}, "line 11, inv-2026-0009: subscription is sub-copperline-it, which is scheduled, and has made no run yet."},
		{"a run before the start", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0003").RunOn = "2024-01-15" },
			"line 5, inv-2026-0003: run_on is before sub-copperline-fleet starts, on 2024-02-15."},
		{"a run on the next run's day", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0009").RunOn = "2026-12-15"
		}, "line 11, inv-2026-0009: run_on is not before sub-copperline-fleet's next run, on 2026-12-15."},
		{"a run after the end", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0008").RunOn = "2026-08-02" },
			"line 10, inv-2026-0008: run_on is after sub-highline-it ended, on 2026-08-01."},
		{"a run after a cancellation's last day", func(f *importfile.File) {
			s := subOf(t, f, "sub-harbor-it")
			s.NextRunOn, s.CancelledAt, s.CancelledBy, s.CancelEndsOn =
				"", "2026-11-10T09:00:00-05:00", "Lena Fields", "2026-11-30"
		}, "line 15, inv-2026-0013: run_on is after sub-harbor-it's last day, 2026-11-30, as it was cancelled."},
		{"two invoices of one run", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0001").RunOn = "2025-12-01" },
			"line 3, inv-2026-0001: it is sub-harbor-it's run on 2025-12-01, as inv-2025-0431 on line 2 is: a run " +
				"makes one invoice."},
		{"more invoices than runs", func(f *importfile.File) { subOf(t, f, "sub-copperline-fleet").Runs = 1 },
			"subscriptions.jsonl, line 2, sub-copperline-fleet: runs is 1, and 2 invoices are of its runs: runs " +
				"counts every run it made."},
		{"another customer's quote", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0013").Quote = "q-juniper-cabling"
		}, "line 15, inv-2026-0013: quote is Juniper Ridge Veterinary's, and the invoice is Harbor & Pine Dental's: " +
			"a quote's invoice bills its customer."},
		{"a quote not approved", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0013").Quote = "q-harbor-refresh"
		}, "line 15, inv-2026-0013: quote is QUO-2026-0007, which is pending: only a quote that was approved makes " +
			"an invoice."},
		{"a quote billing nothing once", func(f *importfile.File) {
			q := quoteOf(t, f, "q-copperline-it")
			q.Lines, q.Subtotal, q.Total = q.Lines[1:], "0.00", "0.00"
			s := subOf(t, f, "sub-copperline-it")
			s.Lines = s.Lines[:1]
			retotal(t, f)
			invoiceOf(t, f, "inv-2026-0009").Quote = "q-copperline-it"
		}, "line 11, inv-2026-0009: quote is QUO-2026-0004, which bills nothing once: the invoice a quote makes " +
			"bills what it bills once."},
		{"a quote whose part a run still bills", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0009").Quote = "q-copperline-it"
		}, "line 11, inv-2026-0009: quote is QUO-2026-0004, whose one-time part sub-copperline-it still bills with " +
			"its next run: its invoice is made then."},
		{"two invoices of one quote", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0010").Quote = "q-juniper-cabling"
		}, "line 18, inv-2026-0016: quote is QUO-2026-0005, whose one-time part inv-2026-0010 on line 12 bills " +
			"already: a quote makes one invoice of it."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(f)
			w := l.workOut(t, fileOf(t, f), Choices{}, func(*gorm.DB, *work) { t.Error("written") })
			if got := said(w); !strings.Contains(got, tc.says) {
				t.Errorf("problems:\n%s\nwant %q", got, tc.says)
			}
		})
	}
}

// An approved quote that bills something once with an invoice, or later,
// and that no invoice names, offers staff to invoice it on its page: the
// dry run names each. One that bills it with its subscription's run is
// billed then.
func TestApprovedQuotesNoInvoiceNames(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		want   []map[string]string
	}{
		{"one invoiced", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0016").Quote = "" },
			[]map[string]string{{"number": "QUO-2026-0005"}}},
		{"one left to staff", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0016").Quote = ""
			quoteOf(t, f, "q-juniper-cabling").OneTimeAs = models.QuoteOnceLater
		}, []map[string]string{{"number": "QUO-2026-0005"}}},
		{"one billed with its subscription", func(f *importfile.File) {
			subOf(t, f, "sub-copperline-it").Lines[1].Quote = ""
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(f)
			w := l.workOut(t, fileOf(t, f), Choices{}, nil)
			x := warning(w, WarnQuotesUninvoiced)
			switch {
			case tc.want == nil && x != nil:
				t.Errorf("uninvoiced: %+v", x)
			case tc.want != nil && (x == nil || x.Count != len(tc.want) || !reflect.DeepEqual(x.Examples, tc.want)):
				t.Errorf("uninvoiced: %+v, want %v", x, tc.want)
			}
		})
	}
}

func TestInvoicesThatStopTheImport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		says   string
	}{
		{"a number another invoice has", func(f *importfile.File) {
			f.Invoices[1].Number = strings.ToLower(f.Invoices[0].Number)
		}, "invoices.jsonl, line 2, inv-2025-0431: its number is that of inv-2025-0418, on line 1"},
		{"too many addresses", func(f *importfile.File) {
			for i := range 21 {
				f.Invoices[0].SendTo = append(f.Invoices[0].SendTo, strings.Repeat("b", i+1)+"@kestrellaw.example")
			}
		}, "send_to has 21 addresses, and invoices go to 20 at most."},
		{"another currency than its customer's", func(f *importfile.File) { f.Invoices[0].Currency = "CAD" },
			"currency is CAD, and Kestrel Law is billed in USD."},
		{"due before it was issued", func(f *importfile.File) { f.Invoices[0].DueOn = "2025-11-30" },
			"due_on is before issued_on."},
		{"terms too long", func(f *importfile.File) { f.Invoices[0].TermsDays = 366 },
			"terms_days is 366, and terms are from 0 days to 365."},
		{"a way to pay nobody knows", func(f *importfile.File) { f.Invoices[0].WaysOff = []string{"card", "cash"} },
			`ways_off has "cash", and the ways to pay are card, paypal, bank_account, by_hand.`},
		{"a draft with a number", func(f *importfile.File) { invoiceOf(t, f, "inv-summit-january").Number = "D-1" },
			"number is given, and a draft has none until it is sent."},
		{"a draft sent", func(f *importfile.File) {
			invoiceOf(t, f, "inv-summit-january").SentAt = "2026-12-01T08:00:00-05:00"
		}, "sent_at is given, and a draft was never sent."},
		{"a number missing", func(f *importfile.File) { f.Invoices[0].Number = "" },
			"number is missing: every invoice but a draft has one."},
		{"sent_at missing", func(f *importfile.File) { f.Invoices[0].SentAt = "" },
			"sent_at is missing: every invoice but a draft was sent."},
		{"voided_at missing", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0015").VoidedAt = "" },
			"voided_at is missing: a void invoice says when it was voided."},
		{"no reason to void", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0015").VoidReason = " " },
			"void_reason is missing: a void invoice says why."},
		{"voided_at on another", func(f *importfile.File) { f.Invoices[0].VoidedAt = "2026-01-01T08:00:00-05:00" },
			"voided_at is given, and only a void invoice has one."},
		{"a reason on another", func(f *importfile.File) { f.Invoices[0].VoidReason = "Why" },
			"void_reason is given, and only a void invoice has one."},
		{"too many lines", func(f *importfile.File) {
			// An invoice has room for a line of each of its late fees, and of
			// the deposit it takes off, beside its editor's 200.
			for range 200 + settings.MaxLateFees + 1 {
				f.Invoices[0].Lines = append(f.Invoices[0].Lines, f.Invoices[0].Lines[0])
			}
		}, "it has 214 lines, and an invoice has 213 at most."},
		{"an item for nothing", func(f *importfile.File) { f.Invoices[0].Lines[0].Description = "" },
			"lines[1].description is missing: every item says what it is for."},
		{"an item without a quantity", func(f *importfile.File) { f.Invoices[0].Lines[0].Quantity = "" },
			"lines[1].quantity is missing: every item has one."},
		{"an item of nothing", func(f *importfile.File) { f.Invoices[0].Lines[0].Quantity = "0" },
			"lines[1].quantity is 0: a quantity is above 0, and a million at most."},
		{"an item of too many", func(f *importfile.File) { f.Invoices[0].Lines[0].Quantity = "1000000.001" },
			"lines[1].quantity is 1000000.001: a quantity is above 0, and a million at most."},
		{"an item without a price", func(f *importfile.File) { f.Invoices[0].Lines[0].UnitPrice = "" },
			"lines[1].unit_price is missing: every item has one."},
		{"an item's price below 0", func(f *importfile.File) { f.Invoices[0].Lines[0].UnitPrice = "-1.00" },
			"lines[1].unit_price is below 0: a price never is, and a discount takes money off."},
		{"an item that is a discount", func(f *importfile.File) { f.Invoices[0].Lines[0].DiscountPercent = "5" },
			"lines[1] gives a discount, and only a discount's line does."},
		{"an item below 0", func(f *importfile.File) { f.Invoices[0].Lines[0].Amount = "-1800.00" },
			"lines[1].amount is below 0, and only a discount's is."},
		{"a discount with a quantity", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0012").Lines[2].Quantity = "1"
		}, "lines[3] gives a quantity or a price, and only an item's line does."},
		{"a discount of both kinds", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0012").Lines[2].DiscountAmount = "227.25"
		}, "lines[3] gives discount_percent and discount_amount: a discount gives one of them."},
		{"a discount of neither kind", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0012").Lines[2].DiscountPercent = ""
		}, "lines[3] gives neither discount_percent nor discount_amount: a discount gives one of them."},
		{"a discount of no share", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0012").Lines[2].DiscountPercent = "0"
		}, "lines[3].discount_percent is 0: a discount is above 0."},
		{"a discount of no amount", func(f *importfile.File) {
			l := &invoiceOf(t, f, "inv-2026-0012").Lines[2]
			l.DiscountPercent, l.DiscountAmount = "", "0.00"
		}, "lines[3].discount_amount is 0.00: a discount is above 0."},
		{"a discount above 0", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0012").Lines[2].Amount = "227.25"
		}, "lines[3].amount is above 0, and a discount's is 0 or below."},
		{"an amount with too many places", func(f *importfile.File) { f.Invoices[0].Lines[0].Amount = "1800.001" },
			"lines[1].amount has more places than USD has."},
		{"an amount beyond what is kept", func(f *importfile.File) { f.Invoices[0].Total = "10000000000.01" },
			"total is 10000000000.01, and an amount is 10000000000.00 at most either side of 0."},
		{"a tax on less than nothing", func(f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0013").Taxes[0].Base = "-620.00"
		}, "taxes[1].base is below 0."},
		{"a tax below 0", func(f *importfile.File) {
			inv := invoiceOf(t, f, "inv-2026-0013")
			inv.Taxes[0].Amount, inv.Tax, inv.Total = "-34.10", "-34.10", "1535.90"
		}, "taxes[1].amount is below 0."},
		{"lines that do not add up", func(f *importfile.File) { f.Invoices[0].Lines[0].Amount = "1799.99" },
			"invoices.jsonl, line 1, inv-2025-0418: its lines come to 1799.99, not its subtotal of 1800.00."},
		{"taxes that do not add up", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0013").Tax = "34.00" },
			"its taxes come to 34.10, not its tax of 34.00."},
		{"a total that does not add up", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0013").Total = "1604.00" },
			"its subtotal and tax come to 1604.10, not its total of 1604.00."},
		{"a total below 0", func(f *importfile.File) {
			inv := invoiceOf(t, f, "inv-summit-january")
			inv.Lines[0].Amount, inv.Subtotal, inv.Total = "-120.00", "-120.00", "-120.00"
		}, "total is below 0."},
		{"a draft paid", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").Allocations[0].Invoice = "inv-summit-january"
		}, "inv-summit-january: payments pay 120.00 of it, and a draft is paid nothing."},
		{"a void invoice paid", func(f *importfile.File) {
			paymentOf(t, f, "pay-bluebird-november").Allocations[0].Invoice = "inv-2026-0015"
		}, "inv-2026-0015: payments, less refunds, pay 650.00 of it, and a void invoice is paid nothing."},
		{"paid more than its total", func(f *importfile.File) {
			p := paymentOf(t, f, "pay-copperline-december")
			p.Amount, p.Allocations[0].Amount = "1500.00", "1500.00"
		}, "inv-2026-0009: payments pay 1500.00 of it, more than its total of 1450.00."},
		{"due, and paid", func(f *importfile.File) { f.Invoices[0].Status = models.InvoiceDue },
			"inv-2025-0418: payments pay all of its 1800.00, so it is paid, not due."},
		{"paid, and due", func(f *importfile.File) { invoiceOf(t, f, "inv-2026-0009").Status = models.InvoicePaid },
			"inv-2026-0009: payments pay 450.00 of its 1450.00, so it is due, not paid."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(f)
			w := l.workOut(t, fileOf(t, f), Choices{}, func(*gorm.DB, *work) { t.Error("written") })
			if got := said(w); !strings.Contains(got, tc.says) {
				t.Errorf("problems:\n%s\nwant %q", got, tc.says)
			}
		})
	}
}

func TestInvoicesWorthKnowing(t *testing.T) {
	l := newLab(t)
	l.rules.v.General.Address = "12 Pearl Street\n\nBurlington, VT 05401\n"
	f := sample(t)
	f.Invoices[0].Lines[0].Amount, f.Invoices[0].Subtotal, f.Invoices[0].Total = "1700.00", "1700.00", "1700.00"
	paymentOf(t, f, "pay-2025-0397").Amount = "1700.00"
	paymentOf(t, f, "pay-2025-0397").Allocations[0].Amount = "1700.00"
	f.Invoices[1].RemindersOff = true
	w := l.workOut(t, fileOf(t, f), Choices{}, nil)
	x := warning(w, WarnItemAmounts)
	if x == nil || x.Count != 1 || x.Examples[0]["number"] != "INV-2025-0418" || x.Examples[0]["line"] != "1" ||
		x.Examples[0]["amount"] != "170000" || x.Examples[0]["quantity"] != "1" ||
		x.Examples[0]["unit_price"] != "180000" || x.Examples[0]["currency"] != "USD" {
		t.Errorf("item amounts: %+v", x)
	}
	// The 19 invoices sent, and the 4 quotes.
	if x := warning(w, WarnBusiness); x == nil || x.Count != 23 ||
		x.Values["address"] != "12 Pearl Street, Burlington, VT 05401" || x.Values["business"] != "Northwind IT" {
		t.Errorf("business: %+v", x)
	}
	if x := warning(w, WarnVoid); x == nil || x.Examples[0]["number"] != "INV-2026-0015" ||
		x.Examples[0]["reason"] != "Billed twice" {
		t.Errorf("void: %+v", x)
	}
	if x := warning(w, WarnTaxesKept); x == nil || x.Count != 20 || x.Values["by"] != l.rules.v.Taxes.By {
		t.Errorf("taxes kept: %+v", x)
	}
	if x := warning(w, WarnOptOuts); x == nil || x.Count != 2 {
		t.Errorf("opt-outs: %+v", x)
	}
	if x := warning(w, WarnAutopayOff); x == nil || x.Count != 8 {
		t.Errorf("autopay off: %+v", x)
	}

	// A draft's item is named by the file's id; an item whose quantity or
	// price is wrong says nothing of its amount.
	l = newLab(t)
	f = sample(t)
	draft := invoiceOf(t, f, "inv-summit-january")
	draft.Lines = append(draft.Lines, draft.Lines[0], draft.Lines[0])
	draft.Lines[1].Amount, draft.Lines[2].Quantity, draft.Lines[2].Amount = "0.00", "0", "0.00"
	w = l.workOut(t, fileOf(t, f), Choices{}, nil)
	if x := warning(w, WarnItemAmounts); x == nil || x.Count != 1 || x.Examples[0]["number"] != "inv-summit-january" {
		t.Errorf("item amounts: %+v", x)
	}
}

func TestAnInvoiceWhosePricesIncludeTheTax(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	inv := invoiceOf(t, f, "inv-2026-0013")
	inv.Lines[1].UnitPrice, inv.Lines[1].Amount = "654.10", "654.10"
	inv.Subtotal, inv.Total = "1570.00", "1604.10"
	l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, w *work) {
		if got := invoicesOf(t, tx)["INV-2026-0013"]; got.Subtotal != 157000 || got.Total != 160410 {
			t.Errorf("%+v", got)
		}
	})
}

func TestWritingInvoicesFails(t *testing.T) {
	// What a sent invoice says is read as a sent quote's is, which are
	// written first, so those cases leave the quotes out.
	quotesLeft := []string{"quotes"}
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
		leave []string
	}{
		{"an invoice", testsupport.Fault{Op: testsupport.Create, Table: "invoices"}, nil},
		// After the read of the fields set by hand, which the file's are
		// written after.
		{"what a sent invoice says", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields", After: 1},
			quotesLeft},
		{"freezing it", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, nil},
		{"the lines", testsupport.Fault{Op: testsupport.Create, Table: "invoice_lines"}, nil},
		{"the taxes", testsupport.Fault{Op: testsupport.Create, Table: "invoice_taxes"}, nil},
		{"reading the lines back", testsupport.Fault{Op: testsupport.Query, Table: "invoice_lines"}, nil},
		{"reading the taxes back", testsupport.Fault{Op: testsupport.Query, Table: "invoice_taxes"}, nil},
		{"a payment", testsupport.Fault{Op: testsupport.Create, Table: "payments"}, nil},
		{"what the payments paid", testsupport.Fault{Op: testsupport.Create, Table: "payment_allocations"}, nil},
		{"reading that back", testsupport.Fault{Op: testsupport.Query, Table: "payment_allocations"}, nil},
		{"moving a count on", testsupport.Fault{Op: testsupport.Query, Table: "counters"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.tryWorkOut(Sample(), Choices{Leave: tc.leave}, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}

func TestWhenCreditWasApplied(t *testing.T) {
	l := newLab(t)
	w := l.svc.newWork(&Batch{File: &importfile.File{}}, l.alex)
	recorded := time.Date(2026, 9, 10, 13, 0, 0, 0, time.UTC)
	// The day's start in New York, after the payment was recorded.
	if got := w.appliedAt("2026-10-01", recorded); !got.Equal(time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)) {
		t.Errorf("applied at %v", got)
	}
	// Never before the payment was recorded.
	if got := w.appliedAt("2026-09-10", recorded); !got.Equal(recorded) {
		t.Errorf("applied at %v", got)
	}
}
