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
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// Statement is the account of the customer whose address name is slug, from
// the day from to today, where the business is, drawn as its PDF: what they
// owed when it began, each invoice sent to them since, by the day it was
// issued, each payment from them, by the day it came in, each refund, by the
// day it went back, and each credit note, by the day it was issued, and what
// is still open. A refund a lost dispute made whose money came back, once
// the card holder's bank decided for the business after all, is there on
// the day it went back, and the money again on the day it came back. A
// void invoice owes nothing and is left out, and one issued after today is
// not on the account yet.
// Without a day to start, it starts at the beginning of last month, as the
// drawing's statement does; it can start no later than today.
//
// An invoice is open until it is paid, owing what is left to pay of it. The
// statement is drawn from the business and the customer as they are now, on
// the paper and with the stamps Settings › Invoices & quotes gives documents.
//
// An invoice raises the balance by what it came to as it was sent, and each
// late fee standing on it by what the fee added, on the day it was added, as
// a line of its own under the rule it came by; a fee removed is left out, as
// it no longer counts. An open invoice tells the notes of its fees, and of
// the next to come if it stays unpaid (nextFee), and whether autopay is to
// charge it. A payment says what paid it, as its receipt does, and whether
// autopay charged it; and while autopay pays the customer's subscriptions,
// the statement says so (autopayOf).
func (s *Service) Statement(ctx context.Context, slug, from string) (*documents.File, error) {
	_, st, err := s.statementOf(ctx, slug, from)
	if err != nil {
		return nil, err
	}
	return s.drawStatement(ctx, st)
}

// customerCalled is the customer whose address name is slug.
func (s *Service) customerCalled(ctx context.Context, slug string) (models.Customer, error) {
	var c models.Customer
	err := s.db.WithContext(ctx).Where("slug = ?", slug).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return c, apierr.NotFound("There is no customer %q.", slug)
	}
	if err != nil {
		return c, fmt.Errorf("find the customer: %w", err)
	}
	return c, nil
}

// statementOf is the customer whose address name is slug, and their account
// from the day from to today, as Statement draws it.
func (s *Service) statementOf(ctx context.Context, slug, from string) (c models.Customer, st documents.Statement, err error) {
	today := s.Today()
	if from, err = statementFrom(from, today); err != nil {
		return c, st, err
	}
	if c, err = s.customerCalled(ctx, slug); err != nil {
		return c, st, err
	}
	st, err = s.accountOf(ctx, c, from, today)
	return c, st, err
}

// statementFrom is the day a statement asked for from the day from starts,
// when it is drawn on today: that day, or the start of last month when none
// is given. It is refused unless it is a day, and no later than today.
func statementFrom(from, today string) (string, error) {
	switch {
	case from == "":
		return startOfLastMonth(today), nil
	case !isDay(from):
		return "", invalid("from", "Give the day the statement starts as a date.")
	case from > today:
		return "", invalid("from", "A statement cannot start after today.")
	}
	return from, nil
}

