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
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// retryingBody is the invoice autopay is retrying for a subscription.
type retryingBody struct {
	Invoice  string `json:"invoice"`
	IssuedOn string `json:"issued_on"`
	Tries    int    `json:"tries"`
	Next     string `json:"next"`
	Then     string `json:"then"`
}

// failingListBody is the subscriptions list, read for what it says of
// those autopay is failing for.
type failingListBody struct {
	Items []struct {
		ID       uint64        `json:"id"`
		Retrying *retryingBody `json:"retrying"`
	} `json:"items"`
	Total  int64 `json:"total"`
	Counts struct {
		Failing int64 `json:"failing"`
	} `json:"counts"`
	Figures struct {
		Failing int `json:"failing"`
		Soonest *struct {
			Customer string `json:"customer"`
			Invoice  string `json:"invoice"`
		} `json:"soonest"`
	} `json:"figures"`
}

// A subscription whose invoice autopay is retrying is failing: the Failing
// tab lists it with the invoice, its tries and the days of the next two,
// the counts and the figure count it, the rail's count is it, and its page
// says the invoice, which its list of invoices says autopay is retrying,
// with the next try. One that is not failing says nothing of it. A count the
// server cannot read says so.
func TestFailingSubscriptionsThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", firstOfMonths(2))})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	other := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", firstOfMonths(3))}))
	var sub models.Subscription
	if err := a.db.Take(&sub, made.ID).Error; err != nil {
		t.Fatal(err)
	}
	a.chargesCard(t, sub.CustomerID)
	a.chargesItself(t, sub.ID)
	number, issued, now := "INV-2026-0412", "2026-12-01", time.Now().UTC()
	if err := a.db.Create(&models.Invoice{
		Number: &number, CustomerID: sub.CustomerID, Status: models.InvoiceDue, IssuedOn: issued, DueOn: issued,
		Currency: sub.Currency, SubscriptionID: &sub.ID, RunOn: &issued, AutopayState: models.AutopayRetrying,
		AutopayTries: 2, AutopayOn: issued, AutopayFirstOn: issued, AutopayLastOn: "2026-12-04",
		CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	want := retryingBody{Invoice: number, IssuedOn: issued, Tries: 2, Next: "2026-12-08", Then: "2026-12-15"}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions?failing=1", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	list := decode[failingListBody](t, rec)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != made.ID || list.Items[0].Retrying == nil ||
		*list.Items[0].Retrying != want || list.Counts.Failing != 1 || list.Figures.Failing != 1 ||
		list.Figures.Soonest == nil || list.Figures.Soonest.Customer != "Kestrel Law" ||
		list.Figures.Soonest.Invoice != number {
		t.Errorf("failing: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions/failing", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Count int `json:"count"`
	}](t, rec); got.Count != 1 {
		t.Errorf("the rail counts %s", rec.Body)
	}
	for id, want := range map[uint64]*retryingBody{made.ID: &want, other.ID: nil} {
		rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", id), cookie: sam})
		expect(t, rec, http.StatusOK, "")
		got := decode[struct {
			Retrying *retryingBody `json:"retrying"`
			Invoices []struct {
				Number  string `json:"number"`
				Autopay string `json:"autopay"`
				NextTry string `json:"next_try"`
			} `json:"invoices"`
		}](t, rec)
		if (got.Retrying == nil) != (want == nil) || want != nil && *got.Retrying != *want {
			t.Errorf("subscription %d: %s", id, rec.Body)
		}
		if want != nil && (len(got.Invoices) != 1 || got.Invoices[0].Number != number ||
			got.Invoices[0].Autopay != models.AutopayRetrying || got.Invoices[0].NextTry != want.Next) {
			t.Errorf("subscription %d's invoices: %+v", id, got.Invoices)
		}
	}

	// The page reads the invoices the subscription issued before the one
	// autopay is retrying.
	for path, after := range map[string]int{
		"/api/v1/admin/subscriptions/failing": 0, fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID): 1,
	} {
		t.Run(path, func(t *testing.T) {
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: after})
			expect(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}), http.StatusInternalServerError,
				"internal_error")
		})
	}
}
