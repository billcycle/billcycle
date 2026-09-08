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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// parts writes an export's file into the database as it is made, in parts
// of size (models.FilePart): what is written is kept in memory until it
// fills a part, which is then written in a transaction of its own, so that
// the file is never held whole, in memory or in one write. Each write is
// short on every engine: on SQLite it holds the write lock as long as one
// part takes, and a Galera cluster certifies no more than a part at once.
// It counts the bytes and hashes them as they go.
type parts struct {
	ctx  context.Context
	db   *gorm.DB
	id   uint64
	size int
	buf  []byte
	next int
	n    int64
	sum  hash.Hash
}

// newParts writes the file of the export with id, through gdb, in parts of
// size.
func newParts(ctx context.Context, gdb *gorm.DB, id uint64, size int) *parts {
	return &parts{ctx: ctx, db: gdb, id: id, size: size, buf: make([]byte, 0, size), sum: sha256.New()}
}

// Write keeps b, writing each part as it fills.
func (p *parts) Write(b []byte) (int, error) {
	written := 0
	for len(b) > 0 {
		take := min(p.size-len(p.buf), len(b))
		p.buf = append(p.buf, b[:take]...)
		b, written = b[take:], written+take
		if len(p.buf) == p.size {
			if err := p.flush(); err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

// Close writes what is left as the last part.
func (p *parts) Close() error { return p.flush() }

// flush writes what is kept as the next part, if anything is.
func (p *parts) flush() error {
	if len(p.buf) == 0 {
		return nil
	}
	row := models.FilePart{OwnerKind: models.FilePartExport, OwnerID: p.id, PartNo: p.next, Data: p.buf}
	if err := db.WithTx(p.ctx, p.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return tx.WithContext(p.ctx).Create(&row).Error
	}); err != nil {
		return fmt.Errorf("keep part %d of the export: %w", p.next, err)
	}
	p.sum.Write(p.buf)
	p.n += int64(len(p.buf))
	p.next++
	p.buf = p.buf[:0]
	return nil
}

// written is how many bytes were written, and their SHA-256 in hex.
func (p *parts) written() (int64, string) { return p.n, hex.EncodeToString(p.sum.Sum(nil)) }

// errPartGone is a part found missing as a file is read: deleted meanwhile,
// as the sweep deletes an expired export's.
var errPartGone = errors.New("a part of the file is gone")

// partsReader reads an export's file of size bytes back from its parts, one
// part at a time, each in a read of its own, so that it is never held whole
// either.
type partsReader struct {
	ctx  context.Context
	db   *gorm.DB
	id   uint64
	size int64
	next int
	read int64
	cur  []byte
}

// Read reads the next of the file, reading its next part when the one read
// is used up (fill).
func (r *partsReader) Read(b []byte) (int, error) {
	if err := r.fill(); err != nil {
		return 0, err
	}
	if len(r.cur) == 0 {
		return 0, io.EOF
	}
	n := copy(b, r.cur)
	r.cur, r.read = r.cur[n:], r.read+int64(n)
	return n, nil
}

// fill reads the file's next part, when the one read is used up and the
// file goes on. A part found missing before the file's size is read is
// errPartGone.
func (r *partsReader) fill() error {
	if len(r.cur) > 0 || r.read >= r.size {
		return nil
	}
	var part models.FilePart
	err := r.db.WithContext(r.ctx).Where("owner_kind = ? AND owner_id = ? AND part_no = ?",
		models.FilePartExport, r.id, r.next).Take(&part).Error
	switch {
	case db.IsNotFound(err):
		return errPartGone
	case err != nil:
		return fmt.Errorf("read part %d of the export: %w", r.next, err)
	case len(part.Data) == 0:
		return errPartGone
	}
	r.cur, r.next = part.Data, r.next+1
	return nil
}

// deleteParts deletes the file of the export with id, a part at a time,
// each in a transaction of its own, as it was written: one statement
// deleting them all would write the whole file into a cluster's write set
// as it replicates the rows it removes.
func (s *Service) deleteParts(ctx context.Context, id uint64) error {
	var nos []int
	if err := s.db.WithContext(ctx).Model(&models.FilePart{}).
		Where("owner_kind = ? AND owner_id = ?", models.FilePartExport, id).Order("part_no").
		Pluck("part_no", &nos).Error; err != nil {
		return fmt.Errorf("find the parts of export %d: %w", id, err)
	}
	for _, no := range nos {
		if err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
			return tx.WithContext(ctx).Where("owner_kind = ? AND owner_id = ? AND part_no = ?",
				models.FilePartExport, id, no).Delete(&models.FilePart{}).Error
		}); err != nil {
			return fmt.Errorf("delete part %d of export %d: %w", no, id, err)
		}
	}
	return nil
}
