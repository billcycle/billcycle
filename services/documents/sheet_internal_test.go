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
	"math"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/billcycle/billcycle/models"
)

// sample is a sent invoice like the drawing's: from a studio to a dental
// practice, a taxed line and one that is not, standing as standing says.
func sample(standing string) Invoice {
	n := "INV-2026-0142"
	sent := time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC)
	return Invoice{
		Invoice: models.Invoice{
			Status: models.InvoiceDue, Number: &n, Title: "Workstation replacements", IssuedOn: "2026-11-18", DueOn: "2026-12-18",
			TermsDays: 30, Currency: "USD", TermsText: "Payment is due within 30 days.", Subtotal: 223500, TaxTotal: 10230, Total: 233730,
			SentAt: &sent,
			SentAs: &models.SentAs{
				Business: models.SentBusiness{
					Name: "Larkspur Studio", LegalName: "Larkspur Studio LLC", Address: "12 Church Street\nBurlington, VT 05401",
					Email: "billing@larkspur.example", Phone: "(802) 555-0142", DateFormat: "month_day_year",
				},
				Customer: models.SentCustomer{
					Name: "Harbor & Pine Dental", Contact: "Dana Whitlock", Email: "office@harborpine.example",
					AddressLine1: "48 Fore Street", City: "Portland", Region: "ME", Postcode: "04101", Country: "US",
				},
				ShowRates: true, Language: "en",
			},
		},
		Lines: []models.InvoiceLine{
			{Kind: models.LineItem, Description: "Workstation, 16 GB", Details: "Front desk and two operatories", Quantity: 3000, UnitPrice: 62000, Taxable: true, Amount: 186000},
			{Kind: models.LineItem, Description: "IT support", Details: "Imaging, data transfer and printer setup", Quantity: 3000, UnitPrice: 12500, Amount: 37500},
		},
		Taxes:    []models.InvoiceTax{{Kind: "state", Region: "ME", Rate: 5500, Base: 186000, Amount: 10230}},
		Standing: standing,
	}
}

// stamped are the options the drawing's PDF was drawn with.
var stamped = Options{Paper: PaperLetter, Stamps: true, Name: "{number} {customer}.pdf"}

// sheetOf is the sheet inv is laid out as.
func sheetOf(t *testing.T, s *Service, inv Invoice, opt Options) (*sheet, paper) {
	t.Helper()
	sh, pp, err := s.layout(inv, opt)
	if err != nil {
		t.Fatal(err)
	}
	return sh, pp
}

// laidOut is inv on its pages, as Invoice draws them.
func laidOut(t *testing.T, inv Invoice, opt Options) []page {
	t.Helper()
	sh, pp := sheetOf(t, service(t), inv, opt)
	return sh.paginate(pp)
}

// said is everything p says, in the order it is drawn.
func said(p page) []string {
	var out []string
	for _, m := range p.texts {
		out = append(out, m.text)
	}
	return out
}

// at is the first line on p that says text.
func at(t *testing.T, p page, text string) textMark {
	t.Helper()
	for _, m := range p.texts {
		if m.text == text {
			return m
		}
	}
	t.Fatalf("nothing on the page says %q; it says %q", text, said(p))
	return textMark{}
}

// right is where a line ends.
func right(m textMark) float64 { return m.x + m.st.width(m.text) }

// near reports whether a and b are the same place, to a hundredth of a pixel.
func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// The page is Letter, 816 pixels wide; the sheet runs from 60 to 756.
const sheetLeft, sheetRight = 60.0, 756.0

