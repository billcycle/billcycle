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

package taxes_test

import (
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
)

// How tax is worked out follows Settings › Taxes: prices before tax or
// including it, rounded on the total or on each line.
func TestHowFor(t *testing.T) {
	tests := []struct {
		prices, rounding string
		want             taxes.How
	}{
		{"before_tax", "total", taxes.How{}},
		{"including_tax", "total", taxes.How{IncludingTax: true}},
		{"before_tax", "line", taxes.How{PerLine: true}},
		{"including_tax", "line", taxes.How{IncludingTax: true, PerLine: true}},
	}
	for _, tt := range tests {
		t.Run(tt.prices+" "+tt.rounding, func(t *testing.T) {
			if got := taxes.HowFor(settings.Taxes{Prices: tt.prices, Rounding: tt.rounding}); got != tt.want {
				t.Fatalf("HowFor = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// The tax on a document's taxable lines, both ways prices can be given and
// both ways it can be rounded. Prices including tax always split into a net
// and taxes that add back up to them.
func TestAmounts(t *testing.T) {
	tests := []struct {
		name  string
		lines []int64
		rates []int
		how   taxes.How
		want  taxes.Worked
	}{
		{
			name:  "before tax, on the total",
			lines: []int64{1000, 2550}, rates: []int{6000},
			want: taxes.Worked{Net: 3550, Taxes: []int64{213}},
		},
		{
			name:  "a state's rate and a town's, each its own line",
			lines: []int64{10000}, rates: []int{6000, 1000},
			want: taxes.Worked{Net: 10000, Taxes: []int64{600, 100}},
		},
		{
			// Three lines of five cents at 10% are half a cent of tax each:
			// rounded once on the total they come to two cents, rounded on
			// each line to three.
			name:  "rounded once, on the total",
			lines: []int64{5, 5, 5}, rates: []int{10000},
			want: taxes.Worked{Net: 15, Taxes: []int64{2}},
		},
		{
			name:  "rounded on each line",
			lines: []int64{5, 5, 5}, rates: []int{10000}, how: taxes.How{PerLine: true},
			want: taxes.Worked{Net: 15, Taxes: []int64{3}},
		},
		{
			name:  "a discount lowers the tax by its share",
			lines: []int64{1000, -250}, rates: []int{10000},
			want: taxes.Worked{Net: 750, Taxes: []int64{75}},
		},
		{
			name:  "a discount on its own line, rounded on each line",
			lines: []int64{1000, -250}, rates: []int{10000}, how: taxes.How{PerLine: true},
			want: taxes.Worked{Net: 750, Taxes: []int64{75}},
		},
		{
			// Half a cent below zero rounds away from zero, as it does above.
			name:  "a credit rounds away from zero",
			lines: []int64{-5}, rates: []int{10000}, how: taxes.How{PerLine: true},
			want: taxes.Worked{Net: -5, Taxes: []int64{-1}},
		},
		{
			name:  "including tax",
			lines: []int64{10600}, rates: []int{6000}, how: taxes.How{IncludingTax: true},
			want: taxes.Worked{Net: 10000, Taxes: []int64{600}},
		},
		{
			// $10.00 at 7% in all is $9.35 and 65 cents of tax: 56 cents is
			// the state's 6% of $9.35, and the town's takes the 9 left.
			name:  "including two rates, the last taking what rounding leaves",
			lines: []int64{1000}, rates: []int{6000, 1000}, how: taxes.How{IncludingTax: true},
			want: taxes.Worked{Net: 935, Taxes: []int64{56, 9}},
		},
		{
			name:  "including tax, rounded on each line",
			lines: []int64{1060, 530}, rates: []int{6000}, how: taxes.How{IncludingTax: true, PerLine: true},
			want: taxes.Worked{Net: 1500, Taxes: []int64{90}},
		},
		{
			name:  "including a rate of nothing",
			lines: []int64{1000}, rates: []int{0}, how: taxes.How{IncludingTax: true},
			want: taxes.Worked{Net: 1000, Taxes: []int64{0}},
		},
		{
			name:  "no rates",
			lines: []int64{1000}, rates: nil, how: taxes.How{IncludingTax: true},
			want: taxes.Worked{Net: 1000, Taxes: []int64{}},
		},
		{
			name:  "no lines",
			lines: nil, rates: []int{6000}, how: taxes.How{PerLine: true},
			want: taxes.Worked{Net: 0, Taxes: []int64{0}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := taxes.Amounts(tt.lines, tt.rates, tt.how)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Amounts = %+v, want %+v", got, tt.want)
			}
			if tt.how.IncludingTax {
				sum := got.Net
				for _, tax := range got.Taxes {
					sum += tax
				}
				var quoted int64
				for _, l := range tt.lines {
					quoted += l
				}
				if sum != quoted {
					t.Fatalf("net and taxes come to %d, not the %d quoted", sum, quoted)
				}
			}
		})
	}
}
