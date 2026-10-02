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

// codewords is what version v's modules carry for data: the bit stream
// (ISO/IEC 18004 7.4), cut into the version's blocks, each followed by its
// error correction (7.5), and the blocks interleaved (7.6), so that a smudge
// across neighbouring modules costs each block a little rather than one
// block all it can bear.
func codewords(v int, data []byte) []byte {
	var stream bits
	stream.add(0b0100, 4) // byte mode
	stream.add(len(data), countBits(v))
	for _, b := range data {
		stream.add(int(b), 8)
	}
	// The terminator. In byte mode the stream so far is four bits short of
	// a whole byte, and so is the room left in any version that holds it,
	// so its four zero bits always fit and end the stream on a byte.
	stream.add(0, 4)
	// The pad codewords fill what is left, in turn (7.4.10).
	for i := 0; len(stream.bytes) < dataCodewords(v); i++ {
		stream.bytes = append(stream.bytes, [2]byte{0xEC, 0x11}[i%2])
	}

	var blocks, checks [][]byte
	at := 0
	for _, g := range levelM[v] {
		divisor := generator(g.total - g.data)
		for range g.count {
			block := stream.bytes[at : at+g.data]
			at += g.data
			blocks = append(blocks, block)
			checks = append(checks, remainder(block, divisor))
		}
	}
	// A block of the second group has one more data codeword than one of
	// the first, which comes after every block's last shared one.
	out := make([]byte, 0, at+len(checks)*len(checks[0]))
	for i := range len(blocks[len(blocks)-1]) {
		for _, b := range blocks {
			if i < len(b) {
				out = append(out, b[i])
			}
		}
	}
	for i := range len(checks[0]) {
		for _, c := range checks {
			out = append(out, c[i])
		}
	}
	return out
}

// bits is a stream of bits, written from the most significant end of each
// byte.
type bits struct {
	bytes []byte
	n     int
}

// add writes the low count bits of v, most significant first.
func (s *bits) add(v, count int) {
	for i := count - 1; i >= 0; i-- {
		if s.n%8 == 0 {
			s.bytes = append(s.bytes, 0)
		}
		if v>>i&1 == 1 {
			s.bytes[len(s.bytes)-1] |= 0x80 >> (s.n % 8)
		}
		s.n++
	}
}

// mul is a times b in GF(256), the field QR codes' error correction is
// worked in: its elements are bytes, added by XOR, and a product is reduced
// by the field's polynomial x⁸+x⁴+x³+x²+1 (0x11D, the 1 of x⁸ falling off
// the byte).
func mul(a, b byte) byte {
	var p byte
	for ; b != 0; b >>= 1 {
		if b&1 == 1 {
			p ^= a
		}
		carry := a&0x80 != 0
		a <<= 1
		if carry {
			a ^= 0x1D
		}
	}
	return p
}

// generator is the generator polynomial for n error correction codewords,
// (x−α⁰)(x−α¹)…(x−αⁿ⁻¹) with α = 2, its n+1 coefficients from the highest
// power down. Subtracting is adding in GF(256), which is XOR.
func generator(n int) []byte {
	g := []byte{1}
	root := byte(1)
	for range n {
		next := make([]byte, len(g)+1)
		for j, c := range g {
			next[j] ^= c
			next[j+1] ^= mul(c, root)
		}
		g, root = next, mul(root, 2)
	}
	return g
}

// remainder is block's error correction codewords: the remainder of the
// block, read as a polynomial and multiplied by xⁿ, divided by generator g of
// degree n.
func remainder(block, g []byte) []byte {
	r := make([]byte, len(g)-1)
	for _, c := range block {
		factor := c ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= mul(g[i+1], factor)
		}
	}
	return r
}
