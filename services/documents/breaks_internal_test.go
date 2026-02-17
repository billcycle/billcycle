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

package documents

import (
	"strings"
	"testing"
)

// TestPieces holds where Chrome broke each string, set in a box no wider
// than nothing so that it took every break it could: the answer a line
// breaks to on the screen, which the PDF must give too.
func TestPieces(t *testing.T) {
	for s, want := range map[string]string{
		// Spaces, and what never breaks.
		"Website care, December":           "Website |care, |December",
		"foo/bar":                          "foo/bar",
		"https://x.example/a/b":            "https://x.example/a/b",
		"a.b":                              "a.b",
		"5.5%":                             "5.5%",
		"$1,860.00":                        "$1,860.00",
		"a(b)":                             "a(b)",
		"Hosting (annual)":                 "Hosting |(annual)",
		"( a":                              "( |a",
		"\u00aba\u00bb b":                  "\u00aba\u00bb |b",
		"a\u00a0b c":                       "a\u00a0b |c",
		"5\u00a0%":                         "5\u00a0%",
		"x\u202fy":                         "x\u202fy",
		"a\u2007b":                         "a\u2007b",
		"a\u2060b":                         "a\u2060b",
		"a\u2011b c":                       "a\u2011b |c",
		"1\u00b0C":                         "1\u00b0C",
		"20\u2030":                         "20\u2030",
		"\u00bfQu\u00e9?":                  "\u00bfQu\u00e9?",
		"\u00a3\u00a0(5)":                  "\u00a3\u00a0(5)",
		"No\u2116 5":                       "No\u2116 |5",
		"\u00b4a":                          "\u00b4a",
		"a\u200db":                         "a\u200db",
		"Z\u00fcrich/Gen\u00e8ve":          "Z\u00fcrich/Gen\u00e8ve",
		"https://pay.example/inv?id=1&x=2": "https://pay.example/inv?|id=1&x=2",
		"pay?id=1":                         "pay?|id=1",
		"x,(y)":                            "x,|(y)",
		"1+(2)":                            "1+|(2)",
		"a!\u00bfb":                        "a!|\u00bfb",
		"a\u2003b":                         "a\u2003|b",
		"a \u200bb":                        "a |\u200b|b",
		"a\u203cb":                         "a\u203c|b",
		"a\u2026b":                         "a\u2026|b",
		"a.\u2026":                         "a.\u2026",
		"wait\u2026what":                   "wait\u2026|what",
		"Paris/\u00cele":                   "Paris/|\u00cele",
		"a/\u00e9":                         "a/|\u00e9",
		"\u00e91":                          "\u00e91",
		"1\u00e9":                          "1\u00e9",
		"\u00e9(1)":                        "\u00e9(1)",
		"(a)\u00e9":                        "(a)\u00e9",
		"1\u00bf":                          "1\u00bf",
		"1)\u20ac":                         "1)\u20ac",
		"1)\u00a3":                         "1)|\u00a3",
		// Hyphens: after a word, figures included, but not a minus.
		"555-0142":       "555-|0142",
		"INV-2026-0001":  "INV-|2026-|0001",
		"(802) 555-0142": "(802) |555-|0142",
		"83-1234567":     "83-|1234567",
		"ab-cd-ef":       "ab-|cd-|ef",
		"A-B":            "A-|B",
		"AB-12":          "AB-|12",
		"12-AB":          "12-|AB",
		"1-2":            "1-|2",
		"x-1":            "x-|1",
		"T-shirt":        "T-|shirt",
		"a- b":           "a- |b",
		"--":             "-|-",
		"a--b":           "a-|-|b",
		"-12":            "-12",
		"a -12":          "a |-12",
		"(-1)":           "(-1)",
		")-1":            ")-1",
		"\u00e9-1":       "\u00e9-1",
		"-b":             "-|b",
		"a -b":           "a |-|b",
		"(-a)":           "(-|a)",
		"x.-a":           "x.-|a",
		"\u00e9-a":       "\u00e9-|a",
		"a-\u00e9":       "a-|\u00e9",
		"-\u00e9":        "-\u00e9",
		"e\u0301-a":      "e\u0301-|a",
		// En dashes and the hyphen U+2010 break after a word.
		"1\u20132":       "1\u2013|2",
		"Dec 1\u201331":  "Dec |1\u2013|31",
		"a\u2013b":       "a\u2013|b",
		"a\u2010b":       "a\u2010|b",
		"(\u2013a":       "(\u2013|a",
		"$1\u2013$2":     "$1\u2013|$2",
		"a\u2013\u2013b": "a\u2013\u2013|b",
		// Em dashes break on both sides, but never from each other, an
		// opening bracket or a quote, or before a closing one.
		"a\u2014b":           "a|\u2014|b",
		"a \u2014b":          "a |\u2014|b",
		"a \u2014 b":         "a |\u2014 |b",
		"a \u2014 \u2014b":   "a |\u2014 |\u2014|b",
		"word\u2014":         "word|\u2014",
		"\u2014word":         "\u2014|word",
		"a\u2014)":           "a|\u2014)",
		"(\u2014a)":          "(\u2014|a)",
		"a\u2014\u2014b":     "a|\u2014\u2014|b",
		"\u201c\u2014a":      "\u201c\u2014|a",
		"a\u2014\u2019s":     "a|\u2014\u2019s",
		"x\u2010\u2014y":     "x\u2010|\u2014|y",
		"Web\u00adsite care": "Web\u00ad|site |care",
	} {
		got := pieces(s)
		if strings.Join(got, "|") != want {
			t.Errorf("pieces(%q) = %q, want %q", s, strings.Join(got, "|"), want)
		}
		if strings.Join(got, "") != s {
			t.Errorf("pieces(%q) lost something: %q", s, got)
		}
	}
	if got := pieces(""); got != nil {
		t.Errorf("pieces of nothing = %q", got)
	}
}

