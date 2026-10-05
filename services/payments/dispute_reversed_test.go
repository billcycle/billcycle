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
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// standingAt is the provider's word that a charge's dispute stands at status
// now, and changes it otherwise as change does, whatever the stand-in says.
func standingAt(status provider.DisputeStatus, change func(*provider.Dispute)) func(provider.Charge) provider.Charge {
	return func(ch provider.Charge) provider.Charge {
		d := *ch.Dispute
		d.Status = status
		if change != nil {
			change(&d)
		}
		ch.Dispute = &d
		return ch
	}
}

// toldOf has prov tell of p's dispute standing at status, by the event a
// dispute read as open again, or a dispute decided, comes with, named n
// apart from the others, and applies it.
func toldOf(t *testing.T, w *world, prov online, p models.Payment, status provider.DisputeStatus, n int) {
	t.Helper()
	toldAs(t, w, prov, p, status, nil, n)
}

// toldAs is toldOf of a dispute changed otherwise as change does: for more
// than the charge, in another currency, or another dispute of it.
func toldAs(t *testing.T, w *world, prov online, p models.Payment, status provider.DisputeStatus,
	change func(*provider.Dispute), n int,
) {
	t.Helper()
	p = w.payment(t, p.ID)
	prov.chargeAs = standingAt(status, change)
	kind, typ := provider.EventDisputeClosed, "charge.dispute.closed"
	if status == provider.DisputeOpen {
		kind, typ = provider.EventDisputed, "charge.dispute.created"
	}
	tell(t, w, prov, provider.Event{
		ID: fmt.Sprintf("evt_told_%d", n), Type: typ, Kind: kind, ChargeID: p.ProviderCharge,
		PaymentID: p.ProviderPayment,
	})
	apply(t, paying(t, w, prov), 1)
}

// lostOnline is disputedOnline's payment once its dispute was lost: the
// refund the loss made, all of it, and the invoice due again.
func lostOnline(t *testing.T, w *world, prov online, box *outbox) (*payments.Service, models.Invoice, models.Payment) {
	t.Helper()
	svc, sooner, p := disputedOnline(t, w, prov, box)
	simulate(t, prov, p, devpay.SimulateDisputeLost)
	box.takeIn(t, prov, svc, "charge.dispute.closed")
	apply(t, svc, 1)
	if got, rs := w.reread(t, sooner), w.refundsOf(t, p); got.Status != models.InvoiceDue || len(rs) != 1 {
		t.Fatalf("lost: the invoice is %s, with refunds %+v", got.Status, rs)
	}
	return svc, sooner, w.payment(t, p.ID)
}

// reversedOf splits the refunds rs of a payment into those that stand and
// those a lost dispute made whose money came back since, which are kept,
// reversed.
func reversedOf(rs []models.Refund) (standing, reversed []models.Refund) {
	for _, r := range rs {
		if r.Reversed() {
			reversed = append(reversed, r)
		} else {
			standing = append(standing, r)
		}
	}
	return standing, reversed
}

// keptReversed fails the test unless the refunds of p are its dispute's
// loss, kept, reversed on the day the money came back and at the moment
// BillCycle learned it, which is today, and besides it, standing, as many
// as standing says.
func (w *world) keptReversed(t *testing.T, p models.Payment, standing int) {
	t.Helper()
	stood, reversed := reversedOf(w.refundsOf(t, p))
	if len(stood) != standing || len(reversed) != 1 || reversed[0].Reason != models.RefundDisputeLost ||
		reversed[0].ReversedOn != "2026-12-08" || reversed[0].ReversedAt == nil || !reversed[0].ReversedAt.Equal(now) {
		t.Errorf("the refunds stand as %+v, with %+v reversed; want the loss kept, reversed today, beside %d",
			stood, reversed, standing)
	}
}

// latestEvent is the event kept last.
func (w *world) latestEvent(t *testing.T) models.PaymentEvent {
	t.Helper()
	var e models.PaymentEvent
	if err := w.db.Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	return e
}

