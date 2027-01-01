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
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// The statuses a list can be of, as its tabs are. A list without a status is
// of every subscription.
var statuses = []string{
	models.SubscriptionActive, models.SubscriptionScheduled, models.SubscriptionPaused, models.SubscriptionEnded,
}

// StatusCancelled is the list's tab of the subscriptions their customers
// cancelled that are yet to end. It is not a status of its own: each is
// active until the day it runs to, and counted among the active ones.
const StatusCancelled = "cancelled"

// The orders a list can be in, as its Sort offers them: the next to run
// first (the default), the largest share of monthly recurring first, or by
// customer. Ended ones come last in each, as they run no more.
const (
	SortNext     = "next"
	SortLargest  = "largest"
	SortCustomer = "customer"
)

// What a list's Autopay filter can choose, as it offers them: the
// subscriptions that charge themselves, or those whose invoices are emailed
// to pay. A list without either is of both.
const (
	AutopayCharged = "charged"
	AutopayEmailed = "emailed"
)

// ListOptions say which subscriptions a list is of.
type ListOptions struct {
	// Status is one of the statuses, StatusCancelled, or "" for every
	// subscription.
	Status string
	// Customer is the slug of the customer they bill, or "".
	Customer string
	// Autopay is AutopayCharged, AutopayEmailed, or "" for both.
	Autopay string
	// Query is found in what a subscription bills for or its customer's
	// name.
	Query string
	// Sort is one of the orders; "" is SortNext.
	Sort          string
	Limit, Offset int
	// Failing keeps to the subscriptions autopay is failing for, with an
	// invoice it is retrying, whatever their status, of those that run
	// again: the Failing tab.
	Failing bool
}

// Listed is a subscription as a list shows it, with who it bills, how
// autopay pays its invoices, nil while they are emailed to pay, and how many
// invoices its runs issued this year where the business is, as its page
// counts them.
type Listed struct {
	Subscription models.Subscription
	Customer     models.Customer
	Charges      *Charges
	ThisYear     int64
	// Retrying is the invoice autopay is retrying for the subscription, nil
	// while it is retrying none.
	Retrying *Retrying
}

// List is a page of subscriptions in the order chosen, and how many there are
// in all with the same options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Listed, int64, error) {
	if o.Status != "" && o.Status != StatusCancelled && !slices.Contains(statuses, o.Status) {
		return nil, 0, apierr.Validation("There is no status %q: it is %s or %s, or left out for every subscription.",
			o.Status, strings.Join(statuses, ", "), StatusCancelled).WithDetails(map[string]any{"field": "status"})
	}
	if o.Autopay != "" && o.Autopay != AutopayCharged && o.Autopay != AutopayEmailed {
		return nil, 0, apierr.Validation("There is no autopay filter %q: it is %s or %s, or left out for both.",
			o.Autopay, AutopayCharged, AutopayEmailed).WithDetails(map[string]any{"field": "autopay"})
	}
	failing, err := s.retrying(ctx)
	if err != nil {
		return nil, 0, err
	}
	q := s.filtered(ctx, o)
	switch o.Status {
	case "":
	case StatusCancelled:
		q = cancelled(q)
	default:
		q = q.Where("subscriptions.status = ?", o.Status)
	}
	if o.Failing {
		q = q.Where("subscriptions.id IN ?", idsOf(failing))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the subscriptions: %w", err)
	}
	order := q.Select("subscriptions.*").Order("CASE WHEN subscriptions.status = '" + models.SubscriptionEnded +
		"' THEN 1 ELSE 0 END")
	switch o.Sort {
	case "", SortNext:
		// A cancelled one has no next run, and comes by the day it runs to,
		// which is what happens to it next.
		order = db.NullsLast(order, "COALESCE(subscriptions.next_run_on, subscriptions.cancel_ends_on)", false).
			Order("customers.name_key")
	case SortLargest:
		order = order.Order("subscriptions.monthly DESC").Order("customers.name_key")
	case SortCustomer:
		order = order.Order("customers.name_key").Order("subscriptions.name")
	default:
		return nil, 0, apierr.Validation("There is no order %q: it is %s, %s or %s.", o.Sort, SortNext, SortLargest,
			SortCustomer).WithDetails(map[string]any{"field": "sort"})
	}
	var found []models.Subscription
	if err := order.Order("subscriptions.id").Limit(o.Limit).Offset(o.Offset).Find(&found).Error; err != nil {
		return nil, 0, fmt.Errorf("list the subscriptions: %w", err)
	}
	out, err := s.withCustomers(ctx, found)
	if err != nil {
		return nil, 0, err
	}
	if err := s.countYear(ctx, out); err != nil {
		return nil, 0, err
	}
	for i := range out {
		if r, ok := failing[out[i].Subscription.ID]; ok {
			out[i].Retrying = &r
		}
	}
	return out, total, nil
}

