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
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// DeclinedTry is one of autopay's tries the bank declined, as its page shows
// it: where autopay is with its invoice now (InvoiceAutopay), the try, as
// staff's pages show one (Tried) and as it was kept, and the invoice it was
// at.
//
// Latest is whether it is the latest try made at the invoice, whose next
// try, while autopay is retrying it, is InvoiceAutopay.Next. Said is the day
// the next try was to be when this one was declined, as the trail kept it and
// the email that told the customer said it, "" when it was the last. Charged
// is the saved card or bank account it charged, as it is saved now, for its
// expiry, nil once it is saved no longer. Emails are those that told the
// customer it failed, the first first, and Events what the payment provider
// said of it, the latest first.
type DeclinedTry struct {
	*InvoiceAutopay
	Tried   AutopayTry
	Try     models.PaymentTry
	Invoice models.Invoice
	Latest  bool
	Said    string
	Charged *models.PaymentMethod
	Emails  []models.Email
	Events  []models.PaymentEvent
}

// DeclinedTry is the try numbered attempt, from 1, that autopay made at the
// invoice numbered number and the bank declined. A try at it that went
// through, or that is still under way, is not one: its page is the payment's,
// once it makes one.
func (s *Service) DeclinedTry(ctx context.Context, number string, attempt uint64) (*DeclinedTry, error) {
	inv, err := s.sentInvoice(ctx, number)
	if err != nil {
		return nil, err
	}
	// No invoice is tried anywhere near so many times; a number past what the
	// column holds is simply not one of them, rather than a query the engine
	// refuses.
	none := apierr.NotFound("Autopay has no failed try %d at %s.", attempt, numberOf(inv))
	if attempt > math.MaxInt32 {
		return nil, none
	}
	var try models.PaymentTry
	err = s.db.WithContext(ctx).Scopes(declinedTries).Where("payment_tries.attempt = ?", attempt).
		Where("payment_tries.id IN (?)",
			s.db.Model(&models.PaymentTryInvoice{}).Select("try_id").Where("invoice_id = ?", inv.ID)).
		Order("payment_tries.id DESC").Take(&try).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, none
	case err != nil:
		return nil, fmt.Errorf("find autopay's try %d at %s: %w", attempt, numberOf(inv), err)
	}
	a, err := s.autopayAt(ctx, inv)
	if err != nil {
		return nil, err
	}
	out := &DeclinedTry{
		InvoiceAutopay: a, Tried: autopayTryOf(try, nil), Try: try, Invoice: inv,
		Latest: try.Attempt == inv.AutopayTries, Emails: []models.Email{}, Events: []models.PaymentEvent{},
	}
	// A try keeps the card or bank account it charged as it was, but not which
	// saved one it was, so the one saved now with the same name gives its
	// expiry.
	var saved []models.PaymentMethod
	if err := s.db.WithContext(ctx).
		Where("customer_id = ? AND kind = ? AND card_brand = ? AND bank_name = ? AND last4 = ?",
			try.CustomerID, try.Method, try.CardBrand, try.BankName, try.Last4).
		Order("id DESC").Limit(1).Find(&saved).Error; err != nil {
		return nil, fmt.Errorf("find the card autopay's try %d charged: %w", try.ID, err)
	}
	if len(saved) > 0 {
		out.Charged = &saved[0]
	}
	if err := s.db.WithContext(ctx).Where("dedupe_key = ?", failedKey(try)).Order("id").Find(&out.Emails).
		Error; err != nil {
		return nil, fmt.Errorf("find the email that said autopay's try %d failed: %w", try.ID, err)
	}
	// The trail says each event by its name, as a payment's does, so what the
	// provider sent, which can be large, is left where it is.
	if err := s.db.WithContext(ctx).Model(&models.PaymentEvent{}).
		Select("id", "provider", "event_id", "event_type", "status", "received_at", "handled_at").
		Where("try_id = ?", try.ID).Order("received_at DESC, id DESC").Find(&out.Events).Error; err != nil {
		return nil, fmt.Errorf("read what the payment provider said of autopay's try %d: %w", try.ID, err)
	}
	if out.Said, err = s.saidNext(ctx, inv, try); err != nil {
		return nil, err
	}
	return out, nil
}

// failedKey is what the email that tells the customer try failed is kept
// under, so that it goes once however often its event comes.
func failedKey(try models.PaymentTry) string { return fmt.Sprintf("autopay_failed:%d", try.ID) }

// saidNext is the day of the next try at inv, as the trail kept it when try
// was declined, which the email to the customer said too: the retry days may
// have changed since, and a try made now comes before its day. A try that
// was the last has none, and gave up on the invoice instead.
func (s *Service) saidNext(ctx context.Context, inv models.Invoice, try models.PaymentTry) (string, error) {
	var entries []models.Activity
	if err := s.db.WithContext(ctx).Select("id", "details").
		Where("subject_kind = ? AND subject_id = ? AND action = ?", models.SubjectInvoice, inv.ID,
			ActionAutopayDeclined).Order("id").Find(&entries).Error; err != nil {
		return "", fmt.Errorf("read what the trail said of autopay's try %d: %w", try.ID, err)
	}
	said := ""
	for _, e := range entries {
		var d struct {
			Try  uint64 `json:"try"`
			Next string `json:"next"`
		}
		// An entry whose details are not what autopay writes says nothing of
		// the try.
		if json.Unmarshal([]byte(e.Details), &d) == nil && d.Try == try.ID {
			said = d.Next
		}
	}
	return said, nil
}
