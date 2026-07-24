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
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// theSwitchTable is, for each switch of Settings › Customer portal, the
// portal's routes it turns off. It is written out by hand, as the role table
// is, so that a route moved under a switch, or out from under one, is a line
// here too, made on purpose. What is not here stays with the role alone:
// reading what is there, removing a saved method, keeping a subscription
// cancelled after all or asking to change one, choosing a currency, and
// finishing a payment begun.
var theSwitchTable = map[settings.Switch][]string{
	settings.SwitchPay: {
		"GET /api/v1/portal/pay", "POST /api/v1/portal/payments", "POST /api/v1/portal/payments/credit",
	},
	settings.SwitchApprove: {
		"POST /api/v1/portal/quotes/:number/approve", "POST /api/v1/portal/quotes/:number/decline",
	},
	settings.SwitchSaveMethods: {
		"POST /api/v1/portal/payment-methods", "POST /api/v1/portal/payment-methods/setups/:setup",
	},
	settings.SwitchAutopay: {"PUT /api/v1/portal/autopay", "DELETE /api/v1/portal/autopay"},
	settings.SwitchCompanyDetails: {
		"PUT /api/v1/portal/account/company", "POST /api/v1/portal/account/addresses",
		"DELETE /api/v1/portal/account/addresses/:email",
	},
	settings.SwitchPeople: {
		"POST /api/v1/portal/people", "PUT /api/v1/portal/people/:id", "DELETE /api/v1/portal/people/:id",
	},
	settings.SwitchCancel: {"POST /api/v1/portal/subscriptions/:id/cancel"},
}

// Each switch of Settings › Customer portal, turned off, refuses the routes
// it governs to an account owner, who may use every route, naming the
// business and the setting, and leaves every other route of the portal as
// it was. Turned on again, nothing is refused. A role that may not use a
// route is told so in its own words, whatever the switch says. Each route the
// table names is one of the portal's.
func TestWhatEachSwitchTurnsOff(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	owner := a.portalSignIn(hp)
	a.joins(hp, "Nora Fields", "nora@harborpine.example", models.MemberQuotes)
	nora := a.personSignIn(hp.ID, "nora@harborpine.example")
	sam := a.signIn("sortiz", samPassword, computerUA)
	set := func(section string, body map[string]any) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/" + section, cookie: sam,
			body: body}), http.StatusOK, "")
	}
	set("general", map[string]any{"business_name": "Fjord Works"})

	var routes []string
	for _, r := range theRoleTable {
		routes = append(routes, r.route)
	}
	param := regexp.MustCompile(`:[a-z]+`)
	turnedOff := func(t *testing.T, route string, cookie *http.Cookie) *errorBody {
		t.Helper()
		method, path, _ := strings.Cut(route, " ")
		path = param.ReplaceAllStringFunc(path, func(p string) string { return pathParams[p] })
		rec := a.do(request{method: method, path: path, body: map[string]any{}, cookie: cookie})
		if rec.Code != http.StatusForbidden {
			return nil
		}
		if e := decode[errorBody](t, rec); e.Code == "turned_off" {
			return &e
		}
		return nil
	}
	for sw, governed := range theSwitchTable {
		t.Run(string(sw), func(t *testing.T) {
			for _, r := range governed {
				if !slices.Contains(routes, r) {
					t.Fatalf("%s is no route of the portal", r)
				}
			}
			set("portal", map[string]any{string(sw): false})
			for _, r := range routes {
				e := turnedOff(t, r, owner)
				switch {
				case slices.Contains(governed, r) && e == nil:
					t.Errorf("%s is not refused", r)
				case slices.Contains(governed, r) && (e.Error != "Fjord Works has turned this off in the portal." ||
					e.Details["setting"] != string(sw)):
					t.Errorf("%s is refused as %+v", r, e)
				case !slices.Contains(governed, r) && e != nil:
					t.Errorf("%s is refused too", r)
				}
			}
			set("portal", map[string]any{string(sw): true})
			for _, r := range governed {
				if e := turnedOff(t, r, owner); e != nil {
					t.Errorf("turned on again, %s is still refused", r)
				}
			}
		})
	}

	// A role is refused by its own words first: Approves quotes on Pay is
	// told what their sign-in lets them do, not that paying is off.
	set("portal", map[string]any{"pay": false})
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: nora})
	if e := decode[errorBody](t, rec); e.Code != "forbidden" || e.Details["can"] != "pay" {
		t.Errorf("Approves quotes on Pay, with paying off, is told %+v", e)
	}
}