func TestSheet(t *testing.T) {
	p := laidOut(t, sample(models.InvoiceDue), stamped)[0]
	want := []string{
		"Larkspur Studio", "Larkspur Studio LLC", "12 Church Street", "Burlington, VT 05401", "billing@larkspur.example",
		"Invoice", "Invoice", "INV-2026-0142", "Date", "Nov 18, 2026", "Due", "Dec 18, 2026", "Terms", "Net 30",
		"Bill to", "Harbor & Pine Dental", "Dana Whitlock", "48 Fore Street", "Portland, ME 04101", "United States", "office@harborpine.example",
		"For", "Workstation replacements",
		"Description", "Qty", "Rate", "Tax", "Amount",
		"Workstation, 16 GB", "Front desk and two operatories", "3", "$620.00", "5.5%", "$1,860.00",
		"IT support", "Imaging, data transfer and printer setup", "3", "$125.00", "—", "$375.00",
		"Subtotal", "$2,235.00", "Maine sales tax 5.5% on", "$1,860.00", "$102.30", "Total", "$2,337.30", "Balance due", "$2,337.30",
		"Paying", "Checks to Larkspur Studio LLC, at the address above.",
		"Questions", "billing@larkspur.example · (802) 555-0142",
		"Terms", "Payment is due within 30 days.",
		"Larkspur Studio · Invoice INV-2026-0142 · Page 1 of 1",
	}
	if got := said(p); !slices.Equal(got, want) {
		t.Errorf("the sheet says\n%q\nwant\n%q", got, want)
	}
	// Who it is from is at the left; the word and the facts against the
	// right, the facts' labels in a column of their own.
	if m := at(t, p, "Larkspur Studio"); m.x != sheetLeft || m.st.size != sizeLarge {
		t.Errorf("the seller is at %v, %vpx", m.x, m.st.size)
	}
	if m := p.texts[5]; !near(right(m), sheetRight) || m.st.size != sizeHeading {
		t.Errorf("the word Invoice ends at %v, %vpx", right(m), m.st.size)
	}
	if !near(right(at(t, p, "INV-2026-0142")), sheetRight) || !near(right(at(t, p, "Date")), right(p.texts[6])) {
		t.Errorf("the facts are not set against the right")
	}
	// The boxes of the parties' row are 64 pixels apart.
	if forX := at(t, p, "For").x; !near(forX, right(at(t, p, "office@harborpine.example"))+64) {
		t.Errorf("For is at %v", forX)
	}
	// The table spans the sheet; the totals are 340 pixels at its right.
	if !near(right(at(t, p, "Amount")), sheetRight) || at(t, p, "Description").x != sheetLeft {
		t.Errorf("the lines' head does not span the sheet")
	}
	if m := at(t, p, "Subtotal"); !near(m.x, sheetRight-340) {
		t.Errorf("the totals start at %v", m.x)
	}
	// The notes sit in tracks: two fit beside each other, the third goes
	// under the first.
	if q, terms := at(t, p, "Questions"), at(t, p, "Payment is due within 30 days."); !near(q.x, sheetLeft+(696-32)/2+32) || terms.x != sheetLeft {
		t.Errorf("the notes are at %v and %v", q.x, terms.x)
	}
	if len(p.stamps) != 1 || p.stamps[0].art == nil || !near(p.stamps[0].x+p.stamps[0].w, sheetRight) {
		t.Errorf("the stamp is %+v", p.stamps)
	}
}

// A heading too wide to sit beside who the invoice is from goes under it, at
// the left, as a wrapping flex row puts it: its box as wide as it needs, and
// everything in it still set against that box's right.
func TestTopWraps(t *testing.T) {
	inv := sample(models.InvoiceDue)
	inv.Invoice.SentAs.Business.LegalName = "Larkspur Studio Creative Partnership of the Champlain Valley, a Limited Liability Company"
	p := laidOut(t, inv, stamped)[0]
	word, number, email := p.texts[5], at(t, p, "INV-2026-0142"), at(t, p, "billing@larkspur.example")
	if word.text != "Invoice" || !near(right(word), right(number)) || right(word) > sheetLeft+200 || word.y <= email.y {
		t.Errorf("the word is %q at %v to %v, %v down; the email %v down", word.text, word.x, right(word), word.y, email.y)
	}
	if label := p.texts[6]; label.x < sheetLeft || label.text != "Invoice" {
		t.Errorf("the facts start at %v", label.x)
	}
}

