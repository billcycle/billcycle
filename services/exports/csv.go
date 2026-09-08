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

package exports

import (
	"bufio"
	"io"
	"strings"
)

// sheet writes rows as a CSV file, as the interface writes one when a list
// is exported (frontend/src/utils/csv.ts), byte for byte: the byte order
// mark first, by which a spreadsheet knows the file is UTF-8; every field in
// quotes, a quote in one doubled; and each row ended with CR LF. A test
// holds the two to the same cases (testdata/csv.json).
//
// A field that starts with =, +, -, @, a tab or a carriage return is
// started with an apostrophe, so that a spreadsheet shows it as the words it
// is rather than working it out as a formula: what is exported was typed by
// somebody, a customer's name or a note, and a formula in it could reach out
// of the sheet when it is opened. A field that is only a number, as an
// amount taken back is ("-40.63"), is left as it is: it is no formula, and
// with the apostrophe a spreadsheet would take it for words and leave it out
// of a sum.
type sheet struct {
	w    *bufio.Writer
	rows int
	err  error
}

// newSheet is a sheet writing into w, its byte order mark written.
func newSheet(w io.Writer) *sheet {
	s := &sheet{w: bufio.NewWriter(w)}
	_, s.err = s.w.WriteString("\uFEFF")
	return s
}

// row writes one row of fields. Once a write has failed, nothing more is
// written, and close says why.
func (s *sheet) row(fields ...string) {
	if s.err != nil {
		return
	}
	var b strings.Builder
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		if formula(f) {
			b.WriteByte('\'')
		}
		b.WriteString(strings.ReplaceAll(f, `"`, `""`))
		b.WriteByte('"')
	}
	b.WriteString("\r\n")
	_, s.err = s.w.WriteString(b.String())
	s.rows++
}

// close ends the file, a file of no rows with a line end as the interface
// ends one, and writes what is left of it.
func (s *sheet) close() error {
	if s.err == nil && s.rows == 0 {
		_, s.err = s.w.WriteString("\r\n")
	}
	if s.err != nil {
		return s.err
	}
	return s.w.Flush()
}

// formula is whether a spreadsheet would work field out as a formula: it
// starts with =, +, -, @, a tab or a carriage return, and is not a number
// taken away ("-40.63").
func formula(field string) bool {
	if field == "" || !strings.ContainsRune("=+-@\t\r", rune(field[0])) {
		return false
	}
	return !negative(field)
}

// negative is whether field is a minus sign and a number and nothing else,
// as an amount taken back is written: "-40.63", "-7"; not "-1." or "-.5".
func negative(field string) bool {
	whole, part, dotted := strings.Cut(field[1:], ".")
	if field[0] != '-' || !digits(whole) {
		return false
	}
	return !dotted || digits(part)
}

// digits is whether s is one digit or more and nothing else.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
