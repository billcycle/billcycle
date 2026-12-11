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
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// WarnDates says which way round the dates of a CSV file written in
// numbers alone were read, as one of them could have been read either way
// (Values: example, as the file writes it; day, as it was read, as
// 2026-12-07; first, month or day).
const WarnDates = "dates"

// beside is what the import of a CSV file does besides adding records: the
// rows whose records BillCycle holds already, left as they were (skipped)
// or updated from the row, of which those that changed nothing
// (unchanged); and every row BillCycle holds that it changes, in the order
// it changes them.
type beside struct {
	skipped, updated, unchanged int
	changes                     []*change
	// values are what the records BillCycle holds are given in custom
	// fields they held nothing in: rows the import adds.
	values []models.CustomValue
	// awaiting are the invoices the file says are paid, which nothing
	// BillCycle holds pays yet, and settled those of nothing, which are
	// paid as they are issued, each by its id (settleInvoices).
	awaiting, settled map[string]bool
}

// change is a row BillCycle holds that a CSV file's import changes: of
// table, with id, each column of set given the value it takes, as the
// model's field holds it, or, gone, the row deleted, as a custom field set
// to nothing is. Once written, earlier is what the columns it changed held,
// by column, as JSON, every column for a row deleted, which undo puts back.
type change struct {
	table   string
	id      uint64
	set     map[string]any
	gone    bool
	earlier string
	// by, where set is not known until the row is read, locked, works it
	// out from the row as it stands, through the import's transaction; it
	// leaves the row as it is, where it gives nothing.
	by func(ctx context.Context, tx *gorm.DB, held any) (map[string]any, error)
}

// cell is a value of a CSV file's row, as it goes to one of BillCycle's
// fields: the name of its column, which a problem says, and what the row
// holds there, trimmed.
type cell struct {
	column, value string
}

// cells are a row's values by the field each goes to: a column that goes
// nowhere is not among them, and one that is empty holds "".
type cells map[string]cell

// cellsOf are the values of r, by the field each of c's columns goes to.
func (c *CSV) cellsOf(r Row) cells {
	out := cells{}
	for i, to := range c.Columns {
		if to != "" {
			out[to] = cell{column: c.Sheet.Columns[i], value: strings.TrimSpace(r.Values[i])}
		}
	}
	return out
}

// goesTo reports whether a column of c goes to the field key.
func (c *CSV) goesTo(key string) bool { return slices.Contains(c.Columns, key) }

// given reports whether the row holds a value for the field key.
func (cs cells) given(key string) bool { return cs[key].value != "" }

// row is one row of a CSV file as it is read: its line, its values, and
// bad, which notes what stops the import at it.
type row struct {
	line  int
	cells cells
	bad   func(format string, args ...any)
	w     *work
}

// rowsOf are the rows of the CSV file the work imports, each read with the
// problems it finds noted at its line.
func (w *work) rowsOf() []*row {
	c := w.batch.CSV
	out := make([]*row, len(c.Sheet.Rows))
	for i, r := range c.Sheet.Rows {
		line := r.Line
		out[i] = &row{line: line, cells: c.cellsOf(r), w: w,
			bad: func(format string, args ...any) { w.problem(c.Holds, line, "", format, args...) }}
	}
	return out
}

// id is the row's record's id in the file the import works out, as an
// import file would give it one: its line, as the rows of a CSV file have
// no ids of their own.
func (r *row) id() string { return fmt.Sprintf("line %d", r.line) }

// namedAt is where a value a CSV file gives each record its own of, as a
// name, was first given: its line, its column and the value as written,
// and the record it is given to, 0 for one the import adds.
type namedAt struct {
	line   int
	column string
	value  string
	id     uint64
}

// once notes the value of r's cell at key, folded as fold, as given to the
// record with id, 0 for one added, among given; and reports whether no
// other row gave it already, which it refuses, as the record's own (whose).
func (r *row) once(given map[string]namedAt, key, fold string, id uint64, whose apierr.Phrase) bool {
	c := r.cells[key]
	if first, ok := given[fold]; ok {
		r.bad("%s is %s, as on line %d: %s.", c.column, c.value, first.line, whose)
		return false
	}
	given[fold] = namedAt{line: r.line, column: c.column, value: c.value, id: id}
	return true
}

