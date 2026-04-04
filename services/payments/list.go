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

// The periods a list covers, by the day each payment came in, as the page's
// When offers them. This year is the default. Each is worked out from the
// day it is where the business is, and a year or a quarter is the
// calendar's.
const (
	WhenThisYear    = "this-year"
	WhenLast30Days  = "last-30-days"
	WhenLastQuarter = "last-quarter"
	WhenAnyTime     = "any-time"
)

// collected are the states of a payment whose money came in: one that
// succeeded, one some or all of which went back again since, and one the
// card holder's bank has disputed, whose money stays where it went until the
// bank decides.
var collected = []string{
	models.PaymentSucceeded, models.PaymentPartRefunded, models.PaymentRefunded, models.PaymentDisputed,
}

// ListOptions say which payments a list is of.
type ListOptions struct {
	// Query is found in the number, the reference or the customer's name, or
	// is the amount when it reads as one.
	Query string
	// Method is one of the methods, or "" for every payment.
	Method string
	// When is one of the periods; "" is WhenThisYear.
	When string
	// Customer is the address name of the customer whose payments these are,
	// as their page lists them, or "" for everybody's.
	Customer      string
	Limit, Offset int
}

// Listed is a payment as a list shows it, with who it came from.
type Listed struct {
	Payment  models.Payment
	Customer models.Customer
}

// List is a page of payments, the latest received first, and how many there
// are in all with the same options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Listed, int64, error) {
	q, err := s.filtered(ctx, o)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the payments: %w", err)
	}
	var found []models.Payment
	if err := q.Select("payments.*").Order("payments.received_on DESC").Order("payments.id DESC").
		Limit(o.Limit).Offset(o.Offset).Find(&found).Error; err != nil {
		return nil, 0, fmt.Errorf("list the payments: %w", err)
	}
	out, err := s.withCustomers(ctx, found)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// filtered is the payments a list's period, method and search leave, as a
// session: each statement made from it starts from these conditions rather
// than from what another left.
func (s *Service) filtered(ctx context.Context, o ListOptions) (*gorm.DB, error) {
	q := s.db.WithContext(ctx).Model(&models.Payment{}).Joins("JOIN customers ON customers.id = payments.customer_id")
	from, err := s.since(o.When)
	if err != nil {
		return nil, err
	}
	if from[0] != "" {
		q = q.Where("payments.received_on >= ?", from[0])
	}
	if from[1] != "" {
		q = q.Where("payments.received_on <= ?", from[1])
	}
	if o.Method != "" {
		if !slices.Contains(models.MethodsByHand, o.Method) {
			return nil, apierr.Validation("There is no method %q: it is %s.", o.Method,
				strings.Join(models.MethodsByHand, ", ")).WithDetails(map[string]any{"field": "method"})
		}
		q = q.Where("payments.method = ?", o.Method)
	}
	if o.Customer != "" {
		q = q.Where("customers.slug = ?", o.Customer)
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = q.Where(s.matching(text, "payments.number", "payments.reference", "customers.name").
			Or("payments.id IN (?)", s.towards(text)))
	}
	return q.Session(&gorm.Session{}), nil
}

// towards is the payments towards an invoice whose number holds text, as the
// IDs a statement asks about, so that the number of the invoice a payment paid
// finds the payment: it is often all the person looking has to go on.
func (s *Service) towards(text string) *gorm.DB {
	return db.Search(s.db.Session(&gorm.Session{NewDB: true}).Model(&models.PaymentAllocation{}).
		Select("payment_allocations.payment_id").
		Joins("JOIN invoices ON invoices.id = payment_allocations.invoice_id"), text, "invoices.number")
}

// matching is the search for text: in the columns given (the list's are the
// number, the reference and the customer's name), and, when text reads as an
// amount, an amount that much in the currency's minor units.
func (s *Service) matching(text string, columns ...string) *gorm.DB {
	// A statement of its own, so the group holds only the search, which
	// narrows the list rather than widening it.
	match := db.Search(s.db.Session(&gorm.Session{NewDB: true}), text, columns...)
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
	match = match.Or("(payments.currency IN ? AND payments.amount = ?)", some, whole*100+cents)
	if cents == 0 {
		match = match.Or("(payments.currency IN ? AND payments.amount = ?)", none, whole)
	}
	return match
}

// typedAmount is an amount as an English reader types one: digits, with
// commas between the thousands or none, and up to two places after a point,
// after the currency's sign or not.
var typedAmount = regexp.MustCompile(`^[$€£¥]?(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d{1,2}))?$`)

// amountOf reads text as an amount: its whole units and its hundredths. An
// amount past what a payment can be is not one.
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

// since is the first and last day, as 2006-01-02, of the period when names;
// an empty end is open.
func (s *Service) since(when string) ([2]string, error) {
	today, _ := time.Parse(time.DateOnly, s.Today())
	y, m, _ := today.Date()
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch when {
	case "", WhenThisYear:
		return [2]string{day(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)), day(time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC))}, nil
	case WhenLast30Days:
		return [2]string{day(today.AddDate(0, 0, -29)), ""}, nil
	case WhenLastQuarter:
		start := time.Date(y, m-(m-1)%3, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -3, 0)
		return [2]string{day(start), day(start.AddDate(0, 3, -1))}, nil
	case WhenAnyTime:
		return [2]string{}, nil
	}
	return [2]string{}, apierr.Validation("There is no period %q: it is %s.", when,
		strings.Join([]string{WhenThisYear, WhenLast30Days, WhenLastQuarter, WhenAnyTime}, ", ")).
		WithDetails(map[string]any{"field": "when"})
}

