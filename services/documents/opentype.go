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
	"math/bits"
	"slices"
	"sort"
)

// A browser sets Inter with three of its OpenType features that the PDF
// writer knows nothing of: kerning, which moves pairs of letters closer or
// apart ("To", "Ta"); where the sheet asks for tabular-nums, the tabular
// figures, which are all one width so that the amounts in a column line up;
// and the contextual alternates (calt), which raise a hyphen, a dash, a
// bracket or a colon to the height of the capitals and figures beside it
// ("INV-2026-0142", "(802) 555-0142", "8:00") and make an x between figures
// a multiplication sign. Without them a word on paper would be a little
// wider than on screen, the pennies of a column of amounts would wander, and
// an invoice's number and its telephone would sit their marks low.
//
// All three are read here from the fonts' own tables. Kerning reaches the PDF
// through the writer's hook for the space between two glyphs. The tabular
// figures and the alternates each reach it through a copy of the font whose
// character map sends each character the feature changes to the glyph it
// puts in its place: a figure to its tabular glyph, a hyphen to its raised
// one. The tabular copy is drawn with wherever the sheet asks for tabular
// figures; the alternates' copy for each character calt changes where it
// stands, which is worked out here as a shaper works it out.

// latin is the script the documents set their text in: the fonts they carry
// draw the Latin alphabet and nothing else.
const latin = "latn"

