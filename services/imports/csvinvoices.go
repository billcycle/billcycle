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
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/utils"
)

// What the dry run of a CSV file of invoices says.
const (
	// WarnAwaitingPayments are the invoices a CSV file says are paid, or
	// partly paid, which come across due, owing their totals, as nothing
	// BillCycle holds pays them yet, and with no reminder going out for
	// them: a CSV file of their payments, imported next, pays them. Each
	// example is an invoice's number.
	WarnAwaitingPayments = "awaiting_payments"
	// WarnDraftNumbers are the drafts a CSV file gives numbers, which come
	// across without them, as a draft has none until it is sent. Each
	// example is a number the file gave.
	WarnDraftNumbers = "draft_numbers"
	// WarnLinesNamed are the lines with nothing in the column that says
	// what each is for, which say their invoice's title, or its number,
	// instead.
	WarnLinesNamed = "lines_named"
)

// voidReason is why an invoice a CSV file says is void was voided, as far
// as BillCycle can say.
const voidReason = "Void in the file it was imported from."

// invoiceStatuses are the words a CSV file gives an invoice's status in,
// by the status BillCycle keeps: a paid invoice and a partly paid one are
// due until their payments come (WarnAwaitingPayments).
var invoiceStatuses = map[string][]string{
	models.InvoiceDraft: {"draft"},
	models.InvoiceDue:   {"due", "sent", "open", "unpaid", "outstanding", "overdue", "past due", "issued", "viewed"},
	models.InvoicePaid: {"paid", "paid in full", "closed", "partly paid", "partially paid", "part paid", "partial",
		"part-paid"},
	models.InvoiceVoid: {"void", "voided", "cancelled", "canceled"},
}

// heads are the cells of an invoice's own, which its first row gives or
// each of its rows repeats, apart from those of its lines.
var heads = []string{"customer", "status", "issued_on", "due_on", "terms", "title", "note", "tax", "tax_rate", "total"}

// taxRate is a tax rate as a CSV file names one: its name, if any, then
// its rate in percent, as Sales tax 5.5% or 5.5%.
var taxRate = regexp.MustCompile(`^(.*?)\s*(\d+(?:[.,]\d+)?)\s*%?$`)

// csvInvoice is an invoice a CSV file gives: its number as the file writes
// it, and its rows, a line to each.
type csvInvoice struct {
	number string
	rows   []*row
}

// head is where an invoice's own cells are read: each from the first of
// its rows that gives it, or from its first row.
type head struct {
	first *row
	by    map[string]*row
}

// of is the row the invoice's cell at key is read from.
func (h head) of(key string) *row {
	if r, ok := h.by[key]; ok {
		return r
	}
	return h.first
}

// readInvoices reads a CSV file of invoices, a line to a row, the rows of
// each invoice told apart by its number, case aside, and each billing a
// customer BillCycle holds, named by their email or their name. An
// invoice's own cells are on its first row, or on every row alike. Every
// invoice goes into the file the import works out as an import file's
// would, to be checked as one is: its sums, its status, its customer's
// currency. A number an invoice BillCycle holds has stops the import: an
// invoice is never updated.
func (w *work) readInvoices(ctx context.Context) error {
	var invs []*csvInvoice
	byNumber := map[string]*csvInvoice{}
	for _, r := range w.rowsOf() {
		c := r.cells["number"]
		if c.value == "" {
			r.bad("%s is empty, and each row is a line of the invoice its number names.", c.column)
			continue
		}
		key := strings.ToLower(oneLine(c.value))
		inv := byNumber[key]
		if inv == nil {
			inv = &csvInvoice{number: oneLine(c.value)}
			byNumber[key] = inv
			invs = append(invs, inv)
		}
		inv.rows = append(inv.rows, r)
	}
	taken, err := w.numbersTaken(ctx, slices.Sorted(maps.Keys(byNumber)))
	if err != nil {
		return err
	}
	heads := make([]head, len(invs))
	for i, inv := range invs {
		heads[i] = headOf(inv)
	}
	typed := make([]string, len(heads))
	for i, h := range heads {
		typed[i] = h.of("customer").cells["customer"].value
	}
	billed, err := w.billed(ctx, typed)
	if err != nil {
		return err
	}
	for i, inv := range invs {
		if taken[strings.ToLower(inv.number)] {
			r := inv.rows[0]
			r.bad("%s is %s, and an invoice BillCycle holds has that number already: each invoice's number is its own.",
				r.cells["number"].column, inv.number)
			continue
		}
		if f := w.csvInvoice(inv, heads[i], billed); f != nil {
			w.file.Invoices = append(w.file.Invoices, *f)
		}
	}
	return nil
}