// notes is what disputes' ends told staff to look into, as Home lists it.
func notes(t *testing.T, svc *payments.Service) []payments.DisputeNote {
	t.Helper()
	got, err := svc.DisputeNotes(t.Context(), now.AddDate(0, 0, -21))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A dispute lost, and then decided for the business after all, by a late
// win or a dispute withdrawn late, gave the money back: what the loss
// recorded is undone. The refund is kept, reversed today, the invoice is
// paid again on the day it was paid, and the payment is as it came in; the
// trail says the
// money came back and what it paid again, Home lists it, and Home's
// disputes lost no longer do. Read as open again after the loss, the
// dispute never takes the payment back into dispute, and lost again it
// leaves it as the loss did. Told again, nothing more happens.
func TestALostDisputeDecidedAgain(t *testing.T) {
	for _, tt := range []struct {
		name  string
		steps []provider.DisputeStatus
	}{
		{"won", []provider.DisputeStatus{provider.DisputeWon}},
		{"open, then won", []provider.DisputeStatus{provider.DisputeOpen, provider.DisputeWon}},
		{"open, then lost", []provider.DisputeStatus{provider.DisputeOpen, provider.DisputeLost}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, sooner, p := lostOnline(t, w, prov, box)
			for i, st := range tt.steps {
				toldOf(t, w, prov, p, st, i)
				if got := w.payment(t, p.ID); got.Status == models.PaymentDisputed {
					t.Fatalf("told the dispute is %s, the payment is disputed again", st)
				}
			}
			if len(w.trailOf(t, payments.ActionDisputed)) != 1 || len(w.trailOf(t, payments.ActionDisputeWon)) != 0 {
				t.Errorf("the trail says %+v and %+v", w.trailOf(t, payments.ActionDisputed),
					w.trailOf(t, payments.ActionDisputeWon))
			}
			won := tt.steps[len(tt.steps)-1] == provider.DisputeWon
			for told := 1; told <= 2; told++ {
				got, inv, reversed := w.payment(t, p.ID), w.reread(t, sooner), w.trailOf(t, payments.ActionDisputeReversed)
				lost, err := svc.LostDisputes(t.Context(), "2026-11-17")
				if err != nil {
					t.Fatal(err)
				}
				if !won {
					if stood, _ := reversedOf(w.refundsOf(t, p)); got.Status != models.PaymentRefunded || len(stood) != 1 ||
						inv.Status != models.InvoiceDue || len(reversed) != 0 || len(lost) != 1 {
						t.Fatalf("lost again: the payment is %s, the invoice %s, the trail %+v", got.Status, inv.Status,
							reversed)
					}
					return
				}
				w.keptReversed(t, p, 0)
				if got.Status != models.PaymentSucceeded || got.Unapplied != 0 ||
					inv.Status != models.InvoicePaid || inv.PaidOn != p.ReceivedOn || inv.AmountPaid != soonerPaid ||
					len(reversed) != 1 || reversed[0].ActorName != "Stripe stand-in" || len(lost) != 0 {
					t.Fatalf("told %d times: the payment is %+v, the invoice %+v, the trail %+v, lost %+v", told, got,
						inv, reversed, lost)
				}
				w.waitAgain(t, w.latestEvent(t))
				prov.chargeAs = standingAt(provider.DisputeWon, nil)
				apply(t, paying(t, w, prov), 1)
			}
			d := detailsOf(t, w.trailOf(t, payments.ActionDisputeReversed)[0])
			want := []any{map[string]any{"number": "INV-2026-0406", "amount": float64(soonerPaid), "paid": true}}
			if d["number"] != "PAY-2026-0001" || d["amount"] != float64(p.Gross()) || d["fee"] != float64(soonerFee) ||
				d["settled"] != true || d["now"] != models.PaymentSucceeded || d["unapplied"] != nil ||
				!strings.HasPrefix(d["dispute"].(string), "du_dev_") || !reflect.DeepEqual(d["invoices"], want) {
				t.Errorf("the trail's entry says %v", d)
			}
			if n := notes(t, svc); len(n) != 1 || n[0].Kind != payments.NoteReversed || n[0].Number != p.Number ||
				n[0].Customer != "Harbor Pine Dental" || n[0].Amount != p.Gross() || n[0].Currency != "USD" ||
				n[0].Provider != devpay.Name || !n[0].At.Equal(now) {
				t.Errorf("Home lists %+v", n)
			}
		})
	}
}

// A lost dispute reversed after part of the payment went back by a refund
// of its own takes away only the refund the loss made: the payment stays
// part refunded by the other, and its invoice owes what that one took.
func TestALostDisputeReversedAfterARefund(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, sooner, p := paidOnline(t, w, prov)
	if _, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
		Amount: 100000, Reason: models.RefundCustomerAsked,
	}); err != nil {
		t.Fatal(err)
	}
	simulate(t, prov, p, devpay.SimulateDispute)
	box.takeIn(t, prov, svc, "charge.dispute.created")
	apply(t, svc, 1)
	simulate(t, prov, p, devpay.SimulateDisputeLost)
	box.takeIn(t, prov, svc, "charge.dispute.closed")
	apply(t, svc, 1)
	toldOf(t, w, prov, p, provider.DisputeWon, 0)
	w.keptReversed(t, p, 1)
	rs, _ := reversedOf(w.refundsOf(t, p))
	if got := w.payment(t, p.ID); got.Status != models.PaymentPartRefunded || len(rs) != 1 ||
		rs[0].Reason != models.RefundCustomerAsked {
		t.Errorf("the payment is %s, with refunds %+v", got.Status, rs)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoiceDue || got.Balance() != 100000 {
		t.Errorf("the invoice is %s, owing %d", got.Status, got.Balance())
	}
}

