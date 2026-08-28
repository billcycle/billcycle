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
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"unicode/utf8"

	"github.com/billcycle/billcycle/utils"
)

// kindField is one kind of record a file holds: its name, and where its
// records are in a File.
type kindField struct {
	name  string
	index int
}

// kinds are the kinds of record a file holds, worked out once from File's
// fields.
var kinds = func() []kindField {
	var out []kindField
	t := reflect.TypeFor[File]()
	for i := range t.NumField() {
		if k := t.Field(i).Tag.Get("kind"); k != "" {
			out = append(out, kindField{k, i})
		}
	}
	return out
}()

// Kinds are the kinds of record this BillCycle reads, by the names the
// manifest counts them by, in the order a file is read and written in.
func Kinds() []string {
	out := make([]string, len(kinds))
	for i, k := range kinds {
		out[i] = k.name
	}
	return out
}

// Member is the name of the member that holds kind's records:
// customers.jsonl.
func Member(kind string) string { return kind + ".jsonl" }

// records is where f holds kind's records: a slice, or the zero Value for a
// kind this BillCycle does not read.
func (f *File) records(kind string) reflect.Value {
	i := slices.IndexFunc(kinds, func(k kindField) bool { return k.name == kind })
	if i < 0 {
		return reflect.Value{}
	}
	return reflect.ValueOf(f).Elem().Field(kinds[i].index)
}

// Len is how many records of kind f holds.
func (f *File) Len(kind string) int {
	v := f.records(kind)
	if !v.IsValid() {
		return 0
	}
	return v.Len()
}

// Drop takes kind's records out of f, as when the kind is left out of an
// import.
func (f *File) Drop(kind string) {
	if v := f.records(kind); v.IsValid() {
		v.SetZero()
	}
}

// reading is one file being read: what is wrong with it so far, and the
// lines each kind's member holds, records or not.
type reading struct {
	problems Problems
	lines    map[string]int
	ids      map[string]map[string]int
}

// problem notes what is wrong at file, line and id.
func (r *reading) problem(file string, line int, id, format string, args ...any) {
	r.problems.Add(Problem{File: file, Line: line, ID: id, Text: fmt.Sprintf(format, args...)})
}

// maxUnpacked is MaxUnpacked, which a test lowers to see a file refused for
// it without making one so large.
var maxUnpacked uint64 = MaxUnpacked

// Read reads an import file, the whole of it, which is never more than
// MaxUnpacked unpacked: what it holds, and what is wrong with it, which
// stops its import. Everything is read even once something is wrong, so
// that the problems are listed together, up to MaxProblems, and what could
// be read is counted. A file this BillCycle cannot read at all, one that is
// not a ZIP, has no manifest, or is of a newer version, gives nil with its
// problem.
//
// Each line is read strictly: a field this BillCycle does not read, a value
// of the wrong type, and a required field left out are each a problem,
// naming the file, the line and the field. What each value means, as
// whether an invoice's lines add up to its total, is the import's to check,
// which knows the business's currencies and its records.
func Read(data []byte) (*File, Problems) {
	r := &reading{lines: map[string]int{}, ids: map[string]map[string]int{}}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		r.problem("", 0, "", "this is not a ZIP file, which an import file is.")
		return nil, r.problems
	}
	members, ok := r.members(z)
	if !ok {
		return nil, r.problems
	}
	f := &File{}
	if !r.manifest(members[ManifestName], &f.Manifest) {
		return nil, r.problems
	}
	for _, kind := range Kinds() {
		if zf, ok := members[Member(kind)]; ok {
			r.kind(zf, kind, f.records(kind))
		}
	}
	r.counts(f)
	r.totals(f)
	r.refs(f)
	return f, r.problems
}

// members are z's members by name, once each is known to be one a file
// holds, given once; false when the file holds no manifest, or comes to
// more than MaxUnpacked, as its directory says, which there is no point
// reading further.
func (r *reading) members(z *zip.Reader) (map[string]*zip.File, bool) {
	known := []string{ManifestName}
	for _, k := range Kinds() {
		known = append(known, Member(k))
	}
	out := map[string]*zip.File{}
	var size uint64
	for _, zf := range z.File {
		switch _, twice := out[zf.Name]; {
		case twice:
			r.problem(zf.Name, 0, "", "the file holds it twice.")
		case !slices.Contains(known, zf.Name):
			r.problem(zf.Name, 0, "", "this is not part of an import file this BillCycle reads.")
		default:
			out[zf.Name] = zf
		}
		size += zf.UncompressedSize64
	}
	if size > maxUnpacked {
		r.problem("", 0, "", "the file comes to more than %d MB unpacked, the most an import file may.", MaxUnpacked>>20)
		return nil, false
	}
	if out[ManifestName] == nil {
		r.problem("", 0, "", "the file holds no %s, which says what it is.", ManifestName)
		return nil, false
	}
	return out, true
}

