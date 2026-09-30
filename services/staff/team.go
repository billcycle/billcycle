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
	"regexp"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/password"
)

// The actions the trail records for changes to the team.
const (
	ActionAdded        = "staff.added"
	ActionRoleChanged  = "staff.role_changed"
	ActionTemporarySet = "staff.temporary_password_set" //nolint:gosec // an action's name, not a credential
	ActionUnlocked     = "staff.unlocked"
	ActionTurnedOff    = "staff.turned_off"
	ActionTurnedOn     = "staff.turned_on"
)

// usernamePattern is what a username may be: something a person types, that
// nothing needs quoting, once lowered.
var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// NewMember is somebody an Admin adds to the team.
type NewMember struct {
	Name     string
	Username string
	Email    string
	Role     string
}

// WithTemporary is a member of staff and the temporary password just set for
// them, shown once and never again: only its hash is kept.
type WithTemporary struct {
	Staff     models.Staff
	Temporary string
	// SignedOut is how many sessions the account had, which ended.
	SignedOut int
}

// Team is everyone who can sign in to admin, and everyone turned off. The
// Admins come first and the Viewers last, in the order the Roles page lists the
// roles, and each role's people are in name order.
func (s *Service) Team(ctx context.Context) ([]models.Staff, error) {
	var team []models.Staff
	if err := s.db.WithContext(ctx).Order("name").Order("id").Find(&team).Error; err != nil {
		return nil, fmt.Errorf("read the team: %w", err)
	}
	// The roles' order is kept in the code (Roles), so the database cannot sort
	// by it. They are sorted here, after the query, and a stable sort keeps the
	// name order within each role.
	slices.SortStableFunc(team, func(a, b models.Staff) int {
		return cmp.Compare(slices.Index(Roles, a.Role), slices.Index(Roles, b.Role))
	})
	return team, nil
}

// Add adds somebody to the team with a temporary password, for the Admin to
// give them in person. Only an Admin can choose Admin.
func (s *Service) Add(ctx context.Context, p *Principal, in NewMember) (*WithTemporary, error) {
	a, err := newMember(in)
	if err != nil {
		return nil, err
	}
	if a.Role == models.RoleAdmin && !p.Can(MakeAdmins) {
		return nil, apierr.Forbidden("Only an Admin can make somebody an Admin.")
	}
	plain, temp, err := s.temporary(ctx, p.Staff.Name)
	if err != nil {
		return nil, err
	}
	now := s.now()
	a.CreatedAt, a.UpdatedAt = now, now
	temp.apply(a)
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := createMember(ctx, tx, a); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: p.Actor(), Action: ActionAdded,
			Details: map[string]any{"staff_id": a.ID, "name": a.Name, "username": a.Username, "role": a.Role},
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("added to the team", "username", a.Username, "role", a.Role, "by", p.Staff.Username)
	return &WithTemporary{Staff: *a, Temporary: plain}, nil
}

// SetRole changes somebody's role. Nobody changes their own, only an Admin
// makes or unmakes an Admin, and the last local Admin stays one. A directory
// account's role is its groups' (FromTheDirectory).
func (s *Service) SetRole(ctx context.Context, p *Principal, id uint64, role string) (*models.Staff, error) {
	if !IsRole(role) {
		return nil, apierr.Validation("There is no such role.").WithDetails(map[string]any{"field": "role"})
	}
	if id == p.Staff.ID {
		return nil, apierr.Forbidden("Nobody changes their own role: ask another Admin.")
	}
	return s.change(ctx, p.Actor(), id, func(tx *gorm.DB, a *models.Staff) (string, map[string]any, error) {
		if a.Source == models.SourceDirectory {
			return "", nil, FromTheDirectory(a, "Their role comes from their directory groups, so it is changed in the directory.")
		}
		if a.Role == role {
			return "", nil, nil
		}
		if (a.Role == models.RoleAdmin || role == models.RoleAdmin) && !p.Can(MakeAdmins) {
			return "", nil, apierr.Forbidden("Only an Admin can make somebody an Admin, or change an Admin's role.")
		}
		if a.Role == models.RoleAdmin && !a.Disabled {
			if err := keepAnAdmin(ctx, tx, a.ID); err != nil {
				return "", nil, err
			}
		}
		before := a.Role
		a.Role = role
		return ActionRoleChanged, map[string]any{"before": before, "after": role}, nil
	})
}

