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

package products_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/products"
)

// A product is added as the form sent it, tidied, priced in the business's
// currency, addressed by its SKU, and recorded on the trail.
func TestAddingAProduct(t *testing.T) {
	w := newWorld(t)
	in := websiteCare()
	in.Name, in.SKU, in.Unit = "  Website   care ", " WEB-CARE ", " month "
	p := w.add(t, in)

	got := w.stored(t, p.ID)
	if got.Slug != "web-care" || got.Name != "Website care" || got.NameKey != "website care" || got.SKU != "WEB-CARE" ||
		got.SKUKey == nil || *got.SKUKey != "web-care" || got.Kind != models.ProductRecurring || got.Unit != "month" ||
		got.Price != 7900 || got.Currency != "USD" || got.Taxable || got.Description != websiteCare().Description ||
		got.Archived() || !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) {
		t.Fatalf("stored = %+v", got)
	}
	entries := w.entries(t)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	e := entries[0]
	if e.Action != products.ActionAdded || e.ActorName != "Sam Ortiz" || e.SubjectKind != models.SubjectProduct ||
		e.SubjectID == nil || *e.SubjectID != p.ID || e.CustomerID != nil ||
		e.Details != `{"name":"Website care","slug":"web-care"}` {
		t.Errorf("entry = %+v", e)
	}
}

// A product with no SKU is addressed by its name, and any number of products
// can be without one.
func TestAProductWithoutASKU(t *testing.T) {
	w := newWorld(t)
	first := w.add(t, products.Input{Name: "On-site visit", Kind: models.ProductService, Unit: "visit", Price: 9500})
	second := w.add(t, products.Input{Name: "Website setup", Kind: models.ProductService, Price: 60000})
	if first.Slug != "on-site-visit" || first.SKU != "" || first.SKUKey != nil || second.Slug != "website-setup" ||
		second.SKUKey != nil || second.Unit != "" {
		t.Fatalf("added %+v and %+v", first, second)
	}
}

// Two products whose SKUs or names make one address are told apart by a
// number, and none takes the address of the form for a new product.
func TestEveryProductHasAnAddressOfItsOwn(t *testing.T) {
	w := newWorld(t)
	tests := []struct {
		in   products.Input
		want string
	}{
		{products.Input{Name: "Website care", SKU: "WEB-CARE", Kind: models.ProductRecurring}, "web-care"},
		// Another SKU, but one that makes the same address.
		{products.Input{Name: "Web care, the old plan", SKU: "WEB CARE", Kind: models.ProductRecurring}, "web-care-2"},
		{products.Input{Name: "Web care", Kind: models.ProductRecurring}, "web-care-3"},
		{products.Input{Name: "New", Kind: models.ProductService}, "new-2"},
		{products.Input{Name: "***", Kind: models.ProductService}, "product"},
		{products.Input{Name: "&&&", Kind: models.ProductService}, "product-2"},
	}
	for _, tt := range tests {
		if p := w.add(t, tt.in); p.Slug != tt.want {
			t.Errorf("%q is at %q, want %q", tt.in.Name, p.Slug, tt.want)
		}
	}
}

// Each field of the form is checked, and a refusal names the field the form
// shows it under. Nothing is written.
func TestTheFormIsChecked(t *testing.T) {
	tests := []struct {
		name   string
		change func(*products.Input)
		field  string
		says   string
	}{
		{"no name", func(in *products.Input) { in.Name = "  " }, "name", "A product needs a name."},
		{"a name too long", func(in *products.Input) { in.Name = strings.Repeat("a", 256) }, "name", "That is too long: 255 characters at most."},
		{"a name that is not text", func(in *products.Input) { in.Name = "Web\xffcare" }, "name", "That is not text."},
		{"a SKU too long", func(in *products.Input) { in.SKU = strings.Repeat("A", 65) }, "sku", "That is too long: 64 characters at most."},
		{"a kind there is not", func(in *products.Input) { in.Kind = "subscription" }, "kind", `There is no kind of product "subscription".`},
		{"no kind", func(in *products.Input) { in.Kind = "" }, "kind", `There is no kind of product "".`},
		{"a unit too long", func(in *products.Input) { in.Unit = strings.Repeat("u", 65) }, "unit", "That is too long: 64 characters at most."},
		{"a price below nothing", func(in *products.Input) { in.Price = -1 }, "price", "A price cannot be less than nothing."},
		{"a price too high", func(in *products.Input) { in.Price = products.MaxPrice + 1 }, "price", "That is more than a price can be."},
		{"a description too long", func(in *products.Input) { in.Description = strings.Repeat("d", 2001) }, "description", "That is too long: 2000 characters at most."},
		{"a description that is not text", func(in *products.Input) { in.Description = "Up\xffdates" }, "description", "That is not text."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			in := websiteCare()
			tt.change(&in)
			_, err := w.svc.Add(t.Context(), sam, in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
				t.Fatalf("Add = %v (field %q), want %q under %s", err, field, tt.says, tt.field)
			}
			if snap := w.snapshot(t); snap != "[]\n0 entries" {
				t.Errorf("after the refusal %s, want nothing", snap)
			}
		})
	}
}

