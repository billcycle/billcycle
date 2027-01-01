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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// startSession begins a session for an account, in tx, to last at the most
// lasts, opened via a local password or the directory's, and returns it
// with the token for its cookie. A session begun while two-step sign-in is
// on (twoStep) has yet to take that step, and may do nothing else until it
// has.
func startSession(ctx context.Context, tx *gorm.DB, staffID uint64, client Client, now time.Time, lasts time.Duration,
	via string, twoStep bool,
) (models.StaffSession, string, error) {
	token := utils.NewToken()
	sess := models.StaffSession{
		StaffID: staffID, TokenHash: utils.HashToken(token),
		// Set here rather than left to GORM, which would take the wall
		// clock: the session's age is measured against it.
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(lasts), RecentAuthAt: now,
		IPAddress: utils.Truncate(client.IP, 45), UserAgent: utils.Truncate(client.UserAgent, 255), Via: via,
		NeedsTwoStep: twoStep,
	}
	if err := tx.WithContext(ctx).Create(&sess).Error; err != nil {
		return models.StaffSession{}, "", fmt.Errorf("start the session: %w", err)
	}
	return sess, token, nil
}

// Authenticate finds who a session cookie belongs to. A session ends at the
// longest it may last, or once it has gone unused as long as Settings › Staff
// sign-in allows, and with the account that is turned off. A directory
// account's ends while the directory is off, and once its groups give it no
// role. One opened with the password alone while two-step sign-in was on
// ends once it is turned off, before its code is typed.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	signIn := apierr.Unauthorized("Sign in to go on.")
	if token == "" {
		return nil, signIn
	}
	var sess models.StaffSession
	err := s.db.WithContext(ctx).Where("token_hash = ?", utils.HashToken(token)).First(&sess).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, signIn
	case err != nil:
		return nil, fmt.Errorf("read the session: %w", err)
	}
	now, p := s.now(), s.policy()
	// A session still waiting for its code when two-step sign-in is turned
	// off was never let in, and its sign-in never noted. Letting it in now
	// would leave Activity and the account's last sign-in without it, so it
	// ends: the password, which is all a sign-in asks then, lets its owner
	// in again, noted as any sign-in is.
	if ended(sess, p.SessionLasts, p.IdleAfter, now) || sess.NeedsTwoStep && !p.TwoStep {
		if err := s.db.WithContext(ctx).Delete(&models.StaffSession{}, sess.ID).Error; err != nil {
			s.log.Warn("could not delete an ended session", "error", err)
		}
		return nil, signIn
	}
	var a models.Staff
	if err := s.db.WithContext(ctx).First(&a, sess.StaffID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, signIn
		}
		return nil, fmt.Errorf("read the account: %w", err)
	}
	if a.Disabled || a.Source == models.SourceDirectory && (!p.Directory || a.Role == "") {
		if err := s.db.WithContext(ctx).Where("staff_id = ?", a.ID).Delete(&models.StaffSession{}).Error; err != nil {
			s.log.Warn("could not end a turned-off account's sessions", "error", err)
		}
		return nil, signIn
	}
	if now.Sub(sess.LastSeenAt) >= touchEvery {
		// Noting the use can wait for a later request while SQLite is busy
		// with a long write, an import's, which would keep this request
		// waiting and then fail it, as a page that polls the import would.
		// A minute is all an idle timeout of half an hour needs noted.
		err := db.TryWrite(s.db, func(gdb *gorm.DB) error {
			return gdb.WithContext(ctx).Model(&models.StaffSession{}).Where("id = ?", sess.ID).
				Update("last_seen_at", now).Error
		})
		switch {
		case errors.Is(err, db.ErrBusy):
			// The next request notes it.
		case err != nil:
			return nil, fmt.Errorf("note the session's use: %w", err)
		default:
			sess.LastSeenAt = now
		}
	}
	return &Principal{Staff: a, Session: sess}, nil
}

// ended reports whether a session has passed one of its limits at now: the
// longest it may last, which it began with (ExpiresAt) and which the
// settings now give (longest, from when it began), or how long it may go
// unused (idle). A shorter longest so ends the sessions open at once, and a
// longer one is for the sessions begun after it; how long one may go unused
// is the settings' now, either way.
func ended(sess models.StaffSession, longest, idle time.Duration, now time.Time) bool {
	ends := sess.ExpiresAt
	if byNow := sess.CreatedAt.Add(longest); byNow.Before(ends) {
		ends = byNow
	}
	return !now.Before(ends) || !now.Before(sess.LastSeenAt.Add(idle))
}

