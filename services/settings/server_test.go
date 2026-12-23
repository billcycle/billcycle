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
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

func TestHowLongDebugLasts(t *testing.T) {
	tests := []struct {
		saved string
		want  string        // "" when refused
		lasts time.Duration // 0 when it lasts until it is changed
	}{
		{"1h", "1h", time.Hour},
		{" 24H ", "24h", 24 * time.Hour},
		{"until_changed", "until_changed", 0},
		{"forever", "", 0},
		{"", "", 0},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.saved), func(t *testing.T) {
			s := defaults().Server
			s.LogLevel, s.DebugFor = "debug", tt.saved
			v := tidy(Values{Server: s})
			err := check(SectionServer, v)
			if tt.want == "" {
				if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != "debug_for" {
					t.Fatalf("check = %v, want debug_for refused", err)
				}
				return
			}
			if err != nil || v.Server.DebugFor != tt.want {
				t.Fatalf("kept as %q (%v), want %q", v.Server.DebugFor, err, tt.want)
			}
			if lasts, ends := v.Server.DebugLasts(); ends != (tt.lasts > 0) || lasts != tt.lasts {
				t.Fatalf("lasts %v (ends: %v), want %v", lasts, ends, tt.lasts)
			}
		})
	}
}

func TestWhenDebugEnds(t *testing.T) {
	pinned := Options{Defaults: logging("debug"), Pins: map[string]string{levelSetting: "LOG_LEVEL"}}
	tests := []struct {
		name   string
		opts   Options
		values map[string]any
		lasts  time.Duration // after it was chosen; 0 for no end
	}{
		{"at the default level", Options{}, map[string]any{"debug_for": "24h"}, 0},
		{"at warn", Options{}, map[string]any{"log_level": "warn"}, 0},
		{"debug, for an hour by default", Options{}, map[string]any{"log_level": "debug"}, time.Hour},
		{"debug for a day", Options{}, map[string]any{"log_level": "debug", "debug_for": "24h"}, 24 * time.Hour},
		{"debug until it is changed", Options{}, map[string]any{"log_level": "debug", "debug_for": "until_changed"}, 0},
		{"debug, decided by LOG_LEVEL", pinned, map[string]any{"debug_for": "24h"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newService(t, openDB(t), tt.opts)
			if _, err := s.Save(t.Context(), edit(SectionServer, tt.values)); err != nil {
				t.Fatal(err)
			}
			ends, ok := s.DebugEnds()
			if want := tt.lasts > 0; ok != want || (want && !ends.Equal(at.Add(tt.lasts))) {
				t.Fatalf("DebugEnds = %v, %v; want %v after %v", ends, ok, tt.lasts, at)
			}
		})
	}
}

func TestDebugEndsOnItsOwn(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	clock := at
	s := newService(t, gdb, Options{Now: func() time.Time { return clock }})
	var heard []string
	s.OnChange(SectionServer, func(v Values) { heard = append(heard, v.Server.LogLevel) })
	if _, err := s.Save(ctx, edit(SectionServer, map[string]any{"log_level": "debug"})); err != nil {
		t.Fatal(err)
	}

	// A minute short of the hour, it goes on.
	clock = at.Add(time.Hour - time.Minute)
	s.endDebug(ctx)
	if got := s.Current().Server.LogLevel; got != "debug" {
		t.Fatalf("a minute early, the level is %q", got)
	}

	// On the hour, the level is back to its default, as though nobody had
	// changed it, and the Activity page says BillCycle put it back.
	clock = at.Add(time.Hour)
	s.endDebug(ctx)
	if got := s.Current().Server.LogLevel; got != "info" {
		t.Fatalf("after the hour, the level is %q", got)
	}
	if r, ok := rows(t, gdb)[levelSetting]; ok {
		t.Fatalf("the table still holds the level: %+v", r)
	}
	if ends, ok := s.DebugEnds(); ok {
		t.Fatalf("debug still ends at %v", ends)
	}
	all := entries(t, gdb)
	last := all[len(all)-1]
	var details struct {
		Changes []map[string]any `json:"changes"`
	}
	if err := json.Unmarshal([]byte(last.Details), &details); err != nil {
		t.Fatal(err)
	}
	if last.ActorKind != models.ActorSystem || last.ActorName != "BillCycle" || last.Action != ActionChanged ||
		len(details.Changes) != 1 || details.Changes[0]["before"] != "debug" || details.Changes[0]["after"] != "info" {
		t.Fatalf("recorded as %+v", last)
	}
	if got := strings.Join(heard, ","); got != "debug,info" {
		t.Fatalf("heard %s", got)
	}

	// Ended, there is nothing more to do.
	clock = at.Add(48 * time.Hour)
	s.endDebug(ctx)
	if got := len(entries(t, gdb)); got != len(all) {
		t.Fatalf("%d entries, want %d", got, len(all))
	}
}

