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
	"slices"
	"testing"

	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
)

func TestNumberPayments(t *testing.T) {
	// pay is a payment received on day, numbered or not, at line at.
	pay := func(at int, number, day string) importfile.Payment {
		return importfile.Payment{At: at, Number: number, ReceivedOn: day}
	}
	restart := settings.Invoicing{PaymentFormat: "PAY-{year}-{number}", PaymentDigits: 4, RestartEachYear: true}
	onAndOn := settings.Invoicing{PaymentFormat: "PAY-{number}", PaymentDigits: 4}
	for _, tc := range []struct {
		name string
		in   settings.Invoicing
		pays []importfile.Payment
		want []string
		got  Numbered
	}{
		{
			name: "each year after the file's highest that year, in the order received",
			in:   restart,
			pays: []importfile.Payment{
				pay(1, "PAY-2025-0388", "2025-10-01"), pay(2, "", "2026-02-03"), pay(3, "PAY-2025-0397", "2025-11-01"),
				pay(4, "", "2025-12-15"), pay(5, "", "2026-01-02"), pay(6, "", "2025-11-20"),
			},
			want: []string{"PAY-2025-0388", "PAY-2026-0002", "PAY-2025-0397", "PAY-2025-0399", "PAY-2026-0001",
				"PAY-2025-0398"},
			got: Numbered{Count: 4, First: "PAY-2025-0398", Last: "PAY-2026-0002"},
		},
		{
			name: "on after the file's highest of any year",
			in:   onAndOn,
			pays: []importfile.Payment{pay(1, "PAY-0388", "2025-10-01"), pay(2, "", "2026-02-03"), pay(3, "", "2025-12-01")},
			want: []string{"PAY-0388", "PAY-0390", "PAY-0389"},
			got:  Numbered{Count: 2, First: "PAY-0389", Last: "PAY-0390"},
		},
		{
			name: "a number that does not fit moves nothing",
			in:   restart,
			pays: []importfile.Payment{pay(1, "R-17", "2026-01-01"), pay(2, "", "2026-02-03")},
			want: []string{"R-17", "PAY-2026-0001"},
			got:  Numbered{Count: 1, First: "PAY-2026-0001", Last: "PAY-2026-0001"},
		},
		{
			name: "the same day, as the file lists them",
			in:   restart,
			pays: []importfile.Payment{pay(1, "", "2026-02-03"), pay(2, "", "2026-02-03")},
			want: []string{"PAY-2026-0001", "PAY-2026-0002"},
			got:  Numbered{Count: 2, First: "PAY-2026-0001", Last: "PAY-2026-0002"},
		},
		{
			name: "every one numbered",
			in:   restart,
			pays: []importfile.Payment{pay(1, "PAY-2026-0001", "2026-02-03")},
			want: []string{"PAY-2026-0001"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := numberPayments(tc.pays, tc.in)
			var numbers []string
			for _, p := range tc.pays {
				numbers = append(numbers, p.Number)
			}
			if !slices.Equal(numbers, tc.want) || got != tc.got {
				t.Errorf("numbered %v, %+v; want %v, %+v", numbers, got, tc.want, tc.got)
			}
		})
	}
}

func TestFirstAndLast(t *testing.T) {
	// numbered are invoices with numbers.
	numbered := func(numbers ...string) []importfile.Invoice {
		var out []importfile.Invoice
		for _, n := range numbers {
			out = append(out, importfile.Invoice{Number: n})
		}
		return out
	}
	for _, tc := range []struct {
		name        string
		invoices    []importfile.Invoice
		first, last string
	}{
		{"those that fit, by year and place", numbered("INV-2026-0100", "2024-001", "INV-2025-0418", "INV-2026-0099",
			""), "INV-2025-0418", "INV-2026-0100"},
		{"in natural order when none fits", numbered("FJORD-2024-10", "FJORD-2026-80", "FJORD-2026-100"),
			"FJORD-2024-10", "FJORD-2026-100"},
		{"each part in turn", numbered("B-2", "A-10", "C-1"), "A-10", "C-1"},
		{"runs of digits by their value, leading zeros and all", numbered("A-010", "A-9", "A-0011"), "A-9",
			"A-0011"},
		{"numbers with no digits, as text", numbered("Spring", "Autumn", "Winter"), "Autumn", "Winter"},
		{"none numbered", numbered(""), "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, last := firstAndLast(tc.invoices, "INV-{year}-{number}", 4)
			if first != tc.first || last != tc.last {
				t.Errorf("first %q, last %q; want %q, %q", first, last, tc.first, tc.last)
			}
		})
	}
}

// Numbers are ordered as a person orders them: runs of digits by their
// value, however many digits or leading zeros they have, anything else as
// text, and a number that runs out first before one that goes on; two
// that read the same, as text.
func TestNaturalOrder(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"FJORD-2026-80", "FJORD-2026-100", -1},
		{"FJORD-2024-10", "FJORD-2026-80", -1},
		{"A-9", "A-010", -1},
		{"A-0011", "A-010", 1},
		{"A-007", "A-7", -1},
		{"A-7", "A-7", 0},
		{"Autumn", "Spring", -1},
		{"spring", "Spring", 1},
		{"A-2", "A-2b", -1},
		{"A-2b", "A-2-1", 1},
		{"2026", "A-1", -1},
		{"N-99999999999999999999", "N-100000000000000000000", -1},
	} {
		t.Run(tc.a+" and "+tc.b, func(t *testing.T) {
			if got := natural(tc.a, tc.b); got != tc.want {
				t.Errorf("natural(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
			if got := natural(tc.b, tc.a); got != -tc.want {
				t.Errorf("natural(%q, %q) = %d, want %d", tc.b, tc.a, got, -tc.want)
			}
		})
	}
}
