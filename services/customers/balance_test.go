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

package customers_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
)

// invoiced gives c an invoice in status, due on due, for total in currency.
// A draft has no number yet; the others take the next.
func (w *world) invoiced(t *testing.T, c *models.Customer, status, due, currency string, total int64) {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.Invoice{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	var number *string
	if status != models.InvoiceDraft {
		no := fmt.Sprintf("INV-2026-%04d", n+1)
		number = &no
	}
	inv := models.Invoice{
		CustomerID: c.ID, Status: status, Number: number, Title: "Work", IssuedOn: "2026-11-01", TermsDays: 30,
		DueOn: due, Currency: currency, SendTo: []string{c.Email}, Subtotal: total, Total: total,
		CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&inv).Error; err != nil {
		t.Fatal(err)
	}
}

// held gives c a payment in status and currency, of which unapplied went to
// no invoice.
func (w *world) held(t *testing.T, c *models.Customer, status, currency string, unapplied int64) models.Payment {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.Payment{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	p := models.Payment{
		Number: fmt.Sprintf("PAY-2026-%04d", n+1), CustomerID: c.ID, Status: status, Method: models.MethodTransfer,
		Amount: unapplied, Currency: currency, ReceivedOn: "2026-11-20", RecordedBy: "Sam Ortiz", Unapplied: unapplied,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// marked gives c a payment for no invoice, all of it marked to give back.
func (w *world) marked(t *testing.T, c *models.Customer, amount int64) {
	t.Helper()
	p := w.held(t, c, models.PaymentSucceeded, "USD", amount)
	if err := w.db.Model(&p).Updates(map[string]any{"give_back": amount, "left_over": models.LeftGiveBack}).
		Error; err != nil {
		t.Fatal(err)
	}
}

// owing sets up five customers, one archived, who owe as the tests below
// say. It is the evening of December 6 in New York, where the business is,
// and already the 7th in UTC.
func owing(t *testing.T) (*world, map[string]*models.Customer) {
	t.Helper()
	w := newWorld(t, oneCurrency())
	several(t, w, "Alder Dental Care", "Birchwood Books", "Cedar Studio", "Old Mill Bakery", "Elm Street Deli")
	var all []models.Customer
	if err := w.db.Order("id").Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	by := map[string]*models.Customer{}
	for i := range all {
		by[strings.Fields(all[i].Name)[0]] = &all[i]
	}
	// Alder: one late, one due today where the business is (late in UTC),
	// one due later.
	w.invoiced(t, by["Alder"], models.InvoiceDue, "2026-12-20", "USD", 10000)
	w.invoiced(t, by["Alder"], models.InvoiceDue, "2026-12-05", "USD", 5000)
	w.invoiced(t, by["Alder"], models.InvoiceDue, "2026-12-06", "USD", 2500)
	// Birchwood: the most, nothing late, some of it in another currency.
	w.invoiced(t, by["Birchwood"], models.InvoiceDue, "2026-12-06", "USD", 30000)
	w.invoiced(t, by["Birchwood"], models.InvoiceDue, "2026-12-30", "CAD", 2000)
	// Cedar: a void invoice and a draft, which nobody owes.
	w.invoiced(t, by["Cedar"], models.InvoiceVoid, "2026-11-01", "USD", 50000)
	w.invoiced(t, by["Cedar"], models.InvoiceDraft, "2026-12-31", "USD", 7000)
	// Old Mill, archived, late.
	w.invoiced(t, by["Old"], models.InvoiceDue, "2026-11-30", "USD", 4000)
	return w, by
}

// The Owing and Overdue tabs hold the customers on the lists who owe and who
// are late, where the business is today, the most owed first; any tab may be
// put in that order, and those two in another.
func TestListByWhatIsOwed(t *testing.T) {
	w, _ := owing(t)
	tests := []struct {
		name  string
		opts  customers.ListOptions
		want  []string
		total int64
	}{
		{"owing, the most first", customers.ListOptions{Status: customers.StatusOwing, Limit: 10}, []string{"Birchwood Books", "Alder Dental Care"}, 2},
		{"owing, by name", customers.ListOptions{Status: customers.StatusOwing, Sort: customers.SortName, Limit: 10}, []string{"Alder Dental Care", "Birchwood Books"}, 2},
		{"owing, newest first", customers.ListOptions{Status: customers.StatusOwing, Sort: customers.SortNewest, Limit: 10}, []string{"Birchwood Books", "Alder Dental Care"}, 2},
		{"owing, searched", customers.ListOptions{Status: customers.StatusOwing, Query: "birch", Limit: 10}, []string{"Birchwood Books"}, 1},
		{"overdue, today where the business is", customers.ListOptions{Status: customers.StatusOverdue, Limit: 10}, []string{"Alder Dental Care"}, 1},
		{"everybody, the most owed first", customers.ListOptions{Sort: customers.SortBalance, Limit: 10}, []string{"Birchwood Books", "Alder Dental Care", "Cedar Studio", "Elm Street Deli"}, 4},
		{"a page of them", customers.ListOptions{Sort: customers.SortBalance, Limit: 2, Offset: 1}, []string{"Alder Dental Care", "Cedar Studio"}, 4},
		{"archived, by name", customers.ListOptions{Status: customers.StatusArchived, Limit: 10}, []string{"Old Mill Bakery"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, total, err := w.svc.List(t.Context(), tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if got := names(list); !slices.Equal(got, tt.want) || total != tt.total {
				t.Errorf("listed %q of %d, want %q of %d", got, total, tt.want, tt.total)
			}
		})
	}

	counts, err := w.svc.Counts(t.Context())
	if want := (customers.Counts{All: 4, Owing: 2, Overdue: 1, Archived: 1}); err != nil || counts != want {
		t.Errorf("Counts = %+v, %v, want %+v", counts, err, want)
	}
	// Every customer is counted for Home's first day, archived ones too.
	if total, err := w.svc.Total(t.Context()); err != nil || total != 5 {
		t.Errorf("Total = %d, %v, want 5", total, err)
	}
}

// Each customer's balance is what their open invoices come to, in each
// currency, their own first, with what of it is late, and the account credit
// their payments hold in their own currency; one who owes nothing and has no
// credit is left out, as are drafts and void invoices, and payments still
// clearing, refunded or disputed. Money marked to give back is no credit.
func TestBalances(t *testing.T) {
	w, by := owing(t)
	w.held(t, by["Alder"], models.PaymentSucceeded, "USD", 2500)
	w.held(t, by["Alder"], models.PaymentPartRefunded, "USD", 1000)
	w.held(t, by["Cedar"], models.PaymentSucceeded, "USD", 3000)
	w.marked(t, by["Cedar"], 4000)
	w.marked(t, by["Elm"], 600)
	w.held(t, by["Birchwood"], models.PaymentSucceeded, "CAD", 700)
	for _, status := range []string{models.PaymentPending, models.PaymentRefunded, models.PaymentDisputed, models.PaymentFailed} {
		w.held(t, by["Elm"], status, "USD", 900)
	}
	var all []models.Customer
	for _, c := range by {
		all = append(all, *c)
	}
	got, err := w.svc.Balances(t.Context(), all)
	if err != nil {
		t.Fatal(err)
	}
	usd := func(n int64) customers.Owed { return customers.Owed{Currency: "USD", Total: n} }
	want := map[uint64]customers.Balance{
		by["Alder"].ID:     {Owed: []customers.Owed{usd(17500)}, Overdue: []customers.Owed{usd(5000)}, Credit: 3500},
		by["Birchwood"].ID: {Owed: []customers.Owed{usd(30000), {Currency: "CAD", Total: 2000}}, Overdue: []customers.Owed{}},
		by["Cedar"].ID:     {Owed: []customers.Owed{}, Overdue: []customers.Owed{}, Credit: 3000},
		by["Old"].ID:       {Owed: []customers.Owed{usd(4000)}, Overdue: []customers.Owed{usd(4000)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Balances = %+v, want %+v", got, want)
	}

	if none, err := w.svc.Balances(t.Context(), nil); err != nil || len(none) != 0 {
		t.Errorf("Balances of nobody = %v, %v, want nothing", none, err)
	}
}

// What a list's customers owe is every page of it, in each currency, the
// business's first; with no options, what the customers on the lists owe.
func TestOwed(t *testing.T) {
	w, _ := owing(t)
	tests := []struct {
		name string
		opts customers.ListOptions
		want []customers.Owed
	}{
		{"on the lists", customers.ListOptions{}, []customers.Owed{{Currency: "USD", Total: 47500}, {Currency: "CAD", Total: 2000}}},
		{"owing, searched", customers.ListOptions{Status: customers.StatusOwing, Query: "alder"}, []customers.Owed{{Currency: "USD", Total: 17500}}},
		{"overdue, all they owe", customers.ListOptions{Status: customers.StatusOverdue}, []customers.Owed{{Currency: "USD", Total: 17500}}},
		{"archived", customers.ListOptions{Status: customers.StatusArchived}, []customers.Owed{{Currency: "USD", Total: 4000}}},
		{"nobody who owes", customers.ListOptions{Query: "elm"}, []customers.Owed{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.Owed(t.Context(), tt.opts)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Owed = %+v, %v, want %+v", got, err, tt.want)
			}
		})
	}

	t.Run("a tab there is none of", func(t *testing.T) {
		_, err := w.svc.Owed(t.Context(), customers.ListOptions{Status: "late"})
		if e, _ := refusal(t, err); e.Code != apierr.CodeValidation {
			t.Errorf("Owed by those late = %v, want it refused", err)
		}
	})
}
