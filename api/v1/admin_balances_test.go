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
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

// owedBody is what invoices come to in one currency.
type owedBody struct {
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
}

// balancesBody is the customers list as the balances read it: each
// customer's slug with what they owe and their account credit, the tabs'
// counts and the totals.
type balancesBody struct {
	Items []struct {
		Slug    string     `json:"slug"`
		Owed    []owedBody `json:"owed"`
		Overdue []owedBody `json:"overdue"`
		Credit  int64      `json:"credit"`
	} `json:"items"`
	Total  int64 `json:"total"`
	Counts struct {
		All      int64 `json:"all"`
		Owing    int64 `json:"owing"`
		Overdue  int64 `json:"overdue"`
		Archived int64 `json:"archived"`
	} `json:"counts"`
	Owed struct {
		All    []owedBody `json:"all"`
		Listed []owedBody `json:"listed"`
	} `json:"owed"`
}

// standingBody is where a customer stands, as their page is sent it.
type standingBody struct {
	Today    string     `json:"today"`
	Currency string     `json:"currency"`
	Owed     []owedBody `json:"owed"`
	Late     []owedBody `json:"late"`
	Billed   []owedBody `json:"billed"`
	Open     []struct {
		Number   string `json:"number"`
		Title    string `json:"title"`
		Status   string `json:"status"`
		IssuedOn string `json:"issued_on"`
		DueOn    string `json:"due_on"`
		Currency string `json:"currency"`
		Total    int64  `json:"total"`
		Balance  int64  `json:"balance"`
		Clearing int64  `json:"clearing"`
	} `json:"open"`
	NextDue string `json:"next_due"`
	Overdue int    `json:"overdue"`
	History struct {
		From    string `json:"from"`
		To      string `json:"to"`
		Opening int64  `json:"opening"`
		Steps   []struct {
			On      string `json:"on"`
			Balance int64  `json:"balance"`
		} `json:"steps"`
	} `json:"history"`
}

// What each customer owes is on the list, with the tabs of those who owe
// and who are late and what they come to; where one stands is on their page;
// and what every open invoice comes to is on the invoices list. Before
// anything is sent each is there, and empty rather than missing.
func TestBalancesThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	get := func(path string, status int) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}), status, "")
	}
	list := func(query string) balancesBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers" + query, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[balancesBody](t, rec)
	}
	account := func() standingBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/account", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[standingBody](t, rec)
	}
	outstanding := func() []owedBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Outstanding []owedBody `json:"outstanding"`
		}](t, rec).Outstanding
	}
	today := time.Now().UTC().Format(time.DateOnly)

	l := list("")
	if len(l.Items) != 1 || l.Items[0].Owed == nil || len(l.Items[0].Owed) != 0 || l.Items[0].Overdue == nil ||
		l.Counts.Owing != 0 || l.Owed.All == nil || len(l.Owed.All) != 0 || l.Owed.Listed == nil {
		t.Fatalf("before anything is sent, the list: %+v", l)
	}
	if acc := account(); acc.Currency != "USD" || acc.Owed == nil || acc.Late == nil || acc.Billed == nil ||
		acc.Open == nil || len(acc.Open) != 0 || acc.NextDue != "" || acc.History.Steps == nil {
		t.Fatalf("before anything is sent, the account: %+v", acc)
	}
	if o := outstanding(); o == nil || len(o) != 0 {
		t.Fatalf("before anything is sent, outstanding %#v, want nothing, not missing", o)
	}

	// One invoice due in its fifteen days, and one long overdue.
	due, late := sentDraft(t, a, sam), sentDraft(t, a, sam)
	lateOn := time.Now().UTC().AddDate(0, 0, -45).Format(time.DateOnly)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", late.ID).Update("due_on", lateOn).Error; err != nil {
		t.Fatal(err)
	}
	both := []owedBody{{"USD", due.Total + late.Total}}

	l = list("")
	if len(l.Items) != 1 || !slices.Equal(l.Items[0].Owed, both) ||
		!slices.Equal(l.Items[0].Overdue, []owedBody{{"USD", late.Total}}) ||
		l.Counts.All != 1 || l.Counts.Owing != 1 || l.Counts.Overdue != 1 || l.Counts.Archived != 0 ||
		!slices.Equal(l.Owed.All, both) || !slices.Equal(l.Owed.Listed, both) {
		t.Fatalf("the list: %+v", l)
	}
	if l := list("?status=overdue&sort=balance"); l.Total != 1 || l.Items[0].Slug != "kestrel-law" {
		t.Errorf("the Overdue tab: %+v", l)
	}
	// What the list holds is added up apart from what everybody owes.
	if l := list("?status=owing&q=nobody"); l.Total != 0 || len(l.Owed.Listed) != 0 || !slices.Equal(l.Owed.All, both) {
		t.Errorf("the Owing tab, searched for nobody: %+v", l)
	}
	get("/api/v1/admin/customers?sort=oldest", http.StatusUnprocessableEntity)
	get("/api/v1/admin/customers?status=late", http.StatusUnprocessableEntity)

	acc := account()
	if acc.Today != today || !slices.Equal(acc.Owed, both) || !slices.Equal(acc.Late, []owedBody{{"USD", late.Total}}) ||
		!slices.Equal(acc.Billed, both) || acc.Overdue != 1 || len(acc.Open) != 2 {
		t.Fatalf("the account: %+v", acc)
	}
	// The open invoices are the soonest due first, so the late one leads,
	// and the one after it is the next due.
	if o := acc.Open; o[0].Number != late.Number || o[0].Status != "overdue" || o[0].DueOn != lateOn ||
		o[1].Number != due.Number || o[1].Status != "due" || acc.NextDue != o[1].DueOn || o[1].Total != due.Total ||
		o[1].Balance != due.Total || o[1].Clearing != 0 || o[1].Currency != "USD" || o[1].Title == "" ||
		o[1].IssuedOn == "" {
		t.Errorf("the open invoices: %+v, next due %q", acc.Open, acc.NextDue)
	}
	if h := acc.History; h.To != today || len(h.Steps) == 0 || h.Steps[len(h.Steps)-1].Balance != due.Total+late.Total {
		t.Errorf("the history: %+v", h)
	}
	get("/api/v1/admin/customers/nobody/account", http.StatusNotFound)

	if o := outstanding(); !slices.Equal(o, both) {
		t.Errorf("outstanding %+v, want %+v", o, both)
	}
}
