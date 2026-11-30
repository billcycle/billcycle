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
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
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

// byLocation is a business in New York that charges each customer the
// rates where they are, with prices before tax and tax rounded on the total.
// Its invoices are numbered INV-2026-0001 and on, and say how to reach it.
func byLocation() *rules {
	return &rules{v: settings.Values{
		General: settings.General{
			BusinessName: "Fjord Works", LegalName: "Fjord Works LLC", Address: "200 Main Street\nSpringfield, VT 05156",
			TaxNumber: "83-1234567", BillingEmail: "billing@fjordworks.example", Phone: "(802) 555-0100",
			Currency: "USD", Language: "en", TimeZone: "America/New_York", DateFormat: "month_day_year",
		},
		Taxes: settings.Taxes{By: "location", Prices: "before_tax", Rounding: "total", ShowRates: true},
		Invoicing: settings.Invoicing{
			InvoiceFormat: "INV-{year}-{number}", InvoiceDigits: 4, RestartEachYear: true, PaymentTerms: 30,
			InvoiceNote: "Thank you for your business.", PaymentFormat: "PAY-{year}-{number}", PaymentDigits: 4,
		},
	}}
}

// site is where the tests' links open.
const site = "https://billing.fjordworks.example"

// world is the service over a database of its own, with the tax engine it
// asks for rates.
type world struct {
	db       *gorm.DB
	rules    *rules
	taxes    *taxes.Service
	counters *counters.Service
	links    *links.Service
	sending  invoices.Sending
	svc      *invoices.Service
	keys     *secrets.Secrets
	// payments say what autopay charges now, as they do for main's; with no
	// provider, they offer no way to pay online.
	payments *payments.Service
	// clock is what the services' clock says; a test moves it on.
	clock time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: byLocation(), clock: now}
	clock := func() time.Time { return w.clock }
	w.taxes = taxes.New(gdb, w.rules, taxes.Options{Now: clock}, testsupport.Logger())
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := mail.NewRenderer(site, w.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.keys = keys
	w.counters = counters.New(gdb, w.rules, counters.Options{Now: clock}, testsupport.Logger())
	w.links = links.New(gdb, keys, site, clock, nil)
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	w.sending = invoices.Sending{
		Counters: w.counters, Links: w.links, Documents: docs, Outbox: mail.NewOutbox(keys, renderer, clock),
		Words: renderer, Customers: customers.New(gdb, w.rules, customers.Options{Now: clock}, testsupport.Logger()),
	}
	w.payments = payments.New(gdb, w.rules, w.counters, payments.Receipts{}, payments.Options{Now: clock},
		testsupport.Logger())
	w.svc = invoices.New(gdb, w.rules, w.taxes, w.sending, invoices.Options{Now: clock, Paying: w.payments},
		testsupport.Logger())
	return w
}

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// vermont lists Vermont at 6%, with the 1% Burlington adds, charged from
// today.
func (w *world) vermont(t *testing.T) {
	t.Helper()
	if _, err := w.taxes.AddRegion(t.Context(), sam, taxes.RegionInput{
		Country: "US", Region: "VT", Taxes: []taxes.TaxInput{{Rate: "6", Registration: "SUT-0042871"}},
		Locals: []taxes.LocalInput{{Town: "Burlington", Rate: "1"}},
	}); err != nil {
		t.Fatal(err)
	}
}

