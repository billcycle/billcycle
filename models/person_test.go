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

// A person is called by their name, and by nothing at all when the name they
// have is only their address, however either is written.
func TestNamed(t *testing.T) {
	tests := []struct {
		name string
		p    Person
		want string
	}{
		{"a name", Person{Name: "Dana Whitlock", Email: "office@harborpine.example"}, "Dana Whitlock"},
		{"their address", Person{Name: "office@harborpine.example", Email: "office@harborpine.example"}, ""},
		{"their address in another case", Person{Name: "Office@HarborPine.example ", Email: "office@harborpine.example"}, ""},
		{"nothing", Person{Email: "office@harborpine.example"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.Named(); got != tt.want {
				t.Errorf("Named() = %q, want %q", got, tt.want)
			}
		})
	}
}

// A customer knows its people as they are, but for one an account owner
// added, who is what the owner called them, or nothing when that was only
// their address, at that address folded and with no firm, until they come to
// the portal for it, or are made its contact, whom its form names.
func TestKnown(t *testing.T) {
	came := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	priya := Person{ID: 7, Name: "Priya Raman", Email: "Priya@Raman.example", EmailKey: "priya@raman.example",
		Firm: "Raman Counsel"}
	tests := []struct {
		name   string
		at     Membership
		byName bool
		called string
	}{
		{"added by staff", Membership{}, false, "Priya Raman"},
		{"added by staff, and came", Membership{VisitedAt: &came}, false, "Priya Raman"},
		{"added by an owner", Membership{KnownAs: "Our lawyer"}, true, "Our lawyer"},
		{"added by an owner who gave no name", Membership{KnownAs: "priya@raman.example"}, true, ""},
		{"added by an owner, and came", Membership{KnownAs: "Our lawyer", VisitedAt: &came}, false, "Priya Raman"},
		{"added by an owner, and the contact now", Membership{KnownAs: "Our lawyer", Contact: true}, false, "Priya Raman"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Member{Person: priya, Membership: tt.at}.Known()
			email, firm := "Priya@Raman.example", "Raman Counsel"
			if tt.byName {
				email, firm = "priya@raman.example", ""
			}
			if got.ID != 7 || got.Named() != tt.called || got.Email != email || got.Firm != firm ||
				tt.at.KnownByName() != tt.byName {
				t.Errorf("known as %+v, by a name alone %v; want %q <%s> of %q", got, tt.at.KnownByName(), tt.called, email, firm)
			}
		})
	}
}
