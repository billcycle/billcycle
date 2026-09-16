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
	"github.com/billcycle/billcycle/services/audit"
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

// refund gives back amount of the payment numbered number, on the clock's
// day, from the invoices it paid, the last first.
func (w *world) refund(t *testing.T, number string, amount int64) *payments.Found {
	t.Helper()
	svc := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
		payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	f, err := svc.Refund(t.Context(), sam, number, payments.RefundInput{Amount: amount, Reason: models.RefundCustomerAsked})
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	return f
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
	// A lost dispute of the payment reversed, which paid the invoice again, is among what happened to it; what
	// another dispute's end left for staff to look into is not.
	for _, action := range []string{payments.ActionDisputeOver, payments.ActionDisputeReversed} {
		if err := w.db.Create(&models.Activity{
			OccurredAt: time.Now(), ActorKind: models.ActorSystem, ActorName: "Stripe", Action: action, Details: "{}",
			SubjectKind: models.SubjectPayment, SubjectID: &first.Payment.ID,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if s, err = w.svc.Sent(t.Context(), number); err != nil || len(s.History) < 2 ||
		s.History[0].Action != payments.ActionDisputeReversed || s.History[1].Action != payments.ActionRecorded {
		t.Errorf("history = %+v, %v; want the dispute reversed, then the payment", s.History, err)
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

// Account credit that pays an invoice lowers the customer's balance on the
// day it was applied, not the day its money came in, as it paid no invoice
// until then; the invoice's page lists what it paid as credit, with that day
// and who applied it, and its history says it was applied, and nothing of
// the payment that brought the credit, which paid it nothing as it came.
func TestAnInvoicePaidFromAccountCredit(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	svc := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
		payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	f, err := svc.Record(t.Context(), sam, payments.Input{
		Customer: harbor.Slug, Amount: 30000, ReceivedOn: "2026-11-15", Method: models.MethodCheck, Reference: "3134",
		LeftOver: payments.LeftCredit,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyCredit(t.Context(), sam, "INV-2026-0001", 30000); err != nil {
		t.Fatal(err)
	}

	a, err := w.svc.Account(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	want := []invoices.Step{{On: "2026-10-01", Balance: 100000}, {On: "2026-12-08", Balance: 70000}}
	if !reflect.DeepEqual(a.History.Steps, want) {
		t.Errorf("history:\n got %+v\nwant %+v", a.History.Steps, want)
	}

	s, err := w.svc.Sent(t.Context(), "INV-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Payments) != 1 || s.Payments[0].Payment.Number != f.Payment.Number || s.Payments[0].Amount != 30000 ||
		!s.Payments[0].Credit || s.Payments[0].AppliedOn != "2026-12-08" || s.Payments[0].AppliedBy != "Sam Ortiz" {
		t.Errorf("payments = %+v", s.Payments)
	}
	if len(s.History) != 2 || s.History[0].Action != payments.ActionCreditApplied ||
		s.History[1].Action != payments.ActionRecorded {
		t.Errorf("history = %+v, want credit applied, then the payment's own entry", s.History)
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
// open invoices are those not paid, each owing what is left. A payment the
// card's bank disputes is listed as paid until the bank decides.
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
	if err := w.db.Model(&models.Payment{}).Where("number = ?", "PAY-2026-0002").
		Update("status", models.PaymentDisputed).Error; err != nil {
		t.Fatal(err)
	}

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

// Money given back is owed again: the invoice it came off is open for that
// much, late if its day has passed, and the balance's history rises again on
// the day it went back.
func TestWhereACustomerStandsOnceRefunded(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	w.pay(t, harbor, "2026-10-15", share("INV-2026-0001", 100000))
	w.clock = time.Date(2026, 11, 2, 15, 0, 0, 0, time.UTC)
	w.refund(t, "PAY-2026-0001", 30000)
	w.clock = now

	a, err := w.svc.Account(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	if want := []invoices.Owed{{Currency: "USD", Total: 30000}}; !reflect.DeepEqual(a.Owed, want) ||
		!reflect.DeepEqual(a.Late, want) {
		t.Errorf("owed %+v and late %+v, want %+v", a.Owed, a.Late, want)
	}
	if got := openOnes(a.Open); got != "INV-2026-0001 2026-10-31" || a.Overdue != 1 {
		t.Errorf("open %s, overdue %d", got, a.Overdue)
	}
	want := []invoices.Step{
		{On: "2026-10-01", Balance: 100000},
		{On: "2026-10-15", Balance: 0},
		{On: "2026-11-02", Balance: 30000},
	}
	if !reflect.DeepEqual(a.History.Steps, want) {
		t.Errorf("history:\n got %+v\nwant %+v", a.History.Steps, want)
	}
}

// An invoice's payments are each what still pays it: what went back of a
// payment from this invoice comes off its share there, and what went back
// from another invoice the payment paid comes off nothing here.
func TestAnInvoicesPaymentsOnceRefunded(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	w.kept(t, harbor, 2, "2026-11-01", "2026-11-30", 50000)
	w.pay(t, harbor, "2026-11-15", share("INV-2026-0001", 100000), share("INV-2026-0002", 50000))
	// The last paid first: all of the second invoice's share, then some of the first's.
	w.refund(t, "PAY-2026-0001", 60000)

	for _, c := range []struct {
		number string
		want   []int64
	}{
		{"INV-2026-0001", []int64{90000}},
		{"INV-2026-0002", []int64{0}},
	} {
		got, err := w.svc.Sent(t.Context(), c.number)
		if err != nil {
			t.Fatal(err)
		}
		shares := make([]int64, len(got.Payments))
		for i, p := range got.Payments {
			shares[i] = p.Amount
			if p.Payment.Status != models.PaymentPartRefunded {
				t.Errorf("%s: payment %s is %s", c.number, p.Payment.Number, p.Payment.Status)
			}
		}
		if !reflect.DeepEqual(shares, c.want) {
			t.Errorf("%s: shares %v, want %v", c.number, shares, c.want)
		}
		var paid int64
		for _, s := range shares {
			paid += s
		}
		if paid != got.Invoice.AmountPaid {
			t.Errorf("%s: the shares come to %d, but it says %d was paid", c.number, paid, got.Invoice.AmountPaid)
		}
	}
}

// A statement lists each refund by the day it went back, after the payments
// of that day, raising what is owed again; one before it began goes back on
// the opening balance; and an invoice a refund made due again is open,
// owing what went back. A card fee given back with a refund was never owed,
// and raises nothing.
func TestAStatementWithRefunds(t *testing.T) {
	w := newWorld(t)
	c := w.account(t)
	drawn := w.drawing()
	var sent []models.Invoice
	if err := w.db.Where("customer_id = ? AND status = ?", c.ID, models.InvoiceDue).Order("id").Find(&sent).Error; err != nil {
		t.Fatal(err)
	}
	october, november, todays := sent[0], sent[1], sent[2]
	w.pay(t, c, "2026-10-25", share(*october.Number, october.Total))
	w.clock = time.Date(2026, 10, 28, 15, 0, 0, 0, time.UTC)
	w.refund(t, "PAY-2026-0001", 1000)
	w.clock = now
	w.pay(t, c, today, share(*november.Number, november.Total))
	w.refund(t, "PAY-2026-0002", 2500)
	for amount, fee := range map[int64]int64{1000: 30, 2500: 75} {
		if err := w.db.Model(&models.Refund{}).Where("amount = ?", amount).
			Updates(map[string]any{"amount": amount + fee, "fee": fee}).Error; err != nil {
			t.Fatal(err)
		}
	}

	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
		t.Fatal(err)
	}
	st := drawn.statements[0]
	if st.Opening != 1000 {
		t.Errorf("opening %d, want what went back of October's payment", st.Opening)
	}
	if len(st.Lines) != 4 || st.Lines[0].Number != *november.Number || st.Lines[1].Number != *todays.Number ||
		st.Lines[2].Number != "PAY-2026-0002" || !st.Lines[2].Payment || st.Lines[2].Amount != -november.Total ||
		st.Lines[3].Number != "PAY-2026-0002" || !st.Lines[3].Refund || st.Lines[3].Payment ||
		st.Lines[3].Amount != 2500 || st.Lines[3].Day != today {
		t.Errorf("lines %+v", st.Lines)
	}
	if len(st.Open) != 3 || st.Open[0].Owed != 1000 || st.Open[1].Owed != 2500 || st.Open[2].Owed != todays.Total {
		t.Errorf("open %+v", st.Open)
	}
}

// byBank writes a bank payment from c, numbered pay, of amount towards the
// invoice numbered number, started on day and standing at status, with the
// trail's entry of its start: one still clearing holds its amount on the
// invoice, as its start does, and one the bank returned holds nothing.
func (w *world) byBank(t *testing.T, c *models.Customer, number, pay, day, status string, amount int64) models.Payment {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Where("number = ?", number).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	p := models.Payment{
		Number: pay, CustomerID: c.ID, Status: status, Method: models.MethodBankAccount, Amount: amount,
		Currency: "USD", ReceivedOn: day, Provider: "dev", ProviderPayment: "pi_dev_" + pay, BankName: "TEST BANK",
		Last4: "6789", CreatedAt: w.clock, UpdatedAt: w.clock,
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Create(&models.PaymentAllocation{PaymentID: p.ID, InvoiceID: inv.ID, Amount: amount}).Error; err != nil {
		t.Fatal(err)
	}
	if status == models.PaymentPending {
		if err := w.db.Model(&inv).Update("amount_clearing", inv.AmountClearing+amount).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := audit.Record(t.Context(), w.db, w.clock, audit.Event{
		Actor: audit.Contact(*c), Action: payments.ActionBankStarted, About: audit.Payment(p.ID, c.ID),
		Details: map[string]any{"number": pay},
	}); err != nil {
		t.Fatal(err)
	}
	return p
}

// A bank payment still clearing, or one the bank returned, has paid nothing:
// what the customer owes, and the history of their balance, leave both out.
// The invoice's page lists both, each with where it stands, and its history
// says each started; and the invoice cannot be voided while one is clearing,
// as the bank may yet pay it.
func TestASentInvoiceWhileABankPaymentClears(t *testing.T) {
	w := newWorld(t)
	d, number := w.sentToKestrel(t)
	kestrel := w.customerOf(t, d)
	total := d.Invoice.Total
	w.byBank(t, kestrel, number, "PAY-2026-0901", "2026-12-01", models.PaymentFailed, 1000)
	w.byBank(t, kestrel, number, "PAY-2026-0902", "2026-12-02", models.PaymentPending, 2000)

	s, err := w.svc.Sent(t.Context(), number)
	if err != nil {
		t.Fatal(err)
	}
	inv := s.Invoice
	if inv.Status != models.InvoiceDue || inv.AmountPaid != 0 || inv.AmountClearing != 2000 || inv.Balance() != total ||
		inv.Payable() != total-2000 {
		t.Errorf("the invoice is %s, paid %d, clearing %d", inv.Status, inv.AmountPaid, inv.AmountClearing)
	}
	if len(s.Payments) != 2 || s.Payments[0].Payment.Status != models.PaymentFailed ||
		s.Payments[1].Payment.Status != models.PaymentPending || s.Payments[1].Amount != 2000 {
		t.Errorf("payments = %+v", s.Payments)
	}
	if len(s.History) < 2 || s.History[0].Action != payments.ActionBankStarted ||
		s.History[1].Action != payments.ActionBankStarted {
		t.Errorf("history = %+v, want both starts first", s.History)
	}

	a, err := w.svc.Account(t.Context(), *kestrel)
	if err != nil {
		t.Fatal(err)
	}
	if want := []invoices.Owed{{Currency: "USD", Total: total}}; !reflect.DeepEqual(a.Owed, want) {
		t.Errorf("owed %+v, want %+v", a.Owed, want)
	}
	if steps := a.History.Steps; len(steps) != 1 || steps[0].Balance != total {
		t.Errorf("history %+v, want the invoice alone", steps)
	}

	before := w.snapshot(t)
	_, err = w.svc.Void(t.Context(), sam, number, "Billed twice.", number)
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != "A bank payment of $20.00 towards "+
		number+" is still clearing, so it cannot be voided until the bank answers." {
		t.Errorf("voiding it = %v", err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
	}
}