// manifest reads the manifest into m; false when it cannot be read, or the
// file is not one this BillCycle reads, by its format or its version, as
// nothing else in it can then be read either. It is a line's size at most.
func (r *reading) manifest(zf *zip.File, m *Manifest) bool {
	rc, err := zf.Open()
	if err != nil {
		r.problem(ManifestName, 0, "", "it cannot be unpacked: %v.", err)
		return false
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, MaxLine+1))
	switch {
	case err != nil:
		r.problem(ManifestName, 0, "", "it cannot be unpacked: %v.", err)
		return false
	case len(data) > MaxLine:
		r.problem(ManifestName, 0, "", "it is longer than %d MB, the most a manifest may be.", MaxLine>>20)
		return false
	case !utf8.Valid(data):
		r.problem(ManifestName, 0, "", "it is not text in UTF-8.")
		return false
	case !json.Valid(data):
		r.problem(ManifestName, 0, "", "it is not JSON.")
		return false
	}
	var d decoder
	d.object(data, reflect.ValueOf(m).Elem(), "")
	switch {
	case m.Format != Format && m.Format != "":
		r.problem(ManifestName, 0, "", "its format is %q, and an import file's is %q.", m.Format, Format)
		return false
	case m.Version > Version:
		r.problem(ManifestName, 0, "", "this file is version %d, and this BillCycle reads up to version %d. "+
			"Update BillCycle, then import it.", m.Version, Version)
		return false
	case m.Version < 1 && !slices.Contains(d.wrong, "version is missing"):
		d.note("version is %d, and an import file's versions start at 1", m.Version)
	}
	for _, w := range d.wrong {
		r.problem(ManifestName, 0, "", "%s.", w)
	}
	return true
}

// kind reads zf, the member holding kind's records, a line at a time, into
// records, the slice of a File that holds them. What it comes to was
// checked with the rest (members): archive/zip refuses to unpack more than
// a member's directory entry gives.
func (r *reading) kind(zf *zip.File, kind string, records reflect.Value) {
	rc, err := zf.Open()
	if err != nil {
		r.problem(zf.Name, 0, "", "it cannot be unpacked: %v.", err)
		return
	}
	defer func() { _ = rc.Close() }()
	in := bufio.NewReaderSize(rc, 64<<10)
	ids := map[string]int{}
	r.ids[kind] = ids
	for n := 1; ; n++ {
		line, long, err := readLine(in)
		switch {
		case long:
			r.lines[kind]++
			r.problem(zf.Name, n, "", "the line is longer than %d MB, the most a line may be.", MaxLine>>20)
		case len(bytes.TrimSpace(line)) > 0:
			r.lines[kind]++
			r.record(zf.Name, n, line, records, ids)
		}
		switch {
		case errors.Is(err, io.EOF):
			return
		case err != nil:
			r.problem(zf.Name, n, "", "it cannot be unpacked: %v.", err)
			return
		}
	}
}

// readLine is the next line of in without its end, and whether it was
// longer than MaxLine, which is then passed over; io.EOF after the last.
func readLine(in *bufio.Reader) ([]byte, bool, error) {
	var line []byte
	for {
		part, err := in.ReadSlice('\n')
		if len(line)+len(part) > MaxLine+1 {
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = in.ReadSlice('\n')
			}
			return nil, true, err
		}
		line = append(line, part...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return bytes.TrimSuffix(line, []byte("\n")), false, err
		}
	}
}

// record reads line n of file, one record, and keeps it in records, even
// when something is wrong with it, so that it is counted and what names it
// finds it; ids are the ids of those before it, by their lines.
func (r *reading) record(file string, n int, line []byte, records reflect.Value, ids map[string]int) {
	if n == 1 && bytes.HasPrefix(line, []byte("\xef\xbb\xbf")) {
		r.problem(file, n, "", "the file starts with a byte order mark, which an import file never has.")
		return
	}
	switch {
	case !utf8.Valid(line):
		r.problem(file, n, "", "the line is not text in UTF-8.")
		return
	case !json.Valid(line):
		r.problem(file, n, "", "the line is not JSON.")
		return
	}
	rec := reflect.New(records.Type().Elem()).Elem()
	var d decoder
	d.object(line, rec, "")
	rec.FieldByName("At").SetInt(int64(n))
	id := rec.FieldByName("ID").String()
	for _, w := range d.wrong {
		r.problem(file, n, id, "%s.", w)
	}
	if id != "" {
		if before, twice := ids[id]; twice {
			r.problem(file, n, id, "line %d has the same id.", before)
		} else {
			ids[id] = n
		}
	}
	records.Set(reflect.Append(records, rec))
}

