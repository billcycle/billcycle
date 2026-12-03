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
