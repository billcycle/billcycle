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
)

// The typefaces are the pages' own, from the same @fontsource packages
// (NOTICE has their licence): Inter at the three weights the sheet sets, and
// Big Shoulders Display Black for the stamp drawn here (_badges.scss). Each
// Inter weight comes as two files, latin and latin-ext: the screen loads
// latin alone and lets the system draw anything else, but a PDF draws only
// with the fonts it carries, and latin-ext holds what a customer's name or
// two of the currencies (₪ and ₱) need beyond it.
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
// it, tried in turn for each character (Inter's latin, then its latin-ext).
type face struct {
	fonts []*font
}

// typefaces are the faces the sheet is set in: Inter by weight, with
// proportional figures and with tabular ones, and the stamp's.
type typefaces struct {
	inter   map[int]*face
	tabular map[int]*face
	stamp   *face
}

// weights are the Inter weights the sheet sets: its text, its labels and its
// headings.
var weights = []int{400, 600, 700}

// loadTypefaces reads every face from files (fontFiles, but for a test).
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
		tf.inter[w], tf.tabular[w] = plain, tabular
	}
	f, _, err := loadFont(files, "big-shoulders-latin-900", "fonts/big-shoulders-display-latin-900-normal.woff")
	if err != nil {
		return nil, err
	}
	tf.stamp = &face{fonts: []*font{f}}
	return tf, nil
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
