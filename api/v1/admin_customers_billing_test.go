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
	"bytes"
	"encoding/json"
	"fmt"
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
// many times it did and the day of the next try, the invoice's own. Were it
// a bank account, once Settings keeps autopay from those, they are on the tab
// still, paused, with no method and nothing failing, as it tries no more.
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

	if err := a.db.Model(&models.PaymentMethod{}).Where("kind = ?", models.MethodCard).
		Updates(map[string]any{"kind": models.MethodBankAccount, "card_brand": "", "bank_name": "Chase"}).Error; err != nil {
		t.Fatal(err)
	}
	if got := kestrel().Autopay; got.Status != models.AutopayOn || got.Method == nil || got.Failing == nil {
		t.Errorf("charging a bank account: %+v", got)
	}
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/autopay", cookie: sam,
		body: map[string]any{"bank_accounts": false}}), http.StatusOK, "")
	if got := kestrel().Autopay; got.Status != models.AutopayPaused || got.Method != nil || got.Failing != nil {
		t.Errorf("with bank accounts left out: %+v", got)
	}
}

// shownBody is the subscription a customer's account says, read for what
// tells one way it stands from another.
type shownBody struct {
	ID      uint64  `json:"id"`
	Status  string  `json:"status"`
	EndedOn *string `json:"ended_on"`
	More    int     `json:"more"`
}

// A customer's account says the subscription the customers list shows for
// them, which their form's side card says: chosen as the list chooses it, and
// answered as the list answers it, through each way it can stand. Harbor has
// none, which is null in both; Kestrel Law has one to start, then two, then
// one once the first is ended, and then only ended ones, of which the first
// made is shown.
func TestACustomersAccountSaysTheSubscriptionTheListShows(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	listed := func(slug string) json.RawMessage {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers?q=" + slug[:6], cookie: sam})
		expect(t, rec, http.StatusOK, "")
		var page struct {
			Items []struct {
				Slug         string          `json:"slug"`
				Subscription json.RawMessage `json:"subscription"`
			} `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || len(page.Items) != 1 ||
			page.Items[0].Slug != slug {
			t.Fatalf("the list for %s: %s (%v)", slug, rec.Body, err)
		}
		return page.Items[0].Subscription
	}
	// shown is the subscription the account says for slug, which must be
	// what the list says, to the byte.
	shown := func(slug string) *shownBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/" + slug + "/account", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		var raw struct {
			Subscription json.RawMessage `json:"subscription"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if list := listed(slug); !bytes.Equal(raw.Subscription, list) {
			t.Fatalf("%s's account says %s, the list %s", slug, raw.Subscription, list)
		}
		return decode[struct {
			Subscription *shownBody `json:"subscription"`
		}](t, rec).Subscription
	}
	begin := func(name string) uint64 {
		t.Helper()
		body := careBody("kestrel-law", firstOfMonths(2))
		body["name"] = name
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam, body: body})
		expect(t, rec, http.StatusCreated, "")
		return decode[subscriptionBody](t, rec).ID
	}
	end := func(id uint64) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d/end", id),
			cookie: sam, body: map[string]any{"when": "now"}}), http.StatusOK, "")
	}

	var care, site uint64
	tests := []struct {
		name   string
		change func()
		// id is the subscription shown, nil for none.
		id     func() uint64
		status string
		more   int
		ended  bool
	}{
		{"none", func() {}, nil, "", 0, false},
		{"one to start", func() { care = begin("Managed IT") }, func() uint64 { return care },
			models.SubscriptionScheduled, 0, false},
		{"two", func() { site = begin("Website care") }, func() uint64 { return care }, models.SubscriptionScheduled,
			1, false},
		{"one left once the other ended", func() { end(care) }, func() uint64 { return site },
			models.SubscriptionScheduled, 0, false},
		{"only ended ones", func() { end(site) }, func() uint64 { return care }, models.SubscriptionEnded, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.change()
			if s := shown("harbor-pine-dental"); s != nil {
				t.Errorf("Harbor's: %+v, want none", s)
			}
			s := shown("kestrel-law")
			if tt.id == nil {
				if s != nil {
					t.Errorf("Kestrel's: %+v, want none", s)
				}
				return
			}
			if s == nil || s.ID != tt.id() || s.Status != tt.status || s.More != tt.more ||
				(s.EndedOn != nil) != tt.ended {
				t.Errorf("Kestrel's: %+v, want %d %s with %d more, ended %v", s, tt.id(), tt.status, tt.more, tt.ended)
			}
		})
	}
}
