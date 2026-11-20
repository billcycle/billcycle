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

// portalSubscriptionBody is a subscription as the portal has it.
type portalSubscriptionBody struct {
	ID          uint64  `json:"id"`
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	Currency    string  `json:"currency"`
	EveryCount  int     `json:"every_count"`
	EveryUnit   string  `json:"every_unit"`
	OnDay       int     `json:"on_day"`
	StartsOn    string  `json:"starts_on"`
	EndsOn      *string `json:"ends_on"`
	PausedUntil *string `json:"paused_until"`
	Amount      int64   `json:"amount"`
	Waiting     []struct {
		Number  string `json:"number"`
		Monthly int64  `json:"monthly"`
	} `json:"waiting"`
	Next *struct {
		On    string `json:"on"`
		DueOn string `json:"due_on"`
		Lines []struct {
			Kind        string `json:"kind"`
			Product     string `json:"product"`
			Description string `json:"description"`
			Amount      int64  `json:"amount"`
			Once        bool   `json:"once"`
		} `json:"lines"`
		Subtotal int64 `json:"subtotal"`
		Taxes    []struct {
			Amount int64 `json:"amount"`
		} `json:"taxes"`
		Total int64 `json:"total"`
	} `json:"next"`
	Paid struct {
		Count   int64 `json:"count"`
		Total   int64 `json:"total"`
		Autopay int64 `json:"autopay"`
	} `json:"paid"`
	Pending *struct {
		Invoice string `json:"invoice"`
		Amount  int64  `json:"amount"`
		On      string `json:"on"`
	} `json:"pending"`
	Quote *struct {
		Number     string `json:"number"`
		Title      string `json:"title"`
		ApprovedBy string `json:"approved_by"`
		ApprovedOn string `json:"approved_on"`
	} `json:"quote"`
}

// portalSubscriptionPageBody is a subscription as its page in the portal
// has it.
type portalSubscriptionPageBody struct {
	portalSubscriptionBody
	Invoices []struct {
		Number   string `json:"number"`
		RunOn    string `json:"run_on"`
		IssuedOn string `json:"issued_on"`
		DueOn    string `json:"due_on"`
		Standing string `json:"standing"`
		Total    int64  `json:"total"`
		Balance  int64  `json:"balance"`
		PaidOn   string `json:"paid_on"`
		PaidWith *struct {
			Method    string `json:"method"`
			Reference string `json:"reference"`
			Autopay   bool   `json:"autopay"`
		} `json:"paid_with"`
	} `json:"invoices"`
	ThisYear int64  `json:"this_year"`
	Today    string `json:"today"`
}

