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
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/portal"
)

// One is a subscription as it is kept: the subscription, its lines in order,
// who it bills, where their autopay stands now, on, paused or off
// (models.Customer.AutopayStatus), the slugs of the products its lines were
// filled in from, by their IDs, and how autopay pays its invoices, nil while
// they are emailed to pay.
type One struct {
	Subscription models.Subscription
	Lines        []models.SubscriptionLine
	Customer     models.Customer
	Autopay      string
	Products     map[uint64]string
	Charges      *Charges
}

// Run is a run to come: its day, and the day the invoice it makes is due.
type Run struct {
	On, DueOn string
}

// Next are sub's next n runs, from its next run, or for one paused from its
// first run on or after the day it runs again from, stopping at its end;
// none once it has no next run, or while it is paused with no such day, as
// autopay pauses it after its last try at an invoice, until it is resumed.
func Next(sub models.Subscription, n int) []Run {
	if sub.NextRunOn == nil || pausedForGood(sub) {
		return []Run{}
	}
	from := *sub.NextRunOn
	if sub.Status == models.SubscriptionPaused && sub.PausedUntil != nil {
		from = *sub.PausedUntil
	}
	out := []Run{}
	for _, d := range runsFrom(sub, from, n) {
		out = append(out, Run{On: d.Format(time.DateOnly), DueOn: d.AddDate(0, 0, sub.TermsDays).Format(time.DateOnly)})
	}
	return out
}

// NextOn is the day of sub's next run as the pages show it: for one paused,
// the run it resumes with, which its next run in the pause is not; nil once
// it runs no more.
func NextOn(sub models.Subscription) *string {
	if sub.Status != models.SubscriptionPaused {
		return sub.NextRunOn
	}
	if next := Next(sub, 1); len(next) > 0 {
		return &next[0].On
	}
	return nil
}

// pausedForGood reports whether sub is paused with no day it runs again
// from: autopay paused it after its last try at an invoice was declined, and
// it runs again only once it is resumed, by staff, or by itself once its
// customer chooses another card or bank account for autopay (resumeDue).
func pausedForGood(sub models.Subscription) bool {
	return sub.Status == models.SubscriptionPaused && sub.PausedUntil == nil
}

// billsFrom is the day of the run sub bills what it bills now from: its next
// run as the pages show it (NextOn), or for one autopay paused with no day
// to run again from, which the pages show none for, its first run on or
// after today, from which it runs again once resumed; nil once it runs no
// more. A change to what it bills is told from that day.
func (s *Service) billsFrom(sub models.Subscription) *string {
	if !pausedForGood(sub) || sub.NextRunOn == nil {
		return NextOn(sub)
	}
	if runs := runsFrom(sub, s.Today(), 1); len(runs) > 0 {
		on := runs[0].Format(time.DateOnly)
		return &on
	}
	return nil
}

// runsFrom are sub's next n runs on or after the day from, counted on from
// its next run, stopping at its end: the runs before from, in a pause, are
// none of them.
func runsFrom(sub models.Subscription, from string, n int) []time.Time {
	every := EveryOf(sub)
	next := day(*sub.NextRunOn)
	for next.Format(time.DateOnly) < from {
		next = every.After(next)
	}
	return every.Runs(next, endOf(sub, sub.Runs), n)
}

// Worked is a subscription as the editor has it, worked out without being
// saved: what each line comes to, what they come to before tax, which is
// what each invoice bills before its tax, and its next three runs.
type Worked struct {
	Lines  []int64
	Amount int64
	Next   []Run
}

// shown is how many runs to come the editor and a subscription's page show.
const shown = 3

