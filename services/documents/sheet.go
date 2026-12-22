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
	"image/png"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/utils"
)

// A document is laid out here as the pages' sheet lays one out
// (InvoiceSheet.vue, _paper.scss), on a page as the drawing's PDF pads it
// (.bc-desk .bc-sheet), in CSS pixels. Each measure below is the
// stylesheet's; where CSS works a size out (a table's columns, a grid's
// tracks, where a row of boxes wraps), it is worked out as a browser works it
// out, so that the paper matches the screen. Every document is drawn in the
// same parts (doc), as the drawing draws every one in the sheet's: each says
// what goes in them (invoice.go).

// The page's margins, as the drawing pads its PDF's sheet: 56 pixels at the
// top and bottom, 60 at the sides.
const (
	marginY = 56.0
	marginX = 60.0
)

// page is what one page of a document draws, in pixels from its top left
// corner.
type page struct {
	texts    []textMark
	rules    []ruleMark
	frames   []frameMark
	stamps   []stampMark
	pictures []pictureMark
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

// frameMark is a border with rounded corners, a pixel wide: a box's outline,
// as a statement draws its ages in one.
type frameMark struct {
	x, y, w, h, radius float64
	ink                color
}

// stampMark is the stamp pressed beside who an invoice is to: the box the
// screen lays the stamp out in, before it is turned; and either the brand
// kit's picture of it, centred on that box at artW by artH, or the word to
// set in the stamp's frame, its baseline base below the box's top.
type stampMark struct {
	x, y, w, h float64
	art        []byte
	artW, artH float64
	word       string
	base       float64
	st         style
}

// pictureMark is a picture: a PNG drawn to fill a box, which opens link when
// it is pressed, unless link is "".
type pictureMark struct {
	x, y, w, h float64
	png        []byte
	link       string
}

// pictureOf is b, a PNG, with its size in pixels, and whether it is one: a
// document draws what it cannot read as a PNG not at all.
func pictureOf(b []byte) (pictureMark, bool) {
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return pictureMark{}, false
	}
	return pictureMark{w: float64(c.Width), h: float64(c.Height), png: b}, true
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
	for _, f := range from.frames {
		f.x, f.y = f.x+x, f.y+y
		p.frames = append(p.frames, f)
	}
	for _, s := range from.stamps {
		s.x, s.y = s.x+x, s.y+y
		p.stamps = append(p.stamps, s)
	}
	for _, m := range from.pictures {
		m.x, m.y = m.x+x, m.y+y
		p.pictures = append(p.pictures, m)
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

// doc is what every document is laid out with, whatever it is: the faces,
// the words of its language and that language, who it is from, the currency
// its amounts are in, the options it is drawn with, the brand kit's stamps,
// and how wide it is: the page's width less its margins. Each document is
// drawn in the same parts, as the drawing's are, so that every one looks like
// one family: its head (top), its parties (partyRow), a table of lines
// (table), its totals (sums), its notes, and the foot of each page.
type doc struct {
	tf       *typefaces
	w        words
	lang     string
	business models.SentBusiness
	// online is how what the document asks for could be paid online, nil
	// while it could not be (paying).
	online   *models.SentPaying
	currency string
	opt      Options
	stamps   map[string]art
	width    float64
	// taxes are what the document charges, whose numbers its head prints
	// under the business's address (taxNumbers).
	taxes []models.InvoiceTax
}

// text is Inter at a weight and size, in an ink.
func (d *doc) text(weight int, size float64, ink color) style {
	return style{face: d.tf.inter[weight], size: size, ink: ink}
}

// figures is Inter with tabular figures, as the sheet sets its amounts and
// the facts that stand in columns (font-variant-numeric: tabular-nums).
func (d *doc) figures(weight int, size float64, ink color) style {
	return style{face: d.tf.tabular[weight], size: size, ink: ink}
}

// amount is an amount in minor units of the document's currency.
func (d *doc) amount(minor int64) string { return d.w.locale.Money(minor, d.currency) }

// day is a day as the document's language writes one with its year, and in
// English as the business writes dates on what it sends.
func (d *doc) day(s string) string { return d.w.locale.Day(d.business.DateFormat, s) }

// longDay is a day written out in full, as a note on a document says it:
// "December 18, 2026".
func (d *doc) longDay(s string) string { return d.w.locale.FullDay(s) }

// shortDay is day as the facts and the lines of a document of the day of write
// one: as its days are written, but without the year when it is that year
// ("Nov 1 to Dec 6", as drawn). A day of another year, or a date English
// writes in figures, keeps its year.
func (d *doc) shortDay(day, of string) string {
	on, err := time.Parse(time.DateOnly, day)
	if err != nil || day[:4] != of[:4] {
		return d.day(day)
	}
	if d.w.locale != fallback {
		return d.w.locale.MonthDay(day)
	}
	switch d.business.DateFormat {
	case "numeric", "iso":
		return d.day(day)
	case "day_month_year":
		return on.Format("2 Jan")
	}
	return on.Format("Jan 2")
}

// fieldValue is what one of the business's own fields held as a document
// prints it, as the pages' sheets print it (fieldWords): a date as the
// business writes its days, a number with every digit typed, yes or no in
// words, several choices joined by commas, and anything else as it was typed.
func (d *doc) fieldValue(f models.SentField) string {
	switch f.Kind {
	case models.FieldNumber:
		return d.w.locale.Typed(f.Value)
	case models.FieldDate:
		return d.day(f.Value)
	case models.FieldYesNo:
		if f.Value == models.FieldYes {
			return d.w.t("customFields.yes")
		}
		return d.w.t("customFields.no")
	case models.FieldSeveralOf:
		return d.w.commas(models.FieldChoices(f.Kind, f.Value))
	}
	return f.Value
}

// fieldFacts are the facts a document's own fields add after its own, each
// by its name, of fs those that show on the PDF, in the list's order. A field
// shown only in the portal, or kept for staff, is not printed: Settings ›
// Custom fields says where each shows.
func (d *doc) fieldFacts(fs []models.SentField) [][2]string {
	var out [][2]string
	for _, f := range fs {
		if f.OnPDF {
			out = append(out, [2]string{f.Name, d.fieldValue(f)})
		}
	}
	return out
}

// fieldLines are the lines a customer's fields add under who a document is
// to, "PO required: Yes", of fs those that show on the PDF.
func (d *doc) fieldLines(fs []models.SentField) []string {
	var out []string
	for _, f := range fs {
		if f.OnPDF {
			out = append(out, d.w.t("customFields.line", "name", f.Name, "value", d.fieldValue(f)))
		}
	}
	return out
}

// The logo heads who a document is from 30 pixels tall, as wide as that
// makes it but no wider than 320, with 12 pixels under it (.bc-sheet-from
// .bc-logo svg and .bc-sheet-logo img, each a flex box of its own, so that
// no line of text adds to its height).
const logoHeight, logoWidest, logoGap = 30.0, 320.0, 12.0

// logo is the logo the document heads with (Options.Logo), in its box at the
// top left of who it is from: as wide as it is drawn 30 pixels tall, or
// drawn into a box 320 wide, its shape kept, against the box's left and
// centred down it (object-fit: contain); false for none.
func (d *doc) logo() (pictureMark, bool) {
	m, ok := pictureOf(d.opt.Logo)
	if !ok {
		return pictureMark{}, false
	}
	w := logoHeight * m.w / m.h
	if w <= logoWidest {
		m.w, m.h = w, logoHeight
		return m, true
	}
	h := logoWidest * m.h / m.w
	m.y, m.w, m.h = (logoHeight-h)/2, logoWidest, h
	return m, true
}

// top is a document's head (.bc-sheet-top): who it is from on the left,
// under the logo it heads with, and on the right its word (Invoice,
// Statement) over its facts, each a label and a value; then 22 pixels and a
// hairline.
// The two sit side by side when they fit, and otherwise, as a wrapping flex
// row puts them, the facts go under, 20 pixels down, at the left.
func (d *doc) top(word string, facts [][2]string) block {
	b := d.business
	var from column
	if b.Name != "" {
		seller := line(b.Name, d.text(700, sizeLarge, inkText))
		seller.after = 2
		from = append(from, seller)
	}
	body := d.text(400, sizeText, inkText)
	for _, l := range slices.Concat([]string{legalName(b), b.Address}, d.taxNumbers(), []string{b.Email}) {
		if l != "" {
			pa := line(l, body)
			pa.white = preLine
			from = append(from, pa)
		}
	}

	title := line(word, d.text(700, sizeHeading, inkText))
	title.lineHeight = sizeHeading * 1.1
	title.st.spacing = -0.01 * sizeHeading
	label, value := d.text(400, sizeText, inkMuted), d.figures(400, sizeText, inkText)
	labels, values := make(column, len(facts)), make(column, len(facts))
	for i, f := range facts {
		labels[i], values[i] = line(f[0], label), line(f[1], value)
	}
	// The facts are a grid of two columns, each as wide as its widest, 16
	// pixels apart and 3 between rows, 10 under the word, at the right of the
	// heading, everything in it set against the right (text-align: right).
	// Facts too wide for the page, as a long value in one of the business's
	// own fields can make them, are as wide as the page, shared between the
	// columns as a browser shares a grid's (gridColumns), each fact's lines
	// broken there and its row as tall as the taller of the two.
	const factsGap, factsRowGap, factsTop = 16.0, 3.0, 10.0
	labelsW, valuesW := labels.widest(), values.widest()
	if labelsW+factsGap+valuesW > d.width {
		ws := gridColumns([]float64{labels.narrowest(), values.narrowest()}, []float64{labelsW, valuesW},
			d.width-factsGap)
		labelsW, valuesW = ws[0], ws[1]
	}
	factsW := labelsW + factsGap + valuesW
	headingW := max(title.widest(), factsW)
	var heading page
	y := title.draw(&heading, 0, 0, headingW, true) + factsTop
	gridX := headingW - factsW
	for i := range facts {
		if i > 0 {
			y += factsRowGap
		}
		y += max(labels[i].draw(&heading, gridX, y, labelsW, true),
			values[i].draw(&heading, gridX+labelsW+factsGap, y, valuesW, true))
	}
	headingH := y

	const gapX, gapY, padding = 32.0, 20.0, 22.0
	var out block
	logo, headed := d.logo()
	var under float64
	if headed {
		out.pictures = append(out.pictures, logo)
		under = logoHeight + logoGap
	}
	fromW := max(from.widest(), logo.w)
	var rowH float64
	if fromW+gapX+headingW <= d.width {
		fromH := under + from.draw(&out.page, 0, under, fromW)
		out.place(&heading, d.width-headingW, 0)
		rowH = max(fromH, headingH)
	} else {
		fromH := under + from.draw(&out.page, 0, under, min(fromW, d.width))
		out.place(&heading, 0, fromH+gapY)
		rowH = fromH + gapY + headingH
	}
	out.rule(0, rowH+padding, d.width, 1, inkBorder)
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

// taxNumbers are the business's tax numbers, a line each: its Tax ID, then the
// number it collects each tax the document charges under, by the tax's name,
// as an invoice that charges VAT or GST has to say. A number that is both is
// said once, by the tax's name.
func (d *doc) taxNumbers() []string {
	plain := func(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), "")) }
	own := d.business.TaxNumber
	var lines []string
	for _, x := range d.taxes {
		if x.Registration == "" || x.Base == 0 {
			continue
		}
		if plain(x.Registration) == plain(own) {
			own = ""
		}
		lines = append(lines, d.w.t("sheet.taxNumber", "name", x.Name, "number", x.Registration))
	}
	return append([]string{d.taxID(own)}, lines...)
}

