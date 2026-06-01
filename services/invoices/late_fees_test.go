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

package invoices_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// feesAt are late fees as the drawing's rule has them: 1.5% of what is owed,
// at least $25.00, from 14 days after the due date, every 30 days, three at
// most, each emailed to the customer; and no reminders.
func feesAt() settings.LateFees {
	return settings.LateFees{
		AddFees: true, FeePercent: 1.5, FeeLeast: 2500, FeeAfter: 14, FeeEvery: 30, FeeMost: 3, TellCustomer: true,
	}
}

// feeing is a world whose business adds late fees as feesAt says, with a
// day's design on its price list.
func feeing(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	w.rules.v.LateFees = feesAt()
	return w
}

// addFees adds today's late fees, failing the test unless want were added
// and nothing met trouble.
func (w *world) addFees(t *testing.T, want int) {
	t.Helper()
	n, err := w.svc.AddLateFees(t.Context())
	if n != want || err != nil {
		t.Fatalf("AddLateFees = %d, %v; want %d", n, err, want)
	}
}

// feesOn are the late fees of the invoice with id, those removed among them,
// the first first.
func (w *world) feesOn(t *testing.T, id uint64) []models.LateFee {
	t.Helper()
	var out []models.LateFee
	if err := w.db.Where("invoice_id = ?", id).Order("fee_no").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// invoice is the invoice with id as it is kept now.
func (w *world) invoice(t *testing.T, id uint64) models.Invoice {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Take(&inv, id).Error; err != nil {
		t.Fatal(err)
	}
	return inv
}

// feeMails are the late fee emails queued, the first first.
func (w *world) feeMails(t *testing.T) []mailed {
	t.Helper()
	var out []mailed
	for _, m := range w.outbox(t) {
		if m.Template == mail.TemplateLateFee {
			out = append(out, m)
		}
	}
	return out
}

// on moves the clock to ten in the morning of day, where the business is.
func (w *world) on(t *testing.T, day string) {
	t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	w.clock = d.Add(15 * time.Hour)
}

// The drawing's rule is what the fee is.
var drawnRule = models.SentLateFee{Rate: 1500, Smallest: 2500, After: 14, Every: 30, Most: 3}

// An invoice sent while late fees are on, and neither it nor its customer is
// left out, keeps the rule as it stands, and its terms, unless they were
// written for it, say the rule after the terms in words. One sent while fees
// are off, or left out of them, keeps none, and its terms are as they were.
func TestSendingKeepsTheLateFeeRule(t *testing.T) {
	off := false
	tests := []struct {
		name     string
		rules    func(*settings.LateFees)
		customer func(*models.Customer)
		input    func(*invoices.Input)
		rule     *models.SentLateFee
		terms    string
	}{
		{"with fees on", nil, nil, nil, &drawnRule,
			"Payment is due within 15 days. A late fee of 1.5% a month, at least $25.00, is added from 14 days after " +
				"the due date."},
		{"as the rule was changed", func(l *settings.LateFees) { l.FeePercent, l.FeeEvery, l.FeeLeast = 2.25, 14, 0 },
			nil, nil, &models.SentLateFee{Rate: 2250, After: 14, Every: 14, Most: 3},
			"Payment is due within 15 days. A late fee of 2.25% every 14 days is added from 14 days after the due date."},
		{"with terms of its own", nil, nil, func(in *invoices.Input) { in.TermsText = "Net 15, by check." },
			&drawnRule, "Net 15, by check."},
		{"with fees off", func(l *settings.LateFees) { l.AddFees = false }, nil, nil, nil, ""},
		{"left out on the draft", nil, nil, func(in *invoices.Input) { in.LateFees = &off }, nil, ""},
		{"its customer left out", nil, func(c *models.Customer) { c.LateFeesOff = true }, nil, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := feeing(t)
			if tt.rules != nil {
				tt.rules(&w.rules.v.LateFees)
			}
			var edits []func(*models.Customer)
			if tt.customer != nil {
				edits = append(edits, tt.customer)
			}
			c := w.customer(t, "Kestrel Law", "Burlington", "VT", edits...)
			in := redesign(c)
			in.Lines = in.Lines[:1]
			if tt.input != nil {
				tt.input(&in)
			}
			s := w.send(t, w.make(t, in), "billing@kestrel.example")
			got := w.invoice(t, s.Invoice.ID)
			if rule := got.SentAs.LateFee; (rule == nil) != (tt.rule == nil) || (rule != nil && *rule != *tt.rule) {
				t.Errorf("the rule kept is %+v, want %+v", rule, tt.rule)
			}
			if got.TermsText != tt.terms || s.Invoice.TermsText != tt.terms {
				t.Errorf("the terms say %q, want %q", got.TermsText, tt.terms)
			}
		})
	}
}

