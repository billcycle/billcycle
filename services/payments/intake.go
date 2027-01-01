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
	"io"
	"net/http"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// MaxEvent is the largest payment event taken in, in bytes: many times what
// any event Stripe sends comes to, and a limit on what a sender that is not
// the provider can have BillCycle read before its signature is checked.
const MaxEvent = 1 << 20

// The longest event ID and type kept, as their columns hold. Stripe's are a
// few dozen characters; one longer is not the provider's.
const (
	maxEventID   = 191
	maxEventType = 128
)

// Receive takes in an event the payment provider called name sent, as it
// came: its headers, and its body, read here up to MaxEvent. Its signature is
// checked before anything else reads it, and it is kept once however often
// the provider sends it, and the worker nudged to apply it (RunEvents). The
// provider is answered as soon as the event is kept, whatever applying it
// comes to: Stripe sends an event again until it is answered, and gives up
// on an address that keeps it waiting.
//
// It is refused, and the provider sends it again later, when this server
// takes no payments through name (404), has not put that provider in force
// yet (503, as Stripe's keys are not saved), or its signature does not check
// out with the secret this server has for it (400, invalid_signature). One too large to be
// the provider's (413), or that is not an event (400), is refused for good.
// An event BillCycle does not use is kept all the same, as ignored, so that
// staff see everything the provider said.
func (s *Service) Receive(ctx context.Context, name string, header http.Header, body io.Reader) error {
	from := s.named(name)
	if from == nil {
		return apierr.NotFound("This server takes no payments through %q.", name)
	}
	raw, err := io.ReadAll(io.LimitReader(body, MaxEvent+1))
	if err != nil {
		return apierr.BadRequest("The event could not be read.").Wrap(err)
	}
	if len(raw) > MaxEvent {
		return apierr.TooLarge("An event is %d bytes at most.", MaxEvent)
	}
	if err := from.VerifyWebhook(ctx, header, raw); err != nil {
		if errors.Is(err, provider.ErrUnavailable) {
			return apierr.Unavailable("Payments are not set up on this server yet. Send the event again later.").
				Wrap(err)
		}
		return apierr.InvalidSignature("The event's signature does not check out with the signing secret this " +
			"server has.").Wrap(err)
	}
	ev, err := readEvent(from, raw)
	if err != nil {
		return err
	}
	kept, err := s.keepEvent(ctx, name, ev, raw, false)
	if err != nil {
		return err
	}
	if kept {
		s.log.Info("payment event received", "provider", name, "event", ev.ID, "type", ev.Type)
		s.NudgeEvents()
	}
	return nil
}

// readEvent reads raw, an event provider p sent or listed, as one BillCycle
// can keep, and refuses it when it is not one: not an event, or with an ID or
// a type longer than the provider's are, or not text.
func readEvent(p Online, raw []byte) (provider.Event, error) {
	ev, err := p.ParseEvent(raw)
	switch {
	case err != nil:
		return ev, apierr.BadRequest("That is not an event BillCycle can read.").Wrap(err)
	case len(ev.ID) > maxEventID || len(ev.Type) > maxEventType:
		return ev, apierr.BadRequest("The event's ID or type is longer than an event's can be.")
	case !utf8.Valid(raw):
		return ev, apierr.BadRequest("The event is not text.")
	}
	return ev, nil
}

