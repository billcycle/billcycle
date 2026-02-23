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

package invoices_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// lastRan is a record of the reminders' runs whose last went at at and met
// no trouble, or that cannot be read, failing with err.
type lastRan struct {
	at  time.Time
	err error
}

func (lastRan) Done(context.Context, string)          {}
func (lastRan) Counted(context.Context, string, int)  {}
func (lastRan) Failed(context.Context, string, error) {}
func (r lastRan) Last(context.Context, string) (models.JobRun, bool, error) {
	return models.JobRun{Name: jobs.Reminders, LastRunAt: r.at}, true, r.err
}

// ranAs is w's service with the reminders' runs recorded as runs says.
func (w *world) ranAs(runs invoices.Runs) *invoices.Service {
	return invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }, Runs: runs}, testsupport.Logger())
}

// comingRows are the reminders coming, a line each: when they go where the
// business is, the step and its days, the due date, the invoices by title,
// and the emails.
func comingRows(svc *invoices.Service, coming []invoices.Coming) []string {
	out := []string{}
	for _, c := range coming {
		titles := make([]string, 0, len(c.Invoices))
		for _, l := range c.Invoices {
			titles = append(titles, l.Invoice.Title)
		}
		out = append(out, fmt.Sprintf("%s %s %d, due %s: %s (%d emails)",
			svc.Local(c.At), c.Step, c.Days, c.DueOn, strings.Join(titles, ", "), c.Emails))
	}
	return out
}

// owedAndComing is a business that reminds as remindsAt says, at ten in the
// morning on December 8, with these sent: two invoices due on December 11,
// one going to two addresses, and one due on December 5, three days late;
// one due on December 11 reminded by hand today, and one sent today; and
// beside them what is never reminded: an invoice left out, one whose
// customer is archived, a void one, a draft, and one due after the next 14
// days.
func owedAndComing(t *testing.T) *world {
	t.Helper()
	w := reminding(t)
	const due = "2026-12-11"
	one := []string{"billing@kestrel.example"}
	off := false
	w.owing(t, w.fields(t), "Kestrel", due, one)
	w.owing(t, w.customer(t, "Harbor Dental", "", ""), "Harbor", due, []string{"front@harbor.example", "ap@harbor.example"})
	w.owing(t, w.customer(t, "Alder Books", "", ""), "Alder", "2026-12-05", one)
	fern := w.owing(t, w.customer(t, "Fern Cafe", "", ""), "Fern", due, one)
	if _, err := w.svc.Remind(t.Context(), sam, *fern.Invoice.Number); err != nil {
		t.Fatal(err)
	}
	heron := redesign(w.customer(t, "Heron Studio", "", ""))
	heron.Title, heron.DueOn, heron.SendTo, heron.Lines = "Heron", due, one, heron.Lines[:1]
	w.send(t, w.make(t, heron), one...)

	w.owing(t, w.customer(t, "Gull Yoga", "", ""), "Left out", due, one, func(in *invoices.Input) { in.Reminders = &off })
	archived := w.customer(t, "Ivy Florist", "", "")
	w.owing(t, archived, "Archived", due, one)
	w.archive(t, archived)
	void := w.owing(t, w.customer(t, "Juniper Gym", "", ""), "Void", due, one)
	if _, err := w.svc.Void(t.Context(), sam, *void.Invoice.Number, "Billed twice.", *void.Invoice.Number); err != nil {
		t.Fatal(err)
	}
	draft := redesign(w.customer(t, "Kite Surf", "", ""))
	draft.Title, draft.DueOn, draft.Lines = "Draft", due, draft.Lines[:1]
	w.make(t, draft)
	w.owing(t, w.customer(t, "Lark Press", "", ""), "Far off", "2027-01-06", one)
	return w
}

