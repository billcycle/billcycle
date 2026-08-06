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

package projects_test

import (
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/projects"
)

// A project started from a quote takes its items as its first tasks, in
// their order, a discount being none; keeps the product of its line of time,
// whose price the window offered as the rate; and names the quote on the
// trail. The quote stays as it was: approving one starts no project, and
// starting one answers nothing.
func TestStartAProjectFromAQuote(t *testing.T) {
	w := newWorld(t)
	cedar := w.customer(t, "Cedar & Stone Architects")
	q := w.cedarQuote(t, cedar, "QUO-2026-0089")

	in := w.hourly(cedar)
	in.Name, in.Rate, in.Quote = "Brand refresh, phase 2", 13500, q.Number
	p := w.add(t, in)
	one := w.get(t, p.ID)
	var tasks []string
	for _, task := range one.Tasks {
		tasks = append(tasks, task.Name)
		if task.Done || task.SortNo != len(tasks) || !task.CreatedAt.Equal(now) {
			t.Errorf("task %+v, want it to do, in its place, added now", task)
		}
	}
	if !slices.Equal(tasks, []string{"Web development", "Print-ready brand guide"}) {
		t.Errorf("tasks = %q, want the quote's two items", tasks)
	}
	if one.Quote == nil || one.Quote.Number != q.Number || one.Product == nil || one.Product.Name != "Web development" {
		t.Errorf("page: quote %v, product %v; want QUO-2026-0089 and Web development", one.Quote, one.Product)
	}
	rows := w.entries(t)
	if !slices.Contains([]string{rows[0].Details}, `{"billing":"hourly","name":"Brand refresh, phase 2","quote":"QUO-2026-0089"}`) {
		t.Errorf("entry = %s, want the quote named", rows[0].Details)
	}
	var kept models.Quote
	if err := w.db.First(&kept, q.ID).Error; err != nil {
		t.Fatal(err)
	}
	if kept.Status != models.QuotePending {
		t.Errorf("the quote is %s, want it still waiting", kept.Status)
	}
}

// A quote starts a project when it is the customer's, waiting for an answer
// or approved, in their currency, and has started none before.
func TestWhichQuotesStartAProject(t *testing.T) {
	w := newWorld(t)
	cedar := w.customer(t, "Cedar & Stone Architects")
	kestrel := w.customer(t, "Kestrel Law")
	w.cedarQuote(t, cedar, "QUO-2026-0089")
	none := []line{{models.LineItem, nil, "Brand guide", 1000, 40000}}
	w.quote(t, cedar, "QUO-2026-0090", none, func(q *models.Quote) { q.Status = models.QuoteApproved })
	w.quote(t, cedar, "QUO-2026-0091", none, func(q *models.Quote) { q.Status = models.QuoteDraft })
	w.quote(t, cedar, "QUO-2026-0092", none, func(q *models.Quote) { q.Status = models.QuoteDeclined })
	w.quote(t, cedar, "QUO-2026-0093", none, func(q *models.Quote) { q.ValidUntil = "2026-12-05" })
	w.quote(t, cedar, "QUO-2026-0094", none, func(q *models.Quote) { q.Currency = "CAD" })
	w.quote(t, kestrel, "QUO-2026-0095", none)
	tests := []struct {
		quote   string
		message string
	}{
		{"QUO-2026-0089", ""},
		{"QUO-2026-0090", ""},
		{"QUO-2026-0089", "QUO-2026-0089 started the project Brand refresh, phase 2 already."},
		{"QUO-2026-0091", "QUO-2026-0091 is still a draft: a project starts from a quote waiting for an answer, or approved."},
		{"QUO-2026-0092", "QUO-2026-0092 is declined: a project starts from a quote waiting for an answer, or approved."},
		{"QUO-2026-0093", "QUO-2026-0093 is past its date: a project starts from a quote waiting for an answer, or approved."},
		{"QUO-2026-0094", "QUO-2026-0094 is in CAD, and Cedar & Stone Architects is billed in USD."},
		{"QUO-2026-0095", "QUO-2026-0095 is not a quote to Cedar & Stone Architects."},
		{"QUO-2026-0099", "There is no quote QUO-2026-0099."},
	}
	for _, tt := range tests {
		t.Run(tt.quote+" "+tt.message, func(t *testing.T) {
			in := w.hourly(cedar)
			in.Name, in.Quote = "Brand refresh, phase 2", tt.quote
			_, err := w.svc.Add(t.Context(), w.as("priya"), in)
			if tt.message == "" {
				if err != nil {
					t.Fatalf("start from %s: %v", tt.quote, err)
				}
				return
			}
			refused(t, err, apierr.CodeValidation, "quote", tt.message)
		})
	}
}

