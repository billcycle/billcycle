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
	"fmt"
	"net/mail"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
)

// remindHour is the hour of the morning, where the business is, at which the
// reminders worker sends the day's reminders (services/invoices), quotes'
// among them, which Coming up says they go at.
const remindHour = 7

// Remind reminds the customer of the quote numbered number now, as by asks
// from its page: the reminder its last week brings, sent to each address it
// was last sent to, each with a link of its own. Only a quote waiting on its
// customer that has not run out is reminded of, and only while the customer
// is on the lists. The morning's pass does not remind of it again until it is
// sent again.
func (s *Service) Remind(ctx context.Context, by audit.Actor, number string) (*One, error) {
	var out *One
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, err := lockedQuote(ctx, tx, number)
		if err != nil {
			return err
		}
		if st := q.Standing(s.Today()); st != models.QuotePending {
			return apierr.Conflict("%s is not waiting on its customer, so they are not reminded of it.", number)
		}
		c, err := quoted(ctx, tx, q.CustomerID)
		if err != nil {
			return err
		}
		if err := s.remind(ctx, tx, by, q, c); err != nil {
			return err
		}
		out, err = s.read(ctx, tx, q)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("customer reminded of a quote", "quote", number, "by", by.Name)
	return out, nil
}

// RemindDue sends the reminders of the quotes in their last week, as the
// reminders worker's morning pass: for each quote waiting on its customer,
// on the lists, whose last day is a week away or less, and which nobody
// reminded them of since it was last sent, an email to each address it was
// sent to. A quote is reminded of only when its reminder's day came after the
// day it was last sent, so that a quote sent in its last week is not chased
// at once; a day the pass did not run is caught up by the next, while the
// quote has not run out. It says how many quotes it reminded of.
//
// Each is its own transaction, with the quote locked and looked at again, so
// two passes at once remind of each once. One that meets trouble is left to
// the next pass, and the others still go; the last such trouble is returned.
func (s *Service) RemindDue(ctx context.Context) (int, error) {
	today := s.Today()
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Quote{}).
		Joins("JOIN customers ON customers.id = quotes.customer_id").
		Where("quotes.status = ? AND quotes.reminded_at IS NULL AND quotes.valid_until >= ? AND quotes.valid_until <= ?",
			models.QuotePending, today, addDays(today, models.QuoteRemindDays)).
		Where("customers.archived_at IS NULL").Order("quotes.id").Pluck("quotes.id", &ids).Error; err != nil {
		return 0, fmt.Errorf("find the quotes to remind of: %w", err)
	}
	n := 0
	var trouble error
	for _, id := range ids {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		sent, err := s.remindDue(ctx, id)
		switch {
		case err != nil:
			s.log.Error("could not remind of a quote; the next pass tries again", "quote", id, "error", err)
			trouble = err
		case sent:
			n++
		}
	}
	return n, trouble
}

// remindDue reminds of the quote with id as RemindDue does, once it is
// locked and found still to be due one, and says whether it did.
func (s *Service) remindDue(ctx context.Context, id uint64) (bool, error) {
	sent := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var q models.Quote
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&q, id).Error; err != nil {
			return fmt.Errorf("find quote %d to remind of: %w", id, err)
		}
		if !s.dueReminder(q) {
			return nil
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, q.CustomerID).Error; err != nil {
			return fmt.Errorf("find the quote's customer: %w", err)
		}
		// Archived since the pass looked: nobody is chased while they are.
		if c.ArchivedAt != nil {
			return nil
		}
		sent = true
		return s.remind(ctx, tx, audit.System, &q, &c)
	})
	return sent, err
}

// dueReminder reports whether q is due its reminder today (ReminderDue).
func (s *Service) dueReminder(q models.Quote) bool { return ReminderDue(q, s.Today(), s.zone()) }

// ReminderDue reports whether q is due its reminder on today, a day where
// the business is, in loc: it waits on its customer, has not run out,
// nobody reminded them of it since it was last sent, and its reminder's day
// has come, after the day it was last sent. The morning's pass sends it, a
// day late when the pass did not run on it; an import takes it as sent
// already, as the system the quote came from had its day to send it.
func ReminderDue(q models.Quote, today string, loc *time.Location) bool {
	if q.Status != models.QuotePending || q.RemindedAt != nil || q.ValidUntil < today || q.SentAt == nil {
		return false
	}
	on := remindOn(q)
	return on <= today && q.SentAt.In(loc).Format(time.DateOnly) < on
}

// remindOn is the day q's customer is reminded of it: a week before its last
// day.
func remindOn(q models.Quote) string { return addDays(q.ValidUntil, -models.QuoteRemindDays) }

