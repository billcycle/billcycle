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

package v1_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// cardShort is the stand-in provider's card that saves, and then has
// insufficient funds for every payment.
const cardShort = "4000000000009995"

// triesPath is where autopay's failed tries are.
const triesPath = "/api/v1/admin/payments/tries"

// autopayTryBody is a try autopay made at an invoice.
type autopayTryBody struct {
	Attempt    int    `json:"attempt"`
	Status     string `json:"status"`
	Amount     int64  `json:"amount"`
	Method     string `json:"method"`
	Card       string `json:"card"`
	Last4      string `json:"last4"`
	Code       string `json:"code"`
	Reason     string `json:"reason"`
	By         string `json:"by"`
	PayerEmail string `json:"payer_email"`
}

// failedTryBody is a try of autopay's the bank declined, as Payments'
// Failed tab lists it.
type failedTryBody struct {
	autopayTryBody
	Invoice  string `json:"invoice"`
	Customer struct {
		Slug string `json:"slug"`
	} `json:"customer"`
	Next string `json:"next"`
	Of   int    `json:"of"`
}

// declinedTryBody is one of autopay's tries the bank declined, as its page
// is sent it.
type declinedTryBody struct {
	autopayTryBody
	Invoice       string `json:"invoice"`
	Title         string `json:"title"`
	InvoiceStatus string `json:"invoice_status"`
	Customer      struct {
		Slug string `json:"slug"`
	} `json:"customer"`
	Contact  string `json:"contact"`
	State    string `json:"state"`
	Of       int    `json:"of"`
	Next     string `json:"next"`
	Latest   bool   `json:"latest"`
	Said     string `json:"said"`
	Paused   bool   `json:"paused"`
	Provider string `json:"provider"`
	Charged  *struct {
		Last4    string `json:"last4"`
		ExpMonth int    `json:"exp_month"`
	} `json:"charged"`
	Emails []struct {
		Name   string `json:"name"`
		To     string `json:"to"`
		Status string `json:"status"`
	} `json:"emails"`
	Events []struct {
		Type string `json:"type"`
	} `json:"events"`
}

// failedTriesBody is a page of autopay's failed tries.
type failedTriesBody struct {
	Items []failedTryBody `json:"items"`
	Total int64           `json:"total"`
}

// invoiceAutopayBody is where autopay is with an invoice, and the card
// autopay charges for its customer now.
type invoiceAutopayBody struct {
	Invoice string           `json:"invoice"`
	State   string           `json:"state"`
	On      string           `json:"on"`
	Next    string           `json:"next"`
	Of      int              `json:"of"`
	Tries   []autopayTryBody `json:"tries"`
	Method  *struct {
		Method   string `json:"method"`
		Brand    string `json:"brand"`
		Last4    string `json:"last4"`
		ExpMonth int    `json:"exp_month"`
		ExpYear  int    `json:"exp_year"`
	} `json:"method"`
	Paused bool  `json:"paused"`
	Amount int64 `json:"amount"`
	Fee    int64 `json:"fee"`
}

// kestrelAutopaysWith has Kestrel Law's contact save the card numbered
// number in the portal, for autopay on the issue date, in the words the
// portal showed them.
func (a *api) kestrelAutopaysWith(t *testing.T, number string) {
	t.Helper()
	kestrel := a.kestrelSignedIn()
	rec := a.do(request{method: http.MethodGet, path: autopayPath, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	words := decode[autopayBody](t, rec).Words["either"][models.ChargeOnIssued]
	expect(t, a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel, body: map[string]any{
		"method": models.MethodCard, "token": devpay.Token(number, 12, 2030),
		"autopay": map[string]any{"charge_on": models.ChargeOnIssued, "words": words},
	}}), http.StatusCreated, "")
}

