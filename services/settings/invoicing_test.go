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

package settings

import (
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
)

// How invoices are numbered, the terms a new customer starts with, the note
// on invoices and the PDF are each one of what is offered, or a pattern with
// its own number in it once; anything else is refused, said in words by what
// it is called.
func TestHowInvoicesAreNumberedAndPrinted(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Invoicing)
		setting string // "" when it passes
	}{
		{"as first start leaves it", func(*Invoicing) {}, ""},
		{"the year and the number alone", func(x *Invoicing) { x.InvoiceFormat, x.InvoiceDigits = "{year}-{number}", 5 }, ""},
		{"the number first", func(x *Invoicing) { x.InvoiceFormat = "{number}-{year}" }, ""},
		{"no year, counted on through the years", func(x *Invoicing) { x.InvoiceFormat, x.RestartEachYear = "INV-{number}", false }, ""},
		{"no year, starting again each year", func(x *Invoicing) { x.InvoiceFormat = "INV-{number}" }, "invoice_format"},
		{"no number", func(x *Invoicing) { x.InvoiceFormat = "INV-{year}" }, "invoice_format"},
		{"the number twice", func(x *Invoicing) { x.InvoiceFormat = "{number}-{year}-{number}" }, "invoice_format"},
		{"the year twice", func(x *Invoicing) { x.InvoiceFormat = "{year}-{year}-{number}" }, "invoice_format"},
		{"another word in braces", func(x *Invoicing) { x.InvoiceFormat = "{month}-{year}-{number}" }, "invoice_format"},
		{"a brace left open", func(x *Invoicing) { x.InvoiceFormat = "INV-{year}-{number}{" }, "invoice_format"},
		{"a slash", func(x *Invoicing) { x.InvoiceFormat = "INV/{year}/{number}" }, "invoice_format"},
		{"two lines", func(x *Invoicing) { x.InvoiceFormat = "INV-{year}\n{number}" }, "invoice_format"},
		{"too long", func(x *Invoicing) { x.InvoiceFormat = strings.Repeat("I", 30) + "-{year}-{number}" }, "invoice_format"},
		{"one digit, no zeros in front", func(x *Invoicing) { x.InvoiceDigits = 1 }, ""},
		{"two digits", func(x *Invoicing) { x.InvoiceDigits = 2 }, ""},
		{"no digits", func(x *Invoicing) { x.InvoiceDigits = 0 }, "invoice_digits"},
		{"seven digits", func(x *Invoicing) { x.InvoiceDigits = 7 }, "invoice_digits"},
		{"a payment number of its own", func(x *Invoicing) { x.PaymentFormat, x.PaymentDigits = " P{year}{number} ", 6 }, ""},
		{"a payment number with no year, starting again each year", func(x *Invoicing) { x.PaymentFormat = "PAY-{number}" },
			"payment_format"},
		{"a payment number with no year, counted on", func(x *Invoicing) {
			x.InvoiceFormat, x.PaymentFormat, x.RestartEachYear = "INV-{number}", "PAY-{number}", false
		}, ""},
		{"a payment number with no number", func(x *Invoicing) { x.PaymentFormat = "PAY-{year}" }, "payment_format"},
		{"a payment number of one digit", func(x *Invoicing) { x.PaymentDigits = 1 }, ""},
		{"a payment number of no digits", func(x *Invoicing) { x.PaymentDigits = 0 }, "payment_digits"},
		{"a credit note number of its own", func(x *Invoicing) { x.CreditNoteFormat, x.CreditNoteDigits = " CR{year}{number} ", 3 }, ""},
		{"a credit note number with no year, starting again each year", func(x *Invoicing) { x.CreditNoteFormat = "CN-{number}" },
			"credit_note_format"},
		{"a credit note number with no number", func(x *Invoicing) { x.CreditNoteFormat = "CN-{year}" }, "credit_note_format"},
		{"a credit note number of seven digits", func(x *Invoicing) { x.CreditNoteDigits = 7 }, "credit_note_digits"},
		{"a quote number of its own", func(x *Invoicing) { x.QuoteFormat, x.QuoteDigits = "Q{year}.{number}", 5 }, ""},
		{"a quote number with no year, starting again each year", func(x *Invoicing) { x.QuoteFormat = "Q-{number}" },
			"quote_format"},
		{"a quote number with no number", func(x *Invoicing) { x.QuoteFormat = "QUO-{year}" }, "quote_format"},
		{"a quote number of one digit", func(x *Invoicing) { x.QuoteDigits = 1 }, ""},
		{"a quote number of no digits", func(x *Invoicing) { x.QuoteDigits = 0 }, "quote_digits"},
		{"quotes good for a day", func(x *Invoicing) { x.QuoteDays = 1 }, ""},
		{"quotes good for a year", func(x *Invoicing) { x.QuoteDays = 365 }, ""},
		{"quotes good for no days", func(x *Invoicing) { x.QuoteDays = 0 }, "quote_days"},
		{"quotes good for more than a year", func(x *Invoicing) { x.QuoteDays = 366 }, "quote_days"},
		{"a quarter down on a new quote", func(x *Invoicing) { x.QuoteDeposit = 25 }, ""},
		{"all but a percent down", func(x *Invoicing) { x.QuoteDeposit = 99 }, ""},
		{"all of it down", func(x *Invoicing) { x.QuoteDeposit = 100 }, "quote_deposit"},
		{"less than nothing down", func(x *Invoicing) { x.QuoteDeposit = -1 }, "quote_deposit"},
		{"Net 15", func(x *Invoicing) { x.PaymentTerms = 15 }, ""},
		{"due on receipt", func(x *Invoicing) { x.PaymentTerms = 0 }, ""},
		{"Net 20", func(x *Invoicing) { x.PaymentTerms = 20 }, "payment_terms"},
		{"a note of a few lines", func(x *Invoicing) { x.InvoiceNote = "Thank you.\n\nQuestions: billing@example.com" }, ""},
		{"a note too long", func(x *Invoicing) { x.InvoiceNote = strings.Repeat("a", 1001) }, "invoice_note"},
		{"terms of a few paragraphs", func(x *Invoicing) { x.QuoteTerms = "Work starts in ten days.\n\nEquipment stays ours." }, ""},
		{"terms too long", func(x *Invoicing) { x.QuoteTerms = strings.Repeat("a", 4001) }, "quote_terms"},
		{"A4", func(x *Invoicing) { x.PaperSize = " A4 " }, ""},
		{"legal paper", func(x *Invoicing) { x.PaperSize = "legal" }, "paper_size"},
		{"the number alone", func(x *Invoicing) { x.PDFName = "{number}.PDF" }, ""},
		{"no number in the name", func(x *Invoicing) { x.PDFName = "{customer}.pdf" }, "pdf_name"},
		{"the year in the name", func(x *Invoicing) { x.PDFName = "{year} {number}.pdf" }, "pdf_name"},
		{"the customer twice", func(x *Invoicing) { x.PDFName = "{customer} {number} {customer}.pdf" }, "pdf_name"},
		{"not a PDF", func(x *Invoicing) { x.PDFName = "{number} {customer}.txt" }, "pdf_name"},
		{"a colon in the name", func(x *Invoicing) { x.PDFName = "Invoice: {number}.pdf" }, "pdf_name"},
		{"a name too long", func(x *Invoicing) { x.PDFName = strings.Repeat("n", 90) + " {number}.pdf" }, "pdf_name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.Invoicing)
			v = tidy(v)
			err := check(SectionInvoicing, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || !strings.HasPrefix(e.Message, "The ") {
				t.Fatalf("check = %v, want %s refused in words", err, tt.setting)
			}
		})
	}
}

