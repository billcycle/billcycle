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
	"maps"
	"slices"
	"strings"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/utils"
)

// WarnPricesKept are the subscriptions that bill a product at the price a
// CSV file changes, which go on billing it at the price they had: the
// file changes no subscription, nor emails anyone the new amount, as the
// product's page does when asked to.
const WarnPricesKept = "prices_kept"

// productKinds are the words a CSV file names each kind of product by: as
// the price list names them, and as other lists often do.
var productKinds = map[string][]string{
	models.ProductGoods:     {"product", "products", "goods"},
	models.ProductService:   {"service", "services"},
	models.ProductTime:      {"time", "hours", "hourly"},
	models.ProductRecurring: {"recurring", "subscription"},
}

// readProducts reads a CSV file of products, a product to a row, each
// matched to one BillCycle holds by its SKU, else by its name, as the
// price list tells them apart, case and runs of spaces aside. A row whose
// product BillCycle holds leaves the product as it is, and is skipped, or
// updates it from its values, where its empty cells change nothing
// (Choices.Existing); every other row is a product to add, as its form
// adds one. What a row says that BillCycle cannot keep stops the import.
func (w *work) readProducts(ctx context.Context) error {
	rows := w.rowsOf()
	var skus, names []string
	for _, r := range rows {
		if key := products.SKUKey(oneLine(r.cells["sku"].value)); key != nil {
			skus = append(skus, *key)
		}
		names = append(names, utils.FoldName(oneLine(r.cells["name"].value)))
	}
	var had []models.Product
	if err := inKeys(ctx, w.s.db, "sku_key", skus, &had); err != nil {
		return fmt.Errorf("read the products the file names: %w", err)
	}
	if err := inKeys(ctx, w.s.db, "name_key", names, &had); err != nil {
		return fmt.Errorf("read the products the file names: %w", err)
	}
	bySKU, byName := map[string]*models.Product{}, map[string]*models.Product{}
	for i := range had {
		p := &had[i]
		if p.SKUKey != nil {
			bySKU[*p.SKUKey] = p
		}
		byName[p.NameKey] = p
	}
	seen := map[uint64]int{}
	// named and coded are the names and the SKUs the rows give (once).
	named, coded := map[string]namedAt{}, map[string]namedAt{}
	var repriced []models.Product
	added := 0
	for _, r := range rows {
		var held *models.Product
		by := "sku"
		if key := products.SKUKey(oneLine(r.cells["sku"].value)); key != nil {
			held = bySKU[*key]
		}
		if held == nil {
			held, by = byName[utils.FoldName(oneLine(r.cells["name"].value))], "name"
		}
		switch {
		case held == nil:
			added++
			f := w.newProduct(r)
			if f != nil && f.Name != "" &&
				r.once(named, "name", utils.FoldName(f.Name), 0, "each product's name is its own") &&
				(f.SKU == "" || r.once(coded, "sku", *products.SKUKey(f.SKU), 0, "each product's SKU is its own")) {
				w.file.Products = append(w.file.Products, *f)
			}
		case seen[held.ID] != 0:
			r.bad("this row is for %s, as line %d is: a product is on one row.", held.Name, seen[held.ID])
		case w.batch.CSV.Existing != ExistingUpdate:
			seen[held.ID] = r.line
			w.beside.skipped++
		default:
			seen[held.ID] = r.line
			set := w.updateProduct(r, held, by)
			if key, ok := set["name_key"].(string); ok {
				r.once(named, "name", key, held.ID, "each product's name is its own")
			}
			if key, ok := set["sku_key"].(*string); ok {
				r.once(coded, "sku", *key, held.ID, "each product's SKU is its own")
			}
			if len(set) == 0 {
				w.beside.unchanged++
				continue
			}
			w.beside.updated++
			w.beside.changes = append(w.beside.changes, &change{table: "products", id: held.ID, set: set})
			if _, ok := set["price"]; ok {
				repriced = append(repriced, *held)
			}
		}
	}
	if !w.batch.CSV.goesTo("name") && added > 0 {
		w.problem("products", 0, "", "the file adds %s, and a new product needs a name: match a column to Name.",
			counted(added, "product"))
	}
	// A row's SKU that a product BillCycle holds has matched that product,
	// so that only a name can be another's.
	if err := w.taken(ctx, "products", "name_key", named,
		"%s is %s, and a product BillCycle holds already is called that: each product's name is its own."); err != nil {
		return err
	}
	return w.pricesKept(ctx, repriced)
}

