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
	"github.com/billcycle/billcycle/testsupport"
)

// tomorrow is eight tomorrow morning where the business is (New York), the
// time the tests schedule most sends for, in UTC.
var tomorrow = time.Date(2026, 12, 9, 13, 0, 0, 0, time.UTC)

// later is the send window as a test schedules a draft: the email letter
// writes, written for the number the window would have said, INV-2026-0001,
// to go at a day and time where the business is.
func later(at string, to ...string) invoices.ScheduleInput {
	in := letter(to...)
	in.Number = "INV-2026-0001"
	return invoices.ScheduleInput{SendInput: in, At: at}
}

// schedule schedules d to go at at, to the addresses given, failing the test
// if it cannot.
func (w *world) schedule(t *testing.T, d *invoices.Draft, at string, to ...string) *invoices.Draft {
	t.Helper()
	got, err := w.svc.Schedule(t.Context(), sam, d.Invoice.ID, later(at, to...))
	if err != nil {
		t.Fatalf("schedule the invoice: %v", err)
	}
	return got
}

// scheduled are the scheduled sends kept, the first first.
func (w *world) scheduled(t *testing.T) []models.ScheduledSend {
	t.Helper()
	var out []models.ScheduledSend
	if err := w.db.Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// sendDue makes the sends that are due as the clock stands, failing the test
// if any meets trouble, and returns how many it made.
func (w *world) sendDue(t *testing.T) int {
	t.Helper()
	made, err := w.svc.SendDue(t.Context())
	if err != nil {
		t.Fatalf("send what is due: %v", err)
	}
	return made
}

// archive archives c, as the customers service would.
func (w *world) archive(t *testing.T, c *models.Customer) {
	t.Helper()
	if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).Update("archived_at", w.clock).Error; err != nil {
		t.Fatal(err)
	}
}

// A draft scheduled to be sent keeps the email as the window had it, and
// when it goes, and takes no number, sends nothing and makes no link until
// then. Reading it, listing it and asking for its email all say it is
// scheduled, and the trail says when it goes and to whom.
func TestScheduleKeepsTheEmailToSendLater(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	d := w.make(t, redesign(c))
	to := []string{"billing@kestrel.example", "ap@kestrel.example"}

	got := w.schedule(t, d, "2026-12-09T08:00", to...)
	s := got.Schedule
	if s == nil || !s.SendAt.Equal(tomorrow) || !slices.Equal(s.SendTo, to) || s.Subject != "Your invoice for the redesign" ||
		s.Message != "Hi Nora,\n\nHere is the invoice for the redesign." || s.WrittenFor != "INV-2026-0001" ||
		s.ScheduledBy != "Sam Ortiz" || !s.Waiting() || s.Problem != "" {
		t.Fatalf("scheduled %+v", s)
	}
	if got.Invoice.Number != nil || !got.Invoice.IsDraft() || got.Invoice.SentAt != nil {
		t.Errorf("the draft once scheduled: %+v", got.Invoice)
	}
	if n := len(w.outbox(t)); n != 0 {
		t.Errorf("%d emails queued before the send", n)
	}
	if n := len(w.linksOf(t, d.Invoice.ID)); n != 0 {
		t.Errorf("%d links made before the send", n)
	}
	if next, err := w.counters.NextNumber(t.Context(), "invoice"); err != nil || next != "INV-2026-0001" {
		t.Errorf("the next number = %q, %v; want INV-2026-0001, given to nothing yet", next, err)
	}
	e := w.last(t)
	if e.Actor != "Sam Ortiz" || e.Action != invoices.ActionScheduled || *e.Customer != c.ID ||
		said(t, e.Details) != `{"at":"2026-12-09T08:00","currency":"USD","title":"Website redesign",`+
			`"to":["billing@kestrel.example","ap@kestrel.example"],"total":227412}` {
		t.Errorf("the entry: %s %s %s", e.Actor, e.Action, said(t, e.Details))
	}

	again, err := w.svc.Get(t.Context(), d.Invoice.ID)
	if err != nil || again.Schedule == nil || !again.Schedule.SendAt.Equal(tomorrow) {
		t.Fatalf("read again: %+v, %v", again, err)
	}
	listed, _, err := w.svc.List(t.Context(), invoices.ListOptions{Status: invoices.StatusDraft, Limit: 50})
	if err != nil || len(listed) != 1 || listed[0].Schedule == nil || !listed[0].Schedule.SendAt.Equal(tomorrow) {
		t.Fatalf("listed: %+v, %v", listed, err)
	}
	o, err := w.svc.Outgoing(t.Context(), d.Invoice.ID)
	if err != nil || !slices.Equal(o.To, to) || o.Subject != s.Subject || o.Message != s.Message || o.Number != "INV-2026-0001" {
		t.Errorf("the email it goes with = %+v, %v", o, err)
	}
	if got := w.svc.Local(tomorrow); got != "2026-12-09T08:00" {
		t.Errorf("Local = %q, want the time in New York", got)
	}
}

