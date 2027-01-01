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

package maildomain_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/services/maildomain"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// rules are the settings as a test has them: mail from example.com through
// the test's server, for a business in New York.
type rules struct {
	mu sync.Mutex
	v  settings.Values
}

func newRules() *rules {
	v := settings.FromConfig(config.Config{})
	v.General.TimeZone = "America/New_York"
	v.General.BillingEmail = "accounts@example.org"
	v.Mail.FromAddress = from
	v.Mail.SMTPHost = server
	return &rules{v: v}
}

func (r *rules) Current() settings.Values {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.v
}

// set changes the settings as change says.
func (r *rules) set(change func(*settings.Values)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(&r.v)
}

// clock is the time as a test has it, which it moves on as it goes.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) set(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = at
}

// looks are the runs the checker records, in the order it records them.
type looks struct{ ran chan string }

func newLooks() *looks { return &looks{ran: make(chan string, 8)} }

func (l *looks) Counted(_ context.Context, name string, n int) {
	l.ran <- fmt.Sprintf("%s: counted %d", name, n)
}

func (l *looks) Failed(_ context.Context, name string, err error) {
	l.ran <- fmt.Sprintf("%s: failed: %v", name, err)
}

// next fails the test unless the next run went as want says.
func (l *looks) next(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-l.ran:
		if got != want {
			t.Errorf("the run: %q, want %q", got, want)
		}
	case <-time.After(time.Minute):
		t.Fatalf("no run, want %q", want)
	}
}

// quiet fails the test if a run was recorded.
func (l *looks) quiet(t *testing.T) {
	t.Helper()
	select {
	case got := <-l.ran:
		t.Fatalf("recorded %q", got)
	default:
	}
}

// held is a zone whose TXT lookups of one name wait until released, or until
// the check runs out of time, when DNS has not answered.
type held struct {
	*zone
	name    string
	reached chan struct{}
	release chan struct{}
}

func hold(z *zone, name string) *held {
	return &held{zone: z, name: name, reached: make(chan struct{}, 1), release: make(chan struct{})}
}

func (h *held) LookupTXT(ctx context.Context, name string) ([]string, error) {
	if name == h.name {
		select {
		case h.reached <- struct{}{}:
		default:
		}
		select {
		case <-h.release:
		case <-ctx.Done():
			return nil, &net.DNSError{Err: "i/o timeout", Name: name, Server: "192.0.2.53:53", IsTimeout: true}
		}
	}
	return h.zone.LookupTXT(ctx, name)
}

// waitAsked waits until the held name is asked for.
func (h *held) waitAsked(t *testing.T) {
	t.Helper()
	select {
	case <-h.reached:
	case <-time.After(time.Minute):
		t.Fatalf("%s was never looked up", h.name)
	}
}

// passing is a zone in which the test's server may send for example.com,
// whose DMARC record asks nothing of receivers.
func passing() *zone {
	return newZone(records{
		"example.com":        {"v=spf1 ip4:192.0.2.0/24 -all"},
		"_dmarc.example.com": {"v=DMARC1; p=none"},
	}, nil, nil)
}

