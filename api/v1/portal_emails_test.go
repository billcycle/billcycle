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
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// portalEmailsBody is the portal's Emails page.
type portalEmailsBody struct {
	Email         string `json:"email"`
	Invoices      bool   `json:"invoices"`
	Only          bool   `json:"only"`
	Quotes        bool   `json:"quotes"`
	Receipts      bool   `json:"receipts"`
	Reminders     bool   `json:"reminders"`
	AutopayBefore int    `json:"autopay_before"`
	AutopayFailed bool   `json:"autopay_failed"`
	CodeMinutes   int    `json:"code_minutes"`
	Sent          []struct {
		ID       uint64   `json:"id"`
		Template string   `json:"template"`
		Subject  string   `json:"subject"`
		At       string   `json:"at"`
		To       []string `json:"to"`
		Status   string   `json:"status"`
	} `json:"sent"`
	Others []struct {
		Name      string `json:"name"`
		Email     string `json:"email"`
		Invoices  bool   `json:"invoices"`
		Receipts  bool   `json:"receipts"`
		Quotes    bool   `json:"quotes"`
		Reminders bool   `json:"reminders"`
	} `json:"others"`
}

// portalMessageBody is an email as the portal shows it, as it landed.
type portalMessageBody struct {
	ID          uint64  `json:"id"`
	Template    string  `json:"template"`
	Subject     string  `json:"subject"`
	FromName    string  `json:"from_name"`
	FromAddress string  `json:"from_address"`
	ToName      string  `json:"to_name"`
	ToAddress   string  `json:"to_address"`
	SentAt      *string `json:"sent_at"`
	CreatedAt   string  `json:"created_at"`
	Hidden      bool    `json:"hidden"`
	HTML        string  `json:"html"`
	Invoice     *struct {
		Number string `json:"number"`
	} `json:"invoice"`
}

