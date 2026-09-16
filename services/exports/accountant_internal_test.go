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
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// An export for the accountant whose records cannot be read says so, as
// does one whose files cannot be written into its own.
func TestAnExportForTheAccountantThatFails(t *testing.T) {
	s := service(t, 0)
	e := &models.Export{Kind: models.ExportAccountant, FromOn: "2026-12-01", UntilOn: "2026-12-31"}

	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := s.accountant(ctx, e, zip.NewWriter(io.Discard), &meter{s: s, id: 1}); err == nil {
		t.Error("an export whose records cannot be read is made")
	}

	// Invoices titled with hashes, which no compression makes much
	// shorter, enough of them to be written out before the file ends.
	c := models.Customer{
		Name: "Bluebird Bakery", Slug: "bluebird-bakery", NameKey: "bluebird bakery", EmailKey: "rosa@bluebird.example",
		Currency: "USD", Since: "2026-12-01", CreatedAt: clock, UpdatedAt: clock,
	}
	if err := s.db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("seed"))
	invoices := make([]models.Invoice, 300)
	for i := range invoices {
		sum = sha256.Sum256(sum[:])
		invoices[i] = models.Invoice{
			CustomerID: c.ID, Status: models.InvoiceDue, Number: of(fmt.Sprintf("INV-2026-%04d", i+1)),
			Title: hex.EncodeToString(sum[:]), IssuedOn: "2026-12-01", DueOn: "2026-12-31", Currency: "USD",
			SendTo: []string{"rosa@bluebird.example"}, CreatedAt: clock, UpdatedAt: clock,
		}
	}
	if err := s.db.CreateInBatches(invoices, 100).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.accountant(t.Context(), e, zip.NewWriter(&broken{}), &meter{s: s, id: 1}); !errors.Is(err, errBroken) {
		t.Errorf("an export whose files cannot be written = %v", err)
	}
}
