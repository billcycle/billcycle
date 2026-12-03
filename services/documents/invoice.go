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
	"cmp"
	"slices"
	"strings"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// An invoice is laid out in the parts every document is (doc): its own are
// what it says in them.

// sheet lays one invoice out. It is a sent invoice, so it has what it said
// when it was sent (as), whose business it is drawn as from, and its number
// (num).
type sheet struct {
	doc
	inv Invoice
	as  models.SentAs
	num string
}

func (s *sheet) voided() bool { return s.inv.Standing == models.InvoiceVoid }

// paid reports whether the invoice is paid in full, and owed nothing.
func (s *sheet) paid() bool { return s.inv.Standing == models.InvoicePaid }

// paginate lays the invoice onto pages of the paper, each ending with its
// foot, which names it.
func (s *sheet) paginate(pp paper) []page {
	before, lines, after := s.blocks()
	return s.onto(pp, before, lines, after, s.w.t("sheet.word")+" "+s.num)
}

// word is what the sheet is headed: "Invoice", or "Tax invoice" for one that
// has tax on anything, if Settings › Taxes headed those so when it was sent.
func (s *sheet) word() string {
	if s.as.TaxHeading && slices.ContainsFunc(s.taxes, func(x models.InvoiceTax) bool { return x.Base != 0 }) {
		return s.w.t("sheet.taxWord")
	}
	return s.w.t("sheet.word")
}

// blocks are the sheet from the top: who it is from, with its facts; who it
// is to; then the lines; then the totals, the invoice's note, the notes on
// paying and asking, and the note at the foot of every invoice. The foot that
// ends each page is laid out apart, knowing its page (foot).
func (s *sheet) blocks() (before []block, lines lineTable, after []block) {
	before = []block{s.top(s.word(), s.facts()), s.parties()}
	after = []block{s.totals()}
	if n := s.inv.Invoice.Note; strings.TrimSpace(n) != "" {
		after = append(after, s.message(n))
	}
	after = append(after, s.notes())
	if n := s.as.FootNote; strings.TrimSpace(n) != "" {
		after = append(after, s.message(n))
	}
	return before, s.lines(), after
}

// facts are the invoice's facts under its word: its number, the day it was
// issued and the day it is due, and its terms; then what it held in the
// business's own fields that show on the PDF, as it was sent.
func (s *sheet) facts() [][2]string {
	return append([][2]string{
		{s.w.t("sheet.number"), s.num},
		{s.w.t("sheet.date"), s.day(s.inv.Invoice.IssuedOn)},
		{s.w.t("sheet.due"), s.day(s.inv.Invoice.DueOn)},
		{s.w.t("sheet.terms"), s.w.terms(s.inv.Invoice.TermsDays)},
	}, s.fieldFacts(s.as.Fields)...)
}

// parties are who the invoice is to and what it is for, with the stamp of
// where it stands at the right.
func (s *sheet) parties() block {
	body := s.text(400, sizeText, inkText)
	c := s.as.Customer
	billTo := column{line(c.Name, s.text(700, sizeText, inkText))}
	for _, l := range s.billTo(c) {
		pa := line(l, body)
		pa.white = preLine
		billTo = append(billTo, pa)
	}
	boxes := []box{s.labelled(s.w.t("sheet.billTo"), billTo)}
	if t := s.inv.Invoice.Title; t != "" {
		pa := line(t, body)
		pa.white = preLine
		boxes = append(boxes, s.labelled(s.w.t("sheet.for"), column{pa}))
	}
	if st, ok := s.stamp(s.inv.Standing); ok {
		boxes = append(boxes, stampBox(st))
	}
	return s.partyRow(boxes)
}

// billTo is who the invoice is to, a line at a time, under their name: their
// contact, their address (the street, its second line, the town with its
// state and postcode, the country), their email, and their tax ID, by the name
// of the tax when they account for it themselves; then what they held in their
// fields that show on the PDF when it was sent.
func (s *sheet) billTo(c models.SentCustomer) []string {
	place := strings.Join(nonEmpty(c.City, c.Region), ", ")
	return append(nonEmpty(
		c.Contact,
		c.AddressLine1,
		c.AddressLine2,
		strings.Join(nonEmpty(place, c.Postcode), " "),
		s.country(c.Country),
		c.Email,
		cmp.Or(s.customerNumber(c.TaxID), s.taxID(c.TaxID)),
	), s.fieldLines(s.as.CustomerFields)...)
}

// lines is the table of the invoice's lines: what each was, under it its
// details, how many, at what rate, the rate of tax when Settings › Taxes
// prints it, and what it came to.
func (s *sheet) lines() lineTable {
	body := s.text(400, sizeText, inkText)
	details := s.text(400, sizeNote, inkMuted)
	amounts := s.figures(400, sizeText, inkText)
	showRates := s.as.ShowRates
	cols := []col{{s.w.t("sheet.description"), wraps}, {s.w.t("sheet.qty"), figure}, {s.w.t("sheet.rate"), figure}}
	if showRates {
		cols = append(cols, col{s.w.t("sheet.tax"), figure})
	}
	cols = append(cols, col{s.w.t("sheet.amount"), figure})
	rows := make([][]column, len(s.inv.Lines))
	for i, l := range s.inv.Lines {
		description := column{line(l.Description, body)}
		if l.Details != "" {
			description = append(description, line(l.Details, details))
		}
		qty := ""
		if l.Kind == models.LineItem {
			qty = quantity(l.Quantity)
		}
		cells := []string{qty, s.rateCell(l)}
		if showRates {
			cells = append(cells, s.taxCell(l))
		}
		cells = append(cells, s.amount(l.Amount))
		rows[i] = []column{description}
		for _, c := range cells {
			rows[i] = append(rows[i], column{line(c, amounts)})
		}
	}
	return s.table(cols, rows)
}

