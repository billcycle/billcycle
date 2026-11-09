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
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// subscribe adds a subscription of c's called name, in status, and returns
// it.
func (w *world) subscribe(t *testing.T, c models.Customer, name, status string) models.Subscription {
	t.Helper()
	next := "2027-01-01"
	sub := models.Subscription{
		CustomerID: c.ID, Name: name, Status: status, Currency: c.Currency, EveryCount: 1,
		EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: "2026-12-01", NextRunOn: &next, TermsDays: 30,
		SendItself: true, Amount: 95000, Monthly: 95000, CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if status == models.SubscriptionEnded {
		sub.NextRunOn = nil
	}
	if err := w.db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	return sub
}

// charging are the names of c's subscriptions that charge themselves, in
// the order they were made.
func (w *world) charging(t *testing.T, c models.Customer) []string {
	t.Helper()
	var subs []models.Subscription
	if err := w.db.Where("customer_id = ? AND charge_itself = ?", c.ID, true).Order("id").Find(&subs).Error; err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, s := range subs {
		out = append(out, s.Name)
	}
	return out
}

// Turning autopay on charges each of the customer's subscriptions that has
// not ended, as the words they agree to say; moving it, changing its day,
// pausing it and choosing a method again after leave each as it was, so that
// one staff took off autopay stays off; turning it off charges none.
func TestAutopayPaysEachSubscription(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	mc := w.save(t, svc, harbor, models.MethodCard, devpay.Token("5555555555554444", 8, 2029))
	harbor = w.customerNow(t, harbor)
	care := w.subscribe(t, harbor, "Website care", models.SubscriptionActive)
	w.subscribe(t, harbor, "Backups", models.SubscriptionScheduled)
	w.subscribe(t, harbor, "Hosting", models.SubscriptionPaused)
	w.subscribe(t, harbor, "Old hosting", models.SubscriptionEnded)
	turnOn := func(m models.PaymentMethod, name, day, when string) {
		t.Helper()
		in := payments.AutopayChoice{ChargeOn: day, Words: agreeTo(name, when, agreeFee)}
		if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), w.customerNow(t, harbor), m.ID, in); err != nil {
			t.Fatal(err)
		}
	}
	want := func(step string, names ...string) {
		t.Helper()
		if got := w.charging(t, harbor); strings.Join(got, ", ") != strings.Join(names, ", ") {
			t.Fatalf("%s, autopay charges %q, want %q", step, got, names)
		}
	}

	want("before")
	turnOn(visa, "Visa ••4242", models.ChargeOnIssued, "on the day it is issued")
	want("turned on", "Website care", "Backups", "Hosting")

	// Staff take one off autopay, as the subscription editor does.
	if err := w.db.Model(&care).UpdateColumn("charge_itself", false).Error; err != nil {
		t.Fatal(err)
	}
	turnOn(mc, "Mastercard ••4444", models.ChargeOnIssued, "on the day it is issued")
	want("moved", "Backups", "Hosting")
	turnOn(mc, "Mastercard ••4444", models.ChargeOnDue, "on its due date")
	want("its day changed", "Backups", "Hosting")

	// Replaced without autopay, its method is gone, and autopay waits.
	amex, err := svc.SaveMethod(t.Context(), audit.Contact(harbor), w.customerNow(t, harbor), payments.MethodChoice{
		Method: models.MethodCard, Token: devpay.Token("378282246310005", 9, 2030), Replaces: mc.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := w.customerNow(t, harbor).Autopay; got != models.AutopayPaused {
		t.Fatalf("replaced, autopay is %q", got)
	}
	want("paused", "Backups", "Hosting")
	turnOn(*amex, "American Express ••0005", models.ChargeOnDue, "on its due date")
	want("on again with another method", "Backups", "Hosting")

	if _, err := svc.TurnOffAutopay(t.Context(), sam, w.customerNow(t, harbor)); err != nil {
		t.Fatal(err)
	}
	want("turned off")
	turnOn(visa, "Visa ••4242", models.ChargeOnIssued, "on the day it is issued")
	want("on again", "Website care", "Backups", "Hosting")

	// None of them was edited: each keeps the time it was last changed.
	var subs []models.Subscription
	if err := w.db.Order("id").Find(&subs).Error; err != nil {
		t.Fatal(err)
	}
	for _, sub := range subs {
		if !sub.UpdatedAt.Equal(now) {
			t.Errorf("%s was changed at %v", sub.Name, sub.UpdatedAt)
		}
	}
}

// Staff see a customer's autopay by their slug, as the portal has it, and
// may turn it off: the agreement ends, the trail names who turned it off,
// none of their subscriptions charges itself, and nobody is emailed. A slug
// that names nobody is not found.
func TestStaffTurnAutopayOff(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)
	w.subscribe(t, harbor, "Website care", models.SubscriptionActive)
	in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
		Words: agreeTo("Visa ••4242", "on the day it is issued", agreeFee)}
	if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in); err != nil {
		t.Fatal(err)
	}
	mailed := len(w.outbox(t))

	a, err := svc.AutopayFor(t.Context(), " "+harbor.Slug+" ")
	if err != nil {
		t.Fatal(err)
	}
	if a.Customer.ID != harbor.ID || a.Status != models.AutopayOn || a.Method == nil || a.Method.ID != visa.ID ||
		a.Agreement == nil || a.Agreement.How != models.AgreedInPortal {
		t.Fatalf("staff see %+v", a)
	}

	w.clock = now.Add(time.Hour)
	a, err = svc.TurnOffAutopayFor(t.Context(), sam, harbor.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if a.Customer.Autopay != models.AutopayOff || a.Status != models.AutopayOff || a.Method != nil ||
		a.Agreement != nil {
		t.Fatalf("turned off, staff see %+v", a)
	}
	if kept := w.agreementsOf(t, harbor); len(kept) != 1 || kept[0].EndedBy != "Sam Ortiz" {
		t.Fatalf("the agreement is %+v", kept)
	}
	if trail := w.trailOf(t, payments.ActionAutopayOff); len(trail) != 1 || trail[0].ActorKind != models.ActorStaff ||
		trail[0].ActorName != "Sam Ortiz" {
		t.Fatalf("the trail has %+v", trail)
	}
	if got := w.charging(t, harbor); len(got) != 0 {
		t.Errorf("turned off, autopay still charges %q", got)
	}
	if len(w.outbox(t)) != mailed {
		t.Error("staff turning autopay off emailed somebody")
	}

	for name, step := range map[string]func() error{
		"seen": func() error {
			_, err := svc.AutopayFor(t.Context(), "nobody")
			return err
		},
		"turned off": func() error {
			_, err := svc.TurnOffAutopayFor(t.Context(), sam, "nobody")
			return err
		},
	} {
		if e, ok := apierr.As(step()); !ok || e.Status != http.StatusNotFound {
			t.Errorf("nobody's autopay %s: %v", name, e)
		}
	}
}

