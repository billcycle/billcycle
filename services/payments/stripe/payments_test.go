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
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// visa is a fixture card as a payment method, read with what of it is shown.
func visa() map[string]any {
	return map[string]any{
		"id": "pm_1", "object": "payment_method", "type": "card", "customer": "cus_1",
		"card": map[string]any{"brand": "visa", "last4": "4242", "exp_month": 12, "exp_year": 2030},
		"billing_details": map[string]any{
			"name": "Jo Bloggs", "address": map[string]any{"country": "GB", "postal_code": "LS1 1AA"},
		},
	}
}

// visaCard is what visa reads as.
var visaCard = &provider.Card{Brand: "visa", Last4: "4242", ExpMonth: 12, ExpYear: 2030, Name: "Jo Bloggs",
	Country: "GB", PostalCode: "LS1 1AA"}

// intent is a fixture PaymentIntent, with fields of the test's own over the
// usual ones.
func intent(id, status string, fields map[string]any) map[string]any {
	pi := map[string]any{
		"id": id, "object": "payment_intent", "status": status, "amount": 1499, "currency": "usd",
		"customer": "cus_1", "client_secret": id + "_secret_abc", "payment_method": visa(),
		"metadata": map[string]any{"billcycle_payment": "pay_1"},
	}
	for k, v := range fields {
		pi[k] = v
	}
	return pi
}

var charge1 = map[string]any{"id": "ch_1", "object": "charge"}

// kept is charge1 read with its balance transaction, which says Stripe kept
// fee of it, in currency.
func kept(fee int64, currency string) map[string]any {
	return map[string]any{"id": "ch_1", "object": "charge", "balance_transaction": map[string]any{
		"id": "txn_1", "object": "balance_transaction", "amount": 1499, "currency": currency, "fee": fee,
		"net": 1499 - fee, "type": "charge",
	}}
}

// feeOf is a fee as a result says it.
func feeOf(n int64) *int64 { return &n }

// bankAccount is a fixture US bank account as a payment method, with what of
// it is shown.
func bankAccount() map[string]any {
	return map[string]any{
		"id": "pm_bank", "object": "payment_method", "type": "us_bank_account", "customer": "cus_1",
		"us_bank_account": map[string]any{"bank_name": "TEST BANK", "last4": "6789", "routing_number": "110000000",
			"account_holder_type": "company", "account_type": "checking"},
		"billing_details": map[string]any{"name": "Harbor & Pine Dental", "email": "office@harborpine.example"},
	}
}

// testBank is what bankAccount reads as.
var testBank = &provider.Bank{Name: "TEST BANK", Last4: "6789"}

