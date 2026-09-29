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

// group is a run of blocks of one size, as ISO/IEC 18004 Table 9 writes
// them: count blocks of total codewords each, data of them data and the rest
// error correction.
type group struct{ count, total, data int }

// levelM is how each version splits its codewords into blocks at error
// correction level M (ISO/IEC 18004 Table 9): one group of blocks, or two
// whose blocks differ by one data codeword. Every block of a version has as
// many error correction codewords as the others.
var levelM = [41][2]group{
	1:  {{1, 26, 16}},
	2:  {{1, 44, 28}},
	3:  {{1, 70, 44}},
	4:  {{2, 50, 32}},
	5:  {{2, 67, 43}},
	6:  {{4, 43, 27}},
	7:  {{4, 49, 31}},
	8:  {{2, 60, 38}, {2, 61, 39}},
	9:  {{3, 58, 36}, {2, 59, 37}},
	10: {{4, 69, 43}, {1, 70, 44}},
	11: {{1, 80, 50}, {4, 81, 51}},
	12: {{6, 58, 36}, {2, 59, 37}},
	13: {{8, 59, 37}, {1, 60, 38}},
	14: {{4, 64, 40}, {5, 65, 41}},
	15: {{5, 65, 41}, {5, 66, 42}},
	16: {{7, 73, 45}, {3, 74, 46}},
	17: {{10, 74, 46}, {1, 75, 47}},
	18: {{9, 69, 43}, {4, 70, 44}},
	19: {{3, 70, 44}, {11, 71, 45}},
	20: {{3, 67, 41}, {13, 68, 42}},
	21: {{17, 68, 42}},
	22: {{17, 74, 46}},
	23: {{4, 75, 47}, {14, 76, 48}},
	24: {{6, 73, 45}, {14, 74, 46}},
	25: {{8, 75, 47}, {13, 76, 48}},
	26: {{19, 74, 46}, {4, 75, 47}},
	27: {{22, 73, 45}, {3, 74, 46}},
	28: {{3, 73, 45}, {23, 74, 46}},
	29: {{21, 73, 45}, {7, 74, 46}},
	30: {{19, 75, 47}, {10, 76, 48}},
	31: {{2, 74, 46}, {29, 75, 47}},
	32: {{10, 74, 46}, {23, 75, 47}},
	33: {{14, 74, 46}, {21, 75, 47}},
	34: {{14, 74, 46}, {23, 75, 47}},
	35: {{12, 75, 47}, {26, 76, 48}},
	36: {{6, 75, 47}, {34, 76, 48}},
	37: {{29, 74, 46}, {14, 75, 47}},
	38: {{13, 74, 46}, {32, 75, 47}},
	39: {{40, 75, 47}, {7, 76, 48}},
	40: {{18, 75, 47}, {31, 76, 48}},
}

// alignment is the rows and columns each version's alignment patterns are
// centred on (ISO/IEC 18004 Annex E, Table E.1). A pattern sits wherever
// two of them cross, but on the finder patterns.
var alignment = [41][]int{
	2:  {6, 18},
	3:  {6, 22},
	4:  {6, 26},
	5:  {6, 30},
	6:  {6, 34},
	7:  {6, 22, 38},
	8:  {6, 24, 42},
	9:  {6, 26, 46},
	10: {6, 28, 50},
	11: {6, 30, 54},
	12: {6, 32, 58},
	13: {6, 34, 62},
	14: {6, 26, 46, 66},
	15: {6, 26, 48, 70},
	16: {6, 26, 50, 74},
	17: {6, 30, 54, 78},
	18: {6, 30, 56, 82},
	19: {6, 30, 58, 86},
	20: {6, 34, 62, 90},
	21: {6, 28, 50, 72, 94},
	22: {6, 26, 50, 74, 98},
	23: {6, 30, 54, 78, 102},
	24: {6, 28, 54, 80, 106},
	25: {6, 32, 58, 84, 110},
	26: {6, 30, 58, 86, 114},
	27: {6, 34, 62, 90, 118},
	28: {6, 26, 50, 74, 98, 122},
	29: {6, 30, 54, 78, 102, 126},
	30: {6, 26, 52, 78, 104, 130},
	31: {6, 30, 56, 82, 108, 134},
	32: {6, 34, 60, 86, 112, 138},
	33: {6, 30, 58, 86, 114, 142},
	34: {6, 34, 62, 90, 118, 146},
	35: {6, 30, 54, 78, 102, 126, 150},
	36: {6, 24, 50, 76, 102, 128, 154},
	37: {6, 28, 54, 80, 106, 132, 158},
	38: {6, 32, 58, 84, 110, 136, 162},
	39: {6, 26, 54, 82, 110, 138, 166},
	40: {6, 30, 58, 86, 114, 142, 170},
}

// symbolSize is how many modules version v is across: 21 for version 1, and
// four more for each version after it.
func symbolSize(v int) int {
	return 17 + 4*v
}

// dataCodewords is how many of version v's codewords carry data at level M.
func dataCodewords(v int) int {
	return levelM[v][0].count*levelM[v][0].data + levelM[v][1].count*levelM[v][1].data
}

// countBits is how long byte mode's character count is in version v
// (ISO/IEC 18004 Table 3).
func countBits(v int) int {
	if v <= 9 {
		return 8
	}
	return 16
}

// capacity is the most bytes version v holds at level M: its data
// codewords, less byte mode's four-bit indicator and its count.
func capacity(v int) int {
	return (dataCodewords(v)*8 - 4 - countBits(v)) / 8
}

// versionFor is the smallest version that holds n bytes at level M, or 0
// when none does.
func versionFor(n int) int {
	for v := 1; v <= 40; v++ {
		if n <= capacity(v) {
			return v
		}
	}
	return 0
}
