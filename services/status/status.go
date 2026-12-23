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

// Package status says how the server stands, for Settings › Server: whether
// the database, mail and the directory answer, how each worker last fared,
// and what the environment set before the database could be read.
//
// Each report asks again, as the page's Check now promises: the database is
// pinged and its tables looked for every time. The side nav's dots read only
// what costs next to nothing (Dots), as every settings page asks for them.
package status

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/bounces"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/maildomain"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// The states a part or a worker is in, which admin draws as a dot and a word.
// They are API contract: add freely, never repurpose.
const (
	// OK is running as it should.
	OK = "ok"
	// Warn needs a look: mail held for want of a server, or a worker that
	// has not run for far longer than it should.
	Warn = "warn"
	// Danger is failing: the database missing what this version needs, or a
	// worker meeting trouble at every try.
	Danger = "danger"
)

// A worker is late once it has not run for lateAfter of its intervals, and
// never sooner than lateAtLeast: the mail worker, which looks every ten
// seconds, is busy for longer than that whenever the outbox is full.
const (
	lateAfter   = 3
	lateAtLeast = 5 * time.Minute
)

// Schedule is a worker, by the name it records its runs under, and how often
// it runs.
type Schedule struct {
	Name  string
	Every time.Duration
	// At is the time of day one that runs once a day does, where the
	// business is ("06:00"), as Settings › Server sets it; "" for the others.
	At string
}

// Workers are the workers Settings › Server lists, in its order: those that
// run once a day first, the subscriptions' runs and the milestones' drafts,
// made at the same hour, before autopay, which charges what the runs issue an
// hour later, mail and the payment events next, card expiry after them, and
// the clean-up last, as the page is drawn. Reading bounced email, while it is
// on, and the domain check, which the drawing has not, follow mail, whose
// delivery they are about. The catch-ups on
// the payment events have no rows of their own: each one's trouble is its
// provider's, which that provider's row of Health says (Events).
var Workers = []Schedule{
	{Name: jobs.Subscriptions, Every: subscriptions.RunDaily},
	{Name: jobs.Milestones, Every: projects.RunDaily},
	{Name: jobs.Autopay, Every: payments.AutopayDaily},
	{Name: jobs.Reminders, Every: invoices.RemindDaily},
	{Name: jobs.Mail, Every: mail.Poll},
	{Name: jobs.Bounces, Every: bounces.Every},
	{Name: jobs.DomainCheck, Every: maildomain.CheckDaily},
	{Name: jobs.PaymentEvents, Every: payments.EventsPoll},
	{Name: jobs.CardExpiry, Every: payments.ExpiryDaily},
	{Name: jobs.Sending, Every: invoices.ScheduleEvery},
	{Name: jobs.Cleanup, Every: staff.SweepEvery},
}

// Mailer says whether the outbox is held for want of a mail server, or an
// address to send from (mail.Service).
type Mailer interface {
	Held() bool
}

// Providers are the payment providers the server takes payments through
// (payments.Service), which Health has a row for each of.
type Providers interface {
	// ProviderNames are their names, the card provider's first.
	ProviderNames() []string
	// CatchUpJob is the job the catch-up on the provider called name keeps
	// its runs under (services/jobs).
	CatchUpJob(name string) string
	// ProviderReady is whether the provider called name has its keys
	// saved, and so takes payments.
	ProviderReady(name string) bool
}

// Autopay says when autopay next tries a charge (payments.Service), which
// Settings › Server says beside its last run.
type Autopay interface {
	// NextTry is the day, as 2006-01-02; "" when none is to come.
	NextTry(ctx context.Context) (string, error)
}

// Directory says how the directory that staff sign in with does
// (staff.Service).
type Directory interface {
	// DirectoryHealth is how it does, and false while it is off. Fresh
	// asks it again, as Check now promises, unless it is being left alone.
	DirectoryHealth(ctx context.Context, fresh bool) (staff.DirectoryHealth, bool)
}

