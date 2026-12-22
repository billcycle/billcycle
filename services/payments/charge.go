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
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// Kept is a customer's saved cards, bank accounts and PayPal account as
// staff see them, on the customer's page and on an invoice of theirs: the
// customer; what charging a saved one offers them (ToPay, with nothing to
// pay), which says whether the card provider takes payments now, the ways
// Settings › Payments offers in their currency, PayPal among them only while
// PayPal takes payments, and the fee of each; whether they may save a PayPal
// account now (canSavePayPal), which staff are told as they are told who
// adds one; and the methods themselves, the newest first, each still a way
// offered or not, as one no longer offered is still theirs for staff to
// remove.
type Kept struct {
	Customer models.Customer
	Offer    *ToPay
	PayPal   bool
	Saved    []models.PaymentMethod
}

// Kept is the saved cards, bank accounts and PayPal account of the customer
// whose slug is slug.
func (s *Service) Kept(ctx context.Context, slug string) (*Kept, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	saved, err := s.Methods(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	currency := s.currencyOf(c)
	return &Kept{Customer: c, Offer: s.payable(c, currency), PayPal: s.canSavePayPal(currency), Saved: saved}, nil
}

// RemoveKept takes the saved card or bank account with id off the customer
// whose slug is slug, and off their customer at the payment provider, as by,
// a member of staff, removed it (RemoveMethod). Only the customer adds one,
// in the portal.
func (s *Service) RemoveKept(ctx context.Context, by audit.Actor, slug string, id uint64) error {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return err
	}
	return s.RemoveMethod(ctx, by, c, id)
}

// customerBySlug is the customer whose slug is slug, archived or not.
func (s *Service) customerBySlug(ctx context.Context, slug string) (models.Customer, error) {
	var c models.Customer
	err := s.db.WithContext(ctx).Where("slug = ?", strings.TrimSpace(slug)).Take(&c).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return c, apierr.NotFound("There is no customer %q.", slug)
	case err != nil:
		return c, fmt.Errorf("find the customer: %w", err)
	}
	return c, nil
}

// ChargeChoice is a charge to a customer's saved card, bank account or
// PayPal account, as staff make it from an invoice's page.
type ChargeChoice struct {
	// Method is the ID of the customer's saved card, bank account or PayPal
	// account.
	Method uint64
	// Agreed is staff's word that the customer agreed to the charge, by
	// phone or in writing, which they tick. The provider treats a charge the
	// customer did not agree to as unauthorized, and their bank takes the
	// money back when they dispute it.
	Agreed bool
}

// Charge charges a customer's saved card, bank account or PayPal account
// (in) for all that the invoice numbered number still owes, as by, a member
// of staff, with the customer's agreement: the try is written down as by's
// (start), the provider that keeps the method is asked for the money with
// nobody there to approve it (provider.Request.OffSession), as autopay asks,
// and what it answers is landed as a payment the customer makes online is
// (land), as by's however it lands. A card and a PayPal account carry the
// fee Settings › Payments sets for each, and the receipt goes to every
// address the customer's invoices go to; a bank account's payment is pending
// from the moment it starts, clearing until the bank confirms it.
//
// A charge whose agreement was not ticked is refused, and so is an invoice
// not open, a method not the customer's, or one Settings › Payments no
// longer offers for the invoice. A card the bank declined is refused in its
// words (apierr.PaymentFailed), as is a PayPal account PayPal declined, and
// so is one whose bank or PayPal wants the customer to approve the payment,
// in BillCycle's words, as nobody here can
// (provider.CodeAuthenticationRequired): they pay the invoice themselves.
// Nothing is charged either way, and the try keeps why.
// Declines are not counted against the customer, as a customer's own are
// (tryCard): staff try one card, once, not card numbers.
func (s *Service) Charge(ctx context.Context, by audit.Actor, number string, in ChargeChoice) (*Outcome, error) {
	if !in.Agreed {
		return nil, invalid("agreed", "Tick that the customer agreed to this charge.")
	}
	inv, err := s.openInvoice(ctx, number)
	if err != nil {
		return nil, err
	}
	var c models.Customer
	if err := s.db.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the customer of %s: %w", number, err)
	}
	m, err := s.Method(ctx, c.ID, in.Method)
	if err != nil {
		return nil, err
	}
	if pay := s.settings.Current().Payments; !offers(pay, m.Kind) {
		return nil, invalid("method", "%s", notOffered(m.Kind))
	}
	try, numbers, err := s.start(ctx, c, Choice{Invoices: []string{*inv.Number}, Method: m.Kind}, &by, "")
	if err != nil {
		return nil, err
	}
	// The try went through its way's provider, which start found taking
	// payments.
	res, err := s.through(try.Method).Pay(ctx, provider.Request{
		Reference: try.Reference, Customer: m.ProviderCustomer, PaymentMethod: m.ProviderMethod, OffSession: true,
		Method: try.Method, Amount: try.Gross(), Currency: try.Currency, Description: describe(numbers),
	})
	if err != nil {
		refusal := s.unanswered(ctx, try, err)
		if errors.Is(err, provider.ErrNotFound) {
			// Taken off its customer at the provider, or the business's
			// PayPal account, whose event will take it off the list too.
			if m.Kind == models.MethodPayPal {
				return nil, apierr.Conflict("That PayPal account is no longer saved.").Wrap(err)
			}
			return nil, apierr.Conflict("That card or bank account is no longer saved.").Wrap(err)
		}
		return nil, refusal
	}
	return s.land(ctx, by, try.ID, res)
}

// openInvoice is the sent invoice numbered number, which must be open: one
// paid in full or void has nothing to charge, and is a conflict.
func (s *Service) openInvoice(ctx context.Context, number string) (models.Invoice, error) {
	var inv models.Invoice
	number = strings.TrimSpace(number)
	err := s.db.WithContext(ctx).Where("number = ? AND status <> ?", number, models.InvoiceDraft).Take(&inv).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return inv, apierr.NotFound("There is no invoice %q.", number)
	case err != nil:
		return inv, fmt.Errorf("find invoice %s: %w", number, err)
	case inv.Status == models.InvoicePaid:
		return inv, apierr.Conflict("%s is paid already.", number)
	case inv.Status == models.InvoiceVoid:
		return inv, apierr.Conflict("%s is void: nothing is owed on it.", number)
	}
	return inv, nil
}

// notOffered says that a way to pay is no longer one customers may use.
func notOffered(method string) apierr.Phrase {
	switch method {
	case models.MethodBankAccount:
		return "Settings › Payments no longer offers bank accounts."
	case models.MethodPayPal:
		return "Settings › Payments no longer offers PayPal."
	}
	return "Settings › Payments no longer offers cards."
}

// chargedBy is the member of staff who charged try, as the trail names them,
// and whether one did: a try the customer made is theirs.
func chargedBy(try models.PaymentTry) (audit.Actor, bool) {
	if try.ChargedBy == "" {
		return audit.Actor{}, false
	}
	return audit.Actor{Kind: models.ActorStaff, ID: try.ChargedByID, Name: try.ChargedBy}, true
}
