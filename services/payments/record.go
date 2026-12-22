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

package payments

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/utils"
)

// maxReference is the longest a payment's reference may be, in bytes: room
// for a check's number and a line about it.
const maxReference = 200

// maxAmount is the most a payment can be: ten billion in major units, in
// minor units of a currency with two places, which is what the most an
// invoice comes to is too.
const maxAmount int64 = 1_000_000_000_000

// Input is a payment as staff record it: who it came from, how much, on
// which day and how, and what it pays.
type Input struct {
	// Customer is the slug of the customer it came from.
	Customer string
	// Amount is what came in, in minor units of the customer's currency.
	Amount int64
	// ReceivedOn is the day it came in, as 2006-01-02; "" is today, where
	// the business is.
	ReceivedOn string
	// Method is how it came, one of models.MethodsByHand, and Reference what
	// staff write with it, such as the check's number.
	Method    string
	Reference string
	// Invoices are the open invoices it pays, and how much goes to each,
	// which come to no more than the amount between them; none, when all of
	// it is kept as account credit, or given back.
	Invoices []Apply
	// LeftOver is what is done with what of the amount goes to no invoice,
	// which must be said when anything does: LeftCredit keeps it as the
	// customer's account credit, and LeftGiveBack marks it to give back.
	LeftOver string
	// EmailReceipt sends its receipt to every address the customer's
	// invoices go to, as it is recorded.
	EmailReceipt bool
	// Fields is what it holds in the business's own fields on payments, by
	// variable (services/customfields).
	Fields customfields.Entered
}

// What staff may say becomes of what of a payment goes to no invoice:
// LeftCredit keeps it as the customer's account credit, which comes off
// their next invoice, and LeftGiveBack marks it to give back, which lists it
// under Refunds until a refund takes it.
const (
	LeftCredit   = models.LeftCredit
	LeftGiveBack = models.LeftGiveBack
)

// Apply is how much of a payment goes to one invoice, by its number.
type Apply struct {
	Number string
	Amount int64
}

