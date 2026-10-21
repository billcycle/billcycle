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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// devReminders sends the card expiry worker's reminders now, on the
// development server, whatever the hour.
const devReminders = "/api/v1/admin/dev/cards/reminders"

// Kestrel Law's contact saves a card that runs out this month, where the
// business is. The morning's reminders, asked for on the development server,
// email them once to ask for the new card, which Activity says BillCycle
// did; asked for again, nobody is emailed twice. Each says how many saved
// cards end this month.
func TestRemindingOfACardAboutToExpireThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	today, err := time.Parse(time.DateOnly, decode[struct {
		Today string `json:"today"`
	}](t, rec).Today)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: methodsPath, cookie: a.kestrelSignedIn(), body: map[string]any{
		"method": models.MethodCard, "token": devpay.Token(cardPays, int(today.Month()), today.Year()),
	}}), http.StatusCreated, "")

	for range 2 {
		rec = a.do(request{method: http.MethodPost, path: devReminders, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := strings.TrimSpace(rec.Body.String()); got != `{"ending":1}` {
			t.Fatalf("the reminders: %s", got)
		}
	}
	templates, kept := a.emailsTo("billing@kestrel.example")
	if n := strings.Count(strings.Join(templates, " "), "card_expiring"); n != 1 {
		t.Fatalf("Kestrel was emailed %q", templates)
	}
	last := kept[len(kept)-1]
	if last["method"] != "Visa ••4242" || last["ends"] != today.Format("January 2006") || last["autopay"] != false ||
		last["link"] != "http://localhost:8080/payment-methods" {
		t.Errorf("the reminder kept %v", last)
	}
	if trail := actions(a.activity(sam, "?area=payments")); !slices.Contains(trail,
		"payments.expiry_reminded by BillCycle") {
		t.Errorf("the trail has %q", trail)
	}
}

// Only those who may send reminders send the card reminders now; nobody
// signed in does not.
func TestWhoSendsTheCardRemindersNow(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	tests := []struct {
		name   string
		cookie *http.Cookie
		status int
	}{
		{"a Viewer", a.signIn("kpark", kimPassword, computerUA), http.StatusForbidden},
		{"nobody", nil, http.StatusUnauthorized},
		{"Billing", a.signIn("pjones", patPassword, computerUA), http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: devReminders, cookie: tt.cookie}), tt.status, "")
		})
	}
}

// A database that fails reading the saved cards fails the reminders sent
// now, said as a failure: nobody is reminded.
func TestTheCardRemindersNowWhenTheDatabaseFails(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
	failed(t, a.do(request{method: http.MethodPost, path: devReminders, cookie: sam}))
	if n := a.rows(&models.Email{}); n != 0 {
		t.Errorf("%d emails queued", n)
	}
}
