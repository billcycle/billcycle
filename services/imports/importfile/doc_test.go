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

package importfile_test

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/imports/importfile"
)

// documented are the types the documentation has a table for, by the name
// its marker gives them.
var documented = map[string]any{
	"Manifest": importfile.Manifest{}, "Totals": importfile.Totals{},
	"InvoiceTotals": importfile.InvoiceTotals{}, "PaymentTotals": importfile.PaymentTotals{},
	"Customer": importfile.Customer{}, "Contact": importfile.Contact{}, "Person": importfile.Person{},
	"Address": importfile.Address{}, "Note": importfile.Note{}, "Product": importfile.Product{},
	"TaxRate": importfile.TaxRate{}, "Invoice": importfile.Invoice{}, "Line": importfile.Line{},
	"Tax": importfile.Tax{}, "LateFeeRule": importfile.LateFeeRule{}, "LateFee": importfile.LateFee{},
	"LateFeeTax": importfile.LateFeeTax{}, "Payment": importfile.Payment{}, "Allocation": importfile.Allocation{},
	"QuoteTotals": importfile.QuoteTotals{}, "Quote": importfile.Quote{}, "QuoteLine": importfile.QuoteLine{},
	"Decision": importfile.Decision{}, "CreditNoteTotals": importfile.CreditNoteTotals{},
	"CreditNote": importfile.CreditNote{}, "CreditNoteAllocation": importfile.CreditNoteAllocation{},
	"RefundTotals": importfile.RefundTotals{}, "Refund": importfile.Refund{},
	"RefundAllocation": importfile.RefundAllocation{}, "SubscriptionTotals": importfile.SubscriptionTotals{},
	"Subscription": importfile.Subscription{}, "SubscriptionLine": importfile.SubscriptionLine{},
	"CustomField": importfile.CustomField{}, "Project": importfile.Project{}, "Task": importfile.Task{},
	"Milestone": importfile.Milestone{}, "TimeTotals": importfile.TimeTotals{},
	"TimeEntry": importfile.TimeEntry{},
}

// row is a row of a table of fields in the documentation.
type row struct{ field, kind, required, holds string }

// tables are the documentation's tables of fields, by the type each
// marker names.
func tables(t *testing.T) map[string][]row {
	t.Helper()
	data, err := os.ReadFile("../../../docs/import-file.md")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]row{}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		name, ok := strings.CutPrefix(line, "<!-- importfile: ")
		if !ok {
			continue
		}
		name = strings.TrimSuffix(name, " -->")
		if _, twice := out[name]; twice {
			t.Errorf("%s has two tables", name)
		}
		if i+2 >= len(lines) || lines[i+1] != "| Field | Type | Required | What it holds |" {
			t.Fatalf("%s's marker is not above a table of fields", name)
		}
		out[name] = []row{}
		for _, l := range lines[i+3:] {
			if !strings.HasPrefix(l, "|") {
				break
			}
			cells := strings.Split(strings.Trim(l, "|"), " | ")
			if len(cells) != 4 {
				t.Fatalf("%s: a row of %d cells: %s", name, len(cells), l)
			}
			for j := range cells {
				cells[j] = strings.TrimSpace(cells[j])
			}
			out[name] = append(out[name], row{strings.Trim(cells[0], "`"), cells[1], cells[2], cells[3]})
		}
	}
	return out
}

// reachable are the struct types a file's records are made of, from t's
// fields down.
func reachable(t reflect.Type, seen map[reflect.Type]bool) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] {
		return
	}
	seen[t] = true
	for i := range t.NumField() {
		if f := t.Field(i); !f.Anonymous {
			reachable(f.Type, seen)
		}
	}
}

func TestTheDocumentationAndTheTypesAgree(t *testing.T) {
	docs := tables(t)
	seen := map[reflect.Type]bool{}
	reachable(reflect.TypeFor[importfile.File](), seen)
	delete(seen, reflect.TypeFor[importfile.File]())
	for typ := range seen {
		if _, ok := documented[typ.Name()]; !ok {
			t.Errorf("%s is read and has no table in the documentation", typ.Name())
		}
	}
	for name, v := range documented {
		if !seen[reflect.TypeOf(v)] {
			t.Errorf("%s is documented and is not part of a file", name)
		}
		rows, ok := docs[name]
		if !ok {
			t.Errorf("%s has no table in the documentation", name)
			continue
		}
		fields := importfile.FieldList(v)
		if len(rows) != len(fields) {
			t.Errorf("%s: the documentation has %d fields, the type %d", name, len(rows), len(fields))
		}
		for _, f := range fields {
			i := slices.IndexFunc(rows, func(r row) bool { return r.field == f.Name })
			if i < 0 {
				t.Errorf("%s.%s is read and not documented", name, f.Name)
				continue
			}
			r := rows[i]
			if r.kind != f.Kind {
				t.Errorf("%s.%s is documented as %q and read as %q", name, f.Name, r.kind, f.Kind)
			}
			if (r.required == "yes") != f.Required || r.required != "yes" && r.required != "no" {
				t.Errorf("%s.%s is documented as required %q, and read as required %v", name, f.Name, r.required,
					f.Required)
			}
			// What may be left out is left out when written, and what is
			// required never is.
			if f.Omits == f.Required {
				t.Errorf("%s.%s: required %v, and written with omitempty %v", name, f.Name, f.Required, f.Omits)
			}
			for _, w := range f.Words {
				if !strings.Contains(r.holds, "`"+w+"`") {
					t.Errorf("%s.%s: the documentation does not give %q", name, f.Name, w)
				}
			}
		}
		for _, r := range rows {
			if !slices.ContainsFunc(fields, func(f importfile.Field) bool { return f.Name == r.field }) {
				t.Errorf("%s.%s is documented and not read", name, r.field)
			}
		}
	}
	for name := range docs {
		if _, ok := documented[name]; !ok {
			t.Errorf("the documentation has a table for %s, which is not read", name)
		}
	}
}

func TestEveryTagIsOneReadingKnows(t *testing.T) {
	for _, v := range documented {
		importfile.FieldsOf(v)
	}
	for _, tc := range []struct {
		name string
		v    any
	}{
		{"a type there is not", struct {
			X string `json:"x" import:"colour"`
		}{}},
		{"a day in a number", struct {
			X int `json:"x" import:"day"`
		}{}},
		{"one of no words", struct {
			X string `json:"x" import:"one of"`
		}{}},
		{"a ref to a kind not read", struct {
			X string `json:"x" import:"ref(expenses)"`
		}{}},
		{"money in a string", struct {
			X string `json:"x" import:"money"`
		}{}},
		{"a list of text", struct {
			X []int `json:"x" import:"list"`
		}{}},
		{"an object in a string", struct {
			X string `json:"x" import:"object"`
		}{}},
		{"a list of text in numbers", struct {
			X []int `json:"x" import:"list of text"`
		}{}},
		{"fields in a map of numbers", struct {
			X map[string]int `json:"x" import:"fields"`
		}{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("it was taken")
				}
			}()
			importfile.FieldsOf(tc.v)
		})
	}
}
