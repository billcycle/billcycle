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

package imports

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// csvPayments is a CSV file of payments of invoices the sample brings, in
// the columns a spreadsheet of payments often has.
const csvPayments = "Invoices,Customer,Amount,Received on,Method,Reference\n" +
	// All of what an invoice is owed, which pays it.
	"INV-2026-0010,,1142.30,2026-12-01,Check,Check 4471\n" +
	// Two invoices, the first with what goes to it, the rest to the other.
	"\"INV-2026-0009: 400.00; inv-2026-0017\",ap@copperline.example,1000.00,12/02/2026,Bank transfer,\n" +
	// More than the invoice is owed: the rest is account credit.
	"INV-2026-0013,,1700.00,2026-12-03,Card,\n" +
	// No invoice: all of it is account credit, by a way BillCycle has
	// no word for.
	",rosa@bluebirdbakery.example,50.00,2026-12-04,Voucher,V-12\n"

// payment is the payment BillCycle holds numbered number.
func (l *lab) payment(t *testing.T, number string) models.Payment {
	t.Helper()
	var p models.Payment
	if err := l.db.Where("number = ?", number).Take(&p).Error; err != nil {
		t.Fatalf("%s: %v", number, err)
	}
	return p
}

// sharesOf are what the payment with id paid each invoice, by the
// invoice's number.
func (l *lab) sharesOf(t *testing.T, id uint64) map[string]int64 {
	t.Helper()
	var rows []struct {
		Number string
		Amount int64
	}
	if err := l.db.Table("payment_allocations").Select("invoices.number, payment_allocations.amount").
		Joins("JOIN invoices ON invoices.id = payment_allocations.invoice_id").
		Where("payment_allocations.payment_id = ?", id).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, r := range rows {
		out[r.Number] = r.Amount
	}
	return out
}

