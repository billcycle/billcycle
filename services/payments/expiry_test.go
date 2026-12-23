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
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// onAutopay has c's autopay on, charging m, and the subscriptions named
// charge themselves.
func (w *world) onAutopay(t *testing.T, c models.Customer, m models.PaymentMethod, subscriptions ...string) {
	t.Helper()
	if err := w.db.Model(&c).Updates(map[string]any{"autopay": models.AutopayOn, "autopay_method_id": m.ID}).
		Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range subscriptions {
		status := models.SubscriptionActive
		if strings.HasPrefix(name, "Old ") {
			status = models.SubscriptionEnded
		}
		sub := w.subscribe(t, c, name, status)
		if err := w.db.Model(&sub).Update("charge_itself", true).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// reminded are the reminders that a card is about to run out in the outbox,
// the first first, as a test reads them: to whom, for which card, the month
// it ends, and what autopay pays with it.
func (w *world) reminded(t *testing.T) []string {
	t.Helper()
	out := []string{}
	for _, m := range w.outbox(t) {
		if m.Template != "card_expiring" {
			continue
		}
		said := m.ToAddress + ": " + m.Params["method"].(string) + ", " + m.Params["ends"].(string)
		if m.Params["autopay"] == true {
			names := []string{}
			for _, name := range m.Params["pays"].([]any) {
				names = append(names, name.(string))
			}
			said += ", autopay pays " + strings.Join(names, " + ")
		}
		if m.Params["link"] != methodsPage {
			said += ", linking to " + m.Params["link"].(string)
		}
		out = append(out, said)
	}
	return out
}

// remindEntries are how many of Activity's entries say a customer was
// reminded of a card about to run out.
func (w *world) remindEntries(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.Activity{}).Where("action = ?", payments.ActionExpiryReminded).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// remindedFor is the month each card was last reminded of, by its last four
// digits.
func (w *world) remindedFor(t *testing.T) map[string]string {
	t.Helper()
	var ms []models.PaymentMethod
	if err := w.db.Find(&ms).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range ms {
		out[m.Last4] = m.RemindedFor
	}
	return out
}

// Each customer with a saved card that ends within the days Settings ›
// Autopay & retries sets is emailed once to ask for the new one, saying what
// autopay pays with it while autopay charges it; Activity says BillCycle
// reminded them. A card that ends later, a bank account and an archived
// customer's card are left alone. The run counts the cards that end this
// month. Run again, nobody is reminded twice; a card given a new expiry is
// reminded of that once it nears.
func TestRemindingCustomersOfCardsAboutToExpire(t *testing.T) {
	w := newWorld(t)
	w.rules.v.Autopay.ExpiryReminder = 30
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	juniper := w.customer(t, "Juniper Ridge", "USD")
	copper := w.customer(t, "Copperline Logistics", "USD")
	granite := w.customer(t, "Granite Peak", "USD")
	atlas := w.customer(t, "Atlas Fabrication", "USD")
	gone := w.customer(t, "Gone Fishing", "USD")
	if err := w.db.Model(&gone).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	visa := w.saved(t, harbor, devpay.Name, models.MethodCard, "visa", 12, 2026)         // 4242
	w.saved(t, harbor, devpay.Name, models.MethodBankAccount, "", 0, 0)                  // 4243
	juniperVisa := w.saved(t, juniper, devpay.Name, models.MethodCard, "visa", 12, 2026) // 4244
	w.saved(t, juniper, devpay.Name, models.MethodCard, "mastercard", 12, 2026)          // 4245
	copperVisa := w.saved(t, copper, devpay.Name, models.MethodCard, "visa", 12, 2026)   // 4246
	mc := w.saved(t, granite, devpay.Name, models.MethodCard, "mastercard", 12, 2026)    // 4247
	w.saved(t, atlas, devpay.Name, models.MethodCard, "visa", 1, 2027)                   // 4248
	w.saved(t, gone, devpay.Name, models.MethodCard, "visa", 12, 2026)                   // 4249
	// Harbor's autopay pays three subscriptions with its card, and none that
	// has ended; Juniper's one, with the first of its cards; Copperline's
	// none just now.
	w.onAutopay(t, harbor, visa, "Website care", "Hosting", "Backups", "Old hosting")
	w.onAutopay(t, juniper, juniperVisa, "Website hosting")
	w.onAutopay(t, copper, copperVisa)
	svc := w.rebuilt(stand())

	ending, err := svc.RemindExpiring(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if ending != 5 {
		t.Errorf("%d cards end this month, want 5", ending)
	}
	want := []string{
		"copperline-logistics@example.com: Visa ••4246, December 2026, autopay pays ",
		"granite-peak@example.com: Mastercard ••4247, December 2026",
		"harbor-pine-dental@example.com: Visa ••4242, December 2026, autopay pays Website care + Hosting + Backups",
		"juniper-ridge@example.com: Visa ••4244, December 2026, autopay pays Website hosting",
		"juniper-ridge@example.com: Mastercard ••4245, December 2026",
	}
	if got := w.reminded(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("reminded:\n%q\nwant\n%q", got, want)
	}
	if got := w.remindedFor(t); got["4242"] != "2026-12" || got["4247"] != "2026-12" || got["4243"] != "" ||
		got["4248"] != "" || got["4249"] != "" {
		t.Errorf("reminded for %v", got)
	}
	var entries []models.Activity
	if err := w.db.Where("action = ?", payments.ActionExpiryReminded).Order("id").Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 || entries[1].ActorKind != models.ActorSystem || entries[1].ActorName != "BillCycle" ||
		entries[1].CustomerID == nil || *entries[1].CustomerID != granite.ID ||
		entries[1].Details != `{"bank":"","card":"mastercard","contact":"Granite Peak","ends_on":"2026-12-31",`+
			`"last4":"4247","method":"card","to":"granite-peak@example.com"}` {
		t.Fatalf("the trail: %+v", entries)
	}

	// The next day, nobody is reminded again.
	w.clock = w.clock.Add(24 * time.Hour)
	if ending, err := svc.RemindExpiring(t.Context()); err != nil || ending != 5 || len(w.reminded(t)) != 5 {
		t.Fatalf("again: %d ending, %d reminders, %v", ending, len(w.reminded(t)), err)
	}

	// Granite's card network gives its card a new expiry in January, which
	// it is reminded of within 30 days of the end of January, as Atlas is of
	// its own; December's cards have run out by then.
	if err := w.db.Model(&mc).Updates(map[string]any{"exp_month": 1, "exp_year": 2027}).Error; err != nil {
		t.Fatal(err)
	}
	w.clock = time.Date(2027, 1, 5, 15, 0, 0, 0, time.UTC)
	ending, err = svc.RemindExpiring(t.Context())
	if err != nil || ending != 2 {
		t.Fatalf("in January: %d ending, %v", ending, err)
	}
	if got := w.reminded(t)[5:]; !reflect.DeepEqual(got, []string{
		"atlas-fabrication@example.com: Visa ••4248, January 2027",
		"granite-peak@example.com: Mastercard ••4247, January 2027",
	}) {
		t.Fatalf("reminded in January: %q", got)
	}
}

// How long before a card runs out its customer is reminded is Settings'
// choice, counted to the last day of the month printed on it; off, nobody
// is, though the cards that end this month are counted all the same.
func TestHowLongBeforeACardRunsOutItIsReminded(t *testing.T) {
	tests := []struct {
		name     string
		days     int
		clock    time.Time
		reminded []string
	}{
		{"never, with the reminder off", 0, now, nil},
		{"not 23 days before, with 14", 14, now, nil},
		{"14 days before the end of its month", 14, time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC),
			[]string{"Visa ••4242"}},
		{"30 days before", 30, now, []string{"Visa ••4242"}},
		{"60 days before, the next month's card too", 60, now, []string{"Visa ••4242", "Visa ••4243"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.Autopay.ExpiryReminder = tt.days
			w.clock = tt.clock
			c := w.customer(t, "Granite Peak", "USD")
			w.saved(t, c, devpay.Name, models.MethodCard, "visa", 12, 2026)
			w.saved(t, c, devpay.Name, models.MethodCard, "visa", 1, 2027)
			ending, err := w.rebuilt(stand()).RemindExpiring(t.Context())
			if err != nil || ending != 1 {
				t.Fatalf("%d ending this month, %v", ending, err)
			}
			var cards []string
			for _, m := range w.outbox(t) {
				cards = append(cards, m.Params["method"].(string))
			}
			if !reflect.DeepEqual(cards, tt.reminded) {
				t.Fatalf("reminded of %q, want %q", cards, tt.reminded)
			}
		})
	}
}

// Without the payment provider, nothing is saved with it to run out; without
// the outbox or the page to replace a card on, a card is marked reminded and
// Activity says so, with nothing to send, or an email with no link.
func TestRemindingWithoutWhatItUses(t *testing.T) {
	w := newWorld(t)
	w.rules.v.Autopay.ExpiryReminder = 30
	c := w.customer(t, "Granite Peak", "USD")
	w.saved(t, c, devpay.Name, models.MethodCard, "visa", 12, 2026)
	if ending, err := w.svc.RemindExpiring(t.Context()); err != nil || ending != 0 || len(w.outbox(t)) != 0 {
		t.Fatalf("with no provider: %d ending, %v", ending, err)
	}
	unlinked := payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: stand(), Now: func() time.Time { return w.clock },
	}, testsupport.Logger())
	if _, err := unlinked.RemindExpiring(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := w.reminded(t); !reflect.DeepEqual(got, []string{
		"granite-peak@example.com: Visa ••4242, December 2026, linking to ",
	}) {
		t.Fatalf("with no page: %q", got)
	}

	w.saved(t, c, devpay.Name, models.MethodCard, "visa", 12, 2026)
	silent := payments.New(w.db, w.rules, w.counts, payments.Receipts{Documents: w.paper}, payments.Options{
		Cards: stand(), Now: func() time.Time { return w.clock },
	}, testsupport.Logger())
	if _, err := silent.RemindExpiring(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := w.remindedFor(t); got["4243"] != "2026-12" || len(w.outbox(t)) != 1 {
		t.Fatalf("with no outbox: %v, %d emails", got, len(w.outbox(t)))
	}
	if n := w.remindEntries(t); n != 2 {
		t.Fatalf("%d entries", n)
	}
}

// A reminder that cannot be made leaves the card to be reminded the next
// day, with no email and no entry, and stops no other card's; the run says
// the trouble it met.
func TestARemindThatFails(t *testing.T) {
	for _, f := range []testsupport.Fault{
		{Op: testsupport.Query, Table: "payment_methods"},
		{Op: testsupport.Query, Table: "customers"},
		{Op: testsupport.Update, Table: "payment_methods"},
		{Op: testsupport.Query, Table: "subscriptions"},
		{Op: testsupport.Create, Table: "emails"},
		{Op: testsupport.Create, Table: "activity"},
	} {
		t.Run(string(f.Op)+" "+f.Table, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.Autopay.ExpiryReminder = 30
			c := w.customer(t, "Harbor Pine Dental", "USD")
			visa := w.saved(t, c, devpay.Name, models.MethodCard, "visa", 12, 2026)
			w.onAutopay(t, c, visa, "Website care")
			svc := w.rebuilt(stand())
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, f)
				if _, err := svc.RemindExpiring(t.Context()); !errors.Is(err, testsupport.ErrInjected) {
					t.Fatalf("got %v", err)
				}
			})
			if got := w.remindedFor(t); got["4242"] != "" || len(w.outbox(t)) != 0 ||
				w.remindEntries(t) != 0 {
				t.Fatalf("left %v and %d emails", got, len(w.outbox(t)))
			}
			if _, err := svc.RemindExpiring(t.Context()); err != nil || len(w.reminded(t)) != 1 {
				t.Fatalf("the next day: %v, %q", err, w.reminded(t))
			}
		})
	}
}

