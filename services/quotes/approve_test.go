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

package quotes_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// yes is Gerald Park's yes to a quote as first sent, by email, today.
var yes = quotes.Approval{By: "Gerald Park", How: models.QuoteGivenEmail, On: today, Version: 1}

// offered is a quote of store's for c sent to its owner, approving which
// does what edit makes it do.
func (w *world) offered(t *testing.T, c models.Customer, edit func(*quotes.Input)) models.Quote {
	t.Helper()
	in := store(c)
	if edit != nil {
		edit(&in)
	}
	q := w.create(t, w.as("sam"), in).Quote
	w.sent(t, q.Number, "owner@"+c.Slug+".example")
	return w.fresh(t, q.Number)
}

// approve approves the quote numbered number for its customer as Sam,
// failing the test if it cannot.
func (w *world) approve(t *testing.T, number string, a quotes.Approval) *quotes.Page {
	t.Helper()
	p, err := w.svc.Approve(t.Context(), w.as("sam"), number, a)
	if err != nil {
		t.Fatalf("Approve(%s) = %v", number, err)
	}
	return p
}

// scheduled are the sends scheduled of the invoice with id.
func (w *world) scheduled(t *testing.T, id uint64) []models.ScheduledSend {
	t.Helper()
	var out []models.ScheduledSend
	if err := w.db.Where("invoice_id = ?", id).Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// subscriptionLines are the lines of the subscription with id, in order, as
// "description amount quote", the quote's ID or 0, then the run it starts
// from, if it has one, and whether it is billed once.
func (w *world) subscriptionLines(t *testing.T, id uint64) []string {
	t.Helper()
	var rows []models.SubscriptionLine
	if err := w.db.Where("subscription_id = ?", id).Order("line_no").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(rows))
	for _, l := range rows {
		quote := uint64(0)
		if l.QuoteID != nil {
			quote = *l.QuoteID
		}
		line := fmt.Sprintf("%d %s %d %d", l.LineNo, l.Description, l.Amount, quote)
		if l.StartsOn != nil {
			line += " from " + *l.StartsOn
		}
		if l.Once {
			line += " once"
		}
		out = append(out, line)
	}
	return out
}

// entry is the last entry of the trail with action, its details read.
func (w *world) entry(t *testing.T, action string) (models.Activity, map[string]any) {
	t.Helper()
	var a models.Activity
	if err := w.db.Where("action = ?", action).Order("id DESC").Take(&a).Error; err != nil {
		t.Fatalf("no %s entry: %v", action, err)
	}
	var ds map[string]any
	if err := json.Unmarshal([]byte(a.Details), &ds); err != nil {
		t.Fatal(err)
	}
	return a, ds
}

