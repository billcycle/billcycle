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

package documents

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/billcycle/billcycle/models"
)

// creditNote is the drawing's credit note to Summit Peak HOA, kept as credit
// for their next invoice.
func creditNote() CreditNote {
	return CreditNote{
		Business: models.SentBusiness{
			Name: "Fjord Works", Address: "12 Church Street\nBurlington, VT 05401", Email: "accounts@fjordworks.example",
			DateFormat: "month_day_year",
		},
		Customer: models.SentCustomer{
			Name: "Summit Peak HOA", Contact: "Gerald Park", City: "Woodstock", Region: "VT", Email: "board@summit.example",
		},
		Language: "en",
		Note: models.CreditNote{
			Number: "CN-2026-0007", Status: models.CreditNoteOpen, Reason: "Community website down Nov 12–14",
			IssuedOn: "2026-12-02", Currency: "USD", Amount: 15000, Total: 15000, Unused: 15000,
			IssuedAt: time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC),
		},
		NextOn: "2027-01-01",
	}
}

// creditNotePages is n laid out on its pages, as CreditNote draws them.
func creditNotePages(t *testing.T, n CreditNote, opt Options) []page {
	t.Helper()
	sh, pp := service(t).creditNoteLayout(n, opt)
	return sh.paginate(pp)
}

func TestCreditNote(t *testing.T) {
	f, err := service(t).CreditNote(creditNote(), stamped)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "CN-2026-0007 Summit Peak HOA.pdf" || f.Pages != 1 || !bytes.HasPrefix(f.Data, []byte("%PDF-")) ||
		!bytes.Contains(f.Data, []byte("/Title <"+pdfString("Credit note CN-2026-0007")+">")) {
		t.Errorf("the credit note is %q, %d pages", f.Name, f.Pages)
	}
	got := saidOn(creditNotePages(t, creditNote(), stamped))
	for _, want := range [][]string{
		{"Credit note", "Credit note", "CN-2026-0007", "Date", "Dec 2, 2026"},
		{"Credit to", "Summit Peak HOA", "Gerald Park", "Woodstock, VT", "board@summit.example"},
		{"Reason", "Community website down Nov 12–14"},
		{"Description", "Amount"},
		{"Community website down Nov 12–14", "Kept as credit on your account", "$150.00"},
		{"Credit", "$150.00", "Used so far", "$0.00", "Credit left", "$150.00"},
		{"Using the credit", "It stays on your account and comes off your next", "invoice on its own, on January 1, 2027."},
		{"Questions", "accounts@fjordworks.example", "Fjord Works · Credit note CN-2026-0007 · Page 1 of 1"},
	} {
		if !follows(got, want...) {
			t.Errorf("the credit note does not say %q in\n%q", want, got)
		}
	}
	// Open, it is stamped in the accent's ink, as the screen draws it.
	if s := creditNotePages(t, creditNote(), stamped)[0].stamps; len(s) != 1 || s[0].word != "OPEN" || s[0].art != nil ||
		s[0].st.ink != inkAccent {
		t.Errorf("the credit note is stamped %+v", s)
	}
	if said := strings.Join(got, " "); !strings.Contains(said, "Credit note CN-2026-0007") {
		t.Errorf("no foot names it in %q", said)
	}
}

