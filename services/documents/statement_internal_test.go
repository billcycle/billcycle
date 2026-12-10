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
		Open: []OpenInvoice{
			{Number: "INV-2026-0406", DueOn: "2026-12-18", Owed: 233730},
			{Number: "INV-2026-0435", DueOn: "2027-01-02", Owed: 195750},
		},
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
	// PayPal among the ways, it names PayPal's fee beside the card's.
	st.Paying = &models.SentPaying{
		Site: "billing.larkspur.example", Methods: []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount},
		FeeRate: 3000, PayPalFeeRate: 3500,
	}
	if got := strings.Join(saidOn(statementPages(t, st, stamped)), " "); !strings.Contains(got,
		"Pay online at billing.larkspur.example: card (a 3% processing fee is added), PayPal (a 3.5% fee) or bank "+
			"account (no fee). Checks to Larkspur Studio, at the address above.") {
		t.Errorf("the statement payable with PayPal says %q", got)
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
	st.Open, st.Opening, st.Language = st.Open[:1], 12500, "sv"
	got := saidOn(statementPages(t, st, stamped))
	for _, want := range [][]string{
		{"Nov 1", "Opening balance", "$125.00"},
		{"Dec 5", "Invoice INV-2026-0368", "$950.00", "$5,369.80"},
		{"Opening balance, Nov 1", "$125.00", "Invoices and fees", "$6,194.80", "Payments", "\u2212$950.00", "Balance due", "$5,369.80"},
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

// copperline is Copperline Logistics' account from October 1 to December 6,
// as the drawing's overdue statement has it: paid up on October 11, then two
// invoices, the first late with a late fee standing on it, and another fee
// to come.
func copperline() Statement {
	st := statement()
	st.Customer = models.SentCustomer{Name: "Copperline Logistics", Contact: "Marcus Bell", City: "Albany", Region: "NY"}
	st.From, st.Opening = "2026-10-01", 145000
	rule := &models.SentLateFee{Rate: 1500, Smallest: 2500, After: 14, Every: 30, Most: 3}
	st.Lines = []StatementLine{
		{Day: "2026-10-11", Number: "PAY-2026-0388", Amount: -145000, Payment: true, Method: models.MethodTransfer},
		{Day: "2026-10-15", Number: "INV-2026-0358", Title: "Fleet dashboard hosting", Amount: 145000},
		{Day: "2026-11-15", Number: "INV-2026-0402", Title: "Fleet dashboard hosting", Amount: 145000},
		{Day: "2026-11-28", Number: "INV-2026-0358", Amount: 2500, Fee: true, Rule: rule},
	}
	st.Open = []OpenInvoice{
		{Number: "INV-2026-0358", DueOn: "2026-11-14", Owed: 147500, Fees: 1, FeesTotal: 2500, FeeOn: "2026-11-28",
			NextOn: "2026-12-28", Next: 2500, Every: 30, Most: 3},
		{Number: "INV-2026-0402", DueOn: "2026-12-15", Owed: 145000},
	}
	return st
}

// A late fee is a line of its own, as drawn, on the day it was added, with
// the rule it came by under it, raising the balance; the note on the late
// invoice says the fee and how often another comes.
func TestStatementLateFees(t *testing.T) {
	got := saidOn(statementPages(t, copperline(), stamped))
	for _, want := range [][]string{
		{"Balance due", "$2,925.00"},
		{"2 invoices", "$1,475.00 overdue"},
		{"Nov 28", "Late fee on INV-2026-0358", "1.5% a month, at least $25.00", "$25.00", "$2,925.00"},
		{"Invoices and fees", "$2,925.00", "Payments", "\u2212$1,450.00", "Balance due", "$2,925.00"},
		{"Overdue", "INV-2026-0358 was due November 14, 2026. A late", "fee of $25.00 was added on November 28, 2026;",
			"another is added every 30 days while it stays unpaid,", "3 at most.", "Paying"},
	} {
		if !follows(got, want...) {
			t.Errorf("the statement does not say %q in\n%q", want, got)
		}
	}
}

// What the note says of each late invoice's fees, and what a fee's line says
// of its rule, by what stands and what comes: several fees, what they came
// to; none to come, nothing of another; daily fees, every day; none yet, the
// first; and none, as before. Any invoice telling of fees makes each its own
// sentences.
func TestStatementLateFeeWords(t *testing.T) {
	late := func(o OpenInvoice) OpenInvoice {
		o.Number, o.DueOn, o.Owed = "INV-2026-0358", "2026-11-14", 150000
		return o
	}
	tests := []struct {
		name string
		open []OpenInvoice
		want []string
	}{
		{"several, more to come", []OpenInvoice{late(OpenInvoice{
			Fees: 2, FeesTotal: 5000, FeeOn: "2026-12-01", NextOn: "2026-12-31", Next: 2500, Every: 30, Most: 3,
		})}, []string{"INV-2026-0358 was due November 14, 2026. Late", "fees of $50.00 were added, the last on December 1,",
			"2026; another is added every 30 days while it stays", "unpaid, 3 at most."}},
		{"none to come", []OpenInvoice{late(OpenInvoice{Fees: 1, FeesTotal: 2500, FeeOn: "2026-11-28"})},
			[]string{"INV-2026-0358 was due November 14, 2026. A late", "fee of $25.00 was added on November 28, 2026.", "Paying"}},
		{"daily", []OpenInvoice{late(OpenInvoice{
			Fees: 1, FeesTotal: 2500, FeeOn: "2026-12-05", NextOn: "2026-12-07", Next: 2500, Every: 1, Most: 5,
		})}, []string{"INV-2026-0358 was due November 14, 2026. A late", "fee of $25.00 was added on December 5, 2026;",
			"another is added every day while it stays unpaid, 5 at", "most."}},
		{"the first to come, beside one that takes none", []OpenInvoice{
			late(OpenInvoice{NextOn: "2026-11-28", Next: 2500, Every: 30, Most: 3}),
			{Number: "INV-2026-0402", DueOn: "2026-11-20", Owed: 145000},
		}, []string{"INV-2026-0358 was due November 14, 2026. A late", "fee of $25.00 is added on November 28, 2026 if it",
			"stays unpaid. INV-2026-0402 was due November 20,", "2026."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := copperline()
			st.Open = tt.open
			if got := saidOn(statementPages(t, st, stamped)); !follows(got, tt.want...) {
				t.Errorf("the note does not say %q in\n%q", tt.want, got)
			}
		})
	}

	// A fee's line says its rule as the terms do; one without a rule says
	// none under it.
	st := copperline()
	rules := []struct {
		rule *models.SentLateFee
		says string
	}{
		{&models.SentLateFee{Rate: 2000, After: 10, Every: 14, Most: 2}, "2% every 14 days"},
		{&models.SentLateFee{Smallest: 4000, After: 10, Every: 30, Most: 1}, "$40.00"},
	}
	for _, r := range rules {
		st.Lines[3].Rule = r.rule
		if got := saidOn(statementPages(t, st, stamped)); !follows(got, "Late fee on INV-2026-0358", r.says, "$25.00") {
			t.Errorf("the fee's line does not say %q in\n%q", r.says, got)
		}
	}
	st.Lines[3].Rule = nil
	if got := saidOn(statementPages(t, st, stamped)); !follows(got, "Nov 28", "Late fee on INV-2026-0358", "$25.00") {
		t.Errorf("a fee's line without a rule says %q", got)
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
		{"Dec 5", "Refund of PAY-2026-0412", "\u2212$200.00", "$5,444.80"},
		{"Invoices and fees", "$6,194.80", "Payments", "\u2212$750.00", "Balance due", "$5,444.80"},
	} {
		if !follows(got, want...) {
			t.Errorf("the statement does not say %q in\n%q", want, got)
		}
	}
}

// The money a lost dispute took is a refund on the day it went back, and
// the money coming back once the loss was reversed is under Payments, above
// zero, on the day it came back, lowering the balance as a payment does:
// the period's payments are what came in, less what went, and what came
// back again.
func TestStatementRefundsReversed(t *testing.T) {
	st := statement()
	st.Lines = append(st.Lines,
		StatementLine{Day: "2026-12-04", Number: "PAY-2026-0412", Amount: -95000, Payment: true,
			Method: models.MethodCheck, Reference: "3134"},
		StatementLine{Day: "2026-12-05", Number: "PAY-2026-0412", Amount: 20000, Refund: true},
		StatementLine{Day: "2026-12-06", Number: "PAY-2026-0412", Amount: -20000, Reversed: true},
	)
	got := saidOn(statementPages(t, st, stamped))
	for _, want := range [][]string{
		{"Dec 5", "Refund of PAY-2026-0412", "\u2212$200.00", "$5,444.80"},
		{"Dec 6", "Refund of PAY-2026-0412 reversed", "$200.00", "$5,244.80"},
		{"Invoices and fees", "$6,194.80", "Payments", "\u2212$950.00", "Balance due", "$5,244.80"},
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
		{"Dec 5", "Payment, thank you", "Bank transfer", "$6,400.00", "\u2212$205.20"},
		{"Invoices and fees", "$6,194.80", "Payments", "\u2212$6,400.00", "Account credit", "$205.20"},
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
	st := statement()
	st.Language = "de"
	german, _ := service(t).statementLayout(st, stamped)
	if got := german.short("2026-11-01") + ", " + german.short("2025-11-01"); got != "1. Nov., 1. Nov. 2025" {
		t.Errorf("in German the days are %q", got)
	}
	if sh.longDay("2026-12-18") != "December 18, 2026" || sh.longDay("soon") != "soon" {
		t.Errorf("longDay = %q", sh.longDay("2026-12-18"))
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
	s, err := newService(fontFiles, wordFiles, cutStamp(t, "overdue"))
	if err != nil {
		t.Fatal(err)
	}
	st := statement()
	st.Today = "2027-01-20"
	if _, err := s.Statement(st, stamped); err == nil || !strings.Contains(err.Error(), "draw statement HP-2027-01") {
		t.Errorf("Statement = %v", err)
	}
}

// A payment on a statement is said by what paid it, as its receipt names
// it, under "Payment, thank you": a card by its network and last four, a
// bank account by its bank, PayPal by its name, and a check as it came;
// with " · autopay" after it when autopay charged it, as drawn.
func TestStatementPaymentsByWhatPaidThem(t *testing.T) {
	tests := []struct {
		name string
		line StatementLine
		want string
	}{
		{"a card", StatementLine{Method: models.MethodCard, CardBrand: "visa", Last4: "4242"}, "Visa ••4242"},
		{"a card autopay charged", StatementLine{Method: models.MethodCard, CardBrand: "visa", Last4: "4242", Autopay: true},
			"Visa ••4242 · autopay"},
		{"a bank account autopay charged", StatementLine{
			Method: models.MethodBankAccount, BankName: "Ledyard Bank", Last4: "3307", Autopay: true,
		}, "Ledyard Bank ••3307 · autopay"},
		{"PayPal", StatementLine{Method: models.MethodPayPal}, "PayPal"},
		{"a check", StatementLine{Method: models.MethodCheck, Reference: "10482"}, "Check 10482"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := statement()
			l := tt.line
			l.Day, l.Number, l.Amount, l.Payment = "2026-12-05", "PAY-2026-0415", -95000, true
			st.Lines = append(st.Lines, l)
			got := saidOn(statementPages(t, st, stamped))
			if want := []string{"Dec 5", "Payment, thank you", tt.want, "$950.00"}; !follows(got, want...) {
				t.Errorf("the statement does not say %q in\n%q", want, got)
			}
		})
	}
}

// While autopay pays a subscription of the customer's, the statement says
// so in a note of its own after the one on paying, naming the method as a
// receipt names it, as drawn; and while invoices are open and autopay is to
// charge none of them, that those are not, so they are paid as the note on
// paying says: online, by check, or either. With nothing open, or an
// invoice autopay is to charge among those open, it says only what autopay
// pays.
func TestStatementAutopay(t *testing.T) {
	card := models.PaymentMethod{Kind: models.MethodCard, CardBrand: "visa", Last4: "4242"}
	online := &models.SentPaying{Site: "billing.larkspur.example", Methods: []string{models.MethodBankAccount}}
	const pays = "Your subscription is paid by autopay with Visa ••4242."
	tests := []struct {
		name string
		edit func(*Statement)
		want string
	}{
		{"open invoices, payable by check", nil, pays + " The open invoices above are not, so they are paid by check."},
		{"open invoices, payable online or by check", func(st *Statement) { st.Paying = online },
			pays + " The open invoices above are not, so they are paid online or by check."},
		{"open invoices, payable online", func(st *Statement) { st.Paying, st.Business.Address = online, "" },
			pays + " The open invoices above are not, so they are paid online."},
		{"open invoices, with no way to pay said", func(st *Statement) { st.Business.Address = "" },
			pays + " The open invoices above are not."},
		{"nothing open", func(st *Statement) { st.Open = nil }, pays},
		{"an invoice autopay is to charge", func(st *Statement) { st.Open[1].Autopay = true }, pays},
		{"two subscriptions, from a bank account", func(st *Statement) {
			st.Open = nil
			st.Autopay = &StatementAutopay{Method: models.PaymentMethod{
				Kind: models.MethodBankAccount, BankName: "Ledyard Bank", Last4: "3307",
			}, Subscriptions: 2}
		}, "Your subscriptions are paid by autopay with Ledyard Bank ••3307."},
		{"PayPal", func(st *Statement) {
			st.Open = nil
			st.Autopay.Method = models.PaymentMethod{Kind: models.MethodPayPal, PayerEmail: "ap@harborpine.example"}
		}, "Your subscription is paid by autopay with PayPal."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := statement()
			st.Autopay = &StatementAutopay{Method: card, Subscriptions: 1}
			if tt.edit != nil {
				tt.edit(&st)
			}
			got := strings.Join(saidOn(statementPages(t, st, stamped)), " ")
			if !strings.Contains(got, "Autopay "+tt.want+" Questions") {
				t.Errorf("the statement's note is not %q in %q", tt.want, got)
			}
		})
	}
	// Autopay paying nothing, the statement has no note on it.
	for _, a := range []*StatementAutopay{nil, {Method: card}} {
		st := statement()
		st.Autopay = a
		if got := saidOn(statementPages(t, st, stamped)); slices.Contains(got, "Autopay") {
			t.Errorf("a statement autopay pays nothing of says %q", got)
		}
	}
}
