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

package qr

import (
	"fmt"
	"strings"
	"testing"
)

// Each version's blocks fill exactly the modules its function patterns
// leave, less the remainder bits of ISO/IEC 18004 Table 1, and the two
// groups of a version are as the standard has them: alike in error
// correction, the second a data codeword longer.
func TestLevelMFillsEachVersion(t *testing.T) {
	remainderBits := func(v int) int {
		switch {
		case v == 1, v >= 7 && v <= 13, v >= 35:
			return 0
		case v <= 6:
			return 7
		case v >= 21 && v <= 27:
			return 4
		}
		return 3
	}
	for v := 1; v <= 40; v++ {
		t.Run(fmt.Sprint("version ", v), func(t *testing.T) {
			g := levelM[v]
			total := g[0].count*g[0].total + g[1].count*g[1].total
			free := 0
			for _, f := range newSymbol(v).function {
				if !f {
					free++
				}
			}
			if free != total*8+remainderBits(v) {
				t.Fatalf("%d modules for data, for %d codewords and %d remainder bits", free, total, remainderBits(v))
			}
			if g[0].count == 0 || g[0].data >= g[0].total {
				t.Fatalf("first group %+v", g[0])
			}
			if g[1].count > 0 && (g[1].total-g[1].data != g[0].total-g[0].data || g[1].data != g[0].data+1) {
				t.Fatalf("groups %+v and %+v", g[0], g[1])
			}
		})
	}
}

// Every version's alignment patterns are evenly spaced from the far edge
// in, with the gap nearest the timing pattern no wider than the rest, as
// Annex E describes them, but in version 32, where Table E.1 has it two
// modules wider.
func TestAlignmentPositions(t *testing.T) {
	if len(alignment[1]) != 0 {
		t.Fatal("version 1 has alignment patterns")
	}
	for v := 2; v <= 40; v++ {
		t.Run(fmt.Sprint("version ", v), func(t *testing.T) {
			p := alignment[v]
			if len(p) != v/7+2 || p[0] != 6 || p[len(p)-1] != symbolSize(v)-7 {
				t.Fatalf("positions %v", p)
			}
			step := p[len(p)-1] - p[len(p)-2]
			for i := 2; i < len(p); i++ {
				if p[i]-p[i-1] != step {
					t.Fatalf("positions %v are not evenly spaced", p)
				}
			}
			if step%2 != 0 || (p[1]-p[0])%2 != 0 || p[1]-p[0] > step && v != 32 || v == 32 && p[1]-p[0] != step+2 {
				t.Fatalf("positions %v", p)
			}
		})
	}
}

// The function patterns, in a finished code of every version: the three
// finder patterns with their separators, the timing patterns, the
// alignment patterns and the dark module.
func TestFunctionPatterns(t *testing.T) {
	for v := 1; v <= 40; v++ {
		t.Run(fmt.Sprint("version ", v), func(t *testing.T) {
			c := mustEncode(t, strings.Repeat("x", capacity(v)))
			n := c.Size()
			if c.version != v || n != 17+4*v {
				t.Fatalf("version %d, %d modules across", c.version, n)
			}
			for _, corner := range [][2]int{{3, 3}, {n - 4, 3}, {3, n - 4}} {
				for dy := -4; dy <= 4; dy++ {
					for dx := -4; dx <= 4; dx++ {
						x, y := corner[0]+dx, corner[1]+dy
						if x < 0 || y < 0 || x >= n || y >= n {
							continue
						}
						ring := max(dx, -dx, dy, -dy)
						if want := ring <= 1 || ring == 3; c.Dark(x, y) != want {
							t.Fatalf("finder at %v: module %d,%d is dark %v", corner, x, y, !want)
						}
					}
				}
			}
			for i := 8; i < n-8; i++ {
				if c.Dark(i, 6) != (i%2 == 0) || c.Dark(6, i) != (i%2 == 0) {
					t.Fatalf("timing pattern at %d", i)
				}
			}
			patterns := 0
			for _, y := range alignment[v] {
				for _, x := range alignment[v] {
					if x < 9 && y < 9 || x < 9 && y > n-10 || x > n-10 && y < 9 {
						continue
					}
					patterns++
					for dy := -2; dy <= 2; dy++ {
						for dx := -2; dx <= 2; dx++ {
							if want := max(dx, -dx, dy, -dy) != 1; c.Dark(x+dx, y+dy) != want {
								t.Fatalf("alignment at %d,%d: module %d,%d is dark %v", x, y, x+dx, y+dy, !want)
							}
						}
					}
				}
			}
			if k := len(alignment[v]); v > 1 && patterns != k*k-3 {
				t.Fatalf("%d alignment patterns, want %d", patterns, k*k-3)
			}
			if !c.Dark(8, n-8) {
				t.Fatal("the dark module is light")
			}
		})
	}
}

// The format information of level M (ISO/IEC 18004 Table C.1).
func TestFormatBits(t *testing.T) {
	want := []string{
		"101010000010010", "101000100100101", "101111001111100", "101101101001011",
		"100010111111001", "100000011001110", "100111110010111", "100101010100000",
	}
	for m, w := range want {
		t.Run(fmt.Sprint("mask ", m), func(t *testing.T) {
			if got := fmt.Sprintf("%015b", formatBits(m)); got != w {
				t.Fatalf("formatBits = %s, want %s", got, w)
			}
		})
	}
}

