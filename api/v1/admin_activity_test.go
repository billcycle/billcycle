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
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

type activityEntryBody struct {
	ID            uint64         `json:"id"`
	OccurredAt    string         `json:"occurred_at"`
	ActorKind     string         `json:"actor_kind"`
	ActorName     string         `json:"actor_name"`
	ActorUsername string         `json:"actor_username"`
	ActorRole     string         `json:"actor_role"`
	Action        string         `json:"action"`
	Area          string         `json:"area"`
	Details       map[string]any `json:"details"`
	Customer      *struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"customer"`
	Subscription *struct {
		ID   uint64 `json:"id"`
		Name string `json:"name"`
	} `json:"subscription"`
	IPAddress string `json:"ip_address"`
}

type activityBody struct {
	Items  []activityEntryBody `json:"items"`
	Total  int64               `json:"total"`
	Limit  int                 `json:"limit"`
	Offset int                 `json:"offset"`
}

type activityChoicesBody struct {
	People []struct {
		Username string `json:"username"`
		Name     string `json:"name"`
	} `json:"people"`
	BillCycle bool     `json:"billcycle"`
	Customers bool     `json:"customers"`
	Areas     []string `json:"areas"`
}

func (a *api) activity(cookie *http.Cookie, query string) activityBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity" + query, cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[activityBody](a.t, rec)
}

// actions are the entries' actions, in the order listed.
func actions(body activityBody) []string {
	out := make([]string, 0, len(body.Items))
	for _, e := range body.Items {
		out = append(out, e.Action+" by "+e.ActorName)
	}
	return out
}

// The trail through the API: everything staff did, the newest first, with who
// acted and whom it concerns as they are now, each filter choosing its
// entries, a page at a time; and the filters offer only what finds something.
func TestActivityThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	kim := a.signIn("kpark", kimPassword, computerUA)

	all := a.activity(kim, "")
	want := []string{"staff.signed_in by Kim Park", "customers.added by Sam Ortiz", "staff.signed_in by Sam Ortiz"}
	if !slices.Equal(actions(all), want) || all.Total != 3 || all.Limit != 50 || all.Offset != 0 {
		t.Fatalf("activity = %v of %d (limit %d, offset %d), want %v", actions(all), all.Total, all.Limit, all.Offset, want)
	}
	signedIn, added := all.Items[0], all.Items[1]
	if signedIn.ActorKind != models.ActorStaff || signedIn.ActorUsername != "kpark" || signedIn.ActorRole != models.RoleViewer ||
		signedIn.Area != "sign_ins" || signedIn.Customer != nil || signedIn.IPAddress != "192.0.2.1" || signedIn.OccurredAt == "" {
		t.Errorf("the sign-in = %+v", signedIn)
	}
	if added.Area != "customers" || added.Customer == nil || added.Customer.Slug != "harbor-pine-dental" ||
		added.Customer.Name != "Harbor & Pine Dental" || added.Details["name"] != "Harbor & Pine Dental" {
		t.Errorf("the customer added = %+v", added)
	}

	tests := []struct {
		query string
		want  []string
	}{
		{"?who=sortiz", []string{"customers.added by Sam Ortiz", "staff.signed_in by Sam Ortiz"}},
		{"?who=kpark", []string{"staff.signed_in by Kim Park"}},
		{"?who=%40billcycle", []string{}},
		{"?area=customers", []string{"customers.added by Sam Ortiz"}},
		{"?customer=harbor-pine-dental", []string{"customers.added by Sam Ortiz"}},
		{"?q=harbor", []string{"customers.added by Sam Ortiz"}},
		{"?since=2999-01-01T00:00:00Z", []string{}},
		{"?area=sign_ins&who=sortiz", []string{"staff.signed_in by Sam Ortiz"}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			got := a.activity(kim, tt.query)
			if !slices.Equal(actions(got), tt.want) || got.Total != int64(len(tt.want)) {
				t.Fatalf("activity%s = %v of %d, want %v", tt.query, actions(got), got.Total, tt.want)
			}
		})
	}

	page := a.activity(kim, "?limit=1&offset=1")
	if !slices.Equal(actions(page), want[1:2]) || page.Total != 3 || page.Limit != 1 || page.Offset != 1 {
		t.Fatalf("the second page = %v of %d (limit %d, offset %d)", actions(page), page.Total, page.Limit, page.Offset)
	}

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity/choices", cookie: kim})
	expect(t, rec, http.StatusOK, "")
	choices := decode[activityChoicesBody](t, rec)
	if len(choices.People) != 2 || choices.People[0].Username != "kpark" || choices.People[0].Name != "Kim Park" ||
		choices.People[1].Username != "sortiz" || choices.BillCycle || choices.Customers ||
		!slices.Equal(choices.Areas, []string{"sign_ins", "customers"}) {
		t.Fatalf("choices = %+v", choices)
	}
}

// One entry is read by its ID, as the list has it; one there is not is not
// found, and an ID that is not one is refused.
func TestOneActivityEntry(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	listed := a.activity(sam, "?area=customers").Items[0]

	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/activity/%d", listed.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got := decode[activityEntryBody](t, rec)
	if got.ID != listed.ID || got.Action != "customers.added" || got.ActorUsername != "sortiz" || got.Area != "customers" ||
		got.Customer == nil || got.Customer.Slug != "harbor-pine-dental" || got.Details["name"] != "Harbor & Pine Dental" {
		t.Fatalf("the entry = %+v", got)
	}
	expect(t, a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/activity/%d", listed.ID+100), cookie: sam}),
		http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity/latest", cookie: sam}),
		http.StatusBadRequest, "")
}

// An entry whose details are not a JSON object is sent with none, rather than
// with what cannot be read.
func TestAnActivityEntryWithoutDetails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	if err := a.db.Model(&models.Activity{}).Where("action = ?", "staff.signed_in").Update("details", "").Error; err != nil {
		t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	var got struct {
		Items []struct {
			Details json.RawMessage `json:"details"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Items) != 1 || string(got.Items[0].Details) != "{}" {
		t.Fatalf("activity %s (%v)", rec.Body, err)
	}
}