// WorkOut works out a subscription as it is typed, without saving it. The
// runs to come are those of a subscription starting on the day typed, which
// for one that has run is its next, having made in.Made invoices.
func (s *Service) WorkOut(ctx context.Context, in Input) (Worked, error) {
	p, err := tidy(in)
	if err != nil {
		return Worked{}, err
	}
	checked, err := s.invoices.CheckLines(ctx, p.lines)
	if err != nil {
		return Worked{}, err
	}
	sub := p.sub
	sub.NextRunOn, sub.Runs = &sub.StartsOn, max(in.Made, 0)
	out := Worked{Amount: checked.Subtotal, Lines: make([]int64, 0, len(checked.Lines)), Next: Next(sub, shown)}
	for _, l := range checked.Lines {
		out.Lines = append(out.Lines, l.Amount)
	}
	return out, nil
}

// Make saves a new subscription for a customer on the lists, in their
// currency. It is scheduled until its first run, on the day it starts, which
// is today or later.
func (s *Service) Make(ctx context.Context, by audit.Actor, in Input) (*One, error) {
	p, checked, c, err := s.ready(ctx, in)
	if err != nil {
		return nil, err
	}
	if p.sub.StartsOn < s.Today() {
		return nil, invalid("starts_on", "A subscription starts today or later.")
	}
	now := s.now()
	sub := p.sub
	sub.CustomerID, sub.Status, sub.Currency = c.ID, models.SubscriptionScheduled, c.Currency
	sub.NextRunOn = &sub.StartsOn
	sub.Amount, sub.Monthly = checked.Subtotal, EveryOf(sub).Monthly(checked.Subtotal)
	sub.CreatedBy, sub.CreatedAt, sub.UpdatedAt = by.Name, now, now
	var out *One
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		made := sub
		if err := tx.WithContext(ctx).Create(&made).Error; err != nil {
			return fmt.Errorf("make the subscription: %w", err)
		}
		var err error
		if out, err = writeLines(ctx, tx, made, linesFor(made, checked), checked, c); err != nil {
			return err
		}
		if err := s.withCharges(ctx, tx, out); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionMade, Details: details(made), About: audit.Subscription(made.ID, c.ID),
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("subscription made", "subscription", out.Subscription.ID, "customer", c.Slug, "by", by.Name)
	return out, nil
}

