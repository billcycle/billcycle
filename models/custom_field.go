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

package models

import (
	"encoding/json"
	"time"
)

// The records a custom field can be on, in the order Settings › Custom
// fields lists them. Each is also the first half of the field's variable in
// an email template: {{invoice.po_number}}. A project is staff's alone, with
// no PDF, no page in the portal and no email of its own, so a field on
// projects shows nowhere beyond admin.
const (
	FieldOnCustomer = "customer"
	FieldOnInvoice  = "invoice"
	FieldOnQuote    = "quote"
	FieldOnPayment  = "payment"
	FieldOnProject  = "project"
)

// The types of custom field, in the order the Add a field window offers
// them.
const (
	FieldText      = "text"
	FieldNumber    = "number"
	FieldDate      = "date"
	FieldYesNo     = "yes_no"
	FieldOneOf     = "one_of"
	FieldSeveralOf = "several_of"
)

// The two values a yes-or-no field keeps. One never set reads as no, as the
// customer form's select starts on No.
const (
	FieldYes = "yes"
	FieldNo  = "no"
)

// CustomField is a field of the business's own on one kind of record (a PO
// number on invoices, an account manager on customers), where BillCycle has
// no place for what it holds.
//
// Its name is one field's on its record, and so is its variable, which is
// made from the name when the field is added and kept when the name changes,
// so that an email template naming it goes on working. The name is kept a
// second time folded (NameKey), as a customer's is, so that "PO number" and
// "po number" are one name on every engine.
//
// What it holds on each record is a CustomValue. Removing a field removes
// those with it; no table declares a foreign key, so the service does.
type CustomField struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// RecordKind is the record it is on, one of the FieldOn kinds above, and
	// stays what it was added on: its values belong to records of that kind.
	RecordKind string `gorm:"column:record_kind;size:16;not null;uniqueIndex:idx_custom_fields_name_key,priority:1;uniqueIndex:idx_custom_fields_var,priority:1"`
	Name       string `gorm:"column:name;size:100;not null"`
	NameKey    string `gorm:"column:name_key;size:100;not null;uniqueIndex:idx_custom_fields_name_key,priority:2"`
	// VarName is the second half of its variable: the name lower-cased, each
	// run of anything but a letter or a digit made one underscore.
	VarName string `gorm:"column:var_name;size:64;not null;uniqueIndex:idx_custom_fields_var,priority:2"`
	// Kind is one of the Field types above, and stays what it was added as,
	// so that the values kept are always of that type.
	Kind string `gorm:"column:kind;size:16;not null"`
	// Choices are what one of a list and several of a list offer, in the
	// order typed, as a JSON list; empty for every other type. A choice taken
	// off the list stays on the records that hold it.
	Choices []string `gorm:"column:choices;type:text;not null;serializer:json"`
	// Where it shows beyond admin, where staff see every field: on the PDFs
	// of the records it is on, in the portal and on the pages links open,
	// and in emails, as a variable.
	OnPDF    bool `gorm:"column:on_pdf;not null"`
	InPortal bool `gorm:"column:in_portal;not null"`
	InEmails bool `gorm:"column:in_emails;not null"`
	// CustomerEdits is a customer's field, in the portal, that the customer
	// can change there, on Company details.
	CustomerEdits bool `gorm:"column:customer_edits;not null"`
	// Required is a field that must be filled in: before a customer or a
	// project is saved, an invoice or a quote is sent, or a payment is
	// recorded. With RequiredWhenID, only while the record's customer holds
	// yes in that field, which is a yes-or-no field on customers; an
	// internal project has no customer, so never.
	Required       bool    `gorm:"column:required;not null"`
	RequiredWhenID *uint64 `gorm:"column:required_when_id"`
	// SortNo is its place among its record's fields, the first added first.
	SortNo int `gorm:"column:sort_no;not null"`
	// AddedByID and AddedBy are who added it, AddedBy as they were named
	// then; AddedByID is 0 for a field nobody on the team added.
	AddedByID uint64    `gorm:"column:added_by_id;not null"`
	AddedBy   string    `gorm:"column:added_by;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last changed it, by the service's clock
	// rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the custom_fields table.
func (CustomField) TableName() string { return "custom_fields" }

// Listed reports whether it offers a list of choices.
func (f *CustomField) Listed() bool { return f.Kind == FieldOneOf || f.Kind == FieldSeveralOf }

// Shown reports whether a customer is shown it anywhere: on a PDF, in the
// portal, or on a page a link opens.
func (f *CustomField) Shown() bool { return f.OnPDF || f.InPortal }

// Sent is the field holding value, as a document sent now keeps it.
func (f *CustomField) Sent(value string) SentField {
	return SentField{Name: f.Name, Kind: f.Kind, Value: value, OnPDF: f.OnPDF, InPortal: f.InPortal}
}

// CustomValue is what one record holds in one custom field: as typed for
// text, a number as its decimal text, a date as YYYY-MM-DD, yes or no as
// FieldYes or FieldNo, one of a list as the choice, and several of a list as
// a JSON list of the choices. A record holds nothing in a field it has no
// row for.
type CustomValue struct {
	ID      uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	FieldID uint64 `gorm:"column:field_id;not null;uniqueIndex:idx_custom_values_field_record,priority:1"`
	// RecordID is the customer's, invoice's, quote's, payment's or
	// project's, as the field's RecordKind says.
	RecordID  uint64    `gorm:"column:record_id;not null;uniqueIndex:idx_custom_values_field_record,priority:2;index:idx_custom_values_record_id"`
	Value     string    `gorm:"column:value;type:text;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the custom_values table.
func (CustomValue) TableName() string { return "custom_values" }

// SentField is a custom field as a sent invoice or quote keeps it (SentAs):
// its name and type then, what it held (as a CustomValue keeps it), and
// whether it showed on the PDF and in the portal, so that changing the
// field, or the record's value, afterwards never changes what was sent.
type SentField struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Value    string `json:"value"`
	OnPDF    bool   `json:"on_pdf,omitempty"`
	InPortal bool   `json:"in_portal,omitempty"`
}

// Shown reports whether a customer is shown it: on the PDF, or in the
// portal and on the page its link opens.
func (f SentField) Shown() bool { return f.OnPDF || f.InPortal }

// FieldChoices are the choices a several-of-a-list value holds, in the order
// kept; a value of any other type is one choice, and nothing is none.
func FieldChoices(kind, value string) []string {
	if value == "" {
		return nil
	}
	if kind != FieldSeveralOf {
		return []string{value}
	}
	var out []string
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return []string{value}
	}
	return out
}
