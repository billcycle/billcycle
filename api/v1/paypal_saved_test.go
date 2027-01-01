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
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/testsupport"
)

// palMethodsBody is what Payment methods shows of PayPal: the ways, the
// saved methods with a PayPal account's address, PayPal's fee and what was
// paid in it this year.
type palMethodsBody struct {
	Saved []struct {
		methodBody
		Email string `json:"email"`
	} `json:"saved"`
	Methods   []string `json:"methods"`
	PayPalFee struct {
		Percent float64 `json:"percent"`
		Fixed   int64   `json:"fixed"`
	} `json:"paypal_fee"`
	PayPalFees int64 `json:"paypal_fees"`
}

// palSavedBody is a saved method as the portal and staff are sent one, with
// a PayPal account's address.
type palSavedBody struct {
	ID     uint64 `json:"id"`
	Method string `json:"method"`
	Email  string `json:"email"`
}

// devMethodEvents is where a saved method is taken off at its stand-in.
func devMethodEvents(id uint64) string {
	return "/api/v1/admin/dev/payment-methods/" + strconv.FormatUint(id, 10) + "/events"
}

// A signed-in customer saves their PayPal account on Payment methods, which
// offers it with PayPal's fee: PayPal's page opens, shows who asks, and sends
// them back told which saving it was; finishing it lists the account with
// its address, the same account asked again. It pays an invoice at once
// from the Pay page, which offers it, saying one can be saved for autopay;
// staff see it with its address, kept by PayPal's stand-in, are told that
// one can be saved, and charge it for another invoice with PayPal's fee;
// Payment events names its address beside PayPal's events of it; and taken
// off in PayPal's own settings, by the stand-in's dashboard, it is no longer
// listed.
func TestSavingAPayPalAccountInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.palIntake()
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"paypal_fee": true, "paypal_fee_percent": 3.5}}), http.StatusOK, "")
	methods := func() palMethodsBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: methodsPath, cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		return decode[palMethodsBody](t, rec)
	}
	if got := methods(); len(got.Saved) != 0 || got.PayPalFee.Percent != 3.5 || got.PayPalFees != 0 ||
		!slices.Equal(got.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) {
		t.Fatalf("before saving: %+v", got)
	}

	rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel,
		body: map[string]any{"method": models.MethodPayPal}})
	expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
	e := decode[errorBody](t, rec)
	approve, _ := e.Details["approve_url"].(string)
	ref, _ := e.Details["setup"].(string)
	page := "http://localhost:8080" + devpaypal.PagePath
	if e.Error != "PayPal opens, to save your PayPal account." || !strings.HasPrefix(approve, page) || ref == "" {
		t.Fatalf("saving with PayPal: %s", rec.Body)
	}
	token := strings.TrimPrefix(approve, page)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/dev/paypal/" + token})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		palOrderBody
		Saving bool `json:"saving"`
	}](t, rec); !got.Saving || !got.Open || got.Amount != 0 || got.Business != a.settings.Current().General.BusinessName {
		t.Fatalf("PayPal's page shows %s", rec.Body)
	}
	back := a.answer(token, devpaypal.AnswerApprove, "maya@kestrel.example")
	if back.Path != "/payment-methods" || back.Query().Get("saving") != ref || back.Query().Has("cancelled") {
		t.Fatalf("sent back to %s", back)
	}

	finish := func() palSavedBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: methodsPath + "/setups/" + ref, cookie: kestrel,
			body: map[string]any{}})
		expect(t, rec, http.StatusOK, "")
		return decode[palSavedBody](t, rec)
	}
	saved := finish()
	if saved.Method != models.MethodPayPal || saved.Email != "maya@kestrel.example" || saved.ID == 0 {
		t.Fatalf("saved %+v", saved)
	}
	if again := finish(); again != saved {
		t.Errorf("finished again: %+v", again)
	}
	if got := methods(); len(got.Saved) != 1 || got.Saved[0].ID != saved.ID || got.Saved[0].Email != saved.Email {
		t.Errorf("after saving: %+v", got)
	}
	rec = a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel,
		body: map[string]any{"method": models.MethodPayPal}})
	expect(t, rec, http.StatusConflict, "conflict")

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Saved        []palSavedBody `json:"saved"`
		PayPalSaving bool           `json:"paypal_saving"`
	}](t, rec); len(got.Saved) != 1 || got.Saved[0] != saved || !got.PayPalSaving {
		t.Fatalf("Pay offers %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: map[string]any{"invoices": []string{sent.Number}, "amount": 0, "saved": saved.ID}})
	expect(t, rec, http.StatusCreated, "")
	paid := decode[triedBody](t, rec)
	if paid.Status != models.TrySucceeded || paid.Number == "" {
		t.Fatalf("paid with the saved account: %s", rec.Body)
	}
	if got := methods(); got.PayPalFees != (sent.Balance*350+5_000)/10_000 {
		t.Errorf("PayPal fees this year %d", got.PayPalFees)
	}

	rec = a.do(request{method: http.MethodGet, path: keptPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Saved []struct {
			palSavedBody
			Provider string `json:"provider"`
		} `json:"saved"`
		Methods   []string `json:"methods"`
		PayPalFee struct {
			Percent float64 `json:"percent"`
		} `json:"paypal_fee"`
		PayPal bool `json:"paypal"`
	}](t, rec); len(got.Saved) != 1 || got.Saved[0].palSavedBody != saved || got.Saved[0].Provider != devpaypal.Name ||
		!got.PayPal || !slices.Contains(got.Methods, models.MethodPayPal) || got.PayPalFee.Percent != 3.5 {
		t.Errorf("staff see %s", rec.Body)
	}
	another := sentDraft(t, a, sam)
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/charges", cookie: sam,
		body: map[string]any{"invoice": another.Number, "method": saved.ID, "agreed": true}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[chargedBody](t, rec).Payment; got == nil || got.Method != models.MethodPayPal ||
		got.RecordedBy != "Sam Ortiz" || got.Fee != (another.Balance*350+5_000)/10_000 {
		t.Errorf("staff charged it: %s", rec.Body)
	}

	// PayPal's event of the saving was sent as the account was saved, and
	// arrives in its own time, as PayPal's does: wait for it, then apply it.
	// The account was saved to pay with, not for autopay.
	a.palApplied(sam)
	if ev, ok := savingEvent(t, a, sam); !ok || ev.Kind != "method_saved" || ev.Status != models.EventProcessed ||
		ev.PayerEmail != saved.Email || ev.ForAutopay {
		t.Errorf("Payment events have the saving as %+v", ev)
	}

	expect(t, a.do(request{method: http.MethodPost, path: devMethodEvents(saved.ID), cookie: sam,
		body: map[string]any{"kind": "remove"}}), http.StatusNoContent, "")
	if got := methods(); len(got.Saved) != 0 {
		t.Errorf("after PayPal removed it: %+v", got)
	}
}

// A customer turning autopay on with PayPal from their subscription's page
// saves their PayPal account for it: PayPal's page sends them back to the
// subscription, and finishing the saving there turns autopay on with the
// account, in the words they were shown, which pays the subscription. A
// subscription that is not theirs is not found, and nothing is saved.
func TestSavingAPayPalAccountForAutopayFromASubscription(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.palIntake()
	kestrel := a.kestrelSignedIn()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", firstOfMonths(2))})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	rec = a.do(request{method: http.MethodGet, path: autopayPath, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	words := decode[autopayBody](t, rec).Words[models.MethodPayPal][models.ChargeOnIssued]
	if !strings.Contains(words, "this PayPal account") {
		t.Fatalf("the words for PayPal: %q", words)
	}
	saving := func(sub uint64) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel, body: map[string]any{
			"method": models.MethodPayPal, "subscription": sub,
			"autopay": map[string]any{"charge_on": models.ChargeOnIssued, "words": words},
		}})
	}
	expect(t, saving(made.ID+100), http.StatusNotFound, "not_found")

	rec = saving(made.ID)
	expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
	e := decode[errorBody](t, rec)
	approve, _ := e.Details["approve_url"].(string)
	ref, _ := e.Details["setup"].(string)
	back := a.answer(strings.TrimPrefix(approve, "http://localhost:8080"+devpaypal.PagePath), devpaypal.AnswerApprove,
		"maya@kestrel.example")
	if back.Path != "/subscriptions/"+strconv.FormatUint(made.ID, 10) || back.Query().Get("saving") != ref {
		t.Fatalf("sent back to %s", back)
	}
	rec = a.do(request{method: http.MethodPost, path: methodsPath + "/setups/" + ref, cookie: kestrel,
		body: map[string]any{}})
	expect(t, rec, http.StatusOK, "")
	saved := decode[palSavedBody](t, rec)
	rec = a.do(request{method: http.MethodGet, path: autopayPath, cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if on := decode[autopayBody](t, rec); on.Status != models.AutopayOn || on.Method == nil ||
		on.Method.ID != saved.ID || on.Agreement == nil || on.Agreement.Words != words || on.Agreement.Method != "PayPal" {
		t.Fatalf("autopay: %s", rec.Body)
	}
	if got := decode[chargedSubscriptionBody](t, a.do(request{method: http.MethodGet,
		path: "/api/v1/admin/subscriptions/" + strconv.FormatUint(made.ID, 10), cookie: sam})); !got.ChargeItself ||
		got.Charges == nil || got.Charges.Method == nil || got.Charges.Method.Method != models.MethodPayPal {
		t.Errorf("the subscription: %+v", got)
	}
	// Payment events say the account was saved for autopay.
	a.palApplied(sam)
	if ev, ok := savingEvent(t, a, sam); !ok || ev.Kind != "method_saved" || !ev.ForAutopay {
		t.Errorf("Payment events have the saving as %+v", ev)
	}

	// Autopay & retries counts them among the customers autopay charges a
	// PayPal account.
	if got := decode[struct {
		PayPal paypalInfo `json:"paypal"`
	}](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam})); got.PayPal.Autopay == nil ||
		*got.PayPal.Autopay != 1 {
		t.Errorf("autopay charges %v PayPal accounts", got.PayPal.Autopay)
	}

	// A payment from the account says, on its page, since when autopay
	// charges it, and who agreed, in the portal.
	another := sentDraft(t, a, sam)
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/charges", cookie: sam,
		body: map[string]any{"invoice": another.Number, "method": saved.ID, "agreed": true}})
	expect(t, rec, http.StatusCreated, "")
	charged := decode[chargedBody](t, rec).Payment
	if charged == nil {
		t.Fatalf("staff charged it: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + charged.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		AutopaySince *struct {
			How      string    `json:"how"`
			AgreedBy string    `json:"agreed_by"`
			AgreedAt time.Time `json:"agreed_at"`
		} `json:"autopay_since"`
	}](t, rec).AutopaySince; got == nil || got.How != models.AgreedInPortal || got.AgreedBy != "Maya Brooks" ||
		got.AgreedAt.IsZero() {
		t.Errorf("the payment's page: %s", rec.Body)
	}
}

