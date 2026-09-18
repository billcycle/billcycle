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
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/billcycle/billcycle/services/earlier/earlierpath"
	"github.com/billcycle/billcycle/utils"
)

// field is how one field of a record is read: its name in the file, its
// type as the documentation names it, whether every record gives it, the
// words a "one of" field may hold, the longest a text may be, in bytes, or
// in characters for chars N, the kind of record a ref names, where it is in
// its Go type, and whether its json tag leaves it out when it holds
// nothing.
type field struct {
	name     string
	kind     string
	required bool
	words    []string
	limit    int
	chars    bool
	ref      string
	index    []int
	omits    bool
}

// The longest an id, a username and an email address may be.
const (
	// maxID is an id's, and a ref's, which names one.
	maxID = 64
	// maxUser is the longest a username is (models.Staff.Username).
	maxUser = 64
	// maxAddress is the longest an address mail can still be delivered to
	// is (models.MaxToAddress), which a test holds the same. It is written
	// here rather than read from the models, as nothing this package is
	// built from may reach the database.
	maxAddress = 254
)

// MaxPaths is the most paths a list of them holds: the addresses an
// invoice or a quote was sent at, as a system may have moved them over the
// years.
const MaxPaths = 5

// fieldsCache keeps each type's fields once worked out, as reflection on
// every line of a large file would cost.
var fieldsCache sync.Map

// fieldsOf are the fields of t, a struct type, read from its tags, with
// those of a struct it embeds among them, as encoding/json writes them. A
// tag that names no type this package reads, or a type its Go field cannot
// hold, is a mistake in this package, and panics: a test reads every type.
func fieldsOf(t reflect.Type) []field {
	if fs, ok := fieldsCache.Load(t); ok {
		return fs.([]field)
	}
	var out []field
	for i := range t.NumField() {
		sf := t.Field(i)
		name, opts, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if sf.Anonymous {
			for _, f := range fieldsOf(sf.Type) {
				f.index = append([]int{i}, f.index...)
				out = append(out, f)
			}
			continue
		}
		kind, flags, _ := strings.Cut(sf.Tag.Get("import"), ",")
		f := field{
			name: name, kind: kind, required: flags == "required", words: strings.Fields(sf.Tag.Get("words")),
			index: []int{i}, omits: opts == "omitempty",
		}
		// A text BillCycle counts in characters, as it counts what its
		// pages take for it, is counted so here, so that whatever it kept
		// is read back; every other in bytes.
		if n, ok := strings.CutPrefix(kind, "text "); ok {
			f.limit, _ = strconv.Atoi(n)
		}
		if n, ok := strings.CutPrefix(kind, "chars "); ok {
			f.limit, _ = strconv.Atoi(n)
			f.chars = true
		}
		if k, ok := strings.CutPrefix(kind, "ref("); ok {
			f.ref = strings.TrimSuffix(k, ")")
		}
		if why := mismatch(f, sf.Type); why != "" {
			panic(fmt.Sprintf("importfile: %s.%s: %s", t.Name(), sf.Name, why))
		}
		out = append(out, f)
	}
	fieldsCache.Store(t, out)
	return out
}

// Go types each documented type is held in.
var (
	stringType = reflect.TypeFor[string]()
	moneyType  = reflect.TypeFor[Money]()
	qtyType    = reflect.TypeFor[Qty]()
	pctType    = reflect.TypeFor[Pct]()
)

