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

package timekeeping_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// onInvoice puts e on an invoice of its project's customer with the
// status given, as invoicing it would have.
func (w *world) onInvoice(t *testing.T, e *models.TimeEntry, status string) {
	t.Helper()
	inv := models.Invoice{
		CustomerID: *w.hourly.CustomerID, Status: status, Title: w.hourly.Name, IssuedOn: "2026-12-06",
		TermsDays: 30, DueOn: "2027-01-05", Currency: "USD", SendTo: []string{}, ProjectID: &w.hourly.ID,
		CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
	}
	if status != models.InvoiceDraft {
		number := "INV-2026-0412"
		inv.Number = &number
	}
	if err := w.db.Create(&inv).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(e).Updates(map[string]any{"invoice_id": inv.ID, "time_ref": strings.Repeat("a", 32)}).
		Error; err != nil {
		t.Fatal(err)
	}
}

// Time on an invoice keeps everything the invoice bills: its note may
// change, and nothing else of it, nor may it be removed. On a draft, its
// line comes off the draft first.
func TestInvoicedTimeStays(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		message string
		gone    string
	}{
		{"on a draft", models.InvoiceDraft,
			"This time is on a draft invoice, so only its note can change: take its line off the draft to change the rest.",
			"This time is on a draft invoice: take its line off the draft to remove it."},
		{"invoiced", models.InvoiceDue, "This time is invoiced, so only its note can change.",
			"This time is invoiced, so it stays."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			e := w.log(t, "sam", w.on(w.hourly, 90))
			w.onInvoice(t, e, tt.status)
			before := w.snapshot(t)
			for _, field := range []string{"minutes", "project", "billable"} {
				in := w.on(w.hourly, 90)
				switch field {
				case "minutes":
					in.Minutes = 120
				case "project":
					in.Project = &w.internal.ID
				case "billable":
					in.Billable = false
				}
				_, err := w.svc.Change(t.Context(), w.who("sam"), e.ID, in)
				refused(t, err, apierr.CodeValidation, field, tt.message)
			}
			err := w.svc.Remove(t.Context(), w.who("sam"), e.ID)
			refused(t, err, apierr.CodeInUse, "", tt.gone)
			if w.snapshot(t) != before {
				t.Error("a refusal changed something")
			}

			in := w.on(w.hourly, 90)
			in.Note = "Walked the new office with Jonah Kestrel"
			changed, err := w.svc.Change(t.Context(), w.who("sam"), e.ID, in)
			if err != nil {
				t.Fatal(err)
			}
			if changed.Note != in.Note || changed.InvoiceID == nil || changed.TimeRef == "" {
				t.Errorf("changed %+v", changed)
			}
		})
	}
}

// Reading the invoice the time is on, failed, is an error that says so.
func TestInvoicedTimeWhenTheDatabaseFails(t *testing.T) {
	w := newWorld(t)
	e := w.log(t, "sam", w.on(w.hourly, 90))
	w.onInvoice(t, e, models.InvoiceDraft)
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	err := w.svc.Remove(t.Context(), w.who("sam"), e.ID)
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "read the invoice the time is on") {
		t.Fatalf("got %v", err)
	}
}
