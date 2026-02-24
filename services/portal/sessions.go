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
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// start begins a session for c's contact, in tx, notes the visit, and
// returns it with the token for its cookie.
func (s *Service) start(ctx context.Context, tx *gorm.DB, c *models.Customer, client Client, now time.Time) (*SignedIn, error) {
	token := utils.NewToken()
	sess := models.PortalSession{
		CustomerID: c.ID, TokenHash: utils.HashToken(token),
		// Set here rather than left to GORM, which would take the wall
		// clock: the session's end is measured from it.
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(SessionFor),
		IPAddress: utils.Truncate(client.IP, 45), UserAgent: utils.Truncate(client.UserAgent, 255),
	}
	if err := tx.WithContext(ctx).Create(&sess).Error; err != nil {
		return nil, fmt.Errorf("start the session: %w", err)
	}
	if err := visited(ctx, tx, c.ID, now); err != nil {
		return nil, err
	}
	c.PortalVisitedAt = &now
	return &SignedIn{Principal: Principal{Customer: *c, Session: sess}, Token: token}, nil
}

// visited notes, through q, that customer id's contact used the portal at
// now, for their page and the list's Portal column.
func visited(ctx context.Context, q *gorm.DB, id uint64, now time.Time) error {
	if err := q.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", id).
		UpdateColumn("portal_visited_at", now).Error; err != nil {
		return fmt.Errorf("note the visit: %w", err)
	}
	return nil
}

// Authenticate finds who a portal cookie belongs to. A session ends thirty
// days after it was last used, and with its customer archived.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	signIn := apierr.Unauthorized("Sign in to go on.")
	if token == "" || len(token) > maxToken {
		return nil, signIn
	}
	var sess models.PortalSession
	err := s.db.WithContext(ctx).Where("token_hash = ?", utils.HashToken(token)).First(&sess).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, signIn
	case err != nil:
		return nil, fmt.Errorf("read the session: %w", err)
	}
	now := s.now()
	if !now.Before(sess.ExpiresAt) {
		if err := s.db.WithContext(ctx).Delete(&models.PortalSession{}, sess.ID).Error; err != nil {
			s.log.Warn("could not delete an ended portal session", "error", err)
		}
		return nil, signIn
	}
	var c models.Customer
	if err := s.db.WithContext(ctx).First(&c, sess.CustomerID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, signIn
		}
		return nil, fmt.Errorf("read the customer: %w", err)
	}
	if c.Archived() {
		if err := s.db.WithContext(ctx).Where("customer_id = ?", c.ID).Delete(&models.PortalSession{}).Error; err != nil {
			s.log.Warn("could not end an archived customer's portal sessions", "error", err)
		}
		return nil, signIn
	}
	renewed := now.Sub(sess.LastSeenAt) >= touchEvery
	if renewed {
		if err := s.touch(ctx, &sess, &c, now); err != nil {
			return nil, err
		}
	}
	return &Principal{Customer: c, Session: sess, Renewed: renewed}, nil
}

// touch notes a session's use at now: it lasts thirty days from now, and the
// customer's last visit is now.
func (s *Service) touch(ctx context.Context, sess *models.PortalSession, c *models.Customer, now time.Time) error {
	expires := now.Add(SessionFor)
	if err := s.db.WithContext(ctx).Model(&models.PortalSession{}).Where("id = ?", sess.ID).
		Updates(map[string]any{"last_seen_at": now, "expires_at": expires}).Error; err != nil {
		return fmt.Errorf("note the session's use: %w", err)
	}
	if err := visited(ctx, s.db, c.ID, now); err != nil {
		return err
	}
	sess.LastSeenAt, sess.ExpiresAt, c.PortalVisitedAt = now, expires, &now
	return nil
}

// SignOut ends the session p is signed in with.
func (s *Service) SignOut(ctx context.Context, p *Principal) error {
	if err := s.db.WithContext(ctx).Delete(&models.PortalSession{}, p.Session.ID).Error; err != nil {
		return fmt.Errorf("end the session: %w", err)
	}
	return nil
}
