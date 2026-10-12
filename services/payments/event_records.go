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
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// WhenLast7Days is the last week, which Payment events' When offers beside
// the last 30 days, its default, and this year.
const WhenLast7Days = "last-7-days"

// The tabs of Payment events, by the status each lists: every event, those
// that ran out of tries which nobody has dealt with yet, and those
// BillCycle does not use.
const (
	EventsAll     = ""
	EventsFailed  = "failed"
	EventsIgnored = "ignored"
)

// EventListOptions say which payment events a list is of.
type EventListOptions struct {
	// Status is one of the tabs: EventsAll, EventsFailed or EventsIgnored.
	Status string
	// Provider is the name of the provider the events came from, or "" for
	// every provider's.
	Provider string
	// When is WhenLast7Days, WhenLast30Days or WhenThisYear, by when each
	// event came, where the business is; "" is WhenLast30Days. It does not
	// narrow EventsFailed, which lists every event waiting for staff.
	When string
	// Query is found in the event's ID or type, the provider's ID for the
	// payment it is about, that payment's number, or the customer's name.
	Query         string
	Limit, Offset int
}

// ListedEvent is a payment event as a list shows it: whose it is, and the
// payment it is about, as they are now; each nil when it is about none
// BillCycle knows. ForAutopay is a method saved that the customer chose, as
// they saved it, for autopay to charge (models.MethodSetup.Autopay), which
// only a saving BillCycle sends the customer to the provider for records;
// false for any other event, and for a method removed since, whose saving
// can no longer be told from the event.
type ListedEvent struct {
	Event      models.PaymentEvent
	Customer   *models.Customer
	Payment    *models.Payment
	ForAutopay bool
}

// EventCounts are how many payment events there are on each of Payment
// events' tabs, whatever the filters.
type EventCounts struct {
	All, Failed, Ignored int64
}

// EventSource is how the events of the provider called Provider have come:
// how many there are, and when the first and the last came, each nil before
// the first.
type EventSource struct {
	Provider    string
	Events      int64
	First, Last *time.Time
}

// EventFound is a payment event as its panel shows it: as a list shows it,
// with each try at applying it, the first first; the numbers of the invoices
// the try it is about was for, when it is about no payment, as a decline is;
// and its page in the provider's dashboard, "" when the provider has none, or
// this server takes payments through another.
type EventFound struct {
	ListedEvent
	Tries        []models.PaymentEventTry
	Invoices     []string
	DashboardURL string
}

// ListEvents is a page of payment events, the latest to come first, and how
// many there are in all with the same options.
func (s *Service) ListEvents(ctx context.Context, o EventListOptions) ([]ListedEvent, int64, error) {
	q, err := s.eventsFiltered(ctx, o)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the payment events: %w", err)
	}
	var found []models.PaymentEvent
	if err := q.Select("payment_events.*").Order("payment_events.id DESC").Limit(o.Limit).Offset(o.Offset).
		Find(&found).Error; err != nil {
		return nil, 0, fmt.Errorf("list the payment events: %w", err)
	}
	out, err := s.whose(ctx, found)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// eventsFiltered is the payment events a list's tab, provider, period and
// search leave, as a session: each statement made from it starts from these
// conditions rather than from what another left.
func (s *Service) eventsFiltered(ctx context.Context, o EventListOptions) (*gorm.DB, error) {
	q := s.db.WithContext(ctx).Model(&models.PaymentEvent{}).
		Joins("LEFT JOIN customers ON customers.id = payment_events.customer_id").
		Joins("LEFT JOIN payments ON payments.id = payment_events.payment_id")
	switch o.Status {
	case EventsAll:
	case EventsFailed:
		q = q.Where("payment_events.status = ? AND payment_events.handled_at IS NULL", models.EventFailed)
	case EventsIgnored:
		q = q.Where("payment_events.status = ?", models.EventIgnored)
	default:
		return nil, apierr.Validation("There is no tab %q: it is %s or %s, or none for every event.", o.Status,
			EventsFailed, EventsIgnored).WithDetails(map[string]any{"field": "status"})
	}
	if o.Provider != "" {
		q = q.Where("payment_events.provider = ?", o.Provider)
	}
	from, err := s.eventsSince(o.When)
	if err != nil {
		return nil, err
	}
	// What waits for staff is listed however long it has waited, as nothing
	// else brings it back: the period narrows every other tab.
	if o.Status != EventsFailed {
		q = q.Where("payment_events.received_at >= ?", from)
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = db.Search(q, text, "payment_events.event_id", "payment_events.event_type", "payment_events.provider_payment",
			"payments.number", "customers.name")
	}
	return q.Session(&gorm.Session{}), nil
}

