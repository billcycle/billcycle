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
// (services/password), and chosen to the rules Settings › Staff sign-in
// sets (Options.Settings). Wrong passwords in a row lock an account, as many
// and for as long as the settings say, and a username nobody has locks the
// same way, so that the answers never say who has an account. An Admin who
// sets a temporary password replaces the password with it; the session the
// temporary password opens may do nothing but choose a new one.
//
// A session ends once it has gone unused for as long as the settings say,
// and at the latest as long after it began as they say; a reset link works
// for as long as they said when it was sent. A temporary password works for
// a day, and a typed password counts as typed lately for fifteen minutes,
// whatever the settings.
package staff

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/ratelimit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The limits on sessions and sign-ins that no setting changes.
const (
	// RecentWindow is how long a typed password counts as recent, for the
	// changes that ask for it again.
	RecentWindow = 15 * time.Minute
	// TemporaryLifetime is how long a temporary password works, once.
	TemporaryLifetime = 24 * time.Hour

	// failuresPerNetwork wrong passwords from one network in failureWindow
	// refuse the next unchecked, whatever username it is for: the lock
	// guards one account, and this one network trying many.
	failuresPerNetwork = 30
	failureWindow      = 15 * time.Minute

	// touchEvery bounds how often a busy session's last-seen time is written:
	// once a minute is plenty for an idle timeout of half an hour at the
	// least.
	touchEvery = time.Minute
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

// Settings is where the service reads Settings › Staff sign-in, as it
// stands at each use, and who changed a setting of it, and when.
type Settings interface {
	Current() settings.Values
	Stamp(whole string) (settings.Stamp, bool)
}

// Options configure the service.
type Options struct {
	// Settings are the business's rules for staff sign-in. Nil keeps them
	// as first start leaves them.
	Settings Settings
	// Limits counts wrong passwords by address. Nil makes one for the
	// service alone.
	Limits *ratelimit.Memory
	// Hasher hashes and checks passwords, a few at a time, shared with
	// whatever else takes one. Nil makes one for the service alone.
	Hasher *password.Hasher
	// Mailer queues the reset links, and ResetURL is the page they open,
	// such as https://billing.example.com/admin/reset. The token goes after
	// a "#": a fragment never leaves the browser, so it is in no server's
	// access log on the way. Without a Mailer no reset link can be sent.
	Mailer   Mailer
	ResetURL string
	// Runs records each clean-up, for Settings › Server (services/jobs);
	// nil records nothing.
	Runs Runs
	// AlsoSweep is more for each clean-up to delete, after staff's: the
	// portal's sessions and sign-in links, and the support codes that no
	// longer work, so that Settings › Server has one clean-up to show. Nil
	// is nothing more.
	AlsoSweep func(context.Context) error
	// Keys seal each member of staff's two-step key, and the set-ups
	// begun, and hash their backup codes (services/secrets). Nil makes
	// keys for the service alone, which no other server shares and which
	// end with it: enough for a test, and for the command line, which
	// seals nothing.
	Keys Keys
	// Wait is how asking for a reset link waits until it is answered
	// (RequestReset); nil goes by the clock.
	Wait utils.Waiter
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
	settings Settings
	limits   *ratelimit.Memory
	mailer   Mailer
	resetURL string
	runs     Runs
	more     func(context.Context) error
	wait     utils.Waiter
	now      func() time.Time
	log      *slog.Logger
	unknown  *password.UnknownLocks
	tries    *password.Tries
	hasher   *password.Hasher
	keys     Keys
	// watch is the directory's health, as last asked (DirectoryHealth).
	watch watch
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
	hasher := opts.Hasher
	if hasher == nil {
		hasher = password.NewHasher(password.HashesAtOnce)
	}
	rules := opts.Settings
	if rules == nil {
		rules = firstStart{}
	}
	keys := opts.Keys
	if keys == nil {
		keys = ownKeys()
	}
	wait := opts.Wait
	if wait == nil {
		wait = utils.Wait
	}
	return &Service{
		db: gdb, settings: rules, limits: limits, mailer: opts.Mailer, resetURL: opts.ResetURL, runs: opts.Runs,
		more: opts.AlsoSweep, wait: wait, now: now,
		log:     log.With("component", "staff"),
		unknown: password.NewUnknownLocks(), hasher: hasher, keys: keys,
		tries:      password.NewTries(limits, "staff-password", failuresPerNetwork, failureWindow),
		setupUntil: now().Add(SetupWindow),
	}
}

// firstStart is the settings as first start leaves them, for a service given
// none.
type firstStart struct{}

func (firstStart) Current() settings.Values { return settings.FromConfig(config.Config{}) }

// Stamp is nobody's: first start has changed no setting.
func (firstStart) Stamp(string) (settings.Stamp, bool) { return settings.Stamp{}, false }

// policy is Settings › Staff sign-in as it stands now.
func (s *Service) policy() settings.SignIn { return s.settings.Current().SignIn }

// lock is how wrong passwords lock an account now.
func (s *Service) lock() password.Lock {
	p := s.policy()
	return password.Lock{Tries: p.LockTries, For: time.Duration(p.LockMinutes) * time.Minute}
}

// passwordRules are what a password chosen now is held to.
func (s *Service) passwordRules() password.Rules {
	p := s.policy()
	return password.Rules{MinLength: p.PasswordLength, RefuseCommon: p.RefuseCommon}
}

// Rules are how staff sign in now, for the pages that say so: the interface
// repeats none of these numbers itself.
type Rules struct {
	// Passwords are what a password chosen now is held to.
	Passwords password.Rules
	// IdleFor ends a session left unused this long, and SessionFor one this
	// long after it began.
	IdleFor    time.Duration
	SessionFor time.Duration
	// ResetFor is how long a reset link sent now works, once.
	ResetFor time.Duration
	// RecentFor is how long a typed password counts as typed lately, for
	// the changes that ask for it again.
	RecentFor time.Duration
	// TemporaryFor is how long a temporary password works, once.
	TemporaryFor time.Duration
}

// Rules are how staff sign in now.
func (s *Service) Rules() Rules {
	p := s.policy()
	return Rules{
		Passwords: s.passwordRules(), IdleFor: p.IdleAfter, SessionFor: p.SessionLasts, ResetFor: p.ResetLinkLasts,
		RecentFor: RecentWindow, TemporaryFor: TemporaryLifetime,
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
// without a password, which never matches (password.Hasher.Check).
func (s *Service) check(ctx context.Context, plain, hash string) error {
	return s.hasher.Check(ctx, plain, hash)
}

// hash hashes a new password, in its turn.
func (s *Service) hash(ctx context.Context, plain string) (string, error) {
	return s.hasher.Hash(ctx, plain)
}

// verify checks a password against a hash, in its turn.
func (s *Service) verify(ctx context.Context, plain, hash string) error {
	return s.hasher.Verify(ctx, plain, hash)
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
