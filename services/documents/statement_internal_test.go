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

	"github.com/billcycle/billcycle/models"
)

// statement is Harbor & Pine Dental's account with the studio from November
// 1 to December 6, as the drawing's: four invoices, two of them open and
// neither late.
func statement() Statement {
	return Statement{
		Business: models.SentBusiness{
			Name: "Larkspur Studio", Address: "12 Church Street, Suite 4\nBurlington, VT 05401", Email: "accounts@larkspur.example",
			Phone: "(802) 555-0142", DateFormat: "month_day_year",
		},
		Customer: models.SentCustomer{Name: "Harbor & Pine Dental", Contact: "Dana Whitlock", City: "Portland", Region: "ME", Email: "office@harborpine.example"},
		Language: "en", Currency: "USD", Today: "2026-12-06", From: "2026-11-01",
		Lines: []StatementLine{
			{Day: "2026-11-01", Number: "INV-2026-0368", Title: "Managed IT & website care", Amount: 95000},
			{Day: "2026-11-18", Number: "INV-2026-0406", Title: "Workstation replacements", Amount: 233730},
			{Day: "2026-12-01", Number: "INV-2026-0407", Title: "Managed IT & website care", Amount: 95000},
			{Day: "2026-12-03", Number: "INV-2026-0435", Title: "Patient portal integration, November", Amount: 195750},
		},
		Open: []OpenInvoice{{"INV-2026-0406", "2026-12-18", 233730}, {"INV-2026-0435", "2027-01-02", 195750}},
	}
}

// statementPages is st laid out on its pages, as Statement draws them.
func statementPages(t *testing.T, st Statement, opt Options) []page {
	t.Helper()
	sh, pp := service(t).statementLayout(st, opt)
	return sh.paginate(pp)
}

// saidOn is everything pages say, in the order each is drawn.
func saidOn(pages []page) []string {
	var out []string
	for _, p := range pages {
		out = append(out, said(p)...)
	}
	return out
}

// follows reports whether want appear in got one after another.
func follows(got []string, want ...string) bool {
	for i := range got {
		if len(got)-i >= len(want) && slices.Equal(got[i:i+len(want)], want) {
			return true
		}
	}
	return false
}

func TestStatement(t *testing.T) {
	f, err := service(t).Statement(statement(), stamped)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Statement-HP-2026-12.pdf" || f.Pages != 2 || !bytes.HasPrefix(f.Data, []byte("%PDF-")) ||
		!bytes.Contains(f.Data, []byte("/Title <"+pdfString("Statement HP-2026-12")+">")) {
		t.Errorf("the statement is %q, %d pages", f.Name, f.Pages)
	}

	pages := statementPages(t, statement(), stamped)
	got := saidOn(pages)
	for _, want := range [][]string{
		{"Statement", "Date", "Dec 6, 2026", "Period", "Nov 1 to Dec 6", "Balance due", "$6,194.80"},
		{"Statement for", "Harbor & Pine Dental", "Dana Whitlock", "Portland, ME", "office@harborpine.example"},
		{"Open invoices", "2 invoices", "Nothing overdue"},
		{"Date", "Description", "Charges", "Payments", "Balance"},
		// From the opening balance, each invoice raises the balance.
		{"Nov 1", "Opening balance", "$0.00"},
		{"Nov 1", "Invoice INV-2026-0368", "Managed IT & website care", "$950.00", "$950.00"},
		{"Nov 18", "Invoice INV-2026-0406", "Workstation replacements", "$2,337.30", "$3,287.30"},
		{"Dec 3", "Invoice INV-2026-0435", "Patient portal integration, November", "$1,957.50", "$6,194.80"},
		{"Opening balance, Nov 1", "$0.00", "Invoices and fees", "$6,194.80", "Payments", "$0.00", "Balance due", "$6,194.80"},
		// What is owed by age: only what is open, and none of it late.
		{"Not yet due", "$4,294.80", "1–30 days", "$0.00", "31–60 days", "$0.00", "61–90 days", "$0.00", "Over 90 days", "$0.00"},
		{"Paying", "Checks to Larkspur Studio, at the address above.", "Questions", "accounts@larkspur.example · (802) 555-0142"},
		{"Larkspur Studio · Statement HP-2026-12 · Page 2 of 2"},
	} {
		if !follows(got, want...) {
			t.Errorf("the statement does not say %q in\n%q", want, got)
		}
	}
	if slices.Contains(got, "Overdue") || len(pages[0].stamps) != 0 {
		t.Errorf("a statement with nothing late says it is")
	}
	// Payable online today, it says so before the check.
	st := statement()
	st.Paying = &models.SentPaying{Site: "billing.larkspur.example", Methods: []string{models.MethodCard}, FeeRate: 3000}
	if got := saidOn(statementPages(t, st, stamped)); !follows(got, "Paying",
		"Pay online at billing.larkspur.example: card (a 3%", "processing fee is added). Checks to Larkspur Studio,",
		"at the address above.") {
		t.Errorf("the statement payable online says %q", got)
	}
	// The ages are five boxes in a frame with rounded corners, a pixel apart.
	if f := pages[0].frames; len(f) != 1 || f[0].radius != 6 || !near(f[0].w, sheetRight-sheetLeft) {
		t.Errorf("the ages' frame is %+v", f)
	}
}

