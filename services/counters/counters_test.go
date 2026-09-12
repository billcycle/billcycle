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

package counters_test

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/testsupport"
)

// Invoices and payments are the kinds of document numbered, in that order,
// and the list is the caller's to keep.
func TestKinds(t *testing.T) {
	got := counters.Kinds()
	if !slices.Equal(got, []string{models.CounterInvoice, models.CounterQuote, models.CounterCreditNote,
		models.CounterPayment}) {
		t.Fatalf("Kinds = %v", got)
	}
	got[0] = "estimate"
	if counters.Kinds()[0] != models.CounterInvoice {
		t.Error("changing the list changed the kinds")
	}
}

// A number is written as its form says: the year, and the place in the
// count with zeros in front to the fewest digits, more when the place has
// more.
func TestFormat(t *testing.T) {
	tests := []struct {
		form   string
		digits int
		year   int
		seq    int64
		want   string
	}{
		{"INV-{year}-{number}", 4, 2026, 436, "INV-2026-0436"},
		{"INV-{year}-{number}", 4, 2026, 12345, "INV-2026-12345"},
		{"{year}-{number}", 5, 2026, 436, "2026-00436"},
		{"{number}-{year}", 3, 2027, 1, "001-2027"},
		{"INV-{number}", 6, 2026, 42, "INV-000042"},
		{"INV-{year}-{number}", 1, 2026, 80, "INV-2026-80"},
	}
	for _, tt := range tests {
		if got := counters.Format(tt.form, tt.digits, tt.year, tt.seq); got != tt.want {
			t.Errorf("Format(%q, %d, %d, %d) = %q, want %q", tt.form, tt.digits, tt.year, tt.seq, got, tt.want)
		}
	}
}

// With no clock given, the year is read from the server's.
func TestTheClockIsTheServersWhenNoneIsGiven(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	svc := counters.New(gdb, business(), counters.Options{}, testsupport.Logger())
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// Read on each side, for a test run as the year turns.
	before := time.Now().In(zone).Year()
	cs, err := svc.Counts(t.Context())
	after := time.Now().In(zone).Year()
	if err != nil || len(cs) != len(counters.Kinds()) || (cs[0].Year != before && cs[0].Year != after) {
		t.Errorf("counts = %+v, %v, want this year's", cs, err)
	}
}

// A business that has numbered nothing will give its first invoice the
// number 1 of this year, and reading the count says so without writing
// anything.
func TestAFirstCountStartsAt1(t *testing.T) {
	w := newWorld(t)
	if got, want := w.count(t), (counters.Count{Kind: models.CounterInvoice, Year: 2026, Next: 1}); got != want {
		t.Errorf("count = %+v, want %+v", got, want)
	}
	if rows := w.rows(t); len(rows) != 0 {
		t.Errorf("reading the count wrote %+v", rows)
	}
}

// Each document issued takes the next number, written in the form as it is
// at the time, and the count says how many it has given this year.
func TestEachIssueTakesTheNextNumber(t *testing.T) {
	w := newWorld(t)
	for _, want := range []string{"INV-2026-0001", "INV-2026-0002", "INV-2026-0003"} {
		if got := w.issue(t).Text; got != want {
			t.Fatalf("issued %s, want %s", got, want)
		}
	}
	w.rules.v.Invoicing.InvoiceFormat, w.rules.v.Invoicing.InvoiceDigits = "{year}-{number}", 5
	w.clock = now.Add(time.Hour)
	if got, want := w.issue(t), (counters.Number{Seq: 4, Year: 2026, Text: "2026-00004"}); got != want {
		t.Errorf("issued %+v in the new form, want %+v", got, want)
	}
	if got, want := w.count(t), (counters.Count{Kind: models.CounterInvoice, Year: 2026, Next: 5, Issued: 4}); got != want {
		t.Errorf("count = %+v, want %+v", got, want)
	}
	if rows := w.rows(t); len(rows) != 1 || !rows[0].UpdatedAt.Equal(w.clock) {
		t.Errorf("rows = %+v, want the one, moved at %s", rows, w.clock)
	}
}

