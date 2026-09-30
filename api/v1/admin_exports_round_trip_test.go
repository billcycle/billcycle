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

package v1_test

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/imports"
)

// An export of everything brings a business back whole into a fresh
// BillCycle: the sample, with a check paid, a credit note applied and a
// quote approved since, each through the API as staff would, is exported;
// its import file is imported into an empty BillCycle, which is exported in
// turn. Every record of each kind the import file carries is as it was,
// field for field, but for what the file has no place for, with the
// records it names named by their own keys, as the two number them apart;
// what they come to agrees, currency by currency; and each sent document's
// PDF in the second export reads as it did in the first.
func TestAnExportOfEverythingComesBackWhole(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	alex := a.team()
	stop := a.working()
	a.importFile(alex, imports.Sample())
	a.since(alex)
	first := a.exportedEverything(alex)
	data, ok := first[imports.SampleName]
	if !ok {
		t.Fatalf("the export holds no %s", imports.SampleName)
	}
	// All that is compared of the first is read before the second is
	// made: on PostgreSQL, MySQL and MariaDB the second is the same
	// database, emptied.
	had, came := recordsIn(t, a.db), sumsIn(t, a.db)
	stop()

	b := newAPI(t, "http://localhost:8080")
	alexAgain := b.team()
	b.working()
	b.importFile(alexAgain, data)
	got := recordsIn(t, b.db)

	// BillCycle's own name, as on the invoice it made and sent when the
	// quote was approved, is a name nobody on Team has, which the file
	// leaves out: the import reads it as it does any left out, as the
	// Admin who imports, or nobody, as each field says.
	same := func(col, was, is string) bool {
		return strings.HasSuffix(col, "_by") && was == audit.System.Name && (is == "" || is == "Alex Rivera")
	}
	for _, table := range roundTables {
		t.Run(table, func(t *testing.T) {
			if len(had[table]) == 0 {
				t.Fatalf("no %s to compare", table)
			}
			lost, gained := apart(had[table], got[table])
			for _, d := range differences(lost, gained, same) {
				t.Error(d)
			}
		})
	}

	t.Run("what they come to", func(t *testing.T) {
		comes := sumsIn(t, b.db)
		for _, sum := range sums {
			if !slices.Equal(came[sum], comes[sum]) {
				t.Errorf("%s\n were %v\n  are %v", sum, came[sum], comes[sum])
			}
		}
	})

	t.Run("each sent document reads the same", func(t *testing.T) {
		second := b.exportedEverything(alexAgain)
		// The documents drawn: a file uploaded, which may be a PDF too, is
		// not the import file's to carry.
		drawn := func(files map[string][]byte) []string {
			var names []string
			for name := range files {
				if strings.HasSuffix(name, ".pdf") && !strings.HasPrefix(name, "files/") {
					names = append(names, name)
				}
			}
			slices.Sort(names)
			return names
		}
		names := drawn(first)
		if len(names) == 0 || !slices.Equal(names, drawn(second)) {
			t.Fatalf("the PDFs were %v\nand are %v", names, drawn(second))
		}
		for _, name := range names {
			if before, after := pdfText(t, first[name]), pdfText(t, second[name]); before != after {
				t.Errorf("%s read\n%s\nand reads\n%s", name, before, after)
			}
		}
	})
}

// team adds the sample's team, Alex Rivera, an Admin, and Sam Ortiz, in
// Billing, as a business moving its records sets up its team first, and is
// Alex signed in.
func (a *api) team() *http.Cookie {
	a.t.Helper()
	a.member("alex", "Alex Rivera", models.RoleAdmin, samPassword)
	a.member("sortiz", "Sam Ortiz", models.RoleBilling, patPassword)
	return a.signIn("alex", samPassword, computerUA)
}

// working runs the imports and the exports in the background, as main does,
// until stop, or the test, ends them.
func (a *api) working() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() { a.imports.Run(ctx) })
	wg.Go(func() { a.exports.Run(ctx) })
	stop = func() {
		cancel()
		wg.Wait()
	}
	a.t.Cleanup(stop)
	return stop
}

