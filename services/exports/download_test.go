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

package exports_test

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/utils"
)

// A made export's file is downloaded whole, as often as it is asked for,
// each download in the trail, with the period of one for the accountant,
// and counted.
func TestDownload(t *testing.T) {
	w := newWorld(t, 0)
	w.running(t)
	everything, err := w.svc.Everything(ctx, alex, utils.English)
	if err != nil {
		t.Fatal(err)
	}
	period, err := w.svc.Accountant(ctx, alex, utils.English, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []*models.Export{everything, period, everything} {
		made := w.waitFor(t, e.ID)
		f, err := w.svc.Download(ctx, alex, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f.Body)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name != made.FileName || f.Size != made.ByteCount || int64(len(data)) != made.ByteCount {
			t.Errorf("%s is %d bytes of %d, read %d", f.Name, f.Size, made.ByteCount, len(data))
		}
	}
	if got := w.waitFor(t, everything.ID); got.Downloads != 2 {
		t.Errorf("downloaded %d times", got.Downloads)
	}

	var entries []models.Activity
	if err := w.db.Where("action = ?", exports.ActionDownloaded).Order("id").Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	var said []map[string]any
	for _, entry := range entries {
		var details map[string]any
		if err := json.Unmarshal([]byte(entry.Details), &details); err != nil {
			t.Fatal(err)
		}
		if entry.ActorName != "Alex Rivera" {
			t.Errorf("downloaded by %s", entry.ActorName)
		}
		said = append(said, details)
	}
	if len(said) != 3 || said[0]["kind"] != models.ExportEverything ||
		said[0]["file"] != "billcycle-export-2026-12-08.zip" || said[1]["kind"] != models.ExportAccountant ||
		said[1]["from"] != "2026-11-01" || said[1]["until"] != "2026-11-30" {
		t.Errorf("the trail says %v", said)
	}
}

// A file is refused while its export is being made, once it failed, once
// its day is over, and for an export there is not.
func TestDownloadRefused(t *testing.T) {
	w := newWorld(t, 0)
	past := now.Add(-time.Minute)
	for _, tt := range []struct {
		name string
		e    models.Export
		want string
	}{
		{"making", models.Export{Status: models.ExportMaking, HeartbeatAt: &now},
			"This export is still being made. Download it once it is made."},
		{"failed", models.Export{Status: models.ExportFailed}, "This export could not be made. Start another."},
		{"expired", models.Export{Status: models.ExportMade, ExpiresAt: &past},
			"This export has expired, and its file is deleted. Start another."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := tt.e
			e.Kind, e.StartedBy, e.CreatedAt, e.UpdatedAt = models.ExportEverything, "Sam Ortiz", now, now
			if err := w.db.Create(&e).Error; err != nil {
				t.Fatal(err)
			}
			_, err := w.svc.Download(ctx, alex, e.ID)
			if got := wantCode(t, err, apierr.CodeConflict); got.Message != tt.want {
				t.Errorf("refused: %q", got.Message)
			}
		})
	}
	var last uint64
	if err := w.db.Model(&models.Export{}).Select("MAX(id)").Scan(&last).Error; err != nil {
		t.Fatal(err)
	}
	_, err := w.svc.Download(ctx, alex, last+1)
	wantCode(t, err, apierr.CodeNotFound)
	var n int64
	if err := w.db.Model(&models.Activity{}).Where("action = ?", exports.ActionDownloaded).Count(&n).Error; err != nil ||
		n != 0 {
		t.Errorf("%d downloads in the trail (%v)", n, err)
	}
}
