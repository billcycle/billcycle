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
	"math"
	"strconv"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/ratelimit"
)

// Somebody with stolen card numbers can run them through a payment page to
// learn which still work, and most of them are declined. So, as sign-in
// counts wrong passwords, each card the provider declines, or cannot use as
// it was given, counts against the network it came from and the customer it
// was to pay, and once either has had too many lately the next card is
// refused before the provider is asked: nothing is tried, and nothing is
// written down.
const (
	// declinesPerNetwork in networkWindow refuse a network, whichever
	// customer it pays: more than a person whose cards keep being declined
	// tries in an hour.
	declinesPerNetwork = 5
	networkWindow      = time.Hour
	// declinesPerCustomer in customerWindow refuse a customer, wherever the
	// cards come from: cards tried from many networks, on one invoice's
	// link, are counted together.
	declinesPerCustomer = 10
	customerWindow      = 24 * time.Hour
)

// cardTry is a card on its way to the provider, which may yet be declined,
// and the places it holds meanwhile among those declined from its network
// and for its customer: the provider takes a while over each, and both
// limits hold for the cards it is being asked about as well as for the ones
// it has declined.
type cardTry struct {
	of                *Service
	from              string
	c                 models.Customer
	network, customer *ratelimit.Place
}

// tryCard begins trying a card from the network at from, to pay customer c or
// to be saved for them. It is refused once either has had too many declined
// lately, saying how long until another may be tried; and while other cards
// hold what is left to either, it waits for one of them to be answered.
//
// The network's place is always taken before the customer's, so that no two
// cards can wait for each other. With no address, only the customer's count.
// Whoever tries a card defers its done.
func (s *Service) tryCard(ctx context.Context, from string, c models.Customer) (*cardTry, error) {
	card := &cardTry{of: s, from: from, c: c}
	var err error
	if from != "" {
		if card.network, err = s.holdPlace(ctx, networkKey(from), declinesPerNetwork, networkWindow,
			"Too many cards have been declined from your network."); err != nil {
			return nil, err
		}
	}
	if card.customer, err = s.holdPlace(ctx, customerKey(c), declinesPerCustomer, customerWindow,
		"Too many cards have been declined lately."); err != nil {
		card.done()
		return nil, err
	}
	return card, nil
}

// holdPlace holds a place under key among limit cards declined in window, or
// refuses, saying said, once that many have been.
func (s *Service) holdPlace(ctx context.Context, key string, limit int, window time.Duration, said string,
) (*ratelimit.Place, error) {
	place, until, err := s.limits.Hold(ctx, key, limit, window)
	switch {
	case err != nil:
		return nil, fmt.Errorf("wait to try a card: %w", err)
	case place == nil:
		return nil, refusedUntil(said, until, s.now())
	}
	return place, nil
}

// declined counts the card as declined, or as one that could not be used,
// against its network and its customer. Nothing else does: one that went
// through, one whose bank wants it approved and one the provider said nothing
// of leave both counts as they were.
func (t *cardTry) declined() {
	t.network.Count()
	t.customer.Count()
	t.of.warnOfDeclines(t.from, t.c)
}

// done ends the try, and gives back the places it still holds.
func (t *cardTry) done() {
	t.network.GiveBack()
	t.customer.GiveBack()
}

// wasDeclined reports whether err is the refusal of a card, a bank account or
// a PayPal account that was declined.
func wasDeclined(err error) bool {
	e, ok := apierr.As(err)
	return ok && e.Code == apierr.CodePaymentFailed
}

// countDeclined counts one declined for customer c that held no place, as it
// was no longer on its way from their browser: they were back from approving
// it with their bank, or on PayPal's page.
func (s *Service) countDeclined(c models.Customer) {
	s.limits.Add(customerKey(c), customerWindow)
	s.warnOfDeclines("", c)
}

// warnOfDeclines logs a network, and a customer, that has just had as many
// declined as it may: somebody may be trying card numbers, which staff would
// want to know of.
func (s *Service) warnOfDeclines(from string, c models.Customer) {
	if from != "" && s.limits.Full(networkKey(from), declinesPerNetwork, networkWindow) {
		s.log.Warn("too many cards declined from one network: refusing more for a while",
			"network", ratelimit.Network(from), "declined", declinesPerNetwork, "within", networkWindow)
	}
	if s.limits.Full(customerKey(c), declinesPerCustomer, customerWindow) {
		s.log.Warn("too many cards declined for one customer: refusing more for a while",
			"customer", c.Slug, "declined", declinesPerCustomer, "within", customerWindow)
	}
}

// networkKey is the limiter's key for the cards declined from the network that
// from is on.
func networkKey(from string) string { return "pay-declined:addr:" + ratelimit.Network(from) }

// customerKey is the limiter's key for the cards declined to pay customer c.
func customerKey(c models.Customer) string {
	return "pay-declined:customer:" + strconv.FormatUint(c.ID, 10)
}

// refusedUntil is the refusal said, with how long until a card may be tried
// again, which it carries too (until).
func refusedUntil(said string, until, now time.Time) error {
	return apierr.RateLimited("%s Try again in %s.", said, wait(until.Sub(now))).
		WithDetails(map[string]any{"until": until.UTC()})
}

// wait is d as a refusal says it, up to the next minute, or past an hour the
// next hour: "a minute", "42 minutes", "an hour", "9 hours".
func wait(d time.Duration) string {
	minutes, hours := int(math.Ceil(d.Minutes())), int(math.Ceil(d.Hours()))
	switch {
	case minutes <= 1:
		return "a minute"
	case minutes < 60:
		return fmt.Sprintf("%d minutes", minutes)
	case hours <= 1:
		return "an hour"
	}
	return fmt.Sprintf("%d hours", hours)
}
