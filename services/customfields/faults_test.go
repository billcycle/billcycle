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

package customfields_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/testsupport"
)

// Each statement sent, failed in turn, is an error that says what was being
// done, and leaves the fields, what records hold in them and the trail as
// they were: a change is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	type call func(w *world) error
	fault := func(op testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: table, After: after}
	}
	const fields, values, trail = "custom_fields", "custom_values", "activity"
	inTx := func(do func(tx *gorm.DB) error) call {
		return func(w *world) error { return w.db.Transaction(do) }
	}
	add := func(in customfields.Input) call {
		return func(w *world) error {
			_, err := w.svc.Add(t.Context(), sam, in)
			return err
		}
	}
	batch := customfields.Input{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Batch"}
	buyer := customfields.Input{
		On: models.FieldOnInvoice, Kind: models.FieldText, Name: "Buyer", Required: true, RequiredWhen: "po_required",
	}
	// A field is changed or removed by the name it has in templates, as the
	// IDs are the database's to give.
	change := func(varName string, in customfields.Input) call {
		return func(w *world) error {
			_, err := w.svc.Change(t.Context(), sam, w.fieldID(t, varName), in)
			return err
		}
	}
	renamed := accountManager()
	renamed.Name = "Account lead"
	remove := func(w *world) error { return w.svc.Remove(t.Context(), sam, w.fieldID(t, "account_manager")) }
	set := func(on string, id uint64, entered customfields.Entered) call {
		return inTx(func(tx *gorm.DB) error {
			_, err := customfields.Set(t.Context(), tx, on, id, entered, now)
			return err
		})
	}
	copperline := models.Customer{ID: 41, Name: "Copperline Logistics"}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    call
		says  string
	}{
		{"list: the fields", fault(testsupport.Query, fields, 0), func(w *world) error {
			_, err := w.svc.List(t.Context())
			return err
		}, "list the custom fields"},
		{"list: what they hold", fault(testsupport.Query, values, 0), func(w *world) error {
			_, err := w.svc.List(t.Context())
			return err
		}, "count what the custom fields hold"},

		{"add: the field it is required by", fault(testsupport.Query, fields, 0), add(buyer), "read the field it is required by"},
		{"add: looking for the name", fault(testsupport.Query, fields, 0), add(batch), "look for a field with that name"},
		{"add: the last field", fault(testsupport.Query, fields, 1), add(batch), "find the last field on payments"},
		{"add: the field", fault(testsupport.Create, fields, 0), add(batch), "add the field"},
		{"add: the trail", fault(testsupport.Create, trail, 0), add(batch), "record settings.field_added"},

		{"change: reading the field", fault(testsupport.Query, fields, 0), change("account_manager", renamed), "read the field"},
		{"change: the field it is required by", fault(testsupport.Query, fields, 1), change("po_number", buyer), "read the field it is required by"},
		{"change: looking for the name", fault(testsupport.Query, fields, 1), change("account_manager", renamed), "look for a field with that name"},
		{"change: the field", fault(testsupport.Update, fields, 0), change("account_manager", renamed), "change the field"},
		{"change: the trail", fault(testsupport.Create, trail, 0), change("account_manager", renamed), "record settings.field_changed"},

		{"remove: reading the field", fault(testsupport.Query, fields, 0), remove, "read the field"},
		{"remove: a field required by it", fault(testsupport.Query, fields, 1), remove, "look for a field required by it"},
		{"remove: what it holds", fault(testsupport.Delete, values, 0), remove, "remove what the field holds"},
		{"remove: the field", fault(testsupport.Delete, fields, 0), remove, "remove the field"},
		{"remove: the trail", fault(testsupport.Create, trail, 0), remove, "record settings.field_removed"},

		{"fields", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Fields(t.Context(), tx, models.FieldOnInvoice)
			return err
		}), "read the custom fields on invoices"},
		{"holding: the fields", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Holding(t.Context(), tx, models.FieldOnCustomer, 41)
			return err
		}), "read the custom fields on customers"},
		{"holding: what they hold", fault(testsupport.Query, values, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Holding(t.Context(), tx, models.FieldOnCustomer, 41)
			return err
		}), "read what the custom fields hold"},

		{"set: the fields", fault(testsupport.Query, fields, 0),
			set(models.FieldOnInvoice, 8, customfields.Entered{"po_number": typed(t, "PO-9")}), "read the custom fields on invoices"},
		{"set: what they hold", fault(testsupport.Query, values, 0),
			set(models.FieldOnInvoice, 8, customfields.Entered{"po_number": typed(t, "PO-9")}), "read what the custom fields hold"},
		{"set: a value added", fault(testsupport.Create, values, 0),
			set(models.FieldOnInvoice, 8, customfields.Entered{"po_number": typed(t, "PO-9")}), "keep what PO number holds"},
		{"set: a value changed", fault(testsupport.Update, values, 0),
			set(models.FieldOnCustomer, 41, customfields.Entered{"account_manager": typed(t, "Sam Ortiz")}), "keep what Account manager holds"},
		{"set: a value emptied", fault(testsupport.Delete, values, 0),
			set(models.FieldOnCustomer, 41, customfields.Entered{"account_manager": typed(t, "")}), "keep what Account manager holds"},

		{"missing: the document's", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			return customfields.Missing(t.Context(), tx, models.FieldOnInvoice, 8, copperline)
		}), "read the custom fields on invoices"},
		{"missing: the customer's", fault(testsupport.Query, fields, 1), inTx(func(tx *gorm.DB) error {
			return customfields.Missing(t.Context(), tx, models.FieldOnInvoice, 8, copperline)
		}), "read the custom fields on customers"},

		{"asked: the document's", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Asked(t.Context(), tx, models.FieldOnInvoice, copperline)
			return err
		}), "read the custom fields on invoices"},
		{"asked: the customer's", fault(testsupport.Query, fields, 1), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Asked(t.Context(), tx, models.FieldOnInvoice, copperline)
			return err
		}), "read the custom fields on customers"},

		{"frozen: the document's", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			_, _, err := customfields.Frozen(t.Context(), tx, models.FieldOnInvoice, 7, copperline)
			return err
		}), "read the custom fields on invoices"},
		{"frozen: the customer's", fault(testsupport.Query, fields, 1), inTx(func(tx *gorm.DB) error {
			_, _, err := customfields.Frozen(t.Context(), tx, models.FieldOnInvoice, 7, copperline)
			return err
		}), "read the custom fields on customers"},
		{"missing by the customer", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			return customfields.MissingByCustomer(t.Context(), tx, copperline)
		}), "read the custom fields on customers"},
		{"portal: the fields", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Portal(t.Context(), tx, copperline)
			return err
		}), "read the custom fields on customers"},
		{"portal: what they hold", fault(testsupport.Query, values, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Portal(t.Context(), tx, copperline)
			return err
		}), "read what the custom fields hold"},
		{"own: the fields", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Own(t.Context(), tx, models.FieldOnInvoice, 7)
			return err
		}), "read the custom fields on invoices"},
		{"own: what they hold", fault(testsupport.Query, values, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.Own(t.Context(), tx, models.FieldOnInvoice, 7)
			return err
		}), "read what the custom fields hold"},

		{"for emails", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.ForEmails(t.Context(), tx)
			return err
		}), "read the custom fields in emails"},
		{"in emails: the fields", fault(testsupport.Query, fields, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.InEmails(t.Context(), tx, map[string]uint64{models.FieldOnInvoice: 7})
			return err
		}), "read the custom fields in emails"},
		{"in emails: what they hold", fault(testsupport.Query, values, 0), inTx(func(tx *gorm.DB) error {
			_, err := customfields.InEmails(t.Context(), tx, map[string]uint64{models.FieldOnInvoice: 7})
			return err
		}), "read what the custom fields hold"},

		{"forget", fault(testsupport.Delete, values, 0), inTx(func(tx *gorm.DB) error {
			return customfields.Forget(t.Context(), tx, models.FieldOnInvoice, 7)
		}), "take away what the invoice's custom fields hold"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.drawn(t)
			if _, err := w.set(t, models.FieldOnCustomer, 41, customfields.Entered{
				"po_required": typed(t, "yes"), "account_manager": typed(t, "Priya Nair"),
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := w.set(t, models.FieldOnInvoice, 7, customfields.Entered{"po_number": typed(t, "PO-4471")}); err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w)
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

// Two requests saving one name at the same moment both pass the check before
// either is written, and the index refuses the second, which a test stands
// for by failing the statement as the index would. Its request is told to
// save again, and nothing of it is written.
func TestTheIndexHasTheLastWord(t *testing.T) {
	duplicate := func(op testsupport.Op) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: "custom_fields", Err: gorm.ErrDuplicatedKey}
	}
	const again = "Another field was saved at the same moment. Save again."
	t.Run("adding", func(t *testing.T) {
		w := newWorld(t)
		testsupport.Fail(t, w.db, duplicate(testsupport.Create))
		_, err := w.svc.Add(t.Context(), sam, poRequired())
		if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != again {
			t.Fatalf("Add = %v, want to be asked to save again", err)
		}
		if snap := w.snapshot(t); snap != "[]\n[]\n0 entries" {
			t.Errorf("after the race %s, want nothing", snap)
		}
	})
	t.Run("changing", func(t *testing.T) {
		w := newWorld(t)
		f := w.add(t, poRequired())
		before := w.snapshot(t)
		testsupport.Fail(t, w.db, duplicate(testsupport.Update))
		in := poRequired()
		in.Name = "PO needed"
		_, err := w.svc.Change(t.Context(), sam, f.ID, in)
		if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != again {
			t.Fatalf("Change = %v, want to be asked to save again", err)
		}
		if after := w.snapshot(t); after != before {
			t.Errorf("the race changed what was there:\nbefore %s\nafter  %s", before, after)
		}
	})
}

// Without a clock of its own, the service keeps the time in UTC.
func TestTheServiceKeepsTimeInUTC(t *testing.T) {
	gdb := newWorld(t).db
	svc := customfields.New(gdb, customfields.Options{}, testsupport.Logger())
	f, err := svc.Add(t.Context(), sam, poRequired())
	if err != nil {
		t.Fatal(err)
	}
	if f.CreatedAt.Location() != time.UTC || time.Since(f.CreatedAt) > time.Minute {
		t.Fatalf("CreatedAt = %v, want now in UTC", f.CreatedAt)
	}
}