// countYear sets how many invoices each of listed issued this year where the
// business is, drafts and void ones left out, as its page counts them.
func (s *Service) countYear(ctx context.Context, listed []Listed) error {
	if len(listed) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(listed))
	for _, l := range listed {
		ids = append(ids, l.Subscription.ID)
	}
	var rows []struct {
		SubscriptionID uint64
		N              int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).Select("subscription_id, COUNT(*) AS n").
		Where("subscription_id IN ? AND status IN ? AND issued_on >= ?", ids, sent, s.yearStart()).
		Group("subscription_id").Scan(&rows).Error; err != nil {
		return fmt.Errorf("count the subscriptions' invoices this year: %w", err)
	}
	counted := make(map[uint64]int64, len(rows))
	for _, r := range rows {
		counted[r.SubscriptionID] = r.N
	}
	for i := range listed {
		listed[i].ThisYear = counted[listed[i].Subscription.ID]
	}
	return nil
}

// Counts are how many subscriptions each of the list's tabs holds. Those
// Cancelled counts are among the Active.
type Counts struct {
	All, Active, Scheduled, Paused, Ended, Cancelled int64
	// Failing is how many of them autopay is failing for, whatever their
	// status, of those that run again.
	Failing int64
}

// Counts are the tabs' counts with o's customer, search and autopay
// filter, whatever its status.
func (s *Service) Counts(ctx context.Context, o ListOptions) (Counts, error) {
	var rows []struct {
		Status string
		N      int64
	}
	if err := s.filtered(ctx, o).Select("subscriptions.status AS status, COUNT(*) AS n").
		Group("subscriptions.status").Scan(&rows).Error; err != nil {
		return Counts{}, fmt.Errorf("count the subscriptions: %w", err)
	}
	var out Counts
	for _, r := range rows {
		out.All += r.N
		switch r.Status {
		case models.SubscriptionActive:
			out.Active = r.N
		case models.SubscriptionScheduled:
			out.Scheduled = r.N
		case models.SubscriptionPaused:
			out.Paused = r.N
		case models.SubscriptionEnded:
			out.Ended = r.N
		}
	}
	if err := cancelled(s.filtered(ctx, o)).Count(&out.Cancelled).Error; err != nil {
		return Counts{}, fmt.Errorf("count the cancelled subscriptions: %w", err)
	}
	failing, err := s.retrying(ctx)
	if err != nil {
		return Counts{}, err
	}
	if len(failing) > 0 {
		if err := s.filtered(ctx, o).Where("subscriptions.id IN ?", idsOf(failing)).Count(&out.Failing).
			Error; err != nil {
			return Counts{}, fmt.Errorf("count the subscriptions autopay is failing for: %w", err)
		}
	}
	return out, nil
}

// cancelled narrows q, of subscriptions, to those their customers cancelled
// that are yet to end.
func cancelled(q *gorm.DB) *gorm.DB {
	return q.Where("subscriptions.cancelled_at IS NOT NULL AND subscriptions.status <> ?", models.SubscriptionEnded)
}

// Figures are what the list's figures say, whatever its filters: monthly
// recurring, the next run, and what is in other currencies than the
// business's, added up apart and never converted.
type Figures struct {
	// Currency is the business's, which Monthly is in: the monthly share of
	// every active subscription billed in it.
	Currency string
	Monthly  int64
	// Active is how many subscriptions are active, in any currency.
	Active int64
	// Others are monthly recurring in each other currency, by its code.
	Others []Sum
	// AutopayCount is how many active subscriptions charge themselves, in
	// any currency, and AutopayMonthly their share of monthly recurring in
	// the business's currency, with each other currency's in AutopayOthers:
	// what of monthly recurring autopay is set to collect.
	AutopayCount   int64
	AutopayMonthly int64
	AutopayOthers  []Sum
	// Cancelled is how many of the active ones their customers cancelled,
	// which monthly recurring counts until they end, and CancelledEnds the
	// soonest day one of them runs to, nil while none is cancelled.
	Cancelled     int64
	CancelledEnds *string
	// Next is the next day any subscription runs, and nil while none is to.
	Next *NextRun
	// Failing is how many subscriptions autopay is failing for, and Soonest
	// the invoice of theirs it tries next, with SoonestCustomer whose it is,
	// by name: the Failing figure. Soonest is nil while autopay fails for
	// none.
	Failing         int
	Soonest         *Retrying
	SoonestCustomer string
}

// Sum is an amount in a currency.
type Sum struct {
	Currency string
	Amount   int64
}

// NextRun is the next day subscriptions run: how many run that day, and what
// their invoices come to before tax, in each currency.
type NextRun struct {
	On      string
	Count   int64
	Amounts []Sum
}

