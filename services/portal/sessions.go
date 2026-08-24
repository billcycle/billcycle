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

// start begins a session in tx for m, a person, on customer c, one of
// theirs, notes the visit, and returns it with the token for its cookie. A
// session the person asked to be kept signed in on this device for
// (remember) lasts as long as the settings keep a device signed in; any
// other, twelve hours (lasting).
func (s *Service) start(ctx context.Context, tx *gorm.DB, m *models.Member, c *models.Customer, client Client,
	remember bool, now time.Time) (*SignedIn, error) {
	token := utils.NewToken()
	sess := models.PortalSession{
		CustomerID: c.ID, PersonID: m.Person.ID, TokenHash: utils.HashToken(token),
		// Set here rather than left to GORM, which would take the wall
		// clock: the session's end is measured from it.
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(s.lasting(remember)), Remember: remember,
		IPAddress: utils.Truncate(client.IP, 45), UserAgent: utils.Truncate(client.UserAgent, 255),
	}
	if err := tx.WithContext(ctx).Create(&sess).Error; err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	if err := tx.WithContext(ctx).Model(&models.Person{}).Where("id = ?", m.Person.ID).
		UpdateColumn("signed_in_at", now).Error; err != nil {
		return nil, fmt.Errorf("note when they signed in: %w", err)
	}
	if err := visited(ctx, tx, &m.Membership, now); err != nil {
		return nil, err
	}
	m.Person.SignedInAt = &now
	return &SignedIn{
		Principal: Principal{Person: m.Person, Member: m.Membership, Customer: *c, Session: sess}, Token: token,
	}, nil
}

// visited notes, through q, that the person whose place at a customer m is
// used its portal at now, for the customer's page and the list's Portal
// column.
func visited(ctx context.Context, q *gorm.DB, m *models.Membership, now time.Time) error {
	if err := q.WithContext(ctx).Model(&models.Membership{}).Where("id = ?", m.ID).
		UpdateColumn("visited_at", now).Error; err != nil {
		return fmt.Errorf("note the visit: %w", err)
	}
	m.VisitedAt = &now
	return nil
}

// lasting is how long a session lasts from its last use, as the settings
// now have it: as long as they keep a device signed in, for a session on a
// device the person ticked as their own (remember), and twelve hours for one
// on a device nobody did.
func (s *Service) lasting(remember bool) time.Duration {
	if remember {
		return s.rules().StayFor
	}
	return unremembered
}

// ends is when sess ends: at its ExpiresAt, set when it was last used, or
// sooner, when the settings now keep a device signed in for less than they
// did then. Staff's view of the portal ends when its hour is up, whatever
// the settings say.
func (s *Service) ends(sess *models.PortalSession) time.Time {
	if sess.ViewerID != nil {
		return sess.ExpiresAt
	}
	if by := sess.LastSeenAt.Add(s.lasting(sess.Remember)); by.Before(sess.ExpiresAt) {
		return by
	}
	return sess.ExpiresAt
}

// CookieFor is how long the cookie of sess lasts from now, as it is written:
// as long as the settings keep a device signed in, for a session the person
// asked to be kept signed in on this device; for any other, nothing, which
// is a cookie that ends with the browser, the session ending sooner if the
// browser is kept open.
func (s *Service) CookieFor(sess *models.PortalSession) time.Duration {
	if !sess.Remember {
		return 0
	}
	return s.lasting(true)
}

