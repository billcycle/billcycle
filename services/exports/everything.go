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
// what the list of customers shows beside each (besides); then the PDF of
// every document sent, drawn one at a time (writePDFs).
func (s *Service) everything(ctx context.Context, _ *models.Export, z *zip.Writer, m *meter) error {
	var b *beside
	r, err := s.load(ctx, func(tx *gorm.DB, r *records) (err error) {
		b, err = s.besides(ctx, tx, r)
		return err
	})
	if err != nil {
		return err
	}
	tables, docs := s.tables(r, b), r.documents()
	for _, t := range tables {
		m.plan(int64(t.n))
	}
	m.plan(int64(len(docs)) * pdfWeight)
	for _, t := range tables {
		if err := s.writeTable(ctx, z, t, m); err != nil {
			return err
		}
	}
	return s.writePDFs(ctx, z, docs, m)
}
