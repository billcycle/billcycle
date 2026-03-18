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
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// ActionRefunded is the trail's entry for money given back from a payment.
const ActionRefunded = "payments.refunded"

// maxNote is the longest note a refund keeps, in bytes, as its column holds.
const maxNote = 1000

// RefundInput is money to give back from a payment, as staff ask for it.
type RefundInput struct {
	// Amount is how much goes back, in minor units of the payment's
	// currency: all that has not gone back yet, or part of it.
	Amount int64
	// Reason is why, one of models.RefundReasons, and Note what staff write
	// with it, which Other needs, as it says nothing itself.
	Reason string
	Note   string
	// Invoice is the number of the invoice the refund is asked for from, on
	// that invoice's page, which it comes off first; "" leaves it to come
	// off the invoices the payment paid, the last it paid first.
	Invoice string
}

// Given is a refund as its payment's page lists it, with how much of it came
// off each invoice, in the order it came off them.
type Given struct {
	Refund models.Refund
	Off    []Paid
}

// Refunded is what has gone back of the payment so far.
func (f *Found) Refunded() int64 {
	var out int64
	for _, g := range f.Refunds {
		out += g.Refund.Amount
	}
	return out
}

// Refund records money given back from the payment numbered number, all of
// what it paid or part of it, as in says, and answers the payment as its page
// then shows it. The refund comes off the invoices the payment paid: the one
// it was asked for from first, then the rest, the last it paid first, each by
// no more than the payment paid it less what went back from it already. Each
// is owed that much again, and one that was paid is due again, as the refund
// window says: the money that paid it is not there any more. The payment is
// part refunded, or refunded once all of it has gone back.
//
// A payment recorded by hand was given back outside BillCycle, by check or by
// transfer, and this records that it was, so that what its invoices are owed
// is right. Only money that came in, and has not all gone back, can go back.
func (s *Service) Refund(ctx context.Context, by audit.Actor, number string, in RefundInput) (*Found, error) {
	r, err := s.refund(in)
	if err != nil {
		return nil, err
	}
	r.RefundedBy = utils.Truncate(by.Name, 255)
	var out *Found
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var p models.Payment
		err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ?", strings.TrimSpace(number)).Take(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apierr.NotFound("There is no payment %s.", number)
		}
		if err != nil {
			return fmt.Errorf("find the payment: %w", err)
		}
		if err := canGoBack(p); err != nil {
			return err
		}
		invs, rooms, err := roomsOf(ctx, tx, p)
		if err != nil {
			return err
		}
		var left int64
		for _, room := range rooms {
			left += room
		}
		if r.Amount > left {
			return invalid("amount", "No more than %s of %s can go back.", utils.Money(left, p.Currency), p.Number)
		}
		order, err := offFirst(p, invs, strings.TrimSpace(in.Invoice))
		if err != nil {
			return err
		}
		now := s.now()
		r.PaymentID, r.RefundedOn, r.CreatedAt = p.ID, s.Today(), now
		if err := tx.WithContext(ctx).Create(&r).Error; err != nil {
			return fmt.Errorf("record the refund: %w", err)
		}
		off, err := takeOff(ctx, tx, r, order, rooms, now)
		if err != nil {
			return err
		}
		status := models.PaymentPartRefunded
		if r.Amount == left {
			status = models.PaymentRefunded
		}
		if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
			Updates(map[string]any{"status": status, "updated_at": now}).Error; err != nil {
			return fmt.Errorf("mark %s refunded: %w", p.Number, err)
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
			return fmt.Errorf("find the payment's customer: %w", err)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionRefunded, About: audit.Payment(p.ID, c.ID),
			Details: map[string]any{
				"number": p.Number, "customer": c.Name, "amount": r.Amount, "currency": p.Currency,
				"reason": r.Reason, "note": r.Note, "invoices": off,
			},
		}); err != nil {
			return err
		}
		var kept models.Payment
		if err := tx.WithContext(ctx).Take(&kept, p.ID).Error; err != nil {
			return fmt.Errorf("read back the payment: %w", err)
		}
		out, err = s.with(ctx, tx, kept)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("payment refunded", "payment", out.Payment.ID, "number", out.Payment.Number, "amount", in.Amount,
		"by", by.Name)
	return out, nil
}

// refund is what in says of the refund itself, checked: how much, why, and
// what staff wrote with it, on one line.
func (s *Service) refund(in RefundInput) (models.Refund, error) {
	r := models.Refund{
		Amount: in.Amount, Reason: strings.TrimSpace(in.Reason), Note: strings.Join(strings.Fields(in.Note), " "),
	}
	switch {
	case r.Amount <= 0:
		return r, invalid("amount", "Type how much goes back.")
	case r.Amount > maxAmount:
		return r, invalid("amount", "That is more than a payment can be.")
	case !slices.Contains(models.RefundReasons, r.Reason):
		return r, invalid("reason", "Choose why it goes back.")
	case !utf8.ValidString(r.Note):
		return r, invalid("note", "That is not text.")
	case len(r.Note) > maxNote:
		return r, invalid("note", "That is too long: %d characters at most.", maxNote)
	case r.Reason == models.RefundOther && r.Note == "":
		return r, invalid("note", "Say why it goes back.")
	}
	return r, nil
}

// canGoBack refuses a payment none of whose money can go back: one still
// clearing, one that failed, and one all of which went back already.
func canGoBack(p models.Payment) error {
	switch p.Status {
	case models.PaymentPending:
		return apierr.Conflict("%s has not cleared yet: it can be refunded once it has.", p.Number)
	case models.PaymentFailed:
		return apierr.Conflict("%s failed, so no money came in to give back.", p.Number)
	case models.PaymentRefunded:
		return apierr.Conflict("%s has been refunded in full already.", p.Number)
	}
	return nil
}

