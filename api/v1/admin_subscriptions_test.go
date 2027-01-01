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
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

type runBody struct {
	On    string `json:"on"`
	DueOn string `json:"due_on"`
}

type subscriptionBody struct {
	ID         uint64    `json:"id"`
	Status     string    `json:"status"`
	Customer   namedBody `json:"customer"`
	Name       string    `json:"name"`
	Currency   string    `json:"currency"`
	EveryCount int       `json:"every_count"`
	EveryUnit  string    `json:"every_unit"`
	OnDay      int       `json:"on_day"`
	StartsOn   string    `json:"starts_on"`
	NextRunOn  *string   `json:"next_run_on"`
	Ends       string    `json:"ends"`
	EndsOn     *string   `json:"ends_on"`
	EndsAfter  *int      `json:"ends_after"`
	TermsDays  int       `json:"terms_days"`
	SendItself bool      `json:"send_itself"`
	Note       string    `json:"note"`
	Runs       int       `json:"runs"`
	// PausedUntil is the day a paused one runs again from, and PausedBy who
	// paused it.
	PausedUntil *string `json:"paused_until"`
	PausedBy    string  `json:"paused_by"`
	Lines       []struct {
		ID          uint64 `json:"id"`
		Kind        string `json:"kind"`
		Product     string `json:"product"`
		Description string `json:"description"`
		Amount      int64  `json:"amount"`
	} `json:"lines"`
	Amount    int64     `json:"amount"`
	Monthly   int64     `json:"monthly"`
	Next      []runBody `json:"next"`
	Today     string    `json:"today"`
	CreatedBy string    `json:"created_by"`
	History   []struct {
		ActorName string         `json:"actor_name"`
		Action    string         `json:"action"`
		Details   map[string]any `json:"details"`
	} `json:"history"`
}

type subscriptionsBody struct {
	Items []struct {
		ID         uint64    `json:"id"`
		Status     string    `json:"status"`
		Customer   namedBody `json:"customer"`
		Name       string    `json:"name"`
		EveryUnit  string    `json:"every_unit"`
		NextRunOn  *string   `json:"next_run_on"`
		Amount     int64     `json:"amount"`
		Monthly    int64     `json:"monthly"`
		SendItself bool      `json:"send_itself"`
		ThisYear   int64     `json:"this_year"`
	} `json:"items"`
	Total  int64 `json:"total"`
	Counts struct {
		All       int64 `json:"all"`
		Active    int64 `json:"active"`
		Scheduled int64 `json:"scheduled"`
		Paused    int64 `json:"paused"`
		Ended     int64 `json:"ended"`
	} `json:"counts"`
	Figures struct {
		Currency string    `json:"currency"`
		Monthly  int64     `json:"monthly"`
		Active   int64     `json:"active"`
		Others   []sumBody `json:"others"`
		Next     *struct {
			On      string    `json:"on"`
			Count   int64     `json:"count"`
			Amounts []sumBody `json:"amounts"`
		} `json:"next"`
	} `json:"figures"`
	Today string `json:"today"`
}

