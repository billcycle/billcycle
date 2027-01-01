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

import (
	"fmt"
	"strings"
)

// Thousandths is a number kept in thousandths, as a quantity and a rate are,
// written as English writes it, as Money writes amounts: with the places it
// needs and no more, up to three, the thousands marked ("1", "2.5",
// "1,250", "9.975"). The languages to come will bring their own marks.
func Thousandths(n int64) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	part := strings.TrimRight(fmt.Sprintf("%03d", n%1000), "0")
	if part == "" {
		return sign + grouped(n/1000)
	}
	return sign + grouped(n/1000) + "." + part
}

// Percent is a rate in thousandths of a percent as a percentage: "6%",
// "5.5%", "9.975%".
func Percent(thousandths int) string {
	return Thousandths(int64(thousandths)) + "%"
}

// Whole is a count as English writes it, its thousands marked: "8",
// "1,250".
func Whole(n int) string {
	if n < 0 {
		return "-" + grouped(-int64(n))
	}
	return grouped(int64(n))
}
