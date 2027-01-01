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
	"net/http/httptest"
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
// in its history, saying who sent it and which step it was, and where
// reminders go. A void invoice is refused one, as is one whose only person
// turned their reminders off, and an invoice nobody has is not found.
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
	if got.Number != sent.Number || got.Status != "due" || !slices.Equal(got.ReminderTo, got.SendTo) ||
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

	// Maya Brooks, the only one it goes to, turns her reminders off: it is
	// refused, saying why, and the page says reminders go nowhere.
	if err := a.db.Model(&models.Membership{}).Where("reminders_off = ?", false).
		Update("reminders_off", true).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodPost, path: page + "/reminders", cookie: sam})
	expect(t, rec, http.StatusConflict, "conflict")
	if e := decode[errorBody](t, rec); e.Error != "Everybody "+sent.Number+
		" goes to turned their reminders off, so it is sent no reminder." {
		t.Errorf("refused: %s", rec.Body)
	}
	if got := decode[sentBody](t, a.do(request{method: http.MethodGet, path: page, cookie: sam})); got.ReminderTo == nil ||
		len(got.ReminderTo) != 0 {
		t.Errorf("reminders go to %q, want an empty list", got.ReminderTo)
	}

	expect(t, a.do(request{method: http.MethodPut, path: page + "/void", cookie: sam,
		body: map[string]any{"reason": "Billed twice.", "confirm": sent.Number}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodPost, path: page + "/reminders", cookie: sam})
	expect(t, rec, http.StatusConflict, "conflict")
	if e := decode[errorBody](t, rec); e.Error != sent.Number+" is not waiting to be paid, so it is sent no reminder." {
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
	if got := rec.Body.String(); got != `{"count":1,"totals":[{"currency":"USD","total":227412}],"remind_after":[3,7,14],"fees_after":null}` {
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

	// With no reminders after the due date, it says so with an empty list,
	// never a null the page would have to look out for.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/late-fees", cookie: sam,
		body: map[string]any{"remind_after": ""}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/overdue", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != `{"count":1,"totals":[{"currency":"USD","total":227412}],"remind_after":[],"fees_after":null}` {
		t.Fatalf("overdue with no reminders after: %s", got)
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

// comingRowBody is a row of Coming up, with the fields of both kinds it can
// be: a day's reminders, or a scheduled invoice.
type comingRowBody struct {
	Kind     string     `json:"kind"`
	SendAt   time.Time  `json:"send_at"`
	Local    string     `json:"local"`
	Emails   int        `json:"emails"`
	Customer *namedBody `json:"customer"`
	DueOn    string     `json:"due_on"`
	Invoices int        `json:"invoices"`
	Number   string     `json:"number"`
	DraftID  uint64     `json:"draft_id"`
}

// Coming up lists the reminders the days ahead will send beside a scheduled
// invoice, the soonest first: a row for each day's step, naming the invoice
// it reminds when there is one, and counting them when there are several.
// Each row carries its own kind's fields and not the other's.
func TestRemindersComingThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/late-fees", cookie: sam,
		body: map[string]any{"remind_before": true, "remind_before_days": 3, "remind_after": "3,7,14"}}), http.StatusOK, "")
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	dueIn5 := func(id uint64) {
		t.Helper()
		if err := a.db.Model(&models.Invoice{}).Where("id = ?", id).Update("due_on", day(5)).Error; err != nil {
			t.Fatal(err)
		}
	}
	sent := sentDraft(t, a, sam)
	dueIn5(sent.ID)
	draft := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/schedule", draft.ID),
		cookie: sam, body: scheduleBody(day(1)+"T08:00", "", "billing@kestrel.example")}), http.StatusOK, "")

	coming := func() ([]comingRowBody, []map[string]any) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
				Items []comingRowBody `json:"items"`
			}](t, rec).Items, decode[struct {
				Items []map[string]any `json:"items"`
			}](t, rec).Items
	}
	line := func(r comingRowBody) string {
		who := "nobody"
		if r.Customer != nil {
			who = r.Customer.Slug
		}
		return fmt.Sprintf("%s %s for %s: due %s, %d invoices, number %q, draft %d, %d emails",
			r.Local, r.Kind, who, r.DueOn, r.Invoices, r.Number, r.DraftID, r.Emails)
	}
	rows, raw := coming()
	got := make([]string, 0, len(rows))
	for _, r := range rows {
		got = append(got, line(r))
	}
	want := []string{
		fmt.Sprintf(`%sT08:00 invoice for kestrel-law: due , 0 invoices, number "", draft %d, 1 emails`, day(1), draft.ID),
		fmt.Sprintf(`%sT07:00 reminder for kestrel-law: due %s, 1 invoices, number %q, draft 0, 1 emails`, day(2), day(5), sent.Number),
		fmt.Sprintf(`%sT07:00 overdue for kestrel-law: due %s, 1 invoices, number %q, draft 0, 1 emails`, day(8), day(5), sent.Number),
		fmt.Sprintf(`%sT07:00 overdue for kestrel-law: due %s, 1 invoices, number %q, draft 0, 1 emails`, day(12), day(5), sent.Number),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("coming up:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !rows[1].SendAt.Equal(time.Date(rows[1].SendAt.Year(), rows[1].SendAt.Month(), rows[1].SendAt.Day(), 7, 0, 0, 0, time.UTC)) {
		t.Errorf("the reminder goes at %v, want 7:00 where the business is (UTC)", rows[1].SendAt)
	}
	for _, k := range []string{"due_on", "invoices", "number"} {
		if _, ok := raw[0][k]; ok {
			t.Errorf("the scheduled invoice has %q", k)
		}
	}
	for _, k := range []string{"draft_id", "title", "total", "currency"} {
		if _, ok := raw[1][k]; ok {
			t.Errorf("the reminder has %q", k)
		}
	}

	// Two due on one day: each of its rows counts them, and names neither.
	dueIn5(sentDraft(t, a, sam).ID)
	rows, _ = coming()
	if r := rows[1]; len(rows) != 4 || r.Kind != "reminder" || r.Invoices != 2 || r.Customer != nil || r.Number != "" ||
		r.Emails != 2 || r.DueOn != day(5) {
		t.Fatalf("with two due on one day: %+v", rows)
	}
}

