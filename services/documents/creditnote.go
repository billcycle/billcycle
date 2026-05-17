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
// each by its number, and the credit left; and what becomes of the credit,
// with whom to ask.
//
// It is drawn from the record as it stands when it is asked for, so a credit
// note whose credit was applied since it was emailed says where it went.

// CreditNote is a credit note as its PDF prints it: who it is from and to, as
// they are today, in the customer's language; the credit note, in its
// currency, with the tax on it when it is taxable; the invoices its credit
// went to, the first first; and the day the customer's next invoice is to be
// made, which what is left comes off, "" when none is coming.
type CreditNote struct {
	Business models.SentBusiness
	Customer models.SentCustomer
	Language string
	Note     models.CreditNote
	Taxes    []models.CreditNoteTax
	Applied  []CreditApplied
	NextOn   string
}

// CreditApplied is a share of a credit note's credit an invoice took: the
// invoice's number, the day the credit was applied, and how much.
type CreditApplied struct {
	Number string
	On     string
	Amount int64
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
	return &creditNoteSheet{
		doc: doc{
			tf: s.faces, w: w, lang: lang, business: n.Business, currency: n.Note.Currency, opt: opt, stamps: s.stamps,
			width: pp.w - 2*marginX,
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

// where is where the credit went, as the line says under the reason: kept on
// the customer's account while any is left, and otherwise applied to the
// invoices that took it.
func (s *creditNoteSheet) where() string {
	if s.n.Note.Unused > 0 || len(s.n.Applied) == 0 {
		return s.w.t("creditNote.kept")
	}
	return s.w.t("creditNote.appliedTo", "numbers", s.numbers())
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
// share of it an invoice took, below zero, or that none has yet; and the
// credit left.
func (s *creditNoteSheet) totals() block {
	n := s.n.Note
	rows := make([]totalRow, 0, len(s.n.Taxes)+len(s.n.Applied)+3)
	for _, x := range s.n.Taxes {
		rows = append(rows, s.mutedRow(s.w.tax(models.InvoiceTax{
			Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: x.Rate,
		}), s.amount(x.Amount)))
	}
	rows = append(rows, s.mutedRow(s.w.t("creditNote.credit"), s.amount(n.Total)))
	if len(s.n.Applied) == 0 {
		rows = append(rows, s.mutedRow(s.w.t("creditNote.used"), s.amount(0)))
	}
	for _, a := range s.n.Applied {
		rows = append(rows, s.mutedRow(s.w.t("creditNote.appliedOn", "number", a.Number, "date", s.short(a.On)),
			s.amount(-a.Amount)))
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
// the invoices that took it, each with its day; and whom to ask.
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
	default:
		parts := make([]string, len(s.n.Applied))
		for i, a := range s.n.Applied {
			parts[i] = s.w.t("creditNote.appliedPart", "number", a.Number, "date", longDay(a.On))
		}
		using = s.w.t("creditNote.applied", "parts", s.and(parts))
	}
	notes := []note{{s.w.t("creditNote.using"), using}}
	if q, ok := s.questions(); ok {
		notes = append(notes, q)
	}
	return s.doc.notes(notes)
}

// and is items as one list, in the catalog's words: "INV-2026-0068 and
// INV-2026-0071"; one item alone is itself.
func (s *creditNoteSheet) and(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return s.w.t("creditNote.and", "first", strings.Join(items[:len(items)-1], ", "), "last", items[len(items)-1])
}
