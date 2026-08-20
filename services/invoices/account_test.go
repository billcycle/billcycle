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
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// kept keeps an invoice to c as sending would have left it: numbered n,
// dated issued, due on due, for total in US dollars, as each edit changes it.
func (w *world) kept(t *testing.T, c *models.Customer, n int, issued, due string, total int64,
	edits ...func(*models.Invoice),
) models.Invoice {
	t.Helper()
	number := fmt.Sprintf("INV-2026-%04d", n)
	sent := w.clock.Add(-time.Hour)
	inv := models.Invoice{
		CustomerID: c.ID, Status: models.InvoiceDue, Number: &number, Title: "Invoice " + number, IssuedOn: issued,
		TermsDays: 30, DueOn: due, Currency: "USD", SendTo: []string{c.Email}, Subtotal: total, Total: total,
		CreatedBy: "Sam Ortiz", CreatedAt: sent, UpdatedAt: sent, SentAt: &sent, SentBy: "Sam Ortiz",
	}
	for _, edit := range edits {
		edit(&inv)
	}
	if err := w.db.Create(&inv).Error; err != nil {
		t.Fatalf("keep %s: %v", number, err)
	}
	return inv
}

// voidedAt voids an invoice at a time.
func voidedAt(at time.Time) func(*models.Invoice) {
	return func(inv *models.Invoice) {
		inv.Status, inv.VoidedAt, inv.VoidedBy, inv.VoidReason = models.InvoiceVoid, &at, "Sam Ortiz", "Sent twice."
	}
}

// billedIn bills an invoice in currency.
func billedIn(currency string) func(*models.Invoice) {
	return func(inv *models.Invoice) { inv.Currency = currency }
}

// openOnes are the invoices' numbers, in order, with each one's due day.
func openOnes(invs []models.Invoice) string {
	var out []string
	for _, inv := range invs {
		out = append(out, *inv.Number+" "+inv.DueOn)
	}
	return strings.Join(out, ", ")
}

