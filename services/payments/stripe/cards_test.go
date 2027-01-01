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

package stripe_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// setupIntent is a fixture SetupIntent.
func setupIntent(id, status string, fields map[string]any) map[string]any {
	si := map[string]any{
		"id": id, "object": "setup_intent", "status": status, "customer": "cus_1",
		"client_secret": id + "_secret_abc", "payment_method": visa(),
		"metadata": map[string]any{"billcycle_customer": "kestrel-law"},
	}
	for k, v := range fields {
		si[k] = v
	}
	return si
}

func TestSaveMethod(t *testing.T) {
	req := provider.SetupRequest{
		Reference: "set_1", Customer: "cus_1", ConfirmationToken: "ctoken_1",
		ReturnURL: "https://billing.example.test/portal/methods", CustomerReference: "kestrel-law",
	}
	tests := []struct {
		name   string
		answer func(url.Values) (int, any)
		want   provider.Setup
	}{
		{"saved", answer(setupIntent("seti_1", "succeeded", nil)),
			provider.Setup{ID: "seti_1", Status: provider.Succeeded, Customer: "cus_1", CustomerReference: "kestrel-law",
				PaymentMethod: "pm_1", Card: visaCard}},
		{"the bank asks", answer(setupIntent("seti_1", "requires_action", nil)),
			provider.Setup{ID: "seti_1", Status: provider.RequiresAction, Customer: "cus_1", CustomerReference: "kestrel-law",
				ClientSecret: "seti_1_secret_abc", PaymentMethod: "pm_1", Card: visaCard}},
		{"declined", stripeError(http.StatusPaymentRequired, "card_error", "card_declined", "Your card was declined.",
			map[string]any{"decline_code": "generic_decline",
				"setup_intent": setupIntent("seti_1", "requires_payment_method", map[string]any{"payment_method": nil})}),
			provider.Setup{ID: "seti_1", Status: provider.Failed, Customer: "cus_1", CustomerReference: "kestrel-law",
				FailureCode: "generic_decline", FailureMessage: "Your card was declined."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodPost, "/v1/setup_intents", tt.answer)
			got, err := p.SaveMethod(context.Background(), req)
			if err != nil {
				t.Fatalf("SaveCard: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("SaveCard = %+v\nwant       %+v", got, tt.want)
			}
			sent := f.last(http.MethodPost, "/v1/setup_intents")
			wantForm(t, sent.form, map[string]string{
				"confirm": "true", "confirmation_token": "ctoken_1", "customer": "cus_1", "usage": "off_session",
				"allowed_payment_method_types[0]": "card", "metadata[billcycle_customer]": "kestrel-law",
				"return_url": "https://billing.example.test/portal/methods", "expand[0]": "payment_method",
			}, []string{"payment_method", "use_stripe_sdk"})
			if key := sent.header.Get("Idempotency-Key"); key != "setup:set_1" {
				t.Fatalf("Idempotency-Key = %q", key)
			}
		})
	}

	t.Run("a token that can't be used", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodPost, "/v1/setup_intents", stripeError(http.StatusBadRequest, "invalid_request_error", "",
			"This ConfirmationToken has expired.", map[string]any{"param": "confirmation_token"}))
		_, err := p.SaveMethod(context.Background(), req)
		wantErr(t, err, provider.ErrCardDetails)
	})
	t.Run("Stripe failing", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodPost, "/v1/setup_intents", stripeError(http.StatusServiceUnavailable, "api_error", "", "down", nil))
		_, err := p.SaveMethod(context.Background(), req)
		wantErr(t, err, provider.ErrUnavailable)
	})
	bad := map[string]func(*provider.SetupRequest){
		"no reference":          func(r *provider.SetupRequest) { r.Reference = "" },
		"no token":              func(r *provider.SetupRequest) { r.ConfirmationToken = "" },
		"a token that isn't":    func(r *provider.SetupRequest) { r.ConfirmationToken = "ctoken_1&usage=on_session" },
		"no customer":           func(r *provider.SetupRequest) { r.Customer = "" },
		"a customer that isn't": func(r *provider.SetupRequest) { r.Customer = "cus_1/x" },
		"a method that isn't":   func(r *provider.SetupRequest) { r.Method = "paypal" },
	}
	for name, change := range bad {
		t.Run(name, func(t *testing.T) {
			p, f := newProvider(t, "")
			r := req
			change(&r)
			if _, err := p.SaveMethod(context.Background(), r); err == nil || f.requests() != 0 {
				t.Fatalf("SaveCard = %v after %d requests", err, f.requests())
			}
		})
	}
}

