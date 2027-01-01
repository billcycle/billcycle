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
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/testsupport"
)

// remind sends the invoice numbered number a reminder by hand, as Sam,
// failing the test if it cannot.
func (w *world) remind(t *testing.T, number string) *invoices.Sent {
	t.Helper()
	sent, err := w.svc.Remind(t.Context(), sam, number)
	if err != nil {
		t.Fatalf("remind %s: %v", number, err)
	}
	return sent
}

// A reminder sent by hand is the email that fits the day: before the due
// date the reminder, saying how long is left, which on the day itself is
// today; after it, the overdue email, saying when it was due. It goes to
// each address the invoice goes to, each with a link of its own that keys
// it; the trail, and so the invoice's history, says who sent it, which step
// and to whom; and the page comes back with it.
func TestARemindSentByHand(t *testing.T) {
	tests := []struct {
		title, due        string
		template, subject string
		step              string
		days              int
	}{
		{"Due in five days", "2026-12-13", mail.TemplateReminder, "Payment reminder: due in 5 days", "before", 5},
		{"Due tomorrow", "2026-12-09", mail.TemplateReminder, "Payment reminder: due tomorrow", "before", 1},
		{"Due today", "2026-12-08", mail.TemplateReminder, "Payment reminder: due today", "before", 0},
		{"A day late", "2026-12-07", mail.TemplateOverdue, "Overdue: invoice was due Dec 7", "after", 1},
		{"Two weeks late", "2026-11-24", mail.TemplateOverdue, "Overdue: invoice was due Nov 24", "after", 14},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			w := reminding(t)
			c := w.fields(t)
			to := []string{c.Email, "billing@kestrel.example"}
			inv := w.owing(t, c, tt.title, tt.due, to).Invoice
			links := len(w.linksOf(t, inv.ID))

			page := w.remind(t, *inv.Number)

			got := w.reminders(t)
			ls := w.linksOf(t, inv.ID)
			if len(got) != 2 || len(ls) != links+2 {
				t.Fatalf("%d reminders and %d new links, want one of each for each address", len(got), len(ls)-links)
			}
			for i, m := range got {
				l := ls[links+i]
				if m.Template != tt.template || m.Subject != tt.subject || m.ToAddress != to[i] || l.Email != to[i] ||
					m.Params["days"] != fmt.Sprint(tt.days) || m.DocumentID == nil || *m.DocumentID != inv.ID ||
					m.DedupeKey == nil || *m.DedupeKey != fmt.Sprintf("reminder:%d:link:%d", inv.ID, l.ID) {
					t.Fatalf("reminder %d: %s %q to %s, %s, keyed %v; link %+v", i, m.Template, m.Subject, m.ToAddress,
						said(t, m.Params), *m.DedupeKey, l)
				}
			}
			trail := w.reminded(t)
			if len(trail) != 1 || trail[0].Actor != "Sam Ortiz" || trail[0].Customer == nil || *trail[0].Customer != c.ID ||
				trail[0].Details["step"] != tt.step || trail[0].Details["days"] != float64(tt.days) ||
				said(t, trail[0].Details["to"]) != said(t, to) {
				t.Fatalf("the trail says %+v", trail)
			}
			if page.Invoice.ID != inv.ID || len(page.History) == 0 || page.History[0].Action != invoices.ActionReminded {
				t.Fatalf("the page came back as %d, its history %q", page.Invoice.ID, actions(page.History))
			}
		})
	}
}

