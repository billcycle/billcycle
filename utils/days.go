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

package utils

import "time"

// layouts are how English writes a day in each of the date formats Settings ›
// General offers, as the pages write them: Dec 7, 2026; 7 Dec 2026;
// 12/07/2026; and 2026-12-07.
var layouts = map[string]string{
	"month_day_year": "Jan 2, 2006",
	"day_month_year": "2 Jan 2006",
	"numeric":        "01/02/2006",
	"iso":            "2006-01-02",
}

// WriteDay is a day kept as 2026-12-07 written in format, one of the date
// formats; any other is the first. What is not a day is left as it is.
func WriteDay(format, day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	layout, ok := layouts[format]
	if !ok {
		layout = layouts["month_day_year"]
	}
	return d.Format(layout)
}

// LongDay is a day kept as 2026-12-22 as a letter writes it, with its
// weekday and without its year: "Tuesday, December 22".
func LongDay(day string) string { return dayAs("Monday, January 2", day) }

// FullDay is a day kept as 2026-11-14 as a letter writes one in the past,
// with its year and without its weekday: "November 14, 2026".
func FullDay(day string) string { return dayAs("January 2, 2006", day) }

// MonthDay is a day kept as 2026-11-14 as a subject line writes it, short
// and without its year: "Nov 14".
func MonthDay(day string) string { return dayAs("Jan 2", day) }

// dayAs is a day kept as 2026-12-22 written in layout. What is not a day is
// left as it is.
func dayAs(layout, day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return d.Format(layout)
}
