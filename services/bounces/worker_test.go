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

package bounces

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/testsupport"
)

// now is when the tests' clock stands.
var now = time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)

// emails are BillCycle's own by their Message-ID, each with what a notice
// said of it once one has.
type emails struct {
	mu   sync.Mutex
	ours map[string]*mail.Bounce
	err  error
	// each, when set, is told of each notice.
	each chan string
}

func sentEmails(ids ...string) *emails {
	e := &emails{ours: map[string]*mail.Bounce{}}
	for _, id := range ids {
		e.ours[id] = nil
	}
	return e
}

func (e *emails) Bounced(_ context.Context, b mail.Bounce) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return false, e.err
	}
	if e.each != nil {
		e.each <- b.MessageID
	}
	was, ours := e.ours[b.MessageID]
	if !ours || was != nil {
		return false, nil
	}
	e.ours[b.MessageID] = &b
	return true, nil
}

// looks are what the worker recorded of its looks: "3" for three emails, or
// what went wrong.
type looks struct {
	mu   sync.Mutex
	kept []string
}

func (l *looks) Counted(_ context.Context, name string, n int) { l.keep(name, fmt.Sprint(n)) }
func (l *looks) Failed(_ context.Context, name string, problem error) {
	l.keep(name, problem.Error())
}
func (l *looks) keep(name, what string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if name != jobs.Bounces {
		what = name + ": " + what
	}
	l.kept = append(l.kept, what)
}

func newWorker(e *emails, l *looks) *Worker {
	return New(e, Options{Runs: l, Now: func() time.Time { return now }}, testsupport.Logger())
}

// about is a notice, at at, that the email with id could not be delivered.
func about(uid uint64, at time.Time, id string) stored {
	return stored{uid: uid, at: at, raw: string(lines(strings.ReplaceAll(report(full, "message/rfc822", theEmail), sentAs, id)))}
}

// letter is a message from Dana that is no notice, though it answers one.
func letter(uid uint64, at time.Time) stored {
	return stored{uid: uid, at: at, raw: string(lines(`
From: Dana Fields <dana@harborpine.example>
Subject: Re: Invoice FJORD-2026-0042
Content-Type: text/plain

Message-ID: ` + sentAs + `
`))}
}

// A look reads what came in the week before the first and since the last
// after it, opens nothing but notices, and marks each email that came back.
func TestLooking(t *testing.T) {
	// The server says what else it has to say in the middle of an answer.
	f := startIMAP(t, &fakeIMAP{untagged: map[string]string{"UID SEARCH": "* 9 EXISTS", "UID FETCH": "* 9 EXISTS"}})
	e, l := sentEmails("<1@fjord.example>", "<2@fjord.example>", "<3@fjord.example>", "<4@fjord.example>"), &looks{}
	w := newWorker(e, l)

	// With no mailbox it looks nowhere.
	w.RunOnce(t.Context())
	if len(l.kept) != 0 || len(f.asked("")) != 0 {
		t.Fatalf("looked: %q", l.kept)
	}

	at := now.Add(-time.Hour)
	f.put(about(3, now.Add(-9*24*time.Hour), "<4@fjord.example>"), letter(5, at), about(6, at, "<1@fjord.example>"),
		about(8, at, "<somebody-elses@fjord.example>"), about(9, at, "<2@fjord.example>"))
	box := f.box("none")
	w.Configure(&box)
	w.RunOnce(t.Context())
	if got := e.ours["<1@fjord.example>"]; got == nil || !got.At.Equal(at) || got.Reply != "552 5.2.2 Mailbox full" {
		t.Errorf("the first came back as %+v", got)
	}
	if e.ours["<2@fjord.example>"] == nil || e.ours["<3@fjord.example>"] != nil || e.ours["<4@fjord.example>"] != nil {
		t.Errorf("marked %v", e.ours)
	}

	// Nothing new, and then one more: only that is read.
	w.RunOnce(t.Context())
	f.put(about(12, at, "<3@fjord.example>"))
	w.RunOnce(t.Context())
	if e.ours["<3@fjord.example>"] == nil {
		t.Error("what came since was not read")
	}
	want := []string{"UID FETCH 6 ", "UID FETCH 8 ", "UID FETCH 9 ", "UID FETCH 12 "}
	var opened []string
	for _, c := range f.asked("UID FETCH") {
		if strings.Contains(c, "BODY.PEEK[]") {
			opened = append(opened, c[:strings.Index(c, "(")])
		}
	}
	if !slices.Equal(opened, want) {
		t.Errorf("opened %q, want %q", opened, want)
	}
	if got := f.asked("UID SEARCH"); !slices.Equal(got, []string{"UID SEARCH SINCE 21-Dec-2026", "UID SEARCH UID 10:*", "UID SEARCH UID 10:*"}) {
		t.Errorf("searched %q", got)
	}

	// Its messages numbered anew, the folder is read from a week back again,
	// and what is known already is no news.
	f.mu.Lock()
	f.validity = 8
	f.mu.Unlock()
	w.RunOnce(t.Context())
	if got := f.asked("UID SEARCH"); got[len(got)-1] != "UID SEARCH SINCE 21-Dec-2026" {
		t.Errorf("searched %q", got)
	}
	if !slices.Equal(l.kept, []string{"2", "0", "1", "0"}) {
		t.Errorf("recorded %q", l.kept)
	}
	// Nothing in the mailbox can have changed: it was only opened to read,
	// and no message without PEEK, which would mark it read.
	for _, c := range f.asked("") {
		if strings.Contains(c, "BODY[") || !slices.ContainsFunc([]string{"LOGIN", "EXAMINE", "UID SEARCH", "UID FETCH", "LOGOUT"},
			func(may string) bool { return strings.HasPrefix(c, may) }) {
			t.Errorf("asked %q", c)
		}
	}
}