// firstOfMonths is the first of the month n months from now, as the API
// writes a day: a start that is always later than today, wherever the
// business is.
func firstOfMonths(n int) string {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

// careBody is a subscription as the editor sends it: a day's design and two
// workstations from the price list, 10% off, every month on the 1st from
// the start, due in 15 days.
func careBody(customer, start string) map[string]any {
	return map[string]any{
		"customer": customer, "name": "Managed IT",
		"lines": []map[string]any{
			{"description": "Design, one day", "quantity": 1000, "unit_price": 120000},
			{"product": "hw-7020", "description": "Desktop workstation", "quantity": 2000, "unit_price": 62000, "taxable": true},
			{"kind": "discount", "description": "Loyalty discount", "discount_percent": 10000},
		},
		"every_count": 1, "every_unit": "months", "on_day": 1, "starts_on": start, "terms_days": 15, "ends": "never",
		"send_itself": true,
	}
}

// runsFrom are the next three runs of careBody's schedule from start, each
// due 15 days later.
func runsFrom(t *testing.T, start string) []runBody {
	t.Helper()
	day, err := time.Parse(time.DateOnly, start)
	if err != nil {
		t.Fatal(err)
	}
	out := []runBody{}
	for i := range 3 {
		on := day.AddDate(0, i, 0)
		out = append(out, runBody{On: on.Format(time.DateOnly), DueOn: on.AddDate(0, 0, 15).Format(time.DateOnly)})
	}
	return out
}

// A subscription is worked out as it is typed, made, listed, opened and
// changed through the API, each step in its history and on the Activity
// page, which leads to it.
func TestSubscriptionsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	start := firstOfMonths(2)

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions/work-out", cookie: sam,
		body: careBody("", start)})
	expect(t, rec, http.StatusOK, "")
	worked := decode[struct {
		Lines  []int64   `json:"lines"`
		Amount int64     `json:"amount"`
		Next   []runBody `json:"next"`
	}](t, rec)
	if !slices.Equal(worked.Lines, []int64{120000, 124000, -24400}) || worked.Amount != 219600 ||
		!slices.Equal(worked.Next, runsFrom(t, start)) {
		t.Fatalf("worked out %+v", worked)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", start)})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	if made.ID == 0 || made.Status != "scheduled" || made.Customer != (namedBody{"kestrel-law", "Kestrel Law"}) ||
		made.Name != "Managed IT" || made.Currency != "USD" || made.EveryCount != 1 || made.EveryUnit != "months" ||
		made.OnDay != 1 || made.StartsOn != start || made.NextRunOn == nil || *made.NextRunOn != start ||
		made.Ends != "never" || made.EndsOn != nil || made.EndsAfter != nil || made.TermsDays != 15 || !made.SendItself ||
		made.Amount != 219600 || made.Monthly != 219600 || made.CreatedBy != "Sam Ortiz" || made.Today == "" ||
		!slices.Equal(made.Next, runsFrom(t, start)) || made.History != nil {
		t.Fatalf("made %+v", made)
	}
	if len(made.Lines) != 3 || made.Lines[1].Product != "hw-7020" || made.Lines[2].Amount != -24400 ||
		made.Lines[0].ID == 0 || made.Lines[1].ID == made.Lines[0].ID {
		t.Errorf("lines %+v", made.Lines)
	}

	list := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions", cookie: sam}))
	if list.Total != 1 || list.Items[0].ID != made.ID || list.Items[0].Customer.Slug != "kestrel-law" ||
		list.Items[0].Monthly != 219600 || !list.Items[0].SendItself || list.Counts.All != 1 || list.Counts.Scheduled != 1 || list.Today != made.Today {
		t.Fatalf("listed %+v", list)
	}
	f := list.Figures
	if f.Currency != "USD" || f.Monthly != 0 || f.Active != 0 || len(f.Others) != 0 || f.Next == nil ||
		f.Next.On != start || f.Next.Count != 1 || !slices.Equal(f.Next.Amounts, []sumBody{{"USD", 219600}}) {
		t.Errorf("figures %+v", f)
	}
	empty := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, cookie: sam,
		path: "/api/v1/admin/subscriptions?status=active&q=kestrel&sort=largest"}))
	if empty.Items == nil || len(empty.Items) != 0 || empty.Counts.All != 1 {
		t.Errorf("listed the active as %+v", empty)
	}

	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)
	changed := careBody("kestrel-law", start)
	changed["name"], changed["ends"], changed["ends_after"] = "Managed IT & care", "after", 12
	changed["note"] = " Thank you for being with us. "
	// The editor sends each line back with its ID, so that the workstations
	// a quote added stay the quote's.
	for i, l := range changed["lines"].([]map[string]any) {
		l["id"] = made.Lines[i].ID
	}
	if err := a.db.Model(&models.SubscriptionLine{}).Where("id = ?", made.Lines[1].ID).
		Update("quote_id", 91).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: changed})
	expect(t, rec, http.StatusOK, "")
	if n := a.rows(&models.SubscriptionLine{}, "subscription_id = ? AND quote_id = ? AND description = ?", made.ID,
		91, "Desktop workstation"); n != 1 {
		t.Errorf("%d of the quote's lines kept, want 1", n)
	}
	if got := decode[subscriptionBody](t, rec); got.Name != "Managed IT & care" || got.Ends != "after" ||
		got.EndsAfter == nil || *got.EndsAfter != 12 || got.Note != "Thank you for being with us." {
		t.Fatalf("changed to %+v", got)
	}

	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	opened := decode[subscriptionBody](t, rec)
	var history []string
	for _, h := range opened.History {
		history = append(history, h.Action+" by "+h.ActorName)
	}
	if opened.Name != "Managed IT & care" || !slices.Equal(history,
		[]string{"subscriptions.changed by Sam Ortiz", "subscriptions.made by Sam Ortiz"}) ||
		opened.History[0].Details["name"] != "Managed IT & care" {
		t.Fatalf("opened %+v", opened)
	}

	trail := a.activity(sam, "?area=subscriptions")
	if len(trail.Items) != 2 {
		t.Fatalf("Activity listed %d entries", len(trail.Items))
	}
	for _, e := range trail.Items {
		if e.Area != "subscriptions" || e.Subscription == nil || e.Subscription.ID != made.ID ||
			e.Subscription.Name != "Managed IT & care" || e.Customer == nil || e.Customer.Slug != "kestrel-law" {
			t.Errorf("entry %+v, about %+v", e, e.Subscription)
		}
	}
}

