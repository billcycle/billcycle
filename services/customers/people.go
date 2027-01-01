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
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/people"
	portalsvc "github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/utils"
)

// What is done with a customer's people, on its People tab: a person added,
// what they are there changed, and a person taken off. Each is on the
// customer's Activity, as whoever did it, and nobody is emailed of it but
// the person invited.
const (
	ActionPersonAdded   = "customers.person_added"
	ActionPersonChanged = "customers.person_changed"
	ActionPersonRemoved = "customers.person_removed"
)

// Person is one of a customer's people as its People tab lists them: who
// they are and their place there; whether its invoices go to their address
// (the customer's SendTo), which is their Invoices; for one who can sign
// in, every other customer they sign in for with the same sign-in, by name,
// with their place at each, which is the tab's "Also pays for"; and whether
// they belong to another customer at all, archived or not, signing in there
// or not (Shared), whose name and firm are then theirs there too, which the
// portal's People leaves as they are.
type Person struct {
	models.Member
	Invoices bool
	Also     []people.Place
	Shared   bool
}

// PersonInput is a person as Add a person and Edit send them: their name,
// address and firm, which are theirs whichever customer has them; and what
// they are at this customer, their title, their role (one of the
// models.Member constants), and what they get by email. The address is only
// read when they are added, as it is who they are.
type PersonInput struct {
	Name  string
	Email string
	Title string
	Firm  string
	Role  string
	// Invoices puts their address among those the customer's invoices go
	// to; Receipts, Quotes and Reminders are their own switches there
	// (models.Membership).
	Invoices  bool
	Receipts  bool
	Quotes    bool
	Reminders bool
}

// placeInput is a PersonInput as it is kept, once read.
type placeInput struct {
	name, title, firm, role string
}

// read is in as it is kept, or the field that is wrong.
func (in PersonInput) read() (placeInput, error) {
	name, err := text("name", in.Name, maxText, "")
	if err != nil {
		return placeInput{}, err
	}
	title, err := text("title", in.Title, maxText, "")
	if err != nil {
		return placeInput{}, err
	}
	firm, err := text("firm", in.Firm, maxText, "")
	if err != nil {
		return placeInput{}, err
	}
	if !portalsvc.IsRole(in.Role) {
		return placeInput{}, invalid("role", "Choose what they can do.")
	}
	return placeInput{name: name, title: title, firm: firm, role: in.Role}, nil
}

// People is the customer whose address name is slug, with its people as its
// People tab lists them: the contact first, then by name.
func (s *Service) People(ctx context.Context, slug string) (*models.Customer, []Person, error) {
	c, err := find(ctx, s.db, slug, false)
	if err != nil {
		return nil, nil, err
	}
	all, err := people.Of(ctx, s.db, c.ID)
	if err != nil {
		return nil, nil, err
	}
	listed, err := listPeople(ctx, s.db, c, all)
	if err != nil {
		return nil, nil, err
	}
	return c, listed, nil
}

