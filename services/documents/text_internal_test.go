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
	"math"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestWidthAsChromeSetsIt holds how wide Chrome set each string in Inter at
// 14px, with proportional figures and with tabular ones (font-variant-numeric:
// tabular-nums), so that what is right-aligned in the PDF ends where it ends
// on the screen. Kerning, calt's case forms ("INV-2026", "(802)", "8:00",
// "1x2") and tnum's own space all show in them.
func TestWidthAsChromeSetsIt(t *testing.T) {
	tf := service(t).faces
	plain, tabular := style{face: tf.inter[400], size: 14}, style{face: tf.tabular[400], size: 14}
	for s, want := range map[string][2]float64{
		"INV-2026-0001":          {102.453, 114.047},
		"V-2":                    {23.469, 27.109},
		"Harbor & Pine Dental":   {138.031, 137.500},
		"AVATAR":                 {52.391, 52.391},
		"Total due":              {61.203, 61.016},
		"(802) 555-0142":         {103.656, 114.563},
		"$1,234.56":              {65.297, 70.984},
		"8:00":                   {30.359, 31.000},
		"1x2":                    {23.500, 27.234},
		"a-b":                    {22.875, 25.516},
		"Website care, December": {163.016, 162.375},
	} {
		if got := plain.width(s); math.Abs(got-want[0]) > 0.02 {
			t.Errorf("%q is %.3f wide, Chrome sets it %.3f", s, got, want[0])
		}
		if got := tabular.width(s); math.Abs(got-want[1]) > 0.02 {
			t.Errorf("%q in tabular figures is %.3f wide, Chrome sets it %.3f", s, got, want[1])
		}
	}
}

