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

package status

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/testsupport"
)

// started is when the server in these tests started, in whole seconds, which
// every engine keeps as given.
var started = time.Date(2026, 11, 30, 2, 14, 0, 0, time.UTC)

// mailer is an outbox held or not.
type mailer bool

func (m mailer) Held() bool { return bool(m) }

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

// production is a server's environment as an Admin might set it.
func production() config.Config {
	return config.Config{
		App: config.AppConfig{
			Version: "1.0.0", Env: config.EnvProduction, LogFormat: "json", PublicURL: "https://billing.example.com",
			SecretKey: []byte("a key of the server's own, kept out of every answer"), MailSender: config.MailSMTP,
			BillingProvider: config.ProviderStripe,
		},
		Server: config.ServerConfig{Addr: "0.0.0.0:8080", TrustedProxies: []string{"10.0.4.1"}},
		Database: config.DatabaseConfig{
			Driver: config.DriverMySQL, Host: "10.0.4.12", Name: "billcycle", User: "quill-reader", Password: "lantern-s3cret",
		},
	}
}

// newService reports on gdb at now, the server having started at started.
func newService(gdb *gorm.DB, held bool, now time.Time) *Service {
	return New(gdb, jobs.New(gdb, jobs.Options{}, testsupport.Logger()), mailer(held), Options{
		Config: production(), StartedAt: started, Now: func() time.Time { return now },
	})
}

// run records how a worker last fared, as services/jobs keeps it.
func run(t *testing.T, gdb *gorm.DB, r models.JobRun) {
	t.Helper()
	if err := gdb.Create(&r).Error; err != nil {
		t.Fatal(err)
	}
}

// email adds an email to the outbox in status, sent at sent when it was.
func email(t *testing.T, gdb *gorm.DB, subject, status string, sent *time.Time) {
	t.Helper()
	e := models.Email{
		Template: "test", Language: "en", ToName: "Avery Stone", ToAddress: "avery@example.com", Subject: subject,
		Status: status, SentAt: sent, CreatedAt: started, UpdatedAt: started,
	}
	if err := gdb.Create(&e).Error; err != nil {
		t.Fatal(err)
	}
}

