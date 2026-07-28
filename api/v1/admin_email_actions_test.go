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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// emailRecordBody is an email's record, as it opens beside the list.
type emailRecordBody struct {
	emailBody
	Customer *namedBody `json:"customer"`
	Invoice  *struct {
		Number string `json:"number"`
		Status string `json:"status"`
	} `json:"invoice"`
	Handled     bool       `json:"handled"`
	Resendable  bool       `json:"resendable"`
	FromName    string     `json:"from_name"`
	FromAddress string     `json:"from_address"`
	HandledAt   *time.Time `json:"handled_at"`
	HandledBy   string     `json:"handled_by"`
	ResentAs    *uint64    `json:"resent_as"`
	Kept        bool       `json:"kept"`
	Billing     bool       `json:"billing"`
}

// messageBody is an email as See the message shows it.
type messageBody struct {
	ID          uint64 `json:"id"`
	Subject     string `json:"subject"`
	FromName    string `json:"from_name"`
	FromAddress string `json:"from_address"`
	ToAddress   string `json:"to_address"`
	Invoice     *struct {
		Number string `json:"number"`
	} `json:"invoice"`
	Hidden bool   `json:"hidden"`
	HTML   string `json:"html"`
}

// bounce makes the latest invoice email one the mail server refused for
// good, as the worker would leave it.
func bounce(t *testing.T, a *api) models.Email {
	t.Helper()
	var e models.Email
	if err := a.db.Where("template = ?", "invoice").Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Model(&models.Email{}).Where("id = ?", e.ID).Updates(map[string]any{
		"status": models.EmailFailed, "params_sealed": "", "next_attempt_at": nil, "last_error": "552 5.2.2 Mailbox full",
		"from_name": "Fjord Works", "from_address": "billing@fjordworks.example",
	}).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

// A failed invoice email is listed with its customer, opened with its
// invoice, shown as it was sent, and sent again to another address, which
// becomes where the customer's invoices go; then it is dealt with.
func TestDealingWithAFailedEmail(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	link := a.emailed()[0]
	bounced := bounce(t, a)
	one := fmt.Sprintf("/api/v1/admin/emails/%d", bounced.ID)

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails?status=failed", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	list := decode[struct {
		Items  []emailRecordBody `json:"items"`
		Counts struct {
			Failed int64 `json:"failed"`
		} `json:"counts"`
	}](t, rec)
	if len(list.Items) != 1 || list.Counts.Failed != 1 || list.Items[0].Customer == nil ||
		*list.Items[0].Customer != (namedBody{"kestrel-law", "Kestrel Law"}) || !list.Items[0].Resendable ||
		list.Items[0].Handled {
		t.Fatalf("failed: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: one, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	r := decode[emailRecordBody](t, rec)
	if r.Invoice == nil || r.Invoice.Number != sent.Number || r.Invoice.Status != "due" || !r.Kept || !r.Billing ||
		r.FromAddress != "billing@fjordworks.example" || r.HandledAt != nil || r.ResentAs != nil {
		t.Fatalf("its record: %s", rec.Body)
	}

	// Shown as it was sent, with its link leading nowhere.
	rec = a.do(request{method: http.MethodGet, path: one + "/message", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	m := decode[messageBody](t, rec)
	if m.ID != bounced.ID || m.Subject != "Your invoice" || m.FromName != "Fjord Works" ||
		m.ToAddress != "billing@kestrel.example" || m.Invoice == nil || m.Invoice.Number != sent.Number || !m.Hidden ||
		strings.Contains(rec.Body.String(), tokenOf(t, link)) || !strings.Contains(m.HTML, `href="#"`) ||
		!strings.Contains(m.HTML, "Here it is.") {
		t.Fatalf("the message: %s", rec.Body)
	}

	// Sent again elsewhere, which becomes where Kestrel Law's invoices go.
	rec = a.do(request{method: http.MethodPost, path: one + "/resend", cookie: sam,
		body: map[string]any{"to": " accounts@kestrel.example ", "billing": true}})
	expect(t, rec, http.StatusOK, "")
	r = decode[emailRecordBody](t, rec)
	if r.Status != models.EmailFailed || !r.Handled || r.HandledBy != "Sam Ortiz" || r.HandledAt == nil ||
		r.ResentAs == nil || r.Resendable {
		t.Fatalf("sent again: %s", rec.Body)
	}
	var again models.Email
	if err := a.db.Take(&again, *r.ResentAs).Error; err != nil {
		t.Fatal(err)
	}
	if again.ToAddress != "accounts@kestrel.example" || again.Status != models.EmailQueued ||
		again.DocumentID == nil || *again.DocumentID != sent.ID || again.Kept["subject"] != "Your invoice" ||
		again.Kept["message"] != "Hi Maya,\n\nHere it is." {
		t.Fatalf("the email that sent it again: %+v", again)
	}
	raw, err := a.keys.OpenParams(again.ParamsSealed)
	if err != nil {
		t.Fatal(err)
	}
	if fresh := string(raw); !strings.Contains(fresh, "/i/") || strings.Contains(fresh, tokenOf(t, link)) {
		t.Fatalf("sent again with %s, want a fresh link", fresh)
	}
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(kestrel.SendTo, []string{"accounts@kestrel.example"}) || kestrel.Email != "billing@kestrel.example" {
		t.Fatalf("Kestrel Law's invoices go to %q, and their contact is %q", kestrel.SendTo, kestrel.Email)
	}
	if a.rows(&models.Activity{}, "action = ?", "invoices.sent_again") != 1 ||
		a.rows(&models.Activity{}, "action = ?", "customers.changed") != 1 {
		t.Fatal("not on the Activity page")
	}
	if list := decode[struct {
		Total int64 `json:"total"`
	}](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails?status=failed", cookie: sam})); list.Total != 0 {
		t.Fatalf("still failed: %d", list.Total)
	}

	// Dealt with, it is not to be again.
	expect(t, a.do(request{method: http.MethodPost, path: one + "/resend", cookie: sam,
		body: map[string]any{"to": "accounts@kestrel.example"}}), http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPut, path: one + "/handled", cookie: sam}), http.StatusConflict, "conflict")

	// The email that sent it again fails too, and is marked handled.
	other := bounce(t, a)
	rec = a.do(request{method: http.MethodPut, path: fmt.Sprintf("/api/v1/admin/emails/%d/handled", other.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if r := decode[emailRecordBody](t, rec); !r.Handled || r.HandledBy != "Sam Ortiz" || r.ResentAs != nil {
		t.Fatalf("handled: %s", rec.Body)
	}
}

// What cannot be dealt with is refused before anything is written: an email
// nobody has, by an ID that is not a number, a body that is not the window,
// an address that is not one, an invoice that is void, and an email whose
// words were not kept.
func TestDealingWithAFailedEmailRefusesWhatItCannotDo(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	bounced := bounce(t, a)
	one := fmt.Sprintf("/api/v1/admin/emails/%d", bounced.ID)

	tests := []struct {
		name   string
		req    request
		status int
		code   string
		field  string
	}{
		{"handling one nobody has", request{method: http.MethodPut, path: "/api/v1/admin/emails/999/handled"},
			http.StatusNotFound, "not_found", ""},
		{"sending one nobody has", request{method: http.MethodPost, path: "/api/v1/admin/emails/999/resend",
			body: map[string]any{"to": "a@kestrel.example"}}, http.StatusNotFound, "not_found", ""},
		{"showing one nobody has", request{method: http.MethodGet, path: "/api/v1/admin/emails/999/message"},
			http.StatusNotFound, "not_found", ""},
		{"handling one by a word", request{method: http.MethodPut, path: "/api/v1/admin/emails/first/handled"},
			http.StatusBadRequest, "bad_request", ""},
		{"sending one by a word", request{method: http.MethodPost, path: "/api/v1/admin/emails/first/resend"},
			http.StatusBadRequest, "bad_request", ""},
		{"showing one by a word", request{method: http.MethodGet, path: "/api/v1/admin/emails/first/message"},
			http.StatusBadRequest, "bad_request", ""},
		{"a body that is not the window", request{method: http.MethodPost, path: one + "/resend", body: "to"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"no address", request{method: http.MethodPost, path: one + "/resend", body: map[string]any{"to": "  "}},
			http.StatusUnprocessableEntity, "validation_failed", "to"},
		{"not an address", request{method: http.MethodPost, path: one + "/resend", body: map[string]any{"to": "accounts"}},
			http.StatusUnprocessableEntity, "validation_failed", "to"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			rec := a.do(tt.req)
			expect(t, rec, tt.status, tt.code)
			if tt.field != "" && decode[errorBody](t, rec).Details["field"] != tt.field {
				t.Fatalf("not about the %s: %s", tt.field, rec.Body)
			}
		})
	}

	// Its words not kept, as an email's were not before they were, it is sent
	// again from the invoice's page, and not shown.
	err := a.db.Model(&models.Email{}).Where("id = ?", bounced.ID).Updates(map[string]any{"kept": nil, "shown": nil}).Error
	if err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: one + "/resend", cookie: sam,
		body: map[string]any{"to": "a@kestrel.example"}}), http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodGet, path: one + "/message", cookie: sam}), http.StatusNotFound, "not_found")

	// Void, it is not sent again at all, and the list says so.
	if err := a.db.Model(&models.Email{}).Where("id = ?", bounced.ID).
		Update("kept", `{"subject":"Your invoice","message":"Hi Maya"}`).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/invoices/" + sent.Number + "/void", cookie: sam,
		body: map[string]any{"reason": "Billed twice.", "confirm": sent.Number}}), http.StatusOK, "")
	rec := a.do(request{method: http.MethodPost, path: one + "/resend", cookie: sam, body: map[string]any{"to": "a@kestrel.example"}})
	expect(t, rec, http.StatusConflict, "conflict")
	if r := decode[emailRecordBody](t, a.do(request{method: http.MethodGet, path: one, cookie: sam})); r.Resendable ||
		r.Invoice.Status != "void" {
		t.Fatalf("void: %+v", r)
	}
	if a.rows(&models.Email{}) != 1 || a.rows(&models.Email{}, "handled_at IS NOT NULL") != 0 {
		t.Fatal("something was written")
	}
}

