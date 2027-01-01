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
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// lossy takes the money and loses the answer, as a server that stops while
// it asks does, for as long as lost says.
type lossy struct {
	online
	lost *bool
}

func (l lossy) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	res, err := l.online.Pay(ctx, req)
	if *l.lost {
		return provider.Result{}, provider.ErrUnavailable
	}
	return res, err
}

// overheard is a service of w's paying through prov, as w's rules stand now,
// and what it logs.
func (w *world) overheard(prov payments.Online) (*payments.Service, *bytes.Buffer) {
	var logs bytes.Buffer
	return payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: prov, PayPage: payPage, MethodsPage: methodsPage, Now: func() time.Time { return w.clock },
	}, slog.New(slog.NewTextHandler(&logs, nil))), &logs
}

// lateFor are the lines of logs that say a try that had ended went through.
func lateFor(logs *bytes.Buffer) []string {
	var out []string
	for line := range strings.Lines(logs.String()) {
		if strings.Contains(line, "a try that had ended went through") {
			out = append(out, line)
		}
	}
	return out
}

// A charge the provider never answered, which autopay gave up on a day later
// and made again, may have gone through all the same. Once the provider says
// so, its money is collected as any other's: the charge made in its place paid
// the invoice, so all of it is the customer's account credit, with a receipt,
// and it is logged as a warning, by the try's reference. The try has become
// the payment, and is one of the year's charges; where autopay is with the
// invoice, its count of tries there and the one it lists, is as it was. Told
// of it again, BillCycle does nothing more.
func TestAChargeGivenUpThatWentThrough(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	var asked []provider.Request
	prov.asked = &asked
	box := catching(prov)
	lost := true
	charging, harbor, _, inv := w.autopaid(t, lossy{prov, &lost}, models.MethodCard, card(cardPays))
	pass(t, charging, "2026-12-08", payments.AutopayPass{})
	lost = false
	w.clock = now.Add(24 * time.Hour)
	pass(t, charging, "2026-12-09", payments.AutopayPass{Tried: 1, Charged: 1})
	if len(asked) != 2 || asked[0].Reference == asked[1].Reference {
		t.Fatalf("the provider was asked %+v", asked)
	}
	before := w.reread(t, inv)

	w.clock = now.Add(48 * time.Hour)
	svc, logs := w.overheard(prov)
	box.takeIn(t, prov, svc, "payment_intent.succeeded")
	apply(t, svc, 2)

	made := w.made(t)
	if len(made) != 2 || made[0].Unapplied != 0 {
		t.Fatalf("made %+v", made)
	}
	given, _ := w.tryOf(t, asked[0].Reference)
	again, _ := w.tryOf(t, asked[1].Reference)
	// 3% of $1,250.00, and 30 cents.
	const fee = 3780
	late := made[1]
	if late.Amount != 125000 || late.Fee != fee || late.Unapplied != 125000 || late.Status != models.PaymentSucceeded ||
		!late.Autopay || late.CustomerID != harbor.ID || late.Last4 != "4242" || late.ProviderPayment == "" ||
		late.ProviderPayment == made[0].ProviderPayment || late.ReceivedOn != "2026-12-10" {
		t.Errorf("the money that came late is %+v", late)
	}
	if given.Status != models.TrySucceeded || given.PaymentID == nil || *given.PaymentID != late.ID ||
		given.ProviderPayment != late.ProviderPayment || given.FailureMessage != "" ||
		!given.UpdatedAt.Equal(w.clock) {
		t.Errorf("the try given up is %+v", given)
	}
	if again.Status != models.TrySucceeded || again.PaymentID == nil || *again.PaymentID != made[0].ID {
		t.Errorf("the try made in its place is %+v", again)
	}
	if after := w.reread(t, inv); after.Status != models.InvoicePaid || after.AmountPaid != 125000 ||
		after.AutopayState != models.AutopayCharged || after.AutopayTries != 1 ||
		after.AutopayFirstOn != before.AutopayFirstOn || after.AutopayLastOn != before.AutopayLastOn ||
		!after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("the invoice is %+v, was %+v", after, before)
	}
	if a, err := svc.InvoiceAutopay(t.Context(), *inv.Number); err != nil || len(a.Tries) != 1 ||
		a.Tries[0].Payment != made[0].Number || a.Tries[0].Attempt != 1 {
		t.Errorf("autopay is with the invoice as %+v, %v", a, err)
	}
	if a, err := svc.AutopayFor(t.Context(), harbor.Slug); err != nil || a.ThisYear != (payments.AutopayYear{Charges: 2}) {
		t.Errorf("autopay charged %+v this year, %v", a.ThisYear, err)
	}
	trail := w.trailOf(t, payments.ActionPaidOnline)
	if len(trail) != 2 {
		t.Fatalf("the trail is %+v", trail)
	}
	if d := detailsOf(t, trail[1]); d["number"] != late.Number || d["autopay"] != true || d["unapplied"] != 125000.0 {
		t.Errorf("the trail says %v", d)
	}
	receipts := w.mailsOf(t, mail.TemplateReceipt)
	if len(receipts) != 2 || receipts[1].Params["receipt"] != late.Receipt() ||
		receipts[1].Params["credit"] != "$1,250.00" || receipts[1].Params["invoice"] != nil {
		t.Errorf("emailed %+v", receipts)
	}
	if said := lateFor(logs); len(said) != 1 || !strings.Contains(said[0], "level=WARN") ||
		!strings.Contains(said[0], "reference="+given.Reference) || !strings.Contains(said[0], "payment="+late.Number) ||
		!strings.Contains(said[0], "ended=canceled") {
		t.Errorf("logged %q", said)
	}
	for _, e := range w.events(t) {
		if e.Status != models.EventProcessed || e.PaymentID == nil || w.payment(t, *e.PaymentID).ProviderPayment != e.ProviderPayment {
			t.Errorf("the event about %s came to %+v", e.ProviderPayment, e)
		}
	}

	// Told of it again, by an event staff replay or the provider's return.
	was := w.snapshot(t)
	for _, e := range w.events(t) {
		w.waitAgain(t, e)
	}
	apply(t, svc, 2)
	if is := w.snapshot(t); is != was {
		t.Errorf("told again, BillCycle went from\n%+v\nto\n%+v", was, is)
	}
	if out, err := svc.Returned(t.Context(), audit.Contact(harbor), harbor, given.Reference); err != nil ||
		out.Payment.Payment.ID != late.ID {
		t.Errorf("asked of the try, %+v, %v", out, err)
	}
	if said := lateFor(logs); len(said) != 1 {
		t.Errorf("logged %q", said)
	}
}

