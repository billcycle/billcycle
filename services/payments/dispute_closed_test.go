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
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// disputedOnline is Harbor's payment of INV-2026-0406 online, which the card
// holder's bank disputed, with the dispute's event applied: the payment is
// disputed. What the stand-in sends next waits for the test to take it in.
func disputedOnline(t *testing.T, w *world, prov online, box *outbox) (*payments.Service, models.Invoice,
	models.Payment) {
	t.Helper()
	svc, _, sooner, p := paidOnline(t, w, prov)
	simulate(t, prov, p, devpay.SimulateDispute)
	box.takeIn(t, prov, svc, "charge.dispute.created")
	apply(t, svc, 1)
	if got := w.payment(t, p.ID); got.Status != models.PaymentDisputed {
		t.Fatalf("the payment is %s", got.Status)
	}
	return svc, sooner, p
}

// simulate has the stand-in do kind to payment p, as Stripe's dashboard or
// the card holder's bank would.
func simulate(t *testing.T, prov online, p models.Payment, kind string) {
	t.Helper()
	if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{Kind: kind, PaymentID: p.ProviderPayment}); err != nil {
		t.Fatal(err)
	}
}

// refundsOf is every refund of payment p, the first first.
func (w *world) refundsOf(t *testing.T, p models.Payment) []models.Refund {
	t.Helper()
	var out []models.Refund
	if err := w.db.Where("payment_id = ?", p.ID).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// A dispute won takes the payment out of dispute, as it came in, with the
// trail's entry that says so, and none of its money goes back: its invoice
// stays paid, and the payment can be refunded again. Told again, as when the
// event is replayed, it stays as it is, with the one entry.
func TestADisputeWon(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, sooner, p := disputedOnline(t, w, prov, box)
	simulate(t, prov, p, devpay.SimulateDisputeWon)
	box.takeIn(t, prov, svc, "charge.dispute.closed")
	for told := 1; told <= 2; told++ {
		apply(t, svc, 1)
		trail := w.trailOf(t, payments.ActionDisputeWon)
		if got := w.payment(t, p.ID); got.Status != models.PaymentSucceeded || len(trail) != 1 ||
			trail[0].ActorKind != models.ActorSystem || trail[0].ActorName != "Stripe stand-in" {
			t.Fatalf("told %d times, the payment is %s and the trail says %+v", told, got.Status, trail)
		}
		e := w.eventOf(t, "charge.dispute.closed")
		if e.Status != models.EventProcessed || e.Amount != p.Gross() || e.PaymentID == nil || *e.PaymentID != p.ID {
			t.Errorf("told %d times, the event came to %+v", told, e)
		}
		w.waitAgain(t, e)
	}
	d := detailsOf(t, w.trailOf(t, payments.ActionDisputeWon)[0])
	if !strings.HasPrefix(d["dispute"].(string), "du_dev_") || d["now"] != models.PaymentSucceeded ||
		d["number"] != "PAY-2026-0001" || d["amount"] != float64(p.Gross()) || d["last4"] != "4242" {
		t.Errorf("the trail's entry says %v", d)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoicePaid || len(w.refundsOf(t, p)) != 0 {
		t.Errorf("the invoice is %s, with refunds %+v", got.Status, w.refundsOf(t, p))
	}
	found, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
		Amount: 10000, Reason: models.RefundCustomerAsked,
	})
	if err != nil || found.Payment.Status != models.PaymentPartRefunded {
		t.Errorf("Refund after the dispute was won = %+v, %v", found, err)
	}
}

