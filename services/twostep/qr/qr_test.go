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
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func mustEncode(t *testing.T, text string) *Code {
	t.Helper()
	c, err := Encode(text)
	if err != nil {
		t.Fatalf("Encode(%d bytes) = %v", len(text), err)
	}
	return c
}

// The most bytes each version holds at level M, ISO/IEC 18004 Table 7.
var mostBytes = [41]int{0,
	14, 26, 42, 62, 84, 106, 122, 152, 180, 213, 251, 287, 331, 362, 412, 450, 504, 560, 624, 666,
	711, 779, 857, 911, 997, 1059, 1125, 1190, 1264, 1370, 1452, 1538, 1628, 1722, 1809, 1911, 1989, 2099, 2213, 2331,
}

// Each version holds as many bytes as the standard says, and one more
// takes the next version, or past version 40 is ErrTooLong.
func TestCapacityEdges(t *testing.T) {
	for v := 1; v <= 40; v++ {
		t.Run(fmt.Sprint("version ", v), func(t *testing.T) {
			if capacity(v) != mostBytes[v] {
				t.Fatalf("capacity = %d, want %d", capacity(v), mostBytes[v])
			}
			if c := mustEncode(t, strings.Repeat("a", mostBytes[v])); c.version != v {
				t.Fatalf("%d bytes took version %d", mostBytes[v], c.version)
			}
			if v == 40 {
				return
			}
			if c := mustEncode(t, strings.Repeat("a", mostBytes[v]+1)); c.version != v+1 {
				t.Fatalf("%d bytes took version %d", mostBytes[v]+1, c.version)
			}
		})
	}
	if c, err := Encode(strings.Repeat("a", 2332)); !errors.Is(err, ErrTooLong) || c != nil {
		t.Fatalf("2,332 bytes = %v, %v", c, err)
	}
	if c := mustEncode(t, ""); c.version != 1 || read(t, c) != "" {
		t.Fatal("nothing is not an empty version 1")
	}
}

// Every version reads back as what was encoded, by a reader written apart
// from the encoder: modules in the order of ISO/IEC 18004 7.7.3, the mask
// the format information names taken off, the blocks put back together and
// each found whole by its syndromes, and byte mode's text taken out.
func TestReadsBack(t *testing.T) {
	for v := 1; v <= 40; v++ {
		lo := 1
		if v > 1 {
			lo = mostBytes[v-1] + 1
		}
		for _, n := range []int{lo, (lo + mostBytes[v]) / 2, mostBytes[v]} {
			t.Run(fmt.Sprintf("version %d, %d bytes", v, n), func(t *testing.T) {
				text := sample(n, v)
				c := mustEncode(t, text)
				if c.version != v {
					t.Fatalf("version %d", c.version)
				}
				if got := read(t, c); got != text {
					t.Fatalf("read back %q", got)
				}
			})
		}
	}
}

// sample is n bytes of every value a byte can take, beginning at seed.
func sample(n, seed int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(seed*7 + i*31)
	}
	return string(b)
}

// read reads c as a QR code reader would, failing t where c is not what the
// standard asks.
func read(t *testing.T, c *Code) string {
	t.Helper()
	n := c.Size()
	format := 0
	for i := range 8 {
		format |= bit(c.Dark(n-1-i, 8)) << i
	}
	for i := 8; i < 15; i++ {
		format |= bit(c.Dark(8, n-15+i)) << i
	}
	mask := (format ^ 0x5412) >> 10 & 7

	// The data modules, two columns at a time from the right, upward first.
	function := newSymbol(c.version).function
	var stream []bool
	up := true
	for right := n - 1; right > 0; right -= 2 {
		if right == 6 {
			right--
		}
		for k := range n {
			y := k
			if up {
				y = n - 1 - k
			}
			for x := right; x >= right-1; x-- {
				if !function[y*n+x] {
					stream = append(stream, c.Dark(x, y) != masked(mask, x, y))
				}
			}
		}
		up = !up
	}
	words := make([]byte, len(stream)/8)
	for i := range words {
		for j := range 8 {
			words[i] = words[i]<<1 | byte(bit(stream[i*8+j]))
		}
	}
	for _, rest := range stream[len(words)*8:] {
		if rest {
			t.Fatal("a remainder bit is dark")
		}
	}

	// The blocks, taken back out of the interleaving.
	var sizes []int
	ec := 0
	for _, g := range levelM[c.version] {
		for range g.count {
			sizes = append(sizes, g.data)
			ec = g.total - g.data
		}
	}
	blocks := make([][]byte, len(sizes))
	k := 0
	for i := range sizes[len(sizes)-1] {
		for b := range blocks {
			if i < sizes[b] {
				blocks[b] = append(blocks[b], words[k])
				k++
			}
		}
	}
	for range ec {
		for b := range blocks {
			blocks[b] = append(blocks[b], words[k])
			k++
		}
	}
	if k != len(words) {
		t.Fatalf("%d codewords for %d modules", k, len(stream))
	}
	// A whole block, read as a polynomial, is zero at α⁰ to αᵉᶜ⁻¹.
	var data []byte
	for b, block := range blocks {
		root := byte(1)
		for range ec {
			s := byte(0)
			for _, w := range block {
				s = mul(s, root) ^ w
			}
			if s != 0 {
				t.Fatalf("block %d does not check", b)
			}
			root = mul(root, 2)
		}
		data = append(data, block[:sizes[b]]...)
	}

	// Byte mode's segment, the terminator and the pad codewords.
	var r bits
	r.bytes = data
	take := func(count int) int {
		v := 0
		for range count {
			v = v<<1 | int(r.bytes[r.n/8]>>(7-r.n%8)&1)
			r.n++
		}
		return v
	}
	if mode := take(4); mode != 0b0100 {
		t.Fatalf("mode %04b", mode)
	}
	text := make([]byte, take(countBits(c.version)))
	for i := range text {
		text[i] = byte(take(8))
	}
	if take(4) != 0 {
		t.Fatal("no terminator")
	}
	for i, pad := range data[r.n/8:] {
		if pad != [2]byte{0xEC, 0x11}[i%2] {
			t.Fatalf("pad codeword %d is %#x", i, pad)
		}
	}
	return string(text)
}

