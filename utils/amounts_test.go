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

// An amount is looked for the way each language writes one, so a search that
// reads them has to take every way there is.
func TestAmountTyped(t *testing.T) {
	for _, tc := range []struct {
		text              string
		whole, hundredths int64
	}{
		{"1250", 1250, 0},
		{"0434", 434, 0},
		{"$1,250.00", 1250, 0},
		{"$1,250.5", 1250, 50},
		{"12.50", 12, 50},
		{"12,5", 12, 50},
		{"1.250", 1250, 0},
		{"1,250", 1250, 0},
		{"1.234.567,89 €", 1_234_567, 89},
		{"1 250,00 zł", 1250, 0},
		{"1\u202f250,00\u00a0€", 1250, 0},
		{"CHF 1'250.00", 1250, 0},
		{"1’250.05", 1250, 5},
		{"R$ 1.250,00", 1250, 0},
		{"US$1,250", 1250, 0},
		{"CA$ 1,250", 1250, 0},
		{"eur 300", 300, 0},
		{"300 EUR", 300, 0},
		{"1 250 Ft", 1250, 0},
		{"1.250 kr.", 1250, 0},
		{"￥183,563", 183_563, 0},
		{"１８３，５６３円", 183_563, 0},
		{"￦84,792,500", 84_792_500, 0},
		{"84,792,500원", 84_792_500, 0},
	} {
		whole, hundredths, ok := utils.AmountTyped(tc.text)
		if !ok || whole != tc.whole || hundredths != tc.hundredths {
			t.Errorf("AmountTyped(%q) = %d, %d, %t, want %d, %d", tc.text, whole, hundredths, ok, tc.whole, tc.hundredths)
		}
	}
	for _, text := range []string{
		"", "$", "INV-2026-0001", "INV 434", "Harbor & Pine", "1,25,000", "12.3456", "-50", "1.250 apples",
		"99999999999999999999", "92233720368547758",
	} {
		if whole, hundredths, ok := utils.AmountTyped(text); ok {
			t.Errorf("AmountTyped(%q) = %d, %d, want no amount", text, whole, hundredths)
		}
	}
}
