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
	"net/mail"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The actions of late fees on the trail, each about the invoice the fee is
// on and concerning its customer.
const (
	// ActionLateFeeAdded is a late fee BillCycle added to an overdue
	// invoice, by the rule it was sent under.
	ActionLateFeeAdded = "invoices.late_fee_added"
	// ActionLateFeeRemoved is one staff removed from it.
	ActionLateFeeRemoved = "invoices.late_fee_removed"
)

// lateFeeRule is the late fee's rule an invoice to c is sent under now, as
// Settings › Late fees, l, has it: nil while fees are off, and for an invoice
// or a customer left out of them, which no fee is ever added to then.
func lateFeeRule(l settings.LateFees, inv *models.Invoice, c models.Customer) *models.SentLateFee {
	if inv.LateFeesOff || c.LateFeesOff {
		return nil
	}
	return l.Rule()
}

// underRule has inv, being sent to c, keep the late fee's rule it is sent
// under now (lateFeeRule) with what it says, which the settings v give, and
// has its terms state the rule. Terms left to be written from the terms in
// words are written out with the rule's sentence, in c's language, as its
// foot prints them from then on; terms written for the invoice are its own,
// and stay as they are, as whoever wrote them saw the sentence in the box
// they changed.
func (s *Service) underRule(v settings.Values, inv *models.Invoice, c models.Customer) {
	inv.SentAs.LateFee = lateFeeRule(v.LateFees, inv, c)
	if inv.SentAs.LateFee != nil && inv.TermsText == "" {
		inv.TermsText = s.sending.Documents.LateFeeTerms(c.Locale(), inv.TermsDays, *inv.SentAs.LateFee, inv.Currency)
	}
}

// feeable reports whether a late fee may be added to inv, read as autopay
// stands with it now (autopayStands), on today, whatever its rule says of the
// day: it is due and overdue, was not left out of late fees, and nothing else
// is collecting it. That is autopay, with tries left, whose customer its own
// emails ask; or a bank payment clearing towards it, whose customer paid what
// they meant to while the bank has yet to say whether it went through. Nor is
// one autopay marked uncollectible after its last try, which is no longer
// chased.
func feeable(inv *models.Invoice, today string) bool {
	return inv.IsOverdue(today) && !inv.LateFeesOff && inv.AmountClearing == 0 &&
		!slices.Contains(models.AutopayQuietStates, inv.AutopayState)
}

// AddLateFees adds the day's late fees, and says how many it added: one to
// each invoice feeable whose next fee (models.Invoice.NextLateFee) is due by
// today, by the rule it was sent under, while Settings › Late fees adds them
// and its customer is on the lists and not left out of them.
//
// A day the run did not come is caught up by the next, which adds the fee
// due then, dated the day it is added; the next is due from that day, so
// fees missed never come at once. Each fee is its own transaction (addFee).
// One that meets trouble, such as the database, is left to the next run, and
// the others are still added; the last such trouble is returned.
func (s *Service) AddLateFees(ctx context.Context) (int, error) {
	if !s.settings.Current().LateFees.AddFees {
		return 0, nil
	}
	today := s.Today()
	ids, err := s.feesDue(ctx, today)
	if err != nil {
		return 0, err
	}
	added := 0
	var trouble error
	for _, id := range ids {
		ok, err := s.addFee(ctx, id, today)
		if ctx.Err() != nil {
			return added, ctx.Err()
		}
		if err != nil {
			trouble = err
			s.log.Error("late fee not added; trying again at the next run", "invoice", id, "error", err)
			continue
		}
		if ok {
			added++
		}
	}
	return added, trouble
}