// A person on staff chose to send it, so nothing staff chose that keeps the
// daily reminders from an invoice keeps one sent by hand: the invoice's
// opt-out or its customer's, the customer being archived, or reminders
// having gone that day. Each sent goes, however many; and the worker, coming
// after it that day, sends nothing more, as the customer has been reminded.
// What the customer's people chose for themselves still holds, which
// TestRemindersLeaveOutWhoLeftThemselvesOut follows.
func TestARemindByHandGoesWhateverLeavesItOut(t *testing.T) {
	w := reminding(t)
	to := []string{"billing@kestrel.example"}
	off := false
	// Due in three days, so that the worker reminds each of them today.
	const due = "2026-12-11"
	numbers := []string{}
	for _, inv := range []*invoices.Sent{
		w.owing(t, w.customer(t, "Harbor Dental", "", ""), "Left out on its own", due, to,
			func(in *invoices.Input) { in.Reminders = &off }),
		w.owing(t, w.customer(t, "Alder Books", "", "", func(c *models.Customer) { c.RemindersOff = true }),
			"Its customer left out", due, to),
	} {
		numbers = append(numbers, *inv.Invoice.Number)
	}
	archived := w.customer(t, "Fern Cafe", "", "")
	numbers = append(numbers, *w.owing(t, archived, "Its customer archived", due, to).Invoice.Number)
	w.archive(t, archived)
	reminded := w.owing(t, w.fields(t), "Reminded today", due, to)
	numbers = append(numbers, *reminded.Invoice.Number)
	w.remindDue(t, 1)

	for _, number := range numbers {
		w.remind(t, number)
	}
	w.remind(t, *reminded.Invoice.Number)

	got := []string{}
	for _, m := range w.reminders(t) {
		got = append(got, m.Params["title"].(string))
	}
	if want := []string{
		"Reminded today", "Left out on its own", "Its customer left out", "Its customer archived", "Reminded today",
		"Reminded today",
	}; !slices.Equal(got, want) {
		t.Fatalf("reminded %q, want %q", got, want)
	}
	keys := map[string]bool{}
	for _, m := range w.reminders(t) {
		keys[*m.DedupeKey] = true
	}
	if len(keys) != len(got) {
		t.Fatalf("%d keys for %d reminders", len(keys), len(got))
	}

	// The worker counts the one in reminders among the day's, and sends
	// nothing more.
	n, err := w.svc.RemindDue(t.Context())
	if n != 1 || err != nil || len(w.reminders(t)) != len(got) {
		t.Fatalf("RemindDue = %d, %v, with %d reminders; want the one in reminders counted, and none more", n, err,
			len(w.reminders(t)))
	}
}

// The worker reminds nobody a person reminded earlier that day: the customer
// has heard from the business already.
func TestTheWorkerFollowsNoReminderSentByHand(t *testing.T) {
	w := reminding(t)
	sent := w.owing(t, w.fields(t), "Website redesign", "2026-12-11", []string{"billing@kestrel.example"})
	w.remind(t, *sent.Invoice.Number)

	w.remindDue(t, 1)
	if got := w.reminders(t); len(got) != 1 {
		t.Fatalf("%d reminders, want only the one sent by hand", len(got))
	}
}

// Only an open invoice is reminded: a void one is refused, saying why, and
// a number no invoice has is not found. Neither leaves anything behind.
func TestOnlyAnOpenInvoiceIsReminded(t *testing.T) {
	w := reminding(t)
	void := w.owing(t, w.fields(t), "Billed twice", "2026-12-11", []string{"billing@kestrel.example"})
	number := *void.Invoice.Number
	if _, err := w.svc.Void(t.Context(), sam, number, "Billed twice.", number); err != nil {
		t.Fatal(err)
	}
	before := w.snapshot(t)

	_, err := w.svc.Remind(t.Context(), sam, number)
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != number+" is not waiting to be paid, so it is sent no reminder." {
		t.Fatalf("Remind of a void invoice = %v", err)
	}
	if _, err := w.svc.Remind(t.Context(), sam, "INV-2026-9999"); !coded(err, apierr.CodeNotFound) {
		t.Fatalf("Remind of no invoice = %v, want not found", err)
	}
	if w.snapshot(t) != before {
		t.Fatal("a reminder refused changed something")
	}
}