func TestSizeAndDark(t *testing.T) {
	c := mustEncode(t, "BillCycle")
	if c.Size() != 21 {
		t.Fatalf("Size = %d", c.Size())
	}
	tests := []struct {
		name string
		x, y int
		want bool
	}{
		{"the top-left corner", 0, 0, true},
		{"inside the finder's light ring", 1, 1, false},
		{"the finder's middle", 3, 3, true},
		{"the separator", 7, 0, false},
		{"the bottom-right corner's row, past the edge", 21, 20, false},
		{"above the code", 0, -1, false},
		{"left of the code", -1, 0, false},
		{"below the code", 0, 21, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.Dark(tt.x, tt.y); got != tt.want {
				t.Fatalf("Dark(%d, %d) = %v", tt.x, tt.y, got)
			}
		})
	}
}

// The SVG is one white square, the quiet zone around the code, and one
// black path that draws each run of dark modules in a row as a rectangle,
// which, drawn back into modules, is the code.
func TestSVG(t *testing.T) {
	for _, text := range []string{"BillCycle", strings.Repeat("svg", 100)} {
		c := mustEncode(t, text)
		svg := c.SVG()
		var doc struct {
			XMLName xml.Name `xml:"http://www.w3.org/2000/svg svg"`
			ViewBox string   `xml:"viewBox,attr"`
			Shape   string   `xml:"shape-rendering,attr"`
			Width   string   `xml:"width,attr"`
			Rect    []struct {
				Width  string `xml:"width,attr"`
				Height string `xml:"height,attr"`
				Fill   string `xml:"fill,attr"`
			} `xml:"rect"`
			Path []struct {
				Fill string `xml:"fill,attr"`
				D    string `xml:"d,attr"`
			} `xml:"path"`
		}
		if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
			t.Fatal(err)
		}
		across := strconv.Itoa(c.Size() + 8)
		if doc.ViewBox != "0 0 "+across+" "+across || doc.Shape != "crispEdges" || doc.Width != "" {
			t.Fatalf("svg attributes %q, %q, width %q", doc.ViewBox, doc.Shape, doc.Width)
		}
		if len(doc.Rect) != 1 || doc.Rect[0].Width != across || doc.Rect[0].Height != across ||
			doc.Rect[0].Fill != "#fff" || len(doc.Path) != 1 || doc.Path[0].Fill != "#000" {
			t.Fatalf("svg %s", svg[:200])
		}

		drawn := map[[2]int]bool{}
		runs := regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-(\d+)z`)
		if leftover := runs.ReplaceAllString(doc.Path[0].D, ""); leftover != "" {
			t.Fatalf("the path has %q besides rectangles", leftover)
		}
		previous := [2]int{-1, -1}
		for _, m := range runs.FindAllStringSubmatch(doc.Path[0].D, -1) {
			x, _ := strconv.Atoi(m[1])
			y, _ := strconv.Atoi(m[2])
			w, _ := strconv.Atoi(m[3])
			if m[3] != m[4] || w < 1 {
				t.Fatalf("a run %q", m[0])
			}
			// Runs are separate: the next in a row begins past a light module.
			if y == previous[1] && x <= previous[0] {
				t.Fatalf("runs meet at %d,%d", x, y)
			}
			previous = [2]int{x + w, y}
			for i := range w {
				drawn[[2]int{x + i - 4, y - 4}] = true
			}
		}
		for y := -4; y < c.Size()+4; y++ {
			for x := -4; x < c.Size()+4; x++ {
				if drawn[[2]int{x, y}] != c.Dark(x, y) {
					t.Fatalf("module %d,%d is drawn %v", x, y, drawn[[2]int{x, y}])
				}
			}
		}
	}
}
