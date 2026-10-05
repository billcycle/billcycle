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

	"github.com/billcycle/billcycle/models"
)

// Fees is the processing fees customers paid over a period, in one
// currency, against what the payment providers kept of the payments as
// their own fees: in all, in each month, and each way payments came online;
// and the fees customers pay now, by which the page says what each way
// costs them.
type Fees struct {
	Of
	// Fees are what customers paid on top of their payments, and Kept what
	// the providers kept of them, as By method counts them; NotKnown is how
	// many payments online count for nothing kept, the provider having yet
	// to say what it kept in this currency. Disputes is what the providers
	// kept besides for the payments' disputes, no part of Kept, which the
	// fees on top are set to cover.
	Fees     int64
	Kept     int64
	NotKnown int
	Disputes int64
	// Months are what each month's payments paid in fees and the providers
	// kept of them, by the day each came in, the first month first.
	Months []FeeMonth
	// Ways are the ways payments came online, as By method counts each: the
	// card provider's first, cards before bank accounts, then PayPal's, as
	// drawn, and any other provider's after them by name.
	Ways  []Way
	Terms Terms
}

// FeeMonth is what one month's payments paid in fees and the providers kept
// of them, the month as 2006-01.
type FeeMonth struct {
	Month string
	Fees  int64
	Kept  int64
}

// Terms are the processing fees customers pay now, as Settings › Payments
// sets them: on a card, through CardProvider, the provider this server takes
// cards through; and from a PayPal account, through PayPalProvider, while
// customers are offered PayPal (PayPal). A bank payment costs them nothing.
type Terms struct {
	CardProvider   string
	Card           Fee
	PayPalProvider string
	PayPal         bool
	PayPalFee      Fee
}

// Fee is a processing fee's terms: whether it is charged, the percent of
// what is paid it is, and the fixed part on top, in minor units.
type Fee struct {
	On      bool
	Percent float64
	Fixed   int
}

// waysOnline are the methods a payment comes online by, in the order the
// fees list them.
var waysOnline = []string{models.MethodCard, models.MethodBankAccount, models.MethodPayPal}

// Fees adds up the processing fees over the period named, in currency, as
// the Fees collected tab shows them.
func (s *Service) Fees(ctx context.Context, name, currency string) (Fees, error) {
	of, err := s.of(ctx, name, currency)
	if err != nil {
		return Fees{}, err
	}
	came, err := s.came(ctx, of)
	if err != nil {
		return Fees{}, err
	}
	v := s.settings.Current().Payments
	out := Fees{
		Of: of, Months: make([]FeeMonth, len(of.Period.Months)), Ways: []Way{},
		Terms: Terms{
			CardProvider: s.cards.Name(), Card: Fee{On: v.CardFee, Percent: v.CardFeePercent, Fixed: v.CardFeeFixed},
			PayPalProvider: s.paypal.Name(), PayPal: v.OfferPayPal,
			PayPalFee: Fee{On: v.PayPalFee, Percent: v.PayPalFeePercent, Fixed: v.PayPalFeeFixed},
		},
	}
	for i, m := range of.Period.Months {
		out.Months[i].Month = m
	}
	ways := map[[2]string]*Way{}
	for _, c := range came {
		// A payment staff recorded came through no provider, and costs
		// nobody a fee.
		if c.Provider == "" {
			continue
		}
		w := ways[[2]string{c.Method, c.Provider}]
		if w == nil {
			w = &Way{Method: c.Method, Provider: c.Provider}
			ways[[2]string{c.Method, c.Provider}] = w
		}
		w.count(c, of.Currency)
		if i := inMonth(of.Period.Months, c.CameOn); i >= 0 {
			out.Months[i].Fees += c.Fee
			kept, _ := keptOf(c, of.Currency)
			out.Months[i].Kept += kept
		}
	}
	providers := []string{out.Terms.CardProvider, out.Terms.PayPalProvider}
	rank := func(list []string, name string) int {
		if i := slices.Index(list, name); i >= 0 {
			return i
		}
		return len(list)
	}
	for _, w := range slices.SortedFunc(maps.Values(ways), func(a, b *Way) int {
		return cmp.Or(cmp.Compare(rank(providers, a.Provider), rank(providers, b.Provider)),
			cmp.Compare(a.Provider, b.Provider), cmp.Compare(rank(waysOnline, a.Method), rank(waysOnline, b.Method)),
			cmp.Compare(a.Method, b.Method))
	}) {
		out.Ways = append(out.Ways, *w)
		out.Fees += w.Fees
		out.Kept += w.Kept
		out.NotKnown += w.NotKnown
		out.Disputes += w.Disputes
	}
	return out, nil
}