// A payment the bank declined, which its customer then made at the provider
// after all, is collected by its event: it pays what the invoices the try was
// for still owe, what they were paid meanwhile is the customer's account
// credit, and the try, asked for again, answers the payment, with nothing of
// the decline.
func TestADeclinedPaymentThatWentThrough(t *testing.T) {
	const sooner, later = 233730, 195750
	for _, tt := range []struct {
		name string
		// meanwhile is what a check paid of the sooner invoice since, and
		// void whether the later was voided.
		meanwhile int64
		void      bool
		credit    int64
		paid      []int64
	}{
		{"nothing paid since", 0, false, 0, []int64{sooner, later}},
		{"some of one paid since", 30000, false, 30000, []int64{sooner - 30000, later}},
		{"one paid since", sooner, false, sooner, []int64{later}},
		{"one paid and one voided since", sooner, true, sooner + later, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, first, second := harborOwes(t, w)
			prov := stand()
			by := audit.Contact(harbor)
			_, err := paying(t, w, prov).PayOnline(t.Context(), by, harbor, both(cardDeclined, 0))
			_, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed)
			if tt.meanwhile > 0 {
				w.record(t, check(harbor, first, tt.meanwhile))
			}
			if tt.void {
				w.setStatus(t, *second.Number, models.InvoiceVoid)
			}
			earlier := len(w.made(t))

			prov.read = &provider.Result{
				ID: try.ProviderPayment, Status: provider.Succeeded, Amount: try.Gross(), Currency: "usd",
				Reference: try.Reference, Card: &provider.Card{Brand: "visa", Last4: "4242"}, ChargeID: "ch_dev_after",
			}
			tell(t, w, prov, provider.Event{ID: "evt_dev_after", Type: "payment_intent.succeeded",
				Kind: provider.EventPayment, PaymentID: try.ProviderPayment})
			svc, logs := w.overheard(prov)
			apply(t, svc, 1)

			made := w.made(t)
			if len(made) != earlier+1 {
				t.Fatalf("made %+v", made)
			}
			p := made[earlier]
			if p.Amount != sooner+later || p.Fee != try.Fee || p.Unapplied != tt.credit || p.Autopay ||
				p.ProviderCharge != "ch_dev_after" || p.Last4 != "4242" {
				t.Errorf("the payment is %+v", p)
			}
			out, err := svc.Returned(t.Context(), by, harbor, try.Reference)
			if err != nil {
				t.Fatal(err)
			}
			var paid []int64
			for _, x := range out.Payment.Paid {
				paid = append(paid, x.Amount)
			}
			if out.Payment.Payment.ID != p.ID || !slices.Equal(paid, tt.paid) {
				t.Errorf("the try is answered %s, which paid %v, want %v", out.Payment.Payment.Number, paid, tt.paid)
			}
			if got, _ := w.tryOf(t, try.Reference); got.Status != models.TrySucceeded || got.PaymentID == nil ||
				*got.PaymentID != p.ID || got.FailureCode != "" || got.FailureMessage != "" {
				t.Errorf("the try is %+v", got)
			}
			if said := lateFor(logs); len(said) != 1 || !strings.Contains(said[0], "reference="+try.Reference) ||
				!strings.Contains(said[0], "code=card_declined") {
				t.Errorf("logged %q", said)
			}
		})
	}
}