// Where the credit went is said as it stands: kept while any is left, the
// rest of it, or applied to the invoices that took it, each named once; and
// a taxable one adds each rate on a line of its own.
func TestCreditNoteAsItStands(t *testing.T) {
	applied := []CreditApplied{
		{Number: "INV-2026-0068", On: "2026-03-01", Amount: 10000},
		{Number: "INV-2026-0071", On: "2026-04-01", Amount: 3000},
		{Number: "INV-2026-0068", On: "2026-04-02", Amount: 2000},
	}
	tests := []struct {
		name string
		edit func(n *CreditNote)
		want [][]string
	}{
		{"kept, with no invoice coming", func(n *CreditNote) { n.NextOn = "" }, [][]string{
			{"Using the credit", "It stays on your account and comes off your next", "invoice on its own."},
		}},
		{"partly used, an invoice coming", func(n *CreditNote) {
			n.Note.Unused, n.Applied = 5000, applied[:1]
		}, [][]string{
			{"Kept as credit on your account", "$150.00"},
			{"Credit", "$150.00", "Applied to INV-2026-0068, Mar 1", "-$100.00", "Credit left", "$50.00"},
			{"Using the credit", "The $50.00 left stays on your account and comes off",
				"your next invoice on its own, on January 1, 2027."},
		}},
		{"partly used, none coming", func(n *CreditNote) {
			n.Note.Unused, n.Applied, n.NextOn = 5000, applied[:1], ""
		}, [][]string{
			{"Using the credit", "The $50.00 left stays on your account and comes off", "your next invoice on its own."},
		}},
		{"used up", func(n *CreditNote) {
			n.Note.Status, n.Note.Unused, n.Applied = models.CreditNoteApplied, 0, applied
		}, [][]string{
			{"Applied to INV-2026-0068 and INV-2026-0071", "$150.00"},
			{"Applied to INV-2026-0068, Mar 1", "-$100.00", "Applied to INV-2026-0071, Apr 1", "-$30.00",
				"Applied to INV-2026-0068, Apr 2", "-$20.00", "Credit left", "$0.00"},
			{"Using the credit", "It was applied to INV-2026-0068 on March 1, 2026,",
				"INV-2026-0071 on April 1, 2026 and INV-2026-0068", "on April 2, 2026."},
		}},
		{"used up by one", func(n *CreditNote) {
			n.Note.Status, n.Note.Unused, n.Applied = models.CreditNoteApplied, 0, []CreditApplied{
				{Number: "INV-2026-0068", On: "2026-03-01", Amount: 15000},
			}
		}, [][]string{
			{"Applied to INV-2026-0068", "$150.00"},
			{"Using the credit", "It was applied to INV-2026-0068 on March 1, 2026."},
		}},
		{"applied the next year, written day first", func(n *CreditNote) {
			n.Business.DateFormat = "day_month_year"
			n.Note.Unused, n.Applied = 5000, []CreditApplied{
				{Number: "INV-2026-0068", On: "2026-12-20", Amount: 5000},
				{Number: "INV-2027-0001", On: "2027-01-01", Amount: 5000},
			}
		}, [][]string{
			{"Applied to INV-2026-0068, 20 Dec", "-$50.00", "Applied to INV-2027-0001, 1 Jan 2027", "-$50.00"},
		}},
		{"applied, written in figures", func(n *CreditNote) {
			n.Business.DateFormat = "iso"
			n.Note.Unused, n.Applied = 5000, []CreditApplied{{Number: "INV-2026-0068", On: "2026-12-20", Amount: 10000}}
		}, [][]string{
			{"Applied to INV-2026-0068, 2026-12-", "20", "-$100.00"},
		}},
		{"taxable", func(n *CreditNote) {
			n.Note.Taxable, n.Note.TaxTotal, n.Note.Total, n.Note.Unused = true, 1050, 16050, 16050
			n.Taxes = []models.CreditNoteTax{
				{Kind: "state", Region: "VT", Rate: 6000, Base: 15000, Amount: 900},
				{Kind: "local", Region: "VT", Town: "Woodstock", Rate: 1000, Base: 15000, Amount: 150},
			}
		}, [][]string{
			{"Community website down Nov 12–14", "Kept as credit on your account", "$150.00"},
			{"Vermont sales tax 6%", "$9.00", "Woodstock local tax 1%", "$1.50", "Credit", "$160.50", "Used so far",
				"$0.00", "Credit left", "$160.50"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := creditNote()
			tt.edit(&n)
			got := saidOn(creditNotePages(t, n, stamped))
			for _, want := range tt.want {
				if !follows(got, want...) {
					t.Errorf("the credit note does not say %q in\n%q", want, got)
				}
			}
		})
	}
}

// What went back to the customer is said where it went: to a card, with how
// long a card statement takes to show it, as drawn; to a bank account; or by
// hand; alone or after invoices took some. What voiding took back is said
// too, and the credit note is stamped Refunded or Void.
func TestCreditNoteRefundedOrVoid(t *testing.T) {
	card := models.Payment{Provider: "stripe", Method: models.MethodCard, CardBrand: "mastercard", Last4: "8812"}
	bank := models.Payment{Provider: "stripe", Method: models.MethodBankAccount, BankName: "STRIPE TEST BANK",
		Last4: "6789"}
	check := models.Payment{Method: models.MethodCheck, Reference: "3134"}
	applied := []CreditApplied{{Number: "INV-2026-0068", On: "2026-12-03", Amount: 5000}}
	refunded := func(n *CreditNote, rs ...CreditRefunded) {
		n.Note.Status, n.Note.Unused, n.Refunds = models.CreditNoteRefunded, 0, rs
	}
	tests := []struct {
		name  string
		edit  func(n *CreditNote)
		want  [][]string
		stamp string
	}{
		{"to a card, as drawn", func(n *CreditNote) {
			refunded(n, CreditRefunded{On: "2026-11-27", Amount: 15000, Payment: card})
		}, [][]string{
			{"Community website down Nov 12–14", "Refunded to Mastercard ••8812", "$150.00"},
			{"Credit", "$150.00", "Refunded to Mastercard ••8812,", "Nov\u00a027", "-$150.00", "Credit left", "$0.00"},
			{"Refund", "Refunded to Mastercard ••8812 on November 27,", "2026. It can take 5 to 10 days to show on the card",
				"statement."},
		}, "REFUNDED"},
		{"to a bank account, after an invoice took some", func(n *CreditNote) {
			n.Applied = applied
			refunded(n, CreditRefunded{On: "2026-12-04", Amount: 10000, Payment: bank})
		}, [][]string{
			{"Applied to INV-2026-0068 and refunded to STRIPE TEST BANK ••6789", "$150.00"},
			{"Applied to INV-2026-0068, Dec 3", "-$50.00", "Refunded to STRIPE TEST BANK", "••6789, Dec\u00a04",
				"-$100.00"},
			{"Using the credit", "It was applied to INV-2026-0068 on December 3,", "2026."},
			{"Refund", "Refunded to STRIPE TEST BANK ••6789 on", "December 4, 2026."},
		}, "REFUNDED"},
		{"by hand, after an invoice took some", func(n *CreditNote) {
			n.Applied = applied
			refunded(n, CreditRefunded{On: "2026-12-04", Amount: 10000, Payment: check})
		}, [][]string{
			{"Applied to INV-2026-0068 and refunded", "$150.00"},
			{"Refunded, Dec\u00a04", "-$100.00"},
			{"Refund", "Refunded on December 4, 2026."},
		}, "REFUNDED"},
		{"by hand alone", func(n *CreditNote) {
			refunded(n, CreditRefunded{On: "2026-12-04", Amount: 15000, Payment: check})
		}, [][]string{
			{"Community website down Nov 12–14", "Refunded", "$150.00"},
		}, "REFUNDED"},
		{"to two cards", func(n *CreditNote) {
			other := card
			other.Last4 = "4444"
			refunded(n, CreditRefunded{On: "2026-12-04", Amount: 5000, Payment: card},
				CreditRefunded{On: "2026-12-05", Amount: 10000, Payment: other})
		}, [][]string{
			{"Community website down Nov 12–14", "Refunded", "$150.00"},
			{"Refunded to Mastercard ••8812,", "Dec\u00a04", "-$50.00", "Refunded to Mastercard ••4444,", "Dec\u00a05",
				"-$100.00"},
		}, "REFUNDED"},
		{"to one card twice", func(n *CreditNote) {
			refunded(n, CreditRefunded{On: "2026-12-04", Amount: 5000, Payment: card},
				CreditRefunded{On: "2026-12-05", Amount: 10000, Payment: card})
		}, [][]string{
			{"Community website down Nov 12–14", "Refunded to Mastercard ••8812", "$150.00"},
		}, "REFUNDED"},
		{"in part, the rest kept", func(n *CreditNote) {
			n.Refunds = []CreditRefunded{{On: "2026-12-04", Amount: 5000, Payment: card}}
			n.Note.Unused = 10000
		}, [][]string{
			{"Community website down Nov 12–14", "Kept as credit on your account", "$150.00"},
			{"Using the credit", "The $100.00 left stays on your account and comes off"},
			{"Refund", "Refunded to Mastercard ••8812 on December 4,"},
		}, "OPEN"},
		{"void", func(n *CreditNote) {
			n.Applied = applied
			n.Note.Status, n.Note.Unused, n.Note.TakenBack, n.Note.VoidedOn = models.CreditNoteVoid, 0, 10000, "2026-12-14"
		}, [][]string{
			{"Community website down Nov 12–14", "Voided", "$150.00"},
			{"Applied to INV-2026-0068, Dec 3", "-$50.00", "Voided, Dec 14", "-$100.00", "Credit left", "$0.00"},
			{"Using the credit", "It was applied to INV-2026-0068 on December 3,", "2026."},
			{"Void", "Voided on December 14, 2026, so the $100.00 left of", "it is no longer on your account."},
		}, "VOID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := creditNote()
			tt.edit(&n)
			pages := creditNotePages(t, n, stamped)
			got := saidOn(pages)
			for _, want := range tt.want {
				if !follows(got, want...) {
					t.Errorf("the credit note does not say %q in\n%q", want, got)
				}
			}
			if s := pages[0].stamps; len(s) != 1 || s[0].word != tt.stamp {
				t.Errorf("it is stamped %+v, want %s", s, tt.stamp)
			}
			if said := strings.Join(got, " "); strings.Contains(said, "Used so far") {
				t.Errorf("it says nothing was used so far in %q", said)
			}
		})
	}
}

