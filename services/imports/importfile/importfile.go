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

// Package importfile is BillCycle's import file: a ZIP holding a manifest
// and one file of JSON lines for each kind of record, as
// docs/import-file.md documents it. It reads one strictly, saying what is
// wrong with it in words that name the file, the line and the field, and
// it writes one. It touches no database: the import reads with it, and
// whatever makes a file, a test or another program, writes with it, so
// that what is written and what is read cannot drift apart.
package importfile

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// Format is what a manifest says the file is.
	Format = "billcycle-import"
	// Version is the newest version of the file this BillCycle reads, and
	// the one it writes. Until BillCycle's first release version 1 may
	// change, as the schema may; from then on each release reads every
	// earlier version.
	Version = 1
	// ManifestName is the manifest's member.
	ManifestName = "manifest.json"
	// MaxUnpacked is the most a file may come to unpacked: far more than
	// any business's records come to, and little enough to read in memory.
	MaxUnpacked = 512 << 20
	// MaxLine is the longest a line may be. A document with as many lines
	// as one may have comes to a few hundred kilobytes.
	MaxLine = 1 << 20
	// MaxProblems is how many problems are kept to show; the rest are
	// counted. It keeps the list within what a text column holds on MySQL,
	// 64 KB, wherever the problems are kept.
	MaxProblems = 200
)

// Problem is one thing wrong with a file, which stops its import: where it
// is, as the member, the line and the record's id, each left out where it
// is not known, and what is wrong, as the end of a sentence.
type Problem struct {
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	ID   string `json:"id,omitempty"`
	Text string `json:"text"`
}

// String is the problem as a page lists it: "invoices.jsonl, line 12,
// inv-0012: its lines come to 99.99, not its subtotal of 100.00.", or the
// text alone, as a sentence, when it has no place in the file.
func (p Problem) String() string {
	var at []string
	if p.File != "" {
		at = append(at, p.File)
	}
	if p.Line > 0 {
		at = append(at, "line "+strconv.Itoa(p.Line))
	}
	if p.ID != "" {
		at = append(at, p.ID)
	}
	if len(at) == 0 {
		return capitalized(p.Text)
	}
	return strings.Join(at, ", ") + ": " + p.Text
}

// capitalized is s with its first letter a capital, as a sentence starts.
func capitalized(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// Problems are what stop an import: the first MaxProblems found, and how
// many more there were besides.
type Problems struct {
	List []Problem `json:"list"`
	More int       `json:"more,omitempty"`
}

// Add notes p, keeping it while fewer than MaxProblems are kept, and
// counting it otherwise.
func (ps *Problems) Add(p Problem) {
	if len(ps.List) < MaxProblems {
		ps.List = append(ps.List, p)
		return
	}
	ps.More++
}

// Count is how many problems were found, kept or not.
func (ps *Problems) Count() int { return len(ps.List) + ps.More }
