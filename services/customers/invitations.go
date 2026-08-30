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

package customers

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// InviteAll invites to the portal every customer the list with options o
// holds, as staff, by, ask from Customers with its Portal filter at Never
// signed in: each one's contact, its billing contact, is emailed the
// invitation the new customer form's switch sends (Inviter.Invite), which
// goes on the customer's Activity. It answers how many were invited.
//
// shown is how many customers the list showed when they were asked to be
// invited. When it holds another number now, nobody is, and the refusal
// says how many it holds, for the list to be looked at again: staff agree
// to so many emails, not to whoever the list holds by the time they go.
// The invitations go together, in one transaction, or not at all. Only
// the customers never invited are invited at once, and never the
// archived, who cannot sign in; the rest are invited one by one, from
// their page.
func (s *Service) InviteAll(ctx context.Context, by audit.Actor, o ListOptions, shown int64) (int, error) {
	switch {
	case o.Portal != models.PortalNever:
		return 0, apierr.Validation("Only the customers who never signed in are invited all at once: filter the " +
			"list by Never signed in.").WithDetails(map[string]any{"field": "portal"})
	case o.Status == StatusArchived:
		return 0, apierr.Validation("Archived customers cannot sign in to the portal.").
			WithDetails(map[string]any{"field": "status"})
	case s.inviter == nil:
		return 0, errors.New("invite the customers: the service has no inviter")
	}
	now := s.now()
	var listed []models.Customer
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, _, err := s.listed(tx.WithContext(ctx), o)
		if err != nil {
			return err
		}
		// The customers the list holds are held first, so that two members
		// of staff asking at once do not both invite them: the second reads
		// the list again once the first is done, and finds it changed.
		var held []uint64
		if err := db.LockForUpdate(q).Order("id").Pluck("id", &held).Error; err != nil {
			return fmt.Errorf("hold the customers to invite: %w", err)
		}
		listed = nil
		if err := q.Order("name_key").Order("id").Find(&listed).Error; err != nil {
			return fmt.Errorf("read the customers to invite: %w", err)
		}
		switch n := int64(len(listed)); {
		case n != shown:
			return apierr.Conflict("The list has changed: %s now. Look again.", customersCounted(n))
		case n == 0:
			return apierr.Validation("There is nobody on the list to invite.")
		}
		for i := range listed {
			if err := s.inviter.Invite(ctx, tx, by, &listed[i], now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.log.Info("customers invited to the portal", "count", len(listed), "by", by.Name)
	return len(listed), nil
}

// customersCounted is n customers in words: "no customers", "1 customer",
// "1,234 customers".
func customersCounted(n int64) string {
	switch n {
	case 0:
		return "no customers"
	case 1:
		return "1 customer"
	}
	return utils.Whole(int(n)) + " customers"
}
