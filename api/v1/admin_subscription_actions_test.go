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

	"github.com/billcycle/billcycle/models"
)

// Archiving a customer from their form ends their subscription, and bringing
// them back starts it no more: its page says it ended, with no run waiting,
// and its history that whoever archived the customer ended it. Nobody is
// emailed.
func TestArchivingACustomerEndsTheirSubscription(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", firstOfMonths(2))}))
	archive := "/api/v1/admin/customers/kestrel-law/archive"
	expect(t, a.do(request{method: http.MethodPut, path: archive, cookie: sam}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodDelete, path: archive, cookie: sam}), http.StatusOK, "")

	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID),
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	page := decode[subscriptionPageBody](t, rec)
	if page.Status != models.SubscriptionEnded || page.NextRunOn != nil || page.Waits != "" ||
		len(page.History) == 0 || page.History[0].ActorName+" "+page.History[0].Action != "Sam Ortiz subscriptions.ended" {
		t.Fatalf("brought back: %s, next %v, waits %q, history %+v", page.Status, page.NextRunOn, page.Waits,
			page.History)
	}
	if templates, _ := a.emailsTo("billing@kestrel.example"); len(templates) != 0 {
		t.Errorf("Kestrel were emailed %v", templates)
	}
}

// Ending a subscription takes a role that sends invoices, and so does
// archiving a customer who has one: Staff are refused, in words that say
// whose it is to do, and it goes on. With it ended, and for a customer with
// none, archiving is Staff's as it was, and bringing them back is too.
func TestStaffArchiveNoCustomerWithASubscription(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", firstOfMonths(2))}))
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	a.member("lee", "Lee Chan", models.RoleBilling, leePassword)
	a.member("pat", "Pat Doyle", models.RoleStaff, patPassword)
	lee, pat := a.signIn("lee", leePassword, computerUA), a.signIn("pat", patPassword, computerUA)
	kestrel := "/api/v1/admin/customers/kestrel-law/archive"

	rec := a.do(request{method: http.MethodPut, path: kestrel, cookie: pat})
	expect(t, rec, http.StatusForbidden, "forbidden")
	if got := decode[errorBody](t, rec).Error; got != "Only Admins and Billing can archive a customer with a "+
		"subscription, as archiving ends it for good." {
		t.Errorf("refused as %q", got)
	}
	var sub models.Subscription
	if err := a.db.Take(&sub, made.ID).Error; err != nil {
		t.Fatal(err)
	}
	if sub.Status != models.SubscriptionScheduled || sub.NextRunOn == nil {
		t.Fatalf("refused, and the subscription is %s, its next run %v", sub.Status, sub.NextRunOn)
	}

	harbor := "/api/v1/admin/customers/harbor-pine-dental/archive"
	for _, tt := range []struct {
		name string
		req  request
	}{
		{"Staff archive a customer with none", request{method: http.MethodPut, path: harbor, cookie: pat}},
		{"and bring them back", request{method: http.MethodDelete, path: harbor, cookie: pat}},
		{"Billing archive the one with it", request{method: http.MethodPut, path: kestrel, cookie: lee}},
		{"Staff bring them back", request{method: http.MethodDelete, path: kestrel, cookie: pat}},
		{"and archive them, with it ended", request{method: http.MethodPut, path: kestrel, cookie: pat}},
	} {
		t.Run(tt.name, func(t *testing.T) { expect(t, a.do(tt.req), http.StatusOK, "") })
	}
}

