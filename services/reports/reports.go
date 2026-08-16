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

// Package reports adds up the figures behind the business for the Reports
// page: what was billed and what came in, what is owed by how late it is,
// monthly recurring, how customers paid, the sales tax collected, the
// processing fees, and the time logged and invoiced, each over a period
// where the business is and in one currency. Every sum is of the one
// currency it is in and is never converted: a business that bills in two
// reports on each of them alone.
//
// Where a domain's service already adds a figure up for another page, the
// report reads it through that service, so that the two pages say the same:
// what was billed and what is owed come from the invoices as admin's home
// adds them up, by home's spans of lateness, and what came in from the
// payments as home and the Payments list count it, and what is still to
// invoice of the projects and the time logged as the Projects and Time
// pages add them up. What no other page adds up, the tax lines, the days
// invoices took to be paid, the subscriptions' history and what invoices
// billed of the projects among them, is read here.
package reports

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The periods a report can be of, as its Period select offers them: this
// year, the last twelve months, this one among them, this quarter, and last
// year. Aging is of today, and takes none.
const (
	ThisYear     = "this-year"
	Last12Months = "last-12-months"
	ThisQuarter  = "this-quarter"
	LastYear     = "last-year"
)

// Periods are the periods, in the order the select offers them.
var Periods = []string{ThisYear, Last12Months, ThisQuarter, LastYear}

// Settings are the settings as the server goes by them (settings.Service):
// the business's currency and time zone.
type Settings interface {
	Current() settings.Values
}

// Invoices are the invoices as admin's home adds them up (invoices.Service):
// those billed between two days, and those owed now.
type Invoices interface {
	Billed(ctx context.Context, from, to string) ([]invoices.Billed, error)
	Owing(ctx context.Context) ([]invoices.Owing, error)
}

// Payments are the money that came in (payments.Service): as admin's home
// adds it up by the day, and each payment with how it came.
type Payments interface {
	Received(ctx context.Context, from, to string) ([]payments.Received, error)
	CameIn(ctx context.Context, from, to string) ([]payments.CameIn, error)
}

// Online is a payment provider (provider.Switch), by its name: "stripe" or
// "dev" for cards and bank accounts, "paypal" or "dev_paypal" for PayPal
// accounts.
type Online interface {
	Name() string
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service adds up the reports.
type Service struct {
	db            *gorm.DB
	settings      Settings
	invoices      Invoices
	payments      Payments
	taxes         Taxes
	work          Projects
	logged        Logged
	cards, paypal Online
	now           func() time.Time
}

// New returns the service, which names cards as the provider that takes
// payments by card and bank account, and paypal as the one PayPal accounts
// pay through.
func New(gdb *gorm.DB, st Settings, inv Invoices, pay Payments, tx Taxes, work Projects, logged Logged,
	cards, paypal Online, opts Options,
) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{
		db: gdb, settings: st, invoices: inv, payments: pay, taxes: tx, work: work, logged: logged, cards: cards,
		paypal: paypal, now: now,
	}
}

// Period is the days a report adds up, where the business is: its name, its
// first and last days as 2006-01-02, both included, and its months as
// 2006-01 and its quarters as 2006-Q1, the first first. A period runs to the
// end of its last month, past today when today is in it, so that an invoice
// dated ahead counts in its month, as home's chart counts it, and the two
// say the same of a year.
type Period struct {
	Name     string
	From, To string
	Months   []string
	Quarters []string
}

// Of is what a report is of: the day it is where the business is, the
// period (none for Aging, which is of today), the currency, and every
// currency there is anything to report in, for the Currency select.
type Of struct {
	Today      string
	Period     Period
	Currency   string
	Currencies []string
}

// Sum is what some invoices, payments or subscriptions come to, in minor
// units of the report's currency, and how many there are.
type Sum struct {
	Amount int64
	Count  int
}

// add counts one more invoice or payment of amount into the sum.
func (s *Sum) add(amount int64) {
	s.Amount += amount
	s.Count++
}

// today is the time it is where the business is, whose day a report is
// of.
func (s *Service) today() time.Time { return s.now().In(s.zone()) }

