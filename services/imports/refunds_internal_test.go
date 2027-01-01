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
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
)

// refundOf is the file's refund with id.
func refundOf(t *testing.T, f *importfile.File, id string) *importfile.Refund {
	t.Helper()
	for i := range f.Refunds {
		if f.Refunds[i].ID == id {
			return &f.Refunds[i]
		}
	}
	t.Fatalf("no refund %s", id)
	return nil
}

// paymentsOf are the payments tx holds, by their numbers.
func paymentsOf(t *testing.T, tx *gorm.DB) map[string]models.Payment {
	t.Helper()
	var ps []models.Payment
	if err := tx.Order("id").Find(&ps).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]models.Payment{}
	for _, p := range ps {
		out[p.Number] = p
	}
	return out
}

// The sample's refunds come across as giving them leaves them: a credit
// note's credit given back through the payment that paid the invoice it
// was for, which is then part refunded, and the credit note refunded; and a
// payment of an invoice billed twice, given back in full off that invoice,
// which was then voided.
func TestWriteTheSamplesRefunds(t *testing.T) {
	l := newLab(t)
	l.workOut(t, Sample(), Choices{}, func(tx *gorm.DB, _ *work) {
		pays, invs, ns := paymentsOf(t, tx), invoicesOf(t, tx), notesOf(t, tx)
		var rs []models.Refund
		tx.Order("id").Find(&rs)
		if len(rs) != 2 {
			t.Fatalf("%d refunds", len(rs))
		}
		kestrel, twice := pays["PAY-2026-0002"], pays["PAY-2026-0010"]
		closed := ns["CN-2026-0001"]
		if r := rs[0]; r.PaymentID != kestrel.ID || r.Amount != 12000 || r.Fee != 0 || r.ProviderRefund != "" ||
			r.Reason != models.RefundCreditNote || r.Note != closed.Reason || r.RefundedOn != "2026-02-06" ||
			r.RefundedBy != "Alex Rivera" || !r.CreatedAt.Equal(time.Date(2026, 2, 6, 19, 0, 0, 0, time.UTC)) ||
			r.CreditNoteID == nil || *r.CreditNoteID != closed.ID {
			t.Errorf("the credit note's refund: %+v", r)
		}
		if r := rs[1]; r.PaymentID != twice.ID || r.Amount != 65000 || r.Reason != models.RefundBilledByMistake ||
			!strings.HasPrefix(r.Note, "November's website") || r.RefundedOn != "2026-11-03" || r.CreditNoteID != nil {
			t.Errorf("the payment's refund: %+v", r)
		}
		var offs []models.RefundAllocation
		tx.Order("id").Find(&offs)
		if len(offs) != 1 || offs[0].RefundID != rs[1].ID || offs[0].InvoiceID != invs["INV-2026-0015"].ID ||
			offs[0].Amount != 65000 {
			t.Errorf("what the refunds came off: %+v", offs)
		}
		if kestrel.Status != models.PaymentPartRefunded || kestrel.Unapplied != 0 ||
			twice.Status != models.PaymentRefunded || twice.Unapplied != 0 || twice.Method != models.MethodCard ||
			twice.Provider != "" {
			t.Errorf("the payments: %+v and %+v", kestrel, twice)
		}
		if closed.Status != models.CreditNoteRefunded || closed.Unused != 0 {
			t.Errorf("CN-2026-0001: %+v", closed)
		}
		// The credit note's refund came off no invoice; the payment's left
		// the invoice billed twice paid nothing, which voided it.
		if inv := invs["INV-2026-0002"]; inv.Status != models.InvoicePaid || inv.AmountPaid != 180000 {
			t.Errorf("INV-2026-0002: %+v", inv)
		}
		if inv := invs["INV-2026-0015"]; inv.Status != models.InvoiceVoid || inv.AmountPaid != 0 ||
			inv.AmountCredit != 0 {
			t.Errorf("INV-2026-0015: %+v", inv)
		}
	})
}

