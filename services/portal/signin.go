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
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// SignInWithPassword checks an email and the password its person chose, and
// starts a session, on the first of their customers by name that they may
// sign in for (signable), with them to choose one when there are more, kept
// signed in on this device when they ticked it as their own (remember).
//
// A wrong password counts towards the person's lock; so does one for an
// address nobody has, towards a lock kept in memory, after a password check
// that takes as long as a real one. An address whose person signs in for no
// customer is answered as one nobody has: it stopped reaching the customer
// when the contact moved on from it, or it only ever gets copies by email
// (Email only). A person who never chose a password is checked the same
// way, against none. Whichever it is, the answer is the same, and says
// nothing of who is a customer. That every customer of theirs is archived
// is said only to somebody who typed their password.
//
// One password is checked at a time for each person, and for each address
// nobody has, so that the lock holds however many are sent at once: each is
// checked, and counted, before the next is looked at.
//
// While Settings › Customer portal takes no passwords, every one is refused
// before anything is looked up or counted (passwordsOff); the passwords
// people chose are kept, and sign them in again once it takes them.
func (s *Service) SignInWithPassword(ctx context.Context, email, plain string, remember bool,
	client Client) (*SignedIn, error) {
	if err := s.passwordsOff(); err != nil {
		return nil, err
	}
	email = strings.TrimSpace(email)
	if email == "" || len(email) > maxEmail || plain == "" || len(plain) > password.MaxLength {
		return nil, wrongPassword()
	}
	try, err := s.try(ctx, client)
	if err != nil {
		return nil, err
	}
	defer try.Done()
	key := utils.FoldEmail(email)
	p, err := people.Find(ctx, s.db, key)
	if err != nil {
		return nil, err
	}
	if p != nil {
		if p, err = s.inTurn(ctx, try, p.ID); err != nil {
			return nil, err
		}
	}
	why := notACustomer
	if p != nil {
		if _, _, why, err = opening(ctx, s.db, p); err != nil {
			return nil, err
		}
	}
	if why == notACustomer {
		return nil, s.refuseUnknown(ctx, try, key, plain)
	}
	now := s.now()
	if l := lockoutOf(p); l.Locked(now) {
		return nil, passwordLocked(l.LockedUntil)
	}
	// Wrong passwords the database could not count were counted in memory,
	// as those for an address nobody has are (failed), and lock alike.
	if l := s.unknown.Get(p.EmailKey); l.Locked(now) {
		return nil, passwordLocked(l.LockedUntil)
	}
	err = s.hasher.Check(ctx, plain, p.PasswordHash)
	switch {
	case errors.Is(err, password.ErrMismatch):
		try.Wrong()
		return nil, s.failed(ctx, p)
	case errors.Is(err, password.ErrInvalidHash):
		s.log.Error("a person's stored password hash cannot be read; they can still sign in with a link",
			"person", p.ID)
		return nil, wrongPassword()
	case err != nil:
		return nil, fmt.Errorf("check the password: %w", err)
	}
	if why == allArchived {
		return nil, archived()
	}

	// A hash made at less than today's cost is made again while the password
	// is at hand, the only time it is. Failing to is no reason to refuse.
	rehash := ""
	if password.NeedsRehash(p.PasswordHash) {
		if h, err := s.hasher.Hash(ctx, plain); err == nil {
			rehash = h
		}
	}

	var out *SignedIn
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		cur, err := lockPerson(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		// What was checked must still be what is there: a password changed
		// or taken away in the meantime signs nobody in.
		if cur == nil || cur.PasswordHash != p.PasswordHash {
			return wrongPassword()
		}
		if l := lockoutOf(cur); l.Locked(now) {
			return passwordLocked(l.LockedUntil)
		}
		all, why, err := signable(ctx, tx, cur.ID)
		switch {
		case err != nil:
			return err
		case why == notACustomer:
			return wrongPassword()
		case why == allArchived:
			return archived()
		}
		m, c := &models.Member{Person: *cur, Membership: all[0].Member}, &all[0].Customer
		updates := lockoutColumns(password.Lockout{})
		if rehash != "" {
			updates["password_hash"] = rehash
		}
		if err := tx.WithContext(ctx).Model(&models.Person{}).Where("id = ?", cur.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("note the sign-in: %w", err)
		}
		m.Person.FailedSignIns, m.Person.FailedAt, m.Person.LockedUntil = 0, nil, nil
		if rehash != "" {
			m.Person.PasswordHash = rehash
		}
		in, err := s.start(ctx, tx, m, c, client, remember, now)
		if in != nil {
			in.Choose = len(all) > 1
		}
		out = in
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("signed in to the portal", "customer", out.Customer.Slug, "person", out.Person.ID, "with", "a password")
	return out, nil
}

// Why a person found by their address may not sign in (signable).
const (
	// notACustomer is a person who belongs to no customer, or only gets
	// copies by email from those they belong to, answered as an address
	// nobody has is.
	notACustomer = "they sign in for no customer"
	// allArchived is a person whose every customer they could sign in for
	// is archived.
	allArchived = "every customer of theirs is archived"
)

// Account is a customer a person may sign in for, and their place there.
type Account struct {
	Customer models.Customer
	Member   models.Membership
}

// signable are the customers the person with personID may sign in for, read
// through q, by name, each with their place there: those not archived where
// their role is more than Email only, which only ever gets copies by email.
// When there are none, why says so.
func signable(ctx context.Context, q *gorm.DB, personID uint64) ([]Account, string, error) {
	theirs, err := people.CustomersOf(ctx, q, personID)
	if err != nil {
		return nil, "", err
	}
	places, err := people.PlacesOf(ctx, q, personID)
	if err != nil {
		return nil, "", err
	}
	var out []Account
	archived := false
	for _, c := range theirs {
		// A place gone since the customers were read was taken away
		// meanwhile, and is no way in.
		m, ok := places[c.ID]
		switch {
		case !ok || !CanSignIn(m.Role):
		case c.Archived():
			archived = true
		default:
			out = append(out, Account{Customer: c, Member: m})
		}
	}
	switch {
	case len(out) > 0:
		return out, "", nil
	case archived:
		return nil, allArchived, nil
	}
	return nil, notACustomer, nil
}

// opening is the customer person p signs in to from the sign-in page, read
// through q, with their place there: the first of those they may sign in
// for, by name. When there is none, it is nil, with why.
func opening(ctx context.Context, q *gorm.DB, p *models.Person) (*models.Member, *models.Customer, string, error) {
	all, why, err := signable(ctx, q, p.ID)
	if err != nil || why != "" {
		return nil, nil, why, err
	}
	first := all[0]
	return &models.Member{Person: *p, Membership: first.Member}, &first.Customer, "", nil
}

// try begins checking a password typed from client, or refuses it unchecked
// when its network has sent too many wrong ones lately. It takes no turn
// yet: that is for whoever it turns out to have been typed for.
func (s *Service) try(ctx context.Context, client Client) (*password.Try, error) {
	try, err := s.tries.Start(ctx, client.IP)
	if errors.Is(err, password.ErrTooMany) {
		return nil, tooMany()
	}
	return try, err
}

// inTurn takes the turn of the person with id, and reads them once it has
// come, their lock and their hash as the try before left them; nil when
// there is nobody any more.
func (s *Service) inTurn(ctx context.Context, try *password.Try, id uint64) (*models.Person, error) {
	if err := try.Turn(ctx, fmt.Sprintf("id:%d", id)); err != nil {
		return nil, err
	}
	var p models.Person
	err := s.db.WithContext(ctx).First(&p, id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the person: %w", err)
	}
	return &p, nil
}

// refuseUnknown answers a password for an address nobody has as a wrong one
// would be answered, after as long as checking one takes, and counts it
// towards that address's lock, in that address's turn.
func (s *Service) refuseUnknown(ctx context.Context, try *password.Try, key, plain string) error {
	if err := try.Turn(ctx, "name:"+key); err != nil {
		return err
	}
	now := s.now()
	if l := s.unknown.Get(key); l.Locked(now) {
		return passwordLocked(l.LockedUntil)
	}
	if err := s.hasher.Check(ctx, plain, ""); !errors.Is(err, password.ErrMismatch) {
		return fmt.Errorf("check a password: %w", err)
	}
	try.Wrong()
	s.log.Warn("portal sign-in refused", "email", key, "known", false)
	if l, lockedNow := s.unknown.Fail(key, now, password.StandardLock); lockedNow {
		return passwordLocked(l.LockedUntil)
	}
	return wrongPassword()
}

// failed counts a wrong password typed for a person, locking the password at
// the fifth in a row, and returns the answer. Whoever checked it counts it
// against the network it came from.
//
// One that was being checked as another server locked the password is
// answered as locked and starts no count of its own: the right password is
// answered the same then.
//
// A count the database will not take is no reason to answer otherwise: a
// 500 here, where an address nobody has is refused as a wrong password,
// would tell anybody guessing, while writes fail, who is a customer. The
// wrong password is counted in memory instead, as one for an address nobody
// has is, and SignInWithPassword heeds that lock as well as the person's.
func (s *Service) failed(ctx context.Context, whose *models.Person) error {
	now := s.now()
	var answer error
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		p, err := lockPerson(ctx, tx, whose.ID)
		if err != nil {
			return err
		}
		if p == nil {
			answer = wrongPassword()
			return nil
		}
		before := lockoutOf(p)
		if before.Locked(now) {
			answer = passwordLocked(before.LockedUntil)
			return nil
		}
		l, lockedNow := before.Fail(now, password.StandardLock)
		if err := tx.WithContext(ctx).Model(&models.Person{}).Where("id = ?", p.ID).Updates(lockoutColumns(l)).Error; err != nil {
			return fmt.Errorf("count a wrong password: %w", err)
		}
		answer = wrongPassword()
		if lockedNow {
			answer = passwordLocked(l.LockedUntil)
			s.log.Warn("five wrong passwords in a row locked a person's portal password", "person", p.ID,
				"until", l.LockedUntil)
			return nil
		}
		s.log.Warn("portal sign-in refused", "person", p.ID, "known", true, "in_a_row", l.Failures)
		return nil
	})
	if err != nil {
		s.log.Error("could not count a wrong password, so it is counted in memory", "email", whose.EmailKey, "error", err)
		if l, lockedNow := s.unknown.Fail(whose.EmailKey, now, password.StandardLock); lockedNow {
			return passwordLocked(l.LockedUntil)
		}
		return wrongPassword()
	}
	return answer
}

