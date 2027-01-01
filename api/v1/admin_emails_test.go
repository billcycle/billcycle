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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/testsupport"
)

// emailBody is one email as Emails lists it.
type emailBody struct {
	ID            uint64     `json:"id"`
	Template      string     `json:"template"`
	Language      string     `json:"language"`
	ToName        string     `json:"to_name"`
	ToAddress     string     `json:"to_address"`
	StaffID       *uint64    `json:"staff_id"`
	Subject       string     `json:"subject"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	ExpiresAt     *time.Time `json:"expires_at"`
	LastError     string     `json:"last_error"`
	SentAt        *time.Time `json:"sent_at"`
	BouncedAt     *time.Time `json:"bounced_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type emailsBody struct {
	Items  []emailBody `json:"items"`
	Total  int64       `json:"total"`
	Limit  int         `json:"limit"`
	Offset int         `json:"offset"`
	Counts struct {
		All    int64 `json:"all"`
		Queued int64 `json:"queued"`
		Failed int64 `json:"failed"`
	} `json:"counts"`
	Held bool `json:"held"`
}

// addresses are the emails' addresses, in the order listed.
func (b emailsBody) addresses() string {
	to := make([]string, 0, len(b.Items))
	for _, e := range b.Items {
		to = append(to, e.ToAddress)
	}
	return strings.Join(to, ",")
}

func TestReadingEmails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("kim", "Kim Novak", models.RoleViewer, kimPassword)
	a.member("pat", "Pat Lee", models.RoleStaff, patPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)

	now := time.Now().UTC().Truncate(time.Second)
	sent, next := now.Add(-48*time.Hour), now.Add(time.Minute)
	rows := []models.Email{
		{Template: "test", ToName: "Sam Ortiz", ToAddress: "sam@fjord.example", Subject: "A test from BillCycle",
			Status: models.EmailSent, Attempts: 1, MessageID: "<1@fjord.example>", SentAt: &sent, CreatedAt: sent},
		{Template: "password_reset", ToName: "Lee Park", ToAddress: "lee@ironbridge.example", Subject: "Reset your password",
			Status: models.EmailFailed, Attempts: 1, LastError: "550 5.1.1 No such user", CreatedAt: now.Add(-time.Hour)},
		{Template: "password_reset", ToName: "Ana Ruiz", ToAddress: "ana@harborpine.example", Subject: "Reset your password",
			Status: models.EmailQueued, ParamsSealed: "sealed-link", NextAttemptAt: &next, ExpiresAt: &next, CreatedAt: now},
	}
	for i := range rows {
		rows[i].Language, rows[i].UpdatedAt = "en", rows[i].CreatedAt
		if err := a.db.Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := a.db.Create(&models.EmailAttempt{EmailID: rows[0].ID, AttemptedAt: sent, Result: models.AttemptSent,
		Reply: "250 2.0.0 Ok: queued as FAKE42"}).Error; err != nil {
		t.Fatal(err)
	}

	// Every email, the newest first, with each tab's count, and the outbox
	// held: Sending mail names no server yet.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	all := decode[emailsBody](t, rec)
	if all.addresses() != "ana@harborpine.example,lee@ironbridge.example,sam@fjord.example" || all.Total != 3 ||
		all.Limit != 50 || all.Offset != 0 || all.Counts.All != 3 || all.Counts.Queued != 1 || all.Counts.Failed != 1 ||
		!all.Held {
		t.Fatalf("listed: %s", rec.Body)
	}
	if ana := all.Items[0]; ana.Template != "password_reset" || ana.ToName != "Ana Ruiz" || ana.Status != models.EmailQueued ||
		ana.NextAttemptAt == nil || !ana.ExpiresAt.Equal(next) || !ana.CreatedAt.Equal(now) {
		t.Fatalf("ana: %+v", ana)
	}
	if strings.Contains(rec.Body.String(), "sealed-link") || strings.Contains(rec.Body.String(), "params") {
		t.Fatalf("what an email carries was sent: %s", rec.Body)
	}

	day := now.Add(-24 * time.Hour).Format(time.RFC3339)
	for _, tt := range []struct {
		query string
		want  string
		total int64
		sent  int64
	}{
		{"status=failed", "lee@ironbridge.example", 1, 3},
		{"status=queued", "ana@harborpine.example", 1, 3},
		{"template=test", "sam@fjord.example", 1, 3},
		{"template=test&template=password_reset", "ana@harborpine.example,lee@ironbridge.example,sam@fjord.example", 3, 3},
		{"q=HARBOR", "ana@harborpine.example", 1, 3},
		{"q=reset&limit=1&offset=1", "lee@ironbridge.example", 2, 3},
		{"since=" + now.Add(-2*time.Hour).Format(time.RFC3339), "ana@harborpine.example,lee@ironbridge.example", 2, 3},
		// Sent counts the period its When filter lists, on every tab.
		{"sent_since=" + day, "ana@harborpine.example,lee@ironbridge.example,sam@fjord.example", 3, 2},
		{"status=failed&sent_since=" + day, "lee@ironbridge.example", 1, 2},
	} {
		t.Run(tt.query, func(t *testing.T) {
			rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails?" + tt.query, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			got := decode[emailsBody](t, rec)
			// The counts are the tabs', whatever the list's filter.
			if got.addresses() != tt.want || got.Total != tt.total || got.Counts.All != tt.sent ||
				got.Counts.Queued != 1 || got.Counts.Failed != 1 {
				t.Fatalf("listed: %s", rec.Body)
			}
		})
	}
	for _, query := range []string{"since=yesterday", "sent_since=yesterday"} {
		expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails?" + query, cookie: sam}),
			http.StatusBadRequest, "bad_request")
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails?status=bounced", cookie: sam}),
		http.StatusUnprocessableEntity, "validation_failed")

	// One email is its delivery record.
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/emails/%d", rows[0].ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	one := decode[struct {
		emailBody
		MessageID string `json:"message_id"`
		Tries     []struct {
			At     time.Time `json:"at"`
			Result string    `json:"result"`
			Reply  string    `json:"reply"`
		} `json:"tries"`
	}](t, rec)
	if one.ID != rows[0].ID || one.Subject != "A test from BillCycle" || one.MessageID != "<1@fjord.example>" ||
		len(one.Tries) != 1 || one.Tries[0].Result != "sent" || one.Tries[0].Reply != "250 2.0.0 Ok: queued as FAKE42" {
		t.Fatalf("one: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/emails/%d", rows[2].ID), cookie: sam})
	if expect(t, rec, http.StatusOK, ""); !strings.Contains(rec.Body.String(), `"tries":[]`) {
		t.Fatalf("not tried yet: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/999", cookie: sam}),
		http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/first", cookie: sam}),
		http.StatusBadRequest, "bad_request")

	// A Viewer reads the records; Staff do not.
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails",
		cookie: a.signIn("kim", kimPassword, computerUA)}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails",
		cookie: a.signIn("pat", patPassword, computerUA)}), http.StatusForbidden, "forbidden")
}

