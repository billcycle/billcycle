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
	"bytes"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// in is what a business writing in each language says to a customer of its
// own: the customer's name, the first line of their address, their country,
// and a line of an invoice, as long as the sheet would ever be given one.
var spoken = map[string]struct{ name, address, country, line string }{
	"en":    {"Harbor & Pine Dental", "48 Fore Street", "US", "Website care, December"},
	"de":    {"Müller & Söhne GmbH", "Königstraße 12", "DE", "Überprüfung der Netzwerkgeräte"},
	"es":    {"Peña Diseño S.L.", "Calle Álvaro, 3", "ES", "Revisión de la instalación"},
	"fr":    {"Atelier Lumière", "4 rue de l'Église", "FR", "Mise à jour du système"},
	"it":    {"Officina Rossi", "Via Verità, 8", "IT", "Attività di manutenzione"},
	"nl":    {"Van den Berg & Zonen", "Dorpsstraat 1", "NL", "Onderhoud van de werkplekken"},
	"pl":    {"Łukasz Wójcik – Żółć", "ul. Świętokrzyska 5", "PL", "Przegląd i aktualizacja serwerów"},
	"pt-BR": {"João Araújo Informática", "Rua da Consolação, 100", "BR", "Configuração da estação de trabalho"},
	"ko":    {"서울상사 주식회사", "종로구 세종대로 1", "KR", "서버 이전 작업 일체 (야간 대응 포함)"},
	"ja":    {"株式会社山田商店 様", "千代田区丸の内1-1-1", "JP", "サーバー移行作業一式（夜間対応を含む）"},
	"zh-CN": {"上海明远科技有限公司", "浦东新区世纪大道100号", "CN", "服务器迁移服务（含夜间处理）"},
}

// written is sample's invoice as the business of lang sends it to a customer
// of its own.
func written(lang string) Invoice {
	inv := sample(models.InvoiceDue)
	says := spoken[lang]
	as := inv.Invoice.SentAs
	as.Language, as.Customer.Name, as.Customer.AddressLine1, as.Customer.Country = lang, says.name, says.address, says.country
	inv.Invoice.Title = says.line
	inv.Lines[0].Description, inv.Lines[1].Details = says.line, says.line
	return inv
}

// An invoice and a receipt are drawn in every language BillCycle writes in,
// each with the customer's own name and words, and those in Japanese,
// Chinese and Korean carry the language's own Asian font.
func TestEveryLanguage(t *testing.T) {
	s := service(t)
	for _, lang := range utils.Languages() {
		t.Run(lang, func(t *testing.T) {
			says, ok := spoken[lang]
			if !ok {
				t.Fatalf("nothing to say in %s", lang)
			}
			inv, err := s.Invoice(written(lang), stamped)
			if err != nil {
				t.Fatal(err)
			}
			r := receipt()
			r.Language, r.Customer.Name, r.Customer.City = lang, says.name, says.address
			paid, err := s.Receipt(r, stamped)
			if err != nil {
				t.Fatal(err)
			}
			font := map[string]string{"ja": "noto-sans-jp", "zh-CN": "noto-sans-sc", "ko": "noto-sans-kr"}[lang]
			for name, f := range map[string]*File{"invoice": inv, "receipt": paid} {
				// Two pages where the words are long enough to push the notes
				// over, as they would on the screen.
				if !bytes.HasPrefix(f.Data, []byte("%PDF-")) || f.Pages < 1 || f.Pages > 2 {
					t.Errorf("the %s is %d pages beginning %q", name, f.Pages, f.Data[:min(5, len(f.Data))])
				}
				for _, weight := range []string{"-400", "-700"} {
					if has := bytes.Contains(f.Data, []byte("/BaseFont /"+font+weight)); font != "" && !has {
						t.Errorf("the %s carries no %s%s", name, font, weight)
					}
				}
				if font == "" && bytes.Contains(f.Data, []byte("/BaseFont /noto")) {
					t.Errorf("the %s carries a font it does not need", name)
				}
			}
		})
	}
}

