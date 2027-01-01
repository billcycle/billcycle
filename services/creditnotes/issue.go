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

package creditnotes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/utils"
)

// maxReason is the longest reason a credit note keeps, in characters, as its
// column holds it.
const maxReason = 1000

// Input is New credit note as it is sent: the customer it credits, by their
// slug; the invoice it is for, by its number, or "" for none; why it is
// given, as the customer reads it on the credit note; the amount before tax,
// in minor units of the currency; whether it is taxable, so that the
// customer's rates on the day it is issued are taken off too; whether it is
// applied now to the invoice it is for (Apply), refunded at once through a
// payment of the customer's (Refund), or kept as account credit; and whether
// it is emailed to the addresses the customer's invoices go to.
type Input struct {
	Customer string
	Invoice  string
	Reason   string
	Amount   int64
	Taxable  bool
	Apply    bool
	Refund   bool
	Email    bool
}

// Worked is a credit note worked out as New credit note shows it before it is
// issued: the number it would take; the customer, when one is chosen, with
// their open invoices, which it can be for, and the one it is for, when it is
// for one; each of the customer's rates on the day, with what it takes off
// too, which is nothing unless the credit note is taxable, or why they pay
// none (None, as services/taxes says it); what it credits before tax, the
// tax, and the two together; the most it may come to with its tax (Limit:
// the invoice's total, or what can be paid of it now when it is applied now,
// and 0 with no invoice; refunded, no more than can go back through the
// payment it would go back through either); what the invoice owes now
// (Owes), and would owe once it is applied now (After); and the payment a
// refund of it would go back through, with how much can, nil when there is
// none to refund.
type Worked struct {
	Number   string
	Customer *models.Customer
	Invoices []models.Invoice
	Invoice  *models.Invoice
	Rates    []models.CreditNoteTax
	None     string
	Amount   int64
	TaxTotal int64
	Total    int64
	Limit    int64
	Owes     int64
	After    int64
	Back     *payments.NoteBack
}

// WorkOut is in worked out, for New credit note to show as it is filled in,
// recording nothing. Only the customer and the invoice must be ones that
// can be chosen: the rest is checked as it is issued.
func (s *Service) WorkOut(ctx context.Context, in Input) (*Worked, error) {
	number, err := s.needs.Counters.NextNumber(ctx, models.CounterCreditNote)
	if err != nil {
		return nil, err
	}
	out := &Worked{Number: number, Invoices: []models.Invoice{}, Rates: []models.CreditNoteTax{}}
	if strings.TrimSpace(in.Customer) == "" {
		return out, nil
	}
	c, err := customerBySlug(ctx, s.db, in.Customer)
	if err != nil {
		return nil, err
	}
	out.Customer = &c
	if out.Invoices, err = openInvoices(ctx, s.db, c); err != nil {
		return nil, err
	}
	if in.Invoice != "" {
		i := indexOf(out.Invoices, in.Invoice)
		if i < 0 {
			return nil, notOpen(in.Invoice, c)
		}
		out.Invoice = &out.Invoices[i]
	}
	amount := max(in.Amount, 0)
	rates, none, err := s.ratesOf(ctx, c, amount, in.Taxable)
	if err != nil {
		return nil, err
	}
	out.Rates, out.None, out.Amount = rates, none, amount
	for _, r := range rates {
		out.TaxTotal += r.Amount
	}
	out.Total = amount + out.TaxTotal
	currency, invoiceID := c.Currency, (*uint64)(nil)
	if inv := out.Invoice; inv != nil {
		out.Limit, out.Owes = limitOf(*inv, in.Apply), inv.Balance()
		if in.Apply {
			out.After = out.Owes - out.Total
		}
		currency, invoiceID = inv.Currency, &inv.ID
	}
	if out.Back, err = s.needs.Credit.NoteBackFor(ctx, s.db, c.ID, currency, invoiceID); err != nil {
		return nil, err
	}
	if in.Refund && out.Back != nil && (out.Invoice == nil || out.Back.Room < out.Limit) {
		out.Limit = out.Back.Room
	}
	return out, nil
}

