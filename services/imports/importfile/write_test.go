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
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/imports/importfile"
)

func TestWriteWritesWhatReadReads(t *testing.T) {
	in := &importfile.File{
		Manifest: importfile.Manifest{
			WrittenBy: "A test", WrittenAt: "2026-12-04T10:15:00-05:00", Counts: map[string]int{"customers": 9},
			Totals: importfile.Totals{
				Invoices: map[string]importfile.InvoiceTotals{"USD": {Total: "100.00", Outstanding: "40.00", Open: 1}},
				Payments: map[string]importfile.PaymentTotals{"USD": {Amount: "60.00", Unapplied: "0.00"}},
			},
		},
		Customers: []importfile.Customer{{
			ID: "c1", Name: "Harbor & Pine <Dental>", TermsDays: 30, Currency: "USD",
			Contact: importfile.Contact{Name: "Dana Whitlock", Email: "office@example.com"},
			People: []importfile.Person{{
				Contact: importfile.Contact{Name: "Jamie", Email: "jamie@example.com", ReceiptsOff: true}, Role: "pays",
			}},
			Address: &importfile.Address{City: "Portland", Country: "US"},
			Fields:  importfile.Fields{"f1": true, "f2": []string{"Backups", "Phones"}},
		}},
		CustomFields: []importfile.CustomField{
			{ID: "f1", Record: "customer", Name: "PO required", Kind: "yes_no"},
			{ID: "f2", Record: "customer", Name: "Services", Kind: "several_of", Choices: []string{"Backups", "Phones"},
				OnPDF: true, InPortal: true},
			{ID: "f3", Record: "invoice", Name: "PO number", Kind: "text", InEmails: true},
		},
		Products: []importfile.Product{{ID: "p1", Name: "Care", Kind: "service", Price: "79.00", Currency: "USD"}},
		TaxRates: []importfile.TaxRate{{ID: "t1", Name: "Sales tax", Rate: "6"}},
		Invoices: []importfile.Invoice{{
			ID: "i1", Customer: "c1", Status: "due", Number: "INV-1", IssuedOn: "2026-12-01", DueOn: "2026-12-31",
			TermsDays: 30, Currency: "USD", SentAt: "2026-12-01T08:00:00-05:00",
			Lines: []importfile.Line{{Kind: "item", Product: "p1", Description: "Care", Quantity: "1",
				UnitPrice: "94.34", Taxable: true, Amount: "94.34"}},
			Taxes:    []importfile.Tax{{TaxRate: "t1", Base: "94.34", Amount: "5.66"}},
			Subtotal: "94.34", Tax: "5.66", Total: "100.00", Fields: importfile.Fields{"f3": "PO-88213"},
		}},
		Payments: []importfile.Payment{{
			ID: "pay1", Customer: "c1", Method: "check", Amount: "60.00", Currency: "USD", ReceivedOn: "2026-12-02",
			Status: "succeeded", Allocations: []importfile.Allocation{{Invoice: "i1", Amount: "60.00"}},
		}},
	}
	var buf bytes.Buffer
	if err := importfile.Write(&buf, in); err != nil {
		t.Fatal(err)
	}
	out, ps := importfile.Read(buf.Bytes())
	if ps.Count() > 0 {
		t.Fatalf("problems: %v", listed(ps))
	}
	want := map[string]int{
		"customers": 1, "products": 1, "tax_rates": 1, "custom_fields": 3, "invoices": 1, "payments": 1,
	}
	if out.Manifest.Format != importfile.Format || out.Manifest.Version != importfile.Version ||
		!reflect.DeepEqual(out.Manifest.Counts, want) || !reflect.DeepEqual(out.Manifest.Totals, in.Manifest.Totals) {
		t.Errorf("manifest %+v", out.Manifest)
	}
	// What is read knows the line each record was on; the rest is as
	// it was written.
	for i := range out.Customers {
		out.Customers[i].At = 0
	}
	for i := range out.CustomFields {
		out.CustomFields[i].At = 0
	}
	out.Products[0].At, out.TaxRates[0].At, out.Invoices[0].At, out.Payments[0].At = 0, 0, 0, 0
	if !reflect.DeepEqual(out.Customers, in.Customers) || !reflect.DeepEqual(out.Invoices, in.Invoices) ||
		!reflect.DeepEqual(out.Payments, in.Payments) || !reflect.DeepEqual(out.Products, in.Products) ||
		!reflect.DeepEqual(out.TaxRates, in.TaxRates) || !reflect.DeepEqual(out.CustomFields, in.CustomFields) {
		t.Errorf("read back:\n%+v\nwritten:\n%+v", out, in)
	}
	var again bytes.Buffer
	if err := importfile.Write(&again, in); err != nil || !bytes.Equal(again.Bytes(), buf.Bytes()) {
		t.Errorf("the same records made another file: %v", err)
	}
}

// failing is a writer that refuses everything.
type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestWriteSaysWhatItCouldNotWrite(t *testing.T) {
	if err := importfile.Write(failing{}, &importfile.File{}); err == nil {
		t.Error("it said it wrote")
	}
}

// fills is a writer that takes room bytes, and refuses what comes after.
type fills struct{ room int }

func (f *fills) Write(p []byte) (int, error) {
	if len(p) > f.room {
		n := f.room
		f.room = 0
		return n, errors.New("disk full")
	}
	f.room -= len(p)
	return len(p), nil
}

// noise is n characters that do not compress, as a hash written out does
// not, so that what is written of them leaves the writer's buffers as it
// goes.
func noise(n int) string {
	var b strings.Builder
	sum := sha256.Sum256(nil)
	for b.Len() < n {
		sum = sha256.Sum256(sum[:])
		b.WriteString(base64.StdEncoding.EncodeToString(sum[:]))
	}
	return b.String()[:n]
}

// A file is written as it is made, so a writer that fills wherever it
// does stops it there, and says so: in the manifest, in a member's
// records, as a member is begun, or as the file is ended.
func TestWriteStopsWhereTheWriterFills(t *testing.T) {
	f := &importfile.File{
		Manifest:  importfile.Manifest{WrittenBy: noise(256 << 10), WrittenAt: "2026-12-04T10:15:00-05:00"},
		Customers: []importfile.Customer{{ID: "c1", Name: noise(256 << 10)}, {ID: "c2", Name: noise(256 << 10)}},
		Products:  []importfile.Product{{ID: "p1", Name: noise(16 << 10)}},
	}
	var whole bytes.Buffer
	if err := importfile.Write(&whole, f); err != nil {
		t.Fatal(err)
	}
	for room := 0; room < whole.Len(); room += 16 << 10 {
		t.Run(strconv.Itoa(room), func(t *testing.T) {
			if err := importfile.Write(&fills{room}, f); err == nil || !strings.Contains(err.Error(), "disk full") {
				t.Errorf("err = %v", err)
			}
		})
	}
	if err := importfile.Write(&fills{whole.Len() - 1}, f); err == nil {
		t.Error("it said it wrote all but its last byte")
	}
}
