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
	"testing"
	"time"
)

// A customer's standing in the portal is the latest visit of any of their
// people once one has visited, whatever was sent; until then, the latest
// invitation to any of them; and never before either, nor with nobody.
func TestPortalStanding(t *testing.T) {
	visit := time.Date(2026, 12, 4, 19, 12, 0, 0, time.UTC)
	later := visit.Add(time.Hour)
	invite := time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)
	member := func(visited, invited *time.Time) Member {
		return Member{Membership: Membership{VisitedAt: visited, InvitedAt: invited}}
	}
	tests := []struct {
		name     string
		members  []Member
		standing string
		at       *time.Time
	}{
		{"nobody", nil, PortalNever, nil},
		{"never", []Member{member(nil, nil)}, PortalNever, nil},
		{"invited", []Member{member(nil, &invite)}, PortalInvited, &invite},
		{"visited", []Member{member(&visit, nil)}, PortalVisited, &visit},
		{"visited after an invitation", []Member{member(&visit, &invite)}, PortalVisited, &visit},
		{"one visited, another invited", []Member{member(nil, &later), member(&visit, nil)}, PortalVisited, &visit},
		{"the latest visit", []Member{member(&later, nil), member(&visit, &invite)}, PortalVisited, &later},
		{"the latest invitation", []Member{member(nil, &invite), member(nil, &later), member(nil, nil)}, PortalInvited,
			&later},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			standing, at := PortalStanding(tt.members)
			if standing != tt.standing || at != tt.at {
				t.Errorf("PortalStanding() = %q, %v, want %q, %v", standing, at, tt.standing, tt.at)
			}
		})
	}
}

// An email to the customer's own address reaches their contact, by the name
// the customer's form gives them, however the address is written; one to
// another of the customer's people reaches them by theirs, unless they are
// known by their address alone, or by what an account owner called them; one
// to any other address reaches nobody known by name.
func TestNameAt(t *testing.T) {
	members := []Member{
		{Person: Person{Name: "Ines Duarte", Email: "ines@copperline.example"}, Membership: Membership{Contact: true}},
		{Person: Person{Name: "Rui Costa", Email: "rui@copperline.example"}},
		{Person: Person{Name: "ap@copperline.example", Email: "ap@copperline.example"}},
		{Person: Person{Name: "Priya Raman", Email: "priya@raman.example", EmailKey: "priya@raman.example"},
			Membership: Membership{KnownAs: "Our lawyer"}},
	}
	tests := []struct {
		name, contact, address, want string
	}{
		{"the contact", "Ines Duarte", "ines@copperline.example", "Ines Duarte"},
		{"the contact, written otherwise", "Ines Duarte", "Ines@Copperline.Example", "Ines Duarte"},
		{"a contact with no name", "", "ines@copperline.example", ""},
		{"another of their people", "Ines Duarte", "Rui@Copperline.example", "Rui Costa"},
		{"one known by their address", "Ines Duarte", "ap@copperline.example", ""},
		{"one an owner added", "Ines Duarte", "Priya@Raman.example", "Our lawyer"},
		{"an address nobody has", "Ines Duarte", "accounts@copperline.example", ""},
		{"no address", "Ines Duarte", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Customer{Email: "ines@copperline.example", Contact: tt.contact}
			if got := c.NameAt(tt.address, members); got != tt.want {
				t.Errorf("NameAt(%q) = %q, want %q", tt.address, got, tt.want)
			}
		})
	}
}