// Many messages are judged some at a time, and each is.
func TestABusyMailbox(t *testing.T) {
	f := startIMAP(t, &fakeIMAP{})
	for uid := uint64(1); uid <= 2*batch+1; uid++ {
		f.put(letter(uid, now))
	}
	f.put(about(2*batch+2, now, sentAs))
	e, l := sentEmails(sentAs), &looks{}
	w := newWorker(e, l)
	box := f.box("none")
	w.Configure(&box)
	w.RunOnce(t.Context())
	if e.ours[sentAs] == nil || !slices.Equal(l.kept, []string{"1"}) || len(f.asked("UID FETCH")) != 4 {
		t.Errorf("recorded %q in %d fetches", l.kept, len(f.asked("UID FETCH")))
	}
}

// A look the database stops goes on, the next time, from where it was.
func TestALookThatStopsHalfway(t *testing.T) {
	f := startIMAP(t, &fakeIMAP{})
	f.put(letter(4, now), about(5, now, sentAs))
	e, l := sentEmails(sentAs), &looks{}
	e.err = errors.New("the database is away")
	w := newWorker(e, l)
	box := f.box("none")
	w.Configure(&box)
	w.RunOnce(t.Context())
	w.RunOnce(t.Context())
	e.err = nil
	w.RunOnce(t.Context())
	if e.ours[sentAs] == nil || !slices.Equal(l.kept, []string{"the database is away", "the database is away", "1"}) {
		t.Errorf("recorded %q", l.kept)
	}
	if got := f.asked("UID SEARCH"); got[2] != "UID SEARCH UID 5:*" {
		t.Errorf("searched %q", got)
	}
}

