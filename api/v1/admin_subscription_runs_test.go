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

// devRuns makes the subscriptions' runs due today, on the development
// server, whatever the hour.
const devRuns = "/api/v1/admin/dev/subscriptions/runs"

// runsBody is what a pass of the runs made.
type runsBody struct {
	Made int `json:"made"`
	Sent int `json:"sent"`
}

// subscriptionPageBody is a subscription as its page has it: what the
// editor has, and why its next run waits, the invoices its runs made and
// what it issued this year.
type subscriptionPageBody struct {
	subscriptionBody
	Waits    string  `json:"waits"`
	SkipTo   *string `json:"skip_to"`
	Invoices []struct {
		ID         uint64  `json:"id"`
		Number     *string `json:"number"`
		Standing   string  `json:"standing"`
		RunOn      string  `json:"run_on"`
		IssuedOn   string  `json:"issued_on"`
		Total      int64   `json:"total"`
		AmountPaid int64   `json:"amount_paid"`
		PaidOn     string  `json:"paid_on"`
		PaidWith   *struct {
			Method    string    `json:"method"`
			Reference string    `json:"reference"`
			Credit    bool      `json:"credit"`
			Charged   int64     `json:"charged"`
			PaidAt    time.Time `json:"paid_at"`
		} `json:"paid_with"`
		SentAt *time.Time `json:"sent_at"`
	} `json:"invoices"`
	ThisYear struct {
		Count int64 `json:"count"`
		Total int64 `json:"total"`
	} `json:"this_year"`
}