// Record records a payment that came some other way than through a payment
// provider, shared between the customer's open invoices as in says. Each
// invoice is owed that much less, and one paid in full is paid. The payment
// takes the next number of its own count; nothing is recorded, and no number
// is used, when anything about it is refused.
//
// No invoice may be paid more than it is owed. What the invoices do not take
// is kept as the customer's account credit, or marked to give back, as in
// says, and the payment is then in the customer's currency when it pays no
// invoice. What it holds in the business's own fields is kept with it, and a
// field required of it left empty refuses it, naming the field and why it is
// required, as a send refuses an invoice. Its receipt is emailed in the same
// transaction when in says, so that a payment recorded is never without the
// receipt it was recorded with, nor a receipt sent for one that was not.
func (s *Service) Record(ctx context.Context, by audit.Actor, in Input) (*Found, error) {
	p, err := s.payment(in)
	if err != nil {
		return nil, err
	}
	p.RecordedBy = utils.Truncate(by.Name, 255)
	shares, err := sharesOf(in.Invoices)
	if err != nil {
		return nil, err
	}
	if in.LeftOver != "" && in.LeftOver != LeftCredit && in.LeftOver != LeftGiveBack {
		return nil, invalid("left_over", "Keep what is left over as account credit, or mark it to give back.")
	}
	var out *Found
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var c models.Customer
		err := tx.WithContext(ctx).Where("slug = ?", strings.TrimSpace(in.Customer)).Take(&c).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return invalid("customer", "There is no such customer. Choose one from the list.")
		}
		if err != nil {
			return fmt.Errorf("find the customer: %w", err)
		}
		invs, err := lockedOpen(ctx, tx, c, shares)
		if err != nil {
			return err
		}
		// The customer is read again, locked, after their invoices, as a
		// failed email sent again locks them after its invoice. A change of
		// the currency they are billed in then waits for the payment, and
		// is refused once it is in, or the payment waits for the change and
		// keeps its credit in the new one: never in one they are no longer
		// billed in.
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&c, c.ID).Error; err != nil {
			return fmt.Errorf("lock the customer: %w", err)
		}
		currency, err := fits(c, p.Amount, in.LeftOver, invs, shares)
		if err != nil {
			return err
		}
		n, err := s.counters.Issue(ctx, tx, models.CounterPayment)
		if err != nil {
			return err
		}
		now := s.now()
		p.Number, p.CustomerID, p.Currency, p.CreatedAt, p.UpdatedAt = n.Text, c.ID, currency, now, now
		p.Unapplied = p.Amount - sumOf(shares)
		if p.Unapplied > 0 {
			p.LeftOver = in.LeftOver
		}
		if p.LeftOver == LeftGiveBack {
			p.GiveBack = p.Unapplied
		}
		if err := tx.WithContext(ctx).Create(&p).Error; err != nil {
			return fmt.Errorf("record the payment: %w", err)
		}
		// The fields are kept by the payment's key, so they follow it; a
		// refusal of them takes the payment and its number back with them.
		if _, err := customfields.Set(ctx, tx, models.FieldOnPayment, p.ID, in.Fields, now); err != nil {
			return err
		}
		if err := customfields.Missing(ctx, tx, models.FieldOnPayment, p.ID, c); err != nil {
			return err
		}
		paid, err := pay(ctx, tx, p, invs, shares, now)
		if err != nil {
			return err
		}
		details := map[string]any{
			"number": p.Number, "customer": c.Name, "amount": p.Amount, "currency": p.Currency,
			"method": p.Method, "reference": p.Reference, "received_on": p.ReceivedOn, "invoices": paid,
		}
		switch {
		case p.GiveBack > 0:
			details["give_back"] = p.GiveBack
		case p.Unapplied > 0:
			details["credit"] = p.Unapplied
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionRecorded, About: audit.Payment(p.ID, c.ID), Details: details,
		}); err != nil {
			return err
		}
		if in.EmailReceipt {
			if err := s.mailReceipt(ctx, tx, p, c, invs, shares); err != nil {
				return err
			}
		}
		// Read back through the transaction, as the payment's page reads it:
		// what recording answers is then what the page says, to the
		// precision the database keeps its times in, and a payment recorded
		// is never answered as one that failed, and recorded again.
		var kept models.Payment
		if err := tx.WithContext(ctx).Take(&kept, p.ID).Error; err != nil {
			return fmt.Errorf("read back the payment: %w", err)
		}
		out, err = s.with(ctx, tx, kept)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("payment recorded", "payment", out.Payment.ID, "number", out.Payment.Number,
		"customer", out.Payment.CustomerID, "by", by.Name)
	return out, nil
}

// payment is what in says of the payment itself, checked: how much, on which
// day, how and with what reference.
func (s *Service) payment(in Input) (models.Payment, error) {
	p := models.Payment{Status: models.PaymentSucceeded, Method: strings.TrimSpace(in.Method), Amount: in.Amount}
	if !slices.Contains(models.MethodsByHand, p.Method) {
		return p, invalid("method", "Choose how it came: a check, a bank transfer, cash or some other way.")
	}
	switch {
	case p.Amount <= 0:
		return p, invalid("amount", "Type the amount received.")
	case p.Amount > maxAmount:
		return p, invalid("amount", "That is more than a payment can be.")
	}
	today := s.Today()
	p.ReceivedOn = strings.TrimSpace(in.ReceivedOn)
	if p.ReceivedOn == "" {
		p.ReceivedOn = today
	}
	if _, err := time.Parse(time.DateOnly, p.ReceivedOn); err != nil {
		return p, invalid("received_on", "That is not a day.")
	}
	if p.ReceivedOn > today {
		return p, invalid("received_on", "That day has not come yet.")
	}
	p.Reference = strings.Join(strings.Fields(in.Reference), " ")
	switch {
	case !utf8.ValidString(p.Reference):
		return p, invalid("reference", "That is not text.")
	case len(p.Reference) > maxReference:
		return p, invalid("reference", "That is too long: %d characters at most.", maxReference)
	}
	return p, nil
}

