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
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

func TestLoadTypefaces(t *testing.T) {
	tf := service(t).faces
	for _, w := range weights {
		plain, tabular := tf.inter[w], tf.tabular[w]
		if len(plain.fonts) != 2 || len(tabular.fonts) != 2 {
			t.Fatalf("Inter %d has %d fonts and %d tabular ones", w, len(plain.fonts), len(tabular.fonts))
		}
		for i, subset := range []string{"latin", "latin-ext"} {
			p, f := plain.fonts[i], tabular.fonts[i]
			name := "inter-" + subset + "-" + map[int]string{400: "400", 600: "600", 700: "700"}[w]
			if p.name != name || f.name != name+"-tnum" {
				t.Errorf("the fonts are called %s and %s", p.name, f.name)
			}
			// Latin holds every character calt gives a form (a hyphen, a
			// bracket, a colon); latin-ext none, so it has no copy for them.
			switch {
			case subset == "latin" && (p.alt == nil || p.alt.name != name+"-calt" || f.alt == nil || f.alt.name != name+"-tnum-calt"):
				t.Errorf("%s's alternates are not each in a copy of its own", name)
			case subset == "latin-ext" && (p.alt != nil || f.alt != nil || len(p.forms) != 0):
				t.Errorf("%s has alternates for %v", name, p.forms)
			}
			if p.kerning != f.kerning || p.calt != f.calt || !maps.Equal(f.base, p.glyphs) {
				t.Errorf("%s's tabular copy does not share the file's tables", name)
			}
		}
	}
	// Latin draws the latin alphabet; latin-ext what a name or a currency
	// needs beyond it.
	inter := tf.inter[400]
	if !inter.fonts[0].has('a') || inter.fonts[0].has('Ł') || !inter.fonts[1].has('Ł') || !inter.fonts[1].has('₪') {
		t.Errorf("the subsets draw what they should not, or not what they should")
	}
	// Latin draws the minus sign an amount taken off is written with, at
	// every weight, among figures as among words.
	for _, w := range weights {
		if !tf.inter[w].fonts[0].has('\u2212') || !tf.tabular[w].fonts[0].has('\u2212') {
			t.Errorf("Inter %d has no minus sign", w)
		}
	}
	if len(tf.stamp.fonts) != 1 || tf.stamp.fonts[0].name != "big-shoulders-latin-900" || !tf.stamp.fonts[0].has('V') {
		t.Errorf("the stamp's face is %v", tf.stamp.fonts)
	}
}

// read are the names of every font a face draws with, in the order it tries
// them, those not read yet read now.
func read(t *testing.T, fc *face) []string {
	t.Helper()
	var out []string
	for _, f := range fc.fonts {
		out = append(out, f.name)
	}
	for _, load := range fc.later {
		f, err := load()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f.name)
	}
	return out
}

// Each face tries Inter's files first, then Noto's of the document's own
// language first, and of the others Japanese before Chinese before Korean;
// 600 is drawn in Noto's 700, and a stamp in Big Shoulders, then Noto's 700.
func TestTypefaceOrder(t *testing.T) {
	tf := service(t).faces
	for lang, noto := range map[string][]string{
		"en":    {"jp", "sc", "kr"},
		"ja":    {"jp", "sc", "kr"},
		"zh-CN": {"sc", "jp", "kr"},
		"ko":    {"kr", "jp", "sc"},
		"de":    {"jp", "sc", "kr"},
	} {
		in := tf.in(lang)
		for _, w := range weights {
			asian := w
			if w == 600 {
				asian = 700
			}
			var want []string
			for _, subset := range []string{"latin", "latin-ext", "greek", "greek-ext", "cyrillic", "cyrillic-ext", "vietnamese"} {
				want = append(want, fmt.Sprintf("inter-%s-%d", subset, w))
			}
			for _, family := range noto {
				want = append(want, fmt.Sprintf("noto-sans-%s-%d", family, asian))
			}
			if got := read(t, in.inter[w]); !slices.Equal(got, want) {
				t.Errorf("%s at %d is set in %q", lang, w, got)
			}
			// The tabular face's digits are tabular ones; the fonts after it
			// that have no figures are those of the plain face.
			figures := read(t, in.tabular[w])
			if len(figures) != len(want) || figures[0] != fmt.Sprintf("inter-latin-%d-tnum", w) || figures[len(figures)-1] != want[len(want)-1] {
				t.Errorf("%s at %d sets figures in %q", lang, w, figures)
			}
		}
		stamp := []string{"big-shoulders-latin-900", "big-shoulders-latin-ext-900"}
		for _, family := range noto {
			stamp = append(stamp, "noto-sans-"+family+"-700")
		}
		if got := read(t, in.stamp); !slices.Equal(got, stamp) {
			t.Errorf("%s's stamps are set in %q", lang, got)
		}
	}
}