// A credit note used up is stamped Applied in the secondary text's ink, as
// the screen draws a state with no colour of its own.
func TestCreditNoteAppliedIsStampedMuted(t *testing.T) {
	n := creditNote()
	n.Note.Status, n.Note.Unused = models.CreditNoteApplied, 0
	if s := creditNotePages(t, n, stamped)[0].stamps; len(s) != 1 || s[0].word != "APPLIED" || s[0].st.ink != inkMuted {
		t.Errorf("the credit note used up is stamped %+v", s)
	}
}

// A credit note whose stamp cannot be drawn fails, naming it.
func TestCreditNoteThatCannotBeDrawn(t *testing.T) {
	due, _ := stampFiles.ReadFile("stamps/due.png")
	overdue, _ := stampFiles.ReadFile("stamps/overdue.png")
	paid, _ := stampFiles.ReadFile("stamps/paid.png")
	s, err := newService(fontFiles, wordFiles, fstest.MapFS{
		"stamps/due.png": {Data: due}, "stamps/overdue.png": {Data: overdue}, "stamps/paid.png": {Data: paid[:64]},
	})
	if err != nil {
		t.Fatal(err)
	}
	n := creditNote()
	n.Note.Status = models.InvoicePaid
	if _, err := s.CreditNote(n, stamped); err == nil || !strings.Contains(err.Error(), "draw credit note CN-2026-0007") {
		t.Errorf("CreditNote = %v", err)
	}
}

// A credit note in a language there is no catalog for is drawn in English,
// and on Letter when the paper named is none known.
func TestCreditNoteFallsBack(t *testing.T) {
	n := creditNote()
	n.Language = "tlh"
	sh, pp := service(t).creditNoteLayout(n, Options{Paper: "scroll"})
	if sh.lang != fallback || pp != papers[PaperLetter] {
		t.Errorf("drawn in %q on %+v", sh.lang, pp)
	}
	if got := saidOn(sh.paginate(pp)); !follows(got, "Credit to", "Summit Peak HOA") {
		t.Errorf("the credit note says %q", got)
	}
}
