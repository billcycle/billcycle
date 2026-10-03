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
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/testsupport"
)

// account is Kestrel Law with three invoices sent: one issued in October,
// one in November without a title, and the redesign today; and a fourth
// sent and voided, and a draft, neither of which is on the account.
func (w *world) account(t *testing.T) *models.Customer {
	t.Helper()
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	october := redesign(c)
	october.IssuedOn, october.Title = "2026-10-20", "Brand refresh"
	w.send(t, w.make(t, october), "billing@kestrel.example")
	november := redesign(c)
	november.IssuedOn, november.Title = "2026-11-12", ""
	w.send(t, w.make(t, november), "billing@kestrel.example")
	w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	voided := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	if _, err := w.svc.Void(t.Context(), sam, *voided.Invoice.Number, "Billed twice.", *voided.Invoice.Number); err != nil {
		t.Fatal(err)
	}
	w.make(t, redesign(c))
	return c
}

func TestStatement(t *testing.T) {
	w := newWorld(t)
	c := w.account(t)
	w.rules.v.Invoicing.PaperSize, w.rules.v.Invoicing.Stamps = "a4", true
	drawn := w.drawing()

	// From the start of last month: October's invoice is the opening
	// balance, and November's and today's are its lines, November's said by
	// its first line, as it has no title.
	f, err := w.svc.Statement(t.Context(), c.Slug, "")
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Statement-KL-2026-12.pdf" || !bytes.HasPrefix(f.Data, []byte("%PDF-")) {
		t.Errorf("the statement is %q", f.Name)
	}
	st := drawn.statements[0]
	if st.Today != today || st.From != "2026-11-01" || st.Opening == 0 || len(st.Lines) != 2 || len(st.Open) != 3 ||
		st.Lines[0].Day != "2026-11-12" || st.Lines[0].Title != "Design, one day" || st.Lines[1].Title != "Website redesign" ||
		st.Customer.Name != "Kestrel Law" || st.Customer.Contact != "Dr. Nora Fields" || st.Business.Name != "Fjord Works" ||
		st.Language != c.Language || st.Currency != c.Currency || st.Open[0].Owed != st.Opening {
		t.Errorf("drew %+v", st)
	}
	if opt := drawn.opts[0]; !reflect.DeepEqual(opt, documents.Options{Paper: "a4", Stamps: true}) {
		t.Errorf("drew it with %+v", opt)
	}

	// From a day given: everything before it is the opening balance.
	if _, err := w.svc.Statement(t.Context(), c.Slug, today); err != nil {
		t.Fatal(err)
	}
	if st := drawn.statements[1]; st.From != today || len(st.Lines) != 1 || st.Opening != st.Open[0].Owed+st.Open[1].Owed {
		t.Errorf("from today, drew %+v", st)
	}

	for _, c := range []struct{ slug, from string }{{c.Slug, "soon"}, {c.Slug, "2026-12-09"}} {
		if _, err := w.svc.Statement(t.Context(), c.slug, c.from); !coded(err, apierr.CodeValidation) {
			t.Errorf("from %q: Statement = %v", c.from, err)
		}
	}
	if _, err := w.svc.Statement(t.Context(), "nobody", ""); !coded(err, apierr.CodeNotFound) {
		t.Errorf("Statement of nobody = %v", err)
	}
	drawn.err = errors.New("no ink")
	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); !errors.Is(err, drawn.err) {
		t.Errorf("Statement = %v, want the drawing's failure", err)
	}
}

// January's statement starts at the beginning of December, last year's.
func TestAStatementInJanuary(t *testing.T) {
	w := newWorld(t)
	c := w.account(t)
	drawn := w.drawing()
	w.clock = now.AddDate(0, 1, 0)
	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
		t.Fatal(err)
	}
	if st := drawn.statements[0]; st.From != "2026-12-01" || len(st.Lines) != 1 {
		t.Errorf("in January, drew %+v", st)
	}
}

