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

package audit_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
)

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func entries(t *testing.T, gdb *gorm.DB) []models.Activity {
	t.Helper()
	var rows []models.Activity
	if err := gdb.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// An entry says who, when, what, and from where, as the request that did it
// carried them.
func TestRecord(t *testing.T) {
	gdb := openDB(t)
	at := time.Date(2026, 12, 5, 16, 20, 0, 0, time.FixedZone("EST", -5*3600))
	ctx := audit.WithRequest(t.Context(), "req-1", "198.51.100.17")

	tests := []struct {
		name    string
		event   audit.Event
		id      *uint64
		kind    string
		details string
	}{
		{
			name:    "a member of staff, with details",
			event:   audit.Event{Actor: audit.Staff(7, "Sam Ortiz"), Action: "settings.changed", Details: map[string]any{"section": "server"}},
			id:      ptr(7),
			kind:    models.ActorStaff,
			details: `{"section":"server"}`,
		},
		{
			name:    "the system, with none",
			event:   audit.Event{Actor: audit.System, Action: "settings.changed"},
			kind:    models.ActorSystem,
			details: "{}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := audit.Record(ctx, gdb, at, tt.event); err != nil {
				t.Fatal(err)
			}
			rows := entries(t, gdb)
			got := rows[len(rows)-1]
			if got.ActorKind != tt.kind || got.ActorName != tt.event.Actor.Name || got.Action != tt.event.Action ||
				got.Details != tt.details || got.IPAddress != "198.51.100.17" || got.RequestID != "req-1" {
				t.Fatalf("recorded %+v", got)
			}
			if (got.ActorID == nil) != (tt.id == nil) || (got.ActorID != nil && *got.ActorID != *tt.id) {
				t.Fatalf("actor ID = %v, want %v", got.ActorID, tt.id)
			}
			if !got.OccurredAt.Equal(at) {
				t.Fatalf("occurred at %v, want %v", got.OccurredAt, at)
			}
		})
	}
}

// An entry by a member of staff who signed in with the directory says so,
// whichever service records it; one by anybody else made during their
// request, or one that already says how it was done, does not.
func TestRecordSaysHowStaffSignedIn(t *testing.T) {
	gdb := openDB(t)
	directory := audit.WithSession(t.Context(), 7, models.SourceDirectory)
	local := audit.WithSession(t.Context(), 7, models.SourceLocal)
	kept := map[string]any{"section": "server"}

	tests := []struct {
		name    string
		ctx     context.Context
		event   audit.Event
		details string
	}{
		{"by them, with the directory", directory, audit.Event{Actor: audit.Staff(7, "Sam Ortiz"), Action: "settings.changed", Details: kept}, `{"section":"server","via":"directory"}`},
		{"by them, with no details", directory, audit.Event{Actor: audit.Staff(7, "Sam Ortiz"), Action: "staff.signed_out"}, `{"via":"directory"}`},
		{"already saying how", directory, audit.Event{Actor: audit.Staff(7, "Sam Ortiz"), Action: "staff.added", Details: map[string]any{"via": "setup"}}, `{"via":"setup"}`},
		{"by somebody else", directory, audit.Event{Actor: audit.Staff(8, "Lee Park"), Action: "settings.changed"}, "{}"},
		{"by the system", directory, audit.Event{Actor: audit.System, Action: "settings.changed"}, "{}"},
		{"with a BillCycle password", local, audit.Event{Actor: audit.Staff(7, "Sam Ortiz"), Action: "settings.changed"}, "{}"},
		{"outside a session", t.Context(), audit.Event{Actor: audit.Staff(7, "Sam Ortiz"), Action: "settings.changed"}, "{}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := audit.Record(tt.ctx, gdb, time.Now(), tt.event); err != nil {
				t.Fatal(err)
			}
			rows := entries(t, gdb)
			if got := rows[len(rows)-1].Details; got != tt.details {
				t.Fatalf("details = %s, want %s", got, tt.details)
			}
		})
	}
	if len(kept) != 1 {
		t.Fatalf("the caller's details were changed: %v", kept)
	}
}

// An entry is part of the change it describes: a change that is rolled back
// leaves no entry behind.
func TestAnEntryIsRolledBackWithItsChange(t *testing.T) {
	gdb := openDB(t)
	failed := errors.New("the change failed")
	err := db.WithTx(t.Context(), gdb, 0, func(tx *gorm.DB) error {
		if err := audit.Record(t.Context(), tx, time.Now(), audit.Event{Actor: audit.System, Action: "settings.changed"}); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatalf("WithTx = %v, want the change's own error", err)
	}
	if rows := entries(t, gdb); len(rows) != 0 {
		t.Fatalf("a rolled-back change left %d entries", len(rows))
	}
}

// Without a request, as for a worker, there is no address and no ID to stamp.
func TestRecordOutsideARequest(t *testing.T) {
	gdb := openDB(t)
	if err := audit.Record(context.Background(), gdb, time.Now(), audit.Event{Actor: audit.System, Action: "settings.changed"}); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, gdb)[0]; got.IPAddress != "" || got.RequestID != "" {
		t.Fatalf("an entry outside a request was stamped %q %q", got.IPAddress, got.RequestID)
	}
}

