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
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/testsupport"
)

type serverBody struct {
	Version   string    `json:"version"`
	StartedAt time.Time `json:"started_at"`
	CheckedAt time.Time `json:"checked_at"`
	Database  struct {
		State   string   `json:"state"`
		Engine  string   `json:"engine"`
		Version string   `json:"version"`
		Where   string   `json:"where"`
		Missing []string `json:"missing"`
		Problem string   `json:"problem"`
	} `json:"database"`
	Mail struct {
		State        string     `json:"state"`
		Held         bool       `json:"held"`
		FailingSince *time.Time `json:"failing_since"`
		Problem      string     `json:"problem"`
		LastSentAt   *time.Time `json:"last_sent_at"`
		Queued       int64      `json:"queued"`
	} `json:"mail"`
	Events []struct {
		State               string     `json:"state"`
		Provider            string     `json:"provider"`
		LastAt              *time.Time `json:"last_at"`
		Failed              int64      `json:"failed"`
		CatchUpFailingSince *time.Time `json:"catch_up_failing_since"`
		CatchUpProblem      string     `json:"catch_up_problem"`
	} `json:"events"`
	FailedEvents int64 `json:"failed_events"`
	Workers      []struct {
		Name         string     `json:"name"`
		EverySeconds int64      `json:"every_seconds"`
		RunsAt       *string    `json:"runs_at"`
		State        string     `json:"state"`
		LastRunAt    *time.Time `json:"last_run_at"`
		FailingSince *time.Time `json:"failing_since"`
		Problem      string     `json:"problem"`
		Late         bool       `json:"late"`
		Count        int        `json:"count"`
		NextOn       *string    `json:"next_on"`
	} `json:"workers"`
	Environment struct {
		Addr            string   `json:"addr"`
		PublicURL       string   `json:"public_url"`
		AdminAddr       string   `json:"admin_addr"`
		AdminURL        string   `json:"admin_url"`
		AppEnv          string   `json:"app_env"`
		AppEnvBuiltIn   bool     `json:"app_env_built_in"`
		LogFormat       string   `json:"log_format"`
		DatabaseDriver  string   `json:"database_driver"`
		Database        string   `json:"database"`
		SecretKeySet    bool     `json:"secret_key_set"`
		TrustedProxies  []string `json:"trusted_proxies"`
		MailSender      string   `json:"mail_sender"`
		BillingProvider string   `json:"billing_provider"`
	} `json:"environment"`
	Health map[string]string `json:"health"`
}

