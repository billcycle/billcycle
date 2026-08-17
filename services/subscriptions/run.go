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
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/jobs"
)

const (
	// RunHour is the hour the day's runs are made, where the business is:
	// early, so that each invoice is in its customer's inbox before anybody
	// there looks, and before the reminders and autopay that follow it.
	RunHour = 6
	// RunEvery is how often the worker looks for runs to make: a day's go
	// at the run hour, give or take this, and a run made by hand between.
	RunEvery = time.Minute
	// RunDaily is how often the runs are made, as Settings › Server lists
	// the worker and says when it is late.
	RunDaily = 24 * time.Hour
	// runBatch is how many subscriptions a pass reads at a time; a pass
	// reads again until none is left, so that a server down for days
	// catches every run up.
	runBatch = 50
)

// Pass is what a pass of the runs made: invoices, and of them how many were
// to be sent as they were made, the rest kept as drafts.
type Pass struct {
	Made, Sent int
}

// Run makes the runs as they fall due, until ctx ends: each day from the run
// hour, every subscription whose next run is that day or before it, and
// before the run hour only those before it, a day the server was down. Each
// pass is recorded for Settings › Server when it made invoices, and once a
// day at the run hour whatever it made, so that the worker's last run says
// the morning's went.
func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(RunEvery)
	defer tick.Stop()
	for {
		s.look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// look makes the runs that are due now, and records the pass.
func (s *Service) look(ctx context.Context) {
	now := s.now().In(s.zone())
	through := now.Format(time.DateOnly)
	if now.Hour() < RunHour {
		through = now.AddDate(0, 0, -1).Format(time.DateOnly)
	}
	pass, err := s.RunDue(ctx, through)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		s.log.Error("could not make a subscription's run; trying again in a minute", "error", err)
		if s.runs != nil {
			s.runs.Failed(ctx, jobs.Subscriptions, err)
		}
		return
	}
	if s.runs == nil {
		return
	}
	if pass.Made > 0 || (now.Hour() >= RunHour && !s.ranSince(ctx, runHour(now))) {
		s.runs.Counted(ctx, jobs.Subscriptions, pass.Made)
	}
}

// runHour is the run hour on now's day, where now is.
func runHour(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), RunHour, 0, 0, 0, now.Location())
}

// ranSince reports whether the worker's last pass was recorded at since or
// after, by any server. Not knowing is taken as not.
func (s *Service) ranSince(ctx context.Context, since time.Time) bool {
	last, ok, err := s.runs.Last(ctx, jobs.Subscriptions)
	return err == nil && ok && !last.LastRunAt.Before(since)
}

// RunDue makes the run of every subscription due on or before the day
// through (2006-01-02), as many of each as fell due, and sends the invoices
// of those that send themselves, as the scheduled sends do. The runs are made
// a day at a time, the earliest first, so that a server that was down makes,
// and numbers, the invoices it catches up in the order of the days they are
// for. A subscription whose customer was archived, or now pays in another
// currency, waits: its page says why, and it runs once that is put right. A
// run that meets trouble is left for the next pass, so that one that cannot
// be made stops no other; the pass keeps and sends what it made, and reports
// the first trouble it met.
func (s *Service) RunDue(ctx context.Context, through string) (Pass, error) {
	var pass Pass
	// troubled are the subscriptions whose run met trouble in this pass,
	// which it leaves, and trouble is what the first met. A pause that ends
	// by through is over first, so that its run on that day, or after it and
	// missed, is made with the rest.
	var troubled []uint64
	trouble := s.resumeDue(ctx, through)
	// A cancelled one whose last day is past ends first, as the morning's
	// runs are made: it has no run of its own to make.
	if err := s.endCancelled(ctx, through); err != nil && trouble == nil {
		trouble = err
	}
	for {
		q := s.db.WithContext(ctx).Model(&models.Subscription{}).
			Joins("JOIN customers ON customers.id = subscriptions.customer_id").
			Where("subscriptions.status IN ? AND subscriptions.next_run_on <= ?",
				[]string{models.SubscriptionScheduled, models.SubscriptionActive}, through).
			Where("customers.archived_at IS NULL AND customers.currency = subscriptions.currency")
		if len(troubled) > 0 {
			q = q.Where("subscriptions.id NOT IN ?", troubled)
		}
		var due []models.Subscription
		if err := q.Select("subscriptions.id", "subscriptions.next_run_on").
			Order("subscriptions.next_run_on").Order("subscriptions.id").Limit(runBatch).
			Find(&due).Error; err != nil {
			if trouble == nil {
				trouble = fmt.Errorf("find the subscriptions due to run: %w", err)
			}
			break
		}
		// went is whether this round made a run or met trouble; one that did
		// neither leaves nothing that would go differently if read again.
		went := false
		for _, sub := range due {
			// A later day's runs wait for every run of this one.
			if *sub.NextRunOn != *due[0].NextRunOn {
				break
			}
			sent, made, err := s.run(ctx, sub.ID, through)
			switch {
			case err != nil:
				s.log.Error("could not run a subscription", "subscription", sub.ID, "error", err)
				troubled = append(troubled, sub.ID)
				if trouble == nil {
					trouble = fmt.Errorf("run subscription %d: %w", sub.ID, err)
				}
				went = true
			case made:
				went = true
				pass.Made++
				if sent {
					pass.Sent++
				}
			}
		}
		if !went {
			break
		}
	}
	s.ran(ctx, pass, through)
	if pass.Sent > 0 {
		// Sent now rather than at the scheduled sends' next look, so that
		// the morning's invoices go out together; what cannot be sent is
		// kept with why, as for any scheduled send.
		if _, err := s.invoices.SendDue(ctx); err != nil {
			return pass, errors.Join(trouble, err)
		}
	}
	return pass, trouble
}