// importFile imports the import file data as cookie's page does: uploaded,
// counted, its dry run, then the import.
func (a *api) importFile(cookie *http.Cookie, data []byte) {
	a.t.Helper()
	rec := a.upload(importsPath, cookie, imports.SampleName, data, map[string]string{"source": "file"})
	expect(a.t, rec, http.StatusCreated, "")
	id := decode[importBody](a.t, rec).ID
	a.importUntil(cookie, id, models.ImportCounted)
	expect(a.t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/dry-runs", importsPath, id),
		cookie: cookie, body: map[string]any{}}), http.StatusOK, "")
	ready := a.importUntil(cookie, id, models.ImportReady)
	expect(a.t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/runs", importsPath, id), cookie: cookie,
		body: map[string]string{"key": ready.DryRunKey}}), http.StatusOK, "")
	a.importUntil(cookie, id, models.ImportImported)
}

// since is what the business did after the sample came: Kestrel Law paid
// most of an invoice by check, Harbor & Pine was given a credit note on
// another, applied to it, and approved its quote by phone.
func (a *api) since(cookie *http.Cookie) {
	a.t.Helper()
	slug := func(name string) string {
		var c models.Customer
		if err := a.db.Where("name = ?", name).Take(&c).Error; err != nil {
			a.t.Fatal(err)
		}
		return c.Slug
	}
	expect(a.t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: cookie,
		body: map[string]any{
			"customer": slug("Kestrel Law"), "amount": 150000, "method": "check", "reference": "4471",
			"invoices": []map[string]any{{"number": "INV-2026-0012", "amount": 150000}},
		}}), http.StatusCreated, "")
	expect(a.t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: cookie,
		body: map[string]any{
			"customer": slug("Harbor & Pine Dental"), "invoice": "INV-2026-0013",
			"reason": "The front desk's support missed a day", "amount": 12000, "taxable": true, "apply": true,
		}}), http.StatusCreated, "")
	var quote models.Quote
	if err := a.db.Where("number = ?", "QUO-2026-0007").Take(&quote).Error; err != nil {
		a.t.Fatal(err)
	}
	expect(a.t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/QUO-2026-0007/approve",
		cookie: cookie, body: map[string]any{
			"by": "Lena Fields", "how": "phone", "on": a.quoteToday(cookie), "version": quote.Version,
		}}), http.StatusOK, "")
}

// exportedEverything exports everything as cookie's page does, and is what
// its file holds, by the name of each file in it.
func (a *api) exportedEverything(cookie *http.Cookie) map[string][]byte {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: exportsPath + "/everything", cookie: cookie})
	expect(a.t, rec, http.StatusCreated, "")
	made := a.exportUntil(cookie, decode[exportBody](a.t, rec).ID)
	if made.Status != models.ExportMade {
		a.t.Fatalf("the export is %s: %s", made.Status, made.Problem)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d/file", exportsPath, made.ID), cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	z, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		a.t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			a.t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			a.t.Fatal(err)
		}
		out[f.Name] = b
	}
	return out
}

// roundTables are the tables of the records an import file of everything
// carries, and the counts the numbers go on from.
var roundTables = []string{
	"customers", "people", "customer_people", "customer_notes", "products", "custom_fields", "custom_values",
	"quotes", "quote_lines", "quote_taxes", "quote_decisions", "subscriptions", "subscription_lines", "invoices",
	"invoice_lines", "invoice_taxes", "projects", "project_tasks", "project_milestones", "time_entries", "payments",
	"payment_allocations", "credit_notes", "credit_note_taxes", "credit_note_allocations", "refunds",
	"refund_allocations", "earlier_links", "counters",
}