// A change to what each invoice bills is emailed to the customer, from its
// next run, as the editor says; a change to anything else is not. The list
// counts each one's invoices this year, as a customer's page says.
func TestASubscriptionsNewAmountIsEmailed(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", firstOfMonths(1))})
	expect(t, rec, http.StatusCreated, "")
	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", decode[subscriptionBody](t, rec).ID)
	expect(t, a.do(request{method: http.MethodPost, path: path + "/run-now", cookie: sam}), http.StatusOK, "")
	told := func() []string {
		t.Helper()
		var out []string
		if err := a.db.Model(&models.Email{}).Where("template = ?", "subscription_amount").Order("id").
			Pluck("to_address", &out).Error; err != nil {
			t.Fatal(err)
		}
		return out
	}

	renamed := careBody("kestrel-law", firstOfMonths(1))
	renamed["name"] = "Managed IT & care"
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: renamed}), http.StatusOK, "")
	if got := told(); len(got) != 0 {
		t.Fatalf("told %q of a new name", got)
	}
	repriced := careBody("kestrel-law", firstOfMonths(1))
	repriced["lines"].([]map[string]any)[0]["unit_price"] = 130000
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: repriced})
	expect(t, rec, http.StatusOK, "")
	if got := decode[subscriptionBody](t, rec); got.Amount != 228600 {
		t.Fatalf("billing %d", got.Amount)
	}
	if got := told(); !slices.Equal(got, []string{"billing@kestrel.example"}) {
		t.Errorf("told %q, want Kestrel Law", got)
	}
	var subject string
	if err := a.db.Model(&models.Email{}).Where("template = ?", "subscription_amount").Pluck("subject", &subject).
		Error; err != nil || subject != "Managed IT changes to $2,286.00 a month" {
		t.Errorf("subject %q (%v)", subject, err)
	}

	list := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, cookie: sam,
		path: "/api/v1/admin/subscriptions?customer=kestrel-law"}))
	if len(list.Items) != 1 || list.Items[0].ThisYear != 1 {
		t.Errorf("listed %+v, want the invoice run now counted", list.Items)
	}
}