// A font read later is read once: it is the same font however often it is
// asked for, and whichever language's typefaces ask.
func TestFontsReadLater(t *testing.T) {
	tf := service(t).faces
	for _, c := range []struct {
		r        rune
		one, two string
	}{
		{'Γ', "en", "ko"},
		{'门', "en", "zh-CN"},
		{'한', "ja", "ko"},
	} {
		a, b := tf.in(c.one).inter[400].drawing(c.r), tf.in(c.two).inter[400].drawing(c.r)
		if a == nil || a != b || a != tf.in(c.one).inter[400].drawing(c.r) {
			t.Errorf("%q is drawn in %v by one and %v by the other", c.r, a, b)
		}
	}
}

func TestLoadTypefacesRefusesAMissingFont(t *testing.T) {
	all := fonts(t)
	for _, f := range slices.Sorted(maps.Keys(all)) {
		t.Run(f, func(t *testing.T) {
			without := maps.Clone(all)
			delete(without, f)
			if _, err := loadTypefaces(without); err == nil || !strings.Contains(err.Error(), f) {
				t.Errorf("loadTypefaces = %v, want it to name %s", err, f)
			}
		})
	}
}

// fonts are the font files built in, for a test to change.
func fonts(t *testing.T) fstest.MapFS {
	t.Helper()
	files, err := fs.Glob(fontFiles, "fonts/*.woff")
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, f := range files {
		b, _ := fontFiles.ReadFile(f)
		out[f] = &fstest.MapFile{Data: b}
	}
	return out
}

// A font read only when a document needs it is not read before, so a broken
// one stops neither the server nor a document that does not need it; a
// document that does is refused, with the name of the file and what is wrong
// with it.
func TestBrokenFontReadLater(t *testing.T) {
	for _, c := range []struct {
		file, lang, text string
	}{
		{"inter-greek-400-normal.woff", "en", "Γ"},
		{"inter-greek-ext-400-normal.woff", "en", "ἀ"},
		{"inter-cyrillic-400-normal.woff", "en", "Я"},
		{"inter-cyrillic-ext-400-normal.woff", "en", "ѣ"},
		{"inter-vietnamese-400-normal.woff", "en", "ễ"},
		{"noto-sans-jp-japanese-400-normal.woff", "en", "山"},
		{"noto-sans-sc-chinese-simplified-400-normal.woff", "zh-CN", "门"},
		{"noto-sans-kr-korean-400-normal.woff", "ko", "한"},
		{"noto-sans-jp-japanese-700-normal.woff", "ja", "済"},
	} {
		t.Run(c.file, func(t *testing.T) {
			broken := fonts(t)
			broken["fonts/"+c.file] = &fstest.MapFile{Data: []byte("not a font at all")}
			s, err := newService(broken, wordFiles, stampFiles)
			if err != nil {
				t.Fatalf("a font not yet read stopped the service: %v", err)
			}
			if _, err := s.Invoice(sample(models.InvoiceDue), stamped); err != nil {
				t.Fatalf("an invoice that does not need it: %v", err)
			}
			inv := sample(models.InvoiceDue)
			inv.Invoice.SentAs.Language = c.lang
			weight := 400
			if strings.Contains(c.file, "700") {
				inv.Invoice.SentAs.Customer.Name, weight = c.text, 700
			} else {
				inv.Invoice.SentAs.Customer.AddressLine1 = c.text
			}
			f := s.faces.in(c.lang).inter[weight].drawing([]rune(c.text)[0])
			if f == nil || !errors.Is(f.err, errFont) || !strings.Contains(f.err.Error(), c.file) {
				t.Fatalf("%q is drawn in %+v", c.text, f)
			}
			if _, err := s.Invoice(inv, stamped); !errors.Is(err, errFont) || !strings.Contains(err.Error(), c.file) {
				t.Errorf("Invoice = %v, want it to name %s", err, c.file)
			}
		})
	}
}

