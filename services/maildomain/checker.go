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

package maildomain

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/settings"
)

const (
	// CheckEvery is how often the worker looks whether a check is due: how
	// late after its time the day's is made at most, and how soon one is
	// made again after DNS first did not answer.
	CheckEvery = time.Minute
	// retryMost is the longest the worker waits to check again while DNS
	// does not answer. The wait doubles from CheckEvery with each check it
	// did not answer, up to this, so that DNS that stays down is not asked,
	// nor a warning logged and a run written, every minute it is; and DNS
	// back up is asked again within the hour.
	retryMost = time.Hour
	// CheckDaily is how often the domain is checked on its own, which is
	// what Settings › Server counts the worker late from.
	CheckDaily = 24 * time.Hour
	// CheckTimeout is the longest a check takes: what DNS has not answered
	// by then is unanswered, and the next look asks again.
	CheckTimeout = 30 * time.Second
)

// Settings are the settings as they stand (settings.Service): what is
// checked, and where the business is.
type Settings interface {
	Current() settings.Values
}

// Runs records how each check fared, for Settings › Server (jobs.Runs).
type Runs interface {
	Counted(ctx context.Context, name string, n int)
	Failed(ctx context.Context, name string, problem error)
}

// Options configure the checker.
type Options struct {
	// Runs records each check; nil records none.
	Runs Runs
	// StandIn is whether the resolver is the development stand-in rather
	// than DNS, which each answer says.
	StandIn bool
	// Timeout is the longest a check takes; zero means CheckTimeout.
	Timeout time.Duration
	// Now is the clock; nil means db.Now.
	Now func() time.Time
}

// Check is an answer as the checker keeps it: what was checked, what was
// found, and when.
type Check struct {
	Answer
	// Subject is what was checked.
	Subject Subject
	// At is when the check was made.
	At time.Time
	// StandIn is whether the development stand-in answered, not DNS.
	StandIn bool
	// failures is how many checks of Subject in a row DNS did not answer,
	// this one the last; 0 when DNS answered it. again is when it is made
	// again, as DNS did not answer: the wait (retryAfter) after it began.
	failures int
	again    time.Time
}

// Checker checks the domain email is from, for the settings as they stand,
// and keeps the last answer in memory. Each instance checks for itself, as
// each asks DNS from where it is, and nothing is stored: an answer is a
// minute's work to make again, and a stored one would say what DNS held
// when it was made, not what it holds.
//
// It checks as the server starts, once a day at the time Settings › Server
// sets, whenever what is checked is saved, and whenever staff ask (Check).
// When DNS did not answer, it checks again a minute after, then, while DNS
// still does not, after twice as long each time, up to an hour. Each check
// of the settings as they stand is recorded for Settings › Server.
type Checker struct {
	r        Resolver
	settings Settings
	opts     Options
	log      *slog.Logger
	// nudge wakes the worker when what is checked has changed.
	nudge chan struct{}

	mu sync.Mutex
	// base is what checks run under: the worker's context once it runs, so
	// that a check under way stops with the server.
	base context.Context
	// kept is the last answer for the settings as they stood when it came;
	// nil before the first.
	kept *Check
	// flights are the checks under way, by what each checks: whoever asks
	// for the same check waits for that one rather than making another.
	flights map[Subject]*flight
}

// flight is a check under way, whose done is closed once check holds its
// answer.
type flight struct {
	done  chan struct{}
	check Check
}

// New returns a checker that asks r.
func New(r Resolver, s Settings, opts Options, log *slog.Logger) *Checker {
	if opts.Timeout <= 0 {
		opts.Timeout = CheckTimeout
	}
	if opts.Now == nil {
		opts.Now = db.Now
	}
	return &Checker{
		r: r, settings: s, opts: opts, log: log.With("component", "maildomain"),
		nudge: make(chan struct{}, 1), base: context.Background(), flights: map[Subject]*flight{},
	}
}

