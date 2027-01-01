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
	"strings"
	"unicode/utf8"
)

// Text is measured and broken into lines here, in CSS pixels, as a browser
// sets the sheet: each glyph's advance at the size, kerned against the one
// before it in the same font, with any letter spacing after each character.

// color is an ink, as red, green and blue.
type color struct{ r, g, b uint8 }

// The light scheme's inks (_variables.scss), which a document always prints
// in, as paper is: the text, the secondary text, the hairlines, and the
// stamp of a state the brand gives no colour of its own; and the accent, for
// the stamp of a state the screen gives the accent's tone, as a credit note
// still open is.
var (
	inkText   = color{0x0e, 0x10, 0x17}
	inkMuted  = color{0x59, 0x60, 0x74}
	inkBorder = color{0xe0, 0xe2, 0xe9}
	inkAccent = color{0x2f, 0x5b, 0xff}
)

// style is how a piece of text is set: its face, its size, the letter
// spacing after each character, all in CSS pixels, and its ink.
type style struct {
	face    *face
	size    float64
	spacing float64
	ink     color
}

// run is a stretch of text set in one of a face's fonts, and how wide it is.
type run struct {
	font  *font
	text  string
	width float64
}

// missing is what is printed for a character none of a face's fonts draws,
// as a sign that something is there.
const missing = '?'

// runs are s as it is drawn: split where the font that draws it changes,
// each character in the first of the face's fonts that has it (one that
// none has becomes missing, in the first font), and again where calt puts a
// character's alternate in its place, which the font's alternates' copy
// draws. Each run is measured as it will be drawn: every glyph's advance,
// kerned against the next one from the same file, even where the next starts
// a run in the file's other copy, so that the next run starts where a
// browser would set it.
func (st style) runs(s string) []run {
	var out []run
	for _, sp := range st.spans(s) {
		f, text := sp.font, sp.text
		formed := f.formed(text)
		gs := make([]uint16, len(text))
		for i, r := range text {
			gs[i] = f.glyphs[r]
			if formed[i] {
				gs[i] = f.alt.glyphs[r]
			}
		}
		for i := 0; i < len(text); {
			j, units := i, 0
			for ; j < len(text) && formed[j] == formed[i]; j++ {
				units += f.metrics.advance(gs[j])
				if j+1 < len(text) {
					units += f.kerning.pair(gs[j], gs[j+1])
				}
			}
			in := f
			if formed[i] {
				in = f.alt
			}
			width := float64(units)*st.size/float64(f.metrics.upem) + float64(j-i)*st.spacing
			out = append(out, run{font: in, text: string(text[i:j]), width: width})
			i = j
		}
	}
	return out
}

// span is a stretch of text drawn from one font file.
type span struct {
	font *font
	text []rune
}

// spans are s split where the font that draws it changes, each character in
// the first of the face's fonts that has it (drawing); one that none has
// becomes missing, in the first font. A character drawn as nothing
// (ignorable) is left out, so that the characters either side of it kern as a
// browser kerns them.
func (st style) spans(s string) []span {
	var out []span
	for _, r := range s {
		if ignorable(r) {
			continue
		}
		f := st.face.drawing(r)
		if f == nil {
			f, r = st.face.fonts[0], missing
		}
		if len(out) == 0 || out[len(out)-1].font != f {
			out = append(out, span{font: f})
		}
		out[len(out)-1].text = append(out[len(out)-1].text, r)
	}
	return out
}

// width is how wide s is set in st.
func (st style) width(s string) float64 {
	w := 0.0
	for _, r := range st.runs(s) {
		w += r.width
	}
	return w
}

// extent is how far the ink of s set in st reaches above its baseline and
// below it, in pixels, from the outlines of its glyphs.
func (st style) extent(s string) (above, below float64) {
	for _, r := range st.runs(s) {
		scale := st.size / float64(r.font.metrics.upem)
		for _, c := range r.text {
			bottom, top := ink(r.font.data, r.font.glyphs[c])
			above, below = max(above, float64(top)*scale), max(below, float64(-bottom)*scale)
		}
	}
	return above, below
}

// baseline is how far below the top of a line box lineHeight tall the
// baseline of text in st falls, as Chrome works it out: the font's rise and
// fall each rounded to a whole pixel, and half the room the line leaves over
// them above, rounded down to a whole pixel (Chrome floors that half, so a
// 17px line at 1.5 sits 2px into its box, not 2.75px).
func (st style) baseline(lineHeight float64) float64 {
	m := st.face.fonts[0].metrics
	ascent := math.Round(float64(m.ascent) * st.size / float64(m.upem))
	descent := math.Round(float64(m.descent) * st.size / float64(m.upem))
	return math.Floor((lineHeight-ascent-descent)/2) + ascent
}

// The ways white space is kept, as CSS's white-space property names them:
// normal runs spaces and line ends together and breaks lines where they must
// go; preLine keeps each line end as typed, as a note's paragraphs are.
type whiteSpace int

const (
	normal whiteSpace = iota
	preLine
)

// paragraphs are text's paragraphs with their spaces run together and
// trimmed, as a browser sets them: under normal, the whole of it as one, its
// line ends run together with its spaces; under preLine, each typed line, a
// blank line kept as an empty paragraph but the line end that closes the
// text making none. Text that is only spaces has none, and takes no room.
func paragraphs(text string, ws whiteSpace) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if ws == normal {
		p := strings.Join(strings.FieldsFunc(text, func(r rune) bool { return isSpace(r) || r == '\n' }), " ")
		if p == "" {
			return nil
		}
		return []string{p}
	}
	if strings.TrimFunc(text, isSpace) == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.FieldsFunc(l, isSpace), " ")
	}
	return lines
}

// isSpace is the white space that runs together: spaces and tabs, but not a
// space that never breaks, which is typed to hold two words together (and
// which strings.Fields would take for a space).
func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\f' || r == '\v' }

// lines are text set in st broken into lines no wider than width, as a
// browser breaks it: where pieces says a line may break, as late as each
// line allows, each line measured as it is drawn there (shown); a word too
// wide for a line of its own is broken where it must be, as overflow-wrap:
// anywhere breaks it, rather than run off the page.
func (st style) lines(text string, width float64, ws whiteSpace) []string {
	var out []string
	for _, p := range paragraphs(text, ws) {
		if p == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, w := range pieces(p) {
			try := line + w
			if line != "" && st.width(shown(try)) > width {
				out = append(out, shown(line))
				try = w
			}
			for st.width(shown(try)) > width && utf8.RuneCountInString(shown(try)) > 1 {
				head := st.fit(try, width)
				out = append(out, head)
				try = try[len(head):]
			}
			line = try
		}
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

// fit is as much of the start of s as fits in width set in st, and at least
// its first character, so that a line always moves on.
func (st style) fit(s string, width float64) string {
	end := 0
	for i, r := range s {
		next := i + utf8.RuneLen(r)
		if end > 0 && st.width(s[:next]) > width {
			break
		}
		end = next
	}
	return s[:end]
}
