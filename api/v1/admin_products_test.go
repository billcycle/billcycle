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
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

type productBody struct {
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	SKU         string  `json:"sku"`
	Kind        string  `json:"kind"`
	Unit        string  `json:"unit"`
	Price       int64   `json:"price"`
	Currency    string  `json:"currency"`
	Taxable     bool    `json:"taxable"`
	Description string  `json:"description"`
	ArchivedAt  *string `json:"archived_at"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type productsBody struct {
	Items  []productBody `json:"items"`
	Total  int64         `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
	Counts struct {
		All      int64 `json:"all"`
		Archived int64 `json:"archived"`
	} `json:"counts"`
	Currency string `json:"currency"`
	TaxBy    string `json:"tax_by"`
}

// websiteCare is a product as the form sends one.
func websiteCare() map[string]any {
	return map[string]any{
		"name": "Website care", "sku": "WEB-CARE", "kind": "recurring", "unit": "month", "price": 7900,
		"description": "Updates, backups and security patches, and an hour of changes each month.",
	}
}

func (a *api) products(cookie *http.Cookie, query string) productsBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/products" + query, cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[productsBody](a.t, rec)
}

// slugs are the products' slugs, in the order listed.
func (b productsBody) slugs() []string {
	out := []string{}
	for _, p := range b.Items {
		out = append(out, p.Slug)
	}
	return out
}

