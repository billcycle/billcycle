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

package projects_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/testsupport"
)

// fields adds the business's own fields as Settings › Custom fields would:
// PO required, yes or no, on customers; and on projects a cost centre, a
// phase from a list, and a purchase order, required while the customer's PO
// required is yes.
func (w *world) fields(t *testing.T) {
	t.Helper()
	svc := customfields.New(w.db, customfields.Options{Now: func() time.Time { return now }}, testsupport.Logger())
	for _, in := range []customfields.Input{
		{On: models.FieldOnCustomer, Kind: models.FieldYesNo, Name: "PO required"},
		{On: models.FieldOnProject, Kind: models.FieldText, Name: "Cost centre"},
		{On: models.FieldOnProject, Kind: models.FieldOneOf, Name: "Phase", Choices: []string{"Discovery", "Build"}},
		{
			On: models.FieldOnProject, Kind: models.FieldText, Name: "Purchase order", Required: true,
			RequiredWhen: "po_required",
		},
	} {
		if _, err := svc.Add(t.Context(), audit.System, in); err != nil {
			t.Fatalf("add the field %s: %v", in.Name, err)
		}
	}
}

// poRequired has c hold yes in PO required, as their form would keep it.
func (w *world) poRequired(t *testing.T, c *models.Customer) {
	t.Helper()
	entered := customfields.Entered{"po_required": typed(t, models.FieldYes)}
	if _, err := customfields.Set(t.Context(), w.db, models.FieldOnCustomer, c.ID, entered, now); err != nil {
		t.Fatal(err)
	}
}

// typed is v as a form sends it, in JSON.
func typed(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// held is what a project's page is given of its own fields: each field's
// name and what the project holds in it, in their order.
func held(one *projects.One) []string {
	out := []string{}
	for _, h := range one.Fields {
		out = append(out, h.Name+"="+h.Value)
	}
	return out
}

// A project keeps what the window sends for the business's own fields on
// projects, passing over a variable no field has, and its page has every
// one of them, in their order. A change names on the trail a field whose
// value changed, after the window's own; one sent as it was, or not sent
// at all, keeps what it holds and changes nothing.
func TestAProjectsOwnFields(t *testing.T) {
	w := newWorld(t)
	w.fields(t)
	kestrel := w.customer(t, "Kestrel Law")
	in := w.hourly(kestrel)
	in.Fields = customfields.Entered{"cost_centre": typed(t, "CC-104"), "retired": typed(t, "Gone")}
	p := w.add(t, in)
	if got := held(w.get(t, p.ID)); !slices.Equal(got, []string{"Cost centre=CC-104", "Phase=", "Purchase order="}) {
		t.Errorf("added holding %q", got)
	}

	w.clock = now.Add(time.Hour)
	in.Name = "Office move"
	in.Fields = customfields.Entered{"cost_centre": typed(t, "CC-104"), "phase": typed(t, "build")}
	if _, err := w.svc.Change(t.Context(), w.as("sam"), p.ID, in); err != nil {
		t.Fatal(err)
	}
	if got := held(w.get(t, p.ID)); !slices.Equal(got, []string{"Cost centre=CC-104", "Phase=Build", "Purchase order="}) {
		t.Errorf("changed to hold %q", got)
	}
	rows := w.entries(t)
	last := rows[len(rows)-1]
	if last.Action != projects.ActionChanged || last.Details != `{"fields":["name","Phase"],"name":"Office move"}` {
		t.Errorf("entry %s %s, want the change naming the name and the phase", last.Action, last.Details)
	}

	in.Fields = nil
	if _, err := w.svc.Change(t.Context(), w.as("sam"), p.ID, in); err != nil {
		t.Fatal(err)
	}
	if got := len(w.entries(t)); got != len(rows) {
		t.Errorf("saved as it was: %d entries, want %d", got, len(rows))
	}
	if got := held(w.get(t, p.ID)); !slices.Equal(got, []string{"Cost centre=CC-104", "Phase=Build", "Purchase order="}) {
		t.Errorf("left out, they hold %q", got)
	}
}

// What a field does not take is refused under it, and so is a project
// without a field required of it: a purchase order, while its customer's PO
// required is yes. An internal project is nobody's, so no field of a
// customer's requires anything of it. A refusal writes nothing.
func TestAProjectsFieldsAreChecked(t *testing.T) {
	w := newWorld(t)
	w.fields(t)
	kestrel := w.customer(t, "Kestrel Law")
	copperline := w.customer(t, "Copperline Logistics")
	w.poRequired(t, copperline)
	p := w.add(t, w.hourly(kestrel))

	tests := []struct {
		name    string
		do      func() error
		field   string
		message string
	}{
		{"a choice the list has not", func() error {
			in := w.hourly(kestrel)
			in.Fields = customfields.Entered{"phase": typed(t, "Launch")}
			_, err := w.svc.Add(t.Context(), w.as("alex"), in)
			return err
		}, "fields.phase", "Phase has no choice “Launch”."},
		{"started for a customer whose PO required is yes", func() error {
			_, err := w.svc.Add(t.Context(), w.as("alex"), w.fixed(copperline))
			return err
		}, "fields.purchase_order", "Purchase order is required: Copperline Logistics's PO required is yes."},
		{"moved to them", func() error {
			in := w.hourly(copperline)
			_, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in)
			return err
		}, "fields.purchase_order", "Purchase order is required: Copperline Logistics's PO required is yes."},
		{"a value the field does not take, in a change", func() error {
			in := w.hourly(kestrel)
			in.Fields = customfields.Entered{"cost_centre": typed(t, 104)}
			_, err := w.svc.Change(t.Context(), w.as("alex"), p.ID, in)
			return err
		}, "fields.cost_centre", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			refused(t, tt.do(), apierr.CodeValidation, tt.field, tt.message)
			if after := w.snapshot(t); after != before {
				t.Errorf("a refusal wrote something:\nbefore %s\nafter  %s", before, after)
			}
		})
	}

	in := w.fixed(copperline)
	in.Fields = customfields.Entered{"purchase_order": typed(t, "PO-7781")}
	fixed := w.add(t, in)
	if got := held(w.get(t, fixed.ID)); !slices.Equal(got, []string{"Cost centre=", "Phase=", "Purchase order=PO-7781"}) {
		t.Errorf("with its purchase order, it holds %q", got)
	}
	internal := w.add(t, w.internal())
	if got := held(w.get(t, internal.ID)); !slices.Equal(got, []string{"Cost centre=", "Phase=", "Purchase order="}) {
		t.Errorf("internal, it holds %q", got)
	}
}

// The window is told what the customer asked about holds in their own
// fields, which say whether a field on projects is required of theirs; it
// is told nothing when it asks about nobody.
func TestTheWindowIsToldWhatTheCustomerHolds(t *testing.T) {
	w := newWorld(t)
	w.fields(t)
	copperline := w.customer(t, "Copperline Logistics")
	w.poRequired(t, copperline)

	got, err := w.svc.Choices(t.Context(), copperline.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Theirs) != 1 || got.Theirs[0].VarName != "po_required" || got.Theirs[0].Value != models.FieldYes {
		t.Errorf("theirs = %+v, want PO required, yes", got.Theirs)
	}
	nobody, err := w.svc.Choices(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(nobody.Theirs) != 0 {
		t.Errorf("asking about nobody, theirs = %+v", nobody.Theirs)
	}
}