func TestImportingPaymentsFromACSVFile(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	emails := l.rows(t, "emails")
	credited := func() int64 {
		var n int64
		if err := l.db.Model(&models.Invoice{}).Where("amount_credit <> 0").Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := credited()
	imp := l.csvImported(t, "payments", "payments.csv", csvPayments, Choices{})
	res := resultOf(t, imp)
	if len(res.Brought) != 1 || res.Brought[0] != (Brought{Kind: "payments", Count: 4}) {
		t.Fatalf("result %+v", res)
	}

	// Numbered from the count, in the order they came in.
	check := l.payment(t, "PAY-2026-0012")
	if check.Amount != 114230 || check.Method != models.MethodCheck || check.Reference != "Check 4471" ||
		check.ReceivedOn != "2026-12-01" || check.RecordedBy != "Alex Rivera" || check.Unapplied != 0 ||
		check.Status != models.PaymentSucceeded || check.Currency != "USD" || check.LeftOver != "" {
		t.Errorf("the check: %+v", check)
	}
	if got := l.sharesOf(t, check.ID); len(got) != 1 || got["INV-2026-0010"] != 114230 {
		t.Errorf("what the check paid: %v", got)
	}
	if inv := l.invoiceNumbered(t, "INV-2026-0010"); inv.Status != models.InvoicePaid || inv.AmountPaid != 114230 ||
		inv.PaidOn != "2026-12-01" || !inv.UpdatedAt.Equal(testNow) {
		t.Errorf("the invoice it paid: %+v", inv)
	}

	transfer := l.payment(t, "PAY-2026-0013")
	if transfer.Method != models.MethodTransfer || transfer.ReceivedOn != "2026-12-02" || transfer.Unapplied != 0 {
		t.Errorf("the transfer: %+v", transfer)
	}
	if got := l.sharesOf(t, transfer.ID); len(got) != 2 || got["INV-2026-0009"] != 40000 ||
		got["INV-2026-0017"] != 60000 {
		t.Errorf("what the transfer paid: %v", got)
	}
	for number, paid := range map[string]int64{"INV-2026-0009": 85000, "INV-2026-0017": 60000} {
		if inv := l.invoiceNumbered(t, number); inv.Status != models.InvoiceDue || inv.AmountPaid != paid ||
			inv.PaidOn != "" {
			t.Errorf("%s: %+v", number, inv)
		}
	}

	// What is left of a payment is its customer's account credit.
	card := l.payment(t, "PAY-2026-0014")
	if card.Method != models.MethodCard || card.Amount != 170000 || card.Unapplied != 9590 ||
		card.LeftOver != models.LeftCredit {
		t.Errorf("the card payment: %+v", card)
	}
	if inv := l.invoiceNumbered(t, "INV-2026-0013"); inv.Status != models.InvoicePaid || inv.AmountPaid != 160410 ||
		inv.PaidOn != "2026-12-03" {
		t.Errorf("the invoice it paid: %+v", inv)
	}
	voucher := l.payment(t, "PAY-2026-0015")
	if voucher.Method != models.MethodOther || voucher.Unapplied != 5000 || voucher.Reference != "V-12" ||
		voucher.CustomerID != l.customer(t, "rosa@bluebirdbakery.example").ID || len(l.sharesOf(t, voucher.ID)) != 0 {
		t.Errorf("the voucher: %+v", voucher)
	}

	for _, c := range []struct {
		code   string
		count  int
		values map[string]string
	}{
		{WarnPaymentsNumbered, 4, map[string]string{"first": "PAY-2026-0012", "last": "PAY-2026-0015"}},
		{WarnCreditLeft, 2, nil},
		{WarnOtherMethods, 1, nil},
		{WarnProviderPayments, 1, map[string]string{"card": "1"}},
		{WarnDates, 1, map[string]string{"example": "12/02/2026", "day": "2026-12-02", "first": "month"}},
	} {
		x := warningIn(res, c.code)
		if x == nil || x.Count != c.count {
			t.Errorf("%s: %+v", c.code, x)
			continue
		}
		for k, v := range c.values {
			if x.Values[k] != v {
				t.Errorf("%s: %+v", c.code, x)
			}
		}
	}
	if x := warningIn(res, WarnCreditLeft); x.Examples[0]["customer"] != "Harbor & Pine Dental" ||
		x.Examples[0]["amount"] != "9590" || x.Examples[1]["line"] != "5" {
		t.Errorf("the credit left: %+v", x.Examples)
	}
	if x := warningIn(res, WarnOtherMethods); x.Examples[0]["method"] != "Voucher" {
		t.Errorf("the other methods: %+v", x.Examples)
	}
	var count models.Counter
	if err := l.db.Where("kind = ?", models.CounterPayment).Take(&count).Error; err != nil || count.Next != 16 ||
		count.Issued != 15 {
		t.Errorf("the count: %+v, %v", count, err)
	}

	// Nothing goes out: no receipt, and nothing the morning after; and the
	// credit left is spent on no invoice.
	if n := l.rows(t, "emails"); n != emails {
		t.Errorf("%d emails, was %d", n, emails)
	}
	bills := invoices.New(l.db, l.rules, nil, invoices.Sending{}, invoices.Options{Now: func() time.Time {
		return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	}}, testsupport.Logger())
	if m, err := bills.MorningPass(context.Background()); err != nil || m != (invoices.Morning{}) {
		t.Errorf("the morning after, the pass did %+v (%v)", m, err)
	}
	if n := credited(); n != before {
		t.Errorf("%d invoices took account credit, were %d", n, before)
	}
}

// A CSV file's invoices the file said were paid wait on their payments,
// which a CSV file of them pays, on the day the last of it came in.
func TestPayingTheInvoicesACSVFileBrought(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	l.csvImported(t, "invoices", "invoices.csv", csvInvoices, Choices{})
	l.csvImported(t, "payments", "payments.csv", "Invoice number,Amount,Date paid\n"+
		"INV-2026-0102,1000.00,2026-11-20\nINV-2026-0102,88.95,2026-11-18\n", Choices{})
	if inv := l.invoiceNumbered(t, "INV-2026-0102"); inv.Status != models.InvoicePaid || inv.AmountPaid != inv.Total ||
		inv.PaidOn != "2026-11-20" {
		t.Errorf("the invoice: %+v", inv)
	}
}

func TestCSVPaymentsRefused(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	const columns = "Invoices,Customer,Amount,Received on,Method,Reference\n"
	for _, c := range []struct{ name, rows, want string }{
		{"an invoice BillCycle does not hold", "INV-9,,10,2026-12-01,,\n",
			`line 2: Invoices names INV-9, which is no invoice BillCycle holds: import the invoices first.`},
		{"a void invoice", "INV-2026-0015,,10,2026-12-01,,\n",
			`line 2: Invoices names INV-2026-0015, which is void: a void invoice is paid nothing.`},
		{"a paid invoice", "INV-2026-0014,,10,2026-12-01,,\n",
			`line 2: Invoices names INV-2026-0014, which is owed nothing.`},
		{"an invoice paid by an earlier row", "INV-2026-0016,,350,2026-12-01,,\nINV-2026-0016,,350,2026-12-02,,\n",
			`line 3: Invoices names INV-2026-0016, which is owed nothing.`},
		{"two customers' invoices", "INV-2026-0010; INV-2026-0013,,10,2026-12-01,,\n",
			`line 2: Invoices names INV-2026-0010, an invoice of Juniper Ridge Veterinary, and INV-2026-0013, one of ` +
				`Harbor & Pine Dental: a payment pays one customer's invoices.`},
		{"another customer", "INV-2026-0010,office@harborpine.example,10,2026-12-01,,\n",
			`line 2: Customer is office@harborpine.example, and INV-2026-0010 is an invoice of Juniper Ridge ` +
				`Veterinary: a payment pays its own customer's invoices.`},
		{"a customer BillCycle does not hold", ",nobody@nowhere.example,10,2026-12-01,,\n",
			`line 2: Customer is nobody@nowhere.example, which is no customer BillCycle holds, by their email or by ` +
				`their name: add them first.`},
		{"neither", ",,10,2026-12-01,,\n",
			`line 2: Invoices and Customer are empty, and each payment pays invoices, or a customer's account credit.`},
		{"no amount", "INV-2026-0010,,,2026-12-01,,\n",
			`line 2: Amount is empty, and each payment says how much came in.`},
		{"an amount of nothing", "INV-2026-0010,,0.00,2026-12-01,,\n", `line 2: Amount is 0.00: a payment is above 0.`},
		{"an amount below 0", "INV-2026-0010,,-5,2026-12-01,,\n", `line 2: Amount is "-5", which is below zero.`},
		{"no day", "INV-2026-0010,,10,,,\n", `line 2: Received on is empty, and each payment says the day it came in.`},
		{"a day that is none", "INV-2026-0010,,10,someday,,\n", `line 2: Received on is "someday", which is not`},
		{"a day to come", "INV-2026-0010,,10,2026-12-09,,\n",
			`line 2: Received on is 2026-12-09, a day that has not come yet.`},
		{"a share that is no amount", "INV-2026-0010: lots,,10,2026-12-01,,\n",
			`line 2: Invoices gives INV-2026-0010 "lots", which is not an amount.`},
		{"a share of nothing", "INV-2026-0010: 0,,10,2026-12-01,,\n",
			`line 2: Invoices gives INV-2026-0010 0: what goes to an invoice is above 0.`},
		// A payment that pays an invoice more than it is owed is refused
		// where the file says it does.
		{"a share above what it is owed", "INV-2026-0016: 400.00,,400.00,2026-12-01,,\n",
			`line 2: Invoices gives INV-2026-0016 400.00, and it is owed 350.00, so no more than that can go to it.`},
		{"shares above the amount", "INV-2026-0016: 300; INV-2026-0010: 300,,500,2026-12-01,,\n",
			`line 2: Invoices gives the invoices 600.00, more than the 500.00 that came in.`},
		{"nothing left for an invoice", "INV-2026-0016: 350; INV-2026-0010,,350,2026-12-01,,\n",
			`line 2: Invoices names INV-2026-0010, and nothing of the 350.00 that came in is left for it.`},
		{"an invoice named twice", "INV-2026-0010; inv-2026-0010,,10,2026-12-01,,\n",
			`line 2: Invoices names inv-2026-0010 twice.`},
		{"a reference too long", "INV-2026-0010,,10,2026-12-01,," + strings.Repeat("r", 201) + "\n",
			`line 2: Reference is 201 characters long, and 200 at most are kept.`},
		{"numbers by commas", "\"INV-2026-0016, INV-2026-0010\",,400,2026-12-01,,\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := l.workOutCSV(t, "payments", columns+c.rows, Choices{})
			got := said(w)
			if c.want == "" {
				if w.problems.Count() > 0 {
					t.Errorf("said:\n%s", got)
				}
				return
			}
			if w.problems.Count() != 1 || !strings.Contains(got, c.want) {
				t.Errorf("said:\n%s\nwant: %s", got, c.want)
			}
		})
	}
}

