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
	"strconv"
	"strings"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// A quote is work offered to a customer, as the drawing's doc-quote prints
// it, in the parts every document is laid out in (doc): who it is from, with
// the quote's number, the day it is dated and the last day it can be
// approved; who it is prepared for and what it is for; its lines, those
// billed once apart from those billed every month when it has both; its
// totals, the tax on the lines billed once, what they come to, and what is
// billed every month after; its note; and whom to ask.

// Quote is a quote as its PDF prints it: who it is from and for, as they are
// today for a draft and as they were when it was last sent for any other, in
// the customer's language; the quote, in its currency, with its lines and the
// taxes on those billed once; whether the sheet prints each line's rate of
// tax (Settings › Taxes); and where it stands today (models.Quote.Standing),
// which a quote sent is stamped with, and which says how it can be answered,
// or when one ran out. Site is the address customers sign in at, where one
// waiting can be answered too, "" when it cannot be answered there, and
// LinkReads whether the link in its email only opens it, as Settings ›
// Customer portal can have it; Decision is the answer one approved or declined was given, its DecidedAt in the
// business's time, nil for any other, and for one answered before answers
// were kept, and StaffLink whether it came by the link staff copied from the
// quote's page, rather than by one emailed; Started is what approving one
// started, nil for any other. Fields are what the quote holds in the
// business's own fields on quotes, and CustomerFields what its customer holds
// in theirs, as they are today for a draft and as they were kept when it was
// last sent for any other; those that show on the PDF are printed.
type Quote struct {
	Business       models.SentBusiness
	Customer       models.SentCustomer
	Language       string
	Quote          models.Quote
	Lines          []models.QuoteLine
	Taxes          []models.QuoteTax
	ShowRates      bool
	Standing       string
	Site           string
	LinkReads      bool
	Decision       *models.QuoteDecision
	StaffLink      bool
	Started        *QuoteStarted
	Fields         []models.SentField
	CustomerFields []models.SentField
}

// QuoteStarted is what approving a quote started, as its PDF says once it
// is approved: the subscription its monthly lines went to, by name, made
// for it (Made) from the day it starts (From, as 2006-01-02) or else grown
// by them, "" when it bills nothing monthly; and the invoices it made, the
// deposit's and the one for all it bills once, each as it is kept now.
// MonthlyFrom is the day the subscription bills the quote's monthly lines
// from, and OnceOn the day of the run billing what it bills once with
// them, for a quote billing that so, which notes beside the lines say;
// each "" when it is not known.
type QuoteStarted struct {
	Subscription string
	Made         bool
	From         string
	Invoices     []models.Invoice
	MonthlyFrom  string
	OnceOn       string
}

// Quote draws q as a PDF, in the customer's language (English when there is
// no catalog for it), on the paper opt names (Letter when it names none
// known), and under the file name Settings gives documents, with the
// quote's number as the number.
func (s *Service) Quote(q Quote, opt Options) (*File, error) {
	sh, pp := s.quoteLayout(q, opt)
	return sh.file(sh.paginate(pp), pp)
}

// file is the quote's pages written as its PDF, titled with the quote's
// word and number, and named as Settings names documents.
func (s *quoteSheet) file(pages []page, pp paper) (*File, error) {
	q := s.q.Quote
	created := q.CreatedAt
	data, err := render(pages, pp, info{title: s.w.t("quote.word") + " " + q.Number, author: s.business.Name,
		created: &created})
	if err != nil {
		return nil, fmt.Errorf("draw quote %s: %w", q.Number, err)
	}
	return &File{Name: FileName(s.opt.Name, q.Number, s.q.Customer.Name), Data: data, Pages: len(pages)}, nil
}

