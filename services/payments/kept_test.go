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

package payments_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// fee is a provider's fee of n minor units, as a result says it.
func fee(n int64) *int64 { return &n }

// keptIs fails t unless payment p keeps what the provider kept as want says,
// in currency: none at all for nil.
func keptIs(t *testing.T, p models.Payment, want *int64, currency string) {
	t.Helper()
	switch {
	case want == nil && p.ProviderFee != nil:
		t.Errorf("%s keeps %d %s of the provider's, want none", p.Number, *p.ProviderFee, p.ProviderFeeCurrency)
	case want != nil && (p.ProviderFee == nil || *p.ProviderFee != *want):
		t.Errorf("%s keeps %v of the provider's, want %d", p.Number, p.ProviderFee, *want)
	case p.ProviderFeeCurrency != currency:
		t.Errorf("%s keeps the provider's fee in %q, want %q", p.Number, p.ProviderFeeCurrency, currency)
	}
}

// What the provider kept of a payment is kept with it as the provider says
// it as the payment lands, in the currency it kept it in, which is never
// converted: the payment's, another, or the payment's when the provider
// names none. A provider that says nothing of it leaves the payment with
// none, as the development stand-in for cards does, and one that kept
// nothing says so.
func TestWhatTheProviderKept(t *testing.T) {
	tests := []struct {
		name     string
		fee      *int64
		currency string
		want     *int64
		in       string
	}{
		{"in the payment's currency", fee(2868), "usd", fee(2868), "USD"},
		{"in another currency", fee(2650), "eur", fee(2650), "EUR"},
		{"said without its currency", fee(2868), "", fee(2868), "USD"},
		{"nothing kept", fee(0), "usd", fee(0), "USD"},
		{"not said", nil, "", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			by := audit.Contact(harbor)
			_, err := paying(t, w, prov).PayOnline(t.Context(), by, harbor, both(cardApproves, 0))
			_, waiting := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
			back := prov
			back.read = &provider.Result{
				ID: waiting.ProviderPayment, Status: provider.Succeeded, Amount: waiting.Gross(), Currency: "usd",
				Reference: waiting.Reference, ProviderFee: tt.fee, ProviderFeeCurrency: tt.currency,
			}
			out, err := paying(t, w, back).Returned(t.Context(), by, harbor, waiting.Reference)
			if err != nil || out.Payment == nil {
				t.Fatalf("Returned = %+v, %v", out, err)
			}
			keptIs(t, out.Payment.Payment, tt.want, tt.in)
			keptIs(t, w.payment(t, out.Payment.Payment.ID), tt.want, tt.in)
		})
	}
}

// What the provider says it kept of a payment made already, in an event that
// came after the money moved, is kept then; a later word of another fee
// changes nothing, as the provider's fee is what it was when the money moved.
func TestWhatTheProviderKeptSaidLater(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	out, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 0))
	if err != nil || out.Payment == nil {
		t.Fatalf("PayOnline = %+v, %v", out, err)
	}
	p := out.Payment.Payment
	keptIs(t, p, nil, "")

	said := provider.Result{
		ID: p.ProviderPayment, Status: provider.Succeeded, Amount: p.Gross(), Currency: "usd",
		Reference: out.Try.Reference, ProviderFee: fee(2868), ProviderFeeCurrency: "usd",
	}
	back := prov
	back.read = &said
	w.clock = w.clock.Add(time.Hour)
	tell(t, w, back, provider.Event{
		ID: "evt_fee", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: p.ProviderPayment,
	})
	apply(t, paying(t, w, back), 1)
	got := w.payment(t, p.ID)
	keptIs(t, got, fee(2868), "USD")
	if !got.UpdatedAt.Equal(w.clock) || got.Status != models.PaymentSucceeded || got.Fee != p.Fee {
		t.Errorf("the payment is %+v", got)
	}

	other := said
	other.ProviderFee, other.ProviderFeeCurrency = fee(9999), "cad"
	back.read = &other
	tell(t, w, back, provider.Event{
		ID: "evt_fee_again", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: p.ProviderPayment,
	})
	apply(t, paying(t, w, back), 1)
	keptIs(t, w.payment(t, p.ID), fee(2868), "USD")
}

// A bank payment the provider works its fee out for only once the bank has
// answered keeps none while it clears, and keeps it as it clears.
func TestWhatTheProviderKeptOfABankPayment(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	_, res := w.started(t, prov, box, svc, harbor, 233730, sooner)
	made := w.made(t)
	if len(made) != 1 || made[0].Status != models.PaymentPending {
		t.Fatalf("made %+v", made)
	}
	keptIs(t, made[0], nil, "")

	cleared := res
	cleared.Status, cleared.ProviderFee, cleared.ProviderFeeCurrency = provider.Succeeded, fee(500), "usd"
	back := prov
	back.read = &cleared
	tell(t, w, back, provider.Event{
		ID: "evt_cleared", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: res.ID,
	})
	apply(t, paying(t, w, back), 1)
	got := w.payment(t, made[0].ID)
	if got.Status != models.PaymentSucceeded || got.ClearedOn == "" {
		t.Errorf("the payment is %+v, want it cleared", got)
	}
	keptIs(t, got, fee(500), "USD")
}

// Keeping what the provider kept of a payment made already fails as the
// database does, and leaves the payment as it was: the event that said it
// is tried again.
func TestKeepingWhatTheProviderKeptFails(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	out, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardPays, 0))
	if err != nil || out.Payment == nil {
		t.Fatalf("PayOnline = %+v, %v", out, err)
	}
	p := out.Payment.Payment
	back := prov
	back.read = &provider.Result{
		ID: p.ProviderPayment, Status: provider.Succeeded, Amount: p.Gross(), Currency: "usd",
		Reference: out.Try.Reference, ProviderFee: fee(2868), ProviderFeeCurrency: "usd",
	}
	tell(t, w, back, provider.Event{
		ID: "evt_fee", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: p.ProviderPayment,
	})
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "payments"})
	apply(t, paying(t, w, back), 1)
	e := w.eventOf(t, "payment_intent.succeeded")
	if e.Status != models.EventPending || !strings.Contains(e.LastError, "keep what the provider kept") {
		t.Errorf("the event is %s: %q", e.Status, e.LastError)
	}
	keptIs(t, w.payment(t, p.ID), nil, "")
}
