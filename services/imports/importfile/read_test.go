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

package importfile_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/imports/importfile"
)

// entry is a member of a ZIP a test makes: its name, and what it holds.
type entry struct{ name, data string }

// zipOf is a ZIP holding entries, in order, a name given twice included.
func zipOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := z.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		// A record a test writes over several lines of its source is one
		// line of the member, as a record always is.
		if _, err := w.Write([]byte(flat.ReplaceAllString(e.data, " "))); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// manifestOf is a manifest counting counts, a JSON object's members, with
// totals, another's.
func manifestOf(counts, totals string) entry {
	return entry{importfile.ManifestName, `{"format": "billcycle-import", "version": 1, "written_by": "A test",
		"written_at": "2026-12-04T10:15:00-05:00", "counts": {` + counts + `}, "totals": {` + totals + `}}`}
}

// customer is a customers.jsonl line for the customer id, with more, a
// JSON object's members, added.
func customer(id, more string) string {
	line := `{"id": "` + id + `", "name": "Customer ` + id + `", "contact": {"name": "Dana", "email": "` + id +
		`@example.com"}, "terms_days": 30, "currency": "USD"`
	if more != "" {
		line += ", " + more
	}
	return line + "}"
}

// flat finds where a record a test writes over several lines breaks, as a
// line of a file never does.
var flat = regexp.MustCompile(`\n\t+`)

// listed are the problems as a page lists them.
func listed(ps importfile.Problems) []string {
	out := make([]string, len(ps.List))
	for i, p := range ps.List {
		out[i] = p.String()
	}
	return out
}

