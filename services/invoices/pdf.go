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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	mailer "github.com/billcycle/billcycle/services/mail"
)

// PDF is the sent invoice numbered number drawn as its PDF, as staff open it
// from its page. A draft has no number, and no PDF: it is not the customer's
// yet.
func (s *Service) PDF(ctx context.Context, number string) (*documents.File, error) {
	var inv models.Invoice
	err := s.db.WithContext(ctx).Where("number = ?", number).Take(&inv).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, noInvoice(number)
	}
	if err != nil {
		return nil, fmt.Errorf("find the invoice: %w", err)
	}
	return s.drawn(ctx, s.db, inv)
}

// LinkPDF is the invoice the link token opens drawn as its PDF, as the page
// the link opens offers it. It records nothing: opening the page that offers
// it was the view. A token that opens nothing is not found, and a link that
// has run out is refused as the page is refused.
func (s *Service) LinkPDF(ctx context.Context, token string) (*documents.File, error) {
	l, inv, err := s.linked(ctx, s.db, token)
	if err != nil {
		return nil, err
	}
	if !s.sending.Links.Opens(l) {
		return nil, s.expired(l, inv)
	}
	return s.drawn(ctx, s.db, inv)
}

// Attachment is the PDF of the invoice with id, as the email carrying it
// attaches it when it goes (mail.Documents): drawn as PDF draws it, as the
// invoice stands then; or of the statement with id, kept as it was drawn when
// it was sent. Nothing else is drawn, and of the invoices only a sent one.
func (s *Service) Attachment(ctx context.Context, kind string, id uint64) (*mailer.Attachment, error) {
	if kind == models.DocumentStatement {
		return s.statementAttached(ctx, id)
	}
	if kind != models.LinkInvoice {
		return nil, fmt.Errorf("draw a %q: only an invoice and a statement are drawn", kind)
	}
	var inv models.Invoice
	if err := s.db.WithContext(ctx).Where("number IS NOT NULL").Take(&inv, id).Error; err != nil {
		return nil, fmt.Errorf("find invoice %d to draw: %w", id, err)
	}
	f, err := s.drawn(ctx, s.db, inv)
	if err != nil {
		return nil, err
	}
	return &mailer.Attachment{Name: f.Name, Type: "application/pdf", Data: f.Data, Pages: f.Pages}, nil
}

// drawn is inv, a sent invoice, drawn as its PDF: what it said when it was
// sent, stamped with where it stands today, on the paper, with the stamps and
// under the file name that Settings › Invoices & quotes gives documents now.
func (s *Service) drawn(ctx context.Context, tx *gorm.DB, inv models.Invoice) (*documents.File, error) {
	lines, err := linesOf(ctx, tx, inv.ID)
	if err != nil {
		return nil, err
	}
	taxes, err := taxesOf(ctx, tx, inv.ID)
	if err != nil {
		return nil, err
	}
	fees, err := standingFees(ctx, tx, inv.ID)
	if err != nil {
		return nil, err
	}
	return s.draw(ctx, tx, inv, lines, taxes, fees)
}

// draw is inv drawn as its PDF with lines, taxes and the late fees standing
// on it, as drawn draws a sent invoice: stamped with where it stands today, on
// the paper, with the stamps and under the file name that Settings ›
// Invoices & quotes gives documents now, headed with the logo it was sent
// with, the deposit it takes off named by its number, and a paid one with
// the payment that paid it alone (paidAlone), read through tx.
// Coming up draws a scheduled draft so, as it would be sent now, with no
// fees.
func (s *Service) draw(ctx context.Context, tx *gorm.DB, inv models.Invoice, lines []models.InvoiceLine,
	taxes []models.InvoiceTax, fees []models.LateFee,
) (*documents.File, error) {
	deposit, err := depositTaken(ctx, tx, inv)
	if err != nil {
		return nil, err
	}
	standing := inv.Standing(s.Today())
	var by *models.Payment
	if standing == models.InvoicePaid {
		if by, err = paidAlone(ctx, tx, inv.ID); err != nil {
			return nil, err
		}
	}
	st := s.settings.Current().Invoicing
	opt, err := documents.Headed(ctx, s.sending.Logos,
		documents.Options{Paper: st.PaperSize, Stamps: st.Stamps, Name: st.PDFName}, inv.SentAs.HeadedWith())
	if err != nil {
		return nil, err
	}
	return s.sending.Documents.Invoice(
		documents.Invoice{
			Invoice: inv, Lines: lines, Taxes: taxes, Standing: standing, PaidOn: inv.PaidOn, PaidBy: by, Fees: fees,
			DepositNumber: deposit,
		}, opt,
	)
}

// paidAlone is the payment that paid the invoice with id in full by itself,
// which its PDF names, read through tx: nil when more than one payment paid
// it, or credit paid some of it. A payment whose money never came in, or
// that all went back from the invoice, paid none of it.
func paidAlone(ctx context.Context, tx *gorm.DB, id uint64) (*models.Payment, error) {
	paid, err := received(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	paid = slices.DeleteFunc(paid, func(p PaidBy) bool { return p.Amount <= 0 })
	if len(paid) != 1 || paid[0].Credit {
		return nil, nil
	}
	return &paid[0].Payment, nil
}