// A payment is in one currency: that of the invoices it pays, which keep
// the one they were sent in, and what is left of it is account credit
// only in the currency its customer is billed in.
func TestCSVPaymentsInAnotherCurrency(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	juniper := l.customer(t, "frontdesk@juniperridge.example")
	l.change(t, "customers", juniper.ID, "currency", "EUR")
	l.change(t, "invoices", l.invoiceNumbered(t, "INV-2026-0016").ID, "currency", "EUR")
	for _, c := range []struct{ name, row, want string }{
		{"two currencies", "INV-2026-0010; INV-2026-0016,10",
			`line 2: Invoices names INV-2026-0010, in USD, and INV-2026-0016, in EUR: a payment is in one currency.`},
		{"credit in a currency no longer billed", "INV-2026-0010,2000.00",
			`line 2: Juniper Ridge Veterinary is billed in EUR now, so what is left of a payment in USD cannot be ` +
				`kept as their account credit: give the invoices all of it.`},
		{"all of it to the invoice", "INV-2026-0010,1142.30", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := l.workOutCSV(t, "payments", "Invoices,Amount,Received on\n"+c.row+",2026-12-01\n", Choices{})
			got := said(w)
			if (c.want == "" && got != "") || !strings.Contains(got, c.want) {
				t.Errorf("said:\n%s\nwant: %s", got, c.want)
			}
		})
	}
}

