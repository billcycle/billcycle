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
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

type taxLineBody struct {
	Kind         string `json:"kind"`
	Region       string `json:"region"`
	Town         string `json:"town"`
	Name         string `json:"name"`
	Rate         string `json:"rate"`
	Base         int64  `json:"base"`
	Amount       int64  `json:"amount"`
	Registration string `json:"registration"`
}

type workedBody struct {
	Lines        []int64       `json:"lines"`
	Subtotal     int64         `json:"subtotal"`
	Taxes        []taxLineBody `json:"taxes"`
	TaxTotal     int64         `json:"tax_total"`
	Total        int64         `json:"total"`
	None         string        `json:"none"`
	By           string        `json:"by"`
	IncludingTax bool          `json:"including_tax"`
}

type namedBody struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type draftBody struct {
	ID        uint64    `json:"id"`
	Status    string    `json:"status"`
	Customer  namedBody `json:"customer"`
	SendTo    []string  `json:"send_to"`
	Title     string    `json:"title"`
	IssuedOn  string    `json:"issued_on"`
	TermsDays int       `json:"terms_days"`
	DueOn     string    `json:"due_on"`
	Currency  string    `json:"currency"`
	Note      string    `json:"note"`
	TermsText string    `json:"terms_text"`
	Lines     []struct {
		Kind            string `json:"kind"`
		Product         string `json:"product"`
		Description     string `json:"description"`
		Details         string `json:"details"`
		Quantity        int64  `json:"quantity"`
		UnitPrice       int64  `json:"unit_price"`
		Taxable         bool   `json:"taxable"`
		DiscountPercent int    `json:"discount_percent"`
		DiscountAmount  int64  `json:"discount_amount"`
		Amount          int64  `json:"amount"`
	} `json:"lines"`
	Taxes     []taxLineBody `json:"taxes"`
	Subtotal  int64         `json:"subtotal"`
	TaxTotal  int64         `json:"tax_total"`
	Total     int64         `json:"total"`
	Reminders bool          `json:"reminders"`
	CreatedBy string        `json:"created_by"`
	// Autopay is whether autopay charges it once sent, and Subscription the
	// subscription whose run made it, nil for one made by hand.
	Autopay      bool    `json:"autopay"`
	Subscription *uint64 `json:"subscription"`
}

type invoicesBody struct {
	Items []struct {
		ID       uint64    `json:"id"`
		Number   string    `json:"number"`
		Status   string    `json:"status"`
		Title    string    `json:"title"`
		Customer namedBody `json:"customer"`
		IssuedOn string    `json:"issued_on"`
		DueOn    string    `json:"due_on"`
		Currency string    `json:"currency"`
		Total    int64     `json:"total"`
		Balance  int64     `json:"balance"`
		Clearing int64     `json:"clearing"`
		Autopay  string    `json:"autopay"`
	} `json:"items"`
	Total  int64 `json:"total"`
	Counts struct {
		All      int64 `json:"all"`
		Draft    int64 `json:"draft"`
		Due      int64 `json:"due"`
		Overdue  int64 `json:"overdue"`
		Paid     int64 `json:"paid"`
		Void     int64 `json:"void"`
		ThisYear int64 `json:"this_year"`
	} `json:"counts"`
	Customers []namedBody `json:"customers"`
	Today     string      `json:"today"`
}

type invoiceChoicesBody struct {
	Today      string `json:"today"`
	TimeZone   string `json:"time_zone"`
	NextNumber string `json:"next_number"`
	Currency   string `json:"currency"`
	Terms      []int  `json:"terms"`
	TermsDays  int    `json:"terms_days"`
	TaxBy      string `json:"tax_by"`
	ShowRates  bool   `json:"show_rates"`
	TaxHeading bool   `json:"tax_heading"`
	Note       string `json:"note"`
	Business   struct {
		Name       string `json:"name"`
		Email      string `json:"email"`
		DateFormat string `json:"date_format"`
	} `json:"business"`
	Paying        *payingBody `json:"paying"`
	BankCurrency  string      `json:"bank_currency"`
	PayPalRefuses []string    `json:"paypal_refuses"`
	Customers     []namedBody `json:"customers"`
}