// reversed are the names of the taxes the customer accounts for themselves, of
// those the document has on anything: "VAT".
func (d *doc) reversed() []string {
	var names []string
	for _, x := range d.taxes {
		if x.Kind == "reverse" && x.Base != 0 {
			names = append(names, x.Name)
		}
	}
	return names
}

// customerNumber is the customer's Tax ID by the name of a tax they account for
// themselves, which a document that leaves it to them has to say, and nothing
// when it has none: "VAT number FR12345678901".
func (d *doc) customerNumber(id string) string {
	names := d.reversed()
	if len(names) == 0 || id == "" {
		return ""
	}
	return d.w.t("sheet.taxNumber", "name", names[0], "number", id)
}

// reverse is the note that the customer accounts for a tax, in the words the
// law asks an invoice that leaves it to them to say.
func (d *doc) reverse() (note, bool) {
	names := d.reversed()
	if len(names) == 0 {
		return note{}, false
	}
	return note{d.w.t("sheet.reverse"), d.w.t("sheet.reverseNote", "tax", d.w.and(names))}, true
}

// taxID is a tax number as a document prints it, or nothing for none.
func (d *doc) taxID(id string) string {
	if id == "" {
		return ""
	}
	return d.w.t("sheet.taxId", "id", id)
}

// box is one of the boxes of the parties' row: how wide it would be with
// nothing broken, how tall it comes to drawn width wide, and whether it is
// the stamp, which its margin sends to the right of its line.
type box struct {
	width float64
	draw  func(p *page, width float64) float64
	stamp bool
}