// An invoice paid since the file was read stops the import as it is
// written, as it can no longer take what the file pays it.
func TestAnInvoicePaidBeforeTheFileIsWritten(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	w := l.workOutCSV(t, "payments", "Invoices,Amount,Received on\nINV-2026-0016,350.00,2026-12-01\n", Choices{})
	inv := l.invoiceNumbered(t, "INV-2026-0016")
	l.change(t, "invoices", inv.ID, "amount_paid", inv.Total)
	err := db.WithTx(context.Background(), l.db, 0, func(tx *gorm.DB) error {
		return w.writeChanges(context.Background(), tx)
	})
	if err != nil || !strings.Contains(said(w), "INV-2026-0016 is owed 0.00 now, less than the 350.00 the file pays "+
		"it, as it changed since the file was read: do the dry run again.") {
		t.Errorf("said %q, %v", said(w), err)
	}
	if got := l.invoiceNumbered(t, "INV-2026-0016"); got.AmountPaid != inv.Total {
		t.Errorf("the invoice: %+v", got)
	}
}

func TestReadingPaymentsFromACSVFileFails(t *testing.T) {
	data := "Invoices,Customer,Amount,Received on\nINV-2026-0010,,10,2026-12-01\n,Kestrel Law,10,2026-12-01\n"
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"the invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
		{"the invoices' customers", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"the customers named", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			w := l.csvWork(t, "payments", data, Choices{})
			testsupport.Fail(t, l.db, c.fault)
			if err := w.check(context.Background()); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestWritingCSVPaymentsFails(t *testing.T) {
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
		write func(w *work, tx *gorm.DB) error
	}{
		{"the numbers", testsupport.Fault{Op: testsupport.Query, Table: "counters"},
			func(w *work, tx *gorm.DB) error { return w.write(context.Background(), tx) }},
		{"the day it was paid", testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"},
			func(w *work, tx *gorm.DB) error { return w.writeChanges(context.Background(), tx) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			w := l.workOutCSV(t, "payments", "Invoices,Amount,Received on\nINV-2026-0016,350.00,2026-12-01\n",
				Choices{})
			testsupport.Fail(t, l.db, c.fault)
			err := db.WithTx(context.Background(), l.db, 0, func(tx *gorm.DB) error { return c.write(w, tx) })
			if !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
}
