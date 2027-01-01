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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// Sweep marks expired each export kept its day, which stays listed so, and
// deletes its file once a download begun within the day has had its time
// to end (DownloadTime), and whatever is left of the file of one that
// failed; and marks failed a making the server that ran it stopped with
// (staleFailed), so that it is not left listed as being made until someone
// looks. It runs with the staff clean-up, each hour, in the worker that
// records its runs, and its writes queue behind any other on SQLite
// (db.WithTx), as a request's would not.
func (s *Service) Sweep(ctx context.Context) error {
	if err := s.staleFailed(ctx, true); err != nil {
		return err
	}
	now := s.now()
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Export{}).
		Where("status = ? AND expires_at <= ?", models.ExportMade, now).Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("find the exports kept their day: %w", err)
	}
	if len(ids) > 0 {
		var expired int64
		if err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
			res := tx.WithContext(ctx).Model(&models.Export{}).Where("id IN ? AND status = ?", ids,
				models.ExportMade).Updates(map[string]any{"status": models.ExportExpired, "updated_at": now})
			expired = res.RowsAffected
			return res.Error
		}); err != nil {
			return fmt.Errorf("mark the exports expired: %w", err)
		}
		s.log.Info("exports expired", "count", expired)
	}
	var left []uint64
	if err := s.db.WithContext(ctx).Model(&models.FilePart{}).Distinct("owner_id").
		Where("owner_kind = ? AND owner_id IN (?)", models.FilePartExport,
			s.db.Model(&models.Export{}).Select("id").
				Where("status = ? OR (status = ? AND expires_at <= ?)", models.ExportFailed, models.ExportExpired,
					now.Add(-DownloadTime))).
		Pluck("owner_id", &left).Error; err != nil {
		return fmt.Errorf("find the files no export keeps: %w", err)
	}
	for _, id := range left {
		if err := s.deleteParts(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