// What cannot be read is refused: an area there is none of, naming the
// filter, and a since that is not a time.
func TestActivityRefusesWhatItCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=billing", cookie: sam})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if field := decode[errorBody](t, rec).Details["field"]; field != "area" {
		t.Errorf("the refusal names %v, want the area", field)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?since=yesterday", cookie: sam}),
		http.StatusBadRequest, "bad_request")
}

// Admins, Billing and Viewers read Activity, as the roles have it; Staff do
// not, and nobody signed out does.
func TestWhoReachesActivity(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("pnair", "Priya Nair", models.RoleBilling, patPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	cookies := map[string]*http.Cookie{
		"an Admin": a.signIn("sortiz", samPassword, computerUA),
		"Billing":  a.signIn("pnair", patPassword, computerUA),
		"a Viewer": a.signIn("kpark", kimPassword, computerUA),
		"Staff":    a.signIn("lchen", leePassword, computerUA),
		"nobody":   nil,
	}
	status := map[string]int{
		"an Admin": http.StatusOK, "Billing": http.StatusOK, "a Viewer": http.StatusOK,
		"Staff": http.StatusForbidden, "nobody": http.StatusUnauthorized,
	}
	// An entry the sign-ins put on the trail, by the ID the database gave it.
	var entry models.Activity
	if err := a.db.Order("id").First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	for who, cookie := range cookies {
		for _, path := range []string{"/api/v1/admin/activity", "/api/v1/admin/activity/choices",
			fmt.Sprintf("/api/v1/admin/activity/%d", entry.ID)} {
			t.Run(who+" "+path, func(t *testing.T) {
				expect(t, a.do(request{method: http.MethodGet, path: path, cookie: cookie}), status[who], "")
			})
		}
	}
}

// A database that fails while the trail is read is a 500 that says nothing of
// why, from the list and from its choices.
func TestActivityWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	var entry models.Activity
	if err := a.db.Order("id").First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, path string
		fault      testsupport.Fault
	}{
		{"counting the entries", "/api/v1/admin/activity", testsupport.Fault{Op: testsupport.Query, Table: "activity"}},
		{"reading the page", "/api/v1/admin/activity", testsupport.Fault{Op: testsupport.Row, Table: "activity"}},
		{"reading the choices", "/api/v1/admin/activity/choices", testsupport.Fault{Op: testsupport.Row, Table: "activity"}},
		{"reading an entry", fmt.Sprintf("/api/v1/admin/activity/%d", entry.ID),
			testsupport.Fault{Op: testsupport.Row, Table: "activity"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(request{method: http.MethodGet, path: tt.path, cookie: sam}))
		})
	}
}
