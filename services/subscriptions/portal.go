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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
)

// portalLatest is how many of the invoices a subscription issued its page in
// the portal lists, as the drawing's "The last 6 of 12 this year".
const portalLatest = 6

// Portal is a subscription as the portal shows it to its customer: the
// subscription; the invoice its next run will make, worked out as it would
// be made today, or nil when it runs no more or its runs wait; for one
// cancelled, in Forgone, the invoice the run after the day it runs to would
// have made, which is not; how many of the invoices it issued this year are
// paid, with what they came to and how many of them autopay paid; the
// charge autopay is still to make for an invoice it sent, nil for none; the
// quotes waiting on the customer that approving would add to it; and the
// approval that made it (MadeBy), nil for one made otherwise.
type Portal struct {
	Subscription  models.Subscription
	Next          *NextInvoice
	Forgone       *NextInvoice
	PaidCount     int64
	PaidTotal     int64
	PaidByAutopay int64
	Pending       *Pending
	Waiting       []Waiting
	MadeBy        *Approval
}

// Waiting is a quote waiting on its customer whose lines billed every month
// approving it adds to one of their subscriptions: its number, and what it
// adds a month, before tax.
type Waiting struct {
	Number  string
	Monthly int64
}

// Pending is a charge autopay is still to make for an invoice a subscription
// sent, waiting for its day or declined and to be tried again: the invoice's
// number, what it will charge before any card fee (models.Invoice.Payable),
// and the day of its next try. One its customer cancelled, or that ended,
// still has it made: what it sent stays owed, and is paid as any invoice is.
// Should two be still to charge, it is the one tried next.
type Pending struct {
	Invoice string
	Amount  int64
	On      string
}

// NextInvoice is a subscription's next run, and the invoice it will make
// (invoices.WorkRun). Once says of each of the invoice's lines, in their
// order, whether it is billed once: a quote's one-time part, billed with the
// run, which the portal says came from the quote.
type NextInvoice struct {
	Run   Run
	Sheet invoices.RunSheet
	Once  []bool
}

// PortalOne is a subscription as its page in the portal shows it: as Portal
// has it, with the latest invoices it issued, the newest run first, the
// payment that paid each that is paid, and how many it issued this year.
// Only what the customer was sent is among them: a draft kept for staff to
// send is not, nor is a void invoice, which the portal lists nowhere.
type PortalOne struct {
	Portal
	Latest   []models.Invoice
	PaidWith map[uint64]invoices.PaidBy
	ThisYear int64
}

// portalRank is the order the portal lists a customer's subscriptions in:
// those that bill first, then one paused, then those that ended.
var portalRank = map[string]int{
	models.SubscriptionActive: 0, models.SubscriptionScheduled: 1, models.SubscriptionPaused: 2,
	models.SubscriptionEnded: 3,
}

// sent are the statuses of the invoices a customer was sent and the portal
// lists.
var sent = []string{models.InvoiceDue, models.InvoicePaid}

// Portal are customer c's subscriptions as the portal lists them: those that
// bill first, then any paused, then those that ended, each in the order of
// their names.
func (s *Service) Portal(ctx context.Context, c models.Customer) ([]Portal, error) {
	var subs []models.Subscription
	if err := s.db.WithContext(ctx).Where("customer_id = ?", c.ID).Order("name").Order("id").
		Find(&subs).Error; err != nil {
		return nil, fmt.Errorf("list the customer's subscriptions: %w", err)
	}
	slices.SortStableFunc(subs, func(a, b models.Subscription) int {
		return cmp.Compare(portalRank[a.Status], portalRank[b.Status])
	})
	return s.forPortal(ctx, c, subs)
}

