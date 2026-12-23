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

package quotes_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// morningOf is seven in the morning in New York on day, when the reminders
// worker's pass runs.
func morningOf(day string) time.Time {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	return d.Add(12 * time.Hour)
}

// A quote waiting on its customer is reminded of by its morning pass a week
// before it runs out, or on the first pass after that day while it has not
// run out, once since it was last sent, and only when that day came after
// the day it was sent; never one answered, run out or sent to a customer
// who is archived.
func TestRemindingByTheMorningPass(t *testing.T) {
	tests := []struct {
		name  string
		until string
		on    string
		setup func(t *testing.T, w *world, c models.Customer)
		want  int
	}{
		{"a week before", "2026-12-20", "2026-12-13", nil, 1},
		{"a day missed", "2026-12-20", "2026-12-15", nil, 1},
		{"its last day", "2026-12-20", "2026-12-20", nil, 1},
		{"not yet", "2026-12-20", "2026-12-12", nil, 0},
		{"run out", "2026-12-20", "2026-12-21", nil, 0},
		{"sent in its last week", "2026-12-12", "2026-12-10", nil, 0},
		{"reminded already", "2026-12-20", "2026-12-13", func(t *testing.T, w *world, _ models.Customer) {
			if _, err := w.svc.Remind(t.Context(), w.as("sam"), "QUO-2026-0001"); err != nil {
				t.Fatal(err)
			}
		}, 0},
		{"declined", "2026-12-20", "2026-12-13", func(t *testing.T, w *world, _ models.Customer) {
			w.stood(t, "QUO-2026-0001", models.QuoteDeclined, "2026-12-20")
		}, 0},
		{"archived", "2026-12-20", "2026-12-13", func(t *testing.T, w *world, c models.Customer) {
			if err := w.db.Model(&c).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			in := store(c)
			in.ValidUntil = tt.until
			w.create(t, w.as("sam"), in)
			w.sent(t, "QUO-2026-0001", "owner@northwind-cycles.example", "northwind-cycles@example.com")
			if tt.setup != nil {
				tt.setup(t, w, c)
			}
			before := len(w.outbox(t))
			w.clock = morningOf(tt.on)
			n, err := w.svc.RemindDue(t.Context())
			if err != nil || n != tt.want {
				t.Fatalf("reminded of %d, %v; want %d", n, err, tt.want)
			}
			mails := w.outbox(t)[before:]
			if len(mails) != 2*tt.want {
				t.Fatalf("%d emails", len(mails))
			}
			if tt.want == 0 {
				return
			}
			for _, m := range mails {
				if m.Template != "quote_reminder" || m.Subject != "Quote reminder: valid until Dec 20" ||
					m.DocumentKind != models.LinkQuote || m.AttachPDF || m.Params["valid_long"] != "December 20, 2026" ||
					!strings.HasPrefix(m.Params["link"].(string), site+"/q/") {
					t.Errorf("reminder %s %q %s %v", m.Template, m.Subject, m.DocumentKind, m.Params)
				}
			}
			if q := w.fresh(t, "QUO-2026-0001"); q.RemindedAt == nil || !q.RemindedAt.Equal(w.clock) {
				t.Errorf("reminded at %v", q.RemindedAt)
			}
			var entry models.Activity
			if err := w.db.Where("action = ?", "quotes.reminded").Take(&entry).Error; err != nil {
				t.Fatal(err)
			}
			if entry.ActorKind != models.ActorSystem || !strings.Contains(entry.Details, `"valid_until":"2026-12-20"`) {
				t.Errorf("trail %s %s", entry.ActorKind, entry.Details)
			}
			// The next pass reminds of it no more.
			if n, err := w.svc.RemindDue(t.Context()); err != nil || n != 0 {
				t.Errorf("again: %d, %v", n, err)
			}
		})
	}
}

// Send a reminder sends one now to each address the quote was sent to,
// whatever day it is; only a quote waiting on its customer that has not run
// out, to a customer on the lists, is reminded of.
func TestRemindingByHand(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	w.sent(t, "QUO-2026-0001", "owner@northwind-cycles.example")
	w.clock = now.Add(time.Hour)
	o, err := w.svc.Remind(t.Context(), w.as("lee"), "QUO-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if o.Quote.RemindedAt == nil || !o.Quote.RemindedAt.Equal(w.clock) {
		t.Errorf("reminded at %v", o.Quote.RemindedAt)
	}
	mails := w.outbox(t)
	if len(mails) != 2 || mails[1].Template != "quote_reminder" || mails[1].ToAddress != "owner@northwind-cycles.example" {
		t.Errorf("emails %+v", mails)
	}
	if got := w.trail(t); !slices.Equal(got, []string{
		"quotes.draft_made QUO-2026-0001", "quotes.sent QUO-2026-0001", "quotes.reminded QUO-2026-0001",
	}) {
		t.Errorf("trail %v", got)
	}

	// Sent again, it is reminded of by nobody since.
	if again := w.sent(t, "QUO-2026-0001", "owner@northwind-cycles.example"); again.Quote.RemindedAt != nil {
		t.Errorf("sent again, reminded at %v", again.Quote.RemindedAt)
	}

	w.create(t, w.as("sam"), store(c))
	w.create(t, w.as("sam"), store(c))
	w.sent(t, "QUO-2026-0003", "owner@northwind-cycles.example")
	w.stood(t, "QUO-2026-0003", models.QuotePending, "2026-12-01")
	k := w.customer(t, "Kestrel Law", "Burlington", "USD")
	w.sent(t, w.create(t, w.as("sam"), store(k)).Quote.Number, "owner@kestrel-law.example")
	if err := w.db.Model(&k).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	for number, code := range map[string]apierr.Code{
		"QUO-2026-0002": apierr.CodeConflict, "QUO-2026-0003": apierr.CodeConflict,
		"QUO-2026-0004": apierr.CodeConflict, "QUO-2026-0404": apierr.CodeNotFound,
	} {
		if _, err := w.svc.Remind(t.Context(), w.as("sam"), number); !isCode(err, code) {
			t.Errorf("%s: %v, want %s", number, err, code)
		}
	}
}