// lockoutOf reads a person's portal password lock from their row.
func lockoutOf(p *models.Person) password.Lockout {
	l := password.Lockout{Failures: p.FailedSignIns}
	if p.FailedAt != nil {
		l.LastFailed = *p.FailedAt
	}
	if p.LockedUntil != nil {
		l.LockedUntil = *p.LockedUntil
	}
	return l
}

// lockoutColumns is a lockout as the row's columns, for an update.
func lockoutColumns(l password.Lockout) map[string]any {
	return map[string]any{
		"failed_sign_ins": l.Failures,
		"failed_at":       timeOrNil(l.LastFailed),
		"locked_until":    timeOrNil(l.LockedUntil),
	}
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// tooManyFrom refuses, unchecked, a link's token from a network that has
// sent too many that were never a link's, or wrong passwords, lately. A
// password holds a place among them instead (try).
func (s *Service) tooManyFrom(client Client) error {
	if s.tries.Full(client.IP) {
		return tooMany()
	}
	return nil
}

// countFrom counts a token that was never a link's against the network it
// came from.
func (s *Service) countFrom(client Client) { s.tries.Count(client.IP) }

// tooMany is the answer to a network that has sent too many wrong passwords
// and links.
func tooMany() error {
	return apierr.RateLimited("Too many wrong passwords or links have come from your network. Try again in a few minutes.")
}

// lockPerson reads a person locked for the rest of tx, so that a sign-in and
// a change to their password wait for each other; nil when there is none.
func lockPerson(ctx context.Context, tx *gorm.DB, id uint64) (*models.Person, error) {
	var p models.Person
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).First(&p).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the person: %w", err)
	}
	return &p, nil
}

