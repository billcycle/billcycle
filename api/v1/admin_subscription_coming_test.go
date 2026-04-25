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

// comingRunsBody is a row of Coming up with what a day's runs carry.
type comingRunsBody struct {
	Kind          string     `json:"kind"`
	Local         string     `json:"local"`
	Emails        int        `json:"emails"`
	Customer      *namedBody `json:"customer"`
	Runs          int        `json:"runs"`
	Subscriptions int        `json:"subscriptions"`
	Run           *struct {
		Subscription struct {
			ID   uint64 `json:"id"`
			Name string `json:"name"`
		} `json:"subscription"`
		On       string `json:"on"`
		Total    int64  `json:"total"`
		Currency string `json:"currency"`
	} `json:"run"`
	DraftID  uint64 `json:"draft_id"`
	Invoices int    `json:"invoices"`
}

// comingRunMessageBody is a run's email, opened from Coming up.
type comingRunMessageBody struct {
	Template  string `json:"template"`
	Subject   string `json:"subject"`
	ToAddress string `json:"to_address"`
	Addresses int    `json:"addresses"`
	Local     string `json:"local"`
	Invoice   *struct {
		Number string `json:"number"`
	} `json:"invoice"`
	Draft *struct {
		ID uint64 `json:"id"`
	} `json:"draft"`
	Run *struct {
		ID     uint64 `json:"id"`
		Name   string `json:"name"`
		Number string `json:"number"`
	} `json:"run"`
	HTML string `json:"html"`
}

// Coming up lists the subscriptions' runs that will email their invoices in
// the next 14 days, a row for each day at six in the morning where the
// business is: naming the customer and what the invoice comes to when there
// is one run, and counting them when there are several; a run later than the
// 14 days is not listed. A row's first run opens the email it will send, as
// the run would write it now, about its subscription, numbered as its
// invoice would be now. Whoever reads the emails reads it; a run not listed
// has none.
func TestSubscriptionRunsComingThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	make := func(body map[string]any) subscriptionBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam, body: body})
		expect(t, rec, http.StatusCreated, "")
		return decode[subscriptionBody](t, rec)
	}
	later := make(careBody("kestrel-law", firstOfMonths(2)))
	today, err := time.Parse(time.DateOnly, later.Today)
	if err != nil {
		t.Fatal(err)
	}
	start := today.AddDate(0, 0, 3)
	day := func(d time.Time) string { return d.Format(time.DateOnly) }
	monthly := careBody("kestrel-law", day(start))
	monthly["on_day"] = start.Day()
	first := make(monthly)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: map[string]any{
		"name": "Harbor & Pine Dental", "contact": "Dana Whitlock", "email": "office@harborpine.example",
		"address_line1": "4 Elm Street", "city": "Burlington", "region": "VT", "postcode": "05401", "country": "us",
	}})
	expect(t, rec, http.StatusCreated, "")
	weekly := careBody(decode[namedBody](t, rec).Slug, day(start))
	weekly["every_unit"], weekly["on_day"] = "weeks", 0
	second := make(weekly)

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	var rows []comingRunsBody
	for _, row := range decode[struct {
		Items []comingRunsBody `json:"items"`
	}](t, rec).Items {
		if row.Kind == "runs" {
			rows = append(rows, row)
		}
	}
	if len(rows) != 2 {
		t.Fatalf("coming up lists %d days of runs, want 2: %+v", len(rows), rows)
	}
	both, one := rows[0], rows[1]
	if both.Local != day(start)+"T06:00" || both.Runs != 2 || both.Subscriptions != 2 || both.Emails != 2 ||
		both.Customer != nil || both.Run == nil || both.Run.Subscription.ID != first.ID || both.Run.On != day(start) ||
		both.Run.Total < first.Amount || both.Run.Currency != "USD" || both.DraftID != 0 || both.Invoices != 0 {
		t.Errorf("the day of both runs: %+v, run %+v", both, both.Run)
	}
	if one.Local != day(start.AddDate(0, 0, 7))+"T06:00" || one.Runs != 1 || one.Subscriptions != 1 ||
		one.Customer == nil || one.Customer.Name != "Harbor & Pine Dental" || one.Run.Subscription.ID != second.ID ||
		one.Run.Subscription.Name != "Managed IT" {
		t.Errorf("the day of one run: %+v, run %+v", one, one.Run)
	}

	path := func(id uint64, on string) string {
		return fmt.Sprintf("/api/v1/admin/emails/coming-up/runs/%d/%s", id, on)
	}
	rec = a.do(request{method: http.MethodGet, path: path(first.ID, day(start)), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	m := decode[comingRunMessageBody](t, rec)
	month := start.Month().String()
	if m.Template != "invoice" || m.Subject != "Your "+month+" invoice" || m.ToAddress != "billing@kestrel.example" ||
		m.Addresses != 1 || m.Local != day(start)+"T06:00" || m.Invoice != nil || m.Draft != nil || m.Run == nil ||
		m.Run.ID != first.ID || m.Run.Name != "Managed IT" || !strings.HasPrefix(m.Run.Number, "INV-") ||
		!strings.Contains(m.HTML, m.Run.Number) {
		t.Fatalf("the run's email: %+v, about %+v", m, m.Run)
	}

	a.member("kim", "Kim Novak", models.RoleViewer, kimPassword)
	kim := a.signIn("kim", kimPassword, computerUA)
	expect(t, a.do(request{method: http.MethodGet, path: path(first.ID, day(start)), cookie: kim}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodGet, path: path(first.ID, day(start))}), http.StatusUnauthorized, "unauthorized")
	for _, p := range []string{path(first.ID, day(start.AddDate(0, 0, 1))), path(later.ID, later.StartsOn),
		path(9999, day(start))} {
		expect(t, a.do(request{method: http.MethodGet, path: p, cookie: sam}), http.StatusNotFound, "not_found")
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up/runs/first/" + day(start),
		cookie: sam}), http.StatusBadRequest, "bad_request")

	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"})
		failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam}))
		failed(t, a.do(request{method: http.MethodGet, path: path(first.ID, day(start)), cookie: sam}))
	})
}
