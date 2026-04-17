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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// toGiveBack records a payment of amount from c, received on day, of which
// what the invoices in shares do not take is marked to give back.
func (w *world) toGiveBack(t *testing.T, c models.Customer, amount int64, day string,
	shares ...payments.Apply) models.Payment {
	t.Helper()
	return w.record(t, payments.Input{
		Customer: c.Slug, Amount: amount, ReceivedOn: day, Method: models.MethodCheck, Reference: "3134",
		Invoices: shares, LeftOver: payments.LeftGiveBack,
	}).Payment
}

// What of a payment is marked to give back is what a refund of it takes
// first: a refund of less leaves the rest marked, and one of more takes all
// of it, then the invoices the payment paid. The trail says how much of a
// refund was money marked to give back.
func TestARefundTakesWhatIsMarkedToGiveBackFirst(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	inv := w.invoice(t, c, "INV-2026-0358", 10000, "2026-11-14")
	p := w.toGiveBack(t, c, 15000, "2026-12-03", payments.Apply{Number: "INV-2026-0358", Amount: 10000})

	refund := func(amount int64) *payments.Found {
		t.Helper()
		got, err := w.svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
			Amount: amount, Reason: models.RefundCustomerAsked,
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := refund(2000)
	if g := got.Payment; g.GiveBack != 3000 || g.Unapplied != 3000 || g.Status != models.PaymentPartRefunded {
		t.Errorf("after $20.00 went back the payment = %+v", g)
	}
	if off := got.Refunds[0].Off; len(off) != 0 {
		t.Errorf("the first refund came off %+v", off)
	}
	if _, said := w.lastSaid(t); said["give_back"] != float64(2000) || said["unapplied"] != float64(2000) {
		t.Errorf("the trail says %v", said)
	}
	if after := w.reread(t, inv); after.Status != models.InvoicePaid {
		t.Errorf("after the first refund the invoice = %+v", after)
	}

	got = refund(5000)
	if g := got.Payment; g.GiveBack != 0 || g.Unapplied != 0 {
		t.Errorf("after $50.00 more went back the payment = %+v", g)
	}
	if off := got.Refunds[1].Off; len(off) != 1 || off[0].Invoice.ID != inv.ID || off[0].Amount != 2000 {
		t.Errorf("the second refund came off %+v", off)
	}
	if _, said := w.lastSaid(t); said["give_back"] != float64(3000) || said["unapplied"] != float64(3000) {
		t.Errorf("the trail says %v", said)
	}
	if after := w.reread(t, inv); after.Status != models.InvoiceDue || after.Balance() != 2000 {
		t.Errorf("after the second refund the invoice = %+v", after)
	}
}

// Money marked to give back is never account credit: it is left out of what
// the customer has, and none of it is spent on an invoice.
func TestMoneyToGiveBackIsNoCredit(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.toGiveBack(t, c, 5000, "2026-12-01")
	kept := w.credited(t, c, 3000, "2026-12-02")
	credit, err := w.svc.CreditOf(t.Context(), c)
	if err != nil || credit.Amount != 3000 || len(credit.On) != 1 || credit.On[0].ID != kept.ID {
		t.Fatalf("Copperline's credit = %+v, %v", credit, err)
	}

	inv := w.invoice(t, c, "INV-2026-0402", 10000, "2026-12-15")
	if _, err := w.svc.ApplyCredit(t.Context(), sam, "INV-2026-0402", 5000); err == nil {
		t.Error("more credit than there is was applied")
	}
	if got := w.applied(t, "INV-2026-0402", 3000); got.AmountPaid != 3000 || got.AmountCredit != 3000 {
		t.Errorf("the invoice = %+v", got)
	}
	if shares := w.sharesOf(t, inv); len(shares) != 1 || shares[0].PaymentID != kept.ID {
		t.Errorf("the credit came from %+v", shares)
	}
	if credit, err := w.svc.CreditOf(t.Context(), c); err != nil || credit.Amount != 0 {
		t.Errorf("Copperline's credit after = %+v, %v", credit, err)
	}
}

// Money marked to give back is listed under Refunds, the payment waiting
// longest first, with what it all comes to in each currency, and counted with
// the refunds, everybody's or one customer's, until a refund takes all of it:
// a payment of which some is still to give back stays listed with what is
// left of it.
func TestMoneyToGiveBackIsListedUnderRefunds(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	later := w.toGiveBack(t, c, 5000, "2026-12-05")
	first := w.toGiveBack(t, c, 2000, "2026-12-01")
	w.credited(t, c, 3000, "2026-12-02")
	euro := w.customer(t, "Maison Verte", "EUR")

	listed := func(want ...int64) {
		t.Helper()
		page, err := w.svc.Refunds(t.Context(), 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]int64, 0, len(page.ToGiveBack))
		var sum int64
		for _, l := range page.ToGiveBack {
			if l.Customer.ID != c.ID {
				t.Errorf("%s is listed as %s's", l.Payment.Number, l.Customer.Name)
			}
			got = append(got, l.Payment.GiveBack)
			sum += l.Payment.GiveBack
		}
		if !slices.Equal(got, want) || !slices.Equal(page.GiveBack, []payments.Sum{{Currency: "USD", Amount: sum}}) {
			t.Errorf("listed %v, coming to %+v; want %v", got, page.GiveBack, want)
		}
	}
	counted := func(everybody, theirs int64) {
		t.Helper()
		for customer, want := range map[string]int64{"": everybody, c.Slug: theirs, euro.Slug: 0} {
			if f, err := w.svc.Figures(t.Context(), customer); err != nil || f.Refunds != want {
				t.Errorf("%q counts %d refunds, %v; want %d", customer, f.Refunds, err, want)
			}
		}
	}
	listed(2000, 5000)
	counted(2, 2)

	refund := func(p models.Payment, amount int64) {
		t.Helper()
		if _, err := w.svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
			Amount: amount, Reason: models.RefundCustomerAsked,
		}); err != nil {
			t.Fatal(err)
		}
	}
	refund(later, 1000)
	listed(2000, 4000)
	counted(3, 3)
	refund(first, 2000)
	listed(4000)
	counted(3, 3)
}

