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

package devpay_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// The test bank and its accounts, as Stripe's.
const (
	testRouting   = "110000000"
	clears        = "000123456789"
	closed        = "000111111113"
	noAccount     = "000111111116"
	shortOfMoney  = "000222222227"
	notAuthorized = "000333333335"
	thenDisputed  = "000555555559"
)

// payFromBank pays 1499 from account at the test bank, as the development
// bank form would.
func payFromBank(t *testing.T, p *devpay.Provider, account string) provider.Result {
	t.Helper()
	r, err := p.Pay(context.Background(), provider.Request{
		Reference: "pay_1", Customer: customer(t, p), Amount: 1499, Currency: "USD", Description: "INV-2026-0418",
		Method: provider.MethodBankAccount, ConfirmationToken: devpay.BankToken(testRouting, account),
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A payment from a bank account waits, processing, as Stripe's does for days,
// until the development dashboard has its bank answer: it clears, or comes
// back as its account does, with the reason Stripe gives.
func TestPayFromABankAccount(t *testing.T) {
	tests := []struct {
		name, account string
		status        provider.Status
		code, message string
		events        string
	}{
		{"an account that clears", clears, provider.Succeeded, "", "",
			"payment_intent.processing payment_intent.succeeded"},
		{"a closed account", closed, provider.Failed, "account_closed", "The bank account has been closed.",
			"payment_intent.processing payment_intent.payment_failed"},
		{"no such account", noAccount, provider.Failed, "no_account",
			"No bank account could be found with those details.",
			"payment_intent.processing payment_intent.payment_failed"},
		{"short of money", shortOfMoney, provider.Failed, "insufficient_funds",
			"The bank account has insufficient funds to cover this payment.",
			"payment_intent.processing payment_intent.payment_failed"},
		{"debits not allowed", notAuthorized, provider.Failed, "debit_not_authorized",
			"The account's owner told their bank this payment was not authorized.",
			"payment_intent.processing payment_intent.payment_failed"},
		{"disputed once it clears", thenDisputed, provider.Succeeded, "", "",
			"payment_intent.processing payment_intent.succeeded charge.dispute.created"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			p, s, _ := newProvider(t)
			r := payFromBank(t, p, tt.account)
			bank := &provider.Bank{Name: "TEST BANK", Last4: tt.account[len(tt.account)-4:]}
			if r.Status != provider.Processing || r.Card != nil || r.Bank == nil || *r.Bank != *bank ||
				r.ChargeID != "" || r.ClientSecret != "" || r.PaymentMethod != "" || r.FailureCode != "" {
				t.Fatalf("Pay = %+v, want it clearing from %+v", r, bank)
			}
			if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateClear, PaymentID: r.ID}); err != nil {
				t.Fatal(err)
			}
			got, err := p.Payment(ctx, r.ID)
			if err != nil || got.Status != tt.status || got.FailureCode != tt.code || got.FailureMessage != tt.message ||
				got.Bank == nil || *got.Bank != *bank || got.Card != nil {
				t.Fatalf("Payment = %+v, %v; want %s %q %q", got, err, tt.status, tt.code, tt.message)
			}
			if (tt.status == provider.Succeeded) != (got.ChargeID != "") {
				t.Errorf("ChargeID = %q", got.ChargeID)
			}
			if types := strings.Join(s.types(t, p), " "); types != tt.events {
				t.Errorf("events = %s, want %s", types, tt.events)
			}
			// It has been answered for good: the bank does not answer twice.
			err = p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateClear, PaymentID: r.ID})
			if status(err) != http.StatusConflict {
				t.Errorf("clearing it again = %v, want 409", err)
			}
		})
	}
}

// Return has the bank send back a payment from an account that would clear,
// for want of money, so that a return can be seen with any account.
func TestABankPaymentReturned(t *testing.T) {
	ctx := context.Background()
	p, s, _ := newProvider(t)
	r := payFromBank(t, p, clears)
	if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateReturn, PaymentID: r.ID}); err != nil {
		t.Fatal(err)
	}
	got, err := p.Payment(ctx, r.ID)
	if err != nil || got.Status != provider.Failed || got.FailureCode != "insufficient_funds" || got.ChargeID != "" {
		t.Fatalf("Payment = %+v, %v", got, err)
	}
	events := s.events(t, p)
	if last := events[len(events)-1]; last.Type != "payment_intent.payment_failed" || last.PaymentID != r.ID ||
		last.Kind != provider.EventPayment || last.CustomerID == "" {
		t.Errorf("the last event = %+v", last)
	}
	if _, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: r.ID}); !errors.Is(err, provider.ErrNothingToRefund) {
		t.Errorf("refunding a returned payment = %v, want ErrNothingToRefund", err)
	}
}

