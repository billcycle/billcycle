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
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/utils"
)

// payment is a payment of the file, checked, as it will be written: the
// row, its customer, and what it paid of each invoice.
type payment struct {
	file     *importfile.Payment
	customer *customer
	row      models.Payment
	shares   []share
	// read says its amounts were read, which what its refunds gave back is
	// held to.
	read bool
	// rooms are what of what it paid each invoice can still go back, as
	// its refunds are checked in turn; toInvoices is what it paid invoices
	// that has not gone back, a credit note's credit given back through it
	// counted, which is all such credit can go back through; refunded is
	// all its refunds gave back of its own money, and feeBack all they gave
	// back of the card fee it carried on top.
	rooms      map[*invoice]*room
	toInvoices int64
	refunded   int64
	feeBack    int64
	values     []value
}

// room is what of what a payment paid an invoice can still go back (left),
// and of that, what it paid as it came in (direct), rather than from the
// account credit it left: a refund comes off that first, as BillCycle's
// own refunds do.
type room struct{ left, direct int64 }

// share is what of a payment went to one invoice.
type share struct {
	invoice *invoice
	row     models.PaymentAllocation
}

// checkPayments numbers the payments the file leaves without a number,
// works out each payment as it will be written, as recording it by hand
// leaves one, and what it brought each invoice it paid; and notes what
// stops the import: a number another payment has, an amount that is not
// above 0, a currency other than its customer's, allocations that pass
// what they may, a fee on top other than paying online leaves (cardFee),
// and the start of a bank payment that could not have started so
// (checkCleared). What is left of a payment is its customer's account
// credit, but for what the file marks to give back (checkGiveBack).
func (w *work) checkPayments() {
	if w.batch.CSV != nil {
		// A CSV file's payments were read as they pay what BillCycle
		// holds (readPayments).
		return
	}
	if n := numberPayments(w.file.Payments, w.v.Invoicing); n.Count > 0 {
		x := w.warn(WarnPaymentsNumbered)
		x.Count, x.Values = n.Count, map[string]string{"first": n.First, "last": n.Last}
	}
	numbers := map[string]*importfile.Payment{}
	byProvider := map[string]int{}
	for i := range w.file.Payments {
		f := &w.file.Payments[i]
		bad := func(format string, args ...any) { w.problem("payments", f.At, f.ID, format, args...) }
		c := w.customerByID[f.Customer]
		p := &payment{file: f, customer: c, rooms: map[*invoice]*room{}, row: models.Payment{
			Number: f.Number, Status: models.PaymentSucceeded, Method: f.Method, Reference: oneLine(f.Reference),
			Currency: f.Currency, ReceivedOn: f.ReceivedOn, RecordedBy: w.user(f.RecordedBy).name,
			CreatedAt: instant(f.CreatedAt, w.now), UpdatedAt: w.now,
		}}
		key := strings.ToLower(f.Number)
		if first, ok := numbers[key]; ok {
			bad("its number is that of %s, on line %d: each payment's number is its own.", first.ID, first.At)
		} else {
			numbers[key] = f
		}
		if f.Currency != c.row.Currency {
			bad("currency is %s, and %s is billed in %s.", f.Currency, c.row.Name, c.row.Currency)
		}
		amount, read := w.amount(bad, "amount", f.Amount, f.Currency)
		if read && amount <= 0 {
			bad("amount is %s: a payment is above 0.", f.Amount)
		}
		read = w.cardFee(p, bad) && read
		w.checkCleared(p, bad)
		switch f.Method {
		case models.MethodCard, models.MethodBankAccount, models.MethodPayPal:
			byProvider[f.Method]++
		}
		applied, direct := int64(0), int64(0)
		for j, a := range f.Allocations {
			n, ok := w.checkShare(p, j+1, a, bad)
			read = read && ok
			applied += n
			if !a.FromCredit {
				direct += n
			}
		}
		if read && applied > amount {
			bad("its allocations come to %s, more than its amount of %s.", importfile.MoneyOf(applied, f.Currency),
				importfile.MoneyOf(amount, f.Currency))
		}
		// What went to no invoice as it came is the customer's account
		// credit, and what of that no invoice has taken since, they still
		// have, until a refund gives it back (checkRefunds).
		p.row.Amount, p.row.Unapplied, p.toInvoices, p.read = amount, amount-applied, applied, read
		if amount > direct {
			p.row.LeftOver = models.LeftCredit
		}
		p.row.ProviderFee, p.row.ProviderFeeCurrency = w.kept(bad, "provider_fee", f.ProviderFee,
			f.ProviderFeeCurrency)
		p.row.DisputeFee, p.row.DisputeFeeCurrency = w.kept(bad, "dispute_fee", f.DisputeFee, f.DisputeFeeCurrency)
		p.values = w.values("payments", f.At, f.ID, models.FieldOnPayment, f.Fields)
		w.payments = append(w.payments, p)
		w.paymentByID[f.ID] = p
	}
	w.warnProviders(byProvider)
}

