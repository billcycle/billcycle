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
	"github.com/billcycle/billcycle/utils"
)

// jamie is Jamie Cole, an outside bookkeeper, as staff add her: paying the
// invoices, which go to her too, with their receipts and reminders, but not
// the quotes.
func jamie() customers.PersonInput {
	return customers.PersonInput{
		Name: "Jamie Cole", Email: "jamie.cole@bookkeeping.example", Title: "Outside bookkeeper", Firm: "Cole Bookkeeping",
		Role: models.MemberPays, Invoices: true, Receipts: true, Reminders: true,
	}
}

// frontDesk is the front desk's shared address, which gets the invoices and
// cannot sign in.
func frontDesk() customers.PersonInput {
	return customers.PersonInput{Name: "Front desk", Email: "frontdesk@harborpine.example", Role: models.MemberEmail,
		Invoices: true}
}

// peopleWorld is a world that invites through inv, with Harbor & Pine
// Dental, whose contact is Dana Whitlock, and Kestrel Law.
func peopleWorld(t *testing.T, inv *inviter) (*world, *models.Customer, *models.Customer) {
	t.Helper()
	w := newInvitingWorld(t, inv)
	in := harbor()
	in.Contact = "Dana Whitlock"
	hp := w.add(t, in)
	kestrel := w.add(t, customers.Input{Name: "Kestrel Law", Contact: "Ivy Moss", Email: "billing@kestrel.example"})
	return w, hp, kestrel
}

