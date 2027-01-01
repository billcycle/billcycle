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

// Package devpaypal stands in for PayPal in development and in tests, as
// devpay stands in for Stripe: under BILLING_PROVIDER=dev a customer pays
// with PayPal through it, on a page of the server's own that plays PayPal's
// approval page, and comes back as they would from PayPal, by the return or
// cancel address BillCycle gave. Nothing leaves the server.
//
// It keeps its orders in memory, and forgets them when the server stops. What
// becomes of an order follows what the payer answers on its page: approved,
// declined by PayPal as it is captured, left pending at PayPal, or given up.
// A payer whose address begins "action@" has to act again once they are
// back, as PayPal sometimes asks. A capture is refunded through it as
// PayPal refunds one, and refunded or disputed as if in PayPal's own pages
// when asked, and its dispute decided, for the business or for the payer,
// as PayPal decides one (disputes.go). Its events are in PayPal's shape,
// under PayPal's own names, signed with a key of its own.
//
// An account is saved through the same page, agreed to or given up there,
// and paid from without it, as PayPal's vault does (vault.go). The account
// saved carries its address in its ID, so that it is still paid from after
// the server restarts.
package devpaypal

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// Name is the stand-in as stored and routed: a payment made through it is
// never taken for one of PayPal's.
const Name = "dev_paypal"

// SignatureHeader carries an event's signature.
const SignatureHeader = "Dev-PayPal-Signature"

// PagePath is where the stand-in's approval page is, under the server's own
// address, with the order's token after it.
const PagePath = "/stand-in/paypal/"

// What the payer answers on the approval page.
const (
	AnswerApprove = "approve"
	AnswerDecline = "decline"
	AnswerPending = "pending"
	AnswerCancel  = "cancel"
)

// What Simulate does to a capture PayPal left pending, as PayPal would later.
const (
	SimulateComplete = "complete"
	SimulateDeny     = "deny"
)

// DefaultPayer is the payer an approval names when none is typed.
const DefaultPayer = "payer@paypal.example"

// Options configures the stand-in.
type Options struct {
	// Now is the clock events are dated by; nil is the wall clock.
	Now func() time.Time
	// PublicURL is the server's own address, under which the approval page
	// is (PagePath).
	PublicURL string
}

// Provider is the stand-in.
type Provider struct {
	now       func() time.Time
	log       *slog.Logger
	secret    []byte
	publicURL string

	mu         sync.Mutex
	deliver    func(ctx context.Context, header http.Header, body []byte) error
	queue      []delivery
	delivering bool
	lastDone   chan struct{}
	// made is every event made, for Events.
	made []made

	orders map[string]*order
	byRef  map[string]string // a reference → its order
	// savings are the accounts being saved, by their setup tokens, and
	// savingByRef their references; removed are the accounts saved and
	// taken off since, by their payment tokens.
	savings     map[string]*saving
	savingByRef map[string]string
	removed     map[string]bool
	// refunds are the refunds made through it, by their references, as
	// PayPal's request IDs keep them.
	refunds map[string]provider.Refund
}

var _ provider.Provider = (*Provider)(nil)

// order is a payment asked for, as the stand-in keeps it.
type order struct {
	id, reference        string
	amount               int64
	currency             string
	description          string
	business             string
	returnURL, cancelURL string
	// status is PayPal's word for the order: CREATED until the payer
	// approves it, APPROVED until it is captured, then COMPLETED.
	status string
	// answer is what the payer answered on the page, and payer their
	// address.
	answer, payer string
	// capture is the money taken, once it has been: its ID, and PayPal's
	// word for where it stands, COMPLETED, PENDING or DECLINED.
	captureID, capture string
	// given are the refunds of the capture, the oldest first, and dispute
	// the payer's dispute of it, once they have disputed it.
	given   []given
	dispute *dispute
}

// New returns the stand-in. Its signing key is new each time.
func New(opts Options, log *slog.Logger) *Provider {
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Provider{
		now: now, log: log.With("component", "devpaypal"), secret: secret,
		publicURL: strings.TrimSuffix(opts.PublicURL, "/"), orders: map[string]*order{}, byRef: map[string]string{},
		refunds: map[string]provider.Refund{}, savings: map[string]*saving{}, savingByRef: map[string]string{},
		removed: map[string]bool{},
	}
}

// Name is "dev_paypal".
func (p *Provider) Name() string { return Name }

// PublishableKey is "", as PayPal's is.
func (p *Provider) PublishableKey() string { return "" }

// DashboardURL is "": there is no dashboard.
func (p *Provider) DashboardURL(string, string) string { return "" }