// eventsSince is when the period when begins: the start of a day where the
// business is, as the page's When means it.
func (s *Service) eventsSince(when string) (time.Time, error) {
	now := s.now().In(s.zone())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch when {
	case "", WhenLast30Days:
		return today.AddDate(0, 0, -29).UTC(), nil
	case WhenLast7Days:
		return today.AddDate(0, 0, -6).UTC(), nil
	case WhenThisYear:
		return time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, now.Location()).UTC(), nil
	}
	return time.Time{}, apierr.Validation("There is no period %q: it is %s.", when,
		strings.Join([]string{WhenLast7Days, WhenLast30Days, WhenThisYear}, ", ")).
		WithDetails(map[string]any{"field": "when"})
}

// whose is each event with its customer and its payment, as they are now.
func (s *Service) whose(ctx context.Context, events []models.PaymentEvent) ([]ListedEvent, error) {
	out := make([]ListedEvent, 0, len(events))
	var customerIDs, paymentIDs []uint64
	for _, e := range events {
		if e.CustomerID != nil {
			customerIDs = append(customerIDs, *e.CustomerID)
		}
		if e.PaymentID != nil {
			paymentIDs = append(paymentIDs, *e.PaymentID)
		}
	}
	customers := map[uint64]*models.Customer{}
	if len(customerIDs) > 0 {
		var found []models.Customer
		if err := s.db.WithContext(ctx).Where("id IN ?", customerIDs).Find(&found).Error; err != nil {
			return nil, fmt.Errorf("find whose the payment events are: %w", err)
		}
		for i := range found {
			customers[found[i].ID] = &found[i]
		}
	}
	payments := map[uint64]*models.Payment{}
	if len(paymentIDs) > 0 {
		var found []models.Payment
		if err := s.db.WithContext(ctx).Where("id IN ?", paymentIDs).Find(&found).Error; err != nil {
			return nil, fmt.Errorf("find the payments the payment events are about: %w", err)
		}
		for i := range found {
			payments[found[i].ID] = &found[i]
		}
	}
	forAutopay, err := s.savedForAutopay(ctx, events)
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		l := ListedEvent{Event: e, ForAutopay: savedOne(e) && forAutopay[e.Provider+" "+e.ProviderMethod]}
		if e.CustomerID != nil {
			l.Customer = customers[*e.CustomerID]
		}
		if e.PaymentID != nil {
			l.Payment = payments[*e.PaymentID]
		}
		out = append(out, l)
	}
	return out, nil
}

// savedOne reports whether e is a method saved, which names it.
func savedOne(e models.PaymentEvent) bool {
	return e.Kind == string(provider.EventMethodSaved) && e.ProviderMethod != ""
}

// savedForAutopay are the methods events saved that their customer chose,
// as they saved them, for autopay to charge, each by its provider and the
// provider's ID for it, joined by a space: those of events that saved a
// method (provider.EventMethodSaved) whose saving was recorded with autopay
// chosen, and whose method is still listed.
func (s *Service) savedForAutopay(ctx context.Context, events []models.PaymentEvent) (map[string]bool, error) {
	out := map[string]bool{}
	var methods []string
	for _, e := range events {
		if savedOne(e) {
			methods = append(methods, e.ProviderMethod)
		}
	}
	if len(methods) == 0 {
		return out, nil
	}
	var found []struct{ Provider, ProviderMethod string }
	if err := s.db.WithContext(ctx).Model(&models.PaymentMethod{}).
		Select("payment_methods.provider, payment_methods.provider_method").
		Joins("JOIN method_setups ON method_setups.method_id = payment_methods.id").
		Where("payment_methods.provider_method IN ? AND method_setups.autopay = ?", methods, true).
		Scan(&found).Error; err != nil {
		return nil, fmt.Errorf("find the methods saved for autopay: %w", err)
	}
	for _, f := range found {
		out[f.Provider+" "+f.ProviderMethod] = true
	}
	return out, nil
}

