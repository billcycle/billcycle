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

package invoices

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// ActionNoteGivenBack is the trail's entry, about a credit note, for the
// share of its credit an invoice gave back as it was voided. It names the
// invoice by number and id (invoice_id), so that the credit note's history
// still tells of the share it gave that invoice, once nothing else does.
const ActionNoteGivenBack = "credit_notes.given_back"

// notesOn are the shares of credit notes' credit invoice inv holds, read
// through tx, the first applied first.
func notesOn(ctx context.Context, tx *gorm.DB, inv *models.Invoice) ([]models.CreditNoteAllocation, error) {
	var out []models.CreditNoteAllocation
	if err := tx.WithContext(ctx).Where("invoice_id = ?", inv.ID).Order("id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("read the credit notes that paid %s: %w", *inv.Number, err)
	}
	return out, nil
}

// giveBackNotes gives each credit note its shares of inv back, through tx,
// as by voids inv, at now: a void one takes them back with the rest of it,
// as voiding took what was left of it, and any other holds them again, open,
// whatever it was before. The shares are then gone from inv, which credit
// notes have paid nothing of, and each credit note's trail has an entry for
// what it got back. A credit note is a row of its own, locked as it changes,
// so that what it holds is what is there.
func giveBackNotes(ctx context.Context, tx *gorm.DB, by audit.Actor, inv *models.Invoice,
	shares []models.CreditNoteAllocation, now time.Time,
) error {
	if len(shares) == 0 {
		return nil
	}
	// A credit note applied twice to inv gets both back at once.
	each, order := map[uint64]int64{}, []uint64{}
	for _, a := range shares {
		if _, ok := each[a.CreditNoteID]; !ok {
			order = append(order, a.CreditNoteID)
		}
		each[a.CreditNoteID] += a.Amount
	}
	for _, id := range order {
		var n models.CreditNote
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&n, id).Error; err != nil {
			return fmt.Errorf("find the credit notes that paid %s: %w", *inv.Number, err)
		}
		amount := each[id]
		changes := map[string]any{"updated_at": now}
		if n.Status == models.CreditNoteVoid {
			changes["taken_back"] = n.TakenBack + amount
		} else {
			changes["unused"], changes["status"] = n.Unused+amount, models.CreditNoteOpen
		}
		if err := tx.WithContext(ctx).Model(&models.CreditNote{}).Where("id = ?", n.ID).Updates(changes).
			Error; err != nil {
			return fmt.Errorf("give credit note %s back its share of %s: %w", n.Number, *inv.Number, err)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionNoteGivenBack, About: audit.CreditNote(n.ID, n.CustomerID),
			Details: map[string]any{
				"number": n.Number, "invoice": *inv.Number, "invoice_id": inv.ID, "amount": amount,
				"currency": n.Currency, "void": n.Status == models.CreditNoteVoid,
			},
		}); err != nil {
			return err
		}
	}
	if err := tx.WithContext(ctx).Where("invoice_id = ?", inv.ID).Delete(&models.CreditNoteAllocation{}).
		Error; err != nil {
		return fmt.Errorf("take the credit notes' shares off %s: %w", *inv.Number, err)
	}
	return nil
}
