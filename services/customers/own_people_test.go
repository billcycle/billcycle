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
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// owner is the contact of the customer with id, an account owner, as they
// act in the portal: who they are on the trail, and their ID, which they
// are signed in as.
func (w *world) owner(t *testing.T, id uint64) (audit.Actor, uint64) {
	t.Helper()
	m := w.contact(t, id)
	return audit.Person(m.Person, id), m.Person.ID
}

// ownJamie is Jamie Cole as an account owner adds her in the portal, which
// has no title or firm to give: paying the invoices, which go to her too,
// with their receipts and reminders.
func ownJamie() customers.PersonInput {
	return customers.PersonInput{Name: "Jamie Cole", Email: "jamie.cole@bookkeeping.example", Role: models.MemberPays,
		Invoices: true, Receipts: true, Reminders: true}
}

// An account owner adds people to their customer by address, as staff do:
// somebody new is made with the name typed, and nothing else, as titles and
// firms are staff's to write; is invited, naming the owner as the one who
// invited them; and is on the trail as the owner's doing. An address that is
// somebody's already, as Kestrel Law's contact's is, joins them as they are,
// keeping their name, as staff see on the People tab, though the owner is
// told of them by the name typed, and nothing of Kestrel Law. Somebody who
// only gets copies is invited to nothing.
func TestAnOwnerAddsPeople(t *testing.T) {
	inv := &inviter{}
	w, hp, _ := peopleWorld(t, inv)
	dana, _ := w.owner(t, hp.ID)

	in := ownJamie()
	in.Title, in.Firm = "Outside bookkeeper", "Cole Bookkeeping"
	got, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Person.Name != "Jamie Cole" || got.Person.Firm != "" || got.Membership.Title != "" ||
		got.Membership.Role != models.MemberPays || !got.Invoices || got.Membership.ReceiptsOff ||
		!got.Membership.QuotesOff || got.Membership.RemindersOff || got.Membership.AddedBy != "Dana Whitlock" ||
		got.Shared || len(got.Also) != 0 {
		t.Fatalf("added %+v", got)
	}
	if said := w.lastSaid(t); said != `customer Dana Whitlock customers.person_added {"name":"Harbor & Pine Dental","person":"Jamie Cole","role":"pays"}` {
		t.Fatalf("the trail says %s", said)
	}

	ivy, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, customers.PersonInput{Name: "Somebody Else",
		Email: "Billing@Kestrel.example", Role: models.MemberQuotes, Quotes: true})
	if err != nil {
		t.Fatal(err)
	}
	if ivy.Person.Name != "Somebody Else" || ivy.Shared || len(ivy.Also) != 0 || ivy.Invoices {
		t.Fatalf("Kestrel's contact joined as %+v", ivy)
	}
	desk := customers.PersonInput{Name: "Front desk", Email: "frontdesk@harborpine.example", Role: models.MemberEmail,
		Invoices: true}
	if _, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, desk); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(inv.got, []string{
		"Dana Whitlock invited jamie.cole@bookkeeping.example of harbor-pine-dental",
		"Dana Whitlock invited billing@kestrel.example of harbor-pine-dental",
	}) {
		t.Fatalf("invited %q", inv.got)
	}
	want := []string{
		"Dana Whitlock <office@harborpine.example> owner gets invoices,receipts,quotes,reminders",
		"Front desk <frontdesk@harborpine.example> email gets invoices",
		"Ivy Moss <billing@kestrel.example> quotes gets quotes; also Kestrel Law owner",
		"Jamie Cole <jamie.cole@bookkeeping.example> pays gets invoices,receipts,reminders",
	}
	if list := listOf(t, w, hp.Slug); !slices.Equal(list, want) {
		t.Fatalf("Harbor & Pine's people:\n%s\nwant\n%s", strings.Join(list, "\n"), strings.Join(want, "\n"))
	}
	// In the portal, she is where the name typed puts her.
	want[2], want[3] = want[3], "Somebody Else <billing@kestrel.example> quotes gets quotes"
	if list := ownListOf(t, w, hp.Slug); !slices.Equal(list, want) {
		t.Fatalf("Harbor & Pine's people in the portal:\n%s\nwant\n%s", strings.Join(list, "\n"), strings.Join(want, "\n"))
	}
}

