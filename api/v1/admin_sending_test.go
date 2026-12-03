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
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// offeredBody is the email the send window offers.
type offeredBody struct {
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Message string   `json:"message"`
	Number  string   `json:"number"`
	Paying  []string `json:"paying"`
	Credit  int64    `json:"credit"`
}

// sheetBody is what a sent invoice prints, as both its page and its link
// are sent it.
type sheetBody struct {
	Number   string `json:"number"`
	Status   string `json:"status"`
	Today    string `json:"today"`
	Title    string `json:"title"`
	IssuedOn string `json:"issued_on"`
	DueOn    string `json:"due_on"`
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
	// AmountPaid is what payments have paid of Total, AmountCredit what of
	// it account credit paid, Balance what is left to pay, Clearing what of
	// it bank payments still clearing bring, and PaidOn the day it was paid
	// in full.
	AmountPaid   int64  `json:"amount_paid"`
	AmountCredit int64  `json:"amount_credit"`
	Balance      int64  `json:"balance"`
	Clearing     int64  `json:"clearing"`
	PaidOn       string `json:"paid_on"`
	TermsDays    int    `json:"terms_days"`
	Lines        []struct {
		Product     string `json:"product"`
		Description string `json:"description"`
		Amount      int64  `json:"amount"`
	} `json:"lines"`
	Taxes  []taxLineBody `json:"taxes"`
	SentAs struct {
		Business struct {
			Name       string `json:"name"`
			DateFormat string `json:"date_format"`
		} `json:"business"`
		Customer struct {
			Name         string `json:"name"`
			Contact      string `json:"contact"`
			Email        string `json:"email"`
			AddressLine1 string `json:"address_line1"`
			City         string `json:"city"`
			Region       string `json:"region"`
			Postcode     string `json:"postcode"`
			Country      string `json:"country"`
		} `json:"customer"`
		ShowRates  bool        `json:"show_rates"`
		TaxHeading bool        `json:"tax_heading"`
		FootNote   string      `json:"foot_note"`
		Language   string      `json:"language"`
		Paying     *payingBody `json:"paying"`
	} `json:"sent_as"`
}

// sentBody is a sent invoice as its page is sent it.
type sentBody struct {
	sheetBody
	ID         uint64       `json:"id"`
	Customer   namedBody    `json:"customer"`
	SendTo     []string     `json:"send_to"`
	SentBy     string       `json:"sent_by"`
	SentAt     *string      `json:"sent_at"`
	VoidedBy   string       `json:"voided_by"`
	VoidedAt   *string      `json:"voided_at"`
	VoidReason string       `json:"void_reason"`
	StaffLink  string       `json:"staff_link"`
	ReminderTo []string     `json:"reminder_to"`
	Clearing   int64        `json:"clearing"`
	Payments   []paidByBody `json:"payments"`
	History    []struct {
		ActorKind string         `json:"actor_kind"`
		ActorName string         `json:"actor_name"`
		Action    string         `json:"action"`
		Details   map[string]any `json:"details"`
	} `json:"history"`
	Autopay string `json:"autopay"`
}

// paidByBody is a payment as an invoice's page lists it, with how much of
// it went to the invoice.
type paidByBody struct {
	Number     string `json:"number"`
	Status     string `json:"status"`
	Method     string `json:"method"`
	Reference  string `json:"reference"`
	ReceivedOn string `json:"received_on"`
	RecordedBy string `json:"recorded_by"`
	Amount     int64  `json:"amount"`
	FromCredit bool   `json:"from_credit"`
	AppliedOn  string `json:"applied_on"`
	AppliedBy  string `json:"applied_by"`
	Autopay    bool   `json:"autopay"`
}

// historyOf is what each entry in a page's History records, in its order.
func historyOf(s sentBody) []string {
	out := make([]string, 0, len(s.History))
	for _, h := range s.History {
		out = append(out, h.Action)
	}
	return out
}

