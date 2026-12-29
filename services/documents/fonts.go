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
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sync"
)

// The typefaces are the pages' own, from the same @fontsource packages
// (NOTICE has their licence): Inter at the three weights the sheet sets, and
// Big Shoulders Display Black for the stamp drawn here (_badges.scss). The
// screen loads latin alone and lets the system draw anything else, but a PDF
// draws only with the fonts it carries, and a customer's name and address may
// be in any script whatever language their documents are written in. So each
// Inter weight comes as seven files, from @fontsource/inter 5.3.0: latin, and
// latin-ext, which holds what most names and two of the currencies (₪ and ₱)
// need beyond it; and greek, greek-ext, cyrillic, cyrillic-ext and
// vietnamese. Big Shoulders' latin-ext (5.3.0, as its latin) is for the words
// of a stamp in Polish. The pages are on a later version of both, which has
// the same letters and comes as WOFF2 alone, which a PDF writer does not read.
//
// Inter has no Chinese characters, kana or Hangul, so Japanese, Chinese and
// Korean are drawn in Noto Sans JP, SC and KR, at 400 and 700 (600 is drawn
// in 700). Of each there is the one subset of its @fontsource package
// (noto-sans-jp, noto-sans-sc and noto-sans-kr, 6.0.0) that holds that
// language's own characters (japanese, chinese-simplified and korean), into
// which glyphs of the package's other subsets have been put for what
// business papers and names use and it lacked. The Japanese and Korean ones
// have the signs such as ※ → ● ① ㈱ ㈜ ℃ and 〒 and the half-width kana, U+2010
// drawn as their Latin hyphen, their own being full width; the Japanese one
// also the kanji forms of names 﨑 髙 濵 and 德, the Korean one hanja used in
// names; and the Chinese one has all of GB 2312. The packages come only as
// WOFF2, so each file was turned into a WOFF 1.0 one (compressed with
// zopfli) and cut down to what a PDF needs: its layout, vertical-metric and
// hinting tables (GPOS, GSUB, BASE, STAT, gasp, prep, vhea, vmtx) removed,
// as the documents use none of them; its glyph names dropped (a post table
// of version 3.0); its name records cut to its names and copyright; and its
// character map cut to the Windows Unicode one a PDF writer reads. Its
// outlines are as they came, less their hinting.
//
// Inter's latin and latin-ext, and Big Shoulders' latin, are read when the
// service is made; the rest are read only when a document first needs one of
// them, so that a server that writes in English pays nothing for them.
//
//go:embed fonts/*.woff
var fontFiles embed.FS

// font is one font file as the documents draw with it: the name the PDF
// knows it by, the TrueType data the PDF carries a subset of, which glyph
// draws each character, its metrics, and its kerning. A copy made to draw
// one of the file's features (opentype.go) shares the rest with the file.
//
// The alternates are worked out on the file's own glyphs (base), as a shaper
// applies calt before tnum: calt's rules (calt), the form each may give a
// character (forms), and alt, the copy that draws a character in that form,
// nil when calt has none.
type font struct {
	name    string
	data    []byte
	glyphs  map[rune]uint16
	metrics metrics
	kerning *kerning
	base    map[rune]uint16
	calt    *contextual
	forms   map[rune]uint16
	alt     *font
	// err is why the font could not be read, for the stand-in that takes its
	// place (unreadable).
	err error
}

// has reports whether the font draws r.
func (f *font) has(r rune) bool {
	_, ok := f.glyphs[r]
	return ok
}

// formed reports, for each character of text, which the font draws every one
// of, whether calt puts its alternate in its place there: the rules run over
// the file's own glyphs for text, and a character counts as formed when they
// give it the form the alternates' copy draws it with.
func (f *font) formed(text []rune) []bool {
	out := make([]bool, len(text))
	if f.alt == nil {
		return out
	}
	gs := make([]uint16, len(text))
	for i, r := range text {
		gs[i] = f.base[r]
	}
	f.calt.apply(gs)
	for i, r := range text {
		to, ok := f.forms[r]
		out[i] = ok && gs[i] == to && to != f.base[r]
	}
	return out
}

// face is a typeface at a weight as text is set in it: the fonts that draw
// it, tried in turn for each character. Those read with the service come
// first (Inter's latin, then its latin-ext), and the rest are read the first
// time a document needs a character none before them has.
type face struct {
	fonts []*font
	later []loader
}

