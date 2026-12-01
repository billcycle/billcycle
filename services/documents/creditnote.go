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
	"strings"
	"time"

	"github.com/billcycle/billcycle/models"
)

// A credit note is money given back to a customer against what they were
// billed, as the drawing's doc-credit-note prints it, in the parts every
// document is laid out in (doc): who it is from, with the credit note's
// number and the day it was issued; who it is to and why it was given, with
// the stamp of where it stands; one line, the reason, with where its credit
// went under it; the totals, the tax the customer's rates add to a taxable
// one, each on a line of its own, what it credits, what invoices took of it,
// each by its number, what went back to the customer, each by where it went,
// what voiding took back, and the credit left; and what becomes of the
// credit, with whom to ask.
//
// It is drawn from the record as it stands when it is asked for, so a credit
// note whose credit was applied since it was emailed says where it went.

// CreditNote is a credit note as its PDF prints it: who it is from and to, as
// they are today, in the customer's language; the credit note, in its
// currency, with the tax on it when it is taxable; the invoices its credit
// went to, and what of it went back to the customer, each the first first;
// and the day the customer's next invoice is to be made, which what is left
// comes off, "" when none is coming.
type CreditNote struct {
	Business models.SentBusiness
	Customer models.SentCustomer
	Language string
	Note     models.CreditNote
	Taxes    []models.CreditNoteTax
	Applied  []CreditApplied
	Refunds  []CreditRefunded
	NextOn   string
}

// CreditApplied is a share of a credit note's credit an invoice took: the
// invoice's number, the day the credit was applied, and how much.
type CreditApplied struct {
	Number string
	On     string
	Amount int64
}

// CreditRefunded is a share of a credit note's credit that went back to the
// customer: the day it went back, how much, and the payment it went back
// through, which says where: to the card or bank account paid online, or by
// hand, outside BillCycle, for one recorded by hand.
type CreditRefunded struct {
	On      string
	Amount  int64
	Payment models.Payment
}

// CreditNote draws n as a PDF, in the customer's language (English when there
// is no catalog for it), on the paper opt names (Letter when it names none
// known), stamped with where it stands when Settings stamps documents, and
// under the file name Settings gives documents, with the credit note's number
// as the number.
func (s *Service) CreditNote(n CreditNote, opt Options) (*File, error) {
	sh, pp := s.creditNoteLayout(n, opt)
	pages := sh.paginate(pp)
	created := n.Note.IssuedAt
	data, err := render(pages, pp, info{
		title: sh.w.t("creditNote.word") + " " + n.Note.Number, author: n.Business.Name, created: &created,
	})
	if err != nil {
		return nil, fmt.Errorf("draw credit note %s: %w", n.Note.Number, err)
	}
	return &File{Name: FileName(opt.Name, n.Note.Number, n.Customer.Name), Data: data, Pages: len(pages)}, nil
}

// creditNoteLayout is the sheet n is laid out as, and the paper it goes on.
func (s *Service) creditNoteLayout(n CreditNote, opt Options) (*creditNoteSheet, paper) {
	lang := n.Language
	w, ok := s.words[lang]
	if !ok {
		lang, w = fallback, s.words[fallback]
	}
	pp, ok := papers[opt.Paper]
	if !ok {
		pp = papers[PaperLetter]
	}
	taxes := make([]models.InvoiceTax, len(n.Taxes))
	for i, x := range n.Taxes {
		taxes[i] = x.Invoiced()
	}
	return &creditNoteSheet{
		doc: doc{
			tf: s.faces, w: w, lang: lang, business: n.Business, currency: n.Note.Currency, opt: opt, stamps: s.stamps,
			width: pp.w - 2*marginX, taxes: taxes,
		},
		n: n,
	}, pp
}

// creditNoteSheet lays one credit note out.
type creditNoteSheet struct {
	doc
	n CreditNote
}

// paginate lays the credit note onto pages of the paper, each ending with its
// foot, which names it.
func (s *creditNoteSheet) paginate(pp paper) []page {
	before := []block{s.top(s.w.t("creditNote.word"), s.facts()), s.parties()}
	after := []block{s.totals(), s.notes()}
	return s.onto(pp, before, s.lines(), after, s.w.t("creditNote.word")+" "+s.n.Note.Number)
}

// facts are the credit note's facts under its word: its number and the day
// it was issued.
func (s *creditNoteSheet) facts() [][2]string {
	return [][2]string{
		{s.w.t("creditNote.number"), s.n.Note.Number},
		{s.w.t("creditNote.date"), s.day(s.n.Note.IssuedOn)},
	}
}

