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
	"errors"
	"log/slog"
	"strings"
	"sync"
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
	return newServiceWith(t, gdb, keys(t), opts, testsupport.Logger())
}

// newServiceWith is newService with the sealer and the logger given.
func newServiceWith(t *testing.T, gdb *gorm.DB, sealer Sealer, opts Options, log *slog.Logger) *Service {
	t.Helper()
	if opts.Defaults == (Values{}) {
		opts.Defaults = defaults()
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return at }
	}
	s := New(gdb, sealer, opts, log)
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

// logBook keeps what a service logs, for a test of what it says when
// something goes wrong. Run writes to it from a goroutine of its own.
type logBook struct {
	mu   sync.Mutex
	text strings.Builder
}

func (b *logBook) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

func (b *logBook) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// logged is a logger that writes to a logBook.
func logged() (*slog.Logger, *logBook) {
	book := &logBook{}
	return slog.New(slog.NewTextHandler(book, nil)), book
}

// waitToSay waits for what the service says to include text.
func waitToSay(t *testing.T, book *logBook, text string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(book.String(), text) {
		if time.Now().After(deadline) {
			t.Fatalf("never said %q; said:\n%s", text, book)
		}
		time.Sleep(5 * time.Millisecond)
	}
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

// A change the table refuses is not made, whether the setting was being
// written or put back to its default, and nothing is recorded of it.
func TestAChangeTheTableRefusesIsNotMade(t *testing.T) {
	tests := []struct {
		name   string
		before string // the level saved first; "" for none
		fault  testsupport.Fault
		level  string
		says   string
	}{
		{"a setting written", "", testsupport.Fault{Op: testsupport.Create, Table: "settings"}, "debug", "save server.log_level"},
		{"a setting put back to its default", "debug", testsupport.Fault{Op: testsupport.Delete, Table: "settings"}, "info", "reset server.log_level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			s := newService(t, gdb, Options{})
			if tt.before != "" {
				if _, err := s.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": tt.before})); err != nil {
					t.Fatal(err)
				}
			}
			before, logBefore := rows(t, gdb), len(entries(t, gdb))

			testsupport.Fail(t, gdb, tt.fault)
			_, err := s.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": tt.level}))
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "save the server settings") ||
				!strings.Contains(err.Error(), tt.says) {
				t.Fatalf("Save = %v, want the failure, saying %q", err, tt.says)
			}
			if after := rows(t, gdb); len(after) != len(before) || after[levelSetting].Value != before[levelSetting].Value {
				t.Fatalf("the table holds %+v, want %+v as it was", after, before)
			}
			if got := len(entries(t, gdb)); got != logBefore {
				t.Fatalf("%d entries on the Activity page, want %d as there were", got, logBefore)
			}
			if want := map[bool]string{true: tt.before, false: "info"}[tt.before != ""]; s.Current().Server.LogLevel != want {
				t.Fatalf("the level is %q, want %q as it was", s.Current().Server.LogLevel, want)
			}
		})
	}
}

// A change saved but not read back is a change made: Save says so, the log
// says why the server does not go by it yet, and the next read of the table
// applies it, here as on every other instance.
func TestASaveThatCannotBeReadBack(t *testing.T) {
	gdb := openDB(t)
	log, book := logged()
	s := newServiceWith(t, gdb, keys(t), Options{}, log)
	var heard []string
	s.OnChange(SectionServer, func(v Values) { heard = append(heard, v.Server.LogLevel) })

	t.Run("saving", func(t *testing.T) {
		// The read Save starts with goes through; the one after it does not.
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "settings", After: 1})
		saved, err := s.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": "debug"}))
		if err != nil || strings.Join(saved.Changed, ",") != "log_level" {
			t.Fatalf("Save = %+v, %v; want the change made", saved, err)
		}
		if !strings.Contains(book.String(), "settings saved, but could not be read back") {
			t.Fatalf("the log does not say why the change waits:\n%s", book)
		}
		if got := s.Current().Server.LogLevel; got != "info" {
			t.Fatalf("the server goes by %q before it has read the change", got)
		}
	})

	if rows(t, gdb)[levelSetting].Value != "debug" {
		t.Fatal("the change was not saved")
	}
	if err := s.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := s.Current().Server.LogLevel; got != "debug" || strings.Join(heard, ",") != "debug" {
		t.Fatalf("after the next read the level is %q, and %q was heard", got, heard)
	}
}

// A table that cannot be read while the server runs is said in the log, and
// the server goes on by the settings it read last.
func TestRunSaysWhenItCannotReadTheTable(t *testing.T) {
	gdb := openDB(t)
	log, book := logged()
	s := newServiceWith(t, gdb, keys(t), Options{Poll: 5 * time.Millisecond}, log)
	if _, err := s.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": "warn"})); err != nil {
		t.Fatal(err)
	}
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "settings"})

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()
	waitToSay(t, book, "could not read the settings again")
	stop()
	<-done
	if got := s.Current().Server.LogLevel; got != "warn" {
		t.Fatalf("the level is %q, want warn as it was last read", got)
	}
}

// A saved setting that cannot be read as what it is, edited by hand say, is
// left out until it is saved again: the server goes by its default, admin
// shows nobody as having changed it, and the settings beside it still apply.
func TestASavedSettingThatCannotBeReadIsLeftOut(t *testing.T) {
	gdb := openDB(t)
	for name, value := range map[string]string{
		"mail.smtp_port": "587 or so", "mail.smtp_timeout": "fifteen", "mail.smtp_host": "mail.harborpine.example",
	} {
		if err := gdb.Create(&models.Setting{Name: name, Value: value, UpdatedAt: at, UpdatedBy: "Sam Ortiz"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	log, book := logged()
	s := newServiceWith(t, gdb, keys(t), Options{}, log)
	m := s.Current().Mail
	if m.SMTPPort != 587 || m.SMTPTimeout != 15*time.Second || m.SMTPHost != "mail.harborpine.example" {
		t.Fatalf("mail = %+v, want the defaults for what cannot be read and the server as saved", m)
	}
	if viewOf(t, s, SectionMail, "smtp_port").Changed != nil || viewOf(t, s, SectionMail, "smtp_host").Changed == nil {
		t.Fatal("admin shows who changed the wrong settings")
	}
	if n := strings.Count(book.String(), "a saved setting cannot be read"); n != 2 {
		t.Fatalf("said %d settings cannot be read, want 2:\n%s", n, book)
	}
}

// Only the sections there are pass the checks: a section misspelt in code is
// an error, never a pass.
func TestCheckKnowsOnlyTheSections(t *testing.T) {
	err := check("billing", defaults())
	if err == nil || !strings.Contains(err.Error(), `no section "billing"`) {
		t.Fatalf("check of a section there is not = %v", err)
	}
	if _, ok := apierr.As(err); ok {
		t.Fatal("a section there is not was told as the client's mistake")
	}
}
