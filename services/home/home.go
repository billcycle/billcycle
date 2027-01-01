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

// Package home says what admin's home page shows. Until anything has been
// billed, that is the first day's page: the business it is for, and how far
// setting BillCycle up has come. Once an invoice has gone out, it is a day's
// figures, added up from the invoices, the payments and the subscriptions,
// the days the subscriptions run on next, and what among them needs
// somebody. What else needs somebody joins it with the records it is counted
// from.
package home

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// CollectedDays is how many days, today among them, what was collected is
// added up over: the last 30, as the Payments list's figure is.
const CollectedDays = 30

// FarOverdueDays is how many days past its due date an invoice goes before
// home says it needs somebody: the end of the first span the aging counts.
const FarOverdueDays = 30

// Listed is how many invoices far overdue home lists, the longest overdue
// first, how many late fees just added, the newest first, how many payments
// disputed, the latest first, how many bank payments clearing, the earliest
// started first, and how many invoices autopay could not charge; how many
// more there are is said under them.
const Listed = 5

// NextRuns is how many days Next runs lists, the soonest first: four, as
// drawn.
const NextRuns = 4

// LateFeeDays is how many days, the day it was added among them, home lists
// a late fee while it stands and its invoice is owed: two weeks, long enough
// for whoever looks to see it, and over before the next comes.
const LateFeeDays = 14

// DisputedDays is how many days after the day a dispute arrived, where the
// business is, home lists the payment disputed: the card networks give from
// 7 to 21 days to answer a dispute, which is done at the provider, and
// BillCycle does not hear how one ends.
const DisputedDays = 21

// Settings are the settings as the server goes by them (settings.Service).
type Settings interface {
	Current() settings.Values
}

// Mailer says whether the outbox is held, and how the last test of Sending
// mail went (mail.Service).
type Mailer interface {
	Held() bool
	Tested(ctx context.Context) (bool, error)
}

// Team is everyone who can sign in to admin, and everyone turned off
// (staff.Service).
type Team interface {
	Team(ctx context.Context) ([]models.Staff, error)
}

// Invoices are what the figures are added up from (invoices.Service).
type Invoices interface {
	Today() string
	AnySent(ctx context.Context) (bool, error)
	Owing(ctx context.Context) ([]invoices.Owing, error)
	Billed(ctx context.Context, from, to string) ([]invoices.Billed, error)
	RemindersSent(ctx context.Context, ids []uint64) (map[uint64]int, error)
	NotSent(ctx context.Context) ([]invoices.NotSent, error)
	FeesAdded(ctx context.Context, since string) ([]invoices.FeeAdded, error)
}

// Payments are the money that came in, the payments disputed since a moment
// and those whose disputes were lost since a day, what disputes' ends told
// staff to look into since a moment, the bank payments clearing, and the
// invoices autopay could not charge (payments.Service).
type Payments interface {
	Received(ctx context.Context, from, to string) ([]payments.Received, error)
	Disputed(ctx context.Context, since time.Time) ([]payments.Disputed, error)
	LostDisputes(ctx context.Context, since string) ([]payments.LostDispute, error)
	DisputeNotes(ctx context.Context, since time.Time) ([]payments.DisputeNote, error)
	Clearing(ctx context.Context) ([]payments.Clearing, error)
	FailingInvoices(ctx context.Context) ([]payments.FailingInvoice, error)
}

// Online is who takes payments online (provider.Switch): its name, "stripe"
// or "dev" for cards and bank accounts, "paypal" or "dev_paypal" for PayPal
// accounts, and whether it can take them now.
type Online interface {
	Name() string
	Ready() bool
}

// Subscriptions are what recurs (subscriptions.Service): monthly recurring,
// with how many subscriptions are active and how many of them autopay
// charges; the days subscriptions run on next; and those their customers
// cancelled that are yet to end.
type Subscriptions interface {
	Figures(ctx context.Context) (subscriptions.Figures, error)
	Upcoming(ctx context.Context, n int) ([]subscriptions.Day, error)
	Endings(ctx context.Context) ([]subscriptions.Ending, error)
}

// Customers are how many customers there are (customers.Service).
type Customers interface {
	Total(ctx context.Context) (int64, error)
}

