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
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// A credit note's credit goes back to the card a payment made online came
// from, through the payment provider, and is recorded as a refund of the
// payment naming the credit note, with the provider's ID for it; the invoice
// the payment paid stays paid. A refund of the rest of the payment later
// comes off that invoice, which is owed it again, and no more.
func TestRefundNoteGoesBackToTheCard(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	svc, harbor, sooner, p := paidOnline(t, w, prov)
	n := w.note(t, harbor, "CN-2026-0001", 100000, "2026-12-08", now)

	for _, invoice := range []*uint64{nil, &sooner.ID} {
		back, err := svc.NoteBackFor(t.Context(), w.db, harbor.ID, "USD", invoice)
		if err != nil || back == nil || back.Payment.Number != p.Number || back.Room != soonerPaid {
			t.Fatalf("a refund goes back through %+v (%v), want %s with all it paid", back, err, p.Number)
		}
	}
	if back, err := svc.NoteBackFor(t.Context(), w.db, harbor.ID, "EUR", nil); err != nil || back != nil {
		t.Errorf("in euros a refund goes back through %+v (%v), want none", back, err)
	}

	r, after, err := svc.RefundNote(t.Context(), w.db, sam, n, p.Number, 100000)
	if err != nil {
		t.Fatal(err)
	}
	if r.CreditNoteID == nil || *r.CreditNoteID != n.ID || r.ProviderRefund == "" || r.Reason != models.RefundCreditNote ||
		r.Note != "Website down, CN-2026-0001" || r.Amount != 100000 || r.Fee != 0 || r.RefundedOn != "2026-12-08" ||
		r.RefundedBy != "Sam Ortiz" || after.Status != models.PaymentPartRefunded {
		t.Fatalf("refunded %+v, the payment %s", r, after.Status)
	}
	if got := givenBack(t, prov, p); got != 100000 {
		t.Errorf("the card was given back %d, want 100000", got)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoicePaid || got.AmountPaid != soonerPaid {
		t.Errorf("%s is %s with %d paid, want it paid still", *sooner.Number, got.Status, got.AmountPaid)
	}

	f, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
		Amount: soonerPaid - 100000 + soonerFee, Fee: true, Reason: models.RefundCustomerAsked,
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Payment.Status != models.PaymentRefunded || len(f.Refunds) != 2 || len(f.Refunds[0].Off) != 0 {
		t.Errorf("refunded in full, the payment is %s with refunds %+v", f.Payment.Status, f.Refunds)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoiceDue || got.Balance() != soonerPaid-100000 {
		t.Errorf("%s is %s owing %d, want it owed what went back of the payment itself", *sooner.Number,
			got.Status, got.Balance())
	}
	if got := givenBack(t, prov, p); got != soonerPaid+soonerFee {
		t.Errorf("the card was given back %d, want all of it", got)
	}
}

// A credit note's refund that waits for the payment, while a refund of the
// payment itself is at the provider, reads what has gone back once it has it,
// though its own transaction read the database before that refund was
// recorded: the provider is asked for a second refund, not for the first
// again, and each is recorded, with all the money that went back.
func TestRefundNoteWhileThePaymentIsRefunded(t *testing.T) {
	w := newWorld(t)
	// The payment's refund is held at the provider until the credit note's
	// transaction has read, which on SQLite begins only once the other ends.
	asked, read := make(chan struct{}), make(chan struct{})
	reached := func(c <-chan struct{}, what string) {
		select {
		case <-c:
		case <-time.After(20 * time.Second):
			t.Errorf("waited for %s", what)
		}
	}
	var asking, reading sync.Once
	prov := stand()
	prov.refunding = func() {
		asking.Do(func() {
			close(asked)
			if !db.SingleWriter(w.db) {
				reached(read, "the credit note's refund to read")
			}
		})
	}
	svc, harbor, _, p := paidOnline(t, w, prov)
	n := w.note(t, harbor, "CN-2026-0001", 50000, "2026-12-08", now)

	var own error
	var refunding sync.WaitGroup
	refunding.Go(func() {
		_, own = svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
			Amount: 50000, Reason: models.RefundCustomerAsked,
		})
	})
	reached(asked, "the payment's refund to be asked for")
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var c models.Customer
		err := tx.Take(&c, n.CustomerID).Error
		reading.Do(func() { close(read) })
		if err != nil {
			return err
		}
		_, _, err = svc.RefundNote(t.Context(), tx, sam, n, p.Number, 50000)
		return err
	})
	refunding.Wait()
	if own != nil || err != nil {
		t.Fatalf("the payment's refund: %v; the credit note's: %v", own, err)
	}

	var rs []models.Refund
	if err := w.db.Order("id").Find(&rs).Error; err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0].CreditNoteID != nil || rs[1].CreditNoteID == nil || rs[0].ProviderRefund == "" ||
		rs[1].ProviderRefund == "" || rs[0].ProviderRefund == rs[1].ProviderRefund {
		t.Errorf("recorded %+v, want the payment's own refund and the credit note's, each the provider's own", rs)
	}
	if got := givenBack(t, prov, p); got != 100000 {
		t.Errorf("the card was given back %d, want both refunds", got)
	}
}