// payingBody is how an invoice says it can be paid online.
type payingBody struct {
	Site             string   `json:"site"`
	Methods          []string `json:"methods"`
	FeePercent       float64  `json:"fee_percent"`
	FeeFixed         int64    `json:"fee_fixed"`
	PayPalFeePercent float64  `json:"paypal_fee_percent"`
	PayPalFeeFixed   int64    `json:"paypal_fee_fixed"`
}

// taxed is the tax lines as a test compares them.
func taxed(ts []taxLineBody) string {
	s := ""
	for _, x := range ts {
		s += fmt.Sprintf(" %s:%s/%s%s %s%% on %d = %d", x.Kind, x.Region, x.Town, x.Name, x.Rate, x.Base, x.Amount)
	}
	return s
}

// billing sets up a business that charges Vermont's rate and Burlington's,
// with a customer there and a product, as Sam, who is returned signed in.
func billing(t *testing.T, a *api) *http.Cookie {
	t.Helper()
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam,
		body: map[string]any{"tax_by": "location"}}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/regions", cookie: sam, body: vermontBody()}),
		http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: map[string]any{
		"name": "Kestrel Law", "contact": "Maya Brooks", "email": "billing@kestrel.example",
		"address_line1": "12 Church Street", "city": "Burlington", "region": "VT", "postcode": "05401", "country": "us",
		"terms_days": 15,
	}}), http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/products", cookie: sam, body: map[string]any{
		"name": "Desktop workstation", "sku": "HW-7020", "kind": "product", "unit": "each", "price": 62000, "taxable": true,
	}}), http.StatusCreated, "")
	return sam
}

// redesignBody is a draft as the editor sends it: a day's design, two
// workstations from the price list, and 10% off.
func redesignBody(customer string) map[string]any {
	return map[string]any{
		"customer": customer, "send_to": []string{"billing@kestrel.example"}, "title": "Website redesign",
		"issued_on": time.Now().UTC().Format(time.DateOnly), "terms_days": 15,
		"lines": []map[string]any{
			{"description": "Design, one day", "quantity": 1000, "unit_price": 120000},
			{"product": "hw-7020", "description": "Desktop workstation", "quantity": 2000, "unit_price": 62000, "taxable": true},
			{"kind": "discount", "description": "Loyalty discount", "discount_percent": 10000},
		},
	}
}