// comingMessageBody is an email Coming up opens, as it will be sent.
type comingMessageBody struct {
	Template    string    `json:"template"`
	Subject     string    `json:"subject"`
	FromAddress string    `json:"from_address"`
	ToName      string    `json:"to_name"`
	ToAddress   string    `json:"to_address"`
	Addresses   int       `json:"addresses"`
	SendAt      time.Time `json:"send_at"`
	Local       string    `json:"local"`
	Invoice     *struct {
		Number string `json:"number"`
		Status string `json:"status"`
	} `json:"invoice"`
	Draft *struct {
		ID     uint64 `json:"id"`
		Number string `json:"number"`
	} `json:"draft"`
	HTML string `json:"html"`
}

// A reminder Coming up lists opens as the email it will be, to the first
// address its invoice goes to, its button leading nowhere until its link is
// made when it goes: the reminder before the due date, and the overdue email
// after it. A day none of that invoice's goes is not found.
func TestAComingReminderThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/late-fees", cookie: sam,
		body: map[string]any{"remind_before": true, "remind_before_days": 3, "remind_after": "3,7,14"}}), http.StatusOK, "")
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	sent := sentDraft(t, a, sam)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", sent.ID).Update("due_on", day(5)).Error; err != nil {
		t.Fatal(err)
	}
	opened := func(on string) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodGet, cookie: sam,
			path: "/api/v1/admin/emails/coming-up/reminders/" + sent.Number + "/" + on})
	}

	rec := opened(day(2))
	expect(t, rec, http.StatusOK, "")
	got := decode[comingMessageBody](t, rec)
	if got.Template != "reminder" || got.Subject != "Payment reminder: due in 3 days" ||
		got.ToAddress != "billing@kestrel.example" || got.Addresses != 1 || got.Local != day(2)+"T07:00" ||
		got.Invoice == nil || got.Invoice.Number != sent.Number || got.Invoice.Status != "due" ||
		!strings.Contains(got.HTML, `href="#"`) || !strings.Contains(got.HTML, sent.Number) {
		t.Fatalf("the reminder coming: %s", rec.Body)
	}

	rec = opened(day(8))
	expect(t, rec, http.StatusOK, "")
	if got := decode[comingMessageBody](t, rec); got.Template != "overdue" ||
		!strings.HasPrefix(got.Subject, "Overdue: invoice was due ") || got.Local != day(8)+"T07:00" {
		t.Fatalf("the overdue email coming: %s", rec.Body)
	}

	rec = opened(day(3))
	expect(t, rec, http.StatusNotFound, "not_found")
	if e := decode[errorBody](t, rec); !strings.HasPrefix(e.Error, "No reminder of "+sent.Number+" goes out on ") {
		t.Errorf("refused: %s", rec.Body)
	}
}