// Approved for its customer, a quote asking for a deposit and to join a
// subscription sends the deposit, dated the day it is approved, as
// BillCycle at once, and adds the monthly line to the subscription from its
// next run, telling the customer what it now bills.
func TestApprovingAQuoteSendsItsDepositAndGrowsTheSubscription(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	care := w.subscription(t, c, "Website care", nil)
	q := w.offered(t, c, func(in *quotes.Input) {
		in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25
		in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, care.ID
	})
	w.clock = now.Add(24 * time.Hour)
	p := w.approve(t, q.Number, quotes.Approval{By: " Gerald Park ", How: models.QuoteGivenPhone, On: "2026-12-09",
		Version: 1})

	if p.Quote.Status != models.QuoteApproved || p.Quote.SubscriptionID == nil || *p.Quote.SubscriptionID != care.ID {
		t.Fatalf("quote = %+v, want approved, still naming the subscription", p.Quote)
	}
	d := p.Decision
	if d == nil || d.Answer != models.QuoteApproved || d.Version != 1 || d.ByName != "Gerald Park" ||
		d.Through != models.QuoteThroughStaff || d.GivenAs != models.QuoteGivenPhone || d.GivenOn != "2026-12-09" ||
		!d.DecidedAt.Equal(w.clock) || d.RecordedBy != "Sam Ortiz" || d.RecordedByID == nil ||
		*d.RecordedByID != w.team["sam"].ID {
		t.Fatalf("decision = %+v", d)
	}
	if len(p.Invoices) != 1 {
		t.Fatalf("invoices started = %+v, want the deposit", p.Invoices)
	}
	dep := p.Invoices[0]
	if dep.QuotePart != models.QuotePartDeposit || dep.Total != 97504 || dep.IssuedOn != "2026-12-09" ||
		dep.DueOn != "2026-12-09" || dep.IsDraft() || dep.Number == nil || *dep.Number != "INV-2026-0001" {
		t.Fatalf("deposit = %+v, want 975.04 sent as INV-2026-0001, dated and due today", dep)
	}
	if e, _ := w.entry(t, invoices.ActionSent); e.ActorName != "BillCycle" {
		t.Fatalf("sent by %q, want BillCycle, the quote being approved", e.ActorName)
	}
	if p.Joins == nil || p.Joins.Subscription.Amount != 110000 || p.Joins.Subscription.Monthly != 110000 {
		t.Fatalf("joins = %+v, want 1,100.00 a month", p.Joins)
	}
	// The quote's line starts from the subscription's next run, the first
	// after the approval.
	want := []string{"1 Website care 95000 0", fmt.Sprintf("2 Hosting 15000 %d from 2027-01-01", q.ID)}
	if got := w.subscriptionLines(t, care.ID); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	_, ds := w.entry(t, "subscriptions.changed")
	if ds["quote"] != q.Number || ds["amount_before"] != float64(95000) || ds["amount"] != float64(110000) {
		t.Fatalf("subscription's entry = %v", ds)
	}
	a, ds := w.entry(t, quotes.ActionApprovedFor)
	if a.ActorName != "Sam Ortiz" || ds["number"] != q.Number || ds["by"] != "Gerald Park" || ds["how"] != "phone" ||
		ds["on"] != "2026-12-09" || ds["version"] != float64(1) || ds["deposit"] != float64(97504) ||
		ds["subscription"] != "Website care" || ds["subscription_made"] != false {
		t.Fatalf("approval's entry = %s %v", a.ActorName, ds)
	}
	var amount, invoice *mailed
	for _, m := range w.outbox(t) {
		switch m.Template {
		case "subscription_amount":
			amount = &m
		case "invoice":
			invoice = &m
		}
	}
	if amount == nil || amount.ToAddress != "northwind-cycles@example.com" || invoice == nil ||
		invoice.ToAddress != "northwind-cycles@example.com" {
		t.Fatalf("outbox = %+v, want the deposit sent and the new amount told, to where their invoices go",
			w.outbox(t))
	}
}

