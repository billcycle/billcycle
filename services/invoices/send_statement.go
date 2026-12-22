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
	"maps"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/documents"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/utils"
)

// Staff send a customer their statement from the customer's page: an email in
// their language, written in a window as an invoice's is, with the PDF
// attached. Anybody who sees the customer may open the statement; sending it
// is for whoever sends invoices. What was sent is kept (models.Statement), as
// the account it tells of has moved on by the next payment.

// ActionStatementSent is a customer's statement emailed to them by staff,
// about the customer.
const ActionStatementSent = "customers.statement_sent"

// StatementEmail is the email a customer's statement would be sent with now,
// as the window it is sent from opens: the addresses their invoices go to,
// the subject and the message its template writes, and the days the statement
// covers, from From, until another is chosen, to Today, each as YYYY-MM-DD
// where the business is.
type StatementEmail struct {
	To      []string
	Subject string
	Message string
	From    string
	Today   string
}

// StatementEmail is the email the statement of the customer whose address
// name is slug would be sent with now. An archived customer is sent theirs
// as anybody is: they may still owe what it lists.
func (s *Service) StatementEmail(ctx context.Context, slug string) (StatementEmail, error) {
	c, err := s.customerCalled(ctx, slug)
	if err != nil {
		return StatementEmail{}, err
	}
	today := s.Today()
	subject, message, err := s.statementWords(c, today)
	if err != nil {
		return StatementEmail{}, err
	}
	return StatementEmail{
		To: invoicedTo(c), Subject: subject, Message: message, From: startOfLastMonth(today), Today: today,
	}, nil
}

// statementWords are the subject and the message their template writes
// customer c, in their language, for a statement that runs to the day until.
func (s *Service) statementWords(c models.Customer, until string) (subject, message string, err error) {
	params := map[string]any{"first": utils.FirstName(c.Contact), "until_long": c.Locale().FullDay(until)}
	if subject, err = s.sending.Words.Block(c.Language, mailer.TemplateStatement, "default_subject", params); err != nil {
		return "", "", err
	}
	message, err = s.sending.Words.Block(c.Language, mailer.TemplateStatement, "default_message", params)
	return subject, message, err
}

// StatementInput is what that window says: whom the statement goes to, its
// email's subject and message, and the day the statement starts, the start of
// last month when it says none.
type StatementInput struct {
	To      []string
	Subject string
	Message string
	From    string
}

// SendStatement emails the customer whose address name is slug their
// statement, as by sends it: drawn now, from in.From to today, kept as it was
// drawn, and attached to an email to each address in in, all of it queued in
// the transaction that keeps it. It answers the statement kept, without its
// PDF, and the addresses it went to.
//
// Each address that is somebody's who sees invoices in the portal is led
// there; anybody else has the PDF alone, as the portal would only turn them
// away.
func (s *Service) SendStatement(ctx context.Context, by audit.Actor, slug string, in StatementInput,
) (*models.Statement, []string, error) {
	to, err := recipients("to", "A statement", in.To)
	if err != nil {
		return nil, nil, err
	}
	if len(to) == 0 {
		return nil, nil, invalid("to", "Add who the statement goes to.")
	}
	subject, err := CheckSubject(in.Subject)
	if err != nil {
		return nil, nil, err
	}
	message, err := CheckMessage(in.Message)
	if err != nil {
		return nil, nil, err
	}
	c, st, err := s.statementOf(ctx, slug, in.From)
	if err != nil {
		return nil, nil, err
	}
	kept, err := s.sendStatement(ctx, by, c, st, StatementInput{To: to, Subject: subject, Message: message}, false)
	if err != nil {
		return nil, nil, err
	}
	s.log.Info("statement sent", "statement", kept.ID, "customer", c.ID, "to", len(to), "by", by.Name)
	return kept, to, nil
}

// sendStatement draws st, the account of customer c, keeps it as it is drawn,
// and queues the email that carries it, to the addresses and in the words in
// says, in one transaction, as by sends it. It answers the statement kept,
// without its PDF.
//
// With onceADay, a customer already sent a statement that runs to the same
// day is sent no other, and it answers none. They are held first, so that
// two members of staff at it at once do not both send them one; and each
// email is keyed by the day as well, as two servers that share a database
// cluster do not wait for each other's holds: the one that comes second is
// made to look again.
func (s *Service) sendStatement(ctx context.Context, by audit.Actor, c models.Customer, st documents.Statement,
	in StatementInput, onceADay bool,
) (*models.Statement, error) {
	f, err := s.drawStatement(ctx, st)
	if err != nil {
		return nil, err
	}
	params := s.statementParams(c, st)
	params["subject"], params["message"] = in.Subject, in.Message
	var kept *models.Statement
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		kept = nil
		if onceADay {
			if had, err := hadStatement(ctx, tx, c.ID, st.Today); err != nil || had {
				return err
			}
		}
		row := models.Statement{
			CustomerID: c.ID, StartsOn: st.From, EndsOn: st.Today, Name: f.Name, Pages: f.Pages, Content: f.Data,
			SentBy: by.Name, SentAt: s.now(),
		}
		if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
			return fmt.Errorf("keep the statement as it is sent: %w", err)
		}
		key := fmt.Sprintf("statement:%d", row.ID)
		if onceADay {
			key = fmt.Sprintf("statement:%d:%s", c.ID, st.Today)
		}
		if err := s.mailStatement(ctx, tx, c, row.ID, key, in.To, params); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, row.SentAt, audit.Event{
			Actor: by, Action: ActionStatementSent, About: audit.Customer(c.ID),
			Details: map[string]any{"to": in.To, "from": st.From, "until": st.Today},
		}); err != nil {
			return err
		}
		row.Content = nil
		kept = &row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return kept, nil
}