// taken refuses each value of given that a row of table BillCycle holds
// has in column, but for the record it is given to, saying so as format
// does with its column and the value.
func (w *work) taken(ctx context.Context, table, column string, given map[string]namedAt,
	format apierr.Phrase) error {
	for part := range slices.Chunk(slices.Sorted(maps.Keys(given)), chunk) {
		var held []struct {
			ID     uint64
			Folded string
		}
		if err := w.s.db.WithContext(ctx).Table(table).Select("id, "+column+" AS folded").Where(column+" IN ?", part).
			Order("id").Find(&held).Error; err != nil {
			return fmt.Errorf("read the %s' %s: %w", table, column, err)
		}
		for _, h := range held {
			if n := given[h.Folded]; n.id != h.ID {
				w.problem(w.batch.CSV.Holds, n.line, "", string(format), n.column, n.value)
			}
		}
	}
	return nil
}

// text is the row's text for the field key, its runs of spaces one, and
// whether it is no longer than limit characters, as the field keeps it,
// which it says when it is not.
func (r *row) text(key string, limit int) (string, bool) {
	c := r.cells[key]
	t := oneLine(c.value)
	if utf8.RuneCountInString(t) > limit {
		r.bad("%s is %d characters long, and %d at most are kept.", c.column, utf8.RuneCountInString(t), limit)
		return "", false
	}
	return t, true
}

// long is the row's text for the field key as it is kept where it may run
// over lines, as a description: only the spaces round it gone; and whether
// it is no longer than limit characters, which it says when it is not.
func (r *row) long(key string, limit int) (string, bool) {
	c := r.cells[key]
	if n := utf8.RuneCountInString(c.value); n > limit {
		r.bad("%s is %d characters long, and %d at most are kept.", c.column, n, limit)
		return "", false
	}
	return c.value, true
}

// day is the row's day for the field key, kept as 2026-12-07, and whether
// it was read; a day that could have been read the other way round is
// said once, with the first of them (WarnDates).
func (r *row) day(key string) (string, bool) {
	c := r.cells[key]
	format := r.w.v.General.DateFormat
	day, twoWays, err := readDay(c.value, format)
	if err != nil {
		r.bad("%s is %q, %s.", c.column, c.value, err)
		return "", false
	}
	if twoWays && !r.w.has(WarnDates) {
		first := "month"
		if format == "day_month_year" {
			first = "day"
		}
		r.w.warn(WarnDates).Values = map[string]string{"example": c.value, "day": day, "first": first}
	}
	if x := r.w.warning(WarnDates); x != nil && twoWays {
		x.Count++
	}
	return day, true
}

// money is the row's amount for the field key in currency's minor units,
// and whether it was read: one below zero only where below is allowed.
func (r *row) money(key, currency string, below bool) (int64, bool) {
	c := r.cells[key]
	n, err := readMoney(c.value, currency)
	switch {
	case err != nil:
		r.bad("%s is %q, %s.", c.column, c.value, err)
		return 0, false
	case n < 0 && !below:
		r.bad("%s is %q, which is below zero.", c.column, c.value)
		return 0, false
	}
	return n, true
}

// yes is the row's yes or no for the field key, and whether it was read.
func (r *row) yes(key string) (bool, bool) {
	c := r.cells[key]
	yes, err := readYesNo(c.value)
	if err != nil {
		r.bad("%s is %q, %s.", c.column, c.value, err)
		return false, false
	}
	return yes, true
}

// terms are the days the row's payment terms give, and whether they were
// read, from 0 to the most a customer or an invoice may give.
func (r *row) terms(key string) (int, bool) {
	c := r.cells[key]
	days, err := readTerms(c.value)
	switch {
	case err != nil:
		r.bad("%s is %q, %s.", c.column, c.value, err)
		return 0, false
	case days > maxTermsDays:
		r.bad("%s is %q, and terms are from 0 days to %d.", c.column, c.value, maxTermsDays)
		return 0, false
	}
	return days, true
}