// Approved, a quote invoicing all it bills once sends an invoice for it, by
// the customer's terms and taxed as it is approved, and starts a
// subscription of its own on the first 1st after.
func TestApprovingAQuoteInvoicesAllOfItAndStartsASubscription(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, nil)
	w.clock = now.Add(24 * time.Hour)
	p := w.approve(t, q.Number, quotes.Approval{By: "Gerald Park", How: models.QuoteGivenInPerson, On: today,
		Version: 1})

	if len(p.Invoices) != 1 {
		t.Fatalf("invoices started = %+v, want the one-time part", p.Invoices)
	}
	inv := p.Invoices[0]
	if inv.QuotePart != models.QuotePartOneTime || inv.Title != "Online store" || inv.IssuedOn != "2026-12-09" ||
		inv.DueOn != "2027-01-08" || inv.TermsDays != 30 || inv.Total != q.Total || inv.Note != "" ||
		inv.SubscriptionID != nil || inv.CreatedBy != "BillCycle" || inv.IsDraft() {
		t.Fatalf("invoice = %+v, want all 3,900.15 of it sent, due in 30 days", inv)
	}
	var once []models.InvoiceLine
	if err := w.db.Where("invoice_id = ?", inv.ID).Order("line_no").Find(&once).Error; err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range once {
		lines = append(lines, fmt.Sprintf("%d %s %d", l.LineNo, l.Description, l.Amount))
	}
	if got := strings.Join(lines, "|"); got != "1 Web development 405000|2 Launch discount -40500" {
		t.Fatalf("lines = %s, want what it bills once", got)
	}
	_, ds := w.entry(t, invoices.ActionDraftMade)
	if ds["quote"] != q.Number || ds["subscription"] != nil {
		t.Fatalf("draft's entry = %v, want it made by the quote", ds)
	}

	if p.Joins == nil {
		t.Fatal("no subscription started")
	}
	sub := p.Joins.Subscription
	if sub.Name != "Hosting" || sub.Status != models.SubscriptionScheduled || sub.EveryCount != 1 ||
		sub.EveryUnit != models.EveryMonths || sub.OnDay != 1 || sub.StartsOn != "2027-01-01" ||
		*sub.NextRunOn != "2027-01-01" || sub.TermsDays != 30 || !sub.SendItself || sub.ChargeItself ||
		sub.Amount != 15000 || sub.Monthly != 15000 || sub.QuoteID == nil || *sub.QuoteID != q.ID ||
		sub.Currency != "USD" || sub.CreatedBy != "Sam Ortiz" {
		t.Fatalf("subscription = %+v", sub)
	}
	if *p.Quote.SubscriptionID != sub.ID {
		t.Fatalf("quote names subscription %d, want %d", *p.Quote.SubscriptionID, sub.ID)
	}
	if got := w.subscriptionLines(t, sub.ID); len(got) != 1 || got[0] != fmt.Sprintf("1 Hosting 15000 %d", q.ID) {
		t.Fatalf("lines = %q", got)
	}
	_, ds = w.entry(t, "subscriptions.made")
	if ds["quote"] != q.Number || ds["name"] != "Hosting" {
		t.Fatalf("subscription's entry = %v", ds)
	}
	_, ds = w.entry(t, quotes.ActionApprovedFor)
	if ds["invoiced"] != float64(q.Total) || ds["subscription_made"] != true || ds["deposit"] != nil {
		t.Fatalf("approval's entry = %v", ds)
	}
	var e models.Email
	if err := w.db.Where("template = ?", "invoice").Take(&e).Error; err != nil || e.Subject == "Your December invoice" {
		t.Fatalf("email = %+v, %v; want the invoice's own subject", e, err)
	}
}

// A quote that leaves what it bills once to be invoiced later invoices
// nothing; a subscription of its own charges itself while its customer's
// autopay is on, and one approved on the 1st starts on the next.
func TestApprovingAQuoteThatInvoicesLater(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	if err := w.db.Model(&c).Update("autopay", models.AutopayOn).Error; err != nil {
		t.Fatal(err)
	}
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs = models.QuoteOnceLater })
	w.clock = time.Date(2027, 1, 1, 15, 0, 0, 0, time.UTC)
	p := w.approve(t, q.Number, quotes.Approval{By: "Gerald Park", How: models.QuoteGivenPaper, On: "2027-01-01",
		Version: 1})
	if len(p.Invoices) != 0 {
		t.Fatalf("invoices started = %+v, want none", p.Invoices)
	}
	if sub := p.Joins.Subscription; !sub.ChargeItself || sub.StartsOn != "2027-02-01" {
		t.Fatalf("subscription = %+v, want it charging itself from February 1", sub)
	}
	_, ds := w.entry(t, quotes.ActionApprovedFor)
	if ds["invoiced"] != nil || ds["deposit"] != nil {
		t.Fatalf("approval's entry = %v, want nothing invoiced", ds)
	}
}

