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

package mail

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/testsupport"
)

// fakeSender keeps what it sends, and first fails with each of fail in turn
// (a nil entry is a success).
type fakeSender struct {
	mu   sync.Mutex
	sent []Envelope
	fail []error
}

func (f *fakeSender) Send(_ context.Context, e Envelope) (Receipt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.fail) > 0 {
		err := f.fail[0]
		f.fail = f.fail[1:]
		if err != nil {
			return Receipt{}, err
		}
	}
	f.sent = append(f.sent, e)
	return Receipt{MessageID: fmt.Sprintf("<%d@fjord.example>", len(f.sent)), Reply: "250 2.0.0 Ok: queued as FAKE42"}, nil
}

func (f *fakeSender) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

// harness is an outbox and its worker over a test database, with a clock the
// test moves.
type harness struct {
	t      *testing.T
	db     *gorm.DB
	outbox *Outbox
	worker *Worker
	sender *fakeSender
	runs   *jobs.Runs
	now    time.Time
}

// start is when the tests' clock starts.
var start = time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)

func newHarness(t *testing.T) *harness {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	keys, err := secrets.New(config.DevelopmentSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	r := newRenderer(t, fjordWorks())
	h := &harness{t: t, db: gdb, sender: &fakeSender{}, now: start}
	clock := func() time.Time { return h.now }
	h.outbox = NewOutbox(keys, r, clock)
	h.runs = jobs.New(gdb, jobs.Options{Now: clock}, testsupport.Logger())
	h.worker = NewWorker(gdb, keys, r, WorkerOptions{Now: clock, Runs: h.runs}, testsupport.Logger())
	h.worker.Configure(h.delivery())
	return h
}

// delivery is Fjord Works's, through the fake sender.
func (h *harness) delivery() Delivery {
	return Delivery{Sender: h.sender, From: mail.Address{Name: "Fjord Works", Address: "billing@fjord.example"},
		ReplyTo: "replies@fjord.example", KeepTrying: 24 * time.Hour}
}

// test is the test email to Sam Ortiz.
func test() Message {
	return Message{Template: TemplateTest, To: mail.Address{Name: "Sam Ortiz", Address: "sam@fjord.example"},
		Params: samples[TemplateTest]}
}

// queue queues m in a change of its own, and says which email it is.
func (h *harness) queue(m Message) uint64 {
	h.t.Helper()
	err := db.WithTx(h.t.Context(), h.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return h.outbox.Queue(h.t.Context(), tx, m)
	})
	if err != nil {
		h.t.Fatal(err)
	}
	var e models.Email
	if err := h.db.Order("id desc").First(&e).Error; err != nil {
		h.t.Fatal(err)
	}
	return e.ID
}

func (h *harness) run() {
	h.t.Helper()
	if _, err := h.worker.RunOnce(h.t.Context()); err != nil {
		h.t.Fatal(err)
	}
}

// look is one look at the outbox as Run makes it, recorded, and how the
// worker stands after it.
func (h *harness) look() models.JobRun {
	h.t.Helper()
	p, err := h.worker.RunOnce(h.t.Context())
	h.worker.record(h.t.Context(), p, err)
	all, err := h.runs.All(h.t.Context())
	if err != nil {
		h.t.Fatal(err)
	}
	return all[jobs.Mail]
}

func (h *harness) email(id uint64) models.Email {
	h.t.Helper()
	var e models.Email
	if err := h.db.First(&e, id).Error; err != nil {
		h.t.Fatal(err)
	}
	return e
}

// tries are an email's attempts, as "result: reply".
func (h *harness) tries(id uint64) []string {
	h.t.Helper()
	var all []models.EmailAttempt
	if err := h.db.Where("email_id = ?", id).Order("id").Find(&all).Error; err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for _, a := range all {
		out = append(out, a.Result+": "+a.Reply)
	}
	return out
}