// A lost dispute reversed gives the payment back the credit the loss took
// of what no invoice took of it, and pays again the invoice it took off
// after that, whether the dispute took all of the payment or part of it; and
// an invoice the payment's credit was applied to, which the loss took the
// credit off, has it back.
func TestALostDisputeReversedGivesTheCreditBack(t *testing.T) {
	for _, tt := range []struct {
		name string
		// taken is what the dispute took, all of the payment for 0.
		taken int64
		// applied is the payment's credit applied to a third invoice of that
		// amount before the dispute, none for 0.
		applied int64
	}{
		{"all of it", 0, 0},
		{"part of it", 300000, 0},
		{"all of it, with credit applied", 0, 50000},
		{"part of it, with credit applied", 300000, 50000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, later := harborOwes(t, w)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			by := audit.Contact(harbor)
			// The card is asked to confirm both invoices, the sooner is paid by
			// check meanwhile, and so the card pays the later and leaves the
			// rest as credit.
			_, err := svc.PayOnline(t.Context(), by, harbor, both(cardApproves, 0))
			e, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
			w.record(t, check(harbor, sooner, sooner.Total))
			if err := prov.Authenticate(t.Context(), e.Details["client_secret"].(string), true); err != nil {
				t.Fatal(err)
			}
			out, err := svc.Returned(t.Context(), by, harbor, try.Reference)
			if err != nil {
				t.Fatal(err)
			}
			p := out.Payment.Payment
			var third models.Invoice
			if tt.applied > 0 {
				third = w.invoice(t, harbor, "INV-2026-0440", tt.applied, "2027-01-15")
				if _, err := svc.ApplyCredit(t.Context(), sam, "INV-2026-0440", tt.applied); err != nil {
					t.Fatal(err)
				}
				p = w.payment(t, p.ID)
			}
			simulate(t, prov, p, devpay.SimulateDispute)
			box.takeIn(t, prov, svc, "charge.dispute.created")
			apply(t, svc, 1)
			simulate(t, prov, p, devpay.SimulateDisputeLost)
			if tt.taken > 0 {
				prov.chargeAs = standingAt(provider.DisputeLost, func(d *provider.Dispute) { d.Amount = tt.taken })
			}
			box.takeIn(t, prov, svc, "charge.dispute.closed")
			apply(t, paying(t, w, prov), 1)
			if got := w.payment(t, p.ID); got.Unapplied != 0 || w.reread(t, later).Status != models.InvoiceDue {
				t.Fatalf("lost: the payment keeps %d, and the later invoice is %s", got.Unapplied,
					w.reread(t, later).Status)
			}
			if tt.applied > 0 {
				if inv := w.reread(t, third); inv.Status != models.InvoiceDue || inv.AmountCredit != 0 {
					t.Fatalf("lost: the third invoice is %s, with credit %d", inv.Status, inv.AmountCredit)
				}
			}
			toldOf(t, w, prov, p, provider.DisputeWon, 0)
			got, inv := w.payment(t, p.ID), w.reread(t, later)
			w.keptReversed(t, p, 0)
			if got.Status != models.PaymentSucceeded || got.Unapplied != p.Unapplied || inv.Status != models.InvoicePaid ||
				inv.AmountPaid != later.Total {
				t.Errorf("won: the payment is %s keeping %d of %d, and the later invoice %s, paid %d", got.Status,
					got.Unapplied, p.Unapplied, inv.Status, inv.AmountPaid)
			}
			if tt.applied > 0 {
				if inv := w.reread(t, third); inv.Status != models.InvoicePaid || inv.AmountCredit != tt.applied ||
					inv.AmountPaid != tt.applied {
					t.Errorf("won: the third invoice is %s, paid %d with credit %d", inv.Status, inv.AmountPaid,
						inv.AmountCredit)
				}
			}
			if d := detailsOf(t, w.trailOf(t, payments.ActionDisputeReversed)[0]); d["unapplied"] != float64(p.Unapplied) {
				t.Errorf("the trail's entry says %v", d)
			}
		})
	}
}

// A lost dispute reversed after its invoice was paid again cannot put the
// money back on it, which would pay it twice: the refund stands, the payment
// is taken out of dispute, as an earlier BillCycle could leave it, and the
// trail and Home say the money came back, for staff to record by hand, once
// however often the provider tells of it.
func TestALostDisputeReversedAfterItsInvoiceWasPaidAgain(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, sooner, p := lostOnline(t, w, prov, box)
	var harbor models.Customer
	if err := w.db.Take(&harbor, p.CustomerID).Error; err != nil {
		t.Fatal(err)
	}
	w.record(t, check(harbor, w.reread(t, sooner), soonerPaid))
	if err := w.db.Model(&models.Payment{}).Where("id = ?", p.ID).Update("status", models.PaymentDisputed).
		Error; err != nil {
		t.Fatal(err)
	}
	toldOf(t, w, prov, p, provider.DisputeWon, 0)
	for told := 1; told <= 2; told++ {
		got, inv, reversed := w.payment(t, p.ID), w.reread(t, sooner), w.trailOf(t, payments.ActionDisputeReversed)
		if got.Status != models.PaymentRefunded || len(w.refundsOf(t, p)) != 1 || inv.Status != models.InvoicePaid ||
			inv.AmountPaid != soonerPaid || len(reversed) != 1 {
			t.Fatalf("told %d times: the payment is %s, the invoice %s paid %d, the trail %+v", told, got.Status,
				inv.Status, inv.AmountPaid, reversed)
		}
		w.waitAgain(t, w.latestEvent(t))
		prov.chargeAs = standingAt(provider.DisputeWon, nil)
		apply(t, paying(t, w, prov), 1)
	}
	d := detailsOf(t, w.trailOf(t, payments.ActionDisputeReversed)[0])
	if d["settled"] != false || d["amount"] != float64(p.Gross()) || d["invoices"] != nil {
		t.Errorf("the trail's entry says %v", d)
	}
	if n := notes(t, svc); len(n) != 1 || n[0].Kind != payments.NoteReversedByHand || n[0].Amount != p.Gross() {
		t.Errorf("Home lists %+v", n)
	}
}