// labelled is a box of the parties' row: its label, 6 pixels over its lines.
func (d *doc) labelled(name string, lines column) box {
	head := line(name, d.text(600, sizeLabel, inkMuted))
	head.after = 6
	c := append(column{head}, lines...)
	return box{width: c.widest(), draw: func(p *page, width float64) float64 { return c.draw(p, 0, 0, width) }}
}

// stampBox is the stamp as the box at the end of the parties' row, set 2
// pixels down, as its margin sets it on the screen.
func stampBox(st stampMark) box {
	return box{width: st.w, stamp: true, draw: func(p *page, _ float64) float64 {
		st.y = 2
		p.stamps = append(p.stamps, st)
		return 2 + st.h
	}}
}

// partyRow is a document's parties (.bc-sheet-parties): boxes 64 pixels apart
// in a row that wraps as a flex row wraps, 20 pixels between its lines, with
// 22 pixels above and below, and the stamp, when there is one, at the right.
func (d *doc) partyRow(boxes []box) block {
	const gapX, gapY, padding = 64.0, 20.0, 22.0
	var out block
	x, y, lineH := 0.0, padding, 0.0
	for i, bx := range boxes {
		w := min(bx.width, d.width)
		switch {
		case i == 0:
		case x+gapX+w > d.width:
			x, y, lineH = 0, y+lineH+gapY, 0
		default:
			x += gapX
		}
		if bx.stamp {
			x = d.width - w
		}
		var p page
		lineH = max(lineH, bx.draw(&p, w))
		out.place(&p, x, y)
		x += w
	}
	out.height = y + lineH + padding
	return out
}

