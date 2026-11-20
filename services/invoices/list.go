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

package invoices

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// The statuses a list can be of, as its tabs are. A list without a status is
// of every invoice. Due is what is due and not yet late, and Overdue what is
// due after its due day, in the business's time.
const (
	StatusDraft   = models.InvoiceDraft
	StatusDue     = models.InvoiceDue
	StatusOverdue = models.InvoiceOverdue
	StatusPaid    = models.InvoicePaid
	StatusVoid    = models.InvoiceVoid
)

// The periods a list covers, by the day each invoice is dated, as the page's
// When offers them. This year is the default. Each is worked out from the
// day it is where the business is, and a year or a quarter is the
// calendar's.
const (
	WhenThisYear    = "this-year"
	WhenLast30Days  = "last-30-days"
	WhenLastQuarter = "last-quarter"
	WhenLastYear    = "last-year"
	WhenAnyTime     = "any-time"
)

// MadeBySubscription narrows a list to the invoices subscriptions made, as a
// customer's Subscriptions tab lists the latest of them. A list made by
// anything is of every invoice, whoever or whatever made it.
const MadeBySubscription = "subscription"

// ListOptions say which invoices a list is of.
type ListOptions struct {
	// Status is one of the statuses, or "" for every invoice.
	Status string
	// Customer is the slug of the customer whose invoices they are, or "".
	Customer string
	// Query is found in the number, what the invoice is for or the
	// customer's name, or is the total when it reads as an amount.
	Query string
	// When is one of the periods; "" is WhenThisYear.
	When string
	// Made is MadeBySubscription for only the invoices subscriptions made,
	// or "" for every invoice.
	Made          string
	Limit, Offset int
}

// Listed is an invoice as a list shows it, with who it is to, and for a
// draft scheduled to be sent, its scheduled send.
type Listed struct {
	Invoice  models.Invoice
	Customer models.Customer
	Schedule *models.ScheduledSend
	// HeldBy is the number of the quote holding a draft, the deposit it asks
	// for; "" for one no quote holds (Draft.HeldBy).
	HeldBy string
	// RemindersTo is where its daily reminder goes, for a reminder Coming up
	// lists (models.Invoice.RemindersTo); nil on any other list.
	RemindersTo []string
}

