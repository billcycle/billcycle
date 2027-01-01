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
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/reports"
)

// A period is its days where the business is, whole months of them: this
// year, the last twelve months to the end of this one, this quarter and
// last year. Which year it is turns at midnight in Vermont, not in UTC.
func TestPeriods(t *testing.T) {
	tests := []struct {
		name, period string
		clock        time.Time
		today        string
		from, to     string
		months       int
	}{
		{"this year, by default", "", now, "2026-12-20", "2026-01-01", "2026-12-31", 12},
		{"this year", "this-year", now, "2026-12-20", "2026-01-01", "2026-12-31", 12},
		{"the last 12 months", "last-12-months", time.Date(2027, 3, 10, 15, 0, 0, 0, time.UTC), "2027-03-10",
			"2026-04-01", "2027-03-31", 12},
		{"this quarter", "this-quarter", time.Date(2026, 11, 5, 15, 0, 0, 0, time.UTC), "2026-11-05",
			"2026-10-01", "2026-12-31", 3},
		{"the first quarter", "this-quarter", time.Date(2027, 1, 15, 15, 0, 0, 0, time.UTC), "2027-01-15",
			"2027-01-01", "2027-03-31", 3},
		{"last year", "last-year", now, "2026-12-20", "2025-01-01", "2025-12-31", 12},
		{"New Year's Eve in Vermont, the next day in UTC", "this-year", time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC),
			"2026-12-31", "2026-01-01", "2026-12-31", 12},
		{"New Year's Day in Vermont", "this-year", time.Date(2027, 1, 1, 5, 30, 0, 0, time.UTC), "2027-01-01",
			"2027-01-01", "2027-12-31", 12},
		{"last year on New Year's Day", "last-year", time.Date(2027, 1, 1, 5, 30, 0, 0, time.UTC), "2027-01-01",
			"2026-01-01", "2026-12-31", 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.clock = tt.clock
			r, err := w.svc.Revenue(t.Context(), tt.period, "")
			if err != nil {
				t.Fatal(err)
			}
			p := r.Period
			if r.Today != tt.today || p.From != tt.from || p.To != tt.to || len(p.Months) != tt.months ||
				p.Months[0] != tt.from[:7] || p.Months[len(p.Months)-1] != tt.to[:7] {
				t.Fatalf("today %s, period %+v; want today %s, %s to %s in %d months",
					r.Today, p, tt.today, tt.from, tt.to, tt.months)
			}
			if want := tt.period; want != "" && p.Name != want || want == "" && p.Name != "this-year" {
				t.Fatalf("period named %q", p.Name)
			}
		})
	}
}

// A period that is none of them, and a currency that is none, are refused,
// naming what was asked for.
func TestWhatIsNoReport(t *testing.T) {
	w := newWorld(t)
	_, err := w.svc.Revenue(t.Context(), "this-decade", "")
	refused(t, err, "period")
	_, err = w.svc.Revenue(t.Context(), "", "dollars")
	refused(t, err, "currency")
}

// The currencies a report can be in are the business's, first, even before
// anyone is billed, then every other a customer is billed in, archived or
// not, or an invoice sent or a payment is in, by their codes. A currency is
// asked for in either case, and the business's is the one when none is.
func TestCurrencies(t *testing.T) {
	w := newWorld(t)
	r, err := w.svc.Revenue(t.Context(), "", "")
	if err != nil || r.Currency != "USD" || fmt.Sprint(r.Currencies) != "[USD]" {
		t.Fatalf("currencies of nobody = %s of %v, %v", r.Currency, r.Currencies, err)
	}

	nordlicht := w.customer(t, "Nordlicht GmbH", "EUR")
	archived := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	w.customer(t, "Old Mill Tea Rooms", "GBP", func(c *models.Customer) { c.ArchivedAt = &archived })
	// Nordlicht were billed in Swiss francs, and paid in Danish crowns,
	// before they were billed in euros.
	w.bill(t, nordlicht, "2026-02-01", 10000, func(i *models.Invoice) { i.Currency = "CHF" })
	w.pay(t, nordlicht, "2026-02-03", 10000, func(p *models.Payment) { p.Currency = "DKK" })
	// A draft in yen is not billed yet.
	w.bill(t, nordlicht, "2026-03-01", 10000, drafted, func(i *models.Invoice) { i.Currency = "JPY" })

	for _, asked := range []string{"eur", "EUR", " Eur "} {
		r, err := w.svc.Revenue(t.Context(), "", asked)
		if err != nil || r.Currency != "EUR" || !slices.Equal(r.Currencies, []string{"USD", "CHF", "DKK", "EUR", "GBP"}) {
			t.Fatalf("Revenue in %q = %s of %v, %v", asked, r.Currency, r.Currencies, err)
		}
	}
	// One there is nothing in is reported on as having nothing.
	r, err = w.svc.Revenue(t.Context(), "", "jpy")
	if err != nil || r.Currency != "JPY" || r.Billed.Count != 0 {
		t.Fatalf("Revenue in yen = %+v, %v", r, err)
	}
}

// Where the business names no time zone this server knows, its days are
// UTC's; a service given no clock goes by the database's.
func TestDaysWithoutAZone(t *testing.T) {
	w := newWorld(t)
	w.rules.v.General.TimeZone = "Nowhere/Else"
	w.clock = time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC)
	r, err := w.svc.Revenue(t.Context(), "", "")
	if err != nil || r.Today != "2027-01-01" || r.Period.From != "2027-01-01" {
		t.Fatalf("Revenue without a zone = today %s, from %s, %v", r.Today, r.Period.From, err)
	}

	before := time.Now().UTC().Format(time.DateOnly)
	r, err = reports.New(w.db, w.rules, w.invoices, w.payments, w.taxes, w.projects, w.time, named("stripe"),
		named("paypal"), reports.Options{}).Revenue(t.Context(), "", "")
	after := time.Now().UTC().Format(time.DateOnly)
	if err != nil || r.Today != before && r.Today != after {
		t.Fatalf("Revenue by the database's clock is of %s, %v; want %s", r.Today, err, before)
	}
}