// A dispute lost in a currency other than the payment's takes nothing off
// it, as its amount cannot be set against the payment's: the payment is out
// of dispute, its invoice stays paid, and the trail, the event and Home say
// what the dispute took and in which currency, once however often it is
// told. Read as open again, it leaves the payment as it is.
func TestADisputeLostInAnotherCurrency(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, sooner, p := disputedOnline(t, w, prov, box)
	simulate(t, prov, p, devpay.SimulateDisputeLost)
	prov.chargeAs = standingAt(provider.DisputeLost, func(d *provider.Dispute) { d.Currency, d.Amount = "eur", 215000 })
	box.takeIn(t, prov, svc, "charge.dispute.closed")
	for told := 1; told <= 2; told++ {
		apply(t, paying(t, w, prov), 1)
		e := w.eventOf(t, "charge.dispute.closed")
		if got := w.payment(t, p.ID); got.Status != models.PaymentSucceeded || len(w.refundsOf(t, p)) != 0 ||
			w.reread(t, sooner).Status != models.InvoicePaid || len(w.trailOf(t, payments.ActionDisputeCurrency)) != 1 ||
			e.Amount != 215000 || e.Currency != "EUR" {
			t.Fatalf("told %d times: the payment is %s, the event %+v, the trail %+v", told, got.Status, e,
				w.trailOf(t, payments.ActionDisputeCurrency))
		}
		if told == 1 {
			w.waitAgain(t, e)
		}
	}
	d := detailsOf(t, w.trailOf(t, payments.ActionDisputeCurrency)[0])
	if d["amount"] != float64(215000) || d["currency"] != "EUR" || d["paid_in"] != "USD" || d["number"] != p.Number ||
		d["customer"] != "Harbor Pine Dental" || d["provider"] != devpay.Name {
		t.Errorf("the trail's entry says %v", d)
	}
	if n := notes(t, svc); len(n) != 1 || n[0].Kind != payments.NoteCurrency || n[0].Amount != 215000 ||
		n[0].Currency != "EUR" {
		t.Errorf("Home lists %+v", n)
	}
	toldOf(t, w, prov, p, provider.DisputeOpen, 0)
	if got := w.payment(t, p.ID); got.Status != models.PaymentSucceeded || len(w.trailOf(t, payments.ActionDisputed)) != 1 {
		t.Errorf("open again, the payment is %s", got.Status)
	}
}

// An inquiry the card holder's bank closed without its becoming a
// chargeback took nothing: the payment is out of dispute, as it came in,
// and the trail says the inquiry closed, not that a dispute was won.
func TestAnInquiryClosed(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, sooner, p := disputedOnline(t, w, prov, box)
	simulate(t, prov, p, devpay.SimulateDisputeWon)
	prov.chargeAs = standingAt(provider.DisputeInquiryClosed, nil)
	box.takeIn(t, prov, svc, "charge.dispute.closed")
	apply(t, paying(t, w, prov), 1)
	closed := w.trailOf(t, payments.ActionInquiryClosed)
	if got := w.payment(t, p.ID); got.Status != models.PaymentSucceeded || len(closed) != 1 ||
		len(w.trailOf(t, payments.ActionDisputeWon)) != 0 || w.reread(t, sooner).Status != models.InvoicePaid {
		t.Fatalf("the payment is %s, and the trail says %+v", got.Status, closed)
	}
	if d := detailsOf(t, closed[0]); d["now"] != models.PaymentSucceeded || d["number"] != p.Number ||
		!strings.HasPrefix(d["dispute"].(string), "du_dev_") {
		t.Errorf("the trail's entry says %v", d)
	}
}

// An inquiry the card holder's bank closed, and then a chargeback of the
// same charge, a dispute of its own: the payment is disputed again, and
// Home lists it once, by the chargeback. Lost, the chargeback's money goes
// back, by the refund its loss made.
func TestAnInquiryClosedThenAChargeback(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, sooner, p := disputedOnline(t, w, prov, box)
	toldOf(t, w, prov, p, provider.DisputeInquiryClosed, 0)
	chargeback := func(d *provider.Dispute) { d.ID = "du_chargeback" }
	toldAs(t, w, prov, p, provider.DisputeOpen, chargeback, 1)
	disputed, err := svc.Disputed(t.Context(), now.AddDate(0, 0, -21))
	if got := w.payment(t, p.ID); err != nil || got.Status != models.PaymentDisputed || len(disputed) != 1 ||
		disputed[0].Number != p.Number || len(w.trailOf(t, payments.ActionDisputed)) != 2 {
		t.Fatalf("the chargeback left the payment %s, and Home lists %+v, %v", got.Status, disputed, err)
	}
	toldAs(t, w, prov, p, provider.DisputeLost, chargeback, 2)
	lost, err := svc.LostDisputes(t.Context(), "2026-11-17")
	if rs := w.refundsOf(t, p); err != nil || len(rs) != 1 || rs[0].ProviderRefund != "du_chargeback" ||
		len(lost) != 1 || w.reread(t, sooner).Status != models.InvoiceDue {
		t.Errorf("lost: refunds %+v, and Home lists %+v lost, %v", rs, lost, err)
	}
}

