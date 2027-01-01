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

package imports

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// batchSize is how many rows a statement writes at once: the parts of
// records, as a customer's notes, and the rows that note what an import
// wrote. It keeps each statement well within what every engine takes.
const batchSize = 200

// chunk is how many IDs a statement names at once when it reads rows back.
const chunk = 500

// table is a table an import writes, with a model its rows are read as.
type table struct {
	name  string
	model any
}

// shared are the tables an import writes that BillCycle writes as it works
// too, for records of its own, as it makes a link for every invoice it
// sends: a row added there since the import says nothing by itself, and
// the namers judge those that name what the import brought.
var shared = map[string]bool{"document_links": true}

// carried are the tables an import writes, in the order it writes them,
// which undo deletes from in the other order. The links the earlier links
// lead to are made once every document is written, and the earlier links
// after them, as each names its link. What records hold in custom fields
// is written with each kind of record that holds it, and comes last, as
// nothing names it: it is the first to go.
var carried = []table{
	{"custom_fields", models.CustomField{}},
	{"products", models.Product{}},
	{"customers", models.Customer{}},
	{"people", models.Person{}},
	{"customer_people", models.Membership{}},
	{"customer_notes", models.CustomerNote{}},
	{"quotes", models.Quote{}},
	{"quote_lines", models.QuoteLine{}},
	{"quote_taxes", models.QuoteTax{}},
	{"quote_decisions", models.QuoteDecision{}},
	{"subscriptions", models.Subscription{}},
	{"subscription_lines", models.SubscriptionLine{}},
	{"subscription_changes", models.SubscriptionChange{}},
	{"projects", models.Project{}},
	{"project_tasks", models.ProjectTask{}},
	{"project_milestones", models.ProjectMilestone{}},
	{"invoices", models.Invoice{}},
	{"invoice_lines", models.InvoiceLine{}},
	{"invoice_taxes", models.InvoiceTax{}},
	{"late_fees", models.LateFee{}},
	{"time_entries", models.TimeEntry{}},
	{"payments", models.Payment{}},
	{"payment_allocations", models.PaymentAllocation{}},
	{"credit_notes", models.CreditNote{}},
	{"credit_note_taxes", models.CreditNoteTax{}},
	{"credit_note_allocations", models.CreditNoteAllocation{}},
	{"refunds", models.Refund{}},
	{"refund_allocations", models.RefundAllocation{}},
	{"document_links", importedLink{}},
	{"earlier_links", models.EarlierLink{}},
	{"custom_values", models.CustomValue{}},
}