// quoteLayout is the sheet q is laid out as, and the paper it goes on.
func (s *Service) quoteLayout(q Quote, opt Options) (*quoteSheet, paper) {
	lang := q.Language
	w, ok := s.words[lang]
	if !ok {
		lang, w = fallback, s.words[fallback]
	}
	pp, ok := papers[opt.Paper]
	if !ok {
		pp = papers[PaperLetter]
	}
	taxes := make([]models.InvoiceTax, len(q.Taxes))
	for i, x := range q.Taxes {
		taxes[i] = x.Invoiced()
	}
	return &quoteSheet{
		doc: doc{
			tf: s.faces.in(lang), w: w, lang: lang, business: q.Business, currency: q.Quote.Currency, opt: opt, stamps: s.stamps,
			width: pp.w - 2*marginX, taxes: taxes,
		},
		q: q,
	}, pp
}

// quoteSheet lays one quote out.
type quoteSheet struct {
	doc
	q Quote
}

// paginate lays the quote onto pages of the paper, each ending with its foot,
// which names it.
func (s *quoteSheet) paginate(pp paper) []page {
	before := []block{s.top(s.w.t("quote.word"), s.facts()), s.parties()}
	after := []block{s.totals()}
	if n := s.q.Quote.Note; strings.TrimSpace(n) != "" {
		after = append(after, s.message(n))
	}
	var notes []note
	if n, ok := s.reverse(); ok {
		notes = append(notes, n)
	}
	switch s.q.Standing {
	case models.QuotePending:
		notes = append(notes, s.approving())
	case models.QuoteExpired:
		notes = append(notes, s.ended("quote.expired", s.q.Quote.ValidUntil))
	case models.QuoteDeclined:
		if d := s.q.Decision; d != nil {
			notes = append(notes, s.ended("quote.declined", d.GivenOn))
		}
	case models.QuoteApproved:
		notes = append(notes, s.approved()...)
	}
	if n, ok := s.questions(); ok {
		notes = append(notes, n)
	}
	after = append(after, s.notes(notes))
	if d := s.signed(); d != nil && d.Terms != "" {
		after = append(after, s.agreed(d.Terms))
	}
	return s.onto(pp, before, s.lines(), after, s.w.t("quote.word")+" "+s.q.Quote.Number)
}

// facts are the quote's facts under its word: its number, the day it is
// dated, and the last day it can be approved; then what it holds in the
// business's own fields that show on the PDF.
func (s *quoteSheet) facts() [][2]string {
	return append([][2]string{
		{s.w.t("quote.number"), s.q.Quote.Number},
		{s.w.t("quote.date"), s.day(s.q.Quote.IssuedOn)},
		{s.w.t("quote.validUntil"), s.day(s.q.Quote.ValidUntil)},
	}, s.fieldFacts(s.q.Fields)...)
}

// approving is the note a quote waiting on its customer carries, as the
// drawing's: how to answer it (answering), and what approving it sets going
// first, as the quote chose.
func (s *quoteSheet) approving() note {
	q := s.q.Quote
	starts := s.w.t("quote.starts")
	switch {
	case q.OneTimeAs == models.QuoteOnceDeposit && q.Deposit > 0:
		starts = s.w.t("quote.startsDeposit")
	case q.OneTimeAs == models.QuoteOnceInvoice && q.Total > 0:
		starts = s.w.t("quote.startsInvoice")
	}
	return note{s.w.t("quote.approving"), strings.TrimSpace(s.answering() + " " + starts)}
}

// answering is how a quote waiting can be answered: by the link in the email,
// in their account at the address customers sign in at, or, where Settings ›
// Customer portal has turned both off, by writing to the business, which
// records the answer; "" when it has no address to write to either.
func (s *quoteSheet) answering() string {
	site, email := s.q.Site, s.business.Email
	switch {
	case !s.q.LinkReads && site != "":
		return s.w.t("quote.approvingHow", "site", site)
	case !s.q.LinkReads:
		return s.w.t("quote.approvingLink")
	case site != "":
		return s.w.t("quote.approvingAccount", "site", site)
	case email != "":
		return s.w.t("quote.approvingAsk", "email", email)
	}
	return ""
}

