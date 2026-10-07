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
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

func TestPaymentsThatStopTheImport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		says   string
	}{
		{"a number another payment has", func(f *importfile.File) {
			f.Payments[1].Number = strings.ToLower(f.Payments[0].Number)
		}, "payments.jsonl, line 2, pay-2025-0397: its number is that of pay-2025-0388, on line 1: each payment's " +
			"number is its own."},
		{"another currency than its customer's", func(f *importfile.File) { f.Payments[0].Currency = "CAD" },
			"currency is CAD, and Harbor & Pine Dental is billed in USD."},
		{"nothing paid", func(f *importfile.File) {
			p := paymentOf(t, f, "pay-summit-september")
			p.Amount, p.Allocations = "0.00", nil
		}, "amount is 0.00: a payment is above 0."},
		{"an amount with too many places", func(f *importfile.File) { f.Payments[0].Amount = "950.001" },
			"pay-2025-0388: amount has more places than USD has."},
		{"an allocation of nothing", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").Allocations[0].Amount = "0.00"
		}, "allocations[1].amount is 0.00: an allocation is above 0."},
		{"an allocation with too many places", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").Allocations[0].Amount = "120.001"
		}, "allocations[1].amount has more places than USD has."},
		{"another customer's invoice", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").Allocations[0].Invoice = "inv-2026-0009"
		}, "allocations[1] is to INV-2026-0009, an invoice of Copperline Logistics: a payment pays its own " +
			"customer's invoices."},
		{"credit applied on no day", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").Allocations[1].AppliedOn = ""
		}, "allocations[2].applied_on is missing: credit applied says the day it was."},
		{"a day applied without credit", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").Allocations[0].AppliedOn = "2026-09-10"
		}, "allocations[1].applied_on is given, and only credit applied has one."},
		{"credit applied before the payment came", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").Allocations[1].AppliedOn = "2026-09-09"
		}, "allocations[2].applied_on is before received_on: a payment's credit is applied once it came in."},
		{"more paid than came", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").Amount = "200.00"
		}, "its allocations come to 240.00, more than its amount of 200.00."},
		{"less than nothing to give back", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").GiveBack = "-1.00"
		}, "give_back is -1.00: what is to go back is 0 or more."},
		{"money to give back with too many places", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").GiveBack = "1.001"
		}, "pay-summit-september: give_back has more places than USD has."},
		{"more to give back than went to no invoice", func(f *importfile.File) {
			paymentOf(t, f, "pay-summit-september").GiveBack = "150.01"
		}, "give_back is 150.01, and 150.00 of it went to no invoice and is left once its refunds are taken off."},
		{"more to give back than its refunds left", func(f *importfile.File) {
			f.Payments = append(f.Payments, importfile.Payment{
				ID: "pay-mapleton-back", Customer: "cus-mapleton", Method: models.MethodCheck, Amount: "80.00",
				Currency: "USD", ReceivedOn: "2026-12-07", Status: models.PaymentPartRefunded, GiveBack: "80.00",
			})
			f.Refunds = append(f.Refunds, importfile.Refund{
				ID: "ref-mapleton-back", Payment: "pay-mapleton-back", Amount: "30.00",
				Reason: models.RefundCustomerAsked, RefundedOn: "2026-12-08",
			})
		}, "pay-mapleton-back: give_back is 80.00, and 50.00 of it went to no invoice and is left once its refunds " +
			"are taken off."},
		{"a card fee below nothing", func(f *importfile.File) {
			f.Payments[0].Fee, f.Payments[0].FeeRate = "-28.80", "3"
		}, "pay-2025-0388: fee is -28.80: a fee is 0 or more."},
		{"a card fee with too many places", func(f *importfile.File) {
			f.Payments[0].Fee, f.Payments[0].FeeRate = "28.801", "3"
		}, "pay-2025-0388: fee has more places than USD has."},
		{"a fixed part below nothing", func(f *importfile.File) {
			f.Payments[0].Fee, f.Payments[0].FeeRate, f.Payments[0].FeeFixed = "28.20", "3", "-0.30"
		}, "pay-2025-0388: fee_fixed is -0.30: a fee's fixed part is 0 or more."},
		{"a fixed part with too many places", func(f *importfile.File) {
			f.Payments[0].Fee, f.Payments[0].FeeFixed = "0.30", "0.305"
		}, "pay-2025-0388: fee_fixed has more places than USD has."},
		{"a fee on a check", func(f *importfile.File) {
			p := paymentOf(t, f, "pay-2025-0397")
			p.Fee, p.FeeRate = "54.00", "3"
		}, "pay-2025-0397: fee is 54.00, and method is check: a fee is paid on top by card or with PayPal alone."},
		{"a fee's terms without the fee", func(f *importfile.File) { f.Payments[0].FeeRate = "3" },
			"pay-2025-0388: fee_rate or fee_fixed is given without a fee above 0: they are a fee's terms."},
		{"a fee's terms with a fee of nothing", func(f *importfile.File) {
			f.Payments[0].Fee, f.Payments[0].FeeFixed = "0.00", "0.30"
		}, "pay-2025-0388: fee_rate or fee_fixed is given without a fee above 0: they are a fee's terms."},
		{"a fee without its terms", func(f *importfile.File) {
			f.Payments[0].Fee, f.Payments[0].FeeRate, f.Payments[0].FeeFixed = "28.80", "0", "0.00"
		}, "pay-2025-0388: fee is 28.80, and neither fee_rate nor fee_fixed is above 0: a fee says the terms it " +
			"was worked out by."},
		{"a moment cleared without the day it started", func(f *importfile.File) {
			p := paymentOf(t, f, "pay-copperline-december")
			p.Method, p.ClearedAt = models.MethodBankAccount, "2026-12-03T15:20:00-05:00"
		}, "pay-copperline-december: cleared_at is given, and started_on is missing: a bank payment that cleared " +
			"says the day it started."},
		{"a transfer that started", func(f *importfile.File) {
			paymentOf(t, f, "pay-copperline-december").StartedOn = "2026-11-30"
		}, "pay-copperline-december: started_on is given, and method is transfer: only a bank payment clears after " +
			"it starts."},
		{"a start after it cleared", func(f *importfile.File) {
			p := paymentOf(t, f, "pay-copperline-december")
			p.Method, p.StartedOn = models.MethodBankAccount, "2026-12-04"
		}, "pay-copperline-december: started_on is after received_on: a bank payment clears on or after the day it " +
			"started."},
		{"a processing fee without its currency", func(f *importfile.File) { f.Payments[0].ProviderFee = "28.85" },
			"pay-2025-0388: provider_fee and provider_fee_currency are given together, or neither is."},
		{"a processing fee's currency without the fee", func(f *importfile.File) {
			f.Payments[0].ProviderFeeCurrency = "USD"
		}, "pay-2025-0388: provider_fee and provider_fee_currency are given together, or neither is."},
		{"a processing fee in no currency", func(f *importfile.File) {
			f.Payments[0].ProviderFee, f.Payments[0].ProviderFeeCurrency = "28.85", "US"
		}, "pay-2025-0388: provider_fee_currency is US: a currency is its three letters, as ISO 4217 writes it."},
		{"a processing fee below nothing", func(f *importfile.File) {
			f.Payments[0].ProviderFee, f.Payments[0].ProviderFeeCurrency = "-28.85", "USD"
		}, "pay-2025-0388: provider_fee is -28.85: what was kept is 0 or more."},
		{"a processing fee with too many places", func(f *importfile.File) {
			f.Payments[0].ProviderFee, f.Payments[0].ProviderFeeCurrency = "28.5", "JPY"
		}, "pay-2025-0388: provider_fee has more places than JPY has."},
		{"a dispute fee without its currency", func(f *importfile.File) { f.Payments[0].DisputeFee = "15.00" },
			"pay-2025-0388: dispute_fee and dispute_fee_currency are given together, or neither is."},
		{"a dispute fee's currency without the fee", func(f *importfile.File) { f.Payments[0].DisputeFeeCurrency = "USD" },
			"pay-2025-0388: dispute_fee and dispute_fee_currency are given together, or neither is."},
		{"a dispute fee in no currency", func(f *importfile.File) {
			f.Payments[0].DisputeFee, f.Payments[0].DisputeFeeCurrency = "15.00", "U$"
		}, "pay-2025-0388: dispute_fee_currency is U$: a currency is its three letters, as ISO 4217 writes it."},
		{"a dispute fee below nothing", func(f *importfile.File) {
			f.Payments[0].DisputeFee, f.Payments[0].DisputeFeeCurrency = "-15.00", "USD"
		}, "pay-2025-0388: dispute_fee is -15.00: what was kept is 0 or more."},
		{"a dispute fee with too many places", func(f *importfile.File) {
			f.Payments[0].DisputeFee, f.Payments[0].DisputeFeeCurrency = "15.5", "JPY"
		}, "pay-2025-0388: dispute_fee has more places than JPY has."},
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

