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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
)

// Documents draws a payment's receipt as its PDF (services/documents).
type Documents interface {
	Receipt(r documents.Receipt, opt documents.Options) (*documents.File, error)
}

// Receipts is what a payment's receipt needs beside the payments: the PDF it
// is drawn as.
type Receipts struct {
	Documents Documents
}

// Receipt is the receipt of the payment numbered number, drawn as its PDF, as
// staff open it from the payment's page.
func (s *Service) Receipt(ctx context.Context, number string) (*documents.File, error) {
	p, err := s.numbered(ctx, number)
	if err != nil {
		return nil, err
	}
	return s.drawReceipt(ctx, s.db, p)
}

// drawReceipt is p's receipt drawn as its PDF, read through tx: from the
// business and the customer as they are now, with each invoice p went to and
// what was left to pay of it once p had paid, on the paper, with the stamps
// and under the file name Settings › Invoices & quotes gives documents now.
//
// What was left is what the invoice was owed less what p and the payments
// recorded before it paid, so that a receipt drawn again says what it said
// when it was given, whatever was paid since.
func (s *Service) drawReceipt(ctx context.Context, tx *gorm.DB, p models.Payment) (*documents.File, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the payment's customer: %w", err)
	}
	paid, err := paidBy(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, len(paid))
	for i, x := range paid {
		ids[i] = x.Invoice.ID
	}
	before, err := paidUpTo(ctx, tx, p, ids)
	if err != nil {
		return nil, err
	}
	titles, err := titlesOf(ctx, tx, paid)
	if err != nil {
		return nil, err
	}
	v := s.settings.Current()
	r := documents.Receipt{Business: v.General.Sent(), Customer: c.Sent(), Language: c.Language, Payment: p}
	for _, x := range paid {
		r.Lines = append(r.Lines, documents.ReceiptLine{
			Number: numberOf(x.Invoice), Title: titles[x.Invoice.ID], Total: x.Invoice.Total, Paid: x.Amount,
			Left: x.Invoice.Total - before[x.Invoice.ID],
		})
	}
	return s.receipts.Documents.Receipt(r, documents.Options{
		Paper: v.Invoicing.PaperSize, Stamps: v.Invoicing.Stamps, Name: v.Invoicing.PDFName,
	})
}

// paidUpTo is how much each of the invoices with ids had been paid once p
// was, by p and the payments recorded before it, by invoice.
func paidUpTo(ctx context.Context, tx *gorm.DB, p models.Payment, ids []uint64) (map[uint64]int64, error) {
	var sums []struct {
		InvoiceID uint64
		Paid      int64
	}
	if err := tx.WithContext(ctx).Model(&models.PaymentAllocation{}).Select("invoice_id, SUM(amount) AS paid").
		Where("invoice_id IN ? AND payment_id <= ?", ids, p.ID).Group("invoice_id").Scan(&sums).Error; err != nil {
		return nil, fmt.Errorf("find what the invoices had been paid: %w", err)
	}
	out := make(map[uint64]int64, len(sums))
	for _, x := range sums {
		out[x.InvoiceID] = x.Paid
	}
	return out, nil
}

// titlesOf is what each invoice paid was for, by invoice, as a statement says
// it: its title, or, for one without, what its first line was.
func titlesOf(ctx context.Context, tx *gorm.DB, paid []Paid) (map[uint64]string, error) {
	out := make(map[uint64]string, len(paid))
	var untitled []uint64
	for _, x := range paid {
		if x.Invoice.Title != "" {
			out[x.Invoice.ID] = x.Invoice.Title
		} else {
			untitled = append(untitled, x.Invoice.ID)
		}
	}
	if len(untitled) == 0 {
		return out, nil
	}
	var firsts []models.InvoiceLine
	if err := tx.WithContext(ctx).Select("invoice_id", "description").
		Where("invoice_id IN ? AND line_no = 1", untitled).Find(&firsts).Error; err != nil {
		return nil, fmt.Errorf("find what the invoices were for: %w", err)
	}
	for _, l := range firsts {
		out[l.InvoiceID] = l.Description
	}
	return out, nil
}

// numberOf is a sent invoice's number; nothing for a draft, which no payment
// pays.
func numberOf(inv models.Invoice) string {
	if inv.Number == nil {
		return ""
	}
	return *inv.Number
}
