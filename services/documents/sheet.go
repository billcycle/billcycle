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
	"strconv"
	"strings"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// An invoice is laid out here as the pages' sheet lays it out
// (InvoiceSheet.vue, _paper.scss), on a page as the drawing's PDF pads it
// (.bc-desk .bc-sheet), in CSS pixels. Each measure below is the
// stylesheet's; where CSS works a size out (a table's columns, a grid's
// tracks, where a row of boxes wraps), it is worked out as a browser works it
// out, so that the paper matches the screen.

// The page's margins, as the drawing pads its PDF's sheet: 56 pixels at the
// top and bottom, 60 at the sides.
const (
	marginY = 56.0
	marginX = 60.0
)

// page is what one page of a document draws, in pixels from its top left
// corner.
type page struct {
	texts  []textMark
	rules  []ruleMark
	stamps []stampMark
}

// textMark is a line of text: where its baseline starts, and how it is set.
type textMark struct {
	x, y float64
	text string
	st   style
}

// ruleMark is a filled rectangle: every border and rule of the sheet is one.
type ruleMark struct {
	x, y, w, h float64
	ink        color
}

// stampMark is the stamp pressed beside who an invoice is to: the box the
// screen lays the stamp out in, before it is turned; and either the brand
// kit's picture of it, centred on that box at artW by artH, or the word to
// set in the stamp's frame.
type stampMark struct {
	x, y, w, h float64
	art        []byte
	artW, artH float64
	word       string
	st         style
}

// place adds what from draws to p, moved right by x and down by y.
func (p *page) place(from *page, x, y float64) {
	for _, t := range from.texts {
		t.x, t.y = t.x+x, t.y+y
		p.texts = append(p.texts, t)
	}
	for _, r := range from.rules {
		r.x, r.y = r.x+x, r.y+y
		p.rules = append(p.rules, r)
	}
	for _, s := range from.stamps {
		s.x, s.y = s.x+x, s.y+y
		p.stamps = append(p.stamps, s)
	}
}

// rule adds a filled rectangle.
func (p *page) rule(x, y, w, h float64, ink color) {
	p.rules = append(p.rules, ruleMark{x: x, y: y, w: w, h: h, ink: ink})
}

// para is a paragraph: text set in a style, broken as white says to break
// it, each line lineHeight tall, with after pixels below it before whatever
// comes next.
type para struct {
	text       string
	st         style
	lineHeight float64
	white      whiteSpace
	after      float64
}

// line is a paragraph at the sheet's line height for its size.
func line(text string, st style) para {
	return para{text: text, st: st, lineHeight: st.size * leading}
}

// widest is how wide the paragraph is when none of its lines is broken.
func (pa para) widest() float64 {
	w := 0.0
	for _, l := range paragraphs(pa.text, pa.white) {
		w = max(w, pa.st.width(l))
	}
	return w
}

// narrowest is how narrow the paragraph can be: as wide as its widest word,
// as it is drawn at the end of a line.
func (pa para) narrowest() float64 {
	w := 0.0
	for _, p := range paragraphs(pa.text, pa.white) {
		for _, word := range pieces(p) {
			w = max(w, pa.st.width(shown(word)))
		}
	}
	return w
}

// draw sets the paragraph on p at x, y, broken to width, each line against
// the right of width when right is set, and says how far down it took the
// page, the space after it included.
func (pa para) draw(p *page, x, y, width float64, right bool) float64 {
	lines := pa.st.lines(pa.text, width, pa.white)
	for i, l := range lines {
		if l == "" {
			continue
		}
		lx := x
		if right {
			lx = x + width - pa.st.width(l)
		}
		p.texts = append(p.texts, textMark{x: lx, y: y + float64(i)*pa.lineHeight + pa.st.baseline(pa.lineHeight), text: l, st: pa.st})
	}
	return float64(len(lines))*pa.lineHeight + pa.after
}

// column is paragraphs one under another.
type column []para

// widest is how wide the column is when none of its lines is broken.
func (c column) widest() float64 {
	w := 0.0
	for _, pa := range c {
		w = max(w, pa.widest())
	}
	return w
}

// narrowest is how narrow the column can be: as wide as its widest word.
func (c column) narrowest() float64 {
	w := 0.0
	for _, pa := range c {
		w = max(w, pa.narrowest())
	}
	return w
}