// A refund comes off what its payment paid as it came in first, then off
// the credit it applied, and the rest off the credit it left, the money a
// lost dispute took back among them, with its reason; a credit note both
// applied and given back may say either, as BillCycle marks one by what used
// the last of it.
func TestRefundsOfCreditAndOfCreditNotes(t *testing.T) {
	for _, status := range []string{models.CreditNoteApplied, models.CreditNoteRefunded} {
		t.Run(status, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			invoiceOf(t, f, "inv-2026-0011").Status = models.InvoiceDue
			paymentOf(t, f, "pay-summit-september").Status = models.PaymentPartRefunded
			paymentOf(t, f, "pay-harbor-january").Status = models.PaymentPartRefunded
			n := noteOf(t, f, "cn-harbor-workstation")
			n.Status = status
			n.Allocations = []importfile.CreditNoteAllocation{
				{Invoice: "inv-2026-0013", Amount: "50.00", AppliedOn: "2026-12-05"},
			}
			f.Refunds = append(f.Refunds,
				importfile.Refund{
					ID: "ref-summit", Payment: "pay-summit-september", Amount: "200.00",
					Reason: models.RefundDisputeLost, RefundedOn: "2026-11-15",
					Allocations: []importfile.RefundAllocation{{Invoice: "inv-2026-0011", Amount: "50.00"}},
				},
				importfile.Refund{
					ID: "ref-harbor", Payment: "pay-harbor-january", Amount: "55.50",
					Reason: models.RefundCreditNote, CreditNote: "cn-harbor-workstation", RefundedOn: "2026-12-06",
					Note: "Check 1182, mailed.",
				},
			)
			f.Manifest.Totals = importfile.Totals{
				Invoices: map[string]importfile.InvoiceTotals{
					"USD": {Total: "21601.65", Outstanding: "9236.65", Open: 7},
				},
				Payments:      map[string]importfile.PaymentTotals{"USD": {Amount: "13065.00", Unapplied: "0.00"}},
				CreditNotes:   map[string]importfile.CreditNoteTotals{"USD": {Total: "325.50", Unused: "0.00"}},
				Refunds:       map[string]importfile.RefundTotals{"USD": {Amount: "1025.50"}},
				Quotes:        f.Manifest.Totals.Quotes,
				Subscriptions: f.Manifest.Totals.Subscriptions,
				TimeEntries:   f.Manifest.Totals.TimeEntries,
			}
			w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
				pays, invs := paymentsOf(t, tx), invoicesOf(t, tx)
				// 50.00 off the invoice the payment paid from its credit,
				// which is owed that again, and 150.00 off the credit it
				// left.
				if inv := invs["INV-2026-0011"]; inv.Status != models.InvoiceDue || inv.AmountPaid != 7000 ||
					inv.AmountCredit != 7000 || inv.PaidOn != "" {
					t.Errorf("INV-2026-0011: %+v", inv)
				}
				if p := pays["PAY-2026-0007"]; p.Status != models.PaymentPartRefunded || p.Unapplied != 0 {
					t.Errorf("Summit Peak's payment: %+v", p)
				}
				// The credit note's credit went back through what the
				// payment paid, which paid it nothing.
				if p := pays["PAY-2026-0001"]; p.Status != models.PaymentPartRefunded || p.Unapplied != 0 {
					t.Errorf("Harbor & Pine's payment: %+v", p)
				}
				if inv := invs["INV-2026-0001"]; inv.Status != models.InvoicePaid || inv.AmountPaid != 95000 {
					t.Errorf("INV-2026-0001: %+v", inv)
				}
				var r, lost models.Refund
				tx.Where("amount = ?", 5550).Take(&r)
				if r.Note != "Check 1182, mailed." || r.CreditNoteID == nil {
					t.Errorf("the credit note's refund: %+v", r)
				}
				if tx.Where("amount = ?", 20000).Take(&lost); lost.Reason != models.RefundDisputeLost {
					t.Errorf("the dispute's refund: %+v", lost)
				}
				if cn := notesOf(t, tx)["CN-2026-0003"]; cn.Status != status || cn.Unused != 0 {
					t.Errorf("CN-2026-0003: %+v", cn)
				}
			})
			if got := said(w); got != "" {
				t.Errorf("problems:\n%s", got)
			}
		})
	}
}