func TestWhereACustomerStands(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	kestrel := w.kestrel(t)
	w.kept(t, harbor, 3, "2026-12-08", "2027-01-07", 195750)
	w.kept(t, harbor, 1, "2026-10-21", "2026-11-20", 120000)
	w.kept(t, harbor, 2, "2026-11-08", today, 45000)
	w.kept(t, harbor, 4, "2026-11-01", "2026-12-01", 99900, voidedAt(now.Add(-24*time.Hour)))
	w.kept(t, kestrel, 5, "2026-11-01", "2026-11-15", 50000)
	w.kept(t, harbor, 6, "2026-12-01", "2026-12-31", 30000, func(inv *models.Invoice) {
		inv.Status, inv.Number, inv.SentAt = models.InvoiceDraft, nil, nil
	})

	a, err := w.svc.Account(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	// Today counts as still to come: an invoice due today is not late until tomorrow.
	if got, want := openOnes(a.Open), "INV-2026-0001 2026-11-20, INV-2026-0002 2026-12-08, INV-2026-0003 2027-01-07"; got != want {
		t.Errorf("open: got %s, want %s", got, want)
	}
	if want := []invoices.Owed{{Currency: "USD", Total: 360750}}; !reflect.DeepEqual(a.Owed, want) {
		t.Errorf("owed: got %+v, want %+v", a.Owed, want)
	}
	got := fmt.Sprintf("%s %s overdue %d since %q, next %q, invoiced %t", a.Today, a.Currency, a.Overdue, a.OverdueSince,
		a.NextDue, a.Invoiced)
	if want := `2026-12-08 USD overdue 1 since "2026-11-20", next "2026-12-08", invoiced true`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestACustomerNewToThePortal(t *testing.T) {
	w := newWorld(t)
	maple := w.customer(t, "Maple Street Yoga", "Brattleboro", "VT")
	// An invoice voided is as if it were never sent, but for the history.
	w.kept(t, maple, 1, "2026-12-01", "2026-12-31", 7900, voidedAt(now.Add(-24*time.Hour)))

	a, err := w.svc.Account(t.Context(), *maple)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Owed) != 0 || a.Owed == nil || len(a.Open) != 0 || a.Open == nil {
		t.Errorf("owed %#v and open %#v, want both empty, not missing", a.Owed, a.Open)
	}
	if len(a.Late) != 0 || a.Late == nil || len(a.Billed) != 0 || a.Billed == nil {
		t.Errorf("late %#v and billed %#v, want both empty, not missing", a.Late, a.Billed)
	}
	if a.Invoiced || a.Overdue != 0 || a.NextDue != "" || a.OverdueSince != "" {
		t.Errorf("got invoiced %t, overdue %d since %q, next %q; want none", a.Invoiced, a.Overdue, a.OverdueSince, a.NextDue)
	}
	want := invoices.History{From: "2025-12-08", To: today, Steps: []invoices.Step{
		{On: "2026-12-01", Balance: 7900}, {On: "2026-12-07", Balance: 0},
	}}
	if !reflect.DeepEqual(a.History, want) {
		t.Errorf("history: got %+v, want %+v", a.History, want)
	}
}

func TestACustomerWhoseEveryInvoiceIsLate(t *testing.T) {
	w := newWorld(t)
	ember := w.customer(t, "Ember & Oak Bistro", "Burlington", "VT")
	w.kept(t, ember, 2, "2026-10-15", "2026-11-14", 17000)
	w.kept(t, ember, 1, "2026-09-15", "2026-10-15", 17000)

	a, err := w.svc.Account(t.Context(), *ember)
	if err != nil {
		t.Fatal(err)
	}
	if a.Overdue != 2 || a.OverdueSince != "2026-10-15" || a.NextDue != "" {
		t.Errorf("got overdue %d since %q, next %q; want 2 since 2026-10-15 and none next", a.Overdue, a.OverdueSince, a.NextDue)
	}
}

func TestWhatACustomerOwesInEachCurrency(t *testing.T) {
	w := newWorld(t)
	// Billed in US dollars, then in Canadian ones once they could choose, and once by hand in euros.
	lakeshore := w.customer(t, "Lakeshore Realty Group", "Burlington", "VT", func(c *models.Customer) { c.Currency = "CAD" })
	w.kept(t, lakeshore, 1, "2026-11-01", "2026-12-01", 100000)
	w.kept(t, lakeshore, 2, "2026-11-15", "2026-12-15", 80000, billedIn("EUR"))
	w.kept(t, lakeshore, 3, "2026-12-01", "2026-12-31", 65000, billedIn("CAD"))
	w.kept(t, lakeshore, 4, "2026-12-02", "2027-01-01", 5000, billedIn("CAD"))

	a, err := w.svc.Account(t.Context(), *lakeshore)
	if err != nil {
		t.Fatal(err)
	}
	want := []invoices.Owed{{Currency: "CAD", Total: 70000}, {Currency: "EUR", Total: 80000}, {Currency: "USD", Total: 100000}}
	if !reflect.DeepEqual(a.Owed, want) {
		t.Errorf("owed: got %+v, want %+v", a.Owed, want)
	}
	// The history is in their own currency only.
	steps := []invoices.Step{{On: "2026-12-01", Balance: 65000}, {On: "2026-12-02", Balance: 70000}}
	if !reflect.DeepEqual(a.History.Steps, steps) || a.Currency != "CAD" {
		t.Errorf("history in %s: got %+v, want %+v", a.Currency, a.History.Steps, steps)
	}

	// With none owed in their own currency, the others are still owed, by code.
	if err := w.db.Model(&models.Invoice{}).Where("currency = ?", "CAD").Update("status", models.InvoiceVoid).Error; err != nil {
		t.Fatal(err)
	}
	a, err = w.svc.Account(t.Context(), *lakeshore)
	if err != nil {
		t.Fatal(err)
	}
	if want := want[1:]; !reflect.DeepEqual(a.Owed, want) {
		t.Errorf("owed: got %+v, want %+v", a.Owed, want)
	}
}

func TestTheBalanceOverTheLastYear(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	at := func(day string, hour int) time.Time {
		d, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		return d.Add(time.Duration(hour) * time.Hour)
	}
	// Before the year: one still owed and one voided then, which make the opening balance, and one voided within it.
	w.kept(t, harbor, 1, "2025-06-01", "2025-07-01", 100000)
	w.kept(t, harbor, 2, "2025-07-01", "2025-08-01", 40000, voidedAt(at("2025-07-02", 15)))
	w.kept(t, harbor, 3, "2025-11-01", "2025-12-01", 25000, voidedAt(at("2026-02-10", 15)))
	// The year's first day is in it.
	w.kept(t, harbor, 4, "2025-12-08", "2026-01-07", 10000)
	// Two on a day are a step each, the larger first; one dated and voided on a day never stood on the balance.
	w.kept(t, harbor, 5, "2026-04-01", "2026-05-01", 20000)
	w.kept(t, harbor, 6, "2026-04-01", "2026-05-01", 30000)
	w.kept(t, harbor, 7, "2026-05-05", "2026-06-04", 99900, voidedAt(at("2026-05-05", 18)))
	// Voided at two in the morning in UTC, which is the evening before where the business is.
	w.kept(t, harbor, 8, "2026-05-20", "2026-06-19", 5000, voidedAt(at("2026-06-01", 2)))
	// Voided with no time kept, as an old record might be: left out too.
	w.kept(t, harbor, 9, "2026-07-01", "2026-07-31", 70000, func(inv *models.Invoice) { inv.Status = models.InvoiceVoid })
	// Dated ahead: it is owed now, so it rises today; and one dated ahead and voided before today never stood on the
	// balance.
	w.kept(t, harbor, 10, "2026-12-20", "2027-01-19", 195750)
	w.kept(t, harbor, 11, "2026-12-24", "2027-01-23", 8000, voidedAt(at("2026-12-01", 15)))
	// Another currency's is not in the history.
	w.kept(t, harbor, 12, "2026-08-01", "2026-08-31", 12345, billedIn("CAD"))
	// On a day one rises and another falls, what rose comes first.
	w.kept(t, harbor, 13, "2026-09-01", "2026-10-01", 4000, voidedAt(at("2026-10-01", 15)))
	w.kept(t, harbor, 14, "2026-10-01", "2026-10-31", 6000)

	a, err := w.svc.Account(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	want := invoices.History{From: "2025-12-08", To: today, Opening: 125000, Steps: []invoices.Step{
		{On: "2025-12-08", Balance: 135000},
		{On: "2026-02-10", Balance: 110000},
		{On: "2026-04-01", Balance: 140000},
		{On: "2026-04-01", Balance: 160000},
		{On: "2026-05-20", Balance: 165000},
		{On: "2026-05-31", Balance: 160000},
		{On: "2026-09-01", Balance: 164000},
		{On: "2026-10-01", Balance: 170000},
		{On: "2026-10-01", Balance: 166000},
		{On: "2026-12-08", Balance: 361750},
	}}
	if !reflect.DeepEqual(a.History, want) {
		t.Errorf("history:\n got %+v\nwant %+v", a.History, want)
	}
	// The history ends at what is owed.
	if a.Owed[0].Total != want.Steps[len(want.Steps)-1].Balance {
		t.Errorf("owed %d, but the history ends at %d", a.Owed[0].Total, want.Steps[len(want.Steps)-1].Balance)
	}
}

// Admin's page of a customer says what of the balance is late, and what was
// billed to them this year, in the business's calendar: a void invoice is
// billed again by the one made in its place, so is left out. Each is in the
// customer's own currency first.
func TestWhatIsLateAndWhatWasBilledThisYear(t *testing.T) {
	w := newWorld(t)
	birch := w.customer(t, "Birchwood Books", "Portland", "ME")
	w.kept(t, birch, 1, "2025-12-31", "2026-01-30", 40000)
	w.kept(t, birch, 2, "2026-01-01", "2026-01-31", 25000)
	w.kept(t, birch, 3, "2026-06-01", "2026-07-01", 99900, voidedAt(now.Add(-24*time.Hour)))
	w.kept(t, birch, 4, "2026-11-20", "2026-12-20", 12000)
	w.kept(t, birch, 5, "2026-03-01", "2026-03-31", 7000, billedIn("CAD"))

	a, err := w.svc.Account(t.Context(), *birch)
	if err != nil {
		t.Fatal(err)
	}
	if want := []invoices.Owed{{Currency: "USD", Total: 65000}, {Currency: "CAD", Total: 7000}}; !reflect.DeepEqual(a.Late, want) {
		t.Errorf("late: got %+v, want %+v", a.Late, want)
	}
	if want := []invoices.Owed{{Currency: "USD", Total: 37000}, {Currency: "CAD", Total: 7000}}; !reflect.DeepEqual(a.Billed, want) {
		t.Errorf("billed: got %+v, want %+v", a.Billed, want)
	}
}

// What is outstanding is every open invoice, whoever it is to, in each
// currency, the business's first; drafts and void invoices are owed by
// nobody.
func TestWhatIsOutstanding(t *testing.T) {
	w := newWorld(t)
	got, err := w.svc.Outstanding(t.Context())
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Outstanding with nothing sent = %#v, %v, want nothing, not missing", got, err)
	}
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	kestrel := w.kestrel(t)
	w.kept(t, harbor, 1, "2026-10-21", "2026-11-20", 120000)
	w.kept(t, kestrel, 2, "2026-11-01", "2026-12-01", 50000)
	w.kept(t, kestrel, 3, "2026-11-01", "2026-12-01", 8000, billedIn("CAD"))
	w.kept(t, harbor, 4, "2026-11-01", "2026-12-01", 99900, voidedAt(now.Add(-24*time.Hour)))
	w.kept(t, harbor, 5, "2026-12-01", "2026-12-31", 30000, func(inv *models.Invoice) {
		inv.Status, inv.Number, inv.SentAt = models.InvoiceDraft, nil, nil
	})
	got, err = w.svc.Outstanding(t.Context())
	if want := []invoices.Owed{{Currency: "USD", Total: 170000}, {Currency: "CAD", Total: 8000}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Outstanding = %+v, %v, want %+v", got, err, want)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	if _, err := w.svc.Outstanding(t.Context()); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "find the invoices owed") {
		t.Fatalf("got %v, want the injected failure, saying what was being done", err)
	}
}

// What is outstanding is read through a transaction, as an import adds up
// what it wrote before it commits: its own invoices are owed then.
func TestWhatIsOutstandingInATransaction(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	number := "INV-2026-0001"
	err := w.db.Transaction(func(tx *gorm.DB) error {
		inv := models.Invoice{
			CustomerID: harbor.ID, Status: models.InvoiceDue, Number: &number, IssuedOn: "2026-11-01",
			DueOn: "2026-12-01", Currency: "USD", SendTo: []string{}, Total: 42000, AmountPaid: 2000,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.Create(&inv).Error; err != nil {
			return err
		}
		got, err := w.svc.OutstandingIn(t.Context(), tx)
		if want := []invoices.Owed{{Currency: "USD", Total: 40000}}; err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("OutstandingIn = %+v, %v, want %+v", got, err, want)
		}
		return errors.New("rolled back")
	})
	if err == nil {
		t.Fatal("the transaction was kept")
	}
}

func TestWhereACustomerStandsWhenTheDatabaseFails(t *testing.T) {
	for _, c := range []struct {
		fault testsupport.Fault
		says  string
	}{
		{testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "find the customer's invoices"},
		{testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"}, "find what the customer paid"},
		{testsupport.Fault{Op: testsupport.Row, Table: "refund_allocations"}, "find what went back to the customer"},
	} {
		t.Run(c.says, func(t *testing.T) {
			w := newWorld(t)
			harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
			testsupport.Fail(t, w.db, c.fault)
			if _, err := w.svc.Account(t.Context(), *harbor); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), c.says) {
				t.Fatalf("got %v, want the injected failure, saying %q", err, c.says)
			}
		})
	}
}