func TestTop(t *testing.T) {
	inv := sample(models.InvoiceDue)
	b := &inv.Invoice.SentAs.Business
	b.Name, b.LegalName, b.TaxNumber, b.Email = "", "", "12-3456789", ""
	got := said(laidOut(t, inv, stamped)[0])
	// No name to head it, no legal name, and the tax number said.
	if got[0] != "12 Church Street" || got[2] != "Tax ID 12-3456789" {
		t.Errorf("the head says %q", got[:4])
	}
	// Nor a name to send checks to, or to start the foot with: neither
	// leaves a gap where it would be.
	for _, want := range []string{"Checks to the address above.", "Invoice INV-2026-0142 · Page 1 of 1"} {
		if !slices.Contains(got, want) {
			t.Errorf("the sheet does not say %q in\n%q", want, got)
		}
	}
	inv = sample(models.InvoiceDue)
	inv.Invoice.SentAs.Business.LegalName = "Larkspur Studio"
	if got := said(laidOut(t, inv, stamped)[0]); got[1] != "12 Church Street" {
		t.Errorf("a legal name like the name was said again: %q", got[:3])
	}
}

func TestParties(t *testing.T) {
	inv := sample(models.InvoiceDue)
	c := &inv.Invoice.SentAs.Customer
	c.Contact, c.AddressLine2, c.City, c.Region, c.Postcode, c.Country, c.TaxID = "", "Suite 200", "", "", "04101", "", "98-7654321"
	inv.Invoice.Title = ""
	p := laidOut(t, inv, Options{Paper: PaperLetter})[0]
	got := said(p)
	i := slices.Index(got, "Bill to")
	if want := []string{"Bill to", "Harbor & Pine Dental", "48 Fore Street", "Suite 200", "04101", "office@harborpine.example", "Tax ID 98-7654321", "Description"}; !slices.Equal(got[i:i+len(want)], want) {
		t.Errorf("the parties say %q", got[i:i+8])
	}
	if len(p.stamps) != 0 {
		t.Errorf("an unstamped invoice has %d stamps", len(p.stamps))
	}
	// A box that does not fit beside the one before it wraps under it, 20
	// pixels below.
	inv = sample(models.InvoiceDue)
	inv.Invoice.Title = "Workstation replacements for the front desk, both operatories and the office manager's room, with their monitors"
	p = laidOut(t, inv, stamped)[0]
	if f, b := at(t, p, "For"), at(t, p, "Bill to"); f.x != sheetLeft || f.y <= at(t, p, "office@harborpine.example").y || b.x != sheetLeft {
		t.Errorf("For is at %v, %v", f.x, f.y)
	}
}

func TestStamp(t *testing.T) {
	due, _ := stampFiles.ReadFile("stamps/due.png")
	overdue, _ := stampFiles.ReadFile("stamps/overdue.png")
	for standing, want := range map[string]struct {
		word string
		art  []byte
	}{
		models.InvoiceDue:     {"DUE", due},
		models.InvoiceOverdue: {"OVERDUE", overdue},
		models.InvoiceVoid:    {"VOID", nil},
	} {
		st := laidOut(t, sample(standing), stamped)[0].stamps[0]
		if st.word != want.word || !slices.Equal(st.art, want.art) {
			t.Errorf("%s is stamped %q with %d bytes of art", standing, st.word, len(st.art))
		}
		// The box is the one the screen lays the stamp out in: its frame
		// and padding around the word, one em tall inside them.
		if w := (2*stampFrame+stampLeft+stampRight)*stampSize + st.st.width(st.word); !near(st.w, w) || !near(st.h, (2*stampFrame+stampTop+stampBottom+1)*stampSize) {
			t.Errorf("%s's stamp is %v by %v", standing, st.w, st.h)
		}
	}
	// In a language other than English, the kit's stamps (which say their
	// word in English) give way to the word drawn in the frame.
	en, _ := wordFiles.ReadFile("words/en.json")
	s, err := newService(fontFiles, fstest.MapFS{"words/en.json": {Data: en}, "words/de.json": {Data: []byte(`{"statuses": {"due": "Fällig"}}`)}}, stampFiles)
	if err != nil {
		t.Fatal(err)
	}
	inv := sample(models.InvoiceDue)
	inv.Invoice.SentAs.Language = "de"
	sh, pp := sheetOf(t, s, inv, stamped)
	if st := sh.paginate(pp)[0].stamps[0]; st.word != "FÄLLIG" || st.art != nil {
		t.Errorf("a German invoice is stamped %q with art %v", st.word, st.art != nil)
	}
}