func TestTheCheckerKeepsItsAnswer(t *testing.T) {
	z := passing()
	r := newRules()
	at := &clock{at: time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)}
	l := newLooks()
	c := maildomain.New(z, r, maildomain.Options{Runs: l, Now: at.now}, testsupport.Logger())

	// The first answer is a check, recorded with what needs a look: DMARC's
	// p=none, as DKIM has no selector to look under.
	got, err := c.Answer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.State != maildomain.Checked || got.SPF.Result != maildomain.SPFPass ||
		got.DMARC.Result != maildomain.DMARCNone || got.DKIM.Result != maildomain.DKIMNoSelector ||
		!got.At.Equal(at.now()) || got.Subject != subject || got.StandIn {
		t.Fatalf("Answer = %+v", got)
	}
	l.next(t, "domain_check: counted 1")

	// The next is the one kept, until the settings change.
	asked := len(z.asked)
	at.set(at.now().Add(time.Hour))
	if again, err := c.Answer(t.Context()); err != nil || again != got || len(z.asked) != asked {
		t.Fatalf("again: %+v, %v, after %d lookups, want the first with none", again, err, len(z.asked)-asked)
	}
	l.quiet(t)

	// Check again checks again.
	z.txt["_dmarc.example.com"] = []string{"v=DMARC1; p=reject"}
	fresh, err := c.Check(t.Context())
	if err != nil || fresh.DMARC.Result != maildomain.DMARCReject || !fresh.At.Equal(at.now()) {
		t.Fatalf("Check = %+v, %v", fresh, err)
	}
	l.next(t, "domain_check: counted 0")
	if kept, err := c.Answer(t.Context()); err != nil || kept != fresh {
		t.Fatalf("after Check: %+v, %v", kept, err)
	}

	// A change to what is checked has the next answer check it.
	r.set(func(v *settings.Values) { v.Mail.SMTPHost = "smtp.example.org" })
	moved, err := c.Answer(t.Context())
	if err != nil || moved.Server != "smtp.example.org" || moved.SPF.Result != maildomain.SPFCannotTell ||
		moved.SPF.Why != maildomain.WhyNoAddress {
		t.Fatalf("after the server moved: %+v, %v", moved, err)
	}
	l.next(t, "domain_check: counted 0")
}

