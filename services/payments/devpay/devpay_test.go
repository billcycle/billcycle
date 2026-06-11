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

package devpay_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// start is the tests' clock at the beginning of each test.
var start = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

// The test cards, as Stripe's.
const (
	visa              = "4242424242424242"
	mastercard        = "5555555555554444"
	amex              = "378282246310005"
	declinedCard      = "4000000000000002"
	insufficientFunds = "4000000000009995"
	chargesDeclined   = "4000000000000341"
	approvesOnce      = "4000002500003155"
	approvesAlways    = "4000002760003184"
	disputed          = "4000000000000259"
	// discover's network is one the pages have no words for.
	discover = "6011111111111117"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// sink is BillCycle's intake as far as the tests need it: it keeps what it is
// sent.
type sink struct {
	mu      sync.Mutex
	headers []http.Header
	bodies  [][]byte
}

func (s *sink) deliver(_ context.Context, header http.Header, body []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headers = append(s.headers, header)
	s.bodies = append(s.bodies, body)
	return nil
}

// events reads what the sink was sent, once every event made has arrived.
func (s *sink) events(t *testing.T, p *devpay.Provider) []provider.Event {
	t.Helper()
	flush(t, p)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]provider.Event, 0, len(s.bodies))
	for i, body := range s.bodies {
		if err := p.VerifyWebhook(context.Background(), s.headers[i], body); err != nil {
			t.Fatalf("event %d does not verify: %v", i, err)
		}
		e, err := p.ParseEvent(body)
		if err != nil {
			t.Fatalf("event %d does not read: %v", i, err)
		}
		out = append(out, e)
	}
	return out
}

// types is the events' types, in the order they arrived.
func (s *sink) types(t *testing.T, p *devpay.Provider) []string {
	t.Helper()
	var out []string
	for _, e := range s.events(t, p) {
		out = append(out, e.Type)
	}
	return out
}

func newProvider(t *testing.T) (*devpay.Provider, *sink, *clock) {
	t.Helper()
	c := &clock{t: start}
	p := devpay.New(devpay.Options{Now: c.now}, testsupport.Logger())
	s := &sink{}
	p.Attach(s.deliver)
	return p, s, c
}

// token is what BillCycle's card form makes of a card expiring at the end
// of 2030.
func token(number string) string { return devpay.Token(number, 12, 2030) }

func customer(t *testing.T, p *devpay.Provider) string {
	t.Helper()
	id, err := p.SaveCustomer(context.Background(), provider.Customer{Email: "jo@example.com", Reference: "cus_" + t.Name()})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func flush(t *testing.T, p *devpay.Provider) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := p.Flush(ctx); err != nil {
		t.Fatalf("events were not delivered: %v", err)
	}
}

// saved saves a card to cus, approving it at the bank when it asks, and
// returns the saved card.
func saved(t *testing.T, p *devpay.Provider, cus, tok string) string {
	t.Helper()
	ctx := context.Background()
	s, err := p.SaveMethod(ctx, provider.SetupRequest{Reference: "setup-" + tok, Customer: cus, ConfirmationToken: tok})
	if err != nil {
		t.Fatal(err)
	}
	if s.Status == provider.RequiresAction {
		if err := p.Authenticate(ctx, s.ClientSecret, true); err != nil {
			t.Fatal(err)
		}
		if s, err = p.Setup(ctx, s.ID); err != nil {
			t.Fatal(err)
		}
	}
	if s.Status != provider.Succeeded || s.PaymentMethod == "" {
		t.Fatalf("the card was not saved: %+v", s)
	}
	return s.PaymentMethod
}

// status is an API error's HTTP status, or 0 for any other error.
func status(err error) int {
	if e, ok := apierr.As(err); ok {
		return e.Status
	}
	return 0
}

func TestAnswersOfItsOwn(t *testing.T) {
	p, _, _ := newProvider(t)
	if p.Name() != devpay.Name || p.Name() != "dev" {
		t.Errorf("Name = %q", p.Name())
	}
	if p.PublishableKey() != "" {
		t.Errorf("PublishableKey = %q, want none: the card form is BillCycle's own", p.PublishableKey())
	}
	if got := p.DashboardURL(provider.LinkPayment, "pi_dev_1"); got != "" {
		t.Errorf("DashboardURL = %q, want none", got)
	}
}