// listPeople is all, customer c's people, as its People tab lists them, read
// through q. Where else each signs in is read for those who sign in here
// alone, and only those places that sign in count: somebody who only gets
// copies from another customer does not sign in for it.
func listPeople(ctx context.Context, q *gorm.DB, c *models.Customer, all []models.Member) ([]Person, error) {
	var signers, ids []uint64
	for _, m := range all {
		ids = append(ids, m.Person.ID)
		if portalsvc.CanSignIn(m.Membership.Role) {
			signers = append(signers, m.Person.ID)
		}
	}
	elsewhere, err := people.Elsewhere(ctx, q, c.ID, signers)
	if err != nil {
		return nil, err
	}
	shared, err := sharedPeople(ctx, q, c.ID, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Person, 0, len(all))
	for _, m := range all {
		p := Person{
			Member: m, Invoices: slices.ContainsFunc(c.SendTo, sameAddress(m.Person.Email)), Shared: shared[m.Person.ID],
		}
		for _, pl := range elsewhere[m.Person.ID] {
			if portalsvc.CanSignIn(pl.Membership.Role) {
				p.Also = append(p.Also, pl)
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// AddPerson adds the person at in's address to the people of the customer
// whose address name is slug, as staff, by, add them on its People tab, and
// answers with them as the tab lists them.
//
// An address that is somebody's already, as a bookkeeper's who signs in for
// other customers is, adds this customer to that person's sign-in without
// asking: their name, firm, password and devices stay theirs, and only what
// they are here is in's. Anybody new is made with in's name and firm. One
// who is among the customer's people already is refused, naming them.
//
// Somebody who can sign in is invited, in the same transaction, by the
// invitation that names the customer and opens it, and is only added by a
// role that gives sign-ins (Who.SignIns); one who only gets copies is sent
// nothing, and is added by whoever changes customers. An archived customer
// takes nobody, as nobody signs in for it.
func (s *Service) AddPerson(ctx context.Context, by Who, slug string, in PersonInput) (*Person, error) {
	if !by.SignIns && portalsvc.CanSignIn(in.Role) {
		return nil, notTheirs("role", "Only Admins and Billing can give somebody a sign-in to the portal.")
	}
	return s.addPerson(ctx, by.Actor, slug, in, adding{
		open: s.openFor,
		already: func(m models.Member, c *models.Customer) error {
			return invalid("email", "%s is one of %s's people already.", named(&m.Person), c.Name)
		},
	})
}

// notTheirs is the refusal of a change that takes a role to make the member of
// staff making it does not have, naming the field that asks for it, which
// the form shows it under.
func notTheirs(field, format string, args ...any) error {
	return apierr.Forbidden(format, args...).WithDetails(map[string]any{"field": field})
}

// adding is what adding a person differs in, between staff's People tab and
// the portal's People: open reads and locks the customer they are added to,
// refusing one that takes nobody; already refuses an address that is one of
// its people already; owners is whether one of its account owners adds them,
// and so knows them by the name typed (models.Membership.KnownAs); and
// allow, when there is one, is asked last, once everything else has gone
// through, so that an add refused for anything else does not count against
// it, and its refusal undoes the rest. It is asked as often as the
// transaction is tried.
type adding struct {
	open    func(ctx context.Context, tx *gorm.DB, slug string) (*models.Customer, error)
	already func(m models.Member, c *models.Customer) error
	owners  bool
	allow   func(c *models.Customer) error
}

// addPerson adds the person at in's address to the people of the customer
// whose address name is slug, as by adds them, as AddPerson says, by the
// rules how gives.
func (s *Service) addPerson(ctx context.Context, by audit.Actor, slug string, in PersonInput, how adding,
) (*Person, error) {
	v, err := in.read()
	if err != nil {
		return nil, err
	}
	email, err := address("email", in.Email)
	if err != nil {
		return nil, err
	}
	if email == "" {
		return nil, invalid("email", "Type their email address.")
	}
	if portalsvc.CanSignIn(v.role) && s.inviter == nil {
		return nil, errors.New("add a person: the service has no inviter")
	}
	var out *Person
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := how.open(ctx, tx, slug)
		if err != nil {
			return err
		}
		now := s.now()
		p, err := people.Find(ctx, tx, utils.FoldEmail(email))
		if err != nil {
			return err
		}
		if p != nil {
			there, err := people.MembershipOf(ctx, tx, c.ID, p.ID, false)
			if err != nil {
				return err
			}
			if there != nil {
				return how.already(models.Member{Person: *p, Membership: *there}, c)
			}
		}
		if p == nil {
			if p, err = s.makePerson(ctx, tx, v, email, now); err != nil {
				return err
			}
		}
		place, err := people.Join(ctx, tx, c.ID, p, v.role, false, by.Name, now)
		if err != nil {
			return err
		}
		m := &models.Member{Person: *p, Membership: *place}
		place.Title, place.ReceiptsOff, place.QuotesOff, place.RemindersOff = v.title, !in.Receipts, !in.Quotes, !in.Reminders
		if how.owners {
			place.KnownAs = cmp.Or(v.name, p.EmailKey)
		}
		if err := people.Change(ctx, tx, place, now); err != nil {
			return err
		}
		m.Membership = *place
		if _, err := s.sendInvoices(ctx, tx, c, m.Known().Email, in.Invoices, now); err != nil {
			return err
		}
		if portalsvc.CanSignIn(v.role) {
			if err := s.inviter.InvitePerson(ctx, tx, by, c, m, now); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionPersonAdded, About: audit.Customer(c.ID),
			Details: map[string]any{"name": c.Name, "person": named(p), "role": v.role},
		}); err != nil {
			return err
		}
		if how.allow != nil {
			if err := how.allow(c); err != nil {
				return err
			}
		}
		out, err = s.asListed(ctx, tx, c, m)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("person added to a customer", "customer", slug, "role", out.Membership.Role, "by", by.Name)
	return out, nil
}

// makePerson makes the person at email through tx, at now, named and of the
// firm v says.
func (s *Service) makePerson(ctx context.Context, tx *gorm.DB, v placeInput, email string, now time.Time,
) (*models.Person, error) {
	p, err := people.Make(ctx, tx, v.name, email, now)
	if err != nil {
		return nil, err
	}
	if v.firm != "" {
		p.Firm = v.firm
		if err := tx.WithContext(ctx).Model(p).Update("firm", v.firm).Error; err != nil {
			return nil, fmt.Errorf("name the person's firm: %w", err)
		}
	}
	return p, nil
}

// ChangePerson changes what the person with personID is at the customer
// whose address name is slug, as staff, by, save Edit on its People tab, and
// answers with them as the tab lists them. Nothing is written, nor recorded,
// when nothing changed.
//
// Their name and firm are theirs, whichever customer has them, and are
// changed for all of them; but a contact's name is the one their customer's
// form gives them, and is changed there. Their address is who they are, and
// stays. The contact stays an account owner, as somebody is always in
// charge of a customer; one made Email only is signed out of it, as they can
// no longer sign in for it. A role there that allows anything theirs does
// not is only given by a role that gives sign-ins (Who.SignIns).
func (s *Service) ChangePerson(ctx context.Context, by Who, slug string, personID uint64, in PersonInput,
) (*Person, error) {
	v, err := in.read()
	if err != nil {
		return nil, err
	}
	var out *Person
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := s.openFor(ctx, tx, slug)
		if err != nil {
			return err
		}
		m, err := memberAt(ctx, tx, c, personID)
		if err != nil {
			return err
		}
		if m.Membership.Contact && v.role != models.MemberOwner {
			return invalid("role", "%s is the contact, so stays an account owner.", named(&m.Person))
		}
		if !by.SignIns && portalsvc.Raises(m.Membership.Role, v.role) {
			return notTheirs("role", "Only Admins and Billing can let %s do more in the portal than now.", named(&m.Person))
		}
		now := s.now()
		fields, err := s.renamed(ctx, tx, m, v, now)
		if err != nil {
			return err
		}
		if slices.Contains(fields, "name") && m.Membership.KnownAs != "" {
			if err := s.knownAs(ctx, tx, m); err != nil {
				return err
			}
		}
		out, err = s.placed(ctx, tx, by.Actor, c, m, v, in, fields, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// knownAs has the customer know m, whom an account owner of theirs added and
// staff have just given another name, by that name too, read through tx,
// while they belong to this customer alone: the one name is then theirs and
// the customer's. The name of one who belongs to another customer as well
// is not told to this one by changing it here.
func (s *Service) knownAs(ctx context.Context, tx *gorm.DB, m *models.Member) error {
	shared, err := sharedPeople(ctx, tx, m.Membership.CustomerID, []uint64{m.Person.ID})
	if err != nil {
		return err
	}
	if !shared[m.Person.ID] {
		m.Membership.KnownAs = m.Person.Name
	}
	return nil
}

// placed makes m, one of customer c's people, what v and in say they are
// there, through tx, at now, after their name and firm, whose changes
// fields names already: their role and title, whether the invoices go to
// them, and their own switches. When anything changed it is saved and
// recorded as by's (changed). It answers with them as the People tab lists
// them.
func (s *Service) placed(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, m *models.Member,
	v placeInput, in PersonInput, fields []string, now time.Time) (*Person, error) {
	place := &m.Membership
	before := *place
	place.Role, place.Title = v.role, v.title
	place.ReceiptsOff, place.QuotesOff, place.RemindersOff = !in.Receipts, !in.Quotes, !in.Reminders
	if place.Role != before.Role {
		fields = append(fields, "role")
	}
	if place.Title != before.Title {
		fields = append(fields, "title")
	}
	sent, err := s.sendInvoices(ctx, tx, c, m.Known().Email, in.Invoices, now)
	if err != nil {
		return nil, err
	}
	if sent || place.ReceiptsOff != before.ReceiptsOff || place.QuotesOff != before.QuotesOff ||
		place.RemindersOff != before.RemindersOff {
		fields = append(fields, "emails")
	}
	if len(fields) > 0 {
		if err := s.changed(ctx, tx, by, c, m, before, fields, now); err != nil {
			return nil, err
		}
	}
	return s.asListed(ctx, tx, c, m)
}

// changed saves what m is at customer c now, through tx, at now, after
// staff, by, changed the fields named, and records it; one who was able to
// sign in and is now Email only is signed out of c.
func (s *Service) changed(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, m *models.Member,
	before models.Membership, fields []string, now time.Time) error {
	if err := people.Change(ctx, tx, &m.Membership, now); err != nil {
		return err
	}
	if portalsvc.CanSignIn(before.Role) && !portalsvc.CanSignIn(m.Membership.Role) {
		if err := people.SignOut(ctx, tx, c.ID, m.Person.ID); err != nil {
			return err
		}
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionPersonChanged, About: audit.Customer(c.ID),
		Details: map[string]any{"name": c.Name, "person": named(&m.Person), "role": m.Membership.Role, "fields": fields},
	}); err != nil {
		return err
	}
	s.log.Info("person changed at a customer", "customer", c.Slug, "fields", fields, "by", by.Name)
	return nil
}

// renamed gives m's person the name and firm v says, through tx, at now, and
// names which changed. A contact's name is refused here, as their customer's
// form names them, and saving it there names them again.
func (s *Service) renamed(ctx context.Context, tx *gorm.DB, m *models.Member, v placeInput, now time.Time,
) ([]string, error) {
	p := &m.Person
	name := cmp.Or(v.name, p.Email)
	var fields []string
	if name != p.Name {
		var theirs models.Customer
		err := tx.WithContext(ctx).Where("id IN (?)", tx.Model(&models.Membership{}).Select("customer_id").
			Where("person_id = ? AND contact = ?", p.ID, true)).Limit(1).Find(&theirs).Error
		switch {
		case err != nil:
			return nil, fmt.Errorf("find whose contact the person is: %w", err)
		case theirs.ID != 0:
			return nil, invalid("name", "%s is the contact of %s, whose form gives their name. Change it there.",
				named(p), theirs.Name)
		}
		fields = append(fields, "name")
	}
	if v.firm != p.Firm {
		fields = append(fields, "firm")
	}
	if len(fields) == 0 {
		return nil, nil
	}
	p.Name, p.Firm, p.UpdatedAt = name, v.firm, now
	if err := tx.WithContext(ctx).Model(p).Select("name", "firm", "updated_at").Updates(p).Error; err != nil {
		return nil, fmt.Errorf("rename the person: %w", err)
	}
	return fields, nil
}

// RemovePerson takes the person with personID off the people of the
// customer whose address name is slug, as staff, by, remove them in Edit:
// they are signed out of it, and its invoices stop going to their address,
// though the last address left goes back to the contact's, as invoices go
// somewhere. The links to its documents emailed to them stop opening them,
// and what is still open of its goes to them no longer (people.LetGo), so no
// fresh ones are sent. The person stays, with their sign-in, for any other
// customer they belong to. The contact is not removed: changing the address
// on the customer's form moves it.
func (s *Service) RemovePerson(ctx context.Context, by audit.Actor, slug string, personID uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := s.openFor(ctx, tx, slug)
		if err != nil {
			return err
		}
		m, err := memberAt(ctx, tx, c, personID)
		if err != nil {
			return err
		}
		if m.Membership.Contact {
			return apierr.Conflict("%s is the contact of %s, so stays. Change the email on its form to make somebody else the contact.",
				named(&m.Person), c.Name)
		}
		return s.takeOff(ctx, tx, by, c, m)
	})
}

// takeOff takes m off customer c's people through tx, as by takes them off,
// as RemovePerson says: signed out of it, its invoices no longer going to
// their address, the links they were sent closed, and recorded.
func (s *Service) takeOff(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, m *models.Member,
) error {
	if err := people.Leave(ctx, tx, c.ID, m.Person.ID); err != nil {
		return err
	}
	now := s.now()
	if i := slices.IndexFunc(c.SendTo, sameAddress(m.Person.Email)); i >= 0 {
		c.SendTo = slices.Delete(c.SendTo, i, i+1)
		if len(c.SendTo) == 0 && c.Email != "" {
			c.SendTo = []string{c.Email}
		}
		if err := saveSendTo(ctx, tx, c, now); err != nil {
			return err
		}
	}
	if err := people.LetGo(ctx, tx, c, m.Person.Email, "", now); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionPersonRemoved, About: audit.Customer(c.ID),
		Details: map[string]any{"name": c.Name, "person": named(&m.Person), "role": m.Membership.Role},
	}); err != nil {
		return err
	}
	s.log.Info("person removed from a customer", "customer", c.Slug, "by", by.Name)
	return nil
}