// feesDue are the invoices a late fee is due on by today, as AddLateFees
// finds them, the longest overdue first. The rule an invoice was sent under
// is in what it said, which no engine reads alike, so the overdue invoices
// are read and their rules worked out here.
func (s *Service) feesDue(ctx context.Context, today string) ([]uint64, error) {
	listed := s.db.WithContext(ctx).Model(&models.Customer{}).Select("id").
		Where("archived_at IS NULL AND late_fees_off = ?", false)
	var overdue []models.Invoice
	if err := s.db.WithContext(ctx).
		Select("id", "customer_id", "subscription_id", "status", "due_on", "sent_as", "autopay_state", "ways_off").
		Where("status = ? AND late_fees_off = ? AND due_on < ? AND amount_clearing = ? AND autopay_state <> ?",
			models.InvoiceDue, false, today, 0, models.AutopayUncollectible).
		Where("customer_id IN (?)", listed).Order("due_on, id").Find(&overdue).Error; err != nil {
		return nil, fmt.Errorf("find the overdue invoices: %w", err)
	}
	if err := s.autopayStands(ctx, s.db, utils.Pointers(overdue)...); err != nil {
		return nil, err
	}
	overdue = slices.DeleteFunc(overdue, func(inv models.Invoice) bool {
		return inv.SentAs == nil || inv.SentAs.LateFee == nil || !feeable(&inv, today)
	})
	ids := make([]uint64, len(overdue))
	for i, inv := range overdue {
		ids[i] = inv.ID
	}
	fees, err := feesOfEach(ctx, s.db, ids)
	if err != nil {
		return nil, err
	}
	var due []uint64
	for _, inv := range overdue {
		if day, ok := inv.NextLateFee(fees[inv.ID]); ok && day <= today {
			due = append(due, inv.ID)
		}
	}
	return due, nil
}

// addFee adds the late fee due by today on the invoice with id, and reports
// whether it did. One no longer due a fee, being paid, void or left out
// since it was found, or another run having added it, is left alone.
//
// The invoice is locked first, and everything checked again, its fees read
// among it: so a second run, or another instance's, adds nothing more,
// whatever Settings came to meanwhile. The index on each fee's place among
// the invoice's says the same, should anything get past that. The fee is
// worked out as feeOn says, raises the invoice's Total, and is told to the
// customer when Settings › Late fees says to.
func (s *Service) addFee(ctx context.Context, id uint64, today string) (bool, error) {
	var added bool
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		added = false
		var inv models.Invoice
		err := db.LockForUpdate(tx.WithContext(ctx)).Take(&inv, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the invoice to add a late fee to: %w", err)
		}
		if err := s.autopayStands(ctx, tx, &inv); err != nil {
			return err
		}
		v := s.settings.Current()
		if !v.LateFees.AddFees || !feeable(&inv, today) {
			return nil
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		if c.ArchivedAt != nil || c.LateFeesOff {
			return nil
		}
		fees, err := feesOf(ctx, tx, inv.ID)
		if err != nil {
			return err
		}
		if day, ok := inv.NextLateFee(fees); !ok || day > today {
			return nil
		}
		f, err := s.feeOn(ctx, v, &inv, &c)
		if err != nil || f.Amount == 0 {
			return err
		}
		now := s.now()
		f.InvoiceID, f.FeeNo, f.AddedOn, f.AddedAt = inv.ID, len(fees)+1, today, now
		if err := tx.WithContext(ctx).Create(f).Error; err != nil {
			return fmt.Errorf("add the late fee: %w", err)
		}
		inv.Total, inv.AmountFees, inv.UpdatedAt = inv.Total+f.Total, inv.AmountFees+f.Total, now
		if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(map[string]any{
			"total": inv.Total, "amount_fees": inv.AmountFees, "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("add the late fee to the invoice: %w", err)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.System, Action: ActionLateFeeAdded, Details: feeDetails(inv, *f),
			About: audit.Invoice(inv.ID, inv.CustomerID),
		}); err != nil {
			return err
		}
		if v.LateFees.TellCustomer {
			if err := s.queueLateFee(ctx, tx, &inv, c, *f, append(fees, *f)); err != nil {
				return err
			}
		}
		added = true
		return nil
	})
	return added, err
}

// feeOn is the late fee due on inv, to c, by the rule it was sent under:
// its rate of what inv owes less the fees standing on it, which take no fee
// themselves, and never less than the smallest. When Settings › Taxes, in v,
// taxes late fees, it is taxed as a taxable line would be, at c's rates
// today. Its Amount is nothing when inv owes nothing but fees.
func (s *Service) feeOn(ctx context.Context, v settings.Values, inv *models.Invoice, c *models.Customer,
) (*models.LateFee, error) {
	r := inv.SentAs.LateFee
	base := inv.Balance() - inv.AmountFees
	f := &models.LateFee{Base: base, Rate: r.Rate, Smallest: r.Smallest, Amount: r.Fee(base), Taxes: []models.LateFeeTax{}}
	f.Total = f.Amount
	if f.Amount == 0 || !v.Taxes.LateFees {
		return f, nil
	}
	w, err := s.work(ctx, c, s.Today(), []line{{InvoiceLine: models.InvoiceLine{
		Kind: models.LineItem, Quantity: 1000, UnitPrice: f.Amount, Taxable: true,
	}}})
	if err != nil {
		return nil, err
	}
	f.Amount, f.Tax, f.Total = w.Subtotal, w.TaxTotal, w.Total
	for _, x := range w.Taxes {
		f.Taxes = append(f.Taxes, models.LateFeeTax{
			Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: x.Rate, Amount: x.Amount,
		})
	}
	return f, nil
}

