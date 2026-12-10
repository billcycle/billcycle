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
	"net/mail"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// ActionBankStarted is a bank payment a customer started online, or staff
// charged to their saved bank account with their agreement, which its
// details say ("charged"): about the payment and concerning its customer, as
// a payment by card is. Its money is on its way, and pays nothing until the
// bank confirms it.
const ActionBankStarted = "payments.bank_started"

// ActionCleared is a bank payment the bank confirmed, which the provider told
// BillCycle of: about the payment and concerning its customer. Its money now
// pays the invoices it was clearing towards.
const ActionCleared = "payments.cleared"

// ActionReturned is a bank payment the bank returned, which the provider told
// BillCycle of: about the payment and concerning its customer. It paid
// nothing, and the invoices it was clearing towards are owed its money again.
const ActionReturned = "payments.returned"

// BankDays is how many business days a bank payment takes to clear, as the
// pages tell customers and staff when one should: about four, though a bank
// may take longer.
const BankDays = 4

// ClearsOn is the day bank payment p should clear, as its pages say it:
// BankDays business days after the day it started. Holidays are counted as
// any other weekday, so it is a day to expect it about, never a promise. Any
// other payment, and one that has cleared or come back, has "".
func ClearsOn(p models.Payment) string {
	if p.Method != models.MethodBankAccount || p.Status != models.PaymentPending {
		return ""
	}
	return utils.BusinessDaysAfter(p.ReceivedOn, BankDays)
}

// Clearing is a bank payment still clearing, as Home lists it for staff to
// see coming: its number, whose it is, what is on its way, the bank account
// it comes from, and the day it started.
type Clearing struct {
	Number    string
	Slug      string
	Customer  string
	Currency  string
	Amount    int64
	Bank      string
	Last4     string
	StartedOn string
}

// Clearing lists the bank payments still clearing, the earliest started
// first, as the one the bank should answer for next: every one the Clearing
// tab lists, however long ago it started.
func (s *Service) Clearing(ctx context.Context) ([]Clearing, error) {
	out := []Clearing{}
	if err := s.db.WithContext(ctx).Model(&models.Payment{}).
		Select("payments.number, customers.slug, customers.name AS customer, payments.currency, payments.amount, "+
			"payments.bank_name AS bank, payments.last4, payments.received_on AS started_on").
		Joins("JOIN customers ON customers.id = payments.customer_id").
		Where("payments.status = ?", models.PaymentPending).
		Order("payments.received_on").Order("payments.id").
		Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("find the bank payments clearing: %w", err)
	}
	return out, nil
}

// begin makes the payment of try, which the provider has started taking from
// the customer's bank account, through tx: its number at once, pending until
// the bank confirms the money, and dated the day it started, with what it
// brings to each invoice the try was for held there as clearing (hold), so
// that the invoice is not asked for it again, nor paid by money the bank may
// yet return. The trail says it started, and the day it should clear, and so
// does an email to every address the customer's invoices go to (mailStarted);
// the try keeps the payment it is, and stays processing until the bank
// answers.
//
// Each invoice takes what the try was for of it, up to what can be paid of it
// now, and what none takes stays on the payment, unapplied, and is logged, as
// collect's does; it is the customer's account credit once the payment
// clears. A bank payment carries no fee.
func (s *Service) begin(ctx context.Context, tx *gorm.DB, by audit.Actor, try *models.PaymentTry,
	res provider.Result,
) (*Found, error) {
	m, err := s.made(ctx, tx, try, res, models.PaymentPending)
	if err != nil {
		return nil, err
	}
	held, err := hold(ctx, tx, m.p, m.invs, m.shares, m.now)
	if err != nil {
		return nil, err
	}
	details := s.detailsOf(m, held)
	details["bank"], details["clears_on"] = m.p.BankName, ClearsOn(m.p)
	if err := audit.Record(ctx, tx, m.now, audit.Event{
		Actor: by, Action: ActionBankStarted, About: audit.Payment(m.p.ID, m.c.ID), Details: details,
	}); err != nil {
		return nil, err
	}
	if len(m.invs) > 0 {
		if err := s.mailStarted(ctx, tx, m.p, m.c, m.invs); err != nil {
			return nil, err
		}
	}
	try.Status, try.PaymentID = models.TryProcessing, &m.p.ID
	if err := keep(ctx, tx, *try); err != nil {
		return nil, err
	}
	return s.readBack(ctx, tx, m.p.ID)
}

