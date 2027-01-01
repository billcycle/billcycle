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

package exports_test

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// csvFiles are the CSV files an export of everything holds, each with the
// table its records are kept in, by the file's name.
var csvFiles = map[string]string{
	"customers.csv": "customers", "invoices.csv": "invoices", "payments.csv": "payments", "refunds.csv": "refunds",
	"quotes.csv": "quotes", "credit-notes.csv": "credit_notes", "subscriptions.csv": "subscriptions",
	"products.csv": "products", "projects.csv": "projects", "time.csv": "time_entries",
}

// An export of everything is made of the sample's records, as it stands on
// Dec 8, 2026, in parts of 64 KiB.
func TestEverything(t *testing.T) {
	w := newWorld(t, 64<<10)
	w.imported(t)
	files := w.everything(t)

	t.Run("is kept in many parts, and reads back whole", func(t *testing.T) {
		var e []models.Export
		if err := w.db.Find(&e).Error; err != nil || len(e) != 1 {
			t.Fatalf("exports = %v, %v", e, err)
		}
		if n := len(w.parts(t, e[0].ID)); n < 3 {
			t.Errorf("the export is in %d parts", n)
		}
		// Reading each file to its end has checked it against its CRC.
		if len(files) < len(csvFiles) {
			t.Errorf("the export holds %d files", len(files))
		}
	})

	// It holds a CSV file of each kind of record, with a row for every
	// record of the kind, under the heads of its columns.
	for name, kept := range csvFiles {
		t.Run("holds "+name, func(t *testing.T) {
			data, ok := files[name]
			if !ok {
				t.Fatalf("the export holds no %s", name)
			}
			var n int64
			if err := w.db.Table(kept).Count(&n).Error; err != nil {
				t.Fatal(err)
			}
			if got := len(rows(t, data)) - 1; int64(got) != n || n == 0 {
				t.Errorf("%s has %d rows of %d records", name, got, n)
			}
		})
	}

	// Each record is written as its list shows it, a row of each kind.
	for _, tt := range []struct {
		file string
		want []string
	}{
		{"customers.csv", []string{
			"Summit Peak HOA", "Gerald Fitch", "board@summitpeak.example", "", "1 Summit Peak Road", "", "Stowe", "VT",
			"05672", "United States", "USD", "15", "2023-01-09", "$120.00 a month · Paused until Jan 1, 2027", "Off",
			"Never signed in", "0.00", "0.00", "150.00",
		}},
		{"customers.csv", []string{
			"Juniper Ridge Veterinary", "Dr. Elena Park", "frontdesk@juniperridge.example", "", "12 Pearl Street", "",
			"Burlington", "VT", "05401", "United States", "USD", "15", "2025-03-18", "$45.00 a month · Website hosting",
			"Off", "Never signed in", "1492.30", "1142.30", "0.00",
		}},
		{"invoices.csv", []string{
			"INV-2026-0016", "Exam-room network cabling", "Juniper Ridge Veterinary", "2026-12-01", "2026-12-16", "USD",
			"450.00", "350.00", "Part paid",
		}},
		{"invoices.csv", []string{
			"INV-2026-0010", "Network upgrade", "Juniper Ridge Veterinary", "2026-11-20", "2026-12-05", "USD", "1142.30",
			"1142.30", "Overdue",
		}},
		{"invoices.csv", []string{"", "January", "Summit Peak HOA", "2026-12-18", "", "USD", "120.00", "120.00", "Draft"}},
		{"payments.csv", []string{
			"PAY-2026-0002", "RCT-2026-0002", "Kestrel Law", "2026-01-14", "Recorded by Sam Ortiz", "Check 4502", "USD",
			"1800.00", "0.00", "Part refunded", "", "", "", "", "", "",
		}},
		{"refunds.csv", []string{
			"CN-2026-0001", "Kestrel Law", "2026-02-06", "By hand", "USD", "120.00",
			"The office was closed January 19 and 20: two days of managed IT, credited.", "Sam Ortiz",
		}},
		{"quotes.csv", []string{
			"QUO-2026-0004", "Managed IT, 18 seats", "Copperline Logistics", "2026-11-16", "2026-11-16", "2026-12-16",
			"USD", "540.00", "1170.00", "Approved",
		}},
		{"credit-notes.csv", []string{
			"CN-2026-0003", "Harbor & Pine Dental", "2026-12-04", "INV-2026-0013", "USD", "100.00", "5.50", "105.50",
			"105.50", "Open", "The workstation's price came down before it shipped.",
		}},
		{"subscriptions.csv", []string{
			"Summit Peak HOA", "Community website", "a month", "USD", "120.00", "2023-02-01", "2027-01-01", "",
			"Emailed to pay", "Paused",
		}},
		{"products.csv", []string{
			"Business workstation", "HW-WS", "Product", "each", "Yes", "USD", "620.00",
			"Small-form-factor desktop, set up and delivered.", "",
		}},
		{"projects.csv", []string{
			"Fleet dashboard, version 2", "Copperline Logistics", "Fixed price, in milestones", "USD", "", "90",
			"2026-11-02", "2027-02-12", "Alex Rivera", "Active", "71",
		}},
		{"time.csv", []string{
			"2026-11-13", "Sam Ortiz", "Kestrel Law", "Client intake form", "Validation and email to the office", "1.5",
			"Yes", "INV-2026-0012", "Validation and the email to the office",
		}},
	} {
		t.Run(tt.file+" "+tt.want[0]+tt.want[1], func(t *testing.T) {
			all := rows(t, files[tt.file])
			if !slices.ContainsFunc(all[1:], func(row []string) bool { return slices.Equal(row, tt.want) }) {
				t.Errorf("%s has no row %q:\n%q", tt.file, tt.want, all)
			}
		})
	}

	// It holds the PDF of every document sent, each in its kind's folder:
	// every invoice with its number, every quote sent, the receipt of every
	// payment whose money came in, and every credit note.
	for folder, count := range map[string]func(*gorm.DB) *gorm.DB{
		"invoices": func(q *gorm.DB) *gorm.DB { return q.Model(&models.Invoice{}).Where("number IS NOT NULL") },
		"quotes":   func(q *gorm.DB) *gorm.DB { return q.Model(&models.Quote{}).Where("status <> ?", models.QuoteDraft) },
		"receipts": func(q *gorm.DB) *gorm.DB {
			return q.Model(&models.Payment{}).Where("status NOT IN ?", []string{models.PaymentPending, models.PaymentFailed})
		},
		"credit-notes": func(q *gorm.DB) *gorm.DB { return q.Model(&models.CreditNote{}) },
	} {
		t.Run("holds the PDFs of "+folder, func(t *testing.T) {
			var want int64
			if err := count(w.db).Count(&want).Error; err != nil {
				t.Fatal(err)
			}
			got := 0
			for name, data := range files {
				if strings.HasPrefix(name, folder+"/") {
					got++
					if !bytes.HasPrefix(data, []byte("%PDF-")) || !strings.HasSuffix(name, ".pdf") {
						t.Errorf("%s is no PDF", name)
					}
				}
			}
			if int64(got) != want || want == 0 {
				t.Errorf("%d PDFs of %d %s", got, want, folder)
			}
		})
	}
	if name := "invoices/INV-2026-0013 Harbor & Pine Dental.pdf"; files[name] == nil {
		t.Errorf("the export holds no %s, named as Settings names a document's file", name)
	}
}