// Change saves the editor over the subscription with id. Nothing is written
// when nothing changed. Until it has made an invoice, its customer and the
// day it starts can be changed too; after, they stay, and a change takes
// effect from its next run. When what each invoice bills changes, the
// customer is emailed the new amount, the old and the day it starts from,
// unless the change ends it or gives it another customer. An ended one is
// kept as it ended.
func (s *Service) Change(ctx context.Context, by audit.Actor, id uint64, in Input) (*One, error) {
	p, checked, c, err := s.ready(ctx, in)
	if err != nil {
		return nil, err
	}
	var out *One
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		// Locked, so that two saves at once each replace all of its lines in
		// turn, rather than leaving some of each.
		before, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Status == models.SubscriptionEnded {
			return apierr.Conflict("This subscription has ended, and is kept as it ended.")
		}
		if before.Cancelled() {
			return errCancelled(before)
		}
		kept, err := linesOf(ctx, tx, id)
		if err != nil {
			return err
		}
		// The editor has the lines billed at each run; those billed once,
		// with the run a quote's approval asked for, are kept as they are.
		beforeLines, once := Recurring(kept), onceOf(kept)
		sub := p.sub
		sub.ID, sub.Status, sub.CreatedBy, sub.CreatedAt, sub.UpdatedAt =
			before.ID, before.Status, before.CreatedBy, before.CreatedAt, before.UpdatedAt
		sub.CustomerID, sub.Currency, sub.Runs = c.ID, c.Currency, before.Runs
		// A pause is the page's to change, not the editor's: one paused stays
		// paused until its day.
		sub.PausedUntil, sub.PausedBy = before.PausedUntil, before.PausedBy
		if before.Status == models.SubscriptionScheduled {
			if sub.StartsOn != before.StartsOn && sub.StartsOn < s.Today() {
				return invalid("starts_on", "A subscription starts today or later.")
			}
			sub.NextRunOn = &sub.StartsOn
		} else {
			if c.ID != before.CustomerID {
				return invalid("customer", "It bills the same customer for good once it has made an invoice.")
			}
			sub.StartsOn, sub.NextRunOn = before.StartsOn, before.NextRunOn
		}
		// An end that leaves it no run to come ends it now: a day before its
		// next run (for one paused, the run it resumes with, and for one
		// autopay paused with no day to run again from, the run it would
		// resume with today), or no more invoices than it has made. One that
		// has not started always has its first, as tidy keeps its end after
		// its start.
		ended := len(Next(sub, 1)) == 0
		if pausedForGood(sub) {
			ended = s.billsFrom(sub) == nil
		}
		if ended {
			sub.Status, sub.NextRunOn, sub.PausedUntil, sub.PausedBy = models.SubscriptionEnded, nil, nil, ""
		}
		sub.Amount, sub.Monthly = checked.Subtotal, EveryOf(sub).Monthly(checked.Subtotal)
		lines := linesFor(sub, checked)
		keepMarks(lines, checked, p.kept, beforeLines)
		if same(*before, beforeLines, sub, lines) {
			if out, err = s.read(ctx, tx, before); err != nil {
				return err
			}
			return s.withCharges(ctx, tx, out)
		}
		now := s.now()
		sub.UpdatedAt = now
		if err := tx.WithContext(ctx).Save(&sub).Error; err != nil {
			return fmt.Errorf("save the subscription: %w", err)
		}
		if err := tx.WithContext(ctx).Where("subscription_id = ?", id).Delete(&models.SubscriptionLine{}).Error; err != nil {
			return fmt.Errorf("clear the subscription's lines: %w", err)
		}
		if out, err = writeLines(ctx, tx, sub, lines, checked, c); err != nil {
			return err
		}
		if err := keepOnce(ctx, tx, out, once); err != nil {
			return err
		}
		if err := s.withCharges(ctx, tx, out); err != nil {
			return err
		}
		ds := details(sub)
		if sub.Amount != before.Amount {
			ds["amount_before"] = before.Amount
		}
		// Staff turning Charge by itself on or off is kept with the change,
		// as it decides whether autopay charges the next invoice.
		if sub.ChargeItself != before.ChargeItself {
			ds["charge_itself"] = sub.ChargeItself
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionChanged, Details: ds, About: audit.Subscription(sub.ID, c.ID),
		}); err != nil {
			return err
		}
		if err := s.markChange(ctx, tx, *before, sub, now); err != nil {
			return err
		}
		if !ended {
			// A customer chosen anew, before its first run, never had the
			// old amount: there is nothing to tell them it changed from.
			if c.ID != before.CustomerID || sub.Amount == before.Amount && sub.Currency == before.Currency {
				return nil
			}
			return s.tellAmount(ctx, tx, *c, sub, *before)
		}
		// Running, it added its new share until the change ended it, which
		// markChange wrote; paused, it added nothing.
		var share int64
		if before.Status == models.SubscriptionActive {
			share = sub.Monthly
		}
		if err := s.ended(ctx, tx, &sub, before.Status != models.SubscriptionScheduled, share, now); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionEnded, Details: map[string]any{"name": sub.Name, "runs": sub.Runs},
			About: audit.Subscription(sub.ID, c.ID),
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Get is the subscription with id.
func (s *Service) Get(ctx context.Context, id uint64) (*One, error) {
	var sub models.Subscription
	if err := s.db.WithContext(ctx).Take(&sub, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, noSubscription(id)
		}
		return nil, fmt.Errorf("find the subscription: %w", err)
	}
	out, err := s.read(ctx, s.db, &sub)
	if err != nil {
		return nil, err
	}
	if err := s.withCharges(ctx, s.db, out); err != nil {
		return nil, err
	}
	return out, nil
}