// sharesOf is how much goes to each invoice, by its number, in the order
// given: each invoice once, and each given more than nothing.
func sharesOf(list []Apply) ([]Apply, error) {
	out := make([]Apply, 0, len(list))
	for _, a := range list {
		a.Number = strings.TrimSpace(a.Number)
		switch {
		case slices.ContainsFunc(out, func(b Apply) bool { return b.Number == a.Number }):
			return nil, invalid("invoices", "%s is listed twice.", a.Number)
		case a.Amount <= 0:
			return nil, invalid("invoices", "Apply more than nothing to %s, or untick it.", a.Number)
		}
		out = append(out, a)
	}
	return out, nil
}

// sumOf is what shares come to.
func sumOf(shares []Apply) int64 {
	var out int64
	for _, a := range shares {
		out += a.Amount
	}
	return out
}

// lockedOpen is the invoices the shares go to, in their order, each one of
// customer c's open invoices, locked for the rest of tx: a payment recorded
// at the same moment waits to see what this one leaves owed.
func lockedOpen(ctx context.Context, tx *gorm.DB, c models.Customer, shares []Apply) ([]models.Invoice, error) {
	if len(shares) == 0 {
		return nil, nil
	}
	numbers := make([]string, len(shares))
	for i, a := range shares {
		numbers[i] = a.Number
	}
	var found []models.Invoice
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("customer_id = ? AND number IN ?", c.ID, numbers).
		Order("id").Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the invoices it pays: %w", err)
	}
	out := make([]models.Invoice, len(shares))
	for i, a := range shares {
		at := slices.IndexFunc(found, func(inv models.Invoice) bool { return *inv.Number == a.Number })
		if at < 0 || found[at].Status != models.InvoiceDue {
			return nil, invalid("invoices", "%s is not one of %s's open invoices.", a.Number, c.Name)
		}
		out[i] = found[at]
	}
	return out, nil
}

// fits refuses shares that the amount and the invoices cannot hold, and
// is the currency the payment is in: its invoices', or with none, customer
// c's. None of the invoices is paid more than can be paid of it, which
// leaves out what a bank payment still clearing brings it, and they take no
// more than the amount between them. What they leave of it goes to no
// invoice, which is refused unless leftOver says what becomes of it: kept as
// c's account credit, only in the currency c is billed in, which is what
// their credit is counted in, or marked to give back, in any.
func fits(c models.Customer, amount int64, leftOver string, invs []models.Invoice, shares []Apply) (string, error) {
	currency := c.Currency
	if len(invs) > 0 {
		currency = invs[0].Currency
	}
	var applied int64
	for i, inv := range invs {
		if inv.Currency != currency {
			return "", invalid("invoices", "%s is in %s and %s in %s: a payment is in one currency.",
				*invs[0].Number, invs[0].Currency, *inv.Number, inv.Currency)
		}
		if shares[i].Amount > inv.Payable() && inv.AmountClearing > 0 {
			return "", invalid("invoices", "%s is owed %s, and a bank payment of %s towards it is clearing, so no more "+
				"than %s can go to it.", *inv.Number, utils.Amount(inv.Balance(), inv.Currency),
				utils.Amount(inv.AmountClearing, inv.Currency), utils.Amount(inv.Payable(), inv.Currency))
		}
		if shares[i].Amount > inv.Payable() {
			return "", invalid("invoices", "%s is owed %s, so no more than that can go to it.",
				*inv.Number, utils.Amount(inv.Balance(), inv.Currency))
		}
		applied += shares[i].Amount
	}
	switch {
	case applied > amount:
		return "", invalid("invoices", "That applies %s, more than the %s received.",
			utils.Amount(applied, currency), utils.Amount(amount, currency))
	case applied == amount:
		return currency, nil
	case leftOver == "" && len(invs) == 0:
		return "", invalid("invoices", "Choose the invoices it pays, keep it as account credit, or mark it to give "+
			"back.")
	case leftOver == "":
		return "", invalid("left_over", "%s of the %s received goes to no invoice: keep it as account credit, mark "+
			"it to give back, or apply it to %s's invoices.", utils.Amount(amount-applied, currency),
			utils.Amount(amount, currency), c.Name)
	case leftOver == LeftCredit && currency != c.Currency:
		return "", invalid("left_over", "%s is billed in %s now, so what is left of a payment in %s cannot be kept "+
			"as their account credit. Apply all of it to the invoices, or mark what is left to give back.", c.Name,
			c.Currency, currency)
	}
	return currency, nil
}

