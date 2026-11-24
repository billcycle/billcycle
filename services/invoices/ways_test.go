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

package invoices_test

import (
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// offering has the world's invoices be paid online by ways, a card with a 3%
// fee, or by none; and returns what says so, for a test to change.
func (w *world) offering(t *testing.T, ways ...string) *paysOnline {
	t.Helper()
	online := &paysOnline{Service: w.payments}
	if len(ways) > 0 {
		online.now = &models.SentPaying{Site: "billing.example", Methods: ways, FeeRate: 3000}
	}
	w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }, Paying: online}, testsupport.Logger())
	return online
}

// A new draft takes every way offered, and is paid in parts while Settings ›
// Payments lets it be. Turned off, a way and parts stay off through a save
// that says nothing of them, which writes nothing, and are turned on again.
func TestTheWaysADraftIsPaid(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	w.offering(t, models.MethodCard, models.MethodBankAccount)
	c := w.kestrel(t)
	if d := w.make(t, redesign(c)); d.Invoice.WaysOff != "" || d.Invoice.PartsOff {
		t.Fatalf("made with nothing said, it turns off %q, parts %v", d.Invoice.WaysOff, d.Invoice.PartsOff)
	}

	on, off := true, false
	in := redesign(c)
	in.WaysOff, in.Parts = []string{models.WayByHand, models.MethodCard}, &off
	d := w.make(t, in)
	if d.Invoice.WaysOff != "card,by_hand" || !d.Invoice.PartsOff {
		t.Fatalf("made turning off %q, parts off %v", d.Invoice.WaysOff, d.Invoice.PartsOff)
	}
	before := w.snapshot(t)
	got, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, redesign(c))
	if err != nil || got.Invoice.WaysOff != "card,by_hand" || !got.Invoice.PartsOff {
		t.Fatalf("saved saying nothing of them, it turns off %q, %v", got.Invoice.WaysOff, err)
	}
	if w.snapshot(t) != before {
		t.Error("a save that changed nothing wrote")
	}
	in.Parts = &on
	if got, err = w.svc.Change(t.Context(), sam, d.Invoice.ID, in); err != nil || got.Invoice.PartsOff {
		t.Fatalf("with parts on again: %+v, %v", got, err)
	}
	in.WaysOff = []string{}
	if got, err = w.svc.Change(t.Context(), sam, d.Invoice.ID, in); err != nil || got.Invoice.WaysOff != "" {
		t.Fatalf("with every way on again: %+v, %v", got, err)
	}
	if w.snapshot(t) == before {
		t.Error("turning them on again wrote nothing")
	}
}

// A draft keeps one way to pay that is offered, and is refused with none,
// under the ways. While nothing is taken online there is nothing to choose,
// and what it turned off is kept for when something is.
func TestADraftKeepsAWayToPay(t *testing.T) {
	card, bank := models.MethodCard, models.MethodBankAccount
	for _, tt := range []struct {
		name    string
		offered []string
		off     []string
		says    string
	}{
		{"a check alone", []string{card, bank}, []string{card, bank}, ""},
		{"a bank account alone", []string{card, bank}, []string{card, models.WayByHand}, ""},
		{"nothing", []string{card, bank}, models.InvoiceWays, "Leave at least one way to pay on."},
		{"only one not offered", []string{card}, []string{card, models.WayByHand}, "Leave at least one way to pay on."},
		{"nothing, while nothing is offered", nil, models.InvoiceWays, ""},
		{"a way nobody knows", []string{card}, []string{"cash"}, `There is no way to pay "cash".`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			w.offering(t, tt.offered...)
			in := redesign(w.kestrel(t))
			in.WaysOff = tt.off
			d, err := w.svc.Create(t.Context(), sam, in)
			if tt.says == "" {
				if err != nil || !slices.Equal(d.Invoice.TurnedOff(), tt.off) {
					t.Errorf("kept %+v, %v", d, err)
				}
				return
			}
			if e, field := refusal(t, err); field != "ways_off" || e.Message != tt.says {
				t.Errorf("refused under %q: %q, want %q under ways_off", field, e.Message, tt.says)
			}
		})
	}
}

// An invoice says the ways it takes alone, as it is sent and in its emails,
// and keeps saying them. Without the payments, nothing is offered online.
func TestAnInvoiceSaysTheWaysItTakes(t *testing.T) {
	card, bank := models.MethodCard, models.MethodBankAccount
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	online := w.offering(t, card, bank)
	c := w.kestrel(t)
	in := redesign(c)
	in.WaysOff = []string{card, models.WayByHand}
	d := w.make(t, in)
	window, err := w.svc.Outgoing(t.Context(), d.Invoice.ID)
	if err != nil || !slices.Equal(window.Paying, []string{bank}) {
		t.Errorf("the send window offers %+v, %v", window, err)
	}
	sent := w.send(t, d, "billing@kestrel.example")
	mails := w.outbox(t)
	if got := said(t, mails[len(mails)-1].Params["paying"]); got != `{"bank":true,"card":false,"fee":"3%","paypal":false,"paypal_fee":""}` {
		t.Errorf("its email says %s", got)
	}
	// What was sent stands, whatever is offered later.
	online.now = nil
	if as := w.invoice(t, sent.Invoice.ID).SentAs.Paying; as == nil || !slices.Equal(as.Methods, []string{bank}) || !as.OnlineOnly {
		t.Errorf("it says %+v", as)
	}

	w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	in.WaysOff = models.InvoiceWays
	sent = w.send(t, w.make(t, in), "billing@kestrel.example")
	if as := w.invoice(t, sent.Invoice.ID).SentAs.Paying; as != nil {
		t.Errorf("without the payments, it says %+v", as)
	}
}
