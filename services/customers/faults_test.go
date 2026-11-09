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
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/testsupport"
)

// snapshot is everything the service writes, as text, to tell whether a
// failure changed any of it.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	var cs []models.Customer
	var notes []models.CustomerNote
	var ps []models.Person
	var ms []models.Membership
	var n int64
	for _, rows := range []any{&cs, &notes, &ps, &ms} {
		if err := w.db.Order("id").Find(rows).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := w.db.Model(&models.Activity{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%+v\n%+v\n%+v\n%+v\n%d entries", cs, notes, ps, ms, n)
}

// Each statement the service sends, failed in turn, is an error that says
// what was being done, and leaves the customers, their notes and the trail
// as they were: a change is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	type call func(w *world, c, other *models.Customer, note *models.CustomerNote) error
	rename := func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
		in := harbor()
		in.Name = "Harbor and Pine Dental"
		_, err := w.svc.Change(t.Context(), admin, c.Slug, in)
		return err
	}
	readdress := func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
		in := harbor()
		in.Email = "front@harborpine.example"
		_, err := w.svc.Change(t.Context(), admin, c.Slug, in)
		return err
	}
	add := func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
		_, err := w.svc.Add(t.Context(), sam, customers.Input{Name: "Birchwood Books", Email: "hello@birchwood.example"})
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"add: looking for the name", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, add, "look for a customer with that name"},
		{"add: looking for the email", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, add, "look for a customer with that email"},
		{"add: looking for an address", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 2}, add, "look for a free address"},
		{"add: the customer", testsupport.Fault{Op: testsupport.Create, Table: "customers"}, add, "add the customer"},
		{"add: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, add, "record customers.added"},
		{"add: the contact", testsupport.Fault{Op: testsupport.Create, Table: "people"}, add, "make the person"},

		{"change: reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, rename, "read the customer"},
		{"change: looking for the name", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, rename, "look for a customer with that name"},
		{"change: the customer", testsupport.Fault{Op: testsupport.Update, Table: "customers"}, rename, "change the customer"},
		{"change: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, rename, "record customers.changed"},
		{"change: the contact", testsupport.Fault{Op: testsupport.Create, Table: "people"}, readdress, "make the person"},

		{"archive: reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Archive(t.Context(), admin, c.Slug)
			return err
		}, "read the customer"},
		{"archive: the customer", testsupport.Fault{Op: testsupport.Update, Table: "customers"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Archive(t.Context(), admin, c.Slug)
			return err
		}, "archive the customer"},
		{"restore: the customer", testsupport.Fault{Op: testsupport.Update, Table: "customers"}, func(w *world, _, other *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Restore(t.Context(), sam, other.Slug)
			return err
		}, "restore the customer"},
		{"archive: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Archive(t.Context(), admin, c.Slug)
			return err
		}, "record customers.archived"},

		{"note: reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.AddNote(t.Context(), sam, c.Slug, "Hello.")
			return err
		}, "read the customer"},
		{"note: the note", testsupport.Fault{Op: testsupport.Create, Table: "customer_notes"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.AddNote(t.Context(), sam, c.Slug, "Hello.")
			return err
		}, "add the note"},
		{"note: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.AddNote(t.Context(), sam, c.Slug, "Hello.")
			return err
		}, "record customers.note_added"},

		{"pin: reading the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, c, _ *models.Customer, n *models.CustomerNote) error {
			_, err := w.svc.PinNote(t.Context(), sam, c.Slug, n.ID, true)
			return err
		}, "read the customer"},
		{"pin: reading the note", testsupport.Fault{Op: testsupport.Query, Table: "customer_notes"}, func(w *world, c, _ *models.Customer, n *models.CustomerNote) error {
			_, err := w.svc.PinNote(t.Context(), sam, c.Slug, n.ID, true)
			return err
		}, "read the note"},
		{"pin: the note", testsupport.Fault{Op: testsupport.Update, Table: "customer_notes"}, func(w *world, c, _ *models.Customer, n *models.CustomerNote) error {
			_, err := w.svc.PinNote(t.Context(), sam, c.Slug, n.ID, true)
			return err
		}, "pin the note"},
		{"pin: the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, func(w *world, c, _ *models.Customer, n *models.CustomerNote) error {
			_, err := w.svc.PinNote(t.Context(), sam, c.Slug, n.ID, true)
			return err
		}, "record customers.note_pinned"},

		{"check: the name", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Check(t.Context(), "Birchwood Books", "hello@birchwood.example", 0)
			return err
		}, "look for a customer with that name"},
		{"list: counting", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, _, err := w.svc.List(t.Context(), customers.ListOptions{Limit: 10})
			return err
		}, "count the customers"},
		{"list: the page", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, _, err := w.svc.List(t.Context(), customers.ListOptions{Limit: 10})
			return err
		}, "list the customers"},
		{"counts: on the lists", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Counts(t.Context())
			return err
		}, "count the customers"},
		{"counts: owing", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Counts(t.Context())
			return err
		}, "count the customers who owe"},
		{"counts: overdue", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 2}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Counts(t.Context())
			return err
		}, "count the customers overdue"},
		{"counts: on autopay", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 3}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Counts(t.Context())
			return err
		}, "count the customers on autopay"},
		{"counts: archived", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 4}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Counts(t.Context())
			return err
		}, "count the archived customers"},
		{"total", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Total(t.Context())
			return err
		}, "count the customers"},
		{"portal use: visited", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.PortalUse(t.Context())
			return err
		}, "count the customers who signed in to the portal"},
		{"portal use: never", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 2}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.PortalUse(t.Context())
			return err
		}, "count the customers never invited to the portal"},
		{"autopay methods", testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			// The customer is read as if their autopay charged a card, which
			// sends the list to the saved methods for it.
			on, card := *c, uint64(1)
			on.Autopay, on.AutopayMethodID = models.AutopayOn, &card
			_, err := w.svc.AutopayMethods(t.Context(), []models.Customer{on})
			return err
		}, "read the methods autopay charges"},
		{"autopay retrying", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			// The customer is read as if their autopay charged, which sends
			// the list to the invoices it is retrying.
			on := *c
			on.Autopay = models.AutopayOn
			_, err := w.svc.AutopayRetrying(t.Context(), []models.Customer{on})
			return err
		}, "read the invoices autopay is retrying"},
		{"balances", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Balances(t.Context(), []models.Customer{*c})
			return err
		}, "find what the customers owe"},
		{"balances: their credit", testsupport.Fault{Op: testsupport.Row, Table: "payments"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Balances(t.Context(), []models.Customer{*c})
			return err
		}, "find the customers' account credit"},
		{"owed", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Owed(t.Context(), customers.ListOptions{})
			return err
		}, "find what the customers owe"},
		{"in use: by currency", testsupport.Fault{Op: testsupport.Row, Table: "customers"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.InUse(t.Context())
			return err
		}, "count the customers by currency"},
		{"in use: by language", testsupport.Fault{Op: testsupport.Row, Table: "customers", After: 1}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.InUse(t.Context())
			return err
		}, "count the customers by language"},
		{"in use: by terms", testsupport.Fault{Op: testsupport.Row, Table: "customers", After: 2}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.InUse(t.Context())
			return err
		}, "count the customers by terms"},
		{"find: counting", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, _, err := w.svc.Find(t.Context(), "harbor", 3)
			return err
		}, "count the customers found"},
		{"find: the names starting with it", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, _, err := w.svc.Find(t.Context(), "harbor", 3)
			return err
		}, "find the customers whose names start with what was typed"},
		{"find: the rest", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 2}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, _, err := w.svc.Find(t.Context(), "harbor", 3)
			return err
		}, "find the customers found"},
		{"nearest", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, _, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Nearest(t.Context(), "harbr")
			return err
		}, "read the customers' names"},
		{"by address names", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.BySlugs(t.Context(), []string{c.Slug})
			return err
		}, "find the customers"},
		{"notes", testsupport.Fault{Op: testsupport.Query, Table: "customer_notes"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Notes(t.Context(), c.ID)
			return err
		}, "read the notes"},
		{"activity", testsupport.Fault{Op: testsupport.Query, Table: "activity"}, func(w *world, c, _ *models.Customer, _ *models.CustomerNote) error {
			_, err := w.svc.Activity(t.Context(), c.ID, 10)
			return err
		}, "read the customer's activity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, oneCurrency())
			c := w.add(t, harbor())
			other := w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example"})
			if _, err := w.svc.Archive(t.Context(), admin, other.Slug); err != nil {
				t.Fatal(err)
			}
			note, err := w.svc.AddNote(t.Context(), sam, c.Slug, "The front desk closes at 4.")
			if err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w, c, other, note)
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

