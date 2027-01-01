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

package customers_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/testsupport"
)

// billings fails the test unless err refuses what takes a role that gives
// sign-ins, under field, saying says.
func billings(t *testing.T, err error, field, says string) {
	t.Helper()
	var ae *apierr.Error
	if !errors.As(err, &ae) || ae.Code != apierr.CodeForbidden || ae.Details["field"] != field || ae.Message != says {
		t.Fatalf("= %v, want %q under %s", err, says, field)
	}
}

// Adding somebody who signs in to the portal takes a role that gives
// sign-ins; somebody who only gets copies is added by whoever changes
// customers. One refused is not added, and is sent nothing.
func TestWhoAddsSomebodyWhoSignsIn(t *testing.T) {
	for _, role := range []string{models.MemberOwner, models.MemberPays, models.MemberQuotes, models.MemberEmail} {
		t.Run(role, func(t *testing.T) {
			inv := &inviter{}
			w, hp, _ := peopleWorld(t, inv)
			in := jamie()
			in.Role = role
			before := w.snapshot(t)
			_, err := w.svc.AddPerson(t.Context(), pat, hp.Slug, in)
			if role == models.MemberEmail {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			billings(t, err, "role", "Only Admins and Billing can give somebody a sign-in to the portal.")
			if w.snapshot(t) != before || len(inv.got) != 0 {
				t.Fatalf("a refused person changed something, or was invited: %v", inv.got)
			}
			if _, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, in); err != nil || len(inv.got) != 1 {
				t.Fatalf("by an Admin: %v, inviting %v", err, inv.got)
			}
		})
	}
}

