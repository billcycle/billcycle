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
	"bytes"
	"testing"
)

func TestMul(t *testing.T) {
	tests := []struct {
		name    string
		a, b    byte
		product byte
	}{
		{"by zero", 0x57, 0, 0},
		{"by one", 0x57, 1, 0x57},
		{"by two, no carry", 0x40, 2, 0x80},
		{"α⁸ is reduced by 0x11D", 0x80, 2, 0x1D},
		{"(x+1)² is x²+1", 3, 3, 5},
		{"α⁷ squared is α¹⁴", 0x80, 0x80, 0x13},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mul(tt.a, tt.b); got != tt.product || mul(tt.b, tt.a) != tt.product {
				t.Fatalf("mul(%#x, %#x) = %#x, want %#x", tt.a, tt.b, got, tt.product)
			}
		})
	}
	// α generates every non-zero element once before it comes back to 1.
	seen := map[byte]bool{}
	x := byte(1)
	for range 255 {
		if seen[x] {
			t.Fatalf("α's powers repeat %#x", x)
		}
		seen[x] = true
		x = mul(x, 2)
	}
	if x != 1 || seen[0] {
		t.Fatalf("α²⁵⁵ = %#x", x)
	}
}

func TestReedSolomon(t *testing.T) {
	// The generator for ten codewords, as integers, highest power first.
	want := []byte{1, 216, 194, 159, 111, 199, 94, 95, 113, 157, 193}
	if got := generator(10); !bytes.Equal(got, want) {
		t.Fatalf("generator(10) = %v, want %v", got, want)
	}
	// The worked example of the standard's Annex I: "01234567" in version
	// 1-M, sixteen data codewords and ten of error correction.
	data := []byte{0x10, 0x20, 0x0C, 0x56, 0x61, 0x80, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11}
	check := []byte{0xA5, 0x24, 0xD4, 0xC1, 0xED, 0x36, 0xC7, 0x87, 0x2C, 0x55}
	if got := remainder(data, generator(10)); !bytes.Equal(got, check) {
		t.Fatalf("remainder = % X, want % X", got, check)
	}
	// "HELLO WORLD" in version 1-M.
	data = []byte{32, 91, 11, 120, 209, 114, 220, 77, 67, 64, 236, 17, 236, 17, 236, 17}
	check = []byte{196, 35, 39, 119, 235, 215, 231, 226, 93, 23}
	if got := remainder(data, generator(10)); !bytes.Equal(got, check) {
		t.Fatalf("remainder = %v, want %v", got, check)
	}
}

func TestBits(t *testing.T) {
	var b bits
	b.add(0b0100, 4)
	b.add(3, 8)
	b.add(0xFF, 8)
	b.add(1, 1)
	if !bytes.Equal(b.bytes, []byte{0x40, 0x3F, 0xF8}) || b.n != 21 {
		t.Fatalf("bits = % X, %d long", b.bytes, b.n)
	}
}

// The codewords of a short text in version 1: byte mode, its count, the
// bytes, the terminator and the pad codewords, then the error correction.
func TestCodewords(t *testing.T) {
	words := codewords(1, []byte("Hi"))
	data := []byte{0x40, 0x24, 0x86, 0x90, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11}
	if len(words) != 26 || !bytes.Equal(words[:16], data) ||
		!bytes.Equal(words[16:], remainder(data, generator(10))) {
		t.Fatalf("codewords = % X", words)
	}
	// Version 10 has a count of sixteen bits. Its five blocks are
	// interleaved, so the first block's codewords are every fifth.
	words = codewords(10, []byte("Hi"))
	if first := []byte{words[0], words[5], words[10], words[15], words[20]}; !bytes.Equal(first,
		[]byte{0x40, 0x00, 0x24, 0x86, 0x90}) || len(words) != 346 {
		t.Fatalf("the first block begins % X", first)
	}
}
