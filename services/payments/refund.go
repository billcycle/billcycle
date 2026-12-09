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
	"math/big"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// ActionRefunded is the trail's entry for money given back from a payment.
const ActionRefunded = "payments.refunded"

// maxNote is the longest note a refund keeps, in bytes, as its column holds.
const maxNote = 1000

// RefundInput is money to give back from a payment, as staff ask for it.
type RefundInput struct {
	// Amount is how much goes back, in minor units of the payment's
	// currency: all that has not gone back yet, or part of it, the card fee
	// counted in when it goes back too.
	Amount int64
	// Fee gives back the card fee the payment carried on top as well, as
	// "Give back the card fee too" asks; without it the business keeps the
	// fee, and only what was paid towards invoices goes back.
	Fee bool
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

// Refunded is what has gone back of the payment so far, the card fee given
// back counted in. A lost dispute's money that came back (Reversed) is the
// business's again, and counts for nothing.
func (f *Found) Refunded() int64 {
	var out int64
	for _, g := range f.Refunds {
		if !g.Refund.Reversed() {
			out += g.Refund.Amount
		}
	}
	return out
}

// Left is what of the payment can still go back: of what it paid, towards
// invoices or not, and of the card fee it carried on top. A payment that
// cannot be refunded at all, clearing or failed, has nothing left.
func (f *Found) Left() (amount, fee int64) {
	if canGoBack(f.Payment) != nil {
		return 0, 0
	}
	rs := make([]models.Refund, len(f.Refunds))
	for i, g := range f.Refunds {
		rs[i] = g.Refund
	}
	return left(f.Payment, rs)
}

// left is what of p can still go back once the refunds rs have: of what it
// paid, towards invoices or not, and of its card fee. A lost dispute's
// money that came back (Reversed) went back and came back again, so it
// takes nothing.
func left(p models.Payment, rs []models.Refund) (amount, fee int64) {
	amount, fee = p.Amount, p.Fee
	for _, r := range rs {
		if r.Reversed() {
			continue
		}
		amount -= r.Amount - r.Fee
		fee -= r.Fee
	}
	return amount, fee
}

// Refund gives back money from the payment numbered number, all of what can
// still go back or part of it, as in says, and answers the payment as its page
// then shows it.
//
// What no invoice took of the payment goes back first, as it paid for
// nothing, and of that what staff marked to give back first of all; then the
// invoices the payment paid, the last it paid first, each
// by no more than the payment paid it less what went back from it already;
// the invoice the refund was asked for from, on its page, comes before all of
// it. Each invoice is owed that much again, and one that was paid is due
// again, as the refund window says: the money that paid it is not there any
// more. The card fee a payment made online carried on top is the payment's,
// not an invoice's: it goes back only when staff ask for that too, and then in
// the same share of what is left of it as of all that is left, so that the
// last of a payment given back in parts takes the last of its fee. The
// payment is part refunded, or refunded once all of it has gone back.
//
// A payment made online goes back through the payment provider it came
// through, to the card it was paid with, before the refund is recorded and
// in the same transaction, so that a refund the provider refused is never
// recorded; one recorded already, by the provider's ID, is not recorded
// twice. A payment recorded by hand was given back outside BillCycle, by
// check or by transfer, and this records that it was, so that what its
// invoices are owed is right. Only money that came in, and has not all gone
// back, can go back.
func (s *Service) Refund(ctx context.Context, by audit.Actor, number string, in RefundInput) (*Found, error) {
	asked, err := s.refund(in)
	if err != nil {
		return nil, err
	}
	asked.RefundedBy = utils.Truncate(by.Name, 255)
	var out *Found
	var recorded bool
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		// Each try at the transaction starts from the refund as asked for,
		// with nothing of an earlier try's left in it.
		r := asked
		recorded = false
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
		var before []models.Refund
		if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Find(&before).Error; err != nil {
			return fmt.Errorf("read the payment's refunds so far: %w", err)
		}
		amountLeft, feeLeft := left(p, before)
		if err := split(&r, in.Fee, amountLeft, feeLeft, p); err != nil {
			return err
		}
		invs, rooms, err := roomsOf(ctx, tx, p)
		if err != nil {
			return err
		}
		parts, err := partsOf(p, invs, rooms, amountLeft+notesBack(before), strings.TrimSpace(in.Invoice))
		if err != nil {
			return err
		}
		if p.Provider != "" {
			back := p.Gross() - amountLeft - feeLeft
			given, err := s.giveBack(ctx, p, r.Amount, back)
			if err != nil {
				return err
			}
			if given.ID != "" && slices.ContainsFunc(before, func(b models.Refund) bool {
				return b.ProviderRefund == given.ID
			}) {
				s.log.Warn("payment provider answered a refund recorded already", "payment", p.Number,
					"refund", given.ID)
				out, err = s.with(ctx, tx, p)
				return err
			}
			r.ProviderRefund = utils.Truncate(given.ID, 255)
		}
		if err := s.keepRefund(ctx, tx, by, p, r, parts, amountLeft+feeLeft); err != nil {
			return err
		}
		var kept models.Payment
		if err := tx.WithContext(ctx).Take(&kept, p.ID).Error; err != nil {
			return fmt.Errorf("read back the payment: %w", err)
		}
		out, err = s.with(ctx, tx, kept)
		recorded = err == nil
		return err
	})
	if err != nil {
		return nil, err
	}
	if recorded {
		s.log.Info("payment refunded", "payment", out.Payment.ID, "number", out.Payment.Number, "amount", in.Amount,
			"fee", in.Fee, "by", by.Name)
	}
	return out, nil
}

