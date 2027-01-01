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

package payments

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// What of a payment staff marked to give back as they recorded it
// (models.Payment.GiveBack) waits for a refund of the payment, which takes it
// first, and is listed under Refunds meanwhile (Refunds). Staff can keep it
// as the customer's account credit after all: for a mark made by mistake, or
// a customer who would rather have it come off their next invoice.

// ActionKeptAsCredit is the trail's entry for money marked to give back that
// staff kept as the customer's account credit after all.
const ActionKeptAsCredit = "payments.kept_as_credit"

// KeepAsCredit keeps what of the payment numbered number is marked to give
// back as its customer's account credit after all, as by asks from the
// payment's page, and answers the payment as its page then shows it. The
// payment says from then on that what went to no invoice of it was kept as
// credit, as its receipt then does. A payment with nothing marked to give
// back is refused, and so is one in a currency the customer is no longer
// billed in, as their credit is counted in theirs and nothing is converted:
// that money can only go back.
func (s *Service) KeepAsCredit(ctx context.Context, by audit.Actor, number string) (*Found, error) {
	var out *Found
	var kept int64
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var p models.Payment
		err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ?", strings.TrimSpace(number)).Take(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apierr.NotFound("There is no payment %s.", number)
		}
		if err != nil {
			return fmt.Errorf("find the payment: %w", err)
		}
		if p.GiveBack == 0 {
			return apierr.Conflict("Nothing of %s is marked to give back.", p.Number)
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
			return fmt.Errorf("find the payment's customer: %w", err)
		}
		if p.Currency != c.Currency {
			return apierr.Conflict("%s is in %s, and %s is billed in %s now, so it cannot be their account credit: "+
				"give it back.", p.Number, p.Currency, c.Name, c.Currency)
		}
		now := s.now()
		if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
			Updates(map[string]any{"give_back": 0, "left_over": models.LeftCredit, "updated_at": now}).
			Error; err != nil {
			return fmt.Errorf("keep %s as account credit: %w", p.Number, err)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionKeptAsCredit, About: audit.Payment(p.ID, c.ID),
			Details: map[string]any{"number": p.Number, "customer": c.Name, "amount": p.GiveBack, "currency": p.Currency},
		}); err != nil {
			return err
		}
		var after models.Payment
		if err := tx.WithContext(ctx).Take(&after, p.ID).Error; err != nil {
			return fmt.Errorf("read back the payment: %w", err)
		}
		kept = p.GiveBack
		out, err = s.with(ctx, tx, after)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("money to give back kept as account credit", "payment", out.Payment.ID, "number", out.Payment.Number,
		"amount", kept, "by", by.Name)
	return out, nil
}
