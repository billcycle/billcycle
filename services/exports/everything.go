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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// everything writes an export of everything into z: a CSV file of each
// kind of record (tables), every record read at one moment (load), with
// what the list of customers shows beside each (besides); the import file
// of them all (importFile); then the PDF of every document sent, drawn one
// at a time (writePDFs); and the files staff uploaded, read one at a time
// (writeUploads). Each is written in turn, and the first that cannot be
// stops the export.
func (s *Service) everything(ctx context.Context, e *models.Export, z *zip.Writer, m *meter) error {
	var b *beside
	r, err := s.load(ctx, func(tx *gorm.DB, r *records) (err error) {
		b, err = s.besides(ctx, tx, r)
		return err
	})
	if err != nil {
		return err
	}
	r.wording = wording{e.Locale()}
	tables, file, docs := s.tables(r, b), s.importFile(r, s.version), r.documents()
	files := r.uploads(s.settings.Current().Branding)
	writes := make([]func() error, 0, len(tables)+3)
	for _, t := range tables {
		m.plan(int64(t.n))
		writes = append(writes, func() error { return s.writeTable(ctx, z, t, m) })
	}
	m.plan(int64(fileRecords(file)))
	m.plan(int64(len(docs)+len(files)) * pdfWeight)
	writes = append(writes, func() error { return s.writeImportFile(ctx, z, file, m) },
		func() error { return s.writePDFs(ctx, z, docs, m) },
		func() error { return s.writeUploads(ctx, z, files, m) })
	for _, write := range writes {
		if err := write(); err != nil {
			return err
		}
	}
	return nil
}