// A lost dispute's money that came back is written as BillCycle keeps it:
// the loss, with the day the money came back and the moment that was
// recorded, the moment of the import when the file gives none, off no
// invoice; the payment and the invoice it paid stand as though the money
// had never gone, and the refunds' totals, which the file's manifest gives
// unchanged, count it for nothing.
func TestALostDisputesMoneyThatCameBack(t *testing.T) {
	for _, tc := range []struct {
		name, at string
		want     time.Time
	}{
		{"recorded as it came back", "2026-04-20T10:30:00-04:00", time.Date(2026, 4, 20, 14, 30, 0, 0, time.UTC)},
		{"recorded at the import", "", testNow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			f.Refunds = append(f.Refunds, importfile.Refund{
				ID: "ref-juniper", Payment: "pay-juniper-website", Amount: "645.00", Reason: models.RefundDisputeLost,
				RefundedOn: "2026-04-02", ReversedOn: "2026-04-20", ReversedAt: tc.at,
			})
			w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
				p := paymentsOf(t, tx)["PAY-2026-0004"]
				if p.Status != models.PaymentSucceeded || p.Unapplied != 0 {
					t.Errorf("Juniper Ridge's payment: %+v", p)
				}
				var r models.Refund
				if err := tx.Where("payment_id = ?", p.ID).Take(&r).Error; err != nil {
					t.Fatal(err)
				}
				if r.Amount != 64500 || r.RefundedOn != "2026-04-02" || r.ReversedOn != "2026-04-20" ||
					r.ReversedAt == nil || !r.ReversedAt.Equal(tc.want) {
					t.Errorf("the loss: %+v", r)
				}
				var offs int64
				tx.Model(&models.RefundAllocation{}).Where("refund_id = ?", r.ID).Count(&offs)
				if offs != 0 {
					t.Errorf("the loss came off %d invoices", offs)
				}
				if inv := invoicesOf(t, tx)["INV-2026-0004"]; inv.Status != models.InvoicePaid || inv.AmountPaid != 64500 {
					t.Errorf("INV-2026-0004: %+v", inv)
				}
			})
			if got := said(w); got != "" {
				t.Errorf("problems:\n%s", got)
			}
		})
	}
}

// The processing fee a payment by card or with PayPal carried on top comes
// with it, with the terms it was worked out by, and what its refunds gave
// back of it with them, as BillCycle keeps a refund: all that went back,
// the fee in it, though only what the file's amount says came off the
// invoices and the credit, and the refunds' totals, which the file's
// manifest gives unchanged, count what they gave of the payments' own
// money. A refund of the fee alone, and a lost dispute's money that came
// back, its fee in it, come too; a payment without a fee has none.
func TestCardFeesAndWhatWentBackOfThem(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	twice := paymentOf(t, f, "pay-bluebird-twice")
	twice.Fee, twice.FeeRate, twice.FeeFixed = "19.80", "3", "0.30"
	refundOf(t, f, "ref-bluebird-twice").Fee = "15.00"
	juniper := paymentOf(t, f, "pay-juniper-website")
	juniper.Fee, juniper.FeeRate, juniper.FeeFixed = "19.65", "3", "0.30"
	november := paymentOf(t, f, "pay-bluebird-november")
	november.Method, november.Fee, november.FeeRate, november.FeeFixed = models.MethodPayPal, "23.18", "3.49", "0.49"
	f.Payments[0].Fee, f.Payments[0].FeeFixed = "0.50", "0.50"
	f.Refunds = append(f.Refunds, importfile.Refund{
		ID: "ref-bluebird-fee", Payment: "pay-bluebird-twice", Amount: "0.00", Fee: "4.80",
		Reason: models.RefundCustomerAsked, RefundedOn: "2026-11-05",
	}, importfile.Refund{
		ID: "ref-juniper", Payment: "pay-juniper-website", Amount: "645.00", Fee: "19.65",
		Reason: models.RefundDisputeLost, RefundedOn: "2026-04-02", ReversedOn: "2026-04-20",
	})
	w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
		pays := paymentsOf(t, tx)
		// The fee is no account credit: each paid its invoice whole.
		for number, want := range map[string]struct {
			fee    int64
			rate   int
			fixed  int64
			status string
		}{
			"PAY-2026-0010": {1980, 3000, 30, models.PaymentRefunded},
			"PAY-2026-0004": {1965, 3000, 30, models.PaymentSucceeded},
			"PAY-2026-0009": {2318, 3490, 49, models.PaymentSucceeded},
			"PAY-2025-0388": {50, 0, 50, models.PaymentSucceeded},
			"PAY-2025-0397": {0, 0, 0, models.PaymentSucceeded},
		} {
			p := pays[number]
			if p.Fee != want.fee || p.FeeRate != want.rate || p.FeeFixed != want.fixed || p.Status != want.status ||
				p.Unapplied != 0 {
				t.Errorf("%s: %+v, want %+v", number, p, want)
			}
		}
		var rs []models.Refund
		tx.Order("id").Find(&rs)
		type back struct {
			payment     string
			amount, fee int64
			reversedOn  string
		}
		got := make([]back, len(rs))
		for i, r := range rs {
			for number, p := range pays {
				if p.ID == r.PaymentID {
					got[i] = back{number, r.Amount, r.Fee, r.ReversedOn}
				}
			}
		}
		want := []back{
			{"PAY-2026-0002", 12000, 0, ""}, {"PAY-2026-0010", 66500, 1500, ""}, {"PAY-2026-0010", 480, 480, ""},
			{"PAY-2026-0004", 66465, 1965, "2026-04-20"},
		}
		if !slices.Equal(got, want) {
			t.Errorf("the refunds: %+v, want %+v", got, want)
		}
		var offs []models.RefundAllocation
		tx.Order("id").Find(&offs)
		if len(offs) != 1 || offs[0].RefundID != rs[1].ID || offs[0].Amount != 65000 {
			t.Errorf("what the refunds came off: %+v", offs)
		}
		invs := invoicesOf(t, tx)
		if inv := invs["INV-2026-0015"]; inv.Status != models.InvoiceVoid || inv.AmountPaid != 0 {
			t.Errorf("INV-2026-0015: %+v", inv)
		}
		if inv := invs["INV-2026-0004"]; inv.Status != models.InvoicePaid || inv.AmountPaid != 64500 {
			t.Errorf("INV-2026-0004: %+v", inv)
		}
	})
	if got := said(w); got != "" {
		t.Errorf("problems:\n%s", got)
	}
}

