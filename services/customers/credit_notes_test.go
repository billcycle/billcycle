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
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/testsupport"
)

// creditNote gives c a credit note of 2000 in currency, standing at status,
// of which unused is left to use.
func (w *world) creditNote(t *testing.T, c *models.Customer, number, status, currency string, unused int64) {
	t.Helper()
	n := models.CreditNote{
		CustomerID: c.ID, Number: number, Status: status, Reason: "Website down", IssuedOn: "2026-11-20",
		Currency: currency, Amount: 2000, Total: 2000, Unused: unused, IssuedBy: "Sam Ortiz", IssuedAt: now,
		UpdatedAt: now,
	}
	if err := w.db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
}

// What a credit note has left to use is account credit too, with what the
// customer's payments hold, while it is open and in the currency they are
// billed in: a customer who owes nothing but holds one has a balance of
// credit alone.
func TestBalancesCountCreditNotes(t *testing.T) {
	w, by := owing(t)
	w.held(t, by["Alder"], models.PaymentSucceeded, "USD", 2500)
	w.creditNote(t, by["Alder"], "CN-2026-0001", models.CreditNoteOpen, "USD", 1500)
	w.creditNote(t, by["Elm"], "CN-2026-0002", models.CreditNoteOpen, "USD", 800)
	w.creditNote(t, by["Cedar"], "CN-2026-0003", models.CreditNoteApplied, "USD", 0)
	w.creditNote(t, by["Birchwood"], "CN-2026-0004", models.CreditNoteOpen, "CAD", 900)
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
		by["Alder"].ID:     {Owed: []customers.Owed{usd(17500)}, Overdue: []customers.Owed{usd(5000)}, Credit: 4000},
		by["Birchwood"].ID: {Owed: []customers.Owed{usd(30000), {Currency: "CAD", Total: 2000}}, Overdue: []customers.Owed{}},
		by["Elm"].ID:       {Owed: []customers.Owed{}, Overdue: []customers.Owed{}, Credit: 800},
		by["Old"].ID:       {Owed: []customers.Owed{usd(4000)}, Overdue: []customers.Owed{usd(4000)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Balances = %+v,\nwant %+v", got, want)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "credit_notes"})
	if _, err := w.svc.Balances(t.Context(), all); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "find the customers' credit notes") {
		t.Errorf("Balances = %v, want the failure, saying what was being read", err)
	}
}