func TestPay(t *testing.T) {
	token := provider.Request{
		Reference: "pay_1", Customer: "cus_1", Amount: 1499, Currency: "USD", Description: "BillCycle Pro, 1 seat",
		ConfirmationToken: "ctoken_1", SaveCard: true, ReturnURL: "https://billing.example.test/pay",
	}
	saved := provider.Request{
		Reference: "pay_1", Customer: "cus_1", Amount: 1499, Currency: "usd", PaymentMethod: "pm_1",
		ReturnURL: "https://billing.example.test/portal/methods",
	}
	autopay := saved
	autopay.OffSession, autopay.ReturnURL = true, ""
	bank := provider.Request{
		Reference: "pay_1", Customer: "cus_1", Amount: 1499, Currency: "USD", Description: "INV-2026-0418",
		Method: provider.MethodBankAccount, ConfirmationToken: "ctoken_1", ReturnURL: "https://billing.example.test/pay",
	}
	savedBank := bank
	savedBank.ConfirmationToken, savedBank.PaymentMethod = "", "pm_bank"
	chargedBank := savedBank
	chargedBank.OffSession, chargedBank.ReturnURL = true, ""

	tests := []struct {
		name   string
		req    provider.Request
		answer func(url.Values) (int, any)
		sent   map[string]string
		absent []string
		want   provider.Result
	}{
		{
			name:   "a card typed in, saved for autopay",
			req:    token,
			answer: answer(intent("pi_1", "succeeded", map[string]any{"latest_charge": charge1})),
			sent: map[string]string{
				"amount": "1499", "currency": "usd", "confirm": "true", "customer": "cus_1",
				"description": "BillCycle Pro, 1 seat", "confirmation_token": "ctoken_1",
				"setup_future_usage": "off_session", "allowed_payment_method_types[0]": "card",
				"metadata[billcycle_payment]": "pay_1", "return_url": "https://billing.example.test/pay",
				"expand[0]": "latest_charge.balance_transaction", "expand[1]": "payment_method",
			},
			// The token carries use_stripe_sdk itself.
			absent: []string{"payment_method", "off_session", "use_stripe_sdk", "allowed_payment_method_types[1]",
				"payment_method_options[us_bank_account][verification_method]"},
			want: provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, ChargeID: "ch_1"},
		},
		{
			name:   "a card, with what Stripe kept of it",
			req:    token,
			answer: answer(intent("pi_1", "succeeded", map[string]any{"latest_charge": kept(73, "usd")})),
			want: provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, ChargeID: "ch_1",
				ProviderFee: feeOf(73), ProviderFeeCurrency: "USD"},
		},
		{
			name:   "a card, Stripe keeping its fee in the currency it pays out in",
			req:    token,
			answer: answer(intent("pi_1", "succeeded", map[string]any{"latest_charge": kept(61, "gbp")})),
			want: provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, ChargeID: "ch_1",
				ProviderFee: feeOf(61), ProviderFeeCurrency: "GBP"},
		},
		{
			name:   "a saved card with the customer there, whose bank asks",
			req:    saved,
			answer: answer(intent("pi_2", "requires_action", nil)),
			sent: map[string]string{
				"payment_method": "pm_1", "use_stripe_sdk": "true", "confirm": "true",
				"return_url": "https://billing.example.test/portal/methods",
			},
			absent: []string{"confirmation_token", "off_session", "setup_future_usage"},
			want: provider.Result{ID: "pi_2", Status: provider.RequiresAction, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", ClientSecret: "pi_2_secret_abc", PaymentMethod: "pm_1", Card: visaCard},
		},
		{
			name:   "an autopay charge",
			req:    autopay,
			answer: answer(intent("pi_3", "succeeded", map[string]any{"latest_charge": charge1})),
			sent:   map[string]string{"payment_method": "pm_1", "off_session": "true", "confirm": "true"},
			absent: []string{"use_stripe_sdk", "return_url", "confirmation_token", "setup_future_usage"},
			want: provider.Result{ID: "pi_3", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, ChargeID: "ch_1"},
		},
		{
			name: "an autopay charge whose bank wants an approval",
			req:  autopay,
			answer: stripeError(http.StatusPaymentRequired, "card_error", "authentication_required",
				"Your card was declined. This transaction requires authentication.", map[string]any{
					"decline_code":   "authentication_required",
					"payment_intent": intent("pi_4", "requires_payment_method", map[string]any{"payment_method": "pm_1"}),
				}),
			want: provider.Result{ID: "pi_4", Status: provider.Failed, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", FailureCode: provider.CodeAuthenticationRequired,
				FailureMessage: "Your card was declined. This transaction requires authentication."},
		},
		{
			name: "declined, the bank saying why",
			req:  token,
			answer: stripeError(http.StatusPaymentRequired, "card_error", "card_declined", "Your card has insufficient funds.",
				map[string]any{"decline_code": "insufficient_funds", "payment_intent": intent("pi_5", "requires_payment_method", nil)}),
			want: provider.Result{ID: "pi_5", Status: provider.Failed, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, FailureCode: "insufficient_funds",
				FailureMessage: "Your card has insufficient funds."},
		},
		{
			name:   "declined before a payment was made",
			req:    token,
			answer: stripeError(http.StatusPaymentRequired, "card_error", "incorrect_cvc", "Your card's security code is incorrect.", nil),
			want: provider.Result{Status: provider.Failed, FailureCode: "incorrect_cvc",
				FailureMessage: "Your card's security code is incorrect."},
		},
		{
			name:   "a bank account the customer just signed in to, clearing",
			req:    bank,
			answer: answer(intent("pi_7", "processing", map[string]any{"payment_method": bankAccount(), "client_secret": nil})),
			sent: map[string]string{
				"amount": "1499", "currency": "usd", "confirm": "true", "confirmation_token": "ctoken_1",
				"allowed_payment_method_types[0]":                              "us_bank_account",
				"payment_method_options[us_bank_account][verification_method]": "instant",
				"return_url": "https://billing.example.test/pay",
			},
			absent: []string{"allowed_payment_method_types[1]", "setup_future_usage", "payment_method", "off_session"},
			want: provider.Result{ID: "pi_7", Status: provider.Processing, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_bank", Bank: testBank},
		},
		{
			name:   "a saved bank account, with the customer there",
			req:    savedBank,
			answer: answer(intent("pi_8", "processing", map[string]any{"payment_method": bankAccount(), "client_secret": nil})),
			sent: map[string]string{
				"payment_method": "pm_bank", "customer": "cus_1", "confirm": "true",
				"allowed_payment_method_types[0]":                              "us_bank_account",
				"payment_method_options[us_bank_account][verification_method]": "instant",
			},
			absent: []string{"confirmation_token", "off_session", "setup_future_usage"},
			want: provider.Result{ID: "pi_8", Status: provider.Processing, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_bank", Bank: testBank},
		},
		{
			name:   "a saved bank account, nobody there",
			req:    chargedBank,
			answer: answer(intent("pi_9", "processing", map[string]any{"payment_method": bankAccount(), "client_secret": nil})),
			sent: map[string]string{
				"payment_method": "pm_bank", "off_session": "true", "allowed_payment_method_types[0]": "us_bank_account",
			},
			absent: []string{"confirmation_token", "use_stripe_sdk", "return_url"},
			want: provider.Result{ID: "pi_9", Status: provider.Processing, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_bank", Bank: testBank},
		},
		{
			name:   "not answered for good",
			req:    token,
			answer: answer(intent("pi_6", "processing", map[string]any{"latest_charge": charge1})),
			want: provider.Result{ID: "pi_6", Status: provider.Processing, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodPost, "/v1/payment_intents", tt.answer)
			got, err := p.Pay(context.Background(), tt.req)
			if err != nil {
				t.Fatalf("Pay: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Pay = %+v\nwant  %+v", got, tt.want)
			}
			sent := f.last(http.MethodPost, "/v1/payment_intents")
			wantForm(t, sent.form, tt.sent, tt.absent)
			if key := sent.header.Get("Idempotency-Key"); key != "payment:pay_1" {
				t.Fatalf("Idempotency-Key = %q", key)
			}
		})
	}
}

func TestPayFailures(t *testing.T) {
	ok := provider.Request{Reference: "pay_1", Customer: "cus_1", Amount: 1499, Currency: "usd", ConfirmationToken: "ctoken_1"}
	tests := []struct {
		name   string
		answer func(url.Values) (int, any)
		want   error
	}{
		{"an unknown token", stripeError(http.StatusBadRequest, "invalid_request_error", "resource_missing",
			"No such confirmationtoken: 'ctoken_1'", map[string]any{"param": "confirmation_token"}), provider.ErrCardDetails},
		{"a token used already", stripeError(http.StatusBadRequest, "invalid_request_error", "token_already_used",
			"This token was used already.", nil), provider.ErrCardDetails},
		{"Stripe failing", stripeError(http.StatusInternalServerError, "api_error", "", "Something went wrong.", nil),
			provider.ErrUnavailable},
		{"rate limited", stripeError(http.StatusTooManyRequests, "invalid_request_error", "rate_limit", "Too many.", nil),
			provider.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodPost, "/v1/payment_intents", tt.answer)
			_, err := p.Pay(context.Background(), ok)
			wantErr(t, err, tt.want)
		})
	}

	// Requests that cannot be right are refused before anything is sent.
	bad := map[string]func(*provider.Request){
		"no reference":            func(r *provider.Request) { r.Reference = "" },
		"no amount":               func(r *provider.Request) { r.Amount = 0 },
		"no currency":             func(r *provider.Request) { r.Currency = "" },
		"a token and a card":      func(r *provider.Request) { r.PaymentMethod = "pm_1" },
		"neither":                 func(r *provider.Request) { r.ConfirmationToken = "" },
		"a token, nobody there":   func(r *provider.Request) { r.OffSession = true },
		"a token that isn't one":  func(r *provider.Request) { r.ConfirmationToken = "ctoken_1&confirm=false" },
		"a customer that isn't":   func(r *provider.Request) { r.Customer = "cus_1/x" },
		"a saved card that isn't": func(r *provider.Request) { r.ConfirmationToken, r.PaymentMethod = "", "pm_1/x" },
		"a saved card that isn't, nobody there": func(r *provider.Request) {
			r.ConfirmationToken, r.PaymentMethod, r.OffSession = "", "pm_1/x", true
		},
		"a method that isn't one": func(r *provider.Request) { r.Method = "paypal" },
		"a bank account to save":  func(r *provider.Request) { r.Method, r.SaveCard = provider.MethodBankAccount, true },
	}
	for name, change := range bad {
		t.Run(name, func(t *testing.T) {
			p, f := newProvider(t, "")
			req := ok
			change(&req)
			if _, err := p.Pay(context.Background(), req); err == nil {
				t.Fatal("Pay took it")
			}
			if f.requests() != 0 {
				t.Fatalf("%d requests sent", f.requests())
			}
		})
	}
	t.Run("a token that isn't one is the card's to type again", func(t *testing.T) {
		p, _ := newProvider(t, "")
		req := ok
		req.ConfirmationToken = "ctoken 1"
		_, err := p.Pay(context.Background(), req)
		wantErr(t, err, provider.ErrCardDetails)
	})
}

