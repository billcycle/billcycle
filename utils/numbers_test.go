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

package utils_test

import (
	"testing"

	"github.com/billcycle/billcycle/utils"
)

// A number kept in thousandths is written with the places it needs, the
// thousands marked, and a rate with its percent sign.
func TestNumbersInThousandths(t *testing.T) {
	tests := []struct {
		n             int64
		want, percent string
	}{
		{0, "0", "0%"},
		{5, "0.005", "0.005%"},
		{1000, "1", "1%"},
		{2500, "2.5", "2.5%"},
		{2900, "2.9", "2.9%"},
		{9975, "9.975", "9.975%"},
		{1250000, "1,250", "1,250%"},
		{1234567890, "1,234,567.89", "1,234,567.89%"},
		{100000000, "100,000", "100,000%"},
		{-1500, "-1.5", "-1.5%"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := utils.Thousandths(tt.n); got != tt.want {
				t.Errorf("Thousandths(%d) = %q, want %q", tt.n, got, tt.want)
			}
			if got := utils.Percent(int(tt.n)); got != tt.percent {
				t.Errorf("Percent(%d) = %q, want %q", tt.n, got, tt.percent)
			}
		})
	}
}

// A count is written with its thousands marked.
func TestWholeNumbers(t *testing.T) {
	for _, tt := range []struct {
		n    int
		want string
	}{
		{0, "0"},
		{8, "8"},
		{999, "999"},
		{1250, "1,250"},
		{1234567, "1,234,567"},
		{-1250, "-1,250"},
	} {
		t.Run(tt.want, func(t *testing.T) {
			if got := utils.Whole(tt.n); got != tt.want {
				t.Errorf("Whole(%d) = %q, want %q", tt.n, got, tt.want)
			}
		})
	}
}
