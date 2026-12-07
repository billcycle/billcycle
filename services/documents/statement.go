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
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/billcycle/billcycle/models"
)

// A statement is a customer's account over a period, as the drawing's
// doc-statement prints it, in the parts every document is laid out in (doc):
// from what they owed when the period began, everything that raised what
// they owe, by day, with the balance after each, to what they owe today;
// what they owe by how late it is; and which invoices are late, with their
// late fees and when the next comes. Invoices and late fees raise it, and
// payments and credit notes lower it.

// Statement is a customer's account as its PDF prints it: who it is from and
// for, as they are today, in the customer's language and currency; the day
// it is drawn (Today, where the business is) and the first day of its period
// (From); what was owed when the period began (Opening); what changed it in
// the period (Lines), the oldest first; and the invoices still open (Open).
type Statement struct {
	Business models.SentBusiness
	Customer models.SentCustomer
	// Paying is how the customer can pay online today, nil while they
	// cannot: the statement's note on paying says so.
	Paying   *models.SentPaying
	Language string
	Currency string
	Today    string
	From     string
	Opening  int64
	Lines    []StatementLine
	Open     []OpenInvoice
	// Autopay is what autopay pays of the account today, nil while it pays
	// none of it: the statement's note on autopay says so.
	Autopay *StatementAutopay
}

// StatementAutopay is what autopay pays of a customer's account, as the
// statement's note on it says: the saved card, bank account or PayPal
// account it charges (Method), and how many of the customer's subscriptions
// it pays.
type StatementAutopay struct {
	Method        models.PaymentMethod
	Subscriptions int
}

// StatementLine is an invoice that raised what the customer owes: the day it
// was issued, its number, what it was for, and what it came to; or, when
// Payment, a payment that lowered it: the day it came in, its number, how it
// came (Method, one of the models' methods, and Reference, what staff wrote
// with it, or for a card or a bank account its network or bank and its last
// four digits, as a receipt names it), whether autopay charged it, and what
// it paid, below zero; or, when Refund, money given back
// from a payment, which raised it again: the day it went back, the number
// of the payment it came from, and how much. A refund is a payment taken
// back, so it is in the Payments column, below zero there. When Fee, it is a
// late fee, which raised it: the day it was added, the number of the invoice
// it is on, what it added, and the rule it came by (Rule), which is said
// under it. When CreditNote, it is a credit note, which lowered it: the day
// it was issued, its number, why it was given (Title), and what it credited,
// below zero, in the Payments column, as a payment is. When Voided, it is a
// credit note voided, which raised it again by what voiding took back of
// its credit: the day it was voided, its number, and how much. That is
// credit taken back, so it is in the Payments column, below zero there, as
// a refund is. When Reversed, it is the money a refund of a lost dispute
// gave back that came back, once the card holder's bank decided for the
// business after all, which lowered it again: the day it came back, the
// number of the payment, and how much, below zero, in the Payments column,
// as a payment is. The refund keeps its own line, on the day it went back.
type StatementLine struct {
	Day        string
	Number     string
	Title      string
	Amount     int64
	Payment    bool
	Method     string
	Reference  string
	CardBrand  string
	BankName   string
	Last4      string
	Autopay    bool
	Refund     bool
	Fee        bool
	Rule       *models.SentLateFee
	CreditNote bool
	Voided     bool
	Reversed   bool
}

// OpenInvoice is an invoice not paid yet: its number, the day it is due, and
// what is owed on it. Fees are how many late fees stand on it, FeesTotal
// what they added and FeeOn the day the last was added. NextOn is the day
// the next fee is added if it stays unpaid, "" while none is to come, and
// Next what it adds; Every is how many days come between fees, and Most how
// many it takes at most, by its rule. Autopay says autopay is to charge it,
// waiting for its day or trying it again.
type OpenInvoice struct {
	Number    string
	DueOn     string
	Owed      int64
	Fees      int
	FeesTotal int64
	FeeOn     string
	NextOn    string
	Next      int64
	Every     int
	Most      int
	Autopay   bool
}

// Closing is what the customer owes on the day the statement is drawn: what
// was owed when its period began, and everything that changed it since. Below
// zero, it is the account credit payments and credit notes leave them.
func (st Statement) Closing() int64 {
	owed := st.Opening
	for _, l := range st.Lines {
		owed += l.Amount
	}
	return owed
}