func TestReport(t *testing.T) {
	gdb := openDB(t)
	now := started.Add(7 * 24 * time.Hour)
	email(t, gdb, "A test from BillCycle", models.EmailSent, new(now.Add(-2*time.Hour)))
	email(t, gdb, "Reset your password", models.EmailSent, new(now.Add(-time.Hour)))
	email(t, gdb, "Your invoice", models.EmailQueued, nil)
	email(t, gdb, "Undeliverable", models.EmailFailed, nil)
	run(t, gdb, models.JobRun{Name: jobs.Reminders, LastRunAt: now.Add(-3 * time.Hour), LastCount: 3})
	run(t, gdb, models.JobRun{Name: jobs.Mail, LastRunAt: now.Add(-10 * time.Second)})
	run(t, gdb, models.JobRun{Name: jobs.Cleanup, LastRunAt: now.Add(-20 * time.Minute)})
	run(t, gdb, models.JobRun{Name: jobs.Sending, LastRunAt: now.Add(-30 * time.Second)})

	r, err := newService(gdb, false, now).Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "1.0.0" || !r.StartedAt.Equal(started) || !r.CheckedAt.Equal(now) {
		t.Fatalf("version %q, started %v, checked %v", r.Version, r.StartedAt, r.CheckedAt)
	}

	engine, err := db.Describe(t.Context(), gdb)
	if err != nil {
		t.Fatal(err)
	}
	if d := r.Database; d.State != OK || d.Engine != engine.Name || d.Version != engine.Version ||
		d.Where != "10.0.4.12" || d.Name != "billcycle" || d.Took <= 0 || len(d.Missing) != 0 || d.Problem != "" {
		t.Fatalf("database: %+v", d)
	}

	if m := r.Mail; m.State != OK || m.Held || m.FailingSince != nil || m.LastSubject != "Reset your password" ||
		m.LastSentAt == nil || !m.LastSentAt.Equal(now.Add(-time.Hour)) || m.Queued != 1 {
		t.Fatalf("mail: %+v", m)
	}

	if len(r.Workers) != 4 || r.Workers[0].Name != jobs.Reminders || r.Workers[0].Every != 24*time.Hour ||
		r.Workers[0].Count != 3 || r.Workers[1].Name != jobs.Mail || r.Workers[1].Every != 10*time.Second ||
		r.Workers[1].Count != 0 || r.Workers[2].Name != jobs.Sending || r.Workers[2].Every != time.Minute ||
		r.Workers[3].Name != jobs.Cleanup || r.Workers[3].Every != time.Hour {
		t.Fatalf("workers: %+v", r.Workers)
	}
	for _, w := range r.Workers {
		if w.State != OK || w.Late || w.LastRunAt == nil {
			t.Errorf("%s: %+v", w.Name, w)
		}
	}

	want := Environment{
		Addr: "0.0.0.0:8080", PublicURL: "https://billing.example.com", AppEnv: "production", LogFormat: "json",
		DatabaseDriver: "mysql", Database: "10.0.4.12:3306/billcycle", SecretKeySet: true,
		TrustedProxies: []string{"10.0.4.1"}, MailSender: "smtp", BillingProvider: "stripe",
	}
	if got := r.Environment; !reflect.DeepEqual(got, want) {
		t.Fatalf("environment %+v, want %+v", got, want)
	}

	// Whoever may see settings reads the report: it never holds a secret.
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"lantern-s3cret", "a key of the server's own", "quill-reader"} {
		if strings.Contains(string(b), secret) {
			t.Errorf("the report holds %q: %s", secret, b)
		}
	}
}

// A development server without SECRET_KEY seals with the published key,
// which the page says rather than "set". On SQLite the database is its file:
// Health names it, and the environment says where it is.
func TestADevelopmentEnvironment(t *testing.T) {
	gdb := openDB(t)
	s := newService(gdb, false, started)
	s.opts.Config.App.SecretKey = nil
	s.opts.Config.App.MailSender = config.MailLog
	s.opts.Config.App.BillingProvider = config.ProviderDev
	s.opts.Config.Database = config.DatabaseConfig{Driver: config.DriverSQLite, Name: "/var/lib/billcycle/billcycle.db"}
	r, err := s.Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if e := r.Environment; e.SecretKeySet || e.MailSender != "log" || e.BillingProvider != "dev" ||
		e.Database != "/var/lib/billcycle/billcycle.db" || e.DatabaseDriver != "sqlite" {
		t.Fatalf("environment: %+v", e)
	}
	if r.Database.Where != "billcycle.db" || r.Database.Name != "billcycle.db" {
		t.Fatalf("the database is at %q, named %q", r.Database.Where, r.Database.Name)
	}
}