// savedEvent is a PayPal account saved, as Payment events lists it.
type savedEvent struct {
	Type       string `json:"type"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	PayerEmail string `json:"payer_email"`
	ForAutopay bool   `json:"for_autopay"`
}

// savingEvent is the latest event of a PayPal account saved that Payment
// events lists, read as by, and false when it lists none.
func savingEvent(t *testing.T, a *api, by *http.Cookie) (savedEvent, bool) {
	t.Helper()
	rec := a.do(request{method: http.MethodGet, path: eventsPath + "?provider=" + devpaypal.Name, cookie: by})
	expect(t, rec, http.StatusOK, "")
	for _, ev := range decode[struct {
		Items []savedEvent `json:"items"`
	}](t, rec).Items {
		if ev.Type == paypal.EventTokenCreated {
			return ev, true
		}
	}
	return savedEvent{}, false
}

// Coming back from PayPal's page without agreeing finishes nothing, and
// PayPal's page waits for the customer still; another customer's saving is
// not found.
func TestLeavingPayPalsPageBeforeSaving(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	rec := a.do(request{method: http.MethodPost, path: methodsPath, cookie: kestrel,
		body: map[string]any{"method": models.MethodPayPal}})
	expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
	e := decode[errorBody](t, rec)
	approve, _ := e.Details["approve_url"].(string)
	ref, _ := e.Details["setup"].(string)
	back := a.answer(strings.TrimPrefix(approve, "http://localhost:8080"+devpaypal.PagePath), devpaypal.AnswerCancel, "")
	if back.Query().Get("saving") != ref || back.Query().Get("cancelled") != "1" {
		t.Fatalf("sent back to %s", back)
	}
	rec = a.do(request{method: http.MethodPost, path: methodsPath + "/setups/" + ref, cookie: kestrel,
		body: map[string]any{}})
	expect(t, rec, http.StatusPaymentRequired, "payment_requires_action")
	if got := decode[errorBody](t, rec); got.Details["approve_url"] != approve {
		t.Errorf("back without agreeing: %s", rec.Body)
	}
	other := a.harborPineSignedIn(sam)
	expect(t, a.do(request{method: http.MethodPost, path: methodsPath + "/setups/" + ref, cookie: other,
		body: map[string]any{}}), http.StatusNotFound, "not_found")
}

// The stand-in's dashboard takes a saved card off too, and refuses what it
// cannot do: anything but removing, a method nobody saved, an ID that is
// none, and a card the stand-in cannot be reached to take off.
func TestRemovingAtTheStandIn(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.intake()
	visa := a.kestrelSaves(t, cardPays)
	for _, tt := range []struct {
		name string
		req  request
		code int
		says string
	}{
		{"anything but removing", request{method: http.MethodPost, path: devMethodEvents(visa.ID), cookie: sam,
			body: map[string]any{"kind": "replace"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"nobody's", request{method: http.MethodPost, path: devMethodEvents(visa.ID + 99), cookie: sam,
			body: map[string]any{"kind": "remove"}}, http.StatusNotFound, "not_found"},
		{"no ID", request{method: http.MethodPost, path: "/api/v1/admin/dev/payment-methods/x/events", cookie: sam,
			body: map[string]any{"kind": "remove"}}, http.StatusBadRequest, "bad_request"},
		{"not JSON", request{method: http.MethodPost, path: devMethodEvents(visa.ID), cookie: sam, raw: []byte("{")},
			http.StatusUnprocessableEntity, "validation_failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(tt.req), tt.code, tt.says)
		})
	}
	expect(t, a.do(request{method: http.MethodPut, path: devOutage, cookie: sam, body: map[string]any{"on": true}}),
		http.StatusNoContent, "")
	rec := a.do(request{method: http.MethodPost, path: devMethodEvents(visa.ID), cookie: sam,
		body: map[string]any{"kind": "remove"}})
	if rec.Code < http.StatusInternalServerError {
		t.Errorf("with the stand-in out of reach: %d %s", rec.Code, rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPut, path: devOutage, cookie: sam, body: map[string]any{"on": false}}),
		http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodPost, path: devMethodEvents(visa.ID), cookie: sam,
		body: map[string]any{"kind": "remove"}}), http.StatusNoContent, "")
	rec = a.do(request{method: http.MethodGet, path: methodsPath, cookie: a.kestrelSignedIn()})
	expect(t, rec, http.StatusOK, "")
	if got := decode[methodsBody](t, rec); len(got.Saved) != 0 || got.Provider != devpay.Name {
		t.Errorf("after removing it at the stand-in: %s", rec.Body)
	}
}

// The stand-in's dashboard fails, said as a failure, when the database does
// as it finds the saved method to take off, or tries the events waiting once
// it has: the method stays listed until its event is tried.
func TestRemovingAtTheStandInWhenTheDatabaseFails(t *testing.T) {
	for _, tt := range []struct{ name, table string }{
		{"finding the method", "payment_methods"},
		{"trying the events waiting", "payment_events"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := standIn(t)
			sam := billing(t, a)
			visa := a.kestrelSaves(t, cardPays)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: tt.table})
				failed(t, a.do(request{method: http.MethodPost, path: devMethodEvents(visa.ID), cookie: sam,
					body: map[string]any{"kind": "remove"}}))
			})
			rec := a.do(request{method: http.MethodGet, path: methodsPath, cookie: a.kestrelSignedIn()})
			expect(t, rec, http.StatusOK, "")
			if got := decode[methodsBody](t, rec); len(got.Saved) != 1 || got.Saved[0].ID != visa.ID {
				t.Errorf("after the failure: %s", rec.Body)
			}
		})
	}
}
