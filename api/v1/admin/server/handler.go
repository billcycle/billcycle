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

// Package server is Settings › Server's report: whether the database and
// mail answer, how each worker last fared, and what the server's environment
// set. The log level, the one setting the page holds, is saved with the rest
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
	CheckedAt   time.Time           `json:"checked_at"`
	Database    databaseResponse    `json:"database"`
	Mail        mailResponse        `json:"mail"`
	Workers     []workerResponse    `json:"workers"`
	Environment environmentResponse `json:"environment"`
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

// workerResponse is how one worker last fared. Name is the worker's, which
// admin has words for: reminders, mail, sending or cleanup.
type workerResponse struct {
	Name string `json:"name"`
	// EverySeconds is how often it runs.
	EverySeconds int64      `json:"every_seconds"`
	State        string     `json:"state"`
	LastRunAt    *time.Time `json:"last_run_at"`
	FailingSince *time.Time `json:"failing_since"`
	Problem      string     `json:"problem"`
	// Late is a worker that has not run for far longer than it should.
	Late bool `json:"late"`
	// Count is how many things its last run did, for a worker that counts
	// them: the reminders sent. Zero for the others.
	Count int `json:"count"`
}

// environmentResponse is what the server's environment set, each as the
// variable that sets it gave it, or its default.
type environmentResponse struct {
	Addr      string `json:"addr"`
	PublicURL string `json:"public_url"`
	AppEnv    string `json:"app_env"`
	LogFormat string `json:"log_format"`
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
			Name: w.Name, EverySeconds: int64(w.Every / time.Second), State: w.State,
			LastRunAt: w.LastRunAt, FailingSince: w.FailingSince, Problem: w.Problem, Late: w.Late, Count: w.Count,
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
		Workers: workers,
		Environment: environmentResponse{
			Addr: e.Addr, PublicURL: e.PublicURL, AppEnv: e.AppEnv, LogFormat: e.LogFormat,
			DatabaseDriver: e.DatabaseDriver, Database: e.Database, SecretKeySet: e.SecretKeySet,
			TrustedProxies: orEmpty(e.TrustedProxies), MailSender: e.MailSender, BillingProvider: e.BillingProvider,
		},
		Health: r.Health,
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
