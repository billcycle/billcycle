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
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/people"
)

// InviteFor is how long an invitation's link works, once: a week, as the
// contact did not ask for it and may open it days later. After that they
// ask for a link on the sign-in page, as anyone does.
const InviteFor = 7 * 24 * time.Hour

// The trail's names for what staff send a contact, on the customer's
// Activity: the invitation, and a sign-in link sent from the customer's
// form.
const (
	ActionInvited  = "portal.invited"
	ActionLinkSent = "portal.link_sent"
)

// Invite emails the contact of c, a customer being added, a link to sign in
// to the portal, as staff, by, ask with the new customer form's switch. It
// runs in tx, the transaction that adds the customer, so that a customer
// said to be invited always was, and one whose invitation could not be
// queued is not added either.
func (s *Service) Invite(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, now time.Time) error {
	m, err := contactOf(ctx, tx, c)
	if err != nil {
		return err
	}
	return s.InvitePerson(ctx, tx, by, c, m, now)
}

// InvitePerson emails m, one of the people of customer c, just added by by,
// a link to sign in to the portal: the invitation, which names c and opens
// it, whatever other customers the same sign-in has. It runs in tx, the
// transaction that adds them, so that a person said to be invited always
// was. Only somebody who can sign in is invited; one who only gets copies
// has no portal to come to, and asking is a mistake in the caller.
//
// One added by somebody at c, an account owner on the portal's People, is
// told so, as they did not hear of the business from its staff: the
// invitation names the owner as the one at c who added them (the template's
// added).
func (s *Service) InvitePerson(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, m *models.Member,
	now time.Time) error {
	if !CanSignIn(m.Membership.Role) {
		return errors.New("invite a person to the portal: they cannot sign in")
	}
	to := &linkTo{params: map[string]any{"added": by.Kind == models.ActorCustomer}}
	if err := s.queueLink(ctx, tx, &m.Person, c, models.SignInInvited, by.Name, to, false, now); err != nil {
		return err
	}
	if err := s.invited(ctx, tx, by, c, m, ActionInvited, nil, now); err != nil {
		return err
	}
	s.log.Info("invited to the portal", "customer", c.Slug, "contact", m.Membership.Contact)
	return nil
}

// SendLink emails the person with personID among the people of the customer
// whose address name is slug, or its contact when personID is 0, a link to
// sign in to the portal, as staff, by, send it from the customer's form or
// its People tab: the sign-in email, saying who sent it, which works once
// as long as one they ask for does (LinkFor), since they are most often on the
// phone, waiting for it. It answers with the customer as it then stands.
//
// An archived customer's people may not sign in, so none is sent them, nor
// one who only gets copies. Nor is one sent past the bound on links to one
// address that asking for them has, which keeps the button from filling
// anybody's inbox: the two count together.
func (s *Service) SendLink(ctx context.Context, by audit.Actor, slug string, personID uint64) (*models.Customer, error) {
	now := s.now()
	var out *models.Customer
	// The link is counted once, however many times the transaction is
	// tried, so that a retry does not spend the address's allowance.
	taken := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var c models.Customer
		err := db.LockForUpdate(tx.WithContext(ctx)).Where("slug = ?", slug).First(&c).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return apierr.NotFound("There is no customer %q.", slug)
		case err != nil:
			return fmt.Errorf("read the customer: %w", err)
		case c.Archived():
			return apierr.Conflict("%s is archived, so their contact cannot sign in to the portal. Bring them back first.", c.Name)
		}
		m, err := sentTo(ctx, tx, &c, personID)
		if err != nil {
			return err
		}
		if !taken {
			if !s.limits.Take("portal-link:email:"+m.Person.EmailKey, linksPerAddress, linkWindow) {
				return apierr.RateLimited("%d sign-in links have gone to %s in the last %d minutes. Wait a few minutes before sending another.",
					linksPerAddress, m.Person.Email, int(linkWindow/time.Minute))
			}
			taken = true
		}
		if err := s.queueLink(ctx, tx, &m.Person, &c, models.SignInSent, by.Name, nil, false, now); err != nil {
			return err
		}
		if err := s.invited(ctx, tx, by, &c, m, ActionLinkSent, nil, now); err != nil {
			return err
		}
		out = &c
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("sign-in link sent by staff", "customer", out.Slug)
	return out, nil
}

// sentTo is whom a way in to customer c's portal goes to, read through q:
// the person with personID among its people, or its contact when personID
// is 0 (contactOf).
func sentTo(ctx context.Context, q *gorm.DB, c *models.Customer, personID uint64) (*models.Member, error) {
	if personID == 0 {
		return contactOf(ctx, q, c)
	}
	return signerAt(ctx, q, c, personID)
}

// signerAt is the person with personID among customer c's people, read
// through q, who must be one who can sign in: somebody not among them is not
// found, and one who only gets copies is refused, as there is no portal of
// theirs to send them to or to see as them.
func signerAt(ctx context.Context, q *gorm.DB, c *models.Customer, personID uint64) (*models.Member, error) {
	m, err := people.At(ctx, q, c.ID, personID)
	switch {
	case err != nil:
		return nil, err
	case m == nil:
		return nil, apierr.NotFound("That person is not one of %s's people.", c.Name)
	case !CanSignIn(m.Membership.Role):
		return nil, apierr.Conflict("%s only gets copies by email, and cannot sign in.", m.Person.Named())
	}
	return m, nil
}

// contactOf is customer c's contact, read through q, as one of its people:
// whom staff's invitations and links go to. A customer with no address has
// none, and is refused as having nobody to send to.
func contactOf(ctx context.Context, q *gorm.DB, c *models.Customer) (*models.Member, error) {
	m, err := people.ContactOf(ctx, q, c.ID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, apierr.Conflict("%s has no email address, so nobody can sign in to their portal. Give them one first.",
			c.Name)
	}
	return m, nil
}

// invited records on m, the place at customer c of the person it went to,
// in tx, that staff sent them a way in at now, and on c's Activity which and
// to whom, as action, with more details when there is more to say of it.
func (s *Service) invited(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, m *models.Member,
	action string, more map[string]any, now time.Time) error {
	if err := tx.WithContext(ctx).Model(&models.Membership{}).Where("id = ?", m.Membership.ID).
		Update("invited_at", now).Error; err != nil {
		return fmt.Errorf("record the invitation: %w", err)
	}
	m.Membership.InvitedAt = &now
	// The contact is named as the contact, as the customer's form knows
	// them; anyone else as one of its people.
	who := "person"
	if m.Membership.Contact {
		who = "contact"
	}
	details := map[string]any{"name": c.Name, who: m.Person.Named(), "to": m.Person.Email}
	for k, v := range more {
		details[k] = v
	}
	return audit.Record(ctx, tx, now, audit.Event{Actor: by, Action: action, About: audit.Customer(c.ID), Details: details})
}
