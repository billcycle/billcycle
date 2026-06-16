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

package v1_test

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/stripe"
	"github.com/billcycle/billcycle/testsupport"
)

// eventsPath is Payment events' list; an event is below it, by the
// provider's ID for it.
const eventsPath = "/api/v1/admin/payment-events"

// paymentEventBody is a payment event as Payment events lists it.
type paymentEventBody struct {
	Event      string     `json:"event"`
	Provider   string     `json:"provider"`
	Type       string     `json:"type"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	ReceivedAt time.Time  `json:"received_at"`
	CaughtUp   bool       `json:"caught_up"`
	Attempts   int        `json:"attempts"`
	Customer   *namedBody `json:"customer"`
	Payment    *struct {
		Number string `json:"number"`
	} `json:"payment"`
	Amount     int64      `json:"amount"`
	Currency   string     `json:"currency"`
	CardBrand  string     `json:"card_brand"`
	Last4      string     `json:"last4"`
	ReplayedAt *time.Time `json:"replayed_at"`
	Handled    bool       `json:"handled"`
	Replayable bool       `json:"replayable"`
}

// paymentEventsBody is a page of payment events, with each tab's count, and
// how the events of each provider the server takes payments through come.
type paymentEventsBody struct {
	Items  []paymentEventBody `json:"items"`
	Total  int64              `json:"total"`
	Counts struct {
		All     int64 `json:"all"`
		Failed  int64 `json:"failed"`
		Ignored int64 `json:"ignored"`
	} `json:"counts"`
	Sources []struct {
		Provider     string     `json:"provider"`
		WebhookURL   string     `json:"webhook_url"`
		Events       int64      `json:"events"`
		FirstEventAt *time.Time `json:"first_event_at"`
		LastEventAt  *time.Time `json:"last_event_at"`
	} `json:"sources"`
}

// events are the provider's IDs of the events listed, in order.
func (b paymentEventsBody) events() []string {
	out := []string{}
	for _, e := range b.Items {
		out = append(out, e.Event)
	}
	return out
}

// paymentEventDetailBody is a payment event as its panel is sent it.
type paymentEventDetailBody struct {
	paymentEventBody
	LastError     string     `json:"last_error"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	ProcessedAt   *time.Time `json:"processed_at"`
	ReplayedBy    string     `json:"replayed_by"`
	HandledAt     *time.Time `json:"handled_at"`
	HandledBy     string     `json:"handled_by"`
	Tries         []struct {
		Outcome string `json:"outcome"`
		Problem string `json:"problem"`
		TriedBy string `json:"tried_by"`
	} `json:"tries"`
	Invoices     []string `json:"invoices"`
	Payload      string   `json:"payload"`
	DashboardURL string   `json:"dashboard_url"`
}

// failedEventsBody is how many payment events wait for staff, and the
// latest of them.
type failedEventsBody struct {
	Count  int64             `json:"count"`
	Latest *paymentEventBody `json:"latest"`
}

// keepEvent keeps e as though its provider sent it when it was received,
// with what every kept event has, and returns it as the database has it.
func (a *api) keepEvent(e models.PaymentEvent) models.PaymentEvent {
	a.t.Helper()
	e.OccurredAt, e.CreatedAt, e.UpdatedAt = e.ReceivedAt, e.ReceivedAt, e.ReceivedAt
	e.Payload = `{"id":"` + e.EventID + `","type":"` + e.EventType + `"}`
	if err := a.db.Create(&e).Error; err != nil {
		a.t.Fatal(err)
	}
	return a.event(e.EventID)
}

// event is the event the provider calls id, as the database has it.
func (a *api) event(id string) models.PaymentEvent {
	a.t.Helper()
	var e models.PaymentEvent
	if err := a.db.Where("event_id = ?", id).Take(&e).Error; err != nil {
		a.t.Fatal(err)
	}
	return e
}

// ranOutOfTries has e's three tries fail, saying why, as the worker's would
// while the database was away, so that it waits for staff.
func (a *api) ranOutOfTries(e models.PaymentEvent, why string) {
	a.t.Helper()
	if err := a.db.Model(&models.PaymentEvent{}).Where("id = ?", e.ID).Updates(map[string]any{
		"status": models.EventFailed, "attempts": 3, "next_attempt_at": nil, "last_error": why,
	}).Error; err != nil {
		a.t.Fatal(err)
	}
	for _, after := range []time.Duration{0, 5 * time.Minute, 30 * time.Minute} {
		if err := a.db.Create(&models.PaymentEventTry{
			PaymentEventID: e.ID, TriedAt: e.ReceivedAt.Add(after), Outcome: models.EventTryFailed, Problem: why,
		}).Error; err != nil {
			a.t.Fatal(err)
		}
	}
}