// Figures are the list's figures.
func (s *Service) Figures(ctx context.Context) (Figures, error) {
	out := Figures{Currency: s.settings.Current().General.Currency}
	var err error
	if out.Active, out.Monthly, out.Others, err = s.recurring(ctx, out.Currency, false); err != nil {
		return Figures{}, fmt.Errorf("add up monthly recurring: %w", err)
	}
	// The share of it autopay is set to collect, which the list shows beside
	// it.
	if out.AutopayCount, out.AutopayMonthly, out.AutopayOthers, err = s.recurring(ctx, out.Currency, true); err != nil {
		return Figures{}, fmt.Errorf("add up what autopay collects: %w", err)
	}
	var ends []string
	if err := cancelled(s.db.WithContext(ctx).Model(&models.Subscription{})).Order("cancel_ends_on").
		Pluck("cancel_ends_on", &ends).Error; err != nil {
		return Figures{}, fmt.Errorf("find the cancelled subscriptions: %w", err)
	}
	if out.Cancelled = int64(len(ends)); len(ends) > 0 {
		out.CancelledEnds = &ends[0]
	}
	if err := s.failingFigure(ctx, &out); err != nil {
		return Figures{}, err
	}
	running := []string{models.SubscriptionScheduled, models.SubscriptionActive}
	var next []string
	if err := s.db.WithContext(ctx).Model(&models.Subscription{}).Where("status IN ?", running).
		Where("next_run_on IS NOT NULL").Order("next_run_on").Limit(1).Pluck("next_run_on", &next).Error; err != nil {
		return Figures{}, fmt.Errorf("find the next run: %w", err)
	}
	if len(next) == 0 {
		return out, nil
	}
	var day []struct {
		Currency string
		Amount   int64
		N        int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Subscription{}).
		Select("currency, SUM(amount) AS amount, COUNT(*) AS n").Where("status IN ?", running).
		Where("next_run_on = ?", next[0]).Group("currency").Order("currency").Scan(&day).Error; err != nil {
		return Figures{}, fmt.Errorf("add up the next run: %w", err)
	}
	out.Next = &NextRun{On: next[0], Amounts: []Sum{}}
	for _, d := range day {
		out.Next.Count += d.N
		sum := Sum{Currency: d.Currency, Amount: d.Amount}
		// The business's currency first, as the figure says it first.
		if d.Currency == out.Currency {
			out.Next.Amounts = append([]Sum{sum}, out.Next.Amounts...)
		} else {
			out.Next.Amounts = append(out.Next.Amounts, sum)
		}
	}
	return out, nil
}

// recurring adds up the monthly shares of the active subscriptions, or only
// of those that charge themselves when charged is true: how many there are,
// the sum in currency, the business's, and each other currency's by its
// code.
func (s *Service) recurring(ctx context.Context, currency string, charged bool) (int64, int64, []Sum, error) {
	var rows []struct {
		Currency string
		Monthly  int64
		N        int64
	}
	q := s.db.WithContext(ctx).Model(&models.Subscription{}).
		Select("currency, SUM(monthly) AS monthly, COUNT(*) AS n").Where("status = ?", models.SubscriptionActive)
	if charged {
		q = q.Where("charge_itself = ?", true)
	}
	if err := q.Group("currency").Order("currency").Scan(&rows).Error; err != nil {
		return 0, 0, nil, err
	}
	var n, monthly int64
	others := []Sum{}
	for _, r := range rows {
		n += r.N
		if r.Currency == currency {
			monthly = r.Monthly
		} else {
			others = append(others, Sum{Currency: r.Currency, Amount: r.Monthly})
		}
	}
	return n, monthly, others, nil
}

// filtered is the subscriptions a list's customer and search leave, whatever
// its status, as a session: each statement made from it starts from these
// conditions rather than from what another left.
func (s *Service) filtered(ctx context.Context, o ListOptions) *gorm.DB {
	q := s.db.WithContext(ctx).Model(&models.Subscription{}).
		Joins("JOIN customers ON customers.id = subscriptions.customer_id")
	if o.Customer != "" {
		q = q.Where("customers.slug = ?", o.Customer)
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = db.Search(q, text, "subscriptions.name", "customers.name")
	}
	switch o.Autopay {
	case AutopayCharged:
		q = q.Where("subscriptions.charge_itself = ?", true)
	case AutopayEmailed:
		q = q.Where("subscriptions.charge_itself = ?", false)
	}
	return q.Session(&gorm.Session{})
}

// withCustomers is each subscription with its customer.
func (s *Service) withCustomers(ctx context.Context, subs []models.Subscription) ([]Listed, error) {
	out := make([]Listed, 0, len(subs))
	if len(subs) == 0 {
		return out, nil
	}
	var ids []uint64
	for _, sub := range subs {
		ids = append(ids, sub.CustomerID)
	}
	var found []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the subscriptions' customers: %w", err)
	}
	byID := make(map[uint64]models.Customer, len(found))
	for _, c := range found {
		byID[c.ID] = c
	}
	charges, err := s.chargesOf(ctx, s.db, subs, byID)
	if err != nil {
		return nil, err
	}
	for _, sub := range subs {
		out = append(out, Listed{Subscription: sub, Customer: byID[sub.CustomerID], Charges: charges[sub.ID]})
	}
	return out, nil
}
