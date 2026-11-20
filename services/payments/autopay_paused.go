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
	"net/mail"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/utils"
)

// tellPaused emails each customer whose autopay is paused as Settings keeps
// it from the method they chose, or as that can't pay the currency they are
// billed in (chargedNow), and reports how many it told. Nothing else would
// tell them: they turned autopay on so as not to look, and nothing of theirs
// has changed.
//
// It goes with the first pass of the day (lookAutopay), so that a switch
// turned off by mistake can be turned on again before anybody hears of it. A
// customer is told once each time autopay is paused, which the agreement it
// charged under keeps (models.AutopayAgreement.PausedToldAt) until autopay
// charges them again. Each is told on their own, so that one that meets
// trouble stops no other; the first trouble is reported.
func (s *Service) tellPaused(ctx context.Context) (int, error) {
	if s.receipts.Outbox == nil {
		return 0, nil
	}
	told := 0
	var trouble error
	var after uint64
	for {
		var cs []models.Customer
		if err := s.db.WithContext(ctx).Where("id > ? AND autopay = ? AND archived_at IS NULL", after, models.AutopayOn).
			Order("id").Limit(autopayBatch).Find(&cs).Error; err != nil {
			return told, errors.Join(trouble, fmt.Errorf("find the customers on autopay: %w", err))
		}
		charged, err := s.chargedNow(ctx, s.db, cs...)
		if err != nil {
			return told, errors.Join(trouble, err)
		}
		known, err := s.pausedKnown(ctx, cs)
		if err != nil {
			return told, errors.Join(trouble, err)
		}
		var again []uint64
		for _, c := range cs {
			after = c.ID
			now := charged[c.ID]
			switch {
			case now.method != nil && known[c.ID]:
				again = append(again, c.ID)
			case now.leftOut != nil && !known[c.ID]:
				ok, err := s.tellPausedTo(ctx, c.ID)
				if err != nil {
					s.log.Error("could not email that autopay is paused", "customer", c.ID, "error", err)
					if trouble == nil {
						trouble = fmt.Errorf("tell customer %d autopay is paused: %w", c.ID, err)
					}
				}
				if ok {
					told++
				}
			}
		}
		if len(again) > 0 {
			if err := s.db.WithContext(ctx).Model(&models.AutopayAgreement{}).
				Where("customer_id IN ? AND ended_at IS NULL", again).Update("paused_told_at", nil).Error; err != nil {
				return told, errors.Join(trouble, fmt.Errorf("note whose autopay charges again: %w", err))
			}
		}
		if len(cs) < autopayBatch {
			return told, trouble
		}
	}
}

// pausedKnown are those of customers cs who were told autopay is paused under
// the agreement in force, by id.
func (s *Service) pausedKnown(ctx context.Context, cs []models.Customer) (map[uint64]bool, error) {
	ids := make([]uint64, len(cs))
	for i, c := range cs {
		ids[i] = c.ID
	}
	var told []uint64
	if err := s.db.WithContext(ctx).Model(&models.AutopayAgreement{}).
		Where("customer_id IN ? AND ended_at IS NULL AND paused_told_at IS NOT NULL", ids).
		Pluck("customer_id", &told).Error; err != nil {
		return nil, fmt.Errorf("find who was told autopay is paused: %w", err)
	}
	known := make(map[uint64]bool, len(told))
	for _, id := range told {
		known[id] = true
	}
	return known, nil
}

// tellPausedTo queues the email that tells the contact of the customer with
// id autopay is paused, and notes it on the agreement in force; and reports
// whether it did. Nobody is told who has chosen another method since they
// were found, or turned autopay off, or whom another server has told; nor one
// with no address to write to, who is once they have one.
func (s *Service) tellPausedTo(ctx context.Context, id uint64) (bool, error) {
	told := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		told = false
		var c models.Customer
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&c, id).Error; err != nil {
			return fmt.Errorf("lock customer %d: %w", id, err)
		}
		charged, err := s.chargedNow(ctx, tx, c)
		if err != nil {
			return err
		}
		m := charged[c.ID].leftOut
		if m == nil || strings.TrimSpace(c.Email) == "" {
			return nil
		}
		var a models.AutopayAgreement
		if err := tx.WithContext(ctx).Where("customer_id = ? AND ended_at IS NULL", c.ID).Order("id DESC").Limit(1).
			Find(&a).Error; err != nil {
			return fmt.Errorf("read customer %d's autopay agreement: %w", c.ID, err)
		}
		if a.ID == 0 || a.PausedToldAt != nil {
			return nil
		}
		waiting, err := s.leftToPay(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		now := s.now()
		if err := tx.WithContext(ctx).Model(&a).Update("paused_told_at", now).Error; err != nil {
			return fmt.Errorf("note that customer %d was told: %w", c.ID, err)
		}
		told = true
		return s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateAutopayPaused, Language: c.Language,
			To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID,
			Params: map[string]any{
				"customer": c.Name, "first": utils.FirstName(c.Contact), "why": s.leftOutBy(c, *m),
				"method": s.methodNamed(c.Language, *m), "currency": s.currencyOf(c), "invoices": waiting,
				"methods": s.methodsPage,
			},
			DedupeKey: fmt.Sprintf("autopay_paused:%d:%d", a.ID, now.Unix()),
		})
	})
	return told && err == nil, err
}

// leftOutBy is what keeps autopay from m, the saved method customer c chose
// for it (Autopay.LeftOut).
func (s *Service) leftOutBy(c models.Customer, m models.PaymentMethod) string {
	if !paysIn(m.Kind, s.currencyOf(c)) {
		return LeftOutCurrency
	}
	return m.Kind
}

// leftToPay are the invoices autopay would have charged the customer with id
// for, read through tx, which wait for them to pay now that it is paused, as
// the email that tells them lists each: its number, what is owed of it and
// the day it is due, as the business writes one. One a bank payment is
// clearing for all of waits for the bank, and not for them.
func (s *Service) leftToPay(ctx context.Context, tx *gorm.DB, id uint64) ([]map[string]any, error) {
	var invs []models.Invoice
	if err := tx.WithContext(ctx).Where("customer_id = ? AND status = ? AND autopay_state IN ?", id,
		models.InvoiceDue, []string{models.AutopayWaiting, models.AutopayRetrying}).
		Order("due_on").Order("id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the invoices autopay would have charged: %w", err)
	}
	format := s.settings.Current().General.DateFormat
	waiting := make([]map[string]any, 0, len(invs))
	for _, inv := range invs {
		if inv.Payable() == 0 {
			continue
		}
		waiting = append(waiting, map[string]any{
			"number": numberOf(inv), "amount": utils.Money(inv.Payable(), inv.Currency),
			"due": utils.WriteDay(format, inv.DueOn),
		})
	}
	return waiting, nil
}
