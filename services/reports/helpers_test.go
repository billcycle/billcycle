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
	"regexp"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/services/timekeeping"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: Sunday, December 20, 2026, at ten in the morning
// in Vermont, where the business is.
var now = time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business bills in US dollars, from Vermont, taxing by where each customer
// is.
func business() *rules {
	return &rules{v: settings.Values{
		General: settings.General{
			BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York",
		},
		Taxes: settings.Taxes{By: "location", Counts: "paid"},
	}}
}

// world is a service over a database of its own, whose records a test makes
// row by row, as the services that keep them would have left them.
type world struct {
	db    *gorm.DB
	svc   *reports.Service
	rules *rules
	// invoices, payments, taxes, projects and time are the services the
	// reports read through.
	invoices *invoices.Service
	payments *payments.Service
	taxes    *taxes.Service
	projects *projects.Service
	time     *timekeeping.Service
	// clock is what the service's clock says; a test moves it.
	clock time.Time
	// bills and pays are how many invoices and payments there are, which
	// number the next.
	bills, pays int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: business(), clock: now}
	clock := func() time.Time { return w.clock }
	w.invoices = invoices.New(gdb, w.rules, nil, invoices.Sending{}, invoices.Options{Now: clock},
		testsupport.Logger())
	w.payments = payments.New(gdb, w.rules, nil, payments.Receipts{}, payments.Options{Now: clock},
		testsupport.Logger())
	w.taxes = taxes.New(gdb, w.rules, taxes.Options{Now: clock}, testsupport.Logger())
	w.projects = projects.New(gdb, w.rules, projects.Options{Now: clock}, testsupport.Logger())
	w.time = timekeeping.New(gdb, w.rules, nil, timekeeping.Options{Now: clock}, testsupport.Logger())
	w.svc = reports.New(gdb, w.rules, w.invoices, w.payments, w.taxes, w.projects, w.time, named("stripe"),
		named("paypal"), reports.Options{Now: clock})
	return w
}

// named is a payment provider by its name.
type named string

func (n named) Name() string { return string(n) }

// nonWord is what a name's slug leaves out.
var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

// customer adds a customer named name, billed in currency, in Burlington,
// Vermont, as edits change them.
func (w *world) customer(t *testing.T, name, currency string, edits ...func(*models.Customer)) models.Customer {
	t.Helper()
	slug := strings.Trim(nonWord.ReplaceAllString(strings.ToLower(name), "-"), "-")
	c := models.Customer{
		Slug: slug, Name: name, NameKey: strings.ToLower(name), Email: slug + "@example.com",
		EmailKey: slug + "@example.com", SendTo: []string{}, City: "Burlington", Region: "VT", Country: "US",
		TermsDays: 30, Currency: currency, Language: "en", Since: "2026-01-01", AddedBy: "Sam Ortiz",
		CreatedAt: now, UpdatedAt: now,
	}
	for _, edit := range edits {
		edit(&c)
	}
	if err := w.db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

// bill sends c an invoice of total dated issued, due thirty days later and
// owed in full, as edits change it; and numbers it in turn.
func (w *world) bill(t *testing.T, c models.Customer, issued string, total int64,
	edits ...func(*models.Invoice),
) models.Invoice {
	t.Helper()
	w.bills++
	number := fmt.Sprintf("INV-2026-%04d", w.bills)
	day, err := time.Parse(time.DateOnly, issued)
	if err != nil {
		t.Fatal(err)
	}
	i := models.Invoice{
		CustomerID: c.ID, Status: models.InvoiceDue, Number: &number, Title: "Work " + number, IssuedOn: issued,
		TermsDays: 30, DueOn: day.AddDate(0, 0, 30).Format(time.DateOnly), Currency: c.Currency, SendTo: []string{},
		Subtotal: total, Total: total, CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	for _, edit := range edits {
		edit(&i)
	}
	if err := w.db.Create(&i).Error; err != nil {
		t.Fatal(err)
	}
	return i
}

// paidOn is an invoice paid in full, the last of it on day.
func paidOn(day string) func(*models.Invoice) {
	return func(i *models.Invoice) {
		i.Status, i.AmountPaid, i.PaidOn = models.InvoicePaid, i.Total, day
	}
}

// partPaid is an invoice amount of which is paid.
func partPaid(amount int64) func(*models.Invoice) {
	return func(i *models.Invoice) { i.AmountPaid = amount }
}

// dueOn is an invoice due on day.
func dueOn(day string) func(*models.Invoice) {
	return func(i *models.Invoice) { i.DueOn = day }
}

// voided is an invoice voided since it went out.
func voided(i *models.Invoice) { i.Status = models.InvoiceVoid }

// drafted is an invoice not sent yet, which has no number.
func drafted(i *models.Invoice) { i.Status, i.Number = models.InvoiceDraft, nil }

// lateFee is an invoice whose late fees standing add fees to its total.
func lateFee(fees int64) func(*models.Invoice) {
	return func(i *models.Invoice) { i.AmountFees, i.Total = fees, i.Total+fees }
}

// pay records a payment of amount from c, received on day, by check, as
// edits change it; and numbers it in turn.
func (w *world) pay(t *testing.T, c models.Customer, day string, amount int64,
	edits ...func(*models.Payment),
) models.Payment {
	t.Helper()
	w.pays++
	p := models.Payment{
		Number: fmt.Sprintf("PAY-2026-%04d", w.pays), CustomerID: c.ID, Status: models.PaymentSucceeded,
		Method: models.MethodCheck, Amount: amount, Currency: c.Currency, ReceivedOn: day, RecordedBy: "Sam Ortiz",
		CreatedAt: now, UpdatedAt: now,
	}
	for _, edit := range edits {
		edit(&p)
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// to records that p paid amount of each invoice of i, as it came in.
func (w *world) to(t *testing.T, p models.Payment, amount int64, i ...models.Invoice) {
	t.Helper()
	for _, inv := range i {
		if err := w.db.Create(&models.PaymentAllocation{PaymentID: p.ID, InvoiceID: inv.ID, Amount: amount}).
			Error; err != nil {
			t.Fatal(err)
		}
	}
}

// status is a payment in the state given.
func status(s string) func(*models.Payment) {
	return func(p *models.Payment) { p.Status = s }
}

// method is a payment that came the way given.
func method(m string) func(*models.Payment) {
	return func(p *models.Payment) { p.Method = m }
}

// cleared is a bank payment through the provider that cleared on day.
func cleared(day string) func(*models.Payment) {
	return func(p *models.Payment) {
		p.Method, p.Provider, p.ClearedOn = models.MethodBankAccount, "stripe", day
	}
}

// autopaid is a card payment autopay charged through the provider.
func autopaid(p *models.Payment) {
	p.Method, p.Provider, p.Autopay = models.MethodCard, "stripe", true
}

// refused fails the test unless err is a validation of field.
func refused(t *testing.T, err error, field string) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Code != apierr.CodeValidation {
		t.Fatalf("error = %v, want a validation", err)
	}
	if got, _ := e.Details["field"].(string); got != field {
		t.Fatalf("refused field %q, want %q", got, field)
	}
}
