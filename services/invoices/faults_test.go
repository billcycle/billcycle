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

package invoices_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// Each statement the service sends, failed in turn, is an error that says
// what was being done, and leaves the invoices and the trail as they were: a
// save is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	type call func(t *testing.T, w *world, d *invoices.Draft) error
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string) testsupport.Fault { return testsupport.Fault{Op: o, Table: table} }
	workOut := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.WorkOut(t.Context(), redesign(&d.Customer))
		return err
	}
	create := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Create(t.Context(), sam, redesign(&d.Customer))
		return err
	}
	change := func(t *testing.T, w *world, d *invoices.Draft) error {
		in := redesign(&d.Customer)
		in.Title = "Website redesign, first half"
		_, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, in)
		return err
	}
	same := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, redesign(&d.Customer))
		return err
	}
	del := func(t *testing.T, w *world, d *invoices.Draft) error {
		return w.svc.Delete(t.Context(), sam, d.Invoice.ID)
	}
	get := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.Get(t.Context(), d.Invoice.ID)
		return err
	}
	list := func(t *testing.T, w *world, _ *invoices.Draft) error {
		_, _, err := w.svc.List(t.Context(), invoices.ListOptions{Limit: 10})
		return err
	}
	counts := func(t *testing.T, w *world, _ *invoices.Draft) error {
		_, err := w.svc.Counts(t.Context(), invoices.ListOptions{})
		return err
	}
	find := func(t *testing.T, w *world, _ *invoices.Draft) error {
		_, err := w.svc.Find(t.Context(), "kestrel", 3)
		return err
	}
	byIDs := func(t *testing.T, w *world, d *invoices.Draft) error {
		_, err := w.svc.ByIDs(t.Context(), []uint64{d.Invoice.ID})
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"work out: the customer", q("customers", 0), workOut, "find the customer"},
		{"work out: the rates", q("tax_regions", 0), workOut, "find the tax rates"},

		{"create: the customer", q("customers", 0), create, "find the customer"},
		{"create: the products", q("products", 0), create, "find the products"},
		{"create: the rates", q("tax_regions", 0), create, "find the tax rates"},
		{"create: the draft", op(testsupport.Create, "invoices"), create, "make the draft"},
		{"create: its lines", op(testsupport.Create, "invoice_lines"), create, "write the draft's lines"},
		{"create: its taxes", op(testsupport.Create, "invoice_taxes"), create, "write the draft's taxes"},
		{"create: the trail", op(testsupport.Create, "activity"), create, "record invoices.draft_made"},

		{"change: the customer", q("customers", 0), change, "find the customer"},
		{"change: the products", q("products", 0), change, "find the products"},
		{"change: the rates", q("tax_regions", 0), change, "find the tax rates"},
		{"change: the draft", q("invoices", 0), change, "find the draft"},
		{"change: its lines as they were", q("invoice_lines", 0), change, "read the invoice's lines"},
		{"change: its taxes as they were", q("invoice_taxes", 0), change, "read the invoice's taxes"},
		{"change: saving it", op(testsupport.Update, "invoices"), change, "save the draft"},
		{"change: clearing its lines", op(testsupport.Delete, "invoice_lines"), change, "clear the draft's lines"},
		{"change: clearing its taxes", op(testsupport.Delete, "invoice_taxes"), change, "clear the draft's taxes"},
		{"change: its lines", op(testsupport.Create, "invoice_lines"), change, "write the draft's lines"},
		{"change: its taxes", op(testsupport.Create, "invoice_taxes"), change, "write the draft's taxes"},
		{"change: the trail", op(testsupport.Create, "activity"), change, "record invoices.draft_changed"},
		{"change to nothing: reading it back", q("invoice_lines", 1), same, "read the invoice's lines"},

		{"delete: the draft", q("invoices", 0), del, "find the draft"},
		{"delete: its lines", op(testsupport.Delete, "invoice_lines"), del, "clear the draft's lines"},
		{"delete: its taxes", op(testsupport.Delete, "invoice_taxes"), del, "clear the draft's taxes"},
		{"delete: the draft itself", op(testsupport.Delete, "invoices"), del, "delete the draft"},
		{"delete: the trail", op(testsupport.Create, "activity"), del, "record invoices.draft_deleted"},

		{"get: the draft", q("invoices", 0), get, "find the draft"},
		{"get: its lines", q("invoice_lines", 0), get, "read the invoice's lines"},
		{"get: its taxes", q("invoice_taxes", 0), get, "read the invoice's taxes"},
		{"get: its customer", q("customers", 0), get, "find the invoice's customer"},
		{"get: its products", q("products", 0), get, "find the invoice's products"},

		{"list: counting", q("invoices", 0), list, "count the invoices"},
		{"list: the page", q("invoices", 1), list, "list the invoices"},
		{"list: the customers", q("customers", 0), list, "find the invoices' customers"},
		{"counts: every invoice", q("invoices", 0), counts, "count the invoices"},
		{"counts: the drafts", q("invoices", 1), counts, "count the draft invoices"},
		{"counts: the due", q("invoices", 2), counts, "count the due invoices"},
		{"counts: the overdue", q("invoices", 3), counts, "count the overdue invoices"},
		{"counts: the paid", q("invoices", 4), counts, "count the paid invoices"},
		{"counts: the void", q("invoices", 5), counts, "count the void invoices"},
		{"counts: this year's", q("invoices", 6), counts, "count this year's invoices"},
		{"find: counting", q("invoices", 0), find, "count the invoices found"},
		{"find: by number", q("invoices", 1), find, "find the invoices whose numbers hold what was typed"},
		{"find: the rest", q("invoices", 2), find, "find the invoices found"},
		{"find: the customers", q("customers", 0), find, "find the invoices' customers"},
		{"find: the scheduled sends", q("scheduled_sends", 0), find, "find the drafts' scheduled sends"},
		{"find: whose they are", q("invoices", 3), find, "find whose the invoices found are"},
		{"find: all of theirs", q("invoices", 4), find, "count the customer's invoices"},
		{"owed", q("invoices", 0), func(t *testing.T, w *world, d *invoices.Draft) error {
			_, err := w.svc.Owed(t.Context(), []uint64{d.Customer.ID})
			return err
		}, "find what the customers owe"},
		{"by IDs: the invoices", q("invoices", 0), byIDs, "find the invoices"},
		{"by IDs: the customers", q("customers", 0), byIDs, "find the invoices' customers"},
		{"by IDs: the scheduled sends", q("scheduled_sends", 0), byIDs, "find the drafts' scheduled sends"},
		{"customers with invoices", q("customers", 0), func(t *testing.T, w *world, _ *invoices.Draft) error {
			_, err := w.svc.Customers(t.Context())
			return err
		}, "list the customers with invoices"},
		{"customers on the lists", q("customers", 0), func(t *testing.T, w *world, _ *invoices.Draft) error {
			_, err := w.svc.Billable(t.Context())
			return err
		}, "list the customers on the lists"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			d := w.make(t, redesign(w.kestrel(t)))
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, w, d)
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