// pay writes what payment p paid, through tx: a share of it for each
// invoice, and each invoice's paid amount raised by its share, an invoice
// paid in full then paid. It is what the trail says of each invoice: its
// number, how much went to it, and whether that paid it.
func pay(ctx context.Context, tx *gorm.DB, p models.Payment, invs []models.Invoice, shares []Apply,
	now time.Time) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(invs))
	for i, inv := range invs {
		share := models.PaymentAllocation{PaymentID: p.ID, InvoiceID: inv.ID, Amount: shares[i].Amount}
		if err := tx.WithContext(ctx).Create(&share).Error; err != nil {
			return nil, fmt.Errorf("record what the payment paid: %w", err)
		}
		full, err := paidMore(ctx, tx, inv, share.Amount, map[string]any{"updated_at": now})
		if err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"number": *inv.Number, "amount": share.Amount, "paid": full})
	}
	return out, nil
}

// paidMore raises what inv was paid by amount, through tx, with changes
// besides, and marks it paid when that leaves it owing nothing, on the day
// the last of its money came in. It reports whether it did.
func paidMore(ctx context.Context, tx *gorm.DB, inv models.Invoice, amount int64, changes map[string]any,
) (bool, error) {
	changes["amount_paid"] = inv.AmountPaid + amount
	full := inv.AmountPaid+amount == inv.Total
	if full {
		day, err := PaidInFullOn(ctx, tx, inv)
		if err != nil {
			return false, err
		}
		changes["status"], changes["paid_on"] = models.InvoicePaid, day
	}
	if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(changes).Error; err != nil {
		return false, fmt.Errorf("mark %s paid: %w", *inv.Number, err)
	}
	return full, nil
}

// PaidInFullOn is the day the last of inv's money came in, through tx: the
// latest day any payment towards it was received, or cleared for a bank
// payment, or any account credit was applied to it, a payment's or a credit
// note's, the one just recorded among them. That is not always the one just
// recorded: a check that came before another already recorded, but was
// entered after it, left the invoice owing nothing only once the other had
// come in too. An invoice credit alone paid has no payment's day. An
// import of payments marks the invoices they pay paid by it, as recording
// them does.
func PaidInFullOn(ctx context.Context, tx *gorm.DB, inv models.Invoice) (string, error) {
	var paid, credited string
	err := tx.WithContext(ctx).Model(&models.PaymentAllocation{}).
		Joins("JOIN payments ON payments.id = payment_allocations.payment_id").
		Where("payment_allocations.invoice_id = ? AND payments.status IN ?", inv.ID, collected).
		Select("COALESCE(MAX(CASE WHEN payment_allocations.applied_on <> '' THEN payment_allocations.applied_on ELSE " +
			inOn + " END), '')").Scan(&paid).Error
	if err != nil {
		return "", fmt.Errorf("find the day %s was paid: %w", *inv.Number, err)
	}
	if err := tx.WithContext(ctx).Model(&models.CreditNoteAllocation{}).Where("invoice_id = ?", inv.ID).
		Select("COALESCE(MAX(applied_on), '')").Scan(&credited).Error; err != nil {
		return "", fmt.Errorf("find the day credit notes paid %s: %w", *inv.Number, err)
	}
	return max(paid, credited), nil
}

// inOn is the day a payment's money came in, as SQL reads it from the row: the
// day a bank payment cleared, and the day any other was received.
const inOn = "CASE WHEN payments.cleared_on <> '' THEN payments.cleared_on ELSE payments.received_on END"

// invalid is a refusal of the field named, which the page shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}
