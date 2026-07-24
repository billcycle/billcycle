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

package creditnotes_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// site is where the tests' links open.
const site = "https://billing.fjordworks.example"

// now is the tests' clock: the afternoon of December 8, 2026 in New York,
// where the business is.
var now = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business bills in US dollars from New York, and numbers invoices, payments
// and credit notes as the settings start.
func business() *rules {
	return &rules{v: settings.Values{
		General: settings.General{
			BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York",
			DateFormat: "month_day_year",
		},
		Invoicing: settings.Invoicing{
			InvoiceFormat: "INV-{year}-{number}", InvoiceDigits: 4, RestartEachYear: true,
			PaymentFormat: "PAY-{year}-{number}", PaymentDigits: 4,
			CreditNoteFormat: "CN-{year}-{number}", CreditNoteDigits: 4, PDFName: "{number} {customer}.pdf",
		},
	}}
}

// vermont stands in for the tax engine: a customer in Vermont pays the
// state's 6%, and in Woodstock the town's 1% too; one marked exempt, or
// anywhere else, pays none. It keeps the days it was asked about, and fails
// with err when it is set.
type vermont struct {
	days []string
	err  error
}

func (v *vermont) For(_ context.Context, p taxes.Place, exempt bool, day string) (taxes.Result, error) {
	v.days = append(v.days, day)
	switch {
	case v.err != nil:
		return taxes.Result{}, v.err
	case exempt:
		return taxes.Result{Rates: []taxes.Applied{}, None: taxes.NoneExempt}, nil
	case p.Region != "VT":
		return taxes.Result{Rates: []taxes.Applied{}, None: taxes.NoneNoPlace}, nil
	}
	rates := []taxes.Applied{{Kind: taxes.KindState, Region: "VT", Rate: 6000}}
	if p.City == "Woodstock" {
		rates = append(rates, taxes.Applied{Kind: taxes.KindLocal, Region: "VT", Town: "Woodstock", Rate: 1000})
	}
	return taxes.Result{Rates: rates}, nil
}

// world is the credit notes over a database of their own, with the payments
// that hold and spend their credit, the documents that draw them and the
// outbox their email goes out by.
type world struct {
	db    *gorm.DB
	svc   *creditnotes.Service
	pays  *payments.Service
	rules *rules
	taxes *vermont
	keys  *secrets.Secrets
	// clock is what the services' clock says; a test moves it on.
	clock time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	// Whatever a test did, each credit note holds what invoices left of it,
	// to the cent.
	t.Cleanup(func() { notesAddUp(t, gdb) })
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: business(), taxes: &vermont{}, keys: keys, clock: now}
	clock := func() time.Time { return w.clock }
	renderer, err := mail.NewRenderer(site, w.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	outbox := mail.NewOutbox(keys, renderer, clock)
	counts := counters.New(gdb, w.rules, counters.Options{Now: clock}, testsupport.Logger())
	w.pays = payments.New(gdb, w.rules, counts, payments.Receipts{
		Documents: docs, Links: links.New(gdb, keys, site, clock, nil), Outbox: outbox,
	}, payments.Options{Now: clock}, testsupport.Logger())
	w.svc = creditnotes.New(gdb, w.rules, creditnotes.Needs{
		Taxes: w.taxes, Counters: counts, Credit: w.pays, Documents: docs, Outbox: outbox,
	}, creditnotes.Options{Now: clock}, testsupport.Logger())
	return w
}

// notesAddUp fails t for each credit note whose Unused is not its total less
// what invoices took of it, or whose status is not applied once that is
// nothing and open while it is more.
func notesAddUp(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var notes []models.CreditNote
	var shares []models.CreditNoteAllocation
	if err := gdb.Find(&notes).Error; err != nil {
		t.Error(err)
		return
	}
	if err := gdb.Find(&shares).Error; err != nil {
		t.Error(err)
		return
	}
	var refunds []models.Refund
	if err := gdb.Where("credit_note_id IS NOT NULL").Find(&refunds).Error; err != nil {
		t.Error(err)
		return
	}
	took, back := map[uint64]int64{}, map[uint64]int64{}
	for _, s := range shares {
		took[s.CreditNoteID] += s.Amount
	}
	for _, r := range refunds {
		back[*r.CreditNoteID] += r.Amount
	}
	for _, n := range notes {
		if n.Unused != n.Total-took[n.ID]-back[n.ID]-n.TakenBack || n.Total != n.Amount+n.TaxTotal {
			t.Errorf("credit note %s: total %d (%d + %d tax), unused %d, but invoices took %d, %d went back and "+
				"voiding took %d", n.Number, n.Total, n.Amount, n.TaxTotal, n.Unused, took[n.ID], back[n.ID],
				n.TakenBack)
		}
		switch {
		case n.Status == models.CreditNoteVoid && n.Unused == 0 && n.VoidedOn != "":
		case n.Status == models.CreditNoteOpen && n.Unused > 0 && n.VoidedOn == "":
		case n.Unused == 0 && n.VoidedOn == "" && (n.Status == models.CreditNoteApplied && took[n.ID] > 0 ||
			n.Status == models.CreditNoteRefunded && back[n.ID] > 0):
		default:
			t.Errorf("credit note %s holds %d and is %s (voided on %q)", n.Number, n.Unused, n.Status, n.VoidedOn)
		}
	}
}