// Staff see where autopay is with an invoice it charges, and the tries the
// bank declined, the latest first with the day of the next, which Payments
// counts, each with a page of its own by its number. Whoever may charge a
// saved card tries again now, which counts as a try, and a decline is
// refused in the bank's words; whoever may turn autopay on asks the customer
// for a new card, by email; a try now with a card that pays charges the
// invoice, and Payments lists the payment as autopay's. A Viewer sees the
// tries and does neither. An invoice or a try that is not there is not
// found, a try's number that is no number is refused, and a read that meets
// trouble says so.
func TestAutopayTriesThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	sent := sentDraft(t, a, sam)
	a.kestrelAutopaysWith(t, cardShort)
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"autopay_state": models.AutopayWaiting, "autopay_on": "2026-01-02",
	}).Error; err != nil {
		t.Fatal(err)
	}
	invoicePath := triesPath + "/" + sent.Number
	autopay := func() invoiceAutopayBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: invoicePath, cookie: kim})
		expect(t, rec, http.StatusOK, "")
		return decode[invoiceAutopayBody](t, rec)
	}
	failed := func() failedTriesBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: triesPath, cookie: kim})
		expect(t, rec, http.StatusOK, "")
		return decode[failedTriesBody](t, rec)
	}

	if got := autopay(); got.Invoice != sent.Number || got.State != models.AutopayWaiting || got.On != "2026-01-02" ||
		got.Next != "" || got.Of != 4 || len(got.Tries) != 0 || got.Paused || got.Method == nil ||
		got.Method.Method != models.MethodCard || got.Method.Brand != "visa" || got.Method.Last4 != "9995" ||
		got.Method.ExpMonth != 12 || got.Method.ExpYear != 2030 || got.Amount != sent.Total || got.Fee != 0 {
		t.Fatalf("waiting: %+v", got)
	}
	if got := failed(); got.Total != 0 || len(got.Items) != 0 {
		t.Fatalf("failed before a try: %+v", got)
	}

	expect(t, a.do(request{method: http.MethodPost, path: devAutopay, cookie: sam}), http.StatusOK, "")
	retrying := autopay()
	if retrying.State != models.AutopayRetrying || retrying.Next == "" || len(retrying.Tries) != 1 {
		t.Fatalf("retrying: %+v", retrying)
	}
	// The list of invoices says where autopay is with it, for its mark.
	listed := decode[invoicesBody](t, a.do(request{method: http.MethodGet, cookie: sam,
		path: "/api/v1/admin/invoices?q=" + sent.Number}))
	if len(listed.Items) != 1 || listed.Items[0].Autopay != models.AutopayRetrying {
		t.Errorf("listed: %+v", listed.Items)
	}
	if first := retrying.Tries[0]; first.Attempt != 1 || first.Status != models.TryFailed || first.Card != "visa" ||
		first.Last4 != "9995" || first.Code != "insufficient_funds" ||
		first.Reason != "Your card has insufficient funds." || first.By != "" || first.Amount != sent.Total {
		t.Errorf("the first try: %+v", first)
	}

	for _, path := range []string{invoicePath, invoicePath + "/card-requests"} {
		expect(t, a.do(request{method: http.MethodPost, path: path, cookie: kim}), http.StatusForbidden, "forbidden")
	}
	expect(t, a.do(request{method: http.MethodPost, path: invoicePath, cookie: sam}), http.StatusPaymentRequired,
		"payment_failed")
	got := failed()
	if got.Total != 2 || len(got.Items) != 2 || got.Items[0].Attempt != 2 || got.Items[0].By != "Sam Ortiz" ||
		got.Items[0].Invoice != sent.Number || got.Items[0].Customer.Slug != "kestrel-law" ||
		got.Items[0].Next == "" || got.Items[1].Next != "" || got.Items[0].Of != 4 {
		t.Errorf("failed: %+v", got)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments", cookie: kim})
	expect(t, rec, http.StatusOK, "")
	if listed := decode[paymentsBody](t, rec); listed.Failed != 2 || listed.Total != 0 {
		t.Errorf("Payments counts %d failed and %d payments", listed.Failed, listed.Total)
	}
	// Each has a page of its own, by its number at the invoice.
	declined := func(attempt int) declinedTryBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d", invoicePath, attempt), cookie: kim})
		expect(t, rec, http.StatusOK, "")
		return decode[declinedTryBody](t, rec)
	}
	second := declined(2)
	if second.Attempt != 2 || second.Status != models.TryFailed || second.By != "Sam Ortiz" ||
		second.Invoice != sent.Number || second.Title != sent.Title || second.InvoiceStatus != models.InvoiceDue ||
		second.Customer.Slug != "kestrel-law" || second.Contact == "" || second.State != models.AutopayRetrying ||
		second.Of != 4 || !second.Latest || second.Next != got.Items[0].Next || second.Said != second.Next ||
		second.Paused || second.Provider != devpay.Name || second.Charged == nil ||
		second.Charged.Last4 != "9995" || second.Charged.ExpMonth != 12 || len(second.Emails) != 1 ||
		second.Emails[0].Name != second.Contact || second.Events == nil {
		t.Errorf("the second try's page: %+v", second)
	}
	if first := declined(1); first.Latest || first.Next != "" || first.Said == "" || first.By != "" ||
		first.Method != models.MethodCard || first.PayerEmail != "" {
		t.Errorf("the first try's page: %+v", first)
	}
	// A try at a PayPal account names the account by its address, which the
	// pages name it by, as the emails do.
	if err := a.db.Model(&models.PaymentTry{}).Where("autopay = ? AND attempt = ?", true, 1).Updates(map[string]any{
		"method": models.MethodPayPal, "card_brand": "", "last4": "", "payer_email": "pay@kestrel.example",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if first := declined(1); first.Method != models.MethodPayPal || first.PayerEmail != "pay@kestrel.example" {
		t.Errorf("a PayPal account's try's page: %+v", first)
	}
	if got := autopay(); len(got.Tries) != 2 || got.Tries[0].PayerEmail != "pay@kestrel.example" ||
		got.Tries[1].PayerEmail != "" {
		t.Errorf("the tries with a PayPal account's: %+v", got.Tries)
	}

	expect(t, a.do(request{method: http.MethodPost, path: invoicePath + "/card-requests", cookie: sam}),
		http.StatusNoContent, "")
	if n := a.rows(&models.Email{}, "template = ?", "autopay_new_card"); n != 1 {
		t.Errorf("%d emails asked for a new card", n)
	}

	visa := a.kestrelSaves(t, cardPays)
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").
		Update("autopay_method_id", visa.ID).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodPost, path: invoicePath, cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	if paid := decode[chargedBody](t, rec); paid.Status != models.TrySucceeded || paid.Payment == nil {
		t.Errorf("tried now: %s", rec.Body)
	}
	// Payments lists what it made as autopay's.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments", cookie: kim})
	expect(t, rec, http.StatusOK, "")
	if listed := decode[paymentsBody](t, rec); len(listed.Items) != 1 || !listed.Items[0].Autopay ||
		listed.Failed != 2 {
		t.Errorf("Payments once charged: %s", rec.Body)
	}
	if got := autopay(); got.State != models.AutopayCharged || got.Next != "" || len(got.Tries) != 3 ||
		got.Method == nil || got.Method.Last4 != "4242" {
		t.Errorf("charged: %+v", got)
	}
	// The invoice's page says autopay charged it, and so does its payment.
	// Its history tells of each try the bank declined, the new card asked
	// for, and the payment autopay made, which staff tried now.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + sent.Number, cookie: kim})
	expect(t, rec, http.StatusOK, "")
	page := decode[sentBody](t, rec)
	if page.Autopay != models.AutopayCharged || len(page.Payments) != 1 || !page.Payments[0].Autopay {
		t.Errorf("the invoice's page: autopay %q, payments %+v", page.Autopay, page.Payments)
	}
	var told []string
	for _, h := range page.History {
		told = append(told, h.Action)
	}
	if want := []string{
		"payments.paid_online", "payments.autopay_asked", "payments.autopay_declined", "payments.autopay_declined",
		"invoices.sent", "invoices.draft_made",
	}; !slices.Equal(told, want) {
		t.Errorf("the invoice's history %q, want %q", told, want)
	} else if paid := page.History[0].Details; paid["autopay"] != true || paid["charged"] != true ||
		page.History[0].ActorName != "Sam Ortiz" || page.History[2].Details["attempt"] != float64(2) ||
		page.History[3].ActorKind != models.ActorSystem {
		t.Errorf("the invoice's history %+v", page.History)
	}
	// Made by a subscription, its page lists the invoice as paid by autopay.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", firstOfMonths(2))})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"subscription_id": made.ID, "run_on": "2026-01-01",
	}).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID),
		cookie: kim})
	expect(t, rec, http.StatusOK, "")
	subPage := decode[struct {
		Invoices []struct {
			Autopay  string `json:"autopay"`
			NextTry  string `json:"next_try"`
			PaidWith *struct {
				Autopay bool  `json:"autopay"`
				Charged int64 `json:"charged"`
			} `json:"paid_with"`
		} `json:"invoices"`
		History []struct {
			Action  string         `json:"action"`
			Details map[string]any `json:"details"`
		} `json:"history"`
	}](t, rec)
	// What autopay charged is the payment's whole, its fee with it, which
	// the history says of the run.
	var charged models.Payment
	if err := a.db.Where("autopay = ?", true).Take(&charged).Error; err != nil {
		t.Fatal(err)
	}
	issued := subPage.Invoices
	if len(issued) != 1 || issued[0].Autopay != models.AutopayCharged || issued[0].NextTry != "" ||
		issued[0].PaidWith == nil || !issued[0].PaidWith.Autopay || issued[0].PaidWith.Charged != charged.Gross() {
		t.Errorf("the subscription's page: %s", rec.Body)
	}
	// Its history tells of the tries the bank declined at the invoice, the
	// latest first, among what happened to the subscription itself.
	told = told[:0]
	for _, h := range subPage.History {
		told = append(told, h.Action)
	}
	if want := []string{"subscriptions.made", "payments.autopay_declined", "payments.autopay_declined"}; !slices.Equal(
		told, want) || subPage.History[1].Details["attempt"] != float64(2) {
		t.Errorf("the subscription's history %q, want %q", told, want)
	}

	for _, r := range []request{
		{method: http.MethodGet, path: triesPath + "/INV-0000", cookie: sam},
		{method: http.MethodGet, path: triesPath + "/INV-0000/1", cookie: sam},
		{method: http.MethodGet, path: invoicePath + "/3", cookie: sam},
		{method: http.MethodPost, path: triesPath + "/INV-0000", cookie: sam},
		{method: http.MethodPost, path: triesPath + "/INV-0000/card-requests", cookie: sam},
	} {
		expect(t, a.do(r), http.StatusNotFound, "not_found")
	}
	expect(t, a.do(request{method: http.MethodGet, path: invoicePath + "/first", cookie: sam}),
		http.StatusBadRequest, "bad_request")
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_tries"})
	expect(t, a.do(request{method: http.MethodGet, path: triesPath, cookie: sam}), http.StatusInternalServerError,
		"internal_error")
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	expect(t, a.do(request{method: http.MethodGet, path: invoicePath, cookie: sam}), http.StatusInternalServerError,
		"internal_error")
}

