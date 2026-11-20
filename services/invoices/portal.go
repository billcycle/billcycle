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

package invoices

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	mailer "github.com/billcycle/billcycle/services/mail"
)

// PortalInvoice is an invoice as the portal shows it to the customer it was
// sent to: what it said when it was sent and the payments that paid it, as
// its link opens it, and the day it was sent.
type PortalInvoice struct {
	Opened
	// SentOn is the day it was sent, as YYYY-MM-DD where the business is; for
	// one kept without a time of sending, as one brought in from elsewhere
	// may be, the day it is dated.
	SentOn string
	// ReceiptTo is where the receipt of each payment autopay made towards
	// it was emailed, each address once, by the payment's ID, as the page
	// says under autopay's payment; one whose receipt went nowhere is not
	// among them.
	ReceiptTo map[uint64][]string
	// NextFee is the late fee it takes next if it stays unpaid, which the
	// page warns of while it is overdue; nil when none is to come.
	NextFee *NextFee
}

// PortalInvoice is the invoice numbered number as the portal shows it to
// customer c. It records nothing: staff are told an invoice was seen when
// the link it was emailed with first opens it, and a customer reading their
// own account in the portal tells them nothing more.
//
// Only an invoice sent to c that is not void is theirs to open, as the
// portal lists only those. Another customer's, a void one and a number no
// invoice has are not found alike, so that a customer learns nothing of any
// invoice but their own; a draft has no number to ask for.
func (s *Service) PortalInvoice(ctx context.Context, c models.Customer, number string) (*PortalInvoice, error) {
	inv, err := s.theirs(ctx, c, number)
	if err != nil {
		return nil, err
	}
	if err := s.autopayStands(ctx, s.db, &inv); err != nil {
		return nil, err
	}
	lines, err := linesOf(ctx, s.db, inv.ID)
	if err != nil {
		return nil, err
	}
	taxes, err := taxesOf(ctx, s.db, inv.ID)
	if err != nil {
		return nil, err
	}
	paid, err := received(ctx, s.db, inv.ID)
	if err != nil {
		return nil, err
	}
	sent := inv.IssuedOn
	if inv.SentAt != nil {
		sent = inv.SentAt.In(s.zone()).Format(time.DateOnly)
	}
	to, err := autopayReceipts(ctx, s.db, paid)
	if err != nil {
		return nil, err
	}
	fees, err := feesOf(ctx, s.db, inv.ID)
	if err != nil {
		return nil, err
	}
	next, err := s.nextFee(ctx, s.settings.Current(), &inv, &c, fees)
	if err != nil {
		return nil, err
	}
	deposit, err := depositTaken(ctx, s.db, inv)
	if err != nil {
		return nil, err
	}
	return &PortalInvoice{
		Opened: Opened{
			Invoice: inv, Lines: lines, Taxes: taxes, Payments: paid,
			Fees:          slices.DeleteFunc(fees, func(f models.LateFee) bool { return !f.Standing() }),
			DepositNumber: deposit,
		},
		SentOn: sent, ReceiptTo: to, NextFee: next,
	}, nil
}