// listOf is a customer's People tab, each person as "name <address> role",
// with what they get by email and, for those who sign in elsewhere, where.
func listOf(t *testing.T, w *world, slug string) []string {
	t.Helper()
	_, all, err := w.svc.People(t.Context(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return saidOf(all)
}

// saidOf is each of all as listOf says them.
func saidOf(all []customers.Person) []string {
	var out []string
	for _, p := range all {
		s := p.Person.Name + " <" + p.Person.Email + "> " + p.Membership.Role
		var gets []string
		for _, g := range []struct {
			name string
			on   bool
		}{
			{"invoices", p.Invoices}, {"receipts", !p.Membership.ReceiptsOff}, {"quotes", !p.Membership.QuotesOff},
			{"reminders", !p.Membership.RemindersOff},
		} {
			if g.on {
				gets = append(gets, g.name)
			}
		}
		s += " gets " + strings.Join(gets, ",")
		for _, a := range p.Also {
			s += "; also " + a.Customer.Name + " " + a.Membership.Role
		}
		out = append(out, s)
	}
	return out
}

// Staff add people to a customer by address. Somebody new is made with the
// name and firm typed, and invited when they can sign in; their invoices go
// to them when ticked, and their own switches are as ticked. An address that
// is somebody's already joins them as they are, keeping their name and
// firm, and the customer joins their sign-in: Jamie, added to Kestrel Law as
// its owner, is listed on Harbor & Pine's tab as signing in there too.
// Somebody who only gets copies is invited to nothing.
func TestAddingPeople(t *testing.T) {
	inv := &inviter{}
	w, hp, kestrel := peopleWorld(t, inv)

	got, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie())
	if err != nil {
		t.Fatal(err)
	}
	if got.Person.Name != "Jamie Cole" || got.Person.Firm != "Cole Bookkeeping" || got.Membership.Title != "Outside bookkeeper" ||
		got.Membership.Role != models.MemberPays || !got.Invoices || got.Membership.ReceiptsOff || !got.Membership.QuotesOff ||
		got.Membership.RemindersOff || got.Membership.AddedBy != "Sam Ortiz" || len(got.Also) != 0 {
		t.Fatalf("added %+v", got)
	}
	if stored := w.stored(t, hp.ID); !slices.Equal(stored.SendTo, []string{"office@harborpine.example", "jamie.cole@bookkeeping.example"}) {
		t.Fatalf("invoices go to %v", stored.SendTo)
	}
	if e := w.entries(t); e[len(e)-1].Action != customers.ActionPersonAdded ||
		e[len(e)-1].Details != `{"name":"Harbor & Pine Dental","person":"Jamie Cole","role":"pays"}` {
		t.Fatalf("the trail: %+v", e[len(e)-1])
	}

	again := jamie()
	again.Name, again.Firm, again.Role, again.Invoices = "J. Cole", "Somebody Else", models.MemberOwner, false
	if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, again); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, frontDesk()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Dana Whitlock <office@harborpine.example> owner gets invoices,receipts,quotes,reminders",
		"Front desk <frontdesk@harborpine.example> email gets invoices",
		"Jamie Cole <jamie.cole@bookkeeping.example> pays gets invoices,receipts,reminders; also Kestrel Law owner",
	}
	if list := listOf(t, w, hp.Slug); !slices.Equal(list, want) {
		t.Fatalf("Harbor & Pine's people:\n%s\nwant\n%s", strings.Join(list, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Equal(inv.got, []string{
		"Sam Ortiz invited jamie.cole@bookkeeping.example of harbor-pine-dental",
		"Sam Ortiz invited jamie.cole@bookkeeping.example of kestrel-law",
	}) {
		t.Fatalf("invited %q", inv.got)
	}
	if p, err := people.Find(t.Context(), w.db, utils.FoldEmail("Jamie.Cole@bookkeeping.example")); err != nil ||
		p.Name != "Jamie Cole" || p.Firm != "Cole Bookkeeping" {
		t.Fatalf("Jamie is %+v, %v", p, err)
	}
	// Only somebody who signs in for Kestrel counts as signing in there.
	if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, frontDesk()); err != nil {
		t.Fatal(err)
	}
	if list := listOf(t, w, hp.Slug); list[1] != want[1] {
		t.Fatalf("the front desk on Harbor & Pine's tab: %s", list[1])
	}
}

// Somebody is added once, with an address and a role; and an archived
// customer, or nobody at all, takes nobody.
func TestAPersonStaffCannotAdd(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	if _, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Archive(t.Context(), admin, kestrel.Slug); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		slug  string
		edit  func(*customers.PersonInput)
		code  apierr.Code
		field string
		says  string
	}{
		{"one of theirs already", hp.Slug, func(*customers.PersonInput) {}, apierr.CodeValidation, "email",
			"Jamie Cole is one of Harbor & Pine Dental's people already."},
		{"the contact", hp.Slug, func(in *customers.PersonInput) { in.Email = "Office@HarborPine.example" },
			apierr.CodeValidation, "email", "Dana Whitlock is one of"},
		{"no address", hp.Slug, func(in *customers.PersonInput) { in.Email = " " }, apierr.CodeValidation, "email",
			"Type their email address."},
		{"not an address", hp.Slug, func(in *customers.PersonInput) { in.Email = "jamie" }, apierr.CodeValidation, "email",
			"not an email address"},
		{"no role", hp.Slug, func(in *customers.PersonInput) { in.Role = "" }, apierr.CodeValidation, "role",
			"Choose what they can do."},
		{"a long name", hp.Slug, func(in *customers.PersonInput) { in.Name = strings.Repeat("J", 256) },
			apierr.CodeValidation, "name", "too long"},
		{"a long title", hp.Slug, func(in *customers.PersonInput) { in.Title = strings.Repeat("T", 256) },
			apierr.CodeValidation, "title", "too long"},
		{"a long firm", hp.Slug, func(in *customers.PersonInput) { in.Firm = strings.Repeat("F", 256) },
			apierr.CodeValidation, "firm", "too long"},
		{"an archived customer", kestrel.Slug, func(*customers.PersonInput) {}, apierr.CodeConflict, "",
			"Kestrel Law is archived"},
		{"nobody", "nobody", func(*customers.PersonInput) {}, apierr.CodeNotFound, "", "There is no customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := jamie()
			tt.edit(&in)
			before := w.snapshot(t)
			_, err := w.svc.AddPerson(t.Context(), admin, tt.slug, in)
			var ae *apierr.Error
			if !errors.As(err, &ae) || ae.Code != tt.code || !strings.Contains(ae.Message, tt.says) ||
				(tt.field != "" && ae.Details["field"] != tt.field) {
				t.Fatalf("AddPerson = %v, want %q on %q saying %q", err, tt.code, tt.field, tt.says)
			}
			if after := w.snapshot(t); after != before {
				t.Fatal("a refused person changed something")
			}
		})
	}

	// Without an inviter nobody who signs in can be added, as nothing could
	// invite them; somebody who only gets copies can.
	quiet := newInvitingWorld(t, nil)
	c := quiet.add(t, harbor())
	if _, err := quiet.svc.AddPerson(t.Context(), admin, c.Slug, jamie()); err == nil || errors.As(err, new(*apierr.Error)) {
		t.Fatalf("AddPerson with no inviter = %v, want a failure of its own", err)
	}
	if _, err := quiet.svc.AddPerson(t.Context(), admin, c.Slug, frontDesk()); err != nil {
		t.Fatal(err)
	}
}

