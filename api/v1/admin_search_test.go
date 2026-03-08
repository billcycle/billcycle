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

package v1_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// customerHitBody is a customer as the search box shows one.
type customerHitBody struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Contact  string `json:"contact"`
	Email    string `json:"email"`
	Archived bool   `json:"archived"`
	Owed     []struct {
		Currency string `json:"currency"`
		Total    int64  `json:"total"`
	} `json:"owed"`
}

// invoiceHitBody is an invoice as the search box shows one.
type invoiceHitBody struct {
	ID        uint64    `json:"id"`
	Number    string    `json:"number"`
	Status    string    `json:"status"`
	Scheduled bool      `json:"scheduled"`
	Title     string    `json:"title"`
	Customer  namedBody `json:"customer"`
	Currency  string    `json:"currency"`
	Total     int64     `json:"total"`
	DueOn     string    `json:"due_on"`
}

// searchBody is what a search found.
type searchBody struct {
	Customers struct {
		Total int64             `json:"total"`
		Items []customerHitBody `json:"items"`
	} `json:"customers"`
	Invoices struct {
		Total int64            `json:"total"`
		Items []invoiceHitBody `json:"items"`
		Of    *namedBody       `json:"of"`
	} `json:"invoices"`
	Suggestion *customerHitBody `json:"suggestion"`
}

// openedBody is what the records opened lately are now.
type openedBody struct {
	Items []struct {
		Kind     string           `json:"kind"`
		Customer *customerHitBody `json:"customer"`
		Invoice  *invoiceHitBody  `json:"invoice"`
	} `json:"items"`
}

// searched is a search for q, as the box asks it.
func (a *api) searched(cookie *http.Cookie, q string) searchBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/search?q=" + url.QueryEscape(q), cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[searchBody](a.t, rec)
}

