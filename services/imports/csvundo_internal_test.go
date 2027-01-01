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
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// csvUpdates is a CSV file of customers that, updating them, changes
// customers BillCycle holds, renames a contact, fills in, changes and
// empties custom fields, and adds a customer.
const csvUpdates = "Email,Company,Contact,Street,Terms,Account manager,PO required,Services,Tax exempt\n" +
	"office@harborpine.example,Harbor & Pine Family Dental,Dana Whitlock-Reyes,12 Wharf St,Net 15,Alex Rivera," +
	"yes,Backups; managed it,\n" +
	"ap@copperline.example,,,,,,no,,\n" +
	"friends@mapletonlibrary.example,,,,,,,,no\n" +
	"new@cedar.example,Cedar Row Books,,,,,,,\n"

// undoTables are the tables an import of a CSV file changes, of each kind.
var undoTables = []string{
	"customers", "people", "customer_people", "custom_values", "products", "invoices", "invoice_lines",
	"invoice_taxes", "payments", "payment_allocations",
}

// snapshot is every row of tables, as the sum of what it holds, by table
// and ID; and every count, as it stands.
func (l *lab) snapshot(t *testing.T) (map[string]map[uint64]string, []models.Counter) {
	t.Helper()
	out := map[string]map[uint64]string{}
	for _, name := range undoTables {
		var ids []uint64
		if err := l.db.Table(name).Order("id").Pluck("id", &ids).Error; err != nil {
			t.Fatal(err)
		}
		sums, err := sumsOf(context.Background(), l.db, tableNamed(name), ids)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = sums
	}
	var counts []models.Counter
	if err := l.db.Order("kind").Find(&counts).Error; err != nil {
		t.Fatal(err)
	}
	return out, counts
}

// undone is imp undone, which it must be.
func (l *lab) undone(t *testing.T, imp models.Import) {
	t.Helper()
	if reason, err := l.svc.Refusal(context.Background(), &imp); err != nil || reason != "" {
		t.Fatalf("Refusal = %q, %v", reason, err)
	}
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	l.want(t, imp.ID, models.ImportUndone)
}

// Undo takes out what a CSV file added and puts back what it changed:
// every row as it was, and every count.
func TestUndoingACSVFile(t *testing.T) {
	for _, c := range []struct {
		kind, data string
		choices    Choices
		// first imports what the file pays, or bills, when it does.
		first func(t *testing.T, l *lab)
	}{
		{"customers", csvUpdates, Choices{Existing: ExistingUpdate}, nil},
		{"products", "SKU,Name,Price\nMIT-SEAT,,70.00\nVISIT,On-site visit,\nBK-1,Backups,25.00\n",
			Choices{Existing: ExistingUpdate}, nil},
		{"invoices", csvInvoices, Choices{}, nil},
		{"payments", csvPayments, Choices{}, nil},
		{"payments", "Invoices,Amount,Received on\nINV-2026-0102,1088.95,2026-11-20\n", Choices{},
			func(t *testing.T, l *lab) { l.csvImported(t, "invoices", "invoices.csv", csvInvoices, Choices{}) }},
	} {
		t.Run(c.kind, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			if c.first != nil {
				c.first(t, l)
			}
			rows, counts := l.snapshot(t)
			imp := l.csvImported(t, c.kind, c.kind+".csv", c.data, Choices{Existing: c.choices.Existing})
			if after, _ := l.snapshot(t); maps.EqualFunc(after, rows, maps.Equal) {
				t.Fatal("the import changed nothing")
			}
			l.undone(t, imp)
			after, back := l.snapshot(t)
			for _, name := range undoTables {
				if !maps.Equal(after[name], rows[name]) {
					t.Errorf("%s: %d rows, were %d, or one holds something else", name, len(after[name]),
						len(rows[name]))
				}
			}
			for i := range counts {
				if back[i].Next != counts[i].Next || back[i].Issued != counts[i].Issued ||
					back[i].Skipped != counts[i].Skipped {
					t.Errorf("the %s count: %+v, was %+v", counts[i].Kind, back[i], counts[i])
				}
			}
			var kept int64
			if err := l.db.Model(&models.ImportRow{}).Where("import_id = ?", imp.ID).Count(&kept).Error; err != nil ||
				kept != 0 {
				t.Errorf("%d import rows kept (%v)", kept, err)
			}
		})
	}
}