// race makes the next statement on the customers table of the kind op find
// its name taken, as another request saving a customer with the same name a
// moment before would: a customer with that name is added within the same
// transaction, just before the statement, so that the index refuses it.
func race(t *testing.T, w *world, op string, name string) {
	t.Helper()
	done := false
	hook := func(tx *gorm.DB) {
		if done || tx.Statement.Table != "customers" {
			return
		}
		done = true
		rival := models.Customer{
			Slug: "rival", Name: name, NameKey: strings.ToLower(name), Email: "rival@example.com", EmailKey: "rival@example.com",
			SendTo: []string{"rival@example.com"}, Currency: "USD", Language: "en", Since: "2026-12-06", CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.Session(&gorm.Session{NewDB: true}).Create(&rival).Error; err != nil {
			t.Errorf("add the rival: %v", err)
		}
	}
	chains := w.db.Callback()
	var err error
	switch op {
	case "create":
		err = chains.Create().Before("gorm:create").Register("test:race", hook)
	default:
		err = chains.Update().Before("gorm:update").Register("test:race", hook)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// Two requests saving one name at the same moment both pass the check before
// either is written; the index refuses the second. Its request is told to
// save again, and nothing of it is written.
func TestTheIndexHasTheLastWord(t *testing.T) {
	t.Run("adding", func(t *testing.T) {
		w := newWorld(t, oneCurrency())
		race(t, w, "create", "Birchwood Books")
		_, err := w.svc.Add(t.Context(), sam, customers.Input{Name: "Birchwood Books", Email: "hello@birchwood.example"})
		if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != "Another customer was saved at the same moment. Save again." {
			t.Fatalf("Add = %v, want to be asked to save again", err)
		}
		if snap := w.snapshot(t); !strings.HasPrefix(snap, "[]") {
			t.Errorf("after the race %s, want nothing", snap)
		}
	})
	t.Run("changing", func(t *testing.T) {
		w := newWorld(t, oneCurrency())
		c := w.add(t, harbor())
		before := w.snapshot(t)
		race(t, w, "update", "Birchwood Books")
		in := harbor()
		in.Name = "Birchwood Books"
		_, err := w.svc.Change(t.Context(), admin, c.Slug, in)
		if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != "Another customer was saved at the same moment. Save again." {
			t.Fatalf("Change = %v, want to be asked to save again", err)
		}
		if after := w.snapshot(t); after != before {
			t.Errorf("the race changed what was there:\nbefore %s\nafter  %s", before, after)
		}
	})
}

// Without a clock of its own, the service keeps the time in UTC.
func TestTheServiceKeepsTimeInUTC(t *testing.T) {
	gdb := newWorld(t, oneCurrency()).db
	svc := customers.New(gdb, oneCurrency(), customers.Options{}, testsupport.Logger())
	c, err := svc.Add(t.Context(), sam, harbor())
	if err != nil {
		t.Fatal(err)
	}
	if c.CreatedAt.Location() != time.UTC || time.Since(c.CreatedAt) > time.Minute {
		t.Errorf("added at %v, want now, in UTC", c.CreatedAt)
	}
}

// A time zone the server has never heard of, which General refuses but an
// old database might hold, gives the day in UTC rather than no day.
func TestADayWithoutATimeZone(t *testing.T) {
	st := oneCurrency()
	st.v.General.TimeZone = "Mars/Olympus_Mons"
	w := newWorld(t, st)
	if c := w.add(t, harbor()); c.Since != "2026-12-07" {
		t.Errorf("since %q, want the day in UTC", c.Since)
	}
}
