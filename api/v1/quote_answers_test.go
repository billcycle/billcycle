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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// answeredBody is a quote as the link and the portal show it to answer it,
// and once it is answered.
type answeredBody struct {
	Number   string `json:"number"`
	Status   string `json:"status"`
	Version  int    `json:"version"`
	Terms    string `json:"terms"`
	Signer   string `json:"signer"`
	BilledIn string `json:"billed_in"`
	Decision *struct {
		Answer    string `json:"answer"`
		By        string `json:"by"`
		TypedName string `json:"typed_name"`
		Through   string `json:"through"`
		Reason    string `json:"reason"`
	} `json:"decision"`
	Started []struct {
		Part   string `json:"part"`
		Number string `json:"number"`
	} `json:"started"`
	Today   string `json:"today"`
	Answers bool   `json:"answers"`
}

// A quote's customer approves it by its link, signed with the name typed
// and the terms ticked, and declines another in the portal, saying why;
// staff looking at the portal as them can do neither. Each page then shows
// the answer, and one already given is not given again.
func TestAnsweringAQuoteThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := func() string {
		number := a.draftQuote(sam, a.quoteToday(sam))
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/" + number + "/send", cookie: sam,
			body: map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}}),
			http.StatusOK, "")
		return number
	}
	number := sent()
	token := quoteToken(t, a.quoteLinks()[0])
	path := "/api/v1/quote-links/" + token
	rec := a.do(request{method: http.MethodGet, path: path})
	expect(t, rec, http.StatusOK, "")
	opened := decode[answeredBody](t, rec)
	if opened.Number != number || opened.Version != 1 || opened.Terms == "" || opened.BilledIn != "USD" ||
		opened.Decision != nil || len(opened.Started) != 0 || !opened.Answers {
		t.Fatalf("opened %+v", opened)
	}
	approval := map[string]any{"version": 1, "name": "Maya Brooks", "agreed": true, "terms": opened.Terms}

	expect(t, a.do(request{method: http.MethodPost, path: path + "/approve", body: "yes"}),
		http.StatusUnprocessableEntity, "validation_failed")
	rec = a.do(request{method: http.MethodPost, path: path + "/approve", body: map[string]any{
		"version": 1, "name": "Maya Brooks", "agreed": true, "terms": "Other words.",
	}})
	expect(t, rec, http.StatusConflict, "words_changed")
	if !strings.Contains(rec.Body.String(), `"words":"`+opened.Terms+`"`) {
		t.Errorf("the terms as they are now: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: path + "/approve", body: approval,
		header: map[string]string{"User-Agent": "Mozilla/5.0 (iPhone)"}})
	expect(t, rec, http.StatusOK, "")
	got := decode[answeredBody](t, rec)
	if d := got.Decision; got.Status != "approved" || d == nil || d.Answer != "approved" ||
		d.TypedName != "Maya Brooks" || d.Through != "link" || got.Terms != "" || got.Today == "" {
		t.Errorf("approved %+v", got)
	}
	if n := a.rows(&models.QuoteDecision{}, "user_agent = ? AND ip_address <> ''", "Mozilla/5.0 (iPhone)"); n != 1 {
		t.Errorf("where the approval came from was not kept")
	}
	expect(t, a.do(request{method: http.MethodPost, path: path + "/decline", body: map[string]any{"version": 1}}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/decline", body: "no"}),
		http.StatusUnprocessableEntity, "validation_failed")

	other := sent()
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	theirs := "/api/v1/portal/quotes/" + other
	view := a.view(sam, "kestrel-law")
	for _, verb := range []string{"/approve", "/decline"} {
		expect(t, a.do(request{method: http.MethodPost, path: theirs + verb, cookie: view, body: approval}),
			http.StatusForbidden, "viewing_only")
	}
	maya := a.portalSignIn(kestrel)
	rec = a.do(request{method: http.MethodGet, path: theirs, cookie: maya})
	expect(t, rec, http.StatusOK, "")
	if got := decode[answeredBody](t, rec); got.Signer != "Maya Brooks" || got.Terms != opened.Terms {
		t.Errorf("opened in the portal %+v", got)
	}
	for _, verb := range []string{"/approve", "/decline"} {
		expect(t, a.do(request{method: http.MethodPost, path: theirs + verb, cookie: maya, body: "x"}),
			http.StatusUnprocessableEntity, "validation_failed")
	}
	rec = a.do(request{method: http.MethodPost, path: theirs + "/decline", cookie: maya,
		body: map[string]any{"version": 1, "reason": "The timing does not work."}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[answeredBody](t, rec); got.Status != "declined" || got.Decision == nil ||
		got.Decision.By != "Maya Brooks" || got.Decision.Reason != "The timing does not work." ||
		got.Decision.Through != "portal" {
		t.Errorf("declined %+v", got)
	}
	expect(t, a.do(request{method: http.MethodPost, path: theirs + "/approve", cookie: maya, body: approval}),
		http.StatusConflict, "conflict")

	third := sent()
	links := a.quoteLinks()
	thirdPath := "/api/v1/quote-links/" + quoteToken(t, links[len(links)-1])
	for name, tt := range map[string]struct {
		req   request
		fault testsupport.Fault
	}{
		"approving by the link": {request{method: http.MethodPost, path: thirdPath + "/approve", body: approval},
			testsupport.Fault{Op: testsupport.Create, Table: "quote_decisions"}},
		"declining by the link": {request{method: http.MethodPost, path: thirdPath + "/decline",
			body: map[string]any{"version": 1}}, testsupport.Fault{Op: testsupport.Create, Table: "quote_decisions"}},
		"approving in the portal": {request{method: http.MethodPost, path: "/api/v1/portal/quotes/" + third + "/approve",
			cookie: maya, body: approval}, testsupport.Fault{Op: testsupport.Create, Table: "quote_decisions"}},
		"declining in the portal": {request{method: http.MethodPost, path: "/api/v1/portal/quotes/" + third + "/decline",
			cookie: maya, body: map[string]any{"version": 1}},
			testsupport.Fault{Op: testsupport.Create, Table: "quote_decisions"}},
	} {
		t.Run(name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(tt.req))
		})
	}

	// Nothing failing, the third is approved in the portal, and a fourth
	// declined by its link.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/quotes/" + third + "/approve", cookie: maya,
		body: approval})
	expect(t, rec, http.StatusOK, "")
	if got := decode[answeredBody](t, rec); got.Status != "approved" || got.Decision == nil ||
		got.Decision.Through != "portal" || got.Decision.By != "Maya Brooks" {
		t.Errorf("approved in the portal %+v", got)
	}
	sent()
	links = a.quoteLinks()
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/quote-links/" + quoteToken(t, links[len(links)-1]) +
		"/decline", body: map[string]any{"version": 1, "reason": "Too dear."}})
	expect(t, rec, http.StatusOK, "")
	declined := decode[answeredBody](t, rec)
	if declined.Status != "declined" || declined.Decision == nil || declined.Decision.Through != "link" ||
		declined.Decision.Reason != "Too dear." {
		t.Errorf("declined by the link %+v", declined)
	}

	// Staff's page of each says how it was answered, and where from; a
	// decline started nothing.
	type staffsAnswer struct {
		Decision struct {
			Answer    string `json:"answer"`
			Through   string `json:"through"`
			TypedName string `json:"typed_name"`
			Reason    string `json:"reason"`
			IPAddress string `json:"ip_address"`
			Browser   string `json:"browser"`
			System    string `json:"system"`
			Device    string `json:"device"`
		} `json:"decision"`
		Started *struct{} `json:"started"`
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/" + number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if d := decode[staffsAnswer](t, rec); d.Decision.Answer != "approved" || d.Decision.Through != "link" ||
		d.Decision.TypedName != "Maya Brooks" || d.Decision.IPAddress == "" || d.Decision.Browser != "" ||
		d.Decision.System != "iphone" || d.Decision.Device != "phone" || d.Started == nil {
		t.Errorf("staff see the approval as %+v", d)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/" + declined.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if d := decode[staffsAnswer](t, rec); d.Decision.Answer != "declined" || d.Decision.Reason != "Too dear." ||
		d.Decision.TypedName != "" || d.Decision.Device != "computer" || d.Started != nil {
		t.Errorf("staff see the decline as %+v", d)
	}
}
