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

package payments_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// disputesAs is the provider's word that a charge's disputes are ds, the
// latest last, whatever the stand-in says.
func disputesAs(ds ...provider.Dispute) func(provider.Charge) provider.Charge {
	return func(ch provider.Charge) provider.Charge {
		latest := ds[len(ds)-1]
		ch.Dispute, ch.Disputes, ch.Disputed = &latest, ds, true
		return ch
	}
}

// costing is a dispute of id standing at status, which the provider kept fee
// for, in currency, read from moves movements of money; a fee of -1 is one
// it does not say.
func costing(id string, status provider.DisputeStatus, fee int64, currency string, moves int) provider.Dispute {
	d := provider.Dispute{ID: id, Amount: soonerPaid + soonerFee, Currency: "usd", Status: status,
		FeeCurrency: currency, Moves: moves}
	if fee >= 0 {
		d.Fee = &fee
	}
	return d
}

// keptFor fails the test unless what is recorded on p as what the provider
// kept for its disputes is fee, in currency, read from moves movements: a
// fee of -1 is none recorded.
func (w *world) keptFor(t *testing.T, p models.Payment, fee int64, currency string, moves int) {
	t.Helper()
	got := w.payment(t, p.ID)
	recorded := int64(-1)
	if got.DisputeFee != nil {
		recorded = *got.DisputeFee
	}
	if recorded != fee || got.DisputeFeeCurrency != currency || got.DisputeFeeMoves != moves {
		t.Errorf("recorded for its disputes: %d %q from %d moves; want %d %q from %d", recorded,
			got.DisputeFeeCurrency, got.DisputeFeeMoves, fee, currency, moves)
	}
}

// toldCosting has prov tell of p's disputes standing as ds say, by the event
// of the latest's status, named n apart from the others, and applies it.
func toldCosting(t *testing.T, w *world, prov online, p models.Payment, n int, ds ...provider.Dispute) {
	t.Helper()
	prov.chargeAs = disputesAs(ds...)
	kind, typ := provider.EventDisputeClosed, "charge.dispute.closed"
	if ds[len(ds)-1].Status == provider.DisputeOpen {
		kind, typ = provider.EventDisputed, "charge.dispute.created"
	}
	tell(t, w, prov, provider.Event{
		ID: fmt.Sprintf("evt_costing_%d", n), Type: typ, Kind: kind, ChargeID: p.ProviderCharge,
		PaymentID: p.ProviderPayment,
	})
	apply(t, paying(t, w, prov), 1)
}

// What the stand-in kept for a chargeback is recorded on its payment as its
// events come: the fee taken with the money as the dispute opens, kept as
// it is lost, and kept still, with the money reinstated, as the loss is
// undone later. Each event read the dispute afresh, and replayed, reads it
// again to the same end.
func TestADisputesFeeIsRecordedOnItsPayment(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, p := disputedOnline(t, w, prov, box)
	w.keptFor(t, p, 1500, "USD", 1)
	simulate(t, prov, p, devpay.SimulateDisputeLost)
	box.takeIn(t, prov, svc, "charge.dispute.closed")
	apply(t, svc, 1)
	w.keptFor(t, p, 1500, "USD", 1)
	simulate(t, prov, p, devpay.SimulateDisputeReversed)
	box.takeIn(t, prov, svc, "charge.dispute.funds_reinstated")
	apply(t, svc, 1)
	w.keptFor(t, p, 1500, "USD", 2)
	for _, e := range w.events(t) {
		if e.EventType == "charge.dispute.created" {
			w.waitAgain(t, e)
		}
	}
	apply(t, svc, 1)
	w.keptFor(t, p, 1500, "USD", 2)
	if got := w.payment(t, p.ID); got.Status != models.PaymentSucceeded || got.ProviderFee != nil {
		t.Errorf("the payment is %+v; want it as it came in, its own fee not taken for the dispute's", got)
	}
}

// An inquiry moves no money, and records nothing; escalated, the chargeback
// it became is a dispute of its own, whose fee is recorded once, however
// often either is read.
func TestAnInquiryEscalatedIsChargedForOnce(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, _, p := paidOnline(t, w, prov)
	simulate(t, prov, p, devpay.SimulateInquiry)
	box.takeIn(t, prov, svc, "charge.dispute.created")
	apply(t, svc, 1)
	if got := w.payment(t, p.ID); got.Status != models.PaymentDisputed {
		t.Fatalf("asked about, the payment is %s", got.Status)
	}
	w.keptFor(t, p, -1, "", 0)
	simulate(t, prov, p, devpay.SimulateDispute)
	box.takeIn(t, prov, svc, "charge.dispute.created")
	apply(t, svc, 1)
	w.keptFor(t, p, 1500, "USD", 1)
	for _, e := range w.events(t) {
		w.waitAgain(t, e)
	}
	pass, err := svc.ApplyEvents(t.Context())
	if err != nil || pass.Tried == 0 {
		t.Fatalf("ApplyEvents = %+v, %v", pass, err)
	}
	w.keptFor(t, p, 1500, "USD", 1)
}

