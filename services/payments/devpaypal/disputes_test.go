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

package devpaypal_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// resources are the resources of the events the stand-in handed over since
// last asked, as sent, with what PayPal's adapter reads of each.
func (s *sent) resources(t *testing.T, p *devpaypal.Provider) ([]map[string]any, []provider.Event) {
	t.Helper()
	if err := p.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	var out []map[string]any
	for _, b := range s.body {
		var e struct {
			Resource map[string]any `json:"resource"`
		}
		if err := json.Unmarshal(b, &e); err != nil {
			t.Fatal(err)
		}
		out = append(out, e.Resource)
	}
	s.mu.Unlock()
	return out, s.events(t, p)
}

// A dispute made as if in PayPal's own pages names the capture, and holds
// it: nothing of it goes back while PayPal decides, and it is disputed once.
// It is read back with the capture, open, for all that was left of it. A
// capture PayPal holds back has taken nothing to dispute.
func TestDispute(t *testing.T) {
	p, s := stand(t)
	res := paid(t, p, s, "ref-1")
	if err := p.Dispute(t.Context(), devpaypal.Paid{Order: res.ID}); err != nil {
		t.Fatal(err)
	}
	if events := s.events(t, p); len(events) != 1 || events[0].Type != paypal.EventDisputeCreated ||
		events[0].Kind != provider.EventDisputed || events[0].ChargeID != res.ChargeID {
		t.Errorf("events %+v", events)
	}
	got, err := p.Charge(t.Context(), res.ChargeID)
	if err != nil || !got.Disputed || got.Dispute == nil || !strings.HasPrefix(got.Dispute.ID, "PP-D-") ||
		got.Dispute.Status != provider.DisputeOpen || got.Dispute.Amount != 233730 || got.Dispute.Currency != "USD" {
		t.Errorf("Charge = %+v, %v", got, err)
	}
	// PayPal took its fee for the dispute as the payer disputed, which is
	// the capture's only dispute.
	if d := got.Dispute; d == nil || d.Fee == nil || *d.Fee != 1500 || d.FeeCurrency != "USD" || d.Moves != 1 ||
		!reflect.DeepEqual(got.Disputes, []provider.Dispute{*d}) {
		t.Errorf("the dispute's fee = %+v, of %+v", d, got.Disputes)
	}
	if _, err := p.Refund(t.Context(), provider.RefundRequest{
		Reference: "PAY-1:0", ChargeID: res.ChargeID, Amount: 100, Currency: "USD",
	}); !errors.Is(err, provider.ErrNothingToRefund) {
		t.Errorf("Refund of a disputed capture = %v", err)
	}

	held := order(t, p, "ref-2")
	if _, err := p.Approve(t.Context(), held.ID, devpaypal.AnswerPending, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(t.Context(), held.ID); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		paid devpaypal.Paid
		code apierr.Code
	}{
		{"twice", devpaypal.Paid{Capture: res.ChargeID}, apierr.CodeConflict},
		{"held back", devpaypal.Paid{Order: held.ID}, apierr.CodeConflict},
		{"forgotten, of nothing left", devpaypal.Paid{Order: "PPDEVFORGOTTEN01", Capture: "CAPDEVFORGOTTEN1"},
			apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if e, ok := apierr.As(p.Dispute(t.Context(), tt.paid)); !ok || e.Code != tt.code {
				t.Errorf("Dispute = %v", e)
			}
		})
	}

	forgotten := devpaypal.Paid{Capture: "CAPDEVFORGOTTEN1", Currency: "USD", Left: 9900}
	if err := p.Dispute(t.Context(), forgotten); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Charge(t.Context(), forgotten.Capture); err != nil || !got.Disputed || got.PaymentID == "" ||
		got.Amount != 9900 || got.Dispute == nil || got.Dispute.Amount != 9900 {
		t.Errorf("Charge of one forgotten = %+v, %v", got, err)
	}
}

