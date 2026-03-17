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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/testsupport"
)

// portalPaymentsBody is the portal's Payments page as it reads it.
type portalPaymentsBody struct {
	PaidThisYear []struct {
		Currency string `json:"currency"`
		Amount   int64  `json:"amount"`
	} `json:"paid_this_year"`
	ThisYear int64 `json:"this_year"`
	Payments []struct {
		Number     string   `json:"number"`
		Receipt    string   `json:"receipt"`
		ReceivedOn string   `json:"received_on"`
		Method     string   `json:"method"`
		Reference  string   `json:"reference"`
		Amount     int64    `json:"amount"`
		Fee        int64    `json:"fee"`
		Currency   string   `json:"currency"`
		ByHand     bool     `json:"by_hand"`
		Invoices   []string `json:"invoices"`
	} `json:"payments"`
}

// paidByCheck is Kestrel Law's sent invoice, paid in full by check 3134,
// and the number the payment took, which is the year's first.
func paidByCheck(t *testing.T, a *api, sam *http.Cookie) (invoice sentBody, number string) {
	t.Helper()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(sent.Total, sent.Number, sent.Total)}), http.StatusCreated, "")
	return sent, "PAY-" + time.Now().UTC().Format("2006") + "-0001"
}

// A signed-in customer lists the payments they made, with what they paid
// this year, and opens each one's receipt, shown or saved; a customer who has
// paid nothing has none, and nothing paid this year.
func TestThePortalsPayments(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	harbor := a.harborPineSignedIn(sam)
	sent, number := paidByCheck(t, a, sam)
	receipt := "RCT" + number[3:]

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	got := decode[portalPaymentsBody](t, rec)
	if got.ThisYear != 1 || len(got.PaidThisYear) != 1 || got.PaidThisYear[0].Currency != "USD" ||
		got.PaidThisYear[0].Amount != sent.Total || len(got.Payments) != 1 {
		t.Fatalf("the payments: %s", rec.Body)
	}
	// The business is in UTC, as a new one is, and a payment recorded with
	// no day came in today.
	if p := got.Payments[0]; p.Number != number || p.Receipt != receipt ||
		p.ReceivedOn != time.Now().UTC().Format(time.DateOnly) || p.Method != "check" || p.Reference != "3134" ||
		p.Amount != sent.Total || p.Fee != 0 || p.Currency != "USD" || !p.ByHand || !slices.Equal(p.Invoices, []string{sent.Number}) {
		t.Errorf("the payment: %+v", p)
	}
	if strings.Contains(rec.Body.String(), "Sam") {
		t.Errorf("the payments name who recorded them: %s", rec.Body)
	}

	name := receipt + " Kestrel Law.pdf"
	for _, c := range []struct{ query, kind string }{{"", "inline"}, {"?download=1", "attachment"}} {
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments/" + number + "/receipt" + c.query,
			cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		h := rec.Header()
		if h.Get("Content-Type") != "application/pdf" || h.Get("Cache-Control") != "no-store" ||
			!strings.HasPrefix(h.Get("Content-Disposition"), c.kind+`; filename="`+name) ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("the receipt%s: %v", c.query, h)
		}
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments", cookie: harbor})
	expect(t, rec, http.StatusOK, "")
	none := decode[portalPaymentsBody](t, rec)
	if none.ThisYear != 0 || len(none.PaidThisYear) != 1 || none.PaidThisYear[0].Amount != 0 ||
		!strings.Contains(rec.Body.String(), `"payments":[]`) {
		t.Errorf("nothing paid: %s", rec.Body)
	}
}

// Only a customer signed in lists anything, and opens only a receipt of
// their own: another's and a number nobody has are not found alike.
func TestThePortalsPaymentsRefused(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	harbor := a.harborPineSignedIn(sam)
	_, number := paidByCheck(t, a, sam)
	receipt := "/api/v1/portal/payments/" + number + "/receipt"
	tests := []struct {
		name   string
		cookie *http.Cookie
		path   string
		status int
		code   string
	}{
		{"nobody lists them", nil, "/api/v1/portal/payments", http.StatusUnauthorized, "unauthorized"},
		{"nobody opens a receipt", nil, receipt, http.StatusUnauthorized, "unauthorized"},
		{"staff open one", sam, receipt, http.StatusUnauthorized, "unauthorized"},
		{"another customer opens it", harbor, receipt, http.StatusNotFound, "not_found"},
		{"a number nobody has", kestrel, "/api/v1/portal/payments/PAY-1999-0001/receipt", http.StatusNotFound, "not_found"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: c.path, cookie: c.cookie}), c.status, c.code)
		})
	}
}

// The portal's payments and a receipt, when the database fails, answer 500,
// and say nothing of why.
func TestThePortalsPaymentsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()
	_, number := paidByCheck(t, a, sam)
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payments"})
	for _, path := range []string{"/api/v1/portal/payments", "/api/v1/portal/payments/" + number + "/receipt"} {
		failed(t, a.do(request{method: http.MethodGet, path: path, cookie: cookie}))
	}
}
