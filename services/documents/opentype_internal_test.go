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
	"maps"
	"slices"
	"testing"
)

func TestFeatureLookups(t *testing.T) {
	features := []testFeature{{"kern", []int{2, 0}}, {"tnum", []int{1}}, {"kern", []int{0, 3}}}
	latn := &table{b: layoutTable("latn", -1, features, nil)}
	// A feature listed twice brings every lookup of both, each once, in
	// the order they apply.
	if got := featureLookups(latn, "latn", "kern"); !slices.Equal(got, []int{0, 2, 3}) {
		t.Errorf("kern = %v", got)
	}
	if got := featureLookups(latn, "latn", "liga"); got != nil {
		t.Errorf("a feature the font lacks = %v", got)
	}
	if got := featureLookups(latn, "cyrl", "kern"); got != nil {
		t.Errorf("a script the font lacks, with no default = %v", got)
	}
	// A font with only the default script answers for every script.
	dflt := &table{b: layoutTable("DFLT", -1, features, nil)}
	if got := featureLookups(dflt, "latn", "tnum"); !slices.Equal(got, []int{1}) {
		t.Errorf("tnum by the default script = %v", got)
	}
	// The required feature counts as the system's own.
	required := &table{b: layoutTable("latn", 1, features[:2], nil)}
	if got := featureLookups(required, "latn", "tnum"); !slices.Equal(got, []int{1}) {
		t.Errorf("the required tnum = %v", got)
	}
	// A script with no default language system has nothing.
	none := layoutTable("latn", -1, features, nil)
	none[10+2+4+2+1] = 0 // the script's offset to its default system
	none[10+2+4+2+0] = 0
	if got := featureLookups(&table{b: none}, "latn", "kern"); got != nil {
		t.Errorf("a script with no default system = %v", got)
	}
}

func TestCoverageAndClasses(t *testing.T) {
	x := &table{b: be{}.raw(cov1(3, 7, 9)).raw(cov2([3]int{10, 12, 0}, [3]int{20, 20, 3})).raw(be{}.u16(3, 0))}
	if got := coverage(x, 0); !slices.Equal(got, []int{3, 7, 9}) {
		t.Errorf("format 1 = %v", got)
	}
	if got := coverage(x, 10); !slices.Equal(got, []int{10, 11, 12, 20}) {
		t.Errorf("format 2 = %v", got)
	}
	if got := coverage(x, 26); got != nil {
		t.Errorf("an unknown format = %v", got)
	}
	for _, tt := range []struct{ at, g, want int }{
		{0, 7, 1}, {0, 8, -1}, {0, 9, 2},
		{10, 11, 1}, {10, 20, 3}, {10, 13, -1}, {10, 9, -1},
		{26, 3, -1},
	} {
		if got := covered(x, tt.at, tt.g); got != tt.want {
			t.Errorf("covered(%d, %d) = %d, want %d", tt.at, tt.g, got, tt.want)
		}
	}

	c := &table{b: be{}.raw(classDef1(5, 1, 2, 0)).raw(classDef2([3]int{10, 19, 3}, [3]int{30, 30, 4})).raw(be{}.u16(9))}
	for _, tt := range []struct{ at, g, want int }{
		{0, 5, 1}, {0, 6, 2}, {0, 7, 0}, {0, 8, 0}, {0, 4, 0},
		{12, 15, 3}, {12, 30, 4}, {12, 25, 0},
		{12 + 16, 5, 0},
	} {
		if got := class(c, tt.at, tt.g); got != tt.want {
			t.Errorf("class(%d, %d) = %d, want %d", tt.at, tt.g, got, tt.want)
		}
	}
}

func TestTabularOf(t *testing.T) {
	gsub := layoutTable("latn", -1, []testFeature{{"tnum", []int{0, 1, 2}}}, []testLookup{
		// By delta, and by list, the first subtable to cover a glyph
		// deciding it; an extension of one; and a lookup of another kind,
		// which is passed over.
		{1, [][]byte{single1(cov1(10, 11), 100), single2(cov1(11, 12), 500, 600)}},
		{7, [][]byte{ext(1, single2(cov2([3]int{20, 21, 0}), 220, 221))}},
		{4, [][]byte{be{}.u16(1)}},
	})
	got, err := tabularOf(gsub)
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint16]uint16{10: 110, 11: 111, 12: 600, 20: 220, 21: 221}
	if !maps.Equal(got, want) {
		t.Errorf("tabularOf = %v, want %v", got, want)
	}
	// A delta below zero wraps as sixteen bits do.
	down := layoutTable("latn", -1, []testFeature{{"tnum", []int{0}}}, []testLookup{{1, [][]byte{single1(cov1(10), -3)}}})
	if got, _ := tabularOf(down); got[10] != 7 {
		t.Errorf("down by three = %v", got)
	}
	if _, err := tabularOf(gsub[:40]); !errors.Is(err, errFont) {
		t.Errorf("a table cut short = %v, want errFont", err)
	}
}

