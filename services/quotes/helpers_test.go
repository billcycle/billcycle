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

package quotes_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// site is where the business's BillCycle is, which links start with.
const site = "https://billing.fjordworks.example"

// now is the tests' clock: the afternoon of December 8, 2026 in New York,
// where the business is.
var now = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// today is now's day where the business is.
const today = "2026-12-08"

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business bills in US dollars from New York, and numbers quotes and
// invoices as the settings start.
func business() *rules {
	return &rules{v: settings.Values{
		General: settings.General{
			BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York",
			DateFormat: "month_day_year",
		},
		Invoicing: settings.Invoicing{
			InvoiceFormat: "INV-{year}-{number}", InvoiceDigits: 4, RestartEachYear: true,
			QuoteFormat: "QUO-{year}-{number}", QuoteDigits: 4, QuoteDays: 30, PDFName: "{number} {customer}.pdf",
			PaperSize: "letter",
		},
		Taxes: settings.Taxes{By: "location", ShowRates: true},
	}}
}

// vermont stands in for the tax engine: a customer in Vermont pays the
// state's 6%, and in Woodstock the town's 1% too; anywhere else, none. It
// keeps the days it was asked about.
type vermont struct{ days []string }

func (v *vermont) For(_ context.Context, p taxes.Place, _ bool, day string) (taxes.Result, error) {
	v.days = append(v.days, day)
	if p.Region != "VT" {
		return taxes.Result{Rates: []taxes.Applied{}, None: taxes.NoneNoPlace}, nil
	}
	rates := []taxes.Applied{{Kind: taxes.KindState, Region: "VT", Rate: 6000}}
	if p.City == "Woodstock" {
		rates = append(rates, taxes.Applied{Kind: taxes.KindLocal, Region: "VT", Town: "Woodstock", Rate: 1000})
	}
	return taxes.Result{Rates: rates}, nil
}

// world is the quotes over a database of their own, their lines worked out
// by the invoices, with a team: Sam Ortiz in Billing, whom the tests act as,
// Lee Park on the staff, Vic Moss who only views, and Ana Ruiz, whose
// account is off.
type world struct {
	db    *gorm.DB
	svc   *quotes.Service
	rules *rules
	taxes *vermont
	team  map[string]models.Staff
	links *links.Service
	keys  *secrets.Secrets
	subs  *subscriptions.Service
	bills *invoices.Service
	files *files.Service
	// drawing is what the quotes are drawn by.
	drawing *drawing
	// clock is what the services' clock says; a test moves it on.
	clock time.Time
}

// drawing draws quotes as the documents do, keeping each it was asked to
// draw, so that a test can tell what a PDF was drawn from.
type drawing struct {
	*documents.Service
	asked []documents.Quote
}

