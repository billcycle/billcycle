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
	"unicode"
)

// Where a line may break, as Chrome decides it, so that a paragraph wraps
// in the PDF where it wraps on the screen. Chrome breaks after a run of
// spaces; between two other ASCII characters by a table of its own, which
// lets "INV-2026-0001" break after each hyphen but keeps "foo/bar",
// "5.5%" and a URL whole; and anywhere else by Unicode's line breaking
// rules (UAX #14). The rules here were checked against Chrome itself, every
// pair of ASCII characters in several settings and the dashes, quotes,
// spaces and signs an invoice can hold around them.
//
// Japanese and Chinese are written without spaces, so their text breaks
// between any two characters, but never so that a line starts with a closing
// mark, a small kana or the prolonged sound mark, or ends with an opening
// one, which is UAX #14's strict setting. Korean breaks only at its spaces,
// as the CSS property word-break: keep-all has it, which was checked against
// Chrome too: a Hangul syllable is never parted from a letter or a figure
// beside it, but may be from a bracket or a mark as Chrome parts it.

// pieces are a paragraph cut where a line may break, each keeping what it
// ends with: "Website care, December" is "Website ", "care, " and
// "December", "Long-term" is "Long-" and "term", and "Net 15—due" is
// "Net ", "15", "—" and "due".
func pieces(p string) []string {
	var out []string
	start := 0
	before, prev := rune(0), rune(0)
	for i, r := range p {
		if i > start && breaksBetween(before, prev, r) {
			out = append(out, p[start:i])
			start = i
		}
		before, prev = prev, r
	}
	if start < len(p) {
		out = append(out, p[start:])
	}
	return out
}

// breaksBetween reports whether a line may break between a and b, which
// follows it, before being the character before a (0 at the start).
func breaksBetween(before, a, b rune) bool {
	switch {
	case b == ' ':
		// The break comes after the spaces, which hang at the end of the
		// line.
		return false
	case a == ' ':
		return true
	case ascii(a) && ascii(b):
		return asciiBreak(before, a, b)
	}
	return unicodeBreak(before, a, b)
}

// ascii reports whether r is a printable ASCII character other than a space:
// the ones Chrome's own table covers.
func ascii(r rune) bool { return r > ' ' && r <= '~' }

// asciiBreak is Chrome's table for two ASCII characters. A hyphen breaks
// before most things but a stop, a closing bracket or a sign that belongs
// to what came before; before a figure only after a letter or a figure, so
// that "555-0142" may break but a minus ("-12", "(-1)") never leaves its
// number. A question mark breaks before most things as well, which splits a
// URL at its query. An opening bracket may start a line after punctuation
// ("x,(y)", "1+(2)") but not after a letter, a figure or a slash.
func asciiBreak(before, a, b rune) bool {
	switch {
	case a == '-' && digit(b):
		return digit(before) || letter(before)
	case a == '-':
		return !strings.ContainsRune("!$),./:;?]}", b)
	case a == '?':
		return !strings.ContainsRune(`!"'),./:;?]}`, b)
	case strings.ContainsRune("(<[{", b):
		return strings.ContainsRune(`!"#%&)*+,-.:;=>?\]|}~`, a)
	}
	return false
}

func digit(r rune) bool  { return r >= '0' && r <= '9' }
func letter(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }

// lineClass is a character's line breaking class (UAX #14), for the
// characters an invoice may hold; any other letter or symbol breaks as a
// letter does.
type lineClass int

