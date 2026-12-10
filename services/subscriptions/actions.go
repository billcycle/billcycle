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

package subscriptions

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
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// The ways End ends a subscription: now; after its next run, the last it
// makes; or on a day, its runs on or before which are still made.
const (
	EndNow       = "now"
	EndAfterNext = "after_next"
	EndOn        = "on"
)

// maxWhy is the most bytes of why a run was skipped that its trail keeps.
const maxWhy = 500

// RunNow makes the next run of the subscription with id now, whatever its
// day: an active one's next run, or a scheduled one's first, which then
// starts today, billing today's month. Its invoice is made as the run's
// would be, and sent as its runs are, and the schedule moves on as though the
// day had come. One paused or ended is refused, as is one whose run would
// wait: its customer archived, or paying in another currency now.
func (s *Service) RunNow(ctx context.Context, by audit.Actor, id uint64) error {
	sent := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		action := ActionRanNow
		switch {
		case sub.Cancelled():
			return errCancelled(sub)
		case sub.Status == models.SubscriptionActive:
		case sub.Status == models.SubscriptionScheduled:
			today := s.Today()
			sub.StartsOn, sub.NextRunOn, action = today, &today, ActionStartedNow
		case sub.Status == models.SubscriptionPaused:
			return apierr.Conflict("It is paused, and makes no invoice until it is resumed.")
		default:
			return apierr.Conflict("This subscription has ended, and makes no more invoices.")
		}
		c, err := billed(ctx, tx, sub)
		if err != nil {
			return err
		}
		if err := billable(c, sub); err != nil {
			return err
		}
		on := *sub.NextRunOn
		made, err := s.makeRun(ctx, tx, sub, c)
		if err != nil {
			return err
		}
		if !made {
			return apierr.Conflict("Nothing it bills starts by its next run, on %s: there is nothing to invoice yet.",
				utils.OnFullDay(on))
		}
		sent = sub.SendItself
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: action, Details: map[string]any{"name": sub.Name, "run_on": on},
			About: audit.Subscription(sub.ID, c.ID),
		})
	})
	if err != nil || !sent {
		return err
	}
	// Sent now, as the morning's runs are, rather than at the scheduled
	// sends' next look; what cannot be sent is kept with why, as for any
	// scheduled send, and the run stands.
	if _, err := s.invoices.SendDue(ctx); err != nil {
		s.log.Error("could not send the invoice run now; the scheduled sends will", "error", err)
	}
	return nil
}

// billable refuses c, whom sub bills, when its runs would wait for them:
// archived, or paying in another currency now than it bills in.
func billable(c models.Customer, sub *models.Subscription) error {
	if c.ArchivedAt != nil {
		return apierr.Conflict("%s is archived, and nobody archived is billed: bring them back first.", c.Name)
	}
	if c.Currency != sub.Currency {
		return apierr.Conflict("%s pays in %s now, and it bills in %s: check its amounts and save it first.",
			c.Name, c.Currency, sub.Currency)
	}
	return nil
}

// Pause pauses the active subscription with id until the day until
// (2006-01-02), after today: no invoice is made for its runs before it, and
// from its first run on or after it, it runs again by itself. One with no run
// left after it is refused, to be ended instead.
func (s *Service) Pause(ctx context.Context, by audit.Actor, id uint64, until string) error {
	until = strings.TrimSpace(until)
	if _, err := time.Parse(time.DateOnly, until); err != nil {
		return invalid("until", "Choose the day it runs again from.")
	}
	if until <= s.Today() {
		return invalid("until", "A pause lasts until a day after today.")
	}
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if sub.Cancelled() {
			return errCancelled(sub)
		}
		if sub.Status != models.SubscriptionActive {
			return apierr.Conflict("Only an active subscription can be paused.")
		}
		if len(runsFrom(*sub, until, 1)) == 0 {
			return invalid("until", "It makes no more invoices after that day: end it instead.")
		}
		sub.Status, sub.PausedUntil, sub.PausedBy, sub.UpdatedAt = models.SubscriptionPaused, &until, by.Name, s.now()
		if err := tx.WithContext(ctx).Select("status", "paused_until", "paused_by", "updated_at").
			Updates(sub).Error; err != nil {
			return fmt.Errorf("pause the subscription: %w", err)
		}
		if err := s.marked(ctx, tx, sub, models.RecurringPaused, sub.Monthly, &until, sub.UpdatedAt); err != nil {
			return err
		}
		return audit.Record(ctx, tx, sub.UpdatedAt, audit.Event{
			Actor: by, Action: ActionPaused, Details: map[string]any{"name": sub.Name, "until": until},
			About: audit.Subscription(sub.ID, sub.CustomerID),
		})
	})
}

