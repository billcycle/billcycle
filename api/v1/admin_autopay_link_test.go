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
	"time"

	"github.com/billcycle/billcycle/models"
)

// linkPath is where staff send Kestrel Law's contact a link to turn autopay
// on themselves.
const linkPath = staffAutopayPath + "/links"

// signedInBody is the portal's answer to signing in: who is signed in, and
// the page the link opens, when it opens one.
type signedInBody struct {
	portalSessionBody
	Opens string `json:"opens"`
}

// kestrelCare gives Kestrel Law careBody's subscription, through admin, and
// returns it with the customer.
func (a *api) kestrelCare(sam *http.Cookie) (subscriptionBody, models.Customer) {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", firstOfMonths(2))})
	expect(a.t, rec, http.StatusCreated, "")
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		a.t.Fatal(err)
	}
	return decode[subscriptionBody](a.t, rec), kestrel
}

// Staff send Kestrel Law's contact a link from a subscription's form: an
// email of its own, naming the subscription, that works once within fifteen
// minutes and keeps nothing that opens anything once sent. Signed in with
// it, the portal is told to open the subscription's page; with any other
// link, no page in particular. Activity says Sam sent it. A subscription
// the customer does not have is not found, and no link goes once autopay
// is on.
func TestSendingALinkToTurnOnAutopayThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	care, kestrel := a.kestrelCare(sam)

	rec := a.do(request{method: http.MethodPost, path: linkPath, cookie: sam, body: map[string]any{"subscription": care.ID}})
	expect(t, rec, http.StatusCreated, "")
	if got := strings.TrimSpace(rec.Body.String()); got != `{"sent_to":"billing@kestrel.example"}` {
		t.Fatalf("sent: %s", got)
	}
	link, email := a.signInLinkOf(kestrel.ID, "autopay_link")
	page, token, _ := strings.Cut(link, "#")
	if page != "http://localhost:8080/sign-in/link" || len(token) != 43 || email.ToAddress != "billing@kestrel.example" ||
		email.Subject != "Turn on autopay for Managed IT" || email.ExpiresAt == nil ||
		email.ExpiresAt.Sub(email.CreatedAt) > 15*time.Minute ||
		email.ExpiresAt.Sub(email.CreatedAt) < 15*time.Minute-time.Second {
		t.Fatalf("queued %s for %+v", link, email)
	}
	if _, kept := email.Kept["link"]; kept || email.Kept["subscription"] != "Managed IT" {
		t.Errorf("kept %v", email.Kept)
	}
	if trail := actions(a.activity(sam, "?area=sign_ins")); !slices.Contains(trail,
		"portal.autopay_link_sent by Sam Ortiz") {
		t.Errorf("the trail has %q", trail)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions", body: map[string]string{"token": token}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[signedInBody](t, rec); got.Opens != "/subscriptions/"+strconv.FormatUint(care.ID, 10) ||
		got.Customer.Name != "Kestrel Law" {
		t.Fatalf("signed in: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": a.askForLink(kestrel.ID, "billing@kestrel.example")}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[signedInBody](t, rec); got.Opens != "" || got.Customer.Name != "Kestrel Law" {
		t.Fatalf("signed in with a sign-in link: %s", rec.Body)
	}

	tests := []struct {
		name   string
		path   string
		body   map[string]any
		raw    []byte
		status int
		code   string
	}{
		{"no subscription named", linkPath, map[string]any{}, nil, http.StatusUnprocessableEntity, "validation_failed"},
		{"not JSON", linkPath, nil, []byte("{"), http.StatusUnprocessableEntity, "validation_failed"},
		{"a subscription it does not have", linkPath, map[string]any{"subscription": care.ID + 100}, nil,
			http.StatusNotFound, "not_found"},
		{"a customer nobody has", "/api/v1/admin/payments/autopay/nobody/links",
			map[string]any{"subscription": care.ID}, nil, http.StatusNotFound, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: tt.path, cookie: sam, body: tt.body, raw: tt.raw}),
				tt.status, tt.code)
		})
	}

	if err := a.db.Model(&models.Customer{}).Where("id = ?", kestrel.ID).Update("autopay", models.AutopayOn).
		Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: linkPath, cookie: sam,
		body: map[string]any{"subscription": care.ID}}), http.StatusConflict, "autopay_on")
}

// Only Admins and Billing, who may turn autopay on, send a link to turn it
// on; nobody signed in does not.
func TestWhoSendsALinkToTurnOnAutopay(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	care, _ := a.kestrelCare(sam)

	tests := []struct {
		name   string
		cookie *http.Cookie
		status int
	}{
		{"a Viewer", a.signIn("kpark", kimPassword, computerUA), http.StatusForbidden},
		{"Staff", a.signIn("lchen", leePassword, computerUA), http.StatusForbidden},
		{"nobody", nil, http.StatusUnauthorized},
		{"Billing", a.signIn("pjones", patPassword, computerUA), http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: linkPath, cookie: tt.cookie,
				body: map[string]any{"subscription": care.ID}}), tt.status, "")
		})
	}
}