// hold writes what bank payment p, still clearing, brings to each of invs,
// through tx: a share of it for each, as pay writes, but raising what is
// clearing on the invoice rather than what it was paid, which waits for the
// bank. It is what the trail says of each invoice: its number, and how much
// is clearing towards it.
func hold(ctx context.Context, tx *gorm.DB, p models.Payment, invs []models.Invoice, shares []Apply,
	now time.Time,
) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(invs))
	for i, inv := range invs {
		share := models.PaymentAllocation{PaymentID: p.ID, InvoiceID: inv.ID, Amount: shares[i].Amount}
		if err := tx.WithContext(ctx).Create(&share).Error; err != nil {
			return nil, fmt.Errorf("record what the payment brings: %w", err)
		}
		if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(map[string]any{
			"amount_clearing": inv.AmountClearing + share.Amount, "updated_at": now,
		}).Error; err != nil {
			return nil, fmt.Errorf("hold what is clearing on %s: %w", *inv.Number, err)
		}
		out = append(out, map[string]any{"number": *inv.Number, "amount": share.Amount})
	}
	return out, nil
}

// mailStarted queues the email that says bank payment p has started, through
// tx, to each address customer c's invoices go to: what it brings to invs,
// the invoices it is towards, and the day it should clear by. It opens
// nothing, as there is nothing yet to open: the receipt follows once the
// payment clears. Each address is sent it once, and it is filed with the
// payment's receipt, which its page lists the emails of.
func (s *Service) mailStarted(ctx context.Context, tx *gorm.DB, p models.Payment, c models.Customer,
	invs []models.Invoice,
) error {
	numbers, invoice, err := naming(ctx, tx, invs)
	if err != nil {
		return err
	}
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	format, loc := s.settings.Current().General.DateFormat, c.Locale()
	clears := ClearsOn(p)
	for _, address := range c.SendTo {
		if err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateBankStarted, Language: c.Language,
			To: mail.Address{Name: c.NameAt(address, members), Address: address}, CustomerID: &c.ID,
			Params: map[string]any{
				"customer": c.Name, "first": utils.FirstName(c.Contact), "payment": p.Number,
				"amount": loc.Money(p.Gross(), p.Currency), "started": loc.Day(format, p.ReceivedOn),
				"clears": loc.Day(format, clears), "clears_long": loc.LongDay(clears),
				"method": s.receipts.Documents.Method(c.Language, p), "numbers": numbers, "several": len(numbers) > 1,
				"invoice": invoice,
			},
			Document:  &mailer.Document{Kind: models.LinkReceipt, ID: p.ID},
			DedupeKey: fmt.Sprintf("bank_started:%d:%s", p.ID, strings.ToLower(address)),
		}); err != nil {
			return err
		}
	}
	return nil
}

// settleBank lands what the provider says of try's bank payment, which is
// still clearing, through tx, which its caller commits. The try is locked
// (lockTry), and the payment is locked after it, then its invoices, the order
// a refund locks them in. One the bank confirmed clears (clear); one it
// returned, or that was called off, comes back (bounce); one still processing
// is left as it is, as is one already landed by another of the provider's
// events. Each answers as a settled try does: the payment, or the refusal of
// one that came back.
func (s *Service) settleBank(ctx context.Context, tx *gorm.DB, try models.PaymentTry, res provider.Result,
) (out *Outcome, refusal, err error) {
	var p models.Payment
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&p, *try.PaymentID).Error; err != nil {
		return nil, nil, fmt.Errorf("find the payment try %d became: %w", try.ID, err)
	}
	if p.Status == models.PaymentPending {
		switch res.Status {
		case provider.Processing:
		case provider.Succeeded:
			err = s.clear(ctx, tx, &try, p)
		case provider.Failed, provider.Canceled:
			err = s.bounce(ctx, tx, &try, p, res)
		default:
			err = fmt.Errorf("try %d: the provider answered %q of a bank payment clearing, which it cannot come to",
				try.ID, res.Status)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	out, err = s.settled(ctx, tx, try)
	if _, ok := apierr.As(err); ok {
		return nil, err, nil
	}
	return out, nil, err
}

// held is what a bank payment brought one invoice while it cleared: its share,
// and the invoice, locked.
type held struct {
	share models.PaymentAllocation
	inv   models.Invoice
}

// heldBy is what bank payment p brought each invoice it went to, through tx,
// in the order it was shared between them, each invoice locked for the rest
// of tx.
func heldBy(ctx context.Context, tx *gorm.DB, p models.Payment) ([]held, error) {
	var shares []models.PaymentAllocation
	if err := tx.WithContext(ctx).Where("payment_id = ?", p.ID).Order("id").Find(&shares).Error; err != nil {
		return nil, fmt.Errorf("read what %s brought: %w", p.Number, err)
	}
	if len(shares) == 0 {
		return nil, nil
	}
	ids := make([]uint64, len(shares))
	for i, a := range shares {
		ids[i] = a.InvoiceID
	}
	var invs []models.Invoice
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id IN ?", ids).Order("id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find the invoices %s went to: %w", p.Number, err)
	}
	byID := make(map[uint64]models.Invoice, len(invs))
	for _, inv := range invs {
		byID[inv.ID] = inv
	}
	out := make([]held, len(shares))
	for i, a := range shares {
		out[i] = held{share: a, inv: byID[a.InvoiceID]}
	}
	return out, nil
}

