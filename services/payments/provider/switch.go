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

package provider

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

// Switch is a payment provider in force, one for each the server takes
// payments through. The settings change it while the server runs: a new
// Stripe key is a new provider, set here, and the next request goes through
// it with no restart.
//
// Its name never changes, as payments and events are stored and routed by it.
// Until a provider is set, which for Stripe is until its keys are, every call
// answers ErrUnavailable: nothing is paid online or charged, autopay waits,
// and the provider's payment events are told to come back later rather than
// refused.
type Switch struct {
	name string
	cur  atomic.Pointer[providerBox]
}

// providerBox lets a nil Provider be stored.
type providerBox struct{ p Provider }

var _ Provider = (*Switch)(nil)

// NewSwitch returns a switch for the provider called name, with p in force;
// nil is none yet.
func NewSwitch(name string, p Provider) *Switch {
	s := &Switch{name: name}
	s.Set(p)
	return s
}

// Set puts p in force from the next call; nil takes the provider out.
func (s *Switch) Set(p Provider) { s.cur.Store(&providerBox{p: p}) }

// Ready reports whether there is a provider in force.
func (s *Switch) Ready() bool { return s.cur.Load().p != nil }

func (s *Switch) get() (Provider, error) {
	if p := s.cur.Load().p; p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("%w: payments are not set up on this server yet", ErrUnavailable)
}

// Name is the provider as it is stored and routed, set up or not.
func (s *Switch) Name() string { return s.name }

// PublishableKey is the provider's, or "" with none.
func (s *Switch) PublishableKey() string {
	p, err := s.get()
	if err != nil {
		return ""
	}
	return p.PublishableKey()
}

// SaveCustomer makes or updates the provider's customer.
func (s *Switch) SaveCustomer(ctx context.Context, c Customer) (string, error) {
	p, err := s.get()
	if err != nil {
		return "", err
	}
	return p.SaveCustomer(ctx, c)
}

// Pay makes a payment.
func (s *Switch) Pay(ctx context.Context, req Request) (Result, error) {
	p, err := s.get()
	if err != nil {
		return Result{}, err
	}
	return p.Pay(ctx, req)
}

// Payment reads a payment.
func (s *Switch) Payment(ctx context.Context, id string) (Result, error) {
	p, err := s.get()
	if err != nil {
		return Result{}, err
	}
	return p.Payment(ctx, id)
}

// Complete finishes a payment the customer approved.
func (s *Switch) Complete(ctx context.Context, id string) (Result, error) {
	p, err := s.get()
	if err != nil {
		return Result{}, err
	}
	return p.Complete(ctx, id)
}

// CancelPayment gives up a payment.
func (s *Switch) CancelPayment(ctx context.Context, id string) error {
	p, err := s.get()
	if err != nil {
		return err
	}
	return p.CancelPayment(ctx, id)
}

// SaveMethod saves a card or a bank account.
func (s *Switch) SaveMethod(ctx context.Context, req SetupRequest) (Setup, error) {
	p, err := s.get()
	if err != nil {
		return Setup{}, err
	}
	return p.SaveMethod(ctx, req)
}

// Setup reads a card or a bank account being saved.
func (s *Switch) Setup(ctx context.Context, id string) (Setup, error) {
	p, err := s.get()
	if err != nil {
		return Setup{}, err
	}
	return p.Setup(ctx, id)
}

// CompleteSetup finishes saving what the customer approved.
func (s *Switch) CompleteSetup(ctx context.Context, id string) (Setup, error) {
	p, err := s.get()
	if err != nil {
		return Setup{}, err
	}
	return p.CompleteSetup(ctx, id)
}

// Card reads a saved card.
func (s *Switch) Card(ctx context.Context, paymentMethodID string) (Card, error) {
	p, err := s.get()
	if err != nil {
		return Card{}, err
	}
	return p.Card(ctx, paymentMethodID)
}

// RemoveMethod takes a saved card or bank account off its customer.
func (s *Switch) RemoveMethod(ctx context.Context, paymentMethodID string) error {
	p, err := s.get()
	if err != nil {
		return err
	}
	return p.RemoveMethod(ctx, paymentMethodID)
}

// Refund gives money back.
func (s *Switch) Refund(ctx context.Context, req RefundRequest) (Refund, error) {
	p, err := s.get()
	if err != nil {
		return Refund{}, err
	}
	return p.Refund(ctx, req)
}

// Charge reads a charge.
func (s *Switch) Charge(ctx context.Context, id string) (Charge, error) {
	p, err := s.get()
	if err != nil {
		return Charge{}, err
	}
	return p.Charge(ctx, id)
}

// VerifyWebhook checks a payment event's signature. With no provider it
// answers ErrUnavailable, which the intake turns into a 503: the provider
// sends the event again later, by when there may be a secret to check it
// with.
func (s *Switch) VerifyWebhook(ctx context.Context, header http.Header, body []byte) error {
	p, err := s.get()
	if err != nil {
		return err
	}
	return p.VerifyWebhook(ctx, header, body)
}

// ParseEvent reads a verified payment event.
func (s *Switch) ParseEvent(body []byte) (Event, error) {
	p, err := s.get()
	if err != nil {
		return Event{}, err
	}
	return p.ParseEvent(body)
}

// Events lists the provider's events in a window.
func (s *Switch) Events(ctx context.Context, since, until time.Time) ([][]byte, error) {
	p, err := s.get()
	if err != nil {
		return nil, err
	}
	return p.Events(ctx, since, until)
}

// DashboardURL links to the provider's dashboard, or "" with no provider.
func (s *Switch) DashboardURL(kind, id string) string {
	p, err := s.get()
	if err != nil {
		return ""
	}
	return p.DashboardURL(kind, id)
}