// refersTo is the table each column that holds another record's ID names it
// in. The comparison reads such a column as that record's own key, as the
// two databases number their records apart.
var refersTo = map[string]string{
	"customer_id": "customers", "person_id": "people", "invoice_id": "invoices", "quote_id": "quotes",
	"payment_id": "payments", "credit_note_id": "credit_notes", "refund_id": "refunds", "project_id": "projects",
	"task_id": "project_tasks", "milestone_id": "project_milestones", "product_id": "products",
	"subscription_id": "subscriptions", "field_id": "custom_fields", "required_when_id": "custom_fields",
	"staff_id": "staff", "author_id": "staff", "added_by_id": "staff", "created_by_id": "staff",
	"lead_id": "staff", "prepared_by_id": "staff", "recorded_by_id": "staff", "updated_by_id": "staff",
	"charged_by_id": "staff", "method_id": "payment_methods", "autopay_method_id": "payment_methods",
	"exemption_copy_id": "stored_files", "proof_file_id": "stored_files", "link_id": "document_links",
}

// unkept are the columns of a carried record that are not the record's but
// the database's: its own ID, the import that brought it, and when it last
// changed, which the import stamps.
var unkept = map[string]bool{"id": true, "import_id": true, "updated_at": true}

// workedOut are the columns of each table that the import file has no
// place for, which the import works out again, as for any file: when a
// custom field was added and an earlier link kept, which is when the
// import brings them; the moment credit was applied, of which the file
// keeps the day; and when a quote's customer was last reminded that it
// runs out, which the import sets to its own time for a quote still
// waiting whose reminder's day has come, and leaves empty for one
// answered. So once a sample quote's reminder day has come, the first
// import marks it reminded, the test approves it, and the second import,
// of an approved quote, leaves it empty.
var workedOut = map[string][]string{
	"custom_fields": {"created_at"}, "earlier_links": {"created_at"}, "payment_allocations": {"applied_at"},
	"credit_note_allocations": {"applied_at"}, "quotes": {"reminded_at"},
}

// sums are what the records of each kind come to, currency by currency.
var sums = []string{
	"SELECT currency, SUM(total), SUM(amount_paid), SUM(amount_credit) FROM invoices GROUP BY currency",
	"SELECT currency, SUM(amount), SUM(unapplied) FROM payments GROUP BY currency",
	"SELECT currency, SUM(total), SUM(unused) FROM credit_notes GROUP BY currency",
	"SELECT currency, SUM(total) FROM quotes GROUP BY currency",
	"SELECT COUNT(*), SUM(amount) FROM refunds",
	"SELECT COUNT(*), SUM(minutes) FROM time_entries",
}

// sumsIn is each of sums as gdb reads it.
func sumsIn(t *testing.T, gdb *gorm.DB) map[string][]string {
	t.Helper()
	out := make(map[string][]string, len(sums))
	for _, sum := range sums {
		out[sum] = rowsOf(t, gdb, sum)
	}
	return out
}

// recordsIn is every record of roundTables in gdb, each as its columns say
// it, those naming another record by its key, in no order.
func recordsIn(t *testing.T, gdb *gorm.DB) map[string][]string {
	t.Helper()
	keys := keysIn(t, gdb)
	out := map[string][]string{}
	for _, table := range roundTables {
		for _, r := range rowsAsMaps(t, gdb, "SELECT * FROM "+table) {
			fields := make([]string, 0, len(r))
			for col, v := range r {
				switch {
				case unkept[col] || slices.Contains(workedOut[table], col):
					continue
				case table == "custom_values" && col == "record_id":
					v = keyOf(keys, recordTable(keys, r["field_id"]), v)
				case col == "time_ref" && v != "":
					v = keyOf(keys, "time_refs", v)
				case refersTo[col] != "":
					v = keyOf(keys, refersTo[col], v)
				}
				fields = append(fields, col+"="+v)
			}
			sort.Strings(fields)
			out[table] = append(out[table], strings.Join(fields, "; "))
		}
	}
	return out
}

