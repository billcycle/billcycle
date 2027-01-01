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

package exports

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
)

// A document's file name is kept as Settings gives it when every system
// keeps it as it is, and otherwise made one that each does: no path in it,
// nothing a Windows folder refuses, no name Windows keeps for a device, not
// hidden, not too long, and a PDF's.
func TestEntryName(t *testing.T) {
	long := strings.Repeat("Harbor & Pine Dental ", 20) + "INV-0042.pdf"
	for _, tt := range []struct {
		name, want string
	}{
		{"INV-2026-0013 Harbor & Pine Dental.pdf", "INV-2026-0013 Harbor & Pine Dental.pdf"},
		{"INV-0042.PDF", "INV-0042.PDF"},
		{"../../etc/passwd.pdf", "etc passwd.pdf"},
		{`C:\Users\INV-0042.pdf`, "C Users INV-0042.pdf"},
		{"..", "invoices.pdf"},
		{".pdf", "invoices.pdf"},
		{"", "invoices.pdf"},
		{"a:b*c?d\"e<f>g|h.pdf", "a b c d e f g h.pdf"},
		{"tab\there\x00.pdf", "tab here.pdf"},
		{".hidden INV-1.pdf", "hidden INV-1.pdf"},
		{"INV-1 Kestrel Law. .pdf", "INV-1 Kestrel Law.pdf"},
		{"INV-1 notes.txt", "INV-1 notes.txt.pdf"},
		{"CON.pdf", "_CON.pdf"},
		{"aux.final.pdf", "_aux.final.pdf"},
		{"com7.pdf", "_com7.pdf"},
		{"LPT9 INV-1.pdf", "LPT9 INV-1.pdf"},
		{"COM0.pdf", "COM0.pdf"},
		{"CONSOLE.pdf", "CONSOLE.pdf"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := entryName(tt.name, "invoices", ".pdf"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("a long name", func(t *testing.T) {
		got := entryName(long, "invoices", ".pdf")
		if len(got)+len(" (99999)") > maxName || !strings.HasSuffix(got, "Dental.pdf") {
			t.Errorf("got %q, %d bytes", got, len(got))
		}
	})
	t.Run("a long name cut within a letter", func(t *testing.T) {
		got := entryName(strings.Repeat("é", 150)+".pdf", "invoices", ".pdf")
		if !strings.HasSuffix(got, "é.pdf") || len(got)+len(" (99999)") > maxName {
			t.Errorf("got %q", got)
		}
	})
}

// A name taken in a folder, in any case, is told apart by the first number
// from 2 that makes it the only one; the same name in another folder is
// its own.
func TestUnique(t *testing.T) {
	taken := names{}
	var got []string
	for _, n := range []struct{ folder, name string }{
		{"invoices", "INV-1.pdf"}, {"invoices", "inv-1.pdf"}, {"invoices", "INV-1.pdf"}, {"receipts", "INV-1.pdf"},
		{"invoices", "INV-1 (2).pdf"},
	} {
		got = append(got, n.folder+"/"+taken.unique(n.folder, n.name))
	}
	want := []string{
		"invoices/INV-1.pdf", "invoices/inv-1 (2).pdf", "invoices/INV-1 (3).pdf", "receipts/INV-1.pdf",
		"invoices/INV-1 (2) (2).pdf",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// drawing is a drawer of every kind of document that draws each as a PDF
// named by the name given, or fails to draw the one with the ID given.
type drawing struct {
	names map[uint64]string
	fail  uint64
}

func (d drawing) Attachment(_ context.Context, kind string, id uint64) (*mail.Attachment, error) {
	if id == d.fail {
		return nil, errFailing
	}
	return &mail.Attachment{Name: d.names[id], Data: []byte(fmt.Sprintf("%%PDF-1.7 %s %d", kind, id))}, nil
}

// The PDFs are drawn one at a time into their kinds' folders, under names
// every system keeps, each the only one of its name in its folder, and each
// counted as many rows; one that cannot be drawn, or written, fails the
// export, as the server stopping does.
func TestWritePDFs(t *testing.T) {
	s := service(t, 0)
	r := &records{
		invoices: []models.Invoice{{ID: 1, Number: of("INV-1")}, {ID: 2}, {ID: 3, Number: of("inv-1")}},
		quotes:   []models.Quote{{ID: 4, Status: models.QuotePending}, {ID: 5, Status: models.QuoteDraft}},
		payments: []models.Payment{
			{ID: 6, Status: models.PaymentSucceeded}, {ID: 7, Status: models.PaymentPending},
			{ID: 8, Status: models.PaymentFailed}, {ID: 9, Status: models.PaymentRefunded},
		},
		creditNotes: []models.CreditNote{{ID: 10, Status: "void"}},
	}
	docs := r.documents()
	if want := []document{
		{models.LinkInvoice, 1}, {models.LinkInvoice, 3}, {models.LinkQuote, 4}, {models.LinkReceipt, 6},
		{models.LinkReceipt, 9}, {models.DocumentCreditNote, 10},
	}; !slices.Equal(docs, want) {
		t.Fatalf("documents = %v, want %v", docs, want)
	}
	s.sources.Documents = drawing{names: map[uint64]string{
		1: "INV-1.pdf", 3: "INV-1.pdf", 4: "QUO/1.pdf", 6: "RCT-1.pdf", 9: "RCT-2.pdf", 10: "",
	}}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	m := &meter{s: s, id: 1}
	if err := s.writePDFs(t.Context(), z, docs, m); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if m.done != 6*pdfWeight {
		t.Errorf("done %d", m.done)
	}
	read, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range read.File {
		got = append(got, f.Name)
	}
	want := []string{
		"invoices/INV-1.pdf", "invoices/INV-1 (2).pdf", "quotes/QUO 1.pdf", "receipts/RCT-1.pdf", "receipts/RCT-2.pdf",
		"credit-notes/credit-notes.pdf",
	}
	if !slices.Equal(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}

	s.sources.Documents = drawing{fail: 4}
	if err := s.writePDFs(t.Context(), zip.NewWriter(io.Discard), docs, m); !errors.Is(err, errFailing) {
		t.Errorf("a document that cannot be drawn = %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := s.writePDFs(ctx, zip.NewWriter(io.Discard), docs, m); !errors.Is(err, context.Canceled) {
		t.Errorf("drawing once stopping = %v", err)
	}
}

// A PDF that cannot be written into the export's file says so: one too
// large to be held back as it is written, and one held back, as the next
// is begun and the one before it ends.
func TestWritePDFsThatCannotWrite(t *testing.T) {
	s := service(t, 0)
	docs := []document{{models.LinkInvoice, 1}, {models.LinkInvoice, 2}}
	for _, tt := range []struct {
		name string
		size int
	}{
		{"as it is written", 256 << 10},
		{"as the next is begun", 12 << 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s.sources.Documents = noise(tt.size)
			if err := s.writePDFs(t.Context(), zip.NewWriter(&broken{}), docs, &meter{s: s, id: 1}); !errors.Is(err,
				errBroken) {
				t.Errorf("writePDFs = %v", err)
			}
		})
	}
}

// noise draws every document as a PDF of that many bytes that no
// compression makes shorter.
type noise int

func (n noise) Attachment(context.Context, string, uint64) (*mail.Attachment, error) {
	data := make([]byte, 0, int(n)+sha256.Size)
	sum := sha256.Sum256([]byte("noise"))
	for len(data) < int(n) {
		data = append(data, sum[:]...)
		sum = sha256.Sum256(sum[:])
	}
	return &mail.Attachment{Name: "INV.pdf", Data: data[:n]}, nil
}
