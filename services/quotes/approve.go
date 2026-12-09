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
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/utils"
)

// ActionApprovedFor is staff recording a yes a quote's customer gave them.
const ActionApprovedFor = "quotes.approved_for"

// Approval is staff's record of a yes a quote's customer gave them by phone,
// by email, in person or on paper (Approve for them).
type Approval struct {
	// By is who said yes, at the customer, as they are called.
	By string
	// How is how they said it, one of the models.QuoteGiven ways.
	How string
	// On is the day they said it, as YYYY-MM-DD where the business is: today
	// or before, and not before the quote was last sent.
	On string
	// Version is the quote's version the page showed (Quote.Version), so
	// that a quote sent again since is not approved for what it was.
	Version int
	// Proof is the file uploaded as the proof of the yes (Service.Proof),
	// kept with the decision; 0 for none.
	Proof uint64
}

// givenWays are the ways a yes is given to staff.
var givenWays = []string{
	models.QuoteGivenPhone, models.QuoteGivenEmail, models.QuoteGivenInPerson, models.QuoteGivenPaper,
}

// Approve records the yes the customer of the quote numbered number gave by
// by, and starts what the quote asks its approval to start, in one
// transaction, so that all of it happens or none of it does:
//   - the quote is approved, and the decision kept with it;
//   - what it bills once is invoiced as it asks: the deposit drafted with it,
//     dated today, or an invoice for all of it, each sent now by the scheduled
//     sends as BillCycle, the customer's yes being what sends it; or nothing
//     yet, staff invoicing it when the work is done;
//   - what it bills every month is added to the subscription it names, or to
//     a subscription of its own, which it then names, from the first run
//     after today.
//
// Only a quote waiting on its customer can be approved, as it was last sent,
// while they are on the lists and billed in its currency. A subscription that
// can no longer take its monthly lines, having ended or been cancelled since,
// gives way to one of its own: the customer's yes stands either way.
func (s *Service) Approve(ctx context.Context, by audit.Actor, number string, in Approval) (*Page, error) {
	a, err := tidyApproval(in, s.Today())
	if err != nil {
		return nil, err
	}
	billed := false
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, err := lockedQuote(ctx, tx, number)
		if err != nil {
			return err
		}
		if err := s.approvable(*q, a); err != nil {
			return err
		}
		c, err := approver(ctx, tx, *q)
		if err != nil {
			return err
		}
		d := models.QuoteDecision{
			QuoteID: q.ID, Answer: models.QuoteApproved, Version: q.Version, ByName: a.By,
			Through: models.QuoteThroughStaff, GivenAs: a.How, GivenOn: a.On, DecidedAt: s.now(),
			RecordedBy: by.Name, RecordedByID: by.ID,
		}
		ds := details(*q)
		ds["by"], ds["how"], ds["on"], ds["version"] = a.By, a.How, a.On, q.Version
		// The proof is kept as the decision naming it is, so that neither
		// is kept without the other.
		if proof := a.Proof; proof != 0 {
			if err := s.files.Keep(ctx, tx, models.FileQuoteProof, proof); err != nil {
				return err
			}
			d.ProofFileID, ds["proof"] = &proof, proof
		}
		billed, err = s.approveIn(ctx, tx, by, q, *c, d, ActionApprovedFor, ds)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.approved(ctx, number, billed)
	return s.Page(ctx, number)
}

