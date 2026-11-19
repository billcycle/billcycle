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
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// credit has the invoices take the customers' account credit off each
// invoice as it is sent, as main builds them, with the options given: from
// the payments service, which holds it, and which it returns. Both keep w's
// clock.
func (w *world) credit(t *testing.T, opts invoices.Options) *payments.Service {
	t.Helper()
	clock := func() time.Time { return w.clock }
	pay := payments.New(w.db, w.rules, w.counters, payments.Receipts{}, payments.Options{Now: clock},
		testsupport.Logger())
	opts.Now, opts.Credit = clock, pay
	w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending, opts, testsupport.Logger())
	return pay
}

// credited records a transfer of amount from c, received on day, that went
// to no invoice and was kept as their account credit.
func credited(t *testing.T, pay *payments.Service, c *models.Customer, amount int64, day string) models.Payment {
	t.Helper()
	f, err := pay.Record(t.Context(), sam, payments.Input{
		Customer: c.Slug, Amount: amount, ReceivedOn: day, Method: models.MethodTransfer, LeftOver: payments.LeftCredit,
	})
	if err != nil {
		t.Fatalf("keep the credit: %v", err)
	}
	return f.Payment
}

// left is how much account credit c has left.
func left(t *testing.T, pay *payments.Service, c *models.Customer) int64 {
	t.Helper()
	have, err := pay.Spendable(t.Context(), *c)
	if err != nil {
		t.Fatal(err)
	}
	return have
}

// creditShare is a share of a payment's account credit as a test compares
// it.
type creditShare struct {
	Payment   uint64
	Amount    int64
	AppliedOn string
	AppliedBy string
}

// creditSharesOf are the shares of account credit that paid the invoice
// with id, the first first.
func (w *world) creditSharesOf(t *testing.T, id uint64) []creditShare {
	t.Helper()
	var rows []models.PaymentAllocation
	if err := w.db.Where("invoice_id = ? AND from_credit = ?", id, true).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]creditShare, len(rows))
	for i, r := range rows {
		out[i] = creditShare{Payment: r.PaymentID, Amount: r.Amount, AppliedOn: r.AppliedOn, AppliedBy: r.AppliedBy}
	}
	return out
}

