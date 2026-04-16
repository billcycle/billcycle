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
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// credited records a payment of amount from c, received on day, for no
// invoice: all of it kept as their account credit.
func (w *world) credited(t *testing.T, c models.Customer, amount int64, day string) models.Payment {
	t.Helper()
	return w.record(t, payments.Input{
		Customer: c.Slug, Amount: amount, ReceivedOn: day, Method: models.MethodTransfer, LeftOver: payments.LeftCredit,
	}).Payment
}

// applied applies amount of c's account credit to the invoice numbered
// number, as Sam, failing the test if it cannot.
func (w *world) applied(t *testing.T, number string, amount int64) models.Invoice {
	t.Helper()
	inv, err := w.svc.ApplyCredit(t.Context(), sam, number, amount)
	if err != nil {
		t.Fatalf("apply credit: %v", err)
	}
	return *inv
}

// sharesOf are the shares of the payments that paid inv, the first first.
func (w *world) sharesOf(t *testing.T, inv models.Invoice) []models.PaymentAllocation {
	t.Helper()
	var out []models.PaymentAllocation
	if err := w.db.Where("invoice_id = ?", inv.ID).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// lastSaid is the newest entry on the trail, and what its details say.
func (w *world) lastSaid(t *testing.T) (models.Activity, map[string]any) {
	t.Helper()
	var a models.Activity
	if err := w.db.Order("id DESC").Take(&a).Error; err != nil {
		t.Fatal(err)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(a.Details), &details); err != nil {
		t.Fatal(err)
	}
	return a, details
}

// A customer's account credit is what their payments in the currency they
// are billed in left over, while the money is theirs: the payments that hold
// it, the first received first, which is the order it is spent in. It is
// spent from them in that order, each giving the invoice a share of itself
// marked as credit, dated the day it was applied and named for who applied
// it; the invoice is paid that much more and says how much of what it was
// paid was credit, and the trail says where the credit came from and what is
// left of it. Credit that pays what is left of an invoice marks it paid on
// the day it was applied.
func TestApplyingAccountCredit(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	later := w.credited(t, c, 5000, "2026-12-06")
	sooner := w.credited(t, c, 7500, "2026-12-01")
	// Neither money still on its way, money given back, nor money in another
	// currency is credit to spend.
	clearing := w.credited(t, c, 900, "2026-12-02")
	returned := w.credited(t, c, 800, "2026-12-02")
	euros := w.credited(t, c, 700, "2026-12-02")
	for p, change := range map[uint64]map[string]any{
		clearing.ID: {"status": models.PaymentPending},
		euros.ID:    {"currency": "EUR"},
	} {
		if err := w.db.Model(&models.Payment{}).Where("id = ?", p).Updates(change).Error; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.svc.Refund(t.Context(), sam, returned.Number, payments.RefundInput{
		Amount: 800, Reason: models.RefundBilledByMistake,
	}); err != nil {
		t.Fatal(err)
	}
	inv := w.invoice(t, c, "INV-2026-0410", 10000, "2026-12-20")

	credit, err := w.svc.CreditOf(t.Context(), c)
	if err != nil || credit.Amount != 12500 || credit.Currency != "USD" || len(credit.On) != 2 ||
		credit.On[0].ID != sooner.ID || credit.On[1].ID != later.ID {
		t.Fatalf("credit = %+v, %v", credit, err)
	}

	w.clock = now.Add(24 * time.Hour)
	got, err := w.svc.ApplyCredit(t.Context(), sam, " INV-2026-0410 ", 7000)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != inv.ID || got.AmountPaid != 7000 || got.AmountCredit != 7000 || got.Status != models.InvoiceDue ||
		got.PaidOn != "" || got.Balance() != 3000 || !got.UpdatedAt.Equal(w.clock) {
		t.Errorf("the invoice after = %+v", got)
	}
	shares := w.sharesOf(t, inv)
	if len(shares) != 1 || shares[0].PaymentID != sooner.ID || shares[0].Amount != 7000 || !shares[0].FromCredit ||
		shares[0].AppliedOn != "2026-12-09" || shares[0].AppliedAt == nil || !shares[0].AppliedAt.Equal(w.clock) ||
		shares[0].AppliedBy != "Sam Ortiz" {
		t.Fatalf("shares = %+v", shares)
	}
	for p, want := range map[uint64]int64{sooner.ID: 500, later.ID: 5000, clearing.ID: 900, euros.ID: 700} {
		if got := w.payment(t, p); got.Unapplied != want {
			t.Errorf("payment %s holds %d of credit, want %d", got.Number, got.Unapplied, want)
		}
	}
	a, details := w.lastSaid(t)
	if a.Action != payments.ActionCreditApplied || a.ActorName != "Sam Ortiz" ||
		a.SubjectKind != models.SubjectInvoice || *a.SubjectID != inv.ID || *a.CustomerID != c.ID {
		t.Errorf("the trail says %+v", a)
	}
	want := `{"amount":7000,"currency":"USD","customer":"Copperline Logistics",` +
		`"from":[{"amount":7000,"number":"PAY-2026-0002"}],"how":"staff","left":5500,"number":"INV-2026-0410",` +
		`"paid":false}`
	if b, _ := json.Marshal(details); string(b) != want {
		t.Errorf("the trail's details = %s,\nwant %s", b, want)
	}

	// What is left of the invoice, paid the next day from what is left of
	// the first payment's credit and then the next's, pays it that day,
	// though the money came in days before.
	w.clock = now.Add(48 * time.Hour)
	if got := w.applied(t, "INV-2026-0410", 3000); got.Status != models.InvoicePaid || got.PaidOn != "2026-12-10" ||
		got.AmountPaid != 10000 || got.AmountCredit != 10000 || got.Balance() != 0 {
		t.Errorf("the invoice paid = %+v", got)
	}
	if shares := w.sharesOf(t, inv); len(shares) != 3 || shares[1].PaymentID != sooner.ID || shares[1].Amount != 500 ||
		shares[2].PaymentID != later.ID || shares[2].Amount != 2500 || shares[2].AppliedOn != "2026-12-10" {
		t.Errorf("shares = %+v", shares)
	}
	_, details = w.lastSaid(t)
	want = `{"amount":3000,"currency":"USD","customer":"Copperline Logistics",` +
		`"from":[{"amount":500,"number":"PAY-2026-0002"},{"amount":2500,"number":"PAY-2026-0001"}],"how":"staff",` +
		`"left":2500,"number":"INV-2026-0410","paid":true}`
	if b, _ := json.Marshal(details); string(b) != want {
		t.Errorf("the trail's details = %s,\nwant %s", b, want)
	}
	if credit, _ := w.svc.CreditOf(t.Context(), c); credit.Amount != 2500 || len(credit.On) != 1 ||
		credit.On[0].ID != later.ID {
		t.Errorf("credit left = %+v", credit)
	}
}

// Credit is applied only to an invoice that is owed, only up to what is
// left of it to pay, and only from credit the customer has in the currency
// the invoice is in; anything else is refused and changes nothing.
func TestApplyingCreditRefuses(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.credited(t, c, 5000, "2026-12-01")
	w.invoice(t, c, "INV-2026-0410", 10000, "2026-12-20")
	paid := w.invoice(t, c, "INV-2026-0411", 3000, "2026-12-20")
	w.record(t, check(c, paid, 3000))
	void := w.invoice(t, c, "INV-2026-0412", 3000, "2026-12-20")
	clearing := w.invoice(t, c, "INV-2026-0413", 6000, "2026-12-20")
	w.invoice(t, c, "INV-2026-0414", 2000, "2026-12-20")
	for id, change := range map[uint64]map[string]any{
		void.ID: {"status": models.InvoiceVoid}, clearing.ID: {"amount_clearing": 3000},
	} {
		if err := w.db.Model(&models.Invoice{}).Where("id = ?", id).Updates(change).Error; err != nil {
			t.Fatal(err)
		}
	}
	harbor := w.customer(t, "Harbor Supply", "USD")
	w.invoice(t, harbor, "INV-2026-0415", 2000, "2026-12-20")
	// Maison Verte has credit in euros, the currency they are billed in now,
	// and an invoice from when they were billed in dollars.
	verte := w.customer(t, "Maison Verte", "EUR")
	w.credited(t, verte, 4000, "2026-12-01")
	dollars := w.invoice(t, verte, "INV-2026-0416", 2000, "2026-12-20")
	if err := w.db.Model(&dollars).Update("currency", "USD").Error; err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		number string
		amount int64
		code   apierr.Code
		field  string
		says   string
	}{
		{"nothing", "INV-2026-0410", 0, apierr.CodeValidation, "amount", "Type how much of the credit to apply."},
		{"less than nothing", "INV-2026-0410", -100, apierr.CodeValidation, "amount",
			"Type how much of the credit to apply."},
		{"an invoice there is not", "INV-2026-9999", 1000, apierr.CodeNotFound, "", "There is no invoice INV-2026-9999."},
		{"a paid invoice", "INV-2026-0411", 1000, apierr.CodeConflict, "",
			"INV-2026-0411 is not owed, so no credit can be applied to it."},
		{"a void invoice", "INV-2026-0412", 1000, apierr.CodeConflict, "",
			"INV-2026-0412 is not owed, so no credit can be applied to it."},
		{"a customer with no credit", "INV-2026-0415", 1000, apierr.CodeConflict, "",
			"Harbor Supply has no account credit to apply to INV-2026-0415."},
		{"credit in another currency", "INV-2026-0416", 1000, apierr.CodeConflict, "",
			"Maison Verte has no account credit to apply to INV-2026-0416."},
		{"more than the credit", "INV-2026-0410", 5001, apierr.CodeValidation, "amount",
			"Copperline Logistics has $50.00 of credit, so no more than that can be applied."},
		{"more than the invoice is owed", "INV-2026-0414", 2001, apierr.CodeValidation, "amount",
			"INV-2026-0414 is owed $20.00, so no more than that can be applied."},
		{"more than is left while a bank payment clears", "INV-2026-0413", 3001, apierr.CodeValidation, "amount",
			"INV-2026-0413 is owed $60.00, and a bank payment of $30.00 towards it is clearing, so no more than " +
				"$30.00 can be applied."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			_, err := w.svc.ApplyCredit(t.Context(), sam, tt.number, tt.amount)
			e, field := refusal(t, err)
			if e.Code != tt.code || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q (%s)", e.Code, e.Message, field)
			}
			if after := w.snapshot(t); after != before {
				t.Error("refused credit changed something")
			}
		})
	}
}

