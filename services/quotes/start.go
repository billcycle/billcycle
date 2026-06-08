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

package quotes

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// MoveStart moves the start of what the approved quote numbered number
// started to the run of its subscription on the day on, as the new work
// starts later: what it bills every month, and what it bills once with it,
// are billed from that run (subscriptions.MoveStart). A quote not approved,
// or that started no subscription, is a 409. It is the quote's page that
// answers, as it stands then.
func (s *Service) MoveStart(ctx context.Context, by audit.Actor, number, on string) (*Page, error) {
	if _, err := time.Parse(time.DateOnly, on); err != nil {
		return nil, invalid("on", "Choose the run it starts on.")
	}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, err := byNumber(ctx, tx, number)
		if err != nil {
			return err
		}
		switch {
		case q.Status != models.QuoteApproved:
			return apierr.Conflict("%s is not approved: what it starts, starts when it is.", q.Number)
		case q.SubscriptionID == nil:
			return apierr.Conflict("%s started no subscription.", q.Number)
		}
		return s.subs.MoveStart(ctx, tx, by, *q.SubscriptionID, q, on)
	})
	if err != nil {
		return nil, err
	}
	return s.Page(ctx, number)
}
