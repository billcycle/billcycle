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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/people"
)

// Found is a payment as its page shows it: the payment, the customer it came
// from as they are now, what it paid, what went back of it, the first first,
// what happened to it, the latest first, the emails that carried its receipt,
// the first first, and what the payment provider said of it, the latest
// first. For a bank payment, Told is the emails that told the customer it
// started and that the bank returned it, the first first. One that failed, a
// bank payment the bank returned, has why in Failure, in the provider's
// words, when it gave any.
type Found struct {
	Payment  models.Payment
	Customer models.Customer
	Paid     []Paid
	Refunds  []Given
	Trail    []models.Activity
	Emails   []models.Email
	Told     []models.Email
	Events   []models.PaymentEvent
	// DashboardURL is the payment's own page at the provider that took it,
	// where staff answer a dispute, while this server takes payments through
	// that provider; "" for one recorded by hand, and for a provider with no
	// dashboard.
	DashboardURL string
	Failure      string
	// AutopaySince is the agreement autopay charges the PayPal account the
	// payment came from under, while it does, which says since when the
	// account is saved for autopay, and who agreed; nil for any other
	// payment.
	AutopaySince *models.AutopayAgreement
	// Saved is the card the payment was paid with as its customer has it
	// saved now, which gives its expiry; nil for a payment that came any
	// other way, and for a card they have not saved (savedCard).
	Saved *models.PaymentMethod
	// Fields are the business's own fields on payments, every one in its
	// order, each with what the payment holds in it, "" for nothing, as
	// staff see them all.
	Fields []customfields.Held
}

// Paid is how much of a payment went to one invoice: as it came in, or, for
// a share of the account credit it left (Credit), on the day AppliedOn, as
// AppliedBy, by name, applied it.
type Paid struct {
	Invoice   models.Invoice
	Amount    int64
	Credit    bool
	AppliedOn string
	AppliedBy string
}

// Get is the payment numbered number.
func (s *Service) Get(ctx context.Context, number string) (*Found, error) {
	p, err := s.numbered(ctx, number)
	if err != nil {
		return nil, err
	}
	return s.with(ctx, s.db, p)
}

// numbered is the payment numbered number, or not found when there is none.
func (s *Service) numbered(ctx context.Context, number string) (models.Payment, error) {
	var p models.Payment
	err := s.db.WithContext(ctx).Where("number = ?", strings.TrimSpace(number)).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, apierr.NotFound("There is no payment %s.", number)
	}
	if err != nil {
		return p, fmt.Errorf("find the payment: %w", err)
	}
	return p, nil
}

// with is p with its customer, what it paid, in the order it was shared, what
// went back of it, its trail and the provider's events about it, read through
// tx.
func (s *Service) with(ctx context.Context, tx *gorm.DB, p models.Payment) (*Found, error) {
	out := &Found{Payment: p}
	if err := tx.WithContext(ctx).Take(&out.Customer, p.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the payment's customer: %w", err)
	}
	var err error
	if out.Paid, err = paidBy(ctx, tx, p); err != nil {
		return nil, err
	}
	if out.Refunds, err = refundsOf(ctx, tx, p, out.Paid); err != nil {
		return nil, err
	}
	if err := tx.WithContext(ctx).Where("subject_kind = ? AND subject_id = ?", models.SubjectPayment, p.ID).
		Order("id DESC").Find(&out.Trail).Error; err != nil {
		return nil, fmt.Errorf("read what happened to the payment: %w", err)
	}
	var filed []models.Email
	if err := tx.WithContext(ctx).Where("document_kind = ? AND document_id = ?", models.LinkReceipt, p.ID).
		Order("id").Find(&filed).Error; err != nil {
		return nil, fmt.Errorf("read the emails of the payment's receipt: %w", err)
	}
	// The emails that told the customer a bank payment started, or that the
	// bank returned it, are filed with its receipt, so that Emails leads to
	// the payment, but carry none of it: whom they went to is not whom the
	// receipt went to, which the payment's page, the portal's and the page
	// paying by link each say.
	out.Emails, out.Told = []models.Email{}, []models.Email{}
	for _, e := range filed {
		if e.Template == mailer.TemplateBankStarted || e.Template == mailer.TemplateBankReturned {
			out.Told = append(out.Told, e)
		} else {
			out.Emails = append(out.Emails, e)
		}
	}
	// The trail says each event by its name and where it stands, and leads to
	// it on Payment events, so what the provider sent, which can be large, is
	// left where it is.
	if err := tx.WithContext(ctx).Model(&models.PaymentEvent{}).
		Select("id", "provider", "event_id", "event_type", "status", "received_at", "handled_at").
		Where("payment_id = ?", p.ID).Order("received_at DESC, id DESC").Find(&out.Events).Error; err != nil {
		return nil, fmt.Errorf("read what the payment provider said of the payment: %w", err)
	}
	if from := s.named(p.Provider); from != nil {
		out.DashboardURL = pageAt(from, p)
	}
	why, err := failures(ctx, tx, []models.Payment{p})
	if err != nil {
		return nil, err
	}
	out.Failure = why[p.ID]
	if out.AutopaySince, err = autopaySince(ctx, tx, p, out.Customer); err != nil {
		return nil, err
	}
	if out.Saved, err = savedCard(ctx, tx, p); err != nil {
		return nil, err
	}
	if out.Fields, err = customfields.Holding(ctx, tx, models.FieldOnPayment, p.ID); err != nil {
		return nil, err
	}
	return out, nil
}

