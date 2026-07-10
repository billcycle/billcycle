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

package mail

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// About is what an email is about, as it is now: the customer, by the slug
// their page is at and their name, the invoice it carried, by its number and
// status, and the credit note or the quote it carried, by its number. Each is
// empty when the email is about none, or it is gone.
type About struct {
	CustomerSlug     string
	CustomerName     string
	InvoiceNumber    string
	InvoiceStatus    string
	CreditNoteNumber string
	QuoteNumber      string
}

// Listed is an email as Emails lists it: the email, and what it is about.
type Listed struct {
	models.Email
	About
}

// Resendable reports whether the email can be sent again from Emails, as
// services/invoices does it: an invoice's email that failed, that nobody has
// dealt with yet, whose invoice is still there and not void.
func (l Listed) Resendable() bool {
	return l.Unhandled() && l.Template == TemplateInvoice && l.InvoiceStatus != "" &&
		l.InvoiceStatus != models.InvoiceVoid
}

// Record is one email as its record shows it: as listed, with each try at
// sending it, the first first.
type Record struct {
	Listed
	Tries []models.EmailAttempt
	// Billing is whether the address it went to is one the customer's
	// invoices go to, as they stand: Resend offers to put another in its
	// place.
	Billing bool
}

// Shown is an email as See the message shows it: as listed, with what it
// said, written again.
type Shown struct {
	Listed
	HTML string
	// Hidden is whether a link in it was left out of what was kept, so that
	// its button leads nowhere here: the page says so, rather than leave a
	// button that seems broken.
	Hidden bool
}

// listed is the emails with the customer and the invoice, the credit note or
// the quote each is about joined, for what Emails says of them now and for
// finding an email by its customer's name. No join can add a row: each meets
// at most one customer, one invoice, one credit note and one quote, by their
// primary keys.
func (s *Service) listed(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Table("emails").
		Joins("LEFT JOIN customers ON customers.id = emails.customer_id").
		Joins("LEFT JOIN invoices ON invoices.id = emails.document_id AND emails.document_kind = ?", models.LinkInvoice).
		Joins("LEFT JOIN credit_notes ON credit_notes.id = emails.document_id AND emails.document_kind = ?",
			models.DocumentCreditNote).
		Joins("LEFT JOIN quotes ON quotes.id = emails.document_id AND emails.document_kind = ?", models.LinkQuote)
}

// listedColumns are a Listed's, from the joined emails. What a join does not
// meet is NULL, and is read as nothing.
const listedColumns = "emails.*, COALESCE(customers.slug, '') AS customer_slug, " +
	"COALESCE(customers.name, '') AS customer_name, COALESCE(invoices.number, '') AS invoice_number, " +
	"COALESCE(invoices.status, '') AS invoice_status, COALESCE(credit_notes.number, '') AS credit_note_number, " +
	"COALESCE(quotes.number, '') AS quote_number"

// find is the email with id, as listed.
func (s *Service) find(ctx context.Context, id uint64) (Listed, error) {
	var found []Listed
	if err := s.listed(ctx).Select(listedColumns).Where("emails.id = ?", id).Limit(1).Scan(&found).Error; err != nil {
		return Listed{}, fmt.Errorf("read email %d: %w", id, err)
	}
	if len(found) == 0 {
		return Listed{}, apierr.NotFound("There is no email %d.", id)
	}
	return found[0], nil
}

// Get is the record of the email with id.
func (s *Service) Get(ctx context.Context, id uint64) (Record, error) {
	l, err := s.find(ctx, id)
	if err != nil {
		return Record{}, err
	}
	r := Record{Listed: l, Tries: []models.EmailAttempt{}}
	if err := s.db.WithContext(ctx).Where("email_id = ?", id).Order("attempted_at, id").Find(&r.Tries).Error; err != nil {
		return Record{}, fmt.Errorf("read email %d's tries: %w", id, err)
	}
	if l.CustomerID != nil {
		// A customer is never deleted, so one not found is only an email
		// written by hand: it goes to nobody's invoices.
		var c models.Customer
		err := s.db.WithContext(ctx).Select("id", "send_to").Take(&c, *l.CustomerID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return Record{}, fmt.Errorf("read email %d's customer: %w", id, err)
		}
		r.Billing = slices.ContainsFunc(c.SendTo, func(a string) bool { return strings.EqualFold(a, l.ToAddress) })
	}
	return r, nil
}

// Message is what the email with id said, written again from what was kept
// of it, for See the message. What opened anything was never kept, so each
// such link in it leads nowhere (standIn), and the business is as Settings ›
// General says it is now. An email not tried yet is from whoever Sending mail
// says email leaves from now, as it will be when it goes. An email from
// before what emails say was kept is not found.
func (s *Service) Message(ctx context.Context, id uint64) (Shown, error) {
	l, err := s.find(ctx, id)
	if err != nil {
		return Shown{}, err
	}
	return s.written(ctx, l)
}