func TestAnEmailIsSent(t *testing.T) {
	h := newHarness(t)
	id := h.queue(test())

	// Waiting, with what it needs sealed.
	e := h.email(id)
	if e.Status != models.EmailQueued || e.Subject != "A test from BillCycle" || e.Language != "en" ||
		e.ToName != "Sam Ortiz" || e.ParamsSealed == "" || strings.Contains(e.ParamsSealed, "Sam Ortiz") {
		t.Fatalf("queued %+v", e)
	}

	h.run()
	if h.sender.count() != 1 {
		t.Fatalf("sent %d", h.sender.count())
	}
	got := h.sender.sent[0]
	if got.From.Address != "billing@fjord.example" || got.ReplyTo != "replies@fjord.example" ||
		got.To.Address != "sam@fjord.example" || got.Subject != "A test from BillCycle" ||
		!strings.Contains(got.HTML, "Sam Ortiz sent this test") || !strings.Contains(got.Text, "Sam Ortiz sent this test") {
		t.Fatalf("envelope %+v", got)
	}

	// Done with: what it carried is cleared, and its one try recorded.
	e = h.email(id)
	if e.Status != models.EmailSent || e.ParamsSealed != "" || e.NextAttemptAt != nil || e.Attempts != 1 ||
		e.MessageID != "<1@fjord.example>" || e.SentAt == nil || !e.SentAt.Equal(start) {
		t.Fatalf("sent %+v", e)
	}
	if got := h.tries(id); len(got) != 1 || got[0] != "sent: 250 2.0.0 Ok: queued as FAKE42" {
		t.Fatalf("tries %q", got)
	}

	// Looked at again, it is not sent again.
	h.run()
	if h.sender.count() != 1 {
		t.Fatal("sent twice")
	}
}

// An email is queued with its change, or not at all; and one that must go
// once goes once.
func TestQueuedWithItsChange(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	err := db.WithTx(ctx, h.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := h.outbox.Queue(ctx, tx, test()); err != nil {
			return err
		}
		return errors.New("the change failed")
	})
	if err == nil {
		t.Fatal("the change went through")
	}
	var n int64
	h.db.Model(&models.Email{}).Count(&n)
	if n != 0 {
		t.Fatalf("%d emails queued by a change that failed", n)
	}

	once := test()
	once.DedupeKey = "test:1"
	h.queue(once)
	h.queue(once)
	h.db.Model(&models.Email{}).Count(&n)
	if n != 1 {
		t.Fatalf("%d emails for one key", n)
	}

	unknown := test()
	unknown.Template = "no_such_email"
	err = db.WithTx(ctx, h.db, db.DefaultRetries, func(tx *gorm.DB) error { return h.outbox.Queue(ctx, tx, unknown) })
	if err == nil {
		t.Fatal("queued an email with no template")
	}
}

// With no server, or no address to send from, the outbox waits, untried,
// and goes once there is.
func TestTheOutboxWaitsForAServer(t *testing.T) {
	h := newHarness(t)
	for _, d := range []Delivery{{From: h.delivery().From, KeepTrying: time.Hour}, {Sender: h.sender, KeepTrying: time.Hour}} {
		h.worker.Configure(d)
		id := h.queue(test())
		h.now = h.now.Add(48 * time.Hour)
		h.run()
		if e := h.email(id); e.Status != models.EmailQueued || e.Attempts != 0 || h.sender.count() != 0 {
			t.Fatalf("with %+v: %+v", d, e)
		}
	}
	h.worker.Configure(h.delivery())
	h.run()
	if h.sender.count() != 2 {
		t.Fatalf("sent %d once there was a server", h.sender.count())
	}
}