func TestLineTable(t *testing.T) {
	inv := sample(models.InvoiceDue)
	inv.Lines = append(inv.Lines,
		models.InvoiceLine{Kind: models.LineDiscount, Description: "Loyalty discount", DiscountPercent: 10000, Amount: -22350},
		models.InvoiceLine{Kind: models.LineDiscount, Description: "Credit for October", DiscountAmount: 5000, Amount: -5000},
	)
	inv.Taxes = append(inv.Taxes, models.InvoiceTax{Kind: "local", Region: "ME", Town: "Portland", Rate: 1000, Base: 186000, Amount: 1860})
	p := laidOut(t, inv, stamped)[0]
	got := said(p)
	// A percent discount shows its percent as its rate and an amount
	// discount nothing; neither has a quantity, and neither is taxed. The
	// tax column says every tax a taxable line pays, together.
	for _, want := range [][]string{
		{"Workstation, 16 GB", "Front desk and two operatories", "3", "$620.00", "6.5%", "$1,860.00"},
		{"Loyalty discount", "10%", "—", "\u2212$223.50"},
		{"Credit for October", "—", "\u2212$50.00"},
	} {
		i := slices.Index(got, want[0])
		if i < 0 || !slices.Equal(got[i:i+len(want)], want) {
			t.Errorf("a row says %q, want %q", got[max(i, 0):max(i, 0)+len(want)], want)
		}
	}
	// Without the tax column, the table has four.
	inv = sample(models.InvoiceDue)
	inv.Invoice.SentAs.ShowRates = false
	got = said(laidOut(t, inv, stamped)[0])
	if i := slices.Index(got, "Description"); !slices.Equal(got[i:i+4], []string{"Description", "Qty", "Rate", "Amount"}) {
		t.Errorf("the head says %q", got[i:i+5])
	}
	// An invoice that charges no tax shows a dash for its taxable lines.
	inv = sample(models.InvoiceDue)
	inv.Taxes = nil
	got = said(laidOut(t, inv, stamped)[0])
	if i := slices.Index(got, "Workstation, 16 GB"); got[i+4] != "—" {
		t.Errorf("an untaxed invoice's taxable line says %q", got[i:i+6])
	}
}

func TestAutoColumns(t *testing.T) {
	mins, maxs := []float64{50, 20, 30}, []float64{150, 20, 30}
	for _, c := range []struct {
		width float64
		want  []float64
	}{
		// Room for all at their widest: each grows by its share of the rest.
		{400, []float64{300, 40, 60}},
		// Less: each from its narrowest, the room going to the one that
		// would be wider.
		{150, []float64{100, 20, 30}},
		// Not even that: each as narrow as it can be.
		{90, []float64{50, 20, 30}},
	} {
		if got := autoColumns(mins, maxs, c.width); !slices.Equal(got, c.want) {
			t.Errorf("autoColumns at %v = %v, want %v", c.width, got, c.want)
		}
	}
	// Columns with nothing in them stay empty.
	if got := autoColumns([]float64{0, 0}, []float64{0, 0}, 100); !slices.Equal(got, []float64{0, 0}) {
		t.Errorf("empty columns = %v", got)
	}
}

