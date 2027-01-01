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
	"maps"
	"math/bits"
	"slices"
	"strings"
	"testing"
)

// interTables are the tables of Inter's latin font at 400, as the program
// reads them.
func interTables(t *testing.T) map[string][]byte {
	t.Helper()
	woff, err := fontFiles.ReadFile("fonts/inter-latin-400-normal.woff")
	if err != nil {
		t.Fatal(err)
	}
	tables, err := unwoff(woff)
	if err != nil {
		t.Fatal(err)
	}
	return tables
}

func deflate(t *testing.T, b []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	z := zlib.NewWriter(&out)
	if _, err := z.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// A short read marks the table bad and gives zero, so that a parser can read
// straight through and check once.
func TestTableReadsPastItsEnd(t *testing.T) {
	for name, read := range map[string]func(*table) bool{
		"u16":      func(x *table) bool { return x.u16(3) == 0 },
		"negative": func(x *table) bool { return x.u16(-1) == 0 },
		"u32":      func(x *table) bool { return x.u32(1) == 0 },
		"tag":      func(x *table) bool { return x.tag(2) == "" },
		"bytes":    func(x *table) bool { return x.bytes(2, 3) == nil },
		"count":    func(x *table) bool { return x.bytes(0, -1) == nil },
	} {
		t.Run(name, func(t *testing.T) {
			x := &table{b: []byte{1, 2, 3, 4}}
			if !read(x) || !x.bad {
				t.Errorf("a read past the end gave a value, or left the table good")
			}
		})
	}
	x := &table{b: []byte{0xFF, 0xFE, 0, 0, 0, 1}}
	if x.i16(0) != -2 || x.u32(2) != 1 || x.tag(0) != "\xff\xfe\x00\x00" || x.bad {
		t.Errorf("reads within the table: i16 %d, u32 %d", x.i16(0), x.u32(2))
	}
}

func TestUnwoff(t *testing.T) {
	plain := []byte("a table stored as it is")
	packed := bytes.Repeat([]byte("a table worth packing "), 20)
	file := func(entries ...[3]any) []byte {
		head := be{}.tag("wOFF").u32(0x00010000).u32(0).u16(len(entries), 0).u32(0).u16(1, 0).u32(0).u32(0).u32(0).u32(0).u32(0)
		at := len(head) + 20*len(entries)
		var dir, data be
		for _, e := range entries {
			stored, size := e[1].([]byte), e[2].(int)
			dir = dir.tag(e[0].(string)).u32(at + len(data)).u32(len(stored)).u32(size).u32(0)
			data = data.raw(stored)
		}
		return append(append(head, dir...), data...)
	}

	got, err := unwoff(file([3]any{"head", plain, len(plain)}, [3]any{"glyf", deflate(t, packed), len(packed)}))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got["head"], plain) || !bytes.Equal(got["glyf"], packed) {
		t.Errorf("the tables came out as %q and %d bytes", got["head"], len(got["glyf"]))
	}

	for name, tt := range map[string]struct {
		woff []byte
		says string
	}{
		"another kind of file": {[]byte("OTTO and the rest of a font"), "not a WOFF 1.0 file"},
		"a CFF font":           {be{}.tag("wOFF").u32(0x4F54544F).raw(make([]byte, 40)), "not a WOFF 1.0 file"},
		"too short":            {[]byte("wOFF"), "not a WOFF 1.0 file"},
		"a table past the end": {file([3]any{"head", plain, len(plain)})[:60], "runs past the end"},
		"not zlib":             {file([3]any{"glyf", []byte("not packed at all"), 400}), "table glyf"},
		"packed short":         {file([3]any{"glyf", deflate(t, packed), len(packed) + 1}), "not the size"},
		"packed long":          {file([3]any{"glyf", deflate(t, packed), len(packed) - 1}), "not the size"},
		"stored long":          {file([3]any{"head", plain, len(plain) - 1}), "not the size"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := unwoff(tt.woff)
			if !errors.Is(err, errFont) || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("unwoff = %v, want an errFont saying %q", err, tt.says)
			}
		})
	}
}

