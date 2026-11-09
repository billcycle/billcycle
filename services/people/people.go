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

// Package people keeps who signs in to the portal, and is sent its emails,
// for each customer: a person once, by their address, whatever customers they
// belong to (models.Person), and their place at each (models.Membership).
//
// A customer's contact is always one of its people: an owner, marked as the
// contact. The customer's form is where the contact's name and address are
// typed, and an address is the contact of one customer at most, so the
// contact's person is named and written as that form has them, and a new
// address moves the contact to the person who has it (SetContact).
//
// What is done here is part of a change made elsewhere, a customer added or
// its contact changed, and is done in that change's transaction: so these
// are functions that take it, rather than a service of their own.
package people

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/utils"
)

// Find is the person whose address folds to key (utils.FoldEmail), or nil
// when nobody has it.
func Find(ctx context.Context, q *gorm.DB, key string) (*models.Person, error) {
	var p models.Person
	err := q.WithContext(ctx).Where("email_key = ?", key).Take(&p).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the person: %w", err)
	}
	return &p, nil
}

// Make is the person at email, however it is written, or one made there
// through tx, at now, named name, or by the address when name is blank, so
// that every person has something to be named by on a page. A person found
// keeps their name, which is theirs whichever customer adds them.
func Make(ctx context.Context, tx *gorm.DB, name, email string, now time.Time) (*models.Person, error) {
	email = strings.TrimSpace(email)
	key := utils.FoldEmail(email)
	if key == "" {
		return nil, errors.New("make a person: there is no address")
	}
	found, err := Find(ctx, tx, key)
	if err != nil || found != nil {
		return found, err
	}
	p := models.Person{Name: nameOr(name, email), Email: email, EmailKey: key, CreatedAt: now, UpdatedAt: now}
	if err := tx.WithContext(ctx).Create(&p).Error; err != nil {
		return nil, fmt.Errorf("make the person: %w", err)
	}
	return &p, nil
}

// nameOr is name as a person is named, or the address when it is blank.
func nameOr(name, email string) string {
	if name = strings.TrimSpace(name); name != "" {
		return name
	}
	return email
}

// Join adds p to the customer with customerID through tx, at now, as role
// (one of the models.Member constants), its contact when contact is set,
// added by the member of staff named by. A person belongs to a customer
// once: joining again is refused by the pair's unique index, which the
// error wraps.
func Join(ctx context.Context, tx *gorm.DB, customerID uint64, p *models.Person, role string, contact bool, by string,
	now time.Time) (*models.Membership, error) {
	m := models.Membership{
		CustomerID: customerID, PersonID: p.ID, Role: role, Contact: contact, AddedBy: by, CreatedAt: now, UpdatedAt: now,
	}
	if err := tx.WithContext(ctx).Create(&m).Error; err != nil {
		return nil, fmt.Errorf("add the person to the customer: %w", err)
	}
	return &m, nil
}

// Change saves through tx what m says its person is at their customer: their
// role, title and switches, whether they are the contact, and what the
// customer calls them, as changed at now.
func Change(ctx context.Context, tx *gorm.DB, m *models.Membership, now time.Time) error {
	m.UpdatedAt = now
	if err := tx.WithContext(ctx).Model(m).
		Select("role", "contact", "title", "receipts_off", "quotes_off", "reminders_off", "known_as", "updated_at").
		Updates(m).Error; err != nil {
		return fmt.Errorf("change what the person is at the customer: %w", err)
	}
	return nil
}

// Leave takes the person with personID out of the customer with customerID
// through tx, and signs them out of every session they have open on it,
// staff's views of it as them among them: that address no longer reaches the
// customer. Their sessions on other customers of theirs go on. One who does
// not belong is left as they are.
func Leave(ctx context.Context, tx *gorm.DB, customerID, personID uint64) error {
	if err := tx.WithContext(ctx).Where("customer_id = ? AND person_id = ?", customerID, personID).
		Delete(&models.Membership{}).Error; err != nil {
		return fmt.Errorf("take the person out of the customer: %w", err)
	}
	return SignOut(ctx, tx, customerID, personID)
}