// SetTemporaryPassword gives somebody a temporary password in place of their
// own, which stops working, and signs them out everywhere. It is how an
// Admin lets in somebody who has forgotten their password, or locks out one
// whose password may have got out; a lock is lifted with it. Nobody sets
// their own: they change it on their profile.
func (s *Service) SetTemporaryPassword(ctx context.Context, p *Principal, id uint64) (*WithTemporary, error) {
	if id == p.Staff.ID {
		return nil, apierr.Forbidden("Change your own password on your profile.")
	}
	plain, temp, err := s.temporary(ctx, p.Staff.Name)
	if err != nil {
		return nil, err
	}
	var signedOut int
	a, err := s.change(ctx, p.Actor(), id, func(tx *gorm.DB, a *models.Staff) (string, map[string]any, error) {
		if a.Source == models.SourceDirectory {
			return "", nil, FromTheDirectory(a, "Their password is the directory's, so it is reset there.")
		}
		ended, err := endOthers(ctx, tx, a.ID, 0)
		if err != nil {
			return "", nil, err
		}
		signedOut = len(ended)
		temp.apply(a)
		a.FailedSignIns, a.LastFailedSignInAt, a.LockedUntil = 0, nil, nil
		return ActionTemporarySet, map[string]any{"signed_out": signedOut}, nil
	})
	if err != nil {
		return nil, err
	}
	return &WithTemporary{Staff: *a, Temporary: plain, SignedOut: signedOut}, nil
}

// Unlock lifts the lock wrong passwords put on an account, before it ends by
// itself.
func (s *Service) Unlock(ctx context.Context, p *Principal, id uint64) (*models.Staff, error) {
	return s.change(ctx, p.Actor(), id, func(_ *gorm.DB, a *models.Staff) (string, map[string]any, error) {
		if !a.LockedAt(s.now()) {
			return "", nil, nil
		}
		a.FailedSignIns, a.LastFailedSignInAt, a.LockedUntil = 0, nil, nil
		return ActionUnlocked, nil, nil
	})
}

// TurnOff stops somebody signing in, and signs them out everywhere. The
// account is kept, for the trail and for turning on again. Nobody turns
// themselves off, and the last local Admin stays on. A directory account is
// kept out by its groups instead.
func (s *Service) TurnOff(ctx context.Context, p *Principal, id uint64) (*models.Staff, error) {
	if id == p.Staff.ID {
		return nil, apierr.Forbidden("Nobody turns themselves off: ask another Admin.")
	}
	return s.change(ctx, p.Actor(), id, func(tx *gorm.DB, a *models.Staff) (string, map[string]any, error) {
		if a.Source == models.SourceDirectory {
			return "", nil, FromTheDirectory(a, "To keep them out, take them out of the directory groups that give a role.")
		}
		if a.Disabled {
			return "", nil, nil
		}
		if a.Role == models.RoleAdmin {
			if err := keepAnAdmin(ctx, tx, a.ID); err != nil {
				return "", nil, err
			}
		}
		if _, err := endOthers(ctx, tx, a.ID, 0); err != nil {
			return "", nil, err
		}
		a.Disabled = true
		return ActionTurnedOff, nil, nil
	})
}

// TurnOn lets somebody turned off sign in again, with the password they had.
func (s *Service) TurnOn(ctx context.Context, p *Principal, id uint64) (*models.Staff, error) {
	return s.change(ctx, p.Actor(), id, func(_ *gorm.DB, a *models.Staff) (string, map[string]any, error) {
		if !a.Disabled {
			return "", nil, nil
		}
		a.Disabled = false
		return ActionTurnedOn, nil, nil
	})
}

