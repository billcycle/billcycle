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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// Send a reminder reminds the customer of a quote waiting on them now, which
// its page says; one not waiting is not reminded of, and someone who may
// only look reminds nobody.
func TestRemindingOfAQuoteThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	number := a.draftQuote(sam, a.quoteToday(sam))
	path := "/api/v1/admin/quotes/" + number
	expect(t, a.do(request{method: http.MethodPost, path: path + "/reminders", cookie: sam}), http.StatusConflict,
		"conflict")
	expect(t, a.do(request{method: http.MethodPost, path: path + "9/reminders", cookie: sam}), http.StatusNotFound,
		"not_found")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam,
		body: map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}}),
		http.StatusOK, "")

	rec := a.do(request{method: http.MethodPost, path: path + "/reminders", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[quotePageBody](t, rec); got.RemindedAt == nil || got.stood()[0] != "quotes.reminded by Sam Ortiz" {
		t.Errorf("reminded %+v", got.stood())
	}
	a.member("vic", "Vic Viewer", models.RoleViewer, samPassword)
	vic := a.signIn("vic", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: path + "/reminders", cookie: vic}), http.StatusForbidden,
		"forbidden")

	// The customer is reminded, and then the page cannot be read: the
	// reminder stands, and the 500 says nothing of why.
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "activity"})
	failed(t, a.do(request{method: http.MethodPost, path: path + "/reminders", cookie: sam}))
}

// Coming up lists a quote's reminder on its morning, and opens it as it will
// go; and the morning's
// pass on a development server reminds of it.
func TestAQuoteReminderComingUp(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	today := a.quoteToday(sam)
	body := planBody("kestrel-law", today)
	body["valid_until"] = daysOn(t, today, 10)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	number := decode[quoteBody](t, rec).Number
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/" + number + "/send", cookie: sam,
		body: map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}}),
		http.StatusOK, "")

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	coming := decode[struct {
		Items []struct {
			Kind  string `json:"kind"`
			Local string `json:"local"`
			Quote *struct {
				Number     string `json:"number"`
				ValidUntil string `json:"valid_until"`
			} `json:"quote"`
		} `json:"items"`
	}](t, rec)
	found := false
	for _, x := range coming.Items {
		if x.Kind == "quote_reminder" && x.Quote != nil && x.Quote.Number == number &&
			strings.HasPrefix(x.Local, daysOn(t, today, 3)) {
			found = true
		}
	}
	if !found {
		t.Errorf("coming up: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up/quotes/" + number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"quote":{"number":"`+number+`"}`) ||
		!strings.Contains(rec.Body.String(), "Quote reminder: valid until") {
		t.Errorf("the reminder coming: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up/quotes/QUO-1999-0001",
		cookie: sam}), http.StatusNotFound, "not_found")

	// Sent ten days ago, and valid for five more, it is due its reminder
	// now.
	if err := a.db.Model(&models.Quote{}).Where("number = ?", number).Updates(map[string]any{
		"sent_at": time.Now().AddDate(0, 0, -10), "valid_until": daysOn(t, today, 5),
	}).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodPost, path: devMorning, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Quotes int `json:"quotes"`
	}](t, rec); got.Quotes != 1 {
		t.Errorf("the morning: %s", rec.Body)
	}
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "quotes"})
		failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/coming-up", cookie: sam}))
	})
}
