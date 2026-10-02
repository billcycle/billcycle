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

package staff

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
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/password"
)

// SignedIn is a new session and the token for its cookie.
type SignedIn struct {
	Principal
	Token string
}

// SignIn checks a username and password and starts a session. A username
// with a local account is checked here; any other is the directory's while
// it is on (signInWithDirectory). While two-step sign-in is on, the session
// may do nothing until the code is typed, or two-step is set up, which is
// when the sign-in is noted and the account's lock lifts (TypeCode).
//
// A wrong password counts towards the account's lock; so does one for a
// username nobody has, towards a lock kept in memory, after a password check
// that takes as long as a real one. Either way the answer is the same, and
// says nothing of who has an account. Whether an account is turned off is
// said only to somebody who typed its password.
func (s *Service) SignIn(ctx context.Context, username, plain string, client Client) (*SignedIn, error) {
	username = NormalizeUsername(username)
	if username == "" || len(username) > maxUsername || plain == "" || len(plain) > password.MaxLength {
		return nil, s.wrongPassword()
	}
	if err := s.tooManyFrom(client); err != nil {
		return nil, err
	}
	now := s.now()
	a, err := s.byUsername(ctx, username)
	if err != nil {
		return nil, err
	}
	if a == nil || a.Source == models.SourceDirectory {
		return s.signInWithDirectory(ctx, a, username, plain, client, now)
	}
	if l := lockoutOf(a); l.Locked(now) {
		return nil, s.accountLocked(l.LockedUntil)
	}
	// Wrong passwords the database could not count were counted in memory,
	// as those for a username nobody has are (failed), and lock alike.
	if l := s.unknown.Get(username); l.Locked(now) {
		return nil, s.accountLocked(l.LockedUntil)
	}

	// An account has one password that works at a time: setting a temporary
	// one cleared its own.
	temporary := a.TemporaryHash != ""
	hash := a.PasswordHash
	if temporary {
		hash = a.TemporaryHash
	}
	err = s.check(ctx, plain, hash)
	switch {
	case errors.Is(err, password.ErrMismatch):
		return nil, s.failed(ctx, a.ID, username, client)
	case errors.Is(err, password.ErrInvalidHash):
		s.log.Error("a stored password hash cannot be read; set a temporary password for the account", "username", a.Username)
		return nil, s.wrongPassword()
	case err != nil:
		return nil, fmt.Errorf("check the password: %w", err)
	}
	if a.Disabled {
		return nil, apierr.Forbidden("This account is turned off. An Admin can turn it on again in Settings › Team.")
	}
	if temporary && (a.TemporaryUsedAt != nil || a.TemporaryExpiresAt == nil || !now.Before(*a.TemporaryExpiresAt)) {
		return nil, temporaryExpired(a)
	}

	// A hash made at less than today's cost is made again while the password
	// is at hand, the only time it is. Failing to is no reason to refuse.
	rehash := ""
	if !temporary && password.NeedsRehash(a.PasswordHash) {
		if h, err := s.hash(ctx, plain); err == nil {
			rehash = h
		}
	}

	var out *SignedIn
	lasts, twoStep := s.policy().SessionLasts, s.policy().TwoStep
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		cur, err := lockStaff(ctx, tx, a.ID)
		if err != nil {
			return err
		}
		// What was checked must still be what is there: a password changed,
		// or a temporary one used, in the meantime does not sign anybody in.
		if cur.PasswordHash != a.PasswordHash || cur.TemporaryHash != a.TemporaryHash {
			return s.wrongPassword()
		}
		if temporary && cur.TemporaryUsedAt != nil {
			return temporaryExpired(cur)
		}
		if l := lockoutOf(cur); l.Locked(now) {
			return s.accountLocked(l.LockedUntil)
		}
		if cur.Disabled {
			return apierr.Forbidden("This account is turned off. An Admin can turn it on again in Settings › Team.")
		}
		// The password alone lets nobody in while two-step sign-in is on:
		// the lock stays as it is, as the code is still to come.
		updates := map[string]any{"updated_at": now}
		if !twoStep {
			updates = signedInColumns(now)
		}
		if rehash != "" {
			updates["password_hash"] = rehash
		}
		if temporary {
			updates["temporary_used_at"] = now
		}
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", cur.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("note the sign-in: %w", err)
		}
		sess, token, err := startSession(ctx, tx, cur.ID, client, now, lasts, models.SourceLocal, twoStep)
		if err != nil {
			return err
		}
		if rehash != "" {
			cur.PasswordHash = rehash
		}
		if temporary {
			cur.TemporaryUsedAt = &now
		}
		out = &SignedIn{Principal: Principal{Staff: *cur, Session: sess}, Token: token}
		if twoStep {
			return nil
		}
		details := map[string]any{}
		if temporary {
			details["temporary"] = true
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.Staff(cur.ID, cur.Name), Action: ActionSignedIn, Details: details,
		}); err != nil {
			return err
		}
		out.Staff.FailedSignIns, out.Staff.LastFailedSignInAt, out.Staff.LockedUntil = 0, nil, nil
		out.Staff.LastSignInAt = &now
		return nil
	})
	if err != nil {
		return nil, err
	}
	if twoStep {
		s.log.Info("took the password for admin; two-step sign-in is to come", "username", out.Staff.Username,
			"temporary_password", temporary)
		return out, nil
	}
	s.log.Info("signed in to admin", "username", out.Staff.Username, "temporary_password", temporary)
	return out, nil
}

