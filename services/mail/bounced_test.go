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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
)

// sentTo is an email to Dana that the mail server took, two hours before now.
func (h *harness) sentTo() models.Email {
	h.t.Helper()
	c, inv := h.harbor(models.InvoiceDue)
	id := h.queue(invoiceEmail(c, inv, 1))
	h.run()
	e := h.email(id)
	if e.Status != models.EmailSent || e.MessageID == "" {
		h.t.Fatalf("not sent: %+v", e)
	}
	h.now = h.now.Add(2 * time.Hour)
	return e
}

func full(e models.Email, at time.Time) Bounce {
	return Bounce{MessageID: e.MessageID, Address: "Dana@HarborPine.example", Reply: "552 5.2.2 Mailbox full", At: at}
}

// An email that comes back is failed, with what the server said, among the
// failures until somebody deals with it.
func TestAnEmailComesBack(t *testing.T) {
	h := newHarness(t)
	s := h.service(config.MailSMTP)
	sent := h.sentTo()
	at := start.Add(time.Hour)

	// First it is late, which changes nothing but its history, however often
	// the notice is read.
	late := Bounce{MessageID: sent.MessageID, Reply: "452 4.2.2 Mailbox full, try later", Delayed: true, At: start.Add(time.Minute)}
	for _, want := range []bool{true, false} {
		if got, err := s.Bounced(t.Context(), late); err != nil || got != want {
			t.Fatalf("a delay: %v, %v; want %v", got, err, want)
		}
	}
	if e := h.email(sent.ID); e.Status != models.EmailSent || e.BouncedAt != nil || e.LastError != "" {
		t.Fatalf("late: %+v", e)
	}

	for _, want := range []bool{true, false} {
		if got, err := s.Bounced(t.Context(), full(sent, at.Add(300*time.Millisecond))); err != nil || got != want {
			t.Fatalf("a bounce: %v, %v; want %v", got, err, want)
		}
	}
	e := h.email(sent.ID)
	if e.Status != models.EmailFailed || !e.Unhandled() || e.BouncedAt == nil || !e.BouncedAt.Equal(at) ||
		e.LastError != "552 5.2.2 Mailbox full" || e.SentAt == nil || e.NextAttemptAt != nil {
		t.Fatalf("back: %+v", e)
	}
	want := "sent: 250 2.0.0 Ok: queued as FAKE42; delayed: 452 4.2.2 Mailbox full, try later; bounced: 552 5.2.2 Mailbox full"
	if got := strings.Join(h.tries(sent.ID), "; "); got != want {
		t.Errorf("history = %q, want %q", got, want)
	}

	// It is among the failures, to be sent again or marked handled.
	r, err := s.Get(t.Context(), sent.ID)
	if err != nil || !r.Resendable() {
		t.Fatalf("not to be sent again: %+v, %v", r, err)
	}
	if err := s.Handle(t.Context(), audit.Actor{Name: "Lee Chen"}, sent.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Counts(t.Context(), time.Time{}); err != nil || n.Failed != 0 {
		t.Errorf("counts = %+v, %v", n, err)
	}
	// A notice read again once it is dealt with brings it back to nobody.
	if got, err := s.Bounced(t.Context(), full(sent, at)); err != nil || got {
		t.Errorf("recorded again: %v, %v", got, err)
	}
}

// What a notice is about that is none of BillCycle's is nobody's business.
func TestANoticeAboutAnotherEmail(t *testing.T) {
	h := newHarness(t)
	s := h.service(config.MailSMTP)
	waiting := h.queue(test())
	for _, id := range []string{"", "<somebody-elses@fjord.example>"} {
		if got, err := s.Bounced(t.Context(), Bounce{MessageID: id, At: start}); err != nil || got {
			t.Errorf("%q: %v, %v", id, got, err)
		}
	}
	if e := h.email(waiting); e.Status != models.EmailQueued || len(h.tries(waiting)) != 0 {
		t.Errorf("the email waiting: %+v", e)
	}
}

// What is said of a bounce: the address when it was forwarded to another,
// that no reason came when none did, and never more than a reply may be.
func TestWhatABounceSays(t *testing.T) {
	for _, tt := range []struct {
		name string
		b    Bounce
		want string
	}{
		{"the address it went to", Bounce{Address: "DANA@harborpine.example", Reply: "550 5.1.1 No such user"}, "550 5.1.1 No such user"},
		{"no address", Bounce{Reply: "550 5.1.1 No such user"}, "550 5.1.1 No such user"},
		{"forwarded", Bounce{Address: "dana@home.example", Reply: "552 5.2.2 Full"}, "dana@home.example: 552 5.2.2 Full"},
		{"no reason", Bounce{}, noReason},
		{"too much", Bounce{Reply: strings.Repeat("no ", maxReply)}, strings.Repeat("no ", maxReply)[:maxReply]},
	} {
		if got := tt.b.said("dana@harborpine.example"); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// A notice's time is kept to the second, and is never before the email went.
func TestWhenANoticeCame(t *testing.T) {
	sent := start.Add(400 * time.Millisecond)
	for _, tt := range []struct {
		name string
		at   time.Time
		sent *time.Time
		want time.Time
	}{
		{"after", start.Add(90*time.Second + 7*time.Millisecond), &sent, start.Add(90 * time.Second)},
		{"by a clock behind", start.Add(-time.Hour), &sent, sent},
		{"with no time sent", start, nil, start},
	} {
		if got := noticeAt(tt.at, tt.sent); !got.Equal(tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestABounceTheDatabaseFails(t *testing.T) {
	for _, tt := range []struct {
		name  string
		b     Bounce
		fault testsupport.Fault
		want  string
	}{
		{"finding the email", Bounce{}, testsupport.Fault{Op: testsupport.Query, Table: "emails"}, "find the email a notice names"},
		{"reading its history", Bounce{Delayed: true}, testsupport.Fault{Op: testsupport.Query, Table: "email_attempts"}, "'s history"},
		{"marking it", Bounce{}, testsupport.Fault{Op: testsupport.Update, Table: "emails"}, "came back"},
		{"its history", Bounce{}, testsupport.Fault{Op: testsupport.Create, Table: "email_attempts"}, "in its history"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			s := h.service(config.MailSMTP)
			sent := h.sentTo()
			tt.b.MessageID, tt.b.At = sent.MessageID, h.now
			testsupport.Fail(t, h.db, tt.fault)
			got, err := s.Bounced(t.Context(), tt.b)
			if got || !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%v, %v", got, err)
			}
		})
	}
}