// ran records a pass that made invoices, as BillCycle, for Activity's run
// log: how many it made, sent and kept as drafts, and the day it ran
// through, whose month the entry names.
func (s *Service) ran(ctx context.Context, pass Pass, through string) {
	if pass.Made == 0 {
		return
	}
	s.log.Info("subscriptions ran", "invoices", pass.Made, "sent", pass.Sent)
	if err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: audit.System, Action: ActionRan,
			Details: map[string]any{
				"invoices": pass.Made, "sent": pass.Sent, "drafts": pass.Made - pass.Sent, "on": through,
			},
		})
	}); err != nil {
		s.log.Error("could not log the subscriptions' run", "error", err)
	}
}

// run makes the next run of the subscription with id when it is still due on
// or before through, in one transaction with the subscription locked, so
// that two servers at once make it once: its invoice, and its schedule moved
// on to the run after, or ended after its last. It reports whether it made
// one, and whether that one is to be sent.
func (s *Service) run(ctx context.Context, id uint64, through string) (sent, made bool, err error) {
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sent, made = false, false
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if !runs(sub.Status) || sub.NextRunOn == nil || *sub.NextRunOn > through {
			return nil
		}
		c, err := billed(ctx, tx, sub)
		if err != nil {
			return err
		}
		if c.ArchivedAt != nil || c.Currency != sub.Currency {
			return nil
		}
		if made, err = s.makeRun(ctx, tx, sub, c); err != nil {
			return err
		}
		sent = made && sub.SendItself
		return nil
	})
	return sent, made, err
}

// billed is the customer sub bills.
func billed(ctx context.Context, tx *gorm.DB, sub *models.Subscription) (models.Customer, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, sub.CustomerID).Error; err != nil {
		return models.Customer{}, fmt.Errorf("find the subscription's customer: %w", err)
	}
	return c, nil
}

// makeRun makes sub's next run through tx, for c, whom it bills: its invoice,
// billing the run's month with the lines that run bills (BilledAt), each line
// billed once then taken off; and its schedule moved on to the run after, or
// ended after its last, which its trail records as BillCycle's doing. It
// reports whether it made an invoice: a run on a day before every line
// starts has nothing to bill, and is moved on past as a skipped run is.
func (s *Service) makeRun(ctx context.Context, tx *gorm.DB, sub *models.Subscription, c models.Customer,
) (bool, error) {
	lines, err := linesOf(ctx, tx, sub.ID)
	if err != nil {
		return false, err
	}
	due := BilledAt(lines, *sub.NextRunOn, "")
	if len(due) > 0 {
		on := day(*sub.NextRunOn)
		run := invoices.Run{
			Subscription: sub.ID, Name: sub.Name, On: *sub.NextRunOn, Month: monthIn(on, c.Language),
			TermsDays: sub.TermsDays, Lines: filled(due, on, c.Language), Note: sub.Note, Send: sub.SendItself,
		}
		if run.Quote, run.QuoteNumber, err = onceFor(ctx, tx, due); err != nil {
			return false, err
		}
		if run.Quote != 0 {
			run.Part = models.QuotePartOneTime
		}
		if _, err := s.invoices.MakeRun(ctx, tx, c, run); err != nil {
			return false, err
		}
		sub.Runs++
		if err := takeOff(ctx, tx, due); err != nil {
			return false, err
		}
	}
	scheduled := sub.Status == models.SubscriptionScheduled
	ended := moveOn(sub)
	// One yet to bill anything is still to start, from its next run.
	if scheduled && len(due) == 0 && !ended {
		sub.Status, sub.StartsOn = models.SubscriptionScheduled, *sub.NextRunOn
	}
	if err := tx.WithContext(ctx).Select("status", "starts_on", "next_run_on", "runs").Updates(sub).Error; err != nil {
		return false, fmt.Errorf("move the subscription on: %w", err)
	}
	now := s.now()
	// Its first invoice starts it, on the day of the run, which is the day it
	// starts: from then it adds its monthly share, even when that run was
	// its last, which ends it as soon.
	started := len(due) > 0 || !scheduled
	if scheduled && started {
		if err := mark(ctx, tx, sub.Change(models.RecurringStarted, sub.StartsOn, 0, sub.Monthly, nil, now)); err != nil {
			return false, err
		}
	}
	if !ended {
		return len(due) > 0, nil
	}
	if err := s.ended(ctx, tx, sub, started, sub.Monthly, now); err != nil {
		return false, err
	}
	return len(due) > 0, audit.Record(ctx, tx, now, audit.Event{
		Actor: audit.System, Action: ActionEnded, Details: map[string]any{"name": sub.Name, "runs": sub.Runs},
		About: audit.Subscription(sub.ID, c.ID),
	})
}

