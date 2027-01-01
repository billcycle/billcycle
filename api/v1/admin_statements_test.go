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
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// statementOffered is the email a statement would be sent with, as the
// window reads it.
type statementOffered struct {
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Message string   `json:"message"`
	From    string   `json:"from"`
	Today   string   `json:"today"`
}

// statementSent is a statement as it was sent.
type statementSent struct {
	ID    uint64   `json:"id"`
	To    []string `json:"to"`
	From  string   `json:"from"`
	Until string   `json:"until"`
}

// statements is where Kestrel Law's statements are sent and opened.
const statements = "/api/v1/admin/customers/kestrel-law/statements"

// A customer's statement is offered with its email, sent, and opened again
// as it was sent, by staff and from the email, and by the customer in the
// portal, who opens no other customer's.
func TestSendingAStatementThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sentDraft(t, a, sam)

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/statement/outgoing", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	offered := decode[statementOffered](t, rec)
	if len(offered.To) != 1 || offered.To[0] != "billing@kestrel.example" || !strings.HasPrefix(offered.Subject, "Your statement, ") ||
		offered.Message != "Hi Maya,\n\nHere is your statement of account." || !strings.HasSuffix(offered.From, "-01") ||
		offered.Today <= offered.From {
		t.Fatalf("offered %s", rec.Body)
	}

	body := sendBody("billing@kestrel.example")
	body["from"] = offered.Today
	rec = a.do(request{method: http.MethodPost, path: statements, cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	sent := decode[statementSent](t, rec)
	if sent.ID == 0 || len(sent.To) != 1 || sent.From != offered.Today || sent.Until != offered.Today {
		t.Fatalf("sent %s", rec.Body)
	}

	one := fmt.Sprintf("%s/%d", statements, sent.ID)
	rec = a.do(request{method: http.MethodGet, path: one, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	pdf := rec.Body.Bytes()
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline; ") {
		t.Fatalf("staff open %q", rec.Header())
	}
	rec = a.do(request{method: http.MethodGet, path: one + "?download=1", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment; ") {
		t.Errorf("staff download %q", rec.Header())
	}

	// The email says which statement it carried, to staff and to the
	// customer, who each open the PDF that was sent.
	var e models.Email
	if err := a.db.Where("template = ?", "statement").First(&e).Error; err != nil {
		t.Fatal(err)
	}
	type message struct {
		Statement *struct {
			ID       uint64 `json:"id"`
			Customer string `json:"customer"`
		} `json:"statement"`
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/emails/%d/message", e.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if m := decode[message](t, rec); m.Statement == nil || m.Statement.ID != sent.ID || m.Statement.Customer != "kestrel-law" {
		t.Errorf("staff see the message of %s", rec.Body)
	}
	maya := a.kestrelSignedIn()
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/portal/emails/%d", e.ID), cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if m := decode[message](t, rec); m.Statement == nil || m.Statement.ID != sent.ID || m.Statement.Customer != "" {
		t.Errorf("the customer sees the message of %s", rec.Body)
	}
	theirs := fmt.Sprintf("/api/v1/portal/statements/%d", sent.ID)
	rec = a.do(request{method: http.MethodGet, path: theirs, cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if !bytes.Equal(rec.Body.Bytes(), pdf) {
		t.Error("the customer opens another PDF than the one sent")
	}
	other := a.harborCustomer()
	for name, tt := range map[string]struct {
		path   string
		cookie *http.Cookie
		status int
		code   string
	}{
		"another customer's, in the portal":  {theirs, a.portalSignIn(other), http.StatusNotFound, "not_found"},
		"one by a word, in the portal":       {"/api/v1/portal/statements/first", maya, http.StatusBadRequest, "bad_request"},
		"another customer's, by staff":       {fmt.Sprintf("/api/v1/admin/customers/%s/statements/%d", other.Slug, sent.ID), sam, http.StatusNotFound, "not_found"},
		"one by a word":                      {statements + "/first", sam, http.StatusBadRequest, "bad_request"},
		"that of a customer nobody has":      {fmt.Sprintf("/api/v1/admin/customers/nobody/statements/%d", sent.ID), sam, http.StatusNotFound, "not_found"},
		"the email to a customer nobody has": {"/api/v1/admin/customers/nobody/statement/outgoing", sam, http.StatusNotFound, "not_found"},
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: tt.path, cookie: tt.cookie}), tt.status, tt.code)
		})
	}
}

