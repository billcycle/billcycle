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
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/bits"
	"slices"
)

// The fonts are the WOFF 1.0 files the pages load, from the same packages:
// each table of a TrueType font, compressed on its own. This file reads what
// laying out a PDF needs of one (its tables, which glyph draws each
// character, how far each glyph moves the pen, how tall the font stands) and
// writes a font back out with its characters mapped afresh, which is how
// tabular figures reach a PDF (opentype.go says why).

// errFont is a font that is not what it claims to be. The fonts are built
// into the program, so only a test, or a font swapped for a broken one,
// ever meets it.
var errFont = errors.New("malformed font")

// table reads big-endian numbers at offsets into a font table. A read past
// its end gives zero and marks the table bad rather than failing on the
// spot, so that a parser reads straight through a structure and checks once,
// at the end, whether any of it was missing.
type table struct {
	b   []byte
	bad bool
}

func (t *table) u16(at int) int {
	if at < 0 || at+2 > len(t.b) {
		t.bad = true
		return 0
	}
	return int(binary.BigEndian.Uint16(t.b[at:]))
}

func (t *table) i16(at int) int { return int(int16(t.u16(at))) } //nolint:gosec // reinterprets the two bytes as signed, as OpenType defines them

func (t *table) u32(at int) int {
	if at < 0 || at+4 > len(t.b) {
		t.bad = true
		return 0
	}
	return int(binary.BigEndian.Uint32(t.b[at:]))
}

func (t *table) tag(at int) string {
	if at < 0 || at+4 > len(t.b) {
		t.bad = true
		return ""
	}
	return string(t.b[at : at+4])
}

func (t *table) bytes(at, n int) []byte {
	if at < 0 || n < 0 || at+n > len(t.b) {
		t.bad = true
		return nil
	}
	return t.b[at : at+n]
}

// unwoff is the tables of the TrueType font a WOFF 1.0 file packs, by tag:
// each inflated when it was stored compressed, and checked to be the size the
// file says it was before it was packed.
func unwoff(woff []byte) (map[string][]byte, error) {
	w := table{b: woff}
	if w.tag(0) != "wOFF" || w.u32(4) != 0x00010000 {
		return nil, fmt.Errorf("%w: not a WOFF 1.0 file of a TrueType font", errFont)
	}
	n := w.u16(12)
	out := make(map[string][]byte, n)
	for i := range n {
		entry := 44 + 20*i
		tag := w.tag(entry)
		data := w.bytes(w.u32(entry+4), w.u32(entry+8))
		size := w.u32(entry + 12)
		if w.bad {
			return nil, fmt.Errorf("%w: a table runs past the end of the file", errFont)
		}
		if len(data) < size {
			inflated, err := inflate(data, size)
			if err != nil {
				return nil, fmt.Errorf("%w: table %s: %w", errFont, tag, err)
			}
			data = inflated
		}
		if len(data) != size {
			return nil, fmt.Errorf("%w: table %s is not the size the file says", errFont, tag)
		}
		out[tag] = data
	}
	return out, nil
}

// inflate is data unpacked with zlib, read to one byte past size so that a
// table that unpacks larger than it should is caught rather than cut short.
func inflate(data []byte, size int) ([]byte, error) {
	z, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(z, int64(size)+1))
}