// A font written back out has a sorted directory, each table where it says,
// padded to four bytes, its checksums, and the whole-font adjustment that
// makes the font sum to the magic number.
func TestSfnt(t *testing.T) {
	tables := interTables(t)
	font := sfnt(tables)
	f := table{b: font}
	n := f.u16(4)
	if n != len(tables) {
		t.Fatalf("%d tables, want %d", n, len(tables))
	}
	power := 1 << (bits.Len(uint(n)) - 1)
	if f.u16(6) != 16*power || 1<<f.u16(8) != power || f.u16(10) != 16*(n-power) {
		t.Errorf("search fields %d %d %d for %d tables", f.u16(6), f.u16(8), f.u16(10), n)
	}
	var tags []string
	for i := range n {
		e := 12 + 16*i
		tag, sum, at, size := f.tag(e), f.u32(e+4), f.u32(e+8), f.u32(e+12)
		tags = append(tags, tag)
		data := f.bytes(at, size)
		if at%4 != 0 {
			t.Errorf("%s starts at %d, not on four bytes", tag, at)
		}
		want := tables[tag]
		if tag == "head" {
			want = slices.Clone(want)
			copy(want[8:12], data[8:12])
			cleared := slices.Clone(data)
			clear(cleared[8:12])
			if uint32(sum) != checksum(cleared) { //nolint:gosec // a checksum read back
				t.Errorf("head's checksum leaves out the adjustment")
			}
		} else if uint32(sum) != checksum(data) { //nolint:gosec // as above
			t.Errorf("%s's checksum is %x", tag, sum)
		}
		if !bytes.Equal(data, want) {
			t.Errorf("%s is not as it was given", tag)
		}
	}
	if !slices.IsSorted(tags) {
		t.Errorf("the directory is not sorted: %v", tags)
	}
	if checksum(font) != 0xB1B0AFBA {
		t.Errorf("the font sums to %x", checksum(font))
	}

	// A font without a head table has no adjustment to make.
	small := sfnt(map[string][]byte{"cmap": {1, 2, 3}})
	if len(small) != 12+16+4 || binary.BigEndian.Uint16(small[4:]) != 1 {
		t.Errorf("a font of one table is %d bytes", len(small))
	}
}

func TestChecksumPadsTheLastWord(t *testing.T) {
	if got := checksum([]byte{0, 0, 0, 1, 0x80}); got != 0x80000001 {
		t.Errorf("checksum = %x", got)
	}
}

// format4 is a cmap table of one map, at platform and encoding, of format 4
// with the segments given, each its first and last character, delta and
// range offset, then glyphs, the array the offsets point into.
func format4(platform, encoding int, segs [][4]int, glyphs ...int) []byte {
	n := len(segs)
	sub := be{}.u16(4, 16+8*n+2*len(glyphs), 0, 2*n, 0, 0, 0)
	for _, s := range segs {
		sub = sub.u16(s[1])
	}
	sub = sub.u16(0)
	for _, s := range segs {
		sub = sub.u16(s[0])
	}
	for _, s := range segs {
		sub = sub.u16(s[2] & 0xFFFF)
	}
	for _, s := range segs {
		sub = sub.u16(s[3])
	}
	sub = sub.u16(glyphs...)
	return be{}.u16(0, 1, platform, encoding).u32(12).raw(sub)
}

func TestCmapOf(t *testing.T) {
	glyphs, err := cmapOf(interTables(t)["cmap"])
	if err != nil {
		t.Fatal(err)
	}
	if glyphs['A'] == 0 || glyphs['0'] == 0 || glyphs['€'] == 0 {
		t.Errorf("Inter maps A to %d, 0 to %d, € to %d", glyphs['A'], glyphs['0'], glyphs['€'])
	}

	// A map reading glyphs from its array, where a zero is a character
	// with no glyph, and one adding its delta. The first segment's range
	// offset is from where it is kept to the array, which starts three
	// offsets on.
	m := format4(3, 1, [][4]int{
		{'a', 'c', 0, 2 * 3},
		{'x', 'y', 100 - 'x', 0},
		{0xFFFF, 0xFFFF, 1, 0},
	}, 7, 0, 9)
	got, err := cmapOf(m)
	if err != nil {
		t.Fatal(err)
	}
	want := map[rune]uint16{'a': 7, 'c': 9, 'x': 100, 'y': 101}
	if !maps.Equal(got, want) {
		t.Errorf("cmapOf = %v, want %v", got, want)
	}

	for name, b := range map[string][]byte{
		"no Windows Unicode map": format4(0, 3, [][4]int{{0xFFFF, 0xFFFF, 1, 0}}),
		"another format":         be{}.u16(0, 1, 3, 1).u32(12).u16(6, 0, 0),
		"cut short":              m[:30],
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := cmapOf(b); !errors.Is(err, errFont) {
				t.Errorf("cmapOf = %v, want errFont", err)
			}
		})
	}
}

// A map written out reads back as it was, runs of glyphs that follow one
// another in one segment, and characters beyond the Basic Multilingual
// Plane left out.
func TestCmapTable(t *testing.T) {
	m := map[rune]uint16{' ': 3, '!': 4, '"': 5, 'A': 36, 'B': 40, 'C': 41, '€': 300, 0xFFFE: 9, 0x1F600: 12}
	got, err := cmapOf(cmapTable(m))
	if err != nil {
		t.Fatal(err)
	}
	delete(m, 0x1F600)
	if !maps.Equal(got, m) {
		t.Errorf("read back %v, want %v", got, m)
	}
	// Space to quotation mark is one segment, A another, B and C a third,
	// the euro a fourth, U+FFFE a fifth, and the end the last.
	if segs := binary.BigEndian.Uint16(cmapTable(m)[12+6:]) / 2; segs != 6 {
		t.Errorf("%d segments, want 6", segs)
	}
	if empty, err := cmapOf(cmapTable(nil)); err != nil || len(empty) != 0 {
		t.Errorf("an empty map reads back as %v, %v", empty, err)
	}
}