// refuseUnknown answers a sign-in for a username nobody has as a wrong
// password would be answered, after as long as checking one takes, and
// counts it towards that username's lock.
func (s *Service) refuseUnknown(ctx context.Context, username, plain string, client Client, now time.Time) error {
	if l := s.unknown.Get(username); l.Locked(now) {
		return s.accountLocked(l.LockedUntil)
	}
	if err := s.check(ctx, plain, ""); !errors.Is(err, password.ErrMismatch) {
		return fmt.Errorf("check a password: %w", err)
	}
	return s.unknownFailed(username, client, now)
}

// unknownFailed counts a wrong password for a username with no account here
// towards that username's lock, and returns the answer.
func (s *Service) unknownFailed(username string, client Client, now time.Time) error {
	s.countFrom(client)
	s.log.Warn("admin sign-in refused", "username", username, "known", false)
	if l, lockedNow := s.unknown.Fail(username, now, s.lock()); lockedNow {
		return s.accountLocked(l.LockedUntil)
	}
	return s.wrongPassword()
}

// failed counts a wrong password against an account and the address it came
// from, locking the account at as many in a row as Settings › Staff sign-in
// says, and returns the answer.
//
// A count the database will not take is no reason to answer otherwise: a
// 500 here, where a username nobody has is refused as a wrong password,
// would tell anybody guessing, while writes fail, which usernames are real.
// The wrong password is counted in memory instead, as one for a username
// nobody has is, and SignIn heeds that lock as well as the account's.
func (s *Service) failed(ctx context.Context, id uint64, username string, client Client) error {
	s.countFrom(client)
	now, lock := s.now(), s.lock()
	var answer error
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		a, err := lockStaff(ctx, tx, id)
		if err != nil {
			return err
		}
		l, lockedNow := lockoutOf(a).Fail(now, lock)
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", a.ID).Updates(lockoutColumns(l)).Error; err != nil {
			return fmt.Errorf("count a wrong password: %w", err)
		}
		answer = s.wrongPassword()
		if !lockedNow {
			s.log.Warn("admin sign-in refused", "username", a.Username, "known", true, "in_a_row", l.Failures)
			return nil
		}
		answer = s.accountLocked(l.LockedUntil)
		s.log.Warn("wrong passwords in a row locked an admin account", "username", a.Username, "in_a_row", lock.Tries,
			"until", l.LockedUntil)
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.System, Action: ActionLocked,
			Details: map[string]any{"staff_id": a.ID, "name": a.Name, "until": l.LockedUntil.UTC()},
		})
	})
	if err != nil {
		s.log.Error("could not count a wrong password, so it is counted in memory", "username", username, "error", err)
		if l, lockedNow := s.unknown.Fail(username, now, lock); lockedNow {
			return s.accountLocked(l.LockedUntil)
		}
		return s.wrongPassword()
	}
	return answer
}

// tooManyFrom refuses, unchecked, a password from an address that has sent
// too many wrong ones lately.
func (s *Service) tooManyFrom(client Client) error {
	if client.IP != "" && s.limits.Full(addressKey(client), failuresPerAddress, failureWindow) {
		return apierr.RateLimited("Too many wrong passwords have come from your network. Try again in a few minutes.")
	}
	return nil
}

// countFrom counts a wrong password against the address it came from.
func (s *Service) countFrom(client Client) {
	if client.IP != "" {
		s.limits.Add(addressKey(client), failureWindow)
	}
}

// addressKey is the limiter's key for wrong passwords from an address.
func addressKey(client Client) string { return "staff-password:addr:" + client.IP }

// maxUsername is the longest username an account can have.
const maxUsername = 64

// NormalizeUsername is a username as it is stored and looked up: without
// spaces around it, and in lower case, so that "LChen" signs in as "lchen".
func NormalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

// byUsername returns the account with a username, or nil.
func (s *Service) byUsername(ctx context.Context, username string) (*models.Staff, error) {
	var a models.Staff
	err := s.db.WithContext(ctx).Where("username = ?", username).First(&a).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the account: %w", err)
	}
	return &a, nil
}

// lockStaff reads an account locked for the rest of tx, so that two changes
// to it, or a change and a sign-in, wait for each other.
func lockStaff(ctx context.Context, tx *gorm.DB, id uint64) (*models.Staff, error) {
	var a models.Staff
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).First(&a).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, apierr.NotFound("There is no such member of staff.")
	case err != nil:
		return nil, fmt.Errorf("read the account: %w", err)
	}
	return &a, nil
}

// wrongPassword is the answer to a username and password that do not go
// together, whichever of the two is wrong.
//
// With it comes the lock wrong passwords put on an account now, the tries
// and the minutes, for the page to say. It is the same for every username,
// and so says nothing of who has an account.
func (s *Service) wrongPassword() error {
	l := s.lock()
	return apierr.InvalidCredentials("That username and password do not match. Check both and try again.").
		WithDetails(map[string]any{"tries": l.Tries, "minutes": int(l.For / time.Minute)})
}

// accountLocked is the answer while an account, or a username nobody has, is
// locked: until when, and after how many wrong passwords, for the page to
// say.
func (s *Service) accountLocked(until time.Time) error {
	tries := s.lock().Tries
	return apierr.AccountLocked("This account is locked for now: %d wrong passwords were typed in a row.", tries).
		WithDetails(map[string]any{"until": until.UTC(), "tries": tries})
}

// temporaryExpired is the answer to a temporary password typed right but too
// late, or a second time: who set it and when, for the page to say who can
// set a new one, and how long one works, for it to say that.
func temporaryExpired(a *models.Staff) error {
	details := map[string]any{
		"set_by": a.TemporarySetBy, "email": a.Email, "minutes": int(TemporaryLifetime / time.Minute),
	}
	if a.TemporarySetAt != nil {
		details["set_at"] = a.TemporarySetAt.UTC()
	}
	return apierr.TemporaryExpired("This temporary password has expired. A temporary password works once, within a day of being set.").
		WithDetails(details)
}
