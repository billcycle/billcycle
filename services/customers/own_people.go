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

package customers

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/people"
)

// What a customer's account owner does with its people in the portal's
// People: adds somebody, changes what one of them can do and gets by email,
// and takes one off. Each is staff's People tab as the portal has it, and is
// recorded as the owner's by the same actions (ActionPersonAdded,
// ActionPersonChanged, ActionPersonRemoved), on the customer's Activity,
// which is how the business is told; nobody is emailed of it but the person
// invited.
//
// The owner signed in changes neither their own place, which another owner
// or staff change, nor the contact's, which the customer's form keeps: so a
// customer always keeps the contact as an account owner, and nobody takes
// away their own way in by mistake. Titles and firms are staff's to write,
// as the portal's dialog has neither.

// PeoplePerHour is how many people a customer's account owners may add in
// the portal in an hour, between them: more than a company setting up its
// account adds at once, and few enough that a session in the wrong hands
// cannot send the business's invitations to a list of addresses.
const PeoplePerHour = 10

// peopleWindow is the hour PeoplePerHour counts over.
const peopleWindow = time.Hour

// OwnPeople is the people of the customer whose address name is slug as the
// portal's People lists them to its account owners: as the customer knows
// each (models.Member.Known), the contact first and then by those names.
//
// Somebody an owner added is therefore what the owner called them until
// they come to the portal for this customer, and nothing is said of any
// other customer of theirs: an address the business knew already is
// answered for as one it did not, on adding them, on this list and on
// changing them. Once they come, they are who they say they are.
func (s *Service) OwnPeople(ctx context.Context, slug string) ([]Person, error) {
	c, err := find(ctx, s.db, slug, false)
	if err != nil {
		return nil, err
	}
	all, err := people.Of(ctx, s.db, c.ID)
	if err != nil {
		return nil, err
	}
	out, err := listPeople(ctx, s.db, c, people.Known(all))
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i] = toOwners(out[i])
	}
	return out, nil
}

// toOwners is p as the portal's People tells their customer's account owners
// of them (OwnPeople).
func toOwners(p Person) Person {
	if p.Membership.KnownByName() {
		p.Person, p.Also, p.Shared = p.Known(), nil, false
	}
	return p
}