func TestSaveCustomer(t *testing.T) {
	p, _, _ := newProvider(t)
	ctx := context.Background()
	first, err := p.SaveCustomer(ctx, provider.Customer{Email: "jo@example.com", Reference: "kestrel-law"})
	if err != nil || !strings.HasPrefix(first, "cus_dev_") {
		t.Fatalf("SaveCustomer = %q, %v", first, err)
	}
	again, _ := p.SaveCustomer(ctx, provider.Customer{Email: "jo@example.com", Reference: "kestrel-law"})
	other, _ := p.SaveCustomer(ctx, provider.Customer{Email: "sam@example.com", Reference: "harbor-pine"})
	if again != first || other == first {
		t.Errorf("same reference gave %q, another %q; want %q and something else", again, other, first)
	}
	if got, err := p.SaveCustomer(ctx, provider.Customer{ID: first, Email: "new@example.com"}); err != nil || got != first {
		t.Errorf("an existing customer = %q, %v; want %q", got, err, first)
	}
	if _, err := p.SaveCustomer(ctx, provider.Customer{ID: "cus_QxStripe0123"}); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("another provider's customer = %v, want ErrNotFound", err)
	}
}

func TestPayWithACardTheFormGave(t *testing.T) {
	tests := []struct {
		name, number string
		save         bool
		status       provider.Status
		brand        string
		code         string
		message      string
		event        string
	}{
		{"visa, saved", visa, true, provider.Succeeded, "visa", "", "", "payment_intent.succeeded"},
		{"visa, not saved", visa, false, provider.Succeeded, "visa", "", "", "payment_intent.succeeded"},
		{"mastercard", mastercard, true, provider.Succeeded, "mastercard", "", "", "payment_intent.succeeded"},
		{"amex", amex, true, provider.Succeeded, "amex", "", "", "payment_intent.succeeded"},
		{"declined", declinedCard, true, provider.Failed, "visa", "card_declined", "Your card was declined.", "payment_intent.payment_failed"},
		{"no money", insufficientFunds, true, provider.Failed, "visa", "insufficient_funds", "Your card has insufficient funds.", "payment_intent.payment_failed"},
		{"charges declined", chargesDeclined, true, provider.Failed, "visa", "card_declined", "Your card was declined.", "payment_intent.payment_failed"},
		{"approval once", approvesOnce, true, provider.RequiresAction, "visa", "", "", "payment_intent.requires_action"},
		{"approval always", approvesAlways, true, provider.RequiresAction, "visa", "", "", "payment_intent.requires_action"},
		{"a network with no words", discover, true, provider.Succeeded, "unknown", "", "", "payment_intent.succeeded"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, s, _ := newProvider(t)
			cus := customer(t, p)
			r, err := p.Pay(context.Background(), provider.Request{
				Reference: "pay_1", Customer: cus, Amount: 1499, Currency: "USD", Description: "INV-2026-0001",
				ConfirmationToken: token(tt.number), SaveCard: tt.save, ReturnURL: "https://billing.example.test/pay",
			})
			if err != nil {
				t.Fatal(err)
			}
			if r.Status != tt.status || r.FailureCode != tt.code || r.FailureMessage != tt.message {
				t.Errorf("Pay = %s %q %q, want %s %q %q", r.Status, r.FailureCode, r.FailureMessage, tt.status, tt.code, tt.message)
			}
			if !strings.HasPrefix(r.ID, "pi_dev_") || r.Amount != 1499 || r.Currency != "usd" || r.Customer != cus || r.Reference != "pay_1" {
				t.Errorf("Pay = %+v", r)
			}
			if r.Card == nil || r.Card.Brand != tt.brand || r.Card.Last4 != tt.number[len(tt.number)-4:] ||
				r.Card.ExpMonth != 12 || r.Card.ExpYear != 2030 {
				t.Errorf("Card = %+v", r.Card)
			}
			switch tt.status {
			case provider.Succeeded:
				if r.ChargeID == "" || r.ClientSecret != "" {
					t.Errorf("a payment gone through has charge %q and secret %q", r.ChargeID, r.ClientSecret)
				}
				if tt.save != (r.PaymentMethod != "") {
					t.Errorf("saving %v, PaymentMethod = %q", tt.save, r.PaymentMethod)
				}
				if tt.save && !strings.HasPrefix(r.PaymentMethod, "pm_dev_"+tt.brand+"_"+tt.number[len(tt.number)-4:]+"_12_2030_") {
					t.Errorf("PaymentMethod = %q", r.PaymentMethod)
				}
			case provider.RequiresAction:
				if !strings.HasPrefix(r.ClientSecret, r.ID+"_secret_") || r.ChargeID != "" || r.PaymentMethod != "" {
					t.Errorf("a payment waiting for approval = %+v", r)
				}
			default:
				if r.ChargeID != "" || r.ClientSecret != "" || r.PaymentMethod != "" {
					t.Errorf("a declined payment = %+v", r)
				}
			}
			read, err := p.Payment(context.Background(), r.ID)
			if err != nil || read.Status != r.Status || read.ChargeID != r.ChargeID {
				t.Errorf("Payment = %+v, %v; want %+v", read, err, r)
			}
			// Completing it once the customer is back reads it back too: the
			// money was taken as it was approved, as Stripe takes it.
			if done, err := p.Complete(context.Background(), r.ID); err != nil || done.Status != r.Status ||
				done.ChargeID != r.ChargeID {
				t.Errorf("Complete = %+v, %v; want %+v", done, err, r)
			}
			events := s.events(t, p)
			if len(events) != 1 || events[0].Type != tt.event || events[0].Kind != provider.EventPayment ||
				events[0].PaymentID != r.ID || events[0].CustomerID != cus {
				t.Errorf("events = %+v, want one %s", events, tt.event)
			}
		})
	}
}

