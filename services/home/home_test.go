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

package home

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// current is the settings as the server goes by them.
type current settings.Values

func (c current) Current() settings.Values { return settings.Values(c) }

// mailer is an outbox held or not, and how its last test went.
type mailer struct {
	held, tested bool
	err          error
}

func (m mailer) Held() bool                           { return m.held }
func (m mailer) Tested(context.Context) (bool, error) { return m.tested, m.err }

// team is everyone who can sign in, and everyone turned off.
type team []models.Staff

func (t team) Team(context.Context) ([]models.Staff, error) { return t, nil }

// online is who takes payments online, ready or not.
type online struct {
	name  string
	ready bool
}

func (o online) Name() string { return o.name }
func (o online) Ready() bool  { return o.ready }

// waiting is a Stripe server whose keys are not saved yet, and noPayPal a
// server PayPal is not connected to.
var (
	waiting  = online{name: "stripe"}
	noPayPal = online{name: "paypal"}
)

// unreadable is a team that cannot be read.
type unreadable struct{ err error }

func (u unreadable) Team(context.Context) ([]models.Staff, error) { return nil, u.err }

// books are the invoices as home reads them, on the day today, with the read
// named by fail failing. asked are the invoices whose reminders were counted.
type books struct {
	today    string
	sent     bool
	owing    []invoices.Owing
	billed   []invoices.Billed
	reminded map[uint64]int
	notSent  []invoices.NotSent
	added    []invoices.FeeAdded
	fail     string
	asked    []uint64
	// from and to are the period billing was read for, and since the day
	// the late fees were read from.
	from, to, since string
}

// errBroken is what a read that fails meets.
var errBroken = errors.New("the database went away")

func (b *books) Today() string { return b.today }

func (b *books) AnySent(context.Context) (bool, error) {
	if b.fail == "sent" {
		return false, errBroken
	}
	return b.sent, nil
}

func (b *books) Owing(context.Context) ([]invoices.Owing, error) {
	if b.fail == "owing" {
		return nil, errBroken
	}
	return b.owing, nil
}

func (b *books) Billed(_ context.Context, from, to string) ([]invoices.Billed, error) {
	b.from, b.to = from, to
	if b.fail == "billed" {
		return nil, errBroken
	}
	return b.billed, nil
}

func (b *books) RemindersSent(_ context.Context, ids []uint64) (map[uint64]int, error) {
	b.asked = ids
	if b.fail == "reminded" {
		return nil, errBroken
	}
	return b.reminded, nil
}

func (b *books) NotSent(context.Context) ([]invoices.NotSent, error) {
	if b.fail == "not sent" {
		return nil, errBroken
	}
	return b.notSent, nil
}

func (b *books) FeesAdded(_ context.Context, since string) ([]invoices.FeeAdded, error) {
	b.since = since
	if b.fail == "fees added" {
		return nil, errBroken
	}
	return append([]invoices.FeeAdded{}, b.added...), nil
}

// till is the money that came in as home reads it, the payments disputed and
// those whose disputes were lost, what disputes' ends told staff to look
// into, the bank payments clearing, and the invoices autopay could not
// charge, with the read named by fail failing. from and to are the period
// the money was read for, since and notesSince the moments the disputes and
// the notes were read from, and lostSince the day the losses were.
type till struct {
	came                []payments.Received
	disputed            []payments.Disputed
	lost                []payments.LostDispute
	notes               []payments.DisputeNote
	clearing            []payments.Clearing
	failing             []payments.FailingInvoice
	fail                string
	from, to, lostSince string
	since, notesSince   time.Time
}

func (c *till) Received(_ context.Context, from, to string) ([]payments.Received, error) {
	c.from, c.to = from, to
	if c.fail == "received" {
		return nil, errBroken
	}
	return c.came, nil
}

func (c *till) Disputed(_ context.Context, since time.Time) ([]payments.Disputed, error) {
	c.since = since
	if c.fail == "disputed" {
		return nil, errBroken
	}
	return c.disputed, nil
}

