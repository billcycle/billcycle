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
	"github.com/billcycle/billcycle/utils"
)

// A receipt is the proof of a payment, as the drawing's doc-receipt prints
// it, in the parts every document is laid out in (doc): who it is from, with
// the receipt's number, the day the money came in and the payment's number;
// who paid and with what, stamped paid; each invoice the payment went to,
// with its total, what this payment paid of it and what was left on it once
// it had, or, opened from the link to one of them, that one alone and what
// the others were paid; what was kept as account credit, or is to be given
// back, when the invoices took less than all of it; what was paid in all;
// and how it was paid, with whom to ask.
//
// The drawing draws payments made through a payment provider, which say they
// were paid online, or by autopay where autopay charged them: a card's
// receipt names the card, the day it was charged and the fee on a line of
// its own, with what was charged in all; a bank account's names the bank,
// the day it started and the day it cleared, which is the receipt's date,
// and says bank payments carry no fee; and each has the provider's own
// reference for the payment, so that it can be traced on both sides. A
// payment recorded by hand is drawn in the same parts, saying what the
// drawing's admin pages say of one: the way it came, the day it was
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
	// Others is what the payment paid of invoices Lines does not name, which
	// the receipt says as one line of its own: whoever holds the link to one
	// invoice sees that one, and what the rest came to, so that the receipt
	// adds up, and nothing else of them. None on any other receipt, whose
	// Lines are every invoice the payment went to.
	Others int64
	// FeesOff says the customer's processing fees are waived, as they are
	// now: their receipt says nothing of a fee the payment did not carry,
	// neither a fee of none nor that bank payments carry none, as nothing
	// they are shown speaks of a fee. A fee a payment carried, from before
	// the waiver, is said as it was charged.
	FeesOff bool
	// Fields are what the payment holds in the business's own fields on
	// payments, as they are when it is drawn; those that show on the PDF are
	// printed among its facts.
	Fields []models.SentField
	// Site is the address customers sign in at ("billing.example.com"),
	// where the receipt of a payment autopay charged says the card or the
	// PayPal account can be changed, or autopay turned off; with none, it
	// says only how the payment was taken.
	Site string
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
	w := s.wordsIn(utils.LocaleOf(r.Language, r.Customer.Country))
	lang := w.locale.Language()
	pp, ok := papers[opt.Paper]
	if !ok {
		pp = papers[PaperLetter]
	}
	return &receiptSheet{
		doc: doc{
			tf: s.faces.in(lang), w: w, lang: lang, business: r.Business, currency: r.Payment.Currency, opt: opt, stamps: s.stamps,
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
// money came in, which for a bank payment is the day it cleared, and the
// payment's number; then what the payment holds in the business's own
// fields that show on the PDF.
func (s *receiptSheet) facts() [][2]string {
	p := s.r.Payment
	return append([][2]string{
		{s.w.t("receipt.number"), s.num},
		{s.w.t("receipt.date"), s.day(p.CameInOn())},
		{s.w.t("receipt.payment"), p.Number},
	}, s.fieldFacts(s.r.Fields)...)
}

// how is what the payment was paid with, as the receipt names it: "Visa
// ••4242", "Check 10482", "Bank transfer", "Cash", or what staff wrote for
// another way.
func (s *receiptSheet) how() string {
	return s.w.paidWith(s.r.Payment)
}

// card reports whether the payment was a card's, which was charged, and
// whose fee is its own line.
func (s *receiptSheet) card() bool { return s.r.Payment.Method == models.MethodCard }

// bank reports whether the payment came from a bank account, which started on
// one day and cleared on another, and carried no fee.
func (s *receiptSheet) bank() bool { return s.r.Payment.Method == models.MethodBankAccount }

// paypal reports whether the payment came from a PayPal account, which is
// named by its address, was charged as a card is, and whose fee is its own
// line too.
func (s *receiptSheet) paypal() bool { return s.r.Payment.Method == models.MethodPayPal }

// parties are who paid, as the drawing names them (their name, their contact,
// their town, their email), and what they paid with, whether online or by
// autopay, and when it came in: a card's on the day it was charged, a bank
// account's on the day it started and the day it cleared, and any other's on
// the day it was received; with the paid stamp at the right when Settings
// stamps documents.
func (s *receiptSheet) parties() block {
	body, bold := s.text(400, sizeText, inkText), s.text(700, sizeText, inkText)
	c, p := s.r.Customer, s.r.Payment
	who := column{line(c.Name, bold)}
	for _, l := range nonEmpty(c.Contact, utils.Town(c.City, c.Region, c.Country), c.Email) {
		who = append(who, line(l, body))
	}
	with := column{line(s.how(), bold)}
	switch {
	case s.paypal():
	case p.Autopay:
		with = append(with, line(s.w.t("receipt.autopay"), body))
	case p.Provider != "":
		with = append(with, line(s.w.t("receipt.online"), body))
	}
	switch {
	case s.paypal():
		// The account it came from, by its address, and the day it was paid
		// online, or autopay took it, as the drawing's PayPal receipt has
		// them.
		if p.PayerEmail != "" {
			with = append(with, line(p.PayerEmail, body))
		}
		on := "receipt.paidOnline"
		if p.Autopay {
			on = "receipt.autopayOn"
		}
		with = append(with, line(s.w.t(on, "date", s.day(p.ReceivedOn)), body))
	case s.card():
		with = append(with, line(s.w.t("receipt.charged", "date", s.day(p.ReceivedOn)), body))
	case s.bank():
		with = append(with, line(s.w.t("receipt.started", "date", s.day(p.ReceivedOn)), body))
		if p.ClearedOn != "" {
			with = append(with, line(s.w.t("receipt.cleared", "date", s.day(p.ClearedOn)), body))
		}
	default:
		with = append(with, line(s.w.t("receipt.received", "date", s.day(p.ReceivedOn)), body))
	}
	boxes := []box{s.labelled(s.w.t("receipt.from"), who), s.labelled(s.w.t("receipt.with"), with)}
	if st, ok := s.stampSaying(models.InvoicePaid, "receipt.stamp"); ok {
		boxes = append(boxes, stampBox(st))
	}
	return s.partyRow(boxes)
}

// lines is the receipt's table: each invoice the payment went to, with what
// it was for under its number, its total, what this payment paid of it, and
// what was left to pay of it then; and what it paid of those the receipt
// does not name, in one sum. A payment that went to no invoice, all of it
// kept as account credit or to be given back, has none.
func (s *receiptSheet) lines() lineTable {
	if len(s.r.Lines) == 0 {
		return lineTable{}
	}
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
	if s.r.Others > 0 {
		rows = append(rows, []column{{line(s.w.t("receipt.others"), body)}, nil, money(s.r.Others), nil})
	}
	return s.table(cols, rows)
}

// credit is what of the payment the invoices it went to did not take, which
// was kept as the customer's account credit, or is to be given back (back):
// what it came to, less what its lines say it paid them. What has become of
// it since does not change it.
func (s *receiptSheet) credit() int64 {
	kept := s.r.Payment.Amount - s.r.Others
	for _, l := range s.r.Lines {
		kept -= l.Paid
	}
	return max(kept, 0)
}

// back says whether what the invoices did not take of the payment is to be
// given back, as staff said when they recorded it, rather than kept as
// account credit.
func (s *receiptSheet) back() bool { return s.r.Payment.LeftOver == models.LeftGiveBack }

// totals are the receipt's sums: what went to invoices, when any did; what
// was kept as account credit, or is to be given back, when anything was; the
// fee, a card's named with
// the terms it was charged by, which a payment recorded by hand never
// carries, nor one from a bank account, as the drawing says of it, and
// which a receipt of a customer whose fees are waived leaves out while there
// is none (FeesOff); and what was paid in all, or charged, for a card.
func (s *receiptSheet) totals() block {
	p := s.r.Payment
	paid := s.r.Others
	for _, l := range s.r.Lines {
		paid += l.Paid
	}
	none := "receipt.noFee"
	if s.bank() {
		none = "receipt.noFeeBank"
	}
	fee, total := s.mutedRow(s.w.t("receipt.fee"), s.w.t(none)), "receipt.totalPaid"
	if s.card() || s.paypal() {
		total = "receipt.totalCharged"
		if p.Fee > 0 {
			fee = s.mutedRow(s.feeName(), s.amount(p.Fee))
		}
	}
	rows := make([]totalRow, 0, 4)
	if len(s.r.Lines) > 0 {
		rows = append(rows, s.mutedRow(s.w.t("receipt.paidTo"), s.amount(paid)))
	}
	if kept := s.credit(); kept > 0 {
		said := "receipt.credit"
		if s.back() {
			said = "receipt.giveBack"
		}
		rows = append(rows, s.mutedRow(s.w.t(said), s.amount(kept)))
	}
	if p.Fee > 0 || !s.r.FeesOff {
		rows = append(rows, fee)
	}
	return s.sums(append(rows, s.dueRow(s.w.t(total), s.amount(p.Gross()))))
}

// feeName is a card's fee, or PayPal's, as the receipt names it, by the
// terms it was charged by, which the payment keeps: "Card processing fee,
// 3%", "PayPal processing fee, 2.9% + $0.30", or without them where none
// were kept.
func (s *receiptSheet) feeName() string {
	p := s.r.Payment
	name := "receipt.cardFee"
	if s.paypal() {
		name = "receipt.paypalFee"
	}
	if terms := s.feeTerms(p.FeeRate, p.FeeFixed); terms != "" {
		return s.w.t(name, "terms", terms)
	}
	return s.w.t(name + "Plain")
}

// notes are the receipt's notes: how and when it was paid (paid); what was
// kept as account credit, or is to be given back, and what becomes of it;
// the payment provider's reference for a payment made through one, or what
// staff wrote with one they recorded, when the way it came does not say it
// already, as a check's number is said; and whom to ask.
func (s *receiptSheet) notes() block {
	p := s.r.Payment
	notes := []note{s.paid()}
	if kept := s.credit(); kept > 0 {
		head, said := "receipt.creditNote", "receipt.creditPart"
		switch {
		case s.back() && len(s.r.Lines) == 0:
			head, said = "receipt.giveBackNote", "receipt.giveBackAll"
		case s.back():
			head, said = "receipt.giveBackNote", "receipt.giveBackPart"
		case len(s.r.Lines) == 0:
			said = "receipt.creditAll"
		}
		notes = append(notes, note{s.w.t(head), s.w.t(said, "amount", s.amount(kept))})
	}
	switch {
	case p.ProviderPayment != "":
		notes = append(notes, note{s.w.t("receipt.reference"), s.providerReference()})
	case p.Reference != "" && !strings.Contains(s.how(), p.Reference):
		notes = append(notes, note{s.w.t("receipt.reference"), p.Reference})
	}
	if n, ok := s.questions(); ok {
		notes = append(notes, n)
	}
	return s.doc.notes(notes)
}

// paid is the receipt's note on how and when the payment was paid, as the
// drawing's doc-receipt words it. One autopay charged is headed Autopay, and
// says it was taken as agreed in the customer's account: a card's, or a
// PayPal account's, saying where to change it or turn autopay off, and a
// bank account's when it cleared, and that bank payments carry no fee. Any
// other made online says so and when, as the way it was paid is beside it
// already, but a PayPal payment, which names the account it came from. A
// payment recorded by hand says how it came, and a bank payment one
// imported with it says when it cleared, which no other line of its receipt
// would.
func (s *receiptSheet) paid() note {
	p := s.r.Payment
	on, head := s.longDay(p.ReceivedOn), s.w.t("receipt.paymentNote")
	switch {
	case p.Autopay && s.bank():
		said := []string{s.w.t("receipt.autopayTaken", "date", on)}
		if p.ClearedOn != "" {
			said[0] = s.w.t("receipt.autopayCleared", "date", on, "cleared", s.longDay(p.ClearedOn))
		}
		if !s.r.FeesOff {
			said = append(said, s.w.t("receipt.bankNoFee"))
		}
		return note{s.w.t("receipt.autopayNote"), utils.Sentences(said...)}
	case p.Autopay:
		said := []string{s.w.t("receipt.autopayCharged", "date", on)}
		if s.r.Site != "" {
			change := "receipt.autopayChange.card"
			if s.paypal() {
				change = "receipt.autopayChange.paypal"
			}
			said = append(said, s.w.t(change, "site", s.r.Site))
		}
		return note{s.w.t("receipt.autopayNote"), utils.Sentences(said...)}
	case s.paypal() && p.PayerEmail != "":
		return note{head, s.w.t("receipt.paidFromAccount", "date", on, "payer", p.PayerEmail)}
	case p.Provider != "" && !s.paypal():
		return note{head, s.w.t("receipt.paidOnlineNote", "date", on)}
	case s.bank() && p.ClearedOn != "":
		cleared := "receipt.clearedFrom"
		if s.r.FeesOff {
			cleared = "receipt.clearedFromPlain"
		}
		return note{head, s.w.t(cleared, "date", on, "how", s.how(), "cleared", s.longDay(p.ClearedOn))}
	}
	return note{head, s.w.t("receipt.paidBy."+p.Method, "date", on, "how", s.how())}
}

// providerReference is the payment provider's own reference for the
// payment, named for the provider: "Stripe payment pi_3Qd1h7o4cp7304", or
// for PayPal its capture, which is how PayPal's own pages and the payer's
// PayPal account find it: "PayPal capture 7KX40912TB3385519".
func (s *receiptSheet) providerReference() string {
	p := s.r.Payment
	key := "receipt.provider." + p.Provider
	if _, ok := s.w.said[key]; !ok {
		key = "receipt.provider.other"
	}
	id := p.ProviderPayment
	if s.paypal() && p.ProviderCharge != "" {
		id = p.ProviderCharge
	}
	return s.w.t(key, "id", id)
}