// headOf is where inv's own cells are read; a row that gives one another
// of its rows gave otherwise is refused.
func headOf(inv *csvInvoice) head {
	h := head{first: inv.rows[0], by: map[string]*row{}}
	for _, r := range inv.rows {
		for _, key := range heads {
			c := r.cells[key]
			if c.value == "" {
				continue
			}
			had, ok := h.by[key]
			switch {
			case !ok:
				h.by[key] = r
			case !strings.EqualFold(oneLine(c.value), oneLine(had.cells[key].value)):
				r.bad("%s is %s, and line %d, of the same invoice, gives %s: an invoice has one.", c.column, c.value,
					had.line, had.cells[key].value)
			}
		}
	}
	return h
}

// numbersTaken are those of numbers, in lower case, that invoices
// BillCycle holds have, case aside, as numbers are told apart.
func (w *work) numbersTaken(ctx context.Context, numbers []string) (map[string]bool, error) {
	out := map[string]bool{}
	for part := range slices.Chunk(numbers, chunk) {
		var held []string
		if err := w.s.db.WithContext(ctx).Model(&models.Invoice{}).Where("LOWER(number) IN ?", part).
			Pluck("number", &held).Error; err != nil {
			return nil, fmt.Errorf("read the invoices' numbers: %w", err)
		}
		for _, n := range held {
			out[strings.ToLower(n)] = true
		}
	}
	return out, nil
}

// billed are the customers BillCycle holds that the cells typed name, by
// how a cell names one (customerKey), each as a customer the import bills
// without writing it.
func (w *work) billed(ctx context.Context, typed []string) (map[string]*customer, error) {
	var emails, names []string
	for _, t := range typed {
		if key := customerKey(t); strings.HasPrefix(key, "email:") {
			emails = append(emails, utils.FoldEmail(t))
		} else if t != "" {
			names = append(names, utils.FoldName(oneLine(t)))
		}
	}
	var had []models.Customer
	if err := inKeys(ctx, w.s.db, "email_key", emails, &had); err != nil {
		return nil, fmt.Errorf("read the customers the file names: %w", err)
	}
	if err := inKeys(ctx, w.s.db, "name_key", names, &had); err != nil {
		return nil, fmt.Errorf("read the customers the file names: %w", err)
	}
	out := map[string]*customer{}
	for _, c := range had {
		held := w.heldCustomer(c)
		out["email:"+c.EmailKey], out["name:"+c.NameKey] = held, held
	}
	return out, nil
}

// heldCustomer is c, a customer BillCycle holds, as the import bills one
// without writing it: once, however many records name them.
func (w *work) heldCustomer(c models.Customer) *customer {
	id := "customer " + strconv.FormatUint(c.ID, 10)
	held := w.customerByID[id]
	if held == nil {
		held = &customer{file: &importfile.Customer{ID: id}, row: c}
		w.customerByID[id] = held
	}
	return held
}

// customerKey is how a cell names a customer: by their email, when it is
// one, else by their name, each as customers are told apart.
func customerKey(typed string) string {
	if utils.IsEmailAddress(strings.TrimSpace(typed)) {
		return "email:" + utils.FoldEmail(typed)
	}
	return "name:" + utils.FoldName(oneLine(typed))
}