// keepRefund records refund r of p through tx, as by gave it: the refund,
// how much of it came off each of the parts, in order (takeOff), the payment
// refunded, or part refunded while some of all that could go back before it,
// left, is left still, less what came off what no invoice took, of which what
// was marked to give back went first, and the trail's entry.
func (s *Service) keepRefund(ctx context.Context, tx *gorm.DB, by audit.Actor, p models.Payment, r models.Refund,
	parts []part, left int64,
) error {
	now := s.now()
	r.PaymentID, r.RefundedOn, r.CreatedAt = p.ID, s.Today(), now
	if err := tx.WithContext(ctx).Create(&r).Error; err != nil {
		return fmt.Errorf("record the refund: %w", err)
	}
	off, unapplied, err := takeOff(ctx, tx, r, parts, now)
	if err != nil {
		return err
	}
	for _, o := range off {
		if o["autopay"] != nil {
			s.log.Info("autopay stopped at an invoice whose money went back", "invoice", o["number"],
				"payment", p.Number, "amount", o["amount"])
		}
	}
	status := models.PaymentPartRefunded
	switch {
	case p.Status == models.PaymentDisputed:
		// Only a refund the provider made can be of a disputed payment
		// (recordGiven), which stays disputed until the bank decides.
		status = models.PaymentDisputed
	case r.Amount == left:
		status = models.PaymentRefunded
	}
	// What came off what no invoice took is no longer on the payment: it is
	// money marked to give back, given back, and after that account credit.
	marked := min(unapplied, p.GiveBack)
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
		Updates(map[string]any{
			"status": status, "unapplied": p.Unapplied - unapplied, "give_back": p.GiveBack - marked,
			"updated_at": now,
		}).Error; err != nil {
		return fmt.Errorf("mark %s refunded: %w", p.Number, err)
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return fmt.Errorf("find the payment's customer: %w", err)
	}
	details := map[string]any{
		"number": p.Number, "customer": c.Name, "amount": r.Amount, "fee": r.Fee, "currency": p.Currency,
		"reason": r.Reason, "note": r.Note, "invoices": off,
	}
	if unapplied > 0 {
		details["unapplied"] = unapplied
	}
	if marked > 0 {
		details["give_back"] = marked
	}
	if p.Provider != "" {
		details["card"], details["last4"] = p.CardBrand, p.Last4
	}
	if r.Reason == models.RefundAtProvider || r.Reason == models.RefundDisputeLost {
		details["provider"], details["provider_refund"] = p.Provider, r.ProviderRefund
	}
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionRefunded, About: audit.Payment(p.ID, c.ID), Details: details,
	})
}