// An email the server does not take is tried again a minute on, then every
// five minutes, until "keep trying" runs out.
func TestTriedAgainUntilGivenUp(t *testing.T) {
	h := newHarness(t)
	busy := errors.New("mail.fjord.example refused the address sam@fjord.example: 452 4.2.2 Mailbox full")
	h.sender.fail = []error{busy, busy}
	id := h.queue(test())

	h.run()
	e := h.email(id)
	if e.Status != models.EmailQueued || e.Attempts != 1 || !e.NextAttemptAt.Equal(start.Add(time.Minute)) ||
		e.LastError != busy.Error() || e.ParamsSealed == "" {
		t.Fatalf("after one try: %+v", e)
	}
	// Not before its time.
	h.now = start.Add(30 * time.Second)
	h.run()
	if h.email(id).Attempts != 1 {
		t.Fatal("tried again too soon")
	}
	h.now = start.Add(time.Minute)
	h.run()
	if e := h.email(id); e.Attempts != 2 || !e.NextAttemptAt.Equal(h.now.Add(5*time.Minute)) {
		t.Fatalf("after two tries: %+v", e)
	}
	h.now = h.now.Add(5 * time.Minute)
	h.run()
	if e := h.email(id); e.Status != models.EmailSent || e.LastError != "" {
		t.Fatalf("after three tries: %+v", e)
	}
	if got := h.tries(id); len(got) != 3 || got[0] != "retry: "+busy.Error() || !strings.HasPrefix(got[2], "sent:") {
		t.Fatalf("tries %q", got)
	}

	// One that goes on failing is given up on once a day has passed since it
	// was queued, and says so.
	h.sender.fail = []error{busy, busy}
	id = h.queue(test())
	h.run()
	h.now = h.now.Add(24 * time.Hour)
	h.run()
	e = h.email(id)
	if e.Status != models.EmailFailed || e.ParamsSealed != "" || e.NextAttemptAt != nil ||
		e.LastError != "gave up after trying for 24 hours: "+busy.Error() {
		t.Fatalf("given up on: %+v", e)
	}
	if got := h.tries(id); len(got) != 2 || !strings.HasPrefix(got[1], "failed: gave up after trying for 24 hours") {
		t.Fatalf("tries %q", got)
	}
}

// An email the server refuses for good is not tried again; nor is one that
// cannot be written.
func TestRefusedForGood(t *testing.T) {
	h := newHarness(t)
	h.sender.fail = []error{permanent(errors.New("mail.fjord.example refused the address sam@fjord.example: 550 5.1.1 No such user"))}
	id := h.queue(test())
	h.run()
	if e := h.email(id); e.Status != models.EmailFailed || e.Attempts != 1 || e.ParamsSealed != "" ||
		!strings.Contains(e.LastError, "550 5.1.1 No such user") {
		t.Fatalf("refused: %+v", e)
	}

	// Queued with what its subject needs but not its message.
	broken := test()
	broken.Params = map[string]any{"by": "Sam Ortiz"}
	id = h.queue(broken)
	h.run()
	if e := h.email(id); e.Status != models.EmailFailed || !strings.Contains(e.LastError, "map has no entry for key") {
		t.Fatalf("one that cannot be written: %+v", e)
	}
	if h.sender.count() != 0 {
		t.Fatal("sent")
	}
}

// When the server itself is the trouble, the pass stops: the others would
// only meet it too, and wait their turn.
func TestAServerDownStopsThePass(t *testing.T) {
	h := newHarness(t)
	down := serverError{errors.New("could not reach mail.fjord.example:587: it did not answer in time")}
	h.sender.fail = []error{down, down}
	first, second := h.queue(test()), h.queue(test())
	h.run()
	if a, b := h.email(first), h.email(second); a.Attempts != 1 || b.Attempts != 0 || b.NextAttemptAt.After(start) {
		t.Fatalf("after the server did not answer: %+v and %+v", a, b)
	}
	// The next look tries the other first, as the first now waits a minute.
	h.run()
	if b := h.email(second); b.Attempts != 1 {
		t.Fatalf("the other: %+v", b)
	}
}

