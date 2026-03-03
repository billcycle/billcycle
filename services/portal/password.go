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
	"maps"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/password"
)

// A contact's password is a second way in beside the emailed link, which
// always works: Signing in adds one, changes it and takes it away. Neither
// signs them out anywhere, as a link could sign them back in, and Sign out
// everywhere else is beside it on the page.

// PasswordCheck is what only the server can say of a password being chosen.
type PasswordCheck struct {
	// Common is whether it is one of the common or leaked passwords.
	Common bool
}

// CheckPassword says what only the server can of a password the contact is
// still typing, for the page to tick the rules off as they go; SetPassword
// checks every rule again. Its length is counted by the page, and one too
// short or too long to be chosen is not looked up: the common list holds
// none.
func (s *Service) CheckPassword(plain string) PasswordCheck {
	if utf8.RuneCountInString(plain) < password.MinLength || len(plain) > password.MaxLength {
		return PasswordCheck{}
	}
	return PasswordCheck{Common: password.IsCommon(plain)}
}

// SetPassword gives p's contact a password to sign in with, or a new one in
// place of theirs, and lifts any lock wrong ones put on it.
func (s *Service) SetPassword(ctx context.Context, p *Principal, plain string) error {
	if err := checkNew(plain, p.Customer.Email); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(ctx, plain)
	if err != nil {
		return fmt.Errorf("hash the password: %w", err)
	}
	now := s.now()
	columns := lockoutColumns(password.Lockout{})
	maps.Copy(columns, map[string]any{"portal_password_hash": hash, "portal_password_at": now})
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", p.Customer.ID).
			Updates(columns).Error; err != nil {
			return fmt.Errorf("save the password: %w", err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: p.Actor(), Action: ActionPasswordSet, About: audit.Customer(p.Customer.ID),
		})
	})
	if err != nil {
		return err
	}
	s.log.Info("a customer chose a password", "customer", p.Customer.Slug)
	return nil
}

// RemovePassword takes p's contact's password away, and its lock with it:
// they sign in with emailed links alone again. Having none already is no
// error, as the page may have been open since it went, and nothing is
// recorded for it.
func (s *Service) RemovePassword(ctx context.Context, p *Principal) error {
	now := s.now()
	columns := lockoutColumns(password.Lockout{})
	maps.Copy(columns, map[string]any{"portal_password_hash": "", "portal_password_at": nil})
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		res := tx.WithContext(ctx).Model(&models.Customer{}).
			Where("id = ? AND portal_password_hash <> ?", p.Customer.ID, "").Updates(columns)
		if res.Error != nil {
			return fmt.Errorf("remove the password: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return nil
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: p.Actor(), Action: ActionPasswordRemoved, About: audit.Customer(p.Customer.ID),
		})
	})
}

// checkNew holds a new password to the rules every password is held to, and
// to one only the portal knows: it is not the address the contact signs in
// with, which anybody who has had an email from them knows.
func checkNew(plain, email string) error {
	var p *password.Problem
	if err := password.Validate(plain); errors.As(err, &p) {
		return refused(p.Rule, p.Message)
	}
	if strings.EqualFold(strings.TrimSpace(plain), strings.TrimSpace(email)) {
		return refused(password.RuleEmail, "A password cannot be your email address. Choose another.")
	}
	return nil
}

// refused is a broken rule as the API answers it: the field, and the rule by
// name, for the page to mark it.
func refused(rule, message string) error {
	return apierr.Validation("%s", message).WithDetails(map[string]any{"field": "password", "rule": rule})
}

// passwordAt is when c's contact chose the password they have, or nil when
// they have none.
func passwordAt(c *models.Customer) *time.Time {
	if c.PortalPasswordHash == "" {
		return nil
	}
	return c.PortalPasswordAt
}