// LetGo lets address go, through tx, at now, once it no longer reaches
// customer c: whoever is taken off c's people is off what c was sent too, as
// they are signed out of it. What is still open of c's stops going to it, and
// goes to the address to in its place, unless to is blank, as nothing took it
// (redirect); and the links to c's documents it was emailed are closed
// (links.Close). An address reaches c while it is one of c's people's, or one
// c's invoices go to, as c has them now, and then nothing changes. Whoever
// changes either calls it once the change is saved, for each address it may
// have let go.
func LetGo(ctx context.Context, tx *gorm.DB, c *models.Customer, address, to string, now time.Time) error {
	key := utils.FoldEmail(address)
	if still, err := reaches(ctx, tx, c, key); err != nil || still {
		return err
	}
	if err := redirect(ctx, tx, c, key, to); err != nil {
		return err
	}
	return links.Close(ctx, tx, c.ID, address, cmp.Or(to, c.Email), now)
}

// Reopened takes whoever was let go while inv was paid off where it goes, and
// saves it, both through tx. LetGo leaves a paid invoice's list as it is; one
// whose money went back to its payer is due again, and its reminders would go
// to them. Whoever was let go no longer reaches inv's customer and had their
// link to it closed (links.ClosedTo): another address staff sent it to stays.
// An invoice that is left with nobody goes where the customer's invoices go
// now.
func Reopened(ctx context.Context, tx *gorm.DB, inv *models.Invoice) error {
	gone, err := links.ClosedTo(ctx, tx, models.LinkInvoice, inv.ID)
	if err != nil || len(gone) == 0 {
		return err
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
		return fmt.Errorf("read whose invoice is due again: %w", err)
	}
	sendTo := make([]string, 0, len(inv.SendTo))
	for _, address := range inv.SendTo {
		key := utils.FoldEmail(address)
		still := !gone[key]
		if !still {
			if still, err = reaches(ctx, tx, &c, key); err != nil {
				return err
			}
		}
		if still {
			sendTo = append(sendTo, address)
		}
	}
	if len(sendTo) == len(inv.SendTo) {
		return nil
	}
	if len(sendTo) == 0 {
		sendTo = c.SendTo
	}
	inv.SendTo = sendTo
	if err := tx.WithContext(ctx).Model(inv).Select("send_to").Updates(inv).Error; err != nil {
		return fmt.Errorf("change where the invoice due again goes: %w", err)
	}
	return nil
}

// reaches is whether the address that folds to key reaches customer c, as
// LetGo says, read through tx.
func reaches(ctx context.Context, tx *gorm.DB, c *models.Customer, key string) (bool, error) {
	if slices.ContainsFunc(c.SendTo, func(a string) bool { return utils.FoldEmail(a) == key }) {
		return true, nil
	}
	var n int64
	who := tx.Model(&models.Person{}).Select("id").Where("email_key = ?", key)
	if err := tx.WithContext(ctx).Model(&models.Membership{}).Where("customer_id = ? AND person_id IN (?)", c.ID, who).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("find whether the address is still one of the customer's people's: %w", err)
	}
	return n > 0, nil
}