// loader gives a font, reading it the first time it is called, and the same
// font, or why it could not be read, every time after.
type loader func() (*font, error)

// drawing is the first of the face's fonts that draws r, reading those not
// read yet as it comes to them, or nil when none does. A font that cannot be
// read is given as one that draws whatever asks for it, holding why, so that
// the page that wants it is refused (render) rather than printed without it.
func (fc *face) drawing(r rune) *font {
	for _, f := range fc.fonts {
		if f.has(r) {
			return f
		}
	}
	for _, read := range fc.later {
		f, err := read()
		if err != nil {
			return unreadable(err)
		}
		if f.has(r) {
			return f
		}
	}
	return nil
}

// unreadable stands for a font that could not be read, for the reason err
// gives: it takes no room.
func unreadable(err error) *font {
	return &font{name: "unreadable", metrics: metrics{upem: 1, advances: []int{0}}, kerning: &kerning{}, err: err}
}

// followed is fc with the fonts of later tried after its own.
func (fc *face) followed(later ...loader) *face {
	return &face{fonts: fc.fonts, later: slices.Concat(fc.later, later)}
}

// typefaces are the faces the sheet is set in: Inter by weight, with
// proportional figures and with tabular ones, and the stamp's. They are the
// same in every language but for which of the Asian fonts is tried first, so
// that the characters Japanese, Chinese and Korean share take the shapes of
// the language the document is written in: variants are those for the
// languages that take another order than the default, Japanese's.
type typefaces struct {
	inter    map[int]*face
	tabular  map[int]*face
	stamp    *face
	variants map[string]*typefaces
}

// in is the typefaces a document written in lang is set in.
func (tf *typefaces) in(lang string) *typefaces {
	if v, ok := tf.variants[lang]; ok {
		return v
	}
	return tf
}

// weights are the Inter weights the sheet sets: its text, its labels and its
// headings.
var weights = []int{400, 600, 700}

// asian are the Noto Sans fonts, by the language whose documents try theirs
// first, in the order every other document tries them: family names their
// files, and subset the characters of that language's they hold.
var asian = []struct{ lang, family, subset string }{
	{"ja", "jp", "japanese"},
	{"zh-CN", "sc", "chinese-simplified"},
	{"ko", "kr", "korean"},
}

// loadTypefaces reads every face from files (fontFiles, but for a test). The
// fonts a document needs whatever it says are read now; the rest are only
// looked for, so that one that is not there stops the service as it starts,
// and read when a document needs them.
func loadTypefaces(files fs.FS) (*typefaces, error) {
	tf := &typefaces{inter: map[int]*face{}, tabular: map[int]*face{}}
	for _, w := range weights {
		plain, tabular := &face{}, &face{}
		for _, subset := range []string{"latin", "latin-ext"} {
			name := fmt.Sprintf("inter-%s-%d", subset, w)
			f, figures, err := loadFont(files, name, fmt.Sprintf("fonts/inter-%s-%d-normal.woff", subset, w))
			if err != nil {
				return nil, err
			}
			plain.fonts = append(plain.fonts, f)
			tabular.fonts = append(tabular.fonts, figures)
		}
		for _, subset := range []string{"greek", "greek-ext", "cyrillic", "cyrillic-ext", "vietnamese"} {
			name := fmt.Sprintf("inter-%s-%d", subset, w)
			f, figures, err := later(files, name, fmt.Sprintf("fonts/inter-%s-%d-normal.woff", subset, w))
			if err != nil {
				return nil, err
			}
			plain.later = append(plain.later, f)
			tabular.later = append(tabular.later, figures)
		}
		tf.inter[w], tf.tabular[w] = plain, tabular
	}
	f, _, err := loadFont(files, "big-shoulders-latin-900", "fonts/big-shoulders-display-latin-900-normal.woff")
	if err != nil {
		return nil, err
	}
	ext, _, err := later(files, "big-shoulders-latin-ext-900", "fonts/big-shoulders-display-latin-ext-900-normal.woff")
	if err != nil {
		return nil, err
	}
	tf.stamp = &face{fonts: []*font{f}, later: []loader{ext}}

	noto := map[string]map[int]loader{}
	for _, a := range asian {
		noto[a.lang] = map[int]loader{}
		for _, w := range []int{400, 700} {
			path := fmt.Sprintf("fonts/noto-sans-%s-%s-%d-normal.woff", a.family, a.subset, w)
			read, _, err := later(files, fmt.Sprintf("noto-sans-%s-%d", a.family, w), path)
			if err != nil {
				return nil, err
			}
			noto[a.lang][w] = read
		}
		noto[a.lang][600] = noto[a.lang][700]
	}
	// led is tf with the Asian fonts after Inter's and the stamp's own, those
	// of the language lead first.
	led := func(lead string) *typefaces {
		order := []string{lead}
		for _, a := range asian {
			if a.lang != lead {
				order = append(order, a.lang)
			}
		}
		at := func(w int) []loader {
			out := make([]loader, len(order))
			for i, lang := range order {
				out[i] = noto[lang][w]
			}
			return out
		}
		t := &typefaces{inter: map[int]*face{}, tabular: map[int]*face{}, stamp: tf.stamp.followed(at(700)...)}
		for _, w := range weights {
			t.inter[w], t.tabular[w] = tf.inter[w].followed(at(w)...), tf.tabular[w].followed(at(w)...)
		}
		return t
	}
	out := led(asian[0].lang)
	out.variants = map[string]*typefaces{}
	for _, a := range asian[1:] {
		out.variants[a.lang] = led(a.lang)
	}
	return out, nil
}