// An email that came back is one of the failed, which says when, and its
// record says both that it was sent and what the notice gave as the reason.
func TestReadingABouncedEmail(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	sent := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	e := models.Email{Template: "invoice", Language: "en", ToName: "Dana Whitfield", ToAddress: "dana@harborpine.example",
		Subject: "Invoice FJORD-2026-0001", Status: models.EmailSent, Attempts: 1, MessageID: "<1@fjord.example>",
		SentAt: &sent, CreatedAt: sent, UpdatedAt: sent}
	if err := a.db.Create(&e).Error; err != nil {
		t.Fatal(err)
	}
	came := sent.Add(5 * time.Minute)
	mailer := mail.NewService(a.db, nil, nil, mail.ServiceOptions{Sender: config.MailSMTP}, testsupport.Logger())
	if ok, err := mailer.Bounced(t.Context(), mail.Bounce{MessageID: "<1@fjord.example>", Address: "dana@harborpine.example",
		Reply: "552 5.2.2 Mailbox full", At: came}); !ok || err != nil {
		t.Fatalf("bounced: %t, %v", ok, err)
	}

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails?status=failed", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[emailsBody](t, rec).Items; len(got) != 1 || got[0].BouncedAt == nil || !got[0].BouncedAt.Equal(came) ||
		got[0].SentAt == nil || got[0].LastError != "552 5.2.2 Mailbox full" {
		t.Fatalf("listed: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/emails/%d", e.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Tries []struct {
			Result string `json:"result"`
			Reply  string `json:"reply"`
		} `json:"tries"`
	}](t, rec).Tries; len(got) != 1 || got[0].Result != models.AttemptBounced || got[0].Reply != "552 5.2.2 Mailbox full" {
		t.Fatalf("its record: %s", rec.Body)
	}
}