// What a person is at a customer is changed as Edit says: their role, title
// and emails there, and their name and firm, which are theirs everywhere.
// Nothing is written when nothing changed. A person made Email only is
// signed out of the customer and nowhere else. The contact stays an owner,
// and their name is the customer form's; invoices go somewhere, and to
// twenty addresses at most.
func TestChangingAPerson(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	added, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie())
	if err != nil {
		t.Fatal(err)
	}
	id := added.Person.ID
	if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, jamie()); err != nil {
		t.Fatal(err)
	}
	atHarbor, atKestrel := portalSession(t, w, hp.ID, id), portalSession(t, w, kestrel.ID, id)

	in := jamie()
	in.Role, in.Title, in.Invoices, in.Quotes = models.MemberQuotes, "Bookkeeper", false, true
	w.clock = now.Add(time.Hour)
	got, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, id, in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Membership.Role != models.MemberQuotes || got.Membership.Title != "Bookkeeper" || got.Invoices ||
		got.Membership.QuotesOff || !got.Membership.UpdatedAt.Equal(w.clock) {
		t.Fatalf("changed %+v", got)
	}
	if stored := w.stored(t, hp.ID); !slices.Equal(stored.SendTo, []string{"office@harborpine.example"}) {
		t.Fatalf("invoices go to %v", stored.SendTo)
	}
	last := func() models.Activity { e := w.entries(t); return e[len(e)-1] }
	if e := last(); e.Action != customers.ActionPersonChanged ||
		e.Details != `{"fields":["role","title","emails"],"name":"Harbor & Pine Dental","person":"Jamie Cole","role":"quotes"}` {
		t.Fatalf("the trail: %+v", e)
	}
	n := len(w.entries(t))
	if _, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, id, in); err != nil || len(w.entries(t)) != n {
		t.Fatalf("changing nothing = %v, and %d entries, want %d", err, len(w.entries(t)), n)
	}

	in.Name, in.Firm = "Jamie Cole-Park", "Cole & Park"
	if _, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, id, in); err != nil {
		t.Fatal(err)
	}
	if p, _ := people.Find(t.Context(), w.db, utils.FoldEmail(in.Email)); p.Name != "Jamie Cole-Park" || p.Firm != "Cole & Park" {
		t.Fatalf("renamed %+v", p)
	}
	if e := last(); !strings.Contains(e.Details, `"fields":["name","firm"]`) || !strings.Contains(e.Details, `"person":"Jamie Cole-Park"`) {
		t.Fatalf("the trail: %+v", e)
	}

	in.Role = models.MemberEmail
	if _, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, id, in); err != nil {
		t.Fatal(err)
	}
	if sessionCount(t, w, atHarbor) != 0 || sessionCount(t, w, atKestrel) != 1 {
		t.Fatal("Email only signs out of the customer, and only of it")
	}

	dana, err := people.ContactOf(t.Context(), w.db, hp.ID)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		personID uint64
		edit     func(*customers.PersonInput)
		code     apierr.Code
		says     string
	}{
		{"the contact, other than an owner", dana.Person.ID, func(in *customers.PersonInput) {
			in.Email, in.Name, in.Role = dana.Person.Email, dana.Person.Name, models.MemberPays
		}, apierr.CodeValidation, "Dana Whitlock is the contact, so stays an account owner."},
		{"the contact's name", dana.Person.ID, func(in *customers.PersonInput) {
			in.Email, in.Name, in.Role = dana.Person.Email, "Dana W.", models.MemberOwner
		}, apierr.CodeValidation, "is the contact of Harbor & Pine Dental, whose form gives their name"},
		{"the last address invoices go to", dana.Person.ID, func(in *customers.PersonInput) {
			in.Email, in.Name, in.Role, in.Firm, in.Invoices = dana.Person.Email, dana.Person.Name, models.MemberOwner, "", false
		}, apierr.CodeValidation, "Invoices go to one address at least"},
		{"nobody of theirs", 9999, func(*customers.PersonInput) {}, apierr.CodeNotFound, "not one of Harbor & Pine Dental's people"},
		{"no role", id, func(in *customers.PersonInput) { in.Role = "boss" }, apierr.CodeValidation, "Choose what they can do."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := jamie()
			tt.edit(&in)
			before := w.snapshot(t)
			_, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, tt.personID, in)
			var ae *apierr.Error
			if !errors.As(err, &ae) || ae.Code != tt.code || !strings.Contains(ae.Message, tt.says) {
				t.Fatalf("ChangePerson = %v, want %q saying %q", err, tt.code, tt.says)
			}
			if w.snapshot(t) != before {
				t.Fatal("a refused change changed something")
			}
		})
	}

	if _, err := w.svc.ChangePerson(t.Context(), admin, "nobody", id, jamie()); !isCode(err, apierr.CodeNotFound) {
		t.Fatalf("changing nobody's person = %v", err)
	}
	if err := w.svc.RemovePerson(t.Context(), sam, "nobody", id); !isCode(err, apierr.CodeNotFound) {
		t.Fatalf("removing nobody's person = %v", err)
	}

	// One more address than an invoice goes to is refused.
	out := jamie()
	out.Invoices = false
	if _, err := w.svc.ChangePerson(t.Context(), admin, kestrel.Slug, id, out); err != nil {
		t.Fatal(err)
	}
	full := w.stored(t, kestrel.ID)
	for i := len(full.SendTo); i < models.MaxSendTo; i++ {
		full.SendTo = append(full.SendTo, "copy"+string(rune('a'+i))+"@kestrel.example")
	}
	if err := w.db.Model(&full).Select("send_to").Updates(&full).Error; err != nil {
		t.Fatal(err)
	}
	_, err = w.svc.ChangePerson(t.Context(), admin, kestrel.Slug, id, jamie())
	if ae := new(apierr.Error); !errors.As(err, &ae) || ae.Details["field"] != "invoices" {
		t.Fatalf("a twenty-first address = %v", err)
	}
}

