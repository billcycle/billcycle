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
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/links"
)

// renewWait is how long after a fresh link is sent that asking again sends
// nothing more: one email answers a page asked twice, and a page asked over
// and over fills nobody's inbox.
const renewWait = 15 * time.Minute

// Opened is an invoice as its link opens it: what the customer reads, and
// nothing else of their account.
type Opened struct {
	Invoice models.Invoice
	Lines   []models.InvoiceLine
	Taxes   []models.InvoiceTax
	// Payments are the payments towards it whose money came in, the first
	// recorded first, each with how much of it went there: each has its
	// receipt. One still clearing has no receipt yet, and pays nothing the
	// customer can count on until it clears.
	Payments []PaidBy
	// Fees are the late fees standing on it, the first added first.
	Fees []models.LateFee
	// DepositNumber is the number of the deposit invoice whose deposit it
	// takes off, as it bills the rest of a quote; "" when it takes none.
	DepositNumber string
	// Customer is whose it is, which the link's page shows nothing of: what
	// can be paid of it online follows them, as their processing fees may be
	// waived.
	Customer models.Customer
}

// Open is the invoice token opens, recording that it was opened, the first
// time by each link as an entry about the invoice, which names who the link
// was sent to. Staff's own link names nobody: whoever has it may be staff
// checking it or anyone they passed it to, so its views are counted on the
// link and make no entry. A token that names no link is not found; a link
// that has run out is refused as expired, saying which invoice it opened,
// when it stopped, and the address a fresh link would go to, masked, which
// is "" for staff's own link and for one closed (links.SentTo).
func (s *Service) Open(ctx context.Context, token string) (*Opened, error) {
	var out *Opened
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		l, inv, err := s.linked(ctx, tx, token)
		if err != nil {
			return err
		}
		if !s.sending.Links.Opens(l) {
			return s.expired(l, inv)
		}
		first, err := s.sending.Links.Seen(ctx, tx, &l)
		if err != nil {
			return err
		}
		if first && !l.IsStaffs() {
			if err := audit.Record(ctx, tx, s.now(), audit.Event{
				Actor: opener(l, inv), Action: ActionViewed, Details: map[string]any{"number": *inv.Number, "by": l.Name, "email": l.Email},
				About: audit.Invoice(inv.ID, inv.CustomerID),
			}); err != nil {
				return err
			}
		}
		d, err := s.read(ctx, tx, &inv)
		if err != nil {
			return err
		}
		paid, err := received(ctx, tx, inv.ID)
		if err != nil {
			return err
		}
		fees, err := standingFees(ctx, tx, inv.ID)
		if err != nil {
			return err
		}
		out = &Opened{
			Invoice: d.Invoice, Lines: d.Lines, Taxes: d.Taxes, Payments: paid, Fees: fees,
			DepositNumber: d.DepositNumber, Customer: d.Customer,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Renew emails a fresh link to the address the link token names was sent
// to, in place of one that has run out, and says that address, masked. A link
// that still opens its invoice, staff's own, which was sent to nobody, and one
// closed, as its address no longer reaches the customer, are refused. Asked
// again within renewWait, it sends nothing more.
func (s *Service) Renew(ctx context.Context, token string) (string, error) {
	var masked string
	sent := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		l, inv, err := s.linked(ctx, tx, token)
		if err != nil {
			return err
		}
		if s.sending.Links.Opens(l) {
			return apierr.Conflict("This link still opens the invoice.")
		}
		if l.IsStaffs() {
			return apierr.Conflict("This link was copied from the invoice's page, so it was sent to nobody: ask for a fresh one.")
		}
		if l.ClosedAt != nil {
			return apierr.Conflict("This link has been closed, so no fresh one is emailed in its place: ask for one.")
		}
		masked = links.Mask(l.Email)
		all, err := s.sending.Links.Of(ctx, tx, models.LinkInvoice, inv.ID)
		if err != nil {
			return err
		}
		for _, o := range all {
			if o.ID > l.ID && o.Email == l.Email && s.now().Sub(o.CreatedAt) < renewWait {
				return nil
			}
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the invoice's customer: %w", err)
		}
		fresh, err := s.sending.Links.Make(ctx, tx, models.LinkInvoice, inv.ID, l.Email, l.Name)
		if err != nil {
			return err
		}
		params := s.emailParams(inv, c, s.settings.Current().General.DateFormat, s.sending.Links.URL(fresh))
		o, err := s.outgoing(inv, c, *inv.Number)
		if err != nil {
			return err
		}
		params["subject"], params["message"] = o.Subject, o.Message
		if err := s.sending.Outbox.Queue(ctx, tx,
			invoiceMessage(inv, c, mail.Address{Name: l.Name, Address: l.Email}, params, fresh.ID, o.AttachPDF)); err != nil {
			return err
		}
		sent = true
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: opener(l, inv), Action: ActionLinkRenewed, Details: map[string]any{"number": *inv.Number, "by": l.Name, "email": l.Email},
			About: audit.Invoice(inv.ID, inv.CustomerID),
		})
	})
	if err != nil {
		return "", err
	}
	if sent {
		s.log.Info("invoice link renewed", "number", masked)
	}
	return masked, nil
}