// Each fee is due on its own day: the due date and the days after for the
// first, then every so many days from the last. The run adds each once, dated
// the day it is added, until the most are standing, by BillCycle on the
// trail; it raises the invoice's total, and emails the customer the fee, what
// is owed now, and when the next comes, which the last does not say.
func TestLateFeesComeAsTheRuleSays(t *testing.T) {
	w := feeing(t)
	c := w.fields(t)
	to := []string{"billing@kestrel.example", "nora@kestrel.example"}
	s := w.owing(t, c, "Hosting", "2026-11-01", to)
	early := w.owing(t, c, "Not late enough", "2026-11-25", to[:1])
	number := *s.Invoice.Number

	w.addFees(t, 1)
	w.addFees(t, 0)
	fees := w.feesOn(t, s.Invoice.ID)
	want := models.LateFee{
		ID: fees[0].ID, InvoiceID: s.Invoice.ID, FeeNo: 1, AddedOn: today, AddedAt: fees[0].AddedAt, Base: 120000,
		Rate: 1500, Smallest: 2500, Amount: 2500, Tax: 0, Taxes: []models.LateFeeTax{}, Total: 2500,
	}
	if len(fees) != 1 || said(t, fees[0]) != said(t, want) || !fees[0].AddedAt.Equal(w.clock) {
		t.Fatalf("fees %s, want %s", said(t, fees), said(t, want))
	}
	if inv := w.invoice(t, s.Invoice.ID); inv.Total != 122500 || inv.AmountFees != 2500 || inv.Balance() != 122500 ||
		!inv.UpdatedAt.Equal(w.clock) {
		t.Errorf("the invoice comes to %d, %d of it fees, updated %v", inv.Total, inv.AmountFees, inv.UpdatedAt)
	}
	if fees := w.feesOn(t, early.Invoice.ID); len(fees) != 0 {
		t.Errorf("an invoice not late enough took %d fees", len(fees))
	}
	e := w.last(t)
	if e.Actor != audit.System.Name || e.Action != invoices.ActionLateFeeAdded || *e.Customer != c.ID ||
		said(t, e.Details) != `{"added_on":"2026-12-08","amount":2500,"currency":"USD","fee_no":1,"fee_total":2500,`+
			`"number":"`+number+`","rate":1500,"smallest":2500,"tax":0,"title":"Hosting","total":122500}` {
		t.Errorf("the trail says %+v", e)
	}
	mails := w.feeMails(t)
	if len(mails) != 2 || mails[0].ToAddress != to[0] || mails[1].ToAddress != to[1] {
		t.Fatalf("emailed %d: %+v", len(mails), mails)
	}
	m := mails[0]
	if m.Subject != "Late fee added to your invoice" || m.Params["fee"] != "$25.00" ||
		m.Params["amount"] != "$1,225.00" || m.Params["due_full"] != "November 1, 2026" ||
		m.Params["next_full"] != "January 7, 2027" || m.Params["next_fee"] != "$25.00" || m.Params["number"] != number {
		t.Errorf("the email says %q: %v", m.Subject, m.Params)
	}

	// The next is due thirty days after the first was added, and the third
	// thirty after that, which is the last. The invoice not late enough is
	// voided first, so as not to be counted among them.
	if _, err := w.svc.Void(t.Context(), sam, *early.Invoice.Number, "Billed twice.", *early.Invoice.Number); err != nil {
		t.Fatal(err)
	}
	w.on(t, "2027-01-06")
	w.addFees(t, 0)
	w.on(t, "2027-01-07")
	w.addFees(t, 1)
	w.on(t, "2027-02-06")
	w.addFees(t, 1)
	w.on(t, "2027-03-08")
	w.addFees(t, 0)
	fees = w.feesOn(t, s.Invoice.ID)
	if len(fees) != 3 || fees[1].AddedOn != "2027-01-07" || fees[2].AddedOn != "2027-02-06" ||
		fees[1].Base != 120000 || fees[2].Total != 2500 {
		t.Errorf("fees %s", said(t, fees))
	}
	if inv := w.invoice(t, s.Invoice.ID); inv.Total != 127500 || inv.AmountFees != 7500 {
		t.Errorf("the invoice comes to %d, %d of it fees", inv.Total, inv.AmountFees)
	}
	mails = w.feeMails(t)
	if len(mails) != 6 || mails[2].Params["next_full"] != "February 6, 2027" || mails[4].Params["amount"] != "$1,275.00" {
		t.Fatalf("emailed %d: %v", len(mails), mails[2].Params)
	}
	if _, ok := mails[4].Params["next_full"]; ok {
		t.Errorf("the last fee's email says another comes: %v", mails[4].Params)
	}
}