// approveIn approves q, its row locked through tx, for its customer c, with
// the decision d, which it keeps, and starts what the quote asks its
// approval to start, as by: what it bills once, invoiced as it asks, and
// what it bills every month, added to a subscription, which it then names.
// The trail's entry, action, says so with ds, the quote's details, to which
// it adds what was started. It says whether an invoice was made to be sent
// now, which approved sends once the transaction is kept.
func (s *Service) approveIn(ctx context.Context, tx *gorm.DB, by audit.Actor, q *models.Quote, c models.Customer,
	d models.QuoteDecision, action string, ds map[string]any,
) (bool, error) {
	lines, _, err := partsOf(ctx, tx, q.ID)
	if err != nil {
		return false, err
	}
	if err := tx.WithContext(ctx).Create(&d).Error; err != nil {
		return false, fmt.Errorf("keep the quote's approval: %w", err)
	}
	if err := s.billOnce(ctx, tx, by, *q, c, lines, ds); err != nil {
		return false, err
	}
	_, deposit := ds["deposit"]
	_, invoiced := ds["invoiced"]
	if err := s.billMonthly(ctx, tx, by, q, c, lines, ds); err != nil {
		return false, err
	}
	q.Status, q.UpdatedAt = models.QuoteApproved, d.DecidedAt
	if err := tx.WithContext(ctx).Model(q).Select("status", "subscription_id", "updated_at").
		Updates(q).Error; err != nil {
		return false, fmt.Errorf("approve the quote: %w", err)
	}
	if err := audit.Record(ctx, tx, d.DecidedAt, audit.Event{
		Actor: by, Action: action, Details: ds, About: audit.Quote(q.ID, c.ID),
	}); err != nil {
		return false, err
	}
	return deposit || invoiced, nil
}

// approved follows the approval of the quote numbered number, once it is
// kept: the invoice it made (billed) is sent now, as one a subscription runs
// now is, rather than at the scheduled sends' next look, as what approved it
// said. What cannot be sent is kept with why, as for any scheduled send, and
// the approval stands.
func (s *Service) approved(ctx context.Context, number string, billed bool) {
	s.log.Info("quote approved", "quote", number)
	if !billed {
		return
	}
	if _, err := s.bills.SendDue(ctx); err != nil {
		s.log.Error("could not send the invoice the approval made; the scheduled sends will", "quote", number,
			"error", err)
	}
}

// tidyApproval checks in and returns it as it is kept, its words trimmed, or
// says which part is wrong. today is the business's day.
func tidyApproval(in Approval, today string) (Approval, error) {
	in.By, in.On = strings.TrimSpace(in.By), strings.TrimSpace(in.On)
	switch {
	case in.By == "":
		return Approval{}, invalid("by", "Say who approved it.")
	case len(in.By) > 255:
		return Approval{}, invalid("by", "A name is 255 characters at most.")
	case !slices.Contains(givenWays, in.How):
		return Approval{}, invalid("how", "Say how they approved it: by phone, by email, in person or on paper.")
	}
	if _, err := time.Parse(time.DateOnly, in.On); err != nil {
		return Approval{}, invalid("on", "Say the day they approved it.")
	}
	if in.On > today {
		return Approval{}, invalid("on", "They approved it today or before.")
	}
	return in, nil
}

// Proof keeps data, a file called name, as the proof of a yes the customer
// of the quote numbered number gave staff: the email it came in, or the page
// they signed. It stays unkept until the approval chosen with it is
// recorded (Approval.Proof), which keeps it. Only a quote waiting on its
// customer takes one, as only it can be approved.
func (s *Service) Proof(ctx context.Context, by audit.Actor, number, name string, data []byte,
) (*models.StoredFile, error) {
	q, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	if err := s.waiting(q); err != nil {
		return nil, err
	}
	return s.files.Put(ctx, files.Upload{Purpose: models.FileQuoteProof, Name: name, Data: data, By: by})
}

// approvable refuses to approve q for a: it must be waiting on its customer,
// as it was last sent, and the yes given no earlier than it was.
func (s *Service) approvable(q models.Quote, a Approval) error {
	if err := s.waiting(q); err != nil {
		return err
	}
	if a.Version != q.Version {
		return apierr.Conflict("%s was sent again since this page was opened: read it again before approving it.",
			q.Number)
	}
	if sent := s.SentOn(q); a.On < sent {
		return invalid("on", "It was sent on %s: they approved it that day or after.", utils.OnFullDay(sent))
	}
	return nil
}