// email is the row's email address for the field key, and its key, as
// addresses are told apart, case and the spaces round it aside; or the
// problem with it.
func (r *row) email(key string) (string, string, bool) {
	c := r.cells[key]
	if !utils.IsEmailAddress(c.value) {
		r.bad("%s is %q, which is not an email address.", c.column, c.value)
		return "", "", false
	}
	return c.value, utils.FoldEmail(c.value), true
}

// warning is the warning with code, when it has been given, or nil.
func (w *work) warning(code string) *Warning {
	for _, x := range w.warnings {
		if x.Code == code {
			return x
		}
	}
	return nil
}

// readCSV makes the rows of a CSV file into the records they are, looking
// for those BillCycle holds already: the records to add go into the file
// the import works out as an import file's would be, and every other check
// holds them to the same; the changes to records BillCycle holds are kept
// to be written after them (writeChanges).
func (w *work) readCSV(ctx context.Context) error {
	w.beside = &beside{awaiting: map[string]bool{}, settled: map[string]bool{}}
	switch w.batch.CSV.Holds {
	case "customers":
		return w.readCustomers(ctx)
	case "products":
		return w.readProducts(ctx)
	case "invoices":
		return w.readInvoices(ctx)
	}
	// Stage takes no other kind.
	return w.readPayments(ctx)
}

// settleCSV makes what a CSV file brings what BillCycle keeps, once every
// check has read it as the file says it is.
func (w *work) settleCSV() {
	w.settleInvoices()
}

// inKeys reads the rows of the table model is of whose column holds one of
// keys into out, a slice of the model, a chunk of keys at a time.
func inKeys[T, K any](ctx context.Context, q *gorm.DB, column string, keys []K, out *[]T) error {
	for part := range slices.Chunk(keys, chunk) {
		var got []T
		if err := q.WithContext(ctx).Where(column+" IN ?", part).Order("id").Find(&got).Error; err != nil {
			return err
		}
		*out = append(*out, got...)
	}
	return nil
}

// writeChanges writes the changes to rows BillCycle holds through tx, the
// import's transaction, each to its row as it stands, locked, and keeps
// what each column it changes held before, for undo.
func (w *work) writeChanges(ctx context.Context, tx *gorm.DB) error {
	for _, ch := range w.beside.changes {
		ptr := reflect.New(reflect.TypeOf(tableNamed(ch.table).model))
		read := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", ch.id).Take(ptr.Interface())
		if read.Error != nil {
			return fmt.Errorf("read %s %d to change it: %w", ch.table, ch.id, read.Error)
		}
		// Reading the row parsed its model's columns.
		cols, row := read.Statement.Schema, ptr.Elem()
		earlier := map[string]json.RawMessage{}
		if ch.gone {
			for _, f := range cols.Fields {
				earlier[f.DBName], _ = json.Marshal(row.FieldByName(f.Name).Interface())
			}
			if err := tx.WithContext(ctx).Delete(ptr.Interface()).Error; err != nil {
				return fmt.Errorf("delete %s %d: %w", ch.table, ch.id, err)
			}
			ch.earlier = jsonOf(earlier)
			continue
		}
		if ch.by != nil {
			set, err := ch.by(ctx, tx, ptr.Interface())
			if err != nil {
				return err
			}
			if set == nil {
				continue
			}
			ch.set = set
		}
		ch.set["updated_at"] = w.now
		names := slices.Sorted(maps.Keys(ch.set))
		for _, col := range names {
			field := row.FieldByName(cols.LookUpField(col).Name)
			earlier[col], _ = json.Marshal(field.Interface())
			field.Set(reflect.ValueOf(ch.set[col]))
		}
		if err := tx.WithContext(ctx).Model(ptr.Interface()).Select(names).Updates(ptr.Interface()).Error; err != nil {
			return fmt.Errorf("change %s %d: %w", ch.table, ch.id, err)
		}
		ch.earlier = jsonOf(earlier)
	}
	return nil
}

// tableNamed is the table an import writes called name.
func tableNamed(name string) table {
	return carried[slices.IndexFunc(carried, func(t table) bool { return t.name == name })]
}