func (c *till) LostDisputes(_ context.Context, since string) ([]payments.LostDispute, error) {
	c.lostSince = since
	if c.fail == "lost" {
		return nil, errBroken
	}
	return c.lost, nil
}

func (c *till) DisputeNotes(_ context.Context, since time.Time) ([]payments.DisputeNote, error) {
	c.notesSince = since
	if c.fail == "notes" {
		return nil, errBroken
	}
	return c.notes, nil
}

func (c *till) Clearing(context.Context) ([]payments.Clearing, error) {
	if c.fail == "clearing" {
		return nil, errBroken
	}
	return c.clearing, nil
}

func (c *till) FailingInvoices(context.Context) ([]payments.FailingInvoice, error) {
	if c.fail == "failing" {
		return nil, errBroken
	}
	return c.failing, nil
}

// recurs is what recurs as home reads it: monthly recurring, the days the
// subscriptions run on next and those cancelled, with the read named by fail
// failing. days is how many days of runs were asked for.
type recurs struct {
	figures subscriptions.Figures
	runs    []subscriptions.Day
	endings []subscriptions.Ending
	fail    string
	days    int
}

func (r *recurs) Figures(context.Context) (subscriptions.Figures, error) {
	if r.fail == "figures" {
		return subscriptions.Figures{}, errBroken
	}
	return r.figures, nil
}

func (r *recurs) Upcoming(_ context.Context, n int) ([]subscriptions.Day, error) {
	r.days = n
	if r.fail == "upcoming" {
		return nil, errBroken
	}
	return r.runs, nil
}

func (r *recurs) Endings(context.Context) ([]subscriptions.Ending, error) {
	if r.fail == "endings" {
		return nil, errBroken
	}
	return r.endings, nil
}

// crowd are the customers, counted, or a count that cannot be made.
type crowd struct {
	n    int64
	fail bool
}

func (c crowd) Total(context.Context) (int64, error) {
	if c.fail {
		return 0, errBroken
	}
	return c.n, nil
}

// business is Fjord Works's General settings, Sending mail left to them.
func business() settings.Values {
	var v settings.Values
	v.General.BusinessName, v.General.BillingEmail = "Fjord Works", "billing@fjord.example"
	v.General.Currency, v.General.TimeZone = "USD", "America/New_York"
	return v
}

