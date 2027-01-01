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
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/utils"
)

// product is a product of the file, checked, as it will be written.
type product struct {
	file *importfile.Product
	row  models.Product
}

// rate is a tax rate of the file: what the taxes that name it keep.
type rate struct {
	name string
	// thousandths is the rate in thousandths of a percent, as a tax keeps
	// it.
	thousandths int
}

// checkProducts works out each product as it will be written: its name
// and SKU each one product's, folded as the price list folds them, its
// price in its currency, which the business must bill in.
func (w *work) checkProducts() {
	names, skus := map[string]*importfile.Product{}, map[string]*importfile.Product{}
	for i := range w.file.Products {
		f := &w.file.Products[i]
		p := &product{file: f, row: models.Product{
			Name: oneLine(f.Name), SKU: oneLine(f.SKU), Kind: f.Kind, Unit: oneLine(f.Unit), Currency: f.Currency,
			Taxable: f.Taxable, Description: strings.TrimSpace(f.Description), ArchivedAt: instantOrNil(f.ArchivedAt),
			CreatedAt: instant(f.CreatedAt, w.now), UpdatedAt: w.now,
		}}
		p.row.NameKey, p.row.SKUKey = utils.FoldName(p.row.Name), products.SKUKey(p.row.SKU)
		bad := func(format string, args ...any) { w.problem("products", f.At, f.ID, format, args...) }
		// The reader has refused a blank name.
		if first, ok := names[p.row.NameKey]; ok {
			bad("its name is that of %s, on line %d: each product's name is its own.", first.ID, first.At)
		} else {
			names[p.row.NameKey] = f
		}
		if p.row.SKUKey != nil {
			if first, ok := skus[*p.row.SKUKey]; ok {
				bad("its SKU is that of %s, on line %d: each product's SKU is its own.", first.ID, first.At)
			} else {
				skus[*p.row.SKUKey] = f
			}
		}
		if w.allows("products", f.At, f.ID, f.Currency) {
			price, ok := f.Price.Minor(f.Currency)
			switch {
			case !ok:
				bad("price has more places than %s has.", f.Currency)
			case price < 0:
				bad("price is below 0.")
			case price > products.MaxPrice:
				bad("price is more than a price can be.")
			}
			p.row.Price = price
		}
		w.products = append(w.products, p)
	}
}

// allows reports whether the business bills in currency, as Settings ›
// General has it, noting a problem with the record of kind at line, with
// id, when it does not: the import never changes those settings.
func (w *work) allows(kind string, line int, id, currency string) bool {
	g := w.v.General
	if currency == g.Currency || (g.CustomersChoose && slices.Contains(g.Offered(), currency)) {
		return true
	}
	if g.CustomersChoose {
		w.problem(kind, line, id, "currency is %s, which is not among those Settings › General offers: %s.", currency,
			strings.Join(g.Offered(), ", "))
	} else {
		w.problem(kind, line, id, "currency is %s, and Settings › General bills every customer in %s.", currency,
			g.Currency)
	}
	return false
}

// checkRates reads the tax rates, which write nothing of their own: each
// tax that names one keeps its name and rate. A CSV file's invoices name
// rates of their own, read with them (csvRate).
func (w *work) checkRates() {
	for _, r := range w.file.TaxRates {
		// The reader has checked the rate is a percentage written as one.
		n, _ := r.Rate.Thousandths()
		w.rates[r.ID] = rate{name: oneLine(r.Name), thousandths: n}
	}
}

// writeProducts writes the products through tx, one at a time, so that
// each is certain of its ID on every engine, each addressed as the price
// list addresses one: by its SKU, or by its name when it has none.
func (w *work) writeProducts(ctx context.Context, tx *gorm.DB) error {
	for _, p := range w.products {
		base := p.row.SKU
		if base == "" {
			base = p.row.Name
		}
		var err error
		if p.row.Slug, err = products.FreeSlug(ctx, tx, utils.Slug(base, "product")); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Create(&p.row).Error; err != nil {
			return fmt.Errorf("write product %s: %w", p.file.ID, err)
		}
		w.setID("products", p.file.ID, p.row.ID)
		w.noteRow("products", p.row.ID, p.file.ID)
	}
	return nil
}