func TestPayWithASavedCard(t *testing.T) {
	tests := []struct {
		name, number string
		offSession   bool
		status       provider.Status
		code         string
	}{
		{"visa, nobody there", visa, true, provider.Succeeded, ""},
		{"visa, customer there", visa, false, provider.Succeeded, ""},
		{"approved once, nobody there", approvesOnce, true, provider.Succeeded, ""},
		{"approved once, customer there", approvesOnce, false, provider.Succeeded, ""},
		{"approval always, customer there", approvesAlways, false, provider.RequiresAction, ""},
		{"approval always, nobody there", approvesAlways, true, provider.Failed, provider.CodeAuthenticationRequired},
		{"charges declined", chargesDeclined, true, provider.Failed, "card_declined"},
		{"no money", insufficientFunds, true, provider.Failed, "insufficient_funds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _, _ := newProvider(t)
			cus := customer(t, p)
			pm := saved(t, p, cus, token(tt.number))
			r, err := p.Pay(context.Background(), provider.Request{
				Reference: "pay_autopay", Customer: cus, Amount: 13499, Currency: "usd",
				PaymentMethod: pm, OffSession: tt.offSession,
			})
			if err != nil {
				t.Fatal(err)
			}
			if r.Status != tt.status || r.FailureCode != tt.code {
				t.Errorf("Pay = %s %q, want %s %q", r.Status, r.FailureCode, tt.status, tt.code)
			}
			if r.PaymentMethod != pm || (tt.status == provider.Succeeded) != (r.ChargeID != "") {
				t.Errorf("Pay = %+v", r)
			}
			if tt.status == provider.Failed && r.FailureMessage == "" {
				t.Error("a declined payment says nothing the customer can be shown")
			}
		})
	}
}

