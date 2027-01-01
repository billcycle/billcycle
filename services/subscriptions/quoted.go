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
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/utils"
)

// CannotTake says why sub cannot take the lines a quote in currency bills
// every month, as a refusal of the quote's subscription; nil when it can. A
// quote's monthly line is billed on each invoice sub makes, so sub must make
// one every month, and more of them: one ended, cancelled by its customer, or
// with no run to come makes none, and one billed in another currency could
// not bill the line in the quote's.
func (s *Service) CannotTake(sub models.Subscription, currency string) error {
	refuse := func(format string, args ...any) error {
		return apierr.Validation(format, args...).WithDetails(map[string]any{"field": "subscription"})
	}
	switch {
	case sub.Status == models.SubscriptionEnded:
		return refuse("%s has ended.", sub.Name)
	case sub.Cancelled():
		return refuse("%s was cancelled, and ends after %s.", sub.Name, utils.OnFullDay(*sub.CancelEndsOn))
	case sub.EveryUnit != models.EveryMonths || sub.EveryCount != 1:
		return refuse("%s is not billed every month, so a monthly line cannot join it.", sub.Name)
	case sub.Currency != currency:
		return refuse("%s bills in %s, and the quote is in %s.", sub.Name, sub.Currency, currency)
	case s.billsFrom(sub) == nil:
		return refuse("%s makes no more invoices.", sub.Name)
	}
	return nil
}

// Grow adds lines, what the quote q bills every month, to the subscription
// with id, through tx, the transaction approving q, for the quote's customer
// c: after its own lines, each marked as the quote's, so that every invoice
// it makes from its next run bills them too; and once, what q bills once
// when it bills that with the subscription, after them, billed by its next
// run alone. What each invoice bills is worked out again, and c is emailed
// the new amount, as for any change to it (Change). It is the subscription
// grown, or nil when it can no longer take them (CannotTake), as it may
// have ended or been cancelled since the quote was sent, or when its lines
// and the quote's together are more than an invoice may bill: the quote
// then starts one of its own in its place (Start).
func (s *Service) Grow(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64, c models.Customer,
	q models.Quote, lines, once []models.QuoteLine,
) (*models.Subscription, error) {
	was, err := locked(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if takes := was.CustomerID == c.ID && s.CannotTake(*was, q.Currency) == nil; !takes {
		return nil, nil
	}
	have, err := linesOf(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	// Below its own lines, a discount among them takes nothing off the
	// quote's, which are billed at the price the customer approved. The
	// lines name no product to look up, so all that can refuse them is the
	// rules an invoice's lines keep: more lines, or more to bill, than an
	// invoice may have.
	checked, err := s.invoices.CheckLines(ctx, append(lineInput(Recurring(have)), quotedInput(lines)...))
	if err != nil {
		return nil, nil //nolint:nilerr // A refusal is the subscription unable to take them.
	}
	// Its next run bills the lines billed once with the rest, its own
	// waiting from another quote too, on one invoice, which must hold them
	// all.
	if len(once) > 0 {
		all := append(append(lineInput(have), quotedInput(lines)...), quotedInput(billedOnce(once))...)
		if _, err := s.invoices.CheckLines(ctx, all); err != nil {
			return nil, nil //nolint:nilerr // A refusal is the subscription unable to take them.
		}
	}
	now := s.now()
	sub := *was
	sub.Amount, sub.Monthly, sub.UpdatedAt = checked.Subtotal, EveryOf(sub).Monthly(checked.Subtotal), now
	if err := tx.WithContext(ctx).Model(&sub).Select("amount", "monthly", "updated_at").Updates(&sub).Error; err != nil {
		return nil, fmt.Errorf("add the quote's lines to the subscription: %w", err)
	}
	// They start from its next run, which follows the approval: the run that
	// a later start, when the new work starts, is moved on from.
	if err := writeQuoted(ctx, tx, sub, lastLine(have), q.ID, s.billsFrom(*was), lines, once); err != nil {
		return nil, err
	}
	if err := s.markChange(ctx, tx, *was, sub, now); err != nil {
		return nil, err
	}
	ds := details(sub)
	ds["amount_before"], ds["quote"] = was.Amount, q.Number
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionChanged, Details: ds, About: audit.Subscription(sub.ID, c.ID),
	}); err != nil {
		return nil, err
	}
	// Lines that come to nothing leave it billing what it did.
	if sub.Amount == was.Amount {
		return &sub, nil
	}
	return &sub, s.tellAmount(ctx, tx, c, sub, *was)
}

