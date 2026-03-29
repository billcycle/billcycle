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
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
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

// tooManyDeclined refuses a card from the network at from, or to pay customer
// c, once either has had too many declined lately, saying how long until
// another may be tried. With no address, only the customer's are counted.
func (s *Service) tooManyDeclined(from string, c models.Customer) error {
	if from != "" {
		if until := s.limits.Until(networkKey(from), declinesPerNetwork, networkWindow); !until.IsZero() {
			return refusedUntil("Too many cards have been declined from your network.", until, s.now())
		}
	}
	if until := s.limits.Until(customerKey(c), declinesPerCustomer, customerWindow); !until.IsZero() {
		return refusedUntil("Too many cards have been declined lately.", until, s.now())
	}
	return nil
}

// countDeclined counts a card declined, or that could not be used, against
// the network at from and customer c. The one that fills either's allowance
// is logged: somebody may be trying card numbers, which staff would want to
// know of.
func (s *Service) countDeclined(from string, c models.Customer) {
	if from != "" {
		s.limits.Add(networkKey(from), networkWindow)
		if s.limits.Full(networkKey(from), declinesPerNetwork, networkWindow) {
			s.log.Warn("too many cards declined from one network: refusing more for a while",
				"network", from, "declined", declinesPerNetwork, "within", networkWindow)
		}
	}
	s.limits.Add(customerKey(c), customerWindow)
	if s.limits.Full(customerKey(c), declinesPerCustomer, customerWindow) {
		s.log.Warn("too many cards declined for one customer: refusing more for a while",
			"customer", c.Slug, "declined", declinesPerCustomer, "within", customerWindow)
	}
}

// networkKey is the limiter's key for the cards declined from the network at
// from.
func networkKey(from string) string { return "pay-declined:addr:" + from }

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
