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
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

const (
	// EventsPoll is how often the worker looks for events to apply when
	// nothing nudges it, which is how long a try again waits beyond its time
	// at most, and what Settings › Server says of the worker.
	EventsPoll = 15 * time.Second
	// eventBatch is how many events one look tries.
	eventBatch = 20
	// eventHold keeps an event for the instance trying it, so that two never
	// apply it at once. One that stops mid-try lets it go after this long.
	eventHold = 5 * time.Minute
	// EventTries is how many times the worker tries an event before it
	// waits for staff to replay it: at once, then about five minutes after
	// it came and about half an hour after, as the drawing tries one. A
	// payment the provider had not finished, or a dispute that came before
	// its payment, has settled by then; what has not is worth a person's
	// look, which Home and the rail ask for.
	EventTries = 3
	// maxProblem is the most of why a try failed that is kept.
	maxProblem = 1000
)

// eventWaits are the waits after the first try and the second, which bring
// the third to half an hour after the event came.
var eventWaits = [EventTries - 1]time.Duration{5 * time.Minute, 25 * time.Minute}

// errLost is an event another instance took while this one tried it: its
// hold ran out, which a try held up for five minutes can do.
var errLost = errors.New("another instance is trying the event")

// usedKinds are the kinds of event BillCycle acts on: a payment that changed,
// money given back, a dispute and its end, a charge the provider changed, for
// its fee, a saved card its network updated, a saved card, bank account or
// PayPal account taken off its customer, and a PayPal account saved.
var usedKinds = map[provider.EventKind]bool{
	provider.EventPayment: true, provider.EventRefunded: true, provider.EventDisputed: true,
	provider.EventDisputeClosed: true, provider.EventChargeChanged: true, provider.EventCardChanged: true,
	provider.EventMethodRemoved: true, provider.EventMethodSaved: true,
}

// Runs keeps how the payments' workers fared at each run, for Settings ›
// Server, and tells the catch-up how its last run fared (services/jobs).
type Runs interface {
	Done(ctx context.Context, name string)
	Counted(ctx context.Context, name string, n int)
	Went(ctx context.Context, name, day string, n int)
	Failed(ctx context.Context, name string, problem error)
	Last(ctx context.Context, name string) (models.JobRun, bool, error)
}

// EventsPass is what one look at the events waiting came to: how many were
// tried, and whether a full batch was, so that the worker looks again at
// once.
type EventsPass struct {
	Tried int
	More  bool
}

// RunEvents applies payment events until ctx ends, looking every EventsPoll
// and whenever it is nudged (NudgeEvents), and records how each look went.
// Every sweepEvery it sweeps the PayPal payments left waiting too (Sweep),
// which no event would ever finish.
func (s *Service) RunEvents(ctx context.Context) {
	var swept time.Time
	for {
		for {
			pass, err := s.ApplyEvents(ctx)
			if ctx.Err() != nil {
				return
			}
			s.recordEvents(ctx, pass, err)
			if err != nil || !pass.More {
				break
			}
		}
		if time.Since(swept) >= sweepEvery {
			if _, err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
				s.log.Error("could not sweep the payments left waiting", "error", err)
			}
			swept = time.Now()
		}
		timer := time.NewTimer(EventsPoll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-s.events:
			timer.Stop()
		}
	}
}

// recordEvents keeps how a look went, for Settings › Server: the events tried,
// or trouble reading them, which a look that reads them ends. An event that
// failed is the event's trouble, which its row and the rail say, not the
// worker's.
func (s *Service) recordEvents(ctx context.Context, p EventsPass, err error) {
	if err != nil {
		s.log.Error("could not look at the payment events", "error", err)
	}
	if s.runs == nil {
		return
	}
	switch {
	case err != nil:
		s.runs.Failed(ctx, jobs.PaymentEvents, err)
	case p.Tried > 0:
		s.runs.Counted(ctx, jobs.PaymentEvents, p.Tried)
	default:
		s.runs.Done(ctx, jobs.PaymentEvents)
	}
}

// ApplyEvents tries the events whose time has come, the longest waiting
// first, up to a batch, and says what it came to. Each is held while it is
// tried, so that instances sharing the database never try one together.
func (s *Service) ApplyEvents(ctx context.Context) (EventsPass, error) {
	now := s.now()
	var due []models.PaymentEvent
	if err := s.db.WithContext(ctx).Where("status = ? AND next_attempt_at <= ?", models.EventPending, now).
		Order("next_attempt_at").Order("id").Limit(eventBatch).Find(&due).Error; err != nil {
		return EventsPass{}, fmt.Errorf("read the payment events waiting: %w", err)
	}
	var p EventsPass
	for _, e := range due {
		held, err := s.hold(ctx, e, now)
		if err != nil {
			return p, err
		}
		if !held {
			continue
		}
		e.Attempts++
		if _, err := s.tryEvent(ctx, e, ""); err != nil {
			return p, err
		}
		p.Tried++
	}
	p.More = len(due) == eventBatch
	return p, nil
}

