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

package taxes_test

import (
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/taxes"
)

// A rate is read as a person types a percentage, and anything that is not
// one from 0 to 100, to three decimals, is refused under the field named.
func TestParseRate(t *testing.T) {
	tests := []struct {
		typed string
		want  int
		ok    bool
	}{
		{"6", 6000, true},
		{"6.5", 6500, true},
		{"8.875", 8875, true},
		{" 7.25 % ", 7250, true},
		{"7.25%", 7250, true},
		{"0", 0, true},
		{"0.001", 1, true},
		{".5", 500, true},
		{"5.", 5000, true},
		{"0007.5", 7500, true},
		{"0000000000001", 1000, true},
		{"100", 100000, true},
		{"100.000", 100000, true},

		{"", 0, false},
		{"%", 0, false},
		{".", 0, false},
		{"100.001", 0, false},
		{"101", 0, false},
		{"1000", 0, false},
		{"1.2345", 0, false},
		{"6,5", 0, false},
		{"-1", 0, false},
		{"+5", 0, false},
		{"1e2", 0, false},
		{"5%%", 0, false},
		{"six", 0, false},
		{"٣", 0, false},
		{"6.5.1", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			got, err := taxes.ParseRate("locals.2.rate", tt.typed)
			if !tt.ok {
				e, ok := apierr.As(err)
				if !ok || e.Code != apierr.CodeValidation || e.Details["field"] != "locals.2.rate" ||
					e.Message != "A rate is a percentage from 0 to 100, to three decimal places at most." {
					t.Fatalf("ParseRate(%q) = %d, %v; want refused under locals.2.rate", tt.typed, got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("ParseRate(%q) = %d, %v; want %d", tt.typed, got, err, tt.want)
			}
		})
	}
}

// A rate is shown with as many decimals as it has, and no more.
func TestFormatRate(t *testing.T) {
	for rate, want := range map[int]string{
		0: "0", 1: "0.001", 500: "0.5", 6000: "6", 6250: "6.25", 6500: "6.5", 8875: "8.875",
		10000: "10", 10010: "10.01", 100000: "100",
	} {
		if got := taxes.FormatRate(rate); got != want {
			t.Errorf("FormatRate(%d) = %q, want %q", rate, got, want)
		}
		// And it reads back as itself.
		if back, err := taxes.ParseRate("rate", want); err != nil || back != rate {
			t.Errorf("ParseRate(FormatRate(%d)) = %d, %v", rate, back, err)
		}
	}
}
