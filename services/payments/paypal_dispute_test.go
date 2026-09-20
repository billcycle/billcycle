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
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// readingPal is PayPal's stand-in as a test has it read a capture back:
// reading is what happens meanwhile, and chargeAs what it answers in place
// of the stand-in's answer, where the test says.
type readingPal struct {
	*devpaypal.Provider
	reading  func()
	chargeAs func(provider.Charge) provider.Charge
}

func (r readingPal) Charge(ctx context.Context, id string) (provider.Charge, error) {
	if r.reading != nil {
		r.reading()
	}
	ch, err := r.Provider.Charge(ctx, id)
	if err != nil || r.chargeAs == nil {
		return ch, err
	}
	return r.chargeAs(ch), nil
}

// instance is another server sharing p's database, which reads PayPal's
// captures back through pal.
func (p *palWorld) instance(t *testing.T, pal readingPal) *payments.Service {
	t.Helper()
	return p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, pal), payPage)
}

// received takes in the events PayPal's stand-in sent, in the order sent or
// the other way round, as PayPal does not promise its order, and applies
// none of them.
func (p *palWorld) received(t *testing.T, reversed bool) {
	t.Helper()
	if err := p.pal.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.sent.mu.Lock()
	header, body := p.sent.header, p.sent.body
	p.sent.header, p.sent.body = nil, nil
	p.sent.mu.Unlock()
	if reversed {
		slices.Reverse(header)
		slices.Reverse(body)
	}
	for i := range body {
		if err := p.svc.Receive(t.Context(), devpaypal.Name, header[i], bytes.NewReader(body[i])); err != nil {
			t.Fatal(err)
		}
	}
}

// decided is Harbor's payment of INV-2026-0406 with PayPal, of which PayPal
// gave back before first, at the business's word in PayPal's pages, and
// which the payer then disputed with PayPal, and PayPal decided, for the
// business when won; with the invoice as it stood before the dispute.
// PayPal's event of the dispute is taken in and applied as it comes when
// told is set; otherwise it waits with those of the decision, which wait
// either way, for the test to take in (received).
func (p *palWorld) decided(t *testing.T, before int64, won, told bool) (models.Payment, models.Invoice) {
	t.Helper()
	pay := p.paid(t)
	if before > 0 {
		if err := p.pal.RefundAtPayPal(t.Context(), atPayPal(pay, pay.Gross()), before); err != nil {
			t.Fatal(err)
		}
		p.events(t)
	}
	was := p.soonerOf(t)
	if err := p.pal.Dispute(t.Context(), atPayPal(pay, pay.Gross()-before)); err != nil {
		t.Fatal(err)
	}
	if told {
		p.events(t)
		if got := p.payment(t, pay.ID); got.Status != models.PaymentDisputed {
			t.Fatalf("disputed, the payment is %s", got.Status)
		}
	}
	if err := p.pal.DecideDispute(t.Context(), atPayPal(pay, pay.Gross()-before), won); err != nil {
		t.Fatal(err)
	}
	return pay, was
}

