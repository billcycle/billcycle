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

package imports

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
)

// Numbered is what numberPayments gave: how many payments it numbered, and
// the first and last numbers.
type Numbered struct {
	Count int    `json:"count"`
	First string `json:"first,omitempty"`
	Last  string `json:"last,omitempty"`
}

// numberPayments gives each payment the file leaves without a number one,
// as Invoices & quotes writes a payment's, in the order the payments came
// in: by the day each was received, then as the file lists them. Each
// takes the year it was received in. Where counts start again each year, a
// year's numbers go on after the highest the file gives that year; else
// they go on after the highest it gives at all. Only numbers that fit the
// form count, so a number given never equals one the file holds.
func numberPayments(pays []importfile.Payment, in settings.Invoicing) Numbered {
	form, digits := in.PaymentFormat, in.PaymentDigits
	highest := map[int]int64{}
	var unnumbered []int
	for i, p := range pays {
		if p.Number == "" {
			unnumbered = append(unnumbered, i)
			continue
		}
		if year, seq, ok := counters.Fit(form, digits, p.Number); ok {
			if !in.RestartEachYear {
				year = 0
			}
			highest[year] = max(highest[year], seq)
		}
	}
	slices.SortStableFunc(unnumbered, func(a, b int) int {
		return cmp.Or(cmp.Compare(pays[a].ReceivedOn, pays[b].ReceivedOn), cmp.Compare(pays[a].At, pays[b].At))
	})
	var out Numbered
	for _, i := range unnumbered {
		year, _ := strconv.Atoi(pays[i].ReceivedOn[:4])
		count := year
		if !in.RestartEachYear {
			count = 0
		}
		highest[count]++
		pays[i].Number = counters.Format(form, digits, year, highest[count])
		if out.Count == 0 {
			out.First = pays[i].Number
		}
		out.Count, out.Last = out.Count+1, pays[i].Number
	}
	return out
}

// fitting are the numbers among numbers that fit form at digits, lowest
// first by year and place.
func fitting(numbers []string, form string, digits int) []string {
	type fit struct {
		number string
		year   int
		seq    int64
	}
	var fits []fit
	for _, n := range numbers {
		if year, seq, ok := counters.Fit(form, digits, n); ok {
			fits = append(fits, fit{n, year, seq})
		}
	}
	slices.SortFunc(fits, func(a, b fit) int { return cmp.Or(cmp.Compare(a.year, b.year), cmp.Compare(a.seq, b.seq)) })
	out := make([]string, len(fits))
	for i, f := range fits {
		out[i] = f.number
	}
	return out
}
