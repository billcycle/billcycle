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

// symbol is a QR code while it is drawn: its modules, row by row, and which
// of them belong to a function pattern, which the data and the mask leave
// alone.
type symbol struct {
	size     int
	dark     []bool
	function []bool
}

// newSymbol is version v with its function patterns drawn (ISO/IEC 18004
// 6.3) and the modules for its format information set aside.
func newSymbol(v int) *symbol {
	n := symbolSize(v)
	s := &symbol{size: n, dark: make([]bool, n*n), function: make([]bool, n*n)}
	// The timing patterns run along row 6 and column 6, dark on the even
	// modules; the finder patterns drawn next cover their ends.
	for i := range n {
		s.set(6, i, i%2 == 0)
		s.set(i, 6, i%2 == 0)
	}
	s.finder(3, 3)
	s.finder(n-4, 3)
	s.finder(3, n-4)
	last := n - 7
	for _, y := range alignment[v] {
		for _, x := range alignment[v] {
			if (x == 6 && y == 6) || (x == 6 && y == last) || (x == last && y == 6) {
				continue
			}
			s.alignment(x, y)
		}
	}
	// The format information is drawn again once the mask is chosen; drawn
	// now, its modules are no place for data.
	s.format(0)
	if v >= 7 {
		s.version(v)
	}
	return s
}

// set makes the module at column x and row y part of a function pattern,
// dark or light.
func (s *symbol) set(x, y int, dark bool) {
	s.dark[y*s.size+x] = dark
	s.function[y*s.size+x] = true
}

// finder draws a finder pattern centred on column x and row y: a dark ring
// seven modules across, a light ring, and a dark square of three, with the
// light separator around it, as far as it lies within the symbol.
func (s *symbol) finder(x, y int) {
	for dy := -4; dy <= 4; dy++ {
		for dx := -4; dx <= 4; dx++ {
			if x+dx < 0 || x+dx >= s.size || y+dy < 0 || y+dy >= s.size {
				continue
			}
			ring := max(dx, -dx, dy, -dy)
			s.set(x+dx, y+dy, ring != 2 && ring != 4)
		}
	}
}

// alignment draws an alignment pattern centred on column x and row y: a dark
// ring five modules across, a light ring, and a dark module in the middle.
func (s *symbol) alignment(x, y int) {
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			s.set(x+dx, y+dy, max(dx, -dx, dy, -dy) != 1)
		}
	}
}

// formatBits is the format information for level M and mask (ISO/IEC 18004
// 7.9): the level's two bits, 00 for M, and the mask's three, followed by the
// ten bits of a BCH(15,5) code that lets a reader correct them, and XORed
// with 0x5412 so that they are never all light.
func formatBits(mask int) int {
	data := mask
	rem := data
	for range 10 {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	return (data<<10 | rem) ^ 0x5412
}

// format draws the format information for mask, twice: around the top-left
// finder pattern, and split between the other two, beside the one module
// that is always dark (ISO/IEC 18004 Figure 25). Bit 0 is the least
// significant.
func (s *symbol) format(mask int) {
	f := formatBits(mask)
	bit := func(i int) bool { return f>>i&1 == 1 }
	for i := range 6 {
		s.set(8, i, bit(i))
	}
	s.set(8, 7, bit(6))
	s.set(8, 8, bit(7))
	s.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		s.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		s.set(s.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		s.set(8, s.size-15+i, bit(i))
	}
	s.set(8, s.size-8, true)
}

// versionBits is the version information of version v (ISO/IEC 18004 7.10):
// six bits of the version, followed by the twelve of a BCH(18,6) code.
func versionBits(v int) int {
	rem := v
	for range 12 {
		rem = rem<<1 ^ (rem>>11)*0x1F25
	}
	return v<<12 | rem
}

// version draws version v's version information, which versions 7 and up
// carry twice: in six rows of three above the bottom-left finder pattern,
// and mirrored in six columns of three beside the top-right one.
func (s *symbol) version(v int) {
	b := versionBits(v)
	for i := range 18 {
		dark := b>>i&1 == 1
		s.set(s.size-11+i%3, i/3, dark)
		s.set(i/3, s.size-11+i%3, dark)
	}
}

// place lays codewords in the modules the function patterns leave, a bit at
// a time from the most significant (ISO/IEC 18004 7.7.3): up and down
// columns two modules wide, from the bottom-right corner, right to left,
// stepping over the timing pattern's column. The few modules left over, the
// remainder bits, stay light.
func (s *symbol) place(words []byte) {
	i := 0
	for right := s.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		// Upward in the first pair of columns and every other pair after,
		// counting the pairs as if the timing column were one more.
		up := (right+1)&2 == 0
		for k := range s.size {
			y := k
			if up {
				y = s.size - 1 - k
			}
			for _, x := range [2]int{right, right - 1} {
				if s.function[y*s.size+x] {
					continue
				}
				if i < len(words)*8 {
					s.dark[y*s.size+x] = words[i/8]>>(7-i%8)&1 == 1
				}
				i++
			}
		}
	}
}

// masked reports whether mask m turns the module at column x and row y over
// (ISO/IEC 18004 Table 10, where i is the row and j the column).
func masked(m, x, y int) bool {
	switch m {
	case 0:
		return (y+x)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (y+x)%3 == 0
	case 4:
		return (y/2+x/3)%2 == 0
	case 5:
		return y*x%2+y*x%3 == 0
	case 6:
		return (y*x%2+y*x%3)%2 == 0
	}
	return ((y+x)%2+y*x%3)%2 == 0
}

// mask turns over the modules mask m chooses, but those of the function
// patterns. A mask applied twice is no mask.
func (s *symbol) mask(m int) {
	for y := range s.size {
		for x := range s.size {
			if i := y*s.size + x; !s.function[i] && masked(m, x, y) {
				s.dark[i] = !s.dark[i]
			}
		}
	}
}

// bestMask is the mask whose symbol, format information drawn, the penalty
// rules score lowest; the first of those when several do.
func (s *symbol) bestMask() int {
	best, lowest := 0, 0
	for m := range 8 {
		s.mask(m)
		s.format(m)
		if p := penalty(s.size, s.dark); m == 0 || p < lowest {
			best, lowest = m, p
		}
		s.mask(m)
	}
	return best
}