// Letting somebody do more in the portal than they do takes a role that
// gives sign-ins, from Email only up. Whoever changes customers may let them
// do less, and changes the rest of what is there about them.
func TestWhoLetsSomebodyDoMore(t *testing.T) {
	roles := []string{models.MemberOwner, models.MemberPays, models.MemberQuotes, models.MemberEmail}
	// theirs are the roles whoever changes customers may give somebody with
	// each.
	theirs := map[string][]string{
		models.MemberOwner:  roles,
		models.MemberPays:   {models.MemberPays, models.MemberEmail},
		models.MemberQuotes: {models.MemberQuotes, models.MemberEmail},
		models.MemberEmail:  {models.MemberEmail},
	}
	for _, from := range roles {
		w, hp, _ := peopleWorld(t, &inviter{})
		in := jamie()
		in.Role = from
		added, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, in)
		if err != nil {
			t.Fatal(err)
		}
		for _, to := range roles {
			t.Run(from+" to "+to, func(t *testing.T) {
				in := in
				in.Role, in.Title, in.Quotes = to, "Now "+to, !in.Quotes
				before := w.snapshot(t)
				got, err := w.svc.ChangePerson(t.Context(), pat, hp.Slug, added.Person.ID, in)
				if !slices.Contains(theirs[from], to) {
					billings(t, err, "role", "Only Admins and Billing can let Jamie Cole do more in the portal than now.")
					if w.snapshot(t) != before {
						t.Fatal("a refused change changed something")
					}
					got, err = w.svc.ChangePerson(t.Context(), admin, hp.Slug, added.Person.ID, in)
				}
				if err != nil || got.Membership.Role != to || got.Membership.Title != "Now "+to {
					t.Fatalf("= %+v, %v, want them to be %s", got, err, to)
				}
				in.Role = from
				if _, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, added.Person.ID, in); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// Whoever has the contact's address is an account owner, so it is changed
// by a role that gives sign-ins once there is something for them to own: the
// contact has signed in for the customer, an invoice or a quote has been sent
// to it, or it has saved a way to pay. Until then whoever changes customers
// puts right an address mistyped as the customer was added. The rest of the
// form is theirs throughout, and so is how the address is written.
func TestWhoChangesTheContactsEmail(t *testing.T) {
	invoice := func(t *testing.T, w *world, id uint64, number *string) {
		t.Helper()
		row := models.Invoice{CustomerID: id, Status: models.InvoiceDraft, Number: number, SendTo: []string{},
			CreatedAt: now, UpdatedAt: now}
		if number != nil {
			row.Status = models.InvoiceDue
		}
		if err := w.db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	quote := func(t *testing.T, w *world, id uint64, status string) {
		t.Helper()
		if err := w.db.Create(&models.Quote{CustomerID: id, Number: "Q-1041", Status: status, SendTo: []string{},
			CreatedAt: now, UpdatedAt: now}).Error; err != nil {
			t.Fatal(err)
		}
	}
	card := func(t *testing.T, w *world, id uint64) {
		t.Helper()
		if err := w.db.Create(&models.PaymentMethod{CustomerID: id, Provider: "stripe", ProviderMethod: "pm_1",
			Kind: models.MethodCard, CreatedAt: now}).Error; err != nil {
			t.Fatal(err)
		}
	}
	// visits marks the person with email as having come to the portal for
	// the customer with id.
	visits := func(t *testing.T, w *world, id uint64, email string) {
		t.Helper()
		p, err := people.Find(t.Context(), w.db, email)
		if err != nil || p == nil {
			t.Fatalf("Find(%s) = %v, %v", email, p, err)
		}
		if err := w.db.Model(&models.Membership{}).Where("customer_id = ? AND person_id = ?", id, p.ID).
			Update("visited_at", now).Error; err != nil {
			t.Fatal(err)
		}
	}
	number := "1041"
	tests := []struct {
		name string
		do   func(t *testing.T, w *world, hp, kestrel *models.Customer)
		held bool
	}{
		{"a customer just added", func(*testing.T, *world, *models.Customer, *models.Customer) {}, false},
		{"the contact has signed in", func(t *testing.T, w *world, hp, _ *models.Customer) {
			visits(t, w, hp.ID, "office@harborpine.example")
		}, true},
		{"somebody else there has signed in", func(t *testing.T, w *world, hp, _ *models.Customer) {
			visits(t, w, hp.ID, "jamie.cole@bookkeeping.example")
		}, false},
		{"the contact of another customer has signed in", func(t *testing.T, w *world, _, kestrel *models.Customer) {
			visits(t, w, kestrel.ID, "billing@kestrel.example")
		}, false},
		{"an invoice is written", func(t *testing.T, w *world, hp, _ *models.Customer) {
			invoice(t, w, hp.ID, nil)
		}, false},
		{"an invoice is sent", func(t *testing.T, w *world, hp, _ *models.Customer) {
			invoice(t, w, hp.ID, &number)
		}, true},
		{"another customer's invoice is sent", func(t *testing.T, w *world, _, kestrel *models.Customer) {
			invoice(t, w, kestrel.ID, &number)
		}, false},
		{"a quote is written", func(t *testing.T, w *world, hp, _ *models.Customer) {
			quote(t, w, hp.ID, models.QuoteDraft)
		}, false},
		{"a quote is sent", func(t *testing.T, w *world, hp, _ *models.Customer) {
			quote(t, w, hp.ID, models.QuotePending)
		}, true},
		{"another customer's quote is sent", func(t *testing.T, w *world, _, kestrel *models.Customer) {
			quote(t, w, kestrel.ID, models.QuotePending)
		}, false},
		{"a card is saved", func(t *testing.T, w *world, hp, _ *models.Customer) { card(t, w, hp.ID) }, true},
		{"another customer's card is saved", func(t *testing.T, w *world, _, kestrel *models.Customer) {
			card(t, w, kestrel.ID)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, hp, kestrel := peopleWorld(t, &inviter{})
			if _, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie()); err != nil {
				t.Fatal(err)
			}
			tt.do(t, w, hp, kestrel)
			if held, err := w.svc.ContactHeld(t.Context(), hp.ID); err != nil || held != tt.held {
				t.Fatalf("ContactHeld = %v, %v, want %v", held, err, tt.held)
			}

			in := harbor()
			in.Contact, in.Email, in.Phone = "Dana Whitlock-Moss", "Office@HarborPine.example", "(555) 010-0142"
			c, err := w.svc.Change(t.Context(), pat, hp.Slug, in)
			if err != nil || c.Email != in.Email || c.Phone != in.Phone {
				t.Fatalf("the rest of the form = %+v, %v", c, err)
			}

			in.Email, in.SendTo = "front@harborpine.example", []string{"front@harborpine.example"}
			before := w.snapshot(t)
			_, err = w.svc.Change(t.Context(), pat, hp.Slug, in)
			if tt.held {
				billings(t, err, "email", "Only Admins and Billing can change Harbor & Pine Dental's email now: "+
					"whoever has the new address could sign in as an account owner.")
				if w.snapshot(t) != before {
					t.Fatal("a refused change changed something")
				}
				_, err = w.svc.Change(t.Context(), admin, hp.Slug, in)
			}
			if err != nil {
				t.Fatal(err)
			}
			if m, err := people.ContactOf(t.Context(), w.db, hp.ID); err != nil || m.Person.Email != in.Email {
				t.Fatalf("the contact is %+v, %v", m, err)
			}
		})
	}
}

// Whether the contact is held that cannot be read is said, and changes
// nothing.
func TestTheContactsEmailWhenTheDatabaseFails(t *testing.T) {
	for _, tt := range []struct{ name, table string }{
		{"whether they have signed in", "customer_people"},
		{"the invoices", "invoices"},
		{"the quotes", "quotes"},
		{"the ways to pay", "payment_methods"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, hp, _ := peopleWorld(t, &inviter{})
			before := w.snapshot(t)
			in := harbor()
			in.Email = "front@harborpine.example"
			var changed, read error
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: tt.table})
				_, changed = w.svc.Change(t.Context(), pat, hp.Slug, in)
			})
			t.Run("reading", func(t *testing.T) {
				testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: tt.table})
				_, read = w.svc.ContactHeld(t.Context(), hp.ID)
			})
			for _, err := range []error{changed, read} {
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find whether the customer's contact is held") {
					t.Fatalf("= %v, want the failure", err)
				}
			}
			if w.snapshot(t) != before {
				t.Fatal("a failure changed something")
			}
		})
	}
}