// A list of somebody's customers says beside each what is left to pay in
// each currency, their own first, how many invoices are late, and whether a
// bank payment is clearing; one who owes nothing is left out, and so is
// whatever is not open: a draft, a paid invoice, a void one.
func TestWhereEachCustomerStands(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	lakeshore := w.customer(t, "Lakeshore Realty Group", "Burlington", "VT", func(c *models.Customer) { c.Currency = "CAD" })
	ember := w.customer(t, "Ember & Oak Bistro", "Burlington", "VT")
	kestrel := w.kestrel(t)
	w.kept(t, harbor, 1, "2026-10-21", "2026-11-20", 120000, func(inv *models.Invoice) { inv.AmountPaid = 20000 })
	w.kept(t, harbor, 2, "2026-11-08", today, 45000)
	w.kept(t, harbor, 3, "2026-11-01", "2026-12-01", 99900, voidedAt(now.Add(-24*time.Hour)))
	w.kept(t, lakeshore, 4, "2026-12-01", "2026-12-31", 65000, billedIn("CAD"), func(inv *models.Invoice) {
		inv.AmountClearing = 65000
	})
	w.kept(t, lakeshore, 5, "2026-11-15", "2026-12-15", 80000, billedIn("EUR"))
	w.kept(t, ember, 6, "2026-10-15", "2026-11-14", 17000, func(inv *models.Invoice) {
		inv.Status, inv.AmountPaid = models.InvoicePaid, 17000
	})
	w.kept(t, ember, 7, "2026-12-01", "2026-12-31", 30000, func(inv *models.Invoice) {
		inv.Status, inv.Number, inv.SentAt = models.InvoiceDraft, nil, nil
	})
	w.kept(t, kestrel, 8, "2026-11-01", "2026-11-15", 50000)

	got, err := w.svc.Standings(t.Context(), []models.Customer{*harbor, *lakeshore, *ember})
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint64]invoices.Standing{
		// Due today is not late until tomorrow.
		harbor.ID:    {Owed: []invoices.Owed{{Currency: "USD", Total: 145000}}, Overdue: 1},
		lakeshore.ID: {Owed: []invoices.Owed{{Currency: "CAD", Total: 65000}, {Currency: "EUR", Total: 80000}}, Clearing: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if none, err := w.svc.Standings(t.Context(), nil); err != nil || len(none) != 0 {
		t.Errorf("nobody's: %+v, %v", none, err)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	if _, err := w.svc.Standings(t.Context(), []models.Customer{*harbor}); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "find what the customers owe") {
		t.Fatalf("with the database failing: %v", err)
	}
}
