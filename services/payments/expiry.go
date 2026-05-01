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

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/utils"
)

const (
	// ExpiryEvery is how often the card expiry worker looks whether the
	// day's reminders are due: how late after 9:00 they go at most, and how
	// soon a run that met trouble is tried again.
	ExpiryEvery = time.Minute
	// ExpiryDaily is how often the reminders go, which is what Settings ›
	// Server counts the worker late from: unlike the looks, only a run that
	// reminds is recorded.
	ExpiryDaily = 24 * time.Hour
	// expiryHour is the hour where the business is from which the day's
	// reminders go, as Settings › Server says: after the morning's runs and
	// reminders, in the working day.
	expiryHour = 9
)

// ActionExpiryReminded is the trail's name for the email BillCycle sent a
// customer's contact to say a card they saved is about to run out.
const ActionExpiryReminded = "payments.expiry_reminded"

// RunExpiry reminds the customers whose saved cards are about to run out,
// once a day from 9:00 where the business is, until ctx is done.
func (s *Service) RunExpiry(ctx context.Context) {
	tick := time.NewTicker(ExpiryEvery)
	defer tick.Stop()
	// done is the day this instance knows the reminders went, so that it
	// does not ask the database again until the next.
	done := ""
	for {
		done = s.lookForExpiring(ctx, done)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// lookForExpiring sends today's reminders when they are due, unless they went
// already (done, or the job's last run says so), and records the run. It
// returns the day the reminders are known to have gone.
//
// Whether they went is the last run's to say, as it is kept for every
// instance: one that started after another reminded sends nothing. Two
// running at once remind each card once still (remindExpiry).
func (s *Service) lookForExpiring(ctx context.Context, done string) string {
	now := s.now().In(s.zone())
	today := now.Format(time.DateOnly)
	if today == done || now.Hour() < expiryHour {
		return done
	}
	gone, err := s.expiryRemindedSince(ctx,
		time.Date(now.Year(), now.Month(), now.Day(), expiryHour, 0, 0, 0, now.Location()))
	if err != nil {
		s.expiryFailed(ctx, err)
		return done
	}
	if gone {
		return today
	}
	ending, err := s.RemindExpiring(ctx)
	if err != nil {
		s.expiryFailed(ctx, err)
		return done
	}
	if s.runs != nil {
		s.runs.Counted(ctx, jobs.CardExpiry, ending)
	}
	return today
}

// expiryFailed records a run that met trouble, which the next look tries
// again. One cut short as the server stops met none of its own, and is not
// recorded: the next start reminds whom it did not.
func (s *Service) expiryFailed(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}
	s.log.Error("could not remind every customer whose card is about to expire; trying again in a minute",
		"error", err)
	if s.runs != nil {
		s.runs.Failed(ctx, jobs.CardExpiry, err)
	}
}

// expiryRemindedSince reports whether the reminders went at or after from,
// today's 9:00: the job's last run, from then, met no trouble. Without the
// runs kept, nothing says so.
func (s *Service) expiryRemindedSince(ctx context.Context, from time.Time) (bool, error) {
	if s.runs == nil {
		return false, nil
	}
	last, ok, err := s.runs.Last(ctx, jobs.CardExpiry)
	if err != nil || !ok {
		return false, err
	}
	return last.FailingSince == nil && !last.LastRunAt.Before(from), nil
}

// RemindExpiring emails the contact of each customer with a saved card that
// runs out within the days Settings › Autopay & retries sets, counted to the
// end of the month printed on it, to ask for the new card before it stops
// working: once for that expiry, so that a card the provider gives a new one
// is reminded of that in turn. With the reminder off, nobody is. It answers
// how many saved cards end this month, which Settings › Server says of the
// run, as the cards most at stake.
//
// A card that cannot be reminded is left for the next day's run, so that one
// stops no other; the run reports the first trouble it met.
func (s *Service) RemindExpiring(ctx context.Context) (int, error) {
	days := s.settings.Current().Autopay.ExpiryReminder
	at := s.now().In(s.zone())
	today := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	// The cards read are those that end by the day the reminder reaches, or
	// by the end of this month, whichever is later, as both are wanted.
	monthEnd := time.Date(at.Year(), at.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	cards, err := s.Expiring(ctx, max(days, int(monthEnd.Sub(today)/(24*time.Hour))))
	if err != nil {
		return 0, err
	}
	by, monthEnds := today.AddDate(0, 0, days).Format(time.DateOnly), monthEnd.Format(time.DateOnly)
	ending := 0
	var first error
	for _, card := range cards {
		if card.EndsOn <= monthEnds {
			ending++
		}
		if days == 0 || card.EndsOn > by {
			continue
		}
		if err := s.remindExpiry(ctx, card); err != nil && first == nil {
			first = err
		}
	}
	return ending, first
}

// remindExpiry emails card's customer's contact that the card runs out at
// the end of its month, and keeps on the card that it was reminded of that
// expiry, with Activity's entry, in one transaction. A card reminded of it
// already, by this run or another server's, or removed meanwhile, is left as
// it is.
//
// The email says what autopay pays with the card while autopay is on and
// charges it, as what a card left to run out would stop.
func (s *Service) remindExpiry(ctx context.Context, card ExpiringCard) error {
	m, c := card.Method, card.Customer
	month := fmt.Sprintf("%04d-%02d", m.ExpYear, m.ExpMonth)
	if m.RemindedFor == month {
		return nil
	}
	now := s.now()
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		claimed := tx.WithContext(ctx).Model(&models.PaymentMethod{}).
			Where("id = ? AND reminded_for <> ?", m.ID, month).UpdateColumn("reminded_for", month)
		if claimed.Error != nil {
			return fmt.Errorf("mark card %d reminded: %w", m.ID, claimed.Error)
		}
		if claimed.RowsAffected == 0 {
			return nil
		}
		autopay := c.Autopay == models.AutopayOn && c.AutopayMethodID != nil && *c.AutopayMethodID == m.ID
		pays := ""
		if autopay {
			var names []string
			if err := tx.WithContext(ctx).Model(&models.Subscription{}).
				Where("customer_id = ? AND charge_itself = ? AND status <> ?", c.ID, true, models.SubscriptionEnded).
				Order("id").Pluck("name", &names).Error; err != nil {
				return fmt.Errorf("read what customer %d's autopay pays: %w", c.ID, err)
			}
			pays = joinAnd(names)
		}
		if s.receipts.Outbox != nil {
			method := s.receipts.Documents.Method(c.Language, models.Payment{
				Method: m.Kind, CardBrand: m.CardBrand, BankName: m.BankName, Last4: m.Last4,
			})
			ends := time.Date(m.ExpYear, time.Month(m.ExpMonth), 1, 0, 0, 0, 0, time.UTC).Format("January 2006")
			err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
				Template: mailer.TemplateCardExpiring, Language: c.Language,
				To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID,
				Params: map[string]any{
					"customer": c.Name, "first": utils.FirstName(c.Contact), "method": method, "ends": ends,
					"autopay": autopay, "pays": pays, "link": s.methodsPage,
				},
			})
			if err != nil {
				return err
			}
		}
		details := methodDetails(m)
		details["to"], details["contact"], details["ends_on"] = c.Email, contactOf(c), card.EndsOn
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.System, Action: ActionExpiryReminded, About: audit.Customer(c.ID), Details: details,
		})
	})
	if err != nil {
		return fmt.Errorf("remind customer %d of card %d: %w", c.ID, m.ID, err)
	}
	return nil
}

// joinAnd writes names as a list in English, "Website care and Hosting", as
// the emails are written: "Website care, Hosting and Backups" for three.
func joinAnd(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