// A new customer is anybody's to add who changes customers, with the
// contact they give it, invited; and so are taking somebody off and bringing
// back what they get by email.
func TestWhatNeedsNoRoleThatGivesSignIns(t *testing.T) {
	inv := &inviter{}
	w := newInvitingWorld(t, inv)
	in := harbor()
	in.Contact, in.Invite = "Dana Whitlock", true
	hp, err := w.svc.Add(t.Context(), pat.Actor, in)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Pat Reyes invited office@harborpine.example of harbor-pine-dental"}; !slices.Equal(inv.got, want) {
		t.Fatalf("invited %q, want %q", inv.got, want)
	}
	added, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie())
	if err != nil {
		t.Fatal(err)
	}
	renamed := jamie()
	renamed.Name, renamed.Title, renamed.Invoices, renamed.Quotes = "Jamie Cole-Park", "Bookkeeper", false, true
	w.clock = now.Add(time.Hour)
	if _, err := w.svc.ChangePerson(t.Context(), pat, hp.Slug, added.Person.ID, renamed); err != nil {
		t.Fatal(err)
	}
	if e := w.entries(t); e[len(e)-1].Action != customers.ActionPersonChanged || e[len(e)-1].ActorName != "Pat Reyes" {
		t.Fatalf("the trail: %+v", e[len(e)-1])
	}
	if err := w.svc.RemovePerson(t.Context(), pat.Actor, hp.Slug, added.Person.ID); err != nil {
		t.Fatal(err)
	}
}