// sfnt is a TrueType font file of tables: the table directory sorted by tag,
// then each table padded to four bytes, with the checksums a reader may
// check, the head table's whole-font adjustment among them.
func sfnt(tables map[string][]byte) []byte {
	tags := slices.Sorted(maps.Keys(tables))
	n := len(tags)
	power := 1
	for power*2 <= n {
		power *= 2
	}
	dir := make([]byte, 12+16*n)
	put16 := func(b []byte, at, v int) { binary.BigEndian.PutUint16(b[at:], uint16(v)) } //nolint:gosec // every value fits: a font has far fewer than 65536 tables
	binary.BigEndian.PutUint32(dir, 0x00010000)
	put16(dir, 4, n)
	put16(dir, 6, power*16)
	put16(dir, 8, bits.Len(uint(power))-1)
	put16(dir, 10, n*16-power*16)
	var body []byte
	headAt := -1
	for i, tag := range tags {
		data := tables[tag]
		at := len(dir) + len(body)
		if tag == "head" && len(data) >= 12 {
			// The adjustment is left out of every checksum, the whole font's
			// included, and written once that is known.
			data = slices.Clone(data)
			clear(data[8:12])
			headAt = at
		}
		entry := dir[12+16*i:]
		copy(entry, tag)
		binary.BigEndian.PutUint32(entry[4:], checksum(data))
		binary.BigEndian.PutUint32(entry[8:], uint32(at))         //nolint:gosec // a font of a few hundred kilobytes
		binary.BigEndian.PutUint32(entry[12:], uint32(len(data))) //nolint:gosec // as above
		body = append(body, data...)
		body = append(body, make([]byte, -len(data)&3)...)
	}
	font := append(dir, body...)
	if headAt >= 0 {
		binary.BigEndian.PutUint32(font[headAt+8:], 0xB1B0AFBA-checksum(font))
	}
	return font
}

// checksum is the sum of b as big-endian 32-bit words, the last padded with
// zeros, as the table directory wants it.
func checksum(b []byte) uint32 {
	var sum uint32
	for i := 0; i < len(b); i += 4 {
		var word [4]byte
		copy(word[:], b[i:])
		sum += binary.BigEndian.Uint32(word[:])
	}
	return sum
}

// cmapOf is which glyph draws each character, from the font's Windows
// Unicode map (platform 3, encoding 1) of format 4: the one the PDF writer
// reads, and all that a font of the Basic Multilingual Plane needs.
func cmapOf(b []byte) (map[rune]uint16, error) {
	t := table{b: b}
	at := -1
	for i := range t.u16(2) {
		if t.u16(4+8*i) == 3 && t.u16(6+8*i) == 1 {
			at = t.u32(8 + 8*i)
		}
	}
	if at < 0 || t.u16(at) != 4 {
		return nil, fmt.Errorf("%w: no Unicode character map of format 4", errFont)
	}
	segs := t.u16(at+6) / 2
	ends, starts, deltas, offsets := at+14, at+16+2*segs, at+16+4*segs, at+16+6*segs
	out := make(map[rune]uint16)
	for i := 0; i < segs && !t.bad; i++ {
		start, end := t.u16(starts+2*i), t.u16(ends+2*i)
		delta, ro := t.u16(deltas+2*i), t.u16(offsets+2*i)
		for c := start; c <= end && c != 0xFFFF; c++ {
			g := c
			if ro != 0 {
				// The glyph is read from the array the segment's offset points
				// into, from where the offset itself is kept.
				if g = t.u16(offsets + 2*i + ro + 2*(c-start)); g == 0 {
					continue
				}
			}
			if g = (g + delta) & 0xFFFF; g != 0 {
				out[rune(c)] = uint16(g) //nolint:gosec // masked to sixteen bits above
			}
		}
	}
	if t.bad {
		return nil, fmt.Errorf("%w: the character map runs past its table", errFont)
	}
	return out, nil
}