func TestTotals(t *testing.T) {
	inv := sample(models.InvoiceVoid)
	// A tax the invoice charged on nothing is not printed.
	inv.Taxes = append(inv.Taxes, models.InvoiceTax{Kind: "named", Name: "Hospitality levy", Rate: 2000})
	p := laidOut(t, inv, stamped)[0]
	got := said(p)
	i := slices.Index(got, "Subtotal")
	// With nothing owed, the amounts' column is narrower, and the tax's
	// words have room for a line.
	if want := []string{"Subtotal", "$2,235.00", "Maine sales tax 5.5% on $1,860.00", "$102.30", "Total", "$2,337.30", "Balance", "$0.00", "Void", "Nothing is owed on this invoice."}; !slices.Equal(got[i:i+len(want)], want) {
		t.Errorf("a void invoice's totals say %q", got[i:i+len(want)])
	}
	// The total is over a hairline and the balance over a rule in the
	// text's ink, each in two lengths, under the words and the amounts,
	// drawn a whole pixel thick as Chrome draws the stylesheet's 1.5.
	var total, balance int
	for _, r := range p.rules {
		switch {
		case r.ink == inkBorder && r.x >= sheetRight-340 && r.h == 1:
			total++
		case r.ink == inkText && r.x >= sheetRight-340 && r.h == 1:
			balance++
		}
	}
	if total != 2 || balance != 2 {
		t.Errorf("the totals have %d hairlines and %d rules", total, balance)
	}

	// What payments paid as they came in and what account credit paid are
	// each a line of their own, as the drawing's sheet has them; one with
	// nothing is left out.
	tests := []struct {
		name         string
		paid, credit int64
		want         []string
	}{
		{"paid in part, and by credit", 100000, 30000,
			[]string{"Total", "$2,337.30", "Paid", "\u2212$700.00", "Credit applied", "\u2212$300.00", "Balance due", "$1,337.30"}},
		{"by credit alone", 30000, 30000,
			[]string{"Total", "$2,337.30", "Credit applied", "\u2212$300.00", "Balance due", "$2,037.30"}},
		{"by payments alone", 30000, 0, []string{"Total", "$2,337.30", "Paid", "\u2212$300.00", "Balance due", "$2,037.30"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := sample(models.InvoiceDue)
			inv.Invoice.AmountPaid, inv.Invoice.AmountCredit = tt.paid, tt.credit
			got := said(laidOut(t, inv, stamped)[0])
			i := slices.Index(got, "Total")
			if i < 0 || len(got) < i+len(tt.want) || !slices.Equal(got[i:i+len(tt.want)], tt.want) {
				t.Errorf("the totals say %q", got[i:])
			}
		})
	}
}

func TestBorder(t *testing.T) {
	for w, want := range map[float64]float64{0.5: 0.5, 1: 1, 1.5: 1, 2.7: 2} {
		if got := border(w); got != want {
			t.Errorf("border(%v) = %v, want %v", w, got, want)
		}
	}
}

func TestNotes(t *testing.T) {
	for _, c := range []struct {
		name  string
		edit  func(*Invoice)
		notes []string
	}{
		{"no address", func(inv *Invoice) { inv.Invoice.SentAs.Business.Address = "" }, []string{"Questions", "Terms"}},
		{"no legal name", func(inv *Invoice) { inv.Invoice.SentAs.Business.LegalName = "" }, []string{"Paying", "Questions", "Terms"}},
		{"no way to ask", func(inv *Invoice) {
			inv.Invoice.SentAs.Business.Email, inv.Invoice.SentAs.Business.Phone = "", ""
		}, []string{"Paying", "Terms"}},
		{"a phone only", func(inv *Invoice) { inv.Invoice.SentAs.Business.Email = "" }, []string{"Paying", "Questions", "Terms"}},
		{"no terms", func(inv *Invoice) { inv.Invoice.TermsText = "" }, []string{"Paying", "Questions"}},
	} {
		inv := sample(models.InvoiceDue)
		c.edit(&inv)
		p := laidOut(t, inv, stamped)[0]
		var heads []string
		for _, m := range p.texts {
			if m.st.size == sizeLabel && m.st.ink == inkText {
				heads = append(heads, m.text)
			}
		}
		if !slices.Equal(heads, c.notes) {
			t.Errorf("%s: the notes are %q, want %q", c.name, heads, c.notes)
		}
	}
	inv := sample(models.InvoiceDue)
	inv.Invoice.SentAs.Business.LegalName = ""
	if p := laidOut(t, inv, stamped)[0]; !slices.Contains(said(p), "Checks to Larkspur Studio, at the address above.") {
		t.Errorf("without a legal name, checks are not to the name: %q", said(p))
	}
	inv.Invoice.SentAs.Business.Email = ""
	if p := laidOut(t, inv, stamped)[0]; !slices.Contains(said(p), "(802) 555-0142") {
		t.Errorf("a phone alone is not said: %q", said(p))
	}
}