const (
	clAL  lineClass = iota // letters, and symbols that break as they do
	clNU                   // figures
	clOP                   // opening brackets: ( [ { ¡ ¿ ‚ „
	clCL                   // a closing brace: }
	clCP                   // closing brackets: ) ]
	clQU                   // quotation marks: " ' « » ‘ ’ “ ” ‹ ›
	clIS                   // separators inside a number: , . : ;
	clEX                   // ! ?
	clSY                   // /
	clPR                   // signs before a number: $ + £ ¥ € − №
	clPO                   // signs after a number: % ¢ ° ‰ ′ ″
	clHY                   // the hyphen-minus
	clBA                   // breaks after: – ‐ | a soft hyphen, the wider spaces
	clBB                   // breaks before: ´
	clB2                   // the em dash
	clIN                   // the ellipsis
	clNS                   // ‼ ‽ ⁇ ⁈ ⁉, and what never starts a line in East Asian text
	clGL                   // holds both sides together: a no-break space, ‑
	clZW                   // a zero-width space
	clWJ                   // a word joiner
	clCM                   // a combining mark, which goes with what it marks
	clZWJ                  // a zero-width joiner
	clID                   // Chinese characters, kana and the like, which break either side
	clHG                   // Hangul, whose words hold together
)

// classOf is r's line breaking class.
func classOf(r rune) lineClass {
	switch {
	case digit(r):
		return clNU
	case r < 0x80:
		return asciiClasses[r]
	case r >= 0x300 && r <= 0x36F && r != 0x34F, r == 0x200C, r >= 0xFE00 && r <= 0xFE0F, r >= 0x20D0 && r <= 0x20FF,
		r >= 0x302A && r <= 0x302F, r == 0x3099, r == 0x309A, r >= 0xE0000 && r <= 0xE0FFF:
		return clCM
	case r >= 0x2000 && r <= 0x200A && r != 0x2007:
		return clBA
	case r >= 0x2030 && r <= 0x2037:
		return clPO
	case r >= 0x20A0 && r <= 0x20CF:
		if strings.ContainsRune("\u20A7\u20B6\u20BB\u20BE\u20C0", r) {
			return clPO
		}
		return clPR
	}
	if c, ok := otherClasses[r]; ok {
		return c
	}
	switch {
	case smallKana(r):
		return clNS
	case hangul(r):
		return clHG
	case eastAsian(r):
		return clID
	}
	return clAL
}

// smallKana reports whether r is a small kana or the prolonged sound mark,
// which UAX #14 lets no line start with when the text is set strictly.
func smallKana(r rune) bool {
	return strings.ContainsRune("ぁぃぅぇぉっゃゅょゎゕゖァィゥェォッャュョヮヵヶー", r) ||
		r >= 0x31F0 && r <= 0x31FF || r >= 0xFF67 && r <= 0xFF70
}

// hangul reports whether r is a Hangul syllable or a letter of one.
func hangul(r rune) bool {
	return r >= 0x1100 && r <= 0x11FF || r >= 0x3130 && r <= 0x318F || r >= 0xA960 && r <= 0xA97F ||
		r >= 0xAC00 && r <= 0xD7FF || r >= 0xFFA0 && r <= 0xFFDC
}

// eastAsian reports whether r is a character of the text Japanese and Chinese
// are written in, which has no spaces: the Chinese characters and their
// radicals, kana and bopomofo, and the punctuation and full-width forms that
// go with them.
func eastAsian(r rune) bool {
	return r >= 0x2E80 && r <= 0x312F || r >= 0x3190 && r <= 0x4DBF || r >= 0x4E00 && r <= 0xA4CF ||
		r >= 0xF900 && r <= 0xFAFF || r >= 0xFE30 && r <= 0xFE4F || r >= 0xFF00 && r <= 0xFF9F ||
		r >= 0xFFE0 && r <= 0xFFEF || r >= 0x20000 && r <= 0x3FFFD
}

