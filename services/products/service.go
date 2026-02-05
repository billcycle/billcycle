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

// Package products keeps the business's price list: what each product is
// called and what one costs, what kind of thing it is, and whether its lines
// are taxed. A line on an invoice is filled in from a product, and can still
// be changed there.
//
// A product's name is one product's, and so is its SKU when it has one:
// adding or changing one that clashes is refused, naming the product that
// has it. Products are archived, never deleted, so that the invoices they
// are on keep their lines.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package products

import (
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// The actions the trail records.
const (
	ActionAdded    = "products.added"
	ActionChanged  = "products.changed"
	ActionArchived = "products.archived"
	ActionRestored = "products.restored"
)

// Kinds are the kinds of product, in the order the page offers them.
func Kinds() []string {
	return []string{models.ProductRecurring, models.ProductTime, models.ProductGoods, models.ProductService}
}

// Settings is where the service reads the business's rules: the currency a
// new product is priced in, and how tax is charged, which the form's words
// follow.
type Settings interface {
	Current() settings.Values
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service keeps the price list.
type Service struct {
	db       *gorm.DB
	settings Settings
	now      func() time.Time
	log      *slog.Logger
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, settings: st, now: now, log: log.With("component", "products")}
}

// Defaults are what the product form needs beyond the products themselves:
// the currency a new product is priced in, the business's (Settings ›
// General), and how tax is charged (Settings › Taxes), which says where a
// taxable line's rate comes from.
type Defaults struct {
	Currency string
	TaxBy    string
}

// Defaults are the form's, as the settings stand.
func (s *Service) Defaults() Defaults {
	v := s.settings.Current()
	return Defaults{Currency: v.General.Currency, TaxBy: v.Taxes.By}
}