// A name longer than its column is kept as far as it fits, and never cut in
// the middle of a character.
func TestLongNamesAreCutAtACharacter(t *testing.T) {
	gdb := openDB(t)
	name := strings.Repeat("a", 254) + "é" // 256 bytes; the é straddles the 255th
	if err := audit.Record(t.Context(), gdb, time.Now(), audit.Event{Actor: audit.Staff(1, name), Action: "settings.changed"}); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, gdb)[0].ActorName; got != strings.Repeat("a", 254) {
		t.Fatalf("name kept as %d bytes ending %q", len(got), got[len(got)-2:])
	}
}

// Details that cannot be written as JSON are refused, rather than recorded as
// something else.
func TestDetailsThatAreNotJSON(t *testing.T) {
	gdb := openDB(t)
	err := audit.Record(t.Context(), gdb, time.Now(), audit.Event{
		Actor: audit.System, Action: "settings.changed", Details: map[string]any{"bad": func() {}},
	})
	var unsupported *json.UnsupportedTypeError
	if !errors.As(err, &unsupported) {
		t.Fatalf("Record = %v, want a JSON error", err)
	}
	if rows := entries(t, gdb); len(rows) != 0 {
		t.Fatalf("recorded %d entries", len(rows))
	}
}

func ptr(n uint64) *uint64 { return &n }

// An entry about a customer says so twice over: as what it is about, for the
// Activity page to lead to, and as the customer it concerns, for the
// customer's page to list. One about an invoice is about the invoice, and
// concerns its customer; one about a product concerns nobody; one about
// nothing in particular says neither.
func TestRecordWhatAnEntryIsAbout(t *testing.T) {
	gdb := openDB(t)
	at := time.Date(2026, 12, 5, 16, 20, 0, 0, time.UTC)
	for _, tt := range []struct {
		name     string
		about    audit.Subject
		kind     string
		id       *uint64
		customer *uint64
	}{
		{"a customer", audit.Customer(12), models.SubjectCustomer, ptr(12), ptr(12)},
		{"a product", audit.Product(5), models.SubjectProduct, ptr(5), nil},
		{"an invoice", audit.Invoice(40, 12), models.SubjectInvoice, ptr(40), ptr(12)},
		{"a customer's project", audit.Project(3, ptr(12)), models.SubjectProject, ptr(3), ptr(12)},
		{"an internal project", audit.Project(5, nil), models.SubjectProject, ptr(5), nil},
		{"nothing in particular", audit.Subject{}, "", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			event := audit.Event{Actor: audit.Staff(7, "Sam Ortiz"), Action: "customers.added", About: tt.about}
			if err := audit.Record(t.Context(), gdb, at, event); err != nil {
				t.Fatal(err)
			}
			rows := entries(t, gdb)
			got := rows[len(rows)-1]
			same := func(a, b *uint64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
			if got.SubjectKind != tt.kind || !same(got.SubjectID, tt.id) || !same(got.CustomerID, tt.customer) {
				t.Errorf("recorded about %q %v, customer %v; want %q %v, customer %v",
					got.SubjectKind, got.SubjectID, got.CustomerID, tt.kind, tt.id, tt.customer)
			}
		})
	}
}

// Details are kept as they were typed, so that the table reads as the page
// does: an ampersand is an ampersand.
func TestRecordKeepsDetailsAsTyped(t *testing.T) {
	gdb := openDB(t)
	event := audit.Event{Actor: audit.System, Action: "customers.added", Details: map[string]any{"name": "Harbor & Pine <Dental>"}}
	if err := audit.Record(t.Context(), gdb, time.Now(), event); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, gdb)[0].Details; got != `{"name":"Harbor & Pine <Dental>"}` {
		t.Errorf("details %s", got)
	}
}

// A customer's contact is named in the trail by their name, or by their
// address when the customer names no contact, so that an entry always says who.
func TestContact(t *testing.T) {
	for _, tt := range []struct {
		name     string
		customer models.Customer
		want     string
	}{
		{"by name", models.Customer{ID: 4, Contact: "Dana Whitlock", Email: "office@harborpine.example"}, "Dana Whitlock"},
		{"by address", models.Customer{ID: 4, Email: "office@harborpine.example"}, "office@harborpine.example"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := audit.Contact(tt.customer)
			if got.Kind != models.ActorCustomer || got.ID == nil || *got.ID != 4 || got.Name != tt.want {
				t.Errorf("Contact = %+v; want a customer, 4, %q", got, tt.want)
			}
		})
	}
}

// A person in the portal is named in the trail by their name, which is their
// address when they gave none, and acts as the customer whose portal is
// open, whichever person it is.
func TestPerson(t *testing.T) {
	for _, tt := range []struct {
		name   string
		person models.Person
		want   string
	}{
		{"by name", models.Person{ID: 9, Name: "Dana Whitlock", Email: "office@harborpine.example"}, "Dana Whitlock"},
		{"by address", models.Person{ID: 9, Name: "office@harborpine.example", Email: "office@harborpine.example"},
			"office@harborpine.example"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := audit.Person(tt.person, 4)
			if got.Kind != models.ActorCustomer || got.ID == nil || *got.ID != 4 || got.Name != tt.want {
				t.Errorf("Person = %+v; want a customer, 4, %q", got, tt.want)
			}
		})
	}
}