// What the settings have checked: the from address, or the billing email
// without one, the address bounced email goes to, the server, which is a
// relay on this server when it keeps no connection private, and the selector
// DKIM signs with.
func TestSubjectOf(t *testing.T) {
	tests := []struct {
		name   string
		change func(*settings.Values)
		want   maildomain.Subject
	}{
		{name: "as set", change: func(*settings.Values) {}, want: subject},
		{name: "from the billing email", change: func(v *settings.Values) { v.Mail.FromAddress = "" },
			want: maildomain.Subject{From: "accounts@example.org", Server: server}},
		{name: "through a relay", change: func(v *settings.Values) {
			v.Mail.SMTPHost, v.Mail.SMTPSecurity = "localhost", "none"
		}, want: maildomain.Subject{From: from, Server: "localhost", Relay: true}},
		{name: "through no server", change: func(v *settings.Values) { v.Mail.SMTPHost = "" },
			want: maildomain.Subject{From: from}},
		{name: "with a selector", change: func(v *settings.Values) { v.Mail.DKIMSelector = "s1" },
			want: maildomain.Subject{From: from, Server: server, Selector: "s1"}},
		{name: "with an address for bounced email", change: func(v *settings.Values) {
			v.Mail.BounceAddress = "bounces@example.org"
		}, want: maildomain.Subject{From: from, Bounces: "bounces@example.org", Server: server}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRules()
			r.set(tt.change)
			if got := maildomain.SubjectOf(r.Current()); got != tt.want {
				t.Fatalf("SubjectOf = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// With no server, nothing is looked up, and nothing needs a look.
func TestTheCheckerWithNoServer(t *testing.T) {
	z := passing()
	r := newRules()
	r.set(func(v *settings.Values) { v.Mail.SMTPHost = "" })
	l := newLooks()
	c := maildomain.New(z, r, maildomain.Options{Runs: l, StandIn: true}, testsupport.Logger())
	got, err := c.Answer(t.Context())
	if err != nil || got.State != maildomain.NoServer || !got.StandIn || got.At.IsZero() || len(z.asked) != 0 {
		t.Fatalf("Answer = %+v, %v, after %q", got, err, z.asked)
	}
	l.next(t, "domain_check: counted 0")
}

// The worker checks at first, then each day at its time where the business
// is, 6:00 until another is set, again after DNS did not answer, and whenever
// what is checked changes.
func TestTheCheckerChecksEachDay(t *testing.T) {
	z := passing()
	r := newRules()
	// 10:00 in New York.
	at := &clock{at: time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)}
	l := newLooks()
	c := maildomain.New(z, r, maildomain.Options{Runs: l, Now: at.now}, testsupport.Logger())
	look := func(t *testing.T, when time.Time, checks bool) {
		t.Helper()
		at.set(when)
		before := z.lookups("TXT")
		c.LookForCheck(t.Context())
		if checked := z.lookups("TXT") > before; checked != checks {
			t.Fatalf("at %v: checked %t, want %t", when, checked, checks)
		}
	}

	look(t, at.now(), true)
	l.next(t, "domain_check: counted 1")
	look(t, at.now().Add(time.Minute), false)
	// 5:59 the next morning, then 6:00.
	look(t, time.Date(2026, 12, 9, 10, 59, 0, 0, time.UTC), false)
	look(t, time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC), true)
	l.next(t, "domain_check: counted 1")
	look(t, time.Date(2026, 12, 9, 11, 1, 0, 0, time.UTC), false)
	look(t, time.Date(2026, 12, 10, 10, 30, 0, 0, time.UTC), false)
	l.quiet(t)

	// DNS not answering is trouble, which is checked again a minute after,
	// then two minutes after that, until DNS answers.
	r.set(func(v *settings.Values) { v.Mail.FromAddress = "billing@mail.example.com" })
	z.setDown("_dmarc.mail.example.com", true)
	look(t, time.Date(2026, 12, 10, 10, 31, 0, 0, time.UTC), true)
	l.next(t, "domain_check: failed: DMARC could not be looked up: lookup _dmarc.mail.example.com on "+
		"192.0.2.53:53: i/o timeout")
	look(t, time.Date(2026, 12, 10, 10, 32, 0, 0, time.UTC), true)
	l.next(t, "domain_check: failed: DMARC could not be looked up: lookup _dmarc.mail.example.com on "+
		"192.0.2.53:53: i/o timeout")
	look(t, time.Date(2026, 12, 10, 10, 33, 0, 0, time.UTC), false)
	// Answered, SPF has no record for the subdomain, and DMARC is p=none by
	// the organization's.
	z.setDown("_dmarc.mail.example.com", false)
	look(t, time.Date(2026, 12, 10, 10, 34, 0, 0, time.UTC), true)
	l.next(t, "domain_check: counted 2")
	look(t, time.Date(2026, 12, 10, 10, 35, 0, 0, time.UTC), false)

	// A business in a zone this server does not know has its mornings at
	// 6:00 UTC.
	r.set(func(v *settings.Values) { v.General.TimeZone = "Nowhere/Else" })
	look(t, time.Date(2026, 12, 11, 5, 59, 0, 0, time.UTC), false)
	look(t, time.Date(2026, 12, 11, 6, 0, 0, 0, time.UTC), true)
	l.next(t, "domain_check: counted 2")

	// At another time once Settings › Server sets one.
	r.set(func(v *settings.Values) { v.Server.DomainCheckAt = "18:30" })
	look(t, time.Date(2026, 12, 11, 18, 29, 0, 0, time.UTC), false)
	look(t, time.Date(2026, 12, 11, 18, 30, 0, 0, time.UTC), true)
	l.next(t, "domain_check: counted 2")
	look(t, time.Date(2026, 12, 12, 18, 29, 0, 0, time.UTC), false)
}

// While DNS does not answer, the worker checks again a minute after, then
// after twice as long each time it still does not, up to an hour, recording
// each check. An answer, or a change to what is checked, starts the wait
// again from a minute.
func TestTheCheckerWaitsLongerWhileDNSDoesNotAnswer(t *testing.T) {
	const failed = "domain_check: failed: DMARC could not be looked up: lookup _dmarc.example.com on " +
		"192.0.2.53:53: i/o timeout"
	z := passing()
	z.setDown("_dmarc.example.com", true)
	r := newRules()
	// 10:00 in New York, hours before the next morning's check.
	start := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	at := &clock{at: start}
	l := newLooks()
	c := maildomain.New(z, r, maildomain.Options{Runs: l, Now: at.now}, testsupport.Logger())
	// look is the worker's look at when, which checks or not as want says:
	// the run the check records, or "" for none.
	look := func(t *testing.T, when time.Time, want string) {
		t.Helper()
		at.set(when)
		before := z.lookups("TXT")
		c.LookForCheck(t.Context())
		if checked := z.lookups("TXT") > before; checked != (want != "") {
			t.Fatalf("at %s: checked %t, want %t", when.Format(time.TimeOnly), checked, want != "")
		}
		if want != "" {
			l.next(t, want)
		}
	}

	// The first wait is a minute, to within half of one, as the worker's
	// looks are a minute apart, give or take a little.
	look(t, start, failed)
	look(t, start.Add(29*time.Second), "")
	last := start.Add(30 * time.Second)
	look(t, last, failed)
	// Each wait after is twice the last, up to an hour: the look a minute
	// short of its end does not check, and the look at its end does.
	for _, wait := range []time.Duration{2, 4, 8, 16, 32, 60, 60} {
		wait *= time.Minute
		look(t, last.Add(wait-time.Minute), "")
		last = last.Add(wait)
		look(t, last, failed)
	}

	// An answer is kept until the morning. Once DNS stops answering again,
	// Check again's check is the first of a new count: checked again a
	// minute after, then two minutes after that.
	z.setDown("_dmarc.example.com", false)
	last = last.Add(time.Hour)
	look(t, last, "domain_check: counted 1")
	look(t, last.Add(time.Hour), "")
	z.setDown("_dmarc.example.com", true)
	last = last.Add(2 * time.Hour)
	at.set(last)
	if _, err := c.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	l.next(t, failed)
	look(t, last.Add(time.Minute), failed)
	look(t, last.Add(2*time.Minute), "")
	look(t, last.Add(3*time.Minute), failed)
	look(t, last.Add(4*time.Minute), "")

	// A change to what is checked is checked at once, and, as DNS does not
	// answer for it either, again a minute after rather than four.
	r.set(func(v *settings.Values) { v.Mail.FromAddress = "accounts@example.com" })
	look(t, last.Add(4*time.Minute), failed)
	look(t, last.Add(5*time.Minute), failed)
	l.quiet(t)
}

// The wait after each check in a row that DNS did not answer doubles from a
// minute, and stops at an hour however many there have been.
func TestRetryAfter(t *testing.T) {
	for _, tt := range []struct {
		failures int
		want     time.Duration
	}{
		{1, time.Minute}, {2, 2 * time.Minute}, {3, 4 * time.Minute}, {6, 32 * time.Minute},
		{7, time.Hour}, {8, time.Hour}, {1 << 40, time.Hour},
	} {
		t.Run(fmt.Sprint(tt.failures), func(t *testing.T) {
			if got := maildomain.RetryAfter(tt.failures); got != tt.want {
				t.Fatalf("RetryAfter(%d) = %v, want %v", tt.failures, got, tt.want)
			}
		})
	}
}

// Whoever asks while a check is under way waits for it rather than making
// another: DNS is asked once, and the check recorded once.
func TestTheCheckerChecksOnceAtATime(t *testing.T) {
	h := hold(passing(), "example.com")
	l := newLooks()
	c := maildomain.New(h, newRules(), maildomain.Options{Runs: l}, testsupport.Logger())
	first := make(chan maildomain.Check, 1)
	go func() {
		got, err := c.Answer(context.Background())
		if err != nil {
			t.Error(err)
		}
		first <- got
	}()
	h.waitAsked(t)

	// An answer and Check again, asked while it is held, join it: given up
	// on at once, they have started nothing of their own.
	gaveUp, stop := context.WithCancel(t.Context())
	stop()
	for name, ask := range map[string]func(context.Context) (maildomain.Check, error){
		"Answer": c.Answer, "Check": c.Check,
	} {
		if _, err := ask(gaveUp); !errors.Is(err, context.Canceled) {
			t.Fatalf("%s, given up = %v", name, err)
		}
	}
	// So does the worker's look, unless it comes once the answer is kept.
	looked := make(chan struct{})
	go func() {
		defer close(looked)
		c.LookForCheck(context.Background())
	}()
	close(h.release)
	if got := <-first; got.SPF.Result != maildomain.SPFPass {
		t.Fatalf("Answer = %+v", got)
	}
	<-looked
	if n := h.lookups("TXT"); n != 2 {
		t.Fatalf("%d TXT lookups, want SPF's and DMARC's once: %q", n, h.asked)
	}
	l.next(t, "domain_check: counted 1")
	l.quiet(t)
}

// Whoever stops waiting leaves the check to go on: its answer is kept for the
// next to ask.
func TestAnAnswerNotWaitedFor(t *testing.T) {
	h := hold(passing(), "example.com")
	l := newLooks()
	c := maildomain.New(h, newRules(), maildomain.Options{Runs: l}, testsupport.Logger())
	ctx, stop := context.WithCancel(t.Context())
	failed := make(chan error, 1)
	go func() {
		_, err := c.Answer(ctx)
		failed <- err
	}()
	h.waitAsked(t)
	stop()
	if err := <-failed; !errors.Is(err, context.Canceled) {
		t.Fatalf("Answer, given up = %v", err)
	}
	close(h.release)
	l.next(t, "domain_check: counted 1")
	asked := h.lookups("TXT")
	if got, err := c.Answer(t.Context()); err != nil || got.SPF.Result != maildomain.SPFPass || h.lookups("TXT") != asked {
		t.Fatalf("the next answer: %+v, %v", got, err)
	}
}

// An answer that comes once the settings have changed is of what is no
// longer checked: whoever asked has it, but it is neither kept nor recorded.
func TestAnAnswerOfSettingsChangedMeanwhile(t *testing.T) {
	h := hold(passing(), "example.com")
	r := newRules()
	l := newLooks()
	c := maildomain.New(h, r, maildomain.Options{Runs: l}, testsupport.Logger())
	answered := make(chan maildomain.Check, 1)
	go func() {
		got, err := c.Answer(t.Context())
		if err != nil {
			t.Error(err)
		}
		answered <- got
	}()
	h.waitAsked(t)
	r.set(func(v *settings.Values) { v.Mail.SMTPHost = "smtp.example.org" })
	close(h.release)
	if got := <-answered; got.Server != server || got.SPF.Result != maildomain.SPFPass {
		t.Fatalf("the answer asked for: %+v", got)
	}
	l.quiet(t)
	if got, err := c.Answer(t.Context()); err != nil || got.Server != "smtp.example.org" {
		t.Fatalf("the next answer: %+v, %v", got, err)
	}
	l.next(t, "domain_check: counted 1")
}

// DNS that has not answered when the check runs out of time has not answered:
// the check is in trouble.
func TestACheckThatRunsOutOfTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := hold(passing(), "example.com")
		l := newLooks()
		c := maildomain.New(h, newRules(), maildomain.Options{Runs: l}, testsupport.Logger())
		asked := time.Now()
		got, err := c.Answer(t.Context())
		if err != nil || got.SPF.Result != maildomain.SPFUnanswered || got.DMARC.Result != maildomain.DMARCNone {
			t.Fatalf("Answer = %+v, %v", got, err)
		}
		if took := time.Since(asked); took != maildomain.CheckTimeout {
			t.Errorf("it took %s, want %s", took, maildomain.CheckTimeout)
		}
		l.next(t, "domain_check: failed: SPF could not be looked up: lookup example.com on 192.0.2.53:53: i/o timeout")
	})
}

