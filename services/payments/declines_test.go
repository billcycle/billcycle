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
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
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

// each is paying an invoice of its own of Harbor's by the card number, sent
// from the address given: the i'th of those owesEach made.
func each(i int, number, address string) payments.OnlineChoice {
	in := from(number, address)
	in.Invoices = []string{fmt.Sprintf("INV-2026-%04d", 2000+i)}
	return in
}

// owesEach has Harbor owe n invoices more, for as many cards at once to pay,
// as an invoice has one payment on its way at a time.
func (w *world) owesEach(t *testing.T, harbor models.Customer, n int) {
	t.Helper()
	for i := range n {
		w.invoice(t, harbor, each(i, "", "").Invoices[0], 5000, "2027-01-02")
	}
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

// The addresses of one IPv6 line are one network, whose declined cards are
// counted together, and the next line is another.
func TestCardsDeclinedFromOneLine(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	pay := func(number, address string) error {
		_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, from(number, address))
		return err
	}
	for i := range 5 {
		w.declinedWith(t, pay(cardDeclined, fmt.Sprintf("2001:db8:77:1:%x::1", i)),
			http.StatusPaymentRequired, apierr.CodePaymentFailed)
	}
	if says, _ := refusedFor(t, pay(cardPays, "2001:db8:77:1:ffff::9")); says !=
		"Too many cards have been declined from your network. Try again in an hour." {
		t.Errorf("refused saying %q", says)
	}
	if err := pay(cardPays, "2001:db8:77:2::1"); err != nil {
		t.Errorf("a card from the next line: %v", err)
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

// slowly is a provider that takes a while over each card, as one over the
// network does, so that cards sent at once are with it together. It counts
// those it is asked about, and does over as it looks at each.
type slowly struct {
	online
	cards atomic.Int64
	over  func()
}

func (p *slowly) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	p.cards.Add(1)
	p.over()
	return p.online.Pay(ctx, req)
}

func (p *slowly) SaveMethod(ctx context.Context, req provider.SetupRequest) (provider.Setup, error) {
	p.cards.Add(1)
	p.over()
	return p.online.SaveMethod(ctx, req)
}

// However many cards are sent at once, the provider is asked about no more
// than may be declined: five from one network, ten for one customer, whether
// they are to pay or to be saved. The rest are refused as one sent after
// them is, and nothing of theirs is written down.
func TestCardsSentAtOnce(t *testing.T) {
	const cards = 100
	ways := []struct {
		name string
		send func(t *testing.T, svc *payments.Service, c models.Customer, i int, number, address string) error
	}{
		{"paying", func(t *testing.T, svc *payments.Service, c models.Customer, i int, number, address string) error {
			_, err := svc.PayOnline(t.Context(), audit.Contact(c), c, each(i, number, address))
			return err
		}},
		{"saving", func(t *testing.T, svc *payments.Service, c models.Customer, _ int, number, address string) error {
			_, err := svc.SaveMethod(t.Context(), audit.Contact(c), c,
				payments.MethodChoice{Method: models.MethodCard, Token: card(number), From: address})
			return err
		}},
	}
	sources := []struct {
		name    string
		address func(i int) string
		most    int
		says    string
		until   time.Duration
	}{
		{"from one network", func(int) string { return somewhere }, 5,
			"Too many cards have been declined from your network. Try again in an hour.", time.Hour},
		{"for one customer", func(i int) string { return fmt.Sprintf("192.0.2.%d", i+1) }, 10,
			"Too many cards have been declined lately. Try again in 24 hours.", 24 * time.Hour},
		{"from no address known", func(int) string { return "" }, 10,
			"Too many cards have been declined lately. Try again in 24 hours.", 24 * time.Hour},
	}
	for _, way := range ways {
		for _, source := range sources {
			t.Run(way.name+" "+source.name, func(t *testing.T) {
				w := newWorld(t)
				harbor, _, _ := harborOwes(t, w)
				w.owesEach(t, harbor, cards+1)
				prov := &slowly{online: stand(), over: func() { time.Sleep(20 * time.Millisecond) }}
				svc := paying(t, w, prov)
				answers := make([]error, cards)
				var all sync.WaitGroup
				for i := range cards {
					all.Go(func() { answers[i] = way.send(t, svc, harbor, i, cardDeclined, source.address(i)) })
				}
				all.Wait()

				declined := 0
				for _, err := range append(answers, way.send(t, svc, harbor, cards, cardPays, source.address(0))) {
					if e, ok := apierr.As(err); ok && e.Code == apierr.CodePaymentFailed {
						declined++
						continue
					}
					if says, until := refusedFor(t, err); says != source.says || !until.Equal(w.clock.Add(source.until)) {
						t.Errorf("refused saying %q, until %v", says, until)
					}
				}
				if asked := int(prov.cards.Load()); asked != source.most || declined != source.most {
					t.Errorf("the provider was asked about %d cards and declined %d, want %d", asked, declined, source.most)
				}
				if way.name == "paying" && w.tries(t) != int64(source.most) {
					t.Errorf("%d tries written down, want %d", w.tries(t), source.most)
				}
			})
		}
	}
}

// Only a card that was declined, or could not be used, counts. One that
// pays or is saved leaves both limits as they were, and so does one whose
// bank wants it approved, one the provider could not be asked about, and
// one whose page was closed while it waited for the cards before it.
func TestWhatCountsAsNoDecline(t *testing.T) {
	const times = 11 // more than either limit lets be declined
	pays := func(number string) func(context.Context, *payments.Service, models.Customer) error {
		return func(ctx context.Context, svc *payments.Service, c models.Customer) error {
			in := from(number, somewhere)
			in.Amount = 5000
			_, err := svc.PayOnline(ctx, audit.Contact(c), c, in)
			return err
		}
	}
	tests := []struct {
		name string
		send func(context.Context, *payments.Service, models.Customer) error
		out  error // what asking the provider fails with
		want apierr.Code
	}{
		{"one that pays", pays(cardPays), nil, ""},
		{"one that is saved", func(ctx context.Context, svc *payments.Service, c models.Customer) error {
			_, err := svc.SaveMethod(ctx, audit.Contact(c), c,
				payments.MethodChoice{Method: models.MethodCard, Token: card(cardPays), From: somewhere})
			return err
		}, nil, ""},
		{"one to approve", pays(cardApproves), nil, apierr.CodePaymentRequiresAction},
		{"one nobody answered for", pays(cardPays), provider.ErrUnavailable, apierr.CodeUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := &slowly{online: stand(), over: func() {}}
			svc := paying(t, w, prov)
			prov.payErr = tt.out
			for i := range times {
				err := tt.send(t.Context(), svc, harbor)
				if e, _ := apierr.As(err); (err != nil) != (tt.want != "") || err != nil && (e == nil || e.Code != tt.want) {
					t.Fatalf("card %d = %v, want %q", i+1, err, tt.want)
				}
				// As long as a payment nobody answered for keeps the next
				// waiting.
				w.clock = w.clock.Add(75 * time.Second)
			}
			prov.payErr = nil
			for range 5 {
				w.declinedWith(t, pays(cardDeclined)(t.Context(), svc, harbor), http.StatusPaymentRequired, apierr.CodePaymentFailed)
			}
			refusedFor(t, pays(cardPays)(t.Context(), svc, harbor))
		})
	}
}

