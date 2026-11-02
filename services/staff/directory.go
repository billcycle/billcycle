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
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The actions the trail records for the directory's people.
const (
	// ActionJoined is somebody in a group that gives a role signing in for
	// the first time, which makes their account.
	ActionJoined = "staff.joined"
	// ActionRoleFromGroups is a directory account's role changed by its
	// groups, as a sign-in found them.
	ActionRoleFromGroups = "staff.role_from_groups"
	// ActionNoGroup is a sign-in turned away for being in no group that
	// gives a role, after the directory took the password.
	ActionNoGroup = "staff.no_group"
)

// The directory and staff sign-in.
//
// A username with a local account is that account's, and never reaches the
// directory: one person may hold a local account and a directory one, and
// they are not joined. Any other username is the directory's while it is
// on. Its people's accounts are made at their first sign-in, kept under
// the directory's own name for them for good (the subject), so that a
// renamed person stays who they are, and their name, email and role are
// the directory's afresh at each sign-in, and at each "sign in again".
//
// A wrong directory password counts towards BillCycle's own lock on the
// account, and on a typed name with no account in memory, as a wrong local
// one does; the directory's own lock is its own.

// openDirectory is the directory as Settings › Staff sign-in has it now, or
// nil while it is off. It was checked as it was saved, so settings that
// cannot work are a fault here, and never what to tell whoever signs in.
func (s *Service) openDirectory() (*directory.Directory, error) {
	p := s.policy()
	if !p.Directory {
		return nil, nil
	}
	d, err := directory.New(p.DirectorySettings(), s.log)
	if err != nil {
		return nil, apierr.Internal(fmt.Errorf("open the directory as it was saved: %w", err))
	}
	return d, nil
}

// SignInChanged is told of each change to Settings › Staff sign-in, through
// whichever instance it was made: with the directory off, its accounts'
// sessions end at once, so that turning it on again later does not bring
// back sessions begun before.
func (s *Service) SignInChanged(v settings.Values) {
	if v.SignIn.Directory {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), endWait)
	defer cancel()
	res := s.db.WithContext(ctx).Where("via = ?", models.SourceDirectory).Delete(&models.StaffSession{})
	switch {
	case res.Error != nil:
		// Authenticate refuses them all the same.
		s.log.Warn("could not end the directory's sessions", "error", res.Error)
	case res.RowsAffected > 0:
		s.log.Info("ended the directory's sessions, as the directory is off", "count", res.RowsAffected)
	}
}

// endWait is what ending the directory's sessions is given: a hook must not
// hold up the next change for long.
const endWait = 10 * time.Second

// signInWithDirectory signs in somebody with no local account: a directory
// account (a), or a username nobody here has (a nil). While the directory
// is off, both are answered as a username nobody has. The directory is
// asked in the account's turn, or the username's, as a password kept here is
// checked in one (SignIn).
func (s *Service) signInWithDirectory(ctx context.Context, try *password.Try, a *models.Staff, username, plain string,
	client Client,
) (*SignedIn, error) {
	d, err := s.openDirectory()
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, s.refuseUnknown(ctx, try, username, plain)
	}
	if a != nil {
		a, err = s.inTurn(ctx, try, a.ID)
	} else {
		err = try.Turn(ctx, "name:"+username)
	}
	if err != nil {
		return nil, err
	}
	now := s.now()
	if a != nil {
		if err := s.refuseLocked(a, now); err != nil {
			return nil, err
		}
	} else if l := s.unknown.Get(username); l.Locked(now) {
		return nil, s.accountLocked(l.LockedUntil)
	}
	person, err := d.SignIn(ctx, username, plain)
	switch {
	case isWrongPassword(err):
		try.Wrong()
		if a != nil {
			return nil, s.failed(ctx, a)
		}
		return nil, s.unknownFailed(username, now)
	case err != nil:
		return nil, err
	case person.Role == "":
		return nil, s.inNoGroup(ctx, person, now)
	}

	var out *SignedIn
	lasts, twoStep := s.policy().SessionLasts, s.policy().TwoStep
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		cur, err := s.joinOrRefresh(ctx, tx, person, now)
		if err != nil {
			return err
		}
		// The account may be another than the one typed, found by another
		// name of the person's, and it may be locked.
		if l := lockoutOf(cur); l.Locked(now) {
			return s.accountLocked(l.LockedUntil)
		}
		// As with a local password, the directory's lets nobody in while
		// two-step sign-in is on, until the code is typed.
		if twoStep {
			sess, token, err := startSession(ctx, tx, cur.ID, client, now, lasts, models.SourceDirectory, true)
			if err != nil {
				return err
			}
			out = &SignedIn{Principal: Principal{Staff: *cur, Session: sess}, Token: token}
			return nil
		}
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", cur.ID).
			Updates(signedInColumns(now)).Error; err != nil {
			return fmt.Errorf("note the sign-in: %w", err)
		}
		sess, token, err := startSession(ctx, tx, cur.ID, client, now, lasts, models.SourceDirectory, false)
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.Staff(cur.ID, cur.Name), Action: ActionSignedIn,
			Details: map[string]any{"via": models.SourceDirectory},
		}); err != nil {
			return err
		}
		cur.FailedSignIns, cur.LastFailedSignInAt, cur.LockedUntil, cur.LastSignInAt = 0, nil, nil, &now
		out = &SignedIn{Principal: Principal{Staff: *cur, Session: sess}, Token: token}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if twoStep {
		s.log.Info("took the directory's password for admin; two-step sign-in is to come",
			"username", out.Staff.Username, "role", out.Staff.Role)
		return out, nil
	}
	s.log.Info("signed in to admin with the directory", "username", out.Staff.Username, "role", out.Staff.Role)
	return out, nil
}

