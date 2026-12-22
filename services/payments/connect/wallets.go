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

package connect

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/stripe"
)

const (
	// walletsEvery is how often Stripe is asked again while both wallets are
	// on, and walletsRetry while something is in the way.
	walletsEvery = 24 * time.Hour
	walletsRetry = time.Hour
	// walletsTimeout is the longest asking takes, and siteTimeout the longest
	// of it that goes on the site's own answer.
	walletsTimeout = 30 * time.Second
	siteTimeout    = 5 * time.Second
)

// Wallets is how Apple Pay and Google Pay stand at this server's address, for
// customers who pay by card on a device that has them.
type Wallets struct {
	// Domain is the address as Stripe has it registered: the host alone.
	Domain string
	// Problem is what stands in the way of either, in words for staff; empty
	// when nothing does.
	Problem string
}

// walletsDomain is the host Stripe can offer the wallets at, from the address
// customers reach the server at: "" for one that is not https, or is only a
// computer's own or its network's, where neither wallet opens.
func walletsDomain(publicURL string) string {
	u, err := url.Parse(publicURL)
	if err != nil || u.Scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		return ""
	}
	return host
}

// Wallets is what was last found of them; nil before Stripe has been asked,
// and where there is nothing to ask it: no keys in force, or an address
// neither wallet opens at.
func (s *Service) Wallets() *Wallets {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wallets
}

// Run sees to the wallets while Stripe takes the payments, until ctx is done:
// as the server starts, whenever Stripe's keys change, and again from then
// on, as an address can be turned off in Stripe, and what stood in the way be
// put right. Every server does, as each says what it found from memory.
func (s *Service) Run(ctx context.Context) {
	var again <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.nudge:
		case <-again:
		}
		s.CheckWallets(ctx)
		wait := walletsRetry
		if w := s.Wallets(); w != nil && w.Problem == "" {
			wait = walletsEvery
		}
		again = time.After(wait)
	}
}

// force is Stripe with the keys in force; nil without.
func (s *Service) force() *stripe.Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stripe
}

// CheckWallets has Stripe offer Apple Pay and Google Pay at this server's
// address, and keeps what stands in the way for Wallets to say. Where Stripe
// does not answer, what it said last still stands.
func (s *Service) CheckWallets(ctx context.Context) {
	p := s.force()
	if p == nil || s.domain == "" {
		return
	}
	asking, cancel := context.WithTimeout(ctx, walletsTimeout)
	defer cancel()
	problem, err := p.Wallets(asking, s.domain)
	if ctx.Err() != nil {
		// The server is stopping, or whoever asked has gone.
		return
	}
	switch {
	case err != nil:
		s.log.Warn("could not see to Apple Pay and Google Pay with Stripe", "domain", s.domain, "error", err)
		if s.Wallets() != nil {
			return
		}
		problem = apierr.English("BillCycle couldn’t have Stripe turn on Apple Pay and Google Pay for %s. It tries "+
			"again within the hour, and its log says what went wrong.", s.domain)
	case problem == "" && s.paymentsBlocked(asking):
		problem = apierr.English("Apple Pay and Google Pay can’t open: browsers get a Permissions-Policy from %s "+
			"that turns payments off. BillCycle sends none that does, so a proxy in front of it adds it.", s.domain)
	}
	found := Wallets{Domain: s.domain, Problem: problem}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stripe != p {
		// The keys changed meanwhile, and the worker asks with the new ones.
		return
	}
	if before := s.wallets; before == nil || *before != found {
		if found.Problem == "" {
			s.log.Info("customers can pay with Apple Pay and Google Pay", "domain", found.Domain)
		} else {
			s.log.Warn("customers may not be able to pay with Apple Pay or Google Pay",
				"domain", found.Domain, "problem", found.Problem)
		}
	}
	s.wallets = &found
}

// paymentsBlocked reports whether the site's pages reach browsers with a
// Permissions-Policy that keeps a wallet from opening. BillCycle sends none
// that does, so only a request to the public address shows one that a proxy
// adds. An address this server cannot reach itself, as on some networks, says
// nothing either way, and nor does any answer but the page: one that turns a
// program away has headers of its own.
func (s *Service) paymentsBlocked(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, siteTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.publicURL+"/", http.NoBody)
	var res *http.Response
	if err == nil {
		res, err = s.site.Do(req)
	}
	if err != nil {
		return false
	}
	_ = res.Body.Close()
	return res.StatusCode == http.StatusOK && blocksPayments(res.Header.Values("Permissions-Policy"))
}

// blocksPayments reports whether policy, a page's Permissions-Policy, keeps
// the frames Stripe draws in it from opening a wallet: it names payment, and
// neither everybody nor Stripe among those it allows. Where one is named more
// than once, the last counts, as in a browser.
func blocksPayments(policy []string) bool {
	blocked := false
	for feature := range strings.SplitSeq(strings.Join(policy, ","), ",") {
		name, allowed, _ := strings.Cut(strings.TrimSpace(feature), "=")
		if name == "payment" {
			blocked = !strings.Contains(allowed, "*") && !strings.Contains(allowed, "stripe.com")
		}
	}
	return blocked
}
