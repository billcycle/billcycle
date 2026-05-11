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
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

// listedBillingBody is a customer as the list shows them, read for their
// subscription and their autopay, with the invoice autopay is retrying.
type listedBillingBody struct {
	Slug         string `json:"slug"`
	Subscription *struct {
		ID          uint64  `json:"id"`
		Name        string  `json:"name"`
		Status      string  `json:"status"`
		Currency    string  `json:"currency"`
		Amount      int64   `json:"amount"`
		EveryCount  int     `json:"every_count"`
		EveryUnit   string  `json:"every_unit"`
		OnDay       int     `json:"on_day"`
		StartsOn    string  `json:"starts_on"`
		PausedUntil *string `json:"paused_until"`
		Cancelled   *struct {
			EndsOn string `json:"ends_on"`
		} `json:"cancelled"`
		EndedOn *string `json:"ended_on"`
		More    int     `json:"more"`
	} `json:"subscription"`
	Autopay struct {
		Status string `json:"status"`
		Method *struct {
			Method    string `json:"method"`
			Brand     string `json:"brand"`
			Last4     string `json:"last4"`
			ExpiresIn *int   `json:"expires_in"`
		} `json:"method"`
		Failing *struct {
			Tries int    `json:"tries"`
			Next  string `json:"next"`
		} `json:"failing"`
	} `json:"autopay"`
}

type listedBillingPage struct {
	Items  []listedBillingBody `json:"items"`
	Total  int64               `json:"total"`
	Counts struct {
		All     int64 `json:"all"`
		Autopay int64 `json:"autopay"`
	} `json:"counts"`
}

// The customers list shows each customer's subscription and autopay: Kestrel
// Law's care, still to start, charged to the card its contact saved for
// autopay, with a warning once the card runs out next month; Harbor's
// nothing, and autopay off. The On autopay tab and the Autopay filter hold
// Kestrel alone, and the filter refuses what it does not know.
func TestTheCustomersListsSubscriptionsAndAutopay(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	start := firstOfMonths(2)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", start)})
	expect(t, rec, http.StatusCreated, "")
	made := decode[subscriptionBody](t, rec)
	list := func(query string) listedBillingPage {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers" + query, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[listedBillingPage](t, rec)
	}

	before := list("")
	if before.Counts.All != 2 || before.Counts.Autopay != 0 || len(before.Items) != 2 {
		t.Fatalf("before autopay: %+v", before)
	}
	harbor, kestrel := before.Items[0], before.Items[1]
	if harbor.Slug != "harbor-pine-dental" || harbor.Subscription != nil || harbor.Autopay.Status != models.AutopayOff ||
		harbor.Autopay.Method != nil {
		t.Errorf("Harbor: %+v", harbor)
	}
	if s := kestrel.Subscription; s == nil || s.ID != made.ID || s.Name != "Managed IT" ||
		s.Status != models.SubscriptionScheduled || s.Currency != "USD" || s.Amount != made.Amount ||
		s.EveryCount != 1 || s.EveryUnit != models.EveryMonths || s.OnDay != 1 || s.StartsOn != start ||
		s.PausedUntil != nil || s.Cancelled != nil || s.EndedOn != nil || s.More != 0 {
		t.Errorf("Kestrel's subscription: %+v", s)
	}
	if kestrel.Autopay.Status != models.AutopayOff || kestrel.Autopay.Method != nil {
		t.Errorf("Kestrel's autopay before: %+v", kestrel.Autopay)
	}

	saved := a.kestrelTurnsOnAutopay(t)
	on := list("?status=autopay")
	if on.Counts.Autopay != 1 || on.Total != 1 || len(on.Items) != 1 || on.Items[0].Slug != "kestrel-law" {
		t.Fatalf("on autopay: %+v", on)
	}
	if m := on.Items[0].Autopay.Method; on.Items[0].Autopay.Status != models.AutopayOn || m == nil ||
		m.Method != models.MethodCard || m.Brand != saved.Brand || m.Last4 != saved.Last4 || m.ExpiresIn != nil {
		t.Errorf("Kestrel's autopay: %+v %+v", on.Items[0].Autopay, m)
	}
	if got := list("?autopay=on"); got.Total != 1 || got.Items[0].Slug != "kestrel-law" {
		t.Errorf("filtered on: %+v", got)
	}
	if got := list("?autopay=off"); got.Total != 1 || got.Items[0].Slug != "harbor-pine-dental" {
		t.Errorf("filtered off: %+v", got)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers?autopay=sometimes", cookie: sam}),
		http.StatusUnprocessableEntity, "validation_failed")

	// The card runs out next month, where the business is, which the list
	// warns of.
	zone, err := time.LoadLocation(a.settings.Current().General.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	next := time.Now().In(zone).AddDate(0, 0, 1-time.Now().In(zone).Day()).AddDate(0, 1, 0)
	if err := a.db.Model(&models.PaymentMethod{}).Where("id = ?", saved.ID).
		Updates(map[string]any{"exp_month": int(next.Month()), "exp_year": next.Year()}).Error; err != nil {
		t.Fatal(err)
	}
	if m := list("?status=autopay").Items[0].Autopay.Method; m == nil || m.ExpiresIn == nil || *m.ExpiresIn != 1 {
		t.Errorf("a card running out next month: %+v", m)
	}
}

// The list says whom autopay is failing for: nothing while it waits to
// charge Kestrel Law's invoice, and once the bank declines the card, how
// many times it did and the day of the next try, the invoice's own.
func TestTheCustomersListSaysWhomAutopayIsFailingFor(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	a.kestrelAutopaysWith(t, cardShort)
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"autopay_state": models.AutopayWaiting, "autopay_on": "2026-01-02",
	}).Error; err != nil {
		t.Fatal(err)
	}
	kestrel := func() listedBillingBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers?status=autopay", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		page := decode[listedBillingPage](t, rec)
		if len(page.Items) != 1 || page.Items[0].Slug != "kestrel-law" {
			t.Fatalf("on autopay: %+v", page)
		}
		return page.Items[0]
	}
	if f := kestrel().Autopay.Failing; f != nil {
		t.Errorf("failing before a try: %+v", f)
	}

	expect(t, a.do(request{method: http.MethodPost, path: devAutopay, cookie: sam}), http.StatusOK, "")
	rec := a.do(request{method: http.MethodGet, path: triesPath + "/" + sent.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	tried := decode[invoiceAutopayBody](t, rec)
	if f := kestrel().Autopay.Failing; f == nil || f.Tries != 1 || f.Next == "" || f.Next != tried.Next {
		t.Errorf("failing after a try: %+v, want once, next on %q", f, tried.Next)
	}
}