// A send is refused, and nothing kept, when what the window says will not
// do, or what the draft or its customer would make of it will not: an email
// without a part, a time that is not one, has passed, is more than a year
// ahead or comes after the invoice is due, a draft that is not one, a
// customer archived, and a draft with nothing on it.
func TestScheduleRefuses(t *testing.T) {
	sent := func(t *testing.T, w *world, d *invoices.Draft) uint64 {
		w.send(t, d, "billing@kestrel.example")
		return d.Invoice.ID
	}
	tests := []struct {
		name  string
		setup func(t *testing.T, w *world, d *invoices.Draft) uint64
		in    invoices.ScheduleInput
		code  apierr.Code
		field string
		says  string
	}{
		{"no address", nil, later("2026-12-09T08:00"), apierr.CodeValidation, "to", "Add who the invoice goes to."},
		{"no time", nil, later("", "billing@kestrel.example"), apierr.CodeValidation, "at",
			"Choose a day and a time to send it."},
		{"not a time", nil, later("tomorrow morning", "billing@kestrel.example"), apierr.CodeValidation, "at",
			"Choose a day and a time to send it."},
		{"now", nil, later("2026-12-08T10:00", "billing@kestrel.example"), apierr.CodeValidation, "at",
			"That time has passed: choose a later one."},
		{"more than a year ahead", nil, later("2027-12-10T08:00", "billing@kestrel.example"), apierr.CodeValidation, "at",
			"Choose a time within a year."},
		{"after it is due", nil, later("2026-12-24T08:00", "billing@kestrel.example"), apierr.CodeValidation, "at",
			"That is after the invoice is due, on Wednesday, December 23: choose an earlier day, or give it longer to pay."},
		{"no such draft", func(*testing.T, *world, *invoices.Draft) uint64 { return 9999 },
			later("2026-12-09T08:00", "billing@kestrel.example"), apierr.CodeNotFound, "", "There is no draft invoice 9999."},
		{"one sent already", sent, later("2026-12-09T08:00", "billing@kestrel.example"), apierr.CodeConflict, "",
			"This invoice was sent, and is kept as it was sent."},
		{"the customer archived", func(t *testing.T, w *world, d *invoices.Draft) uint64 {
			w.archive(t, &d.Customer)
			return d.Invoice.ID
		}, later("2026-12-09T08:00", "billing@kestrel.example"), apierr.CodeConflict, "",
			"Kestrel Law is archived: bring them back to send them an invoice."},
		{"nothing on it", func(t *testing.T, w *world, d *invoices.Draft) uint64 {
			in := redesign(&d.Customer)
			in.Lines = nil
			return w.make(t, in).Invoice.ID
		}, later("2026-12-09T08:00", "billing@kestrel.example"), apierr.CodeValidation, "lines",
			"Add a line to the invoice before sending it."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			d := w.make(t, redesign(w.fields(t)))
			id := d.Invoice.ID
			if tt.setup != nil {
				id = tt.setup(t, w, d)
			}
			before := w.snapshot(t)
			_, err := w.svc.Schedule(t.Context(), sam, id, tt.in)
			e, field := refusal(t, err)
			if e.Code != tt.code || field != tt.field || e.Message != tt.says {
				t.Fatalf("got %s %q %q, want %s %q %q", e.Code, field, e.Message, tt.code, tt.field, tt.says)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Scheduling a draft scheduled already replaces its send: it goes once, at
// the time chosen last, with the email the window had then. The day it is
// due is not too late.
func TestSchedulingAgainReplacesTheSend(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	d := w.make(t, redesign(w.fields(t)))
	w.schedule(t, d, "2026-12-09T08:00", "billing@kestrel.example")

	got := w.schedule(t, d, "2026-12-23T17:30", "ap@kestrel.example")
	if s := got.Schedule; s == nil || !s.SendAt.Equal(time.Date(2026, 12, 23, 22, 30, 0, 0, time.UTC)) ||
		!slices.Equal(s.SendTo, []string{"ap@kestrel.example"}) {
		t.Fatalf("scheduled again: %+v", s)
	}
	if all := w.scheduled(t); len(all) != 1 || !slices.Equal(all[0].SendTo, []string{"ap@kestrel.example"}) {
		t.Fatalf("kept %+v, want the one send, as scheduled last", all)
	}
	var actions []string
	for _, e := range w.entries(t) {
		if strings.HasPrefix(e.Action, "invoices.") {
			actions = append(actions, e.Action)
		}
	}
	if want := []string{invoices.ActionDraftMade, invoices.ActionScheduled, invoices.ActionScheduled}; !slices.Equal(actions, want) {
		t.Errorf("the trail = %q, want %q", actions, want)
	}
}

// A draft waiting to be sent is not changed or deleted: its email was written
// for it as it is. Once its send is cancelled, which the trail records with
// when it was to go, it is a draft like any other.
func TestAScheduledDraftIsKeptAsItIsUntilTheSendIsCancelled(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	d := w.make(t, redesign(c))
	w.schedule(t, d, "2026-12-09T08:00", "billing@kestrel.example")
	before := w.snapshot(t)

	changed := redesign(c)
	changed.Title = "Website redesign, phase one"
	const locked = "This invoice is scheduled to be sent: cancel the send to change it."
	if _, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, changed); !coded(err, apierr.CodeConflict) ||
		!strings.Contains(err.Error(), locked) {
		t.Errorf("changing it: %v", err)
	}
	if err := w.svc.Delete(t.Context(), sam, d.Invoice.ID); !coded(err, apierr.CodeConflict) ||
		!strings.Contains(err.Error(), locked) {
		t.Errorf("deleting it: %v", err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the refusals changed what was there:\nbefore %s\nafter  %s", before, after)
	}

	got, err := w.svc.Unschedule(t.Context(), sam, d.Invoice.ID)
	if err != nil || got.Schedule != nil || !got.Invoice.IsDraft() {
		t.Fatalf("Unschedule = %+v, %v", got, err)
	}
	if n := len(w.scheduled(t)); n != 0 {
		t.Errorf("%d sends kept once cancelled", n)
	}
	e := w.last(t)
	if e.Actor != "Sam Ortiz" || e.Action != invoices.ActionUnscheduled ||
		said(t, e.Details) != `{"at":"2026-12-09T08:00","currency":"USD","title":"Website redesign","total":227412}` {
		t.Errorf("the entry: %s %s %s", e.Actor, e.Action, said(t, e.Details))
	}
	if _, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, changed); err != nil {
		t.Errorf("changing it once cancelled: %v", err)
	}
	if err := w.svc.Delete(t.Context(), sam, d.Invoice.ID); err != nil {
		t.Errorf("deleting it once cancelled: %v", err)
	}
}

// Only a scheduled draft's send can be cancelled.
func TestUnscheduleRefuses(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, w *world, d *invoices.Draft) uint64
		code  apierr.Code
		says  string
	}{
		{"not scheduled", nil, apierr.CodeConflict, "This draft is not scheduled to be sent."},
		{"no such draft", func(*testing.T, *world, *invoices.Draft) uint64 { return 9999 }, apierr.CodeNotFound,
			"There is no draft invoice 9999."},
		{"one sent already", func(t *testing.T, w *world, d *invoices.Draft) uint64 {
			w.send(t, d, "billing@kestrel.example")
			return d.Invoice.ID
		}, apierr.CodeConflict, "This invoice was sent, and is kept as it was sent."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			d := w.make(t, redesign(w.fields(t)))
			id := d.Invoice.ID
			if tt.setup != nil {
				id = tt.setup(t, w, d)
			}
			before := w.snapshot(t)
			_, err := w.svc.Unschedule(t.Context(), sam, id)
			if e, _ := refusal(t, err); e.Code != tt.code || e.Message != tt.says {
				t.Fatalf("got %s %q, want %s %q", e.Code, e.Message, tt.code, tt.says)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Each send goes when it falls due, and not before: numbered then, sent as
// Send sends it, by BillCycle for whoever scheduled it, whom the invoice
// names as its sender, with the email as it was scheduled. Its send is gone
// once made.
func TestSendDueSendsEachAsItFallsDue(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	first, second := w.make(t, redesign(c)), w.make(t, redesign(c))
	w.schedule(t, first, "2026-12-09T08:00", "billing@kestrel.example", "kestrel-law@example.com")
	w.schedule(t, second, "2026-12-09T09:00", "billing@kestrel.example")

	if made := w.sendDue(t); made != 0 {
		t.Fatalf("made %d before any was due", made)
	}

	w.clock = tomorrow
	if made := w.sendDue(t); made != 1 {
		t.Fatalf("made %d at eight, want the first", made)
	}
	sent, err := w.svc.Sent(t.Context(), "INV-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if inv := sent.Invoice; inv.ID != first.Invoice.ID || inv.SentBy != "Sam Ortiz" || !inv.SentAt.Equal(tomorrow) ||
		!slices.Equal(inv.SendTo, []string{"billing@kestrel.example", "kestrel-law@example.com"}) {
		t.Errorf("sent %+v", inv)
	}
	box := w.outbox(t)
	if len(box) != 2 {
		t.Fatalf("%d emails queued, want one to each address", len(box))
	}
	for _, m := range box {
		if m.Params["subject"] != "Your invoice for the redesign" ||
			m.Params["message"] != "Hi Nora,\n\nHere is the invoice for the redesign." || m.Params["number"] != "INV-2026-0001" {
			t.Errorf("email to %s says %v", m.ToAddress, m.Params)
		}
	}
	if n := len(w.linksOf(t, first.Invoice.ID)); n != 3 {
		t.Errorf("%d links, want one for each address and staff's", n)
	}
	e := w.last(t)
	if e.Actor != "BillCycle" || e.Action != invoices.ActionSent ||
		said(t, e.Details) != `{"currency":"USD","number":"INV-2026-0001","scheduled_by":"Sam Ortiz","title":"Website redesign",`+
			`"to":["billing@kestrel.example","kestrel-law@example.com"],"total":227412}` {
		t.Errorf("the entry: %s %s %s", e.Actor, e.Action, said(t, e.Details))
	}
	if left := w.scheduled(t); len(left) != 1 || left[0].InvoiceID != second.Invoice.ID {
		t.Fatalf("kept %+v, want the second alone", left)
	}

	w.clock = tomorrow.Add(time.Hour)
	if made := w.sendDue(t); made != 1 {
		t.Fatalf("made %d at nine, want the second", made)
	}
	if _, err := w.svc.Sent(t.Context(), "INV-2026-0002"); err != nil {
		t.Errorf("the second: %v", err)
	}
	if n := len(w.scheduled(t)); n != 0 || w.sendDue(t) != 0 {
		t.Errorf("%d sends kept once both were made", n)
	}
}

// An email scheduled when its draft would have taken one number, which
// another invoice took while it waited, names the number it is given, where
// it named the other whole: in a longer number or word it is left as it was.
// Asked for before it goes, it says the number it would be given then.
func TestAScheduledEmailNamesTheNumberItIsGiven(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	waiting, other := w.make(t, redesign(c)), w.make(t, redesign(c))
	in := later("2026-12-09T08:00", "billing@kestrel.example")
	in.Subject = "Invoice INV-2026-0001 from Fjord Works"
	in.Message = "Hi Nora,\n\nHere is invoice INV-2026-0001. It is not INV-2026-00011, nor XINV-2026-0001."
	if _, err := w.svc.Schedule(t.Context(), sam, waiting.Invoice.ID, in); err != nil {
		t.Fatal(err)
	}
	w.send(t, other, "billing@kestrel.example")

	const subject = "Invoice INV-2026-0002 from Fjord Works"
	const message = "Hi Nora,\n\nHere is invoice INV-2026-0002. It is not INV-2026-00011, nor XINV-2026-0001."
	o, err := w.svc.Outgoing(t.Context(), waiting.Invoice.ID)
	if err != nil || o.Subject != subject || o.Message != message || o.Number != "INV-2026-0002" {
		t.Errorf("asked for before it goes: %+v, %v", o, err)
	}

	w.clock = tomorrow
	if made := w.sendDue(t); made != 1 {
		t.Fatalf("made %d", made)
	}
	box := w.outbox(t)
	if m := box[len(box)-1]; m.Params["number"] != "INV-2026-0002" || m.Params["subject"] != subject || m.Params["message"] != message {
		t.Errorf("the email says %v", m.Params)
	}
}

// A send that cannot be made when it falls due, because its customer was
// archived while it waited, is kept with why, which the trail records, by
// BillCycle; nothing is numbered or sent, and it is not tried again. The
// draft can be changed then, and its send made now or let go.
func TestASendThatCannotBeMadeIsKeptWithWhy(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	d := w.make(t, redesign(c))
	w.schedule(t, d, "2026-12-09T08:00", "billing@kestrel.example")
	w.archive(t, c)

	w.clock = tomorrow
	if made := w.sendDue(t); made != 1 {
		t.Fatalf("made %d, want the one found it could not be", made)
	}
	const why = "Kestrel Law is archived: bring them back to send them an invoice."
	kept := w.scheduled(t)
	if len(kept) != 1 || kept[0].Waiting() || !kept[0].FailedAt.Equal(tomorrow) || kept[0].Problem != why {
		t.Fatalf("kept %+v", kept)
	}
	if n := len(w.outbox(t)); n != 0 {
		t.Errorf("%d emails queued", n)
	}
	if next, err := w.counters.NextNumber(t.Context(), "invoice"); err != nil || next != "INV-2026-0001" {
		t.Errorf("the next number = %q, %v; want INV-2026-0001, given to nothing", next, err)
	}
	e := w.last(t)
	if e.Actor != "BillCycle" || e.Action != invoices.ActionNotSent ||
		said(t, e.Details) != `{"at":"2026-12-09T08:00","currency":"USD","problem":"`+why+`","title":"Website redesign","total":227412}` {
		t.Errorf("the entry: %s %s %s", e.Actor, e.Action, said(t, e.Details))
	}
	entries := len(w.entries(t))
	w.clock = tomorrow.Add(time.Hour)
	if made := w.sendDue(t); made != 0 || len(w.entries(t)) != entries {
		t.Errorf("made %d at the next look, want none tried again", made)
	}
	if up, err := w.svc.ComingUp(t.Context(), 14*24*time.Hour); err != nil || len(up) != 0 {
		t.Errorf("coming up: %+v, %v; want nothing", up, err)
	}

	got, err := w.svc.Get(t.Context(), d.Invoice.ID)
	if err != nil || got.Schedule == nil || got.Schedule.Problem != why {
		t.Fatalf("read: %+v, %v", got, err)
	}
	if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).Update("archived_at", nil).Error; err != nil {
		t.Fatal(err)
	}
	changed := redesign(c)
	changed.Title = "Website redesign, phase one"
	if _, err := w.svc.Change(t.Context(), sam, d.Invoice.ID, changed); err != nil {
		t.Fatalf("changing it: %v", err)
	}
	w.send(t, d, "billing@kestrel.example")
	if n := len(w.scheduled(t)); n != 0 {
		t.Errorf("%d sends kept once it was sent", n)
	}
}

// A send that everybody it went to has been taken off is not made, as it
// would tell nobody: its draft says to add who it goes to.
func TestASendWithNobodyLeftIsNotMade(t *testing.T) {
	w := newWorld(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	d := w.make(t, redesign(w.fields(t)))
	w.schedule(t, d, "2026-12-09T08:00", "billing@kestrel.example")
	send := w.scheduled(t)[0]
	send.SendTo = []string{}
	if err := w.db.Model(&send).Select("send_to").Updates(&send).Error; err != nil {
		t.Fatal(err)
	}
	w.clock = tomorrow
	made := w.sendDue(t)
	kept := w.scheduled(t)
	if made != 1 || len(kept) != 1 || kept[0].Problem != "Add who the invoice goes to." || len(w.outbox(t)) != 0 {
		t.Fatalf("made %d, keeping %+v", made, kept)
	}
	if inv := w.invoice(t, d.Invoice.ID); inv.Status != models.InvoiceDraft || inv.Number != nil {
		t.Errorf("the invoice is %s, numbered %v, want a draft", inv.Status, inv.Number)
	}
}

// A send that could not be made is let go with no entry on the trail: what
// is let go is what the draft said of it. A draft deleted takes it with it.
func TestASendThatCouldNotBeMadeIsLetGo(t *testing.T) {
	for _, how := range []string{"let go", "deleted"} {
		t.Run(how, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			c := w.fields(t)
			d := w.make(t, redesign(c))
			w.schedule(t, d, "2026-12-09T08:00", "billing@kestrel.example")
			w.archive(t, c)
			w.clock = tomorrow
			w.sendDue(t)
			entries := len(w.entries(t))

			if how == "let go" {
				got, err := w.svc.Unschedule(t.Context(), sam, d.Invoice.ID)
				if err != nil || got.Schedule != nil {
					t.Fatalf("Unschedule = %+v, %v", got, err)
				}
				if n := len(w.entries(t)); n != entries {
					t.Errorf("%d entries, want %d", n, entries)
				}
			} else if err := w.svc.Delete(t.Context(), sam, d.Invoice.ID); err != nil {
				t.Fatalf("Delete = %v", err)
			}
			if n := len(w.scheduled(t)); n != 0 {
				t.Errorf("%d sends kept", n)
			}
		})
	}
}

// Coming up is what is waiting to go within the time asked about, the
// soonest first, with its draft and customer: not what goes after, nor what
// could not be made.
func TestComingUp(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	harbor := w.customer(t, "Harbor Dental", "Burlington", "VT")
	soon, far, failed := w.make(t, redesign(c)), w.make(t, redesign(c)), w.make(t, redesign(harbor))
	w.schedule(t, far, "2026-12-23T08:00", "billing@kestrel.example")
	w.schedule(t, soon, "2026-12-09T08:00", "billing@kestrel.example", "kestrel-law@example.com")
	w.schedule(t, failed, "2026-12-08T11:00", "harbor-dental@example.com")
	w.archive(t, harbor)
	w.clock = now.Add(time.Hour)
	w.sendDue(t)

	up, err := w.svc.ComingUp(t.Context(), 14*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(up) != 1 || up[0].Invoice.ID != soon.Invoice.ID || up[0].Customer.Slug != "kestrel-law" ||
		!up[0].Send.SendAt.Equal(tomorrow) || len(up[0].Send.SendTo) != 2 || up[0].Invoice.Total != 227412 {
		t.Fatalf("coming up: %+v", up)
	}
	if up, err := w.svc.ComingUp(t.Context(), 16*24*time.Hour); err != nil || len(up) != 2 || up[1].Invoice.ID != far.Invoice.ID {
		t.Fatalf("coming up in 16 days: %+v, %v", up, err)
	}

	empty := newWorld(t)
	if up, err := empty.svc.ComingUp(t.Context(), 14*24*time.Hour); err != nil || up == nil || len(up) != 0 {
		t.Fatalf("nothing scheduled: %#v, %v", up, err)
	}
}

// A send that meets trouble of the server's own is left to try again, and
// the others due still go; the look says what the trouble was.
func TestSendDueGoesOnPastTrouble(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	// Kestrel Law's rates are looked for, and Harbor Dental's are not:
	// with no state, they pay none.
	stuck := w.make(t, redesign(w.fields(t)))
	goes := w.make(t, redesign(w.customer(t, "Harbor Dental", "", "")))
	w.schedule(t, stuck, "2026-12-09T08:00", "billing@kestrel.example")
	w.schedule(t, goes, "2026-12-09T08:30", "harbor-dental@example.com")
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "tax_regions"})

	w.clock = tomorrow.Add(time.Hour)
	made, err := w.svc.SendDue(t.Context())
	if made != 1 || !errors.Is(err, testsupport.ErrInjected) {
		t.Fatalf("SendDue = %d, %v; want the one made, and the other's trouble", made, err)
	}
	kept := w.scheduled(t)
	if len(kept) != 1 || kept[0].InvoiceID != stuck.Invoice.ID || !kept[0].Waiting() {
		t.Fatalf("kept %+v, want the one in trouble, still waiting", kept)
	}
}

// fakeRuns passes on what each look recorded, and says no worker has run
// before.
type fakeRuns struct{ got chan string }

func (f fakeRuns) Done(_ context.Context, name string) { f.got <- "done " + name }
func (f fakeRuns) Went(_ context.Context, name, day string, n int) {
	f.got <- fmt.Sprintf("went %s %s: %d", name, day, n)
}
func (f fakeRuns) Failed(_ context.Context, name string, problem error) {
	f.got <- "failed " + name + ": " + problem.Error()
}
func (fakeRuns) Last(context.Context, string) (models.JobRun, bool, error) {
	return models.JobRun{}, false, nil
}

// Each look for sends that are due is recorded for Settings › Server: done
// when it met no trouble, whether or not any send was due, which ends any
// trouble a look before it met; and failed, with why, when it met some. The
// worker stops when it is told to, whether looking or waiting.
func TestEachLookIsRecorded(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, w *world)
		want  string
	}{
		{"nothing due", nil, "done " + jobs.Sending},
		{"one due", func(t *testing.T, w *world) {
			w.schedule(t, w.make(t, redesign(w.fields(t))), "2026-12-08T10:01", "billing@kestrel.example")
			w.clock = now.Add(time.Minute)
		}, "done " + jobs.Sending},
		{"trouble", func(t *testing.T, w *world) {
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "scheduled_sends"})
		}, "failed " + jobs.Sending + ": read the scheduled sends: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			if tt.setup != nil {
				tt.setup(t, w)
			}
			runs := fakeRuns{got: make(chan string, 1)}
			svc := invoices.New(w.db, w.rules, w.taxes, w.sending,
				invoices.Options{Now: func() time.Time { return w.clock }, Runs: runs}, testsupport.Logger())
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() {
				svc.RunScheduled(ctx)
				close(done)
			}()
			var got string
			select {
			case got = <-runs.got:
			case <-time.After(5 * time.Second):
				t.Fatal("no look was recorded")
			}
			cancel()
			<-done
			if !strings.HasPrefix(got, tt.want) {
				t.Fatalf("recorded %q, want %q…", got, tt.want)
			}
		})
	}

	t.Run("stopped before it looks", func(t *testing.T) {
		w := newWorld(t)
		runs := fakeRuns{got: make(chan string, 1)}
		svc := invoices.New(w.db, w.rules, w.taxes, w.sending, invoices.Options{Runs: runs}, testsupport.Logger())
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		svc.RunScheduled(ctx)
		select {
		case got := <-runs.got:
			t.Fatalf("recorded %q for a look that never was", got)
		default:
		}
	})
}