// A dispute lost that took nothing, as nothing was left of the payment, all
// of it refunded before, or as it was in another currency, and then won
// late, says in the trail that it was won, once however often it is told:
// the payment and its invoice stand as the loss left them, and Home no
// longer lists the loss's note, which the win takes the place of.
func TestALossThatTookNothingWonLate(t *testing.T) {
	whole := func(d *provider.Dispute) { d.Amount = soonerPaid + soonerFee }
	euros := func(d *provider.Dispute) { d.Currency, d.Amount = "eur", 215000 }
	for _, tt := range []struct {
		name     string
		refunded int64
		change   func(*provider.Dispute)
		// note is the kind Home lists once the dispute is lost, and status and
		// invoice where the payment and its invoice stand after.
		note, status, invoice string
	}{
		{"nothing left", soonerPaid + soonerFee, whole, payments.NoteOver, models.PaymentRefunded, models.InvoiceDue},
		{"in another currency", 0, euros, payments.NoteCurrency, models.PaymentSucceeded, models.InvoicePaid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, _, sooner, p := paidOnline(t, w, prov)
			if tt.refunded > 0 {
				if _, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
					Amount: tt.refunded, Fee: true, Reason: models.RefundCustomerAsked,
				}); err != nil {
					t.Fatal(err)
				}
			}
			simulate(t, prov, p, devpay.SimulateDispute)
			box.takeIn(t, prov, svc, "charge.dispute.created")
			apply(t, svc, 1)
			toldAs(t, w, prov, p, provider.DisputeLost, tt.change, 0)
			if n := notes(t, svc); len(n) != 1 || n[0].Kind != tt.note {
				t.Fatalf("lost: Home lists %+v", n)
			}
			refunds := len(w.refundsOf(t, p))
			for told := 1; told <= 2; told++ {
				toldAs(t, w, prov, p, provider.DisputeWon, tt.change, told)
				won := w.trailOf(t, payments.ActionDisputeWon)
				if got := w.payment(t, p.ID); got.Status != tt.status || len(w.refundsOf(t, p)) != refunds ||
					w.reread(t, sooner).Status != tt.invoice || len(won) != 1 ||
					len(w.trailOf(t, payments.ActionDisputeReversed)) != 0 {
					t.Fatalf("won late, told %d times: the payment is %s, and the trail says %+v", told, got.Status, won)
				}
				if d := detailsOf(t, won[0]); d["now"] != tt.status || d["number"] != p.Number ||
					!strings.HasPrefix(fmt.Sprint(d["dispute"]), "du_dev_") {
					t.Errorf("the trail's entry says %v", d)
				}
				if n := notes(t, svc); len(n) != 0 {
					t.Errorf("won late, Home lists %+v", n)
				}
			}
		})
	}
}

// A payment refunded in part and then disputed for the whole charge, and
// lost, has what was left recorded lost, all of it and no more, which Home
// lists for staff to check at the provider: it usually gives back what was
// refunded before. Won late, what the loss took comes back, the refund
// staff gave stands, and Home lists the reversal in the note's place.
func TestAPartRefundThenADisputeForAllLostThenWonLate(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, sooner, p := paidOnline(t, w, prov)
	if _, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
		Amount: 100000, Reason: models.RefundCustomerAsked,
	}); err != nil {
		t.Fatal(err)
	}
	simulate(t, prov, p, devpay.SimulateDispute)
	box.takeIn(t, prov, svc, "charge.dispute.created")
	apply(t, svc, 1)
	whole := func(d *provider.Dispute) { d.Amount = soonerPaid + soonerFee }
	toldAs(t, w, prov, p, provider.DisputeLost, whole, 0)
	left := p.Gross() - 100000
	if inv := w.reread(t, sooner); inv.Balance() != soonerPaid || inv.AmountPaid != 0 {
		t.Errorf("lost: the invoice owes %d, paid %d; want all of it owed", inv.Balance(), inv.AmountPaid)
	}
	if n := notes(t, svc); len(n) != 1 || n[0].Kind != payments.NoteOver || n[0].Amount != left {
		t.Errorf("lost: Home lists %+v; want %d recorded lost", n, left)
	}
	toldAs(t, w, prov, p, provider.DisputeWon, whole, 1)
	w.keptReversed(t, p, 1)
	rs, _ := reversedOf(w.refundsOf(t, p))
	if inv, got := w.reread(t, sooner), w.payment(t, p.ID); inv.Balance() != 100000 ||
		got.Status != models.PaymentPartRefunded || len(rs) != 1 || rs[0].Reason != models.RefundCustomerAsked {
		t.Errorf("won late: the invoice owes %d, the payment is %s, with refunds %+v", inv.Balance(), got.Status, rs)
	}
	lost, err := svc.LostDisputes(t.Context(), "2026-11-17")
	if n := notes(t, svc); err != nil || len(lost) != 0 || len(n) != 1 || n[0].Kind != payments.NoteReversed ||
		n[0].Amount != left {
		t.Errorf("won late: Home lists %+v lost and %+v, %v", lost, n, err)
	}
}