// What the bank says is stored, so it is cut to fit, and never inside a
// character, which would leave what is stored not text.
func TestPayDeclineIsCut(t *testing.T) {
	p, f := newProvider(t, "")
	f.on(http.MethodPost, "/v1/payment_intents", stripeError(http.StatusPaymentRequired, "card_error", "card_declined",
		strings.Repeat("a", 254)+"é, and more besides.", nil))
	got, err := p.Pay(context.Background(), provider.Request{
		Reference: "pay_1", Customer: "cus_1", Amount: 1499, Currency: "usd", ConfirmationToken: "ctoken_1",
	})
	if err != nil || got.FailureMessage != strings.Repeat("a", 254) {
		t.Fatalf("Pay = %+v, %v", got, err)
	}
}

// The bank's message is the customer's to read, and what it quotes of them
// is taken out like anything else Stripe says.
func TestPayDeclineIsRedacted(t *testing.T) {
	p, f := newProvider(t, "")
	f.on(http.MethodPost, "/v1/payment_intents", stripeError(http.StatusPaymentRequired, "card_error", "card_declined",
		"Declined for jo@example.com.", nil))
	got, err := p.Pay(context.Background(), provider.Request{
		Reference: "pay_1", Customer: "cus_1", Amount: 1499, Currency: "usd", ConfirmationToken: "ctoken_1",
	})
	if err != nil || strings.Contains(got.FailureMessage, "jo@example.com") || got.FailureMessage == "" {
		t.Fatalf("Pay = %+v, %v", got, err)
	}
}