// PortalOne is customer c's subscription with id, as its page in the portal
// shows it. Another customer's is not found, as one that does not exist.
func (s *Service) PortalOne(ctx context.Context, c models.Customer, id uint64) (*PortalOne, error) {
	var sub models.Subscription
	err := s.db.WithContext(ctx).Where("id = ? AND customer_id = ?", id, c.ID).Take(&sub).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, noSubscription(id)
	case err != nil:
		return nil, fmt.Errorf("find the subscription: %w", err)
	}
	shown, err := s.forPortal(ctx, c, []models.Subscription{sub})
	if err != nil {
		return nil, err
	}
	out := &PortalOne{Portal: shown[0]}
	if err := s.db.WithContext(ctx).Where("subscription_id = ? AND status IN ?", id, sent).
		Order("run_on DESC").Order("id DESC").Limit(portalLatest).Find(&out.Latest).Error; err != nil {
		return nil, fmt.Errorf("read the subscription's invoices: %w", err)
	}
	var paid []uint64
	for _, inv := range out.Latest {
		if inv.Status == models.InvoicePaid {
			paid = append(paid, inv.ID)
		}
	}
	if out.PaidWith, err = s.invoices.PaidWith(ctx, paid); err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).
		Where("subscription_id = ? AND status IN ? AND issued_on >= ?", id, sent, s.yearStart()).
		Count(&out.ThisYear).Error; err != nil {
		return nil, fmt.Errorf("count the subscription's invoices this year: %w", err)
	}
	return out, nil
}