// HurryEvents tries each event waiting for its next try now, as if its wait
// had passed, up to a batch, and says what that came to. It is for the
// development provider's routes (api/v1/dev), so that what each try leaves can
// be seen, and tested end to end, without waiting half an hour for the last;
// production never calls it, as the waits are what give a provider time to
// settle.
//
// An event an instance is trying is left to it: its tries are counted as they
// start and kept as they end, so one with fewer kept than counted is mid-try,
// and hurried it would be taken from that instance, whose try would be lost.
func (s *Service) HurryEvents(ctx context.Context) (EventsPass, error) {
	now := s.now()
	kept := s.db.Model(&models.PaymentEventTry{}).Select("COUNT(*)").
		Where("payment_event_tries.payment_event_id = payment_events.id")
	if err := s.db.WithContext(ctx).Model(&models.PaymentEvent{}).
		Where("status = ? AND next_attempt_at > ? AND attempts = (?)", models.EventPending, now, kept).
		Updates(map[string]any{"next_attempt_at": now, "updated_at": now}).Error; err != nil {
		return EventsPass{}, fmt.Errorf("bring the payment events waiting forward: %w", err)
	}
	return s.ApplyEvents(ctx)
}

// hold claims e for this instance's try, and reports whether it got it: the
// try is counted, and the event held until eventHold from now, by an update
// that only one instance's can make.
func (s *Service) hold(ctx context.Context, e models.PaymentEvent, now time.Time) (bool, error) {
	claim := s.db.WithContext(ctx).Model(&models.PaymentEvent{}).
		Where("id = ? AND status = ? AND attempts = ? AND next_attempt_at <= ?", e.ID, models.EventPending, e.Attempts, now).
		Updates(map[string]any{"attempts": gorm.Expr("attempts + 1"), "next_attempt_at": now.Add(eventHold), "updated_at": now})
	if claim.Error != nil {
		return false, fmt.Errorf("hold payment event %d: %w", e.ID, claim.Error)
	}
	return claim.RowsAffected == 1, nil
}

// fetched is what the provider says now of what an event names, read before
// the transaction that applies it, so that no transaction waits on the
// provider: the payment, for an event about one, or one a refund or a
// dispute names that BillCycle has not landed yet; the charge, for a refund
// or a dispute; and the card, for one its network updated.
type fetched struct {
	payment *provider.Result
	card    *provider.Card
	// try is the ID of the try that asked for payment; 0 for one BillCycle
	// never asked for. It is found before the transaction that applies the
	// event (tryFor), which locks the try before it reads anything else
	// (lockTry).
	try    uint64
	charge *provider.Charge
}

// tryEvent tries e, which this instance holds with its tries counted in, and
// keeps what came of it: processed or ignored, or, when it failed, why, and
// when it is tried next, if it is (failed). by is who replayed it, "" for the
// worker. It answers the event as it then stands.
//
// An error is the database failing to keep what came of the try; the
// event's own failure is kept on it, and is no error here.
func (s *Service) tryEvent(ctx context.Context, e models.PaymentEvent, by string) (models.PaymentEvent, error) {
	// What came of a try is kept even when the server is stopping: an event
	// applied but not marked would be applied again once its hold ran out,
	// which applying makes harmless, but wasted.
	record := context.WithoutCancel(ctx)
	f, err := s.fetch(ctx, e)
	if err == nil && f.payment != nil {
		// Once the provider has answered, which try asked for its payment is
		// found even when the server is stopping, as the rest is.
		f.try, err = s.tryFor(record, e.Provider, *f.payment)
	}
	if err != nil {
		return s.failed(record, e, by, err)
	}
	var out models.PaymentEvent
	err = db.WithTx(record, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var held models.PaymentEvent
		if err := db.LockForUpdate(tx.WithContext(record)).Take(&held, e.ID).Error; err != nil {
			return fmt.Errorf("find payment event %d: %w", e.ID, err)
		}
		if held.Status != models.EventPending || held.Attempts != e.Attempts {
			return errLost
		}
		outcome, err := s.applyEvent(record, tx, &held, f)
		if err != nil {
			return err
		}
		now := s.now()
		held.Status, held.ProcessedAt, held.NextAttemptAt, held.LastError, held.UpdatedAt =
			outcome, &now, nil, "", now
		if err := tx.WithContext(record).Model(&models.PaymentEvent{}).Where("id = ?", e.ID).
			Updates(map[string]any{
				"status": outcome, "processed_at": now, "next_attempt_at": nil, "last_error": "", "updated_at": now,
				"provider_payment": held.ProviderPayment, "customer_id": held.CustomerID, "payment_id": held.PaymentID,
				"try_id": held.TryID, "amount": held.Amount, "currency": held.Currency, "card_brand": held.CardBrand,
				"bank_name": held.BankName, "last4": held.Last4, "payer_email": held.PayerEmail,
			}).Error; err != nil {
			return fmt.Errorf("mark payment event %d %s: %w", e.ID, outcome, err)
		}
		if err := tx.WithContext(record).Create(&models.PaymentEventTry{
			PaymentEventID: e.ID, TriedAt: now, Outcome: outcome, TriedBy: utils.Truncate(by, 255),
		}).Error; err != nil {
			return fmt.Errorf("record the try at payment event %d: %w", e.ID, err)
		}
		out = held
		return nil
	})
	switch {
	case errors.Is(err, errLost):
		s.log.Warn("payment event taken by another instance mid-try", "event", e.EventID)
		return e, nil
	case err != nil:
		return s.failed(record, e, by, err)
	}
	s.log.Info("payment event applied", "event", out.EventID, "type", out.EventType, "outcome", out.Status,
		"attempts", out.Attempts)
	return out, nil
}

