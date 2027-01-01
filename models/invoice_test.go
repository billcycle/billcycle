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

package models

import (
	"fmt"
	"slices"
	"testing"
)

// What can still be paid on an invoice is its balance less what bank
// payments still clearing bring to it, and never less than nothing; a draft,
// a paid invoice and a void one take nothing.
func TestInvoicePayable(t *testing.T) {
	tests := []struct {
		name                  string
		status                string
		total, paid, clearing int64
		want                  int64
	}{
		{"due, nothing clearing", InvoiceDue, 145000, 0, 0, 145000},
		{"due, some paid and some clearing", InvoiceDue, 145000, 50000, 45000, 50000},
		{"due, the rest of it clearing", InvoiceDue, 145000, 50000, 95000, 0},
		{"due, more clearing than it is owed", InvoiceDue, 145000, 100000, 60000, 0},
		{"paid", InvoicePaid, 145000, 145000, 0, 0},
		{"a draft", InvoiceDraft, 145000, 0, 0, 0},
		{"void", InvoiceVoid, 145000, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := Invoice{Status: tt.status, Total: tt.total, AmountPaid: tt.paid, AmountClearing: tt.clearing}
			if got := inv.Payable(); got != tt.want {
				t.Errorf("Payable() = %d, want %d", got, tt.want)
			}
		})
	}
}