// cardFee keeps the processing fee payment p's customer paid on top of what
// it paid, by card or with PayPal, and the terms it was worked out by, as
// paying online leaves a payment: none, where the file gives none. It
// notes through bad what stops the import, and then keeps nothing: a fee,
// or its fixed part, below 0; a fee on a payment that came another way,
// which pays none; terms without a fee above 0, which are no fee's; and a
// fee above 0 without them, as its receipt and its page name it by them.
// It reports whether the fee was read, which what its refunds gave back of
// it is held to.
func (w *work) cardFee(p *payment, bad func(string, ...any)) bool {
	f := p.file
	var fee, fixed int64
	read := true
	if f.Fee != "" {
		fee, read = w.amount(bad, "fee", f.Fee, f.Currency)
	}
	if f.FeeFixed != "" {
		var ok bool
		fixed, ok = w.amount(bad, "fee_fixed", f.FeeFixed, f.Currency)
		read = read && ok
	}
	// The reader has checked it is a percentage, and one left out is none.
	rate, _ := f.FeeRate.Thousandths()
	switch {
	case !read:
		return false
	case fee < 0:
		bad("fee is %s: a fee is 0 or more.", f.Fee)
	case fixed < 0:
		bad("fee_fixed is %s: a fee's fixed part is 0 or more.", f.FeeFixed)
	case fee > 0 && f.Method != models.MethodCard && f.Method != models.MethodPayPal:
		bad("fee is %s, and method is %s: a fee is paid on top by card or with PayPal alone.", f.Fee, f.Method)
	case fee == 0 && (f.FeeRate != "" || f.FeeFixed != ""):
		bad("fee_rate or fee_fixed is given without a fee above 0: they are a fee's terms.")
	case fee > 0 && rate == 0 && fixed == 0:
		bad("fee is %s, and neither fee_rate nor fee_fixed is above 0: a fee says the terms it was worked "+
			"out by.", f.Fee)
	default:
		p.row.Fee, p.row.FeeRate, p.row.FeeFixed = fee, rate, fixed
		return true
	}
	return false
}

// checkCleared keeps the day bank payment p started, where the file says
// it cleared later, its money having come in on received_on, as BillCycle
// keeps one its bank cleared: started that day, cleared on received_on, at
// cleared_at, or where the file gives no moment, at the start of that day
// where the business is, never before the payment was recorded. It notes
// through bad what stops the import: a moment it cleared without the day
// it started, a start on a payment that came any other way, which comes
// in as it starts, and a start after the day it cleared.
func (w *work) checkCleared(p *payment, bad func(string, ...any)) {
	f := p.file
	switch {
	case f.StartedOn == "" && f.ClearedAt == "":
	case f.StartedOn == "":
		bad("cleared_at is given, and started_on is missing: a bank payment that cleared says the day it started.")
	case f.Method != models.MethodBankAccount:
		bad("started_on is given, and method is %s: only a bank payment clears after it starts.", f.Method)
	case f.StartedOn > f.ReceivedOn:
		bad("started_on is after received_on: a bank payment clears on or after the day it started.")
	default:
		at := instant(f.ClearedAt, w.appliedAt(f.ReceivedOn, p.row.CreatedAt))
		p.row.ReceivedOn, p.row.ClearedOn, p.row.ClearedAt = f.StartedOn, f.ReceivedOn, &at
	}
}