// parties are who the credit is to, as the drawing names them (their name,
// their contact, their town, their email), and why it was given, with the
// stamp of where the credit note stands at the right when Settings stamps
// documents.
func (s *creditNoteSheet) parties() block {
	body := s.text(400, sizeText, inkText)
	c := s.n.Customer
	to := column{line(c.Name, s.text(700, sizeText, inkText))}
	for _, l := range nonEmpty(c.Contact, strings.Join(nonEmpty(c.City, c.Region), ", "), c.Email) {
		to = append(to, line(l, body))
	}
	why := line(s.n.Note.Reason, body)
	why.white = preLine
	boxes := []box{s.labelled(s.w.t("creditNote.to"), to), s.labelled(s.w.t("creditNote.reason"), column{why})}
	if st, ok := s.stamp(s.n.Note.Status); ok {
		boxes = append(boxes, stampBox(st))
	}
	return s.partyRow(boxes)
}

// lines is the credit note's table: one line, the reason, with where its
// credit went under it, and what it credits before tax.
func (s *creditNoteSheet) lines() lineTable {
	body, sub := s.text(400, sizeText, inkText), s.text(400, sizeNote, inkMuted)
	what := line(s.n.Note.Reason, body)
	what.white = preLine
	cols := []col{{s.w.t("creditNote.description"), wraps}, {s.w.t("creditNote.amount"), figure}}
	row := []column{
		{what, line(s.where(), sub)},
		{line(s.amount(s.n.Note.Amount), s.figures(400, sizeText, inkText))},
	}
	return s.table(cols, [][]column{row})
}

// where is where the credit went, as the line says under the reason: voided,
// for a void one; kept on the customer's account while any is left; and
// otherwise applied to the invoices that took it, refunded, to where it went
// back when that is one card or bank account, or both.
func (s *creditNoteSheet) where() string {
	n := s.n.Note
	switch {
	case n.Status == models.CreditNoteVoid:
		return s.w.t("creditNote.voided")
	case n.Unused > 0 || len(s.n.Applied) == 0 && len(s.n.Refunds) == 0:
		return s.w.t("creditNote.kept")
	case len(s.n.Refunds) == 0:
		return s.w.t("creditNote.appliedTo", "numbers", s.numbers())
	}
	to := s.refundedTo()
	switch {
	case len(s.n.Applied) == 0 && to != "":
		return s.w.t("creditNote.refundedTo", "method", to)
	case len(s.n.Applied) == 0:
		return s.w.t("creditNote.refunded")
	case to != "":
		return s.w.t("creditNote.appliedRefundedTo", "numbers", s.numbers(), "method", to)
	}
	return s.w.t("creditNote.appliedRefunded", "numbers", s.numbers())
}

// refundedTo is where all of the credit note's refunds went, the card or
// bank account the payment they went back through was paid with online
// ("Mastercard ••8812"); "" when one went back by hand, which the customer
// got outside BillCycle, or they went to more than one.
func (s *creditNoteSheet) refundedTo() string {
	var to string
	for i, r := range s.n.Refunds {
		if r.Payment.Provider == "" {
			return ""
		}
		with := s.w.paidWith(r.Payment)
		if i > 0 && with != to {
			return ""
		}
		to = with
	}
	return to
}

// numbers are the invoices the credit went to, by their numbers, each once,
// in the order they took it: "INV-2026-0068", "INV-2026-0068 and
// INV-2026-0071".
func (s *creditNoteSheet) numbers() string {
	var out []string
	for _, a := range s.n.Applied {
		if !slices.Contains(out, a.Number) {
			out = append(out, a.Number)
		}
	}
	return s.and(out)
}