// rateCell is what a line shows in the rate column: an item's price, a
// discount's percent ("10%"), or nothing for a discount of an amount, which
// says it in the amount alone.
func (s *sheet) rateCell(l models.InvoiceLine) string {
	if l.Kind != models.LineDiscount {
		return s.amount(l.UnitPrice)
	}
	if l.DiscountPercent > 0 {
		return percent(l.DiscountPercent)
	}
	return ""
}

// taxCell is the rate a taxable item pays, every tax the invoice charges
// together; a line that is not taxable, or an invoice that charges none,
// shows a dash.
func (s *sheet) taxCell(l models.InvoiceLine) string {
	rate := 0
	for _, x := range s.inv.Taxes {
		rate += x.Rate
	}
	if l.Kind != models.LineItem || !l.Taxable || len(s.inv.Taxes) == 0 {
		return s.w.t("sheet.nothing")
	}
	return percent(rate)
}

// totals are the invoice's sums: the subtotal; a line for each tax, on what
// it was charged on; the deposit it takes off, when it bills the rest of a
// quote, by the deposit invoice's number; the late fees standing on it; the
// total, over a hairline and 8 pixels; what payments
// have paid of it as they came in, when they have, and what the customer's
// account credit paid, when it has, each on a line of its own; and the
// balance due, or on a void or paid invoice the balance, which is nothing.
func (s *sheet) totals() block {
	rows := []totalRow{s.mutedRow(s.w.t("sheet.subtotal"), s.amount(s.inv.Invoice.Subtotal))}
	for _, x := range s.inv.Taxes {
		if x.Base == 0 {
			continue
		}
		rows = append(rows, s.mutedRow(s.w.t("sheet.taxOn", "tax", s.w.tax(x), "base", s.amount(x.Base)), s.amount(x.Amount)))
	}
	if d := s.inv.Invoice.Deposit; d > 0 {
		label := s.w.t("sheet.deposit")
		if n := s.inv.DepositNumber; n != "" {
			label = s.w.t("sheet.depositOn", "number", n)
		}
		rows = append(rows, s.mutedRow(label, s.amount(-d)))
	}
	rows = append(rows, s.feeRows()...)
	rows = append(rows, totalRow{
		label: s.w.t("sheet.total"), value: s.amount(s.inv.Invoice.Total),
		words: s.text(700, sizeText, inkText), figs: s.figures(700, sizeText, inkText), rule: 1, ruleInk: inkBorder, pad: 8,
	})
	if paid := s.inv.Invoice.AmountPaid - s.inv.Invoice.AmountCredit; paid > 0 {
		rows = append(rows, s.mutedRow(s.w.t("sheet.paid"), s.amount(-paid)))
	}
	if credit := s.inv.Invoice.AmountCredit; credit > 0 {
		rows = append(rows, s.mutedRow(s.w.t("sheet.credit"), s.amount(-credit)))
	}
	due := s.dueRow(s.w.t("sheet.balanceDue"), s.amount(s.inv.Invoice.Total-s.inv.Invoice.AmountPaid))
	if s.voided() || s.paid() {
		due = s.dueRow(s.w.t("sheet.balance"), s.amount(0))
	}
	return s.sums(append(rows, due))
}

// notes are the invoice's notes: that the customer accounts for the tax, when
// it is left to them; how to pay by check, or on a void invoice that nothing
// is owed, and on a paid one when and how it was paid; whom to ask; and the
// invoice's terms.
func (s *sheet) notes() block {
	var notes []note
	if n, ok := s.reverse(); ok {
		notes = append(notes, n)
	}
	switch {
	case s.voided():
		notes = append(notes, note{s.w.t("sheet.void"), s.w.t("sheet.voidNote")})
	case s.paid():
		notes = append(notes, note{s.w.t("sheet.paid"), s.paidInFull()})
	default:
		if n, ok := s.paying(); ok {
			notes = append(notes, n)
		}
	}
	if n, ok := s.questions(); ok {
		notes = append(notes, n)
	}
	if t := s.inv.Invoice.TermsText; t != "" {
		notes = append(notes, note{s.w.t("sheet.terms"), t})
	}
	return s.doc.notes(notes)
}

// paidInFull is a paid invoice's note: the day it was paid in full, and
// what paid it, as its receipt names it, when one payment paid it all. Paid
// by more than one, or partly with credit, it says the day alone, as the
// totals above it list what was paid and what credit took off.
func (s *sheet) paidInFull() string {
	on := utils.FullDay(s.inv.PaidOn)
	if p := s.inv.PaidBy; p != nil {
		return s.w.t("sheet.paidInFullBy", "date", on, "method", s.w.paidWith(*p))
	}
	return s.w.t("sheet.paidInFull", "date", on)
}
