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

// The penalty rules' weights, N1 to N4 (ISO/IEC 18004 7.8.3.1).
const (
	n1 = 3
	n2 = 3
	n3 = 40
	n4 = 10
)

// penalty is how hard a reader might find the symbol of size modules
// across, by the four rules of ISO/IEC 18004 Table 11: long runs of one
// colour, blocks of one colour, shapes a reader could take for a finder
// pattern, and too much of one colour. Lower is better.
func penalty(size int, dark []bool) int {
	score := blockPenalty(size, dark) + balancePenalty(dark)
	for _, line := range lines(size, dark) {
		score += runPenalty(line) + finderPenalty(line)
	}
	return score
}

// lines is every row of the symbol, then every column, each module in order.
func lines(size int, dark []bool) [][]bool {
	out := make([][]bool, 0, 2*size)
	for y := range size {
		out = append(out, dark[y*size:(y+1)*size])
	}
	for x := range size {
		column := make([]bool, size)
		for y := range size {
			column[y] = dark[y*size+x]
		}
		out = append(out, column)
	}
	return out
}

// runPenalty is rule 1 for one row or column: each run of five or more
// modules of one colour scores N1, and one more for each module past five.
func runPenalty(line []bool) int {
	score, run := 0, 0
	end := func() {
		if run >= 5 {
			score += n1 + run - 5
		}
		run = 0
	}
	for i, dark := range line {
		if i > 0 && dark != line[i-1] {
			end()
		}
		run++
	}
	end()
	return score
}

// blockPenalty is rule 2: each square of two by two modules of one colour
// scores N2, overlapping squares each, so that a block of m by n modules
// scores N2 × (m−1) × (n−1), as the standard puts it.
func blockPenalty(size int, dark []bool) int {
	score := 0
	for y := 0; y+1 < size; y++ {
		for x := 0; x+1 < size; x++ {
			d := dark[y*size+x]
			if dark[y*size+x+1] == d && dark[(y+1)*size+x] == d && dark[(y+1)*size+x+1] == d {
				score += n2
			}
		}
	}
	return score
}

// finderPenalty is rule 3 for one row or column: each dark, light, three
// dark, light, dark, the 1:1:3:1:1 across a finder pattern's middle, with
// four light modules before it or after it, scores N3 once. Past the edge of
// the symbol is its quiet zone, which is light.
func finderPenalty(line []bool) int {
	score := 0
	for i := 0; i+7 <= len(line); i++ {
		if line[i] && !line[i+1] && line[i+2] && line[i+3] && line[i+4] && !line[i+5] && line[i+6] &&
			(light(line, i-4, i) || light(line, i+7, i+11)) {
			score += n3
		}
	}
	return score
}

// light reports whether line's modules from from up to to are all light,
// those past either end counting as light.
func light(line []bool, from, to int) bool {
	for i := max(from, 0); i < min(to, len(line)); i++ {
		if line[i] {
			return false
		}
	}
	return true
}

// balancePenalty is rule 4: N4 for each whole 5% that the share of dark
// modules is away from half (45% to 55% scores nothing, 40% to 45% scores
// N4, and so on).
func balancePenalty(dark []bool) int {
	n := 0
	for _, d := range dark {
		if d {
			n++
		}
	}
	// How far the share is from half, in steps of 5%: |n/total − ½| × 20.
	off := 20*n - 10*len(dark)
	return n4 * (max(off, -off) / len(dark))
}
