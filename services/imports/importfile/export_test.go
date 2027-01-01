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

package importfile

import (
	"reflect"
	"testing"
)

// LowerMaxUnpacked makes the most a file may come to unpacked n bytes until
// the test ends, so that a file is refused for it without being so large.
func LowerMaxUnpacked(t *testing.T, n uint64) {
	before := maxUnpacked
	maxUnpacked = n
	t.Cleanup(func() { maxUnpacked = before })
}

// MaxAddress is the longest address an import file may give, for a test to
// hold it to the models'.
const MaxAddress = maxAddress

// FieldsOf makes the fields of v's type known, panicking as reading would
// for a tag that names no type, or one its Go field cannot hold.
func FieldsOf(v any) { fieldsOf(reflect.TypeOf(v)) }

// Field is a field as reading it knows it, for a test to hold the
// documentation to.
type Field struct {
	Name, Kind      string
	Required, Omits bool
	Words           []string
}

// FieldList are the fields of v's type, as they are read.
func FieldList(v any) []Field {
	var out []Field
	for _, f := range fieldsOf(reflect.TypeOf(v)) {
		out = append(out, Field{Name: f.name, Kind: f.kind, Required: f.required, Omits: f.omits, Words: f.words})
	}
	return out
}
