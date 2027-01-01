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
)

// scheduleBody is the send window as it schedules a draft to go at at, a day
// and time where the business is, its email written for number.
func scheduleBody(at, number string, to ...string) map[string]any {
	b := sendBody(to...)
	b["at"], b["number"] = at, number
	return b
}

// scheduleOfBody is a scheduled send, as a draft and the list are sent it.
type scheduleOfBody struct {
	SendAt      time.Time  `json:"send_at"`
	Local       string     `json:"local"`
	ScheduledBy string     `json:"scheduled_by"`
	To          []string   `json:"to"`
	FailedAt    *time.Time `json:"failed_at"`
	Problem     string     `json:"problem"`
}

// scheduledBody is a draft with its scheduled send.
type scheduledBody struct {
	draftBody
	Schedule *scheduleOfBody `json:"schedule"`
}

// comingUpBody is Emails' Coming up.
type comingUpBody struct {
	Items []struct {
		Kind     string    `json:"kind"`
		SendAt   time.Time `json:"send_at"`
		Local    string    `json:"local"`
		Emails   int       `json:"emails"`
		DraftID  uint64    `json:"draft_id"`
		Customer namedBody `json:"customer"`
		Title    string    `json:"title"`
		Total    int64     `json:"total"`
		Currency string    `json:"currency"`
	} `json:"items"`
}