// A paid invoice says when it was paid in place of how to pay, and what
// paid it, as its receipt names it, when one payment paid it all; paid by
// more than one, or partly with credit, it says when alone.
func TestPaidNote(t *testing.T) {
	for _, c := range []struct {
		name string
		by   *models.Payment
		want string
	}{
		{"by a card", &models.Payment{Method: models.MethodCard, CardBrand: "visa", Last4: "4242"},
			"Paid in full on December 15, 2026 by Visa ••4242. Thank you."},
		{"by a bank account", &models.Payment{Method: models.MethodBankAccount, BankName: "Ledyard Bank", Last4: "3307"},
			"Paid in full on December 15, 2026 by Ledyard Bank ••3307. Thank you."},
		{"through PayPal", &models.Payment{Method: models.MethodPayPal},
			"Paid in full on December 15, 2026 by PayPal. Thank you."},
		{"by check", &models.Payment{Method: models.MethodCheck, Reference: "10482"},
			"Paid in full on December 15, 2026 by Check 10482. Thank you."},
		{"by more than one", nil, "Paid in full on December 15, 2026. Thank you."},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv := sample(models.InvoicePaid)
			inv.Invoice.Status, inv.Invoice.AmountPaid = models.InvoicePaid, inv.Invoice.Total
			inv.PaidOn, inv.PaidBy = "2026-12-15", c.by
			// The note wraps in its track, so its lines are read as one.
			got := strings.Join(said(laidOut(t, inv, stamped)[0]), " ")
			if !strings.Contains(got, " Paid "+c.want+" Questions ") || strings.Contains(got, "Paying") {
				t.Errorf("the paid invoice says %q", got)
			}
		})
	}
}

// The invoice's note prints under its totals, Settings' note at the foot of
// every invoice under the notes, each as typed: a blank line keeps its room,
// and the line end that closes a note makes none.
func TestMessages(t *testing.T) {
	inv := sample(models.InvoiceDue)
	inv.Invoice.Note = "Thank you for your business.\n\nThe monitors follow next week.\n"
	inv.Invoice.SentAs.FootNote = "Larkspur Studio is a member of the Lake Champlain Chamber."
	pages := laidOut(t, inv, stamped)
	var got []string
	for _, p := range pages {
		got = append(got, said(p)...)
	}
	i, j := slices.Index(got, "Thank you for your business."), slices.Index(got, "Paying")
	if i < 0 || got[i+1] != "The monitors follow next week." || i > j {
		t.Errorf("the invoice's note says %q", got)
	}
	first := at(t, pages[0], "Thank you for your business.")
	if next := at(t, pages[0], "The monitors follow next week."); !near(next.y-first.y, 2*sizeText*leading) {
		t.Errorf("the note's blank line is %v tall", next.y-first.y-sizeText*leading)
	}
	if k := slices.Index(got, "Larkspur Studio is a member of the Lake Champlain Chamber."); k < j || k != len(got)-2 {
		t.Errorf("the foot note is at %d of %q", k, got)
	}
	// A note that is only spaces is none.
	inv.Invoice.Note, inv.Invoice.SentAs.FootNote = " \n ", "\n"
	if got, want := said(laidOut(t, inv, stamped)[0]), said(laidOut(t, sample(models.InvoiceDue), stamped)[0]); !slices.Equal(got, want) {
		t.Errorf("blank notes were printed: %q", got)
	}
}