// clear lands bank payment p, which the bank has confirmed, through tx, and
// try, which asked for it: the payment succeeds on the day it cleared, what
// it brought each invoice moves from clearing to paid, an invoice that leaves
// owing nothing is paid on that day, the receipt goes to every address the
// customer's invoices go to, and the trail says it cleared, in the provider's
// name. The try succeeds.
//
// What an invoice is paid is what was clearing towards it, up to what it
// still owes: it owes all of that, as nothing else can pay what is clearing,
// but were it ever to owe less, the rest stays on the payment as the
// customer's account credit, and is logged, as money that came for an
// invoice paid meanwhile does. The receipt says so, and goes even when no
// invoice took any of it.
func (s *Service) clear(ctx context.Context, tx *gorm.DB, try *models.PaymentTry, p models.Payment) error {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return fmt.Errorf("find the customer of %s: %w", p.Number, err)
	}
	brought, err := heldBy(ctx, tx, p)
	if err != nil {
		return err
	}
	now := s.now()
	p.Status, p.ClearedOn, p.ClearedAt, p.UpdatedAt = models.PaymentSucceeded, s.Today(), &now, now
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).Updates(map[string]any{
		"status": p.Status, "cleared_on": p.ClearedOn, "cleared_at": p.ClearedAt, "updated_at": now,
	}).Error; err != nil {
		return fmt.Errorf("mark %s cleared: %w", p.Number, err)
	}
	var invs []models.Invoice
	var shares []Apply
	paid := make([]map[string]any, 0, len(brought))
	var applied int64
	for _, h := range brought {
		changes := map[string]any{"amount_clearing": max(h.inv.AmountClearing-h.share.Amount, 0), "updated_at": now}
		amount := min(h.share.Amount, h.inv.Balance())
		if amount < h.share.Amount {
			if err := s.unapply(ctx, tx, p, h, amount); err != nil {
				return err
			}
		}
		if amount == 0 {
			if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", h.inv.ID).Updates(changes).Error; err != nil {
				return fmt.Errorf("take what is clearing off %s: %w", numberOf(h.inv), err)
			}
			continue
		}
		full, err := paidMore(ctx, tx, h.inv, amount, changes)
		if err != nil {
			return err
		}
		invs, shares = append(invs, h.inv), append(shares, Apply{Number: numberOf(h.inv), Amount: amount})
		paid = append(paid, map[string]any{"number": numberOf(h.inv), "amount": amount, "paid": full})
		applied += amount
	}
	details := map[string]any{
		"number": p.Number, "customer": c.Name, "amount": p.Amount, "currency": p.Currency, "method": p.Method,
		"bank": p.BankName, "last4": p.Last4, "invoices": paid, "started_on": p.ReceivedOn, "cleared_on": p.ClearedOn,
	}
	// One autopay made says so once it clears, as it did when it started,
	// for the invoice's history to say how it was paid.
	if p.Autopay {
		details["autopay"] = true
	}
	if applied < p.Amount {
		details["unapplied"] = p.Amount - applied
		if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
			Update("unapplied", p.Amount-applied).Error; err != nil {
			return fmt.Errorf("keep what of %s went to no invoice: %w", p.Number, err)
		}
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor:  audit.Actor{Kind: models.ActorSystem, Name: providerName(p.Provider)},
		Action: ActionCleared, About: audit.Payment(p.ID, c.ID), Details: details,
	}); err != nil {
		return err
	}
	if err := s.mailReceipt(ctx, tx, p, c, invs, shares); err != nil {
		return err
	}
	try.Status, try.UpdatedAt = models.TrySucceeded, now
	return keep(ctx, tx, *try)
}

// unapply takes what of h's share an invoice can no longer be paid off the
// share, through tx, leaving amount, so that what bank payment p paid adds up
// to what its invoices say they were paid; the rest stays on p, unapplied,
// and is logged loudly, as it can only be a mistake. A share left with
// nothing is gone.
func (s *Service) unapply(ctx context.Context, tx *gorm.DB, p models.Payment, h held, amount int64) error {
	s.log.Error("a bank payment cleared for more than its invoice owes", "payment", p.Number,
		"invoice", numberOf(h.inv), "brought", h.share.Amount, "owed", amount, "currency", p.Currency)
	q := tx.WithContext(ctx).Where("id = ?", h.share.ID)
	var err error
	if amount == 0 {
		err = q.Delete(&models.PaymentAllocation{}).Error
	} else {
		err = q.Model(&models.PaymentAllocation{}).Update("amount", amount).Error
	}
	if err != nil {
		return fmt.Errorf("keep what %s paid %s: %w", p.Number, numberOf(h.inv), err)
	}
	return nil
}