// recordGiven records refund given, which the payment provider made of p
// outside BillCycle, in its own dashboard (models.RefundAtProvider), or as
// the payment's dispute was lost (models.RefundDisputeLost), for reason,
// through tx, with p locked: as a refund staff gave in BillCycle would be,
// but for the reason, which nobody gave in BillCycle, and the card fee, which
// goes back in the same share of what is left of it as of all that is left,
// as no one said to keep it. The trail says the provider gave it.
//
// The provider's refund must fit what is left of p: one that does not, or of
// a payment none of which can go back, is refused in words that say why, as
// BillCycle and the provider then disagree, which staff look into. A payment
// disputed since is no such payment: the refund was given before the dispute
// came, whatever order the provider's events arrived in, and the payment
// stays disputed (keepRefund), as the card's bank still decides.
func (s *Service) recordGiven(ctx context.Context, tx *gorm.DB, p models.Payment, given provider.Refund,
	reason string,
) error {
	if p.Status != models.PaymentDisputed {
		if err := canGoBack(p); err != nil {
			return err
		}
	}
	var before []models.Refund
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Find(&before).Error; err != nil {
		return fmt.Errorf("read the payment's refunds so far: %w", err)
	}
	amountLeft, feeLeft := left(p, before)
	name := providerName(p.Provider)
	r := models.Refund{
		Amount: given.Amount, Reason: reason, ProviderRefund: utils.Truncate(given.ID, 255),
		RefundedBy: name,
	}
	if err := split(&r, true, amountLeft, feeLeft, p); err != nil {
		return err
	}
	invs, rooms, err := roomsOf(ctx, tx, p)
	if err != nil {
		return err
	}
	parts, err := partsOf(p, invs, rooms, amountLeft+notesBack(before), "")
	if err != nil {
		return err
	}
	by := audit.Actor{Kind: models.ActorSystem, Name: name}
	if err := s.keepRefund(ctx, tx, by, p, r, parts, amountLeft+feeLeft); err != nil {
		return err
	}
	s.log.Info("payment refunded at the provider", "payment", p.ID, "number", p.Number, "amount", r.Amount,
		"refund", r.ProviderRefund, "reason", r.Reason)
	return nil
}

// providerNames are the payment providers as staff read them, by the names
// they are stored and routed by: Stripe and PayPal, and the development
// stand-ins for each, which are named apart as they show side by side.
var providerNames = map[string]string{
	"stripe": "Stripe", "dev": "Stripe stand-in", "paypal": "PayPal", "dev_paypal": "PayPal stand-in",
}

// providerName is the payment provider called name as staff read it, or its
// name when it has no other.
func providerName(name string) string {
	if n, ok := providerNames[name]; ok {
		return n
	}
	return name
}

// split checks that r is no more than can still go back of p, amountLeft of
// what it paid and feeLeft of its card fee, the fee counted in only when it
// goes back too (fee), and works out how much of r is the fee: none when the
// business keeps it, and otherwise the same share of what is left of it as r
// is of all that is left, a half going up. All that is left takes all of the
// fee, to the cent.
func split(r *models.Refund, fee bool, amountLeft, feeLeft int64, p models.Payment) error {
	most := amountLeft
	if fee {
		most += feeLeft
	}
	switch {
	case most <= 0 && feeLeft > 0:
		return invalid("fee", "Only the card fee of %s is left to give back.", p.Number)
	case r.Amount > most:
		return invalid("amount", "No more than %s of %s can go back.", utils.Amount(most, p.Currency), p.Number)
	}
	if fee && feeLeft > 0 {
		r.Fee = share(r.Amount, feeLeft, most)
	}
	return nil
}