// A subscription that ends on a day says so, and an entry in its history
// whose details are not JSON, as a row brought in from elsewhere might be,
// is sent with none rather than spoiling the whole answer.
func TestASubscriptionEndingOnADay(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	body := careBody("kestrel-law", firstOfMonths(2))
	body["ends"], body["ends_on"] = "on", firstOfMonths(14)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	if made.Ends != "on" || made.EndsOn == nil || *made.EndsOn != firstOfMonths(14) || made.EndsAfter != nil {
		t.Fatalf("made %+v", made)
	}
	if err := a.db.Model(&models.Activity{}).Where("action = ?", "subscriptions.made").Update("details", "").Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	var got struct {
		History []struct {
			Details json.RawMessage `json:"details"`
		} `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.History) != 1 ||
		string(got.History[0].Details) != "{}" {
		t.Fatalf("history %s (%v)", rec.Body, err)
	}
}

// Everybody signed in reads the subscriptions; only those who send invoices,
// and so set up subscriptions (Admin and Billing), work one out, make one and
// change one; nobody signed out reaches any of it.
func TestWhoReachesTheSubscriptions(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	body := careBody("kestrel-law", firstOfMonths(2))
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: body}))
	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer lists them", kim, request{method: http.MethodGet, path: "/api/v1/admin/subscriptions"}, http.StatusOK},
		{"a Viewer opens one", kim, request{method: http.MethodGet, path: path}, http.StatusOK},
		{"a Viewer works one out", kim, request{method: http.MethodPost, path: "/api/v1/admin/subscriptions/work-out",
			body: body}, http.StatusForbidden},
		{"Staff make one", lee, request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", body: body},
			http.StatusForbidden},
		{"Staff change one", lee, request{method: http.MethodPut, path: path, body: body}, http.StatusForbidden},
		{"Staff run one now", lee, request{method: http.MethodPost, path: path + "/run-now"}, http.StatusForbidden},
		{"a Viewer pauses one", kim, request{method: http.MethodPost, path: path + "/pause",
			body: map[string]any{"until": firstOfMonths(3)}}, http.StatusForbidden},
		{"Staff resume one", lee, request{method: http.MethodPost, path: path + "/resume"}, http.StatusForbidden},
		{"a Viewer skips a run", kim, request{method: http.MethodPost, path: path + "/skip", body: map[string]any{}},
			http.StatusForbidden},
		{"Staff end one", lee, request{method: http.MethodPost, path: path + "/end",
			body: map[string]any{"when": "now"}}, http.StatusForbidden},
		{"nobody ends one", nil, request{method: http.MethodPost, path: path + "/end",
			body: map[string]any{"when": "now"}}, http.StatusUnauthorized},
		{"Billing work one out", sam, request{method: http.MethodPost, path: "/api/v1/admin/subscriptions/work-out",
			body: body}, http.StatusOK},
		{"nobody lists them", nil, request{method: http.MethodGet, path: "/api/v1/admin/subscriptions"},
			http.StatusUnauthorized},
		{"nobody makes one", nil, request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", body: body},
			http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
	if n := a.rows(&models.Subscription{}); n != 1 {
		t.Errorf("%d subscriptions, want the one made", n)
	}
}

// What cannot be read or kept is refused before anything is written: a body
// that is not the editor, a part the service refuses (naming its field), a
// list of a status or in an order there is not, a subscription by an ID that
// is not a number, and one nobody has.
func TestTheSubscriptionsRefuseWhatTheyCannotRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	entries := a.rows(&models.Activity{})
	body := careBody("kestrel-law", firstOfMonths(2))
	past := careBody("kestrel-law", "2020-01-01")

	tests := []struct {
		name   string
		req    request
		status int
		code   string
		field  string
	}{
		{"a body that is not the editor", request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
			body: "lines"}, http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a start gone by", request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", body: past},
			http.StatusUnprocessableEntity, "validation_failed", "starts_on"},
		{"a work-out of a body that is not the editor", request{method: http.MethodPost,
			path: "/api/v1/admin/subscriptions/work-out", body: 7}, http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a work-out without a schedule", request{method: http.MethodPost, path: "/api/v1/admin/subscriptions/work-out",
			body: map[string]any{"customer": "kestrel-law"}}, http.StatusUnprocessableEntity, "validation_failed",
			"every_unit"},
		{"a list of a status there is not", request{method: http.MethodGet,
			path: "/api/v1/admin/subscriptions?status=retired"}, http.StatusUnprocessableEntity, "validation_failed",
			"status"},
		{"a list in an order there is not", request{method: http.MethodGet, path: "/api/v1/admin/subscriptions?sort=oldest"},
			http.StatusUnprocessableEntity, "validation_failed", "sort"},
		{"one by an ID that is not one", request{method: http.MethodGet, path: "/api/v1/admin/subscriptions/first"},
			http.StatusBadRequest, "bad_request", ""},
		{"changing one by an ID that is not one", request{method: http.MethodPut,
			path: "/api/v1/admin/subscriptions/first", body: body}, http.StatusBadRequest, "bad_request", ""},
		{"changing one with a body that is not the editor", request{method: http.MethodPut,
			path: "/api/v1/admin/subscriptions/1", body: "lines"}, http.StatusUnprocessableEntity, "validation_failed", ""},
		{"one nobody has", request{method: http.MethodGet, path: "/api/v1/admin/subscriptions/99"},
			http.StatusNotFound, "not_found", ""},
		{"changing one nobody has", request{method: http.MethodPut, path: "/api/v1/admin/subscriptions/99", body: body},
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
	if a.rows(&models.Subscription{}) != 0 || a.rows(&models.Activity{}) != entries {
		t.Error("a refusal wrote")
	}
}

// A database that fails is a 500 that says nothing of why, from each of the
// subscriptions' endpoints, and a save it fails is not made.
func TestSubscriptionsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", firstOfMonths(2))}))
	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)
	changed := careBody("kestrel-law", firstOfMonths(2))
	changed["name"] = "Changed"
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	row := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Row, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"listing", q("subscriptions", 0), request{method: http.MethodGet, path: "/api/v1/admin/subscriptions"}},
		{"counting for the tabs", row("subscriptions", 0), request{method: http.MethodGet, path: "/api/v1/admin/subscriptions"}},
		{"the figures", row("subscriptions", 1), request{method: http.MethodGet, path: "/api/v1/admin/subscriptions"}},
		{"working out", q("products", 0), request{method: http.MethodPost, path: "/api/v1/admin/subscriptions/work-out",
			body: changed}},
		{"making", trail, request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
			body: careBody("kestrel-law", firstOfMonths(2))}},
		{"opening", q("subscriptions", 0), request{method: http.MethodGet, path: path}},
		{"its history", q("activity", 0), request{method: http.MethodGet, path: path}},
		{"saving", trail, request{method: http.MethodPut, path: path, body: changed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subs, entries := a.rows(&models.Subscription{}), a.rows(&models.Activity{})
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				tt.req.cookie = sam
				failed(t, a.do(tt.req))
			})
			if a.rows(&models.Subscription{}) != subs || a.rows(&models.Activity{}) != entries {
				t.Error("the failure left something written")
			}
		})
	}
	if got := decode[subscriptionBody](t, a.do(request{method: http.MethodGet, path: path, cookie: sam})); got.Name != "Managed IT" {
		t.Errorf("the failed save left it named %q", got.Name)
	}
}

// A subscription's page has the lines its editor changes, each with its
// start, and not those billed once, which are the runs' to bill; and what
// each run to come bills, a setup billed once with the first.
func TestASubscriptionsLinesFromTheirStart(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	start, second := firstOfMonths(2), firstOfMonths(3)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", start)})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	added := []models.SubscriptionLine{
		{SubscriptionID: made.ID, LineNo: 4, Kind: "item", Description: "Setup", Quantity: 1000, UnitPrice: 60000,
			Amount: 60000, Once: true},
		{SubscriptionID: made.ID, LineNo: 5, Kind: "item", Description: "Seats", Quantity: 1000, UnitPrice: 39000,
			Amount: 39000, StartsOn: &second},
	}
	if err := a.db.Create(&added).Error; err != nil {
		t.Fatal(err)
	}

	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID),
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got := decode[struct {
		Lines []struct {
			Description string  `json:"description"`
			StartsOn    *string `json:"starts_on"`
		} `json:"lines"`
		Next []struct {
			On     string `json:"on"`
			Amount int64  `json:"amount"`
			Once   int64  `json:"once"`
		} `json:"next"`
	}](t, rec)
	if len(got.Lines) != 4 || got.Lines[3].Description != "Seats" || got.Lines[3].StartsOn == nil ||
		*got.Lines[3].StartsOn != second || got.Lines[0].StartsOn != nil {
		t.Errorf("lines %+v", got.Lines)
	}
	if len(got.Next) != 3 || got.Next[0].Amount != 279600 || got.Next[0].Once != 60000 ||
		got.Next[1].On != second || got.Next[1].Amount != 258600 || got.Next[1].Once != 0 {
		t.Errorf("next %+v", got.Next)
	}
}
