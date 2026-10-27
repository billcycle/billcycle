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
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// coming are the runs to come a test says autopay charges, whatever the day
// asked for, or from one day through another on their own days (On), or the
// trouble reading them; the day it says autopay next charges any customer,
// or the trouble reading that; and the first charges it says autopay makes
// of subscriptions, as the test gives them, or the trouble reading those.
type coming struct {
	runs     []payments.ComingCharge
	err      error
	next     string
	nextErr  error
	firsts   []payments.ComingCharge
	firstErr error
}

func (c coming) AutopayComing(context.Context, string) ([]payments.ComingCharge, error) {
	return c.runs, c.err
}

// AutopayCharges are those of the runs charged from from through through.
func (c coming) AutopayCharges(_ context.Context, from, through string) ([]payments.ComingCharge, error) {
	out := []payments.ComingCharge{}
	for _, r := range c.runs {
		if r.On >= from && r.On <= through {
			out = append(out, r)
		}
	}
	return out, c.err
}

func (c coming) AutopayNext(context.Context, *gorm.DB, models.Customer) (string, error) {
	return c.next, c.nextErr
}

func (c coming) AutopayFirst(context.Context) ([]payments.ComingCharge, error) {
	return c.firsts, c.firstErr
}

// Staff may ask the customer for another card for an invoice autopay was
// declined at, while it is retrying it or after its last try: the account
// owner is emailed what was declined and why, when it is tried again, and
// where to choose another, and the trail says so, about the invoice. Nothing
// else is asked about.
func TestAskingForANewCard(t *testing.T) {
	w := newWorld(t)
	svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	const notDeclined = "Autopay was not declined at INV-2026-0434, so there is no card to ask for."

	refusedAs(t, svc.AskForCard(t.Context(), sam, "INV-2026-0434"), http.StatusConflict, apierr.CodeConflict,
		notDeclined)
	refusedAs(t, svc.AskForCard(t.Context(), sam, "INV-2026-9999"), http.StatusNotFound, apierr.CodeNotFound,
		`There is no invoice "INV-2026-9999".`)
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})

	// While customers may not save a method, there is no card to ask for.
	w.rules.v.Portal.SaveMethods = false
	refusedAs(t, svc.AskForCard(t.Context(), sam, "INV-2026-0434"), http.StatusConflict, apierr.CodeConflict,
		"Harbor Pine Dental can't add a payment method in the portal now: Settings › Customer portal does not let "+
			"customers save one.")
	if asked := w.mailsOf(t, mail.TemplateAutopayNewCard); len(asked) != 0 {
		t.Fatalf("asked all the same: %+v", asked)
	}
	w.rules.v.Portal.SaveMethods = true

	if err := svc.AskForCard(t.Context(), sam, " INV-2026-0434 "); err != nil {
		t.Fatal(err)
	}
	asked := w.mailsOf(t, mail.TemplateAutopayNewCard)
	if len(asked) != 1 || asked[0].ToAddress != harbor.Email || asked[0].ToName != "Dana Whitlock" {
		t.Fatalf("emailed %+v", asked)
	}
	if says := asked[0].Params; says["first"] != "Dana" || says["method"] != "Visa ••9995" || says["bank"] != false ||
		says["number"] != "INV-2026-0434" || says["amount"] != "$1,250.00" ||
		says["reason"] != "Your card has insufficient funds." || says["next"] != "Friday, December 11" ||
		says["by"] != "Sam Ortiz" || says["methods"] != methodsPage {
		t.Errorf("the email says %v", says)
	}
	trail := w.trailOf(t, payments.ActionAutopayAsked)
	if len(trail) != 1 || trail[0].ActorName != "Sam Ortiz" || trail[0].SubjectID == nil || *trail[0].SubjectID != inv.ID {
		t.Fatalf("the trail is %+v", trail)
	}
	if says := detailsOf(t, trail[0]); says["to"] != harbor.Email || says["number"] != "INV-2026-0434" ||
		says["attempt"] != float64(1) {
		t.Errorf("the trail says %v", says)
	}

	// After the last try, there is no next to name.
	w.rules.v.Autopay.RetryDays = ""
	_, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict,
		"Autopay is not retrying INV-2026-0434, so there is no try to make now.")
	if err := svc.AskForCard(t.Context(), sam, "INV-2026-0434"); err != nil {
		t.Fatal(err)
	}
	if asked := w.mailsOf(t, mail.TemplateAutopayNewCard); len(asked) != 2 || asked[1].Params["next"] != "" {
		t.Errorf("emailed %+v", asked)
	}
}

