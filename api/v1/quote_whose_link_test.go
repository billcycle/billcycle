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
	"net/http"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// The link staff copy from a quote's page approves the quote for whoever has
// it, which bills the customer. So only a role that may send invoices is
// given it, by the server: when the page is read, when the quote is sent and
// when a reminder of it is.
func TestOnlyWhoBillsIsGivenAQuotesLink(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	path := a.sentQuote(sam, a.quoteToday(sam))
	a.member("lee", "Lee Chan", models.RoleBilling, leePassword)
	a.member("pat", "Pat Doyle", models.RoleStaff, patPassword)
	a.member("kim", "Kim Reyes", models.RoleViewer, kimPassword)
	lee, pat := a.signIn("lee", leePassword, computerUA), a.signIn("pat", patPassword, computerUA)
	kim := a.signIn("kim", kimPassword, computerUA)

	send := map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}
	for _, tt := range []struct {
		name  string
		req   request
		given bool
	}{
		{"an Admin reads the page", request{method: http.MethodGet, path: path, cookie: sam}, true},
		{"Billing reads it", request{method: http.MethodGet, path: path, cookie: lee}, true},
		{"Staff read it", request{method: http.MethodGet, path: path, cookie: pat}, false},
		{"a Viewer reads it", request{method: http.MethodGet, path: path, cookie: kim}, false},
		{"Staff send a reminder", request{method: http.MethodPost, path: path + "/reminders", cookie: pat}, false},
		{"Staff send the quote again", request{method: http.MethodPost, path: path + "/send", cookie: pat, body: send}, false},
		{"Billing send it again", request{method: http.MethodPost, path: path + "/send", cookie: lee, body: send}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(tt.req)
			expect(t, rec, http.StatusOK, "")
			if got := decode[quotePageBody](t, rec); got.Status != "pending" || (got.Link != "") != tt.given {
				t.Errorf("the page of a quote that is %s has the link %q, want one: %v", got.Status, got.Link, tt.given)
			}
		})
	}
}

// A quote somebody who may not bill the customer sends to an address that is
// nobody's of the customer's opens there to be read, and is not answered
// there: nothing starts and nothing is billed. The same quote sent by them to
// the customer's own contact is answered as ever.
func TestAQuoteStaffSendElsewhereIsOnlyRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("pat", "Pat Doyle", models.RoleStaff, patPassword)
	pat := a.signIn("pat", patPassword, computerUA)

	body := planBody("kestrel-law", a.quoteToday(sam))
	body["send_to"], body["one_time_as"] = []string{"pat@elsewhere.example"}, "invoice"
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: pat, body: body})
	expect(t, rec, http.StatusCreated, "")
	path := "/api/v1/admin/quotes/" + decode[quoteBody](t, rec).Number
	sendTo := func(address string) (string, answeredBody) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPost, path: path + "/send", cookie: pat,
			body: map[string]any{"to": []string{address}, "subject": "Q", "message": "Hi."}}), http.StatusOK, "")
		links := a.quoteLinks()
		link := "/api/v1/quote-links/" + quoteToken(t, links[len(links)-1])
		rec := a.do(request{method: http.MethodGet, path: link})
		expect(t, rec, http.StatusOK, "")
		return link, decode[answeredBody](t, rec)
	}
	approval := func(q answeredBody) map[string]any {
		return map[string]any{"version": q.Version, "name": "Maya Brooks", "agreed": true, "terms": q.Terms}
	}

	link, opened := sendTo("pat@elsewhere.example")
	if opened.Status != "pending" || opened.Answers {
		t.Errorf("opened where it is only read: %+v", opened)
	}
	expect(t, a.do(request{method: http.MethodPost, path: link + "/approve", body: approval(opened)}),
		http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: link + "/decline",
		body: map[string]any{"version": opened.Version}}), http.StatusForbidden, "forbidden")
	for _, kept := range []any{&models.QuoteDecision{}, &models.Invoice{}, &models.Subscription{}} {
		if n := a.rows(kept); n != 0 {
			t.Errorf("answers that were refused kept %d of %T", n, kept)
		}
	}
	rec = a.do(request{method: http.MethodGet, path: link})
	expect(t, rec, http.StatusOK, "")
	if got := decode[answeredBody](t, rec); got.Status != "pending" || got.Decision != nil {
		t.Errorf("the quote after the answers that were refused: %+v", got)
	}

	theirs, opened := sendTo("billing@kestrel.example")
	if !opened.Answers {
		t.Errorf("opened by the customer's contact: %+v", opened)
	}
	rec = a.do(request{method: http.MethodPost, path: theirs + "/approve", body: approval(opened)})
	expect(t, rec, http.StatusOK, "")
	if got := decode[answeredBody](t, rec); got.Status != "approved" || len(got.Started) == 0 {
		t.Errorf("approved by the customer's contact: %+v", got)
	}
}

// An answer says, on the quote's page, whether it came by the link staff
// copied there or by one that was emailed.
func TestTheQuotesPageSaysWhoseLinkAnsweredIt(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := a.quoteToday(sam)
	for _, tt := range []struct {
		name string
		link func(page string) string
		want bool
	}{
		{"the link staff copied", func(page string) string {
			rec := a.do(request{method: http.MethodGet, path: page, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			return decode[quotePageBody](t, rec).Link
		}, true},
		{"the link emailed to the customer", func(string) string {
			links := a.quoteLinks()
			return links[len(links)-1]
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			page := a.sentQuote(sam, today)
			expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/quote-links/" + quoteToken(t, tt.link(page)) +
				"/decline", body: map[string]any{"version": 1, "reason": "Too dear."}}), http.StatusOK, "")
			rec := a.do(request{method: http.MethodGet, path: page, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			d := decode[struct {
				Decision struct {
					Answer    string `json:"answer"`
					Through   string `json:"through"`
					StaffLink bool   `json:"staff_link"`
				} `json:"decision"`
			}](t, rec).Decision
			if d.Answer != "declined" || d.Through != "link" || d.StaffLink != tt.want {
				t.Errorf("the page says %+v, want staff's link: %v", d, tt.want)
			}
		})
	}
}
