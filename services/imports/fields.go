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

package imports

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// field is a custom field of the file, checked, as it will be written; bad
// when something is wrong with it, which the import stops for, and which
// the values it holds are not held to.
type field struct {
	file *importfile.CustomField
	row  models.CustomField
	bad  bool
}

// value is what a record holds in one of the file's custom fields, as the
// field keeps it, to be written once both are.
type value struct {
	field *field
	value string
}

// checkFields works out each custom field as it will be written, as
// Settings › Custom fields would add it, and notes what stops the import:
// a field called as another of the file's on the same records is, or
// making the same variable; choices on a type that offers none, or none on
// one that does; a customer let change a field the portal does not show
// them; and a field required by another that is not a yes-or-no field on
// customers (checkWhen). One set by hand that a field clashes with is the
// write's to find (writeFields), as it may be added until then.
func (w *work) checkFields() {
	defer w.checkWhen()
	names, vars := map[string]*importfile.CustomField{}, map[string]*importfile.CustomField{}
	for i := range w.file.CustomFields {
		f := &w.file.CustomFields[i]
		cf := &field{file: f}
		bad := func(format string, args ...any) {
			cf.bad = true
			w.problem("custom_fields", f.At, f.ID, format, args...)
		}
		listed := f.Kind == models.FieldOneOf || f.Kind == models.FieldSeveralOf
		switch {
		case listed && !slices.ContainsFunc(f.Choices, func(c string) bool { return strings.TrimSpace(c) != "" }):
			bad("choices is missing: a %s field offers its choices.", f.Kind)
		case !listed && len(f.Choices) > 0:
			bad("choices are for one_of and several_of fields alone.")
		}
		if f.CustomerEdits && (f.Record != models.FieldOnCustomer || !f.InPortal) {
			bad("customer_edits is for a field on customers that the portal shows.")
		}
		made, err := customfields.Make(customfields.Input{
			On: f.Record, Kind: f.Kind, Name: f.Name, Choices: f.Choices, OnPDF: f.OnPDF, InPortal: f.InPortal,
			InEmails: f.InEmails, CustomerEdits: f.CustomerEdits, Required: f.Required,
		})
		if err != nil {
			// Make names the window's field it refuses, which is the
			// file's: its name, or its choices.
			e, _ := apierr.As(err)
			if !cf.bad {
				bad("%v: %s", e.Details["field"], refusal(err))
			}
			w.fields = append(w.fields, cf)
			w.fieldByID[f.ID] = cf
			continue
		}
		cf.row = *made
		added := w.user(f.AddedBy)
		cf.row.AddedByID, cf.row.AddedBy, cf.row.CreatedAt, cf.row.UpdatedAt = added.id, added.name, w.now, w.now
		name, variable := made.RecordKind+" "+made.NameKey, made.RecordKind+" "+made.VarName
		if first, ok := names[name]; ok {
			bad("its name is that of %s, on line %d: each field on %s is called as no other is.", first.ID,
				first.At, plural(f.Record))
		} else if first, ok := vars[variable]; ok {
			bad("its variable, {{%s.%s}}, is that of %s, on line %d: each field on %s makes its own.",
				made.RecordKind, made.VarName, first.ID, first.At, plural(f.Record))
		}
		names[name], vars[variable] = f, f
		w.fields = append(w.fields, cf)
		w.fieldByID[f.ID] = cf
	}
}

// checkWhen notes each field required only while a customer's yes-or-no
// field says yes whose condition Settings › Custom fields would refuse:
// one not required at all, and one that names a field that is not a
// yes-or-no field on customers, or itself.
func (w *work) checkWhen() {
	for _, cf := range w.fields {
		f := cf.file
		if f.RequiredWhen == "" {
			continue
		}
		bad := func(format string, args ...any) {
			cf.bad = true
			w.problem("custom_fields", f.At, f.ID, format, args...)
		}
		// The reader has found the field it names in the file.
		by := w.fieldByID[f.RequiredWhen].file
		switch {
		case !f.Required:
			bad("required_when is given, and required is not: it says when a required field is required.")
		case by == f || by.Record != models.FieldOnCustomer || by.Kind != models.FieldYesNo:
			bad("required_when is %s, and a field is required only by a yes_no field on customers other than "+
				"itself.", f.RequiredWhen)
		}
	}
}

// plural is the records a field is on, as the words name them: "invoices".
func plural(on string) string { return on + "s" }

// values are what the record of kind, at line with id, holds in custom
// fields, given, as the fields keep it, each to be written once the record
// is: one that holds nothing, as a yes-or-no field holding no, is no row.
// It notes what stops the import: a field on another kind of record, a
// value of another type than its field's, or one its field does not take,
// as the record's form would refuse it.
func (w *work) values(kind string, line int, id, on string, given importfile.Fields) []value {
	bad := func(format string, args ...any) { w.problem(kind, line, id, format, args...) }
	var out []value
	for _, name := range slices.Sorted(maps.Keys(given)) {
		// The reader has found the field each names in the file.
		f := w.fieldByID[name]
		if f.bad {
			continue
		}
		if f.row.RecordKind != on {
			bad("fields.%s is a field on %s, and a %s holds those on %s.", name, plural(f.row.RecordKind), on,
				plural(on))
			continue
		}
		typed, ok := typedAs(f.row.Kind, given[name])
		if !ok {
			bad("fields.%s should be %s: %s is a %s field.", name, shapes[f.row.Kind], f.row.Name, f.row.Kind)
			continue
		}
		kept, err := customfields.Value(&f.row, typed)
		if err != nil {
			e, _ := apierr.As(err)
			bad("fields.%s: %s", name, e.Message)
			continue
		}
		if kept != "" {
			out = append(out, value{f, kept})
		}
	}
	return out
}