// cmapTable is a cmap table holding one Windows Unicode map of format 4,
// mapping each character of m to its glyph: a segment for each run of
// characters whose glyphs follow one another, then the segment every map
// ends with. Characters beyond the Basic Multilingual Plane, which format 4
// cannot hold, are left out; the fonts have none.
func cmapTable(m map[rune]uint16) []byte {
	type segment struct{ start, end, delta int }
	var segs []segment
	for _, c := range slices.Sorted(maps.Keys(m)) {
		if c < 0 || c >= 0xFFFF {
			continue
		}
		code, g := int(c), int(m[c])
		if last := len(segs) - 1; last >= 0 && segs[last].end == code-1 && (segs[last].delta+code)&0xFFFF == g {
			segs[last].end = code
			continue
		}
		segs = append(segs, segment{code, code, (g - code) & 0xFFFF})
	}
	segs = append(segs, segment{0xFFFF, 0xFFFF, 1})
	n := len(segs)
	power := 1
	for power*2 <= n {
		power *= 2
	}
	out := make([]byte, 12+16+8*n)
	put16 := func(at, v int) { binary.BigEndian.PutUint16(out[at:], uint16(v)) } //nolint:gosec // every value is sixteen bits by construction
	put16(2, 1)                                                                  // one map
	put16(4, 3)                                                                  // Windows
	put16(6, 1)                                                                  // Unicode
	binary.BigEndian.PutUint32(out[8:], 12)
	sub := 12
	put16(sub, 4)
	put16(sub+2, 16+8*n)
	put16(sub+6, 2*n)
	put16(sub+8, 2*power)
	put16(sub+10, bits.Len(uint(power))-1)
	put16(sub+12, 2*n-2*power)
	for i, s := range segs {
		put16(sub+14+2*i, s.end)
		put16(sub+16+2*n+2*i, s.start)
		put16(sub+16+4*n+2*i, s.delta)
	}
	return out
}

// metrics are what laying text out needs of a font, in its units: the em,
// how far the font rises above the baseline and falls below it, and how far
// each glyph moves the pen.
type metrics struct {
	upem     int
	ascent   int
	descent  int // below the baseline, so positive
	advances []int
}

// metricsOf reads the metrics from the font's tables. The rise and fall are
// the typographic ones when the font says to use them (OS/2's
// USE_TYPO_METRICS), and the horizontal header's otherwise, as a browser
// takes them.
func metricsOf(tables map[string][]byte) (metrics, error) {
	head, hhea := table{b: tables["head"]}, table{b: tables["hhea"]}
	os2, hmtx := table{b: tables["OS/2"]}, table{b: tables["hmtx"]}
	m := metrics{upem: head.u16(18), ascent: hhea.i16(4), descent: -hhea.i16(6)}
	if os2.u16(62)&0x80 != 0 {
		m.ascent, m.descent = os2.i16(68), -os2.i16(70)
	}
	n := hhea.u16(34)
	m.advances = make([]int, n)
	for i := range n {
		m.advances[i] = hmtx.u16(4 * i)
	}
	if head.bad || hhea.bad || os2.bad || hmtx.bad || m.upem == 0 || n == 0 {
		return metrics{}, fmt.Errorf("%w: its metrics are missing", errFont)
	}
	return m, nil
}

// advance is how far glyph g moves the pen. The glyphs after the last the
// metrics list all move it as far as that last one, as hmtx has it.
func (m metrics) advance(g uint16) int {
	return m.advances[min(int(g), len(m.advances)-1)]
}

// ink is how far glyph g's ink reaches below the baseline and above it in the
// font file data, in the font's units, the bottom below zero for a tail: the
// box at the head of its outline in the glyf table, which the loca table says
// where to find. A glyph with no outline, as a space has, has none, and nor
// does any glyph of a file without those tables.
func ink(data []byte, g uint16) (bottom, top int) {
	f := table{b: data}
	at := map[string]int{}
	for i := range f.u16(4) {
		entry := 12 + 16*i
		at[f.tag(entry)] = f.u32(entry + 8)
	}
	head, hasHead := at["head"]
	loca, hasLoca := at["loca"]
	glyf, hasGlyf := at["glyf"]
	if !hasHead || !hasLoca || !hasGlyf {
		return 0, 0
	}
	// The head table says whether loca holds half offsets or whole ones.
	var from, to int
	if f.u16(head+50) == 0 {
		from, to = 2*f.u16(loca+2*int(g)), 2*f.u16(loca+2*int(g)+2)
	} else {
		from, to = f.u32(loca+4*int(g)), f.u32(loca+4*int(g)+4)
	}
	if to <= from {
		return 0, 0
	}
	bottom, top = f.i16(glyf+from+4), f.i16(glyf+from+8)
	if f.bad {
		return 0, 0
	}
	return bottom, top
}
