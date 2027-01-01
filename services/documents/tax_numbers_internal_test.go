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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// A document charging taxes by name says the number each is collected under,
// under the business's address, in place of the Tax ID when that is the same
// number. A tax on nothing says none, nor does one with no number to say.
func TestTaxNumbers(t *testing.T) {
	gst := models.InvoiceTax{
		Kind: "place", Region: "CA-QC", Name: "GST", Rate: 5000, Base: 186000, Amount: 9300, Registration: "123456789 RT0001",
	}
	qst := models.InvoiceTax{
		Kind: "place", Region: "CA-QC", Name: "QST", Rate: 9975, Base: 186000, Amount: 18554, Registration: "1234567890 TQ0001",
	}
	unused, unnumbered := gst, gst
	unused.Base, unused.Amount, unnumbered.Registration = 0, 0, ""
	numbers := []string{"GST number 123456789 RT0001", "QST number 1234567890 TQ0001"}
	tests := []struct {
		name  string
		own   string
		taxes []models.InvoiceTax
		want  []string
	}{
		{"each by its name", "12-3456789", []models.InvoiceTax{gst, qst}, append([]string{"Tax ID 12-3456789"}, numbers...)},
		{"the business's own said once", "123456789rt0001", []models.InvoiceTax{gst, qst}, numbers},
		{"a tax on nothing", "12-3456789", []models.InvoiceTax{unused}, []string{"Tax ID 12-3456789"}},
		{"a tax with no number", "", []models.InvoiceTax{unnumbered}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// between is what a document's first page says from the
			// business's address to its email.
			between := func(p page) []string {
				got := said(p)
				from, to := slices.Index(got, "Burlington, VT 05401"), slices.Index(got, "billing@larkspur.example")
				if from < 0 || to < from {
					t.Fatalf("no address and email in %q", got)
				}
				return got[from+1 : to]
			}
			inv := sample(models.InvoiceDue)
			inv.Taxes, inv.Invoice.SentAs.Business.TaxNumber = tt.taxes, tt.own
			if got := between(laidOut(t, inv, stamped)[0]); !slices.Equal(got, tt.want) {
				t.Errorf("the invoice says %q, want %q", got, tt.want)
			}

			q, n := quote(), creditNote()
			business := inv.Invoice.SentAs.Business
			q.Business, q.Taxes, n.Business, n.Taxes = business, nil, business, nil
			for _, x := range tt.taxes {
				q.Taxes = append(q.Taxes, models.QuoteTax{
					Kind: x.Kind, Region: x.Region, Name: x.Name, Rate: x.Rate, Base: x.Base, Amount: x.Amount,
					Registration: x.Registration,
				})
				n.Taxes = append(n.Taxes, models.CreditNoteTax{
					Kind: x.Kind, Region: x.Region, Name: x.Name, Rate: x.Rate, Base: x.Base, Amount: x.Amount,
					Registration: x.Registration,
				})
			}
			if got := between(quotePages(t, q, stamped)[0]); !slices.Equal(got, tt.want) {
				t.Errorf("the quote says %q, want %q", got, tt.want)
			}
			if got := between(creditNotePages(t, n, stamped)[0]); !slices.Equal(got, tt.want) {
				t.Errorf("the credit note says %q, want %q", got, tt.want)
			}
		})
	}
}

