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

// Package devpay is the development payment provider (BILLING_PROVIDER=dev).
//
// It does what Stripe does for BillCycle, in memory and with no money: it keeps
// customers' cards, takes payments, asks for a bank's approval, gives refunds,
// and sends the same events Stripe would, signed, through the same webhook
// intake. Everything after the provider is the code that runs in
// production, so paying, saving a card, an autopay charge that fails, a chargeback
// and Stripe out of reach can all be worked on, and tested, without a Stripe
// account.
//
// Cards come from BillCycle's own card form, which stands in for Stripe's
// card field: it turns what was typed into a confirmation token, and what a
// card does depends on its last four digits, as Stripe's test cards do (see
// behaviourOf). The bank's approval window is BillCycle's too, and approving
// or refusing in it is Authenticate.
//
// What it remembers is lost when the server stops. Whatever must outlive a
// restart is written into the IDs it hands out instead: a saved card's ID
// carries its brand, last four digits and expiry, so that autopay on a
// development database goes on charging the cards its customers saved.
package devpay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// Name is the provider's name, as stored and routed.
const Name = "dev"

// SignatureHeader carries an event's signature.
const SignatureHeader = "Dev-Signature"

// The prefixes of the IDs it hands out: Stripe's, with "dev_" after them, so an
// ID in a log or a row says which provider made it.
const (
	prefixCustomer = "cus_dev_"
	prefixPayment  = "pi_dev_"
	prefixCharge   = "ch_dev_"
	prefixSetup    = "seti_dev_"
	prefixRefund   = "re_dev_"
	prefixDispute  = "du_dev_"
	prefixEvent    = "evt_dev_"
	prefixCard     = "pm_dev_"
	// prefixBank starts a saved bank account's ID, which a card's never
	// does: a card's has its brand there.
	prefixBank  = "pm_dev_bank_"
	prefixToken = "ctok_dev_" //nolint:gosec // the start of a development card form's token, not a credential
	// prefixBankToken starts a development bank form's token, which a card's
	// never does: a card's starts with its number.
	prefixBankToken = "ctok_dev_bank_" //nolint:gosec // the start of a development bank form's token, not a credential
)

// Options configure the provider.
type Options struct {
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Provider is the development payment provider. It satisfies
// provider.Provider.
type Provider struct {
	now func() time.Time
	log *slog.Logger
	// secret signs events. Made at startup: events only ever travel inside
	// this process.
	secret []byte
	// down is whether BillCycle cannot reach the provider (SetDown).
	down atomic.Bool

	mu sync.Mutex
	// deliver is BillCycle's intake of payment events, once attached.
	deliver func(ctx context.Context, header http.Header, body []byte) error
	// queue is the events made and not yet delivered, oldest first, and
	// delivering whether a goroutine is working through it (deliverQueued).
	queue      []delivery
	delivering bool
	// lastDone is closed once the newest event queued has been delivered:
	// what Flush waits for.
	lastDone chan struct{}
	// made is every event made, delivered or not, for Events.
	made []logged

	customers map[string]string // a customer's reference → its ID
	payments  map[string]*intent
	setups    map[string]*setup
	charges   map[string]*charge
	refunds   map[string]provider.Refund // a refund's reference → the refund
	// paymentsByRef and setupsByRef make a request sent again with the same
	// reference the same payment or setup, as Stripe's idempotency keys do.
	paymentsByRef map[string]string
	setupsByRef   map[string]string
	// owners is the customer each card or bank account saved since the
	// server started is saved to, and removed those taken off their customer
	// since. One saved before the server started is in neither, and is taken
	// to be whoever's it is said to be.
	owners  map[string]string
	removed map[string]bool
}

// New returns the provider. Events go nowhere until Attach.
func New(opts Options, log *slog.Logger) *Provider {
	// Read never fails: without randomness it ends the program instead, as
	// nothing safe could be done without it.
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Provider{
		now:           now,
		log:           log.With("component", "devpay"),
		secret:        secret,
		customers:     map[string]string{},
		payments:      map[string]*intent{},
		setups:        map[string]*setup{},
		charges:       map[string]*charge{},
		refunds:       map[string]provider.Refund{},
		paymentsByRef: map[string]string{},
		setupsByRef:   map[string]string{},
		owners:        map[string]string{},
		removed:       map[string]bool{},
	}
}

// Attach sends events to deliver: BillCycle's intake of payment events. It is
// separate from New because the payments service is built with the provider,
// and only then can take its events. Events made before it are kept for
// Events only, as an event Stripe could not deliver is left for the catch-up
// to find.
func (p *Provider) Attach(deliver func(ctx context.Context, header http.Header, body []byte) error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.deliver = deliver
}

// SetDown puts the provider out of BillCycle's reach, or back in it. While it
// is down, everything BillCycle asks of it fails with ErrUnavailable, as it
// would with Stripe's API out of reach, while what happens at the provider
// itself goes on: a refund or a chargeback made there (Simulate), the bank's
// window (Authenticate), and the events they send, as Stripe's webhooks
// arrive from elsewhere than its API answers. It is how an event BillCycle
// cannot apply is made in development, to see it fail and replay it, and how
// an outage is tested.
func (p *Provider) SetDown(down bool) {
	p.down.Store(down)
	if down {
		p.log.Warn("the development payment provider is down: BillCycle cannot reach it until it is back")
	} else {
		p.log.Info("the development payment provider is back")
	}
}

// reachable is ErrUnavailable while the provider is down (SetDown), and nil
// otherwise.
func (p *Provider) reachable() error {
	if p.down.Load() {
		return fmt.Errorf("%w: the development provider is down", provider.ErrUnavailable)
	}
	return nil
}

// Name is "dev".
func (p *Provider) Name() string { return Name }

// PublishableKey is "": the development card form is BillCycle's own, and
// opens nothing.
func (p *Provider) PublishableKey() string { return "" }

// DashboardURL is "": there is no dashboard to link to.
func (p *Provider) DashboardURL(_, _ string) string { return "" }

// SaveCustomer makes a customer, or answers the one it is given. A customer
// made with a reference already used is the one made then, as Stripe's
// idempotency keys make it.
//
// An ID that is not one of this provider's is refused as unknown, as Stripe
// refuses one it never made: a database moved from Stripe to the development
// provider holds Stripe's customers, and BillCycle makes new ones for them.
func (p *Provider) SaveCustomer(_ context.Context, c provider.Customer) (string, error) {
	if err := p.reachable(); err != nil {
		return "", err
	}
	if c.ID != "" {
		if !strings.HasPrefix(c.ID, prefixCustomer) {
			return "", fmt.Errorf("customer %s: %w", c.ID, provider.ErrNotFound)
		}
		return c.ID, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, ok := p.customers[c.Reference]; ok && c.Reference != "" {
		return id, nil
	}
	id := newID(prefixCustomer)
	if c.Reference != "" {
		p.customers[c.Reference] = id
	}
	return id, nil
}

// knownCustomer refuses a customer ID that is not one of this provider's.
func knownCustomer(id string) error {
	if !strings.HasPrefix(id, prefixCustomer) {
		return fmt.Errorf("customer %q: %w", id, provider.ErrNotFound)
	}
	return nil
}

// newID makes an ID with Stripe's shape: a prefix and random characters.
func newID(prefix string) string { return prefix + randomHex(12) }

// randomHex is n random bytes, written in hex. Read never fails, as New
// says.
func randomHex(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

// errInvalid is a request no real provider would take either: a mistake in
// BillCycle, not something a customer did. It is not one of the provider
// package's sentinels, so BillCycle answers it as its own failure.
var errInvalid = errors.New("invalid request")