// Options configure the service.
type Options struct {
	// Config is the environment, as main read it.
	Config config.Config
	// Providers are the payment providers the server takes payments
	// through; nil means none, and Health has no row for one.
	Providers Providers
	// Directory is the directory that staff sign in with; nil means none,
	// and neither Health nor the side nav says anything of one.
	Directory Directory
	// Autopay says when autopay next tries a charge; nil means the report
	// says nothing of it.
	Autopay Autopay
	// Off says whether the worker called name has nothing to do as the
	// settings stand, and so is not listed; nil means that none has.
	Off func(name string) bool
	// RunsAt is the time of day the worker called name runs at, "" for one
	// that does not run once a day (settings.Server.DailyTime); nil means
	// that the report says no worker's.
	RunsAt func(name string) string
	// StartedAt is when this server started.
	StartedAt time.Time
	// Now is the clock; nil means db.Now.
	Now func() time.Time
}

// Service reports how the server stands.
type Service struct {
	db   *gorm.DB
	runs *jobs.Runs
	mail Mailer
	opts Options
	now  func() time.Time
}

// New returns the service.
func New(gdb *gorm.DB, runs *jobs.Runs, m Mailer, opts Options) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, runs: runs, mail: m, opts: opts, now: now}
}

// Report is how the server stands.
type Report struct {
	// Version is BillCycle's, and StartedAt when this server started.
	Version   string
	StartedAt time.Time
	// CheckedAt is when the report was made.
	CheckedAt time.Time
	Database  Database
	Mail      Mail
	// Events are how each payment provider's events stand, the card
	// provider's first; none when the server takes no payments online.
	Events []Events
	// FailedEvents are the payment events that ran out of tries and wait
	// for staff, which the payment events worker needs a look for: every
	// provider's, and those of one the server no longer takes payments
	// through too, which no provider's row counts.
	FailedEvents int64
	Workers      []Worker
	Environment  Environment
	// Directory is how the directory that staff sign in with does, for its
	// row of Health; nil while it is off.
	Directory *DirectoryReport
	// Health are the side nav's dots as of this report (Dots), for the page
	// to keep them as current as itself.
	Health map[string]string
}

// DirectoryReport is how the directory does.
type DirectoryReport struct {
	// State is fine while the first of its servers answers, needs a look
	// while a backup answers in its place, and is failing while none does,
	// as nobody can then sign in with it.
	State string
	staff.DirectoryHealth
}

// Database is how the database answered.
type Database struct {
	State string
	// Engine is postgres, mysql, mariadb or sqlite, and Version its version
	// (db.Describe); both "" when it did not say.
	Engine  string
	Version string
	// Where is its host, or the name of SQLite's file, whose whole path the
	// environment's Database says.
	Where string
	// Name is the database's name on its server, and for SQLite the name of
	// its file, as Where.
	Name string
	// Took is how long it took to answer.
	Took time.Duration
	// Missing are the tables, and the columns as table.column, this version
	// needs and does not find, which only a database built by another
	// version or changed by hand lacks.
	Missing []string
	// Problem is why it did not answer; "" when it did.
	Problem string
}

// Mail is how email is leaving.
type Mail struct {
	State string
	// Held is the outbox held for want of a mail server, or an address to
	// send from.
	Held bool
	// FailingSince and Problem are the trouble the mail worker is in: the
	// server down, or refusing it (services/jobs). Nil and "" for none.
	FailingSince *time.Time
	Problem      string
	// LastSentAt and LastSubject are the last email a mail server took; nil
	// and "" before the first.
	LastSentAt  *time.Time
	LastSubject string
	// Queued are the emails waiting in the outbox.
	Queued int64
}

// Events is how one payment provider's events stand, for its row of Health:
// when the last came, its events that ran out of tries, and the trouble the
// catch-up on it is in.
type Events struct {
	// State needs a look while one of its events waits for staff, or the
	// catch-up cannot ask the provider for its events.
	State string
	// Provider is the provider's name, as its payments and events keep it:
	// stripe, or dev for the development stand-in.
	Provider string
	// Ready is whether its keys are saved, so that it takes payments. The
	// side nav's Payments dot is of those that are alone: a provider not
	// set up yet is a choice, not trouble with payments, which Health
	// still gives its row.
	Ready bool
	// LastAt is when its last event came; nil before the first.
	LastAt *time.Time
	// Failed are its events that ran out of tries, waiting for staff to
	// replay them or mark them handled.
	Failed int64
	// CatchUpFailingSince and CatchUpProblem are the trouble the catch-up on
	// it is in; nil and "" for none.
	CatchUpFailingSince *time.Time
	CatchUpProblem      string
}