// A refund that says money came back is one a lost dispute made, after
// the loss, off no invoice, and for no more than the payment and its card
// fee.
func TestALostDisputesMoneyThatCameBackThatStopsTheImport(t *testing.T) {
	lost := func(f *importfile.File) *importfile.Refund {
		f.Refunds = append(f.Refunds, importfile.Refund{
			ID: "ref-juniper", Payment: "pay-juniper-website", Amount: "645.00", Reason: models.RefundDisputeLost,
			RefundedOn: "2026-04-02", ReversedOn: "2026-04-20",
		})
		return &f.Refunds[len(f.Refunds)-1]
	}
	for _, tc := range []struct {
		name   string
		change func(r *importfile.Refund)
		says   string
	}{
		{"recorded, with no day", func(r *importfile.Refund) { r.ReversedOn, r.ReversedAt = "", "2026-04-20T10:30:00Z" },
			"refunds.jsonl, line 3, ref-juniper: reversed_at is given, and reversed_on is missing: a lost dispute's " +
				"money that came back says the day it did."},
		{"no dispute's loss", func(r *importfile.Refund) { r.Reason = models.RefundCustomerAsked },
			"reversed_on is given, and reason is customer_asked: only the money a lost dispute took comes back."},
		{"back before it went", func(r *importfile.Refund) { r.ReversedOn = "2026-04-01" },
			"reversed_on is before refunded_on: a lost dispute's money comes back after it went."},
		{"off an invoice", func(r *importfile.Refund) {
			r.Allocations = []importfile.RefundAllocation{{Invoice: "inv-2026-0004", Amount: "645.00"}}
		}, "allocations are given, and a lost dispute's money that came back comes off no invoice."},
		{"more than the payment", func(r *importfile.Refund) { r.Amount = "700.00" },
			"amount is 700.00, more than pay-juniper-website's 645.00: a dispute takes no more than its payment."},
		{"more than the payment's card fee", func(r *importfile.Refund) { r.Fee = "1.00" },
			"fee is 1.00, more than pay-juniper-website's card fee of 0.00: a dispute takes no more than its " +
				"payment."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(lost(f))
			w := l.workOut(t, fileOf(t, f), Choices{}, func(*gorm.DB, *work) { t.Error("written") })
			if got := said(w); !strings.Contains(got, tc.says) {
				t.Errorf("problems:\n%s\nwant %q", got, tc.says)
			}
		})
	}
}