// redirect takes the address that folds to key off where customer c's open
// documents go, through tx: their invoices that are due, their drafts
// scheduled to be sent and their quotes waiting for an answer, as that is
// where BillCycle sends what it sends of them by itself, such as a reminder.
// The address to takes its place, once, unless it is blank; and one left with
// nobody goes where c's invoices go now, or for a quote where c's quotes do.
// A document paid, void or answered keeps its list, the record of where it
// went, until a paid invoice is due again (Reopened); and so does a draft
// nobody scheduled, as whoever sends it sees where it goes.
func redirect(ctx context.Context, tx *gorm.DB, c *models.Customer, key, to string) error {
	var (
		invoices []models.Invoice
		sends    []models.ScheduledSend
		quotes   []models.Quote
	)
	locked := func() *gorm.DB { return db.LockForUpdate(tx.WithContext(ctx)).Select("id", "send_to").Order("id") }
	scheduled := tx.Model(&models.ScheduledSend{}).Select("invoice_id")
	if err := locked().Where("customer_id = ? AND (status = ? OR id IN (?))", c.ID, models.InvoiceDue, scheduled).
		Find(&invoices).Error; err != nil {
		return fmt.Errorf("find the customer's open invoices: %w", err)
	}
	theirs := tx.Model(&models.Invoice{}).Select("id").Where("customer_id = ?", c.ID)
	if err := locked().Where("invoice_id IN (?)", theirs).Find(&sends).Error; err != nil {
		return fmt.Errorf("find the customer's scheduled sends: %w", err)
	}
	if err := locked().Where("customer_id = ? AND status = ?", c.ID, models.QuotePending).Find(&quotes).Error; err != nil {
		return fmt.Errorf("find the customer's open quotes: %w", err)
	}
	is := func(key string) func(string) bool {
		return func(a string) bool { return utils.FoldEmail(a) == key }
	}
	// change saves row's list, sendTo, without the address when it is in
	// it, or as orElse says when that leaves nobody there.
	change := func(row any, sendTo *[]string, orElse func() ([]string, error)) error {
		at := slices.IndexFunc(*sendTo, is(key))
		if at < 0 {
			return nil
		}
		if to != "" && !slices.ContainsFunc(*sendTo, is(utils.FoldEmail(to))) {
			(*sendTo)[at] = to
		}
		*sendTo = slices.DeleteFunc(*sendTo, is(key))
		if len(*sendTo) == 0 {
			var err error
			if *sendTo, err = orElse(); err != nil {
				return err
			}
		}
		if err := tx.WithContext(ctx).Model(row).Select("send_to").Updates(row).Error; err != nil {
			return fmt.Errorf("change where an open document goes: %w", err)
		}
		return nil
	}
	whereInvoicesGo := func() ([]string, error) { return c.SendTo, nil }
	whereQuotesGo := func() ([]string, error) {
		members, err := Of(ctx, tx, c.ID)
		return c.QuotesTo(members), err
	}
	for i := range invoices {
		if err := change(&invoices[i], &invoices[i].SendTo, whereInvoicesGo); err != nil {
			return err
		}
	}
	for i := range sends {
		if err := change(&sends[i], &sends[i].SendTo, whereInvoicesGo); err != nil {
			return err
		}
	}
	for i := range quotes {
		if err := change(&quotes[i], &quotes[i].SendTo, whereQuotesGo); err != nil {
			return err
		}
	}
	return nil
}

// SignOut signs the person with personID out of every session they have
// open on the customer with customerID, through tx, staff's views of it as
// them among them: for one who leaves it, or who stays only to get copies
// and so may no longer sign in. Their sessions on other customers of theirs
// go on.
func SignOut(ctx context.Context, tx *gorm.DB, customerID, personID uint64) error {
	if err := tx.WithContext(ctx).Where("customer_id = ? AND person_id = ?", customerID, personID).
		Delete(&models.PortalSession{}).Error; err != nil {
		return fmt.Errorf("sign the person out of the customer: %w", err)
	}
	return nil
}

// MembershipOf is the place of the person with personID at the customer with
// customerID, locked for the rest of q's transaction when lock is set, or
// nil when they do not belong.
func MembershipOf(ctx context.Context, q *gorm.DB, customerID, personID uint64, lock bool) (*models.Membership, error) {
	r := q.WithContext(ctx)
	if lock {
		r = db.LockForUpdate(r)
	}
	var m models.Membership
	err := r.Where("customer_id = ? AND person_id = ?", customerID, personID).Take(&m).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the person's place at the customer: %w", err)
	}
	return &m, nil
}

// ContactOf is the contact of the customer with customerID as one of its
// people, or nil for a customer with none, which only one without an address
// is.
func ContactOf(ctx context.Context, q *gorm.DB, customerID uint64) (*models.Member, error) {
	var m models.Membership
	err := q.WithContext(ctx).Where("customer_id = ? AND contact = ?", customerID, true).Take(&m).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the customer's contact: %w", err)
	}
	var p models.Person
	if err := q.WithContext(ctx).Take(&p, m.PersonID).Error; err != nil {
		return nil, fmt.Errorf("read the customer's contact: %w", err)
	}
	return &models.Member{Person: p, Membership: m}, nil
}

