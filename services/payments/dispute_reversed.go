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
	"encoding/json"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// lossReversed undoes what the loss of p's dispute d recorded, refund r,
// now that the dispute was decided for the business after all, by a late
// win or a dispute withdrawn late: the money came back. The refund is
// kept, reversed on today, where the business is, so that a statement
// still shows the money going back on the day it went, and shows it
// coming back on this one, and the payment's page lists the loss, marked
// reversed. What it came off each invoice is deleted, as the money is
// back: each invoice is paid that much again, and paid once that leaves it
// owing nothing; the credit it took off them, and what it took of the
// payment's own credit, are the payment's again; and the payment stands
// where its other refunds leave it. Nothing else counts a reversed loss as
// money gone (models.Refund.Reversed). The trail says the money came back,
// how much, and what it paid again, and Home lists it. Its other refunds
// are rs.
//
// That holds while each invoice still owes at least what came off it, as
// nothing else paid it meanwhile. One the customer paid again since, voided,
// or with a bank payment clearing towards it, cannot take the money back
// without being paid twice: the refund then stands, the payment is out of
// dispute, and the trail and Home say the money came back, for staff to
// record by hand (reversedByHand).
func (s *Service) lossReversed(ctx context.Context, tx *gorm.DB, p models.Payment, d provider.Dispute,
	rs []models.Refund, r models.Refund,
) error {
	var offs []models.RefundAllocation
	if err := tx.WithContext(ctx).Where("refund_id = ?", r.ID).Order("id").Find(&offs).Error; err != nil {
		return fmt.Errorf("read what the dispute of %s took off its invoices: %w", p.Number, err)
	}
	owed, ids := map[uint64]int64{}, []uint64{}
	var onInvoices int64
	for _, o := range offs {
		if _, ok := owed[o.InvoiceID]; !ok {
			ids = append(ids, o.InvoiceID)
		}
		owed[o.InvoiceID] += o.Amount
		onInvoices += o.Amount
	}
	var found []models.Invoice
	if len(ids) > 0 {
		if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id IN ?", ids).Find(&found).Error; err != nil {
			return fmt.Errorf("find the invoices the dispute of %s took money off: %w", p.Number, err)
		}
	}
	invs := make([]models.Invoice, 0, len(ids))
	for _, id := range ids {
		if at := slices.IndexFunc(found, func(inv models.Invoice) bool { return inv.ID == id }); at >= 0 &&
			found[at].Payable() >= owed[id] {
			invs = append(invs, found[at])
		}
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return fmt.Errorf("find the payment's customer: %w", err)
	}
	if len(invs) < len(ids) {
		return s.reversedByHand(ctx, tx, p, c, d, rs, r)
	}
	// A refund comes off what the payment paid an invoice as it came in
	// first, and only then off the credit it applied to it later (takeOff),
	// all the payment's refunds of it counted: the credit this one took off
	// is what it took beyond what the others left of the first.
	var shares []models.PaymentAllocation
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Find(&shares).Error; err != nil {
		return fmt.Errorf("read what %s paid: %w", p.Number, err)
	}
	var back []models.RefundAllocation
	if err := tx.WithContext(ctx).Model(&models.RefundAllocation{}).Select("refund_allocations.*").
		Joins("JOIN refunds ON refunds.id = refund_allocations.refund_id").
		Where("refunds.payment_id = ?", p.ID).Find(&back).Error; err != nil {
		return fmt.Errorf("read what went back of %s: %w", p.Number, err)
	}
	direct, gone := map[uint64]int64{}, map[uint64]int64{}
	for _, a := range shares {
		if !a.FromCredit {
			direct[a.InvoiceID] += a.Amount
		}
	}
	for _, b := range back {
		gone[b.InvoiceID] += b.Amount
	}
	now := s.now()
	if err := tx.WithContext(ctx).Where("refund_id = ?", r.ID).Delete(&models.RefundAllocation{}).Error; err != nil {
		return fmt.Errorf("take back what the dispute of %s took off its invoices: %w", p.Number, err)
	}
	if err := tx.WithContext(ctx).Model(&models.Refund{}).Where("id = ?", r.ID).
		Updates(map[string]any{"reversed_on": s.Today(), "reversed_at": now}).Error; err != nil {
		return fmt.Errorf("mark the refund the dispute of %s made reversed: %w", p.Number, err)
	}
	// What the refund took of what no invoice took is the payment's credit
	// again. The payment stands where its other refunds leave it, and only
	// then are the invoices paid, so that one paid in full again is paid on
	// the day the payment came in (PaidInFullOn).
	unapplied := r.Amount - r.Fee - onInvoices
	status := refundedBy(p, slices.DeleteFunc(slices.Clone(rs), func(x models.Refund) bool {
		return x.ID == r.ID
	}))
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
		Updates(map[string]any{"status": status, "unapplied": p.Unapplied + unapplied, "updated_at": now}).
		Error; err != nil {
		return fmt.Errorf("give %s back what its dispute took: %w", p.Number, err)
	}
	paid := make([]map[string]any, 0, len(invs))
	for _, inv := range invs {
		amount, changes := owed[inv.ID], map[string]any{"updated_at": now}
		credit := max(gone[inv.ID]-direct[inv.ID], 0) - max(gone[inv.ID]-amount-direct[inv.ID], 0)
		if credit > 0 {
			changes["amount_credit"] = inv.AmountCredit + credit
		}
		full, err := paidMore(ctx, tx, inv, amount, changes)
		if err != nil {
			return err
		}
		paid = append(paid, map[string]any{"number": numberOf(inv), "amount": amount, "paid": full})
	}
	details := reversal(p, c, d, r, true)
	details["invoices"], details["now"] = paid, status
	if unapplied > 0 {
		details["unapplied"] = unapplied
	}
	s.log.Warn("payment dispute lost reversed", "payment", p.ID, "number", p.Number, "dispute", d.ID,
		"amount", r.Amount)
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: audit.Actor{Kind: models.ActorSystem, Name: providerName(p.Provider)}, Action: ActionDisputeReversed,
		About: audit.Payment(p.ID, c.ID), Details: details,
	})
}