// newProduct is the product r adds, as an import file gives one: what the
// row does not say is what the product's form gives a new product, a
// taxable product in the business's currency. It is nil when the row says
// what BillCycle cannot keep, which it notes.
func (w *work) newProduct(r *row) *importfile.Product {
	f := &importfile.Product{
		At: r.line, ID: r.id(), Kind: models.ProductGoods, Currency: w.v.General.Currency, Taxable: true,
		Price: "0",
	}
	ok := true
	read := func(good bool) { ok = ok && good }
	// A file with no column of names says so once (readProducts).
	if _, matched := r.cells["name"]; matched {
		name, good := r.text("name", 255)
		if good && name == "" {
			r.bad("%s is empty, and a new product needs a name.", r.cells["name"].column)
			good = false
		}
		f.Name = name
		read(good)
	}
	var good bool
	f.SKU, good = r.text("sku", 64)
	read(good)
	f.Unit, good = r.text("unit", 64)
	read(good)
	f.Description, good = r.long("description", 2000)
	read(good)
	if r.cells.given("kind") {
		f.Kind, good = r.kind("kind")
		read(good)
	}
	// A price is read in the product's currency, once it is one.
	priced := true
	if r.cells.given("currency") {
		f.Currency = utils.NormalizeCurrency(r.cells["currency"].value)
		priced = w.allowsCurrency(r, f.Currency)
		read(priced)
	}
	if r.cells.given("price") && priced {
		price, good := r.price("price", f.Currency)
		f.Price = importfile.MoneyOf(price, f.Currency)
		read(good)
	}
	if r.cells.given("taxable") {
		f.Taxable, good = r.yes("taxable")
		read(good)
	}
	if !ok {
		return nil
	}
	return f
}

// updateProduct is what r changes of p, a product BillCycle holds, as its
// form would change them, by column: only what r gives a value for, the
// rest as it is. What r was matched to p by, its SKU or its name, stays as
// p has it, as a customer's email does. A product keeps the currency it
// was added in, as its form keeps it, and its price is read in that
// currency.
func (w *work) updateProduct(r *row, p *models.Product, by string) map[string]any {
	set := map[string]any{}
	if r.cells.given("name") && by != "name" {
		if name, ok := r.text("name", 255); ok && name != p.Name {
			set["name"], set["name_key"] = name, utils.FoldName(name)
		}
	}
	if r.cells.given("sku") && by != "sku" {
		if sku, ok := r.text("sku", 64); ok {
			set["sku"], set["sku_key"] = sku, products.SKUKey(sku)
		}
	}
	if r.cells.given("kind") {
		if kind, ok := r.kind("kind"); ok {
			setIf(set, "kind", kind, p.Kind)
		}
	}
	if r.cells.given("unit") {
		if unit, ok := r.text("unit", 64); ok {
			setIf(set, "unit", unit, p.Unit)
		}
	}
	if r.cells.given("description") {
		if description, ok := r.long("description", 2000); ok {
			setIf(set, "description", description, p.Description)
		}
	}
	if r.cells.given("currency") {
		c := r.cells["currency"]
		if cur := utils.NormalizeCurrency(c.value); cur != p.Currency {
			r.bad("%s is %s, and %s keeps the currency it was added in, %s: add a product of its own for %s.",
				c.column, cur, p.Name, p.Currency, cur)
			return set
		}
	}
	if r.cells.given("price") {
		if price, ok := r.price("price", p.Currency); ok {
			setIf(set, "price", price, p.Price)
		}
	}
	if r.cells.given("taxable") {
		if yes, ok := r.yes("taxable"); ok {
			setIf(set, "taxable", yes, p.Taxable)
		}
	}
	return set
}

// kind is the kind of product the row's cell at key names, and whether it
// names one.
func (r *row) kind(key string) (string, bool) {
	c := r.cells[key]
	typed := strings.ToLower(oneLine(c.value))
	for kind, words := range productKinds {
		if slices.Contains(words, typed) {
			return kind, true
		}
	}
	r.bad("%s is %q, which is not a kind of product: write Product, Service, Time or Recurring.", c.column, c.value)
	return "", false
}

// price is the row's price for the field key in currency's minor units,
// and whether it is one a product may have: from nothing to the most one
// unit may cost.
func (r *row) price(key, currency string) (int64, bool) {
	n, ok := r.money(key, currency, false)
	if ok && n > products.MaxPrice {
		c := r.cells[key]
		r.bad("%s is %q, which is more than a price can be.", c.column, c.value)
		return 0, false
	}
	return n, ok
}

// pricesKept counts the subscriptions that bill one of repriced at the
// price it had, as they will go on doing (WarnPricesKept): those that run
// again, as the product's page counts those it can change.
func (w *work) pricesKept(ctx context.Context, repriced []models.Product) error {
	was := map[uint64]int64{}
	for _, p := range repriced {
		was[p.ID] = p.Price
	}
	var subs []uint64
	for part := range slices.Chunk(slices.Sorted(maps.Keys(was)), chunk) {
		var lines []models.SubscriptionLine
		if err := w.s.db.WithContext(ctx).Where("product_id IN ? AND kind = ?", part, models.LineItem).
			Find(&lines).Error; err != nil {
			return fmt.Errorf("read the subscriptions that bill the products: %w", err)
		}
		for _, l := range lines {
			if l.UnitPrice == was[*l.ProductID] && !slices.Contains(subs, l.SubscriptionID) {
				subs = append(subs, l.SubscriptionID)
			}
		}
	}
	running := 0
	for part := range slices.Chunk(subs, chunk) {
		var n int64
		if err := w.s.db.WithContext(ctx).Model(&models.Subscription{}).
			Where("id IN ? AND status IN ? AND cancelled_at IS NULL", part,
				[]string{models.SubscriptionScheduled, models.SubscriptionActive, models.SubscriptionPaused}).
			Count(&n).Error; err != nil {
			return fmt.Errorf("count the subscriptions that bill the products: %w", err)
		}
		running += int(n)
	}
	if running > 0 {
		w.warn(WarnPricesKept).Count = running
	}
	return nil
}