// ownListOf is a customer's people as the portal's People lists them to its
// owners, each as listOf says them.
func ownListOf(t *testing.T, w *world, slug string) []string {
	t.Helper()
	all, err := w.svc.OwnPeople(t.Context(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return saidOf(all)
}

// An owner who types an address the business knows, as another customer's
// person, is told the same as of one it does not: on adding them, on adding
// them again, on the list, on changing what they are and what they are
// called, and by where the invoices go. All there is of either is what the
// owner typed. The one the business knows keeps her own name and firm, which
// staff see; the other is called what the owner calls them. Once she comes to
// the portal for the customer, she is who she is, and named as she is.
func TestAnOwnerIsToldOnlyWhatTheyTyped(t *testing.T) {
	const priya, nobody = "Priya@Raman-Counsel.example", "Nobody@Raman-Counsel.example"
	for _, typed := range []string{"Our lawyer", ""} {
		t.Run("called "+typed, func(t *testing.T) {
			w, hp, kestrel := peopleWorld(t, &inviter{})
			dana, self := w.owner(t, hp.ID)
			if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, customers.PersonInput{Name: "Priya Raman",
				Email: priya, Firm: "Raman Counsel", Title: "Partner", Role: models.MemberQuotes, Quotes: true}); err != nil {
				t.Fatal(err)
			}

			// told is everything the owner is told of the person at address, who
			// is taken off again, with the address the same for each.
			ids := map[string]uint64{}
			told := func(address string) []string {
				var out []string
				say := func(format string, args ...any) {
					out = append(out, strings.ReplaceAll(fmt.Sprintf(format, args...), strings.ToLower(address), "ADDRESS"))
				}
				person := func(p *customers.Person, err error) {
					if err != nil {
						t.Fatal(err)
					}
					ids[address] = p.Person.ID
					say("%s; called %q of %q as %q; shared %v; came %v; goes to %v", saidOf([]customers.Person{*p})[0],
						p.Person.Named(), p.Person.Firm, p.Membership.Title, p.Shared, p.Membership.VisitedAt, w.stored(t, hp.ID).SendTo)
				}
				in := customers.PersonInput{Name: typed, Email: strings.Replace(address, "Raman", "raman", 1),
					Role: models.MemberPays, Invoices: true, Quotes: true}
				person(w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, in))
				_, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, in)
				say("again: %v", err)
				say("listed: %v", ownListOf(t, w, hp.Slug))
				for _, change := range []customers.PersonInput{
					{Name: typed, Role: models.MemberQuotes, Reminders: true}, {Name: "Counsel", Role: models.MemberQuotes, Invoices: true},
					{Name: "", Role: models.MemberEmail}, {Name: "Our Counsel", Role: models.MemberOwner, Invoices: true, Receipts: true},
				} {
					person(w.svc.ChangeOwnPerson(t.Context(), dana, hp.Slug, self, ids[address], change))
					say("listed: %v", ownListOf(t, w, hp.Slug))
				}
				return out
			}
			known := told(priya)
			at := w.stored(t, hp.ID)
			if !slices.Contains(at.SendTo, "priya@raman-counsel.example") {
				t.Errorf("the invoices go to %v", at.SendTo)
			}
			if err := w.svc.RemoveOwnPerson(t.Context(), dana, hp.Slug, self, ids[priya]); err != nil {
				t.Fatal(err)
			}
			if unknown := told(nobody); !slices.Equal(known, unknown) {
				t.Errorf("of the one the business knows, the owner is told\n%s\nand of the other\n%s",
					strings.Join(known, "\n"), strings.Join(unknown, "\n"))
			}
			if all := strings.Join(known, "\n"); strings.Contains(all, "Priya") || strings.Contains(all, "Kestrel") ||
				!strings.Contains(all, `called "Our Counsel" of "" as ""; shared false`) {
				t.Errorf("the owner is told\n%s", all)
			}
			for address, want := range map[string]models.Person{
				priya: {Name: "Priya Raman", Email: priya, Firm: "Raman Counsel"}, nobody: {Name: "Our Counsel", Email: "Nobody@raman-Counsel.example"},
			} {
				if p, err := people.Find(t.Context(), w.db, utils.FoldEmail(address)); err != nil || p.Name != want.Name ||
					p.Email != want.Email || p.Firm != want.Firm {
					t.Errorf("the person at %s is %+v, %v", address, p, err)
				}
			}
		})
	}
}