// What a payment provider kept of a payment as its own fee, and for its
// disputes, comes across with it, each in the currency the provider kept it
// in, even one other than the payment's, as a cost that takes nothing off
// the payment or its invoices; a payment without either has neither.
func TestWhatAProviderKept(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	juniper := paymentOf(t, f, "pay-juniper-website")
	juniper.ProviderFee, juniper.ProviderFeeCurrency = "19.01", "usd"
	juniper.DisputeFee, juniper.DisputeFeeCurrency = "15.00", "usd"
	f.Payments[0].ProviderFee, f.Payments[0].ProviderFeeCurrency = "1234", "JPY"
	f.Payments[0].DisputeFee, f.Payments[0].DisputeFeeCurrency = "0.00", "EUR"
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
		payments := paymentsOf(t, tx)
		type fee struct {
			fee      int64
			currency string
		}
		for number, want := range map[string]struct{ kept, disputes fee }{
			"PAY-2026-0004":      {fee{1901, "USD"}, fee{1500, "USD"}},
			f.Payments[0].Number: {fee{1234, "JPY"}, fee{0, "EUR"}},
		} {
			p := payments[number]
			if p.ProviderFee == nil || *p.ProviderFee != want.kept.fee || p.ProviderFeeCurrency != want.kept.currency {
				t.Errorf("%s kept %v %q of it, want %d %s", number, p.ProviderFee, p.ProviderFeeCurrency,
					want.kept.fee, want.kept.currency)
			}
			if p.DisputeFee == nil || *p.DisputeFee != want.disputes.fee ||
				p.DisputeFeeCurrency != want.disputes.currency || p.DisputeFeeMoves != 0 {
				t.Errorf("%s kept %v %q from %d movements, want %d %s", number, p.DisputeFee, p.DisputeFeeCurrency,
					p.DisputeFeeMoves, want.disputes.fee, want.disputes.currency)
			}
		}
		if p := payments[f.Payments[1].Number]; p.ProviderFee != nil || p.ProviderFeeCurrency != "" ||
			p.DisputeFee != nil || p.DisputeFeeCurrency != "" {
			t.Errorf("%s kept %v %q, and %v %q", p.Number, p.ProviderFee, p.ProviderFeeCurrency, p.DisputeFee,
				p.DisputeFeeCurrency)
		}
		if inv := invoicesOf(t, tx)["INV-2026-0004"]; inv.Status != models.InvoicePaid || inv.AmountPaid != 64500 {
			t.Errorf("INV-2026-0004: %+v", inv)
		}
	})
	if got := said(w); got != "" {
		t.Errorf("problems:\n%s", got)
	}
}

