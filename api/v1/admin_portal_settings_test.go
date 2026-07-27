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
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// portalFactsPath is what Settings › Customer portal says beside its
// settings.
const portalFactsPath = "/api/v1/admin/settings/portal/facts"

// portalFactsBody is what Settings › Customer portal says beside its
// settings: the customers by how far into the portal they have come, and the
// subscription a customer cancelled last.
type portalFactsBody struct {
	Customers struct {
		SignedIn int64 `json:"signed_in"`
		Invited  int64 `json:"invited"`
		Never    int64 `json:"never"`
	} `json:"customers"`
	LastCancelled *struct {
		ID       uint64    `json:"id"`
		Name     string    `json:"name"`
		Customer namedBody `json:"customer"`
		At       time.Time `json:"at"`
		EndsOn   string    `json:"ends_on"`
		Ended    bool      `json:"ended"`
	} `json:"last_cancelled"`
	LastRevoked *revokedBody `json:"last_revoked"`
}

// revokedBody is every link revoked at once, as the answer says it.
type revokedBody struct {
	At          time.Time `json:"at"`
	By          string    `json:"by"`
	Links       int64     `json:"links"`
	SignInLinks int64     `json:"sign_in_links"`
}

// revocationsPath is Settings › Customer portal's Revoke every link.
const revocationsPath = "/api/v1/admin/settings/portal/revocations"

// portalFacts is what Settings › Customer portal says beside its settings,
// read as cookie's holder.
func (a *api) portalFacts(cookie *http.Cookie) portalFactsBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: portalFactsPath, cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[portalFactsBody](a.t, rec)
}

// What Settings › Customer portal says beside its settings is not said when
// the database fails while it is read, whichever part fails: the customers'
// counts, the subscription cancelled last or when every link was last
// revoked. The cause stays in the log.
func TestPortalFactsThatFail(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	tests := []struct {
		name  string
		fault testsupport.Fault
	}{
		{"counting the customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"finding the last cancelled", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}},
		{"finding the last revoked", testsupport.Fault{Op: testsupport.Query, Table: "activity"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(request{method: http.MethodGet, path: portalFactsPath, cookie: sam}))
		})
	}
}

// Settings › Customer portal counts the customers on the lists by how far
// their people have come into the portal: one never invited, one invited
// who has not signed in, and one signed in, while an archived customer is in
// none. Whoever may read the settings reads them, and nobody else.
func TestWhoHasSignedIn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	count := func(signedIn, invited, never int64) {
		t.Helper()
		got := a.portalFacts(sam)
		if c := got.Customers; c.SignedIn != signedIn || c.Invited != invited || c.Never != never ||
			got.LastCancelled != nil {
			t.Fatalf("facts %+v, want %d signed in, %d invited and %d never", got, signedIn, invited, never)
		}
	}
	count(0, 0, 1)

	invited := harborPine()
	invited["invite"] = true
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: invited}),
		http.StatusCreated, "")
	count(0, 1, 1)
	a.kestrelSignedIn()
	count(1, 1, 0)

	gone := map[string]any{"name": "Old Mill Bakery", "contact": "Ann Mill", "email": "ann@oldmill.example",
		"invite": true}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: gone}),
		http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/customers/old-mill-bakery/archive",
		cookie: sam}), http.StatusOK, "")
	count(1, 1, 0)

	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	a.member("pat", "Pat Lee", models.RoleStaff, patPassword)
	if viewer := a.portalFacts(a.signIn("kim", kimPassword, computerUA)); viewer.Customers.SignedIn != 1 {
		t.Errorf("a Viewer reads %+v", viewer)
	}
	expect(t, a.do(request{method: http.MethodGet, path: portalFactsPath,
		cookie: a.signIn("pat", patPassword, computerUA)}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodGet, path: portalFactsPath}), http.StatusUnauthorized, "unauthorized")
}

// Staff revoke every link at once, saying why: the link in an invoice's
// email no longer opens it, and offers a fresh one by email as one that ran
// out does, and a sign-in link not used yet ends, while the customer signed
// in stays signed in. Settings › Customer portal then says when it was done,
// and by whom. It asks for the password typed lately, and only Admins and
// Billing may.
func TestRevokingEveryLinkThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sentDraft(t, a, sam)
	token := tokenOf(t, a.emailed()[0])
	a.opened(token)
	var c models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&c).Error; err != nil {
		t.Fatal(err)
	}
	unused := a.askForLink(c.ID, "billing@kestrel.example")
	if last := a.portalFacts(sam).LastRevoked; last != nil {
		t.Fatalf("revoked %+v before anybody did", last)
	}

	for _, body := range []map[string]any{{}, {"reason": "  "}} {
		rec := a.do(request{method: http.MethodPost, path: revocationsPath, cookie: sam, body: body})
		expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
		if e := decode[errorBody](t, rec); e.Details["field"] != "reason" {
			t.Fatalf("refused %+v, want it under the reason", e)
		}
	}
	expect(t, a.do(request{method: http.MethodPost, path: revocationsPath, cookie: sam, raw: []byte("{")}),
		http.StatusUnprocessableEntity, "validation_failed")

	rec := a.do(request{method: http.MethodPost, path: revocationsPath, cookie: sam,
		body: map[string]any{"reason": "A forwarded email reached the wrong person"}})
	expect(t, rec, http.StatusCreated, "")
	// The invoice's links are the one in its email and staff's own, which
	// sending made for its page; the sign-in link is the one asked for.
	got := decode[revokedBody](t, rec)
	if got.By != "Sam Ortiz" || got.Links != 2 || got.SignInLinks != 1 || time.Since(got.At) > time.Minute {
		t.Fatalf("revoked %+v", got)
	}
	expired := a.do(request{method: http.MethodGet, path: "/api/v1/links/" + token})
	expect(t, expired, http.StatusGone, "link_expired")
	if e := decode[errorBody](t, expired); e.Details["sent_to"] == "" {
		t.Fatalf("the revoked link says %+v, want where a fresh one goes", e)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/renewals"}), http.StatusOK, "")
	if fresh := a.emailed(); len(fresh) != 2 || fresh[1] == fresh[0] {
		t.Fatalf("the links emailed %v, want a fresh one", fresh)
	}
	a.opened(tokenOf(t, a.emailed()[1]))
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": unused}}), http.StatusGone, "sign_in_link_expired")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/session", cookie: kestrel}), http.StatusOK, "")
	// The facts read the moment back from the database, which MySQL keeps
	// to the millisecond: the same moment, to within one.
	if last := a.portalFacts(sam).LastRevoked; last == nil || last.By != got.By || last.Links != got.Links ||
		last.SignInLinks != got.SignInLinks || last.At.Sub(got.At).Abs() >= time.Millisecond {
		t.Fatalf("the facts say %+v, want %+v", last, got)
	}

	// Fifteen minutes on, the password is asked for again.
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	again := request{method: http.MethodPost, path: revocationsPath, cookie: sam, body: map[string]any{"reason": "Again"}}
	expect(t, a.do(again), http.StatusForbidden, "recent_sign_in_required")
	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	again.cookie = a.signIn("kim", kimPassword, computerUA)
	expect(t, a.do(again), http.StatusForbidden, "forbidden")
}