// An account with invoices late is stamped overdue, says how much of it is,
// and which invoices are late since when, the longest late first; its ages
// say how late.
func TestAnOverdueStatement(t *testing.T) {
	st := statement()
	st.Today = "2027-01-20"
	pages := statementPages(t, st, stamped)
	got := saidOn(pages)
	for _, want := range [][]string{
		// The period's first day is of another year, so it keeps its year.
		{"Period", "Nov 1, 2026 to Jan 20"},
		{"2 invoices", "$4,294.80 overdue"},
		{"Not yet due", "$0.00", "1–30 days", "$1,957.50", "31–60 days", "$2,337.30"},
		// Wrapped in its track, after a hyphen, as Chrome breaks it.
		{"Overdue", "INV-2026-0406 was due December 18, 2026; INV-", "2026-0435 was due January 2, 2027.", "Paying"},
		{"Larkspur Studio · Statement HP-2027-01 · Page 2 of 2"},
	} {
		if !follows(got, want...) {
			t.Errorf("the overdue statement does not say %q in\n%q", want, got)
		}
	}
	overdue, _ := stampFiles.ReadFile("stamps/overdue.png")
	if s := pages[0].stamps; len(s) != 1 || s[0].word != "OVERDUE" || !bytes.Equal(s[0].art, overdue) {
		t.Errorf("the overdue statement is stamped %+v", s)
	}
	// Unstamped, as Settings may say, it still says what is late.
	if s := statementPages(t, st, Options{Paper: PaperA4})[0].stamps; len(s) != 0 {
		t.Errorf("an unstamped statement has %d stamps", len(s))
	}
}

func TestStatementLines(t *testing.T) {
	st := statement()
	// A payment lowers the balance, under Payments.
	st.Lines = append(st.Lines, StatementLine{Day: "2026-12-05", Number: "INV-2026-0368", Amount: -95000})
	st.Open, st.Opening, st.Language = st.Open[:1], 12500, "fr"
	got := saidOn(statementPages(t, st, stamped))
	for _, want := range [][]string{
		{"Nov 1", "Opening balance", "$125.00"},
		{"Dec 5", "Invoice INV-2026-0368", "$950.00", "$5,369.80"},
		{"Opening balance, Nov 1", "$125.00", "Invoices and fees", "$6,194.80", "Payments", "-$950.00", "Balance due", "$5,369.80"},
		{"Open invoices", "1 invoice", "Nothing overdue"},
	} {
		if !follows(got, want...) {
			t.Errorf("the statement does not say %q in\n%q", want, got)
		}
	}
	// A paper Settings does not know is Letter.
	st.Open = nil
	pages := statementPages(t, st, Options{Paper: "legal"})
	if got := saidOn(pages); !follows(got, "Open invoices", "None", "Nothing overdue") {
		t.Errorf("an account with nothing open says %q", got)
	}
	if f := pages[0].frames; len(f) != 1 || !near(f[0].w, sheetRight-sheetLeft) {
		t.Errorf("on paper Settings does not know, the sheet is %v wide", f[0].w)
	}
}

// Money given back from a payment is the payment taken back: under Payments,
// below zero, raising the balance again, and the period's payments are what
// came in less what went back.
func TestStatementRefunds(t *testing.T) {
	st := statement()
	st.Lines = append(st.Lines,
		StatementLine{Day: "2026-12-04", Number: "PAY-2026-0412", Amount: -95000, Payment: true,
			Method: models.MethodCheck, Reference: "3134"},
		StatementLine{Day: "2026-12-05", Number: "PAY-2026-0412", Amount: 20000, Refund: true},
	)
	got := saidOn(statementPages(t, st, stamped))
	for _, want := range [][]string{
		{"Dec 4", "Payment, thank you", "Check 3134", "$950.00", "$5,244.80"},
		{"Dec 5", "Refund of PAY-2026-0412", "-$200.00", "$5,444.80"},
		{"Invoices and fees", "$6,194.80", "Payments", "-$750.00", "Balance due", "$5,444.80"},
	} {
		if !follows(got, want...) {
			t.Errorf("the statement does not say %q in\n%q", want, got)
		}
	}
}