// Resume ends the pause of the paused subscription with id now: it runs again
// from its first run on or after today, the runs of the pause so far left
// unmade.
func (s *Service) Resume(ctx context.Context, by audit.Actor, id uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if sub.Status != models.SubscriptionPaused {
			return apierr.Conflict("Only a paused subscription can be resumed.")
		}
		return s.resume(ctx, tx, by, sub, s.Today())
	})
}

// resume makes sub, which is paused, run again through tx from its first run
// on or after the day from, and records who did. One whose end came in the
// pause, a change having moved it, ends instead.
func (s *Service) resume(ctx context.Context, tx *gorm.DB, by audit.Actor, sub *models.Subscription,
	from string,
) error {
	action, ds := ActionResumed, map[string]any{"name": sub.Name}
	if next := runsFrom(*sub, from, 1); len(next) > 0 {
		d := next[0].Format(time.DateOnly)
		sub.Status, sub.NextRunOn, ds["next_run_on"] = models.SubscriptionActive, &d, d
	} else {
		sub.Status, sub.NextRunOn, action, ds["runs"] = models.SubscriptionEnded, nil, ActionEnded, sub.Runs
	}
	sub.PausedUntil, sub.PausedBy, sub.UpdatedAt = nil, "", s.now()
	if err := tx.WithContext(ctx).Select("status", "next_run_on", "paused_until", "paused_by", "updated_at").
		Updates(sub).Error; err != nil {
		return fmt.Errorf("resume the subscription: %w", err)
	}
	// Paused, it added nothing: resumed, it adds its share again; ended, it
	// still adds nothing, and never will.
	var err error
	if action == ActionEnded {
		err = s.ended(ctx, tx, sub, true, 0, sub.UpdatedAt)
	} else {
		err = s.marked(ctx, tx, sub, models.RecurringResumed, 0, nil, sub.UpdatedAt)
	}
	if err != nil {
		return err
	}
	return audit.Record(ctx, tx, sub.UpdatedAt, audit.Event{
		Actor: by, Action: action, Details: ds, About: audit.Subscription(sub.ID, sub.CustomerID),
	})
}

// resumeDue resumes, as BillCycle, every paused subscription whose pause
// ends on or before the day through, from that day, so that a run on it, or
// after it and missed, is made as any run due; and each that autopay paused
// after its last try at an invoice, with no day to run again from, once its
// customer has chosen another card or bank account for autopay, from today,
// the runs of the pause left unmade. One that meets trouble stays paused, for
// the next pass, and stops no other; the first trouble is reported.
func (s *Service) resumeDue(ctx context.Context, through string) error {
	var due []models.Subscription
	charging := s.db.Model(&models.Customer{}).Select("id").
		Where("autopay = ? AND autopay_method_id IS NOT NULL", models.AutopayOn)
	if err := s.db.WithContext(ctx).Select("id", "paused_until").
		Where("status = ? AND (paused_until <= ? OR (paused_until IS NULL AND customer_id IN (?)))",
			models.SubscriptionPaused, through, charging).
		Order("id").Find(&due).Error; err != nil {
		return fmt.Errorf("find the pauses that end: %w", err)
	}
	var trouble error
	for _, sub := range due {
		var err error
		if sub.PausedUntil == nil {
			err = s.resumeCharging(ctx, sub.ID)
		} else {
			err = s.resumeOne(ctx, sub.ID, through)
		}
		if err != nil {
			s.log.Error("could not resume a subscription", "subscription", sub.ID, "error", err)
			if trouble == nil {
				trouble = fmt.Errorf("resume subscription %d: %w", sub.ID, err)
			}
		}
	}
	return trouble
}