// Staff take a person off a customer: they are signed out of it and its
// invoices stop going to them, the contact's address taking over when it was
// theirs alone, and they stay at their other customers. The contact stays.
func TestRemovingAPerson(t *testing.T) {
	w, hp, kestrel := peopleWorld(t, &inviter{})
	added, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie())
	if err != nil {
		t.Fatal(err)
	}
	id := added.Person.ID
	if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, jamie()); err != nil {
		t.Fatal(err)
	}
	// Harbor & Pine's invoices go to Jamie alone.
	alone := models.Customer{ID: hp.ID, SendTo: []string{added.Person.Email}}
	if err := w.db.Model(&alone).Select("send_to").Updates(&alone).Error; err != nil {
		t.Fatal(err)
	}
	atHarbor, atKestrel := portalSession(t, w, hp.ID, id), portalSession(t, w, kestrel.ID, id)

	if err := w.svc.RemovePerson(t.Context(), sam, hp.Slug, id); err != nil {
		t.Fatal(err)
	}
	if stored := w.stored(t, hp.ID); !slices.Equal(stored.SendTo, []string{"office@harborpine.example"}) {
		t.Fatalf("invoices go to %v", stored.SendTo)
	}
	if sessionCount(t, w, atHarbor) != 0 || sessionCount(t, w, atKestrel) != 1 {
		t.Fatal("removing signs out of the customer, and only of it")
	}
	if e := w.entries(t); e[len(e)-1].Action != customers.ActionPersonRemoved ||
		e[len(e)-1].Details != `{"name":"Harbor & Pine Dental","person":"Jamie Cole","role":"pays"}` {
		t.Fatalf("the trail: %+v", e[len(e)-1])
	}
	if list := listOf(t, w, kestrel.Slug); len(list) != 2 {
		t.Fatalf("Kestrel's people: %v", list)
	}
	// One whose address invoices do not go to leaves them as they are.
	desk, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, customers.PersonInput{Email: "desk@harborpine.example",
		Role: models.MemberEmail})
	if err != nil {
		t.Fatal(err)
	}
	if desk.Person.Name != "desk@harborpine.example" {
		t.Fatalf("a person with no name is named %q", desk.Person.Name)
	}
	if err := w.svc.RemovePerson(t.Context(), sam, hp.Slug, desk.Person.ID); err != nil {
		t.Fatal(err)
	}
	if e := w.entries(t); !strings.Contains(e[len(e)-1].Details, `"person":"desk@harborpine.example"`) {
		t.Fatalf("the trail: %+v", e[len(e)-1])
	}

	dana, err := people.ContactOf(t.Context(), w.db, hp.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name     string
		personID uint64
		code     apierr.Code
	}{
		{"the contact", dana.Person.ID, apierr.CodeConflict},
		{"one not theirs", id, apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			if err := w.svc.RemovePerson(t.Context(), sam, hp.Slug, tt.personID); !isCode(err, tt.code) {
				t.Fatalf("RemovePerson = %v, want %q", err, tt.code)
			}
			if w.snapshot(t) != before {
				t.Fatal("a refused removal changed something")
			}
		})
	}
}