// reversedByHand takes p, whose lost dispute d was reversed after its
// invoices changed, out of dispute, as its refunds rs leave it, and says in
// the trail that the money its loss took, refund r, came back, which staff
// record by hand: BillCycle cannot tell what of it the customer is owed.
// Told again, it says so once (lastWord). Home lists it.
func (s *Service) reversedByHand(ctx context.Context, tx *gorm.DB, p models.Payment, c models.Customer,
	d provider.Dispute, rs []models.Refund, r models.Refund,
) error {
	if err := s.outOfDispute(ctx, tx, p, rs); err != nil {
		return err
	}
	said, err := lastWord(ctx, tx, p, d.ID)
	if err != nil || (said.action == ActionDisputeReversed && !said.settled) {
		return err
	}
	s.log.Error("payment dispute lost reversed after its invoices changed, left to staff", "payment", p.ID,
		"number", p.Number, "dispute", d.ID, "amount", r.Amount)
	return audit.Record(ctx, tx, s.now(), audit.Event{
		Actor: audit.Actor{Kind: models.ActorSystem, Name: providerName(p.Provider)}, Action: ActionDisputeReversed,
		About: audit.Payment(p.ID, c.ID), Details: reversal(p, c, d, r, false),
	})
}

// reversal is what the trail says of p's lost dispute d reversed, whose
// loss made refund r: whether BillCycle put the money back (settled), or
// left it to staff.
func reversal(p models.Payment, c models.Customer, d provider.Dispute, r models.Refund, settled bool,
) map[string]any {
	return map[string]any{
		"number": p.Number, "customer": c.Name, "amount": r.Amount, "fee": r.Fee, "currency": p.Currency,
		"card": p.CardBrand, "last4": p.Last4, "provider": p.Provider, "dispute": d.ID, "settled": settled,
	}
}