// At is the person with personID at the customer with customerID, with their
// place there, read through q, or nil when they are not one of the
// customer's people, or are no longer.
func At(ctx context.Context, q *gorm.DB, customerID, personID uint64) (*models.Member, error) {
	m, err := MembershipOf(ctx, q, customerID, personID, false)
	if err != nil || m == nil {
		return nil, err
	}
	var p models.Person
	err = q.WithContext(ctx).Where("id = ?", personID).Take(&p).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the person: %w", err)
	}
	return &models.Member{Person: p, Membership: *m}, nil
}

// CustomersOf is every customer the person with personID belongs to, read
// through q, by name: archived ones too, for the caller to tell apart.
func CustomersOf(ctx context.Context, q *gorm.DB, personID uint64) ([]models.Customer, error) {
	var out []models.Customer
	theirs := q.Model(&models.Membership{}).Select("customer_id").Where("person_id = ?", personID)
	if err := q.WithContext(ctx).Where("id IN (?)", theirs).Order("name_key").Order("id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("read the person's customers: %w", err)
	}
	return out, nil
}

// PlacesOf is every place the person with personID has, read through q, by
// the customer it is at.
func PlacesOf(ctx context.Context, q *gorm.DB, personID uint64) (map[uint64]models.Membership, error) {
	var places []models.Membership
	if err := q.WithContext(ctx).Where("person_id = ?", personID).Find(&places).Error; err != nil {
		return nil, fmt.Errorf("read the person's places: %w", err)
	}
	out := make(map[uint64]models.Membership, len(places))
	for _, m := range places {
		out[m.CustomerID] = m
	}
	return out, nil
}

// Place is one of a person's customers, with their place there.
type Place struct {
	Customer   models.Customer
	Membership models.Membership
}

// Elsewhere is, for each person with an ID in ids, the customers other than
// the one with customerID that they belong to, read through q, by name, with
// their place at each: whom else the people on one customer's People tab
// are there for. Archived customers are left out, as nobody signs in for
// them; a person with nowhere else is not in it.
func Elsewhere(ctx context.Context, q *gorm.DB, customerID uint64, ids []uint64) (map[uint64][]Place, error) {
	out := map[uint64][]Place{}
	if len(ids) == 0 {
		return out, nil
	}
	var places []models.Membership
	if err := q.WithContext(ctx).Where("person_id IN ? AND customer_id <> ?", ids, customerID).
		Find(&places).Error; err != nil {
		return nil, fmt.Errorf("read where the people are elsewhere: %w", err)
	}
	if len(places) == 0 {
		return out, nil
	}
	at := make([]uint64, 0, len(places))
	for _, m := range places {
		at = append(at, m.CustomerID)
	}
	var found []models.Customer
	if err := q.WithContext(ctx).Where("id IN ? AND archived_at IS NULL", at).Order("name_key").Order("id").
		Find(&found).Error; err != nil {
		return nil, fmt.Errorf("read where the people are elsewhere: %w", err)
	}
	for _, c := range found {
		for _, m := range places {
			if m.CustomerID == c.ID {
				out[m.PersonID] = append(out[m.PersonID], Place{Customer: c, Membership: m})
			}
		}
	}
	return out, nil
}

// Of is the people of the customer with customerID, each with their place
// there: the contact first, then by name.
func Of(ctx context.Context, q *gorm.DB, customerID uint64) ([]models.Member, error) {
	all, err := OfCustomers(ctx, q, []uint64{customerID})
	if err != nil {
		return nil, err
	}
	return all[customerID], nil
}

// OfCustomers is Of for each of the customers with ids at once, by customer:
// a customer with nobody is not in it.
func OfCustomers(ctx context.Context, q *gorm.DB, ids []uint64) (map[uint64][]models.Member, error) {
	out := map[uint64][]models.Member{}
	if len(ids) == 0 {
		return out, nil
	}
	var places []models.Membership
	if err := q.WithContext(ctx).Where("customer_id IN ?", ids).Find(&places).Error; err != nil {
		return nil, fmt.Errorf("read the customers' people: %w", err)
	}
	if len(places) == 0 {
		return out, nil
	}
	who := make([]uint64, 0, len(places))
	for _, m := range places {
		who = append(who, m.PersonID)
	}
	var found []models.Person
	if err := q.WithContext(ctx).Where("id IN ?", who).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("read the customers' people: %w", err)
	}
	byID := make(map[uint64]models.Person, len(found))
	for _, p := range found {
		byID[p.ID] = p
	}
	for _, m := range places {
		if p, ok := byID[m.PersonID]; ok {
			out[m.CustomerID] = append(out[m.CustomerID], models.Member{Person: p, Membership: m})
		}
	}
	for id := range out {
		slices.SortFunc(out[id], inOrder)
	}
	return out, nil
}