// mismatch says why f's documented type cannot be held in t, or "" when it
// can.
func mismatch(f field, t reflect.Type) string {
	want := func(ok bool) string {
		if ok {
			return ""
		}
		return fmt.Sprintf("%q cannot be held in %s", f.kind, t)
	}
	switch {
	case f.kind == "id", f.kind == "email", f.kind == "day", f.kind == "instant", f.kind == "user":
		return want(t == stringType)
	case f.kind == "one of":
		return want(t == stringType && len(f.words) > 0)
	case f.limit > 0:
		return want(t == stringType)
	case f.ref != "":
		return want(t == stringType && slices.Contains(Kinds(), f.ref))
	case f.kind == "money":
		return want(t == moneyType)
	case f.kind == "qty":
		return want(t == qtyType)
	case f.kind == "pct":
		return want(t == pctType)
	case f.kind == "int":
		return want(t.Kind() == reflect.Int)
	case f.kind == "bool":
		return want(t.Kind() == reflect.Bool)
	case f.kind == "list of email", f.kind == "list of text", f.kind == "list of path", f.kind == "list of hash":
		return want(t == reflect.TypeFor[[]string]())
	case f.kind == "fields":
		return want(t == reflect.TypeFor[Fields]())
	case f.kind == "list":
		return want(t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Struct)
	case f.kind == "object":
		return want(t.Kind() == reflect.Struct || t.Kind() == reflect.Pointer && t.Elem().Kind() == reflect.Struct ||
			t.Kind() == reflect.Map && t.Key().Kind() == reflect.String &&
				(t.Elem().Kind() == reflect.Int || t.Elem().Kind() == reflect.Struct))
	}
	return fmt.Sprintf("there is no type %q", f.kind)
}

// decoder reads one line's record, noting what is wrong with it, each as
// the end of a sentence that names the field.
type decoder struct {
	wrong []string
}

// note notes what is wrong.
func (d *decoder) note(format string, args ...any) {
	d.wrong = append(d.wrong, fmt.Sprintf(format, args...))
}

// member is one of a JSON object's names, with its value as it was written.
type member struct {
	name string
	raw  json.RawMessage
}

