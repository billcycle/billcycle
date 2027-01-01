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
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/testsupport"
)

// revenueWorld is a year of billing: Harbor & Pine and Kestrel in US
// dollars, Nordlicht in euros.
//
// Harbor & Pine's January invoice was paid by check ten days on; March's
// took a late fee and is part paid by a bank transfer; June's was paid by a
// card refunded since, which left it owed again. Kestrel's June invoice was
// paid by autopay on the day; December's is owed, and so is one dated after
// Christmas; last December's was paid on January 5. A bank payment cleared
// in December, four days after it started, and another is still clearing. A
// void invoice and a draft bill nothing.
func revenueWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "USD")
	kestrel := w.customer(t, "Kestrel Law", "USD")
	nordlicht := w.customer(t, "Nordlicht GmbH", "EUR")

	jan := w.bill(t, harbor, "2026-01-10", 100000, paidOn("2026-01-20"))
	w.to(t, w.pay(t, harbor, "2026-01-20", 100000), 100000, jan)
	mar := w.bill(t, harbor, "2026-03-05", 50000, lateFee(2500), partPaid(20000))
	w.to(t, w.pay(t, harbor, "2026-04-01", 20000, method(models.MethodTransfer)), 20000, mar)
	jun := w.bill(t, harbor, "2026-06-25", 15000)
	w.to(t, w.pay(t, harbor, "2026-07-01", 15000, method(models.MethodCard), status(models.PaymentRefunded)), 15000, jun)
	w.bill(t, harbor, "2026-02-01", 9000, voided)
	w.bill(t, harbor, "2026-12-15", 7000, drafted)

	auto := w.bill(t, kestrel, "2026-06-15", 30000, paidOn("2026-06-15"))
	w.to(t, w.pay(t, kestrel, "2026-06-15", 30000, autopaid), 30000, auto)
	w.bill(t, kestrel, "2026-12-01", 40000)
	w.bill(t, kestrel, "2026-12-28", 12000)
	old := w.bill(t, kestrel, "2025-12-20", 10000, paidOn("2026-01-05"))
	w.to(t, w.pay(t, kestrel, "2026-01-05", 10000), 10000, old)
	w.pay(t, kestrel, "2026-11-28", 8000, cleared("2026-12-02"))
	w.pay(t, kestrel, "2026-12-18", 5000, method(models.MethodBankAccount), status(models.PaymentPending))

	eur := w.bill(t, nordlicht, "2026-05-05", 70000, paidOn("2026-05-20"))
	w.to(t, w.pay(t, nordlicht, "2026-05-20", 70000, method(models.MethodTransfer)), 70000, eur)
	return w
}

// months is what a report's months billed and collected, as text, leaving
// out those with nothing.
func months(ms []reports.Month) string {
	var out []string
	for _, m := range ms {
		if m.Billed != 0 || m.Collected != 0 {
			out = append(out, fmt.Sprintf("%s %d/%d", m.Month, m.Billed, m.Collected))
		}
	}
	return strings.Join(out, ", ")
}

