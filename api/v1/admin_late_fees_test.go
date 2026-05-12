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

	"github.com/billcycle/billcycle/models"
)

// Billing changes when reminders go and the late fee, which the server goes
// by at once. What cannot be saved is refused, naming the setting and saying
// why; a Viewer may read these settings and not change them.
func TestChangingLateFees(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("pnguyen", "Pat Nguyen", models.RoleBilling, patPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	pat := a.signIn("pnguyen", patPassword, computerUA)
	path := "/api/v1/admin/settings/late-fees"

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: a.signIn("kpark", kimPassword, computerUA)})
	expect(t, rec, http.StatusOK, "")
	view := decode[settingsBody](t, rec)
	if days := view.setting(t, "late_fees", "remind_before_days"); days.Kind != "integer" || days.Value != float64(3) ||
		!slices.Equal(days.Choices, []string{"1", "3", "7"}) {
		t.Fatalf("remind_before_days: %+v", days)
	}
	if after := view.setting(t, "late_fees", "remind_after"); after.Kind != "text" || after.Value != "3,7,14" || after.Default != "3,7,14" {
		t.Fatalf("remind_after: %+v", after)
	}
	for name, want := range map[string]struct {
		kind  string
		value any
	}{
		"skip_autopay": {"boolean", true}, "skip_clearing": {"boolean", true}, "add_fees": {"boolean", false},
		"fee_percent": {"number", 1.5}, "fee_least": {"integer", float64(2500)}, "fee_after": {"integer", float64(14)},
		"fee_every": {"integer", float64(30)}, "fee_most": {"integer", float64(3)}, "tell_customer": {"boolean", true},
	} {
		if got := view.setting(t, "late_fees", name); got.Kind != want.kind || got.Value != want.value || got.Default != want.value {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if taxed := view.setting(t, "taxes", "tax_late_fees"); taxed.Kind != "boolean" || taxed.Value != false {
		t.Errorf("tax_late_fees: %+v", taxed)
	}

	rec = a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: map[string]any{
		"remind_before_days": 7, "remind_after": "5, 10, ",
	}})
	expect(t, rec, http.StatusOK, "")
	saved := decode[struct {
		Changed  []string     `json:"changed"`
		Settings settingsBody `json:"settings"`
	}](t, rec)
	if got := strings.Join(saved.Changed, ","); got != "remind_before_days,remind_after" {
		t.Fatalf("changed %s", got)
	}
	if after := saved.Settings.setting(t, "late_fees", "remind_after"); after.Value != "5,10" || after.Changed == nil ||
		after.Changed.By != "Pat Nguyen" {
		t.Fatalf("remind_after: %+v", after)
	}
	if v := a.settings.Current().LateFees; !v.RemindBefore || v.RemindBeforeDays != 7 || !slices.Equal(v.After(), []int{5, 10}) {
		t.Fatalf("the server goes by %+v", v)
	}

	tests := []struct {
		name    string
		body    map[string]any
		setting string
		says    string
	}{
		{"two days before", map[string]any{"remind_before_days": 2}, "remind_before_days",
			"The days before the due date must be one of: 1, 3, 7."},
		{"falling days after", map[string]any{"remind_after": "14,7"}, "remind_after",
			"The days after the due date must rise, each later than the one before."},
		{"a switch that is not one", map[string]any{"remind_before": "sometimes"}, "remind_before", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: tt.body})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			refused := decode[errorBody](t, rec)
			if refused.Details["setting"] != tt.setting || (tt.says != "" && refused.Error != tt.says) {
				t.Fatalf("refused %s", rec.Body)
			}
		})
	}

	// None after the due date is saved, and none before.
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: map[string]any{
		"remind_before": false, "remind_after": "",
	}})
	expect(t, rec, http.StatusOK, "")
	if v := a.settings.Current().LateFees; v.RemindBefore || len(v.After()) != 0 {
		t.Fatalf("the server goes by %+v", v)
	}

	// The late fee is turned on, with a rule of its own.
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: map[string]any{
		"add_fees": true, "fee_percent": 2, "fee_least": 1500, "fee_after": 10, "fee_every": 14, "fee_most": 5,
		"tell_customer": false,
	}})
	expect(t, rec, http.StatusOK, "")
	if v := a.settings.Current().LateFees; !v.AddFees || v.FeePercent != 2 || v.FeeLeast != 1500 || v.FeeAfter != 10 ||
		v.FeeEvery != 14 || v.FeeMost != 5 || v.TellCustomer {
		t.Fatalf("the server goes by %+v", v)
	}
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: pat, body: map[string]any{"fee_most": 13}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if refused := decode[errorBody](t, rec); refused.Details["setting"] != "fee_most" ||
		refused.Error != "The most late fees on one invoice must be a whole number from 1 to 12." {
		t.Fatalf("refused %s", rec.Body)
	}

	// A Viewer may not change them.
	expect(t, a.do(request{method: http.MethodPatch, path: path, cookie: a.signIn("kpark", kimPassword, computerUA),
		body: map[string]any{"remind_before": true}}), http.StatusForbidden, "forbidden")
}