// shapes are what the file gives a field of each type, as a problem says
// it should be.
var shapes = map[string]string{
	models.FieldText: "text", models.FieldNumber: "text", models.FieldDate: "text", models.FieldOneOf: "text",
	models.FieldYesNo: "true or false", models.FieldSeveralOf: "a list of its choices",
}

// typedAs is v, as the reader read it from a record's fields, as a form
// sends a field of kind what it typed: a JSON string, yes or no for a
// yes-or-no field, or a JSON list of choices for several of a list; false
// when v is not what a field of kind is given.
func typedAs(kind string, v any) (json.RawMessage, bool) {
	var typed any
	switch t := v.(type) {
	case bool:
		if kind != models.FieldYesNo {
			return nil, false
		}
		typed = models.FieldNo
		if t {
			typed = models.FieldYes
		}
	case []string:
		if kind != models.FieldSeveralOf {
			return nil, false
		}
		typed = t
	case string:
		if kind == models.FieldYesNo || kind == models.FieldSeveralOf {
			return nil, false
		}
		typed = t
	}
	// Strings and lists of them always encode.
	out, _ := json.Marshal(typed)
	return out, true
}

// writeFields writes the custom fields through tx, one at a time, so that
// each is certain of its ID on every engine: each after the fields on its
// records set by hand, in the order the file gives them. A field called as
// one set by hand on the same records is, or making the same variable,
// stops the import, which writes nothing more (errRolledBack): Settings ›
// Custom fields keeps one field of each name and each variable on a
// record, and an import adds to those, as it does not know them for the
// same.
func (w *work) writeFields(ctx context.Context, tx *gorm.DB) error {
	if len(w.fields) == 0 {
		return nil
	}
	var had []models.CustomField
	if err := tx.WithContext(ctx).Order("sort_no, id").Find(&had).Error; err != nil {
		return fmt.Errorf("read the custom fields: %w", err)
	}
	last := map[string]int{}
	for _, h := range had {
		last[h.RecordKind] = max(last[h.RecordKind], h.SortNo)
	}
	clashed := false
	for _, f := range w.fields {
		for _, h := range had {
			bad := func(format string, args ...any) {
				clashed = true
				w.problem("custom_fields", f.file.At, f.file.ID, format, args...)
			}
			switch {
			case h.RecordKind != f.row.RecordKind:
			case h.NameKey == f.row.NameKey:
				bad("Settings › Custom fields has a field on %s called %s already: a field the file brings is "+
					"called as none there is.", plural(h.RecordKind), h.Name)
			case h.VarName == f.row.VarName:
				bad("its variable, {{%s.%s}}, is that of %s, a field on %s under Settings › Custom fields: a field "+
					"the file brings makes a variable of its own.", h.RecordKind, h.VarName, h.Name,
					plural(h.RecordKind))
			}
		}
	}
	if clashed {
		return errRolledBack
	}
	for _, f := range w.fields {
		last[f.row.RecordKind]++
		f.row.SortNo = last[f.row.RecordKind]
		if err := tx.WithContext(ctx).Create(&f.row).Error; err != nil {
			return fmt.Errorf("write custom field %s: %w", f.file.ID, err)
		}
		w.setID("custom_fields", f.file.ID, f.row.ID)
		w.noteRow("custom_fields", f.row.ID, f.file.ID)
	}
	// A field required by another names it once both are written, as the
	// one it names may come after it.
	for _, f := range w.fields {
		if f.file.RequiredWhen == "" {
			continue
		}
		by := w.fieldByID[f.file.RequiredWhen].row.ID
		f.row.RequiredWhenID = &by
		if err := tx.WithContext(ctx).Model(&models.CustomField{}).Where("id = ?", f.row.ID).
			Update("required_when_id", by).Error; err != nil {
			return fmt.Errorf("write when custom field %s is required: %w", f.file.ID, err)
		}
	}
	return nil
}

// valueRows are the rows of what the record written with id holds in the
// file's custom fields, values.
func (w *work) valueRows(id uint64, values []value) []models.CustomValue {
	rows := make([]models.CustomValue, len(values))
	for i, v := range values {
		rows[i] = models.CustomValue{FieldID: v.field.row.ID, RecordID: id, Value: v.value, UpdatedAt: w.now}
	}
	return rows
}

// writeValues writes what the record written with id holds in the file's
// custom fields, values, through tx, as what names it in an error: before
// a document is frozen as sent, which reads them by its ID.
func (w *work) writeValues(ctx context.Context, tx *gorm.DB, what string, id uint64, values []value) error {
	return writeChildren(ctx, tx, what, w.valueRows(id, values))
}