// A new quote goes where the customer's invoices go, with the address of
// each of its people whose Quotes switch is on first, in turn, when the
// invoices do not go to it; a switch turned off leaves that person's address
// out, wherever it is, and an address nobody has stays. A receipt goes so by
// the Receipts switches.
func TestQuotesTo(t *testing.T) {
	type person struct {
		email string
		off   bool
	}
	tests := []struct {
		name   string
		sendTo []string
		people []person
		want   string
	}{
		{"with the invoices", []string{"office@hp.example", "Dana@HP.example"}, []person{{"dana@hp.example", false}},
			"[office@hp.example Dana@HP.example]"},
		{"and the contact", []string{"office@hp.example"}, []person{{"dana@hp.example", false}},
			"[dana@hp.example office@hp.example]"},
		{"without the contact", []string{"office@hp.example", "Dana@HP.example"}, []person{{"dana@hp.example", true}},
			"[office@hp.example]"},
		{"without the contact, who has none", []string{"office@hp.example"}, []person{{"dana@hp.example", true}},
			"[office@hp.example]"},
		{"with nobody", []string{"office@hp.example"}, nil, "[office@hp.example]"},
		{"with no address of their own", []string{"office@hp.example"}, []person{{"", false}}, "[office@hp.example]"},
		{"each of their people", []string{"office@hp.example"},
			[]person{{"dana@hp.example", false}, {"lee@hp.example", false}},
			"[dana@hp.example lee@hp.example office@hp.example]"},
		{"each by their own switch", []string{"office@hp.example", "lee@hp.example"},
			[]person{{"dana@hp.example", false}, {"lee@hp.example", true}}, "[dana@hp.example office@hp.example]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Customer{SendTo: tt.sendTo}
			quotes := make([]Member, len(tt.people))
			receipts := make([]Member, len(tt.people))
			for i, p := range tt.people {
				quotes[i] = Member{Person: Person{Email: p.email}, Membership: Membership{QuotesOff: p.off}}
				// A receipt goes as a quote does, by the Receipts switch,
				// which leaves the Quotes switch's addresses as they are.
				receipts[i] = Member{Person: Person{Email: p.email},
					Membership: Membership{ReceiptsOff: p.off, QuotesOff: !p.off}}
			}
			if got := fmt.Sprint(c.QuotesTo(quotes)); got != tt.want {
				t.Errorf("QuotesTo() = %s, want %s", got, tt.want)
			}
			if got := fmt.Sprint(c.ReceiptsTo(receipts)); got != tt.want {
				t.Errorf("ReceiptsTo() = %s, want %s", got, tt.want)
			}
		})
	}
}

// What goes to somebody an account owner added goes to the address as the
// customer has it, not as the business wrote it for another.
func TestWhereOneAnOwnerAddedIsSentThings(t *testing.T) {
	c := Customer{SendTo: []string{"office@hp.example"}}
	priya := Member{Person: Person{Email: "Priya@Raman.example", EmailKey: "priya@raman.example"},
		Membership: Membership{KnownAs: "Our lawyer"}}
	if got := fmt.Sprint(c.ReceiptsTo([]Member{priya})); got != "[priya@raman.example office@hp.example]" {
		t.Errorf("ReceiptsTo() = %s", got)
	}
}

// Autopay charges while it is on, and while it is paused waiting for another
// method, which charges again once one is chosen; never while it is off, nor
// for a customer whose column says nothing it knows.
func TestAutopayCharges(t *testing.T) {
	tests := []struct {
		status string
		want   bool
	}{
		{AutopayOn, true},
		{AutopayPaused, true},
		{AutopayOff, false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			c := Customer{Autopay: tt.status}
			if got := c.AutopayCharges(); got != tt.want {
				t.Errorf("AutopayCharges() = %v, want %v", got, tt.want)
			}
		})
	}
}

// The day Settings fixes for everyone is the day, whatever the customer
// chose; while each chooses, it is theirs, the issue date unless they chose
// the due date.
func TestAutopayDay(t *testing.T) {
	tests := []struct {
		name    string
		chose   string
		fixed   string
		day     string
		isFixed bool
	}{
		{"their issue date", ChargeOnIssued, "", ChargeOnIssued, false},
		{"their due date", ChargeOnDue, "customer", ChargeOnDue, false},
		{"nothing chosen", "", "", ChargeOnIssued, false},
		{"fixed on the issue date", ChargeOnDue, ChargeOnIssued, ChargeOnIssued, true},
		{"fixed on the due date", ChargeOnIssued, ChargeOnDue, ChargeOnDue, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Customer{AutopayChargeOn: tt.chose}
			day, fixed := c.AutopayDay(tt.fixed)
			if day != tt.day || fixed != tt.isFixed {
				t.Errorf("AutopayDay(%q) = %q, %v, want %q, %v", tt.fixed, day, fixed, tt.day, tt.isFixed)
			}
		})
	}
}
