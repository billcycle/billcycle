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

package exports

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/testsupport"
)

// Each word the CSV files share with the interface is the interface's own,
// under the same key, so that a column the server writes is headed, and a
// status said, as the list's Export says it; a word changed on one side
// fails here until the other follows.
func TestTheWordsAreTheInterfaces(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "content", "locales", "en.ts"))
	if err != nil {
		t.Fatal(err)
	}
	theirs := testsupport.Words(src)
	shared := 0
	for key, words := range english {
		if strings.HasPrefix(key, "exports.") {
			continue
		}
		shared++
		t.Run(key, func(t *testing.T) {
			got, ok := theirs[key]
			if !ok {
				t.Fatalf("the interface has no %s", key)
			}
			if got != words {
				t.Errorf("the interface says %q, the CSV files %q", got, words)
			}
		})
	}
	if shared < 100 {
		t.Errorf("only %d words are shared with the interface", shared)
	}
}

// Words are said with what goes into them, and chosen by a number as the
// interface chooses them; a key without words is said as itself.
func TestSayAndChoose(t *testing.T) {
	for _, tt := range []struct {
		name, got, want string
	}{
		{"words put in", say("payments.recordedBy", "who", "Sam Ortiz"), "Recorded by Sam Ortiz"},
		{"two put in", say("payments.cardEnding", "name", "Visa", "last4", "4242"), "Visa ••4242"},
		{"no words", say("exports.nothing"), "exports.nothing"},
		{"none of three", choose("subscriptions.per.months", 0), "every 0 months"},
		{"one of three", choose("subscriptions.per.months", 1), "a month"},
		{"more of three", choose("subscriptions.per.weeks", 2), "every 2 weeks"},
		{"no choice", choose("subscriptions.per.quarter", 3), "a quarter"},
		{"no words to choose", choose("exports.nothing", 2), "exports.nothing"},
		{"a status", status("invoices.statuses", "partial"), "Part paid"},
		{"a status without words", status("invoices.statuses", "lost"), "lost"},
		{"yes", yes(true), "Yes"},
		{"no", yes(false), "No"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

// Of two forms, as the interface has them, the first is for one and the
// second for any other number; of three, the first is for none.
func TestPick(t *testing.T) {
	for _, tt := range []struct {
		words string
		n     int
		want  string
	}{
		{"{n} item | {n} items", 0, "{n} items"},
		{"{n} item | {n} items", 1, "{n} item"},
		{"{n} item | {n} items", 2, "{n} items"},
		{"none | one | {n}", -1, "none"},
		{"none | one | {n}", 0, "none"},
		{"none | one | {n}", 1, "one"},
		{"none | one | {n}", 7, "{n}"},
		{"always", 7, "always"},
	} {
		if got := pick(tt.words, tt.n); got != tt.want {
			t.Errorf("pick(%q, %d) = %q, want %q", tt.words, tt.n, got, tt.want)
		}
	}
}

// How a payment came is said as the interface says it (usePaymentWords'
// how): a card by its brand and last four, a brand without words by the
// provider's word, a bank account by its bank, a check by its number, and
// another way by what staff wrote.
func TestHow(t *testing.T) {
	for _, tt := range []struct {
		name                              string
		method, reference, card, bank, l4 string
		want                              string
	}{
		{"a card", "card", "", "visa", "", "4242", "Visa ••4242"},
		{"a card's brand alone", "card", "", "amex", "", "", "American Express"},
		{"a brand without words", "card", "", "eftpos_au", "", "0001", "eftpos_au ••0001"},
		{"a card's digits alone", "card", "", "", "", "4242", "Card ••4242"},
		{"a card said by hand", "card", "Visa ending 4242", "", "", "", "Card"},
		{"a bank account", "bank_account", "", "", "Ledyard Bank", "3307", "Ledyard Bank ••3307"},
		{"a bank account's digits", "bank_account", "", "", "", "6789", "Bank account ••6789"},
		{"a bank account's bank", "bank_account", "", "", "Ledyard Bank", "", "Ledyard Bank"},
		{"a bank account unsaid", "bank_account", "", "", "", "", "Bank account"},
		{"a check", "check", "3134", "", "", "", "Check 3134"},
		{"a check said whole", "check", "check no. 3134", "", "", "", "check no. 3134"},
		{"a check unnumbered", "check", "", "", "", "", "Check"},
		{"a transfer", "transfer", "ACH 88213", "", "", "", "Bank transfer"},
		{"another way", "other", "Barter", "", "", "", "Barter"},
		{"another way unsaid", "other", "", "", "", "", "Other"},
		{"PayPal", "paypal", "", "", "", "", "PayPal"},
		{"a way without words", "crypto", "", "", "", "", "crypto"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := how(tt.method, tt.reference, tt.card, tt.bank, tt.l4); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