// The window offers, for the customer chosen, the quotes that may start a
// project, the latest first, each with what it gives: the price and product
// of its first line of time, the hours on all of them to the minute, and its
// items as tasks. One with no line of time offers no rate or budget.
func TestTheQuotesTheWindowOffers(t *testing.T) {
	w := newWorld(t)
	cedar := w.customer(t, "Cedar & Stone Architects")
	w.cedarQuote(t, cedar, "QUO-2026-0089")
	support := w.product(t, "IT support", models.ProductTime, 12500)
	w.quote(t, cedar, "QUO-2026-0096", []line{
		{models.LineItem, support, "Cabling", 2250, 12500},
		{models.LineItem, nil, "", 1000, 100},
		{models.LineItem, support, "Phones", 1333, 11000},
	}, func(q *models.Quote) { q.IssuedOn, q.Status = "2026-12-01", models.QuoteApproved })
	w.quote(t, cedar, "QUO-2026-0097", []line{{models.LineItem, nil, "Brand guide", 1000, 40000}},
		func(q *models.Quote) { q.IssuedOn = "2026-11-02" })
	w.quote(t, cedar, "QUO-2026-0098", nil, func(q *models.Quote) { q.ValidUntil = "2026-12-01" })
	started := w.quote(t, cedar, "QUO-2026-0099", nil)
	in := w.hourly(cedar)
	in.Quote = started.Number
	w.add(t, in)

	ch, err := w.svc.Choices(t.Context(), cedar.Slug)
	if err != nil {
		t.Fatal(err)
	}
	var numbers []string
	for _, q := range ch.Quotes {
		numbers = append(numbers, q.Quote.Number)
	}
	if !slices.Equal(numbers, []string{"QUO-2026-0096", "QUO-2026-0089", "QUO-2026-0097"}) {
		t.Fatalf("quotes offered = %q, want the three that may start one, the latest first", numbers)
	}
	approved, cedarQ, plain := ch.Quotes[0], ch.Quotes[1], ch.Quotes[2]
	// 2.25 and 1.333 hours are 135 and 79.98 minutes: 215 to the minute.
	if approved.Standing != models.QuoteApproved || approved.Rate != 12500 || approved.Product.Name != "IT support" ||
		*approved.BudgetMinutes != 215 || !slices.Equal(approved.Tasks, []string{"Cabling", "Phones"}) {
		t.Errorf("QUO-2026-0096 offers %+v, want $125.00 from IT support for 215 minutes, approved", approved)
	}
	if cedarQ.Standing != models.QuotePending || cedarQ.Rate != 13500 || *cedarQ.BudgetMinutes != 1440 {
		t.Errorf("QUO-2026-0089 offers %+v, want $135.00 for 24 hours, waiting", cedarQ)
	}
	if plain.Rate != 0 || plain.Product != nil || plain.BudgetMinutes != nil {
		t.Errorf("QUO-2026-0097 offers %+v, want no rate, product or budget", plain)
	}
}

// The window offers the customers on the list, each with their currency,
// and who may lead a project: everybody who logs time, by name, and nobody
// turned off. With no customer asked about, it offers no quotes; with one
// nobody has, it is not found.
func TestTheWindowsChoices(t *testing.T) {
	w := newWorld(t)
	w.customer(t, "Kestrel Law")
	w.customer(t, "Copperline Logistics", func(c *models.Customer) { c.Currency = "CAD" })
	w.customer(t, "Old Mill Bakery", func(c *models.Customer) { c.ArchivedAt = &now })
	ch, err := w.svc.Choices(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	var customers, leads []string
	for _, c := range ch.Customers {
		customers = append(customers, c.Name+" "+c.Currency)
	}
	for _, m := range ch.Leads {
		leads = append(leads, m.Name)
	}
	if !slices.Equal(customers, []string{"Copperline Logistics CAD", "Kestrel Law USD"}) {
		t.Errorf("customers = %q, want those on the list, with their currencies", customers)
	}
	if !slices.Equal(leads, []string{"Alex Rivera", "Priya Nair", "Sam Ortiz"}) {
		t.Errorf("leads = %q, want those who log time, by name", leads)
	}
	if ch.Today != "2026-12-06" || ch.Currency != "USD" || len(ch.Quotes) != 0 {
		t.Errorf("today %s, currency %s, %d quotes; want Dec 6, US dollars and none", ch.Today, ch.Currency,
			len(ch.Quotes))
	}
	_, err = w.svc.Choices(t.Context(), "nobody")
	refused(t, err, apierr.CodeNotFound, "", `There is no customer "nobody".`)
}

// The roles whose members may lead a project are those that log time.
func TestLeading(t *testing.T) {
	want := []string{models.RoleAdmin, models.RoleBilling, models.RoleStaff}
	if got := projects.Leading(); !slices.Equal(got, want) {
		t.Errorf("Leading() = %q, want %q", got, want)
	}
}
