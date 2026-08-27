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
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
)

// noteOf is the file's credit note with id.
func noteOf(t *testing.T, f *importfile.File, id string) *importfile.CreditNote {
	t.Helper()
	for i := range f.CreditNotes {
		if f.CreditNotes[i].ID == id {
			return &f.CreditNotes[i]
		}
	}
	t.Fatalf("no credit note %s", id)
	return nil
}

// notesOf are the credit notes tx holds, by their numbers.
func notesOf(t *testing.T, tx *gorm.DB) map[string]models.CreditNote {
	t.Helper()
	var ns []models.CreditNote
	if err := tx.Order("id").Find(&ns).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]models.CreditNote{}
	for _, n := range ns {
		out[n.Number] = n
	}
	return out
}

// The sample's credit notes come across as issuing them leaves them: one
// for part of an invoice, applied to it, which is then owed the rest; one
// with tax, held as credit; and one given back to its customer through the
// payment that paid the invoice it was for.
func TestWriteTheSamplesCreditNotes(t *testing.T) {
	l := newLab(t)
	l.workOut(t, Sample(), Choices{}, func(tx *gorm.DB, _ *work) {
		ns, invs := notesOf(t, tx), invoicesOf(t, tx)
		if len(ns) != 3 {
			t.Fatalf("%d credit notes", len(ns))
		}
		for _, tc := range []struct {
			number, status, invoice string
			amount, tax, total      int64
			unused                  int64
			taxable                 bool
		}{
			{"CN-2026-0001", models.CreditNoteRefunded, "INV-2026-0002", 12000, 0, 12000, 0, false},
			{"CN-2026-0002", models.CreditNoteApplied, "INV-2026-0016", 10000, 0, 10000, 0, false},
			{"CN-2026-0003", models.CreditNoteOpen, "INV-2026-0013", 10000, 550, 10550, 10550, true},
		} {
			n := ns[tc.number]
			if n.Status != tc.status || n.InvoiceID == nil || *n.InvoiceID != invs[tc.invoice].ID ||
				n.Amount != tc.amount || n.TaxTotal != tc.tax || n.Total != tc.total || n.Unused != tc.unused ||
				n.Taxable != tc.taxable || n.Currency != "USD" || n.IssuedBy != "Alex Rivera" || n.TakenBack != 0 ||
				n.VoidedOn != "" || n.VoidedAt != nil || !n.UpdatedAt.Equal(testNow) {
				t.Errorf("%s: %+v", tc.number, n)
			}
		}
		juniper := ns["CN-2026-0002"]
		if juniper.IssuedOn != "2026-12-03" || !juniper.IssuedAt.Equal(time.Date(2026, 12, 3, 15, 5, 0, 0, time.UTC)) ||
			juniper.Reason != "The cabling took one visit, not the two quoted." {
			t.Errorf("CN-2026-0002: %+v", juniper)
		}
		var taxed []models.CreditNoteTax
		tx.Where("credit_note_id = ?", ns["CN-2026-0003"].ID).Find(&taxed)
		if len(taxed) != 1 || taxed[0].Kind != "rate" || taxed[0].Name != "Maine sales tax" || taxed[0].Rate != 5500 ||
			taxed[0].Base != 10000 || taxed[0].Amount != 550 {
			t.Errorf("CN-2026-0003's taxes: %+v", taxed)
		}
		var all int64
		if tx.Model(&models.CreditNoteTax{}).Count(&all); all != 1 {
			t.Errorf("%d taxes on the credit notes", all)
		}

		// 100.00 of a 450.00 invoice, applied to it on the day it was
		// issued, after it was: the invoice is owed the rest, and was paid
		// that much in credit.
		var shares []models.CreditNoteAllocation
		tx.Order("id").Find(&shares)
		if len(shares) != 1 || shares[0].CreditNoteID != juniper.ID || shares[0].InvoiceID != invs["INV-2026-0016"].ID ||
			shares[0].Amount != 10000 || shares[0].AppliedOn != "2026-12-03" ||
			!shares[0].AppliedAt.Equal(juniper.IssuedAt) || shares[0].AppliedBy != "Alex Rivera" {
			t.Errorf("what the credit notes paid: %+v", shares)
		}
		if inv := invs["INV-2026-0016"]; inv.Status != models.InvoiceDue || inv.Total != 45000 ||
			inv.AmountPaid != 10000 || inv.AmountCredit != 10000 || inv.PaidOn != "" || inv.Balance() != 35000 {
			t.Errorf("INV-2026-0016: %+v", inv)
		}
		// One held as credit takes nothing of the invoice it is for.
		if inv := invs["INV-2026-0013"]; inv.AmountPaid != 0 || inv.AmountCredit != 0 {
			t.Errorf("INV-2026-0013: %+v", inv)
		}
	})
}