// An export of everything holds the files staff uploaded, under files/,
// each as it was kept: the brand's pictures Settings names, the copy of
// each customer's certificate, named after the customer, and the proof of
// each approval given to staff, named after its quote.
func TestAnExportHoldsTheFilesUploaded(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	odd := w.odd(t)
	keep := func(purpose, contentType string, content []byte) uint64 {
		t.Helper()
		f := models.StoredFile{
			Purpose: purpose, Name: "upload", ContentType: contentType, ByteCount: int64(len(content)),
			SHA256: "0", Content: content, Kept: true, CreatedBy: "Alex Rivera", CreatedAt: now,
		}
		if err := w.db.Create(&f).Error; err != nil {
			t.Fatal(err)
		}
		return f.ID
	}
	logo := []byte("\x89PNG\r\n\x1a\n the logo")
	certificate := []byte("%PDF-1.7 Kestrel Law's certificate")
	w.rules.v.Branding.Logo = int(keep(models.FileLogo, "image/png", logo))
	if err := w.db.Model(&models.Customer{}).Where("name = ?", "Kestrel Law").
		Update("exemption_copy_id", keep(models.FileTaxCertificate, "application/pdf", certificate)).Error; err != nil {
		t.Fatal(err)
	}
	files := w.everything(t)
	var uploaded []string
	for name := range files {
		if strings.HasPrefix(name, "files/") {
			uploaded = append(uploaded, name)
		}
	}
	slices.Sort(uploaded)
	proof := "files/quote-proofs/" + odd.kitchen.Number + ".eml"
	if want := []string{"files/brand/logo.png", proof, "files/tax-certificates/Kestrel Law.pdf"}; !slices.Equal(
		uploaded, want) {
		t.Fatalf("files uploaded: %q, want %q", uploaded, want)
	}
	if !bytes.Equal(files["files/brand/logo.png"], logo) ||
		!bytes.Equal(files["files/tax-certificates/Kestrel Law.pdf"], certificate) ||
		!strings.HasPrefix(string(files[proof]), "From: Rosa Bell <rosa@bluebird.example>") {
		t.Errorf("held %q, %q and %q", files["files/brand/logo.png"], files["files/tax-certificates/Kestrel Law.pdf"],
			files[proof])
	}
}