// What the refusals of a pattern say, which admin shows under it.
func TestWhatAPatternIsRefusedFor(t *testing.T) {
	tests := []struct {
		format string
		want   string
	}{
		{"INV-{year}", "The invoice number must have {number} in it, once."},
		{"INV-{number}", "The invoice number must have {year} in it while each year starts again at 1, or the numbers would repeat."},
		{"{year}{year}{number}", "The invoice number can have {year} in it once at most."},
		{"{month}-{year}-{number}", "The invoice number can hold {year} and {number}, and nothing else in braces."},
		{"INV:{year}-{number}", `The invoice number cannot hold any of / \ : * ? " < > |, which a file name cannot.`},
	}
	for _, tt := range tests {
		v := defaults()
		v.Invoicing.InvoiceFormat = tt.format
		e, ok := apierr.As(check(SectionInvoicing, v))
		if !ok || e.Message != tt.want {
			t.Errorf("%s: %v, want %q", tt.format, e, tt.want)
		}
	}
}

// A first start numbers invoices INV-2026-0001, each year from 1, gives new
// customers Net 30 and draws PDFs on Letter, attached, named by number and
// customer, and stamped. A note is kept as typed but for the spaces at the
// ends of its lines and the spaces and blank lines around it; a paper is kept
// in lower case, as it is offered.
func TestTheInvoicingAsFirstStartLeavesIt(t *testing.T) {
	x := defaults().Invoicing
	if x.InvoiceFormat != "INV-{year}-{number}" || x.InvoiceDigits != 4 || !x.RestartEachYear || x.PaymentTerms != 30 ||
		x.InvoiceNote != "" || x.PaperSize != "letter" || !x.AttachPDF || x.PDFName != "{number} {customer}.pdf" || !x.Stamps {
		t.Errorf("first start = %+v", x)
	}
	s := newService(t, openDB(t), Options{})
	saved, err := s.Save(t.Context(), edit(SectionInvoicing, map[string]any{
		"invoice_note": "\n  Thank you for your business.  \r\n\r\nQuestions: billing@example.com \n\n",
		"paper_size":   " A4", "payment_terms": 15, "invoice_digits": 5,
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Values.Invoicing
	if got.InvoiceNote != "Thank you for your business.\n\nQuestions: billing@example.com" || got.PaperSize != "a4" ||
		got.PaymentTerms != 15 || got.InvoiceDigits != 5 ||
		strings.Join(saved.Changed, ",") != "invoice_digits,payment_terms,invoice_note,paper_size" {
		t.Errorf("saved = %+v, changed %v", got, saved.Changed)
	}
}

// Each setting that takes one of a few offers them, a whole number's as
// text, as the table keeps every value.
func TestTheInvoicingChoices(t *testing.T) {
	for whole, want := range map[string]string{
		"invoicing.invoice_digits": "1,2,3,4,5,6",
		"invoicing.payment_terms":  "0,7,15,30,45,60",
		"invoicing.paper_size":     "letter,a4",
	} {
		if got := strings.Join(choices[whole], ","); got != want {
			t.Errorf("choices for %s = %s, want %s", whole, got, want)
		}
	}
}