// A signed-in customer sees what they get by email and what was sent to
// them, the newest first, with when autopay emails them, as Settings has it
// on a first start (when a charge fails, and not before one) and once
// changed, and how long a support code works; turns their reminders and
// receipts off and on, each their own rather than the customer's, which
// staff's form turns, and each change on the trail as their contact's; keeps
// invoices coming to their address while it is the only one, and stops and
// starts them once there is another; and opens an email as it landed, with
// the invoice it carried.
func TestThePortalsEmails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	put := func(what string, on bool) portalEmailsBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPut, path: "/api/v1/portal/emails/" + what, cookie: cookie,
			body: map[string]bool{"on": on}})
		expect(t, rec, http.StatusOK, "")
		return decode[portalEmailsBody](t, rec)
	}

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/emails", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	got := decode[portalEmailsBody](t, rec)
	if got.Email != "billing@kestrel.example" || !got.Invoices || !got.Only || !got.Quotes || !got.Receipts ||
		!got.Reminders || got.AutopayBefore != 0 || !got.AutopayFailed || got.CodeMinutes != 30 || len(got.Sent) != 2 {
		t.Fatalf("the page: %s", rec.Body)
	}
	invoice, signIn := got.Sent[0], got.Sent[1]
	if invoice.Template != "invoice" || invoice.Subject != "Your invoice" || invoice.Status != "queued" ||
		!reflect.DeepEqual(invoice.To, []string{"billing@kestrel.example"}) || invoice.At == "" {
		t.Fatalf("the invoice's email: %+v", invoice)
	}
	if signIn.Template != "signin_link" || !reflect.DeepEqual(signIn.To, []string{"billing@kestrel.example"}) {
		t.Fatalf("the sign-in link's email: %+v", signIn)
	}
	// Settings › Autopay & retries emailing before a charge, and not when
	// one fails, the page says how many days before.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/autopay", cookie: sam,
		body: map[string]any{"email_before": true, "email_failed": false}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/emails", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	if got := decode[portalEmailsBody](t, rec); got.AutopayBefore != 3 || got.AutopayFailed {
		t.Fatalf("with autopay emailing before a charge alone: %s", rec.Body)
	}

	if off := put("reminders", false); off.Reminders || !off.Invoices || len(off.Sent) != 2 {
		t.Fatalf("reminders off: %+v", off)
	}
	var staffs models.Customer
	var maya models.Membership
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&staffs).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Where("customer_id = ?", staffs.ID).Take(&maya).Error; err != nil {
		t.Fatal(err)
	}
	if staffs.RemindersOff || !maya.RemindersOff {
		t.Fatalf("reminders off for the customer %v, for Maya %v; want hers alone", staffs.RemindersOff,
			maya.RemindersOff)
	}
	var e models.Activity
	if err := a.db.Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if e.ActorKind != models.ActorCustomer || e.ActorName != "Maya Brooks" || e.Action != "customers.changed" ||
		e.Details != `{"fields":["reminders"],"name":"Kestrel Law"}` {
		t.Fatalf("the trail: %+v", e)
	}
	if on := put("reminders", true); !on.Reminders {
		t.Fatalf("reminders on: %+v", on)
	}
	if off := put("receipts", false); off.Receipts || !off.Quotes || !off.Invoices {
		t.Fatalf("receipts off: %+v", off)
	}
	// A fresh row, as GORM would read the one already taken by its ID.
	e = models.Activity{}
	if err := a.db.Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if e.Action != "customers.changed" || e.Details != `{"fields":["receipts"],"name":"Kestrel Law"}` {
		t.Fatalf("the trail: %+v", e)
	}
	if on := put("receipts", true); !on.Receipts {
		t.Fatalf("receipts on: %+v", on)
	}

	// Their address is the only one invoices go to, so it stays; once there
	// is another, it comes off and goes back on.
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/emails/invoices", cookie: cookie,
		body: map[string]bool{"on": false}}), http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/account/addresses", cookie: cookie,
		body: map[string]string{"email": "jamie+books@kestrel.example"}}), http.StatusOK, "")
	if off := put("invoices", false); off.Invoices || off.Only {
		t.Fatalf("invoices off: %+v", off)
	}
	if on := put("invoices", true); !on.Invoices || on.Only {
		t.Fatalf("invoices on: %+v", on)
	}
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").First(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(kestrel.SendTo, []string{"jamie+books@kestrel.example", "billing@kestrel.example"}) {
		t.Fatalf("invoices go to %v", kestrel.SendTo)
	}

	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/portal/emails/%d", invoice.ID), cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	m := decode[portalMessageBody](t, rec)
	if m.ID != invoice.ID || m.Template != "invoice" || m.Subject != invoice.Subject || m.ToAddress != "billing@kestrel.example" ||
		m.ToName != "Maya Brooks" || m.SentAt != nil || m.CreatedAt == "" || !m.Hidden || m.Invoice == nil ||
		m.Invoice.Number != sent.Number || !strings.Contains(m.HTML, sent.Number) {
		t.Fatalf("the invoice's email: %s", rec.Body)
	}

	// A void invoice is not in the portal, so its email leads to none.
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/invoices/" + sent.Number + "/void", cookie: sam,
		body: map[string]any{"reason": "Sent to the wrong customer.", "confirm": sent.Number}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/portal/emails/%d", invoice.ID), cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	if voided := decode[portalMessageBody](t, rec); voided.Invoice != nil {
		t.Fatalf("a void invoice's email: %s", rec.Body)
	}
}