// Coming up lists the reminders the morning passes will send in the time it
// looks ahead, the soonest first, each at seven on its day where the
// business is, or now when its morning went by without it; and writes one
// as it will go.
func TestRemindersComing(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	k := w.customer(t, "Kestrel Law", "Burlington", "USD")
	for _, x := range []struct {
		c     models.Customer
		until string
	}{{c, "2026-12-20"}, {c, "2027-01-07"}, {c, "2026-12-12"}, {c, "2026-12-15"}, {k, "2026-12-19"}} {
		in := store(x.c)
		in.ValidUntil = x.until
		o := w.create(t, w.as("sam"), in)
		w.sent(t, o.Quote.Number, "owner@"+x.c.Slug+".example")
	}
	// The fourth was sent a week ago, so its reminder was due this morning.
	if err := w.db.Model(&models.Quote{}).Where("number = ?", "QUO-2026-0004").
		Update("sent_at", now.AddDate(0, 0, -7)).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&k).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	// One that is a draft yet is not coming up, nor one never sent.
	w.create(t, w.as("sam"), store(c))
	w.create(t, w.as("sam"), store(c))
	w.stood(t, "QUO-2026-0007", models.QuotePending, "2026-12-14")

	coming, err := w.svc.RemindersComing(t.Context(), 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range coming {
		got = append(got, x.Quote.Number+" "+x.At.UTC().Format(time.RFC3339)+" "+x.Customer.Name)
	}
	if want := []string{
		"QUO-2026-0004 2026-12-08T20:00:00Z Northwind Cycles", "QUO-2026-0001 2026-12-13T12:00:00Z Northwind Cycles",
	}; !slices.Equal(got, want) {
		t.Errorf("coming %v\nwant   %v", got, want)
	}

	// At the time Settings › Server sets, today's among them once it comes.
	w.rules.v.Server.RemindersAt = "18:30"
	if coming, err = w.svc.RemindersComing(t.Context(), 7*24*time.Hour); err != nil || len(coming) != 2 ||
		!coming[0].At.Equal(time.Date(2026, 12, 8, 23, 30, 0, 0, time.UTC)) ||
		!coming[1].At.Equal(time.Date(2026, 12, 13, 23, 30, 0, 0, time.UTC)) {
		t.Errorf("coming at the time set %+v, %v", coming, err)
	}

	at, m, err := w.svc.ComingReminder(t.Context(), "QUO-2026-0001", 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if at.Quote.Number != "QUO-2026-0001" || m.Template != "quote_reminder" ||
		m.To.Address != "owner@northwind-cycles.example" || m.Params["link"] != "" || m.Params["valid_short"] != "Dec 20" {
		t.Errorf("coming reminder %+v", m)
	}
	for _, number := range []string{"QUO-2026-0002", "QUO-2026-0404"} {
		if _, _, err := w.svc.ComingReminder(t.Context(), number, 7*24*time.Hour); !isCode(err, apierr.CodeNotFound) {
			t.Errorf("%s: %v", number, err)
		}
	}
}

// A quote's PDF goes with its email as it stands when the email goes; only
// a quote is drawn.
func TestTheAttachment(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	o := w.create(t, w.as("sam"), store(c))
	w.sent(t, o.Quote.Number, "owner@northwind-cycles.example")
	a, err := w.svc.Attachment(t.Context(), models.LinkQuote, o.Quote.ID)
	if err != nil || a.Type != "application/pdf" || a.Pages != 1 || !strings.HasPrefix(string(a.Data), "%PDF-") ||
		a.Name != "QUO-2026-0001 Northwind Cycles.pdf" {
		t.Errorf("attachment %s %s %d, %v", a.Name, a.Type, a.Pages, err)
	}
	if _, err := w.svc.Attachment(t.Context(), models.LinkInvoice, o.Quote.ID); err == nil {
		t.Error("drew an invoice")
	}
	if _, err := w.svc.Attachment(t.Context(), models.LinkQuote, 404); err == nil {
		t.Error("drew a quote there is not")
	}
}
