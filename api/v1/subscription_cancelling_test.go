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

// cancellingBody is a subscription's page in the portal as cancelling it
// reads it: the day it would run to if cancelled now, its cancellation, and
// the run a cancellation forwent.
type cancellingBody struct {
	portalSubscriptionPageBody
	CancelEnds *string `json:"cancel_ends"`
	Cancelled  *struct {
		At     time.Time `json:"at"`
		EndsOn string    `json:"ends_on"`
	} `json:"cancelled"`
	Forgone *struct {
		On    string `json:"on"`
		Total int64  `json:"total"`
	} `json:"forgone"`
}

// cancellationPageBody is a subscription's page in admin as a cancellation
// reads it: the cancellation, what it leaves owed and who was told.
type cancellationPageBody struct {
	subscriptionPageBody
	Cancelled *struct {
		At     time.Time `json:"at"`
		By     string    `json:"by"`
		Reason string    `json:"reason"`
		EndsOn string    `json:"ends_on"`
	} `json:"cancelled"`
	Owed *struct {
		Number  string `json:"number"`
		Payable int64  `json:"payable"`
		DueOn   string `json:"due_on"`
	} `json:"owed"`
	Told []struct {
		ID      uint64    `json:"id"`
		Staff   bool      `json:"staff"`
		To      string    `json:"to"`
		Subject string    `json:"subject"`
		Status  string    `json:"status"`
		At      time.Time `json:"at"`
	} `json:"told"`
}

// cancelledListBody is the list of subscriptions as its Cancelled tab reads
// it.
type cancelledListBody struct {
	Items []struct {
		ID        uint64 `json:"id"`
		Cancelled *struct {
			By     string `json:"by"`
			EndsOn string `json:"ends_on"`
		} `json:"cancelled"`
	} `json:"items"`
	Counts struct {
		Active    int64 `json:"active"`
		Cancelled int64 `json:"cancelled"`
	} `json:"counts"`
	Figures struct {
		Cancelled     int64   `json:"cancelled"`
		CancelledEnds *string `json:"cancelled_ends"`
	} `json:"figures"`
}