// Worker is how a worker last fared, on whichever instance ran it last.
type Worker struct {
	Schedule
	State string
	// LastRunAt is when it last ran; nil before its first run.
	LastRunAt *time.Time
	// FailingSince and Problem are the trouble it is in; nil and "" for none.
	FailingSince *time.Time
	Problem      string
	// Late is a worker that has not run for far longer than it should, as a
	// worker stopped by a fault would not.
	Late bool
	// Count is how many things its last run that did its work did, for a
	// worker that counts them: the reminders sent. Zero for the others.
	Count int
	// Next is the day autopay next tries a charge, as 2006-01-02, for its
	// row (Autopay.NextTry); "" when none is to come, and for the others.
	Next string
}

// Environment is what the server's environment set, which the server reads
// before it can reach the database, and which only the environment changes.
type Environment struct {
	Addr      string
	PublicURL string
	// AdminAddr and AdminURL are admin's own listener and address (ADMIN_ADDR
	// and ADMIN_PUBLIC_URL), both "" while admin is beside the site.
	AdminAddr string
	AdminURL  string
	// AppEnv is how the server runs, and AppEnvBuiltIn whether it was built to,
	// as a release is, rather than told to by APP_ENV.
	AppEnv        string
	AppEnvBuiltIn bool
	LogFormat     string
	// DatabaseDriver is sqlite, mysql or postgres (DB_DRIVER), and Database
	// where it is, without the user or the password.
	DatabaseDriver string
	Database       string
	// SecretKeySet is whether SECRET_KEY is: a development server without
	// it seals with a key that is published (config.DevelopmentSecretKey).
	SecretKeySet   bool
	TrustedProxies []string
	MailSender     string
	// BillingProvider is who takes payments online: Stripe, or the
	// development stand-in for it.
	BillingProvider string
}

// Report asks each part how it stands.
func (s *Service) Report(ctx context.Context) (Report, error) {
	database := s.Database(ctx)
	runs, err := s.runs.All(ctx)
	if err != nil {
		return Report{}, err
	}
	m, err := s.mailReport(ctx, runs[jobs.Mail])
	if err != nil {
		return Report{}, err
	}
	events, failed, err := s.eventsReport(ctx, runs)
	if err != nil {
		return Report{}, err
	}
	for i := range events {
		if events[i].LastAt, err = s.LastEvent(ctx, events[i].Provider); err != nil {
			return Report{}, err
		}
	}
	now := s.now()
	workers := s.workers(runs, now, failed)
	if err := s.nextTry(ctx, workers); err != nil {
		return Report{}, err
	}
	d := s.directory(ctx, true)
	return Report{
		Version: s.opts.Config.App.Version, StartedAt: s.opts.StartedAt, CheckedAt: now,
		Database: database, Mail: m, Events: events, FailedEvents: failed, Workers: workers,
		Environment: s.environment(), Directory: d, Health: dots(m.State, events, workers, d),
	}, nil
}

// nextTry puts the day autopay next tries a charge on autopay's row of
// workers. The report alone asks it, not the side nav's dots, which it has
// no bearing on.
func (s *Service) nextTry(ctx context.Context, workers []Worker) error {
	if s.opts.Autopay == nil {
		return nil
	}
	next, err := s.opts.Autopay.NextTry(ctx)
	if err != nil {
		return err
	}
	for i := range workers {
		if workers[i].Name == jobs.Autopay {
			workers[i].Next = next
		}
	}
	return nil
}

// Dots are how the settings sections that report on something stand, for
// the dot beside each in the side nav, by section: Payments, while a payment
// provider has its keys, by the payment events of those that do; Sending
// mail by mail alone; Staff sign-in, while the directory is on, by the
// directory; and Server by all of these, each provider's payment events and
// every worker.
// The database is left to the page, as asking it costs more than a dot is
// worth; the directory is asked at most once a minute (staff.HealthEvery).
func (s *Service) Dots(ctx context.Context) (map[string]string, error) {
	runs, err := s.runs.All(ctx)
	if err != nil {
		return nil, err
	}
	events, failed, err := s.eventsReport(ctx, runs)
	if err != nil {
		return nil, err
	}
	return dots(mailState(s.mail.Held(), runs[jobs.Mail]), events, s.workers(runs, s.now(), failed),
		s.directory(ctx, false)), nil
}