func TestAnExpiredCardIsDeclined(t *testing.T) {
	p, _, c := newProvider(t)
	cus := customer(t, p)
	// Valid to the end of this month.
	pm := saved(t, p, cus, "ctok_dev_"+visa+"_12_2026")
	pay := func() provider.Result {
		t.Helper()
		r, err := p.Pay(context.Background(), provider.Request{
			Reference: "pay_" + c.now().Format("20060102"), Customer: cus, Amount: 1499, Currency: "usd",
			PaymentMethod: pm, OffSession: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := pay(); r.Status != provider.Succeeded {
		t.Fatalf("in its last month: %s %q", r.Status, r.FailureCode)
	}
	c.advance(31 * 24 * time.Hour)
	if r := pay(); r.Status != provider.Failed || r.FailureCode != "expired_card" || r.FailureMessage != "Your card has expired." {
		t.Errorf("after it expired: %s %q %q", r.Status, r.FailureCode, r.FailureMessage)
	}
}

func TestPayRefusesWhatNoProviderWouldTake(t *testing.T) {
	p, _, _ := newProvider(t)
	cus := customer(t, p)
	pm := saved(t, p, cus, token(visa))
	ok := provider.Request{Reference: "pay_x", Customer: cus, Amount: 1499, Currency: "usd", ConfirmationToken: token(visa)}
	tests := []struct {
		name   string
		change func(*provider.Request)
		want   error // a sentinel, or nil for a mistake of BillCycle's
	}{
		{"not the dev form's", func(r *provider.Request) { r.ConfirmationToken = "ctok_1NxStripe" }, provider.ErrCardDetails},
		{"no year", func(r *provider.Request) { r.ConfirmationToken = "ctok_dev_" + visa + "_12" }, provider.ErrCardDetails},
		{"wrong check digit", func(r *provider.Request) { r.ConfirmationToken = token("4242424242424241") }, provider.ErrCardDetails},
		{"letters", func(r *provider.Request) { r.ConfirmationToken = token("4242x42424242424") }, provider.ErrCardDetails},
		{"too short", func(r *provider.Request) { r.ConfirmationToken = token("42") }, provider.ErrCardDetails},
		{"month 13", func(r *provider.Request) { r.ConfirmationToken = "ctok_dev_" + visa + "_13_2030" }, provider.ErrCardDetails},
		{"signed month", func(r *provider.Request) { r.ConfirmationToken = "ctok_dev_" + visa + "_+1_2030" }, provider.ErrCardDetails},
		{"expired", func(r *provider.Request) { r.ConfirmationToken = "ctok_dev_" + visa + "_11_2026" }, provider.ErrCardDetails},
		{"a year of letters", func(r *provider.Request) { r.ConfirmationToken = "ctok_dev_" + visa + "_12_20xx" }, provider.ErrCardDetails},
		{"a saved card's ID with no year", func(r *provider.Request) {
			r.ConfirmationToken, r.PaymentMethod = "", "pm_dev_visa_4242_12_20xx_ab12"
		}, provider.ErrNotFound},
		{"another provider's customer", func(r *provider.Request) { r.Customer = "cus_QxStripe0123" }, provider.ErrNotFound},
		{"a card nobody saved", func(r *provider.Request) { r.ConfirmationToken, r.PaymentMethod = "", "pm_1NxStripe" }, provider.ErrNotFound},
		{"nothing", func(r *provider.Request) { r.Amount = 0 }, nil},
		{"no currency", func(r *provider.Request) { r.Currency = "us" }, nil},
		{"two cards", func(r *provider.Request) { r.PaymentMethod = pm }, nil},
		{"no card", func(r *provider.Request) { r.ConfirmationToken = "" }, nil},
		{"nobody there with a new card", func(r *provider.Request) { r.OffSession = true }, nil},
		{"saving with no customer", func(r *provider.Request) { r.Customer, r.SaveCard = "", true }, nil},
		{"a saved card with no customer", func(r *provider.Request) { r.Customer, r.ConfirmationToken, r.PaymentMethod = "", "", pm }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := ok
			tt.change(&req)
			_, err := p.Pay(context.Background(), req)
			switch {
			case err == nil:
				t.Fatal("taken")
			case tt.want != nil && !errors.Is(err, tt.want):
				t.Errorf("Pay = %v, want %v", err, tt.want)
			case tt.want == nil && (errors.Is(err, provider.ErrCardDetails) || errors.Is(err, provider.ErrNotFound) ||
				errors.Is(err, provider.ErrUnavailable)):
				t.Errorf("Pay = %v, want a mistake of BillCycle's, not something the customer is told", err)
			}
		})
	}
}

func TestPayIsTheSamePaymentForTheSameReference(t *testing.T) {
	p, s, _ := newProvider(t)
	cus := customer(t, p)
	req := provider.Request{Reference: "pay_once", Customer: cus, Amount: 1499, Currency: "usd", ConfirmationToken: token(visa)}
	first, err := p.Pay(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	again, err := p.Pay(context.Background(), req)
	if err != nil || again.ID != first.ID || again.ChargeID != first.ChargeID {
		t.Errorf("sent again = %+v, %v; want %+v", again, err, first)
	}
	if got := s.types(t, p); len(got) != 1 {
		t.Errorf("events = %v, want one payment", got)
	}
}

func TestSaveMethod(t *testing.T) {
	tests := []struct {
		name, number string
		status       provider.Status
		code         string
		event        string
	}{
		{"visa", visa, provider.Succeeded, "", "setup_intent.succeeded"},
		{"declined", declinedCard, provider.Failed, "card_declined", "setup_intent.setup_failed"},
		{"no money saves", insufficientFunds, provider.Succeeded, "", "setup_intent.succeeded"},
		{"charges declined saves", chargesDeclined, provider.Succeeded, "", "setup_intent.succeeded"},
		{"approval once", approvesOnce, provider.RequiresAction, "", "setup_intent.requires_action"},
		{"approval always", approvesAlways, provider.RequiresAction, "", "setup_intent.requires_action"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, s, _ := newProvider(t)
			cus := customer(t, p)
			got, err := p.SaveMethod(context.Background(), provider.SetupRequest{
				Reference: "setup_1", Customer: cus, ConfirmationToken: token(tt.number), CustomerReference: "cus_ABC",
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tt.status || got.FailureCode != tt.code || !strings.HasPrefix(got.ID, "seti_dev_") ||
				got.Customer != cus || got.CustomerReference != "cus_ABC" {
				t.Errorf("SaveCard = %+v", got)
			}
			if (tt.status == provider.Succeeded) != (got.PaymentMethod != "") ||
				(tt.status == provider.RequiresAction) != (got.ClientSecret != "") {
				t.Errorf("SaveCard = %+v", got)
			}
			if got.Card == nil || got.Card.Last4 != tt.number[len(tt.number)-4:] {
				t.Errorf("Card = %+v", got.Card)
			}
			read, err := p.Setup(context.Background(), got.ID)
			if err != nil || read.Status != got.Status || read.PaymentMethod != got.PaymentMethod {
				t.Errorf("Setup = %+v, %v", read, err)
			}
			if done, err := p.CompleteSetup(context.Background(), got.ID); err != nil || done.Status != got.Status ||
				done.PaymentMethod != got.PaymentMethod {
				t.Errorf("CompleteSetup = %+v, %v", done, err)
			}
			again, err := p.SaveMethod(context.Background(), provider.SetupRequest{
				Reference: "setup_1", Customer: cus, ConfirmationToken: token(tt.number),
			})
			if err != nil || again.ID != got.ID {
				t.Errorf("sent again = %+v, %v; want %s", again, err, got.ID)
			}
			// A card setup's event is stored and ignored, as Stripe's is: the
			// page that saved the card says so itself.
			events := s.events(t, p)
			if len(events) != 1 || events[0].Type != tt.event || events[0].Kind != "" {
				t.Errorf("events = %+v, want one %s, of no kind", events, tt.event)
			}
		})
	}
}

func TestSaveCardRefuses(t *testing.T) {
	p, _, _ := newProvider(t)
	cus := customer(t, p)
	ctx := context.Background()
	if _, err := p.SaveMethod(ctx, provider.SetupRequest{ConfirmationToken: token(visa)}); err == nil {
		t.Error("saved a card to nobody")
	}
	if _, err := p.SaveMethod(ctx, provider.SetupRequest{Customer: "cus_QxStripe0123", ConfirmationToken: token(visa)}); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("another provider's customer = %v, want ErrNotFound", err)
	}
	if _, err := p.SaveMethod(ctx, provider.SetupRequest{Customer: cus, ConfirmationToken: token("4242424242424241")}); !errors.Is(err, provider.ErrCardDetails) {
		t.Errorf("a bad number = %v, want ErrCardDetails", err)
	}
	if _, err := p.Setup(ctx, "seti_dev_nothing"); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Setup of nothing = %v, want ErrNotFound", err)
	}
}

func TestAuthenticate(t *testing.T) {
	ctx := context.Background()
	t.Run("approving a payment", func(t *testing.T) {
		p, s, _ := newProvider(t)
		cus := customer(t, p)
		r, _ := p.Pay(ctx, provider.Request{
			Reference: "pay_1", Customer: cus, Amount: 1499, Currency: "usd", ConfirmationToken: token(approvesOnce), SaveCard: true,
		})
		if err := p.Authenticate(ctx, r.ClientSecret, true); err != nil {
			t.Fatal(err)
		}
		// Delivered before Authenticate returned: not flushed here.
		s.mu.Lock()
		delivered := len(s.bodies)
		s.mu.Unlock()
		if delivered != 2 {
			t.Errorf("%d events delivered when Authenticate returned, want 2", delivered)
		}
		read, _ := p.Payment(ctx, r.ID)
		if read.Status != provider.Succeeded || read.ChargeID == "" || !strings.HasPrefix(read.PaymentMethod, "pm_dev_visa_3155_") ||
			read.ClientSecret != "" {
			t.Errorf("approved = %+v", read)
		}
		if got := s.types(t, p); strings.Join(got, ",") != "payment_intent.requires_action,payment_intent.succeeded" {
			t.Errorf("events = %v", got)
		}
		if err := p.Authenticate(ctx, r.ClientSecret, true); status(err) != http.StatusConflict {
			t.Errorf("approving twice = %v, want 409", err)
		}
	})
	t.Run("refusing a payment", func(t *testing.T) {
		p, s, _ := newProvider(t)
		cus := customer(t, p)
		r, _ := p.Pay(ctx, provider.Request{
			Reference: "pay_1", Customer: cus, Amount: 1499, Currency: "usd", ConfirmationToken: token(approvesAlways),
		})
		if err := p.Authenticate(ctx, r.ClientSecret, false); err != nil {
			t.Fatal(err)
		}
		read, _ := p.Payment(ctx, r.ID)
		if read.Status != provider.Failed || read.FailureCode != "payment_intent_authentication_failure" || read.FailureMessage == "" ||
			read.ChargeID != "" {
			t.Errorf("refused = %+v", read)
		}
		if got := s.types(t, p); strings.Join(got, ",") != "payment_intent.requires_action,payment_intent.payment_failed" {
			t.Errorf("events = %v", got)
		}
	})
	t.Run("a card being saved", func(t *testing.T) {
		p, _, _ := newProvider(t)
		cus := customer(t, p)
		for _, approve := range []bool{true, false} {
			setup, _ := p.SaveMethod(ctx, provider.SetupRequest{Customer: cus, ConfirmationToken: token(approvesAlways)})
			if err := p.Authenticate(ctx, setup.ClientSecret, approve); err != nil {
				t.Fatal(err)
			}
			read, _ := p.Setup(ctx, setup.ID)
			if approve && (read.Status != provider.Succeeded || read.PaymentMethod == "") {
				t.Errorf("approved = %+v", read)
			}
			if !approve && (read.Status != provider.Failed || read.PaymentMethod != "") {
				t.Errorf("refused = %+v", read)
			}
		}
	})
	t.Run("a secret that is not the one given", func(t *testing.T) {
		p, _, _ := newProvider(t)
		cus := customer(t, p)
		r, _ := p.Pay(ctx, provider.Request{
			Reference: "pay_1", Customer: cus, Amount: 1499, Currency: "usd", ConfirmationToken: token(approvesAlways),
		})
		for _, secret := range []string{r.ID + "_secret_guessed", "pi_dev_nothing_secret_x", "nonsense", ""} {
			if err := p.Authenticate(ctx, secret, true); status(err) != http.StatusNotFound {
				t.Errorf("Authenticate(%q) = %v, want 404", secret, err)
			}
		}
		if read, _ := p.Payment(ctx, r.ID); read.Status != provider.RequiresAction {
			t.Errorf("after the wrong secrets = %s", read.Status)
		}
	})
}

func TestACardReadsFromItsIDAfterARestart(t *testing.T) {
	ctx := context.Background()
	before, _, _ := newProvider(t)
	cus := customer(t, before)
	pm := saved(t, before, cus, "ctok_dev_"+mastercard+"_07_2029")

	after, _, _ := newProvider(t)
	got, err := after.Card(ctx, pm)
	if err != nil || got.Brand != "mastercard" || got.Last4 != "4444" || got.ExpMonth != 7 || got.ExpYear != 2029 {
		t.Errorf("Card = %+v, %v", got, err)
	}
	r, err := after.Pay(ctx, provider.Request{
		Reference: "pay_after", Customer: cus, Amount: 1499, Currency: "usd", PaymentMethod: pm, OffSession: true,
	})
	if err != nil || r.Status != provider.Succeeded {
		t.Errorf("an autopay charge after the restart = %+v, %v", r, err)
	}
	for _, id := range []string{"pm_1NxStripe", "pm_dev_visa_42_12_2030_ab", "pm_dev_visa_4242_13_2030_ab", "pm_dev__4242_12_2030_ab", "pm_dev_visa_4242_12_2030_"} {
		if _, err := after.Card(ctx, id); !errors.Is(err, provider.ErrNotFound) {
			t.Errorf("Card(%q) = %v, want ErrNotFound", id, err)
		}
	}
}

func TestRemoveMethod(t *testing.T) {
	p, _, _ := newProvider(t)
	ctx := context.Background()
	cus := customer(t, p)
	pm := saved(t, p, cus, token(visa))
	if err := p.RemoveMethod(ctx, pm); err != nil {
		t.Fatal(err)
	}
	if err := p.RemoveMethod(ctx, pm); err != nil {
		t.Errorf("removing it again = %v, want nothing to do", err)
	}
	if _, err := p.Pay(ctx, provider.Request{
		Reference: "pay_1", Customer: cus, Amount: 1499, Currency: "usd", PaymentMethod: pm, OffSession: true,
	}); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("charging a removed card = %v, want ErrNotFound", err)
	}
	if _, err := p.Card(ctx, pm); err != nil {
		t.Errorf("a removed card still reads, as at Stripe: %v", err)
	}
	if err := p.RemoveMethod(ctx, "pm_1NxStripe"); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("removing another provider's card = %v, want ErrNotFound", err)
	}
}

