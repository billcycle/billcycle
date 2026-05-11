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
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// portalInvoiceBody is an invoice as the portal's page reads it.
type portalInvoiceBody struct {
	sheetBody
	SentOn   string `json:"sent_on"`
	Payments []struct {
		Number     string   `json:"number"`
		Receipt    string   `json:"receipt"`
		ReceivedOn string   `json:"received_on"`
		Method     string   `json:"method"`
		Reference  string   `json:"reference"`
		Amount     int64    `json:"amount"`
		Credit     bool     `json:"credit"`
		AppliedOn  string   `json:"applied_on"`
		Autopay    bool     `json:"autopay"`
		ReceiptTo  []string `json:"receipt_to"`
	} `json:"payments"`
	Subscription *uint64 `json:"subscription"`
	RunOn        string  `json:"run_on"`
	ForAutopay   bool    `json:"for_autopay"`
}

// harborPineSignedIn is Harbor & Pine Dental, added by sam, with its contact
// signed in to the portal, as the cookie it set.
func (a *api) harborPineSignedIn(sam *http.Cookie) *http.Cookie {
	a.t.Helper()
	expect(a.t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	var hp models.Customer
	if err := a.db.Where("slug = ?", "harbor-pine-dental").First(&hp).Error; err != nil {
		a.t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": a.askForLink(hp.ID, "billing@harborpine.example")}})
	expect(a.t, rec, http.StatusCreated, "")
	return portalCookie(rec)
}

// A signed-in customer opens an invoice sent to them, as its link would show
// it, with the day it was sent; its PDF; and their statement.
func TestThePortalsInvoices(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices/" + sent.Number, cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	got := decode[portalInvoiceBody](t, rec)
	at, err := time.Parse(time.RFC3339Nano, *sent.SentAt)
	if err != nil {
		t.Fatal(err)
	}
	// The business is in UTC, as a new one is.
	if got.Number != sent.Number || got.Status != "due" || got.Title != "Website redesign" || got.Total != sent.Total ||
		got.DueOn != sent.DueOn || len(got.Lines) != len(sent.Lines) || got.Lines[0].Product != "" ||
		got.SentAs.Customer.Name != "Kestrel Law" || got.SentOn != at.UTC().Format(time.DateOnly) || got.Today == "" ||
		got.Subscription != nil || got.RunOn != "" || got.ForAutopay {
		t.Fatalf("the invoice: %s", rec.Body)
	}

	name := sent.Number + " Kestrel Law.pdf"
	for _, c := range []struct {
		path, kind, name string
	}{
		{"/api/v1/portal/invoices/" + sent.Number + "/pdf", "inline", name},
		{"/api/v1/portal/invoices/" + sent.Number + "/pdf?download=1", "attachment", name},
		{"/api/v1/portal/statement", "inline", ""},
		{"/api/v1/portal/statement?download=1", "attachment", ""},
	} {
		rec := a.do(request{method: http.MethodGet, path: c.path, cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		h := rec.Header()
		if h.Get("Content-Type") != "application/pdf" || h.Get("Cache-Control") != "no-store" ||
			!strings.HasPrefix(h.Get("Content-Disposition"), c.kind+`; filename="`+c.name) ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("%s: %v, starting %q", c.path, h, rec.Body.Bytes()[:min(8, rec.Body.Len())])
		}
	}
}

// Only a customer signed in opens anything, and only an invoice sent to them
// that is not void: another's, a number nobody has and a void one are not
// found alike.
func TestThePortalsInvoicesRefused(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	harbor := a.harborPineSignedIn(sam)
	sent := sentDraft(t, a, sam)
	page := "/api/v1/portal/invoices/" + sent.Number
	tests := []struct {
		name   string
		cookie *http.Cookie
		path   string
		status int
		code   string
	}{
		{"nobody opens one", nil, page, http.StatusUnauthorized, "unauthorized"},
		{"nobody opens its PDF", nil, page + "/pdf", http.StatusUnauthorized, "unauthorized"},
		{"nobody opens a statement", nil, "/api/v1/portal/statement", http.StatusUnauthorized, "unauthorized"},
		{"nobody lists the paid", nil, "/api/v1/portal/invoices", http.StatusUnauthorized, "unauthorized"},
		{"staff list the paid", sam, "/api/v1/portal/invoices", http.StatusUnauthorized, "unauthorized"},
		{"staff open one", sam, page, http.StatusUnauthorized, "unauthorized"},
		{"another customer opens it", harbor, page, http.StatusNotFound, "not_found"},
		{"another customer opens its PDF", harbor, page + "/pdf", http.StatusNotFound, "not_found"},
		{"a number nobody has", kestrel, "/api/v1/portal/invoices/INV-1999-0001", http.StatusNotFound, "not_found"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: c.path, cookie: c.cookie}), c.status, c.code)
		})
	}

	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/invoices/" + sent.Number + "/void", cookie: sam,
		body: map[string]any{"reason": "Billed twice.", "confirm": sent.Number}}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodGet, path: page, cookie: kestrel}), http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodGet, path: page + "/pdf", cookie: kestrel}), http.StatusNotFound, "not_found")
}

