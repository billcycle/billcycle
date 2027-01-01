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
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// chargedBody is what a charge made, as staff are sent it.
type chargedBody struct {
	Reference string       `json:"reference"`
	Status    string       `json:"status"`
	Payment   *paymentBody `json:"payment"`
}

// slowCards is the stand-in, but still working on every payment it is asked
// for, as Stripe can be on a card.
type slowCards struct{ provider.Provider }

func (slowCards) Pay(context.Context, provider.Request) (provider.Result, error) {
	return provider.Result{ID: "pi_dev_slow", Status: provider.Processing}, nil
}

// keptBody is a customer's saved cards and bank accounts as staff are sent
// them.
type keptBody struct {
	Saved []struct {
		methodBody
		SavedBy string `json:"saved_by"`
	} `json:"saved"`
	Provider string   `json:"provider"`
	Ready    bool     `json:"ready"`
	Currency string   `json:"currency"`
	Methods  []string `json:"methods"`
	CardFee  struct {
		Percent float64 `json:"percent"`
		Fixed   int64   `json:"fixed"`
	} `json:"card_fee"`
	Contact string `json:"contact"`
}

// keptPath is where Kestrel Law's saved methods are, for staff.
const keptPath = "/api/v1/admin/payments/methods/kestrel-law"

// kestrelSaves has Kestrel Law's contact save the card numbered number in
// the portal, and returns it.
func (a *api) kestrelSaves(t *testing.T, number string) methodBody {
	t.Helper()
	rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: a.kestrelSignedIn(),
		body: map[string]any{"method": models.MethodCard, "token": devpay.Token(number, 12, 2030)}})
	expect(t, rec, http.StatusCreated, "")
	return decode[methodBody](t, rec)
}

// Staff see the cards and bank accounts a customer saved, with who saved
// each, and charge one for an invoice, with the customer's agreement ticked:
// the payment is the staff member's, paid, and its trail says it was
// charged. A charge not agreed to is refused, and so is one for an invoice
// paid already. A card staff remove is gone from the list, and removing it
// again finds nothing. A customer who names no contact agrees by their name.
func TestChargingThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3}}), http.StatusOK, "")
	visa := a.kestrelSaves(t, cardPays)

	rec := a.do(request{method: http.MethodGet, path: keptPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	kept := decode[keptBody](t, rec)
	if len(kept.Saved) != 1 || kept.Saved[0].ID != visa.ID || kept.Saved[0].SavedBy != "Maya Brooks" ||
		kept.Saved[0].Brand != "visa" || kept.Provider != devpay.Name || !kept.Ready || kept.Currency != "USD" ||
		!slices.Equal(kept.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) ||
		kept.CardFee.Percent != 3 || kept.Contact != "Maya Brooks" {
		t.Fatalf("kept: %s", rec.Body)
	}

	charge := func(agreed bool) map[string]any {
		return map[string]any{"invoice": sent.Number, "method": visa.ID, "agreed": agreed}
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/charges", cookie: sam,
		body: charge(false)}), http.StatusUnprocessableEntity, "validation_failed")
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/charges", cookie: sam, body: charge(true)})
	expect(t, rec, http.StatusCreated, "")
	charged := decode[chargedBody](t, rec)
	if charged.Status != models.TrySucceeded || charged.Reference == "" || charged.Payment == nil {
		t.Fatalf("charged: %s", rec.Body)
	}
	p := *charged.Payment
	if p.Number != payNumber("0001") || p.Status != models.PaymentSucceeded || p.RecordedBy != "Sam Ortiz" ||
		p.Method != models.MethodCard || p.Last4 != "4242" || p.Fee == 0 || len(p.Paid) != 1 || p.Paid[0].Number != sent.Number {
		t.Fatalf("charged: %s", rec.Body)
	}
	if len(p.Trail) == 0 || p.Trail[0].ActorName != "Sam Ortiz" || p.Trail[0].Action != "payments.paid_online" ||
		p.Trail[0].Details["charged"] != true {
		t.Errorf("its trail: %+v", p.Trail)
	}
	// Its page has the card as saved, whose expiry it says under the card.
	if p.Saved == nil || p.Saved.ID != visa.ID || p.Saved.Last4 != "4242" || p.Saved.ExpMonth != visa.ExpMonth ||
		p.Saved.ExpYear != visa.ExpYear {
		t.Errorf("paid with %+v, saved as %+v", p.Saved, visa)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/charges", cookie: sam,
		body: charge(true)}), http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/charges", cookie: sam,
		raw: []byte("not a charge")}), http.StatusUnprocessableEntity, "validation_failed")

	one := keptPath + "/" + strconv.FormatUint(visa.ID, 10)
	expect(t, a.do(request{method: http.MethodDelete, path: one, cookie: sam}), http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodDelete, path: one, cookie: sam}), http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodDelete, path: keptPath + "/nothing", cookie: sam}),
		http.StatusBadRequest, "bad_request")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/methods/nobody", cookie: sam}),
		http.StatusNotFound, "not_found")
	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").Update("contact", "").Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: keptPath, cookie: sam})
	if got := decode[keptBody](t, rec); len(got.Saved) != 0 || got.Contact != "Kestrel Law" {
		t.Errorf("after removing it, with no contact named: %s", rec.Body)
	}
}

