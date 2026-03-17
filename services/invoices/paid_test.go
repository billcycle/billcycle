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
	"reflect"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// pay records a check from c for amount, received on day, shared between
// the invoices numbered as given, each its share in turn.
func (w *world) pay(t *testing.T, c *models.Customer, day string, shares ...payments.Apply) *payments.Found {
	t.Helper()
	svc := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
		payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	var amount int64
	for _, a := range shares {
		amount += a.Amount
	}
	f, err := svc.Record(t.Context(), sam, payments.Input{
		Customer: c.Slug, Amount: amount, ReceivedOn: day, Method: models.MethodCheck, Reference: "3134", Invoices: shares,
	})
	if err != nil {
		t.Fatalf("pay: %v", err)
	}
	return f
}

// customerOf is who d is to.
func (w *world) customerOf(t *testing.T, d *invoices.Draft) *models.Customer {
	t.Helper()
	var c models.Customer
	if err := w.db.Take(&c, d.Invoice.CustomerID).Error; err != nil {
		t.Fatal(err)
	}
	return &c
}

// share is amount of a payment to the invoice numbered n this year.
func share(n string, amount int64) payments.Apply { return payments.Apply{Number: n, Amount: amount} }

// What a customer owes, and is late with, is what is left to pay of their
// open invoices; one paid in full is not open, but was billed; and a payment
// lowers the balance's history on the day it came in, or on the day its
// invoice rose when it is said to have come before.
func TestWhereACustomerStandsOncePaid(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	w.kept(t, harbor, 2, "2026-11-20", "2026-12-20", 50000)
	w.kept(t, harbor, 3, "2026-11-25", "2026-12-25", 20000)
	w.pay(t, harbor, "2026-11-15", share("INV-2026-0001", 40000))
	w.pay(t, harbor, "2026-11-10", share("INV-2026-0003", 20000))

	a, err := w.svc.Account(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	if want := []invoices.Owed{{Currency: "USD", Total: 110000}}; !reflect.DeepEqual(a.Owed, want) {
		t.Errorf("owed %+v, want %+v", a.Owed, want)
	}
	if want := []invoices.Owed{{Currency: "USD", Total: 60000}}; !reflect.DeepEqual(a.Late, want) {
		t.Errorf("late %+v, want %+v", a.Late, want)
	}
	if want := []invoices.Owed{{Currency: "USD", Total: 170000}}; !reflect.DeepEqual(a.Billed, want) {
		t.Errorf("billed %+v, want %+v", a.Billed, want)
	}
	if got := openOnes(a.Open); got != "INV-2026-0001 2026-10-31, INV-2026-0002 2026-12-20" || !a.Invoiced || a.Overdue != 1 {
		t.Errorf("open %s, invoiced %v, overdue %d", got, a.Invoiced, a.Overdue)
	}
	want := []invoices.Step{
		{On: "2026-10-01", Balance: 100000},
		{On: "2026-11-15", Balance: 60000},
		{On: "2026-11-20", Balance: 110000},
		// The check for the third came in before it was dated, so comes
		// off on the day it rose, after it.
		{On: "2026-11-25", Balance: 130000},
		{On: "2026-11-25", Balance: 110000},
	}
	if !reflect.DeepEqual(a.History.Steps, want) {
		t.Errorf("history:\n got %+v\nwant %+v", a.History.Steps, want)
	}

	// A customer whose every invoice is paid has been invoiced, and owes
	// nothing.
	birch := w.customer(t, "Birchwood Books", "Portland", "ME")
	w.kept(t, birch, 4, "2026-11-01", "2026-12-01", 30000)
	w.pay(t, birch, "2026-11-02", share("INV-2026-0004", 30000))
	paid, err := w.svc.Account(t.Context(), *birch)
	if err != nil || !paid.Invoiced || len(paid.Owed) != 0 || len(paid.Open) != 0 || paid.NextDue != "" {
		t.Errorf("all paid: %+v, %v", paid, err)
	}
}

// What is owed across the business, overdue and by customer is what is left
// to pay: home's, the list's and search's sums all leave out what payments
// paid.
func TestWhatIsOwedOncePaid(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	w.kept(t, harbor, 2, "2026-11-20", "2026-12-20", 50000)
	w.kept(t, harbor, 3, "2026-11-20", "2026-12-20", 7000)
	w.pay(t, harbor, "2026-12-01", share("INV-2026-0001", 25000), share("INV-2026-0003", 7000))

	out, err := w.svc.Outstanding(t.Context())
	if want := []invoices.Owed{{Currency: "USD", Total: 125000}}; err != nil || !reflect.DeepEqual(out, want) {
		t.Errorf("Outstanding = %+v, %v", out, err)
	}
	over, err := w.svc.Overdue(t.Context())
	if err != nil || over.Count != 1 || !reflect.DeepEqual(over.Totals, []invoices.Owed{{Currency: "USD", Total: 75000}}) {
		t.Errorf("Overdue = %+v, %v", over, err)
	}
	owing, err := w.svc.Owing(t.Context())
	if err != nil || len(owing) != 2 || owing[0].Total != 75000 || owing[1].Total != 50000 {
		t.Errorf("Owing = %+v, %v", owing, err)
	}
	owed, err := w.svc.Owed(t.Context(), []uint64{harbor.ID})
	if err != nil || !reflect.DeepEqual(owed[harbor.ID], []invoices.Owed{{Currency: "USD", Total: 125000}}) {
		t.Errorf("Owed = %+v, %v", owed, err)
	}
}

// The list's Paid tab holds the invoices paid in full, which the counts say.
func TestThePaidTab(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	w.kept(t, harbor, 2, "2026-11-20", "2026-12-20", 50000)
	w.pay(t, harbor, "2026-12-01", share("INV-2026-0001", 100000), share("INV-2026-0002", 100))

	list, total, err := w.svc.List(t.Context(), invoices.ListOptions{Status: invoices.StatusPaid, Limit: 50})
	if err != nil || total != 1 || len(list) != 1 || *list[0].Invoice.Number != "INV-2026-0001" {
		t.Errorf("the Paid tab = %+v of %d, %v", list, total, err)
	}
	counts, err := w.svc.Counts(t.Context(), invoices.ListOptions{})
	if err != nil || counts.Paid != 1 || counts.Due != 1 || counts.All != 2 {
		t.Errorf("counts = %+v, %v", counts, err)
	}
}

// A sent invoice's page lists the payments towards it, each with its share,
// and what happened to them among what happened to it; one that payments
// paid any of is not voided, nor sent again once paid in full.
func TestASentInvoiceOncePaid(t *testing.T) {
	w := newWorld(t)
	d, number := w.sentToKestrel(t)
	kestrel := w.customerOf(t, d)
	total := d.Invoice.Total
	first := w.pay(t, kestrel, "2026-12-02", share(number, 1000))

	s, err := w.svc.Sent(t.Context(), number)
	if err != nil {
		t.Fatal(err)
	}
	if s.Invoice.AmountPaid != 1000 || len(s.Payments) != 1 || s.Payments[0].Payment.Number != first.Payment.Number ||
		s.Payments[0].Amount != 1000 {
		t.Fatalf("payments = %+v", s.Payments)
	}
	if len(s.History) == 0 || s.History[0].Action != payments.ActionRecorded {
		t.Errorf("history = %+v, want the payment first", s.History)
	}

	_, err = w.svc.Void(t.Context(), sam, number, "Billed twice.", number)
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict ||
		e.Message != number+" has been paid $10.00, so it cannot be voided: refund the payment first." {
		t.Errorf("voiding it = %v", err)
	}

	// Sent again, its email asks for what is left.
	if _, err := w.svc.SendAgain(t.Context(), sam, number, letter("ap@kestrel.example")); err != nil {
		t.Fatal(err)
	}
	mails := w.outbox(t)
	if got, want := mails[len(mails)-1].Params["amount"], utils.Money(total-1000, "USD"); got != want {
		t.Errorf("the email asks for %v, want %s", got, want)
	}

	w.pay(t, kestrel, "2026-12-03", share(number, total-1000))
	_, err = w.svc.SendAgain(t.Context(), sam, number, letter("ap@kestrel.example"))
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != number+" is paid, so it is not sent again." {
		t.Errorf("sending it again once paid = %v", err)
	}
}

// A paid invoice's PDF says the day it was paid in full: the day the money
// came in, not the day it was entered. One still owed says none.
func TestThePDFOfAPaidInvoice(t *testing.T) {
	w := newWorld(t)
	d, number := w.sentToKestrel(t)
	drawn := w.drawing()
	kestrel := w.customerOf(t, d)
	if _, err := w.svc.PDF(t.Context(), number); err != nil {
		t.Fatal(err)
	}
	// A check that came on the 3rd, entered on the 9th.
	w.clock = time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	w.pay(t, kestrel, "2026-12-03", share(number, d.Invoice.Total))
	if _, err := w.svc.PDF(t.Context(), number); err != nil {
		t.Fatal(err)
	}
	if owed, paid := drawn.asked[0], drawn.asked[1]; owed.PaidOn != "" || paid.PaidOn != "2026-12-03" ||
		paid.Standing != models.InvoicePaid || paid.Invoice.AmountPaid != d.Invoice.Total {
		t.Errorf("drew %q then %q (%s)", owed.PaidOn, paid.PaidOn, paid.Standing)
	}
}

// A statement lists each payment by the day it came in, after the invoices
// of that day; one before it began comes off the opening balance; and the
// open invoices are those not paid, each owing what is left.
func TestAStatementWithPayments(t *testing.T) {
	w := newWorld(t)
	c := w.account(t)
	drawn := w.drawing()
	var sent []models.Invoice
	if err := w.db.Where("customer_id = ? AND status = ?", c.ID, models.InvoiceDue).Order("id").Find(&sent).Error; err != nil {
		t.Fatal(err)
	}
	october, november, todays := sent[0], sent[1], sent[2]
	w.pay(t, c, "2026-10-25", share(*october.Number, october.Total))
	w.pay(t, c, today, share(*november.Number, 5000))

	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
		t.Fatal(err)
	}
	st := drawn.statements[0]
	if st.Opening != 0 {
		t.Errorf("opening %d, want October's invoice less its payment", st.Opening)
	}
	if len(st.Lines) != 3 || st.Lines[0].Number != *november.Number || st.Lines[1].Number != *todays.Number ||
		st.Lines[2].Number != "PAY-2026-0002" || !st.Lines[2].Payment || st.Lines[2].Amount != -5000 ||
		st.Lines[2].Method != models.MethodCheck || st.Lines[2].Reference != "3134" || st.Lines[2].Day != today {
		t.Errorf("lines %+v", st.Lines)
	}
	if len(st.Open) != 2 || st.Open[0].Owed != november.Total-5000 || st.Open[1].Owed != todays.Total {
		t.Errorf("open %+v", st.Open)
	}
}
