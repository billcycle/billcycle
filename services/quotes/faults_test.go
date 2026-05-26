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

package quotes_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// A statement the database refuses is the server's failure, said as what
// was being done, never as the client's fault, and a failed save leaves the
// quotes, their lines and the trail as they were.
func TestWhenTheDatabaseFails(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	on := func(op testsupport.Op, table string) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: table}
	}
	type do func(ctx context.Context, w *world, in quotes.Input) error
	create := func(ctx context.Context, w *world, in quotes.Input) error {
		_, err := w.svc.Create(ctx, w.as("sam"), in)
		return err
	}
	change := func(ctx context.Context, w *world, in quotes.Input) error {
		in.Title = "Online store, phase 2"
		_, err := w.svc.Change(ctx, w.as("sam"), "QUO-2026-0001", in)
		return err
	}
	resave := func(ctx context.Context, w *world, in quotes.Input) error {
		_, err := w.svc.Change(ctx, w.as("sam"), "QUO-2026-0001", in)
		return err
	}
	remove := func(ctx context.Context, w *world, _ quotes.Input) error {
		return w.svc.Delete(ctx, w.as("sam"), "QUO-2026-0001")
	}
	get := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, err := w.svc.Get(ctx, "QUO-2026-0001")
		return err
	}
	pdf := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, err := w.svc.PDF(ctx, "QUO-2026-0001")
		return err
	}
	workOut := func(ctx context.Context, w *world, in quotes.Input) error {
		_, err := w.svc.WorkOut(ctx, in)
		return err
	}
	list := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, _, err := w.svc.List(ctx, quotes.ListOptions{Limit: 20})
		return err
	}
	counts := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, err := w.svc.Counts(ctx, quotes.ListOptions{})
		return err
	}
	waiting := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, err := w.svc.Waiting(ctx)
		return err
	}
	figures := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, err := w.svc.Figures(ctx)
		return err
	}
	customers := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, err := w.svc.Customers(ctx)
		return err
	}
	byNumbers := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, err := w.svc.ByNumbers(ctx, []string{"QUO-2026-0001"})
		return err
	}
	choices := func(ctx context.Context, w *world, _ quotes.Input) error {
		_, err := w.svc.Choices(ctx)
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    do
		says  string
	}{
		{"finding the customer", q("customers", 0), create, "find the customer"},
		{"finding who prepared it", q("staff", 0), create, "find who prepared the quote"},
		{"finding its products", q("products", 0), create, ""},
		{"numbering it", q("counters", 0), create, "quote count"},
		{"making it", on(testsupport.Create, "quotes"), create, "make the quote"},
		{"writing its lines", on(testsupport.Create, "quote_lines"), create, "write the quote's lines"},
		{"writing its taxes", on(testsupport.Create, "quote_taxes"), create, "write the quote's taxes"},
		{"the trail of making it", on(testsupport.Create, "activity"), create, "record quotes.draft_made"},
		{"finding the draft", q("quotes", 0), change, "find quote QUO-2026-0001"},
		{"locking the draft", q("quotes", 1), change, "find quote QUO-2026-0001"},
		{"reading its lines", q("quote_lines", 0), change, "read the quote's lines"},
		{"reading its taxes", q("quote_taxes", 0), change, "read the quote's taxes"},
		{"saving it", on(testsupport.Update, "quotes"), change, "save the quote"},
		{"clearing its lines", on(testsupport.Delete, "quote_lines"), change, "clear the quote's lines"},
		{"clearing its taxes", on(testsupport.Delete, "quote_taxes"), change, "clear the quote's taxes"},
		{"writing its lines again", on(testsupport.Create, "quote_lines"), change, "write the quote's lines"},
		{"the trail of changing it", on(testsupport.Create, "activity"), change, "record quotes.draft_changed"},
		{"reading it as it was", q("customers", 1), resave, "find the quote's customer"},
		{"locking the draft to delete", q("quotes", 0), remove, "find quote QUO-2026-0001"},
		{"clearing its parts", on(testsupport.Delete, "quote_lines"), remove, "clear the quote's lines"},
		{"deleting it", on(testsupport.Delete, "quotes"), remove, "delete the quote"},
		{"the trail of deleting it", on(testsupport.Create, "activity"), remove, "record quotes.draft_deleted"},
		{"reading its preparer", q("staff", 0), get, "find who prepared the quote"},
		{"reading its products", q("products", 0), get, "find the quote's products"},
		{"reading its parts", q("quote_lines", 0), get, "read the quote's lines"},
		{"drawing it", q("quote_lines", 0), pdf, "read the quote's lines"},
		{"working out a customer's", q("customers", 0), workOut, "find the customer"},
		{"counting the list", q("quotes", 0), list, "count the quotes"},
		{"listing", q("quotes", 1), list, "list the quotes"},
		{"the list's customers", q("customers", 0), list, "find the quotes' customers"},
		{"counting the tabs", q("quotes", 0), counts, "count the quotes"},
		{"counting a tab", q("quotes", 1), counts, "count the draft quotes"},
		{"counting the year", q("quotes", 6), counts, "count this year's quotes"},
		{"counting the waiting", q("quotes", 0), waiting, "count the quotes waiting on customers"},
		{"adding up the waiting", q("quotes", 0), figures, "add up the quotes"},
		{"adding up the approved", q("quotes", 1), figures, "add up the quotes"},
		{"counting the decided", q("quotes", 2), figures, "count this year's quotes decided"},
		{"counting the drafts", q("quotes", 3), figures, "count the drafts"},
		{"finding the newest draft", q("quotes", 4), figures, "find the newest draft"},
		{"the newest draft's customer", q("customers", 0), figures, "find the quotes' customers"},
		{"the filter's customers", q("customers", 0), customers, "list the customers with quotes"},
		{"finding quotes by number", q("quotes", 0), byNumbers, "find the quotes"},
		{"their customers", q("customers", 0), byNumbers, "find the quotes' customers"},
		{"the next number", q("counters", 0), choices, "read the counts"},
		{"the customers offered", q("customers", 0), choices, "list the customers on the lists"},
		{"who writes quotes", q("staff", 0), choices, "list who writes quotes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			w.product(t, "hosting", "Hosting", 15000)
			in := store(c)
			in.Lines[2].Product = "hosting"
			w.create(t, w.as("sam"), in)
			before := w.rows(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t.Context(), w, in)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.rows(t); after != before {
				t.Errorf("a failed statement left %s, from %s", after, before)
			}
		})
	}
}

// rows counts the quotes, their lines and taxes, and the trail's entries,
// and says the first quote's title.
func (w *world) rows(t *testing.T) string {
	t.Helper()
	var n [4]int64
	for i, m := range []any{&models.Quote{}, &models.QuoteLine{}, &models.QuoteTax{}, &models.Activity{}} {
		if err := w.db.Model(m).Count(&n[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	var first models.Quote
	if err := w.db.Order("id").Take(&first).Error; err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%v %q", n, first.Title)
}