// A bank payment that cleared after it started comes as BillCycle keeps one
// its bank cleared: started on its started_on, and cleared on the day its
// money came in, at the moment the file says, or at the start of that day
// where the business is, never before it was recorded; one whose file says
// no start, as a file written before, came in as it started.
func TestABankPaymentThatCleared(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		started, at, created  string
		receivedOn, clearedOn string
		// clearedAt is the moment it cleared, and the zero time none.
		clearedAt time.Time
	}{
		{"at the moment it says", "2026-11-30", "2026-12-03T15:20:00-05:00", "2026-11-30T09:00:00-05:00",
			"2026-11-30", "2026-12-03", time.Date(2026, 12, 3, 20, 20, 0, 0, time.UTC)},
		{"at the start of its day", "2026-11-30", "", "2026-11-30T09:00:00-05:00",
			"2026-11-30", "2026-12-03", time.Date(2026, 12, 3, 5, 0, 0, 0, time.UTC)},
		{"as it was made", "2026-12-03", "", "2026-12-03T10:00:00-05:00",
			"2026-12-03", "2026-12-03", time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC)},
		{"with no start", "", "", "2026-12-03T10:00:00-05:00", "2026-12-03", "", time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			copperline := paymentOf(t, f, "pay-copperline-december")
			copperline.Method, copperline.StartedOn, copperline.ClearedAt = models.MethodBankAccount, tc.started, tc.at
			copperline.CreatedAt = tc.created
			w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
				p := paymentsOf(t, tx)["PAY-2026-0011"]
				cleared := p.ClearedAt == nil && tc.clearedAt.IsZero() ||
					p.ClearedAt != nil && p.ClearedAt.Equal(tc.clearedAt)
				if p.Method != models.MethodBankAccount || p.Status != models.PaymentSucceeded ||
					p.ReceivedOn != tc.receivedOn || p.ClearedOn != tc.clearedOn || !cleared {
					t.Errorf("Copperline's payment: %+v", p)
				}
				if inv := invoicesOf(t, tx)["INV-2026-0009"]; inv.Status != models.InvoiceDue || inv.AmountPaid == 0 {
					t.Errorf("INV-2026-0009: %+v", inv)
				}
			})
			if got := said(w); got != "" {
				t.Errorf("problems:\n%s", got)
			}
		})
	}
}

