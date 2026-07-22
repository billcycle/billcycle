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
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// The portal lists the quotes sent to its customer and counts those
// waiting, naming who can approve them; each opens, and its PDF, and
// reading one views it unless staff are looking. The contact leaves their
// own address out of new quotes with the Quotes switch, which staff see in
// where new quotes go.
func TestTheirQuotesInThePortal(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	number := a.draftQuote(sam, a.quoteToday(sam))
	a.draftQuote(sam, a.quoteToday(sam))
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/" + number + "/send", cookie: sam,
		body: map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}}),
		http.StatusOK, "")
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}

	view := a.view(sam, "kestrel-law")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/quotes/" + number, cookie: view}),
		http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/emails/quotes", cookie: view,
		body: map[string]any{"on": false}}), http.StatusForbidden, "viewing_only")
	if n := a.rows(&models.Quote{}, "viewed_at IS NOT NULL"); n != 0 {
		t.Errorf("staff looking viewed it")
	}

	// Nora approves quotes and Jamie pays; neither takes new quotes by
	// email, so that where they go is the contact's alone.
	nora := a.joins(kestrel, "Nora Fields", "nora@kestrel.example", models.MemberQuotes)
	jamie := a.joins(kestrel, "Jamie Cole", "jamie@colebookkeeping.example", models.MemberPays)
	if err := a.db.Model(&models.Membership{}).Where("person_id IN ?", []uint64{nora.ID, jamie.ID}).
		Update("quotes_off", true).Error; err != nil {
		t.Fatal(err)
	}
	maya := a.portalSignIn(kestrel)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/quotes", cookie: maya})
	expect(t, rec, http.StatusOK, "")
	listed := decode[struct {
		Waiting []struct {
			Number string `json:"number"`
			SentOn string `json:"sent_on"`
		} `json:"waiting"`
		Earlier []struct {
			Number string `json:"number"`
		} `json:"earlier"`
		Today     string   `json:"today"`
		Approvers []string `json:"approvers"`
	}](t, rec)
	if len(listed.Waiting) != 1 || listed.Waiting[0].Number != number || listed.Waiting[0].SentOn != listed.Today ||
		len(listed.Earlier) != 0 || !slices.Equal(listed.Approvers, []string{"Maya Brooks", "Nora Fields"}) {
		t.Errorf("listed %+v", listed)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/quotes/waiting", cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"count":1`) {
		t.Errorf("waiting %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/quotes/" + number, cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if got := decode[quoteBody](t, rec); got.Number != number || got.Status != "pending" {
		t.Errorf("opened %+v", got)
	}
	if n := a.rows(&models.Quote{}, "viewed_by = ?", "Maya Brooks"); n != 1 {
		t.Errorf("the contact's read was not kept")
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/quotes/" + number + "/pdf", cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if rec.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("the PDF is %s", rec.Header().Get("Content-Type"))
	}
	for _, p := range []string{"/api/v1/portal/quotes/QUO-1999-0001", "/api/v1/portal/quotes/QUO-1999-0001/pdf"} {
		expect(t, a.do(request{method: http.MethodGet, path: p, cookie: maya}), http.StatusNotFound, "not_found")
	}

	rec = a.do(request{method: http.MethodPut, path: "/api/v1/portal/emails/quotes", cookie: maya,
		body: map[string]any{"on": false}})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"quotes":false`) {
		t.Errorf("the switch: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"quotes_to":[]`) {
		t.Errorf("new quotes go to: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/portal/emails/quotes", cookie: maya, body: "on"}),
		http.StatusUnprocessableEntity, "validation_failed")
	var e models.Email
	if err := a.db.Where("template = ?", "quote").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/emails/" + strconv.FormatUint(e.ID, 10), cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"quote":{"number":"`+number+`"}`) {
		t.Errorf("the email: %s", rec.Body)
	}

	q := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Query, Table: table} }
	for name, tt := range map[string]struct {
		req   request
		fault testsupport.Fault
	}{
		"the list":  {request{method: http.MethodGet, path: "/api/v1/portal/quotes"}, q("quotes")},
		"the count": {request{method: http.MethodGet, path: "/api/v1/portal/quotes/waiting"}, q("quotes")},
		"one":       {request{method: http.MethodGet, path: "/api/v1/portal/quotes/" + number}, q("quotes")},
		"its PDF":   {request{method: http.MethodGet, path: "/api/v1/portal/quotes/" + number + "/pdf"}, q("quotes")},
		"the switch": {request{method: http.MethodPut, path: "/api/v1/portal/emails/quotes", body: map[string]any{"on": true}},
			testsupport.Fault{Op: testsupport.Update, Table: "customers"}},
	} {
		t.Run(name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = maya
			failed(t, a.do(tt.req))
		})
	}
}

// The deposit a quote asks for is said to its customer: in the portal's
// list, and on the quote as the portal and its link show it.
func TestTheirQuoteAsksForADeposit(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	body := planBody("kestrel-law", a.quoteToday(sam))
	body["one_time_as"], body["deposit_percent"] = "deposit", 25
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	number := decode[quoteBody](t, rec).Number
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/" + number + "/send", cookie: sam,
		body: map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}}),
		http.StatusOK, "")
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	maya := a.portalSignIn(kestrel)
	type deposit struct {
		Percent int   `json:"deposit_percent"`
		Deposit int64 `json:"deposit"`
	}
	want := deposit{Percent: 25, Deposit: 56853}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/quotes", cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if listed := decode[struct {
		Waiting []deposit `json:"waiting"`
	}](t, rec); len(listed.Waiting) != 1 || listed.Waiting[0] != want {
		t.Errorf("listed %+v, want %+v", listed.Waiting, want)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/quotes/" + number, cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if got := decode[deposit](t, rec); got != want {
		t.Errorf("opened %+v, want %+v", got, want)
	}
}