// History is what happened with the subscription sub, newest first: the
// most recent limit entries about it, with those of autopay at the invoices
// it issued, which its page tells among its runs: each try the bank
// declined, and autopay giving up after the last. A new card asked for is
// the invoice's news, not the subscription's. Its customer's news that
// touches it is among them, from its making until it ended (customerNews).
func (s *Service) History(ctx context.Context, sub models.Subscription, limit int) ([]models.Activity, error) {
	issued := s.db.Model(&models.Invoice{}).Select("id").Where("subscription_id = ?", sub.ID)
	news := "subject_kind = ? AND subject_id = ? AND action IN ? AND occurred_at >= ?"
	args := []any{
		models.SubjectSubscription, sub.ID, models.SubjectInvoice,
		[]string{payments.ActionAutopayDeclined, payments.ActionAutopayGaveUp}, issued,
		models.SubjectCustomer, sub.CustomerID, customerNews, sub.CreatedAt,
	}
	// What the customer did after it ended touched it no more.
	if sub.Status == models.SubscriptionEnded {
		end, err := s.endedAt(ctx, sub)
		if err != nil {
			return nil, err
		}
		news += " AND occurred_at <= ?"
		args = append(args, end)
	}
	var out []models.Activity
	if err := s.db.WithContext(ctx).
		Where("(subject_kind = ? AND subject_id = ?) OR (subject_kind = ? AND action IN ? AND subject_id IN (?)) OR ("+
			news+")", args...).
		Order("occurred_at DESC").Order("id DESC").Limit(limit).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("read the subscription's history: %w", err)
	}
	return out, nil
}

// customerNews are the entries about a subscription's customer its History
// tells among its own, as the drawing has them: autopay turned on, which
// charges its invoices from then, and turned off, which stops it; and one
// of their people invited to the portal, where they see it, and may cancel
// it.
var customerNews = []string{payments.ActionAutopayOn, payments.ActionAutopayOff, portal.ActionInvited}

// endedAt is when sub, which has ended, ended, as its trail says. One that
// came across ended in an import has no such entry: it ended before it came,
// so the moment it came, when it last changed, is as late as it can have.
func (s *Service) endedAt(ctx context.Context, sub models.Subscription) (time.Time, error) {
	var last models.Activity
	if err := s.db.WithContext(ctx).Select("occurred_at").
		Where("subject_kind = ? AND subject_id = ? AND action = ?", models.SubjectSubscription, sub.ID, ActionEnded).
		Order("occurred_at DESC").Order("id DESC").Limit(1).Find(&last).Error; err != nil {
		return time.Time{}, fmt.Errorf("read when the subscription ended: %w", err)
	}
	if last.OccurredAt.IsZero() {
		return sub.UpdatedAt, nil
	}
	return last.OccurredAt, nil
}

// ready is a subscription as it will be kept, its lines checked, and its
// customer, who must be on the lists.
func (s *Service) ready(ctx context.Context, in Input) (plan, invoices.Checked, *models.Customer, error) {
	p, err := tidy(in)
	if err != nil {
		return plan{}, invoices.Checked{}, nil, err
	}
	if p.customer == "" {
		return plan{}, invoices.Checked{}, nil, invalid("customer", "Choose who the subscription bills.")
	}
	if p.sub.Name == "" {
		return plan{}, invoices.Checked{}, nil, invalid("name", "Say what it bills for, as each invoice will.")
	}
	c, err := customerOf(ctx, s.db, p.customer)
	if err != nil {
		return plan{}, invoices.Checked{}, nil, err
	}
	// Only the customer's agreement lets autopay charge them, so a
	// subscription charges itself only while their autopay is on, or paused
	// waiting for the method they choose next.
	if p.sub.ChargeItself && !c.AutopayCharges() {
		return plan{}, invoices.Checked{}, nil, apierr.AutopayOff(
			"Autopay is off for %s: each invoice is emailed for them to pay until they turn it on.", c.Name).
			WithDetails(map[string]any{"field": "charge_itself"})
	}
	checked, err := s.invoices.CheckLines(ctx, p.lines)
	if err != nil {
		return plan{}, invoices.Checked{}, nil, err
	}
	if len(checked.Lines) == 0 {
		return plan{}, invoices.Checked{}, nil, invalid("lines", "Add what each invoice bills.")
	}
	return p, checked, c, nil
}

