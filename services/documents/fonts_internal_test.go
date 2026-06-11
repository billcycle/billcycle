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
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadTypefaces(t *testing.T) {
	tf := service(t).faces
	for _, w := range weights {
		plain, tabular := tf.inter[w], tf.tabular[w]
		if len(plain.fonts) != 2 || len(tabular.fonts) != 2 {
			t.Fatalf("Inter %d has %d fonts and %d tabular ones", w, len(plain.fonts), len(tabular.fonts))
		}
		for i, subset := range []string{"latin", "latin-ext"} {
			p, f := plain.fonts[i], tabular.fonts[i]
			name := "inter-" + subset + "-" + map[int]string{400: "400", 600: "600", 700: "700"}[w]
			if p.name != name || f.name != name+"-tnum" {
				t.Errorf("the fonts are called %s and %s", p.name, f.name)
			}
			// Latin holds every character calt gives a form (a hyphen, a
			// bracket, a colon); latin-ext none, so it has no copy for them.
			switch {
			case subset == "latin" && (p.alt == nil || p.alt.name != name+"-calt" || f.alt == nil || f.alt.name != name+"-tnum-calt"):
				t.Errorf("%s's alternates are not each in a copy of its own", name)
			case subset == "latin-ext" && (p.alt != nil || f.alt != nil || len(p.forms) != 0):
				t.Errorf("%s has alternates for %v", name, p.forms)
			}
			if p.kerning != f.kerning || p.calt != f.calt || !maps.Equal(f.base, p.glyphs) {
				t.Errorf("%s's tabular copy does not share the file's tables", name)
			}
		}
	}
	// Latin draws the latin alphabet; latin-ext what a name or a currency
	// needs beyond it.
	inter := tf.inter[400]
	if !inter.fonts[0].has('a') || inter.fonts[0].has('Ł') || !inter.fonts[1].has('Ł') || !inter.fonts[1].has('₪') {
		t.Errorf("the subsets draw what they should not, or not what they should")
	}
	// Latin draws the minus sign an amount taken off is written with, at
	// every weight, among figures as among words.
	for _, w := range weights {
		if !tf.inter[w].fonts[0].has('\u2212') || !tf.tabular[w].fonts[0].has('\u2212') {
			t.Errorf("Inter %d has no minus sign", w)
		}
	}
	if len(tf.stamp.fonts) != 1 || tf.stamp.fonts[0].name != "big-shoulders-latin-900" || !tf.stamp.fonts[0].has('V') {
		t.Errorf("the stamp's face is %v", tf.stamp.fonts)
	}
}

func TestLoadTypefacesRefusesAMissingFont(t *testing.T) {
	all := fstest.MapFS{}
	files, err := fs.Glob(fontFiles, "fonts/*.woff")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, _ := fontFiles.ReadFile(f)
		all[f] = &fstest.MapFile{Data: b}
	}
	for _, f := range files {
		t.Run(f, func(t *testing.T) {
			without := maps.Clone(all)
			delete(without, f)
			if _, err := loadTypefaces(without); err == nil || !strings.Contains(err.Error(), f) {
				t.Errorf("loadTypefaces = %v, want it to name %s", err, f)
			}
		})
	}
}

func TestLoadFontRefusesABrokenFont(t *testing.T) {
	tables := interTables(t)
	with := func(tag string, b []byte) []byte {
		t := maps.Clone(tables)
		if b == nil {
			delete(t, tag)
		} else {
			t[tag] = b
		}
		return woffOf(t)
	}
	// A GSUB whose tabular figures read well and whose alternates call a
	// lookup it does not have.
	badCalt := layoutTable("latn", -1, []testFeature{{"tnum", []int{0}}, {"calt", []int{1}}}, []testLookup{
		{1, [][]byte{single1(cov1(5), 1)}},
		{6, [][]byte{chain3(nil, [][]byte{cov1(5)}, nil, [2]int{0, 99})}},
	})
	for name, woff := range map[string][]byte{
		"not a font":         []byte("not a font at all"),
		"no character map":   with("cmap", nil),
		"no metrics":         with("hhea", nil),
		"kerning cut short":  with("GPOS", tables["GPOS"][:64]),
		"figures cut short":  with("GSUB", tables["GSUB"][:64]),
		"alternates missing": with("GSUB", badCalt),
	} {
		t.Run(name, func(t *testing.T) {
			files := fstest.MapFS{"broken.woff": {Data: woff}}
			if _, _, err := loadFont(files, "broken", "broken.woff"); !errors.Is(err, errFont) || !strings.Contains(err.Error(), "broken.woff") {
				t.Errorf("loadFont = %v, want an errFont naming the file", err)
			}
		})
	}
	if _, _, err := loadFont(fstest.MapFS{}, "none", "none.woff"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a font that is not there = %v", err)
	}
}

// A font whose GSUB has neither tabular figures nor alternates is its own
// tabular font, and has no alternates' copy.
func TestLoadFontWithoutFeatures(t *testing.T) {
	tables := interTables(t)
	delete(tables, "GSUB")
	delete(tables, "GPOS")
	plain, tabular, err := loadFont(fstest.MapFS{"plain.woff": {Data: woffOf(tables)}}, "plain", "plain.woff")
	if err != nil {
		t.Fatal(err)
	}
	if tabular != plain || plain.alt != nil || plain.kerning.pair(plain.glyphs['T'], plain.glyphs['o']) != 0 {
		t.Errorf("a font without features drew something of them")
	}
	if got := plain.formed([]rune("INV-2026")); slices.Contains(got, true) {
		t.Errorf("a font without alternates formed %v", got)
	}
}

func TestFormed(t *testing.T) {
	latin := service(t).faces.tabular[400].fonts[0]
	for s, want := range map[string][]bool{
		"INV-2026": {false, false, false, true, false, false, false, false},
		"(802) 55": {true, false, false, false, true, false, false, false},
		"a-b":      {false, false, false},
		"":         {},
	} {
		if got := latin.formed([]rune(s)); !slices.Equal(got, want) {
			t.Errorf("formed(%q) = %v, want %v", s, got, want)
		}
	}
	// The alternate a character takes in the tabular copy is the
	// alternate's tabular glyph.
	if latin.alt.glyphs['-'] == latin.base['-'] || latin.alt.glyphs['-'] == latin.glyphs['-'] {
		t.Errorf("the tabular copy's raised hyphen is a glyph it already had")
	}
}
