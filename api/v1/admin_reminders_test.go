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

// Billing sends reminders, as they send invoices; a Viewer and Staff do not,
// and nobody signed out reaches it.
func TestWhoSendsAReminder(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	page := "/api/v1/admin/invoices/" + sentDraft(t, a, sam).Number + "/reminders"
	tests := []struct {
		name   string
		cookie *http.Cookie
		status int
	}{
		{"a Viewer", a.signIn("kpark", kimPassword, computerUA), http.StatusForbidden},
		{"Staff", a.signIn("lchen", leePassword, computerUA), http.StatusForbidden},
		{"Billing", a.signIn("pjones", patPassword, computerUA), http.StatusOK},
		{"nobody", nil, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: page, cookie: tt.cookie}), tt.status, "")
		})
	}
}

// A database that fails is a 500 that says nothing of why, and no reminder
// goes.
func TestRemindingWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	page := "/api/v1/admin/invoices/" + sentDraft(t, a, sam).Number + "/reminders"
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, a.db, trail)
		rec := a.do(request{method: http.MethodPost, path: page, cookie: sam})
		expect(t, rec, http.StatusInternalServerError, "internal_error")
		if strings.Contains(rec.Body.String(), "injected") {
			t.Errorf("the 500 says why: %s", rec.Body)
		}
	})
	if q := a.remindersQueued(); len(q) != 0 {
		t.Fatalf("queued %q, want nothing", q)
	}
}