// Service reads what the home page shows.
type Service struct {
	settings      Settings
	mail          Mailer
	team          Team
	invoices      Invoices
	payments      Payments
	cards, paypal Online
	subscriptions Subscriptions
	customers     Customers
}

// New returns the service, which cards takes payments by card and bank
// account through, and paypal from PayPal accounts.
func New(s Settings, m Mailer, t Team, i Invoices, p Payments, cards, paypal Online, subs Subscriptions,
	c Customers,
) *Service {
	return &Service{
		settings: s, mail: m, team: t, invoices: i, payments: p, cards: cards, paypal: paypal, subscriptions: subs,
		customers: c,
	}
}

// Home is what the home page shows.
type Home struct {
	// BusinessName, Currency and TimeZone are the business's, as Settings ›
	// General has them: the name heads the page, the figures are in the
	// currency, and setting up the business is done in their words.
	BusinessName string
	Currency     string
	TimeZone     string
	Setup        Setup
	// Today is the date it is where the business is, which the page is of.
	Today string
	// Billed is whether an invoice has gone out. Until one has, the page is
	// the first day's, and Figures, Runs and Attention are empty.
	Billed  bool
	Figures Figures
	// Runs are the next NextRuns days subscriptions run on, the soonest
	// first, for Next runs.
	Runs      []subscriptions.Day
	Attention Attention
}

// Setup is how far setting BillCycle up has come, a step at a time, for the
// list the first day's page opens with. Each step is one somebody can take
// today; bringing the customers in joins the list when BillCycle comes to do
// it.
type Setup struct {
	// Business is done once the business has a name, the first thing setup
	// asks for: every invoice and email carries it.
	Business bool
	// Payments is done once payments can be taken online through either
	// provider: Stripe once its keys are saved, PayPal once its keys and its
	// webhook are, or the development stand-ins on a development server.
	// Cards is whether cards and bank accounts can be, Provider who takes
	// them, "stripe" or "dev", and Live whether Stripe's keys move real
	// money. Keys is whether Stripe's keys are saved, which they may be
	// before its signing secret is: the step is then half taken, unless
	// PayPal takes payments. PayPal is whether PayPal accounts can pay, and
	// PayPalLive whether PayPal's keys are for its live API.
	Payments   bool
	Cards      bool
	Provider   string
	Live       bool
	Keys       bool
	PayPal     bool
	PayPalLive bool
	// Mail is done once the outbox is not held: there is a mail server, or
	// MAIL_SENDER=log, and an address to send from, which is From.
	Mail bool
	From string
	// Tested is whether the last test of Sending mail went through.
	Tested bool
	// Team are the people who can sign in, those turned off left out. The
	// step is done once there is somebody besides whoever set BillCycle up.
	Team int
	// Customers are how many customers there are, archived ones too. The
	// step that brings them in, by an import or by hand, is done once there
	// is one.
	Customers int64
}

// Sum is what some invoices or payments come to, and how many there are.
type Sum struct {
	Total int64
	Count int
}

// Figures are what the page adds up, in the business's currency: what is
// owed and overdue, what was collected over the last CollectedDays days, what
// was billed and collected in each month of this year, and what is owed by
// how long past its due date. An invoice or a payment in another currency is
// added up apart, in Others, and never converted.
type Figures struct {
	Outstanding Sum
	Overdue     Sum
	// OldestDays is how many days the longest overdue of them is past its
	// due date.
	OldestDays int
	// Collected is what payments brought in over the last CollectedDays
	// days: what went to invoices, a processing fee being the customer's on
	// top.
	Collected Sum
	// ByMonth is what was billed in each month of this year, January first,
	// by the day each invoice is dated, and CollectedByMonth what came in, by
	// the day each payment did.
	ByMonth          [12]int64
	CollectedByMonth [12]int64
	// Aging is what is owed by how long past its due date: not yet due, then
	// 1 to 30 days, 31 to 60, 61 to 90, and over 90.
	Aging [5]Sum
	// Others are the other currencies anything is owed in, was billed in this
	// year, or came in this year or over the last CollectedDays days, by their
	// codes.
	Others    []Other
	Recurring Recurring
}

