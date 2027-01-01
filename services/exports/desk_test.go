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

package exports_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// untaxed is a tax engine that finds no tax anywhere, so that what the
// services make here is worked out to the cent by its lines alone.
type untaxed struct{}

func (untaxed) For(context.Context, taxes.Place, bool, string) (taxes.Result, error) {
	return taxes.Result{Rates: []taxes.Applied{}, None: taxes.NoneNoPlace}, nil
}

// desk is BillCycle's own services over w's database, as staff and
// customers work through them, on a clock of their own that the test moves
// from day to day: what it makes is made as BillCycle makes it. Cards and
// bank payments go through the payment provider's development stand-in,
// whose events the payments take in as they would Stripe's, each before
// the desk goes on (told).
type desk struct {
	t        *testing.T
	w        *world
	at       time.Time
	quotes   *quotes.Service
	bills    *invoices.Service
	payments *payments.Service
	fields   *customfields.Service
	stand    *devpay.Provider
	// alex and sam are the two on the team, as the trail names them.
	alex, sam audit.Actor
}

// desk is w's desk, once w's team is there, taking cards and bank
// payments, a card's fee 3% and 30 cents on top.
func (w *world) desk(t *testing.T) *desk {
	t.Helper()
	d := &desk{t: t, w: w, alex: w.team(t)}
	var sam models.Staff
	if err := w.db.Where("username = ?", "sortiz").Take(&sam).Error; err != nil {
		t.Fatal(err)
	}
	d.sam = audit.Staff(sam.ID, sam.Name)
	w.rules.v.Payments = settings.Payments{
		OfferCards: true, OfferBankAccounts: true, CardFee: true, CardFeePercent: 3, CardFeeFixed: 30,
	}
	clock := func() time.Time { return d.at }
	log := testsupport.Logger()
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := mail.NewRenderer("https://billing.northwind.example", w.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	counts := counters.New(w.db, w.rules, counters.Options{Now: clock}, log)
	lnk := links.New(w.db, keys, "https://billing.northwind.example", clock, w.rules)
	outbox := mail.NewOutbox(keys, renderer, clock)
	d.bills = invoices.New(w.db, w.rules, untaxed{}, invoices.Sending{
		Counters: counts, Links: lnk, Documents: docs, Outbox: outbox, Words: renderer,
	}, invoices.Options{Now: clock}, log)
	subs := subscriptions.New(w.db, w.rules, d.bills, subscriptions.Options{Now: clock, Mailer: outbox}, log)
	d.quotes = quotes.New(w.db, w.rules, quotes.Needs{
		Lines: d.bills, Counters: counts, Documents: docs, Links: lnk, Outbox: outbox, Words: renderer,
		Subscriptions: subs, Invoices: d.bills, Files: files.New(w.db, files.Options{Now: clock}, log),
	}, quotes.Options{Now: clock}, log)
	d.stand = devpay.New(devpay.Options{Now: clock}, log)
	d.payments = payments.New(w.db, w.rules, counts, payments.Receipts{Documents: docs, Links: lnk, Outbox: outbox},
		payments.Options{Cards: provider.NewSwitch(devpay.Name, d.stand), Now: clock}, log)
	d.stand.Attach(func(ctx context.Context, header http.Header, body []byte) error {
		return d.payments.Receive(ctx, devpay.Name, header, bytes.NewReader(body))
	})
	d.fields = customfields.New(w.db, customfields.Options{Now: clock}, log)
	return d
}

// on moves the desk's clock to the afternoon of day in New York.
func (d *desk) on(day string) {
	d.t.Helper()
	at, err := time.ParseInLocation(time.DateOnly, day, time.UTC)
	if err != nil {
		d.t.Fatal(err)
	}
	d.at = at.Add(20 * time.Hour)
}

// ok fails the test on err.
func (d *desk) ok(err error) {
	d.t.Helper()
	if err != nil {
		d.t.Fatal(err)
	}
}

// customer is the customer called name.
func (d *desk) customer(name string) models.Customer {
	d.t.Helper()
	var c models.Customer
	if err := d.w.db.Where("name = ?", name).Take(&c).Error; err != nil {
		d.t.Fatalf("%s: %v", name, err)
	}
	return c
}

// invoice is the invoice numbered number.
func (d *desk) invoice(number string) models.Invoice {
	d.t.Helper()
	return invoiceIn(d.t, d.w, number)
}

// quote makes the quote in says, as Alex, and sends it to its customer.
func (d *desk) quote(in quotes.Input) models.Quote {
	d.t.Helper()
	made, err := d.quotes.Create(ctx, d.alex, in)
	d.ok(err)
	sent, err := d.quotes.Send(ctx, d.alex, made.Quote.Number, quotes.SendInput{
		To: in.SendTo, Subject: "Your quote", Message: "Here is the quote we talked about.",
	})
	d.ok(err)
	return sent.Quote
}

// quotePart is the invoice the quote with id started of part: its deposit,
// or the rest of what it bills once.
func (d *desk) quotePart(id uint64, part string) models.Invoice {
	d.t.Helper()
	var inv models.Invoice
	if err := d.w.db.Where("quote_id = ? AND quote_part = ?", id, part).Take(&inv).Error; err != nil {
		d.t.Fatalf("quote %d's %s: %v", id, part, err)
	}
	return inv
}

// send sends the draft inv to where its customer's invoices go, as Alex.
func (d *desk) send(inv models.Invoice) models.Invoice {
	d.t.Helper()
	sent, err := d.bills.Send(ctx, d.alex, inv.ID, invoices.SendInput{
		To: inv.SendTo, Subject: "Your invoice", Message: "Thank you for your business.",
	})
	d.ok(err)
	return sent.Invoice
}

// pay has customer c pay all the invoices numbered numbers still owe the
// way token says, a card's or a bank account's, from the portal, and is
// the payment it made.
func (d *desk) pay(c models.Customer, method, token string, numbers ...string) models.Payment {
	d.t.Helper()
	out, err := d.payments.PayOnline(ctx, audit.Contact(c), c, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: numbers, Method: method}, Token: token,
	})
	d.ok(err)
	d.told()
	if out.Payment == nil {
		d.t.Fatalf("paying %v made no payment: %+v", numbers, out.Try)
	}
	return out.Payment.Payment
}

