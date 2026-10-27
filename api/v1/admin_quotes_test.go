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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// quoteBody is a quote as the editor opens it.
type quoteBody struct {
	Number   string    `json:"number"`
	Status   string    `json:"status"`
	Customer namedBody `json:"customer"`
	SendTo   []string  `json:"send_to"`
	Title    string    `json:"title"`
	IssuedOn string    `json:"issued_on"`
	Until    string    `json:"valid_until"`
	Currency string    `json:"currency"`
	Note     string    `json:"note"`
	Prepared struct {
		ID   uint64 `json:"id"`
		Name string `json:"name"`
	} `json:"prepared_by"`
	Lines []struct {
		Kind    string `json:"kind"`
		Product string `json:"product"`
		Amount  int64  `json:"amount"`
		Monthly bool   `json:"monthly"`
	} `json:"lines"`
	Taxes        []taxLineBody `json:"taxes"`
	Subtotal     int64         `json:"subtotal"`
	TaxTotal     int64         `json:"tax_total"`
	Total        int64         `json:"total"`
	MonthlyTotal int64         `json:"monthly_total"`
}

// said is q as a test compares it.
func (q quoteBody) said() string {
	var lines []string
	for _, l := range q.Lines {
		x := fmt.Sprintf("%s %d", l.Kind, l.Amount)
		if l.Monthly {
			x += "/mo"
		}
		if l.Product != "" {
			x += " " + l.Product
		}
		lines = append(lines, x)
	}
	return fmt.Sprintf("%s %s for %s in %s, %q, by %s: %d +%s = %d, %d a month; %v", q.Number, q.Status,
		q.Customer.Name, q.Currency, q.Title, q.Prepared.Name, q.Subtotal, taxed(q.Taxes), q.Total, q.MonthlyTotal,
		lines)
}

// planBody is a quote as the editor sends it, for customer, dated today in
// New York: a day's design, two workstations from the price list, which are
// taxed, 10% off them both, and hosting every month.
func planBody(customer, today string) map[string]any {
	until, _ := time.Parse(time.DateOnly, today)
	return map[string]any{
		"customer": customer, "send_to": []string{"billing@kestrel.example"}, "title": "Second office",
		"issued_on": today, "valid_until": until.AddDate(0, 0, 30).Format(time.DateOnly),
		"note": "Prices hold for the year.",
		"lines": []map[string]any{
			{"description": "Design, one day", "quantity": 1000, "unit_price": 120000},
			{"product": "hw-7020", "description": "Desktop workstation", "quantity": 2000, "unit_price": 62000, "taxable": true},
			{"kind": "discount", "description": "Opening discount", "discount_percent": 10000},
			{"description": "Hosting", "quantity": 1000, "unit_price": 15000, "monthly": true},
		},
	}
}