// csvInvoice is the invoice inv is, as an import file gives one: billing
// its customer in their currency, with their terms where the file gives
// none, its lines as its rows give them, and its tax as one rate of its
// own. It is nil when what it says cannot be kept, which it notes.
func (w *work) csvInvoice(inv *csvInvoice, h head, billed map[string]*customer) *importfile.Invoice {
	cr := h.of("customer")
	cc := cr.cells["customer"]
	c := billed[customerKey(cc.value)]
	switch {
	case cc.value == "":
		cr.bad("%s is empty, and each invoice bills a customer.", cc.column)
		return nil
	case c == nil:
		cr.bad("%s is %s, which is no customer BillCycle holds, by their email or by their name: add them first.",
			cc.column, cc.value)
		return nil
	}
	first := h.first
	f := &importfile.Invoice{
		At: first.line, ID: first.id(), Customer: c.file.ID, Status: models.InvoiceDue, Number: inv.number,
		Currency: c.row.Currency,
	}
	ok := true
	read := func(good bool) { ok = ok && good }
	if r := h.of("status"); r.cells.given("status") {
		status, good := r.status()
		read(good)
		f.Status = status
	}
	var good bool
	if f.Title, good = h.of("title").text("title", 255); !good {
		read(false)
	}
	if f.Note, good = h.of("note").long("note", 1000); !good {
		read(false)
	}
	read(w.invoiceDays(h, c, f))
	lines, good := w.csvLines(inv, f)
	read(good)
	read(w.invoiceSums(h, f, lines))
	if !ok {
		return nil
	}
	switch total, _ := f.Total.Minor(f.Currency); {
	case f.Status == models.InvoiceDraft:
		w.warn(WarnDraftNumbers).example(map[string]string{"number": f.Number})
		f.Number = ""
	case f.Status == models.InvoiceVoid:
		f.VoidedAt, f.VoidReason = w.now.Format(time.RFC3339), voidReason
	case total == 0:
		// An invoice of nothing owes nothing from the day it was issued.
		f.Status = models.InvoicePaid
		w.beside.settled[f.ID] = true
	case f.Status == models.InvoicePaid:
		// Nothing BillCycle holds pays it yet (settleInvoices).
		f.Status = models.InvoiceDue
		w.beside.awaiting[f.ID] = true
	}
	if f.Status != models.InvoiceDraft {
		// It was sent the day it was issued, as far as BillCycle can say,
		// and by now at the latest.
		sent, _ := time.Parse(time.DateOnly, f.IssuedOn)
		if sent = sent.Add(12 * time.Hour); sent.After(w.now) {
			sent = w.now
		}
		f.SentAt = sent.UTC().Format(time.RFC3339)
	}
	return f
}

// status is the status of the invoice whose cell r holds, and whether it
// names one: a paid invoice's is paid, which is due until its payments
// come (settleInvoices).
func (r *row) status() (string, bool) {
	c := r.cells["status"]
	typed := strings.ToLower(oneLine(c.value))
	for status, words := range invoiceStatuses {
		if slices.Contains(words, typed) {
			return status, true
		}
	}
	r.bad("%s is %q, which is not a status BillCycle knows: write Draft, Due, Paid or Void.", c.column, c.value)
	return "", false
}

// invoiceDays reads the day f was issued, the days its terms give, and
// the day it is due, into f: given one of the last two, the other follows
// from it, and given neither, they are the customer's terms; and reports
// whether each could be read.
func (w *work) invoiceDays(h head, c *customer, f *importfile.Invoice) bool {
	ir := h.of("issued_on")
	if !ir.cells.given("issued_on") {
		ir.bad("%s is empty, and each invoice says the day it was issued.", ir.cells["issued_on"].column)
		return false
	}
	issued, ok := ir.day("issued_on")
	if !ok {
		return false
	}
	f.IssuedOn, f.TermsDays = issued, c.row.TermsDays
	day, _ := time.Parse(time.DateOnly, issued)
	if r := h.of("terms"); r.cells.given("terms") {
		if f.TermsDays, ok = r.terms("terms"); !ok {
			return false
		}
	}
	f.DueOn = day.AddDate(0, 0, f.TermsDays).Format(time.DateOnly)
	if r := h.of("due_on"); r.cells.given("due_on") {
		if f.DueOn, ok = r.day("due_on"); !ok {
			return false
		}
		if due, _ := time.Parse(time.DateOnly, f.DueOn); !h.of("terms").cells.given("terms") && !due.Before(day) {
			f.TermsDays = int(due.Sub(day).Hours() / 24)
		}
	}
	if f.DueOn < f.IssuedOn {
		r := h.of("due_on")
		r.bad("%s is %s, before the invoice was issued.", r.cells["due_on"].column, r.cells["due_on"].value)
		return false
	}
	if f.TermsDays > maxTermsDays {
		r := h.of("due_on")
		r.bad("%s is %s, and terms are from 0 days to %d.", r.cells["due_on"].column, r.cells["due_on"].value,
			maxTermsDays)
		return false
	}
	return true
}

