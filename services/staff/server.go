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
	"fmt"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// The changes made on the server itself, from `billcycle admins`.
//
// Admin cannot be the only way into admin. The first Admin has nobody to add
// them, and an Admin who has lost their password, with no other Admin to set
// a temporary one, has nobody to sign in as. Having the server's
// configuration and database is the credential here, as it is for the server.
// The trail records these as BillCycle's, from the command line.

// viaCommandLine marks an entry in the trail as made on the server.
const viaCommandLine = "command_line"

// AddAdminFromServer adds an Admin with a temporary password.
func (s *Service) AddAdminFromServer(ctx context.Context, in NewMember) (*WithTemporary, error) {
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
	a.CreatedAt, a.UpdatedAt = now, now
	temp.apply(a)
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := createMember(ctx, tx, a); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.System, Action: ActionAdded,
			Details: map[string]any{
				"staff_id": a.ID, "name": a.Name, "username": a.Username, "role": a.Role, "via": viaCommandLine,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("added an Admin from the command line", "username", a.Username)
	return &WithTemporary{Staff: *a, Temporary: plain}, nil
}

// TemporaryPasswordFromServer gives an account a temporary password in place
// of its own, signs it out everywhere, lifts any lock, and turns it on if it
// was turned off: the way back in for somebody who has lost their password.
func (s *Service) TemporaryPasswordFromServer(ctx context.Context, username string) (*WithTemporary, error) {
	a, err := s.byUsername(ctx, NormalizeUsername(username))
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, apierr.NotFound("Nobody has the username %q.", NormalizeUsername(username))
	}
	plain, temp, err := s.temporary(ctx, "")
	if err != nil {
		return nil, err
	}
	var signedOut int
	a, err = s.change(ctx, audit.System, a.ID, func(tx *gorm.DB, a *models.Staff) (string, map[string]any, error) {
		ended, err := endOthers(ctx, tx, a.ID, 0)
		if err != nil {
			return "", nil, err
		}
		signedOut = len(ended)
		details := map[string]any{"signed_out": signedOut, "via": viaCommandLine}
		if a.Disabled {
			details["turned_on"] = true
		}
		temp.apply(a)
		a.FailedSignIns, a.LastFailedSignInAt, a.LockedUntil, a.Disabled = 0, nil, nil, false
		return ActionTemporarySet, details, nil
	})
	if err != nil {
		return nil, err
	}
	return &WithTemporary{Staff: *a, Temporary: plain, SignedOut: signedOut}, nil
}

// Admins are the Admins, turned off or not, by name, for the command line to
// list.
func (s *Service) Admins(ctx context.Context) ([]models.Staff, error) {
	var admins []models.Staff
	if err := s.db.WithContext(ctx).Where("role = ?", models.RoleAdmin).Order("name").Order("id").
		Find(&admins).Error; err != nil {
		return nil, fmt.Errorf("read the Admins: %w", err)
	}
	return admins, nil
}
