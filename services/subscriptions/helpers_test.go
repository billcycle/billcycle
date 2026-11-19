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

package subscriptions_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: ten in the morning on December 8 where the
// business is (New York), the day today is.
var now = time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

const today = "2026-12-08"

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// world is the service over a database of its own, checking lines with the
// invoices' service, which makes, numbers and emails what the runs bill, and
// keeping how the runs went.
type world struct {
	db       *gorm.DB
	rules    *rules
	svc      *subscriptions.Service
	invoices *invoices.Service
	// payments say what autopay charges now, as they do for main's.
	payments *payments.Service
	jobs     *jobs.Runs
	// keys seal what each email queued is written with, as the outbox does.
	keys *secrets.Secrets
	// clock is what the services' clock says; a test moves it on.
	clock time.Time
}

// site is where the tests' links open.
const site = "https://billing.fjordworks.example"

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, clock: now, rules: &rules{v: settings.Values{
		General: settings.General{BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York"},
		Taxes:   settings.Taxes{By: "location", Prices: "before_tax", Rounding: "total"},
		Invoicing: settings.Invoicing{
			InvoiceFormat: "INV-{year}-{number}", InvoiceDigits: 4, RestartEachYear: true, PaymentTerms: 30,
		},
	}}}
	clock := func() time.Time { return w.clock }
	tx := taxes.New(gdb, w.rules, taxes.Options{Now: clock}, testsupport.Logger())
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	w.keys = keys
	renderer, err := mail.NewRenderer(site, w.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	counts := counters.New(gdb, w.rules, counters.Options{Now: clock}, testsupport.Logger())
	sending := invoices.Sending{
		Counters: counts, Links: links.New(gdb, keys, site, clock, nil), Documents: docs,
		Outbox: mail.NewOutbox(keys, renderer, clock),
		Words:  renderer, Customers: customers.New(gdb, w.rules, customers.Options{Now: clock}, testsupport.Logger()),
	}
	w.payments = payments.New(gdb, w.rules, counts, payments.Receipts{}, payments.Options{Now: clock},
		testsupport.Logger())
	w.invoices = invoices.New(gdb, w.rules, tx, sending, invoices.Options{Now: clock, Paying: w.payments},
		testsupport.Logger())
	w.jobs = jobs.New(gdb, jobs.Options{Now: clock}, testsupport.Logger())
	w.svc = subscriptions.New(gdb, w.rules, w.invoices, subscriptions.Options{
		Now: clock, Runs: w.jobs, Mailer: sending.Outbox, Autopay: w.payments, PortalPage: site,
		AdminPage: site + "/admin",
	}, testsupport.Logger())
	return w
}

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// customer adds a customer, as the customers service would have kept them,
// then changed as each edit says. Their name tells them apart.
func (w *world) customer(t *testing.T, name string, edits ...func(*models.Customer)) *models.Customer {
	t.Helper()
	key := strings.ToLower(strings.NewReplacer(" ", "-", "&", "and").Replace(name))
	c := &models.Customer{
		Slug: key, Name: name, NameKey: strings.ToLower(name), Email: key + "@example.com", EmailKey: key + "@example.com",
		SendTo: []string{}, City: "Portland", Region: "ME", Country: "US", TermsDays: 30, Currency: "USD",
		Language: "en", Since: today, AddedBy: "Sam Ortiz", CreatedAt: w.clock, UpdatedAt: w.clock,
	}
	for _, edit := range edits {
		edit(c)
	}
	if err := w.db.Create(c).Error; err != nil {
		t.Fatalf("add customer %s: %v", name, err)
	}
	return c
}

// product adds a product to the price list, as the products service would
// have kept it.
func (w *world) product(t *testing.T, slug, name string, price int64) *models.Product {
	t.Helper()
	p := &models.Product{
		Slug: slug, Name: name, NameKey: strings.ToLower(name), Kind: models.ProductRecurring, Unit: "month",
		Price: price, Currency: "USD", CreatedAt: w.clock, UpdatedAt: w.clock,
	}
	if err := w.db.Create(p).Error; err != nil {
		t.Fatalf("add product %s: %v", name, err)
	}
	return p
}

// care is a subscription for c as the editor would send it: website care
// from the price list each month on the 1st, from January 1, with an hour of
// changes, 5% off the lot. Each invoice comes to $950.00 before tax.
func care(c *models.Customer) subscriptions.Input {
	return subscriptions.Input{
		Customer: c.Slug, Name: "Managed IT & website care",
		Lines: []invoices.LineInput{
			{Product: "web-care", Description: "Website care, {month} {year}", Quantity: 1000, UnitPrice: 90000},
			{Description: "Changes", Details: "An hour a month.", Quantity: 1000, UnitPrice: 10000, Taxable: true},
			{Kind: models.LineDiscount, Description: "Loyalty discount", DiscountPercent: 5000},
		},
		EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: "2027-01-01", TermsDays: 30,
		SendItself: true,
	}
}

// make saves in as a new subscription, failing the test if it cannot.
func (w *world) make(t *testing.T, in subscriptions.Input) *subscriptions.One {
	t.Helper()
	one, err := w.svc.Make(t.Context(), sam, in)
	if err != nil {
		t.Fatalf("make the subscription: %v", err)
	}
	return one
}

// set changes sub's row as BillCycle would have, for a test to find it in
// another state than a new one's.
func (w *world) set(t *testing.T, sub models.Subscription, column string, value any) {
	t.Helper()
	if err := w.db.Model(&sub).Update(column, value).Error; err != nil {
		t.Fatal(err)
	}
}

// entry is an activity entry as a test reads it, its details decoded.
type entry struct {
	Actor    string
	Action   string
	Customer *uint64
	Kind     string
	Subject  *uint64
	Details  map[string]any
}

// last is the newest activity entry, failing the test when there is none.
func (w *world) last(t *testing.T) entry {
	t.Helper()
	var a models.Activity
	if err := w.db.Order("id DESC").Take(&a).Error; err != nil {
		t.Fatalf("read the last entry: %v", err)
	}
	e := entry{Actor: a.ActorName, Action: a.Action, Customer: a.CustomerID, Kind: a.SubjectKind, Subject: a.SubjectID}
	if err := json.Unmarshal([]byte(a.Details), &e.Details); err != nil {
		t.Fatalf("read the entry's details: %v", err)
	}
	return e
}

// entries is how many activity entries there are.
func (w *world) entries(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.Activity{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// said is v as JSON, for a test to compare in one line.
func said(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// refusal is err as the API error it must be, and the field it names.
func refusal(t *testing.T, err error) (*apierr.Error, string) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("got %v, want a refusal", err)
	}
	field, _ := e.Details["field"].(string)
	return e, field
}

// lineWords are a subscription's lines as a test compares them.
func lineWords(lines []models.SubscriptionLine) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, fmt.Sprintf("%d %s %q %d×%d %d", l.LineNo, l.Kind, l.Description, l.Quantity, l.UnitPrice, l.Amount))
	}
	return out
}