// A draft is worked out as it is typed, saved, listed, opened, changed and
// deleted through the API, each step on the Activity page, which leads to
// the draft while there is one.
func TestInvoicesThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := time.Now().UTC().Format(time.DateOnly)

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	choices := decode[invoiceChoicesBody](t, rec)
	if choices.Today != today || choices.TimeZone != "UTC" || choices.NextNumber != fmt.Sprintf("INV-%s-0001", today[:4]) ||
		!slices.Equal(choices.Terms, []int{0, 7, 15, 30, 45, 60}) || choices.TermsDays != 30 || choices.TaxBy != "location" ||
		choices.Business.DateFormat != "month_day_year" || choices.Currency != "USD" ||
		len(choices.Customers) != 1 || choices.Customers[0] != (namedBody{"kestrel-law", "Kestrel Law"}) ||
		choices.Paying != nil || choices.BankCurrency != "USD" ||
		!slices.Equal(choices.PayPalRefuses, []string{"HUF", "TWD", "KRW", "BRL", "MYR", "CNY"}) {
		t.Fatalf("choices: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices/work-out", cookie: sam, body: redesignBody("")})
	expect(t, rec, http.StatusOK, "")
	if w := decode[workedBody](t, rec); !slices.Equal(w.Lines, []int64{120000, 124000, -24400}) || w.Subtotal != 219600 ||
		len(w.Taxes) != 0 || w.Total != 219600 || w.None != "no_customer" {
		t.Fatalf("worked out with nobody: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices/work-out", cookie: sam, body: redesignBody("kestrel-law")})
	expect(t, rec, http.StatusOK, "")
	w := decode[workedBody](t, rec)
	if taxed(w.Taxes) != " state:VT/ 6% on 111600 = 6696 local:VT/Burlington 1% on 111600 = 1116" || w.TaxTotal != 7812 ||
		w.Total != 227412 || w.None != "" || w.By != "location" || w.IncludingTax {
		t.Fatalf("worked out for Kestrel Law: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam, body: redesignBody("kestrel-law")})
	expect(t, rec, http.StatusCreated, "")
	d := decode[draftBody](t, rec)
	if d.ID == 0 || d.Status != "draft" || d.Customer != (namedBody{"kestrel-law", "Kestrel Law"}) || d.Currency != "USD" ||
		d.Total != 227412 || d.DueOn != time.Now().UTC().AddDate(0, 0, 15).Format(time.DateOnly) || len(d.Lines) != 3 ||
		d.Lines[1].Product != "hw-7020" || d.Lines[0].Product != "" || d.Lines[2].Amount != -24400 ||
		taxed(d.Taxes) != taxed(w.Taxes) || d.CreatedBy != "Sam Ortiz" || !d.Reminders || d.Autopay ||
		d.Subscription != nil {
		t.Fatalf("made: %s", rec.Body)
	}
	path := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	// Ticked to be charged by autopay once sent, it is refused while the
	// customer's autopay is off, as only their agreement turns it on.
	ticked := redesignBody("kestrel-law")
	ticked["autopay"] = true
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: ticked}), http.StatusConflict,
		"autopay_off")

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	list := decode[invoicesBody](t, rec)
	if list.Total != 1 || list.Items[0].ID != d.ID || list.Items[0].Number != "" || list.Items[0].Title != "Website redesign" ||
		list.Items[0].Customer.Name != "Kestrel Law" || list.Items[0].Total != 227412 ||
		list.Counts.All != 1 || list.Counts.Draft != 1 || list.Counts.ThisYear != 1 || len(list.Customers) != 1 {
		t.Fatalf("listed: %s", rec.Body)
	}
	for _, query := range []string{"?status=draft&customer=kestrel-law", "?q=2,274.12", "?q=redesign&when=any-time"} {
		if got := decode[invoicesBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices" + query, cookie: sam})); got.Total != 1 {
			t.Errorf("%s listed %d, want the draft", query, got.Total)
		}
	}
	// No subscription made it, so a list of what subscriptions made leaves it
	// out.
	if got := decode[invoicesBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices?made=subscription",
		cookie: sam})); got.Total != 0 || got.Counts.All != 0 {
		t.Errorf("what subscriptions made: %d, counted %d, want none", got.Total, got.Counts.All)
	}

	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[draftBody](t, rec); got.ID != d.ID || got.Total != d.Total || len(got.Lines) != 3 {
		t.Fatalf("opened: %s", rec.Body)
	}

	changed := redesignBody("kestrel-law")
	changed["title"] = "Website redesign, first half"
	changed["lines"] = []map[string]any{{"description": "Design, half a day", "quantity": 500, "unit_price": 120000}}
	changed["reminders"] = false
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: changed})
	expect(t, rec, http.StatusOK, "")
	if got := decode[draftBody](t, rec); got.Title != "Website redesign, first half" || got.Total != 60000 || len(got.Taxes) != 2 ||
		got.Reminders {
		t.Fatalf("changed: %s", rec.Body)
	}

	expect(t, a.do(request{method: http.MethodDelete, path: path, cookie: sam}), http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}), http.StatusNotFound, "not_found")

	// The trail: made and changed lead to the draft, which is gone now;
	// each is about Kestrel Law, and in the invoices' area.
	trail := decode[invoiceEntriesBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=invoices", cookie: sam}))
	var got []string
	for _, e := range trail.Items {
		if e.Area != "invoices" || e.Customer == nil || e.Customer.Slug != "kestrel-law" || e.Invoice != nil {
			t.Errorf("entry %+v", e)
		}
		got = append(got, fmt.Sprintf("%s %v", e.Action, e.Details["total"]))
	}
	if want := []string{"invoices.draft_deleted 60000", "invoices.draft_changed 60000", "invoices.draft_made 227412"}; !slices.Equal(got, want) {
		t.Errorf("trail %q, want %q", got, want)
	}
}

// invoiceEntriesBody is a page of the Activity page's entries, with the
// invoice each leads to.
type invoiceEntriesBody struct {
	Items []struct {
		Action   string         `json:"action"`
		Area     string         `json:"area"`
		Details  map[string]any `json:"details"`
		Customer *namedBody     `json:"customer"`
		Invoice  *struct {
			ID     uint64 `json:"id"`
			Number string `json:"number"`
			Status string `json:"status"`
		} `json:"invoice"`
	} `json:"items"`
}