// A dispute lost is the money going back to the card holder, recorded as a
// refund the provider made, for the reason the dispute was lost: its invoice
// is due again, the payment is refunded, all of it or what was left after a
// refund given before the dispute came, and the trail says the provider gave
// it, and why. Told again, it is recorded once.
func TestADisputeLost(t *testing.T) {
	for _, tt := range []struct {
		name    string
		before  int64
		refunds int
	}{
		{"all of it", 0, 1},
		{"what a refund left", 100000, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, _, sooner, p := paidOnline(t, w, prov)
			if tt.before > 0 {
				if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
					Kind: devpay.SimulateRefund, PaymentID: p.ProviderPayment, Amount: tt.before,
				}); err != nil {
					t.Fatal(err)
				}
				box.takeIn(t, prov, svc, "charge.refunded")
				apply(t, svc, 1)
			}
			simulate(t, prov, p, devpay.SimulateDispute)
			box.takeIn(t, prov, svc, "charge.dispute.created")
			apply(t, svc, 1)
			simulate(t, prov, p, devpay.SimulateDisputeLost)
			box.takeIn(t, prov, svc, "charge.dispute.closed")
			taken := p.Gross() - tt.before
			for told := 1; told <= 2; told++ {
				apply(t, svc, 1)
				refunds := w.refundsOf(t, p)
				if got := w.payment(t, p.ID); got.Status != models.PaymentRefunded || len(refunds) != tt.refunds {
					t.Fatalf("told %d times, the payment is %s, with refunds %+v", told, got.Status, refunds)
				}
				lost := refunds[len(refunds)-1]
				if lost.Amount != taken || lost.Reason != models.RefundDisputeLost || lost.RefundedBy != "Stripe stand-in" ||
					!strings.HasPrefix(lost.ProviderRefund, "du_dev_") {
					t.Errorf("the dispute's refund is %+v", lost)
				}
				e := w.eventOf(t, "charge.dispute.closed")
				if e.Status != models.EventProcessed || e.Amount != taken || e.PaymentID == nil || *e.PaymentID != p.ID {
					t.Errorf("told %d times, the event came to %+v", told, e)
				}
				w.waitAgain(t, e)
			}
			if got := w.reread(t, sooner); got.Status != models.InvoiceDue || got.Balance() != soonerPaid {
				t.Errorf("the invoice is %s, owing %d", got.Status, got.Balance())
			}
			trail := w.trailOf(t, payments.ActionRefunded)
			d := detailsOf(t, trail[len(trail)-1])
			if trail[len(trail)-1].ActorName != "Stripe stand-in" || d["reason"] != models.RefundDisputeLost ||
				d["amount"] != float64(taken) || d["provider"] != devpay.Name ||
				!strings.HasPrefix(d["provider_refund"].(string), "du_dev_") {
				t.Errorf("the trail's entry says %v", d)
			}
			if len(w.trailOf(t, payments.ActionDisputeWon)) != 0 {
				t.Error("the trail says the dispute was won")
			}
		})
	}
}

// A dispute's event that arrives after the dispute was decided, as the
// catch-up can bring one, or as staff replay one, finds the dispute decided,
// and never takes the payment back into dispute, nor has Home list it as
// disputed. The trail still says how it ended, once: won, or lost, by the
// refund the loss made, which Home lists.
func TestADisputesEventAfterItWasDecided(t *testing.T) {
	for _, tt := range []struct {
		name, kind string
		status     string
		refunds    int
		// won and lost are the trail's entries saying the dispute was won,
		// and Home's disputes lost.
		won, lost int
	}{
		{"won", devpay.SimulateDisputeWon, models.PaymentSucceeded, 0, 1, 0},
		{"lost", devpay.SimulateDisputeLost, models.PaymentRefunded, 1, 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, _, _, p := paidOnline(t, w, prov)
			simulate(t, prov, p, devpay.SimulateDispute)
			simulate(t, prov, p, tt.kind)
			box.takeIn(t, prov, svc, "charge.dispute.closed")
			apply(t, svc, 1)
			box.takeIn(t, prov, svc, "charge.dispute.created")
			apply(t, svc, 1)
			if got := w.payment(t, p.ID); got.Status != tt.status || len(w.refundsOf(t, p)) != tt.refunds ||
				len(w.trailOf(t, payments.ActionDisputed)) != 0 {
				t.Errorf("the payment is %s, with refunds %+v and the trail %+v", got.Status, w.refundsOf(t, p),
					w.trailOf(t, payments.ActionDisputed))
			}
			if e := w.eventOf(t, "charge.dispute.created"); e.Status != models.EventProcessed {
				t.Errorf("the late event came to %+v", e)
			}
			disputed, err := svc.Disputed(t.Context(), now.AddDate(0, 0, -21))
			if err != nil {
				t.Fatal(err)
			}
			lost, err := svc.LostDisputes(t.Context(), "2026-11-17")
			if won := w.trailOf(t, payments.ActionDisputeWon); err != nil || len(won) != tt.won ||
				len(disputed) != 0 || len(lost) != tt.lost {
				t.Errorf("the trail says %+v; Home lists %+v disputed and %+v lost, %v", won, disputed, lost, err)
			}
		})
	}
}