// Only what a payment paid invoices can go back as a credit note's credit:
// what it holds as account credit stays the customer's, for a refund of the
// payment itself to take first, so that no credit is left on a payment all of
// whose money went back.
func TestRefundNoteKeepsThePaymentsCredit(t *testing.T) {
	w := newWorld(t)
	kestrel := w.customer(t, "Kestrel Law", "USD")
	inv := w.invoice(t, kestrel, "INV-2026-0401", 40000, "2026-12-30")
	f, err := w.svc.Record(t.Context(), sam, payments.Input{
		Customer: kestrel.Slug, Amount: 50000, ReceivedOn: "2026-12-01", Method: models.MethodCheck, Reference: "3134",
		Invoices: []payments.Apply{{Number: "INV-2026-0401", Amount: 40000}}, LeftOver: payments.LeftCredit,
	})
	if err != nil {
		t.Fatal(err)
	}
	p := f.Payment
	n := w.note(t, kestrel, "CN-2026-0001", 35000, "2026-12-08", now)
	back, err := w.svc.NoteBackFor(t.Context(), w.db, kestrel.ID, "USD", &inv.ID)
	if err != nil || back == nil || back.Room != 40000 {
		t.Fatalf("a refund goes back through %+v (%v), want what the payment paid the invoice", back, err)
	}
	r, _, err := w.svc.RefundNote(t.Context(), w.db, sam, n, p.Number, 30000)
	if err != nil {
		t.Fatal(err)
	}
	if r.ProviderRefund != "" {
		t.Errorf("a payment by hand was given back through a provider: %+v", r)
	}
	_, _, err = w.svc.RefundNote(t.Context(), w.db, sam, n, p.Number, 10100)
	if e, ok := apierr.As(err); !ok || e.Status != 409 || e.Message != "No more than $100.00 can go back through PAY-2026-0001 now." {
		t.Errorf("more than the room: %v", err)
	}

	f, err = w.svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
		Amount: 20000, Reason: models.RefundCustomerAsked,
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Payment.Status != models.PaymentRefunded || f.Payment.Unapplied != 0 {
		t.Errorf("refunded in full, the payment is %s holding %d", f.Payment.Status, f.Payment.Unapplied)
	}
	if got := w.reread(t, inv); got.Balance() != 10000 {
		t.Errorf("%s owes %d, want what went back of what the payment paid it itself", *inv.Number, got.Balance())
	}
	credit, err := w.svc.CreditOf(t.Context(), kestrel)
	if err != nil || len(credit.On) != 0 {
		t.Errorf("the customer holds %+v (%v), want no payment holding credit", credit, err)
	}

	// The Refunds tab lists the credit note's refund by the credit note.
	page, err := w.svc.Refunds(t.Context(), 10, 0)
	if err != nil || len(page.Items) != 2 || page.Items[0].CreditNote != "" ||
		page.Items[1].CreditNote != "CN-2026-0001" || page.Items[1].Payment.Number != p.Number {
		t.Errorf("the refunds listed are %+v, %v", page, err)
	}
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "credit_notes"})
		_, err := w.svc.Refunds(t.Context(), 10, 0)
		if !errors.Is(err, testsupport.ErrInjected) ||
			!strings.Contains(err.Error(), "find the credit notes the refunds were of") {
			t.Errorf("got %v, want the failure", err)
		}
	})
}

