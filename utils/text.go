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

import "unicode/utf8"

// Truncate is s cut to at most n bytes, never inside a character.
//
// A column sized in characters holds at most as many as it holds bytes, so n
// bytes always fit a column of n. Cutting by bytes alone can leave half a
// character at the end, which PostgreSQL refuses outright, and MySQL and
// MariaDB in strict mode: the row is never written, and whatever it records
// is lost with it.
func Truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