// Each statement reading or applying credit sends, failed in turn, is an
// error that says what was being done, never the client's fault, and leaves
// everything as it was: credit is applied whole or not at all.
func TestEveryStatementApplyingCreditFailsChangesNothing(t *testing.T) {
	apply := func(w *world) error {
		_, err := w.svc.ApplyCredit(t.Context(), sam, "INV-2026-0410", 3000)
		return err
	}
	read := func(w *world) error {
		_, err := w.svc.CreditOf(t.Context(), w.named(t, "copperline-logistics"))
		return err
	}
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(*world) error
		says  string
	}{
		{"reading the credit", q("payments", 0), read, "find Copperline Logistics's account credit"},
		{"the invoice", q("invoices", 0), apply, "find the invoice"},
		{"the customer", q("customers", 0), apply, "find the invoice's customer"},
		{"the credit", q("payments", 0), apply, "find Copperline Logistics's account credit"},
		{"the share", testsupport.Fault{Op: testsupport.Create, Table: "payment_allocations"}, apply,
			"record the credit PAY-2026-0001 applied"},
		{"spending it", testsupport.Fault{Op: testsupport.Update, Table: "payments"}, apply,
			"spend the credit PAY-2026-0001 holds"},
		{"the day it was paid", testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"}, apply,
			"find the day INV-2026-0410 was paid"},
		{"the invoice paid", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, apply,
			"mark INV-2026-0410 paid"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, apply,
			"record payments.credit_applied"},
		{"reading back the invoice", q("invoices", 1), apply, "read back the invoice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.copperline(t)
			w.credited(t, c, 5000, "2026-12-01")
			w.invoice(t, c, "INV-2026-0410", 3000, "2026-12-20")
			before := w.snapshot(t)
			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Error("a failed statement left something changed")
			}
		})
	}
}