// Recurring is monthly recurring, as the subscriptions list adds it up: the
// monthly share of every active subscription in the business's currency,
// and in each other currency apart, by its code; how many subscriptions are
// active, in any currency; and how many of those autopay charges.
type Recurring struct {
	Monthly int64
	Active  int64
	Autopay int64
	Others  []subscriptions.Sum
}

// Other is what is owed and overdue, what was billed this year, and what came
// in over the last CollectedDays days, in a currency other than the
// business's.
type Other struct {
	Currency    string
	Outstanding int64
	Overdue     int64
	Billed      int64
	Collected   int64
}

// Attention is what needs somebody, as far as the invoices, the payments and
// the subscriptions say: the invoices more than FarOverdueDays days past
// their due dates, the longest overdue first, Listed of them and how many
// more; the scheduled sends that could not be made; the payments disputed
// over the last DisputedDays days, the latest dispute first, Listed of them
// and how many more, and those whose disputes were lost over the same days,
// which took money back from the invoices they paid, the latest first,
// Listed of them and how many more, and what disputes' ends told staff to
// look into over the same days, a lost dispute reversed, or one that took
// what BillCycle could not take off the payment, the latest first, Listed of
// them and how many more; the subscriptions their customers
// cancelled that are yet to end, the soonest to end first, Listed of them and
// how many more; and the bank payments clearing, the earliest started first,
// Listed of them and how many more. Nothing is to be done about a payment
// clearing but wait for its bank, which may return it: it is listed, as the
// drawing lists it, so that nobody asks the customer for money already on its
// way. First of all, as the drawing lists them, are the invoices autopay
// could not charge (payments.Service.FailingInvoices), Listed of them and how
// many more.
type Attention struct {
	Overdue          []FarOverdue
	MoreOverdue      int
	LateFees         []LateFee
	MoreLateFees     int
	NotSent          []invoices.NotSent
	Disputed         []payments.Disputed
	MoreDisputed     int
	LostDisputes     []payments.LostDispute
	MoreLostDisputes int
	DisputeNotes     []payments.DisputeNote
	MoreDisputeNotes int
	Cancelled        []subscriptions.Ending
	MoreCancelled    int
	Clearing         []payments.Clearing
	MoreClearing     int
	Autopay          []payments.FailingInvoice
	MoreAutopay      int
}

// FarOverdue is an invoice far overdue: how many days past its due date it
// is, and how many reminders it has had.
type FarOverdue struct {
	invoices.Owing
	Days      int
	Reminders int
}

// LateFee is a late fee just added to an invoice still owed, and how many
// days past its due date the invoice is.
type LateFee struct {
	invoices.FeeAdded
	Days int
}

// Home reads what the home page shows.
func (s *Service) Home(ctx context.Context) (Home, error) {
	v := s.settings.Current()
	tested, err := s.mail.Tested(ctx)
	if err != nil {
		return Home{}, err
	}
	team, err := s.team.Team(ctx)
	if err != nil {
		return Home{}, err
	}
	customers, err := s.customers.Total(ctx)
	if err != nil {
		return Home{}, err
	}
	signsIn := 0
	for _, m := range team {
		if !m.Disabled {
			signsIn++
		}
	}
	cards, pal := s.cards.Ready(), s.paypal.Ready()
	h := Home{
		BusinessName: v.General.BusinessName, Currency: v.General.Currency, TimeZone: v.General.TimeZone,
		Setup: Setup{
			Business: v.General.BusinessName != "",
			Payments: cards || pal, Cards: cards, Provider: s.cards.Name(),
			Live: strings.HasPrefix(v.Stripe.PublishableKey, "pk_live_"), Keys: v.Stripe.SecretKey != "",
			PayPal: pal, PayPalLive: v.PayPal.Live,
			Mail: !s.mail.Held(), From: v.From().Address, Tested: tested,
			Team: signsIn, Customers: customers,
		},
		Today:   s.invoices.Today(),
		Figures: Figures{Others: []Other{}},
		Runs:    []subscriptions.Day{},
		Attention: Attention{
			Overdue: []FarOverdue{}, LateFees: []LateFee{}, NotSent: []invoices.NotSent{},
			Disputed: []payments.Disputed{}, LostDisputes: []payments.LostDispute{},
			DisputeNotes: []payments.DisputeNote{}, Cancelled: []subscriptions.Ending{},
			Clearing: []payments.Clearing{},
			Autopay:  []payments.FailingInvoice{},
		},
	}
	billed, err := s.invoices.AnySent(ctx)
	if err != nil {
		return Home{}, err
	}
	if !billed {
		return h, nil
	}
	h.Billed = true
	return s.billed(ctx, h)
}