// Staff follow what the stand-in told BillCycle about a customer paying. The
// event that said the first card was declined names the invoice it was for.
// The event that said the next card went through ran out of tries while the
// database was away: it waits on Failed, counted for the rail, with each try
// and why it failed, until Sam replays it. The replay applies it, without
// paying the invoice twice, and says who replayed it; and an event replayed
// waits for nobody, so neither a replay nor marking it handled is taken
// again.
func TestPaymentEventsThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	// Stripe's events, from before this server took payments through the
	// stand-in.
	older := a.keepEvent(models.PaymentEvent{
		Provider: stripe.Name, EventID: "evt_1QdXr2Ke8bT4Lw2e", EventType: "payment_intent.succeeded", Kind: "payment",
		Status: models.EventProcessed, ReceivedAt: time.Now().UTC().AddDate(0, 0, -8),
	})

	events := a.catchEvents()
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardDeclined)}), http.StatusPaymentRequired, "payment_failed")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)}), http.StatusCreated, "")
	for _, typ := range []string{"payment_intent.payment_failed", "payment_intent.succeeded"} {
		ev := events(typ)
		if len(ev) != 1 {
			t.Fatalf("the stand-in sent %d %s events, want 1", len(ev), typ)
		}
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/webhooks/dev", raw: ev[0].body,
			header: map[string]string{devpay.SignatureHeader: ev[0].header.Get(devpay.SignatureHeader)}}),
			http.StatusNoContent, "")
	}
	declined, paid := a.standInEvent("payment_intent.payment_failed"), a.standInEvent("payment_intent.succeeded")
	why := "BillCycle could not apply it: the database could not be reached."
	a.ranOutOfTries(paid, why)
	ignored := a.keepEvent(models.PaymentEvent{
		Provider: devpay.Name, EventID: "evt_dev_customer", EventType: "customer.updated",
		Status: models.EventIgnored, ReceivedAt: time.Now().UTC(),
	})

	// Every event of the last 30 days, the latest first, with how many
	// there are on each tab, and how the stand-in's events have come.
	rec := a.do(request{method: http.MethodGet, path: eventsPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	list := decode[paymentEventsBody](t, rec)
	if got, want := list.events(), []string{ignored.EventID, paid.EventID, declined.EventID, older.EventID}; !reflect.DeepEqual(got, want) ||
		list.Total != 4 || list.Counts.All != 4 || list.Counts.Failed != 1 || list.Counts.Ignored != 1 {
		t.Fatalf("listed %v of %d, counted %+v", got, list.Total, list.Counts)
	}
	row := list.Items[1]
	if row.Provider != devpay.Name || row.Type != "payment_intent.succeeded" || row.Kind != "payment" ||
		row.Status != models.EventFailed ||
		row.Attempts != 3 || row.Customer == nil || *row.Customer != (namedBody{Slug: "kestrel-law", Name: "Kestrel Law"}) ||
		row.Payment == nil || row.Payment.Number != payNumber("0001") || row.Amount != sent.Balance ||
		row.Currency != "USD" || row.CardBrand != "visa" || row.Last4 != "4242" || row.ReplayedAt != nil ||
		row.Handled || !row.Replayable || row.CaughtUp || !row.ReceivedAt.Equal(paid.ReceivedAt) {
		t.Fatalf("the payment's event: %+v", row)
	}
	// The stand-in for Stripe, and the one for PayPal beside it, which has
	// sent nothing yet; neither has an address, as both hand their events
	// over inside the server.
	if len(list.Sources) != 2 {
		t.Fatalf("sources: %+v", list.Sources)
	}
	if src := list.Sources[0]; src.Provider != devpay.Name || src.WebhookURL != "" || src.Events != 3 ||
		src.FirstEventAt == nil || !src.FirstEventAt.Equal(declined.ReceivedAt) || src.LastEventAt == nil ||
		!src.LastEventAt.Equal(ignored.ReceivedAt) {
		t.Fatalf("the stand-in's events: %+v", src)
	}
	if src := list.Sources[1]; src.Provider != devpaypal.Name || src.WebhookURL != "" || src.Events != 0 ||
		src.FirstEventAt != nil || src.LastEventAt != nil {
		t.Fatalf("PayPal's stand-in's events: %+v", src)
	}

	pages := []struct {
		name, query string
		want        []string
		total       int64
	}{
		{"that failed", "?status=failed", []string{paid.EventID}, 1},
		{"ignored", "?status=ignored", []string{ignored.EventID}, 1},
		{"from Stripe", "?provider=stripe", []string{older.EventID}, 1},
		{"of the last 7 days", "?when=last-7-days", []string{ignored.EventID, paid.EventID, declined.EventID}, 3},
		{"found by the customer", "?q=kestrel", []string{paid.EventID, declined.EventID}, 2},
		{"found by the payment", "?q=" + payNumber("0001"), []string{paid.EventID}, 1},
		{"found by the event", "?q=" + older.EventID, []string{older.EventID}, 1},
		{"a page at a time", "?limit=1&offset=1", []string{paid.EventID}, 4},
	}
	for _, tt := range pages {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodGet, path: eventsPath + tt.query, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			got := decode[paymentEventsBody](t, rec)
			if !reflect.DeepEqual(got.events(), tt.want) || got.Total != tt.total || got.Counts.All != 4 {
				t.Fatalf("listed %v of %d, counted %+v", got.events(), got.Total, got.Counts)
			}
		})
	}
	for _, tt := range []struct{ query, field string }{{"?status=waiting", "status"}, {"?when=last-week", "when"}} {
		rec := a.do(request{method: http.MethodGet, path: eventsPath + tt.query, cookie: sam})
		expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
		if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
			t.Fatalf("%s refused naming %v: %s", tt.query, got, rec.Body)
		}
	}

	// The rail's count, and the one Home and the page's alert name.
	rec = a.do(request{method: http.MethodGet, path: eventsPath + "/failed", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[failedEventsBody](t, rec); got.Count != 1 || got.Latest == nil || got.Latest.Event != paid.EventID ||
		!got.Latest.Replayable || got.Latest.Payment == nil {
		t.Fatalf("failed: %s", rec.Body)
	}

	// The decline is about no payment, so its panel names the invoice it
	// was for; it has not been tried, as no worker runs here.
	rec = a.do(request{method: http.MethodGet, path: eventsPath + "/" + declined.EventID, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	panel := decode[paymentEventDetailBody](t, rec)
	if panel.Status != models.EventPending || panel.Payment != nil || panel.Customer == nil ||
		!reflect.DeepEqual(panel.Invoices, []string{sent.Number}) || panel.Payload != declined.Payload ||
		panel.NextAttemptAt == nil || len(panel.Tries) != 0 || panel.Tries == nil || panel.DashboardURL != "" {
		t.Fatalf("the decline's panel: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: eventsPath + "/" + paid.EventID, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	panel = decode[paymentEventDetailBody](t, rec)
	if panel.Status != models.EventFailed || panel.LastError != why || panel.NextAttemptAt != nil ||
		len(panel.Tries) != 3 || panel.Tries[2].Outcome != models.EventTryFailed || panel.Tries[2].Problem != why ||
		panel.Tries[2].TriedBy != "" || panel.Invoices == nil || len(panel.Invoices) != 0 || panel.ReplayedBy != "" ||
		panel.HandledAt != nil || panel.ProcessedAt != nil {
		t.Fatalf("the payment's panel: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: eventsPath + "/evt_dev_none", cookie: sam}),
		http.StatusNotFound, "not_found")

	// Sam replays it once the database is back.
	rec = a.do(request{method: http.MethodPost, path: eventsPath + "/" + paid.EventID + "/replays", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	panel = decode[paymentEventDetailBody](t, rec)
	if panel.Status != models.EventProcessed || panel.Attempts != 4 || panel.LastError != "" || panel.ReplayedAt == nil ||
		panel.ReplayedBy != "Sam Ortiz" || panel.Replayable || panel.ProcessedAt == nil || len(panel.Tries) != 4 ||
		panel.Tries[3].Outcome != models.EventTryProcessed || panel.Tries[3].TriedBy != "Sam Ortiz" ||
		panel.Payment == nil || panel.Payment.Number != payNumber("0001") {
		t.Fatalf("replayed: %s", rec.Body)
	}
	if n := a.rows(&models.Payment{}); n != 1 {
		t.Fatalf("%d payments after the replay, want the one", n)
	}
	refusals := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"replaying it again", request{method: http.MethodPost, path: eventsPath + "/" + paid.EventID + "/replays"},
			http.StatusConflict, "conflict"},
		{"marking it handled", request{method: http.MethodPut, path: eventsPath + "/" + paid.EventID + "/handled"},
			http.StatusConflict, "conflict"},
		{"replaying one yet to be tried", request{method: http.MethodPost,
			path: eventsPath + "/" + declined.EventID + "/replays"}, http.StatusConflict, "conflict"},
		{"replaying one nobody has", request{method: http.MethodPost, path: eventsPath + "/evt_dev_none/replays"},
			http.StatusNotFound, "not_found"},
		{"marking one nobody has handled", request{method: http.MethodPut, path: eventsPath + "/evt_dev_none/handled"},
			http.StatusNotFound, "not_found"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			expect(t, a.do(tt.req), tt.status, tt.code)
		})
	}
	rec = a.do(request{method: http.MethodGet, path: eventsPath + "/failed", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[failedEventsBody](t, rec); got.Count != 0 || got.Latest != nil ||
		!strings.Contains(rec.Body.String(), `"latest":null`) {
		t.Fatalf("failed after the replay: %s", rec.Body)
	}

	// The payment's page says what the provider said of it, for its trail:
	// the payment that went through, and not the decline before it, which
	// is no payment's.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + payNumber("0001"), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	said := decode[paymentSaidBody](t, rec).Events
	if len(said) != 1 || said[0].Event != paid.EventID || said[0].Provider != devpay.Name ||
		said[0].Type != "payment_intent.succeeded" || said[0].Status != models.EventProcessed || said[0].Handled ||
		!said[0].ReceivedAt.Equal(paid.ReceivedAt) {
		t.Fatalf("the payment's events: %+v", said)
	}
}

// paymentSaidBody is what a payment's page says the provider said of it.
type paymentSaidBody struct {
	Events []struct {
		Event, Provider, Type, Status string
		Handled                       bool
		ReceivedAt                    time.Time `json:"received_at"`
	} `json:"events"`
}

// standInEvent is the stand-in's event of type typ, as the database has it.
func (a *api) standInEvent(typ string) models.PaymentEvent {
	a.t.Helper()
	var e models.PaymentEvent
	if err := a.db.Where("provider = ? AND event_type = ?", devpay.Name, typ).Take(&e).Error; err != nil {
		a.t.Fatal(err)
	}
	return e
}

// elsewhere is why an event from a provider the server no longer takes
// payments through fails.
const elsewhere = "The event came from a payment provider this server no longer takes payments through, so it " +
	"cannot be read back."

// A dispute Stripe sent before this server took payments through the
// stand-in fails its replay again, saying why, and waits as it did, the
// replay among its tries. Sam marks it handled instead, which takes it off
// Failed and says who did and when; it is then dealt with for good.
func TestMarkingAPaymentEventHandled(t *testing.T) {
	a := standIn(t)
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	e := a.keepEvent(models.PaymentEvent{
		Provider: stripe.Name, EventID: "evt_1QdXr2Ke8bT4Lw2e", EventType: "charge.dispute.created", Kind: "disputed",
		Status: models.EventPending, ReceivedAt: time.Now().UTC().Add(-time.Hour),
	})
	a.ranOutOfTries(e, elsewhere)
	one := eventsPath + "/" + e.EventID

	rec := a.do(request{method: http.MethodPost, path: one + "/replays", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	panel := decode[paymentEventDetailBody](t, rec)
	if panel.Status != models.EventFailed || panel.Attempts != 4 || panel.LastError != elsewhere || !panel.Replayable ||
		panel.ReplayedBy != "Sam Ortiz" || panel.ReplayedAt == nil || len(panel.Tries) != 4 ||
		panel.Tries[3].Outcome != models.EventTryFailed || panel.Tries[3].Problem != elsewhere ||
		panel.Tries[3].TriedBy != "Sam Ortiz" {
		t.Fatalf("replayed: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPut, path: one + "/handled", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	panel = decode[paymentEventDetailBody](t, rec)
	if !panel.Handled || panel.HandledBy != "Sam Ortiz" || panel.HandledAt == nil || panel.Replayable ||
		panel.Status != models.EventFailed || len(panel.Tries) != 4 {
		t.Fatalf("handled: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: eventsPath + "?status=failed", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paymentEventsBody](t, rec); len(got.Items) != 0 || got.Counts.Failed != 0 || got.Counts.All != 1 {
		t.Fatalf("Failed after it was handled: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: eventsPath + "/failed", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[failedEventsBody](t, rec); got.Count != 0 || got.Latest != nil {
		t.Fatalf("failed after it was handled: %s", rec.Body)
	}
	for _, req := range []request{
		{method: http.MethodPost, path: one + "/replays", cookie: sam},
		{method: http.MethodPut, path: one + "/handled", cookie: sam},
	} {
		rec := a.do(req)
		expect(t, rec, http.StatusConflict, "conflict")
		if got := decode[errorBody](t, rec).Error; got != "Sam Ortiz dealt with this event already." {
			t.Fatalf("%s %s refused saying %q", req.method, req.path, got)
		}
	}
}

// On a server that takes payments through Stripe, the page says where Stripe
// sends its events, how many have come and when, counting only Stripe's, and
// where PayPal sends its own, none yet. An event's panel links to it in
// Stripe's dashboard once the keys are saved; one from another provider
// links nowhere.
func TestWhereStripeSendsPaymentEvents(t *testing.T) {
	a := newAPI(t, stripeURL)
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	source := func() string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: eventsPath, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		got := decode[paymentEventsBody](t, rec)
		if len(got.Sources) != 2 || got.Sources[0].Provider != stripe.Name ||
			got.Sources[0].WebhookURL != stripeURL+"/api/v1/webhooks/stripe" || got.Items == nil {
			t.Fatalf("listed: %s", rec.Body)
		}
		if pal := got.Sources[1]; pal.Provider != paypal.Name || pal.WebhookURL != stripeURL+"/api/v1/webhooks/paypal" ||
			pal.Events != 0 || pal.FirstEventAt != nil || pal.LastEventAt != nil {
			t.Fatalf("PayPal's: %+v", pal)
		}
		src := got.Sources[0]
		var first, last string
		if src.FirstEventAt != nil {
			first = src.FirstEventAt.UTC().Format(time.RFC3339Nano)
		}
		if src.LastEventAt != nil {
			last = src.LastEventAt.UTC().Format(time.RFC3339Nano)
		}
		return fmt.Sprintf("%d %s %s", src.Events, first, last)
	}
	if got := source(); got != "0  " {
		t.Fatalf("before any came: %q", got)
	}

	now := time.Now().UTC()
	first := a.keepEvent(models.PaymentEvent{
		Provider: stripe.Name, EventID: "evt_1QdXr2Ke8bT4Lw2e", EventType: "payment_intent.succeeded", Kind: "payment",
		Status: models.EventProcessed, ReceivedAt: now.Add(-2 * time.Hour),
	})
	other := a.keepEvent(models.PaymentEvent{
		Provider: devpay.Name, EventID: "evt_dev_1", EventType: "payment_intent.succeeded", Kind: "payment",
		Status: models.EventProcessed, ReceivedAt: now.Add(-time.Hour),
	})
	last := a.keepEvent(models.PaymentEvent{
		Provider: stripe.Name, EventID: "evt_1QdXs9Ke8bT4Lw2f", EventType: "charge.refunded", Kind: "refunded",
		Status: models.EventProcessed, ReceivedAt: now.Add(-30 * time.Minute),
	})
	if got, want := source(), "2 "+first.ReceivedAt.UTC().Format(time.RFC3339Nano)+" "+
		last.ReceivedAt.UTC().Format(time.RFC3339Nano); got != want {
		t.Fatalf("Stripe's events: %q, want %q", got, want)
	}

	dashboard := func(e models.PaymentEvent) string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: eventsPath + "/" + e.EventID, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[paymentEventDetailBody](t, rec).DashboardURL
	}
	if got := dashboard(first); got != "" {
		t.Fatalf("with no keys saved, the panel links to %q", got)
	}
	keyed, err := stripe.New(stripe.Options{SecretKey: "sk_test_51Example", WebhookSecret: "whsec_example"},
		testsupport.Logger())
	if err != nil {
		t.Fatal(err)
	}
	a.online.Set(keyed)
	if got := dashboard(first); got != "https://dashboard.stripe.com/test/events/evt_1QdXr2Ke8bT4Lw2e" {
		t.Fatalf("the panel links to %q", got)
	}
	if got := dashboard(other); got != "" {
		t.Fatalf("the stand-in's event links to %q", got)
	}
}

// Whoever may see Activity and Emails sees payment events; only those who
// may send emails again replay one or mark it handled; and nobody signed out
// sees any.
func TestWhoSeesPaymentEvents(t *testing.T) {
	a := standIn(t)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	e := a.keepEvent(models.PaymentEvent{
		Provider: devpay.Name, EventID: "evt_dev_1", EventType: "payment_intent.succeeded", Kind: "payment",
		Status: models.EventProcessed, ReceivedAt: time.Now().UTC(),
	})
	one := eventsPath + "/" + e.EventID
	list := request{method: http.MethodGet, path: eventsPath}
	failedOnes := request{method: http.MethodGet, path: eventsPath + "/failed"}
	open := request{method: http.MethodGet, path: one}
	replay := request{method: http.MethodPost, path: one + "/replays"}
	handle := request{method: http.MethodPut, path: one + "/handled"}

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer lists them", kim, list, http.StatusOK},
		{"a Viewer counts those that failed", kim, failedOnes, http.StatusOK},
		{"a Viewer opens one", kim, open, http.StatusOK},
		{"a Viewer replays one", kim, replay, http.StatusForbidden},
		{"a Viewer marks one handled", kim, handle, http.StatusForbidden},
		{"Staff list them", lee, list, http.StatusForbidden},
		{"Staff count those that failed", lee, failedOnes, http.StatusForbidden},
		{"Staff open one", lee, open, http.StatusForbidden},
		{"Staff replay one", lee, replay, http.StatusForbidden},
		// Billing may, and are refused by the event, which did not fail.
		{"Billing replay one", pat, replay, http.StatusConflict},
		{"Billing mark one handled", pat, handle, http.StatusConflict},
		{"nobody lists them", nil, list, http.StatusUnauthorized},
		{"nobody replays one", nil, replay, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// A database that fails while Payment events reads, replays or marks an
// event is a 500 that says nothing of why, and a replay or a mark it stopped
// as it wrote changes nothing.
func TestPaymentEventsWhenTheDatabaseFails(t *testing.T) {
	reads := func(after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: "payment_events", After: after}
	}
	one := eventsPath + "/evt_dev_1"
	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"listing them", request{method: http.MethodGet, path: eventsPath}, reads(0)},
		// The list is a count and a page; each tab's count follows.
		{"counting each tab", request{method: http.MethodGet, path: eventsPath}, reads(2)},
		// Three counts later, the stand-in's own.
		{"saying how the stand-in's come", request{method: http.MethodGet, path: eventsPath}, reads(5)},
		{"counting those that failed", request{method: http.MethodGet, path: eventsPath + "/failed"}, reads(0)},
		{"opening one", request{method: http.MethodGet, path: one}, reads(0)},
		{"finding one to replay", request{method: http.MethodPost, path: one + "/replays"}, reads(0)},
		{"holding one for its replay", request{method: http.MethodPost, path: one + "/replays"},
			testsupport.Fault{Op: testsupport.Update, Table: "payment_events"}},
		{"finding one to mark handled", request{method: http.MethodPut, path: one + "/handled"}, reads(0)},
		{"marking one handled", request{method: http.MethodPut, path: one + "/handled"},
			testsupport.Fault{Op: testsupport.Update, Table: "payment_events"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := standIn(t)
			a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			sam := a.signIn("sortiz", samPassword, computerUA)
			e := a.keepEvent(models.PaymentEvent{
				Provider: devpay.Name, EventID: "evt_dev_1", EventType: "payment_intent.succeeded", Kind: "payment",
				Status: models.EventPending, ReceivedAt: time.Now().UTC().Add(-time.Hour),
			})
			a.ranOutOfTries(e, "The payment provider could not be reached.")
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
			// A failed read leaves the reads failing, and nothing to undo.
			if tt.fault.Op == testsupport.Query {
				return
			}
			if n := a.rows(&models.PaymentEvent{}, "status = ? AND attempts = 3 AND replayed_at IS NULL "+
				"AND handled_at IS NULL", models.EventFailed); n != 1 {
				t.Fatal("the event changed")
			}
		})
	}
}