// A scheduled invoice Coming up lists opens as the email its send would make
// now, to the first address it goes to: the subject it was scheduled with,
// naming the number the draft would be given now, which moves on when
// another invoice takes it, over what the invoice comes to, its button
// leading nowhere until its link is made when it goes. It is about the
// draft, not an invoice. A draft that is not scheduled is not found, and
// one named by anything but its ID is refused.
func TestAComingInvoiceThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	year := time.Now().UTC().Format("2006")
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	first, second := fmt.Sprintf("INV-%s-0001", year), fmt.Sprintf("INV-%s-0002", year)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	body := scheduleBody(tomorrow+"T08:00", first, "billing@kestrel.example", "ap@kestrel.example")
	body["subject"] = "Invoice " + first
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/schedule", d.ID),
		cookie: sam, body: body}), http.StatusOK, "")
	opened := func(id uint64) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodGet, cookie: sam,
			path: fmt.Sprintf("/api/v1/admin/emails/coming-up/invoices/%d", id)})
	}

	rec := opened(d.ID)
	expect(t, rec, http.StatusOK, "")
	got := decode[comingMessageBody](t, rec)
	if got.Template != "invoice" || got.Subject != "Invoice "+first || got.ToAddress != "billing@kestrel.example" ||
		got.Addresses != 2 || got.Local != tomorrow+"T08:00" || got.Invoice != nil || got.Draft == nil ||
		got.Draft.ID != d.ID || got.Draft.Number != first || !strings.Contains(got.HTML, `href="#"`) ||
		!strings.Contains(got.HTML, "$2,274.12") {
		t.Fatalf("the invoice coming: %s", rec.Body)
	}

	sent := sentDraft(t, a, sam)
	rec = opened(d.ID)
	expect(t, rec, http.StatusOK, "")
	if got := decode[comingMessageBody](t, rec); got.Subject != "Invoice "+second || got.Draft == nil ||
		got.Draft.Number != second {
		t.Fatalf("once another took its number: %s", rec.Body)
	}

	other := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	rec = opened(other.ID)
	expect(t, rec, http.StatusNotFound, "not_found")
	if e := decode[errorBody](t, rec); e.Error != fmt.Sprintf("No send of draft invoice %d is coming up.", other.ID) {
		t.Errorf("a draft not scheduled: %s", rec.Body)
	}
	expect(t, opened(sent.ID), http.StatusNotFound, "not_found")

	// A draft is named by its ID, which its number is not.
	rec = a.do(request{method: http.MethodGet, cookie: sam, path: "/api/v1/admin/emails/coming-up/invoices/" + first})
	expect(t, rec, http.StatusBadRequest, "bad_request")
	if e := decode[errorBody](t, rec); e.Error != fmt.Sprintf("id must be a positive integer, got %q", first) {
		t.Errorf("named by its number: %s", rec.Body)
	}
}
