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

package imports

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/quotes"
)

// quote is a quote of the file, checked, as it will be written: the row,
// its customer, its lines, with the product each names by the file's id,
// its taxes, and its answer once it has one.
type quote struct {
	file     *importfile.Quote
	customer *customer
	row      models.Quote
	lines    []models.QuoteLine
	products []string
	taxes    []models.QuoteTax
	decision *models.QuoteDecision
	values   []value
}

// checkQuotes works out each quote as it will be written, its lines and
// taxes as the file gives them, never worked out again, and notes what
// stops the import: sums that do not add up, a number another quote has, a
// status its sending or its answer disagrees with, a currency other than
// its customer's, a part out of what the editor allows.
//
// A quote the morning's pass would remind its customer of now, its
// reminder's day come on the day of the import or before, is taken as
// reminded at the import: the pass catches a missed day up, and the system
// the quote came from had its day to remind them.
func (w *work) checkQuotes() {
	numbers := map[string]*importfile.Quote{}
	zone := zoneOf(w.v)
	for i := range w.file.Quotes {
		f := &w.file.Quotes[i]
		bad := func(format string, args ...any) { w.problem("quotes", f.At, f.ID, format, args...) }
		c := w.customerByID[f.Customer]
		q := &quote{file: f, customer: c, row: models.Quote{
			Number: f.Number, Status: f.Status, Title: oneLine(f.Title), IssuedOn: f.IssuedOn,
			ValidUntil: f.ValidUntil, Currency: f.Currency, SendTo: []string{}, Note: strings.TrimSpace(f.Note),
			PreparedByID: w.user(f.PreparedBy).id, CreatedBy: w.user(f.CreatedBy).name,
			CreatedAt: instant(f.CreatedAt, w.now), UpdatedAt: w.now, SentAt: instantOrNil(f.SentAt),
			ViewedAt: instantOrNil(f.ViewedAt), OneTimeAs: f.OneTimeAs, MonthlyAs: f.MonthlyAs,
		}}
		r := &q.row
		if r.OneTimeAs == "" {
			r.OneTimeAs = models.QuoteOnceInvoice
		}
		if r.MonthlyAs == "" {
			r.MonthlyAs = models.QuoteMonthlyOwn
		}
		// Numbers are told apart without regard to case, as some engines'
		// unique indexes are.
		key := strings.ToLower(f.Number)
		if first, ok := numbers[key]; ok {
			bad("its number is that of %s, on line %d: each quote's number is its own.", first.ID, first.At)
		} else {
			numbers[key] = f
		}
		if len(f.SendTo) > 0 {
			r.SendTo = sendTo(f.SendTo, "")
		}
		if len(r.SendTo) > models.MaxSendTo {
			bad("send_to has %d addresses, and quotes go to %d at most.", len(r.SendTo), models.MaxSendTo)
		}
		if f.Status != models.QuoteDraft {
			// Sent once, as far as BillCycle knows, so its customer reads
			// its first version.
			r.Version = 1
		}
		if f.SentBy != "" {
			r.SentBy = w.user(f.SentBy).name
		}
		if f.Currency != c.row.Currency {
			bad("currency is %s, and %s is billed in %s.", f.Currency, c.row.Name, c.row.Currency)
		}
		if f.ValidUntil < f.IssuedOn {
			bad("valid_until is before issued_on: a quote is valid until the day it is dated, or later.")
		}
		w.checkQuoteStatus(q, bad)
		w.checkQuoteLines(q, bad)
		if quotes.ReminderDue(q.row, w.today, zone) {
			r.RemindedAt = &w.now
			w.warn(WarnQuoteReminders).Count++
		}
		q.values = w.values("quotes", f.At, f.ID, models.FieldOnQuote, f.Fields)
		w.quoteByID[f.ID] = q
		w.quotes = append(w.quotes, q)
	}
}

// monthly reports whether q bills something every month, which only a
// quote's approval that starts or grows a subscription does.
func (q *quote) monthly() bool {
	return slices.ContainsFunc(q.lines, func(l models.QuoteLine) bool { return l.Monthly })
}

