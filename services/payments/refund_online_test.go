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
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// What Harbor's card paid of INV-2026-0406 alone, and the fee it carried on
// top at the paying world's 3% and 30¢.
const (
	soonerPaid int64 = 233730
	soonerFee  int64 = 7042
)

// paidOnline is the paying world's service, through prov, once Harbor has
// paid INV-2026-0406 alone by card online: PAY-2026-0001, of soonerPaid and
// soonerFee.
func paidOnline(t *testing.T, w *world, prov online) (*payments.Service, models.Customer, models.Invoice,
	models.Payment) {
	t.Helper()
	harbor, sooner, _ := harborOwes(t, w)
	svc := paying(t, w, prov)
	out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0406"}, Method: models.MethodCard},
		Token:  card(cardPays),
	})
	if err != nil {
		t.Fatal(err)
	}
	p := out.Payment.Payment
	if p.Number != "PAY-2026-0001" || p.Amount != soonerPaid || p.Fee != soonerFee {
		t.Fatalf("paid %+v", p)
	}
	return svc, harbor, sooner, p
}

// givenBack is how much of the payment the stand-in has given back to the
// card.
func givenBack(t *testing.T, prov online, p models.Payment) int64 {
	t.Helper()
	taken, err := prov.Provider.Payment(t.Context(), p.ProviderPayment)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := prov.Provider.Charge(t.Context(), taken.ChargeID)
	if err != nil {
		t.Fatal(err)
	}
	return ch.AmountRefunded
}

// detailsOf is what the trail's latest refund says.
func (w *world) detailsOf(t *testing.T) map[string]any {
	t.Helper()
	trail := w.trailOf(t, payments.ActionRefunded)
	if len(trail) == 0 {
		t.Fatal("the trail has no refund")
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(trail[len(trail)-1].Details), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// A payment made online goes back through the provider, to the card, as
// asked: the card fee with it when staff ask for that too, in the same share
// of what is left of it as of all that is left, and otherwise kept. The
// refund keeps the provider's ID for it, and what of it was the fee; only the
// rest comes off the invoice, which is owed that much again.
func TestRefundingAPaymentMadeOnline(t *testing.T) {
	tests := []struct {
		name string
		in   payments.RefundInput
		// fee is how much of it was the card fee, and owed what the invoice
		// is owed again.
		fee, owed int64
		status    string
		// left and feeLeft are what can still go back of what it paid and of
		// its fee.
		left, feeLeft int64
	}{
		{"all of it, the fee too", payments.RefundInput{Amount: soonerPaid + soonerFee, Fee: true},
			soonerFee, soonerPaid, models.PaymentRefunded, 0, 0},
		{"all it paid, the fee kept", payments.RefundInput{Amount: soonerPaid},
			0, soonerPaid, models.PaymentPartRefunded, 0, soonerFee},
		// 100000 of 240772 left is the same share as 2924.76 of the 7042
		// fee, which rounds to 2925.
		{"part, the fee too in the same share", payments.RefundInput{Amount: 100000, Fee: true},
			2925, 100000 - 2925, models.PaymentPartRefunded, soonerPaid - (100000 - 2925), soonerFee - 2925},
		{"part, the fee kept", payments.RefundInput{Amount: 100000},
			0, 100000, models.PaymentPartRefunded, soonerPaid - 100000, soonerFee},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			var backs []provider.RefundRequest
			prov := stand()
			prov.backs = &backs
			svc, _, sooner, p := paidOnline(t, w, prov)
			in := tt.in
			in.Reason = models.RefundCustomerAsked
			f, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", in)
			if err != nil {
				t.Fatal(err)
			}
			want := []provider.RefundRequest{{
				Reference: "PAY-2026-0001:0", PaymentID: p.ProviderPayment, ChargeID: p.ProviderCharge, Amount: in.Amount,
				Currency: p.Currency,
			}}
			if !reflect.DeepEqual(backs, want) {
				t.Errorf("the provider was asked %+v, want %+v", backs, want)
			}
			if got := givenBack(t, prov, p); got != in.Amount {
				t.Errorf("the card was given back %d, want %d", got, in.Amount)
			}
			if len(f.Refunds) != 1 {
				t.Fatalf("refunds = %+v", f.Refunds)
			}
			r := f.Refunds[0].Refund
			if r.Amount != in.Amount || r.Fee != tt.fee || !strings.HasPrefix(r.ProviderRefund, "re_dev_") {
				t.Errorf("refund = %+v, want %d with %d of fee", r, in.Amount, tt.fee)
			}
			if f.Payment.Status != tt.status {
				t.Errorf("the payment is %s, want %s", f.Payment.Status, tt.status)
			}
			if left, fee := f.Left(); left != tt.left || fee != tt.feeLeft {
				t.Errorf("left %d and %d of the fee, want %d and %d", left, fee, tt.left, tt.feeLeft)
			}
			if got := w.reread(t, sooner); got.Balance() != tt.owed || got.Status != models.InvoiceDue {
				t.Errorf("the invoice is owed %d, %s; want %d, due", got.Balance(), got.Status, tt.owed)
			}
			details := w.detailsOf(t)
			off, _ := json.Marshal(details["invoices"])
			if details["amount"] != float64(in.Amount) || details["fee"] != float64(tt.fee) ||
				details["card"] != "visa" || details["last4"] != "4242" || details["unapplied"] != nil ||
				string(off) != fmt.Sprintf(`[{"amount":%d,"due":true,"number":"INV-2026-0406"}]`, tt.owed) {
				t.Errorf("the trail says %v", details)
			}
		})
	}
}