func (d *drawing) Quote(q documents.Quote, opt documents.Options) (*documents.File, error) {
	d.asked = append(d.asked, q)
	return d.Service.Quote(q, opt)
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: business(), taxes: &vermont{}, team: map[string]models.Staff{}, clock: now}
	clock := func() time.Time { return w.clock }
	counts := counters.New(gdb, w.rules, counters.Options{Now: clock}, testsupport.Logger())
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	w.keys, err = secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := mail.NewRenderer(site, w.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.links = links.New(gdb, w.keys, site, clock, nil)
	outbox := mail.NewOutbox(w.keys, renderer, clock)
	// The invoices draft and send what a quote bills, as they send any.
	w.bills = invoices.New(gdb, w.rules, w.taxes, invoices.Sending{
		Counters: counts, Links: w.links, Documents: docs, Outbox: outbox, Words: renderer,
	}, invoices.Options{Now: clock}, testsupport.Logger())
	w.subs = subscriptions.New(gdb, w.rules, w.bills, subscriptions.Options{Now: clock, Mailer: outbox},
		testsupport.Logger())
	w.drawing = &drawing{Service: docs}
	w.files = files.New(gdb, files.Options{Now: clock}, testsupport.Logger())
	w.svc = quotes.New(gdb, w.rules, quotes.Needs{
		Lines: w.bills, Counters: counts, Documents: w.drawing, Links: w.links, Outbox: outbox, Words: renderer,
		Subscriptions: w.subs, Invoices: w.bills, Files: w.files,
	}, quotes.Options{Now: clock, AdminPage: site + "/admin", Site: "billing.fjordworks.example"},
		testsupport.Logger())
	for _, m := range []models.Staff{
		{Username: "sam", Name: "Sam Ortiz", Role: models.RoleBilling},
		{Username: "lee", Name: "Lee Park", Role: models.RoleStaff},
		{Username: "vic", Name: "Vic Moss", Role: models.RoleViewer},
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

// customer adds a customer called name, billed in currency, at the slug made
// of name, in city, Vermont, and returns them.
func (w *world) customer(t *testing.T, name, city, currency string) models.Customer {
	t.Helper()
	slug := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	c := models.Customer{
		Slug: slug, Name: name, NameKey: strings.ToLower(name), Contact: "Gerald Park", Email: slug + "@example.com",
		EmailKey: slug + "@example.com", SendTo: []string{slug + "@example.com"}, City: city, Region: "VT",
		Country: "US", TermsDays: 30, Currency: currency, Language: "en", Since: "2026-01-01", AddedBy: "Sam Ortiz",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	// Its contact is one of its people, as every customer's with an address
	// is, so that their switches are theirs.
	if err := people.SetContact(t.Context(), w.db, &c, c.AddedBy, now); err != nil {
		t.Fatal(err)
	}
	return c
}

// product adds a product to the price list, as the products service would
// have kept it.
func (w *world) product(t *testing.T, slug, name string, price int64) models.Product {
	t.Helper()
	p := models.Product{
		Slug: slug, Name: name, NameKey: strings.ToLower(name), Kind: models.ProductService, Unit: "each",
		Price: price, Currency: "USD", Taxable: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// store is a quote for c as the editor would send it, to the owner, whose
// address is typed twice and a blank between: thirty hours of web
// development, which are taxed, 10% off them, and hosting every month.
// Before tax it comes to 3,645.00 once and 150.00 a month.
func store(c models.Customer) quotes.Input {
	return quotes.Input{
		Customer: c.Slug, SendTo: []string{"owner@" + c.Slug + ".example", " ", "Owner@" + c.Slug + ".example"},
		Title: "Online store", IssuedOn: today, ValidUntil: "2027-01-07", Note: "Prices hold for the year.",
		Lines: []invoices.LineInput{
			{Kind: models.LineItem, Description: "Web development", Quantity: 30000, UnitPrice: 13500, Taxable: true},
			{Kind: models.LineDiscount, Description: "Launch discount", DiscountPercent: 10000},
			{Kind: models.LineItem, Description: "Hosting", Quantity: 1000, UnitPrice: 15000, Monthly: true},
		},
	}
}

// create saves in as by, failing the test if it cannot.
func (w *world) create(t *testing.T, by audit.Actor, in quotes.Input) *quotes.One {
	t.Helper()
	o, err := w.svc.Create(t.Context(), by, in)
	if err != nil {
		t.Fatalf("Create(%+v) = %v", in, err)
	}
	return o
}

// stood puts the quote numbered number where it stands, as sending and the
// customer's answer will: no page does yet.
func (w *world) stood(t *testing.T, number, status, validUntil string) {
	t.Helper()
	if err := w.db.Model(&models.Quote{}).Where("number = ?", number).
		Updates(map[string]any{"status": status, "valid_until": validUntil}).Error; err != nil {
		t.Fatal(err)
	}
}

// trail is the trail's entries about quotes, the first first, as
// "action number".
func (w *world) trail(t *testing.T) []string {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Where("subject_kind = ?", models.SubjectQuote).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		var d struct{ Number string }
		if err := json.Unmarshal([]byte(r.Details), &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, r.Action+" "+d.Number)
	}
	return out
}

// subscription adds a subscription of c's called name, billing 950.00 every
// month on the 1st from January 1 as the subscriptions would have kept it;
// edit changes it before it is kept.
func (w *world) subscription(t *testing.T, c models.Customer, name string, edit func(*models.Subscription),
) models.Subscription {
	t.Helper()
	next := "2027-01-01"
	sub := models.Subscription{
		CustomerID: c.ID, Name: name, Status: models.SubscriptionActive, Currency: c.Currency, EveryCount: 1,
		EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: "2026-06-01", NextRunOn: &next, TermsDays: 30,
		SendItself: true, Amount: 95000, Monthly: 95000, CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
		Runs: 6,
	}
	if edit != nil {
		edit(&sub)
	}
	if err := w.db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	line := models.SubscriptionLine{
		SubscriptionID: sub.ID, LineNo: 1, Kind: models.LineItem, Description: name, Quantity: 1000,
		UnitPrice: sub.Amount, Amount: sub.Amount,
	}
	if err := w.db.Create(&line).Error; err != nil {
		t.Fatal(err)
	}
	return sub
}
