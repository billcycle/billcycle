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

package payments_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// site is where the tests' links open.
const site = "https://billing.fjordworks.example"

// now is the tests' clock: the afternoon of December 8, 2026 in New York,
// where the business is.
var now = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business bills in US dollars from New York, numbers payments as the
// settings start, and lets customers do everything in the portal, as first
// start does.
func business() *rules {
	return &rules{v: settings.Values{
		General: settings.General{BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York"},
		Invoicing: settings.Invoicing{
			InvoiceFormat: "INV-{year}-{number}", InvoiceDigits: 4, RestartEachYear: true,
			PaymentFormat: "PAY-{year}-{number}", PaymentDigits: 4,
		},
		Portal: settings.FromConfig(config.Config{}).Portal,
	}}
}

// world is a service over a database of its own, with the links and the
// outbox its receipts go out by.
type world struct {
	db       *gorm.DB
	svc      *payments.Service
	rules    *rules
	paper    *paper
	keys     *secrets.Secrets
	links    *links.Service
	counts   *counters.Service
	receipts payments.Receipts
	// clock is what the service's clock says; a test moves it on.
	clock time.Time
}

// paper stands in for the documents: it keeps what each receipt it is given
// says, and how it is to be drawn, and gives back a file named for it. How a
// payment came is said in the documents' own words.
type paper struct {
	words *documents.Service
	drawn []documents.Receipt
	opts  []documents.Options
}

func (p *paper) Receipt(r documents.Receipt, opt documents.Options) (*documents.File, error) {
	p.drawn, p.opts = append(p.drawn, r), append(p.opts, opt)
	return &documents.File{Name: r.Payment.Receipt() + ".pdf", Data: []byte("%PDF-"), Pages: 1}, nil
}

func (p *paper) Method(lang string, pay models.Payment) string {
	return p.words.Method(lang, pay)
}

func (p *paper) Agreement(l utils.Locale, t documents.AgreementTerms) string {
	return p.words.Agreement(l, t)
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	// Whatever a test did, what of each payment went to no invoice is still
	// what its shares and its refunds leave of it, what credit paid of each
	// invoice what its shares of credit and its refunds leave of them, what
	// is marked to give back part of what went to no invoice, and what each
	// credit note holds what invoices left of it.
	t.Cleanup(func() { unappliedAddsUp(t, gdb); creditAddsUp(t, gdb); giveBackHolds(t, gdb); notesAddUp(t, gdb) })
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: business(), paper: &paper{words: docs}, keys: keys, clock: now}
	clock := func() time.Time { return w.clock }
	renderer, err := mail.NewRenderer(site, w.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.links = links.New(gdb, keys, site, clock, nil)
	w.counts = counters.New(gdb, w.rules, counters.Options{Now: clock}, testsupport.Logger())
	w.receipts = payments.Receipts{Documents: w.paper, Links: w.links, Outbox: mail.NewOutbox(keys, renderer, clock)}
	w.svc = payments.New(gdb, w.rules, w.counts, w.receipts, payments.Options{Now: clock}, testsupport.Logger())
	return w
}

// unappliedAddsUp fails t for each payment whose Unapplied is not what of
// it went to no invoice: its amount, less what it paid each invoice, less
// what its refunds took off no invoice. It sums in Go, as the engines give
// sums in types of their own.
func unappliedAddsUp(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var ps []models.Payment
	var shares []models.PaymentAllocation
	var refunds []models.Refund
	var cameOff []struct {
		PaymentID uint64
		Amount    int64
	}
	if err := gdb.Find(&ps).Error; err != nil {
		t.Error(err)
		return
	}
	if err := gdb.Find(&shares).Error; err != nil {
		t.Error(err)
		return
	}
	if err := gdb.Find(&refunds).Error; err != nil {
		t.Error(err)
		return
	}
	if err := gdb.Model(&models.RefundAllocation{}).Select("refunds.payment_id, refund_allocations.amount").
		Joins("JOIN refunds ON refunds.id = refund_allocations.refund_id").Scan(&cameOff).Error; err != nil {
		t.Error(err)
		return
	}
	left := map[uint64]int64{}
	for _, p := range ps {
		left[p.ID] = p.Amount
	}
	for _, a := range shares {
		left[a.PaymentID] -= a.Amount
	}
	for _, r := range refunds {
		// A credit note's credit that went back through the payment came
		// off none of what it holds, and a lost dispute's money that came
		// back is the payment's again.
		if r.CreditNoteID == nil && !r.Reversed() {
			left[r.PaymentID] -= r.Amount - r.Fee
		}
	}
	for _, x := range cameOff {
		left[x.PaymentID] += x.Amount
	}
	for _, p := range ps {
		if p.Unapplied != left[p.ID] {
			t.Errorf("%s keeps %d unapplied, but its shares and refunds leave %d", p.Number, p.Unapplied, left[p.ID])
		}
	}
}

// creditAddsUp fails t for each invoice whose AmountCredit is not what
// account credit paid of it: for each payment that paid it, its shares of
// credit, less what its refunds took off the invoice beyond what it paid the
// invoice as it came in, which they came off first; and each credit note's
// share of it.
func creditAddsUp(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var invs []models.Invoice
	var shares []models.PaymentAllocation
	var notes []models.CreditNoteAllocation
	if err := gdb.Find(&notes).Error; err != nil {
		t.Error(err)
		return
	}
	var cameOff []struct {
		PaymentID uint64
		InvoiceID uint64
		Amount    int64
	}
	if err := gdb.Find(&invs).Error; err != nil {
		t.Error(err)
		return
	}
	if err := gdb.Find(&shares).Error; err != nil {
		t.Error(err)
		return
	}
	if err := gdb.Model(&models.RefundAllocation{}).
		Select("refunds.payment_id, refund_allocations.invoice_id, refund_allocations.amount").
		Joins("JOIN refunds ON refunds.id = refund_allocations.refund_id").Scan(&cameOff).Error; err != nil {
		t.Error(err)
		return
	}
	type key struct{ invoice, payment uint64 }
	direct, credit, back := map[key]int64{}, map[key]int64{}, map[key]int64{}
	for _, a := range shares {
		if a.FromCredit {
			credit[key{a.InvoiceID, a.PaymentID}] += a.Amount
		} else {
			direct[key{a.InvoiceID, a.PaymentID}] += a.Amount
		}
	}
	for _, x := range cameOff {
		back[key{x.InvoiceID, x.PaymentID}] += x.Amount
	}
	want := map[uint64]int64{}
	for k, c := range credit {
		want[k.invoice] += c - max(back[k]-direct[k], 0)
	}
	for _, n := range notes {
		want[n.InvoiceID] += n.Amount
	}
	for _, inv := range invs {
		if inv.AmountCredit != want[inv.ID] {
			t.Errorf("invoice %d says credit paid %d of it, but its shares and refunds say %d", inv.ID, inv.AmountCredit,
				want[inv.ID])
		}
	}
}

// notesAddUp fails t for each credit note whose Unused is not what invoices
// left of its Total, or whose status does not follow it: open while any is
// left, applied once none is.
func notesAddUp(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var ns []models.CreditNote
	var shares []models.CreditNoteAllocation
	if err := gdb.Find(&ns).Error; err != nil {
		t.Error(err)
		return
	}
	if err := gdb.Find(&shares).Error; err != nil {
		t.Error(err)
		return
	}
	left := map[uint64]int64{}
	for _, n := range ns {
		left[n.ID] = n.Total
	}
	for _, a := range shares {
		left[a.CreditNoteID] -= a.Amount
	}
	for _, n := range ns {
		status := models.CreditNoteApplied
		if n.Unused > 0 {
			status = models.CreditNoteOpen
		}
		if n.Unused != left[n.ID] || n.Status != status {
			t.Errorf("%s holds %d, %s, but invoices left %d of it", n.Number, n.Unused, n.Status, left[n.ID])
		}
	}
}

// giveBackHolds fails t for each payment that marks to give back more than
// went to no invoice of it, or less than nothing, or that marks any without
// staff having said to give back what was left over.
func giveBackHolds(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var ps []models.Payment
	if err := gdb.Find(&ps).Error; err != nil {
		t.Error(err)
		return
	}
	for _, p := range ps {
		if p.GiveBack < 0 || p.GiveBack > p.Unapplied || (p.GiveBack > 0 && p.LeftOver != models.LeftGiveBack) {
			t.Errorf("%s marks %d to give back of the %d no invoice took, as %q", p.Number, p.GiveBack, p.Unapplied,
				p.LeftOver)
		}
	}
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

// linksOf are the links to the receipt of the payment with id, the oldest
// first.
func (w *world) linksOf(t *testing.T, id uint64) []models.DocumentLink {
	t.Helper()
	var out []models.DocumentLink
	if err := w.db.Where("kind = ? AND document_id = ?", models.LinkReceipt, id).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// customer adds a customer called name, billed in currency, at the slug
// made of name, and returns them.
func (w *world) customer(t *testing.T, name, currency string) models.Customer {
	t.Helper()
	slug := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	c := models.Customer{
		Slug: slug, Name: name, NameKey: strings.ToLower(name), Email: slug + "@example.com",
		EmailKey: slug + "@example.com", SendTo: []string{slug + "@example.com"}, Country: "US", TermsDays: 30,
		Currency: currency, Language: "en", Since: "2026-01-01", AddedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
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

// invoice adds a sent invoice to c, numbered number, for total, due on due,
// and returns it.
func (w *world) invoice(t *testing.T, c models.Customer, number string, total int64, due string) models.Invoice {
	t.Helper()
	inv := models.Invoice{
		CustomerID: c.ID, Status: models.InvoiceDue, Number: &number, Title: "Work for " + number,
		IssuedOn: "2026-11-01", TermsDays: 30, DueOn: due, Currency: c.Currency, SendTo: c.SendTo,
		Subtotal: total, Total: total, CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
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

// record records in, failing the test if it cannot.
func (w *world) record(t *testing.T, in payments.Input) *payments.Found {
	t.Helper()
	f, err := w.svc.Record(t.Context(), sam, in)
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	return f
}

// check is a payment by check from c for amount, all of it to inv.
func check(c models.Customer, inv models.Invoice, amount int64) payments.Input {
	return payments.Input{
		Customer: c.Slug, Amount: amount, ReceivedOn: "2026-12-03", Method: models.MethodCheck, Reference: "3134",
		Invoices: []payments.Apply{{Number: *inv.Number, Amount: amount}},
	}
}

// snapshot is everything recording, refunding or paying online can change:
// the payments, what they paid, the invoices, the counts and the trail, the
// emails and links a receipt goes out with, the refunds and what they came
// off, the tries at paying online and what they were for, and the cards and
// bank accounts saved.
type snapshot struct {
	payments, shares, invoices, counts, activity, emails, links, refunds, tries string
	// notes is the credit notes, and their shares of invoices.
	notes string
	// methods is the saved methods, and the customers they are kept with at
	// the provider.
	methods string
}

func (w *world) snapshot(t *testing.T) snapshot {
	t.Helper()
	dump := func(dest any, order string) string {
		if err := w.db.Order(order).Find(dest).Error; err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(dest)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	return snapshot{
		payments: dump(&[]models.Payment{}, "id"), shares: dump(&[]models.PaymentAllocation{}, "id"),
		invoices: dump(&[]models.Invoice{}, "id"), counts: dump(&[]models.Counter{}, "kind"),
		activity: dump(&[]models.Activity{}, "id"), emails: dump(&[]models.Email{}, "id"),
		links:   dump(&[]models.DocumentLink{}, "id"),
		refunds: dump(&[]models.Refund{}, "id") + dump(&[]models.RefundAllocation{}, "id"),
		tries:   dump(&[]models.PaymentTry{}, "id") + dump(&[]models.PaymentTryInvoice{}, "id"),
		methods: dump(&[]models.PaymentMethod{}, "id") + dump(&[]models.Customer{}, "id"),
		notes:   dump(&[]models.CreditNote{}, "id") + dump(&[]models.CreditNoteAllocation{}, "id"),
	}
}

// refusal is err as the client's fault, and the field it names.
func refusal(t *testing.T, err error) (*apierr.Error, string) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok {
		t.Fatalf("got %v, want a refusal", err)
	}
	field, _ := e.Details["field"].(string)
	return e, field
}