// Only a customer signed in reads or changes what they get; a switch that
// says neither on nor off is refused; and an email sent to anyone else is
// not there to open.
func TestThePortalsEmailsRefused(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()
	a.harborPineSignedIn(sam)
	var harbor models.Email
	if err := a.db.Where("to_address = ?", "billing@harborpine.example").Take(&harbor).Error; err != nil {
		t.Fatal(err)
	}
	staffs := models.Email{Template: "test", ToAddress: "sam@fjordworks.example", Subject: "A test from BillCycle",
		Status: models.EmailQueued, Language: "en"}
	if err := a.db.Create(&staffs).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
		code   string
	}{
		{"nobody reads it", nil, request{method: http.MethodGet, path: "/api/v1/portal/emails"}, http.StatusUnauthorized, "unauthorized"},
		{"staff read it", sam, request{method: http.MethodGet, path: "/api/v1/portal/emails"}, http.StatusUnauthorized, "unauthorized"},
		{"nobody opens one", nil, request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/portal/emails/%d", harbor.ID)},
			http.StatusUnauthorized, "unauthorized"},
		{"nobody turns reminders off", nil, request{method: http.MethodPut, path: "/api/v1/portal/emails/reminders",
			body: map[string]bool{"on": false}}, http.StatusUnauthorized, "unauthorized"},
		{"a switch that says neither", cookie, request{method: http.MethodPut, path: "/api/v1/portal/emails/reminders",
			body: map[string]string{}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a switch that is no object", cookie, request{method: http.MethodPut, path: "/api/v1/portal/emails/invoices",
			body: "[]"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a Receipts switch that says neither", cookie, request{method: http.MethodPut,
			path: "/api/v1/portal/emails/receipts", body: map[string]string{}}, http.StatusUnprocessableEntity,
			"validation_failed"},
		{"another customer's email", cookie, request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/portal/emails/%d", harbor.ID)},
			http.StatusNotFound, "not_found"},
		{"staff's email", cookie, request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/portal/emails/%d", staffs.ID)},
			http.StatusNotFound, "not_found"},
		{"an email that never was", cookie, request{method: http.MethodGet, path: "/api/v1/portal/emails/999999"},
			http.StatusNotFound, "not_found"},
		{"an email that is no number", cookie, request{method: http.MethodGet, path: "/api/v1/portal/emails/latest"},
			http.StatusBadRequest, "bad_request"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.req.cookie = tc.cookie
			expect(t, a.do(tc.req), tc.status, tc.code)
		})
	}
}

// Emails, when the database fails, answers 500, and says nothing of why.
func TestThePortalsEmailsWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"reading what was sent", testsupport.Fault{Op: testsupport.Query, Table: "emails"},
			request{method: http.MethodGet, path: "/api/v1/portal/emails"}},
		{"saving a switch", testsupport.Fault{Op: testsupport.Update, Table: "customers"},
			request{method: http.MethodPut, path: "/api/v1/portal/emails/reminders", body: map[string]bool{"on": false}}},
		{"saving the Receipts switch", testsupport.Fault{Op: testsupport.Update, Table: "customers"},
			request{method: http.MethodPut, path: "/api/v1/portal/emails/receipts", body: map[string]bool{"on": false}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t, "http://localhost:8080")
			billing(t, a)
			tc.req.cookie = a.kestrelSignedIn()
			testsupport.Fail(t, a.db, tc.fault)
			failed(t, a.do(tc.req))
		})
	}
}

// An account owner's Emails lists everyone else at the company with what
// each gets, as People has it, which nobody else's does: a bookkeeper's has
// no such list, as People is not theirs to open.
func TestEveryoneElseOnThePortalsEmails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	maya := a.kestrelSignedIn()
	page := func(cookie *http.Cookie) (portalEmailsBody, string) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/emails", cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		return decode[portalEmailsBody](t, rec), rec.Body.String()
	}
	if got, body := page(maya); got.Others == nil || len(got.Others) != 0 {
		t.Fatalf("with nobody else: %s", body)
	}
	for _, p := range []map[string]any{
		{"name": "Jamie Cole", "email": "jamie@colebookkeeping.example", "role": "pays", "invoices": true,
			"receipts": true, "reminders": true},
		{"name": "Front desk", "email": "desk@kestrel.example", "role": "email", "quotes": true},
	} {
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/kestrel-law/people", cookie: sam,
			body: p}), http.StatusCreated, "")
	}
	got, body := page(maya)
	var others []string
	for _, o := range got.Others {
		others = append(others, fmt.Sprintf("%s <%s> %v %v %v %v", o.Name, o.Email, o.Invoices, o.Receipts, o.Quotes,
			o.Reminders))
	}
	if want := []string{
		"Front desk <desk@kestrel.example> false false true false",
		"Jamie Cole <jamie@colebookkeeping.example> true true false true",
	}; !reflect.DeepEqual(others, want) {
		t.Fatalf("everyone else: %q in %s", others, body)
	}

	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	if got, body := page(a.personSignIn(kestrel.ID, "jamie@colebookkeeping.example")); got.Others != nil ||
		!strings.Contains(body, `"others":null`) {
		t.Fatalf("the bookkeeper's page: %s", body)
	}

	// The list unread when the database fails, after the session read the
	// customer's people, fails the page.
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/emails", cookie: maya}))
}