// soonerOf is INV-2026-0406 as it stands.
func (p *palWorld) soonerOf(t *testing.T) models.Invoice {
	t.Helper()
	var out models.Invoice
	if err := p.db.Where("number = ?", "INV-2026-0406").Take(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// endedAs checks that the dispute of pay, of which before went back first,
// ended as a dispute decided by a card holder's bank ends (TestADisputeWon,
// TestADisputeLost): won, the payment stands as it did, with the trail's
// one entry, by PayPal's stand-in, that says so, and its invoice as it was;
// lost, what was left of it, its PayPal fee with it, went back to the payer
// in one refund, by PayPal's stand-in, for the dispute PayPal names, its
// invoice is owed in full again, and Home lists it lost. Neither is
// disputed any more, nor listed so.
func (p *palWorld) endedAs(t *testing.T, pay models.Payment, before int64, won bool, was models.Invoice) {
	t.Helper()
	earlier := 0
	if before > 0 {
		earlier = 1
	}
	got, refunds, trail := p.payment(t, pay.ID), p.refundsOf(t, pay), p.trailOf(t, payments.ActionDisputeWon)
	disputed, err := p.svc.Disputed(t.Context(), p.clock.AddDate(0, 0, -21))
	if err != nil {
		t.Fatal(err)
	}
	lostListed, err := p.svc.LostDisputes(t.Context(), "2026-11-17")
	if err != nil {
		t.Fatal(err)
	}
	if len(disputed) != 0 {
		t.Errorf("Home lists %+v disputed", disputed)
	}
	sooner := p.soonerOf(t)
	if won {
		status := models.PaymentSucceeded
		if before > 0 {
			status = models.PaymentPartRefunded
		}
		d := map[string]any{}
		if len(trail) == 1 {
			d = detailsOf(t, trail[0])
		}
		if id, _ := d["dispute"].(string); got.Status != status || len(trail) != 1 ||
			trail[0].ActorName != "PayPal stand-in" || !strings.HasPrefix(id, "PP-D-") || d["now"] != status ||
			d["provider"] != devpaypal.Name || d["method"] != models.MethodPayPal {
			t.Errorf("the payment is %s, and the trail says %+v %v", got.Status, trail, d)
		}
		if len(refunds) != earlier || len(lostListed) != 0 || sooner.Status != was.Status ||
			sooner.AmountPaid != was.AmountPaid {
			t.Errorf("refunds %+v; Home lists %+v lost; the invoice is %s, paid %d", refunds, lostListed, sooner.Status,
				sooner.AmountPaid)
		}
		return
	}
	taken := pay.Gross() - before
	if got.Status != models.PaymentRefunded || len(trail) != 0 || len(refunds) == 0 {
		t.Fatalf("the payment is %s, with refunds %+v, and the trail says %+v", got.Status, refunds, trail)
	}
	lost := refunds[len(refunds)-1]
	if len(refunds) != 1+earlier || lost.Amount != taken || lost.Reason != models.RefundDisputeLost ||
		lost.RefundedBy != "PayPal stand-in" || !strings.HasPrefix(lost.ProviderRefund, "PP-D-") ||
		lost.Fee != pay.Fee-refundsFee(refunds[:len(refunds)-1]) {
		t.Errorf("the dispute's refund is %+v, of %+v", lost, refunds)
	}
	if len(lostListed) != 1 || lostListed[0].Number != pay.Number || sooner.Status != models.InvoiceDue ||
		sooner.Balance() != sooner.Total {
		t.Errorf("Home lists %+v lost; the invoice is %s, owing %d", lostListed, sooner.Status, sooner.Balance())
	}
}

// refundsFee is the PayPal fee rs gave back.
func refundsFee(rs []models.Refund) int64 {
	var n int64
	for _, r := range rs {
		n += r.Fee
	}
	return n
}

// A dispute PayPal decides ends as one a card holder's bank decides
// (endedAs). PayPal tells of it twice, the dispute updated as PayPal
// reviews it and then resolved, and each reads the dispute back as it ended:
// the first records the end, and the second finds it recorded. Told again,
// as when staff replay the events, it is recorded once. A dispute lost after
// a refund given before it came takes what the refund left, PayPal's fee
// with it.
func TestAPayPalDisputeDecided(t *testing.T) {
	for _, tt := range []struct {
		name   string
		before int64
		won    bool
	}{
		{"won", 0, true},
		{"won, after a refund", 100000, true},
		{"lost", 0, false},
		{"lost, after a refund", 100000, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := withPayPal(t)
			pay, was := p.decided(t, tt.before, tt.won, true)
			p.received(t, false)
			for told := 1; told <= 2; told++ {
				apply(t, p.svc, 2)
				p.endedAs(t, pay, tt.before, tt.won, was)
				for _, typ := range []string{paypal.EventDisputeUpdated, paypal.EventDisputeResolved} {
					e := p.eventOf(t, typ)
					if e.Status != models.EventProcessed || e.PaymentID == nil || *e.PaymentID != pay.ID {
						t.Errorf("told %d times, %s came to %+v", told, typ, e)
					}
					p.waitAgain(t, e)
				}
			}
			if tt.won {
				found, err := p.svc.Refund(t.Context(), sam, pay.Number, payments.RefundInput{
					Amount: 10000, Reason: models.RefundCustomerAsked,
				})
				if err != nil || found.Payment.Status != models.PaymentPartRefunded || p.given(t, pay) != tt.before+10000 {
					t.Errorf("Refund after the dispute was won = %+v, %v", found, err)
				}
			}
		})
	}
}

// PayPal does not promise to tell of a dispute in order: its end can come
// first, before its start, as a delivery that failed comes later. Each
// event reads the dispute back as it ended, so the payment ends as it does
// in order, and is never taken into dispute, nor listed so.
func TestAPayPalDisputesEventsOutOfOrder(t *testing.T) {
	for _, tt := range []struct {
		name string
		won  bool
	}{
		{"won", true},
		{"lost", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := withPayPal(t)
			pay, was := p.decided(t, 0, tt.won, false)
			p.received(t, true)
			apply(t, p.svc, 3)
			p.endedAs(t, pay, 0, tt.won, was)
			if trail := p.trailOf(t, payments.ActionDisputed); len(trail) != 0 {
				t.Errorf("the trail says %+v", trail)
			}
			for _, typ := range []string{paypal.EventDisputeCreated, paypal.EventDisputeUpdated, paypal.EventDisputeResolved} {
				if e := p.eventOf(t, typ); e.Status != models.EventProcessed {
					t.Errorf("%s came to %+v", typ, e)
				}
			}
		})
	}
}