func TestRead(t *testing.T) {
	one := manifestOf(`"customers": 1`, "")
	for _, tc := range []struct {
		name string
		file []byte
		want []string
	}{
		{"one customer", zipOf(t, one, entry{"customers.jsonl", customer("c1", "") + "\n"}), nil},
		{"blank lines and no end of line", zipOf(t, one, entry{"customers.jsonl", "\n  \n" + customer("c1", "")}), nil},
		{"windows ends of lines", zipOf(t, one, entry{"customers.jsonl", customer("c1", "") + "\r\n"}), nil},
		{"not a zip", []byte("customers"), []string{"This is not a ZIP file, which an import file is."}},
		{"no manifest", zipOf(t, entry{"customers.jsonl", customer("c1", "")}),
			[]string{"The file holds no manifest.json, which says what it is."}},
		{"a member it does not read", zipOf(t, one, entry{"customers.jsonl", customer("c1", "")},
			entry{"files/logo.png", "png"}, entry{"expenses.jsonl", "{}"}), []string{
			"files/logo.png: this is not part of an import file this BillCycle reads.",
			"expenses.jsonl: this is not part of an import file this BillCycle reads.",
		}},
		{"a member twice", zipOf(t, one, entry{"customers.jsonl", customer("c1", "")},
			entry{"customers.jsonl", customer("c2", "")}), []string{"customers.jsonl: the file holds it twice."}},
		{"manifest not json", zipOf(t, entry{importfile.ManifestName, "{"}), []string{"manifest.json: it is not JSON."}},
		{"manifest not utf-8", zipOf(t, entry{importfile.ManifestName, "{\"format\": \"\xff\"}"}),
			[]string{"manifest.json: it is not text in UTF-8."}},
		{"manifest too long", zipOf(t, entry{importfile.ManifestName, strings.Repeat(" ", importfile.MaxLine+1)}),
			[]string{"manifest.json: it is longer than 1 MB, the most a manifest may be."}},
		{"another format", zipOf(t, entry{importfile.ManifestName, `{"format": "dump", "version": 1}`}),
			[]string{`manifest.json: its format is "dump", and an import file's is "billcycle-import".`}},
		{"a newer version", zipOf(t, entry{importfile.ManifestName, `{"format": "billcycle-import", "version": 2}`}),
			[]string{"manifest.json: this file is version 2, and this BillCycle reads up to version 1. " +
				"Update BillCycle, then import it."}},
		{"manifest's own problems", zipOf(t, entry{importfile.ManifestName, `{"version": 0, "written_at": "Dec 4",
			"counts": {"customers": 0, "customers": 1}, "totals": {"invoices": []}, "by": "me"}`}), []string{
			"manifest.json: written_at is not a time written as 2026-12-04T10:15:00-05:00.",
			"manifest.json: counts.customers is given twice.",
			"manifest.json: totals.invoices should be an object.",
			"manifest.json: by is not a field this BillCycle reads.",
			"manifest.json: format is missing.",
			"manifest.json: written_by is missing.",
			"manifest.json: version is 0, and an import file's versions start at 1.",
		}},
		{"manifest without a version", zipOf(t, entry{importfile.ManifestName, `{"format": "billcycle-import",
			"written_by": "A test", "written_at": "2026-12-04T10:15:00-05:00", "counts": {}, "totals": {}}`}),
			[]string{"manifest.json: version is missing."}},
		{"counts that differ", zipOf(t, manifestOf(`"customers": 2, "expenses": 0`, ""),
			entry{"customers.jsonl", customer("c1", "")}, entry{"products.jsonl", `{"id": "p1", "name": "Care",
				"kind": "service", "price": "79.00", "currency": "USD", "taxable": false}`}), []string{
			"manifest.json: counts gives 2 customers, and customers.jsonl holds 1.",
			"manifest.json: counts names expenses, which this BillCycle does not read.",
			"manifest.json: counts does not give the products, and products.jsonl holds 1.",
		}},
		{"totals that are not amounts", zipOf(t, manifestOf("", `"invoices": {"XYZ": {"total": "1.00",
			"outstanding": "0", "open": 0}, "JPY": {"total": "1.50", "outstanding": "1", "open": 1}},
			"payments": {"USD": {"amount": "1.005", "unapplied": "0.00"}},
			"credit_notes": {"JPY": {"total": "1", "unused": "0.5"}}, "refunds": {"USD": {"amount": "0.001"}},
			"quotes": {"JPY": {"total": "0.5"}}, "subscriptions": {"JPY": {"amount": "0.5"}}`)),
			[]string{
				"manifest.json: totals.invoices.JPY.total has more places than JPY has.",
				"manifest.json: totals.invoices.XYZ is not a currency BillCycle bills in.",
				"manifest.json: totals.payments.USD.amount has more places than USD has.",
				"manifest.json: totals.credit_notes.JPY.unused has more places than JPY has.",
				"manifest.json: totals.refunds.USD.amount has more places than USD has.",
				"manifest.json: totals.quotes.JPY.total has more places than JPY has.",
				"manifest.json: totals.subscriptions.JPY.amount has more places than JPY has.",
			}},
		{"totals with a field missing", zipOf(t, manifestOf("", `"payments": {"USD": {"amount": "1.00"}}`)),
			[]string{"manifest.json: totals.payments.USD.unapplied is missing."}},
		{"a line that is not json", zipOf(t, one, entry{"customers.jsonl", `{"id": "c1"`}),
			[]string{"customers.jsonl, line 1: the line is not JSON."}},
		{"a line that is not utf-8", zipOf(t, one, entry{"customers.jsonl", "{\"id\": \"\xff\"}"}),
			[]string{"customers.jsonl, line 1: the line is not text in UTF-8."}},
		{"a byte order mark", zipOf(t, one, entry{"customers.jsonl", "\xef\xbb\xbf" + customer("c1", "")}),
			[]string{"customers.jsonl, line 1: the file starts with a byte order mark, which an import file never has."}},
		{"a line that is no object", zipOf(t, one, entry{"customers.jsonl", `[1, 2]`}),
			[]string{"customers.jsonl, line 1: it should be a JSON object."}},
		{"a line too long", zipOf(t, one, entry{"customers.jsonl", strings.Repeat(" ", importfile.MaxLine+100<<10) + "\n" +
			customer("c1", "")}), []string{
			"customers.jsonl, line 1: the line is longer than 1 MB, the most a line may be.",
			"manifest.json: counts gives 1 customers, and customers.jsonl holds 2.",
		}},
		{"a field it does not read, and one given twice", zipOf(t, one, entry{"customers.jsonl",
			customer("c1", `"website": "x", "phone": "1", "phone": "2", "address": {"line3": "Floor 2"}`)}),
			[]string{
				"customers.jsonl, line 1, c1: website is not a field this BillCycle reads.",
				"customers.jsonl, line 1, c1: phone is given twice.",
				"customers.jsonl, line 1, c1: address.line3 is not a field this BillCycle reads.",
			}},
		{"wrong types", zipOf(t, one, entry{"customers.jsonl", `{"id": 7, "name": "Acme", "contact": [],
			"terms_days": "30", "currency": "USD", "tax_exempt": "yes", "people": {}, "send_to": "a@example.com",
			"notes": [1], "fields": "x"}`}), []string{
			"customers.jsonl, line 1: id should be text.",
			"customers.jsonl, line 1: contact should be an object.",
			"customers.jsonl, line 1: terms_days should be a whole number.",
			"customers.jsonl, line 1: tax_exempt should be true or false.",
			"customers.jsonl, line 1: people should be a list.",
			"customers.jsonl, line 1: send_to should be a list.",
			"customers.jsonl, line 1: notes[1] should be an object.",
			"customers.jsonl, line 1: fields should be an object.",
		}},
		{"null is left out", zipOf(t, one, entry{"customers.jsonl", customer("c1", `"phone": null`)}), nil},
		{"required left out, null or empty", zipOf(t, one, entry{"customers.jsonl", `{"id": "c1",
			"name": " ", "contact": {"name": "Dana", "email": null}, "currency": "USD"}`}), []string{
			"customers.jsonl, line 1, c1: name is empty.",
			"customers.jsonl, line 1, c1: contact.email is missing.",
			"customers.jsonl, line 1, c1: terms_days is missing.",
		}},
		{"values that are not what they say", zipOf(t, one, entry{"customers.jsonl", customer("c1",
			`"phone": "`+strings.Repeat("5", 65)+`", "since": "2026-02-30", "archived_at": "2026-12-04 10:15",
			"send_to": ["office@example.com", 7, "not an address"], "added_by": "`+strings.Repeat("u", 65)+`",
			"people": [{"name": "Jamie", "email": "jamie@example.com", "role": "boss"}]`)}), []string{
			"customers.jsonl, line 1, c1: phone is longer than 64 characters.",
			"customers.jsonl, line 1, c1: since is not a day written as 2026-12-04.",
			"customers.jsonl, line 1, c1: archived_at is not a time written as 2026-12-04T10:15:00-05:00.",
			"customers.jsonl, line 1, c1: send_to[2] should be text.",
			"customers.jsonl, line 1, c1: send_to[3] is not an email address.",
			"customers.jsonl, line 1, c1: added_by is longer than 64 characters.",
			`customers.jsonl, line 1, c1: people[1].role is "boss", which is not one of owner, pays, quotes, email.`,
		}},
		{"an address that is not one", zipOf(t, one, entry{"customers.jsonl",
			strings.Replace(customer("c1", ""), "c1@example.com", "c1 at example", 1)}),
			[]string{"customers.jsonl, line 1, c1: contact.email is not an email address."}},
		{"an id too long", zipOf(t, one, entry{"customers.jsonl", customer(strings.Repeat("c", 65), "")}),
			[]string{"customers.jsonl, line 1, " + strings.Repeat("c", 65) + ": id should be from 1 to 64 characters."}},
		{"an id twice", zipOf(t, manifestOf(`"customers": 2`, ""), entry{"customers.jsonl",
			customer("c1", "") + "\n" + customer("c1", "")}), []string{"customers.jsonl, line 2, c1: line 1 has the same id."}},
		{"amounts that are not amounts", zipOf(t, manifestOf(`"products": 1`, ""), entry{"products.jsonl",
			`{"id": "p1", "name": "Care", "kind": "service", "price": "1,200.00", "currency": "USD", "taxable": true}`}),
			[]string{"products.jsonl, line 1, p1: price is not an amount written as 1234.50."}},
		{"quantities, percentages and refs", zipOf(t, manifestOf(`"customers": 1, "tax_rates": 1, "invoices": 1`, ""),
			entry{"customers.jsonl", customer("c1", "")},
			entry{"tax_rates.jsonl", `{"id": "t1", "name": "Sales tax", "rate": "100.5"}`},
			entry{"invoices.jsonl", `{"id": "i1", "customer": "c2", "status": "draft", "issued_on": "2026-12-01",
				"due_on": "2026-12-31", "terms_days": 30, "currency": "USD", "lines": [{"kind": "item",
				"product": "p9", "description": "Care", "quantity": "1.2345", "unit_price": "79.00",
				"taxable": true, "amount": "79.00"}, {"kind": "discount", "taxable": false, "discount_percent": "-5",
				"amount": "0"}], "taxes": [{"tax_rate": "", "base": "79.00", "amount": "1.00"}],
				"subtotal": "79.00", "tax": "1.00", "total": "80.00"}`}), []string{
			"tax_rates.jsonl, line 1, t1: rate is not a percentage from 0 to 100 written as 6.25, with 3 places at most.",
			"invoices.jsonl, line 1, i1: lines[1].quantity is not a quantity written as 1.5, with 3 places at most.",
			"invoices.jsonl, line 1, i1: lines[2].discount_percent is not a percentage from 0 to 100 written as 6.25, " +
				"with 3 places at most.",
			"invoices.jsonl, line 1, i1: taxes[1].tax_rate is empty.",
			"invoices.jsonl, line 1, i1: customer names c2, which customers.jsonl does not hold.",
			"invoices.jsonl, line 1, i1: lines[1].product names p9, which products.jsonl does not hold.",
		}},
		{"a list that is empty", zipOf(t, manifestOf(`"customers": 1, "invoices": 1`, ""),
			entry{"customers.jsonl", customer("c1", "")}, entry{"invoices.jsonl", `{"id": "i1", "customer": "c1",
				"status": "draft", "issued_on": "2026-12-01", "due_on": "2026-12-31", "terms_days": 30,
				"currency": "USD", "lines": [], "subtotal": "0.00", "tax": "0.00", "total": "0.00"}`}),
			[]string{"invoices.jsonl, line 1, i1: lines is empty."}},
		{"a ref of a payment's allocation", zipOf(t, manifestOf(`"customers": 1, "payments": 1`, ""),
			entry{"customers.jsonl", customer("c1", "")}, entry{"payments.jsonl", `{"id": "p1", "customer": "c1",
				"method": "check", "amount": "10.00", "currency": "USD", "received_on": "2026-12-01",
				"status": "succeeded", "allocations": [{"invoice": "i1", "amount": "10.00"}]}`}),
			[]string{"payments.jsonl, line 1, p1: allocations[1].invoice names i1, which invoices.jsonl does not hold."}},
		{"a late fee, and a rate its tax names", zipOf(t, manifestOf(`"customers": 1, "invoices": 1`, ""),
			entry{"customers.jsonl", customer("c1", "")}, entry{"invoices.jsonl", `{"id": "i1", "customer": "c1",
				"status": "due", "number": "INV-1", "issued_on": "2026-12-01", "due_on": "2026-12-31",
				"terms_days": 30, "currency": "USD", "lines": [{"kind": "item", "taxable": false, "amount": "0.00"}],
				"late_fees": [{"number": "1", "added_at": "2026-12-06", "amount": "25.00", "total": "26.50",
				"taxes": [{"tax_rate": "t9", "amount": "1.50"}], "removed_by": "alex"}],
				"subtotal": "0.00", "tax": "0.00", "total": "0.00"}`}), []string{
			"invoices.jsonl, line 1, i1: late_fees[1].number should be a whole number.",
			"invoices.jsonl, line 1, i1: late_fees[1].added_at is not a time written as 2026-12-04T10:15:00-05:00.",
			"invoices.jsonl, line 1, i1: late_fees[1].added_on is missing.",
			"invoices.jsonl, line 1, i1: late_fees[1].taxes[1].tax_rate names t9, which tax_rates.jsonl does not hold.",
		}},
		{"custom fields, and what records hold in them", zipOf(t,
			manifestOf(`"customers": 1, "custom_fields": 2`, ""),
			entry{"customers.jsonl", customer("c1", `"fields": {"f1": "PO-1", "f2": [1, "a"], "f3": 7, "f1": "PO-2",
				"f4": null, "f9": true}`)},
			entry{"custom_fields.jsonl", `{"id": "f1", "record": "invoice", "name": "PO number", "kind": "text"}` + "\n" +
				`{"id": "f2", "record": "project", "name": "Tags", "kind": "several_of", "choices": ["a", 2],
				"on_pdf": "yes"}`}), []string{
			"customers.jsonl, line 1, c1: fields.f2[1] should be text.",
			"customers.jsonl, line 1, c1: fields.f3 should be text, true or false, or a list of text.",
			"customers.jsonl, line 1, c1: fields.f1 is given twice.",
			`custom_fields.jsonl, line 2, f2: record is "project", which is not one of customer, invoice, quote, ` +
				"payment.",
			"custom_fields.jsonl, line 2, f2: choices[2] should be text.",
			"custom_fields.jsonl, line 2, f2: on_pdf should be true or false.",
			"customers.jsonl, line 1, c1: fields names f9, which custom_fields.jsonl does not hold.",
		}},
		{"earlier links that are not paths", zipOf(t, manifestOf(`"customers": 1, "invoices": 2`, ""),
			entry{"customers.jsonl", customer("c1", "")}, entry{"invoices.jsonl", `{"id": "i1", "customer": "c1",
				"status": "draft", "issued_on": "2026-12-01", "due_on": "2026-12-31", "terms_days": 30,
				"currency": "USD", "lines": [{"kind": "item", "taxable": false, "amount": "0.00"}],
				"subtotal": "0.00", "tax": "0.00", "total": "0.00", "earlier_links": ["/billing/view/7f3a?k=a%20b",
				"billing/view/7f3a", 7, "/billing/view/` + strings.Repeat("7", 1990) + `", "/billing/view/7f3a%zz"]}` +
				"\n" + `{"id": "i2", "customer": "c1", "status": "draft", "issued_on": "2026-12-01",
				"due_on": "2026-12-31", "terms_days": 30, "currency": "USD", "lines": [{"kind": "item",
				"taxable": false, "amount": "0.00"}], "subtotal": "0.00", "tax": "0.00", "total": "0.00",
				"earlier_links": "/billing/view/7f3a"}`}), []string{
			`invoices.jsonl, line 1, i1: earlier_links[2] does not start with "/", as a path does.`,
			"invoices.jsonl, line 1, i1: earlier_links[3] should be text.",
			"invoices.jsonl, line 1, i1: earlier_links[4] is longer than 2000 characters.",
			`invoices.jsonl, line 1, i1: earlier_links[5] has a "%" that is not followed by two hexadecimal digits.`,
			"invoices.jsonl, line 2, i2: earlier_links should be a list.",
		}},
		{"too many earlier links", zipOf(t, manifestOf(`"customers": 1, "quotes": 1`, ""),
			entry{"customers.jsonl", customer("c1", "")}, entry{"quotes.jsonl", `{"id": "q1", "customer": "c1",
				"number": "QUO-1", "status": "draft", "issued_on": "2026-12-01", "valid_until": "2026-12-31",
				"currency": "USD", "lines": [{"kind": "item", "taxable": false, "amount": "0.00"}],
				"subtotal": "0.00", "tax": "0.00", "total": "0.00", "monthly_total": "0.00",
				"earlier_links": ["/a", "/b", "/c", "/d", "/e", "/f"]}`}),
			[]string{"quotes.jsonl, line 1, q1: earlier_links holds 6 paths, and 5 at most are kept."}},
		{"earlier links' hashes that are not hashes", zipOf(t, manifestOf(`"customers": 1, "quotes": 3`, ""),
			entry{"customers.jsonl", customer("c1", "")}, entry{"quotes.jsonl", `{"id": "q1", "customer": "c1",
				"number": "QUO-1", "status": "pending", "issued_on": "2026-12-01", "valid_until": "2026-12-31",
				"currency": "USD", "lines": [{"kind": "item", "taxable": false, "amount": "0.00"}],
				"subtotal": "0.00", "tax": "0.00", "total": "0.00", "monthly_total": "0.00",
				"earlier_link_hashes": ["` + strings.Repeat("0a", 32) + `", "` + strings.Repeat("0A", 32) + `", 7,
				"` + strings.Repeat("0a", 31) + `", "` + strings.Repeat("0g", 32) + `"]}` + "\n" + `{"id": "q2",
				"customer": "c1", "number": "QUO-2", "status": "pending", "issued_on": "2026-12-01",
				"valid_until": "2026-12-31", "currency": "USD", "lines": [{"kind": "item", "taxable": false,
				"amount": "0.00"}], "subtotal": "0.00", "tax": "0.00", "total": "0.00", "monthly_total": "0.00",
				"earlier_link_hashes": ["a", "b", "c", "d", "e", "f"]}` + "\n" + `{"id": "q3",
				"customer": "c1", "number": "QUO-3", "status": "pending", "issued_on": "2026-12-01",
				"valid_until": "2026-12-31", "currency": "USD", "lines": [{"kind": "item", "taxable": false,
				"amount": "0.00"}], "subtotal": "0.00", "tax": "0.00", "total": "0.00", "monthly_total": "0.00",
				"earlier_link_hashes": "a"}`}), []string{
			"quotes.jsonl, line 1, q1: earlier_link_hashes[2] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 1, q1: earlier_link_hashes[3] should be text.",
			"quotes.jsonl, line 1, q1: earlier_link_hashes[4] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 1, q1: earlier_link_hashes[5] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 2, q2: earlier_link_hashes holds 6 hashes, and 5 at most are kept.",
			"quotes.jsonl, line 2, q2: earlier_link_hashes[1] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 2, q2: earlier_link_hashes[2] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 2, q2: earlier_link_hashes[3] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 2, q2: earlier_link_hashes[4] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 2, q2: earlier_link_hashes[5] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 2, q2: earlier_link_hashes[6] is not a SHA-256 hash written as 64 lowercase " +
				"hexadecimal digits.",
			"quotes.jsonl, line 3, q3: earlier_link_hashes should be a list.",
		}},
		{"a ref too long", zipOf(t, manifestOf(`"customers": 1, "payments": 1`, ""),
			entry{"customers.jsonl", customer("c1", "")}, entry{"payments.jsonl", `{"id": "p1", "customer": "` +
				strings.Repeat("c", 65) + `", "method": "check", "amount": "10.00", "currency": "USD", ` +
				`"received_on": "2026-12-01", "status": "succeeded"}`}), []string{
			"payments.jsonl, line 1, p1: customer should be from 1 to 64 characters.",
			"payments.jsonl, line 1, p1: customer names " + strings.Repeat("c", 65) +
				", which customers.jsonl does not hold.",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ps := importfile.Read(tc.file)
			if got := listed(ps); !slices.Equal(got, tc.want) {
				t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

// A text BillCycle counts in characters, as a custom field's name, is
// counted so as it is read, however many bytes its letters take, so that
// what BillCycle kept is read back; and a refund made at the provider, as
// BillCycle records one, is read with its reason.
func TestReadTakesWhatBillCycleKeeps(t *testing.T) {
	field := func(name string) []byte {
		return zipOf(t, manifestOf(`"custom_fields": 1`, ""), entry{"custom_fields.jsonl",
			`{"id": "f1", "record": "customer", "name": "` + name + `", "kind": "text"}`})
	}
	refund := zipOf(t, manifestOf(`"customers": 1, "payments": 1, "refunds": 1`, ""),
		entry{"customers.jsonl", customer("c1", "")}, entry{"payments.jsonl", `{"id": "p1", "customer": "c1",
			"method": "card", "amount": "10.00", "currency": "USD", "received_on": "2026-12-01",
			"status": "refunded"}`}, entry{"refunds.jsonl", `{"id": "r1", "payment": "p1", "amount": "10.00",
			"reason": "at_provider", "refunded_on": "2026-12-02"}`})
	for _, tc := range []struct {
		name string
		file []byte
		want []string
	}{
		{"a hundred letters of two bytes", field(strings.Repeat("é", 100)), nil},
		{"one letter more", field(strings.Repeat("é", 101)),
			[]string{"custom_fields.jsonl, line 1, f1: name is longer than 100 characters."}},
		{"a refund made at the provider", refund, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ps := importfile.Read(tc.file)
			if got := listed(ps); !slices.Equal(got, tc.want) {
				t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestReadKeepsWhatItReads(t *testing.T) {
	f, ps := importfile.Read(zipOf(t, manifestOf(`"customers": 2`, ""), entry{"customers.jsonl",
		customer("c1", `"address": {"city": "Portland"}, "people": [{"name": "Jamie", "email": "j@example.com",
		"role": "pays", "title": "Bookkeeper"}]`) + "\n\n" + customer("c2", `"phone": 5`)}))
	if ps.Count() != 1 {
		t.Fatalf("problems: %v", listed(ps))
	}
	if f.Len("customers") != 2 || f.Len("quotes") != 0 {
		t.Fatalf("customers %d, quotes %d", f.Len("customers"), f.Len("quotes"))
	}
	c := f.Customers[0]
	if c.At != 1 || c.Address == nil || c.Address.City != "Portland" || c.People[0].Role != "pays" ||
		c.People[0].Title != "Bookkeeper" || c.TermsDays != 30 {
		t.Errorf("first customer: %+v", c)
	}
	if f.Customers[1].At != 3 || f.Customers[1].ID != "c2" {
		t.Errorf("second customer at line %d, id %q", f.Customers[1].At, f.Customers[1].ID)
	}
}

func TestReadKeepsWhatRecordsHoldInCustomFields(t *testing.T) {
	f, ps := importfile.Read(zipOf(t, manifestOf(`"customers": 1, "custom_fields": 3`, ""),
		entry{"customers.jsonl", customer("c1", `"fields": {"f1": "PO-1", "f2": true, "f3": ["Backups", "Phones"],
			"f4": null}`)},
		entry{"custom_fields.jsonl", `{"id": "f1", "record": "customer", "name": "PO", "kind": "text"}
{"id": "f2", "record": "customer", "name": "VIP", "kind": "yes_no", "in_portal": true}
{"id": "f3", "record": "customer", "name": "Services", "kind": "several_of", "choices": ["Backups", "Phones"]}`}))
	if ps.Count() > 0 {
		t.Fatalf("problems: %v", listed(ps))
	}
	want := importfile.Fields{"f1": "PO-1", "f2": true, "f3": []string{"Backups", "Phones"}}
	if got := f.Customers[0].Fields; !reflect.DeepEqual(got, want) {
		t.Errorf("fields = %#v, want %#v", got, want)
	}
	if cf := f.CustomFields[2]; cf.At != 3 || cf.Kind != "several_of" ||
		!slices.Equal(cf.Choices, []string{"Backups", "Phones"}) || !f.CustomFields[1].InPortal {
		t.Errorf("custom fields: %+v", f.CustomFields)
	}
}

func TestDrop(t *testing.T) {
	f := &importfile.File{Customers: []importfile.Customer{{ID: "c1"}}, Products: []importfile.Product{{ID: "p1"}}}
	f.Drop("customers")
	// A kind this BillCycle does not read has nothing to drop.
	f.Drop("expenses")
	if f.Len("customers") != 0 || f.Customers != nil || f.Len("products") != 1 {
		t.Errorf("customers %v, products %v", f.Customers, f.Products)
	}
}

func TestReadKeepsTheFirstProblems(t *testing.T) {
	var lines []string
	for i := range importfile.MaxProblems + 50 {
		lines = append(lines, fmt.Sprintf(`{"id": "c%d"}`, i))
	}
	_, ps := importfile.Read(zipOf(t, manifestOf(fmt.Sprintf(`"customers": %d`, len(lines)), ""),
		entry{"customers.jsonl", strings.Join(lines, "\n")}))
	// Each line misses four required fields.
	if len(ps.List) != importfile.MaxProblems || ps.Count() != 4*len(lines) {
		t.Errorf("kept %d of %d", len(ps.List), ps.Count())
	}
}

func TestReadRefusesTooMuch(t *testing.T) {
	importfile.LowerMaxUnpacked(t, 100)
	f, ps := importfile.Read(zipOf(t, manifestOf(`"customers": 1`, ""), entry{"customers.jsonl", customer("c1", "")}))
	want := []string{"The file comes to more than 512 MB unpacked, the most an import file may."}
	if f != nil || !slices.Equal(listed(ps), want) {
		t.Errorf("problems %v", listed(ps))
	}
}

func TestReadMembersThatCannotBeUnpacked(t *testing.T) {
	good := zipOf(t, manifestOf(`"customers": 1`, ""), entry{"customers.jsonl", customer("c1", "")})
	for _, tc := range []struct {
		name   string
		member string
		change func(h *zip.FileHeader)
		want   []string
	}{
		// archive/zip refuses to unpack more than a member's directory
		// entry says it holds, which is what bounds what is read.
		{"holding more than it says", "customers.jsonl", func(h *zip.FileHeader) { h.UncompressedSize64 = 10 },
			[]string{
				"customers.jsonl, line 1: it cannot be unpacked: zip: not a valid zip file.",
				"manifest.json: counts gives 1 customers, and customers.jsonl holds 0.",
			}},
		{"packed in a way it does not know", "customers.jsonl", func(h *zip.FileHeader) { h.Method = 99 },
			[]string{
				"customers.jsonl: it cannot be unpacked: zip: unsupported compression algorithm.",
				"manifest.json: counts gives 1 customers, and customers.jsonl holds 0.",
			}},
		{"a manifest packed in a way it does not know", importfile.ManifestName,
			func(h *zip.FileHeader) { h.Method = 99 },
			[]string{"manifest.json: it cannot be unpacked: zip: unsupported compression algorithm."}},
		{"a manifest holding more than it says", importfile.ManifestName,
			func(h *zip.FileHeader) { h.UncompressedSize64 = 10 },
			[]string{"manifest.json: it cannot be unpacked: zip: not a valid zip file."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ps := importfile.Read(changed(t, good, tc.member, tc.change))
			if got := listed(ps); !slices.Equal(got, tc.want) {
				t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

// changed is file with the directory entry of its member named name
// changed by change, its packed bytes as they were.
func changed(t *testing.T, file []byte, name string, change func(h *zip.FileHeader)) []byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range z.File {
		raw, err := f.OpenRaw()
		if err != nil {
			t.Fatal(err)
		}
		h := f.FileHeader
		if f.Name == name {
			change(&h)
		}
		out, err := w.CreateRaw(&h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(out, raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