// Somebody an owner added is, once they come to the portal for the customer,
// who they are: by the name, the address and the firm they have, with the
// other customers they sign in for said to be there; and the name of one who
// belongs to another customer too is no longer the owner's to change.
func TestSomebodyAnOwnerAddedWhoCame(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	dana, self := w.owner(t, hp.ID)
	in := jamie()
	in.Email = "Jamie.Cole@Bookkeeping.example"
	if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, in); err != nil {
		t.Fatal(err)
	}
	mine := ownJamie()
	mine.Name = "J. at the bookkeepers"
	added, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, mine)
	if err != nil {
		t.Fatal(err)
	}
	at := w.db.Model(&models.Membership{}).Where("customer_id = ? AND person_id = ?", hp.ID, added.Person.ID)
	if err := at.Update("visited_at", now).Error; err != nil {
		t.Fatal(err)
	}
	all, err := w.svc.OwnPeople(t.Context(), hp.Slug)
	if err != nil || len(all) != 2 {
		t.Fatalf("Harbor & Pine's people: %v, %v", all, err)
	}
	if p := all[1]; p.Person.Name != "Jamie Cole" || p.Person.Email != "Jamie.Cole@Bookkeeping.example" ||
		p.Person.Firm != "Cole Bookkeeping" || !p.Shared || len(p.Also) != 1 || !p.Invoices {
		t.Errorf("Jamie, who came, is %+v", p)
	}
	mine.Name = "Jamie C."
	_, err = w.svc.ChangeOwnPerson(t.Context(), dana, hp.Slug, self, added.Person.ID, mine)
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "name" {
		t.Errorf("renaming Jamie, who came = %v", err)
	}
}

// The name staff give somebody an owner added is what the customer calls
// them too while they belong to it alone; the name of one who belongs to
// another customer as well is not told to this one by it.
func TestTheNameStaffGiveOneAnOwnerAdded(t *testing.T) {
	for _, tt := range []struct {
		name   string
		shared bool
		called string
	}{
		{"the customer's alone", false, "Jamie Cole-Park"},
		{"another customer's too", true, "Jamei Cole"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, hp, kestrel := peopleWorld(t, &inviter{})
			dana, _ := w.owner(t, hp.ID)
			if tt.shared {
				if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, jamie()); err != nil {
					t.Fatal(err)
				}
			}
			in := ownJamie()
			in.Name = "Jamei Cole"
			added, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, in)
			if err != nil {
				t.Fatal(err)
			}
			in = jamie()
			in.Name = "Jamie Cole-Park"
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1})
				_, err = w.svc.ChangePerson(t.Context(), admin, hp.Slug, added.Person.ID, in)
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "read who belongs to other customers") ||
				w.snapshot(t) != before {
				t.Fatalf("with nobody's places read: %v", err)
			}
			got, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, added.Person.ID, in)
			if err != nil || got.Person.Name != "Jamie Cole-Park" {
				t.Fatalf("staff renamed them %+v, %v", got, err)
			}
			all, err := w.svc.OwnPeople(t.Context(), hp.Slug)
			if err != nil || len(all) != 2 || all[1].Person.Name != tt.called {
				t.Errorf("the owner is told of %+v, %v; want %q", all, err, tt.called)
			}
		})
	}
}

// What an owner may not add: somebody among their people already, the
// contact included, said without naming the customer; an address that is
// none; and anybody, once the customer is archived. Each refusal leaves
// everything as it was.
func TestWhomAnOwnerCannotAdd(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	dana, _ := w.owner(t, hp.ID)
	if _, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, ownJamie()); err != nil {
		t.Fatal(err)
	}
	ivy, _ := w.owner(t, kestrel.ID)
	if _, err := w.svc.Archive(t.Context(), admin, kestrel.Slug); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		by    audit.Actor
		slug  string
		edit  func(*customers.PersonInput)
		code  apierr.Code
		field string
		says  string
	}{
		{"one of theirs already", dana, hp.Slug, func(*customers.PersonInput) {}, apierr.CodeValidation, "email",
			"Jamie Cole is one of your people already."},
		{"themselves", dana, hp.Slug, func(in *customers.PersonInput) { in.Email = "Office@HarborPine.example" },
			apierr.CodeValidation, "email", "Dana Whitlock is one of your people already."},
		{"not an address", dana, hp.Slug, func(in *customers.PersonInput) { in.Email = "jamie" }, apierr.CodeValidation,
			"email", "not an email address"},
		{"no role", dana, hp.Slug, func(in *customers.PersonInput) { in.Role = "" }, apierr.CodeValidation, "role",
			"Choose what they can do."},
		{"an archived customer", ivy, kestrel.Slug, func(*customers.PersonInput) {}, apierr.CodeConflict, "",
			"This account is closed, so its people stay as they are."},
		{"nobody", dana, "nobody", func(*customers.PersonInput) {}, apierr.CodeNotFound, "", "There is no customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := ownJamie()
			tt.edit(&in)
			before := w.snapshot(t)
			_, err := w.svc.AddOwnPerson(t.Context(), tt.by, tt.slug, in)
			e, field := refusal(t, err)
			if e.Code != tt.code || !strings.Contains(e.Message, tt.says) || field != tt.field {
				t.Fatalf("AddOwnPerson = %v, want %q on %q saying %q", err, tt.code, tt.field, tt.says)
			}
			if w.snapshot(t) != before {
				t.Fatal("a refused person changed something")
			}
		})
	}
}