func TestDebugThatDoesNotEndOnItsOwn(t *testing.T) {
	tests := []struct {
		name   string
		opts   Options
		values map[string]any
	}{
		{"until it is changed", Options{}, map[string]any{"log_level": "debug", "debug_for": "until_changed"}},
		{"decided by LOG_LEVEL", Options{Defaults: logging("debug"), Pins: map[string]string{levelSetting: "LOG_LEVEL"}},
			map[string]any{"debug_for": "24h"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb := openDB(t)
			clock := at
			tt.opts.Now = func() time.Time { return clock }
			s := newService(t, gdb, tt.opts)
			if _, err := s.Save(t.Context(), edit(SectionServer, tt.values)); err != nil {
				t.Fatal(err)
			}
			before := len(entries(t, gdb))
			clock = at.AddDate(1, 0, 0)
			s.endDebug(t.Context())
			if got := s.Current().Server.LogLevel; got != "debug" || len(entries(t, gdb)) != before {
				t.Fatalf("a year on, the level is %q, with %d entries for %d", got, len(entries(t, gdb)), before)
			}
		})
	}
}

// TestRunEndsDebug has debug chosen through one instance, and ended by
// another, which reads it two hours later.
func TestRunEndsDebug(t *testing.T) {
	gdb := openDB(t)
	a := newService(t, gdb, Options{})
	if _, err := a.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": "debug"})); err != nil {
		t.Fatal(err)
	}
	b := newService(t, gdb, Options{Poll: 10 * time.Millisecond, Now: func() time.Time { return at.Add(2 * time.Hour) }})
	heard := make(chan string, 4)
	b.OnChange(SectionServer, func(v Values) { heard <- v.Server.LogLevel })

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go b.Run(ctx)
	select {
	case got := <-heard:
		if got != "info" {
			t.Fatalf("heard %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("debug never ended")
	}
}

// Debug logging that cannot be ended, because the table refuses the change,
// goes on, the log saying why, and is ended at the next read that can.
func TestDebugThatCannotBeEndedIsTriedAgain(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	clock := at
	log, book := logged()
	s := newServiceWith(t, gdb, keys(t), Options{Now: func() time.Time { return clock }}, log)
	if _, err := s.Save(ctx, edit(SectionServer, map[string]any{"log_level": "debug"})); err != nil {
		t.Fatal(err)
	}
	clock = at.Add(2 * time.Hour)

	t.Run("refused", func(t *testing.T) {
		// The level goes back to its default, which the table keeps by
		// keeping no row for it: the row is deleted.
		testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Delete, Table: "settings"})
		s.endDebug(ctx)
		if got := s.Current().Server.LogLevel; got != "debug" {
			t.Fatalf("the level is %q, want debug still", got)
		}
		if !strings.Contains(book.String(), "could not end debug logging") {
			t.Fatalf("the log does not say why debug goes on:\n%s", book)
		}
	})

	s.endDebug(ctx)
	if got := s.Current().Server.LogLevel; got != "info" {
		t.Fatalf("at the next try the level is %q, want info", got)
	}
}

// A server that is stopping says nothing of the debug logging it could not
// end on its way out: its context ended, which is no fault, and the next
// server to run ends it.
func TestAServerStoppingDoesNotWarnOfDebug(t *testing.T) {
	gdb := openDB(t)
	clock := at
	log, book := logged()
	s := newServiceWith(t, gdb, keys(t), Options{Now: func() time.Time { return clock }}, log)
	if _, err := s.Save(t.Context(), edit(SectionServer, map[string]any{"log_level": "debug"})); err != nil {
		t.Fatal(err)
	}
	clock = at.Add(2 * time.Hour)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.endDebug(ctx)
	if got := s.Current().Server.LogLevel; got != "debug" {
		t.Fatalf("the level is %q, want debug still", got)
	}
	if strings.Contains(book.String(), "could not end debug logging") {
		t.Fatalf("a server stopping warned:\n%s", book)
	}
	next := newService(t, gdb, Options{Now: func() time.Time { return clock }})
	next.endDebug(t.Context())
	if got := next.Current().Server.LogLevel; got != "info" {
		t.Fatalf("the next server did not end debug: the level is %q", got)
	}
}
