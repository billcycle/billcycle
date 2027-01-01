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
	"strings"
	"testing"
)

// modules is a line or a square of modules written as 1s (dark) and 0s
// (light), rows one after another.
func modules(rows ...string) []bool {
	var out []bool
	for _, c := range strings.Join(rows, "") {
		out = append(out, c == '1')
	}
	return out
}

func TestRunPenalty(t *testing.T) {
	tests := []struct {
		line string
		want int
	}{
		{"1111", 0},
		{"11111", 3},
		{"111111", 4},
		{"0000000000", 8},
		{"11111000001", 6},
		{"0111110", 3},
		{"1010101010", 0},
		{"11110000", 0},
		{"0000011111111", 3 + 6},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			if got := runPenalty(modules(tt.line)); got != tt.want {
				t.Fatalf("runPenalty = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestBlockPenalty(t *testing.T) {
	tests := []struct {
		name string
		rows []string
		want int
	}{
		{"two by two, dark", []string{"11", "11"}, 3},
		{"two by two, light", []string{"00", "00"}, 3},
		{"two by two, mixed", []string{"10", "11"}, 0},
		{"three by three, one colour: N2 × 2 × 2", []string{"111", "111", "111"}, 12},
		{"four by four, one colour: N2 × 3 × 3", []string{"0000", "0000", "0000", "0000"}, 27},
		{"a checkerboard", []string{"101", "010", "101"}, 0},
		{"one dark block in a corner", []string{"110", "110", "001"}, 3},
		{"a dark block, and a light one two by three", []string{"1100", "1100", "0000", "1010"}, 3 + 3*1*2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := blockPenalty(len(tt.rows), modules(tt.rows...)); got != tt.want {
				t.Fatalf("blockPenalty = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFinderPenalty(t *testing.T) {
	tests := []struct {
		name, line string
		want       int
	}{
		{"four light after", "10111010000", 40},
		{"four light before", "00001011101", 40},
		{"light on both sides counts once", "000010111010000", 40},
		{"alone, with the quiet zone either side", "1011101", 40},
		{"the quiet zone makes up the four before", "010111010101", 40},
		{"two in a line", "1011101011101", 80},
		{"dark close on both sides", "1000101110100010", 0},
		{"the wrong ratio", "10011101", 0},
		{"too short", "101110", 0},
		{"light", "00000000000", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := finderPenalty(modules(tt.line)); got != tt.want {
				t.Fatalf("finderPenalty = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestBalancePenalty(t *testing.T) {
	tests := []struct {
		name string
		dark int
		want int
	}{
		{"none dark", 0, 100},
		{"44%", 11, 10},
		{"48%", 12, 0},
		{"52%", 13, 0},
		{"56%", 14, 10},
		{"60%", 15, 20},
		{"64%", 16, 20},
		{"68%", 17, 30},
		{"all dark", 25, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := strings.Repeat("1", tt.dark) + strings.Repeat("0", 25-tt.dark)
			if got := balancePenalty(modules(line)); got != tt.want {
				t.Fatalf("balancePenalty = %d, want %d", got, tt.want)
			}
		})
	}
}

// The four rules together, over every row and column.
func TestPenalty(t *testing.T) {
	light := strings.Repeat("0", 11)
	tests := []struct {
		name string
		rows []string
		want int
	}{
		// Ten runs of five (30), sixteen blocks (48), and none dark (100).
		{"five by five, light", []string{"00000", "00000", "00000", "00000", "00000"}, 178},
		// No runs, no blocks, no finder, and 13 of 25 dark.
		{"a checkerboard", []string{"10101", "01010", "10101", "01010", "10101"}, 0},
		// A finder's middle across the top, the rest light. Rule 1: rows 1
		// to 10 (10 × 9), the six light columns (6 × 9) and the five with a
		// dark top, ten light below it (5 × 8), 184. Rule 2: the 90 squares
		// below the top row and the 3 in it beside light, 279. Rule 3: the
		// top row, 40. Rule 4: 5 of 121 dark, nine steps of 5% from half, 90.
		{"a finder's middle", []string{
			"10111010000", light, light, light, light, light, light, light, light, light, light,
		}, 184 + 279 + 40 + 90},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := penalty(len(tt.rows), modules(tt.rows...)); got != tt.want {
				t.Fatalf("penalty = %d, want %d", got, tt.want)
			}
		})
	}
}