// ended is the note a quote that can no longer be approved carries, under
// word: one that ran out unanswered, the day it was last valid, and one
// declined, the day it was. Both say where to ask for a new one, when the
// business has an address to ask at.
func (s *quoteSheet) ended(word, day string) note {
	on := utils.FullDay(day)
	if e := s.business.Email; e != "" {
		return note{s.w.t(word), s.w.t("quote.expiredAsk", "day", on, "email", e)}
	}
	return note{s.w.t(word), s.w.t("quote.expiredOn", "day", on)}
}

// signed is the answer an approved quote was given online, which makes its
// PDF the signed copy: nil for one staff approved for the customer, and for
// one approved before answers were kept.
func (s *quoteSheet) signed() *models.QuoteDecision {
	d := s.q.Decision
	if s.q.Standing != models.QuoteApproved || d == nil || d.Through == models.QuoteThroughStaff {
		return nil
	}
	return d
}

// approved are the notes an approved quote carries in place of how to
// answer it, as the drawing's signed copy has them: who approved it and
// when, and for one approved online where and how, by typing their name and
// agreeing to the terms, which one approved by staff says as the page's
// sheet does; what approving it started; and for one approved online, the
// name typed, in what and from where, as far as they are known. The terms
// themselves follow the notes (agreed).
func (s *quoteSheet) approved() []note {
	var out []note
	if d := s.q.Decision; d != nil {
		says := s.w.t("quote.approvedOn", "by", d.ByName, "day", utils.FullDay(d.GivenOn))
		if s.signed() != nil {
			key := "quote.approvedLink"
			switch {
			case d.Through == models.QuoteThroughPortal:
				key = "quote.approvedPortal"
			case s.q.StaffLink:
				key = "quote.approvedCopied"
			}
			// Approved before the business had a name, it was the
			// terms shown with the quote that were agreed to, said
			// without a name's gap.
			if s.business.Name == "" {
				key += "NoName"
			}
			says = s.w.t(key, "by", d.ByName, "customer", s.q.Customer.Name, "day", utils.FullDay(d.GivenOn),
				"time", d.DecidedAt.Format("3:04 PM"), "business", s.business.Name)
		}
		out = append(out, note{s.w.t("quote.approved"), says})
	}
	if n, ok := s.started(); ok {
		out = append(out, n)
	}
	if d := s.signed(); d != nil {
		out = append(out, note{s.w.t("quote.signed"), s.signature(*d)})
	}
	return out
}

// started is the note on what approving the quote started, as the
// drawing's signed copy has it: the subscription its monthly lines started
// or grew, then each invoice it made, and what is left to invoice when the
// work is done. A quote that started none of them has none.
func (s *quoteSheet) started() (note, bool) {
	st := s.q.Started
	if st == nil {
		return note{}, false
	}
	q := s.q.Quote
	var says []string
	// What it bills once, billed with the subscription, is said with it,
	// and not again as the invoice that bills it with a month of the rest.
	part, with := s.billedWith()
	if st.Subscription != "" && q.MonthlyTotal > 0 {
		monthly := s.amount(q.MonthlyTotal)
		if st.Made {
			says = append(says, s.w.t("quote.startedOwn"+with, "name", st.Subscription, "monthly", monthly,
				"day", utils.FullDay(st.From), "part", part, "amount", s.amount(q.Subtotal)))
		} else {
			says = append(says, s.w.t("quote.startedAdds"+with, "name", st.Subscription, "monthly", monthly,
				"part", part, "amount", s.amount(q.Subtotal)))
		}
	}
	// An invoice is named by its number, which one still being sent may
	// not have taken yet.
	for _, inv := range st.Invoices {
		if with != "" && inv.QuotePart == models.QuotePartOneTime {
			continue
		}
		number, soon := "", ""
		if inv.Number != nil {
			number = *inv.Number
		} else {
			soon = "Soon"
		}
		switch inv.QuotePart {
		case models.QuotePartDeposit:
			says = append(says, s.w.t("quote.startedDeposit"+soon, "number", number, "amount", s.amount(inv.Total),
				"percent", strconv.Itoa(q.DepositPercent)))
			if rest := q.Total - inv.Total; rest > 0 {
				says = append(says, s.w.t("quote.startedRest", "amount", s.amount(rest)))
			}
		case models.QuotePartOneTime:
			says = append(says, s.w.t("quote.startedAll"+soon, "number", number, "amount", s.amount(inv.Total)))
		}
	}
	if q.OneTimeAs == models.QuoteOnceLater && q.Total > 0 {
		says = append(says, s.w.t("quote.startedLater", "amount", s.amount(q.Total)))
	}
	if len(says) == 0 {
		return note{}, false
	}
	return note{s.w.t("quote.started"), strings.Join(says, " ")}, true
}