func TestPayment(t *testing.T) {
	tests := []struct {
		name string
		pi   map[string]any
		want provider.Result
	}{
		{"paid", intent("pi_1", "succeeded", map[string]any{"latest_charge": charge1}),
			provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, ChargeID: "ch_1"}},
		{"paid, with what Stripe kept", intent("pi_1", "succeeded", map[string]any{"latest_charge": kept(73, "usd")}),
			provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, ChargeID: "ch_1",
				ProviderFee: feeOf(73), ProviderFeeCurrency: "USD"}},
		{"paid, what Stripe kept named and not read", intent("pi_1", "succeeded", map[string]any{
			"latest_charge": map[string]any{"id": "ch_1", "object": "charge", "balance_transaction": "txn_1"},
		}), provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
			Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, ChargeID: "ch_1"}},
		{"a bank payment cleared, with what Stripe kept", intent("pi_1", "succeeded", map[string]any{
			"payment_method": bankAccount(), "latest_charge": kept(500, "usd"),
		}), provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
			Reference: "pay_1", PaymentMethod: "pm_bank", Bank: testBank, ChargeID: "ch_1",
			ProviderFee: feeOf(500), ProviderFeeCurrency: "USD"}},
		{"nothing kept", intent("pi_1", "succeeded", map[string]any{"latest_charge": kept(0, "usd")}),
			provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, ChargeID: "ch_1",
				ProviderFee: feeOf(0), ProviderFeeCurrency: "USD"}},
		{"the bank's approval failed", intent("pi_1", "requires_payment_method", map[string]any{
			"last_payment_error": map[string]any{"type": "card_error", "code": "payment_intent_authentication_failure",
				"message": "We are unable to authenticate your payment method."},
		}), provider.Result{ID: "pi_1", Status: provider.Failed, Amount: 1499, Currency: "usd", Customer: "cus_1",
			Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard, FailureCode: "payment_intent_authentication_failure",
			FailureMessage: "We are unable to authenticate your payment method."}},
		{"given up", intent("pi_1", "canceled", nil),
			provider.Result{ID: "pi_1", Status: provider.Canceled, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard}},
		{"waiting to be captured", intent("pi_1", "requires_capture", nil),
			provider.Result{ID: "pi_1", Status: provider.Processing, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_1", Card: visaCard}},
		{"a bank payment clearing", intent("pi_1", "processing", map[string]any{"payment_method": bankAccount()}),
			provider.Result{ID: "pi_1", Status: provider.Processing, Amount: 1499, Currency: "usd", Customer: "cus_1",
				Reference: "pay_1", PaymentMethod: "pm_bank", Bank: testBank}},
		{"its bank account from the charge", intent("pi_1", "succeeded", map[string]any{
			"payment_method": "pm_bank",
			"latest_charge": map[string]any{"id": "ch_1", "object": "charge",
				"payment_method_details": map[string]any{"type": "us_bank_account", "us_bank_account": map[string]any{
					"bank_name": "TEST BANK", "last4": "6789", "routing_number": "110000000"}}},
		}), provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
			Reference: "pay_1", PaymentMethod: "pm_bank", Bank: testBank, ChargeID: "ch_1"}},
		{"returned by the bank, which said why on the charge", intent("pi_1", "requires_payment_method", map[string]any{
			"payment_method": bankAccount(),
			"latest_charge": map[string]any{"id": "ch_1", "object": "charge", "status": "failed",
				"failure_code":    "insufficient_funds",
				"failure_message": "The customer's account has insufficient funds to cover this payment."},
		}), provider.Result{ID: "pi_1", Status: provider.Failed, Amount: 1499, Currency: "usd", Customer: "cus_1",
			Reference: "pay_1", PaymentMethod: "pm_bank", Bank: testBank, FailureCode: "insufficient_funds",
			FailureMessage: "The customer's account has insufficient funds to cover this payment."}},
		{"its card from the charge", intent("pi_1", "succeeded", map[string]any{
			"payment_method": "pm_1",
			"latest_charge": map[string]any{"id": "ch_1", "object": "charge",
				"payment_method_details": map[string]any{"type": "card", "card": map[string]any{
					"brand": "mastercard", "last4": "4444", "exp_month": 1, "exp_year": 2031}},
				"billing_details": map[string]any{"name": "Jo", "address": map[string]any{"country": "US", "postal_code": "10001"}},
			},
		}), provider.Result{ID: "pi_1", Status: provider.Succeeded, Amount: 1499, Currency: "usd", Customer: "cus_1",
			Reference: "pay_1", PaymentMethod: "pm_1", ChargeID: "ch_1",
			Card: &provider.Card{Brand: "mastercard", Last4: "4444", ExpMonth: 1, ExpYear: 2031, Name: "Jo", Country: "US", PostalCode: "10001"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodGet, "/v1/payment_intents/pi_1", answer(tt.pi))
			got, err := p.Payment(context.Background(), "pi_1")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Payment = %+v\nwant      %+v", got, tt.want)
			}
			wantForm(t, f.last(http.MethodGet, "/v1/payment_intents/pi_1").form,
				map[string]string{"expand[0]": "latest_charge.balance_transaction", "expand[1]": "payment_method"}, nil)
			// Completing a payment the customer approved is the same read:
			// Stripe took the money as they approved it.
			if got, err := p.Complete(context.Background(), "pi_1"); err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Complete = %+v, %v\nwant       %+v", got, err, tt.want)
			}
		})
	}
	t.Run("missing", func(t *testing.T) {
		p, _ := newProvider(t, "")
		_, err := p.Payment(context.Background(), "pi_9")
		wantErr(t, err, provider.ErrNotFound)
		_, err = p.Complete(context.Background(), "pi_9")
		wantErr(t, err, provider.ErrNotFound)
	})
}

