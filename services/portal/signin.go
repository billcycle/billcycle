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
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/utils"
)

// SignInWithPassword checks an email and the password its contact chose, and
// starts a session.
//
// A wrong password counts towards the customer's lock; so does one for an
// address nobody has, towards a lock kept in memory, after a password check
// that takes as long as a real one. A contact who never chose a password is
// checked the same way, against none. Whichever it is, the answer is the
// same, and says nothing of who is a customer. That a customer is archived
// is said only to somebody who typed its password.
func (s *Service) SignInWithPassword(ctx context.Context, email, plain string, client Client) (*SignedIn, error) {
	email = strings.TrimSpace(email)
	if email == "" || len(email) > maxEmail || plain == "" || len(plain) > password.MaxLength {
		return nil, wrongPassword()
	}
	if err := s.tooManyFrom(client); err != nil {
		return nil, err
	}
	now := s.now()
	key := utils.FoldEmail(email)
	c, err := s.byEmail(ctx, key)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, s.refuseUnknown(ctx, key, plain, client, now)
	}
	if l := lockoutOf(c); l.Locked(now) {
		return nil, passwordLocked(l.LockedUntil)
	}
	// Wrong passwords the database could not count were counted in memory,
	// as those for an address nobody has are (failed), and lock alike.
	if l := s.unknown.Get(key); l.Locked(now) {
		return nil, passwordLocked(l.LockedUntil)
	}
	err = s.hasher.Check(ctx, plain, c.PortalPasswordHash)
	switch {
	case errors.Is(err, password.ErrMismatch):
		return nil, s.failed(ctx, c.ID, key, client)
	case errors.Is(err, password.ErrInvalidHash):
		s.log.Error("a customer's stored password hash cannot be read; they can still sign in with a link",
			"customer", c.Slug)
		return nil, wrongPassword()
	case err != nil:
		return nil, fmt.Errorf("check the password: %w", err)
	}
	if c.Archived() {
		return nil, archived()
	}

	// A hash made at less than today's cost is made again while the password
	// is at hand, the only time it is. Failing to is no reason to refuse.
	rehash := ""
	if password.NeedsRehash(c.PortalPasswordHash) {
		if h, err := s.hasher.Hash(ctx, plain); err == nil {
			rehash = h
		}
	}

	var out *SignedIn
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		cur, err := lockCustomer(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		// What was checked must still be what is there: a password changed
		// or taken away in the meantime signs nobody in.
		if cur == nil || cur.PortalPasswordHash != c.PortalPasswordHash {
			return wrongPassword()
		}
		if l := lockoutOf(cur); l.Locked(now) {
			return passwordLocked(l.LockedUntil)
		}
		if cur.Archived() {
			return archived()
		}
		updates := lockoutColumns(password.Lockout{})
		if rehash != "" {
			updates["portal_password_hash"] = rehash
		}
		if err := tx.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", cur.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("note the sign-in: %w", err)
		}
		cur.PortalFailedSignIns, cur.PortalFailedAt, cur.PortalLockedUntil = 0, nil, nil
		if rehash != "" {
			cur.PortalPasswordHash = rehash
		}
		in, err := s.start(ctx, tx, cur, client, now)
		out = in
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("signed in to the portal", "customer", out.Customer.Slug, "with", "a password")
	return out, nil
}

// refuseUnknown answers a password for an address nobody has as a wrong one
// would be answered, after as long as checking one takes, and counts it
// towards that address's lock.
func (s *Service) refuseUnknown(ctx context.Context, key, plain string, client Client, now time.Time) error {
	if l := s.unknown.Get(key); l.Locked(now) {
		return passwordLocked(l.LockedUntil)
	}
	if err := s.hasher.Check(ctx, plain, ""); !errors.Is(err, password.ErrMismatch) {
		return fmt.Errorf("check a password: %w", err)
	}
	s.countFrom(client)
	s.log.Warn("portal sign-in refused", "email", key, "known", false)
	if l, lockedNow := s.unknown.Fail(key, now); lockedNow {
		return passwordLocked(l.LockedUntil)
	}
	return wrongPassword()
}

