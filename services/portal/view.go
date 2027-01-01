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
	"github.com/billcycle/billcycle/utils"
)

// ViewFor is how long staff's view of the portal lasts from when it starts,
// however it is used: long enough to walk a customer through what they see
// while they are on the phone, short enough that one left open on a shared
// screen soon closes.
const ViewFor = time.Hour

// HandOverFor is how long a view started where admin has an address of its
// own waits to be opened at the portal's: the moment a browser takes to go
// from the one to the other.
const HandOverFor = time.Minute

// ActionViewed is staff opening the portal as one of a customer's people
// sees it. The strip they see while they look says that the visit is
// logged; this is the entry, on the customer's Activity, naming whom they
// saw it as.
const ActionViewed = "portal.viewed"

// View starts a session for staff, by, from client, that sees the portal of
// the customer whose address name is slug as the person with personID among
// its people sees it, or as its contact when personID is 0 (viewedAs), and
// records on the customer's Activity that they looked. It answers with the
// session and the token for its cookie.
//
// The session is a row like the person's own, so that every portal page
// reads it the same way, their role included, marked with who is looking:
// Principal.Viewing is true for it, and the routes that change anything
// refuse it. It ends ViewFor after it starts, is not moved by use, and is no
// visit of the person's (Authenticate). An archived customer's portal is
// closed, to staff as to its people.
//
// It is for admin beside the portal, at one address, where the cookie admin's
// answer sets is the one the portal reads: the token never travels in an
// address, where a log, the history or a screen share could keep it. Admin at
// an address of its own hands the view over instead (HandOver).
func (s *Service) View(ctx context.Context, by audit.Actor, slug string, personID uint64, client Client) (*SignedIn, error) {
	return s.view(ctx, by, slug, personID, client, utils.HashToken)
}

// HandOver starts the view View does, for admin at an address of its own,
// from which no cookie reaches the portal. Its Token is not the session's but
// a ticket, for the browser to take to the portal, which opens the view with
// it once, within HandOverFor (TakeOver).
//
// The ticket travels in an address, after its "#", which a browser sends to
// no server but may keep in its history: it is worth nothing once used or a
// minute old, and it is no session's token at any time (ticketHash).
func (s *Service) HandOver(ctx context.Context, by audit.Actor, slug string, personID uint64, client Client) (*SignedIn, error) {
	return s.view(ctx, by, slug, personID, client, ticketHash)
}

// ticketHash is what a view is stored under until it is opened: its ticket's
// hash, marked with a letter no hash has, so that no cookie, whatever is put
// in it, is ever found to be the view's (Authenticate).
func ticketHash(ticket string) string { return "t" + utils.HashToken(ticket)[1:] }

// TakeOver opens the view ticket was given for, and answers with the token
// for its cookie, made now: the ticket opens it once. A view ends ViewFor
// after it was started, as any does.
func (s *Service) TakeOver(ctx context.Context, ticket string) (string, error) {
	token := utils.NewToken()
	// One statement, so that a ticket used twice at the same moment opens
	// one view.
	res := s.db.WithContext(ctx).Model(&models.PortalSession{}).
		Where("token_hash = ? AND viewer_id IS NOT NULL AND created_at > ?", ticketHash(ticket), s.now().Add(-HandOverFor)).
		Update("token_hash", utils.HashToken(token))
	if res.Error != nil {
		return "", fmt.Errorf("open the view: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return "", apierr.ViewExpired("A view opens once, within a minute of being started. Go back to admin and start it again.")
	}
	return token, nil
}

// view starts the view View and HandOver answer with, stored under the hash
// that hash makes of its token.
func (s *Service) view(ctx context.Context, by audit.Actor, slug string, personID uint64, client Client,
	hash func(string) string) (*SignedIn, error) {
	// Without a member of staff to mark it with, the session would be the
	// contact's own, which may change everything: refused outright, as a
	// mistake in the caller rather than anything the browser did.
	if by.Kind != models.ActorStaff || by.ID == nil {
		return nil, errors.New("view the portal: only a member of staff may")
	}
	now := s.now()
	var out *SignedIn
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var c models.Customer
		err := tx.WithContext(ctx).Where("slug = ?", slug).First(&c).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return apierr.NotFound("There is no customer %q.", slug)
		case err != nil:
			return fmt.Errorf("read the customer: %w", err)
		case c.Archived():
			return apierr.Conflict("%s is archived, so their portal is closed. Bring them back first.", c.Name)
		}
		m, err := viewedAs(ctx, tx, &c, personID)
		if err != nil {
			return err
		}
		token := utils.NewToken()
		viewer := *by.ID
		sess := models.PortalSession{
			CustomerID: c.ID, PersonID: m.Person.ID, TokenHash: hash(token),
			CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(ViewFor),
			IPAddress: utils.Truncate(client.IP, 45), UserAgent: utils.Truncate(client.UserAgent, 255),
			ViewerID: &viewer,
		}
		if err := tx.WithContext(ctx).Create(&sess).Error; err != nil {
			return fmt.Errorf("start the view: %w", err)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionViewed, About: audit.Customer(c.ID),
			Details: map[string]any{"name": c.Name, "person": m.Person.Named()},
		}); err != nil {
			return err
		}
		out = &SignedIn{Principal: Principal{Person: m.Person, Member: m.Membership, Customer: c, Session: sess}, Token: token}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("staff viewing the portal as a customer", "customer", out.Customer.Slug, "staff", *by.ID)
	return out, nil
}

// viewedAs is whom staff view customer c's portal as, read through q: the
// person with personID among its people, who must be one who can sign in, as
// there is nothing to see as one who cannot; or with none chosen, its
// contact, or for a customer with none, the first of its people by name who
// can sign in. A customer nobody can sign in for has no portal to see, and
// staff are told why: no address at all, or only people who get copies.
func viewedAs(ctx context.Context, q *gorm.DB, c *models.Customer, personID uint64) (*models.Member, error) {
	if personID != 0 {
		return signerAt(ctx, q, c, personID)
	}
	all, err := people.Of(ctx, q, c.ID)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if CanSignIn(all[i].Membership.Role) {
			return &all[i], nil
		}
	}
	if len(all) == 0 {
		return nil, apierr.Conflict("%s has no email address, so nobody can sign in to their portal. Give them one first.",
			c.Name)
	}
	return nil, apierr.Conflict("Everyone at %s only gets copies by email, so nobody can sign in to their portal.", c.Name)
}

// viewerAllowed is whether the member of staff with id may still look: a
// view ends with its viewer's account turned off, or gone, as their admin
// sessions do, rather than lasting out its hour.
func (s *Service) viewerAllowed(ctx context.Context, id uint64) (bool, error) {
	var st models.Staff
	err := s.db.WithContext(ctx).Select("id", "disabled").First(&st, id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("read who is viewing: %w", err)
	}
	return !st.Disabled, nil
}