func TestUndoingACSVFileRefuses(t *testing.T) {
	for _, c := range []struct {
		name, kind, data string
		choices          Choices
		since            func(t *testing.T, l *lab)
		says             string
	}{
		{"a customer it changed, changed since", "customers", csvUpdates, Choices{Existing: ExistingUpdate},
			func(t *testing.T, l *lab) {
				l.change(t, "customers", l.customer(t, "office@harborpine.example").ID, "phone", "207-555-0100")
			}, "a customer has changed since"},
		{"a custom field it emptied, filled in again", "customers", csvUpdates, Choices{Existing: ExistingUpdate},
			func(t *testing.T, l *lab) {
				var po models.CustomField
				if err := l.db.Where("name = ?", "PO required").Take(&po).Error; err != nil {
					t.Fatal(err)
				}
				mustCreate(t, l.db, &models.CustomValue{
					FieldID: po.ID, RecordID: l.customer(t, "ap@copperline.example").ID, Value: "yes", UpdatedAt: testNow,
				})
			}, "what a record holds in a custom field has changed since"},
		{"an email to a customer it added", "customers", csvUpdates, Choices{Existing: ExistingUpdate},
			func(t *testing.T, l *lab) {
				id := l.customer(t, "new@cedar.example").ID
				mustCreate(t, l.db, &models.Email{Template: "invite", ToAddress: "new@cedar.example", CustomerID: &id,
					CreatedAt: testNow, UpdatedAt: testNow})
			}, "an email has been sent to a customer"},
		{"an invoice it brought emailed", "invoices", csvInvoices, Choices{},
			func(t *testing.T, l *lab) {
				id := l.invoiceNumbered(t, "INV-2026-0101").ID
				mustCreate(t, l.db, &models.Email{Template: "invoice", ToAddress: "office@harborpine.example",
					DocumentKind: models.LinkInvoice, DocumentID: &id, CreatedAt: testNow, UpdatedAt: testNow})
			}, "an invoice has been emailed"},
		{"a receipt of a payment it brought emailed", "payments", csvPayments, Choices{},
			func(t *testing.T, l *lab) {
				id := l.payment(t, "PAY-2026-0012").ID
				mustCreate(t, l.db, &models.Email{Template: "receipt", ToAddress: "frontdesk@juniperridge.example",
					DocumentKind: models.LinkReceipt, DocumentID: &id, CreatedAt: testNow, UpdatedAt: testNow})
			}, "a receipt has been emailed"},
		{"an invoice it paid, paid since", "payments", csvPayments, Choices{},
			func(t *testing.T, l *lab) {
				inv := l.invoiceNumbered(t, "INV-2026-0009")
				l.change(t, "invoices", inv.ID, "amount_paid", inv.Total)
			}, "an invoice has changed since"},
		// A CSV file goes beside records added since as beside those
		// before it.
		{"a customer added since", "customers", csvUpdates, Choices{Existing: ExistingUpdate},
			func(t *testing.T, l *lab) {
				mustCreate(t, l.db, &models.Customer{Name: "Lakeside Clinic", Slug: "lakeside-clinic",
					Email: "hello@lakeside.example", EmailKey: "hello@lakeside.example", NameKey: "lakeside clinic",
					UpdatedAt: testNow})
			}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			imp := l.csvImported(t, c.kind, c.kind+".csv", c.data, c.choices)
			c.since(t, l)
			if reason, err := l.svc.Refusal(context.Background(), &imp); err != nil || string(reason) != c.says {
				t.Errorf("Refusal = %q, %v; want %q", reason, err, c.says)
			}
		})
	}
}

// itoa is id in decimal, as a message names a row by it.
func itoa(id uint64) string { return strconv.FormatUint(id, 10) }

