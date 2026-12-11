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
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/utils"
)

// CSVKinds are the kinds of record a CSV file may hold, one kind to a file
// (models.Import.Holds), in the order the page offers them: customers
// first, as invoices name a customer, and payments an invoice.
var CSVKinds = []string{"customers", "invoices", "payments", "products"}

// The most a CSV file may hold: rows under its column names, and columns.
// A longer file is imported in parts, one after another.
const (
	maxRows    = 50_000
	maxColumns = 200
)

// asUTF8 says how a file is saved again as UTF-8, which every spreadsheet
// can do. BillCycle reads no other encoding, and guesses none: a file read
// as the wrong one would bring every name with an accent in it wrong.
const asUTF8 apierr.Phrase = "BillCycle reads CSV files saved as UTF-8, and guesses no other encoding. Save the file again as " +
	"UTF-8, and upload that: in Excel, Save As › CSV UTF-8 (Comma delimited); in Numbers, Export To › CSV, with " +
	"Unicode (UTF-8) as the text encoding; in LibreOffice, Save As › Text CSV, with Unicode (UTF-8) as the " +
	"character set. Google Sheets downloads CSV files as UTF-8 already."

// Sheet is a CSV file as it is read: its columns, by the names its first
// row gives them, and the rows under them.
type Sheet struct {
	Columns []string
	Rows    []Row
}

// Row is a row of a CSV file: the line it starts on, and its values, one
// for each column, empty where the row stops short.
type Row struct {
	Line   int
	Values []string
}

// CSV is what a CSV file holds, for the import to work out: its name, the
// kind of record it holds, its sheet, where each of its columns goes, and
// what a row whose record BillCycle holds already does (Choices).
type CSV struct {
	Name     string
	Holds    string
	Sheet    *Sheet
	Columns  []string
	Existing string
}

// ExistingUpdate is the choice that updates a record BillCycle holds
// already from the row that matches it (Choices.Existing); without it, the
// record is left as it is, and the row skipped.
const ExistingUpdate = "update"