func TestHome(t *testing.T) {
	sam := models.Staff{Name: "Sam Ortiz", Role: models.RoleAdmin}
	lee := models.Staff{Name: "Lee Park", Role: models.RoleBilling}
	gone := models.Staff{Name: "Ana Ruiz", Role: models.RoleStaff, Disabled: true}

	tests := []struct {
		name     string
		settings func() settings.Values
		mail     mailer
		team     team
		cards    online
		paypal   online
		want     Setup
	}{
		{"the first start: nothing set but the first Admin", func() settings.Values { return settings.Values{} },
			mailer{held: true}, team{sam}, waiting, noPayPal, Setup{Provider: "stripe", Team: 1}},
		{"the business named, Stripe's live keys saved, mail ready and tested, and a second person", func() settings.Values {
			v := business()
			v.Stripe.PublishableKey, v.Stripe.SecretKey = "pk_live_51Example", "rk_live_51Example"
			return v
		}, mailer{tested: true}, team{sam, lee}, online{name: "stripe", ready: true}, noPayPal,
			Setup{Business: true, Payments: true, Cards: true, Provider: "stripe", Live: true, Keys: true, Mail: true,
				From: "billing@fjord.example", Tested: true, Team: 2}},
		{"mail from an address of its own, not tested yet, on a development server", func() settings.Values {
			v := business()
			v.Mail.FromAddress = "accounts@fjord.example"
			return v
		}, mailer{}, team{sam}, online{name: "dev", ready: true}, online{name: "dev_paypal", ready: true},
			Setup{Business: true, Payments: true, Cards: true, Provider: "dev", PayPal: true, Mail: true,
				From: "accounts@fjord.example", Team: 1}},
		{"mail held, though tested before; somebody turned off is not counted; Stripe's keys without the signing secret",
			func() settings.Values {
				v := business()
				v.Stripe.PublishableKey, v.Stripe.SecretKey = "pk_test_51Example", "sk_test_51Example"
				return v
			}, mailer{held: true, tested: true}, team{sam, gone}, waiting, noPayPal,
			Setup{Business: true, Provider: "stripe", Keys: true, From: "billing@fjord.example", Tested: true, Team: 1}},
		{"PayPal's live keys taking payments, whatever Stripe's half-saved keys wait for", func() settings.Values {
			v := business()
			v.Stripe.PublishableKey, v.Stripe.SecretKey = "pk_test_51Example", "sk_test_51Example"
			v.PayPal.Live = true
			return v
		}, mailer{}, team{sam}, waiting, online{name: "paypal", ready: true},
			Setup{Business: true, Payments: true, Provider: "stripe", Keys: true, PayPal: true, PayPalLive: true,
				Mail: true, From: "billing@fjord.example", Team: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := tt.settings()
			subs := &recurs{}
			got, err := New(current(v), tt.mail, tt.team, &books{today: "2026-12-09"}, &till{}, tt.cards, tt.paypal,
				subs, crowd{}).Home(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got.BusinessName != v.General.BusinessName || got.Currency != v.General.Currency ||
				got.TimeZone != v.General.TimeZone || got.Setup != tt.want || got.Today != "2026-12-09" {
				t.Fatalf("got %+v, want the setup %+v", got, tt.want)
			}
			// Nothing billed yet, it is the first day's page, with nothing added up, no runs and nothing needing
			// anybody, and the subscriptions are not asked.
			if got.Billed || !reflect.DeepEqual(got.Figures, Figures{Others: []Other{}}) ||
				got.Runs == nil || len(got.Runs) != 0 || subs.days != 0 ||
				!reflect.DeepEqual(got.Attention, Attention{
					Overdue: []FarOverdue{}, LateFees: []LateFee{}, NotSent: []invoices.NotSent{},
					Disputed: []payments.Disputed{}, LostDisputes: []payments.LostDispute{},
					DisputeNotes: []payments.DisputeNote{}, Cancelled: []subscriptions.Ending{},
					Clearing: []payments.Clearing{}, Autopay: []payments.FailingInvoice{},
				}) {
				t.Fatalf("the first day's figures are %+v, runs %v and %+v", got.Figures, got.Runs, got.Attention)
			}
		})
	}
}

// owed is an invoice owed, numbered n, in currency, of total, due on due.
func owed(n uint64, currency string, total int64, due string) invoices.Owing {
	return invoices.Owing{
		ID: n, Number: fmt.Sprintf("INV-2026-%04d", n), Currency: currency, Total: total, DueOn: due,
		Customer: "Harbor & Pine Dental", Slug: "harbor-pine-dental",
	}
}

// Once something has been billed, the page adds up what is owed in the
// business's currency, what of it is overdue and how long the oldest is, by
// how long past its due date each is, and what each month of the year billed;
// other currencies are added up apart. The invoices more than a month past
// their due dates need somebody, the longest overdue first, each with the
// reminders it has had, and so do a late fee added over the last two weeks,
// with how late its invoice is, a send that could not be made, the payments
// disputed since the day three weeks ago began, where the business is, and an
// invoice autopay could not charge.
func TestHomeOnANormalDay(t *testing.T) {
	failedAt := time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC)
	b := &books{
		today: "2026-12-09", sent: true,
		owing: []invoices.Owing{
			owed(1, "USD", 100000, "2026-08-01"), // 130 days late
			owed(2, "USD", 40000, "2026-09-20"),  // 80 days
			owed(3, "USD", 50000, "2026-10-15"),  // 55 days
			owed(4, "CAD", 70000, "2026-10-20"),  // 50 days, in Canadian dollars
			owed(5, "USD", 20000, "2026-11-25"),  // 14 days
			owed(6, "USD", 30000, "2026-12-09"),  // due today, so not late
			owed(7, "CAD", 10000, "2026-12-20"),  // not yet due
			owed(8, "EUR", 5000, "2026-12-30"),   // in euros, not yet due
		},
		billed: []invoices.Billed{
			{IssuedOn: "2026-01-10", Currency: "USD", Total: 1000},
			{IssuedOn: "2026-03-03", Currency: "USD", Total: 2000},
			{IssuedOn: "2026-03-30", Currency: "USD", Total: 3000},
			{IssuedOn: "2026-06-01", Currency: "CAD", Total: 5000},
			{IssuedOn: "2026-12-09", Currency: "USD", Total: 4000},
		},
		reminded: map[uint64]int{1: 3, 3: 1},
		notSent: []invoices.NotSent{{
			InvoiceID: 9, Customer: "Kestrel Law", Slug: "kestrel-law", Problem: "Kestrel Law is archived.", FailedAt: failedAt,
		}},
		added: []invoices.FeeAdded{{
			ID: 5, Number: "INV-2026-0005", Currency: "USD", DueOn: "2026-11-25", Customer: "Harbor & Pine Dental",
			Slug: "harbor-pine-dental", Total: 2500, AddedOn: "2026-12-09",
		}},
	}
	c := &till{came: []payments.Received{
		{ReceivedOn: "2026-02-14", Currency: "USD", Amount: 700},  // this year, long ago
		{ReceivedOn: "2026-03-01", Currency: "CAD", Amount: 300},  // in Canadian dollars, long ago
		{ReceivedOn: "2026-04-05", Currency: "GBP", Amount: 200},  // in pounds, which nothing else is in, long ago
		{ReceivedOn: "2026-11-09", Currency: "USD", Amount: 800},  // the day before the last 30
		{ReceivedOn: "2026-11-10", Currency: "USD", Amount: 900},  // the first of them
		{ReceivedOn: "2026-12-01", Currency: "CAD", Amount: 600},  // in Canadian dollars
		{ReceivedOn: "2026-12-09", Currency: "USD", Amount: 1100}, // today
	}, disputed: []payments.Disputed{{
		Number: "PAY-2026-0002", Slug: "harbor-pine-dental", Customer: "Harbor & Pine Dental", Currency: "USD",
		Amount: 82400, Provider: "stripe", DisputedAt: failedAt,
	}}, lost: []payments.LostDispute{{
		Number: "PAY-2026-0001", Slug: "osprey-outfitters", Customer: "Osprey Outfitters", Currency: "USD",
		Amount: 41200, Provider: "stripe", LostOn: "2026-12-08",
	}}, notes: []payments.DisputeNote{{
		Kind: payments.NoteOver, Number: "PAY-2026-0004", Slug: "osprey-outfitters", Customer: "Osprey Outfitters",
		Currency: "USD", Amount: 15000, Provider: "stripe", At: failedAt,
	}}, clearing: []payments.Clearing{{
		Number: "PAY-2026-0003", Slug: "osprey-outfitters", Customer: "Osprey Outfitters", Currency: "USD",
		Amount: 65000, Bank: "Ledyard Bank", Last4: "3307", StartedOn: "2026-12-04",
	}}, failing: []payments.FailingInvoice{{
		Number: "INV-2026-0434", Slug: "atlas-fabrication", Customer: "Atlas Fabrication", Currency: "USD",
		Amount: 125000, State: models.AutopayRetrying, Tries: 2, Next: "2026-12-09",
	}}}
	ends := "2026-12-31"
	subs := &recurs{
		figures: subscriptions.Figures{
			Currency: "USD", Monthly: 1998200, Active: 37, AutopayCount: 19, AutopayMonthly: 1509400,
			Others: []subscriptions.Sum{{Currency: "EUR", Amount: 7900}}, Cancelled: 1, CancelledEnds: &ends,
		},
		runs: []subscriptions.Day{{On: "2026-12-10", Count: 1, Amounts: []subscriptions.Sum{{Currency: "USD", Amount: 4500}},
			Charged: 1}},
		endings: []subscriptions.Ending{{
			Subscription: models.Subscription{ID: 4, Name: "Online store hosting", CancelEndsOn: &ends},
			Customer:     models.Customer{Slug: "wildflower-florist", Name: "Wildflower Florist"},
			Owed:         &subscriptions.Owed{Number: "INV-2026-0441", Payable: 12500, RunOn: "2026-12-01"},
		}},
	}
	got, err := New(current(business()), mailer{tested: true}, team{}, b, c, waiting, noPayPal, subs, crowd{}).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Billed || b.from != "2026-01-01" || b.to != "2026-12-31" {
		t.Fatalf("billed %v, read from %s to %s", got.Billed, b.from, b.to)
	}
	if c.from != "2026-01-01" || c.to != "2026-12-09" {
		t.Fatalf("payments read from %s to %s", c.from, c.to)
	}
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 18, 0, 0, 0, 0, newYork); !c.since.Equal(want) || c.lostSince != "2026-11-18" {
		t.Fatalf("disputes read since %s, and losses since %s, want %s", c.since, c.lostSince, want)
	}
	want := Figures{
		Outstanding:      Sum{240000, 5},
		Overdue:          Sum{210000, 4},
		OldestDays:       130,
		Collected:        Sum{2000, 2},
		ByMonth:          [12]int64{0: 1000, 2: 5000, 11: 4000},
		CollectedByMonth: [12]int64{1: 700, 10: 1700, 11: 1100},
		Aging:            [5]Sum{{30000, 1}, {20000, 1}, {50000, 1}, {40000, 1}, {100000, 1}},
		Others: []Other{
			{Currency: "CAD", Outstanding: 80000, Overdue: 70000, Billed: 5000, Collected: 600},
			{Currency: "EUR", Outstanding: 5000},
			{Currency: "GBP"},
		},
		Recurring: Recurring{Monthly: 1998200, Active: 37, Autopay: 19, Others: subs.figures.Others},
	}
	if !reflect.DeepEqual(got.Figures, want) {
		t.Fatalf("figures\n%+v\nwant\n%+v", got.Figures, want)
	}
	late := []FarOverdue{
		{Owing: b.owing[0], Days: 130, Reminders: 3},
		{Owing: b.owing[1], Days: 80},
		{Owing: b.owing[2], Days: 55, Reminders: 1},
		{Owing: b.owing[3], Days: 50},
	}
	if !reflect.DeepEqual(got.Attention, Attention{
		Overdue: late, LateFees: []LateFee{{FeeAdded: b.added[0], Days: 14}}, NotSent: b.notSent,
		Disputed: c.disputed, LostDisputes: c.lost, DisputeNotes: c.notes, Cancelled: subs.endings,
		Clearing: c.clearing, Autopay: c.failing,
	}) {
		t.Fatalf("needs attention\n%+v", got.Attention)
	}
	// The fees are those of the last two weeks, today among them.
	if b.since != "2026-11-26" {
		t.Fatalf("late fees read from %s", b.since)
	}
	if !reflect.DeepEqual(got.Runs, subs.runs) || subs.days != NextRuns {
		t.Fatalf("the next runs are %+v, %d days of them asked for", got.Runs, subs.days)
	}
	if !slices.Equal(b.asked, []uint64{1, 2, 3, 4}) {
		t.Fatalf("reminders counted for %v", b.asked)
	}
}