// A dispute that ended without being decided, as one prevented ends, takes
// the payment out of dispute with no entry of its own, however often it is
// told: the refund that ended it has its own event. A dispute's end is never
// taken for a dispute, and one
// the provider tells of without listing the dispute waits, failing, for staff,
// as does the end of one whose payment is still clearing.
func TestADisputesOtherEnds(t *testing.T) {
	prevented := func(ch provider.Charge) provider.Charge {
		d := *ch.Dispute
		d.Status = provider.DisputeClosed
		ch.Dispute = &d
		return ch
	}
	t.Run("ended undecided", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc, _, p := disputedOnline(t, w, prov, box)
		simulate(t, prov, p, devpay.SimulateDisputeWon)
		prov.chargeAs = prevented
		box.takeIn(t, prov, svc, "charge.dispute.closed")
		for told := 1; told <= 2; told++ {
			apply(t, paying(t, w, prov), 1)
			if got := w.payment(t, p.ID); got.Status != models.PaymentSucceeded ||
				len(w.trailOf(t, payments.ActionDisputeWon)) != 0 || len(w.trailOf(t, payments.ActionInquiryClosed)) != 0 {
				t.Errorf("told %d times, the payment is %s, and the trail says %+v", told, got.Status,
					w.trailOf(t, payments.ActionDisputeWon))
			}
			w.waitAgain(t, w.eventOf(t, "charge.dispute.closed"))
		}
	})
	t.Run("never listed", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc, _, p := disputedOnline(t, w, prov, box)
		simulate(t, prov, p, devpay.SimulateDisputeWon)
		prov.chargeAs = func(ch provider.Charge) provider.Charge { ch.Dispute = nil; return ch }
		box.takeIn(t, prov, svc, "charge.dispute.closed")
		apply(t, paying(t, w, prov), 1)
		e := w.eventOf(t, "charge.dispute.closed")
		if e.Status != models.EventPending || !strings.Contains(e.LastError, "ending, and lists none") ||
			w.payment(t, p.ID).Status != models.PaymentDisputed {
			t.Errorf("the event came to %+v", e)
		}
	})
	t.Run("still clearing", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		box := catching(prov)
		svc, _, p := disputedOnline(t, w, prov, box)
		simulate(t, prov, p, devpay.SimulateDisputeLost)
		if err := w.db.Model(&models.Payment{}).Where("id = ?", p.ID).Update("status", models.PaymentPending).Error; err != nil {
			t.Fatal(err)
		}
		box.takeIn(t, prov, svc, "charge.dispute.closed")
		apply(t, svc, 1)
		want := "PAY-2026-0001 was still clearing when its dispute ended, so the end could not be recorded. Once " +
			"the payment has cleared, a replay records it."
		if e := w.eventOf(t, "charge.dispute.closed"); e.Status != models.EventPending || e.LastError != want ||
			len(w.refundsOf(t, p)) != 0 {
			t.Errorf("the event came to %+v", e)
		}
	})
}