// detailsOf is what an entry recorded, as JSON with its keys in order.
func detailsOf(t *testing.T, a models.Activity) string {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal([]byte(a.Details), &d); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// lastInvoiceEmail is what the last invoice email queued was given to say.
func (w *world) lastInvoiceEmail(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	for _, m := range w.outbox(t) {
		if m.Template == "invoice" {
			out = m.Params
		}
	}
	if out == nil {
		t.Fatal("no invoice email was queued")
	}
	return out
}

// Account credit comes off an invoice as it is sent, the oldest first, as
// much as there is: shares of the payments it is held on, dated the day it
// was sent and named for whoever sent it. The invoice's history says so
// after the send, and its email says what is left to pay, and what the
// credit paid; Preview said beforehand what would come off.
func TestSendingTakesAccountCreditOffTheInvoice(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	pay := w.credit(t, invoices.Options{})
	c := w.fields(t)
	later := credited(t, pay, c, 30000, "2026-12-05")
	sooner := credited(t, pay, c, 50000, "2026-12-01")
	d := w.make(t, redesign(c))

	if out, err := w.svc.Outgoing(t.Context(), d.Invoice.ID); err != nil || out.Credit != 80000 {
		t.Fatalf("the email beforehand: %+v, %v", out, err)
	}
	sent := w.send(t, d, "billing@kestrel.example")
	inv := sent.Invoice
	if inv.Status != models.InvoiceDue || inv.Total != 227412 || inv.AmountPaid != 80000 || inv.AmountCredit != 80000 ||
		inv.PaidOn != "" {
		t.Fatalf("the invoice sent: %+v", inv)
	}
	want := []creditShare{
		{Payment: sooner.ID, Amount: 50000, AppliedOn: today, AppliedBy: "Sam Ortiz"},
		{Payment: later.ID, Amount: 30000, AppliedOn: today, AppliedBy: "Sam Ortiz"},
	}
	if got := w.creditSharesOf(t, inv.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("the credit's shares: %+v, want %+v", got, want)
	}
	if got, want := actions(sent.History), []string{
		payments.ActionCreditApplied, invoices.ActionSent, invoices.ActionDraftMade, "payments.recorded", "payments.recorded",
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("its history: %v, want %v", got, want)
	}
	if got, want := detailsOf(t, sent.History[0]), `{"amount":80000,"currency":"USD","customer":"Kestrel Law",`+
		`"from":[{"amount":50000,"number":"PAY-2026-0002"},{"amount":30000,"number":"PAY-2026-0001"}],`+
		`"how":"sent","left":0,"number":"INV-2026-0001","paid":false}`; got != want {
		t.Errorf("the credit's entry says %s, want %s", got, want)
	}
	if h := sent.History[0]; h.ActorName != "Sam Ortiz" || h.ActorKind != models.ActorStaff {
		t.Errorf("the credit's entry is by %s %s", h.ActorKind, h.ActorName)
	}
	email := w.lastInvoiceEmail(t)
	if email["amount"] != "$1,474.12" || email["credit"] != "$800.00" || email["by_credit"] != nil {
		t.Errorf("the email says %v", email)
	}
	if have := left(t, pay, c); have != 0 {
		t.Errorf("the credit left: %d", have)
	}
}

// Credit enough to pay all of an invoice pays it as it is sent: it is paid
// that day, its email says so in place of when it is due, with what it came
// to, and offers no way to pay it; what the invoice did not take stays as
// credit for the next.
func TestSendingAnInvoiceAccountCreditPaysInFull(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	both := []string{models.MethodCard, models.MethodBankAccount}
	pay := w.credit(t, invoices.Options{
		Paying: &paysOnline{Service: w.payments, now: &models.SentPaying{Methods: both, FeeRate: 3000}}})
	c := w.fields(t)
	credited(t, pay, c, 300000, "2026-12-01")
	d := w.make(t, redesign(c))

	if out, err := w.svc.Outgoing(t.Context(), d.Invoice.ID); err != nil || out.Credit != 227412 || out.Paying != nil {
		t.Fatalf("the email beforehand: %+v, %v", out, err)
	}
	sent := w.send(t, d, "billing@kestrel.example")
	if inv := sent.Invoice; inv.Status != models.InvoicePaid || inv.PaidOn != today || inv.AmountPaid != 227412 ||
		inv.AmountCredit != 227412 {
		t.Fatalf("the invoice sent: %+v", inv)
	}
	email := w.lastInvoiceEmail(t)
	if email["amount"] != "$2,274.12" || email["credit"] != "$2,274.12" || email["by_credit"] != true ||
		email["paying"] != nil {
		t.Errorf("the email says %v", email)
	}
	if got, want := detailsOf(t, sent.History[0]), `{"amount":227412,"currency":"USD","customer":"Kestrel Law",`+
		`"from":[{"amount":227412,"number":"PAY-2026-0001"}],"how":"sent","left":72588,"number":"INV-2026-0001",`+
		`"paid":true}`; got != want {
		t.Errorf("the credit's entry says %s, want %s", got, want)
	}
	if have := left(t, pay, c); have != 72588 {
		t.Errorf("the credit left: %d", have)
	}
}

// No credit comes off an invoice sent to a customer who has none they can
// spend: none at all, only a bank payment's that is still clearing, or
// only credit in a currency other than the invoice's. Its email and Preview
// say it is owed all of it.
func TestSendingTakesNoAccountCreditThereIsNot(t *testing.T) {
	for _, tt := range []struct {
		name   string
		before func(t *testing.T, w *world, pay *payments.Service, c *models.Customer)
	}{
		{"none", func(*testing.T, *world, *payments.Service, *models.Customer) {}},
		{"only a payment still clearing", func(t *testing.T, w *world, pay *payments.Service, c *models.Customer) {
			p := credited(t, pay, c, 50000, "2026-12-01")
			if err := w.db.Model(&models.Payment{}).Where("id = ?", p.ID).Update("status", models.PaymentPending).
				Error; err != nil {
				t.Fatal(err)
			}
		}},
		{"only in another currency", func(t *testing.T, w *world, pay *payments.Service, c *models.Customer) {
			p := credited(t, pay, c, 50000, "2026-12-01")
			if err := w.db.Model(&models.Payment{}).Where("id = ?", p.ID).Update("currency", "EUR").Error; err != nil {
				t.Fatal(err)
			}
			if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).Update("currency", "EUR").Error; err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			pay := w.credit(t, invoices.Options{})
			c := w.fields(t)
			d := w.make(t, redesign(c))
			tt.before(t, w, pay, c)

			if out, err := w.svc.Outgoing(t.Context(), d.Invoice.ID); err != nil || out.Credit != 0 {
				t.Fatalf("the email beforehand: %+v, %v", out, err)
			}
			sent := w.send(t, d, "billing@kestrel.example")
			if inv := sent.Invoice; inv.Status != models.InvoiceDue || inv.AmountPaid != 0 || inv.AmountCredit != 0 {
				t.Fatalf("the invoice sent: %+v", inv)
			}
			if got := w.creditSharesOf(t, sent.Invoice.ID); len(got) != 0 {
				t.Errorf("credit paid it: %+v", got)
			}
			if sent.History[0].Action != invoices.ActionSent {
				t.Errorf("its history begins %s", sent.History[0].Action)
			}
			if email := w.lastInvoiceEmail(t); email["amount"] != "$2,274.12" || email["credit"] != nil {
				t.Errorf("the email says %v", email)
			}
		})
	}
}