// The fee is the rule's percent of what is owed less the fees standing,
// rounded half up, when that is more than the smallest; an invoice that owes
// nothing but fees takes no more. Without Tell the customer, nobody is
// emailed.
func TestALateFeeIsAPercentOfWhatIsOwed(t *testing.T) {
	w := feeing(t)
	w.rules.v.LateFees.TellCustomer = false
	c := w.fields(t)
	s := w.owing(t, c, "Ten days", "2026-11-01", []string{"billing@kestrel.example"}, func(in *invoices.Input) {
		in.Lines[0].Quantity = 10000
	})
	number := *s.Invoice.Number
	w.pay(t, c, "2026-12-01", share(number, 200100))

	w.addFees(t, 1)
	w.on(t, "2027-01-07")
	w.addFees(t, 1)
	fees := w.feesOn(t, s.Invoice.ID)
	// 1.5% of 9,999.00 is 149.985, which rounds up.
	if len(fees) != 2 || fees[0].Base != 999900 || fees[0].Amount != 14999 || fees[1].Base != 999900 ||
		fees[1].Amount != 14999 {
		t.Fatalf("fees %s", said(t, fees))
	}
	if mails := w.feeMails(t); len(mails) != 0 {
		t.Errorf("emailed %d, with Tell the customer off", len(mails))
	}

	// Paid all but the fees, it takes no more.
	w.pay(t, c, "2027-01-07", share(number, 999900))
	w.on(t, "2027-02-06")
	w.addFees(t, 0)
	if inv := w.invoice(t, s.Invoice.ID); inv.Balance() != 29998 || inv.Status != models.InvoiceDue {
		t.Errorf("the invoice owes %d, %s", inv.Balance(), inv.Status)
	}
}

// With Tax on late fees, the fee is taxed as a taxable line would be, at the
// customer's rates that day: the tax on top, or out of the fee when prices
// include it. Without, it is not taxed, whatever the customer pays on lines.
func TestATaxedLateFee(t *testing.T) {
	tests := []struct {
		name                string
		taxed, including    bool
		amount, tax, total  int64
		taxes               []models.LateFeeTax
		invoiceTotal, extra int64
	}{
		{"untaxed", false, false, 2500, 0, 2500, []models.LateFeeTax{}, 120000, 2500},
		{"taxed", true, false, 2500, 175, 2675, []models.LateFeeTax{
			{Kind: "state", Region: "VT", Rate: 6000, Amount: 150}, {Kind: "local", Region: "VT", Town: "Burlington", Rate: 1000, Amount: 25},
		}, 120000, 2675},
		{"taxed, prices with tax", true, true, 2336, 164, 2500, []models.LateFeeTax{
			{Kind: "state", Region: "VT", Rate: 6000, Amount: 140}, {Kind: "local", Region: "VT", Town: "Burlington", Rate: 1000, Amount: 24},
		}, 120000, 2500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := feeing(t)
			w.vermont(t)
			w.rules.v.Taxes.LateFees = tt.taxed
			if tt.including {
				w.rules.v.Taxes.Prices = "including_tax"
			}
			s := w.owing(t, w.fields(t), "Hosting", "2026-11-01", []string{"billing@kestrel.example"})
			w.addFees(t, 1)
			f := w.feesOn(t, s.Invoice.ID)[0]
			if f.Amount != tt.amount || f.Tax != tt.tax || f.Total != tt.total || said(t, f.Taxes) != said(t, tt.taxes) {
				t.Errorf("the fee is %d + %d = %d, %s", f.Amount, f.Tax, f.Total, said(t, f.Taxes))
			}
			if inv := w.invoice(t, s.Invoice.ID); inv.Total != tt.invoiceTotal+tt.extra || inv.AmountFees != tt.extra {
				t.Errorf("the invoice comes to %d, %d of it fees", inv.Total, inv.AmountFees)
			}
		})
	}
}