// feeDetails are what the trail keeps of fee f on inv: the invoice as it
// stands with it or without it, its number, and the fee, its tax and the rule
// it was worked out by, which History says beside it.
func feeDetails(inv models.Invoice, f models.LateFee) map[string]any {
	ds := details(inv)
	ds["number"], ds["fee_no"], ds["added_on"] = *inv.Number, f.FeeNo, f.AddedOn
	ds["amount"], ds["tax"], ds["fee_total"], ds["rate"], ds["smallest"] = f.Amount, f.Tax, f.Total, f.Rate, f.Smallest
	return ds
}

// queueLateFee emails c that f was added to inv, through tx, to each address
// the invoice goes to, each with a fresh link: the fee, what is owed now, and
// the day the next comes if it is still unpaid then, by fees, the invoice's
// with f among them, which would be f again while nothing changes. The PDF
// goes with it when Settings › Invoices & quotes says invoices carry theirs,
// printed with the fee. Each is keyed by the fee and the address's place, so
// that each is queued once.
func (s *Service) queueLateFee(ctx context.Context, tx *gorm.DB, inv *models.Invoice, c models.Customer,
	f models.LateFee, fees []models.LateFee,
) error {
	v, loc := s.settings.Current(), c.Locale()
	next, more := inv.NextLateFee(fees)
	_, err := s.mailEach(ctx, tx, inv, c, inv.SendTo, func(at int, who mail.Address, l models.DocumentLink) mailer.Message {
		params := s.emailParams(*inv, c, v.General.DateFormat, s.sending.Links.URL(l))
		params["due_full"], params["fee"] = loc.FullDay(inv.DueOn), loc.Money(f.Total, inv.Currency)
		if more {
			params["next_full"], params["next_fee"] = loc.FullDay(next), loc.Money(f.Total, inv.Currency)
		}
		return mailer.Message{
			Template: mailer.TemplateLateFee, Language: c.Language, To: who, Params: params, CustomerID: &c.ID,
			Document:  &mailer.Document{Kind: models.LinkInvoice, ID: inv.ID, AttachPDF: v.Invoicing.AttachPDF},
			DedupeKey: fmt.Sprintf("late_fee:%d:%d:%d", inv.ID, f.FeeNo, at),
		}
	})
	return err
}