// A card the bank declines is refused with its code, which the window says
// plainly, and nothing is charged.
func TestAChargeTheBankDeclines(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	short := a.kestrelSaves(t, "4000000000009995")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/charges", cookie: sam,
		body: map[string]any{"invoice": sent.Number, "method": short.ID, "agreed": true}})
	expect(t, rec, http.StatusPaymentRequired, "payment_failed")
	if got := decode[struct {
		Details map[string]any `json:"details"`
	}](t, rec); got.Details["code"] != "insufficient_funds" {
		t.Errorf("declined: %s", rec.Body)
	}
	if n := a.rows(&models.Payment{}); n != 0 {
		t.Errorf("%d payments made", n)
	}
}

// Every role that sees customers sees their saved cards and bank accounts;
// only Admins and Billing charge or remove one. Nobody signed in does
// neither.
func TestWhoChargesSavedMethods(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	sent := sentDraft(t, a, sam)
	visa := a.kestrelSaves(t, cardPays)
	other := a.kestrelSaves(t, "5555555555554444")
	charge := map[string]any{"invoice": sent.Number, "method": visa.ID, "agreed": true}
	remove := keptPath + "/" + strconv.FormatUint(other.ID, 10)

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer sees them", kim, request{method: http.MethodGet, path: keptPath}, http.StatusOK},
		{"Staff see them", lee, request{method: http.MethodGet, path: keptPath}, http.StatusOK},
		{"a Viewer charges one", kim, request{method: http.MethodPost, path: "/api/v1/admin/payments/charges",
			body: charge}, http.StatusForbidden},
		{"Staff charge one", lee, request{method: http.MethodPost, path: "/api/v1/admin/payments/charges",
			body: charge}, http.StatusForbidden},
		{"a Viewer removes one", kim, request{method: http.MethodDelete, path: remove}, http.StatusForbidden},
		{"Staff remove one", lee, request{method: http.MethodDelete, path: remove}, http.StatusForbidden},
		{"nobody sees them", nil, request{method: http.MethodGet, path: keptPath}, http.StatusUnauthorized},
		{"nobody charges one", nil, request{method: http.MethodPost, path: "/api/v1/admin/payments/charges",
			body: charge}, http.StatusUnauthorized},
		{"Billing charge one", pat, request{method: http.MethodPost, path: "/api/v1/admin/payments/charges",
			body: charge}, http.StatusCreated},
		{"Billing remove one", pat, request{method: http.MethodDelete, path: remove}, http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
	var p models.Payment
	if err := a.db.Take(&p).Error; err != nil || p.RecordedBy != "Pat Jones" {
		t.Errorf("the payment is %+v, %v", p, err)
	}
}

// A card the provider is still working on has made no payment yet: the
// charge says so, with the try's reference, and the invoice owes it all
// until the provider's event says the card went through.
func TestAChargeTheProviderIsStillWorkingOn(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	visa := a.kestrelSaves(t, cardPays)
	a.online.Set(slowCards{a.bank})
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/charges", cookie: sam,
		body: map[string]any{"invoice": sent.Number, "method": visa.ID, "agreed": true}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[chargedBody](t, rec); got.Status != models.TryProcessing || got.Reference == "" ||
		got.Payment != nil {
		t.Fatalf("charged: %s", rec.Body)
	}
	if n := a.rows(&models.Payment{}); n != 0 {
		t.Errorf("%d payments made", n)
	}
}