// An invoice on autopay paid from its link, whose payment's dispute is lost,
// then won late, then lost again: each loss leaves the invoice to be paid
// by hand, and autopay never charges it; the money and Home follow the last
// word, which a replay of it does not change.
func TestALossWonLateAndLostAgainOnAutopay(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, harbor, _, inv := w.autopaid(t, prov, models.MethodCard, card(cardPays))
	out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0434"}, Method: models.MethodCard},
		Token:  card(cardPays),
	})
	if err != nil {
		t.Fatal(err)
	}
	p := out.Payment.Payment
	simulate(t, prov, p, devpay.SimulateDispute)
	box.takeIn(t, prov, svc, "charge.dispute.created")
	apply(t, svc, 1)
	simulate(t, prov, p, devpay.SimulateDisputeLost)
	box.takeIn(t, prov, svc, "charge.dispute.closed")
	apply(t, svc, 1)
	if got := w.reread(t, inv); got.Status != models.InvoiceDue || got.AutopayState != models.AutopayStopped {
		t.Fatalf("lost: the invoice is %s, autopay %q", got.Status, got.AutopayState)
	}
	toldOf(t, w, prov, p, provider.DisputeWon, 0)
	w.keptReversed(t, p, 0)
	if got := w.reread(t, inv); got.Status != models.InvoicePaid {
		t.Fatalf("won late: the invoice is %s, with refunds %+v", got.Status, w.refundsOf(t, p))
	}
	// Lost again, the dispute makes a loss of its own, beside the first,
	// which stays reversed.
	toldOf(t, w, prov, p, provider.DisputeLost, 1)
	for told := 1; told <= 2; told++ {
		got := w.reread(t, inv)
		lost, err := svc.LostDisputes(t.Context(), "2026-11-17")
		w.keptReversed(t, p, 1)
		if err != nil || got.Status != models.InvoiceDue || got.AutopayState != models.AutopayStopped ||
			w.payment(t, p.ID).Status != models.PaymentRefunded || len(lost) != 1 {
			t.Fatalf("lost again, told %d times: the invoice is %s, autopay %q, refunds %+v, Home lists %+v lost, %v",
				told, got.Status, got.AutopayState, w.refundsOf(t, p), lost, err)
		}
		if n := notes(t, svc); len(n) != 0 {
			t.Errorf("lost again, Home lists %+v", n)
		}
		w.waitAgain(t, w.latestEvent(t))
		prov.chargeAs = standingAt(provider.DisputeLost, nil)
		apply(t, paying(t, w, prov), 1)
	}
	if res, err := svc.ChargeAutopay(t.Context(), "2027-02-28", true); err != nil || res.Tried != 0 ||
		len(w.autopayTries(t)) != 0 {
		t.Errorf("autopay after the second loss came to %+v, %v, with tries %+v", res, err, w.autopayTries(t))
	}
}

// An invoice of a customer on autopay, paid from its link before autopay's
// day, whose payment's dispute is then lost, is left to be paid by hand, as
// one whose money went back by a refund is: autopay never charges the card
// that disputed it for it again, nor tells the customer it will, and stays
// on for the customer.
func TestAnInvoiceWhoseDisputeWasLostIsLeftToBePaidByHand(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, harbor, _, inv := w.autopaid(t, prov, models.MethodCard, card(cardPays))
	out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0434"}, Method: models.MethodCard},
		Token:  card(cardPays),
	})
	if err != nil {
		t.Fatal(err)
	}
	p := out.Payment.Payment
	simulate(t, prov, p, devpay.SimulateDispute)
	box.takeIn(t, prov, svc, "charge.dispute.created")
	apply(t, svc, 1)
	simulate(t, prov, p, devpay.SimulateDisputeLost)
	box.takeIn(t, prov, svc, "charge.dispute.closed")
	apply(t, svc, 1)
	got := w.reread(t, inv)
	if got.Status != models.InvoiceDue || got.AutopayState != models.AutopayStopped || got.AutopayHeldUntil != nil {
		t.Fatalf("the invoice is %s, autopay %s", got.Status, got.AutopayState)
	}
	trail := w.trailOf(t, payments.ActionRefunded)
	if shares := detailsOf(t, trail[len(trail)-1])["invoices"].([]any); len(shares) != 1 ||
		shares[0].(map[string]any)["autopay"] != models.AutopayStopped {
		t.Errorf("the trail's entry says %v", shares)
	}
	before := len(w.outbox(t))
	pass(t, svc, "2026-12-20", payments.AutopayPass{})
	if res, err := svc.ChargeAutopay(t.Context(), "2027-01-07", true); err != nil || res != (payments.AutopayPass{}) ||
		len(w.autopayTries(t)) != 0 || len(w.outbox(t)) != before {
		t.Errorf("autopay came to %+v, %v, with tries %+v", res, err, w.autopayTries(t))
	}
	if c := w.customerNow(t, harbor); c.Autopay != models.AutopayOn {
		t.Errorf("the customer's autopay is %s", c.Autopay)
	}
}