// Issue issues a credit note as in says, as by: numbered from the credit
// notes' count, dated today where the business is, and kept as it is issued,
// never to change but for what of its credit is used. A taxable one takes
// off the customer's rates on the day too, each kept on a line of its own.
// It is then applied at once to the invoice it is for, when in says so,
// refunded at once through the payment a refund goes back through (Refund),
// when in says that, or kept as the customer's account credit; and emailed,
// its PDF attached, to the addresses the customer's invoices go to, when in
// says so. All of it happens together, or none of it.
//
// It is refused, under the field to fix, for no customer or one nobody has,
// no reason or one too long, an amount of nothing, an invoice that is not
// one of the customer's open ones, or none to apply it to, a credit that
// comes to more than the invoice it is for, or, applied now, than can be paid
// of it now, or, refunded now, than can go back, or nothing to refund it
// through, and an email to a customer with no address to send it to.
func (s *Service) Issue(ctx context.Context, by audit.Actor, in Input) (*One, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if err := checkInput(in); err != nil {
		return nil, err
	}
	var number string
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := customerBySlug(ctx, tx, in.Customer)
		if err != nil {
			return err
		}
		var inv *models.Invoice
		if in.Invoice != "" {
			if inv, err = lockedOpen(ctx, tx, c, in.Invoice); err != nil {
				return err
			}
		}
		if in.Email && len(addressesOf(c)) == 0 {
			return noAddress(c)
		}
		taxed, _, err := s.ratesOf(ctx, c, in.Amount, in.Taxable)
		if err != nil {
			return err
		}
		// A credit note not taxable keeps no tax lines: its PDF has none to
		// print.
		if !in.Taxable {
			taxed = nil
		}
		n := models.CreditNote{
			CustomerID: c.ID, Status: models.CreditNoteOpen, Reason: in.Reason, IssuedOn: s.Today(),
			Currency: c.Currency, Amount: in.Amount, Taxable: in.Taxable, IssuedBy: utils.Truncate(by.Name, 255),
		}
		for _, x := range taxed {
			n.TaxTotal += x.Amount
		}
		n.Total = n.Amount + n.TaxTotal
		if inv != nil {
			n.InvoiceID, n.Currency = &inv.ID, inv.Currency
			if err := within(*inv, n, in.Apply); err != nil {
				return err
			}
		}
		var back *payments.NoteBack
		if in.Refund {
			if back, err = s.backFor(ctx, tx, c, inv, n); err != nil {
				return err
			}
		}
		if err := s.issue(ctx, tx, by, c, inv, &n, taxed, in, back); err != nil {
			return err
		}
		number = n.Number
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.One(ctx, number)
}

// issue keeps n, numbered now, and its taxes, through tx, the transaction it
// is issued in, as by issues it to customer c for inv, which may be nil; then
// applies it to inv, refunds all of it through the payment back names, or
// keeps it as credit, and emails it, as in says.
func (s *Service) issue(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, inv *models.Invoice,
	n *models.CreditNote, taxed []models.CreditNoteTax, in Input, back *payments.NoteBack,
) error {
	num, err := s.needs.Counters.Issue(ctx, tx, models.CounterCreditNote)
	if err != nil {
		return err
	}
	now := s.now()
	n.Number, n.Unused, n.IssuedAt, n.UpdatedAt = num.Text, n.Total, now, now
	if err := tx.WithContext(ctx).Create(n).Error; err != nil {
		return fmt.Errorf("keep credit note %s: %w", n.Number, err)
	}
	if len(taxed) > 0 {
		for i := range taxed {
			taxed[i].CreditNoteID = n.ID
		}
		if err := tx.WithContext(ctx).Create(&taxed).Error; err != nil {
			return fmt.Errorf("keep the tax on credit note %s: %w", n.Number, err)
		}
	}
	details := map[string]any{
		"number": n.Number, "customer": c.Name, "amount": n.Total, "currency": n.Currency, "reason": n.Reason,
	}
	if inv != nil {
		details["invoice"] = numberOf(*inv)
	}
	if in.Apply {
		details["applied"] = true
	}
	if in.Email {
		details["to"] = addressesOf(c)
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionIssued, About: audit.CreditNote(n.ID, c.ID), Details: details,
	}); err != nil {
		return err
	}
	var applied *models.Invoice
	if in.Apply {
		if err := s.needs.Credit.ApplyNote(ctx, tx, by, *inv, c, *n); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Take(n, n.ID).Error; err != nil {
			return fmt.Errorf("read credit note %s once applied: %w", n.Number, err)
		}
		applied = &models.Invoice{}
		if err := tx.WithContext(ctx).Take(applied, inv.ID).Error; err != nil {
			return fmt.Errorf("read %s once credited: %w", numberOf(*inv), err)
		}
	}
	if back != nil {
		if err := s.refund(ctx, tx, by, c, n, back, n.Total); err != nil {
			return err
		}
	}
	if !in.Email {
		return nil
	}
	return s.mail(ctx, tx, *n, c, applied, "issued")
}

