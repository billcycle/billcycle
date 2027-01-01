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

package portal

import (
	"slices"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// The table of what each role allows, written out as the customer's People
// page explains it: a row per capability, a column per role, in the order
// account owner, pays invoices, approves quotes, email only. It is written
// here by hand so that a change to the table in roles.go is a change to
// this test too, made on purpose.
var roleGrid = []struct {
	can                       Capability
	owner, pays, quotes, mail bool
}{
	{SeeInvoices, true, true, true, false},
	{Pay, true, true, false, false},
	{PaySaved, true, true, false, false},
	{SeePayments, true, true, false, false},
	{SeeSubscriptions, true, true, false, false},
	{AnswerQuotes, true, false, true, false},
	{ManageMethods, true, false, false, false},
	{ManageAccount, true, false, false, false},
	{OwnSignIn, true, true, true, false},
}

func TestWhatEachRoleAllows(t *testing.T) {
	roles := []string{models.MemberOwner, models.MemberPays, models.MemberQuotes, models.MemberEmail}
	if len(roleGrid) != len(capabilities) {
		t.Fatalf("the grid has %d capabilities, the table %d", len(roleGrid), len(capabilities))
	}
	for i, row := range roleGrid {
		if capabilities[i] != row.can {
			t.Fatalf("capability %d is %q, want %q", i, capabilities[i], row.can)
		}
		for j, allowed := range []bool{row.owner, row.pays, row.quotes, row.mail} {
			role := roles[j]
			t.Run(role+" "+string(row.can), func(t *testing.T) {
				p := &Principal{Member: models.Membership{Role: role}}
				if got := Allows(role, row.can); got != allowed {
					t.Fatalf("Allows = %v, want %v", got, allowed)
				}
				if got := p.Can(row.can); got != allowed {
					t.Fatalf("Can = %v, want %v", got, allowed)
				}
			})
		}
	}
	for j, role := range roles {
		t.Run(role, func(t *testing.T) {
			var want []Capability
			for _, row := range roleGrid {
				if []bool{row.owner, row.pays, row.quotes, row.mail}[j] {
					want = append(want, row.can)
				}
			}
			p := &Principal{Member: models.Membership{Role: role}}
			if got := Capabilities(role); !slices.Equal(got, want) {
				t.Fatalf("Capabilities = %v, want %v", got, want)
			}
			if got := p.Capabilities(); !slices.Equal(got, want) {
				t.Fatalf("the principal's = %v, want %v", got, want)
			}
			if !IsRole(role) {
				t.Fatal("not a role")
			}
			if got := CanSignIn(role); got != (role != models.MemberEmail) {
				t.Fatalf("CanSignIn = %v", got)
			}
		})
	}
	// The list handed out is a copy: a caller that changes it changes nothing
	// of anybody's.
	mine := Capabilities(models.MemberOwner)
	mine[0] = ManageAccount
	if !Allows(models.MemberOwner, SeeInvoices) || Capabilities(models.MemberOwner)[0] != SeeInvoices {
		t.Fatal("changing the list given out changed the table")
	}
}

// What raises somebody is a role that allows anything theirs does not, and
// nothing else: an owner has everything there is, and nobody is raised to
// Email only, or to the role they have.
func TestWhatRaisesARole(t *testing.T) {
	const owner, pays, quotes, mail = models.MemberOwner, models.MemberPays, models.MemberQuotes, models.MemberEmail
	raised := map[string][]string{
		owner: nil, pays: {owner, quotes}, quotes: {owner, pays}, mail: {owner, pays, quotes},
	}
	roles := []string{owner, pays, quotes, mail}
	for _, from := range roles {
		for _, to := range roles {
			if got, want := Raises(from, to), slices.Contains(raised[from], to); got != want {
				t.Errorf("Raises(%s, %s) = %v, want %v", from, to, got, want)
			}
		}
	}
}

// Only the four roles are roles, and anything else allows nothing.
func TestWhatIsNotARole(t *testing.T) {
	for _, role := range []string{"", "admin", "Owner", "bookkeeper"} {
		t.Run(role, func(t *testing.T) {
			if IsRole(role) || CanSignIn(role) || Allows(role, SeeInvoices) || len(Capabilities(role)) != 0 {
				t.Fatal("allowed something")
			}
		})
	}
}

// A refusal says, in the role's own words, what the sign-in allows and what
// it does not, and names both for the page to word in its own language.
func TestARefusalInTheRolesWords(t *testing.T) {
	tests := []struct {
		role string
		can  Capability
		want string
	}{
		{models.MemberPays, ManageMethods, "Your sign-in lets you see and pay invoices, but not change payment methods."},
		{models.MemberPays, AnswerQuotes, "Your sign-in lets you see and pay invoices, but not see or answer quotes."},
		{models.MemberPays, ManageAccount,
			"Your sign-in lets you see and pay invoices, but not change the company's details, its people or its subscriptions."},
		{models.MemberQuotes, Pay,
			"Your sign-in lets you see invoices and quotes, and approve or decline quotes, but not pay invoices."},
		{models.MemberQuotes, SeePayments,
			"Your sign-in lets you see invoices and quotes, and approve or decline quotes, but not see payments and receipts."},
		{models.MemberQuotes, PaySaved,
			"Your sign-in lets you see invoices and quotes, and approve or decline quotes, but not pay with a saved payment method."},
	}
	for _, tt := range tests {
		t.Run(tt.role+" "+string(tt.can), func(t *testing.T) {
			err := Refused(tt.role, tt.can)
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeForbidden || e.Message != tt.want {
				t.Fatalf("Refused = %v, want %q", err, tt.want)
			}
			if e.Details["role"] != tt.role || e.Details["can"] != string(tt.can) {
				t.Fatalf("details %v", e.Details)
			}
		})
	}
	// Every capability has its words, and so does every role that signs in,
	// so that no refusal reads "but not ." to anyone.
	for _, c := range capabilities {
		if refusedWords[c] == "" {
			t.Errorf("no words for %q", c)
		}
	}
	for role := range abilities {
		if CanSignIn(role) && roleAllows[role] == "" {
			t.Errorf("no words for what %q allows", role)
		}
	}
}

// A check made beyond a route's own reads the same table: nothing for what
// the role allows, and the role's refusal for what it does not.
func TestARefusalBeyondTheRoute(t *testing.T) {
	pays := &Principal{Member: models.Membership{Role: models.MemberPays}}
	if err := pays.Refusal(PaySaved); err != nil {
		t.Fatalf("Pays invoices paying with a saved one = %v", err)
	}
	quotes := &Principal{Member: models.Membership{Role: models.MemberQuotes}}
	e, ok := apierr.As(quotes.Refusal(PaySaved))
	if !ok || e.Code != apierr.CodeForbidden || e.Details["can"] != string(PaySaved) ||
		e.Details["role"] != models.MemberQuotes {
		t.Fatalf("Approves quotes paying with a saved one = %v", e)
	}
}
