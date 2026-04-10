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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
)

// Statement is the account of the customer whose address name is slug, from
// the day from to today, where the business is, drawn as its PDF: what they
// owed when it began, each invoice sent to them since, by the day it was
// issued, each payment from them, by the day it came in, and each refund, by
// the day it went back, and what is still open. A void invoice owes nothing
// and is left out, and one issued after today is not on the account yet.
// Without a day to start, it starts at the beginning of last month, as the
// drawing's statement does; it can start no later than today.
//
// An invoice is open until it is paid, owing what is left to pay of it. The
// statement is drawn from the business and the customer as they are now, on
// the paper and with the stamps Settings › Invoices & quotes gives documents.
func (s *Service) Statement(ctx context.Context, slug, from string) (*documents.File, error) {
	today := s.Today()
	switch {
	case from == "":
		from = startOfLastMonth(today)
	case !isDay(from):
		return nil, invalid("from", "Give the day the statement starts as a date.")
	case from > today:
		return nil, invalid("from", "A statement cannot start after today.")
	}
	var c models.Customer
	err := s.db.WithContext(ctx).Where("slug = ?", slug).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apierr.NotFound("There is no customer %q.", slug)
	}
	if err != nil {
		return nil, fmt.Errorf("find the customer: %w", err)
	}
	var sent []models.Invoice
	if err := s.db.WithContext(ctx).
		Where("customer_id = ? AND number IS NOT NULL AND status <> ? AND issued_on <= ?", c.ID, models.InvoiceVoid, today).
		Order("issued_on, id").Find(&sent).Error; err != nil {
		return nil, fmt.Errorf("read the customer's invoices: %w", err)
	}
	v := s.settings.Current()
	as := s.sentAs(v, c, c.Currency)
	st := documents.Statement{
		Business: as.Business, Customer: as.Customer, Paying: as.Paying, Language: c.Language, Currency: c.Currency,
		Today: today, From: from,
	}
	for _, inv := range sent {
		if inv.Status == models.InvoiceDue {
			st.Open = append(st.Open, documents.OpenInvoice{Number: *inv.Number, DueOn: inv.DueOn, Owed: inv.Balance()})
		}
		if inv.IssuedOn < from {
			st.Opening += inv.Total
			continue
		}
		title, err := s.titleOf(ctx, inv)
		if err != nil {
			return nil, err
		}
		st.Lines = append(st.Lines, documents.StatementLine{Day: inv.IssuedOn, Number: *inv.Number, Title: title, Amount: inv.Total})
	}
	var paid []models.Payment
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND status IN ?", c.ID, paidIn).
		Order("received_on, id").Find(&paid).Error; err != nil {
		return nil, fmt.Errorf("read the customer's payments: %w", err)
	}
	for _, p := range paid {
		if p.ReceivedOn < from {
			st.Opening -= p.Amount
			continue
		}
		st.Lines = append(st.Lines, documents.StatementLine{
			Day: p.ReceivedOn, Number: p.Number, Amount: -p.Amount, Payment: true, Method: p.Method, Reference: p.Reference,
		})
	}
	// A card fee given back with a refund was never owed, as the payment's
	// own line leaves it out too: only the rest of the refund is owed again.
	var back []givenBack
	if err := s.db.WithContext(ctx).Model(&models.Refund{}).
		Select("refunds.refunded_on, refunds.amount - refunds.fee AS amount, payments.number").
		Joins("JOIN payments ON payments.id = refunds.payment_id").
		Where("payments.customer_id = ?", c.ID).Order("refunds.refunded_on, refunds.id").Scan(&back).Error; err != nil {
		return nil, fmt.Errorf("read the customer's refunds: %w", err)
	}
	for _, r := range back {
		if r.RefundedOn < from {
			st.Opening += r.Amount
			continue
		}
		st.Lines = append(st.Lines, documents.StatementLine{
			Day: r.RefundedOn, Number: r.Number, Amount: r.Amount, Refund: true,
		})
	}
	// By day, and on one day each invoice before the payments, as the
	// balance rises before it falls, and money given back after them, as it
	// went back after it came in.
	slices.SortStableFunc(st.Lines, func(a, b documents.StatementLine) int {
		return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(rank(a), rank(b)))
	})
	return s.sending.Documents.Statement(st, documents.Options{Paper: v.Invoicing.PaperSize, Stamps: v.Invoicing.Stamps})
}

// givenBack is money given back from a payment, as a statement lists it: the
// day it went back, how much, but for the card fee, and the number of the
// payment it came from.
type givenBack struct {
	RefundedOn string
	Amount     int64
	Number     string
}

// paidIn are the states of a payment whose money came in, which lowers what
// the customer owes: one that succeeded, one some or all of which went back
// since, which a refund's own line raises again, and one the card holder's
// bank has disputed, which stays paid until the bank decides.
var paidIn = []string{
	models.PaymentSucceeded, models.PaymentPartRefunded, models.PaymentRefunded, models.PaymentDisputed,
}

// rank is where a line goes among a day's: the invoices, then the payments,
// then the refunds.
func rank(l documents.StatementLine) int {
	switch {
	case l.Payment:
		return 1
	case l.Refund:
		return 2
	}
	return 0
}

// titleOf is what a statement says an invoice was for: its title, or, for
// one without, what its first line was.
func (s *Service) titleOf(ctx context.Context, inv models.Invoice) (string, error) {
	if inv.Title != "" {
		return inv.Title, nil
	}
	lines, err := linesOf(ctx, s.db, inv.ID)
	if err != nil || len(lines) == 0 {
		return "", err
	}
	return lines[0].Description, nil
}

// startOfLastMonth is the first day of the month before today's.
func startOfLastMonth(today string) string {
	d, _ := time.Parse(time.DateOnly, today)
	return time.Date(d.Year(), d.Month()-1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

// isDay reports whether s is a day written as 2026-12-08.
func isDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}
