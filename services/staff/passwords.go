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
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/password"
)

// ChoosePassword sets the password of somebody signed in with a temporary
// one, which stops working. It may not be the temporary one, and is held to
// the same rules as any other.
func (s *Service) ChoosePassword(ctx context.Context, p *Principal, plain string) (*Principal, error) {
	if !p.Staff.MustChoosePassword() {
		return nil, apierr.Conflict("You have a password already. Change it on your profile.")
	}
	if err := checkNew(s.passwordRules(), plain, "password"); err != nil {
		return nil, err
	}
	switch err := s.verify(ctx, plain, p.Staff.TemporaryHash); {
	case err == nil:
		return nil, problem(&password.Problem{
			Rule: password.RuleTemporary, Message: "That is your temporary password. Choose one of your own.",
		}, "password")
	case !errors.Is(err, password.ErrMismatch) && !errors.Is(err, password.ErrInvalidHash):
		return nil, fmt.Errorf("check the password: %w", err)
	}
	hash, err := s.hash(ctx, plain)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := *p
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		a, err := lockStaff(ctx, tx, p.Staff.ID)
		if err != nil {
			return err
		}
		// An Admin who set another temporary password meanwhile ended this
		// session too; it must not choose the password regardless.
		if a.TemporaryHash != p.Staff.TemporaryHash {
			return apierr.Unauthorized("Sign in to go on.")
		}
		updates := lockoutColumns(password.Lockout{})
		updates["password_hash"], updates["password_changed_at"], updates["updated_at"] = hash, now, now
		updates["temporary_hash"], updates["temporary_set_by"] = "", ""
		updates["temporary_set_at"], updates["temporary_expires_at"], updates["temporary_used_at"] = nil, nil, nil
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", a.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("save the password: %w", err)
		}
		if _, err := endOthers(ctx, tx, a.ID, p.Session.ID); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Model(&models.StaffSession{}).Where("id = ?", p.Session.ID).
			Update("recent_auth_at", now).Error; err != nil {
			return fmt.Errorf("note the password: %w", err)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{Actor: p.Actor(), Action: ActionPasswordChosen}); err != nil {
			return err
		}
		a.PasswordHash, a.PasswordChangedAt = hash, &now
		a.TemporaryHash, a.TemporarySetBy, a.TemporarySetAt, a.TemporaryExpiresAt, a.TemporaryUsedAt = "", "", nil, nil, nil
		a.FailedSignIns, a.LastFailedSignInAt, a.LockedUntil = 0, nil, nil
		out.Staff, out.Session.RecentAuthAt = *a, now
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("chose a password in place of a temporary one", "username", out.Staff.Username)
	return &out, nil
}

// FirstPasswordCheck is what CheckFirstPassword found.
type FirstPasswordCheck struct {
	// Temporary is set when the password is the temporary one itself.
	Temporary bool
	// Common is set when it is on the list of common and leaked passwords,
	// while common passwords are refused.
	Common bool
}

// CheckFirstPassword says which of the rules only the server can check a
// password breaks, while somebody signed in with a temporary password is
// still typing their own, for the page to tick the rules off as they go.
// ChoosePassword checks every rule again.
//
// Its length is counted by the page. A password too short or too long to be
// chosen by any rules is neither: the common list holds none, a temporary
// password is longer, and it is not worth a hash.
func (s *Service) CheckFirstPassword(ctx context.Context, p *Principal, plain string) (FirstPasswordCheck, error) {
	if !p.Staff.MustChoosePassword() {
		return FirstPasswordCheck{}, apierr.Conflict("You have a password already. Change it on your profile.")
	}
	var out FirstPasswordCheck
	if utf8.RuneCountInString(plain) < password.MinLength || len(plain) > password.MaxLength {
		return out, nil
	}
	out.Common = s.passwordRules().RefuseCommon && password.IsCommon(plain)
	switch err := s.verify(ctx, plain, p.Staff.TemporaryHash); {
	case err == nil:
		out.Temporary = true
	case !errors.Is(err, password.ErrMismatch) && !errors.Is(err, password.ErrInvalidHash):
		return FirstPasswordCheck{}, fmt.Errorf("check the password: %w", err)
	}
	return out, nil
}