// A draft is scheduled to be sent through the API, and says so when it is
// read, listed and on Coming up; while it waits it is not saved over or
// deleted, and it can be scheduled again; its send is cancelled, which
// leaves a draft like any other. Each step is on the Activity page.
func TestSchedulingThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := time.Now().UTC().Format(time.DateOnly)
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	number := fmt.Sprintf("INV-%s-0001", today[:4])
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	draft := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)

	rec := a.do(request{method: http.MethodPost, path: draft + "/schedule", cookie: sam,
		body: scheduleBody(tomorrow+"T08:00", number, "billing@kestrel.example", "ap@kestrel.example")})
	expect(t, rec, http.StatusOK, "")
	got := decode[scheduledBody](t, rec)
	want, err := time.Parse("2006-01-02T15:04", tomorrow+"T08:00")
	if err != nil {
		t.Fatal(err)
	}
	if s := got.Schedule; got.ID != d.ID || got.Status != "draft" || s == nil || !s.SendAt.Equal(want) ||
		s.Local != tomorrow+"T08:00" || s.ScheduledBy != "Sam Ortiz" ||
		!slices.Equal(s.To, []string{"billing@kestrel.example", "ap@kestrel.example"}) || s.FailedAt != nil || s.Problem != "" {
		t.Fatalf("scheduled: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: draft, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if read := decode[scheduledBody](t, rec); read.Schedule == nil || read.Schedule.Local != tomorrow+"T08:00" {
		t.Fatalf("read: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: draft + "/email", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if e := decode[offeredBody](t, rec); e.Subject != "Your invoice" || e.Number != number ||
		!slices.Equal(e.To, []string{"billing@kestrel.example", "ap@kestrel.example"}) {
		t.Fatalf("the email it goes with: %s", rec.Body)
	}
	listed := decode[struct {
		Items []struct {
			ID       uint64          `json:"id"`
			Schedule *scheduleOfBody `json:"schedule"`
		} `json:"items"`
	}](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices?status=draft", cookie: sam}))
	if len(listed.Items) != 1 || listed.Items[0].Schedule == nil || listed.Items[0].Schedule.Local != tomorrow+"T08:00" {
		t.Fatalf("listed: %+v", listed)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	up := decode[comingUpBody](t, rec)
	if len(up.Items) != 1 || up.Items[0].Kind != "invoice" || up.Items[0].DraftID != d.ID || up.Items[0].Emails != 2 ||
		up.Items[0].Local != tomorrow+"T08:00" || up.Items[0].Customer != (namedBody{"kestrel-law", "Kestrel Law"}) ||
		up.Items[0].Title != "Website redesign" || up.Items[0].Total != 227412 || up.Items[0].Currency != "USD" ||
		!up.Items[0].SendAt.Equal(want) {
		t.Fatalf("coming up: %s", rec.Body)
	}

	// Waiting, it is kept as it is.
	expect(t, a.do(request{method: http.MethodPut, path: draft, cookie: sam, body: redesignBody("kestrel-law")}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodDelete, path: draft, cookie: sam}), http.StatusConflict, "conflict")

	// Scheduled again, it goes once, as scheduled last.
	rec = a.do(request{method: http.MethodPost, path: draft + "/schedule", cookie: sam,
		body: scheduleBody(tomorrow+"T09:30", number, "billing@kestrel.example")})
	expect(t, rec, http.StatusOK, "")
	if s := decode[scheduledBody](t, rec).Schedule; s == nil || s.Local != tomorrow+"T09:30" || len(s.To) != 1 {
		t.Fatalf("scheduled again: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodDelete, path: draft + "/schedule", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if back := decode[scheduledBody](t, rec); back.ID != d.ID || back.Schedule != nil {
		t.Fatalf("cancelled: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPut, path: draft, cookie: sam, body: redesignBody("kestrel-law")}),
		http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if up := decode[comingUpBody](t, rec); up.Items == nil || len(up.Items) != 0 {
		t.Fatalf("coming up once cancelled: %s", rec.Body)
	}

	activity := decode[activityBody](t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=invoices",
		cookie: sam}))
	var actions []string
	for _, e := range activity.Items {
		actions = append(actions, e.Action)
	}
	if want := []string{"invoices.unscheduled", "invoices.scheduled", "invoices.scheduled", "invoices.draft_made"}; !slices.Equal(actions, want) {
		t.Errorf("Activity: %q, want %q", actions, want)
	}
}

// Billing schedules a draft and cancels its send, and Staff and Viewers do
// neither; everybody who reads emails reads what is coming up; nobody
// signed out reaches any of it.
func TestWhoReachesScheduling(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	draft := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	body := scheduleBody(time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)+"T08:00", "", "a@kestrel.example")

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer schedules one", kim, request{method: http.MethodPost, path: draft + "/schedule", body: body},
			http.StatusForbidden},
		{"Staff schedule one", lee, request{method: http.MethodPost, path: draft + "/schedule", body: body},
			http.StatusForbidden},
		{"Billing schedules one", pat, request{method: http.MethodPost, path: draft + "/schedule", body: body}, http.StatusOK},
		{"a Viewer cancels its send", kim, request{method: http.MethodDelete, path: draft + "/schedule"}, http.StatusForbidden},
		{"Staff cancel its send", lee, request{method: http.MethodDelete, path: draft + "/schedule"}, http.StatusForbidden},
		{"Billing cancels its send", pat, request{method: http.MethodDelete, path: draft + "/schedule"}, http.StatusOK},
		{"a Viewer reads what is coming up", kim, request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up"},
			http.StatusOK},
		{"nobody schedules one", nil, request{method: http.MethodPost, path: draft + "/schedule", body: body},
			http.StatusUnauthorized},
		{"nobody reads what is coming up", nil, request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up"},
			http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
}

// What cannot be scheduled or cancelled is refused before anything is
// written: a body that is not the window, a time the service refuses, naming
// its field, a draft by an ID that is not a number, one nobody has, and a
// draft with no send to cancel.
func TestSchedulingRefusesWhatItCannotDo(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	draft := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly) + "T08:00"

	tests := []struct {
		name   string
		req    request
		status int
		code   string
		field  string
	}{
		{"a body that is not the window", request{method: http.MethodPost, path: draft + "/schedule", body: "later"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a time that has passed", request{method: http.MethodPost, path: draft + "/schedule",
			body: scheduleBody("2020-01-01T08:00", "", "a@kestrel.example")}, http.StatusUnprocessableEntity, "validation_failed", "at"},
		{"a draft by an ID that is not one", request{method: http.MethodPost, path: "/api/v1/admin/invoices/drafts/first/schedule",
			body: scheduleBody(tomorrow, "", "a@kestrel.example")}, http.StatusBadRequest, "bad_request", ""},
		{"a draft nobody has", request{method: http.MethodPost, path: "/api/v1/admin/invoices/drafts/99/schedule",
			body: scheduleBody(tomorrow, "", "a@kestrel.example")}, http.StatusNotFound, "not_found", ""},
		{"cancelling a draft by an ID that is not one", request{method: http.MethodDelete,
			path: "/api/v1/admin/invoices/drafts/first/schedule"}, http.StatusBadRequest, "bad_request", ""},
		{"cancelling a send there is not", request{method: http.MethodDelete, path: draft + "/schedule"},
			http.StatusConflict, "conflict", ""},
	}
	before := []int64{a.rows(&models.ScheduledSend{}), a.rows(&models.Activity{})}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			rec := a.do(tt.req)
			expect(t, rec, tt.status, tt.code)
			if tt.field != "" {
				if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
					t.Errorf("field %v, want %s", got, tt.field)
				}
			}
		})
	}
	if after := []int64{a.rows(&models.ScheduledSend{}), a.rows(&models.Activity{})}; !slices.Equal(after, before) {
		t.Errorf("rows %v, then %v: a refusal wrote something", before, after)
	}
}