// Each statement adding, changing or removing a person sends, failed in
// turn, fails the whole of it, and the invitation failing adds nobody.
func TestPeopleWhenTheDatabaseFails(t *testing.T) {
	type call func(w *world, hp *models.Customer, id uint64) error
	add := func(w *world, hp *models.Customer, _ uint64) error {
		in := jamie()
		in.Email = "nora@harborpine.example"
		_, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, in)
		return err
	}
	change := func(w *world, hp *models.Customer, id uint64) error {
		in := jamie()
		in.Name, in.Role, in.Invoices = "Jamie Cole-Park", models.MemberEmail, false
		_, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, id, in)
		return err
	}
	remove := func(w *world, hp *models.Customer, id uint64) error {
		return w.svc.RemovePerson(t.Context(), sam, hp.Slug, id)
	}
	list := func(w *world, hp *models.Customer, _ uint64) error {
		_, _, err := w.svc.People(t.Context(), hp.Slug)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"list: the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, list, "read the customer"},
		{"list: its people", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, list, "read the customers' people"},
		{"list: where else", testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 1}, list,
			"read where the people are elsewhere"},
		{"add: the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, add, "read the customer"},
		{"add: the address", testsupport.Fault{Op: testsupport.Query, Table: "people"}, add, "read the person"},
		{"add: whether they belong", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			func(w *world, _ *models.Customer, _ uint64) error {
				var kestrel models.Customer
				if err := w.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
					return err
				}
				_, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, jamie())
				return err
			}, "read"},
		{"add: the person", testsupport.Fault{Op: testsupport.Create, Table: "people"}, add, "make the person"},
		{"add: their firm", testsupport.Fault{Op: testsupport.Update, Table: "people"}, add, "name the person's firm"},
		{"add: joining", testsupport.Fault{Op: testsupport.Create, Table: "customer_people"}, add, "add the person to the customer"},
		{"add: their place", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"}, add, "change what the person is"},
		{"add: the invoices", testsupport.Fault{Op: testsupport.Update, Table: "customers"}, add, "change where the invoices go"},
		{"add: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, add, "record customers.person_added"},
		{"add: listing them", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, add,
			"read where the people are elsewhere"},
		{"change: the person", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, change, "read"},
		{"change: whose contact", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, change,
			"find whose contact the person is"},
		{"change: renaming", testsupport.Fault{Op: testsupport.Update, Table: "people"}, change, "rename the person"},
		{"change: the invoices", testsupport.Fault{Op: testsupport.Update, Table: "customers"}, change, "change where the invoices go"},
		{"change: their place", testsupport.Fault{Op: testsupport.Update, Table: "customer_people"}, change, "change what the person is"},
		{"change: signing out", testsupport.Fault{Op: testsupport.Delete, Table: "portal_sessions"}, change, "sign the person out"},
		{"change: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, change, "record customers.person_changed"},
		{"remove: leaving", testsupport.Fault{Op: testsupport.Delete, Table: "customer_people"}, remove, "take the person out"},
		{"remove: the invoices", testsupport.Fault{Op: testsupport.Update, Table: "customers"}, remove, "change where the invoices go"},
		{"remove: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, remove, "record customers.person_removed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, hp, _ := peopleWorld(t, &inviter{})
			added, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie())
			if err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err = tt.do(w, hp, added.Person.ID)
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("err = %v, want the failure to %s", err, tt.says)
			}
			if w.snapshot(t) != before {
				t.Fatal("a failure changed something")
			}
		})
	}

	t.Run("the invitation failing", func(t *testing.T) {
		w, hp, _ := peopleWorld(t, &inviter{})
		inv := &inviter{fail: errors.New("the outbox is full")}
		failing := customers.New(w.db, oneCurrency(), customers.Options{Inviter: inv, Now: func() time.Time { return now }},
			testsupport.Logger())
		before := w.snapshot(t)
		if _, err := failing.AddPerson(t.Context(), admin, hp.Slug, jamie()); err == nil {
			t.Fatal("added somebody whose invitation failed")
		}
		if w.snapshot(t) != before {
			t.Fatal("a failed invitation left something")
		}
	})
}

// isCode is whether err is a client error with code.
func isCode(err error, code apierr.Code) bool {
	var ae *apierr.Error
	return errors.As(err, &ae) && ae.Code == code
}

// portalSession opens a session for the person with personID on the
// customer with customerID, as the portal does, and answers its ID.
func portalSession(t *testing.T, w *world, customerID, personID uint64) uint64 {
	t.Helper()
	s := models.PortalSession{
		CustomerID: customerID, PersonID: personID, TokenHash: utils.HashToken(utils.NewToken()), CreatedAt: now,
		LastSeenAt: now, ExpiresAt: now.Add(24 * time.Hour), IPAddress: "203.0.113.24", UserAgent: "Safari",
	}
	if err := w.db.Create(&s).Error; err != nil {
		t.Fatal(err)
	}
	return s.ID
}

// sessionCount is how many sessions with the ID given there are: one, or
// none once it has ended.
func sessionCount(t *testing.T, w *world, id uint64) int64 {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.PortalSession{}).Where("id = ?", id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}
