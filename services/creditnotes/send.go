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

package creditnotes

import (
	"context"
	"fmt"
	"net/mail"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// SendAgain emails the credit note numbered number to its customer again, as
// by sends it from its page: as it stands now, its PDF attached, to the
// addresses the customer's invoices go to now. A customer with none to send
// it to is refused, and so is a void credit note, as a void invoice is: it
// gives them nothing.
func (s *Service) SendAgain(ctx context.Context, by audit.Actor, number string) (*One, error) {
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		n, err := byNumber(ctx, tx, number)
		if err != nil {
			return err
		}
		if n.Status == models.CreditNoteVoid {
			return apierr.Conflict("%s is void, so it is not sent again.", n.Number)
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, n.CustomerID).Error; err != nil {
			return fmt.Errorf("find credit note %s's customer: %w", n.Number, err)
		}
		to := addressesOf(c)
		if len(to) == 0 {
			return noAddress(c)
		}
		now := s.now()
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionSent, About: audit.CreditNote(n.ID, c.ID),
			Details: map[string]any{"number": n.Number, "customer": c.Name, "to": to},
		}); err != nil {
			return err
		}
		return s.mail(ctx, tx, n, c, nil, fmt.Sprintf("sent:%d", now.UnixMicro()))
	})
	if err != nil {
		return nil, err
	}
	return s.One(ctx, number)
}

// mail queues credit note n's email, its PDF attached, to each address
// customer c's invoices go to, through tx, the transaction of what it is
// about; applied is the invoice it was applied to as it was issued, as it
// stands once credited, or nil. why tells this sending from another of the
// same credit note, so that each is queued once.
func (s *Service) mail(ctx context.Context, tx *gorm.DB, n models.CreditNote, c models.Customer,
	applied *models.Invoice, why string,
) error {
	o, err := s.one(ctx, tx, n)
	if err != nil {
		return err
	}
	numbers := []string{}
	for _, a := range o.Applied {
		if !slices.Contains(numbers, a.Invoice) {
			numbers = append(numbers, a.Invoice)
		}
	}
	v := s.settings.Current()
	params := map[string]any{
		"customer": c.Name, "first": utils.FirstName(c.Contact), "number": n.Number,
		"issued": utils.WriteDay(v.General.DateFormat, n.IssuedOn), "reason": n.Reason,
		"amount": utils.Money(n.Total, n.Currency), "applied": numbers, "owes": "", "paid": false, "kept": "",
		"next": "", "refunded": "", "refunded_all": false, "refunded_to": "",
	}
	if len(o.Refunds) > 0 {
		var back int64
		for _, r := range o.Refunds {
			back += r.Amount
		}
		params["refunded"], params["refunded_all"] = utils.Money(back, n.Currency), back == n.Total
		if last := o.Refunds[len(o.Refunds)-1].Payment; last.Provider != "" {
			params["refunded_to"] = s.needs.Documents.Method(c.Language, last)
		}
	}
	if applied != nil {
		if applied.Status == models.InvoicePaid {
			params["paid"] = true
		} else {
			params["owes"] = utils.Money(applied.Balance(), applied.Currency)
		}
	}
	if n.Unused > 0 {
		params["kept"] = utils.Money(n.Unused, n.Currency)
		if o.Next != nil {
			params["next"] = utils.FullDay(o.Next.On)
		}
	}
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	for i, address := range addressesOf(c) {
		if err := s.needs.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateCreditNote, Language: c.Language,
			To: mail.Address{Name: c.NameAt(address, members), Address: address}, CustomerID: &c.ID, Params: params,
			Document:  &mailer.Document{Kind: models.DocumentCreditNote, ID: n.ID, AttachPDF: true},
			DedupeKey: fmt.Sprintf("credit_note:%d:%s:c%d", n.ID, why, i),
		}); err != nil {
			return err
		}
	}
	return nil
}

// addressesOf are where customer c's credit notes are emailed: the addresses
// their invoices go to, or, when they name none, their contact's.
func addressesOf(c models.Customer) []string {
	if len(c.SendTo) > 0 {
		return c.SendTo
	}
	if c.Email != "" {
		return []string{c.Email}
	}
	return nil
}

// noAddress refuses emailing a credit note to customer c, who has no address
// to email it to.
func noAddress(c models.Customer) error {
	return invalid("email", "%s has no address their invoices go to, so the credit note cannot be emailed.", c.Name)
}