// dots are the side nav's dots, from how mail and each provider's payment
// events stand, how each worker last fared, and how the directory does,
// which has no dot while it is off (nil). Payments has none while no
// provider has its keys, as there is nothing of its own to say.
func dots(mail string, events []Events, workers []Worker, d *DirectoryReport) map[string]string {
	server, payments, paying := mail, OK, false
	for _, e := range events {
		server = worse(server, e.State)
		if e.Ready {
			payments, paying = worse(payments, e.State), true
		}
	}
	for _, w := range workers {
		server = worse(server, w.State)
	}
	out := map[string]string{settings.SectionMail: mail}
	if paying {
		out[settings.SectionPayments] = payments
	}
	if d != nil {
		out[settings.SectionSignIn] = d.State
		server = worse(server, d.State)
	}
	out[settings.SectionServer] = server
	return out
}

// directory is how the directory does, nil while it is off or while the
// server has none to ask.
func (s *Service) directory(ctx context.Context, fresh bool) *DirectoryReport {
	if s.opts.Directory == nil {
		return nil
	}
	h, on := s.opts.Directory.DirectoryHealth(ctx, fresh)
	if !on {
		return nil
	}
	state := OK
	switch {
	case h.Unusable != "" || h.Server == "":
		state = Danger
	case len(h.Failed) > 0:
		state = Warn
	}
	return &DirectoryReport{State: state, DirectoryHealth: h}
}

// eventsReport is how each provider's payment events stand (Events), from
// runs, how each catch-up last fared, but for when each provider's last came,
// which the side nav's dots have no use for; and how many events wait for
// staff in all (Report.FailedEvents). The events waiting are counted for
// every provider in one query, as the page asks every minute, and the side
// nav's dots on every settings page.
func (s *Service) eventsReport(ctx context.Context, runs map[string]models.JobRun) ([]Events, int64, error) {
	var waiting []struct {
		Provider string
		N        int64
	}
	if err := s.db.WithContext(ctx).Model(&models.PaymentEvent{}).Select("provider, COUNT(*) AS n").
		Where("status = ? AND handled_at IS NULL", models.EventFailed).Group("provider").
		Find(&waiting).Error; err != nil {
		return nil, 0, fmt.Errorf("count the payment events waiting for staff: %w", err)
	}
	failed, all := map[string]int64{}, int64(0)
	for _, w := range waiting {
		failed[w.Provider] = w.N
		all += w.N
	}
	var names []string
	if s.opts.Providers != nil {
		names = s.opts.Providers.ProviderNames()
	}
	out := make([]Events, 0, len(names))
	for _, name := range names {
		catchUp := runs[s.opts.Providers.CatchUpJob(name)]
		e := Events{
			State: OK, Provider: name, Ready: s.opts.Providers.ProviderReady(name), Failed: failed[name],
			CatchUpFailingSince: catchUp.FailingSince, CatchUpProblem: catchUp.Problem,
		}
		if e.Failed > 0 || e.CatchUpFailingSince != nil {
			e.State = Warn
		}
		out = append(out, e)
	}
	return out, all, nil
}

// LastEvent is when the last event the payment provider called name sent, or
// the catch-up found, came; nil before the first.
func (s *Service) LastEvent(ctx context.Context, name string) (*time.Time, error) {
	var last []models.PaymentEvent
	if err := s.db.WithContext(ctx).Select("id", "received_at").Where("provider = ?", name).
		Order("id DESC").Limit(1).Find(&last).Error; err != nil {
		return nil, fmt.Errorf("find the last payment event: %w", err)
	}
	if len(last) == 0 {
		return nil, nil
	}
	return &last[0].ReceivedAt, nil
}

