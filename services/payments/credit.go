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
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// A customer's account credit is what of their payments went to no invoice:
// money that came to more than the invoices it was for owed, or that came for
// an invoice something else paid meanwhile. It is held on the payments
// themselves (models.Payment.Unapplied), and spent from them, the oldest
// first, each giving a share of itself to the invoice it pays, marked as
// credit and dated the day it was applied. An invoice paid so is paid as by
// any payment, and the sheet prints what credit paid of it apart
// (models.Invoice.AmountCredit). What of a payment staff marked to give back
// as they recorded it (models.Payment.GiveBack) is not credit: it waits for a
// refund to take it.

// ActionCreditApplied is the trail's word for account credit applied to an
// invoice: by staff, from the invoice's page; by the customer, from the
// portal; or on its own, as the invoice was sent.
const ActionCreditApplied = "payments.credit_applied"

// How account credit came to be applied, as the trail's entry says it: by
// staff (CreditByStaff), by the customer's contact in the portal
// (CreditByCustomer), or as the invoice was sent (CreditAtSend).
const (
	CreditByStaff    = "staff"
	CreditByCustomer = "customer"
	CreditAtSend     = "sent"
)

// Credit is a customer's account credit: how much they have, in the currency
// they are billed in, and the payments it is held on, the oldest first, the
// order it is spent in.
type Credit struct {
	Amount   int64
	Currency string
	On       []models.Payment
}

// Credit is the account credit of the customer whose slug is slug, archived
// or not, as their page and their invoices' show it.
func (s *Service) Credit(ctx context.Context, slug string) (*Credit, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	return s.CreditOf(ctx, c)
}

// CreditOf is the account credit of customer c.
func (s *Service) CreditOf(ctx context.Context, c models.Customer) (*Credit, error) {
	return creditOf(ctx, s.db, c, false)
}

// Spendable is how much account credit customer c has, in the currency they
// are billed in: what would come off an invoice of theirs sent now, up to
// what it comes to.
func (s *Service) Spendable(ctx context.Context, c models.Customer) (int64, error) {
	credit, err := s.CreditOf(ctx, c)
	if err != nil {
		return 0, err
	}
	return credit.Amount, nil
}

// CreditSent applies what it can of customer c's account credit to inv, an
// invoice of theirs just sent, through tx, the send's transaction, as by
// sent it: as much as inv owes, so that an invoice is never sent asking for
// money the customer has paid already. None is applied to an invoice in a
// currency the credit is not in. It is how much was applied.
func (s *Service) CreditSent(ctx context.Context, tx *gorm.DB, by audit.Actor, inv models.Invoice, c models.Customer) (int64, error) {
	credit, err := creditOf(ctx, tx, c, true)
	if err != nil {
		return 0, err
	}
	amount := min(credit.Amount, inv.Payable())
	if amount <= 0 || inv.Currency != credit.Currency {
		return 0, nil
	}
	if err := s.useCredit(ctx, tx, by, inv, c, credit, amount, CreditAtSend); err != nil {
		return 0, err
	}
	return amount, nil
}

// creditOf is customer c's account credit, read through tx, the payments it
// is held on locked for the rest of tx when lock says, so that what is
// spent of it is what is there. Only payments in the currency c is billed in
// count: nothing is ever converted. What of each is marked to give back is
// left out.
func creditOf(ctx context.Context, tx *gorm.DB, c models.Customer, lock bool) (*Credit, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = db.LockForUpdate(q)
	}
	out := &Credit{Currency: c.Currency, On: []models.Payment{}}
	if err := q.Where("customer_id = ? AND currency = ? AND status IN ? AND unapplied > give_back", c.ID,
		c.Currency, models.HoldingCredit).
		Order("received_on").Order("id").Find(&out.On).Error; err != nil {
		return nil, fmt.Errorf("find %s's account credit: %w", c.Name, err)
	}
	for _, p := range out.On {
		out.Amount += p.Credit()
	}
	return out, nil
}