// joinOrRefresh is a directory person's account, in tx: made at their first
// sign-in, and given their name, email, username, role and group as the
// directory now has them at each one after. A role changed by their groups
// is recorded, and so is an account made.
//
// A username is one account's. A local account's is never taken: whoever
// the directory knows by it cannot sign in with it, which they are told
// once the directory took their password. Another directory account's was
// the directory's name for somebody else, who has since been given another
// or has gone, and is moved aside for its new owner.
func (s *Service) joinOrRefresh(ctx context.Context, tx *gorm.DB, p directory.Person, now time.Time) (*models.Staff, error) {
	if len(p.Username) > maxUsername {
		return nil, apierr.Forbidden("Your directory username is longer than the %d characters BillCycle takes. Ask an Admin.",
			maxUsername)
	}
	subject := p.Key()
	var a models.Staff
	err := db.LockForUpdate(tx.WithContext(ctx)).
		Where("source = ? AND subject = ?", models.SourceDirectory, subject).First(&a).Error
	found := err == nil
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("read the directory account: %w", err)
	}
	if err := s.claimUsername(ctx, tx, p.Username, a.ID, now); err != nil {
		return nil, err
	}

	name := utils.Truncate(cmp.Or(p.Name, p.Username), 255)
	email := utils.Truncate(p.Email, 255)
	if !found {
		a = models.Staff{
			Username: p.Username, Name: name, Email: email, Role: p.Role,
			Source: models.SourceDirectory, Subject: &subject, DirectoryGroup: &p.Group,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.WithContext(ctx).Create(&a).Error; err != nil {
			return nil, fmt.Errorf("make the directory account: %w", err)
		}
		s.log.Info("a directory account joined the team", "username", a.Username, "role", a.Role)
		return &a, audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.Staff(a.ID, a.Name), Action: ActionJoined,
			Details: map[string]any{"staff_id": a.ID, "name": a.Name, "role": a.Role, "group": p.Group},
		})
	}

	before := a.Role
	if a.Username == p.Username && a.Name == name && a.Email == email && a.Role == p.Role &&
		a.DirectoryGroup != nil && *a.DirectoryGroup == p.Group {
		return &a, nil
	}
	a.Username, a.Name, a.Email, a.Role, a.DirectoryGroup, a.UpdatedAt = p.Username, name, email, p.Role, &p.Group, now
	if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", a.ID).Updates(map[string]any{
		"username": a.Username, "name": a.Name, "email": a.Email, "role": a.Role,
		"directory_group": p.Group, "updated_at": now,
	}).Error; err != nil {
		return nil, fmt.Errorf("refresh the directory account: %w", err)
	}
	if before == a.Role {
		return &a, nil
	}
	s.log.Info("a directory account's groups changed its role", "username", a.Username, "before", before, "after", a.Role)
	return &a, audit.Record(ctx, tx, now, audit.Event{
		Actor: audit.System, Action: ActionRoleFromGroups,
		Details: map[string]any{"staff_id": a.ID, "name": a.Name, "before": before, "after": a.Role, "group": p.Group},
	})
}

