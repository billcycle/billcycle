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
	"context"
	"fmt"
	"path"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// The folders of an export of everything the files staff uploaded are
// kept in, by what each is for.
const (
	brandFolder        = "files/brand"
	certificatesFolder = "files/tax-certificates"
	proofsFolder       = "files/quote-proofs"
)

// extensions are the extension of a file of each type BillCycle keeps, as
// its bytes were found to be (services/files): a PDF, a PNG or JPEG
// picture, or a saved email.
var extensions = map[string]string{
	"application/pdf": ".pdf", "image/png": ".png", "image/jpeg": ".jpg", "message/rfc822": ".eml",
}

// upload is a file staff uploaded that an export of everything holds: the
// folder it is written into, the name of what it belongs to, which it is
// named after, and its ID.
type upload struct {
	folder string
	name   string
	id     uint64
}

// uploads are the files staff uploaded that an export of everything
// holds: the brand's pictures that b, Settings › Branding, names; the copy
// kept of each customer's tax exemption certificate, named after the
// customer; and the proof kept of each quote's approval given to staff,
// named after the quote. Each kind is in the order its CSV file lists
// what it belongs to.
func (r *records) uploads(b settings.Branding) []upload {
	var out []upload
	for _, p := range []struct {
		name string
		id   int
	}{{"logo", b.Logo}, {"logo-dark", b.LogoDark}, {"icon", b.Icon}} {
		if p.id > 0 {
			out = append(out, upload{brandFolder, p.name, uint64(p.id)})
		}
	}
	for _, c := range r.customers {
		if c.ExemptionCopyID != nil {
			out = append(out, upload{certificatesFolder, c.Name, *c.ExemptionCopyID})
		}
	}
	for _, q := range r.quotes {
		if d, ok := r.decision[q.ID]; ok && d.ProofFileID != nil {
			out = append(out, upload{proofsFolder, q.Number, *d.ProofFileID})
		}
	}
	return out
}

// writeUploads reads each of files, one at a time, once the records are,
// as the PDFs are drawn, and writes it into z in its folder, under the name
// of what it belongs to with the extension of what it is, made one every
// system can keep (entryName) and the only one of its name in its folder
// (names). It counts each as a PDF, as reading and packing one takes about
// as long. A file gone since its record was read, which BillCycle never
// does to a file a record names, is left out and logged; one that cannot
// be read fails the export.
func (s *Service) writeUploads(ctx context.Context, z *zip.Writer, files []upload, m *meter) error {
	taken := names{}
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		var kept models.StoredFile
		err := s.db.WithContext(ctx).Select("id", "content_type", "content").Take(&kept, f.id).Error
		if db.IsNotFound(err) {
			s.log.Warn("a file an export holds is gone", "file", f.id, "folder", f.folder)
			m.did(pdfWeight)
			continue
		}
		if err != nil {
			return fmt.Errorf("read file %d: %w", f.id, err)
		}
		name := f.folder + "/" + taken.unique(f.folder,
			entryName(f.name, path.Base(f.folder), extensions[kept.ContentType]))
		w, err := s.create(z, name, zip.Deflate)
		if err != nil {
			return err
		}
		if _, err := w.Write(kept.Content); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
		m.did(pdfWeight)
	}
	return nil
}