// A line of Japanese or Chinese has no spaces to break at, and Korean breaks
// only at its own: a long one wraps inside its column from one page to the
// next, every page ends with its foot, and the totals are never alone.
func TestLongTextWraps(t *testing.T) {
	s := service(t)
	for lang, text := range map[string]string{
		"ja": "お客様のサーバーの移行作業一式（夜間対応を含む）。ネットワーク機器の設定変更、" +
			"データのバックアップおよび復元の確認を行います。",
		"zh-CN": "为客户的服务器提供迁移服务（含夜间处理），包括网络设备配置变更、数据备份以及恢复验证。",
		"ko":    "고객 서버 이전 작업 일체(야간 대응 포함). 네트워크 장비 설정 변경, 데이터 백업 및 복원 확인을 수행합니다.",
	} {
		t.Run(lang, func(t *testing.T) {
			inv := written(lang)
			inv.Invoice.Title, inv.Invoice.TermsText = text, strings.Repeat(text, 3)
			inv.Lines = nil
			for range 24 {
				inv.Lines = append(inv.Lines, models.InvoiceLine{
					Kind: models.LineItem, Description: strings.Repeat(text, 2), Details: text,
					Quantity: 1000, UnitPrice: 12500, Amount: 12500,
				})
			}
			sh, pp := sheetOf(t, s, inv, stamped)
			pages := sh.paginate(pp)
			if len(pages) < 3 {
				t.Fatalf("it is %d pages", len(pages))
			}
			document := sh.w.t("sheet.word") + " " + sh.num
			for i, p := range pages {
				foot := sh.w.t("sheet.foot", "seller", "Larkspur Studio", "document", document,
					"page", strconv.Itoa(i+1), "pages", strconv.Itoa(len(pages)))
				if got := said(p); got[len(got)-1] != foot {
					t.Errorf("page %d ends %q, not %q", i+1, got[len(got)-1], foot)
				}
				wrapped := 0
				for j, m := range p.texts {
					if m.x < sheetLeft-0.01 || right(m) > sheetRight+0.01 {
						t.Errorf("page %d: %q runs from %v to %v", i+1, m.text, m.x, right(m))
					}
					if len([]rune(m.text)) > 10 && strings.Contains(strings.Repeat(text, 3), m.text) {
						wrapped++
					}
					// Nothing on a line runs into what is beside it.
					for _, o := range p.texts[j+1:] {
						if near(m.y, o.y) && m.x < right(o)-0.5 && o.x < right(m)-0.5 {
							t.Errorf("page %d: %q and %q overlap", i+1, m.text, o.text)
						}
					}
				}
				if slices.Contains(said(p), sh.w.t("sheet.subtotal")) && wrapped == 0 {
					t.Errorf("page %d opens on the totals alone", i+1)
				}
			}
		})
	}
}

// In every language a stamp's word stands inside its fine inner frame: one in
// Chinese characters, kana or Hangul set as tall as English's capitals, and
// one with an accent in a frame made taller. The kit's pictures, which say
// their words in English, stamp only English.
func TestStampsFit(t *testing.T) {
	s := service(t)
	// The inner edge of the fine inner frame (drawStamp).
	const inner = (stampFrame+0.055)*stampSize + 0.05*stampSize
	capital, _ := style{face: s.faces.stamp, size: stampSize}.extent("H")
	for _, lang := range utils.Languages() {
		sh, _ := sheetOf(t, s, written(lang), stamped)
		stamps := map[string]string{"receipt.stamp": models.InvoicePaid, "statement.stamp": models.InvoiceOverdue}
		for _, standing := range standings {
			stamps[standing] = standing
		}
		for of, standing := range stamps {
			m, ok := sh.stamp(standing)
			if of != standing {
				m, ok = sh.stampSaying(standing, of)
			}
			if !ok {
				t.Fatalf("%s: no stamp for %s", lang, of)
			}
			above, below := style{face: m.st.face, size: m.st.size}.extent(m.word)
			if m.base-above < inner-0.01 || m.base+below > m.h-inner+0.01 {
				t.Errorf("%s: %q stands from %v to %v of %v", lang, m.word, m.base-above, m.base+below, m.h)
			}
			if ideographic(m.word) && math.Abs(above+below-capital) > 0.5 {
				t.Errorf("%s: %q stands %v tall, capitals %v", lang, m.word, above+below, capital)
			}
			if !ideographic(m.word) && m.st.size != stampSize {
				t.Errorf("%s: %q is set at %v", lang, m.word, m.st.size)
			}
			_, pictured := s.stamps[standing]
			if (m.art != nil) != (pictured && lang == fallback) {
				t.Errorf("%s: %q has art: %v", lang, m.word, m.art != nil)
			}
		}
	}
}