// roomsOf is the invoices p paid, in the order it paid them, each locked for
// the rest of tx, and how much of what p paid each can still give back, by
// its key: what p paid it, less what went back from it already. A payment
// recorded against one of them at the same moment waits to see what this
// leaves owed.
func roomsOf(ctx context.Context, tx *gorm.DB, p models.Payment) ([]models.Invoice, map[uint64]int64, error) {
	var shares []models.PaymentAllocation
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Order("id").Find(&shares).Error; err != nil {
		return nil, nil, fmt.Errorf("read what the payment paid: %w", err)
	}
	rooms := make(map[uint64]int64, len(shares))
	ids := make([]uint64, len(shares))
	for i, a := range shares {
		rooms[a.InvoiceID] += a.Amount
		ids[i] = a.InvoiceID
	}
	var back []models.RefundAllocation
	if err := tx.WithContext(ctx).Model(&models.RefundAllocation{}).Select("refund_allocations.*").
		Joins("JOIN refunds ON refunds.id = refund_allocations.refund_id").
		Where("refunds.payment_id = ?", p.ID).Find(&back).Error; err != nil {
		return nil, nil, fmt.Errorf("read what went back of the payment: %w", err)
	}
	for _, b := range back {
		rooms[b.InvoiceID] -= b.Amount
	}
	var found []models.Invoice
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, nil, fmt.Errorf("find the invoices the payment paid: %w", err)
	}
	invs := make([]models.Invoice, 0, len(shares))
	for _, id := range ids {
		if at := slices.IndexFunc(found, func(inv models.Invoice) bool { return inv.ID == id }); at >= 0 {
			invs = append(invs, found[at])
		}
	}
	return invs, rooms, nil
}

// offFirst is the order a refund of p comes off invs, the invoices it paid in
// the order it paid them: the one numbered first, when the refund was asked
// for from its page, then the rest, the last paid first.
func offFirst(p models.Payment, invs []models.Invoice, first string) ([]models.Invoice, error) {
	out := slices.Clone(invs)
	slices.Reverse(out)
	if first == "" {
		return out, nil
	}
	at := slices.IndexFunc(out, func(inv models.Invoice) bool { return *inv.Number == first })
	if at < 0 {
		return nil, invalid("invoice", "%s paid nothing towards %s.", p.Number, first)
	}
	// The one asked for is taken out of the list before the rest close up
	// over it, which clears where it was.
	chosen := out[at]
	return append([]models.Invoice{chosen}, slices.Delete(out, at, at+1)...), nil
}

// takeOff takes refund r off the invoices in order, through tx, each by as
// much as its room allows until all of r is taken: it records how much came
// off each, and each invoice is owed that much again, one that was paid due
// again. It is what the trail says of each invoice: its number, how much came
// off it, and whether that made it due again.
func takeOff(ctx context.Context, tx *gorm.DB, r models.Refund, order []models.Invoice, rooms map[uint64]int64,
	now time.Time) ([]map[string]any, error) {
	out := []map[string]any{}
	rest := r.Amount
	for _, inv := range order {
		amount := min(rest, rooms[inv.ID])
		if amount <= 0 {
			continue
		}
		rest -= amount
		share := models.RefundAllocation{RefundID: r.ID, InvoiceID: inv.ID, Amount: amount}
		if err := tx.WithContext(ctx).Create(&share).Error; err != nil {
			return nil, fmt.Errorf("record what the refund came off: %w", err)
		}
		changes := map[string]any{"amount_paid": inv.AmountPaid - amount, "updated_at": now}
		due := inv.Status == models.InvoicePaid
		if due {
			changes["status"], changes["paid_on"] = models.InvoiceDue, ""
		}
		if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(changes).Error; err != nil {
			return nil, fmt.Errorf("mark %s owed again: %w", *inv.Number, err)
		}
		out = append(out, map[string]any{"number": *inv.Number, "amount": amount, "due": due})
		if rest == 0 {
			break
		}
	}
	return out, nil
}

// refundsOf is what went back of p, read through tx, the first first, each
// with how much came off each of the invoices p paid, which are those in
// paid.
func refundsOf(ctx context.Context, tx *gorm.DB, p models.Payment, paid []Paid) ([]Given, error) {
	var rs []models.Refund
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Order("id").Find(&rs).Error; err != nil {
		return nil, fmt.Errorf("read the payment's refunds: %w", err)
	}
	out := make([]Given, 0, len(rs))
	if len(rs) == 0 {
		return out, nil
	}
	ids := make([]uint64, len(rs))
	for i, r := range rs {
		ids[i] = r.ID
	}
	var offs []models.RefundAllocation
	if err := tx.WithContext(ctx).Where("refund_id IN ?", ids).Order("id").Find(&offs).Error; err != nil {
		return nil, fmt.Errorf("read what the refunds came off: %w", err)
	}
	for _, r := range rs {
		g := Given{Refund: r, Off: []Paid{}}
		for _, o := range offs {
			if o.RefundID != r.ID {
				continue
			}
			at := slices.IndexFunc(paid, func(x Paid) bool { return x.Invoice.ID == o.InvoiceID })
			if at >= 0 {
				g.Off = append(g.Off, Paid{Invoice: paid[at].Invoice, Amount: o.Amount})
			}
		}
		out = append(out, g)
	}
	return out, nil
}
