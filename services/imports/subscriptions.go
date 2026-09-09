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

package imports

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// The most a subscription's schedule and end may say, as its editor allows
// them (subscriptions' input): runs at most so many units apart, and an end
// after so many invoices.
const (
	maxEvery = 99
	maxEnds  = 999
)

// subscription is a subscription of the file, checked, as it will be
// written: the row, its customer, its lines, with the product and the quote
// each names by the file's id, the quote whose approval made it, and its
// history behind monthly recurring, all as it stands on the day of the
// import.
type subscription struct {
	file     *importfile.Subscription
	customer *customer
	row      models.Subscription
	lines    []models.SubscriptionLine
	products []string
	quotes   []*quote
	quote    *quote
	changes  []models.SubscriptionChange
}

// checkSubscriptions works out each subscription as it will be written,
// its lines as the file gives them, and notes what stops the import: a
// schedule or an end that does not fit, a status its days disagree with,
// lines that do not come to its amount, a currency other than its
// customer's, a quote that could not have started or grown it.
//
// Then it works out where each stands on the day of the import, as the
// morning's pass would leave it had BillCycle run it all along, with none
// of the runs that passed made: those were the system's it came from to
// make (settle). Each comes across with charging off, as autopay is off for
// every customer imported, and the dry run says so.
func (w *work) checkSubscriptions() {
	joined := map[*quote]*subscription{}
	for i := range w.file.Subscriptions {
		f := &w.file.Subscriptions[i]
		ok := true
		bad := func(format string, args ...any) {
			ok = false
			w.problem("subscriptions", f.At, f.ID, format, args...)
		}
		c := w.customerByID[f.Customer]
		s := &subscription{file: f, customer: c, row: models.Subscription{
			Name: oneLine(f.Name), Status: f.Status, Currency: f.Currency, EveryCount: f.EveryCount,
			EveryUnit: f.EveryUnit, OnDay: f.OnDay, StartsOn: f.StartsOn, NextRunOn: dayOrNil(f.NextRunOn),
			EndsOn: dayOrNil(f.EndsOn), TermsDays: f.TermsDays, SendItself: f.SendItself,
			Note: strings.TrimSpace(f.Note), Runs: f.Runs, PausedUntil: dayOrNil(f.PausedUntil),
			CancelledAt: instantOrNil(f.CancelledAt), CancelledBy: oneLine(f.CancelledBy),
			CancelReason: strings.TrimSpace(f.CancelReason), CancelEndsOn: dayOrNil(f.CancelEndsOn),
			CreatedBy: w.user(f.CreatedBy).name, CreatedAt: instant(f.CreatedAt, w.now), UpdatedAt: w.now,
		}}
		if f.EndsAfter != 0 {
			n := f.EndsAfter
			s.row.EndsAfter = &n
		}
		if f.PausedBy != "" || f.Status == models.SubscriptionPaused {
			s.row.PausedBy = w.user(f.PausedBy).name
		}
		if f.Currency != c.row.Currency {
			bad("currency is %s, and %s is billed in %s.", f.Currency, c.row.Name, c.row.Currency)
		}
		w.checkSchedule(s, bad)
		w.checkSubscriptionLines(s, bad)
		w.checkRunning(s, bad)
		w.checkStarted(s, joined, bad)
		if ok {
			w.settle(s)
		}
		w.subscriptionByID[f.ID] = s
		w.subscriptions = append(w.subscriptions, s)
	}
	w.joined = joined
	if len(w.subscriptions) == 0 {
		return
	}
	x := w.warn(WarnSubscriptions)
	x.Count, x.Values = len(w.subscriptions), map[string]string{}
	for _, s := range w.subscriptions {
		every := scheduleOf(s.row)
		n, _ := strconv.Atoi(x.Values[every])
		x.Values[every] = strconv.Itoa(n + 1)
	}
	x.Values["moved"] = strconv.Itoa(len(x.Examples) + x.More)
	// Autopay is off for every customer imported, which says so already:
	// charging comes across off with it.
	if w.has(WarnAutopayOff) {
		w.warn(WarnAutopayOff).Values = map[string]string{"subscriptions": strconv.Itoa(len(w.subscriptions))}
	}
}

