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

// Package documents draws documents as PDFs: an invoice now, and a quote, a
// receipt, a credit note and a statement as each is built.
//
// A PDF is the sheet the pages draw (the frontend's InvoiceSheet.vue and
// _paper.scss) laid out again in Go for a page of paper: the same parts,
// words, sizes, gaps, rules and inks, in the same typefaces, kerned and with
// tabular figures as a browser sets them, every CSS pixel three quarters of a
// point, as a page printed at 96 pixels to the inch. The drawing's PDF is the
// screen's sheet on a Letter page with 56 pixels of margin at the top and
// bottom and 60 at the sides, and that is what is drawn, on Letter or A4. It
// is written with gopdf, which needs nothing else installed, and carries
// what it uses of its fonts, so that it prints alike everywhere.
//
// The package knows nothing of the database: it is handed what a document
// says and the settings that shape it, and gives back the file.
package documents

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"sync"
	"unicode"

	"github.com/billcycle/billcycle/models"
)

// The paper a document can be drawn on, as Settings › Invoices & quotes
// names it (settings.PaperSizes).
const (
	PaperLetter = "letter"
	PaperA4     = "a4"
)

// paper is a page's size in CSS pixels.
type paper struct{ w, h float64 }

// papers are the sizes by name: US Letter, 8.5 by 11 inches, and A4, 210 by
// 297 millimetres, at 96 pixels to the inch.
var papers = map[string]paper{
	PaperLetter: {8.5 * 96, 11 * 96},
	PaperA4:     {210 / 25.4 * 96, 297 / 25.4 * 96},
}

// Options shape a document as Settings › Invoices & quotes says: the paper it
// is drawn on (Letter when it names none known); whether it is stamped with
// where it stands; and its file's name, in which {number} is its number and
// {customer} the name of the customer it is for ("{number}.pdf" when it is
// empty). And as Settings › Branding says: Logo is the logo it heads with,
// and PoweredBy the Powered by BillCycle line its foot carries, each a PNG,
// and nil for none (Headed).
type Options struct {
	Paper  string
	Stamps bool
	Name   string

	Logo, PoweredBy []byte
}

// Logos say what a document from the business heads with (services/brand),
// given the file its own logo is kept as, which the document's business
// names (models.SentBusiness.Logo), 0 for none: the PNG of that logo, with
// the Powered by BillCycle line its foot then carries, or BillCycle's logo
// alone.
type Logos interface {
	Heading(ctx context.Context, id uint64) (logo, poweredBy []byte, err error)
}

// Headed is opt with the logo a document whose business's own logo is kept
// as file id heads with, as logos say, and the Powered by its foot carries.
// With no logos it heads with none.
func Headed(ctx context.Context, logos Logos, opt Options, id uint64) (Options, error) {
	if logos == nil {
		return opt, nil
	}
	logo, powered, err := logos.Heading(ctx, id)
	if err != nil {
		return Options{}, fmt.Errorf("read the logo the document heads with: %w", err)
	}
	opt.Logo, opt.PoweredBy = logo, powered
	return opt, nil
}

// Invoice is a sent invoice as its PDF prints it: the invoice, with what it
// said beside its lines when it was sent (SentAs), its lines and taxes, and
// where it stands on the day it is drawn (due, overdue or void), which it is
// stamped with.
type Invoice struct {
	Invoice  models.Invoice
	Lines    []models.InvoiceLine
	Taxes    []models.InvoiceTax
	Standing string
	// PaidOn is the day it was paid in full, where the business is, as
	// 2006-01-02; "" while anything is owed.
	PaidOn string
	// PaidBy is the payment that paid it in full by itself, which a paid
	// invoice's note names; nil when more than one payment paid it, or
	// credit paid some of it, as the note then says only when.
	PaidBy *models.Payment
	// Fees are the late fees standing on it, the first added first, which
	// its totals print under its taxes.
	Fees []models.LateFee
	// DepositNumber is the number of the deposit invoice whose deposit it
	// takes off (models.Invoice.Deposit), which its totals name; "" when it
	// takes none, or the deposit has no number yet.
	DepositNumber string
}

// File is a drawn document: its file's name, the PDF, and how many pages it
// came to.
type File struct {
	Name  string
	Data  []byte
	Pages int
}

// Service draws documents. It reads its catalogs, its stamps and the
// typefaces every document needs when it is made, the rest of its typefaces
// when a document first needs them, and draws any number of documents at
// once.
type Service struct {
	faces  *typefaces
	words  map[string]map[string]string
	stamps map[string]art
}

// New returns the service, or why the files built into it cannot be read.
func New() (*Service, error) {
	return builtIn()
}

// builtIn is the service over the files built in, which is made once, as
// nothing changes one: reading the typefaces takes a while, and each of
// hundreds of tests asks for it.
var builtIn = sync.OnceValues(func() (*Service, error) { return newService(fontFiles, wordFiles, stampFiles) })