// ApplyCredit applies amount of the account credit of the customer whose
// invoice is numbered number to it, as by applies it from the invoice's page:
// no more than they have, nor than can be paid of the invoice now, which
// leaves out what a bank payment still clearing brings it. It is the invoice
// as it stands after.
func (s *Service) ApplyCredit(ctx context.Context, by audit.Actor, number string, amount int64) (*models.Invoice, error) {
	number = strings.TrimSpace(number)
	if amount <= 0 {
		return nil, invalid("amount", "Type how much of the credit to apply.")
	}
	var out models.Invoice
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var inv models.Invoice
		err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ?", number).Take(&inv).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apierr.NotFound("There is no invoice %s.", number)
		}
		if err != nil {
			return fmt.Errorf("find the invoice: %w", err)
		}
		if inv.Status != models.InvoiceDue {
			return apierr.Conflict("%s is not owed, so no credit can be applied to it.", number)
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		credit, err := creditOf(ctx, tx, c, true)
		if err != nil {
			return err
		}
		switch {
		case credit.Amount == 0 || inv.Currency != credit.Currency:
			return apierr.Conflict("%s has no account credit to apply to %s.", c.Name, number)
		case amount > credit.Amount:
			return invalid("amount", "%s has %s of credit, so no more than that can be applied.",
				c.Name, utils.Money(credit.Amount, credit.Currency))
		case amount > inv.Payable() && inv.AmountClearing > 0:
			return invalid("amount", "%s is owed %s, and a bank payment of %s towards it is clearing, so no more "+
				"than %s can be applied.", number, utils.Money(inv.Balance(), inv.Currency),
				utils.Money(inv.AmountClearing, inv.Currency), utils.Money(inv.Payable(), inv.Currency))
		case amount > inv.Payable():
			return invalid("amount", "%s is owed %s, so no more than that can be applied.",
				number, utils.Money(inv.Balance(), inv.Currency))
		}
		if err := s.useCredit(ctx, tx, by, inv, c, credit, amount, CreditByStaff); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Take(&out, inv.ID).Error; err != nil {
			return fmt.Errorf("read back the invoice: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("account credit applied", "invoice", number, "amount", amount, "by", by.Name)
	return &out, nil
}

// UseCredit applies customer c's account credit to their invoice numbered
// number, as by, their contact, uses it from the portal: as much of it as
// pays what can be paid of the invoice now, which leaves out what a bank
// payment still clearing brings it, the rest staying for a later invoice.
// The customer chooses no amount, as the portal offers none: what the
// button says is what it does. Only an invoice of theirs takes it, and only
// while it is owed; any other number is not found, whoever's it is, as the
// portal's invoice pages say, so that a customer learns nothing of anybody
// else's invoices. It is the invoice as it stands after, and how much of the
// credit went to it.
func (s *Service) UseCredit(ctx context.Context, by audit.Actor, c models.Customer, number string,
) (*models.Invoice, int64, error) {
	number = strings.TrimSpace(number)
	if number == "" {
		return nil, 0, invalid("invoice", "Choose the invoice to use your credit on.")
	}
	var out models.Invoice
	var used int64
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var inv models.Invoice
		err := db.LockForUpdate(tx.WithContext(ctx)).
			Where("number = ? AND customer_id = ? AND status <> ?", number, c.ID, models.InvoiceVoid).Take(&inv).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apierr.NotFound("There is no invoice %s.", number)
		}
		if err != nil {
			return fmt.Errorf("find the invoice: %w", err)
		}
		if inv.Status != models.InvoiceDue {
			return apierr.Conflict("%s is paid, so your credit stays for a later invoice.", number)
		}
		credit, err := creditOf(ctx, tx, c, true)
		if err != nil {
			return err
		}
		used = min(credit.Amount, inv.Payable())
		switch {
		case credit.Amount == 0 || inv.Currency != credit.Currency:
			return apierr.Conflict("You have no account credit to use on %s.", number)
		case used == 0:
			return apierr.Conflict("A bank payment towards %s is clearing, so nothing more can be paid of it now.",
				number)
		}
		if err := s.useCredit(ctx, tx, by, inv, c, credit, used, CreditByCustomer); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Take(&out, inv.ID).Error; err != nil {
			return fmt.Errorf("read back the invoice: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	s.log.Info("account credit used", "invoice", number, "amount", used, "customer", c.Name)
	return &out, used, nil
}

// useCredit spends amount of customer c's credit on inv, through tx, as by
// applies it, how saying whether staff or the customer applied it, or it
// came off as inv was sent: from the payments it is held on, the oldest
// first, each giving inv a share of itself, marked as credit, dated today and
// now and named for whoever applied it, and holding that much less; inv paid
// that much more, paid in full when that leaves it owing nothing, and what
// credit paid of it raised as much; and the trail's entry, about inv, which
// says what credit was left after.
func (s *Service) useCredit(ctx context.Context, tx *gorm.DB, by audit.Actor, inv models.Invoice, c models.Customer,
	credit *Credit, amount int64, how string,
) error {
	now, today := s.now(), s.Today()
	from := make([]map[string]any, 0, len(credit.On))
	rest := amount
	for _, p := range credit.On {
		if rest == 0 {
			break
		}
		take := min(rest, p.Credit())
		share := models.PaymentAllocation{
			PaymentID: p.ID, InvoiceID: inv.ID, Amount: take, FromCredit: true, AppliedOn: today, AppliedAt: &now,
			AppliedBy: utils.Truncate(by.Name, 255),
		}
		if err := tx.WithContext(ctx).Create(&share).Error; err != nil {
			return fmt.Errorf("record the credit %s applied: %w", p.Number, err)
		}
		if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
			Updates(map[string]any{"unapplied": p.Unapplied - take, "updated_at": now}).Error; err != nil {
			return fmt.Errorf("spend the credit %s holds: %w", p.Number, err)
		}
		from = append(from, map[string]any{"number": p.Number, "amount": take})
		rest -= take
	}
	full, err := paidMore(ctx, tx, inv, amount, map[string]any{
		"amount_credit": inv.AmountCredit + amount, "updated_at": now,
	})
	if err != nil {
		return err
	}
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionCreditApplied, About: audit.Invoice(inv.ID, c.ID),
		Details: map[string]any{
			"number": numberOf(inv), "customer": c.Name, "amount": amount, "currency": inv.Currency, "from": from,
			"paid": full, "left": credit.Amount - amount, "how": how,
		},
	})
}
