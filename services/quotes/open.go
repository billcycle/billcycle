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

package quotes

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
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/links"
	mailer "github.com/billcycle/billcycle/services/mail"
)

// renewWait is how long after a fresh link is sent that asking again sends
// nothing more, as for an invoice's link: one email answers a page asked
// twice, and a page asked over and over fills nobody's inbox.
const renewWait = 15 * time.Minute

// Open is the quote token opens, as its customer reads it, whatever it
// stands at: the latest it was sent as, with its answer once it has one
// (Shown). Opened by a link sent to somebody, it is viewed by them, which
// the quote keeps the first time since it was last sent (viewed). Staff's
// own link names nobody, as whoever has it may be staff checking it, so it
// is counted on the link alone.
//
// A token that names no link, or a link to a quote there is no longer, is
// not found; a link that has run out is refused as expired, saying which
// quote it opened, when it stopped, and the address a fresh link would go
// to, masked, which is "" for staff's own link and for one closed
// (links.SentTo).
func (s *Service) Open(ctx context.Context, token string) (*Shown, error) {
	var out *Shown
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		l, q, err := s.linked(ctx, tx, token)
		if err != nil {
			return err
		}
		if !s.links.Opens(l) {
			return s.expired(l, q)
		}
		if _, err := s.links.Seen(ctx, tx, &l); err != nil {
			return err
		}
		if !l.IsStaffs() {
			if err := s.viewed(ctx, tx, &q, opener(l, q)); err != nil {
				return err
			}
		}
		o, err := s.read(ctx, tx, &q)
		if err != nil {
			return err
		}
		out, err = s.shown(ctx, tx, o, signerOf(l, o.Customer))
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := s.joined(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// LinkPDF is the quote token opens drawn as its PDF, refused as Open refuses
// it. Downloading it views nothing more than opening the page did.
func (s *Service) LinkPDF(ctx context.Context, token string) (*documents.File, error) {
	l, q, err := s.linked(ctx, s.db, token)
	if err != nil {
		return nil, err
	}
	if !s.links.Opens(l) {
		return nil, s.expired(l, q)
	}
	return s.pdf(ctx, s.db, &q)
}

// Renew emails a fresh link to the address the link token names was sent
// to, in place of one that has run out, in the quote's email as its template
// writes it, and says that address, masked. A link that still opens its
// quote, staff's own, which was sent to nobody, and one closed, as its
// address no longer reaches the customer, are refused. Asked again within
// renewWait, it sends nothing more.
func (s *Service) Renew(ctx context.Context, token string) (string, error) {
	var masked string
	sent := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		l, q, err := s.linked(ctx, tx, token)
		if err != nil {
			return err
		}
		if s.links.Opens(l) {
			return apierr.Conflict("This link still opens the quote.")
		}
		if l.IsStaffs() {
			return apierr.Conflict("This link was copied from the quote's page, so it was sent to nobody: ask for a fresh one.")
		}
		if l.ClosedAt != nil {
			return apierr.Conflict("This link has been closed, so no fresh one is emailed in its place: ask for one.")
		}
		masked = links.Mask(l.Email)
		all, err := s.links.Of(ctx, tx, models.LinkQuote, q.ID)
		if err != nil {
			return err
		}
		for _, o := range all {
			if o.ID > l.ID && o.Email == l.Email && s.now().Sub(o.CreatedAt) < renewWait {
				return nil
			}
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, q.CustomerID).Error; err != nil {
			return fmt.Errorf("find the quote's customer: %w", err)
		}
		o, err := s.Outgoing(ctx, q.Number, nil)
		if err != nil {
			return err
		}
		e := email{to: []string{l.Email}, subject: o.Subject, message: o.Message, attach: o.AttachPDF}
		err = s.mailEach(ctx, tx, &q, &c, e.to, func(_ mail.Address, fresh models.DocumentLink) mailer.Message {
			params := quoteParams(q, &c, s.settings.Current().General.DateFormat, s.links.URL(fresh))
			params["subject"], params["message"] = e.subject, e.message
			return mailer.Message{
				Template: mailer.TemplateQuote, Language: c.Language, To: mail.Address{Name: l.Name, Address: l.Email},
				Params: params, CustomerID: &c.ID,
				Document:  &mailer.Document{Kind: models.LinkQuote, ID: q.ID, AttachPDF: e.attach},
				DedupeKey: fmt.Sprintf("quote:%d:renewed:link:%d", q.ID, fresh.ID),
			}
		})
		if err != nil {
			return err
		}
		sent = true
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: opener(l, q), Action: ActionLinkRenewed,
			Details: map[string]any{"number": q.Number, "by": l.Name, "email": l.Email},
			About:   audit.Quote(q.ID, q.CustomerID),
		})
	})
	if err != nil {
		return "", err
	}
	if sent {
		s.log.Info("quote link renewed", "sent_to", masked)
	}
	return masked, nil
}