// customer adds a customer called name, billed in US dollars, at the slug
// made of name, in Woodstock, Vermont, and returns them.
func (w *world) customer(t *testing.T, name string) models.Customer {
	t.Helper()
	slug := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	c := models.Customer{
		Slug: slug, Name: name, NameKey: strings.ToLower(name), Contact: "Gerald Park", Email: slug + "@example.com",
		EmailKey: slug + "@example.com", SendTo: []string{slug + "@example.com", "accounts@" + slug + ".example"},
		City: "Woodstock", Region: "VT", Country: "US", TermsDays: 30, Currency: "USD", Language: "en",
		Since: "2026-01-01", AddedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

// invoice adds a sent invoice to c, numbered number, for total, of which tax
// is tax, and returns it.
func (w *world) invoice(t *testing.T, c models.Customer, number string, total, tax int64) models.Invoice {
	t.Helper()
	inv := models.Invoice{
		CustomerID: c.ID, Status: models.InvoiceDue, Number: &number, Title: "Work for " + number,
		IssuedOn: "2026-11-01", TermsDays: 30, DueOn: "2026-12-01", Currency: c.Currency, SendTo: c.SendTo,
		Subtotal: total - tax, TaxTotal: tax, Total: total, CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&inv).Error; err != nil {
		t.Fatal(err)
	}
	return inv
}

// reread is inv as it stands now.
func (w *world) reread(t *testing.T, inv models.Invoice) models.Invoice {
	t.Helper()
	var out models.Invoice
	if err := w.db.Take(&out, inv.ID).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// subscription adds an active subscription to c, billing amount before tax,
// whose next run is on next, and returns it.
func (w *world) subscription(t *testing.T, c models.Customer, amount int64, next string) models.Subscription {
	t.Helper()
	sub := models.Subscription{
		CustomerID: c.ID, Name: "Website care", Status: models.SubscriptionActive, Currency: c.Currency,
		EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: "2026-01-01", NextRunOn: &next,
		TermsDays: 30, Amount: amount, Monthly: amount, CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	return sub
}

// issue issues in, failing the test if it cannot.
func (w *world) issue(t *testing.T, in creditnotes.Input) *creditnotes.One {
	t.Helper()
	o, err := w.svc.Issue(t.Context(), sam, in)
	if err != nil {
		t.Fatalf("Issue(%+v) = %v", in, err)
	}
	return o
}

// mailed is an email in the outbox as a test reads it, with what its template
// is given opened.
type mailed struct {
	models.Email
	Params map[string]any
}

// outbox is every email queued, the first first.
func (w *world) outbox(t *testing.T) []mailed {
	t.Helper()
	var rows []models.Email
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]mailed, 0, len(rows))
	for _, r := range rows {
		raw, err := w.keys.OpenParams(r.ParamsSealed)
		if err != nil {
			t.Fatalf("open email %d's parameters: %v", r.ID, err)
		}
		m := mailed{Email: r}
		if err := json.Unmarshal(raw, &m.Params); err != nil {
			t.Fatalf("email %d's parameters: %v", r.ID, err)
		}
		out = append(out, m)
	}
	return out
}

// trail is every entry in the trail with action, the first first, with its
// details read.
func (w *world) trail(t *testing.T, action string) []map[string]any {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Where("action = ?", action).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		var d map[string]any
		if err := json.Unmarshal([]byte(r.Details), &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

// refused fails t unless err is a refusal with status, naming field, saying
// says.
func refused(t *testing.T, err error, status int, field, says string) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Status != status || !strings.Contains(e.Message, says) {
		t.Fatalf("got %v, want a %d saying %q", err, status, says)
	}
	if field != "" && e.Details["field"] != field {
		t.Errorf("refusal %q names field %v, want %q", e.Message, e.Details["field"], field)
	}
}
