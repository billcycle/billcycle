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

// Package server is Settings › Server's report: whether the database, mail
// and the directory answer, how each worker last fared, and what the
// server's environment set. The log level, the one setting the page holds, is saved with the rest
// of the settings (api/v1/admin/settings).
package server

import (
	"time"

	"github.com/billcycle/billcycle/services/status"
)

// Handler serves the report.
type Handler struct {
	status *status.Service
}

// NewHandler returns the handler.
func NewHandler(s *status.Service) *Handler {
	return &Handler{status: s}
}

// serverResponse is how the server stands. Each state is "ok", "warn" (it
// needs a look) or "danger" (it is failing), which admin draws as a dot and
// a word.
type serverResponse struct {
	// Version is BillCycle's, and StartedAt when this server started.
	Version   string    `json:"version"`
	StartedAt time.Time `json:"started_at"`
	// CheckedAt is when each part was asked.
	CheckedAt time.Time        `json:"checked_at"`
	Database  databaseResponse `json:"database"`
	Mail      mailResponse     `json:"mail"`
	// Events are how each payment provider's events stand, the card
	// provider's first, for a row of Health each; [] when the server takes
	// no payments online.
	Events []eventsResponse `json:"events"`
	// FailedEvents are the payment events that ran out of tries and wait for
	// staff, every provider's, for the payment events worker's row.
	FailedEvents int64               `json:"failed_events"`
	Workers      []workerResponse    `json:"workers"`
	Environment  environmentResponse `json:"environment"`
	// Directory is how the directory that staff sign in with does, for its
	// row of Health; null while it is off.
	Directory *directoryResponse `json:"directory"`
	// Health are the dots in the settings' side nav as of this report, by
	// section, as the settings answer has them.
	Health map[string]string `json:"health"`
}

type databaseResponse struct {
	State string `json:"state"`
	// Engine is postgres, mysql, mariadb or sqlite, and Version its version
	// number; both "" when it did not answer.
	Engine  string `json:"engine"`
	Version string `json:"version"`
	// Where is its host, or the name of SQLite's file.
	Where  string `json:"where"`
	TookMS int64  `json:"took_ms"`
	// Missing are the tables, and columns as table.column, this version
	// needs and does not find.
	Missing []string `json:"missing"`
	// Problem is why it did not answer; "" when it did.
	Problem string `json:"problem"`
}

type mailResponse struct {
	State string `json:"state"`
	// Held is the outbox held for want of a mail server, or an address to
	// send from, which Settings › Sending mail sets.
	Held bool `json:"held"`
	// FailingSince and Problem are the trouble the mail worker is in, in the
	// server's words; null and "" for none.
	FailingSince *time.Time `json:"failing_since"`
	Problem      string     `json:"problem"`
	// LastSentAt and LastSubject are the last email a mail server took.
	LastSentAt  *time.Time `json:"last_sent_at"`
	LastSubject string     `json:"last_subject"`
	// Queued are the emails waiting in the outbox.
	Queued int64 `json:"queued"`
}

// eventsResponse is how one payment provider's events stand, for its row of
// Health.
type eventsResponse struct {
	State string `json:"state"`
	// Provider is stripe, or dev for the development stand-in.
	Provider string `json:"provider"`
	// LastAt is when its last event came; null before the first.
	LastAt *time.Time `json:"last_at"`
	// Failed are its events that ran out of tries, waiting for staff.
	Failed int64 `json:"failed"`
	// CatchUpFailingSince and CatchUpProblem are the trouble the hourly
	// catch-up is in, asking the provider for its events; null and "" for
	// none.
	CatchUpFailingSince *time.Time `json:"catch_up_failing_since"`
	CatchUpProblem      string     `json:"catch_up_problem"`
}

// directoryResponse is how the directory does, asked as a sign-in asks it:
// its servers in turn, until one answers, takes the bind account and has the
// base DN.
type directoryResponse struct {
	// State is "ok" while the first server answers, "warn" while a backup
	// answers in its place, and "danger" while none does.
	State string `json:"state"`
	// Server is the one that answered, as the settings give it, and TookMS
	// how long it took to; "" and 0 when none did.
	Server string `json:"server"`
	TookMS int64  `json:"took_ms"`
	// Failed are the steps that failed, one for each server that did not
	// answer, in the order asked, as Test with my account names them.
	Failed []directoryStepResponse `json:"failed"`
	// Unusable is why the saved settings cannot be used at all; "" while
	// they can.
	Unusable string `json:"unusable"`
	// AskedAt is when the directory was asked, and NextAt when it is asked
	// again at the soonest: a minute later, or 15 minutes after it refused
	// the bind account.
	AskedAt time.Time `json:"asked_at"`
	NextAt  time.Time `json:"next_at"`
}

// directoryStepResponse is one step that failed: reach, bind or base, at a
// server, why ("not_answering", "not_trusted", "not_encrypted", "refused"
// or "otherwise"), and what the directory said, or why it said nothing.
type directoryStepResponse struct {
	Name   string `json:"name"`
	Server string `json:"server"`
	Why    string `json:"why"`
	Detail string `json:"detail"`
}

