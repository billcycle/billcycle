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
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// An export of everything is made in the background: kept as being made
// as it is asked for, under the name it downloads as, then made, its file
// kept for a day, and the trail's entry written.
func TestAnExportIsMadeInTheBackground(t *testing.T) {
	w := newWorld(t, 0)
	e, err := w.svc.Everything(ctx, alex, utils.English)
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != models.ExportMaking || e.Kind != models.ExportEverything || e.StartedBy != "Alex Rivera" ||
		e.StartedByID != 3 || e.FileName != "billcycle-export-2026-12-08.zip" {
		t.Fatalf("asked for: %+v", e)
	}
	w.running(t)
	got := w.waitFor(t, e.ID)
	if got.Status != models.ExportMade || got.Problem != "" {
		t.Fatalf("made: %+v", got)
	}
	if got.MadeAt == nil || !got.MadeAt.Equal(now) || got.ExpiresAt == nil ||
		!got.ExpiresAt.Equal(now.Add(exports.KeptFor)) || got.HeartbeatAt != nil {
		t.Errorf("made at %v, expires at %v, heartbeat %v", got.MadeAt, got.ExpiresAt, got.HeartbeatAt)
	}
	data := w.download(t, e.ID)
	if int64(len(data)) != got.ByteCount || len(got.FileSHA256) != 64 {
		t.Errorf("the file is %d bytes, the row says %d, hashed %q", len(data), got.ByteCount, got.FileSHA256)
	}
	members(t, data)

	var entry models.Activity
	if err := w.db.Where("action = ?", exports.ActionExported).Take(&entry).Error; err != nil {
		t.Fatal(err)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(entry.Details), &details); err != nil {
		t.Fatal(err)
	}
	if entry.ActorName != "Alex Rivera" || details["kind"] != models.ExportEverything ||
		details["file"] != "billcycle-export-2026-12-08.zip" || details["bytes"] != float64(got.ByteCount) {
		t.Errorf("the trail says %s: %v", entry.ActorName, details)
	}
}

// One export of each kind is made at a time: another asked for while one
// is being made is refused, naming who is making it; once it is made,
// another may be.
func TestOneExportOfAKindAtATime(t *testing.T) {
	w := newWorld(t, 0)
	first, err := w.svc.Everything(ctx, alex, utils.English)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.svc.Everything(ctx, alex, utils.English)
	e := wantCode(t, err, apierr.CodeConflict)
	if e.Message != "Alex Rivera is making an export of everything already. Download it once it is made." {
		t.Errorf("refused: %q", e.Message)
	}
	w.running(t)
	w.waitFor(t, first.ID)
	second, err := w.svc.Everything(ctx, alex, utils.English)
	if err != nil {
		t.Fatalf("another once the first is made: %v", err)
	}
	if second.ID == first.ID {
		t.Fatal("the same export twice")
	}
}

// Of two exports asked for in the same instant, each kept before the other
// looks, the one kept first, with the lower ID, goes ahead: the other,
// finding it kept beside its own, gives its own up and says why, and one
// that cannot be given up is left to be found stopped, which is logged.
func TestOfTwoAtOnceTheFirstGoesAhead(t *testing.T) {
	for _, tt := range []struct {
		name  string
		ahead bool
		stuck bool
	}{
		{"the other kept first", false, false},
		{"the other kept first, this one not given up", false, true},
		{"this one kept first", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, 0)
			if tt.stuck {
				testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Delete, Table: "exports"})
			}
			// The other is kept just before or just after this one, between
			// this one's two looks.
			keepOther := func(tx *gorm.DB) {
				e, ok := tx.Statement.Dest.(*models.Export)
				if !ok || e.StartedBy == "Sam Ortiz" {
					return
				}
				other := models.Export{
					Kind: e.Kind, Status: models.ExportMaking, StartedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now,
				}
				if err := tx.Session(&gorm.Session{NewDB: true}).Create(&other).Error; err != nil {
					t.Error(err)
				}
			}
			create := w.db.Callback().Create()
			var err error
			if tt.ahead {
				err = create.After("gorm:create").Register("test:beside", keepOther)
			} else {
				err = create.Before("gorm:create").Register("test:beside", keepOther)
			}
			if err != nil {
				t.Fatal(err)
			}
			mine, err := w.svc.Everything(ctx, alex, utils.English)
			var left []models.Export
			if err := w.db.Order("id").Find(&left).Error; err != nil {
				t.Fatal(err)
			}
			if tt.ahead {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if len(left) != 2 || left[0].ID != mine.ID || left[1].StartedBy != "Sam Ortiz" {
					t.Errorf("kept: %+v", left)
				}
				return
			}
			e := wantCode(t, err, apierr.CodeConflict)
			if !strings.HasPrefix(e.Message, "Sam Ortiz is making an export of everything already.") {
				t.Errorf("refused: %q", e.Message)
			}
			kept := 1
			if tt.stuck {
				kept = 2
			}
			if len(left) != kept || left[0].StartedBy != "Sam Ortiz" {
				t.Errorf("kept: %+v", left)
			}
		})
	}
}

// The list is every export being made and the latest Listed of the rest,
// the latest first, so that one being made stays listed however many are
// made after it; an export made whose day is over shows as expired before
// the sweep comes to delete its file; one there is not is not found.
func TestTheList(t *testing.T) {
	w := newWorld(t, 0)
	keep := func(e models.Export) models.Export {
		t.Helper()
		if err := w.db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
		return e
	}
	earlier := now.Add(-48 * time.Hour)
	keep(models.Export{Kind: models.ExportEverything, Status: models.ExportMade, StartedBy: "Sam Ortiz",
		MadeAt: &earlier, ExpiresAt: ptr(earlier.Add(exports.KeptFor)), CreatedAt: earlier, UpdatedAt: earlier})
	keep(models.Export{Kind: models.ExportAccountant, Status: models.ExportFailed, StartedBy: "Alex Rivera",
		Problem: "Stopped.", CreatedAt: now.Add(-time.Hour), UpdatedAt: now})
	list, err := w.svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Status != models.ExportFailed || list[1].Status != models.ExportExpired {
		t.Fatalf("listed: %+v", list)
	}
	if _, err := w.svc.One(ctx, list[0].ID+list[1].ID+100); err == nil {
		t.Fatal("found an export there is not")
	} else {
		wantCode(t, err, apierr.CodeNotFound)
	}

	minute := now.Add(-time.Minute)
	making := keep(models.Export{Kind: models.ExportEverything, Status: models.ExportMaking, StartedBy: "Sam Ortiz",
		HeartbeatAt: &now, CreatedAt: minute, UpdatedAt: minute})
	for i := range exports.Listed {
		at := now.Add(time.Duration(i-exports.Listed) * time.Second)
		keep(models.Export{Kind: models.ExportAccountant, Status: models.ExportFailed, StartedBy: "Alex Rivera",
			Problem: "Stopped.", CreatedAt: at, UpdatedAt: at})
	}
	if list, err = w.svc.List(ctx); err != nil {
		t.Fatal(err)
	}
	if len(list) != exports.Listed+1 || list[exports.Listed].ID != making.ID {
		t.Fatalf("listed %d, the last %+v", len(list), list[len(list)-1])
	}
	for i := 1; i < len(list); i++ {
		if list[i].CreatedAt.After(list[i-1].CreatedAt) {
			t.Errorf("listed %d after %d, though asked for later", list[i].ID, list[i-1].ID)
		}
	}
}

func ptr[T any](v T) *T { return &v }