// zone is where the business is, as Settings › General says; UTC when it
// names no zone this server knows, as the invoices' days are then.
func (s *Service) zone() *time.Location {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// of is what a report named by its period and currency is of, as the page
// asks for it: the period "" is this year, and the currency "" the
// business's own, whatever case either is typed in.
func (s *Service) of(ctx context.Context, name, currency string) (Of, error) {
	today := s.today()
	out := Of{Today: today.Format(time.DateOnly)}
	var err error
	if out.Period, err = period(name, today); err != nil {
		return Of{}, err
	}
	return s.inCurrency(ctx, out, currency)
}

// inCurrency is of, in the currency asked for. A currency there is nothing
// in is reported on as having nothing, rather than refused: the select
// offers only those there is something in, and an address kept from before
// still opens.
func (s *Service) inCurrency(ctx context.Context, of Of, currency string) (Of, error) {
	var err error
	if of.Currencies, err = s.currencies(ctx); err != nil {
		return Of{}, err
	}
	of.Currency = utils.NormalizeCurrency(currency)
	switch {
	case of.Currency == "":
		of.Currency = of.Currencies[0]
	case !utils.IsCurrency(of.Currency):
		return Of{}, apierr.Validation("There is no currency %q: it is a code such as USD.", currency).
			WithDetails(map[string]any{"field": "currency"})
	}
	return of, nil
}

// period is the period named, of the day today is where the business is.
func period(name string, today time.Time) (Period, error) {
	y, m, _ := today.Date()
	months := 12
	var first time.Time
	switch name {
	case "", ThisYear:
		name, first = ThisYear, time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
	case Last12Months:
		first = time.Date(y, m-11, 1, 0, 0, 0, 0, time.UTC)
	case ThisQuarter:
		first, months = time.Date(y, m-(m-1)%3, 1, 0, 0, 0, 0, time.UTC), 3
	case LastYear:
		first = time.Date(y-1, 1, 1, 0, 0, 0, 0, time.UTC)
	default:
		return Period{}, apierr.Validation("There is no period %q: it is %s.", name, strings.Join(Periods, ", ")).
			WithDetails(map[string]any{"field": "period"})
	}
	out := Period{
		Name: name, From: first.Format(time.DateOnly), To: first.AddDate(0, months, -1).Format(time.DateOnly),
		Months: make([]string, 0, months),
	}
	for i := range months {
		month := first.AddDate(0, i, 0)
		out.Months = append(out.Months, month.Format("2006-01"))
		if q := quarterOf(month); !slices.Contains(out.Quarters, q) {
			out.Quarters = append(out.Quarters, q)
		}
	}
	return out, nil
}

// quarterOf is the quarter t is in, as 2006-Q1.
func quarterOf(t time.Time) string { return fmt.Sprintf("%d-Q%d", t.Year(), (int(t.Month())+2)/3) }

// currencies are the currencies there is anything to report in: those the
// customers are billed in, archived or not, and any an invoice sent or a
// payment is in, as a customer's currency can change once nothing of theirs
// is open. The business's own is first, there even before any customer is,
// and the rest follow by their codes.
func (s *Service) currencies(ctx context.Context) ([]string, error) {
	first := s.settings.Current().General.Currency
	seen := map[string]bool{first: true}
	for _, q := range []*gorm.DB{
		s.db.WithContext(ctx).Model(&models.Customer{}),
		s.db.WithContext(ctx).Model(&models.Invoice{}).Where("status <> ?", models.InvoiceDraft),
		s.db.WithContext(ctx).Model(&models.Payment{}),
	} {
		var codes []string
		if err := q.Distinct().Pluck("currency", &codes).Error; err != nil {
			return nil, fmt.Errorf("find the currencies billed in: %w", err)
		}
		for _, c := range codes {
			if c != "" {
				seen[c] = true
			}
		}
	}
	out := []string{first}
	for c := range seen {
		if c != first {
			out = append(out, c)
		}
	}
	slices.Sort(out[1:])
	return out, nil
}

// inMonth is the place in months of the month day is in, as 2006-01-02, or
// -1 when it is in none of them.
func inMonth(months []string, day string) int {
	return slices.IndexFunc(months, func(m string) bool { return strings.HasPrefix(day, m) })
}