// readSheet reads data, the CSV file called name, as a sheet: UTF-8 text,
// without the byte-order mark a spreadsheet may put first, whose values are
// separated as its first row's are (separator), under a first row of
// column names. It says what stops it being read: another encoding, before
// anything else is read, which is never guessed; a value whose quotes are
// not closed; a row with more values than the columns named; no columns,
// or no rows; or more of either than a file may hold.
func readSheet(name string, data []byte) (*Sheet, Problems) {
	var ps Problems
	stop := func(line int, format string, args ...any) (*Sheet, Problems) {
		ps.Add(Problem{File: name, Line: line, Text: fmt.Sprintf(format, args...)})
		return nil, ps
	}
	for _, mark := range [][]byte{{0xFF, 0xFE}, {0xFE, 0xFF}, {0x00, 0x00, 0xFE, 0xFF}} {
		if bytes.HasPrefix(data, mark) {
			return stop(0, "the file is saved as UTF-16 or UTF-32. %s", asUTF8)
		}
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if line := notText(data); line > 0 {
		return stop(line, "this line is not UTF-8 text. %s", asUTF8)
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma, r.FieldsPerRecord = separator(data), -1
	var sh *Sheet
	for {
		values, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if pe := (*csv.ParseError)(nil); errors.As(err, &pe) {
			return stop(pe.StartLine, "%s", unquoted(pe))
		}
		line, _ := r.FieldPos(0)
		switch {
		case sh == nil && blank(values):
			return stop(line, "the first row names no columns: the file needs a first row of column names, with "+
				"the rows under it.")
		case sh == nil && len(values) > maxColumns:
			return stop(line, "the file has %d columns, and a CSV file may have %d at most.", len(values), maxColumns)
		case sh == nil:
			sh = &Sheet{Columns: make([]string, len(values))}
			for i, v := range values {
				if sh.Columns[i] = oneLine(v); sh.Columns[i] == "" {
					sh.Columns[i] = "Column " + strconv.Itoa(i+1)
				}
			}
			continue
		case blank(values):
			continue
		case len(sh.Rows) == maxRows:
			return stop(line, "the file has more than %d rows. Split it into files of %d rows or fewer, each "+
				"with the row of column names first, and import them one after another.", maxRows, maxRows)
		}
		if len(values) > len(sh.Columns) {
			if !blank(values[len(sh.Columns):]) {
				ps.Add(Problem{File: name, Line: line, Text: fmt.Sprintf("this row has %d values, and the first "+
					"row names %d columns.", len(values), len(sh.Columns))})
			}
			values = values[:len(sh.Columns)]
		}
		row := Row{Line: line, Values: make([]string, len(sh.Columns))}
		copy(row.Values, values)
		sh.Rows = append(sh.Rows, row)
	}
	switch {
	case ps.Count() > 0:
		return nil, ps
	case sh == nil:
		return stop(0, "the file is empty: it needs a first row of column names, with the rows under it.")
	case len(sh.Rows) == 0:
		return stop(0, "the file holds no rows under its column names.")
	}
	return sh, ps
}

// notText is the line of data that is not UTF-8 text, the first, or 0 when
// all of it is: bytes that are no UTF-8, or a NUL, which a file saved as
// UTF-16 without a byte-order mark is full of.
func notText(data []byte) int {
	line := 1
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		if r == utf8.RuneError && size <= 1 || r == 0 {
			return line
		}
		if r == '\n' {
			line++
		}
		data = data[size:]
	}
	return 0
}

// separator is what data, a CSV file, separates its values with, as its
// first row shows: a comma, a semicolon or a tab, whichever that row holds
// most of outside quotes, and a comma when it holds none. A spreadsheet
// set for a language that writes 1,5 for one and a half saves with
// semicolons.
func separator(data []byte) rune {
	counts := map[byte]int{}
	quoted := false
	for _, b := range data {
		if b == '"' {
			quoted = !quoted
		} else if !quoted && b == '\n' {
			break
		} else if !quoted {
			counts[b]++
		}
	}
	best := byte(',')
	for _, b := range []byte{';', '\t'} {
		if counts[b] > counts[best] {
			best = b
		}
	}
	return rune(best)
}

// unquoted is why a CSV file could not be read, in words: a value's quotes.
func unquoted(pe *csv.ParseError) apierr.Phrase {
	if errors.Is(pe.Err, csv.ErrBareQuote) {
		return "a quote mark stands inside a value that does not start with one. Put the whole value in quotes, " +
			"with each quote mark inside it written twice, as spreadsheets save one."
	}
	return "a value that starts with a quote mark does not end with one, so the rest of the file cannot be told " +
		"apart from it."
}

// blank reports whether every one of values is empty, or only spaces.
func blank(values []string) bool {
	return !slices.ContainsFunc(values, func(v string) bool { return strings.TrimSpace(v) != "" })
}

// column is a field of BillCycle's that a CSV file's column can go to: its
// key, which the page words; its name, as a refusal says it; and the names
// a column matches it by, its own among them, as squash writes them.
type column struct {
	key   string
	label apierr.Phrase
	names []string
}

// col is the column with key and label that a column of any of names
// matches, the label among them, in every language BillCycle has.
func col(key string, label apierr.Phrase, names ...string) column {
	c := column{key: key, label: label}
	for _, language := range utils.Languages() {
		c.names = append(c.names, squash(label.In(utils.LocaleOf(language, ""))))
	}
	for _, n := range names {
		c.names = append(c.names, squash(n))
	}
	return c
}

// csvColumns are the fields a column of a CSV file of each kind can go to,
// in the order the page lists them, each with the other names a column
// matching it is often given. A custom field on the kind's records is
// matched by its name besides (FoundField).
var csvColumns = map[string][]column{
	"customers": {
		col("name", "Name", "company", "company name", "client", "client name", "customer", "customer name",
			"business", "business name", "organization", "organisation"),
		col("contact", "Contact name", "contact", "contact person", "full name"),
		col("email", "Email", "e-mail", "email address", "contact email"),
		col("send_to", "More emails for invoices", "billing emails", "invoice emails", "cc"),
		col("phone", "Phone", "phone number", "telephone", "tel", "mobile"),
		col("street", "Street", "address", "address 1", "address line 1", "street address", "street 1"),
		col("street2", "Street, second line", "address 2", "address line 2", "street 2", "suite"),
		col("city", "Town or city", "city", "town"),
		col("region", "State or region", "state", "province", "county", "region"),
		col("postcode", "Postcode", "post code", "zip", "zip code", "postal code"),
		col("country", "Country", "country code"),
		col("terms", "Payment terms", "terms"),
		col("currency", "Currency"),
		col("language", "Language"),
		col("since", "Customer since", "client since", "created", "date added"),
		col("tax_exempt", "Tax exempt", "exempt"),
		col("tax_id", "VAT number", "vat", "vat id", "tax id", "tax number"),
	},
	"invoices": {
		col("number", "Number", "invoice number", "invoice no", "invoice", "invoice id"),
		col("customer", "Customer", "client", "company", "customer email", "client email", "email", "bill to"),
		col("status", "Status", "state"),
		col("issued_on", "Issued on", "issued", "issue date", "invoice date", "date"),
		col("due_on", "Due on", "due", "due date", "payment due"),
		col("terms", "Payment terms", "terms"),
		col("title", "Title", "subject"),
		col("note", "Note", "notes", "memo"),
		col("description", "Item", "description", "item name", "line item", "product", "service"),
		col("details", "Details", "item description", "line details"),
		col("quantity", "Quantity", "qty", "hours"),
		col("price", "Unit price", "price", "rate"),
		col("amount", "Amount", "line amount", "line total"),
		col("taxable", "Taxable", "taxed"),
		col("tax", "Tax", "tax amount", "vat", "vat amount", "sales tax"),
		col("tax_rate", "Tax rate", "tax name", "vat rate"),
		col("total", "Total", "invoice total", "grand total"),
	},
	"payments": {
		col("invoices", "Invoices", "invoice", "invoice number", "invoice numbers", "invoice no", "applied to"),
		col("customer", "Customer", "client", "company", "customer email", "client email", "email"),
		col("amount", "Amount", "payment amount", "amount paid", "paid", "total"),
		col("received_on", "Received on", "received", "date received", "payment date", "paid on", "date paid",
			"date"),
		col("method", "Method", "payment method", "paid by", "payment type", "type"),
		col("reference", "Reference", "ref", "check number", "cheque number", "transaction id", "transaction"),
	},
	"products": {
		col("name", "Name", "product", "product name", "item", "item name", "service", "service name"),
		col("sku", "SKU", "product code", "item code", "code"),
		col("kind", "Kind", "type"),
		col("description", "Description", "details"),
		col("unit", "Unit", "units", "per"),
		col("price", "Price", "unit price", "rate", "list price"),
		col("currency", "Currency"),
		col("taxable", "Taxable", "taxed"),
	},
}

// CSVTargets are the fields of BillCycle's that a column of a CSV file of
// kind can go to, by their keys, in the order the matching table offers
// them; none for a kind no CSV file holds. The page words each.
func CSVTargets(kind string) []string {
	out := []string{}
	for _, c := range csvColumns[kind] {
		out = append(out, c.key)
	}
	return out
}

// csvNeeds are what a CSV file of each kind cannot be imported without a
// column going to, each as a set of fields one of which will do, with why.
var csvNeeds = map[string][]struct {
	any []string
	why apierr.Phrase
}{
	"customers": {{[]string{"email"}, "Match a column to Email: each customer is matched by it."}},
	"invoices": {
		{[]string{"number"}, "Match a column to Number: an invoice's rows are told apart by it."},
		{[]string{"customer"}, "Match a column to Customer: each invoice names one, by email or by name."},
		{[]string{"amount", "price"}, "Match a column to Amount, or to Unit price: each row is a line of an invoice."},
	},
	"payments": {
		{[]string{"amount"}, "Match a column to Amount."},
		{[]string{"received_on"}, "Match a column to Received on."},
		{[]string{"invoices", "customer"}, "Match a column to Invoices, or to Customer: each payment pays one."},
	},
	"products": {{[]string{"name", "sku"},
		"Match a column to Name, or to SKU: each product is matched by its SKU, else by its name."}},
}

// FoundColumn is a column of a CSV file, as the matching table shows it:
// its name, what its first row holds, and the field its name matched, by
// its key; "" for none.
type FoundColumn struct {
	Name  string `json:"name"`
	First string `json:"first"`
	To    string `json:"to"`
}

// FoundField is a custom field on the records a CSV file holds, which a
// column can go to besides BillCycle's own fields: by its key, "field:"
// and its ID, and its name.
type FoundField struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// fieldKey is the key a column goes to a custom field by.
func fieldKey(id uint64) string { return "field:" + strconv.FormatUint(id, 10) }

// maxFirst is how much of what a column's first row holds the table shows.
const maxFirst = 120

// csvFound is what a CSV file of the kind holds, as the matching table
// shows it: its rows, and its columns, each with what its first row holds
// and where its name says it goes, with the custom fields on its records.
func (s *Service) csvFound(ctx context.Context, c *CSV) (Found, error) {
	fields, err := s.csvFields(ctx, c.Holds)
	if err != nil {
		return Found{}, err
	}
	out := Found{Kinds: []FoundKind{{Kind: c.Holds, Count: len(c.Sheet.Rows)}}, Fields: fields}
	to := match(c.Holds, c.Sheet.Columns, fields)
	for i, name := range c.Sheet.Columns {
		first := oneLine(c.Sheet.Rows[0].Values[i])
		if utf8.RuneCountInString(first) > maxFirst {
			first = string([]rune(first)[:maxFirst-1]) + "…"
		}
		out.Columns = append(out.Columns, FoundColumn{Name: name, First: first, To: to[i]})
	}
	return out, nil
}

// fieldsOn are the records custom fields are on, by the kind of record a
// CSV file holds, for the kinds whose columns can go to them.
var fieldsOn = map[string]string{"customers": models.FieldOnCustomer}

// csvFields are the custom fields on the records of kind, in the order
// Settings › Custom fields lists them.
func (s *Service) csvFields(ctx context.Context, kind string) ([]FoundField, error) {
	on, ok := fieldsOn[kind]
	if !ok {
		return nil, nil
	}
	var fields []models.CustomField
	if err := s.db.WithContext(ctx).Where("record_kind = ?", on).Order("sort_no, id").Find(&fields).
		Error; err != nil {
		return nil, fmt.Errorf("read the custom fields: %w", err)
	}
	out := make([]FoundField, len(fields))
	for i, f := range fields {
		out[i] = FoundField{Key: fieldKey(f.ID), Name: f.Name}
	}
	return out, nil
}

// match is where each of columns, a CSV file's of kind, goes by its name:
// to the field it names, or one of the other names that field is often
// given, ignoring case, spaces and punctuation; else to the custom field
// it names; else nowhere (""). A field goes to the first column that
// matches it only.
func match(kind string, columns []string, fields []FoundField) []string {
	out := make([]string, len(columns))
	taken := map[string]bool{}
	for i, name := range columns {
		key := squash(name)
		for _, c := range csvColumns[kind] {
			if !taken[c.key] && slices.Contains(c.names, key) {
				out[i] = c.key
				break
			}
		}
		for _, f := range fields {
			if out[i] == "" && !taken[f.Key] && squash(f.Name) == key {
				out[i] = f.Key
			}
		}
		taken[out[i]] = out[i] != ""
	}
	return out
}

// squash is name as columns are matched by it: its letters and digits
// alone, in lower case.
func squash(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

// csvChoices are choices as a dry run of a CSV file of kind keeps them,
// what found says it holds: each of its columns going where choices say,
// or, when they say nothing, where its name matched; and a record BillCycle
// holds already updated from its row, or left as it is. What only an
// import file has a choice of is dropped. A column sent where it cannot
// go, a field two columns go to, and columns that leave out what the
// records cannot come without are refused.
func csvChoices(kind string, found Found, choices Choices) (Choices, error) {
	out := Choices{Columns: slices.Clone(choices.Columns)}
	if len(out.Columns) == 0 {
		for _, c := range found.Columns {
			out.Columns = append(out.Columns, c.To)
		}
	}
	if len(out.Columns) != len(found.Columns) {
		return Choices{}, invalidColumns("Say where each of the file's %d columns goes.", len(found.Columns))
	}
	taken := map[string]string{}
	for i, to := range out.Columns {
		if to == "" {
			continue
		}
		name := found.Columns[i].Name
		label, ok := labelOf(kind, found.Fields, to)
		if !ok {
			return Choices{}, invalidColumns("%s cannot go to %q.", name, to)
		}
		if first, ok := taken[to]; ok {
			return Choices{}, invalidColumns("%s and %s both go to %s: each field takes one column.", first, name,
				label)
		}
		taken[to] = name
	}
	for _, need := range csvNeeds[kind] {
		if !slices.ContainsFunc(need.any, func(key string) bool { _, ok := taken[key]; return ok }) {
			return Choices{}, invalidColumns("%s", need.why)
		}
	}
	switch choices.Existing {
	case ExistingUpdate:
		if kind == "customers" || kind == "products" {
			out.Existing = ExistingUpdate
		}
	case "", "skip":
	default:
		return Choices{}, apierr.Validation("Say whether a row whose record BillCycle holds already updates it, " +
			"or is skipped.").WithDetails(map[string]any{"field": "existing"})
	}
	return out, nil
}

// labelOf is the name of the field key names among those a column of a
// CSV file of kind can go to, fields among them, and whether there is one.
func labelOf(kind string, fields []FoundField, key string) (apierr.Phrase, bool) {
	for _, c := range csvColumns[kind] {
		if c.key == key {
			return c.label, true
		}
	}
	for _, f := range fields {
		if f.Key == key {
			return apierr.Phrase(f.Name), true
		}
	}
	return "", false
}

// invalidColumns refuses where a CSV file's columns go, as the matching
// table shows the refusal.
func invalidColumns(format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": "columns"})
}

// csvFile is the source that reads a CSV file of one kind of record.
type csvFile struct{}

// CSVSource is the source that reads a CSV file.
func CSVSource() Source { return csvFile{} }

func (csvFile) Name() string { return models.ImportSourceCSV }

// Read reads staged as a CSV file of the kind it holds: its rows, under
// columns going where choices say. They become records as the import is
// worked out (readCSV), where BillCycle's own records say what each row
// does: one whose record BillCycle holds already updates it or is skipped.
func (csvFile) Read(_ context.Context, staged Staged, choices Choices) (*Batch, Problems, error) {
	sh, ps := readSheet(staged.Name, staged.Data)
	if ps.Count() > 0 {
		return nil, ps, nil
	}
	return &Batch{File: &importfile.File{}, Unlinked: map[string]int{}, CSV: &CSV{
		Name: staged.Name, Holds: staged.Holds, Sheet: sh, Columns: choices.Columns, Existing: choices.Existing,
	}}, Problems{}, nil
}