func TestPaymentsWorthKnowing(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	f.Payments[1].Method = models.MethodPayPal
	w := l.workOut(t, fileOf(t, f), Choices{}, nil)
	if x := warning(w, WarnPaymentsNumbered); x == nil || x.Count != 11 || x.Values["first"] != "PAY-2026-0001" ||
		x.Values["last"] != "PAY-2026-0011" {
		t.Errorf("numbered: %+v", x)
	}
	if x := warning(w, WarnProviderPayments); x == nil || x.Count != 6 || x.Values["card"] != "5" ||
		x.Values["paypal"] != "1" {
		t.Errorf("by a provider: %+v", x)
	}
	var next []*Warning
	for _, x := range w.warnings {
		if x.Code == WarnNextNumber {
			next = append(next, x)
		}
	}
	// Each kind is said in the order Settings › Invoices & quotes lists
	// them, and every quote's number moves its count, a draft's too.
	if len(next) != 4 || next[0].Values["kind"] != models.CounterInvoice || next[0].Values["last"] != "INV-2026-0017" ||
		next[0].Values["next"] != "INV-2026-0018" || next[0].Count != 19 ||
		next[1].Values["kind"] != models.CounterQuote || next[1].Values["last"] != "QUO-2026-0008" ||
		next[1].Values["next"] != "QUO-2026-0009" || next[1].Count != 5 ||
		next[2].Values["kind"] != models.CounterCreditNote || next[2].Values["last"] != "CN-2026-0003" ||
		next[2].Values["next"] != "CN-2026-0004" || next[2].Count != 3 || next[3].Values["next"] != "PAY-2026-0012" {
		for _, x := range next {
			t.Errorf("next number: %+v", x)
		}
	}
}

func TestNumbersThatDoNotFit(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	f.Invoices[0].Number, f.Invoices[1].Number = "K-418", "H-431"
	w := l.workOut(t, fileOf(t, f), Choices{}, nil)
	x := warning(w, WarnNextNumber)
	if x == nil || x.Values["misfits"] != "2" || x.Values["first_misfit"] != "K-418" ||
		x.Values["last_misfit"] != "H-431" {
		t.Errorf("next number: %+v", x)
	}

	// With another form, none fits, and the count stays as it was set.
	l = newLab(t)
	l.rules.v.Invoicing.InvoiceFormat = "B{year}-{number}"
	w = l.workOut(t, Sample(), Choices{}, nil)
	x = warning(w, WarnNoNumberFits)
	if x == nil || x.Values["kind"] != models.CounterInvoice || x.Values["next"] != "B2026-0001" ||
		x.Values["misfits"] != "19" || x.Values["last"] != "" {
		t.Errorf("no number fits: %+v", x)
	}
}

func TestOnlyDraftsMoveNoCount(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	var drafts []importfile.Invoice
	for _, inv := range f.Invoices {
		if inv.Status == models.InvoiceDraft {
			drafts = append(drafts, inv)
		}
	}
	f.Invoices, f.Payments, f.CreditNotes, f.Refunds, f.Projects, f.TimeEntries = drafts, nil, nil, nil, nil, nil
	// A quote has its number from the day it is drafted, so that quotes
	// move their count whatever their status: none comes here.
	f.Quotes, f.Subscriptions = nil, nil
	f.Manifest.Totals = importfile.Totals{}
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
		var n int64
		tx.Model(&models.Counter{}).Count(&n)
		if n != 0 {
			t.Errorf("%d counts moved", n)
		}
	})
	if warning(w, WarnNextNumber) != nil || warning(w, WarnPaymentsNumbered) != nil {
		t.Error("a count said to move")
	}
}