// Revenue is what was billed in the period, late fees in and voids out, and
// what came in on its days, a refunded payment counted and one clearing not,
// each by month; what is still open on the period's invoices; the days the
// invoices paid in it took, autopay's left out; and the customers billed the
// most, with what they owe now. Each currency is reported apart.
func TestRevenue(t *testing.T) {
	w := revenueWorld(t)

	r, err := w.svc.Revenue(t.Context(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Billed != (reports.Sum{Amount: 249500, Count: 6}) || r.Collected != (reports.Sum{Amount: 183000, Count: 6}) ||
		r.Open != 99500 || r.DaysToPay == nil || *r.DaysToPay != 13 {
		t.Fatalf("Revenue = billed %+v, collected %+v, open %d, days %v", r.Billed, r.Collected, r.Open, r.DaysToPay)
	}
	if got, want := months(r.Months),
		"2026-01 100000/110000, 2026-03 52500/0, 2026-04 0/20000, 2026-06 45000/30000, 2026-07 0/15000, "+
			"2026-12 52000/8000"; got != want {
		t.Fatalf("months = %s, want %s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", r.Top),
		"[{Slug:harbor-pine-dental Name:Harbor & Pine Dental Invoices:3 Billed:167500 Open:47500} "+
			"{Slug:kestrel-law Name:Kestrel Law Invoices:3 Billed:82000 Open:52000}]"; got != want {
		t.Fatalf("top = %s, want %s", got, want)
	}

	r, err = w.svc.Revenue(t.Context(), "", "EUR")
	if err != nil || r.Billed != (reports.Sum{Amount: 70000, Count: 1}) || r.Collected.Amount != 70000 ||
		r.Open != 0 || *r.DaysToPay != 15 || len(r.Top) != 1 || r.Top[0].Name != "Nordlicht GmbH" {
		t.Fatalf("Revenue in euros = %+v, %v", r, err)
	}

	r, err = w.svc.Revenue(t.Context(), "last-year", "")
	if err != nil || r.Billed != (reports.Sum{Amount: 10000, Count: 1}) || r.Collected.Count != 0 || r.Open != 0 ||
		r.DaysToPay != nil || months(r.Months) != "2025-12 10000/0" {
		t.Fatalf("last year's revenue = %+v, %v", r, err)
	}

	r, err = w.svc.Revenue(t.Context(), "this-quarter", "")
	if err != nil || r.Billed.Amount != 52000 || r.Collected.Amount != 8000 || r.Open != 52000 ||
		r.DaysToPay != nil || len(r.Months) != 3 {
		t.Fatalf("this quarter's revenue = %+v, %v", r, err)
	}
}

// Top customers lists eight, the most billed first, and of two billed the
// same, the first by name.
func TestTopCustomers(t *testing.T) {
	w := newWorld(t)
	for i := range 10 {
		c := w.customer(t, fmt.Sprintf("Customer %02d", i), "USD")
		w.bill(t, c, "2026-03-01", int64(1000*(i/2+1)))
	}
	r, err := w.svc.Revenue(t.Context(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range r.Top {
		names = append(names, c.Name[len("Customer "):])
	}
	if got := strings.Join(names, " "); got != "08 09 06 07 04 05 02 03" {
		t.Fatalf("top = %s", got)
	}
}

// The year turns at midnight where the business is: on New Year's Eve in
// Vermont, already the next day in UTC, the year is still the old one, and
// its last day is in it; an hour after midnight there, the new one has begun.
func TestTheYearTurnsWhereTheBusinessIs(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Harbor & Pine Dental", "USD")
	w.bill(t, c, "2025-12-31", 100)
	w.bill(t, c, "2026-01-01", 200)
	w.bill(t, c, "2026-12-31", 400)
	w.bill(t, c, "2027-01-01", 800)
	w.pay(t, c, "2025-12-31", 10)
	w.pay(t, c, "2026-01-01", 20)
	w.pay(t, c, "2026-12-31", 40)

	tests := []struct {
		name              string
		clock             time.Time
		period            string
		billed, collected int64
	}{
		{"this year on New Year's Eve", time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC), "", 600, 60},
		{"this year on New Year's Day", time.Date(2027, 1, 1, 5, 30, 0, 0, time.UTC), "", 800, 0},
		{"last year on New Year's Day", time.Date(2027, 1, 1, 5, 30, 0, 0, time.UTC), "last-year", 600, 60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w.clock = tt.clock
			r, err := w.svc.Revenue(t.Context(), tt.period, "")
			if err != nil || r.Billed.Amount != tt.billed || r.Collected.Amount != tt.collected {
				t.Fatalf("billed %d, collected %d, %v; want %d and %d",
					r.Billed.Amount, r.Collected.Amount, err, tt.billed, tt.collected)
			}
		})
	}
}

// An invoice paid before the day it is dated took no days to be paid.
func TestPaidAheadTakesNoDays(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Harbor & Pine Dental", "USD")
	ahead := w.bill(t, c, "2026-03-10", 1000, paidOn("2026-03-01"))
	w.to(t, w.pay(t, c, "2026-03-01", 1000), 1000, ahead)
	later := w.bill(t, c, "2026-03-10", 1000, paidOn("2026-03-15"))
	w.to(t, w.pay(t, c, "2026-03-15", 1000), 1000, later)
	r, err := w.svc.Revenue(t.Context(), "", "")
	if err != nil || r.DaysToPay == nil || *r.DaysToPay != 2.5 {
		t.Fatalf("DaysToPay = %v, %v; want 2.5", r.DaysToPay, err)
	}
}

// An invoice paid in the period whose days cannot be read is an error that
// says which.
func TestDaysThatCannotBeRead(t *testing.T) {
	for _, tt := range []struct{ issued, paid, want string }{
		{"soon", "2026-03-01", "read the day an invoice is dated"},
		{"2026-03-01", "2026-01-9", "read the day an invoice was paid"},
	} {
		t.Run(tt.want, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Harbor & Pine Dental", "USD")
			i := w.bill(t, c, "2026-03-01", 1000, paidOn("2026-03-01"), func(i *models.Invoice) {
				i.IssuedOn, i.PaidOn = tt.issued, tt.paid
			})
			w.to(t, w.pay(t, c, "2026-03-01", 1000), 1000, i)
			if _, err := w.svc.Revenue(t.Context(), "", ""); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

// Each read that fails says what it was reading.
func TestRevenueThatCannotBeRead(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the currencies", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the currencies billed in"},
		{"what was billed", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, "find the invoices billed"},
		{"what came in", testsupport.Fault{Op: testsupport.Row, Table: "payments"}, "find the money received"},
		{"what is owed", testsupport.Fault{Op: testsupport.Row, Table: "invoices", After: 1}, "find the invoices owed"},
		{"the invoices paid", testsupport.Fault{Op: testsupport.Row, Table: "invoices", After: 2}, "find the invoices paid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := revenueWorld(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Revenue(t.Context(), "", ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