// SubjectOf is what the settings v have checked: the address email is from,
// as Sending mail gives it or else the billing email, the one bounced email
// goes to when it gives that, the mail server it
// leaves through, which is a relay on this server when it keeps no
// connection private (security none), as Sending mail says, and the
// selector DKIM signs with.
func SubjectOf(v settings.Values) Subject {
	return Subject{
		From: v.From().Address, Bounces: v.Mail.BounceAddress, Server: v.Mail.SMTPHost, Relay: v.Mail.SMTPSecurity == "none",
		Selector: v.Mail.DKIMSelector,
	}
}

// Answer is the answer for the settings as they stand: the one kept, or,
// when there is none or the settings have changed since it came, a check
// made now, waited for as long as it takes or ctx lasts.
func (c *Checker) Answer(ctx context.Context) (Check, error) {
	s := SubjectOf(c.settings.Current())
	c.mu.Lock()
	if kept := c.kept; kept != nil && kept.Subject == s {
		c.mu.Unlock()
		return *kept, nil
	}
	f := c.start(s)
	c.mu.Unlock()
	return f.wait(ctx)
}

// Check checks again now, as Check again on Settings › Sending mail asks,
// and answers what it found. A check of the same already under way is
// waited for rather than made twice.
func (c *Checker) Check(ctx context.Context) (Check, error) {
	s := SubjectOf(c.settings.Current())
	c.mu.Lock()
	f := c.start(s)
	c.mu.Unlock()
	return f.wait(ctx)
}

// Changed is told of each change to the settings that say what is checked:
// Sending mail's, and General's, whose billing email is the from address
// unless Sending mail gives one. It has the worker check again when what is
// checked is not what the kept answer is of, and never waits, as a settings
// hook must not.
func (c *Checker) Changed(v settings.Values) {
	s := SubjectOf(v)
	c.mu.Lock()
	same := c.kept != nil && c.kept.Subject == s
	c.mu.Unlock()
	if same {
		return
	}
	select {
	case c.nudge <- struct{}{}:
	default:
	}
}

// Run checks as the server starts, then looks whether a check is due every
// CheckEvery and as soon as what is checked changes, until ctx is done. It
// waits for the checks under way, which stop with ctx, before it returns.
func (c *Checker) Run(ctx context.Context) {
	c.mu.Lock()
	c.base = ctx
	c.mu.Unlock()
	defer c.drain()
	tick := time.NewTicker(CheckEvery)
	defer tick.Stop()
	for {
		c.lookForCheck(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-c.nudge:
		}
	}
}

// lookForCheck makes a check when one is due, and waits for it: the first,
// with none kept; one of settings changed since the kept answer came; the
// day's, once it is the time Settings › Server sets and the kept answer is
// from before; and one again after DNS did not answer, once its wait is
// over. The worker's looks are a minute apart, give or take a little, so the
// look within half a minute of the wait's end is taken as at it.
func (c *Checker) lookForCheck(ctx context.Context) {
	v := c.settings.Current()
	s := SubjectOf(v)
	now := c.opts.Now()
	due := lastDue(now, v)
	c.mu.Lock()
	if kept := c.kept; kept != nil && kept.Subject == s && !kept.At.Before(due) &&
		(kept.failures == 0 || now.Add(CheckEvery/2).Before(kept.again)) {
		c.mu.Unlock()
		return
	}
	f := c.start(s)
	c.mu.Unlock()
	select {
	case <-f.done:
	case <-ctx.Done():
	}
}

// lastDue is when the day's check was last due at now: the latest of the time
// Settings › Server sets, where the business is, at or before now; where
// Settings › General names no zone this server knows, UTC's.
func lastDue(now time.Time, v settings.Values) time.Time {
	zone, err := time.LoadLocation(v.General.TimeZone)
	if err != nil {
		zone = time.UTC
	}
	at := now.In(zone)
	due := v.Server.RunAt(jobs.DomainCheck, at)
	if due.After(now) {
		due = v.Server.RunAt(jobs.DomainCheck, at.AddDate(0, 0, -1))
	}
	return due
}

