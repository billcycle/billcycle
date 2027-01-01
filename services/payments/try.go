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
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// Choice is what a customer chose on the Pay page: the open invoices they
// pay, how much of what those owe, and the way they pay.
type Choice struct {
	// Invoices are the numbers of the open invoices chosen.
	Invoices []string
	// Amount is what is paid towards them, in minor units of the customer's
	// currency: all they owe, or a part of it where Settings › Payments
	// allows one. 0 is all they owe.
	Amount int64
	// Method is models.MethodCard or models.MethodBankAccount.
	Method string
}

// Start writes down a try at paying what customer c chose, before the
// payment provider is asked, and returns it: its reference is what the
// provider is asked with, and what it asks for is worked out here, the fee
// from Settings › Payments, never taken from the browser.
//
// What is chosen is checked as the Pay page checks it: open invoices of c's,
// in one currency; all that they owe, or a part no less than Settings ›
// Payments' least and no more than they owe, where it allows parts; and a
// way to pay that it offers for their currency, a bank account only for US
// dollars. Each invoice has its say too: a way staff turned off for one of
// them pays none of them (models.Invoice.Takes), whoever pays, and none is
// paid in part while one is to be paid all at once (models.Invoice.PartsOff).
// What they owe leaves out what bank payments still clearing bring
// the invoices (models.Invoice.Payable), and an invoice they bring all of is
// refused. The amount is shared out among the invoices soonest due first,
// each up to what can be paid of it, as the page's summary showed it. Nothing
// is written when anything is refused, nor while the provider the way to pay
// goes through takes no payments.
//
// An invoice has one payment on its way at a time, so that it is never paid
// twice: the try is refused while another at any of the invoices is being
// asked of its provider, and one left waiting for its customer's approval is
// called off first (onceClear).
func (s *Service) Start(ctx context.Context, c models.Customer, in Choice) (models.PaymentTry, error) {
	try, _, err := s.start(ctx, c, in, nil, "")
	return try, err
}

// start is Start, which also says the numbers of the invoices the try is
// for, the soonest due first: what the provider is told it is for. staff is
// the member of staff who charges the customer's saved card or bank account
// with it, which the try keeps (models.PaymentTry.ChargedBy); nil for a try
// the customer makes. through is where the customer pays from, which the try
// keeps too (models.PaymentTry.Through); "" when staff charge it.
func (s *Service) start(ctx context.Context, c models.Customer, in Choice, staff *audit.Actor, through string,
) (models.PaymentTry, []string, error) {
	var try models.PaymentTry
	var numbers []string
	// The fee is worked out as c pays it, none while their fees are waived.
	pay := s.paymentsFor(c)
	method := strings.TrimSpace(in.Method)
	online := s.through(method)
	switch {
	case !offers(pay, method):
		return try, nil, invalid("method", "Choose a way to pay that is offered.")
	case !ready(online):
		return try, nil, apierr.Unavailable("Payments can't be taken online just now. Try again later.")
	}
	asked, err := chosen(in.Invoices)
	if err != nil {
		return try, nil, err
	}
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).Where("customer_id = ? AND number IN ?", c.ID, asked).
		Pluck("id", &ids).Error; err != nil {
		return try, nil, fmt.Errorf("find the invoices chosen: %w", err)
	}
	var waiting []onItsWay
	write := func(tx *gorm.DB) error {
		waiting = nil
		// The invoices are locked before anything else is read, as a try is
		// (lockTry), so that of two payments at once the second sees the
		// first; and by their IDs, as every payment locks them (lockedFor).
		var open []models.Invoice
		if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id IN ? AND status = ?", ids, models.InvoiceDue).
			Order("id").Find(&open).Error; err != nil {
			return fmt.Errorf("lock the invoices chosen: %w", err)
		}
		slices.SortStableFunc(open, func(a, b models.Invoice) int { return strings.Compare(a.DueOn, b.DueOn) })
		if err := allOpen(asked, open); err != nil {
			return err
		}
		var owed int64
		parts := pay.PartPayments
		for i := range open {
			if open[i].Currency != open[0].Currency {
				return invalid("invoices", "%s and %s are in different currencies: pay them one at a time.",
					*open[0].Number, *open[i].Number)
			}
			// What a bank payment still clearing brings an invoice is not
			// asked for again: until the bank answers, it is all that is due.
			if open[i].Payable() == 0 {
				return invalid("invoices", "A bank payment is clearing for all %s owes, so nothing more is due on it.",
					*open[i].Number)
			}
			if !open[i].Takes(method) {
				return invalid("method", "%s can't be paid %s. Choose another way to pay it.", *open[i].Number, waySaid(method))
			}
			owed += open[i].Payable()
			parts = parts && !open[i].PartsOff
		}
		if !offered(pay, method, open[0].Currency) {
			if method == models.MethodPayPal {
				return invalid("method", "PayPal can't pay invoices in %s.", open[0].Currency)
			}
			return invalid("method", "A bank account can pay only invoices in US dollars.")
		}
		amount, err := partOf(in.Amount, owed, int64(pay.PartPaymentLeast), parts, open[0].Currency)
		if err != nil {
			return err
		}
		others, err := unsettled(ctx, tx, ids)
		if err != nil {
			return err
		}
		now := s.now()
		busy, left := inTheWay(others, now, 0)
		switch {
		case busy != nil:
			return beingPaid(busy.Invoice)
		case len(left) > 0:
			waiting = left
			return nil
		}
		fee := FeeFor(pay, method, amount)
		rate, fixed := FeeTermsFor(pay, method)
		try = models.PaymentTry{
			Reference: utils.NewToken(), CustomerID: c.ID, Status: models.TryStarted, Method: method,
			Amount: amount, Fee: fee, FeeRate: rate, FeeFixed: fixed, Currency: open[0].Currency,
			Provider: online.Name(), CreatedAt: now, UpdatedAt: now, Through: through,
		}
		if staff != nil {
			try.ChargedBy, try.ChargedByID = utils.Truncate(staff.Name, 255), staff.ID
		}
		if err := tx.WithContext(ctx).Create(&try).Error; err != nil {
			return fmt.Errorf("write the try down: %w", err)
		}
		rest := amount
		numbers = numbers[:0]
		for i := range open {
			share := min(rest, open[i].Payable())
			if share == 0 {
				break
			}
			row := models.PaymentTryInvoice{TryID: try.ID, InvoiceID: open[i].ID, Amount: share}
			if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
				return fmt.Errorf("write down what the try is for: %w", err)
			}
			numbers = append(numbers, *open[i].Number)
			rest -= share
		}
		return nil
	}
	if err := s.onceClear(ctx, func() ([]onItsWay, error) {
		err := db.WithTx(ctx, s.db, db.DefaultRetries, write)
		return waiting, err
	}); err != nil {
		return models.PaymentTry{}, nil, err
	}
	s.log.Info("payment try started", "try", try.ID, "customer", c.ID, "method", try.Method,
		"amount", try.Amount, "fee", try.Fee)
	return try, numbers, nil
}

