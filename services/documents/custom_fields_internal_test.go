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
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// The fields a sent invoice kept print as the pages' sheet prints them: its
// own that show on the PDF among the facts after its terms, and its
// customer's under who it is to, a line each; a date as the business writes
// its days, yes or no in words, several choices joined. A field shown only in
// the portal, or kept for staff, is not printed.
func TestTheInvoicesFields(t *testing.T) {
	inv := sample(models.InvoiceDue)
	inv.Invoice.SentAs.Fields = []models.SentField{
		{Name: "PO number", Kind: models.FieldText, Value: "PO-4471", OnPDF: true, InPortal: true},
		{Name: "Cost centre", Kind: models.FieldText, Value: "CC-12"},
		{Name: "Delivered", Kind: models.FieldDate, Value: "2026-11-20", OnPDF: true},
		{Name: "Portal note", Kind: models.FieldText, Value: "Ask for Dana", InPortal: true},
		{Name: "Signed", Kind: models.FieldYesNo, Value: "yes", OnPDF: true},
		{Name: "Checked by", Kind: models.FieldSeveralOf, Value: `["Ana","Ben"]`, OnPDF: true},
	}
	inv.Invoice.SentAs.CustomerFields = []models.SentField{
		{Name: "PO required", Kind: models.FieldYesNo, Value: "no", OnPDF: true},
		{Name: "Buyer", Kind: models.FieldText, Value: "Ines Duarte", InPortal: true},
		{Name: "Seats", Kind: models.FieldNumber, Value: "12.5", OnPDF: true, InPortal: true},
	}
	p := laidOut(t, inv, stamped)[0]
	got := said(p)
	for _, want := range [][]string{
		{"Terms", "Net 30", "PO number", "PO-4471", "Delivered", "Nov 20, 2026", "Signed", "Yes", "Checked by", "Ana, Ben",
			"Bill to"},
		{"office@harborpine.example", "PO required: No", "Seats: 12.5", "For"},
	} {
		if !follows(got, want...) {
			t.Errorf("the sheet does not say %q in\n%q", want, got)
		}
	}
	for _, kept := range []string{"Cost centre", "CC-12", "Portal note", "Ask for Dana", "Buyer: Ines Duarte"} {
		if slices.Contains(got, kept) {
			t.Errorf("the sheet prints %q", kept)
		}
	}
	// The fields stand in the facts' columns, set against the right as the
	// invoice's own facts are.
	if !near(right(at(t, p, "PO-4471")), sheetRight) || !near(right(at(t, p, "Checked by")), right(at(t, p, "Terms"))) {
		t.Errorf("the fields' facts are not set against the right")
	}
	if at(t, p, "PO required: No").x != at(t, p, "Dana Whitlock").x {
		t.Errorf("the customer's fields are not under who the invoice is to")
	}
}

// A quote prints its own fields that show on the PDF after the day it is
// valid until, and its customer's under who it is prepared for.
func TestTheQuotesFields(t *testing.T) {
	q := quote()
	q.Fields = []models.SentField{
		{Name: "Wanted by", Kind: models.FieldDate, Value: "2027-01-15", OnPDF: true, InPortal: true},
		{Name: "Margin", Kind: models.FieldNumber, Value: "22"},
	}
	q.CustomerFields = []models.SentField{{Name: "PO required", Kind: models.FieldYesNo, Value: "yes", OnPDF: true}}
	got := saidOn(quotePages(t, q, stamped))
	for _, want := range [][]string{
		{"Valid until", "Dec 30, 2026", "Wanted by", "Jan 15, 2027", "Prepared for"},
		{"office@harborpine.example", "PO required: Yes", "For"},
	} {
		if !follows(got, want...) {
			t.Errorf("the quote does not say %q in\n%q", want, got)
		}
	}
	if slices.Contains(got, "Margin") {
		t.Error("the quote prints a field kept for staff")
	}
}