// What a payment's credit paid an invoice is no part of the payment's
// receipt, which says what was done with the money when it came, nor does
// the invoice's link offer that receipt for it, nor the portal list the
// invoice beside the payment; the payment's page lists it apart, as credit,
// on the day and by whom it was applied.
func TestCreditIsNoPartOfTheReceipt(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	first := w.invoice(t, c, "INV-2026-0358", 10000, "2026-11-14")
	second := w.invoice(t, c, "INV-2026-0410", 4000, "2026-12-20")
	f := w.record(t, payments.Input{
		Customer: c.Slug, Amount: 15000, ReceivedOn: "2026-12-03", Method: models.MethodCheck, Reference: "3134",
		Invoices: []payments.Apply{{Number: "INV-2026-0358", Amount: 10000}}, LeftOver: payments.LeftCredit,
	})
	w.clock = now.Add(time.Hour)
	w.applied(t, "INV-2026-0410", 3000)

	got, err := w.svc.Get(t.Context(), f.Payment.Number)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Paid) != 2 || got.Paid[0].Invoice.ID != first.ID || got.Paid[0].Credit ||
		got.Paid[1].Invoice.ID != second.ID || !got.Paid[1].Credit || got.Paid[1].Amount != 3000 ||
		got.Paid[1].AppliedOn != "2026-12-08" || got.Paid[1].AppliedBy != "Sam Ortiz" {
		t.Errorf("paid = %+v", got.Paid)
	}

	if _, err := w.svc.Receipt(t.Context(), f.Payment.Number); err != nil {
		t.Fatal(err)
	}
	r := w.paper.drawn[len(w.paper.drawn)-1]
	if len(r.Lines) != 1 || r.Lines[0].Number != "INV-2026-0358" || r.Lines[0].Paid != 10000 || r.Lines[0].Left != 0 {
		t.Errorf("the receipt's lines = %+v", r.Lines)
	}

	if _, err := w.svc.InvoiceReceipt(t.Context(), c, first.ID, f.Payment.Number); err != nil {
		t.Errorf("the receipt from the invoice the payment paid: %v", err)
	}
	_, err = w.svc.InvoiceReceipt(t.Context(), c, second.ID, f.Payment.Number)
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeNotFound {
		t.Errorf("the receipt from the invoice the payment's credit paid: %v", err)
	}

	theirs, err := w.svc.Portal(t.Context(), c)
	if err != nil || len(theirs.Payments) != 1 || len(theirs.Payments[0].Invoices) != 1 ||
		theirs.Payments[0].Invoices[0] != "INV-2026-0358" {
		t.Errorf("the portal lists %+v, %v", theirs, err)
	}
}