// A customer whose payments came to more than they were billed has account
// credit, which the statement ends in, by its name, rather than in less than
// nothing due; the balance after each line still runs below zero, as it is
// what they owe.
func TestAStatementInCredit(t *testing.T) {
	st := statement()
	st.Lines = append(st.Lines, StatementLine{Day: "2026-12-05", Number: "PAY-2026-0412", Amount: -640000,
		Payment: true, Method: models.MethodTransfer})
	st.Open = nil
	got := saidOn(statementPages(t, st, stamped))
	for _, want := range [][]string{
		{"Period", "Nov 1 to Dec 6", "Account credit", "$205.20"},
		{"Dec 5", "Payment, thank you", "Bank transfer", "$6,400.00", "-$205.20"},
		{"Invoices and fees", "$6,194.80", "Payments", "-$6,400.00", "Account credit", "$205.20"},
	} {
		if !follows(got, want...) {
			t.Errorf("the statement in credit does not say %q in\n%q", want, got)
		}
	}
	if slices.Contains(got, "Balance due") {
		t.Errorf("the statement in credit says a balance is due:\n%q", got)
	}
}

func TestStatementNumber(t *testing.T) {
	for name, want := range map[string]string{
		"Harbor & Pine Dental":     "HP-2026-12",
		"Kestrel Law":              "KL-2026-12",
		"Juniper Ridge Veterinary": "JR-2026-12",
		"Acme":                     "AC-2026-12",
		"Łódź Bakery":              "ŁB-2026-12",
		"3M":                       "3M-2026-12",
		"& —":                      "X-2026-12",
	} {
		if got := statementNumber(name, "2026-12-08"); got != want {
			t.Errorf("statementNumber(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestStatementDays(t *testing.T) {
	sh, _ := service(t).statementLayout(statement(), stamped)
	for _, c := range []struct{ format, day, want string }{
		{"month_day_year", "2026-11-01", "Nov 1"},
		{"month_day_year", "2025-11-01", "Nov 1, 2025"},
		{"day_month_year", "2026-11-01", "1 Nov"},
		{"numeric", "2026-11-01", "11/01/2026"},
		{"iso", "2026-11-01", "2026-11-01"},
		{"month_day_year", "soon", "soon"},
	} {
		sh.business.DateFormat = c.format
		if got := sh.short(c.day); got != c.want {
			t.Errorf("short(%q) as %s = %q, want %q", c.day, c.format, got, c.want)
		}
	}
	if longDay("2026-12-18") != "December 18, 2026" || longDay("soon") != "soon" {
		t.Errorf("longDay = %q", longDay("2026-12-18"))
	}
	for due, want := range map[string]int{
		"2026-12-06": 0, "2026-12-30": 0, "2026-12-05": 1, "2026-11-06": 1, "2026-11-05": 2, "2026-10-07": 2,
		"2026-10-06": 3, "2026-09-07": 3, "2026-09-06": 4, "soon": 0,
	} {
		if got := lateness(due, "2026-12-06"); got != want {
			t.Errorf("lateness(%s) = %d, want %d", due, got, want)
		}
	}
}

// A statement whose PDF cannot be written says which.
func TestStatementThatCannotBeDrawn(t *testing.T) {
	due, _ := stampFiles.ReadFile("stamps/due.png")
	overdue, _ := stampFiles.ReadFile("stamps/overdue.png")
	paid, _ := stampFiles.ReadFile("stamps/paid.png")
	s, err := newService(fontFiles, wordFiles, fstest.MapFS{
		"stamps/due.png": {Data: due}, "stamps/overdue.png": {Data: overdue[:64]}, "stamps/paid.png": {Data: paid},
	})
	if err != nil {
		t.Fatal(err)
	}
	st := statement()
	st.Today = "2027-01-20"
	if _, err := s.Statement(st, stamped); err == nil || !strings.Contains(err.Error(), "draw statement HP-2027-01") {
		t.Errorf("Statement = %v", err)
	}
}