// forPortal is each of customer c's subscriptions subs as the portal shows
// it, in their order.
func (s *Service) forPortal(ctx context.Context, c models.Customer, subs []models.Subscription) ([]Portal, error) {
	out := make([]Portal, 0, len(subs))
	if len(subs) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(subs))
	for _, sub := range subs {
		ids = append(ids, sub.ID)
	}
	var ls []models.SubscriptionLine
	if err := s.db.WithContext(ctx).Where("subscription_id IN ?", ids).Order("subscription_id").Order("line_no").
		Find(&ls).Error; err != nil {
		return nil, fmt.Errorf("read the subscriptions' lines: %w", err)
	}
	lines := map[uint64][]models.SubscriptionLine{}
	for _, l := range ls {
		lines[l.SubscriptionID] = append(lines[l.SubscriptionID], l)
	}
	// What each paid this year is added up here, where an amount is an
	// int64 on every engine: a customer's invoices in a year are few.
	var paid []models.Invoice
	if err := s.db.WithContext(ctx).Select("id", "subscription_id", "total").
		Where("subscription_id IN ? AND status = ? AND issued_on >= ?", ids, models.InvoicePaid, s.yearStart()).
		Find(&paid).Error; err != nil {
		return nil, fmt.Errorf("add up what the subscriptions' invoices paid this year: %w", err)
	}
	paidIDs := make([]uint64, len(paid))
	for i, inv := range paid {
		paidIDs[i] = inv.ID
	}
	// One autopay paid is one the payment that paid it was autopay's, as
	// its row on the subscription's page says: a bank that returned
	// autopay's payment left the invoice to be paid by hand.
	with, err := s.invoices.PaidWith(ctx, paidIDs)
	if err != nil {
		return nil, err
	}
	counts, totals, auto := map[uint64]int64{}, map[uint64]int64{}, map[uint64]int64{}
	for _, inv := range paid {
		counts[*inv.SubscriptionID]++
		totals[*inv.SubscriptionID] += inv.Total
		if p, ok := with[inv.ID]; ok && p.Payment.Autopay && !p.Credit {
			auto[*inv.SubscriptionID]++
		}
	}
	pending, err := s.pending(ctx, ids)
	if err != nil {
		return nil, err
	}
	waiting, err := s.waiting(ctx, c, subs, ids)
	if err != nil {
		return nil, err
	}
	for _, sub := range subs {
		p := Portal{
			Subscription: sub, PaidCount: counts[sub.ID], PaidTotal: totals[sub.ID], PaidByAutopay: auto[sub.ID],
			Pending: pending[sub.ID], Waiting: waiting[sub.ID],
		}
		// A customer has few subscriptions, and few of those were made by a
		// quote: each is looked up on its own, as its page in admin does.
		if p.MadeBy, err = s.MadeBy(ctx, sub); err != nil {
			return nil, err
		}
		// A cancelled one has no next run: the run it forwent is the one
		// keeping it would put back.
		runs := sub
		if sub.Cancelled() {
			back := day(*sub.CancelEndsOn).AddDate(0, 0, 1).Format(time.DateOnly)
			runs.NextRunOn = &back
		}
		// Its runs wait while its customer pays in another currency now
		// than it bills in, and an archived customer is billed nothing:
		// neither has a next invoice to show.
		next := Next(runs, 1)
		var due []models.SubscriptionLine
		if len(next) == 1 {
			due = BilledAt(lines[sub.ID], next[0].On, "")
		}
		if len(due) > 0 && c.ArchivedAt == nil && c.Currency == sub.Currency {
			d := day(next[0].On)
			sheet, err := s.invoices.WorkRun(ctx, c, invoices.Run{
				Subscription: sub.ID, Name: sub.Name, On: next[0].On, Month: monthIn(d, c.Language),
				TermsDays: sub.TermsDays, Lines: filled(due, d, c.Language), Note: sub.Note,
				Send: sub.SendItself,
			})
			if err != nil {
				return nil, err
			}
			// The run's invoice has a line for each line it bills, in their
			// order (invoices.WorkRun).
			once := make([]bool, len(due))
			for i, l := range due {
				once[i] = l.Once
			}
			if sub.Cancelled() {
				p.Forgone = &NextInvoice{Run: next[0], Sheet: sheet, Once: once}
			} else {
				p.Next = &NextInvoice{Run: next[0], Sheet: sheet, Once: once}
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// waiting are the quotes waiting on customer c, sent and not run out, whose
// lines billed every month approving them adds to one of subs, with ids, by
// that subscription's id, the earliest number first. A subscription that can
// no longer take them leaves approving to start one of their own, so they
// are not waiting to join it.
func (s *Service) waiting(ctx context.Context, c models.Customer, subs []models.Subscription,
	ids []uint64,
) (map[uint64][]Waiting, error) {
	var qs []models.Quote
	if err := s.db.WithContext(ctx).Select("number", "currency", "monthly_total", "subscription_id").
		Where("customer_id = ? AND status = ? AND valid_until >= ? AND monthly_as = ? AND monthly_total > 0 AND "+
			"subscription_id IN ?", c.ID, models.QuotePending, s.Today(), models.QuoteMonthlyAdd, ids).
		Order("number").Find(&qs).Error; err != nil {
		return nil, fmt.Errorf("find the quotes waiting to add to the subscriptions: %w", err)
	}
	byID := make(map[uint64]models.Subscription, len(subs))
	for _, sub := range subs {
		byID[sub.ID] = sub
	}
	out := map[uint64][]Waiting{}
	for _, q := range qs {
		if id := *q.SubscriptionID; s.CannotTake(byID[id], q.Currency) == nil {
			out[id] = append(out[id], Waiting{Number: q.Number, Monthly: q.MonthlyTotal})
		}
	}
	return out, nil
}

// pending is the charge autopay is still to make for each of the
// subscriptions with ids that has one, by its id: of the invoices it sent
// that are due, waiting for autopay's day or being tried again, the one with
// the soonest next try, by the retry days Settings › Autopay & retries sets
// now. One a bank payment is clearing for all of has nothing to charge, one
// whose tries the retry days cut short has no try to come, and one whose
// customer autopay charges nothing now is theirs to pay (autopayStands).
func (s *Service) pending(ctx context.Context, ids []uint64) (map[uint64]*Pending, error) {
	var invs []models.Invoice
	if err := s.db.WithContext(ctx).
		Where("subscription_id IN ? AND status = ? AND autopay_state IN ?", ids, models.InvoiceDue,
			[]string{models.AutopayWaiting, models.AutopayRetrying}).
		Order("id").Find(&invs).Error; err != nil {
		return nil, fmt.Errorf("find what autopay is still to charge for the subscriptions: %w", err)
	}
	if err := s.autopayStands(ctx, s.db, invs); err != nil {
		return nil, err
	}
	retries := s.settings.Current().Autopay.Retries()
	out := map[uint64]*Pending{}
	for _, inv := range invs {
		on, ok := inv.NextAutopayTry(retries)
		if !ok || inv.Payable() == 0 {
			continue
		}
		p := &Pending{Amount: inv.Payable(), On: on}
		if inv.Number != nil {
			p.Invoice = *inv.Number
		}
		if had := out[*inv.SubscriptionID]; had == nil || p.On < had.On {
			out[*inv.SubscriptionID] = p
		}
	}
	return out, nil
}

// yearStart is the first day of this year where the business is, as
// 2006-01-02, from which a year's invoices are counted.
func (s *Service) yearStart() string { return s.now().In(s.zone()).Format("2006") + "-01-01" }