// Database pings the database, asks what it is, and looks for what this
// version needs in it: for Settings › Server, and for the setup page, which
// says which database the environment gave it. A database that does not
// answer is a state to report, not a failure to make the report: the page
// says so.
func (s *Service) Database(ctx context.Context) Database {
	cfg := s.opts.Config.Database
	d := Database{State: OK, Where: cfg.Host, Name: cfg.Name}
	if cfg.Driver == config.DriverSQLite {
		d.Where = filepath.Base(cfg.Name)
		d.Name = d.Where
	}
	pool, err := s.db.DB()
	if err == nil {
		start := time.Now()
		err = pool.PingContext(ctx)
		d.Took = time.Since(start)
	}
	if err == nil {
		var engine db.Engine
		engine, err = db.Describe(ctx, s.db)
		d.Engine, d.Version = engine.Name, engine.Version
	}
	if err != nil {
		d.State, d.Problem = Danger, err.Error()
		return d
	}
	gdb := s.db.WithContext(ctx)
	tables, columns, err := migrations.Missing(gdb)
	if err != nil {
		d.State, d.Problem = Danger, err.Error()
		return d
	}
	d.Missing = append(tables, columns...)
	if len(d.Missing) > 0 {
		d.State = Danger
	}
	return d
}

// mailReport is how email is leaving, run being how the mail worker last
// fared.
func (s *Service) mailReport(ctx context.Context, run models.JobRun) (Mail, error) {
	m := Mail{Held: s.mail.Held(), FailingSince: run.FailingSince, Problem: run.Problem}
	m.State = mailState(m.Held, run)
	var last []models.Email
	if err := s.db.WithContext(ctx).Where("sent_at IS NOT NULL").
		Order("sent_at DESC").Order("id DESC").Limit(1).Find(&last).Error; err != nil {
		return Mail{}, fmt.Errorf("find the last email sent: %w", err)
	}
	if len(last) == 1 {
		m.LastSentAt, m.LastSubject = last[0].SentAt, last[0].Subject
	}
	if err := s.db.WithContext(ctx).Model(&models.Email{}).Where("status = ?", models.EmailQueued).
		Count(&m.Queued).Error; err != nil {
		return Mail{}, fmt.Errorf("count the emails waiting: %w", err)
	}
	return m, nil
}

// mailState is mail failing while its worker is in trouble, and needing a
// look while the outbox is held.
func mailState(held bool, run models.JobRun) string {
	switch {
	case run.FailingSince != nil:
		return Danger
	case held:
		return Warn
	}
	return OK
}

// workers are how each worker last fared, from runs, in the order the page
// lists them. A worker is counted late from when it last ran or this server
// started, whichever came later, so that one stopped with the server is not
// late the moment the server starts again. The payment events worker needs a
// look while events that failed wait for staff.
func (s *Service) workers(runs map[string]models.JobRun, now time.Time, failedEvents int64) []Worker {
	out := make([]Worker, 0, len(Workers))
	for _, sched := range Workers {
		if s.opts.Off != nil && s.opts.Off(sched.Name) {
			continue
		}
		if s.opts.RunsAt != nil {
			sched.At = s.opts.RunsAt(sched.Name)
		}
		w := Worker{Schedule: sched, State: OK}
		since := s.opts.StartedAt
		if run, ok := runs[sched.Name]; ok {
			w.LastRunAt = new(run.LastRunAt)
			w.FailingSince, w.Problem, w.Count = run.FailingSince, run.Problem, run.LastCount
			if run.LastRunAt.After(since) {
				since = run.LastRunAt
			}
		}
		w.Late = now.Sub(since) > max(lateAfter*sched.Every, lateAtLeast)
		switch {
		case w.FailingSince != nil:
			w.State = Danger
		case w.Late, sched.Name == jobs.PaymentEvents && failedEvents > 0:
			w.State = Warn
		}
		out = append(out, w)
	}
	return out
}

// environment is what the environment set, as the page shows it: never the
// secret key, nor the database's user or password.
func (s *Service) environment() Environment {
	c := s.opts.Config
	return Environment{
		Addr: c.Server.Addr, PublicURL: c.App.PublicURL, AppEnv: c.App.Env, AppEnvBuiltIn: c.App.EnvBuiltIn,
		LogFormat: c.App.LogFormat,
		AdminAddr: c.Server.AdminAddr, AdminURL: c.App.AdminPublicURL,
		DatabaseDriver: c.Database.Driver, Database: c.Database.Where(),
		SecretKeySet:    len(c.App.SecretKey) > 0,
		TrustedProxies:  slices.Clone(c.Server.TrustedProxies),
		MailSender:      c.App.MailSender,
		BillingProvider: c.App.BillingProvider,
	}
}

// worse is whichever of two states needs more attention.
func worse(a, b string) string {
	rank := map[string]int{OK: 0, Warn: 1, Danger: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}
