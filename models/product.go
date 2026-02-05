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

package models

import "time"

// The kinds of product, as the products page offers them: billed every
// period by a subscription, billed by the hour, goods, and work done once.
const (
	ProductRecurring = "recurring"
	ProductTime      = "time"
	ProductGoods     = "product"
	ProductService   = "service"
)

// Product is a line on the business's price list: what a line on an invoice
// is filled in from, which can still be changed on the line.
//
// Its name is one product's, and so is its SKU when it has one. Each is kept
// a second time folded (NameKey, SKUKey), so that "Website care" and
// "website care" are one name on every engine, whatever each engine's own
// comparison does with case. A product without a SKU keeps no SKUKey (NULL),
// which a unique index lets any number of rows do.
//
// A product is archived, never deleted: the invoices it is on keep their
// lines whatever happens to it, and it can be brought back.
type Product struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Slug names the product in admin's addresses (/admin/products/web-care).
	// It is made from the SKU, or from the name when there is none, when the
	// product is added, and kept when either changes, so that an address
	// already copied goes on working.
	Slug    string  `gorm:"column:slug;size:96;not null;uniqueIndex:idx_products_slug"`
	Name    string  `gorm:"column:name;size:255;not null"`
	NameKey string  `gorm:"column:name_key;size:255;not null;uniqueIndex:idx_products_name_key"`
	SKU     string  `gorm:"column:sku;size:64;not null"`
	SKUKey  *string `gorm:"column:sku_key;size:64;uniqueIndex:idx_products_sku_key"`
	// Kind is one of the Product kinds above.
	Kind string `gorm:"column:kind;size:16;not null"`
	// Unit is what one of it is, printed after the quantity on a line: "1
	// month", "3 hours". Empty prints the quantity alone.
	Unit string `gorm:"column:unit;size:64;not null"`
	// Price is what one unit costs, in minor units of Currency, the
	// business's currency when the product was added, which the product
	// keeps. A price is never converted: a business that changes its
	// currency keeps its prices in the old one.
	Price    int64  `gorm:"column:price;not null"`
	Currency string `gorm:"column:currency;size:3;not null"`
	// Taxable is a product whose lines are taxed. It has no rate of its own:
	// the rate is the customer's, as Settings › Taxes sets it.
	Taxable bool `gorm:"column:taxable;not null"`
	// Description is printed under the line, and is empty when there is none.
	Description string `gorm:"column:description;size:2000;not null"`

	// ArchivedAt is when the product was archived, and nil while it is on
	// the price list.
	ArchivedAt *time.Time `gorm:"column:archived_at"`
	CreatedAt  time.Time  `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last changed the product, by the service's
	// clock rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the products table.
func (Product) TableName() string { return "products" }

// Archived reports whether the product is off the price list.
func (p *Product) Archived() bool { return p.ArchivedAt != nil }