// ChangePassword changes p's password, given their current one, and signs
// them out everywhere else. It returns the sessions that ended, for the page
// to say where.
func (s *Service) ChangePassword(ctx context.Context, p *Principal, current, next string, client Client) ([]models.StaffSession, error) {
	if p.Staff.MustChoosePassword() {
		return nil, apierr.PasswordChangeRequired("Choose your own password first.")
	}
	if p.Staff.Source == models.SourceDirectory {
		return nil, apierr.Conflict("Your password is the directory's: change it where you change your computer's sign-in.")
	}
	checked, err := s.checkOwn(ctx, p, current, client, "current_password")
	if err != nil {
		return nil, err
	}
	if err := checkNew(s.passwordRules(), next, "new_password"); err != nil {
		return nil, err
	}
	hash, err := s.hash(ctx, next)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var ended []models.StaffSession
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		a, err := lockStaff(ctx, tx, p.Staff.ID)
		if err != nil {
			return err
		}
		// The password checked must still be the account's: another change
		// in the meantime wins, and this one is asked again.
		if a.PasswordHash != checked {
			return apierr.Conflict("Your password was changed a moment ago. Type the new one as your current password.")
		}
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", a.ID).Updates(map[string]any{
			"password_hash": hash, "password_changed_at": now, "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("save the password: %w", err)
		}
		if ended, err = endOthers(ctx, tx, a.ID, p.Session.ID); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Model(&models.StaffSession{}).Where("id = ?", p.Session.ID).
			Update("recent_auth_at", now).Error; err != nil {
			return fmt.Errorf("note the password: %w", err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: p.Actor(), Action: ActionPasswordChanged, Details: map[string]any{"signed_out": len(ended)},
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("changed their password", "username", p.Staff.Username, "signed_out", len(ended))
	return ended, nil
}

// checkOwn checks the password of the account p is signed in to, as typed to
// confirm a change, counting a wrong one towards the account's lock. It
// returns the hash it matched, for the change to check is still there.
//
// A wrong password here is a mistake in a field of a form the session goes
// on with, so it is a validation error naming the field, never the 401 that
// would sign the page out.
func (s *Service) checkOwn(ctx context.Context, p *Principal, plain string, client Client, field string) (string, error) {
	wrong := apierr.Validation("That is not your password.").WithDetails(map[string]any{"field": field})
	if plain == "" || len(plain) > password.MaxLength {
		return "", wrong
	}
	if err := s.tooManyFrom(client); err != nil {
		return "", err
	}
	var a models.Staff
	if err := s.db.WithContext(ctx).First(&a, p.Staff.ID).Error; err != nil {
		return "", fmt.Errorf("read the account: %w", err)
	}
	if l := lockoutOf(&a); l.Locked(s.now()) {
		return "", s.accountLocked(l.LockedUntil)
	}
	if l := s.unknown.Get(a.Username); l.Locked(s.now()) {
		return "", s.accountLocked(l.LockedUntil)
	}
	switch err := s.check(ctx, plain, a.PasswordHash); {
	case errors.Is(err, password.ErrMismatch):
		if answer := s.failed(ctx, a.ID, a.Username, client); !isWrongPassword(answer) {
			return "", answer
		}
		return "", wrong
	case err != nil:
		return "", fmt.Errorf("check the password: %w", err)
	}
	return a.PasswordHash, nil
}

// isWrongPassword reports whether failed answered a plain wrong password,
// rather than a lock or a fault.
func isWrongPassword(err error) bool {
	e, ok := apierr.As(err)
	return ok && e.Code == apierr.CodeInvalidCredentials
}

// checkNew holds a new password to rules: Settings › Staff sign-in's, or for
// the first Admin, chosen before anybody could change them, BillCycle's own.
func checkNew(rules password.Rules, plain, field string) error {
	var p *password.Problem
	if err := rules.Validate(plain); errors.As(err, &p) {
		return problem(p, field)
	}
	return nil
}

// problem is a broken rule as the API answers it: the field, and the rule by
// name, for the page to mark it.
func problem(p *password.Problem, field string) error {
	return apierr.Validation("%s", p.Message).WithDetails(map[string]any{"field": field, "rule": p.Rule})
}