func TestLoadFontRefusesABrokenFont(t *testing.T) {
	tables := interTables(t)
	with := func(tag string, b []byte) []byte {
		t := maps.Clone(tables)
		if b == nil {
			delete(t, tag)
		} else {
			t[tag] = b
		}
		return woffOf(t)
	}
	// A GSUB whose tabular figures read well and whose alternates call a
	// lookup it does not have.
	badCalt := layoutTable("latn", -1, []testFeature{{"tnum", []int{0}}, {"calt", []int{1}}}, []testLookup{
		{1, [][]byte{single1(cov1(5), 1)}},
		{6, [][]byte{chain3(nil, [][]byte{cov1(5)}, nil, [2]int{0, 99})}},
	})
	for name, woff := range map[string][]byte{
		"not a font":         []byte("not a font at all"),
		"no character map":   with("cmap", nil),
		"no metrics":         with("hhea", nil),
		"kerning cut short":  with("GPOS", tables["GPOS"][:64]),
		"figures cut short":  with("GSUB", tables["GSUB"][:64]),
		"alternates missing": with("GSUB", badCalt),
	} {
		t.Run(name, func(t *testing.T) {
			files := fstest.MapFS{"broken.woff": {Data: woff}}
			if _, _, err := loadFont(files, "broken", "broken.woff"); !errors.Is(err, errFont) || !strings.Contains(err.Error(), "broken.woff") {
				t.Errorf("loadFont = %v, want an errFont naming the file", err)
			}
		})
	}
	if _, _, err := loadFont(fstest.MapFS{}, "none", "none.woff"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a font that is not there = %v", err)
	}
}

// A font whose GSUB has neither tabular figures nor alternates is its own
// tabular font, and has no alternates' copy.
func TestLoadFontWithoutFeatures(t *testing.T) {
	tables := interTables(t)
	delete(tables, "GSUB")
	delete(tables, "GPOS")
	plain, tabular, err := loadFont(fstest.MapFS{"plain.woff": {Data: woffOf(tables)}}, "plain", "plain.woff")
	if err != nil {
		t.Fatal(err)
	}
	if tabular != plain || plain.alt != nil || plain.kerning.pair(plain.glyphs['T'], plain.glyphs['o']) != 0 {
		t.Errorf("a font without features drew something of them")
	}
	if got := plain.formed([]rune("INV-2026")); slices.Contains(got, true) {
		t.Errorf("a font without alternates formed %v", got)
	}
}

// fontsOf are the names of the fonts a document in lang draws s in, one for
// each stretch of it, set as its text is at 400.
func fontsOf(t *testing.T, lang, s string) []string {
	t.Helper()
	var out []string
	for _, r := range (style{face: service(t).faces.in(lang).inter[400], size: 14}).runs(s) {
		out = append(out, r.font.name)
	}
	return out
}

// Inter draws what it has, then Noto what it has not, the document's own
// language's first: a Japanese name in an English document, a Chinese
// character in a Japanese one and in a Chinese one, and a name in Greek,
// Cyrillic or Vietnamese in any.
func TestWhichFontDraws(t *testing.T) {
	const (
		latin = "inter-latin-400"
		jp    = "noto-sans-jp-400"
		sc    = "noto-sans-sc-400"
		kr    = "noto-sans-kr-400"
	)
	for _, c := range []struct {
		lang, s string
		want    []string
	}{
		{"en", "山田太郎 様", []string{jp, latin, jp}},
		{"en", "김철수", []string{kr}},
		// 中 is in Japanese and in Chinese alike; 门 in Chinese alone, 仏 in
		// Japanese alone.
		{"ja", "中", []string{jp}},
		{"zh-CN", "中", []string{sc}},
		{"ko", "中", []string{kr}},
		{"ko", "駅", []string{jp}},
		{"en", "中", []string{jp}},
		{"ja", "门", []string{sc}},
		{"zh-CN", "仏", []string{jp}},
		// Latin in a Japanese name stays Inter's.
		{"ja", "ABC株式会社", []string{latin, jp}},
		{"ja", "（税込）", []string{jp}},
		{"en", "Γιώργος", []string{"inter-greek-400"}},
		{"en", "ἀρχή", []string{"inter-greek-ext-400", "inter-greek-400"}},
		{"en", "Дмитрий", []string{"inter-cyrillic-400"}},
		{"en", "Ѣ", []string{"inter-cyrillic-ext-400"}},
		{"en", "Trần", []string{latin, "inter-vietnamese-400", latin}},
		{"ja", "Łukasz", []string{"inter-latin-ext-400", latin}},
		// Signs and name forms come from the document's own Asian font.
		{"ja", "※①㈱﨑", []string{jp}},
		{"ko", "※㈜裵", []string{kr}},
		{"zh-CN", "锨", []string{sc}},
		// What none has is a question mark, in Inter's latin.
		{"ja", "ا", []string{latin}},
	} {
		if got := fontsOf(t, c.lang, c.s); !slices.Equal(got, c.want) {
			t.Errorf("a %s document draws %q in %q, want %q", c.lang, c.s, got, c.want)
		}
	}
	if got := (style{face: service(t).faces.inter[400], size: 14}).runs("ا"); got[0].text != "?" {
		t.Errorf("what no font has is drawn as %q", got[0].text)
	}
}