// later is the font called name, from the file at path in files, read when it
// is first asked for, and the copy of it with tabular figures. The file is
// looked for now, so that a missing one is found as the service starts; what
// it holds is not read until then.
func later(files fs.FS, name, path string) (plain, tabular loader, err error) {
	if _, err := fs.Stat(files, path); err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	both := sync.OnceValues(func() ([2]*font, error) {
		p, t, err := loadFont(files, name, path)
		return [2]*font{p, t}, err
	})
	plain = func() (*font, error) { f, err := both(); return f[0], err }
	tabular = func() (*font, error) { f, err := both(); return f[1], err }
	return plain, tabular, nil
}

// loadFont reads the WOFF file at path in files as the font called name, and the same
// font with tabular figures, its character map sending each character tnum
// replaces to the glyph it puts in its place. A font tnum changes nothing in
// is its own tabular font. Each comes with its alternates' copy, whose
// character map sends each character calt may replace to its alternate (for
// the tabular font, the alternate's tabular glyph, as tnum follows calt).
func loadFont(files fs.FS, name, path string) (plain, tabular *font, err error) {
	woff, err := fs.ReadFile(files, path)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	tables, err := unwoff(woff)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	glyphs, err := cmapOf(tables["cmap"])
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	m, err := metricsOf(tables)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	k, err := kerningOf(tables["GPOS"])
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	figures, err := tabularOf(tables["GSUB"])
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	calt, err := contextualOf(tables["GSUB"])
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", path, err)
	}
	forms, alternates := map[rune]uint16{}, calt.forms()
	for r, g := range glyphs {
		if to, ok := alternates[g]; ok {
			forms[r] = to
		}
	}
	// copyOf is a copy of the font, called name, whose character map sends
	// each character in moved to its glyph there, or nil when moved changes
	// nothing.
	copyOf := func(name string, from map[rune]uint16, moved map[rune]uint16) *font {
		to := maps.Clone(from)
		changed := false
		for r, g := range moved {
			if to[r] != g {
				to[r], changed = g, true
			}
		}
		if !changed {
			return nil
		}
		t := maps.Clone(tables)
		t["cmap"] = cmapTable(to)
		return &font{name: name, data: sfnt(t), glyphs: to, metrics: m, kerning: k}
	}
	tnum := map[rune]uint16{}
	for r, g := range glyphs {
		if to, ok := figures[g]; ok {
			tnum[r] = to
		}
	}
	tabularForms := map[rune]uint16{}
	for r, g := range forms {
		if to, ok := figures[g]; ok {
			g = to
		}
		tabularForms[r] = g
	}
	plain = &font{name: name, data: sfnt(tables), glyphs: glyphs, metrics: m, kerning: k}
	tabular = copyOf(name+"-tnum", glyphs, tnum)
	if tabular == nil {
		tabular = plain
	}
	for _, f := range []*font{plain, tabular} {
		f.base, f.calt, f.forms = glyphs, calt, forms
	}
	plain.alt = copyOf(name+"-calt", glyphs, forms)
	if tabular != plain {
		tabular.alt = copyOf(name+"-tnum-calt", tabular.glyphs, tabularForms)
	}
	return plain, tabular, nil
}