// The worker reminds once a day from its time where the business is, 9:00
// until another is set: not before, not again once this server or another
// has, and again after a run that met trouble. Each run is recorded with the
// cards that end this month, and trouble with what it was.
func TestTheCardExpiryWorker(t *testing.T) {
	w := newWorld(t)
	w.rules.v.Autopay.ExpiryReminder = 30
	c := w.customer(t, "Granite Peak", "USD")
	w.saved(t, c, devpay.Name, models.MethodCard, "visa", 12, 2026)
	l := newLooks()
	svc := payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: stand(), MethodsPage: methodsPage, Now: func() time.Time { return w.clock }, Runs: l,
	}, testsupport.Logger())
	quiet := func(t *testing.T) {
		t.Helper()
		select {
		case got := <-l.ran:
			t.Fatalf("recorded %q", got)
		default:
		}
	}

	// 8:59 in New York: not yet, nor at noon with the time set to 18:30.
	w.clock, w.rules.v.Server.CardExpiryAt = time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC), "18:30"
	if got := svc.LookForExpiring(t.Context(), ""); got != "" || len(w.outbox(t)) != 0 {
		t.Fatalf("before 18:30: %q, %d emails", got, len(w.outbox(t)))
	}
	w.clock, w.rules.v.Server.CardExpiryAt = time.Date(2026, 12, 8, 13, 59, 0, 0, time.UTC), ""
	if got := svc.LookForExpiring(t.Context(), ""); got != "" || len(w.outbox(t)) != 0 {
		t.Fatalf("before 9:00: %q, %d emails", got, len(w.outbox(t)))
	}
	quiet(t)

	// 9:00: the day's reminders go.
	w.clock = time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)
	if got := svc.LookForExpiring(t.Context(), ""); got != "2026-12-08" || len(w.reminded(t)) != 1 {
		t.Fatalf("at 9:00: %q, %q", got, w.reminded(t))
	}
	l.next(t, "card_expiry: 2026-12-08, counted 1")
	if got := svc.LookForExpiring(t.Context(), "2026-12-08"); got != "2026-12-08" {
		t.Fatalf("known done: %q", got)
	}
	quiet(t)

	// Another server reminded at 9:05, so this one, started since, does not.
	ninePast := time.Date(2026, 12, 8, 14, 5, 0, 0, time.UTC)
	l.kept = map[string]models.JobRun{
		jobs.CardExpiry: {Name: jobs.CardExpiry, LastRunAt: ninePast, DoneThrough: "2026-12-08"},
	}
	if got := svc.LookForExpiring(t.Context(), ""); got != "2026-12-08" {
		t.Fatalf("done elsewhere: %q", got)
	}
	quiet(t)
	// One that met trouble is tried again.
	l.kept[jobs.CardExpiry] = models.JobRun{Name: jobs.CardExpiry, LastRunAt: ninePast, DoneThrough: "2026-12-07",
		FailingSince: &ninePast}
	if got := svc.LookForExpiring(t.Context(), ""); got != "2026-12-08" {
		t.Fatalf("after trouble: %q", got)
	}
	l.next(t, "card_expiry: 2026-12-08, counted 1")

	// Trouble reading the last run, or reminding, is recorded, and the next
	// look tries again.
	l.kept, l.lastErr = nil, errors.New("the database went away")
	if got := svc.LookForExpiring(t.Context(), ""); got != "" {
		t.Fatalf("with no last run: %q", got)
	}
	l.next(t, "card_expiry: failed: the database went away")
	l.lastErr = nil
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
		if got := svc.LookForExpiring(t.Context(), ""); got != "" {
			t.Fatalf("failing: %q", got)
		}
		select {
		case got := <-l.ran:
			if !strings.HasPrefix(got, "card_expiry: failed: list the saved cards that expire: ") {
				t.Fatalf("recorded %q", got)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("nothing recorded")
		}
	})

	// A look cut short as the server stops records nothing; a server that
	// keeps no runs reminds all the same.
	ctx, stop := context.WithCancel(t.Context())
	stop()
	l.lastErr = context.Canceled
	if got := svc.LookForExpiring(ctx, ""); got != "" {
		t.Fatalf("stopping: %q", got)
	}
	quiet(t)
	l.lastErr = nil
	if got := w.rebuilt(stand()).LookForExpiring(t.Context(), ""); got != "2026-12-08" {
		t.Fatalf("keeping no runs: %q", got)
	}

	// The worker itself takes its first look as it starts.
	run(t, svc.RunExpiry)
	l.next(t, "card_expiry: 2026-12-08, counted 1")
}

// A card another server reminded since this one read it is left as that
// server left it: one email, one entry.
func TestACardRemindedElsewhereMeanwhile(t *testing.T) {
	w := newWorld(t)
	w.rules.v.Autopay.ExpiryReminder = 30
	c := w.customer(t, "Granite Peak", "USD")
	w.saved(t, c, devpay.Name, models.MethodCard, "visa", 12, 2026)
	svc := w.rebuilt(stand())
	cards, err := svc.Expiring(t.Context(), 30)
	if err != nil || len(cards) != 1 {
		t.Fatalf("%d cards, %v", len(cards), err)
	}
	if _, err := svc.RemindExpiring(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemindExpiry(t.Context(), cards[0]); err != nil {
		t.Fatal(err)
	}
	if len(w.outbox(t)) != 1 || w.remindEntries(t) != 1 {
		t.Fatalf("%d emails, %d entries", len(w.outbox(t)), w.remindEntries(t))
	}
}