// An entry about a draft still there leads to it.
func TestActivityLeadsToTheDraft(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=invoices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	page := decode[invoiceEntriesBody](t, rec)
	if len(page.Items) != 1 || page.Items[0].Invoice == nil || page.Items[0].Invoice.ID != d.ID ||
		page.Items[0].Invoice.Number != "" || page.Items[0].Invoice.Status != "draft" {
		t.Fatalf("the entry: %s", rec.Body)
	}
}

// Everybody signed in reads the invoices and their drafts; only those who
// write documents (Admin, Billing and Staff) work drafts out, save them and
// delete them; nobody signed out reaches any of it.
func TestWhoReachesTheInvoices(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	path := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	body := redesignBody("kestrel-law")

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer lists them", kim, request{method: http.MethodGet, path: "/api/v1/admin/invoices"}, http.StatusOK},
		{"a Viewer reads the choices", kim, request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices"}, http.StatusOK},
		{"a Viewer opens a draft", kim, request{method: http.MethodGet, path: path}, http.StatusOK},
		{"a Viewer works one out", kim, request{method: http.MethodPost, path: "/api/v1/admin/invoices/work-out", body: body},
			http.StatusForbidden},
		{"a Viewer makes one", kim, request{method: http.MethodPost, path: "/api/v1/admin/invoices", body: body}, http.StatusForbidden},
		{"a Viewer saves one", kim, request{method: http.MethodPut, path: path, body: body}, http.StatusForbidden},
		{"a Viewer deletes one", kim, request{method: http.MethodDelete, path: path}, http.StatusForbidden},
		{"Staff work one out", lee, request{method: http.MethodPost, path: "/api/v1/admin/invoices/work-out", body: body}, http.StatusOK},
		{"Staff make one", lee, request{method: http.MethodPost, path: "/api/v1/admin/invoices", body: body}, http.StatusCreated},
		{"Staff save one", lee, request{method: http.MethodPut, path: path, body: body}, http.StatusOK},
		{"Staff delete one", lee, request{method: http.MethodDelete, path: path}, http.StatusNoContent},
		{"nobody lists them", nil, request{method: http.MethodGet, path: "/api/v1/admin/invoices"}, http.StatusUnauthorized},
		{"nobody works one out", nil, request{method: http.MethodPost, path: "/api/v1/admin/invoices/work-out", body: body},
			http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be read or kept is refused before anything is written: a body
// that is not the editor, an amount that is not a whole number, a part the
// service refuses (naming its field), a list of a status there is not, a
// draft by an ID that is not a number, and a draft nobody has.
func TestTheInvoicesRefuseWhatTheyCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	entries := a.rows(&models.Activity{})
	priced := redesignBody("kestrel-law")
	priced["lines"] = []map[string]any{{"description": "Design", "quantity": 1000, "unit_price": 12.5}}
	nobody := redesignBody("")

	tests := []struct {
		name   string
		req    request
		status int
		code   string
		field  string
	}{
		{"a body that is not the editor", request{method: http.MethodPost, path: "/api/v1/admin/invoices", body: "lines"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a price that is not whole cents", request{method: http.MethodPost, path: "/api/v1/admin/invoices", body: priced},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a draft to nobody", request{method: http.MethodPost, path: "/api/v1/admin/invoices", body: nobody},
			http.StatusUnprocessableEntity, "validation_failed", "customer"},
		{"a work-out of a body that is not the editor", request{method: http.MethodPost, path: "/api/v1/admin/invoices/work-out", body: 7},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a work-out without a date", request{method: http.MethodPost, path: "/api/v1/admin/invoices/work-out",
			body: map[string]any{"customer": "kestrel-law"}}, http.StatusUnprocessableEntity, "validation_failed", "issued_on"},
		{"a list of a status there is not", request{method: http.MethodGet, path: "/api/v1/admin/invoices?status=sent"},
			http.StatusUnprocessableEntity, "validation_failed", "status"},
		{"a list by a maker there is not", request{method: http.MethodGet, path: "/api/v1/admin/invoices?made=estimate"},
			http.StatusUnprocessableEntity, "validation_failed", "made"},
		{"a draft by an ID that is not one", request{method: http.MethodGet, path: "/api/v1/admin/invoices/drafts/first"},
			http.StatusBadRequest, "bad_request", ""},
		{"saving a draft by an ID that is not one", request{method: http.MethodPut, path: "/api/v1/admin/invoices/drafts/first",
			body: redesignBody("kestrel-law")}, http.StatusBadRequest, "bad_request", ""},
		{"saving a draft with a body that is not the editor", request{method: http.MethodPut, path: "/api/v1/admin/invoices/drafts/1",
			body: "lines"}, http.StatusUnprocessableEntity, "validation_failed", ""},
		{"deleting a draft by an ID that is not one", request{method: http.MethodDelete, path: "/api/v1/admin/invoices/drafts/first"},
			http.StatusBadRequest, "bad_request", ""},
		{"a draft nobody has", request{method: http.MethodGet, path: "/api/v1/admin/invoices/drafts/99"},
			http.StatusNotFound, "not_found", ""},
		{"saving a draft nobody has", request{method: http.MethodPut, path: "/api/v1/admin/invoices/drafts/99",
			body: redesignBody("kestrel-law")}, http.StatusNotFound, "not_found", ""},
		{"deleting a draft nobody has", request{method: http.MethodDelete, path: "/api/v1/admin/invoices/drafts/99"},
			http.StatusNotFound, "not_found", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			rec := a.do(tt.req)
			expect(t, rec, tt.status, tt.code)
			if tt.field != "" {
				if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
					t.Errorf("field %v, want %s", got, tt.field)
				}
			}
		})
	}
	if a.rows(&models.Invoice{}) != 0 || a.rows(&models.Activity{}) != entries {
		t.Error("a refusal wrote")
	}
}