// Settings › Server's report is for whoever may see settings, and holds no
// secret: neither the secret key nor the database's user and password.
func TestTheServerReport(t *testing.T) {
	a := newAPIFor(t, config.Config{
		App: config.AppConfig{
			Version: "1.0.0", Env: config.EnvProduction, EnvBuiltIn: true, LogFormat: "json",
			PublicURL: "http://localhost:8080", MailSender: config.MailSMTP, BillingProvider: config.ProviderStripe,
			SecretKey: []byte("a key of the server's own, kept out of every answer"),
		},
		Server: config.ServerConfig{Addr: "0.0.0.0:8080", TrustedProxies: []string{"10.0.4.1"}},
		Database: config.DatabaseConfig{
			Driver: config.DriverMySQL, Host: "10.0.4.12", Name: "billcycle", User: "quill-reader", Password: "lantern-s3cret",
		},
	})
	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	a.member("pat", "Pat Lee", models.RoleStaff, patPassword)
	a.runs.Failed(t.Context(), jobs.Mail, errors.New("could not reach mail.example.com:587: it did not answer in time"))
	a.runs.Done(t.Context(), jobs.Cleanup)
	a.runs.Counted(t.Context(), jobs.Reminders, 3)
	a.runs.Counted(t.Context(), jobs.Milestones, 2)
	a.runs.Failed(t.Context(), jobs.CatchUp, errors.New("could not ask the payment provider for its events: it did not answer"))
	path := "/api/v1/admin/server"

	rec := a.do(request{method: http.MethodGet, path: path, cookie: a.signIn("kim", kimPassword, computerUA)})
	expect(t, rec, http.StatusOK, "")
	r := decode[serverBody](t, rec)
	if r.Version != "1.0.0" || r.StartedAt.IsZero() || r.CheckedAt.Before(r.StartedAt) {
		t.Fatalf("version %q, started %v, checked %v", r.Version, r.StartedAt, r.CheckedAt)
	}
	if d := r.Database; d.State != "ok" || d.Engine == "" || d.Version == "" || d.Where != "10.0.4.12" ||
		d.Missing == nil || len(d.Missing) != 0 || d.Problem != "" {
		t.Fatalf("database: %+v", d)
	}
	if m := r.Mail; m.State != "danger" || !m.Held || m.FailingSince == nil || !strings.Contains(m.Problem, "did not answer") ||
		m.LastSentAt != nil || m.Queued != 0 {
		t.Fatalf("mail: %+v", m)
	}
	// Each provider's events have a row of Health, Stripe's catch-up's
	// trouble on its own, and PayPal's, with no keys to catch up with, well.
	if len(r.Events) != 2 || r.FailedEvents != 0 {
		t.Fatalf("events: %+v, %d waiting for staff", r.Events, r.FailedEvents)
	}
	if e := r.Events[0]; e.State != "warn" || e.Provider != "stripe" || e.LastAt != nil || e.Failed != 0 ||
		e.CatchUpFailingSince == nil || !strings.Contains(e.CatchUpProblem, "did not answer") {
		t.Fatalf("events: %+v", e)
	}
	if e := r.Events[1]; e.State != "ok" || e.Provider != "paypal" || e.LastAt != nil || e.Failed != 0 ||
		e.CatchUpFailingSince != nil || e.CatchUpProblem != "" {
		t.Fatalf("PayPal's events: %+v", e)
	}
	if len(r.Workers) != 10 {
		t.Fatalf("workers: %+v", r.Workers)
	}
	// The subscriptions' runs have not gone yet on a server that has only
	// just started, which is not late either.
	if w := r.Workers[0]; w.Name != "subscriptions" || w.EverySeconds != 86400 || w.State != "ok" ||
		w.RunsAt == nil || *w.RunsAt != "06:00" || w.LastRunAt != nil || w.Late {
		t.Fatalf("the subscriptions' runs: %+v", w)
	}
	// The milestones' drafts, made at the same hour, say how many it made.
	if w := r.Workers[1]; w.Name != "milestones" || w.EverySeconds != 86400 || w.State != "ok" ||
		w.LastRunAt == nil || w.Late || w.Count != 2 {
		t.Fatalf("the milestones' drafts: %+v", w)
	}
	// Autopay's charges, an hour after them, have not gone yet either, and
	// with no invoice on autopay, none is to come.
	if w := r.Workers[2]; w.Name != "autopay" || w.EverySeconds != 86400 || w.State != "ok" || w.LastRunAt != nil ||
		w.Late || w.NextOn != nil {
		t.Fatalf("autopay's charges: %+v", w)
	}
	r.Workers = r.Workers[3:]
	if w := r.Workers[0]; w.Name != "reminders" || w.EverySeconds != 86400 || w.State != "ok" || w.LastRunAt == nil ||
		w.Count != 3 {
		t.Fatalf("the reminders: %+v", w)
	}
	if w := r.Workers[1]; w.Name != "mail" || w.EverySeconds != 10 || w.RunsAt != nil || w.State != "danger" || w.FailingSince == nil ||
		w.LastRunAt == nil || w.Late || w.Count != 0 {
		t.Fatalf("the mail worker: %+v", w)
	}
	// Neither the domain check, the payment events, card expiry nor sending
	// later has looked yet on a server that has only just started, which is
	// not late.
	if w := r.Workers[2]; w.Name != "domain_check" || w.EverySeconds != 86400 || w.State != "ok" ||
		w.LastRunAt != nil || w.Late {
		t.Fatalf("the domain check: %+v", w)
	}
	if w := r.Workers[3]; w.Name != "payment_events" || w.EverySeconds != 15 || w.State != "ok" || w.LastRunAt != nil ||
		w.Late {
		t.Fatalf("the payment events: %+v", w)
	}
	if w := r.Workers[4]; w.Name != "card_expiry" || w.EverySeconds != 86400 || w.State != "ok" || w.LastRunAt != nil ||
		w.Late {
		t.Fatalf("card expiry: %+v", w)
	}
	if w := r.Workers[5]; w.Name != "sending" || w.EverySeconds != 60 || w.State != "ok" || w.LastRunAt != nil || w.Late {
		t.Fatalf("sending later: %+v", w)
	}
	if w := r.Workers[6]; w.Name != "cleanup" || w.EverySeconds != 3600 || w.State != "ok" || w.Problem != "" {
		t.Fatalf("the clean-up: %+v", w)
	}
	if e := r.Environment; e.Addr != "0.0.0.0:8080" || e.PublicURL != "http://localhost:8080" || e.AppEnv != "production" ||
		!e.AppEnvBuiltIn || e.LogFormat != "json" || e.DatabaseDriver != "mysql" || e.Database != "10.0.4.12:3306/billcycle" ||
		!e.SecretKeySet || !slices.Equal(e.TrustedProxies, []string{"10.0.4.1"}) || e.MailSender != "smtp" ||
		e.BillingProvider != "stripe" {
		t.Fatalf("environment: %+v", e)
	}
	if r.Health["mail"] != "danger" || r.Health["server"] != "danger" {
		t.Fatalf("dots: %v", r.Health)
	}
	for _, secret := range []string{"lantern-s3cret", "quill-reader", "a key of the server's own"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("the report holds %q", secret)
		}
	}

	// Staff may not see settings, and nobody signed in may not either.
	expect(t, a.do(request{method: http.MethodGet, path: path, cookie: a.signIn("pat", patPassword, computerUA)}),
		http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodGet, path: path}), http.StatusUnauthorized, "unauthorized")
}