// Money marked to give back can be kept as the customer's account credit
// after all: the payment holds it as credit and says it was kept so, it
// drops off the Refunds tab, and the trail says who kept how much. A payment
// with nothing marked, one nobody has, and one in a currency the customer is
// no longer billed in are refused, changing nothing.
func TestKeepingMoneyToGiveBackAsCredit(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.invoice(t, c, "INV-2026-0358", 10000, "2026-11-14")
	p := w.toGiveBack(t, c, 15000, "2026-12-03", payments.Apply{Number: "INV-2026-0358", Amount: 10000})

	got, err := w.svc.KeepAsCredit(t.Context(), sam, " "+p.Number+" ")
	if err != nil {
		t.Fatal(err)
	}
	if g := got.Payment; g.GiveBack != 0 || g.Unapplied != 5000 || g.LeftOver != models.LeftCredit || g.Credit() != 5000 {
		t.Errorf("the payment kept as credit = %+v", g)
	}
	if a, said := w.lastSaid(t); a.Action != payments.ActionKeptAsCredit || said["number"] != p.Number ||
		said["customer"] != "Copperline Logistics" || said["amount"] != float64(5000) || said["currency"] != "USD" ||
		a.ActorName != "Sam Ortiz" {
		t.Errorf("the trail says %+v: %v", a, said)
	}
	if credit, err := w.svc.CreditOf(t.Context(), c); err != nil || credit.Amount != 5000 {
		t.Errorf("Copperline's credit = %+v, %v", credit, err)
	}
	if page, err := w.svc.Refunds(t.Context(), 10, 0); err != nil || len(page.ToGiveBack) != 0 {
		t.Errorf("the Refunds tab lists %+v, %v", page, err)
	}

	mixed := w.invoice(t, c, "INV-2026-0420", 20000, "2026-12-30")
	if err := w.db.Model(&mixed).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}
	euros := w.toGiveBack(t, c, 21000, "2026-12-07", payments.Apply{Number: "INV-2026-0420", Amount: 20000})
	tests := []struct {
		name, number string
		code         apierr.Code
		says         string
	}{
		{"nothing marked", p.Number, apierr.CodeConflict, "Nothing of PAY-2026-0001 is marked to give back."},
		{"nobody's", "PAY-2026-9999", apierr.CodeNotFound, "There is no payment PAY-2026-9999."},
		{"another currency", euros.Number, apierr.CodeConflict, "PAY-2026-0002 is in EUR, and Copperline Logistics " +
			"is billed in USD now, so it cannot be their account credit: give it back."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			_, err := w.svc.KeepAsCredit(t.Context(), sam, tt.number)
			if e, ok := apierr.As(err); !ok || e.Code != tt.code || e.Message != tt.says {
				t.Errorf("refused with %v", err)
			}
			if w.snapshot(t) != before {
				t.Error("a refusal changed something")
			}
		})
	}
}

// Each statement keeping money to give back as credit sends, failed in turn,
// is an error that says what was being done, never the client's fault, and
// leaves everything as it was.
func TestEveryStatementKeepingMoneyAsCreditFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the payment", q("payments", 0), "find the payment"},
		{"its customer", q("customers", 0), "find the payment's customer"},
		{"the change", testsupport.Fault{Op: testsupport.Update, Table: "payments"},
			"keep PAY-2026-0001 as account credit"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record payments.kept_as_credit"},
		{"reading it back", q("payments", 1), "read back the payment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p := w.toGiveBack(t, w.copperline(t), 5000, "2026-12-03")
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.svc.KeepAsCredit(t.Context(), sam, p.Number)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if w.snapshot(t) != before {
				t.Error("a failed statement left something changed")
			}
		})
	}
}