func TestACardSavedToAnotherCustomerIsNotCharged(t *testing.T) {
	p, _, _ := newProvider(t)
	ctx := context.Background()
	jo := customer(t, p)
	sam, _ := p.SaveCustomer(ctx, provider.Customer{Reference: "cus_sam"})
	pm := saved(t, p, jo, token(visa))
	_, err := p.Pay(ctx, provider.Request{Reference: "pay_1", Customer: sam, Amount: 1499, Currency: "usd", PaymentMethod: pm})
	if err == nil {
		t.Fatal("charged Jo's card to Sam")
	}
}

func TestCancelPayment(t *testing.T) {
	p, s, _ := newProvider(t)
	ctx := context.Background()
	cus := customer(t, p)
	waiting, _ := p.Pay(ctx, provider.Request{
		Reference: "pay_1", Customer: cus, Amount: 1499, Currency: "usd", ConfirmationToken: token(approvesAlways),
	})
	if err := p.CancelPayment(ctx, waiting.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.CancelPayment(ctx, waiting.ID); err != nil {
		t.Errorf("cancelling again = %v, want nothing to do", err)
	}
	if read, _ := p.Payment(ctx, waiting.ID); read.Status != provider.Canceled || read.ClientSecret != "" {
		t.Errorf("cancelled = %+v", read)
	}
	if err := p.Authenticate(ctx, waiting.ClientSecret, true); status(err) != http.StatusConflict {
		t.Errorf("approving a cancelled payment = %v, want 409", err)
	}
	paid, _ := p.Pay(ctx, provider.Request{Reference: "pay_2", Customer: cus, Amount: 1499, Currency: "usd", ConfirmationToken: token(visa)})
	if err := p.CancelPayment(ctx, paid.ID); err == nil {
		t.Error("cancelled a payment that went through")
	}
	if err := p.CancelPayment(ctx, "pi_dev_nothing"); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("cancelling nothing = %v, want ErrNotFound", err)
	}
	want := "payment_intent.requires_action,payment_intent.canceled,payment_intent.succeeded"
	if got := s.types(t, p); strings.Join(got, ",") != want {
		t.Errorf("events = %v, want %s", got, want)
	}
	if _, err := p.Payment(ctx, "pi_dev_nothing"); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("Payment of nothing = %v, want ErrNotFound", err)
	}
}