// CountEvents is how many payment events there are on each of Payment
// events' tabs.
func (s *Service) CountEvents(ctx context.Context) (EventCounts, error) {
	var out EventCounts
	events := func() *gorm.DB { return s.db.WithContext(ctx).Model(&models.PaymentEvent{}) }
	if err := events().Count(&out.All).Error; err != nil {
		return out, fmt.Errorf("count the payment events: %w", err)
	}
	if err := events().Where("status = ? AND handled_at IS NULL", models.EventFailed).Count(&out.Failed).Error; err != nil {
		return out, fmt.Errorf("count the payment events that failed: %w", err)
	}
	if err := events().Where("status = ?", models.EventIgnored).Count(&out.Ignored).Error; err != nil {
		return out, fmt.Errorf("count the payment events ignored: %w", err)
	}
	return out, nil
}

// EventsFrom is how the events of the provider called name have come, for
// the page's card that says where they are sent: "Last event today, 9:11 AM ·
// 12 events since Nov 15".
func (s *Service) EventsFrom(ctx context.Context, name string) (EventSource, error) {
	out := EventSource{Provider: name}
	events := func() *gorm.DB {
		return s.db.WithContext(ctx).Model(&models.PaymentEvent{}).Where("provider = ?", name)
	}
	if err := events().Count(&out.Events).Error; err != nil {
		return out, fmt.Errorf("count the payment events from %s: %w", name, err)
	}
	for _, end := range []struct {
		order string
		at    **time.Time
	}{{"id", &out.First}, {"id DESC", &out.Last}} {
		var found []models.PaymentEvent
		if err := events().Select("id", "received_at").Order(end.order).Limit(1).Find(&found).Error; err != nil {
			return out, fmt.Errorf("find when the payment events from %s came: %w", name, err)
		}
		if len(found) > 0 {
			*end.at = &found[0].ReceivedAt
		}
	}
	return out, nil
}

// FailedEvents is how many payment events ran out of tries that nobody has
// dealt with yet, and the latest of them, nil for none: for the rail's count,
// Home's row and the page's alert.
func (s *Service) FailedEvents(ctx context.Context) (int64, *ListedEvent, error) {
	failed := func() *gorm.DB {
		return s.db.WithContext(ctx).Model(&models.PaymentEvent{}).
			Where("status = ? AND handled_at IS NULL", models.EventFailed)
	}
	var n int64
	if err := failed().Count(&n).Error; err != nil {
		return 0, nil, fmt.Errorf("count the payment events that failed: %w", err)
	}
	if n == 0 {
		return 0, nil, nil
	}
	var found []models.PaymentEvent
	if err := failed().Order("id DESC").Limit(1).Find(&found).Error; err != nil {
		return 0, nil, fmt.Errorf("find the latest payment event that failed: %w", err)
	}
	listed, err := s.whose(ctx, found)
	if err != nil {
		return 0, nil, err
	}
	if len(listed) == 0 {
		// Dealt with between the count and the read: the count stands, and
		// the next look finds it gone.
		return n, nil, nil
	}
	return n, &listed[0], nil
}

// Event is the payment event the provider calls eventID, as its panel shows
// it. Two providers could give two events the same ID; the latest to come is
// the one shown.
func (s *Service) Event(ctx context.Context, eventID string) (*EventFound, error) {
	e, err := s.eventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	listed, err := s.whose(ctx, []models.PaymentEvent{e})
	if err != nil {
		return nil, err
	}
	out := &EventFound{ListedEvent: listed[0]}
	if err := s.db.WithContext(ctx).Where("payment_event_id = ?", e.ID).Order("id").Find(&out.Tries).Error; err != nil {
		return nil, fmt.Errorf("read the tries at payment event %s: %w", eventID, err)
	}
	if e.PaymentID == nil && e.TryID != nil {
		// A try is only ever for invoices that were sent, which have numbers.
		if err := s.db.WithContext(ctx).Model(&models.Invoice{}).
			Joins("JOIN payment_try_invoices ON payment_try_invoices.invoice_id = invoices.id").
			Where("payment_try_invoices.try_id = ? AND invoices.number IS NOT NULL", *e.TryID).
			Order("payment_try_invoices.id").Pluck("invoices.number", &out.Invoices).Error; err != nil {
			return nil, fmt.Errorf("read the invoices payment event %s is about: %w", eventID, err)
		}
	}
	if from := s.named(e.Provider); from != nil {
		out.DashboardURL = from.DashboardURL(provider.LinkEvent, e.EventID)
	}
	return out, nil
}

