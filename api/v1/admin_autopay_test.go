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
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// staffAutopayBody is a customer's autopay as staff see it.
type staffAutopayBody struct {
	Status string `json:"status"`
	Method *struct {
		methodBody
		SavedBy string `json:"saved_by"`
	} `json:"method"`
	ChargeOn  string `json:"charge_on"`
	Fixed     bool   `json:"fixed"`
	Agreement *struct {
		How      string    `json:"how"`
		AgreedBy string    `json:"agreed_by"`
		AgreedAt time.Time `json:"agreed_at"`
	} `json:"agreement"`
	Subscriptions []struct {
		ID      uint64 `json:"id"`
		Name    string `json:"name"`
		Status  string `json:"status"`
		Amount  int64  `json:"amount"`
		Charges bool   `json:"charges"`
	} `json:"subscriptions"`
	Next *struct {
		Subscription uint64 `json:"subscription"`
		On           string `json:"on"`
		Total        int64  `json:"total"`
		Fee          int64  `json:"fee"`
		Amount       int64  `json:"amount"`
		Currency     string `json:"currency"`
	} `json:"next"`
	Contact  string   `json:"contact"`
	Retries  []int    `json:"retries"`
	Kinds    []string `json:"kinds"`
	GaveUp   string   `json:"gave_up"`
	LeftOut  string   `json:"left_out"`
	ThisYear struct {
		Charges int64 `json:"charges"`
		Failed  int64 `json:"failed"`
	} `json:"this_year"`
}

// chargesBody is how autopay pays a subscription's invoices, as staff are
// sent it with the subscription, in a list or alone.
type chargesBody struct {
	Status string `json:"status"`
	Method *struct {
		Method string `json:"method"`
		Brand  string `json:"brand"`
		Last4  string `json:"last4"`
	} `json:"method"`
	ChargeOn string `json:"charge_on"`
	Fixed    bool   `json:"fixed"`
}

// chargedSubscriptionBody is a subscription as staff are sent it, read for
// whether it charges itself.
type chargedSubscriptionBody struct {
	ChargeItself bool         `json:"charge_itself"`
	Autopay      string       `json:"autopay"`
	Charges      *chargesBody `json:"charges"`
}

// staffAutopayPath is where Kestrel Law's autopay is, for staff.
const staffAutopayPath = "/api/v1/admin/payments/autopay/kestrel-law"

// kestrelTurnsOnAutopay has Kestrel Law's contact save the card that pays
// in the portal, for autopay on the issue date, in the words the portal
// showed them.
func (a *api) kestrelTurnsOnAutopay(t *testing.T) methodBody {
	t.Helper()
	kestrel := a.kestrelSignedIn()
	rec := a.do(request{method: http.MethodGet, path: autopayPath, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	words := decode[autopayBody](t, rec).Words["either"][models.ChargeOnIssued]
	rec = a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel, body: map[string]any{
		"method": models.MethodCard, "token": devpay.Token(cardPays, 12, 2030),
		"autopay": map[string]any{"charge_on": models.ChargeOnIssued, "words": words},
	}})
	expect(t, rec, http.StatusCreated, "")
	return decode[methodBody](t, rec)
}

// chargesCard writes in that the autopay of the customer with id is on,
// charging a Visa of theirs, for a test of what autopay does with an invoice
// that asks nothing of how it was turned on.
func (a *api) chargesCard(t *testing.T, id uint64) {
	t.Helper()
	a.charges(t, id, models.MethodCard)
}

// chargesItself has the subscription with id charge itself, as staff do once
// its customer's autopay is on.
func (a *api) chargesItself(t *testing.T, id uint64) {
	t.Helper()
	if err := a.db.Model(&models.Subscription{}).Where("id = ?", id).Update("charge_itself", true).Error; err != nil {
		t.Fatal(err)
	}
}

// charges is chargesCard with a saved method of kind: a Visa, or a bank
// account or a PayPal account.
func (a *api) charges(t *testing.T, id uint64, kind string) {
	t.Helper()
	m := models.PaymentMethod{
		CustomerID: id, Provider: "stripe", ProviderMethod: fmt.Sprintf("pm_written_%d", id),
		ProviderCustomer: "cus_written", Kind: kind, Last4: "4242", SavedBy: "Nora Fields", CreatedAt: time.Now().UTC(),
	}
	if kind == models.MethodCard {
		m.CardBrand, m.ExpMonth, m.ExpYear = "visa", 12, 2030
	}
	if err := a.db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Model(&models.Customer{}).Where("id = ?", id).
		Updates(map[string]any{"autopay": models.AutopayOn, "autopay_method_id": m.ID}).Error; err != nil {
		t.Fatal(err)
	}
}

