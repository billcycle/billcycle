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

// approvedBody is a quote's page as the API sends it once approved: the
// approval, and what it started.
type approvedBody struct {
	Status   string `json:"status"`
	Decision *struct {
		Answer     string `json:"answer"`
		Version    int    `json:"version"`
		By         string `json:"by"`
		Through    string `json:"through"`
		GivenAs    string `json:"given_as"`
		GivenOn    string `json:"given_on"`
		RecordedBy string `json:"recorded_by"`
	} `json:"decision"`
	Started *struct {
		Made     bool `json:"made"`
		Invoices []struct {
			ID      uint64 `json:"id"`
			Number  string `json:"number"`
			Part    string `json:"part"`
			Status  string `json:"status"`
			Total   int64  `json:"total"`
			Balance int64  `json:"balance"`
			DueOn   string `json:"due_on"`
			// Scheduled is whether a send waits for a draft.
			Scheduled bool `json:"scheduled"`
		} `json:"invoices"`
		Invites []struct {
			Kind   string `json:"kind"`
			To     string `json:"to"`
			Email  string `json:"email"`
			By     string `json:"by"`
			Active bool   `json:"active"`
		} `json:"invites"`
		Waiting *struct {
			On     string `json:"on"`
			Amount int64  `json:"amount"`
			With   int64  `json:"with"`
		} `json:"waiting"`
		BilledFrom struct {
			Monthly string `json:"monthly"`
			Once    string `json:"once"`
		} `json:"billed_from"`
		Moves []string `json:"moves"`
	} `json:"started"`
	Subscription *struct {
		ID       uint64 `json:"id"`
		Name     string `json:"name"`
		Status   string `json:"status"`
		Monthly  int64  `json:"monthly"`
		StartsOn string `json:"starts_on"`
	} `json:"subscription"`
}

// Approve for them records a yes given by phone, by email, in person or on
// paper, for those who send invoices, as approving one does: here the
// deposit, sent at once, and a subscription of its own from the next 1st.
// Staff, who send quotes but not invoices, may not; a yes said wrongly is
// refused, and so is a second.
func TestApprovingAQuoteThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := a.quoteToday(sam)
	body := planBody("kestrel-law", today)
	body["one_time_as"], body["deposit_percent"] = "deposit", 25
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	number := decode[quoteBody](t, rec).Number
	path := "/api/v1/admin/quotes/" + number
	expect(t, a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: map[string]any{
		"to": []string{"billing@kestrel.example"}, "subject": "Your quote", "message": "Hi Maya,\n\nHere it is.",
	}}), http.StatusOK, "")

	yes := map[string]any{"by": "Maya Brooks", "how": "email", "on": today, "version": 1}
	a.member("pat", "Pat Lee", models.RoleStaff, patPassword)
	pat := a.signIn("pat", patPassword, "")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/approve", cookie: pat, body: yes}),
		http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/approve", cookie: sam, raw: []byte("{")}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/approve", cookie: sam,
		body: map[string]any{"by": "", "how": "email", "on": today, "version": 1}}),
		http.StatusUnprocessableEntity, "validation_failed")

	rec = a.do(request{method: http.MethodPost, path: path + "/approve", cookie: sam, body: yes})
	expect(t, rec, http.StatusOK, "")
	got := decode[approvedBody](t, rec)
	if d := got.Decision; got.Status != "approved" || d == nil || d.Answer != "approved" || d.Version != 1 ||
		d.By != "Maya Brooks" || d.Through != "staff" || d.GivenAs != "email" || d.GivenOn != today ||
		d.RecordedBy != "Sam Ortiz" {
		t.Errorf("approved %s, %+v", got.Status, got.Decision)
	}
	day, _ := time.Parse(time.DateOnly, today)
	first := time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	if s := got.Subscription; s == nil || s.Name != "Hosting" || s.Status != "scheduled" || s.Monthly != 15000 ||
		s.StartsOn != first {
		t.Errorf("subscription %+v, want Hosting from %s", got.Subscription, first)
	}
	st := got.Started
	if st == nil || !st.Made || len(st.Invoices) != 1 || len(st.Invites) != 0 {
		t.Fatalf("started %+v, want the deposit and the subscription it made", st)
	}
	if i := st.Invoices[0]; i.Number == "" || i.Part != "deposit" || i.Status != "due" || i.Total != 56853 ||
		i.Balance != 56853 || i.DueOn != today {
		t.Errorf("deposit %+v, want 568.53 sent at once, due today", i)
	}
	expect(t, a.do(request{method: http.MethodPost, path: path + "/approve", cookie: sam, body: yes}),
		http.StatusConflict, "conflict")

	// Its page says so too, and a sign-in link sent the contact since is
	// among what it started.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers/kestrel-law/sign-in-links",
		cookie: sam}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[approvedBody](t, rec); got.Decision == nil || got.Started == nil ||
		len(got.Started.Invites) != 1 || got.Started.Invites[0].Kind != "link_sent" ||
		got.Started.Invites[0].By != "Sam Ortiz" || got.Started.Invites[0].To == "" ||
		got.Started.Invites[0].Active {
		t.Errorf("page %+v", got.Started)
	}
	// Once the contact has signed in, the link has done its work, which
	// the page says of it.
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Model(&models.Membership{}).Where("customer_id = ? AND role = ?", kestrel.ID, models.MemberOwner).
		Update("visited_at", time.Now().UTC()).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[approvedBody](t, rec); got.Started == nil || len(got.Started.Invites) != 1 ||
		!got.Started.Invites[0].Active {
		t.Errorf("once the contact signed in, page %+v", got.Started)
	}

	// The subscription it made names the approval on its page; one made
	// otherwise names none.
	type madeBody struct {
		Made *struct{ Number, By, On string } `json:"made"`
	}
	page := fmt.Sprintf("/api/v1/admin/subscriptions/%d", got.Subscription.ID)
	rec = a.do(request{method: http.MethodGet, path: page, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if m := decode[madeBody](t, rec).Made; m == nil || m.Number != number || m.By != "Maya Brooks" || m.On != today {
		t.Errorf("made by %+v, want %s approved by Maya Brooks on %s", m, number, today)
	}
	other := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", firstOfMonths(2))}))
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", other.ID),
		cookie: sam})
	if m := decode[madeBody](t, rec).Made; m != nil {
		t.Errorf("made by %+v, want none", m)
	}
	t.Run("when the database fails", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Row, Table: "quotes"})
		failed(t, a.do(request{method: http.MethodGet, path: page, cookie: sam}))
	})
}

