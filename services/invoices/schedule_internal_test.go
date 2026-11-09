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

package invoices

import (
	"errors"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// A number named whole is written as the new one; one that is part of a
// longer number or word, in any script, is left as it was.
func TestRenumbered(t *testing.T) {
	const was, now = "INV-2026-0001", "INV-2026-0002"
	tests := []struct {
		name, text, was, now, want string
	}{
		{"in a sentence", "Invoice INV-2026-0001 from Fjord Works", was, now, "Invoice INV-2026-0002 from Fjord Works"},
		{"the whole of it", "INV-2026-0001", was, now, "INV-2026-0002"},
		{"each time", "(INV-2026-0001), and again: INV-2026-0001.", was, now, "(INV-2026-0002), and again: INV-2026-0002."},
		{"in longer numbers and words", "INV-2026-00011, XINV-2026-0001 and INV-2026-0001x", was, now,
			"INV-2026-00011, XINV-2026-0001 and INV-2026-0001x"},
		{"twice over, each in the other", "INV-2026-0001INV-2026-0001", was, now, "INV-2026-0001INV-2026-0001"},
		{"later in a longer one", "11 1", "1", "7", "11 7"},
		{"beside letters of any script", "née1 1é ñ1 1", "1", "2", "née1 1é ñ1 2"},
		{"beside digits of any script", "١1 1", "1", "2", "١1 2"},
		{"not there", "Here is your invoice.", was, now, "Here is your invoice."},
		{"written for no number", "Invoice INV-2026-0001", "", now, "Invoice INV-2026-0001"},
		{"the same number", "Invoice INV-2026-0001", was, was, "Invoice INV-2026-0001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renumbered(tt.text, tt.was, tt.now); got != tt.want {
				t.Errorf("renumbered(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

// inNewYork is a business in New York, which is all these tests read of the
// settings.
type inNewYork struct{}

func (inNewYork) Current() settings.Values {
	return settings.Values{General: settings.General{TimeZone: "America/New_York"}}
}

// eight is eight in the morning on December 9 in New York: the clock in
// these tests, when the sends they make are due.
var eight = time.Date(2026, 12, 9, 13, 0, 0, 0, time.UTC)

// bare is the service over a database of its own, with nothing to send by:
// what these tests reach is decided before anything would be sent.
func bare(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	return New(gdb, inNewYork{}, nil, Sending{}, Options{Now: func() time.Time { return eight }}, testsupport.Logger()), gdb
}

// keep writes rows, failing the test if it cannot.
func keep(t *testing.T, gdb *gorm.DB, rows ...any) {
	t.Helper()
	for _, r := range rows {
		if err := gdb.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// draftFor is a draft as the invoices table keeps one, numbered n among the
// tests' drafts.
func draftFor(n int) *models.Invoice {
	return &models.Invoice{
		CustomerID: uint64(n), Status: models.InvoiceDraft, IssuedOn: "2026-12-08", DueOn: "2026-12-23", Currency: "USD",
		SendTo: []string{}, CreatedBy: "Sam Ortiz", CreatedAt: eight, UpdatedAt: eight,
	}
}

// sendOf is a send of inv at at, failed when failed says.
func sendOf(inv *models.Invoice, at time.Time, failed bool) *models.ScheduledSend {
	s := &models.ScheduledSend{
		InvoiceID: inv.ID, SendAt: at, SendTo: []string{"billing@kestrel.example"}, ScheduledBy: "Sam Ortiz", CreatedAt: eight,
	}
	if failed {
		s.FailedAt, s.Problem = &eight, "Kestrel Law is archived: bring them back to send them an invoice."
	}
	return s
}

// A send read by one look and called off, sent, scheduled again for later,
// found it could not be made or its draft deleted, by the time the look comes
// to it, is no longer due, and is left alone.
func TestASendNoLongerDueIsLeftAlone(t *testing.T) {
	svc, gdb := bare(t)
	due, later, failed := draftFor(1), draftFor(2), draftFor(3)
	keep(t, gdb, due, later, failed)
	dueSend, laterSend, failedSend := sendOf(due, eight, false), sendOf(later, eight.Add(time.Hour), false), sendOf(failed, eight, true)
	keep(t, gdb, dueSend, laterSend, failedSend)

	tests := []struct {
		name string
		send *models.ScheduledSend
		want error
	}{
		{"due", dueSend, nil},
		{"its draft gone", &models.ScheduledSend{ID: dueSend.ID, InvoiceID: 9999}, errNotDue},
		{"gone", &models.ScheduledSend{ID: 9999, InvoiceID: due.ID}, errNotDue},
		{"scheduled again for later", laterSend, errNotDue},
		{"found it could not be made", failedSend, errNotDue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := stillDue(t.Context(), gdb, tt.send, eight); !errors.Is(err, tt.want) {
				t.Fatalf("stillDue = %v, want %v", err, tt.want)
			}
		})
	}

	// Where one still due goes is read again: an address let go meanwhile
	// is off it.
	t.Run("another address in its place", func(t *testing.T) {
		look := *dueSend
		look.SendTo = []string{"owen@marsh-books.example"}
		if err := stillDue(t.Context(), gdb, &look, eight); err != nil || !slices.Equal(look.SendTo, dueSend.SendTo) {
			t.Fatalf("stillDue = %v, going to %q; want %q", err, look.SendTo, dueSend.SendTo)
		}
	})

	t.Run("made", func(t *testing.T) {
		gone := &models.ScheduledSend{ID: 9999, InvoiceID: due.ID}
		if made, err := svc.sendScheduled(t.Context(), gone); made || err != nil {
			t.Fatalf("sendScheduled = %t, %v; want it left alone", made, err)
		}
	})
}

// A send that could not be made is kept as one once, and only while it is
// the one waiting: one whose draft was deleted, or found it could not be made
// already, is left as it is, and the trail says nothing more.
func TestNotSentOnlyOnce(t *testing.T) {
	svc, gdb := bare(t)
	inv := draftFor(1)
	keep(t, gdb, inv)
	failed := sendOf(inv, eight, true)
	keep(t, gdb, failed)

	for _, send := range []*models.ScheduledSend{
		{ID: failed.ID, InvoiceID: 9999},
		failed,
	} {
		if err := svc.notSent(t.Context(), send, "Something else went wrong."); err != nil {
			t.Fatalf("notSent = %v", err)
		}
	}
	var kept models.ScheduledSend
	if err := gdb.First(&kept, failed.ID).Error; err != nil || kept.Problem != failed.Problem {
		t.Errorf("kept %+v, %v; want it as it was", kept, err)
	}
	var n int64
	if err := gdb.Model(&models.Activity{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("%d entries, %v; want none", n, err)
	}
}