// No fee is added to an invoice the rule does not cover, or that nothing
// leaves to be chased: one sent while fees were off or left out of them, one
// whose customer was archived or left out since, one fees were turned off for
// since, one not yet late enough, one paid or void, one autopay is collecting
// or gave up on, and one a bank payment is clearing towards.
func TestNoLateFeeFor(t *testing.T) {
	off := false
	tests := []struct {
		name   string
		before func(t *testing.T, w *world)
		input  func(*invoices.Input)
		after  func(t *testing.T, w *world, s *invoices.Sent)
	}{
		{"one sent while fees were off", func(_ *testing.T, w *world) { w.rules.v.LateFees.AddFees = false }, nil,
			func(_ *testing.T, w *world, _ *invoices.Sent) { w.rules.v.LateFees.AddFees = true }},
		{"one left out", nil, func(in *invoices.Input) { in.LateFees = &off }, nil},
		{"fees turned off since", nil, nil,
			func(_ *testing.T, w *world, _ *invoices.Sent) { w.rules.v.LateFees.AddFees = false }},
		{"its customer left out since", nil, nil, func(t *testing.T, w *world, s *invoices.Sent) {
			if err := w.db.Model(&models.Customer{}).Where("id = ?", s.Invoice.CustomerID).
				Update("late_fees_off", true).Error; err != nil {
				t.Fatal(err)
			}
		}},
		{"its customer archived", nil, nil, func(t *testing.T, w *world, s *invoices.Sent) {
			if err := w.db.Model(&models.Customer{}).Where("id = ?", s.Invoice.CustomerID).
				Update("archived_at", w.clock).Error; err != nil {
				t.Fatal(err)
			}
		}},
		{"not late enough", nil, func(in *invoices.Input) { in.DueOn = "2026-11-25" }, nil},
		{"paid", nil, nil, func(t *testing.T, w *world, s *invoices.Sent) {
			w.pay(t, w.customerOf(t, &invoices.Draft{Invoice: s.Invoice}), "2026-12-07", share(*s.Invoice.Number, 120000))
		}},
		{"void", nil, nil, func(t *testing.T, w *world, s *invoices.Sent) {
			if _, err := w.svc.Void(t.Context(), sam, *s.Invoice.Number, "Billed twice.", *s.Invoice.Number); err != nil {
				t.Fatal(err)
			}
		}},
		{"a bank payment clearing", nil, nil, func(t *testing.T, w *world, s *invoices.Sent) { w.clearing(t, s, 120000) }},
		{"autopay waiting", nil, nil, func(t *testing.T, w *world, s *invoices.Sent) {
			w.autopayAt(t, s, models.AutopayWaiting)
		}},
		{"autopay with tries left", nil, nil, func(t *testing.T, w *world, s *invoices.Sent) {
			w.autopayAt(t, s, models.AutopayRetrying)
		}},
		{"uncollectible", nil, nil, func(t *testing.T, w *world, s *invoices.Sent) {
			w.autopayAt(t, s, models.AutopayUncollectible)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := feeing(t)
			if tt.before != nil {
				tt.before(t, w)
			}
			var edits []func(*invoices.Input)
			if tt.input != nil {
				edits = append(edits, tt.input)
			}
			s := w.owing(t, w.fields(t), "Hosting", "2026-11-01", []string{"billing@kestrel.example"}, edits...)
			if tt.after != nil {
				tt.after(t, w, s)
			}
			w.addFees(t, 0)
			if fees := w.feesOn(t, s.Invoice.ID); len(fees) != 0 {
				t.Errorf("fees %s", said(t, fees))
			}
		})
	}
}