// A quote billing what it bills once with the subscription it starts
// invoices nothing as it is approved: its page says what waits for the
// subscription's first run, and on what day, with what that run bills
// every month, and the days each part is billed from.
func TestApprovingAQuoteBilledWithItsSubscriptionThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := a.quoteToday(sam)
	body := planBody("kestrel-law", today)
	body["one_time_as"] = "subscription"
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	number := decode[quoteBody](t, rec).Number
	path := "/api/v1/admin/quotes/" + number
	expect(t, a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: map[string]any{
		"to": []string{"billing@kestrel.example"}, "subject": "Your quote", "message": "Hi Maya,\n\nHere it is.",
	}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodPost, path: path + "/approve", cookie: sam,
		body: map[string]any{"by": "Maya Brooks", "how": "email", "on": today, "version": 1}})
	expect(t, rec, http.StatusOK, "")
	day, _ := time.Parse(time.DateOnly, today)
	first := time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	st := decode[approvedBody](t, rec).Started
	if st == nil || !st.Made || len(st.Invoices) != 0 || st.Waiting == nil || st.Waiting.On != first ||
		st.Waiting.Amount != 219600 || st.Waiting.With != 15000 || st.BilledFrom.Monthly != first ||
		st.BilledFrom.Once != first {
		t.Fatalf("started %+v, want 2,196.00 waiting for the first run, on %s", st, first)
	}

	// The customer's portal names the quote that made the subscription, and
	// tells the lines its first invoice bills once from those every month.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/subscriptions", cookie: a.kestrelSignedIn()})
	expect(t, rec, http.StatusOK, "")
	subs := decode[struct {
		Subscriptions []portalSubscriptionBody `json:"subscriptions"`
	}](t, rec).Subscriptions
	if len(subs) != 1 || subs[0].Quote == nil || subs[0].Quote.Number != number ||
		subs[0].Quote.Title != body["title"] || subs[0].Quote.ApprovedBy != "Maya Brooks" ||
		subs[0].Quote.ApprovedOn != today || subs[0].Next == nil {
		t.Fatalf("the portal's subscriptions %+v", subs)
	}
	once, monthly := int64(0), int64(0)
	for _, l := range subs[0].Next.Lines {
		if l.Once {
			once += l.Amount
		} else {
			monthly += l.Amount
		}
	}
	if once != 219600 || monthly != 15000 {
		t.Errorf("the first invoice bills %d once and %d every month, want 219600 and 15000", once, monthly)
	}
}