// workerResponse is how one worker last fared. Name is the worker's, which
// admin has words for: reminders, mail, payment_events, sending or cleanup.
type workerResponse struct {
	Name string `json:"name"`
	// EverySeconds is how often it runs, and RunsAt the time of day one that
	// runs once a day does, where the business is ("06:00"); null for the
	// others.
	EverySeconds int64      `json:"every_seconds"`
	RunsAt       *string    `json:"runs_at"`
	State        string     `json:"state"`
	LastRunAt    *time.Time `json:"last_run_at"`
	FailingSince *time.Time `json:"failing_since"`
	Problem      string     `json:"problem"`
	// Late is a worker that has not run for far longer than it should.
	Late bool `json:"late"`
	// Count is how many things its last run did, for a worker that counts
	// them: the reminders sent, or the payment events tried. Zero for the
	// others.
	Count int `json:"count"`
	// NextOn is the day autopay next tries a charge, as 2006-01-02, for its
	// row; null when none is to come, and for the others.
	NextOn *string `json:"next_on"`
}

// environmentResponse is what the server's environment set, each as the
// variable that sets it gave it, or its default.
type environmentResponse struct {
	Addr      string `json:"addr"`
	PublicURL string `json:"public_url"`
	// AdminAddr and AdminURL are admin's own listener and address, both ""
	// while admin is beside the site.
	AdminAddr string `json:"admin_addr"`
	AdminURL  string `json:"admin_url"`
	// AppEnv is how the server runs, and AppEnvBuiltIn whether it was built to
	// rather than told to by APP_ENV.
	AppEnv        string `json:"app_env"`
	AppEnvBuiltIn bool   `json:"app_env_built_in"`
	LogFormat     string `json:"log_format"`
	// DatabaseDriver is sqlite, mysql or postgres, and Database where it is,
	// without the user or the password.
	DatabaseDriver string `json:"database_driver"`
	Database       string `json:"database"`
	// SecretKeySet is whether SECRET_KEY is set, which is never shown.
	SecretKeySet   bool     `json:"secret_key_set"`
	TrustedProxies []string `json:"trusted_proxies"`
	MailSender     string   `json:"mail_sender"`
	// BillingProvider is stripe, or dev for the development stand-in.
	BillingProvider string `json:"billing_provider"`
}

// toResponse is the report as the API gives it. Lists are [] rather than
// null when empty.
func toResponse(r status.Report) serverResponse {
	workers := make([]workerResponse, 0, len(r.Workers))
	for _, w := range r.Workers {
		workers = append(workers, workerResponse{
			Name: w.Name, EverySeconds: int64(w.Every / time.Second), RunsAt: nullable(w.At), State: w.State,
			LastRunAt: w.LastRunAt, FailingSince: w.FailingSince, Problem: w.Problem, Late: w.Late, Count: w.Count,
			NextOn: nullable(w.Next),
		})
	}
	events := make([]eventsResponse, 0, len(r.Events))
	for _, ev := range r.Events {
		events = append(events, eventsResponse{
			State: ev.State, Provider: ev.Provider, LastAt: ev.LastAt, Failed: ev.Failed,
			CatchUpFailingSince: ev.CatchUpFailingSince, CatchUpProblem: ev.CatchUpProblem,
		})
	}
	d, m, e := r.Database, r.Mail, r.Environment
	return serverResponse{
		Version: r.Version, StartedAt: r.StartedAt, CheckedAt: r.CheckedAt,
		Database: databaseResponse{
			State: d.State, Engine: d.Engine, Version: d.Version, Where: d.Where, TookMS: d.Took.Milliseconds(),
			Missing: orEmpty(d.Missing), Problem: d.Problem,
		},
		Mail: mailResponse{
			State: m.State, Held: m.Held, FailingSince: m.FailingSince, Problem: m.Problem,
			LastSentAt: m.LastSentAt, LastSubject: m.LastSubject, Queued: m.Queued,
		},
		Events: events, FailedEvents: r.FailedEvents, Workers: workers,
		Environment: environmentResponse{
			Addr: e.Addr, PublicURL: e.PublicURL, AdminAddr: e.AdminAddr, AdminURL: e.AdminURL,
			AppEnv: e.AppEnv, AppEnvBuiltIn: e.AppEnvBuiltIn, LogFormat: e.LogFormat,
			DatabaseDriver: e.DatabaseDriver, Database: e.Database, SecretKeySet: e.SecretKeySet,
			TrustedProxies: orEmpty(e.TrustedProxies), MailSender: e.MailSender, BillingProvider: e.BillingProvider,
		},
		Directory: directoryOf(r.Directory),
		Health:    r.Health,
	}
}

// directoryOf is how the directory does, or nil while it is off.
func directoryOf(d *status.DirectoryReport) *directoryResponse {
	if d == nil {
		return nil
	}
	failed := make([]directoryStepResponse, 0, len(d.Failed))
	for _, step := range d.Failed {
		failed = append(failed, directoryStepResponse{
			Name: step.Name, Server: step.Server, Why: string(step.Why), Detail: step.Detail,
		})
	}
	return &directoryResponse{
		State: d.State, Server: d.Server, TookMS: d.Took.Milliseconds(), Failed: failed, Unusable: d.Unusable,
		AskedAt: d.AskedAt, NextAt: d.Next,
	}
}

// orEmpty is list, or an empty one for none, which JSON writes as [] rather
// than null.
func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// nullable is day, or nil for none, which JSON writes as null rather than "".
func nullable(day string) *string {
	if day == "" {
		return nil
	}
	return &day
}