// Staff may take off the card autopay charges, which the customer may not:
// it goes, and autopay waits for the customer to choose another, its
// agreement ended under the staff member's name, with the subscriptions it
// charged still on it for when they do.
func TestStaffRemoveTheMethodAutopayCharges(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)
	w.subscribe(t, harbor, "Website care", models.SubscriptionActive)
	in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
		Words: agreeTo("Visa ••4242", "on the day it is issued", agreeFee)}
	if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in); err != nil {
		t.Fatal(err)
	}

	if err := svc.RemoveMethod(t.Context(), sam, harbor, visa.ID); err != nil {
		t.Fatal(err)
	}
	a, err := svc.AutopayFor(t.Context(), harbor.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != models.AutopayPaused || a.Method != nil || a.Agreement != nil {
		t.Fatalf("its method removed by staff, autopay is %+v", a)
	}
	if kept := w.agreementsOf(t, harbor); len(kept) != 1 || kept[0].EndedBy != "Sam Ortiz" {
		t.Fatalf("the agreement is %+v", kept)
	}
	if trail := w.trailOf(t, payments.ActionAutopayPaused); len(trail) != 1 || trail[0].ActorName != "Sam Ortiz" {
		t.Fatalf("the trail has %+v", trail)
	}
	if got := w.charging(t, harbor); len(got) != 1 || got[0] != "Website care" {
		t.Errorf("paused, autopay is set to charge %q", got)
	}
}