// checkSchedule notes a schedule or an end that does not fit: every 1 to 99
// days, weeks, months or years, those in months or years on a day of the
// month; terms of a year at most; and an end on a day, or after so many
// invoices, or neither, that is not before its start.
func (w *work) checkSchedule(s *subscription, bad func(string, ...any)) {
	f := s.file
	if f.EveryCount < 1 || f.EveryCount > maxEvery {
		bad("every_count is %d: a subscription runs every 1 to %d %s.", f.EveryCount, maxEvery, f.EveryUnit)
	}
	switch monthly := f.EveryUnit == models.EveryMonths || f.EveryUnit == models.EveryYears; {
	case monthly && f.OnDay == 0:
		bad("on_day is missing: a schedule in months or years runs on a day of the month.")
	case monthly && (f.OnDay < 1 || f.OnDay > 31):
		bad("on_day is %d: a day of the month is 1 to 31.", f.OnDay)
	case !monthly && f.OnDay != 0:
		bad("on_day is given, and only a schedule in months or years runs on a day of the month.")
	}
	if f.TermsDays < 0 || f.TermsDays > maxTermsDays {
		bad("terms_days is %d, and terms are from 0 days to %d.", f.TermsDays, maxTermsDays)
	}
	if f.EndsOn != "" && f.EndsAfter != 0 {
		bad("ends_on and ends_after are both given: a subscription ends on a day or after so many invoices, or " +
			"neither.")
	}
	if f.EndsAfter < 0 || f.EndsAfter > maxEnds {
		bad("ends_after is %d: a subscription ends after 1 to %d invoices.", f.EndsAfter, maxEnds)
	}
	if f.EndsOn != "" && f.EndsOn < f.StartsOn {
		bad("ends_on is before starts_on: a subscription cannot end before it starts.")
	}
	if f.Runs < 0 {
		bad("runs is below 0.")
	}
}

// checkSubscriptionLines reads a subscription's lines as written, as an
// invoice's are, noting what is out of what the editor allows, and holds
// those billed at each run to its amount, before tax, which each invoice
// adds as the customer's rates are on the day it is made. A line billed
// once, by the first run that bills it, counts in none.
func (w *work) checkSubscriptionLines(s *subscription, bad func(string, ...any)) {
	f, r := s.file, &s.row
	m := &amounts{w: w, bad: bad, currency: f.Currency, read: true}
	ls := make([]importfile.Line, len(f.Lines))
	for j, l := range f.Lines {
		ls[j] = l.Line
	}
	lines, products := w.linesOf(f.ID, "a subscription", maxLines, ls, m)
	var each int64
	for j, l := range lines {
		s.lines = append(s.lines, models.SubscriptionLine{
			LineNo: l.LineNo, Kind: l.Kind, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Amount: l.Amount, Once: f.Lines[j].Once,
			StartsOn: dayOrNil(f.Lines[j].StartsOn),
		})
		if !f.Lines[j].Once {
			each += l.Amount
		}
	}
	s.products = products
	r.Amount = m.sum("amount", f.Amount)
	if !m.read {
		return
	}
	money := func(n int64) importfile.Money { return importfile.MoneyOf(n, f.Currency) }
	switch {
	case r.Amount < 0:
		bad("amount is below 0: what a run bills never is.")
	case each != r.Amount:
		bad("its lines billed at each run come to %s, not its amount of %s.", money(each), money(r.Amount))
	}
}