// Left out, the refunds take the payments they gave back from with them, as
// BillCycle knows what can still go back of a payment from its refunds
// alone: the invoices those paid keep what was paid of them, and the credit
// note whose credit went back holds no more of it.
func TestRefundsLeftOut(t *testing.T) {
	l := newLab(t)
	w := l.workOut(t, Sample(), Choices{Leave: []string{"refunds"}}, func(tx *gorm.DB, _ *work) {
		pays, invs := paymentsOf(t, tx), invoicesOf(t, tx)
		var refunds int64
		tx.Model(&models.Refund{}).Count(&refunds)
		if len(pays) != 11 || refunds != 0 {
			t.Errorf("%d payments and %d refunds", len(pays), refunds)
		}
		if inv := invs["INV-2026-0002"]; inv.Status != models.InvoicePaid || inv.AmountPaid != 180000 ||
			inv.PaidOn != "2026-01-14" {
			t.Errorf("INV-2026-0002: %+v", inv)
		}
		if inv := invs["INV-2026-0015"]; inv.Status != models.InvoiceVoid || inv.AmountPaid != 0 {
			t.Errorf("INV-2026-0015: %+v", inv)
		}
		if cn := notesOf(t, tx)["CN-2026-0001"]; cn.Status != models.CreditNoteRefunded || cn.Unused != 0 {
			t.Errorf("CN-2026-0001: %+v", cn)
		}
	})
	if got := said(w); got != "" {
		t.Fatalf("problems:\n%s", got)
	}
	for link, want := range map[string]int{"payment_refunds": 2, "invoice_payments": 1} {
		if got := unlinked(w, link); got != want {
			t.Errorf("unlinked %s: %d, want %d", link, got, want)
		}
	}
}

// Left out with the payments, the refunds leave what they took off the
// invoices taken off: what was paid of each, less what went back of it,
// off what came in first, then off the credit applied.
func TestRefundsLeftOutWithThePayments(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	invoiceOf(t, f, "inv-2026-0011").Status = models.InvoiceDue
	paymentOf(t, f, "pay-summit-september").Status = models.PaymentPartRefunded
	f.Refunds = append(f.Refunds, importfile.Refund{
		ID: "ref-summit", Payment: "pay-summit-september", Amount: "200.00", Reason: models.RefundCustomerAsked,
		RefundedOn: "2026-11-15", Allocations: []importfile.RefundAllocation{
			{Invoice: "inv-2026-0011", Amount: "50.00"}, {Invoice: "inv-2026-0006", Amount: "-1.00"},
		},
	})
	usd := f.Manifest.Totals.Invoices["USD"]
	usd.Outstanding, usd.Open = "9286.65", 7
	f.Manifest.Totals.Invoices["USD"] = usd
	w := l.workOut(t, fileOf(t, f), Choices{Leave: []string{"payments"}}, func(tx *gorm.DB, _ *work) {
		invs := invoicesOf(t, tx)
		if inv := invs["INV-2026-0011"]; inv.Status != models.InvoiceDue || inv.AmountPaid != 7000 ||
			inv.AmountCredit != 7000 {
			t.Errorf("INV-2026-0011: %+v", inv)
		}
		// An amount its own checks would refuse takes nothing off.
		if inv := invs["INV-2026-0006"]; inv.Status != models.InvoicePaid || inv.AmountPaid != 12000 ||
			inv.AmountCredit != 0 {
			t.Errorf("INV-2026-0006: %+v", inv)
		}
		if cn := notesOf(t, tx)["CN-2026-0001"]; cn.Status != models.CreditNoteRefunded || cn.Unused != 0 {
			t.Errorf("CN-2026-0001: %+v", cn)
		}
	})
	if got := said(w); got != "" {
		t.Fatalf("problems:\n%s", got)
	}
}