// billed adds what the invoices say to h, once something has been billed.
func (s *Service) billed(ctx context.Context, h Home) (Home, error) {
	today, err := time.Parse(time.DateOnly, h.Today)
	if err != nil {
		return Home{}, fmt.Errorf("read today's date: %w", err)
	}
	owing, err := s.invoices.Owing(ctx)
	if err != nil {
		return Home{}, err
	}
	year := today.Format("2006")
	went, err := s.invoices.Billed(ctx, year+"-01-01", year+"-12-31")
	if err != nil {
		return Home{}, err
	}
	// The money that came in this year, and over the last CollectedDays days,
	// which in January began last year.
	month := today.AddDate(0, 0, 1-CollectedDays).Format(time.DateOnly)
	came, err := s.payments.Received(ctx, min(month, year+"-01-01"), h.Today)
	if err != nil {
		return Home{}, err
	}
	if h.Attention.NotSent, err = s.invoices.NotSent(ctx); err != nil {
		return Home{}, err
	}
	if h, err = s.lateFees(ctx, h, today); err != nil {
		return Home{}, err
	}
	// The disputes that arrived on the day DisputedDays ago or since, by the
	// business's days, those lost over the same days, by the day each loss
	// was recorded on, and what disputes' ends told staff to look into over
	// them.
	since := time.Date(today.Year(), today.Month(), today.Day()-DisputedDays, 0, 0, 0, 0, zone(h.TimeZone))
	disputed, err := s.payments.Disputed(ctx, since)
	if err != nil {
		return Home{}, err
	}
	h.Attention.Disputed, h.Attention.MoreDisputed = listed(disputed)
	lost, err := s.payments.LostDisputes(ctx, since.Format(time.DateOnly))
	if err != nil {
		return Home{}, err
	}
	h.Attention.LostDisputes, h.Attention.MoreLostDisputes = listed(lost)
	notes, err := s.payments.DisputeNotes(ctx, since)
	if err != nil {
		return Home{}, err
	}
	h.Attention.DisputeNotes, h.Attention.MoreDisputeNotes = listed(notes)
	clearing, err := s.payments.Clearing(ctx)
	if err != nil {
		return Home{}, err
	}
	h.Attention.Clearing, h.Attention.MoreClearing = listed(clearing)
	failing, err := s.payments.FailingInvoices(ctx)
	if err != nil {
		return Home{}, err
	}
	h.Attention.Autopay, h.Attention.MoreAutopay = listed(failing)
	if h, err = s.recurring(ctx, h); err != nil {
		return Home{}, err
	}

	others := map[string]*Other{}
	other := func(currency string) *Other {
		if others[currency] == nil {
			others[currency] = &Other{Currency: currency}
		}
		return others[currency]
	}
	var far []FarOverdue
	for _, o := range owing {
		due, err := time.Parse(time.DateOnly, o.DueOn)
		if err != nil {
			return Home{}, fmt.Errorf("read %s's due date: %w", o.Number, err)
		}
		days := int(today.Sub(due).Hours() / 24)
		if days > FarOverdueDays {
			far = append(far, FarOverdue{Owing: o, Days: days})
		}
		if o.Currency != h.Currency {
			other(o.Currency).Outstanding += o.Total
			if days > 0 {
				other(o.Currency).Overdue += o.Total
			}
			continue
		}
		add(&h.Figures.Outstanding, o.Total)
		add(&h.Figures.Aging[Span(days)], o.Total)
		if days > 0 {
			add(&h.Figures.Overdue, o.Total)
			h.Figures.OldestDays = max(h.Figures.OldestDays, days)
		}
	}
	for _, b := range went {
		day, err := time.Parse(time.DateOnly, b.IssuedOn)
		if err != nil {
			return Home{}, fmt.Errorf("read the date of an invoice billed: %w", err)
		}
		if b.Currency != h.Currency {
			other(b.Currency).Billed += b.Total
			continue
		}
		h.Figures.ByMonth[day.Month()-1] += b.Total
	}
	for _, p := range came {
		day, err := time.Parse(time.DateOnly, p.ReceivedOn)
		if err != nil {
			return Home{}, fmt.Errorf("read the day a payment came in: %w", err)
		}
		lately := p.ReceivedOn >= month
		if p.Currency != h.Currency {
			// Named among the others whenever it came in, as the chart
			// leaves it out, though only the last 30 days are added up.
			if o := other(p.Currency); lately {
				o.Collected += p.Amount
			}
			continue
		}
		if lately {
			add(&h.Figures.Collected, p.Amount)
		}
		if day.Format("2006") == year {
			h.Figures.CollectedByMonth[day.Month()-1] += p.Amount
		}
	}
	for _, o := range others {
		h.Figures.Others = append(h.Figures.Others, *o)
	}
	slices.SortFunc(h.Figures.Others, func(a, b Other) int { return cmp.Compare(a.Currency, b.Currency) })

	far, h.Attention.MoreOverdue = listed(far)
	ids := make([]uint64, 0, len(far))
	for _, f := range far {
		ids = append(ids, f.ID)
	}
	reminded, err := s.invoices.RemindersSent(ctx, ids)
	if err != nil {
		return Home{}, err
	}
	for _, f := range far {
		f.Reminders = reminded[f.ID]
		h.Attention.Overdue = append(h.Attention.Overdue, f)
	}
	return h, nil
}