// recordTable is the table of the records the custom field with id holds
// values for, as its record kind names them.
func recordTable(keys map[string]map[string]string, id string) string {
	kind, _, _ := strings.Cut(keys["custom_fields"][id], "/")
	switch kind {
	case "credit_note":
		return "credit_notes"
	case "time":
		return "time_entries"
	}
	return kind + "s"
}

// keyOf is the record with id in table by its own key, or the ID itself,
// marked, when it is none of the records the comparison keys.
func keyOf(keys map[string]map[string]string, table, id string) string {
	if id == "null" {
		return id
	}
	if k, ok := keys[table][id]; ok {
		return table + ":" + k
	}
	return table + "#" + id
}

// keysIn is each record a carried record may name, by its ID, as its own
// key: what BillCycle shows it by.
func keysIn(t *testing.T, gdb *gorm.DB) map[string]map[string]string {
	t.Helper()
	keys := map[string]map[string]string{}
	read := func(table, query string, key func(r map[string]string) string) {
		keys[table] = map[string]string{}
		for _, r := range rowsAsMaps(t, gdb, query) {
			keys[table][r["id"]] = key(r)
		}
	}
	plain := func(col string) func(r map[string]string) string {
		return func(r map[string]string) string { return r[col] }
	}
	read("customers", "SELECT id, name FROM customers", plain("name"))
	read("people", "SELECT id, name, email FROM people", func(r map[string]string) string {
		return r["name"] + " <" + r["email"] + ">"
	})
	read("staff", "SELECT id, username FROM staff", plain("username"))
	read("quotes", "SELECT id, number FROM quotes", plain("number"))
	read("payments", "SELECT id, number FROM payments", plain("number"))
	read("credit_notes", "SELECT id, number FROM credit_notes", plain("number"))
	read("products", "SELECT id, name FROM products", plain("name"))
	read("projects", "SELECT id, name FROM projects", plain("name"))
	read("stored_files", "SELECT id, sha256 FROM stored_files", plain("sha256"))
	read("custom_fields", "SELECT id, record_kind, name FROM custom_fields", func(r map[string]string) string {
		return r["record_kind"] + "/" + r["name"]
	})
	read("invoices", "SELECT id, number, customer_id, title, issued_on FROM invoices", func(r map[string]string) string {
		if r["number"] != "null" && r["number"] != "" {
			return r["number"]
		}
		return "draft/" + keys["customers"][r["customer_id"]] + "/" + r["title"] + "/" + r["issued_on"]
	})
	// A line made from a project's time and the entries it bills share a
	// reference made afresh for them, which is the line's.
	read("time_refs", "SELECT time_ref AS id, invoice_id, line_no FROM invoice_lines WHERE time_ref <> ''",
		func(r map[string]string) string { return keys["invoices"][r["invoice_id"]] + "/" + r["line_no"] })
	read("subscriptions", "SELECT id, customer_id, name FROM subscriptions", func(r map[string]string) string {
		return keys["customers"][r["customer_id"]] + "/" + r["name"]
	})
	read("project_tasks", "SELECT id, project_id, name FROM project_tasks", func(r map[string]string) string {
		return keys["projects"][r["project_id"]] + "/" + r["name"]
	})
	read("project_milestones", "SELECT id, project_id, name FROM project_milestones",
		func(r map[string]string) string { return keys["projects"][r["project_id"]] + "/" + r["name"] })
	read("refunds", "SELECT id, payment_id, refunded_on, amount FROM refunds", func(r map[string]string) string {
		return keys["payments"][r["payment_id"]] + "/" + r["refunded_on"] + "/" + r["amount"]
	})
	documents := map[string]string{
		models.LinkInvoice: "invoices", models.LinkQuote: "quotes", models.LinkReceipt: "payments",
		models.DocumentCreditNote: "credit_notes",
	}
	read("document_links", "SELECT id, kind, document_id, email FROM document_links", func(r map[string]string) string {
		return r["kind"] + "/" + keys[documents[r["kind"]]][r["document_id"]] + "/" + r["email"]
	})
	return keys
}