// A payment's credit that paid another payment's receipt's invoice before
// that payment came in counts in what that receipt says was left, as it
// paid that much of it first.
func TestCreditPaidBeforeAReceipt(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.credited(t, c, 4000, "2026-12-01")
	inv := w.invoice(t, c, "INV-2026-0410", 10000, "2026-12-20")
	w.applied(t, "INV-2026-0410", 4000)
	w.clock = now.Add(time.Hour)
	f := w.record(t, check(c, inv, 6000))

	if _, err := w.svc.Receipt(t.Context(), f.Payment.Number); err != nil {
		t.Fatal(err)
	}
	r := w.paper.drawn[len(w.paper.drawn)-1]
	if len(r.Lines) != 1 || r.Lines[0].Paid != 6000 || r.Lines[0].Left != 0 {
		t.Errorf("the receipt's lines = %+v", r.Lines)
	}
	if got := w.reread(t, inv); got.Status != models.InvoicePaid || got.PaidOn != "2026-12-08" ||
		got.AmountCredit != 4000 {
		t.Errorf("the invoice = %+v", got)
	}
}

// A refund of a payment whose credit paid an invoice comes off what is left
// of its credit first, then the invoices, the last it paid first, an invoice
// it paid both as it came in and from its credit listed once; of an
// invoice, it comes off what the payment paid as it came in first, and only
// then off what its credit paid, which the invoice then says it was paid
// that much less of.
func TestRefundingAPaymentWhoseCreditPaidAnInvoice(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	inv := w.invoice(t, c, "INV-2026-0358", 13000, "2026-11-14")
	f := w.record(t, payments.Input{
		Customer: c.Slug, Amount: 15000, ReceivedOn: "2026-12-03", Method: models.MethodCheck, Reference: "3134",
		Invoices: []payments.Apply{{Number: "INV-2026-0358", Amount: 10000}}, LeftOver: payments.LeftCredit,
	})
	if got := w.applied(t, "INV-2026-0358", 3000); got.Status != models.InvoicePaid || got.AmountCredit != 3000 {
		t.Fatalf("the invoice paid = %+v", got)
	}

	refund := func(amount int64) *payments.Found {
		t.Helper()
		got, err := w.svc.Refund(t.Context(), sam, f.Payment.Number, payments.RefundInput{
			Amount: amount, Reason: models.RefundBilledByMistake,
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := refund(4000)
	if g := got.Refunds[0]; len(g.Off) != 1 || g.Off[0].Invoice.ID != inv.ID || g.Off[0].Amount != 2000 {
		t.Errorf("the first refund came off %+v", g.Off)
	}
	if got.Payment.Unapplied != 0 {
		t.Errorf("the payment holds %d of credit", got.Payment.Unapplied)
	}
	if after := w.reread(t, inv); after.Status != models.InvoiceDue || after.AmountPaid != 11000 ||
		after.AmountCredit != 3000 {
		t.Errorf("after the first refund the invoice = %+v", after)
	}

	got = refund(11000)
	if g := got.Refunds[1]; len(g.Off) != 1 || g.Off[0].Amount != 11000 {
		t.Errorf("the second refund came off %+v", g.Off)
	}
	if after := w.reread(t, inv); after.AmountPaid != 0 || after.AmountCredit != 0 || after.Balance() != 13000 {
		t.Errorf("after the second refund the invoice = %+v", after)
	}
	if got.Payment.Status != models.PaymentRefunded {
		t.Errorf("the payment = %+v", got.Payment)
	}
}