// A bank account is saved only verified at once, by the customer signing in
// to their bank in Stripe's field; one Stripe would verify by small deposits
// is called off as it comes back, and answered as not saved.
func TestSaveBankAccount(t *testing.T) {
	req := provider.SetupRequest{
		Reference: "set_2", Customer: "cus_1", Method: provider.MethodBankAccount, ConfirmationToken: "ctoken_2",
		CustomerReference: "kestrel-law",
	}
	waiting := setupIntent("seti_2", "requires_action", map[string]any{
		"payment_method": bankAccount(),
		"next_action": map[string]any{"type": "verify_with_microdeposits", "verify_with_microdeposits": map[string]any{
			"arrival_date": 1765584000, "microdeposit_type": "descriptor_code"}},
	})
	t.Run("saved", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodPost, "/v1/setup_intents", answer(setupIntent("seti_2", "succeeded",
			map[string]any{"payment_method": bankAccount()})))
		got, err := p.SaveMethod(context.Background(), req)
		want := provider.Setup{ID: "seti_2", Status: provider.Succeeded, Customer: "cus_1", CustomerReference: "kestrel-law",
			PaymentMethod: "pm_bank", Bank: testBank}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("SaveMethod = %+v, %v\nwant         %+v", got, err, want)
		}
		wantForm(t, f.last(http.MethodPost, "/v1/setup_intents").form, map[string]string{
			"confirm": "true", "confirmation_token": "ctoken_2", "customer": "cus_1", "usage": "off_session",
			"allowed_payment_method_types[0]":                              "us_bank_account",
			"payment_method_options[us_bank_account][verification_method]": "instant",
		}, []string{"allowed_payment_method_types[1]", "return_url"})
	})
	t.Run("waiting for small deposits", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodPost, "/v1/setup_intents", answer(waiting))
		f.on(http.MethodPost, "/v1/setup_intents/seti_2/cancel", answer(setupIntent("seti_2", "canceled", nil)))
		got, err := p.SaveMethod(context.Background(), req)
		want := provider.Setup{ID: "seti_2", Status: provider.Failed, Customer: "cus_1", CustomerReference: "kestrel-law",
			PaymentMethod: "pm_bank", Bank: testBank, FailureCode: provider.CodeBankNotVerified,
			FailureMessage: "Your bank account could not be verified at once."}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("SaveMethod = %+v, %v\nwant         %+v", got, err, want)
		}
		if f.last(http.MethodPost, "/v1/setup_intents/seti_2/cancel").form == nil {
			t.Fatal("the setup was not called off")
		}
	})
	t.Run("not called off", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodPost, "/v1/setup_intents", answer(waiting))
		f.on(http.MethodPost, "/v1/setup_intents/seti_2/cancel", stripeError(http.StatusServiceUnavailable, "api_error", "",
			"down", nil))
		_, err := p.SaveMethod(context.Background(), req)
		wantErr(t, err, provider.ErrUnavailable)
	})
}