// rowsAsMaps is what query reads from gdb, each row its columns' values as
// text: NULL as null, a moment in UTC to the second, as the import file
// writes one.
func rowsAsMaps(t *testing.T, gdb *gorm.DB, query string) []map[string]string {
	t.Helper()
	rows, err := gdb.Raw(query).Rows()
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for rows.Next() {
		values := make([]any, len(cols))
		into := make([]any, len(cols))
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			t.Fatal(err)
		}
		r := make(map[string]string, len(cols))
		for i, col := range cols {
			r[strings.ToLower(col)] = text(values[i])
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// rowsOf is what query reads from gdb, each row its values as text, the
// rows in the order read.
func rowsOf(t *testing.T, gdb *gorm.DB, query string) []string {
	t.Helper()
	var out []string
	for _, r := range rowsAsMaps(t, gdb, query) {
		fields := make([]string, 0, len(r))
		for col, v := range r {
			fields = append(fields, col+"="+v)
		}
		sort.Strings(fields)
		out = append(out, strings.Join(fields, " "))
	}
	sort.Strings(out)
	return out
}

// text is a value a database read, as text.
func text(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case []byte:
		return string(v)
	case time.Time:
		return v.UTC().Format(time.RFC3339)
	}
	return fmt.Sprint(v)
}

// apart is what of had is not in got (lost), and what of got was not in had
// (gained), each counted as often as it is in one more than the other.
func apart(had, got []string) (lost, gained []string) {
	counts := map[string]int{}
	for _, r := range had {
		counts[r]++
	}
	for _, r := range got {
		counts[r]--
	}
	for r, n := range counts {
		for ; n > 0; n-- {
			lost = append(lost, r)
		}
		for ; n < 0; n++ {
			gained = append(gained, r)
		}
	}
	slices.Sort(lost)
	slices.Sort(gained)
	return lost, gained
}

// differences says how each record lost differs from the record gained
// most like it, by the fields that differ but for those same lets be, and
// what was lost or gained whole.
func differences(lost, gained []string, same func(col, was, is string) bool) []string {
	fields := func(r string) map[string]string {
		out := map[string]string{}
		for _, f := range strings.Split(r, "; ") {
			k, v, _ := strings.Cut(f, "=")
			out[k] = v
		}
		return out
	}
	var out []string
	used := map[int]bool{}
	for _, l := range lost {
		was := fields(l)
		best, fewest := -1, 0
		var apartBy []string
		for i, g := range gained {
			if used[i] {
				continue
			}
			is := fields(g)
			var by []string
			for k, v := range was {
				if is[k] != v && !same(k, v, is[k]) {
					by = append(by, fmt.Sprintf("%s %q, now %q", k, v, is[k]))
				}
			}
			if best < 0 || len(by) < fewest {
				best, fewest, apartBy = i, len(by), by
			}
		}
		if best < 0 || fewest > len(was)/2 {
			out = append(out, "lost: "+l)
			continue
		}
		used[best] = true
		if fewest == 0 {
			continue
		}
		slices.Sort(apartBy)
		out = append(out, "changed: "+strings.Join(apartBy, "; ")+"\n  in "+l)
	}
	for i, g := range gained {
		if !used[i] {
			out = append(out, "gained: "+g)
		}
	}
	return out
}

// The parts of a PDF pdfText reads.
var (
	pdfObject    = regexp.MustCompile(`(\d+) 0 obj\b`)
	pdfStream    = regexp.MustCompile(`stream\r?\n`)
	pdfLength    = regexp.MustCompile(`/Length (\d+)\b`)
	pdfRange     = regexp.MustCompile(`<([0-9A-F]{4})><([0-9A-F]{4})><([0-9A-F]+)>`)
	pdfFont      = regexp.MustCompile(`/(F\d+) (\d+) 0 R`)
	pdfToUnicode = regexp.MustCompile(`/ToUnicode (\d+) 0 R`)
	pdfDrawn     = regexp.MustCompile(`[\d.-]+ ([\d.-]+) TD|/(F\d+) [\d.]+ Tf|\[([^\]]*)\] TJ`)
	pdfCode      = regexp.MustCompile(`<([0-9A-F]*)>`)
	pdfSpace     = regexp.MustCompile(`\s+`)
)

// pdfText is the words on a PDF the server drew, as the end-to-end tests
// read them (e2e/pdf.ts): every piece of text in the order it was drawn,
// those on one line run together and the lines joined by single spaces.
// Only as much of PDF is read as the server's own PDFs need: each page's
// text compressed, each piece where it starts (x y TD) and as the numbers
// of glyphs in a font, beside which a ToUnicode map says which character
// each number is.
func pdfText(t *testing.T, pdf []byte) string {
	t.Helper()
	raw := string(pdf)
	type object struct{ number, body string }
	var all []object
	byNumber := map[string]string{}
	for _, m := range pdfObject.FindAllStringSubmatchIndex(raw, -1) {
		body := raw[m[0]:]
		if end := strings.Index(body, "endobj"); end >= 0 {
			body = body[:end]
		}
		all = append(all, object{raw[m[2]:m[3]], body})
		byNumber[raw[m[2]:m[3]]] = body
	}
	stream := func(obj string) string {
		start := pdfStream.FindStringIndex(obj)
		end := strings.LastIndex(obj, "endstream")
		if start == nil || end < 0 {
			return ""
		}
		dictionary := obj[:start[0]]
		from := start[0] + strings.Index(obj[start[0]:], "\n") + 1
		body := strings.TrimSuffix(strings.TrimSuffix(obj[from:end], "\n"), "\r")
		if m := pdfLength.FindStringSubmatch(dictionary); m != nil {
			n, _ := strconv.Atoi(m[1])
			body = obj[from : from+n]
		}
		if !strings.Contains(dictionary, "/FlateDecode") {
			return body
		}
		r, err := zlib.NewReader(strings.NewReader(body))
		if err != nil {
			t.Fatalf("a PDF's stream: %v", err)
		}
		out, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("a PDF's stream: %v", err)
		}
		return string(out)
	}
	fonts := map[string]map[string]string{}
	for _, obj := range all {
		for _, f := range pdfFont.FindAllStringSubmatch(obj.body, -1) {
			m := pdfToUnicode.FindStringSubmatch(byNumber[f[2]])
			if m == nil {
				continue
			}
			glyphs := map[string]string{}
			for _, r := range pdfRange.FindAllStringSubmatch(stream(byNumber[m[1]]), -1) {
				var units []uint16
				for i := 0; i+4 <= len(r[3]); i += 4 {
					u, _ := strconv.ParseUint(r[3][i:i+4], 16, 16)
					units = append(units, uint16(u))
				}
				from, _ := strconv.ParseUint(r[1], 16, 16)
				to, _ := strconv.ParseUint(r[2], 16, 16)
				for n := from; n <= to; n++ {
					glyphs[fmt.Sprintf("%04X", n)] = string(utf16.Decode(units))
				}
			}
			fonts[f[1]] = glyphs
		}
	}
	var said strings.Builder
	for _, obj := range all {
		content := stream(obj.body)
		if !strings.Contains(content, " TJ") {
			continue
		}
		font, y := map[string]string{}, ""
		for _, m := range pdfDrawn.FindAllStringSubmatch(content, -1) {
			switch {
			case m[1] != "":
				if m[1] != y {
					said.WriteString(" ")
				}
				y = m[1]
			case m[2] != "":
				font = fonts[m[2]]
			default:
				for _, code := range pdfCode.FindAllStringSubmatch(m[3], -1) {
					for i := 0; i+4 <= len(code[1]); i += 4 {
						said.WriteString(font[code[1][i:i+4]])
					}
				}
			}
		}
	}
	return strings.TrimSpace(pdfSpace.ReplaceAllString(said.String(), " "))
}