// details are what the trail keeps of a subscription: what it bills for,
// what each invoice comes to before tax, and how often. Which one it is, the
// entry is about.
func details(sub models.Subscription) map[string]any {
	return map[string]any{
		"name": sub.Name, "amount": sub.Amount, "currency": sub.Currency, "every_count": sub.EveryCount,
		"every_unit": sub.EveryUnit,
	}
}

// noSubscription is the refusal of an id that names no subscription.
func noSubscription(id uint64) error {
	return apierr.NotFound("There is no subscription %d.", id)
}

// customerOf is the customer whose slug it is, on the lists: an archived one
// is billed by nobody until they are brought back.
func customerOf(ctx context.Context, tx *gorm.DB, slug string) (*models.Customer, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Where("slug = ?", slug).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalid("customer", "There is no customer %q.", slug)
		}
		return nil, fmt.Errorf("find the customer: %w", err)
	}
	if c.ArchivedAt != nil {
		return nil, invalid("customer", "%s is archived: bring them back to bill them.", c.Name)
	}
	return &c, nil
}

// locked is the subscription with id, its row locked for the rest of tx.
func locked(ctx context.Context, tx *gorm.DB, id uint64) (*models.Subscription, error) {
	var sub models.Subscription
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&sub, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, noSubscription(id)
		}
		return nil, fmt.Errorf("find the subscription: %w", err)
	}
	return &sub, nil
}

// linesOf are the lines of the subscription with id, in order.
func linesOf(ctx context.Context, tx *gorm.DB, id uint64) ([]models.SubscriptionLine, error) {
	var out []models.SubscriptionLine
	if err := tx.WithContext(ctx).Where("subscription_id = ?", id).Order("line_no").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("read the subscription's lines: %w", err)
	}
	return out, nil
}

// linesFor are checked's lines as sub keeps them.
func linesFor(sub models.Subscription, checked invoices.Checked) []models.SubscriptionLine {
	out := make([]models.SubscriptionLine, 0, len(checked.Lines))
	for _, l := range checked.Lines {
		out = append(out, models.SubscriptionLine{
			SubscriptionID: sub.ID, LineNo: l.LineNo, Kind: l.Kind, ProductID: l.ProductID, Description: l.Description,
			Details: l.Details, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Taxable: l.Taxable,
			DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount, Amount: l.Amount,
		})
	}
	return out
}

// keepMarks gives each of lines, checked's lines as sub keeps them, what the
// editor does not show of the line of before it was kept from, by kept, the
// ID of that line for each line typed (0 for one added): the quote that
// added it. A line kept twice, as a line copied in the editor is, keeps them
// on the first alone, so that a quote's line is never billed twice over.
func keepMarks(lines []models.SubscriptionLine, checked invoices.Checked, kept []uint64,
	before []models.SubscriptionLine,
) {
	was := make(map[uint64]models.SubscriptionLine, len(before))
	for _, l := range before {
		was[l.ID] = l
	}
	for i := range lines {
		if at := checked.From[i]; at < len(kept) {
			if l, ok := was[kept[at]]; ok {
				delete(was, l.ID)
				lines[i].QuoteID, lines[i].StartsOn = l.QuoteID, l.StartsOn
			}
		}
	}
}

// onceOf are the lines of lines billed once.
func onceOf(lines []models.SubscriptionLine) []models.SubscriptionLine {
	out := []models.SubscriptionLine{}
	for _, l := range lines {
		if l.Once {
			out = append(out, l)
		}
	}
	return out
}

