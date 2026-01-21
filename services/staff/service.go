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

// Package staff signs staff in to admin, keeps their sessions, and holds the
// rules for their passwords and their accounts.
//
// Staff sign in with a username and a password kept here, hashed
// (services/staff/password). Five wrong passwords in a row lock an account
// for fifteen minutes, and a username nobody has locks the same way, so that
// the answers never say who has an account. An Admin who sets a temporary
// password replaces the password with it; the session the temporary password
// opens may do nothing but choose a new one.
//
// The limits the drawings give are fixed here until Settings › Staff sign-in
// is built: a session ends after an hour unused and after twelve hours at
// most, and a password counts as typed lately for fifteen minutes.
package staff

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/ratelimit"
	"github.com/billcycle/billcycle/services/staff/password"
)

// The limits on sessions and sign-ins.
const (
	// SessionMaxAge is the longest a session lasts, however busy.
	SessionMaxAge = 12 * time.Hour
	// IdleTimeout ends a session left unused this long.
	IdleTimeout = time.Hour
	// RecentWindow is how long a typed password counts as recent, for the
	// changes that ask for it again.
	RecentWindow = 15 * time.Minute
	// TemporaryLifetime is how long a temporary password works, once.
	TemporaryLifetime = 24 * time.Hour

	// failuresToLock wrong passwords in a row lock an account for lockFor,
	// as the sign-in page says. A wrong password is forgotten once
	// failuresForgotten pass without another, so a typo a day locks nobody.
	failuresToLock    = 5
	lockFor           = 15 * time.Minute
	failuresForgotten = 15 * time.Minute
	// failuresPerAddress wrong passwords from one address in failureWindow
	// refuse the next unchecked, whatever username it is for: the lock
	// guards one account, and this one address trying many.
	failuresPerAddress = 30
	failureWindow      = 15 * time.Minute

	// touchEvery bounds how often a busy session's last-seen time is written:
	// once a minute is plenty for an idle timeout of an hour.
	touchEvery = time.Minute
	// hashesAtOnce bounds the password hashes worked on at once. Each takes
	// 64 MiB while it runs, and a burst of sign-ins must not take the
	// server's memory with it: the rest wait their turn.
	hashesAtOnce = 2
	// SweepEvery is how often sessions that ended unseen, and reset links
	// that ran out, are deleted: what Settings › Server says of the clean-up.
	SweepEvery = time.Hour
)

// The actions the trail records.
const (
	ActionSignedIn        = "staff.signed_in"
	ActionLocked          = "staff.locked"
	ActionPasswordChosen  = "staff.password_chosen"  //nolint:gosec // an action's name, not a credential
	ActionPasswordChanged = "staff.password_changed" //nolint:gosec // an action's name, not a credential
	ActionSignedOutOthers = "staff.signed_out_elsewhere"
	ActionProfileChanged  = "staff.profile_changed"
	ActionResetSent       = "staff.reset_sent"
	ActionPasswordReset   = "staff.password_reset" //nolint:gosec // an action's name, not a credential
)