// emailed are the links the outbox's emails carry, the first first.
func (a *api) emailed() []string {
	a.t.Helper()
	var rows []models.Email
	if err := a.db.Where("template = ?", "invoice").Order("id").Find(&rows).Error; err != nil {
		a.t.Fatal(err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		raw, err := a.keys.OpenParams(r.ParamsSealed)
		if err != nil {
			a.t.Fatal(err)
		}
		var params map[string]any
		if err := json.Unmarshal(raw, &params); err != nil {
			a.t.Fatal(err)
		}
		out = append(out, params["link"].(string))
	}
	return out
}

// tokenOf is the token at the end of a link.
func tokenOf(t *testing.T, link string) string {
	t.Helper()
	_, token, ok := strings.Cut(link, "/i/")
	if !ok || token == "" {
		t.Fatalf("%q is not an invoice's link", link)
	}
	return token
}

// sendBody is what the send window sends.
func sendBody(to ...string) map[string]any {
	return map[string]any{"to": to, "subject": "Your invoice", "message": "Hi Maya,\n\nHere it is."}
}

// sentDraft is Kestrel Law's redesign, made and sent by Sam to the firm's
// billing address.
func sentDraft(t *testing.T, a *api, sam *http.Cookie) sentBody {
	t.Helper()
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	rec := a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", d.ID),
		cookie: sam, body: sendBody("billing@kestrel.example")})
	expect(t, rec, http.StatusOK, "")
	return decode[sentBody](t, rec)
}