// resumeCharging resumes the subscription with id, as BillCycle, from today,
// when autopay paused it after its last try at an invoice and its customer's
// autopay is on again with a method: staff may have resumed or ended it
// since it was found, and the customer turned autopay off.
func (s *Service) resumeCharging(ctx context.Context, id uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if !pausedForGood(*sub) {
			return nil
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, sub.CustomerID).Error; err != nil {
			return fmt.Errorf("find the customer of subscription %d: %w", id, err)
		}
		if c.Autopay != models.AutopayOn || c.AutopayMethodID == nil {
			return nil
		}
		return s.resume(ctx, tx, audit.System, sub, s.Today())
	})
}

// resumeOne resumes the subscription with id, as BillCycle, from the day its
// pause ends, when it is still paused and that day is on or before through:
// staff may have resumed or ended it since it was found.
func (s *Service) resumeOne(ctx context.Context, id uint64, through string) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if sub.Status != models.SubscriptionPaused || sub.PausedUntil == nil || *sub.PausedUntil > through {
			return nil
		}
		return s.resume(ctx, tx, audit.System, sub, *sub.PausedUntil)
	})
}

// Skip skips the next run of the active subscription with id: no invoice is
// made for it, and none counted for an end after so many, and its schedule
// moves on to the run after. Its last run cannot be skipped: it is ended
// instead. With tell, its customer is emailed that the run's month is
// skipped; why, kept on its trail, is not said to them.
func (s *Service) Skip(ctx context.Context, by audit.Actor, id uint64, tell bool, why string) error {
	why = within(strings.TrimSpace(why), maxWhy)
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if sub.Cancelled() {
			return errCancelled(sub)
		}
		if sub.Status != models.SubscriptionActive || sub.NextRunOn == nil {
			return apierr.Conflict("Only an active subscription's next run can be skipped.")
		}
		skipped := *sub.NextRunOn
		next, ok := SkipTo(*sub)
		if !ok {
			return apierr.Conflict("The %s run is its last: end it instead.", utils.OnMonthDay(skipped))
		}
		sub.NextRunOn, sub.UpdatedAt = &next, s.now()
		if err := tx.WithContext(ctx).Select("next_run_on", "updated_at").Updates(sub).Error; err != nil {
			return fmt.Errorf("skip the run: %w", err)
		}
		if err := audit.Record(ctx, tx, sub.UpdatedAt, audit.Event{
			Actor: by, Action: ActionSkipped,
			Details: map[string]any{
				"name": sub.Name, "skipped": skipped, "next_run_on": next, "why": why, "told": tell,
			},
			About: audit.Subscription(sub.ID, sub.CustomerID),
		}); err != nil {
			return err
		}
		if !tell {
			return nil
		}
		c, err := billed(ctx, tx, sub)
		if err != nil {
			return err
		}
		return s.tell(ctx, tx, c, sub, mailer.TemplateSubscriptionSkipped, map[string]any{
			"month": monthIn(day(skipped), c.Language), "skipped": s.writeDay(c.Locale(), skipped),
			"next": s.writeDay(c.Locale(), next),
		})
	})
}

// SkipTo is the day a skip would move sub's next run to, the run after it,
// and whether its next run can be skipped: it must be active, and the run
// not its last. A run skipped is none of an end after so many, so only an
// end on a day makes a run the last.
func SkipTo(sub models.Subscription) (string, bool) {
	if sub.Status != models.SubscriptionActive || sub.NextRunOn == nil {
		return "", false
	}
	every := EveryOf(sub)
	after := every.Runs(every.After(day(*sub.NextRunOn)), endOf(sub, sub.Runs), 1)
	if len(after) == 0 {
		return "", false
	}
	return after[0].Format(time.DateOnly), true
}