func TestRefundsThatStopTheImport(t *testing.T) {
	// harborBack gives 50.00 of the credit note Harbor & Pine hold back
	// through the payment that paid their January invoice.
	harborBack := func(f *importfile.File) *importfile.Refund {
		f.Refunds = append(f.Refunds, importfile.Refund{
			ID: "ref-harbor", Payment: "pay-harbor-january", Amount: "50.00", Reason: models.RefundCreditNote,
			CreditNote: "cn-harbor-workstation", RefundedOn: "2026-12-06",
		})
		return &f.Refunds[len(f.Refunds)-1]
	}
	// kestrelBack gives 1750.00 of what Kestrel Law paid in January back
	// off the invoice it paid, at the place in the file at.
	kestrelBack := func(f *importfile.File, at int) {
		f.Refunds = append(f.Refunds[:at], append([]importfile.Refund{{
			ID: "ref-kestrel", Payment: "pay-kestrel-january", Amount: "1750.00", Reason: models.RefundNotDelivered,
			RefundedOn: "2026-03-01", Allocations: []importfile.RefundAllocation{
				{Invoice: "inv-2026-0002", Amount: "1750.00"},
			},
		}}, f.Refunds[at:]...)...)
	}
	// twiceFee gives Bluebird's payment of an invoice billed twice the card
	// fee it carried on top, 15.00 of which went back with it.
	twiceFee := func(f *importfile.File) {
		p := paymentOf(t, f, "pay-bluebird-twice")
		p.Fee, p.FeeRate, p.FeeFixed = "19.80", "3", "0.30"
		refundOf(t, f, "ref-bluebird-twice").Fee = "15.00"
	}
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		says   string
	}{
		{"an amount of nothing", func(f *importfile.File) { refundOf(t, f, "ref-kestrel-closed").Amount = "0.00" },
			"refunds.jsonl, line 1, ref-kestrel-closed: amount is 0.00: a refund is above 0."},
		{"an amount and a fee of nothing", func(f *importfile.File) {
			r := refundOf(t, f, "ref-bluebird-twice")
			r.Amount, r.Fee, r.Allocations = "0.00", "0.00", nil
		}, "refunds.jsonl, line 2, ref-bluebird-twice: amount is 0.00: a refund is above 0."},
		{"an amount below nothing beside a fee", func(f *importfile.File) {
			twiceFee(f)
			r := refundOf(t, f, "ref-bluebird-twice")
			r.Amount, r.Allocations = "-1.00", nil
		}, "ref-bluebird-twice: amount is -1.00: a refund is above 0."},
		{"a fee below nothing", func(f *importfile.File) { refundOf(t, f, "ref-bluebird-twice").Fee = "-1.00" },
			"ref-bluebird-twice: fee is -1.00: what went back of a card fee is 0 or more."},
		{"a fee with too many places", func(f *importfile.File) { refundOf(t, f, "ref-bluebird-twice").Fee = "1.001" },
			"ref-bluebird-twice: fee has more places than USD has."},
		{"a fee with a credit note's credit", func(f *importfile.File) {
			refundOf(t, f, "ref-kestrel-closed").Fee = "1.00"
		}, "ref-kestrel-closed: fee is 1.00, and a credit note's credit goes back with no card fee."},
		{"a fee its payment never carried", func(f *importfile.File) {
			refundOf(t, f, "ref-bluebird-twice").Fee = "1.00"
		}, "ref-bluebird-twice: fee is 1.00, and 0.00 of pay-bluebird-twice's card fee is left to go back."},
		{"more of the fee than is left", func(f *importfile.File) {
			twiceFee(f)
			f.Refunds = append(f.Refunds, importfile.Refund{
				ID: "ref-bluebird-fee", Payment: "pay-bluebird-twice", Amount: "0.00", Fee: "5.00",
				Reason: models.RefundCustomerAsked, RefundedOn: "2026-11-05",
			})
		}, "refunds.jsonl, line 3, ref-bluebird-fee: fee is 5.00, and 4.80 of pay-bluebird-twice's card fee is " +
			"left to go back."},
		{"the fee alone, off an invoice", func(f *importfile.File) {
			twiceFee(f)
			f.Refunds = append(f.Refunds, importfile.Refund{
				ID: "ref-bluebird-fee", Payment: "pay-bluebird-twice", Amount: "0.00", Fee: "4.80",
				Reason: models.RefundCustomerAsked, RefundedOn: "2026-11-05",
				Allocations: []importfile.RefundAllocation{{Invoice: "inv-2026-0015", Amount: "1.00"}},
			})
		}, "ref-bluebird-fee: allocations[1].amount is 1.00, and 0.00 of what pay-bluebird-twice paid INV-2026-0015 " +
			"is left to come off."},
		{"an amount with too many places", func(f *importfile.File) {
			refundOf(t, f, "ref-kestrel-closed").Amount = "120.001"
		}, "amount has more places than USD has."},
		{"given back before the payment came in", func(f *importfile.File) {
			refundOf(t, f, "ref-bluebird-twice").RefundedOn = "2026-11-01"
		}, "refunded_on is before pay-bluebird-twice's received_on: a payment is refunded once it came in."},
		{"a credit note's refund for another reason", func(f *importfile.File) {
			refundOf(t, f, "ref-kestrel-closed").Reason = models.RefundCustomerAsked
		}, "reason is customer_asked, and a refund that names a credit note gave back its credit: its reason is " +
			"credit_note."},
		{"a credit note's reason with no credit note", func(f *importfile.File) {
			refundOf(t, f, "ref-bluebird-twice").Reason = models.RefundCreditNote
		}, "reason is credit_note, and credit_note is missing: a credit note's refund names it."},
		{"another reason, not said", func(f *importfile.File) {
			r := refundOf(t, f, "ref-bluebird-twice")
			r.Reason, r.Note = models.RefundOther, " "
		}, "note is missing: a refund for another reason says what it was."},
		{"an allocation of nothing", func(f *importfile.File) {
			refundOf(t, f, "ref-bluebird-twice").Allocations[0].Amount = "0.00"
		}, "allocations[1].amount is 0.00: an allocation is above 0."},
		{"an allocation with too many places", func(f *importfile.File) {
			refundOf(t, f, "ref-bluebird-twice").Allocations[0].Amount = "650.001"
		}, "allocations[1].amount has more places than USD has."},
		{"an allocation to an invoice the payment did not pay", func(f *importfile.File) {
			refundOf(t, f, "ref-bluebird-twice").Allocations[0].Invoice = "inv-2026-0014"
		}, "allocations[1] is to INV-2026-0014, which pay-bluebird-twice did not pay: a refund comes off what its " +
			"payment paid."},
		{"more off an invoice than the payment paid it", func(f *importfile.File) {
			r := refundOf(t, f, "ref-bluebird-twice")
			r.Amount, r.Allocations[0].Amount = "700.00", "700.00"
		}, "allocations[1].amount is 700.00, and 650.00 of what pay-bluebird-twice paid INV-2026-0015 is left to " +
			"come off."},
		{"allocations that pass its amount", func(f *importfile.File) {
			refundOf(t, f, "ref-bluebird-twice").Amount = "600.00"
		}, "its allocations come to 650.00, more than its amount of 600.00."},
		{"more off the credit than the payment left", func(f *importfile.File) {
			refundOf(t, f, "ref-bluebird-twice").Allocations = nil
		}, "650.00 of it comes off no invoice, and 0.00 of the credit pay-bluebird-twice left is left to give back."},
		{"off invoices after a credit note's credit went back", func(f *importfile.File) { kestrelBack(f, 1) },
			"refunds.jsonl, line 2, ref-kestrel: its allocations come to 1750.00, and 1680.00 of what " +
				"pay-kestrel-january paid invoices is left to go back, as credit notes' credit went back through it."},
		{"a credit note's credit after the invoices took it", func(f *importfile.File) { kestrelBack(f, 0) },
			"refunds.jsonl, line 2, ref-kestrel-closed: amount is 120.00, and 50.00 of what pay-kestrel-january " +
				"paid invoices is left to go back: a credit note's credit goes back through what a payment paid."},
		{"a credit note's refund off an invoice", func(f *importfile.File) {
			refundOf(t, f, "ref-kestrel-closed").Allocations = []importfile.RefundAllocation{
				{Invoice: "inv-2026-0002", Amount: "120.00"},
			}
		}, "allocations are given, and a credit note's credit comes off no invoice as it goes back."},
		{"a credit note of another customer's", func(f *importfile.File) {
			refundOf(t, f, "ref-kestrel-closed").Payment = "pay-harbor-january"
		}, "credit_note is CN-2026-0001, a credit note of Kestrel Law: its credit goes back through its own " +
			"customer's payment."},
		{"given back before the credit note was issued", func(f *importfile.File) {
			refundOf(t, f, "ref-kestrel-closed").RefundedOn = "2026-02-01"
		}, "refunded_on is before cn-kestrel-closed's issued_on: a credit note's credit goes back once it is issued."},
		{"given back once the credit note was void", func(f *importfile.File) {
			harborBack(f)
			n := noteOf(t, f, "cn-harbor-workstation")
			n.Status, n.VoidedOn = models.CreditNoteVoid, "2026-12-05"
		}, "refunded_on is after cn-harbor-workstation's voided_on: nothing of a credit note goes back once it is " +
			"void."},
		{"open, and used up both ways", func(f *importfile.File) {
			harborBack(f).Amount = "55.50"
			paymentOf(t, f, "pay-harbor-january").Status = models.PaymentPartRefunded
			noteOf(t, f, "cn-harbor-workstation").Allocations = []importfile.CreditNoteAllocation{
				{Invoice: "inv-2026-0013", Amount: "50.00", AppliedOn: "2026-12-05"},
			}
		}, "status is open, and its allocations and refunds use all of its 105.50: an open credit note has some " +
			"left."},
		{"more than is left of the credit note", func(f *importfile.File) {
			refundOf(t, f, "ref-kestrel-closed").Amount = "150.00"
		}, "amount is 150.00, and 120.00 of CN-2026-0001 is left to go back."},
		{"succeeded, and refunded in part", func(f *importfile.File) {
			paymentOf(t, f, "pay-kestrel-january").Status = models.PaymentSucceeded
		}, "payments.jsonl, line 4, pay-kestrel-january: status is succeeded, and its refunds gave back 120.00 of its " +
			"1800.00: it is part_refunded."},
		{"part refunded, and refunded in full", func(f *importfile.File) {
			paymentOf(t, f, "pay-bluebird-twice").Status = models.PaymentPartRefunded
		}, "status is part_refunded, and its refunds gave back all of its 650.00: it is refunded."},
		{"refunded, and its card fee kept", func(f *importfile.File) {
			twiceFee(f)
			refundOf(t, f, "ref-bluebird-twice").Fee = ""
		}, "pay-bluebird-twice: status is refunded, and its refunds gave back 650.00 of its 650.00 and 0.00 of its " +
			"card fee of 19.80: it is part_refunded."},
		{"part refunded, and refunded in full with its card fee", func(f *importfile.File) {
			twiceFee(f)
			refundOf(t, f, "ref-bluebird-twice").Fee = "19.80"
			paymentOf(t, f, "pay-bluebird-twice").Status = models.PaymentPartRefunded
		}, "pay-bluebird-twice: status is part_refunded, and its refunds gave back all of its 650.00 and its card " +
			"fee: it is refunded."},
		{"succeeded, and its card fee given back", func(f *importfile.File) {
			p := paymentOf(t, f, "pay-juniper-website")
			p.Fee, p.FeeRate, p.FeeFixed = "19.65", "3", "0.30"
			f.Refunds = append(f.Refunds, importfile.Refund{
				ID: "ref-juniper-fee", Payment: "pay-juniper-website", Amount: "0.00", Fee: "19.65",
				Reason: models.RefundCustomerAsked, RefundedOn: "2026-03-21",
			})
		}, "pay-juniper-website: status is succeeded, and its refunds gave back 0.00 of its 645.00 and 19.65 of its " +
			"card fee of 19.65: it is part_refunded."},
		{"refunded, and none given back", func(f *importfile.File) {
			paymentOf(t, f, "pay-highline-july").Status = models.PaymentRefunded
		}, "status is refunded, and none of it went back: it is succeeded."},
		{"an invoice paid, and refunded in part", func(f *importfile.File) {
			paymentOf(t, f, "pay-copperline-january").Status = models.PaymentPartRefunded
			f.Refunds = append(f.Refunds, importfile.Refund{
				ID: "ref-copperline", Payment: "pay-copperline-january", Amount: "100.00",
				Reason: models.RefundNotDelivered, RefundedOn: "2026-03-01",
				Allocations: []importfile.RefundAllocation{{Invoice: "inv-2026-0003", Amount: "100.00"}},
			})
		}, "inv-2026-0003: payments, less refunds, pay 1350.00 of its 1450.00, so it is due, not paid."},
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

func TestWritingRefundsFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"a refund", testsupport.Fault{Op: testsupport.Create, Table: "refunds"}},
		{"what they came off", testsupport.Fault{Op: testsupport.Create, Table: "refund_allocations"}},
		{"reading what they came off back", testsupport.Fault{Op: testsupport.Query, Table: "refund_allocations"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.tryWorkOut(Sample(), Choices{}, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}