// The rules of a test calt: lookup 0 holds the rules, lookup 1 their single
// substitutions, lookup 2 a ligature, which the documents do not make.
func testCalt() []byte {
	singles := single2(cov1(20, 21, 51), 120, 121, 151)
	rules := [][]byte{
		// After 10, a 20 stays as it is, whatever follows.
		chain3([][]byte{cov1(10)}, [][]byte{cov1(20)}, nil),
		// A 20 before a 30 takes its form.
		chain3(nil, [][]byte{cov1(20)}, [][]byte{cov1(30)}, [2]int{0, 1}),
		// After a 40, a 20 or a 21 does.
		chain3([][]byte{cov1(40)}, [][]byte{cov1(20, 21)}, nil, [2]int{0, 1}),
		// Of a 50 and a 51, the 51 does.
		chain3(nil, [][]byte{cov1(50), cov1(51)}, nil, [2]int{1, 1}),
		// A 60 is joined to nothing, as a ligature would join it.
		chain3(nil, [][]byte{cov1(60)}, nil, [2]int{0, 2}),
		// A rule calling past its input changes nothing.
		chain3(nil, [][]byte{cov1(70)}, nil, [2]int{4, 1}),
		// A rule in another format is passed over, and one with no input.
		be{}.u16(1, 0, 0),
		chain3([][]byte{cov1(10)}, nil, nil, [2]int{0, 1}),
	}
	return layoutTable("latn", -1, []testFeature{{"calt", []int{0, 1, 3}}}, []testLookup{
		{6, rules},
		{1, [][]byte{singles}},
		{4, [][]byte{be{}.u16(1)}},
		// An extension of chaining context: a 80 before a 30 takes 20's
		// form, by the singles, which hold none for 80.
		{7, [][]byte{ext(6, chain3(nil, [][]byte{cov1(80)}, [][]byte{cov1(30)}, [2]int{0, 1}))}},
	})
}