// change runs one change to somebody's account under a lock on it, saves the
// account, and records the change. fn changes the account in place and names
// the action, or names none when there is nothing to change.
func (s *Service) change(ctx context.Context, actor audit.Actor, id uint64,
	fn func(tx *gorm.DB, a *models.Staff) (string, map[string]any, error),
) (*models.Staff, error) {
	now := s.now()
	var out *models.Staff
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		a, err := lockStaff(ctx, tx, id)
		if err != nil {
			return err
		}
		action, details, err := fn(tx, a)
		if err != nil {
			return err
		}
		out = a
		if action == "" {
			return nil
		}
		a.UpdatedAt = now
		// Every column, from the row read under the lock: a column changed
		// to its zero value (a lock lifted, an account turned on) is
		// written too.
		if err := tx.WithContext(ctx).Model(a).Select("*").Omit("ID", "CreatedAt").Updates(a).Error; err != nil {
			return fmt.Errorf("save the account: %w", err)
		}
		if details == nil {
			details = map[string]any{}
		}
		details["staff_id"], details["name"] = a.ID, a.Name
		if err := audit.Record(ctx, tx, now, audit.Event{Actor: actor, Action: action, Details: details}); err != nil {
			return err
		}
		s.log.Info("changed a member of staff", "action", action, "username", a.Username, "by", actor.Name)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// keepAnAdmin refuses a change that would leave no Admin able to sign in
// with a local account, the way in when the directory is down; an Admin
// whose role is the directory's could lose it there at any time. The Admins
// are read locked, so that two Admins taking each other's role at once
// cannot both succeed.
func keepAnAdmin(ctx context.Context, tx *gorm.DB, leaving uint64) error {
	n, err := localAdmins(ctx, tx, leaving)
	if err != nil {
		return err
	}
	if n == 0 {
		return apierr.Conflict("The last Admin with a local account stays an Admin: make another local account an Admin first.")
	}
	return nil
}

// localAdmins counts the local accounts that are Admins and turned on, but
// for one (but, 0 for none), read locked.
func localAdmins(ctx context.Context, tx *gorm.DB, but uint64) (int, error) {
	var admins []models.Staff
	if err := db.LockForUpdate(tx.WithContext(ctx)).
		Where("role = ? AND disabled = ? AND source = ? AND id <> ?", models.RoleAdmin, false, models.SourceLocal, but).
		Find(&admins).Error; err != nil {
		return 0, fmt.Errorf("read the Admins: %w", err)
	}
	return len(admins), nil
}

// temporaryPassword is a temporary password's hash and who set it, ready to
// be put on an account.
type temporaryPassword struct {
	hash    string
	setBy   string
	setAt   time.Time
	expires time.Time
}

// temporary makes a temporary password, set by setBy (a name, or "" for the
// command line), and returns it with what goes on the account. It is never
// shorter than a password its owner could choose in its place.
func (s *Service) temporary(ctx context.Context, setBy string) (string, temporaryPassword, error) {
	plain, err := password.Temporary(s.policy().PasswordLength)
	if err != nil {
		return "", temporaryPassword{}, err
	}
	hash, err := s.hash(ctx, plain)
	if err != nil {
		return "", temporaryPassword{}, err
	}
	now := s.now()
	return plain, temporaryPassword{hash: hash, setBy: setBy, setAt: now, expires: now.Add(TemporaryLifetime)}, nil
}

// apply puts the temporary password on an account in place of its own.
func (t temporaryPassword) apply(a *models.Staff) {
	setAt, expires := t.setAt, t.expires
	a.PasswordHash = ""
	a.TemporaryHash, a.TemporarySetBy, a.TemporarySetAt, a.TemporaryExpiresAt, a.TemporaryUsedAt =
		t.hash, t.setBy, &setAt, &expires, nil
}

// newMember checks what an Admin typed for somebody new, and returns the
// account it makes.
func newMember(in NewMember) (*models.Staff, error) {
	name, err := cleanName(in.Name)
	if err != nil {
		return nil, err
	}
	username := NormalizeUsername(in.Username)
	if !usernamePattern.MatchString(username) {
		return nil, apierr.Validation("A username is up to 64 letters, digits, dots, dashes and underscores, " +
			"starting with a letter or a digit.").WithDetails(map[string]any{"field": "username"})
	}
	email, err := cleanEmail(in.Email)
	if err != nil {
		return nil, err
	}
	if !IsRole(in.Role) {
		return nil, apierr.Validation("There is no such role.").WithDetails(map[string]any{"field": "role"})
	}
	return &models.Staff{Username: username, Name: name, Email: email, Role: in.Role}, nil
}

// createMember adds an account in tx, refusing a username somebody has.
func createMember(ctx context.Context, tx *gorm.DB, a *models.Staff) error {
	taken := apierr.Conflict("Somebody has that username already.").WithDetails(map[string]any{"field": "username"})
	var n int64
	if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("username = ?", a.Username).Count(&n).Error; err != nil {
		return fmt.Errorf("look for the username: %w", err)
	}
	if n > 0 {
		return taken
	}
	if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(a).Error; err != nil {
		// Two adds of one username at once: the index has the last word.
		if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
			return taken
		}
		return fmt.Errorf("add the account: %w", err)
	}
	return nil
}
