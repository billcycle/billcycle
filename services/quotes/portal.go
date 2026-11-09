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
	"errors"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/portal"
)

// Theirs is a customer's quotes as the portal's Quotes lists them: those
// waiting for them, which have not run out, the soonest to run out first;
// and the earlier ones, answered or run out, the last sent first. A draft is
// not theirs yet, and is in neither. Approvers are the customer's people
// whose role lets them approve a quote (portal.AnswerQuotes), as the
// portal's People lists them (people.Known), the contact first, whom the
// card of those waiting names.
type Theirs struct {
	Waiting   []models.Quote
	Earlier   []models.Quote
	Approvers []models.Person
}

// Theirs is the quotes sent to the customer with id.
func (s *Service) Theirs(ctx context.Context, id uint64) (Theirs, error) {
	var sent []models.Quote
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND status <> ?", id, models.QuoteDraft).
		Order("sent_at DESC, id DESC").Find(&sent).Error; err != nil {
		return Theirs{}, fmt.Errorf("read the customer's quotes: %w", err)
	}
	members, err := people.Of(ctx, s.db, id)
	if err != nil {
		return Theirs{}, err
	}
	out := Theirs{Waiting: []models.Quote{}, Earlier: []models.Quote{}, Approvers: []models.Person{}}
	for _, m := range people.Known(members) {
		if portal.Allows(m.Membership.Role, portal.AnswerQuotes) {
			out.Approvers = append(out.Approvers, m.Person)
		}
	}
	today := s.Today()
	for _, q := range sent {
		if q.Standing(today) == models.QuotePending {
			out.Waiting = append(out.Waiting, q)
		} else {
			out.Earlier = append(out.Earlier, q)
		}
	}
	// Waiting, the soonest to run out comes first; among those with the
	// same last day, the one sent last, as they were read.
	slices.SortStableFunc(out.Waiting, func(a, b models.Quote) int { return strings.Compare(a.ValidUntil, b.ValidUntil) })
	return out, nil
}

// WaitingFor is how many quotes wait for the customer with id and have not
// run out, which the portal's side nav counts beside Quotes.
func (s *Service) WaitingFor(ctx context.Context, id uint64) (int64, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&models.Quote{}).
		Where("customer_id = ? AND status = ? AND valid_until >= ?", id, models.QuotePending, s.Today()).
		Count(&n).Error; err != nil {
		return 0, fmt.Errorf("count the quotes waiting for the customer: %w", err)
	}
	return n, nil
}

// Their is the quote numbered number of the customer with id, as the portal
// opens it, with its answer once it has one (Shown), and the box to sign it
// starting with the name of who, the person signed in. Opened by the
// customer's contact, it is viewed by them, as Open keeps it; staff viewing
// the portal as them (viewing) view nothing. A draft, and anybody else's
// quote, is not found, alike, so that a customer learns nothing of any quote
// but the ones sent to them.
func (s *Service) Their(ctx context.Context, id uint64, number string, who audit.Actor, viewing bool) (*Shown, error) {
	var out *Shown
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		q, err := theirs(ctx, tx, id, number)
		if err != nil {
			return err
		}
		if !viewing {
			if err := s.viewed(ctx, tx, &q, who); err != nil {
				return err
			}
		}
		o, err := s.read(ctx, tx, &q)
		if err != nil {
			return err
		}
		out, err = s.shown(ctx, tx, o, who.Name, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := s.joined(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// TheirPDF is the quote numbered number of the customer with id drawn as its
// PDF, found as Their finds it.
func (s *Service) TheirPDF(ctx context.Context, id uint64, number string) (*documents.File, error) {
	q, err := theirs(ctx, s.db, id, number)
	if err != nil {
		return nil, err
	}
	return s.pdf(ctx, s.db, &q)
}

// theirs is the quote numbered number sent to the customer with id, read
// through tx.
func theirs(ctx context.Context, tx *gorm.DB, id uint64, number string) (models.Quote, error) {
	var q models.Quote
	err := tx.WithContext(ctx).Where("number = ? AND customer_id = ? AND status <> ?", number, id, models.QuoteDraft).
		Take(&q).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return q, apierr.NotFound("You have no quote %s.", number)
	case err != nil:
		return q, fmt.Errorf("find quote %s: %w", number, err)
	}
	return q, nil
}
