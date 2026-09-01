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
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// csvInvoices is a CSV file of invoices to customers the sample brings, a
// line to a row, in the columns a spreadsheet of invoices often has.
const csvInvoices = "Number,Customer,Status,Issued on,Due on,Item,Quantity,Unit price,Amount,Taxable,Tax,Tax rate," +
	"Total\n" +
	// Due, and past due, to a customer named by their email.
	"INV-2026-0101, OFFICE@harborpine.example ,Sent,2026-11-02,2026-12-01,\"Managed IT, per seat\",18,65.00,,,,," +
	"1170.00\n" +
	// Paid, with nothing in BillCycle to pay it yet, to one named by name,
	// its own cells on each of its rows.
	"INV-2026-0102,Kestrel Law,Paid,11/05/2026,,Firewall appliance,1,890.00,890.00,yes,48.95,ME Sales tax 5.5%,1088.95\n" +
	"inv-2026-0102,kestrel law,paid,11/05/2026,,Setup and cabling,,,150.00,no,48.95,ME Sales tax 5.5%,1088.95\n" +
	// A draft, whose number goes.
	"DRAFT-7,ap@copperline.example,Draft,2026-12-01,,Website care,1,79.00,,,,,\n" +
	// Void, with a discount: its own cells on its first row alone.
	"INV-2026-0103,frontdesk@juniperridge.example,Void,2026-10-01,2026-10-31,On-site visit,2,95.00,190.00,,,,171.00\n" +
	"INV-2026-0103,,,,,Loyalty discount,,,-19.00,,,,\n" +
	// Paid, and of nothing.
	"INV-2026-0104,rosa@bluebirdbakery.example,Paid,2026-11-20,,Courtesy visit,1,0,,,,,\n"

// invoiceNumbered is the invoice BillCycle holds numbered number.
func (l *lab) invoiceNumbered(t *testing.T, number string) models.Invoice {
	t.Helper()
	var inv models.Invoice
	if err := l.db.Where("number = ?", number).Take(&inv).Error; err != nil {
		t.Fatalf("%s: %v", number, err)
	}
	return inv
}

// linesOf are the lines of the invoice with id, in order.
func (l *lab) linesOf(t *testing.T, id uint64) []models.InvoiceLine {
	t.Helper()
	var lines []models.InvoiceLine
	if err := l.db.Where("invoice_id = ?", id).Order("line_no").Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	return lines
}