// fetch reads back from the provider that sent e what e names (fetched).
func (s *Service) fetch(ctx context.Context, e models.PaymentEvent) (fetched, error) {
	var f fetched
	from := s.named(e.Provider)
	switch kind := provider.EventKind(e.Kind); {
	case !usedKinds[kind]:
		// Nothing BillCycle uses, as an ignored event replayed is: there is
		// nothing to read, and it is ignored again (applyEvent).
		return f, nil
	case from == nil:
		return f, fmt.Errorf("%w: this server takes payments through other providers than this event's", errElsewhere)
	case kind == provider.EventPayment:
		res, err := from.Payment(ctx, e.ProviderPayment)
		if err != nil {
			return f, fmt.Errorf("read payment %s back: %w", e.ProviderPayment, err)
		}
		f.payment = &res
		return f, nil
	case kind == provider.EventChargeChanged:
		// A charge changed is read for the fee the provider kept, which it
		// says only once it has attached the charge's balance transaction,
		// after the payment was answered: its payment is read back as a
		// payment's event would have it, and lands what it says as one does
		// (applyPayment). A payment held with its fee already is left
		// alone, without asking the provider, as is a charge made without
		// a payment, which BillCycle never makes. One BillCycle does not
		// hold is read all the same: its try may be landing as the event
		// comes, as the customer's return can, and the read, made once the
		// fee was there, lands it with it.
		if e.ProviderPayment == "" {
			return f, nil
		}
		if known, err := s.feeKnown(ctx, e); err != nil || known {
			return f, err
		}
		res, err := from.Payment(ctx, e.ProviderPayment)
		if err != nil {
			return f, fmt.Errorf("read payment %s back: %w", e.ProviderPayment, err)
		}
		f.payment = &res
		return f, nil
	case kind == provider.EventCardChanged:
		// Only a card BillCycle lists is read back: an event about any other,
		// a card saved by other software on the same account, say, is
		// ignored without asking the provider anything.
		if listed, err := s.listsCard(ctx, e); err != nil || !listed {
			return f, err
		}
		card, err := from.Card(ctx, e.ProviderMethod)
		if err != nil {
			return f, fmt.Errorf("read card %s back: %w", e.ProviderMethod, err)
		}
		f.card = &card
		return f, nil
	case kind == provider.EventMethodRemoved || kind == provider.EventMethodSaved:
		// Taken off, or saved, is all there is to it: nothing of the method
		// is read back, as nothing of it is shown once it is gone, and what
		// is shown of one saved was read as it was listed.
		return f, nil
	}
	ch, err := from.Charge(ctx, e.ProviderCharge)
	if err != nil {
		return f, fmt.Errorf("read charge %s back: %w", e.ProviderCharge, err)
	}
	f.charge = &ch
	var known int64
	if err := s.db.WithContext(ctx).Model(&models.Payment{}).
		Where("provider = ? AND provider_payment = ?", e.Provider, ch.PaymentID).Count(&known).Error; err != nil {
		return f, fmt.Errorf("find the payment of charge %s: %w", ch.ID, err)
	}
	if known == 0 && ch.PaymentID != "" {
		// A refund or a dispute of a payment BillCycle has not landed yet,
		// whose page went away before it heard back: the payment is read
		// too, to land it first.
		res, err := from.Payment(ctx, ch.PaymentID)
		if err != nil {
			return f, fmt.Errorf("read payment %s back: %w", ch.PaymentID, err)
		}
		f.payment = &res
	}
	return f, nil
}