// The stand-in forgets its payments when the server stops: one BillCycle says
// was clearing is recorded again, from an account whose number it never
// learnt, and cleared or returned as asked.
func TestABankPaymentFromBeforeARestart(t *testing.T) {
	ctx := context.Background()
	for _, kind := range []string{devpay.SimulateClear, devpay.SimulateReturn} {
		t.Run(kind, func(t *testing.T) {
			p, s, _ := newProvider(t)
			err := p.Simulate(ctx, devpay.Simulation{
				Kind: kind, PaymentID: "pi_dev_old", Customer: "cus_dev_old", Currency: "USD", Amount: 22000,
			})
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.Payment(ctx, "pi_dev_old")
			want := provider.Succeeded
			if kind == devpay.SimulateReturn {
				want = provider.Failed
			}
			if err != nil || got.Status != want || got.Amount != 22000 || got.Currency != "usd" ||
				got.Customer != "cus_dev_old" || got.Bank == nil || *got.Bank != (provider.Bank{Name: "TEST BANK"}) {
				t.Fatalf("Payment = %+v, %v", got, err)
			}
			events := s.events(t, p)
			if len(events) != 1 || events[0].PaymentID != "pi_dev_old" || events[0].CustomerID != "cus_dev_old" {
				t.Errorf("events = %+v", events)
			}
		})
	}
}

// A bank account is paid only with one the form just gave, from the test
// bank, and never saved; only a bank payment clearing is cleared.
func TestBankPaymentsRefused(t *testing.T) {
	ctx := context.Background()
	p, _, _ := newProvider(t)
	cus := customer(t, p)
	pay := func(change func(*provider.Request)) error {
		req := provider.Request{
			Reference: "pay_" + t.Name(), Customer: cus, Amount: 1499, Currency: "usd",
			Method: provider.MethodBankAccount, ConfirmationToken: devpay.BankToken(testRouting, clears),
		}
		change(&req)
		_, err := p.Pay(ctx, req)
		return err
	}
	tests := []struct {
		name   string
		change func(*provider.Request)
		want   error
	}{
		{"another bank", func(r *provider.Request) { r.ConfirmationToken = devpay.BankToken("021000021", clears) },
			provider.ErrCardDetails},
		{"an account number too short", func(r *provider.Request) { r.ConfirmationToken = devpay.BankToken(testRouting, "123") },
			provider.ErrCardDetails},
		{"an account number too long", func(r *provider.Request) {
			r.ConfirmationToken = devpay.BankToken(testRouting, strings.Repeat("1", 18))
		}, provider.ErrCardDetails},
		{"an account number that isn't", func(r *provider.Request) {
			r.ConfirmationToken = devpay.BankToken(testRouting, "0001234_6789")
		}, provider.ErrCardDetails},
		{"no account number", func(r *provider.Request) { r.ConfirmationToken = "ctok_dev_bank_" + testRouting },
			provider.ErrCardDetails},
		{"a card's token", func(r *provider.Request) { r.ConfirmationToken = token(visa) }, provider.ErrCardDetails},
		{"a bank's token as a card's", func(r *provider.Request) { r.Method = provider.MethodCard }, provider.ErrCardDetails},
		{"saved for later", func(r *provider.Request) { r.SaveCard = true }, nil},
		{"a saved account", func(r *provider.Request) { r.ConfirmationToken, r.PaymentMethod = "", "pm_dev_bank" }, nil},
		{"no way to pay", func(r *provider.Request) { r.Method = "paypal" }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := pay(tt.change)
			switch {
			case err == nil:
				t.Fatal("Pay took it")
			case tt.want != nil && !errors.Is(err, tt.want):
				t.Errorf("Pay = %v, want %v", err, tt.want)
			case tt.want == nil && errors.Is(err, provider.ErrCardDetails):
				t.Errorf("Pay = %v: BillCycle's mistake, not the customer's to type again", err)
			}
		})
	}

	card := paid(t, p, "pay_card", 1499)
	bank := payFromBank(t, p, clears)
	refusals := []struct {
		name   string
		sim    devpay.Simulation
		status int
	}{
		{"a card payment", devpay.Simulation{Kind: devpay.SimulateClear, PaymentID: card.ID}, http.StatusConflict},
		{"one nobody remembers, with no amount", devpay.Simulation{Kind: devpay.SimulateClear, PaymentID: "pi_dev_old"},
			http.StatusNotFound},
		{"none named", devpay.Simulation{Kind: devpay.SimulateReturn, Amount: 1499}, http.StatusNotFound},
		{"below zero", devpay.Simulation{Kind: devpay.SimulateClear, PaymentID: bank.ID, Amount: -1},
			http.StatusUnprocessableEntity},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			if err := p.Simulate(ctx, tt.sim); status(err) != tt.status {
				t.Errorf("Simulate = %v, want %d", err, tt.status)
			}
		})
	}
}