// The portal and staff see why autopay is paused, as the latest pause has
// it: the invoice whose last try was declined, when that paused it, and
// nothing when the method it charged went, nor while it is on or off. The
// declined card taken off after does not change why it waits; chosen again
// and then gone, it waits for its method. An entry that says nothing
// readable says no decline, and a trail that cannot be read is a failure.
func TestWhyAutopayWaits(t *testing.T) {
	tests := []struct {
		name   string
		steps  []string
		status string
		gaveUp string
	}{
		{"on", nil, models.AutopayOn, ""},
		{"paused by its last try's decline", []string{"declined"}, models.AutopayPaused, "INV-2026-0434"},
		{"paused as its card was removed", []string{"removed"}, models.AutopayPaused, ""},
		{"paused by a decline, then its card removed", []string{"declined", "removed"}, models.AutopayPaused,
			"INV-2026-0434"},
		{"on again after a decline, then its card removed", []string{"declined", "chosen", "removed"},
			models.AutopayPaused, ""},
		{"turned off after a decline", []string{"declined", "off"}, models.AutopayOff, ""},
		{"paused, saying nothing readable", []string{"declined", "garbled"}, models.AutopayPaused, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, harbor, declined, _ := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
			w.rules.v.Autopay.RetryDays = ""
			charged := declined
			for _, step := range tt.steps {
				c := w.customerNow(t, harbor)
				var err error
				switch step {
				case "declined":
					w.clock = at(t, "2026-12-08")
					pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
				case "removed":
					err = svc.RemoveMethod(t.Context(), sam, c, charged.ID)
				case "chosen":
					charged = w.save(t, svc, harbor, models.MethodCard, card(cardPays))
					words := autopayOf(t, svc, c).Words[strconv.FormatUint(charged.ID, 10)][models.ChargeOnIssued]
					_, err = svc.TurnOnAutopay(t.Context(), audit.Contact(c), c, charged.ID,
						payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: words})
				case "off":
					_, err = svc.TurnOffAutopay(t.Context(), sam, c)
				case "garbled":
					err = w.db.Model(&models.Activity{}).Where("action = ?", payments.ActionAutopayPaused).
						Update("details", "not what pausing writes").Error
				}
				if err != nil {
					t.Fatalf("%s: %v", step, err)
				}
			}

			a, err := svc.AutopayFor(t.Context(), harbor.Slug)
			if err != nil {
				t.Fatal(err)
			}
			if a.Status != tt.status || a.GaveUp != tt.gaveUp {
				t.Errorf("staff see autopay %s, given up at %q, want %s at %q", a.Status, a.GaveUp, tt.status,
					tt.gaveUp)
			}
			if p := autopayOf(t, svc, w.customerNow(t, harbor)); p.Status != tt.status || p.GaveUp != tt.gaveUp {
				t.Errorf("the portal sees autopay %s, given up at %q, want %s at %q", p.Status, p.GaveUp, tt.status,
					tt.gaveUp)
			}
		})
	}

	t.Run("failing", func(t *testing.T) {
		w := newWorld(t)
		svc, harbor, _, _ := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
		w.rules.v.Autopay.RetryDays = ""
		w.clock = at(t, "2026-12-08")
		pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
		c := w.customerNow(t, harbor)
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "activity"})
		_, staff := svc.AutopayFor(t.Context(), harbor.Slug)
		_, portal := svc.AutopayOf(t.Context(), c)
		for _, err := range []error{staff, portal} {
			if !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), fmt.Sprintf("why customer %d's autopay is paused", harbor.ID)) {
				t.Fatalf("got %v, want the failure", err)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
		}
	})
}