// In January the last 30 days began last year: what came in then is
// collected lately, but in no month of this year's.
func TestHomeInJanuary(t *testing.T) {
	c := &till{came: []payments.Received{
		{ReceivedOn: "2025-12-20", Currency: "USD", Amount: 500},
		{ReceivedOn: "2026-01-02", Currency: "USD", Amount: 300},
	}}
	got, err := New(current(business()), mailer{}, team{}, &books{today: "2026-01-15", sent: true}, c, waiting, noPayPal,
		&recurs{}, crowd{}).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if c.from != "2025-12-17" || c.to != "2026-01-15" {
		t.Fatalf("payments read from %s to %s", c.from, c.to)
	}
	if f := got.Figures; f.Collected != (Sum{800, 2}) || f.CollectedByMonth != ([12]int64{0: 300}) {
		t.Fatalf("collected %+v, by month %v", f.Collected, f.CollectedByMonth)
	}
}

// Five invoices far overdue are listed, the longest overdue first, and the
// rest are counted; only those listed have their reminders counted.
func TestHomeListsFiveFarOverdue(t *testing.T) {
	b := &books{today: "2026-12-09", sent: true}
	for n := range uint64(7) {
		b.owing = append(b.owing, owed(n+1, "USD", 10000, fmt.Sprintf("2026-10-%02d", n+1)))
	}
	got, err := New(current(business()), mailer{}, team{}, b, &till{}, waiting, noPayPal, &recurs{}, crowd{}).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.Attention.Overdue); n != Listed || got.Attention.MoreOverdue != 2 ||
		got.Attention.Overdue[0].Number != "INV-2026-0001" || !slices.Equal(b.asked, []uint64{1, 2, 3, 4, 5}) {
		t.Fatalf("listed %d and %d more, counted %v", n, got.Attention.MoreOverdue, b.asked)
	}
}