// Given back in parts, each refund asks the provider under a reference of its
// own, naming what went back before it, and the last takes the last of the
// fee, to the cent. Once all of it has gone back, nothing more is asked of the
// provider.
func TestGivingBackAPaymentMadeOnlineInParts(t *testing.T) {
	w := newWorld(t)
	var backs []provider.RefundRequest
	prov := stand()
	prov.backs = &backs
	svc, _, sooner, p := paidOnline(t, w, prov)
	part := payments.RefundInput{Amount: 100000, Fee: true, Reason: models.RefundCustomerAsked}
	if _, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", part); err != nil {
		t.Fatal(err)
	}
	rest := payments.RefundInput{Amount: soonerPaid + soonerFee - 100000, Fee: true, Reason: models.RefundNotDelivered}
	f, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", rest)
	if err != nil {
		t.Fatal(err)
	}
	if len(backs) != 2 || backs[0].Reference != "PAY-2026-0001:0" || backs[1].Reference != "PAY-2026-0001:100000" ||
		backs[1].Amount != rest.Amount {
		t.Errorf("the provider was asked %+v", backs)
	}
	if len(f.Refunds) != 2 || f.Refunds[0].Refund.Fee != 2925 || f.Refunds[1].Refund.Fee != soonerFee-2925 ||
		f.Refunds[0].Refund.ProviderRefund == f.Refunds[1].Refund.ProviderRefund {
		t.Errorf("refunds = %+v", f.Refunds)
	}
	if f.Payment.Status != models.PaymentRefunded || f.Refunded() != soonerPaid+soonerFee {
		t.Errorf("the payment is %s, %d refunded", f.Payment.Status, f.Refunded())
	}
	if got := givenBack(t, prov, p); got != soonerPaid+soonerFee {
		t.Errorf("the card was given back %d", got)
	}
	if got := w.reread(t, sooner); got.AmountPaid != 0 || got.Status != models.InvoiceDue {
		t.Errorf("the invoice = %+v", got)
	}

	_, err = svc.Refund(t.Context(), sam, "PAY-2026-0001", part)
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || len(backs) != 2 {
		t.Errorf("refunding it again = %v, the provider asked %d times", err, len(backs))
	}
}