// feeKnown reports whether BillCycle holds the payment e is about, by the
// provider's ID for it, with what the provider kept of it known already.
func (s *Service) feeKnown(ctx context.Context, e models.PaymentEvent) (bool, error) {
	var known int64
	if err := s.db.WithContext(ctx).Model(&models.Payment{}).
		Where("provider = ? AND provider_payment = ? AND provider_fee IS NOT NULL", e.Provider, e.ProviderPayment).
		Count(&known).Error; err != nil {
		return false, fmt.Errorf("find the payment of charge %s: %w", e.ProviderCharge, err)
	}
	return known > 0, nil
}

// errElsewhere is an event from a provider this server no longer takes
// payments through, which it cannot read back.
var errElsewhere = errors.New("the event's provider is not this server's")

// applyEvent applies e through tx, from what the provider says now (f), and
// answers the event's outcome: processed, or ignored when it is about nothing
// BillCycle keeps. It fills in what e is about as it goes.
func (s *Service) applyEvent(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent, f fetched) (string, error) {
	switch provider.EventKind(e.Kind) {
	case provider.EventPayment:
		return s.applyPayment(ctx, tx, e, *f.payment, f.try)
	case provider.EventRefunded:
		return s.applyRefunds(ctx, tx, e, f)
	case provider.EventDisputed, provider.EventDisputeClosed:
		return s.applyDispute(ctx, tx, e, f)
	case provider.EventChargeChanged:
		if f.payment != nil {
			return s.applyPayment(ctx, tx, e, *f.payment, f.try)
		}
		// Of a payment held with its fee already, which is left as it is,
		// or of a charge made without a payment, which BillCycle never
		// makes.
		if err := s.about(ctx, tx, e); err != nil || e.PaymentID == nil {
			return models.EventIgnored, err
		}
		return models.EventProcessed, nil
	case provider.EventCardChanged:
		if f.card == nil {
			return models.EventIgnored, nil
		}
		return s.applyCardChanged(ctx, tx, e, *f.card)
	case provider.EventMethodRemoved:
		return s.applyMethodRemoved(ctx, tx, e)
	case provider.EventMethodSaved:
		return s.applyMethodSaved(ctx, tx, e)
	}
	return models.EventIgnored, nil
}

// applyPayment lands res, a payment as the provider has it now, on the try
// with id that asked for it, as the customer's return from their bank would
// have: a payment that went through becomes one, with its receipt, and a
// decline keeps why; a bank payment still clearing clears, with its receipt,
// or comes back, as its bank answered. A try landed already is left as it is. A payment
// BillCycle never asked for (id 0), such as one another system made through
// the same account at the provider, is ignored.
func (s *Service) applyPayment(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent,
	res provider.Result, id uint64,
) (string, error) {
	if id == 0 {
		return models.EventIgnored, nil
	}
	try, err := lockTry(ctx, tx, id)
	if err != nil {
		return "", err
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, try.CustomerID).Error; err != nil {
		return "", fmt.Errorf("find the customer of try %d: %w", try.ID, err)
	}
	// What the provider said is kept whether or not the customer would be
	// refused for it, and they are not here to be told.
	if _, _, err := s.landIn(ctx, tx, audit.Contact(c), try, res); err != nil {
		return "", err
	}
	if res.Card != nil {
		e.CardBrand, e.Last4 = utils.Truncate(res.Card.Brand, 32), utils.Truncate(res.Card.Last4, 4)
	}
	if res.Bank != nil {
		e.BankName, e.Last4 = utils.Truncate(res.Bank.Name, 100), utils.Truncate(res.Bank.Last4, 4)
	}
	if res.PayerEmail != "" {
		e.PayerEmail = utils.Truncate(res.PayerEmail, 255)
	}
	return models.EventProcessed, s.about(ctx, tx, e)
}

// tryFor is the ID of the try that asked for res, the provider's payment
// through the provider with name: by the reference BillCycle gave the
// provider, which the payment carries, or by the provider's ID for it; 0 for
// a payment BillCycle never asked for. Which try asked for a payment never
// changes, so it is found outside the transaction that lands it.
func (s *Service) tryFor(ctx context.Context, name string, res provider.Result) (uint64, error) {
	var try models.PaymentTry
	q := s.db.WithContext(ctx).Where("provider = ?", name)
	if res.Reference != "" {
		q = q.Where("reference = ?", res.Reference)
	} else {
		q = q.Where("provider_payment = ?", res.ID)
	}
	if err := q.Order("id").Limit(1).Find(&try).Error; err != nil {
		return 0, fmt.Errorf("find the try of payment %s: %w", res.ID, err)
	}
	return try.ID, nil
}

