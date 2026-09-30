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
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/password"
)

// Setting BillCycle up on its first start: the first Admin, made with no
// credential at all, as there is nobody yet to sign in as. The setup page
// makes them in the browser, and `billcycle setup` on the server.

// SetupWindow is how long after a start with no account the setup page may
// make the first Admin.
//
// Whoever opens the page first makes the first Admin, there being nobody to
// ask. That is fine for the few minutes between starting a server and opening
// its page, and not for a server somebody started and forgot, with the page
// open to whoever finds it for as long as it runs. Starting the server again
// opens it again, which only whoever runs the server can do. The command line
// needs no window: having the server's configuration and database is the
// credential there.
const SetupWindow = 30 * time.Minute

// viaSetup marks the trail's entry for the first Admin, made by the setup
// page.
const viaSetup = "setup"

// setupClaim is the row a setup holds in the settings table while it makes
// the first Admin (makeFirst). It is never committed.
const setupClaim = "setup.in_progress"

// SetupOpenUntil is when the setup page stops making the first Admin.
func (s *Service) SetupOpenUntil() time.Time { return s.setupUntil }

// SetupOpen says whether the window is open now, whether or not an account
// exists.
func (s *Service) SetupOpen() bool { return s.now().Before(s.setupUntil) }

// SetSetupOpenUntil moves that, for a test of what happens after.
func (s *Service) SetSetupOpenUntil(until time.Time) { s.setupUntil = until }

// SetupRequired says whether BillCycle has no account at all, as on its first
// start.
//
// It decides whether the setup page may make an Admin with no credential, so
// it is asked every time and never kept: an answer read once at the start
// would stay true for as long as the server ran, after the first Admin was
// made.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&models.Staff{}).Count(&n).Error; err != nil {
		return false, fmt.Errorf("count the accounts: %w", err)
	}
	return n == 0, nil
}

// setupOpen refuses once the setup page's window has closed.
func (s *Service) setupOpen() error {
	if s.SetupOpen() {
		return nil
	}
	return apierr.SetupClosed("Setup has closed: it is open for %d minutes after BillCycle starts with no account. "+
		"Start BillCycle again to open it, or run billcycle setup on the server.", int(SetupWindow.Minutes()))
}

// CheckSetupPassword says whether a password being chosen for the first Admin
// is a common one, while it is typed, for the setup page to tick the rule
// off. FirstAdmin checks every rule again.
//
// Its length is counted by the page. A password too short or too long to be
// chosen is not looked up: the common list holds none.
func (s *Service) CheckSetupPassword(plain string) (bool, error) {
	if err := s.setupOpen(); err != nil {
		return false, err
	}
	if utf8.RuneCountInString(plain) < password.MinLength || len(plain) > password.MaxLength {
		return false, nil
	}
	return password.IsCommon(plain), nil
}

// CheckNewMember checks somebody to be added, as adding them would, without
// adding anybody, for `billcycle setup` to ask again only the answer that is
// wrong. The error's details name the field.
func CheckNewMember(in NewMember) error {
	_, err := newMember(in)
	return err
}

// FirstAdmin makes the first Admin, with the password they chose, from the
// setup page: on a BillCycle with no account, while the window is open. They
// sign in with it after, as anybody does.
func (s *Service) FirstAdmin(ctx context.Context, in NewMember, plain string) (*models.Staff, error) {
	if err := s.setupOpen(); err != nil {
		return nil, err
	}
	// The role is not asked for. The first account has to be able to add the
	// others: any other role would leave a BillCycle nobody can run, and no
	// page from which to put that right.
	in.Role = models.RoleAdmin
	a, err := newMember(in)
	if err != nil {
		return nil, err
	}
	// BillCycle's own rules: nobody has been able to change them yet, and
	// the setup page says them as they are.
	if err := checkNew(password.Standard, plain, "password"); err != nil {
		return nil, err
	}
	// Hashed before the transaction, which would otherwise keep anybody else
	// waiting for as long as a hash takes, which is long on purpose.
	hash, err := s.hash(ctx, plain)
	if err != nil {
		return nil, err
	}
	now := s.now()
	a.PasswordHash, a.PasswordChangedAt = hash, &now
	if err := s.makeFirst(ctx, a, now, viaSetup); err != nil {
		return nil, err
	}
	s.log.Info("made the first Admin on the setup page", "username", a.Username)
	return a, nil
}

// FirstAdminFromServer makes the first Admin from `billcycle setup`, with a
// temporary password, as `billcycle admins add` does: a password typed at a
// terminal would show as it was typed, so they choose their own when they
// first sign in. It needs no window, and is refused once any account exists.
func (s *Service) FirstAdminFromServer(ctx context.Context, in NewMember) (*WithTemporary, error) {
	in.Role = models.RoleAdmin
	a, err := newMember(in)
	if err != nil {
		return nil, err
	}
	plain, temp, err := s.temporary(ctx, "")
	if err != nil {
		return nil, err
	}
	now := s.now()
	temp.apply(a)
	if err := s.makeFirst(ctx, a, now, viaCommandLine); err != nil {
		return nil, err
	}
	s.log.Info("made the first Admin from the command line", "username", a.Username)
	return &WithTemporary{Staff: *a, Temporary: plain}, nil
}

// makeFirst adds a, the first Admin, refusing once any account exists, so
// that setup cannot add an Admin to a BillCycle in use.
//
// Asking whether an account exists and then making one are two steps, and
// requests sent at once would all get the same answer and each make an
// Admin. So both are done holding a row that one transaction at a time can
// write: the others wait for it, then find the account it made. The row goes
// before the transaction commits, so that nothing is left of it but the
// account.
func (s *Service) makeFirst(ctx context.Context, a *models.Staff, now time.Time, via string) error {
	a.CreatedAt, a.UpdatedAt = now, now
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		claim := models.Setting{Name: setupClaim, UpdatedAt: now, UpdatedBy: via}
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(&claim).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
				return SetupDone()
			}
			return fmt.Errorf("claim setup: %w", err)
		}
		var n int64
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Count(&n).Error; err != nil {
			return fmt.Errorf("count the accounts: %w", err)
		}
		if n > 0 {
			return SetupDone()
		}
		if err := createMember(ctx, tx, a); err != nil {
			return err
		}
		actor := audit.Staff(a.ID, a.Name)
		if via == viaCommandLine {
			actor = audit.System
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: actor, Action: ActionAdded,
			Details: map[string]any{
				"staff_id": a.ID, "name": a.Name, "username": a.Username, "role": a.Role, "via": via,
			},
		}); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Delete(&claim).Error; err != nil {
			return fmt.Errorf("let go of setup: %w", err)
		}
		return nil
	})
}

// SetupDone is the answer to a setup once any account exists: made
// meanwhile by another request or on the server, or long ago. It is what the
// setup routes answer then (middlewares.RequireSetupIncomplete): there is no
// such page now.
func SetupDone() error {
	return apierr.NotFound("BillCycle has been set up already. Sign in to go on.")
}