// Late are the open invoices past their due day, the one late longest first.
func (st Statement) Late() []OpenInvoice {
	var out []OpenInvoice
	for _, o := range st.Open {
		if o.DueOn < st.Today {
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(a, b OpenInvoice) int { return strings.Compare(a.DueOn, b.DueOn) })
	return out
}

// Overdue is what is owed on the invoices past their due day.
func (st Statement) Overdue() int64 {
	var owed int64
	for _, o := range st.Late() {
		owed += o.Owed
	}
	return owed
}

// Statement draws st as a PDF, in the customer's language (English when
// there is no catalog for it), on the paper opt names (Letter when it names
// none known), stamped overdue when an invoice is late and Settings stamps
// documents. It is numbered by the customer's initials and the month it is
// drawn in ("HP-2026-12"), and its file is named for that.
func (s *Service) Statement(st Statement, opt Options) (*File, error) {
	sh, pp := s.statementLayout(st, opt)
	pages := sh.paginate(pp)
	data, err := render(pages, pp, info{title: sh.w.t("statement.word") + " " + sh.num, author: st.Business.Name})
	if err != nil {
		return nil, fmt.Errorf("draw statement %s: %w", sh.num, err)
	}
	return &File{Name: "Statement-" + sh.num + ".pdf", Data: data, Pages: len(pages)}, nil
}

// statementLayout is the sheet st is laid out as, and the paper it goes on.
func (s *Service) statementLayout(st Statement, opt Options) (*statementSheet, paper) {
	lang := st.Language
	w, ok := s.words[lang]
	if !ok {
		lang, w = fallback, s.words[fallback]
	}
	pp, ok := papers[opt.Paper]
	if !ok {
		pp = papers[PaperLetter]
	}
	return &statementSheet{
		doc: doc{
			tf: s.faces.in(lang), w: w, lang: lang, business: st.Business, online: st.Paying, currency: st.Currency, opt: opt,
			stamps: s.stamps, width: pp.w - 2*marginX,
		},
		st: st, num: statementNumber(st.Customer.Name, st.Today),
	}, pp
}

// statementNumber is a statement's number: the customer's initials, the
// first letter of each of the first two words of their name that start with
// one (or a figure), and the month it is drawn in. A name of one word gives
// its first two letters; a name with none gives X.
func statementNumber(customer, today string) string {
	var initials []rune
	for _, word := range strings.Fields(customer) {
		r := []rune(word)
		if unicode.IsLetter(r[0]) || unicode.IsDigit(r[0]) {
			initials = append(initials, unicode.ToUpper(r[0]))
		}
	}
	if len(initials) == 1 {
		for _, word := range strings.Fields(customer) {
			if r := []rune(word); unicode.ToUpper(r[0]) == initials[0] && len(r) > 1 {
				initials = append(initials, unicode.ToUpper(r[1]))
				break
			}
		}
	}
	if len(initials) == 0 {
		initials = []rune{'X'}
	}
	return string(initials[:min(len(initials), 2)]) + "-" + today[:min(len(today), 7)]
}

// statementSheet lays one statement out, and st.Lines and st.Open are its.
type statementSheet struct {
	doc
	st  Statement
	num string
}

// paginate lays the statement onto pages of the paper, each ending with its
// foot, which names it.
func (s *statementSheet) paginate(pp paper) []page {
	before, lines, after := s.blocks()
	return s.onto(pp, before, lines, after, s.w.t("statement.word")+" "+s.num)
}

// blocks are the statement from the top: who it is from, with its facts; who
// it is for, and how many invoices are open; then its lines; then the
// totals, what is owed by how late it is, and the notes.
func (s *statementSheet) blocks() (before []block, lines lineTable, after []block) {
	before = []block{s.top(s.w.t("statement.word"), s.facts()), s.parties()}
	after = []block{s.totals(), s.ages(), s.notes()}
	return before, s.lines(), after
}

// owing is what the statement's facts and totals end in, by its name: the
// balance due; or, for a customer whose payments came to more than they were
// billed, the account credit that leaves them, said as what it is rather than
// as less than nothing due.
func (s *statementSheet) owing() (string, string) {
	owed := s.st.Closing()
	if owed < 0 {
		return s.w.t("statement.credit"), s.amount(-owed)
	}
	return s.w.t("statement.balanceDue"), s.amount(owed)
}

// facts are the statement's facts under its word: the day it was drawn, its
// period, and what is owed.
func (s *statementSheet) facts() [][2]string {
	label, amount := s.owing()
	return [][2]string{
		{s.w.t("statement.date"), s.day(s.st.Today)},
		{s.w.t("statement.period"), s.w.t("statement.between", "from", s.short(s.st.From), "to", s.short(s.st.Today))},
		{label, amount},
	}
}

// parties are who the statement is for, as the drawing names them (their
// name, their contact, their town, their email), and how many of their
// invoices are open and what of it is overdue, with the overdue stamp at the
// right when anything is.
func (s *statementSheet) parties() block {
	body, bold := s.text(400, sizeText, inkText), s.text(700, sizeText, inkText)
	c := s.st.Customer
	who := column{line(c.Name, bold)}
	for _, l := range nonEmpty(c.Contact, strings.Join(nonEmpty(c.City, c.Region), ", "), c.Email) {
		who = append(who, line(l, body))
	}
	count := s.w.t("statement.invoicesMany", "n", strconv.Itoa(len(s.st.Open)))
	switch len(s.st.Open) {
	case 0:
		count = s.w.t("statement.invoicesNone")
	case 1:
		count = s.w.t("statement.invoicesOne")
	}
	late := s.st.Late()
	overdue := s.w.t("statement.nothingOverdue")
	if len(late) > 0 {
		overdue = s.w.t("statement.overdueAmount", "amount", s.amount(s.st.Overdue()))
	}
	boxes := []box{
		s.labelled(s.w.t("statement.for"), who),
		s.labelled(s.w.t("statement.open"), column{line(count, bold), line(overdue, body)}),
	}
	if st, ok := s.stamp(models.InvoiceOverdue); ok && len(late) > 0 {
		boxes = append(boxes, stampBox(st))
	}
	return s.partyRow(boxes)
}

// lines is the statement's table: from the opening balance, each invoice by
// the day it was issued, with what it was for under it, what it charged, and
// the balance after it. A late fee is a line of its own, on the day it was
// added, with the rule it came by under it. A payment, which lowers the
// balance, is said in Payments, with what paid it under it (paidWith).
func (s *statementSheet) lines() lineTable {
	body, sub := s.text(400, sizeText, inkText), s.text(400, sizeNote, inkMuted)
	amounts := s.figures(400, sizeText, inkText)
	money := func(minor int64) column { return column{line(s.amount(minor), amounts)} }
	blank := column{line("", amounts)}
	cols := []col{
		{s.w.t("statement.day"), oneLine}, {s.w.t("statement.description"), wraps},
		{s.w.t("statement.charges"), figure}, {s.w.t("statement.payments"), figure}, {s.w.t("statement.balance"), figure},
	}
	balance := s.st.Opening
	rows := [][]column{{{line(s.short(s.st.From), body)}, {line(s.w.t("statement.opening"), body)}, blank, blank, money(balance)}}
	for _, l := range s.st.Lines {
		balance += l.Amount
		what := column{line(s.w.t("statement.invoice", "number", l.Number), body)}
		title := l.Title
		switch {
		case l.Payment:
			what, title = column{line(s.w.t("statement.payment"), body)}, s.paidWith(l)
		case l.Refund:
			what = column{line(s.w.t("statement.refund", "number", l.Number), body)}
		case l.Fee:
			what = column{line(s.w.t("statement.lateFee", "number", l.Number), body)}
			if l.Rule != nil {
				title = s.w.lateFeeRule(*l.Rule, s.currency)
			}
		case l.CreditNote:
			what = column{line(s.w.t("statement.creditNote", "number", l.Number), body)}
		case l.Voided:
			what = column{line(s.w.t("statement.creditNoteVoided", "number", l.Number), body)}
		case l.Reversed:
			what = column{line(s.w.t("statement.refundReversed", "number", l.Number), body)}
		}
		if title != "" {
			what = append(what, line(title, sub))
		}
		charge, payment := money(l.Amount), blank
		if l.Amount < 0 || l.Refund || l.Voided {
			charge, payment = blank, money(-l.Amount)
		}
		rows = append(rows, []column{{line(s.short(l.Day), body)}, what, charge, payment, money(balance)})
	}
	return s.table(cols, rows)
}

// paidWith is what paid a payment on the statement, as its receipt names it
// (words.paidWith): "Visa ••4242", "Ledyard Bank ••3307", "PayPal" or "Check
// 10482", with " · autopay" after it when autopay charged it, as drawn.
func (s *statementSheet) paidWith(l StatementLine) string {
	how := s.w.paidWith(models.Payment{
		Method: l.Method, Reference: l.Reference, CardBrand: l.CardBrand, BankName: l.BankName, Last4: l.Last4,
	})
	if l.Autopay {
		return s.w.t("statement.autopaid", "how", how)
	}
	return how
}

// totals are the statement's sums: the opening balance, what the period
// charged, what was paid in it, and what is owed, or the credit left
// (owing).
func (s *statementSheet) totals() block {
	var charges, paid int64
	for _, l := range s.st.Lines {
		if l.Amount < 0 || l.Refund || l.Voided {
			paid -= l.Amount
		} else {
			charges += l.Amount
		}
	}
	label, amount := s.owing()
	return s.sums([]totalRow{
		s.mutedRow(s.w.t("statement.openingOn", "date", s.short(s.st.From)), s.amount(s.st.Opening)),
		s.mutedRow(s.w.t("statement.invoicesAndFees"), s.amount(charges)),
		s.mutedRow(s.w.t("statement.paymentsTotal"), s.amount(-paid)),
		s.dueRow(label, amount),
	})
}

// ages are what the open invoices owe by how late each is (.bc-docs-aging),
// 24 pixels under the totals: five boxes in a row, as wide as one another, a
// pixel apart inside a frame with corners of 6 pixels, each its age over
// what is owed at it in 13 pixel type, 2 pixels apart, padded 8 pixels above
// and below and 12 at the sides. Five fit on either paper's sheet, which the
// drawing wraps only on a page narrower than either.
func (s *statementSheet) ages() block {
	var owed [5]int64
	for _, o := range s.st.Open {
		owed[lateness(o.DueOn, s.st.Today)] += o.Owed
	}
	ages := []string{
		s.w.t("statement.notYetDue"), s.w.t("statement.late30"), s.w.t("statement.late60"),
		s.w.t("statement.late90"), s.w.t("statement.lateOver"),
	}
	const padY, padX, gap, between, radius = 8.0, 12.0, 1.0, 2.0, 6.0
	label, value := s.text(400, sizeNote, inkMuted), s.figures(700, sizeNote, inkText)
	lineH := sizeNote * leading
	n := float64(len(ages))
	width := (s.width - 2 - gap*(n-1)) / n
	h := 1 + padY + lineH + between + lineH + padY + 1
	out := block{margin: 24, height: h}
	out.frames = append(out.frames, frameMark{w: s.width, h: h, radius: radius, ink: inkBorder})
	for i, age := range ages {
		x := 1 + float64(i)*(width+gap)
		if i > 0 {
			out.rule(x-gap, 1, gap, h-2, inkBorder)
		}
		line(age, label).draw(&out.page, x+padX, 1+padY, width-2*padX, false)
		line(s.amount(owed[i]), value).draw(&out.page, x+padX, 1+padY+lineH+between, width-2*padX, false)
	}
	return out
}

// lateness is which of the ages an invoice due on due is at on today: not
// yet due, then 1 to 30, 31 to 60, 61 to 90 and over 90 days late.
func lateness(due, today string) int {
	d, err := time.Parse(time.DateOnly, due)
	t, err2 := time.Parse(time.DateOnly, today)
	if err != nil || err2 != nil || !d.Before(t) {
		return 0
	}
	switch days := int(t.Sub(d).Hours() / 24); {
	case days <= 30:
		return 1
	case days <= 60:
		return 2
	case days <= 90:
		return 3
	}
	return 4
}

// notes are the statement's notes: which invoices are late, and since when,
// while any are, with their late fees; how to pay online and by check; what
// autopay pays, while it pays any of it; and whom to ask.
func (s *statementSheet) notes() block {
	var notes []note
	if late := s.st.Late(); len(late) > 0 {
		notes = append(notes, note{s.w.t("statement.overdue"), s.lateSaid(late)})
	}
	if n, ok := s.paying(); ok {
		notes = append(notes, n)
	}
	if n, ok := s.autopay(); ok {
		notes = append(notes, n)
	}
	if n, ok := s.questions(); ok {
		notes = append(notes, n)
	}
	return s.doc.notes(notes)
}

// autopay is the note on autopay, while it pays a subscription of the
// customer's, as the drawing's statement has it: the subscription is paid
// by autopay with the method it charges, named as a receipt names it; and,
// while invoices are open and autopay is to charge none of them, that those
// are not, so they are paid as the note on paying says: online, by check,
// or either.
func (s *statementSheet) autopay() (note, bool) {
	a := s.st.Autopay
	if a == nil || a.Subscriptions == 0 {
		return note{}, false
	}
	m := a.Method
	method := s.w.paidWith(models.Payment{Method: m.Kind, CardBrand: m.CardBrand, BankName: m.BankName, Last4: m.Last4})
	pays := "statement.autopayOne"
	if a.Subscriptions > 1 {
		pays = "statement.autopayMany"
	}
	said := []string{s.w.t(pays, "method", method)}
	charged := slices.ContainsFunc(s.st.Open, func(o OpenInvoice) bool { return o.Autopay })
	if len(s.st.Open) > 0 && !charged {
		online, check := s.online != nil && len(s.online.Methods) > 0, s.business.Address != ""
		not := "statement.notAutopaid.none"
		switch {
		case online && check:
			not = "statement.notAutopaid.either"
		case online:
			not = "statement.notAutopaid.online"
		case check:
			not = "statement.notAutopaid.check"
		}
		said = append(said, s.w.t(not))
	}
	return note{s.w.t("statement.autopayNote"), strings.Join(said, " ")}, true
}

// lateSaid is what the note on the late invoices says: which are late, and
// since when, each a clause of one sentence, "INV-2026-0406 was due December
// 18, 2026; INV-2026-0435 was due January 2, 2027."; or, when any has late
// fees to tell, each its own sentences, as drawn: "INV-2026-0358 was due
// November 14, 2026. A late fee of $25.00 was added on November 28, 2026;
// another is added every 30 days while it stays unpaid, 3 at most."
func (s *statementSheet) lateSaid(late []OpenInvoice) string {
	said := make([]string, len(late))
	sep := "; "
	for i, o := range late {
		said[i] = s.w.t("statement.wasDue", "number", o.Number, "date", longDay(o.DueOn))
		if fees := s.feesSaid(o); fees != "" {
			said[i], sep = said[i]+". "+fees, ". "
		}
	}
	return strings.Join(said, sep) + "."
}

// feesSaid is what the note says of the late fees of o, a late invoice: the
// fee standing and the day it was added, or what several came to and the
// day of the last, then how often another is added while one is to come; or,
// with none standing, the first to come and its day. It is "" for one that
// has none and takes none.
func (s *statementSheet) feesSaid(o OpenInvoice) string {
	var out string
	switch {
	case o.Fees == 1:
		out = s.w.t("statement.feeAdded", "amount", s.amount(o.FeesTotal), "date", longDay(o.FeeOn))
	case o.Fees > 1:
		out = s.w.t("statement.feesAdded", "amount", s.amount(o.FeesTotal), "date", longDay(o.FeeOn))
	case o.NextOn != "":
		return s.w.t("statement.firstFee", "amount", s.amount(o.Next), "date", longDay(o.NextOn))
	default:
		return ""
	}
	if o.NextOn == "" {
		return out
	}
	key := "statement.anotherEvery"
	if o.Every == 1 {
		key = "statement.anotherDaily"
	}
	return out + "; " + s.w.t(key, "n", strconv.Itoa(o.Every), "most", strconv.Itoa(o.Most))
}

// short is a day as the statement writes the days of its period, as the
// business writes dates but without the year when it is this one ("Nov 1 to
// Dec 6", as drawn); a day of another year, or a date written in figures,
// keeps its year.
func (s *statementSheet) short(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil || day[:4] != s.st.Today[:4] {
		return s.day(day)
	}
	switch s.business.DateFormat {
	case "numeric", "iso":
		return s.day(day)
	case "day_month_year":
		return d.Format("2 Jan")
	}
	return d.Format("Jan 2")
}

// longDay is a day written out in full, as the statement's note on a late
// invoice says it: "December 18, 2026". The languages to come will bring
// their own.
func longDay(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return d.Format("January 2, 2006")
}
