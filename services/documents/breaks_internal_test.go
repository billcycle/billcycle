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
	"unicode/utf8"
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
		// East Asian text: ideographs and kana, what never starts a line or ends one, and Hangul.
		'あ': clID, 'ア': clID, '漢': clID, '々': clNS, 'っ': clNS, 'ー': clNS, '・': clNS, '：': clNS, 0x31F0: clNS,
		0xFF6F: clNS, '。': clCL, '、': clCL, '）': clCL, '」': clCL, '（': clOP, '「': clOP, '！': clEX, '￥': clPR, '％': clPO,
		0x3000: clBA, 0x3099: clCM, 0xE0100: clCM, '한': clHG, 0x3131: clHG, 0x1100: clHG,
		0x0301: clCM, 0x200C: clCM, 0xFE0F: clCM, 0x20D7: clCM, 0x034F: clGL,
		0x2003: clBA, 0x2007: clGL, 0x2031: clPO, 0x20AC: clPR, 0x20A7: clPO,
		0x00A0: clGL, 0x00E9: clAL, 0x2014: clB2, 0x2026: clIN, 0x200B: clZW, 0xFEFF: clWJ, 0x200D: clZWJ,
		0x4E16: clID,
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
	for _, r := range []rune{0xAD, 0x200B, 0x200F, 0x202A, 0x202E, 0x2060, 0x206F, 0xFEFF, 0xFE00, 0xFE0F, 0xE0100, 0xE01EF} {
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

// TestPiecesOfEastAsianText holds where Chrome breaks Japanese, Chinese and
// Korean set strictly (line-break: strict, and word-break: keep-all for
// Korean): anywhere between the characters of Japanese and Chinese but where
// a line would start with what never starts one or end with what never ends
// one, and for Korean at its spaces and its marks.
func TestPiecesOfEastAsianText(t *testing.T) {
	for s, want := range map[string]string{
		// Japanese: closing marks and small kana stay with what comes before,
		// opening ones with what follows.
		"請求書の内容をご確認ください。":      "請|求|書|の|内|容|を|ご|確|認|く|だ|さ|い。",
		"「ハーバー歯科」様（担当：ウィット様）":  "「ハー|バー|歯|科」|様|（担|当：|ウィッ|ト|様）",
		"コンピューター・サーバー・ルーター":    "コ|ン|ピュー|ター・|サー|バー・|ルー|ター",
		"一行目。「二行目」！？三行目…四行——五": "一|行|目。|「二|行|目」！？|三|行|目…|四|行|——|五",
		"合計金額：¥1,234,000（税込）":  "合|計|金|額：|¥1,234,000|（税|込）",
		"料金は￥5,000、割引率は10％です。": "料|金|は|￥5,000、|割|引|率|は|10％|で|す。",
		"100%還元（第1回）":          "100%|還|元|（第|1|回）",
		"PayPal（手数料3%）で":       "PayPal|（手|数|料|3%）|で",
		"ABC株式会社XYZ":           "ABC|株|式|会|社|XYZ",
		"東京都丸の内1-2-3":          "東|京|都|丸|の|内|1-|2-|3",
		"価格:100円、数量:3個":        "価|格:100|円、|数|量:3|個",
		"【重要】お願い〔再送〕佐々木様":      "【重|要】|お|願|い|〔再|送〕|佐々|木|様",
		"メール:a@b.example、電話":   "メー|ル:a@b.example、|電|話",
		"漢％字￥漢":                "漢％|字|￥漢",
		"か\u3099漢":             "か\u3099|漢",
		"漢\u3000字":             "漢\u3000|字",
		"ゝ・ァｯ":                 "ゝ・ァｯ",
		"A（B）C":                "A|（B）|C",
		"（税）％と￥「参考」":           "（税）％|と|￥「参|考」",
		// Chinese: its curly quotation marks hold as brackets do.
		"他说：“请尽快付款。”然后离开了。":    "他|说：|“请|尽|快|付|款。”|然|后|离|开|了。",
		"“发票”与‘收据’，均可":         "“发|票”|与|‘收|据’，|均|可",
		"手续费3%），或支票。":          "手|续|费|3%），|或|支|票。",
		"联系电话：(802) 555-0142。": "联|系|电|话：|(802) |555-|0142。",
		"查收？谢谢……":              "查|收？|谢|谢……",
		// Korean breaks at its spaces, and where Chrome parts a Hangul word
		// from a bracket or a mark.
		"결제 기한 내에 납부해 주시기 바랍니다.": "결제 |기한 |내에 |납부해 |주시기 |바랍니다.",
		"삼성전자(SEC) 귀하, 1,000원":   "삼성전자|(SEC) |귀하, |1,000원",
		"(주)삼성":                  "(주)|삼성",
		"㈜삼성 100%할인":             "㈜|삼성 |100%|할인",
		"A사 제1호":                 "A사 |제1호",
		"가-나가,나":                 "가-|나가,|나",
		"가“나”다":                  "가|“나”|다",
		"漢가アㄱ":                   "漢가アㄱ",
		"₩1,000원(VAT)":           "₩1,000원|(VAT)",
		"가+나$1":                  "가|+나|$1",
	} {
		got := pieces(s)
		if strings.Join(got, "|") != want {
			t.Errorf("pieces(%q) = %q, want %q", s, strings.Join(got, "|"), want)
		}
		if strings.Join(got, "") != s {
			t.Errorf("pieces(%q) lost something: %q", s, got)
		}
	}
}

// TestEastAsianLines sets Japanese and Chinese without spaces in lines of
// every width from the narrowest that holds its longest unbreakable piece
// up: no line starts with a closing mark, a small kana or the prolonged sound
// mark, or ends with an opening one, none is wider than its width, and nothing
// is lost.
func TestEastAsianLines(t *testing.T) {
	const never, ends = "、。，．・：；？！）」』】〕〉》％ー々っゃゅょァッ", "（「『【〔〈《￥"
	tf := service(t).faces
	text := "「ハーバー&パイン歯科」様（ご担当：ウィットロック様）には、サーバー・ネットワーク機器の交換作業（2台分）と" +
		"セットアップをお願いします。合計￥1,234,000（税込）【至急】『重要』！？〔再送〕《確認》他说：“请尽快付款。”然后离开了。"
	for _, st := range []style{{face: tf.in("ja").inter[400], size: 14}, {face: tf.in("zh-CN").inter[700], size: 17}} {
		// The longest piece is the amount, "￥1,234,000"; a line narrower
		// than it has to break it.
		for width := line(text, st).narrowest(); width <= 400; width += 7 {
			lines := st.lines(text, width, normal)
			if got := strings.Join(lines, ""); got != text {
				t.Fatalf("at %v wide, the text was set as %q", width, lines)
			}
			for _, l := range lines {
				first, _ := utf8.DecodeRuneInString(l)
				last, _ := utf8.DecodeLastRuneInString(l)
				if strings.ContainsRune(never, first) || strings.ContainsRune(ends, last) || st.width(l) > width {
					t.Errorf("at %v wide, a line is %q (%v wide)", width, l, st.width(l))
				}
			}
		}
	}
}