// A quote that bills nothing every month starts no subscription, and one
// whose subscription can no longer take its monthly lines starts its own in
// its place: the customer's yes stands either way.
func TestApprovingAQuoteWhoseSubscriptionEnded(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	care := w.subscription(t, c, "Website care", nil)
	q := w.offered(t, c, func(in *quotes.Input) {
		in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, care.ID
	})
	if err := w.db.Model(&care).Updates(map[string]any{"status": models.SubscriptionEnded, "next_run_on": nil}).
		Error; err != nil {
		t.Fatal(err)
	}
	p := w.approve(t, q.Number, yes)
	if p.Joins == nil || p.Joins.Subscription.ID == care.ID || p.Joins.Subscription.Name != "Hosting" {
		t.Fatalf("joins = %+v, want one of its own", p.Joins)
	}
	if got := w.subscriptionLines(t, care.ID); len(got) != 1 {
		t.Fatalf("the ended one's lines = %q, want them as they were", got)
	}
	_, ds := w.entry(t, quotes.ActionApprovedFor)
	if ds["subscription_made"] != true || ds["subscription"] != "Hosting" {
		t.Fatalf("approval's entry = %v", ds)
	}

	// One whose lines and the quote's are more than an invoice may bill
	// gives way too.
	full := w.subscription(t, c, "Managed IT", nil)
	more := make([]models.SubscriptionLine, 0, 199)
	for i := range 199 {
		more = append(more, models.SubscriptionLine{
			SubscriptionID: full.ID, LineNo: i + 2, Kind: models.LineItem, Description: "Seat", Quantity: 1000,
		})
	}
	if err := w.db.Create(&more).Error; err != nil {
		t.Fatal(err)
	}
	q = w.offered(t, c, func(in *quotes.Input) {
		in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, full.ID
	})
	p = w.approve(t, q.Number, yes)
	if p.Joins.Subscription.ID == full.ID || len(w.subscriptionLines(t, full.ID)) != 200 {
		t.Fatalf("joins = %+v, want one of its own", p.Joins.Subscription)
	}

	once := w.offered(t, c, func(in *quotes.Input) { in.Lines = in.Lines[:2] })
	p = w.approve(t, once.Number, yes)
	if p.Joins != nil || p.Quote.SubscriptionID != nil {
		t.Fatalf("joins = %+v, want none for a quote billing nothing monthly", p.Joins)
	}
}

// A monthly line that comes to nothing joins a subscription without telling
// the customer of a new amount, as it bills what it did.
func TestApprovingAQuoteThatAddsNothingAMonth(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	care := w.subscription(t, c, "Website care", nil)
	q := w.offered(t, c, func(in *quotes.Input) {
		in.Lines[2].Description, in.Lines[2].UnitPrice = "Backups, included", 0
		in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, care.ID
	})
	p := w.approve(t, q.Number, yes)
	if p.Joins.Subscription.ID != care.ID || p.Joins.Subscription.Amount != 95000 {
		t.Fatalf("joins = %+v, want it billing what it did", p.Joins.Subscription)
	}
	for _, m := range w.outbox(t) {
		if m.Template == "subscription_amount" {
			t.Fatalf("told them a new amount: %+v", m)
		}
	}
}