// country is a country's name from its code, or nothing for none.
func (d *doc) country(code string) string {
	if code == "" {
		return ""
	}
	return d.w.country(code)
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

// stamp is the stamp of where a document stands (an invoice due, overdue,
// paid or void, a credit note, or a quote sent), when Settings › Invoices &
// quotes stamps documents: due, overdue and paid, and a quote pending,
// approved or declined, are the brand kit's own stamps, worn as the screen
// wears them, which say their word in English; void, a quote that ran out,
// and any state in another language, is the word drawn in the stamp's frame
// in the secondary text's ink, as the screen draws a state the kit has no
// stamp for, but for a credit note still open, which the screen draws in the
// accent's, as the drawing stamps it. Its box is the one the screen lays the
// stamp out in, made taller when the word reaches further than English's
// (fitStamp).
func (d *doc) stamp(standing string) (stampMark, bool) {
	word := "statuses." + standing
	if standing == models.InvoiceVoid {
		word = "sheet.void"
	}
	return d.stampSaying(standing, word)
}

// stampSaying is the stamp of a standing with a word of its own in place of
// the standing's. The standings' words are said of an invoice, and many
// languages have another form of them for a receipt ("Pagada" and "Pagado" in
// Spanish) or for the balance of a statement.
func (d *doc) stampSaying(standing, key string) (stampMark, bool) {
	if !d.opt.Stamps {
		return stampMark{}, false
	}
	word := d.w.t(key)
	st := style{face: d.tf.stamp, size: stampSize, spacing: stampSpacing * stampSize, ink: inkMuted}
	if standing == models.CreditNoteOpen {
		st.ink = inkAccent
	}
	m := stampMark{word: strings.ToUpper(word)}
	m.h, m.base, st.size = fitStamp(st, m.word)
	m.st = st
	m.w = (2*stampFrame+stampLeft+stampRight)*stampSize + st.width(m.word)
	if d.lang == fallback {
		if a, ok := d.stamps[standing]; ok {
			m.art, m.artW, m.artH = a.png, a.w, a.h
		}
	}
	return m, true
}

// fitStamp is how a stamp of word, in st at the stamp's size, is set: the
// height of its box, how far below the box's top the word's baseline falls,
// and the size of the word. A word stands as tall as English's capitals do:
// one in Chinese characters, kana or Hangul, which are taller for their size
// than Big Shoulders' capitals, is set smaller to stand as tall. The frame is
// English's, made taller by whatever the word reaches beyond the band the
// capitals stand in, an accent over one or a tail under one, and the word
// stands in the middle of it.
func fitStamp(st style, word string) (height, base, size float64) {
	plain := style{face: st.face, size: st.size}
	capital, _ := plain.extent("H")
	above, below := plain.extent(word)
	size = st.size
	if ideographic(word) && above+below > capital {
		k := capital / (above + below)
		size, above, below = size*k, above*k, below*k
	}
	// Round letters dip a pixel or so past the capitals' lines, as they are
	// drawn to; only what reaches further makes the frame taller.
	extra := max(0, above+below-capital-1)
	height = (2*stampFrame+stampTop+stampBottom+1)*st.size + extra
	// The baseline English's capitals stand on, inside the frame.
	on := (stampFrame+stampTop)*st.size + plain.baseline(st.size)
	return height, on - capital/2 + extra/2 + (above-below)/2, size
}

// ideographic reports whether s has a Chinese character, a kana or a Hangul
// syllable in it.
func ideographic(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
	})
}