// Five late fees just added are listed, the newest first, as they are read,
// and the rest are counted.
func TestHomeListsFiveLateFees(t *testing.T) {
	b := &books{today: "2026-12-09", sent: true}
	for n := range 7 {
		b.added = append(b.added, invoices.FeeAdded{
			ID: uint64(n + 1), Number: fmt.Sprintf("INV-2026-%04d", n+1), Currency: "USD", DueOn: "2026-11-01",
			Total: 2500, AddedOn: fmt.Sprintf("2026-12-%02d", 9-n),
		})
	}
	got, err := New(current(business()), mailer{}, team{}, b, &till{}, waiting, noPayPal, &recurs{}, crowd{}).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Attention; len(a.LateFees) != Listed || a.MoreLateFees != 2 ||
		a.LateFees[0].Number != "INV-2026-0001" || a.LateFees[0].Days != 38 {
		t.Fatalf("listed %+v and %d more", a.LateFees, a.MoreLateFees)
	}
}

// Five payments disputed are listed, the latest dispute first, and the rest
// are counted, and so are five whose disputes were lost, and five things
// disputes' ends told staff to look into, over the same days.
// With a time zone this server does not know, the days are UTC's.
func TestHomeListsFiveDisputed(t *testing.T) {
	c := &till{}
	for n := range 7 {
		c.disputed = append(c.disputed, payments.Disputed{
			Number: fmt.Sprintf("PAY-2026-%04d", 7-n), Currency: "USD", Amount: 10000,
			DisputedAt: time.Date(2026, 12, 8-n, 15, 0, 0, 0, time.UTC),
		})
	}
	for n := range 6 {
		c.lost = append(c.lost, payments.LostDispute{
			Number: fmt.Sprintf("PAY-2026-%04d", 16-n), Currency: "USD", Amount: 10000,
			LostOn: fmt.Sprintf("2026-12-%02d", 8-n),
		})
	}
	for n := range 8 {
		c.notes = append(c.notes, payments.DisputeNote{
			Kind: payments.NoteReversed, Number: fmt.Sprintf("PAY-2026-%04d", 28-n), Currency: "USD", Amount: 10000,
			At: time.Date(2026, 12, 8-n, 17, 0, 0, 0, time.UTC),
		})
	}
	v := business()
	v.General.TimeZone = "Nowhere/Never"
	got, err := New(current(v), mailer{}, team{}, &books{today: "2026-12-09", sent: true}, c, waiting, noPayPal,
		&recurs{}, crowd{}).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Attention; !reflect.DeepEqual(a.Disputed, c.disputed[:Listed]) || a.MoreDisputed != 2 {
		t.Fatalf("listed %+v and %d more", a.Disputed, a.MoreDisputed)
	}
	if a := got.Attention; !reflect.DeepEqual(a.LostDisputes, c.lost[:Listed]) || a.MoreLostDisputes != 1 {
		t.Fatalf("listed %+v and %d more lost", a.LostDisputes, a.MoreLostDisputes)
	}
	if a := got.Attention; !reflect.DeepEqual(a.DisputeNotes, c.notes[:Listed]) || a.MoreDisputeNotes != 3 {
		t.Fatalf("listed %+v and %d more notes", a.DisputeNotes, a.MoreDisputeNotes)
	}
	want := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
	if !c.since.Equal(want) || c.since.Location() != time.UTC || c.lostSince != "2026-11-18" ||
		!c.notesSince.Equal(want) {
		t.Fatalf("disputes read since %s, losses since %s and notes since %s, want %s", c.since, c.lostSince,
			c.notesSince, want)
	}
}