// End ends the subscription with id as when says (EndNow, EndAfterNext or
// EndOn, on a day on, today or later). An end for later is kept as its end
// on a day, its runs until then made as ever; one that leaves it no run to
// come ends it now. With tell, its customer is emailed when it ends. One that
// has ended is refused.
func (s *Service) End(ctx context.Context, by audit.Actor, id uint64, when, on string, tell bool) error {
	on = strings.TrimSpace(on)
	switch when {
	case EndNow, EndAfterNext:
	case EndOn:
		if _, err := time.Parse(time.DateOnly, on); err != nil {
			return invalid("on", "Choose the last day it may run on.")
		}
		if on < s.Today() {
			return invalid("on", "It can end today or later.")
		}
	default:
		return invalid("when", "Say when it ends: now, after its next run, or on a day.")
	}
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if sub.Status == models.SubscriptionEnded {
			return apierr.Conflict("This subscription has ended already.")
		}
		action, err := s.end(ctx, tx, by, sub, when, on)
		if err != nil || !tell {
			return err
		}
		c, err := billed(ctx, tx, sub)
		if err != nil {
			return err
		}
		params := map[string]any{"ended": s.writeDay(c.Locale(), s.Today())}
		if action == ActionEndSet {
			params = map[string]any{"last": s.writeDay(c.Locale(), lastRun(*sub))}
		}
		return s.tell(ctx, tx, c, sub, mailer.TemplateSubscriptionEnded, params)
	})
}

// EndAll ends now, through tx, the transaction that archives the customer
// with id, each of their subscriptions that has not ended, as End ends one
// now: scheduled, active, paused, or cancelled and running to its last day.
// Nobody archived is billed, so their runs would only wait, and bringing
// the customer back would make every run missed meanwhile at once. Each
// end is on its History and Activity as by, who archived them; the
// customer is not emailed, as archiving them tells them nothing. Bringing
// them back starts none again.
func (s *Service) EndAll(ctx context.Context, tx *gorm.DB, by audit.Actor, customer uint64) error {
	var subs []models.Subscription
	if err := db.LockForUpdate(tx.WithContext(ctx)).
		Where("customer_id = ? AND status <> ?", customer, models.SubscriptionEnded).
		Order("id").Find(&subs).Error; err != nil {
		return fmt.Errorf("find the customer's subscriptions to end: %w", err)
	}
	for i := range subs {
		if _, err := s.end(ctx, tx, by, &subs[i], EndNow, ""); err != nil {
			return err
		}
	}
	return nil
}

// end ends sub, locked through tx and not ended, as when says (End), and
// records it as by's doing: ended now, which its history and Activity say,
// or its end set for later. It reports which of the two it was.
func (s *Service) end(ctx context.Context, tx *gorm.DB, by audit.Actor, sub *models.Subscription,
	when, on string,
) (string, error) {
	// A cancelled one ends by itself after the day it runs to: it can only
	// be ended sooner, now.
	if sub.Cancelled() && when != EndNow {
		return "", apierr.Conflict("It is cancelled, and ends after %s by itself: end it now, or let it run to then.",
			utils.OnFullDay(*sub.CancelEndsOn))
	}
	switch when {
	case EndAfterNext:
		next := Next(*sub, 1)
		if len(next) == 0 {
			return "", apierr.Conflict("It has no next run to end after.")
		}
		on = next[0].On
	case EndNow:
		on = ""
	}
	// What it added, and whether it had started, before it ended.
	started, before := sub.Status != models.SubscriptionScheduled, sub.Recurring()
	action, ds := ActionEndSet, map[string]any{"name": sub.Name}
	if on != "" {
		sub.EndsOn, sub.EndsAfter = &on, nil
		ds["ends_on"] = on
	}
	if on == "" || len(Next(*sub, 1)) == 0 {
		sub.Status, sub.NextRunOn, sub.PausedUntil, sub.PausedBy = models.SubscriptionEnded, nil, nil, ""
		action, ds["runs"] = ActionEnded, sub.Runs
	}
	sub.UpdatedAt = s.now()
	if err := tx.WithContext(ctx).
		Select("status", "next_run_on", "ends_on", "ends_after", "paused_until", "paused_by", "updated_at").
		Updates(sub).Error; err != nil {
		return "", fmt.Errorf("end the subscription: %w", err)
	}
	if action == ActionEnded {
		if err := s.ended(ctx, tx, sub, started, before, sub.UpdatedAt); err != nil {
			return "", err
		}
	}
	return action, audit.Record(ctx, tx, sub.UpdatedAt, audit.Event{
		Actor: by, Action: action, Details: ds, About: audit.Subscription(sub.ID, sub.CustomerID),
	})
}