// Approving is refused, changing nothing, but for a quote waiting on its
// customer as it was last sent, with who said yes, how and when, and while
// its customer is on the lists, billed in its currency.
func TestApprovingAQuoteIsRefused(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25 })
	draft := w.create(t, w.as("sam"), store(c)).Quote
	with := func(edit func(*quotes.Approval)) quotes.Approval {
		a := yes
		edit(&a)
		return a
	}
	tests := []struct {
		name   string
		number string
		a      quotes.Approval
		before func(t *testing.T)
		code   apierr.Code
		want   string
	}{
		{"nobody named", q.Number, with(func(a *quotes.Approval) { a.By = "  " }), nil, apierr.CodeValidation,
			"Say who approved it."},
		{"a name too long", q.Number, with(func(a *quotes.Approval) { a.By = strings.Repeat("n", 256) }), nil,
			apierr.CodeValidation, "A name is 255 characters at most."},
		{"no way it was given", q.Number, with(func(a *quotes.Approval) { a.How = "fax" }), nil,
			apierr.CodeValidation, "Say how they approved it: by phone, by email, in person or on paper."},
		{"no day", q.Number, with(func(a *quotes.Approval) { a.On = "Tuesday" }), nil, apierr.CodeValidation,
			"Say the day they approved it."},
		{"a day to come", q.Number, with(func(a *quotes.Approval) { a.On = "2026-12-09" }), nil,
			apierr.CodeValidation, "They approved it today or before."},
		{"a day before it was sent", q.Number, with(func(a *quotes.Approval) { a.On = "2026-12-07" }), nil,
			apierr.CodeValidation, "It was sent on December 8, 2026: they approved it that day or after."},
		{"a version sent before", q.Number, with(func(a *quotes.Approval) { a.Version = 0 }), nil,
			apierr.CodeConflict, q.Number + " was sent again since this page was opened: read it again before " +
				"approving it."},
		{"a draft", draft.Number, yes, nil, apierr.CodeConflict, draft.Number + " has not been sent: send it, and it " +
			"can be approved."},
		{"one that ran out", q.Number, yes, func(t *testing.T) { w.stood(t, q.Number, models.QuotePending, "2026-12-07") },
			apierr.CodeConflict, q.Number + " ran out on December 7, 2026: extend it and send it again, and it can " +
				"be approved."},
		{"one declined", q.Number, yes, func(t *testing.T) { w.stood(t, q.Number, models.QuoteDeclined, q.ValidUntil) },
			apierr.CodeConflict, q.Number + " was declined: copy it into a new quote to offer the work again."},
		{"a customer archived", q.Number, yes, func(t *testing.T) {
			if err := w.db.Model(&c).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
		}, apierr.CodeConflict, "Northwind Cycles is archived: bring them back to approve their quote."},
		{"a customer billed in another currency", q.Number, yes, func(t *testing.T) {
			if err := w.db.Model(&c).Update("currency", "CAD").Error; err != nil {
				t.Fatal(err)
			}
		}, apierr.CodeConflict, "Northwind Cycles is billed in CAD now, and " + q.Number + " is in USD: copy it into " +
			"a new quote."},
		{"no such quote", "QUO-2026-0404", yes, nil, apierr.CodeNotFound, "There is no quote QUO-2026-0404."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w.stood(t, q.Number, models.QuotePending, q.ValidUntil)
			if err := w.db.Model(&c).Updates(map[string]any{"archived_at": nil, "currency": "USD"}).Error; err != nil {
				t.Fatal(err)
			}
			if tt.before != nil {
				tt.before(t)
			}
			_, err := w.svc.Approve(t.Context(), w.as("sam"), tt.number, tt.a)
			e, ok := apierr.As(err)
			if !ok || e.Code != tt.code || e.Message != tt.want {
				t.Fatalf("Approve = %v, want %s %q", err, tt.code, tt.want)
			}
			var decisions, sends int64
			w.db.Model(&models.QuoteDecision{}).Count(&decisions)
			w.db.Model(&models.ScheduledSend{}).Count(&sends)
			if decisions != 0 || sends != 0 || w.depositRow(t, q.ID).IssuedOn != today {
				t.Fatalf("%d decisions, %d sends kept, want nothing changed", decisions, sends)
			}
		})
	}
	// Once approved, it is approved: a second yes is refused.
	w.stood(t, q.Number, models.QuotePending, q.ValidUntil)
	w.approve(t, q.Number, yes)
	_, err := w.svc.Approve(t.Context(), w.as("sam"), q.Number, yes)
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict || e.Message != q.Number+" was approved already." {
		t.Fatalf("approving again = %v", err)
	}
}

