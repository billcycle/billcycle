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

package activity_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/creditnotes"
)

// An entry about a credit note leads to it by its number, and to nothing
// once there is no such credit note; it is in the credit notes' area.
func TestListLeadsToTheCreditNote(t *testing.T) {
	tr := newTrail(t)
	n := models.CreditNote{
		CustomerID: tr.harbor.ID, Number: "CN-2026-0007", Status: models.CreditNoteOpen, Reason: "Site down",
		IssuedOn: "2026-12-02", Currency: "USD", Amount: 15000, Total: 15000, Unused: 15000, IssuedBy: "Sam Ortiz",
		IssuedAt: day, UpdatedAt: day,
	}
	if err := tr.db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	sam := audit.Staff(tr.sam.ID, tr.sam.Name)
	for i, about := range []audit.Subject{audit.CreditNote(n.ID, tr.harbor.ID), audit.CreditNote(9999, tr.harbor.ID)} {
		if err := audit.Record(t.Context(), tr.db, day.AddDate(0, 0, 10+i), audit.Event{
			Actor: sam, Action: creditnotes.ActionIssued, Details: map[string]any{"number": "CN-2026-0007"},
			About: about,
		}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _, err := tr.svc.List(t.Context(), activity.ListOptions{Area: activity.AreaCreditNotes, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, fmt.Sprintf("%q %s", e.CreditNoteNumber, e.CustomerSlug))
	}
	want := []string{`"" harbor-pine-dental`, `"CN-2026-0007" harbor-pine-dental`}
	if !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
	if got := activity.AreaOf(creditnotes.ActionSent); got != activity.AreaCreditNotes {
		t.Errorf("AreaOf(%q) = %q, want the credit notes'", creditnotes.ActionSent, got)
	}
}