// A send made later takes the credit there is when it goes, applied by
// BillCycle, which sent it; until then, Coming up shows its email, and the
// PDF it carries, with what would come off it now.
func TestAScheduledSendTakesAccountCreditWhenItGoes(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	drawn := w.drawing()
	pay := w.credit(t, invoices.Options{})
	c := w.fields(t)
	d := w.make(t, redesign(c))
	in, yes := later("2026-12-09T08:00", "billing@kestrel.example"), true
	in.AttachPDF = &yes
	if _, err := w.svc.Schedule(t.Context(), sam, d.Invoice.ID, in); err != nil {
		t.Fatal(err)
	}
	credited(t, pay, c, 50000, "2026-12-01")

	got, err := w.svc.ComingInvoice(t.Context(), d.Invoice.ID, 14*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if p := got.Message.Params; p["amount"] != "$1,774.12" || p["credit"] != "$500.00" || p["by_credit"] != nil {
		t.Errorf("the coming email says %v", p)
	}
	if a := drawn.asked[0].Invoice; a.Status != models.InvoiceDue || a.AmountPaid != 50000 || a.AmountCredit != 50000 {
		t.Errorf("its PDF is drawn from %+v", a)
	}
	if have := left(t, pay, c); have != 50000 {
		t.Errorf("Coming up spent the credit: %d left", have)
	}

	w.clock = tomorrow
	if made := w.sendDue(t); made != 1 {
		t.Fatalf("made %d sends", made)
	}
	sent, err := w.svc.Sent(t.Context(), "INV-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if inv := sent.Invoice; inv.AmountCredit != 50000 || inv.AmountPaid != 50000 || inv.Status != models.InvoiceDue {
		t.Fatalf("the invoice sent: %+v", inv)
	}
	if got := w.creditSharesOf(t, sent.Invoice.ID); len(got) != 1 || got[0].AppliedBy != "BillCycle" ||
		got[0].AppliedOn != "2026-12-09" {
		t.Errorf("the credit's shares: %+v", got)
	}
	if h := sent.History[0]; h.Action != payments.ActionCreditApplied || h.ActorKind != models.ActorSystem {
		t.Errorf("its history begins %s by %s", h.Action, h.ActorKind)
	}
	if email := w.lastInvoiceEmail(t); email["amount"] != "$1,774.12" || email["credit"] != "$500.00" {
		t.Errorf("the email says %v", email)
	}
}

// Each statement that taking account credit off an invoice adds to sending
// it, to Preview's email and to Coming up's, failed in turn, is an error
// that says what was being done, and leaves everything as it was: an
// invoice is never sent without the credit that should have come off it.
func TestEveryStatementOfCreditAtSendThatFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	send := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Send(t.Context(), sam, d.Invoice.ID, letter("billing@kestrel.example"))
		return err
	}
	outgoing := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Outgoing(t.Context(), d.Invoice.ID)
		return err
	}
	// coming is Coming up's email of d, which is scheduled to go tomorrow.
	coming := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.ComingInvoice(t.Context(), d.Invoice.ID, 14*24*time.Hour)
		return err
	}
	for _, tt := range []struct {
		name   string
		credit int64
		fault  testsupport.Fault
		do     func(t *testing.T, w *world, d *invoices.Draft) error
		says   string
	}{
		{"send: the credit", 50000, q("payments", 0), send, "find Kestrel Law's account credit"},
		{"send: its share", 50000, op(testsupport.Create, "payment_allocations", 0), send,
			"record the credit PAY-2026-0001 applied"},
		{"send: spending it", 50000, op(testsupport.Update, "payments", 0), send, "spend the credit PAY-2026-0001 holds"},
		{"send: the invoice paid", 50000, op(testsupport.Update, "invoices", 1), send, "mark INV-2026-0001 paid"},
		{"send: the day it was paid", 300000, testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"}, send,
			"find the day INV-2026-0001 was paid"},
		{"send: the trail", 50000, op(testsupport.Create, "activity", 1), send, "record payments.credit_applied"},
		{"send: reading it again", 50000, q("invoices", 1), send, "read the invoice again once credit paid some"},
		{"preview: the credit", 50000, q("payments", 0), outgoing, "find Kestrel Law's account credit"},
		{"coming up: the credit", 50000, q("payments", 0), coming, "find Kestrel Law's account credit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			pay := w.credit(t, invoices.Options{})
			c := w.fields(t)
			credited(t, pay, c, tt.credit, "2026-12-01")
			d := w.make(t, redesign(c))
			w.schedule(t, d, "2026-12-09T08:00", "billing@kestrel.example")
			before := w.snapshot(t)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, d)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