// waiting refuses q unless it is waiting on its customer's answer, as only
// then can it be approved.
func (s *Service) waiting(q models.Quote) error {
	switch q.Standing(s.Today()) {
	case models.QuoteDraft:
		return apierr.Conflict("%s has not been sent: send it, and it can be approved.", q.Number)
	case models.QuoteApproved:
		return apierr.Conflict("%s was approved already.", q.Number)
	case models.QuoteDeclined:
		return apierr.Conflict("%s was declined: copy it into a new quote to offer the work again.", q.Number)
	case models.QuoteExpired:
		return apierr.Conflict("%s ran out on %s: extend it and send it again, and it can be approved.", q.Number,
			utils.OnFullDay(q.ValidUntil))
	}
	return nil
}

// approver is the customer of q, which is being approved: on the lists, and
// billed in its currency, as everything its approval starts bills them.
func approver(ctx context.Context, tx *gorm.DB, q models.Quote) (*models.Customer, error) {
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, q.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the quote's customer: %w", err)
	}
	if c.ArchivedAt != nil {
		return nil, apierr.Conflict("%s is archived: bring them back to approve their quote.", c.Name)
	}
	if c.Currency != q.Currency {
		return nil, apierr.Conflict("%s is billed in %s now, and %s is in %s: copy it into a new quote.", c.Name,
			c.Currency, q.Number, q.Currency)
	}
	return &c, nil
}

// billOnce invoices what q bills once as it asks, through tx: the deposit,
// or all of it, each sent now; or nothing yet, which is also what it does
// for a quote billing it with the subscription (billMonthly). ds, the
// approval's entry, says which.
func (s *Service) billOnce(ctx context.Context, tx *gorm.DB, by audit.Actor, q models.Quote, c models.Customer,
	lines []models.QuoteLine, ds map[string]any,
) error {
	switch {
	case q.OneTimeAs == models.QuoteOnceDeposit && q.Deposit > 0:
		if _, err := s.bills.SendDeposit(ctx, tx, by, q, c); err != nil {
			return err
		}
		ds["deposit"] = q.Deposit
	case q.OneTimeAs == models.QuoteOnceInvoice && q.Total > 0:
		if _, err := s.bills.MakeRun(ctx, tx, c, invoices.Run{
			Name: q.Title, TermsDays: c.TermsDays, Lines: onceLines(lines), Send: true, Quote: q.ID,
			QuoteNumber: q.Number, Part: models.QuotePartOneTime,
		}); err != nil {
			return err
		}
		ds["invoiced"] = q.Total
	}
	return nil
}

// onceLines are the lines of lines, a quote's, that it bills once, as an
// invoice bills them, in their order.
func onceLines(lines []models.QuoteLine) []models.InvoiceLine {
	var out []models.InvoiceLine
	for _, l := range lines {
		if !l.Monthly {
			out = append(out, models.InvoiceLine{
				LineNo: len(out) + 1, Kind: l.Kind, ProductID: l.ProductID, Description: l.Description,
				Details: l.Details, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Taxable: l.Taxable,
				DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount,
			})
		}
	}
	return out
}

// billMonthly adds what q bills every month to the subscription it names, or
// to one of its own, through tx, and names it on q, with what it bills once
// when q bills that with the subscription. ds, the approval's entry, says
// which.
func (s *Service) billMonthly(ctx context.Context, tx *gorm.DB, by audit.Actor, q *models.Quote,
	c models.Customer, lines []models.QuoteLine, ds map[string]any,
) error {
	var monthly, once []models.QuoteLine
	for _, l := range lines {
		switch {
		case l.Monthly:
			monthly = append(monthly, l)
		case q.OneTimeAs == models.QuoteOnceSubscription:
			once = append(once, l)
		}
	}
	if len(monthly) == 0 {
		return nil
	}
	var sub *models.Subscription
	var err error
	if q.MonthlyAs == models.QuoteMonthlyAdd && q.SubscriptionID != nil {
		if sub, err = s.subs.Grow(ctx, tx, by, *q.SubscriptionID, c, *q, monthly, once); err != nil {
			return err
		}
	}
	ds["subscription_made"] = sub == nil
	if sub == nil {
		if sub, err = s.subs.Start(ctx, tx, by, c, *q, monthly, once); err != nil {
			return err
		}
	}
	q.SubscriptionID, ds["subscription"] = &sub.ID, sub.Name
	return nil
}