// keepOnce writes once, the lines one's subscription bills once, through tx,
// after one's lines, which the editor wrote, and adds them to one's lines.
func keepOnce(ctx context.Context, tx *gorm.DB, one *One, once []models.SubscriptionLine) error {
	if len(once) == 0 {
		return nil
	}
	after := lastLine(one.Lines)
	for i := range once {
		once[i].ID, once[i].LineNo = 0, after+i+1
	}
	if err := tx.WithContext(ctx).Create(&once).Error; err != nil {
		return fmt.Errorf("keep the lines the subscription bills once: %w", err)
	}
	one.Lines = append(one.Lines, once...)
	return nil
}

// writeLines writes lines, sub's as checked, and returns it as One.
func writeLines(ctx context.Context, tx *gorm.DB, sub models.Subscription, lines []models.SubscriptionLine,
	checked invoices.Checked, c *models.Customer,
) (*One, error) {
	out := &One{Subscription: sub, Lines: lines, Customer: *c, Products: map[uint64]string{}}
	for i, l := range out.Lines {
		if l.ProductID != nil {
			out.Products[*l.ProductID] = checked.Products[i]
		}
	}
	if err := tx.WithContext(ctx).Create(&out.Lines).Error; err != nil {
		return nil, fmt.Errorf("write the subscription's lines: %w", err)
	}
	return out, nil
}

// read is sub with its lines, its customer and its products.
func (s *Service) read(ctx context.Context, tx *gorm.DB, sub *models.Subscription) (*One, error) {
	out := &One{Subscription: *sub, Products: map[uint64]string{}}
	var err error
	if out.Lines, err = linesOf(ctx, tx, sub.ID); err != nil {
		return nil, err
	}
	if err := tx.WithContext(ctx).Take(&out.Customer, sub.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the subscription's customer: %w", err)
	}
	var ids []uint64
	for _, l := range out.Lines {
		if l.ProductID != nil && !slices.Contains(ids, *l.ProductID) {
			ids = append(ids, *l.ProductID)
		}
	}
	if len(ids) > 0 {
		var found []models.Product
		if err := tx.WithContext(ctx).Select("id", "slug").Where("id IN ?", ids).Find(&found).Error; err != nil {
			return nil, fmt.Errorf("find the subscription's products: %w", err)
		}
		for _, p := range found {
			out.Products[p.ID] = p.Slug
		}
	}
	return out, nil
}

// same reports whether sub, with lines, would be as before is, with
// beforeLines, which is then left alone.
func same(before models.Subscription, beforeLines []models.SubscriptionLine, sub models.Subscription,
	after []models.SubscriptionLine,
) bool {
	b, a := before, sub
	b.UpdatedAt, a.UpdatedAt = time.Time{}, time.Time{}
	if !sameDay(b.NextRunOn, a.NextRunOn) || !sameDay(b.EndsOn, a.EndsOn) || !sameCount(b.EndsAfter, a.EndsAfter) {
		return false
	}
	b.NextRunOn, a.NextRunOn, b.EndsOn, a.EndsOn, b.EndsAfter, a.EndsAfter = nil, nil, nil, nil, nil, nil
	if b != a {
		return false
	}
	if len(beforeLines) != len(after) {
		return false
	}
	for i := range after {
		bl, al := beforeLines[i], after[i]
		if !sameID(bl.ProductID, al.ProductID) || !sameID(bl.QuoteID, al.QuoteID) || !sameDay(bl.StartsOn, al.StartsOn) {
			return false
		}
		bl.ID, bl.ProductID, al.ProductID, bl.QuoteID, al.QuoteID = 0, nil, nil, nil, nil
		// The order is what counts: a line billed once and taken off leaves
		// a gap in the numbers that saving closes.
		bl.StartsOn, al.StartsOn, bl.LineNo, al.LineNo = nil, nil, 0, 0
		if bl != al {
			return false
		}
	}
	return true
}

func sameDay(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
func sameCount(a, b *int) bool  { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
func sameID(a, b *uint64) bool  { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
