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
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/payments"
)

// What the dry run of a CSV file of payments says.
const (
	// WarnCreditLeft are the payments of a CSV file that name no invoice,
	// or come to more than the invoices they name are owed: what is left
	// of each is its customer's account credit, which comes off what they
	// owe next, as recording it by hand keeps it. Each example is its
	// line, its customer's name, and what is left (amount, in minor units
	// of currency).
	WarnCreditLeft = "credit_left"
	// WarnOtherMethods are the payments whose method is none BillCycle
	// knows, recorded as some other way. Each example is the method as the
	// file writes it.
	WarnOtherMethods = "other_methods"
)

// paymentMethods are the words a CSV file gives a payment's method in, by
// the method BillCycle keeps. A card, a bank account and PayPal are the
// methods of a payment online, which an import's payment was not made
// through BillCycle (WarnProviderPayments).
var paymentMethods = map[string][]string{
	models.MethodCheck: {"check", "cheque", "check payment", "cheque payment"},
	models.MethodTransfer: {"transfer", "bank transfer", "wire", "wire transfer", "ach", "ach transfer", "eft",
		"direct deposit", "bank"},
	models.MethodCash:        {"cash"},
	models.MethodCard:        {"card", "credit card", "debit card", "credit or debit card", "card payment"},
	models.MethodBankAccount: {"bank account", "bank debit", "ach debit", "direct debit"},
	models.MethodPayPal:      {"paypal"},
	models.MethodOther:       {"other"},
}

// csvShare is what a payment of a CSV file pays an invoice it names: the
// number as its cell writes it, the amount it gives, if any, as written
// (typed), and once read, the invoice and the amount.
type csvShare struct {
	number, typed string
	inv           *invoice
	amount        int64
}

// readPayments reads a CSV file of payments, a payment to a row, each
// paying invoices BillCycle holds, named by their numbers, case aside,
// as their customer's payment, or kept as a customer's account credit,
// named by their email or their name, as recording it by hand pays them:
// each invoice is paid no more than it is owed, and what is left of the
// payment is its customer's account credit. The invoices it pays are paid
// more, and paid once they owe nothing, as they stand when they are
// written (paying).
func (w *work) readPayments(ctx context.Context) error {
	rows := w.rowsOf()
	named := make([][]csvShare, len(rows))
	var numbers, typed []string
	for i, r := range rows {
		named[i] = r.invoicesNamed()
		for _, s := range named[i] {
			numbers = append(numbers, strings.ToLower(s.number))
		}
		typed = append(typed, r.cells["customer"].value)
	}
	held, err := w.heldInvoices(ctx, numbers)
	if err != nil {
		return err
	}
	billed, err := w.billed(ctx, typed)
	if err != nil {
		return err
	}
	byProvider := map[string]int{}
	var paid []*invoice
	for i, r := range rows {
		p := w.csvPayment(r, named[i], held, billed)
		if p == nil {
			continue
		}
		w.file.Payments = append(w.file.Payments, *p.file)
		w.payments = append(w.payments, p)
		w.paymentByID[p.file.ID] = p
		switch p.row.Method {
		case models.MethodCard, models.MethodBankAccount, models.MethodPayPal:
			byProvider[p.row.Method]++
		}
		for _, s := range p.shares {
			if s.invoice.paid == 0 {
				s.invoice.file.At = r.line
				paid = append(paid, s.invoice)
			}
			s.invoice.paid += s.row.Amount
		}
	}
	w.warnProviders(byProvider)
	for _, inv := range paid {
		w.beside.changes = append(w.beside.changes, &change{table: "invoices", id: inv.row.ID, by: w.paying(inv)})
	}
	return nil
}