// Asked about an invoice whose bank wanted the customer to approve the
// payment, the customer is asked to pay it by a link of its own, approving
// the payment as they do, rather than for another card: the card is fine,
// and autopay tries the invoice no more, so another would not pay it. That
// needs no method saved, so it is asked whatever Settings › Customer portal
// says, and the trail's entry keeps why the bank declined, for staff's pages
// to word it. With the link not made, nothing is asked.
func TestAskingToPayAnInvoiceTheBankWantedApproved(t *testing.T) {
	// declined is a world whose bank wanted Harbor to approve autopay's first
	// try at INV-2026-0434, with customers not let save a method.
	declined := func(t *testing.T) (*world, *payments.Service, models.Customer, models.Invoice) {
		w := newWorld(t)
		_, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
		w.rules.v.Autopay.EmailFailed = false
		prov := stand()
		prov.answer = &provider.Result{ID: "pi_dev_approve", Status: provider.Failed,
			FailureCode: provider.CodeAuthenticationRequired, FailureMessage: offSession}
		svc := w.through(prov)
		pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
		w.rules.v.Portal.SaveMethods = false
		return w, svc, harbor, inv
	}

	t.Run("asked", func(t *testing.T) {
		w, svc, harbor, inv := declined(t)
		if err := svc.AskForCard(t.Context(), sam, "INV-2026-0434"); err != nil {
			t.Fatal(err)
		}
		asked := w.mailsOf(t, mail.TemplateAutopayNewCard)
		if len(asked) != 1 || asked[0].ToAddress != harbor.Email || asked[0].DocumentID == nil ||
			*asked[0].DocumentID != inv.ID {
			t.Fatalf("emailed %+v", asked)
		}
		link, _ := asked[0].Params["link"].(string)
		if says := asked[0].Params; says["approve"] != true || says["next"] != "" || says["reason"] != offSession ||
			!strings.HasPrefix(link, site+"/") {
			t.Errorf("the email says %v", says)
		}
		trail := w.trailOf(t, payments.ActionAutopayAsked)
		if len(trail) != 1 || detailsOf(t, trail[0])["code"] != provider.CodeAuthenticationRequired ||
			detailsOf(t, trail[0])["to"] != harbor.Email {
			t.Errorf("the trail is %+v", trail)
		}
	})

	t.Run("without its link", func(t *testing.T) {
		w, svc, _, _ := declined(t)
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "document_links"})
		if err := svc.AskForCard(t.Context(), sam, "INV-2026-0434"); err == nil {
			t.Fatal("asked without a link")
		}
		asked, trail := w.mailsOf(t, mail.TemplateAutopayNewCard), w.trailOf(t, payments.ActionAutopayAsked)
		if len(asked) != 0 || len(trail) != 0 {
			t.Errorf("asked %+v, the trail %+v", asked, trail)
		}
	})
}

// Settings › Autopay's days before a charge, the customer is emailed what
// autopay will charge, to which method, and on what day: for each invoice
// waiting for that day, and for each run to come whose invoice it charges
// then, which has no invoice to open yet. Each goes once, a run and its
// invoice sharing one. A customer autopay no longer charges is not emailed,
// and nobody is with the setting off.
func TestEmailsBeforeACharge(t *testing.T) {
	w := newWorld(t)
	svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
	if err := w.db.Model(&inv).Update("autopay_on", "2026-12-11").Error; err != nil {
		t.Fatal(err)
	}
	backups := w.subscribe(t, harbor, "Backups", models.SubscriptionActive)
	if err := w.db.Model(&backups).Update("charge_itself", true).Error; err != nil {
		t.Fatal(err)
	}
	copper := w.customer(t, "Copperline Logistics", "USD")
	// One of its own, made by no subscription, has its own email.
	alone := w.invoice(t, harbor, "INV-2026-0436", 40000, "2027-01-10")
	if err := w.db.Model(&alone).Updates(map[string]any{
		"autopay_on": "2026-12-11", "autopay_state": models.AutopayWaiting,
	}).Error; err != nil {
		t.Fatal(err)
	}
	svc.ChargeWith(payments.Charging{Coming: coming{runs: []payments.ComingCharge{
		{CustomerID: harbor.ID, SubscriptionID: *inv.SubscriptionID, Name: "Managed IT", RunOn: "2026-12-08",
			Month: "December 2026", Amount: 125000, Currency: "USD"},
		{CustomerID: harbor.ID, SubscriptionID: backups.ID, Name: "Backups", RunOn: "2026-12-11", Month: "December 2026",
			Amount: 20000, Currency: "USD"},
		{CustomerID: copper.ID, SubscriptionID: 404, Name: "Freight desk", RunOn: "2026-12-11", Month: "December 2026",
			Amount: 30000, Currency: "USD"},
	}}})

	got, err := svc.ChargeAutopay(t.Context(), "2026-12-08", false)
	if err != nil || got != (payments.AutopayPass{}) || len(w.outbox(t)) != 0 {
		t.Fatalf("without the day's emails: %+v, %v", got, err)
	}
	for range 2 {
		got, err = svc.ChargeAutopay(t.Context(), "2026-12-08", true)
		if err != nil || got != (payments.AutopayPass{Told: 4}) {
			t.Fatalf("with the day's emails: %+v, %v", got, err)
		}
	}
	told := w.mailsOf(t, mail.TemplateAutopayBefore)
	if len(told) != 3 || told[0].ToAddress != harbor.Email || told[0].DocumentID == nil ||
		*told[0].DocumentID != inv.ID || told[1].DocumentID == nil || *told[1].DocumentID != alone.ID ||
		told[2].DocumentID != nil {
		t.Fatalf("emailed %+v", told)
	}
	if says := told[0].Params; says["number"] != "INV-2026-0434" || says["title"] != "" ||
		says["on"] != "Friday, December 11" || says["on_short"] != "Dec 11" || says["amount"] != "$1,287.80" ||
		says["invoice_amount"] != "$1,250.00" || says["fee"] != "$37.80" || says["fee_terms"] != "3% + $0.30" ||
		says["method"] != "Visa ••4242" || says["first"] != "Dana" || says["link"] == "" ||
		says["methods"] != methodsPage {
		t.Errorf("the invoice's email says %v", says)
	}
	if says := told[2].Params; says["number"] != "" || says["title"] != "Backups" || says["month"] != "December 2026" ||
		says["amount"] != "$206.30" || says["link"] != nil {
		t.Errorf("the run's email says %v", says)
	}

	w.rules.v.Autopay.EmailBefore = false
	if got, err := svc.ChargeAutopay(t.Context(), "2026-12-08", true); err != nil || got.Told != 0 {
		t.Errorf("with the setting off: %+v, %v", got, err)
	}
	w.rules.v.Autopay.EmailBefore = true
	svc.ChargeWith(payments.Charging{Coming: coming{err: errors.New("the runs could not be read")}})
	got, err = svc.ChargeAutopay(t.Context(), "2026-12-08", true)
	if err == nil || !strings.Contains(err.Error(), "the runs to come: the runs could not be read") || got.Told != 2 {
		t.Errorf("the runs failing: %+v, %v", got, err)
	}
}