// A product is added, found, changed, archived and brought back through the
// API, each step on the Activity page, which leads to the product as it is
// now; and the list says what the form needs beside the products.
func TestProductsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)

	if got := a.products(sam, ""); len(got.Items) != 0 || got.Total != 0 || got.Counts.All != 0 || got.Limit != 50 ||
		got.Currency != "USD" || got.TaxBy != "one_rate" {
		t.Fatalf("before any product: %+v", got)
	}

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/products", cookie: sam, body: websiteCare()})
	expect(t, rec, http.StatusCreated, "")
	p := decode[productBody](t, rec)
	if p.Slug != "web-care" || p.Name != "Website care" || p.SKU != "WEB-CARE" || p.Kind != "recurring" ||
		p.Unit != "month" || p.Price != 7900 || p.Currency != "USD" || p.Taxable || p.ArchivedAt != nil ||
		p.CreatedAt == "" || p.Description == "" {
		t.Fatalf("added %s", rec.Body)
	}
	path := "/api/v1/admin/products/" + p.Slug

	// The second with the same name, whatever its case, is refused, naming
	// the first.
	again := websiteCare()
	again["name"], again["sku"] = "WEBSITE  care", "WEB-CARE-2"
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/products", cookie: sam, body: again})
	expect(t, rec, http.StatusConflict, "conflict")
	if refused := decode[errorBody](t, rec); refused.Error != "Another product is called that." ||
		refused.Details["field"] != "name" || refused.Details["slug"] != "web-care" {
		t.Fatalf("the second %s", rec.Body)
	}

	// Found by the words in its name or SKU, and by its kind, among others.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/products", cookie: sam, body: map[string]any{
		"name": "Desktop workstation 7020", "sku": "HW-7020", "kind": "product", "unit": "each", "price": 62000,
		"taxable": true,
	}}), http.StatusCreated, "")
	if got := a.products(sam, "?q=hw-"); got.Total != 1 || got.Items[0].Slug != "hw-7020" || !got.Items[0].Taxable ||
		got.Counts.All != 2 {
		t.Fatalf("searched %+v", got)
	}
	if got := a.products(sam, "?kind=recurring"); got.Total != 1 || got.Items[0].Slug != "web-care" {
		t.Fatalf("by kind %+v", got)
	}
	if got := a.products(sam, "?limit=1&offset=1"); got.Total != 2 || len(got.Items) != 1 ||
		got.Items[0].Slug != "web-care" || got.Limit != 1 || got.Offset != 1 {
		t.Fatalf("the second page %+v", got)
	}
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[productBody](t, rec); got.Name != "Website care" || got.Price != 7900 {
		t.Fatalf("read %s", rec.Body)
	}

	// Changed: the slug stays though the SKU changes, and what was left out
	// is emptied.
	changed := map[string]any{"name": "Website care", "sku": "CARE", "kind": "recurring", "unit": "month", "price": 8500}
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: changed})
	expect(t, rec, http.StatusOK, "")
	if got := decode[productBody](t, rec); got.Slug != "web-care" || got.SKU != "CARE" || got.Price != 8500 ||
		got.Description != "" {
		t.Fatalf("changed %s", rec.Body)
	}

	// Archived, it leaves the price list but for those who ask for it, and
	// the counts say so.
	rec = a.do(request{method: http.MethodPut, path: path + "/archive", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if decode[productBody](t, rec).ArchivedAt == nil {
		t.Fatalf("archived %s", rec.Body)
	}
	if got := a.products(sam, ""); got.Total != 1 || got.Items[0].Slug != "hw-7020" || got.Counts.All != 1 ||
		got.Counts.Archived != 1 {
		t.Fatalf("after archiving %+v", got)
	}
	if got := a.products(sam, "?archived=true"); got.Total != 2 || got.slugs()[0] != "hw-7020" ||
		got.slugs()[1] != "web-care" {
		t.Fatalf("with the archived %+v", got)
	}
	rec = a.do(request{method: http.MethodDelete, path: path + "/archive", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if decode[productBody](t, rec).ArchivedAt != nil {
		t.Fatalf("brought back %s", rec.Body)
	}

	// Each step is on the Activity page, which names the product as it is
	// now and leads to it; the change says the price before and after.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=products", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	trail := decode[struct {
		Items []struct {
			Action  string         `json:"action"`
			Area    string         `json:"area"`
			Details map[string]any `json:"details"`
			Product *struct {
				Slug string `json:"slug"`
				Name string `json:"name"`
			} `json:"product"`
			Customer *struct{} `json:"customer"`
		} `json:"items"`
	}](t, rec)
	want := []string{"products.restored", "products.archived", "products.changed", "products.added", "products.added"}
	if len(trail.Items) != len(want) {
		t.Fatalf("the trail %s", rec.Body)
	}
	for i, e := range trail.Items {
		if e.Action != want[i] || e.Area != "products" || e.Product == nil || e.Customer != nil {
			t.Fatalf("entry %d %+v, want %s about a product", i, e, want[i])
		}
	}
	if e := trail.Items[2]; e.Product.Slug != "web-care" || e.Product.Name != "Website care" ||
		e.Details["price_before"] != 7900.0 || e.Details["price_after"] != 8500.0 || e.Details["currency"] != "USD" {
		t.Fatalf("the change %+v", e)
	}
}

// Everybody signed in reads the price list; only those whose role changes
// products (Admin and Billing) add, change, archive and bring them back;
// nobody signed out reaches any of it.
func TestWhoReachesTheProducts(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/products", cookie: sam, body: websiteCare()}),
		http.StatusCreated, "")
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	path := "/api/v1/admin/products/web-care"
	another := map[string]any{"name": "IT support", "sku": "IT-HR", "kind": "time", "unit": "hour", "price": 12500}

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer lists them", kim, request{method: http.MethodGet, path: "/api/v1/admin/products"}, http.StatusOK},
		{"a Viewer opens one", kim, request{method: http.MethodGet, path: path}, http.StatusOK},
		{"a Viewer adds one", kim, request{method: http.MethodPost, path: "/api/v1/admin/products", body: another},
			http.StatusForbidden},
		{"a Viewer changes one", kim, request{method: http.MethodPut, path: path, body: websiteCare()}, http.StatusForbidden},
		{"a Viewer archives one", kim, request{method: http.MethodPut, path: path + "/archive"}, http.StatusForbidden},
		{"a Viewer brings one back", kim, request{method: http.MethodDelete, path: path + "/archive"}, http.StatusForbidden},
		{"Staff list them", lee, request{method: http.MethodGet, path: "/api/v1/admin/products"}, http.StatusOK},
		{"Staff add one", lee, request{method: http.MethodPost, path: "/api/v1/admin/products", body: another},
			http.StatusForbidden},
		{"Staff change one", lee, request{method: http.MethodPut, path: path, body: websiteCare()}, http.StatusForbidden},
		{"Billing add one", pat, request{method: http.MethodPost, path: "/api/v1/admin/products", body: another},
			http.StatusCreated},
		{"Billing change one", pat, request{method: http.MethodPut, path: path, body: websiteCare()}, http.StatusOK},
		{"Billing archive one", pat, request{method: http.MethodPut, path: path + "/archive"}, http.StatusOK},
		{"Billing bring one back", pat, request{method: http.MethodDelete, path: path + "/archive"}, http.StatusOK},
		{"nobody lists them", nil, request{method: http.MethodGet, path: "/api/v1/admin/products"}, http.StatusUnauthorized},
		{"nobody opens one", nil, request{method: http.MethodGet, path: path}, http.StatusUnauthorized},
		{"nobody adds one", nil, request{method: http.MethodPost, path: "/api/v1/admin/products", body: another},
			http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read is refused before anything is done: a body that is not
// the form, a price that is not a whole number of cents, a kind there is
// none of, and a product nobody added.
func TestTheProductsRefuseWhatTheyCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/products", cookie: sam, body: websiteCare()}),
		http.StatusCreated, "")
	entries := a.rows(&models.Activity{})
	path := "/api/v1/admin/products/web-care"
	nobody := "/api/v1/admin/products/nothing"
	priced := func(price any) map[string]any {
		body := websiteCare()
		body["price"] = price
		return body
	}

	tests := []struct {
		name   string
		req    request
		status int
		code   string
	}{
		{"a product that is not an object", request{method: http.MethodPost, path: "/api/v1/admin/products",
			body: "Website care"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a price with a fraction of a cent", request{method: http.MethodPut, path: path, body: priced(79.5)},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a price as words", request{method: http.MethodPut, path: path, body: priced("$79.00")},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a price below nothing", request{method: http.MethodPut, path: path, body: priced(-1)},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a product with no name", request{method: http.MethodPost, path: "/api/v1/admin/products",
			body: map[string]any{"kind": "service"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"a kind there is none of", request{method: http.MethodPost, path: "/api/v1/admin/products",
			body: map[string]any{"name": "Printer", "kind": "hardware"}}, http.StatusUnprocessableEntity, "validation_failed"},
		{"listing a kind there is none of", request{method: http.MethodGet, path: "/api/v1/admin/products?kind=hardware"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"reading nothing", request{method: http.MethodGet, path: nobody}, http.StatusNotFound, "not_found"},
		{"changing nothing", request{method: http.MethodPut, path: nobody, body: websiteCare()}, http.StatusNotFound, "not_found"},
		{"archiving nothing", request{method: http.MethodPut, path: nobody + "/archive"}, http.StatusNotFound, "not_found"},
		{"bringing nothing back", request{method: http.MethodDelete, path: nobody + "/archive"}, http.StatusNotFound,
			"not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			expect(t, a.do(tt.req), tt.status, tt.code)
		})
	}
	var p models.Product
	if err := a.db.Where("slug = ?", "web-care").First(&p).Error; err != nil || p.Price != 7900 {
		t.Fatalf("the product after the refusals: %+v (%v)", p, err)
	}
	if n, now := a.rows(&models.Product{}), a.rows(&models.Activity{}); n != 1 || now != entries {
		t.Fatalf("%d products and %d entries on the trail, want 1 and %d", n, now, entries)
	}
}

// Each change to a product is made whole or not at all: a database that
// fails partway answers 500 and leaves the price list and the trail as they
// were. Reading fails as plainly.
func TestProductsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/products", cookie: sam, body: websiteCare()}),
		http.StatusCreated, "")
	entries := a.rows(&models.Activity{})
	path := "/api/v1/admin/products/web-care"
	products := testsupport.Fault{Op: testsupport.Query, Table: "products"}
	// The list counts its products, reads its page, then counts the price
	// list and the archived.
	counting := testsupport.Fault{Op: testsupport.Query, Table: "products", After: 2}
	changed := websiteCare()
	changed["price"] = 8500

	tests := []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"listing them", request{method: http.MethodGet, path: "/api/v1/admin/products"}, products},
		{"counting them", request{method: http.MethodGet, path: "/api/v1/admin/products"}, counting},
		{"reading one", request{method: http.MethodGet, path: path}, products},
		{"reading the subscriptions that bill one", request{method: http.MethodGet, path: path},
			testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}},
		{"adding one", request{method: http.MethodPost, path: "/api/v1/admin/products",
			body: map[string]any{"name": "IT support", "kind": "time"}}, trail},
		{"changing one", request{method: http.MethodPut, path: path, body: changed}, trail},
		{"archiving one", request{method: http.MethodPut, path: path + "/archive"}, trail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}

	// Bringing one back has nothing to undo while it is on the price list,
	// so it is tried on one archived.
	expect(t, a.do(request{method: http.MethodPut, path: path + "/archive", cookie: sam}), http.StatusOK, "")
	entries++
	t.Run("bringing one back", func(t *testing.T) {
		testsupport.Fail(t, a.db, trail)
		failed(t, a.do(request{method: http.MethodDelete, path: path + "/archive", cookie: sam}))
	})

	var p models.Product
	if err := a.db.Where("slug = ?", "web-care").First(&p).Error; err != nil || p.Price != 7900 || p.ArchivedAt == nil {
		t.Fatalf("the product after the failures: %+v (%v)", p, err)
	}
	if n, now := a.rows(&models.Product{}), a.rows(&models.Activity{}); n != 1 || now != entries {
		t.Fatalf("%d products and %d entries on the trail, want 1 and %d", n, now, entries)
	}
}

