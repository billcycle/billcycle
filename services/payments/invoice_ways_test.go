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
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// What an invoice says of paying online names the ways it takes alone, with
// the fees of those, and nothing of a check once that is turned off; with
// every way online turned off it says nothing of paying online, and so how to
// pay by check, whatever was turned off.
func TestHowAnInvoiceSaysItIsPaid(t *testing.T) {
	card, pal, bank := models.MethodCard, models.MethodPayPal, models.MethodBankAccount
	p := withPayPal(t)
	p.rules.v.Payments.CardFeeFixed, p.rules.v.Payments.PayPalFeeFixed = 30, 49
	for _, tt := range []struct {
		name string
		off  []string
		want *models.SentPaying
	}{
		{"every way", nil, &models.SentPaying{
			Methods: []string{card, pal, bank}, FeeRate: 3000, FeeFixed: 30, PayPalFeeRate: 3500, PayPalFeeFixed: 49,
		}},
		{"no card", []string{card}, &models.SentPaying{
			Methods: []string{pal, bank}, PayPalFeeRate: 3500, PayPalFeeFixed: 49,
		}},
		{"a card alone", []string{models.WayByHand, bank, pal}, &models.SentPaying{
			Methods: []string{card}, FeeRate: 3000, FeeFixed: 30, OnlineOnly: true,
		}},
		{"a bank account or a check", []string{card, pal}, &models.SentPaying{Methods: []string{bank}}},
		{"a check alone", []string{card, pal, bank}, nil},
		{"nothing at all", models.InvoiceWays, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inv := models.Invoice{Currency: "USD"}
			inv.TurnOff(tt.off)
			if tt.want != nil {
				tt.want.Site = p.svc.Paying("USD").Site
			}
			if got := p.svc.PayingOn(inv, p.harbor); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("says %+v, want %+v", got, tt.want)
			}
		})
	}
	p.rules.v.Payments = settings.Payments{}
	if got := p.svc.PayingOn(models.Invoice{Currency: "USD"}, p.harbor); got != nil {
		t.Errorf("with nothing offered, says %+v", got)
	}
}