// An invoice paid by check between being found waiting for the day and its
// email before the charge being written is not emailed about: autopay will
// not charge it.
func TestNoEmailBeforeAChargeOfAnInvoicePaidMeanwhile(t *testing.T) {
	w := newWorld(t)
	svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
	if err := w.db.Model(&inv).Update("autopay_on", "2026-12-11").Error; err != nil {
		t.Fatal(err)
	}
	paid := false
	name := "test:paid once found waiting for the day"
	if err := w.db.Callback().Query().After("gorm:query").Register(name, func(tx *gorm.DB) {
		if paid || tx.Statement.Table != "invoices" || !strings.Contains(tx.Statement.SQL.String(), "autopay_on =") {
			return
		}
		paid = true
		w.record(t, check(harbor, inv, 125000))
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.db.Callback().Query().Remove(name) })

	got, err := svc.ChargeAutopay(t.Context(), "2026-12-08", true)
	if err != nil || got != (payments.AutopayPass{}) || !paid {
		t.Fatalf("got %+v, %v; paid meanwhile %v", got, err, paid)
	}
	if after := w.reread(t, inv); after.Status != models.InvoicePaid {
		t.Errorf("the invoice is %s", after.Status)
	}
	if told := w.mailsOf(t, mail.TemplateAutopayBefore); len(told) != 0 {
		t.Errorf("emailed %+v", told)
	}
}

// A service without an outbox charges and declines all the same, emailing
// nobody; staff cannot ask for a card through it; and autopay is turned on
// through it without the customer's copy of what they agreed to.
func TestAutopayWithoutAnOutbox(t *testing.T) {
	w := newWorld(t)
	_, harbor, saved, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	w.staffed(t)
	w.rules.v.Autopay.RetryDays = ""
	quiet := payments.New(w.db, w.rules, w.counts, payments.Receipts{Documents: w.paper, Links: w.links},
		payments.Options{Cards: stand(), MethodsPage: methodsPage, Now: func() time.Time { return w.clock }},
		testsupport.Logger())

	got, err := quiet.ChargeAutopay(t.Context(), "2026-12-05", true)
	if err != nil || got != (payments.AutopayPass{}) {
		t.Fatalf("before: %+v, %v", got, err)
	}
	pass(t, quiet, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	if got := w.reread(t, inv); got.AutopayState != models.AutopayUncollectible {
		t.Errorf("the invoice is autopay %s", got.AutopayState)
	}
	if len(w.outbox(t)) != 0 {
		t.Errorf("emailed %+v", w.outbox(t))
	}
	err = quiet.AskForCard(t.Context(), sam, "INV-2026-0434")
	if err == nil || !strings.Contains(err.Error(), "no outbox") {
		t.Errorf("asking: %v", err)
	}
	if _, ok := apierr.As(err); ok {
		t.Errorf("%v reads as the client's fault", err)
	}

	// The customer agrees to autopay charging on the due date instead: the
	// agreement is kept, and nobody is sent their copy of it.
	words := autopayOf(t, quiet, harbor).Words[strconv.FormatUint(saved.ID, 10)][models.ChargeOnDue]
	a, err := quiet.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, saved.ID,
		payments.AutopayChoice{ChargeOn: models.ChargeOnDue, Words: words})
	if err != nil || a.Status != models.AutopayOn || a.ChargeOn != models.ChargeOnDue || a.Agreement == nil ||
		a.Agreement.Words != words {
		t.Fatalf("turning autopay on: %+v, %v", a, err)
	}
	if len(w.outbox(t)) != 0 {
		t.Errorf("emailed %+v", w.outbox(t))
	}
}