// paymentOf is the payment of charge, locked for the rest of tx, landing the
// try that asked for it first when the payment's page went away before it
// heard back (f.payment): nil for a payment BillCycle never took.
func (s *Service) paymentOf(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent, f fetched) (*models.Payment, error) {
	if f.charge.PaymentID == "" {
		// A charge made without a payment, which BillCycle never makes.
		return nil, nil
	}
	if f.payment != nil {
		if _, err := s.applyPayment(ctx, tx, e, *f.payment, f.try); err != nil {
			return nil, err
		}
	}
	var p models.Payment
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("provider = ? AND provider_payment = ?", e.Provider,
		f.charge.PaymentID).Order("id").Limit(1).Find(&p).Error
	if err != nil {
		return nil, fmt.Errorf("find the payment of charge %s: %w", f.charge.ID, err)
	}
	if p.ID == 0 {
		return nil, nil
	}
	e.ProviderPayment = utils.Truncate(f.charge.PaymentID, 255)
	return &p, s.about(ctx, tx, e)
}

// applyRefunds records each refund the provider made of the charge that
// BillCycle has not recorded: one made in the provider's own dashboard
// (recordGiven). One BillCycle asked for is recorded already, by the
// provider's ID for it, as it was recorded in the transaction that asked for
// it, which the payment's lock waits for. The event's money is what went back
// that BillCycle had not recorded, or the latest refund's when it had.
func (s *Service) applyRefunds(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent, f fetched) (string, error) {
	p, err := s.paymentOf(ctx, tx, e, f)
	if err != nil || p == nil {
		return models.EventIgnored, err
	}
	var before []models.Refund
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Find(&before).Error; err != nil {
		return "", fmt.Errorf("read the refunds of %s: %w", p.Number, err)
	}
	known := make(map[string]bool, len(before))
	for _, r := range before {
		known[r.ProviderRefund] = true
	}
	var newly int64
	for _, given := range f.charge.Refunds {
		if given.ID == "" || known[given.ID] {
			continue
		}
		var now models.Payment
		if err := tx.WithContext(ctx).Take(&now, p.ID).Error; err != nil {
			return "", fmt.Errorf("read %s again: %w", p.Number, err)
		}
		if err := s.recordGiven(ctx, tx, now, given, models.RefundAtProvider); err != nil {
			return "", err
		}
		newly += given.Amount
	}
	e.Amount, e.Currency = newly, p.Currency
	if newly == 0 && len(f.charge.Refunds) > 0 {
		e.Amount = f.charge.Refunds[len(f.charge.Refunds)-1].Amount
	}
	return models.EventProcessed, nil
}

// ActionDisputed is a payment the card holder's bank, or its PayPal payer,
// disputed, which the provider told BillCycle of: about the payment and
// concerning its customer. ActionDisputeWon is a dispute of one decided for
// the business, which keeps the money, and ActionInquiryClosed an inquiry
// the bank closed without its becoming a chargeback, which took nothing. A
// dispute lost is the refund it made (ActionRefunded), for the reason
// models.RefundDisputeLost, and ActionDisputeReversed is one lost and then
// decided for the business after all, by a late win or a dispute withdrawn
// late, its money back. ActionDisputeOver is a dispute lost for more than
// was left of the payment, and ActionDisputeCurrency one lost in a currency
// other than the payment's: what BillCycle could not take off the payment,
// for staff to look into at the provider.
const (
	ActionDisputed        = "payments.disputed"
	ActionDisputeWon      = "payments.dispute_won"
	ActionInquiryClosed   = "payments.inquiry_closed"
	ActionDisputeReversed = "payments.dispute_reversed"
	ActionDisputeOver     = "payments.dispute_over"
	ActionDisputeCurrency = "payments.dispute_currency"
)