// PayPal decides a dispute as asked, and tells of it twice: updated, as it
// takes the dispute under review, then resolved, with how it ended, and
// for the payer, what they were given back. Each names the capture, and the
// dispute read back with the capture says how it ended. Won, the capture is
// the business's again, to refund; lost, what the payer disputed, all that
// was left after a refund given before, went back to them, which is no
// refund of the business's, and nothing is left to give.
func TestDecideDispute(t *testing.T) {
	for _, tt := range []struct {
		name     string
		before   int64
		won      bool
		status   provider.DisputeStatus
		outcome  map[string]any
		refunded int64
		left     bool
		moves    int
	}{
		{"won", 0, true, provider.DisputeWon, map[string]any{"outcome_code": "RESOLVED_SELLER_FAVOUR"}, 0, true, 1},
		{"lost", 0, false, provider.DisputeLost, map[string]any{
			"outcome_code": "RESOLVED_BUYER_FAVOUR", "amount_refunded": map[string]any{"currency_code": "USD", "value": "2337.30"},
		}, 0, false, 2},
		{"lost, after a refund", 30000, false, provider.DisputeLost, map[string]any{
			"outcome_code": "RESOLVED_BUYER_FAVOUR", "amount_refunded": map[string]any{"currency_code": "USD", "value": "2037.30"},
		}, 30000, false, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, s := stand(t)
			res := paid(t, p, s, "ref-1")
			if tt.before > 0 {
				if _, err := p.Refund(t.Context(), provider.RefundRequest{
					Reference: "PAY-1:0", ChargeID: res.ChargeID, Amount: tt.before, Currency: "USD",
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.Dispute(t.Context(), devpaypal.Paid{Order: res.ID}); err != nil {
				t.Fatal(err)
			}
			s.events(t, p)
			if err := p.DecideDispute(t.Context(), devpaypal.Paid{Capture: res.ChargeID}, tt.won); err != nil {
				t.Fatal(err)
			}
			resources, events := s.resources(t, p)
			if len(events) != 2 || events[0].Type != paypal.EventDisputeUpdated ||
				events[0].Kind != provider.EventDisputed || events[1].Type != paypal.EventDisputeResolved ||
				events[1].Kind != provider.EventDisputeClosed || events[0].ChargeID != res.ChargeID ||
				events[1].ChargeID != res.ChargeID {
				t.Fatalf("events %+v", events)
			}
			if resources[0]["status"] != "UNDER_REVIEW" || resources[0]["dispute_outcome"] != nil ||
				resources[1]["status"] != "RESOLVED" || !reflect.DeepEqual(resources[1]["dispute_outcome"], tt.outcome) ||
				resources[0]["dispute_id"] != resources[1]["dispute_id"] {
				t.Errorf("the events' disputes %v", resources)
			}

			got, err := p.Charge(t.Context(), res.ChargeID)
			want := 233730 - tt.before
			if err != nil || !got.Disputed || got.Dispute == nil || got.Dispute.Status != tt.status ||
				got.Dispute.Amount != want || got.Dispute.ID != resources[1]["dispute_id"] ||
				got.AmountRefunded != tt.refunded {
				t.Errorf("Charge = %+v (%+v), %v", got, got.Dispute, err)
			}
			// PayPal keeps its fee however the dispute ends; lost, what went
			// back to the payer moved the business's money a second time.
			if d := got.Dispute; d == nil || d.Fee == nil || *d.Fee != 1500 || d.FeeCurrency != "USD" ||
				d.Moves != tt.moves || len(got.Disputes) != 1 {
				t.Errorf("the dispute's fee = %+v, of %+v", d, got.Disputes)
			}
			_, err = p.Refund(t.Context(), provider.RefundRequest{
				Reference: "PAY-1:1", ChargeID: res.ChargeID, Amount: 100, Currency: "USD",
			})
			if (err == nil) != tt.left || err != nil && !errors.Is(err, provider.ErrNothingToRefund) {
				t.Errorf("Refund after the dispute = %v", err)
			}
		})
	}
}

// A dispute is decided once, of a capture the payer disputed: one never
// disputed, or held back, is not, and one the stand-in has forgotten since
// it was disputed, as it forgets them when the server stops, is taken to
// have been, for what is left of it, which says.
func TestDecideDisputeRefuses(t *testing.T) {
	p, s := stand(t)
	res := paid(t, p, s, "ref-1")
	held := order(t, p, "ref-2")
	if _, err := p.Approve(t.Context(), held.ID, devpaypal.AnswerPending, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Complete(t.Context(), held.ID); err != nil {
		t.Fatal(err)
	}
	decided := paid(t, p, s, "ref-3")
	if err := p.Dispute(t.Context(), devpaypal.Paid{Order: decided.ID}); err != nil {
		t.Fatal(err)
	}
	if err := p.DecideDispute(t.Context(), devpaypal.Paid{Order: decided.ID}, true); err != nil {
		t.Fatal(err)
	}
	s.events(t, p)
	for _, tt := range []struct {
		name    string
		paid    devpaypal.Paid
		code    apierr.Code
		message string
	}{
		{"never disputed", devpaypal.Paid{Order: res.ID}, apierr.CodeConflict, "That payment isn't disputed."},
		{"held back", devpaypal.Paid{Order: held.ID}, apierr.CodeConflict, "That payment isn't disputed."},
		{"decided", devpaypal.Paid{Capture: decided.ChargeID}, apierr.CodeConflict,
			"That payment's dispute has been decided already."},
		{"forgotten, of nothing left", devpaypal.Paid{Order: "PPDEVFORGOTTEN01", Capture: "CAPDEVFORGOTTEN1"},
			apierr.CodeNotFound, "PayPal's stand-in doesn't remember that payment. Say what is left of it."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e, ok := apierr.As(p.DecideDispute(t.Context(), tt.paid, false))
			if !ok || e.Code != tt.code || e.Message != tt.message {
				t.Errorf("DecideDispute = %v", e)
			}
		})
	}
	if e, ok := apierr.As(p.Dispute(t.Context(), devpaypal.Paid{Order: decided.ID})); !ok ||
		e.Message != "That payment's dispute has been decided already." {
		t.Errorf("Dispute of one decided = %v", e)
	}
	if events := s.events(t, p); len(events) != 0 {
		t.Errorf("refused, the stand-in told of %+v", events)
	}

	forgotten := devpaypal.Paid{Order: "PPDEVFORGOTTEN01", Capture: "CAPDEVFORGOTTEN1", Currency: "usd", Left: 9900}
	if err := p.DecideDispute(t.Context(), forgotten, false); err != nil {
		t.Fatal(err)
	}
	if events := s.events(t, p); len(events) != 2 || events[1].Type != paypal.EventDisputeResolved ||
		events[1].ChargeID != forgotten.Capture {
		t.Errorf("events %+v", events)
	}
	got, err := p.Charge(t.Context(), forgotten.Capture)
	if err != nil || got.PaymentID != forgotten.Order || got.Dispute == nil ||
		got.Dispute.Status != provider.DisputeLost || got.Dispute.Amount != 9900 || got.Dispute.Currency != "USD" {
		t.Errorf("Charge of one forgotten = %+v, %v", got, err)
	}
}