// A card whose page is closed while it waits for those before it is tried
// no more, and counts for nothing: the ones before it are answered as they
// would have been, and so is the next.
func TestACardGivenUpWhileItWaits(t *testing.T) {
	for _, tt := range []struct {
		name string
		// ahead is the address of each card on its way, and address the
		// waiting one's.
		ahead   func(i int) string
		most    int
		address string
	}{
		{"for its network's", func(int) string { return somewhere }, 5, somewhere},
		{"for its customer's", func(i int) string { return fmt.Sprintf("192.0.2.%d", i+1) }, 10, somewhere},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			w.owesEach(t, harbor, tt.most+1)
			with, let := make(chan struct{}), make(chan struct{})
			prov := &slowly{online: stand(), over: func() {
				with <- struct{}{}
				<-let
			}}
			svc := paying(t, w, prov)
			pay := func(ctx context.Context, i int, number, address string) error {
				_, err := svc.PayOnline(ctx, audit.Contact(harbor), harbor, each(i, number, address))
				return err
			}
			answers := make([]error, tt.most)
			var all sync.WaitGroup
			for i := range tt.most {
				all.Go(func() { answers[i] = pay(t.Context(), i, cardDeclined, tt.ahead(i)) })
			}
			for range tt.most {
				<-with
			}
			gone, leave := context.WithCancel(t.Context())
			leave()
			err := pay(gone, tt.most, cardPays, tt.address)
			if _, ok := apierr.As(err); ok || !errors.Is(err, context.Canceled) {
				t.Errorf("got %v, want it given up", err)
			}
			close(let)
			all.Wait()
			for i, err := range answers {
				if e, ok := apierr.As(err); !ok || e.Code != apierr.CodePaymentFailed {
					t.Errorf("card %d = %v, want it declined", i+1, err)
				}
			}
			if asked := int(prov.cards.Load()); asked != tt.most {
				t.Errorf("the provider was asked about %d cards, want %d", asked, tt.most)
			}
			refusedFor(t, pay(t.Context(), tt.most, cardPays, tt.address))
		})
	}
}