// The morning's pass adds the fees first, then sends the reminders, which
// ask for what is owed with the fee. Trouble adding a fee leaves the
// reminders to go, and is said once they have.
func TestTheMorningAddsFeesThenReminds(t *testing.T) {
	w := feeing(t)
	w.rules.v.LateFees.RemindAfter = "14"
	c := w.fields(t)
	s := w.owing(t, c, "Hosting", "2026-11-24", []string{"billing@kestrel.example"})
	m, err := w.svc.MorningPass(t.Context())
	if err != nil || m != (invoices.Morning{Fees: 1, Reminded: 1}) {
		t.Fatalf("MorningPass = %+v, %v", m, err)
	}
	r := w.reminders(t)
	if len(r) != 1 || r[0].Template != mail.TemplateOverdue || r[0].Params["amount"] != "$1,225.00" {
		t.Fatalf("reminders %+v", r)
	}
	if fees := w.feesOn(t, s.Invoice.ID); len(fees) != 1 {
		t.Fatalf("fees %s", said(t, fees))
	}

	w = feeing(t)
	w.rules.v.LateFees.RemindAfter = "14"
	s = w.owing(t, w.fields(t), "Hosting", "2026-11-24", []string{"billing@kestrel.example"})
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "late_fees"})
	m, err = w.svc.MorningPass(t.Context())
	if !errors.Is(err, testsupport.ErrInjected) || m != (invoices.Morning{Reminded: 1}) {
		t.Fatalf("MorningPass = %+v, %v; want the reminder sent and the trouble said", m, err)
	}
	if fees := w.feesOn(t, s.Invoice.ID); len(fees) != 0 || len(w.reminders(t)) != 1 {
		t.Errorf("fees %s", said(t, fees))
	}
}

// quotePass stands in for the quotes' pass: it reminds of n quotes, and
// meets err, and dropErr throwing away the deposits of those that ran out.
type quotePass struct {
	n       int
	err     error
	dropErr error
}

func (q quotePass) RemindDue(context.Context) (int, error) { return q.n, q.err }

func (q quotePass) DropLapsed(context.Context) error { return q.dropErr }

// Given the quotes' pass, the morning's pass reminds of them after the
// invoices, and says how many, and throws away the deposits of those that
// ran out; trouble with either leaves the invoices' as they went, and is
// said.
func TestTheMorningRemindsOfQuotes(t *testing.T) {
	for _, tt := range []struct {
		name string
		pass quotePass
	}{
		{"two", quotePass{n: 2}},
		{"trouble", quotePass{n: 1, err: errors.New("no quotes")}},
		{"trouble with the deposits", quotePass{n: 1, dropErr: errors.New("no deposits")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := feeing(t)
			w.rules.v.LateFees.RemindAfter = "14"
			w.owing(t, w.fields(t), "Hosting", "2026-11-24", []string{"billing@kestrel.example"})
			w.svc.MorningWith(tt.pass)
			m, err := w.svc.MorningPass(t.Context())
			want := tt.pass.err
			if tt.pass.dropErr != nil {
				want = tt.pass.dropErr
			}
			if m != (invoices.Morning{Fees: 1, Reminded: 1, Quotes: tt.pass.n}) || !errors.Is(err, want) {
				t.Errorf("MorningPass = %+v, %v; want %d quotes reminded, %v", m, err, tt.pass.n, want)
			}
		})
	}
}