// newService is the service drawing with the typefaces, catalogs and stamps
// in fonts, words and stamps: the files built in, but for a test.
func newService(fonts, catalogs, pictures fs.FS) (*Service, error) {
	faces, err := loadTypefaces(fonts)
	if err != nil {
		return nil, err
	}
	w, err := loadWords(catalogs)
	if err != nil {
		return nil, err
	}
	stamps, err := loadStamps(pictures)
	if err != nil {
		return nil, err
	}
	return &Service{faces: faces, words: w, stamps: stamps}, nil
}

// Invoice draws inv as a PDF, in the language it was sent in.
func (s *Service) Invoice(inv Invoice, opt Options) (*File, error) {
	sh, pp, err := s.layout(inv, opt)
	if err != nil {
		return nil, err
	}
	pages := sh.paginate(pp)
	data, err := render(pages, pp, info{
		title:   sh.w.t("sheet.word") + " " + sh.num,
		author:  sh.as.Business.Name,
		created: inv.Invoice.SentAt,
	})
	if err != nil {
		return nil, fmt.Errorf("draw invoice %s: %w", sh.num, err)
	}
	return &File{Name: FileName(opt.Name, sh.num, sh.as.Customer.Name), Data: data, Pages: len(pages)}, nil
}

// layout is the sheet inv is laid out as, and the paper it goes on: in the
// language it was sent in, or English when there is no catalog for that; on
// the paper opt names, or Letter when it names none known. Only a sent
// invoice is drawn, as only a sent one has a number and what it said.
func (s *Service) layout(inv Invoice, opt Options) (*sheet, paper, error) {
	if inv.Invoice.SentAs == nil || inv.Invoice.Number == nil {
		return nil, paper{}, errors.New("draw an invoice: only a sent invoice is drawn")
	}
	w := s.wordsIn(inv.Invoice.SentAs.Locale())
	lang := w.locale.Language()
	pp, ok := papers[opt.Paper]
	if !ok {
		pp = papers[PaperLetter]
	}
	as := *inv.Invoice.SentAs
	return &sheet{
		doc: doc{
			tf: s.faces.in(lang), w: w, lang: lang, business: as.Business, online: as.Paying, currency: inv.Invoice.Currency, opt: opt,
			stamps: s.stamps, width: pp.w - 2*marginX, taxes: inv.Taxes,
		},
		inv: inv, as: as, num: *inv.Invoice.Number,
	}, pp, nil
}

// FileName is a document's file name in form: its number and its customer's
// name put in their places, with whatever a file name cannot hold on one
// system or another taken out of the name, and the spaces that leaves run
// together. A number never holds such a character (Settings refuses a form
// that would give it one), nor does a form. An empty form is "{number}.pdf".
func FileName(form, number, customer string) string {
	if form == "" {
		form = "{number}.pdf"
	}
	safe := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, customer)
	name := strings.NewReplacer("{number}", number, "{customer}", safe).Replace(form)
	ext := path.Ext(name)
	return strings.Join(strings.Fields(strings.TrimSuffix(name, ext)), " ") + ext
}

// onto lays a document's blocks onto pages of the paper: each block under the
// one before it, the margin between them kept, and onto the next page when it
// would run into the room the foot needs at the bottom, where its margin is
// dropped. The lines run onto as many pages as they need, a row at a time,
// and every page they continue on starts with their head again; their head
// never ends a page without a row under it, and when the totals do not fit
// under the last row, the last row goes over with them (unless it is the
// only one on its page), so that no page opens on the totals alone. Every
// page ends with its foot, under its last block, naming the document and
// saying which page of how many it is.
func (d *doc) onto(pp paper, before []block, lines lineTable, after []block, document string) []page {
	top, bottom := marginY, pp.h-marginY
	sample := d.foot(document, 1, 1)
	room := sample.margin + sample.height

	type placed struct {
		b block
		y float64
	}
	var pages [][]placed
	var cur []placed
	y := top
	fits := func(h float64) bool { return y+h+room <= bottom }
	add := func(b block, keep float64) {
		if len(cur) > 0 && !fits(b.margin+b.height+keep) {
			pages, cur, y = append(pages, cur), nil, top
		}
		if len(cur) > 0 {
			y += b.margin
		}
		cur = append(cur, placed{b, y})
		y += b.height
	}
	for _, b := range before {
		add(b, 0)
	}
	if len(lines.rows) > 0 {
		add(lines.head, lines.rows[0].height)
	} else {
		add(lines.head, 0)
	}
	here := 0
	for _, r := range lines.rows {
		if !fits(r.height) && len(cur) > 1 {
			pages, cur, y = append(pages, cur), nil, top
			add(lines.head, 0)
			here = 0
		}
		add(r, 0)
		here++
	}
	if len(after) > 0 && here > 1 && !fits(after[0].margin+after[0].height) {
		last := cur[len(cur)-1]
		pages, cur, y = append(pages, cur[:len(cur)-1]), nil, top
		add(lines.head, 0)
		add(last.b, 0)
	}
	for _, b := range after {
		add(b, 0)
	}
	pages = append(pages, cur)

	out := make([]page, len(pages))
	for i, blocks := range pages {
		last := top
		for _, p := range blocks {
			out[i].place(&p.b.page, marginX, p.y)
			last = p.y + p.b.height
		}
		f := d.foot(document, i+1, len(pages))
		out[i].place(&f.page, marginX, last+f.margin)
	}
	return out
}