// written is the email l as See the message shows it, written again from
// what was kept of it, as Message says.
func (s *Service) written(ctx context.Context, l Listed) (Shown, error) {
	if l.Kept == nil {
		return Shown{}, apierr.NotFound("What email %d said was not kept: it was sent before BillCycle kept what emails say.", l.ID)
	}
	params := maps.Clone(l.Kept)
	for _, name := range secretParams[l.Template] {
		params[name] = standIn(name)
	}
	if l.AttachedName != "" {
		// The file it carried, which a mail app shows under the message, as
		// the template does when it is given one: never in the email itself.
		// Its link stands in like the rest, for the page to point at the PDF.
		params["attached"] = map[string]any{"name": l.AttachedName, "pages": l.AttachedPages}
	}
	written, err := s.renderer.Render(ctx, l.Language, l.Template, params)
	if err != nil {
		return Shown{}, fmt.Errorf("write email %d again: %w", l.ID, err)
	}
	if l.FromAddress == "" {
		from := s.worker.From()
		l.FromName, l.FromAddress = from.Name, from.Address
	}
	return Shown{Listed: l, HTML: written.HTML, Hidden: len(secretParams[l.Template]) > 0}, nil
}

// Coming is an email not queued yet, written as it will be sent: who it will
// be from, as Sending mail says email leaves now, its subject, and what it
// says.
type Coming struct {
	FromName    string
	FromAddress string
	Subject     string
	HTML        string
}

// Preview writes m as it will be sent, for a page to show before it goes, as
// Message writes a kept email again: each link that opens anything stands
// in, as it is made only when the email goes, and the file it will carry,
// attached, ends it as a mail app shows one.
func (s *Service) Preview(ctx context.Context, m Message, attached *Attachment) (Coming, error) {
	params := maps.Clone(m.Params)
	for _, name := range secretParams[m.Template] {
		params[name] = standIn(name)
	}
	if attached != nil {
		params["attached"] = map[string]any{"name": attached.Name, "pages": attached.Pages}
	}
	written, err := s.renderer.Render(ctx, m.Language, m.Template, params)
	if err != nil {
		return Coming{}, fmt.Errorf("write the email as it will be sent: %w", err)
	}
	from := s.worker.From()
	return Coming{FromName: from.Name, FromAddress: from.Address, Subject: written.Subject, HTML: written.HTML}, nil
}

// Handle marks the failed email with id dealt with by by some other way than
// sending it again from Emails: the customer was called, say, or the address
// was put right and the invoice sent again from its own page. It leaves
// Failed, and its record says who dealt with it, and when.
func (s *Service) Handle(ctx context.Context, by audit.Actor, id uint64) error {
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if _, err := unhandled(ctx, tx, id); err != nil {
			return err
		}
		return handled(ctx, tx, id, by, s.now().UTC(), nil)
	})
	if err != nil {
		return err
	}
	s.log.Info("email marked handled", "id", id, "by", by.Name)
	return nil
}

// unhandled is the email with id, locked through tx, refused unless it
// failed and nobody has dealt with it yet: two people dealing with one
// failure at once would send it twice.
func unhandled(ctx context.Context, tx *gorm.DB, id uint64) (models.Email, error) {
	var e models.Email
	err := db.LockForUpdate(tx.WithContext(ctx)).Take(&e, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.Email{}, apierr.NotFound("There is no email %d.", id)
	}
	if err != nil {
		return models.Email{}, fmt.Errorf("read email %d: %w", id, err)
	}
	switch {
	case e.HandledAt != nil:
		return models.Email{}, apierr.Conflict("%s dealt with this email already.", e.HandledBy)
	case e.Status != models.EmailFailed:
		return models.Email{}, apierr.Conflict("This email did not fail, so there is nothing to deal with.")
	}
	return e, nil
}

// handled marks the email with id dealt with by by at now, through tx: sent
// again as the email resentAs, or, when that is nil, some other way.
func handled(ctx context.Context, tx *gorm.DB, id uint64, by audit.Actor, now time.Time, resentAs *uint64) error {
	if err := tx.WithContext(ctx).Model(&models.Email{}).Where("id = ?", id).Updates(map[string]any{
		"handled_at": now, "handled_by": utils.Truncate(by.Name, maxHandledBy), "resent_as": resentAs, "updated_at": now,
	}).Error; err != nil {
		return fmt.Errorf("mark email %d handled: %w", id, err)
	}
	return nil
}

// maxHandledBy is the most of a name handled_by holds, as its column says.
const maxHandledBy = 255
