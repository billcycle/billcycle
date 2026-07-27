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
}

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
// counts or the subscription cancelled last. The cause stays in the log.
func TestPortalFactsThatFail(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	tests := []struct {
		name  string
		fault testsupport.Fault
	}{
		{"counting the customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"finding the last cancelled", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}},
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