// Move the start, for those who approve quotes, moves what an approved
// quote started to a later run of its subscription, one of those its page
// offers, and answers with the page as it stands then. A day it does not
// run on is refused, naming the field, and so is a quote not approved.
// Staff, who send quotes but not invoices, may not move it.
func TestMovingAQuotesStartThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := a.quoteToday(sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam,
		body: planBody("kestrel-law", today)})
	expect(t, rec, http.StatusCreated, "")
	number := decode[quoteBody](t, rec).Number
	path := "/api/v1/admin/quotes/" + number
	day, _ := time.Parse(time.DateOnly, today)
	first := time.Date(day.Year(), day.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	third := time.Date(day.Year(), day.Month()+3, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	later := map[string]any{"on": third}
	expect(t, a.do(request{method: http.MethodPost, path: path + "/start", cookie: sam, body: later}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: map[string]any{
		"to": []string{"billing@kestrel.example"}, "subject": "Your quote", "message": "Hi Maya,\n\nHere it is.",
	}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodPost, path: path + "/approve", cookie: sam,
		body: map[string]any{"by": "Maya Brooks", "how": "email", "on": today, "version": 1}})
	expect(t, rec, http.StatusOK, "")
	if st := decode[approvedBody](t, rec).Started; st == nil || len(st.Moves) != 11 || st.Moves[1] != third {
		t.Fatalf("started %+v, want the eleven runs after %s to move to", st, first)
	}

	a.member("pat", "Pat Lee", models.RoleStaff, patPassword)
	pat := a.signIn("pat", patPassword, "")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/start", cookie: pat, body: later}),
		http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/start", cookie: sam, raw: []byte("{")}),
		http.StatusUnprocessableEntity, "validation_failed")
	rec = a.do(request{method: http.MethodPost, path: path + "/start", cookie: sam,
		body: map[string]any{"on": first[:8] + "15"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if f := decode[errorBody](t, rec).Details["field"]; f != "on" {
		t.Errorf("field %v, want on", f)
	}

	rec = a.do(request{method: http.MethodPost, path: path + "/start", cookie: sam, body: later})
	expect(t, rec, http.StatusOK, "")
	got := decode[approvedBody](t, rec)
	if got.Subscription == nil || got.Subscription.StartsOn != third || got.Started == nil ||
		got.Started.BilledFrom.Monthly != third || len(got.Started.Moves) != 11 || got.Started.Moves[0] <= third {
		t.Fatalf("page %+v, %+v, want it starting %s", got.Subscription, got.Started, third)
	}
}

// Invoice the rest, for those who write invoices, drafts the rest of what an
// approved quote bills once, less its deposit: the draft says what it takes
// off, by the deposit invoice's number, and is among what the quote
// started. It is refused before the quote is approved, and once drafted;
// who only views may not.
func TestInvoicingTheRestThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := a.quoteToday(sam)
	body := planBody("kestrel-law", today)
	body["one_time_as"], body["deposit_percent"] = "deposit", 25
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	number := decode[quoteBody](t, rec).Number
	path := "/api/v1/admin/quotes/" + number
	expect(t, a.do(request{method: http.MethodPost, path: path + "/rest", cookie: sam}), http.StatusConflict,
		"conflict")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: map[string]any{
		"to": []string{"billing@kestrel.example"}, "subject": "Your quote", "message": "Hi Maya,\n\nHere it is.",
	}}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/approve", cookie: sam,
		body: map[string]any{"by": "Maya Brooks", "how": "email", "on": today, "version": 1}}), http.StatusOK, "")

	a.member("vic", "Vic Moss", models.RoleViewer, patPassword)
	vic := a.signIn("vic", patPassword, "")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/rest", cookie: vic}), http.StatusForbidden,
		"forbidden")
	rec = a.do(request{method: http.MethodPost, path: path + "/rest", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	st := decode[approvedBody](t, rec).Started
	if st == nil || len(st.Invoices) != 2 || st.Invoices[0].Part != "deposit" || st.Invoices[0].Number == "" ||
		st.Invoices[1].Part != "one_time" || st.Invoices[1].Status != "draft" || st.Invoices[1].Scheduled {
		t.Fatalf("started %+v, want the deposit sent and the rest drafted", st)
	}
	deposit, rest := st.Invoices[0], st.Invoices[1]
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", rest.ID),
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got := decode[struct {
		Subtotal int64 `json:"subtotal"`
		TaxTotal int64 `json:"tax_total"`
		Total    int64 `json:"total"`
		Deposit  *struct {
			Amount int64  `json:"amount"`
			Number string `json:"number"`
		} `json:"deposit"`
	}](t, rec)
	if got.Deposit == nil || got.Deposit.Amount != deposit.Total || got.Deposit.Number != deposit.Number ||
		got.Total != got.Subtotal+got.TaxTotal-deposit.Total || got.Total != rest.Total {
		t.Fatalf("draft %+v, want it less the deposit %s", got, deposit.Number)
	}
	expect(t, a.do(request{method: http.MethodPost, path: path + "/rest", cookie: sam}), http.StatusConflict,
		"conflict")
}
