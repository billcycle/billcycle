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

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
)

// A customer's Payments page in the portal has their account credit, held on
// the payments it was left over from, the first received first, and offers
// it on their invoice owed that is due first. Using it there takes as much
// as that invoice still owes, from the first payment first, applied by their
// contact, and the trail says the customer used it; the rest is offered on
// the next invoice, and credit less than an invoice owes pays what it can of
// it. With none left, nothing is offered.
func TestUsingAccountCreditFromThePortal(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	sooner := w.credited(t, c, 5000, "2026-12-01")
	later := w.credited(t, c, 2000, "2026-12-03")
	big := w.invoice(t, c, "INV-2026-0410", 10000, "2026-12-20")
	small := w.invoice(t, c, "INV-2026-0411", 3000, "2026-12-15")

	page, err := w.svc.Portal(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if page.Credit.Amount != 7000 || page.Credit.Currency != "USD" || len(page.Credit.On) != 2 ||
		page.Credit.On[0].ID != sooner.ID || page.Credit.On[1].ID != later.ID || page.UseOn == nil ||
		page.UseOn.ID != small.ID {
		t.Fatalf("the page offers %+v on %+v", page.Credit, page.UseOn)
	}

	by := audit.Contact(c)
	inv, used, err := w.svc.UseCredit(t.Context(), by, c, " INV-2026-0411 ")
	if err != nil {
		t.Fatal(err)
	}
	if used != 3000 || inv.ID != small.ID || inv.Status != models.InvoicePaid || inv.AmountCredit != 3000 ||
		inv.Balance() != 0 || inv.PaidOn != "2026-12-08" {
		t.Errorf("used %d, the invoice after = %+v", used, inv)
	}
	if shares := w.sharesOf(t, small); len(shares) != 1 || shares[0].PaymentID != sooner.ID ||
		shares[0].Amount != 3000 || !shares[0].FromCredit || shares[0].AppliedBy != "Ines Duarte" ||
		shares[0].AppliedOn != "2026-12-08" {
		t.Errorf("shares = %+v", shares)
	}
	a, details := w.lastSaid(t)
	if a.Action != "payments.credit_applied" || a.ActorKind != models.ActorCustomer || a.ActorName != "Ines Duarte" ||
		*a.SubjectID != small.ID {
		t.Errorf("the trail says %+v", a)
	}
	want := `{"amount":3000,"currency":"USD","customer":"Copperline Logistics",` +
		`"from":[{"amount":3000,"number":"PAY-2026-0001"}],"how":"customer","left":4000,"number":"INV-2026-0411",` +
		`"paid":true}`
	if b, _ := json.Marshal(details); string(b) != want {
		t.Errorf("the trail's details = %s,\nwant %s", b, want)
	}

	// What is left is offered on the next invoice, which it pays only part
	// of: all of it goes there.
	page, err = w.svc.Portal(t.Context(), c)
	if err != nil || page.Credit.Amount != 4000 || page.UseOn == nil || page.UseOn.ID != big.ID {
		t.Fatalf("the page then offers %+v on %+v, %v", page.Credit, page.UseOn, err)
	}
	inv, used, err = w.svc.UseCredit(t.Context(), by, c, "INV-2026-0410")
	if err != nil {
		t.Fatal(err)
	}
	if used != 4000 || inv.Status != models.InvoiceDue || inv.AmountCredit != 4000 || inv.Balance() != 6000 {
		t.Errorf("used %d, the invoice after = %+v", used, inv)
	}
	if shares := w.sharesOf(t, big); len(shares) != 2 || shares[0].PaymentID != sooner.ID || shares[0].Amount != 2000 ||
		shares[1].PaymentID != later.ID || shares[1].Amount != 2000 {
		t.Errorf("shares = %+v", shares)
	}
	page, err = w.svc.Portal(t.Context(), c)
	if err != nil || page.Credit.Amount != 0 || len(page.Credit.On) != 0 || page.UseOn != nil {
		t.Errorf("with none left the page offers %+v on %+v, %v", page.Credit, page.UseOn, err)
	}
}

// The invoice credit is offered on is one of the customer's owed in the
// currency the credit is in that can still be paid something now: an
// invoice a bank payment clearing pays all of is passed over for the next,
// as are one in another currency and one paid. A customer with no credit is
// offered it on nothing, nor is one whose invoices can take none.
func TestTheInvoiceCreditIsOfferedOn(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.credited(t, c, 5000, "2026-12-01")
	clearing := w.invoice(t, c, "INV-2026-0410", 3000, "2026-12-10")
	dollars := w.invoice(t, c, "INV-2026-0411", 3000, "2026-12-11")
	paid := w.invoice(t, c, "INV-2026-0412", 3000, "2026-12-12")
	w.record(t, check(c, paid, 3000))
	next := w.invoice(t, c, "INV-2026-0413", 3000, "2026-12-20")
	for id, change := range map[uint64]map[string]any{
		clearing.ID: {"amount_clearing": 3000}, dollars.ID: {"currency": "EUR"},
	} {
		if err := w.db.Model(&models.Invoice{}).Where("id = ?", id).Updates(change).Error; err != nil {
			t.Fatal(err)
		}
	}
	if page, err := w.svc.Portal(t.Context(), c); err != nil || page.UseOn == nil || page.UseOn.ID != next.ID {
		t.Errorf("credit is offered on %+v, %v, want %s", page.UseOn, err, *next.Number)
	}
	if err := w.db.Model(&models.Invoice{}).Where("id = ?", next.ID).Update("amount_clearing", 3000).Error; err != nil {
		t.Fatal(err)
	}
	if page, err := w.svc.Portal(t.Context(), c); err != nil || page.Credit.Amount != 5000 || page.UseOn != nil {
		t.Errorf("with every invoice clearing, credit is offered on %+v, %v", page.UseOn, err)
	}

	none := w.customer(t, "Harbor Supply", "USD")
	w.invoice(t, none, "INV-2026-0414", 3000, "2026-12-10")
	if page, err := w.svc.Portal(t.Context(), none); err != nil || page.Credit.Amount != 0 || page.UseOn != nil {
		t.Errorf("with no credit, credit is offered on %+v, %v", page.UseOn, err)
	}
}

// Asked for no customers, as a list with nobody holding credit would ask,
// the invoices credit can be used on are none, and nothing is read for
// them: here a database that would fail the read.
func TestTheInvoiceCreditIsOfferedOnForNobody(t *testing.T) {
	for _, tt := range []struct {
		name string
		cs   []models.Customer
	}{
		{"none given", nil},
		{"an empty list", []models.Customer{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
			on, err := w.svc.UseOn(t.Context(), tt.cs)
			if err != nil || on == nil || len(on) != 0 {
				t.Fatalf("UseOn = %v, %v; want an empty map", on, err)
			}
		})
	}
}

// Credit is used only on an invoice of the customer's that is owed and can
// be paid something now, and only from credit they have in its currency:
// another customer's invoice, a void one and a number nobody has are not
// found alike, and the rest is refused in words that say why; none of it
// changes anything.
func TestUsingCreditRefuses(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.credited(t, c, 5000, "2026-12-01")
	paid := w.invoice(t, c, "INV-2026-0411", 3000, "2026-12-20")
	w.record(t, check(c, paid, 3000))
	void := w.invoice(t, c, "INV-2026-0412", 3000, "2026-12-20")
	clearing := w.invoice(t, c, "INV-2026-0413", 6000, "2026-12-20")
	dollars := w.invoice(t, c, "INV-2026-0414", 2000, "2026-12-20")
	for id, change := range map[uint64]map[string]any{
		void.ID: {"status": models.InvoiceVoid}, clearing.ID: {"amount_clearing": 6000}, dollars.ID: {"currency": "EUR"},
	} {
		if err := w.db.Model(&models.Invoice{}).Where("id = ?", id).Updates(change).Error; err != nil {
			t.Fatal(err)
		}
	}
	harbor := w.customer(t, "Harbor Supply", "USD")
	w.invoice(t, harbor, "INV-2026-0415", 2000, "2026-12-20")

	tests := []struct {
		name     string
		customer models.Customer
		number   string
		code     apierr.Code
		says     string
	}{
		{"no invoice", c, " ", apierr.CodeValidation, "Choose the invoice to use your credit on."},
		{"another customer's invoice", c, "INV-2026-0415", apierr.CodeNotFound, "There is no invoice INV-2026-0415."},
		{"a void invoice", c, "INV-2026-0412", apierr.CodeNotFound, "There is no invoice INV-2026-0412."},
		{"an invoice there is not", c, "INV-2026-9999", apierr.CodeNotFound, "There is no invoice INV-2026-9999."},
		{"a paid invoice", c, "INV-2026-0411", apierr.CodeConflict,
			"INV-2026-0411 is paid, so your credit stays for a later invoice."},
		{"an invoice in another currency", c, "INV-2026-0414", apierr.CodeConflict,
			"You have no account credit to use on INV-2026-0414."},
		{"a customer with no credit", harbor, "INV-2026-0415", apierr.CodeConflict,
			"You have no account credit to use on INV-2026-0415."},
		{"an invoice a bank payment clearing pays all of", c, "INV-2026-0413", apierr.CodeConflict,
			"A bank payment towards INV-2026-0413 is clearing, so nothing more can be paid of it now."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			_, _, err := w.svc.UseCredit(t.Context(), audit.Contact(tt.customer), tt.customer, tt.number)
			if e, _ := refusal(t, err); e.Code != tt.code || e.Message != tt.says {
				t.Errorf("refused %s %q", e.Code, e.Message)
			}
			if after := w.snapshot(t); after != before {
				t.Error("refused credit changed something")
			}
		})
	}
}

