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

// A contact's standing in the portal is their visit once they have made one,
// whatever they were sent; until then, the latest invitation; and never
// before either.
func TestPortalStanding(t *testing.T) {
	visit := time.Date(2026, 12, 4, 19, 12, 0, 0, time.UTC)
	invite := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		c        Customer
		standing string
		at       *time.Time
	}{
		{"never", Customer{}, PortalNever, nil},
		{"invited", Customer{PortalInvitedAt: &invite}, PortalInvited, &invite},
		{"visited", Customer{PortalVisitedAt: &visit}, PortalVisited, &visit},
		{"visited after an invitation", Customer{PortalVisitedAt: &visit, PortalInvitedAt: &invite}, PortalVisited, &visit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			standing, at := tt.c.PortalStanding()
			if standing != tt.standing || at != tt.at {
				t.Errorf("PortalStanding() = %q, %v, want %q, %v", standing, at, tt.standing, tt.at)
			}
		})
	}
}

// An email to the customer's own address reaches their contact, by name,
// however the address is written; one to any other address reaches nobody
// known by name.
func TestNameAt(t *testing.T) {
	c := Customer{Email: "ines@copperline.example", Contact: "Ines Duarte"}
	tests := []struct {
		address, want string
	}{
		{"ines@copperline.example", "Ines Duarte"},
		{"Ines@Copperline.Example", "Ines Duarte"},
		{"accounts@copperline.example", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			if got := c.NameAt(tt.address); got != tt.want {
				t.Errorf("NameAt(%q) = %q, want %q", tt.address, got, tt.want)
			}
		})
	}
}