// csvLine is a line of a CSV file's invoice as its row gives it, read:
// item or discount, its amount, and whether it is taxable where the row
// says.
type csvLine struct {
	row     *row
	line    importfile.Line
	amount  int64
	taxable *bool
}

// csvLines are inv's lines, a row each, in f's currency, and whether each
// could be read: an item with what it is for, its quantity, 1 unless the
// row gives one, its price and its amount, each following from the other
// two where the row leaves one out; or, with an amount or a price below 0,
// a discount of that amount.
func (w *work) csvLines(inv *csvInvoice, f *importfile.Invoice) ([]csvLine, bool) {
	ok := true
	lines := make([]csvLine, 0, len(inv.rows))
	for _, r := range inv.rows {
		l, good := w.csvLine(r, f)
		ok = ok && good
		lines = append(lines, l)
	}
	if len(lines) > maxLines {
		inv.rows[0].bad("the invoice has %d lines, and an invoice has %d at most.", len(lines), maxLines)
		ok = false
	}
	return lines, ok
}

// csvLine is the line r gives an invoice in f's currency, and whether it
// could be read.
func (w *work) csvLine(r *row, f *importfile.Invoice) (csvLine, bool) {
	l := csvLine{row: r}
	ok := true
	description, good := r.text("description", 255)
	ok = ok && good
	if description == "" {
		description = oneLine(f.Title)
		if description == "" {
			description = "Invoice " + f.Number
		}
		w.warn(WarnLinesNamed).Count++
	}
	details, good := r.long("details", 2000)
	ok = ok && good
	quantity := int64(1000)
	if r.cells.given("quantity") {
		q, good := r.quantity("quantity")
		ok, quantity = ok && good, q
	}
	var price, amount int64
	priced, summed := r.cells.given("price"), r.cells.given("amount")
	if priced {
		p, good := r.money("price", f.Currency, true)
		ok, price = ok && good, p
	}
	if summed {
		a, good := r.money("amount", f.Currency, true)
		ok, amount = ok && good, a
	}
	if r.cells.given("taxable") {
		yes, good := r.yes("taxable")
		ok, l.taxable = ok && good, &yes
	}
	switch {
	case !ok:
		return l, false
	case !priced && !summed:
		r.bad("%s and %s are empty, and each line has a price or an amount.", r.cells["price"].column,
			r.cells["amount"].column)
		return l, false
	case !summed && price < 0:
		// A price below 0 takes off what the same price above 0 would
		// add, rounded alike.
		amount = -times(quantity, -price)
	case !summed:
		amount = times(quantity, price)
	case !priced:
		price = divided(amount, quantity)
	}
	l.amount = amount
	switch {
	case amount < 0:
		// A line that takes money off is a discount of what it takes.
		l.line = importfile.Line{
			Kind: models.LineDiscount, Description: description, Details: details,
			DiscountAmount: importfile.MoneyOf(-amount, f.Currency), Amount: importfile.MoneyOf(amount, f.Currency),
		}
		return l, true
	case price < 0:
		r.bad("%s is %s, below 0, and %s is %s: a line that takes money off comes to less than 0.",
			r.cells["price"].column, r.cells["price"].value, r.cells["amount"].column, r.cells["amount"].value)
		return l, false
	}
	l.line = importfile.Line{
		Kind: models.LineItem, Description: description, Details: details,
		Quantity: importfile.QtyOf(quantity), UnitPrice: importfile.MoneyOf(price, f.Currency),
		Amount: importfile.MoneyOf(amount, f.Currency),
	}
	return l, true
}

// quantity is the row's quantity for the field key, in thousandths, and
// whether it was read.
func (r *row) quantity(key string) (int64, bool) {
	c := r.cells[key]
	n, err := readQuantity(c.value)
	if err != nil {
		r.bad("%s is %q, %s.", c.column, c.value, err)
		return 0, false
	}
	return n, true
}

// divided is amount, in minor units, divided by quantity, in thousandths,
// rounded half away from zero, as a price follows from an amount.
func divided(amount, quantity int64) int64 {
	if amount < 0 {
		return -divided(-amount, quantity)
	}
	return (amount*2000 + quantity) / (quantity * 2)
}