// checkRunning notes a status the subscription's days disagree with: one
// scheduled has made no run, its next its first; one that started has a
// next run after its start, or none once its customer cancelled it; one
// paused says from when and until when; one ended says when, and has no
// next run; and none runs past its end. A cancellation says when, by
// whom and the last day it runs to, and is of one that ran.
func (w *work) checkRunning(s *subscription, bad func(string, ...any)) {
	f := s.file
	cancelled := f.CancelledAt != "" || f.CancelledBy != "" || f.CancelEndsOn != "" || f.CancelReason != ""
	if cancelled && (f.CancelledAt == "" || s.row.CancelledBy == "" || f.CancelEndsOn == "") {
		bad("cancelled_at, cancelled_by and cancel_ends_on are given together: a subscription its customer " +
			"cancelled says when, who cancelled it, and the last day it runs to.")
	}
	ended := f.Status == models.SubscriptionEnded
	switch {
	case ended && f.NextRunOn != "":
		bad("next_run_on is given, and an ended subscription has no next run.")
	case cancelled && !ended && f.NextRunOn != "":
		bad("next_run_on is given, and a cancelled subscription has no next run: it runs to cancel_ends_on.")
	case !cancelled && !ended && f.NextRunOn == "":
		bad("next_run_on is missing: a subscription that has not ended has its next run.")
	}
	switch f.Status {
	case models.SubscriptionScheduled:
		if f.NextRunOn != "" && f.NextRunOn != f.StartsOn {
			bad("next_run_on is not starts_on: a scheduled subscription's next run is its first.")
		}
		if f.Runs > 0 {
			bad("runs is %d, and a scheduled subscription has made no invoice yet.", f.Runs)
		}
	case models.SubscriptionActive, models.SubscriptionPaused:
		if f.NextRunOn != "" && f.NextRunOn <= f.StartsOn {
			bad("next_run_on is not after starts_on, and a subscription that started runs on from its first run.")
		}
	}
	w.checkPaused(s, bad)
	// What happened to it happened by the day of the import, which its
	// history adds up to: a day after it has not come yet.
	switch {
	case f.Status != models.SubscriptionScheduled && !ended && f.StartsOn > w.today:
		bad("starts_on is after the day of the import, and a subscription that started did so by then.")
	case f.PausedOn > w.today:
		bad("paused_on is after the day of the import: a pause began on a day that has come.")
	case f.EndedOn > w.today:
		bad("ended_on is after the day of the import: an ended subscription ended on a day that has come.")
	}
	if ended && f.EndedOn == "" {
		bad("ended_on is missing: an ended subscription says the day it ended.")
	}
	if !ended && f.EndedOn != "" {
		bad("ended_on is given, and only an ended subscription has one.")
	}
	if cancelled && f.CancelledAt != "" {
		day := w.dayOf(f.CancelledAt)
		switch {
		case f.Status != models.SubscriptionActive && !ended:
			bad("cancelled_at is given, and only a subscription that ran is cancelled: one active, or one ended.")
		case day < f.StartsOn:
			bad("cancelled_at is before starts_on: a subscription is cancelled once it has started.")
		case ended && f.EndedOn != "" && f.EndedOn < day:
			bad("ended_on is before cancelled_at: a cancelled subscription ends once it is cancelled, or later.")
		}
	}
	if ended {
		return
	}
	if f.EndsOn != "" && f.NextRunOn > f.EndsOn {
		bad("next_run_on is after ends_on: a subscription makes no run after the day it ends.")
	}
	if f.EndsAfter > 0 && f.Runs >= f.EndsAfter {
		bad("runs is %d, and it ends after %d invoices: it has made the last of them, so it has ended.", f.Runs,
			f.EndsAfter)
	}
}

// checkPaused notes a pause that does not fit: one paused says the day it
// was paused, once it had started, and the later day it runs again from,
// and no other has a pause.
func (w *work) checkPaused(s *subscription, bad func(string, ...any)) {
	f := s.file
	if f.Status != models.SubscriptionPaused {
		for _, given := range []struct{ field, value string }{
			{"paused_on", f.PausedOn}, {"paused_until", f.PausedUntil}, {"paused_by", f.PausedBy},
		} {
			if given.value != "" {
				bad("%s is given, and only a paused subscription has one.", given.field)
			}
		}
		return
	}
	switch {
	case f.PausedOn == "":
		bad("paused_on is missing: a paused subscription says the day it was paused.")
	case f.PausedOn < f.StartsOn:
		bad("paused_on is before starts_on: a subscription is paused once it has started.")
	}
	switch {
	case f.PausedUntil == "":
		bad("paused_until is missing: a paused subscription says the day it runs again from.")
	case f.PausedOn != "" && f.PausedUntil <= f.PausedOn:
		bad("paused_until is not after paused_on: a pause lasts until a later day.")
	}
}

