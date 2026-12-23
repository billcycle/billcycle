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

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// remindsAt are reminders as Settings › Late fees sets them unless changed:
// three days before the due date, and three, seven and fourteen days after,
// none while autopay is collecting an invoice or a bank payment towards it is
// clearing.
func remindsAt() settings.LateFees {
	return settings.LateFees{
		RemindBefore: true, RemindBeforeDays: 3, RemindAfter: "3,7,14", SkipAutopay: true, SkipClearing: true,
	}
}

// reminding is a world whose business reminds as remindsAt says, with a
// day's design on its price list.
func reminding(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	w.rules.v.LateFees = remindsAt()
	return w
}

// owing sends c an invoice for a day's design, titled title and due on due,
// two days before the clock's day, to the addresses given, as each edit
// changes it first; and returns it, failing the test if it cannot.
func (w *world) owing(t *testing.T, c *models.Customer, title, due string, to []string,
	edits ...func(*invoices.Input),
) *invoices.Sent {
	t.Helper()
	in := redesign(c)
	in.Title, in.IssuedOn, in.DueOn, in.SendTo, in.Lines = title, "2026-11-01", due, to, in.Lines[:1]
	for _, edit := range edits {
		edit(&in)
	}
	was := w.clock
	w.clock = was.Add(-48 * time.Hour)
	defer func() { w.clock = was }()
	return w.send(t, w.make(t, in), to...)
}

// clearing has a bank payment of amount towards s's invoice clearing, as its
// start leaves it.
func (w *world) clearing(t *testing.T, s *invoices.Sent, amount int64) {
	t.Helper()
	if err := w.db.Model(&s.Invoice).Update("amount_clearing", amount).Error; err != nil {
		t.Fatal(err)
	}
}

// autopayAt has autopay at state with s's invoice, as charging it leaves it,
// its customer's autopay on with a saved card if it was not on before.
func (w *world) autopayAt(t *testing.T, s *invoices.Sent, state string) {
	t.Helper()
	var c models.Customer
	if err := w.db.Take(&c, s.Invoice.CustomerID).Error; err != nil {
		t.Fatal(err)
	}
	if c.Autopay != models.AutopayOn {
		w.charges(t, &c, models.MethodCard, models.ChargeOnIssued)
	}
	if err := w.db.Model(&s.Invoice).Update("autopay_state", state).Error; err != nil {
		t.Fatal(err)
	}
}

// reminders are the reminders queued, before the due date and after, the
// first first.
func (w *world) reminders(t *testing.T) []mailed {
	t.Helper()
	var out []mailed
	for _, m := range w.outbox(t) {
		if m.Template == mail.TemplateReminder || m.Template == mail.TemplateOverdue {
			out = append(out, m)
		}
	}
	return out
}

// reminded are the trail's entries for reminders, the first first.
func (w *world) reminded(t *testing.T) []entry {
	t.Helper()
	var out []entry
	for _, e := range w.entries(t) {
		if e.Action == invoices.ActionReminded {
			out = append(out, e)
		}
	}
	return out
}

// remindDue sends today's reminders, failing the test unless want invoices
// were reminded today and nothing met trouble.
func (w *world) remindDue(t *testing.T, want int) {
	t.Helper()
	n, err := w.svc.RemindDue(t.Context())
	if n != want || err != nil {
		t.Fatalf("RemindDue = %d, %v; want %d", n, err, want)
	}
}