// Start makes, through tx, the transaction approving the quote q, a
// subscription of its own for lines, what q bills every month, for the
// quote's customer c: named after its first line; billed every month on the
// 1st, from the first 1st after today; due by c's terms; sending each
// invoice itself, and charging it itself while c's autopay is on, as c has
// agreed to. Its lines are marked as the quote's, and it keeps the quote that
// made it; once, what q bills once when it bills that with the
// subscription, follows them, billed by its first run alone. They were
// checked as the quote was saved, by the rules a subscription's are, and
// are kept as they were worked out: the quote's lines together are what an
// invoice may bill.
func (s *Service) Start(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, q models.Quote,
	lines, once []models.QuoteLine,
) (*models.Subscription, error) {
	var amount int64
	for _, l := range lines {
		amount += l.Amount
	}
	now := s.now()
	today := now.In(s.zone())
	starts := time.Date(today.Year(), today.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	sub := models.Subscription{
		CustomerID: c.ID, Name: lines[0].Description, Status: models.SubscriptionScheduled, Currency: q.Currency,
		EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: starts, NextRunOn: &starts,
		TermsDays: c.TermsDays, SendItself: true, ChargeItself: c.AutopayCharges(), CreatedBy: by.Name,
		CreatedAt: now, UpdatedAt: now, QuoteID: &q.ID,
	}
	sub.Amount, sub.Monthly = amount, EveryOf(sub).Monthly(amount)
	if err := tx.WithContext(ctx).Create(&sub).Error; err != nil {
		return nil, fmt.Errorf("start the quote's subscription: %w", err)
	}
	if err := writeQuoted(ctx, tx, sub, 0, q.ID, nil, lines, once); err != nil {
		return nil, err
	}
	ds := details(sub)
	ds["quote"] = q.Number
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionMade, Details: ds, About: audit.Subscription(sub.ID, c.ID),
	}); err != nil {
		return nil, err
	}
	return &sub, nil
}

// quotedInput are a quote's lines billed every month as a subscription's
// lines are checked: each billed at every run, rather than marked monthly
// among lines billed once.
func quotedInput(lines []models.QuoteLine) []invoices.LineInput {
	out := make([]invoices.LineInput, 0, len(lines))
	for _, l := range lines {
		out = append(out, invoices.LineInput{
			Kind: l.Kind, Description: l.Description, Details: l.Details, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			Taxable: l.Taxable, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount,
		})
	}
	return out
}

// lineInput are a subscription's lines as they are checked again.
func lineInput(lines []models.SubscriptionLine) []invoices.LineInput {
	out := make([]invoices.LineInput, 0, len(lines))
	for _, l := range lines {
		out = append(out, invoices.LineInput{
			Kind: l.Kind, Description: l.Description, Details: l.Details, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			Taxable: l.Taxable, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount,
		})
	}
	return out
}

// billedOnce are a quote's lines billed once as a subscription bills them,
// after every line of its own: a discount among them takes off what it took
// off the quote, as an amount, since below the subscription's lines a share
// of what is above it, or as much as is above it, would take from theirs
// too.
func billedOnce(lines []models.QuoteLine) []models.QuoteLine {
	out := slices.Clone(lines)
	for i := range out {
		if l := &out[i]; l.Kind == models.LineDiscount {
			l.DiscountPercent, l.DiscountAmount = 0, -l.Amount
		}
	}
	return out
}

// writeQuoted writes lines, those of the quote with id billed every month,
// to sub after its line numbered after, each as it was worked out on the
// quote, marked as the quote's and starting from the run on starts, nil for
// its first; and once, those it bills once that sub bills with them, after
// them, to be billed by that run alone.
func writeQuoted(ctx context.Context, tx *gorm.DB, sub models.Subscription, after int, quote uint64,
	starts *string, lines, once []models.QuoteLine,
) error {
	out := make([]models.SubscriptionLine, 0, len(lines)+len(once))
	write := func(l models.QuoteLine, once bool) {
		out = append(out, models.SubscriptionLine{
			SubscriptionID: sub.ID, LineNo: after + len(out) + 1, Kind: l.Kind, ProductID: l.ProductID,
			Description: l.Description, Details: l.Details, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			Taxable: l.Taxable, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount, Amount: l.Amount,
			QuoteID: &quote, Once: once, StartsOn: starts,
		})
	}
	for _, l := range lines {
		write(l, false)
	}
	for _, l := range billedOnce(once) {
		write(l, true)
	}
	if err := tx.WithContext(ctx).Create(&out).Error; err != nil {
		return fmt.Errorf("write the quote's lines to the subscription: %w", err)
	}
	return nil
}

// Approval is the yes that made a subscription: the number of the quote it
// approved and what the quote is for, who said yes, and the day they said
// it.
type Approval struct {
	Number, Title, By, On string
}

// MadeBy is the approval that made sub, as its page says it; nil for one
// made otherwise, or by a quote approved before approvals were kept.
func (s *Service) MadeBy(ctx context.Context, sub models.Subscription) (*Approval, error) {
	if sub.QuoteID == nil {
		return nil, nil
	}
	var row struct {
		Number  string
		Title   string
		ByName  string
		GivenOn string
	}
	res := s.db.WithContext(ctx).Table("quotes").
		Select("quotes.number, quotes.title, quote_decisions.by_name, quote_decisions.given_on").
		Joins("JOIN quote_decisions ON quote_decisions.quote_id = quotes.id").
		Where("quotes.id = ?", *sub.QuoteID).Limit(1).Scan(&row)
	if res.Error != nil {
		return nil, fmt.Errorf("find the approval that made the subscription: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return &Approval{Number: row.Number, Title: row.Title, By: row.ByName, On: row.GivenOn}, nil
}