// counts holds the manifest's counts to the lines each member holds: every
// kind the file holds is counted, and every kind counted is one this
// BillCycle reads.
func (r *reading) counts(f *File) {
	for _, kind := range slices.Sorted(maps.Keys(f.Manifest.Counts)) {
		n := f.Manifest.Counts[kind]
		if !slices.Contains(Kinds(), kind) {
			r.problem(ManifestName, 0, "", "counts names %s, which this BillCycle does not read.", kind)
			continue
		}
		if n != r.lines[kind] {
			r.problem(ManifestName, 0, "", "counts gives %d %s, and %s holds %d.", n, kind, Member(kind), r.lines[kind])
		}
	}
	for _, kind := range Kinds() {
		if _, counted := f.Manifest.Counts[kind]; !counted && r.lines[kind] > 0 && f.Manifest.Counts != nil {
			r.problem(ManifestName, 0, "", "counts does not give the %s, and %s holds %d.", kind, Member(kind),
				r.lines[kind])
		}
	}
}

// totals checks the manifest's totals as values: each by a currency
// BillCycle bills in, and each amount one of that currency. Whether they
// are right is known once the import has written the records.
func (r *reading) totals(f *File) {
	amounts := func(kind, currency string, named map[string]Money) {
		if !utils.IsCurrency(currency) {
			r.problem(ManifestName, 0, "", "totals.%s.%s is not a currency BillCycle bills in.", kind, currency)
			return
		}
		for _, name := range slices.Sorted(maps.Keys(named)) {
			// One left out is missing, which the manifest's problems say.
			if _, ok := named[name].Minor(currency); !ok && named[name] != "" {
				r.problem(ManifestName, 0, "", "totals.%s.%s.%s has more places than %s has.", kind, currency, name,
					currency)
			}
		}
	}
	for _, c := range slices.Sorted(maps.Keys(f.Manifest.Totals.Invoices)) {
		t := f.Manifest.Totals.Invoices[c]
		amounts("invoices", c, map[string]Money{"total": t.Total, "outstanding": t.Outstanding})
	}
	for _, c := range slices.Sorted(maps.Keys(f.Manifest.Totals.Payments)) {
		t := f.Manifest.Totals.Payments[c]
		amounts("payments", c, map[string]Money{"amount": t.Amount, "unapplied": t.Unapplied})
	}
	for _, c := range slices.Sorted(maps.Keys(f.Manifest.Totals.CreditNotes)) {
		t := f.Manifest.Totals.CreditNotes[c]
		amounts("credit_notes", c, map[string]Money{"total": t.Total, "unused": t.Unused})
	}
	for _, c := range slices.Sorted(maps.Keys(f.Manifest.Totals.Refunds)) {
		amounts("refunds", c, map[string]Money{"amount": f.Manifest.Totals.Refunds[c].Amount})
	}
	for _, c := range slices.Sorted(maps.Keys(f.Manifest.Totals.Quotes)) {
		amounts("quotes", c, map[string]Money{"total": f.Manifest.Totals.Quotes[c].Total})
	}
	for _, c := range slices.Sorted(maps.Keys(f.Manifest.Totals.Subscriptions)) {
		amounts("subscriptions", c, map[string]Money{"amount": f.Manifest.Totals.Subscriptions[c].Amount})
	}
}

// refs finds each ref's record: a ref to no record of its kind is a
// problem.
func (r *reading) refs(f *File) {
	for _, kind := range Kinds() {
		records := f.records(kind)
		for i := range records.Len() {
			rec := records.Index(i)
			id := rec.FieldByName("ID").String()
			line := int(rec.FieldByName("At").Int())
			r.refsIn(rec, "", func(path, named, ref string) {
				if _, ok := r.ids[named][ref]; !ok {
					r.problem(Member(kind), line, id, "%s names %s, which %s does not hold.", path, ref, Member(named))
				}
			})
		}
	}
}

// refsIn calls found with every ref v holds, by its path, the kind it
// names and its value, in v's parts too, the custom fields its fields name
// among them.
func (r *reading) refsIn(v reflect.Value, path string, found func(path, kind, ref string)) {
	for _, f := range fieldsOf(v.Type()) {
		fv := v.FieldByIndex(f.index)
		name := at(path, f.name)
		switch {
		case f.ref != "" && fv.String() != "":
			found(name, f.ref, fv.String())
		case f.kind == "fields":
			// What a record holds in custom fields names each field by its
			// id.
			for _, id := range slices.Sorted(maps.Keys(fv.Interface().(Fields))) {
				found(name, "custom_fields", id)
			}
		case f.kind == "list":
			for i := range fv.Len() {
				r.refsIn(fv.Index(i), fmt.Sprintf("%s[%d]", name, i+1), found)
			}
		case f.kind == "object" && fv.Kind() == reflect.Struct:
			r.refsIn(fv, name, found)
		case f.kind == "object" && fv.Kind() == reflect.Pointer && !fv.IsNil():
			r.refsIn(fv.Elem(), name, found)
		}
	}
}