// SignOut ends the session whose cookie holds token, whatever state it is
// in. It goes by the token alone, never by a session read first: a session
// that could not be read when the request came in, the database failing
// then, must still end, or signing out would leave it working for whoever
// holds its token. No token is nothing to end.
func (s *Service) SignOut(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	if err := s.db.WithContext(ctx).Where("token_hash = ?", utils.HashToken(token)).
		Delete(&models.StaffSession{}).Error; err != nil {
		return fmt.Errorf("end the session: %w", err)
	}
	return nil
}

// Sessions are where p is signed in, the newest first, with the sessions
// that have ended left out.
func (s *Service) Sessions(ctx context.Context, p *Principal) ([]models.StaffSession, error) {
	var rows []models.StaffSession
	if err := s.db.WithContext(ctx).Where("staff_id = ?", p.Staff.ID).
		Order("created_at DESC").Order("id DESC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the sessions: %w", err)
	}
	now, rules := s.now(), s.policy()
	live := rows[:0]
	for _, r := range rows {
		if !ended(r, rules.SessionLasts, rules.IdleAfter, now) {
			live = append(live, r)
		}
	}
	return live, nil
}

// EndSession signs p out of another of their sessions. Their own is ended
// with SignOut, which also clears its cookie.
func (s *Service) EndSession(ctx context.Context, p *Principal, id uint64) error {
	if id == p.Session.ID {
		return apierr.Validation("That is the session you are using now: sign out to end it.")
	}
	res := s.db.WithContext(ctx).Where("id = ? AND staff_id = ?", id, p.Staff.ID).Delete(&models.StaffSession{})
	if res.Error != nil {
		return fmt.Errorf("end the session: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return apierr.NotFound("That session has already ended.")
	}
	return nil
}

// EndOtherSessions signs p out everywhere but here, and says how many
// sessions that ended.
func (s *Service) EndOtherSessions(ctx context.Context, p *Principal) (int, error) {
	now := s.now()
	var n int
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		ended, err := endOthers(ctx, tx, p.Staff.ID, p.Session.ID)
		if err != nil {
			return err
		}
		n = len(ended)
		if n == 0 {
			return nil
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: p.Actor(), Action: ActionSignedOutOthers, Details: map[string]any{"sessions": n},
		})
	})
	return n, err
}

// endOthers deletes an account's sessions but one, in tx, and returns those
// it deleted. Keep zero to end them all.
func endOthers(ctx context.Context, tx *gorm.DB, staffID, keep uint64) ([]models.StaffSession, error) {
	var rows []models.StaffSession
	if err := tx.WithContext(ctx).Where("staff_id = ? AND id <> ?", staffID, keep).
		Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the sessions: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if err := tx.WithContext(ctx).Where("staff_id = ? AND id <> ?", staffID, keep).
		Delete(&models.StaffSession{}).Error; err != nil {
		return nil, fmt.Errorf("end the sessions: %w", err)
	}
	return rows, nil
}

// ConfirmPassword takes p's password again, so the session may for the next
// RecentWindow make the changes that ask for it. A wrong one counts towards
// the account's lock like any other: a session left open must not be a way
// to guess the password behind it. A directory account's is the directory's
// to take, which checks its role again as well.
func (s *Service) ConfirmPassword(ctx context.Context, p *Principal, plain string, client Client) (*Principal, error) {
	if p.Staff.Source == models.SourceDirectory {
		return s.confirmWithDirectory(ctx, p, plain, client)
	}
	if _, err := s.checkOwn(ctx, p, plain, client, "password"); err != nil {
		return nil, err
	}
	now := s.now()
	if err := s.db.WithContext(ctx).Model(&models.StaffSession{}).Where("id = ?", p.Session.ID).
		Update("recent_auth_at", now).Error; err != nil {
		return nil, fmt.Errorf("note the password: %w", err)
	}
	out := *p
	out.Session.RecentAuthAt = now
	return &out, nil
}

// sweep deletes the sessions past a limit, as Authenticate would end them,
// and the reset links that ran out, then whatever else each clean-up deletes
// (Options.AlsoSweep).
func (s *Service) sweep(ctx context.Context) error {
	now, p := s.now(), s.policy()
	res := s.db.WithContext(ctx).
		Where("expires_at <= ? OR created_at <= ? OR last_seen_at <= ?", now, now.Add(-p.SessionLasts), now.Add(-p.IdleAfter)).
		Delete(&models.StaffSession{})
	if res.Error != nil {
		return fmt.Errorf("delete ended sessions: %w", res.Error)
	}
	if res.RowsAffected > 0 {
		s.log.Debug("deleted ended sessions", "count", res.RowsAffected)
	}
	// What a reset did is on the Activity page; its row is of no use once
	// the link has run out.
	if err := s.db.WithContext(ctx).Where("expires_at <= ?", now).Delete(&models.PasswordReset{}).Error; err != nil {
		return fmt.Errorf("delete reset links that ran out: %w", err)
	}
	if s.more != nil {
		return s.more(ctx)
	}
	return nil
}
