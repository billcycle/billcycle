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

import "testing"

// A receipt shares its payment's number, RCT in place of PAY, and RCT-
// before a number of another form.
func TestPaymentReceipt(t *testing.T) {
	tests := []struct{ number, want string }{
		{"PAY-2026-0415", "RCT-2026-0415"},
		{"PAY0007", "RCT0007"},
		{"P-2026-0415", "RCT-P-2026-0415"},
		{"2026/0415", "RCT-2026/0415"},
	}
	for _, tt := range tests {
		t.Run(tt.number, func(t *testing.T) {
			p := Payment{Number: tt.number}
			if got := p.Receipt(); got != tt.want {
				t.Errorf("Receipt() = %q, want %q", got, tt.want)
			}
		})
	}
}

// A payment's money came in on the day it was received, but a bank
// payment's on the day it cleared.
func TestPaymentCameInOn(t *testing.T) {
	tests := []struct {
		name              string
		received, cleared string
		want              string
	}{
		{"a check", "2026-12-03", "", "2026-12-03"},
		{"a bank payment clearing", "2026-12-08", "", "2026-12-08"},
		{"a bank payment cleared", "2026-12-08", "2026-12-14", "2026-12-14"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Payment{ReceivedOn: tt.received, ClearedOn: tt.cleared}
			if got := p.CameInOn(); got != tt.want {
				t.Errorf("CameInOn() = %q, want %q", got, tt.want)
			}
		})
	}
}

// A try is landed once: when it is paid, declined or called off, or has
// become a payment that clears, and not while it waits to be asked, for the
// bank's approval, or for the provider's answer.
func TestPaymentTrySettled(t *testing.T) {
	payment := uint64(4)
	tests := []struct {
		name    string
		status  string
		payment *uint64
		want    bool
	}{
		{"started", TryStarted, nil, false},
		{"waiting for an approval", TryRequiresAction, nil, false},
		{"processing", TryProcessing, nil, false},
		{"clearing as a payment", TryProcessing, &payment, true},
		{"succeeded", TrySucceeded, &payment, true},
		{"failed", TryFailed, nil, true},
		{"called off", TryCanceled, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			try := PaymentTry{Status: tt.status, PaymentID: tt.payment}
			if got := try.Settled(); got != tt.want {
				t.Errorf("Settled() = %v, want %v", got, tt.want)
			}
		})
	}
}

// What a try and a payment ask of the customer in all is what goes to
// invoices and the fee on top.
func TestGross(t *testing.T) {
	tests := []struct {
		name        string
		amount, fee int64
		want        int64
	}{
		{"no fee", 120000, 0, 120000},
		{"a card fee", 120000, 3600, 123600},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			try := PaymentTry{Amount: tt.amount, Fee: tt.fee}
			if got := try.Gross(); got != tt.want {
				t.Errorf("try's Gross() = %d, want %d", got, tt.want)
			}
			p := Payment{Amount: tt.amount, Fee: tt.fee}
			if got := p.Gross(); got != tt.want {
				t.Errorf("payment's Gross() = %d, want %d", got, tt.want)
			}
		})
	}
}

// A payment's account credit is what went to no invoice of it, less what of
// that is marked to give back.
func TestPaymentCredit(t *testing.T) {
	tests := []struct {
		name                string
		unapplied, giveBack int64
		want                int64
	}{
		{"none left over", 0, 0, 0},
		{"kept as credit", 7500, 0, 7500},
		{"marked to give back", 7500, 7500, 0},
		{"part of it marked", 7500, 2500, 5000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Payment{Unapplied: tt.unapplied, GiveBack: tt.giveBack}
			if got := p.Credit(); got != tt.want {
				t.Errorf("Credit() = %d, want %d", got, tt.want)
			}
		})
	}
}
