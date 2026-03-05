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
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// InviteFor is how long an invitation's link works, once: a week, as the
// contact did not ask for it and may open it days later. After that they
// ask for a link on the sign-in page, as anyone does.
const InviteFor = 7 * 24 * time.Hour

// ActionInvited is the trail's name for the invitation, on the customer's
// Activity.
const ActionInvited = "portal.invited"

// Invite emails the contact of c, a customer being added, a link to sign in
// to the portal, as staff, by, ask with the new customer form's switch. It
// runs in tx, the transaction that adds the customer, so that a customer
// said to be invited always was, and one whose invitation could not be
// queued is not added either.
func (s *Service) Invite(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, now time.Time) error {
	if err := s.queueLink(ctx, tx, c, models.SignInInvited, by.Name, now); err != nil {
		return err
	}
	if err := s.invited(ctx, tx, by, c, ActionInvited, now); err != nil {
		return err
	}
	s.log.Info("contact invited to the portal", "customer", c.Slug)
	return nil
}

// invited records on c, in tx, that staff sent its contact a way in at now,
// and on its Activity which and to where, as action.
func (s *Service) invited(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, action string, now time.Time) error {
	if err := tx.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", c.ID).
		Update("portal_invited_at", now).Error; err != nil {
		return fmt.Errorf("record the invitation: %w", err)
	}
	c.PortalInvitedAt = &now
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: action, About: audit.Customer(c.ID),
		Details: map[string]any{"name": c.Name, "contact": c.Contact, "to": c.Email},
	})
}
