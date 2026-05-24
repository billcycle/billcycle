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
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// The tabs a list can be of. A list without one is of every quote. Pending is
// a quote sent and waiting on its customer up to the last day it is valid,
// and Expired one still waiting after it, in the business's time: a quote
// runs out on its own, and is never written as expired.
const (
	StatusDraft    = models.QuoteDraft
	StatusPending  = models.QuotePending
	StatusApproved = models.QuoteApproved
	StatusDeclined = models.QuoteDeclined
	StatusExpired  = models.QuoteExpired
)

// The periods a list covers, by the day each quote is dated, as the page's
// When offers them. This year is the default, and a year is the calendar's,
// where the business is.
const (
	WhenThisYear   = "this-year"
	WhenLast90Days = "last-90-days"
	WhenLastYear   = "last-year"
	WhenAnyTime    = "any-time"
)

// ListOptions say which quotes a list is of.
type ListOptions struct {
	// Status is one of the statuses, or "" for every quote.
	Status string
	// Customer is the slug of the customer the quotes are for, or "".
	Customer string
	// Query is found in the number, what the quote is for or the customer's
	// name, or is what it comes to once or every month when it reads as an
	// amount.
	Query string
	// When is one of the periods; "" is WhenThisYear.
	When          string
	Limit, Offset int
}

// Listed is a quote as a list shows it, with who it is for.
type Listed struct {
	Quote    models.Quote
	Customer models.Customer
}

// List is a page of quotes, the latest dated first, or on the Pending tab the
// soonest to run out first, and how many there are in all with the same
// options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Listed, int64, error) {
	switch o.Status {
	case "", StatusDraft, StatusPending, StatusApproved, StatusDeclined, StatusExpired:
	default:
		return nil, 0, apierr.Validation("There is no status %q: it is draft, pending, approved, declined or expired, "+
			"or left out for every quote.", o.Status).WithDetails(map[string]any{"field": "status"})
	}
	q, err := s.filtered(ctx, o)
	if err != nil {
		return nil, 0, err
	}
	if o.Status != "" {
		q = s.ofStatus(q, o.Status).Session(&gorm.Session{})
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the quotes: %w", err)
	}
	order := q.Select("quotes.*")
	if o.Status == StatusPending {
		order = order.Order("quotes.valid_until").Order("quotes.id")
	} else {
		order = order.Order("quotes.issued_on DESC").Order("quotes.id DESC")
	}
	var found []models.Quote
	if err := order.Limit(o.Limit).Offset(o.Offset).Find(&found).Error; err != nil {
		return nil, 0, fmt.Errorf("list the quotes: %w", err)
	}
	out, err := s.withCustomers(ctx, found)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// filtered is the quotes a list's period, customer and search leave,
// whatever their status, as a session: each statement made from it starts
// from these conditions rather than from what another left.
func (s *Service) filtered(ctx context.Context, o ListOptions) (*gorm.DB, error) {
	from, to, err := s.period(o.When)
	if err != nil {
		return nil, err
	}
	// Each quote meets one customer, by its key, so the join adds no rows.
	q := s.db.WithContext(ctx).Model(&models.Quote{}).Joins("JOIN customers ON customers.id = quotes.customer_id")
	if from != "" {
		q = q.Where("quotes.issued_on >= ?", from)
	}
	if to != "" {
		q = q.Where("quotes.issued_on <= ?", to)
	}
	if o.Customer != "" {
		q = q.Where("customers.slug = ?", o.Customer)
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = q.Where(s.matching(text))
	}
	return q.Session(&gorm.Session{}), nil
}

// matching is the search for text: in the number, what the quote is for and
// the customer's name, and, when text reads as an amount, a quote that comes
// to that amount once or every month, in the currency's minor units.
func (s *Service) matching(text string) *gorm.DB {
	// A statement of its own, so the group holds only the search, which
	// narrows the list rather than widening it.
	match := db.Search(s.db.Session(&gorm.Session{NewDB: true}), text,
		"quotes.number", "quotes.title", "customers.name")
	whole, cents, ok := amountOf(text)
	if !ok {
		return match
	}
	var none, some []string
	for _, c := range utils.Currencies() {
		if utils.CurrencyPlaces(c) == 0 {
			none = append(none, c)
		} else {
			some = append(some, c)
		}
	}
	amount := "(quotes.currency IN ? AND (quotes.total = ? OR quotes.monthly_total = ?))"
	match = match.Or(amount, some, whole*100+cents, whole*100+cents)
	if cents == 0 {
		match = match.Or(amount, none, whole, whole)
	}
	return match
}

// typedAmount is an amount as an English reader types one: digits, with
// commas between the thousands or none, and up to two places after a point,
// after the currency's sign or not. Invoices and payments read the same, each
// in their own package, as their searches are their own.
var typedAmount = regexp.MustCompile(`^[$€£¥]?(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d{1,2}))?$`)

