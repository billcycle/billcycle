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

package payments_test

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// stillClearing is why a dispute of a payment still clearing failed.
const stillClearing = "PAY-2026-0050 was still clearing when the dispute arrived, so it could not be attached. Once " +
	"the payment has cleared, a replay attaches it."

// eventsKept are seven events kept over the year, the oldest first, as the
// list's tests read them by their IDs: evt_e7 the oldest, evt_e1 the latest.
// Harbor's payment PAY-2026-0001 is what evt_e1 and evt_e2 are about, and
// evt_e4 is Harbor's too; evt_e3 is of a kind BillCycle does not use, about
// nobody. evt_e4 came from Stripe, failed and was dealt with; evt_e2 failed,
// and waits for staff. The business is in New York, so each period starts
// at a midnight there, which the times are either side of.
func eventsKept(t *testing.T, w *world) models.Payment {
	t.Helper()
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	p := models.Payment{
		Number: "PAY-2026-0001", CustomerID: harbor.ID, Status: models.PaymentSucceeded, Method: models.MethodCard,
		Amount: 22000, Currency: "USD", ReceivedOn: "2026-12-08", Provider: devpay.Name, ProviderPayment: "pi_dev_e1",
		CardBrand: "visa", Last4: "4242", Unapplied: 22000, CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	handled := time.Date(2026, 11, 21, 15, 0, 0, 0, time.UTC)
	for _, e := range []models.PaymentEvent{
		// Last year where the business is, though this year in UTC.
		{EventID: "evt_e7", Kind: "payment", ReceivedAt: time.Date(2026, 1, 1, 4, 59, 0, 0, time.UTC)},
		// The first moment of this year where the business is.
		{EventID: "evt_e6", EventType: "charge.refunded", Kind: "refunded",
			ReceivedAt: time.Date(2026, 1, 1, 5, 0, 0, 0, time.UTC)},
		// The first moment of the last 30 days.
		{EventID: "evt_e5", Kind: "payment", ReceivedAt: time.Date(2026, 11, 9, 5, 0, 0, 0, time.UTC)},
		{
			EventID: "evt_e4", Provider: "stripe", EventType: "payment_intent.payment_failed", Kind: "payment",
			Status: models.EventFailed, ReceivedAt: time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC),
			CustomerID: &harbor.ID, HandledAt: &handled, HandledBy: "Sam Ortiz",
		},
		// The last moment before the last 7 days.
		{
			EventID: "evt_e3", EventType: "customer.updated", Status: models.EventIgnored,
			ReceivedAt: time.Date(2026, 12, 2, 4, 59, 0, 0, time.UTC),
		},
		// The first moment of the last 7 days.
		{
			EventID: "evt_e2", EventType: "charge.dispute.created", Kind: "disputed", Status: models.EventFailed,
			ReceivedAt: time.Date(2026, 12, 2, 5, 0, 0, 0, time.UTC), CustomerID: &harbor.ID, PaymentID: &p.ID,
			Amount: 22000, Currency: "USD", LastError: "It failed.",
		},
		{
			EventID: "evt_e1", Kind: "payment", ProviderPayment: "pi_dev_e1", ReceivedAt: now.Add(-time.Hour),
			CustomerID: &harbor.ID, PaymentID: &p.ID, Amount: 22000, Currency: "USD", CardBrand: "visa", Last4: "4242",
		},
	} {
		if e.Provider == "" {
			e.Provider = devpay.Name
		}
		if e.EventType == "" {
			e.EventType = "payment_intent.succeeded"
		}
		if e.Status == "" {
			e.Status = models.EventProcessed
		}
		e.OccurredAt, e.CreatedAt, e.UpdatedAt = e.ReceivedAt, e.ReceivedAt, e.ReceivedAt
		e.Payload = `{"id":"` + e.EventID + `"}`
		if err := w.db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// eventIDs are the events listed, by the providers' IDs for them.
func eventIDs(list []payments.ListedEvent) []string {
	out := []string{}
	for _, l := range list {
		out = append(out, l.Event.EventID)
	}
	return out
}

// Payment events lists the latest to come first, a page at a time, by tab,
// provider, period and words: the last 30 days by default, each period
// starting at a midnight where the business is. Each event comes with whose
// it is and the payment it is about, and the tabs are counted whatever the
// filters.
func TestListingPaymentEvents(t *testing.T) {
	w := newWorld(t)
	p := eventsKept(t, w)
	for _, tt := range []struct {
		name  string
		opts  payments.EventListOptions
		want  []string
		total int64
	}{
		{"the last 30 days, by default", payments.EventListOptions{},
			[]string{"evt_e1", "evt_e2", "evt_e3", "evt_e4", "evt_e5"}, 5},
		{"the last 7 days", payments.EventListOptions{When: payments.WhenLast7Days}, []string{"evt_e1", "evt_e2"}, 2},
		{"this year", payments.EventListOptions{When: payments.WhenThisYear},
			[]string{"evt_e1", "evt_e2", "evt_e3", "evt_e4", "evt_e5", "evt_e6"}, 6},
		{"those waiting for staff", payments.EventListOptions{Status: payments.EventsFailed}, []string{"evt_e2"}, 1},
		{"those not used", payments.EventListOptions{Status: payments.EventsIgnored}, []string{"evt_e3"}, 1},
		{"Stripe's", payments.EventListOptions{Provider: "stripe"}, []string{"evt_e4"}, 1},
		{"by the payment's number", payments.EventListOptions{Query: "pay-2026-0001"}, []string{"evt_e1", "evt_e2"}, 2},
		{"by the customer's name", payments.EventListOptions{Query: "HARBOR"},
			[]string{"evt_e1", "evt_e2", "evt_e4"}, 3},
		{"by the event's type", payments.EventListOptions{Query: "dispute"}, []string{"evt_e2"}, 1},
		{"by the event's ID", payments.EventListOptions{Query: " evt_e3 "}, []string{"evt_e3"}, 1},
		{"by the provider's ID for the payment", payments.EventListOptions{Query: "pi_dev_e1"}, []string{"evt_e1"}, 1},
		{"a page", payments.EventListOptions{Limit: 2, Offset: 1}, []string{"evt_e2", "evt_e3"}, 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.opts.Limit == 0 {
				tt.opts.Limit = 50
			}
			list, total, err := w.svc.ListEvents(t.Context(), tt.opts)
			if err != nil || total != tt.total || !reflect.DeepEqual(eventIDs(list), tt.want) {
				t.Fatalf("ListEvents = %v, %d, %v; want %v, %d", eventIDs(list), total, err, tt.want, tt.total)
			}
		})
	}

	list, _, err := w.svc.ListEvents(t.Context(), payments.EventListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if e1 := list[0]; e1.Customer == nil || e1.Customer.Name != "Harbor Pine Dental" || e1.Payment == nil ||
		e1.Payment.ID != p.ID || e1.Event.Last4 != "4242" {
		t.Errorf("evt_e1 is %+v", e1)
	}
	if e3, e4 := list[2], list[3]; e3.Customer != nil || e3.Payment != nil || e4.Customer == nil || e4.Payment != nil {
		t.Errorf("evt_e3 is %+v, and evt_e4 %+v", e3, e4)
	}

	for _, tt := range []struct {
		name  string
		opts  payments.EventListOptions
		field string
	}{
		{"a tab there is none of", payments.EventListOptions{Status: models.EventProcessed}, "status"},
		{"a period there is none of", payments.EventListOptions{When: payments.WhenLastQuarter}, "when"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := w.svc.ListEvents(t.Context(), tt.opts)
			if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != tt.field {
				t.Fatalf("refused with %v, naming %q", err, field)
			}
		})
	}

	counts, err := w.svc.CountEvents(t.Context())
	if err != nil || counts != (payments.EventCounts{All: 7, Failed: 1, Ignored: 1}) {
		t.Errorf("CountEvents = %+v, %v", counts, err)
	}
}

// A method saved is listed as saved for autopay when its customer chose, as
// they saved it, for autopay to charge it; one saved only to pay with is
// not, nor is any other event about the same method, nor one whose method
// was removed since.
func TestEventsOfMethodsSavedForAutopay(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	setup := func(ref, token string, autopay bool) {
		t.Helper()
		m := models.PaymentMethod{
			CustomerID: harbor.ID, Provider: "paypal", ProviderMethod: token, ProviderCustomer: "cus_1",
			Kind: models.MethodPayPal, CreatedAt: now,
		}
		if err := w.db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		if err := w.db.Create(&models.MethodSetup{
			CustomerID: harbor.ID, Provider: "paypal", Reference: ref, Kind: models.MethodPayPal,
			Status: models.SetupSaved, MethodID: &m.ID, Autopay: autopay, BackTo: "/payment-methods",
			CreatedAt: now, UpdatedAt: now,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	setup("ref_1", "tok_autopay", true)
	setup("ref_2", "tok_paying", false)
	for i, e := range []models.PaymentEvent{
		{EventID: "evt_saved", Kind: "method_saved", ProviderMethod: "tok_autopay"},
		{EventID: "evt_paying", Kind: "method_saved", ProviderMethod: "tok_paying"},
		{EventID: "evt_gone", Kind: "method_saved", ProviderMethod: "tok_gone"},
		{EventID: "evt_paid", Kind: "payment", ProviderMethod: "tok_autopay"},
	} {
		e.Provider, e.EventType, e.Status = "paypal", "VAULT.PAYMENT-TOKEN.CREATED", models.EventProcessed
		e.ReceivedAt = now.Add(time.Duration(i-10) * time.Minute)
		e.OccurredAt, e.CreatedAt, e.UpdatedAt, e.Payload = e.ReceivedAt, e.ReceivedAt, e.ReceivedAt, "{}"
		if err := w.db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
	list, _, err := w.svc.ListEvents(t.Context(), payments.EventListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, l := range list {
		got[l.Event.EventID] = l.ForAutopay
	}
	want := map[string]bool{"evt_saved": true, "evt_paying": false, "evt_gone": false, "evt_paid": false}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("saved for autopay: %v, want %v", got, want)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "payment_methods"})
	if _, _, err := w.svc.ListEvents(t.Context(), payments.EventListOptions{Limit: 50}); !errors.Is(err,
		testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), "find the methods saved for autopay: ") {
		t.Fatalf("err = %v, want the database's failure", err)
	}
}

// Failed lists every event waiting for staff however long it has waited, as
// nothing else brings one back; the period, the last 30 days by default,
// narrows every other tab, and is still checked.
func TestEventsWaitingForStaffHoweverLong(t *testing.T) {
	w := newWorld(t)
	old := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	e := models.PaymentEvent{
		Provider: devpay.Name, EventID: "evt_old", EventType: "charge.dispute.created", Kind: "disputed",
		Status: models.EventFailed, Attempts: 3, OccurredAt: old, ReceivedAt: old, CreatedAt: old, UpdatedAt: old,
		Payload: `{"id":"evt_old"}`, LastError: "It failed.",
	}
	if err := w.db.Create(&e).Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		opts payments.EventListOptions
		want []string
	}{
		{"on Failed", payments.EventListOptions{Status: payments.EventsFailed}, []string{"evt_old"}},
		{"on Failed, whatever the period", payments.EventListOptions{Status: payments.EventsFailed,
			When: payments.WhenLast7Days}, []string{"evt_old"}},
		{"not on All", payments.EventListOptions{}, []string{}},
		{"on All this year", payments.EventListOptions{When: payments.WhenThisYear}, []string{"evt_old"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.Limit = 50
			list, total, err := w.svc.ListEvents(t.Context(), tt.opts)
			if err != nil || total != int64(len(tt.want)) || !reflect.DeepEqual(eventIDs(list), tt.want) {
				t.Fatalf("ListEvents = %v, %d, %v; want %v", eventIDs(list), total, err, tt.want)
			}
		})
	}
	_, _, err := w.svc.ListEvents(t.Context(), payments.EventListOptions{Status: payments.EventsFailed,
		When: payments.WhenLastQuarter, Limit: 50})
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "when" {
		t.Fatalf("a period there is none of was refused with %v, naming %q", err, field)
	}
}

// The page says how each provider's events have come: how many, and when
// the first and the last came, none before the first. It names the providers
// this server takes payments through, as set, connected or not.
func TestWhereTheEventsCameFrom(t *testing.T) {
	w := newWorld(t)
	if got, err := w.svc.EventsFrom(t.Context(), devpay.Name); err != nil ||
		got != (payments.EventSource{Provider: devpay.Name}) {
		t.Fatalf("before any, EventsFrom = %+v, %v", got, err)
	}
	eventsKept(t, w)
	for _, tt := range []struct {
		name        string
		events      int64
		first, last time.Time
	}{
		{devpay.Name, 6, time.Date(2026, 1, 1, 4, 59, 0, 0, time.UTC), now.Add(-time.Hour)},
		{"stripe", 1, time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC), time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC)},
	} {
		got, err := w.svc.EventsFrom(t.Context(), tt.name)
		if err != nil || got.Provider != tt.name || got.Events != tt.events || got.First == nil ||
			!got.First.Equal(tt.first) || got.Last == nil || !got.Last.Equal(tt.last) {
			t.Errorf("EventsFrom(%s) = %+v, %v", tt.name, got, err)
		}
	}

	if got := paying(t, w, stand()).ProviderNames(); !reflect.DeepEqual(got, []string{devpay.Name}) {
		t.Errorf("the providers are %q", got)
	}
	if got := w.svc.ProviderNames(); len(got) != 0 {
		t.Errorf("without a provider, the providers are %q", got)
	}
}