// savedCard is the card p was paid with, as its customer has it saved now,
// read through tx: nil for a payment that came any other way, or by a card
// they have not saved. A payment keeps the card as it was, not which saved
// one it was, so the one saved now with the same name is taken for it, as
// autopay's tries take the card they charged.
func savedCard(ctx context.Context, tx *gorm.DB, p models.Payment) (*models.PaymentMethod, error) {
	if p.Method != models.MethodCard || p.Last4 == "" {
		return nil, nil
	}
	var saved []models.PaymentMethod
	if err := tx.WithContext(ctx).Where("customer_id = ? AND kind = ? AND card_brand = ? AND last4 = ?",
		p.CustomerID, models.MethodCard, p.CardBrand, p.Last4).Order("id DESC").Limit(1).Find(&saved).Error; err != nil {
		return nil, fmt.Errorf("find the card the payment was paid with: %w", err)
	}
	if len(saved) == 0 {
		return nil, nil
	}
	return &saved[0], nil
}

// autopaySince is the agreement customer c's autopay charges the PayPal
// account p came from under, read through tx, or nil when p came from none,
// or from one autopay does not charge now. A payment keeps the account's
// address, not the saved account, and a customer saves one PayPal account at
// most, so the address is what says it is the one autopay charges.
func autopaySince(ctx context.Context, tx *gorm.DB, p models.Payment, c models.Customer) (*models.AutopayAgreement, error) {
	if p.Method != models.MethodPayPal || p.PayerEmail == "" || c.Autopay != models.AutopayOn || c.AutopayMethodID == nil {
		return nil, nil
	}
	var agreed []models.AutopayAgreement
	if err := tx.WithContext(ctx).Model(&models.AutopayAgreement{}).
		Joins("JOIN payment_methods ON payment_methods.id = autopay_agreements.method_id").
		Where("autopay_agreements.customer_id = ? AND autopay_agreements.method_id = ? AND "+
			"autopay_agreements.ended_at IS NULL AND payment_methods.kind = ? AND payment_methods.payer_email = ?",
			c.ID, *c.AutopayMethodID, models.MethodPayPal, p.PayerEmail).
		Order("autopay_agreements.agreed_at DESC, autopay_agreements.id DESC").Limit(1).Find(&agreed).Error; err != nil {
		return nil, fmt.Errorf("find the agreement autopay charges the PayPal account under: %w", err)
	}
	if len(agreed) == 0 {
		return nil, nil
	}
	return &agreed[0], nil
}

// pageAt is p's own page at the provider that took it, from: its charge's,
// for a provider whose pages go by what moved the money, as PayPal's go by
// the capture, and otherwise its payment's, as Stripe's do; "" when it has
// neither, as one recorded by hand has not.
func pageAt(from Online, p models.Payment) string {
	if p.ProviderCharge != "" {
		if page := from.DashboardURL(provider.LinkCharge, p.ProviderCharge); page != "" {
			return page
		}
	}
	if p.ProviderPayment == "" {
		return ""
	}
	return from.DashboardURL(provider.LinkPayment, p.ProviderPayment)
}