// totals are the credit note's sums: the tax the customer's rates add, on a
// taxable one, each rate on a line of its own; what it credits in all; each
// share of it an invoice took, below zero, or that none has yet; each share
// that went back to the customer, and what voiding took back, below zero
// too; and the credit left.
func (s *creditNoteSheet) totals() block {
	n := s.n.Note
	rows := make([]totalRow, 0, len(s.n.Taxes)+len(s.n.Applied)+len(s.n.Refunds)+4)
	for _, x := range s.taxes {
		rows = append(rows, s.mutedRow(s.w.tax(x), s.amount(x.Amount)))
	}
	rows = append(rows, s.mutedRow(s.w.t("creditNote.credit"), s.amount(n.Total)))
	if len(s.n.Applied) == 0 && len(s.n.Refunds) == 0 && n.TakenBack == 0 {
		rows = append(rows, s.mutedRow(s.w.t("creditNote.used"), s.amount(0)))
	}
	for _, a := range s.n.Applied {
		rows = append(rows, s.mutedRow(s.w.t("creditNote.appliedOn", "number", a.Number, "date", s.short(a.On)),
			s.amount(-a.Amount)))
	}
	// Where a refund went makes a long label, which wraps before its day
	// rather than inside it.
	for _, r := range s.n.Refunds {
		on := strings.ReplaceAll(s.short(r.On), " ", "\u00a0")
		label := s.w.t("creditNote.refundedOn", "date", on)
		if r.Payment.Provider != "" {
			label = s.w.t("creditNote.refundedToOn", "method", s.w.paidWith(r.Payment), "date", on)
		}
		rows = append(rows, s.mutedRow(label, s.amount(-r.Amount)))
	}
	if n.TakenBack > 0 {
		rows = append(rows, s.mutedRow(s.w.t("creditNote.voidedOn", "date", s.short(n.VoidedOn)),
			s.amount(-n.TakenBack)))
	}
	return s.sums(append(rows, s.dueRow(s.w.t("creditNote.left"), s.amount(n.Unused))))
}

// short is a day as the totals write when credit was applied, as the
// business writes dates but without the year when it is the year the credit
// note was issued ("Mar 1", as drawn); a day of another year, or a date
// written in figures, keeps its year.
func (s *creditNoteSheet) short(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil || day[:4] != s.n.Note.IssuedOn[:4] {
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

// notes are the credit note's notes: what becomes of the credit, kept for
// the customer's next invoice, with its day when one is coming, or applied to
// the invoices that took it, each with its day; where what went back to the
// customer went, and when; that it was voided, and what that took back; and
// whom to ask.
func (s *creditNoteSheet) notes() block {
	n := s.n.Note
	var using string
	switch {
	case n.Unused == n.Total && s.n.NextOn != "":
		using = s.w.t("creditNote.keptOn", "date", longDay(s.n.NextOn))
	case n.Unused == n.Total:
		using = s.w.t("creditNote.keptNext")
	case n.Unused > 0 && s.n.NextOn != "":
		using = s.w.t("creditNote.leftOn", "amount", s.amount(n.Unused), "date", longDay(s.n.NextOn))
	case n.Unused > 0:
		using = s.w.t("creditNote.leftNext", "amount", s.amount(n.Unused))
	case len(s.n.Applied) > 0:
		parts := make([]string, len(s.n.Applied))
		for i, a := range s.n.Applied {
			parts[i] = s.w.t("creditNote.appliedPart", "number", a.Number, "date", longDay(a.On))
		}
		using = s.w.t("creditNote.applied", "parts", s.and(parts))
	}
	var notes []note
	if using != "" {
		notes = append(notes, note{s.w.t("creditNote.using"), using})
	}
	if len(s.n.Refunds) > 0 {
		notes = append(notes, note{s.w.t("creditNote.refund"), s.refundNote()})
	}
	if n.Status == models.CreditNoteVoid {
		notes = append(notes, note{s.w.t("creditNote.void"), s.w.t("creditNote.voidedNote",
			"date", longDay(n.VoidedOn), "amount", s.amount(n.TakenBack))})
	}
	if q, ok := s.questions(); ok {
		notes = append(notes, q)
	}
	return s.doc.notes(notes)
}

// refundNote is where each share of the credit that went back to the
// customer went, and on which day: to a card, with how long a card takes to
// show it, as drawn; to a bank account; or, for one paid by hand, when.
func (s *creditNoteSheet) refundNote() string {
	parts := make([]string, len(s.n.Refunds))
	for i, r := range s.n.Refunds {
		on := longDay(r.On)
		switch {
		case r.Payment.Provider == "":
			parts[i] = s.w.t("creditNote.refundedHand", "date", on)
		case r.Payment.Method == models.MethodCard:
			parts[i] = s.w.t("creditNote.refundedCard", "method", s.w.paidWith(r.Payment), "date", on)
		default:
			parts[i] = s.w.t("creditNote.refundedOnline", "method", s.w.paidWith(r.Payment), "date", on)
		}
	}
	return strings.Join(parts, " ")
}

// and is items as one list, in the catalog's words: "INV-2026-0068 and
// INV-2026-0071"; one item alone is itself.
func (s *creditNoteSheet) and(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return s.w.t("creditNote.and", "first", strings.Join(items[:len(items)-1], ", "), "last", items[len(items)-1])
}