// Emails are read whole or not at all: a database that fails answers 500
// rather than a page, or a delivery record, with part of it missing.
func TestReadingEmailsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	now := time.Now().UTC().Truncate(time.Second)
	e := models.Email{Template: "test", Language: "en", ToName: "Sam Ortiz", ToAddress: "sam@fjord.example",
		Subject: "A test from BillCycle", Status: models.EmailSent, Attempts: 1, SentAt: &now, CreatedAt: now, UpdatedAt: now}
	if err := a.db.Create(&e).Error; err != nil {
		t.Fatal(err)
	}
	one := fmt.Sprintf("/api/v1/admin/emails/%d", e.ID)

	tests := []struct {
		name  string
		path  string
		fault testsupport.Fault
	}{
		{"counting the page", "/api/v1/admin/emails", testsupport.Fault{Op: testsupport.Query, Table: "emails"}},
		// The page is read with what each email is about joined, then the
		// tabs' counts apart from it, grouped by status: both statements of
		// the row kind.
		{"the page", "/api/v1/admin/emails", testsupport.Fault{Op: testsupport.Row, Table: "emails"}},
		{"the tabs' counts", "/api/v1/admin/emails", testsupport.Fault{Op: testsupport.Row, Table: "emails", After: 1}},
		// An email is read with what it is about joined, which is a
		// statement of the row kind too.
		{"an email", one, testsupport.Fault{Op: testsupport.Row, Table: "emails"}},
		{"its tries", one, testsupport.Fault{Op: testsupport.Query, Table: "email_attempts"}},
		{"what is coming up", "/api/v1/admin/emails/coming-up", testsupport.Fault{Op: testsupport.Query, Table: "scheduled_sends"}},
		// Nothing is scheduled, so the first statement on invoices is the
		// one finding the invoices the reminders coming are for.
		{"the reminders coming", "/api/v1/admin/emails/coming-up", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(request{method: http.MethodGet, path: tt.path, cookie: sam}))
		})
	}
	expect(t, a.do(request{method: http.MethodGet, path: one, cookie: sam}), http.StatusOK, "")
}

// The rail counts the failures nobody has dealt with, for whoever may read
// the emails, and is asked of every page: a count, and nothing else.
func TestCountingFailedEmails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("kim", "Kim Novak", models.RoleViewer, kimPassword)
	a.member("pat", "Pat Lee", models.RoleStaff, patPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	count := func(cookie *http.Cookie) int64 {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/failed", cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Count int64 `json:"count"`
		}](t, rec).Count
	}
	if n := count(sam); n != 0 {
		t.Fatalf("with no email: %d failed", n)
	}

	// Two failures, one of them dealt with, and an email that went.
	now := time.Now().UTC().Truncate(time.Second)
	rows := []models.Email{
		{ToAddress: "lee@ironbridge.example", Status: models.EmailFailed, LastError: "550 5.1.1 No such user"},
		{ToAddress: "ana@harborpine.example", Status: models.EmailFailed, LastError: "550 5.1.1 No such user",
			HandledAt: &now, HandledBy: "Sam Ortiz"},
		{ToAddress: "sam@fjord.example", Status: models.EmailSent, SentAt: &now},
	}
	for i := range rows {
		rows[i].Template, rows[i].Language, rows[i].Subject = "password_reset", "en", "Reset your password"
		rows[i].Attempts, rows[i].CreatedAt, rows[i].UpdatedAt = 1, now, now
		if err := a.db.Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if n := count(sam); n != 1 {
		t.Fatalf("with one failure not dealt with: %d failed", n)
	}

	// A Viewer reads the records, and so the count; Staff do not.
	if n := count(a.signIn("kim", kimPassword, computerUA)); n != 1 {
		t.Fatalf("for a Viewer: %d failed", n)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/failed",
		cookie: a.signIn("pat", patPassword, computerUA)}), http.StatusForbidden, "forbidden")

	// A database that fails answers 500, not a count of none.
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Row, Table: "emails"})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/failed", cookie: sam}))
}