// A customer sees their own subscriptions in the portal: none before staff
// set one up; then each with the invoice its next run will make, line by
// line, what autopay is still to charge for an invoice it sent, and what its
// invoices paid this year; and on its page the invoices it sent them, each
// paid one with how. Another customer's is not found, and nobody signed out
// sees any.
func TestSubscriptionsInThePortal(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	list := func() ([]portalSubscriptionBody, string) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/subscriptions", cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		got := decode[struct {
			Subscriptions []portalSubscriptionBody `json:"subscriptions"`
			Today         string                   `json:"today"`
		}](t, rec)
		return got.Subscriptions, got.Today
	}
	if subs, today := list(); subs == nil || len(subs) != 0 || today == "" {
		t.Fatalf("before any: %+v on %q", subs, today)
	}

	today := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions",
		cookie: sam})).Today
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", today)}))
	expect(t, a.do(request{method: http.MethodPost, path: devRuns, cookie: sam}), http.StatusOK, "")
	path := fmt.Sprintf("/api/v1/portal/subscriptions/%d", made.ID)
	page := func() portalSubscriptionPageBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: kestrel})
		expect(t, rec, http.StatusOK, "")
		return decode[portalSubscriptionPageBody](t, rec)
	}
	sent := page().Invoices[0]
	var inv models.Invoice
	if err := a.db.Where("number = ?", sent.Number).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	a.chargesCard(t, inv.CustomerID)
	a.chargesItself(t, made.ID)
	if err := a.db.Model(&inv).Updates(map[string]any{
		"autopay_state": models.AutopayWaiting, "autopay_on": sent.DueOn,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if subs, _ := list(); len(subs) != 1 || subs[0].Pending == nil || subs[0].Pending.Invoice != sent.Number ||
		subs[0].Pending.Amount != sent.Total || subs[0].Pending.On != sent.DueOn {
		t.Fatalf("still to charge %+v", subs)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(sent.Total, sent.Number, sent.Total)}), http.StatusCreated, "")

	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		t.Fatal(err)
	}
	next := time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	subs, _ := list()
	if len(subs) != 1 {
		t.Fatalf("listed %+v", subs)
	}
	got := subs[0]
	if got.ID != made.ID || got.Name != "Managed IT" || got.Status != models.SubscriptionActive || got.Currency != "USD" ||
		got.EveryCount != 1 || got.EveryUnit != models.EveryMonths || got.OnDay != 1 || got.StartsOn != today ||
		got.EndsOn != nil || got.PausedUntil != nil || got.Amount != 219600 || got.Paid.Count != 1 ||
		got.Paid.Total != sent.Total || got.Paid.Autopay != 0 || got.Pending != nil {
		t.Fatalf("listed %+v", got)
	}
	if n := got.Next; n == nil || n.On != next.Format(time.DateOnly) ||
		n.DueOn != next.AddDate(0, 0, 15).Format(time.DateOnly) || len(n.Lines) != 3 ||
		n.Lines[0].Description != "Design, one day" || n.Lines[0].Amount != 120000 || n.Lines[1].Product != "" ||
		n.Lines[2].Kind != models.LineDiscount || n.Lines[2].Amount != -24400 || n.Subtotal != 219600 ||
		n.Total != n.Subtotal+sumTaxes(n.Taxes) {
		t.Fatalf("its next invoice %+v", got.Next)
	}

	one := page()
	if one.ID != made.ID || one.Next == nil || one.ThisYear != 1 || one.Today != today || len(one.Invoices) != 1 {
		t.Fatalf("its page %+v", one)
	}
	if inv := one.Invoices[0]; inv.Number != sent.Number || inv.RunOn != today || inv.IssuedOn != today ||
		inv.DueOn != day.AddDate(0, 0, 15).Format(time.DateOnly) || inv.Standing != "paid" || inv.Balance != 0 ||
		inv.PaidOn != today || inv.PaidWith == nil || inv.PaidWith.Method != "check" || inv.PaidWith.Reference != "3134" ||
		inv.PaidWith.Autopay {
		t.Fatalf("its invoice %+v", inv)
	}

	// Had autopay made the payment, the list counts the invoice as paid by
	// autopay, and the page says so of it.
	if err := a.db.Model(&models.Payment{}).Where("customer_id = (?)",
		a.db.Model(&models.Invoice{}).Select("customer_id").Where("number = ?", sent.Number)).
		Update("autopay", true).Error; err != nil {
		t.Fatal(err)
	}
	if subs, _ := list(); len(subs) != 1 || subs[0].Paid.Count != 1 || subs[0].Paid.Autopay != 1 {
		t.Errorf("paid by autopay, listed %+v", subs)
	}
	if inv := page().Invoices[0]; inv.PaidWith == nil || !inv.PaidWith.Autopay {
		t.Errorf("paid by autopay, its invoice %+v", inv)
	}

	// A quote waiting on them that approving would add to it is said with
	// it, on the list and on its page.
	if len(got.Waiting) != 0 || got.Waiting == nil {
		t.Errorf("waiting before any quote: %+v", got.Waiting)
	}
	quote := planBody("kestrel-law", today)
	quote["monthly_as"], quote["subscription"] = "add", made.ID
	number := decode[quoteBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam,
		body: quote})).Number
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/" + number + "/send", cookie: sam,
		body: map[string]any{
			"to": []string{"billing@kestrel.example"}, "subject": "Your quote", "message": "Hi Maya,\n\nHere it is.",
		}}), http.StatusOK, "")
	if subs, _ := list(); len(subs) != 1 || len(subs[0].Waiting) != 1 || subs[0].Waiting[0].Number != number ||
		subs[0].Waiting[0].Monthly != 15000 {
		t.Errorf("waiting %+v", subs)
	}
	if w := page().Waiting; len(w) != 1 || w[0].Number != number {
		t.Errorf("its page has %+v waiting", w)
	}

	// Harbor & Pine Dental's subscription is theirs alone.
	a.harborCustomer()
	theirs := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("harbor-pine-dental", firstOfMonths(1))}))
	for _, p := range []string{fmt.Sprintf("/api/v1/portal/subscriptions/%d", theirs.ID), "/api/v1/portal/subscriptions/999"} {
		expect(t, a.do(request{method: http.MethodGet, path: p, cookie: kestrel}), http.StatusNotFound, "not_found")
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/subscriptions/x", cookie: kestrel}),
		http.StatusBadRequest, "bad_request")
	if subs, _ := list(); len(subs) != 1 {
		t.Errorf("Kestrel see %d subscriptions", len(subs))
	}
	for _, p := range []string{"/api/v1/portal/subscriptions", path} {
		expect(t, a.do(request{method: http.MethodGet, path: p}), http.StatusUnauthorized, "unauthorized")
	}
}

// sumTaxes is what taxes come to.
func sumTaxes(taxes []struct {
	Amount int64 `json:"amount"`
},
) int64 {
	var out int64
	for _, x := range taxes {
		out += x.Amount
	}
	return out
}

// A database that fails is a 500 that says nothing of why, from the list
// and from a subscription's page.
func TestPortalSubscriptionsWhenTheDatabaseFails(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	today := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions",
		cookie: sam})).Today
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", today)}))
	for _, p := range []string{"/api/v1/portal/subscriptions", fmt.Sprintf("/api/v1/portal/subscriptions/%d", made.ID)} {
		t.Run(p, func(t *testing.T) {
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "subscription_lines"})
			failed(t, a.do(request{method: http.MethodGet, path: p, cookie: kestrel}))
		})
	}
}