// An invoice is reminded on the days Settings › Late fees sets, counted from
// when it is due: before it, with the reminder, and after it, with the
// overdue email, the oldest first. On any other day, and once the last day
// after has passed, it is not. Each reminder is an email to every address
// the invoice was sent to, with a link of its own, about the invoice and its
// customer; and the trail, the invoice's history among it, says BillCycle
// sent it, which step, and to whom.
func TestRemindersGoOnTheDaysLateFeesSets(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	sent := map[string]*invoices.Sent{}
	for _, inv := range []struct{ title, due string }{
		{"Fifteen days late", "2026-11-23"},
		{"Two weeks late", "2026-11-24"},
		{"Due in three days", "2026-12-11"},
		{"A week late", "2026-12-01"},
		{"Due tomorrow", "2026-12-09"},
		{"Due today", "2026-12-08"},
		{"Three days late", "2026-12-05"},
		{"Due in two days", "2026-12-10"},
	} {
		sent[inv.title] = w.owing(t, c, inv.title, inv.due, to)
	}
	links := len(w.linksOf(t, sent["Due in three days"].Invoice.ID))

	w.remindDue(t, 4)

	got := []string{}
	for _, m := range w.reminders(t) {
		got = append(got, fmt.Sprintf("%s %s: %s", m.Template, m.Params["title"], m.Subject))
	}
	want := []string{
		"overdue Two weeks late: Overdue: invoice was due Nov 24",
		"overdue A week late: Overdue: invoice was due Dec 1",
		"overdue Three days late: Overdue: invoice was due Dec 5",
		"reminder Due in three days: Payment reminder: due in 3 days",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("reminded:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	soon := sent["Due in three days"].Invoice
	before := w.reminders(t)[3]
	ls := w.linksOf(t, soon.ID)
	if len(ls) != links+1 || ls[len(ls)-1].Email != "billing@kestrel.example" {
		t.Fatalf("links after the reminder: %+v, want one more, to the address reminded", ls)
	}
	if before.ToAddress != "billing@kestrel.example" || before.ToName != "" || before.Language != "en" ||
		before.CustomerID == nil || *before.CustomerID != c.ID || before.DocumentKind != models.LinkInvoice ||
		before.DocumentID == nil || *before.DocumentID != soon.ID || before.AttachPDF ||
		before.DedupeKey == nil || *before.DedupeKey != fmt.Sprintf("reminder:%d:2026-12-08:0", soon.ID) {
		t.Fatalf("the reminder: %+v", before.Email)
	}
	wantParams := map[string]any{
		"customer": "Kestrel Law", "first": "Nora", "number": *soon.Number, "title": "Due in three days",
		"issued": "Nov 1, 2026", "due": "Dec 11, 2026", "due_long": "Friday, December 11", "amount": "$1,200.00",
		"days": "3", "tomorrow": false,
	}
	link, _ := before.Params["link"].(string)
	delete(before.Params, "link")
	if said(t, before.Params) != said(t, wantParams) || !strings.HasPrefix(link, site+"/i/") {
		t.Fatalf("the reminder says %s, with link %q", said(t, before.Params), link)
	}
	late := w.reminders(t)[0]
	if late.Params["due_full"] != "November 24, 2026" || late.Params["due_short"] != "Nov 24" ||
		late.Params["days"] != "14" || late.Params["yesterday"] != false || late.AttachPDF {
		t.Fatalf("the overdue email says %s", said(t, late.Params))
	}

	trail := w.reminded(t)
	if len(trail) != 4 {
		t.Fatalf("the trail has %d reminders, want 4", len(trail))
	}
	if e := trail[3]; e.Actor != "BillCycle" || e.Customer == nil || *e.Customer != c.ID ||
		said(t, e.Details) != said(t, map[string]any{
			"currency": "USD", "days": 3, "number": *soon.Number, "step": "before", "title": "Due in three days",
			"to": to, "total": 120000,
		}) {
		t.Fatalf("the trail says %+v", e)
	}
	if e := trail[0]; e.Details["step"] != "after" || e.Details["days"] != float64(14) {
		t.Fatalf("the trail says %+v of the overdue reminder", e)
	}
	page, err := w.svc.Sent(t.Context(), *soon.Number)
	if err != nil {
		t.Fatal(err)
	}
	if got := actions(page.History); !slices.Equal(got, []string{
		invoices.ActionReminded, invoices.ActionSent, invoices.ActionDraftMade,
	}) {
		t.Fatalf("the invoice's history: %q", got)
	}
}

// A reminder goes to each address the invoice was sent to, each with a link
// of its own: the customer's own address with their contact's name, as the
// invoice did.
func TestRemindersGoToEachAddress(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	sent := w.owing(t, c, "Website redesign", "2026-12-11", []string{c.Email, "billing@kestrel.example"})

	w.remindDue(t, 1)

	got := []string{}
	for _, m := range w.reminders(t) {
		got = append(got, fmt.Sprintf("%s <%s> %s", m.ToName, m.ToAddress, *m.DedupeKey))
	}
	id := sent.Invoice.ID
	if want := []string{
		fmt.Sprintf("Dr. Nora Fields <kestrel-law@example.com> reminder:%d:2026-12-08:0", id),
		fmt.Sprintf(" <billing@kestrel.example> reminder:%d:2026-12-08:1", id),
	}; !slices.Equal(got, want) {
		t.Fatalf("reminded %q, want %q", got, want)
	}
	if e := w.reminded(t); len(e) != 1 || said(t, e[0].Details["to"]) != said(t, sent.Invoice.SendTo) {
		t.Fatalf("the trail says %+v", e)
	}
}

// optedOut is a world where Kestrel Law's contact, at the firm's own address,
// and Harbor Dental's, at theirs, left themselves out of reminders: Kestrel's
// invoice, due on December 11, went to the firm's address and its billing
// address, and Harbor's to its contact alone.
func optedOut(t *testing.T) (w *world, kestrel, harbor models.Invoice) {
	t.Helper()
	w = reminding(t)
	k, h := w.fields(t), w.customer(t, "Harbor Dental", "", "")
	for _, c := range []*models.Customer{k, h} {
		if err := people.SetContact(t.Context(), w.db, c, "Sam Ortiz", now); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.db.Model(&models.Membership{}).Where("customer_id IN ?", []uint64{k.ID, h.ID}).
		Update("reminders_off", true).Error; err != nil {
		t.Fatal(err)
	}
	kestrel = w.owing(t, k, "Kestrel", "2026-12-11", []string{k.Email, "billing@kestrel.example"}).Invoice
	harbor = w.owing(t, h, "Harbor", "2026-12-11", []string{h.Email}).Invoice
	return w, kestrel, harbor
}

// sentTo are the addresses each reminder queued went to, with the title of
// the invoice it was of, the first first.
func (w *world) sentTo(t *testing.T) []string {
	t.Helper()
	out := []string{}
	for _, m := range w.reminders(t) {
		out = append(out, fmt.Sprintf("%s: %s", m.Params["title"], m.ToAddress))
	}
	return out
}

// The daily reminders, those staff send to several invoices at once and one
// sent from an invoice's page go to the addresses an invoice went to but
// those of the customer's people who left themselves out of reminders, as
// the trail, Coming up and the invoice's page say: what a person chose for
// themselves holds whoever sends the reminder. An invoice none of whose
// addresses is left is not reminded: it is passed over as left out among
// several, and refused from its page, saying why.
func TestRemindersLeaveOutWhoLeftThemselvesOut(t *testing.T) {
	const day = 24 * time.Hour
	t.Run("daily", func(t *testing.T) {
		w, kestrel, _ := optedOut(t)
		coming, err := w.svc.RemindersComing(t.Context(), day)
		if err != nil {
			t.Fatal(err)
		}
		if rows := comingRows(w.svc, coming); !slices.Equal(rows,
			[]string{"2026-12-08T07:00 before 3, due 2026-12-11: Kestrel (1 emails)"}) {
			t.Fatalf("coming: %q", rows)
		}
		opened, err := w.svc.ComingReminder(t.Context(), *kestrel.Number, "2026-12-08", day)
		if err != nil || opened.Message.To.Address != "billing@kestrel.example" || opened.Addresses != 1 {
			t.Fatalf("the reminder coming: %+v, %v", opened, err)
		}

		w.remindDue(t, 1)
		if got := w.sentTo(t); !slices.Equal(got, []string{"Kestrel: billing@kestrel.example"}) {
			t.Fatalf("reminded %q", got)
		}
		if e := w.reminded(t); len(e) != 1 || said(t, e[0].Details["to"]) != `["billing@kestrel.example"]` {
			t.Fatalf("the trail says %+v", e)
		}
	})
	t.Run("chosen", func(t *testing.T) {
		w, kestrel, harbor := optedOut(t)
		got, err := w.svc.RemindChosen(t.Context(), sam, []uint64{kestrel.ID, harbor.ID})
		if want := (invoices.Reminded{Sent: 1, LeftOut: 1}); got != want || err != nil {
			t.Fatalf("RemindChosen = %+v, %v; want %+v", got, err, want)
		}
		if got := w.sentTo(t); !slices.Equal(got, []string{"Kestrel: billing@kestrel.example"}) {
			t.Fatalf("reminded %q", got)
		}
		if e := w.reminded(t); len(e) != 1 || said(t, e[0].Details["to"]) != `["billing@kestrel.example"]` {
			t.Fatalf("the trail says %+v", e)
		}
	})
	t.Run("by hand", func(t *testing.T) {
		w, kestrel, harbor := optedOut(t)
		page, err := w.svc.Remind(t.Context(), sam, *kestrel.Number)
		if err != nil {
			t.Fatal(err)
		}
		if got := w.sentTo(t); !slices.Equal(got, []string{"Kestrel: billing@kestrel.example"}) {
			t.Fatalf("reminded %q", got)
		}
		if e := w.reminded(t); len(e) != 1 || said(t, e[0].Details["to"]) != `["billing@kestrel.example"]` {
			t.Fatalf("the trail says %+v", e)
		}
		if !slices.Equal(page.RemindersTo, []string{"billing@kestrel.example"}) {
			t.Fatalf("the page says reminders go to %q", page.RemindersTo)
		}

		before := w.snapshot(t)
		_, err = w.svc.Remind(t.Context(), sam, *harbor.Number)
		if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != "Everybody "+*harbor.Number+
			" goes to turned their reminders off, so it is sent no reminder." {
			t.Fatalf("Remind of an invoice nobody takes reminders of = %v", err)
		}
		if w.snapshot(t) != before {
			t.Fatal("the reminder refused changed something")
		}
	})
}

// Only an open invoice, sent before today, to a customer on the lists, is
// reminded, and only while neither it nor its customer is left out of
// reminders, and no bank payment towards it is clearing.
func TestWhoIsLeftOutOfReminders(t *testing.T) {
	w := reminding(t)
	const due = "2026-12-11"
	to := []string{"billing@kestrel.example"}
	off := false

	w.owing(t, w.fields(t), "In reminders", due, to)
	w.owing(t, w.customer(t, "Harbor Dental", "", ""), "Left out on its own", due, to,
		func(in *invoices.Input) { in.Reminders = &off })
	w.owing(t, w.customer(t, "Alder Books", "", "", func(c *models.Customer) { c.RemindersOff = true }),
		"Its customer left out", due, to)
	archived := w.customer(t, "Fern Cafe", "", "")
	w.owing(t, archived, "Its customer archived", due, to)
	w.archive(t, archived)
	void := w.owing(t, w.customer(t, "Gull Yoga", "", ""), "Void", due, to)
	number := *void.Invoice.Number
	if _, err := w.svc.Void(t.Context(), sam, number, "Billed twice.", number); err != nil {
		t.Fatal(err)
	}
	today := redesign(w.customer(t, "Heron Studio", "", ""))
	today.Title, today.DueOn, today.SendTo, today.Lines = "Sent today", due, to, today.Lines[:1]
	w.send(t, w.make(t, today), to...)
	draft := redesign(w.customer(t, "Ivy Florist", "", ""))
	draft.Title, draft.DueOn, draft.Lines = "A draft", due, draft.Lines[:1]
	w.make(t, draft)
	w.clearing(t, w.owing(t, w.customer(t, "Juniper Gym", "", ""), "A bank payment clearing", due, to), 100)
	// Autopay collecting it, or having marked it uncollectible, leaves it
	// out; kept due after the last try, it is reminded as any other.
	for i, state := range models.AutopayQuietStates {
		name := []string{"Kite Surf", "Lark Press", "Marten Bakery"}[i]
		w.autopayAt(t, w.owing(t, w.customer(t, name, "", ""), "Autopay "+state, due, to), state)
	}
	w.autopayAt(t, w.owing(t, w.customer(t, "Nettle Farm", "", ""), "Kept due", due, to), models.AutopayKeptDue)

	w.remindDue(t, 2)
	if got := w.reminders(t); len(got) != 2 || got[0].Params["title"] != "In reminders" ||
		got[1].Params["title"] != "Kept due" {
		t.Fatalf("reminded %d, want the one in reminders and the one kept due", len(got))
	}
}

// Settings › Late fees' No reminders for says which of the invoices autopay
// is collecting and those with a bank payment clearing are left alone: each
// kind it does not name is reminded as any other, and Coming up says so. An
// invoice marked uncollectible after autopay's last try is never reminded,
// whatever it says.
func TestNoRemindersForWhatLateFeesNames(t *testing.T) {
	const due = "2026-12-11"
	to := []string{"billing@kestrel.example"}
	tests := []struct {
		name              string
		autopay, clearing bool
		want              []string
	}{
		{"both kinds left out", true, true, []string{"In reminders"}},
		{"autopay's reminded", false, true, []string{"In reminders", "Autopay waiting", "Autopay retrying"}},
		{"those clearing reminded", true, false, []string{"In reminders", "A bank payment clearing"}},
		{"neither left out", false, false,
			[]string{"In reminders", "A bank payment clearing", "Autopay waiting", "Autopay retrying"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := reminding(t)
			w.rules.v.LateFees.SkipAutopay, w.rules.v.LateFees.SkipClearing = tt.autopay, tt.clearing
			w.owing(t, w.fields(t), "In reminders", due, to)
			w.clearing(t, w.owing(t, w.customer(t, "Juniper Gym", "", ""), "A bank payment clearing", due, to), 100)
			for i, state := range models.AutopayQuietStates {
				name := []string{"Kite Surf", "Lark Press", "Marten Bakery"}[i]
				w.autopayAt(t, w.owing(t, w.customer(t, name, "", ""), "Autopay "+state, due, to), state)
			}

			coming, err := w.svc.RemindersComing(t.Context(), time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			listed := []string{}
			for _, c := range coming {
				for _, l := range c.Invoices {
					listed = append(listed, l.Invoice.Title)
				}
			}
			w.remindDue(t, len(tt.want))
			got := []string{}
			for _, m := range w.reminders(t) {
				got = append(got, fmt.Sprint(m.Params["title"]))
			}
			if !slices.Equal(got, tt.want) || !slices.Equal(listed, tt.want) {
				t.Fatalf("reminded %q and Coming up listed %q, want %q", got, listed, tt.want)
			}
		})
	}
}

// What Settings › Late fees sets is what goes: no reminder before the due
// date when that is off, none after when no days are given, and the emails
// say a day before and a day after the way people do.
func TestRemindersFollowLateFees(t *testing.T) {
	tests := []struct {
		name  string
		rules settings.LateFees
		want  []string
	}{
		{"none before", settings.LateFees{RemindBeforeDays: 3, RemindAfter: "3,7,14"},
			[]string{"overdue Three days late: Overdue: invoice was due Dec 5"}},
		{"none after", settings.LateFees{RemindBefore: true, RemindBeforeDays: 3},
			[]string{"reminder Due in three days: Payment reminder: due in 3 days"}},
		{"a day either side", settings.LateFees{RemindBefore: true, RemindBeforeDays: 1, RemindAfter: "1"},
			[]string{
				"overdue Due yesterday: Overdue: invoice was due Dec 7",
				"reminder Due tomorrow: Payment reminder: due tomorrow",
			}},
		{"none at all", settings.LateFees{RemindBeforeDays: 3}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := reminding(t)
			w.rules.v.LateFees = tt.rules
			c := w.fields(t)
			to := []string{"billing@kestrel.example"}
			for _, inv := range []struct{ title, due string }{
				{"Three days late", "2026-12-05"}, {"Due yesterday", "2026-12-07"},
				{"Due tomorrow", "2026-12-09"}, {"Due in three days", "2026-12-11"},
			} {
				w.owing(t, c, inv.title, inv.due, to)
			}
			w.remindDue(t, len(tt.want))
			got := []string{}
			for _, m := range w.reminders(t) {
				got = append(got, fmt.Sprintf("%s %s: %s", m.Template, m.Params["title"], m.Subject))
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("reminded %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("the words for a day", func(t *testing.T) {
		w := reminding(t)
		w.rules.v.LateFees = settings.LateFees{RemindBefore: true, RemindBeforeDays: 1, RemindAfter: "1"}
		c := w.fields(t)
		w.owing(t, c, "Due yesterday", "2026-12-07", []string{"billing@kestrel.example"})
		w.owing(t, c, "Due tomorrow", "2026-12-09", []string{"billing@kestrel.example"})
		w.remindDue(t, 2)
		got := w.reminders(t)
		if got[0].Params["yesterday"] != true || got[0].Params["days"] != "1" || got[0].Params["due_full"] != "December 7, 2026" ||
			got[1].Params["tomorrow"] != true || got[1].Params["days"] != "1" {
			t.Fatalf("said %s and %s", said(t, got[0].Params), said(t, got[1].Params))
		}
	})
}

// The overdue email carries the invoice's PDF when Settings › Invoices &
// quotes says invoices do, as the email the invoice went with did; the
// reminder before the due date never does.
func TestOverdueRemindersCarryThePDFWhenInvoicesDo(t *testing.T) {
	w := reminding(t)
	w.rules.v.Invoicing.AttachPDF = true
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	w.owing(t, c, "Three days late", "2026-12-05", to)
	w.owing(t, c, "Due in three days", "2026-12-11", to)

	w.remindDue(t, 2)
	got := w.reminders(t)
	if got[0].Template != mail.TemplateOverdue || !got[0].AttachPDF || got[1].Template != mail.TemplateReminder || got[1].AttachPDF {
		t.Fatalf("carried: %s %t, %s %t", got[0].Template, got[0].AttachPDF, got[1].Template, got[1].AttachPDF)
	}
}

// An invoice is reminded once a day at most: a second run that day, as
// another instance's would be, sends nothing more and counts it still. On
// the days after, it is reminded on each day Settings sets, and on no other.
func TestRemindersGoOnceADay(t *testing.T) {
	w := reminding(t)
	w.owing(t, w.fields(t), "Website redesign", "2026-12-11", []string{"billing@kestrel.example"})

	w.remindDue(t, 1)
	w.remindDue(t, 1)
	if n := len(w.reminders(t)); n != 1 {
		t.Fatalf("%d reminders after a second run, want 1", n)
	}
	if n := len(w.reminded(t)); n != 1 {
		t.Fatalf("%d entries after a second run, want 1", n)
	}

	var days []string
	for day := now; day.Before(now.AddDate(0, 0, 24)); day = day.AddDate(0, 0, 1) {
		w.clock = day
		before := len(w.reminders(t))
		if _, err := w.svc.RemindDue(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(w.reminders(t)) > before {
			days = append(days, day.Format(time.DateOnly))
		}
	}
	if want := []string{"2026-12-14", "2026-12-18", "2026-12-25"}; !slices.Equal(days, want) {
		t.Fatalf("reminded on %q, want %q", days, want)
	}
}

// A reminder that meets trouble of the server's own is left for the next run,
// with nothing of it kept, and the others still go; the run says what the
// trouble was, and the next sends the one left.
func TestRemindersGoOnPastTrouble(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	first := w.owing(t, c, "First", "2026-12-11", to)
	second := w.owing(t, c, "Second", "2026-12-11", to)

	t.Run("in trouble", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "emails", After: 1})
		n, err := w.svc.RemindDue(t.Context())
		if n != 1 || !errors.Is(err, testsupport.ErrInjected) {
			t.Fatalf("RemindDue = %d, %v; want the one reminded, and the other's trouble", n, err)
		}
		if got := w.reminders(t); len(got) != 1 || *got[0].DocumentID != first.Invoice.ID {
			t.Fatalf("reminded %d, want only the first", len(got))
		}
		if n := len(w.reminded(t)); n != 1 {
			t.Fatalf("%d entries, want the first's alone", n)
		}
	})

	w.remindDue(t, 2)
	got := w.reminders(t)
	if len(got) != 2 || *got[1].DocumentID != second.Invoice.ID {
		t.Fatalf("reminded %d after the trouble, want the second too", len(got))
	}
}

// Trouble at any step of a reminder leaves nothing of it: no email, no link
// and no entry. The run says what went wrong.
func TestARemindThatFailsLeavesNothing(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"finding the invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "find the invoices to remind"},
		{"locking the invoice", testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1},
			"find the invoice to remind"},
		{"reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the invoice's customer"},
		{"reading who is in reminders", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			"read the customers' people"},
		{"reading the trail", testsupport.Fault{Op: testsupport.Query, Table: "activity"},
			"find whether the invoice was reminded today"},
		{"making the link", testsupport.Fault{Op: testsupport.Create, Table: "document_links"}, ""},
		{"queueing the email", testsupport.Fault{Op: testsupport.Create, Table: "emails"}, "queue the reminder email"},
		{"keeping the entry", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := reminding(t)
			w.owing(t, w.fields(t), "Website redesign", "2026-12-11", []string{"billing@kestrel.example"})
			before := w.snapshot(t)
			// The fault ends with the subtest, so that the snapshot after
			// it can be read.
			t.Run("in trouble", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				n, err := w.svc.RemindDue(t.Context())
				if n != 0 || !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.want) {
					t.Fatalf("RemindDue = %d, %v; want trouble saying %q", n, err, tt.want)
				}
			})
			if w.snapshot(t) != before {
				t.Fatal("a reminder that failed changed something")
			}
		})
	}
}