// A customer cancels a subscription in the portal: it runs to the end of the
// month invoiced, with no next invoice, the one it forwent shown instead, and
// they are told, and staff at the address Settings › Customer portal tells
// them at. Staff see the cancellation on its page and the
// list's Cancelled tab, with what it leaves owed and the emails sent. The
// customer keeps it, and so, as the customer asks, do staff, saying how; the
// customer asks for a change, which staff are emailed. Staff viewing the
// portal decide none of it, and nobody signed out sees any.
func TestCancellingASubscription(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	today := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions",
		cookie: sam})).Today
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", today)}))
	expect(t, a.do(request{method: http.MethodPost, path: devRuns, cookie: sam}), http.StatusOK, "")
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		t.Fatal(err)
	}
	next := time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	ends, back := next.AddDate(0, 0, -1).Format(time.DateOnly), next.Format(time.DateOnly)

	portal := fmt.Sprintf("/api/v1/portal/subscriptions/%d", made.ID)
	admin := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)
	act := func(path string, cookie *http.Cookie, body any) cancellingBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: path, cookie: cookie, body: body})
		expect(t, rec, http.StatusOK, "")
		return decode[cancellingBody](t, rec)
	}
	page := func() cancellationPageBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: admin, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[cancellationPageBody](t, rec)
	}

	before := decode[cancellingBody](t, a.do(request{method: http.MethodGet, path: portal, cookie: kestrel}))
	if before.CancelEnds == nil || *before.CancelEnds != ends || before.Cancelled != nil || before.Next == nil ||
		before.Forgone != nil {
		t.Fatalf("before: it would run to %v, cancelled %+v, next %+v", before.CancelEnds, before.Cancelled, before.Next)
	}
	if p := page(); p.Cancelled != nil || p.Owed != nil || p.Told == nil || len(p.Told) != 0 {
		t.Fatalf("its page before: %+v, owed %+v, told %+v", p.Cancelled, p.Owed, p.Told)
	}
	if last := a.portalFacts(sam).LastCancelled; last != nil {
		t.Fatalf("Settings › Customer portal names %+v cancelled before any was", last)
	}

	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/portal", cookie: sam,
		body: map[string]any{"tell_staff_at": "cancellations@fjordworks.example"}}), http.StatusOK, "")
	cancelled := act(portal+"/cancel", kestrel, map[string]any{"reason": "Moving the practice"})
	if cancelled.Status != models.SubscriptionActive || cancelled.Cancelled == nil || cancelled.Cancelled.EndsOn != ends ||
		cancelled.CancelEnds != nil || cancelled.Next != nil || cancelled.Forgone == nil ||
		cancelled.Forgone.On != back || cancelled.Forgone.Total != before.Next.Total {
		t.Fatalf("cancelled: %s, %+v, would end %v, next %+v, forgone %+v", cancelled.Status, cancelled.Cancelled,
			cancelled.CancelEnds, cancelled.Next, cancelled.Forgone)
	}
	expect(t, a.do(request{method: http.MethodPost, path: portal + "/cancel", cookie: kestrel, body: map[string]any{}}),
		http.StatusConflict, "conflict")

	p := page()
	if c := p.Cancelled; c == nil || c.By != "Maya Brooks" || c.Reason != "Moving the practice" || c.EndsOn != ends ||
		p.NextRunOn != nil {
		t.Fatalf("its page: %+v, next %v", p.Cancelled, p.NextRunOn)
	}
	// Settings › Customer portal names it under the switch that lets
	// customers cancel.
	if last := a.portalFacts(sam).LastCancelled; last == nil || last.ID != made.ID || last.Name != made.Name ||
		last.Customer != (namedBody{Slug: "kestrel-law", Name: "Kestrel Law"}) || !last.At.Equal(p.Cancelled.At) ||
		last.EndsOn != ends || last.Ended {
		t.Fatalf("the last cancelled: %+v, want %d to %s", last, made.ID, ends)
	}
	if o := p.Owed; o == nil || p.Invoices[0].Number == nil || o.Number != *p.Invoices[0].Number ||
		o.Payable != p.Invoices[0].Total {
		t.Fatalf("owed %+v, its invoices %+v", p.Owed, p.Invoices)
	}
	if len(p.Told) != 2 || p.Told[0].Staff || p.Told[0].To != "billing@kestrel.example" ||
		p.Told[0].Subject == "" || !p.Told[1].Staff || p.Told[1].To != "cancellations@fjordworks.example" ||
		p.Told[1].Status != models.EmailQueued ||
		p.Told[1].At.Sub(p.Cancelled.At) < 0 || p.Told[1].At.Sub(p.Cancelled.At) > 2*time.Second {
		t.Fatalf("told %+v, cancelled at %v", p.Told, p.Cancelled.At)
	}
	// Once sent, an email says when.
	sentAt := p.Cancelled.At.Add(time.Minute)
	if err := a.db.Model(&models.Email{}).Where("id = ?", p.Told[0].ID).
		Updates(map[string]any{"status": models.EmailSent, "sent_at": sentAt}).Error; err != nil {
		t.Fatal(err)
	}
	if sent := page().Told[0]; sent.Status != models.EmailSent || !sent.At.Equal(sentAt) {
		t.Fatalf("sent: %+v, want at %v", sent, sentAt)
	}
	listed := decode[cancelledListBody](t, a.do(request{method: http.MethodGet,
		path: "/api/v1/admin/subscriptions?status=cancelled", cookie: sam}))
	if len(listed.Items) != 1 || listed.Items[0].ID != made.ID || listed.Items[0].Cancelled == nil ||
		listed.Items[0].Cancelled.EndsOn != ends || listed.Counts.Cancelled != 1 || listed.Counts.Active != 1 ||
		listed.Figures.Cancelled != 1 || listed.Figures.CancelledEnds == nil || *listed.Figures.CancelledEnds != ends {
		t.Fatalf("the Cancelled tab: %+v", listed)
	}

	kept := act(portal+"/keep", kestrel, nil)
	if kept.Cancelled != nil || kept.CancelEnds == nil || *kept.CancelEnds != ends || kept.Next == nil ||
		kept.Next.On != back || kept.Forgone != nil {
		t.Fatalf("kept: %+v, would end %v, next %+v", kept.Cancelled, kept.CancelEnds, kept.Next)
	}
	expect(t, a.do(request{method: http.MethodPost, path: portal + "/keep", cookie: kestrel}), http.StatusConflict,
		"conflict")

	// Cancelled again, staff keep it going as the customer asked them.
	act(portal+"/cancel", kestrel, map[string]any{})
	expect(t, a.do(request{method: http.MethodPost, path: admin + "/keep", cookie: sam,
		body: map[string]any{"how": " "}}), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPost, path: admin + "/keep", cookie: sam, raw: []byte("{")}),
		http.StatusUnprocessableEntity, "validation_failed")
	rec := a.do(request{method: http.MethodPost, path: admin + "/keep", cookie: sam, body: map[string]any{"how": "By phone"}})
	expect(t, rec, http.StatusOK, "")
	if goingOn := decode[cancellationPageBody](t, rec); goingOn.Cancelled != nil || goingOn.NextRunOn == nil ||
		*goingOn.NextRunOn != back || len(goingOn.Told) != 0 {
		t.Fatalf("kept going: %+v, next %v, told %d", goingOn.Cancelled, goingOn.NextRunOn, len(goingOn.Told))
	}

	expect(t, a.do(request{method: http.MethodPost, path: portal + "/change", cookie: kestrel,
		body: map[string]any{"what": "add", "more": "Two more seats", "from": back}}), http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodPost, path: portal + "/change", cookie: kestrel,
		body: map[string]any{"what": "end", "more": "All of it"}}), http.StatusUnprocessableEntity, "validation_failed")

	for _, path := range []string{portal + "/cancel", portal + "/change"} {
		expect(t, a.do(request{method: http.MethodPost, path: path, cookie: kestrel, raw: []byte("{")}),
			http.StatusUnprocessableEntity, "validation_failed")
	}
	// Harbor & Pine Dental's subscription is not Kestrel's to cancel.
	a.harborCustomer()
	theirs := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("harbor-pine-dental", firstOfMonths(1))}))
	view := a.view(sam, "kestrel-law")
	for _, action := range []string{"cancel", "keep", "change"} {
		body := map[string]any{}
		if action == "change" {
			body = map[string]any{"what": "remove", "more": "A seat fewer"}
		}
		expect(t, a.do(request{method: http.MethodPost, cookie: kestrel, body: body,
			path: fmt.Sprintf("/api/v1/portal/subscriptions/%d/%s", theirs.ID, action)}), http.StatusNotFound, "")
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/subscriptions/x/" + action,
			cookie: kestrel, body: map[string]any{}}), http.StatusBadRequest, "bad_request")
		expect(t, a.do(request{method: http.MethodPost, path: portal + "/" + action, cookie: view,
			body: map[string]any{}}), http.StatusForbidden, "viewing_only")
		expect(t, a.do(request{method: http.MethodPost, path: portal + "/" + action, body: map[string]any{}}),
			http.StatusUnauthorized, "")
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions/x/keep", cookie: sam,
		body: map[string]any{"how": "By phone"}}), http.StatusBadRequest, "bad_request")
}

// A database that fails is a 500 that says nothing of why, finding who was
// told of a cancellation for its page.
func TestACancellationsPageWhenTheDatabaseFails(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	today := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/subscriptions",
		cookie: sam})).Today
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", today)}))
	expect(t, a.do(request{method: http.MethodPost, path: devRuns, cookie: sam}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/portal/subscriptions/%d/cancel", made.ID),
		cookie: kestrel, body: map[string]any{}}), http.StatusOK, "")
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "emails"})
	failed(t, a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID),
		cookie: sam}))
}
