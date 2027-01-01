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

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/testsupport"
)

// linkTo adds a due invoice of the customer with id and a link to it sent to
// email, and answers with the link's ID.
func (w *world) linkTo(t *testing.T, id uint64, email string) uint64 {
	t.Helper()
	inv := models.Invoice{CustomerID: id, Status: models.InvoiceDue, SendTo: []string{email}, CreatedAt: now, UpdatedAt: now}
	if err := w.db.Create(&inv).Error; err != nil {
		t.Fatal(err)
	}
	l := models.DocumentLink{Kind: models.LinkInvoice, DocumentID: inv.ID, Email: email, CreatedAt: now,
		ExpiresAt: now.AddDate(0, 0, 90)}
	if err := w.db.Create(&l).Error; err != nil {
		t.Fatal(err)
	}
	return l.ID
}

// closed is whether the link with id was closed, which it is said to be when
// the clock says.
func (w *world) closed(t *testing.T, id uint64) bool {
	t.Helper()
	var l models.DocumentLink
	if err := w.db.Take(&l, id).Error; err != nil {
		t.Fatal(err)
	}
	if l.ClosedAt != nil && !l.ClosedAt.Equal(w.clock) {
		t.Fatalf("the link was closed at %v, want %v", l.ClosedAt, w.clock)
	}
	return l.ClosedAt != nil
}

// goes is where the invoice the link with id opens goes.
func (w *world) goes(t *testing.T, id uint64) []string {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Where("id = (?)", w.db.Model(&models.DocumentLink{}).Select("document_id").Where("id = ?", id)).
		Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	return inv.SendTo
}

// The links an address was sent open a customer's documents only while the
// address reaches the customer, as one of their people's or one their
// invoices go to. Whichever change takes the last of the two away closes
// them, whoever makes it, and sends what is still open to the address that
// took its place, or where their invoices go; and any other leaves them open.
func TestAnAddressLetGoIsOffItsLinks(t *testing.T) {
	const danas, jamies, desk = "office@harborpine.example", "jamie.cole@bookkeeping.example", "ap@harborpine.example"
	// form is Harbor & Pine's form as it was last saved, its invoices going
	// to its contact, Jamie and the desk, who is none of its people.
	form := func() customers.Input {
		in := harbor()
		in.Contact, in.SendTo = "Dana Whitlock", []string{danas, jamies, desk}
		return in
	}
	type step func(w *world, hp *models.Customer, jamie uint64) error
	save := func(change func(in *customers.Input)) step {
		return func(w *world, hp *models.Customer, _ uint64) error {
			in := form()
			change(&in)
			_, err := w.svc.Change(t.Context(), admin, hp.Slug, in)
			return err
		}
	}
	edit := func(change func(in *customers.PersonInput)) step {
		return func(w *world, hp *models.Customer, id uint64) error {
			in := jamie()
			change(&in)
			_, err := w.svc.ChangePerson(t.Context(), admin, hp.Slug, id, in)
			return err
		}
	}
	tests := []struct {
		name string
		do   []step
		// closed are the addresses whose links the last step closes, and
		// goes is where the invoices they were sent go from then on.
		closed, goes []string
	}{
		{"staff take somebody off", []step{func(w *world, hp *models.Customer, id uint64) error {
			return w.svc.RemovePerson(t.Context(), sam, hp.Slug, id)
		}}, []string{jamies}, []string{danas, desk}},
		{"an owner takes somebody off", []step{func(w *world, hp *models.Customer, id uint64) error {
			dana, self := w.owner(t, hp.ID)
			return w.svc.RemoveOwnPerson(t.Context(), dana, hp.Slug, self, id)
		}}, []string{jamies}, []string{danas, desk}},
		{"the contact moves", []step{save(func(in *customers.Input) {
			in.Email, in.SendTo = "front@harborpine.example", []string{jamies, desk}
		})}, []string{danas}, []string{"front@harborpine.example"}},
		{"the contact, who gets no invoices, moves", []step{save(func(in *customers.Input) {
			in.SendTo = []string{jamies, desk}
		}), save(func(in *customers.Input) {
			in.Email, in.SendTo = "front@harborpine.example", []string{jamies, desk}
		})}, []string{danas}, []string{"front@harborpine.example"}},
		{"the contact moves, and the invoices still go to the address before", []step{save(func(in *customers.Input) {
			in.Email = "front@harborpine.example"
		})}, nil, nil},
		{"they go there no longer either", []step{save(func(in *customers.Input) {
			in.Email = "front@harborpine.example"
		}), save(func(in *customers.Input) {
			in.Email, in.SendTo = "front@harborpine.example", []string{jamies, desk}
		})}, []string{danas}, []string{jamies, desk}},
		{"the form takes an address off", []step{save(func(in *customers.Input) {
			in.SendTo = []string{danas, jamies}
		})}, []string{desk}, []string{danas, jamies}},
		{"the form takes one of their people's off", []step{save(func(in *customers.Input) {
			in.SendTo = []string{danas, desk}
		})}, nil, nil},
		{"the portal takes an address off", []step{func(w *world, hp *models.Customer, _ uint64) error {
			dana, _ := w.owner(t, hp.ID)
			_, err := w.svc.RemoveRecipient(t.Context(), dana, hp.Slug, "AP@harborpine.example")
			return err
		}}, []string{desk}, []string{danas, jamies}},
		{"another address takes its place", []step{func(w *world, hp *models.Customer, _ uint64) error {
			return w.readdress(t, hp.ID, desk, "accounts@harborpine.example")
		}}, []string{desk}, []string{"accounts@harborpine.example"}},
		{"somebody gets no invoices from now on", []step{edit(func(in *customers.PersonInput) {
			in.Invoices = false
		})}, nil, nil},
		{"somebody only gets copies from now on", []step{edit(func(in *customers.PersonInput) {
			in.Role = models.MemberEmail
		})}, nil, nil},
		{"the contact is renamed", []step{save(func(in *customers.Input) {
			in.Contact = "Dana Whitfield"
		})}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, hp, kestrel := peopleWorld(t, &inviter{})
			added, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.svc.AddPerson(t.Context(), admin, kestrel.Slug, jamie()); err != nil {
				t.Fatal(err)
			}
			if _, err := w.svc.Change(t.Context(), admin, hp.Slug, form()); err != nil {
				t.Fatal(err)
			}
			sent := map[string]uint64{danas: w.linkTo(t, hp.ID, danas), jamies: w.linkTo(t, hp.ID, jamies), desk: w.linkTo(t, hp.ID, desk)}
			elsewhere := w.linkTo(t, kestrel.ID, jamies)
			for i, do := range tt.do {
				for address, id := range sent {
					if w.closed(t, id) {
						t.Fatalf("before step %d, the link to %s is closed", i+1, address)
					}
				}
				w.clock = w.clock.Add(time.Hour)
				if err := do(w, hp, added.Person.ID); err != nil {
					t.Fatal(err)
				}
			}
			for address, id := range sent {
				want := false
				for _, a := range tt.closed {
					want = want || a == address
				}
				if got := w.closed(t, id); got != want {
					t.Errorf("the link to %s is closed: %v, want %v", address, got, want)
				}
				goes := []string{address}
				if want {
					goes = tt.goes
				}
				if got := w.goes(t, id); !slices.Equal(got, goes) {
					t.Errorf("the invoice sent to %s goes to %q, want %q", address, got, goes)
				}
			}
			if w.closed(t, elsewhere) {
				t.Error("the link to another customer's invoice is closed")
			}
		})
	}
}