// checkStarted notes a quote the subscription names that could not have
// started it, or added the lines that name it: each is its customer's,
// approved, and bills something every month, which one starts as a
// subscription of its own (monthly_as own) and another adds to one the
// customer has (add); and each quote's approval started or grew one
// subscription, which the quote names once it is written (Quote's
// SubscriptionID).
func (w *work) checkStarted(s *subscription, joined map[*quote]*subscription, bad func(string, ...any)) {
	f := s.file
	join := func(at string, q *quote) {
		switch {
		case q.customer != s.customer:
			bad("%s is %s, a quote to %s: a subscription bills its own customer's quotes.", at, q.row.Number,
				q.customer.row.Name)
		case q.row.Status != models.QuoteApproved:
			bad("%s is %s, which is %s: only an approved quote starts or grows a subscription.", at, q.row.Number,
				q.row.Status)
		case !q.monthly():
			bad("%s is %s, which bills nothing every month: a quote starts or grows a subscription with what it "+
				"bills every month.", at, q.row.Number)
		case joined[q] != nil && joined[q] != s:
			bad("%s is %s, which %s names already: a quote's approval starts or grows one subscription.", at,
				q.row.Number, joined[q].file.ID)
		default:
			joined[q] = s
		}
	}
	if f.Quote != "" {
		s.quote = w.quoteByID[f.Quote]
		join("quote", s.quote)
		if s.quote.row.MonthlyAs != models.QuoteMonthlyOwn {
			bad("quote is %s, which adds what it bills every month to a subscription the customer has: one a quote "+
				"started is its own (monthly_as own).", s.quote.row.Number)
		}
	}
	for j, l := range f.Lines {
		var q *quote
		if l.Quote != "" {
			q = w.quoteByID[l.Quote]
		}
		s.quotes = append(s.quotes, q)
		if q != nil && l.Once {
			w.billing[q] = s
		}
		if q == nil || q == s.quote {
			continue
		}
		at := "lines[" + strconv.Itoa(j+1) + "].quote"
		join(at, q)
		if q.row.MonthlyAs != models.QuoteMonthlyAdd {
			bad("%s is %s, which starts a subscription of its own: a quote's lines join one it did not start when "+
				"it adds to one (monthly_as add).", at, q.row.Number)
		}
	}
}