// RemoveLateFee removes the late fee numbered fee from the invoice numbered
// number, as by asked, and returns the invoice as its page shows it then. The
// fee is kept, marked removed, and comes off the invoice's Total; the next
// fee is still due when it would have been, and the one removed no longer
// counts towards the most the invoice takes. Nobody is emailed.
//
// A fee removed already, and one on a void invoice, are refused. So is one
// whose invoice has been paid, or has a bank payment clearing towards it,
// more than it comes to without the fee: that money would pay nothing, so the
// payment is refunded instead. An invoice that owes nothing more once the fee
// is off is paid, on the day the last of its money came in.
func (s *Service) RemoveLateFee(ctx context.Context, by audit.Actor, number string, fee uint64) (*Sent, error) {
	var out *Sent
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		inv, err := lockedSent(ctx, tx, number)
		if err != nil {
			return err
		}
		var f models.LateFee
		err = tx.WithContext(ctx).Where("invoice_id = ? AND fee_no = ?", inv.ID, fee).Take(&f).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apierr.NotFound("%s has no late fee %d.", number, fee)
		}
		if err != nil {
			return fmt.Errorf("find the late fee: %w", err)
		}
		if !f.Standing() {
			return apierr.Conflict("That late fee was removed from %s already.", number)
		}
		if inv.Status == models.InvoiceVoid {
			return apierr.Conflict("%s was voided, so nothing is owed on it.", number)
		}
		total := inv.Total - f.Total
		if in := inv.AmountPaid + inv.AmountClearing; in > total {
			return apierr.Conflict("%s has been paid %s, more than it comes to without the late fee: refund the "+
				"payment instead.", number, utils.Amount(in, inv.Currency))
		}
		now := s.now()
		if err := tx.WithContext(ctx).Model(&models.LateFee{}).Where("id = ?", f.ID).
			Updates(map[string]any{"removed_at": now, "removed_by": by.Name}).Error; err != nil {
			return fmt.Errorf("remove the late fee: %w", err)
		}
		changes := map[string]any{"total": total, "amount_fees": inv.AmountFees - f.Total, "updated_at": now}
		if inv.Status == models.InvoiceDue && inv.AmountClearing == 0 && inv.AmountPaid == total {
			day, err := s.paidInFullOn(ctx, tx, inv.ID)
			if err != nil {
				return err
			}
			changes["status"], changes["paid_on"] = models.InvoicePaid, day
		}
		if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(changes).Error; err != nil {
			return fmt.Errorf("take the late fee off the invoice: %w", err)
		}
		if err := tx.WithContext(ctx).Take(inv, inv.ID).Error; err != nil {
			return fmt.Errorf("read the invoice again: %w", err)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionLateFeeRemoved, Details: feeDetails(*inv, f), About: audit.Invoice(inv.ID, inv.CustomerID),
		}); err != nil {
			return err
		}
		out, err = s.sent(ctx, tx, inv)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("late fee removed", "invoice", out.Invoice.ID, "number", number, "fee", fee, "by", by.Name)
	return out, nil
}

// paidInFullOn is the day the last of the money towards the invoice with id
// came in, through tx, as the payments' service has it: the latest day a
// payment towards it was received, or cleared for a bank payment, or account
// credit was applied to it. An invoice nothing paid, which a fee taken off
// leaves owing nothing only when it came to nothing, is paid today.
func (s *Service) paidInFullOn(ctx context.Context, tx *gorm.DB, id uint64) (string, error) {
	var day *string
	err := tx.WithContext(ctx).Model(&models.PaymentAllocation{}).
		Joins("JOIN payments ON payments.id = payment_allocations.payment_id").
		Where("payment_allocations.invoice_id = ? AND payments.status IN ?", id, paidIn).
		Select("MAX(CASE WHEN payment_allocations.applied_on <> '' THEN payment_allocations.applied_on " +
			"WHEN payments.cleared_on <> '' THEN payments.cleared_on ELSE payments.received_on END)").Scan(&day).Error
	if err != nil {
		return "", fmt.Errorf("find the day the invoice was paid: %w", err)
	}
	if day == nil || *day == "" {
		return s.Today(), nil
	}
	return *day, nil
}

// feesOf are the late fees of the invoice with id, those removed among them,
// in the order they were added.
func feesOf(ctx context.Context, tx *gorm.DB, id uint64) ([]models.LateFee, error) {
	each, err := feesOfEach(ctx, tx, []uint64{id})
	if err != nil {
		return nil, err
	}
	return each[id], nil
}

// feesOfEach are feesOf for each of the invoices whose keys are ids, by key,
// read in one statement for them all.
func feesOfEach(ctx context.Context, tx *gorm.DB, ids []uint64) (map[uint64][]models.LateFee, error) {
	out := make(map[uint64][]models.LateFee, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var fees []models.LateFee
	if err := tx.WithContext(ctx).Where("invoice_id IN ?", ids).Order("invoice_id, fee_no").Find(&fees).Error; err != nil {
		return nil, fmt.Errorf("read the invoices' late fees: %w", err)
	}
	for _, f := range fees {
		out[f.InvoiceID] = append(out[f.InvoiceID], f)
	}
	return out, nil
}

// standingFees are the late fees standing on the invoice with id, the first
// added first, as its totals print them under its taxes; never nil, so that
// an invoice with none lists none rather than nothing.
func standingFees(ctx context.Context, tx *gorm.DB, id uint64) ([]models.LateFee, error) {
	fees, err := feesOf(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return append([]models.LateFee{}, slices.DeleteFunc(fees, func(f models.LateFee) bool { return !f.Standing() })...), nil
}
