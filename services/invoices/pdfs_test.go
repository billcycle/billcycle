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

package invoices_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/testsupport"
)

// The invoices chosen on the list come in one zip, each PDF under its file's
// name; a number given twice is drawn once.
func TestPDFs(t *testing.T) {
	w := newWorld(t)
	d, first := w.sentToKestrel(t)
	second := *w.send(t, w.make(t, redesign(&d.Customer)), "billing@kestrel.example").Invoice.Number
	w.rules.v.Invoicing.PDFName = "{number} {customer}.pdf"

	f, err := w.svc.PDFs(t.Context(), []string{first, " " + second, first, ""})
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Invoices "+today+".zip" {
		t.Errorf("the zip is %q", f.Name)
	}
	zr, err := zip.NewReader(bytes.NewReader(f.Data), int64(len(f.Data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range zr.File {
		names = append(names, e.Name)
		r, err := e.Open()
		if err != nil {
			t.Fatal(err)
		}
		head, _ := io.ReadAll(io.LimitReader(r, 5))
		_ = r.Close()
		if string(head) != "%PDF-" || e.Method != zip.Deflate {
			t.Errorf("%s holds %q", e.Name, head)
		}
	}
	if want := []string{first + " Kestrel Law.pdf", second + " Kestrel Law.pdf"}; !slices.Equal(names, want) {
		t.Errorf("the zip holds %q, want %q", names, want)
	}
}

// A download of nothing, of too much, or of an invoice nobody has is
// refused; what cannot be read or drawn is the server's failure, saying so.
func TestPDFsRefused(t *testing.T) {
	w := newWorld(t)
	_, number := w.sentToKestrel(t)
	many := make([]string, 101)
	for i := range many {
		many[i] = "INV-" + strings.Repeat("9", i+1)
	}
	for name, c := range map[string]struct {
		numbers []string
		code    apierr.Code
	}{
		"nothing":         {[]string{" ", ""}, apierr.CodeValidation},
		"too many":        {many, apierr.CodeValidation},
		"no such invoice": {[]string{number, "INV-1999-0042"}, apierr.CodeNotFound},
	} {
		if _, err := w.svc.PDFs(t.Context(), c.numbers); !coded(err, c.code) {
			t.Errorf("%s: PDFs = %v", name, err)
		}
	}
	drawn := w.drawing()
	drawn.err = errors.New("no ink")
	if _, err := w.svc.PDFs(t.Context(), []string{number}); !errors.Is(err, drawn.err) {
		t.Errorf("PDFs = %v, want the drawing's failure", err)
	}
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
	if _, err := w.svc.PDFs(t.Context(), []string{number}); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "find the invoices") {
		t.Errorf("PDFs = %v, want the failure", err)
	}
}