// settle works out where a subscription stands on the day of the import,
// as the morning's pass would leave it had BillCycle run it all along, with
// none of the runs that passed made, and the history behind monthly
// recurring that brought it there, as the code that runs, pauses, cancels
// and ends one writes it (models.SubscriptionChange), at its monthly share
// as it is now.
//
// A next run on the day of the import or before it moves to the first run
// after it, along the schedule, and the dry run lists the move: the system
// it came from had that day to make it, and a run made as the import ends
// could bill the customer twice. A pause that ended by the day of the import
// is over, from its last day, and a cancellation whose last day passed has
// ended, the day after it; an end passed on the way ends it, and the dry run
// lists that too. So the morning after the import makes no run, resumes no
// pause and ends no cancellation that it should have made before.
func (w *work) settle(s *subscription) {
	r := &s.row
	every := subscriptions.EveryOf(*r)
	r.Monthly = every.Monthly(r.Amount)
	share := r.Monthly
	note := func(kind, on string, before, after int64, ends *string) {
		s.changes = append(s.changes, r.Change(kind, on, before, after, ends, w.now))
	}
	// endAt ends it as the import found it, on the day on, having added
	// before until then, and lists it with the last day it could run on.
	// One that never started added nothing, and its end is no change.
	endAt := func(on, last string, before int64, started bool) {
		r.Status, r.NextRunOn, r.PausedUntil, r.PausedBy = models.SubscriptionEnded, nil, nil, ""
		if started {
			note(models.RecurringEnded, on, before, 0, nil)
		}
		w.warn(WarnSubscriptionsEnded).example(map[string]string{
			"customer": s.customer.row.Name, "name": r.Name, "last": last,
		})
	}
	f := s.file
	switch r.Status {
	case models.SubscriptionScheduled:
		// Yet to start, it adds nothing until its first run makes an
		// invoice, which writes its start.
		w.moveOn(s, every, func(last string) { endAt("", last, 0, false) })
		return
	case models.SubscriptionEnded:
		if f.StartsOn < f.EndedOn || f.Runs > 0 {
			note(models.RecurringStarted, f.StartsOn, 0, share, nil)
			if r.CancelledAt != nil {
				note(models.RecurringCancelled, w.dayOf(f.CancelledAt), share, share, r.CancelEndsOn)
			}
			note(models.RecurringEnded, f.EndedOn, share, 0, nil)
		}
		return
	}
	note(models.RecurringStarted, f.StartsOn, 0, share, nil)
	switch {
	case r.Status == models.SubscriptionPaused:
		note(models.RecurringPaused, f.PausedOn, share, 0, r.PausedUntil)
		if f.PausedUntil > w.today {
			return
		}
		// Its pause is over, from its last day: it runs again from its first
		// run on or after it, counted on from the run it was to make next,
		// as the morning's pass resumes one.
		next := runFrom(every, day(f.NextRunOn), day(f.PausedUntil)).Format(time.DateOnly)
		r.PausedUntil, r.PausedBy = nil, ""
		if r.EndsOn != nil && next > *r.EndsOn {
			endAt(f.PausedUntil, *r.EndsOn, 0, true)
			return
		}
		r.Status, r.NextRunOn = models.SubscriptionActive, &next
		note(models.RecurringResumed, f.PausedUntil, 0, share, nil)
	case r.CancelledAt != nil:
		note(models.RecurringCancelled, w.dayOf(f.CancelledAt), share, share, r.CancelEndsOn)
		if f.CancelEndsOn < w.today {
			endAt(dayAfter(f.CancelEndsOn), f.CancelEndsOn, share, true)
		}
		return
	}
	w.moveOn(s, every, func(last string) { endAt(min(dayAfter(last), w.today), last, share, true) })
}

// moveOn moves the next run of s, which runs, to the first run after the
// day of the import when it is on that day or before it, along every, and
// keeps the move for the dry run to list; or calls ended with the last day
// it could run on, when its end comes first. A subscription yet to start
// starts from its first run then.
func (w *work) moveOn(s *subscription, every subscriptions.Every, ended func(last string)) {
	r := &s.row
	from := *r.NextRunOn
	if from > w.today {
		return
	}
	next := runFrom(every, day(from), day(w.today).AddDate(0, 0, 1)).Format(time.DateOnly)
	if r.EndsOn != nil && next > *r.EndsOn {
		ended(*r.EndsOn)
		return
	}
	r.NextRunOn = &next
	if r.Status == models.SubscriptionScheduled {
		r.StartsOn = next
	}
	x := w.warn(WarnSubscriptions)
	if len(x.Examples) < maxExamples {
		x.Examples = append(x.Examples, map[string]string{"customer": s.customer.row.Name, "from": from, "to": next})
		return
	}
	x.More++
}