// A try of autopay's that was declined, and counted, pays its invoice once
// the provider says it went through after all: what autopay counted there
// stays, nothing is tried again, and it is none of the failed tries listed.
func TestAnAutopayTryDeclinedThatWentThrough(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	svc, _, _, inv := w.autopaid(t, prov, models.MethodCard, card(cardInsufficient))
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	before, try := w.reread(t, inv), w.autopayTries(t)[0]
	if before.AutopayState != models.AutopayRetrying || before.AutopayTries != 1 {
		t.Fatalf("the invoice is %+v", before)
	}

	prov.read = &provider.Result{
		ID: try.ProviderPayment, Status: provider.Succeeded, Amount: try.Gross(), Currency: "usd", Reference: try.Reference,
	}
	tell(t, w, prov, provider.Event{ID: "evt_dev_after", Type: "payment_intent.succeeded",
		Kind: provider.EventPayment, PaymentID: try.ProviderPayment})
	svc = w.through(prov)
	apply(t, svc, 1)
	after := w.reread(t, inv)
	if after.Status != models.InvoicePaid || after.AutopayTries != before.AutopayTries ||
		after.AutopayFirstOn != before.AutopayFirstOn || after.AutopayLastOn != before.AutopayLastOn ||
		after.AutopayState != before.AutopayState {
		t.Errorf("the invoice is %+v, was %+v", after, before)
	}
	pass(t, svc, "2026-12-31", payments.AutopayPass{})
	if f, err := svc.FailedTries(t.Context(), 10, 0); err != nil || f.Total != 0 {
		t.Errorf("the failed tries are %+v, %v", f, err)
	}
	if a, err := svc.InvoiceAutopay(t.Context(), *inv.Number); err != nil || len(a.Tries) != 1 || a.Tries[0].Code != "" ||
		a.Tries[0].Payment != w.made(t)[0].Number || a.Next != "" {
		t.Errorf("autopay is with the invoice as %+v, %v", a, err)
	}
}

// Money that came late and could not be written down is not lost: its event
// fails, keeping nothing of it, and collects it when it is tried again.
func TestMoneyThatCameLateWhenTheDatabaseFails(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	_, err := paying(t, w, prov).PayOnline(t.Context(), audit.Contact(harbor), harbor, both(cardDeclined, 0))
	_, try := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed)
	prov.read = &provider.Result{
		ID: try.ProviderPayment, Status: provider.Succeeded, Amount: try.Gross(), Currency: "usd", Reference: try.Reference,
	}
	tell(t, w, prov, provider.Event{ID: "evt_dev_after", Type: "payment_intent.succeeded",
		Kind: provider.EventPayment, PaymentID: try.ProviderPayment})
	svc, logs := w.overheard(prov)

	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "payments"})
		apply(t, svc, 1)
	})
	e := w.eventOf(t, "payment_intent.succeeded")
	if e.Status != models.EventPending || !strings.Contains(e.LastError, "record the payment") {
		t.Errorf("the event is %+v", e)
	}
	if got, _ := w.tryOf(t, try.Reference); got.Status != models.TryFailed || got.FailureCode != "card_declined" ||
		len(w.made(t)) != 0 || len(lateFor(logs)) != 0 {
		t.Errorf("the try is %+v, with %d payments; logged %q", got, len(w.made(t)), lateFor(logs))
	}

	w.clock = w.clock.Add(time.Hour)
	apply(t, svc, 1)
	if got, _ := w.tryOf(t, try.Reference); got.Status != models.TrySucceeded || len(w.made(t)) != 1 {
		t.Errorf("tried again, the try is %+v, with %d payments", got, len(w.made(t)))
	}
}