// draw sets the column on p at x, y, width wide, against the left, and says
// how tall it came to.
func (c column) draw(p *page, x, y, width float64) float64 {
	h := 0.0
	for _, pa := range c {
		h += pa.draw(p, x, y+h, width, false)
	}
	return h
}

// block is a part of the sheet laid out on its own, in pixels from its own
// top left corner: what it draws, how tall it is, and the margin above it,
// which is dropped when the block starts a page, as a browser drops it at a
// page break.
type block struct {
	page
	height float64
	margin float64
}

// lineTable is the lines: their head, which every page they run onto
// repeats, and each row, which a page takes whole.
type lineTable struct {
	head block
	rows []block
}

// The sheet's type: its text is 14 pixels (0.875rem), each line one and a
// half times as tall as its size (Bootstrap's body line height); its labels
// are 12, its notes and a line's details 13, the business's name and the
// balance due 17, and the word Invoice 28.
const (
	sizeText    = 14.0
	sizeLabel   = 12.0
	sizeNote    = 13.0
	sizeLarge   = 17.0
	sizeHeading = 28.0
	leading     = 1.5
)

// border is how wide a CSS border of width w is drawn: Chrome rounds a
// border wider than a pixel down to a whole number of them, so the sheet's
// 1.5px rules (under the lines' heads, over the balance due) are drawn 1px
// wide on screen and in the drawing, and are here too.
func border(w float64) float64 {
	if w > 1 {
		return math.Floor(w)
	}
	return w
}

// sheet lays one invoice out, width wide: the page's width less its margins.
// It is a sent invoice, so it has what it said when it was sent (as) and its
// number (num).
type sheet struct {
	tf     *typefaces
	w      words
	lang   string
	inv    Invoice
	as     models.SentAs
	num    string
	opt    Options
	stamps map[string]art
	width  float64
}

// text is Inter at a weight and size, in an ink.
func (s *sheet) text(weight int, size float64, ink color) style {
	return style{face: s.tf.inter[weight], size: size, ink: ink}
}

// figures is Inter with tabular figures, as the sheet sets its amounts and
// the facts that stand in columns (font-variant-numeric: tabular-nums).
func (s *sheet) figures(weight int, size float64, ink color) style {
	return style{face: s.tf.tabular[weight], size: size, ink: ink}
}

// amount is an amount in minor units of the invoice's currency.
func (s *sheet) amount(minor int64) string { return utils.Money(minor, s.inv.Invoice.Currency) }

// day is a day as the business writes dates on what it sends.
func (s *sheet) day(d string) string { return utils.WriteDay(s.as.Business.DateFormat, d) }

func (s *sheet) voided() bool { return s.inv.Standing == models.InvoiceVoid }