// applyDispute brings the charge's payment to where its dispute stands now,
// as the provider says (f.charge.Dispute), whichever of the dispute's events
// told of it: one that arrives late, as the catch-up can bring one, or that
// staff replay, never takes the payment back to where the dispute stood
// before. Open, the payment is disputed (disputed); won, closed as an
// inquiry, or ended without being decided, it no longer is (undisputed),
// and a loss recorded before is undone; lost, its money went back to the
// payer (disputeLost). A provider that says only that a charge was disputed
// tells of a dispute that came, which is open. Whatever it says, what the
// provider kept for the charge's disputes is recorded as it says it now
// (disputeFee).
//
// A payment still clearing cannot be disputed yet, and the event fails until
// it has cleared, as the drawing's does. A payment BillCycle never took is
// ignored.
func (s *Service) applyDispute(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent, f fetched) (string, error) {
	p, err := s.paymentOf(ctx, tx, e, f)
	if err != nil || p == nil {
		return models.EventIgnored, err
	}
	e.Amount, e.Currency = p.Gross(), p.Currency
	d, closing := f.charge.Dispute, provider.EventKind(e.Kind) == provider.EventDisputeClosed
	switch {
	case closing && d == nil:
		return "", fmt.Errorf("the provider tells of a dispute of charge %s ending, and lists none", f.charge.ID)
	case p.Status == models.PaymentPending && closing:
		return "", apierr.Conflict("%s was still clearing when its dispute ended, so the end could not be "+
			"recorded. Once the payment has cleared, a replay records it.", p.Number)
	case p.Status == models.PaymentPending:
		return "", apierr.Conflict("%s was still clearing when the dispute arrived, so it could not be attached. "+
			"Once the payment has cleared, a replay attaches it.", p.Number)
	}
	switch {
	case d == nil || d.Status == provider.DisputeOpen:
		err = s.disputed(ctx, tx, *p, d)
	case d.Status == provider.DisputeLost:
		err = s.disputeLost(ctx, tx, e, *p, *d)
	default:
		err = s.undisputed(ctx, tx, *p, *d)
	}
	if err != nil {
		return "", err
	}
	return models.EventProcessed, s.disputeFee(ctx, tx, *p, *f.charge)
}

// disputed marks p disputed, with the trail's entry, which Home lists for
// staff to answer at the provider; one disputed already is left as it is.
//
// So is one whose dispute d was lost, should it read as open again, which
// no provider says a dispute decided does: an appeal comes before the
// decision, and a loss undone, by a late win or a dispute withdrawn late,
// reads as won. The money went back, and stays gone until the dispute is
// decided again, which its next event tells of, won or lost (undisputed,
// disputeLost). A payment taken back into dispute would be held there,
// refunds refused, by the word of an event that might never come.
func (s *Service) disputed(ctx context.Context, tx *gorm.DB, p models.Payment, d *provider.Dispute) error {
	if p.Status == models.PaymentDisputed {
		return nil
	}
	if d != nil {
		lost, err := lostBefore(ctx, tx, p, d.ID)
		if err != nil {
			return err
		}
		if lost {
			s.log.Info("payment dispute lost open again, the payment left as the loss left it", "payment", p.ID,
				"number", p.Number, "dispute", d.ID)
			return nil
		}
	}
	now := s.now()
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
		Updates(map[string]any{"status": models.PaymentDisputed, "updated_at": now}).Error; err != nil {
		return fmt.Errorf("mark %s disputed: %w", p.Number, err)
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return fmt.Errorf("find the payment's customer: %w", err)
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: audit.Actor{Kind: models.ActorSystem, Name: providerName(p.Provider)}, Action: ActionDisputed,
		About: audit.Payment(p.ID, c.ID),
		Details: map[string]any{
			"number": p.Number, "customer": c.Name, "amount": p.Gross(), "currency": p.Currency, "method": p.Method,
			"reference": p.Reference, "card": p.CardBrand, "last4": p.Last4, "provider": p.Provider, "was": p.Status,
		},
	}); err != nil {
		return err
	}
	s.log.Warn("payment disputed", "payment", p.ID, "number", p.Number)
	return nil
}

// undisputed takes p, whose dispute d was won, closed as an inquiry or
// ended without being decided, out of dispute, back to where its refunds
// leave it (standing): none of its money went back for the dispute. A
// dispute won, or an inquiry closed, says so in the trail; one that ended
// undecided, as one prevented does, ended with a refund that its own event
// records.
//
// A payment not disputed is left where it stands, and its trail still
// says, once (lastWord), that the dispute was won or the inquiry closed: a
// dispute whose end arrived before its start, so that BillCycle never
// marked the payment disputed, and a loss that took nothing, as nothing
// was left of the payment or it was in another currency, won late. A
// dispute won that was lost before, by a late win or a dispute withdrawn
// late, gave the money back to the business: what the loss recorded is
// undone (lossReversed).
func (s *Service) undisputed(ctx context.Context, tx *gorm.DB, p models.Payment, d provider.Dispute) error {
	var refunds []models.Refund
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Find(&refunds).Error; err != nil {
		return fmt.Errorf("read the refunds of %s: %w", p.Number, err)
	}
	if at := slices.IndexFunc(refunds, lostTo(d.ID)); at >= 0 && d.Status == provider.DisputeWon {
		return s.lossReversed(ctx, tx, p, d, refunds, refunds[at])
	}
	action := ""
	switch d.Status {
	case provider.DisputeWon:
		action = ActionDisputeWon
	case provider.DisputeInquiryClosed:
		action = ActionInquiryClosed
	}
	now, status := s.now(), standing(p, refunds)
	switch {
	case p.Status == models.PaymentDisputed:
		if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
			Updates(map[string]any{"status": status, "updated_at": now}).Error; err != nil {
			return fmt.Errorf("take %s out of dispute: %w", p.Number, err)
		}
	case action == "":
		return nil
	default:
		said, err := lastWord(ctx, tx, p, d.ID)
		if err != nil || said.action == action || said.action == ActionDisputeReversed {
			return err
		}
	}
	s.log.Info("payment dispute ended", "payment", p.ID, "number", p.Number, "dispute", d.ID, "outcome", d.Status)
	if action == "" {
		return nil
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return fmt.Errorf("find the payment's customer: %w", err)
	}
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: audit.Actor{Kind: models.ActorSystem, Name: providerName(p.Provider)}, Action: action,
		About: audit.Payment(p.ID, c.ID),
		Details: map[string]any{
			"number": p.Number, "customer": c.Name, "amount": p.Gross(), "currency": p.Currency, "method": p.Method,
			"reference": p.Reference, "card": p.CardBrand, "last4": p.Last4, "provider": p.Provider,
			"dispute": d.ID, "now": status,
		},
	})
}