// told waits until the payments have taken in every event the payment
// provider has made so far. The stand-in sends them from a goroutine of
// its own, as Stripe sends its own soon after, and the payments read the
// desk's clock as they take one in: waiting has each taken in on the day
// it was made, and never as the test moves the clock.
func (d *desk) told() {
	d.t.Helper()
	d.ok(d.stand.Flush(ctx))
}

// byCard and byBank are a card that pays and a bank account that clears,
// as the stand-in's fields would give them.
var (
	byCard = devpay.Token("4242424242424242", 12, 2030)
	byBank = devpay.BankToken("110000000", "000123456789")
)

// provider has the payment provider do kind to payment p, as if from its
// own dashboard or the bank, and has the payments take in what it tells
// them, as their worker does.
func (d *desk) provider(kind string, p models.Payment, amount int64) {
	d.t.Helper()
	d.ok(d.stand.Simulate(ctx, devpay.Simulation{Kind: kind, PaymentID: p.ProviderPayment, Amount: amount}))
	for {
		pass, err := d.payments.ApplyEvents(ctx)
		d.ok(err)
		if !pass.More {
			return
		}
	}
}

// refund gives back amount of the payment numbered number, as Sam, and its
// card fee's share with it when fee is set.
func (d *desk) refund(number string, amount int64, fee bool) *payments.Found {
	d.t.Helper()
	out, err := d.payments.Refund(ctx, d.sam, number, payments.RefundInput{
		Amount: amount, Fee: fee, Reason: models.RefundCustomerAsked,
	})
	d.ok(err)
	d.told()
	return out
}

// field adds the custom field in says, as Alex.
func (d *desk) field(in customfields.Input) models.CustomField {
	d.t.Helper()
	f, err := d.fields.Add(ctx, d.alex, in)
	d.ok(err)
	return *f
}

// hold has the record of kind on with id hold value in field f.
func (d *desk) hold(on string, id uint64, f models.CustomField, value string) {
	d.t.Helper()
	typed, err := json.Marshal(value)
	d.ok(err)
	_, err = customfields.Set(ctx, d.w.db, on, id, customfields.Entered{f.VarName: typed}, d.at)
	d.ok(err)
}
