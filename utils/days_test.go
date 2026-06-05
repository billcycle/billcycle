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

func TestWriteDay(t *testing.T) {
	tests := []struct{ format, day, want string }{
		{"month_day_year", "2026-12-07", "Dec 7, 2026"},
		{"day_month_year", "2026-12-07", "7 Dec 2026"},
		{"numeric", "2026-12-07", "12/07/2026"},
		{"iso", "2026-12-07", "2026-12-07"},
		{"month_day_year", "2027-09-30", "Sep 30, 2027"},
		{"", "2026-12-07", "Dec 7, 2026"},
		{"month_day_year", "", ""},
		{"month_day_year", "soon", "soon"},
	}
	for _, tt := range tests {
		t.Run(tt.format+" "+tt.day, func(t *testing.T) {
			if got := utils.WriteDay(tt.format, tt.day); got != tt.want {
				t.Errorf("WriteDay(%q, %q) = %q, want %q", tt.format, tt.day, got, tt.want)
			}
		})
	}
}

// A day in the past, with its year, a day short, as a subject writes it,
// and short with its year, as a note beside a document's line does.
func TestFullAndMonthDay(t *testing.T) {
	tests := []struct{ day, full, short, year string }{
		{"2026-11-14", "November 14, 2026", "Nov 14", "Nov 14, 2026"},
		{"2027-01-01", "January 1, 2027", "Jan 1", "Jan 1, 2027"},
		{"", "", "", ""},
		{"soon", "soon", "soon", "soon"},
	}
	for _, tt := range tests {
		t.Run(tt.day, func(t *testing.T) {
			if got := utils.FullDay(tt.day); got != tt.full {
				t.Errorf("FullDay(%q) = %q, want %q", tt.day, got, tt.full)
			}
			if got := utils.MonthDay(tt.day); got != tt.short {
				t.Errorf("MonthDay(%q) = %q, want %q", tt.day, got, tt.short)
			}
			if got := utils.ShortDay(tt.day); got != tt.year {
				t.Errorf("ShortDay(%q) = %q, want %q", tt.day, got, tt.year)
			}
		})
	}
}

func TestLongDay(t *testing.T) {
	tests := []struct{ day, want string }{
		{"2026-12-22", "Tuesday, December 22"},
		{"2027-01-01", "Friday, January 1"},
		{"", ""},
		{"soon", "soon"},
	}
	for _, tt := range tests {
		t.Run(tt.day, func(t *testing.T) {
			if got := utils.LongDay(tt.day); got != tt.want {
				t.Errorf("LongDay(%q) = %q, want %q", tt.day, got, tt.want)
			}
		})
	}
}

// A bank payment's clearing day is counted in Mondays to Fridays, a holiday
// counted as any other weekday.
func TestBusinessDaysAfter(t *testing.T) {
	tests := []struct {
		name string
		day  string
		n    int
		want string
	}{
		{"from a Friday", "2026-12-04", 4, "2026-12-10"},
		{"from a Monday", "2026-12-07", 4, "2026-12-11"},
		{"from a Thursday, over a weekend", "2026-12-10", 4, "2026-12-16"},
		{"from a Saturday", "2026-12-12", 1, "2026-12-14"},
		{"from a Sunday", "2026-12-13", 4, "2026-12-17"},
		{"over the new year's holiday", "2026-12-31", 2, "2027-01-04"},
		{"none", "2026-12-07", 0, "2026-12-07"},
		{"not a day", "soon", 4, "soon"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := utils.BusinessDaysAfter(tt.day, tt.n); got != tt.want {
				t.Errorf("BusinessDaysAfter(%q, %d) = %q, want %q", tt.day, tt.n, got, tt.want)
			}
		})
	}
}