// Removing a fee takes it off the invoice's total and keeps it, marked
// removed by whom, with an entry on the trail by them; nobody is emailed. The
// next fee still comes when it would have, and the one removed no longer
// counts towards the most. One removed already, one the invoice never had,
// and an invoice that does not exist are refused.
func TestRemovingALateFee(t *testing.T) {
	w := feeing(t)
	w.rules.v.LateFees.FeeMost = 1
	c := w.fields(t)
	s := w.owing(t, c, "Hosting", "2026-11-01", []string{"billing@kestrel.example"})
	number := *s.Invoice.Number
	w.addFees(t, 1)
	mails := len(w.outbox(t))

	w.clock = w.clock.Add(time.Hour)
	got, err := w.svc.RemoveLateFee(t.Context(), sam, number, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Invoice.Total != 120000 || got.Invoice.AmountFees != 0 || len(got.Fees) != 0 ||
		got.History[0].Action != invoices.ActionLateFeeRemoved || got.History[1].Action != invoices.ActionLateFeeAdded {
		t.Errorf("removed, the invoice comes to %d, %d of it fees, with fees %s, and history %s", got.Invoice.Total,
			got.Invoice.AmountFees, said(t, got.Fees), said(t, got.History))
	}
	fees := w.feesOn(t, s.Invoice.ID)
	if len(fees) != 1 || fees[0].RemovedAt == nil || !fees[0].RemovedAt.Equal(w.clock) || fees[0].RemovedBy != "Sam Ortiz" ||
		fees[0].Standing() {
		t.Errorf("fees %s", said(t, fees))
	}
	if e := w.last(t); e.Actor != "Sam Ortiz" || e.Action != invoices.ActionLateFeeRemoved || e.Details["amount"] != 2500.0 ||
		e.Details["total"] != 120000.0 || e.Details["number"] != number {
		t.Errorf("the trail says %+v", e)
	}
	if n := len(w.outbox(t)); n != mails {
		t.Errorf("removing a fee emailed %d", n-mails)
	}

	for _, tt := range []struct {
		name   string
		number string
		fee    uint64
		code   apierr.Code
	}{
		{"removed already", number, 1, apierr.CodeConflict},
		{"never added", number, 2, apierr.CodeNotFound},
		{"of no invoice", "INV-2026-0999", 1, apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := w.svc.RemoveLateFee(t.Context(), sam, tt.number, tt.fee); !coded(err, tt.code) {
				t.Errorf("RemoveLateFee = %v, want %s", err, tt.code)
			}
		})
	}

	w.on(t, "2027-01-06")
	w.addFees(t, 0)
	w.on(t, "2027-01-07")
	w.addFees(t, 1)
	if fees := w.feesOn(t, s.Invoice.ID); len(fees) != 2 || fees[1].FeeNo != 2 || !fees[1].Standing() {
		t.Errorf("fees %s", said(t, fees))
	}
}