// share is a times b divided by d, rounded half up, worked out in as many
// digits as it needs, as two amounts multiplied can come to more than an
// int64 holds. Neither a nor b is below zero or more than d, which is above
// zero, so the share is no more than b.
func share(a, b, d int64) int64 {
	n := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	return n.Add(n, big.NewInt(d/2)).Quo(n, big.NewInt(d)).Int64()
}

// giveBack asks the payment provider p came through to give amount of it back
// to what it was paid with. The reference names the payment and what had
// gone back of it before, back, so that the refund asked for again, as when
// the transaction recording it is tried again, is the same refund at the
// provider and never a second, while the next refund of the payment is
// another.
//
// A payment made through a provider this server does not take payments
// through now can't be given back from here, and is refused: the provider's
// own dashboard can. The refund is what the provider gave back, and a
// difference from what was asked is logged loudly, as it can only be a
// mistake.
func (s *Service) giveBack(ctx context.Context, p models.Payment, amount, back int64) (provider.Refund, error) {
	from := s.named(p.Provider)
	if from == nil {
		return provider.Refund{}, apierr.Conflict(
			"%s was paid through a payment provider this server no longer takes payments through: refund it there.",
			p.Number)
	}
	given, err := from.Refund(ctx, provider.RefundRequest{
		Reference: fmt.Sprintf("%s:%d", p.Number, back), PaymentID: p.ProviderPayment, ChargeID: p.ProviderCharge,
		Amount: amount, Currency: p.Currency,
	})
	var refused *provider.RefusedError
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		// A provider that gives nothing back through BillCycle: its own
		// dashboard does.
		return given, apierr.Conflict("%s can't be refunded from here: refund it in %s.", p.Number,
			providerName(p.Provider)).Wrap(err)
	case errors.Is(err, provider.ErrNothingToRefund) && p.Method == models.MethodPayPal:
		return given, apierr.Conflict(
			"PayPal has less of %s left to give back than that: some of it may have been refunded in PayPal, "+
				"or held for a dispute.", p.Number).Wrap(err)
	case errors.Is(err, provider.ErrNothingToRefund):
		return given, apierr.Conflict(
			"The payment provider has less of %s left to give back than that: some of it may have been refunded "+
				"there, or taken back by the card's bank.", p.Number).Wrap(err)
	case errors.Is(err, provider.ErrUnavailable):
		return given, apierr.Unavailable("The payment provider can't be reached just now. Try again in a minute.").
			Wrap(err)
	case errors.As(err, &refused):
		// A refusal the business can act on, in the provider's words.
		return given, apierr.Conflict("%s won't refund %s. %s", providerName(p.Provider), p.Number, refused.Why).
			Wrap(err)
	case err != nil:
		return given, fmt.Errorf("give back %s through the payment provider: %w", p.Number, err)
	}
	if given.Amount != amount || (given.Currency != "" && !strings.EqualFold(given.Currency, p.Currency)) {
		s.log.Error("payment provider gave back another amount than was asked", "payment", p.Number,
			"asked", amount, "currency", p.Currency, "gave", given.Amount, "gave_currency", given.Currency,
			"refund", given.ID)
	}
	if given.Pending {
		// The provider took the refund and finishes it on its own, as PayPal
		// does while the payment it gives back has yet to clear the payer's
		// bank. It is recorded as made, as it was asked for and cannot be
		// taken back; the log says it was still to be finished, should the
		// provider's own record ever say otherwise.
		s.log.Info("payment provider is finishing a refund", "payment", p.Number, "amount", amount,
			"currency", p.Currency, "refund", given.ID)
	}
	return given, nil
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
// clearing, one that failed, one all of which went back already, and one the
// card holder's bank has disputed, which the payment provider refuses to give
// back while the bank decides: the dispute is answered there. PayPal holds a
// payment its payer disputed with it the same way, while it decides.
func canGoBack(p models.Payment) error {
	switch p.Status {
	case models.PaymentPending:
		return apierr.Conflict("%s has not cleared yet: it can be refunded once it has.", p.Number)
	case models.PaymentFailed:
		return apierr.Conflict("%s failed, so no money came in to give back.", p.Number)
	case models.PaymentRefunded:
		return apierr.Conflict("%s has been refunded in full already.", p.Number)
	case models.PaymentDisputed:
		if p.Method == models.MethodPayPal {
			return apierr.Conflict("%s is disputed: answer the dispute in PayPal, which holds the money until it "+
				"decides.", p.Number)
		}
		return apierr.Conflict("%s is disputed: answer the dispute at the payment provider, which holds the money "+
			"until the card's bank decides.", p.Number)
	}
	return nil
}