func TestCancelPayment(t *testing.T) {
	unexpected := func(pi map[string]any) func(url.Values) (int, any) {
		extra := map[string]any{}
		if pi != nil {
			extra["payment_intent"] = pi
		}
		return stripeError(http.StatusBadRequest, "invalid_request_error", "payment_intent_unexpected_state",
			"You cannot cancel this PaymentIntent.", extra)
	}
	tests := []struct {
		name   string
		cancel func(url.Values) (int, any)
		read   func(url.Values) (int, any)
		ok     bool
	}{
		{"waiting", answer(intent("pi_1", "canceled", nil)), nil, true},
		{"cancelled already, as the refusal says", unexpected(intent("pi_1", "canceled", nil)), nil, true},
		{"cancelled already, as a read says", unexpected(nil), answer(intent("pi_1", "canceled", nil)), true},
		{"paid", unexpected(intent("pi_1", "succeeded", nil)), nil, false},
		{"refused, and Stripe failing on the read", unexpected(nil),
			stripeError(http.StatusInternalServerError, "api_error", "", "down", nil), false},
		{"Stripe failing", stripeError(http.StatusInternalServerError, "api_error", "", "down", nil), nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodPost, "/v1/payment_intents/pi_1/cancel", tt.cancel)
			if tt.read != nil {
				f.on(http.MethodGet, "/v1/payment_intents/pi_1", tt.read)
			}
			if err := p.CancelPayment(context.Background(), "pi_1"); (err == nil) != tt.ok {
				t.Fatalf("CancelPayment = %v, want ok %v", err, tt.ok)
			}
		})
	}
	t.Run("not an ID", func(t *testing.T) {
		p, f := newProvider(t, "")
		wantErr(t, p.CancelPayment(context.Background(), "pi_1/x"), provider.ErrNotFound)
		if f.requests() != 0 {
			t.Fatalf("%d requests sent", f.requests())
		}
	})
}

func TestRefund(t *testing.T) {
	refunded := answer(map[string]any{"id": "re_1", "object": "refund", "amount": 1499, "currency": "usd", "status": "succeeded"})
	tests := []struct {
		name   string
		amount int64
		answer func(url.Values) (int, any)
		sent   map[string]string
		absent []string
		want   provider.Refund
		err    error
	}{
		{"all that is left", 0, refunded,
			map[string]string{"payment_intent": "pi_1", "reason": "requested_by_customer", "metadata[billcycle_refund]": "ref_1"},
			[]string{"amount"}, provider.Refund{ID: "re_1", Amount: 1499, Currency: "usd"}, nil},
		{"part of it", 500, answer(map[string]any{"id": "re_2", "object": "refund", "amount": 500, "currency": "usd", "status": "pending"}),
			map[string]string{"payment_intent": "pi_1", "amount": "500"}, nil,
			provider.Refund{ID: "re_2", Amount: 500, Currency: "usd"}, nil},
		{"refunded already", 0, stripeError(http.StatusBadRequest, "invalid_request_error", "charge_already_refunded",
			"Charge ch_1 has already been refunded.", nil), nil, nil, provider.Refund{}, provider.ErrNothingToRefund},
		{"more than is left", 2000, stripeError(http.StatusBadRequest, "invalid_request_error", "",
			"Refund amount ($20.00) is greater than unrefunded amount on charge ($14.99)", map[string]any{"param": "amount"}),
			nil, nil, provider.Refund{}, provider.ErrNothingToRefund},
		{"Stripe failing", 0, stripeError(http.StatusInternalServerError, "api_error", "", "down", nil),
			nil, nil, provider.Refund{}, provider.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodPost, "/v1/refunds", tt.answer)
			got, err := p.Refund(context.Background(), provider.RefundRequest{Reference: "ref_1", PaymentID: "pi_1", Amount: tt.amount})
			if tt.err != nil {
				wantErr(t, err, tt.err)
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("Refund = %+v, %v; want %+v", got, err, tt.want)
			}
			sent := f.last(http.MethodPost, "/v1/refunds")
			wantForm(t, sent.form, tt.sent, tt.absent)
			if key := sent.header.Get("Idempotency-Key"); key != "refund:ref_1" {
				t.Fatalf("Idempotency-Key = %q", key)
			}
		})
	}
	// Requests that cannot be right are refused before anything is sent.
	for name, req := range map[string]provider.RefundRequest{
		"no reference":             {PaymentID: "pi_1"},
		"less than nothing":        {Reference: "ref_1", PaymentID: "pi_1", Amount: -1},
		"a payment that isn't one": {Reference: "ref_1", PaymentID: "pi_1/x"},
	} {
		t.Run(name, func(t *testing.T) {
			p, f := newProvider(t, "")
			if _, err := p.Refund(context.Background(), req); err == nil || f.requests() != 0 {
				t.Fatalf("Refund = %v after %d requests", err, f.requests())
			}
		})
	}
}