// The worker sends the day's reminders at its first look after 7:00 where the
// business is, and records how many invoices it reminded, for Settings ›
// Server. It stops when it is told to, whether looking or waiting.
func TestTheRemindersWorkerRecordsEachRun(t *testing.T) {
	w := reminding(t)
	w.owing(t, w.fields(t), "Website redesign", "2026-12-11", []string{"billing@kestrel.example"})
	runs := fakeRuns{got: make(chan string, 1)}
	svc := invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }, Runs: runs}, testsupport.Logger())
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		svc.RunReminders(ctx)
		close(done)
	}()
	var got string
	select {
	case got = <-runs.got:
	case <-time.After(5 * time.Second):
		t.Fatal("no run was recorded")
	}
	cancel()
	<-done
	if want := "went " + jobs.Reminders + " 2026-12-08: 1"; got != want {
		t.Fatalf("recorded %q, want %q", got, want)
	}
	if n := len(w.reminders(t)); n != 1 {
		t.Fatalf("%d reminders, want 1", n)
	}

	t.Run("stopped before it looks", func(t *testing.T) {
		w := reminding(t)
		w.owing(t, w.fields(t), "Website redesign", "2026-12-11", []string{"billing@kestrel.example"})
		runs := fakeRuns{got: make(chan string, 1)}
		svc := invoices.New(w.db, w.rules, w.taxes, w.sending,
			invoices.Options{Now: func() time.Time { return w.clock }, Runs: runs}, testsupport.Logger())
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		svc.RunReminders(ctx)
		select {
		case got := <-runs.got:
			t.Fatalf("recorded %q for a run that never was", got)
		default:
		}
		if n := len(w.reminders(t)); n != 0 {
			t.Fatalf("%d reminders from a run that never was", n)
		}
	})
}

// A run stopped while it sends the day's reminders stops there, and says it
// was stopped: what was not sent waits for the next run.
func TestARunStoppedPartWayStops(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	w.owing(t, c, "First", "2026-12-11", []string{"billing@kestrel.example"})
	w.owing(t, c, "Second", "2026-12-11", []string{"billing@kestrel.example"})
	before := w.snapshot(t)

	// The clock is asked first for what day it is, then for the first
	// reminder's entry, which is where the run is stopped.
	ctx, cancel := context.WithCancel(t.Context())
	asked := 0
	svc := invoices.New(w.db, w.rules, w.taxes, w.sending, invoices.Options{Now: func() time.Time {
		if asked++; asked == 2 {
			cancel()
		}
		return now
	}}, testsupport.Logger())
	n, err := svc.RemindDue(ctx)
	if n != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("RemindDue = %d, %v; want none reminded, and that it was stopped", n, err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the stopped run changed what was there:\nbefore %s\nafter  %s", before, after)
	}
}