// openFor is the customer whose address name is slug, locked through tx, for
// a change to its people: an archived one's are left as they are.
func (s *Service) openFor(ctx context.Context, tx *gorm.DB, slug string) (*models.Customer, error) {
	c, err := find(ctx, tx, slug, true)
	if err != nil {
		return nil, err
	}
	if c.Archived() {
		return nil, apierr.Conflict("%s is archived, so their people stay as they are. Bring them back first.", c.Name)
	}
	return c, nil
}

// memberAt is the person with personID among customer c's people, read
// through tx, or not found.
func memberAt(ctx context.Context, tx *gorm.DB, c *models.Customer, personID uint64) (*models.Member, error) {
	m, err := people.At(ctx, tx, c.ID, personID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, apierr.NotFound("That person is not one of %s's people.", c.Name)
	}
	return m, nil
}

// sendInvoices puts email among the addresses customer c's invoices go to,
// or takes it off, as on says, through tx, at now, and says whether that
// changed them. Past the most addresses an invoice goes to, one more is
// refused; and the last address stays, as invoices go somewhere.
func (s *Service) sendInvoices(ctx context.Context, tx *gorm.DB, c *models.Customer, email string, on bool,
	now time.Time) (bool, error) {
	i := slices.IndexFunc(c.SendTo, sameAddress(email))
	switch {
	case on == (i >= 0):
		return false, nil
	case on && len(c.SendTo) >= models.MaxSendTo:
		return false, invalid("invoices", "Invoices can go to %d addresses at most.", models.MaxSendTo)
	case on:
		c.SendTo = append(c.SendTo, email)
	case len(c.SendTo) == 1:
		return false, invalid("invoices", "Invoices go to one address at least, so %s stays while it is the only one.", email)
	default:
		c.SendTo = slices.Delete(c.SendTo, i, i+1)
	}
	return true, saveSendTo(ctx, tx, c, now)
}