// Staff see a customer's autopay, with the subscriptions it pays and its
// next charge with the card fee. A subscription is set to charge itself only
// while autopay is on: before, the editor's switch is refused; once the
// customer turns autopay on, it pays each of their subscriptions, and staff
// take one off it, which the portal is told, and put it back. Staff turn
// autopay off, which ends it under their name, emails nobody, and takes
// every subscription off it; turning it off again answers as it is.
func TestStaffAutopayThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3}}), http.StatusOK, "")
	autopay := func() staffAutopayBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: staffAutopayPath, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[staffAutopayBody](t, rec)
	}
	subscription := func(method, path string, body map[string]any, status int) chargedSubscriptionBody {
		t.Helper()
		rec := a.do(request{method: method, path: path, cookie: sam, body: body})
		expect(t, rec, status, "")
		return decode[chargedSubscriptionBody](t, rec)
	}

	start := firstOfMonths(2)
	body := careBody("kestrel-law", start)
	body["charge_itself"] = true
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam, body: body})
	expect(t, rec, http.StatusConflict, "autopay_off")
	if got := decode[errorBody](t, rec); got.Details["field"] != "charge_itself" {
		t.Errorf("refused as %s", rec.Body)
	}
	body["charge_itself"] = false
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)

	off := autopay()
	if off.Status != models.AutopayOff || off.Method != nil || off.Agreement != nil || off.Next != nil ||
		off.ChargeOn != models.ChargeOnIssued || len(off.Subscriptions) != 1 || off.Subscriptions[0].ID != made.ID ||
		off.Subscriptions[0].Charges || off.Contact != "Maya Brooks" || off.GaveUp != "" {
		t.Fatalf("before autopay: %+v", off)
	}
	// The customer's form names the ways they can save a method for it,
	// a PayPal account among them only while they can save one.
	if !slices.Contains(off.Kinds, models.MethodCard) || !slices.Contains(off.Kinds, models.MethodPayPal) {
		t.Errorf("the ways to save for autopay: %v", off.Kinds)
	}
	for _, saving := range []bool{false, true} {
		expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
			body: map[string]any{"paypal_saving": saving}}), http.StatusOK, "")
		if got := autopay().Kinds; slices.Contains(got, models.MethodPayPal) != saving {
			t.Errorf("with PayPal saving %v, the ways to save for autopay: %v", saving, got)
		}
	}

	visa := a.kestrelTurnsOnAutopay(t)
	on := autopay()
	if on.Status != models.AutopayOn || on.Method == nil || on.Method.ID != visa.ID || on.Method.Brand != "visa" ||
		on.Method.SavedBy != "Maya Brooks" || on.ChargeOn != models.ChargeOnIssued || on.Fixed ||
		on.Agreement == nil || on.Agreement.How != models.AgreedInPortal || on.Agreement.AgreedBy != "Maya Brooks" ||
		on.Agreement.AgreedAt.IsZero() || len(on.Subscriptions) != 1 || !on.Subscriptions[0].Charges ||
		!slices.Equal(on.Retries, []int{3, 7, 14}) || on.GaveUp != "" {
		t.Fatalf("on: %+v", on)
	}
	if n := on.Next; n == nil || n.Subscription != made.ID || n.On != start || n.Total < made.Amount || n.Fee == 0 ||
		n.Amount != n.Total+n.Fee || n.Currency != "USD" {
		t.Fatalf("the next charge: %+v", on.Next)
	}
	got := subscription(http.MethodGet, path, nil, http.StatusOK)
	if ch := got.Charges; !got.ChargeItself || got.Autopay != models.AutopayOn || ch == nil ||
		ch.Status != models.AutopayOn || ch.Method == nil || ch.Method.Method != models.MethodCard ||
		ch.Method.Brand != "visa" || ch.Method.Last4 != "4242" || ch.ChargeOn != models.ChargeOnIssued || ch.Fixed {
		t.Fatalf("its page: %+v, %+v", got, got.Charges)
	}

	// The list is filtered by whether autopay charges each, which it says,
	// and its figures say what autopay is set to collect.
	if err := a.db.Model(&models.Subscription{}).Where("id = ?", made.ID).
		UpdateColumn("status", models.SubscriptionActive).Error; err != nil {
		t.Fatal(err)
	}
	type listBody struct {
		Items []struct {
			ID      uint64       `json:"id"`
			Charges *chargesBody `json:"charges"`
		} `json:"items"`
		Figures struct {
			AutopayCount   int64     `json:"autopay_count"`
			AutopayMonthly int64     `json:"autopay_monthly"`
			AutopayOthers  []sumBody `json:"autopay_others"`
		} `json:"figures"`
	}
	list := func(autopay string) listBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions?autopay=" + autopay, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[listBody](t, rec)
	}
	charged := list("charged")
	if len(charged.Items) != 1 || charged.Items[0].ID != made.ID || charged.Items[0].Charges == nil ||
		charged.Items[0].Charges.Method == nil || charged.Figures.AutopayCount != 1 ||
		charged.Figures.AutopayMonthly != made.Monthly || charged.Figures.AutopayOthers == nil {
		t.Fatalf("charged by autopay: %+v", charged)
	}
	if emailed := list("emailed"); len(emailed.Items) != 0 {
		t.Errorf("emailed to pay: %+v", emailed)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions?autopay=sometimes", cookie: sam})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Details["field"] != "autopay" {
		t.Errorf("refused as %s", rec.Body)
	}

	// Staff take it off autopay with the editor; the portal is told, and
	// autopay has nothing to charge.
	body["charge_itself"] = false
	got = subscription(http.MethodPut, path, body, http.StatusOK)
	if got.ChargeItself || got.Charges != nil || got.Autopay != models.AutopayOn {
		t.Fatalf("taken off autopay: %+v", got)
	}
	if seen := autopay(); seen.Subscriptions[0].Charges || seen.Next != nil || seen.Status != models.AutopayOn {
		t.Fatalf("with it off autopay: %+v", seen)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/subscriptions", cookie: a.kestrelSignedIn()})
	expect(t, rec, http.StatusOK, "")
	portal := decode[struct {
		Subscriptions []struct {
			ID           uint64 `json:"id"`
			ChargeItself bool   `json:"charge_itself"`
		} `json:"subscriptions"`
	}](t, rec)
	if len(portal.Subscriptions) != 1 || portal.Subscriptions[0].ChargeItself {
		t.Errorf("the portal is told %+v", portal)
	}
	body["charge_itself"] = true
	if got := subscription(http.MethodPut, path, body, http.StatusOK); !got.ChargeItself || got.Charges == nil {
		t.Fatalf("put back on autopay: %+v", got)
	}

	emails := a.rows(&models.Email{})
	rec = a.do(request{method: http.MethodDelete, path: staffAutopayPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	turned := decode[staffAutopayBody](t, rec)
	if turned.Status != models.AutopayOff || turned.Method != nil || turned.Agreement != nil || turned.Next != nil ||
		len(turned.Subscriptions) != 1 || turned.Subscriptions[0].Charges {
		t.Fatalf("turned off: %s", rec.Body)
	}
	if n := a.rows(&models.Email{}); n != emails {
		t.Errorf("turning autopay off queued %d emails", n-emails)
	}
	if trail := actions(a.activity(sam, "?area=autopay")); !slices.Contains(trail, "payments.autopay_off by Sam Ortiz") {
		t.Errorf("the trail has %q", trail)
	}
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body}), http.StatusConflict,
		"autopay_off")
	rec = a.do(request{method: http.MethodDelete, path: staffAutopayPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if again := decode[staffAutopayBody](t, rec); again.Status != models.AutopayOff {
		t.Errorf("turned off again: %s", rec.Body)
	}

	// A customer who names no contact turns it on by their name.
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").Update("contact", "").Error; err != nil {
		t.Fatal(err)
	}
	if seen := autopay(); seen.Contact != "Kestrel Law" {
		t.Errorf("with no contact named, it is %q's", seen.Contact)
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		expect(t, a.do(request{method: method, path: "/api/v1/admin/payments/autopay/nobody", cookie: sam}),
			http.StatusNotFound, "not_found")
	}
}