// runFrom is the first run of every on or after the day from, counted on
// from the run on next. Days and weeks are counted on in one step, as a
// schedule in days that started long ago has a great many runs between.
func runFrom(every subscriptions.Every, next, from time.Time) time.Time {
	if !next.Before(from) {
		return next
	}
	switch every.Unit {
	case models.EveryDays, models.EveryWeeks:
		step := every.Count
		if every.Unit == models.EveryWeeks {
			step *= 7
		}
		// Both are midnights in UTC, a whole number of days apart.
		days := int(from.Sub(next).Hours() / 24)
		return next.AddDate(0, 0, (days+step-1)/step*step)
	}
	for next.Before(from) {
		next = every.After(next)
	}
	return next
}

// scheduleOf is how often sub runs, as the dry run counts them: monthly,
// quarterly, yearly, weekly, or on a schedule of its own.
func scheduleOf(sub models.Subscription) string {
	switch {
	case sub.EveryUnit == models.EveryMonths && sub.EveryCount == 1:
		return "monthly"
	case sub.EveryUnit == models.EveryMonths && sub.EveryCount == 3:
		return "quarterly"
	case sub.EveryUnit == models.EveryYears && sub.EveryCount == 1,
		sub.EveryUnit == models.EveryMonths && sub.EveryCount == 12:
		return "yearly"
	case sub.EveryUnit == models.EveryWeeks && sub.EveryCount == 1:
		return "weekly"
	}
	return "other"
}

// writeSubscriptions writes the subscriptions through tx: each one at a
// time, so that it is certain of its ID on every engine, then their lines
// and their history together, read back by their subscriptions; and names
// on each quote the subscription its approval started or grew.
func (w *work) writeSubscriptions(ctx context.Context, tx *gorm.DB) error {
	var lines []models.SubscriptionLine
	var changes []models.SubscriptionChange
	for _, s := range w.subscriptions {
		s.row.CustomerID = s.customer.row.ID
		if s.quote != nil {
			id := s.quote.row.ID
			s.row.QuoteID = &id
		}
		if err := tx.WithContext(ctx).Create(&s.row).Error; err != nil {
			return fmt.Errorf("write subscription %s: %w", s.file.ID, err)
		}
		w.setID("subscriptions", s.file.ID, s.row.ID)
		w.noteRow("subscriptions", s.row.ID, s.file.ID)
		for j, l := range s.lines {
			l.SubscriptionID = s.row.ID
			if product := s.products[j]; product != "" {
				id := w.ids["products"][product]
				l.ProductID = &id
			}
			if q := s.quotes[j]; q != nil {
				id := q.row.ID
				l.QuoteID = &id
			}
			lines = append(lines, l)
		}
		for _, c := range s.changes {
			c.SubscriptionID, c.CustomerID = s.row.ID, s.row.CustomerID
			changes = append(changes, c)
		}
	}
	if err := writeChildren(ctx, tx, "the subscriptions' lines", lines); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "the subscriptions' history", changes); err != nil {
		return err
	}
	for _, t := range []string{"subscription_lines", "subscription_changes"} {
		if err := w.readBack(ctx, tx, t, "subscription_id", w.idsOf("subscriptions")); err != nil {
			return err
		}
	}
	for _, q := range w.quotes {
		s := w.joined[q]
		if s == nil {
			continue
		}
		q.row.SubscriptionID = &s.row.ID
		if err := tx.WithContext(ctx).Model(&models.Quote{}).Where("id = ?", q.row.ID).
			Update("subscription_id", s.row.ID).Error; err != nil {
			return fmt.Errorf("name the subscription quote %s started or grew: %w", q.file.ID, err)
		}
	}
	return nil
}

// dayOrNil is s, a day the reader has checked, or nil when s is empty.
func dayOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// day is s, a day the reader has checked, as midnight in UTC, as
// subscriptions count their runs.
func day(s string) time.Time {
	d, _ := time.Parse(time.DateOnly, s)
	return d
}

// dayAfter is the day after s, a day the reader has checked.
func dayAfter(s string) string { return day(s).AddDate(0, 0, 1).Format(time.DateOnly) }

// dayOf is the day it was at s, an instant the reader has checked, where
// the business is.
func (w *work) dayOf(s string) string { return instant(s, w.now).In(zoneOf(w.v)).Format(time.DateOnly) }
