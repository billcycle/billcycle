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
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// Shown is a quote as its customer reads it, by its link or in the portal:
// the quote as it was last sent, and what the page needs to answer it or
// says once it is answered.
//
// While it waits on them, Terms are the words approving it agrees to now,
// and Signer the name the box to sign it starts with: the person signed in
// to the portal, or whom the link was sent to, "" when the link went to an
// address nobody is named at. BilledIn is the currency they are billed in
// now, which, when it is not the quote's, keeps it from being approved until
// it is sent again in theirs. Joins is the subscription its monthly lines
// are added to, as it stands, nil while they start one of its own; once it
// is approved, the one its approval grew or made. Answers is whether whoever
// reads it may answer it: in the portal each of them may, as nobody else is
// shown the quotes there, and by a link whoever holds one that answers
// (models.DocumentLink.Answers).
//
// Once it is answered, Decision is the answer, and for an approval Invoices
// are the invoices it made, each as it stands now.
type Shown struct {
	One
	Terms    string
	Signer   string
	BilledIn string
	Joins    *subscriptions.One
	Answers  bool
	Decision *models.QuoteDecision
	Invoices []models.Invoice
}

// shown is o as its customer reads it, with the box to sign it starting
// with signer, whether they may answer it (answers), and its answer, once it
// has one, read through tx: the transaction that read o, so that a page that
// fails to be read keeps nothing that reading it would have kept. What it
// joins is read after, by joined.
func (s *Service) shown(ctx context.Context, tx *gorm.DB, o *One, signer string, answers bool) (*Shown, error) {
	q := o.Quote
	out := &Shown{One: *o, Signer: signer, BilledIn: o.Customer.Currency, Answers: answers, Invoices: []models.Invoice{}}
	if q.Standing(s.Today()) == models.QuotePending {
		out.Terms = s.termsFor(o.Customer)
	}
	d, err := answerOf(ctx, tx, q)
	if err != nil || d == nil {
		return out, err
	}
	out.Decision = d
	if q.Status == models.QuoteApproved {
		if err := tx.WithContext(ctx).Where("quote_id = ?", q.ID).Order("id").Find(&out.Invoices).Error; err != nil {
			return nil, fmt.Errorf("read the invoices the quote started: %w", err)
		}
	}
	return out, nil
}

// answerOf is the answer q was given, read through tx: nil while it has
// none, and for one answered before answers were kept.
func answerOf(ctx context.Context, tx *gorm.DB, q models.Quote) (*models.QuoteDecision, error) {
	if q.Status != models.QuoteApproved && q.Status != models.QuoteDeclined {
		return nil, nil
	}
	var d models.QuoteDecision
	err := tx.WithContext(ctx).Where("quote_id = ?", q.ID).Take(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the quote's answer: %w", err)
	}
	return &d, nil
}

// byStaffsLink reports whether d, the answer q was given, came by staff's
// own link, which staff copied from the quote's page, as the trail keeps of
// it (way.into), read through tx: false for an answer by any other link, in
// the portal or to staff, and for none.
func byStaffsLink(ctx context.Context, tx *gorm.DB, q models.Quote, d *models.QuoteDecision) (bool, error) {
	if d == nil || d.Through != models.QuoteThroughLink {
		return false, nil
	}
	var kept []string
	if err := tx.WithContext(ctx).Model(&models.Activity{}).Where("subject_kind = ? AND subject_id = ? AND action IN ?",
		models.SubjectQuote, q.ID, []string{ActionApproved, ActionDeclined}).Pluck("details", &kept).Error; err != nil {
		return false, fmt.Errorf("read how the quote's answer came: %w", err)
	}
	return slices.ContainsFunc(kept, func(details string) bool {
		var said struct {
			StaffLink bool `json:"staff_link"`
		}
		return json.Unmarshal([]byte(details), &said) == nil && said.StaffLink
	}), nil
}

// joined fills in the subscription out's monthly lines are added to, or
// were. It is read once the transaction that read out is over, as the
// subscriptions service reads through its own handle.
func (s *Service) joined(ctx context.Context, out *Shown) error {
	id := out.Quote.SubscriptionID
	if id == nil {
		return nil
	}
	var err error
	out.Joins, err = s.subs.Get(ctx, *id)
	return err
}

// reshown is the quote numbered number as its customer reads it once their
// answer is kept, read afresh, with the box to sign it starting with signer.
func (s *Service) reshown(ctx context.Context, number, signer string) (*Shown, error) {
	q, err := byNumber(ctx, s.db, number)
	if err != nil {
		return nil, err
	}
	o, err := s.read(ctx, s.db, &q)
	if err != nil {
		return nil, err
	}
	out, err := s.shown(ctx, s.db, o, signer, true)
	if err != nil {
		return nil, err
	}
	if err := s.joined(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}