// Every word a document can print is drawn: every string of each catalog,
// the stamps' among them, and every country's name, in each language.
func TestEveryWordIsDrawn(t *testing.T) {
	s := service(t)
	for _, lang := range utils.Languages() {
		words, ok := s.words[lang]
		if !ok {
			t.Fatalf("there is no catalog for %s", lang)
		}
		said := slices.Collect(maps.Values(words))
		if lang != "en" {
			b, err := os.ReadFile(filepath.Join("..", "..", "utils", "countries", lang+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var names map[string]string
			if err := json.Unmarshal(b, &names); err != nil {
				t.Fatal(err)
			}
			said = append(said, slices.Collect(maps.Values(names))...)
		}
		tf := s.faces.in(lang)
		missing := map[rune]string{}
		for _, text := range said {
			for _, r := range text {
				if ignorable(r) || r == '\n' {
					continue
				}
				for _, w := range weights {
					if tf.inter[w].drawing(r) == nil || tf.tabular[w].drawing(r) == nil {
						missing[r] = text
					}
				}
			}
		}
		for _, standing := range standings {
			for _, r := range strings.ToUpper(words["statuses."+standing] + words["sheet.void"]) {
				if tf.stamp.drawing(r) == nil {
					missing[r] = words["statuses."+standing]
				}
			}
		}
		for r, text := range missing {
			t.Errorf("%s: no font draws %q (%U), of %q", lang, r, r, text)
		}
	}
}

// The signs business papers use, the kanji forms of names, hanja of Korean
// names and rarer Chinese characters of GB 2312, which the Asian fonts were
// given from their packages' other subsets, are drawn in every language.
func TestSignsAndNames(t *testing.T) {
	const signs = "※→←↑↓●○◎◯■□◆◇▲△▼▽★☆①②③④⑤⑥⑦⑧⑨⑩⑪⑫⑬⑭⑮⑯⑰⑱⑲⑳㈱㈲㈹㈜℃№℡〒〆〃々‐―～｡｢｣､･ｦｧｰｱﾊﾟﾝﾞﾟ" +
		"﨑髙濵德" + "裵曺旼珉爀燁澯瑢晙焌鎬淏澔灝瑄璿奭昞昺" + "毖耪谰锨丌乇仉仫伛佧僦兕刿匦卣呒咝"
	s := service(t)
	for _, lang := range []string{"en", "ja", "zh-CN", "ko"} {
		tf := s.faces.in(lang)
		for _, r := range signs {
			for _, w := range weights {
				if tf.inter[w].drawing(r) == nil || tf.tabular[w].drawing(r) == nil {
					t.Errorf("a %s document draws no %q (%U) at %d", lang, r, r, w)
				}
			}
		}
	}
}

// standings are the states a document is stamped with.
var standings = []string{
	models.InvoiceDue, models.InvoiceOverdue, models.InvoicePaid, models.InvoiceVoid, models.QuotePending,
	models.QuoteApproved, models.QuoteDeclined, "expired", models.CreditNoteOpen, "applied", "refunded",
}

func TestFormed(t *testing.T) {
	latin := service(t).faces.tabular[400].fonts[0]
	for s, want := range map[string][]bool{
		"INV-2026": {false, false, false, true, false, false, false, false},
		"(802) 55": {true, false, false, false, true, false, false, false},
		"a-b":      {false, false, false},
		"":         {},
	} {
		if got := latin.formed([]rune(s)); !slices.Equal(got, want) {
			t.Errorf("formed(%q) = %v, want %v", s, got, want)
		}
	}
	// The alternate a character takes in the tabular copy is the
	// alternate's tabular glyph.
	if latin.alt.glyphs['-'] == latin.base['-'] || latin.alt.glyphs['-'] == latin.glyphs['-'] {
		t.Errorf("the tabular copy's raised hyphen is a glyph it already had")
	}
}

// A stamp whose word needs a font that cannot be read is refused as the text
// is, and drawn without the stamp.
func TestBrokenStampFont(t *testing.T) {
	broken := fonts(t)
	broken["fonts/big-shoulders-display-latin-ext-900-normal.woff"] = &fstest.MapFile{Data: []byte("not a font at all")}
	en, _ := wordFiles.ReadFile("words/en.json")
	s, err := newService(broken, fstest.MapFS{"words/en.json": {Data: en}, "words/pl.json": {Data: []byte(`{"statuses": {"due": "Ł"}}`)}}, stampFiles)
	if err != nil {
		t.Fatal(err)
	}
	inv := sample(models.InvoiceDue)
	inv.Invoice.SentAs.Language = "pl"
	_, err = s.Invoice(inv, stamped)
	if !errors.Is(err, errFont) || !strings.Contains(err.Error(), "big-shoulders-display-latin-ext-900-normal.woff") {
		t.Errorf("Invoice = %v, want it to name the stamp's font", err)
	}
	if _, err := s.Invoice(inv, Options{Paper: PaperLetter}); err != nil {
		t.Errorf("an invoice without a stamp: %v", err)
	}
}
