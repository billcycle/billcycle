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
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
)

// Two networks cards come from.
const (
	somewhere = "203.0.113.7"
	elsewhere = "198.51.100.9"
)

// from is paying both of Harbor's invoices by the card number, sent from the
// address given.
func from(number, address string) payments.OnlineChoice {
	in := both(number, 0)
	in.From = address
	return in
}

// tries is how many tries at paying online have been written down.
func (w *world) tries(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := w.db.Model(&models.PaymentTry{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// refusedFor is err as a card refused for the cards declined before it, with
// the words it says and when another may be tried.
func refusedFor(t *testing.T, err error) (string, time.Time) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Status != http.StatusTooManyRequests || e.Code != apierr.CodeRateLimited {
		t.Fatalf("got %v, want a 429 rate_limited", err)
	}
	until, _ := e.Details["until"].(time.Time)
	return e.Message, until
}

// Cards declined from one network are counted against it, whichever customer
// they were for: past five within an hour, the next card from there is
// refused before the provider is asked, saying how long until another may be
// tried, and nothing is written down. Another network is asked as before,
// and the first one is again once the hour since its first decline is up.
func TestCardsDeclinedFromOneNetwork(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	pay := func(number, address string) error {
		_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, from(number, address))
		return err
	}
	declined := func(err error) {
		t.Helper()
		w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed)
	}
	first := w.clock
	for range 5 {
		declined(pay(cardDeclined, somewhere))
	}

	tried := w.tries(t)
	waits := []struct {
		after time.Duration
		says  string
	}{
		{0, "Too many cards have been declined from your network. Try again in an hour."},
		{18*time.Minute + 30*time.Second, "Too many cards have been declined from your network. Try again in 42 minutes."},
		{59*time.Minute + 30*time.Second, "Too many cards have been declined from your network. Try again in a minute."},
	}
	for _, tt := range waits {
		w.clock = first.Add(tt.after)
		says, until := refusedFor(t, pay(cardPays, somewhere))
		if says != tt.says || !until.Equal(first.Add(time.Hour)) {
			t.Errorf("%s on: %q, until %v", tt.after, says, until)
		}
	}
	if got := w.tries(t); got != tried {
		t.Errorf("refused cards wrote %d tries", got-tried)
	}

	// Another network is asked, and so, once the hour is up, is the first.
	declined(pay(cardDeclined, elsewhere))
	w.clock = first.Add(time.Hour)
	declined(pay(cardDeclined, somewhere))
	if got := w.tries(t); got != tried+2 {
		t.Errorf("%d tries written, want 2", got-tried)
	}
}

// Cards declined for one customer are counted against them from wherever
// they come, and without an address: past ten within a day, the next is
// refused, from any network, while another customer pays as before. Cards
// the provider could not use count as declined; cards whose bank wants the
// payment approved, and cards that pay, do not count.
func TestCardsDeclinedForOneCustomer(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	kestrel := w.customer(t, "Kestrel Law", "USD")
	w.invoice(t, kestrel, "INV-2026-0500", 10000, "2026-12-30")
	svc := paying(t, w, stand())
	pay := func(c models.Customer, in payments.OnlineChoice) error {
		_, err := svc.PayOnline(t.Context(), audit.Contact(c), c, in)
		return err
	}
	first := w.clock

	// Approvals asked for count against nobody.
	for i := range 6 {
		_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, from(cardApproves, somewhere))
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodePaymentRequiresAction {
			t.Fatalf("approval %d: %v", i+1, err)
		}
	}
	// Ten cards declined or unusable, each from a network of its own, and
	// two with no address.
	for i := range 8 {
		w.declinedWith(t, pay(harbor, from(cardDeclined, fmt.Sprintf("192.0.2.%d", i+1))),
			http.StatusPaymentRequired, apierr.CodePaymentFailed)
	}
	unusable := from(cardPays, "")
	unusable.Token = card("4242424242424241")
	for range 2 {
		if e, ok := apierr.As(pay(harbor, unusable)); !ok || e.Code != apierr.CodeCardDetails {
			t.Fatalf("an unusable card: %v", e)
		}
	}
	w.clock = first.Add(15 * time.Hour)
	for _, address := range []string{elsewhere, ""} {
		says, until := refusedFor(t, pay(harbor, from(cardPays, address)))
		if says != "Too many cards have been declined lately. Try again in 9 hours." ||
			!until.Equal(first.Add(24*time.Hour)) {
			t.Errorf("from %q: %q, until %v", address, says, until)
		}
	}

	kestrels := payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0500"}, Method: models.MethodCard},
		Token:  card(cardPays), From: elsewhere,
	}
	if out, err := svc.PayOnline(t.Context(), audit.Contact(kestrel), kestrel, kestrels); err != nil || out.Payment == nil {
		t.Errorf("another customer's card: %+v, %v", out, err)
	}
	w.clock = first.Add(24 * time.Hour)
	if out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, from(cardPays, elsewhere)); err != nil ||
		out.Payment == nil {
		t.Errorf("a day on, the customer's card: %+v, %v", out, err)
	}
}
