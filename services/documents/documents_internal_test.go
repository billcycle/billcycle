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
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/billcycle/billcycle/models"
)

// pdfString is s as gopdf writes a string in a PDF's information: UTF-16,
// big-endian, after its byte order mark, in hexadecimal.
func pdfString(s string) string {
	var b strings.Builder
	b.WriteString("FEFF")
	for _, r := range s {
		fmt.Fprintf(&b, "%04X", r)
	}
	return b.String()
}

// pageCount is how many pages a PDF says it has.
var pageCount = regexp.MustCompile(`/Type /Page\b`)

func TestInvoice(t *testing.T) {
	s := service(t)
	f, err := s.Invoice(sample(models.InvoiceDue), stamped)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "INV-2026-0142 Harbor & Pine Dental.pdf" || f.Pages != 1 || !bytes.HasPrefix(f.Data, []byte("%PDF-")) {
		t.Errorf("the invoice is %q, %d pages, starting %q", f.Name, f.Pages, f.Data[:8])
	}
	for _, want := range []string{
		"/MediaBox [ 0 0 612.00 792.00 ]",
		"/Title <" + pdfString("Invoice INV-2026-0142") + ">",
		"/Author <" + pdfString("Larkspur Studio") + ">",
		// The fonts the sheet sets, and the stamp a picture, so not its
		// face.
		"/BaseFont /inter-latin-700", "/BaseFont /inter-latin-400-tnum-calt",
	} {
		if !bytes.Contains(f.Data, []byte(want)) {
			t.Errorf("the PDF does not say %s", want)
		}
	}
	if n := len(pageCount.FindAll(f.Data, -1)); n != 1 || bytes.Contains(f.Data, []byte("big-shoulders")) {
		t.Errorf("the PDF has %d pages, or carries the stamp's face", n)
	}
	// A4; a paper Settings does not know is Letter; a void invoice's stamp
	// is drawn in the stamp's own face; a language with no catalog is
	// English.
	inv := sample(models.InvoiceVoid)
	inv.Invoice.SentAs.Language = "fr"
	for _, tt := range []struct {
		opt  Options
		want string
	}{
		{Options{Paper: PaperA4, Stamps: true}, "/MediaBox [ 0 0 595.28 841.89 ]"},
		{Options{Paper: "legal", Stamps: true}, "/MediaBox [ 0 0 612.00 792.00 ]"},
	} {
		opt, want := tt.opt, tt.want
		f, err := s.Invoice(inv, opt)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(f.Data, []byte(want)) || !bytes.Contains(f.Data, []byte("/BaseFont /big-shoulders-latin-900")) || f.Name != "INV-2026-0142.pdf" {
			t.Errorf("on %q paper the PDF is %q and says %q", opt.Paper, f.Name, want)
		}
	}
	for name, edit := range map[string]func(*Invoice){
		"no number":       func(inv *Invoice) { inv.Invoice.Number = nil },
		"nothing it said": func(inv *Invoice) { inv.Invoice.SentAs = nil },
	} {
		inv := sample(models.InvoiceDue)
		edit(&inv)
		if _, err := s.Invoice(inv, stamped); err == nil || !strings.Contains(err.Error(), "only a sent invoice") {
			t.Errorf("%s: Invoice = %v", name, err)
		}
	}
}