// AddOwnPerson adds the person at in's address to the people of the customer
// whose address name is slug, as their account owner, by, adds them on the
// portal's People, and answers with them as OwnPeople lists them. It is
// AddPerson as the portal has it: in's title and firm are not read; an
// address that is somebody's already joins them as they are, as Add someone
// says, though the owner is told of them by the name typed; and somebody
// who can sign in is invited by an invitation that names by as the one who
// added them. Past PeoplePerHour in the last hour an add is refused; one
// refused for anything else does not count.
func (s *Service) AddOwnPerson(ctx context.Context, by audit.Actor, slug string, in PersonInput) (*Person, error) {
	in.Title, in.Firm = "", ""
	// The add is counted once, however many times the transaction is
	// tried, so that a retry does not spend the customer's allowance.
	taken := false
	out, err := s.addPerson(ctx, by, slug, in, adding{
		open: s.ownFor,
		already: func(m models.Member, _ *models.Customer) error {
			known := m.Known()
			return invalid("email", "%s is one of your people already.", named(&known))
		},
		owners: true,
		allow: func(c *models.Customer) error {
			if taken {
				return nil
			}
			if !s.limits.Take(fmt.Sprintf("portal-people:customer:%d", c.ID), PeoplePerHour, peopleWindow) {
				return apierr.RateLimited("%d people have been added to your account in the last hour. "+
					"Wait a while before adding anyone else.", PeoplePerHour)
			}
			taken = true
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	told := toOwners(*out)
	return &told, nil
}

// ChangeOwnPerson changes what the person with personID is at the customer
// whose address name is slug, as their account owner, by, signed in as the
// person with self, saves Edit on the portal's People, and answers with them
// as OwnPeople lists them. It is ChangePerson as the portal has it: what they
// can do, whether the invoices go to them, and their own switches; their
// title and firm stay as staff wrote them, and their address, as ever.
// renamedByOwner says what becomes of their name.
func (s *Service) ChangeOwnPerson(ctx context.Context, by audit.Actor, slug string, self, personID uint64,
	in PersonInput) (*Person, error) {
	in.Title, in.Firm = "", ""
	v, err := in.read()
	if err != nil {
		return nil, err
	}
	var out *Person
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := s.ownFor(ctx, tx, slug)
		if err != nil {
			return err
		}
		m, err := s.otherAt(ctx, tx, c, self, personID, false)
		if err != nil {
			return err
		}
		v.title, v.firm = m.Membership.Title, m.Person.Firm
		now := s.now()
		fields, err := s.renamedByOwner(ctx, tx, m, v, now)
		if err != nil {
			return err
		}
		out, err = s.placed(ctx, tx, by, c, m, v, in, fields, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	told := toOwners(*out)
	return &told, nil
}

// renamedByOwner gives m the name v says, through tx, at now, as an account
// owner of their customer types it, and names what changed.
//
// Their own name is changed only while they belong to this customer alone:
// one who belongs to another customer too, as a bookkeeper may, keeps the
// name they have there, which is not this customer's to change, and the
// owner is told so. Of one the customer knows by a name alone
// (models.Membership.KnownByName) that would say they are known elsewhere:
// what the customer calls them is always the owner's to change, and their
// own name changes with it when they belong here alone.
func (s *Service) renamedByOwner(ctx context.Context, tx *gorm.DB, m *models.Member, v placeInput, now time.Time,
) ([]string, error) {
	known := m.Known()
	name := cmp.Or(v.name, known.Email)
	if name == known.Name {
		return nil, nil
	}
	shared, err := sharedPeople(ctx, tx, m.Membership.CustomerID, []uint64{m.Person.ID})
	if err != nil {
		return nil, err
	}
	switch byName := m.Membership.KnownByName(); {
	case byName:
		m.Membership.KnownAs = name
		if shared[m.Person.ID] {
			return []string{"name"}, nil
		}
	case shared[m.Person.ID]:
		return nil, invalid("name", "%s belongs to other customers of %s too, so keeps the name they have there.",
			named(&m.Person), s.settings.Current().General.BusinessName)
	}
	if _, err := s.renamed(ctx, tx, m, v, now); err != nil {
		return nil, err
	}
	return []string{"name"}, nil
}

// RemoveOwnPerson takes the person with personID off the people of the
// customer whose address name is slug, as their account owner, by, signed
// in as the person with self, removes them in the portal's Edit: as
// RemovePerson does, which signs them out of it, stops its invoices going to
// their address, and closes the links they were sent. Their sign-in stays
// theirs, for any other customer they belong to.
func (s *Service) RemoveOwnPerson(ctx context.Context, by audit.Actor, slug string, self, personID uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := s.ownFor(ctx, tx, slug)
		if err != nil {
			return err
		}
		m, err := s.otherAt(ctx, tx, c, self, personID, true)
		if err != nil {
			return err
		}
		return s.takeOff(ctx, tx, by, c, m)
	})
}

// ownFor is the customer whose address name is slug, locked through tx, for
// a change its account owner makes to its people in the portal. One archived
// since they signed in is refused, as the portal says of a closed account.
func (s *Service) ownFor(ctx context.Context, tx *gorm.DB, slug string) (*models.Customer, error) {
	c, err := find(ctx, tx, slug, true)
	if err != nil {
		return nil, err
	}
	if c.Archived() {
		return nil, apierr.Conflict("This account is closed, so its people stay as they are.")
	}
	return c, nil
}

// otherAt is the person with personID among customer c's people, read
// through tx, for their account owner, signed in as the person with self, to
// change, or to take off when removing: somebody not among them is not
// found, and the owner themselves and the contact are refused, saying who
// changes them.
func (s *Service) otherAt(ctx context.Context, tx *gorm.DB, c *models.Customer, self, personID uint64,
	removing bool) (*models.Member, error) {
	business := s.settings.Current().General.BusinessName
	if personID == self {
		if removing {
			return nil, apierr.Conflict("You cannot remove yourself. Another account owner can, or %s.", business)
		}
		return nil, apierr.Conflict("You choose your own emails on Emails. What you can do is changed by another "+
			"account owner, or %s.", business)
	}
	m, err := memberAt(ctx, tx, c, personID)
	if err != nil {
		return nil, err
	}
	if m.Membership.Contact {
		return nil, apierr.Conflict("%s is your account's contact, so stays as they are. %s changes who the contact is.",
			named(&m.Person), business)
	}
	return m, nil
}