func TestRuns(t *testing.T) {
	tf := service(t).faces
	latin, ext := tf.inter[400].fonts[0], tf.inter[400].fonts[1]
	tabular := tf.tabular[400].fonts[0]
	noto := tf.inter[400].drawing('世')
	type part struct {
		font *font
		text string
	}
	for _, c := range []struct {
		face *face
		s    string
		want []part
	}{
		// Latin draws what it has; latin-ext the rest.
		{tf.inter[400], "Łódź", []part{{ext, "Ł"}, {latin, "ód"}, {ext, "ź"}}},
		// What Inter has not at all, Noto draws.
		{tf.inter[400], "世a", []part{{noto, "世"}, {latin, "a"}}},
		// What none has is a question mark, in the first font.
		{tf.inter[400], "اa", []part{{latin, "?a"}}},
		// What is drawn as nothing is left out.
		{tf.inter[400], "a\u00adb\u200bc", []part{{latin, "abc"}}},
		// A raised hyphen is drawn from the alternates' copy.
		{tf.tabular[400], "INV-2026", []part{{tabular, "INV"}, {tabular.alt, "-"}, {tabular, "2026"}}},
		{tf.inter[400], "", nil},
	} {
		st := style{face: c.face, size: 14}
		var got []part
		sum := 0.0
		for _, r := range st.runs(c.s) {
			got = append(got, part{r.font, r.text})
			sum += r.width
			if r.width <= 0 {
				t.Errorf("%q's run %q is %v wide", c.s, r.text, r.width)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("runs(%q) = %v, want %v", c.s, got, c.want)
		}
		if sum != st.width(c.s) {
			t.Errorf("%q's runs are %v wide in all, and it is %v", c.s, sum, st.width(c.s))
		}
	}
	// Letter spacing follows every character.
	st := style{face: tf.inter[400], size: 14}
	spaced := st
	spaced.spacing = 1.5
	if got, want := spaced.width("Due"), st.width("Due")+4.5; math.Abs(got-want) > 1e-9 {
		t.Errorf("spaced, Due is %v wide, want %v", got, want)
	}
}

// TestBaseline holds where Chrome put the baseline of a line of Inter at
// each of the sheet's sizes and line heights.
func TestBaseline(t *testing.T) {
	tf := service(t).faces
	for _, c := range []struct{ size, lineHeight, want float64 }{
		{17, 25.5, 18}, {12, 18, 13}, {13, 19.5, 14}, {28, 30.8, 25}, {14, 21, 16},
	} {
		st := style{face: tf.inter[600], size: c.size}
		if got := st.baseline(c.lineHeight); got != c.want {
			t.Errorf("%vpx in a %vpx line sits at %v, want %v", c.size, c.lineHeight, got, c.want)
		}
	}
}

// TestParagraphs holds how many lines Chrome gave each text, as each
// white-space setting keeps it.
func TestParagraphs(t *testing.T) {
	for _, c := range []struct {
		text string
		ws   whiteSpace
		want []string
	}{
		{"  Website\tcare,\n December  ", normal, []string{"Website care, December"}},
		{"a\u00a0 b", normal, []string{"a\u00a0 b"}},
		{"", normal, nil},
		{" \n\n ", normal, nil},
		{"Line one\r\n\r\n  Line  two\rLine three\n", preLine, []string{"Line one", "", "Line two", "Line three"}},
		{"a\u00a0\tb", preLine, []string{"a\u00a0 b"}},
		{"\na", preLine, []string{"", "a"}},
		{"a\n\n", preLine, []string{"a", ""}},
		{"\n", preLine, []string{""}},
		{"  \n\n", preLine, []string{"", ""}},
		{" ", preLine, nil},
		{"", preLine, nil},
	} {
		if got := paragraphs(c.text, c.ws); !slices.Equal(got, c.want) {
			t.Errorf("paragraphs(%q, %d) = %q, want %q", c.text, c.ws, got, c.want)
		}
	}
}

func TestLines(t *testing.T) {
	tf := service(t).faces
	st := style{face: tf.inter[400], size: 14}
	for _, c := range []struct {
		text  string
		width float64
		ws    whiteSpace
		want  []string
	}{
		{"Website care, December", st.width("Website care, December"), normal, []string{"Website care, December"}},
		{"Website care, December", st.width("Website care, December") - 0.01, normal, []string{"Website care,", "December"}},
		{"Website care, December", st.width("Website care,"), normal, []string{"Website care,", "December"}},
		{"(802) 555-0142", st.width("(802) 555-"), normal, []string{"(802) 555-", "0142"}},
		{"abc", 1, normal, []string{"a", "b", "c"}},
		{"Thanks!\n\nCall us.\n", 500, preLine, []string{"Thanks!", "", "Call us."}},
		{"Web\u00adsite care", st.width("Web-"), normal, []string{"Web-", "site", "care"}},
		{"Web\u00adsite care", 500, normal, []string{"Web\u00adsite care"}},
		{"", 500, normal, nil},
	} {
		if got := st.lines(c.text, c.width, c.ws); !slices.Equal(got, c.want) {
			t.Errorf("lines(%q, %v) = %q, want %q", c.text, c.width, got, c.want)
		}
	}
	// A word too long for a line is broken where it must be, every line as
	// full as it can be, and nothing lost.
	word := "Supercalifragilisticexpialidocious"
	got := st.lines("A "+word, 60, normal)
	if got[0] != "A" || strings.Join(got[1:], "") != word {
		t.Fatalf("the long word was set as %q", got)
	}
	for i, l := range got[1:] {
		if st.width(l) > 60 {
			t.Errorf("line %q is %v wide", l, st.width(l))
		}
		if i < len(got)-2 {
			next, _ := utf8.DecodeRuneInString(got[i+2])
			if st.width(l+string(next)) <= 60 {
				t.Errorf("line %q had room for %q", l, next)
			}
		}
	}
}

func TestFit(t *testing.T) {
	tf := service(t).faces
	st := style{face: tf.inter[400], size: 14}
	for _, c := range []struct {
		s     string
		width float64
		want  string
	}{
		{"abc", st.width("ab"), "ab"},
		{"abc", st.width("ab") - 0.01, "a"},
		{"abc", 0, "a"},
		{"Łódź", st.width("Łó"), "Łó"},
		{"abc", 500, "abc"},
	} {
		if got := st.fit(c.s, c.width); got != c.want {
			t.Errorf("fit(%q, %v) = %q, want %q", c.s, c.width, got, c.want)
		}
	}
}