// What the daily reminders will send in the next 14 days, as things stand:
// for each day, today's while they have not gone, the invoices reminded that
// day as RemindDue would, a row for each step, with the emails each sends,
// one to each address. An invoice is reminded on each of its days, before its
// due date and after; today's leave out the one reminded by hand already, and
// the one sent today, as the worker does.
func TestRemindersComing(t *testing.T) {
	w := owedAndComing(t)
	got, err := w.svc.RemindersComing(t.Context(), 14*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	all := []string{
		"2026-12-08T07:00 before 3, due 2026-12-11: Kestrel, Harbor (3 emails)",
		"2026-12-08T07:00 after 3, due 2026-12-05: Alder (1 emails)",
		"2026-12-12T07:00 after 7, due 2026-12-05: Alder (1 emails)",
		"2026-12-14T07:00 after 3, due 2026-12-11: Kestrel, Harbor, Fern, Heron (5 emails)",
		"2026-12-18T07:00 after 7, due 2026-12-11: Kestrel, Harbor, Fern, Heron (5 emails)",
		"2026-12-19T07:00 after 14, due 2026-12-05: Alder (1 emails)",
	}
	if rows := comingRows(w.svc, got); !slices.Equal(rows, all) {
		t.Fatalf("coming:\n%s\nwant:\n%s", strings.Join(rows, "\n"), strings.Join(all, "\n"))
	}
	if c := got[0]; c.Invoices[1].Customer.Name != "Harbor Dental" || !c.At.Equal(time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("today's first row: %+v", c)
	}

	tests := []struct {
		name  string
		clock time.Time
		runs  invoices.Runs
		want  []string
	}{
		// Asked before 7:00, today's are coming whatever the last run says.
		{"before seven", now.Add(-4 * time.Hour), lastRan{err: errors.New("unread")}, all},
		{"today's gone", now, lastRan{at: time.Date(2026, 12, 8, 12, 0, 30, 0, time.UTC)}, all[2:]},
		{"yesterday's gone", now, lastRan{at: time.Date(2026, 12, 7, 12, 0, 30, 0, time.UTC)}, all},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w.clock = tt.clock
			defer func() { w.clock = now }()
			got, err := w.ranAs(tt.runs).RemindersComing(t.Context(), 14*24*time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			if rows := comingRows(w.svc, got); !slices.Equal(rows, tt.want) {
				t.Fatalf("coming:\n%s\nwant:\n%s", strings.Join(rows, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}

	t.Run("further ahead", func(t *testing.T) {
		got, err := w.svc.RemindersComing(t.Context(), 21*24*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		rows := comingRows(w.svc, got)
		if want := "2026-12-25T07:00 after 14, due 2026-12-11: Kestrel, Harbor, Fern, Heron (5 emails)"; !slices.Contains(rows, want) {
			t.Fatalf("in 21 days:\n%s\nwant among them %q", strings.Join(rows, "\n"), want)
		}
		if want := "2027-01-03T07:00 before 3, due 2027-01-06: Far off (1 emails)"; slices.Contains(rows, want) {
			t.Fatalf("in 21 days, the reminder 26 days off: %q", want)
		}
	})
}

// With no reminders set, or nothing owed, nothing is coming, and that is an
// empty list; and when the record of the runs cannot be read past 7:00, so
// that nobody can say whether today's went, that is an error that says so.
func TestRemindersComingOfNothing(t *testing.T) {
	w := owedAndComing(t)
	w.rules.v.LateFees = settings.LateFees{}
	if got, err := w.svc.RemindersComing(t.Context(), 14*24*time.Hour); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("with no reminders set: %#v, %v", got, err)
	}
	if got, err := reminding(t).svc.RemindersComing(t.Context(), 14*24*time.Hour); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("with nothing owed: %#v, %v", got, err)
	}

	w.rules.v.LateFees = remindsAt()
	_, err := w.ranAs(lastRan{err: errors.New("disk on fire")}).RemindersComing(t.Context(), 14*24*time.Hour)
	if err == nil || !strings.Contains(err.Error(), "find whether today's reminders went: disk on fire") {
		t.Fatalf("with the runs unread: %v", err)
	}
}

// Each statement that works out what is coming, failed in turn, is an error
// that says what was being read.
func TestRemindersComingWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		table string
		// after is how many statements on the table go first. GORM writes
		// the customers on the lists, which the invoices are found among, by
		// running the query chain on them without sending it, so the first
		// statement on customers is that one.
		after int
		says  string
	}{
		{"invoices", 0, "find the invoices to be reminded"},
		{"activity", 0, "find the invoices reminded today"},
		{"customers", 1, "find the invoices' customers"},
	}
	for _, tt := range tests {
		t.Run(tt.table, func(t *testing.T) {
			w := owedAndComing(t)
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: tt.table, After: tt.after})
			_, err := w.svc.RemindersComing(t.Context(), 14*24*time.Hour)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("err = %v, want one saying %q", err, tt.says)
			}
		})
	}
}