func TestSetup(t *testing.T) {
	p, f := newProvider(t, "")
	f.on(http.MethodGet, "/v1/setup_intents/seti_1", answer(setupIntent("seti_1", "requires_payment_method", map[string]any{
		"last_setup_error": map[string]any{"type": "card_error", "code": "setup_intent_authentication_failure",
			"message": "We are unable to authenticate your payment method."},
	})))
	got, err := p.Setup(context.Background(), "seti_1")
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Setup{ID: "seti_1", Status: provider.Failed, Customer: "cus_1", CustomerReference: "kestrel-law",
		PaymentMethod: "pm_1", Card: visaCard, FailureCode: "setup_intent_authentication_failure",
		FailureMessage: "We are unable to authenticate your payment method."}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Setup = %+v\nwant    %+v", got, want)
	}
	wantForm(t, f.last(http.MethodGet, "/v1/setup_intents/seti_1").form, map[string]string{"expand[0]": "payment_method"}, nil)
	// Completing a saving the customer approved is the same read: Stripe
	// saved it as they approved it.
	if got, err := p.CompleteSetup(context.Background(), "seti_1"); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("CompleteSetup = %+v, %v\nwant    %+v", got, err, want)
	}

	_, err = p.Setup(context.Background(), "seti_9")
	wantErr(t, err, provider.ErrNotFound)

	// A setup given up on, and one the bank is still working on: neither
	// waits for the customer, so neither keeps its client secret.
	for status, want := range map[string]provider.Status{"canceled": provider.Canceled, "processing": provider.Processing} {
		f.on(http.MethodGet, "/v1/setup_intents/seti_2", answer(setupIntent("seti_2", status, nil)))
		if got, err := p.Setup(context.Background(), "seti_2"); err != nil || got.Status != want || got.ClientSecret != "" {
			t.Errorf("Setup when %s = %+v, %v", status, got, err)
		}
	}

	before := f.requests()
	_, err = p.Setup(context.Background(), "seti_1/x")
	wantErr(t, err, provider.ErrNotFound)
	if f.requests() != before {
		t.Fatal("an ID that isn't one was sent")
	}
}

func TestCard(t *testing.T) {
	p, f := newProvider(t, "")
	f.on(http.MethodGet, "/v1/payment_methods/pm_1", answer(visa()))
	f.on(http.MethodGet, "/v1/payment_methods/pm_2", answer(map[string]any{"id": "pm_2", "object": "payment_method", "type": "link"}))

	got, err := p.Card(context.Background(), "pm_1")
	if err != nil || got != *visaCard {
		t.Fatalf("Card = %+v, %v", got, err)
	}
	if got, err := p.Card(context.Background(), "pm_2"); err != nil || got != (provider.Card{Brand: "link"}) {
		t.Fatalf("Card of a link = %+v, %v", got, err)
	}
	_, err = p.Card(context.Background(), "pm_9")
	wantErr(t, err, provider.ErrNotFound)

	before := f.requests()
	_, err = p.Card(context.Background(), "pm_1/x")
	wantErr(t, err, provider.ErrNotFound)
	if f.requests() != before {
		t.Fatal("an ID that isn't one was sent")
	}
}

func TestRemoveMethod(t *testing.T) {
	notAttached := stripeError(http.StatusBadRequest, "invalid_request_error", "",
		"The payment method you provided is not attached to a customer so detachment is impossible.", nil)
	tests := []struct {
		name   string
		detach func(url.Values) (int, any)
		read   func(url.Values) (int, any)
		ok     bool
	}{
		{"saved", answer(map[string]any{"id": "pm_1", "object": "payment_method", "customer": nil}), nil, true},
		{"gone", stripeError(http.StatusNotFound, "invalid_request_error", "resource_missing", "No such PaymentMethod", nil), nil, true},
		{"saved to nobody", notAttached, answer(map[string]any{"id": "pm_1", "object": "payment_method", "customer": nil}), true},
		{"refused for something else", notAttached, answer(visa()), false},
		{"saved to nobody, and gone by the time it is read", notAttached,
			stripeError(http.StatusNotFound, "invalid_request_error", "resource_missing", "No such PaymentMethod", nil), true},
		{"saved to nobody, and Stripe failing on the read", notAttached,
			stripeError(http.StatusInternalServerError, "api_error", "", "down", nil), false},
		{"Stripe failing", stripeError(http.StatusInternalServerError, "api_error", "", "down", nil), nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodPost, "/v1/payment_methods/pm_1/detach", tt.detach)
			if tt.read != nil {
				f.on(http.MethodGet, "/v1/payment_methods/pm_1", tt.read)
			}
			if err := p.RemoveMethod(context.Background(), "pm_1"); (err == nil) != tt.ok {
				t.Fatalf("RemoveCard = %v, want ok %v", err, tt.ok)
			}
		})
	}
	t.Run("not an ID", func(t *testing.T) {
		p, f := newProvider(t, "")
		if err := p.RemoveMethod(context.Background(), "pm_1/x"); err != nil || f.requests() != 0 {
			t.Fatalf("RemoveCard = %v after %d requests", err, f.requests())
		}
	})
}