// Authenticate finds who a portal cookie belongs to. A session ends as long
// after it was last used as it lasts (lasting), with its customer archived,
// and with its person no longer the customer's, or there as Email only,
// which cannot sign in. Staff's view of the portal ends when its hour is up,
// however it is used, and with the account of whoever is looking turned off.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	signIn := apierr.Unauthorized("Sign in to go on.")
	if token == "" || len(token) > maxToken {
		return nil, signIn
	}
	var sess models.PortalSession
	err := s.db.WithContext(ctx).Where("token_hash = ?", utils.HashToken(token)).First(&sess).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, signIn
	case err != nil:
		return nil, fmt.Errorf("read the session: %w", err)
	}
	now := s.now()
	if !now.Before(s.ends(&sess)) {
		if err := s.db.WithContext(ctx).Delete(&models.PortalSession{}, sess.ID).Error; err != nil {
			s.log.Warn("could not delete an ended portal session", "error", err)
		}
		return nil, signIn
	}
	var c models.Customer
	if err := s.db.WithContext(ctx).First(&c, sess.CustomerID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, signIn
		}
		return nil, fmt.Errorf("read the customer: %w", err)
	}
	if c.Archived() {
		if err := s.db.WithContext(ctx).Where("customer_id = ?", c.ID).Delete(&models.PortalSession{}).Error; err != nil {
			s.log.Warn("could not end an archived customer's portal sessions", "error", err)
		}
		return nil, signIn
	}
	m, err := people.At(ctx, s.db, c.ID, sess.PersonID)
	if err != nil {
		return nil, err
	}
	if m == nil || !CanSignIn(m.Membership.Role) {
		// Taking a person out of a customer, or making them Email only
		// there, ends their sessions on it; one that slipped past, started
		// meanwhile, ends here.
		if err := s.db.WithContext(ctx).Delete(&models.PortalSession{}, sess.ID).Error; err != nil {
			s.log.Warn("could not end the portal session of somebody no longer the customer's", "error", err)
		}
		return nil, signIn
	}
	if sess.ViewerID != nil {
		// Staff's view is a look, not a visit: its end stays where it was
		// set, and the contact's last visit stays theirs.
		ok, err := s.viewerAllowed(ctx, *sess.ViewerID)
		if err != nil {
			return nil, err
		}
		if !ok {
			if err := s.db.WithContext(ctx).Delete(&models.PortalSession{}, sess.ID).Error; err != nil {
				s.log.Warn("could not end a turned-off viewer's view of the portal", "error", err)
			}
			return nil, signIn
		}
		return &Principal{Person: m.Person, Member: m.Membership, Customer: c, Session: sess}, nil
	}
	renewed := now.Sub(sess.LastSeenAt) >= touchEvery
	if renewed {
		// Noting the visit can wait for a later request while SQLite is
		// busy with a long write, an import's, which would keep this
		// request waiting and then fail it; the session is renewed then.
		err := db.TryWrite(s.db, func(*gorm.DB) error { return s.touch(ctx, &sess, &m.Membership, now) })
		switch {
		case errors.Is(err, db.ErrBusy):
			renewed = false
		case err != nil:
			return nil, err
		}
	}
	return &Principal{Person: m.Person, Member: m.Membership, Customer: c, Session: sess, Renewed: renewed}, nil
}

// touch notes a session's use at now: it lasts from now as long as the
// settings now say (lasting), and the visit of its person, whose place at
// the customer m is, is now.
func (s *Service) touch(ctx context.Context, sess *models.PortalSession, m *models.Membership, now time.Time) error {
	expires := now.Add(s.lasting(sess.Remember))
	if err := s.db.WithContext(ctx).Model(&models.PortalSession{}).Where("id = ?", sess.ID).
		Updates(map[string]any{"last_seen_at": now, "expires_at": expires}).Error; err != nil {
		return fmt.Errorf("note the session's use: %w", err)
	}
	if err := visited(ctx, s.db, m, now); err != nil {
		return err
	}
	sess.LastSeenAt, sess.ExpiresAt = now, expires
	return nil
}