// Whoever sees customers opens a statement; only whoever sends invoices
// sends one, or is offered its email. What the window gets wrong names its
// field, and a send the database fails leaves nothing.
func TestAStatementNotSentThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	const kimPassword = "kim-keeps-the-books-2026"
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	rec := a.do(request{method: http.MethodPost, path: statements, cookie: sam, body: sendBody("billing@kestrel.example")})
	expect(t, rec, http.StatusCreated, "")
	one := fmt.Sprintf("%s/%d", statements, decode[statementSent](t, rec).ID)
	expect(t, a.do(request{method: http.MethodGet, path: one, cookie: kim}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: statements, cookie: kim, body: sendBody("billing@kestrel.example")}),
		http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/statement/outgoing", cookie: kim}),
		http.StatusForbidden, "forbidden")

	rec = a.do(request{method: http.MethodPost, path: statements, cookie: sam, body: sendBody()})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec).Details["field"]; got != "to" {
		t.Errorf("a statement to nobody names %v", got)
	}
	expect(t, a.do(request{method: http.MethodPost, path: statements, cookie: sam, raw: []byte("{")}),
		http.StatusUnprocessableEntity, "validation_failed")

	kept, queued := a.rows(&models.Statement{}), a.rows(&models.Email{})
	testsupport.Fail(t, a.db, trail)
	failed(t, a.do(request{method: http.MethodPost, path: statements, cookie: sam, body: sendBody("billing@kestrel.example")}))
	if a.rows(&models.Statement{}) != kept || a.rows(&models.Email{}) != queued {
		t.Error("a send that failed left something behind")
	}
}

// statementsOffered is what the window that sends several their statements
// opens with.
type statementsOffered struct {
	Currency  string `json:"currency"`
	From      string `json:"from"`
	Today     string `json:"today"`
	Customers []struct {
		Slug      string   `json:"slug"`
		Name      string   `json:"name"`
		Total     int64    `json:"total"`
		Overdue   int64    `json:"overdue"`
		To        []string `json:"to"`
		Archived  bool     `json:"archived"`
		SentToday bool     `json:"sent_today"`
	} `json:"customers"`
}

// Everybody who owes is offered their statement, and those chosen are sent
// theirs, the once that day, by whoever sends invoices and nobody else.
func TestSendingSeveralStatementsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sentDraft(t, a, sam)
	const kimPassword = "kim-keeps-the-books-2026"
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	const several = "/api/v1/admin/customers/statements"
	offered := func(asked string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodGet, path: several + "/outgoing" + asked, cookie: sam})
	}
	send := func(cookie *http.Cookie, body any) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: several, cookie: cookie, body: body})
	}

	rec := offered("?currency=usd")
	expect(t, rec, http.StatusOK, "")
	o := decode[statementsOffered](t, rec)
	if o.Currency != "USD" || !strings.HasSuffix(o.From, "-01") || o.Today <= o.From || len(o.Customers) != 1 {
		t.Fatalf("offered %s", rec.Body)
	}
	if c := o.Customers[0]; c.Slug != "kestrel-law" || c.Name != "Kestrel Law" || c.Total <= 0 || c.Overdue != 0 ||
		len(c.To) != 1 || c.To[0] != "billing@kestrel.example" || c.Archived || c.SentToday {
		t.Errorf("offered %+v", c)
	}
	rec = offered("?currency=dollars")
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec).Details["field"]; got != "currency" {
		t.Errorf("a currency there is none of names %v", got)
	}

	chosen := map[string]any{"customers": []string{"kestrel-law"}, "from": o.Today}
	expect(t, a.do(request{method: http.MethodGet, path: several + "/outgoing", cookie: kim}), http.StatusForbidden, "forbidden")
	expect(t, send(kim, chosen), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: several, cookie: sam, raw: []byte("{")}),
		http.StatusUnprocessableEntity, "validation_failed")
	rec = send(sam, map[string]any{"customers": []string{}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec).Details["field"]; got != "customers" {
		t.Errorf("statements to nobody name %v", got)
	}
	if a.rows(&models.Statement{}) != 0 {
		t.Error("a request refused sent a statement")
	}

	for _, want := range []string{`{"sent":1,"today":0}`, `{"sent":0,"today":1}`} {
		rec = send(sam, chosen)
		expect(t, rec, http.StatusOK, "")
		if got := strings.TrimSpace(rec.Body.String()); got != want {
			t.Errorf("came to %s, want %s", got, want)
		}
	}
	var kept models.Statement
	if err := a.db.Take(&kept).Error; err != nil || kept.StartsOn != o.Today || kept.SentBy != "Sam Ortiz" {
		t.Errorf("kept one from %s by %s (%v)", kept.StartsOn, kept.SentBy, err)
	}
	if o := decode[statementsOffered](t, offered("")); len(o.Customers) != 1 || !o.Customers[0].SentToday {
		t.Errorf("offered once it went: %+v", o)
	}
}