// A customer's owners add at most ten people an hour between them, in the
// portal: the eleventh is refused, saying so, and leaves nothing; an add
// refused for anything else does not count, nor do staff's, nor another
// customer's; and an hour on, there is room again. An add the database made
// try again counts once.
func TestTheLimitOnPeopleAnOwnerAdds(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	dana, _ := w.owner(t, hp.ID)
	ivy, _ := w.owner(t, kestrel.ID)
	add := func(by audit.Actor, slug string, i int) error {
		_, err := w.svc.AddOwnPerson(t.Context(), by, slug, customers.PersonInput{
			Email: fmt.Sprintf("person%d@harborpine.example", i), Role: models.MemberPays,
		})
		return err
	}
	// The first comes back from the database as locked, every try: the add
	// fails, but counts once among the ten, not once for each try.
	t.Run("tried again", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "customer_people",
			Err: errors.New("database is locked")})
		if err := add(dana, hp.Slug, 0); err == nil || !strings.Contains(err.Error(), "database is locked") {
			t.Fatalf("an add the database kept refusing = %v", err)
		}
	})
	for i := 1; i < customers.PeoplePerHour; i++ {
		if err := add(dana, hp.Slug, i); err != nil {
			t.Fatalf("person %d: %v", i, err)
		}
	}
	if _, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, customers.PersonInput{
		Email: "person1@harborpine.example", Role: models.MemberPays,
	}); !isCode(err, apierr.CodeValidation) {
		t.Fatalf("an add refused for being there already = %v", err)
	}
	if _, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie()); err != nil {
		t.Fatalf("staff adding past the owners' limit: %v", err)
	}
	if err := add(ivy, kestrel.Slug, 99); err != nil {
		t.Fatalf("another customer's owner adding: %v", err)
	}

	before := w.snapshot(t)
	err := add(dana, hp.Slug, 10)
	if e, _ := refusal(t, err); e.Code != apierr.CodeRateLimited ||
		e.Message != "10 people have been added to your account in the last hour. Wait a while before adding anyone else." {
		t.Fatalf("the eleventh add = %v", err)
	}
	if w.snapshot(t) != before {
		t.Fatal("the refused add changed something")
	}

	w.clock = now.Add(time.Hour)
	if err := add(dana, hp.Slug, 10); err != nil {
		t.Fatalf("an hour on: %v", err)
	}
}