// Both copies of a code's format information read back as level M and the
// code's mask, a BCH(15,5) codeword once unmasked.
func TestFormatReadsBack(t *testing.T) {
	seen := map[int]bool{}
	for _, text := range []string{"", "a", "BillCycle", strings.Repeat("z", 100), strings.Repeat("0123456789", 50)} {
		c := mustEncode(t, text)
		n := c.Size()
		var first, second int
		for i := range 6 {
			first |= bit(c.Dark(8, i)) << i
		}
		first |= bit(c.Dark(8, 7))<<6 | bit(c.Dark(8, 8))<<7 | bit(c.Dark(7, 8))<<8
		for i := 9; i < 15; i++ {
			first |= bit(c.Dark(14-i, 8)) << i
		}
		for i := range 8 {
			second |= bit(c.Dark(n-1-i, 8)) << i
		}
		for i := 8; i < 15; i++ {
			second |= bit(c.Dark(8, n-15+i)) << i
		}
		plain := first ^ 0x5412
		if first != second || divide(plain, 0x537, 14, 10) != 0 || plain>>13 != 0 || plain>>10&7 != c.mask {
			t.Fatalf("%q: format %015b and %015b, mask %d", text, first, second, c.mask)
		}
		seen[c.mask] = true
	}
	if len(seen) < 2 {
		t.Fatal("every code had the same mask")
	}
}

// The version information of versions 7 to 40 (ISO/IEC 18004 Annex D): the
// version in the top six bits, a BCH(18,6) codeword, read back the same from
// both corners.
func TestVersionInformation(t *testing.T) {
	if versionBits(7) != 0x07C94 || versionBits(40) != 0x28C69 {
		t.Fatalf("versions 7 and 40 are %05X and %05X", versionBits(7), versionBits(40))
	}
	for v := 7; v <= 40; v++ {
		t.Run(fmt.Sprint("version ", v), func(t *testing.T) {
			b := versionBits(v)
			if b>>12 != v || divide(b, 0x1F25, 17, 12) != 0 {
				t.Fatalf("versionBits = %018b", b)
			}
			c := mustEncode(t, strings.Repeat("v", capacity(v)))
			n := c.Size()
			var topRight, bottomLeft int
			for i := range 18 {
				topRight |= bit(c.Dark(n-11+i%3, i/3)) << i
				bottomLeft |= bit(c.Dark(i/3, n-11+i%3)) << i
			}
			if topRight != b || bottomLeft != b {
				t.Fatalf("read %018b and %018b, want %018b", topRight, bottomLeft, b)
			}
		})
	}
}

// divide is the remainder of the polynomial over GF(2) whose coefficients
// are the bits of p, of degree at most top, divided by g, of degree deg.
func divide(p, g, top, deg int) int {
	for i := top; i >= deg; i-- {
		if p>>i&1 == 1 {
			p ^= g << (i - deg)
		}
	}
	return p
}

func bit(dark bool) int {
	if dark {
		return 1
	}
	return 0
}

// The eight masks over the top-left six by six modules, worked by hand
// from ISO/IEC 18004 Table 10, where i is the row and j the column.
func TestMasks(t *testing.T) {
	want := [8][6]string{
		{"101010", "010101", "101010", "010101", "101010", "010101"}, // (i+j) mod 2 = 0
		{"111111", "000000", "111111", "000000", "111111", "000000"}, // i mod 2 = 0
		{"100100", "100100", "100100", "100100", "100100", "100100"}, // j mod 3 = 0
		{"100100", "001001", "010010", "100100", "001001", "010010"}, // (i+j) mod 3 = 0
		{"111000", "111000", "000111", "000111", "111000", "111000"}, // (i div 2 + j div 3) mod 2 = 0
		{"111111", "100000", "100100", "101010", "100100", "100000"}, // ij mod 2 + ij mod 3 = 0
		{"111111", "111000", "110110", "101010", "101101", "100011"}, // (ij mod 2 + ij mod 3) mod 2 = 0
		{"101010", "000111", "100011", "010101", "111000", "011100"}, // ((i+j) mod 2 + ij mod 3) mod 2 = 0
	}
	for m, rows := range want {
		t.Run(fmt.Sprint("mask ", m), func(t *testing.T) {
			for y, row := range rows {
				for x, c := range row {
					if masked(m, x, y) != (c == '1') {
						t.Fatalf("row %d, column %d", y, x)
					}
				}
			}
		})
	}
}

// The mask chosen is the one of the eight that the penalty rules score
// lowest, the first of them on a tie.
func TestBestMaskIsLowest(t *testing.T) {
	for _, text := range []string{"BillCycle", strings.Repeat("ab", 60), strings.Repeat("Q", 400)} {
		c := mustEncode(t, text)
		var scores [8]int
		for m := range 8 {
			s := newSymbol(c.version)
			s.place(codewords(c.version, []byte(text)))
			s.mask(m)
			s.format(m)
			scores[m] = penalty(s.size, s.dark)
		}
		for m := range 8 {
			if scores[m] < scores[c.mask] || scores[m] == scores[c.mask] && m < c.mask {
				t.Fatalf("%q: mask %d chosen, scores %v", text, c.mask, scores)
			}
		}
	}
}