// Whoever reads the records sees what an email said; only those who may
// send again deal with a failure.
func TestWhoDealsWithFailedEmails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sentDraft(t, a, sam)
	bounced := bounce(t, a)
	one := fmt.Sprintf("/api/v1/admin/emails/%d", bounced.ID)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer sees the message", kim, request{method: http.MethodGet, path: one + "/message"}, http.StatusOK},
		{"a Viewer marks it handled", kim, request{method: http.MethodPut, path: one + "/handled"}, http.StatusForbidden},
		{"a Viewer sends it again", kim, request{method: http.MethodPost, path: one + "/resend",
			body: map[string]any{"to": "a@kestrel.example"}}, http.StatusForbidden},
		{"Staff see the message", lee, request{method: http.MethodGet, path: one + "/message"}, http.StatusForbidden},
		{"nobody sees the message", nil, request{method: http.MethodGet, path: one + "/message"}, http.StatusUnauthorized},
		{"Billing marks it handled", pat, request{method: http.MethodPut, path: one + "/handled"}, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// A failure is dealt with whole or not at all: a database that fails answers
// 500, and leaves the email waiting on Failed, its customer as they were.
func TestDealingWithAFailedEmailWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"marking it handled", request{method: http.MethodPut, path: "/handled"},
			testsupport.Fault{Op: testsupport.Update, Table: "emails"}},
		// Where its invoices go is changed first, and on the Activity page,
		// so the trail fails that before the email goes.
		{"sending it again", request{method: http.MethodPost, path: "/resend",
			body: map[string]any{"to": "a@kestrel.example", "billing": true}}, trail},
		{"showing it", request{method: http.MethodGet, path: "/message"}, testsupport.Fault{Op: testsupport.Row, Table: "emails"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAPI(t, "http://localhost:8080")
			sam := billing(t, a)
			sentDraft(t, a, sam)
			bounced := bounce(t, a)
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.path, tt.req.cookie = fmt.Sprintf("/api/v1/admin/emails/%d", bounced.ID)+tt.req.path, sam
			failed(t, a.do(tt.req))
			var kestrel models.Customer
			if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
				t.Fatal(err)
			}
			if a.rows(&models.Email{}, "handled_at IS NOT NULL") != 0 || a.rows(&models.Email{}) != 1 ||
				!slices.Equal(kestrel.SendTo, []string{"billing@kestrel.example"}) {
				t.Fatal("part of it was done")
			}
		})
	}
}