// Servers sharing the database each take one of PayPal's two events of a
// dispute's end at once: both read the dispute back as it ended, and the
// end is recorded once, by whichever holds the payment first.
func TestAPayPalDisputesEndAtTwoInstances(t *testing.T) {
	for _, tt := range []struct {
		name string
		won  bool
	}{
		{"won", true},
		{"lost", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := withPayPal(t)
			pay, was := p.decided(t, 0, tt.won, true)
			p.received(t, false)

			// While this instance reads the capture back for the first
			// event, another looks: it passes the first by, held, and
			// applies the second, which this one then passes by.
			var (
				once  sync.Once
				other payments.EventsPass
				err   error
			)
			slow := readingPal{Provider: p.pal, reading: func() {
				once.Do(func() { other, err = p.instance(t, readingPal{Provider: p.pal}).ApplyEvents(t.Context()) })
			}}
			apply(t, p.instance(t, slow), 1)
			if err != nil || other.Tried != 1 {
				t.Fatalf("the other instance's look = %+v, %v", other, err)
			}
			p.endedAs(t, pay, 0, tt.won, was)
			for _, typ := range []string{paypal.EventDisputeUpdated, paypal.EventDisputeResolved} {
				if e := p.eventOf(t, typ); e.Status != models.EventProcessed || e.Attempts != 1 ||
					len(p.triedAt(t, e)) != 1 {
					t.Errorf("%s came to %+v", typ, e)
				}
			}
		})
	}
}

// An app PayPal refuses its disputes to, as it does one without Disputes
// among its features, reads a capture without its dispute: the dispute
// updated leaves the payment disputed, and its end, unread, fails, and is
// tried again. Once Disputes is turned on, the next try reads it, and the
// dispute ends as it would have.
func TestAPayPalDisputesEndReadOnceDisputesAreOn(t *testing.T) {
	p := withPayPal(t)
	pay, was := p.decided(t, 0, false, true)
	p.received(t, false)
	unread := readingPal{Provider: p.pal, chargeAs: func(ch provider.Charge) provider.Charge {
		ch.Dispute = nil
		return ch
	}}
	apply(t, p.instance(t, unread), 2)
	e := p.eventOf(t, paypal.EventDisputeResolved)
	if e.Status != models.EventPending || !strings.Contains(e.LastError, "ending, and lists none") ||
		p.payment(t, pay.ID).Status != models.PaymentDisputed || len(p.refundsOf(t, pay)) != 0 {
		t.Fatalf("the end unread, its event came to %+v", e)
	}
	if updated := p.eventOf(t, paypal.EventDisputeUpdated); updated.Status != models.EventProcessed {
		t.Errorf("the dispute updated came to %+v", updated)
	}
	p.clock = p.clock.Add(5 * time.Minute)
	apply(t, p.svc, 1)
	p.endedAs(t, pay, 0, false, was)
	if e := p.eventOf(t, paypal.EventDisputeResolved); e.Status != models.EventProcessed || e.Attempts != 2 {
		t.Errorf("tried again, the end came to %+v", e)
	}
}