func TestImportingInvoicesFromACSVFile(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	harbor, kestrel := l.customer(t, "office@harborpine.example"), l.customer(t, "billing@kestrellaw.example")
	before := l.rows(t, "invoices")
	imp := l.csvImported(t, "invoices", "invoices.csv", csvInvoices, Choices{})
	res := resultOf(t, imp)
	if len(res.Brought) != 1 || res.Brought[0] != (Brought{Kind: "invoices", Count: 5}) {
		t.Fatalf("result %+v", res)
	}
	if n := l.rows(t, "invoices"); n != before+5 {
		t.Fatalf("%d invoices, want %d", n, before+5)
	}

	due := l.invoiceNumbered(t, "INV-2026-0101")
	if due.CustomerID != harbor.ID || due.Status != models.InvoiceDue || due.IssuedOn != "2026-11-02" ||
		due.DueOn != "2026-12-01" || due.TermsDays != 29 || due.Total != 117000 || due.Subtotal != 117000 ||
		due.AmountPaid != 0 || due.SentAt == nil || !due.SentAt.Equal(time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)) ||
		due.SentAs == nil || due.Currency != "USD" || due.RemindersOff {
		t.Errorf("the due invoice: %+v", due)
	}
	if ls := l.linesOf(t, due.ID); len(ls) != 1 || ls[0].Kind != models.LineItem ||
		ls[0].Description != "Managed IT, per seat" || ls[0].Quantity != 18000 || ls[0].UnitPrice != 6500 ||
		ls[0].Amount != 117000 || ls[0].Taxable {
		t.Errorf("its lines: %+v", ls)
	}

	// The file says it is paid, and nothing BillCycle holds pays it yet:
	// it owes its total, with no reminder going out.
	paid := l.invoiceNumbered(t, "INV-2026-0102")
	if paid.CustomerID != kestrel.ID || paid.Status != models.InvoiceDue || paid.AmountPaid != 0 || paid.PaidOn != "" ||
		!paid.RemindersOff || paid.IssuedOn != "2026-11-05" || paid.TermsDays != kestrel.TermsDays ||
		paid.Subtotal != 104000 || paid.TaxTotal != 4895 || paid.Total != 108895 {
		t.Errorf("the paid invoice: %+v", paid)
	}
	if ls := l.linesOf(t, paid.ID); len(ls) != 2 || !ls[0].Taxable || ls[1].Taxable || ls[1].Quantity != 1000 ||
		ls[1].UnitPrice != 15000 {
		t.Errorf("its lines: %+v", ls)
	}
	var taxes []models.InvoiceTax
	if err := l.db.Where("invoice_id = ?", paid.ID).Find(&taxes).Error; err != nil || len(taxes) != 1 ||
		taxes[0].Name != "ME Sales tax" || taxes[0].Rate != 5500 || taxes[0].Base != 89000 || taxes[0].Amount != 4895 {
		t.Errorf("its taxes: %+v, %v", taxes, err)
	}

	var draft models.Invoice
	if err := l.db.Where("number IS NULL AND issued_on = ? AND customer_id = ?", "2026-12-01",
		l.customer(t, "ap@copperline.example").ID).Take(&draft).Error; err != nil || draft.Status != models.InvoiceDraft ||
		draft.SentAt != nil || draft.DueOn != "2026-12-31" || draft.Total != 7900 {
		t.Errorf("the draft: %+v, %v", draft, err)
	}

	void := l.invoiceNumbered(t, "INV-2026-0103")
	if void.Status != models.InvoiceVoid || void.VoidedBy != "Alex Rivera" || void.VoidReason != voidReason ||
		void.VoidedAt == nil || !void.VoidedAt.Equal(testNow) || void.Total != 17100 {
		t.Errorf("the void invoice: %+v", void)
	}
	if ls := l.linesOf(t, void.ID); len(ls) != 2 || ls[1].Kind != models.LineDiscount ||
		ls[1].DiscountAmount != 1900 || ls[1].Amount != -1900 || ls[1].Description != "Loyalty discount" {
		t.Errorf("its lines: %+v", ls)
	}

	if nothing := l.invoiceNumbered(t, "INV-2026-0104"); nothing.Status != models.InvoicePaid ||
		nothing.PaidOn != "2026-11-20" || nothing.Total != 0 {
		t.Errorf("the invoice of nothing: %+v", nothing)
	}

	for _, c := range []struct {
		code  string
		count int
		value string
	}{
		{WarnAwaitingPayments, 1, "INV-2026-0102"},
		{WarnDraftNumbers, 1, "DRAFT-7"},
		{WarnDates, 1, ""},
		{WarnNextNumber, 4, ""},
	} {
		x := warningIn(res, c.code)
		if x == nil || x.Count != c.count || (c.value != "" && x.Examples[0]["number"] != c.value) {
			t.Errorf("%s: %+v", c.code, x)
		}
	}
	if x := warningIn(res, WarnNextNumber); x.Values["last"] != "INV-2026-0104" || x.Values["next"] != "INV-2026-0105" {
		t.Errorf("the next number: %+v", x)
	}
}

// Importing invoices sets nothing off: no email goes out for them, past
// due or not, nor the morning after; none waits on autopay, even for a
// customer on it; no late fee is added; and account credit is spent on
// none of them.
func TestACSVFileOfInvoicesSetsNothingOff(t *testing.T) {
	l := newLab(t)
	l.rules.v.LateFees.AddFees = true
	l.importedFrom(t, Sample())
	harbor := l.customer(t, "office@harborpine.example")
	l.change(t, "customers", harbor.ID, "autopay", models.AutopayOn)
	emails := l.rows(t, "emails")
	l.csvImported(t, "invoices", "invoices.csv", csvInvoices, Choices{})
	// INV-2026-0101, due Dec 1, had its reminder of seven days after on
	// the import's own day, which the morning after does not catch up,
	// and its first late fee would have been due Dec 15.
	for _, at := range []time.Time{
		time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC),
	} {
		bills := invoices.New(l.db, l.rules, nil, invoices.Sending{}, invoices.Options{Now: func() time.Time { return at }},
			testsupport.Logger())
		if m, err := bills.MorningPass(context.Background()); err != nil || m != (invoices.Morning{}) {
			t.Errorf("on %s the pass did %+v (%v)", at, m, err)
		}
	}
	if n := l.rows(t, "emails"); n != emails {
		t.Errorf("%d emails, was %d", n, emails)
	}
	var waiting int64
	if err := l.db.Model(&models.Invoice{}).Where("number LIKE ? AND (autopay_state <> ? OR amount_credit <> 0)",
		"INV-2026-01%", "").Count(&waiting).Error; err != nil || waiting != 0 {
		t.Errorf("%d imported invoices wait on autopay or spent credit (%v)", waiting, err)
	}
	if n := l.rows(t, "late_fees"); n != 0 {
		t.Errorf("%d late fees", n)
	}
}

