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
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock.
var now = time.Date(2026, 11, 19, 15, 0, 0, 0, time.UTC)

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// world is a service over a database of its own.
type world struct {
	db  *gorm.DB
	svc *customfields.Service
	// clock is what the service's clock says; a test moves it on.
	clock time.Time
	// ids are the IDs the database gave the fields added, by their names in
	// templates.
	ids map[string]uint64
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, clock: now, ids: map[string]uint64{}}
	w.svc = customfields.New(gdb, customfields.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	return w
}

// The drawing's fields, as the window would send each.
func poRequired() customfields.Input {
	return customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldYesNo, Name: "PO required"}
}

func accountManager() customfields.Input {
	return customfields.Input{
		On: models.FieldOnCustomer, Kind: models.FieldOneOf, Name: "Account manager",
		Choices: []string{"Alex Rivera", "Sam Ortiz", "Priya Nair"},
	}
}

func contractRenews() customfields.Input {
	return customfields.Input{On: models.FieldOnCustomer, Kind: models.FieldDate, Name: "Contract renews"}
}

func poNumber() customfields.Input {
	return customfields.Input{
		On: models.FieldOnInvoice, Kind: models.FieldText, Name: "PO number", OnPDF: true, InPortal: true,
		InEmails: true, Required: true, RequiredWhen: "po_required",
	}
}

func wantedBy() customfields.Input {
	return customfields.Input{On: models.FieldOnQuote, Kind: models.FieldDate, Name: "Wanted by", OnPDF: true, InPortal: true}
}

func depositSlip() customfields.Input {
	return customfields.Input{On: models.FieldOnPayment, Kind: models.FieldText, Name: "Deposit slip"}
}

// add adds in, failing the test if it cannot.
func (w *world) add(t *testing.T, in customfields.Input) *models.CustomField {
	t.Helper()
	f, err := w.svc.Add(t.Context(), sam, in)
	if err != nil {
		t.Fatalf("add %q: %v", in.Name, err)
	}
	w.ids[f.VarName] = f.ID
	return f
}

// drawn adds the drawing's six fields, in its order.
func (w *world) drawn(t *testing.T) {
	t.Helper()
	for _, in := range []customfields.Input{poRequired(), accountManager(), contractRenews(), poNumber(), wantedBy(), depositSlip()} {
		w.add(t, in)
	}
}

// entries are the activity entries, the first first.
func (w *world) entries(t *testing.T) []models.Activity {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// stored is the field as the database has it.
func (w *world) stored(t *testing.T, id uint64) models.CustomField {
	t.Helper()
	var f models.CustomField
	if err := w.db.First(&f, id).Error; err != nil {
		t.Fatal(err)
	}
	return f
}

// values are what the database keeps, as "field:record=value", by row, each
// field by its name in templates: the IDs are the database's to give, which
// step by more than one on a cluster.
func (w *world) values(t *testing.T) []string {
	t.Helper()
	var fields []models.CustomField
	if err := w.db.Find(&fields).Error; err != nil {
		t.Fatal(err)
	}
	names := make(map[uint64]string, len(fields))
	for _, f := range fields {
		names[f.ID] = f.VarName
	}
	var rows []models.CustomValue
	if err := w.db.Order("field_id, record_id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%s:%d=%s", names[r.FieldID], r.RecordID, r.Value))
	}
	return out
}

// fieldID is the ID the database gave the field added as varName in
// templates, as add kept it: read from nothing, so that it can be asked
// while a statement is made to fail.
func (w *world) fieldID(t *testing.T, varName string) uint64 {
	t.Helper()
	id, ok := w.ids[varName]
	if !ok {
		t.Fatalf("no field %s was added", varName)
	}
	return id
}

// set keeps entered on the record, in a transaction of its own.
func (w *world) set(t *testing.T, on string, id uint64, entered customfields.Entered) ([]string, error) {
	t.Helper()
	var names []string
	err := w.db.Transaction(func(tx *gorm.DB) error {
		var err error
		names, err = customfields.Set(t.Context(), tx, on, id, entered, w.clock)
		return err
	})
	return names, err
}

// typed is one value as a form sends it: a string, a list or nil.
func typed(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// snapshot is everything the service writes, as text, to tell whether a
// failure changed any of it.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	var fs []models.CustomField
	var n int64
	if err := w.db.Order("id").Find(&fs).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Activity{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	rows, err := json.Marshal(fs)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s\n%v\n%d entries", rows, w.values(t), n)
}

// refusal is err as the API error it should be, with the field it names.
func refusal(t *testing.T, err error) (*apierr.Error, string) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want an API error", err)
	}
	field, _ := e.Details["field"].(string)
	return e, field
}

// notFound reports whether err is the API's not found.
func notFound(err error) bool {
	var e *apierr.Error
	return errors.As(err, &e) && e.Code == apierr.CodeNotFound
}