// disputeLost records the money of p that its lost dispute d took back as a
// refund the provider made, for the reason models.RefundDisputeLost, as one
// made in its own dashboard is recorded (recordGiven): the invoices it paid
// are owed that much again, and the payment is refunded, or part refunded,
// as the trail says why. The dispute is recorded once, by the provider's ID
// for it, however many of its events arrive, and a payment taken back into
// dispute since is taken out again.
//
// A dispute takes back no more than is left of the payment in BillCycle, and
// changes no invoice beyond it. One lost for more, after a refund given
// before it came, or for more than the charge, as a currency's movement can
// make it, says so in the trail after the refund, with what was recorded
// lost, all that was left, and Home lists it for staff to check at the
// provider. Stripe usually gives back the part refunded before, and its
// dashboard then calls the dispute partially won, while the dispute BillCycle
// reads stays lost: what came back is not BillCycle's to see. One that
// finds nothing left takes the payment out of dispute. A dispute in a
// currency other than the payment's takes nothing, as its amount cannot be
// set against the payment's; the trail and Home say so.
func (s *Service) disputeLost(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent, p models.Payment,
	d provider.Dispute,
) error {
	var before []models.Refund
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Find(&before).Error; err != nil {
		return fmt.Errorf("read the refunds of %s: %w", p.Number, err)
	}
	e.Amount = d.Amount
	if slices.ContainsFunc(before, lostTo(d.ID)) {
		return s.outOfDispute(ctx, tx, p, before)
	}
	if d.Currency != "" && !strings.EqualFold(d.Currency, p.Currency) {
		e.Currency = strings.ToUpper(d.Currency)
		s.log.Error("dispute lost in another currency than the payment's", "payment", p.ID, "number", p.Number,
			"dispute", d.ID, "amount", d.Amount, "currency", e.Currency)
		if err := s.noteLoss(ctx, tx, p, ActionDisputeCurrency, d, map[string]any{
			"amount": d.Amount, "currency": e.Currency, "paid_in": p.Currency,
		}); err != nil {
			return err
		}
		return s.outOfDispute(ctx, tx, p, before)
	}
	p.Status = standing(p, before)
	amount, fee := left(p, before)
	taken := max(min(d.Amount, amount+fee), 0)
	if taken > 0 {
		if err := s.recordGiven(ctx, tx, p, provider.Refund{ID: d.ID, Amount: taken},
			models.RefundDisputeLost); err != nil {
			return err
		}
		s.log.Warn("payment dispute lost", "payment", p.ID, "number", p.Number, "dispute", d.ID, "amount", taken)
	} else if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
		Updates(map[string]any{"status": p.Status, "updated_at": s.now()}).Error; err != nil {
		return fmt.Errorf("take %s out of dispute: %w", p.Number, err)
	}
	if taken >= d.Amount {
		return nil
	}
	// Said after the refund, so that the refund, which is the loss's own
	// word, does not take the note's place (lastWord).
	s.log.Error("dispute lost for more than is left of the payment", "payment", p.ID, "number", p.Number,
		"dispute", d.ID, "amount", d.Amount, "left", taken)
	return s.noteLoss(ctx, tx, p, ActionDisputeOver, d, map[string]any{
		"amount": d.Amount, "currency": p.Currency, "left": taken, "over": d.Amount - taken,
	})
}

// outOfDispute takes p out of dispute, to where its refunds rs leave it
// (standing), when it is disputed; it leaves any other as it is.
func (s *Service) outOfDispute(ctx context.Context, tx *gorm.DB, p models.Payment, rs []models.Refund) error {
	if p.Status != models.PaymentDisputed {
		return nil
	}
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
		Updates(map[string]any{"status": standing(p, rs), "updated_at": s.now()}).Error; err != nil {
		return fmt.Errorf("take %s out of dispute: %w", p.Number, err)
	}
	return nil
}