// List is a page of invoices, the sent ones first and then the drafts, each
// the latest dated first, or on the Overdue tab the longest overdue first,
// and how many there are in all with the same options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Listed, int64, error) {
	switch o.Status {
	case "", StatusDraft, StatusDue, StatusOverdue, StatusPaid, StatusVoid:
	default:
		return nil, 0, apierr.Validation("There is no status %q: it is draft, due, overdue, paid or void, or left out for "+
			"every invoice.", o.Status).WithDetails(map[string]any{"field": "status"})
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
		return nil, 0, fmt.Errorf("count the invoices: %w", err)
	}
	order := q.Select("invoices.*")
	if o.Status == StatusOverdue {
		order = order.Order("invoices.due_on").Order("invoices.id")
	} else {
		// What was billed comes first, as the drawing lists All: a draft is
		// dated the day it was made, so by its date alone a draft made today
		// would head the list over the invoices sent to customers. The
		// drafts follow, the latest first too; a tab of one status is
		// ordered by its dates alone.
		order = order.Order("CASE WHEN invoices.status = '" + models.InvoiceDraft + "' THEN 1 ELSE 0 END").
			Order("invoices.issued_on DESC").Order("invoices.id DESC")
	}
	var found []models.Invoice
	if err := order.Limit(o.Limit).Offset(o.Offset).Find(&found).Error; err != nil {
		return nil, 0, fmt.Errorf("list the invoices: %w", err)
	}
	out, err := s.withCustomers(ctx, found)
	if err != nil {
		return nil, 0, err
	}
	if err := s.withSchedules(ctx, out); err != nil {
		return nil, 0, err
	}
	if err := s.withHolds(ctx, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// withSchedules gives each draft listed its scheduled send, if it has one.
func (s *Service) withSchedules(ctx context.Context, listed []Listed) error {
	var drafts []uint64
	for _, l := range listed {
		if l.Invoice.IsDraft() {
			drafts = append(drafts, l.Invoice.ID)
		}
	}
	if len(drafts) == 0 {
		return nil
	}
	var sends []models.ScheduledSend
	if err := s.db.WithContext(ctx).Where("invoice_id IN ?", drafts).Find(&sends).Error; err != nil {
		return fmt.Errorf("find the drafts' scheduled sends: %w", err)
	}
	byDraft := make(map[uint64]*models.ScheduledSend, len(sends))
	for i := range sends {
		byDraft[sends[i].InvoiceID] = &sends[i]
	}
	for i := range listed {
		listed[i].Schedule = byDraft[listed[i].Invoice.ID]
	}
	return nil
}

// filtered is the invoices a list's period, customer, maker and search
// leave, whatever its status, as a session: each statement made from it
// starts from these conditions rather than from what another left.
func (s *Service) filtered(ctx context.Context, o ListOptions) (*gorm.DB, error) {
	q := s.db.WithContext(ctx).Model(&models.Invoice{})
	from, to, err := s.period(o.When)
	if err != nil {
		return nil, err
	}
	switch o.Made {
	case "":
	case MadeBySubscription:
		q = q.Where("invoices.subscription_id IS NOT NULL")
	default:
		return nil, apierr.Validation("There is no maker %q: it is %s, or left out for every invoice.", o.Made,
			MadeBySubscription).WithDetails(map[string]any{"field": "made"})
	}
	if from != "" {
		q = q.Where("invoices.issued_on >= ?", from)
	}
	if to != "" {
		q = q.Where("invoices.issued_on <= ?", to)
	}
	if o.Customer != "" {
		q = q.Where("invoices.customer_id = (?)",
			s.db.Model(&models.Customer{}).Select("id").Where("slug = ?", o.Customer))
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		// Only a search needs the customers joined, for their names. A join
		// for every list would be most of the time its counts take.
		q = q.Joins(joinCustomer).Where(s.matching(text))
	}
	return q.Session(&gorm.Session{}), nil
}

// joinCustomer joins each invoice to its customer: one, by its key, so the
// join adds no rows.
const joinCustomer = "JOIN customers ON customers.id = invoices.customer_id"

// joined is every invoice, joined to its customer for the customer's name to
// be searched and read by.
func (s *Service) joined(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Model(&models.Invoice{}).Joins(joinCustomer)
}

// matching is the search for text: in the number, what the invoice is for
// and the customer's name, and, when text reads as an amount, a total of
// that amount in the currency's minor units.
func (s *Service) matching(text string) *gorm.DB {
	// A statement of its own, so the group holds only the search, which
	// narrows the list rather than widening it.
	match := db.Search(s.db.Session(&gorm.Session{NewDB: true}), text,
		"invoices.number", "invoices.title", "customers.name")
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
	match = match.Or("(invoices.currency IN ? AND invoices.total = ?)", some, whole*100+cents)
	if cents == 0 {
		match = match.Or("(invoices.currency IN ? AND invoices.total = ?)", none, whole)
	}
	return match
}

// typedAmount is an amount as an English reader types one: digits, with
// commas between the thousands or none, and up to two places after a point,
// after the currency's sign or not.
var typedAmount = regexp.MustCompile(`^[$€£¥]?(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d{1,2}))?$`)

// amountOf reads text as an amount: its whole units and its hundredths. An
// amount past what an invoice comes to is not one.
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

// period is the first and last day, as 2006-01-02, of the period when
// names; an empty end is open.
func (s *Service) period(when string) (from, to string, err error) {
	today, _ := time.Parse(time.DateOnly, s.Today())
	y, m, _ := today.Date()
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch when {
	case "", WhenThisYear:
		return day(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)), day(time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC)), nil
	case WhenLast30Days:
		// Open at its end, so that a draft dated ahead of today is not lost
		// from a period that runs up to now.
		return day(today.AddDate(0, 0, -30)), "", nil
	case WhenLastQuarter:
		start := time.Date(y, m-(m-1)%3, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -3, 0)
		return day(start), day(start.AddDate(0, 3, -1)), nil
	case WhenLastYear:
		return day(time.Date(y-1, 1, 1, 0, 0, 0, 0, time.UTC)), day(time.Date(y-1, 12, 31, 0, 0, 0, 0, time.UTC)), nil
	case WhenAnyTime:
		return "", "", nil
	}
	return "", "", apierr.Validation("There is no period %q: it is %s.", when,
		strings.Join([]string{WhenThisYear, WhenLast30Days, WhenLastQuarter, WhenLastYear, WhenAnyTime}, ", ")).
		WithDetails(map[string]any{"field": "when"})
}