// billedWith is what the quote bills once, as the subscription's invoice
// bills it with the rest, when the quote bills it that way: its first line,
// and how many more there are, with "With", the ending of the words that
// say so; "" and "" for a quote that bills it any other way.
func (s *quoteSheet) billedWith() (string, string) {
	q := s.q.Quote
	if q.OneTimeAs != models.QuoteOnceSubscription {
		return "", ""
	}
	var items []string
	for _, l := range s.q.Lines {
		if !l.Monthly && l.Kind == models.LineItem {
			items = append(items, l.Description)
		}
	}
	switch len(items) {
	case 0:
		return "", ""
	case 1:
		return items[0], "With"
	}
	return s.w.t("quote.partMore", "first", items[0], "n", strconv.Itoa(len(items)-1)), "With"
}

// signature is how the customer signed d, an approval given online: the
// name they typed, in what they typed it and from what address, each said
// as far as it is known.
func (s *quoteSheet) signature(d models.QuoteDecision) string {
	device := s.device(d.UserAgent)
	switch {
	case device != "" && d.IPAddress != "":
		return s.w.t("quote.signedFull", "name", d.TypedName, "device", device, "ip", d.IPAddress)
	case device != "":
		return s.w.t("quote.signedDevice", "name", d.TypedName, "device", device)
	case d.IPAddress != "":
		return s.w.t("quote.signedFrom", "name", d.TypedName, "ip", d.IPAddress)
	}
	return s.w.t("quote.signedName", "name", d.TypedName)
}

// device is the browser a user agent says it is, as the quote's page names
// it: "Safari on an iPhone"; the browser alone when the system is not said;
// "a browser on Windows" when the browser is not; and "" with neither, as
// what kind of device it is would be a guess.
func (s *quoteSheet) device(userAgent string) string {
	a := utils.ReadAgent(userAgent)
	system := ""
	if a.System != "" {
		system = s.w.t("quote.systems." + a.System)
	}
	switch {
	case a.Browser != "" && system != "":
		return s.w.t("quote.device", "browser", a.Browser, "system", system)
	case system != "":
		return s.w.t("quote.deviceSystem", "system", system)
	}
	return a.Browser
}

// agreed is the terms an approval given online agreed to, word for word,
// under the notes and across the page, as the small print of the signed
// copy: a heading as the notes have, and the terms in their own lines.
func (s *quoteSheet) agreed(terms string) block {
	head := line(s.w.t("quote.termsAgreed"), s.text(600, sizeLabel, inkText))
	head.after = 4
	words := line(terms, s.text(400, sizeNote, inkMuted))
	words.white = preLine
	out := block{margin: 18}
	out.height = column{head, words}.draw(&out.page, 0, 0, s.width)
	return out
}