func TestContextual(t *testing.T) {
	c, err := contextualOf(testCalt())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.lookups) != 2 || len(c.lookups[0].rules) != 6 {
		t.Fatalf("read %d lookups, the first of %d rules", len(c.lookups), len(c.lookups[0].rules))
	}
	for _, tt := range []struct{ in, want []uint16 }{
		{[]uint16{10, 20, 30}, []uint16{10, 20, 30}},
		{[]uint16{20, 30}, []uint16{120, 30}},
		{[]uint16{20}, []uint16{20}},
		{[]uint16{40, 21, 21}, []uint16{40, 121, 21}},
		{[]uint16{50, 51, 51}, []uint16{50, 151, 51}},
		{[]uint16{50}, []uint16{50}},
		{[]uint16{60, 70}, []uint16{60, 70}},
		{[]uint16{80, 30}, []uint16{80, 30}},
		{nil, nil},
	} {
		got := slices.Clone(tt.in)
		c.apply(got)
		if !slices.Equal(got, tt.want) {
			t.Errorf("apply(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
	if got, want := c.forms(), map[uint16]uint16{20: 120, 21: 121, 51: 151}; !maps.Equal(got, want) {
		t.Errorf("forms = %v, want %v", got, want)
	}

	if empty, err := contextualOf(nil); err != nil || len(empty.lookups) != 0 {
		t.Errorf("no GSUB table = %v, %v", empty, err)
	}
	if _, err := contextualOf(testCalt()[:120]); !errors.Is(err, errFont) {
		t.Errorf("a table cut short = %v, want errFont", err)
	}
}

// The test kerning: lookup 0 lists pairs, lookup 1 kerns by class through an
// extension, lookup 2 is of another kind, which kerning passes over.
func testKerning() []byte {
	byPairs := pair1(4, []int{1, 4}, [][][]int{
		{{2, -50 & 0xFFFF}, {3, -60 & 0xFFFF}},
		{{2, 25}},
	})
	// Glyph 1 is in class 1 of the first glyphs and glyph 4 in class 2;
	// 2 is class 1 of the second glyphs and 5 class 2. Each value is a
	// placement and an advance.
	byClass := pair2(5, cov1(1, 4, 6), classDef1(1, 1, 0, 0, 2, 0, 3), classDef2([3]int{2, 2, 1}, [3]int{5, 5, 2}), 3, 3, []int{
		0, 0, 0, 0, 0, 0,
		0, 0, 9, -10 & 0xFFFF, 0, -20 & 0xFFFF,
		0, 0, 0, -30 & 0xFFFF, 0, 0,
	})
	return layoutTable("latn", -1, []testFeature{{"kern", []int{0, 1, 2}}}, []testLookup{
		// A subtable in a format kerning does not know is passed over,
		// even for a glyph it covers.
		{2, [][]byte{be{}.u16(3, 4).raw(cov1(1, 4, 6)), byPairs}},
		{9, [][]byte{ext(2, byClass)}},
		{1, [][]byte{single1(cov1(1), 1)}},
	})
}

func TestKerning(t *testing.T) {
	k, err := kerningOf(testKerning())
	if err != nil {
		t.Fatal(err)
	}
	if len(k.lookups) != 2 {
		t.Fatalf("read %d kerning lookups, want 2", len(k.lookups))
	}
	for _, tt := range []struct {
		left, right uint16
		want        int
	}{
		{1, 2, -50 - 10}, // both lookups
		{1, 3, -60},      // the pairs alone: 3 is in no class
		{1, 5, -20},      // the classes alone
		{4, 2, 25 - 30},
		{4, 5, 0},
		{1, 9, 0},
		{2, 1, 0},
		// Glyph 6 is in class 3, which the subtable has no row for: it
		// has the pair, and says nothing of it.
		{6, 2, 0},
	} {
		if got := k.pair(tt.left, tt.right); got != tt.want {
			t.Errorf("pair(%d, %d) = %d, want %d", tt.left, tt.right, got, tt.want)
		}
	}

	if none, err := kerningOf(nil); err != nil || none.pair(1, 2) != 0 {
		t.Errorf("no GPOS table = %v, %v", none, err)
	}
	if _, err := kerningOf(testKerning()[:60]); !errors.Is(err, errFont) {
		t.Errorf("a table cut short = %v, want errFont", err)
	}
}

func TestXAdvance(t *testing.T) {
	values := &table{b: be{}.u16(11, 22, 33, 0xFFFF)}
	for _, tt := range []struct{ format, want int }{
		{0, 0}, {1, 0}, {4, 11}, {5, 22}, {6, 22}, {7, 33}, {0xF, 33},
	} {
		if got := xAdvance(values, 0, tt.format); got != tt.want {
			t.Errorf("xAdvance in format %#x = %d, want %d", tt.format, got, tt.want)
		}
	}
	if got := xAdvance(values, 2, 7); got != -1 {
		t.Errorf("a negative advance = %d", got)
	}
}

// Inter's own tables, as the documents read them.
func TestInter(t *testing.T) {
	tables := interTables(t)
	glyphs, err := cmapOf(tables["cmap"])
	if err != nil {
		t.Fatal(err)
	}
	m, err := metricsOf(tables)
	if err != nil {
		t.Fatal(err)
	}
	figures, err := tabularOf(tables["GSUB"])
	if err != nil {
		t.Fatal(err)
	}
	width := m.advance(figures[glyphs['0']])
	for _, r := range "123456789" {
		if w := m.advance(figures[glyphs[r]]); w != width {
			t.Errorf("tabular %c is %d units, 0 is %d", r, w, width)
		}
	}
	if m.advance(glyphs['1']) == m.advance(glyphs['0']) {
		t.Errorf("the proportional figures are all one width")
	}

	k, err := kerningOf(tables["GPOS"])
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range []string{"To", "Ta", "AV", "Yo"} {
		if v := k.pair(glyphs[rune(pair[0])], glyphs[rune(pair[1])]); v >= 0 {
			t.Errorf("%s is kerned %d", pair, v)
		}
	}
	if v := k.pair(glyphs['n'], glyphs['n']); v != 0 {
		t.Errorf("nn is kerned %d", v)
	}

	calt, err := contextualOf(tables["GSUB"])
	if err != nil {
		t.Fatal(err)
	}
	formed := func(s string) []bool {
		gs := make([]uint16, 0, len(s))
		for _, r := range s {
			gs = append(gs, glyphs[r])
		}
		was := slices.Clone(gs)
		calt.apply(gs)
		out := make([]bool, len(gs))
		for i := range gs {
			out[i] = gs[i] != was[i]
		}
		return out
	}
	for s, want := range map[string][]bool{
		"INV-2026": {false, false, false, true, false, false, false, false},
		"a-b":      {false, false, false},
		"(802)":    {true, false, false, false, true},
		"8:00":     {false, true, false, false},
		"1x2":      {false, true, false},
	} {
		if got := formed(s); !slices.Equal(got, want) {
			t.Errorf("calt changes %v of %q, want %v", got, s, want)
		}
	}
}
