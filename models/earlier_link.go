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

package models

import "time"

// EarlierLink is a path the system a business moved from emailed one of its
// invoices or quotes at, brought by an import (earlier_links in the import
// file), and the document link it leads to: a browser that asks for the
// path is sent on to the link (services/earlier), which the import made for
// the customer's contact.
//
// The path opens the document to whoever has it, as a password would, so
// the row keeps its hash alone: the SHA-256, in hexadecimal, of the path as
// a browser sends it (earlierpath.Reduce). The row outlives the link's last
// day, so that the page the link then opens can say it has expired and
// offer a fresh one; an undo of its import takes it away with the link.
type EarlierLink struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// ImportID is the import that brought it.
	ImportID uint64 `gorm:"column:import_id;not null;index:idx_earlier_links_import"`
	PathHash string `gorm:"column:path_hash;size:64;not null;uniqueIndex:idx_earlier_links_path"`
	// LinkID is the document link (DocumentLink) it leads to.
	LinkID    uint64    `gorm:"column:link_id;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

// TableName is the earlier_links table.
func (EarlierLink) TableName() string { return "earlier_links" }
