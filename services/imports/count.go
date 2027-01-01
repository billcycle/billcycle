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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/settings"
)

// Found is what counting an upload found, which the counts step shows:
// each kind of record it holds. For a CSV file, it is its one kind, and
// its columns, each with where its name says it goes, among BillCycle's
// fields and the custom fields on its records (Fields).
type Found struct {
	Kinds   []FoundKind   `json:"kinds"`
	Columns []FoundColumn `json:"columns,omitempty"`
	Fields  []FoundField  `json:"fields,omitempty"`
}

// FoundKind is one kind of record an upload holds: how many, the kinds it
// cannot come without, for invoices the first and last numbers kept, for
// invoices and quotes how many carry earlier links, and for customers how
// many of their people had a login, whom the import can invite.
type FoundKind struct {
	Kind   string   `json:"kind"`
	Count  int      `json:"count"`
	Needs  []string `json:"needs,omitempty"`
	First  string   `json:"first,omitempty"`
	Last   string   `json:"last,omitempty"`
	Linked int      `json:"linked,omitempty"`
	Logins int      `json:"logins,omitempty"`
}

// Result is what stopped a step of an import, or what its dry run or its
// import came to.
type Result struct {
	// Problems are what stop the import, none when nothing does.
	Problems Problems `json:"problems"`
	// Warnings are what is worth knowing before importing, and Open what
	// the open invoices come to once imported, by currency.
	Warnings []*Warning `json:"warnings,omitempty"`
	Open     []Open     `json:"open,omitempty"`
	// Brought is what the import brings, kind by kind.
	Brought []Brought `json:"brought,omitempty"`
	// Invited are the people who had a login that the import invited to
	// the portal as it ended, and NotInvited those it could not, as their
	// invitations failed: none went, and the import stands.
	Invited    int `json:"invited,omitempty"`
	NotInvited int `json:"not_invited,omitempty"`
	// Updated, Unchanged and Skipped count the rows of a CSV file whose
	// records BillCycle holds already: those the row changes, those that
	// hold what the row says already, and those left as they are, as
	// chosen (Choices.Existing).
	Updated   int `json:"updated,omitempty"`
	Unchanged int `json:"unchanged,omitempty"`
	Skipped   int `json:"skipped,omitempty"`
}

// Brought is how many records of a kind an import brings.
type Brought struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// sources are the sources an import can read, by name.
var sources = map[string]Source{models.ImportSourceFile: FileSource(), models.ImportSourceCSV: CSVSource()}

// Count reads the upload of the import with id and counts what it holds,
// which the counts step shows, or keeps the problems that stop its import
// when it cannot be read. An import that is no longer counting, given up
// or counted already, is let be.
func (s *Service) Count(ctx context.Context, id uint64) error {
	var imp models.Import
	if err := s.db.WithContext(ctx).Take(&imp, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apierr.NotFound("There is no import %d.", id)
		}
		return fmt.Errorf("read the import: %w", err)
	}
	if imp.Status != models.ImportCounting {
		return nil
	}
	data, err := s.File(ctx, id)
	if err != nil {
		return err
	}
	batch, ps, err := sources[imp.Source].Read(ctx, Staged{Name: imp.FileName, Data: data, Holds: imp.Holds},
		Choices{})
	if err != nil {
		return err
	}
	cols := map[string]any{"updated_at": s.now()}
	switch {
	case ps.Count() > 0:
		cols["status"], cols["result"] = models.ImportProblems, jsonOf(Result{Problems: ps})
	case batch.CSV != nil:
		f, err := s.csvFound(ctx, batch.CSV)
		if err != nil {
			return err
		}
		cols["status"], cols["found"] = models.ImportCounted, jsonOf(f)
	default:
		m := batch.File.Manifest
		cols["status"], cols["found"] = models.ImportCounted, jsonOf(found(batch.File, s.settings.Current().Invoicing))
		cols["written_by"], cols["written_at"] = m.WrittenBy, writtenAt(m)
	}
	if err := s.db.WithContext(ctx).Model(&models.Import{}).Where("id = ? AND status = ?", id, models.ImportCounting).
		Updates(cols).Error; err != nil {
		return fmt.Errorf("keep what was counted: %w", err)
	}
	s.log.Info("import file counted", "import", id, "status", cols["status"], "problems", ps.Count())
	return nil
}