// Staff and the customer, in the portal, are told why a customer's autopay
// is paused, as the trail keeps its pause: the invoice whose last try was
// declined, when that paused it, and nothing when the method it charged is
// gone.
func TestWhyAutopayWaitsIsSaid(t *testing.T) {
	tests := []struct {
		name    string
		details string
		want    string
	}{
		{"its last try declined", `{"declined":true,"invoice":"INV-2026-0434","method":"card","last4":"9995"}`,
			"INV-2026-0434"},
		{"its method gone", `{"method":"card","last4":"4242"}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := standIn(t)
			sam := billing(t, a)
			var kestrel models.Customer
			if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
				t.Fatal(err)
			}
			if err := a.db.Model(&kestrel).Update("autopay", models.AutopayPaused).Error; err != nil {
				t.Fatal(err)
			}
			if err := a.db.Create(&models.Activity{
				OccurredAt: time.Now().UTC(), ActorKind: models.ActorSystem, ActorName: "BillCycle",
				Action: payments.ActionAutopayPaused, Details: tt.details, CustomerID: &kestrel.ID,
				SubjectKind: models.SubjectCustomer, SubjectID: &kestrel.ID,
			}).Error; err != nil {
				t.Fatal(err)
			}
			rec := a.do(request{method: http.MethodGet, path: staffAutopayPath, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			if got := decode[staffAutopayBody](t, rec); got.Status != models.AutopayPaused || got.GaveUp != tt.want {
				t.Errorf("paused, staff are told %s", rec.Body)
			}
			rec = a.do(request{method: http.MethodGet, path: autopayPath, cookie: a.kestrelSignedIn()})
			expect(t, rec, http.StatusOK, "")
			if got := decode[autopayBody](t, rec); got.Status != models.AutopayPaused || got.GaveUp != tt.want {
				t.Errorf("paused, the customer is told %s", rec.Body)
			}
		})
	}
}

// While Settings keeps autopay from the bank account a customer chose, both
// are told their autopay is paused, and that bank accounts are what it no
// longer charges, with no agreement in force; let charge them again, it is on
// with that account under the agreement it was, with nothing done to it.
func TestAutopaySettingsKeepsFromABankAccount(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	charge := func(banks bool) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/autopay", cookie: sam,
			body: map[string]any{"bank_accounts": banks}}), http.StatusOK, "")
	}
	read := func() (staffAutopayBody, autopayBody) {
		t.Helper()
		staff := a.do(request{method: http.MethodGet, path: staffAutopayPath, cookie: sam})
		expect(t, staff, http.StatusOK, "")
		theirs := a.do(request{method: http.MethodGet, path: autopayPath, cookie: kestrel})
		expect(t, theirs, http.StatusOK, "")
		return decode[staffAutopayBody](t, staff), decode[autopayBody](t, theirs)
	}
	charge(true)
	_, before := read()
	rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel, body: map[string]any{
		"method": models.MethodBankAccount, "token": devpay.BankToken("110000000", "000123456789"),
		"autopay": map[string]any{
			"charge_on": models.ChargeOnIssued, "words": before.Words[models.MethodBankAccount][models.ChargeOnIssued],
		},
	}})
	expect(t, rec, http.StatusCreated, "")
	bank := decode[methodBody](t, rec)
	on := func() {
		t.Helper()
		if staff, theirs := read(); staff.Status != models.AutopayOn || staff.Method == nil || staff.Method.ID != bank.ID ||
			staff.Agreement == nil || staff.LeftOut != "" || theirs.Status != models.AutopayOn || theirs.Method == nil ||
			theirs.Method.ID != bank.ID || theirs.Agreement == nil || theirs.LeftOut != "" {
			t.Fatalf("with bank accounts charged, staff are told %+v, and the customer %+v", staff, theirs)
		}
	}
	on()

	charge(false)
	staff, theirs := read()
	if staff.Status != models.AutopayPaused || staff.Method != nil || staff.Agreement != nil ||
		staff.LeftOut != models.MethodBankAccount || staff.GaveUp != "" || slices.Contains(staff.Kinds, "bank_account") {
		t.Errorf("with bank accounts left out, staff are told %+v", staff)
	}
	if theirs.Status != models.AutopayPaused || theirs.Method != nil || theirs.Agreement != nil ||
		theirs.LeftOut != models.MethodBankAccount || theirs.GaveUp != "" || len(theirs.Methods) != 0 {
		t.Errorf("with bank accounts left out, the customer is told %+v", theirs)
	}

	charge(true)
	on()
}

// Staff are told how many charges autopay made at a customer's invoices this
// year, and how many of them failed: its own tries, gone through or
// declined, not a payment the customer made online nor last year's, and not
// another customer's.
func TestAutopayChargesThisYearAreSaid(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: map[string]any{
		"name": "Harbor & Pine Dental", "email": "office@harborpine.example",
	}}), http.StatusCreated, "")
	var kestrel, harbor models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Where("slug = ?", "harbor-pine-dental").Take(&harbor).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i, x := range []struct {
		whose   models.Customer
		at      time.Time
		status  string
		autopay bool
	}{
		{kestrel, now, models.TrySucceeded, true},
		{kestrel, now, models.TryFailed, true},
		{kestrel, now, models.TrySucceeded, false},
		{kestrel, now.AddDate(-1, -1, 0), models.TrySucceeded, true},
		{harbor, now, models.TryFailed, true},
	} {
		try := models.PaymentTry{
			Reference: fmt.Sprintf("try-%d", i), CustomerID: x.whose.ID, Status: x.status,
			Method: models.MethodCard, Amount: 95000, Currency: "USD", Provider: "dev", CreatedAt: x.at,
			UpdatedAt: x.at, Autopay: x.autopay,
		}
		if x.status == models.TryFailed {
			try.FailureCode = "card_declined"
		}
		if err := a.db.Create(&try).Error; err != nil {
			t.Fatal(err)
		}
	}
	rec := a.do(request{method: http.MethodGet, path: staffAutopayPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[staffAutopayBody](t, rec).ThisYear; got.Charges != 2 || got.Failed != 1 {
		t.Errorf("this year, staff are told %s", rec.Body)
	}
}

// Every role that sees customers sees their autopay; only Admins and Billing,
// who charge saved methods, turn it off. Nobody signed in does neither.
func TestWhoTurnsAutopayOff(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	a.kestrelTurnsOnAutopay(t)

	tests := []struct {
		name   string
		cookie *http.Cookie
		method string
		status int
	}{
		{"a Viewer sees it", kim, http.MethodGet, http.StatusOK},
		{"Staff see it", lee, http.MethodGet, http.StatusOK},
		{"a Viewer turns it off", kim, http.MethodDelete, http.StatusForbidden},
		{"Staff turn it off", lee, http.MethodDelete, http.StatusForbidden},
		{"nobody sees it", nil, http.MethodGet, http.StatusUnauthorized},
		{"nobody turns it off", nil, http.MethodDelete, http.StatusUnauthorized},
		{"Billing turn it off", pat, http.MethodDelete, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: tt.method, path: staffAutopayPath, cookie: tt.cookie}), tt.status, "")
		})
	}
	var agreement models.AutopayAgreement
	if err := a.db.Take(&agreement).Error; err != nil || agreement.EndedBy != "Pat Jones" {
		t.Errorf("the agreement is %+v, %v", agreement, err)
	}
}

// A subscription its customer cancelled runs no more, so autopay has no
// next invoice of it to charge: staff's view of the customer's autopay lists
// it, as autopay pays it, and names no next charge.
func TestStaffAutopayOfACancelledSubscription(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.kestrelTurnsOnAutopay(t)
	today := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions",
		cookie: sam})).Today
	body := careBody("kestrel-law", today)
	body["charge_itself"] = true
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	expect(t, a.do(request{method: http.MethodPost, path: devRuns, cookie: sam}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/portal/subscriptions/%d/cancel", made.ID),
		cookie: a.kestrelSignedIn(), body: map[string]any{"reason": "Moving the practice"}}), http.StatusOK, "")

	rec = a.do(request{method: http.MethodGet, path: staffAutopayPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got := decode[staffAutopayBody](t, rec)
	if got.Status != models.AutopayOn || len(got.Subscriptions) != 1 || got.Subscriptions[0].ID != made.ID ||
		got.Subscriptions[0].Status != models.SubscriptionActive || !got.Subscriptions[0].Charges || got.Next != nil {
		t.Fatalf("with its one subscription cancelled: %s", rec.Body)
	}
}

// A database that fails is a failure, said as one, reading a customer's
// autopay for staff and turning it off: reading the customer, the
// subscriptions it pays, or its charges this year.
func TestStaffAutopayWhenTheDatabaseFails(t *testing.T) {
	for _, tt := range []struct {
		name   string
		method string
		op     testsupport.Op
		table  string
	}{
		{"seeing: the customer", http.MethodGet, testsupport.Query, "customers"},
		{"seeing: the subscriptions", http.MethodGet, testsupport.Query, "subscriptions"},
		{"seeing: this year's charges", http.MethodGet, testsupport.Row, "payment_tries"},
		{"turning off: the subscriptions", http.MethodDelete, testsupport.Query, "subscriptions"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := standIn(t)
			sam := billing(t, a)
			testsupport.Fail(t, a.db, testsupport.Fault{Op: tt.op, Table: tt.table})
			failed(t, a.do(request{method: tt.method, path: staffAutopayPath, cookie: sam}))
		})
	}
}