// invoiceSums sets f's lines, tax and sums from lines and h's cells: its
// lines taxable where the rows say, else all of them while the invoice
// has tax; its tax as one rate of its own, named and rated as its rate's
// cell says, or worked out from its tax; its subtotal what its lines come
// to, less the tax where they come to its total; and its total as its
// cell gives it, or its subtotal and tax. Whether its sums add up is the
// import's check (checkInvoices). It reports whether the cells were read.
func (w *work) invoiceSums(h head, f *importfile.Invoice, lines []csvLine) bool {
	var tax, total int64
	ok := true
	if r := h.of("tax"); r.cells.given("tax") {
		n, good := r.money("tax", f.Currency, false)
		ok, tax = ok && good, n
	}
	totalled := h.of("total").cells.given("total")
	if totalled {
		n, good := h.of("total").money("total", f.Currency, false)
		ok, total = ok && good, n
	}
	rate, named := w.csvRate(h)
	if !ok || !named {
		return false
	}
	var summed, base int64
	for _, l := range lines {
		taxable := tax > 0
		if l.taxable != nil {
			taxable = *l.taxable
		}
		l.line.Taxable = taxable
		f.Lines = append(f.Lines, l.line)
		summed += l.amount
		if taxable {
			base += l.amount
		}
	}
	subtotal := summed
	if totalled && summed == total && tax > 0 {
		// The prices included the tax.
		subtotal, base = total-tax, base-tax
	}
	if !totalled {
		total = subtotal + tax
	}
	f.Subtotal, f.Tax, f.Total = importfile.MoneyOf(subtotal, f.Currency), importfile.MoneyOf(tax, f.Currency),
		importfile.MoneyOf(total, f.Currency)
	if tax > 0 {
		if base <= 0 {
			r := h.of("tax")
			r.bad("%s is %s, and no line of the invoice is taxable.", r.cells["tax"].column, r.cells["tax"].value)
			return false
		}
		if rate.thousandths == 0 {
			rate.thousandths = int((tax*100_000 + base/2) / base)
		}
		id := "rate " + rate.name + " " + strconv.Itoa(rate.thousandths)
		w.rates[id] = rate
		f.Taxes = []importfile.Tax{{
			TaxRate: id, Base: importfile.MoneyOf(base, f.Currency), Amount: importfile.MoneyOf(tax, f.Currency),
		}}
	}
	return true
}

// csvRate is the rate the invoice's rate cell names, as Sales tax 5.5% or
// 5.5%: its name, Tax when it gives none, and its rate in thousandths of a
// percent, 0 when it gives none; and whether the cell could be read.
func (w *work) csvRate(h head) (rate, bool) {
	r := h.of("tax_rate")
	c := r.cells["tax_rate"]
	out := rate{name: "Tax"}
	if c.value == "" {
		return out, true
	}
	m := taxRate.FindStringSubmatch(oneLine(c.value))
	if m == nil {
		out.name = oneLine(c.value)
		return out, true
	}
	if m[1] != "" {
		out.name = m[1]
	}
	n, ok := importfile.Pct(strings.ReplaceAll(m[2], ",", ".")).Thousandths()
	if !ok {
		r.bad("%s is %s, and a rate is from 0%% to 100%%, with three decimal places at most.", c.column, c.value)
		return out, false
	}
	out.thousandths = n
	return out, true
}

// settleInvoices makes the invoices of a CSV file what BillCycle keeps,
// once every check has read them as the file says: a void one voided by
// the importing Admin; one of nothing paid the day it was issued; and one
// the file says is paid due, owing its total, until its payments come,
// with no reminder going out for it meanwhile (WarnAwaitingPayments).
func (w *work) settleInvoices() {
	for _, inv := range w.invoices {
		switch id := inv.file.ID; {
		case inv.row.Status == models.InvoiceVoid:
			inv.row.VoidedBy = w.importer().name
		case w.beside.settled[id]:
			inv.row.PaidOn = inv.row.IssuedOn
		case w.beside.awaiting[id]:
			inv.row.RemindersOff = true
			w.warn(WarnAwaitingPayments).example(map[string]string{"number": inv.name()})
		}
	}
}
