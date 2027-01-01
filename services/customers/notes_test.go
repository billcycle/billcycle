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

package customers_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customers"
)

// A note is written down by a member of staff, trimmed, and said on the
// customer's activity with the start of what it says. Notes come pinned
// first, then newest first, and pinning one, or letting go of it, is said
// once.
func TestNotes(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	other := w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example"})

	w.clock = now.Add(time.Hour)
	first, err := w.svc.AddNote(t.Context(), sam, c.Slug, "  The front desk closes at 4. Call Dana before any on-site visit.  ")
	if err != nil {
		t.Fatal(err)
	}
	if first.Body != "The front desk closes at 4. Call Dana before any on-site visit." || first.AuthorID != 7 ||
		first.AuthorName != "Sam Ortiz" || first.CustomerID != c.ID || first.Pinned || !first.CreatedAt.Equal(w.clock) {
		t.Errorf("note %+v", first)
	}
	w.clock = now.Add(2 * time.Hour)
	long := strings.Repeat("The second office opens in February. ", 10)
	second, err := w.svc.AddNote(t.Context(), audit.Staff(8, "Alex Rivera"), c.Slug, long)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.AddNote(t.Context(), sam, other.Slug, "Pays by check."); err != nil {
		t.Fatal(err)
	}

	order := func() []uint64 {
		notes, err := w.svc.Notes(t.Context(), c.ID)
		if err != nil {
			t.Fatal(err)
		}
		var ids []uint64
		for _, n := range notes {
			ids = append(ids, n.ID)
		}
		return ids
	}
	if got := order(); !slices.Equal(got, []uint64{second.ID, first.ID}) {
		t.Errorf("notes %v, want the newest first", got)
	}
	for range 2 {
		n, err := w.svc.PinNote(t.Context(), sam, c.Slug, first.ID, true)
		if err != nil || !n.Pinned {
			t.Fatalf("PinNote = %+v, %v", n, err)
		}
	}
	if got := order(); !slices.Equal(got, []uint64{first.ID, second.ID}) {
		t.Errorf("notes %v, want the pinned one first", got)
	}
	if n, err := w.svc.PinNote(t.Context(), sam, c.Slug, first.ID, false); err != nil || n.Pinned {
		t.Fatalf("unpin = %+v, %v", n, err)
	}

	var actions []string
	var noteAdded string
	for _, e := range w.entries(t) {
		if e.CustomerID != nil && *e.CustomerID == c.ID {
			actions = append(actions, e.Action)
			if e.Action == customers.ActionNoteAdded && e.ActorName == "Alex Rivera" {
				noteAdded = e.Details
			}
		}
	}
	want := []string{customers.ActionAdded, customers.ActionNoteAdded, customers.ActionNoteAdded, customers.ActionNotePinned, customers.ActionNoteUnpinned}
	if !slices.Equal(actions, want) {
		t.Errorf("actions %q, want %q", actions, want)
	}
	if !strings.Contains(noteAdded, `"note":"The second office opens in February. The second office opens in February. The second office opens in February. The secon"`) {
		t.Errorf("the note's entry %s, want the start of it", noteAdded)
	}
}

// A note is refused when there is nothing in it, when it is not text or too
// long, when nobody on the staff wrote it, and when the customer, or the
// note for that customer, is nobody's.
func TestNotesRefuse(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	other := w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example"})
	theirs, err := w.svc.AddNote(t.Context(), sam, other.Slug, "Pays by check.")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		do   func() error
		code apierr.Code
		says string
	}{
		{"nothing written", func() error { _, err := w.svc.AddNote(t.Context(), sam, c.Slug, " \n "); return err }, apierr.CodeValidation, "Write the note first."},
		{"not text", func() error { _, err := w.svc.AddNote(t.Context(), sam, c.Slug, "\xff"); return err }, apierr.CodeValidation, "not text"},
		{"too long", func() error { _, err := w.svc.AddNote(t.Context(), sam, c.Slug, strings.Repeat("x", 4001)); return err }, apierr.CodeValidation, "too long"},
		{"by BillCycle itself", func() error { _, err := w.svc.AddNote(t.Context(), audit.System, c.Slug, "Hello."); return err }, apierr.CodeForbidden, "member of staff"},
		{"for nobody", func() error { _, err := w.svc.AddNote(t.Context(), sam, "nobody", "Hello."); return err }, apierr.CodeNotFound, "no customer"},
		{"pinning for nobody", func() error { _, err := w.svc.PinNote(t.Context(), sam, "nobody", theirs.ID, true); return err }, apierr.CodeNotFound, "no customer"},
		{"pinning another's note", func() error { _, err := w.svc.PinNote(t.Context(), sam, c.Slug, theirs.ID, true); return err }, apierr.CodeNotFound, "Harbor & Pine Dental has no note"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := refusal(t, tt.do())
			if e.Code != tt.code || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("got %v, want %s saying %q", e, tt.code, tt.says)
			}
		})
	}
	if notes, err := w.svc.Notes(t.Context(), c.ID); err != nil || len(notes) != 0 {
		t.Errorf("notes %v, %v, want none", notes, err)
	}
}

// A customer's activity is what happened with them, newest first, as many
// as asked for, and nothing about anybody else.
func TestActivity(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example"})
	for i := range 3 {
		w.clock = now.Add(time.Duration(i+1) * time.Hour)
		if _, err := w.svc.AddNote(t.Context(), sam, c.Slug, "Note "+string(rune('A'+i))); err != nil {
			t.Fatal(err)
		}
	}
	got, err := w.svc.Activity(t.Context(), c.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	var notes []string
	for _, e := range got {
		if e.Action != customers.ActionNoteAdded || *e.CustomerID != c.ID {
			t.Errorf("entry %+v", e)
		}
		notes = append(notes, e.Details)
	}
	want := []string{
		`{"name":"Harbor & Pine Dental","note":"Note C"}`, `{"name":"Harbor & Pine Dental","note":"Note B"}`,
		`{"name":"Harbor & Pine Dental","note":"Note A"}`,
	}
	if !slices.Equal(notes, want) {
		t.Errorf("activity %q, want %q", notes, want)
	}
	all, err := w.svc.Activity(t.Context(), c.ID, 10)
	if err != nil || len(all) != 4 || all[3].Action != customers.ActionAdded {
		t.Errorf("all the activity = %d entries, %v, want the add last of 4", len(all), err)
	}
	var none []models.Activity
	if none, err = w.svc.Activity(t.Context(), 999, 10); err != nil || len(none) != 0 {
		t.Errorf("activity of nobody = %v, %v", none, err)
	}
}