// What is typed into the search box is found among the customers, with what
// each owes, and the invoices, sent and drafts, a number first, and the box
// is told when the invoices found are every one of a customer's; nothing
// found offers the nearest name. The records opened lately come back as they
// are now, in the order asked.
func TestSearchingThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	draft := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))

	t.Run("a name", func(t *testing.T) {
		got := a.searched(sam, "kestrel")
		if got.Customers.Total != 1 || len(got.Customers.Items) != 1 {
			t.Fatalf("customers = %+v, want Kestrel Law", got.Customers)
		}
		c := got.Customers.Items[0]
		if c.Slug != "kestrel-law" || c.Name != "Kestrel Law" || c.Contact != "Maya Brooks" ||
			c.Email != "billing@kestrel.example" || c.Archived || len(c.Owed) != 1 || c.Owed[0].Currency != "USD" ||
			c.Owed[0].Total != sent.Total {
			t.Errorf("customer = %+v, want Kestrel Law owing the invoice sent, %d", c, sent.Total)
		}
		if got.Invoices.Total != 2 || len(got.Invoices.Items) != 2 || got.Invoices.Of == nil ||
			got.Invoices.Of.Slug != "kestrel-law" || got.Invoices.Of.Name != "Kestrel Law" {
			t.Errorf("invoices = %+v, want both of Kestrel Law's, said to be all of theirs", got.Invoices)
		}
		if got.Suggestion != nil {
			t.Errorf("suggestion = %+v, want none when something was found", got.Suggestion)
		}
	})

	t.Run("a number", func(t *testing.T) {
		got := a.searched(sam, sent.Number[len(sent.Number)-4:])
		if len(got.Invoices.Items) == 0 {
			t.Fatalf("invoices = %+v, want the one sent", got.Invoices)
		}
		inv := got.Invoices.Items[0]
		if inv.ID != sent.ID || inv.Number != sent.Number || inv.Status != models.InvoiceDue || inv.Scheduled ||
			inv.Title != "Website redesign" || inv.Customer.Slug != "kestrel-law" || inv.Currency != "USD" ||
			inv.Total != sent.Total || inv.DueOn != sent.DueOn {
			t.Errorf("first = %+v, want %s, due, as sent", inv, sent.Number)
		}
	})

	t.Run("a draft", func(t *testing.T) {
		got := a.searched(sam, "redesign")
		var drafts int
		for _, inv := range got.Invoices.Items {
			if inv.ID == draft.ID && inv.Number == "" && inv.Status == models.InvoiceDraft {
				drafts++
			}
		}
		if drafts != 1 {
			t.Errorf("invoices = %+v, want the draft among them, without a number", got.Invoices.Items)
		}
	})

	t.Run("nothing, and the nearest name", func(t *testing.T) {
		got := a.searched(sam, "kestral")
		if got.Customers.Total != 0 || got.Invoices.Total != 0 || got.Customers.Items == nil || got.Invoices.Items == nil {
			t.Errorf("found %+v, want nothing, as empty lists", got)
		}
		if got.Suggestion == nil || got.Suggestion.Slug != "kestrel-law" || got.Suggestion.Contact != "Maya Brooks" ||
			got.Suggestion.Owed == nil {
			t.Errorf("suggestion = %+v, want Kestrel Law", got.Suggestion)
		}
	})

	t.Run("opened lately", func(t *testing.T) {
		q := url.Values{"r": {
			fmt.Sprintf("invoice:%d", draft.ID), "customer:kestrel-law", "customer:nobody", fmt.Sprintf("invoice:%d", sent.ID),
		}}
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/search/opened?" + q.Encode(), cookie: sam})
		expect(t, rec, http.StatusOK, "")
		got := decode[openedBody](t, rec)
		var said []string
		for _, o := range got.Items {
			switch {
			case o.Kind == "invoice" && o.Invoice != nil && o.Customer == nil:
				said = append(said, fmt.Sprintf("invoice %d %s", o.Invoice.ID, o.Invoice.Status))
			case o.Kind == "customer" && o.Customer != nil && o.Invoice == nil:
				said = append(said, "customer "+o.Customer.Slug)
			default:
				t.Errorf("an item %+v", o)
			}
		}
		want := fmt.Sprintf("invoice %d draft|customer kestrel-law|invoice %d due", draft.ID, sent.ID)
		if strings.Join(said, "|") != want {
			t.Errorf("opened = %q, want %q", said, want)
		}
	})

	t.Run("nothing opened", func(t *testing.T) {
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/search/opened", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[openedBody](t, rec); got.Items == nil || len(got.Items) != 0 {
			t.Errorf("opened = %+v, want an empty list", got)
		}
	})
}

// A search longer than anybody types, and a record named in no way the box
// names one, are refused, naming what was wrong.
func TestTheSearchRefusesWhatItCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	for name, path := range map[string]string{
		"a search too long":   "/api/v1/admin/search?q=" + strings.Repeat("a", 101),
		"a record of no kind": "/api/v1/admin/search/opened?r=quote:4",
		"too many records":    "/api/v1/admin/search/opened?" + strings.Repeat("r=invoice:1&", 11),
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}), http.StatusUnprocessableEntity,
				"validation_failed")
		})
	}
}

// Every role searches, as every role sees the customers and their invoices;
// nobody signed in does not.
func TestWhoSearches(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	for _, path := range []string{"/api/v1/admin/search?q=kestrel", "/api/v1/admin/search/opened?r=customer:kestrel-law"} {
		t.Run("a Viewer "+path, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: path, cookie: kim}), http.StatusOK, "")
		})
		t.Run("nobody "+path, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: path}), http.StatusUnauthorized, "")
		})
	}
}

// A database that fails a search fails it as any other request: a 500 that
// says nothing of why.
func TestSearchingWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sentDraft(t, a, sam)
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	for name, tt := range map[string]struct {
		fault testsupport.Fault
		path  string
	}{
		"finding":       {q("customers", 0), "/api/v1/admin/search?q=kestrel"},
		"opened lately": {q("customers", 0), "/api/v1/admin/search/opened?r=customer:kestrel-law"},
	} {
		t.Run(name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(request{method: http.MethodGet, path: tt.path, cookie: sam}))
		})
	}
}