// A fee whose invoice was paid, or has a bank payment clearing towards it,
// more than it comes to without the fee is refused: the payment is refunded
// instead. Paid all but the fee, the invoice is paid once it is removed, on
// the day the last of the money came in. A void invoice's fee stays.
func TestRemovingAFeeFromWhatWasPaid(t *testing.T) {
	tests := []struct {
		name   string
		paid   int64
		day    string
		before func(t *testing.T, w *world, s *invoices.Sent)
		code   apierr.Code
		status string
		paidOn string
	}{
		{"paid more than it comes to without", 121000, "2026-12-05", nil, apierr.CodeConflict, "", ""},
		{"clearing more than it comes to without", 0, "", func(t *testing.T, w *world, s *invoices.Sent) {
			w.clearing(t, s, 121000)
		}, apierr.CodeConflict, "", ""},
		{"void", 0, "", func(t *testing.T, w *world, s *invoices.Sent) {
			if _, err := w.svc.Void(t.Context(), sam, *s.Invoice.Number, "Billed twice.", *s.Invoice.Number); err != nil {
				t.Fatal(err)
			}
		}, apierr.CodeConflict, "", ""},
		{"paid all but the fee", 120000, "2026-12-05", nil, "", models.InvoicePaid, "2026-12-05"},
		{"paid part", 60000, "2026-12-05", nil, "", models.InvoiceDue, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := feeing(t)
			c := w.fields(t)
			s := w.owing(t, c, "Hosting", "2026-11-01", []string{"billing@kestrel.example"})
			number := *s.Invoice.Number
			w.addFees(t, 1)
			if tt.paid > 0 {
				w.pay(t, c, tt.day, share(number, tt.paid))
			}
			if tt.before != nil {
				tt.before(t, w, s)
			}
			got, err := w.svc.RemoveLateFee(t.Context(), sam, number, 1)
			if tt.code != "" {
				if !coded(err, tt.code) {
					t.Fatalf("RemoveLateFee = %v, want %s", err, tt.code)
				}
				if fees := w.feesOn(t, s.Invoice.ID); !fees[0].Standing() {
					t.Errorf("a refused removal removed the fee")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Invoice.Status != tt.status || got.Invoice.PaidOn != tt.paidOn || got.Invoice.Total != 120000 {
				t.Errorf("the invoice is %s on %q, coming to %d", got.Invoice.Status, got.Invoice.PaidOn, got.Invoice.Total)
			}
		})
	}
}

// The fees standing are on the invoice wherever it is read: its page, its
// link, the portal and its PDF, those removed on none of them.
func TestTheFeesShowWhereTheInvoiceDoes(t *testing.T) {
	w := feeing(t)
	d := w.drawing()
	c := w.fields(t)
	s := w.owing(t, c, "Hosting", "2026-11-01", []string{"billing@kestrel.example"})
	number := *s.Invoice.Number
	w.addFees(t, 1)
	w.on(t, "2027-01-07")
	w.addFees(t, 1)
	if _, err := w.svc.RemoveLateFee(t.Context(), sam, number, 1); err != nil {
		t.Fatal(err)
	}

	page, err := w.svc.Sent(t.Context(), number)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := w.svc.Open(t.Context(), w.links.Token(w.linksOf(t, s.Invoice.ID)[0]))
	if err != nil {
		t.Fatal(err)
	}
	portal, err := w.svc.PortalInvoice(t.Context(), *c, number)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.PDF(t.Context(), number); err != nil {
		t.Fatal(err)
	}
	drawn := d.asked[len(d.asked)-1]
	for name, fees := range map[string][]models.LateFee{
		"page": page.Fees, "link": opened.Fees, "portal": portal.Fees, "PDF": drawn.Fees,
	} {
		if len(fees) != 1 || fees[0].FeeNo != 2 || fees[0].AddedOn != "2027-01-07" {
			t.Errorf("the %s has fees %s", name, said(t, fees))
		}
	}
}

// Each statement adding a fee or removing one, failed in turn, is an error
// that says what was being done, and leaves everything as it was: a fee is
// never added without the invoice's total, its entry and its email, nor
// removed without the total and the entry.
func TestEveryLateFeeStatementThatFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	add := func(t *testing.T, w *world, _ string) error {
		n, err := w.svc.AddLateFees(t.Context())
		if n != 0 {
			t.Errorf("AddLateFees added %d, failing", n)
		}
		return err
	}
	remove := func(t *testing.T, w *world, number string) error {
		_, err := w.svc.RemoveLateFee(t.Context(), sam, number, 1)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		call  func(t *testing.T, w *world, number string) error
		// added has a fee stand first, paid has all but it paid, and taxed
		// taxes the fee.
		added, paid, taxed bool
		says               string
	}{
		{"finding the overdue invoices", q("invoices", 0), add, false, false, false, "find the overdue invoices"},
		{"reading their fees", q("late_fees", 0), add, false, false, false, "read the invoices' late fees"},
		{"locking the invoice", q("invoices", 1), add, false, false, false, "find the invoice to add a late fee to"},
		{"finding its customer", q("customers", 0), add, false, false, false, "find the invoice's customer"},
		{"reading its fees", q("late_fees", 1), add, false, false, false, "read the invoices' late fees"},
		{"finding the tax rates", q("tax_regions", 0), add, false, false, true, "find the tax rates"},
		{"adding the fee", op(testsupport.Create, "late_fees", 0), add, false, false, false, "add the late fee"},
		{"raising the total", op(testsupport.Update, "invoices", 0), add, false, false, false,
			"add the late fee to the invoice"},
		{"writing the trail", op(testsupport.Create, "activity", 0), add, false, false, false, ""},
		{"making the email's link", op(testsupport.Create, "document_links", 0), add, false, false, false, ""},
		{"queueing the email", op(testsupport.Create, "emails", 0), add, false, false, false, ""},
		{"finding the invoice", q("invoices", 0), remove, true, false, false, "find the invoice"},
		{"finding the fee", q("late_fees", 0), remove, true, false, false, "find the late fee"},
		{"marking it removed", op(testsupport.Update, "late_fees", 0), remove, true, false, false, "remove the late fee"},
		{"finding the day it was paid", op(testsupport.Row, "payment_allocations", 0), remove, true, true, false,
			"find the day the invoice was paid"},
		{"taking it off", op(testsupport.Update, "invoices", 0), remove, true, false, false,
			"take the late fee off the invoice"},
		{"reading the invoice again", q("invoices", 1), remove, true, false, false, "read the invoice again"},
		{"writing its trail", op(testsupport.Create, "activity", 0), remove, true, false, false, ""},
		{"reading the page", q("late_fees", 1), remove, true, false, false, "read the invoices' late fees"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := feeing(t)
			if tt.taxed {
				w.vermont(t)
				w.rules.v.Taxes.LateFees = true
			}
			c := w.fields(t)
			s := w.owing(t, c, "Hosting", "2026-11-01", []string{"billing@kestrel.example"})
			number := *s.Invoice.Number
			if tt.added {
				w.addFees(t, 1)
			}
			if tt.paid {
				w.pay(t, c, "2026-12-05", share(number, 120000))
			}
			before, fees := w.snapshot(t), said(t, w.feesOn(t, s.Invoice.ID))
			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.call(t, w, number)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("a failure changed what was kept:\n%s\nwas\n%s", after, before)
			}
			if after := said(t, w.feesOn(t, s.Invoice.ID)); after != fees {
				t.Errorf("a failure changed the fees: %s, was %s", after, fees)
			}
		})
	}
}