// roomsOf is the invoices p paid, in the order it paid them, each locked for
// the rest of tx, and how much of what p paid each can still give back, by
// its key: what p paid it, less what went back from it already. A payment
// recorded against one of them at the same moment waits to see what this
// leaves owed. An invoice p paid both as it came in and later from the
// account credit it left is listed once, where p last paid it.
func roomsOf(ctx context.Context, tx *gorm.DB, p models.Payment) ([]models.Invoice, map[uint64]room, error) {
	var shares []models.PaymentAllocation
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Order("id").Find(&shares).Error; err != nil {
		return nil, nil, fmt.Errorf("read what the payment paid: %w", err)
	}
	rooms := make(map[uint64]room, len(shares))
	ids := make([]uint64, 0, len(shares))
	for _, a := range shares {
		r := rooms[a.InvoiceID]
		r.left += a.Amount
		if !a.FromCredit {
			r.direct += a.Amount
		}
		rooms[a.InvoiceID] = r
		ids = append(slices.DeleteFunc(ids, func(id uint64) bool { return id == a.InvoiceID }), a.InvoiceID)
	}
	var back []models.RefundAllocation
	if err := tx.WithContext(ctx).Model(&models.RefundAllocation{}).Select("refund_allocations.*").
		Joins("JOIN refunds ON refunds.id = refund_allocations.refund_id").
		Where("refunds.payment_id = ?", p.ID).Find(&back).Error; err != nil {
		return nil, nil, fmt.Errorf("read what went back of the payment: %w", err)
	}
	// What went back came off what p paid as it came in first.
	for _, b := range back {
		r := rooms[b.InvoiceID]
		r.left, r.direct = r.left-b.Amount, max(r.direct-b.Amount, 0)
		rooms[b.InvoiceID] = r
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

// room is how much of what a payment paid an invoice can still go back
// (left), and how much of that it paid as it came in (direct), rather than
// from the account credit it left, later; a refund comes off that first.
type room struct{ left, direct int64 }

// part is somewhere a refund comes off: an invoice the payment paid, or, with
// none, what of the payment no invoice took; with how much of it can still go
// back (room), and of that, what the payment paid as it came in (direct).
type part struct {
	inv    *models.Invoice
	room   int64
	direct int64
}

// partsOf is where a refund of p comes off, in order, as Refund says: the
// invoice numbered first, when the refund was asked for from its page; then
// what no invoice took of p's amountLeft, what can still go back of what it
// paid, with what went back of it as credit notes' credit counted in, as
// that came off none of the parts; then the invoices it paid, invs in the
// order it paid them, the last paid first. The room of each invoice is its
// own in rooms.
func partsOf(p models.Payment, invs []models.Invoice, rooms map[uint64]room, amountLeft int64,
	first string) ([]part, error) {
	order := slices.Clone(invs)
	slices.Reverse(order)
	out := make([]part, 0, len(order)+2)
	if first != "" {
		at := slices.IndexFunc(order, func(inv models.Invoice) bool { return *inv.Number == first })
		if at < 0 {
			return nil, invalid("invoice", "%s paid nothing towards %s.", p.Number, first)
		}
		chosen := order[at]
		out = append(out, part{inv: &chosen, room: rooms[chosen.ID].left, direct: rooms[chosen.ID].direct})
		order = slices.Delete(order, at, at+1)
	}
	unapplied := amountLeft
	for _, r := range rooms {
		unapplied -= r.left
	}
	out = append(out, part{room: max(unapplied, 0)})
	for i := range order {
		out = append(out, part{inv: &order[i], room: rooms[order[i].ID].left, direct: rooms[order[i].ID].direct})
	}
	return out, nil
}

// takeOff takes refund r, but for its card fee, off the parts in order,
// through tx, each by as much as its room allows until all of it is taken: it
// records how much came off each invoice, and each is owed that much again,
// one that was paid due again, what came off beyond what the payment paid it
// as it came in coming off the credit it applied to it. It is what the trail
// says of each invoice (its number, how much came off it, and whether that
// made it due again, and whether autopay stopped at it), and how much came
// off what no invoice took.
//
// An invoice autopay was still to charge, waiting for its day or trying it
// again, is left to be paid by hand, as autopay leaves one it stopped at
// (stopCharging): the money that paid it, by hand before autopay's day or
// between its tries, went back to the payer, and autopay would otherwise
// charge their saved card for it by itself, with no word to them, as soon
// as its day had come. The customer's autopay stays on, for their other
// invoices; this one is paid from its link, or charged by staff.
func takeOff(ctx context.Context, tx *gorm.DB, r models.Refund, parts []part,
	now time.Time) ([]map[string]any, int64, error) {
	out := []map[string]any{}
	var unapplied int64
	rest := r.Amount - r.Fee
	for _, pt := range parts {
		if rest == 0 {
			break
		}
		amount := min(rest, pt.room)
		if amount <= 0 {
			continue
		}
		rest -= amount
		if pt.inv == nil {
			unapplied = amount
			continue
		}
		inv := pt.inv
		share := models.RefundAllocation{RefundID: r.ID, InvoiceID: inv.ID, Amount: amount}
		if err := tx.WithContext(ctx).Create(&share).Error; err != nil {
			return nil, 0, fmt.Errorf("record what the refund came off: %w", err)
		}
		changes := map[string]any{"amount_paid": inv.AmountPaid - amount, "updated_at": now}
		if credit := amount - min(amount, pt.direct); credit > 0 {
			changes["amount_credit"] = max(inv.AmountCredit-credit, 0)
		}
		due := inv.Status == models.InvoicePaid
		if due {
			changes["status"], changes["paid_on"] = models.InvoiceDue, ""
		}
		stopped := inv.AutopayState == models.AutopayWaiting || inv.AutopayState == models.AutopayRetrying
		if stopped {
			changes["autopay_state"], changes["autopay_held_until"] = models.AutopayStopped, nil
		}
		if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(changes).Error; err != nil {
			return nil, 0, fmt.Errorf("mark %s owed again: %w", *inv.Number, err)
		}
		// What a paid invoice is sent once it is due again goes to nobody let
		// go of meanwhile.
		if due {
			if err := people.Reopened(ctx, tx, inv); err != nil {
				return nil, 0, err
			}
		}
		said := map[string]any{"number": *inv.Number, "amount": amount, "due": due}
		if stopped {
			said["autopay"] = models.AutopayStopped
		}
		out = append(out, said)
	}
	return out, unapplied, nil
}

// refundsOf is what went back of p, read through tx, the first first, each
// with how much came off each of the invoices p paid, which are those in
// paid. A lost dispute's money that came back is among them, as its page
// lists it, marked reversed; it came off no invoice once it was back.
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