// eventByID is the latest payment event the provider calls eventID, or not
// found when there is none.
func (s *Service) eventByID(ctx context.Context, eventID string) (models.PaymentEvent, error) {
	var found []models.PaymentEvent
	if err := s.db.WithContext(ctx).Where("event_id = ?", eventID).Order("id DESC").Limit(1).Find(&found).Error; err != nil {
		return models.PaymentEvent{}, fmt.Errorf("find payment event %s: %w", eventID, err)
	}
	if len(found) == 0 {
		return models.PaymentEvent{}, apierr.NotFound("There is no payment event %s.", eventID)
	}
	return found[0], nil
}

// Replay tries the payment event the provider calls eventID again, at once,
// for by, once what made it fail is put right: a dispute that came while its
// payment was still clearing, say, once the payment has cleared. It must
// have run out of tries, and nobody may have dealt with it yet. The try is
// kept as the worker's are, with who made it; one that fails sends it
// straight back to waiting for staff, as the worker does not try it again. It
// answers the event as it then stands.
//
// It is held while it is tried, as the worker holds those it tries, the hold
// counting the try: a second replay, or the worker, finds it taken.
func (s *Service) Replay(ctx context.Context, by audit.Actor, eventID string) (*EventFound, error) {
	found, err := s.eventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	var e models.PaymentEvent
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if e, err = waitingForStaff(ctx, tx, found.ID); err != nil {
			return err
		}
		now := s.now()
		hold := now.Add(eventHold)
		name := utils.Truncate(by.Name, maxBy)
		if err := tx.WithContext(ctx).Model(&models.PaymentEvent{}).Where("id = ?", e.ID).Updates(map[string]any{
			"status": models.EventPending, "attempts": e.Attempts + 1, "next_attempt_at": hold, "replayed_at": now,
			"replayed_by": name, "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("hold payment event %s for a replay: %w", eventID, err)
		}
		e.Status, e.Attempts, e.NextAttemptAt, e.ReplayedAt, e.ReplayedBy, e.UpdatedAt =
			models.EventPending, e.Attempts+1, &hold, &now, name, now
		return nil
	})
	if err != nil {
		return nil, err
	}
	tried, err := s.tryEvent(ctx, e, by.Name)
	if err != nil {
		return nil, err
	}
	s.log.Info("payment event replayed", "event", eventID, "by", by.Name, "outcome", tried.Status)
	return s.Event(ctx, eventID)
}

// HandleEvent marks the payment event the provider calls eventID dealt with
// by by some other way than replaying it, such as in the provider's own
// dashboard, so that it no longer waits for staff. It must have run out of
// tries, and nobody may have dealt with it yet. It answers the event as it
// then stands, which says who dealt with it and when.
func (s *Service) HandleEvent(ctx context.Context, by audit.Actor, eventID string) (*EventFound, error) {
	found, err := s.eventByID(ctx, eventID)
	if err != nil {
		return nil, err
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if _, err := waitingForStaff(ctx, tx, found.ID); err != nil {
			return err
		}
		now := s.now()
		if err := tx.WithContext(ctx).Model(&models.PaymentEvent{}).Where("id = ?", found.ID).Updates(map[string]any{
			"handled_at": now, "handled_by": utils.Truncate(by.Name, maxBy), "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("mark payment event %s handled: %w", eventID, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("payment event marked handled", "event", eventID, "by", by.Name)
	return s.Event(ctx, eventID)
}

// maxBy is the most of who replayed an event, or dealt with it, that is
// kept: the columns' size.
const maxBy = 255

// waitingForStaff is the payment event with id, locked for the rest of tx,
// refused unless it waits for staff: it ran out of tries, and nobody has
// dealt with it yet. Two people dealing with one at once would apply it
// twice. It is found by its key before tx, which locks it before it reads
// anything else (lockTry says why).
func waitingForStaff(ctx context.Context, tx *gorm.DB, id uint64) (models.PaymentEvent, error) {
	var e models.PaymentEvent
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&e, id).Error; err != nil {
		return e, fmt.Errorf("find payment event %d: %w", id, err)
	}
	switch {
	case e.HandledAt != nil:
		return e, apierr.Conflict("%s dealt with this event already.", e.HandledBy)
	case e.Status == models.EventPending:
		return e, apierr.Conflict("This event is being tried, or is tried again on its own: it is not waiting for anyone.")
	case e.Status != models.EventFailed:
		return e, apierr.Conflict("This event did not fail, so there is nothing to deal with.")
	}
	return e, nil
}