// The worker records how it fares, for Settings › Server: in trouble from the
// first look that finds the server down until a look gets past it, through
// the looks between tries that find nothing due; and out of it once nothing
// waits, as when the email that met the trouble is given up on.
func TestTheWorkerRecordsHowItFares(t *testing.T) {
	h := newHarness(t)
	down := serverError{errors.New("could not reach mail.fjord.example:587: it did not answer in time")}
	steps := []struct {
		name   string
		after  time.Duration
		before func()
		want   string
	}{
		{"nothing to send", 0, nil, "running"},
		{"the server is down", 0, func() { h.sender.fail = []error{down}; h.queue(test()) },
			"failing since 15:00:00: " + down.Error()},
		{"nothing due before the next try", 30 * time.Second, nil, "failing since 15:00:00: " + down.Error()},
		{"the server takes it at the next try", time.Minute, nil, "running"},
		{"down again", 2 * time.Minute, func() { h.sender.fail = []error{down, down}; h.queue(test()) },
			"failing since 15:02:00: " + down.Error()},
		{"given up on a day later, the server still down", 2*time.Minute + 24*time.Hour, nil,
			"failing since 15:02:00: " + down.Error()},
		{"nothing waits", 2*time.Minute + 24*time.Hour + 10*time.Second, nil, "running"},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			h.now = start.Add(s.after)
			if s.before != nil {
				s.before()
			}
			r := h.look()
			got := "running"
			if r.FailingSince != nil {
				got = "failing since " + r.FailingSince.UTC().Format("15:04:05") + ": " + r.Problem
			}
			if got != s.want || !r.LastRunAt.Equal(h.now) {
				t.Fatalf("after the look at %s: %s, last run %s; want %s", h.now.Format("15:04:05"), got,
					r.LastRunAt.UTC().Format("15:04:05"), s.want)
			}
		})
	}
}

// An email whose link has run out is not sent, server or not.
func TestALinkThatRanOutIsNotSent(t *testing.T) {
	h := newHarness(t)
	h.worker.Configure(Delivery{})
	m := test()
	expires := start.Add(15 * time.Minute)
	m.Expires = &expires
	id := h.queue(m)
	h.run()
	if e := h.email(id); e.Status != models.EmailQueued {
		t.Fatalf("before it ran out: %+v", e)
	}
	h.now = expires
	h.run()
	e := h.email(id)
	if e.Status != models.EmailFailed || e.Attempts != 0 || e.ParamsSealed != "" || !strings.Contains(e.LastError, "ran out") {
		t.Fatalf("once it ran out: %+v", e)
	}
	if got := h.tries(id); len(got) != 1 || !strings.HasPrefix(got[0], "failed: the link in it ran out") {
		t.Fatalf("tries %q", got)
	}
}

// An email claimed by one instance is not sent by another.
func TestAnEmailIsSentOnce(t *testing.T) {
	h := newHarness(t)
	id := h.queue(test())
	other := NewWorker(h.db, h.worker.secrets, h.worker.renderer, WorkerOptions{Now: func() time.Time { return h.now }},
		testsupport.Logger())
	sender := &fakeSender{}
	other.Configure(Delivery{Sender: sender, From: h.delivery().From, KeepTrying: time.Hour})

	// The other instance has claimed it, and is still sending it.
	if err := h.db.Model(&models.Email{}).Where("id = ?", id).
		Updates(map[string]any{"next_attempt_at": start.Add(claimFor), "attempts": 1}).Error; err != nil {
		t.Fatal(err)
	}
	h.run()
	if h.sender.count() != 0 {
		t.Fatal("sent an email another instance had")
	}
	// It stopped without a word: once the claim runs out, it goes.
	h.now = start.Add(claimFor)
	h.run()
	if h.sender.count() != 1 || sender.count() != 0 {
		t.Fatalf("sent %d and %d", h.sender.count(), sender.count())
	}
}

// Run sends what is queued at once when nudged, and stops when told.
func TestRunSendsWhenNudged(t *testing.T) {
	h := newHarness(t)
	h.outbox.OnQueue(h.worker.Nudge)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		h.worker.Run(ctx)
		close(done)
	}()
	h.queue(test())
	deadline := time.Now().Add(5 * time.Second)
	for h.sender.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if h.sender.count() != 1 {
		t.Fatal("not sent when nudged")
	}
	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run went on after it was stopped")
	}
}

func TestFormatSpan(t *testing.T) {
	for d, want := range map[time.Duration]string{
		time.Hour: "an hour", 24 * time.Hour: "24 hours", 72 * time.Hour: "3 days", 90 * time.Minute: "1h30m0s",
	} {
		if got := formatSpan(d); got != want {
			t.Errorf("formatSpan(%s) = %q, want %q", d, got, want)
		}
	}
}