func TestWorkersLateAndFailing(t *testing.T) {
	// The server has run for four days, longer than any worker may go
	// without running.
	now := started.Add(4 * 24 * time.Hour)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	tests := []struct {
		name    string
		runs    []models.JobRun
		started time.Time
		want    map[string]string // state by worker
		late    []string
	}{
		// Sending later looks every minute, and is late after five, as the
		// mail worker is: three of its looks would be sooner than a busy
		// minute allows. The reminders go once a day, and are late after
		// three days without.
		{"all ran lately", []models.JobRun{
			{Name: jobs.Reminders, LastRunAt: ago(71 * time.Hour)},
			{Name: jobs.Mail, LastRunAt: ago(4 * time.Minute)}, {Name: jobs.Cleanup, LastRunAt: ago(2*time.Hour + 59*time.Minute)},
			{Name: jobs.Sending, LastRunAt: ago(4 * time.Minute)},
		}, started, map[string]string{jobs.Reminders: OK, jobs.Mail: OK, jobs.Cleanup: OK, jobs.Sending: OK}, nil},
		{"none ran for too long", []models.JobRun{
			{Name: jobs.Reminders, LastRunAt: ago(72*time.Hour + time.Minute)},
			{Name: jobs.Mail, LastRunAt: ago(6 * time.Minute)}, {Name: jobs.Cleanup, LastRunAt: ago(3*time.Hour + time.Minute)},
			{Name: jobs.Sending, LastRunAt: ago(6 * time.Minute)},
		}, started, map[string]string{jobs.Reminders: Warn, jobs.Mail: Warn, jobs.Cleanup: Warn, jobs.Sending: Warn},
			[]string{jobs.Reminders, jobs.Mail, jobs.Sending, jobs.Cleanup}},
		{"none ran at all", nil, started,
			map[string]string{jobs.Reminders: Warn, jobs.Mail: Warn, jobs.Cleanup: Warn, jobs.Sending: Warn},
			[]string{jobs.Reminders, jobs.Mail, jobs.Sending, jobs.Cleanup}},
		{"the server only just started again", []models.JobRun{
			{Name: jobs.Mail, LastRunAt: ago(7 * 24 * time.Hour)},
		}, ago(time.Minute), map[string]string{jobs.Reminders: OK, jobs.Mail: OK, jobs.Cleanup: OK, jobs.Sending: OK}, nil},
		{"failing, which is worse than late", []models.JobRun{
			{Name: jobs.Reminders, LastRunAt: ago(time.Hour), FailingSince: new(ago(time.Hour)), Problem: "find the invoices to remind: the database went away"},
			{Name: jobs.Mail, LastRunAt: ago(time.Hour), FailingSince: new(ago(2 * time.Hour)), Problem: "could not reach mail.example.com:587: it did not answer in time"},
			{Name: jobs.Sending, LastRunAt: ago(time.Minute), FailingSince: new(ago(3 * time.Minute)), Problem: "read the scheduled sends: the database went away"},
		}, started, map[string]string{jobs.Reminders: Danger, jobs.Mail: Danger, jobs.Cleanup: Warn, jobs.Sending: Danger},
			[]string{jobs.Mail, jobs.Cleanup}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			for _, r := range tt.runs {
				run(t, gdb, r)
			}
			s := newService(gdb, false, now)
			s.opts.StartedAt = tt.started
			r, err := s.Report(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var late []string
			for _, w := range r.Workers {
				if w.State != tt.want[w.Name] {
					t.Errorf("%s is %s, want %s", w.Name, w.State, tt.want[w.Name])
				}
				if w.Late {
					late = append(late, w.Name)
				}
			}
			if !slices.Equal(late, tt.late) {
				t.Errorf("late: %v, want %v", late, tt.late)
			}
		})
	}
}

func TestDots(t *testing.T) {
	now := started.Add(time.Hour)
	failing := func(name string) models.JobRun {
		return models.JobRun{Name: name, LastRunAt: now, FailingSince: new(now.Add(-time.Minute)), Problem: "down"}
	}
	well := func(name string) models.JobRun { return models.JobRun{Name: name, LastRunAt: now} }
	tests := []struct {
		name         string
		held         bool
		runs         []models.JobRun
		mail, server string
	}{
		{"all running", false, []models.JobRun{well(jobs.Mail), well(jobs.Cleanup), well(jobs.Sending)}, OK, OK},
		{"mail held", true, []models.JobRun{well(jobs.Mail), well(jobs.Cleanup), well(jobs.Sending)}, Warn, Warn},
		{"mail failing", true, []models.JobRun{failing(jobs.Mail), well(jobs.Cleanup), well(jobs.Sending)}, Danger, Danger},
		{"the clean-up failing", false, []models.JobRun{well(jobs.Mail), failing(jobs.Cleanup), well(jobs.Sending)}, OK, Danger},
		{"sending later failing", false, []models.JobRun{well(jobs.Mail), well(jobs.Cleanup), failing(jobs.Sending)}, OK, Danger},
		{"the reminders failing", false, []models.JobRun{failing(jobs.Reminders), well(jobs.Mail), well(jobs.Cleanup),
			well(jobs.Sending)}, OK, Danger},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			for _, r := range tt.runs {
				run(t, gdb, r)
			}
			s := newService(gdb, tt.held, now)
			dots, err := s.Dots(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if dots["mail"] != tt.mail || dots["server"] != tt.server || len(dots) != 2 {
				t.Fatalf("dots %v, want mail %s and server %s", dots, tt.mail, tt.server)
			}
			// The report says the same, for the page to keep the dots current.
			r, err := s.Report(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(r.Health, dots) {
				t.Fatalf("the report's dots %v, the side nav's %v", r.Health, dots)
			}
		})
	}
}