// With all it paid given back and the fee kept, the fee is all that is left:
// it goes back only when asked for, and comes off no invoice.
func TestGivingBackOnlyTheCardFee(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	svc, _, sooner, p := paidOnline(t, w, prov)
	if _, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
		Amount: soonerPaid, Reason: models.RefundCustomerAsked,
	}); err != nil {
		t.Fatal(err)
	}
	before := w.snapshot(t)
	_, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
		Amount: soonerFee, Reason: models.RefundCustomerAsked,
	})
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "fee" ||
		e.Message != "Only the card fee of PAY-2026-0001 is left to give back." {
		t.Errorf("keeping the fee = %v on %q", err, field)
	}
	if w.snapshot(t) != before {
		t.Error("a refused refund changed something")
	}

	f, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
		Amount: soonerFee, Fee: true, Reason: models.RefundCustomerAsked,
	})
	if err != nil {
		t.Fatal(err)
	}
	last := f.Refunds[len(f.Refunds)-1]
	if last.Refund.Amount != soonerFee || last.Refund.Fee != soonerFee || len(last.Off) != 0 ||
		f.Payment.Status != models.PaymentRefunded {
		t.Errorf("the fee went back as %+v, the payment %s", last, f.Payment.Status)
	}
	if got := w.reread(t, sooner); got.Balance() != soonerPaid {
		t.Errorf("the invoice is owed %d", got.Balance())
	}
	if got := givenBack(t, prov, p); got != soonerPaid+soonerFee {
		t.Errorf("the card was given back %d", got)
	}
	if off, _ := json.Marshal(w.detailsOf(t)["invoices"]); string(off) != "[]" {
		t.Errorf("the trail says it came off %s", off)
	}
}

// What can't be given back is refused, saying why, before anything is
// recorded: more than is left, a refund the provider refuses or fails to
// make, and one of a payment made through a provider the server no longer
// takes payments through. The card gets nothing back.
func TestRefundingOnlineRefuses(t *testing.T) {
	tests := []struct {
		name string
		in   payments.RefundInput
		// refundErr is what the provider fails with; name is the provider
		// the server takes payments through now, when not the one paid
		// through, and none that it takes none.
		refundErr error
		name2     string
		none      bool
		// plain is a failure of BillCycle's own, which is no refusal.
		plain bool
		code  apierr.Code
		field string
		says  string
	}{
		{name: "more than it paid, the fee kept", in: payments.RefundInput{Amount: soonerPaid + 1},
			code: apierr.CodeValidation, field: "amount", says: "No more than $2,337.30 of PAY-2026-0001 can go back."},
		{name: "more than it paid and its fee", in: payments.RefundInput{Amount: soonerPaid + soonerFee + 1, Fee: true},
			code: apierr.CodeValidation, field: "amount", says: "No more than $2,407.72 of PAY-2026-0001 can go back."},
		{name: "less left at the provider", in: payments.RefundInput{Amount: 100},
			refundErr: fmt.Errorf("refund: %w", provider.ErrNothingToRefund), code: apierr.CodeConflict,
			says: "The payment provider has less of PAY-2026-0001 left to give back than that: some of it may have " +
				"been refunded there, or taken back by the card's bank."},
		{name: "the provider out of reach", in: payments.RefundInput{Amount: 100},
			refundErr: fmt.Errorf("refund: %w", provider.ErrUnavailable), code: apierr.CodeUnavailable,
			says: "The payment provider can't be reached just now. Try again in a minute."},
		{name: "a provider that refunds in its own dashboard only", in: payments.RefundInput{Amount: 100},
			refundErr: fmt.Errorf("refund: %w", errors.ErrUnsupported), code: apierr.CodeConflict,
			says: "PAY-2026-0001 can't be refunded from here: refund it in Stripe stand-in."},
		{name: "the provider refusing for a reason of its own", in: payments.RefundInput{Amount: 100},
			refundErr: &provider.RefusedError{Why: "It is too old to refund.", Err: errors.New("refused")},
			code:      apierr.CodeConflict, says: "Stripe stand-in won't refund PAY-2026-0001. It is too old to refund."},
		{name: "the provider failing", in: payments.RefundInput{Amount: 100},
			refundErr: errors.New("the provider broke"), plain: true},
		{name: "paid through another provider", in: payments.RefundInput{Amount: 100}, name2: "stripe",
			code: apierr.CodeConflict, says: "PAY-2026-0001 was paid through a payment provider this server no " +
				"longer takes payments through: refund it there."},
		{name: "no provider now", in: payments.RefundInput{Amount: 100}, none: true,
			code: apierr.CodeConflict, says: "PAY-2026-0001 was paid through a payment provider this server no " +
				"longer takes payments through: refund it there."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			_, _, _, p := paidOnline(t, w, prov)
			asking := prov
			asking.refundErr = tt.refundErr
			if tt.name2 != "" {
				asking.name = tt.name2
			}
			var taking payments.Online = asking
			if tt.none {
				taking = nil
			}
			svc := payments.New(w.db, w.rules, w.counts, w.receipts,
				payments.Options{Cards: taking, Now: func() time.Time { return w.clock }}, testsupport.Logger())
			before := w.snapshot(t)
			in := tt.in
			in.Reason = models.RefundCustomerAsked
			_, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", in)
			if tt.plain {
				if _, ok := apierr.As(err); ok || err == nil {
					t.Errorf("got %v, want a failure of BillCycle's own", err)
				}
			} else if e, field := refusal(t, err); e.Code != tt.code || field != tt.field || e.Message != tt.says {
				t.Errorf("got %s %q on %q, want %s %q on %q", e.Code, e.Message, field, tt.code, tt.says, tt.field)
			}
			if w.snapshot(t) != before {
				t.Error("a refused refund changed something")
			}
			if got := givenBack(t, prov, p); got != 0 {
				t.Errorf("the card was given back %d", got)
			}
		})
	}
}

