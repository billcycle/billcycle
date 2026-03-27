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
	return &PortalInvoice{Opened: Opened{Invoice: inv, Lines: lines, Taxes: taxes, Payments: paid}, SentOn: sent}, nil
}

// received are the payments towards the invoice with id whose money came in,
// as its customer is shown them: one still waiting for its money, or that
// never had it, paid nothing yet.
func received(ctx context.Context, tx *gorm.DB, id uint64) ([]PaidBy, error) {
	paid, err := paidBy(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(paid, func(p PaidBy) bool {
		return p.Payment.Status == models.PaymentPending || p.Payment.Status == models.PaymentFailed
	}), nil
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