// parties are who the quote is prepared for, as the drawing names them
// (their name, their contact, their town, their email), with what they hold
// in their fields that show on the PDF, and what it is for, with the stamp
// of where a quote sent stands at the right when Settings stamps documents.
// A draft has none: it stands nowhere with the customer yet.
func (s *quoteSheet) parties() block {
	body := s.text(400, sizeText, inkText)
	c := s.q.Customer
	to := column{line(c.Name, s.text(700, sizeText, inkText))}
	for _, l := range append(nonEmpty(c.Contact, strings.Join(nonEmpty(c.City, c.Region), ", "), c.Email,
		s.customerNumber(c.TaxID)), s.fieldLines(s.q.CustomerFields)...) {
		to = append(to, line(l, body))
	}
	boxes := []box{s.labelled(s.w.t("quote.preparedFor"), to)}
	if t := s.q.Quote.Title; t != "" {
		pa := line(t, body)
		pa.white = preLine
		boxes = append(boxes, s.labelled(s.w.t("sheet.for"), column{pa}))
	}
	if st := s.q.Standing; st != "" && st != models.QuoteDraft {
		if m, ok := s.stamp(st); ok {
			boxes = append(boxes, stampBox(m))
		}
	}
	return s.partyRow(boxes)
}

// lines is the table of the quote's lines, as an invoice's is: what each is,
// under it its details, how many, at what rate, the rate of tax when
// Settings › Taxes prints it, and what it comes to; a line billed every
// month says so after its rate and its amount. A quote with lines of both
// kinds lists those billed once first, under a head saying so, and those
// billed every month after them, under theirs, each in the order typed.
func (s *quoteSheet) lines() lineTable {
	body := s.text(400, sizeText, inkText)
	details := s.text(400, sizeNote, inkMuted)
	amounts := s.figures(400, sizeText, inkText)
	cols := []col{{s.w.t("sheet.description"), wraps}, {s.w.t("sheet.qty"), figure}, {s.w.t("sheet.rate"), figure}}
	if s.q.ShowRates {
		cols = append(cols, col{s.w.t("sheet.tax"), figure})
	}
	cols = append(cols, col{s.w.t("sheet.amount"), figure})
	once, monthly := s.split()
	ordered := append(append([]models.QuoteLine{}, once...), monthly...)
	rows := make([][]column, len(ordered))
	for i, l := range ordered {
		description := column{line(l.Description, body)}
		if l.Details != "" {
			description = append(description, line(l.Details, details))
		}
		if n := s.billedFrom(l); n != "" {
			description = append(description, line(n, details))
		}
		qty := ""
		if l.Kind == models.LineItem {
			qty = quantity(l.Quantity)
		}
		cells := []string{qty, s.rateCell(l)}
		if s.q.ShowRates {
			cells = append(cells, s.taxCell(l))
		}
		cells = append(cells, s.perMonth(l, s.amount(l.Amount)))
		rows[i] = []column{description}
		for _, c := range cells {
			rows[i] = append(rows[i], column{line(c, amounts)})
		}
	}
	out := s.table(cols, rows)
	if len(monthly) > 0 {
		if len(once) > 0 {
			out.rows[0] = s.headed(s.w.t("quote.once"), out.rows[0])
		}
		out.rows[len(once)] = s.headed(s.w.t("quote.monthly"), out.rows[len(once)])
	}
	return out
}

// billedFrom is the note under l, a line of a quote approved, on when the
// subscription bills it, as the drawing's signed copy has it: "Monthly,
// from Jan 1, 2027" under a line billed every month, and under one billed
// once with the subscription, "Billed with the first invoice, Jan 1", or
// the next, for a subscription the quote grew; "" while the day is not
// known.
func (s *quoteSheet) billedFrom(l models.QuoteLine) string {
	st := s.q.Started
	switch {
	case st == nil:
		return ""
	case l.Monthly && st.MonthlyFrom != "":
		return s.w.t("quote.monthlyFrom", "day", utils.ShortDay(st.MonthlyFrom))
	case !l.Monthly && st.OnceOn != "" && s.q.Quote.OneTimeAs == models.QuoteOnceSubscription:
		key := "quote.billedNext"
		if st.Made {
			key = "quote.billedFirst"
		}
		return s.w.t(key, "day", utils.MonthDay(st.OnceOn))
	}
	return ""
}

