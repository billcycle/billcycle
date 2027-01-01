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
	"slices"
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

// A statement says what paid each payment, as its receipt names it, and
// whether autopay charged it; which open invoices autopay is to charge; and,
// while the customer's autopay is on with a method and charges a
// subscription of theirs that has not ended, the method and how many it
// charges. Autopay off, waiting for a method, charging no subscription, or
// only one ended, or its method gone or left out by Settings, pays none of
// the account; and while it charges the customer nothing, neither is the
// invoice it waited to charge said to be one it charges.
func TestAStatementOfACustomerOnAutopay(t *testing.T) {
	type arrange func(t *testing.T, w *world, c *models.Customer, m *models.PaymentMethod)
	charging := func(status string, charges bool) arrange {
		return func(t *testing.T, w *world, c *models.Customer, _ *models.PaymentMethod) {
			if err := w.db.Create(&models.Subscription{
				CustomerID: c.ID, Name: "Website care", Status: status, Currency: c.Currency, EveryCount: 1,
				EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: "2027-01-01", TermsDays: 30, SendItself: true,
				ChargeItself: charges, Amount: 90000, Monthly: 90000, CreatedBy: "Sam Ortiz", CreatedAt: w.clock,
				UpdatedAt: w.clock,
			}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	both := func(a, b arrange) arrange {
		return func(t *testing.T, w *world, c *models.Customer, m *models.PaymentMethod) {
			a(t, w, c, m)
			b(t, w, c, m)
		}
	}
	bank := func(charges bool) arrange {
		return func(t *testing.T, w *world, _ *models.Customer, m *models.PaymentMethod) {
			w.rules.v.Autopay.BankAccounts = charges
			if err := w.db.Model(m).Update("kind", models.MethodBankAccount).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	tests := []struct {
		name    string
		arrange arrange
		autopay string
		want    int
		// charges is whether autopay is to charge the invoice it waits for.
		charges bool
	}{
		{"a subscription autopay charges", charging(models.SubscriptionActive, true), models.AutopayOn, 1, true},
		{"two, one paused", both(charging(models.SubscriptionActive, true), charging(models.SubscriptionPaused, true)),
			models.AutopayOn, 2, true},
		{"a bank account", both(charging(models.SubscriptionActive, true), bank(true)), models.AutopayOn, 1, true},
		{"a bank account Settings leaves out", both(charging(models.SubscriptionActive, true), bank(false)),
			models.AutopayOn, 0, false},
		{"autopay off", charging(models.SubscriptionActive, true), models.AutopayOff, 0, false},
		{"autopay waiting for a method", charging(models.SubscriptionActive, true), models.AutopayPaused, 0, false},
		{"a subscription autopay does not charge", charging(models.SubscriptionActive, false), models.AutopayOn, 0, true},
		{"a subscription ended", charging(models.SubscriptionEnded, true), models.AutopayOn, 0, true},
		{"the method gone", both(charging(models.SubscriptionActive, true),
			func(t *testing.T, w *world, _ *models.Customer, m *models.PaymentMethod) {
				if err := w.db.Delete(m).Error; err != nil {
					t.Fatal(err)
				}
			}), models.AutopayOn, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.account(t)
			drawn := w.drawing()
			m := models.PaymentMethod{
				CustomerID: c.ID, Provider: "stripe", ProviderMethod: "pm_kestrel", ProviderCustomer: "cus_kestrel",
				Kind: models.MethodCard, CardBrand: "visa", Last4: "4242", ExpMonth: 8, ExpYear: 2028, SavedBy: "Nora",
				CreatedAt: w.clock,
			}
			if err := w.db.Create(&m).Error; err != nil {
				t.Fatal(err)
			}
			if err := w.db.Model(c).Updates(map[string]any{"autopay": tt.autopay, "autopay_method_id": m.ID}).
				Error; err != nil {
				t.Fatal(err)
			}
			tt.arrange(t, w, c, &m)
			var sent []models.Invoice
			if err := w.db.Where("customer_id = ? AND status = ?", c.ID, models.InvoiceDue).Order("id").
				Find(&sent).Error; err != nil {
				t.Fatal(err)
			}
			paid := w.pay(t, c, today, share(*sent[0].Number, 9000))
			if err := w.db.Model(&paid.Payment).Updates(map[string]any{
				"method": models.MethodCard, "reference": "", "card_brand": "visa", "last4": "4242", "autopay": true,
			}).Error; err != nil {
				t.Fatal(err)
			}
			if err := w.db.Model(&sent[1]).Updates(map[string]any{
				"autopay_state": models.AutopayWaiting, "autopay_on": "2026-12-20",
			}).Error; err != nil {
				t.Fatal(err)
			}

			if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
				t.Fatal(err)
			}
			st := drawn.statements[0]
			switch a := st.Autopay; {
			case tt.want == 0 && a != nil:
				t.Errorf("autopay pays %+v", *a)
			case tt.want > 0 && (a == nil || a.Subscriptions != tt.want || a.Method.ID != m.ID || a.Method.Last4 != "4242"):
				t.Errorf("autopay pays %+v, want %d subscriptions with %d", a, tt.want, m.ID)
			}
			var lines []documents.StatementLine
			for _, l := range st.Lines {
				if l.Payment {
					lines = append(lines, l)
				}
			}
			if len(lines) != 1 || lines[0].Method != models.MethodCard || lines[0].CardBrand != "visa" ||
				lines[0].Last4 != "4242" || !lines[0].Autopay {
				t.Errorf("the payments are %+v", lines)
			}
			var charged, want []string
			for _, o := range st.Open {
				if o.Autopay {
					charged = append(charged, o.Number)
				}
			}
			if tt.charges {
				want = append(want, *sent[1].Number)
			}
			if !slices.Equal(charged, want) {
				t.Errorf("autopay is to charge %q, want %q", charged, want)
			}
		})
	}
}

// Each statement reading what autopay pays, failed, is an error that says
// what was being read.
func TestAStatementOfAutopayTheDatabaseFails(t *testing.T) {
	for _, c := range []struct {
		fault testsupport.Fault
		says  string
	}{
		{testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, "count the subscriptions autopay charges"},
		{testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, "find the method autopay charges"},
	} {
		t.Run(c.says, func(t *testing.T) {
			w := newWorld(t)
			customer := w.account(t)
			w.onAutopay(t, customer)
			testsupport.Fail(t, w.db, c.fault)
			if _, err := w.svc.Statement(t.Context(), customer.Slug, ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), c.says) {
				t.Errorf("Statement = %v, want the failure, saying %q", err, c.says)
			}
		})
	}
}