// The portal's paid invoices, an invoice, its PDF and the statement, when the
// database fails, answer 500, and say nothing of why.
func TestThePortalsInvoicesWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	for _, path := range []string{
		"/api/v1/portal/invoices", "/api/v1/portal/invoices/" + sent.Number,
		"/api/v1/portal/invoices/" + sent.Number + "/pdf", "/api/v1/portal/statement",
	} {
		failed(t, a.do(request{method: http.MethodGet, path: path, cookie: cookie}))
	}
}

// portalPaidBody is the portal's paid invoices as the Invoices page reads
// them.
type portalPaidBody struct {
	Paid []struct {
		Number    string `json:"number"`
		Title     string `json:"title"`
		RunOn     string `json:"run_on"`
		PaidOn    string `json:"paid_on"`
		Total     int64  `json:"total"`
		Currency  string `json:"currency"`
		Payments  int    `json:"payments"`
		Method    string `json:"method"`
		Reference string `json:"reference"`
		Card      string `json:"card"`
		Last4     string `json:"last4"`
		Credit    bool   `json:"credit"`
		Autopay   bool   `json:"autopay"`
	} `json:"paid"`
}

// A signed-in customer lists their paid invoices, each with how it was paid:
// one paid by check by the check, and one paid online by its card. One still
// to pay is not listed, and a customer who has paid nothing lists none.
func TestThePortalsPaidInvoices(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	harbor := a.harborPineSignedIn(sam)
	byCheck, _ := paidByCheck(t, a, sam)
	byCard := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(byCard.Number, cardPays)}), http.StatusCreated, "")
	toPay := sentDraft(t, a, sam)

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	got := decode[portalPaidBody](t, rec)
	if len(got.Paid) != 2 || strings.Contains(rec.Body.String(), toPay.Number) {
		t.Fatalf("the paid: %s", rec.Body)
	}
	// The business is in UTC, as a new one is; both were paid today, so the
	// later sent comes first.
	today := time.Now().UTC().Format(time.DateOnly)
	if card := got.Paid[0]; card.Number != byCard.Number || card.Title != byCard.Title || card.PaidOn != today ||
		card.Total != byCard.Total || card.Currency != "USD" || card.Payments != 1 || card.Method != models.MethodCard ||
		card.Reference != "" || card.Card != "visa" || card.Last4 != "4242" {
		t.Errorf("paid by card: %+v", card)
	}
	if check := got.Paid[1]; check.Number != byCheck.Number || check.RunOn != "" || check.PaidOn != today ||
		check.Total != byCheck.Total || check.Payments != 1 || check.Method != models.MethodCheck ||
		check.Reference != "3134" || check.Card != "" || check.Last4 != "" {
		t.Errorf("paid by check: %+v", check)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices", cookie: harbor})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"paid":[]`) {
		t.Errorf("nothing paid: %s", rec.Body)
	}
}