// An owner changes what one of their people can do and gets, as staff do,
// recorded as theirs: the title and firm staff wrote stay. The name of
// somebody who belongs to the customer alone is changed; the name of
// somebody who belongs to another customer too is theirs there, and stays,
// though saving it as it is changes nothing. Somebody made Email only is
// signed out of the customer, and nowhere else.
func TestAnOwnerChangesAPerson(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	dana, self := w.owner(t, hp.ID)
	added, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie())
	if err != nil {
		t.Fatal(err)
	}
	id := added.Person.ID
	desk, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, customers.PersonInput{Name: "Front desk",
		Email: "frontdesk@harborpine.example", Role: models.MemberEmail, Invoices: true})
	if err != nil {
		t.Fatal(err)
	}

	in := ownJamie()
	in.Role, in.Invoices, in.Quotes, in.Title, in.Firm = models.MemberQuotes, false, true, "Typed", "Typed"
	got, err := w.svc.ChangeOwnPerson(t.Context(), dana, hp.Slug, self, id, in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Membership.Role != models.MemberQuotes || got.Invoices || got.Membership.QuotesOff ||
		got.Membership.Title != "Outside bookkeeper" || got.Person.Firm != "Cole Bookkeeping" {
		t.Fatalf("changed %+v", got)
	}
	if said := w.lastSaid(t); said != `customer Dana Whitlock customers.person_changed {"fields":["role","emails"],"name":"Harbor & Pine Dental","person":"Jamie Cole","role":"quotes"}` {
		t.Fatalf("the trail says %s", said)
	}

	// Desk belongs here alone, so the owner names it.
	renamed := customers.PersonInput{Name: "Front desk team", Role: models.MemberEmail, Invoices: true}
	if got, err := w.svc.ChangeOwnPerson(t.Context(), dana, hp.Slug, self, desk.Person.ID, renamed); err != nil ||
		got.Person.Name != "Front desk team" {
		t.Fatalf("renaming the front desk = %+v, %v", got, err)
	}

	// Jamie belongs to Kestrel too: her name stays.
	if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, jamie()); err != nil {
		t.Fatal(err)
	}
	atHarbor, atKestrel := portalSession(t, w, hp.ID, id), portalSession(t, w, kestrel.ID, id)
	in.Name = "Jamie Cole-Park"
	before := w.snapshot(t)
	_, err = w.svc.ChangeOwnPerson(t.Context(), dana, hp.Slug, self, id, in)
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "name" ||
		e.Message != "Jamie Cole belongs to other customers of Fjord Works too, so keeps the name they have there." {
		t.Fatalf("renaming somebody shared = %v", err)
	}
	if w.snapshot(t) != before {
		t.Fatal("the refused name changed something")
	}
	in.Name = "Jamie Cole"
	n := len(w.entries(t))
	if _, err := w.svc.ChangeOwnPerson(t.Context(), dana, hp.Slug, self, id, in); err != nil || len(w.entries(t)) != n {
		t.Fatalf("changing nothing = %v, and %d entries, want %d", err, len(w.entries(t)), n)
	}
	in.Role = models.MemberEmail
	if _, err := w.svc.ChangeOwnPerson(t.Context(), dana, hp.Slug, self, id, in); err != nil {
		t.Fatal(err)
	}
	if sessionCount(t, w, atHarbor) != 0 || sessionCount(t, w, atKestrel) != 1 {
		t.Fatal("Email only signs out of the customer, and only of it")
	}
	if p, _ := people.Find(t.Context(), w.db, utils.FoldEmail(in.Email)); p.Name != "Jamie Cole" || p.Firm != "Cole Bookkeeping" {
		t.Fatalf("Jamie is %+v", p)
	}
}

// What an owner may not change: their own place, which another owner or
// staff change, and the contact's, which the customer's form keeps, whoever
// asks; somebody not among their people; a role that is none; and anybody,
// once the customer is archived. Nor may they take off themselves or the
// contact. Each refusal says why, and changes nothing.
func TestWhatAnOwnerCannotChangeOrRemove(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	dana, self := w.owner(t, hp.ID)
	in := ownJamie()
	in.Role = models.MemberOwner
	added, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, in)
	if err != nil {
		t.Fatal(err)
	}
	jamieAt := audit.Person(added.Person, hp.ID)
	ivy, ivyID := w.owner(t, kestrel.ID)
	if _, err := w.svc.Archive(t.Context(), admin, kestrel.Slug); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name               string
		by                 audit.Actor
		slug               string
		self, personID     uint64
		edit               func(*customers.PersonInput)
		code               apierr.Code
		changing, removing string
	}{
		{"themselves", dana, hp.Slug, self, self, nil, apierr.CodeConflict,
			"You choose your own emails on Emails. What you can do is changed by another account owner, or Fjord Works.",
			"You cannot remove yourself. Another account owner can, or Fjord Works."},
		{"the contact", jamieAt, hp.Slug, added.Person.ID, self, nil, apierr.CodeConflict,
			"Dana Whitlock is your account's contact, so stays as they are. Fjord Works changes who the contact is.",
			"Dana Whitlock is your account's contact"},
		{"nobody of theirs", dana, hp.Slug, self, ivyID, nil, apierr.CodeNotFound,
			"That person is not one of Harbor & Pine Dental's people.", "not one of"},
		{"an archived customer", ivy, kestrel.Slug, ivyID, self, nil, apierr.CodeConflict,
			"This account is closed", "This account is closed"},
		{"nobody", dana, "nobody", self, added.Person.ID, nil, apierr.CodeNotFound, "There is no customer",
			"There is no customer"},
		{"no role", dana, hp.Slug, self, added.Person.ID, func(in *customers.PersonInput) { in.Role = "boss" },
			apierr.CodeValidation, "Choose what they can do.", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := ownJamie()
			if tt.edit != nil {
				tt.edit(&in)
			}
			before := w.snapshot(t)
			_, err := w.svc.ChangeOwnPerson(t.Context(), tt.by, tt.slug, tt.self, tt.personID, in)
			if e, _ := refusal(t, err); e.Code != tt.code || !strings.Contains(e.Message, tt.changing) {
				t.Fatalf("ChangeOwnPerson = %v, want %q saying %q", err, tt.code, tt.changing)
			}
			if tt.removing != "" {
				err := w.svc.RemoveOwnPerson(t.Context(), tt.by, tt.slug, tt.self, tt.personID)
				if e, _ := refusal(t, err); e.Code != tt.code || !strings.Contains(e.Message, tt.removing) {
					t.Fatalf("RemoveOwnPerson = %v, want %q saying %q", err, tt.code, tt.removing)
				}
			}
			if w.snapshot(t) != before {
				t.Fatal("a refusal changed something")
			}
		})
	}
}