// cutStamp is the stamps built in, but with state's cut to the head of its
// picture, which reads well while the rest of it is not there.
func cutStamp(t *testing.T, state string) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	err := fs.WalkDir(stampFiles, "stamps", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := stampFiles.ReadFile(path)
		if path == "stamps/"+state+".png" {
			b = b[:64]
		}
		files[path] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// An invoice whose PDF cannot be written says which.
func TestInvoiceThatCannotBeDrawn(t *testing.T) {
	s, err := newService(fontFiles, wordFiles, cutStamp(t, "due"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Invoice(sample(models.InvoiceDue), stamped); err == nil || !strings.Contains(err.Error(), "draw invoice INV-2026-0142") {
		t.Errorf("Invoice = %v", err)
	}
}

func TestNewService(t *testing.T) {
	if _, err := New(); err != nil {
		t.Fatal(err)
	}
	for name, files := range map[string][3]fstest.MapFS{
		"fonts/inter-latin-400-normal.woff": {{}, nil, nil},
		"no catalog for en":                 {nil, {}, nil},
		"the due stamp":                     {nil, nil, {}},
	} {
		fonts, catalogs, pictures := fs.FS(fontFiles), fs.FS(wordFiles), fs.FS(stampFiles)
		if files[0] != nil {
			fonts = files[0]
		}
		if files[1] != nil {
			catalogs = files[1]
		}
		if files[2] != nil {
			pictures = files[2]
		}
		if _, err := newService(fonts, catalogs, pictures); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("newService = %v, want it to say %s", err, name)
		}
	}
}

func TestFileName(t *testing.T) {
	for _, c := range []struct{ form, customer, want string }{
		{"", "Harbor & Pine Dental", "INV-0001.pdf"},
		{"{number} {customer}.pdf", "Harbor & Pine Dental", "INV-0001 Harbor & Pine Dental.pdf"},
		{"{customer} - {number}.pdf", "Kestrel Law", "Kestrel Law - INV-0001.pdf"},
		// What a file name cannot hold somewhere is taken out, and the
		// spaces that leaves run together.
		{"{number} {customer}.pdf", `A/B: "C" <D>|E*?\F`, "INV-0001 A B C D E F.pdf"},
		{"{number} {customer}.pdf", "Tab\tand\nline", "INV-0001 Tab and line.pdf"},
		{"{number}", "Kestrel Law", "INV-0001"},
	} {
		if got := FileName(c.form, "INV-0001", c.customer); got != c.want {
			t.Errorf("FileName(%q, %q) = %q, want %q", c.form, c.customer, got, c.want)
		}
	}
}

// many is the sample with n lines, each said apart.
func many(n int) Invoice {
	inv := sample(models.InvoiceDue)
	inv.Lines = nil
	for i := range n {
		inv.Lines = append(inv.Lines, models.InvoiceLine{
			Kind: models.LineItem, Description: fmt.Sprintf("Line %d", i+1), Details: "Imaging, data transfer and printer setup",
			Quantity: 1000, UnitPrice: 12500, Amount: 12500,
		})
	}
	return inv
}

func TestPaginate(t *testing.T) {
	// Every page ends with its foot saying which it is; every page the
	// lines run onto starts with their head again, at the page's top; the
	// head never ends a page without a row under it; and the totals never
	// open a page alone.
	for n := range 60 {
		pages := laidOut(t, many(n), stamped)
		for i, p := range pages {
			got := said(p)
			foot := fmt.Sprintf("Larkspur Studio · Invoice INV-2026-0142 · Page %d of %d", i+1, len(pages))
			if got[len(got)-1] != foot {
				t.Fatalf("%d lines: page %d ends %q", n, i+1, got[len(got)-1])
			}
			head, rows := slices.Index(got, "Description"), 0
			for _, s := range got {
				if strings.HasPrefix(s, "Line ") {
					rows++
				}
			}
			// A page after the first opens on the lines' head, or on the
			// notes, their hairline at its top: the margin above either is
			// dropped there.
			if first := p.texts[0]; i > 0 && !(first.text == "Description" && near(first.y, marginY+10+13)) && !near(first.y, marginY+1+20+13) {
				t.Errorf("%d lines: page %d opens on %q, %v down", n, i+1, first.text, first.y)
			}
			if head >= 0 && n > 0 && rows == 0 {
				t.Errorf("%d lines: page %d's head has no row under it", n, i+1)
			}
			if slices.Contains(got, "Subtotal") && n > 0 && rows == 0 {
				t.Errorf("%d lines: page %d opens on the totals alone", n, i+1)
			}
		}
	}
	// A4 is taller, so more of the lines go on a page, and narrower.
	letter, a4 := laidOut(t, many(40), stamped), laidOut(t, many(40), Options{Paper: PaperA4})
	if len(a4) > len(letter) || !near(right(at(t, a4[0], "Amount")), papers[PaperA4].w-marginX) {
		t.Errorf("A4 takes %d pages to Letter's %d, its lines to %v", len(a4), len(letter), right(at(t, a4[0], "Amount")))
	}
}
