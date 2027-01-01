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
	"testing"
	"time"
)

// A support code works until it is used, ended or past its time, whichever
// comes first.
func TestSupportCodeWorks(t *testing.T) {
	sent := time.Date(2026, 12, 5, 15, 38, 0, 0, time.UTC)
	until := sent.Add(30 * time.Minute)
	tests := []struct {
		name string
		code SupportCode
		at   time.Time
		want bool
	}{
		{"just sent", SupportCode{ExpiresAt: until}, sent, true},
		{"a moment before its time", SupportCode{ExpiresAt: until}, until.Add(-time.Second), true},
		{"at its time", SupportCode{ExpiresAt: until}, until, false},
		{"used", SupportCode{ExpiresAt: until, UsedAt: &sent}, sent, false},
		{"ended", SupportCode{ExpiresAt: until, EndedAt: &sent}, sent, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.code.Works(tt.at); got != tt.want {
				t.Fatalf("Works = %v, want %v", got, tt.want)
			}
		})
	}
}

// A card runs out after the month it expires in; a bank account, and a card
// whose expiry is not known, never do.
func TestCardExpiredBy(t *testing.T) {
	tests := []struct {
		name string
		m    PaymentMethod
		day  string
		want bool
	}{
		{"a later year", PaymentMethod{Kind: MethodCard, ExpMonth: 1, ExpYear: 2027}, "2026-12-13", false},
		{"its own month", PaymentMethod{Kind: MethodCard, ExpMonth: 12, ExpYear: 2026}, "2026-12-31", false},
		{"the month after", PaymentMethod{Kind: MethodCard, ExpMonth: 11, ExpYear: 2026}, "2026-12-01", true},
		{"an earlier year", PaymentMethod{Kind: MethodCard, ExpMonth: 12, ExpYear: 2025}, "2026-01-01", true},
		{"a bank account", PaymentMethod{Kind: MethodBankAccount}, "2026-12-13", false},
		{"no expiry known", PaymentMethod{Kind: MethodCard}, "2026-12-13", false},
		{"not a day", PaymentMethod{Kind: MethodCard, ExpMonth: 1, ExpYear: 2020}, "soon", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.ExpiredBy(tt.day); got != tt.want {
				t.Fatalf("ExpiredBy(%q) = %v, want %v", tt.day, got, tt.want)
			}
		})
	}
}