// An owner takes somebody off their people, as staff do, recorded as
// theirs: signed out of the customer and nowhere else, and its invoices no
// longer going to them.
func TestAnOwnerRemovesAPerson(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	dana, self := w.owner(t, hp.ID)
	added, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, ownJamie())
	if err != nil {
		t.Fatal(err)
	}
	id := added.Person.ID
	if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, jamie()); err != nil {
		t.Fatal(err)
	}
	atHarbor, atKestrel := portalSession(t, w, hp.ID, id), portalSession(t, w, kestrel.ID, id)

	if err := w.svc.RemoveOwnPerson(t.Context(), dana, hp.Slug, self, id); err != nil {
		t.Fatal(err)
	}
	if stored := w.stored(t, hp.ID); !slices.Equal(stored.SendTo, []string{"office@harborpine.example"}) {
		t.Fatalf("invoices go to %v", stored.SendTo)
	}
	if sessionCount(t, w, atHarbor) != 0 || sessionCount(t, w, atKestrel) != 1 {
		t.Fatal("removing signs out of the customer, and only of it")
	}
	if said := w.lastSaid(t); said != `customer Dana Whitlock customers.person_removed {"name":"Harbor & Pine Dental","person":"Jamie Cole","role":"pays"}` {
		t.Fatalf("the trail says %s", said)
	}
	if list := listOf(t, w, kestrel.Slug); len(list) != 2 {
		t.Fatalf("Kestrel's people: %v", list)
	}
}

// Each statement the portal's changes send that staff's do not, failed in
// turn, fails the whole of it.
func TestOwnPeopleWhenTheDatabaseFails(t *testing.T) {
	type call func(w *world, hp *models.Customer, by audit.Actor, self, id uint64) error
	change := func(edit func(*customers.PersonInput)) call {
		return func(w *world, hp *models.Customer, by audit.Actor, self, id uint64) error {
			in := ownJamie()
			edit(&in)
			_, err := w.svc.ChangeOwnPerson(t.Context(), by, hp.Slug, self, id, in)
			return err
		}
	}
	rename := change(func(in *customers.PersonInput) { in.Name = "Jamie Cole-Park" })
	list := func(w *world, hp *models.Customer, _ audit.Actor, _, _ uint64) error {
		_, err := w.svc.OwnPeople(t.Context(), hp.Slug)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			func(w *world, hp *models.Customer, by audit.Actor, self, id uint64) error {
				return w.svc.RemoveOwnPerson(t.Context(), by, hp.Slug, self, id)
			}, "read the customer"},
		{"whether they belong elsewhere", testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1},
			rename, "read who belongs to other customers"},
		{"renaming", testsupport.Fault{Op: testsupport.Update, Table: "people"}, rename, "rename the person"},
		{"their place", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"},
			change(func(in *customers.PersonInput) { in.Role = models.MemberQuotes }), "change what the person is"},
		{"listing", testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 2}, list,
			"read who belongs to other customers"},
		{"listing the people", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, list,
			"read the customers' people"},
		{"listing for the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, list,
			"read the customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, hp, _ := peopleWorld(t, &inviter{})
			dana, self := w.owner(t, hp.ID)
			added, err := w.svc.AddOwnPerson(t.Context(), dana, hp.Slug, ownJamie())
			if err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err = tt.do(w, hp, dana, self, added.Person.ID)
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("err = %v, want the failure to %s", err, tt.says)
			}
			if w.snapshot(t) != before {
				t.Fatal("a failure changed something")
			}
		})
	}
}