// With the database failing, a dispute decided again after its loss changes
// nothing: the event waits for its next try, saying what was being done, and
// the refund the loss made stands.
func TestALostDisputeDecidedAgainWhenTheDatabaseFails(t *testing.T) {
	for _, tt := range []struct {
		name string
		// paidAgain pays the invoice again by check before the dispute is
		// won, which leaves the money to staff.
		paidAgain bool
		status    provider.DisputeStatus
		fault     testsupport.Fault
		says      string
	}{
		{"open, reading the refunds", false, provider.DisputeOpen,
			testsupport.Fault{Op: testsupport.Query, Table: "refunds"}, "read the refunds of PAY-2026-0001"},
		{"won, what the refund came off", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Query, Table: "refund_allocations"},
			"read what the dispute of PAY-2026-0001 took off its invoices"},
		{"won, its invoices", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			"find the invoices the dispute of PAY-2026-0001 took money off"},
		{"won, its customer", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the payment's customer"},
		{"won, what it paid", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Query, Table: "payment_allocations"}, "read what PAY-2026-0001 paid"},
		{"won, what went back", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Query, Table: "refund_allocations", After: 1},
			"read what went back of PAY-2026-0001"},
		{"won, taking back what it came off", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Delete, Table: "refund_allocations"},
			"take back what the dispute of PAY-2026-0001 took off its invoices"},
		{"won, marking the refund reversed", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Update, Table: "refunds"},
			"mark the refund the dispute of PAY-2026-0001 made reversed"},
		{"won, the payment", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Update, Table: "payments"},
			"give PAY-2026-0001 back what its dispute took"},
		{"won, the invoice", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, "mark INV-2026-0406 paid"},
		{"won, the trail", false, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record payments.dispute_reversed"},
		{"won after it was paid again, out of dispute", true, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Update, Table: "payments"}, "take PAY-2026-0001 out of dispute"},
		{"won after it was paid again, reading the trail", true, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Query, Table: "activity"}, "read the trail of PAY-2026-0001"},
		{"won after it was paid again, the trail", true, provider.DisputeWon,
			testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record payments.dispute_reversed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			_, sooner, p := lostOnline(t, w, prov, box)
			if tt.paidAgain {
				var harbor models.Customer
				if err := w.db.Take(&harbor, p.CustomerID).Error; err != nil {
					t.Fatal(err)
				}
				w.record(t, check(harbor, w.reread(t, sooner), soonerPaid))
				if err := w.db.Model(&models.Payment{}).Where("id = ?", p.ID).
					Update("status", models.PaymentDisputed).Error; err != nil {
					t.Fatal(err)
				}
			}
			testsupport.Fail(t, w.db, tt.fault)
			prov.chargeAs = standingAt(tt.status, nil)
			kind, typ := provider.EventDisputeClosed, "charge.dispute.closed"
			if tt.status == provider.DisputeOpen {
				kind, typ = provider.EventDisputed, "charge.dispute.created"
			}
			tell(t, w, prov, provider.Event{
				ID: "evt_failing", Type: typ, Kind: kind, ChargeID: p.ProviderCharge, PaymentID: p.ProviderPayment,
			})
			apply(t, paying(t, w, prov), 1)
			if e := w.latestEvent(t); e.Status != models.EventPending || !strings.Contains(e.LastError, tt.says) {
				t.Errorf("the event came to %+v", e)
			}
			// The refunds are read but where reading them is what fails.
			if tt.fault.Table == "refunds" && tt.fault.Op == testsupport.Query {
				return
			}
			if rs := w.refundsOf(t, p); len(rs) != 1 || rs[0].Reason != models.RefundDisputeLost || rs[0].Reversed() {
				t.Errorf("the refunds are %+v; want the loss standing", rs)
			}
		})
	}
}

// With the database failing, what a dispute lost left for staff is not
// recorded, for one lost for more than was left of the payment, after the
// refund its loss made, and one in another currency alike: the event waits
// for its next try, saying what was being done.
func TestADisputeLostBeyondThePaymentWhenTheDatabaseFails(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*provider.Dispute)
		fault  testsupport.Fault
		says   string
	}{
		{"for more, reading the trail", func(d *provider.Dispute) { d.Amount *= 2 },
			testsupport.Fault{Op: testsupport.Query, Table: "activity"}, "read the trail of PAY-2026-0001"},
		{"for more, its customer", func(d *provider.Dispute) { d.Amount *= 2 },
			testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the payment's customer"},
		{"for more, the trail", func(d *provider.Dispute) { d.Amount *= 2 },
			testsupport.Fault{Op: testsupport.Create, Table: "activity", After: 1}, "record payments.dispute_over"},
		{"in another currency, its customer", func(d *provider.Dispute) { d.Currency = "cad" },
			testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the payment's customer"},
		{"in another currency, the trail", func(d *provider.Dispute) { d.Currency = "cad" },
			testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record payments.dispute_currency"},
		{"in another currency, out of dispute", func(d *provider.Dispute) { d.Currency = "cad" },
			testsupport.Fault{Op: testsupport.Update, Table: "payments"}, "take PAY-2026-0001 out of dispute"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, _, p := disputedOnline(t, w, prov, box)
			simulate(t, prov, p, devpay.SimulateDisputeLost)
			prov.chargeAs = standingAt(provider.DisputeLost, tt.change)
			box.takeIn(t, prov, svc, "charge.dispute.closed")
			testsupport.Fail(t, w.db, tt.fault)
			apply(t, paying(t, w, prov), 1)
			if e := w.eventOf(t, "charge.dispute.closed"); e.Status != models.EventPending ||
				!strings.Contains(e.LastError, tt.says) {
				t.Errorf("the event came to %+v", e)
			}
			if got := w.payment(t, p.ID); got.Status != models.PaymentDisputed || len(w.refundsOf(t, p)) != 0 {
				t.Errorf("the payment is %s, with refunds %+v", got.Status, w.refundsOf(t, p))
			}
		})
	}
}

// With the database failing, what disputes' ends told staff is not found,
// and the error says what was being looked for.
func TestDisputeNotesWhenTheDatabaseFails(t *testing.T) {
	w := ledger(t)
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "activity"})
	got, err := w.svc.DisputeNotes(t.Context(), now.AddDate(0, 0, -21))
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "disputes told staff") || got != nil {
		t.Errorf("notes = %+v, %v; want the database's error", got, err)
	}
}