// maxAmount is the most a quote comes to, in minor units, as it is for an
// invoice: an amount past it is not one a search could find.
const maxAmount int64 = 1_000_000_000_000

// amountOf reads text as an amount: its whole units and its hundredths.
func amountOf(text string) (whole, cents int64, ok bool) {
	m := typedAmount.FindStringSubmatch(strings.ReplaceAll(text, " ", ""))
	if m == nil {
		return 0, 0, false
	}
	whole, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	if err != nil || whole > maxAmount/100 {
		return 0, 0, false
	}
	if m[2] != "" {
		cents, _ = strconv.ParseInt((m[2] + "0")[:2], 10, 64)
	}
	return whole, cents, true
}

// period is the first and last day, as 2006-01-02, of the period when names;
// an empty end is open.
func (s *Service) period(when string) (from, to string, err error) {
	today, _ := time.Parse(time.DateOnly, s.Today())
	y := today.Year()
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch when {
	case "", WhenThisYear:
		return day(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)), day(time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC)), nil
	case WhenLast90Days:
		// Open at its end, so that a draft dated ahead of today is not lost
		// from a period that runs up to now.
		return day(today.AddDate(0, 0, -90)), "", nil
	case WhenLastYear:
		return day(time.Date(y-1, 1, 1, 0, 0, 0, 0, time.UTC)), day(time.Date(y-1, 12, 31, 0, 0, 0, 0, time.UTC)), nil
	case WhenAnyTime:
		return "", "", nil
	}
	return "", "", apierr.Validation("There is no period %q: it is %s.", when,
		strings.Join([]string{WhenThisYear, WhenLast90Days, WhenLastYear, WhenAnyTime}, ", ")).
		WithDetails(map[string]any{"field": "when"})
}

// ofStatus narrows q to the quotes of status, one of the statuses.
func (s *Service) ofStatus(q *gorm.DB, status string) *gorm.DB {
	switch status {
	case StatusPending:
		return q.Where("quotes.status = ? AND quotes.valid_until >= ?", models.QuotePending, s.Today())
	case StatusExpired:
		return q.Where("quotes.status = ? AND quotes.valid_until < ?", models.QuotePending, s.Today())
	default:
		return q.Where("quotes.status = ?", status)
	}
}

// ByNumbers is the quotes numbered numbers, each with its customer, in no
// order; a number no quote has is left out.
func (s *Service) ByNumbers(ctx context.Context, numbers []string) ([]Listed, error) {
	if len(numbers) == 0 {
		return []Listed{}, nil
	}
	var found []models.Quote
	if err := s.db.WithContext(ctx).Where("number IN ?", numbers).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the quotes: %w", err)
	}
	return s.withCustomers(ctx, found)
}

// withCustomers is each quote with its customer.
func (s *Service) withCustomers(ctx context.Context, qs []models.Quote) ([]Listed, error) {
	out := make([]Listed, 0, len(qs))
	if len(qs) == 0 {
		return out, nil
	}
	var ids []uint64
	for _, q := range qs {
		if !slices.Contains(ids, q.CustomerID) {
			ids = append(ids, q.CustomerID)
		}
	}
	var found []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the quotes' customers: %w", err)
	}
	byID := make(map[uint64]models.Customer, len(found))
	for _, c := range found {
		byID[c.ID] = c
	}
	for _, q := range qs {
		out = append(out, Listed{Quote: q, Customer: byID[q.CustomerID]})
	}
	return out, nil
}

// Counts are how many quotes each tab of a list holds with its period,
// customer and search, which is how many the tab would list; and how many
// are dated this year whatever the filters, which the page says under its
// title.
type Counts struct {
	All, Draft, Pending, Approved, Declined, Expired, ThisYear int64
}

// Counts counts the quotes for the tabs of a list with options o, whose
// status, limit and offset it leaves aside.
func (s *Service) Counts(ctx context.Context, o ListOptions) (Counts, error) {
	q, err := s.filtered(ctx, o)
	if err != nil {
		return Counts{}, err
	}
	var c Counts
	if err := q.Count(&c.All).Error; err != nil {
		return Counts{}, fmt.Errorf("count the quotes: %w", err)
	}
	for _, tab := range []struct {
		status string
		n      *int64
	}{
		{StatusDraft, &c.Draft}, {StatusPending, &c.Pending}, {StatusApproved, &c.Approved},
		{StatusDeclined, &c.Declined}, {StatusExpired, &c.Expired},
	} {
		if err := s.ofStatus(q, tab.status).Count(tab.n).Error; err != nil {
			return Counts{}, fmt.Errorf("count the %s quotes: %w", tab.status, err)
		}
	}
	from, to, _ := s.period(WhenThisYear)
	if err := s.db.WithContext(ctx).Model(&models.Quote{}).Where("issued_on >= ? AND issued_on <= ?", from, to).
		Count(&c.ThisYear).Error; err != nil {
		return Counts{}, fmt.Errorf("count this year's quotes: %w", err)
	}
	return c, nil
}

