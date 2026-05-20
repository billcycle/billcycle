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

package creditnotes

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// ActionVoided is the trail's entry for a credit note voided.
const ActionVoided = "credit_notes.voided"

// Void voids the credit note numbered number, as by voids it, once typed is
// its number, as the page asks to be sure, and answers the credit note as
// its page then shows it. Voiding takes back what is left of it, so its
// customer holds that much less credit; what invoices took of it, and what
// went back to the customer, stays as it is. It keeps its number, so the
// year's numbers keep no gaps, and its PDF is stamped void. It cannot be
// undone: credit given by mistake is given again with a new credit note.
//
// Only one with credit left is voided, as the page offers it only then: one
// used up, refunded or voided already is refused.
func (s *Service) Void(ctx context.Context, by audit.Actor, number, typed string) (*One, error) {
	if strings.TrimSpace(typed) != number {
		return nil, invalid("confirm", "Type %s to confirm.", number)
	}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		n, c, err := lockedNote(ctx, tx, number)
		if err != nil {
			return err
		}
		switch {
		case n.Status == models.CreditNoteVoid:
			return apierr.Conflict("%s was voided already.", n.Number)
		case n.Unused <= 0:
			return apierr.Conflict("Nothing is left of %s to void.", n.Number)
		}
		now := s.now()
		if err := tx.WithContext(ctx).Model(&models.CreditNote{}).Where("id = ?", n.ID).Updates(map[string]any{
			"status": models.CreditNoteVoid, "unused": 0, "taken_back": n.TakenBack + n.Unused,
			"voided_on": s.Today(), "voided_at": now, "voided_by": utils.Truncate(by.Name, 255), "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("void credit note %s: %w", n.Number, err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionVoided, About: audit.CreditNote(n.ID, c.ID),
			Details: map[string]any{
				"number": n.Number, "customer": c.Name, "amount": n.Unused, "currency": n.Currency,
			},
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("credit note voided", "number", number, "by", by.Name)
	return s.One(ctx, number)
}