// checkInput refuses what a credit note can never be issued with, whatever
// the customer and the invoice: no customer, no reason or one too long, an
// amount of nothing, and applying it now to no invoice.
func checkInput(in Input) error {
	switch {
	case strings.TrimSpace(in.Customer) == "":
		return invalid("customer", "Choose the customer the credit note is for.")
	case in.Reason == "":
		return invalid("reason", "Say why the credit is given: the customer reads it on the credit note.")
	case utf8.RuneCountInString(in.Reason) > maxReason:
		return invalid("reason", "Keep the reason to %d characters.", maxReason)
	case in.Amount <= 0:
		return invalid("amount", "Give the amount the credit note is for.")
	case in.Apply && in.Invoice == "":
		return invalid("invoice", "Choose the invoice to apply the credit note to.")
	case in.Apply && in.Refund:
		return invalid("refund", "Apply it now or refund it, not both.")
	}
	return nil
}

// backFor is the payment of customer c's that credit note n, for inv, which
// may be nil, goes back through as it is issued and refunded at once, read
// through tx: refused when there is none, under the refund, or when n comes
// to more than can go back through it, under the amount.
func (s *Service) backFor(ctx context.Context, tx *gorm.DB, c models.Customer, inv *models.Invoice,
	n models.CreditNote) (*payments.NoteBack, error) {
	var invoiceID *uint64
	if inv != nil {
		invoiceID = &inv.ID
	}
	back, err := s.needs.Credit.NoteBackFor(ctx, tx, c.ID, n.Currency, invoiceID)
	switch {
	case err != nil:
		return nil, err
	case back == nil && inv != nil:
		return nil, invalid("refund", "Nothing has been paid on %s to refund.", numberOf(*inv))
	case back == nil:
		return nil, invalid("refund", "%s has paid nothing to refund.", c.Name)
	case n.Total > back.Room:
		return nil, invalid("amount", "No more than %s can go back through %s.",
			utils.Amount(back.Room, n.Currency), back.Payment.Number)
	}
	return back, nil
}

// within refuses credit note n, issued for inv, for more than it may come to
// with its tax: more than inv came to, or, applied now, more than can be
// paid of inv now, which leaves out what a bank payment still clearing
// brings it.
func within(inv models.Invoice, n models.CreditNote, apply bool) error {
	limit, number := limitOf(inv, apply), numberOf(inv)
	if n.Total <= limit {
		return nil
	}
	switch {
	case apply && inv.AmountClearing > 0:
		return invalid("amount", "%s is owed %s, and a bank payment of %s towards it is clearing, so no more than %s "+
			"can be applied.", number, money(inv.Balance(), inv), money(inv.AmountClearing, inv), money(limit, inv))
	case apply:
		return invalid("amount", "%s is owed %s, so no more than that can be applied.", number,
			money(inv.Balance(), inv))
	case n.TaxTotal > 0:
		return invalid("amount", "With its tax the credit comes to %s, more than %s's total of %s.",
			money(n.Total, inv), number, money(inv.Total, inv))
	}
	return invalid("amount", "%s came to %s, so the credit can be no more than that.", number, money(inv.Total, inv))
}