// The note on paying says how the invoice could be paid online when it was
// sent, at the portal's address, by each way, a card's fee and PayPal's in
// their terms and a bank account's none beside either, before the check to
// the address above; an invoice sent before PayPal was named says what it did
// then, one that could not be paid online says the check alone, and one with
// neither has no note.
func TestPayingOnline(t *testing.T) {
	site := "billing.larkspur.example"
	checks := "Checks to Larkspur Studio LLC, at the address above."
	for _, c := range []struct {
		name    string
		paying  *models.SentPaying
		address string
		want    string
	}{
		{"not online", nil, "12 Church Street", checks},
		{"a card with a fee", &models.SentPaying{Site: site, Methods: []string{models.MethodCard}, FeeRate: 3000},
			"12 Church Street",
			"Pay online at billing.larkspur.example: card (a 3% processing fee is added). " + checks},
		{"a card and a bank account", &models.SentPaying{
			Site: site, Methods: []string{models.MethodCard, models.MethodBankAccount}, FeeRate: 2900, FeeFixed: 30,
		}, "12 Church Street",
			"Pay online at billing.larkspur.example: card (a 2.9% + $0.30 processing fee is added) or bank account (no fee). " +
				checks},
		{"a fixed fee", &models.SentPaying{Site: site, Methods: []string{models.MethodCard}, FeeFixed: 50}, "12 Church Street",
			"Pay online at billing.larkspur.example: card (a $0.50 processing fee is added). " + checks},
		{"no fee", &models.SentPaying{Site: site, Methods: []string{models.MethodCard, models.MethodBankAccount}},
			"12 Church Street", "Pay online at billing.larkspur.example: card or bank account. " + checks},
		{"a card, PayPal and a bank account, each fee its own", &models.SentPaying{
			Site: site, Methods: []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount},
			FeeRate: 3000, PayPalFeeRate: 3500,
		}, "12 Church Street",
			"Pay online at billing.larkspur.example: card (a 3% processing fee is added), PayPal (a 3.5% fee) or " +
				"bank account (no fee). " + checks},
		{"PayPal's fee alone", &models.SentPaying{
			Site: site, Methods: []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount},
			PayPalFeeRate: 3490, PayPalFeeFixed: 49,
		}, "12 Church Street",
			"Pay online at billing.larkspur.example: card, PayPal (a 3.49% + $0.49 fee) or bank account (no fee). " +
				checks},
		{"PayPal with no fee", &models.SentPaying{
			Site: site, Methods: []string{models.MethodCard, models.MethodPayPal}, FeeRate: 3000,
		}, "12 Church Street",
			"Pay online at billing.larkspur.example: card (a 3% processing fee is added) or PayPal. " + checks},
		{"no address", &models.SentPaying{Site: site, Methods: []string{models.MethodCard}, FeeRate: 3000}, "",
			"Pay online at billing.larkspur.example: card (a 3% processing fee is added)."},
		{"no way", &models.SentPaying{Site: site}, "", ""},
		{"online alone, a check turned off", &models.SentPaying{
			Site: site, Methods: []string{models.MethodBankAccount}, OnlineOnly: true,
		}, "12 Church Street", "Pay online at billing.larkspur.example: bank account."},
		{"no way online, whatever was turned off", &models.SentPaying{Site: site, OnlineOnly: true}, "12 Church Street", checks},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv := sample(models.InvoiceDue)
			inv.Invoice.SentAs.Paying, inv.Invoice.SentAs.Business.Address = c.paying, c.address
			sh, _ := sheetOf(t, service(t), inv, stamped)
			n, ok := sh.paying()
			if ok != (c.want != "") || n.text != c.want || (ok && n.head != "Paying") {
				t.Errorf("the note is %+v (%v), want %q", n, ok, c.want)
			}
		})
	}
}

// A choice among more than two ways names them all, the last after "or".
func TestOr(t *testing.T) {
	w := service(t).wordsIn(fallback)
	for _, c := range []struct {
		items []string
		want  string
	}{
		{nil, ""},
		{[]string{"card"}, "card"},
		{[]string{"card", "bank account"}, "card or bank account"},
		{[]string{"card", "PayPal", "bank account"}, "card, PayPal or bank account"},
	} {
		if got := w.or(c.items); got != c.want {
			t.Errorf("%q: %q, want %q", c.items, got, c.want)
		}
	}
}