// A refund asked for again is the same refund, never a second: the provider
// answers the one it made under the same reference, as when the transaction
// that was to record it never did, and a refund it answers that is recorded
// already is not recorded twice.
func TestARefundAskedForAgain(t *testing.T) {
	t.Run("made at the provider, never recorded", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		svc, _, _, p := paidOnline(t, w, prov)
		earlier, err := prov.Provider.Refund(t.Context(), provider.RefundRequest{
			Reference: "PAY-2026-0001:0", PaymentID: p.ProviderPayment, Amount: 50000,
		})
		if err != nil {
			t.Fatal(err)
		}
		f, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
			Amount: 50000, Reason: models.RefundCustomerAsked,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Refunds) != 1 || f.Refunds[0].Refund.ProviderRefund != earlier.ID {
			t.Errorf("refunds = %+v, want the one made earlier, %s", f.Refunds, earlier.ID)
		}
		if got := givenBack(t, prov, p); got != 50000 {
			t.Errorf("the card was given back %d, want 50000 once", got)
		}
	})
	t.Run("recorded already", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		svc, _, _, _ := paidOnline(t, w, prov)
		first, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
			Amount: 50000, Reason: models.RefundCustomerAsked,
		})
		if err != nil {
			t.Fatal(err)
		}
		answers := prov
		answers.refund = &provider.Refund{ID: first.Refunds[0].Refund.ProviderRefund, Amount: 50000, Currency: "usd"}
		before := w.snapshot(t)
		f, err := paying(t, w, answers).Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
			Amount: 50000, Reason: models.RefundCustomerAsked,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Refunds) != 1 || f.Payment.Status != models.PaymentPartRefunded {
			t.Errorf("refunds = %+v, the payment %s", f.Refunds, f.Payment.Status)
		}
		if w.snapshot(t) != before {
			t.Error("a refund recorded already was recorded again")
		}
	})
}

// The refund is what was asked for, as recorded; the provider giving back
// another amount, or in another currency, is logged loudly. One the provider
// has yet to finish is recorded as made, and the log says so.
func TestTheProviderGivingBackOtherThanAsked(t *testing.T) {
	tests := []struct {
		name              string
		answer            provider.Refund
		logged, finishing bool
	}{
		{"as asked", provider.Refund{ID: "re_dev_as_asked", Amount: 50000, Currency: "usd"}, false, false},
		{"as asked, its currency unsaid", provider.Refund{ID: "re_dev_unsaid", Amount: 50000}, false, false},
		{"another amount", provider.Refund{ID: "re_dev_less", Amount: 49999, Currency: "usd"}, true, false},
		{"another currency", provider.Refund{ID: "re_dev_euros", Amount: 50000, Currency: "eur"}, true, false},
		{"to be finished", provider.Refund{ID: "re_dev_pending", Amount: 50000, Currency: "usd", Pending: true},
			false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			paidOnline(t, w, prov)
			answers := prov
			answers.refund = &tt.answer
			var logs bytes.Buffer
			svc := payments.New(w.db, w.rules, w.counts, w.receipts,
				payments.Options{Cards: answers, Now: func() time.Time { return w.clock }},
				slog.New(slog.NewTextHandler(&logs, nil)))
			f, err := svc.Refund(t.Context(), sam, "PAY-2026-0001", payments.RefundInput{
				Amount: 50000, Reason: models.RefundCustomerAsked,
			})
			if err != nil {
				t.Fatal(err)
			}
			if r := f.Refunds[0].Refund; r.Amount != 50000 || r.ProviderRefund != tt.answer.ID {
				t.Errorf("refund = %+v", r)
			}
			if got := strings.Contains(logs.String(), "payment provider gave back another amount"); got != tt.logged {
				t.Errorf("logged %v, want %v:\n%s", got, tt.logged, logs.String())
			}
			if got := strings.Contains(logs.String(), "payment provider is finishing a refund"); got != tt.finishing {
				t.Errorf("logged it as being finished %v, want %v:\n%s", got, tt.finishing, logs.String())
			}
		})
	}
}