// retryAfter is how long after a check that DNS did not answer, the
// failures-th of the same in a row, the next is made: CheckEvery after the
// first, twice as long after each that follows, and retryMost at the most.
func retryAfter(failures int) time.Duration {
	wait := CheckEvery
	for range failures - 1 {
		wait *= 2
		if wait >= retryMost {
			return retryMost
		}
	}
	return wait
}

// start makes a check of s, or joins the one of s under way. Whoever calls it
// holds c.mu since it looked at the answer that is kept: a check that ended
// between the two would be made again at once.
func (c *Checker) start(s Subject) *flight {
	if f, ok := c.flights[s]; ok {
		return f
	}
	f := &flight{done: make(chan struct{})}
	c.flights[s] = f
	go c.make(c.base, s, f)
	return f
}

// make checks s under base, and records and keeps the answer, unless the
// server is stopping, when DNS was not asked through, or the settings
// changed meanwhile, when it is an answer of what is no longer checked.
// Whoever waited for it has it all the same, once it is recorded, so that
// Settings › Server says what Sending mail does.
func (c *Checker) make(base context.Context, s Subject, f *flight) {
	began := c.opts.Now()
	ctx, cancel := context.WithTimeout(base, c.opts.Timeout)
	a := Look(ctx, c.r, s)
	cancel()
	f.check = Check{Answer: a, Subject: s, At: c.opts.Now(), StandIn: c.opts.StandIn}
	keep := SubjectOf(c.settings.Current()) == s && base.Err() == nil
	if keep {
		c.backOff(&f.check, began)
		c.record(base, f.check)
	}
	c.mu.Lock()
	delete(c.flights, s)
	if keep {
		c.kept = &f.check
	}
	c.mu.Unlock()
	close(f.done)
}

// backOff counts check, which began at began, among the checks of its
// subject in a row that DNS did not answer, and sets when it is made again:
// a check that DNS answered, or the first of a subject other than the kept
// answer's, starts the count again.
func (c *Checker) backOff(check *Check, began time.Time) {
	if check.Trouble() == nil {
		return
	}
	check.failures = 1
	c.mu.Lock()
	if c.kept != nil && c.kept.Subject == check.Subject {
		check.failures += c.kept.failures
	}
	c.mu.Unlock()
	check.again = began.Add(retryAfter(check.failures))
}

// record says how the check fared on Settings › Server: how many of SPF,
// DKIM and DMARC need a look, or, when DNS did not answer, that the check is
// in trouble, which is checked again once its wait is over.
func (c *Checker) record(ctx context.Context, check Check) {
	trouble := check.Trouble()
	if trouble != nil {
		c.log.Warn("could not check the domain email is from; checking again later",
			"domain", check.Domain, "error", trouble, "again_in", retryAfter(check.failures))
	} else {
		c.log.Debug("checked the domain email is from", "domain", check.Domain, "server", check.Server,
			"spf", check.SPF.Result, "dkim", check.DKIM.Result, "dmarc", check.DMARC.Result)
	}
	switch {
	case c.opts.Runs == nil:
	case trouble != nil:
		c.opts.Runs.Failed(ctx, jobs.DomainCheck, trouble)
	default:
		c.opts.Runs.Counted(ctx, jobs.DomainCheck, check.NeedLook())
	}
}

// wait waits for the check's answer, for as long as ctx lasts.
func (f *flight) wait(ctx context.Context) (Check, error) {
	select {
	case <-f.done:
		return f.check, nil
	case <-ctx.Done():
		return Check{}, fmt.Errorf("wait for the domain check: %w", ctx.Err())
	}
}

// drain waits for the checks under way, which end soon once the server
// stops, so that none records its run after the database has gone.
func (c *Checker) drain() {
	c.mu.Lock()
	under := make([]*flight, 0, len(c.flights))
	for _, f := range c.flights {
		under = append(under, f)
	}
	c.mu.Unlock()
	for _, f := range under {
		<-f.done
	}
}