// A database without a table this version needs is failing, and says which.
func TestADatabaseMissingATable(t *testing.T) {
	gdb := openDB(t)
	if err := gdb.Migrator().DropTable(&models.EmailAttempt{}); err != nil {
		t.Fatal(err)
	}
	r, err := newService(gdb, false, started).Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if d := r.Database; d.State != Danger || !slices.Equal(d.Missing, []string{"email_attempts"}) {
		t.Fatalf("database: %+v", d)
	}
}

// A database that does not answer is a state the page reports, with why.
func TestADatabaseThatDoesNotAnswer(t *testing.T) {
	gdb := openDB(t)
	pool, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	_ = pool.Close()
	d := newService(gdb, false, started).Database(t.Context())
	if d.State != Danger || d.Problem == "" || d.Engine != "" {
		t.Fatalf("database: %+v", d)
	}
	// The rest of the report cannot be made without it.
	if _, err := newService(gdb, false, started).Report(t.Context()); err == nil {
		t.Fatal("reported without a database")
	}
}

// A part the report is made from that cannot be read fails the report, and
// the side nav's dots, saying which: a page of guesses would say all is well.
func TestAReportThatCannotBeRead(t *testing.T) {
	report := func(ctx context.Context, s *Service) error { _, err := s.Report(ctx); return err }
	dots := func(ctx context.Context, s *Service) error { _, err := s.Dots(ctx); return err }
	tests := []struct {
		name  string
		fault testsupport.Fault
		ask   func(context.Context, *Service) error
		says  string
	}{
		{"the dots, without the workers' runs", testsupport.Fault{Op: testsupport.Query, Table: "job_runs"}, dots,
			"read the workers' runs: "},
		{"the report, without the last email sent", testsupport.Fault{Op: testsupport.Query, Table: "emails"}, report,
			"find the last email sent: "},
		{"the report, without the emails waiting", testsupport.Fault{Op: testsupport.Query, Table: "emails", After: 1}, report,
			"count the emails waiting: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			email(t, gdb, "Reset your password", models.EmailSent, new(started))
			testsupport.Fail(t, gdb, tt.fault)
			err := tt.ask(t.Context(), newService(gdb, false, started.Add(time.Hour)))
			if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), tt.says) {
				t.Fatalf("err = %v, want the database's failure, saying %q", err, tt.says)
			}
		})
	}
}

// A service given no clock goes by the database's (db.Now): a report is
// checked now.
func TestTheDatabasesClockIsTheDefault(t *testing.T) {
	gdb := openDB(t)
	s := New(gdb, jobs.New(gdb, jobs.Options{}, testsupport.Logger()), mailer(false), Options{Config: production(), StartedAt: started})
	before := time.Now()
	r, err := s.Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r.CheckedAt.Before(before) || r.CheckedAt.After(time.Now()) || r.CheckedAt.Location() != time.UTC {
		t.Fatalf("checked at %v, want now, in UTC", r.CheckedAt)
	}
}