// A notice with nothing to say, and one with no date, which came now.
func TestWhatIsMadeOfANotice(t *testing.T) {
	f := startIMAP(t, &fakeIMAP{untagged: map[string]string{
		"UID FETCH": "* 9 FETCH (FLAGS (\\Seen))\r\n* 1 FETCH (UID 1 BODY[HEADER.FIELDS (FROM)]<0> {24}\r\nFrom: <MAILER-DAEMON>\r\n\r\n BODY[]<0> {4}\r\nnone)",
	}})
	f.put(stored{uid: 1, at: now, raw: "From: <MAILER-DAEMON>\r\n\r\nHello\r\n"})
	e, l := sentEmails(sentAs), &looks{}
	w := newWorker(e, l)
	box := f.box("none")
	w.Configure(&box)
	w.RunOnce(t.Context())
	if e.ours[sentAs] != nil || !slices.Equal(l.kept, []string{"0"}) {
		t.Errorf("recorded %q", l.kept)
	}

	c, err := open(t.Context(), startIMAP(t, func() *fakeIMAP {
		f := &fakeIMAP{}
		f.put(about(1, now, sentAs))
		return f
	}()).box("none"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	m := message{uid: 1, header: map[string][]string{"From": {"mailer-daemon@fjord.example"}}}
	if _, err := w.judge(t.Context(), c, m); err != nil || !e.ours[sentAs].At.Equal(now) {
		t.Errorf("a notice with no date: %+v, %v", e.ours[sentAs], err)
	}
}

// What stops a look is recorded, and said in the log once while it lasts.
func TestALookThatFails(t *testing.T) {
	for _, tt := range []struct{ command, want string }{
		{"EXAMINE", "would not open the folder INBOX: Not today"},
		{"UID SEARCH", "would not list what came: Not today"},
		{"UID FETCH", "would not say what came: Not today"},
	} {
		f := startIMAP(t, &fakeIMAP{replies: map[string]string{tt.command: "NO Not today"}})
		f.put(about(1, now, sentAs))
		l := &looks{}
		w := newWorker(sentEmails(sentAs), l)
		box := f.box("none")
		w.Configure(&box)
		w.RunOnce(t.Context())
		w.RunOnce(t.Context())
		if len(l.kept) != 2 || !strings.HasSuffix(l.kept[0], tt.want) || l.kept[1] != l.kept[0] {
			t.Errorf("%s: recorded %q", tt.command, l.kept)
		}
	}

	// A notice that cannot be opened, once it is known to be one.
	f := startIMAP(t, &fakeIMAP{})
	f.put(about(1, now, sentAs))
	c, err := open(t.Context(), f.box("none"))
	if err != nil {
		t.Fatal(err)
	}
	c.close()
	w := New(sentEmails(sentAs), Options{}, testsupport.Logger())
	m := message{uid: 1, header: map[string][]string{"From": {"mailer-daemon@fjord.example"}}}
	if _, err := w.judge(t.Context(), c, m); err == nil || !strings.Contains(err.Error(), "would not hand over a notice") {
		t.Errorf("err = %v", err)
	}

	// Without anywhere to record it, a look that fails is only logged.
	box := Mailbox{Host: "127.0.0.1", Port: 1, Security: "none", Timeout: time.Second}
	w.Configure(&box)
	w.RunOnce(t.Context())
	if w.problem == "" {
		t.Error("nothing wrong with a mailbox that is not there")
	}

	// One the server stopped, which hangs up on the mailbox rather than wait
	// for it, is no trouble of the mailbox's.
	stopping, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()
	l := &looks{}
	w = newWorker(sentEmails(), l)
	box = startIMAP(t, &fakeIMAP{silent: true}).box("none")
	box.Timeout = time.Minute
	w.Configure(&box)
	w.RunOnce(stopping)
	if len(l.kept) != 0 {
		t.Errorf("recorded %q", l.kept)
	}
}

// Run looks as it starts and as soon as it is given another mailbox, and
// stops with the server; given the same again, it waits its time.
func TestRunLooksWhenToldTo(t *testing.T) {
	f := startIMAP(t, &fakeIMAP{})
	f.put(about(1, now, sentAs))
	e := sentEmails(sentAs)
	e.each = make(chan string, 4)
	w := newWorker(e, &looks{})
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	came := func(what string) {
		t.Helper()
		select {
		case <-e.each:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: nothing was read", what)
		}
	}
	box := f.box("none")
	w.Configure(&box)
	came("given a mailbox")
	other := box
	other.Folder = "Bounces"
	w.Configure(&other)
	came("given another folder")
	// Twice before Run looks up is one nudge, not two.
	same := other
	w.Configure(&same)
	w.Configure(nil)
	w.Configure(&box)
	w.Configure(&other)
	stop()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not stop")
	}
}