// lockCustomer reads a customer locked for the rest of tx, so that a sign-in
// and a change to them, such as their contact's address, wait for each
// other; nil when there is none.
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

// passwordLocked is the answer while a person's password, or an address
// nobody has, is locked: until when, for the page to say. An emailed link
// still signs them in.
func passwordLocked(until time.Time) error {
	return apierr.AccountLocked("Five wrong passwords were typed in a row, so the password is locked for now. " +
		"An emailed sign-in link still works.").WithDetails(map[string]any{"until": until.UTC()})
}

// archived is the answer to the right password for a person whose every
// customer is archived.
func archived() error {
	return apierr.Forbidden("This account is closed, so it can no longer be signed in to. Get in touch if that is a mistake.")
}

// passwordsOff is nil while Settings › Customer portal lets customers sign in
// with a password, and otherwise the refusal of one, which names the business
// and says the emailed link still works. It is the sign-in page's own, where
// nobody is in the portal yet: choosing a password in Signing in is refused
// by its route instead (api/v1/routes.go).
func (s *Service) passwordsOff() error {
	v := s.settings.Current()
	if v.Portal.Allows(settings.SwitchPasswords) {
		return nil
	}
	e := apierr.TurnedOff("Signing in with a password is turned off. Email yourself a sign-in link.")
	if name := v.General.BusinessName; name != "" {
		e = apierr.TurnedOff("%s has turned off signing in with a password. Email yourself a sign-in link.", name)
	}
	return e.WithDetails(map[string]any{"setting": string(settings.SwitchPasswords)})
}