// lateFees adds to h the late fees added over the last LateFeeDays days,
// today among them, that stand on invoices still owed.
func (s *Service) lateFees(ctx context.Context, h Home, today time.Time) (Home, error) {
	added, err := s.invoices.FeesAdded(ctx, today.AddDate(0, 0, 1-LateFeeDays).Format(time.DateOnly))
	if err != nil {
		return Home{}, err
	}
	fees := []LateFee{}
	for _, f := range added {
		due, err := time.Parse(time.DateOnly, f.DueOn)
		if err != nil {
			return Home{}, fmt.Errorf("read %s's due date: %w", f.Number, err)
		}
		fees = append(fees, LateFee{FeeAdded: f, Days: int(today.Sub(due).Hours() / 24)})
	}
	h.Attention.LateFees, h.Attention.MoreLateFees = listed(fees)
	return h, nil
}

// recurring adds what the subscriptions say to h: monthly recurring, the
// days they run on next, and those their customers cancelled.
func (s *Service) recurring(ctx context.Context, h Home) (Home, error) {
	f, err := s.subscriptions.Figures(ctx)
	if err != nil {
		return Home{}, err
	}
	h.Figures.Recurring = Recurring{Monthly: f.Monthly, Active: f.Active, Autopay: f.AutopayCount, Others: f.Others}
	if h.Runs, err = s.subscriptions.Upcoming(ctx, NextRuns); err != nil {
		return Home{}, err
	}
	endings, err := s.subscriptions.Endings(ctx)
	if err != nil {
		return Home{}, err
	}
	h.Attention.Cancelled, h.Attention.MoreCancelled = listed(endings)
	return h, nil
}

// zone is where the business is, named by Settings › General, whose days the
// lists count; UTC when it names no zone this server knows, as the invoices'
// days are then.
func zone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// listed is the first Listed of all, which the page lists, and how many more
// there are, which it counts.
func listed[T any](all []T) ([]T, int) {
	if len(all) > Listed {
		return all[:Listed], len(all) - Listed
	}
	return all, 0
}

// add counts one more invoice or payment of total into sum.
func add(sum *Sum, total int64) {
	sum.Total += total
	sum.Count++
}

// Span is which of the aging's spans an invoice days past its due date is
// in, from 0: not yet due, which an invoice due today is still, then 1 to
// 30 days, 31 to 60, 61 to 90, and over 90. The Aging report adds up by the
// same spans, so that its totals are home's.
func Span(days int) int {
	switch {
	case days <= 0:
		return 0
	case days <= 30:
		return 1
	case days <= 60:
		return 2
	case days <= 90:
		return 3
	default:
		return 4
	}
}