// paidBy is what p paid, read through tx: each invoice it went to, in the
// order it was shared between them, and how much went to it, the shares of
// the account credit it left after them, in the order they were applied.
func paidBy(ctx context.Context, tx *gorm.DB, p models.Payment) ([]Paid, error) {
	var shares []models.PaymentAllocation
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Order("id").Find(&shares).Error; err != nil {
		return nil, fmt.Errorf("read what the payment paid: %w", err)
	}
	ids := make([]uint64, len(shares))
	for i, a := range shares {
		ids[i] = a.InvoiceID
	}
	var invs []models.Invoice
	if len(ids) > 0 {
		if err := tx.WithContext(ctx).Where("id IN ?", ids).Find(&invs).Error; err != nil {
			return nil, fmt.Errorf("find the invoices the payment paid: %w", err)
		}
	}
	byID := make(map[uint64]models.Invoice, len(invs))
	for _, inv := range invs {
		byID[inv.ID] = inv
	}
	out := make([]Paid, 0, len(shares))
	for _, a := range shares {
		out = append(out, Paid{
			Invoice: byID[a.InvoiceID], Amount: a.Amount, Credit: a.FromCredit, AppliedOn: a.AppliedOn, AppliedBy: a.AppliedBy,
		})
	}
	return out, nil
}

// Open is a customer's open invoices, for a payment from them to be shared
// between, and the number the payment would take.
type Open struct {
	Customer models.Customer
	// Invoices are those due that can be paid something, the soonest due
	// first, which is the order a payment fills them in; the first sent
	// first of those due on one day.
	Invoices []models.Invoice
	// Fees is how many late fees stand on each of them that has any, which
	// the page says beside it, as a payment pays them with the invoice.
	Fees map[uint64]int
	// Next is the number the next payment recorded takes, unless another is
	// recorded first.
	Next string
	// ReceiptsTo is where the receipt for a payment recorded from them goes
	// (models.Customer.ReceiptsTo), which the page says.
	ReceiptsTo []string
	// Asked are the business's own fields a payment from them must hold
	// (customfields.Asked), which a form recording one without asking for
	// every field asks for, so that it is not refused for one it never
	// showed: the window recording a payment from each of several customers.
	Asked []models.CustomField
	// Portal is whether any of their people was ever sent a way into the
	// portal or signed in (models.PortalStanding), where a payment recorded
	// shows at once, which the page says only then.
	Portal bool
}

// Open is the open invoices of the customer whose slug is slug.
func (s *Service) Open(ctx context.Context, slug string) (*Open, error) {
	out := &Open{Invoices: []models.Invoice{}}
	err := s.db.WithContext(ctx).Where("slug = ?", strings.TrimSpace(slug)).Take(&out.Customer).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apierr.NotFound("There is no customer %q.", slug)
	}
	if err != nil {
		return nil, fmt.Errorf("find the customer: %w", err)
	}
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND status = ?", out.Customer.ID, models.InvoiceDue).
		Order("due_on").Order("id").Find(&out.Invoices).Error; err != nil {
		return nil, fmt.Errorf("find the customer's open invoices: %w", err)
	}
	// An invoice a bank payment still clearing brings all it owes can be paid
	// nothing more until the bank answers.
	out.Invoices = slices.DeleteFunc(out.Invoices, func(inv models.Invoice) bool { return inv.Payable() == 0 })
	if out.Fees, err = s.feesOn(ctx, out.Invoices); err != nil {
		return nil, err
	}
	if out.Next, err = s.counters.NextNumber(ctx, models.CounterPayment); err != nil {
		return nil, err
	}
	members, err := people.Of(ctx, s.db, out.Customer.ID)
	if err != nil {
		return nil, err
	}
	out.ReceiptsTo = out.Customer.ReceiptsTo(members)
	standing, _ := models.PortalStanding(members)
	out.Portal = standing != models.PortalNever
	if out.Asked, err = customfields.Asked(ctx, s.db, models.FieldOnPayment, out.Customer); err != nil {
		return nil, err
	}
	return out, nil
}

// feesOn counts the late fees standing on each of invoices that has any.
// Only those whose Total counts a fee are asked about, so a customer with
// none costs no question.
func (s *Service) feesOn(ctx context.Context, invoices []models.Invoice) (map[uint64]int, error) {
	out := map[uint64]int{}
	var ids []uint64
	for _, inv := range invoices {
		if inv.AmountFees != 0 {
			ids = append(ids, inv.ID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		InvoiceID uint64
		N         int64
	}
	if err := s.db.WithContext(ctx).Model(&models.LateFee{}).Select("invoice_id, COUNT(*) AS n").
		Where("removed_at IS NULL AND invoice_id IN ?", ids).Group("invoice_id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("count the open invoices' late fees: %w", err)
	}
	for _, r := range rows {
		out[r.InvoiceID] = int(r.N)
	}
	return out, nil
}

// Payers are the customers a payment can be recorded from: those on the
// lists, by name.
func (s *Service) Payers(ctx context.Context) ([]models.Customer, error) {
	var out []models.Customer
	if err := s.db.WithContext(ctx).Where("archived_at IS NULL").Order("name_key").Order("id").
		Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list the customers on the lists: %w", err)
	}
	return out, nil
}