// A product's window is told how many subscriptions bill it at its price, and
// asks whether they change with a new one. Ticked, each bills the new price
// from its next run, its customer emailed the new amount; not, they keep the
// price they had.
func TestANewPriceForTheSubscriptionsThatBillIt(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", firstOfMonths(1))})
	expect(t, rec, http.StatusCreated, "")
	sub := fmt.Sprintf("/api/v1/admin/subscriptions/%d", decode[subscriptionBody](t, rec).ID)
	path := "/api/v1/admin/products/hw-7020"
	opened := func() int64 {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Subscriptions int64 `json:"subscriptions"`
		}](t, rec).Subscriptions
	}
	billed := func() int64 {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: sub, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[subscriptionBody](t, rec).Amount
	}
	priced := func(price int64, subscriptions bool) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{
			"name": "Desktop workstation", "sku": "HW-7020", "kind": "product", "unit": "each", "price": price,
			"taxable": true, "subscriptions": subscriptions,
		}}), http.StatusOK, "")
	}
	told := func() []string {
		t.Helper()
		var out []string
		if err := a.db.Model(&models.Email{}).Where("template = ?", "subscription_amount").Order("id").
			Pluck("subject", &out).Error; err != nil {
			t.Fatal(err)
		}
		return out
	}
	if n := opened(); n != 1 {
		t.Fatalf("%d subscriptions bill it, want Kestrel Law's", n)
	}

	// A day's design and two workstations at $680.00, less 10%.
	priced(68000, true)
	if got := billed(); got != 230400 {
		t.Errorf("it bills %d, want 230400", got)
	}
	if got := told(); !slices.Equal(got, []string{"Managed IT changes to $2,304.00 a month"}) {
		t.Errorf("told %q", got)
	}
	if n := opened(); n != 1 {
		t.Errorf("%d bill it at its new price, want 1", n)
	}

	priced(70000, false)
	if got := billed(); got != 230400 {
		t.Errorf("it bills %d, want its price kept", got)
	}
	if n, got := opened(), told(); n != 0 || len(got) != 1 {
		t.Errorf("%d bill it, and told %q, want none and the one email", n, got)
	}
}