// featureLookups are the lookups a GSUB or GPOS table's feature uses for a
// script, by index, in the order the table lists them, which is the order
// they apply in: from the script's default language system, or the default
// script's when the font has no entry for that one.
func featureLookups(t *table, script, feature string) []int {
	scripts, features := t.u16(4), t.u16(6)
	sys := -1
	for _, want := range []string{script, "DFLT"} {
		for i := range t.u16(scripts) {
			if rec := scripts + 2 + 6*i; t.tag(rec) == want {
				if s := scripts + t.u16(rec+4); t.u16(s) != 0 {
					sys = s + t.u16(s)
				}
			}
		}
		if sys >= 0 {
			break
		}
	}
	if sys < 0 {
		return nil
	}
	indices := make([]int, 0, 1+t.u16(sys+4))
	if required := t.u16(sys + 2); required != 0xFFFF {
		indices = append(indices, required)
	}
	for i := range t.u16(sys + 4) {
		indices = append(indices, t.u16(sys+6+2*i))
	}
	var out []int
	for _, f := range indices {
		if rec := features + 2 + 6*f; t.tag(rec) == feature {
			at := features + t.u16(rec+4)
			for j := range t.u16(at + 2) {
				out = append(out, t.u16(at+4+2*j))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// subtables are the subtables of lookup, each as an offset into t, and the
// kind of lookup they make; an extension lookup (of kind ext) is followed to
// the subtables it holds and the kind they are.
func subtables(t *table, lookup, ext int) (kind int, subs []int) {
	list := t.u16(8)
	at := list + t.u16(list+2+2*lookup)
	kind = t.u16(at)
	n := t.u16(at + 4)
	subs = make([]int, 0, n)
	for i := range n {
		s := at + t.u16(at+6+2*i)
		if t.u16(at) == ext {
			kind = t.u16(s + 2)
			s += t.u32(s + 4)
		}
		subs = append(subs, s)
	}
	return kind, subs
}

// coverage is every glyph the coverage table at at lists, in the order of the
// index each has in it.
func coverage(t *table, at int) []int {
	var out []int
	switch t.u16(at) {
	case 1:
		for i := range t.u16(at + 2) {
			out = append(out, t.u16(at+4+2*i))
		}
	case 2:
		for i := range t.u16(at + 2) {
			r := at + 4 + 6*i
			for g := t.u16(r); g <= t.u16(r+2) && !t.bad; g++ {
				out = append(out, g)
			}
		}
	}
	return out
}

// glyphSet is a set of glyphs, with a bit for each.
type glyphSet []uint64

// setOf is the set of glyphs.
func setOf(glyphs []int) glyphSet {
	if len(glyphs) == 0 {
		return nil
	}
	s := make(glyphSet, slices.Max(glyphs)/64+1)
	for _, g := range glyphs {
		s[g/64] |= 1 << (g % 64)
	}
	return s
}

// and is every glyph that is in s or in other.
func (s glyphSet) and(other glyphSet) glyphSet {
	if len(s) < len(other) {
		s, other = other, s
	}
	both := slices.Clone(s)
	for i, glyphs := range other {
		both[i] |= glyphs
	}
	return both
}

// has reports whether g is in the set.
func (s glyphSet) has(g uint16) bool {
	return int(g/64) < len(s) && s[g/64]&(1<<(g%64)) != 0
}

// covered is the index glyph g has in the coverage table at at, or -1 when
// the table does not cover it.
func covered(t *table, at, g int) int {
	n := t.u16(at + 2)
	switch t.u16(at) {
	case 1:
		if i, ok := sort.Find(n, func(i int) int { return g - t.u16(at+4+2*i) }); ok {
			return i
		}
	case 2:
		if i, ok := sort.Find(n, func(i int) int { return inRange(t, at+4+6*i, g) }); ok {
			r := at + 4 + 6*i
			return t.u16(r+4) + g - t.u16(r)
		}
	}
	return -1
}

// class is the class glyph g is in by the class definition table at at, 0
// for a glyph it does not name.
func class(t *table, at, g int) int {
	switch t.u16(at) {
	case 1:
		if start, n := t.u16(at+2), t.u16(at+4); g >= start && g < start+n {
			return t.u16(at + 6 + 2*(g-start))
		}
	case 2:
		n := t.u16(at + 2)
		if i, ok := sort.Find(n, func(i int) int { return inRange(t, at+4+6*i, g) }); ok {
			return t.u16(at + 4 + 6*i + 4)
		}
	}
	return 0
}

// inRange compares g with the range record at r, a first and a last glyph,
// as sort.Find wants: above zero when g comes after it, below when before.
func inRange(t *table, r, g int) int {
	switch {
	case g < t.u16(r):
		return -1
	case g > t.u16(r+2):
		return 1
	}
	return 0
}

// tabularOf is the tabular figure the font's GSUB table puts in place of
// each proportional one in Latin text: tnum's single substitutions (lookup
// type 1, or an extension of one). A font with no GSUB table puts none.
func tabularOf(gsub []byte) (map[uint16]uint16, error) {
	t := &table{b: gsub}
	out := make(map[uint16]uint16)
	if len(gsub) == 0 {
		return out, nil
	}
	for _, l := range featureLookups(t, latin, "tnum") {
		for from, to := range single(t, l) {
			if _, done := out[from]; !done {
				out[from] = to
			}
		}
	}
	if t.bad {
		return nil, fmt.Errorf("%w: its GSUB table runs past its end", errFont)
	}
	return out, nil
}

// single is the glyph lookup puts in place of each it replaces, when it is a
// single substitution (type 1, or an extension of one), each glyph taking
// the first of its subtables that covers it; nil when it is another kind.
func single(t *table, lookup int) map[uint16]uint16 {
	kind, subs := subtables(t, lookup, 7)
	if kind != 1 {
		return nil
	}
	out := make(map[uint16]uint16)
	for _, s := range subs {
		format := t.u16(s)
		for i, g := range coverage(t, s+t.u16(s+2)) {
			to := t.u16(s + 6 + 2*i)
			if format == 1 {
				to = (g + t.i16(s+4)) & 0xFFFF
			}
			from := uint16(g) //nolint:gosec // a glyph id, read as sixteen bits
			if _, done := out[from]; !done {
				out[from] = uint16(to) //nolint:gosec // as above
			}
		}
	}
	return out
}

// contextual is what a feature of a font's GSUB table puts in place of
// glyphs by what stands around them: its chaining context lookups (type 6,
// or an extension of one), in the order they apply, each its rules in the
// order they are tried.
type contextual struct {
	lookups []chainLookup
}

// chainLookup is one lookup: its rules, and every glyph that one of them
// begins at. None begins at most letters, and a document has thousands.
type chainLookup struct {
	rules  []chainRule
	begins glyphSet
}

// chainRule is one chaining context rule, written in its coverage-based
// format (3), the one Inter's are written in: which glyphs it takes in each
// place that it looks back over (the nearest first), in each that it
// changes, and in each that it looks ahead over; and the single
// substitutions it then makes, by where in the input each falls. A rule that
// matches and makes none still takes its place, which is how a font says a
// later rule does not apply there.
type chainRule struct {
	back, input, ahead []glyphSet
	calls              []chainCall
}

// chainCall is a substitution a rule makes: at which glyph of its input, and
// what the lookup it calls puts in place of each glyph (nothing, for a lookup
// of another kind, such as the ligatures that join -> into an arrow, which
// the documents leave as they are typed).
type chainCall struct {
	at   int
	with map[uint16]uint16
}

// contextualOf reads the contextual alternates (calt) of the font's GSUB
// table for Latin text: its chaining context rules. A rule written in
// another format is passed over, as is one with no input, and any other kind
// of lookup the feature holds; a font with no GSUB table, or no calt in it,
// has no rules. The glyphs of a rule are read here, once, as most rules look
// for the same ones.
func contextualOf(gsub []byte) (*contextual, error) {
	c := &contextual{}
	if len(gsub) == 0 {
		return c, nil
	}
	t := &table{b: gsub}
	singles := map[int]map[uint16]uint16{}
	sets := map[int]glyphSet{}
	for _, l := range featureLookups(t, latin, "calt") {
		kind, subs := subtables(t, l, 7)
		if kind != 6 {
			continue
		}
		var chain chainLookup
		for _, s := range subs {
			if t.u16(s) != 3 {
				continue
			}
			var r chainRule
			at := s + 2
			for _, list := range []*[]glyphSet{&r.back, &r.input, &r.ahead} {
				n := t.u16(at)
				for i := range n {
					from := s + t.u16(at+2+2*i)
					if _, done := sets[from]; !done {
						sets[from] = setOf(coverage(t, from))
					}
					*list = append(*list, sets[from])
				}
				at += 2 + 2*n
			}
			if len(r.input) == 0 {
				continue
			}
			chain.begins = chain.begins.and(r.input[0])
			for i := range t.u16(at) {
				lookup := t.u16(at + 4 + 4*i)
				if _, done := singles[lookup]; !done {
					singles[lookup] = single(t, lookup)
				}
				r.calls = append(r.calls, chainCall{at: t.u16(at + 2 + 4*i), with: singles[lookup]})
			}
			chain.rules = append(chain.rules, r)
		}
		c.lookups = append(c.lookups, chain)
	}
	if t.bad {
		return nil, fmt.Errorf("%w: its GSUB table runs past its end", errFont)
	}
	return c, nil
}

// apply makes the feature's substitutions in gs, a run of glyphs, as a
// shaper makes them: each lookup in turn over the whole run, trying its
// rules in order at each glyph; the first that matches makes its
// substitutions there, and the next glyph tried is the first after its
// input.
func (c *contextual) apply(gs []uint16) {
	for _, l := range c.lookups {
		for i := 0; i < len(gs); {
			i += l.at(gs, i)
		}
	}
}

// at makes the substitutions of the first rule that matches gs at i, when
// one does, and is how much further on the next glyph is tried.
func (l *chainLookup) at(gs []uint16, i int) int {
	if !l.begins.has(gs[i]) {
		return 1
	}
	for _, r := range l.rules {
		if !r.matches(gs, i) {
			continue
		}
		for _, call := range r.calls {
			if at := i + call.at; at < len(gs) {
				if to, ok := call.with[gs[at]]; ok {
					gs[at] = to
				}
			}
		}
		return len(r.input)
	}
	return 1
}

// matches reports whether the rule matches gs with its input starting at i.
func (r *chainRule) matches(gs []uint16, i int) bool {
	if i < len(r.back) || i+len(r.input)+len(r.ahead) > len(gs) {
		return false
	}
	for k, set := range r.back {
		if !set.has(gs[i-1-k]) {
			return false
		}
	}
	for k, set := range r.input {
		if !set.has(gs[i+k]) {
			return false
		}
	}
	for k, set := range r.ahead {
		if !set.has(gs[i+len(r.input)+k]) {
			return false
		}
	}
	return true
}

// forms are every glyph the rules may put in place of another, by the glyph
// they replace: what a copy of the font draws its alternates with.
func (c *contextual) forms() map[uint16]uint16 {
	out := map[uint16]uint16{}
	for _, l := range c.lookups {
		for _, r := range l.rules {
			for _, call := range r.calls {
				for from, to := range call.with {
					if _, done := out[from]; !done {
						out[from] = to
					}
				}
			}
		}
	}
	return out
}

// kerning is how a font's GPOS table spaces pairs of glyphs in Latin text:
// the kern feature's pair adjustment lookups (type 2, or an extension of
// one), each a list of subtables as offsets into the table.
type kerning struct {
	t       table
	lookups [][]int
}

// kerningOf reads the kerning of the font's GPOS table. A font with no GPOS
// table has none.
func kerningOf(gpos []byte) (*kerning, error) {
	k := &kerning{t: table{b: gpos}}
	if len(gpos) == 0 {
		return k, nil
	}
	for _, l := range featureLookups(&k.t, latin, "kern") {
		if kind, subs := subtables(&k.t, l, 9); kind == 2 {
			k.lookups = append(k.lookups, subs)
		}
	}
	if k.t.bad {
		return nil, fmt.Errorf("%w: its GPOS table runs past its end", errFont)
	}
	return k, nil
}

// pair is how much further the pen moves after glyph left when glyph right
// follows it, in font units, below zero to bring them together. It is what
// every lookup says of the pair, added together, each lookup taking its
// first subtable that has the pair, as a shaper does: a subtable of pairs
// has a pair it lists, and one of classes every pair whose first glyph it
// covers.
func (k *kerning) pair(left, right uint16) int {
	sum := 0
	for _, subs := range k.lookups {
		for _, s := range subs {
			if v, ok := k.inSubtable(s, int(left), int(right)); ok {
				sum += v
				break
			}
		}
	}
	return sum
}

// inSubtable is what the pair adjustment subtable at s says of the pair,
// and whether it has the pair at all. Only the first glyph's advance is read:
// it is what kerning moves.
func (k *kerning) inSubtable(s, left, right int) (int, bool) {
	t := &k.t
	i := covered(t, s+t.u16(s+2), left)
	if i < 0 {
		return 0, false
	}
	first, second := t.u16(s+4), t.u16(s+6)
	size := 2 * (bits.OnesCount16(uint16(first)) + bits.OnesCount16(uint16(second))) //nolint:gosec // value formats are sixteen bits
	switch t.u16(s) {
	case 1:
		set, rec := s+t.u16(s+10+2*i), 2+size
		j, ok := sort.Find(t.u16(set), func(j int) int { return right - t.u16(set+2+rec*j) })
		if !ok {
			return 0, false
		}
		return xAdvance(t, set+2+rec*j+2, first), true
	case 2:
		c1, c2 := class(t, s+t.u16(s+8), left), class(t, s+t.u16(s+10), right)
		if c1 >= t.u16(s+12) || c2 >= t.u16(s+14) {
			return 0, true
		}
		return xAdvance(t, s+16+(c1*t.u16(s+14)+c2)*size, first), true
	}
	return 0, false
}

// xAdvance is the advance adjustment of the value record at at, written in
// format, or zero when the format has none: it comes after the record's
// horizontal and vertical placements, when it has them.
func xAdvance(t *table, at, format int) int {
	if format&4 == 0 {
		return 0
	}
	return t.i16(at + 2*bits.OnesCount16(uint16(format&3))) //nolint:gosec // two bits
}