// Waiting is how many quotes wait on their customers and have not run out,
// which the rail counts beside Quotes.
func (s *Service) Waiting(ctx context.Context) (int64, error) {
	var n int64
	if err := s.ofStatus(s.db.WithContext(ctx).Model(&models.Quote{}), StatusPending).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count the quotes waiting on customers: %w", err)
	}
	return n, nil
}

// Sum is an amount in one currency, by its code.
type Sum struct {
	Currency string
	Amount   int64
}

// Figure is one of the list's figures: how many quotes, and what they come
// to once and every month in each currency, the business's first, even at
// nothing, so that a figure always has an amount to say, and the others by
// code.
type Figure struct {
	Count   int64
	Once    []Sum
	Monthly []Sum
}

// Figures are Quotes' figures, whatever the tab or the filters: the quotes
// waiting on customers that have not run out (Waiting); this year's quotes
// approved (Approved); how many of this year's were decided, approved,
// declined or run out, which the approval rate is of (Decided); and the
// drafts, with the newest of them (Newest, nil when there are none), which
// the figure names. This year is the year the quotes are dated in.
type Figures struct {
	Waiting, Approved Figure
	Decided           int64
	Drafts            int64
	Newest            *Listed
}

// Figures are the list's figures. Each quote's amounts are read and added up
// here, rather than by the database, whose sums are a different type on each
// engine.
func (s *Service) Figures(ctx context.Context) (Figures, error) {
	var out Figures
	currency := s.settings.Current().General.Currency
	waiting, err := figure(s.ofStatus(s.db.WithContext(ctx).Model(&models.Quote{}), StatusPending), currency)
	if err != nil {
		return Figures{}, err
	}
	from, to, _ := s.period(WhenThisYear)
	year := s.db.WithContext(ctx).Model(&models.Quote{}).Where("issued_on >= ? AND issued_on <= ?", from, to).
		Session(&gorm.Session{})
	approved, err := figure(year.Where("status = ?", models.QuoteApproved), currency)
	if err != nil {
		return Figures{}, err
	}
	out.Waiting, out.Approved = waiting, approved
	if err := year.Where("(status IN ? OR (status = ? AND valid_until < ?))",
		[]string{models.QuoteApproved, models.QuoteDeclined}, models.QuotePending, s.Today()).
		Count(&out.Decided).Error; err != nil {
		return Figures{}, fmt.Errorf("count this year's quotes decided: %w", err)
	}
	drafts := s.db.WithContext(ctx).Model(&models.Quote{}).Where("status = ?", models.QuoteDraft).
		Session(&gorm.Session{})
	if err := drafts.Count(&out.Drafts).Error; err != nil {
		return Figures{}, fmt.Errorf("count the drafts: %w", err)
	}
	var newest []models.Quote
	if err := drafts.Order("id DESC").Limit(1).Find(&newest).Error; err != nil {
		return Figures{}, fmt.Errorf("find the newest draft: %w", err)
	}
	listed, err := s.withCustomers(ctx, newest)
	if err != nil {
		return Figures{}, err
	}
	if len(listed) > 0 {
		out.Newest = &listed[0]
	}
	return out, nil
}

// figure is what the quotes q finds come to, with currency's sums first.
func figure(q *gorm.DB, currency string) (Figure, error) {
	var rows []models.Quote
	if err := q.Select("currency", "total", "monthly_total").Find(&rows).Error; err != nil {
		return Figure{}, fmt.Errorf("add up the quotes: %w", err)
	}
	once, monthly := map[string]int64{}, map[string]int64{}
	for _, r := range rows {
		once[r.Currency] += r.Total
		monthly[r.Currency] += r.MonthlyTotal
	}
	return Figure{Count: int64(len(rows)), Once: sorted(once, currency), Monthly: sorted(monthly, currency)}, nil
}

// sorted are sums as a figure gives them: currency's first, nothing when
// there is none in it, then the others by code.
func sorted(sums map[string]int64, currency string) []Sum {
	out := []Sum{{Currency: currency, Amount: sums[currency]}}
	for _, code := range slices.Sorted(maps.Keys(sums)) {
		if code != currency {
			out = append(out, Sum{Currency: code, Amount: sums[code]})
		}
	}
	return out
}

// Customers are the customers who have quotes, by name, archived or not,
// which the list's Customer filter offers.
func (s *Service) Customers(ctx context.Context) ([]models.Customer, error) {
	var out []models.Customer
	if err := s.db.WithContext(ctx).
		Where("id IN (?)", s.db.WithContext(ctx).Model(&models.Quote{}).Select("customer_id")).
		Order("name_key").Order("id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list the customers with quotes: %w", err)
	}
	return out, nil
}