// split is the quote's lines billed once and those billed every month, each
// in the order typed.
func (s *quoteSheet) split() (once, monthly []models.QuoteLine) {
	for _, l := range s.q.Lines {
		if l.Monthly {
			monthly = append(monthly, l)
		} else {
			once = append(once, l)
		}
	}
	return once, monthly
}

// headed is row with the head of the group it starts over it (.group), in
// the same block, so that a page never ends on a head with none of its lines
// under it: the head in the labels' type in the secondary text's ink, 16
// pixels below the row before and 10 above its hairline.
func (s *quoteSheet) headed(head string, row block) block {
	const padTop, padBottom = 16.0, 10.0
	var out block
	h := line(head, s.text(600, sizeLabel, inkMuted)).draw(&out.page, 0, padTop, s.width, false)
	out.rule(0, padTop+h+padBottom, s.width, 1, inkBorder)
	top := padTop + h + padBottom + 1
	out.place(&row.page, 0, top)
	out.height = top + row.height
	return out
}

// perMonth is amount as line l is billed: as it is for a line billed once,
// and with the month after it for one billed every month ("$65.00/mo").
func (s *quoteSheet) perMonth(l models.QuoteLine, amount string) string {
	if !l.Monthly {
		return amount
	}
	return s.w.t("quote.perMonth", "amount", amount)
}

// rateCell is what a line shows in the rate column: an item's price, a
// discount's percent ("10%"), or nothing for a discount of an amount, which
// says it in the amount alone.
func (s *quoteSheet) rateCell(l models.QuoteLine) string {
	if l.Kind != models.LineDiscount {
		return s.perMonth(l, s.amount(l.UnitPrice))
	}
	if l.DiscountPercent > 0 {
		return percent(l.DiscountPercent)
	}
	return ""
}

// taxCell is the rate a taxable item pays, every rate the customer pays
// together, whether it is billed once or every month; a line that is not
// taxable, or a quote for a customer who pays none, shows a dash.
func (s *quoteSheet) taxCell(l models.QuoteLine) string {
	rate := 0
	for _, x := range s.q.Taxes {
		rate += x.Rate
	}
	if l.Kind != models.LineItem || !l.Taxable || len(s.q.Taxes) == 0 {
		return s.w.t("sheet.nothing")
	}
	return percent(rate)
}

// totals are the quote's sums: the subtotal of the lines billed once; a line
// for each tax on them, on what it was charged on; what they come to, over a
// hairline and 8 pixels; what the lines billed every month come to before
// tax, when there are any; and the deposit approving it invoices, when it
// asks for one, under the total it is a share of.
func (s *quoteSheet) totals() block {
	q := s.q.Quote
	rows := []totalRow{s.mutedRow(s.w.t("sheet.subtotal"), s.amount(q.Subtotal))}
	for _, x := range s.taxes {
		if x.Base == 0 {
			continue
		}
		rows = append(rows, s.mutedRow(s.w.t("sheet.taxOn", "tax", s.w.tax(x), "base", s.amount(x.Base)), s.amount(x.Amount)))
	}
	rows = append(rows, totalRow{
		label: s.w.t("quote.total"), value: s.amount(q.Total),
		words: s.text(700, sizeText, inkText), figs: s.figures(700, sizeText, inkText), rule: 1, ruleInk: inkBorder, pad: 8,
	})
	if q.MonthlyTotal > 0 {
		rows = append(rows, s.mutedRow(s.w.t("quote.thenMonthly"), s.amount(q.MonthlyTotal)))
	}
	// The deposit is what approving asks for first, so it closes the
	// totals as an invoice's balance due does.
	if q.OneTimeAs == models.QuoteOnceDeposit && q.Deposit > 0 {
		rows = append(rows, s.dueRow(s.w.t("quote.deposit", "percent", strconv.Itoa(q.DepositPercent)),
			s.amount(q.Deposit)))
	}
	return s.sums(rows)
}