// Trouble at any step of a reminder sent by hand leaves nothing of it: no
// email, no link and no entry; and says what went wrong. So does a due date
// that is no day.
func TestARemindByHandThatFailsLeavesNothing(t *testing.T) {
	tests := []struct {
		name  string
		fault *testsupport.Fault
		want  string
	}{
		{"locking the invoice", &testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "find the invoice"},
		{"reading the customer", &testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the invoice's customer"},
		{"reading who is in reminders", &testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			"read the customers' people"},
		{"making the link", &testsupport.Fault{Op: testsupport.Create, Table: "document_links"}, ""},
		{"queueing the email", &testsupport.Fault{Op: testsupport.Create, Table: "emails"}, "queue the reminder email"},
		{"keeping the entry", &testsupport.Fault{Op: testsupport.Create, Table: "activity"}, ""},
		{"reading the page", &testsupport.Fault{Op: testsupport.Query, Table: "activity"},
			"read what happened to the invoice"},
		{"a due date that is no day", nil, "read the invoice's due date"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := reminding(t)
			sent := w.owing(t, w.fields(t), "Website redesign", "2026-12-11", []string{"billing@kestrel.example"})
			if tt.fault == nil {
				if err := w.db.Model(&models.Invoice{}).Where("id = ?", sent.Invoice.ID).
					Update("due_on", "soon").Error; err != nil {
					t.Fatal(err)
				}
			}
			before := w.snapshot(t)
			// The fault ends with the subtest, so that the snapshot after
			// it can be read.
			t.Run("in trouble", func(t *testing.T) {
				if tt.fault != nil {
					testsupport.Fail(t, w.db, *tt.fault)
				}
				page, err := w.svc.Remind(t.Context(), sam, *sent.Invoice.Number)
				if page != nil || err == nil || !strings.Contains(err.Error(), tt.want) ||
					(tt.fault != nil && !errors.Is(err, testsupport.ErrInjected)) {
					t.Fatalf("Remind = %v, %v; want trouble saying %q", page, err, tt.want)
				}
			})
			if w.snapshot(t) != before {
				t.Fatal("a reminder that failed changed something")
			}
		})
	}
}