// The most a price can be, and nothing at all, are prices; a description's
// lines are kept as typed, trimmed at either end.
func TestTheEdgesOfAProduct(t *testing.T) {
	w := newWorld(t)
	in := workstation()
	in.Price = products.MaxPrice
	in.Description = "\n  Intel Core i7, 16 GB.\n\nThree years' warranty.  \n"
	p := w.add(t, in)
	free := w.add(t, products.Input{Name: "Consultation", Kind: models.ProductService})
	if p.Price != products.MaxPrice || p.Description != "Intel Core i7, 16 GB.\n\nThree years' warranty." || free.Price != 0 {
		t.Fatalf("added %+v and %+v", p, free)
	}
}

// A name, and a SKU, are one product's, however each is capitalised or
// spaced, and an archived product keeps its own: the refusal says so under
// the field and names the product that has it.
func TestANameOrASKUIsOneProducts(t *testing.T) {
	tests := []struct {
		name     string
		in       products.Input
		archived bool
		field    string
		says     string
	}{
		{"the name", products.Input{Name: "website  CARE", Kind: models.ProductService}, false,
			"name", "Another product is called that."},
		{"an archived product's name", products.Input{Name: "Website care", Kind: models.ProductService}, true,
			"name", "An archived product is called that: bring it back rather than add it again."},
		{"the SKU", products.Input{Name: "Website care plus", SKU: "web-care", Kind: models.ProductService}, false,
			"sku", "Website care has that SKU."},
		{"an archived product's SKU", products.Input{Name: "Website care plus", SKU: "Web-Care", Kind: models.ProductService}, true,
			"sku", "Website care, which is archived, has that SKU."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			first := w.add(t, websiteCare())
			if tt.archived {
				if _, err := w.svc.Archive(t.Context(), sam, first.Slug); err != nil {
					t.Fatal(err)
				}
			}
			before := w.snapshot(t)
			_, err := w.svc.Add(t.Context(), sam, tt.in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeConflict || field != tt.field || e.Message != tt.says ||
				e.Details["slug"] != "web-care" || e.Details["name"] != "Website care" || e.Details["archived"] != tt.archived {
				t.Fatalf("Add = %v %v, want %q under %s, naming Website care", err, e.Details, tt.says, tt.field)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}

			// A product changed to the name or the SKU is refused alike.
			other := w.add(t, products.Input{Name: "Hosting & care", SKU: "HOST-CARE", Kind: models.ProductRecurring})
			change := tt.in
			change.Name = strings.Replace(change.Name, "Website care plus", "Hosting & care", 1)
			if tt.field == "sku" {
				change.Name = "Hosting & care"
			}
			_, err = w.svc.Change(t.Context(), sam, other.Slug, change)
			if e, field := refusal(t, err); e.Code != apierr.CodeConflict || field != tt.field || e.Message != tt.says {
				t.Fatalf("Change = %v, want %q under %s", err, tt.says, tt.field)
			}
		})
	}
}