// Autopay's next try at an invoice is the day it charges it while it waits,
// and while it is retrying, the first try's day and the days after it that
// the retry days set for the try to come, never the day of the last try. An
// invoice with no try left, one that is not due, and one autopay leaves alone
// have none.
func TestNextAutopayTry(t *testing.T) {
	retries := []int{3, 7, 14}
	tests := []struct {
		name, status, state, on, first, last string
		tries                                int
		retries                              []int
		want                                 string
		ok                                   bool
	}{
		{"waiting for its day", InvoiceDue, AutopayWaiting, "2026-12-08", "", "", 0, retries, "2026-12-08", true},
		{"waiting with no day", InvoiceDue, AutopayWaiting, "", "", "", 0, retries, "", false},
		{"declined once", InvoiceDue, AutopayRetrying, "2026-12-08", "2026-12-08", "2026-12-08", 1, retries,
			"2026-12-11", true},
		{"declined three times", InvoiceDue, AutopayRetrying, "2026-12-08", "2026-12-08", "2026-12-15", 3, retries,
			"2026-12-22", true},
		{"declined four times", InvoiceDue, AutopayRetrying, "2026-12-08", "2026-12-08", "2026-12-22", 4, retries, "",
			false},
		{"retry days cut since", InvoiceDue, AutopayRetrying, "2026-12-08", "2026-12-08", "2026-12-15", 3, []int{3},
			"", false},
		{"tried now since, its day passed", InvoiceDue, AutopayRetrying, "2026-12-08", "2026-12-08", "2026-12-12", 1,
			[]int{2, 7}, "2026-12-13", true},
		{"never tried", InvoiceDue, AutopayRetrying, "2026-12-08", "", "", 0, retries, "", false},
		{"no first day", InvoiceDue, AutopayRetrying, "2026-12-08", "", "", 1, retries, "", false},
		{"no last day", InvoiceDue, AutopayRetrying, "2026-12-08", "2026-12-08", "", 1, retries, "2026-12-11", true},
		{"charged", InvoiceDue, AutopayCharged, "2026-12-08", "2026-12-08", "2026-12-08", 1, retries, "", false},
		{"kept due", InvoiceDue, AutopayKeptDue, "2026-12-08", "2026-12-08", "2026-12-22", 4, retries, "", false},
		{"paid", InvoicePaid, AutopayWaiting, "2026-12-08", "", "", 0, retries, "", false},
		{"not autopay's", InvoiceDue, "", "", "", "", 0, retries, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := Invoice{Status: tt.status, AutopayState: tt.state, AutopayOn: tt.on, AutopayFirstOn: tt.first,
				AutopayLastOn: tt.last, AutopayTries: tt.tries}
			if got, ok := inv.NextAutopayTry(tt.retries); got != tt.want || ok != tt.ok {
				t.Errorf("got %q, %v, want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

// Autopay is still trying an invoice that waits for its day or has tries
// left, and reminders leave those alone, and one marked uncollectible after
// the last try; one kept due, charged, stopped or not autopay's is reminded
// as any other, and nothing but a due invoice is either.
func TestAutopayTryingAndQuiet(t *testing.T) {
	tests := []struct {
		status, state string
		trying, quiet bool
	}{
		{InvoiceDue, AutopayWaiting, true, true},
		{InvoiceDue, AutopayRetrying, true, true},
		{InvoiceDue, AutopayUncollectible, false, true},
		{InvoiceDue, AutopayKeptDue, false, false},
		{InvoiceDue, AutopayCharged, false, false},
		{InvoiceDue, AutopayStopped, false, false},
		{InvoiceDue, "", false, false},
		{InvoicePaid, AutopayWaiting, false, false},
		{InvoiceVoid, AutopayUncollectible, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.status+" "+tt.state, func(t *testing.T) {
			inv := Invoice{Status: tt.status, AutopayState: tt.state}
			if inv.AutopayTrying() != tt.trying || inv.AutopayQuiet() != tt.quiet {
				t.Errorf("trying %v, quiet %v, want %v, %v", inv.AutopayTrying(), inv.AutopayQuiet(), tt.trying, tt.quiet)
			}
		})
	}
}

// The ways to pay an invoice turns off are kept once each, in the order the
// pages list them, and one that is no way to pay is not kept: the same ways
// are always kept as the same words. It takes every other.
func TestTheWaysAnInvoiceTakes(t *testing.T) {
	for _, tt := range []struct {
		name  string
		ways  []string
		kept  string
		takes []string
	}{
		{"every way", nil, "", InvoiceWays},
		{"no card", []string{MethodCard}, "card", []string{MethodPayPal, MethodBankAccount, WayByHand}},
		{"out of order, one twice, one nobody knows", []string{WayByHand, "cash", MethodPayPal, WayByHand},
			"paypal,by_hand", []string{MethodCard, MethodBankAccount}},
		{"none", InvoiceWays, "card,paypal,bank_account,by_hand", []string{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// What was turned off before is not kept beside it.
			inv := Invoice{WaysOff: MethodBankAccount}
			inv.TurnOff(tt.ways)
			takes := slices.DeleteFunc(slices.Clone(InvoiceWays), func(w string) bool { return !inv.Takes(w) })
			if inv.WaysOff != tt.kept || !slices.Equal(takes, tt.takes) {
				t.Errorf("kept %q, takes %v; want %q, %v", inv.WaysOff, takes, tt.kept, tt.takes)
			}
			if off := inv.TurnedOff(); off == nil || len(off)+len(takes) != len(InvoiceWays) {
				t.Errorf("turned off %v beside %v taken", off, takes)
			}
		})
	}
}

// An invoice is for autopay when a subscription's run made it, when staff put
// it on autopay, or when autopay charges or charged it; one made by hand is
// not.
func TestForAutopay(t *testing.T) {
	run := uint64(7)
	tests := []struct {
		name string
		inv  Invoice
		want bool
	}{
		{"made by hand", Invoice{}, false},
		{"a run's", Invoice{SubscriptionID: &run}, true},
		{"put on autopay", Invoice{AutopayAgreed: true}, true},
		{"charged by autopay", Invoice{AutopayState: AutopayCharged}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.inv.ForAutopay(); got != tt.want {
				t.Errorf("ForAutopay() = %v, want %v", got, tt.want)
			}
		})
	}
}

// A document heads with the logo its business was sent with, and with
// BillCycle's when it was sent before the business had its own, or not sent.
func TestHeadedWith(t *testing.T) {
	tests := []struct {
		name string
		as   *SentAs
		want uint64
	}{
		{"not sent", nil, 0},
		{"sent with BillCycle's", &SentAs{}, 0},
		{"sent with its own", &SentAs{Business: SentBusiness{Logo: 12}}, 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.as.HeadedWith(); got != tt.want {
				t.Errorf("HeadedWith() = %d, want %d", got, tt.want)
			}
		})
	}
}

// The daily reminders go to every address the invoice went to but those of
// the customer's people who left themselves out of reminders, however the
// address is written; an address no person has stays, and an invoice whose
// every address left itself out is reminded nowhere.
func TestRemindersTo(t *testing.T) {
	member := func(email string, off bool) Member {
		return Member{Person: Person{Email: email}, Membership: Membership{RemindersOff: off}}
	}
	three := []string{"dana@hp.example", "office@hp.example", "Lee@HP.example"}
	tests := []struct {
		name    string
		sendTo  []string
		members []Member
		want    string
	}{
		{"with nobody", three, nil, "[dana@hp.example office@hp.example Lee@HP.example]"},
		{"everyone in", three, []Member{member("dana@hp.example", false), member("lee@hp.example", false)},
			"[dana@hp.example office@hp.example Lee@HP.example]"},
		{"one left out", three, []Member{member("dana@hp.example", false), member("lee@hp.example", true)},
			"[dana@hp.example office@hp.example]"},
		{"one left out who was not sent it", three, []Member{member("ana@hp.example", true)},
			"[dana@hp.example office@hp.example Lee@HP.example]"},
		{"all of them left out", three, []Member{member("Dana@HP.example", true), member("lee@hp.example", true)},
			"[office@hp.example]"},
		{"nowhere left", []string{"lee@hp.example"}, []Member{member("lee@hp.example", true)}, "[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := Invoice{SendTo: tt.sendTo}
			if got := fmt.Sprint(inv.RemindersTo(tt.members)); got != tt.want {
				t.Errorf("RemindersTo() = %s, want %s", got, tt.want)
			}
		})
	}
}