// When the database fails as a quote is approved, nothing of it is kept:
// neither the decision, nor what it would have started.
func TestWhenTheDatabaseFailsOnAnApproval(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	care := w.subscription(t, c, "Website care", nil)
	grows := w.offered(t, c, func(in *quotes.Input) {
		in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25
		in.MonthlyAs, in.Subscription = models.QuoteMonthlyAdd, care.ID
	})
	starts := w.offered(t, c, nil)
	// A day on, the deposit is dated again as it is sent.
	w.clock = now.Add(24 * time.Hour)
	tests := []struct {
		name  string
		quote models.Quote
		fault testsupport.Fault
		want  string
	}{
		{"locking it", grows, testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, "find quote"},
		{"finding its customer", grows, testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the quote's customer"},
		{"reading its lines", grows, testsupport.Fault{Op: testsupport.Query, Table: "quote_lines"},
			"read the quote's lines"},
		{"keeping the decision", grows, testsupport.Fault{Op: testsupport.Create, Table: "quote_decisions"},
			"keep the quote's approval"},
		{"dating the deposit", grows, testsupport.Fault{Op: testsupport.Update, Table: "invoices"},
			"keep the quote's deposit"},
		{"finding the deposit to send", grows, testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1},
			"find the quote's deposit"},
		{"scheduling the deposit", grows, testsupport.Fault{Op: testsupport.Create, Table: "scheduled_sends"},
			"schedule the run's invoice to be sent"},
		{"making the invoice", starts, testsupport.Fault{Op: testsupport.Create, Table: "invoices"},
			"make the run's invoice"},
		{"locking the subscription", grows, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			"find the subscription"},
		{"reading its lines", grows, testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"},
			"read the subscription's lines"},
		{"growing it", grows, testsupport.Fault{Op: testsupport.Update, Table: "subscriptions"},
			"add the quote's lines to the subscription"},
		{"adding its lines", grows, testsupport.Fault{Op: testsupport.Create, Table: "subscription_lines"},
			"write the quote's lines to the subscription"},
		{"telling them", grows, testsupport.Fault{Op: testsupport.Create, Table: "emails"}, "queue"},
		{"starting one", starts, testsupport.Fault{Op: testsupport.Create, Table: "subscriptions"},
			"start the quote's subscription"},
		{"adding its own lines", starts, testsupport.Fault{Op: testsupport.Create, Table: "subscription_lines"},
			"write the quote's lines to the subscription"},
		{"recording the one it starts", starts, testsupport.Fault{Op: testsupport.Create, Table: "activity", After: 1},
			"record"},
		{"approving it", grows, testsupport.Fault{Op: testsupport.Update, Table: "quotes"}, "approve the quote"},
		{"recording it", grows, testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record"},
		{"reading the approval back", grows, testsupport.Fault{Op: testsupport.Query, Table: "quote_decisions"},
			"read the quote's answer"},
		{"reading what it started", grows, testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 2},
			"read the invoices the quote started"},
		{"reading the invites since", grows, testsupport.Fault{Op: testsupport.Query, Table: "activity", After: 1},
			"read the portal invites since the quote was approved"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			readsBack := strings.HasPrefix(tt.name, "reading") && tt.name != "reading its lines"
			// The fault is lifted as the inner test ends, before what was
			// kept is read.
			t.Run("fails", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				if readsBack {
					// The deposit is left to the scheduled sends, so that
					// the approval can be made again once it is reopened:
					// its send fails clearing what it was scheduled by,
					// while the page can still read which drafts wait.
					testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Delete, Table: "scheduled_sends"})
				}
				_, err := w.svc.Approve(t.Context(), w.as("sam"), tt.quote.Number, yes)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("got %v, want the failure to %s", err, tt.want)
				}
				if _, ok := apierr.As(err); ok {
					t.Fatalf("got %v, want a failure of the server's", err)
				}
			})
			if readsBack {
				// The approval was kept; what failed is reading it back.
				w.reopen(t, tt.quote)
				return
			}
			var decisions, sends, made int64
			w.db.Model(&models.QuoteDecision{}).Count(&decisions)
			w.db.Model(&models.ScheduledSend{}).Count(&sends)
			w.db.Model(&models.Subscription{}).Count(&made)
			if decisions != 0 || sends != 0 || made != 1 || w.fresh(t, tt.quote.Number).Status != models.QuotePending ||
				len(w.subscriptionLines(t, care.ID)) != 1 {
				t.Fatalf("%d decisions, %d sends, %d subscriptions kept, want nothing changed", decisions, sends, made)
			}
		})
	}
}