// withCustomers is each invoice with its customer, as autopay stands with it
// now (autopayStands).
func (s *Service) withCustomers(ctx context.Context, invs []models.Invoice) ([]Listed, error) {
	out := make([]Listed, 0, len(invs))
	if len(invs) == 0 {
		return out, nil
	}
	if err := s.autopayStands(ctx, s.db, utils.Pointers(invs)...); err != nil {
		return nil, err
	}
	var ids []uint64
	for _, inv := range invs {
		ids = append(ids, inv.CustomerID)
	}
	var found []models.Customer
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the invoices' customers: %w", err)
	}
	byID := make(map[uint64]models.Customer, len(found))
	for _, c := range found {
		byID[c.ID] = c
	}
	for _, inv := range invs {
		out = append(out, Listed{Invoice: inv, Customer: byID[inv.CustomerID]})
	}
	return out, nil
}

// ofStatus narrows q to the invoices of status, one of the statuses.
func (s *Service) ofStatus(q *gorm.DB, status string) *gorm.DB {
	switch status {
	case StatusDue:
		return q.Where("invoices.status = ? AND invoices.due_on >= ?", models.InvoiceDue, s.Today())
	case StatusOverdue:
		return q.Where("invoices.status = ? AND invoices.due_on < ?", models.InvoiceDue, s.Today())
	default:
		return q.Where("invoices.status = ?", status)
	}
}

// Counts are how many invoices each tab of a list holds with its period,
// customer, maker and search, which is how many the tab would list; and how
// many are dated this year whatever the filters, which the page says under
// its title.
type Counts struct {
	All, Draft, Due, Overdue, Paid, Void, ThisYear int64
}

// Counts counts the invoices for the tabs of a list with options o, whose
// status, limit and offset it leaves aside.
func (s *Service) Counts(ctx context.Context, o ListOptions) (Counts, error) {
	q, err := s.filtered(ctx, o)
	if err != nil {
		return Counts{}, err
	}
	// One statement counts every tab, so that they agree with each other
	// however invoices are being sent and paid, and so that the invoices are
	// read once rather than once a tab.
	var rows []struct {
		Status    string
		N, Behind int64
	}
	if err := q.Select("invoices.status, COUNT(*) AS n, COUNT(CASE WHEN invoices.due_on < ? THEN 1 END) AS behind", s.Today()).
		Group("invoices.status").Scan(&rows).Error; err != nil {
		return Counts{}, fmt.Errorf("count the invoices: %w", err)
	}
	var c Counts
	for _, r := range rows {
		c.All += r.N
		switch r.Status {
		case models.InvoiceDraft:
			c.Draft = r.N
		case models.InvoiceDue:
			c.Due, c.Overdue = r.N-r.Behind, r.Behind
		case models.InvoicePaid:
			c.Paid = r.N
		case models.InvoiceVoid:
			c.Void = r.N
		}
	}
	from, to, _ := s.period(WhenThisYear)
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).Where("issued_on >= ? AND issued_on <= ?", from, to).
		Count(&c.ThisYear).Error; err != nil {
		return Counts{}, fmt.Errorf("count this year's invoices: %w", err)
	}
	return c, nil
}