func TestPuttingBackFails(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	harbor := l.customer(t, "office@harborpine.example")
	var value models.CustomValue
	if err := l.db.Where("record_id = ?", harbor.ID).Order("id").Take(&value).Error; err != nil {
		t.Fatal(err)
	}
	held := func(table string, id uint64, sum, earlier string) models.ImportRow {
		return models.ImportRow{Table: table, RowID: id, RowSum: sum, EarlierValues: &earlier}
	}
	gone := held("custom_values", value.ID+1000, "", `{"id":`+itoa(value.ID+1000)+`,"field_id":`+
		itoa(value.FieldID)+`,"record_id":`+itoa(l.customer(t, "rosa@bluebirdbakery.example").ID)+
		`,"value":"x","updated_at":"2026-12-08T20:00:00Z"}`)
	for _, c := range []struct {
		name  string
		row   models.ImportRow
		fault testsupport.Fault
		want  string
	}{
		{"what it held, unread", held("customers", harbor.ID, "sum", "{"), testsupport.Fault{},
			"read what customers " + itoa(harbor.ID) + " held before the import"},
		{"a column that held something else", held("customers", harbor.ID, "sum", `{"name":5}`), testsupport.Fault{},
			"read what customers " + itoa(harbor.ID) + " held in name before the import"},
		{"reading the row", held("customers", harbor.ID, "sum", `{"name":"Harbor"}`),
			testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "read customers"},
		{"what it held, unread, of a row gone", held("custom_values", value.ID, "", "{"), testsupport.Fault{},
			"read what custom_values"},
		{"changing the row", held("customers", harbor.ID, "sum", `{"name":"Harbor"}`),
			testsupport.Fault{Op: testsupport.Update, Table: "customers"}, "put back customers"},
		{"adding a row again", gone, testsupport.Fault{Op: testsupport.Create, Table: "custom_values"},
			"put back custom_values"},
	} {
		t.Run(c.name, func(t *testing.T) {
			put := func() error {
				return db.WithTx(context.Background(), l.db, 0, func(tx *gorm.DB) error {
					if err := putBack(context.Background(), tx, []models.ImportRow{c.row}); err != nil {
						return err
					}
					return errKept
				})
			}
			var err error
			if c.fault.Op == "" {
				err = put()
			} else {
				failingWhile(t, l.db, func() { err = put() }, c.fault)
			}
			if err == nil || errors.Is(err, errKept) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v; want %q", err, c.want)
			}
		})
	}
}

func TestLookingForAFieldFilledInAgainFails(t *testing.T) {
	for _, c := range []struct {
		name  string
		fault testsupport.Fault
		// earlier breaks what the import kept of the field it emptied.
		earlier string
	}{
		// After the reading of each table's rows, to sum them.
		{"reading what it emptied", testsupport.Fault{Op: testsupport.Query, Table: "import_rows",
			After: len(carried)}, ""},
		{"what it emptied, unread", testsupport.Fault{}, "{"},
		// After the sums of the custom values.
		{"looking for one filled in", testsupport.Fault{Op: testsupport.Query, Table: "custom_values", After: 1}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLab(t)
			l.importedFrom(t, Sample())
			imp := l.csvImported(t, "customers", "customers.csv", csvUpdates, Choices{Existing: ExistingUpdate})
			if c.earlier != "" {
				if err := l.db.Model(&models.ImportRow{}).Where("import_id = ? AND row_sum = ?", imp.ID, "").
					Update("earlier_values", c.earlier).Error; err != nil {
					t.Fatal(err)
				}
			}
			var err error
			if c.fault.Op == "" {
				_, err = l.svc.Refusal(context.Background(), &imp)
			} else {
				failingWhile(t, l.db, func() { _, err = l.svc.Refusal(context.Background(), &imp) }, c.fault)
			}
			if err == nil {
				t.Error("no error")
			}
		})
	}
}

// An undo that cannot put back what a CSV file changed undoes nothing.
func TestAnUndoOfACSVFileThatFails(t *testing.T) {
	l := newLab(t)
	l.importedFrom(t, Sample())
	imp := l.csvImported(t, "customers", "customers.csv", csvUpdates, Choices{Existing: ExistingUpdate})
	rows, _ := l.snapshot(t)
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
		t.Fatal(err)
	}
	j, _ := l.svc.next()
	failingWhile(t, l.db, func() { l.svc.do(context.Background(), j) },
		testsupport.Fault{Op: testsupport.Update, Table: "customers"})
	if got := l.row(t, imp.ID); got.Status != models.ImportImported || got.Problem != string(undoFailed) {
		t.Errorf("the import is %s (%q)", got.Status, got.Problem)
	}
	if after, _ := l.snapshot(t); !maps.EqualFunc(after, rows, maps.Equal) {
		t.Error("the undo changed something")
	}
}