// withCustomers is each payment with its customer.
func (s *Service) withCustomers(ctx context.Context, ps []models.Payment) ([]Listed, error) {
	out := make([]Listed, 0, len(ps))
	if len(ps) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.CustomerID)
	}
	var found []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the payments' customers: %w", err)
	}
	byID := make(map[uint64]models.Customer, len(found))
	for _, c := range found {
		byID[c.ID] = c
	}
	for _, p := range ps {
		out = append(out, Listed{Payment: p, Customer: byID[p.CustomerID]})
	}
	return out, nil
}

// Sum is what payments come to in one currency.
type Sum struct {
	Currency string
	Amount   int64
}

// Figures are what a list of payments says above it, whatever its filters
// but whose payments they are: how many payments came in this year and what
// they brought in, and what came in over the last 30 days, today among them,
// and in how many payments. Amounts are what went to invoices: a processing
// fee is the customer's on top, and never counted as collected.
type Figures struct {
	ThisYear int64
	// Paid is what this year's payments brought in, in each currency.
	Paid      []Sum
	Collected []Sum
	// CollectedCount is how many payments the 30 days' sums are of.
	CollectedCount int64
	// Refunds is how many refunds there have been of the payments, ever, as
	// the Refunds tab counts them.
	Refunds int64
}

// counted is a payment as the figures add it up.
type counted struct {
	Currency string
	Amount   int64
	Status   string
}

// Figures works out the figures, of the customer whose address name is
// customer, as their page shows them, or of everybody's for "". Each sum is
// in that customer's own currency first, or the business's, there even at
// nothing. Each payment's currency and amount are read and added up here,
// rather than by the database, whose sums are a different type on each
// engine.
func (s *Service) Figures(ctx context.Context, customer string) (Figures, error) {
	var out Figures
	first := s.settings.Current().General.Currency
	whose := func() *gorm.DB {
		q := s.db.WithContext(ctx).Model(&models.Payment{})
		if customer != "" {
			q = q.Joins("JOIN customers ON customers.id = payments.customer_id").Where("customers.slug = ?", customer)
		}
		return q
	}
	if customer != "" {
		var theirs []string
		if err := s.db.WithContext(ctx).Model(&models.Customer{}).Where("slug = ?", customer).
			Limit(1).Pluck("currency", &theirs).Error; err != nil {
			return Figures{}, fmt.Errorf("find the customer's currency: %w", err)
		}
		if len(theirs) > 0 {
			first = theirs[0]
		}
	}
	year, _ := s.since(WhenThisYear)
	var rows []counted
	if err := whose().Select("payments.currency", "payments.amount", "payments.status").
		Where("payments.status <> ? AND payments.received_on >= ? AND payments.received_on <= ?",
			models.PaymentFailed, year[0], year[1]).Find(&rows).Error; err != nil {
		return Figures{}, fmt.Errorf("find this year's payments: %w", err)
	}
	paid := map[string]int64{}
	for _, r := range rows {
		if slices.Contains(collected, r.Status) {
			paid[r.Currency] += r.Amount
		}
	}
	out.ThisYear = int64(len(rows))
	out.Paid = inOrder(paid, first)
	month, _ := s.since(WhenLast30Days)
	rows = nil
	if err := whose().Select("payments.currency", "payments.amount", "payments.status").
		Where("payments.status IN ? AND payments.received_on >= ?", collected, month[0]).Find(&rows).Error; err != nil {
		return Figures{}, fmt.Errorf("find the last 30 days' payments: %w", err)
	}
	sums := map[string]int64{}
	for _, r := range rows {
		sums[r.Currency] += r.Amount
	}
	out.CollectedCount = int64(len(rows))
	out.Collected = inOrder(sums, first)
	refunds := s.db.WithContext(ctx).Model(&models.Refund{}).Joins("JOIN payments ON payments.id = refunds.payment_id")
	if customer != "" {
		refunds = refunds.Joins("JOIN customers ON customers.id = payments.customer_id").
			Where("customers.slug = ?", customer)
	}
	if err := refunds.Count(&out.Refunds).Error; err != nil {
		return Figures{}, fmt.Errorf("count the payments' refunds: %w", err)
	}
	return out, nil
}

// Received is a payment's money as figures add it up by the day: the day it
// came in, and what went to invoices, in its currency.
type Received struct {
	ReceivedOn string
	Currency   string
	Amount     int64
}

// Received is the money that came in from from to to, both days as
// 2006-01-02 and both included, a payment at a time, the earliest first: what
// admin's home adds up by month and over the last 30 days.
func (s *Service) Received(ctx context.Context, from, to string) ([]Received, error) {
	out := []Received{}
	if err := s.db.WithContext(ctx).Model(&models.Payment{}).Select("received_on", "currency", "amount").
		Where("status IN ? AND received_on >= ? AND received_on <= ?", collected, from, to).
		Order("received_on").Order("id").Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("find the money received: %w", err)
	}
	return out, nil
}

// inOrder is sums in each currency, first's first and the rest by code.
// first is there even at nothing, so that the figure always has an amount
// to show, in the business's own currency.
func inOrder(sums map[string]int64, first string) []Sum {
	out := make([]Sum, 0, len(sums)+1)
	out = append(out, Sum{Currency: first, Amount: sums[first]})
	for _, cur := range slices.Sorted(maps.Keys(sums)) {
		if cur != first {
			out = append(out, Sum{Currency: cur, Amount: sums[cur]})
		}
	}
	return out
}