// Each statement a statement reads, failed, is an error that says what was
// being read.
func TestAStatementTheDatabaseFails(t *testing.T) {
	for _, c := range []struct {
		fault testsupport.Fault
		says  string
	}{
		{testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the customer"},
		{testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "read the customer's invoices"},
		{testsupport.Fault{Op: testsupport.Query, Table: "invoice_lines"}, "read the invoice's lines"},
		{testsupport.Fault{Op: testsupport.Query, Table: "payments"}, "read the customer's payments"},
		{testsupport.Fault{Op: testsupport.Row, Table: "refunds"}, "read the customer's refunds"},
	} {
		t.Run(c.says, func(t *testing.T) {
			w := newWorld(t)
			customer := w.account(t)
			testsupport.Fail(t, w.db, c.fault)
			if _, err := w.svc.Statement(t.Context(), customer.Slug, ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), c.says) {
				t.Errorf("Statement = %v, want the failure, saying %q", err, c.says)
			}
		})
	}
}

// A payment's lost dispute whose money came back, once the bank decided for
// the business after all, is on the statement twice, each on its own day:
// the refund the loss made, which raised the balance, on the day the money
// went back, and the money coming back, which lowered it again, on the day
// it came back, each but for the card fee. A statement that starts after the
// loss counts it in the opening balance and shows the money coming back; one
// that starts after both counts both there; and whichever it is, it ends at
// the balance the customer would owe had the money never gone.
func TestAStatementWithALostDisputeReversed(t *testing.T) {
	tests := []struct {
		name, from string
		lines      []documents.StatementLine
	}{
		{"both in the period", "", []documents.StatementLine{
			{Day: "2026-11-20", Number: "PAY-2026-0001", Amount: 8700, Refund: true},
			{Day: "2026-12-03", Number: "PAY-2026-0001", Amount: -8700, Reversed: true},
		}},
		{"the loss before it", "2026-11-25", []documents.StatementLine{
			{Day: "2026-12-03", Number: "PAY-2026-0001", Amount: -8700, Reversed: true},
		}},
		{"both before it", "2026-12-05", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.account(t)
			drawn := w.drawing()
			var sent []models.Invoice
			if err := w.db.Where("customer_id = ? AND status = ?", c.ID, models.InvoiceDue).Order("id").
				Find(&sent).Error; err != nil {
				t.Fatal(err)
			}
			paid := w.pay(t, c, "2026-10-25", share(*sent[0].Number, 9000))
			if _, err := w.svc.Statement(t.Context(), c.Slug, tt.from); err != nil {
				t.Fatal(err)
			}
			before := drawn.statements[0]
			at := w.clock
			if err := w.db.Create(&models.Refund{
				PaymentID: paid.Payment.ID, Amount: 9000, Fee: 300, Reason: models.RefundDisputeLost,
				ProviderRefund: "du_1", RefundedOn: "2026-11-20", RefundedBy: "Stripe", CreatedAt: at,
				ReversedOn: "2026-12-03", ReversedAt: &at,
			}).Error; err != nil {
				t.Fatal(err)
			}

			if _, err := w.svc.Statement(t.Context(), c.Slug, tt.from); err != nil {
				t.Fatal(err)
			}
			st := drawn.statements[1]
			var got []documents.StatementLine
			for _, l := range st.Lines {
				if l.Refund || l.Reversed {
					got = append(got, l)
				}
			}
			if !reflect.DeepEqual(got, tt.lines) {
				t.Errorf("the dispute's lines are %+v,\nwant %+v", got, tt.lines)
			}
			closing := func(s documents.Statement) int64 {
				out := s.Opening
				for _, l := range s.Lines {
					out += l.Amount
				}
				return out
			}
			if want := before.Opening + 8700*int64(len(tt.lines)%2); st.Opening != want ||
				closing(st) != closing(before) {
				t.Errorf("opening %d and closing %d; want %d and %d", st.Opening, closing(st), want, closing(before))
			}
		})
	}
}