// Pay makes an order for the payer to approve on the stand-in's page, which
// is the result's ApproveURL, or, from an account saved (PaymentMethod), one
// paid as it is made (payFromToken). The same reference is the same order,
// as PayPal's request IDs make it. An order of an account given on the page
// without both addresses to come back to is refused, as no page could send
// the payer back; so is a payment with nobody there from no account saved,
// as PayPal's adapter refuses it.
func (p *Provider) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	switch {
	case req.Method != provider.MethodPayPal:
		return provider.Result{}, unsupported("pay by " + req.Method)
	case req.Amount <= 0 || req.Reference == "":
		return provider.Result{}, errors.New("devpaypal: an order needs a reference and an amount")
	case req.PaymentMethod == "" && req.OffSession:
		return provider.Result{}, errors.New("devpaypal: a payment with nobody there is made from an account saved")
	case req.PaymentMethod == "" && (req.ReturnURL == "" || req.CancelURL == ""):
		return provider.Result{}, errors.New("devpaypal: an order needs both addresses")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, ok := p.byRef[req.Reference]; ok {
		return p.resultOf(p.orders[id]), nil
	}
	if req.PaymentMethod != "" {
		return p.payFromToken(ctx, req)
	}
	o := &order{
		id: newID("PPDEV"), reference: req.Reference, amount: req.Amount, currency: strings.ToUpper(req.Currency),
		description: req.Description, business: req.Business, returnURL: req.ReturnURL, cancelURL: req.CancelURL,
		status: "CREATED",
	}
	p.orders[o.id], p.byRef[o.reference] = o, o.id
	return p.resultOf(o), nil
}

// Payment reads an order back.
func (p *Provider) Payment(_ context.Context, id string) (provider.Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	o, err := p.find(id)
	if err != nil {
		return provider.Result{}, err
	}
	return p.resultOf(o), nil
}

// Complete captures an approved order, as the payer answered: approved, it
// is captured and PayPal's event of it sent; declined, PayPal refuses the
// funding; pending, PayPal holds the capture until Simulate settles it. A
// payer who must act again waits, as one who never approved does. An order
// captured already is read back.
func (p *Provider) Complete(ctx context.Context, id string) (provider.Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	o, err := p.find(id)
	if err != nil {
		return provider.Result{}, err
	}
	if o.status != "APPROVED" || o.answer == "action" {
		return p.resultOf(o), nil
	}
	switch o.answer {
	case AnswerDecline:
		o.status = "DECLINED"
	case AnswerPending:
		o.status, o.captureID, o.capture = "COMPLETED", newID("CAPDEV"), "PENDING"
	default:
		o.status, o.captureID, o.capture = "COMPLETED", newID("CAPDEV"), "COMPLETED"
		p.queueCapture(ctx, paypal.EventCaptureCompleted, o)
	}
	return p.resultOf(o), nil
}

// CancelPayment does nothing, as PayPal's adapter does.
func (p *Provider) CancelPayment(context.Context, string) error { return nil }

// find is the order with id, which the caller holds the lock for.
func (p *Provider) find(id string) (*order, error) {
	o, ok := p.orders[id]
	if !ok {
		return nil, fmt.Errorf("devpaypal: order %q: %w", id, provider.ErrNotFound)
	}
	return o, nil
}

// resultOf is o as PayPal's adapter answers an order (paypal.resultOf).
func (p *Provider) resultOf(o *order) provider.Result {
	out := provider.Result{ID: o.id, Amount: o.amount, Currency: o.currency, Reference: o.reference}
	if o.status != "CREATED" {
		out.PayerEmail = o.payer
	}
	switch {
	case o.capture == "COMPLETED":
		fee := keeps(o.amount)
		out.Status, out.ChargeID = provider.Succeeded, o.captureID
		out.ProviderFee, out.ProviderFeeCurrency = &fee, o.currency
	case o.capture == "PENDING":
		out.Status, out.ChargeID = provider.Processing, o.captureID
	case o.capture == "DECLINED":
		out.Status, out.ChargeID, out.FailureCode = provider.Failed, o.captureID, "declined"
	case o.status == "DECLINED":
		out.Status, out.FailureCode = provider.Failed, "instrument_declined"
	default:
		out.Status, out.ApproveURL = provider.RequiresAction, p.publicURL+PagePath+o.id
	}
	return out
}

// What the stand-in keeps of a capture once it has completed, as PayPal
// keeps its fee: a part of the amount, in hundredths of a percent, and a
// fixed amount in the currency's smallest unit. They are PayPal's rate for a
// checkout payment in the United States, so that what PayPal kept of a
// payment can be seen, and added up, in development: of $269.10 it keeps
// $9.88.
const (
	keepsPercent = 349
	keepsFixed   = 49
)

// keeps is what the stand-in keeps of a capture of amount, rounded to the
// nearest unit.
func keeps(amount int64) int64 {
	return (amount*keepsPercent+5000)/10000 + keepsFixed
}

// Order is an order as the approval page shows it, or an account being
// saved.
type Order struct {
	Token       string
	Amount      int64
	Currency    string
	Description string
	Business    string
	// Open is whether it waits for the payer's answer still.
	Open bool
	// Saving is whether it is an account being saved, which pays nothing:
	// Amount, Currency and Description are then none.
	Saving bool
}