// A declined try's page lists the email that told the customer, once the
// mail server has taken it with when it did, in UTC, and the events the
// payment provider sent about the try, once they are applied.
func TestADeclinedTrysEmailAndEvents(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.intake()
	sent := sentDraft(t, a, sam)
	a.kestrelAutopaysWith(t, cardShort)
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"autopay_state": models.AutopayWaiting, "autopay_on": "2026-01-02",
	}).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: devAutopay, cookie: sam}), http.StatusOK, "")
	if err := a.bank.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	// An event may come before the charge it is about is kept, where the
	// database has more than one writer, and names its try only once it is
	// applied: the events are tried now, as the worker, which the tests do
	// not run, would try them.
	expect(t, a.do(request{method: http.MethodPost, path: devTries, cookie: sam}), http.StatusOK, "")
	// The mail worker, which the tests do not run either, records the email
	// taken.
	at := time.Date(2026, 12, 8, 15, 4, 5, 0, time.FixedZone("EST", -5*60*60))
	if err := a.db.Model(&models.Email{}).Where("template = ?", "autopay_failed").
		Updates(map[string]any{"status": models.EmailSent, "sent_at": at}).Error; err != nil {
		t.Fatal(err)
	}

	rec := a.do(request{method: http.MethodGet, path: triesPath + "/" + sent.Number + "/1", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	page := decode[struct {
		Emails []struct {
			Status string     `json:"status"`
			SentAt *time.Time `json:"sent_at"`
		} `json:"emails"`
		Events []struct {
			Event      string    `json:"event"`
			Provider   string    `json:"provider"`
			Type       string    `json:"type"`
			Status     string    `json:"status"`
			Handled    bool      `json:"handled"`
			ReceivedAt time.Time `json:"received_at"`
		} `json:"events"`
	}](t, rec)
	if len(page.Emails) != 1 || page.Emails[0].Status != models.EmailSent || page.Emails[0].SentAt == nil ||
		!page.Emails[0].SentAt.Equal(at) || page.Emails[0].SentAt.Location() != time.UTC {
		t.Errorf("the emails: %s", rec.Body)
	}
	if len(page.Events) == 0 {
		t.Fatalf("no events: %s", rec.Body)
	}
	// Each was applied, and none is marked handled, which staff do.
	for _, e := range page.Events {
		if e.Event == "" || e.Provider != devpay.Name || e.Type != "payment_intent.payment_failed" ||
			e.Status != models.EventProcessed || e.Handled || e.ReceivedAt.IsZero() || e.ReceivedAt.Location() != time.UTC {
			t.Errorf("an event: %+v", e)
		}
	}
}
