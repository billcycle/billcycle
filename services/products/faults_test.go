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
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/testsupport"
)

// Each statement the service sends, failed in turn, is an error that says
// what was being done, and leaves the products and the trail as they were: a
// change is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	type call func(w *world, p, archived *models.Product) error
	add := func(w *world, _, _ *models.Product) error {
		_, err := w.svc.Add(t.Context(), sam, products.Input{Name: "IT support", SKU: "IT-HR", Kind: models.ProductTime})
		return err
	}
	rename := func(w *world, p, _ *models.Product) error {
		in := websiteCare()
		in.Name, in.SKU, in.Price = "Website care plus", "WEB-CARE-PLUS", 8500
		_, err := w.svc.Change(t.Context(), sam, p.Slug, in)
		return err
	}
	archive := func(w *world, p, _ *models.Product) error {
		_, err := w.svc.Archive(t.Context(), sam, p.Slug)
		return err
	}
	restore := func(w *world, _, archived *models.Product) error {
		_, err := w.svc.Restore(t.Context(), sam, archived.Slug)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"add: looking for the name", testsupport.Fault{Op: testsupport.Query, Table: "products"}, add, "look for a product with that name"},
		{"add: looking for the SKU", testsupport.Fault{Op: testsupport.Query, Table: "products", After: 1}, add, "look for a product with that sku"},
		{"add: looking for an address", testsupport.Fault{Op: testsupport.Query, Table: "products", After: 2}, add, "look for a free address"},
		{"add: the product", testsupport.Fault{Op: testsupport.Create, Table: "products"}, add, "add the product"},
		{"add: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, add, "record products.added"},

		{"change: reading the product", testsupport.Fault{Op: testsupport.Query, Table: "products"}, rename, "read the product"},
		{"change: looking for the name", testsupport.Fault{Op: testsupport.Query, Table: "products", After: 1}, rename, "look for a product with that name"},
		{"change: the product", testsupport.Fault{Op: testsupport.Update, Table: "products"}, rename, "change the product"},
		{"change: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, rename, "record products.changed"},

		{"archive: reading the product", testsupport.Fault{Op: testsupport.Query, Table: "products"}, archive, "read the product"},
		{"archive: the product", testsupport.Fault{Op: testsupport.Update, Table: "products"}, archive, "archive the product"},
		{"archive: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, archive, "record products.archived"},
		{"restore: the product", testsupport.Fault{Op: testsupport.Update, Table: "products"}, restore, "restore the product"},

		{"get", testsupport.Fault{Op: testsupport.Query, Table: "products"}, func(w *world, p, _ *models.Product) error {
			_, err := w.svc.Get(t.Context(), p.Slug)
			return err
		}, "read the product"},
		{"list: counting", testsupport.Fault{Op: testsupport.Query, Table: "products"}, func(w *world, _, _ *models.Product) error {
			_, _, err := w.svc.List(t.Context(), products.ListOptions{Limit: 10})
			return err
		}, "count the products"},
		{"list: the page", testsupport.Fault{Op: testsupport.Query, Table: "products", After: 1}, func(w *world, _, _ *models.Product) error {
			_, _, err := w.svc.List(t.Context(), products.ListOptions{Limit: 10})
			return err
		}, "list the products"},
		{"counts: on the price list", testsupport.Fault{Op: testsupport.Query, Table: "products"}, func(w *world, _, _ *models.Product) error {
			_, err := w.svc.Counts(t.Context())
			return err
		}, "count the products"},
		{"counts: archived", testsupport.Fault{Op: testsupport.Query, Table: "products", After: 1}, func(w *world, _, _ *models.Product) error {
			_, err := w.svc.Counts(t.Context())
			return err
		}, "count the archived products"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			p := w.add(t, websiteCare())
			archived := w.add(t, workstation())
			if _, err := w.svc.Archive(t.Context(), sam, archived.Slug); err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w, p, archived)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Two requests saving one name at the same moment both pass the check before
// either is written, and the index refuses the second, which a test stands
// for by failing the statement as the index would. Its request is told to
// save again, and nothing of it is written.
func TestTheIndexHasTheLastWord(t *testing.T) {
	duplicate := func(op testsupport.Op) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: "products", Err: gorm.ErrDuplicatedKey}
	}
	t.Run("adding", func(t *testing.T) {
		w := newWorld(t)
		testsupport.Fail(t, w.db, duplicate(testsupport.Create))
		_, err := w.svc.Add(t.Context(), sam, websiteCare())
		if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != "Another product was saved at the same moment. Save again." {
			t.Fatalf("Add = %v, want to be asked to save again", err)
		}
		if snap := w.snapshot(t); snap != "[]\n0 entries" {
			t.Errorf("after the race %s, want nothing", snap)
		}
	})
	t.Run("changing", func(t *testing.T) {
		w := newWorld(t)
		p := w.add(t, websiteCare())
		before := w.snapshot(t)
		testsupport.Fail(t, w.db, duplicate(testsupport.Update))
		in := websiteCare()
		in.Name = "Website care plus"
		_, err := w.svc.Change(t.Context(), sam, p.Slug, in)
		if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != "Another product was saved at the same moment. Save again." {
			t.Fatalf("Change = %v, want to be asked to save again", err)
		}
		if after := w.snapshot(t); after != before {
			t.Errorf("the race changed what was there:\nbefore %s\nafter  %s", before, after)
		}
	})
}

// Without a clock of its own, the service keeps the time in UTC.
func TestTheServiceKeepsTimeInUTC(t *testing.T) {
	gdb := newWorld(t).db
	svc := products.New(gdb, business(), products.Options{}, testsupport.Logger())
	p, err := svc.Add(t.Context(), sam, websiteCare())
	if err != nil {
		t.Fatal(err)
	}
	if p.CreatedAt.Location() != time.UTC || time.Since(p.CreatedAt) > time.Minute {
		t.Fatalf("CreatedAt = %v, want now in UTC", p.CreatedAt)
	}
}