// A receipt prints its payment's fields that show on the PDF among its facts,
// after the payment's number.
func TestTheReceiptsFields(t *testing.T) {
	r := receipt()
	r.Fields = []models.SentField{
		{Name: "Deposit slip", Kind: models.FieldText, Value: "DS-0193", OnPDF: true},
		{Name: "Banked", Kind: models.FieldYesNo, Value: "no"},
	}
	got := saidOn(receiptPages(t, r, stamped))
	if want := []string{"Payment", "PAY-2026-0415", "Deposit slip", "DS-0193", "Received from"}; !follows(got, want...) {
		t.Errorf("the receipt does not say %q in\n%q", want, got)
	}
	if slices.Contains(got, "Banked") {
		t.Error("the receipt prints a field kept for staff")
	}
}

// Facts too wide for the page, as a long value in a field makes them, take
// the page's width and no more, under who the document is from: the value
// breaks over lines set against the right, its label beside the first, and
// the next fact starts under the last.
func TestFactsTooWideForThePage(t *testing.T) {
	inv := sample(models.InvoiceDue)
	long := strings.TrimSpace(strings.Repeat("Deliver to the loading dock at the back of the building. ", 4))
	inv.Invoice.SentAs.Fields = []models.SentField{
		{Name: "Delivery", Kind: models.FieldText, Value: long, OnPDF: true},
		{Name: "PO number", Kind: models.FieldText, Value: "PO-4471", OnPDF: true},
	}
	p := laidOut(t, inv, stamped)[0]
	for _, m := range p.texts {
		if m.x < sheetLeft-0.01 || right(m) > sheetRight+0.01 {
			t.Errorf("%q runs from %v to %v, off the sheet", m.text, m.x, right(m))
		}
	}
	if word := p.texts[5]; word.text != "Invoice" || !near(right(word), sheetRight) ||
		word.y < at(t, p, "billing@larkspur.example").y {
		t.Errorf("the word is %q at %v, %v: not under who it is from, against the right", word.text, word.x, word.y)
	}
	label := at(t, p, "Delivery")
	from := slices.IndexFunc(p.texts, func(m textMark) bool { return m == label })
	next := slices.IndexFunc(p.texts, func(m textMark) bool { return m.text == "PO number" })
	lines := p.texts[from+1 : next]
	var said []string
	for _, l := range lines {
		said = append(said, l.text)
		if !near(right(l), sheetRight) {
			t.Errorf("%q ends at %v", l.text, right(l))
		}
	}
	if len(lines) < 2 || strings.Join(said, " ") != long {
		t.Fatalf("the value is drawn as %q", said)
	}
	if lines[0].y != label.y {
		t.Errorf("the label is at %v, the value's first line at %v", label.y, lines[0].y)
	}
	if po := p.texts[next]; !near(po.y, lines[len(lines)-1].y+sizeText*leading+3) {
		t.Errorf("the next fact is at %v, the value's last line at %v", po.y, lines[len(lines)-1].y)
	}
}

// A grid's columns too wide for their room start at their narrowest and
// share what is left equally, none past its widest; with no room even for
// that, they share it by how narrow each can be.
func TestGridColumns(t *testing.T) {
	tests := []struct {
		name       string
		mins, maxs []float64
		width      float64
		want       []float64
	}{
		{"shared equally", []float64{10, 20}, []float64{500, 500}, 300, []float64{145, 155}},
		{"one at its widest", []float64{40, 50}, []float64{60, 900}, 400, []float64{60, 340}},
		{"all at their widest", []float64{40, 50}, []float64{60, 90}, 400, []float64{60, 90}},
		{"no room to share", []float64{100, 300}, []float64{100, 600}, 400, []float64{100, 300}},
		{"too narrow", []float64{100, 300}, []float64{150, 900}, 200, []float64{50, 150}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := gridColumns(tt.mins, tt.maxs, tt.width)
			if len(got) != len(tt.want) || !near(got[0], tt.want[0]) || !near(got[1], tt.want[1]) {
				t.Errorf("gridColumns = %v, want %v", got, tt.want)
			}
		})
	}
}