// The next charge is the soonest invoice autopay pays, by the day it charges
// each, with the card fee a card adds and none for a bank account, nor for a
// customer whose fees are waived; there is none while autopay is off or waits
// for a method, nor with nothing due.
func TestNextCharge(t *testing.T) {
	w := newWorld(t)
	svc := paying(t, w, stand())
	card := &models.PaymentMethod{Kind: models.MethodCard}
	bank := &models.PaymentMethod{Kind: models.MethodBankAccount}
	care := payments.AutopayDue{Subscription: 1, RunOn: "2027-01-01", DueOn: "2027-01-31", Total: 95000, Currency: "USD"}
	hosting := payments.AutopayDue{Subscription: 2, RunOn: "2026-12-20", DueOn: "2027-02-03", Total: 4500, Currency: "USD"}
	twin := payments.AutopayDue{Subscription: 3, RunOn: "2026-12-20", DueOn: "2027-01-19", Total: 100, Currency: "USD"}
	on := func(m *models.PaymentMethod, day string) *payments.Autopay {
		return &payments.Autopay{Status: models.AutopayOn, Method: m, ChargeOn: day}
	}
	paysFees, waived := models.Customer{}, models.Customer{FeesOff: true}
	tests := []struct {
		name string
		c    models.Customer
		a    *payments.Autopay
		dues []payments.AutopayDue
		want *payments.AutopayCharge
	}{
		{"no autopay", paysFees, nil, []payments.AutopayDue{care}, nil},
		{"off", paysFees, &payments.Autopay{Status: models.AutopayOff}, []payments.AutopayDue{care}, nil},
		{"paused", paysFees, &payments.Autopay{Status: models.AutopayPaused}, []payments.AutopayDue{care}, nil},
		{"on with nothing due", paysFees, on(card, models.ChargeOnIssued), nil, nil},
		{"the soonest issued, by card", paysFees, on(card, models.ChargeOnIssued), []payments.AutopayDue{care, hosting},
			&payments.AutopayCharge{AutopayDue: hosting, On: "2026-12-20", Fee: 165}},
		{"the soonest due, by card", paysFees, on(card, models.ChargeOnDue), []payments.AutopayDue{care, hosting},
			&payments.AutopayCharge{AutopayDue: care, On: "2027-01-31", Fee: 2880}},
		{"by card, fees waived", waived, on(card, models.ChargeOnDue), []payments.AutopayDue{care, hosting},
			&payments.AutopayCharge{AutopayDue: care, On: "2027-01-31"}},
		{"by bank account", paysFees, on(bank, models.ChargeOnIssued), []payments.AutopayDue{care},
			&payments.AutopayCharge{AutopayDue: care, On: "2027-01-01"}},
		{"two on the same day", paysFees, on(bank, models.ChargeOnIssued), []payments.AutopayDue{hosting, twin},
			&payments.AutopayCharge{AutopayDue: hosting, On: "2026-12-20"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.NextCharge(tt.c, tt.a, tt.dues)
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Errorf("NextCharge() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Turning autopay on charges the subscriptions in the transaction that turns
// it on, and turning it off charges none in the one that turns it off: a
// failure of that statement leaves autopay as it was.
func TestChargingSubscriptionsThatFails(t *testing.T) {
	tests := []struct {
		name string
		on   bool
	}{
		{"turning on", true},
		{"turning off", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			svc := paying(t, w, stand())
			visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
			harbor = w.customerNow(t, harbor)
			w.subscribe(t, harbor, "Website care", models.SubscriptionActive)
			in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
				Words: agreeTo("Visa ••4242", "on the day it is issued", agreeFee)}
			if !tt.on {
				if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in); err != nil {
					t.Fatal(err)
				}
			}
			before := w.customerNow(t, harbor)
			charging := w.charging(t, harbor)

			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "subscriptions"})
			var err error
			if tt.on {
				_, err = svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in)
			} else {
				_, err = svc.TurnOffAutopay(t.Context(), sam, harbor)
			}
			if !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), fmt.Sprintf("charge customer %d's subscriptions by autopay", harbor.ID)) {
				t.Fatalf("got %v, want the failure", err)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
			after := w.customerNow(t, harbor)
			if after.Autopay != before.Autopay ||
				strings.Join(w.charging(t, harbor), ",") != strings.Join(charging, ",") {
				t.Error("a failed statement left autopay changed")
			}
		})
	}
}