// TestWithNoClockItKeepsTheSystems: a provider given no clock reads the
// system's, against which a card expiring in 2030 has not, and a card the form
// gave pays with no customer to save it to.
func TestWithNoClockItKeepsTheSystems(t *testing.T) {
	ctx := context.Background()
	p := devpay.New(devpay.Options{}, testsupport.Logger())
	if err := p.Flush(ctx); err != nil {
		t.Errorf("Flush with nothing made = %v", err)
	}
	r, err := p.Pay(ctx, provider.Request{Reference: "pay_1", Amount: 1499, Currency: "usd", ConfirmationToken: token(visa)})
	if err != nil || r.Status != provider.Succeeded || r.Customer != "" {
		t.Errorf("Pay = %+v, %v", r, err)
	}
}

// TestAnEventRefusedIsLeftForTheCatchUp: an event BillCycle's intake refuses
// is not sent again, and Events still lists it, as Stripe's catch-up would
// find one it gave up on.
func TestAnEventRefusedIsLeftForTheCatchUp(t *testing.T) {
	ctx := context.Background()
	c := &clock{t: start}
	p := devpay.New(devpay.Options{Now: c.now}, testsupport.Logger())
	tries := 0
	p.Attach(func(context.Context, http.Header, []byte) error {
		tries++
		return errors.New("the intake is down")
	})
	r := paid(t, p, "pay_1", 1499)
	flush(t, p)
	if tries != 1 {
		t.Errorf("delivered %d times, want once", tries)
	}
	bodies, err := p.Events(ctx, start.Add(-time.Minute), start.Add(time.Minute))
	if err != nil || len(bodies) != 1 {
		t.Fatalf("Events = %d, %v; want the one refused", len(bodies), err)
	}
	if e, err := p.ParseEvent(bodies[0]); err != nil || e.PaymentID != r.ID {
		t.Errorf("the event = %+v, %v; want %s's", e, err, r.ID)
	}
}

