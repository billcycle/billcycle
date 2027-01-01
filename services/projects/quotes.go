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

package projects

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// Startable is a quote a project by the hour may start from, with what it
// gives the project: its lines, which become the first tasks, and the price
// and product of its first line of time and the hours on all of them, which
// the window offers as the rate and the budget.
type Startable struct {
	Quote models.Quote
	// Standing is the quote's status today: waiting for an answer
	// (pending), or approved.
	Standing string
	Tasks    []string
	// Rate is 0, and Product nil, for a quote with no line of time, and
	// BudgetMinutes nil.
	Rate          int64
	Product       *models.Product
	BudgetMinutes *int
}

// standings are what a quote may be, today, to start a project.
var standings = []string{models.QuotePending, models.QuoteApproved}

// standingWords are how a refusal says what a quote that cannot start a
// project is instead.
var standingWords = map[string]apierr.Phrase{
	models.QuoteDraft:    "still a draft",
	models.QuoteDeclined: "declined",
	models.QuoteExpired:  "past its date",
}

// startable is the quote numbered number, as it starts a project for c, or a
// refusal saying why it cannot: it is another customer's, not waiting or
// approved, in another currency than c's, or started one already. The quote
// is locked for the transaction, so that two projects cannot start from it
// at once.
func (s *Service) startable(ctx context.Context, tx *gorm.DB, number string, c *models.Customer) (*Startable, error) {
	var q models.Quote
	if err := db.LockForUpdate(tx.WithContext(ctx)).Where("number = ?", number).Take(&q).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalid("quote", "There is no quote %s.", number)
		}
		return nil, fmt.Errorf("read the quote: %w", err)
	}
	if q.CustomerID != c.ID {
		return nil, invalid("quote", "%s is not a quote to %s.", q.Number, c.Name)
	}
	standing := q.Standing(s.Today())
	if standing != models.QuotePending && standing != models.QuoteApproved {
		return nil, invalid("quote", "%s is %s: a project starts from a quote waiting for an answer, or approved.",
			q.Number, standingWords[standing])
	}
	if q.Currency != c.Currency {
		return nil, invalid("quote", "%s is in %s, and %s is billed in %s.", q.Number, q.Currency, c.Name, c.Currency)
	}
	var started []models.Project
	if err := tx.WithContext(ctx).Select("id", "name").Where("quote_id = ?", q.ID).Limit(1).Find(&started).
		Error; err != nil {
		return nil, fmt.Errorf("look for a project the quote started: %w", err)
	}
	if len(started) > 0 {
		return nil, invalid("quote", "%s started the project %s already.", q.Number, started[0].Name)
	}
	return gives(ctx, tx, q, standing)
}

// startables are the quotes to c that may start a project, the latest first:
// waiting for an answer or approved, in c's currency, and none that started
// one already.
func (s *Service) startables(ctx context.Context, c models.Customer) ([]Startable, error) {
	var found []models.Quote
	started := s.db.Model(&models.Project{}).Select("quote_id").Where("quote_id IS NOT NULL")
	if err := s.db.WithContext(ctx).
		Where("customer_id = ? AND currency = ? AND status IN ? AND id NOT IN (?)", c.ID, c.Currency, standings, started).
		Order("issued_on DESC").Order("id DESC").Find(&found).Error; err != nil {
		return nil, fmt.Errorf("list the quotes a project may start from: %w", err)
	}
	today := s.Today()
	out := []Startable{}
	for _, q := range found {
		standing := q.Standing(today)
		if standing == models.QuoteExpired {
			continue
		}
		got, err := gives(ctx, s.db, q, standing)
		if err != nil {
			return nil, err
		}
		out = append(out, *got)
	}
	return out, nil
}

// gives is what quote q gives a project started from it: a task for each of
// its items, a discount being none, and the price and product of its first
// line for time (a product of that kind), with the hours on every such line,
// to the minute.
func gives(ctx context.Context, tx *gorm.DB, q models.Quote, standing string) (*Startable, error) {
	var lines []models.QuoteLine
	if err := tx.WithContext(ctx).Where("quote_id = ?", q.ID).Order("line_no").Order("id").Find(&lines).
		Error; err != nil {
		return nil, fmt.Errorf("read the quote's lines: %w", err)
	}
	var ids []uint64
	for _, l := range lines {
		if l.ProductID != nil {
			ids = append(ids, *l.ProductID)
		}
	}
	timed := map[uint64]models.Product{}
	if len(ids) > 0 {
		var found []models.Product
		if err := tx.WithContext(ctx).Where("id IN ? AND kind = ?", ids, models.ProductTime).Find(&found).
			Error; err != nil {
			return nil, fmt.Errorf("read the quote's products: %w", err)
		}
		for _, p := range found {
			timed[p.ID] = p
		}
	}
	out := &Startable{Quote: q, Standing: standing, Tasks: []string{}}
	var thousandths int64
	for _, l := range lines {
		if l.Kind != models.LineItem {
			continue
		}
		if l.Description != "" {
			out.Tasks = append(out.Tasks, l.Description)
		}
		if l.ProductID == nil {
			continue
		}
		p, ok := timed[*l.ProductID]
		if !ok {
			continue
		}
		if out.Product == nil {
			out.Product, out.Rate = &p, l.UnitPrice
		}
		thousandths += l.Quantity
	}
	// Quantities are kept in thousandths: 24 hours is 24000.
	if minutes := int((thousandths*60 + 500) / 1000); minutes > 0 {
		out.BudgetMinutes = &minutes
	}
	return out, nil
}
