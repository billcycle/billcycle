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

package devpaypal

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// What the stand-in's IDs begin with: a setup token's, an account being
// saved, and a payment token's, an account saved, which carries the
// account's address after it (tokenID).
const (
	prefixSetup = "STDEV"
	prefixToken = "PTDEV"
)

// maxPayer is the longest address a payment token's ID carries, so that the
// ID, written in base64 after its prefix, is of the shape of PayPal's IDs,
// 128 characters at most, which PayPal's adapter reads an event's by. An
// address typed longer is cut there.
const maxPayer = 84

// saving is an account being saved, as the stand-in keeps it.
type saving struct {
	id, reference        string
	business             string
	returnURL, cancelURL string
	// status is PayPal's word for the setup token: PAYER_ACTION_REQUIRED
	// until the payer agrees, APPROVED once they have, then VAULTED once
	// the account is saved.
	status string
	// answer is what the payer answered on the page, and payer their
	// address.
	answer, payer string
	// token is the account saved, once it is, and customer PayPal's
	// customer it is saved to, made with it.
	token, customer string
}

// SaveMethod makes a setup token for the payer to agree to on the stand-in's
// page, which is the setup's ApproveURL, as PayPal's adapter answers one.
// The same reference is the same setup token, as PayPal's request IDs make
// it. One without both addresses to come back to is refused, as no page
// could send the payer back.
func (p *Provider) SaveMethod(_ context.Context, req provider.SetupRequest) (provider.Setup, error) {
	switch {
	case req.Method != provider.MethodPayPal:
		return provider.Setup{}, unsupported("save a " + req.Method)
	case req.Reference == "" || req.ReturnURL == "" || req.CancelURL == "":
		return provider.Setup{}, errors.New("devpaypal: a saving needs a reference and both addresses")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, ok := p.savingByRef[req.Reference]; ok {
		return p.setupOf(p.savings[id]), nil
	}
	s := &saving{
		id: newID(prefixSetup), reference: req.Reference, business: req.Business, returnURL: req.ReturnURL,
		cancelURL: req.CancelURL, status: "PAYER_ACTION_REQUIRED",
	}
	p.savings[s.id], p.savingByRef[s.reference] = s, s.id
	return p.setupOf(s), nil
}

// Setup reads a setup token back.
func (p *Provider) Setup(_ context.Context, id string) (provider.Setup, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.findSaving(id)
	if err != nil {
		return provider.Setup{}, err
	}
	return p.setupOf(s), nil
}

// CompleteSetup saves the account the payer agreed to, as the payer
// answered: agreed, the account is saved, with PayPal's event of it, and
// answered with its address and PayPal's customer; declined, PayPal refuses
// to save it, which is a saving that failed, as at PayPal. One the payer has
// yet to answer waits; one saved already answers the same account.
func (p *Provider) CompleteSetup(ctx context.Context, id string) (provider.Setup, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, err := p.findSaving(id)
	if err != nil {
		return provider.Setup{}, err
	}
	if s.status == "APPROVED" && s.answer == AnswerDecline {
		out := p.setupOf(s)
		out.Status, out.FailureCode = provider.Failed, "instrument_declined"
		return out, nil
	}
	if s.status == "APPROVED" {
		s.status, s.token, s.customer = "VAULTED", tokenID(s.payer), newID("CUSTDEV")
		p.queueToken(ctx, paypal.EventTokenCreated, s.token, s.customer)
	}
	return p.setupOf(s), nil
}

// RemoveMethod deletes an account saved, so that it is never charged again,
// and tells BillCycle so with PayPal's event. Taking one off twice does
// nothing the second time, as the card stand-in's does.
//
// Called from outside BillCycle, by the development dashboard or a test, it
// is the payer taking the business off their PayPal account, in PayPal's
// own settings.
func (p *Provider) RemoveMethod(ctx context.Context, paymentMethodID string) error {
	if _, err := readTokenID(paymentMethodID); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.removed[paymentMethodID] {
		return nil
	}
	p.removed[paymentMethodID] = true
	customer := ""
	for _, s := range p.savings {
		if s.token == paymentMethodID {
			customer = s.customer
		}
	}
	p.queueToken(ctx, paypal.EventTokenDeleted, paymentMethodID, customer)
	return nil
}

// payFromToken is an order paid from the account saved as req's
// PaymentMethod, as PayPal makes one, which the caller holds the lock for:
// the money is taken as it is made, with PayPal's event, but an account
// whose address begins "declined@" is refused, as PayPal refuses its
// funding, with no order made, and one whose address begins "action@" waits
// for its payer on the stand-in's page all the same, as PayPal may ask. With
// nobody there to act on the page, as autopay pays, that one fails at once
// instead, as PayPal's adapter answers it, with no order made either.
func (p *Provider) payFromToken(ctx context.Context, req provider.Request) (provider.Result, error) {
	payer, err := readTokenID(req.PaymentMethod)
	if err != nil {
		return provider.Result{}, err
	}
	if p.removed[req.PaymentMethod] {
		return provider.Result{}, fmt.Errorf("devpaypal: payment token %q was removed: %w", req.PaymentMethod,
			provider.ErrNotFound)
	}
	failed := provider.Result{
		Status: provider.Failed, Reference: req.Reference, Amount: req.Amount, Currency: strings.ToUpper(req.Currency),
	}
	switch {
	case strings.HasPrefix(payer, "declined@"):
		failed.FailureCode = "instrument_declined"
		return failed, nil
	case strings.HasPrefix(payer, "action@") && req.OffSession:
		failed.FailureCode = provider.CodeAuthenticationRequired
		return failed, nil
	}
	o := &order{
		id: newID("PPDEV"), reference: req.Reference, amount: req.Amount, currency: strings.ToUpper(req.Currency),
		description: req.Description, business: req.Business, returnURL: req.ReturnURL, cancelURL: req.CancelURL,
		status: "CREATED",
	}
	if !strings.HasPrefix(payer, "action@") {
		o.status, o.answer, o.payer = "COMPLETED", AnswerApprove, payer
		o.captureID, o.capture = newID("CAPDEV"), "COMPLETED"
		p.queueCapture(ctx, paypal.EventCaptureCompleted, o)
	}
	p.orders[o.id], p.byRef[o.reference] = o, o.id
	return p.resultOf(o), nil
}

// findSaving is the setup token with id, which the caller holds the lock
// for.
func (p *Provider) findSaving(id string) (*saving, error) {
	s, ok := p.savings[id]
	if !ok {
		return nil, fmt.Errorf("devpaypal: setup token %q: %w", id, provider.ErrNotFound)
	}
	return s, nil
}

// setupOf is s as PayPal's adapter answers a setup token, and the account
// saved of it, once it is.
func (p *Provider) setupOf(s *saving) provider.Setup {
	out := provider.Setup{ID: s.id, Customer: s.customer}
	switch s.status {
	case "VAULTED":
		out.Status, out.PaymentMethod, out.PayerEmail = provider.Succeeded, s.token, s.payer
	case "APPROVED":
		out.Status = provider.Processing
	default:
		out.Status, out.ApproveURL = provider.RequiresAction, p.publicURL+PagePath+s.id
	}
	return out
}

// approveSaving is the payer answering setup token s on its page, which the
// caller holds the lock for, as Approve is for an order: approve or decline
// is agreeing on the page, PayPal's refusal to save it coming once they are
// back, and cancel leaves it as it was. A setup token answered already sends
// the payer back again.
func (p *Provider) approveSaving(s *saving, answer, payer string) (string, error) {
	switch answer {
	case AnswerCancel:
		if s.status == "PAYER_ACTION_REQUIRED" {
			return withQuery(s.cancelURL, url.Values{"approval_token_id": {s.id}}), nil
		}
	case AnswerApprove, AnswerDecline:
		if s.status == "PAYER_ACTION_REQUIRED" {
			s.status, s.answer, s.payer = "APPROVED", answer, strings.TrimSpace(payer)
			if s.payer == "" {
				s.payer = DefaultPayer
			}
			if len(s.payer) > maxPayer {
				s.payer = s.payer[:maxPayer]
			}
		}
	default:
		return "", apierr.Validation("answer must be %q, %q or %q to save an account.", AnswerApprove, AnswerDecline,
			AnswerCancel)
	}
	return withQuery(s.returnURL, url.Values{"approval_token_id": {s.id}}), nil
}

// tokenID makes a payment token's ID:
//
//	PTDEV<8 hex>-<the address, in base64 for URLs>
//
// The address is in the ID itself, so that an account saved before the
// server restarted can still be paid from and shown: BillCycle keeps the ID,
// and the stand-in's memory does not last. The address is cut to maxPayer
// as the payer answers (approveSaving).
func tokenID(payer string) string {
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	return prefixToken + strings.ToUpper(hex.EncodeToString(buf)) + "-" +
		base64.RawURLEncoding.EncodeToString([]byte(payer))
}

// readTokenID reads the address a payment token's ID carries back.
func readTokenID(id string) (string, error) {
	unknown := fmt.Errorf("devpaypal: payment token %q: %w", id, provider.ErrNotFound)
	rest, ok := strings.CutPrefix(id, prefixToken)
	if !ok || len(rest) < 10 || rest[8] != '-' {
		return "", unknown
	}
	if _, err := hex.DecodeString(rest[:8]); err != nil {
		return "", unknown
	}
	payer, err := base64.RawURLEncoding.DecodeString(rest[9:])
	if err != nil {
		return "", unknown
	}
	return string(payer), nil
}
