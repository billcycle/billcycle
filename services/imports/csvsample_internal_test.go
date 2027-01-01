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
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// csvSample is the sample CSV file of kind, as the page downloads it.
func csvSample(t *testing.T, kind string) string {
	t.Helper()
	data, ok := CSVSample(kind + ".csv")
	if !ok || len(data) == 0 {
		t.Fatalf("there is no sample of %s", kind)
	}
	return string(data)
}

func TestTheCSVSamples(t *testing.T) {
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{"customers.csv", true}, {"invoices.csv", true}, {"payments.csv", true}, {"products.csv", true},
		{"quotes.csv", false}, {"customers", false}, {"", false}, {"../sample/customers.jsonl", false},
		{"Customers.csv", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if data, ok := CSVSample(c.name); ok != c.ok || ok && len(data) == 0 || !ok && data != nil {
				t.Errorf("got %d bytes, %v", len(data), ok)
			}
		})
	}
}

// The samples import clean in the order the page offers them, into an
// empty BillCycle and beside the import file's sample, whose customers
// and products some of their rows are.
func TestTheCSVSamplesImportClean(t *testing.T) {
	brought := func(t *testing.T, imp models.Import, kind string, want int) Result {
		t.Helper()
		res := resultOf(t, imp)
		if i := slices.IndexFunc(res.Brought, func(b Brought) bool { return b.Kind == kind }); i < 0 && want > 0 ||
			i >= 0 && res.Brought[i].Count != want {
			t.Errorf("%s brought %+v, want %d", kind, res.Brought, want)
		}
		return res
	}
	// paidAsSaid says the invoices stand as the payments' sample leaves
	// them: the paid ones paid on the day their payment came, the partly
	// paid one owing the rest, and the void one void.
	paidAsSaid := func(t *testing.T, l *lab) {
		t.Helper()
		for _, c := range []struct {
			number, status, paidOn string
			paid                   int64
		}{
			{"INV-2026-0018", models.InvoicePaid, "2026-11-14", 123_500},
			{"INV-2026-0019", models.InvoicePaid, "2026-12-03", 44_350},
			{"INV-2026-0020", models.InvoiceDue, "", 50_000},
			{"INV-2026-0021", models.InvoiceDue, "", 0},
			{"INV-2026-0022", models.InvoiceVoid, "", 0},
		} {
			inv := l.invoiceNumbered(t, c.number)
			if inv.Status != c.status || inv.PaidOn != c.paidOn || inv.AmountPaid != c.paid {
				t.Errorf("%s is %s, paid %d on %q", c.number, inv.Status, inv.AmountPaid, inv.PaidOn)
			}
		}
	}

	t.Run("into an empty BillCycle", func(t *testing.T) {
		l := newLab(t)
		res := brought(t, l.csvImported(t, "customers", "customers.csv", csvSample(t, "customers"), Choices{}),
			"customers", 40)
		if res.Skipped != 0 || res.Updated != 0 {
			t.Errorf("customers: %+v", res)
		}
		brought(t, l.csvImported(t, "invoices", "invoices.csv", csvSample(t, "invoices"), Choices{}), "invoices", 5)
		brought(t, l.csvImported(t, "payments", "payments.csv", csvSample(t, "payments"), Choices{}), "payments", 4)
		paidAsSaid(t, l)
		brought(t, l.csvImported(t, "products", "products.csv", csvSample(t, "products"), Choices{}), "products", 12)
	})

	t.Run("beside the import file's sample", func(t *testing.T) {
		l := newLab(t)
		l.importedFrom(t, Sample())
		res := brought(t, l.csvImported(t, "customers", "customers.csv", csvSample(t, "customers"),
			Choices{Existing: ExistingUpdate}), "customers", 32)
		if res.Updated != 8 || res.Unchanged != 0 || res.Skipped != 0 {
			t.Errorf("customers: %+v", res)
		}
		harbor := l.customer(t, "office@harborpine.example")
		if got := l.valuesOf(t, harbor.ID)["Account manager"]; got != "Alex Rivera" {
			t.Errorf("Harbor & Pine's account manager is %q", got)
		}
		brought(t, l.csvImported(t, "invoices", "invoices.csv", csvSample(t, "invoices"), Choices{}), "invoices", 5)
		brought(t, l.csvImported(t, "payments", "payments.csv", csvSample(t, "payments"), Choices{}), "payments", 4)
		paidAsSaid(t, l)
		res = brought(t, l.csvImported(t, "products", "products.csv", csvSample(t, "products"), Choices{}),
			"products", 6)
		if res.Skipped != 6 {
			t.Errorf("products: %+v", res)
		}
	})
}