// Known is all, a customer's people, as the customer knows them
// (models.Member.Known), the contact first and then by those names: how the
// portal lists them to one another.
func Known(all []models.Member) []models.Member {
	out := make([]models.Member, 0, len(all))
	for _, m := range all {
		out = append(out, models.Member{Person: m.Known(), Membership: m.Membership})
	}
	slices.SortFunc(out, inOrder)
	return out
}

// inOrder is the order a customer's people come in: the contact first, then
// by name, whatever its case, then as they joined.
func inOrder(a, b models.Member) int {
	if a.Membership.Contact != b.Membership.Contact {
		if a.Membership.Contact {
			return -1
		}
		return 1
	}
	return cmp.Or(
		strings.Compare(utils.FoldName(a.Person.Name), utils.FoldName(b.Person.Name)),
		cmp.Compare(a.Membership.ID, b.Membership.ID),
	)
}

// SetContact makes the person at c's address its contact through tx, at now,
// as the customer's form has just saved it, which by, the member of staff
// named, did:
//
//   - The person is found by the address, or made there. Either way they are
//     named and written as c names its contact: by the address when c names
//     none.
//   - They belong to c as an owner, marked as its contact, joining when they
//     did not belong.
//   - A contact c had at another address is taken out of c, and signed out
//     of every session they had open on it: changing the address moves the
//     contact, and the old address stops reaching the customer, as it always
//     has. The links it was sent stop with it, and what is still open goes to
//     the new one instead, unless c's invoices still go to it (LetGo).
//
// What is so already is left as it is, so saving a form that changed nothing
// of the contact writes nothing.
func SetContact(ctx context.Context, tx *gorm.DB, c *models.Customer, by string, now time.Time) error {
	if c.EmailKey == "" {
		return errors.New("make the contact one of the customer's people: the customer has no address")
	}
	p, err := Make(ctx, tx, c.Contact, c.Email, now)
	if err != nil {
		return err
	}
	if name := nameOr(c.Contact, c.Email); p.Name != name || p.Email != c.Email {
		p.Name, p.Email, p.UpdatedAt = name, c.Email, now
		if err := tx.WithContext(ctx).Model(p).Select("name", "email", "updated_at").Updates(p).Error; err != nil {
			return fmt.Errorf("rename the contact: %w", err)
		}
	}
	m, err := MembershipOf(ctx, tx, c.ID, p.ID, false)
	if err != nil {
		return err
	}
	switch {
	case m == nil:
		if _, err := Join(ctx, tx, c.ID, p, models.MemberOwner, true, by, now); err != nil {
			return err
		}
	case !m.Contact || m.Role != models.MemberOwner:
		m.Contact, m.Role = true, models.MemberOwner
		if err := Change(ctx, tx, m, now); err != nil {
			return err
		}
	}
	var before []uint64
	if err := tx.WithContext(ctx).Model(&models.Membership{}).
		Where("customer_id = ? AND contact = ? AND person_id <> ?", c.ID, true, p.ID).
		Pluck("person_id", &before).Error; err != nil {
		return fmt.Errorf("read the customer's contact before: %w", err)
	}
	for _, id := range before {
		if err := Leave(ctx, tx, c.ID, id); err != nil {
			return err
		}
		var gone models.Person
		if err := tx.WithContext(ctx).Take(&gone, id).Error; err != nil {
			return fmt.Errorf("read the customer's contact before: %w", err)
		}
		if err := LetGo(ctx, tx, c, gone.Email, c.Email, now); err != nil {
			return err
		}
	}
	return nil
}