// viewed keeps, through tx, that who opened q, the first time it was opened
// since it was last sent, as long as it waits on its customer: when, and by
// whom, which the trail says too. Opened again, by them or anyone, it was
// viewed already. The quote's row is changed only while it says nobody has
// viewed it, so two first opens at once keep one.
func (s *Service) viewed(ctx context.Context, tx *gorm.DB, q *models.Quote, who audit.Actor) error {
	if q.Status != models.QuotePending || q.ViewedAt != nil {
		return nil
	}
	now := s.now()
	res := tx.WithContext(ctx).Model(&models.Quote{}).Where("id = ? AND viewed_at IS NULL", q.ID).
		Updates(map[string]any{"viewed_at": now, "viewed_by": who.Name})
	if res.Error != nil {
		return fmt.Errorf("keep that the quote was viewed: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil
	}
	q.ViewedAt, q.ViewedBy = &now, who.Name
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: who, Action: ActionViewed, Details: map[string]any{"number": q.Number, "version": q.Version},
		About: audit.Quote(q.ID, q.CustomerID),
	})
}

// linked is the link token names and the quote it opens. A token that names
// no link, or a link to a quote there is no longer, or to one that is a
// draft, is not found, alike, so that nobody learns which of them it was.
func (s *Service) linked(ctx context.Context, tx *gorm.DB, token string) (models.DocumentLink, models.Quote, error) {
	l, err := s.links.Find(ctx, tx, models.LinkQuote, token)
	if errors.Is(err, links.ErrNoLink) {
		return models.DocumentLink{}, models.Quote{}, noLink()
	}
	if err != nil {
		return models.DocumentLink{}, models.Quote{}, err
	}
	var q models.Quote
	err = tx.WithContext(ctx).Where("status <> ?", models.QuoteDraft).Take(&q, l.DocumentID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.DocumentLink{}, models.Quote{}, noLink()
	}
	if err != nil {
		return models.DocumentLink{}, models.Quote{}, fmt.Errorf("find the linked quote: %w", err)
	}
	return l, q, nil
}

// noLink is the refusal of a token that opens nothing.
func noLink() error {
	return apierr.NotFound("This link opens nothing. Check that it was copied whole from the email.")
}

// expired is the refusal of l, which has run out, to q, saying when it
// stopped.
func (s *Service) expired(l models.DocumentLink, q models.Quote) error {
	return apierr.LinkExpired("This link to quote %s has run out.", q.Number).WithDetails(map[string]any{
		"number": q.Number, "stopped_at": s.links.Stops(l), "sent_to": links.SentTo(l),
	})
}

// opener is who opened q by l, which was sent to somebody: the customer, by
// the name or else the address the link was sent to.
func opener(l models.DocumentLink, q models.Quote) audit.Actor {
	name := l.Name
	if name == "" {
		name = l.Email
	}
	id := q.CustomerID
	return audit.Actor{Kind: models.ActorCustomer, ID: &id, Name: name}
}
