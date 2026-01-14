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

package settings

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/testsupport"
)

// sam is the member of staff making the changes.
var sam = audit.Staff(7, "Sam Ortiz")

// at is the time on the service's clock.
var at = time.Date(2026, 12, 7, 15, 4, 5, 0, time.UTC)

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

// defaults are a server's settings with nothing set and no variables: the
// log level at info, and nothing yet said of the business.
func defaults() Values {
	return FromConfig(config.Config{App: config.AppConfig{LogLevel: slog.LevelInfo}})
}

// logging is the defaults with the environment's log level at level.
func logging(level string) Values {
	v := defaults()
	v.Server.LogLevel = level
	return v
}

// keys seal the secret settings in tests, with the development key.
func keys(t *testing.T) *secrets.Secrets {
	t.Helper()
	k, err := secrets.New(config.DevelopmentSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// newService is the service over gdb, loaded. With no defaults given, it has
// a server's with nothing set (defaults).
func newService(t *testing.T, gdb *gorm.DB, opts Options) *Service {
	t.Helper()
	if opts.Defaults == (Values{}) {
		opts.Defaults = defaults()
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return at }
	}
	s := New(gdb, keys(t), opts, testsupport.Logger())
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

// edit is sam's edit of section, from loose values.
func edit(section string, values map[string]any) Edit {
	raw := map[string]json.RawMessage{}
	for k, v := range values {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	return Edit{Section: section, Actor: sam, Values: raw}
}

func rows(t *testing.T, gdb *gorm.DB) map[string]models.Setting {
	t.Helper()
	var all []models.Setting
	if err := gdb.Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]models.Setting{}
	for _, r := range all {
		out[r.Name] = r
	}
	return out
}

func entries(t *testing.T, gdb *gorm.DB) []models.Activity {
	t.Helper()
	var all []models.Activity
	if err := gdb.Order("id").Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	return all
}

func wantCode(t *testing.T, err error, code apierr.Code) *apierr.Error {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
	return e
}

func TestSaveAndReadBack(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	clock := at
	s := newService(t, gdb, Options{Now: func() time.Time { return clock }})
	var heard []Values
	s.OnChange(SectionServer, func(v Values) { heard = append(heard, v) })

	saved, err := s.Save(ctx, edit(SectionServer, map[string]any{"log_level": " Debug "}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(saved.Changed, ",") != "log_level" || saved.Values.Server.LogLevel != "debug" {
		t.Fatalf("Save = %+v", saved)
	}
	if got := s.Current().Server.LogLevel; got != "debug" {
		t.Fatalf("current log level = %q", got)
	}
	if len(heard) != 1 || heard[0].Server.LogLevel != "debug" {
		t.Fatalf("OnChange heard %+v", heard)
	}

	// The change is a row, saying who made it and when, and an entry on the
	// Activity page saying what it was before.
	r := rows(t, gdb)["server.log_level"]
	if r.Value != "debug" || r.UpdatedBy != "Sam Ortiz" || !r.UpdatedAt.Equal(at) {
		t.Fatalf("row = %+v", r)
	}
	log := entries(t, gdb)
	if len(log) != 1 || log[0].Action != ActionChanged || log[0].ActorName != "Sam Ortiz" ||
		log[0].Details != `{"changes":[{"after":"debug","before":"info","setting":"log_level"}],"section":"server"}` {
		t.Fatalf("activity = %+v", log)
	}

	// Another instance reads the same.
	if other := newService(t, gdb, Options{}); other.Current() != s.Current() {
		t.Fatalf("another instance read %+v", other.Current())
	}

	// Saving the same again changes nothing, and records nothing.
	again, err := s.Save(ctx, edit(SectionServer, map[string]any{"log_level": "debug"}))
	if err != nil || len(again.Changed) != 0 || len(heard) != 1 || len(entries(t, gdb)) != 1 {
		t.Fatalf("an unchanged save = %+v, %v (heard %d)", again, err, len(heard))
	}

	// Changed again, the row is the new value, with the new time.
	clock = at.Add(time.Hour)
	if _, err := s.Save(ctx, edit(SectionServer, map[string]any{"log_level": "error"})); err != nil {
		t.Fatal(err)
	}
	if r := rows(t, gdb)["server.log_level"]; r.Value != "error" || !r.UpdatedAt.Equal(clock) {
		t.Fatalf("row = %+v", r)
	}
	if log := entries(t, gdb); len(log) != 2 || !strings.Contains(log[1].Details, `"after":"error","before":"debug"`) {
		t.Fatalf("activity = %+v", log)
	}

	// Back to the default, the row goes, and the change is recorded.
	if _, err := s.Save(ctx, edit(SectionServer, map[string]any{"log_level": "info"})); err != nil {
		t.Fatal(err)
	}
	if _, ok := rows(t, gdb)["server.log_level"]; ok {
		t.Fatal("a setting back at its default is still a row")
	}
	if len(heard) != 3 || heard[2].Server.LogLevel != "info" || len(entries(t, gdb)) != 3 {
		t.Fatalf("heard %d changes, %d entries", len(heard), len(entries(t, gdb)))
	}
}

// The entry on the Activity page is written with the change, so neither is
// ever there without the other.
func TestAChangeThatCannotBeRecordedIsNotMade(t *testing.T) {
	gdb := openDB(t)
	s := newService(t, gdb, Options{})
	if err := gdb.Migrator().DropTable(&models.Activity{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": "debug"})); err == nil {
		t.Fatal("saved without its entry on the Activity page")
	}
	if len(rows(t, gdb)) != 0 || s.Current().Server.LogLevel != "info" {
		t.Fatalf("the change was made: rows %v, current %+v", rows(t, gdb), s.Current())
	}
}

func TestASaveStartsFromTheTable(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	a := newService(t, gdb, Options{})
	b := newService(t, gdb, Options{})
	if _, err := a.Save(ctx, edit(SectionServer, map[string]any{"log_level": "debug"})); err != nil {
		t.Fatal(err)
	}

	// b has not read the table since a saved. Asked for info, which it last
	// read, it puts the setting back to info rather than doing nothing, and
	// records that it was debug.
	saved, err := b.Save(ctx, edit(SectionServer, map[string]any{"log_level": "info"}))
	if err != nil || strings.Join(saved.Changed, ",") != "log_level" {
		t.Fatalf("Save = %+v, %v", saved, err)
	}
	log := entries(t, gdb)
	if len(log) != 2 || !strings.Contains(log[1].Details, `"before":"debug"`) {
		t.Fatalf("activity = %+v", log)
	}
}

func TestPinnedSettings(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	opts := Options{
		Defaults: logging("warn"),
		Pins:     map[string]string{"server.log_level": "LOG_LEVEL"},
	}
	s := newService(t, gdb, opts)

	// Sent unchanged, as the whole form is, it is ignored, however it is
	// spelled.
	for _, same := range []string{"warn", " WARNING "} {
		saved, err := s.Save(ctx, edit(SectionServer, map[string]any{"log_level": same}))
		if err != nil || len(saved.Changed) != 0 {
			t.Fatalf("%q: Save = %+v, %v", same, saved, err)
		}
	}
	// Changed, it is refused, naming the variable.
	_, err := s.Save(ctx, edit(SectionServer, map[string]any{"log_level": "debug"}))
	e := wantCode(t, err, apierr.CodePinned)
	if !strings.Contains(e.Message, "LOG_LEVEL") || e.Details["variable"] != "LOG_LEVEL" || e.Details["setting"] != "log_level" {
		t.Fatalf("refused with %+v", e)
	}
	if len(rows(t, gdb)) != 0 || len(entries(t, gdb)) != 0 {
		t.Fatal("a pinned setting was written")
	}

	// A row saved before the variable was set is not read while it is.
	gdb.Create(&models.Setting{Name: "server.log_level", Value: "debug", UpdatedAt: at, UpdatedBy: "Sam Ortiz"})
	if got := newService(t, gdb, opts).Current().Server.LogLevel; got != "warn" {
		t.Fatalf("the row beat the variable: %q", got)
	}
}

func TestEditsThatAreRefused(t *testing.T) {
	gdb := openDB(t)
	s := newService(t, gdb, Options{})
	tests := []struct {
		name string
		e    Edit
		code apierr.Code
	}{
		{"no such section", edit("billing", nil), apierr.CodeNotFound},
		{"no such setting", edit(SectionServer, map[string]any{"log_levels": "debug"}), apierr.CodeValidation},
		{"a number for text", edit(SectionServer, map[string]any{"log_level": 3}), apierr.CodeValidation},
		{"null", edit(SectionServer, map[string]any{"log_level": nil}), apierr.CodeValidation},
		{"a level that is not one", edit(SectionServer, map[string]any{"log_level": "loud"}), apierr.CodeValidation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Save(t.Context(), tt.e)
			wantCode(t, err, tt.code)
		})
	}
	if len(rows(t, gdb)) != 0 || len(entries(t, gdb)) != 0 || s.Current().Server.LogLevel != "info" {
		t.Fatal("a refused edit was saved")
	}
}

func TestPreviewFollowsTheSameRules(t *testing.T) {
	gdb := openDB(t)
	s := newService(t, gdb, Options{})
	next, err := s.Preview(edit(SectionServer, map[string]any{"log_level": "ERROR"}))
	if err != nil || next.Server.LogLevel != "error" {
		t.Fatalf("Preview = %+v, %v", next, err)
	}
	if len(rows(t, gdb)) != 0 || len(entries(t, gdb)) != 0 || s.Current().Server.LogLevel != "info" {
		t.Fatal("a preview was saved")
	}
	_, err = s.Preview(edit(SectionServer, map[string]any{"log_level": "loud"}))
	wantCode(t, err, apierr.CodeValidation)

	pinned := newService(t, gdb, Options{Pins: map[string]string{"server.log_level": "LOG_LEVEL"}})
	_, err = pinned.Preview(edit(SectionServer, map[string]any{"log_level": "debug"}))
	wantCode(t, err, apierr.CodePinned)
}

// What the table holds is tidied and checked as a save is. A server never
// refuses to start over what was saved, since admin, where it is put right,
// would then be out of reach too.
func TestWhatTheTableHolds(t *testing.T) {
	tests := []struct {
		name  string
		saved map[string]string
		want  string
	}{
		{"tidied", map[string]string{"server.log_level": " DEBUG "}, "debug"},
		{"a level that does not pass", map[string]string{"server.log_level": "loud"}, "info"},
		{"settings this version does not have", map[string]string{
			"server.log_level": "warn", "server.notice": "Back soon", "portal.theme": "dark",
		}, "warn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			for name, value := range tt.saved {
				if err := gdb.Create(&models.Setting{Name: name, Value: value, UpdatedAt: at, UpdatedBy: "x"}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if got := newService(t, gdb, Options{}).Current().Server.LogLevel; got != tt.want {
				t.Fatalf("log level = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAnotherInstancesChangeArrives(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	a := newService(t, gdb, Options{})
	b := newService(t, gdb, Options{})
	heard := 0
	b.OnChange(SectionServer, func(v Values) {
		heard++
		if v.Server.LogLevel != "debug" {
			t.Errorf("heard %+v", v.Server)
		}
	})
	if _, err := a.Save(ctx, edit(SectionServer, map[string]any{"log_level": "debug"})); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := b.reload(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if heard != 1 || b.Current().Server.LogLevel != "debug" {
		t.Fatalf("heard %d times; current %+v", heard, b.Current())
	}
}

func TestRunReadsTheTableUntilStopped(t *testing.T) {
	gdb := openDB(t)
	a := newService(t, gdb, Options{})
	b := newService(t, gdb, Options{Poll: 10 * time.Millisecond})
	heard := make(chan string, 1)
	b.OnChange(SectionServer, func(v Values) { heard <- v.Server.LogLevel })

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		b.Run(ctx)
		close(done)
	}()

	if _, err := a.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": "error"})); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-heard:
		if got != "error" {
			t.Fatalf("heard %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the change made through another instance never arrived")
	}

	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run went on after it was stopped")
	}
}

func TestLoadRefusesABadEnvironment(t *testing.T) {
	s := New(openDB(t), keys(t), Options{Defaults: logging("loud")}, testsupport.Logger())
	if err := s.Load(t.Context()); err == nil || !strings.Contains(err.Error(), "server") {
		t.Fatalf("Load = %v", err)
	}
}

func TestSaveWithoutTheDatabase(t *testing.T) {
	gdb := openDB(t)
	s := newService(t, gdb, Options{})
	pool, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	_ = pool.Close()
	if _, err := s.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": "debug"})); err == nil {
		t.Fatal("saved without a database")
	}
	if got := s.Current().Server.LogLevel; got != "info" {
		t.Fatalf("log level = %q", got)
	}
}