// checkQuoteStatus notes what a quote's status disagrees with, of what the
// quote says itself: a draft was never sent, nor answered; every other
// quote was sent; an approved or declined one has its answer, which says
// who gave it and how, and a pending one has none yet. It works out the
// answer as it will be written.
func (w *work) checkQuoteStatus(q *quote, bad func(string, ...any)) {
	f := q.file
	if f.Status == models.QuoteDraft {
		if f.SentAt != "" {
			bad("sent_at is given, and a draft was never sent.")
		}
		if f.ViewedAt != "" {
			bad("viewed_at is given, and a draft was never sent.")
		}
	} else if f.SentAt == "" {
		bad("sent_at is missing: every quote but a draft was sent.")
	}
	answered := f.Status == models.QuoteApproved || f.Status == models.QuoteDeclined
	switch {
	case answered && f.Decision == nil:
		bad("decision is missing: an %s quote says who answered it, and how.", f.Status)
		return
	case !answered && f.Decision != nil:
		bad("decision is given, and only an approved or declined quote has one.")
		return
	case !answered:
		return
	}
	d := f.Decision
	staff := d.CameThrough == models.QuoteThroughStaff
	if staff && d.GivenAs == "" {
		bad("decision.given_as is missing: an answer given to staff says how it was given.")
	}
	if !staff && d.GivenAs != "" {
		bad("decision.given_as is given, and only an answer given to staff has one.")
	}
	if !staff && d.RecordedBy != "" {
		bad("decision.recorded_by is given, and only an answer given to staff was recorded by someone.")
	}
	if d.Reason != "" && f.Status != models.QuoteDeclined {
		bad("decision.reason is given, and only a declined quote has one.")
	}
	if d.GivenOn < f.IssuedOn {
		bad("decision.given_on is before issued_on: a quote is answered once it is offered.")
	}
	q.decision = &models.QuoteDecision{
		Answer: f.Status, Version: q.row.Version, ByName: oneLine(d.ByName), Through: d.CameThrough,
		GivenAs: d.GivenAs, GivenOn: d.GivenOn, DecidedAt: instant(d.DecidedAt, w.now),
		TypedName: oneLine(d.TypedName), Terms: strings.TrimSpace(d.Terms), Reason: strings.TrimSpace(d.Reason),
		IPAddress: strings.TrimSpace(d.IPAddress), UserAgent: strings.TrimSpace(d.UserAgent),
	}
	if staff {
		by := w.user(d.RecordedBy)
		q.decision.RecordedBy, q.decision.RecordedByID = by.name, &by.id
	}
}

// checkQuoteLines reads a quote's lines, taxes and sums, as written, noting
// what is out of what the editor allows and sums that do not add up: the
// lines billed once to the subtotal, or to the total where the prices
// included the tax; the taxes to the tax; the subtotal and the tax to the
// total; and the lines billed every month, before tax, to the monthly
// total.
func (w *work) checkQuoteLines(q *quote, bad func(string, ...any)) {
	f := q.file
	m := &amounts{w: w, bad: bad, currency: f.Currency, read: true}
	ls := make([]importfile.Line, len(f.Lines))
	for j, l := range f.Lines {
		ls[j] = l.Line
	}
	lines, products := w.linesOf(f.Number, "a quote", maxLines, ls, m)
	var once, monthly int64
	billsMonthly := false
	for j, l := range lines {
		q.lines = append(q.lines, models.QuoteLine{
			LineNo: l.LineNo, Kind: l.Kind, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Amount: l.Amount, Monthly: f.Lines[j].Monthly,
		})
		if f.Lines[j].Monthly {
			monthly, billsMonthly = monthly+l.Amount, true
		} else {
			once += l.Amount
		}
	}
	q.products = products
	r := &q.row
	// As the editor keeps one: without a line billed every month there is
	// no subscription to add to, or to bill what it bills once with.
	if !billsMonthly {
		r.MonthlyAs = models.QuoteMonthlyOwn
		if r.OneTimeAs == models.QuoteOnceSubscription {
			r.OneTimeAs = models.QuoteOnceInvoice
		}
	}
	taxes, taxed := w.taxesOf(f.Taxes, m)
	for _, t := range taxes {
		q.taxes = append(q.taxes, models.QuoteTax{
			LineNo: t.LineNo, Kind: t.Kind, Region: t.Region, Town: t.Town, Name: t.Name, Rate: t.Rate, Base: t.Base,
			Amount: t.Amount,
		})
	}
	r.Subtotal, r.TaxTotal, r.Total = m.sum("subtotal", f.Subtotal), m.sum("tax", f.Tax), m.sum("total", f.Total)
	r.MonthlyTotal = m.sum("monthly_total", f.MonthlyTotal)
	if !m.read {
		return
	}
	w.checkSums(bad, f.Currency, once, taxed, r.Subtotal, r.TaxTotal, r.Total, 0)
	money := func(n int64) importfile.Money { return importfile.MoneyOf(n, f.Currency) }
	if monthly != r.MonthlyTotal {
		bad("its lines billed every month come to %s, not its monthly_total of %s.", money(monthly),
			money(r.MonthlyTotal))
	}
	if r.MonthlyTotal < 0 {
		bad("monthly_total is below 0.")
	}
}

