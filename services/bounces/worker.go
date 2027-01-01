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

// Package bounces reads the notices mail servers send back about email they
// could not deliver, from the mailbox they come to, and has each marked on
// the email it is about (mail.Service's Bounced).
//
// The mailbox is any the business has: the one of the address its email is
// from, which notices come to unless Settings › Sending mail gives them
// another. So nothing in it is changed, moved or marked read, and of a
// message that is no notice nothing is read but three of its headers.
package bounces

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/mail"
)

const (
	// Every is how often the mailbox is looked in, which is what Settings ›
	// Server counts the worker late from.
	Every = 5 * time.Minute
	// firstLook is how far back the first look goes, as the server starts or
	// the mailbox changes: longer than any mail server tries an email for
	// before it gives up on it and says so.
	firstLook = 7 * 24 * time.Hour
	// batch is how many messages are judged at a time.
	batch = 200
)

// Emails records what a notice says of an email (mail.Service).
type Emails interface {
	Bounced(ctx context.Context, b mail.Bounce) (bool, error)
}

// Runs records how each look at the mailbox went, for Settings › Server
// (jobs.Runs).
type Runs interface {
	Counted(ctx context.Context, name string, n int)
	Failed(ctx context.Context, name string, problem error)
}

// Options configure the worker.
type Options struct {
	// Runs records each look; nil records none.
	Runs Runs
	// Now is the clock; nil means db.Now.
	Now func() time.Time
}

// Worker looks in the mailbox. Each instance looks for itself, and each
// notice is recorded once however many read it, so no instance need know
// what another has read; where one got to is kept in memory, and a restart
// looks a week back again.
type Worker struct {
	emails Emails
	opts   Options
	log    *slog.Logger
	nudge  chan struct{}

	mu sync.Mutex
	// box is the mailbox to look in; nil while notices are not read.
	box *Mailbox

	// read is where the last look got to, and problem what stopped it, for
	// the log to say it once. Only Run's goroutine has them.
	read    place
	problem string
}

// place is how far a mailbox has been read: up to the message numbered uid,
// in the folder numbered as validity says.
type place struct {
	box      Mailbox
	validity uint64
	uid      uint64
}

// New returns a worker that looks nowhere until Configure gives it a mailbox.
func New(e Emails, opts Options, log *slog.Logger) *Worker {
	if opts.Now == nil {
		opts.Now = db.Now
	}
	return &Worker{emails: e, opts: opts, log: log.With("component", "bounces"), nudge: make(chan struct{}, 1)}
}

// Configure changes the mailbox to look in, nil for none, and has a new one
// looked in at once.
func (w *Worker) Configure(box *Mailbox) {
	w.mu.Lock()
	was := w.box
	w.box = box
	w.mu.Unlock()
	if box == nil || was != nil && *was == *box {
		return
	}
	select {
	case w.nudge <- struct{}{}:
	default:
	}
}

// Run looks in the mailbox as the server starts, every Every and as soon as
// it is given another, until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	tick := time.NewTicker(Every)
	defer tick.Stop()
	for {
		w.RunOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-w.nudge:
		}
	}
}

// RunOnce looks in the mailbox, when there is one, and records how it went.
func (w *Worker) RunOnce(ctx context.Context) {
	w.mu.Lock()
	box := w.box
	w.mu.Unlock()
	if box == nil {
		return
	}
	n, err := w.look(ctx, *box)
	if ctx.Err() != nil {
		return // stopped, which is no trouble of the mailbox's
	}
	problem := ""
	if err != nil {
		problem = err.Error()
	}
	if problem != w.problem && problem != "" {
		w.log.Warn("the notices about bounced email could not be read; the mailbox is looked in again", "error", err)
	}
	w.problem = problem
	switch {
	case w.opts.Runs == nil:
	case err != nil:
		w.opts.Runs.Failed(ctx, jobs.Bounces, err)
	default:
		w.opts.Runs.Counted(ctx, jobs.Bounces, n)
	}
}

// look reads what came to box since the last look, or in the week before the
// first, and has what each notice says recorded. It says how many emails had
// anything new recorded.
//
// How far it got is kept message by message, so that a look that stops
// halfway, as the database not answering stops one, goes on from there.
func (w *Worker) look(ctx context.Context, box Mailbox) (int, error) {
	c, err := open(ctx, box)
	if err != nil {
		return 0, err
	}
	defer c.close()
	f, err := c.examine(box.Folder)
	if err != nil {
		return 0, err
	}
	since := fmt.Sprintf("UID %d:*", w.read.uid+1)
	if w.read.box != box || w.read.validity != f.validity || w.read.uid == 0 {
		w.read = place{box: box, validity: f.validity}
		since = "SINCE " + w.opts.Now().UTC().Add(-firstLook).Format("2-Jan-2006")
	}
	uids, err := c.search(since)
	if err != nil {
		return 0, err
	}
	// A search up to the last message always finds that one, read or not.
	uids = slices.DeleteFunc(uids, func(uid uint64) bool { return uid <= w.read.uid })
	n := 0
	for some := range slices.Chunk(uids, batch) {
		messages, err := c.messages(some)
		if err != nil {
			return n, err
		}
		for _, m := range messages {
			recorded, err := w.judge(ctx, c, m)
			if err != nil {
				return n, err
			}
			if recorded {
				n++
			}
			w.read.uid = m.uid
		}
		// Those gone since the search are done with as well.
		w.read.uid = some[len(some)-1]
	}
	return n, nil
}

// judge has what m says recorded when it is a notice, and says whether it was
// anything new.
func (w *Worker) judge(ctx context.Context, c *client, m message) (bool, error) {
	if !isNotice(m.header) {
		return false, nil
	}
	raw, err := c.notice(m.uid)
	if err != nil {
		return false, err
	}
	b, ok := read(raw)
	if !ok {
		return false, nil
	}
	b.At = m.at
	if b.At.IsZero() {
		b.At = w.opts.Now()
	}
	return w.emails.Bounced(ctx, b)
}

// Try signs in to box and opens its folder, and says how many messages are
// in it: what Settings › Sending mail tries before it is saved. Why it could
// not is a Refusal.
func Try(ctx context.Context, box Mailbox) (messages int, err error) {
	c, err := open(ctx, box)
	if err != nil {
		return 0, err
	}
	defer c.close()
	f, err := c.examine(box.Folder)
	return f.messages, err
}
