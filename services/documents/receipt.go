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
	"strings"

	"github.com/billcycle/billcycle/models"
)

// A receipt is the proof of a payment, as the drawing's doc-receipt prints
// it, in the parts every document is laid out in (doc): who it is from, with
// the receipt's number, the day the money came in and the payment's number;
// who paid and with what, stamped paid; each invoice the payment went to,
// with its total, what this payment paid of it and what was left on it once
// it had; what was paid in all; and how it was paid, with whom to ask.
//
// The drawing draws only payments made through a payment provider, which
// come later: a card's receipt names the card and its fee, a bank's when it
// cleared. A payment recorded by hand is drawn in the same parts, saying
// what the drawing's admin pages say of one: the way it came, the day it was
// received, and that it carried no fee.

// Receipt is a payment as its receipt prints it: who it is from and to, as
// they are today, in the customer's language; the payment, whose number the
// receipt shares (models.Payment.Receipt), in its currency; and the invoices
// it went to, in the order it was shared between them.
type Receipt struct {
	Business models.SentBusiness
	Customer models.SentCustomer
	Language string
	Payment  models.Payment
	Lines    []ReceiptLine
}

// ReceiptLine is an invoice a payment went to: its number and what it was
// for; its total; what the payment paid of it (Paid); and what was left to
// pay of it once the payment had (Left). A later payment does not change
// Left: a receipt says what was so when it was given.
type ReceiptLine struct {
	Number string
	Title  string
	Total  int64
	Paid   int64
	Left   int64
}

// Receipt draws r as a PDF, in the customer's language (English when there
// is no catalog for it), on the paper opt names (Letter when it names none
// known), stamped paid when Settings stamps documents, and under the file
// name Settings gives documents, with the receipt's number as the number.
func (s *Service) Receipt(r Receipt, opt Options) (*File, error) {
	sh, pp := s.receiptLayout(r, opt)
	pages := sh.paginate(pp)
	created := r.Payment.CreatedAt
	data, err := render(pages, pp, info{title: sh.w.t("receipt.word") + " " + sh.num, author: r.Business.Name, created: &created})
	if err != nil {
		return nil, fmt.Errorf("draw receipt %s: %w", sh.num, err)
	}
	return &File{Name: FileName(opt.Name, sh.num, r.Customer.Name), Data: data, Pages: len(pages)}, nil
}

// receiptLayout is the sheet r is laid out as, and the paper it goes on.
func (s *Service) receiptLayout(r Receipt, opt Options) (*receiptSheet, paper) {
	lang := r.Language
	w, ok := s.words[lang]
	if !ok {
		lang, w = fallback, s.words[fallback]
	}
	pp, ok := papers[opt.Paper]
	if !ok {
		pp = papers[PaperLetter]
	}
	return &receiptSheet{
		doc: doc{
			tf: s.faces, w: w, lang: lang, business: r.Business, currency: r.Payment.Currency, opt: opt, stamps: s.stamps,
			width: pp.w - 2*marginX,
		},
		r: r, num: r.Payment.Receipt(),
	}, pp
}

// receiptSheet lays one receipt out.
type receiptSheet struct {
	doc
	r   Receipt
	num string
}

// paginate lays the receipt onto pages of the paper, each ending with its
// foot, which names it.
func (s *receiptSheet) paginate(pp paper) []page {
	before := []block{s.top(s.w.t("receipt.word"), s.facts()), s.parties()}
	return s.onto(pp, before, s.lines(), []block{s.totals(), s.notes()}, s.w.t("receipt.word")+" "+s.num)
}

// facts are the receipt's facts under its word: its number, the day the
// money came in, and the payment's number.
func (s *receiptSheet) facts() [][2]string {
	p := s.r.Payment
	return [][2]string{
		{s.w.t("receipt.number"), s.num},
		{s.w.t("receipt.date"), s.day(p.ReceivedOn)},
		{s.w.t("receipt.payment"), p.Number},
	}
}

// how is the way the payment came, as the receipt names it: "Check 10482",
// "Bank transfer", "Cash", or what staff wrote for another way.
func (s *receiptSheet) how() string {
	return s.w.method(s.r.Payment.Method, s.r.Payment.Reference)
}

// parties are who paid, as the drawing names them (their name, their contact,
// their town, their email), and what they paid with and when it came in, with
// the paid stamp at the right when Settings stamps documents.
func (s *receiptSheet) parties() block {
	body, bold := s.text(400, sizeText, inkText), s.text(700, sizeText, inkText)
	c := s.r.Customer
	who := column{line(c.Name, bold)}
	for _, l := range nonEmpty(c.Contact, strings.Join(nonEmpty(c.City, c.Region), ", "), c.Email) {
		who = append(who, line(l, body))
	}
	boxes := []box{
		s.labelled(s.w.t("receipt.from"), who),
		s.labelled(s.w.t("receipt.with"), column{
			line(s.how(), bold),
			line(s.w.t("receipt.received", "date", s.day(s.r.Payment.ReceivedOn)), body),
		}),
	}
	if st, ok := s.stamp(models.InvoicePaid); ok {
		boxes = append(boxes, stampBox(st))
	}
	return s.partyRow(boxes)
}

// lines is the receipt's table: each invoice the payment went to, with what
// it was for under its number, its total, what this payment paid of it, and
// what was left to pay of it then.
func (s *receiptSheet) lines() lineTable {
	body, sub := s.text(400, sizeText, inkText), s.text(400, sizeNote, inkMuted)
	amounts := s.figures(400, sizeText, inkText)
	money := func(minor int64) column { return column{line(s.amount(minor), amounts)} }
	cols := []col{
		{s.w.t("receipt.invoice"), wraps}, {s.w.t("receipt.total"), figure},
		{s.w.t("receipt.paidNow"), figure}, {s.w.t("receipt.left"), figure},
	}
	rows := make([][]column, 0, len(s.r.Lines))
	for _, l := range s.r.Lines {
		what := column{line(l.Number, body)}
		if l.Title != "" {
			what = append(what, line(l.Title, sub))
		}
		rows = append(rows, []column{what, money(l.Total), money(l.Paid), money(l.Left)})
	}
	return s.table(cols, rows)
}

// totals are the receipt's sums: what went to invoices, the fee, which a
// payment recorded by hand never carries, and what was paid in all.
func (s *receiptSheet) totals() block {
	var paid int64
	for _, l := range s.r.Lines {
		paid += l.Paid
	}
	return s.sums([]totalRow{
		s.mutedRow(s.w.t("receipt.paidTo"), s.amount(paid)),
		s.mutedRow(s.w.t("receipt.fee"), s.w.t("receipt.noFee")),
		s.dueRow(s.w.t("receipt.totalPaid"), s.amount(s.r.Payment.Gross())),
	})
}

// notes are the receipt's notes: how and when it was paid; what staff wrote
// with it, when the way it came does not say it already, as a check's number
// is said; and whom to ask.
func (s *receiptSheet) notes() block {
	p := s.r.Payment
	notes := []note{{s.w.t("receipt.paymentNote"), s.w.t("receipt.paidBy."+p.Method, "date", longDay(p.ReceivedOn))}}
	if p.Reference != "" && !strings.Contains(s.how(), p.Reference) {
		notes = append(notes, note{s.w.t("receipt.reference"), p.Reference})
	}
	if n, ok := s.questions(); ok {
		notes = append(notes, n)
	}
	return s.doc.notes(notes)
}