// hadStatement reports whether customer id was sent a statement that runs to
// the day until, which only one sent on that day does. The customer is held
// for the rest of tx.
func hadStatement(ctx context.Context, tx *gorm.DB, id uint64, until string) (bool, error) {
	var c models.Customer
	if err := db.LockForUpdate(tx.WithContext(ctx)).Select("id").Take(&c, id).Error; err != nil {
		return false, fmt.Errorf("hold the customer to send a statement to: %w", err)
	}
	var n int64
	if err := tx.WithContext(ctx).Model(&models.Statement{}).Where("customer_id = ? AND ends_on = ?", id, until).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("find whether the customer was sent a statement: %w", err)
	}
	return n > 0, nil
}

// mailStatement queues through tx the email that carries customer c's
// statement id to each address in to, once for key, written with params, with
// the portal's Invoices for whoever sees them there.
func (s *Service) mailStatement(ctx context.Context, tx *gorm.DB, c models.Customer, id uint64, key string,
	to []string, params map[string]any,
) error {
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	for i, address := range to {
		theirs := maps.Clone(params)
		theirs["link"] = ""
		if !c.Archived() && seesInvoices(address, members) {
			theirs["link"] = s.invoicesPage
		}
		if err := s.sending.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateStatement, Language: c.Language, To: addressed(address, c, members),
			Params: theirs, CustomerID: &c.ID,
			Document:  &mailer.Document{Kind: models.DocumentStatement, ID: id, AttachPDF: true},
			DedupeKey: fmt.Sprintf("%s:c%d", key, i),
		}); err != nil {
			return err
		}
	}
	return nil
}

// seesInvoices reports whether address is that of one of members whose place
// at the customer lets them see its invoices in the portal.
func seesInvoices(address string, members []models.Member) bool {
	return slices.ContainsFunc(members, func(m models.Member) bool {
		return m.Person.EmailKey == utils.FoldEmail(address) && portal.Allows(m.Membership.Role, portal.SeeInvoices)
	})
}

// statementParams are what the email that carries st says of it, to customer
// c: the days it covers, where the account stands on the last of them, as
// the PDF's own totals say it, and what is open and overdue.
func (s *Service) statementParams(c models.Customer, st documents.Statement) map[string]any {
	format, loc := s.settings.Current().General.DateFormat, c.Locale()
	owed := st.Closing()
	params := map[string]any{
		"customer": c.Name, "first": utils.FirstName(c.Contact), "from": loc.Day(format, st.From),
		"until": loc.Day(format, st.Today), "until_long": loc.FullDay(st.Today),
		"amount": loc.Money(max(owed, -owed), st.Currency), "credit": owed < 0, "open": len(st.Open), "overdue": "",
	}
	if late := st.Overdue(); late > 0 {
		params["overdue"] = loc.Money(late, st.Currency)
	}
	return params
}

// SentStatement is the statement with id as it was emailed to customer
// customerID: the PDF they have.
func (s *Service) SentStatement(ctx context.Context, customerID, id uint64) (*documents.File, error) {
	var kept models.Statement
	err := s.db.WithContext(ctx).Where("customer_id = ?", customerID).Take(&kept, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apierr.NotFound("There is no statement %d.", id)
	}
	if err != nil {
		return nil, fmt.Errorf("find statement %d: %w", id, err)
	}
	return &documents.File{Name: kept.Name, Data: kept.Content, Pages: kept.Pages}, nil
}

// statementAttached is the statement with id as its email carries it
// (Attachment).
func (s *Service) statementAttached(ctx context.Context, id uint64) (*mailer.Attachment, error) {
	var kept models.Statement
	if err := s.db.WithContext(ctx).Take(&kept, id).Error; err != nil {
		return nil, fmt.Errorf("find statement %d to attach: %w", id, err)
	}
	return &mailer.Attachment{Name: kept.Name, Type: "application/pdf", Data: kept.Content, Pages: kept.Pages}, nil
}