// An invoice autopay paid says so in the portal: its page names the payment
// as autopay's, with where its receipt went, and the paid list says autopay
// paid it. A payment the customer made online says neither. The page names
// the subscription that issued the invoice, none for one made by hand.
func TestThePortalSaysAutopayPaidIt(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)}), http.StatusCreated, "")
	read := func() (portalInvoiceBody, portalPaidBody) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices/" + sent.Number, cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		page := decode[portalInvoiceBody](t, rec)
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices", cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		return page, decode[portalPaidBody](t, rec)
	}

	page, list := read()
	if page.Subscription != nil || len(page.Payments) != 1 || page.Payments[0].Autopay ||
		page.Payments[0].ReceiptTo == nil || len(page.Payments[0].ReceiptTo) != 0 || len(list.Paid) != 1 ||
		list.Paid[0].Autopay {
		t.Fatalf("paid online: %+v, %+v", page, list)
	}
	if err := a.db.Model(&models.Payment{}).Where("number = ?", page.Payments[0].Number).Update("autopay", true).
		Error; err != nil {
		t.Fatal(err)
	}
	page, list = read()
	if !page.Payments[0].Autopay || !slices.Equal(page.Payments[0].ReceiptTo, []string{"billing@kestrel.example"}) ||
		!list.Paid[0].Autopay {
		t.Errorf("paid by autopay: %+v, %+v", page, list)
	}
}

// An invoice a subscription's run made says so in the portal: its page names
// the subscription, the day of the run, whose month it names it by, and that
// it is one autopay is for; and once paid, the paid list names the run's day
// too.
func TestThePortalNamesARunsInvoice(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	today := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions",
		cookie: sam})).Today
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", today)}))
	expect(t, a.do(request{method: http.MethodPost, path: devRuns, cookie: sam}), http.StatusOK, "")
	run := decode[portalSubscriptionPageBody](t, a.do(request{method: http.MethodGet, cookie: kestrel,
		path: fmt.Sprintf("/api/v1/portal/subscriptions/%d", made.ID)})).Invoices[0]

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices/" + run.Number, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[portalInvoiceBody](t, rec); got.Subscription == nil || *got.Subscription != made.ID ||
		got.RunOn != today || !got.ForAutopay {
		t.Fatalf("the run's invoice: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(run.Total, run.Number, run.Total)}), http.StatusCreated, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[portalPaidBody](t, rec); len(got.Paid) != 1 || got.Paid[0].Number != run.Number ||
		got.Paid[0].RunOn != today {
		t.Errorf("the paid: %s", rec.Body)
	}
}

// An invoice paid from the customer's account credit says so in the portal:
// its page lists what credit paid as credit, with the day it was applied,
// and the paid list says credit paid it, rather than the check the credit
// was left over from, which paid it nothing as it came.
func TestThePortalTellsAccountCreditApartThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	kept := checkBody(sent.Total)
	kept["left_over"] = "credit"
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: kept}),
		http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/credit", cookie: sam,
		body: map[string]any{"invoice": sent.Number, "amount": sent.Total}}), http.StatusOK, "")

	today := time.Now().UTC().Format(time.DateOnly)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices/" + sent.Number, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[portalInvoiceBody](t, rec); got.Status != "paid" || len(got.Payments) != 1 ||
		!got.Payments[0].Credit || got.Payments[0].AppliedOn != today || got.Payments[0].Amount != sent.Total {
		t.Errorf("the invoice's page: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[portalPaidBody](t, rec); len(got.Paid) != 1 || got.Paid[0].Number != sent.Number ||
		got.Paid[0].Payments != 1 || !got.Paid[0].Credit {
		t.Errorf("the paid list: %s", rec.Body)
	}
}