// A subscription starting today runs when the development server is asked
// to make the day's runs, as the morning's run would: its invoice is made,
// numbered and emailed, and the subscription's page lists it, counts it in
// this year's and moves on to the next run. Its customer archived, its next
// run waits, and its page says why. The editor works out the runs to come of
// one that has run, counting what it made against its end.
func TestRunningTheSubscriptions(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	today := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions",
		cookie: sam})).Today
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", today)}))
	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)
	page := func() subscriptionPageBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[subscriptionPageBody](t, rec)
	}
	if got := page(); got.Waits != "" || got.Invoices == nil || len(got.Invoices) != 0 || got.ThisYear.Count != 0 ||
		got.Runs != 0 {
		t.Fatalf("before it ran: %+v", got)
	}

	rec := a.do(request{method: http.MethodPost, path: devRuns, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[runsBody](t, rec); got != (runsBody{Made: 1, Sent: 1}) {
		t.Fatalf("the runs made %+v", got)
	}
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		t.Fatal(err)
	}
	next := time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	ran := page()
	if ran.Status != models.SubscriptionActive || ran.Runs != 1 || ran.NextRunOn == nil || *ran.NextRunOn != next ||
		ran.Waits != "" || len(ran.Invoices) != 1 {
		t.Fatalf("after its run: %+v", ran)
	}
	inv := ran.Invoices[0]
	if inv.Number == nil || *inv.Number != "INV-"+day.Format("2006")+"-0001" || inv.Standing != "due" ||
		inv.RunOn != today || inv.IssuedOn != today || inv.Total <= 219600 || inv.AmountPaid != 0 || inv.PaidOn != "" ||
		inv.SentAt == nil || ran.ThisYear.Count != 1 || ran.ThisYear.Total != inv.Total {
		t.Fatalf("its invoice %+v, this year %+v", inv, ran.ThisYear)
	}
	templates, _ := a.emailsTo("billing@kestrel.example")
	if !slices.Equal(templates, []string{"invoice"}) {
		t.Errorf("Kestrel were emailed %v", templates)
	}
	var subject string
	if err := a.db.Model(&models.Email{}).Where("to_address = ?", "billing@kestrel.example").Pluck("subject",
		&subject).Error; err != nil || subject != "Your "+day.Month().String()+" invoice" {
		t.Errorf("the email's subject %q (%v)", subject, err)
	}
	trail := a.activity(sam, "?area=subscriptions")
	if len(trail.Items) != 2 || trail.Items[0].Action != "subscriptions.ran" || trail.Items[0].ActorName != "BillCycle" ||
		trail.Items[0].Details["invoices"] != 1.0 || trail.Items[0].Subscription != nil {
		t.Fatalf("Activity: %+v", trail.Items)
	}

	if inv.PaidWith != nil {
		t.Errorf("unpaid, it was paid with %+v", inv.PaidWith)
	}
	recorded := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(inv.Total, *inv.Number, inv.Total)})
	expect(t, recorded, http.StatusCreated, "")
	// The check's page says when the run sent the invoice it paid, which
	// its trail starts with.
	if paid := decode[paymentBody](t, recorded).Paid; len(paid) != 1 || paid[0].RunSent == nil ||
		!paid[0].RunSent.Equal(*inv.SentAt) {
		t.Errorf("the check paid %+v, which the run sent at %v", paid, inv.SentAt)
	}
	if got := page().Invoices[0]; got.Standing != "paid" || got.PaidOn == "" || got.PaidWith == nil ||
		got.PaidWith.Method != "check" || got.PaidWith.Reference != "3134" || got.PaidWith.Credit ||
		got.PaidWith.Charged != 0 {
		t.Errorf("paid, it is %+v, with %+v", got, got.PaidWith)
	} else {
		// The history tells of the check at the moment it was recorded.
		var check models.Payment
		if err := a.db.Where("method = ?", models.MethodCheck).First(&check).Error; err != nil {
			t.Fatal(err)
		}
		if !got.PaidWith.PaidAt.Equal(check.CreatedAt) {
			t.Errorf("paid at %v, the check came in at %v", got.PaidWith.PaidAt, check.CreatedAt)
		}
	}

	again := a.do(request{method: http.MethodPost, path: devRuns, cookie: sam})
	if got := decode[runsBody](t, again); got != (runsBody{}) {
		t.Errorf("a second pass made %+v", got)
	}

	if err := a.db.Model(&models.Customer{}).Where("slug = ?", "kestrel-law").Update("archived_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if got := page(); got.Waits != "archived" {
		t.Errorf("archived, its customer's run waits for %q", got.Waits)
	}

	ending := careBody("kestrel-law", next)
	ending["ends"], ending["ends_after"], ending["made"] = "after", 2, 1
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions/work-out", cookie: sam, body: ending})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Next []runBody `json:"next"`
	}](t, rec); len(got.Next) != 1 || got.Next[0].On != next {
		t.Errorf("worked out, one that ran once of two runs next %+v", got.Next)
	}
}

// Only those who send invoices make the runs; nobody signed out does, and a
// server without the development stand-in has no such thing. A database
// that fails is a 500 that says nothing of why, from the runs and from a
// page reading what they made.
func TestWhoMakesTheRuns(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	for _, tt := range []struct {
		name   string
		cookie *http.Cookie
		status int
	}{
		{"a Viewer", kim, http.StatusForbidden},
		{"Staff", lee, http.StatusForbidden},
		{"nobody", nil, http.StatusUnauthorized},
		{"Billing", sam, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: devRuns, cookie: tt.cookie}), tt.status, "")
		})
	}

	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", firstOfMonths(2))}))
	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"the runs", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"},
			request{method: http.MethodPost, path: devRuns}},
		{"the page's invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			request{method: http.MethodGet, path: path}},
		{"the page's year", testsupport.Fault{Op: testsupport.Row, Table: "invoices"},
			request{method: http.MethodGet, path: path}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			tt.req.cookie = sam
			failed(t, a.do(tt.req))
		})
	}

	plain := newAPI(t, "http://localhost:8080")
	expect(t, plain.do(request{method: http.MethodPost, path: devRuns, cookie: billing(t, plain)}),
		http.StatusNotFound, "")
}