// The settings hook has the worker look again only when what is checked
// changed.
func TestTheCheckerIsToldOfChanges(t *testing.T) {
	r := newRules()
	c := maildomain.New(passing(), r, maildomain.Options{}, testsupport.Logger())
	c.Changed(r.Current())
	if !c.Nudged() {
		t.Fatal("not nudged with nothing kept")
	}
	if _, err := c.Answer(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.Changed(r.Current())
	if c.Nudged() {
		t.Fatal("nudged with what is checked unchanged")
	}
	r.set(func(v *settings.Values) { v.Mail.SMTPSecurity = "none" })
	c.Changed(r.Current())
	c.Changed(r.Current())
	if !c.Nudged() || c.Nudged() {
		t.Fatal("not nudged once for a relay")
	}
}

// The worker checks as it starts, again as soon as what is checked changes,
// and, as it stops, waits for the check under way, which it does not record.
func TestTheCheckWorker(t *testing.T) {
	h := hold(passing(), "example.net")
	r := newRules()
	l := newLooks()
	c := maildomain.New(h, r, maildomain.Options{Runs: l}, testsupport.Logger())
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(ctx)
	}()
	l.next(t, "domain_check: counted 1")

	r.set(func(v *settings.Values) { v.Mail.FromAddress = "billing@example.net" })
	c.Changed(r.Current())
	h.waitAsked(t)
	stop()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("the worker did not stop")
	}
	l.quiet(t)
}