// Each reader of an invoice reads its fees too, and fails, saying so, when
// it cannot.
func TestEveryReaderOfTheFeesThatFails(t *testing.T) {
	tests := []struct {
		name string
		read func(t *testing.T, w *world, c *models.Customer, s *invoices.Sent) error
	}{
		{"its page", func(t *testing.T, w *world, _ *models.Customer, s *invoices.Sent) error {
			_, err := w.svc.Sent(t.Context(), *s.Invoice.Number)
			return err
		}},
		{"its link", func(t *testing.T, w *world, _ *models.Customer, s *invoices.Sent) error {
			_, err := w.svc.Open(t.Context(), w.links.Token(w.linksOf(t, s.Invoice.ID)[0]))
			return err
		}},
		{"the portal", func(t *testing.T, w *world, c *models.Customer, s *invoices.Sent) error {
			_, err := w.svc.PortalInvoice(t.Context(), *c, *s.Invoice.Number)
			return err
		}},
		{"its PDF", func(t *testing.T, w *world, _ *models.Customer, s *invoices.Sent) error {
			_, err := w.svc.PDF(t.Context(), *s.Invoice.Number)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := feeing(t)
			c := w.fields(t)
			s := w.owing(t, c, "Hosting", "2026-11-01", []string{"billing@kestrel.example"})
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "late_fees"})
			if err := tt.read(t, w, c, s); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), "read the invoices' late fees") {
				t.Fatalf("got %v, want the failure, saying so", err)
			}
		})
	}
}

// A run stopped while it adds the fees stops there, and says so; the fee it
// was adding is not added, nor the next looked at.
func TestAStoppedRunStops(t *testing.T) {
	w := feeing(t)
	c := w.fields(t)
	w.owing(t, c, "Hosting", "2026-11-01", []string{"billing@kestrel.example"})
	w.owing(t, c, "Support", "2026-11-02", []string{"billing@kestrel.example"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// The server stops once the first fee is in.
	if err := w.db.Callback().Create().After("gorm:create").Register("stop-the-server", func(tx *gorm.DB) {
		if tx.Statement.Table == "late_fees" {
			cancel()
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.db.Callback().Create().Remove("stop-the-server") })
	n, err := w.svc.AddLateFees(ctx)
	if n != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("AddLateFees = %d, %v; want it stopped", n, err)
	}
}

// A draft is in late fees unless the editor leaves it out, from the start or
// later; a save that says nothing of it leaves it as it is, and one that
// changes only that is a change.
func TestADraftLeftOutOfLateFees(t *testing.T) {
	w := feeing(t)
	c := w.kestrel(t)
	on, off := true, false
	if d := w.make(t, redesign(c)); d.Invoice.LateFeesOff {
		t.Fatalf("made with nothing said = %+v, want it in late fees", d.Invoice)
	}
	in := redesign(c)
	in.LateFees = &off
	d := w.make(t, in)
	if !d.Invoice.LateFeesOff {
		t.Fatalf("made left out = %+v", d.Invoice)
	}
	before := w.snapshot(t)
	got, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, redesign(c))
	if err != nil || !got.Invoice.LateFeesOff {
		t.Fatalf("saved saying nothing of it = %+v, %v; want it left out still", got, err)
	}
	if w.snapshot(t) != before {
		t.Error("a save that changed nothing wrote")
	}
	in.LateFees = &on
	if got, err = w.svc.Change(t.Context(), sam, d.Invoice.ID, in); err != nil || got.Invoice.LateFeesOff {
		t.Fatalf("put back = %+v, %v", got, err)
	}
	if w.snapshot(t) == before {
		t.Error("putting it back wrote nothing")
	}
}