// lastRun is the day of the last run sub, which ends on a day, makes.
func lastRun(sub models.Subscription) string {
	every, end := EveryOf(sub), endOf(sub, sub.Runs)
	last := day(*sub.NextRunOn)
	for {
		next := every.Runs(every.After(last), end, 1)
		if len(next) == 0 {
			return last.Format(time.DateOnly)
		}
		last = next[0]
	}
}

// tell queues, through tx, the email template to each address c's invoices go
// to, about sub, with params besides those every such email has: the
// customer, the contact's first name and what it bills for.
func (s *Service) tell(ctx context.Context, tx *gorm.DB, c models.Customer, sub *models.Subscription,
	template string, params map[string]any,
) error {
	return s.tellOnce(ctx, tx, c, sub, template, params, "")
}

// tellOnce is tell, once for the change named by key when key is not empty:
// each email's key is key and which of the addresses it went to, ":c0" for
// the first, by which the change's emails are found again.
func (s *Service) tellOnce(ctx context.Context, tx *gorm.DB, c models.Customer, sub *models.Subscription,
	template string, params map[string]any, key string,
) error {
	if s.mailer == nil {
		return nil
	}
	params["customer"], params["first"], params["name"] = c.Name, utils.FirstName(c.Contact), sub.Name
	to := c.SendTo
	if len(to) == 0 {
		to = []string{c.Email}
	}
	members, err := people.Of(ctx, tx, c.ID)
	if err != nil {
		return err
	}
	for i, address := range to {
		m := mailer.Message{
			Template: template, Language: c.Language, To: mail.Address{Name: c.NameAt(address, members), Address: address},
			CustomerID: &c.ID, Params: params,
		}
		if key != "" {
			m.DedupeKey = fmt.Sprintf("%s:c%d", key, i)
		}
		if err := s.mailer.Queue(ctx, tx, m); err != nil {
			return err
		}
	}
	return nil
}

// tellAmount emails customer c that sub bills another amount from its next
// run (for one paused, the run it resumes with: billsFrom) than it did as
// was.
func (s *Service) tellAmount(ctx context.Context, tx *gorm.DB, c models.Customer, sub, was models.Subscription) error {
	loc := c.Locale()
	params := map[string]any{"next": s.writeDay(loc, *s.billsFrom(sub))}
	everyAmount(params, "amount", loc, sub)
	everyAmount(params, "before", loc, was)
	return s.tell(ctx, tx, c, &sub, mailer.TemplateSubscriptionAmount, params)
}

// writeDay is the day kept (2006-01-02) as l writes days, which English
// writes as Settings › General says.
func (s *Service) writeDay(l utils.Locale, kept string) string {
	return l.Day(s.settings.Current().General.DateFormat, kept)
}

// errCancelled refuses to change sub, which its customer cancelled, but to
// keep it going or end it now: it runs to the day it ends, and makes no more
// invoices.
func errCancelled(sub *models.Subscription) error {
	return apierr.Conflict("Its customer cancelled it, and it ends after %s, making no more invoices: keep it "+
		"going first.", utils.OnFullDay(*sub.CancelEndsOn))
}