// colKind is how a column of a table of lines is set: as text that wraps (a
// description), as text held on one line (a date), or as an amount, in
// tabular figures against the right.
type colKind int

const (
	wraps colKind = iota
	oneLine
	figure
)

// col is a column of a table of lines: its head, and how it is set.
type col struct {
	head string
	kind colKind
}

// table is a table of lines (.bc-lines): its head over a rule in the text's
// ink, and a hairline under each row, whose every cell is a column of
// paragraphs. Every cell is padded 10 pixels above and below and 16 at its
// left, but the first; the columns are as wide as a browser makes an
// automatic table's (autoColumns): one that wraps as narrow as its widest
// word and as wide as its longest line, and one held on a line, or of
// amounts, as wide as its widest.
func (d *doc) table(cols []col, rows [][]column) lineTable {
	head := d.text(600, sizeLabel, inkMuted)
	const padY, padX = 10.0, 16.0
	n := len(cols)
	heads := make([]para, n)
	mins, maxs := make([]float64, n), make([]float64, n)
	for c, k := range cols {
		heads[c] = line(k.head, head)
		if k.kind == figure {
			heads[c].st = d.figures(600, sizeLabel, inkMuted)
		}
		mins[c], maxs[c] = heads[c].narrowest(), heads[c].widest()
		if k.kind != wraps {
			mins[c] = maxs[c]
		}
		for _, r := range rows {
			if k.kind == wraps {
				mins[c] = max(mins[c], r[c].narrowest())
			} else {
				mins[c] = max(mins[c], r[c].widest())
			}
			maxs[c] = max(maxs[c], r[c].widest())
		}
		if c > 0 {
			mins[c], maxs[c] = mins[c]+padX, maxs[c]+padX
		}
	}
	widths := autoColumns(mins, maxs, d.width)
	lefts := make([]float64, n)
	for c := 1; c < n; c++ {
		lefts[c] = lefts[c-1] + widths[c-1]
	}
	// cell is where a cell's paragraphs go: right of its padding.
	cell := func(c int) (x, width float64) {
		if c == 0 {
			return 0, widths[0]
		}
		return lefts[c] + padX, widths[c] - padX
	}

	var out lineTable
	headH := line("", head).lineHeight
	for c, k := range cols {
		x, width := cell(c)
		heads[c].draw(&out.head.page, x, padY, width, k.kind == figure)
	}
	under := border(1.5)
	out.head.rule(0, padY+headH+padY, d.width, under, inkText)
	out.head.height = padY + headH + padY + under
	for _, r := range rows {
		var row block
		h := 0.0
		for c, k := range cols {
			x, width := cell(c)
			cellH := 0.0
			for _, pa := range r[c] {
				cellH += pa.draw(&row.page, x, padY+cellH, width, k.kind == figure)
			}
			h = max(h, cellH)
		}
		row.rule(0, padY+h+padY, d.width, 1, inkBorder)
		row.height = padY + h + padY + 1
		out.rows = append(out.rows, row)
	}
	return out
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

// gridColumns are the widths a browser gives a grid's auto columns, width
// wide between them, when they would be wider with nothing broken (mins and
// maxs as for autoColumns): each starts as narrow as it can be, and the room
// left is shared among them equally, a column that reaches its widest
// growing no more and leaving its share to the others. Columns that cannot
// be as narrow as that share width in proportion to how narrow each can be,
// and break their words where they must, as a document's lines do, rather
// than run off the page.
func gridColumns(mins, maxs []float64, width float64) []float64 {
	out := slices.Clone(mins)
	room := width
	for _, m := range mins {
		room -= m
	}
	if room < 0 {
		for i := range out {
			out[i] = width * mins[i] / (width - room)
		}
		return out
	}
	// Each round either gives away the room left or takes a column to its
	// widest, so there are at most as many rounds as columns.
	for range out {
		var growing []int
		for i := range out {
			if out[i] < maxs[i] {
				growing = append(growing, i)
			}
		}
		if room <= 0 || len(growing) == 0 {
			break
		}
		share := room / float64(len(growing))
		for _, i := range growing {
			share = min(share, maxs[i]-out[i])
		}
		for _, i := range growing {
			out[i] += share
		}
		room -= share * float64(len(growing))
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

// mutedRow is a row of the totals in the secondary text's ink: a subtotal, a
// tax, an opening balance.
func (d *doc) mutedRow(label, value string) totalRow {
	return totalRow{label: label, value: value, words: d.text(400, sizeText, inkMuted), figs: d.figures(400, sizeText, inkText)}
}

// dueRow is the totals' last row: what is owed, 17 pixels tall over a rule
// in the text's ink and 10 pixels.
func (d *doc) dueRow(label, value string) totalRow {
	return totalRow{
		label: label, value: value, words: d.text(700, sizeLarge, inkText), figs: d.figures(700, sizeLarge, inkText),
		rule: border(1.5), ruleInk: inkText, pad: 10,
	}
}

// sums are the totals under a table of lines (.bc-totals), 340 pixels wide
// against the right, 18 below the lines. The amounts stand in a column as
// wide as the widest of them; the words take the rest, 24 pixels from them,
// and break when they must. Rows are 6 pixels apart, a row's rule, when it
// has one, over both.
func (d *doc) sums(rows []totalRow) block {
	const width, gap, rowGap = 340.0, 24.0, 6.0
	valuesW := 0.0
	for _, r := range rows {
		valuesW = max(valuesW, r.figs.width(r.value))
	}
	labelsW := max(width-gap-valuesW, 0)
	out := block{margin: 18}
	x, y := d.width-width, 0.0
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

// message is a note a document prints across the sheet (.bc-sheet-message),
// 18 pixels below what comes before: an invoice's own under its totals, and
// the one Settings puts at the foot of every invoice. Its paragraphs are kept
// as typed, and a word too long for the line is broken.
func (d *doc) message(text string) block {
	pa := line(text, d.text(400, sizeText, inkText))
	pa.white = preLine
	out := block{margin: 18}
	out.height = pa.draw(&out.page, 0, 0, d.width, false)
	return out
}

// note is one of a document's notes: its heading and what it says.
type note struct{ head, text string }

// paying is the note on how to pay: online, at the portal's address, by each
// way it could be paid when the document was drawn (an invoice's when it was
// sent), a card's fee said, and PayPal's, and a bank account's none beside
// either ("Pay online at billing.fjord.example: card (a 3% processing fee is
// added), PayPal (a 3.5% fee) or bank account (no fee)."); then by check,
// while the business has an address to send one to, and staff did not turn
// that off for the invoice (models.SentPaying.OnlineOnly). An invoice sent
// before PayPal was named has no PayPal among its ways, nor PayPal's fee, and
// says what it said then.
func (d *doc) paying() (note, bool) {
	var said []string
	if p := d.online; p != nil && len(p.Methods) > 0 {
		fee := d.feeTerms(p.FeeRate, p.FeeFixed)
		palFee := d.feeTerms(p.PayPalFeeRate, p.PayPalFeeFixed)
		ways := make([]string, len(p.Methods))
		for i, m := range p.Methods {
			switch {
			case m == models.MethodCard && fee != "":
				ways[i] = d.w.t("sheet.byCardFee", "fee", fee)
			case m == models.MethodPayPal && palFee != "":
				ways[i] = d.w.t("sheet.byPayPalFee", "fee", palFee)
			case m == models.MethodBankAccount && (fee != "" || palFee != ""):
				ways[i] = d.w.t("sheet.byBankNoFee")
			default:
				ways[i] = d.w.t("sheet.way." + m)
			}
		}
		said = append(said, d.w.t("sheet.payOnline", "site", p.Site, "ways", d.w.or(ways)))
	}
	if b := d.business; b.Address != "" && (len(said) == 0 || !d.online.OnlineOnly) {
		name := b.LegalName
		if name == "" {
			name = b.Name
		}
		// A business with an address and no name yet (Settings asks for
		// one) has checks sent to the address alone, with no gap where the
		// name would be.
		if name == "" {
			said = append(said, d.w.t("sheet.byCheckNoName"))
		} else {
			said = append(said, d.w.t("sheet.byCheck", "name", name))
		}
	}
	if len(said) == 0 {
		return note{}, false
	}
	return note{d.w.t("sheet.paying"), utils.Sentences(said...)}, true
}

// feeTerms are the terms of a processing fee, a card's or PayPal's, a percent
// in thousandths of one and a fixed amount in minor units, as a document names
// them: "3%", "2.9% + $0.30", or "$0.50" for a fixed amount alone; "" for no
// fee.
func (d *doc) feeTerms(rate int, fixed int64) string {
	switch {
	case rate > 0 && fixed > 0:
		return d.w.t("sheet.feeBoth", "percent", d.w.percent(rate), "fixed", d.amount(fixed))
	case rate > 0:
		return d.w.percent(rate)
	case fixed > 0:
		return d.amount(fixed)
	}
	return ""
}

// questions is the note on whom to ask, while the business can be reached.
func (d *doc) questions() (note, bool) {
	b := d.business
	if q := strings.Join(nonEmpty(b.Email, b.Phone), " · "); q != "" {
		return note{d.w.t("sheet.questions"), q}, true
	}
	return note{}, false
}

// notes are a document's notes (.bc-sheet-notes), under a hairline 28 pixels
// below what comes before them and 20 above them. Each is a heading over its
// words, in tracks of at least 240 pixels, 32 apart, as many as fit and no
// more than there are notes; rows are 18 pixels apart.
func (d *doc) notes(notes []note) block {
	const minTrack, gapX, gapY, padding = 240.0, 32.0, 18.0, 20.0
	out := block{margin: 28}
	out.rule(0, 0, d.width, 1, inkBorder)
	cols := min(len(notes), max(1, int((d.width+gapX)/(minTrack+gapX))))
	y := 1 + padding
	for row := 0; row*cols < len(notes); row++ {
		if row > 0 {
			y += gapY
		}
		track := (d.width - gapX*float64(cols-1)) / float64(cols)
		rowH := 0.0
		for c := 0; c < cols && row*cols+c < len(notes); c++ {
			n := notes[row*cols+c]
			head := line(n.head, d.text(600, sizeLabel, inkText))
			head.after = 4
			h := column{head, line(n.text, d.text(400, sizeNote, inkMuted))}.draw(&out.page, float64(c)*(track+gapX), y, track)
			rowH = max(rowH, h)
		}
		y += rowH
	}
	out.height = y
	return out
}

// foot ends each page (.bc-sheet-foot), 24 pixels under its last block: a
// hairline, and 16 pixels below it who the document is from, which it is
// ("Invoice INV-2026-0142"), and which page of how many this is; and, on a
// document that heads with the business's own logo, Powered by BillCycle
// (Options.PoweredBy), which leads to the project's page.
//
// Drawn before the business has a name, it starts with the document, not
// with the separator that would follow the name.
func (d *doc) foot(document string, n, of int) block {
	const padding = 16.0
	out := block{margin: 24}
	out.rule(0, 0, d.width, 1, inkBorder)
	says := d.w.t("sheet.footNoName", "document", document, "page", strconv.Itoa(n), "pages", strconv.Itoa(of))
	if d.business.Name != "" {
		says = d.w.t("sheet.foot", "seller", d.business.Name, "document", document,
			"page", strconv.Itoa(n), "pages", strconv.Itoa(of))
	}
	pa := line(says, d.text(400, sizeLabel, inkMuted))
	top := 1 + padding
	powered, ok := pictureOf(d.opt.PoweredBy)
	if !ok {
		out.height = top + pa.draw(&out.page, 0, top, d.width, false)
		return out
	}
	// Powered by is 20 pixels tall, at the right of what the foot says, the
	// two centred on each other, or 10 pixels under it at the left when they
	// do not fit 24 pixels apart (.bc-sheet-foot, a wrapping flex row whose
	// items are spaced between).
	const poweredHeight, gapX, gapY = 20.0, 24.0, 10.0
	powered.w, powered.h = poweredHeight*powered.w/powered.h, poweredHeight
	powered.link = brand.ProjectURL
	if pa.widest()+gapX+powered.w <= d.width {
		pa.draw(&out.page, 0, top+(poweredHeight-pa.lineHeight)/2, d.width, false)
		powered.x, powered.y = d.width-powered.w, top
		out.height = top + poweredHeight
	} else {
		powered.y = top + pa.draw(&out.page, 0, top, d.width, false) + gapY
		out.height = powered.y + poweredHeight
	}
	out.pictures = append(out.pictures, powered)
	return out
}