// What disputes' ends told staff is listed from the trail, the latest first,
// each by its kind and the amount its kind says, while it is the last word
// on its dispute: one a later entry about the same dispute takes the place
// of, a win or the refund of a loss again, is left out, and so is one told
// before the moment asked from. A refund that no dispute made takes the
// place of nothing.
func TestDisputeNotesLately(t *testing.T) {
	w := ledger(t)
	note := func(number, action, details string, at time.Time) {
		t.Helper()
		var p models.Payment
		if err := w.db.Where("number = ?", number).Take(&p).Error; err != nil {
			t.Fatal(err)
		}
		if err := w.db.Create(&models.Activity{
			OccurredAt: at, ActorKind: models.ActorSystem, ActorName: "Stripe", Action: action, Details: details,
			CustomerID: &p.CustomerID, SubjectKind: models.SubjectPayment, SubjectID: &p.ID,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	note("PAY-2026-0002", payments.ActionDisputeReversed,
		`{"amount": 18000, "currency": "USD", "settled": true, "dispute": "du_6"}`, now.Add(-6*time.Hour))
	note("PAY-2026-0002", payments.ActionRefunded,
		`{"amount": 18000, "currency": "USD", "reason": "dispute_lost", "provider_refund": "du_6"}`, now.Add(-5*time.Hour))
	note("PAY-2026-0002", payments.ActionDisputeReversed,
		`{"amount": 25000, "currency": "USD", "settled": true, "dispute": "du_2"}`, now.Add(-4*time.Hour))
	note("PAY-2026-0003", payments.ActionDisputeReversed,
		`{"amount": 145000, "currency": "USD", "settled": false, "dispute": "du_3"}`, now.Add(-3*time.Hour))
	note("PAY-2026-0004", payments.ActionDisputeCurrency, `{"amount": 9000, "currency": "CAD", "dispute": "du_7"}`,
		now.Add(-150*time.Minute))
	note("PAY-2026-0004", payments.ActionDisputeOver,
		`{"amount": 43300, "currency": "USD", "left": 33300, "over": 10000, "dispute": "du_4"}`, now.Add(-2*time.Hour))
	note("PAY-2026-0004", payments.ActionDisputeWon, `{"currency": "USD", "dispute": "du_7"}`, now.Add(-90*time.Minute))
	note("PAY-2026-0005", payments.ActionDisputeCurrency, `{"amount": 41000, "currency": "EUR", "dispute": "du_5"}`,
		now.Add(-time.Hour))
	note("PAY-2026-0004", payments.ActionRefunded,
		`{"amount": 500, "currency": "USD", "reason": "at_provider", "provider_refund": "re_1"}`, now.Add(-time.Minute))
	note("PAY-2026-0005", payments.ActionDisputeOver, `{"left": 500, "dispute": "du_8"}`, now.AddDate(0, -1, 0))
	got := notes(t, w.svc)
	kinds := make([]string, len(got))
	for i, n := range got {
		kinds[i] = fmt.Sprintf("%s %s %d %s", n.Kind, n.Number, n.Amount, n.Currency)
	}
	want := []string{
		"currency PAY-2026-0005 41000 EUR", "over PAY-2026-0004 33300 USD", "reversed_by_hand PAY-2026-0003 145000 USD",
		"reversed PAY-2026-0002 25000 USD",
	}
	if !reflect.DeepEqual(kinds, want) || got[0].Customer != "Copperline Logistics" || got[0].Slug == "" ||
		!got[0].At.Equal(now.Add(-time.Hour)) {
		t.Errorf("notes = %v (%+v); want %v", kinds, got, want)
	}
}

// A lost dispute reversed is money that came back, which nothing counts as
// gone but its payment's page, which lists the loss, marked reversed: the
// Refunds tab neither lists it nor adds it up, nor counts it among the
// payments' refunds, all of the payment can go back again, and Home lists
// no dispute lost. A refund given since stands beside it, and is all the
// tab lists. The stand-in reverses the loss as Stripe does, with
// charge.dispute.funds_reinstated.
func TestALostDisputeReversedIsNoRefund(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, p := lostOnline(t, w, prov, box)
	simulate(t, prov, p, devpay.SimulateDisputeReversed)
	box.takeIn(t, prov, svc, "charge.dispute.funds_reinstated")
	apply(t, svc, 1)
	if lost, err := svc.LostDisputes(t.Context(), "2026-11-17"); err != nil || len(lost) != 0 {
		t.Errorf("Home lists %+v lost, %v", lost, err)
	}

	f, err := svc.Get(t.Context(), p.Number)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Refunds) != 1 || !f.Refunds[0].Refund.Reversed() || f.Refunds[0].Refund.Amount != p.Gross() ||
		len(f.Refunds[0].Off) != 0 {
		t.Errorf("its page lists %+v; want the loss, reversed, off no invoice", f.Refunds)
	}
	if amount, fee := f.Left(); f.Refunded() != 0 || amount != p.Amount || fee != p.Fee {
		t.Errorf("refunded %d, with %d and %d left; want none gone and all of it left", f.Refunded(), amount, fee)
	}
	page, err := svc.Refunds(t.Context(), 25, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 0 || len(page.Items) != 0 || len(page.ThisYear) != 1 || page.ThisYear[0].Amount != 0 {
		t.Errorf("the Refunds tab lists %d of %d, this year's coming to %+v; want none", len(page.Items), page.Total,
			page.ThisYear)
	}
	figures, err := svc.Figures(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if figures.Refunds != 0 {
		t.Errorf("Payments counts %d refunds; want none", figures.Refunds)
	}

	if _, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
		Amount: 1000, Reason: models.RefundCustomerAsked,
	}); err != nil {
		t.Fatalf("a refund since: %v", err)
	}
	w.keptReversed(t, p, 1)
	if page, err = svc.Refunds(t.Context(), 25, 0); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Refund.Amount != 1000 ||
		page.ThisYear[0].Amount != 1000 {
		t.Errorf("the Refunds tab lists %+v of %d, this year's coming to %+v; want the refund since alone",
			page.Items, page.Total, page.ThisYear)
	}
	if got := w.payment(t, p.ID); got.Status != models.PaymentPartRefunded {
		t.Errorf("the payment is %s; want part refunded by the refund since", got.Status)
	}
}