// asciiClasses are the classes of the ASCII characters that are not letters
// or figures.
var asciiClasses = func() (c [0x80]lineClass) {
	for _, set := range []struct {
		chars string
		class lineClass
	}{
		{"([{", clOP}, {"}", clCL}, {")]", clCP}, {`"'`, clQU}, {",.:;", clIS}, {"!?", clEX},
		{"/", clSY}, {`$+\`, clPR}, {"%", clPO}, {"-", clHY}, {"|\t", clBA},
	} {
		for _, r := range set.chars {
			c[r] = set.class
		}
	}
	return c
}()

// otherClasses are the classes of the other characters that do not break as
// a letter does.
var otherClasses = map[rune]lineClass{
	0x00A0: clGL, 0x2007: clGL, 0x2011: clGL, 0x202F: clGL, 0x034F: clGL,
	0x00A1: clOP, 0x00BF: clOP, 0x201A: clOP, 0x201E: clOP, 0x2045: clOP,
	0x2046: clCL,
	0x00AB: clQU, 0x00BB: clQU, 0x2018: clQU, 0x2019: clQU, 0x201B: clQU, 0x201C: clQU, 0x201D: clQU, 0x201F: clQU, 0x2039: clQU, 0x203A: clQU,
	0x037E: clIS, 0x2044: clIS,
	0x00A3: clPR, 0x00A4: clPR, 0x00A5: clPR, 0x00B1: clPR, 0x2116: clPR, 0x2212: clPR, 0x2213: clPR,
	0x00A2: clPO, 0x00B0: clPO, 0x2103: clPO, 0x2109: clPO,
	0x00AD: clBA, 0x2010: clBA, 0x2012: clBA, 0x2013: clBA, 0x2027: clBA, 0x1680: clBA,
	0x00B4: clBB, 0x02C8: clBB, 0x02CC: clBB,
	0x2014: clB2, 0x2E3A: clB2, 0x2E3B: clB2,
	0x2024: clIN, 0x2025: clIN, 0x2026: clIN,
	0x203C: clNS, 0x203D: clNS, 0x2047: clNS, 0x2048: clNS, 0x2049: clNS,
	0x200B: clZW,
	0x2060: clWJ, 0xFEFF: clWJ,
	0x200D: clZWJ,
	// Chinese and Japanese punctuation, and the full-width forms of it.
	0x3000: clBA,
	0x3001: clCL, 0x3002: clCL, 0xFF0C: clCL, 0xFF0E: clCL, 0xFF61: clCL, 0xFF64: clCL,
	0x3008: clOP, 0x300A: clOP, 0x300C: clOP, 0x300E: clOP, 0x3010: clOP, 0x3014: clOP, 0x3016: clOP, 0x3018: clOP,
	0x301A: clOP, 0x301D: clOP, 0xFF08: clOP, 0xFF3B: clOP, 0xFF5B: clOP, 0xFF5F: clOP, 0xFF62: clOP,
	0x3009: clCL, 0x300B: clCL, 0x300D: clCL, 0x300F: clCL, 0x3011: clCL, 0x3015: clCL, 0x3017: clCL, 0x3019: clCL,
	0x301B: clCL, 0x301E: clCL, 0x301F: clCL, 0xFF09: clCL, 0xFF3D: clCL, 0xFF5D: clCL, 0xFF60: clCL, 0xFF63: clCL,
	0x3005: clNS, 0x301C: clNS, 0x303B: clNS, 0x303C: clNS, 0x309B: clNS, 0x309C: clNS, 0x309D: clNS, 0x309E: clNS,
	0x30A0: clNS, 0x30FB: clNS, 0x30FD: clNS, 0x30FE: clNS, 0xFF1A: clNS, 0xFF1B: clNS, 0xFF65: clNS,
	0xFF9E: clNS, 0xFF9F: clNS,
	0xFF01: clEX, 0xFF1F: clEX,
	0xFF04: clPR, 0xFFE1: clPR, 0xFFE5: clPR, 0xFFE6: clPR,
	0xFF05: clPO, 0xFFE0: clPO,
}

// unicodeBreak is UAX #14 for a pair that is not two ASCII characters, by
// its rules in order (LB7 to LB31), less those for scripts an invoice here
// is not written in, with Chrome's two departures: it keeps an en dash that
// opens a word with the word, as the rules keep a hyphen ("–a" does not
// break, but "a–b" does), and it lets a number's closing bracket or
// separator break before a pound, yen, cent or degree sign. Chinese and
// Japanese break between any two characters (LB31) but where a rule before
// says not, a full-width percent sign never starting a line and a full-width
// yen or dollar sign never ending one.
func unicodeBreak(before, a, b rune) bool {
	A, B := classOf(a), classOf(b)
	pr := func(c lineClass) bool { return c == clPR || c == clPO }
	switch {
	case B == clZW, B == clWJ, A == clWJ, A == clZWJ, B == clCM, B == clZWJ:
		return false
	case A == clZW:
		return true
	case A == clGL:
		return false
	case B == clGL:
		return A == clBA || A == clHY
	case B == clCL, B == clCP, B == clEX, B == clIS, B == clSY:
		return false
	case A == clOP:
		return false
	case A == clB2 && B == clB2:
		return false
	// A curly quotation mark among Chinese, Japanese or Korean characters
	// holds as a bracket does (LB19a): a line may break before one that opens
	// and after one that closes.
	case (b == '\u2018' || b == '\u201C') && (eastAsian(a) || hangul(a)),
		(a == '\u2019' || a == '\u201D') && (eastAsian(b) || hangul(b)) && B != clNS:
		return true
	case A == clQU, B == clQU:
		return false
	case B == clBA, B == clHY, B == clNS, A == clBB:
		return false
	case (A == clHY || a == 0x2010 || a == 0x2013) && B == clAL && (before == 0 || before == ' ' || classOf(before) == clZW || classOf(before) == clGL):
		return false
	case B == clIN:
		return false
	case A == clAL && B == clNU, A == clNU && B == clAL:
		return false
	case pr(A) && B == clAL, A == clAL && pr(B):
		return false
	case pr(A) && B == clNU, A == clNU && pr(B):
		return false
	case A == clPR && (B == clID || B == clHG), (A == clID || A == clHG) && B == clPO:
		return false
	case B == clPO && eastAsian(b), A == clPR && eastAsian(a):
		return false
	// Korean breaks at its spaces: a Hangul syllable keeps the letter or
	// figure beside it, whatever its script.
	case A == clHG && wordy(b), B == clHG && wordy(a):
		return false
	case (A == clCL || A == clCP || A == clIS || A == clSY) && classOf(before) == clNU && pr(B) && !strings.ContainsRune("£¥¢°", b):
		return false
	case A == clAL && B == clAL, A == clIS && B == clAL:
		return false
	case (A == clAL || A == clNU) && B == clOP && !eastAsian(b), A == clCP && (B == clAL || B == clNU):
		return false
	}
	return true
}

// wordy reports whether r is a letter or a figure, which a word holds.
func wordy(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// ignorable reports whether r is drawn as nothing at all, as a browser
// draws a soft hyphen in the middle of a line, a zero-width space or joiner,
// a direction mark or a variation selector, those of Japanese names among
// them.
func ignorable(r rune) bool {
	return r == 0xAD || r >= 0x200B && r <= 0x200F || r >= 0x202A && r <= 0x202E ||
		r >= 0x2060 && r <= 0x206F || r == 0xFEFF || r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0000 && r <= 0xE0FFF
}

// softHyphen is where a word typed with one may break, drawn as a hyphen
// only when the line breaks there.
const softHyphen = "\u00AD"

// shown is a line as it is drawn at the end of a line: its spaces hung off
// the end, and a soft hyphen it breaks at drawn as the hyphen Chrome draws
// there, which is U+2010 where the font has one and a hyphen-minus where it
// does not, as Inter's files do not.
func shown(line string) string {
	line = strings.TrimRight(line, " ")
	if strings.HasSuffix(line, softHyphen) {
		line = strings.TrimSuffix(line, softHyphen) + "-"
	}
	return line
}