// A refund Stripe won't make for a reason it documents, other than there
// being nothing left, is a refusal that says why in a sentence for staff,
// whether Stripe refused the request or took it and could not give the
// money back at once; what Stripe answered stays in the error, for the log.
// A request Stripe can't read stays this service's own mistake.
func TestRefundRefused(t *testing.T) {
	refundOf := func(status, reason string) func(url.Values) (int, any) {
		r := map[string]any{"id": "re_3", "object": "refund", "amount": 1499, "currency": "usd", "status": status}
		if reason != "" {
			r["failure_reason"] = reason
		}
		return answer(r)
	}
	low := "The business's Stripe balance is too low to cover it. Try again once payments have come in, " +
		"or add funds to the balance in Stripe."
	tests := []struct {
		name   string
		answer func(url.Values) (int, any)
		why    string
		logged string
	}{
		{"a payment charged back", stripeError(http.StatusBadRequest, "invalid_request_error", "charge_disputed",
			"Charge ch_1 has been charged back; cannot issue a refund.", nil),
			"The customer disputed it with their bank, and Stripe doesn't refund a disputed payment: " +
				"answer the dispute in Stripe instead.", "charge_disputed"},
		{"a payment disputed", stripeError(http.StatusBadRequest, "invalid_request_error", "refund_disputed_payment",
			"You can't refund a disputed payment.", nil),
			"The customer disputed it with their bank, and Stripe doesn't refund a disputed payment: " +
				"answer the dispute in Stripe instead.", "refund_disputed_payment"},
		{"a balance too low", stripeError(http.StatusBadRequest, "invalid_request_error", "balance_insufficient",
			"Insufficient funds in Stripe account.", nil), low, "balance_insufficient"},
		{"one Stripe can't refund, in its words", stripeError(http.StatusBadRequest, "invalid_request_error",
			"charge_not_refundable", "This charge for billing@kestrel.example is too old to refund.", nil),
			"This charge for [address] is too old to refund.", "charge_not_refundable"},
		{"one Stripe can't refund, without a word", stripeError(http.StatusBadRequest, "invalid_request_error",
			"charge_not_refundable", "", nil), "Stripe says it can't be refunded.", "charge_not_refundable"},
		{"a card gone", refundOf("failed", "expired_or_canceled_card"),
			"The card it was paid with has expired or been cancelled, so the money can't go back to it.",
			"re_3 is failed: expired_or_canceled_card"},
		{"a card lost", refundOf("failed", "lost_or_stolen_card"),
			"The card it was paid with was reported lost or stolen, so the money can't go back to it.",
			"lost_or_stolen_card"},
		{"a refund the balance can't cover", refundOf("failed", "insufficient_funds"), low, "insufficient_funds"},
		{"a refund the bank declined", refundOf("failed", "declined"),
			"The bank the money would go back to turned the refund down.", "declined"},
		{"a refund failed for no reason given", refundOf("failed", "unknown"),
			"Stripe couldn't give the money back, and didn't say why.", "unknown"},
		{"a refund cancelled", refundOf("canceled", ""),
			"Stripe couldn't give the money back, and didn't say why.", "re_3 is canceled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodPost, "/v1/refunds", tt.answer)
			_, err := p.Refund(context.Background(), provider.RefundRequest{Reference: "ref_1", PaymentID: "pi_1"})
			var refused *provider.RefusedError
			if !errors.As(err, &refused) || string(refused.Why) != tt.why {
				t.Fatalf("Refund = %v; want a refusal saying %q", err, tt.why)
			}
			if !strings.Contains(err.Error(), tt.logged) || strings.Contains(err.Error(), "billing@kestrel.example") {
				t.Errorf("the error to log: %v; want it to name %q, and no address", err, tt.logged)
			}
			if errors.Is(err, provider.ErrNothingToRefund) || errors.Is(err, provider.ErrUnavailable) {
				t.Errorf("a refusal read as another answer: %v", err)
			}
		})
	}
	t.Run("a request Stripe can't read", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodPost, "/v1/refunds", stripeError(http.StatusBadRequest, "invalid_request_error",
			"parameter_unknown", "Received unknown parameter: colour", map[string]any{"param": "colour"}))
		_, err := p.Refund(context.Background(), provider.RefundRequest{Reference: "ref_1", PaymentID: "pi_1"})
		var refused *provider.RefusedError
		if err == nil || errors.As(err, &refused) || errors.Is(err, provider.ErrNothingToRefund) {
			t.Fatalf("Refund = %v; want the service's own error", err)
		}
	})
}