// A database that fails is a 500 that says nothing of why, from each of the
// invoices' endpoints, and a save it fails is not made.
func TestInvoicesWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	path := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	changed := redesignBody("kestrel-law")
	changed["title"] = "Changed"
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"listing", q("invoices", 0), request{method: http.MethodGet, path: "/api/v1/admin/invoices"}},
		{"counting for the tabs", testsupport.Fault{Op: testsupport.Row, Table: "invoices"},
			request{method: http.MethodGet, path: "/api/v1/admin/invoices"}},
		{"the customers with invoices", q("customers", 1), request{method: http.MethodGet, path: "/api/v1/admin/invoices"}},
		{"what is outstanding", q("invoices", 3), request{method: http.MethodGet, path: "/api/v1/admin/invoices"}},
		{"the next number", q("counters", 0), request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices"}},
		{"the customers on the lists", q("customers", 0), request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices"}},
		{"working out", q("customers", 0), request{method: http.MethodPost, path: "/api/v1/admin/invoices/work-out",
			body: redesignBody("kestrel-law")}},
		{"making", trail, request{method: http.MethodPost, path: "/api/v1/admin/invoices", body: redesignBody("kestrel-law")}},
		{"opening", q("invoices", 0), request{method: http.MethodGet, path: path}},
		{"saving", trail, request{method: http.MethodPut, path: path, body: changed}},
		{"deleting", trail, request{method: http.MethodDelete, path: path}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invoices, entries := a.rows(&models.Invoice{}), a.rows(&models.Activity{})
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				tt.req.cookie = sam
				failed(t, a.do(tt.req))
			})
			if a.rows(&models.Invoice{}) != invoices || a.rows(&models.Activity{}) != entries {
				t.Error("the failure left something written")
			}
		})
	}
}

// An invoice that has its number is listed with it, and opens nowhere as a
// draft.
func TestASentInvoiceIsListedByItsNumber(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", d.ID).
		Updates(map[string]any{"status": "sent", "number": "INV-2026-0001"}).Error; err != nil {
		t.Fatal(err)
	}
	list := decode[invoicesBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices?q=INV-2026", cookie: sam}))
	if list.Total != 1 || list.Items[0].Number != "INV-2026-0001" || list.Items[0].Status != "sent" || list.Counts.Draft != 0 {
		t.Fatalf("listed %+v", list)
	}
	expect(t, a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID), cookie: sam}),
		http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID), cookie: sam}),
		http.StatusConflict, "conflict")
}