// kept is a fee the payment provider kept, as a payment's field of the file
// and its currency give it, fee in currency: what it kept of the payment as
// its own fee (provider_fee), or for the payment's disputes (dispute_fee),
// in the currency it kept it in, which can be other than the payment's, as
// a payment's page shows it. Either is a cost, which takes nothing off the
// payment or its invoices. It is nil and "" when the file gives neither,
// and when it notes through bad what stops the import: a fee without its
// currency or a currency without its fee, a currency that is no three
// letters, and a fee below 0.
func (w *work) kept(bad func(string, ...any), field string, fee importfile.Money, currency string) (*int64, string) {
	cur := utils.NormalizeCurrency(currency)
	switch {
	case fee == "" && cur == "":
		return nil, ""
	case fee == "" || cur == "":
		bad("%s and %s_currency are given together, or neither is.", field, field)
		return nil, ""
	case len(cur) != 3 || strings.Trim(cur, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "":
		bad("%s_currency is %s: a currency is its three letters, as ISO 4217 writes it.", field, currency)
		return nil, ""
	}
	switch n, read := w.amount(bad, field, fee, cur); {
	case !read:
	case n < 0:
		bad("%s is %s: what was kept is 0 or more.", field, fee)
	default:
		return &n, cur
	}
	return nil, ""
}

// warnProviders says how many payments were made through a payment
// provider, by card, bank account or PayPal, by each method's count in
// byProvider: BillCycle has no record of them there.
func (w *work) warnProviders(byProvider map[string]int) {
	if len(byProvider) == 0 {
		return
	}
	x := w.warn(WarnProviderPayments)
	x.Values = map[string]string{}
	for method, n := range byProvider {
		x.Count += n
		x.Values[method] = strconv.Itoa(n)
	}
}

// checkShare reads the nth allocation of payment p, a, noting what stops
// the import through bad: an amount that is not above 0, an invoice of
// another customer, and a day applied that only credit has, which it
// needs, on or after the payment came in. It reports the amount, and
// whether it was read.
func (w *work) checkShare(p *payment, n int, a importfile.Allocation, bad func(string, ...any)) (int64, bool) {
	f := p.file
	at := "allocations[" + strconv.Itoa(n) + "]"
	inv := w.invoiceByID[a.Invoice]
	amount, read := w.amount(bad, at+".amount", a.Amount, f.Currency)
	if read && amount <= 0 {
		bad("%s.amount is %s: an allocation is above 0.", at, a.Amount)
	}
	if inv.customer != p.customer {
		bad("%s is to %s, an invoice of %s: a payment pays its own customer's invoices.", at, inv.name(),
			inv.customer.row.Name)
	}
	row := models.PaymentAllocation{Amount: amount, FromCredit: a.FromCredit}
	day := f.ReceivedOn
	switch {
	case a.FromCredit && a.AppliedOn == "":
		bad("%s.applied_on is missing: credit applied says the day it was.", at)
	case !a.FromCredit && a.AppliedOn != "":
		bad("%s.applied_on is given, and only credit applied has one.", at)
	case a.FromCredit && a.AppliedOn < f.ReceivedOn:
		bad("%s.applied_on is before received_on: a payment's credit is applied once it came in.", at)
	case a.FromCredit:
		day = a.AppliedOn
		applied := w.appliedAt(a.AppliedOn, p.row.CreatedAt)
		row.AppliedOn, row.AppliedAt = a.AppliedOn, &applied
		if a.AppliedBy != "" {
			row.AppliedBy = w.user(a.AppliedBy).name
		}
	}
	inv.paid += amount
	if a.FromCredit {
		inv.credit += amount
	}
	inv.lastIn = max(inv.lastIn, day)
	p.shares = append(p.shares, share{invoice: inv, row: row})
	r := p.rooms[inv]
	if r == nil {
		r = &room{}
		p.rooms[inv] = r
	}
	r.left += amount
	if !a.FromCredit {
		r.direct += amount
	}
	return amount, read
}

// appliedAt is when what was done on day to a record made at recorded is
// taken to have been done, which orders it among what else was: the day's
// start where the business is, and never before the record was made. So
// credit a payment or a credit note gave an invoice is ordered among what
// paid it, and a credit note voided after what used it.
func (w *work) appliedAt(day string, recorded time.Time) time.Time {
	// The reader has checked it is a day.
	start, _ := time.ParseInLocation(time.DateOnly, day, zoneOf(w.v))
	if start.Before(recorded) {
		return recorded
	}
	return start.UTC()
}

// checkGiveBack keeps, once the refunds are checked, what of each
// payment's money that went to no invoice the file says is to go back to
// its customer (give_back), as recording a payment by hand and marking the
// rest to give back leaves one, less what its refunds took of that money,
// which they take first: the payment says the money is to go back, and it
// is not the customer's account credit, but waits under Payments' Refunds
// for a refund to take it. It notes what stops the import: an amount below
// 0, and more than is left of what went to no invoice once the payment's
// refunds took theirs.
func (w *work) checkGiveBack() {
	for _, p := range w.payments {
		f := p.file
		if f.GiveBack == "" {
			continue
		}
		bad := func(format string, args ...any) { w.problem("payments", f.At, f.ID, format, args...) }
		back, read := w.amount(bad, "give_back", f.GiveBack, f.Currency)
		switch {
		case !read:
		case back < 0:
			bad("give_back is %s: what is to go back is 0 or more.", f.GiveBack)
		case p.read && back > p.row.Unapplied:
			bad("give_back is %s, and %s of it went to no invoice and is left once its refunds are taken off.",
				f.GiveBack, importfile.MoneyOf(p.row.Unapplied, f.Currency))
		default:
			p.row.GiveBack = back
			// What went to no invoice as it came was marked to give back, as
			// its receipt says, however much of it has gone back since.
			if p.row.LeftOver == models.LeftCredit {
				p.row.LeftOver = models.LeftGiveBack
			}
		}
	}
}

// writePayments writes the payments through tx: each one at a time, so
// that it is certain of its ID on every engine, then what they paid of the
// invoices together, read back by their payments, and what they hold in
// custom fields.
func (w *work) writePayments(ctx context.Context, tx *gorm.DB) error {
	var shares []models.PaymentAllocation
	var values []models.CustomValue
	for _, p := range w.payments {
		p.row.CustomerID = p.customer.row.ID
		if err := tx.WithContext(ctx).Create(&p.row).Error; err != nil {
			return fmt.Errorf("write payment %s: %w", p.file.ID, err)
		}
		w.setID("payments", p.file.ID, p.row.ID)
		w.noteRow("payments", p.row.ID, p.file.ID)
		for _, s := range p.shares {
			s.row.PaymentID, s.row.InvoiceID = p.row.ID, s.invoice.row.ID
			shares = append(shares, s.row)
		}
		values = append(values, w.valueRows(p.row.ID, p.values)...)
	}
	if err := writeChildren(ctx, tx, "what the payments paid", shares); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "what the payments hold in custom fields", values); err != nil {
		return err
	}
	return w.readBack(ctx, tx, "payment_allocations", "payment_id", w.idsOf("payments"))
}
