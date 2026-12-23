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
	"fmt"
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
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/testsupport"
)

// started is when the server in these tests started, in whole seconds, which
// every engine keeps as given.
var started = time.Date(2026, 11, 30, 2, 14, 0, 0, time.UTC)

// mailer is an outbox held or not.
type mailer bool

func (m mailer) Held() bool { return bool(m) }

// providers are the payment providers a server takes payments through, the
// card provider first, each by its name, the job its catch-up keeps its runs
// under, and whether its keys are saved, as services/payments has them.
type providers []struct {
	name, job string
	ready     bool
}

func (p providers) ProviderNames() []string {
	out := make([]string, 0, len(p))
	for _, each := range p {
		out = append(out, each.name)
	}
	return out
}

func (p providers) CatchUpJob(name string) string {
	for _, each := range p {
		if each.name == name {
			return each.job
		}
	}
	return ""
}

func (p providers) ProviderReady(name string) bool {
	for _, each := range p {
		if each.name == name {
			return each.ready
		}
	}
	return false
}

// stripeAlone is a server that takes payments through Stripe alone, its
// keys saved.
var stripeAlone = providers{{"stripe", jobs.CatchUp, true}}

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
			Version: "1.0.0", Env: config.EnvProduction, EnvBuiltIn: true, LogFormat: "json",
			PublicURL: "https://billing.example.com", AdminPublicURL: "https://admin.example.com",
			SecretKey: []byte("a key of the server's own, kept out of every answer"), MailSender: config.MailSMTP,
			BillingProvider: config.ProviderStripe,
		},
		Server: config.ServerConfig{
			Addr: "0.0.0.0:8080", AdminAddr: "10.0.4.12:8081", TrustedProxies: []string{"10.0.4.1"},
		},
		Database: config.DatabaseConfig{
			Driver: config.DriverMySQL, Host: "10.0.4.12", Name: "billcycle", User: "quill-reader", Password: "lantern-s3cret",
		},
	}
}

// newService reports on gdb at now, the server having started at started.
func newService(gdb *gorm.DB, held bool, now time.Time) *Service {
	return New(gdb, jobs.New(gdb, jobs.Options{}, testsupport.Logger()), mailer(held), Options{
		Config: production(), Providers: stripeAlone, StartedAt: started, Now: func() time.Time { return now },
		RunsAt: settings.Server{AutopayAt: "18:30"}.DailyTime,
	})
}

