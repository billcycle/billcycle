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

package invoices_test

import (
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
)

// as changes the shelf's invoice for title as a test needs it: its number and
// status as sending or voiding would leave them, its total or its currency.
func (w *world) as(t *testing.T, title string, columns map[string]any) *models.Invoice {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Where("title = ?", title).First(&inv).Error; err != nil {
		t.Fatalf("find %q: %v", title, err)
	}
	if err := w.db.Model(&inv).Updates(columns).Error; err != nil {
		t.Fatalf("change %q: %v", title, err)
	}
	return &inv
}

// The search box finds the invoices what is typed is found in, as the list
// does with any time, a few at a time with how many there are in all: those
// whose number holds it first, then the rest, each the latest dated first.
// When they are all of one customer's invoices it says whose.
func TestFind(t *testing.T) {
	w := shelf(t)
	w.as(t, "Summer audit", map[string]any{"status": models.InvoiceDue, "number": "INV-2026-0434"})
	// An invoice of $434.00, which "0434" also finds, read as an amount.
	w.as(t, "Hosting, December", map[string]any{"total": 43400})
	var (
		redesign = "Website redesign / Kestrel Law"
		audit    = "Summer audit / Kestrel Law"
		retainer = "Old retainer / Kestrel Law"
		hosting  = "Hosting, December / Birch Books"
		catering = "Catering menu / Harbor Sushi"
		spring   = "Spring cleanup / Old Mill"
	)
	tests := []struct {
		name  string
		text  string
		limit int
		want  []string
		total int64
		of    string
	}{
		{"its number first, though dated earlier", "0434", 3, []string{audit, hosting}, 2, ""},
		{"whatever the number's case", "inv-2026-04", 3, []string{audit}, 1, ""},
		{"every one of a customer's", " kestrel ", 3, []string{redesign, audit, retainer}, 3, "Kestrel Law"},
		{"a few of a customer's", "kestrel", 2, []string{redesign, audit}, 3, "Kestrel Law"},
		{"a few by number, when there are enough", "0434", 1, []string{audit}, 2, ""},
		{"some of a customer's", "audit", 3, []string{audit}, 1, ""},
		{"several customers'", "u", 3, []string{catering, audit, spring}, 3, ""},
		{"nothing", "zebra", 3, nil, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, err := w.svc.Find(t.Context(), tt.text, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			if got := titles(found.Invoices); !slices.Equal(got, tt.want) || found.Total != tt.total {
				t.Errorf("Find(%q) = %q of %d, want %q of %d", tt.text, got, found.Total, tt.want, tt.total)
			}
			of := ""
			if found.Of != nil {
				of = found.Of.Name
			}
			if of != tt.of {
				t.Errorf("Find(%q) says they are all %q's, want %q", tt.text, of, tt.of)
			}
			if found.Invoices == nil {
				t.Error("Find gave nil, want an empty list for the box to show")
			}
		})
	}
}

// What a customer owes is their sent invoices not voided, added up in each
// currency; drafts owe nothing yet, and a customer who owes nothing is left
// out.
func TestOwed(t *testing.T) {
	w := shelf(t)
	w.as(t, "Summer audit", map[string]any{"status": models.InvoiceDue, "number": "INV-2026-0001"})
	w.as(t, "Website redesign", map[string]any{"status": models.InvoiceVoid, "number": "INV-2026-0002"})
	w.as(t, "Old retainer", map[string]any{"status": models.InvoiceDue, "number": "INV-2024-0001", "currency": "CAD"})
	w.as(t, "Hosting, December", map[string]any{"status": models.InvoiceDue, "number": "INV-2026-0003"})
	w.as(t, "Hosting, extra space", map[string]any{"status": models.InvoiceDue, "number": "INV-2026-0005"})
	w.as(t, "Catering menu", map[string]any{"status": models.InvoiceDue, "number": "INV-2026-0004"})
	var all []models.Customer
	if err := w.db.Order("id").Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	ids := make([]uint64, 0, len(all))
	byName := map[string]uint64{}
	for _, c := range all {
		ids = append(ids, c.ID)
		byName[c.Name] = c.ID
	}
	owed, err := w.svc.Owed(t.Context(), ids)
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint64][]invoices.Owed{
		byName["Kestrel Law"]:  {{Currency: "CAD", Total: 90000}, {Currency: "USD", Total: 45000}},
		byName["Birch Books"]:  {{Currency: "USD", Total: 6050}},
		byName["Harbor Sushi"]: {{Currency: "JPY", Total: 1500}},
	}
	if len(owed) != len(want) {
		t.Errorf("Owed = %v, want %v", owed, want)
	}
	for id, o := range want {
		if !slices.Equal(owed[id], o) {
			t.Errorf("customer %d owes %v, want %v", id, owed[id], o)
		}
	}
	none, err := w.svc.Owed(t.Context(), nil)
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("Owed(nobody) = %v, %v, want an empty map", none, err)
	}
}

// A record opened lately is an invoice named by its ID, with whom it is to; an
// ID no invoice has is left out.
func TestByIDs(t *testing.T) {
	w := shelf(t)
	audit := w.as(t, "Summer audit", map[string]any{"status": models.InvoiceDue, "number": "INV-2026-0001"})
	draft := w.as(t, "Catering menu", map[string]any{})
	listed, err := w.svc.ByIDs(t.Context(), []uint64{draft.ID, 999999, audit.ID})
	if err != nil {
		t.Fatal(err)
	}
	got := titles(listed)
	slices.Sort(got)
	if want := []string{"Catering menu / Harbor Sushi", "Summer audit / Kestrel Law"}; !slices.Equal(got, want) {
		t.Errorf("ByIDs = %q, want %q", got, want)
	}
	none, err := w.svc.ByIDs(t.Context(), nil)
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("ByIDs(nothing) = %v, %v, want an empty list", none, err)
	}
}
