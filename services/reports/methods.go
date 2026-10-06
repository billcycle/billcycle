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

package reports

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
)

// Methods is how customers paid over a period, in one currency: what came
// in, as Revenue's Collected counts it; what of it came online, through a
// payment provider, what autopay charged, and what staff recorded; what came
// each way; and what came by card, by the card's brand. Account credit
// applied to an invoice is money that came in before, in the payment it was
// left over from, so it is no way of its own.
type Methods struct {
	Of
	Collected Sum
	Online    int64
	ByStaff   int64
	Autopay   Sum
	// Ways are what came each way, the most first.
	Ways []Way
	// Brands are what came by card with each brand, the most first, "" for
	// a card whose brand the provider did not say.
	Brands []Brand
}

// Way is what came in one way: by a method, through the payment provider
// named, or recorded by staff (""); in how many payments, how many of them
// autopay charged, and the processing fees customers paid on top.
//
// Kept is what the provider kept of them as its own fee, as it said in the
// report's currency, and KeptOf what those payments brought in before the
// fee on top, by which a page says what share the provider kept. NotKnown
// is how many came through the provider without its saying what it kept,
// or saying it in another currency, which cannot be added to this one: each
// counts for nothing kept, as the Payments list counts it.
//
// Disputes is what the provider kept besides for those payments' disputes,
// as it said in the report's currency: kept apart from Kept, as no part of
// what was paid, so that the share the provider kept stays its rate. A
// dispute's fee said in another currency counts for nothing, as a fee kept
// in one does.
type Way struct {
	Method   string
	Provider string
	Payments int
	Amount   int64
	Autopay  int
	Fees     int64
	Kept     int64
	KeptOf   int64
	NotKnown int
	Disputes int64
}

// Brand is what came by card with one brand, and in how many payments.
type Brand struct {
	Brand    string
	Payments int
	Amount   int64
}

// Methods adds up how customers paid over the period named, in currency, as
// the By method tab shows it.
func (s *Service) Methods(ctx context.Context, name, currency string) (Methods, error) {
	of, err := s.of(ctx, name, currency)
	if err != nil {
		return Methods{}, err
	}
	came, err := s.came(ctx, of)
	if err != nil {
		return Methods{}, err
	}
	out := Methods{Of: of, Ways: []Way{}, Brands: []Brand{}}
	ways := map[[2]string]*Way{}
	brands := map[string]*Brand{}
	for _, c := range came {
		out.Collected.add(c.Amount)
		if c.Provider == "" {
			out.ByStaff += c.Amount
		} else {
			out.Online += c.Amount
		}
		if c.Autopay {
			out.Autopay.add(c.Amount)
		}
		w := ways[[2]string{c.Method, c.Provider}]
		if w == nil {
			w = &Way{Method: c.Method, Provider: c.Provider}
			ways[[2]string{c.Method, c.Provider}] = w
		}
		w.count(c, of.Currency)
		if c.Method == models.MethodCard {
			b := brands[c.CardBrand]
			if b == nil {
				b = &Brand{Brand: c.CardBrand}
				brands[c.CardBrand] = b
			}
			b.Payments++
			b.Amount += c.Amount
		}
	}
	for _, w := range slices.SortedFunc(maps.Values(ways), func(a, b *Way) int {
		return cmp.Or(cmp.Compare(b.Amount, a.Amount), cmp.Compare(a.Method, b.Method), cmp.Compare(a.Provider, b.Provider))
	}) {
		out.Ways = append(out.Ways, *w)
	}
	for _, b := range slices.SortedFunc(maps.Values(brands), func(a, b *Brand) int {
		return cmp.Or(cmp.Compare(b.Amount, a.Amount), cmp.Compare(a.Brand, b.Brand))
	}) {
		out.Brands = append(out.Brands, *b)
	}
	return out, nil
}

// came is every payment in of's currency whose money came in over its
// period, as Received counts them.
func (s *Service) came(ctx context.Context, of Of) ([]payments.CameIn, error) {
	all, err := s.payments.CameIn(ctx, of.Period.From, of.Period.To)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(c payments.CameIn) bool { return c.Currency != of.Currency }), nil
}

// count adds c, a payment in currency, to the way it came. The fees of one
// that came through no provider here count for nothing, as By method shows
// none for its way: one staff recorded has none, and one imported from
// another BillCycle carries its provider's for its own page, as Payments'
// figures leave them too.
func (w *Way) count(c payments.CameIn, currency string) {
	w.Payments++
	w.Amount += c.Amount
	if c.Autopay {
		w.Autopay++
	}
	if c.Provider == "" {
		return
	}
	w.Fees += c.Fee
	switch kept, known := keptOf(c, currency); {
	case known:
		w.Kept += kept
		w.KeptOf += c.Amount
	default:
		w.NotKnown++
	}
	w.Disputes += disputesOf(c, currency)
}

// disputesOf is what the provider kept for the disputes of c, a payment in
// currency, where it said so in that currency, and otherwise nothing.
func disputesOf(c payments.CameIn, currency string) int64 {
	if c.DisputeFee == nil || !strings.EqualFold(c.DisputeFeeCurrency, currency) {
		return 0
	}
	return *c.DisputeFee
}

// keptOf is what the provider kept of c, a payment in currency, as its own
// fee, and whether it has said so in that currency.
func keptOf(c payments.CameIn, currency string) (int64, bool) {
	if c.ProviderFee == nil || !strings.EqualFold(c.ProviderFeeCurrency, currency) {
		return 0, false
	}
	return *c.ProviderFee, true
}