// invoicesNamed are the invoices the row's Invoices cell names, by their
// numbers, separated by semicolons, each with the amount that goes to it
// after a colon or an equals sign where the cell gives one, as
// INV-2026-0101: 300.00; INV-2026-0102. Numbers alone may be separated by
// commas instead. An invoice named twice is refused.
func (r *row) invoicesNamed() []csvShare {
	c := r.cells["invoices"]
	parts := strings.Split(c.value, ";")
	if !strings.ContainsAny(c.value, ";:=") {
		parts = strings.Split(c.value, ",")
	}
	var out []csvShare
	seen := map[string]bool{}
	for _, part := range parts {
		s := csvShare{number: oneLine(part)}
		if at := strings.LastIndexAny(part, ":="); at >= 0 {
			s.number, s.typed = oneLine(part[:at]), strings.TrimSpace(part[at+1:])
		}
		key := strings.ToLower(s.number)
		switch {
		case s.number == "":
			continue
		case seen[key]:
			r.bad("%s names %s twice.", c.column, s.number)
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	return out
}

// heldInvoices are the invoices BillCycle holds of numbers, in lower case,
// by them, each with its customer, as the import pays one without writing
// it.
func (w *work) heldInvoices(ctx context.Context, numbers []string) (map[string]*invoice, error) {
	slices.Sort(numbers)
	var had []models.Invoice
	if err := inKeys(ctx, w.s.db, "LOWER(number)", slices.Compact(numbers), &had); err != nil {
		return nil, fmt.Errorf("read the invoices the file names: %w", err)
	}
	ids := make([]uint64, 0, len(had))
	for _, inv := range had {
		ids = append(ids, inv.CustomerID)
	}
	slices.Sort(ids)
	var whose []models.Customer
	if err := inKeys(ctx, w.s.db, "id", slices.Compact(ids), &whose); err != nil {
		return nil, fmt.Errorf("read the customers of the invoices the file names: %w", err)
	}
	byID := map[uint64]*customer{}
	for _, c := range whose {
		byID[c.ID] = w.heldCustomer(c)
	}
	out := map[string]*invoice{}
	for _, inv := range had {
		out[strings.ToLower(*inv.Number)] = &invoice{
			file: &importfile.Invoice{ID: "invoice " + strconv.FormatUint(inv.ID, 10)}, row: inv,
			customer: byID[inv.CustomerID],
		}
	}
	return out, nil
}

// csvPayment is the payment r gives, paying shares of the invoices held,
// or as account credit the customer billed names: whose it is, in the
// currency of the invoices it pays, else its customer's, and what it pays
// each invoice. It is nil when what it says cannot be kept, which it
// notes.
func (w *work) csvPayment(r *row, shares []csvShare, held map[string]*invoice, billed map[string]*customer) *payment {
	day, ok := r.received()
	c, currency, good := r.payer(shares, held, billed)
	if !ok || !good {
		return nil
	}
	ac := r.cells["amount"]
	if ac.value == "" {
		r.bad("%s is empty, and each payment says how much came in.", ac.column)
		return nil
	}
	amount, good := r.money("amount", currency, false)
	if !good {
		return nil
	}
	if amount == 0 {
		r.bad("%s is %s: a payment is above 0.", ac.column, ac.value)
		return nil
	}
	applied, good := r.shared(shares, amount, currency)
	reference, read := r.text("reference", 200)
	if !good || !read {
		return nil
	}
	left := amount - applied
	if left > 0 && currency != c.row.Currency {
		r.bad("%s is billed in %s now, so what is left of a payment in %s cannot be kept as their account credit: "+
			"give the invoices all of it.", c.row.Name, c.row.Currency, currency)
		return nil
	}
	method := r.method()
	f := &importfile.Payment{
		ID: r.id(), At: r.line, Customer: c.file.ID, Status: models.PaymentSucceeded, Method: method,
		Reference: reference, Currency: currency, ReceivedOn: day, Amount: importfile.MoneyOf(amount, currency),
	}
	p := &payment{file: f, customer: c, rooms: map[*invoice]*room{}, read: true, toInvoices: applied,
		row: models.Payment{
			Status: models.PaymentSucceeded, Method: method, Reference: reference, Amount: amount, Unapplied: left,
			Currency: currency, ReceivedOn: day, RecordedBy: w.importer().name, CreatedAt: w.now, UpdatedAt: w.now,
		}}
	for _, s := range shares {
		p.shares = append(p.shares, share{invoice: s.inv, row: models.PaymentAllocation{Amount: s.amount}})
	}
	if left > 0 {
		// What went to no invoice is the customer's account credit, as
		// recording the payment by hand keeps it.
		p.row.LeftOver = models.LeftCredit
		w.warn(WarnCreditLeft).example(map[string]string{
			"line": strconv.Itoa(r.line), "customer": c.row.Name, "amount": strconv.FormatInt(left, 10),
			"currency": currency,
		})
	}
	return p
}

// received is the day the row's payment came in, and whether it could be
// read: one that has come, as recording it by hand takes.
func (r *row) received() (string, bool) {
	c := r.cells["received_on"]
	if c.value == "" {
		r.bad("%s is empty, and each payment says the day it came in.", c.column)
		return "", false
	}
	day, ok := r.day("received_on")
	if ok && day > r.w.today {
		r.bad("%s is %s, a day that has not come yet.", c.column, c.value)
		return "", false
	}
	return day, ok
}

// payer is whose the row's payment is, and the currency it is in: the
// customer of the invoices it pays, of held, which share one currency, or
// the customer of billed its Customer cell names, in their currency; and
// whether it could be told. Where the row names both, they agree.
func (r *row) payer(shares []csvShare, held map[string]*invoice, billed map[string]*customer) (*customer, string,
	bool) {
	ic, cc := r.cells["invoices"], r.cells["customer"]
	var first *invoice
	ok := true
	for i := range shares {
		s := &shares[i]
		inv := held[strings.ToLower(s.number)]
		switch {
		case inv == nil:
			r.bad("%s names %s, which is no invoice BillCycle holds: import the invoices first.", ic.column, s.number)
			ok = false
			continue
		case inv.row.Status == models.InvoiceVoid:
			r.bad("%s names %s, which is void: a void invoice is paid nothing.", ic.column, s.number)
			ok = false
		case first == nil:
			first = inv
		case inv.customer != first.customer:
			r.bad("%s names %s, an invoice of %s, and %s, one of %s: a payment pays one customer's invoices.",
				ic.column, *first.row.Number, first.customer.row.Name, *inv.row.Number, inv.customer.row.Name)
			ok = false
		case inv.row.Currency != first.row.Currency:
			r.bad("%s names %s, in %s, and %s, in %s: a payment is in one currency.", ic.column,
				*first.row.Number, first.row.Currency, *inv.row.Number, inv.row.Currency)
			ok = false
		}
		s.inv = inv
	}
	var c *customer
	var currency string
	if first != nil {
		c, currency = first.customer, first.row.Currency
	}
	if cc.value == "" {
		if len(shares) == 0 {
			r.bad("%s and %s are empty, and each payment pays invoices, or a customer's account credit.", ic.column,
				cc.column)
			ok = false
		}
		return c, currency, ok
	}
	named := billed[customerKey(cc.value)]
	switch {
	case named == nil:
		r.bad("%s is %s, which is no customer BillCycle holds, by their email or by their name: add them first.",
			cc.column, cc.value)
		return nil, "", false
	case c != nil && named != c:
		r.bad("%s is %s, and %s is an invoice of %s: a payment pays its own customer's invoices.", cc.column,
			cc.value, *first.row.Number, c.row.Name)
		return nil, "", false
	case c == nil:
		c, currency = named, named.row.Currency
	}
	return c, currency, ok
}

// shared works out what of amount, in currency, goes to each of shares, as
// recording the payment by hand would: what a share gives, then, in the
// order named, what each other is owed, until nothing is left. An invoice
// is paid no more than it is owed, less what the file's earlier payments
// paid it, and one named is paid something. It is what goes to them
// between them, and whether each could be read.
func (r *row) shared(shares []csvShare, amount int64, currency string) (int64, bool) {
	c := r.cells["invoices"]
	money := func(n int64) importfile.Money { return importfile.MoneyOf(n, currency) }
	var applied int64
	ok := true
	for i := range shares {
		s := &shares[i]
		if s.typed == "" {
			continue
		}
		n, err := readMoney(s.typed, currency)
		switch owed := s.inv.row.Payable() - s.inv.paid; {
		case err != nil:
			r.bad("%s gives %s %q, %s.", c.column, s.number, s.typed, err)
			ok = false
		case n <= 0:
			r.bad("%s gives %s %s: what goes to an invoice is above 0.", c.column, s.number, s.typed)
			ok = false
		case n > owed:
			r.bad("%s gives %s %s, and it is owed %s, so no more than that can go to it.", c.column, s.number,
				money(n), money(owed))
			ok = false
		default:
			s.amount, applied = n, applied+n
		}
	}
	if !ok {
		return 0, false
	}
	if applied > amount {
		r.bad("%s gives the invoices %s, more than the %s that came in.", c.column, money(applied), money(amount))
		return 0, false
	}
	for i := range shares {
		s := &shares[i]
		if s.typed != "" {
			continue
		}
		owed := s.inv.row.Payable() - s.inv.paid
		s.amount = min(owed, amount-applied)
		switch {
		case owed <= 0:
			r.bad("%s names %s, which is owed nothing.", c.column, s.number)
			ok = false
		case s.amount == 0:
			r.bad("%s names %s, and nothing of the %s that came in is left for it.", c.column, s.number, money(amount))
			ok = false
		}
		applied += s.amount
	}
	return applied, ok
}

// method is the method of the row's payment: some other way where the row
// gives none, or one BillCycle has no word for, which the dry run lists
// (WarnOtherMethods).
func (r *row) method() string {
	typed := r.cells["method"].value
	word := strings.ToLower(oneLine(typed))
	for _, method := range slices.Sorted(maps.Keys(paymentMethods)) {
		if slices.Contains(paymentMethods[method], word) {
			return method
		}
	}
	if typed != "" {
		r.w.warn(WarnOtherMethods).example(map[string]string{"line": strconv.Itoa(r.line), "method": typed})
	}
	return models.MethodOther
}

// numberBeside gives the payments of a CSV file their numbers through tx,
// from the count, in the order they came in, as recording each by hand
// today would (counters' Beside), and says which they are.
func (w *work) numberBeside(ctx context.Context, tx *gorm.DB) error {
	if len(w.payments) == 0 {
		return nil
	}
	order := slices.Clone(w.payments)
	slices.SortStableFunc(order, func(a, b *payment) int {
		return cmp.Or(cmp.Compare(a.row.ReceivedOn, b.row.ReceivedOn), cmp.Compare(a.file.At, b.file.At))
	})
	moved, given, err := w.s.uses.Counters.Beside(ctx, tx, models.CounterPayment, nil, len(order))
	if err != nil {
		return err
	}
	for i, p := range order {
		p.row.Number, p.file.Number = given[i], given[i]
	}
	w.moved = append(w.moved, moved)
	x := w.warn(WarnPaymentsNumbered)
	x.Count, x.Values = len(given), map[string]string{"first": given[0], "last": given[len(given)-1]}
	return nil
}

// paying is what the payments of a CSV file change of inv, an invoice
// BillCycle holds, as it stands when it is written, locked: what it was
// paid, raised by what they paid it, and once that leaves it owing
// nothing, paid, on the day the last of its money came in, as recording
// them by hand leaves it. Where it can no longer take what they paid it,
// as it was paid or voided since the file was read, it stops the import.
func (w *work) paying(inv *invoice) func(context.Context, *gorm.DB, any) (map[string]any, error) {
	return func(ctx context.Context, tx *gorm.DB, held any) (map[string]any, error) {
		now := held.(*models.Invoice)
		if inv.paid > now.Payable() {
			w.problem("payments", inv.file.At, "", "%s is owed %s now, less than the %s the file pays it, as it "+
				"changed since the file was read: do the dry run again.", inv.name(),
				importfile.MoneyOf(now.Payable(), now.Currency), importfile.MoneyOf(inv.paid, now.Currency))
			return nil, nil
		}
		set := map[string]any{"amount_paid": now.AmountPaid + inv.paid}
		if now.AmountPaid+inv.paid == now.Total {
			day, err := payments.PaidInFullOn(ctx, tx, *now)
			if err != nil {
				return nil, err
			}
			set["status"], set["paid_on"] = models.InvoicePaid, day
		}
		return set, nil
	}
}
