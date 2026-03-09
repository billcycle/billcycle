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

package customers

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// searching narrows q to the customers text is found in: their name, their
// contact, their email or their phone. The list and admin's search box find
// customers by this one rule, so that the box's "All N customers" leads to a
// list of the same N.
func searching(q *gorm.DB, text string) *gorm.DB {
	return db.Search(q, text, "name", "contact", "email", "phone")
}

// Find is up to limit of the customers on the lists that text is found in,
// as the list finds them, and how many there are in all. Those whose name
// starts with text come first, then the rest, each by name: somebody typing
// "harb" is after Harbor & Pine before Pine Harbor, and before a customer
// whose contact is a Harbison.
func (s *Service) Find(ctx context.Context, text string, limit int) ([]models.Customer, int64, error) {
	text = strings.TrimSpace(text)
	listed := func() *gorm.DB {
		return s.db.WithContext(ctx).Model(&models.Customer{}).Where("archived_at IS NULL")
	}
	var total int64
	if err := searching(listed(), text).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the customers found: %w", err)
	}
	out := []models.Customer{}
	if total == 0 {
		return out, 0, nil
	}
	if err := db.Prefix(listed(), "name", text).Order("name_key").Order("id").Limit(limit).
		Find(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("find the customers whose names start with what was typed: %w", err)
	}
	// Fewer than limit start with text, so every one that does is in out,
	// and the rest are what else text is found in.
	if len(out) < limit {
		rest := searching(listed(), text)
		if len(out) > 0 {
			ids := make([]uint64, 0, len(out))
			for _, c := range out {
				ids = append(ids, c.ID)
			}
			rest = rest.Where("id NOT IN ?", ids)
		}
		var more []models.Customer
		if err := rest.Order("name_key").Order("id").Limit(limit - len(out)).Find(&more).Error; err != nil {
			return nil, 0, fmt.Errorf("find the customers found: %w", err)
		}
		out = append(out, more...)
	}
	return out, total, nil
}

// Nearest is the customer on the lists whose name is nearest to text, for a
// search that found nothing to offer instead ("Did you mean"), or nil when
// none is near enough. Near is a few slips of typing (utils.EditDistance)
// from the name, or from as many of its words in a row as text has: one for
// up to five letters, two up to nine, three beyond. Under three letters
// almost every name is that near, so nothing is offered; of two as near, the
// first by name is.
func (s *Service) Nearest(ctx context.Context, text string) (*models.Customer, error) {
	typed := utils.FoldName(text)
	letters := len([]rune(typed))
	if letters < 3 {
		return nil, nil
	}
	allowed := 3
	switch {
	case letters <= 5:
		allowed = 1
	case letters <= 9:
		allowed = 2
	}
	// Every name on the lists is read, and only what a suggestion shows of
	// it: a business has hundreds of customers, or a few thousand, and a
	// distance is worked out in microseconds.
	var all []models.Customer
	if err := s.db.WithContext(ctx).Select("id", "slug", "name", "name_key", "contact", "email").
		Where("archived_at IS NULL").Order("name_key").Order("id").Find(&all).Error; err != nil {
		return nil, fmt.Errorf("read the customers' names: %w", err)
	}
	words := len(strings.Fields(typed))
	var nearest *models.Customer
	best := allowed + 1
	for i := range all {
		if d := distance(typed, words, all[i].NameKey); d < best {
			nearest, best = &all[i], d
		}
	}
	return nearest, nil
}

// distance is how near typed, of words words, is to the folded name: to the
// whole of it, or to the nearest run of as many of its words.
func distance(typed string, words int, name string) int {
	d := utils.EditDistance(typed, name)
	parts := strings.Fields(name)
	for i := 0; i+words <= len(parts); i++ {
		d = min(d, utils.EditDistance(typed, strings.Join(parts[i:i+words], " ")))
	}
	return d
}

// BySlugs is the customers whose address names are among slugs, archived or
// not, in no order. A slug no customer has is left out.
func (s *Service) BySlugs(ctx context.Context, slugs []string) ([]models.Customer, error) {
	out := []models.Customer{}
	if len(slugs) == 0 {
		return out, nil
	}
	if err := s.db.WithContext(ctx).Where("slug IN ?", slugs).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("find the customers: %w", err)
	}
	return out, nil
}