// accountOf is customer c's account from the day from to the day today, as
// Statement draws it.
func (s *Service) accountOf(ctx context.Context, c models.Customer, from, today string) (st documents.Statement, err error) {
	var sent []models.Invoice
	if err := s.db.WithContext(ctx).
		Where("customer_id = ? AND number IS NOT NULL AND status <> ? AND issued_on <= ?", c.ID, models.InvoiceVoid, today).
		Order("issued_on, id").Find(&sent).Error; err != nil {
		return st, fmt.Errorf("read the customer's invoices: %w", err)
	}
	if err := s.autopayStands(ctx, s.db, utils.Pointers(sent)...); err != nil {
		return st, err
	}
	v := s.settings.Current()
	as := s.sentAs(v, c, models.Invoice{Currency: c.Currency})
	st = documents.Statement{
		Business: as.Business, Customer: as.Customer, Paying: as.Paying, Language: c.Language, Currency: c.Currency,
		Today: today, From: from,
	}
	if st.Autopay, err = s.autopayOf(ctx, s.db, c); err != nil {
		return st, err
	}
	ids := make([]uint64, len(sent))
	for i, inv := range sent {
		ids[i] = inv.ID
	}
	fees, err := feesOfEach(ctx, s.db, ids)
	if err != nil {
		return st, err
	}
	for _, inv := range sent {
		standing := slices.DeleteFunc(slices.Clone(fees[inv.ID]), func(f models.LateFee) bool { return !f.Standing() })
		if inv.Status == models.InvoiceDue {
			o, err := s.openOn(ctx, v, &inv, &c, fees[inv.ID], standing)
			if err != nil {
				return st, err
			}
			o.Autopay = inv.AutopayTrying()
			st.Open = append(st.Open, o)
		}
		// A fee is only ever added under the rule the invoice was sent
		// under, so one that has fees has its rule.
		for _, f := range standing {
			if f.AddedOn < from {
				st.Opening += f.Total
				continue
			}
			st.Lines = append(st.Lines, documents.StatementLine{
				Day: f.AddedOn, Number: *inv.Number, Amount: f.Total, Fee: true, Rule: inv.SentAs.LateFee,
			})
		}
		if inv.IssuedOn < from {
			st.Opening += inv.Total - inv.AmountFees
			continue
		}
		title, err := s.titleOf(ctx, inv)
		if err != nil {
			return st, err
		}
		st.Lines = append(st.Lines, documents.StatementLine{
			Day: inv.IssuedOn, Number: *inv.Number, Title: title, Amount: inv.Total - inv.AmountFees,
		})
	}
	var paid []models.Payment
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND status IN ?", c.ID, paidIn).
		Order("received_on, id").Find(&paid).Error; err != nil {
		return st, fmt.Errorf("read the customer's payments: %w", err)
	}
	for _, p := range paid {
		if p.ReceivedOn < from {
			st.Opening -= p.Amount
			continue
		}
		st.Lines = append(st.Lines, documents.StatementLine{
			Day: p.ReceivedOn, Number: p.Number, Amount: -p.Amount, Payment: true, Method: p.Method, Reference: p.Reference,
			CardBrand: p.CardBrand, BankName: p.BankName, Last4: p.Last4, Autopay: p.Autopay,
		})
	}
	// A card fee given back with a refund was never owed, as the payment's
	// own line leaves it out too: only the rest of the refund is owed again.
	// A credit note's credit given back is a refund of the credit note,
	// which the customer knows it by, rather than of the payment it went
	// back through. A lost dispute's money that came back lowers what is
	// owed again by as much, on the day it came back.
	var back []givenBack
	if err := s.db.WithContext(ctx).Model(&models.Refund{}).
		Select("refunds.refunded_on, refunds.reversed_on, refunds.amount - refunds.fee AS amount, "+
			"COALESCE(credit_notes.number, payments.number) AS number").
		Joins("JOIN payments ON payments.id = refunds.payment_id").
		Joins("LEFT JOIN credit_notes ON credit_notes.id = refunds.credit_note_id").
		Where("payments.customer_id = ?", c.ID).Order("refunds.refunded_on, refunds.id").Scan(&back).Error; err != nil {
		return st, fmt.Errorf("read the customer's refunds: %w", err)
	}
	for _, r := range back {
		if r.RefundedOn < from {
			st.Opening += r.Amount
		} else {
			st.Lines = append(st.Lines, documents.StatementLine{
				Day: r.RefundedOn, Number: r.Number, Amount: r.Amount, Refund: true,
			})
		}
		switch {
		case r.ReversedOn == "":
		case r.ReversedOn < from:
			st.Opening -= r.Amount
		default:
			st.Lines = append(st.Lines, documents.StatementLine{
				Day: r.ReversedOn, Number: r.Number, Amount: -r.Amount, Reversed: true,
			})
		}
	}
	credits, err := s.creditNoteLines(ctx, c, today)
	if err != nil {
		return st, err
	}
	for _, l := range credits {
		if l.Day < from {
			st.Opening += l.Amount
			continue
		}
		st.Lines = append(st.Lines, l)
	}
	// By day, and on one day the invoices and their late fees before the
	// payments, as the balance rises before it falls, a credit note's credit
	// after them, and money given back last, as it went back after it came
	// in, and what came back of it after that.
	slices.SortStableFunc(st.Lines, func(a, b documents.StatementLine) int {
		return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(rank(a), rank(b)))
	})
	return st, nil
}