// Order is the order or the account being saved with token, for its
// approval page.
func (p *Provider) Order(_ context.Context, token string) (Order, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.savings[token]; ok {
		return Order{Token: s.id, Business: s.business, Open: s.status == "PAYER_ACTION_REQUIRED", Saving: true}, nil
	}
	o, err := p.find(token)
	if err != nil {
		return Order{}, forgotten(err)
	}
	return Order{
		Token: o.id, Amount: o.amount, Currency: o.currency, Description: o.description, Business: o.business,
		Open: o.status == "CREATED" || o.answer == "action",
	}, nil
}

// Approve is the payer answering the order with token on its page, as
// payer: every answer but cancel approves it, to be captured once they are
// back, and cancel leaves it as it was. It answers where the page sends the
// browser: the order's return address, with the token and the payer's ID as
// PayPal adds them, or its cancel address, with the token. An order answered
// already sends the payer back again. An account being saved is answered as
// approveSaving says.
func (p *Provider) Approve(_ context.Context, token, answer, payer string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.savings[token]; ok {
		return p.approveSaving(s, answer, payer)
	}
	o, err := p.find(token)
	if err != nil {
		return "", forgotten(err)
	}
	switch answer {
	case AnswerCancel:
		if o.status == "CREATED" {
			return withQuery(o.cancelURL, url.Values{"token": {o.id}}), nil
		}
	case AnswerApprove, AnswerDecline, AnswerPending:
		if o.status == "CREATED" || o.answer == "action" {
			o.status, o.answer, o.payer = "APPROVED", answer, strings.TrimSpace(payer)
			if o.payer == "" {
				o.payer = DefaultPayer
			}
			if strings.HasPrefix(o.payer, "action@") {
				o.answer = "action"
			}
		}
	default:
		return "", apierr.Validation("answer must be %q, %q, %q or %q.", AnswerApprove, AnswerDecline, AnswerPending,
			AnswerCancel)
	}
	return withQuery(o.returnURL, url.Values{"token": {o.id}, "PayerID": {"DEV" + o.id[5:15]}}), nil
}

// Simulate has PayPal settle a capture it left pending, as PayPal would
// later: complete it, or deny it, and send its event. The capture is named by
// its order or by itself.
func (p *Provider) Simulate(ctx context.Context, id, kind string) error {
	if kind != SimulateComplete && kind != SimulateDeny {
		return apierr.Validation("kind must be %q or %q.", SimulateComplete, SimulateDeny)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	o, ok := p.orders[id]
	if !ok {
		for _, each := range p.orders {
			if each.captureID == id {
				o = each
			}
		}
	}
	switch {
	case o == nil:
		return forgotten(fmt.Errorf("devpaypal: capture %q: %w", id, provider.ErrNotFound))
	case o.capture != "PENDING":
		return apierr.Conflict("PayPal isn't holding back a payment for that order.")
	case kind == SimulateComplete:
		o.capture = "COMPLETED"
		p.queueCapture(ctx, paypal.EventCaptureCompleted, o)
	default:
		o.capture = "DECLINED"
		p.queueCapture(ctx, paypal.EventCaptureDenied, o)
	}
	return nil
}

// forgotten is err, an order the approval page or the dashboard named and
// the stand-in does not have, as they are answered: it may have been made
// before the server last started, as the stand-in keeps none past that.
func forgotten(err error) error {
	return apierr.NotFound("PayPal's stand-in has no such order. It forgets them when the server stops.").Wrap(err)
}

// withQuery is address with q added to its query, as PayPal adds its own to
// the addresses it sends the payer back to.
func withQuery(address string, q url.Values) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	have := u.Query()
	for k, v := range q {
		have[k] = v
	}
	u.RawQuery = have.Encode()
	return u.String()
}

// unsupported is what the stand-in does not do, as PayPal's adapter does not.
func unsupported(what string) error {
	return fmt.Errorf("devpaypal: %s: %w", what, errors.ErrUnsupported)
}

// SaveCustomer is unsupported: PayPal makes its own customer for an account
// as it is saved.
func (p *Provider) SaveCustomer(context.Context, provider.Customer) (string, error) {
	return "", unsupported("save a customer")
}

// Card is unsupported.
func (p *Provider) Card(context.Context, string) (provider.Card, error) {
	return provider.Card{}, unsupported("read a saved card")
}

// newID makes an ID of PayPal's shape: capitals and digits, seventeen of
// them, starting with prefix.
func newID(prefix string) string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return (prefix + strings.ToUpper(hex.EncodeToString(buf)))[:17]
}

// sign is body's signature.
func (p *Provider) sign(body []byte) []byte {
	mac := hmac.New(sha256.New, p.secret)
	mac.Write(body)
	return mac.Sum(nil)
}