// Five subscriptions cancelled are listed, the soonest to end first, as the
// subscriptions service gives them, and the rest are counted.
func TestHomeListsFiveCancelled(t *testing.T) {
	subs := &recurs{}
	for n := range 7 {
		ends := fmt.Sprintf("2026-12-%02d", 20+n)
		subs.endings = append(subs.endings, subscriptions.Ending{
			Subscription: models.Subscription{ID: uint64(n + 1), CancelEndsOn: &ends},
		})
	}
	got, err := New(current(business()), mailer{}, team{}, &books{today: "2026-12-09", sent: true}, &till{}, waiting,
		noPayPal, subs, crowd{}).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Attention; !reflect.DeepEqual(a.Cancelled, subs.endings[:Listed]) || a.MoreCancelled != 2 {
		t.Fatalf("listed %+v and %d more", a.Cancelled, a.MoreCancelled)
	}
}

// Five bank payments clearing are listed, the earliest started first, as the
// payments service gives them, and the rest are counted.
func TestHomeListsFiveClearing(t *testing.T) {
	c := &till{}
	for n := range 7 {
		c.clearing = append(c.clearing, payments.Clearing{
			Number: fmt.Sprintf("PAY-2026-%04d", n+1), Currency: "USD", Amount: 10000, Bank: "Ledyard Bank",
			Last4: "3307", StartedOn: fmt.Sprintf("2026-12-%02d", n+1),
		})
	}
	got, err := New(current(business()), mailer{}, team{}, &books{today: "2026-12-09", sent: true}, c, waiting, noPayPal,
		&recurs{}, crowd{}).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Attention; !reflect.DeepEqual(a.Clearing, c.clearing[:Listed]) || a.MoreClearing != 2 {
		t.Fatalf("listed %+v and %d more", a.Clearing, a.MoreClearing)
	}
}