// A dispute lost for more than is left of the payment in BillCycle takes
// back what is left, and changes no invoice beyond it; the trail, after the
// refund, says what it was lost for and what was recorded lost, all that
// was left, and Home lists it for staff to check at the provider, once
// however often it is told. One lost of a payment none of which is left
// takes it out of dispute, refunded as it was, with no refund but the
// trail's entry, which Home lists.
func TestADisputeLostForMoreThanIsLeft(t *testing.T) {
	for _, tt := range []struct {
		name    string
		before  int64
		refunds int
	}{
		{"more than is left", 100000, 2},
		{"nothing left", soonerPaid + soonerFee, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, _, sooner, p := paidOnline(t, w, prov)
			if _, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
				Amount: tt.before, Fee: true, Reason: models.RefundCustomerAsked,
			}); err != nil {
				t.Fatal(err)
			}
			simulate(t, prov, p, devpay.SimulateDispute)
			box.takeIn(t, prov, svc, "charge.dispute.created")
			apply(t, svc, 1)
			simulate(t, prov, p, devpay.SimulateDisputeLost)
			prov.chargeAs = func(ch provider.Charge) provider.Charge {
				d := *ch.Dispute
				d.Amount = p.Gross()
				ch.Dispute = &d
				return ch
			}
			box.takeIn(t, prov, svc, "charge.dispute.closed")
			for told := 1; told <= 2; told++ {
				apply(t, paying(t, w, prov), 1)
				refunds := w.refundsOf(t, p)
				var back int64
				for _, r := range refunds {
					back += r.Amount
				}
				if got := w.payment(t, p.ID); got.Status != models.PaymentRefunded || len(refunds) != tt.refunds ||
					back != p.Gross() || len(w.trailOf(t, payments.ActionDisputeOver)) != 1 {
					t.Fatalf("told %d times, the payment is %s, with refunds %+v", told, got.Status, refunds)
				}
				e := w.eventOf(t, "charge.dispute.closed")
				if e.Status != models.EventProcessed || e.Amount != p.Gross() {
					t.Errorf("the event came to %+v", e)
				}
				if told == 1 {
					w.waitAgain(t, e)
				}
			}
			if got := w.reread(t, sooner); got.Status != models.InvoiceDue || got.Balance() != soonerPaid {
				t.Errorf("the invoice is %s, owing %d", got.Status, got.Balance())
			}
			d := detailsOf(t, w.trailOf(t, payments.ActionDisputeOver)[0])
			if d["amount"] != float64(p.Gross()) || d["left"] != float64(p.Gross()-tt.before) ||
				d["over"] != float64(tt.before) || d["currency"] != "USD" || d["number"] != p.Number ||
				!strings.HasPrefix(d["dispute"].(string), "du_dev_") {
				t.Errorf("the trail's entry says %v", d)
			}
			if n := notes(t, svc); len(n) != 1 || n[0].Kind != payments.NoteOver || n[0].Amount != p.Gross()-tt.before ||
				n[0].Number != p.Number {
				t.Errorf("Home lists %+v", n)
			}
		})
	}
}

// The payments whose disputes were lost lately are found from the refunds
// the disputes made, by the day each was made on, the latest first, each
// with its customer, what the dispute took back and who took it: a loss
// before the day asked from, though written just now, as an import writes
// one, and any other refund, are left out.
func TestLostDisputesLately(t *testing.T) {
	w := ledger(t)
	refund := func(number, reason string, amount int64, on string, at time.Time) {
		t.Helper()
		var p models.Payment
		if err := w.db.Where("number = ?", number).Take(&p).Error; err != nil {
			t.Fatal(err)
		}
		if err := w.db.Model(&p).Update("provider", "stripe").Error; err != nil {
			t.Fatal(err)
		}
		r := models.Refund{
			PaymentID: p.ID, Amount: amount, Reason: reason, ProviderRefund: "du_" + number,
			RefundedOn: on, RefundedBy: "Stripe", CreatedAt: at,
		}
		if err := w.db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
		// It came off the invoice the payment paid.
		var paid models.PaymentAllocation
		if err := w.db.Where("payment_id = ?", p.ID).Take(&paid).Error; err != nil {
			t.Fatal(err)
		}
		if err := w.db.Create(&models.RefundAllocation{RefundID: r.ID, InvoiceID: paid.InvoiceID, Amount: amount}).
			Error; err != nil {
			t.Fatal(err)
		}
	}
	refund("PAY-2026-0003", models.RefundDisputeLost, 145000, "2026-12-03", now.AddDate(0, 0, -5))
	refund("PAY-2026-0004", models.RefundDisputeLost, 33300, "2026-11-08", now)
	refund("PAY-2026-0005", models.RefundDisputeLost, 47500, "2026-12-08", now.Add(-time.Hour))
	refund("PAY-2026-0002", models.RefundAtProvider, 25000, "2026-12-08", now.Add(-time.Minute))
	latest := payments.LostDispute{
		Number: "PAY-2026-0005", Slug: "copperline-logistics", Customer: "Copperline Logistics", Currency: "USD",
		Amount: 47500, Provider: "stripe", LostOn: "2026-12-08",
	}
	earlier := payments.LostDispute{
		Number: "PAY-2026-0003", Slug: "copperline-logistics", Customer: "Copperline Logistics", Currency: "USD",
		Amount: 145000, Provider: "stripe", LostOn: "2026-12-03",
	}
	for _, tt := range []struct {
		name, since string
		want        []payments.LostDispute
	}{
		{"the last three weeks", "2026-11-17", []payments.LostDispute{latest, earlier}},
		{"from the day of a loss", "2026-12-03", []payments.LostDispute{latest, earlier}},
		{"from tomorrow", "2026-12-09", []payments.LostDispute{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.LostDisputes(t.Context(), tt.since)
			if err != nil || got == nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("lost since %s = %+v, %v; want %+v", tt.since, got, err, tt.want)
			}
		})
	}
}

