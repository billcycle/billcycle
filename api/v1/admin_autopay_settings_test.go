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
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// expiringBody is a saved card that expires soon, as the settings list it.
type expiringBody struct {
	ID       uint64 `json:"id"`
	Customer struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"customer"`
	Brand    string `json:"brand"`
	Last4    string `json:"last4"`
	ExpMonth int    `json:"exp_month"`
	ExpYear  int    `json:"exp_year"`
	EndsOn   string `json:"ends_on"`
}

// Billing changes how autopay charges, which the server goes by at once.
// What cannot be saved is refused, naming the setting and saying why; a
// Viewer may read these settings and not change them. The settings say
// whether payments are taken online, without which autopay charges nobody,
// and whether through PayPal, whose saved accounts customers can save while
// Payments allows it.
func TestChangingAutopay(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	kim := a.signIn("kpark", kimPassword, computerUA)
	path := "/api/v1/admin/settings/autopay"

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: kim})
	expect(t, rec, http.StatusOK, "")
	view := decode[settingsBody](t, rec)
	if view.Online {
		t.Fatal("payments are taken online with Stripe's keys not saved")
	}
	if on := view.setting(t, "autopay", "charge_on"); on.Kind != "text" || on.Value != "customer" ||
		!slices.Equal(on.Choices, []string{"customer", "issued", "due"}) {
		t.Fatalf("charge_on: %+v", on)
	}
	if days := view.setting(t, "autopay", "retry_days"); days.Kind != "text" || days.Value != "3,7,14" ||
		days.Default != "3,7,14" {
		t.Fatalf("retry_days: %+v", days)
	}
	if words := view.setting(t, "autopay", "agreement"); words.Value != "" || words.Default != "" {
		t.Fatalf("agreement: %+v", words)
	}

	rec = a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: map[string]any{
		"charge_on": "due", "retry_days": "2, 5, 9, 20", "after_last": "keep_due", "pause_subscription": true,
	}})
	expect(t, rec, http.StatusOK, "")
	saved := decode[struct {
		Changed  []string     `json:"changed"`
		Settings settingsBody `json:"settings"`
	}](t, rec)
	if got := strings.Join(saved.Changed, ","); got != "charge_on,retry_days,after_last,pause_subscription" {
		t.Fatalf("changed %s", got)
	}
	if days := saved.Settings.setting(t, "autopay", "retry_days"); days.Value != "2,5,9,20" || days.Changed == nil ||
		days.Changed.By != "Pat Nguyen" {
		t.Fatalf("retry_days: %+v", days)
	}
	if v := a.settings.Current().Autopay; v.ChargeOn != "due" || !slices.Equal(v.Retries(), []int{2, 5, 9, 20}) ||
		v.AfterLast != "keep_due" || !v.PauseSubscription {
		t.Fatalf("the server goes by %+v", v)
	}

	tests := []struct {
		name    string
		body    map[string]any
		setting string
		says    string
	}{
		{"a day nobody offers", map[string]any{"charge_on": "monday"}, "charge_on",
			"When to charge must be one of: customer, issued, due."},
		{"falling days", map[string]any{"retry_days": "14,7"}, "retry_days",
			"The days to try again must rise, each later than the one before."},
		{"a switch that is not one", map[string]any{"tell_staff": "sometimes"}, "tell_staff", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			refused := decode[errorBody](t, rec)
			if refused.Details["setting"] != tt.setting || (tt.says != "" && refused.Error != tt.says) {
				t.Fatalf("refused %s", rec.Body)
			}
		})
	}

	// A Viewer may not change them.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: kim,
		body: map[string]any{"tell_staff": false}}), http.StatusForbidden, "forbidden")

	// A development server takes payments through its stand-ins, PayPal's
	// among them.
	dev := standIn(t)
	dev.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	rec = dev.do(request{method: http.MethodGet, path: "/api/v1/admin/settings",
		cookie: dev.signIn("kpark", kimPassword, computerUA)})
	expect(t, rec, http.StatusOK, "")
	type withPayPal struct {
		settingsBody
		PayPal paypalInfo `json:"paypal"`
	}
	if got := decode[withPayPal](t, rec); !got.Online || !got.PayPal.Ready || !got.PayPal.Saving ||
		got.PayPal.Autopay == nil || *got.PayPal.Autopay != 0 {
		t.Fatalf("payments are not taken online through the stand-ins: %s", rec.Body)
	}
	rec = dev.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: billing(t, dev),
		body: map[string]any{"paypal_saving": false}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Settings withPayPal `json:"settings"`
	}](t, rec).Settings.PayPal; !got.Ready || got.Saving {
		t.Fatalf("with saved PayPal accounts not allowed: %s", rec.Body)
	}
}

// The settings say how many customers on the lists autopay charges now, for
// Autopay & retries to say beside what changes it: on each day, the one each
// chose, and, while an Admin fixes one for everyone, that one; and to a bank
// account, whose autopay waits for another method once Settings keeps it from
// bank accounts. The answer to the save says so at once. A customer whose
// autopay is paused or off is charged on neither day.
func TestTheCustomersAutopayChargesNow(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	type days struct {
		ChargeDays *struct {
			Issued int64 `json:"issued"`
			Due    int64 `json:"due"`
		} `json:"charge_days"`
		BankAutopay *int64 `json:"bank_autopay"`
	}
	said := func(got days) string {
		if got.ChargeDays == nil || got.BankAutopay == nil {
			return "none"
		}
		return fmt.Sprintf("%d on the issue date, %d on the due date, %d to a bank account", got.ChargeDays.Issued,
			got.ChargeDays.Due, *got.BankAutopay)
	}
	read := func() string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: pat})
		expect(t, rec, http.StatusOK, "")
		return said(decode[days](t, rec))
	}
	if got := read(); got != "0 on the issue date, 0 on the due date, 0 to a bank account" {
		t.Fatalf("with nobody on autopay: %s", got)
	}

	for _, c := range []struct{ name, autopay, day, kind string }{
		{"Harbor & Pine Dental", models.AutopayOn, models.ChargeOnIssued, models.MethodCard},
		{"Kestrel Law", models.AutopayOn, models.ChargeOnDue, models.MethodBankAccount},
		{"Juniper Ridge Veterinary", models.AutopayPaused, models.ChargeOnDue, models.MethodBankAccount},
		{"Copperline Logistics", models.AutopayOff, models.ChargeOnDue, models.MethodCard},
	} {
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: pat,
			body: map[string]any{"name": c.name, "email": "office@" + strings.Fields(c.name)[0] + ".example"}})
		expect(t, rec, http.StatusCreated, "")
		var found models.Customer
		if err := a.db.Where("name = ?", c.name).Take(&found).Error; err != nil {
			t.Fatal(err)
		}
		a.charges(t, found.ID, c.kind)
		if err := a.db.Model(&found).
			Updates(map[string]any{"autopay": c.autopay, "autopay_charge_on": c.day}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if got := read(); got != "1 on the issue date, 1 on the due date, 1 to a bank account" {
		t.Fatalf("as each chose: %s", got)
	}

	for _, tt := range []struct {
		change map[string]any
		want   string
	}{
		{map[string]any{"charge_on": "due"}, "0 on the issue date, 2 on the due date, 1 to a bank account"},
		{map[string]any{"charge_on": "issued"}, "2 on the issue date, 0 on the due date, 1 to a bank account"},
		{map[string]any{"charge_on": "customer"}, "1 on the issue date, 1 on the due date, 1 to a bank account"},
		{map[string]any{"bank_accounts": false}, "1 on the issue date, 0 on the due date, 0 to a bank account"},
		{map[string]any{"bank_accounts": true}, "1 on the issue date, 1 on the due date, 1 to a bank account"},
	} {
		rec := a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/autopay", cookie: pat,
			body: tt.change})
		expect(t, rec, http.StatusOK, "")
		if got := said(decode[struct {
			Settings days `json:"settings"`
		}](t, rec).Settings); got != tt.want {
			t.Fatalf("the save of %v answered %s, want %s", tt.change, got, tt.want)
		}
		if got := read(); got != tt.want {
			t.Fatalf("after the save of %v: %s, want %s", tt.change, got, tt.want)
		}
	}
}

// The settings list the saved cards that stop working in the next two
// months, and whose each is, for Autopay & retries to show: a card that
// lasts longer is not among them, and with none to end the list is empty.
func TestTheCardsThatExpire(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	read := func() []expiringBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[settingsBody](t, rec).Expiring
	}
	if got := read(); got == nil || len(got) != 0 {
		t.Fatalf("listed %+v before any card was saved, want an empty list", got)
	}

	a.kestrelSaves(t, cardPays)
	// Next month's card ends within two months whatever the day, where the
	// business is or here: from the first of a month to the end of the next
	// is 61 days at most, and 62 from the day before.
	at := time.Now().UTC()
	month, year := at.Month()+1, at.Year()
	if month > time.December {
		month, year = time.January, year+1
	}
	rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: a.kestrelSignedIn(),
		body: map[string]any{"method": models.MethodCard, "token": devpay.Token("5555555555554444", int(month), year)}})
	expect(t, rec, http.StatusCreated, "")
	soon := decode[methodBody](t, rec)

	got := read()
	ends := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	if len(got) != 1 || got[0].ID != soon.ID || got[0].Customer.Slug != "kestrel-law" ||
		got[0].Customer.Name != "Kestrel Law" || got[0].Brand != "mastercard" || got[0].Last4 != "4444" ||
		got[0].ExpMonth != int(month) || got[0].ExpYear != year || got[0].EndsOn != ends {
		t.Fatalf("listed %+v, want Kestrel Law's Mastercard ending %s", got, ends)
	}
}