// A change is saved, and the trail names the fields that changed, with the
// price before and after when it is one of them. The product keeps its
// address and its currency, whatever the business's is now.
func TestChangingAProduct(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, websiteCare())
	w.clock = now.Add(time.Hour)
	w.rules.v.General.Currency = "CAD"

	in := websiteCare()
	in.SKU, in.Unit, in.Price, in.Taxable = "CARE-1", "site / month", 8500, true
	changed, err := w.svc.Change(t.Context(), sam, p.Slug, in)
	if err != nil {
		t.Fatal(err)
	}
	got := w.stored(t, p.ID)
	if changed.Slug != "web-care" || got.Slug != "web-care" || got.SKU != "CARE-1" || got.SKUKey == nil ||
		*got.SKUKey != "care-1" || got.Unit != "site / month" || got.Price != 8500 || !got.Taxable ||
		got.Currency != "USD" || !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(w.clock) {
		t.Fatalf("stored = %+v", got)
	}
	entries := w.entries(t)
	e := entries[len(entries)-1]
	var details map[string]any
	if err := json.Unmarshal([]byte(e.Details), &details); err != nil {
		t.Fatal(err)
	}
	fields, _ := details["fields"].([]any)
	if e.Action != products.ActionChanged || len(entries) != 2 || e.SubjectID == nil || *e.SubjectID != p.ID ||
		!slices.Equal(fields, []any{"sku", "unit", "price", "taxable"}) || details["price_before"] != float64(7900) ||
		details["price_after"] != float64(8500) || details["currency"] != "USD" || details["slug"] != "web-care" {
		t.Errorf("entry = %+v", e)
	}

	// Without the price among them, the trail has no prices; and without a
	// SKU, the product keeps no SKU key.
	in.SKU, in.Kind = "", models.ProductService
	if _, err := w.svc.Change(t.Context(), sam, p.Slug, in); err != nil {
		t.Fatal(err)
	}
	last := w.entries(t)[2]
	if last.Details != `{"fields":["sku","kind"],"name":"Website care","slug":"web-care"}` || w.stored(t, p.ID).SKUKey != nil {
		t.Errorf("entry = %s, stored %+v", last.Details, w.stored(t, p.ID))
	}
}

// A change the form refuses writes nothing.
func TestAChangeTheFormRefuses(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, websiteCare())
	before := w.snapshot(t)
	in := websiteCare()
	in.Price = -100
	_, err := w.svc.Change(t.Context(), sam, p.Slug, in)
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "price" {
		t.Fatalf("Change = %v, want the price refused", err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
	}
}

// The form sent as it is changes nothing and writes nothing, and a name
// changed only in case is a change, which does not clash with itself.
func TestAChangeThatChangesNothing(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, websiteCare())
	w.clock = now.Add(time.Hour)
	if _, err := w.svc.Change(t.Context(), sam, p.Slug, websiteCare()); err != nil {
		t.Fatal(err)
	}
	if got := w.stored(t, p.ID); !got.UpdatedAt.Equal(now) || len(w.entries(t)) != 1 {
		t.Fatalf("an empty change wrote %+v and %d entries", got, len(w.entries(t)))
	}
	in := websiteCare()
	in.Name, in.SKU = "Website Care", "web-care"
	changed, err := w.svc.Change(t.Context(), sam, p.Slug, in)
	if err != nil || changed.Name != "Website Care" || changed.SKU != "web-care" {
		t.Fatalf("Change = %+v, %v", changed, err)
	}
}

// What more a change does is done once the product is saved, in its
// transaction, given the product as it was and as it is; when that fails,
// the product and the trail stay as they were. A change that changes
// nothing does nothing more.
func TestWhatMoreAChangeDoes(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, websiteCare())
	var seen [][2]int64
	also := func(ctx context.Context, tx *gorm.DB, before, after models.Product) error {
		var stored models.Product
		if err := tx.WithContext(ctx).Take(&stored, after.ID).Error; err != nil {
			return err
		}
		seen = append(seen, [2]int64{before.Price, stored.Price})
		return nil
	}
	if _, err := w.svc.Change(t.Context(), sam, p.Slug, websiteCare(), also); err != nil || len(seen) != 0 {
		t.Fatalf("a change of nothing did more: %v (%v)", seen, err)
	}
	in := websiteCare()
	in.Price = 8500
	if _, err := w.svc.Change(t.Context(), sam, p.Slug, in, also); err != nil ||
		!slices.Equal(seen, [][2]int64{{7900, 8500}}) {
		t.Fatalf("saw %v (%v), want the price it had and the one saved", seen, err)
	}

	before := w.snapshot(t)
	failing := errors.New("the subscriptions could not change")
	in.Price = 9000
	_, err := w.svc.Change(t.Context(), sam, p.Slug, in,
		func(context.Context, *gorm.DB, models.Product, models.Product) error { return failing })
	if !errors.Is(err, failing) {
		t.Fatalf("Change = %v, want the failure", err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
	}
}

