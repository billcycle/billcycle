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

package devpay

import (
	"context"
	"crypto/subtle"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// behaviour is what a card does when it is charged or saved, chosen by its
// last four digits as Stripe's test cards are, so the same numbers work with
// either provider.
type behaviour int

const (
	// succeeds is every card not named below: 4242 4242 4242 4242 is the
	// usual one.
	succeeds behaviour = iota
	// declined is 4000 0000 0000 0002: every payment and every save is
	// declined.
	declined
	// insufficientFunds is 4000 0000 0000 9995: it saves, and every payment
	// is declined for want of money.
	insufficientFunds
	// chargesDeclined is 4000 0000 0000 0341: it saves, and every payment is
	// declined. It is the card for an autopay charge that fails.
	chargesDeclined
	// approvesOnce is 4000 0025 0000 3155: the bank wants to approve the
	// first use, paying with it or saving it, and the saved card is charged
	// after that with nobody there.
	approvesOnce
	// approvesAlways is 4000 0027 6000 3184: the bank wants to approve every
	// payment, so one made with nobody there fails.
	approvesAlways
	// disputes is 4000 0000 0000 0259: every payment goes through, and the
	// card holder's bank disputes it at once, as Stripe's card does, so that
	// a chargeback can be seen without a dashboard to make one in.
	disputes
)

// behaviourOf is what a card ending in last4 does.
func behaviourOf(last4 string) behaviour {
	switch last4 {
	case "0002":
		return declined
	case "9995":
		return insufficientFunds
	case "0341":
		return chargesDeclined
	case "3155":
		return approvesOnce
	case "3184":
		return approvesAlways
	case "0259":
		return disputes
	}
	return succeeds
}

// The bank's answers, in the words Stripe gives customers, which are what
// the paying pages show.
const (
	codeDeclined           = "card_declined"
	codeInsufficientFunds  = "insufficient_funds"
	codeExpired            = "expired_card"
	codeAuthenticationFail = "payment_intent_authentication_failure"

	messageDeclined           apierr.Phrase = "Your card was declined."
	messageInsufficientFunds  apierr.Phrase = "Your card has insufficient funds."
	messageExpired            apierr.Phrase = "Your card has expired."
	messageAuthenticationNeed apierr.Phrase = "Your card was declined. This transaction requires authentication."
	messageAuthenticationFail apierr.Phrase = "We are unable to authenticate your payment method. Please choose a different payment method and try again."
)

// card is a card as the provider knows it: what is shown, and what it does.
type card struct {
	brand    string
	last4    string
	expMonth int
	expYear  int
}

func (c card) behaviour() behaviour { return behaviourOf(c.last4) }

// expired reports whether the card has run out by now: a card works to the
// end of the month it expires in.
func (c card) expired(now time.Time) bool {
	ends := time.Date(c.expYear, time.Month(c.expMonth)+1, 1, 0, 0, 0, 0, time.UTC)
	return !now.Before(ends)
}

// shown is the card as payment shows it.
func (c card) shown() *provider.Card {
	return &provider.Card{Brand: c.brand, Last4: c.last4, ExpMonth: c.expMonth, ExpYear: c.expYear}
}

// readToken reads a confirmation token BillCycle's card form made:
//
//	ctok_dev_<card number>_<MM>_<YYYY>
//
// The form makes it in the browser from what was typed, where Stripe's card
// field would hand the number to Stripe and answer a token standing for it;
// nothing about a development card is secret. A number that is not a card
// number, or a card that has expired, is refused as Stripe's field would
// refuse it, and the customer types it again.
func readToken(token string, now time.Time) (card, error) {
	bad := func(why string) (card, error) {
		return card{}, fmt.Errorf("%w: %s", provider.ErrCardDetails, why)
	}
	rest, ok := strings.CutPrefix(token, prefixToken)
	if !ok {
		return bad("not a development confirmation token")
	}
	parts := strings.Split(rest, "_")
	if len(parts) != 3 {
		return bad("a development confirmation token is the number, the month and the year")
	}
	number, month, year := parts[0], parts[1], parts[2]
	if len(number) < 12 || len(number) > 19 || !digits(number) || !luhn(number) {
		return bad("the card number is not one")
	}
	m, err := strconv.Atoi(month)
	if err != nil || len(month) != 2 || !digits(month) || m < 1 || m > 12 {
		return bad("the expiry month is not one")
	}
	y, err := strconv.Atoi(year)
	if err != nil || len(year) != 4 || !digits(year) {
		return bad("the expiry year is not one")
	}
	c := card{brand: brandOf(number), last4: number[len(number)-4:], expMonth: m, expYear: y}
	if c.expired(now) {
		return bad("the card has expired")
	}
	return c, nil
}

// Token is the confirmation token BillCycle's card form makes for a card,
// for whatever pays the way the form does with no browser: the tests.
func Token(number string, expMonth, expYear int) string {
	return fmt.Sprintf("%s%s_%02d_%04d", prefixToken, number, expMonth, expYear)
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// luhn reports whether a card number's check digit is right, which is what a
// card field checks before anything is sent.
func luhn(number string) bool {
	sum := 0
	double := false
	for i := len(number) - 1; i >= 0; i-- {
		d := int(number[i] - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

// brandOf names a card's network from the start of its number, as far as
// the pages have words for: Visa, Mastercard and American Express.
func brandOf(number string) string {
	switch {
	case strings.HasPrefix(number, "4"):
		return "visa"
	case strings.HasPrefix(number, "34"), strings.HasPrefix(number, "37"):
		return "amex"
	}
	if two, err := strconv.Atoi(number[:2]); err == nil && ((two >= 51 && two <= 55) || (two >= 22 && two <= 27)) {
		return "mastercard"
	}
	return "unknown"
}

// cardID makes a saved card's ID:
//
//	pm_dev_<brand>_<last4>_<MM>_<YYYY>_<random>
//
// What is shown of the card, and with the last four digits what it does, is
// in the ID itself, so a card saved before the server restarted can still be
// shown and charged: BillCycle keeps the ID, and the provider's memory does not
// last.
func cardID(c card) string {
	return fmt.Sprintf("%s%s_%s_%02d_%04d_%s", prefixCard, c.brand, c.last4, c.expMonth, c.expYear, randomHex(8))
}

// readCardID reads a saved card's ID back.
func readCardID(id string) (card, error) {
	unknown := fmt.Errorf("card %q: %w", id, provider.ErrNotFound)
	rest, ok := strings.CutPrefix(id, prefixCard)
	if !ok {
		return card{}, unknown
	}
	parts := strings.Split(rest, "_")
	if len(parts) != 5 || parts[0] == "" || len(parts[1]) != 4 || !digits(parts[1]) || parts[4] == "" {
		return card{}, unknown
	}
	m, err := strconv.Atoi(parts[2])
	if err != nil || len(parts[2]) != 2 || !digits(parts[2]) || m < 1 || m > 12 {
		return card{}, unknown
	}
	y, err := strconv.Atoi(parts[3])
	if err != nil || len(parts[3]) != 4 || !digits(parts[3]) {
		return card{}, unknown
	}
	return card{brand: parts[0], last4: parts[1], expMonth: m, expYear: y}, nil
}

// setup is a card or a bank account being saved.
type setup struct {
	id, secret        string
	status            provider.Status
	customer          string
	customerReference string
	card              card
	// bank is the bank account being saved, and nil for a card.
	bank *bank
	// cardID is the saved card or bank account, once it is saved.
	cardID         string
	failureCode    string
	failureMessage string
}

func (s *setup) view() provider.Setup {
	out := provider.Setup{
		ID:                s.id,
		Status:            s.status,
		Customer:          s.customer,
		CustomerReference: s.customerReference,
		PaymentMethod:     s.cardID,
		FailureCode:       s.failureCode,
		FailureMessage:    s.failureMessage,
	}
	if s.bank != nil {
		out.Bank = s.bank.shown()
	} else {
		out.Card = s.card.shown()
	}
	if s.status == provider.RequiresAction {
		out.ClientSecret = s.secret
	}
	return out
}

// SaveMethod saves a card BillCycle's card form gave, or a bank account its
// bank form gave, to a customer. A card whose bank wants to approve it waits
// for Authenticate; one that is declined is a result, not an error. A bank
// account is saved at once, as one Stripe verifies by the customer signing in
// to their bank is: whether it pays is the bank's to say when it is paid
// from.
func (p *Provider) SaveMethod(ctx context.Context, req provider.SetupRequest) (provider.Setup, error) {
	if err := p.reachable(); err != nil {
		return provider.Setup{}, err
	}
	switch {
	case req.Customer == "":
		return provider.Setup{}, fmt.Errorf("%w: a card or a bank account is saved to a customer", errInvalid)
	case req.Method != "" && req.Method != provider.MethodCard && req.Method != provider.MethodBankAccount:
		return provider.Setup{}, fmt.Errorf("%w: %q is no way to pay", errInvalid, req.Method)
	}
	if err := knownCustomer(req.Customer); err != nil {
		return provider.Setup{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, ok := p.setupsByRef[req.Reference]; ok && req.Reference != "" {
		return p.setups[id].view(), nil
	}
	now := p.now()
	s := &setup{id: newID(prefixSetup), customer: req.Customer, customerReference: req.CustomerReference}
	s.secret = s.id + "_secret_" + randomHex(12)
	if req.Method == provider.MethodBankAccount {
		b, err := readBankToken(req.ConfirmationToken)
		if err != nil {
			return provider.Setup{}, err
		}
		s.bank = &b
		p.saveSetup(s)
	} else {
		c, err := readToken(req.ConfirmationToken, now)
		if err != nil {
			return provider.Setup{}, err
		}
		s.card = c
		switch c.behaviour() {
		case declined:
			s.status, s.failureCode, s.failureMessage = provider.Failed, codeDeclined, string(messageDeclined)
		case approvesOnce, approvesAlways:
			s.status = provider.RequiresAction
		default:
			p.saveSetup(s)
		}
	}
	p.setups[s.id] = s
	if req.Reference != "" {
		p.setupsByRef[req.Reference] = s.id
	}
	p.queueEvent(ctx, setupEventType(s.status), now, event{Setup: s.id, Customer: s.customer, PaymentMethod: s.cardID})
	return s.view(), nil
}

// saveSetup saves a setup's card or bank account to its customer, with p.mu
// held.
func (p *Provider) saveSetup(s *setup) {
	s.status = provider.Succeeded
	if s.bank != nil {
		s.cardID = bankID(*s.bank)
	} else {
		s.cardID = cardID(s.card)
	}
	p.owners[s.cardID] = s.customer
}

// Setup reads a card or a bank account being saved back.
func (p *Provider) Setup(_ context.Context, id string) (provider.Setup, error) {
	if err := p.reachable(); err != nil {
		return provider.Setup{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.setups[id]
	if !ok {
		return provider.Setup{}, fmt.Errorf("setup %q: %w", id, provider.ErrNotFound)
	}
	return s.view(), nil
}

// CompleteSetup reads a card or a bank account the customer approved saving
// back, as Stripe's adapter does: it is saved as the customer approves it.
func (p *Provider) CompleteSetup(ctx context.Context, id string) (provider.Setup, error) {
	return p.Setup(ctx, id)
}

// Card reads a saved card, from its ID: one saved before the server started
// reads as well as one saved since. A card taken off its customer is still
// read, as Stripe still answers for one.
func (p *Provider) Card(_ context.Context, paymentMethodID string) (provider.Card, error) {
	if err := p.reachable(); err != nil {
		return provider.Card{}, err
	}
	c, err := readCardID(paymentMethodID)
	if err != nil {
		return provider.Card{}, err
	}
	return *c.shown(), nil
}

// RemoveMethod takes a saved card or bank account off its customer, so it
// is never charged again, and tells BillCycle so with the event Stripe sends,
// payment_method.detached. Taking one off twice does nothing the second time:
// BillCycle removes a card replaced by another as best it can, and has
// nothing to do about one already gone.
//
// Called from outside BillCycle, by the development dashboard or a test, it
// is a method removed in the provider's own dashboard.
func (p *Provider) RemoveMethod(ctx context.Context, paymentMethodID string) error {
	if err := p.reachable(); err != nil {
		return err
	}
	if _, err := readCardID(paymentMethodID); err != nil {
		if _, berr := readBankID(paymentMethodID); berr != nil {
			return err
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.removed[paymentMethodID] {
		return nil
	}
	customer := p.owners[paymentMethodID]
	delete(p.owners, paymentMethodID)
	p.removed[paymentMethodID] = true
	p.queueEvent(ctx, "payment_method.detached", p.now(), event{PaymentMethod: paymentMethodID, Customer: customer})
	return nil
}

// savedCard reads a saved card for a payment by customer, with p.mu held.
func (p *Provider) savedCard(id, customer string) (card, error) {
	c, err := readCardID(id)
	if err != nil {
		return card{}, err
	}
	if err := p.stillSaved(id, customer); err != nil {
		return card{}, err
	}
	return c, nil
}

// stillSaved refuses a saved card or bank account removed since the server
// started as unknown, and one saved to somebody other than customer as a
// mistake, with p.mu held; one saved before the server started is taken at
// its word.
func (p *Provider) stillSaved(id, customer string) error {
	if p.removed[id] {
		return fmt.Errorf("%s was removed from its customer: %w", id, provider.ErrNotFound)
	}
	if owner, ok := p.owners[id]; ok && owner != customer {
		return fmt.Errorf("%w: %s is saved to another customer", errInvalid, id)
	}
	return nil
}

// matchSecret finds the payment or setup a client secret is for, with p.mu
// held. The secret is all the approval window has, as Stripe's is,
// so it is checked whole: the ID at its start only says where to look.
func (p *Provider) matchSecret(secret string) (*intent, *setup, bool) {
	id, _, ok := strings.Cut(secret, "_secret_")
	if !ok {
		return nil, nil, false
	}
	same := func(want string) bool { return subtle.ConstantTimeCompare([]byte(want), []byte(secret)) == 1 }
	if in, ok := p.payments[id]; ok && same(in.secret) {
		return in, nil, true
	}
	if s, ok := p.setups[id]; ok && same(s.secret) {
		return nil, s, true
	}
	return nil, nil, false
}
