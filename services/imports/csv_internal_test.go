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
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// The drawing's customers.csv: its column names and its first row.
const drawnCustomers = "Company,Contact,Email,City,State,Terms,Currency,Language,Client since,Account manager,Fax\n" +
	"Harbor & Pine Dental,Dana Whitlock,office@harborpine.example,Portland,ME,Net 30,USD,en,2023-04-11,Alex Rivera,\n"

func TestReadSheet(t *testing.T) {
	for _, c := range []struct {
		name, data string
		columns    []string
		rows       [][]string
		lines      []int
		problem    string
	}{
		{name: "commas", data: "Name,Email\nA,a@x.example\nB,b@x.example\n", columns: []string{"Name", "Email"},
			rows: [][]string{{"A", "a@x.example"}, {"B", "b@x.example"}}, lines: []int{2, 3}},
		{name: "a byte-order mark is dropped", data: "\xEF\xBB\xBFName\nA\n", columns: []string{"Name"},
			rows: [][]string{{"A"}}, lines: []int{2}},
		{name: "semicolons", data: "Name;Price\n\"Tea; green\";1,50\n", columns: []string{"Name", "Price"},
			rows: [][]string{{"Tea; green", "1,50"}}, lines: []int{2}},
		{name: "tabs", data: "Name\tPrice\nTea\t1.50\n", columns: []string{"Name", "Price"},
			rows: [][]string{{"Tea", "1.50"}}, lines: []int{2}},
		{name: "a comma in quotes does not count", data: "\"Name, full\";Price\nTea;2\n",
			columns: []string{"Name, full", "Price"}, rows: [][]string{{"Tea", "2"}}, lines: []int{2}},
		{name: "lines after a value on two", data: "Name,Note\r\nA,\"one\ntwo\"\r\nB,x\r\n",
			columns: []string{"Name", "Note"}, rows: [][]string{{"A", "one\ntwo"}, {"B", "x"}}, lines: []int{2, 4}},
		{name: "short rows, blank rows and empty extra values", data: "Name,Email,Phone\nA\n\n,,\nB,b,1,,\n",
			columns: []string{"Name", "Email", "Phone"}, rows: [][]string{{"A", "", ""}, {"B", "b", "1"}},
			lines: []int{2, 5}},
		{name: "a column with no name", data: " ,Email\nA,a\n", columns: []string{"Column 1", "Email"},
			rows: [][]string{{"A", "a"}}, lines: []int{2}},
		{name: "UTF-16", data: "\xFF\xFEN\x00a\x00", problem: "customers.csv: the file is saved as UTF-16 or UTF-32."},
		{name: "not UTF-8", data: "Name\nA\nCaf\xE9\n", problem: "customers.csv, line 3: this line is not UTF-8 text."},
		{name: "a NUL", data: "N\x00a\x00m\x00e\x00\n", problem: "customers.csv, line 1: this line is not UTF-8 text."},
		{name: "empty", data: "", problem: "customers.csv: the file is empty"},
		{name: "no column names", data: ",,\nA,b,c\n", problem: "customers.csv, line 1: the first row names no columns"},
		{name: "no rows", data: "Name,Email\n\n", problem: "customers.csv: the file holds no rows under its column names."},
		{name: "a bare quote", data: "Name\nA 5\" pipe\n", problem: "customers.csv, line 2: a quote mark stands inside"},
		{name: "an open quote", data: "Name\nA\n\"B\nC\n", problem: "customers.csv, line 3: a value that starts with"},
		{name: "too many values", data: "Name\nA\nB,c\nD,,e\n", problem: "customers.csv, line 3: this row has 2 values, " +
			"and the first row names 1 columns.\ncustomers.csv, line 4: this row has 3 values"},
		{name: "too many columns", data: strings.Repeat("c,", maxColumns) + "c\n", problem: "customers.csv, line 1: the file has 201 columns"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sh, ps := readSheet("customers.csv", []byte(c.data))
			if c.problem != "" {
				var said []string
				for _, p := range ps.List {
					said = append(said, p.String())
				}
				if sh != nil || !strings.HasPrefix(strings.Join(said, "\n"), c.problem) {
					t.Fatalf("got %v, %q, want %q", sh, said, c.problem)
				}
				return
			}
			if ps.Count() > 0 {
				t.Fatalf("problems: %v", ps.List)
			}
			if !slices.Equal(sh.Columns, c.columns) || len(sh.Rows) != len(c.rows) {
				t.Fatalf("got %q, %v", sh.Columns, sh.Rows)
			}
			for i, r := range sh.Rows {
				if !slices.Equal(r.Values, c.rows[i]) || r.Line != c.lines[i] {
					t.Errorf("row %d is %q on line %d, want %q on %d", i, r.Values, r.Line, c.rows[i], c.lines[i])
				}
			}
		})
	}
}