// claimUsername makes username free for the directory account mine (0 for
// one not yet made), in tx, or refuses when a local account has it.
func (s *Service) claimUsername(ctx context.Context, tx *gorm.DB, username string, mine uint64, now time.Time) error {
	var other models.Staff
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("username = ? AND id <> ?", username, mine).First(&other).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil
	case err != nil:
		return fmt.Errorf("read the account with the username: %w", err)
	case other.Source != models.SourceDirectory:
		return LocalHasUsername(username)
	}
	aside := movedAside(other.Username, other.ID)
	if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", other.ID).
		Updates(map[string]any{"username": aside, "updated_at": now}).Error; err != nil {
		return fmt.Errorf("move a username aside: %w", err)
	}
	s.log.Warn("the directory gave a username to somebody else; the account that had it keeps another",
		"username", username, "now", aside)
	return nil
}

// FromTheDirectory is the answer to a change to a directory account that is
// the directory's to make, saying why.
func FromTheDirectory(a *models.Staff, why string) error {
	return apierr.Conflict("%s signs in with the directory. %s", a.Name, why)
}

// LocalHasUsername is the answer to somebody whose directory username a
// local account already has. It is said only once the directory took their
// password, so it tells nobody which usernames are taken.
func LocalHasUsername(username string) error {
	return apierr.Forbidden("A local account here has the username %s, so you cannot sign in with the directory. "+
		"Ask an Admin.", username)
}

// movedAside is a username a directory account keeps once the directory has
// given its own to somebody else: unlike any that can be typed, and as
// short as a username has to be.
func movedAside(username string, id uint64) string {
	suffix := fmt.Sprintf("~%d", id)
	return utils.Truncate(username, maxUsername-len(suffix)) + suffix
}

// inNoGroup turns away somebody whose password the directory took but whom
// no group gives a role. Their account, if they have one, keeps no role
// and none of its sessions, Team says it is in no group, and Activity says
// why they were turned away.
func (s *Service) inNoGroup(ctx context.Context, p directory.Person, now time.Time) error {
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		details := map[string]any{"username": p.Username, "name": cmp.Or(p.Name, p.Username)}
		var a models.Staff
		err := db.LockForUpdate(tx.WithContext(ctx)).
			Where("source = ? AND subject = ?", models.SourceDirectory, p.Key()).First(&a).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
		case err != nil:
			return fmt.Errorf("read the directory account: %w", err)
		default:
			details["staff_id"] = a.ID
			if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", a.ID).
				Updates(map[string]any{"role": "", "directory_group": nil, "updated_at": now}).Error; err != nil {
				return fmt.Errorf("take the role away: %w", err)
			}
			if _, err := endOthers(ctx, tx, a.ID, 0); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, now, audit.Event{Actor: audit.System, Action: ActionNoGroup, Details: details})
	})
	if err != nil {
		return err
	}
	s.log.Warn("a directory account in no group that gives a role was turned away", "username", p.Username)
	return directory.InNoGroup()
}

// confirmWithDirectory takes a directory account's password again, asking
// the directory, which has the account's role checked afresh too.
func (s *Service) confirmWithDirectory(ctx context.Context, p *Principal, plain string, client Client) (*Principal, error) {
	wrong := apierr.Validation("That is not your password.").WithDetails(map[string]any{"field": "password"})
	if plain == "" || len(plain) > password.MaxLength {
		return nil, wrong
	}
	try, err := s.try(ctx, client)
	if err != nil {
		return nil, err
	}
	defer try.Done()
	a, err := s.inTurn(ctx, try, p.Staff.ID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if err := s.refuseLocked(a, now); err != nil {
		return nil, err
	}
	d, err := s.openDirectory()
	switch {
	case err != nil:
		return nil, err
	case d == nil:
		return nil, apierr.Unauthorized("Sign in to go on.")
	}
	person, err := d.SignIn(ctx, a.Username, plain)
	switch {
	case isWrongPassword(err):
		try.Wrong()
		if answer := s.failed(ctx, a); !isWrongPassword(answer) {
			return nil, answer
		}
		return nil, wrong
	case err != nil:
		return nil, err
	case a.Subject == nil || person.Key() != *a.Subject:
		// The directory has given the username to somebody else since.
		return nil, wrong
	case person.Role == "":
		return nil, s.inNoGroup(ctx, person, now)
	}
	out := *p
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		cur, err := s.joinOrRefresh(ctx, tx, person, now)
		if err != nil {
			return err
		}
		out.Staff = *cur
		if err := tx.WithContext(ctx).Model(&models.StaffSession{}).Where("id = ?", p.Session.ID).
			Update("recent_auth_at", now).Error; err != nil {
			return fmt.Errorf("note the password: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.Session.RecentAuthAt = now
	return &out, nil
}
