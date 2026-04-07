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

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// ActionBankStarted is a bank payment a customer started online: about the
// payment and concerning its customer, as a payment by card is. Its money is
// on its way, and pays nothing until the bank confirms it.
const ActionBankStarted = "payments.bank_started"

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
// collect's does. A bank payment carries no fee.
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
	format := s.settings.Current().General.DateFormat
	clears := ClearsOn(p)
	for _, address := range c.SendTo {
		if err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateBankStarted, Language: c.Language,
			To: mail.Address{Name: c.NameAt(address), Address: address}, CustomerID: &c.ID,
			Params: map[string]any{
				"customer": c.Name, "first": utils.FirstName(c.Contact), "payment": p.Number,
				"amount": utils.Money(p.Gross(), p.Currency), "started": utils.WriteDay(format, p.ReceivedOn),
				"clears": utils.WriteDay(format, clears), "clears_long": utils.LongDay(clears),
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