// event keeps a payment event from the provider called provider, received
// at received, in status, handled or not.
func event(t *testing.T, gdb *gorm.DB, provider, status string, received time.Time, handled bool) {
	t.Helper()
	var n int64
	if err := gdb.Model(&models.PaymentEvent{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	e := models.PaymentEvent{
		Provider: provider, EventID: fmt.Sprintf("evt_%d", n+1), EventType: "payment_intent.succeeded",
		Kind: "payment", OccurredAt: received, ReceivedAt: received, Payload: "{}", Status: status,
		CreatedAt: received, UpdatedAt: received,
	}
	if handled {
		e.HandledAt, e.HandledBy = new(received), "Sam Ortiz"
	}
	if err := gdb.Create(&e).Error; err != nil {
		t.Fatal(err)
	}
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
	run(t, gdb, models.JobRun{Name: jobs.Subscriptions, LastRunAt: now.Add(-4 * time.Hour), LastCount: 7})
	run(t, gdb, models.JobRun{Name: jobs.Milestones, LastRunAt: now.Add(-4 * time.Hour), LastCount: 4})
	run(t, gdb, models.JobRun{Name: jobs.Autopay, LastRunAt: now.Add(-3*time.Hour - 59*time.Minute), LastCount: 2})
	run(t, gdb, models.JobRun{Name: jobs.Reminders, LastRunAt: now.Add(-3 * time.Hour), LastCount: 3})
	run(t, gdb, models.JobRun{Name: jobs.Mail, LastRunAt: now.Add(-10 * time.Second)})
	run(t, gdb, models.JobRun{Name: jobs.Cleanup, LastRunAt: now.Add(-20 * time.Minute)})
	run(t, gdb, models.JobRun{Name: jobs.Sending, LastRunAt: now.Add(-30 * time.Second)})
	run(t, gdb, models.JobRun{Name: jobs.PaymentEvents, LastRunAt: now.Add(-15 * time.Second)})
	run(t, gdb, models.JobRun{Name: jobs.CardExpiry, LastRunAt: now.Add(-2 * time.Hour), LastCount: 1})
	run(t, gdb, models.JobRun{Name: jobs.Bounces, LastRunAt: now.Add(-3 * time.Minute), LastCount: 1})
	run(t, gdb, models.JobRun{Name: jobs.DomainCheck, LastRunAt: now.Add(-5 * time.Hour), LastCount: 1})
	event(t, gdb, "stripe", models.EventProcessed, now.Add(-90*time.Minute), false)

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

	if len(r.Events) != 1 || r.FailedEvents != 0 {
		t.Fatalf("events: %+v, %d waiting for staff", r.Events, r.FailedEvents)
	}
	if e := r.Events[0]; e.State != OK || e.Provider != "stripe" || e.LastAt == nil ||
		!e.LastAt.Equal(now.Add(-90*time.Minute)) || e.Failed != 0 || e.CatchUpFailingSince != nil {
		t.Fatalf("events: %+v", e)
	}

	// Each worker in the page's order, how often it runs, at what time one
	// that runs once a day does, and how many things the last run that did
	// its work did.
	workers := []struct {
		name  string
		every time.Duration
		at    string
		count int
	}{
		{jobs.Subscriptions, 24 * time.Hour, "06:00", 7}, {jobs.Milestones, 24 * time.Hour, "06:00", 4},
		{jobs.Autopay, 24 * time.Hour, "18:30", 2}, {jobs.Reminders, 24 * time.Hour, "07:00", 3},
		{jobs.Mail, 10 * time.Second, "", 0}, {jobs.Bounces, 5 * time.Minute, "", 1},
		{jobs.DomainCheck, 24 * time.Hour, "06:00", 1}, {jobs.PaymentEvents, 15 * time.Second, "", 0},
		{jobs.CardExpiry, 24 * time.Hour, "09:00", 1}, {jobs.Sending, time.Minute, "", 0}, {jobs.Cleanup, time.Hour, "", 0},
	}
	if len(r.Workers) != len(workers) {
		t.Fatalf("workers: %+v", r.Workers)
	}
	for i, want := range workers {
		if w := r.Workers[i]; w.Name != want.name || w.Every != want.every || w.At != want.at || w.Count != want.count {
			t.Errorf("worker %d is %s, every %v at %q, counting %d; want %+v", i, w.Name, w.Every, w.At, w.Count, want)
		}
	}
	for _, w := range r.Workers {
		if w.State != OK || w.Late || w.LastRunAt == nil {
			t.Errorf("%s: %+v", w.Name, w)
		}
	}

	want := Environment{
		Addr: "0.0.0.0:8080", PublicURL: "https://billing.example.com", AppEnv: "production", AppEnvBuiltIn: true,
		LogFormat: "json",
		AdminAddr: "10.0.4.12:8081", AdminURL: "https://admin.example.com",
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
		// minute allows. The subscriptions' runs, the milestones' drafts,
		// the reminders, card expiry and the domain check go once a day,
		// and are late after three days without. Bounced email is read every
		// five minutes, and is late after a quarter of an hour.
		{"all ran lately", []models.JobRun{
			{Name: jobs.Subscriptions, LastRunAt: ago(71 * time.Hour)}, {Name: jobs.Reminders, LastRunAt: ago(71 * time.Hour)},
			{Name: jobs.Milestones, LastRunAt: ago(71 * time.Hour)}, {Name: jobs.Autopay, LastRunAt: ago(71 * time.Hour)},
			{Name: jobs.Mail, LastRunAt: ago(4 * time.Minute)}, {Name: jobs.Cleanup, LastRunAt: ago(2*time.Hour + 59*time.Minute)},
			{Name: jobs.Sending, LastRunAt: ago(4 * time.Minute)}, {Name: jobs.PaymentEvents, LastRunAt: ago(4 * time.Minute)},
			{Name: jobs.CardExpiry, LastRunAt: ago(71 * time.Hour)}, {Name: jobs.DomainCheck, LastRunAt: ago(71 * time.Hour)},
			{Name: jobs.Bounces, LastRunAt: ago(14 * time.Minute)},
		}, started, map[string]string{
			jobs.Subscriptions: OK, jobs.Reminders: OK, jobs.Mail: OK, jobs.PaymentEvents: OK, jobs.Cleanup: OK,
			jobs.Sending: OK, jobs.CardExpiry: OK, jobs.Autopay: OK, jobs.Milestones: OK, jobs.DomainCheck: OK,
			jobs.Bounces: OK,
		}, nil},
		{"none ran for too long", []models.JobRun{
			{Name: jobs.Subscriptions, LastRunAt: ago(72*time.Hour + time.Minute)},
			{Name: jobs.Milestones, LastRunAt: ago(72*time.Hour + time.Minute)},
			{Name: jobs.Autopay, LastRunAt: ago(72*time.Hour + time.Minute)},
			{Name: jobs.Reminders, LastRunAt: ago(72*time.Hour + time.Minute)},
			{Name: jobs.Mail, LastRunAt: ago(6 * time.Minute)}, {Name: jobs.Cleanup, LastRunAt: ago(3*time.Hour + time.Minute)},
			{Name: jobs.Sending, LastRunAt: ago(6 * time.Minute)}, {Name: jobs.PaymentEvents, LastRunAt: ago(6 * time.Minute)},
			{Name: jobs.CardExpiry, LastRunAt: ago(72*time.Hour + time.Minute)},
			{Name: jobs.DomainCheck, LastRunAt: ago(72*time.Hour + time.Minute)},
			{Name: jobs.Bounces, LastRunAt: ago(16 * time.Minute)},
		}, started, map[string]string{
			jobs.Subscriptions: Warn, jobs.Reminders: Warn, jobs.Mail: Warn, jobs.PaymentEvents: Warn, jobs.Cleanup: Warn,
			jobs.Sending: Warn, jobs.CardExpiry: Warn, jobs.Autopay: Warn, jobs.Milestones: Warn, jobs.DomainCheck: Warn,
			jobs.Bounces: Warn,
		}, []string{
			jobs.Subscriptions, jobs.Milestones, jobs.Autopay, jobs.Reminders, jobs.Mail, jobs.Bounces, jobs.DomainCheck,
			jobs.PaymentEvents, jobs.CardExpiry, jobs.Sending, jobs.Cleanup,
		}},
		{"none ran at all", nil, started, map[string]string{
			jobs.Subscriptions: Warn, jobs.Reminders: Warn, jobs.Mail: Warn, jobs.PaymentEvents: Warn, jobs.Cleanup: Warn,
			jobs.Sending: Warn, jobs.CardExpiry: Warn, jobs.Autopay: Warn, jobs.Milestones: Warn, jobs.DomainCheck: Warn,
			jobs.Bounces: Warn,
		}, []string{
			jobs.Subscriptions, jobs.Milestones, jobs.Autopay, jobs.Reminders, jobs.Mail, jobs.Bounces, jobs.DomainCheck,
			jobs.PaymentEvents, jobs.CardExpiry, jobs.Sending, jobs.Cleanup,
		}},
		{"the server only just started again", []models.JobRun{
			{Name: jobs.Mail, LastRunAt: ago(7 * 24 * time.Hour)},
		}, ago(time.Minute), map[string]string{
			jobs.Subscriptions: OK, jobs.Reminders: OK, jobs.Mail: OK, jobs.PaymentEvents: OK, jobs.Cleanup: OK,
			jobs.Sending: OK, jobs.CardExpiry: OK, jobs.Autopay: OK, jobs.Milestones: OK, jobs.DomainCheck: OK,
			jobs.Bounces: OK,
		}, nil},
		{"failing, which is worse than late", []models.JobRun{
			{Name: jobs.Subscriptions, LastRunAt: ago(time.Minute), FailingSince: new(ago(time.Hour)), Problem: "find the subscriptions due to run: the database went away"},
			{Name: jobs.Milestones, LastRunAt: ago(time.Minute), FailingSince: new(ago(time.Hour)), Problem: "find the milestones due: the database went away"},
			{Name: jobs.Reminders, LastRunAt: ago(time.Hour), FailingSince: new(ago(time.Hour)), Problem: "find the invoices to remind: the database went away"},
			{Name: jobs.Mail, LastRunAt: ago(time.Hour), FailingSince: new(ago(2 * time.Hour)), Problem: "could not reach mail.example.com:587: it did not answer in time"},
			{Name: jobs.Sending, LastRunAt: ago(time.Minute), FailingSince: new(ago(3 * time.Minute)), Problem: "read the scheduled sends: the database went away"},
			{Name: jobs.PaymentEvents, LastRunAt: ago(time.Minute), FailingSince: new(ago(time.Minute)), Problem: "read the payment events waiting: the database went away"},
			{Name: jobs.CardExpiry, LastRunAt: ago(time.Minute), FailingSince: new(ago(time.Hour)), Problem: "list the saved cards that expire: the database went away"},
			{
				Name: jobs.Autopay, LastRunAt: ago(time.Minute), FailingSince: new(ago(time.Hour)),
				Problem: "find the invoices autopay charges: the database went away",
			},
			{
				Name: jobs.DomainCheck, LastRunAt: ago(time.Minute), FailingSince: new(ago(time.Hour)),
				Problem: "SPF could not be looked up: lookup example.com on 192.0.2.53:53: i/o timeout",
			},
			{
				Name: jobs.Bounces, LastRunAt: ago(time.Minute), FailingSince: new(ago(time.Hour)),
				Problem: "imap.example.com:993 refused the sign-in: NO [AUTHENTICATIONFAILED] Invalid credentials",
			},
		}, started, map[string]string{
			jobs.Subscriptions: Danger, jobs.Reminders: Danger, jobs.Mail: Danger, jobs.PaymentEvents: Danger,
			jobs.Cleanup: Warn, jobs.Sending: Danger, jobs.CardExpiry: Danger, jobs.Autopay: Danger,
			jobs.Milestones: Danger, jobs.DomainCheck: Danger, jobs.Bounces: Danger,
		}, []string{jobs.Mail, jobs.Cleanup}},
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

// A worker with nothing to do as the settings stand is not listed, and what
// it last ran into is no trouble of the server's.
func TestAWorkerThatIsOff(t *testing.T) {
	gdb := openDB(t)
	now := started.Add(48 * time.Hour)
	for _, sched := range Workers {
		r := models.JobRun{Name: sched.Name, LastRunAt: now}
		if sched.Name == jobs.Bounces {
			r.FailingSince, r.Problem = new(now.Add(-time.Hour)), "down"
		}
		run(t, gdb, r)
	}
	s := newService(gdb, false, now)
	for _, off := range []bool{false, true} {
		s.opts.Off = func(name string) bool { return off && name == jobs.Bounces }
		r, err := s.Report(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if listed := slices.ContainsFunc(r.Workers, func(w Worker) bool { return w.Name == jobs.Bounces }); listed == off {
			t.Errorf("off %t, listed %t", off, listed)
		}
		if want := len(Workers); !off && len(r.Workers) != want || off && len(r.Workers) != want-1 {
			t.Errorf("off %t: %d workers", off, len(r.Workers))
		}
		dots, err := s.Dots(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{false: Danger, true: OK}[off]; dots["server"] != want {
			t.Errorf("off %t: the server's dot is %q, want %q", off, dots["server"], want)
		}
	}
}

func TestDots(t *testing.T) {
	now := started.Add(time.Hour)
	failing := func(name string) models.JobRun {
		return models.JobRun{Name: name, LastRunAt: now, FailingSince: new(now.Add(-time.Minute)), Problem: "down"}
	}
	well := func(name string) models.JobRun { return models.JobRun{Name: name, LastRunAt: now} }
	// all is every worker running well, but for those given.
	all := func(but ...models.JobRun) []models.JobRun {
		out := []models.JobRun{well(jobs.Mail), well(jobs.Bounces), well(jobs.Cleanup), well(jobs.Sending),
			well(jobs.PaymentEvents)}
		for _, b := range but {
			out = slices.DeleteFunc(out, func(r models.JobRun) bool { return r.Name == b.Name })
			out = append(out, b)
		}
		return out
	}
	// The payment events worker is the server's, as it does the events of
	// every provider; Payments is how each provider's own stand, its catch-up
	// among them.
	tests := []struct {
		name                   string
		held                   bool
		runs                   []models.JobRun
		payments, mail, server string
	}{
		{"all running", false, all(), OK, OK, OK},
		{"mail held", true, all(), OK, Warn, Warn},
		{"mail failing", true, all(failing(jobs.Mail)), OK, Danger, Danger},
		{"the clean-up failing", false, all(failing(jobs.Cleanup)), OK, OK, Danger},
		{"sending later failing", false, all(failing(jobs.Sending)), OK, OK, Danger},
		{"the reminders failing", false, all(failing(jobs.Reminders)), OK, OK, Danger},
		{"the payment events failing", false, all(failing(jobs.PaymentEvents)), OK, OK, Danger},
		{"the catch-up failing", false, all(failing(jobs.CatchUp)), Warn, OK, Warn},
		{"the catch-up on PayPal failing", false, all(failing(jobs.CatchUpPayPal)), Warn, OK, Warn},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			for _, r := range tt.runs {
				run(t, gdb, r)
			}
			// The server takes payments through Stripe and PayPal, each
			// caught up on under a job of its own.
			s := newService(gdb, tt.held, now)
			s.opts.Providers = providers{{"stripe", jobs.CatchUp, true}, {"paypal", jobs.CatchUpPayPal, true}}
			dots, err := s.Dots(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if dots["payments"] != tt.payments || dots["mail"] != tt.mail || dots["server"] != tt.server ||
				len(dots) != 3 {
				t.Fatalf("dots %v, want payments %s, mail %s and server %s", dots, tt.payments, tt.mail, tt.server)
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

// directoryAt is a directory that does as h says, or is off; it remembers
// whether it was last asked afresh.
type directoryAt struct {
	h     *staff.DirectoryHealth
	fresh bool
}

func (d *directoryAt) DirectoryHealth(_ context.Context, fresh bool) (staff.DirectoryHealth, bool) {
	d.fresh = fresh
	if d.h == nil {
		return staff.DirectoryHealth{}, false
	}
	return *d.h, true
}

// The directory, while it is on, has a dot beside Staff sign-in and a row
// of Health, and Server's dot takes it too: fine while the first server
// answers, a look needed while a backup answers in its place, failing while
// none does or the settings cannot be used. The side nav takes what the
// directory last said; Check now asks it afresh.
func TestTheDirectorysDot(t *testing.T) {
	answered := directory.Health{Server: "ldaps://dc1.example.com", Took: 84 * time.Millisecond}
	gone := directory.Step{Name: "reach", Server: "ldaps://dc1.example.com", State: directory.Failed,
		Why: directory.NotAnswering, Detail: "connection refused"}
	tests := []struct {
		name  string
		h     *staff.DirectoryHealth
		state string
	}{
		{"off", nil, ""},
		{"answering", &staff.DirectoryHealth{Health: answered}, OK},
		{"a backup answering", &staff.DirectoryHealth{Health: directory.Health{
			Server: "ldaps://dc2.example.com", Took: time.Millisecond, Failed: directory.Trial{gone},
		}}, Warn},
		{"none answering", &staff.DirectoryHealth{Health: directory.Health{Failed: directory.Trial{gone}}}, Danger},
		{"settings that cannot work", &staff.DirectoryHealth{Unusable: "no server"}, Danger},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newService(openDB(t), false, started.Add(time.Minute))
			d := &directoryAt{h: tt.h}
			s.opts.Directory = d
			dots, err := s.Dots(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			server := OK
			if tt.state != "" {
				server = tt.state
			}
			if dots["signin"] != tt.state || dots["server"] != server || d.fresh {
				t.Fatalf("dots %v, asked afresh %v", dots, d.fresh)
			}
			r, err := s.Report(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if !d.fresh || !maps.Equal(r.Health, dots) {
				t.Fatalf("the report's dots %v, asked afresh %v", r.Health, d.fresh)
			}
			if tt.h == nil {
				if r.Directory != nil {
					t.Fatalf("a directory that is off has a row: %+v", r.Directory)
				}
				return
			}
			if r.Directory == nil || r.Directory.State != tt.state || r.Directory.Server != tt.h.Server {
				t.Fatalf("the directory's row %+v", r.Directory)
			}
		})
	}
}

// The payment events are each provider's: when its last came, and how many
// ran out of tries and wait for staff, which the payment events worker needs
// a look for, as does the provider while the catch-up on it cannot ask it for
// its events. Events handled, or another provider's, are not its: a provider
// the server no longer takes payments through has no row, though its events
// waiting still need the worker's look. With no provider taking payments,
// Health has no row for one; with two, each has its own. The side nav's
// Payments dot is how those with their keys stand, and there is none while
// no provider has them.
func TestThePaymentEvents(t *testing.T) {
	now := started.Add(time.Hour)
	withPayPal := providers{{"stripe", jobs.CatchUp, true}, {"paypal", jobs.CatchUpPayPal, true}}
	const unavailable = "could not ask the payment provider for its events: payments are not available"
	for _, tt := range []struct {
		name      string
		providers Providers
		events    func(t *testing.T, gdb *gorm.DB)
		catchUp   *models.JobRun
		want      []Events
		failed    int64
		worker    string
		dot       string // the side nav's beside Payments; "" for none
	}{
		{"none yet", stripeAlone, func(*testing.T, *gorm.DB) {}, nil,
			[]Events{{State: OK, Provider: "stripe", Ready: true}}, 0, OK, OK},
		{"processed", stripeAlone, func(t *testing.T, gdb *gorm.DB) {
			event(t, gdb, "stripe", models.EventFailed, now.Add(-3*time.Hour), true)
			event(t, gdb, "stripe", models.EventProcessed, now.Add(-2*time.Hour), false)
			event(t, gdb, "stripe", models.EventIgnored, now.Add(-time.Hour), false)
			event(t, gdb, "dev", models.EventProcessed, now.Add(-time.Minute), false)
		}, nil, []Events{{State: OK, Provider: "stripe", Ready: true, LastAt: new(now.Add(-time.Hour))}}, 0, OK, OK},
		{"one waiting for staff", stripeAlone, func(t *testing.T, gdb *gorm.DB) {
			event(t, gdb, "stripe", models.EventFailed, now.Add(-time.Hour), false)
			event(t, gdb, "stripe", models.EventPending, now.Add(-time.Minute), false)
		}, nil, []Events{{
			State: Warn, Provider: "stripe", Ready: true, LastAt: new(now.Add(-time.Minute)), Failed: 1,
		}}, 1, Warn, Warn},
		{"one of a provider gone waiting for staff", stripeAlone, func(t *testing.T, gdb *gorm.DB) {
			event(t, gdb, "dev", models.EventFailed, now.Add(-time.Hour), false)
		}, nil, []Events{{State: OK, Provider: "stripe", Ready: true}}, 1, Warn, OK},
		{"the catch-up failing", stripeAlone, func(*testing.T, *gorm.DB) {}, &models.JobRun{
			Name: jobs.CatchUp, LastRunAt: now, FailingSince: new(now.Add(-time.Hour)), Problem: unavailable,
		}, []Events{{
			State: Warn, Provider: "stripe", Ready: true,
			CatchUpFailingSince: new(now.Add(-time.Hour)), CatchUpProblem: unavailable,
		}}, 0, OK, Warn},
		{"side by side", withPayPal, func(t *testing.T, gdb *gorm.DB) {
			event(t, gdb, "stripe", models.EventProcessed, now.Add(-2*time.Hour), false)
			event(t, gdb, "paypal", models.EventFailed, now.Add(-time.Hour), false)
			event(t, gdb, "paypal", models.EventFailed, now.Add(-30*time.Minute), false)
		}, &models.JobRun{
			Name: jobs.CatchUpPayPal, LastRunAt: now, FailingSince: new(now.Add(-time.Hour)), Problem: unavailable,
		}, []Events{
			{State: OK, Provider: "stripe", Ready: true, LastAt: new(now.Add(-2 * time.Hour))},
			{
				State: Warn, Provider: "paypal", Ready: true, LastAt: new(now.Add(-30 * time.Minute)), Failed: 2,
				CatchUpFailingSince: new(now.Add(-time.Hour)), CatchUpProblem: unavailable,
			},
		}, 2, Warn, Warn},
		// A provider without its keys still has its row on Health, and
		// what waits of its own still needs the worker's look; but it takes
		// no payments, so Payments is how the others stand.
		{"side by side, PayPal without its keys", providers{
			{"stripe", jobs.CatchUp, true}, {"paypal", jobs.CatchUpPayPal, false},
		}, func(t *testing.T, gdb *gorm.DB) {
			event(t, gdb, "paypal", models.EventFailed, now.Add(-time.Hour), false)
		}, nil, []Events{
			{State: OK, Provider: "stripe", Ready: true},
			{State: Warn, Provider: "paypal", LastAt: new(now.Add(-time.Hour)), Failed: 1},
		}, 1, Warn, OK},
		{"no provider with its keys", providers{{"stripe", jobs.CatchUp, false}}, func(t *testing.T, gdb *gorm.DB) {
			event(t, gdb, "stripe", models.EventFailed, now.Add(-time.Hour), false)
		}, nil, []Events{{State: Warn, Provider: "stripe", LastAt: new(now.Add(-time.Hour)), Failed: 1}}, 1, Warn, ""},
		{"no provider", nil, func(t *testing.T, gdb *gorm.DB) {
			event(t, gdb, "stripe", models.EventProcessed, now.Add(-time.Hour), false)
		}, nil, nil, 0, OK, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			tt.events(t, gdb)
			run(t, gdb, models.JobRun{Name: jobs.PaymentEvents, LastRunAt: now})
			if tt.catchUp != nil {
				run(t, gdb, *tt.catchUp)
			}
			s := newService(gdb, false, now)
			s.opts.Providers = tt.providers
			r, err := s.Report(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Events) != len(tt.want) || r.FailedEvents != tt.failed {
				t.Fatalf("events %+v, %d waiting for staff; want %+v, %d", r.Events, r.FailedEvents, tt.want, tt.failed)
			}
			for i, got := range r.Events {
				want := tt.want[i]
				if got.State != want.State || got.Provider != want.Provider || got.Ready != want.Ready ||
					got.Failed != want.Failed || !sameTime(got.LastAt, want.LastAt) ||
					!sameTime(got.CatchUpFailingSince, want.CatchUpFailingSince) ||
					got.CatchUpProblem != want.CatchUpProblem {
					t.Errorf("events %+v, want %+v", got, want)
				}
			}
			i := slices.IndexFunc(r.Workers, func(w Worker) bool { return w.Name == jobs.PaymentEvents })
			if i < 0 || r.Workers[i].State != tt.worker {
				t.Errorf("the workers are %+v, the payment events' want %s", r.Workers, tt.worker)
			}
			if dot, ok := r.Health["payments"]; dot != tt.dot || ok != (tt.dot != "") {
				t.Errorf("the dots are %v, Payments' want %q", r.Health, tt.dot)
			}
		})
	}
}

// sameTime is whether a and b are the same moment, or both none.
func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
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

// A database that answers, but cannot say which tables it holds, is failing
// for that, and is not said to lack them all.
func TestADatabaseThatCannotSayWhatItHolds(t *testing.T) {
	gdb := openDB(t)
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Row, SQL: "AS t,"})
	r, err := newService(gdb, false, started).Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if d := r.Database; d.State != Danger || !strings.Contains(d.Problem, "read the database's tables") || d.Missing != nil {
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
		{"the dots, without the payment events", testsupport.Fault{Op: testsupport.Query, Table: "payment_events"}, dots,
			"count the payment events waiting for staff: "},
		{"the report, without the payment events", testsupport.Fault{Op: testsupport.Query, Table: "payment_events"}, report,
			"count the payment events waiting for staff: "},
		{"the report, without the last payment event", testsupport.Fault{Op: testsupport.Query, Table: "payment_events", After: 1},
			report, "find the last payment event: "},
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

// nextTry is when autopay next tries a charge, or the trouble in finding it,
// as services/payments says it.
type nextTry struct {
	day string
	err error
}

func (n nextTry) NextTry(context.Context) (string, error) { return n.day, n.err }

// Autopay's row says the day autopay next tries a charge, and no other row
// says one; a report told nothing of autopay says none. A day that cannot be
// found fails the report, but not the side nav's dots, which do not ask it.
func TestAutopaysNextTry(t *testing.T) {
	trouble := errors.New("the invoices could not be read")
	tests := []struct {
		name    string
		autopay Autopay
		want    string
		err     error
	}{
		{"a day to come", nextTry{day: "2026-12-14"}, "2026-12-14", nil},
		{"none to come", nextTry{}, "", nil},
		{"nothing told of autopay", nil, "", nil},
		{"a day that cannot be found", nextTry{err: trouble}, "", trouble},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			s := New(gdb, jobs.New(gdb, jobs.Options{}, testsupport.Logger()), mailer(false), Options{
				Config: production(), Providers: stripeAlone, Autopay: tt.autopay, StartedAt: started,
				Now: func() time.Time { return started },
			})
			if _, err := s.Dots(t.Context()); err != nil {
				t.Fatalf("dots: %v", err)
			}
			r, err := s.Report(t.Context())
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
			if err != nil {
				return
			}
			for _, w := range r.Workers {
				want := ""
				if w.Name == jobs.Autopay {
					want = tt.want
				}
				if w.Next != want {
					t.Errorf("%s's next: %q, want %q", w.Name, w.Next, want)
				}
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