// Staff start a scheduled subscription now, pause and resume it, skip a run,
// make one ahead of its day and end it, from its page, and each answers with
// the page as it left it, its history saying so; the customer is emailed of
// a run skipped and of its end, when asked.
func TestActingOnASubscription(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", firstOfMonths(2))}))
	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)
	act := func(action string, body any) subscriptionPageBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: path + "/" + action, cookie: sam, body: body})
		expect(t, rec, http.StatusOK, "")
		return decode[subscriptionPageBody](t, rec)
	}
	next := func(p subscriptionPageBody) string {
		if p.NextRunOn == nil {
			return "none"
		}
		return *p.NextRunOn
	}

	started := act("run-now", nil)
	if started.Status != models.SubscriptionActive || started.StartsOn != made.Today || started.Runs != 1 ||
		len(started.Invoices) != 1 || started.Invoices[0].RunOn != made.Today || next(started) != firstOfMonths(1) {
		t.Fatalf("started now: %s from %s, %d runs, next %s, invoices %+v", started.Status, started.StartsOn,
			started.Runs, next(started), started.Invoices)
	}

	until := firstOfMonths(3)
	paused := act("pause", map[string]any{"until": until})
	if paused.Status != models.SubscriptionPaused || paused.PausedUntil == nil || *paused.PausedUntil != until ||
		paused.PausedBy != "Sam Ortiz" || len(paused.Next) == 0 || paused.Next[0].On != until {
		t.Fatalf("paused: %s until %v by %q, next %+v", paused.Status, paused.PausedUntil, paused.PausedBy, paused.Next)
	}
	if paused.SkipTo != nil {
		t.Errorf("paused, its next run can be skipped to %s", *paused.SkipTo)
	}
	listed := decode[subscriptionsBody](t, a.do(request{method: http.MethodGet,
		path: "/api/v1/admin/subscriptions?status=paused", cookie: sam}))
	if len(listed.Items) != 1 || listed.Items[0].NextRunOn == nil || *listed.Items[0].NextRunOn != until {
		t.Errorf("the list has it paused as %+v, want its next run the one it resumes with", listed.Items)
	}
	// One whose end came to fall in its pause, as a change could leave it,
	// has no run to resume with.
	ends := func(on any) {
		t.Helper()
		if err := a.db.Model(&models.Subscription{}).Where("id = ?", made.ID).Update("ends_on", on).Error; err != nil {
			t.Fatal(err)
		}
	}
	ends(firstOfMonths(2))
	listed = decode[subscriptionsBody](t, a.do(request{method: http.MethodGet,
		path: "/api/v1/admin/subscriptions?status=paused", cookie: sam}))
	if len(listed.Items) != 1 || listed.Items[0].NextRunOn != nil {
		t.Errorf("ending in its pause, the list has it as %+v, want no next run", listed.Items)
	}
	ends(nil)
	resumed := act("resume", nil)
	if resumed.Status != models.SubscriptionActive || resumed.PausedUntil != nil || resumed.PausedBy != "" ||
		next(resumed) != firstOfMonths(1) || resumed.SkipTo == nil || *resumed.SkipTo != firstOfMonths(2) {
		t.Fatalf("resumed: %s until %v, next %s, skip to %v", resumed.Status, resumed.PausedUntil, next(resumed),
			resumed.SkipTo)
	}

	skipped := act("skip", map[string]any{"email": true, "why": "Closed for the month"})
	if next(skipped) != firstOfMonths(2) || skipped.Runs != 1 {
		t.Fatalf("skipped: next %s, %d runs", next(skipped), skipped.Runs)
	}
	ran := act("run-now", nil)
	if ran.Runs != 2 || len(ran.Invoices) != 2 || ran.Invoices[0].RunOn != firstOfMonths(2) ||
		next(ran) != firstOfMonths(3) {
		t.Fatalf("run now: %d runs, next %s, invoices %+v", ran.Runs, next(ran), ran.Invoices)
	}

	ending := act("end", map[string]any{"when": "after_next", "email": true})
	if ending.Status != models.SubscriptionActive || ending.Ends != "on" || ending.EndsOn == nil ||
		*ending.EndsOn != firstOfMonths(3) || ending.SkipTo != nil {
		t.Fatalf("ending: %s, ends %s on %v, skip to %v", ending.Status, ending.Ends, ending.EndsOn, ending.SkipTo)
	}
	ended := act("end", map[string]any{"when": "now"})
	if ended.Status != models.SubscriptionEnded || ended.NextRunOn != nil {
		t.Fatalf("ended: %s, next %s", ended.Status, next(ended))
	}

	templates, _ := a.emailsTo("billing@kestrel.example")
	if want := []string{"invoice", "subscription_skipped", "invoice", "subscription_ended"}; !slices.Equal(templates,
		want) {
		t.Errorf("Kestrel were emailed %v, want %v", templates, want)
	}
	var said []string
	for _, h := range ended.History {
		said = append(said, h.ActorName+" "+h.Action)
	}
	want := []string{
		"Sam Ortiz subscriptions.ended", "Sam Ortiz subscriptions.end_set", "Sam Ortiz subscriptions.ran_now",
		"Sam Ortiz subscriptions.skipped", "Sam Ortiz subscriptions.resumed", "Sam Ortiz subscriptions.paused",
		"Sam Ortiz subscriptions.started_now", "Sam Ortiz subscriptions.made",
	}
	if !slices.Equal(said, want) {
		t.Errorf("its history:\n%v\nwant\n%v", said, want)
	}
	if why := ended.History[3].Details["why"]; why != "Closed for the month" {
		t.Errorf("the skip's why: %v", why)
	}
}