func TestClassOf(t *testing.T) {
	for r, want := range map[rune]lineClass{
		'7': clNU, 'a': clAL, '(': clOP, '}': clCL, ']': clCP, '"': clQU, ';': clIS, '?': clEX,
		'/': clSY, '+': clPR, '%': clPO, '-': clHY, '|': clBA, '#': clAL,
		0x0301: clCM, 0x200C: clCM, 0xFE0F: clCM, 0x20D7: clCM, 0x034F: clGL,
		0x2003: clBA, 0x2007: clGL, 0x2031: clPO, 0x20AC: clPR, 0x20A7: clPO,
		0x00A0: clGL, 0x00E9: clAL, 0x2014: clB2, 0x2026: clIN, 0x200B: clZW, 0xFEFF: clWJ, 0x200D: clZWJ,
		0x4E16: clAL,
	} {
		if got := classOf(r); got != want {
			t.Errorf("classOf(%U) = %d, want %d", r, got, want)
		}
	}
}

func TestShown(t *testing.T) {
	for line, want := range map[string]string{
		"care, ":           "care,",
		"Web\u00ad":        "Web-",
		"Web\u00ad ":       "Web-",
		"Web\u00adsite":    "Web\u00adsite",
		"Long-":            "Long-",
		"":                 "",
		"\u00a0kept\u00a0": "\u00a0kept\u00a0",
	} {
		if got := shown(line); got != want {
			t.Errorf("shown(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestIgnorable(t *testing.T) {
	for _, r := range []rune{0xAD, 0x200B, 0x200F, 0x202A, 0x202E, 0x2060, 0x206F, 0xFEFF, 0xFE00, 0xFE0F} {
		if !ignorable(r) {
			t.Errorf("%U is drawn", r)
		}
	}
	for _, r := range []rune{'a', ' ', 0xA0, 0x2010, 0x2014, 0x2070, 0xFE10} {
		if ignorable(r) {
			t.Errorf("%U is drawn as nothing", r)
		}
	}
}