// A document that leaves a tax to its customer says so: the tax with what it
// would have been charged on and nothing for it, the business's number and the
// customer's, each by the tax's name, and that the customer accounts for it.
func TestReverseCharge(t *testing.T) {
	left := func(name, number string) models.InvoiceTax {
		return models.InvoiceTax{Kind: "reverse", Region: "FR", Name: name, Base: 186000, Registration: number}
	}
	unused := left("VAT", "DE123456789")
	unused.Base = 0
	const says = "so none is charged."
	for _, tt := range []struct {
		name  string
		taxID string
		taxes []models.InvoiceTax
		want  []string
		not   []string
	}{
		{
			"one tax", "FR12345678901", []models.InvoiceTax{left("VAT", "DE123456789")},
			[]string{
				"VAT number DE123456789", "VAT number FR12345678901", "Reverse charge",
				"The customer accounts for the VAT, " + says,
			},
			[]string{"Tax ID FR12345678901", "VAT 0%"},
		},
		{
			"two", "812345678", []models.InvoiceTax{left("GST", "GST-1"), left("QST", "")},
			[]string{"GST number GST-1", "GST number 812345678", "The customer accounts for the GST and QST, " + says},
			[]string{"QST number"},
		},
		{
			"to a customer with no Tax ID on file since", "", []models.InvoiceTax{left("VAT", "DE123456789")},
			[]string{"VAT number DE123456789", "Reverse charge"}, []string{"Tax ID "},
		},
		{"of a tax on nothing", "FR12345678901", []models.InvoiceTax{unused}, nil, []string{"VAT number", "Reverse charge", says}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			check := func(document string, pages []page, more ...string) {
				t.Helper()
				got := strings.Join(saidOn(pages), " ")
				for _, want := range append(more, tt.want...) {
					if !strings.Contains(got, want) {
						t.Errorf("the %s does not say %q: %q", document, want, got)
					}
				}
				for _, not := range tt.not {
					if strings.Contains(got, not) {
						t.Errorf("the %s says %q: %q", document, not, got)
					}
				}
			}
			// The line under the subtotal, on what the tax would have been
			// charged on, which a credit note leaves out.
			line := tt.taxes[0].Name + " reverse charge"
			on := []string{line + " on $1,860.00"}
			if len(tt.want) == 0 {
				on = nil
			}
			inv := sample(models.InvoiceDue)
			as := inv.Invoice.SentAs
			as.Business.TaxNumber, as.Customer.TaxID, inv.Taxes = "", tt.taxID, tt.taxes
			q, n := quote(), creditNote()
			q.Business, q.Customer.TaxID, q.Taxes = as.Business, tt.taxID, nil
			n.Business, n.Customer.TaxID, n.Taxes = as.Business, tt.taxID, nil
			for _, x := range tt.taxes {
				q.Taxes = append(q.Taxes, models.QuoteTax{Kind: x.Kind, Name: x.Name, Base: x.Base, Registration: x.Registration})
				n.Taxes = append(n.Taxes, models.CreditNoteTax{Kind: x.Kind, Name: x.Name, Base: x.Base, Registration: x.Registration})
			}
			check("quote", quotePages(t, q, stamped), on...)
			if len(on) == 0 {
				on = []string{"Tax ID " + tt.taxID}
			} else {
				check("credit note", creditNotePages(t, n, stamped), line)
			}
			check("invoice", laidOut(t, inv, stamped), on...)
		})
	}
}

// An invoice that charges tax is headed "Tax invoice" when it was sent so,
// though the tax is left to its customer, and one with tax on nothing is an
// invoice as any other.
func TestTheHeadingOfAnInvoiceThatChargesTax(t *testing.T) {
	vat := models.InvoiceTax{Kind: "place", Region: "SG", Name: "GST", Rate: 9000, Base: 186000, Amount: 16740}
	left, unused := vat, vat
	left.Kind, left.Rate, left.Amount, unused.Base, unused.Amount = "reverse", 0, 0, 0, 0
	for _, tt := range []struct {
		name  string
		sent  bool
		taxes []models.InvoiceTax
		want  string
	}{
		{"with tax", true, []models.InvoiceTax{unused, vat}, "Tax invoice"},
		{"with tax left to the customer", true, []models.InvoiceTax{left}, "Tax invoice"},
		{"with tax on nothing", true, []models.InvoiceTax{unused}, "Invoice"},
		{"with no tax", true, nil, "Invoice"},
		{"sent as an invoice", false, []models.InvoiceTax{vat}, "Invoice"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inv := sample(models.InvoiceDue)
			inv.Invoice.SentAs.TaxHeading, inv.Taxes = tt.sent, tt.taxes
			sh, _ := sheetOf(t, service(t), inv, stamped)
			if got := sh.word(); got != tt.want {
				t.Errorf("headed %q, want %q", got, tt.want)
			}
			if said := said(laidOut(t, inv, stamped)[0]); !slices.Contains(said, tt.want) {
				t.Errorf("the page does not say %q: %q", tt.want, said)
			}
		})
	}
}