func TestCharge(t *testing.T) {
	p, f := newProvider(t, "")
	f.on(http.MethodGet, "/v1/charges/ch_1", answer(map[string]any{
		"id": "ch_1", "object": "charge", "amount": 1499, "amount_refunded": 700, "currency": "usd",
		"disputed": true, "payment_intent": "pi_1",
	}))
	f.on(http.MethodGet, "/v1/refunds", answer(list(
		map[string]any{"id": "re_2", "object": "refund", "amount": 500, "currency": "usd", "status": "succeeded", "created": 200},
		map[string]any{"id": "re_x", "object": "refund", "amount": 999, "currency": "usd", "status": "failed", "created": 150},
		map[string]any{"id": "re_1", "object": "refund", "amount": 200, "currency": "usd", "status": "succeeded", "created": 100},
	)))
	// Its latest dispute is the one that counts, as it stands now; every
	// one is listed, the oldest first, with what Stripe kept for it.
	f.on(http.MethodGet, "/v1/disputes", answer(list(
		map[string]any{"id": "du_1", "object": "dispute", "amount": 1499, "currency": "usd", "status": "won", "created": 100,
			"balance_transactions": []any{
				map[string]any{"id": "txn_1", "object": "balance_transaction", "amount": -1499, "fee": 1500, "currency": "usd"},
				map[string]any{"id": "txn_2", "object": "balance_transaction", "amount": 1499, "fee": 0, "currency": "usd"},
			}},
		map[string]any{"id": "du_2", "object": "dispute", "amount": 799, "currency": "usd", "status": "lost", "created": 300,
			"balance_transactions": []any{
				map[string]any{"id": "txn_3", "object": "balance_transaction", "amount": -799, "fee": 1500, "currency": "usd"},
			}},
		map[string]any{"id": "du_0", "object": "dispute", "amount": 1499, "currency": "usd", "status": "won", "created": 50},
	)))
	got, err := p.Charge(context.Background(), "ch_1")
	if err != nil {
		t.Fatal(err)
	}
	fee := func(n int64) *int64 { return &n }
	lost := provider.Dispute{ID: "du_2", Amount: 799, Currency: "usd", Status: provider.DisputeLost, Fee: fee(1500),
		FeeCurrency: "USD", Moves: 1}
	want := provider.Charge{ID: "ch_1", PaymentID: "pi_1", Amount: 1499, AmountRefunded: 700, Currency: "usd", Disputed: true,
		Refunds: []provider.Refund{{ID: "re_1", Amount: 200, Currency: "usd"}, {ID: "re_2", Amount: 500, Currency: "usd"}},
		Dispute: &lost,
		Disputes: []provider.Dispute{
			{ID: "du_0", Amount: 1499, Currency: "usd", Status: provider.DisputeWon},
			{ID: "du_1", Amount: 1499, Currency: "usd", Status: provider.DisputeWon, Fee: fee(1500), FeeCurrency: "USD",
				Moves: 2},
			lost,
		}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Charge = %+v\nwant     %+v", got, want)
	}
	wantForm(t, f.last(http.MethodGet, "/v1/refunds").form, map[string]string{"charge": "ch_1"}, nil)
	wantForm(t, f.last(http.MethodGet, "/v1/disputes").form, map[string]string{"charge": "ch_1"}, nil)

	// A charge never disputed is read without asking for its disputes, and
	// one Stripe says was disputed and lists none of has none.
	f.on(http.MethodGet, "/v1/charges/ch_2", answer(map[string]any{
		"id": "ch_2", "object": "charge", "amount": 1499, "currency": "usd", "payment_intent": "pi_2",
	}))
	asked := len(f.called(http.MethodGet, "/v1/disputes"))
	if got, err := p.Charge(context.Background(), "ch_2"); err != nil || got.Dispute != nil ||
		len(f.called(http.MethodGet, "/v1/disputes")) != asked {
		t.Fatalf("Charge of one never disputed = %+v, %v", got, err)
	}
	f.on(http.MethodGet, "/v1/disputes", answer(list()))
	if got, err := p.Charge(context.Background(), "ch_1"); err != nil || got.Dispute != nil || !got.Disputed {
		t.Fatalf("Charge of one with no dispute listed = %+v, %v", got, err)
	}

	_, err = p.Charge(context.Background(), "ch_9")
	wantErr(t, err, provider.ErrNotFound)

	// A charge read without its dispute would say nothing of how it ended,
	// so a list that fails fails the read.
	f.on(http.MethodGet, "/v1/disputes", stripeError(http.StatusInternalServerError, "api_error", "", "down", nil))
	_, err = p.Charge(context.Background(), "ch_1")
	wantErr(t, err, provider.ErrUnavailable)

	// A charge read without its refunds would say less was given back than
	// was, so a list that fails fails the read.
	f.on(http.MethodGet, "/v1/refunds", stripeError(http.StatusInternalServerError, "api_error", "", "down", nil))
	_, err = p.Charge(context.Background(), "ch_1")
	wantErr(t, err, provider.ErrUnavailable)

	before := f.requests()
	_, err = p.Charge(context.Background(), "ch_1/x")
	wantErr(t, err, provider.ErrNotFound)
	if f.requests() != before {
		t.Fatal("an ID that isn't one was sent")
	}
}

// What Stripe kept for a dispute is the fees of its balance transactions,
// in their currency, the business's balance's: the fee taken with the money
// withdrawn, less any given back with the money reinstated; nothing for a
// dispute that moved no money; and nothing, with how many there were, for
// transactions in more than one currency, which cannot be added up.
func TestDisputeFee(t *testing.T) {
	tx := func(fee int64, currency string) map[string]any {
		return map[string]any{"object": "balance_transaction", "fee": fee, "currency": currency}
	}
	for _, tt := range []struct {
		name     string
		txs      []any
		fee      int64
		known    bool
		currency string
		moves    int
	}{
		{"no money moved", nil, 0, false, "", 0},
		{"withdrawn", []any{tx(1500, "usd")}, 1500, true, "USD", 1},
		{"reinstated, the fee kept", []any{tx(1500, "usd"), tx(0, "usd")}, 1500, true, "USD", 2},
		{"reinstated, the fee given back", []any{tx(17500, "mxn"), tx(-17500, "mxn")}, 0, true, "MXN", 2},
		{"in two currencies", []any{tx(1500, "usd"), tx(0, "eur")}, 0, false, "", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodGet, "/v1/charges/ch_1", answer(map[string]any{
				"id": "ch_1", "object": "charge", "amount": 1499, "currency": "eur", "disputed": true,
			}))
			f.on(http.MethodGet, "/v1/refunds", answer(list()))
			f.on(http.MethodGet, "/v1/disputes", answer(list(map[string]any{
				"id": "du_1", "object": "dispute", "amount": 1499, "currency": "eur", "status": "lost",
				"balance_transactions": tt.txs,
			})))
			got, err := p.Charge(t.Context(), "ch_1")
			if err != nil || got.Dispute == nil || len(got.Disputes) != 1 {
				t.Fatalf("Charge = %+v, %v", got, err)
			}
			d := got.Disputes[0]
			if (d.Fee != nil) != tt.known || d.Fee != nil && *d.Fee != tt.fee || d.FeeCurrency != tt.currency ||
				d.Moves != tt.moves || !reflect.DeepEqual(*got.Dispute, d) {
				t.Errorf("the dispute = %+v (fee %v); want %d (%v), %q, %d", d, d.Fee, tt.fee, tt.known, tt.currency,
					tt.moves)
			}
		})
	}
}

