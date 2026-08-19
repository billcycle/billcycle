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
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
)

// maxExamples is how many examples a warning names; the rest are counted.
const maxExamples = 10

// Warning is one thing worth knowing before an import, which does not stop
// it: what it is, by its code, which the page and the command each word;
// how many records it is about; what its words need besides; and up to
// maxExamples of the records, each by what its words need, with how many
// more there are.
type Warning struct {
	Code     string              `json:"code"`
	Count    int                 `json:"count"`
	Values   map[string]string   `json:"values,omitempty"`
	Examples []map[string]string `json:"examples,omitempty"`
	More     int                 `json:"more,omitempty"`
}

// The warnings an import gives, by code.
const (
	// WarnUsers are usernames not on Team, whose records come across as the
	// importing Admin's (Values: name). Each example is a username.
	WarnUsers = "users"
	// WarnOptOuts are reminder opt-outs, which come across as they are.
	WarnOptOuts = "opt_outs"
	// WarnEnglish says each customer is in English, as all are.
	WarnEnglish = "english"
	// WarnNotEnglish are customers in another language, who come across in
	// English. Each example is a customer's name and language.
	WarnNotEnglish = "not_english"
	// WarnPersonNames are people named otherwise under another customer,
	// who keep their first name. Each example is their email, the name
	// kept and the other.
	WarnPersonNames = "person_names"
	// WarnTaxExempt are exempt customers, whose certificates' copies do not
	// come across.
	WarnTaxExempt = "tax_exempt"
	// WarnUnlinked are records that named one of a kind left out (Values:
	// link), which come across without it.
	WarnUnlinked = "unlinked"
)

// work is one import worked out from a batch: what each record becomes,
// checked in memory, then written in a transaction.
type work struct {
	s *Service
	// importID is the import's own, which the rows it wrote are noted
	// under.
	importID uint64
	by       audit.Actor
	v        settings.Values
	now      time.Time
	today    string
	batch    *Batch
	file     *importfile.File

	problems Problems
	warnings []*Warning

	// team is staff by username, and unknown the usernames that are not on
	// Team, in the order the file names them.
	team    map[string]member
	unknown []string

	customers []*customer
	products  []*product
	rates     map[string]rate

	// ids are the IDs the records were written with, by kind and the
	// file's id.
	ids map[string]map[string]uint64
	// wrote are the rows the import wrote, by table, in the order written.
	wrote map[string][]written
	// before is the highest ID each table the import writes had before it.
	before map[string]uint64
}

// newWork starts working out the import of b, by the importing Admin, at
// the service's now, as the settings stand.
func (s *Service) newWork(b *Batch, by audit.Actor) *work {
	now := s.now()
	v := s.settings.Current()
	return &work{
		s: s, by: by, v: v, now: now, today: now.In(zoneOf(v)).Format(time.DateOnly), batch: b, file: b.File,
		ids: map[string]map[string]uint64{}, wrote: map[string][]written{},
	}
}

// zoneOf is where the business is, as Settings › General says, or UTC when
// it names no zone this server knows.
func zoneOf(v settings.Values) *time.Location {
	loc, err := time.LoadLocation(v.General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// problem notes what is wrong with the record of kind at line, with id.
func (w *work) problem(kind string, line int, id, format string, args ...any) {
	w.problems.Add(Problem{File: importfile.Member(kind), Line: line, ID: id, Text: fmt.Sprintf(format, args...)})
}

// warn is the warning with code, added the first time it is asked for, in
// the order the warnings are first given.
func (w *work) warn(code string) *Warning {
	for _, x := range w.warnings {
		if x.Code == code {
			return x
		}
	}
	x := &Warning{Code: code}
	w.warnings = append(w.warnings, x)
	return x
}

// example counts one more record x is about, keeping it as an example while
// fewer than maxExamples are kept.
func (x *Warning) example(values map[string]string) {
	x.Count++
	if len(x.Examples) < maxExamples {
		x.Examples = append(x.Examples, values)
		return
	}
	x.More++
}

// check works out what each record becomes, as far as that can be done in
// memory, and notes what stops the import: everything but what needs the
// rows written, as the IDs, which write does.
func (w *work) check(ctx context.Context) error {
	if err := w.readTeam(ctx); err != nil {
		return err
	}
	w.checkProducts()
	w.checkRates()
	w.checkCustomers()
	for _, link := range slices.Sorted(maps.Keys(w.batch.Unlinked)) {
		w.warnings = append(w.warnings, &Warning{
			Code: WarnUnlinked, Count: w.batch.Unlinked[link], Values: map[string]string{"link": link},
		})
	}
	w.warnUnknown()
	return nil
}

// write writes what check worked out through tx, the import's transaction,
// in the order records name each other, and notes each row it wrote.
func (w *work) write(ctx context.Context, tx *gorm.DB) error {
	if err := w.readBefore(ctx, tx); err != nil {
		return err
	}
	if err := w.writeProducts(ctx, tx); err != nil {
		return err
	}
	if err := w.writeCustomers(ctx, tx); err != nil {
		return err
	}
	return w.keepRows(ctx, tx)
}

// written is a row the import wrote: its ID, and the id of the file's record
// it was written for, empty for a row that is part of another.
type written struct {
	id     uint64
	fileID string
}

// noteRow notes a row of table written with id for the file's record fileID.
func (w *work) noteRow(table string, id uint64, fileID string) {
	w.wrote[table] = append(w.wrote[table], written{id, fileID})
}

// setID notes the ID the record of kind with the file's id was written with.
func (w *work) setID(kind, id string, rowID uint64) {
	if w.ids[kind] == nil {
		w.ids[kind] = map[string]uint64{}
	}
	w.ids[kind][id] = rowID
}

// oneLine is s as a line of text is kept: its runs of spaces one, and none
// at either end.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// instant is s, an instant the reader has checked, in UTC; or, when s is
// empty, or.
func instant(s string, or time.Time) time.Time {
	if s == "" {
		return or
	}
	at, _ := importfile.Instant(s)
	return at.UTC()
}

// instantOrNil is s, an instant the reader has checked, in UTC, or nil when
// s is empty.
func instantOrNil(s string) *time.Time {
	if s == "" {
		return nil
	}
	at := instant(s, time.Time{})
	return &at
}