// Each statement reading the credit for the portal or using it there, failed
// in turn, is an error that says what was being done, never the customer's
// fault, and leaves everything as it was: credit is used whole or not at
// all.
func TestEveryStatementUsingCreditFailsChangesNothing(t *testing.T) {
	use := func(w *world) error {
		c := w.named(t, "copperline-logistics")
		_, _, err := w.svc.UseCredit(t.Context(), audit.Contact(c), c, "INV-2026-0410")
		return err
	}
	portal := func(w *world) error {
		_, err := w.svc.Portal(t.Context(), w.named(t, "copperline-logistics"))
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
		{"the page: the credit", q("payments", 1), portal, "find Copperline Logistics's account credit"},
		{"the page: the invoice to use it on", q("invoices", 0), portal, "find an invoice to use the credit on"},
		{"the invoice", q("invoices", 0), use, "find the invoice"},
		{"the credit", q("payments", 0), use, "find Copperline Logistics's account credit"},
		{"the share", testsupport.Fault{Op: testsupport.Create, Table: "payment_allocations"}, use,
			"record the credit PAY-2026-0001 applied"},
		{"spending it", testsupport.Fault{Op: testsupport.Update, Table: "payments"}, use,
			"spend the credit PAY-2026-0001 holds"},
		{"the day it was paid", testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"}, use,
			"find the day INV-2026-0410 was paid"},
		{"the invoice paid", testsupport.Fault{Op: testsupport.Update, Table: "invoices"}, use, "mark INV-2026-0410 paid"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, use, "record payments.credit_applied"},
		{"reading back the invoice", q("invoices", 1), use, "read back the invoice"},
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
