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

package sheet_test

import (
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// A quote as its customer reads it says the card or bank account autopay
// pays the subscription it joins with only while autopay is on, and, once
// approved, each invoice it started by its number, the first address it
// went to and how many more, and the day its monthly part is billed from.
func TestNewTheirQuote(t *testing.T) {
	quoteID := uint64(7)
	number := "INV-2026-0042"
	card := &models.PaymentMethod{Kind: models.MethodCard, CardBrand: "visa", Last4: "4242"}
	joins := func(status string) *subscriptions.One {
		return &subscriptions.One{
			Subscription: models.Subscription{Name: "Website care", Status: models.SubscriptionActive, Monthly: 95000,
				StartsOn: "2026-06-01", QuoteID: &quoteID},
			Charges: &subscriptions.Charges{Status: status, Method: card},
		}
	}
	shown := func(edit func(*quotes.Shown)) *quotes.Shown {
		s := &quotes.Shown{One: quotes.One{Quote: models.Quote{ID: quoteID, Number: "QUO-2026-0090", Version: 2,
			Status: models.QuotePending, ValidUntil: "2027-01-07"}}}
		edit(s)
		return s
	}
	tests := []struct {
		name    string
		shown   *quotes.Shown
		sub     *sheet.TheirSubscription
		started []sheet.TheirInvoice
		from    sheet.BilledFrom
	}{
		{"joining one autopay pays", shown(func(s *quotes.Shown) { s.Joins = joins(models.AutopayOn) }),
			&sheet.TheirSubscription{Name: "Website care", Status: models.SubscriptionActive, Monthly: 95000,
				StartsOn: "2026-06-01", Made: true, Method: &sheet.ChargedMethod{Method: models.MethodCard,
					Brand: "visa", Last4: "4242"}}, []sheet.TheirInvoice{}, sheet.BilledFrom{}},
		{"joining one whose autopay is paused", shown(func(s *quotes.Shown) {
			s.Joins = joins(models.AutopayPaused)
			s.Joins.Subscription.QuoteID = nil
		}), &sheet.TheirSubscription{Name: "Website care", Status: models.SubscriptionActive, Monthly: 95000,
			StartsOn: "2026-06-01"}, []sheet.TheirInvoice{}, sheet.BilledFrom{}},
		{"approved, making one", shown(func(s *quotes.Shown) {
			s.Quote.Status = models.QuoteApproved
			s.Joins = joins(models.AutopayOff)
		}), &sheet.TheirSubscription{Name: "Website care", Status: models.SubscriptionActive, Monthly: 95000,
			StartsOn: "2026-06-01", Made: true}, []sheet.TheirInvoice{}, sheet.BilledFrom{Monthly: "2026-06-01"}},
		{"approved", shown(func(s *quotes.Shown) {
			s.Quote.Status = models.QuoteApproved
			s.Invoices = []models.Invoice{
				{QuotePart: models.QuotePartDeposit, Number: &number, Total: 228474,
					SendTo: []string{"office@harborpine.example", "dana@harborpine.example", "ap@harborpine.example"}},
				{QuotePart: models.QuotePartOneTime, Total: 100},
			}
		}), nil, []sheet.TheirInvoice{
			{Part: models.QuotePartDeposit, Number: number, Total: 228474, To: "office@harborpine.example", Others: 2},
			{Part: models.QuotePartOneTime, Total: 100},
		}, sheet.BilledFrom{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sheet.NewTheirQuote(t.Context(), tt.shown, "2026-12-08", "2026-12-01", logos{})
			if !reflect.DeepEqual(got.Subscription, tt.sub) || !reflect.DeepEqual(got.Started, tt.started) ||
				got.Version != 2 || got.BilledFrom != tt.from {
				t.Errorf("got %+v, %+v and %+v, want %+v, %+v and %+v", got.Subscription, got.Started, got.BilledFrom,
					tt.sub, tt.started, tt.from)
			}
		})
	}
}