// customer adds a customer in the place given, as the customers service
// would have kept them, then changed as each edit says. Their name tells
// them apart.
func (w *world) customer(t *testing.T, name, city, region string, edits ...func(*models.Customer)) *models.Customer {
	t.Helper()
	key := strings.ToLower(strings.NewReplacer(" ", "-", "&", "and").Replace(name))
	c := &models.Customer{
		Slug: key, Name: name, NameKey: strings.ToLower(name), Email: key + "@example.com", EmailKey: key + "@example.com",
		SendTo: []string{}, City: city, Region: region, Country: "US", TermsDays: 30, Currency: "USD",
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

// kestrel is a customer in Burlington, who pays Vermont's rate and the
// town's.
func (w *world) kestrel(t *testing.T) *models.Customer {
	t.Helper()
	return w.customer(t, "Kestrel Law", "Burlington", "VT")
}

// product adds a product to the price list, as the products service would
// have kept it.
func (w *world) product(t *testing.T, slug, name string, price int64, taxable bool) *models.Product {
	t.Helper()
	p := &models.Product{
		Slug: slug, Name: name, NameKey: strings.ToLower(name), Kind: models.ProductService, Unit: "each",
		Price: price, Currency: "USD", Taxable: taxable, CreatedAt: w.clock, UpdatedAt: w.clock,
	}
	if err := w.db.Create(p).Error; err != nil {
		t.Fatalf("add product %s: %v", name, err)
	}
	return p
}

// redesign is a draft for c as the editor would send it: a day's design
// from the price list, two workstations, which are taxed, and 10% off the
// lot. Before tax it comes to 2,196.00, of which 1,116.00 is taxed.
func redesign(c *models.Customer) invoices.Input {
	return invoices.Input{
		Customer: c.Slug, SendTo: []string{"billing@kestrel.example"}, Title: "Website redesign",
		IssuedOn: today, TermsDays: 15,
		Note: "Thank you for your business.",
		Lines: []invoices.LineInput{
			{Product: "design-day", Description: "Design, one day", Quantity: 1000, UnitPrice: 120000},
			{Description: "Desktop workstation", Details: "Two, set up on site.", Quantity: 2000, UnitPrice: 62000, Taxable: true},
			{Kind: models.LineDiscount, Description: "Loyalty discount", DiscountPercent: 10000},
		},
	}
}

// make saves in as a new draft, failing the test if it cannot.
func (w *world) make(t *testing.T, in invoices.Input) *invoices.Draft {
	t.Helper()
	d, err := w.svc.Create(t.Context(), sam, in)
	if err != nil {
		t.Fatalf("make the draft: %v", err)
	}
	return d
}

// entry is an activity entry as a test reads it, its details decoded.
type entry struct {
	Actor    string
	Action   string
	Customer *uint64
	Details  map[string]any
}

// entries are the activity entries, the first first.
func (w *world) entries(t *testing.T) []entry {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]entry, 0, len(rows))
	for _, r := range rows {
		e := entry{Actor: r.ActorName, Action: r.Action, Customer: r.CustomerID}
		if err := json.Unmarshal([]byte(r.Details), &e.Details); err != nil {
			t.Fatalf("entry %d's details: %v", r.ID, err)
		}
		out = append(out, e)
	}
	return out
}

// last is the newest activity entry, failing the test when there is none.
func (w *world) last(t *testing.T) entry {
	t.Helper()
	all := w.entries(t)
	if len(all) == 0 {
		t.Fatal("no activity entries")
	}
	return all[len(all)-1]
}

// said is details as JSON, which compares the way a test reads it.
func said(t *testing.T, details any) string {
	t.Helper()
	b, err := json.Marshal(details)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// saidUTC is a draft as JSON with its times in UTC. PostgreSQL gives a time
// back in the zone the tests run in, which is the same instant written
// another way, and a draft just made carries the clock's own.
func saidUTC(t *testing.T, kept *invoices.Draft) string {
	t.Helper()
	d := *kept
	d.Invoice.CreatedAt = d.Invoice.CreatedAt.UTC()
	d.Invoice.UpdatedAt = d.Invoice.UpdatedAt.UTC()
	d.Customer.CreatedAt = d.Customer.CreatedAt.UTC()
	d.Customer.UpdatedAt = d.Customer.UpdatedAt.UTC()
	if d.Customer.ArchivedAt != nil {
		at := d.Customer.ArchivedAt.UTC()
		d.Customer.ArchivedAt = &at
	}
	return said(t, d)
}

// snapshot is everything the service writes, as text, to tell whether a
// failure changed any of it: the invoices and their parts, the links and
// emails sending makes, the counts that number invoices, and how long the
// trail is.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	var (
		invs     []models.Invoice
		lines    []models.InvoiceLine
		taxes    []models.InvoiceTax
		links    []models.DocumentLink
		emails   []models.Email
		counters []models.Counter
		n        int64
	)
	for _, read := range []error{
		w.db.Order("id").Find(&invs).Error,
		w.db.Order("id").Find(&lines).Error,
		w.db.Order("id").Find(&taxes).Error,
		w.db.Order("id").Find(&links).Error,
		w.db.Order("id").Find(&emails).Error,
		w.db.Order("kind").Find(&counters).Error,
		w.db.Model(&models.Activity{}).Count(&n).Error,
	} {
		if read != nil {
			t.Fatal(read)
		}
	}
	return fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s\n%d entries", said(t, invs), said(t, lines), said(t, taxes),
		said(t, links), said(t, emails), said(t, counters), n)
}

// lineWords are a draft's lines as a test compares them: what each says and
// comes to.
func lineWords(lines []models.InvoiceLine) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, fmt.Sprintf("%d %s %s %d", l.LineNo, l.Kind, l.Description, l.Amount))
	}
	return out
}

// taxWords are a draft's taxes as a test compares them.
func taxWords(ts []models.InvoiceTax) []string {
	out := make([]string, 0, len(ts))
	for _, x := range ts {
		out = append(out, fmt.Sprintf("%d %s %s/%s%s %d on %d = %d", x.LineNo, x.Kind, x.Region, x.Town, x.Name, x.Rate, x.Base, x.Amount))
	}
	return out
}

// refusal is err as the API error it should be, with the field it names.
func refusal(t *testing.T, err error) (*apierr.Error, string) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want an API error", err)
	}
	field, _ := e.Details["field"].(string)
	return e, field
}

// coded reports whether err is the API error with code.
func coded(err error, code apierr.Code) bool {
	e, ok := apierr.As(err)
	return ok && e.Code == code
}
