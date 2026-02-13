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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// plan is what the scheduling faults act on: a draft scheduled to be sent
// tomorrow at eight, one to Harbor Dental scheduled for the same time, whom
// the setup archives for a send that cannot be made, and a draft that is not
// scheduled.
type plan struct {
	w        *world
	waiting  *invoices.Draft
	archived *invoices.Draft
	plain    *invoices.Draft
}

// Each statement scheduling, cancelling, making a scheduled send and the rest
// send, failed in turn, is an error that says what was being done, and leaves
// everything as it was: a send is never kept without its entry, nor made
// without its draft numbered and its emails queued.
func TestEveryScheduleStatementThatFailsChangesNothing(t *testing.T) {
	type call func(t *testing.T, p *plan) error
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	schedule := func(t *testing.T, p *plan) error {
		_, err := p.w.svc.Schedule(t.Context(), sam, p.plain.Invoice.ID, later("2026-12-09T08:00", "billing@kestrel.example"))
		return err
	}
	unschedule := func(t *testing.T, p *plan) error {
		_, err := p.w.svc.Unschedule(t.Context(), sam, p.waiting.Invoice.ID)
		return err
	}
	change := func(t *testing.T, p *plan) error {
		_, err := p.w.svc.Change(t.Context(), sam, p.plain.Invoice.ID, redesign(&p.plain.Customer))
		return err
	}
	deleteDraft := func(t *testing.T, p *plan) error { return p.w.svc.Delete(t.Context(), sam, p.plain.Invoice.ID) }
	send := func(t *testing.T, p *plan) error {
		_, err := p.w.svc.Send(t.Context(), sam, p.plain.Invoice.ID, letter("billing@kestrel.example"))
		return err
	}
	get := func(t *testing.T, p *plan) error {
		_, err := p.w.svc.Get(t.Context(), p.waiting.Invoice.ID)
		return err
	}
	list := func(t *testing.T, p *plan) error {
		_, _, err := p.w.svc.List(t.Context(), invoices.ListOptions{Status: invoices.StatusDraft, Limit: 50})
		return err
	}
	comingUp := func(t *testing.T, p *plan) error {
		_, err := p.w.svc.ComingUp(t.Context(), 14*24*time.Hour)
		return err
	}
	// sendDue makes the sends due at eight tomorrow: the one that goes
	// first, then the one that cannot be made, unless the other was called
	// off first (callOff).
	sendDue := func(t *testing.T, p *plan) error {
		p.w.clock = tomorrow
		_, err := p.w.svc.SendDue(t.Context())
		return err
	}
	callOff := func(t *testing.T, p *plan) {
		if _, err := p.w.svc.Unschedule(t.Context(), sam, p.waiting.Invoice.ID); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name   string
		before func(t *testing.T, p *plan)
		fault  testsupport.Fault
		do     call
		says   string
	}{
		{"schedule: the draft", nil, q("invoices", 0), schedule, "find the draft"},
		{"schedule: its customer", nil, q("customers", 0), schedule, "find the draft's customer"},
		{"schedule: its lines", nil, q("invoice_lines", 0), schedule, "read the invoice's lines"},
		{"schedule: clearing a send", nil, op(testsupport.Delete, "scheduled_sends", 0), schedule,
			"clear the draft's scheduled send"},
		{"schedule: keeping the send", nil, op(testsupport.Create, "scheduled_sends", 0), schedule, "schedule the send"},
		{"schedule: the trail", nil, op(testsupport.Create, "activity", 0), schedule, "record invoices.scheduled"},
		{"schedule: reading its send back", nil, q("scheduled_sends", 0), schedule, "find the draft's scheduled send"},

		{"unschedule: the draft", nil, q("invoices", 0), unschedule, "find the draft"},
		{"unschedule: its send", nil, q("scheduled_sends", 0), unschedule, "find the draft's scheduled send"},
		{"unschedule: calling it off", nil, op(testsupport.Delete, "scheduled_sends", 0), unschedule, "call off the send"},
		{"unschedule: the trail", nil, op(testsupport.Create, "activity", 0), unschedule, "record invoices.unscheduled"},
		{"unschedule: reading it back", nil, q("scheduled_sends", 1), unschedule, "find the draft's scheduled send"},

		{"change: its send", nil, q("scheduled_sends", 0), change, "find the draft's scheduled send"},
		{"delete: its send", nil, q("scheduled_sends", 0), deleteDraft, "find the draft's scheduled send"},
		{"delete: clearing its send", nil, op(testsupport.Delete, "scheduled_sends", 0), deleteDraft,
			"clear the draft's scheduled send"},
		{"send: clearing its send", nil, op(testsupport.Delete, "scheduled_sends", 0), send,
			"clear the invoice's scheduled send"},
		{"get: its send", nil, q("scheduled_sends", 0), get, "find the draft's scheduled send"},
		{"list: the drafts' sends", nil, q("scheduled_sends", 0), list, "find the drafts' scheduled sends"},

		{"coming up: the sends", nil, q("scheduled_sends", 0), comingUp, "read the scheduled sends"},
		{"coming up: their drafts", nil, q("invoices", 0), comingUp, "find the scheduled drafts"},
		{"coming up: their customers", nil, q("customers", 0), comingUp, "find the invoices' customers"},

		{"send due: the draft", nil, q("invoices", 0), sendDue, "find the scheduled draft"},
		{"send due: the send", nil, q("scheduled_sends", 1), sendDue, "find the scheduled send"},
		{"cannot be made: the draft", callOff, q("invoices", 2), sendDue, "find the scheduled draft"},
		{"cannot be made: keeping why", callOff, op(testsupport.Update, "scheduled_sends", 0), sendDue,
			"keep why the send was not made"},
		{"cannot be made: the trail", callOff, op(testsupport.Create, "activity", 0), sendDue,
			"record invoices.not_sent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			c := w.fields(t)
			harbor := w.customer(t, "Harbor Dental", "Burlington", "VT")
			p := &plan{w: w, waiting: w.make(t, redesign(c)), archived: w.make(t, redesign(harbor)), plain: w.make(t, redesign(c))}
			w.schedule(t, p.waiting, "2026-12-09T08:00", "billing@kestrel.example")
			w.schedule(t, p.archived, "2026-12-09T08:00", "harbor-dental@example.com")
			w.archive(t, harbor)
			if tt.before != nil {
				tt.before(t, p)
			}
			before := w.snapshot(t)

			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t, p)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// A look stopped while it makes the sends that are due stops there, and says
// it was stopped: what was not made waits for the next.
func TestALookStoppedPartWayStops(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	w.schedule(t, w.make(t, redesign(c)), "2026-12-09T08:00", "billing@kestrel.example")
	w.schedule(t, w.make(t, redesign(c)), "2026-12-09T08:00", "billing@kestrel.example")
	before := w.snapshot(t)

	// The clock is asked first for what is due, then by the first send,
	// which is where the look is stopped.
	ctx, cancel := context.WithCancel(t.Context())
	asked := 0
	svc := invoices.New(w.db, w.rules, w.taxes, w.sending, invoices.Options{Now: func() time.Time {
		if asked++; asked == 2 {
			cancel()
		}
		return tomorrow
	}}, testsupport.Logger())
	made, err := svc.SendDue(ctx)
	if made != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("SendDue = %d, %v; want none made, and that it was stopped", made, err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the stopped look changed what was there:\nbefore %s\nafter  %s", before, after)
	}
}