func TestWhileItIsDownNothingBillCycleAsksIsAnswered(t *testing.T) {
	ctx := context.Background()
	p, s, _ := newProvider(t)
	cus := customer(t, p)
	card := saved(t, p, cus, token(visa))
	r := paid(t, p, "pay_1", 1499)
	waiting, err := p.Pay(ctx, provider.Request{
		Reference: "pay_2", Customer: cus, Amount: 500, Currency: "usd", ConfirmationToken: token(approvesOnce),
	})
	if err != nil || waiting.Status != provider.RequiresAction {
		t.Fatalf("Pay = %+v, %v", waiting, err)
	}
	flush(t, p)
	before := len(s.types(t, p))

	p.SetDown(true)
	calls := []struct {
		name string
		call func() error
	}{
		{"SaveCustomer", func() error {
			_, err := p.SaveCustomer(ctx, provider.Customer{Reference: "cus_new"})
			return err
		}},
		{"Pay", func() error {
			_, err := p.Pay(ctx, provider.Request{Reference: "pay_3", Amount: 100, Currency: "usd", ConfirmationToken: token(visa)})
			return err
		}},
		{"Payment", func() error {
			_, err := p.Payment(ctx, r.ID)
			return err
		}},
		{"Complete", func() error {
			_, err := p.Complete(ctx, r.ID)
			return err
		}},
		{"CancelPayment", func() error { return p.CancelPayment(ctx, waiting.ID) }},
		{"SaveCard", func() error {
			_, err := p.SaveMethod(ctx, provider.SetupRequest{Reference: "setup_2", Customer: cus, ConfirmationToken: token(visa)})
			return err
		}},
		{"Setup", func() error {
			_, err := p.Setup(ctx, "seti_dev_any")
			return err
		}},
		{"CompleteSetup", func() error {
			_, err := p.CompleteSetup(ctx, "seti_dev_any")
			return err
		}},
		{"Card", func() error {
			_, err := p.Card(ctx, card)
			return err
		}},
		{"RemoveMethod", func() error { return p.RemoveMethod(ctx, card) }},
		{"Refund", func() error {
			_, err := p.Refund(ctx, provider.RefundRequest{Reference: "ref_1", PaymentID: r.ID})
			return err
		}},
		{"Charge", func() error {
			_, err := p.Charge(ctx, r.ChargeID)
			return err
		}},
		{"Events", func() error {
			_, err := p.Events(ctx, start, start.Add(time.Hour))
			return err
		}},
	}
	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			if err := c.call(); !errors.Is(err, provider.ErrUnavailable) {
				t.Errorf("%s = %v, want ErrUnavailable", c.name, err)
			}
		})
	}

	// What happens at the provider itself goes on, and BillCycle is told.
	if err := p.Authenticate(ctx, waiting.ClientSecret, true); err != nil {
		t.Errorf("Authenticate while it is down = %v", err)
	}
	if err := p.Simulate(ctx, devpay.Simulation{Kind: devpay.SimulateRefund, PaymentID: r.ID, Amount: 400}); err != nil {
		t.Errorf("Simulate while it is down = %v", err)
	}
	if got := s.types(t, p)[before:]; strings.Join(got, " ") != "payment_intent.succeeded charge.refunded" {
		t.Errorf("events sent while it was down = %v", got)
	}

	// Back up, what was done meanwhile is there to read, and nothing asked
	// while it was down was done.
	p.SetDown(false)
	if res, err := p.Payment(ctx, waiting.ID); err != nil || res.Status != provider.Succeeded {
		t.Errorf("the approved payment = %+v, %v", res, err)
	}
	if ch, err := p.Charge(ctx, r.ChargeID); err != nil || ch.AmountRefunded != 400 {
		t.Errorf("the refunded charge = %+v, %v", ch, err)
	}
	if _, err := p.Card(ctx, card); err != nil {
		t.Errorf("the card asked to be removed while it was down = %v, want it still saved", err)
	}
	if _, err := p.Pay(ctx, provider.Request{Reference: "pay_4", Customer: cus, Amount: 100, Currency: "usd", PaymentMethod: card}); err != nil {
		t.Errorf("paying with the card once it is back = %v", err)
	}
}