// Owed is what invoices come to in one currency.
type Owed struct {
	Currency string
	Total    int64
}

// leftToPay is what an open invoice is owed, as the column it is read into:
// its total, less what payments have paid of it.
const leftToPay = "total - amount_paid AS total"

// OverdueSum is what is overdue, however long ago it was dated: how many
// invoices, which the rail counts beside Invoices, and what they come to in
// each currency they are owed in, by its code, which the Overdue tab's notice
// says. Nothing is converted, so each currency is a sum of its own.
type OverdueSum struct {
	Count  int64
	Totals []Owed
}

// Overdue is what is overdue. Each invoice's currency and total are read and
// added up here, rather than by the database, whose sums are a different
// type on each engine; there are never so many overdue that it matters.
func (s *Service) Overdue(ctx context.Context) (OverdueSum, error) {
	var rows []Owed
	if err := s.ofStatus(s.db.WithContext(ctx).Model(&models.Invoice{}), StatusOverdue).
		Select("currency", leftToPay).Order("currency").Find(&rows).Error; err != nil {
		return OverdueSum{}, fmt.Errorf("find the overdue invoices: %w", err)
	}
	out := OverdueSum{Count: int64(len(rows)), Totals: []Owed{}}
	for _, r := range rows {
		if n := len(out.Totals); n > 0 && out.Totals[n-1].Currency == r.Currency {
			out.Totals[n-1].Total += r.Total
			continue
		}
		out.Totals = append(out.Totals, r)
	}
	return out, nil
}

// Outstanding is what every open invoice comes to, whoever it is to and
// whenever it is dated, in each currency it is owed in, the business's
// first, which the list of invoices says under its title. Each is read and
// added up here, as Overdue's are.
func (s *Service) Outstanding(ctx context.Context) ([]Owed, error) { return s.OutstandingIn(ctx, s.db) }

// OutstandingIn is Outstanding read through q: an import's transaction,
// which adds up what it wrote before it commits, as the list will once it
// has.
func (s *Service) OutstandingIn(ctx context.Context, q *gorm.DB) ([]Owed, error) {
	var rows []Owed
	if err := q.WithContext(ctx).Model(&models.Invoice{}).Where("status = ?", models.InvoiceDue).
		Select("currency", leftToPay).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("find the invoices owed: %w", err)
	}
	sums := map[string]int64{}
	for _, r := range rows {
		sums[r.Currency] += r.Total
	}
	return inOrder(sums, s.settings.Current().General.Currency), nil
}

// RemindsAfter are the days after the due date that reminders go out on their
// own, as Settings › Late fees sets them, the soonest first, which the
// Overdue tab's notice says.
func (s *Service) RemindsAfter() []int { return s.settings.Current().LateFees.After() }

// FeesAfter is how many days after the due date the first late fee is
// added, as Settings › Late fees sets it, which the Overdue tab's notice says
// beside the reminders; 0 while no fees are added.
func (s *Service) FeesAfter() int {
	if l := s.settings.Current().LateFees; l.AddFees {
		return l.FeeAfter
	}
	return 0
}

// Customers are the customers who have invoices, by name, archived or not,
// which the list's Customer filter offers.
func (s *Service) Customers(ctx context.Context) ([]models.Customer, error) {
	var out []models.Customer
	if err := s.db.WithContext(ctx).
		Where("id IN (?)", s.db.WithContext(ctx).Model(&models.Invoice{}).Select("customer_id")).
		Order("name_key").Order("id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list the customers with invoices: %w", err)
	}
	return out, nil
}