func TestCSVInvoicesRefused(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	const columns = "Number,Customer,Status,Issued on,Due on,Item,Quantity,Unit price,Amount,Taxable,Tax,Tax rate,Total\n"
	var many strings.Builder
	for range maxLines + 1 {
		many.WriteString("INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,,,,\n")
	}
	for _, c := range []struct{ name, rows, want string }{
		{"no number", ",office@harborpine.example,,2026-11-02,,Hour,1,10,,,,,\n",
			`line 2: Number is empty, and each row is a line of the invoice its number names.`},
		{"a number BillCycle holds", "inv-2026-0001,office@harborpine.example,,2026-11-02,,Hour,1,10,,,,,\n",
			`line 2: Number is inv-2026-0001, and an invoice BillCycle holds has that number already: ` +
				`each invoice's number is its own.`},
		{"no customer", "INV-9,,,2026-11-02,,Hour,1,10,,,,,\n",
			`line 2: Customer is empty, and each invoice bills a customer.`},
		{"a customer BillCycle does not hold", "INV-9,Nobody Inc,,2026-11-02,,Hour,1,10,,,,,\n",
			`line 2: Customer is Nobody Inc, which is no customer BillCycle holds, by their email or by their name: ` +
				`add them first.`},
		{"a status", "INV-9,office@harborpine.example,pending payment,2026-11-02,,Hour,1,10,,,,,\n",
			`line 2: Status is "pending payment", which is not a status BillCycle knows: write Draft, Due, Paid or Void.`},
		{"no day", "INV-9,office@harborpine.example,,,,Hour,1,10,,,,,\n",
			`line 2: Issued on is empty, and each invoice says the day it was issued.`},
		{"a day that is none", "INV-9,office@harborpine.example,,2026-13-02,,Hour,1,10,,,,,\n",
			`line 2: Issued on is "2026-13-02", which is not a date`},
		{"due before it was issued", "INV-9,office@harborpine.example,,2026-11-02,2026-11-01,Hour,1,10,,,,,\n",
			`line 2: Due on is 2026-11-01, before the invoice was issued.`},
		{"due a year after", "INV-9,office@harborpine.example,,2026-11-02,2028-01-01,Hour,1,10,,,,,\n",
			`line 2: Due on is 2028-01-01, and terms are from 0 days to 365.`},
		{"a due day that is none", "INV-9,office@harborpine.example,,2026-11-02,soon,Hour,1,10,,,,,\n",
			`line 2: Due on is "soon", which is not a date`},
		{"cells that disagree", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,,,,\n" +
			"INV-9,ap@copperline.example,,,,Hour,1,10,,,,,\n",
			`line 3: Customer is ap@copperline.example, and line 2, of the same invoice, gives ` +
				`office@harborpine.example: an invoice has one.`},
		{"no price or amount", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,,,,,,\n",
			`line 2: Unit price and Amount are empty, and each line has a price or an amount.`},
		{"a price below 0 that adds", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,-10,10,,,,\n",
			`line 2: Unit price is -10, below 0, and Amount is 10: a line that takes money off comes to less than 0.`},
		{"a quantity", "INV-9,office@harborpine.example,,2026-11-02,,Hour,lots,10,,,,,\n",
			`line 2: Quantity is "lots", which is not a quantity.`},
		{"an amount", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,,ten,,,,\n",
			`line 2: Amount is "ten", which is not an amount.`},
		{"a price", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,ten,,,,,\n",
			`line 2: Unit price is "ten", which is not an amount.`},
		{"yes or no", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,maybe,,,\n",
			`line 2: Taxable is "maybe", which is not yes or no.`},
		{"an item too long", "INV-9,office@harborpine.example,,2026-11-02,," + strings.Repeat("h", 256) + ",1,10,,,,,\n",
			`line 2: Item is 256 characters long, and 255 at most are kept.`},
		{"a total that does not add up", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,,,,12.00\n",
			`line 2: its subtotal and tax come to 10.00, not its total of 12.00.`},
		{"a tax below 0", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,,-1,,\n",
			`line 2: Tax is "-1", which is below zero.`},
		{"a total below 0", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,,,,-1\n",
			`line 2: Total is "-1", which is below zero.`},
		{"tax on nothing taxable", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,no,0.50,,10.50\n",
			`line 2: Tax is 0.50, and no line of the invoice is taxable.`},
		{"a rate that is none", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,,0.50,ME 150%,10.50\n",
			`line 2: Tax rate is ME 150%, and a rate is from 0% to 100%, with three decimal places at most.`},
		{"too many lines", many.String(), `line 2: the invoice has 201 lines, and an invoice has 200 at most.`},
		{"a title too long", "Number,Customer,Issued on,Title,Amount\n" +
			"INV-9,office@harborpine.example,2026-11-02," + strings.Repeat("t", 256) + ",10\n",
			`line 2: Title is 256 characters long, and 255 at most are kept.`},
		{"a note too long", "Number,Customer,Issued on,Note,Amount\n" +
			"INV-9,office@harborpine.example,2026-11-02," + strings.Repeat("n", 1001) + ",10\n",
			`line 2: Note is 1001 characters long, and 1000 at most are kept.`},
		{"terms that are none", "Number,Customer,Issued on,Payment terms,Amount\n" +
			"INV-9,office@harborpine.example,2026-11-02,soon,10\n",
			`line 2: Payment terms is "soon", which is not payment terms`},
		{"a row that is fine", "INV-9,office@harborpine.example,,2026-11-02,,Hour,1,10,,,,,\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			// A case that starts with its own row of column names has
			// them in place of the columns above.
			data := columns + c.rows
			if strings.HasPrefix(c.rows, "Number,") {
				data = c.rows
			}
			w := l.workOutCSV(t, "invoices", data, Choices{})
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

func TestReadingAnInvoicesTermsAndTax(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	terms := func(w *work) string {
		f := w.file.Invoices[0]
		return fmt.Sprintf("%s %d", f.DueOn, f.TermsDays)
	}
	rate := func(w *work) string { return fmt.Sprint(w.rates[w.file.Invoices[0].Taxes[0].TaxRate]) }
	description := func(w *work) string { return w.file.Invoices[0].Lines[0].Description }
	for _, c := range []struct {
		name, columns, row string
		read               func(w *work) string
		want               string
	}{
		{"terms give the day it is due", "Number,Customer,Issued on,Payment terms,Amount",
			"INV-9,office@harborpine.example,2026-11-02,Net 15,10", terms, "2026-11-17 15"},
		{"the day it is due gives its terms", "Number,Customer,Issued on,Due on,Amount",
			"INV-9,office@harborpine.example,2026-11-02,2026-11-12,10", terms, "2026-11-12 10"},
		{"a rate with no name", "Number,Customer,Issued on,Amount,Tax,Tax rate",
			"INV-9,office@harborpine.example,2026-11-02,10,0.50,5%", rate, "{Tax 5000}"},
		{"a rate named alone", "Number,Customer,Issued on,Amount,Tax,Tax rate",
			"INV-9,office@harborpine.example,2026-11-02,10,0.50,VAT", rate, "{VAT 5000}"},
		{"prices that include the tax", "Number,Customer,Issued on,Amount,Tax,Total",
			"INV-9,office@harborpine.example,2026-11-02,10.50,0.50,10.50",
			func(w *work) string {
				f := w.file.Invoices[0]
				return fmt.Sprintf("%s %s %s %s", f.Subtotal, f.Tax, f.Total, f.Taxes[0].Base)
			}, "10.00 0.50 10.50 10.00"},
		{"an amount gives the price", "Number,Customer,Issued on,Quantity,Amount",
			"INV-9,office@harborpine.example,2026-11-02,3,10.00",
			func(w *work) string {
				l := w.file.Invoices[0].Lines[0]
				return fmt.Sprintf("%s %s", l.UnitPrice, l.Amount)
			}, "3.33 10.00"},
		{"a discount by its price", "Number,Customer,Issued on,Item,Quantity,Unit price\n" +
			"INV-9,office@harborpine.example,2026-11-02,Hour,,10.00",
			"INV-9,,,Discount,1.5,-1.67",
			func(w *work) string {
				d := w.file.Invoices[0].Lines[1]
				return fmt.Sprintf("%s %s %s", d.Kind, d.DiscountAmount, d.Amount)
			}, "discount 2.51 -2.51"},
		{"a line named by its invoice's title", "Number,Customer,Issued on,Title,Amount",
			"INV-9,office@harborpine.example,2026-11-02,November's work,10", description, "November's work"},
		{"a line named by its invoice's number", "Number,Customer,Issued on,Amount",
			"INV-9,office@harborpine.example,2026-11-02,10", description, "Invoice INV-9"},
		{"an invoice issued after now, sent now", "Number,Customer,Issued on,Amount",
			"INV-9,office@harborpine.example,2026-12-09,10",
			func(w *work) string { return w.file.Invoices[0].SentAt }, "2026-12-08T20:00:00Z"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := l.workOutCSV(t, "invoices", c.columns+"\n"+c.row+"\n", Choices{})
			if w.problems.Count() > 0 {
				t.Fatal(said(w))
			}
			if got := c.read(w); got != c.want {
				t.Errorf("read %q, want %q", got, c.want)
			}
		})
	}
}

func TestReadingInvoicesFromACSVFileFails(t *testing.T) {
	data := "Number,Customer,Issued on,Amount\nINV-9,office@harborpine.example,2026-11-02,10\n" +
		"INV-10,Kestrel Law,2026-11-02,10\n"
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"the numbers", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
		{"the customers by email", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"the customers by name", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			w := l.csvWork(t, "invoices", data, Choices{})
			testsupport.Fail(t, l.db, c.fault)
			if err := w.check(context.Background()); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
}