// remind queues q's reminder to c through tx, to each address q was last sent
// to with a link of its own, which keys its email and answers q as the last
// one sent there does, and keeps that by reminded them.
func (s *Service) remind(ctx context.Context, tx *gorm.DB, by audit.Actor, q *models.Quote, c *models.Customer) error {
	now := s.now()
	all, err := s.links.Of(ctx, tx, models.LinkQuote, q.ID)
	if err != nil {
		return err
	}
	err = s.mailEach(ctx, tx, q, c, q.SendTo, asBefore(all), func(who mail.Address, l models.DocumentLink) mailer.Message {
		return mailer.Message{
			Template: mailer.TemplateQuoteReminder, Language: c.Language, To: who,
			Params: s.linkParams(*q, c, l), CustomerID: &c.ID,
			Document:  &mailer.Document{Kind: models.LinkQuote, ID: q.ID},
			DedupeKey: fmt.Sprintf("quote_reminder:%d:link:%d", q.ID, l.ID),
		}
	})
	if err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Model(&models.Quote{}).Where("id = ?", q.ID).
		Update("reminded_at", now).Error; err != nil {
		return fmt.Errorf("keep that the customer was reminded of the quote: %w", err)
	}
	q.RemindedAt = &now
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionReminded, About: audit.Quote(q.ID, q.CustomerID),
		Details: map[string]any{"number": q.Number, "to": q.SendTo, "valid_until": q.ValidUntil},
	})
}

// Coming is a quote whose customer is reminded of it in the time Coming up
// looks ahead: the quote, who it is for, and when the reminder goes, the
// morning's pass that day.
type Coming struct {
	Quote    models.Quote
	Customer models.Customer
	At       time.Time
}

// RemindersComing are the reminders of quotes the morning's passes will send
// within the time given from now, the soonest first: those due today that
// the pass has yet to send, and those to come, each on the morning of its
// day, while the quote has not run out by then.
func (s *Service) RemindersComing(ctx context.Context, within time.Duration) ([]Coming, error) {
	now := s.now()
	today := s.Today()
	var qs []models.Quote
	if err := s.db.WithContext(ctx).
		Where("status = ? AND reminded_at IS NULL AND valid_until >= ?", models.QuotePending, today).
		Order("valid_until, id").Find(&qs).Error; err != nil {
		return nil, fmt.Errorf("find the quotes to remind of: %w", err)
	}
	out := []Coming{}
	for _, q := range qs {
		if q.SentAt == nil {
			continue
		}
		on := remindOn(q)
		if s.local(*q.SentAt) >= on {
			continue
		}
		at := s.morning(max(on, today))
		if !at.After(now) {
			// Its morning went by without it: the pass that sends it is the
			// next look, which is now, or the next morning when today's
			// pass is done.
			at = now
		}
		if at.Sub(now) > within || s.local(at) > q.ValidUntil {
			continue
		}
		var c models.Customer
		if err := s.db.WithContext(ctx).Take(&c, q.CustomerID).Error; err != nil {
			return nil, fmt.Errorf("find the quote's customer: %w", err)
		}
		if c.ArchivedAt != nil {
			continue
		}
		out = append(out, Coming{Quote: q, Customer: c, At: at})
	}
	return out, nil
}

// ComingReminder is the reminder of the quote numbered number that Coming up
// lists within the time given from now, written as it will go to the first
// address the quote was sent to. Its link is made when it goes, so the
// message has none. A quote Coming up does not list is not found.
func (s *Service) ComingReminder(ctx context.Context, number string, within time.Duration) (Coming, mailer.Message, error) {
	coming, err := s.RemindersComing(ctx, within)
	if err != nil {
		return Coming{}, mailer.Message{}, err
	}
	for _, c := range coming {
		if c.Quote.Number != number || len(c.Quote.SendTo) == 0 {
			continue
		}
		q, cust := c.Quote, c.Customer
		members, err := people.Of(ctx, s.db, cust.ID)
		if err != nil {
			return Coming{}, mailer.Message{}, err
		}
		all, err := s.links.Of(ctx, s.db, models.LinkQuote, q.ID)
		if err != nil {
			return Coming{}, mailer.Message{}, err
		}
		v := s.settings.Current()
		params := quoteParams(q, &cust, v.General.DateFormat, "")
		params["answers"] = asBefore(all)(q.SendTo[0], members) && v.Portal.ApproveFromLink
		return c, mailer.Message{
			Template: mailer.TemplateQuoteReminder, Language: cust.Language,
			To:     mail.Address{Name: cust.NameAt(q.SendTo[0], members), Address: q.SendTo[0]},
			Params: params, CustomerID: &cust.ID, Document: &mailer.Document{Kind: models.LinkQuote, ID: q.ID},
		}, nil
	}
	return Coming{}, mailer.Message{}, apierr.NotFound("No reminder of %s is coming up.", number)
}

// morning is the reminders' hour on day where the business is.
func (s *Service) morning(day string) time.Time {
	d, err := time.ParseInLocation(time.DateOnly, day, s.zone())
	if err != nil {
		return s.now()
	}
	return d.Add(remindHour * time.Hour)
}

// addDays is day, as 2006-01-02, n days on (or back, when n is below 0).
func addDays(day string, n int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}
