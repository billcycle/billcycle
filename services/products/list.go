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

package products

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// ListOptions say which products a list is of.
type ListOptions struct {
	// Query is found in the name or the SKU.
	Query string
	// Kind is one of Kinds, or "" for every kind.
	Kind string
	// Archived lists the archived products as well as those on the price
	// list, each where its name puts it.
	Archived      bool
	Limit, Offset int
}

// List is a page of products, by name, and how many there are in all with
// the same options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]models.Product, int64, error) {
	q := s.db.WithContext(ctx).Model(&models.Product{})
	if !o.Archived {
		q = q.Where("archived_at IS NULL")
	}
	if o.Kind != "" {
		if !slices.Contains(Kinds(), o.Kind) {
			return nil, 0, apierr.Validation("There is no kind of product %q.", o.Kind)
		}
		q = q.Where("kind = ?", o.Kind)
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = db.Search(q, text, "name", "sku")
	}
	// A session from here, so the count and the page each start from the
	// conditions rather than one from what the other left.
	q = q.Session(&gorm.Session{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the products: %w", err)
	}
	var out []models.Product
	if err := q.Order("name_key").Order("id").Limit(o.Limit).Offset(o.Offset).Find(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list the products: %w", err)
	}
	return out, total, nil
}

// Counts are how many products are on the price list and how many are
// archived, whatever a list's options: the page says how many there are,
// and says how to begin when there are none of either.
type Counts struct {
	All, Archived int64
}

// Counts counts the products on the price list and those off it.
func (s *Service) Counts(ctx context.Context) (Counts, error) {
	var c Counts
	if err := s.db.WithContext(ctx).Model(&models.Product{}).Where("archived_at IS NULL").Count(&c.All).Error; err != nil {
		return Counts{}, fmt.Errorf("count the products: %w", err)
	}
	if err := s.db.WithContext(ctx).Model(&models.Product{}).Where("archived_at IS NOT NULL").
		Count(&c.Archived).Error; err != nil {
		return Counts{}, fmt.Errorf("count the archived products: %w", err)
	}
	return c, nil
}