// Autopay's row says the day it next tries a charge, for each of the other
// workers' rows nothing.
func TestTheServerReportSaysAutopaysNextTry(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	a.kestrelAutopaysWith(t, cardShort)
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", sent.Number).Updates(map[string]any{
		"autopay_state": models.AutopayWaiting, "autopay_on": "2030-01-02",
	}).Error; err != nil {
		t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/server", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	for _, w := range decode[serverBody](t, rec).Workers {
		want := ""
		if w.Name == "autopay" {
			want = "2030-01-02"
		}
		if got := w.NextOn; (got == nil) != (want == "") || (got != nil && *got != want) {
			t.Errorf("%s's next: %v, want %q", w.Name, got, want)
		}
	}
}

// The report is made whole or not at all: how the workers last fared and
// what mail has sent are read from the database, and a database that fails
// those reads answers 500 rather than a report that says all is well. (One
// that does not answer the report's ping is a state the report gives.)
func TestTheServerReportWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	kim := a.signIn("kim", kimPassword, computerUA)
	tests := []struct {
		name  string
		fault testsupport.Fault
	}{
		{"the workers' runs", testsupport.Fault{Op: testsupport.Query, Table: "job_runs"}},
		{"the last email sent", testsupport.Fault{Op: testsupport.Query, Table: "emails"}},
		{"the emails waiting", testsupport.Fault{Op: testsupport.Query, Table: "emails", After: 1}},
		{"the payment events", testsupport.Fault{Op: testsupport.Query, Table: "payment_events"}},
		{"autopay's next try", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/server", cookie: kim}))
		})
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/server", cookie: kim}), http.StatusOK, "")
}
