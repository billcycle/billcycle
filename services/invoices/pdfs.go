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

package invoices

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
)

// maxPDFs is the most invoices one download carries: a page of the list, and
// more.
const maxPDFs = 100

// PDFs is the sent invoices with the numbers given drawn as their PDFs, in
// one zip, as the invoices list downloads those chosen on it: each as PDF
// draws it, under its file's name, which Settings makes unique by its number.
// A number given twice is drawn once; one no invoice has is not found, and
// neither is the download. The zip is named for today, where the business is.
func (s *Service) PDFs(ctx context.Context, numbers []string) (*documents.File, error) {
	seen := map[string]bool{}
	var wanted []string
	for _, n := range numbers {
		if n = strings.TrimSpace(n); n != "" && !seen[n] {
			seen[n] = true
			wanted = append(wanted, n)
		}
	}
	switch {
	case len(wanted) == 0:
		return nil, invalid("number", "Choose the invoices to download.")
	case len(wanted) > maxPDFs:
		return nil, invalid("number", "Download at most %d invoices at once.", maxPDFs)
	}
	var found []models.Invoice
	if err := s.db.WithContext(ctx).Where("number IN ?", wanted).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the invoices: %w", err)
	}
	byNumber := make(map[string]models.Invoice, len(found))
	for _, inv := range found {
		byNumber[*inv.Number] = inv
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range wanted {
		inv, ok := byNumber[n]
		if !ok {
			return nil, noInvoice(n)
		}
		f, err := s.drawn(ctx, s.db, inv)
		if err != nil {
			return nil, err
		}
		// The zip is written to a buffer, which never fails a write, so
		// neither does the zip.
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: s.now()})
		_, _ = w.Write(f.Data)
	}
	_ = zw.Close()
	return &documents.File{Name: "Invoices " + s.Today() + ".zip", Data: buf.Bytes()}, nil
}