// A product is archived and brought back, each once, and either is found by
// its address meanwhile. Doing either again changes nothing.
func TestArchivingAndBringingBack(t *testing.T) {
	w := newWorld(t)
	p := w.add(t, websiteCare())
	w.clock = now.Add(time.Hour)
	archived, err := w.svc.Archive(t.Context(), sam, p.Slug)
	if err != nil || archived.ArchivedAt == nil || !archived.ArchivedAt.Equal(w.clock) {
		t.Fatalf("Archive = %+v, %v", archived, err)
	}
	if _, err := w.svc.Archive(t.Context(), sam, p.Slug); err != nil {
		t.Fatal(err)
	}
	found, err := w.svc.Get(t.Context(), p.Slug)
	if err != nil || !found.Archived() || !found.UpdatedAt.Equal(w.clock) {
		t.Fatalf("Get = %+v, %v", found, err)
	}
	restored, err := w.svc.Restore(t.Context(), sam, p.Slug)
	if again := w.stored(t, p.ID); err != nil || restored.Archived() || again.Archived() {
		t.Fatalf("Restore = %+v, %v", restored, err)
	}
	if _, err := w.svc.Restore(t.Context(), sam, p.Slug); err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, e := range w.entries(t) {
		actions = append(actions, e.Action)
		if e.SubjectID == nil || *e.SubjectID != p.ID {
			t.Errorf("%s is about %v, want the product", e.Action, e.SubjectID)
		}
	}
	if want := []string{products.ActionAdded, products.ActionArchived, products.ActionRestored}; !slices.Equal(actions, want) {
		t.Errorf("trail = %q, want %q", actions, want)
	}

	// An archived product is changed as one on the list is.
	if _, err := w.svc.Archive(t.Context(), sam, p.Slug); err != nil {
		t.Fatal(err)
	}
	in := websiteCare()
	in.Price = 8500
	if changed, err := w.svc.Change(t.Context(), sam, p.Slug, in); err != nil || changed.Price != 8500 || !changed.Archived() {
		t.Fatalf("Change of an archived product = %+v, %v", changed, err)
	}
}

// A product there is not is not found, by any of the ways to reach one.
func TestAProductThereIsNot(t *testing.T) {
	w := newWorld(t)
	for name, do := range map[string]func() error{
		"get": func() error { _, err := w.svc.Get(t.Context(), "web-care"); return err },
		"change": func() error {
			_, err := w.svc.Change(t.Context(), sam, "web-care", websiteCare())
			return err
		},
		"archive": func() error { _, err := w.svc.Archive(t.Context(), sam, "web-care"); return err },
		"restore": func() error { _, err := w.svc.Restore(t.Context(), sam, "web-care"); return err },
	} {
		if e, _ := refusal(t, do()); e.Code != apierr.CodeNotFound || e.Message != `There is no product "web-care".` {
			t.Errorf("%s = %v, want it not found", name, e)
		}
	}
}

// The form is told the business's currency, which a new product is priced
// in, and how tax is charged, as the settings stand.
func TestTheFormsDefaults(t *testing.T) {
	w := newWorld(t)
	if d := w.svc.Defaults(); d.Currency != "USD" || d.TaxBy != "location" {
		t.Fatalf("Defaults = %+v", d)
	}
	w.rules.v.General.Currency, w.rules.v.Taxes.By = "CAD", "one_rate"
	if d := w.svc.Defaults(); d.Currency != "CAD" || d.TaxBy != "one_rate" {
		t.Fatalf("Defaults after the settings changed = %+v", d)
	}
}

// The kinds are offered in the page's order.
func TestTheKinds(t *testing.T) {
	if got := products.Kinds(); !slices.Equal(got, []string{"recurring", "time", "product", "service"}) {
		t.Fatalf("Kinds = %q", got)
	}
}