// noteLoss says in p's trail what its lost dispute d left for staff to look
// into at the provider, as action, with details besides those every such
// entry has. Told again, it says so once, unless the dispute was decided
// another way since (lastWord): lost again after a late win, it is said
// again.
func (s *Service) noteLoss(ctx context.Context, tx *gorm.DB, p models.Payment, action string, d provider.Dispute,
	details map[string]any,
) error {
	said, err := lastWord(ctx, tx, p, d.ID)
	if err != nil || said.action == action {
		return err
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return fmt.Errorf("find the payment's customer: %w", err)
	}
	details["number"], details["customer"], details["provider"], details["dispute"] = p.Number, c.Name,
		p.Provider, d.ID
	return audit.Record(ctx, tx, s.now(), audit.Event{
		Actor: audit.Actor{Kind: models.ActorSystem, Name: providerName(p.Provider)}, Action: action,
		About: audit.Payment(p.ID, c.ID), Details: details,
	})
}

// lostBefore reports whether BillCycle recorded p's dispute id as lost: by
// the refund the loss made, while it stands, or, for one that took
// nothing, by the trail's last word on it (lastWord), which a late win
// since takes the place of.
func lostBefore(ctx context.Context, tx *gorm.DB, p models.Payment, id string) (bool, error) {
	var n int64
	if err := tx.WithContext(ctx).Model(&models.Refund{}).
		Where("payment_id = ? AND reason = ? AND provider_refund = ? AND reversed_on = ?", p.ID,
			models.RefundDisputeLost, id, "").
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("read the refunds of %s: %w", p.Number, err)
	}
	if n > 0 {
		return true, nil
	}
	said, err := lastWord(ctx, tx, p, id)
	return said.action == ActionDisputeOver || said.action == ActionDisputeCurrency, err
}

// disputeWords are the trail's entries that say how one of a payment's
// disputes ended: won, an inquiry closed, a loss reversed, a loss noted
// for staff, and the refund a loss made, whose provider_refund is the
// dispute's ID.
var disputeWords = []string{
	ActionDisputeWon, ActionInquiryClosed, ActionDisputeReversed, ActionDisputeOver, ActionDisputeCurrency,
	ActionRefunded,
}

// word is what a trail's entry said of how one of a payment's disputes
// ended: its action, and of a reversal whether BillCycle put the money back
// itself. The zero word is nothing said.
type word struct {
	action  string
	settled bool
}

// disputeSaid is what an entry of one of disputeWords, action, with details,
// said, and of which dispute; a refund not made by a dispute's loss says
// nothing of one.
func disputeSaid(action, details string) (string, word) {
	var said struct {
		Dispute        string `json:"dispute"`
		Settled        bool   `json:"settled"`
		Reason         string `json:"reason"`
		ProviderRefund string `json:"provider_refund"`
	}
	_ = json.Unmarshal([]byte(details), &said)
	if action == ActionRefunded {
		if said.Reason != models.RefundDisputeLost {
			return "", word{}
		}
		return said.ProviderRefund, word{action: action}
	}
	return said.Dispute, word{action: action, settled: said.Settled}
}

// lastWord is the last thing p's trail said of how its dispute id ended,
// as a later entry takes the place of an earlier one: a dispute lost, then
// won late, was won. It is how an end told again, by a replay or the
// catch-up, is said once, and how Home tells which notes still stand
// (DisputeNotes).
func lastWord(ctx context.Context, tx *gorm.DB, p models.Payment, id string) (word, error) {
	var entries []models.Activity
	if err := tx.WithContext(ctx).
		Where("subject_kind = ? AND subject_id = ? AND action IN ?", models.SubjectPayment, p.ID, disputeWords).
		Order("occurred_at").Order("id").Find(&entries).Error; err != nil {
		return word{}, fmt.Errorf("read the trail of %s: %w", p.Number, err)
	}
	var last word
	for _, e := range entries {
		if of, said := disputeSaid(e.Action, e.Details); of == id && said.action != "" {
			last = said
		}
	}
	return last, nil
}