// A credit note voided keeps what its allocations used before, and what
// voiding took back of the rest; one that pays an invoice in full leaves it
// paid on the day it was applied.
func TestCreditNotesVoidedAndUsedInFull(t *testing.T) {
	t.Run("void", func(t *testing.T) {
		l := newLab(t)
		f := sample(t)
		n := noteOf(t, f, "cn-juniper-cabling")
		n.Status, n.VoidedOn, n.VoidedBy = models.CreditNoteVoid, "2026-12-05", "alex"
		n.Allocations[0].Amount = "60.00"
		f.Manifest.Totals.CreditNotes["USD"] = importfile.CreditNoteTotals{Total: "225.50", Unused: "105.50"}
		usd := f.Manifest.Totals.Invoices["USD"]
		usd.Outstanding = "9276.65"
		f.Manifest.Totals.Invoices["USD"] = usd
		w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
			void := notesOf(t, tx)["CN-2026-0002"]
			if void.Status != models.CreditNoteVoid || void.Unused != 0 || void.TakenBack != 4000 ||
				void.VoidedOn != "2026-12-05" || void.VoidedAt == nil ||
				!void.VoidedAt.Equal(time.Date(2026, 12, 5, 5, 0, 0, 0, time.UTC)) || void.VoidedBy != "Alex Rivera" {
				t.Errorf("the void credit note: %+v", void)
			}
			if inv := invoicesOf(t, tx)["INV-2026-0016"]; inv.AmountPaid != 6000 || inv.Status != models.InvoiceDue {
				t.Errorf("INV-2026-0016: %+v", inv)
			}
		})
		if got := said(w); got != "" {
			t.Errorf("problems:\n%s", got)
		}
	})
	t.Run("used in full", func(t *testing.T) {
		l := newLab(t)
		f := sample(t)
		n := noteOf(t, f, "cn-juniper-cabling")
		n.Amount, n.Total, n.Allocations[0].Amount = "450.00", "450.00", "450.00"
		invoiceOf(t, f, "inv-2026-0016").Status = models.InvoicePaid
		f.Manifest.Totals.CreditNotes["USD"] = importfile.CreditNoteTotals{Total: "675.50", Unused: "105.50"}
		f.Manifest.Totals.Invoices["USD"] = importfile.InvoiceTotals{Total: "21601.65", Outstanding: "8886.65", Open: 5}
		w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
			inv := invoicesOf(t, tx)["INV-2026-0016"]
			if inv.Status != models.InvoicePaid || inv.AmountPaid != 45000 || inv.AmountCredit != 45000 ||
				inv.PaidOn != "2026-12-03" {
				t.Errorf("INV-2026-0016: %+v", inv)
			}
		})
		if got := said(w); got != "" {
			t.Errorf("problems:\n%s", got)
		}
	})
}

// Left out, the credit notes leave the invoices they paid as they were:
// owed what is left, with no credit note to show for what was paid. The
// payment a credit note's credit went back through is left out too, with
// its refunds, and the invoice it paid keeps what was paid of it.
func TestCreditNotesLeftOut(t *testing.T) {
	l := newLab(t)
	w := l.workOut(t, Sample(), Choices{Leave: []string{"credit_notes"}}, func(tx *gorm.DB, _ *work) {
		if ns := notesOf(t, tx); len(ns) != 0 {
			t.Errorf("%d credit notes", len(ns))
		}
		invs := invoicesOf(t, tx)
		if inv := invs["INV-2026-0016"]; inv.Status != models.InvoiceDue || inv.AmountPaid != 10000 ||
			inv.AmountCredit != 10000 {
			t.Errorf("INV-2026-0016: %+v", inv)
		}
		if inv := invs["INV-2026-0002"]; inv.Status != models.InvoicePaid || inv.AmountPaid != 180000 ||
			inv.AmountCredit != 0 || inv.PaidOn != "2026-01-14" {
			t.Errorf("INV-2026-0002: %+v", inv)
		}
		var pays, refunds int64
		tx.Model(&models.Payment{}).Count(&pays)
		tx.Model(&models.Refund{}).Count(&refunds)
		if pays != 12 || refunds != 1 {
			t.Errorf("%d payments and %d refunds", pays, refunds)
		}
	})
	if got := said(w); got != "" {
		t.Fatalf("problems:\n%s", got)
	}
	for link, want := range map[string]int{"invoice_credit_notes": 1, "invoice_payments": 1, "payment_credit_notes": 1} {
		if got := unlinked(w, link); got != want {
			t.Errorf("unlinked %s: %d, want %d", link, got, want)
		}
	}
}

