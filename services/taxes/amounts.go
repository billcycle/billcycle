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

package taxes

import "github.com/billcycle/billcycle/services/settings"

// Worked is the tax on a document's taxable lines: what they come to before
// tax, and the tax at each rate, in the order of the rates, each a line of
// its own under the subtotal.
type Worked struct {
	Net   int64
	Taxes []int64
}

// How tax is worked out, as Settings › Taxes sets it (settings.Taxes).
type How struct {
	// IncludingTax is prices that include the tax, which is taken out of
	// them; otherwise it is added to them.
	IncludingTax bool
	// PerLine rounds each line's tax to the cent; otherwise it is rounded
	// once, on the taxable total.
	PerLine bool
}

// HowFor is how tax is worked out as Settings › Taxes sets it: prices
// before tax or including it (taxes.tax_prices), rounded on the total or on
// each line (taxes.tax_rounding).
func HowFor(t settings.Taxes) How {
	return How{IncludingTax: t.Prices == "including_tax", PerLine: t.Rounding == "line"}
}

// Amounts works out the tax on taxable lines, each an amount in minor units
// as its price is given, at the rates given (Applied.Rate). A discount is
// a line with a negative amount, which lowers the tax by its share.
//
// Rounding is half away from zero, the way a customer checking the sum by
// hand rounds. Prices including tax are split into their net and the tax at
// all the rates together, and that tax into each rate's share, the last rate
// taking what rounding leaves, so that net and taxes always add up to what
// the customer was quoted.
func Amounts(lines []int64, rates []int, how How) Worked {
	taxes := make([]int64, len(rates))
	if !how.PerLine {
		var sum int64
		for _, amount := range lines {
			sum += amount
		}
		lines = []int64{sum}
	}
	var net int64
	for _, amount := range lines {
		lineNet, lineTaxes := split(amount, rates, how.IncludingTax)
		net += lineNet
		for i, tax := range lineTaxes {
			taxes[i] += tax
		}
	}
	return Worked{Net: net, Taxes: taxes}
}

// split is one amount's net and its tax at each rate.
func split(amount int64, rates []int, including bool) (int64, []int64) {
	taxes := make([]int64, len(rates))
	if !including {
		for i, r := range rates {
			taxes[i] = divRound(amount*int64(r), 100*perPercent)
		}
		return amount, taxes
	}
	var all int64
	for _, r := range rates {
		all += int64(r)
	}
	net := divRound(amount*100*perPercent, 100*perPercent+all)
	left := amount - net
	for i, r := range rates {
		if i == len(rates)-1 {
			taxes[i] = left
			break
		}
		taxes[i] = divRound(net*int64(r), 100*perPercent)
		left -= taxes[i]
	}
	return net, taxes
}

// divRound is n divided by d, which is above zero, rounded half away from
// zero.
func divRound(n, d int64) int64 {
	if n < 0 {
		return -((-n + d/2) / d)
	}
	return (n + d/2) / d
}