// The rail, Home and the page's alert count the events that ran out of tries
// which nobody has dealt with, and name the latest.
func TestTheEventsWaitingForStaff(t *testing.T) {
	w := newWorld(t)
	if n, latest, err := w.svc.FailedEvents(t.Context()); n != 0 || latest != nil || err != nil {
		t.Fatalf("before any, FailedEvents = %d, %+v, %v", n, latest, err)
	}
	p := eventsKept(t, w)
	n, latest, err := w.svc.FailedEvents(t.Context())
	if err != nil || n != 1 || latest == nil || latest.Event.EventID != "evt_e2" || latest.Customer == nil ||
		latest.Customer.Name != "Harbor Pine Dental" || latest.Payment == nil || latest.Payment.ID != p.ID {
		t.Fatalf("FailedEvents = %d, %+v, %v", n, latest, err)
	}

	// Somebody deals with it the moment it has been counted: the count
	// stands, with nothing to show for it, until the next look.
	var (
		dealt     bool
		dealtFail error
	)
	name := "test:dealt with between the count and the read"
	if err := w.db.Callback().Query().After("gorm:query").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table != "payment_events" || dealt {
			return
		}
		dealt = true
		dealtFail = w.db.Model(&models.PaymentEvent{}).Where("event_id = ?", "evt_e2").Update("handled_at", now).Error
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.db.Callback().Query().Remove(name) })
	if n, latest, err = w.svc.FailedEvents(t.Context()); err != nil || n != 1 || latest != nil || !dealt ||
		dealtFail != nil {
		t.Fatalf("dealt with mid-look, FailedEvents = %d, %+v, %v; dealing with it: %v", n, latest, err, dealtFail)
	}
}