// Reading a customer's autopay for staff, or turning it off, failed, is an
// error that says what was being done, and leaves their autopay on.
func TestStaffAutopayThatFails(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		off   bool
		says  string
	}{
		// %d is the customer's ID, as the database gave it.
		{"seeing it", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, false, "read customer %d"},
		{"turning it off", testsupport.Fault{Op: testsupport.Update, Table: "subscriptions"}, true,
			"charge customer %d's subscriptions by autopay"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			svc := paying(t, w, stand())
			visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
			harbor = w.customerNow(t, harbor)
			in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
				Words: agreeTo("Visa ••4242", "on the day it is issued", agreeFee)}
			if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in); err != nil {
				t.Fatal(err)
			}

			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				var err error
				if tt.off {
					_, err = svc.TurnOffAutopayFor(t.Context(), sam, harbor.Slug)
				} else {
					_, err = svc.AutopayFor(t.Context(), harbor.Slug)
				}
				if says := fmt.Sprintf(tt.says, harbor.ID); !errors.Is(err, testsupport.ErrInjected) ||
					!strings.Contains(err.Error(), says) {
					t.Fatalf("got %v, want the failure, saying %q", err, says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.customerNow(t, harbor); after.Autopay != models.AutopayOn {
				t.Errorf("a failure left autopay %s", after.Autopay)
			}
		})
	}
}

// tried is a try at paying of a test's, as it was left: when it was made,
// what came of it and what the provider said of a decline; whether it is a
// bank payment that became a payment as it started to clear; whether
// autopay made it, and whether it is another customer's.
type tried struct {
	at       time.Time
	status   string
	code     string
	clearing bool
	autopay  bool
	other    bool
}

