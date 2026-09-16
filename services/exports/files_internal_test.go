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
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// The files an export of everything holds are the brand's pictures that
// Settings names, the copy of each customer's certificate, named after the
// customer, and the proof of each quote's approval given to staff, named
// after the quote, each kind in its CSV file's order.
func TestUploads(t *testing.T) {
	r := &records{
		customers: []models.Customer{
			{ID: 1, Name: "Kestrel Law", ExemptionCopyID: of(uint64(11))}, {ID: 2, Name: "Bluebird Bakery"},
		},
		quotes:   []models.Quote{{ID: 3, Number: "QUO-1"}, {ID: 4, Number: "QUO-2"}, {ID: 5, Number: "QUO-3"}},
		decision: map[uint64]*models.QuoteDecision{3: {ProofFileID: of(uint64(12))}, 4: {}},
	}
	got := r.uploads(settings.Branding{Logo: 21, Icon: 23})
	want := []upload{
		{brandFolder, "logo", 21}, {brandFolder, "icon", 23}, {certificatesFolder, "Kestrel Law", 11},
		{proofsFolder, "QUO-1", 12},
	}
	if !slices.Equal(got, want) {
		t.Errorf("uploads = %v, want %v", got, want)
	}
}

// keepFile keeps a file of type with content, as services/files keeps
// one, and returns its ID.
func keepFile(t *testing.T, s *Service, purpose, contentType string, content []byte) uint64 {
	t.Helper()
	f := models.StoredFile{
		Purpose: purpose, Name: "upload", ContentType: contentType, ByteCount: int64(len(content)),
		SHA256: "0", Content: content, Kept: true, CreatedBy: "Alex Rivera", CreatedAt: clock,
	}
	if err := s.db.Create(&f).Error; err != nil {
		t.Fatal(err)
	}
	return f.ID
}

// Each file is written whole into its folder, under the name of what it
// belongs to with the extension of what it is, made one every system
// keeps and the only one of its name in its folder, each counted as a PDF
// is; one gone is left out; one that cannot be read, or written, fails the
// export, as the server stopping does.
func TestWriteUploads(t *testing.T) {
	s := service(t, 0)
	logo := keepFile(t, s, models.FileLogo, "image/png", []byte("\x89PNG logo"))
	law := keepFile(t, s, models.FileTaxCertificate, "application/pdf", []byte("%PDF-1.7 Kestrel"))
	other := keepFile(t, s, models.FileTaxCertificate, "application/pdf", []byte("%PDF-1.7 another Kestrel"))
	scan := keepFile(t, s, models.FileTaxCertificate, "image/jpeg", []byte("\xff\xd8\xff scan"))
	proof := keepFile(t, s, models.FileQuoteProof, "message/rfc822", []byte("From: Rosa Bell\r\n\r\nYes.\r\n"))
	files := []upload{
		{brandFolder, "logo", logo}, {certificatesFolder, "Kestrel Law", law},
		{certificatesFolder, "kestrel law", other}, {certificatesFolder, "Harbor/Pine: Dental?", scan},
		{certificatesFolder, "Gone Away", 9999}, {proofsFolder, "QUO-2026-0007", proof},
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	m := &meter{s: s, id: 1}
	if err := s.writeUploads(t.Context(), z, files, m); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if m.done != int64(len(files))*pdfWeight {
		t.Errorf("done %d", m.done)
	}
	read, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var order []string
	for _, f := range read.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		got[f.Name] = string(data)
		order = append(order, f.Name)
	}
	want := []string{
		"files/brand/logo.png", "files/tax-certificates/Kestrel Law.pdf",
		"files/tax-certificates/kestrel law (2).pdf", "files/tax-certificates/Harbor Pine Dental.jpg",
		"files/quote-proofs/QUO-2026-0007.eml",
	}
	if !slices.Equal(order, want) {
		t.Errorf("files = %q, want %q", order, want)
	}
	if got["files/brand/logo.png"] != "\x89PNG logo" || got["files/quote-proofs/QUO-2026-0007.eml"] !=
		"From: Rosa Bell\r\n\r\nYes.\r\n" {
		t.Errorf("held %q", got)
	}

	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := s.writeUploads(ctx, zip.NewWriter(io.Discard), files, m); !errors.Is(err, context.Canceled) {
		t.Errorf("reading once stopping = %v", err)
	}
	// One too large to be held back as it is written, and one held back,
	// as the next is begun and the one before it ends.
	for _, size := range []int{256 << 10, 12 << 10} {
		a, err := noise(size).Attachment(t.Context(), models.LinkInvoice, 1)
		if err != nil {
			t.Fatal(err)
		}
		both := []upload{
			{certificatesFolder, "A", keepFile(t, s, models.FileTaxCertificate, "application/pdf", a.Data)},
			{certificatesFolder, "B", keepFile(t, s, models.FileTaxCertificate, "application/pdf", a.Data)},
		}
		if err := s.writeUploads(t.Context(), zip.NewWriter(&broken{}), both, m); !errors.Is(err, errBroken) {
			t.Errorf("files of %d bytes that cannot be written = %v", size, err)
		}
	}
	testsupport.Fail(t, s.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
	if err := s.writeUploads(t.Context(), zip.NewWriter(io.Discard), files, m); !errors.Is(err,
		testsupport.ErrInjected) {
		t.Errorf("a file that cannot be read = %v", err)
	}
}