func TestReadSheetTakesNoMoreRowsThanItMay(t *testing.T) {
	data := "Name\n" + strings.Repeat("A\n", maxRows)
	if _, ps := readSheet("big.csv", []byte(data)); ps.Count() > 0 {
		t.Fatalf("%d rows: %v", maxRows, ps.List)
	}
	_, ps := readSheet("big.csv", []byte(data+"B\n"))
	if ps.Count() != 1 || !strings.Contains(ps.List[0].Text, "Split it into files of 50000 rows or fewer") {
		t.Fatalf("got %v", ps.List)
	}
}

func TestMatch(t *testing.T) {
	fields := []FoundField{{Key: "field:4", Name: "PO required"}, {Key: "field:5", Name: "Account manager"}}
	for _, c := range []struct {
		name, kind string
		columns    []string
		want       []string
	}{
		{"the drawing's", "customers", strings.Split(strings.Split(drawnCustomers, "\n")[0], ","),
			[]string{"name", "contact", "email", "city", "region", "terms", "currency", "language", "since", "field:5", ""}},
		{"case, spaces and punctuation", "customers",
			[]string{"E-MAIL", "Zip Code", "address_line_1", "Address 2", "Tax-ID", "po required", "Street, second line"},
			[]string{"email", "postcode", "street", "street2", "tax_id", "field:4", ""}},
		{"a field goes to the first column only", "customers", []string{"Client", "Company", "Name"},
			[]string{"name", "", ""}},
		{"invoices", "invoices",
			[]string{"Invoice #", "Client email", "Invoice date", "Due date", "Status", "Item", "Qty", "Rate", "Amount",
				"Tax", "Tax rate", "Total"},
			[]string{"number", "customer", "issued_on", "due_on", "status", "description", "quantity", "price", "amount",
				"tax", "tax_rate", "total"}},
		{"payments", "payments", []string{"Invoice", "Date", "Amount", "Payment method", "Check number", "Memo"},
			[]string{"invoices", "received_on", "amount", "method", "reference", ""}},
		{"products", "products", []string{"Item", "SKU", "Type", "Rate", "Taxable", "Unit"},
			[]string{"name", "sku", "kind", "price", "taxable", "unit"}},
		{"no custom fields on products", "products", []string{"PO required"}, []string{""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			on := fields
			if c.kind != "customers" {
				on = nil
			}
			if got := match(c.kind, c.columns, on); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestCSVTargets(t *testing.T) {
	for _, c := range []struct {
		kind string
		want []string
	}{
		// The drawing's choices, in its order, with the street's second
		// line after its first.
		{"customers", []string{"name", "contact", "email", "send_to", "phone", "street", "street2", "city", "region",
			"postcode", "country", "terms", "currency", "language", "since", "tax_exempt", "tax_id"}},
		{"invoices", []string{"number", "customer", "status", "issued_on", "due_on", "terms", "title", "note",
			"description", "details", "quantity", "price", "amount", "taxable", "tax", "tax_rate", "total"}},
		{"payments", []string{"invoices", "customer", "amount", "received_on", "method", "reference"}},
		{"products", []string{"name", "sku", "kind", "description", "unit", "price", "currency", "taxable"}},
		{"quotes", []string{}},
	} {
		t.Run(c.kind, func(t *testing.T) {
			if got := CSVTargets(c.kind); got == nil || !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestCSVChoices(t *testing.T) {
	found := Found{
		Columns: []FoundColumn{{Name: "Company", To: "name"}, {Name: "Email", To: "email"}, {Name: "Fax"}},
		Fields:  []FoundField{{Key: "field:5", Name: "Account manager"}},
	}
	for _, c := range []struct {
		name    string
		kind    string
		choices Choices
		want    Choices
		refusal string
	}{
		{name: "what the names matched", kind: "customers", choices: Choices{Leave: []string{"x"}, Invite: true},
			want: Choices{Columns: []string{"name", "email", ""}}},
		{name: "as chosen, updating", kind: "customers",
			choices: Choices{Columns: []string{"", "email", "field:5"}, Existing: ExistingUpdate},
			want:    Choices{Columns: []string{"", "email", "field:5"}, Existing: ExistingUpdate}},
		{name: "skip is the same as nothing", kind: "customers", choices: Choices{Existing: "skip"},
			want: Choices{Columns: []string{"name", "email", ""}}},
		{name: "an invoice is never updated", kind: "invoices",
			choices: Choices{Columns: []string{"number", "customer", "amount"}, Existing: ExistingUpdate},
			want:    Choices{Columns: []string{"number", "customer", "amount"}}},
		{name: "too few", kind: "customers", choices: Choices{Columns: []string{"name"}},
			refusal: "Say where each of the file's 3 columns goes."},
		{name: "nowhere it can go", kind: "customers", choices: Choices{Columns: []string{"name", "email", "sku"}},
			refusal: `Fax cannot go to "sku".`},
		{name: "a field twice", kind: "customers", choices: Choices{Columns: []string{"name", "email", "name"}},
			refusal: "Company and Fax both go to Name: each field takes one column."},
		{name: "a custom field twice", kind: "customers",
			choices: Choices{Columns: []string{"field:5", "email", "field:5"}},
			refusal: "Company and Fax both go to Account manager: each field takes one column."},
		{name: "no email", kind: "customers", choices: Choices{Columns: []string{"name", "", ""}},
			refusal: "Match a column to Email: each customer is matched by it."},
		{name: "an amount or a price", kind: "invoices", choices: Choices{Columns: []string{"number", "customer", ""}},
			refusal: "Match a column to Amount, or to Unit price: each row is a line of an invoice."},
		{name: "a price will do", kind: "invoices", choices: Choices{Columns: []string{"number", "customer", "price"}},
			want: Choices{Columns: []string{"number", "customer", "price"}}},
		{name: "a SKU will do", kind: "products", choices: Choices{Columns: []string{"", "sku", ""}},
			want: Choices{Columns: []string{"", "sku", ""}}},
		{name: "no name or SKU", kind: "products", choices: Choices{Columns: []string{"", "", "price"}},
			refusal: "Match a column to Name, or to SKU: each product is matched by its SKU, else by its name."},
		{name: "what to do with what BillCycle holds", kind: "customers", choices: Choices{Existing: "merge"},
			refusal: "Say whether a row whose record BillCycle holds already updates it, or is skipped."},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := csvChoices(c.kind, found, c.choices)
			if c.refusal != "" {
				e, ok := apierr.As(err)
				if !ok || e.Message != c.refusal {
					t.Fatalf("got %v, want %q", err, c.refusal)
				}
				return
			}
			if err != nil || !slices.Equal(got.Columns, c.want.Columns) || got.Existing != c.want.Existing ||
				got.Leave != nil || got.Invite {
				t.Fatalf("got %+v, %v, want %+v", got, err, c.want)
			}
		})
	}
}

// stagedCSV is data uploaded as a CSV file called name, holding kind.
func (l *lab) stagedCSV(t *testing.T, kind, name, data string) *models.Import {
	t.Helper()
	imp, err := l.svc.Stage(context.Background(), l.alex, Upload{
		Source: models.ImportSourceCSV, Holds: kind, Name: name, Data: []byte(data),
	})
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

// countedCSV is a CSV file uploaded and read, ready for its dry run.
func (l *lab) countedCSV(t *testing.T, kind, name, data string) models.Import {
	t.Helper()
	imp := l.stagedCSV(t, kind, name, data)
	l.drain(context.Background())
	return l.want(t, imp.ID, models.ImportCounted)
}

func TestCountingACSVFile(t *testing.T) {
	l := newLab(t)
	ctx := context.Background()
	// A CSV file goes beside the records BillCycle holds: the sample's,
	// with the drawing's custom fields on customers.
	l.importedFrom(t, Sample())
	var fields []models.CustomField
	if err := l.db.Where("record_kind = ?", models.FieldOnCustomer).Order("sort_no, id").Find(&fields).Error; err != nil {
		t.Fatal(err)
	}
	var on []FoundField
	var field models.CustomField
	for _, f := range fields {
		on = append(on, FoundField{Key: fieldKey(f.ID), Name: f.Name})
		if f.Name == "Account manager" {
			field = f
		}
	}
	imp := l.countedCSV(t, "customers", "customers.csv", drawnCustomers)
	if imp.Source != models.ImportSourceCSV || imp.Holds != "customers" || imp.WrittenBy != "" || imp.WrittenAt != nil {
		t.Fatalf("got %+v", imp)
	}
	var found Found
	if err := json.Unmarshal([]byte(imp.Found), &found); err != nil {
		t.Fatal(err)
	}
	if len(found.Kinds) != 1 || found.Kinds[0].Kind != "customers" || found.Kinds[0].Count != 1 {
		t.Errorf("kinds %+v", found.Kinds)
	}
	if len(on) != 4 || !slices.Equal(found.Fields, on) {
		t.Errorf("fields %+v, want %+v", found.Fields, on)
	}
	want := []FoundColumn{
		{"Company", "Harbor & Pine Dental", "name"}, {"Contact", "Dana Whitlock", "contact"},
		{"Email", "office@harborpine.example", "email"}, {"City", "Portland", "city"}, {"State", "ME", "region"},
		{"Terms", "Net 30", "terms"}, {"Currency", "USD", "currency"}, {"Language", "en", "language"},
		{"Client since", "2023-04-11", "since"}, {"Account manager", "Alex Rivera", fieldKey(field.ID)},
		{"Fax", "", ""},
	}
	if !slices.Equal(found.Columns, want) {
		t.Errorf("columns %+v", found.Columns)
	}

	// The dry run keeps where the columns go, as their names matched.
	if _, err := l.svc.DryRun(ctx, l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(ctx)
	ready := l.want(t, imp.ID, models.ImportReady)
	var kept Choices
	if err := json.Unmarshal([]byte(ready.Choices), &kept); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(kept.Columns, match("customers", strings.Split("Company,Contact,Email,City,State,Terms,Currency,"+
		"Language,Client since,Account manager,Fax", ","), found.Fields)) {
		t.Errorf("choices %+v", kept)
	}
	// What was matched is refused where it cannot go.
	if _, err := l.svc.DryRun(ctx, l.alex, imp.ID, Choices{Columns: []string{"name"}}); err == nil {
		t.Error("a column of three was let through")
	}

	// The standing of CSV files is their own.
	csv, err := l.svc.Current(ctx, models.ImportSourceCSV)
	if err != nil || csv.Current == nil || csv.Current.Import.ID != imp.ID {
		t.Fatalf("CSV standing %+v, %v", csv, err)
	}
	file, err := l.svc.Current(ctx, models.ImportSourceFile)
	if err != nil || file.Current != nil || file.Last == nil || file.Last.Import.Source != models.ImportSourceFile {
		t.Fatalf("file standing %+v, %v", file, err)
	}
}

func TestStagingACSVFile(t *testing.T) {
	l := newLab(t)
	ctx := context.Background()
	if _, err := l.svc.Stage(ctx, l.alex, Upload{Source: models.ImportSourceCSV, Name: "a.csv", Data: []byte("a\n1\n")}); err == nil {
		t.Error("a CSV file that holds nothing said was staged")
	}
	imp, err := l.svc.Stage(ctx, l.alex, Upload{Name: "a.zip", Data: Sample(), Holds: "customers"})
	if err != nil || imp.Holds != "" {
		t.Errorf("an import file holds %q, %v", imp.Holds, err)
	}

	// A CSV file imported and standing is not imported again, until it is
	// undone.
	staged := l.stagedCSV(t, "customers", "customers.csv", drawnCustomers)
	l.set(t, staged.ID, map[string]any{"status": models.ImportImported, "imported_at": testNow})
	_, err = l.svc.Stage(ctx, l.alex, Upload{
		Source: models.ImportSourceCSV, Holds: "customers", Name: "again.csv", Data: []byte(drawnCustomers),
	})
	if e, ok := apierr.As(err); !ok || e.Message != "This file was imported on Dec 8, 2026, and BillCycle still holds "+
		"what it brought. Undo that import to import the file again." {
		t.Fatalf("got %v", err)
	}
	l.set(t, staged.ID, map[string]any{"status": models.ImportUndone})
	l.stagedCSV(t, "customers", "again.csv", drawnCustomers)

	// A CSV file standing leaves the projects' run alone.
	if on, err := l.svc.LastImportedOn(ctx); err != nil || on != "" {
		t.Errorf("last imported on %q, %v", on, err)
	}
}

func TestCountingACSVFileThatCannotBeRead(t *testing.T) {
	l := newLab(t)
	imp := l.stagedCSV(t, "customers", "customers.csv", "Name\nCaf\xE9\n")
	l.drain(context.Background())
	got := resultOf(t, l.want(t, imp.ID, models.ImportProblems))
	if got.Problems.Count() != 1 || got.Problems.List[0].File != "customers.csv" || got.Problems.List[0].Line != 2 {
		t.Fatalf("problems %+v", got.Problems)
	}
	if CSVSource().Name() != models.ImportSourceCSV {
		t.Error("the source is not called csv")
	}
}

func TestCountingKeepsAFirstValueShort(t *testing.T) {
	l := newLab(t)
	long := strings.Repeat("é", maxFirst+5)
	imp := l.countedCSV(t, "products", "products.csv", "Name,Description\nTea,"+long+"\n")
	var found Found
	if err := json.Unmarshal([]byte(imp.Found), &found); err != nil {
		t.Fatal(err)
	}
	if got := found.Columns[1].First; got != strings.Repeat("é", maxFirst-1)+"…" || found.Fields != nil {
		t.Errorf("first %q, fields %v", got, found.Fields)
	}
}

func TestCountingACSVFileFails(t *testing.T) {
	l := newLab(t)
	imp := l.stagedCSV(t, "customers", "customers.csv", drawnCustomers)
	failingWhile(t, l.db, func() {
		if err := l.svc.Count(context.Background(), imp.ID); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("err = %v", err)
		}
	}, testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"})
}

func TestStagingACSVFileCannotLookForItself(t *testing.T) {
	l := newLab(t)
	failingWhile(t, l.db, func() {
		_, err := l.svc.Stage(context.Background(), l.alex, Upload{
			Source: models.ImportSourceCSV, Holds: "customers", Name: "c.csv", Data: []byte(drawnCustomers),
		})
		if !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("err = %v", err)
		}
	}, testsupport.Fault{Op: testsupport.Query, Table: "imports"})
}

func TestTheSQLiteBoundOfACSVFile(t *testing.T) {
	l := newLab(t)
	imp := l.countedCSV(t, "customers", "customers.csv", drawnCustomers)
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	ready := l.want(t, imp.ID, models.ImportReady)
	l.set(t, imp.ID, map[string]any{"dry_run_ms": 25_000})
	_, err := l.svc.Import(context.Background(), l.alex, imp.ID, ready.DryRunKey)
	if !db.SingleWriter(l.db) {
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if e, ok := apierr.As(err); !ok || e.Message != "This file takes 25 seconds to write, and BillCycle on SQLite "+
		"holds every other change meanwhile. Split it into smaller files, each with the row of column names first, "+
		"and import them one after another, or move to PostgreSQL first." {
		t.Errorf("err = %v", err)
	}
}