// Staff see how many charges autopay made at a customer's invoices this
// year, where the business is, and how many of them failed: its tries that
// have had their outcome, gone through, a bank payment clearing, or
// declined, and of them those that moved no money, declined by the bank or
// by the payment provider. A try given up unanswered is one of them only once
// it turns out to have gone through. One waiting for its answer, a card the
// provider is still working on among them, one the customer or staff made,
// another customer's, and one made before the year began where the business
// is, are none of them. They are said while autopay is off, as it is here.
func TestAutopayThisYear(t *testing.T) {
	// The business is in New York, whose year begins five hours after
	// UTC's in winter.
	newYear := time.Date(2026, time.January, 1, 5, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		clock time.Time
		tries []tried
		want  payments.AutopayYear
	}{
		{name: "none", want: payments.AutopayYear{}},
		{name: "each that counted", tries: []tried{
			{at: now, status: models.TrySucceeded, autopay: true},
			{at: now, status: models.TryProcessing, clearing: true, autopay: true},
			{at: now, status: models.TryFailed, code: "card_declined", autopay: true},
			{at: now, status: models.TryCanceled, code: "canceled", autopay: true},
		}, want: payments.AutopayYear{Charges: 4, Failed: 2}},
		{name: "one given up that went through after all", tries: []tried{
			{at: now, status: models.TrySucceeded, code: "unanswered", autopay: true},
			{at: now, status: models.TrySucceeded, autopay: true},
		}, want: payments.AutopayYear{Charges: 2}},
		{name: "all through the year", tries: []tried{
			{at: newYear, status: models.TrySucceeded, autopay: true},
			{at: newYear.AddDate(0, 6, 0), status: models.TryFailed, code: "insufficient_funds", autopay: true},
			{at: newYear.AddDate(0, 6, 3), status: models.TrySucceeded, autopay: true},
		}, want: payments.AutopayYear{Charges: 3, Failed: 1}},
		{name: "none that counted", tries: []tried{
			{at: now, status: models.TryCanceled, code: "unanswered", autopay: true},
			{at: now, status: models.TryStarted, autopay: true},
			{at: now, status: models.TryProcessing, autopay: true},
			{at: now, status: models.TrySucceeded},
			{at: now, status: models.TryFailed, code: "card_declined"},
			{at: now, status: models.TrySucceeded, autopay: true, other: true},
			{at: newYear.Add(-time.Second), status: models.TryFailed, code: "card_declined", autopay: true},
		}, want: payments.AutopayYear{}},
		// Late on New Year's Eve in New York it is the new year in UTC, and
		// the year that ends is the business's still.
		{name: "late on New Year's Eve", clock: newYear.AddDate(1, 0, -1).Add(23 * time.Hour), tries: []tried{
			{at: newYear.AddDate(0, 5, 0), status: models.TrySucceeded, autopay: true},
			{at: newYear.AddDate(1, 0, 0).Add(-time.Hour), status: models.TryFailed, code: "expired_card",
				autopay: true},
		}, want: payments.AutopayYear{Charges: 2, Failed: 1}},
		{name: "early on New Year's Day", clock: newYear.Add(30 * time.Minute), tries: []tried{
			{at: newYear.Add(-time.Minute), status: models.TrySucceeded, autopay: true},
			{at: newYear.Add(10 * time.Minute), status: models.TrySucceeded, autopay: true},
		}, want: payments.AutopayYear{Charges: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor := w.customer(t, "Harbor Pine Dental", "USD")
			kestrel := w.customer(t, "Kestrel Law", "USD")
			for i, x := range tt.tries {
				whose := harbor
				if x.other {
					whose = kestrel
				}
				try := models.PaymentTry{
					Reference: fmt.Sprintf("try-%d", i), CustomerID: whose.ID, Status: x.status,
					Method: models.MethodCard, Amount: 95000, Currency: "USD", Provider: "stripe",
					FailureCode: x.code, CreatedAt: x.at, UpdatedAt: x.at, Autopay: x.autopay,
				}
				if x.autopay {
					try.Attempt = 1
				}
				if x.clearing {
					made := uint64(900 + i)
					try.Method, try.PaymentID = models.MethodBankAccount, &made
				}
				if err := w.db.Create(&try).Error; err != nil {
					t.Fatal(err)
				}
			}
			if !tt.clock.IsZero() {
				w.clock = tt.clock
			}

			a, err := w.svc.AutopayFor(t.Context(), harbor.Slug)
			if err != nil {
				t.Fatal(err)
			}
			if a.Status != models.AutopayOff || a.ThisYear != tt.want {
				t.Errorf("autopay %s, this year %+v, want off, %+v", a.Status, a.ThisYear, tt.want)
			}
		})
	}

	t.Run("failing", func(t *testing.T) {
		w := newWorld(t)
		harbor := w.customer(t, "Harbor Pine Dental", "USD")
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "payment_tries"})
		_, err := w.svc.AutopayFor(t.Context(), harbor.Slug)
		says := fmt.Sprintf("count customer %d's autopay charges this year", harbor.ID)
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), says) {
			t.Fatalf("got %v, want the failure, saying %q", err, says)
		}
		if _, ok := apierr.As(err); ok {
			t.Errorf("the failure %v reads as the client's fault", err)
		}
	})
}