// An export whose records cannot be read fails, and keeps nothing of its
// file.
func TestAnExportWhoseRecordsCannotBeRead(t *testing.T) {
	for _, table := range []string{"customers", "time_entries"} {
		t.Run(table, func(t *testing.T) {
			w := newWorld(t, 0)
			w.imported(t)
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: table})
			w.running(t)
			e, err := w.svc.Everything(ctx, alex, utils.English)
			if err != nil {
				t.Fatal(err)
			}
			if got := w.waitFor(t, e.ID); got.Status != models.ExportFailed {
				t.Errorf("the export is %s", got.Status)
			}
			if n := len(w.parts(t, e.ID)); n != 0 {
				t.Errorf("%d parts kept", n)
			}
		})
	}
}

// An export whose file cannot be kept as it is written, part by part, fails
// as the first part is kept, with what it had kept deleted: here parts of 64
// bytes, the first of which the ZIP writes long before its end.
func TestAnExportWhoseFileCannotBeKept(t *testing.T) {
	w := newWorld(t, 64)
	w.imported(t)
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "file_parts"})
	w.running(t)
	e, err := w.svc.Everything(ctx, alex, utils.English)
	if err != nil {
		t.Fatal(err)
	}
	got := w.waitFor(t, e.ID)
	if got.Status != models.ExportFailed || !strings.HasPrefix(got.Problem, "Something went wrong on the server") {
		t.Errorf("the export is %s: %q", got.Status, got.Problem)
	}
	if n := len(w.parts(t, e.ID)); n != 0 {
		t.Errorf("%d parts kept", n)
	}
}

// meanwhile is the customers service, but for what it does once, as it is
// first asked for balances: the change made meanwhile by another request.
type meanwhile struct {
	exports.Customers
	once   *sync.Once
	change func()
}

func (m meanwhile) BalancesIn(ctx context.Context, q *gorm.DB, cs []models.Customer,
) (map[uint64]customers.Balance, error) {
	m.once.Do(m.change)
	return m.Customers.BalancesIn(ctx, q, cs)
}

// What the list of customers shows beside each is read at the moment the
// records are: an invoice voided while the export is made, once the
// records are read, is due in invoices.csv, and what its customer owes in
// customers.csv counts it still.
func TestBesideTheCustomersIsOfTheSameMoment(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	src := sources(t, w.db, w.rules)
	src.Customers = meanwhile{Customers: src.Customers, once: &sync.Once{}, change: func() {
		if err := w.db.Model(&models.Invoice{}).Where("number = ?", "INV-2026-0017").
			Update("status", models.InvoiceVoid).Error; err != nil {
			t.Error(err)
		}
	}}
	w.svc = exports.New(w.db, w.rules, src, exports.Options{
		Now: func() time.Time { return now }, Beat: 10 * time.Millisecond, Version: "test",
	}, testsupport.Logger())
	files := w.everything(t)
	var due, owed string
	for _, row := range rows(t, files["invoices.csv"]) {
		if row[0] == "INV-2026-0017" {
			due = row[7] + " " + row[8]
		}
	}
	for _, row := range rows(t, files["customers.csv"]) {
		if row[0] == "Copperline Logistics" {
			owed = row[16]
		}
	}
	if due != "3095.00 Due" || owed != "4095.00" {
		t.Errorf("INV-2026-0017 is %q in invoices.csv, and Copperline owes %q", due, owed)
	}
	var voided models.Invoice
	if err := w.db.Where("number = ?", "INV-2026-0017").Take(&voided).Error; err != nil ||
		voided.Status != models.InvoiceVoid {
		t.Errorf("INV-2026-0017 was not voided meanwhile: %s (%v)", voided.Status, err)
	}
}

// customers.csv says what autopay charges beside each customer now, as the
// list does: the bank account theirs charges, and Paused while Settings keeps
// autopay from it.
func TestWhatAutopayChargesBesideACustomer(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	var c models.Customer
	if err := w.db.Where("name = ?", "Copperline Logistics").Take(&c).Error; err != nil {
		t.Fatal(err)
	}
	m := models.PaymentMethod{
		CustomerID: c.ID, Provider: "stripe", ProviderMethod: "pm_bank", ProviderCustomer: "cus_bank",
		Kind: models.MethodBankAccount, BankName: "Ledyard Bank", Last4: "3307", SavedBy: "Dana", CreatedAt: now,
	}
	if err := w.db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&c).Updates(map[string]any{"autopay": models.AutopayOn, "autopay_method_id": m.ID}).
		Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		banks bool
		want  string
	}{{true, "Ledyard Bank ••3307"}, {false, "Paused"}} {
		w.rules.v.Autopay.BankAccounts = tt.banks
		all := rows(t, w.everything(t)["customers.csv"])
		autopay := slices.Index(all[0], "Autopay")
		for _, row := range all[1:] {
			if row[0] == c.Name && row[autopay] != tt.want {
				t.Errorf("with bank accounts charged %t, autopay is %q, want %q", tt.banks, row[autopay], tt.want)
			}
		}
	}
}