// members are the members of raw, a JSON object, in the order written, or
// false when it is not one. raw is always JSON: each line, and the
// manifest, is checked whole before it is read.
func members(raw []byte) ([]member, bool) {
	if raw[0] != '{' {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	_, _ = dec.Token()
	var out []member
	for dec.More() {
		t, _ := dec.Token()
		name, _ := t.(string)
		var v json.RawMessage
		_ = dec.Decode(&v)
		out = append(out, member{name, v})
	}
	return out, true
}

// isNull reports whether raw is null, which reads as the field left out.
func isNull(raw []byte) bool { return string(raw) == "null" }

// at is the path of name within path, as a problem names a field:
// "lines[2].amount".
func at(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// object reads raw, a JSON object, into v, a struct, by its fields: every
// member must be one of them, given once, and every required field must be
// given.
func (d *decoder) object(raw []byte, v reflect.Value, path string) {
	ms, ok := members(raw)
	switch {
	case !ok && path == "":
		d.note("it should be a JSON object")
		return
	case !ok:
		d.note("%s should be an object", path)
		return
	}
	fs := fieldsOf(v.Type())
	given := map[string]bool{}
	for _, m := range ms {
		name := at(path, m.name)
		if _, twice := given[m.name]; twice {
			d.note("%s is given twice", name)
			continue
		}
		i := slices.IndexFunc(fs, func(f field) bool { return f.name == m.name })
		if i < 0 {
			given[m.name] = false
			d.note("%s is not a field this BillCycle reads", name)
			continue
		}
		given[m.name] = !isNull(m.raw)
		if given[m.name] {
			d.value(m.raw, v.FieldByIndex(fs[i].index), fs[i], name)
		}
	}
	for _, f := range fs {
		if f.required && !given[f.name] {
			d.note("%s is missing", at(path, f.name))
		}
	}
}

// value reads raw into v as f's type says.
func (d *decoder) value(raw []byte, v reflect.Value, f field, path string) {
	switch f.kind {
	case "object":
		d.objectOf(raw, v, path)
	case "list":
		items, ok := list(raw)
		if !ok {
			d.note("%s should be a list", path)
			return
		}
		if f.required && len(items) == 0 {
			d.note("%s is empty", path)
		}
		s := reflect.MakeSlice(v.Type(), len(items), len(items))
		for i, item := range items {
			d.object(item, s.Index(i), fmt.Sprintf("%s[%d]", path, i+1))
		}
		v.Set(s)
	case "list of email", "list of text":
		items, ok := list(raw)
		if !ok {
			d.note("%s should be a list", path)
			return
		}
		out := make([]string, 0, len(items))
		for i, item := range items {
			s, ok := d.texts(item, fmt.Sprintf("%s[%d]", path, i+1))
			if !ok {
				continue
			}
			if f.kind == "list of email" && !isAddress(s) {
				d.note("%s[%d] is not an email address", path, i+1)
			}
			out = append(out, s)
		}
		v.Set(reflect.ValueOf(out))
	case "list of path":
		d.paths(raw, v, path)
	case "list of hash":
		d.hashes(raw, v, path)
	case "fields":
		d.fields(raw, v, path)
	case "int":
		n, err := strconv.ParseInt(string(raw), 10, 32)
		if err != nil {
			d.note("%s should be a whole number", path)
			return
		}
		v.SetInt(n)
	case "bool":
		switch string(raw) {
		case "true", "false":
			v.SetBool(string(raw) == "true")
		default:
			d.note("%s should be true or false", path)
		}
	default:
		var s string
		if err := json.Unmarshal(raw, &s); err != nil || raw[0] != '"' {
			d.note("%s should be text", path)
			return
		}
		if why := d.text(f, s); why != "" {
			d.note("%s %s", path, why)
		}
		v.SetString(s)
	}
}

// paths reads raw, a list of paths, into v: each text that starts with
// "/", whose every "%" starts an escape, and no longer than earlierpath.MaxPath;
// MaxPaths of them at most. What is wrong is said by each path's place in
// the list, never by the path, as an earlier link's path is a credential.
func (d *decoder) paths(raw []byte, v reflect.Value, path string) {
	items, ok := list(raw)
	if !ok {
		d.note("%s should be a list", path)
		return
	}
	if len(items) > MaxPaths {
		d.note("%s holds %d paths, and %d at most are kept", path, len(items), MaxPaths)
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		at := fmt.Sprintf("%s[%d]", path, i+1)
		s, ok := d.texts(item, at)
		switch {
		case !ok:
			continue
		case !strings.HasPrefix(s, "/"):
			d.note("%s does not start with \"/\", as a path does", at)
		case len(s) > earlierpath.MaxPath:
			d.note("%s is longer than %d characters", at, earlierpath.MaxPath)
		case !earlierpath.Escaped(s):
			d.note("%s has a \"%%\" that is not followed by two hexadecimal digits", at)
		}
		out = append(out, s)
	}
	v.Set(reflect.ValueOf(out))
}

// hashes reads raw, a list of earlier links' hashes, into v: each the
// SHA-256 of a path, as BillCycle keeps it (earlierpath.Hash), in lowercase
// hexadecimal; MaxPaths of them at most. A hash opens nothing without its
// path, but each is still said by its place in the list, as a path is.
func (d *decoder) hashes(raw []byte, v reflect.Value, path string) {
	items, ok := list(raw)
	if !ok {
		d.note("%s should be a list", path)
		return
	}
	if len(items) > MaxPaths {
		d.note("%s holds %d hashes, and %d at most are kept", path, len(items), MaxPaths)
	}
	out := make([]string, 0, len(items))
	for i, item := range items {
		at := fmt.Sprintf("%s[%d]", path, i+1)
		s, ok := d.texts(item, at)
		if !ok {
			continue
		}
		if !earlierpath.IsHash(s) {
			d.note("%s is not a SHA-256 hash written as 64 lowercase hexadecimal digits", at)
		}
		out = append(out, s)
	}
	v.Set(reflect.ValueOf(out))
}

// objectOf reads raw into v, a struct, a pointer to one, or a map from
// names to whole numbers or to structs.
func (d *decoder) objectOf(raw []byte, v reflect.Value, path string) {
	switch v.Kind() {
	case reflect.Pointer:
		n := reflect.New(v.Type().Elem())
		d.object(raw, n.Elem(), path)
		v.Set(n)
	case reflect.Map:
		ms, ok := members(raw)
		if !ok {
			d.note("%s should be an object", path)
			return
		}
		m := reflect.MakeMapWithSize(v.Type(), len(ms))
		for _, mm := range ms {
			name := at(path, mm.name)
			if m.MapIndex(reflect.ValueOf(mm.name)).IsValid() {
				d.note("%s is given twice", name)
				continue
			}
			e := reflect.New(v.Type().Elem()).Elem()
			if e.Kind() == reflect.Int {
				d.value(mm.raw, e, field{kind: "int"}, name)
			} else {
				d.object(mm.raw, e, name)
			}
			m.SetMapIndex(reflect.ValueOf(mm.name), e)
		}
		v.Set(m)
	default:
		d.object(raw, v, path)
	}
}

// texts is raw as text, noting at path when it is not text.
func (d *decoder) texts(raw []byte, path string) (string, bool) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil || raw[0] != '"' {
		d.note("%s should be text", path)
		return "", false
	}
	return s, true
}

// fields reads raw, a JSON object, into v, a record's Fields: each member a
// field's id, given once, with text, true or false, or a list of text. Which
// of them a field takes is the import's to check, which knows the field;
// null is the field left out, as it is anywhere.
func (d *decoder) fields(raw []byte, v reflect.Value, path string) {
	ms, ok := members(raw)
	if !ok {
		d.note("%s should be an object", path)
		return
	}
	out := Fields{}
	given := map[string]bool{}
	for _, m := range ms {
		name := at(path, m.name)
		if given[m.name] {
			d.note("%s is given twice", name)
			continue
		}
		given[m.name] = true
		switch m.raw[0] {
		case 'n':
			// null holds nothing, as a field left out does.
		case '"':
			out[m.name], _ = d.texts(m.raw, name)
		case 't', 'f':
			out[m.name] = m.raw[0] == 't'
		case '[':
			items, _ := list(m.raw)
			texts := make([]string, 0, len(items))
			for i, item := range items {
				if s, ok := d.texts(item, fmt.Sprintf("%s[%d]", name, i+1)); ok {
					texts = append(texts, s)
				}
			}
			out[m.name] = texts
		default:
			d.note("%s should be text, true or false, or a list of text", name)
		}
	}
	v.Set(reflect.ValueOf(out))
}

// list are the items of raw, a JSON array, or false when it is not one.
func list(raw []byte) ([]json.RawMessage, bool) {
	var items []json.RawMessage
	if raw[0] != '[' || json.Unmarshal(raw, &items) != nil {
		return nil, false
	}
	return items, true
}

// text says what is wrong with s, read for f, as the end of a sentence
// after the field's name, or "" when nothing is.
func (d *decoder) text(f field, s string) string {
	switch {
	case f.required && strings.TrimSpace(s) == "":
		return "is empty"
	case f.limit > 0 && f.length(s) > f.limit:
		return fmt.Sprintf("is longer than %d characters", f.limit)
	}
	switch f.kind {
	case "id":
		if strings.TrimSpace(s) == "" || len(s) > maxID {
			return fmt.Sprintf("should be from 1 to %d characters", maxID)
		}
	case "user":
		if len(s) > maxUser {
			return fmt.Sprintf("is longer than %d characters", maxUser)
		}
	case "email":
		if !isAddress(s) {
			return "is not an email address"
		}
	case "day":
		if !IsDay(s) {
			return "is not a day written as 2026-12-04"
		}
	case "instant":
		if _, ok := Instant(s); !ok {
			return "is not a time written as 2026-12-04T10:15:00-05:00"
		}
	case "money":
		if _, _, _, ok := decimal(s, true); !ok {
			return "is not an amount written as 1234.50"
		}
	case "qty":
		if _, ok := Qty(s).Thousandths(); !ok {
			return "is not a quantity written as 1.5, with 3 places at most"
		}
	case "pct":
		if _, ok := Pct(s).Thousandths(); !ok {
			return "is not a percentage from 0 to 100 written as 6.25, with 3 places at most"
		}
	case "one of":
		if !slices.Contains(f.words, s) {
			return fmt.Sprintf("is %q, which is not one of %s", s, strings.Join(f.words, ", "))
		}
	}
	if f.ref != "" && (s == "" || len(s) > maxID) {
		return fmt.Sprintf("should be from 1 to %d characters", maxID)
	}
	return ""
}

// length is how long s is as f counts it: in characters for chars N, and
// in bytes otherwise.
func (f field) length(s string) int {
	if f.chars {
		return utf8.RuneCountInString(s)
	}
	return len(s)
}

// isAddress reports whether s is an email address mail can be delivered
// to, as BillCycle keeps one.
func isAddress(s string) bool {
	return utils.IsEmailAddress(s) && len(s) <= maxAddress
}
