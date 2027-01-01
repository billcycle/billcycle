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

package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// field is one setting: where it lives in Values, and what it is called.
//
// The settings are found by reflection over Values, once, rather than listed
// by hand. A setting added to a section is then read, written, checked for a
// pin and recorded with nothing else to remember, and none can be half-added.
type field struct {
	section string
	name    string
	whole   string
	typ     reflect.Type
	index   []int
	// required is a setting that can be changed but never emptied (Values).
	required bool
	// secret is a setting sealed in the table that never leaves the server
	// (Values).
	secret bool
	// recent is a setting changed only with the password typed lately
	// (Values).
	recent bool
}

// fields is every setting, in the order Values declares them. It is derived
// from types, not state: nothing ever changes it.
var fields = listFields(reflect.TypeFor[Values]())

// kinds are the types a setting may have, each with the word the API uses
// for it, so the interface knows which control to draw.
var kinds = map[reflect.Type]string{
	reflect.TypeFor[string]():        "text",
	reflect.TypeFor[int]():           "integer",
	reflect.TypeFor[float64]():       "number",
	reflect.TypeFor[bool]():          "boolean",
	reflect.TypeFor[time.Duration](): "duration",
}

// listFields is the settings of vt, a struct of sections as Values is.
//
// It panics at anything it would otherwise have to guess about, so a setting
// declared wrongly stops every test of this package rather than being quietly
// left out: an option it does not know among them, as one misspelt would
// otherwise be ignored.
func listFields(vt reflect.Type) []field {
	var out []field
	seen := map[string]bool{}
	for i := range vt.NumField() {
		sf := vt.Field(i)
		section := sf.Tag.Get("section")
		if section == "" || sf.Type.Kind() != reflect.Struct {
			panic(fmt.Sprintf("settings: %s is not a struct with a section tag", sf.Name))
		}
		for j := range sf.Type.NumField() {
			ff := sf.Type.Field(j)
			name, options, _ := strings.Cut(ff.Tag.Get("setting"), ",")
			whole := section + "." + name
			switch {
			case name == "" || strings.Contains(name, "."):
				panic(fmt.Sprintf("settings: %s.%s needs a setting tag that starts with its name", sf.Name, ff.Name))
			case kinds[ff.Type] == "":
				panic(fmt.Sprintf("settings: %s is a %s, which the settings table cannot hold", whole, ff.Type))
			case seen[whole]:
				panic(fmt.Sprintf("settings: there are two settings called %s", whole))
			}
			seen[whole] = true
			f := field{section: section, name: name, whole: whole, typ: ff.Type, index: []int{i, j}}
			for _, opt := range strings.Split(options, ",") {
				switch opt {
				case "":
				case "required":
					f.required = true
				case "secret":
					f.secret = true
				case "recent":
					f.recent = true
				default:
					panic(fmt.Sprintf("settings: %s has an option %q, which is not one", whole, opt))
				}
			}
			// A secret is text, and sending "" removes it, which a setting
			// that can never be emptied would refuse.
			if f.secret && (f.typ != reflect.TypeFor[string]() || f.required) {
				panic(fmt.Sprintf("settings: %s is a secret, which must be text that can be removed", whole))
			}
			out = append(out, f)
		}
	}
	return out
}

// fieldsOf is one section's settings.
func fieldsOf(section string) []field {
	var out []field
	for _, f := range fields {
		if f.section == section {
			out = append(out, f)
		}
	}
	return out
}

// isSection reports whether name is one of the sections.
func isSection(name string) bool {
	for _, s := range Sections {
		if s == name {
			return true
		}
	}
	return false
}

// findWhole is the setting whose whole name is whole.
func findWhole(whole string) (field, bool) {
	for _, f := range fields {
		if f.whole == whole {
			return f, true
		}
	}
	return field{}, false
}

// findField is the setting called name in section.
func findField(section, name string) (field, bool) {
	for _, f := range fieldsOf(section) {
		if f.name == name {
			return f, true
		}
	}
	return field{}, false
}

func (f field) of(v *Values) reflect.Value { return reflect.ValueOf(v).Elem().FieldByIndex(f.index) }

// text is the setting's value in v as the settings table keeps it.
func (f field) text(v Values) string { return toText(f.of(&v)) }

// setText sets the setting in v from the table's text.
func (f field) setText(v *Values, s string) error { return fromText(f.of(v), s) }

// setJSON sets the setting in v from what the API was sent.
func (f field) setJSON(v *Values, raw json.RawMessage) error { return fromJSON(f.of(v), raw) }

// shown is the setting's value in v as the API and the Activity page show it.
func (f field) shown(v Values) any { return shown(f.of(&v)) }

// kind is the API's word for the setting's type.
func (f field) kind() string { return kinds[f.typ] }

// copySetting copies one setting from src into dst.
func (f field) copySetting(dst *Values, src Values) { f.of(dst).Set(f.of(&src)) }

// The conversions take the value itself rather than a field, so that they can
// be tested on a type of each kind before any setting has it.

// toText is a value as the settings table keeps it. listFields has refused
// any type it does not know, so the panic is never reached.
func toText(rv reflect.Value) string {
	switch x := rv.Interface().(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case time.Duration:
		return formatDuration(x)
	}
	panic(fmt.Sprintf("settings: a %s cannot be kept in the settings table", rv.Type()))
}

// fromText sets rv from the table's text.
func fromText(rv reflect.Value, s string) error {
	switch rv.Interface().(type) {
	case string:
		rv.SetString(s)
	case int:
		n, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		rv.SetInt(int64(n))
	case float64:
		n, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		rv.SetFloat(n)
	case bool:
		b, err := strconv.ParseBool(s)
		if err != nil {
			return err
		}
		rv.SetBool(b)
	case time.Duration:
		d, err := time.ParseDuration(s)
		if err != nil {
			return err
		}
		rv.SetInt(int64(d))
	default:
		return fmt.Errorf("a %s cannot be kept in the settings table", rv.Type())
	}
	return nil
}

// errWrongType is a value of the wrong kind for its setting, sent to the API.
var errWrongType = errors.New("wrong type")

// fromJSON sets rv from what the API was sent: text for text or a length of
// time, a number, or true or false.
//
// Null is refused outright. Decoded, it would leave the value as it was
// without an error, so a client sending null for a number would set it to
// zero without ever being told.
func fromJSON(rv reflect.Value, raw json.RawMessage) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errWrongType
	}
	switch rv.Interface().(type) {
	case string:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return errWrongType
		}
		rv.SetString(s)
	case int:
		var n int
		if err := json.Unmarshal(raw, &n); err != nil {
			return errWrongType
		}
		rv.SetInt(int64(n))
	case float64:
		var n float64
		if err := json.Unmarshal(raw, &n); err != nil {
			return errWrongType
		}
		rv.SetFloat(n)
	case bool:
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return errWrongType
		}
		rv.SetBool(b)
	case time.Duration:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return errWrongType
		}
		d, err := time.ParseDuration(strings.TrimSpace(s))
		if err != nil {
			return errWrongType
		}
		rv.SetInt(int64(d))
	default:
		return errWrongType
	}
	return nil
}

// shown is a value as the API and the Activity page show it: a length of
// time as text such as "10m", everything else as itself.
func shown(rv reflect.Value) any {
	if d, ok := rv.Interface().(time.Duration); ok {
		return formatDuration(d)
	}
	return rv.Interface()
}

// formatDuration writes a length of time the way a person would: "10m",
// "1h30m", "15s", not Go's "10m0s".
func formatDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