// saveSendTo saves where customer c's invoices go, through tx, at now.
func saveSendTo(ctx context.Context, tx *gorm.DB, c *models.Customer, now time.Time) error {
	c.UpdatedAt = now
	if err := tx.WithContext(ctx).Model(c).Select("send_to", "updated_at").Updates(c).Error; err != nil {
		return fmt.Errorf("change where the invoices go: %w", err)
	}
	return nil
}

// letGo lets each address in before go, where customer c's invoices went
// until the change just saved through tx, at now, that no longer reaches c
// (people.LetGo): one of c's people stays. Nothing takes its place; where a
// new contact's address took the one before's, SetContact has let that go.
func letGo(ctx context.Context, tx *gorm.DB, c *models.Customer, before []string, now time.Time) error {
	for _, address := range before {
		if err := people.LetGo(ctx, tx, c, address, "", now); err != nil {
			return err
		}
	}
	return nil
}

// asListed is m, one of customer c's people, as its People tab lists them,
// read through tx.
func (s *Service) asListed(ctx context.Context, tx *gorm.DB, c *models.Customer, m *models.Member) (*Person, error) {
	all, err := listPeople(ctx, tx, c, []models.Member{*m})
	if err != nil {
		return nil, err
	}
	return &all[0], nil
}

// sharedPeople is which of the people with ids belong to a customer other
// than the one with customerID too, archived or not, read through q: whose
// name and firm are theirs there as well. Every customer has its contact
// among its people, so ids is never empty.
func sharedPeople(ctx context.Context, q *gorm.DB, customerID uint64, ids []uint64) (map[uint64]bool, error) {
	out := map[uint64]bool{}
	var shared []uint64
	if err := q.WithContext(ctx).Model(&models.Membership{}).Where("person_id IN ? AND customer_id <> ?", ids, customerID).
		Pluck("person_id", &shared).Error; err != nil {
		return nil, fmt.Errorf("read who belongs to other customers: %w", err)
	}
	for _, id := range shared {
		out[id] = true
	}
	return out, nil
}

// sameAddress is whether an address is email, whatever its case.
func sameAddress(email string) func(string) bool {
	return func(a string) bool { return strings.EqualFold(a, email) }
}

// named is how p is named in the trail and in what staff are told: by their
// name, or by their address when that is all they have.
func named(p *models.Person) string {
	return cmp.Or(p.Named(), p.Email)
}
