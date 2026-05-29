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

package documents

import "testing"

// A deposit's line names the quote's title, or its number when it has none,
// and says how much of the quote it is, in English for a language with no
// catalog.
func TestDepositLine(t *testing.T) {
	s := service(t)
	tests := []struct {
		name        string
		lang, title string
		percent     int
		what, says  string
	}{
		{"as the drawing has it", "en", "Wholesale portal", 50,
			"Wholesale portal, deposit", "50% of the one-time total of QUO-2026-0093"},
		{"a quote of no title", "en", "", 25,
			"Deposit on QUO-2026-0093", "25% of the one-time total of QUO-2026-0093"},
		{"a language with no catalog", "xx", "Office move", 10,
			"Office move, deposit", "10% of the one-time total of QUO-2026-0093"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			what, says := s.DepositLine(tt.lang, tt.title, tt.percent, "QUO-2026-0093")
			if what != tt.what || says != tt.says {
				t.Errorf("DepositLine = %q, %q; want %q, %q", what, says, tt.what, tt.says)
			}
		})
	}
}
