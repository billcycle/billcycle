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

package taxes

import (
	"strconv"
	"strings"

	"github.com/billcycle/billcycle/apierr"
)

// A rate is kept in thousandths of a percent (models), and goes to and from
// admin as the percentage written out: 6.5% is "6.5", and 6500 kept.
const (
	// perPercent is how many of a rate's units make one percent.
	perPercent = 1000
	// maxRate is a hundred percent, more than any sales tax.
	maxRate = 100 * perPercent
	// rateDecimals are as many as any state gives (8.875%).
	rateDecimals = 3
)

// ParseRate reads a percentage as admin sends it: digits, with a point and up
// to three decimals, from 0 to 100. The field named is the one a refusal
// marks.
func ParseRate(field, typed string) (int, error) {
	t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(typed), "%"))
	whole, frac, _ := strings.Cut(t, ".")
	if whole == "" && frac == "" || !digits(whole) || !digits(frac) || len(frac) > rateDecimals {
		return 0, refusedRate(field)
	}
	// Past its leading zeros, a whole part over three digits is over 100,
	// and at most six digits in all are read, which no int overflows.
	if whole = strings.TrimLeft(whole, "0"); len(whole) > 3 {
		return 0, refusedRate(field)
	}
	n := 0
	for _, r := range whole + frac + strings.Repeat("0", rateDecimals-len(frac)) {
		n = n*10 + int(r-'0')
	}
	if n > maxRate {
		return 0, refusedRate(field)
	}
	return n, nil
}

// FormatRate is a rate as admin shows it: "6", "6.5", "8.875".
func FormatRate(rate int) string {
	s := strconv.Itoa(rate/perPercent) + "." + strconv.Itoa(perPercent + rate%perPercent)[1:]
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// digits reports whether s is decimal digits alone; empty is.
func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func refusedRate(field string) error {
	return invalid(field, "A rate is a percentage from 0 to 100, to three decimal places at most.")
}

// invalid is a refusal of the field named, which the form shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}