// Five invoices autopay could not charge are listed, in the order the
// payments service gives them, and the rest are counted.
func TestHomeListsFiveAutopayFailing(t *testing.T) {
	c := &till{}
	for n := range 7 {
		c.failing = append(c.failing, payments.FailingInvoice{
			Number: fmt.Sprintf("INV-2026-%04d", n+1), Currency: "USD", Amount: 10000, State: models.AutopayKeptDue,
			Tries: 4,
		})
	}
	got, err := New(current(business()), mailer{}, team{}, &books{today: "2026-12-09", sent: true}, c, waiting, noPayPal,
		&recurs{}, crowd{}).Home(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if a := got.Attention; !reflect.DeepEqual(a.Autopay, c.failing[:Listed]) || a.MoreAutopay != 2 {
		t.Fatalf("listed %+v and %d more", a.Autopay, a.MoreAutopay)
	}
}

// A question the page cannot answer is an error, not a step left undone or a
// figure of nothing.
func TestHomeWhenAQuestionCannotBeAnswered(t *testing.T) {
	billed := func(fail string) *books {
		return &books{today: "2026-12-09", sent: true, fail: fail, owing: []invoices.Owing{owed(1, "USD", 1000, "2026-10-01")}}
	}
	tests := []struct {
		name  string
		mail  Mailer
		team  Team
		books *books
		till  *till
		want  string
	}{
		{"how the last test of mail went", mailer{err: errBroken}, team{}, &books{}, nil, ""},
		{"who is on the team", mailer{tested: true}, unreadable{err: errBroken}, &books{}, nil, ""},
		{"whether anything was billed", mailer{}, team{}, billed("sent"), nil, ""},
		{"what is owed", mailer{}, team{}, billed("owing"), nil, ""},
		{"what was billed", mailer{}, team{}, billed("billed"), nil, ""},
		{"the sends not made", mailer{}, team{}, billed("not sent"), nil, ""},
		{"the late fees added", mailer{}, team{}, billed("fees added"), nil, ""},
		{"a due date of a late fee's invoice that is no day", mailer{}, team{}, &books{
			today: "2026-12-09", sent: true, added: []invoices.FeeAdded{{Number: "INV-2026-0002", DueOn: "soon"}},
		}, nil, "read INV-2026-0002's due date"},
		{"the reminders", mailer{}, team{}, billed("reminded"), nil, ""},
		{"today, which is no day", mailer{}, team{}, &books{today: "soon", sent: true}, nil, "read today's date"},
		{"a due date that is no day", mailer{}, team{}, &books{
			today: "2026-12-09", sent: true, owing: []invoices.Owing{owed(1, "USD", 1000, "soon")},
		}, nil, "read INV-2026-0001's due date"},
		{"the money that came in", mailer{}, team{}, billed(""), &till{fail: "received"}, ""},
		{"the payments disputed", mailer{}, team{}, billed(""), &till{fail: "disputed"}, ""},
		{"the disputes lost", mailer{}, team{}, billed(""), &till{fail: "lost"}, ""},
		{"what disputes left to look into", mailer{}, team{}, billed(""), &till{fail: "notes"}, ""},
		{"the bank payments clearing", mailer{}, team{}, billed(""), &till{fail: "clearing"}, ""},
		{"the invoices autopay could not charge", mailer{}, team{}, billed(""), &till{fail: "failing"}, ""},
		{"a day a payment came in that is no day", mailer{}, team{}, billed(""), &till{
			came: []payments.Received{{ReceivedOn: "soon", Currency: "USD"}},
		}, "read the day a payment came in"},
		{"a date billed that is no day", mailer{}, team{}, &books{
			today: "2026-12-09", sent: true, billed: []invoices.Billed{{IssuedOn: "soon", Currency: "USD"}},
		}, nil, "read the date of an invoice billed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.till
			if c == nil {
				c = &till{}
			}
			got, err := New(current(business()), tt.mail, tt.team, tt.books, c, waiting, noPayPal, &recurs{}, crowd{}).Home(t.Context())
			if err == nil || !reflect.DeepEqual(got, Home{}) {
				t.Fatalf("Home() = %+v, %v; want an error", got, err)
			}
			if tt.want == "" && !errors.Is(err, errBroken) || tt.want != "" && !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

// The step that brings the customers in is done once there is one, which
// the page counts; a count that cannot be made is an error, not none.
func TestHomeCountsTheCustomers(t *testing.T) {
	got, err := New(current(business()), mailer{}, team{}, &books{today: "2026-12-09"}, &till{}, waiting, noPayPal,
		&recurs{}, crowd{n: 8}).Home(t.Context())
	if err != nil || got.Setup.Customers != 8 {
		t.Fatalf("Home() = %+v, %v; want 8 customers", got.Setup, err)
	}
	got, err = New(current(business()), mailer{}, team{}, &books{today: "2026-12-09"}, &till{}, waiting, noPayPal,
		&recurs{}, crowd{fail: true}).Home(t.Context())
	if !errors.Is(err, errBroken) || !reflect.DeepEqual(got, Home{}) {
		t.Fatalf("Home() = %+v, %v; want the failure", got, err)
	}
}

// A question about the subscriptions the page cannot answer is an error too,
// not a figure of nothing or nothing to list.
func TestHomeWhenTheSubscriptionsCannotBeRead(t *testing.T) {
	tests := []struct{ name, fail string }{
		{"monthly recurring", "figures"},
		{"the next runs", "upcoming"},
		{"the subscriptions cancelled", "endings"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(current(business()), mailer{}, team{}, &books{today: "2026-12-09", sent: true}, &till{},
				waiting, noPayPal, &recurs{fail: tt.fail}, crowd{}).Home(t.Context())
			if !errors.Is(err, errBroken) || !reflect.DeepEqual(got, Home{}) {
				t.Fatalf("Home() = %+v, %v; want the failure", got, err)
			}
		})
	}
}
