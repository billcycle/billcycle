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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// remindersQueued are the templates of the reminders in the outbox, the first
// first.
func (a *api) remindersQueued() []string {
	a.t.Helper()
	var out []string
	if err := a.db.Model(&models.Email{}).Where("template IN ?", []string{"reminder", "overdue"}).Order("id").
		Pluck("template", &out).Error; err != nil {
		a.t.Fatal(err)
	}
	return out
}

// A reminder sent from an invoice's page is the email that fits the day,
// before its due date and after it, and the page comes back with it first
// in its history, saying who sent it and which step it was. A void invoice
// is refused one, and an invoice nobody has is not found.
func TestRemindingThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	page := "/api/v1/admin/invoices/" + sent.Number
	due := func(days int) {
		t.Helper()
		if err := a.db.Model(&models.Invoice{}).Where("id = ?", sent.ID).
			Update("due_on", time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly)).Error; err != nil {
			t.Fatal(err)
		}
	}

	due(0)
	rec := a.do(request{method: http.MethodPost, path: page + "/reminders", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got := decode[sentBody](t, rec)
	if got.Number != sent.Number || got.Status != "due" ||
		!slices.Equal(historyOf(got), []string{"invoices.reminded", "invoices.sent", "invoices.draft_made"}) {
		t.Fatalf("reminded: %s", rec.Body)
	}
	if h := got.History[0]; h.ActorKind != "staff" || h.ActorName != "Sam Ortiz" || h.Details["step"] != "before" ||
		h.Details["days"] != float64(0) || h.Details["number"] != sent.Number {
		t.Errorf("the reminder's entry: %+v", h)
	}

	due(-3)
	rec = a.do(request{method: http.MethodPost, path: page + "/reminders", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got = decode[sentBody](t, rec)
	if h := got.History[0]; got.Status != "overdue" || h.Details["step"] != "after" || h.Details["days"] != float64(3) {
		t.Fatalf("reminded once late: %s", rec.Body)
	}
	if q := a.remindersQueued(); !slices.Equal(q, []string{"reminder", "overdue"}) {
		t.Fatalf("queued %q", q)
	}

	expect(t, a.do(request{method: http.MethodPut, path: page + "/void", cookie: sam,
		body: map[string]any{"reason": "Billed twice.", "confirm": sent.Number}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodPost, path: page + "/reminders", cookie: sam})
	expect(t, rec, http.StatusConflict, "conflict")
	if e := decode[errorBody](t, rec); e.Error != sent.Number+" is void, so it is sent no reminder." {
		t.Errorf("refused: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices/INV-1999-0042/reminders", cookie: sam}),
		http.StatusNotFound, "not_found")
	if q := a.remindersQueued(); len(q) != 2 {
		t.Fatalf("queued %q after the refusals, want nothing more", q)
	}
}

// remindedBody is what reminding several at once came to.
type remindedBody struct {
	Sent    int `json:"sent"`
	LeftOut int `json:"left_out"`
	Today   int `json:"today"`
	NotOpen int `json:"not_open"`
}

// Invoices chosen on the list are each sent a reminder, passing over those
// reminded today and those not open, which the answer counts; choosing none,
// or sending what is not a choice, is refused before anything goes.
func TestRemindingChosenThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	draft := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	chosen := "/api/v1/admin/invoices/reminders"

	rec := a.do(request{method: http.MethodPost, path: chosen, cookie: sam,
		body: map[string]any{"ids": []uint64{sent.ID, draft.ID}}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[remindedBody](t, rec); got != (remindedBody{Sent: 1, NotOpen: 1}) {
		t.Fatalf("reminded: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: chosen, cookie: sam, body: map[string]any{"ids": []uint64{sent.ID}}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[remindedBody](t, rec); got != (remindedBody{Today: 1}) {
		t.Fatalf("reminded again: %s", rec.Body)
	}
	if q := a.remindersQueued(); len(q) != 1 {
		t.Fatalf("queued %q, want the one", q)
	}

	for _, tt := range []struct {
		name  string
		body  any
		field string
	}{
		{"none chosen", map[string]any{"ids": []uint64{}}, "ids"},
		{"nothing said", map[string]any{}, "ids"},
		{"not a choice", map[string]any{"ids": "all"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPost, path: chosen, cookie: sam, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if got, _ := decode[errorBody](t, rec).Details["field"].(string); got != tt.field {
				t.Errorf("field %q, want %q", got, tt.field)
			}
		})
	}
	if q := a.remindersQueued(); len(q) != 1 {
		t.Fatalf("queued %q after the refusals, want nothing more", q)
	}
}

// What is overdue says how many invoices are, what they come to in each
// currency and the days after the due date reminders go; and Remind all now
// sends each a reminder, passing over those reminded today.
func TestRemindingEveryOverdueThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	sentDraft(t, a, sam)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", sent.ID).
		Update("due_on", time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly)).Error; err != nil {
		t.Fatal(err)
	}

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/overdue", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"count":1,"totals":[{"currency":"USD","total":227412}],"remind_after":[3,7,14]}` {
		t.Fatalf("overdue: %s", got)
	}

	all := "/api/v1/admin/invoices/overdue/reminders"
	rec = a.do(request{method: http.MethodPost, path: all, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[remindedBody](t, rec); got != (remindedBody{Sent: 1}) {
		t.Fatalf("reminded: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: all, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[remindedBody](t, rec); got != (remindedBody{Today: 1}) {
		t.Fatalf("reminded again: %s", rec.Body)
	}
	if q := a.remindersQueued(); !slices.Equal(q, []string{"overdue"}) {
		t.Fatalf("queued %q", q)
	}
}

// Billing sends reminders, as they send invoices; a Viewer and Staff do not,
// and nobody signed out reaches it.
func TestWhoSendsAReminder(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	sent := sentDraft(t, a, sam)
	page := "/api/v1/admin/invoices/" + sent.Number + "/reminders"
	chosen := map[string]any{"ids": []uint64{sent.ID}}
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	tests := []struct {
		name   string
		cookie *http.Cookie
		body   any
		path   string
		status int
	}{
		{"a Viewer reminds one", kim, nil, page, http.StatusForbidden},
		{"a Viewer reminds those chosen", kim, chosen, "/api/v1/admin/invoices/reminders", http.StatusForbidden},
		{"Staff remind one", lee, nil, page, http.StatusForbidden},
		{"Staff remind those chosen", lee, chosen, "/api/v1/admin/invoices/reminders", http.StatusForbidden},
		{"Billing remind one", pat, nil, page, http.StatusOK},
		{"Billing remind those chosen", pat, chosen, "/api/v1/admin/invoices/reminders", http.StatusOK},
		{"nobody reminds one", nil, nil, page, http.StatusUnauthorized},
		{"nobody reminds those chosen", nil, chosen, "/api/v1/admin/invoices/reminders", http.StatusUnauthorized},
		{"a Viewer reminds every one overdue", kim, nil, "/api/v1/admin/invoices/overdue/reminders", http.StatusForbidden},
		{"Staff remind every one overdue", lee, nil, "/api/v1/admin/invoices/overdue/reminders", http.StatusForbidden},
		{"Billing remind every one overdue", pat, nil, "/api/v1/admin/invoices/overdue/reminders", http.StatusOK},
		{"nobody reminds every one overdue", nil, nil, "/api/v1/admin/invoices/overdue/reminders", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: tt.path, cookie: tt.cookie, body: tt.body}), tt.status, "")
		})
	}
}

// A database that fails is a 500 that says nothing of why, and no reminder
// goes.
func TestRemindingWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"one", trail, request{method: http.MethodPost, path: "/api/v1/admin/invoices/" + sent.Number + "/reminders",
			cookie: sam}},
		{"those chosen", trail, request{method: http.MethodPost, path: "/api/v1/admin/invoices/reminders", cookie: sam,
			body: map[string]any{"ids": []uint64{sent.ID}}}},
		{"every one overdue", testsupport.Fault{Op: testsupport.Query, Table: "invoices"},
			request{method: http.MethodPost, path: "/api/v1/admin/invoices/overdue/reminders", cookie: sam}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				rec := a.do(tt.req)
				expect(t, rec, http.StatusInternalServerError, "internal_error")
				if strings.Contains(rec.Body.String(), "injected") {
					t.Errorf("the 500 says why: %s", rec.Body)
				}
			})
			if q := a.remindersQueued(); len(q) != 0 {
				t.Fatalf("queued %q, want nothing", q)
			}
		})
	}
}
