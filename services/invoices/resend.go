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
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
)

// Resend sends the invoice a failed email carried again, as Emails' Resend
// does: to the one address to, which is the address it failed at or
// another, with a fresh link, and saying what the failed email said. Another
// address goes in place of the failed one among those the invoice goes to,
// so that its reminders go there too; with billing set, among those the
// customer's invoices go to as well ("Make it the billing email"). The
// failed email is marked dealt with, as sent again in the new one, which is
// the ID returned.
//
// All of it is one transaction, which locks the failed email first: two
// people dealing with one failure at once send it once. A void invoice is
// not sent again, as from its page.
func (s *Service) Resend(ctx context.Context, by audit.Actor, emailID uint64, to string, billing bool) (uint64, error) {
	typed, err := recipients("to", "An invoice", []string{to})
	if err != nil {
		return 0, err
	}
	if len(typed) == 0 {
		return 0, invalid("to", "Type the address to send it to.")
	}
	address := typed[0]
	var again uint64
	var number string
	var elsewhere bool
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		failed, err := s.sending.Outbox.Unhandled(ctx, tx, emailID)
		if err != nil {
			return err
		}
		e, err := saidBy(failed)
		if err != nil {
			return err
		}
		inv, err := carried(ctx, tx, failed)
		if err != nil {
			return err
		}
		number = *inv.Number
		switch inv.Status {
		case models.InvoiceVoid:
			return apierr.Conflict("%s is void, so it is not sent again.", number)
		case models.InvoicePaid:
			return apierr.Conflict("%s is paid, so it is not sent again.", number)
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		elsewhere = !strings.EqualFold(address, failed.ToAddress)
		if elsewhere {
			if err := readdress(ctx, tx, inv, failed.ToAddress, address); err != nil {
				return err
			}
		}
		if billing {
			if err := s.sending.Customers.Readdress(ctx, tx, by, c.ID, failed.ToAddress, address); err != nil {
				return err
			}
		}
		e.to = []string{address}
		keys, err := s.deliver(ctx, tx, inv, c, e)
		if err != nil {
			return err
		}
		if again, err = s.sending.Outbox.Resent(ctx, tx, failed.ID, by, keys[0]); err != nil {
			return err
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionSentAgain, Details: map[string]any{"number": number, "to": e.to},
			About: audit.Invoice(inv.ID, c.ID),
		})
	})
	if err != nil {
		return 0, err
	}
	s.log.Info("failed invoice email sent again", "email", emailID, "as", again, "number", number,
		"elsewhere", elsewhere, "billing", billing, "by", by.Name)
	return again, nil
}

// readdress puts to in place of from among the addresses inv goes to, through
// tx, or takes from away when it goes to to already. An invoice that does not
// go to from, sent again to it alone, is left as it is.
func readdress(ctx context.Context, tx *gorm.DB, inv *models.Invoice, from, to string) error {
	same := func(address string) func(string) bool {
		return func(a string) bool { return strings.EqualFold(a, address) }
	}
	at := slices.IndexFunc(inv.SendTo, same(from))
	if at < 0 {
		return nil
	}
	sendTo := slices.Clone(inv.SendTo)
	if slices.ContainsFunc(sendTo, same(to)) {
		sendTo = slices.Delete(sendTo, at, at+1)
	} else {
		sendTo[at] = to
	}
	inv.SendTo = sendTo
	if err := tx.WithContext(ctx).Model(inv).Select("send_to").Updates(inv).Error; err != nil {
		return fmt.Errorf("change where the invoice goes: %w", err)
	}
	return nil
}

// saidBy is what the failed invoice email said, to say again: its subject
// and message as they were kept, and the PDF when it carried it. An email that carried no invoice is not
// sent again from Emails, nor one from before what emails say was kept,
// whose words are gone: its invoice's page sends it again, written afresh.
func saidBy(failed models.Email) (email, error) {
	if failed.Template != mailer.TemplateInvoice || failed.DocumentKind != models.LinkInvoice || failed.DocumentID == nil {
		return email{}, apierr.Conflict("This email did not carry an invoice, so it is not sent again from here.")
	}
	subject, _ := failed.Kept["subject"].(string)
	message, _ := failed.Kept["message"].(string)
	if subject == "" || message == "" {
		return email{}, apierr.Conflict("What this email said was not kept: send the invoice again from its page.")
	}
	return email{subject: subject, message: message, attach: failed.AttachPDF}, nil
}

// carried is the sent invoice the failed email carried, locked through tx,
// so that it is not voided while it is being sent again.
func carried(ctx context.Context, tx *gorm.DB, failed models.Email) (*models.Invoice, error) {
	var inv models.Invoice
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("number IS NOT NULL").Take(&inv, *failed.DocumentID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apierr.Conflict("The invoice this email carried is gone, so it is not sent again.")
	}
	if err != nil {
		return nil, fmt.Errorf("find the invoice the email carried: %w", err)
	}
	return &inv, nil
}