// onceFor is the quote whose one-time part, billed with the subscription,
// a run billing due bills, by its id and number: the run's invoice is kept
// as that part's invoice, which the quote's page lists. It is 0 for a run
// billing none, and for a quote whose part has an invoice already, which
// only one made by hand could be. A run billing the parts of two quotes,
// both added while it waited, is kept as the first's.
func onceFor(ctx context.Context, tx *gorm.DB, due []models.SubscriptionLine) (uint64, string, error) {
	for _, l := range due {
		if !l.Once || l.QuoteID == nil {
			continue
		}
		var q models.Quote
		if err := tx.WithContext(ctx).Select("id", "number").Take(&q, *l.QuoteID).Error; err != nil {
			return 0, "", fmt.Errorf("find the quote the run bills: %w", err)
		}
		var n int64
		if err := tx.WithContext(ctx).Model(&models.Invoice{}).
			Where("quote_id = ? AND quote_part = ?", q.ID, models.QuotePartOneTime).Count(&n).Error; err != nil {
			return 0, "", fmt.Errorf("find the quote's invoice: %w", err)
		}
		if n > 0 {
			return 0, "", nil
		}
		return q.ID, q.Number, nil
	}
	return 0, "", nil
}

// takeOff takes off, through tx, the lines of billed, those a run has just
// billed, that are billed once: the invoice keeps them from now on.
func takeOff(ctx context.Context, tx *gorm.DB, billed []models.SubscriptionLine) error {
	var ids []uint64
	for _, l := range billed {
		if l.Once {
			ids = append(ids, l.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := tx.WithContext(ctx).Where("id IN ?", ids).Delete(&models.SubscriptionLine{}).Error; err != nil {
		return fmt.Errorf("take off the lines the run billed once: %w", err)
	}
	return nil
}

// runs reports whether a subscription with status runs when its day comes.
func runs(status string) bool {
	return status == models.SubscriptionScheduled || status == models.SubscriptionActive
}

// moveOn moves sub, which has just run, on to its next run, or ends it when
// its end leaves it none, and reports whether it ended.
func moveOn(sub *models.Subscription) bool {
	every := EveryOf(*sub)
	next := every.Runs(every.After(day(*sub.NextRunOn)), endOf(*sub, sub.Runs), 1)
	if len(next) == 0 {
		sub.Status, sub.NextRunOn = models.SubscriptionEnded, nil
		return true
	}
	d := next[0].Format(time.DateOnly)
	sub.Status, sub.NextRunOn = models.SubscriptionActive, &d
	return false
}

// filled are lines as the run on day bills them: each line's words with
// {month} and {year} filled in, as the customer reads them.
func filled(lines []models.SubscriptionLine, on time.Time, language string) []models.InvoiceLine {
	words := strings.NewReplacer("{month}", monthIn(on, language), "{year}", strconv.Itoa(on.Year()))
	out := make([]models.InvoiceLine, 0, len(lines))
	for i, l := range lines {
		// Numbered afresh, as a line that starts later, left out, leaves a
		// gap in the subscription's numbers.
		out = append(out, models.InvoiceLine{
			LineNo: i + 1, Kind: l.Kind, ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			Description: within(words.Replace(l.Description), maxDescription),
			Details:     within(words.Replace(l.Details), maxDetails),
			Taxable:     l.Taxable, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount, Amount: l.Amount,
		})
	}
	return out
}

// The most bytes a line's words may come to, as an invoice keeps them
// (services/invoices): a month's name can run longer than the "{month}" typed
// in its place.
const (
	maxDescription = 255
	maxDetails     = 2000
)

// within is text cut to at most limit bytes, at the start of a character.
func within(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

// monthIn is day's month as a customer who reads language reads it. English
// is the only language invoices are written in yet, so it is English's.
func monthIn(day time.Time, _ string) string {
	return day.Month().String()
}