// A credit note's credit goes back through no payment that cannot take it: in
// another currency, one through a payment provider the server does not take
// payments through, one still clearing, or one the provider gave this money
// back for already, as a refund of the payment itself; and the provider's
// refusal is passed on.
func TestRefundNoteRefuses(t *testing.T) {
	t.Run("not through this server", func(t *testing.T) {
		w := newWorld(t)
		harbor := w.customer(t, "Harbor Pine Dental", "USD")
		inv := w.invoice(t, harbor, "INV-2026-0401", 40000, "2026-12-30")
		if _, err := w.svc.Record(t.Context(), sam, payments.Input{
			Customer: harbor.Slug, Amount: 40000, ReceivedOn: "2026-12-01", Method: models.MethodCheck,
			Invoices: []payments.Apply{{Number: "INV-2026-0401", Amount: 40000}},
		}); err != nil {
			t.Fatal(err)
		}
		if err := w.db.Model(&models.Payment{}).Where("number = ?", "PAY-2026-0001").
			Update("provider", "paypal").Error; err != nil {
			t.Fatal(err)
		}
		if back, err := w.svc.NoteBackFor(t.Context(), w.db, harbor.ID, "USD", &inv.ID); err != nil || back != nil {
			t.Errorf("a refund goes back through %+v (%v), want none", back, err)
		}
		n := w.note(t, harbor, "CN-2026-0001", 1000, "2026-12-08", now)
		euro := n
		euro.Currency = "EUR"
		_, _, err := w.svc.RefundNote(t.Context(), w.db, sam, euro, "PAY-2026-0001", 1000)
		if e, ok := apierr.As(err); !ok || e.Status != 409 {
			t.Errorf("in another currency: %v", err)
		}
		_, _, err = w.svc.RefundNote(t.Context(), w.db, sam, n, "PAY-2026-0404", 1000)
		if _, ok := apierr.As(err); ok || err == nil {
			t.Errorf("through a payment nobody has: %v", err)
		}
		if err := w.db.Model(&models.Payment{}).Where("number = ?", "PAY-2026-0001").
			Update("status", models.PaymentPending).Error; err != nil {
			t.Fatal(err)
		}
		_, _, err = w.svc.RefundNote(t.Context(), w.db, sam, n, "PAY-2026-0001", 1000)
		if e, ok := apierr.As(err); !ok || e.Status != 409 {
			t.Errorf("through a payment clearing: %v", err)
		}
	})
	t.Run("given back already", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		svc, harbor, _, p := paidOnline(t, w, prov)
		first, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
			Amount: 50000, Reason: models.RefundCustomerAsked,
		})
		if err != nil {
			t.Fatal(err)
		}
		answers := prov
		answers.refund = &provider.Refund{ID: first.Refunds[0].Refund.ProviderRefund, Amount: 1000, Currency: "usd"}
		n := w.note(t, harbor, "CN-2026-0001", 1000, "2026-12-08", now)
		_, _, err = paying(t, w, answers).RefundNote(t.Context(), w.db, sam, n, p.Number, 1000)
		if e, ok := apierr.As(err); !ok || e.Status != 409 {
			t.Errorf("given back already: %v", err)
		}
		refusing := prov
		refusing.refundErr = provider.ErrUnavailable
		_, _, err = paying(t, w, refusing).RefundNote(t.Context(), w.db, sam, n, p.Number, 1000)
		if e, ok := apierr.As(err); !ok || e.Status != 503 || !errors.Is(err, provider.ErrUnavailable) {
			t.Errorf("the provider away: %v", err)
		}
	})
}