// What no invoice took of a payment made online, as when an invoice it was
// for was paid by check meanwhile, goes back first, as it paid for nothing:
// the invoice it paid stays paid until more than that goes back. Asked for
// from that invoice's page, the invoice comes first.
func TestRefundingWhatNoInvoiceTook(t *testing.T) {
	const later = 195750
	tests := []struct {
		name string
		in   payments.RefundInput
		// unapplied is how much came off what no invoice took, and off how
		// much came off the later invoice, which leaves it paid when none.
		unapplied, off int64
	}{
		{"less than no invoice took", payments.RefundInput{Amount: 100000}, 100000, 0},
		{"more than no invoice took", payments.RefundInput{Amount: 300000}, 233730, 300000 - 233730},
		{"from the invoice's page", payments.RefundInput{Amount: 100000, Invoice: "INV-2026-0435"}, 0, 100000},
		{"from the invoice's page, more than it was paid",
			payments.RefundInput{Amount: 300000, Invoice: "INV-2026-0435"}, 300000 - later, later},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, laterInv := harborOwes(t, w)
			prov := stand()
			svc := paying(t, w, prov)
			by := audit.Contact(harbor)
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
			in := tt.in
			in.Reason = models.RefundBilledByMistake
			f, err := svc.Refund(t.Context(), sam, p.Number, in)
			if err != nil {
				t.Fatal(err)
			}
			if left, _ := f.Left(); left != p.Amount-in.Amount {
				t.Errorf("left %d of %d", left, p.Amount)
			}
			got := w.reread(t, laterInv)
			wantStatus := models.InvoicePaid
			if tt.off > 0 {
				wantStatus = models.InvoiceDue
			}
			if got.AmountPaid != later-tt.off || got.Status != wantStatus {
				t.Errorf("the later invoice is paid %d, %s; want %d, %s", got.AmountPaid, got.Status, later-tt.off,
					wantStatus)
			}
			if got := w.reread(t, sooner); got.Status != models.InvoicePaid {
				t.Errorf("the invoice paid by check is %s", got.Status)
			}
			details := w.detailsOf(t)
			wantOff := "[]"
			if tt.off > 0 {
				wantOff = fmt.Sprintf(`[{"amount":%d,"due":true,"number":"INV-2026-0435"}]`, tt.off)
			}
			off, _ := json.Marshal(details["invoices"])
			var wantUnapplied any
			if tt.unapplied > 0 {
				wantUnapplied = float64(tt.unapplied)
			}
			if string(off) != wantOff || details["unapplied"] != wantUnapplied {
				t.Errorf("the trail says %v", details)
			}
		})
	}
}

// What can still go back of a payment is what it paid and its fee, less what
// went back already, and nothing of one still clearing, one that failed, one
// all of which went back, or one disputed.
func TestWhatCanStillGoBack(t *testing.T) {
	tests := []struct {
		status    string
		left, fee int64
	}{
		{models.PaymentSucceeded, 5000, 0},
		{models.PaymentPending, 0, 0},
		{models.PaymentFailed, 0, 0},
		{models.PaymentRefunded, 0, 0},
		{models.PaymentDisputed, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
			f := w.record(t, check(c, inv, 5000))
			if err := w.db.Model(&f.Payment).Update("status", tt.status).Error; err != nil {
				t.Fatal(err)
			}
			got, err := w.svc.Get(t.Context(), "PAY-2026-0001")
			if err != nil {
				t.Fatal(err)
			}
			if left, fee := got.Left(); left != tt.left || fee != tt.fee {
				t.Errorf("Left = %d, %d; want %d, %d", left, fee, tt.left, tt.fee)
			}
		})
	}
}