func TestMetricsOf(t *testing.T) {
	tables := interTables(t)
	m, err := metricsOf(tables)
	if err != nil {
		t.Fatal(err)
	}
	// Inter says to use its typographic rise and fall.
	if m.upem != 2048 || m.ascent != 1984 || m.descent != 494 {
		t.Errorf("Inter's metrics are %d, %d and %d", m.upem, m.ascent, m.descent)
	}
	if last := uint16(len(m.advances) - 1); m.advance(last+40) != m.advance(last) {
		t.Errorf("a glyph after the last listed moves the pen %d, not %d", m.advance(last+40), m.advance(last))
	}

	// A font that does not say so takes the horizontal header's.
	os2 := slices.Clone(tables["OS/2"])
	binary.BigEndian.PutUint16(os2[62:], binary.BigEndian.Uint16(os2[62:])&^0x80)
	binary.BigEndian.PutUint16(os2[68:], 900)
	hhea := slices.Clone(tables["hhea"])
	binary.BigEndian.PutUint16(hhea[4:], 1900)
	hheaOwn := maps.Clone(tables)
	hheaOwn["OS/2"], hheaOwn["hhea"] = os2, hhea
	if m, err := metricsOf(hheaOwn); err != nil || m.ascent != 1900 {
		t.Errorf("the horizontal header's rise is %d (%v), want 1900", m.ascent, err)
	}

	noMetrics := slices.Clone(tables["hhea"])
	binary.BigEndian.PutUint16(noMetrics[34:], 0)
	noEm := slices.Clone(tables["head"])
	binary.BigEndian.PutUint16(noEm[18:], 0)
	for name, change := range map[string]func(map[string][]byte){
		"no hmtx":           func(t map[string][]byte) { delete(t, "hmtx") },
		"no head":           func(t map[string][]byte) { delete(t, "head") },
		"no OS/2":           func(t map[string][]byte) { delete(t, "OS/2") },
		"no advances":       func(t map[string][]byte) { t["hhea"] = noMetrics },
		"no em":             func(t map[string][]byte) { t["head"] = noEm },
		"advances cut off":  func(t map[string][]byte) { t["hmtx"] = t["hmtx"][:8] },
		"header cut off":    func(t map[string][]byte) { t["hhea"] = t["hhea"][:20] },
		"OS/2 too short":    func(t map[string][]byte) { t["OS/2"] = t["OS/2"][:40] },
		"head too short":    func(t map[string][]byte) { t["head"] = t["head"][:10] },
		"hhea without hmtx": func(t map[string][]byte) { t["hmtx"] = nil },
	} {
		t.Run(name, func(t *testing.T) {
			broken := maps.Clone(tables)
			change(broken)
			if _, err := metricsOf(broken); !errors.Is(err, errFont) {
				t.Errorf("metricsOf = %v, want errFont", err)
			}
		})
	}
}

// The ink of a glyph reaches as far as the box at the head of its outline
// says, in the font's units, whether loca holds half offsets or whole ones;
// a glyph with no outline, one the font has not, or a file with no outlines,
// has none.
func TestInk(t *testing.T) {
	s := service(t)
	shoulders := s.faces.stamp.fonts[0]
	if bottom, top := ink(shoulders.data, shoulders.glyphs['H']); bottom != 0 || top != 1600 {
		t.Errorf("Big Shoulders' H reaches from %d to %d", bottom, top)
	}
	if bottom, top := ink(shoulders.data, shoulders.glyphs['Q']); bottom >= 0 || top <= 1600 {
		t.Errorf("a Q's tail and bowl reach from %d to %d", bottom, top)
	}
	japanese := s.faces.inter[400].drawing('\u5c71')
	if bottom, top := ink(japanese.data, japanese.glyphs['\u5c71']); bottom >= 0 || top <= 700 || top > 1160 {
		t.Errorf("a Chinese character reaches from %d to %d", bottom, top)
	}
	headless := map[string][]byte{"cmap": {0, 0, 0, 0}}
	// A loca whose outline begins past the end of the file.
	long := make([]byte, 54)
	long[51] = 1
	past := map[string][]byte{"head": long, "loca": be{}.u32(1 << 30).u32(1<<30 + 10), "glyf": {}}
	for name, c := range map[string]struct {
		data []byte
		g    uint16
	}{
		"a space":                  {shoulders.data, shoulders.glyphs[' ']},
		"a glyph the font has not": {shoulders.data, 0xffff},
		"no data":                  {nil, 1},
		"no outlines":              {sfnt(headless), 1},
		"an outline past the file": {sfnt(past), 0},
	} {
		if bottom, top := ink(c.data, c.g); bottom != 0 || top != 0 {
			t.Errorf("%s has ink from %d to %d", name, bottom, top)
		}
	}
}