// reopen puts q back as it was sent, waiting on its customer, with what its
// approval started undone, for the next case.
func (w *world) reopen(t *testing.T, q models.Quote) {
	t.Helper()
	for _, step := range []error{
		w.db.Where("quote_id = ?", q.ID).Delete(&models.QuoteDecision{}).Error,
		w.db.Where("1 = 1").Delete(&models.ScheduledSend{}).Error,
		w.db.Where("quote_id IS NOT NULL").Delete(&models.SubscriptionLine{}).Error,
		w.db.Where("quote_id IS NOT NULL").Delete(&models.Subscription{}).Error,
		w.db.Model(&models.Subscription{}).Where("1 = 1").Updates(map[string]any{"amount": 95000, "monthly": 95000}).Error,
		w.db.Model(&models.Quote{}).Where("id = ?", q.ID).Updates(map[string]any{
			"status": models.QuotePending, "subscription_id": q.SubscriptionID,
		}).Error,
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
}

// An invoice the approval made that cannot be sent at once waits for the
// scheduled sends' next look, which sends it; the approval stands.
func TestAnInvoiceTheApprovalCannotSendAtOnce(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, func(in *quotes.Input) { in.OneTimeAs, in.DepositPercent = models.QuoteOnceDeposit, 25 })
	var dep models.Invoice
	t.Run("sending fails", func(t *testing.T) {
		// The send fails clearing the deposit's scheduled send, and is
		// undone; the page the approval returns still reads the sends.
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Delete, Table: "scheduled_sends"})
		p := w.approve(t, q.Number, yes)
		if p.Quote.Status != models.QuoteApproved || len(p.Invoices) != 1 || !p.Invoices[0].IsDraft() {
			t.Fatalf("approved %s with %+v, want the deposit waiting to be sent", p.Quote.Status, p.Invoices)
		}
		dep = p.Invoices[0]
		if !slices.Equal(p.Scheduled, []uint64{dep.ID}) {
			t.Fatalf("scheduled = %v, want the deposit waiting for its send", p.Scheduled)
		}
	})
	if sends := w.scheduled(t, dep.ID); len(sends) != 1 || !sends[0].SendAt.Equal(now) {
		t.Fatalf("scheduled = %+v, want it due now", sends)
	}
	if n, err := w.bills.SendDue(t.Context()); err != nil || n != 1 {
		t.Fatalf("SendDue = %d, %v; want the deposit sent", n, err)
	}
	var sent models.Invoice
	if err := w.db.Take(&sent, dep.ID).Error; err != nil || sent.IsDraft() {
		t.Fatalf("deposit = %+v, %v; want it sent", sent, err)
	}
}

// An approved quote's page says where each portal invite sent since stands:
// once whoever it went to has signed in to the portal, it has done its
// work. Their people that cannot be read is the server's failure.
func TestAnApprovedQuotesInvitesSayWhoSignedIn(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, nil)
	approved := w.approve(t, q.Number, yes)
	invite := models.Activity{
		OccurredAt: approved.Decision.DecidedAt.Add(time.Minute), ActorKind: models.ActorStaff,
		ActorName: "Sam Ortiz", Action: portal.ActionInvited, CustomerID: &c.ID,
		Details:     `{"contact":"Gerald Park","to":"NORTHWIND-CYCLES@example.com"}`,
		SubjectKind: models.SubjectCustomer, SubjectID: &c.ID,
	}
	if err := w.db.Create(&invite).Error; err != nil {
		t.Fatal(err)
	}
	signedIn := func() []string {
		t.Helper()
		p, err := w.svc.Page(t.Context(), q.Number)
		if err != nil || len(p.Invites) != 1 {
			t.Fatalf("Page = %+v, %v; want the invite", p, err)
		}
		return p.SignedIn
	}
	if got := signedIn(); len(got) != 0 {
		t.Errorf("before the contact signs in, signed in = %v, want nobody", got)
	}
	if err := w.db.Model(&models.Membership{}).Where("customer_id = ?", c.ID).
		Update("visited_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if got := signedIn(); !slices.Equal(got, []string{c.Email}) {
		t.Errorf("once the contact signed in, signed in = %v, want %s", got, c.Email)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "customer_people"})
	_, err := w.svc.Page(t.Context(), q.Number)
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "read the customers' people") {
		t.Fatalf("got %v, want the failure to read their people", err)
	}
	if _, ok := apierr.As(err); ok {
		t.Errorf("the failure %v reads as the client's fault", err)
	}
}

// A quote approved before approvals were kept has no record of one, and
// nothing listed as started by it.
func TestAQuoteApprovedWithoutARecord(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, nil)
	w.stood(t, q.Number, models.QuoteApproved, q.ValidUntil)
	p, err := w.svc.Page(t.Context(), q.Number)
	if err != nil || p.Decision != nil || p.Invoices != nil || p.Invites != nil {
		t.Fatalf("Page = %+v, %v; want no approval", p, err)
	}
}