// lostTo matches the refund that dispute id made as it was lost, while the
// loss stands: one reversed since is money that came back, and a dispute
// lost again after its late win makes another.
func lostTo(id string) func(models.Refund) bool {
	return func(r models.Refund) bool {
		return r.Reason == models.RefundDisputeLost && r.ProviderRefund == id && !r.Reversed()
	}
}

// standing is where p stands as its refunds rs leave it, out of dispute
// (refundedBy); a payment that is not disputed stands where it is.
func standing(p models.Payment, rs []models.Refund) string {
	if p.Status != models.PaymentDisputed {
		return p.Status
	}
	return refundedBy(p, rs)
}

// refundedBy is where p stands as its refunds rs leave it, whatever it
// stands at now: as it came in when none of it went back, or all that did
// was a lost dispute's money that came back (Reversed), refunded once all
// of it has, and part refunded in between.
func refundedBy(p models.Payment, rs []models.Refund) string {
	amount, fee := left(p, rs)
	switch {
	case !slices.ContainsFunc(rs, func(r models.Refund) bool { return !r.Reversed() }):
		return models.PaymentSucceeded
	case amount+fee <= 0:
		return models.PaymentRefunded
	}
	return models.PaymentPartRefunded
}

// failed keeps that e's try failed, and why: it is tried again after the
// wait for its try while it has tries left and the worker tried it, and
// otherwise waits for staff, failed. What it is about is found again, so its
// row says whose it is. It answers the event as it then stands, or as it was
// given when another instance took it meanwhile.
func (s *Service) failed(ctx context.Context, e models.PaymentEvent, by string, cause error) (models.PaymentEvent, error) {
	now := s.now()
	problem := utils.Truncate(problemOf(cause), maxProblem)
	row := e
	row.Status, row.NextAttemptAt, row.LastError, row.UpdatedAt = models.EventFailed, nil, problem, now
	if by == "" && e.Attempts < EventTries {
		next := now.Add(eventWaits[e.Attempts-1])
		row.Status, row.NextAttemptAt = models.EventPending, &next
	}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := s.about(ctx, tx, &row); err != nil {
			return err
		}
		res := tx.WithContext(ctx).Model(&models.PaymentEvent{}).Where("id = ? AND attempts = ?", e.ID, e.Attempts).
			Updates(map[string]any{
				"status": row.Status, "next_attempt_at": row.NextAttemptAt, "last_error": problem, "updated_at": now,
				"customer_id": row.CustomerID, "payment_id": row.PaymentID, "try_id": row.TryID, "amount": row.Amount,
				"currency": row.Currency, "card_brand": row.CardBrand, "bank_name": row.BankName, "last4": row.Last4,
				"payer_email": row.PayerEmail,
			})
		if res.Error != nil {
			return fmt.Errorf("keep why payment event %d failed: %w", e.ID, res.Error)
		}
		if res.RowsAffected == 0 {
			return errLost
		}
		if err := tx.WithContext(ctx).Create(&models.PaymentEventTry{
			PaymentEventID: e.ID, TriedAt: now, Outcome: models.EventTryFailed, Problem: problem,
			TriedBy: utils.Truncate(by, 255),
		}).Error; err != nil {
			return fmt.Errorf("record the try at payment event %d: %w", e.ID, err)
		}
		return nil
	})
	switch {
	case errors.Is(err, errLost):
		s.log.Warn("payment event taken by another instance mid-try", "event", e.EventID)
		return e, nil
	case err != nil:
		return e, err
	}
	s.log.Warn("payment event failed", "event", e.EventID, "type", e.EventType, "attempts", e.Attempts,
		"next", row.NextAttemptAt, "error", cause)
	return row, nil
}

// problemOf is why a try failed, in words staff can act on: a refusal's own,
// the provider out of reach or without the object, an event from a provider
// this server no longer takes payments through, and anything else as it was
// said, for the log's fuller account to explain. It is kept in English
// (apierr.Retold).
func problemOf(err error) string {
	var e *apierr.Error
	switch {
	case errors.As(err, &e):
		return e.Message
	case errors.Is(err, provider.ErrUnavailable):
		return apierr.English("The payment provider could not be reached.")
	case errors.Is(err, provider.ErrNotFound):
		return apierr.English("The payment provider has no record of what the event names.")
	case errors.Is(err, errElsewhere):
		return apierr.English("The event came from a payment provider this server no longer takes payments through, " +
			"so it cannot be read back.")
	}
	return apierr.English("BillCycle could not apply it: %v", err)
}