// writeQuotes writes the quotes through tx: each one at a time, so that it
// is certain of its ID on every engine, a sent one that names no addresses
// as sent where a new quote to its customer goes, and frozen as it would
// be sent now (SentAs); then their lines, taxes and answers together, read
// back by their quotes.
func (w *work) writeQuotes(ctx context.Context, tx *gorm.DB) error {
	var lines []models.QuoteLine
	var taxed []models.QuoteTax
	var answers []models.QuoteDecision
	for _, q := range w.quotes {
		q.row.CustomerID = q.customer.row.ID
		sent := q.row.Status != models.QuoteDraft
		if sent && len(q.row.SendTo) == 0 {
			members, err := people.Of(ctx, tx, q.customer.row.ID)
			if err != nil {
				return err
			}
			q.row.SendTo = q.customer.row.QuotesTo(members)
		}
		if err := tx.WithContext(ctx).Create(&q.row).Error; err != nil {
			return fmt.Errorf("write quote %s: %w", q.file.ID, err)
		}
		w.setID("quotes", q.file.ID, q.row.ID)
		w.noteRow("quotes", q.row.ID, q.file.ID)
		if err := w.writeValues(ctx, tx, "what quote "+q.file.ID+" holds in custom fields", q.row.ID,
			q.values); err != nil {
			return err
		}
		if sent {
			// What it says is frozen once it is written, as its custom
			// fields are read by its ID.
			as, err := quotes.SentAsFor(ctx, tx, w.v, q.customer.row, q.row.ID)
			if err != nil {
				return err
			}
			if err := tx.WithContext(ctx).Model(&q.row).Select("sent_as").Updates(&models.Quote{SentAs: as}).
				Error; err != nil {
				return fmt.Errorf("freeze quote %s as sent: %w", q.file.ID, err)
			}
		}
		for j, l := range q.lines {
			l.QuoteID = q.row.ID
			if product := q.products[j]; product != "" {
				id := w.ids["products"][product]
				l.ProductID = &id
			}
			lines = append(lines, l)
		}
		for _, t := range q.taxes {
			t.QuoteID = q.row.ID
			taxed = append(taxed, t)
		}
		if q.decision != nil {
			d := *q.decision
			d.QuoteID = q.row.ID
			answers = append(answers, d)
		}
	}
	if err := writeChildren(ctx, tx, "the quotes' lines", lines); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "the quotes' taxes", taxed); err != nil {
		return err
	}
	if err := writeChildren(ctx, tx, "the quotes' answers", answers); err != nil {
		return err
	}
	for _, t := range []string{"quote_lines", "quote_taxes", "quote_decisions"} {
		if err := w.readBack(ctx, tx, t, "quote_id", w.idsOf("quotes")); err != nil {
			return err
		}
	}
	return nil
}