// keepEvent keeps ev, which the provider called name sent as raw, unless it
// is kept already, and reports whether it was kept now. caughtUp is an event
// the catch-up found at the provider rather than one the provider sent.
//
// It is kept with what it is about in BillCycle, as far as is known now
// (about), so that its row says whose it is even before it is applied. One
// of a kind BillCycle does not use (usedKinds) is kept as ignored, and never
// tried.
func (s *Service) keepEvent(ctx context.Context, name string, ev provider.Event, raw []byte,
	caughtUp bool,
) (bool, error) {
	now := s.now()
	at := ev.OccurredAt
	if at.IsZero() {
		at = now
	}
	e := models.PaymentEvent{
		Provider: name, EventID: ev.ID, EventType: ev.Type, Kind: string(ev.Kind), OccurredAt: at,
		ReceivedAt: now, CaughtUp: caughtUp, Payload: string(raw), Status: models.EventPending,
		NextAttemptAt: &now, ProviderPayment: utils.Truncate(ev.PaymentID, 255),
		ProviderCharge: utils.Truncate(ev.ChargeID, 255), ProviderMethod: utils.Truncate(ev.PaymentMethodID, 255),
		CreatedAt: now, UpdatedAt: now,
	}
	if !usedKinds[ev.Kind] {
		e.Status, e.NextAttemptAt, e.ProcessedAt = models.EventIgnored, nil, &now
	}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		row := e
		if err := s.about(ctx, tx, &row); err != nil {
			return err
		}
		// Kept already, the event is refused by the index on its ID: the
		// provider sent it again, or the catch-up found it as it arrived.
		return tx.WithContext(db.ExpectDuplicate(ctx)).Create(&row).Error
	})
	switch {
	case db.IsDuplicateKey(err):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("keep payment event %s: %w", ev.ID, err)
	}
	return true, nil
}

// about fills in what e is about in BillCycle, as far as is known, through
// tx: the try that asked for the payment it names, the payment that try
// became, or that a refund or a dispute names, and their customer, money and
// what paid it. What is not known yet stays as it is, as when the event
// arrives before the page that paid has heard back from the provider: each
// try at applying it fills it in again.
//
// A refund or a dispute may name the charge alone, as PayPal's name the
// capture and not the order BillCycle asked for the payment by: its payment
// is the one that charge paid, once BillCycle has recorded it.
func (s *Service) about(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent) error {
	if e.ProviderPayment == "" && e.ProviderCharge != "" {
		var p models.Payment
		if err := tx.WithContext(ctx).Where("provider = ? AND provider_charge = ?", e.Provider, e.ProviderCharge).
			Order("id").Limit(1).Find(&p).Error; err != nil {
			return fmt.Errorf("find the payment event %s is about: %w", e.EventID, err)
		}
		e.ProviderPayment = p.ProviderPayment
	}
	if e.ProviderPayment == "" {
		return s.aboutMethod(ctx, tx, e)
	}
	var try models.PaymentTry
	err := tx.WithContext(ctx).Where("provider = ? AND provider_payment = ?", e.Provider, e.ProviderPayment).
		Order("id").Limit(1).Find(&try).Error
	if err != nil {
		return fmt.Errorf("find the try event %s is about: %w", e.EventID, err)
	}
	var p models.Payment
	switch {
	case try.ID != 0 && try.PaymentID != nil:
		err = tx.WithContext(ctx).Limit(1).Find(&p, *try.PaymentID).Error
	case try.ID == 0:
		err = tx.WithContext(ctx).Where("provider = ? AND provider_payment = ?", e.Provider, e.ProviderPayment).
			Order("id").Limit(1).Find(&p).Error
	}
	if err != nil {
		return fmt.Errorf("find the payment event %s is about: %w", e.EventID, err)
	}
	// A refund's money is what went back, which only the provider's charge
	// says: until a try has read it, its row names whose it is alone.
	priced := e.Amount != 0 || e.Kind == string(provider.EventRefunded)
	if try.ID != 0 {
		e.TryID, e.CustomerID = &try.ID, &try.CustomerID
		if !priced {
			e.Amount, e.Currency = try.Gross(), try.Currency
		}
		if try.PayerEmail != "" {
			e.PayerEmail = try.PayerEmail
		}
	}
	if p.ID != 0 {
		e.PaymentID, e.CustomerID = &p.ID, &p.CustomerID
		e.CardBrand, e.BankName, e.Last4 = p.CardBrand, p.BankName, p.Last4
		if p.PayerEmail != "" {
			e.PayerEmail = p.PayerEmail
		}
		if !priced {
			e.Amount, e.Currency = p.Gross(), p.Currency
		}
	}
	return nil
}

// NudgeEvents asks the worker to apply the events waiting now rather than at
// its next look: a payment whose page went away should not wait.
func (s *Service) NudgeEvents() {
	select {
	case s.events <- struct{}{}:
	default:
	}
}