// failed counts a wrong password against a customer and the network it came
// from, locking the password at the fifth in a row, and returns the answer.
//
// A count the database will not take is no reason to answer otherwise: a
// 500 here, where an address nobody has is refused as a wrong password,
// would tell anybody guessing, while writes fail, who is a customer. The
// wrong password is counted in memory instead, as one for an address nobody
// has is, and SignInWithPassword heeds that lock as well as the customer's.
func (s *Service) failed(ctx context.Context, id uint64, key string, client Client) error {
	s.countFrom(client)
	now := s.now()
	var answer error
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := lockCustomer(ctx, tx, id)
		if err != nil {
			return err
		}
		if c == nil {
			answer = wrongPassword()
			return nil
		}
		l, lockedNow := lockoutOf(c).Fail(now)
		if err := tx.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", c.ID).Updates(lockoutColumns(l)).Error; err != nil {
			return fmt.Errorf("count a wrong password: %w", err)
		}
		answer = wrongPassword()
		if lockedNow {
			answer = passwordLocked(l.LockedUntil)
			s.log.Warn("five wrong passwords in a row locked a customer's portal password", "customer", c.Slug,
				"until", l.LockedUntil)
			return nil
		}
		s.log.Warn("portal sign-in refused", "customer", c.Slug, "known", true, "in_a_row", l.Failures)
		return nil
	})
	if err != nil {
		s.log.Error("could not count a wrong password, so it is counted in memory", "email", key, "error", err)
		if l, lockedNow := s.unknown.Fail(key, now); lockedNow {
			return passwordLocked(l.LockedUntil)
		}
		return wrongPassword()
	}
	return answer
}

// lockoutOf reads a customer's portal password lock from their row.
func lockoutOf(c *models.Customer) password.Lockout {
	l := password.Lockout{Failures: c.PortalFailedSignIns}
	if c.PortalFailedAt != nil {
		l.LastFailed = *c.PortalFailedAt
	}
	if c.PortalLockedUntil != nil {
		l.LockedUntil = *c.PortalLockedUntil
	}
	return l
}

// lockoutColumns is a lockout as the row's columns, for an update.
func lockoutColumns(l password.Lockout) map[string]any {
	return map[string]any{
		"portal_failed_sign_ins": l.Failures,
		"portal_failed_at":       timeOrNil(l.LastFailed),
		"portal_locked_until":    timeOrNil(l.LockedUntil),
	}
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// tooManyFrom refuses, unchecked, a password or link from a network that has
// sent too many wrong ones lately.
func (s *Service) tooManyFrom(client Client) error {
	if client.IP != "" && s.limits.Full(networkKey(client), failuresPerNetwork, failureWindow) {
		return apierr.RateLimited("Too many wrong passwords or links have come from your network. Try again in a few minutes.")
	}
	return nil
}

// countFrom counts a wrong password, or a token that was never a link's,
// against the network it came from.
func (s *Service) countFrom(client Client) {
	if client.IP != "" {
		s.limits.Add(networkKey(client), failureWindow)
	}
}

// networkKey is the limiter's key for wrong passwords and links from a
// network.
func networkKey(client Client) string { return "portal-password:addr:" + client.IP }

// byEmail returns the customer whose contact's address folds to key, or nil.
func (s *Service) byEmail(ctx context.Context, key string) (*models.Customer, error) {
	var c models.Customer
	err := s.db.WithContext(ctx).Where("email_key = ?", key).First(&c).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the customer: %w", err)
	}
	return &c, nil
}

// lockCustomer reads a customer locked for the rest of tx, so that a sign-in
// and a change to them wait for each other; nil when there is none.
func lockCustomer(ctx context.Context, tx *gorm.DB, id uint64) (*models.Customer, error) {
	var c models.Customer
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).First(&c).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the customer: %w", err)
	}
	return &c, nil
}

// wrongPassword is the answer to an email and password that do not go
// together, whichever of the two is wrong.
func wrongPassword() error {
	return apierr.InvalidCredentials("That email and password do not match. Check both, or email yourself a sign-in link.")
}

// passwordLocked is the answer while a customer's password, or an address
// nobody has, is locked: until when, for the page to say. An emailed link
// still signs them in.
func passwordLocked(until time.Time) error {
	return apierr.AccountLocked("Five wrong passwords were typed in a row, so the password is locked for now. " +
		"An emailed sign-in link still works.").WithDetails(map[string]any{"until": until.UTC()})
}

// archived is the answer to the right password for a customer who is
// archived.
func archived() error {
	return apierr.Forbidden("This account is closed, so it can no longer be signed in to. Get in touch if that is a mistake.")
}
