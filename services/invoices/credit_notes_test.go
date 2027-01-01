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
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// creditNote keeps a credit note of total to c, issued on day at the clock's
// moment and holding all it credits, as one is issued and kept as account
// credit.
func (w *world) creditNote(t *testing.T, c *models.Customer, number string, total int64, day string) models.CreditNote {
	t.Helper()
	n := models.CreditNote{
		CustomerID: c.ID, Number: number, Status: models.CreditNoteOpen, Reason: "Website down, " + number,
		IssuedOn: day, Currency: c.Currency, Amount: total, Total: total, Unused: total, IssuedBy: "Sam Ortiz",
		IssuedAt: w.clock, UpdatedAt: w.clock,
	}
	if err := w.db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// paidAs is what paid an invoice, as a test compares it: the number of the
// payment or the credit note, how much, whether it was account credit, and
// whether a credit note.
type paidAs struct {
	Number     string
	Amount     int64
	Credit     bool
	CreditNote bool
}

// paidAsOf is paid as a test compares it.
func paidAsOf(paid []invoices.PaidBy) []paidAs {
	out := make([]paidAs, len(paid))
	for i, p := range paid {
		out[i] = paidAs{Number: p.Number(), Amount: p.Amount, Credit: p.Credit, CreditNote: p.CreditNote != nil}
	}
	return out
}

// A credit note's credit comes off an invoice as it is sent, with the
// payments' credit, as much as there is; its email and Preview count it as
// they count the payments'. The invoice lists what each gave it, a credit
// note by its number, and the credit note holds nothing more.
func TestCreditNotesComeOffAnInvoiceAsItIsSent(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	pay := w.credit(t, invoices.Options{})
	c := w.fields(t)
	older := credited(t, pay, c, 50000, "2026-12-01")
	n := w.creditNote(t, c, "CN-2026-0001", 30000, "2026-11-20")
	d := w.make(t, redesign(c))

	if out, err := w.svc.Outgoing(t.Context(), d.Invoice.ID); err != nil || out.Credit != 80000 {
		t.Fatalf("the email beforehand: %+v, %v", out, err)
	}
	sent := w.send(t, d, "billing@kestrel.example")
	if inv := sent.Invoice; inv.AmountPaid != 80000 || inv.AmountCredit != 80000 || inv.Status != models.InvoiceDue {
		t.Fatalf("the invoice sent: %+v", inv)
	}
	want := []paidAs{{older.Number, 50000, true, false}, {n.Number, 30000, true, true}}
	if got := paidAsOf(sent.Payments); !reflect.DeepEqual(got, want) {
		t.Errorf("paid by %+v, want %+v", got, want)
	}
	if left := left(t, pay, c); left != 0 {
		t.Errorf("%d of credit left", left)
	}
	var after models.CreditNote
	if err := w.db.Take(&after, n.ID).Error; err != nil || after.Unused != 0 || after.Status != models.CreditNoteApplied {
		t.Errorf("the credit note after = %+v, %v", after, err)
	}
}

// An invoice's payments list the credit notes applied to it where they were
// applied among them, by the moment each paid it, a bank payment's the moment
// it cleared, with the day it was applied and who applied it; so do the
// portal's invoice and its paid list, which says a credit note paid it last
// when one did.
func TestAnInvoicesPaymentsListTheCreditNotesAppliedToIt(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	inv := w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 110000)
	pay := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
		payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	first := w.pay(t, harbor, "2026-11-02", share("INV-2026-0001", 20000))
	// A bank payment started now, which cleared after the first credit note
	// was applied.
	bank := w.byBank(t, harbor, "INV-2026-0001", "PAY-2026-0901", today, models.PaymentSucceeded, 10000)
	cleared := now.Add(90 * time.Minute)
	if err := w.db.Model(&bank).Updates(map[string]any{"cleared_on": today, "cleared_at": cleared}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Invoice{}).Where("id = ?", inv.ID).
		Update("amount_paid", 30000).Error; err != nil {
		t.Fatal(err)
	}
	w.clock = now.Add(time.Hour)
	n := w.creditNote(t, harbor, "CN-2026-0001", 30000, today)
	if _, err := pay.ApplyCredit(t.Context(), sam, "INV-2026-0001", 30000); err != nil {
		t.Fatal(err)
	}
	w.clock = now.Add(2 * time.Hour)
	last := w.pay(t, harbor, "2026-12-08", share("INV-2026-0001", 40000))
	w.clock = now.Add(3 * time.Hour)
	w.creditNote(t, harbor, "CN-2026-0002", 10000, today)
	if _, err := pay.ApplyCredit(t.Context(), sam, "INV-2026-0001", 10000); err != nil {
		t.Fatal(err)
	}

	s, err := w.svc.Sent(t.Context(), "INV-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	want := []paidAs{
		{first.Payment.Number, 20000, false, false}, {n.Number, 30000, true, true}, {bank.Number, 10000, false, false},
		{last.Payment.Number, 40000, false, false}, {"CN-2026-0002", 10000, true, true},
	}
	if got := paidAsOf(s.Payments); !reflect.DeepEqual(got, want) {
		t.Errorf("paid by %+v,\nwant %+v", got, want)
	}
	if p := s.Payments[1]; p.AppliedOn != today || p.AppliedBy != "Sam Ortiz" || p.Payment.ID != 0 {
		t.Errorf("the credit note's share = %+v", p)
	}

	portal, err := w.svc.PortalInvoice(t.Context(), *harbor, "INV-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if got := paidAsOf(portal.Payments); !reflect.DeepEqual(got, want) {
		t.Errorf("the portal's invoice is paid by %+v", got)
	}
	all, err := w.svc.PortalPaid(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || !reflect.DeepEqual(paidAsOf(all[0].Payments), want) {
		t.Errorf("paid = %+v", all)
	}
	with, err := w.svc.PaidWith(t.Context(), []uint64{inv.ID})
	if err != nil || with[inv.ID].Number() != "CN-2026-0002" || !with[inv.ID].Credit {
		t.Errorf("paid with %+v, %v", with, err)
	}
}

// A credit note's credit lowers what the customer owes on the day it was
// applied, as a payment's account credit does.
func TestWhereACustomerStandsOnceCredited(t *testing.T) {
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
	w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
	pay := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
		payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	w.creditNote(t, harbor, "CN-2026-0001", 30000, "2026-11-20")
	// Another customer's credit note is not theirs.
	w.creditNote(t, w.kestrel(t), "CN-2026-0002", 5000, "2026-11-20")
	if _, err := pay.ApplyCredit(t.Context(), sam, "INV-2026-0001", 30000); err != nil {
		t.Fatal(err)
	}

	a, err := w.svc.Account(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	want := []invoices.Step{{On: "2026-10-01", Balance: 100000}, {On: today, Balance: 70000}}
	if !reflect.DeepEqual(a.History.Steps, want) {
		t.Errorf("history:\n got %+v\nwant %+v", a.History.Steps, want)
	}
}

// A statement lists each credit note by the day it was issued, lowering what
// is owed by all it credits whatever its credit went to since, after the
// payments of that day and before the refunds; one issued before the
// statement begins comes off the opening balance.
func TestAStatementWithCreditNotes(t *testing.T) {
	w := newWorld(t)
	c := w.account(t)
	drawn := w.drawing()
	var sent []models.Invoice
	if err := w.db.Where("customer_id = ? AND status = ?", c.ID, models.InvoiceDue).Order("id").Find(&sent).Error; err != nil {
		t.Fatal(err)
	}
	november, todays := sent[1], sent[2]
	w.creditNote(t, c, "CN-2026-0001", 5000, "2026-10-30")
	w.pay(t, c, today, share(*november.Number, 9000))
	w.refund(t, "PAY-2026-0001", 2000)
	w.creditNote(t, c, "CN-2026-0002", 7000, today)

	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
		t.Fatal(err)
	}
	st := drawn.statements[0]
	if st.Opening != sent[0].Total-5000 {
		t.Errorf("opening %d, want October's invoice less the credit note before November", st.Opening)
	}
	type line struct {
		number string
		amount int64
		credit bool
	}
	var got []line
	for _, l := range st.Lines {
		got = append(got, line{l.Number, l.Amount, l.CreditNote})
	}
	want := []line{
		{*november.Number, november.Total, false}, {*todays.Number, todays.Total, false},
		{"PAY-2026-0001", -9000, false}, {"CN-2026-0002", -7000, true}, {"PAY-2026-0001", 2000, false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines %+v,\nwant %+v", got, want)
	}
	if l := st.Lines[3]; l.Day != today || l.Title != "Website down, CN-2026-0002" || l.Payment || l.Refund {
		t.Errorf("the credit note's line = %+v", l)
	}
}

// A credit note's credit given back is a refund of the credit note, by its
// number, which raises the balance again as any refund does; and a void
// credit note raises it by what voiding took back, on the day it was voided,
// after the day's refunds. One voided before the statement begins counts in
// the opening balance, and one voided after today is not on it yet.
func TestAStatementWithCreditNotesRefundedOrVoided(t *testing.T) {
	w := newWorld(t)
	c := w.account(t)
	drawn := w.drawing()
	var sent []models.Invoice
	if err := w.db.Where("customer_id = ? AND status = ?", c.ID, models.InvoiceDue).Order("id").Find(&sent).Error; err != nil {
		t.Fatal(err)
	}
	paid := w.pay(t, c, today, share(*sent[1].Number, 9000))
	refunded := w.creditNote(t, c, "CN-2026-0001", 3000, today)
	if err := w.db.Create(&models.Refund{
		PaymentID: paid.Payment.ID, Amount: 3000, Reason: models.RefundCreditNote, Note: refunded.Reason,
		RefundedOn: today, RefundedBy: "Sam Ortiz", CreatedAt: w.clock, CreditNoteID: &refunded.ID,
	}).Error; err != nil {
		t.Fatal(err)
	}
	voids := []struct {
		number, on string
		back       int64
	}{{"CN-2026-0002", "2026-10-30", 1000}, {"CN-2026-0003", today, 4000}, {"CN-2026-0004", "2026-12-31", 500}}
	for _, v := range voids {
		n := w.creditNote(t, c, v.number, 5000, "2026-10-29")
		if err := w.db.Model(&n).Updates(map[string]any{
			"status": models.CreditNoteVoid, "unused": 0, "taken_back": v.back, "voided_on": v.on,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
		t.Fatal(err)
	}
	st := drawn.statements[0]
	if want := sent[0].Total - 3*5000 + 1000; st.Opening != want {
		t.Errorf("opening %d, want %d: October's invoice less the credit notes, and what one voided took back",
			st.Opening, want)
	}
	type line struct {
		number         string
		amount         int64
		refund, voided bool
	}
	var got []line
	for _, l := range st.Lines[2:] {
		got = append(got, line{l.Number, l.Amount, l.Refund, l.Voided})
	}
	want := []line{
		{"PAY-2026-0001", -9000, false, false}, {"CN-2026-0001", -3000, false, false},
		{"CN-2026-0001", 3000, true, false}, {"CN-2026-0003", 4000, false, true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines %+v,\nwant %+v", got, want)
	}
}

// Each statement reading the credit notes an invoice's page, the customer's
// account or their statement reads, failed, is an error that says what was
// being read.
func TestReadingCreditNotesWhenTheDatabaseFails(t *testing.T) {
	q := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Query, Table: table} }
	sentOne := func(w *world, _ *models.Customer) error {
		_, err := w.svc.Sent(t.Context(), "INV-2026-0001")
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(w *world, c *models.Customer) error
		says  string
	}{
		{"an invoice's credit notes' shares", q("credit_note_allocations"), sentOne,
			"read the credit notes applied to the invoices"},
		{"an invoice's credit notes", q("credit_notes"), sentOne, "find the credit notes applied to the invoices"},
		{"the account", testsupport.Fault{Op: testsupport.Row, Table: "credit_note_allocations"},
			func(w *world, c *models.Customer) error {
				_, err := w.svc.Account(t.Context(), *c)
				return err
			}, "find the credit applied from the customer's credit notes"},
		{"the statement", q("credit_notes"), func(w *world, c *models.Customer) error {
			_, err := w.svc.Statement(t.Context(), c.Slug, "")
			return err
		}, "read the customer's credit notes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor := w.customer(t, "Harbor & Pine Dental", "Portland", "ME")
			w.kept(t, harbor, 1, "2026-10-01", "2026-10-31", 100000)
			w.creditNote(t, harbor, "CN-2026-0001", 30000, today)
			pay := payments.New(w.db, w.rules, w.counters, payments.Receipts{},
				payments.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
			if _, err := pay.ApplyCredit(t.Context(), sam, "INV-2026-0001", 30000); err != nil {
				t.Fatal(err)
			}
			testsupport.Fail(t, w.db, tt.fault)
			if err := tt.do(w, harbor); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("= %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