func TestPaymentsLeftOut(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	// An allocation the payments' own checks would refuse brings nothing.
	summit := paymentOf(t, f, "pay-summit-september")
	summit.Allocations = append(summit.Allocations,
		importfile.Allocation{Invoice: "inv-2026-0006", Amount: "0.00"},
		importfile.Allocation{Invoice: "inv-2026-0006", Amount: "1.001"})
	w := l.workOut(t, fileOf(t, f), Choices{Leave: []string{"payments"}}, func(tx *gorm.DB, w *work) {
		var n int64
		tx.Model(&models.Payment{}).Count(&n)
		invs := invoicesOf(t, tx)
		credited, partly := invs["INV-2026-0011"], invs["INV-2026-0009"]
		if n != 0 || credited.AmountPaid != 12000 || credited.AmountCredit != 12000 || credited.PaidOn != "2026-10-01" ||
			partly.AmountPaid != 45000 || partly.PaidOn != "" {
			t.Errorf("%d payments; INV-2026-0011 %+v; INV-2026-0009 %+v", n, credited, partly)
		}
	})
	if x := warning(w, WarnUnlinked); x == nil || x.Values["link"] != "invoice_payments" || x.Count != 13 {
		t.Errorf("unlinked: %+v", x)
	}
	if warning(w, WarnPaymentsNumbered) != nil {
		t.Error("payments left out were numbered")
	}

	// With the invoices left out too, nothing is kept of what was paid.
	b, _, err := FileSource().Read(context.Background(), Staged{Data: Sample()}, Choices{Leave: []string{"tax_rates"}})
	if err != nil || b.Paid != nil || b.Unlinked["invoice_payments"] != 0 {
		t.Errorf("%+v, %v", b, err)
	}
}

// Money that went to no invoice that staff marked to give back as they
// recorded the payment comes across as BillCycle keeps it: the payment says
// it is to go back, none of it is its customer's account credit, and what
// is left of it once the payment's refunds took theirs, which take it
// first, waits for a refund to take it. Marked and all gone back, it still
// says it was marked; and a payment that gives none keeps what it left as
// account credit.
func TestMoneyToGiveBack(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	// Summit Peak's check for 100.00 paid nothing, and all of it is to go
	// back; Mapleton's 80.00 paid nothing either, and 30.00 of it has gone
	// back; and all of Juniper Ridge's 20.00 has.
	for _, p := range []struct{ id, check, customer, amount, status, back string }{
		{"pay-summit-back", "Check 4410", "cus-summit-peak", "100.00", models.PaymentSucceeded, "100.00"},
		{"pay-mapleton-back", "Check 2231", "cus-mapleton", "80.00", models.PaymentPartRefunded, "50.00"},
		{"pay-juniper-back", "Check 518", "cus-juniper-ridge", "20.00", models.PaymentRefunded, "0.00"},
	} {
		f.Payments = append(f.Payments, importfile.Payment{
			ID: p.id, Customer: p.customer, Method: models.MethodCheck, Reference: p.check,
			Amount: importfile.Money(p.amount), Currency: "USD", ReceivedOn: "2026-12-07", Status: p.status,
			GiveBack: importfile.Money(p.back),
		})
	}
	for _, r := range []struct{ id, payment, amount string }{
		{"ref-mapleton-back", "pay-mapleton-back", "30.00"}, {"ref-juniper-back", "pay-juniper-back", "20.00"},
	} {
		f.Refunds = append(f.Refunds, importfile.Refund{
			ID: r.id, Payment: r.payment, Amount: importfile.Money(r.amount), Reason: models.RefundCustomerAsked,
			RefundedOn: "2026-12-08",
		})
	}
	f.Manifest.Totals.Payments = map[string]importfile.PaymentTotals{"USD": {Amount: "13265.00", Unapplied: "300.00"}}
	f.Manifest.Totals.Refunds = map[string]importfile.RefundTotals{"USD": {Amount: "820.00"}}
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
		byCheck := map[string]models.Payment{}
		for _, p := range paymentsOf(t, tx) {
			byCheck[p.Reference] = p
		}
		for check, want := range map[string]struct {
			status, leftOver    string
			unapplied, giveBack int64
		}{
			"Check 4410": {models.PaymentSucceeded, models.LeftGiveBack, 10000, 10000},
			"Check 2231": {models.PaymentPartRefunded, models.LeftGiveBack, 5000, 5000},
			"Check 518":  {models.PaymentRefunded, models.LeftGiveBack, 0, 0},
			// Summit Peak's check of September, whose 150.00 left is its
			// account credit.
			"Check 1187": {models.PaymentSucceeded, models.LeftCredit, 15000, 0},
		} {
			p := byCheck[check]
			if p.Status != want.status || p.LeftOver != want.leftOver || p.Unapplied != want.unapplied ||
				p.GiveBack != want.giveBack || p.Credit() != want.unapplied-want.giveBack {
				t.Errorf("%s: %+v", check, p)
			}
		}
	})
	if got := said(w); got != "" {
		t.Errorf("problems:\n%s", got)
	}
}