// importedLink is a document link an import made for its earlier links, as
// undo reads it: what it opens, for whom and until when, and whether
// anybody has opened it. When it was revoked is left out: Revoke every link
// (Settings › Customer portal) revokes it with the rest, which is nothing a
// customer did, and leaves the import as undoable as it was; a customer
// opening it is, which its views say (openedEarlier).
type importedLink struct {
	ID            uint64     `gorm:"column:id;primaryKey"`
	Kind          string     `gorm:"column:kind"`
	DocumentID    uint64     `gorm:"column:document_id"`
	Email         string     `gorm:"column:email"`
	Name          string     `gorm:"column:name"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	ExpiresAt     time.Time  `gorm:"column:expires_at"`
	FirstViewedAt *time.Time `gorm:"column:first_viewed_at"`
	LastViewedAt  *time.Time `gorm:"column:last_viewed_at"`
	Views         int64      `gorm:"column:views"`
}

// TableName is the document_links table.
func (importedLink) TableName() string { return "document_links" }

// isCarried reports whether an import writes the table called name.
func isCarried(name string) bool {
	return slices.ContainsFunc(carried, func(t table) bool { return t.name == name })
}

// readBefore notes the highest ID each table the import writes holds before
// it writes anything: a row above it that the import did not write was
// added since, which undo goes by.
func (w *work) readBefore(ctx context.Context, tx *gorm.DB) error {
	w.before = make(map[string]uint64, len(carried))
	for _, t := range carried {
		var top uint64
		if err := tx.WithContext(ctx).Table(t.name).Select("COALESCE(MAX(id), 0)").Scan(&top).Error; err != nil {
			return fmt.Errorf("read the highest of %s: %w", t.name, err)
		}
		w.before[t.name] = top
	}
	return nil
}

// writeChildren writes rows, the parts of records written already, through
// tx in batches, as what names them in an error.
func writeChildren[T any](ctx context.Context, tx *gorm.DB, what string, rows []T) error {
	if len(rows) == 0 {
		return nil
	}
	if err := tx.WithContext(ctx).CreateInBatches(rows, batchSize).Error; err != nil {
		return fmt.Errorf("write %s: %w", what, err)
	}
	return nil
}

// readBack notes the rows of table the import wrote as parts of the
// records with ids, which column names: read back rather than taken from
// the batches that wrote them, whose IDs not every engine says for certain.
// Every row naming a record the import wrote is the import's, as nothing
// else sees the record until the import commits.
func (w *work) readBack(ctx context.Context, tx *gorm.DB, table, column string, ids []uint64) error {
	for part := range slices.Chunk(ids, chunk) {
		var rows []uint64
		if err := tx.WithContext(ctx).Table(table).Where(column+" IN ?", part).Order("id").Pluck("id", &rows).
			Error; err != nil {
			return fmt.Errorf("read back %s: %w", table, err)
		}
		for _, id := range rows {
			w.noteRow(table, id, "")
		}
	}
	return nil
}

// idsOf are the IDs the records of kind were written with, in the order
// they were written.
func (w *work) idsOf(table string) []uint64 {
	ids := make([]uint64, len(w.wrote[table]))
	for i, r := range w.wrote[table] {
		ids[i] = r.id
	}
	return ids
}

// keepRows writes down every row the import wrote, as it was written, with
// a sum of what it holds read back from the database, which undo compares
// to tell a row changed since: by the columns as the database keeps them,
// defaults and all, rather than as the import's own values had them. Every
// row a CSV file changed is written down too, as it is after it, with what
// it held before, which undo puts back.
func (w *work) keepRows(ctx context.Context, tx *gorm.DB) error {
	var rows []models.ImportRow
	changed := map[string][]*change{}
	if w.beside != nil {
		for _, ch := range w.beside.changes {
			changed[ch.table] = append(changed[ch.table], ch)
		}
	}
	for _, t := range carried {
		ids := w.idsOf(t.name)
		for _, ch := range changed[t.name] {
			if !ch.gone {
				ids = append(ids, ch.id)
			}
		}
		sums, err := sumsOf(ctx, tx, t, ids)
		if err != nil {
			return err
		}
		for _, r := range w.wrote[t.name] {
			rows = append(rows, models.ImportRow{
				ImportID: w.importID, Table: t.name, RowID: r.id, FileID: r.fileID, RowSum: sums[r.id],
			})
		}
		// A row a CSV file changed is kept with what it held before; one
		// it deleted has no sum, as it is no longer there to have one.
		for _, ch := range changed[t.name] {
			rows = append(rows, models.ImportRow{
				ImportID: w.importID, Table: t.name, RowID: ch.id, RowSum: sums[ch.id], EarlierValues: &ch.earlier,
			})
		}
	}
	return writeChildren(ctx, tx, "what the import wrote", rows)
}

// sumsOf are the sums of the rows of t with ids, by ID, read through q.
func sumsOf(ctx context.Context, q *gorm.DB, t table, ids []uint64) (map[uint64]string, error) {
	sums := make(map[uint64]string, len(ids))
	for part := range slices.Chunk(ids, chunk) {
		rows := reflect.New(reflect.SliceOf(reflect.TypeOf(t.model)))
		if err := q.WithContext(ctx).Where("id IN ?", part).Find(rows.Interface()).Error; err != nil {
			return nil, fmt.Errorf("read %s: %w", t.name, err)
		}
		for i := range rows.Elem().Len() {
			row := rows.Elem().Index(i)
			sums[row.FieldByName("ID").Uint()] = sumOf(row.Interface())
		}
	}
	return sums, nil
}

// sumOf is the SHA-256 of row as JSON, every column it was read with: the
// models write every column, and nothing that is not one.
func sumOf(row any) string {
	data, _ := json.Marshal(row)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
