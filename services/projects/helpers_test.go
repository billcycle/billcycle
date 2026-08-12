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
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: Sunday, December 6, 2026, at ten in the morning
// in Vermont, where the business is.
var now = time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business bills in US dollars, in Vermont.
func business() *rules {
	return &rules{v: settings.Values{
		General: settings.General{BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York"},
	}}
}

// world is a service over a database of its own, with a team: Alex, an
// Admin; Sam, in Billing; Priya, on Staff; Lee, a Viewer, who logs no time;
// and Ana, an Admin turned off. The invoices draft what its projects bill,
// and the runs keep how the milestones' run went.
type world struct {
	db       *gorm.DB
	svc      *projects.Service
	invoices *invoices.Service
	jobs     *jobs.Runs
	rules    *rules
	team     map[string]models.Staff
	// clock is what the service's clock says; a test moves it on.
	clock time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: business(), team: map[string]models.Staff{}, clock: now}
	clock := func() time.Time { return w.clock }
	rates := taxes.New(gdb, w.rules, taxes.Options{Now: clock}, testsupport.Logger())
	w.invoices = invoices.New(gdb, w.rules, rates, invoices.Sending{}, invoices.Options{Now: clock},
		testsupport.Logger())
	w.jobs = jobs.New(gdb, jobs.Options{Now: clock}, testsupport.Logger())
	w.svc = projects.New(gdb, w.rules, projects.Options{Now: clock, Invoices: w.invoices, Runs: w.jobs},
		testsupport.Logger())
	for _, m := range []models.Staff{
		{Username: "alex", Name: "Alex Rivera", Role: models.RoleAdmin},
		{Username: "sam", Name: "Sam Ortiz", Role: models.RoleBilling},
		{Username: "priya", Name: "Priya Nair", Role: models.RoleStaff},
		{Username: "lee", Name: "Lee Chen", Role: models.RoleViewer},
		{Username: "ana", Name: "Ana Ruiz", Role: models.RoleAdmin, Disabled: true},
	} {
		m.Email, m.CreatedAt, m.UpdatedAt = m.Username+"@fjordworks.example", now, now
		if err := gdb.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		w.team[m.Username] = m
	}
	return w
}

// as is the member of staff with username as the trail names them.
func (w *world) as(username string) audit.Actor {
	m := w.team[username]
	return audit.Staff(m.ID, m.Name)
}

// id is the ID of the member of staff with username, as the window sends it.
func (w *world) id(username string) *uint64 {
	id := w.team[username].ID
	return &id
}