// blocks are the sheet from the top: who it is from, with its facts; who it
// is to; then the lines; then the totals, the invoice's note, the notes on
// paying and asking, and the note at the foot of every invoice. The foot that
// ends each page is laid out apart, knowing its page (foot).
func (s *sheet) blocks() (before []block, lines lineTable, after []block) {
	before = []block{s.top(), s.parties()}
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

// top is the sheet's head (.bc-sheet-top): who it is from on the left, and on
// the right the word Invoice over its facts; then 22 pixels and a hairline.
// The two sit side by side when they fit, and otherwise, as a wrapping flex
// row puts them, the facts go under, 20 pixels down, at the left.
func (s *sheet) top() block {
	b := s.as.Business
	var from column
	if b.Name != "" {
		seller := line(b.Name, s.text(700, sizeLarge, inkText))
		seller.after = 2
		from = append(from, seller)
	}
	body := s.text(400, sizeText, inkText)
	for _, l := range []string{legalName(b), b.Address, s.taxID(b.TaxNumber), b.Email} {
		if l != "" {
			pa := line(l, body)
			pa.white = preLine
			from = append(from, pa)
		}
	}

	word := line(s.w.t("sheet.word"), s.text(700, sizeHeading, inkText))
	word.lineHeight = sizeHeading * 1.1
	word.st.spacing = -0.01 * sizeHeading
	label, value := s.text(400, sizeText, inkMuted), s.figures(400, sizeText, inkText)
	facts := [][2]string{
		{s.w.t("sheet.number"), s.num},
		{s.w.t("sheet.date"), s.day(s.inv.Invoice.IssuedOn)},
		{s.w.t("sheet.due"), s.day(s.inv.Invoice.DueOn)},
		{s.w.t("sheet.terms"), s.w.terms(s.inv.Invoice.TermsDays)},
	}
	labelsW, valuesW := 0.0, 0.0
	for _, f := range facts {
		labelsW, valuesW = max(labelsW, label.width(f[0])), max(valuesW, value.width(f[1]))
	}
	// The facts are a grid of two columns, each as wide as its widest, 16
	// pixels apart and 3 between rows, 10 under the word, at the right of the
	// heading, everything in it set against the right (text-align: right).
	const factsGap, factsRowGap, factsTop = 16.0, 3.0, 10.0
	factsW := labelsW + factsGap + valuesW
	headingW := max(word.widest(), factsW)
	var heading page
	y := word.draw(&heading, 0, 0, headingW, true) + factsTop
	gridX := headingW - factsW
	for i, f := range facts {
		if i > 0 {
			y += factsRowGap
		}
		line(f[0], label).draw(&heading, gridX, y, labelsW, true)
		y += line(f[1], value).draw(&heading, gridX+labelsW+factsGap, y, valuesW, true)
	}
	headingH := y

	const gapX, gapY, padding = 32.0, 20.0, 22.0
	var out block
	fromW := from.widest()
	var rowH float64
	if fromW+gapX+headingW <= s.width {
		fromH := from.draw(&out.page, 0, 0, fromW)
		out.place(&heading, s.width-headingW, 0)
		rowH = max(fromH, headingH)
	} else {
		fromH := from.draw(&out.page, 0, 0, min(fromW, s.width))
		out.place(&heading, 0, fromH+gapY)
		rowH = fromH + gapY + headingH
	}
	out.rule(0, rowH+padding, s.width, 1, inkBorder)
	out.height = rowH + padding + 1
	return out
}

// legalName is the business's legal name, when it is another than the name it
// goes by, which heads the sheet.
func legalName(b models.SentBusiness) string {
	if b.LegalName == b.Name {
		return ""
	}
	return b.LegalName
}

// taxID is a tax number as the sheet prints it, or nothing for none.
func (s *sheet) taxID(id string) string {
	if id == "" {
		return ""
	}
	return s.w.t("sheet.taxId", "id", id)
}

// box is one of the boxes of the parties' row: how wide it would be with
// nothing broken, how tall it comes to drawn width wide, and whether it is
// the stamp, which its margin sends to the right of its line.
type box struct {
	width float64
	draw  func(p *page, width float64) float64
	stamp bool
}

// parties are who the invoice is to and what it is for (.bc-sheet-parties),
// with the stamp of where it stands at the right: boxes 64 pixels apart in a
// row that wraps as a flex row wraps, 20 pixels between its lines, with 22
// pixels above and below.
func (s *sheet) parties() block {
	label := s.text(600, sizeLabel, inkMuted)
	body := s.text(400, sizeText, inkText)
	labelled := func(name string, lines column) box {
		head := line(name, label)
		head.after = 6
		c := append(column{head}, lines...)
		return box{width: c.widest(), draw: func(p *page, width float64) float64 { return c.draw(p, 0, 0, width) }}
	}
	c := s.as.Customer
	billTo := column{line(c.Name, s.text(700, sizeText, inkText))}
	for _, l := range s.billTo(c) {
		pa := line(l, body)
		pa.white = preLine
		billTo = append(billTo, pa)
	}
	boxes := []box{labelled(s.w.t("sheet.billTo"), billTo)}
	if t := s.inv.Invoice.Title; t != "" {
		pa := line(t, body)
		pa.white = preLine
		boxes = append(boxes, labelled(s.w.t("sheet.for"), column{pa}))
	}
	if st, ok := s.stamp(); ok {
		boxes = append(boxes, box{width: st.w, stamp: true, draw: func(p *page, _ float64) float64 {
			st.y = 2
			p.stamps = append(p.stamps, st)
			return 2 + st.h
		}})
	}

	const gapX, gapY, padding = 64.0, 20.0, 22.0
	var out block
	x, y, lineH := 0.0, padding, 0.0
	for i, bx := range boxes {
		w := min(bx.width, s.width)
		switch {
		case i == 0:
		case x+gapX+w > s.width:
			x, y, lineH = 0, y+lineH+gapY, 0
		default:
			x += gapX
		}
		if bx.stamp {
			x = s.width - w
		}
		var p page
		lineH = max(lineH, bx.draw(&p, w))
		out.place(&p, x, y)
		x += w
	}
	out.height = y + lineH + padding
	return out
}

// billTo is who the invoice is to, a line at a time, under their name: their
// contact, their address (the street, its second line, the town with its
// state and postcode, the country), their email, and their tax ID.
func (s *sheet) billTo(c models.SentCustomer) []string {
	place := strings.Join(nonEmpty(c.City, c.Region), ", ")
	return nonEmpty(
		c.Contact,
		c.AddressLine1,
		c.AddressLine2,
		strings.Join(nonEmpty(place, c.Postcode), " "),
		s.country(c.Country),
		c.Email,
		s.taxID(c.TaxID),
	)
}

// country is a country's name from its code, or nothing for none.
func (s *sheet) country(code string) string {
	if code == "" {
		return ""
	}
	return s.w.country(code)
}

// nonEmpty is the strings that say something.
func nonEmpty(ss ...string) []string {
	var out []string
	for _, x := range ss {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

// The stamp's measures (.bc-stamp), in ems of its 28 pixels (1.75rem): its
// frame, the space inside it to the word, the fine inner frame and how far in
// it sits, the corners, and the spacing of the letters. Its line is one em.
const (
	stampSize    = 28.0
	stampFrame   = 0.14
	stampTop     = 0.153
	stampRight   = 0.306
	stampBottom  = 0.124
	stampLeft    = 0.34
	stampSpacing = 0.04
)

// stamp is the stamp where the invoice stands, when Settings › Invoices &
// quotes stamps documents: due and overdue are the brand kit's own stamps,
// worn as the screen wears them, which say their word in English; void, and
// any state in another language, is the word drawn in the stamp's frame in
// the secondary text's ink, as the screen draws a state the kit has no stamp
// for. Its box is the one the screen lays the stamp out in.
func (s *sheet) stamp() (stampMark, bool) {
	if !s.opt.Stamps {
		return stampMark{}, false
	}
	word := s.w.t("statuses." + s.inv.Standing)
	if s.voided() {
		word = s.w.t("sheet.void")
	}
	st := style{face: s.tf.stamp, size: stampSize, spacing: stampSpacing * stampSize, ink: inkMuted}
	m := stampMark{word: strings.ToUpper(word), st: st}
	m.w = (2*stampFrame+stampLeft+stampRight)*stampSize + st.width(m.word)
	m.h = (2*stampFrame + stampTop + stampBottom + 1) * stampSize
	if s.lang == fallback {
		if a, ok := s.stamps[s.inv.Standing]; ok {
			m.art, m.artW, m.artH = a.png, a.w, a.h
		}
	}
	return m, true
}

// lines is the table of lines (.bc-lines): what each was, how many, at what
// rate, the rate of tax when Settings › Taxes prints it, and what it came to;
// its head over a rule in the text's ink, and a hairline under each row.
// Every cell is padded 10 pixels above and below and 16 at its left, but the
// first; the columns are as wide as a browser makes an automatic table's
// (autoColumns).
func (s *sheet) lines() lineTable {
	head := s.text(600, sizeLabel, inkMuted)
	headFigures := s.figures(600, sizeLabel, inkMuted)
	body := s.text(400, sizeText, inkText)
	details := s.text(400, sizeNote, inkMuted)
	amounts := s.figures(400, sizeText, inkText)
	showRates := s.as.ShowRates

	heads := []string{s.w.t("sheet.description"), s.w.t("sheet.qty"), s.w.t("sheet.rate")}
	if showRates {
		heads = append(heads, s.w.t("sheet.tax"))
	}
	heads = append(heads, s.w.t("sheet.amount"))

	descriptions := make([]column, len(s.inv.Lines))
	cells := make([][]string, len(s.inv.Lines))
	for i, l := range s.inv.Lines {
		descriptions[i] = column{line(l.Description, body)}
		if l.Details != "" {
			descriptions[i] = append(descriptions[i], line(l.Details, details))
		}
		qty := ""
		if l.Kind == models.LineItem {
			qty = quantity(l.Quantity)
		}
		row := []string{qty, s.rateCell(l)}
		if showRates {
			row = append(row, s.taxCell(l))
		}
		cells[i] = append(row, s.amount(l.Amount))
	}

	const padY, padX = 10.0, 16.0
	n := len(heads)
	mins, maxs := make([]float64, n), make([]float64, n)
	mins[0] = line(heads[0], head).narrowest()
	maxs[0] = head.width(heads[0])
	for _, d := range descriptions {
		mins[0], maxs[0] = max(mins[0], d.narrowest()), max(maxs[0], d.widest())
	}
	for c := 1; c < n; c++ {
		w := headFigures.width(heads[c])
		for _, row := range cells {
			w = max(w, amounts.width(row[c-1]))
		}
		mins[c], maxs[c] = w+padX, w+padX
	}
	widths := autoColumns(mins, maxs, s.width)
	lefts := make([]float64, n)
	for c := 1; c < n; c++ {
		lefts[c] = lefts[c-1] + widths[c-1]
	}

	var out lineTable
	headH := line("", head).lineHeight
	line(heads[0], head).draw(&out.head.page, 0, padY, widths[0], false)
	for c := 1; c < n; c++ {
		line(heads[c], headFigures).draw(&out.head.page, lefts[c]+padX, padY, widths[c]-padX, true)
	}
	under := border(1.5)
	out.head.rule(0, padY+headH+padY, s.width, under, inkText)
	out.head.height = padY + headH + padY + under
	for i, d := range descriptions {
		var row block
		h := d.draw(&row.page, 0, padY, widths[0])
		for c := 1; c < n; c++ {
			h = max(h, line(cells[i][c-1], amounts).draw(&row.page, lefts[c]+padX, padY, widths[c]-padX, true))
		}
		row.rule(0, padY+h+padY, s.width, 1, inkBorder)
		row.height = padY + h + padY + 1
		out.rows = append(out.rows, row)
	}
	return out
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

// autoColumns are the widths a browser gives the columns of a table width
// wide that sets none itself (table-layout: auto), from how narrow each can
// be (its widest word) and how wide it would be with nothing broken: with
// room for every column at its widest, each grows by the room to spare in
// proportion to that width; with less, each starts at its narrowest and the
// room there is goes to those that would be wider, in proportion to how
// much; with not even that, each is as narrow as it can be.
func autoColumns(mins, maxs []float64, width float64) []float64 {
	sumMin, sumMax := 0.0, 0.0
	for i := range mins {
		sumMin, sumMax = sumMin+mins[i], sumMax+maxs[i]
	}
	out := make([]float64, len(mins))
	for i := range out {
		switch {
		case width >= sumMax && sumMax > 0:
			out[i] = maxs[i] + (width-sumMax)*maxs[i]/sumMax
		case width > sumMin && sumMax > sumMin:
			out[i] = mins[i] + (width-sumMin)*(maxs[i]-mins[i])/(sumMax-sumMin)
		default:
			out[i] = mins[i]
		}
	}
	return out
}

// totalRow is a row of the totals: its words and amount, how they are set,
// and the rule over it (none, a hairline, or one in the text's ink) and the
// space between the rule and the words.
type totalRow struct {
	label, value string
	words, figs  style
	rule         float64
	ruleInk      color
	pad          float64
}

// totals are the sums under the lines (.bc-totals), 340 pixels wide against
// the right, 18 below the lines: the subtotal; a line for each tax, on what it
// was charged on; the total, over a hairline and 8 pixels; and the balance
// due, or on a void invoice the balance, which is nothing, 17 pixels tall over
// a rule in the text's ink and 10 pixels. The amounts stand in a column as
// wide as the widest of them; the words take the rest, 24 pixels from them,
// and break when they must. Rows are 6 pixels apart.
func (s *sheet) totals() block {
	const width, gap, rowGap = 340.0, 24.0, 6.0
	muted, figs := s.text(400, sizeText, inkMuted), s.figures(400, sizeText, inkText)
	rows := []totalRow{{label: s.w.t("sheet.subtotal"), value: s.amount(s.inv.Invoice.Subtotal), words: muted, figs: figs}}
	for _, x := range s.inv.Taxes {
		if x.Base == 0 {
			continue
		}
		rows = append(rows, totalRow{
			label: s.w.t("sheet.taxOn", "tax", s.w.tax(x), "base", s.amount(x.Base)), value: s.amount(x.Amount),
			words: muted, figs: figs,
		})
	}
	rows = append(rows, totalRow{
		label: s.w.t("sheet.total"), value: s.amount(s.inv.Invoice.Total),
		words: s.text(700, sizeText, inkText), figs: s.figures(700, sizeText, inkText), rule: 1, ruleInk: inkBorder, pad: 8,
	})
	due := totalRow{
		label: s.w.t("sheet.balanceDue"), value: s.amount(s.inv.Invoice.Total),
		words: s.text(700, sizeLarge, inkText), figs: s.figures(700, sizeLarge, inkText), rule: border(1.5), ruleInk: inkText, pad: 10,
	}
	if s.voided() {
		due.label, due.value = s.w.t("sheet.balance"), s.amount(0)
	}
	rows = append(rows, due)

	valuesW := 0.0
	for _, r := range rows {
		valuesW = max(valuesW, r.figs.width(r.value))
	}
	labelsW := max(width-gap-valuesW, 0)
	out := block{margin: 18}
	x, y := s.width-width, 0.0
	for i, r := range rows {
		if i > 0 {
			y += rowGap
		}
		if r.rule > 0 {
			out.rule(x, y, labelsW, r.rule, r.ruleInk)
			out.rule(x+labelsW+gap, y, valuesW, r.rule, r.ruleInk)
		}
		top := y + r.rule + r.pad
		h := line(r.label, r.words).draw(&out.page, x, top, labelsW, false)
		h = max(h, line(r.value, r.figs).draw(&out.page, x+labelsW+gap, top, valuesW, true))
		y = top + h
	}
	out.height = y
	return out
}

// message is a note the invoice prints across the sheet (.bc-sheet-message),
// 18 pixels below what comes before: the invoice's own under its totals, and
// the one Settings puts at the foot of every invoice. Its paragraphs are kept
// as typed, and a word too long for the line is broken.
func (s *sheet) message(text string) block {
	pa := line(text, s.text(400, sizeText, inkText))
	pa.white = preLine
	out := block{margin: 18}
	out.height = pa.draw(&out.page, 0, 0, s.width, false)
	return out
}

// notes are the sheet's notes (.bc-sheet-notes), under a hairline 28 pixels
// below what comes before them and 20 above them: how to pay by check while
// the business has an address to send one to, or on a void invoice that
// nothing is owed; whom to ask; and the invoice's terms. Each is a heading
// over its words, in tracks of at least 240 pixels, 32 apart, as many as fit
// and no more than there are notes; rows are 18 pixels apart.
func (s *sheet) notes() block {
	b := s.as.Business
	type note struct{ head, text string }
	var notes []note
	switch {
	case s.voided():
		notes = append(notes, note{s.w.t("sheet.void"), s.w.t("sheet.voidNote")})
	case b.Address != "":
		name := b.LegalName
		if name == "" {
			name = b.Name
		}
		notes = append(notes, note{s.w.t("sheet.paying"), s.w.t("sheet.byCheck", "name", name)})
	}
	if q := strings.Join(nonEmpty(b.Email, b.Phone), " · "); q != "" {
		notes = append(notes, note{s.w.t("sheet.questions"), q})
	}
	if t := s.inv.Invoice.TermsText; t != "" {
		notes = append(notes, note{s.w.t("sheet.terms"), t})
	}

	const minTrack, gapX, gapY, padding = 240.0, 32.0, 18.0, 20.0
	out := block{margin: 28}
	out.rule(0, 0, s.width, 1, inkBorder)
	cols := min(len(notes), max(1, int((s.width+gapX)/(minTrack+gapX))))
	y := 1 + padding
	for row := 0; row*cols < len(notes); row++ {
		if row > 0 {
			y += gapY
		}
		track := (s.width - gapX*float64(cols-1)) / float64(cols)
		rowH := 0.0
		for c := 0; c < cols && row*cols+c < len(notes); c++ {
			n := notes[row*cols+c]
			head := line(n.head, s.text(600, sizeLabel, inkText))
			head.after = 4
			h := column{head, line(n.text, s.text(400, sizeNote, inkMuted))}.draw(&out.page, float64(c)*(track+gapX), y, track)
			rowH = max(rowH, h)
		}
		y += rowH
	}
	out.height = y
	return out
}

// foot ends each page (.bc-sheet-foot), 24 pixels under its last block: a
// hairline, and 16 pixels below it who the invoice is from, its number, and
// which page of how many this is.
func (s *sheet) foot(n, of int) block {
	const padding = 16.0
	out := block{margin: 24}
	out.rule(0, 0, s.width, 1, inkBorder)
	pa := line(s.w.t("sheet.foot", "seller", s.as.Business.Name, "number", s.num,
		"page", strconv.Itoa(n), "pages", strconv.Itoa(of)), s.text(400, sizeLabel, inkMuted))
	out.height = 1 + padding + pa.draw(&out.page, 0, 1+padding, s.width, false)
	return out
}