// Choosing several sends each open invoice the reminder that fits the day,
// as Remind does, but passes over, as the daily reminders do, an invoice left
// out of reminders, on its own or with its customer, one whose customer is
// archived, and one reminded already that day; and counts each, with those
// not open (a draft, a void invoice, one nobody has). An invoice chosen twice
// is reminded once.
func TestRemindingChosenInvoices(t *testing.T) {
	w := reminding(t)
	to := []string{"billing@kestrel.example"}
	off := false
	kestrel := w.fields(t)
	soon := w.owing(t, kestrel, "Due in five days", "2026-12-13", to).Invoice
	late := w.owing(t, kestrel, "Two days late", "2026-12-06", to).Invoice
	reminded := w.owing(t, kestrel, "Reminded today", "2026-12-11", to).Invoice
	w.remindDue(t, 1)
	leftOut := w.owing(t, kestrel, "Left out on its own", "2026-12-13", to,
		func(in *invoices.Input) { in.Reminders = &off }).Invoice
	alder := w.customer(t, "Alder Books", "", "", func(c *models.Customer) { c.RemindersOff = true })
	itsCustomer := w.owing(t, alder, "Its customer left out", "2026-12-13", to).Invoice
	fern := w.customer(t, "Fern Cafe", "", "")
	archived := w.owing(t, fern, "Its customer archived", "2026-12-13", to).Invoice
	w.archive(t, fern)
	void := w.owing(t, kestrel, "Void", "2026-12-13", to).Invoice
	if _, err := w.svc.Void(t.Context(), sam, *void.Number, "Billed twice.", *void.Number); err != nil {
		t.Fatal(err)
	}
	draft := redesign(kestrel)
	draft.Title, draft.Lines = "A draft", draft.Lines[:1]
	d := w.make(t, draft)
	before := len(w.reminders(t))

	got, err := w.svc.RemindChosen(t.Context(), sam, []uint64{
		late.ID, soon.ID, reminded.ID, leftOut.ID, itsCustomer.ID, archived.ID, void.ID, d.Invoice.ID, 9999, soon.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := (invoices.Reminded{Sent: 2, LeftOut: 3, Today: 1, NotOpen: 3}); got != want {
		t.Fatalf("RemindChosen = %+v, want %+v", got, want)
	}
	sent := w.reminders(t)[before:]
	titles := []string{}
	for _, m := range sent {
		titles = append(titles, fmt.Sprintf("%s %s", m.Template, m.Params["title"]))
		ls := w.linksOf(t, *m.DocumentID)
		if *m.DedupeKey != fmt.Sprintf("reminder:%d:link:%d", *m.DocumentID, ls[len(ls)-1].ID) {
			t.Errorf("%s keyed %s", m.Params["title"], *m.DedupeKey)
		}
	}
	if want := []string{"reminder Due in five days", "overdue Two days late"}; !slices.Equal(titles, want) {
		t.Fatalf("reminded %q, want %q", titles, want)
	}
	trail := w.reminded(t)
	if len(trail) != 3 || trail[1].Actor != "Sam Ortiz" || trail[2].Actor != "Sam Ortiz" ||
		trail[2].Details["step"] != "after" || trail[2].Details["days"] != float64(2) {
		t.Fatalf("the trail says %+v", trail)
	}

	// Chosen again, each was reminded today.
	got, err = w.svc.RemindChosen(t.Context(), sam, []uint64{soon.ID, late.ID})
	if want := (invoices.Reminded{Today: 2}); got != want || err != nil {
		t.Fatalf("RemindChosen again = %+v, %v; want %+v", got, err, want)
	}
}

// Choosing none, or more than a page and then some, is refused, naming the
// choice, and sends nothing.
func TestRemindingTooFewOrTooManyChosen(t *testing.T) {
	w := reminding(t)
	w.owing(t, w.fields(t), "Website redesign", "2026-12-11", []string{"billing@kestrel.example"})
	many := make([]uint64, invoices.MaxChosen+1)
	for i := range many {
		many[i] = uint64(i + 1)
	}
	for _, ids := range [][]uint64{nil, many} {
		got, err := w.svc.RemindChosen(t.Context(), sam, ids)
		if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "ids" || got != (invoices.Reminded{}) {
			t.Fatalf("RemindChosen of %d = %+v, %v", len(ids), got, err)
		}
	}
	if n := len(w.reminders(t)); n != 0 {
		t.Fatalf("%d reminders, want none", n)
	}
}

// Trouble at any step of reminding one of several leaves nothing of that one,
// keeps those reminded before it, and stops the rest: it is returned with the
// count so far. Chosen again, those reminded are passed over and the rest go.
func TestRemindingChosenInvoicesStopsAtTrouble(t *testing.T) {
	tests := []struct {
		name  string
		fault *testsupport.Fault
		want  string
	}{
		{"locking the invoice", &testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1},
			"find the invoice to remind"},
		{"reading the customer", &testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1},
			"find the invoice's customer"},
		{"reading the trail", &testsupport.Fault{Op: testsupport.Query, Table: "activity", After: 1},
			"find whether the invoice was reminded today"},
		// The first's people are read for who is in reminders, then to name
		// each address.
		{"reading who is in reminders", &testsupport.Fault{Op: testsupport.Query, Table: "customer_people", After: 2},
			"read the customers' people"},
		{"making the link", &testsupport.Fault{Op: testsupport.Create, Table: "document_links", After: 1}, ""},
		{"queueing the email", &testsupport.Fault{Op: testsupport.Create, Table: "emails", After: 1},
			"queue the reminder email"},
		{"keeping the entry", &testsupport.Fault{Op: testsupport.Create, Table: "activity", After: 1}, ""},
		{"a due date that is no day", nil, "read the invoice's due date"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := reminding(t)
			c := w.fields(t)
			to := []string{"billing@kestrel.example"}
			first := w.owing(t, c, "First", "2026-12-11", to).Invoice
			second := w.owing(t, c, "Second", "2026-12-11", to).Invoice
			if tt.fault == nil {
				if err := w.db.Model(&models.Invoice{}).Where("id = ?", second.ID).
					Update("due_on", "soon").Error; err != nil {
					t.Fatal(err)
				}
			}
			t.Run("in trouble", func(t *testing.T) {
				if tt.fault != nil {
					testsupport.Fail(t, w.db, *tt.fault)
				}
				got, err := w.svc.RemindChosen(t.Context(), sam, []uint64{first.ID, second.ID})
				if got != (invoices.Reminded{Sent: 1}) || err == nil || !strings.Contains(err.Error(), tt.want) ||
					(tt.fault != nil && !errors.Is(err, testsupport.ErrInjected)) {
					t.Fatalf("RemindChosen = %+v, %v; want the first sent, and trouble saying %q", got, err, tt.want)
				}
			})
			if got := w.reminders(t); len(got) != 1 || *got[0].DocumentID != first.ID {
				t.Fatalf("reminded %d, want the first alone", len(got))
			}
			if n := len(w.reminded(t)); n != 1 {
				t.Fatalf("%d entries, want the first's alone", n)
			}
			if tt.fault == nil {
				return
			}
			got, err := w.svc.RemindChosen(t.Context(), sam, []uint64{first.ID, second.ID})
			if want := (invoices.Reminded{Sent: 1, Today: 1}); got != want || err != nil {
				t.Fatalf("chosen again: %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

// What is overdue is how many invoices are, and what they come to in each
// currency, by its code, none converted; and the notice beside it says the
// days after the due date that reminders go, as Late fees sets them.
func TestWhatIsOverdue(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	w.owing(t, c, "Two days late", "2026-12-06", to)
	w.owing(t, c, "A week late", "2026-12-01", to)
	w.owing(t, c, "Due in five days", "2026-12-13", to)
	euros := w.owing(t, c, "Paid in euros", "2026-12-02", to).Invoice
	if err := w.db.Model(&models.Invoice{}).Where("id = ?", euros.ID).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}

	got, err := w.svc.Overdue(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := (invoices.OverdueSum{Count: 3, Totals: []invoices.Owed{{"EUR", 120000}, {"USD", 240000}}}); fmt.Sprint(got) !=
		fmt.Sprint(want) {
		t.Fatalf("Overdue = %+v, want %+v", got, want)
	}
	if got := w.svc.RemindsAfter(); !slices.Equal(got, []int{3, 7, 14}) {
		t.Fatalf("RemindsAfter = %v", got)
	}
	w.rules.v.LateFees.RemindAfter = ""
	if got := w.svc.RemindsAfter(); len(got) != 0 {
		t.Fatalf("RemindsAfter with none = %v", got)
	}

	// With nothing overdue, there is nothing to add up.
	none, err := newWorld(t).svc.Overdue(t.Context())
	if err != nil || none.Count != 0 || none.Totals == nil || len(none.Totals) != 0 {
		t.Fatalf("Overdue of none = %+v, %v", none, err)
	}
}

// Remind all now sends every overdue invoice the overdue email, the longest
// overdue first, passing over, as the daily reminders do, those left out and
// those reminded already that day; an invoice not yet late is not reminded.
func TestRemindingEveryOverdueInvoice(t *testing.T) {
	w := reminding(t)
	to := []string{"billing@kestrel.example"}
	off := false
	c := w.fields(t)
	w.owing(t, c, "Two days late", "2026-12-06", to)
	w.owing(t, c, "Eight days late", "2026-11-30", to)
	w.owing(t, c, "Left out", "2026-12-02", to, func(in *invoices.Input) { in.Reminders = &off })
	// Three days after its due date, the morning's reminders wrote about it.
	w.owing(t, c, "Three days late", "2026-12-05", to)
	w.owing(t, c, "Due in five days", "2026-12-13", to)
	w.remindDue(t, 1)

	got, err := w.svc.RemindOverdue(t.Context(), sam)
	if want := (invoices.Reminded{Sent: 2, LeftOut: 1, Today: 1}); got != want || err != nil {
		t.Fatalf("RemindOverdue = %+v, %v; want %+v", got, err, want)
	}
	titles := []string{}
	for _, m := range w.reminders(t) {
		titles = append(titles, fmt.Sprintf("%s %s", m.Template, m.Params["title"]))
	}
	if want := []string{"overdue Three days late", "overdue Eight days late", "overdue Two days late"}; !slices.Equal(titles, want) {
		t.Fatalf("reminded %q, want %q", titles, want)
	}

	t.Run("in trouble", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
		got, err := w.svc.RemindOverdue(t.Context(), sam)
		if got != (invoices.Reminded{}) || !errors.Is(err, testsupport.ErrInjected) ||
			!strings.Contains(err.Error(), "find the overdue invoices to remind") {
			t.Fatalf("RemindOverdue = %+v, %v; want trouble finding them", got, err)
		}
	})
}