// A database that fails as an address is let go fails the change that lets
// it go, and nothing of it is kept.
func TestLettingAnAddressGoWhenTheDatabaseFails(t *testing.T) {
	const desk = "ap@harborpine.example"
	finding := testsupport.Fault{Op: testsupport.Query, Table: "document_links"}
	tests := []struct {
		name string
		do   func(w *world, hp *models.Customer, jamie uint64) error
	}{
		{"taking somebody off", func(w *world, hp *models.Customer, id uint64) error {
			return w.svc.RemovePerson(t.Context(), sam, hp.Slug, id)
		}},
		{"saving the form", func(w *world, hp *models.Customer, _ uint64) error {
			in := harbor()
			in.Contact = "Dana Whitlock"
			_, err := w.svc.Change(t.Context(), admin, hp.Slug, in)
			return err
		}},
		{"taking an address off in the portal", func(w *world, hp *models.Customer, _ uint64) error {
			dana, _ := w.owner(t, hp.ID)
			_, err := w.svc.RemoveRecipient(t.Context(), dana, hp.Slug, desk)
			return err
		}},
		{"putting another address in its place", func(w *world, hp *models.Customer, _ uint64) error {
			return w.readdress(t, hp.ID, desk, "accounts@harborpine.example")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, hp, _ := peopleWorld(t, &inviter{})
			added, err := w.svc.AddPerson(t.Context(), admin, hp.Slug, jamie())
			if err != nil {
				t.Fatal(err)
			}
			in := harbor()
			in.Contact, in.SendTo = "Dana Whitlock", []string{"office@harborpine.example", desk}
			if _, err := w.svc.Change(t.Context(), admin, hp.Slug, in); err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, finding)
				if err := tt.do(w, hp, added.Person.ID); !errors.Is(err, testsupport.ErrInjected) ||
					!strings.Contains(err.Error(), "find the links sent to the address") {
					t.Fatalf("got %v, want the failure to find the links", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