// With the database failing, a dispute's end is not recorded: the event
// waits for its next try, saying what was being done.
func TestADisputesEndWhenTheDatabaseFails(t *testing.T) {
	for _, tt := range []struct {
		name, kind string
		// nothingLeft gives all of the payment back before the dispute.
		nothingLeft bool
		fault       testsupport.Fault
		says        string
	}{
		{"won, reading the refunds", devpay.SimulateDisputeWon, false,
			testsupport.Fault{Op: testsupport.Query, Table: "refunds"}, "read the refunds of PAY-2026-0001"},
		{"won, out of dispute", devpay.SimulateDisputeWon, false,
			testsupport.Fault{Op: testsupport.Update, Table: "payments"}, "take PAY-2026-0001 out of dispute"},
		{"won, its customer", devpay.SimulateDisputeWon, false,
			testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the payment's customer"},
		{"lost, reading the refunds", devpay.SimulateDisputeLost, false,
			testsupport.Fault{Op: testsupport.Query, Table: "refunds"}, "read the refunds of PAY-2026-0001"},
		{"lost, recording the refund", devpay.SimulateDisputeLost, false,
			testsupport.Fault{Op: testsupport.Create, Table: "refunds"}, "record the refund"},
		{"lost with nothing left, out of dispute", devpay.SimulateDisputeLost, true,
			testsupport.Fault{Op: testsupport.Update, Table: "payments"}, "take PAY-2026-0001 out of dispute"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, _, _, p := paidOnline(t, w, prov)
			if tt.nothingLeft {
				if _, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
					Amount: p.Gross(), Fee: true, Reason: models.RefundCustomerAsked,
				}); err != nil {
					t.Fatal(err)
				}
				prov.chargeAs = func(ch provider.Charge) provider.Charge {
					d := *ch.Dispute
					d.Amount = p.Gross()
					ch.Dispute = &d
					return ch
				}
				svc = paying(t, w, prov)
			}
			simulate(t, prov, p, devpay.SimulateDispute)
			box.takeIn(t, prov, svc, "charge.dispute.created")
			apply(t, svc, 1)
			simulate(t, prov, p, tt.kind)
			box.takeIn(t, prov, svc, "charge.dispute.closed")
			testsupport.Fail(t, w.db, tt.fault)
			apply(t, svc, 1)
			if e := w.eventOf(t, "charge.dispute.closed"); e.Status != models.EventPending ||
				!strings.Contains(e.LastError, tt.says) {
				t.Errorf("the event came to %+v", e)
			}
			if got := w.payment(t, p.ID); got.Status != models.PaymentDisputed {
				t.Errorf("the payment is %s", got.Status)
			}
		})
	}
}

// With the database failing, the disputes lost are not found, and the error
// says what was being looked for.
func TestLostDisputesWhenTheDatabaseFails(t *testing.T) {
	w := ledger(t)
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "refunds"})
	got, err := w.svc.LostDisputes(t.Context(), "2026-11-17")
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "disputes lost lately") || got != nil {
		t.Errorf("lost = %+v, %v; want the database's error", got, err)
	}
}