// New quote works a quote out and saves it as a draft for staff who write
// quotes, numbered as it is saved; the list counts it and names it among
// its figures, the editor opens and changes it, Activity leads to it, and
// it is thrown away. Who may only look reads the quotes and writes none.
func TestQuotesThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	choices := decode[struct {
		Today      string      `json:"today"`
		Days       int         `json:"days"`
		NextNumber string      `json:"next_number"`
		Currency   string      `json:"currency"`
		TaxBy      string      `json:"tax_by"`
		Customers  []namedBody `json:"customers"`
		Preparers  []struct {
			Name string `json:"name"`
		} `json:"preparers"`
		Business struct {
			Name string `json:"name"`
		} `json:"business"`
	}](t, rec)
	// The server's day, where the business is, which the tax rates start
	// from, rather than the test's.
	today, number := choices.Today, "QUO-"+choices.Today[:4]+"-0001"
	if got := fmt.Sprintf("%s +%d, %s in %s by %s, for %v by %v", choices.Today, choices.Days, choices.NextNumber,
		choices.Currency, choices.TaxBy, choices.Customers, choices.Preparers); got != fmt.Sprintf(
		"%s +30, %s in USD by location, for [{kestrel-law Kestrel Law}] by [{Sam Ortiz}]", today, number) {
		t.Errorf("choices = %s", got)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/work-out", cookie: sam,
		body: planBody("kestrel-law", today)})
	expect(t, rec, http.StatusOK, "")
	worked := decode[struct {
		Lines    []int64       `json:"lines"`
		Subtotal int64         `json:"subtotal"`
		Taxes    []taxLineBody `json:"taxes"`
		Total    int64         `json:"total"`
		Monthly  int64         `json:"monthly"`
	}](t, rec)
	if got, want := fmt.Sprintf("%v %d +%s = %d, %d a month", worked.Lines, worked.Subtotal, taxed(worked.Taxes),
		worked.Total, worked.Monthly), "[120000 124000 -24400 15000] 219600 + state:VT/ 6% on 111600 = 6696 "+
		"local:VT/Burlington 1% on 111600 = 1116 = 227412, 15000 a month"; got != want {
		t.Errorf("worked out = %s\nwant %s", got, want)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam,
		body: planBody("kestrel-law", today)})
	expect(t, rec, http.StatusCreated, "")
	made := decode[quoteBody](t, rec)
	want := number + ` draft for Kestrel Law in USD, "Second office", by Sam Ortiz: 219600 + ` +
		`state:VT/ 6% on 111600 = 6696 local:VT/Burlington 1% on 111600 = 1116 = 227412, 15000 a month; ` +
		`[item 120000 item 124000 hw-7020 discount -24400 item 15000/mo]`
	if made.said() != want {
		t.Errorf("made %s\nwant %s", made.said(), want)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/" + number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if opened := decode[quoteBody](t, rec); opened.said() != want || opened.Note != "Prices hold for the year." ||
		opened.IssuedOn != today || opened.Until == "" || len(opened.SendTo) != 1 {
		t.Errorf("opened %+v\nwant %s", opened, want)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/" + number + "/pdf?download=1", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if rec.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(rec.Body.String(), "%PDF-") ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("the PDF is %s, %s", rec.Header().Get("Content-Type"), rec.Header().Get("Content-Disposition"))
	}

	changed := planBody("kestrel-law", today)
	changed["title"], changed["prepared_by"] = "Second office, phase 1", made.Prepared.ID
	rec = a.do(request{method: http.MethodPut, path: "/api/v1/admin/quotes/" + number, cookie: sam, body: changed})
	expect(t, rec, http.StatusOK, "")
	if got := decode[quoteBody](t, rec); got.Title != "Second office, phase 1" || got.Number != number {
		t.Errorf("changed to %+v", got)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes?status=draft&q=phase", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	list := decode[struct {
		Items []struct {
			Number       string    `json:"number"`
			Status       string    `json:"status"`
			Customer     namedBody `json:"customer"`
			Total        int64     `json:"total"`
			MonthlyTotal int64     `json:"monthly_total"`
		} `json:"items"`
		Total  int64 `json:"total"`
		Counts struct {
			All      int64 `json:"all"`
			Draft    int64 `json:"draft"`
			Pending  int64 `json:"pending"`
			ThisYear int64 `json:"this_year"`
		} `json:"counts"`
		Customers []namedBody `json:"customers"`
		Figures   struct {
			Waiting struct {
				Count int64 `json:"count"`
				Once  []struct {
					Currency string `json:"currency"`
					Amount   int64  `json:"amount"`
				} `json:"once"`
			} `json:"waiting"`
			Drafts int64 `json:"drafts"`
			Newest *struct {
				Number   string    `json:"number"`
				Customer namedBody `json:"customer"`
			} `json:"newest"`
		} `json:"figures"`
		Today string `json:"today"`
	}](t, rec)
	if len(list.Items) != 1 || list.Items[0].Number != number || list.Items[0].Status != "draft" ||
		list.Items[0].Total != 227412 || list.Items[0].MonthlyTotal != 15000 || list.Total != 1 ||
		list.Counts.All != 1 || list.Counts.Draft != 1 || list.Counts.ThisYear != 1 || len(list.Customers) != 1 ||
		list.Figures.Drafts != 1 || list.Figures.Newest == nil || list.Figures.Newest.Number != number ||
		list.Figures.Waiting.Count != 0 || len(list.Figures.Waiting.Once) != 1 || list.Today != today {
		t.Errorf("list = %+v", list)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/waiting", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"count":0`) {
		t.Errorf("waiting = %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=quotes&when=any", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"quote":{"number":"`+number+`","status":"draft"}`) {
		t.Errorf("Activity leads nowhere: %s", rec.Body)
	}

	// Someone who may only look reads them, and writes none.
	a.member("vic", "Vic Viewer", models.RoleViewer, samPassword)
	vic := a.signIn("vic", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes", cookie: vic}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: vic,
		body: planBody("kestrel-law", today)}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/quotes/" + number, cookie: vic}),
		http.StatusForbidden, "forbidden")

	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/quotes/" + number, cookie: sam}),
		http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/" + number, cookie: sam}),
		http.StatusNotFound, "not_found")
}

// What is not a quote is refused, and a database that fails is a 500 that
// says nothing of why, from each of the quotes' endpoints, leaving nothing
// written.
func TestQuotesRefusedOrFailing(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	today := decode[struct {
		Today string `json:"today"`
	}](t, rec).Today
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam,
		body: planBody("kestrel-law", today)})
	expect(t, rec, http.StatusCreated, "")
	path := "/api/v1/admin/quotes/" + decode[quoteBody](t, rec).Number
	for _, req := range []request{
		{method: http.MethodPost, path: "/api/v1/admin/quotes", body: "title"},
		{method: http.MethodPost, path: "/api/v1/admin/quotes/work-out", body: "title"},
		{method: http.MethodPut, path: path, body: "title"},
		{method: http.MethodPost, path: "/api/v1/admin/quotes", body: planBody("", today)},
		{method: http.MethodPost, path: "/api/v1/admin/quotes/work-out", body: planBody("nobody", today)},
		{method: http.MethodPut, path: path, body: planBody("kestrel-law", "")},
		{method: http.MethodGet, path: "/api/v1/admin/quotes?status=sent"},
	} {
		req.cookie = sam
		expect(t, a.do(req), http.StatusUnprocessableEntity, "validation_failed")
	}
	expect(t, a.do(request{method: http.MethodDelete, path: path + "9", cookie: sam}), http.StatusNotFound, "not_found")

	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	list := request{method: http.MethodGet, path: "/api/v1/admin/quotes"}
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"listing", q("quotes", 0), list},
		{"counting", q("quotes", 2), list},
		{"the customers with quotes", q("customers", 1), list},
		{"the figures", q("quotes", 10), list},
		{"the choices", q("counters", 0), request{method: http.MethodGet, path: "/api/v1/admin/quotes/choices"}},
		{"the waiting", q("quotes", 0), request{method: http.MethodGet, path: "/api/v1/admin/quotes/waiting"}},
		{"opening one", q("quote_lines", 0), request{method: http.MethodGet, path: path}},
		{"its PDF", q("quote_taxes", 0), request{method: http.MethodGet, path: path + "/pdf"}},
		{"working out", q("customers", 0), request{method: http.MethodPost, path: "/api/v1/admin/quotes/work-out",
			body: planBody("kestrel-law", today)}},
		{"saving", trail, request{method: http.MethodPost, path: "/api/v1/admin/quotes",
			body: planBody("kestrel-law", today)}},
		{"changing", trail, request{method: http.MethodPut, path: path,
			body: planBody("kestrel-law", "2026-01-02")}},
		{"deleting", trail, request{method: http.MethodDelete, path: path}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quotes, entries := a.rows(&models.Quote{}), a.rows(&models.Activity{})
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				tt.req.cookie = sam
				failed(t, a.do(tt.req))
			})
			if a.rows(&models.Quote{}) != quotes || a.rows(&models.Activity{}) != entries {
				t.Error("the failure left something written")
			}
		})
	}
}

// What approving a quote does is saved with it, the signed copy asked for
// included, and its page names the subscription its monthly lines join,
// with what that bills and how it is paid; a new quote starts with the
// deposit Settings says.
func TestWhatApprovingAQuoteDoesThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/invoicing", cookie: sam,
		body: map[string]any{"quote_deposit": 25}}), http.StatusOK, "")
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	choices := decode[struct {
		Today   string `json:"today"`
		Deposit int    `json:"deposit"`
	}](t, rec)
	if choices.Deposit != 25 {
		t.Errorf("a new quote starts with a deposit of %d%%, want Settings' 25%%", choices.Deposit)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", firstOfMonths(1))})
	expect(t, rec, http.StatusCreated, "")
	care := decode[struct {
		ID uint64 `json:"id"`
	}](t, rec)

	body := planBody("kestrel-law", choices.Today)
	body["one_time_as"], body["deposit_percent"] = "deposit", 25
	body["monthly_as"], body["subscription"], body["signed_copy"] = "add", care.ID, true
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	type approves struct {
		Number       string `json:"number"`
		OneTimeAs    string `json:"one_time_as"`
		Percent      int    `json:"deposit_percent"`
		Deposit      int64  `json:"deposit"`
		MonthlyAs    string `json:"monthly_as"`
		SignedCopy   bool   `json:"signed_copy"`
		Subscription *struct {
			ID      uint64 `json:"id"`
			Name    string `json:"name"`
			Status  string `json:"status"`
			Amount  int64  `json:"amount"`
			Monthly int64  `json:"monthly"`
			Charges *struct {
				Status string `json:"status"`
			} `json:"charges"`
		} `json:"subscription"`
	}
	made := decode[approves](t, rec)
	if made.OneTimeAs != "deposit" || made.Percent != 25 || made.Deposit != 56853 || made.MonthlyAs != "add" ||
		made.Subscription == nil || made.Subscription.ID != care.ID || made.Subscription.Name != "" || !made.SignedCopy {
		t.Errorf("made %+v, want a deposit of 25%% of 227412, the subscription by its ID and the signed copy", made)
	}
	// Its deposit is drafted with it, held for it: listed and opened as the
	// quote's, and refused on its own.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices?status=draft", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	type held struct {
		ID     uint64 `json:"id"`
		Total  int64  `json:"total"`
		HeldBy string `json:"held_by"`
	}
	drafts := decode[struct {
		Items []held `json:"items"`
	}](t, rec)
	if len(drafts.Items) != 1 || drafts.Items[0].HeldBy != made.Number || drafts.Items[0].Total != 56853 {
		t.Fatalf("the drafts are %+v, want the deposit, held by %s", drafts.Items, made.Number)
	}
	path := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", drafts.Items[0].ID)
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if d := decode[held](t, rec); d.HeldBy != made.Number {
		t.Errorf("the draft is %+v, want it held by %s", d, made.Number)
	}
	expect(t, a.do(request{method: http.MethodDelete, path: path, cookie: sam}), http.StatusConflict, "conflict")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/" + made.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	page := decode[approves](t, rec)
	if s := page.Subscription; s == nil || s.Name != "Managed IT" || s.Status != "scheduled" || s.Amount != 219600 ||
		s.Monthly != 219600 || s.Charges != nil {
		t.Errorf("the page's subscription is %+v", page.Subscription)
	}

	body["subscription"] = 9999
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body}),
		http.StatusUnprocessableEntity, "validation_failed")
}

// A quote that adds to a subscription autopay charges says so on its page,
// as the subscription's own page does: that autopay is on, the card it
// charges, and on which day.
func TestAQuoteAddingToASubscriptionAutopayCharges(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.kestrelTurnsOnAutopay(t)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	today := decode[struct {
		Today string `json:"today"`
	}](t, rec).Today
	care := careBody("kestrel-law", firstOfMonths(1))
	care["charge_itself"] = true
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam, body: care})
	expect(t, rec, http.StatusCreated, "")
	sub := decode[subscriptionBody](t, rec)

	body := planBody("kestrel-law", today)
	body["monthly_as"], body["subscription"] = "add", sub.ID
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	number := decode[struct {
		Number string `json:"number"`
	}](t, rec).Number
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/" + number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	page := decode[struct {
		Subscription *struct {
			ID      uint64       `json:"id"`
			Charges *chargesBody `json:"charges"`
		} `json:"subscription"`
	}](t, rec)
	if s := page.Subscription; s == nil || s.ID != sub.ID || s.Charges == nil || s.Charges.Status != models.AutopayOn ||
		s.Charges.Method == nil || s.Charges.Method.Method != models.MethodCard || s.Charges.Method.Brand != "visa" ||
		s.Charges.Method.Last4 != "4242" || s.Charges.ChargeOn != models.ChargeOnIssued || s.Charges.Fixed {
		t.Errorf("the page's subscription: %s", rec.Body)
	}
}