// SignOut ends the session, or staff's view of the portal, whose cookie
// holds token, whatever state it is in, and says whether it was a view that
// had not yet ended. It goes by the token alone, deleting without reading
// first: a session that could not be read when the request came in, the
// database failing then, must still end, or signing out would leave it
// working for whoever holds its token. No token is nothing to end.
func (s *Service) SignOut(ctx context.Context, token string) (bool, error) {
	if token == "" || len(token) > maxToken {
		return false, nil
	}
	hash := utils.HashToken(token)
	res := s.db.WithContext(ctx).Where("token_hash = ? AND viewer_id IS NOT NULL AND expires_at > ?", hash, s.now()).
		Delete(&models.PortalSession{})
	if res.Error != nil {
		return false, fmt.Errorf("end the session: %w", res.Error)
	}
	if res.RowsAffected > 0 {
		return true, nil
	}
	if err := s.db.WithContext(ctx).Where("token_hash = ?", hash).Delete(&models.PortalSession{}).Error; err != nil {
		return false, fmt.Errorf("end the session: %w", err)
	}
	return false, nil
}

// SigningIn is how p's person signs in, as Signing in shows it.
type SigningIn struct {
	// Email is the address links go to, which a password signs in with too.
	Email string
	// Password is whether they have a password, and PasswordAt when they
	// chose it, when that is known.
	Password   bool
	PasswordAt *time.Time
	// Sessions are where they are signed in, for whichever customer, the
	// latest used first, with those that have ended left out.
	Sessions []models.PortalSession
}

// SigningIn reads how p's person signs in. The person is read again, as a
// password may have come or gone since the session found them. Staff's
// views of the portal are not among the places the person is signed in.
func (s *Service) SigningIn(ctx context.Context, p *Principal) (*SigningIn, error) {
	var who models.Person
	if err := s.db.WithContext(ctx).First(&who, p.Person.ID).Error; err != nil {
		return nil, fmt.Errorf("read the person: %w", err)
	}
	var rows []models.PortalSession
	if err := s.db.WithContext(ctx).Where("person_id = ? AND viewer_id IS NULL", who.ID).
		Order("last_seen_at DESC").Order("id DESC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the sessions: %w", err)
	}
	now := s.now()
	live := rows[:0]
	for _, r := range rows {
		if now.Before(s.ends(&r)) {
			live = append(live, r)
		}
	}
	return &SigningIn{Email: who.Email, Password: who.PasswordHash != "", PasswordAt: passwordAt(&who), Sessions: live}, nil
}

// EndSession signs p's person out of another of their sessions. The one in
// use is ended by SignOut, which also clears its cookie; staff's views are
// none of theirs to end.
func (s *Service) EndSession(ctx context.Context, p *Principal, id uint64) error {
	if id == p.Session.ID {
		return apierr.Validation("That is the device you are using now: sign out to leave it.")
	}
	res := s.db.WithContext(ctx).Where("id = ? AND person_id = ? AND viewer_id IS NULL", id, p.Person.ID).
		Delete(&models.PortalSession{})
	if res.Error != nil {
		return fmt.Errorf("end the session: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return apierr.NotFound("That device is signed out already.")
	}
	return nil
}

// EndOthers signs p's person out everywhere but here, for every customer of
// theirs, and says how many sessions that ended. Sessions that had ended
// unseen are deleted with them and not counted, and ending none records
// nothing. Staff viewing the portal are not signed out: theirs is no session
// of the person's.
func (s *Service) EndOthers(ctx context.Context, p *Principal) (int, error) {
	now := s.now()
	n := 0
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var rows []models.PortalSession
		const others = "person_id = ? AND id <> ? AND viewer_id IS NULL"
		if err := tx.WithContext(ctx).Where(others, p.Person.ID, p.Session.ID).Find(&rows).Error; err != nil {
			return fmt.Errorf("read the sessions: %w", err)
		}
		if err := tx.WithContext(ctx).Where(others, p.Person.ID, p.Session.ID).Delete(&models.PortalSession{}).Error; err != nil {
			return fmt.Errorf("end the sessions: %w", err)
		}
		for _, r := range rows {
			if now.Before(s.ends(&r)) {
				n++
			}
		}
		if n == 0 {
			return nil
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: p.Actor(), Action: ActionSignedOutOthers, Details: map[string]any{"sessions": n},
			About: audit.Customer(p.Customer.ID),
		})
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}