// Each read replaces what an earlier one recorded, so that a fee given back
// as a dispute is won leaves what is left; one with fewer movements than
// were recorded is older, read before another instance recorded a later
// one, or brought late, and is left out, so that every order of events ends
// the same. Every dispute's fee counts once, added up; fees in two
// currencies, or a dispute that moved money and says no fee, cannot be
// added up and leave what was recorded; a fee said without its currency is
// in the payment's; and disputes that moved no money record nothing.
func TestWhatADisputesFeeComesTo(t *testing.T) {
	open, won := provider.DisputeOpen, provider.DisputeWon
	for _, tt := range []struct {
		name  string
		reads [][]provider.Dispute
		fee   int64
		cur   string
		moves int
	}{
		{"given back as it is won", [][]provider.Dispute{
			{costing("du_1", open, 17500, "mxn", 1)},
			{costing("du_1", won, 0, "mxn", 2)},
		}, 0, "MXN", 2},
		{"an older read after a later one", [][]provider.Dispute{
			{costing("du_1", won, 0, "mxn", 2)},
			{costing("du_1", open, 17500, "mxn", 1)},
		}, 0, "MXN", 2},
		{"the same read again", [][]provider.Dispute{
			{costing("du_1", open, 1500, "usd", 1)},
			{costing("du_1", open, 1500, "usd", 1)},
		}, 1500, "USD", 1},
		{"two disputes, each counted once", [][]provider.Dispute{
			{costing("du_1", won, 1500, "usd", 2), costing("du_2", open, 2000, "usd", 1)},
			{costing("du_1", won, 1500, "usd", 2), costing("du_2", open, 2000, "usd", 1)},
		}, 3500, "USD", 3},
		{"in two currencies", [][]provider.Dispute{
			{costing("du_1", won, 1500, "usd", 2)},
			{costing("du_1", won, 1500, "usd", 2), costing("du_2", open, 2000, "eur", 1)},
		}, 1500, "USD", 2},
		{"money moved, and no fee said", [][]provider.Dispute{
			{costing("du_1", open, 1500, "usd", 1)},
			{costing("du_1", won, -1, "usd", 2)},
		}, 1500, "USD", 1},
		{"no currency said", [][]provider.Dispute{
			{costing("du_1", open, 1500, "", 1)},
		}, 1500, "USD", 1},
		{"no money moved", [][]provider.Dispute{
			{costing("du_1", open, -1, "", 0)},
			{costing("du_1", provider.DisputeInquiryClosed, -1, "", 0)},
		}, -1, "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			_, _, _, p := paidOnline(t, w, prov)
			for i, read := range tt.reads {
				toldCosting(t, w, prov, p, i, read...)
			}
			w.keptFor(t, p, tt.fee, tt.cur, tt.moves)
			if e := w.latestEvent(t); e.Status != models.EventProcessed {
				t.Errorf("the last event came to %+v", e)
			}
		})
	}
}

// Two instances apply two events of a dispute at once: while one reads the
// dispute back, as it opened, the other reads it won, its fee given back,
// and records that. The first applies its older read after, and leaves the
// later as it is.
func TestADisputesFeeReadByTwoInstances(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	_, _, _, p := paidOnline(t, w, prov)
	for i, typ := range []string{"charge.dispute.created", "charge.dispute.closed"} {
		kind := provider.EventDisputed
		if i == 1 {
			kind = provider.EventDisputeClosed
		}
		tell(t, w, prov, provider.Event{
			ID: fmt.Sprintf("evt_both_%d", i), Type: typ, Kind: kind, ChargeID: p.ProviderCharge,
			PaymentID: p.ProviderPayment,
		})
	}
	var (
		once  sync.Once
		other payments.EventsPass
		err   error
	)
	later := prov
	later.chargeAs = disputesAs(costing("du_1", provider.DisputeWon, 0, "mxn", 2))
	slow := prov
	slow.chargeAs = disputesAs(costing("du_1", provider.DisputeOpen, 17500, "mxn", 1))
	slow.chargeReading = func() {
		once.Do(func() { other, err = paying(t, w, later).ApplyEvents(t.Context()) })
	}
	apply(t, paying(t, w, slow), 1)
	if err != nil || other.Tried != 1 {
		t.Fatalf("the other instance's look = %+v, %v", other, err)
	}
	w.keptFor(t, p, 0, "MXN", 2)
	for _, e := range w.events(t) {
		if e.Status != models.EventProcessed || e.Attempts != 1 {
			t.Errorf("%s came to %+v", e.EventType, e)
		}
	}
}

// With the database failing as the fee is recorded, the event waits to be
// tried again, and nothing of it is recorded.
func TestADisputesFeeWhenTheDatabaseFails(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	_, _, _, p := paidOnline(t, w, prov)
	// The dispute marks the payment disputed first, and the fee is the
	// payment's second update.
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "payments", After: 1})
	toldCosting(t, w, prov, p, 0, costing("du_1", provider.DisputeOpen, 1500, "usd", 1))
	if e := w.latestEvent(t); e.Status != models.EventPending ||
		!strings.Contains(e.LastError, "record what the provider kept for the disputes of PAY-2026-0001") {
		t.Errorf("the event came to %+v", e)
	}
	w.keptFor(t, p, -1, "", 0)
	if got := w.payment(t, p.ID); got.Status != models.PaymentSucceeded {
		t.Errorf("the payment is %s; want nothing of the event kept", got.Status)
	}
}