// bounce lands bank payment p, which the bank returned or which was called
// off, through tx, and try, which asked for it: the payment fails, keeping its
// number, what it brought each invoice comes off what is clearing there, so
// that the invoice is owed it again, the customer is emailed (mailReturned),
// and the trail says it came back, in the provider's name, with the bank's
// reason. The try keeps the bank's code and words, as a card declined does.
func (s *Service) bounce(ctx context.Context, tx *gorm.DB, try *models.PaymentTry, p models.Payment,
	res provider.Result,
) error {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, p.CustomerID).Error; err != nil {
		return fmt.Errorf("find the customer of %s: %w", p.Number, err)
	}
	brought, err := heldBy(ctx, tx, p)
	if err != nil {
		return err
	}
	now := s.now()
	p.Status, p.UpdatedAt = models.PaymentFailed, now
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ?", p.ID).
		Updates(map[string]any{"status": p.Status, "updated_at": now}).Error; err != nil {
		return fmt.Errorf("mark %s returned: %w", p.Number, err)
	}
	invs := make([]models.Invoice, 0, len(brought))
	back := make([]map[string]any, 0, len(brought))
	for _, h := range brought {
		if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", h.inv.ID).Updates(map[string]any{
			"amount_clearing": max(h.inv.AmountClearing-h.share.Amount, 0), "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("take what is clearing off %s: %w", numberOf(h.inv), err)
		}
		invs = append(invs, h.inv)
		back = append(back, map[string]any{"number": numberOf(h.inv), "amount": h.share.Amount})
	}
	try.Status, try.UpdatedAt = models.TryFailed, now
	if res.Status == provider.Canceled {
		try.Status = models.TryCanceled
	}
	try.FailureCode = utils.Truncate(res.FailureCode, 64)
	try.FailureMessage = utils.Truncate(res.FailureMessage, 500)
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor:  audit.Actor{Kind: models.ActorSystem, Name: providerName(p.Provider)},
		Action: ActionReturned, About: audit.Payment(p.ID, c.ID),
		Details: map[string]any{
			"number": p.Number, "customer": c.Name, "amount": p.Amount, "currency": p.Currency, "method": p.Method,
			"bank": p.BankName, "last4": p.Last4, "invoices": back, "code": try.FailureCode,
			"reason": try.FailureMessage,
		},
	}); err != nil {
		return err
	}
	if len(invs) > 0 {
		if err := s.mailReturned(ctx, tx, p, c, invs, try.FailureMessage); err != nil {
			return err
		}
	}
	s.log.Warn("bank payment returned", "payment", p.ID, "number", p.Number, "code", try.FailureCode)
	return keep(ctx, tx, *try)
}

// mailReturned queues the email that says bank payment p came back, through
// tx, to each address customer c's invoices go to: what it was, the invoices
// it was for, invs, which are owed its money again, and why, in the bank's
// words as the provider gave them, when it gave any. The invoice it was for
// opens from it by a link of each address's own, as its email opened it, and
// its button offers to pay it while it can be paid online (PayingOn); one for
// several opens none, as no one link opens them all.
func (s *Service) mailReturned(ctx context.Context, tx *gorm.DB, p models.Payment, c models.Customer,
	invs []models.Invoice, reason string,
) error {
	numbers, invoice, err := naming(ctx, tx, invs)
	if err != nil {
		return err
	}
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	format, loc := s.settings.Current().General.DateFormat, c.Locale()
	for _, address := range c.SendTo {
		who := mail.Address{Name: c.NameAt(address, members), Address: address}
		params := map[string]any{
			"customer": c.Name, "first": utils.FirstName(c.Contact), "payment": p.Number,
			"amount": loc.Money(p.Gross(), p.Currency), "started": loc.Day(format, p.ReceivedOn),
			"method": s.receipts.Documents.Method(c.Language, p), "numbers": numbers, "several": len(numbers) > 1,
			"invoice": invoice, "reason": apierr.Retold(loc, strings.TrimSpace(reason)),
		}
		if len(invs) == 1 {
			l, err := s.receipts.Links.Make(ctx, tx, models.LinkInvoice, invs[0].ID, address, who.Name)
			if err != nil {
				return err
			}
			params["link"], params["paying"] = s.receipts.Links.URL(l), s.PayingOn(invs[0], c) != nil
		}
		if err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateBankReturned, Language: c.Language, To: who, CustomerID: &c.ID, Params: params,
			Document:  &mailer.Document{Kind: models.LinkReceipt, ID: p.ID},
			DedupeKey: fmt.Sprintf("bank_returned:%d:%s", p.ID, strings.ToLower(address)),
		}); err != nil {
			return err
		}
	}
	return nil
}