// Options configure the service.
type Options struct {
	// Limits counts wrong passwords by address. Nil makes one for the
	// service alone.
	Limits *ratelimit.Memory
	// Mailer queues the reset links, and ResetURL is the page they open,
	// such as https://billing.example.com/admin/reset. The token goes after
	// a "#": a fragment never leaves the browser, so it is in no server's
	// access log on the way. Without a Mailer no reset link can be sent.
	Mailer   Mailer
	ResetURL string
	// Runs records each clean-up, for Settings › Server (services/jobs);
	// nil records nothing.
	Runs Runs
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Runs keeps how the clean-up fared at each run (services/jobs).
type Runs interface {
	Done(ctx context.Context, name string)
	Failed(ctx context.Context, name string, problem error)
}

// Service signs staff in and keeps their accounts.
type Service struct {
	db       *gorm.DB
	limits   *ratelimit.Memory
	mailer   Mailer
	resetURL string
	runs     Runs
	now      func() time.Time
	log      *slog.Logger
	unknown  *unknownLocks
	// hashing holds a place for each password hash being worked on, so that
	// only hashesAtOnce run at once.
	hashing chan struct{}
	// setupUntil is when the setup page stops making the first Admin: a
	// window from when the server started, as it builds the service once at
	// its start (SetupWindow).
	setupUntil time.Time
}

// New returns the service.
func New(gdb *gorm.DB, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	limits := opts.Limits
	if limits == nil {
		limits = ratelimit.NewMemory(now)
	}
	return &Service{
		db: gdb, limits: limits, mailer: opts.Mailer, resetURL: opts.ResetURL, runs: opts.Runs, now: now,
		log:     log.With("component", "staff"),
		unknown: newUnknownLocks(), hashing: make(chan struct{}, hashesAtOnce),
		setupUntil: now().Add(SetupWindow),
	}
}

// Client is the browser asking.
type Client struct {
	IP        string
	UserAgent string
}

// Principal is a member of staff, signed in.
type Principal struct {
	Staff   models.Staff
	Session models.StaffSession
}

// Actor is who the trail says did what this principal does.
func (p *Principal) Actor() audit.Actor { return audit.Staff(p.Staff.ID, p.Staff.Name) }

// RecentUntil is when the password last typed in this session stops counting
// as recent.
func (p *Principal) RecentUntil() time.Time { return p.Session.RecentAuthAt.Add(RecentWindow) }

// RequireRecent refuses unless the password was typed in this session lately.
// The answer is the interface's cue to ask for it (ConfirmPassword) and send
// the change again.
func (s *Service) RequireRecent(p *Principal) error {
	if s.now().Before(p.RecentUntil()) {
		return nil
	}
	return apierr.RecentSignInRequired("For this, type your password again.")
}

// check checks plain against a stored hash, or against none for an account
// without a password: that is checked against the dummy, to take as long as
// any other check, and never matches, whatever was typed.
func (s *Service) check(ctx context.Context, plain, hash string) error {
	if hash != "" {
		return s.verify(ctx, plain, hash)
	}
	if err := s.verify(ctx, plain, password.Dummy()); err != nil && !errors.Is(err, password.ErrMismatch) {
		return err
	}
	return password.ErrMismatch
}

// hash hashes a new password, a few at a time (hashesAtOnce).
func (s *Service) hash(ctx context.Context, plain string) (string, error) {
	release, err := s.hashTurn(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return password.Hash(plain)
}

// verify checks a password against a hash, a few at a time (hashesAtOnce).
func (s *Service) verify(ctx context.Context, plain, hash string) error {
	release, err := s.hashTurn(ctx)
	if err != nil {
		return err
	}
	defer release()
	return password.Verify(plain, hash)
}

// hashTurn waits for a turn to hash, or for the request to be given up.
func (s *Service) hashTurn(ctx context.Context) (func(), error) {
	select {
	case s.hashing <- struct{}{}:
		return func() { <-s.hashing }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Run deletes sessions that ended without being seen again, and reset links
// that ran out, until ctx ends, and records each clean-up. Nothing depends on
// it: a session past its limits, or a link, is refused when it is next
// presented, whether or not its row is still there.
func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(SweepEvery)
	defer tick.Stop()
	for {
		err := s.sweep(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.log.Warn("could not delete ended sessions; trying again later", "error", err)
		}
		s.recordSweep(ctx, err)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// recordSweep keeps how a clean-up went, for Settings › Server.
func (s *Service) recordSweep(ctx context.Context, err error) {
	switch {
	case s.runs == nil:
	case err != nil:
		s.runs.Failed(ctx, jobs.Cleanup, err)
	default:
		s.runs.Done(ctx, jobs.Cleanup)
	}
}
