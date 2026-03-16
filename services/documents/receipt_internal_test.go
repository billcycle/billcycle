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

package documents

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/billcycle/billcycle/models"
)

// receipt is Copperline Logistics' check to the studio, shared between two
// invoices as the drawing's Record a payment shares one: the first paid in
// full, half of the second.
func receipt() Receipt {
	return Receipt{
		Business: models.SentBusiness{
			Name: "Larkspur Studio", Address: "12 Church Street, Suite 4\nBurlington, VT 05401", Email: "accounts@larkspur.example",
			Phone: "(802) 555-0142", DateFormat: "month_day_year",
		},
		Customer: models.SentCustomer{Name: "Copperline Logistics", Contact: "Marcus Bell", City: "Rutland", Region: "VT", Email: "ap@copperline.example"},
		Language: "en",
		Payment: models.Payment{
			Number: "PAY-2026-0415", Status: models.PaymentSucceeded, Method: models.MethodCheck, Reference: "10482",
			Amount: 292500, Currency: "USD", ReceivedOn: "2026-12-06", CreatedAt: time.Date(2026, 12, 6, 16, 20, 0, 0, time.UTC),
		},
		Lines: []ReceiptLine{
			{Number: "INV-2026-0358", Title: "Fleet dashboard hosting", Total: 147500, Paid: 147500},
			{Number: "INV-2026-0402", Title: "Route planning, November", Total: 290000, Paid: 145000, Left: 145000},
		},
	}
}

// receiptPages is r laid out on its pages, as Receipt draws them.
func receiptPages(t *testing.T, r Receipt, opt Options) []page {
	t.Helper()
	sh, pp := service(t).receiptLayout(r, opt)
	return sh.paginate(pp)
}

func TestReceipt(t *testing.T) {
	f, err := service(t).Receipt(receipt(), stamped)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "RCT-2026-0415 Copperline Logistics.pdf" || f.Pages != 1 || !bytes.HasPrefix(f.Data, []byte("%PDF-")) ||
		!bytes.Contains(f.Data, []byte("/Title <"+pdfString("Receipt RCT-2026-0415")+">")) {
		t.Errorf("the receipt is %q, %d pages", f.Name, f.Pages)
	}

	pages := receiptPages(t, receipt(), stamped)
	got := saidOn(pages)
	for _, want := range [][]string{
		{"Receipt", "Receipt", "RCT-2026-0415", "Date", "Dec 6, 2026", "Payment", "PAY-2026-0415"},
		{"Received from", "Copperline Logistics", "Marcus Bell", "Rutland, VT", "ap@copperline.example"},
		{"Paid with", "Check 10482", "Received Dec 6, 2026"},
		{"Invoice", "Invoice total", "Paid now", "Left to pay"},
		// Each invoice with what it was for, its total, what this paid of
		// it, and what was left on it.
		{"INV-2026-0358", "Fleet dashboard hosting", "$1,475.00", "$1,475.00", "$0.00"},
		{"INV-2026-0402", "Route planning, November", "$2,900.00", "$1,450.00", "$1,450.00"},
		{"Paid to invoices", "$2,925.00", "Fee", "None", "Total paid", "$2,925.00"},
		// The check's number is said with the check, and not again.
		{"Payment", "Paid by check on December 6, 2026.", "Questions", "accounts@larkspur.example · (802) 555-0142"},
		{"Larkspur Studio · Receipt RCT-2026-0415 · Page 1 of 1"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt does not say %q in\n%q", want, got)
		}
	}
	if slices.Contains(got, "Reference") {
		t.Errorf("a check's receipt names its number twice: %q", got)
	}
	paid, _ := stampFiles.ReadFile("stamps/paid.png")
	if s := pages[0].stamps; len(s) != 1 || s[0].word != "PAID" || !bytes.Equal(s[0].art, paid) {
		t.Errorf("the receipt is stamped %+v", s)
	}
}

// Each way a payment comes by hand says itself, and what staff wrote with it
// when its name does not say that already.
func TestReceiptsOfEachWay(t *testing.T) {
	tests := []struct {
		method, reference string
		want              []string
		reference2        bool
	}{
		{models.MethodTransfer, "From Newport Bank", []string{"Paid with", "Bank transfer", "Received Dec 6, 2026"}, true},
		{models.MethodCash, "", []string{"Paid with", "Cash", "Received Dec 6, 2026"}, false},
		{models.MethodOther, "Wise", []string{"Paid with", "Wise", "Received Dec 6, 2026"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			r := receipt()
			r.Payment.Method, r.Payment.Reference = tt.method, tt.reference
			got := saidOn(receiptPages(t, r, stamped))
			if !follows(got, tt.want...) {
				t.Errorf("the receipt does not say %q in\n%q", tt.want, got)
			}
			note := map[string]string{
				models.MethodTransfer: "Paid by bank transfer on December 6, 2026.",
				models.MethodCash:     "Paid in cash on December 6, 2026.",
				models.MethodOther:    "Paid on December 6, 2026.",
			}[tt.method]
			if !follows(got, "Payment", note) {
				t.Errorf("the receipt's payment note is not %q in\n%q", note, got)
			}
			if has := follows(got, "Reference", tt.reference); has != tt.reference2 {
				t.Errorf("the receipt's reference is said: %v, want %v, in\n%q", has, tt.reference2, got)
			}
		})
	}
}

// A receipt in a language with no catalog is in English; one on paper
// Settings does not know is on Letter; one Settings does not stamp has no
// stamp; and an invoice with nothing it was for says its number alone.
func TestReceiptAsSettingsHaveIt(t *testing.T) {
	r := receipt()
	r.Language, r.Payment.Number = "fr", "P-0007"
	r.Lines = r.Lines[:1]
	r.Lines[0].Title = ""
	pages := receiptPages(t, r, Options{Paper: "legal"})
	got := saidOn(pages)
	for _, want := range [][]string{
		{"Receipt", "Receipt", "RCT-P-0007", "Date", "Dec 6, 2026", "Payment", "P-0007"},
		{"Left to pay", "INV-2026-0358", "$1,475.00"},
	} {
		if !follows(got, want...) {
			t.Errorf("the receipt does not say %q in\n%q", want, got)
		}
	}
	if len(pages[0].stamps) != 0 {
		t.Errorf("an unstamped receipt has %d stamps", len(pages[0].stamps))
	}
	if left := at(t, pages[0], "Larkspur Studio · Receipt RCT-P-0007 · Page 1 of 1"); left.x != sheetLeft {
		t.Errorf("on paper Settings does not know, the foot starts at %v", left.x)
	}
	f, err := service(t).Receipt(r, Options{})
	if err != nil || f.Name != "RCT-P-0007.pdf" {
		t.Errorf("Receipt = %v, %v", f, err)
	}
}

// A receipt whose PDF cannot be written says which.
func TestReceiptThatCannotBeDrawn(t *testing.T) {
	due, _ := stampFiles.ReadFile("stamps/due.png")
	overdue, _ := stampFiles.ReadFile("stamps/overdue.png")
	paid, _ := stampFiles.ReadFile("stamps/paid.png")
	s, err := newService(fontFiles, wordFiles, fstest.MapFS{
		"stamps/due.png": {Data: due}, "stamps/overdue.png": {Data: overdue}, "stamps/paid.png": {Data: paid[:64]},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Receipt(receipt(), stamped); err == nil || !strings.Contains(err.Error(), "draw receipt RCT-2026-0415") {
		t.Errorf("Receipt = %v", err)
	}
}