func TestCreditNotesThatStopTheImport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		says   string
	}{
		{"a number another credit note has", func(f *importfile.File) {
			f.CreditNotes[1].Number = strings.ToLower(f.CreditNotes[0].Number)
		}, "credit_notes.jsonl, line 2, cn-juniper-cabling: its number is that of cn-kestrel-closed, on line 1: " +
			"each credit note's number is its own."},
		{"another currency than its customer's", func(f *importfile.File) { f.CreditNotes[0].Currency = "CAD" },
			"currency is CAD, and Kestrel Law is billed in USD."},
		{"an amount of nothing", func(f *importfile.File) {
			f.CreditNotes[0].Amount, f.CreditNotes[0].Total = "0.00", "0.00"
		}, "amount is 0.00: a credit note is for more than 0."},
		{"an amount with too many places", func(f *importfile.File) { f.CreditNotes[0].Amount = "120.001" },
			"amount has more places than USD has."},
		{"taxes on one not taxable", func(f *importfile.File) {
			noteOf(t, f, "cn-harbor-workstation").Taxable = false
		}, "taxes are given, and only a taxable credit note has them."},
		{"taxes that do not add up", func(f *importfile.File) {
			n := noteOf(t, f, "cn-harbor-workstation")
			n.Tax, n.Total = "5.00", "105.00"
		}, "its taxes come to 5.50, not its tax of 5.00."},
		{"a total that does not add up", func(f *importfile.File) {
			noteOf(t, f, "cn-harbor-workstation").Total = "105.00"
		}, "its amount and tax come to 105.50, not its total of 105.00."},
		{"tax below 0", func(f *importfile.File) {
			f.CreditNotes[0].Tax, f.CreditNotes[0].Total = "-1.00", "119.00"
		}, "tax is below 0."},
		{"an invoice of another customer's", func(f *importfile.File) { f.CreditNotes[0].Invoice = "inv-2026-0001" },
			"invoice is INV-2026-0001, an invoice of Harbor & Pine Dental: a credit note is for its own customer's " +
				"invoice."},
		{"a draft", func(f *importfile.File) {
			f.CreditNotes[0].Customer, f.CreditNotes[0].Invoice = "cus-summit-peak", "inv-summit-january"
		}, "invoice is inv-summit-january, a draft: a credit note is for an invoice that was sent."},
		{"more than the invoice came to", func(f *importfile.File) {
			f.CreditNotes[0].Amount, f.CreditNotes[0].Total = "2000.00", "2000.00"
		}, "total is 2000.00, more than INV-2026-0002's total of 1800.00: a credit note for an invoice comes to no " +
			"more than it."},
		{"an allocation of nothing", func(f *importfile.File) {
			noteOf(t, f, "cn-juniper-cabling").Allocations[0].Amount = "0.00"
		}, "allocations[1].amount is 0.00: an allocation is above 0."},
		{"an allocation with too many places", func(f *importfile.File) {
			noteOf(t, f, "cn-juniper-cabling").Allocations[0].Amount = "100.001"
		}, "allocations[1].amount has more places than USD has."},
		{"an allocation to another customer's invoice", func(f *importfile.File) {
			noteOf(t, f, "cn-juniper-cabling").Allocations[0].Invoice = "inv-2026-0013"
		}, "allocations[1] is to INV-2026-0013, an invoice of Harbor & Pine Dental: a credit note pays its own " +
			"customer's invoices."},
		{"applied before it was issued", func(f *importfile.File) {
			noteOf(t, f, "cn-juniper-cabling").Allocations[0].AppliedOn = "2026-12-02"
		}, "allocations[1].applied_on is before issued_on: a credit note is applied once it is issued."},
		{"applied once void", func(f *importfile.File) {
			n := noteOf(t, f, "cn-juniper-cabling")
			n.Status, n.VoidedOn = models.CreditNoteVoid, "2026-12-03"
			n.Allocations[0].Amount, n.Allocations[0].AppliedOn = "60.00", "2026-12-04"
		}, "allocations[1].applied_on is after voided_on: nothing of a credit note is applied once it is void."},
		{"allocations that pass its total", func(f *importfile.File) {
			noteOf(t, f, "cn-juniper-cabling").Allocations[0].Amount = "150.00"
		}, "its allocations come to 150.00, more than its total of 100.00."},
		{"open, and used up", func(f *importfile.File) {
			noteOf(t, f, "cn-juniper-cabling").Status = models.CreditNoteOpen
		}, "status is open, and its allocations use all of its 100.00: an open credit note has some left."},
		{"applied, and some left", func(f *importfile.File) {
			noteOf(t, f, "cn-harbor-workstation").Status = models.CreditNoteApplied
		}, "status is applied, and 105.50 of its 105.50 is left: an applied credit note was used in full."},
		{"applied, and none of it applied", func(f *importfile.File) {
			f.CreditNotes[0].Status = models.CreditNoteApplied
		}, "status is applied, and none of it was applied: a credit note all of which went back is refunded."},
		{"refunded, and some left", func(f *importfile.File) {
			noteOf(t, f, "cn-harbor-workstation").Status = models.CreditNoteRefunded
		}, "status is refunded, and 105.50 of its 105.50 is left: a refunded credit note was used in full."},
		{"refunded, and none of it given back", func(f *importfile.File) {
			noteOf(t, f, "cn-juniper-cabling").Status = models.CreditNoteRefunded
		}, "status is refunded, and none of it went back: a credit note all of which was applied is applied."},
		{"open, and given back in full", func(f *importfile.File) { f.CreditNotes[0].Status = models.CreditNoteOpen },
			"status is open, and its refunds use all of its 120.00: an open credit note has some left."},
		{"void, and used up", func(f *importfile.File) {
			n := noteOf(t, f, "cn-juniper-cabling")
			n.Status, n.VoidedOn = models.CreditNoteVoid, "2026-12-04"
		}, "status is void, and its allocations use all of its 100.00: a credit note is voided while some of it is " +
			"left."},
		{"void, and given back in full", func(f *importfile.File) {
			f.CreditNotes[0].Status, f.CreditNotes[0].VoidedOn = models.CreditNoteVoid, "2026-03-01"
		}, "status is void, and its refunds use all of its 120.00: a credit note is voided while some of it is " +
			"left."},
		{"void, not saying when", func(f *importfile.File) {
			noteOf(t, f, "cn-harbor-workstation").Status = models.CreditNoteVoid
		}, "voided_on is missing: a void credit note says when it was voided."},
		{"voided before it was issued", func(f *importfile.File) {
			n := noteOf(t, f, "cn-harbor-workstation")
			n.Status, n.VoidedOn = models.CreditNoteVoid, "2026-01-01"
		}, "voided_on is before issued_on: a credit note is voided once it is issued."},
		{"open, and voided", func(f *importfile.File) { noteOf(t, f, "cn-harbor-workstation").VoidedOn = "2026-12-05" },
			"voided_on is given, and only a void credit note has one."},
		{"open, and voided by someone", func(f *importfile.File) {
			noteOf(t, f, "cn-harbor-workstation").VoidedBy = "alex"
		}, "voided_by is given, and only a void credit note has one."},
		{"a draft paid by a credit note", func(f *importfile.File) {
			n := &f.CreditNotes[0]
			n.Customer, n.Invoice = "cus-summit-peak", ""
			n.Allocations = []importfile.CreditNoteAllocation{
				{Invoice: "inv-summit-january", Amount: "50.00", AppliedOn: "2026-12-18"},
			}
		}, "inv-summit-january: credit notes pay 50.00 of it, and a draft is paid nothing."},
		{"an invoice paid more than its total", func(f *importfile.File) {
			noteOf(t, f, "cn-juniper-cabling").Allocations[0].Invoice = "inv-2026-0004"
		}, "inv-2026-0004: payments and credit notes pay 745.00 of it, more than its total of 645.00."},
		{"an invoice paid in full and due", func(f *importfile.File) {
			n := noteOf(t, f, "cn-juniper-cabling")
			n.Amount, n.Total, n.Allocations[0].Amount = "450.00", "450.00", "450.00"
		}, "inv-2026-0016: credit notes pay all of its 450.00, so it is paid, not due."},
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

func TestWritingCreditNotesFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"a credit note", testsupport.Fault{Op: testsupport.Create, Table: "credit_notes"}},
		{"the taxes", testsupport.Fault{Op: testsupport.Create, Table: "credit_note_taxes"}},
		{"what they paid", testsupport.Fault{Op: testsupport.Create, Table: "credit_note_allocations"}},
		{"reading the taxes back", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_taxes"}},
		{"reading what they paid back", testsupport.Fault{Op: testsupport.Query, Table: "credit_note_allocations"}},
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