// limitOf is the most a credit note for inv may come to with its tax: what
// inv came to, or, applied now, what can be paid of it now.
func limitOf(inv models.Invoice, apply bool) int64 {
	if apply {
		return inv.Payable()
	}
	return inv.Total
}

// ratesOf are customer c's rates today, as the tax engine finds them where
// they are, each with what it takes off amount, before tax, when taxable,
// and nothing otherwise; or why they pay none. Tax is worked out on the
// amount as one, rounded half away from zero, as services/taxes works it on
// an invoice's taxable total.
func (s *Service) ratesOf(ctx context.Context, c models.Customer, amount int64, taxable bool) (
	[]models.CreditNoteTax, string, error,
) {
	place := taxes.Place{Country: c.Country, Region: c.Region, City: c.City, TaxID: c.TaxID}
	r, err := s.needs.Taxes.For(ctx, place, c.TaxExempt, s.Today())
	if err != nil {
		return nil, "", fmt.Errorf("find the tax rates: %w", err)
	}
	rates := make([]int, len(r.Rates))
	for i, a := range r.Rates {
		rates[i] = a.Rate
	}
	worked := taxes.Amounts([]int64{amount}, rates, taxes.How{})
	out := make([]models.CreditNoteTax, len(r.Rates))
	for i, a := range r.Rates {
		out[i] = models.CreditNoteTax{
			Kind: a.Kind, Region: a.Region, Town: a.Town, Name: a.Name, Rate: a.Rate, Base: amount,
			Registration: a.Registration,
		}
		if taxable {
			out[i].Amount = worked.Taxes[i]
		}
	}
	return out, r.None, nil
}

// customerBySlug is the customer whose address name is slug, read through
// tx; one nobody has is refused under the customer field.
func customerBySlug(ctx context.Context, tx *gorm.DB, slug string) (models.Customer, error) {
	var c models.Customer
	err := tx.WithContext(ctx).Where("slug = ?", strings.TrimSpace(slug)).Take(&c).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return c, invalid("customer", "There is no customer %q.", slug)
	case err != nil:
		return c, fmt.Errorf("find the customer: %w", err)
	}
	return c, nil
}

// openInvoices are customer c's invoices still owed, which a credit note can
// be for, the first issued first, read through tx.
func openInvoices(ctx context.Context, tx *gorm.DB, c models.Customer) ([]models.Invoice, error) {
	var out []models.Invoice
	if err := tx.WithContext(ctx).Where("customer_id = ? AND status = ?", c.ID, models.InvoiceDue).
		Order("issued_on").Order("id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("find %s's open invoices: %w", c.Name, err)
	}
	return out, nil
}

// lockedOpen is customer c's open invoice numbered number, its row locked for
// the rest of tx, so that what it owes is what is there when the credit note
// is applied to it; any other is refused under the invoice field.
func lockedOpen(ctx context.Context, tx *gorm.DB, c models.Customer, number string) (*models.Invoice, error) {
	var inv models.Invoice
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ? AND customer_id = ?", number, c.ID).Take(&inv).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, notOpen(number, c)
	case err != nil:
		return nil, fmt.Errorf("find %s: %w", number, err)
	case inv.Status != models.InvoiceDue:
		return nil, notOpen(number, c)
	}
	return &inv, nil
}

// notOpen refuses an invoice numbered number as one customer c's credit note
// cannot be for.
func notOpen(number string, c models.Customer) error {
	return invalid("invoice", "%s is not one of %s's open invoices.", number, c.Name)
}

// indexOf is where the invoice numbered number is among invs, or -1.
func indexOf(invs []models.Invoice, number string) int {
	for i, inv := range invs {
		if numberOf(inv) == number {
			return i
		}
	}
	return -1
}

// numberOf is inv's number; a credit note is only ever for a sent invoice,
// which has one.
func numberOf(inv models.Invoice) string {
	if inv.Number == nil {
		return ""
	}
	return *inv.Number
}

// money is minor units in inv's currency, as a refusal says them.
func money(minor int64, inv models.Invoice) utils.Worded { return utils.Amount(minor, inv.Currency) }

// invalid is a refusal of the field named, which the page shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}