// drawStatement is st drawn as its PDF, on the paper and with the stamps
// Settings › Invoices & quotes gives documents, under the business's logo.
func (s *Service) drawStatement(ctx context.Context, st documents.Statement) (*documents.File, error) {
	v := s.settings.Current()
	opt, err := documents.Headed(ctx, s.sending.Logos,
		documents.Options{Paper: v.Invoicing.PaperSize, Stamps: v.Invoicing.Stamps}, st.Business.Logo)
	if err != nil {
		return nil, err
	}
	return s.sending.Documents.Statement(st, opt)
}

// autopayOf is what autopay pays of customer c's account, read through tx,
// as a statement's note on it says, and a reminder: while it charges a method
// of c's (autopayCharges), the method, and how many of c's subscriptions that
// have not ended it charges; nil while it charges none.
func (s *Service) autopayOf(ctx context.Context, tx *gorm.DB, c models.Customer,
) (*documents.StatementAutopay, error) {
	m, err := s.autopayCharges(ctx, tx, c)
	if err != nil || m == nil {
		return nil, err
	}
	var n int64
	if err := tx.WithContext(ctx).Model(&models.Subscription{}).
		Where("customer_id = ? AND charge_itself = ? AND status <> ?", c.ID, true, models.SubscriptionEnded).
		Count(&n).Error; err != nil {
		return nil, fmt.Errorf("count the subscriptions autopay charges: %w", err)
	}
	if n == 0 {
		return nil, nil
	}
	return &documents.StatementAutopay{Method: *m, Subscriptions: int(n)}, nil
}

// openOn is inv, sent to c and still owed, as a statement's notes tell it:
// what is owed, the fees standing on it (standing, of fees, all of its
// fees), and the next to come if it stays unpaid, as the settings v stand,
// with how often more come and how many at most by its rule.
func (s *Service) openOn(ctx context.Context, v settings.Values, inv *models.Invoice, c *models.Customer,
	fees, standing []models.LateFee,
) (documents.OpenInvoice, error) {
	o := documents.OpenInvoice{Number: *inv.Number, DueOn: inv.DueOn, Owed: inv.Balance(), Fees: len(standing)}
	for _, f := range standing {
		o.FeesTotal, o.FeeOn = o.FeesTotal+f.Total, f.AddedOn
	}
	next, err := s.nextFee(ctx, v, inv, c, fees)
	if err != nil || next == nil {
		return o, err
	}
	o.NextOn, o.Next, o.Every, o.Most = next.On, next.Amount, inv.SentAs.LateFee.Every, inv.SentAs.LateFee.Most
	return o, nil
}

// givenBack is money given back from a payment, as a statement lists it: the
// day it went back, how much, but for the card fee, and the number of the
// payment it came from, or of the credit note whose credit it was; and for
// a lost dispute's money that came back, the day it came back.
type givenBack struct {
	RefundedOn string
	ReversedOn string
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

// rank is where a line goes among a day's: the invoices, then the late fees,
// then the payments, then the credit notes, then the refunds, then what
// voiding credit notes took back, then what came back of lost disputes.
func rank(l documents.StatementLine) int {
	switch {
	case l.Reversed:
		return 6
	case l.Fee:
		return 1
	case l.Payment:
		return 2
	case l.CreditNote:
		return 3
	case l.Refund:
		return 4
	case l.Voided:
		return 5
	}
	return 0
}

// creditNoteLines are customer c's credit notes as a statement lists them, by
// the day each was issued, up to today: each lowers what they owe by all it
// credits, on that day, as a payment lowers it by all it brought, whatever
// invoices its credit went to since, so that what credit is left over shows
// as the balance below nothing. A void one raises it again by what voiding
// took back, on the day it was voided, as a line of its own: that much was
// never theirs to use.
func (s *Service) creditNoteLines(ctx context.Context, c models.Customer, today string) ([]documents.StatementLine, error) {
	var notes []models.CreditNote
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND issued_on <= ?", c.ID, today).
		Order("issued_on, id").Find(&notes).Error; err != nil {
		return nil, fmt.Errorf("read the customer's credit notes: %w", err)
	}
	out := make([]documents.StatementLine, 0, len(notes))
	for _, n := range notes {
		out = append(out, documents.StatementLine{
			Day: n.IssuedOn, Number: n.Number, Title: n.Reason, Amount: -n.Total, CreditNote: true,
		})
		if n.TakenBack > 0 && n.VoidedOn <= today {
			out = append(out, documents.StatementLine{
				Day: n.VoidedOn, Number: n.Number, Amount: n.TakenBack, Voided: true,
			})
		}
	}
	return out, nil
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
