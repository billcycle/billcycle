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

package customers_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/settings"
)

// A customer pays the processing fees unless the form waives them, from the
// start or later; a form that says nothing of them leaves them as they are,
// and the trail names the change.
func TestWaivingACustomersProcessingFees(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	if c.FeesOff {
		t.Fatalf("added with nothing said = %+v, want them paying the fees", c)
	}
	in := harbor()
	in.Fees = ptr(false)
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || !got.FeesOff {
		t.Fatalf("waived = %+v, %v", got, err)
	}
	entries := w.entries(t)
	var d struct{ Fields []string }
	if err := json.Unmarshal([]byte(entries[len(entries)-1].Details), &d); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Fields, []string{"fees"}) {
		t.Errorf("fields %q, want fees", d.Fields)
	}
	in.Fees = nil
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || !got.FeesOff {
		t.Fatalf("saved saying nothing of them = %+v, %v; want them waived still", got, err)
	}
	if n := len(w.entries(t)); n != len(entries) {
		t.Errorf("%d entries after saving nothing new, want %d", n, len(entries))
	}
	in.Fees = ptr(true)
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || got.FeesOff {
		t.Fatalf("put back = %+v, %v", got, err)
	}

	out := w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example", Fees: ptr(false)})
	if stored := w.stored(t, out.ID); !stored.FeesOff {
		t.Errorf("added waived = %+v", stored)
	}
}

// The form says the processing fees Settings › Payments adds to a payment
// online, a card's and PayPal's, each while its way is offered and its fee
// is on, and whether any is added, which a customer's page says the waiver
// by.
func TestTheFormSaysTheProcessingFees(t *testing.T) {
	card := settings.Payments{OfferCards: true, CardFee: true, CardFeePercent: 3}
	both := card
	both.OfferPayPal, both.PayPalFee, both.PayPalFeePercent, both.PayPalFeeFixed = true, true, 3.49, 49
	tests := []struct {
		name         string
		pay          settings.Payments
		card, paypal *customers.Fee
	}{
		{"none set", settings.Payments{OfferCards: true, OfferPayPal: true}, nil, nil},
		{"a card's", card, &customers.Fee{Percent: 3}, nil},
		{"a card's and PayPal's", both, &customers.Fee{Percent: 3}, &customers.Fee{Percent: 3.49, Fixed: 49}},
		{"a fixed part alone", settings.Payments{OfferCards: true, CardFee: true, CardFeeFixed: 30},
			&customers.Fee{Fixed: 30}, nil},
		{"cards not offered", settings.Payments{CardFee: true, CardFeePercent: 3, OfferPayPal: true, PayPalFee: true,
			PayPalFeePercent: 3.5}, nil, &customers.Fee{Percent: 3.5}},
		{"PayPal not offered", settings.Payments{OfferCards: true, PayPalFee: true, PayPalFeePercent: 3.5}, nil, nil},
		{"a fee of nothing", settings.Payments{OfferCards: true, CardFee: true}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := oneCurrency()
			st.v.Payments = tt.pay
			w := newWorld(t, st)
			got := w.svc.Choices()
			if !sameFee(got.CardFee, tt.card) || !sameFee(got.PayPalFee, tt.paypal) {
				t.Errorf("fees %+v and %+v, want %+v and %+v", got.CardFee, got.PayPalFee, tt.card, tt.paypal)
			}
			if adds, want := w.svc.AddsProcessingFees(), tt.card != nil || tt.paypal != nil; adds != want {
				t.Errorf("adds processing fees %t, want %t", adds, want)
			}
		})
	}
}

// sameFee reports whether a and b are the same fee, or both none.
func sameFee(a, b *customers.Fee) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