// An event's panel has its tries, the invoices a decline was for, and its
// page in the provider's dashboard while this server takes payments through
// that provider. Of two providers' events with one ID, the latest to come is
// shown.
func TestAPaymentEventsPanel(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	prov.dashboard = func(kind, id string) string { return "https://dashboard.example/" + kind + "/" + id }
	box := catching(prov)
	svc := paying(t, w, prov)
	approving(t, w, prov, svc, harbor, false)
	box.takeIn(t, prov, svc, "payment_intent.payment_failed")
	apply(t, svc, 1)
	e := w.eventOf(t, "payment_intent.payment_failed")

	got, err := svc.Event(t.Context(), e.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Event.ID != e.ID || got.Payment != nil || got.Customer == nil || got.Customer.ID != harbor.ID ||
		!reflect.DeepEqual(got.Invoices, []string{*sooner.Number, *later.Number}) || len(got.Tries) != 1 ||
		got.Tries[0].Outcome != models.EventProcessed ||
		got.DashboardURL != "https://dashboard.example/"+provider.LinkEvent+"/"+e.EventID {
		t.Fatalf("the panel has %+v", got)
	}

	for _, name := range []string{devpay.Name, "stripe"} {
		if err := w.db.Create(&models.PaymentEvent{
			Provider: name, EventID: "evt_same", EventType: "customer.updated", Status: models.EventIgnored,
			OccurredAt: now, ReceivedAt: now, Payload: "{}", CreatedAt: now, UpdatedAt: now,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	got, err = svc.Event(t.Context(), "evt_same")
	if err != nil || got.Event.Provider != "stripe" || got.DashboardURL != "" || len(got.Tries) != 0 ||
		got.Invoices != nil {
		t.Fatalf("of two with one ID, the panel has %+v, %v", got, err)
	}

	_, err = svc.Event(t.Context(), "evt_none")
	if e, _ := refusal(t, err); e.Status != http.StatusNotFound || e.Message != "There is no payment event evt_none." {
		t.Fatalf("an event there is none of: %v", err)
	}
}

// disputedWhileClearing is a dispute of a payment still clearing that ran
// out of tries, as the drawing's failed event did: the service that tried
// it, the payment, and the event.
func disputedWhileClearing(t *testing.T, w *world) (*payments.Service, models.Payment, models.PaymentEvent) {
	t.Helper()
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	clearing := models.Payment{
		Number: "PAY-2026-0050", CustomerID: harbor.ID, Status: models.PaymentPending,
		Method: models.MethodBankAccount, Amount: 99900, Currency: "USD", ReceivedOn: "2026-12-07",
		Provider: devpay.Name, ProviderPayment: "pi_dev_clearing", BankName: "STRIPE TEST BANK", Last4: "6789",
		Unapplied: 99900, CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&clearing).Error; err != nil {
		t.Fatal(err)
	}
	if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
		Kind: devpay.SimulateDispute, PaymentID: "pi_dev_clearing", Customer: "cus_dev_harbor", Currency: "USD",
		Amount: 99900,
	}); err != nil {
		t.Fatal(err)
	}
	box.takeIn(t, prov, svc, "charge.dispute.created")
	for _, at := range []time.Duration{0, 5 * time.Minute, 30 * time.Minute} {
		w.clock = now.Add(at)
		apply(t, svc, 1)
	}
	e := w.eventOf(t, "charge.dispute.created")
	if e.Status != models.EventFailed || e.Attempts != payments.EventTries || e.LastError != stillClearing {
		t.Fatalf("the dispute came to %+v", e)
	}
	return svc, clearing, e
}

// A replay tries an event that ran out of tries again, at once, with who
// asked: before what made it fail is put right, it fails again, and waits
// for staff again, with no tries of its own; after, it is applied. Only an
// event that waits for staff can be replayed.
func TestReplayingAnEventThatFailed(t *testing.T) {
	w := newWorld(t)
	svc, clearing, e := disputedWhileClearing(t, w)

	w.clock = now.Add(time.Hour)
	got, err := svc.Replay(t.Context(), sam, e.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if ev := got.Event; ev.Status != models.EventFailed || ev.Attempts != 4 || ev.NextAttemptAt != nil ||
		ev.LastError != stillClearing || ev.ReplayedAt == nil || !ev.ReplayedAt.Equal(w.clock) ||
		ev.ReplayedBy != "Sam Ortiz" || len(got.Tries) != 4 || got.Tries[3].TriedBy != "Sam Ortiz" ||
		got.Tries[3].Outcome != models.EventTryFailed || !got.Tries[3].TriedAt.Equal(w.clock) {
		t.Fatalf("replayed while still clearing, it came to %+v", got)
	}
	w.clock = now.Add(2 * time.Hour)
	apply(t, svc, 0)

	if err := w.db.Model(&clearing).Update("status", models.PaymentSucceeded).Error; err != nil {
		t.Fatal(err)
	}
	got, err = svc.Replay(t.Context(), sam, e.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if ev := got.Event; ev.Status != models.EventProcessed || ev.Attempts != 5 || ev.LastError != "" ||
		ev.ProcessedAt == nil || !ev.ProcessedAt.Equal(w.clock) || !ev.ReplayedAt.Equal(w.clock) || len(got.Tries) != 5 ||
		got.Tries[4].Outcome != models.EventProcessed || got.Tries[4].TriedBy != "Sam Ortiz" || got.Payment == nil ||
		got.Payment.Status != models.PaymentDisputed {
		t.Fatalf("replayed once cleared, it came to %+v", got)
	}

	for _, deal := range []func() (*payments.EventFound, error){
		func() (*payments.EventFound, error) { return svc.Replay(t.Context(), sam, e.EventID) },
		func() (*payments.EventFound, error) { return svc.HandleEvent(t.Context(), sam, e.EventID) },
	} {
		_, err := deal()
		if e, _ := refusal(t, err); e.Code != apierr.CodeConflict ||
			e.Message != "This event did not fail, so there is nothing to deal with." {
			t.Errorf("dealing with a processed event: %v", err)
		}
	}
	for _, deal := range []func() (*payments.EventFound, error){
		func() (*payments.EventFound, error) { return svc.Replay(t.Context(), sam, "evt_none") },
		func() (*payments.EventFound, error) { return svc.HandleEvent(t.Context(), sam, "evt_none") },
	} {
		_, err := deal()
		if e, _ := refusal(t, err); e.Status != http.StatusNotFound {
			t.Errorf("dealing with an event there is none of: %v", err)
		}
	}
}

// Marking an event handled takes it off Failed, with who and when, and it
// stays failed. Then it cannot be replayed or marked again; nor can an event
// the worker is still trying.
func TestMarkingAnEventHandled(t *testing.T) {
	w := newWorld(t)
	svc, _, e := disputedWhileClearing(t, w)
	w.clock = now.Add(time.Hour)
	got, err := svc.HandleEvent(t.Context(), sam, e.EventID)
	if err != nil {
		t.Fatal(err)
	}
	if ev := got.Event; ev.Status != models.EventFailed || ev.HandledAt == nil || !ev.HandledAt.Equal(w.clock) ||
		ev.HandledBy != "Sam Ortiz" || ev.Unhandled() || len(got.Tries) != payments.EventTries {
		t.Fatalf("marked handled, it came to %+v", got)
	}
	if n, _, err := svc.FailedEvents(t.Context()); n != 0 || err != nil {
		t.Errorf("%d wait for staff, %v", n, err)
	}

	pending := models.PaymentEvent{
		Provider: devpay.Name, EventID: "evt_pending", EventType: "payment_intent.succeeded", Kind: "payment",
		Status: models.EventPending, Attempts: 1, NextAttemptAt: new(now.Add(time.Hour)), OccurredAt: now,
		ReceivedAt: now, Payload: "{}", CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&pending).Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, event, says string
	}{
		{"dealt with", e.EventID, "Sam Ortiz dealt with this event already."},
		{"still being tried", "evt_pending", "This event is being tried, or is tried again on its own: it is not " +
			"waiting for anyone."},
	} {
		for _, deal := range []func() (*payments.EventFound, error){
			func() (*payments.EventFound, error) { return svc.Replay(t.Context(), sam, tt.event) },
			func() (*payments.EventFound, error) { return svc.HandleEvent(t.Context(), sam, tt.event) },
		} {
			_, err := deal()
			if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != tt.says {
				t.Errorf("%s: %v", tt.name, err)
			}
		}
	}
	if ev := w.eventOf(t, "payment_intent.succeeded"); ev.Status != models.EventPending || ev.Attempts != 1 {
		t.Errorf("the event being tried came to %+v", ev)
	}
}

// Each statement Payment events sends that fails fails what asked for it,
// saying what it was doing: no list of guesses, and nothing half kept.
func TestEveryStatementPaymentEventsSendsThatFails(t *testing.T) {
	ctx := t.Context
	list := func(svc *payments.Service, _ string) error {
		_, _, err := svc.ListEvents(ctx(), payments.EventListOptions{Limit: 50})
		return err
	}
	counts := func(svc *payments.Service, _ string) error { _, err := svc.CountEvents(ctx()); return err }
	from := func(svc *payments.Service, _ string) error { _, err := svc.EventsFrom(ctx(), devpay.Name); return err }
	failed := func(svc *payments.Service, _ string) error { _, _, err := svc.FailedEvents(ctx()); return err }
	panel := func(svc *payments.Service, id string) error { _, err := svc.Event(ctx(), id); return err }
	replay := func(svc *payments.Service, id string) error { _, err := svc.Replay(ctx(), sam, id); return err }
	handle := func(svc *payments.Service, id string) error { _, err := svc.HandleEvent(ctx(), sam, id); return err }
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	for _, tt := range []struct {
		name  string
		ask   func(*payments.Service, string) error
		fault testsupport.Fault
		says  string
	}{
		{"counting the list", list, q("payment_events", 0), "count the payment events: "},
		{"listing them", list, q("payment_events", 1), "list the payment events: "},
		{"finding whose they are", list, q("customers", 0), "find whose the payment events are: "},
		{"finding their payments", list, q("payments", 0), "find the payments the payment events are about: "},
		{"counting them all", counts, q("payment_events", 0), "count the payment events: "},
		{"counting those that failed", counts, q("payment_events", 1), "count the payment events that failed: "},
		{"counting those ignored", counts, q("payment_events", 2), "count the payment events ignored: "},
		{"counting a provider's", from, q("payment_events", 0), "count the payment events from dev: "},
		{"finding when they came", from, q("payment_events", 1), "find when the payment events from dev came: "},
		{"counting those waiting", failed, q("payment_events", 0), "count the payment events that failed: "},
		{"finding the latest waiting", failed, q("payment_events", 1),
			"find the latest payment event that failed: "},
		{"finding whose the latest is", failed, q("customers", 0), "find whose the payment events are: "},
		{"finding the event", panel, q("payment_events", 0), "find payment event evt_dev_"},
		{"finding whose it is", panel, q("customers", 0), "find whose the payment events are: "},
		{"reading its tries", panel, q("payment_event_tries", 0), "read the tries at payment event evt_dev_"},
		{"locking it for a replay", replay, q("payment_events", 1), "find payment event "},
		{"holding it for a replay", replay, testsupport.Fault{Op: testsupport.Update, Table: "payment_events"},
			"hold payment event evt_dev_"},
		{"keeping the replay's try", replay, testsupport.Fault{Op: testsupport.Create, Table: "payment_event_tries"},
			"record the try at payment event "},
		{"locking it to mark it handled", handle, q("payment_events", 1), "find payment event "},
		{"marking it handled", handle, testsupport.Fault{Op: testsupport.Update, Table: "payment_events"},
			"mark payment event evt_dev_"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, _, e := disputedWhileClearing(t, w)
			testsupport.Fail(t, w.db, tt.fault)
			err := tt.ask(svc, e.EventID)
			if _, ok := apierr.As(err); ok || !errors.Is(err, testsupport.ErrInjected) ||
				!strings.HasPrefix(err.Error(), tt.says) {
				t.Fatalf("err = %v, want the database's failure, saying %q", err, tt.says)
			}
		})
	}

	// A decline's invoices that cannot be read fail its panel.
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	approving(t, w, prov, svc, harbor, false)
	box.takeIn(t, prov, svc, "payment_intent.payment_failed")
	apply(t, svc, 1)
	testsupport.Fail(t, w.db, q("invoices", 0))
	err := panel(svc, w.eventOf(t, "payment_intent.payment_failed").EventID)
	if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), "read the invoices payment event evt_dev_") {
		t.Fatalf("err = %v", err)
	}
}
