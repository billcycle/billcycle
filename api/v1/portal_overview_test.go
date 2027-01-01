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
	"net/http"
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// overviewBody is where a customer stands, as the portal's overview reads it.
type overviewBody struct {
	Today    string `json:"today"`
	Currency string `json:"currency"`
	Owed     []struct {
		Currency string `json:"currency"`
		Total    int64  `json:"total"`
	} `json:"owed"`
	Open []struct {
		Number   string `json:"number"`
		Title    string `json:"title"`
		IssuedOn string `json:"issued_on"`
		DueOn    string `json:"due_on"`
		Currency string `json:"currency"`
		Total    int64  `json:"total"`
		Balance  int64  `json:"balance"`
		Clearing int64  `json:"clearing"`
	} `json:"open"`
	NextDue      string `json:"next_due"`
	OverdueSince string `json:"overdue_since"`
	Overdue      int    `json:"overdue"`
	Invoiced     bool   `json:"invoiced"`
	History      struct {
		From    string `json:"from"`
		To      string `json:"to"`
		Opening int64  `json:"opening"`
		Steps   []struct {
			On      string `json:"on"`
			Balance int64  `json:"balance"`
		} `json:"steps"`
	} `json:"history"`
}

// kestrelSignedIn is Kestrel Law's contact signed in to the portal, by a
// link emailed to them, as the cookie it set.
func (a *api) kestrelSignedIn() *http.Cookie {
	a.t.Helper()
	var c models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").First(&c).Error; err != nil {
		a.t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": a.askForLink(c.ID, "billing@kestrel.example")}})
	expect(a.t, rec, http.StatusCreated, "")
	return portalCookie(rec)
}

// A customer's contact sees what they owe, the invoices that make it up and
// their balance over the year; before anything is sent, nothing; and only
// with a portal session.
func TestThePortalsOverview(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	cookie := a.kestrelSignedIn()

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	fresh := decode[overviewBody](t, rec)
	if fresh.Currency != "USD" || len(fresh.Owed) != 0 || fresh.Owed == nil || len(fresh.Open) != 0 || fresh.Open == nil ||
		fresh.Invoiced || fresh.NextDue != "" || fresh.History.To != fresh.Today || fresh.History.Steps == nil ||
		len(fresh.History.Steps) != 0 {
		t.Fatalf("before anything is sent: %s", rec.Body)
	}

	sent := sentDraft(t, a, sam)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	got := decode[overviewBody](t, rec)
	if len(got.Open) != 1 || got.Open[0].Number != sent.Number || got.Open[0].Title != "Website redesign" ||
		got.Open[0].Currency != "USD" || got.Open[0].Total != sent.Total || got.Open[0].Balance != sent.Total ||
		got.Open[0].DueOn != sent.DueOn {
		t.Fatalf("open %+v, sent %+v", got.Open, sent)
	}
	if len(got.Owed) != 1 || got.Owed[0].Currency != "USD" || got.Owed[0].Total != sent.Total || !got.Invoiced ||
		got.NextDue != sent.DueOn || got.Overdue != 0 || got.OverdueSince != "" {
		t.Fatalf("after sending: %s", rec.Body)
	}
	// It rose on the day it is dated, or today if that is still to come where the business is.
	rose := min(got.Open[0].IssuedOn, got.Today)
	if steps := got.History.Steps; got.History.Opening != 0 || len(steps) != 1 || steps[0].On != rose ||
		steps[0].Balance != sent.Total {
		t.Fatalf("history %+v", got.History)
	}

	// Neither no session nor staff's opens it.
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview"}), http.StatusUnauthorized, "unauthorized")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: sam}),
		http.StatusUnauthorized, "unauthorized")

	// The customer's contact sees only their own.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	var hp models.Customer
	if err := a.db.Where("slug = ?", "harbor-pine-dental").First(&hp).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": a.askForLink(hp.ID, "billing@harborpine.example")}})
	expect(t, rec, http.StatusCreated, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: portalCookie(rec)})
	expect(t, rec, http.StatusOK, "")
	if theirs := decode[overviewBody](t, rec); !reflect.DeepEqual(theirs.Open, fresh.Open) || theirs.Invoiced {
		t.Fatalf("Harbor & Pine sees %s", rec.Body)
	}
}

// The overview when the database fails answers 500, and says nothing of why.
func TestThePortalsOverviewWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	billing(t, a)
	cookie := a.kestrelSignedIn()
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: cookie}))
}