// An action a subscription cannot take is refused, and changes nothing: one
// ended is run, paused, skipped or ended again; one not paused is resumed; a
// pause to a day that is not one, an end that does not say when, a body that
// is not one, an ID that is not a number, for each action, and a
// subscription nobody has.
func TestASubscriptionRefusesWhatItCannotDo(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	made := decode[subscriptionBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions",
		cookie: sam, body: careBody("kestrel-law", firstOfMonths(2))}))
	path := fmt.Sprintf("/api/v1/admin/subscriptions/%d", made.ID)
	expect(t, a.do(request{method: http.MethodPost, path: path + "/resume", cookie: sam}), http.StatusConflict,
		"conflict")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/end", cookie: sam,
		body: map[string]any{"when": "now"}}), http.StatusOK, "")

	tests := []struct {
		name   string
		path   string
		body   any
		raw    []byte
		status int
		code   string
	}{
		{"running one ended", path + "/run-now", nil, nil, http.StatusConflict, "conflict"},
		{"pausing one ended", path + "/pause", map[string]any{"until": firstOfMonths(3)}, nil, http.StatusConflict,
			"conflict"},
		{"skipping one ended", path + "/skip", map[string]any{"email": true}, nil, http.StatusConflict, "conflict"},
		{"ending one ended", path + "/end", map[string]any{"when": "now"}, nil, http.StatusConflict, "conflict"},
		{"a pause to no day", path + "/pause", map[string]any{"until": "soon"}, nil, http.StatusUnprocessableEntity,
			"validation_failed"},
		{"an end that says not when", path + "/end", map[string]any{"when": "later"}, nil,
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a skip whose body is not one", path + "/skip", nil, []byte("{"), http.StatusUnprocessableEntity,
			"validation_failed"},
		{"a pause whose body is not one", path + "/pause", nil, []byte("{"), http.StatusUnprocessableEntity,
			"validation_failed"},
		{"an end whose body is not one", path + "/end", nil, []byte("{"), http.StatusUnprocessableEntity,
			"validation_failed"},
		{"running an ID that is not a number", "/api/v1/admin/subscriptions/care/run-now", nil, nil,
			http.StatusBadRequest, "bad_request"},
		{"pausing an ID that is not a number", "/api/v1/admin/subscriptions/care/pause",
			map[string]any{"until": "x"}, nil, http.StatusBadRequest, "bad_request"},
		{"resuming an ID that is not a number", "/api/v1/admin/subscriptions/care/resume", nil, nil,
			http.StatusBadRequest, "bad_request"},
		{"skipping an ID that is not a number", "/api/v1/admin/subscriptions/care/skip",
			map[string]any{"email": true}, nil, http.StatusBadRequest, "bad_request"},
		{"ending an ID that is not a number", "/api/v1/admin/subscriptions/care/end", map[string]any{"when": "now"},
			nil, http.StatusBadRequest, "bad_request"},
		{"one nobody has", "/api/v1/admin/subscriptions/999/run-now", nil, nil, http.StatusNotFound, "not_found"},
	}
	before := a.rows(&models.Activity{})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodPost, path: tt.path, cookie: sam, body: tt.body, raw: tt.raw}),
				tt.status, tt.code)
		})
	}
	if after := a.rows(&models.Activity{}); after != before {
		t.Errorf("the refusals made %d activity entries", after-before)
	}
}
