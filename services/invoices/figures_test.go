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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// What is owed is every invoice sent and not void, the earliest due first,
// with what it is for, the day it is dated and whose it is; a draft and a
// void invoice owe nothing.
func TestOwing(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	if got, err := w.svc.Owing(t.Context()); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Owing of nothing = %v, %v; want none", got, err)
	}
	soon := w.owing(t, c, "Due in five days", "2026-12-13", to).Invoice
	late := w.owing(t, c, "A week late", "2026-12-01", to).Invoice
	w.make(t, redesign(c))
	voided := w.owing(t, c, "Voided", "2026-12-20", to).Invoice
	if _, err := w.svc.Void(t.Context(), sam, *voided.Number, "Sent twice.", *voided.Number); err != nil {
		t.Fatal(err)
	}

	got, err := w.svc.Owing(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []invoices.Owing{
		{
			ID: late.ID, Number: *late.Number, Title: "A week late", Currency: "USD", Total: 120000,
			IssuedOn: "2026-11-01", DueOn: "2026-12-01", Customer: "Kestrel Law", Slug: c.Slug,
		},
		{
			ID: soon.ID, Number: *soon.Number, Title: "Due in five days", Currency: "USD", Total: 120000,
			IssuedOn: "2026-11-01", DueOn: "2026-12-13", Customer: "Kestrel Law", Slug: c.Slug,
		},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Owing =\n%+v\nwant\n%+v", got, want)
	}
}

// What was billed in a period is what went out dated in it, both its days
// included, and not voided since, with whose it is: a draft is not billed
// yet, and a void invoice is billed again by the one made in its place.
func TestBilled(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	dated := func(day string) func(*invoices.Input) {
		return func(in *invoices.Input) { in.IssuedOn = day }
	}
	w.owing(t, c, "Last year's", "2026-01-10", to, dated("2025-12-31"))
	w.owing(t, c, "New year's day", "2026-01-15", to, dated("2026-01-01"))
	w.owing(t, c, "March", "2026-04-01", to, dated("2026-03-15"))
	voided := w.owing(t, c, "Voided", "2026-04-02", to, dated("2026-03-16")).Invoice
	if _, err := w.svc.Void(t.Context(), sam, *voided.Number, "Sent twice.", *voided.Number); err != nil {
		t.Fatal(err)
	}
	draft := redesign(c)
	draft.IssuedOn = "2026-03-17"
	w.make(t, draft)
	w.owing(t, c, "New year's eve", "2027-01-15", to, dated("2026-12-31"))

	got, err := w.svc.Billed(t.Context(), "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	billed := func(day string) invoices.Billed {
		return invoices.Billed{IssuedOn: day, Currency: "USD", Total: 120000, Customer: "Kestrel Law", Slug: c.Slug}
	}
	want := []invoices.Billed{billed("2026-01-01"), billed("2026-03-15"), billed("2026-12-31")}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Billed = %+v, want %+v", got, want)
	}
	if got, err := w.svc.Billed(t.Context(), "2027-01-01", "2027-12-31"); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Billed of a year to come = %v, %v; want none", got, err)
	}
}

// Something has been billed once an invoice has gone out, and stays billed
// when that invoice is voided; a draft is not.
func TestAnySent(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	sent := func(when string, want bool) {
		t.Helper()
		if got, err := w.svc.AnySent(t.Context()); err != nil || got != want {
			t.Fatalf("AnySent %s = %v, %v; want %v", when, got, err, want)
		}
	}
	sent("at first", false)
	w.make(t, redesign(c))
	sent("with a draft", false)
	one := w.owing(t, c, "The first", "2026-12-13", []string{"billing@kestrel.example"}).Invoice
	sent("once one went out", true)
	if _, err := w.svc.Void(t.Context(), sam, *one.Number, "Sent twice.", *one.Number); err != nil {
		t.Fatal(err)
	}
	sent("once it was voided", true)
}

// The reminders an invoice has had are the entries Activity keeps of them,
// sent by hand or on their own; one never reminded is not counted at all.
func TestRemindersSent(t *testing.T) {
	w := reminding(t)
	c := w.fields(t)
	to := []string{"billing@kestrel.example"}
	late := w.owing(t, c, "A week late", "2026-12-01", to).Invoice
	quiet := w.owing(t, c, "Due in five days", "2026-12-13", to).Invoice
	for range 2 {
		if _, err := w.svc.Remind(t.Context(), sam, *late.Number); err != nil {
			t.Fatal(err)
		}
	}

	got, err := w.svc.RemindersSent(t.Context(), []uint64{late.ID, quiet.ID})
	if err != nil || len(got) != 1 || got[late.ID] != 2 {
		t.Fatalf("RemindersSent = %v, %v; want the late one's two alone", got, err)
	}
	if got, err := w.svc.RemindersSent(t.Context(), nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("RemindersSent of none = %v, %v", got, err)
	}
}

// A send that could not be made is listed with whose draft it is and why,
// until it is dealt with; one still waiting is not.
func TestNotSent(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	failed := w.make(t, redesign(c))
	w.schedule(t, failed, "2026-12-09T08:00", "billing@kestrel.example")
	waiting := w.make(t, redesign(w.customer(t, "Harbor & Pine Dental", "Burlington", "VT")))
	w.schedule(t, waiting, "2026-12-11T08:00", "billing@kestrel.example")
	w.archive(t, c)
	w.clock = tomorrow
	w.sendDue(t)

	got, err := w.svc.NotSent(t.Context())
	if err != nil || len(got) != 1 {
		t.Fatalf("NotSent = %+v, %v; want the archived customer's alone", got, err)
	}
	n := got[0]
	if n.InvoiceID != failed.Invoice.ID || n.Customer != "Kestrel Law" || n.Slug != c.Slug ||
		n.Problem != "Kestrel Law is archived: bring them back to send them an invoice." || !n.FailedAt.Equal(tomorrow) {
		t.Fatalf("NotSent = %+v", n)
	}
}

// Each read that fails says what it was reading.
func TestFiguresThatCannotBeRead(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		read  func(*testing.T, *world) error
		want  string
	}{
		{"what is owed", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, func(t *testing.T, w *world) error {
			_, err := w.svc.Owing(t.Context())
			return err
		}, "find the invoices owed"},
		{"what was billed", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, func(t *testing.T, w *world) error {
			_, err := w.svc.Billed(t.Context(), "2026-01-01", "2026-12-31")
			return err
		}, "find the invoices billed"},
		{"whether one was sent", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, func(t *testing.T, w *world) error {
			_, err := w.svc.AnySent(t.Context())
			return err
		}, "find whether an invoice was sent"},
		{"the reminders", testsupport.Fault{Op: testsupport.Row, Table: "activity"}, func(t *testing.T, w *world) error {
			_, err := w.svc.RemindersSent(t.Context(), []uint64{1})
			return err
		}, "count the invoices' reminders"},
		{"the sends not made", testsupport.Fault{Op: testsupport.Row, Table: "scheduled_sends"}, func(t *testing.T, w *world) error {
			_, err := w.svc.NotSent(t.Context())
			return err
		}, "find the sends not made"},
		{"the late fees added", testsupport.Fault{Op: testsupport.Row, Table: "late_fees"}, func(t *testing.T, w *world) error {
			_, err := w.svc.FeesAdded(t.Context(), "2026-11-25")
			return err
		}, "find the late fees added"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			testsupport.Fail(t, w.db, tt.fault)
			if err := tt.read(t, w); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