// Where a dispute at Stripe stands, in BillCycle's words: won; an inquiry
// closed without becoming a chargeback, which took nothing; lost; prevented,
// which ended with a refund of its own; and still being decided, an appeal
// included.
func TestDisputeStatus(t *testing.T) {
	for _, tt := range []struct {
		status string
		want   provider.DisputeStatus
	}{
		{"won", provider.DisputeWon},
		{"warning_closed", provider.DisputeInquiryClosed},
		{"lost", provider.DisputeLost},
		{"prevented", provider.DisputeClosed},
		{"needs_response", provider.DisputeOpen},
		{"under_review", provider.DisputeOpen},
		{"warning_needs_response", provider.DisputeOpen},
		{"warning_under_review", provider.DisputeOpen},
		{"appeal_needs_response", provider.DisputeOpen},
		{"appeal_under_review", provider.DisputeOpen},
	} {
		t.Run(tt.status, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodGet, "/v1/charges/ch_1", answer(map[string]any{
				"id": "ch_1", "object": "charge", "amount": 1499, "currency": "usd", "disputed": true,
			}))
			f.on(http.MethodGet, "/v1/refunds", answer(list()))
			f.on(http.MethodGet, "/v1/disputes", answer(list(
				map[string]any{"id": "du_1", "object": "dispute", "amount": 1499, "currency": "usd", "status": tt.status},
			)))
			got, err := p.Charge(t.Context(), "ch_1")
			if err != nil || got.Dispute == nil || got.Dispute.Status != tt.want {
				t.Errorf("Charge = %+v, %v; want the dispute %s", got, err, tt.want)
			}
		})
	}
}

// A payment by bank whose account would be verified by small deposits, days
// later, is called off as soon as it comes back, whether as it is made or as
// it is read, and answered as failed: BillCycle takes only accounts verified
// at once, and the payment must never go through after it said so.
func TestPayByBankNotVerifiedAtOnce(t *testing.T) {
	waiting := intent("pi_8", "requires_action", map[string]any{
		"payment_method": bankAccount(),
		"next_action": map[string]any{"type": "verify_with_microdeposits", "verify_with_microdeposits": map[string]any{
			"arrival_date": 1765584000, "microdeposit_type": "descriptor_code"}},
	})
	failed := provider.Result{ID: "pi_8", Status: provider.Failed, Amount: 1499, Currency: "usd", Customer: "cus_1",
		Reference: "pay_1", PaymentMethod: "pm_bank", Bank: testBank, FailureCode: provider.CodeBankNotVerified,
		FailureMessage: "Your bank account could not be verified at once."}
	req := provider.Request{
		Reference: "pay_1", Customer: "cus_1", Amount: 1499, Currency: "usd", Method: provider.MethodBankAccount,
		ConfirmationToken: "ctoken_1",
	}
	t.Run("as it is made", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodPost, "/v1/payment_intents", answer(waiting))
		f.on(http.MethodPost, "/v1/payment_intents/pi_8/cancel", answer(intent("pi_8", "canceled", nil)))
		got, err := p.Pay(context.Background(), req)
		if err != nil || !reflect.DeepEqual(got, failed) {
			t.Fatalf("Pay = %+v, %v\nwant  %+v", got, err, failed)
		}
		if n := len(f.called(http.MethodPost, "/v1/payment_intents/pi_8/cancel")); n != 1 {
			t.Fatalf("cancelled %d times", n)
		}
	})
	t.Run("as it is read", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodGet, "/v1/payment_intents/pi_8", answer(waiting))
		f.on(http.MethodPost, "/v1/payment_intents/pi_8/cancel", answer(intent("pi_8", "canceled", nil)))
		got, err := p.Payment(context.Background(), "pi_8")
		if err != nil || !reflect.DeepEqual(got, failed) {
			t.Fatalf("Payment = %+v, %v\nwant      %+v", got, err, failed)
		}
		if n := len(f.called(http.MethodPost, "/v1/payment_intents/pi_8/cancel")); n != 1 {
			t.Fatalf("cancelled %d times", n)
		}
	})
	// Until it is called off it is not answered, so that it is asked about
	// again rather than taken as failed while it could still go through.
	t.Run("not called off", func(t *testing.T) {
		p, f := newProvider(t, "")
		f.on(http.MethodPost, "/v1/payment_intents", answer(waiting))
		f.on(http.MethodGet, "/v1/payment_intents/pi_8", answer(waiting))
		f.on(http.MethodPost, "/v1/payment_intents/pi_8/cancel",
			stripeError(http.StatusInternalServerError, "api_error", "", "Something went wrong.", nil))
		_, err := p.Pay(context.Background(), req)
		wantErr(t, err, provider.ErrUnavailable)
		_, err = p.Payment(context.Background(), "pi_8")
		wantErr(t, err, provider.ErrUnavailable)
	})
}