// customer adds a customer, as the customers service would have kept them,
// billed in US dollars, then changed as each edit says. Their name tells them
// apart.
func (w *world) customer(t *testing.T, name string, edits ...func(*models.Customer)) *models.Customer {
	t.Helper()
	key := strings.ToLower(strings.NewReplacer(" & ", "-", " ", "-", ",", "").Replace(name))
	c := &models.Customer{
		Slug: key, Name: name, NameKey: strings.ToLower(name), Email: key + "@example.com", EmailKey: key + "@example.com",
		SendTo: []string{}, City: "Burlington", Region: "VT", Country: "US", TermsDays: 30, Currency: "USD",
		Language: "en", Since: "2026-01-05", AddedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	for _, edit := range edits {
		edit(c)
	}
	if err := w.db.Create(c).Error; err != nil {
		t.Fatalf("add customer %s: %v", name, err)
	}
	return c
}

// product adds a product to the price list, of the kind given, as the
// products service would have kept it.
func (w *world) product(t *testing.T, name, kind string, price int64) *models.Product {
	t.Helper()
	key := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	p := &models.Product{
		Slug: key, Name: name, NameKey: strings.ToLower(name), Kind: kind, Unit: "hour", Price: price, Currency: "USD",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(p).Error; err != nil {
		t.Fatalf("add product %s: %v", name, err)
	}
	return p
}

// line is a line of a quote: quantity in thousandths of what the product
// is, at a unit price, from the product when there is one.
type line struct {
	kind     string
	product  *models.Product
	desc     string
	quantity int64
	price    int64
}

// quote keeps a quote for c as the quotes service would have sent it,
// waiting on them until the end of December, with lines, then changed as
// each edit says. Its number tells it apart.
func (w *world) quote(t *testing.T, c *models.Customer, number string, lines []line,
	edits ...func(*models.Quote),
) models.Quote {
	t.Helper()
	q := models.Quote{
		CustomerID: c.ID, Number: number, Status: models.QuotePending, Title: "Brand refresh, phase 2",
		IssuedOn: "2026-11-30", ValidUntil: "2026-12-30", Currency: "USD", PreparedByID: w.team["priya"].ID,
		OneTimeAs: models.QuoteOnceInvoice, MonthlyAs: models.QuoteMonthlyOwn, CreatedBy: "Priya Nair",
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	for _, edit := range edits {
		edit(&q)
	}
	if err := w.db.Create(&q).Error; err != nil {
		t.Fatal(err)
	}
	for i, l := range lines {
		row := models.QuoteLine{
			QuoteID: q.ID, LineNo: i + 1, Kind: l.kind, Description: l.desc, Quantity: l.quantity,
			UnitPrice: l.price, Amount: l.quantity * l.price / 1000,
		}
		if l.product != nil {
			row.ProductID = &l.product.ID
		}
		if err := w.db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	return q
}

// cedarQuote is Cedar & Stone's quote for the second phase of their brand:
// 24 hours of web development at $135.00, and a brand guide at $400.00.
func (w *world) cedarQuote(t *testing.T, c *models.Customer, number string,
	edits ...func(*models.Quote),
) models.Quote {
	t.Helper()
	dev := w.product(t, "Web development", models.ProductTime, 13500)
	guide := w.product(t, "Print-ready brand guide", models.ProductService, 40000)
	return w.quote(t, c, number, []line{
		{models.LineItem, dev, "Web development", 24000, 13500},
		{models.LineItem, guide, "Print-ready brand guide", 1000, 40000},
		{models.LineDiscount, nil, "Returning customer", 0, 0},
	}, edits...)
}

// hourly is a project by the hour for c, as the window sends one: Kestrel's
// office move, at $125.00 an hour for 24 hours, due on December 18, led by
// Sam.
func (w *world) hourly(c *models.Customer) projects.Input {
	budget := 24 * 60
	return projects.Input{
		Customer: c.Slug, Name: "Office move, network and phones", Billing: models.ProjectHourly, Rate: 12500,
		BudgetMinutes: &budget, DueOn: "2026-12-18", Lead: w.id("sam"),
	}
}

// fixed is a project at a fixed price for c, as the window sends one:
// Copperline's dashboard, $12,000.00 in three milestones, two of them dated
// and the last waiting for the launch, over a budget of 90 hours.
func (w *world) fixed(c *models.Customer) projects.Input {
	budget := 90 * 60
	return projects.Input{
		Customer: c.Slug, Name: "Fleet dashboard, version 2", Billing: models.ProjectFixed, BudgetMinutes: &budget,
		DueOn: "2027-02-12", Lead: w.id("alex"),
		Milestones: []projects.MilestoneInput{
			{Name: "Design", Amount: 300000, DueOn: "2026-12-15"},
			{Name: "Build", Amount: 600000, DueOn: "2027-01-15"},
			{Name: "Launch", Amount: 300000, WaitsFor: "When it launches"},
		},
	}
}

// internal is the business's own project, as the window sends one.
func (w *world) internal() projects.Input {
	return projects.Input{
		Name: "Moving billing to BillCycle", Billing: models.ProjectInternal, DueOn: "2027-01-01", Lead: w.id("alex"),
	}
}

// add adds in as Alex, failing the test if it cannot.
func (w *world) add(t *testing.T, in projects.Input) *models.Project {
	t.Helper()
	p, err := w.svc.Add(t.Context(), w.as("alex"), in)
	if err != nil {
		t.Fatalf("add %q: %v", in.Name, err)
	}
	return p
}

// get is the project with the ID as its page shows it, failing the test if
// it cannot be read.
func (w *world) get(t *testing.T, id uint64) *projects.One {
	t.Helper()
	one, err := w.svc.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("get project %d: %v", id, err)
	}
	return one
}

// entries are the activity entries, the first first.
func (w *world) entries(t *testing.T) []models.Activity {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// snapshot is everything the service writes, as text, to tell whether a
// failure changed any of it. It is JSON, which writes what a pointer points
// to rather than where.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, rows := range []any{
		&[]models.Project{}, &[]models.ProjectTask{}, &[]models.ProjectMilestone{}, &[]models.CustomValue{},
		&[]models.Activity{}, &[]models.TimeEntry{}, &[]models.Timer{}, &[]models.Invoice{}, &[]models.InvoiceLine{},
	} {
		if err := w.db.Order("id").Find(rows).Error; err != nil {
			t.Fatal(err)
		}
		text, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(text)
		b.WriteByte('\n')
	}
	return b.String()
}

// refused checks that err is a refusal with the code, of the field named
// when there is one, and with the message when one is given.
func refused(t *testing.T, err error, code apierr.Code, field, message string) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok {
		t.Fatalf("err = %v, want a refusal (%s)", err, code)
	}
	if e.Code != code {
		t.Errorf("code = %s (%s), want %s", e.Code, e.Message, code)
	}
	if field != "" {
		if got, _ := e.Details["field"].(string); got != field {
			t.Errorf("field = %q (%s), want %q", got, e.Message, field)
		}
	}
	if message != "" && e.Message != message {
		t.Errorf("message = %q, want %q", e.Message, message)
	}
}

// ptr is a pointer to v.
func ptr[T any](v T) *T { return &v }