// The next number is the one the next document takes, in the form as it is
// now, and reading it writes nothing; a kind there is not has none.
func TestNextNumber(t *testing.T) {
	w := newWorld(t)
	next := func() string {
		t.Helper()
		got, err := w.svc.NextNumber(t.Context(), models.CounterInvoice)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := next(); got != "INV-2026-0001" {
		t.Errorf("first next number %s, want INV-2026-0001", got)
	}
	if rows := w.rows(t); len(rows) != 0 {
		t.Errorf("reading the next number wrote %+v", rows)
	}
	w.issue(t)
	w.rules.v.Invoicing.InvoiceFormat = "{number}"
	if got := next(); got != "0002" {
		t.Errorf("next number %s, want 0002 in the new form", got)
	}
	if _, err := w.svc.NextNumber(t.Context(), "receipt"); err == nil {
		t.Error("a count there is not gave a number")
	}
}

// A document whose issue fails gives its number back with everything else
// its transaction did, and the next document takes it.
func TestAnIssueThatFailsGivesItsNumberBack(t *testing.T) {
	w := newWorld(t)
	w.issue(t)
	queued := errors.New("the email could not be queued")
	err := db.WithTx(t.Context(), w.db, 0, func(tx *gorm.DB) error {
		if n, err := w.svc.Issue(t.Context(), tx, models.CounterInvoice); err != nil || n.Text != "INV-2026-0002" {
			t.Errorf("issued %+v, %v", n, err)
		}
		return queued
	})
	if !errors.Is(err, queued) {
		t.Fatalf("err = %v", err)
	}
	if got := w.issue(t).Text; got != "INV-2026-0002" {
		t.Errorf("after the failure, issued %s, want INV-2026-0002", got)
	}
	if c := w.count(t); c.Next != 3 || c.Issued != 2 {
		t.Errorf("count = %+v, want two given", c)
	}
}

// Documents issued at the same moment, each in a transaction of its own,
// take one number each, none given twice and none missed: the first of them
// as well, which makes the count's row while the others look for it.
func TestDocumentsIssuedAtOnceTakeOneNumberEach(t *testing.T) {
	w := newWorld(t)
	const n = 8
	got := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			var num counters.Number
			num, errs[i] = w.tryIssue(t)
			got[i] = num.Text
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("issue %d: %v", i, err)
		}
	}
	slices.Sort(got)
	for i, text := range got {
		if want := fmt.Sprintf("INV-2026-%04d", i+1); text != want {
			t.Fatalf("numbers given = %v, want INV-2026-0001 to INV-2026-%04d once each", got, n)
		}
	}
	if c := w.count(t); c.Next != n+1 || c.Issued != n {
		t.Errorf("count = %+v, want %d given", c, n)
	}
}

// On January 1, in the business's time, a business that starts its counts
// again each year starts at 1, and one that does not counts on; either way
// the year starts with no numbers given or skipped, and raised by nobody.
func TestANewYear(t *testing.T) {
	tests := []struct {
		name    string
		restart bool
		form    string
		next    int64
		// want are the last number of 2026, then the first two of 2027.
		want []string
	}{
		{"starting again", true, "INV-{year}-{number}", 1, []string{"INV-2026-0501", "INV-2027-0001", "INV-2027-0002"}},
		{"counting on", false, "INV-{number}", 502, []string{"INV-0501", "INV-0502", "INV-0503"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.Invoicing.RestartEachYear, w.rules.v.Invoicing.InvoiceFormat = tt.restart, tt.form
			if _, err := w.svc.Raise(t.Context(), sam, models.CounterInvoice, 501); err != nil {
				t.Fatal(err)
			}
			// A minute to midnight in New York, which is 4:59 on New Year's
			// morning in UTC, is still 2026.
			w.clock = time.Date(2027, 1, 1, 4, 59, 0, 0, time.UTC)
			got := []string{w.issue(t).Text}
			w.clock = w.clock.Add(time.Minute)
			if c, want := w.count(t), (counters.Count{Kind: models.CounterInvoice, Year: 2027, Next: tt.next}); c != want {
				t.Errorf("at midnight, count = %+v, want %+v", c, want)
			}
			got = append(got, w.issue(t).Text, w.issue(t).Text)
			if !slices.Equal(got, tt.want) {
				t.Errorf("numbers given = %v, want %v", got, tt.want)
			}
			if c := w.count(t); c.Year != 2027 || c.Issued != 2 || c.Skipped != 0 || c.RaisedAt != nil || c.RaisedBy != "" {
				t.Errorf("count = %+v, want 2027's alone", c)
			}
		})
	}
}

// The year is the business's: at three on New Year's morning in UTC, it is
// still 2026 in New York and already 2027 in Tokyo, and a zone this server
// does not know, or none, is read as UTC.
func TestTheYearIsTheBusinesss(t *testing.T) {
	tests := []struct {
		name, zone string
		year       int
	}{
		{"New York", "America/New_York", 2026},
		{"Tokyo", "Asia/Tokyo", 2027},
		{"a zone not known", "Mars/Olympus_Mons", 2027},
		{"no zone", "", 2027},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.General.TimeZone = tt.zone
			w.clock = time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC)
			if c := w.count(t); c.Year != tt.year {
				t.Errorf("count's year = %d, want %d", c.Year, tt.year)
			}
			if got, want := w.issue(t).Text, fmt.Sprintf("INV-%d-0001", tt.year); got != want {
				t.Errorf("issued %s, want %s", got, want)
			}
		})
	}
}

