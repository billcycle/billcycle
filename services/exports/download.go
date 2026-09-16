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
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// ActionDownloaded is the trail's word for an export's file downloaded:
// what the export is of, and its file.
const ActionDownloaded = "data.export_downloaded"

// DownloadTime is the longest a download of an export's file is given. The
// server gives an answer a minute (SERVER_WRITE_TIMEOUT), which a large
// export on a slow line outlasts; and the sweep deletes a file this long
// after its day is over, so that a download begun within the day ends
// whole.
const DownloadTime = time.Hour

// Download is the file of the export with id, for by to download, once
// its first part is read and then the trail says they did and the export
// counts it, so that a file that cannot be read is neither; or a refusal
// while it is being made, once it failed, and once its day is over.
func (s *Service) Download(ctx context.Context, by audit.Actor, id uint64) (*File, error) {
	e, err := s.One(ctx, id)
	if err != nil {
		return nil, err
	}
	f, err := s.file(ctx, e)
	if err != nil {
		return nil, err
	}
	now := s.now()
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		details := map[string]any{"kind": e.Kind, "file": e.FileName}
		if e.Kind == models.ExportAccountant {
			details["from"], details["until"] = e.FromOn, e.UntilOn
		}
		if err := audit.Record(ctx, tx, now, audit.Event{Actor: by, Action: ActionDownloaded, Details: details}); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Model(&models.Export{}).Where("id = ?", e.ID).
			Updates(map[string]any{"downloads": gorm.Expr("downloads + ?", 1), "updated_at": now}).Error; err != nil {
			return fmt.Errorf("count the export's download: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return f, nil
}
