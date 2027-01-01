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

package utils_test

import (
	"testing"

	"github.com/billcycle/billcycle/utils"
)

// Each amount is what a browser in American English writes for it, which is
// how the pages write money.
func TestMoney(t *testing.T) {
	tests := []struct {
		minor    int64
		currency string
		want     string
	}{
		{103869, "USD", "$1,038.69"},
		{0, "USD", "$0.00"},
		{5, "USD", "$0.05"},
		{-123450, "USD", "\u2212$1,234.50"},
		{123456789012, "USD", "$1,234,567,890.12"},
		{103869, "CAD", "CA$1,038.69"},
		{103869, "EUR", "€1,038.69"},
		{103869, "CHF", "CHF 1,038.69"},
		{-123450, "SEK", "\u2212SEK 1,234.50"},
		{103869, "JPY", "¥103,869"},
		{-1235, "JPY", "\u2212¥1,235"},
		{999, "JPY", "¥999"},
		{103869, "TWD", "NT$1,038.69"},
		{103869, "KRW", "₩103,869"},
		{103869, "XYZ", "XYZ 1,038.69"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := utils.Money(tt.minor, tt.currency); got != tt.want {
				t.Errorf("Money(%d, %s) = %q, want %q", tt.minor, tt.currency, got, tt.want)
			}
		})
	}
}