// A count that has given numbers in a year that has not begun in the
// business's time, as when the business moves its time zone back across a
// new year, keeps that year and goes on from where it stands: a year's
// numbers are never given twice.
func TestACountAheadOfTheYearKeepsItsYear(t *testing.T) {
	w := newWorld(t)
	w.clock = time.Date(2027, 1, 1, 6, 0, 0, 0, time.UTC) // one in the morning in New York
	w.issue(t)
	w.rules.v.General.TimeZone = "America/Los_Angeles" // ten at night on December 31
	if c, want := w.count(t), (counters.Count{Kind: models.CounterInvoice, Year: 2027, Next: 2, Issued: 1}); c != want {
		t.Errorf("count = %+v, want %+v", c, want)
	}
	if got := w.issue(t).Text; got != "INV-2027-0002" {
		t.Errorf("issued %s, want INV-2027-0002", got)
	}
}

// Raising the count moves the next number up and skips those between,
// which the trail records as skipped on purpose in the numbers of the day.
// The count says who raised it and when, and the next document takes the
// number raised to.
func TestRaisingTheNextNumber(t *testing.T) {
	w := newWorld(t)
	for range 3 {
		w.issue(t)
	}
	w.clock = now.Add(time.Hour)
	c, err := w.svc.Raise(t.Context(), sam, models.CounterInvoice, 500)
	if err != nil {
		t.Fatal(err)
	}
	if c.Next != 500 || c.Issued != 3 || c.Skipped != 496 || c.RaisedAt == nil || !c.RaisedAt.Equal(w.clock) || c.RaisedBy != "Sam Ortiz" {
		t.Errorf("raised = %+v, want 500, 496 skipped, by Sam Ortiz at %s", c, w.clock)
	}
	if read := w.count(t); read.Next != c.Next || read.Skipped != c.Skipped || read.RaisedAt == nil ||
		!read.RaisedAt.Equal(w.clock) || read.RaisedBy != c.RaisedBy {
		t.Errorf("read back = %+v, want %+v", read, c)
	}
	entries := w.entries(t)
	if len(entries) != 1 {
		t.Fatalf("entries = %+v, want the raise's", entries)
	}
	e := entries[0]
	const details = `{"first_skipped":"INV-2026-0004","from":4,"kind":"invoice","last_skipped":"INV-2026-0499",` +
		`"number":"INV-2026-0500","to":500,"year":2026}`
	if e.Action != counters.ActionRaised || e.ActorName != "Sam Ortiz" || e.Details != details || !e.OccurredAt.Equal(w.clock) {
		t.Errorf("entry = %+v, want the raise with %s", e, details)
	}
	if got := w.issue(t).Text; got != "INV-2026-0500" {
		t.Errorf("after the raise, issued %s", got)
	}

	// A count can be raised before it has given anything, and as far as
	// nine digits, which a number then has in full.
	w = newWorld(t)
	if c, err := w.svc.Raise(t.Context(), sam, models.CounterInvoice, counters.MaxNext); err != nil || c.Skipped != counters.MaxNext-1 {
		t.Fatalf("raised to nine digits = %+v, %v", c, err)
	}
	if got := w.issue(t).Text; got != "INV-2026-999999999" {
		t.Errorf("issued %s", got)
	}
}

// A raise is refused when it would lower the count or leave it where it
// stands, saying under the field where that is, and beyond nine digits; a
// count of a kind that is not numbered is not found. A refusal writes
// nothing.
func TestARaiseThatIsRefused(t *testing.T) {
	const stays = "The next invoice is already INV-2026-0003: a number can go up, never down."
	tests := []struct {
		name, kind string
		next       int64
		code       apierr.Code
		says       string
	}{
		{"to where it stands", models.CounterInvoice, 3, apierr.CodeValidation, stays},
		{"down", models.CounterInvoice, 1, apierr.CodeValidation, stays},
		{"to nothing", models.CounterInvoice, 0, apierr.CodeValidation, stays},
		{"beyond nine digits", models.CounterInvoice, counters.MaxNext + 1, apierr.CodeValidation, "The next number can be 999,999,999 at most."},
		{"of a kind not numbered", "estimate", 10, apierr.CodeNotFound, `There is no "estimate" count.`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.issue(t)
			w.issue(t)
			before := w.snapshot(t)
			_, err := w.svc.Raise(t.Context(), sam, tt.kind, tt.next)
			e, ok := apierr.As(err)
			if !ok || e.Code != tt.code || e.Message != tt.says {
				t.Fatalf("Raise = %v, want %s %q", err, tt.code, tt.says)
			}
			if field, _ := e.Details["field"].(string); tt.code == apierr.CodeValidation && field != "next" {
				t.Errorf("refusal names field %q, want next", field)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
	// Issuing a kind that is not numbered is the same mistake.
	w := newWorld(t)
	err := db.WithTx(t.Context(), w.db, 0, func(tx *gorm.DB) error {
		_, err := w.svc.Issue(t.Context(), tx, "estimate")
		return err
	})
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeNotFound {
		t.Errorf("Issue of an estimate = %v, want not found", err)
	}
}