// autopayReceipts are the addresses the receipts of the payments autopay
// made among paid were emailed to, by the payment's ID (PortalInvoice's
// ReceiptTo). A receipt sent again, to an address it went to before, names
// it once.
func autopayReceipts(ctx context.Context, tx *gorm.DB, paid []PaidBy) (map[uint64][]string, error) {
	out := map[uint64][]string{}
	var ids []uint64
	for _, p := range paid {
		if p.Payment.Autopay && !p.Credit {
			ids = append(ids, p.Payment.ID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var sent []models.Email
	if err := tx.WithContext(ctx).Select("document_id", "to_address").
		Where("document_kind = ? AND document_id IN ? AND template = ?", models.LinkReceipt, ids,
			mailer.TemplateReceipt).Order("id").Find(&sent).Error; err != nil {
		return nil, fmt.Errorf("read where autopay's receipts went: %w", err)
	}
	for _, e := range sent {
		if e.DocumentID != nil && !slices.Contains(out[*e.DocumentID], e.ToAddress) {
			out[*e.DocumentID] = append(out[*e.DocumentID], e.ToAddress)
		}
	}
	return out, nil
}

// received are the payments towards the invoice with id whose money came in,
// as its customer is shown them.
func received(ctx context.Context, tx *gorm.DB, id uint64) ([]PaidBy, error) {
	paid, err := paidBy(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(paid, func(p PaidBy) bool { return !came(p.Payment) }), nil
}

// came is whether p's money came in: one still waiting for its money, or
// that never had it, paid nothing yet (uncollected).
func came(p models.Payment) bool { return !slices.Contains(uncollected, p.Status) }

// uncollected are the states of a payment whose money has not come in: a bank
// payment still clearing, and one the bank returned.
var uncollected = []string{models.PaymentPending, models.PaymentFailed}

// PaidInvoice is a paid invoice as the portal's Invoices page lists it: the
// invoice, and the payments that paid it, the first first, each with how
// much of it went there and whether it was the customer's account credit,
// held on the payment, that paid (PaidBy).
type PaidInvoice struct {
	Invoice  models.Invoice
	Payments []PaidBy
}

// PortalPaid is customer c's paid invoices, as the portal's Invoices page
// lists them under Paid: the latest paid first, each with the payments that
// paid it (PaidInvoice). Every one is listed, however long ago, as the
// portal's Payments page lists every payment: the page narrows them to a
// year itself, and a customer is sent a few invoices a month at most.
//
// A payment paid an invoice when its money came in and some of it still pays
// the invoice: one whose share went back paid it nothing, though another may
// have paid it since. What the list shows of an invoice is only what its row
// says, so its sheet and the rest are not read.
func (s *Service) PortalPaid(ctx context.Context, c models.Customer) ([]PaidInvoice, error) {
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).Select("id", "number", "title", "run_on", "paid_on", "total", "currency").
		Where("customer_id = ? AND status = ?", c.ID, models.InvoicePaid).
		Order("paid_on DESC").Order("id DESC").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("list the customer's paid invoices: %w", err)
	}
	ids := make([]uint64, len(invs))
	for i, inv := range invs {
		ids[i] = inv.ID
	}
	each, err := paidByEach(ctx, s.db, ids)
	if err != nil {
		return nil, err
	}
	out := make([]PaidInvoice, len(invs))
	for i, inv := range invs {
		out[i] = PaidInvoice{Invoice: inv, Payments: []PaidBy{}}
		for _, p := range each[inv.ID] {
			if p.Amount > 0 && came(p.Payment) {
				out[i].Payments = append(out[i].Payments, p)
			}
		}
	}
	return out, nil
}

// PortalPDF is the invoice numbered number drawn as its PDF, as the portal
// offers it to customer c: only one of theirs, as PortalInvoice opens it,
// and recording nothing.
func (s *Service) PortalPDF(ctx context.Context, c models.Customer, number string) (*documents.File, error) {
	inv, err := s.theirs(ctx, c, number)
	if err != nil {
		return nil, err
	}
	return s.drawn(ctx, s.db, inv)
}

// theirs is the invoice numbered number when it was sent to customer c and
// is not void, and not found otherwise, as PortalInvoice says.
func (s *Service) theirs(ctx context.Context, c models.Customer, number string) (models.Invoice, error) {
	var inv models.Invoice
	err := s.db.WithContext(ctx).
		Where("number = ? AND customer_id = ? AND status <> ?", number, c.ID, models.InvoiceVoid).
		Take(&inv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.Invoice{}, noInvoice(number)
	}
	if err != nil {
		return models.Invoice{}, fmt.Errorf("find the invoice: %w", err)
	}
	return inv, nil
}

// PaidWith is the payment that paid each of the invoices with ids, as a list
// of them says how each was paid: the latest whose money came in and still
// pays it, or the account credit that did (PaidBy.Credit). An invoice nothing
// pays is not among them.
func (s *Service) PaidWith(ctx context.Context, ids []uint64) (map[uint64]PaidBy, error) {
	each, err := paidByEach(ctx, s.db, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]PaidBy, len(each))
	for id, paid := range each {
		for _, p := range paid {
			if p.Amount > 0 && came(p.Payment) {
				out[id] = p
			}
		}
	}
	return out, nil
}
