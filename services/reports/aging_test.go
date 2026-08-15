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

package reports_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/testsupport"
)

// agingWorld owes on December 20, 2026: Harbor & Pine an invoice not yet
// due, one due today, one a day late, one 30 days and one 31; Kestrel one
// 60 days late, one 61 days late part paid, one 90 and one 91; Mapleton one
// not yet due for more than any; and Nordlicht one in euros, 100 days late.
// Invoices paid, voided or not sent owe nothing.
func agingWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "USD")
	kestrel := w.customer(t, "Kestrel Law", "USD")
	mapleton := w.customer(t, "Mapleton Library Foundation", "USD")
	nordlicht := w.customer(t, "Nordlicht GmbH", "EUR")
	for _, i := range []struct {
		c     models.Customer
		due   string
		total int64
		edits []func(*models.Invoice)
	}{
		{harbor, "2026-12-25", 10000, nil},
		{harbor, "2026-12-20", 5000, nil},
		{harbor, "2026-12-19", 3000, nil},
		{harbor, "2026-11-20", 2000, nil},
		{harbor, "2026-11-19", 4000, nil},
		{kestrel, "2026-10-21", 6000, nil},
		{kestrel, "2026-10-20", 7000, []func(*models.Invoice){partPaid(1000)}},
		{kestrel, "2026-09-21", 8000, nil},
		{kestrel, "2026-09-20", 9000, nil},
		{mapleton, "2027-01-10", 20000, nil},
		{nordlicht, "2026-09-11", 50000, nil},
		{harbor, "2026-08-01", 1000, []func(*models.Invoice){paidOn("2026-08-02")}},
		{harbor, "2026-08-01", 1000, []func(*models.Invoice){voided}},
		{harbor, "2026-08-01", 1000, []func(*models.Invoice){drafted}},
	} {
		w.bill(t, i.c, "2026-06-01", i.total, append(i.edits, dueOn(i.due))...)
	}
	return w
}

// Aging adds up what is owed today in each of home's spans, an invoice due
// today not yet overdue; lists what is overdue, the longest first, with how
// many days; and adds up each customer's, the most overdue first. Its totals
// are what the invoices' own sums say is owed and overdue.
func TestAging(t *testing.T) {
	w := agingWorld(t)
	a, err := w.svc.Aging(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if want := [reports.Spans]reports.Sum{{35000, 3}, {5000, 2}, {10000, 2}, {14000, 2}, {9000, 1}}; a.Spans != want ||
		a.Outstanding != (reports.Sum{Amount: 73000, Count: 10}) || a.Overdue != (reports.Sum{Amount: 38000, Count: 7}) ||
		a.Today != "2026-12-20" || a.Currency != "USD" || a.Period.Name != "" {
		t.Fatalf("Aging = spans %v, outstanding %+v, overdue %+v, of %+v", a.Spans, a.Outstanding, a.Overdue, a.Of)
	}
	var late []string
	for _, l := range a.Late {
		late = append(late, fmt.Sprintf("%s %s %s %s %d %d", l.Number, l.Title, l.Slug, l.DueOn, l.Days, l.Balance))
	}
	if got, want := strings.Join(late, "\n"), strings.Join([]string{
		"INV-2026-0009 Work INV-2026-0009 kestrel-law 2026-09-20 91 9000",
		"INV-2026-0008 Work INV-2026-0008 kestrel-law 2026-09-21 90 8000",
		"INV-2026-0007 Work INV-2026-0007 kestrel-law 2026-10-20 61 6000",
		"INV-2026-0006 Work INV-2026-0006 kestrel-law 2026-10-21 60 6000",
		"INV-2026-0005 Work INV-2026-0005 harbor-pine-dental 2026-11-19 31 4000",
		"INV-2026-0004 Work INV-2026-0004 harbor-pine-dental 2026-11-20 30 2000",
		"INV-2026-0003 Work INV-2026-0003 harbor-pine-dental 2026-12-19 1 3000",
	}, "\n"); got != want {
		t.Fatalf("late =\n%s\nwant\n%s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", a.Customers),
		"[{Slug:kestrel-law Name:Kestrel Law Spans:[0 0 6000 14000 9000] Overdue:29000 Total:29000} "+
			"{Slug:harbor-pine-dental Name:Harbor & Pine Dental Spans:[15000 5000 4000 0 0] Overdue:9000 Total:24000} "+
			"{Slug:mapleton-library-foundation Name:Mapleton Library Foundation Spans:[20000 0 0 0 0] Overdue:0 "+
			"Total:20000}]"; got != want {
		t.Fatalf("customers =\n%s\nwant\n%s", got, want)
	}

	outstanding, err := w.invoices.Outstanding(t.Context())
	if err != nil || outstanding[0].Currency != "USD" || outstanding[0].Total != a.Outstanding.Amount {
		t.Fatalf("the invoices say %+v is outstanding, %v", outstanding, err)
	}
	overdue, err := w.invoices.Overdue(t.Context())
	if err != nil || overdue.Totals[1].Currency != "USD" || overdue.Totals[1].Total != a.Overdue.Amount {
		t.Fatalf("the invoices say %+v is overdue, %v", overdue, err)
	}

	a, err = w.svc.Aging(t.Context(), "eur")
	if err != nil || a.Spans[4] != (reports.Sum{Amount: 50000, Count: 1}) || len(a.Late) != 1 || a.Late[0].Days != 100 ||
		len(a.Customers) != 1 {
		t.Fatalf("Aging in euros = %+v, %v", a, err)
	}
	_, err = w.svc.Aging(t.Context(), "dollars")
	refused(t, err, "currency")
}

// Of customers as overdue as each other, the one owing more comes first, and
// of those owing the same, the first by name.
func TestAgingCustomersInOrder(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		name  string
		total int64
	}{{"Copperline Logistics", 500}, {"Birchwood Bakery", 900}, {"Alder Accounting", 500}} {
		w.bill(t, w.customer(t, c.name, "USD"), "2026-12-01", c.total, dueOn("2027-01-01"))
	}
	a, err := w.svc.Aging(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range a.Customers {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ", "); got != "Birchwood Bakery, Alder Accounting, Copperline Logistics" {
		t.Fatalf("customers = %s", got)
	}
}

// What is owed and cannot be read is an error that says what.
func TestAgingThatCannotBeRead(t *testing.T) {
	w := newWorld(t)
	w.bill(t, w.customer(t, "Harbor & Pine Dental", "USD"), "2026-12-01", 500, dueOn("soon"))
	if _, err := w.svc.Aging(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "read INV-2026-0001's due date") {
		t.Fatalf("error = %v", err)
	}

	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the currencies", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the currencies billed in"},
		{"what is owed", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, "find the invoices owed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := agingWorld(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Aging(t.Context(), ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