// waySaid is how a refusal says an invoice is not paid by method, a way to pay
// online.
func waySaid(method string) apierr.Phrase {
	switch method {
	case models.MethodBankAccount:
		return "from a bank account"
	case models.MethodPayPal:
		return "with PayPal"
	}
	return "by card"
}

// chosen is the invoices' numbers, each once: none chosen, or one twice, is
// refused.
func chosen(list []string) ([]string, error) {
	if len(list) == 0 {
		return nil, invalid("invoices", "Choose the invoices you're paying.")
	}
	out := make([]string, 0, len(list))
	for _, n := range list {
		n = strings.TrimSpace(n)
		if slices.Contains(out, n) {
			return nil, invalid("invoices", "%s is chosen twice.", n)
		}
		out = append(out, n)
	}
	return out, nil
}

// allOpen refuses numbers that are not all among open, the customer's open
// invoices found by them, naming the first that is not.
func allOpen(numbers []string, open []models.Invoice) error {
	for _, n := range numbers {
		if !slices.ContainsFunc(open, func(inv models.Invoice) bool { return *inv.Number == n }) {
			return invalid("invoices", "%s is not one of your open invoices.", n)
		}
	}
	return nil
}

// partOf is how much of owed is paid when amount is asked for: all of it
// for 0 or for owed itself, or a part where parts are allowed, no less than
// least and no more than owed.
func partOf(amount, owed, least int64, parts bool, currency string) (int64, error) {
	switch {
	case amount == 0 || amount == owed:
		return owed, nil
	case amount < 0:
		return 0, invalid("amount", "Type the amount you're paying.")
	case amount > owed:
		return 0, invalid("amount", "That is more than the %s owed.", utils.Amount(owed, currency))
	case !parts:
		return 0, invalid("amount", "Pay all of the %s owed.", utils.Amount(owed, currency))
	case amount < least:
		return 0, invalid("amount", "Pay at least %s.", utils.Amount(least, currency))
	}
	return amount, nil
}