// linked is the link token names and the invoice it opens. A token that
// names no link, or a link to an invoice there is no longer, is not found,
// alike, so that nobody learns which of the two it was.
func (s *Service) linked(ctx context.Context, tx *gorm.DB, token string) (models.DocumentLink, models.Invoice, error) {
	l, err := s.sending.Links.Find(ctx, tx, models.LinkInvoice, token)
	if errors.Is(err, links.ErrNoLink) {
		return models.DocumentLink{}, models.Invoice{}, noLink()
	}
	if err != nil {
		return models.DocumentLink{}, models.Invoice{}, err
	}
	var inv models.Invoice
	err = tx.WithContext(ctx).Where("number IS NOT NULL").Take(&inv, l.DocumentID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.DocumentLink{}, models.Invoice{}, noLink()
	}
	if err != nil {
		return models.DocumentLink{}, models.Invoice{}, fmt.Errorf("find the linked invoice: %w", err)
	}
	return l, inv, nil
}

// noLink is the refusal of a token that opens nothing.
func noLink() error {
	return apierr.NotFound("This link opens nothing. Check that it was copied whole from the email.")
}

// expired is the refusal of l, which has run out, to inv, saying when it
// stopped.
func (s *Service) expired(l models.DocumentLink, inv models.Invoice) error {
	return apierr.LinkExpired("This link to invoice %s has run out.", *inv.Number).WithDetails(map[string]any{
		"number": *inv.Number, "stopped_at": s.sending.Links.Stops(l), "sent_to": links.SentTo(l),
	})
}

// Payer is a link as what pays its invoice: the invoice, which the payment
// pays alone, its customer, as whom it is paid, who pays, and the page the
// link opens, which a bank's own approval page sends whoever pays back to.
type Payer struct {
	Invoice  models.Invoice
	Customer models.Customer
	By       audit.Actor
	Page     string
}

// Payer is the link token as what pays its invoice. Who pays is the customer,
// by the name or else the address the link was sent to; by staff's own link,
// which may have been passed to anyone, by the customer's name alone. A token
// that opens nothing is not found, and a link that has run out is refused as
// its page is refused. Whether the invoice is owed anything is the payment's
// to say, as it is in the portal.
func (s *Service) Payer(ctx context.Context, token string) (*Payer, error) {
	l, inv, err := s.linked(ctx, s.db, token)
	if err != nil {
		return nil, err
	}
	if !s.sending.Links.Opens(l) {
		return nil, s.expired(l, inv)
	}
	var c models.Customer
	if err := s.db.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the invoice's customer: %w", err)
	}
	by := opener(l, inv)
	if by.Name == "" {
		by.Name = c.Name
	}
	return &Payer{Invoice: inv, Customer: c, By: by, Page: s.sending.Links.URL(l)}, nil
}

// opener is who opened inv by l, which was sent to somebody: the customer, by
// the name or else the address the link was sent to.
func opener(l models.DocumentLink, inv models.Invoice) audit.Actor {
	name := l.Name
	if name == "" {
		name = l.Email
	}
	id := inv.CustomerID
	return audit.Actor{Kind: models.ActorCustomer, ID: &id, Name: name}
}