// Two drafts offered the one number: the first sent takes it, and the other,
// sent with its email written for it, is refused with the number it would be
// given now, which it then is.
func TestSendingADraftWhoseNumberWasTaken(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	year := time.Now().UTC().Format("2006")
	draft := func() string {
		d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
			body: redesignBody("kestrel-law")}))
		return fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	}
	first, second := draft(), draft()
	offered := func(path string) string {
		rec := a.do(request{method: http.MethodGet, path: path + "/email", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[offeredBody](t, rec).Number
	}
	number := offered(second)
	if number != "INV-"+year+"-0001" || offered(first) != number {
		t.Fatalf("offered %q, want both drafts offered the first number", number)
	}
	writtenFor := func(n string) map[string]any {
		body := sendBody("billing@kestrel.example")
		body["number"] = n
		return body
	}
	expect(t, a.do(request{method: http.MethodPost, path: first + "/send", cookie: sam, body: writtenFor(number)}), http.StatusOK, "")

	rec := a.do(request{method: http.MethodPost, path: second + "/send", cookie: sam, body: writtenFor(number)})
	expect(t, rec, http.StatusConflict, "number_changed")
	now := "INV-" + year + "-0002"
	if e := decode[errorBody](t, rec); e.Details["number"] != now || e.Details["was"] != number {
		t.Fatalf("refused: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: second + "/send", cookie: sam, body: writtenFor(now)})
	expect(t, rec, http.StatusOK, "")
	if got := decode[sentBody](t, rec).Number; got != now {
		t.Errorf("sent as %q, want %q", got, now)
	}
}

// A draft is offered its email, sent, listed on its tabs, opened on its
// page, sent again, opened by its link, renewed once that runs out, given a
// fresh link for staff, and voided, through the API; each step is on the
// Activity page, leading to the invoice by its number.
func TestSendingThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := time.Now().UTC().Format(time.DateOnly)
	number := fmt.Sprintf("INV-%s-0001", today[:4])
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))

	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/email", d.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got, want := decode[offeredBody](t, rec), (offeredBody{
		To: []string{"billing@kestrel.example"}, Subject: "New invoice: Website redesign",
		Message: "Hi Maya,\n\nHere is invoice " + number + ", for Website redesign.", Number: number,
	}); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("the email offered: %s", rec.Body)
	}

	// Sent as the window sends it, with the number its email was written for.
	written := sendBody("billing@kestrel.example")
	written["number"] = number
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", d.ID), cookie: sam,
		body: written})
	expect(t, rec, http.StatusOK, "")
	sent := decode[sentBody](t, rec)
	if sent.ID != d.ID || sent.Number != number || sent.Status != "due" || sent.Today != today ||
		sent.Customer != (namedBody{"kestrel-law", "Kestrel Law"}) || !slices.Equal(sent.SendTo, []string{"billing@kestrel.example"}) ||
		sent.SentBy != "Sam Ortiz" || sent.SentAt == nil || sent.VoidedAt != nil || sent.Total != 227412 || len(sent.Lines) != 3 ||
		sent.Lines[1].Product != "" || sent.Lines[1].Description != "Desktop workstation" ||
		taxed(sent.Taxes) != " state:VT/ 6% on 111600 = 6696 local:VT/Burlington 1% on 111600 = 1116" ||
		sent.SentAs.Customer.Name != "Kestrel Law" || sent.SentAs.Customer.Contact != "Maya Brooks" ||
		sent.SentAs.Customer.AddressLine1 != "12 Church Street" || sent.SentAs.Customer.Country != "US" ||
		sent.SentAs.Business.DateFormat != "month_day_year" || sent.SentAs.Language != "en" ||
		!strings.HasPrefix(sent.StaffLink, "http://localhost:8080/i/") ||
		!slices.Equal(historyOf(sent), []string{"invoices.sent", "invoices.draft_made"}) {
		t.Fatalf("sent: %s", rec.Body)
	}
	if h := sent.History[0]; h.ActorKind != "staff" || h.ActorName != "Sam Ortiz" || h.Details["number"] != number {
		t.Errorf("the sending's entry: %+v", h)
	}
	page := "/api/v1/admin/invoices/" + number
	rec = a.do(request{method: http.MethodGet, path: page, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[sentBody](t, rec); got.Number != number || got.StaffLink != sent.StaffLink {
		t.Fatalf("its page: %s", rec.Body)
	}

	// On the tabs, it is due, and nothing is overdue, until its due day has
	// gone by.
	list := decode[invoicesBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices?status=due", cookie: sam}))
	if list.Total != 1 || list.Items[0].Number != number || list.Items[0].Status != "due" ||
		list.Counts.All != 1 || list.Counts.Draft != 0 || list.Counts.Due != 1 || list.Counts.Overdue != 0 || list.Counts.Void != 0 {
		t.Fatalf("listed as due: %+v", list)
	}
	overdue := func() int64 {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/overdue", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Count int64 `json:"count"`
		}](t, rec).Count
	}
	if n := overdue(); n != 0 {
		t.Errorf("%d overdue, want none", n)
	}
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", d.ID).Update("due_on", yesterday).Error; err != nil {
		t.Fatal(err)
	}
	if n := overdue(); n != 1 {
		t.Errorf("%d overdue, want it", n)
	}
	// The list says which day it worked that out on, for the page to count
	// how late each is.
	list = decode[invoicesBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices?status=overdue", cookie: sam}))
	if list.Total != 1 || list.Items[0].Status != "overdue" || list.Counts.Due != 0 || list.Counts.Overdue != 1 ||
		list.Today != time.Now().UTC().Format(time.DateOnly) {
		t.Fatalf("listed as overdue: %+v", list)
	}

	// Sent again, to another address, with the email it would be sent with.
	rec = a.do(request{method: http.MethodGet, path: page + "/email", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[offeredBody](t, rec); got.Number != number || !slices.Equal(got.To, []string{"billing@kestrel.example"}) {
		t.Fatalf("the email offered again: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: page + "/send", cookie: sam, body: sendBody("ap@kestrel.example")})
	expect(t, rec, http.StatusOK, "")
	if got := decode[sentBody](t, rec); got.Status != "overdue" || historyOf(got)[0] != "invoices.sent_again" {
		t.Fatalf("sent again: %s", rec.Body)
	}

	// The second email's link opens the invoice to anybody, and names no
	// product of the business's.
	links := a.emailed()
	if len(links) != 2 {
		t.Fatalf("%d emails, want 2", len(links))
	}
	token := tokenOf(t, links[1])
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/links/" + token})
	expect(t, rec, http.StatusOK, "")
	opened := decode[sheetBody](t, rec)
	if opened.Number != number || opened.Status != "overdue" || opened.Today != today || opened.Total != 227412 ||
		len(opened.Lines) != 3 || opened.Lines[1].Product != "" || opened.SentAs.Customer.Name != "Kestrel Law" ||
		strings.Contains(rec.Body.String(), "hw-7020") {
		t.Fatalf("opened by its link: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/renewals"}), http.StatusConflict, "conflict")

	// Run out, the link says so, and offers a fresh one to the address it
	// went to.
	if err := a.db.Model(&models.DocumentLink{}).Where("email = ?", "ap@kestrel.example").
		Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/links/" + token})
	expect(t, rec, http.StatusGone, "link_expired")
	if e := decode[errorBody](t, rec); e.Details["number"] != number || e.Details["sent_to"] != "a•••@kestrel.example" ||
		e.Details["stopped_at"] == nil {
		t.Fatalf("run out: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/renewals"})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		SentTo string `json:"sent_to"`
	}](t, rec); got.SentTo != "a•••@kestrel.example" {
		t.Fatalf("renewed: %s", rec.Body)
	}
	if links := a.emailed(); len(links) != 3 || links[2] == links[1] {
		t.Fatalf("emails' links %q, want a fresh third", links)
	}

	// Staff get a fresh link of their own to copy.
	rec = a.do(request{method: http.MethodPost, path: page + "/link", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[sentBody](t, rec); got.StaffLink == "" || got.StaffLink == sent.StaffLink {
		t.Fatalf("a fresh link: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPut, path: page + "/void", cookie: sam,
		body: map[string]any{"reason": "Billed twice.", "confirm": number}})
	expect(t, rec, http.StatusOK, "")
	voided := decode[sentBody](t, rec)
	if voided.Status != "void" || voided.VoidedBy != "Sam Ortiz" || voided.VoidedAt == nil || voided.VoidReason != "Billed twice." ||
		historyOf(voided)[0] != "invoices.voided" {
		t.Fatalf("voided: %s", rec.Body)
	}
	if n := overdue(); n != 0 {
		t.Errorf("%d overdue once it is void, want none", n)
	}

	// The trail leads to the invoice, by its number, as it stands now.
	trail := decode[invoiceEntriesBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=invoices", cookie: sam}))
	var got []string
	for _, e := range trail.Items {
		if e.Invoice == nil || e.Invoice.Number != number || e.Invoice.Status != "void" {
			t.Errorf("entry %s leads to %+v", e.Action, e.Invoice)
		}
		got = append(got, e.Action)
	}
	if want := []string{
		"invoices.voided", "invoices.link_renewed", "invoices.viewed", "invoices.sent_again", "invoices.sent", "invoices.draft_made",
	}; !slices.Equal(got, want) {
		t.Errorf("trail %q, want %q", got, want)
	}
}

// Everybody signed in reads sent invoices, the emails they would be sent
// with and how many are overdue; Billing sends and voids them, and Staff do
// neither; nobody signed out reaches any of it, while an invoice's link
// needs nobody signed in.
func TestWhoReachesSending(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	sent := sentDraft(t, a, sam)
	page := "/api/v1/admin/invoices/" + sent.Number
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	draft := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	void := map[string]any{"reason": "Billed twice.", "confirm": sent.Number}

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer opens one", kim, request{method: http.MethodGet, path: page}, http.StatusOK},
		{"a Viewer reads its email", kim, request{method: http.MethodGet, path: page + "/email"}, http.StatusOK},
		{"a Viewer reads a draft's email", kim, request{method: http.MethodGet, path: draft + "/email"}, http.StatusOK},
		{"a Viewer counts the overdue", kim, request{method: http.MethodGet, path: "/api/v1/admin/invoices/overdue"}, http.StatusOK},
		{"a Viewer sends a draft", kim, request{method: http.MethodPost, path: draft + "/send", body: sendBody("a@kestrel.example")},
			http.StatusForbidden},
		{"a Viewer sends one again", kim, request{method: http.MethodPost, path: page + "/send", body: sendBody("a@kestrel.example")},
			http.StatusForbidden},
		{"a Viewer makes a link", kim, request{method: http.MethodPost, path: page + "/link"}, http.StatusForbidden},
		{"a Viewer voids one", kim, request{method: http.MethodPut, path: page + "/void", body: void}, http.StatusForbidden},
		{"Staff send a draft", lee, request{method: http.MethodPost, path: draft + "/send", body: sendBody("a@kestrel.example")},
			http.StatusForbidden},
		{"Staff void one", lee, request{method: http.MethodPut, path: page + "/void", body: void}, http.StatusForbidden},
		{"Billing sends one again", pat, request{method: http.MethodPost, path: page + "/send", body: sendBody("a@kestrel.example")},
			http.StatusOK},
		{"Billing makes a link", pat, request{method: http.MethodPost, path: page + "/link"}, http.StatusOK},
		{"Billing sends a draft", pat, request{method: http.MethodPost, path: draft + "/send", body: sendBody("a@kestrel.example")},
			http.StatusOK},
		{"Billing voids one", pat, request{method: http.MethodPut, path: page + "/void", body: void}, http.StatusOK},
		{"nobody opens one", nil, request{method: http.MethodGet, path: page}, http.StatusUnauthorized},
		{"nobody sends a draft", nil, request{method: http.MethodPost, path: draft + "/send", body: sendBody("a@kestrel.example")},
			http.StatusUnauthorized},
		{"nobody opens its link", nil, request{method: http.MethodGet, path: "/api/v1/links/" + tokenOf(t, sent.StaffLink)},
			http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read or done is refused before anything is written: a body
// that is not the window, a part the service refuses (naming its field), a
// draft by an ID that is not a number, an invoice or a link nobody has, a
// link that still opens, and voiding twice.
func TestSendingRefusesWhatItCannotDo(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	page := "/api/v1/admin/invoices/" + sent.Number
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	draft := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	staffs := tokenOf(t, sent.StaffLink)
	nobody := "/api/v1/admin/invoices/INV-1999-0042"

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
		code   string
		field  string
	}{
		{"sending a body that is not the window", sam, request{method: http.MethodPost, path: draft + "/send", body: "to"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"sending to nobody", sam, request{method: http.MethodPost, path: draft + "/send", body: sendBody()},
			http.StatusUnprocessableEntity, "validation_failed", "to"},
		{"sending a draft by an ID that is not one", sam, request{method: http.MethodPost,
			path: "/api/v1/admin/invoices/drafts/first/send", body: sendBody("a@kestrel.example")},
			http.StatusBadRequest, "bad_request", ""},
		{"the email of a draft by an ID that is not one", sam, request{method: http.MethodGet,
			path: "/api/v1/admin/invoices/drafts/first/email"}, http.StatusBadRequest, "bad_request", ""},
		{"the email of a draft nobody has", sam, request{method: http.MethodGet,
			path: "/api/v1/admin/invoices/drafts/99/email"}, http.StatusNotFound, "not_found", ""},
		{"sending a draft that was sent", sam, request{method: http.MethodPost,
			path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", sent.ID), body: sendBody("a@kestrel.example")},
			http.StatusConflict, "conflict", ""},
		{"an invoice nobody has", sam, request{method: http.MethodGet, path: nobody}, http.StatusNotFound, "not_found", ""},
		{"its email", sam, request{method: http.MethodGet, path: nobody + "/email"}, http.StatusNotFound, "not_found", ""},
		{"sending it again", sam, request{method: http.MethodPost, path: nobody + "/send", body: sendBody("a@kestrel.example")},
			http.StatusNotFound, "not_found", ""},
		{"sending again a body that is not the window", sam, request{method: http.MethodPost, path: page + "/send", body: 7},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a link to it", sam, request{method: http.MethodPost, path: nobody + "/link"}, http.StatusNotFound, "not_found", ""},
		{"voiding with a body that is not the window", sam, request{method: http.MethodPut, path: page + "/void", body: "why"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"voiding with another number typed", sam, request{method: http.MethodPut, path: page + "/void",
			body: map[string]any{"reason": "Billed twice.", "confirm": "INV"}}, http.StatusUnprocessableEntity, "validation_failed",
			"confirm"},
		{"a link that opens nothing", nil, request{method: http.MethodGet, path: "/api/v1/links/nothing"},
			http.StatusNotFound, "not_found", ""},
		{"renewing a link that opens nothing", nil, request{method: http.MethodPost, path: "/api/v1/links/nothing/renewals"},
			http.StatusNotFound, "not_found", ""},
		{"renewing a link that still opens", nil, request{method: http.MethodPost, path: "/api/v1/links/" + staffs + "/renewals"},
			http.StatusConflict, "conflict", ""},
	}
	before := []int64{a.rows(&models.Invoice{}, "status = ?", "due"), a.rows(&models.DocumentLink{}),
		a.rows(&models.Email{}), a.rows(&models.Activity{})}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			rec := a.do(tt.req)
			expect(t, rec, tt.status, tt.code)
			if tt.field != "" {
				if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
					t.Errorf("field %v, want %s", got, tt.field)
				}
			}
		})
	}
	after := []int64{a.rows(&models.Invoice{}, "status = ?", "due"), a.rows(&models.DocumentLink{}),
		a.rows(&models.Email{}), a.rows(&models.Activity{})}
	if !slices.Equal(after, before) {
		t.Errorf("a refusal wrote: due invoices, links, emails and entries went from %v to %v", before, after)
	}

	expect(t, a.do(request{method: http.MethodPut, path: page + "/void", cookie: sam,
		body: map[string]any{"reason": "Billed twice.", "confirm": sent.Number}}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPut, path: page + "/void", cookie: sam,
		body: map[string]any{"reason": "Again.", "confirm": sent.Number}}), http.StatusConflict, "conflict")
}

// A database that fails is a 500 that says nothing of why, from each of the
// sending endpoints, and what it fails is not done.
func TestSendingWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	page := "/api/v1/admin/invoices/" + sent.Number
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	draft := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	link := "/api/v1/links/" + tokenOf(t, a.emailed()[0])
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"a draft's email", q("invoices", 0), request{method: http.MethodGet, path: draft + "/email", cookie: sam}},
		{"sending a draft", trail, request{method: http.MethodPost, path: draft + "/send", cookie: sam,
			body: sendBody("a@kestrel.example")}},
		{"counting the overdue", q("invoices", 0), request{method: http.MethodGet, path: "/api/v1/admin/invoices/overdue", cookie: sam}},
		{"opening one", q("invoices", 0), request{method: http.MethodGet, path: page, cookie: sam}},
		{"its email", q("invoices", 0), request{method: http.MethodGet, path: page + "/email", cookie: sam}},
		{"sending it again", trail, request{method: http.MethodPost, path: page + "/send", cookie: sam,
			body: sendBody("a@kestrel.example")}},
		{"making a link", q("invoices", 0), request{method: http.MethodPost, path: page + "/link", cookie: sam}},
		{"voiding it", trail, request{method: http.MethodPut, path: page + "/void", cookie: sam,
			body: map[string]any{"reason": "Billed twice.", "confirm": sent.Number}}},
		{"opening its link", q("document_links", 0), request{method: http.MethodGet, path: link}},
		{"renewing its link", q("document_links", 0), request{method: http.MethodPost, path: link + "/renewals"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counts := func() []int64 {
				return []int64{a.rows(&models.Invoice{}, "status = ?", "due"), a.rows(&models.DocumentLink{}),
					a.rows(&models.Email{}), a.rows(&models.Activity{})}
			}
			before := counts()
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				rec := a.do(tt.req)
				expect(t, rec, http.StatusInternalServerError, "internal_error")
				if strings.Contains(rec.Body.String(), "injected") {
					t.Errorf("the 500 says why: %s", rec.Body)
				}
			})
			if after := counts(); !slices.Equal(after, before) {
				t.Errorf("the failure wrote: %v, then %v", before, after)
			}
		})
	}
}

// An entry in an invoice's history whose details are not JSON, as a row
// brought in from elsewhere might be, is sent with none rather than spoiling
// the whole page.
func TestAHistoryEntryWithoutDetails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	if err := a.db.Model(&models.Activity{}).Where("action = ?", "invoices.sent").Update("details", "").Error; err != nil {
		t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + sent.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	var got struct {
		History []struct {
			Action  string          `json:"action"`
			Details json.RawMessage `json:"details"`
		} `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.History) != 2 ||
		got.History[0].Action != "invoices.sent" || string(got.History[0].Details) != "{}" {
		t.Fatalf("history %s (%v)", rec.Body, err)
	}
}