// shown are the kinds of record a file holds, in the order the page lists
// them: the customers, then the documents and the money, then what the
// documents are made of, as the page is drawn, and after them the kinds it
// does not draw. It holds every kind importfile reads, once.
var shown = []string{
	"customers", "invoices", "payments", "quotes", "subscriptions", "products", "tax_rates", "projects",
	"custom_fields", "credit_notes", "refunds", "time_entries",
}

// found is what f holds, kind by kind, in the order the page lists them,
// its invoice numbers read as in says invoices are numbered.
func found(f *importfile.File, in settings.Invoicing) Found {
	out := Found{Kinds: []FoundKind{}}
	linked := map[string]int{}
	for _, d := range carryingLinks(f) {
		linked[d.kind]++
	}
	for _, kind := range shown {
		if f.Len(kind) == 0 {
			continue
		}
		k := FoundKind{Kind: kind, Count: f.Len(kind), Needs: Needs(f, kind), Linked: linked[kind]}
		switch kind {
		case "invoices":
			k.First, k.Last = firstAndLast(f.Invoices, in.InvoiceFormat, in.InvoiceDigits)
		case "customers":
			k.Logins = len(toInvite(f))
		}
		out.Kinds = append(out.Kinds, k)
	}
	return out
}

// firstAndLast are the first and last numbers the invoices hold: of those
// that fit form at digits, by year and place, or else the lowest and
// highest in natural order (natural); empty when none is numbered.
func firstAndLast(invoices []importfile.Invoice, form string, digits int) (string, string) {
	var numbers []string
	for _, inv := range invoices {
		if inv.Number != "" {
			numbers = append(numbers, inv.Number)
		}
	}
	if len(numbers) == 0 {
		return "", ""
	}
	if fits := fitting(numbers, form, digits); len(fits) > 0 {
		return fits[0], fits[len(fits)-1]
	}
	return slices.MinFunc(numbers, natural), slices.MaxFunc(numbers, natural)
}

// natural compares a and b as a person orders numbers: from the left, a
// run of digits against a run of digits by its value, so that
// FJORD-2026-100 comes after FJORD-2026-80, and anything else as text, a
// number that runs out first coming first. Two that read the same, as 007
// and 7 do, are ordered as text, so that no two numbers are equal but the
// same.
func natural(a, b string) int {
	x, y := a, b
	for x != "" && y != "" {
		var p, q string
		p, x = firstRun(x)
		q, y = firstRun(y)
		if c := compareRuns(p, q); c != 0 {
			return c
		}
	}
	return cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(a, b))
}

// firstRun splits s, which is not empty, at the end of its first run: of
// digits, or of anything else.
func firstRun(s string) (string, string) {
	digit := isDigit(s[0])
	i := 1
	for i < len(s) && isDigit(s[i]) == digit {
		i++
	}
	return s[:i], s[i:]
}

// compareRuns compares two runs, p and q: two of digits by their value, in
// as many digits as they hold, and any other two as text.
func compareRuns(p, q string) int {
	if !isDigit(p[0]) || !isDigit(q[0]) {
		return strings.Compare(p, q)
	}
	p, q = strings.TrimLeft(p, "0"), strings.TrimLeft(q, "0")
	return cmp.Or(cmp.Compare(len(p), len(q)), strings.Compare(p, q))
}

// isDigit reports whether c is a decimal digit.
func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// writtenAt is when the manifest says its file was written, which the
// reader has checked is an instant.
func writtenAt(m importfile.Manifest) time.Time {
	at, _ := importfile.Instant(m.WrittenAt)
	return at.UTC()
}

// jsonOf is v as JSON, for a text column. The values it is given are
// structs of strings, numbers and lists, which always encode.
func jsonOf(v any) string {
	out, _ := json.Marshal(v)
	return string(out)
}
