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

package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// service is the admin service over h's database and worker.
func (h *harness) service(sender string) *Service {
	return NewService(h.db, newRenderer(h.t, fjordWorks()), h.worker, ServiceOptions{
		Sender: sender, PublicURL: "https://billing.fjord.example", Now: func() time.Time { return h.now },
	}, testsupport.Logger())
}

// through is Fjord Works's settings with Sending mail pointed at f, as typed
// on the page before a save.
func through(f *fakeSMTP) settings.Values {
	v := fjordWorks()
	v.Mail.SMTPHost, v.Mail.SMTPPort, v.Mail.SMTPSecurity = "127.0.0.1", f.port, "none"
	v.Mail.SMTPUsername, v.Mail.SMTPPassword, v.Mail.SMTPTimeout = f.user, f.pass, 5*time.Second
	return v
}

// sam is the Admin trying it.
var sam = audit.Staff(1, "Sam Ortiz")

// tested is the Activity page's record of each test, by its details.
func (h *harness) tested() []map[string]any {
	h.t.Helper()
	var rows []models.Activity
	if err := h.db.Where("action = ?", ActionTested).Order("id").Find(&rows).Error; err != nil {
		h.t.Fatal(err)
	}
	var out []map[string]any
	for _, r := range rows {
		if r.ActorName != "Sam Ortiz" {
			h.t.Fatalf("recorded as %q's", r.ActorName)
		}
		var d map[string]any
		if err := json.Unmarshal([]byte(r.Details), &d); err != nil {
			h.t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func TestTheTestSend(t *testing.T) {
	closed, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()

	signIn := func() *fakeSMTP { return &fakeSMTP{user: "billing@fjord.example", pass: "correct horse"} }
	tests := []struct {
		name   string
		server *fakeSMTP // nil: nothing listening
		sender string
		change func(*settings.Values)
		sent   bool
		// says is in the reply when sent, and in the problem when not.
		says    string
		setting string
	}{
		{"through the server", signIn(), config.MailSMTP, nil, true, "250 2.0.0 Ok: queued as FAKE42", ""},
		{"the wrong password", signIn(), config.MailSMTP, func(v *settings.Values) { v.Mail.SMTPPassword = "the wrong one" },
			false, "refused the sign-in: 535 5.7.8 Authentication failed", "smtp_password"},
		{"nothing listening", nil, config.MailSMTP, func(v *settings.Values) { v.Mail.SMTPPort = nobody },
			false, "the connection was refused", "smtp_host"},
		{"no STARTTLS offered", &fakeSMTP{}, config.MailSMTP, func(v *settings.Values) { v.Mail.SMTPSecurity = "starttls" },
			false, "does not offer STARTTLS", "smtp_security"},
		{"the from address refused", &fakeSMTP{replies: map[string]string{"MAIL": "553 5.7.1 Sender not allowed"}},
			config.MailSMTP, nil, false, "refused the from address billing@fjord.example", "from_address"},
		{"the address bounced email goes to refused", &fakeSMTP{replies: map[string]string{"MAIL": "553 5.7.1 Sender not allowed"}},
			config.MailSMTP, func(v *settings.Values) { v.Mail.BounceAddress = "bounces@fjord.example" }, false,
			"refused the address bounced email goes to, bounces@fjord.example", "bounce_address"},
		{"no such address", &fakeSMTP{replies: map[string]string{"RCPT": "550 5.1.1 No such user"}},
			config.MailSMTP, nil, false, "refused the address ana@harborpine.example", "to"},
		{"the email refused", &fakeSMTP{replies: map[string]string{"DATA": "552 5.3.4 Message too big"}},
			config.MailSMTP, nil, false, "refused the email: 552 5.3.4 Message too big", ""},
		{"to the log", nil, config.MailLog, nil, true, "MAIL_SENDER=log", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			f := &fakeSMTP{}
			if tt.server != nil {
				f = startSMTP(t, tt.server)
			}
			v := through(f)
			if tt.change != nil {
				tt.change(&v)
			}
			got, err := h.service(tt.sender).Test(t.Context(), utils.English, v, " ana@harborpine.example ", sam)
			if err != nil {
				t.Fatal(err)
			}

			server, logged := "127.0.0.1:"+strconv.Itoa(v.Mail.SMTPPort), tt.sender == config.MailLog
			if logged {
				server = ""
			}
			said := got.Reply
			if !tt.sent {
				said = got.Problem
			}
			if got.Sent != tt.sent || got.Server != server || got.Log != logged || !strings.Contains(said, tt.says) ||
				got.Setting != tt.setting {
				t.Fatalf("got %+v, want sent %v through %s saying %q at %q", got, tt.sent, server, tt.says, tt.setting)
			}

			// It is the test email, from the business, to the address typed.
			if tt.sent && tt.server != nil {
				r := f.received()
				if len(r) != 1 || r[0].from != "billing@fjord.example" || r[0].to != "ana@harborpine.example" ||
					!strings.Contains(r[0].data, "Subject: A test from BillCycle") ||
					!strings.Contains(r[0].data, "Sam Ortiz sent this test") ||
					!strings.Contains(r[0].data, "Fjord Works <billing@fjord.example>") {
					t.Fatalf("received %+v", r)
				}
			}

			// The Activity page says what came of it, whatever that was.
			want := map[string]any{"to": "ana@harborpine.example", "server": server, "log": logged, "sent": tt.sent}
			if tt.sent {
				want["reply"] = got.Reply
			} else {
				want["problem"] = got.Problem
			}
			rec := h.tested()
			if len(rec) != 1 || len(rec[0]) != len(want) {
				t.Fatalf("recorded %v, want %v", rec, want)
			}
			for k, w := range want {
				if rec[0][k] != w {
					t.Fatalf("recorded %s = %v, want %v", k, rec[0][k], w)
				}
			}

			// A test is not one of the outbox's emails.
			var n int64
			if err := h.db.Model(&models.Email{}).Count(&n).Error; err != nil || n != 0 {
				t.Fatalf("%d emails queued (%v)", n, err)
			}
		})
	}
}

// What cannot be tried is refused, naming the setting to fix, and nothing is
// recorded.
func TestTheTestSendIsChecked(t *testing.T) {
	tests := []struct {
		name    string
		to      string
		change  func(*settings.Values)
		setting string
	}{
		{"no address to send to", "", nil, "to"},
		{"something that is not an address", "ana", nil, "to"},
		{"an address with a name", "Ana Ruiz <ana@harborpine.example>", nil, "to"},
		{"no server", "ana@harborpine.example", func(v *settings.Values) { v.Mail.SMTPHost = "" }, "smtp_host"},
		{"no address to send from", "ana@harborpine.example", func(v *settings.Values) {
			v.Mail.FromAddress, v.General.BillingEmail = "", ""
		}, "from_address"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			v := through(startSMTP(t, &fakeSMTP{}))
			if tt.change != nil {
				tt.change(&v)
			}
			_, err := h.service(config.MailSMTP).Test(t.Context(), utils.English, v, tt.to, sam)
			ae, ok := apierr.As(err)
			if !ok || ae.Code != apierr.CodeValidation || ae.Details["setting"] != tt.setting {
				t.Fatalf("err = %v (%+v), want a validation error on %s", err, ae, tt.setting)
			}
			if rec := h.tested(); len(rec) != 0 {
				t.Fatalf("recorded %v", rec)
			}
		})
	}
}

// Admin's home says mail was tested while the last test went through, and
// only then.
func TestTheLastTestCounts(t *testing.T) {
	closed, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()

	tests := []struct {
		name string
		// tries are the tests in turn: true goes through (to the log), false
		// finds nothing listening.
		tries []bool
		want  bool
	}{
		{"never tested", nil, false},
		{"tested", []bool{true}, true},
		{"tested, then refused", []bool{true, false}, false},
		{"refused, then tested", []bool{false, true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			for _, ok := range tt.tries {
				sender, v := config.MailLog, fjordWorks()
				if !ok {
					sender = config.MailSMTP
					v.Mail.SMTPHost, v.Mail.SMTPPort, v.Mail.SMTPSecurity = "127.0.0.1", nobody, "none"
				}
				if _, err := h.service(sender).Test(t.Context(), utils.English, v, "ana@harborpine.example", sam); err != nil {
					t.Fatal(err)
				}
			}
			got, err := h.service(config.MailSMTP).Tested(t.Context())
			if err != nil || got != tt.want {
				t.Fatalf("Tested() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

// emails are Fjord Works's outbox over the last weeks, the newest last.
func emails() []models.Email {
	day := 24 * time.Hour
	next := start.Add(time.Minute)
	sent := start.Add(-40 * day)
	return []models.Email{
		{Template: TemplateTest, ToName: "Sam Ortiz", ToAddress: "sam@fjord.example", Subject: "A test from BillCycle",
			Status: models.EmailSent, SentAt: &sent, CreatedAt: start.Add(-40 * day)},
		{Template: "password_reset", ToName: "Lee Park", ToAddress: "lee@ironbridge.example", Subject: "Reset your password",
			Status: models.EmailFailed, LastError: "550 5.1.1 No such user", CreatedAt: start.Add(-3 * day)},
		{Template: "password_reset", ToName: "Ana Ruiz", ToAddress: "Ana@HarborPine.example", Subject: "Reset your password",
			Status: models.EmailQueued, NextAttemptAt: &next, CreatedAt: start.Add(-2 * day)},
		{Template: TemplateTest, ToName: "Ana Ruiz", ToAddress: "ana@harborpine.example", Subject: "A test: 50% off",
			Status: models.EmailQueued, NextAttemptAt: &next, CreatedAt: start.Add(-time.Hour)},
	}
}

func TestEmailsAreListed(t *testing.T) {
	h := newHarness(t)
	for _, e := range emails() {
		e.Language, e.UpdatedAt = "en", e.CreatedAt
		if err := h.db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := h.service(config.MailSMTP)

	tests := []struct {
		name  string
		opts  ListOptions
		want  []string // subjects, by address, newest first
		total int64
	}{
		{"every email, newest first", ListOptions{Limit: 50},
			[]string{"ana@harborpine.example", "Ana@HarborPine.example", "lee@ironbridge.example", "sam@fjord.example"}, 4},
		{"a page of them", ListOptions{Limit: 2, Offset: 1},
			[]string{"Ana@HarborPine.example", "lee@ironbridge.example"}, 4},
		{"waiting to send", ListOptions{Status: models.EmailQueued, Limit: 50},
			[]string{"ana@harborpine.example", "Ana@HarborPine.example"}, 2},
		{"failed", ListOptions{Status: models.EmailFailed, Limit: 50}, []string{"lee@ironbridge.example"}, 1},
		{"one kind", ListOptions{Templates: []string{"password_reset"}, Limit: 50},
			[]string{"Ana@HarborPine.example", "lee@ironbridge.example"}, 2},
		{"two kinds at once", ListOptions{Templates: []string{TemplateTest, "password_reset"}, Limit: 50},
			[]string{"ana@harborpine.example", "Ana@HarborPine.example", "lee@ironbridge.example", "sam@fjord.example"}, 4},
		{"a kind nothing is", ListOptions{Templates: []string{TemplateReminder, TemplateOverdue}, Limit: 50},
			[]string{}, 0},
		{"found by address, whatever its case", ListOptions{Query: "  harborpine  ", Limit: 50},
			[]string{"ana@harborpine.example", "Ana@HarborPine.example"}, 2},
		{"found by name", ListOptions{Query: "lee park", Limit: 50}, []string{"lee@ironbridge.example"}, 1},
		{"found by subject, as typed", ListOptions{Query: "50%", Limit: 50}, []string{"ana@harborpine.example"}, 1},
		{"since a day", ListOptions{Since: start.Add(-36 * time.Hour), Limit: 50}, []string{"ana@harborpine.example"}, 1},
		{"all of it at once", ListOptions{Status: models.EmailQueued, Templates: []string{"password_reset"}, Query: "ana",
			Since: start.Add(-30 * 24 * time.Hour), Limit: 50}, []string{"Ana@HarborPine.example"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, total, err := s.List(t.Context(), tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			to := make([]string, 0, len(got))
			for _, e := range got {
				to = append(to, e.ToAddress)
			}
			if total != tt.total || strings.Join(to, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("got %q of %d, want %q of %d", to, total, tt.want, tt.total)
			}
		})
	}

	if _, _, err := s.List(t.Context(), ListOptions{Status: "bounced", Limit: 50}); !isCode(err, apierr.CodeValidation) {
		t.Fatalf("a status there is none of: %v", err)
	}

	// Sent counts the emails of the period its When filter lists, or every
	// one; the Outbox and the failures are counted whenever they were
	// queued.
	day := 24 * time.Hour
	for _, tt := range []struct {
		name  string
		since time.Time
		want  Counts
	}{
		{"any time", time.Time{}, Counts{All: 4, Queued: 2, Failed: 1}},
		{"the last 30 days", start.Add(-30 * day), Counts{All: 3, Queued: 2, Failed: 1}},
		{"the last day", start.Add(-day), Counts{All: 1, Queued: 2, Failed: 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, err := s.Counts(t.Context(), tt.since)
			if err != nil {
				t.Fatal(err)
			}
			if c != tt.want {
				t.Fatalf("counts %+v, want %+v", c, tt.want)
			}
		})
	}
}

func TestAnEmailIsRead(t *testing.T) {
	h := newHarness(t)
	h.sender.fail = []error{errors.New("452 4.2.2 Mailbox full")}
	id := h.queue(test())
	h.run()
	h.now = h.now.Add(firstRetry)
	h.run()
	s := h.service(config.MailSMTP)

	r, err := s.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != id || r.Status != models.EmailSent || len(r.Tries) != 2 ||
		r.Tries[0].Result != models.AttemptRetry || r.Tries[1].Result != models.AttemptSent || r.About != (About{}) {
		t.Fatalf("got %+v", r)
	}

	// One not tried yet has no tries, rather than none to list.
	if r, err := s.Get(t.Context(), h.queue(test())); err != nil || r.Tries == nil || len(r.Tries) != 0 {
		t.Fatalf("got %+v, %v", r, err)
	}

	if _, err := s.Get(t.Context(), id+100); !isCode(err, apierr.CodeNotFound) {
		t.Fatalf("an email there is none of: %v", err)
	}
}

// The outbox is held until there is a server, and an address to send from.
func TestTheOutboxIsHeld(t *testing.T) {
	h := newHarness(t)
	s := h.service(config.MailSMTP)
	if s.Held() {
		t.Fatal("held with a server")
	}
	h.worker.Configure(Delivery{})
	if !s.Held() {
		t.Fatal("not held without one")
	}
	d := h.delivery()
	d.From.Address = ""
	h.worker.Configure(d)
	if !s.Held() {
		t.Fatal("not held with nothing to send from")
	}
}

func isCode(err error, code apierr.Code) bool {
	ae, ok := apierr.As(err)
	return ok && ae.Code == code
}

// The test says who it is from as people write it: the name and the address,
// or the address alone when there is no name, and never quoted as a header
// would quote it.
func TestTheTestSaysWhoItIsFrom(t *testing.T) {
	tests := []struct {
		name   string
		change func(*settings.Values)
		from   string
	}{
		{"the business's name", nil, "Fjord Works <billing@fjord.example>"},
		{"a name of its own", func(v *settings.Values) { v.Mail.FromName = "Fjord Works, Billing" },
			"Fjord Works, Billing <billing@fjord.example>"},
		{"no name to give", func(v *settings.Values) { v.General.BusinessName = "" }, "billing@fjord.example"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			f := startSMTP(t, &fakeSMTP{})
			v := through(f)
			if tt.change != nil {
				tt.change(&v)
			}
			if got, err := h.service(config.MailSMTP).Test(t.Context(), utils.English, v, "ana@harborpine.example", sam); err != nil || !got.Sent {
				t.Fatalf("Test = %+v, %v", got, err)
			}
			r := f.received()
			if len(r) != 1 || !strings.Contains(r[0].data, "\nFrom: "+tt.from+"\n") {
				t.Fatalf("received %+v, want it from %q", r, tt.from)
			}
		})
	}
}

// A test that cannot be written is an error, not a result: nothing is sent,
// and nothing is recorded.
func TestATestThatCannotBeWritten(t *testing.T) {
	h := newHarness(t)
	f := startSMTP(t, &fakeSMTP{})
	r := newRenderer(t, fjordWorks())
	unwritable(t, r, TemplateTest)
	s := NewService(h.db, r, h.worker, ServiceOptions{Sender: config.MailSMTP, Now: func() time.Time { return h.now }},
		testsupport.Logger())
	got, err := s.Test(t.Context(), utils.English, through(f), "ana@harborpine.example", sam)
	if err == nil || !strings.HasPrefix(err.Error(), "write the test email: ") || got != (TestResult{}) {
		t.Fatalf("Test = %+v, %v; want it unwritten", got, err)
	}
	if _, ok := apierr.As(err); ok {
		t.Fatalf("err = %v, want the server's, not the client's", err)
	}
	if said := f.conversation(); said != "" {
		t.Fatalf("the server was sent %q", said)
	}
	if rec := h.tested(); len(rec) != 0 {
		t.Fatalf("recorded %v", rec)
	}
}

// A test that went but cannot be recorded is answered with what came of it:
// it has happened, and an error would say it had not, sending whoever tried
// it to send another. The failure is the log's to tell.
func TestATestThatCannotBeRecorded(t *testing.T) {
	h := newHarness(t)
	f := startSMTP(t, &fakeSMTP{})
	testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Create, Table: "activity"})
	got, err := h.service(config.MailSMTP).Test(t.Context(), utils.English, through(f), "ana@harborpine.example", sam)
	if err != nil || !got.Sent || got.Problem != "" {
		t.Fatalf("Test = %+v, %v; want the test answered as sent", got, err)
	}
	if r := f.received(); len(r) != 1 {
		t.Fatalf("the server has %d emails, want the test", len(r))
	}
}

// Admin's home cannot say whether mail was tested when the last test cannot
// be read, and says so rather than that it was not.
func TestTheLastTestCannotBeRead(t *testing.T) {
	tests := []struct {
		name   string
		before func(h *harness)
		says   string
	}{
		{"the Activity page cannot be read", func(h *harness) {
			testsupport.Fail(h.t, h.db, testsupport.Fault{Op: testsupport.Query, Table: "activity"})
		}, "find the last test of mail: " + testsupport.ErrInjected.Error()},
		// Written by hand, or by something that was not this service.
		{"its details are not JSON", func(h *harness) {
			if err := h.db.Create(&models.Activity{OccurredAt: start, ActorKind: models.ActorStaff, ActorName: "Sam Ortiz",
				Action: ActionTested, Details: "sent"}).Error; err != nil {
				h.t.Fatal(err)
			}
		}, "read the last test of mail: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			tt.before(h)
			got, err := h.service(config.MailSMTP).Tested(t.Context())
			if err == nil || !strings.HasPrefix(err.Error(), tt.says) || got {
				t.Fatalf("Tested() = %v, %v; want it to say %q", got, err, tt.says)
			}
		})
	}
}

// The emails that cannot be read are the server's failure, saying what was
// being read: not a list that looks empty, nor an email that looks missing.
func TestTheEmailsCannotBeRead(t *testing.T) {
	list := func(ctx context.Context, s *Service, _ uint64) error {
		_, _, err := s.List(ctx, ListOptions{Limit: 50})
		return err
	}
	counts := func(ctx context.Context, s *Service, _ uint64) error {
		_, err := s.Counts(ctx, time.Time{})
		return err
	}
	get := func(ctx context.Context, s *Service, id uint64) error { _, err := s.Get(ctx, id); return err }
	message := func(ctx context.Context, s *Service, id uint64) error { _, err := s.Message(ctx, id); return err }
	tests := []struct {
		name  string
		fault testsupport.Fault
		ask   func(ctx context.Context, s *Service, id uint64) error
		says  string // %d is the email
	}{
		{"counting a page's emails", testsupport.Fault{Op: testsupport.Query, Table: "emails"}, list, "count the emails: "},
		{"listing them", testsupport.Fault{Op: testsupport.Row, Table: "emails"}, list, "list the emails: "},
		{"counting them by status", testsupport.Fault{Op: testsupport.Row, Table: "emails"}, counts, "count the emails: "},
		{"reading one", testsupport.Fault{Op: testsupport.Row, Table: "emails"}, get, "read email %d: "},
		{"reading its tries", testsupport.Fault{Op: testsupport.Query, Table: "email_attempts"}, get, "read email %d's tries: "},
		{"reading one to show", testsupport.Fault{Op: testsupport.Row, Table: "emails"}, message, "read email %d: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			id := h.queue(test())
			testsupport.Fail(t, h.db, tt.fault)
			err := tt.ask(t.Context(), h.service(config.MailSMTP), id)
			want := tt.says
			if strings.Contains(want, "%d") {
				want = fmt.Sprintf(want, id)
			}
			if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), want) {
				t.Fatalf("err = %v, want the database's failure, saying %q", err, want)
			}
			if _, ok := apierr.As(err); ok {
				t.Fatalf("err = %v, want the server's, not the client's", err)
			}
		})
	}
}
