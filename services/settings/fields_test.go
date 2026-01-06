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
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
)

func TestTheSettings(t *testing.T) {
	var got []string
	for _, f := range fields {
		got = append(got, f.whole+" "+f.kind())
	}
	want := []string{"server.log_level text"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fields = %q, want %q", got, want)
	}
	// Each setting the environment may decide is one this version has, so a
	// variable is never read for nothing.
	for whole, variable := range config.SettingVariables {
		section, name, _ := strings.Cut(whole, ".")
		if _, ok := findField(section, name); !ok {
			t.Errorf("%s pins %s, which is not a setting", variable, whole)
		}
	}
}

func TestTheLogLevel(t *testing.T) {
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		t.Run(level.String(), func(t *testing.T) {
			v := FromConfig(config.Config{App: config.AppConfig{LogLevel: level}})
			if err := check(SectionServer, v); err != nil {
				t.Fatalf("the environment's %s does not pass: %v", level, err)
			}
			if got := v.Server.Level(); got != level {
				t.Fatalf("%s came back as %s", level, got)
			}
		})
	}

	tests := []struct {
		saved string
		want  string // "" when refused
	}{
		{"debug", "debug"},
		{" DEBUG ", "debug"},
		{"Warning", "warn"},
		{"error", "error"},
		{"loud", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.saved), func(t *testing.T) {
			v := tidy(Values{Server: Server{LogLevel: tt.saved}})
			err := check(SectionServer, v)
			if tt.want == "" {
				if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation {
					t.Fatalf("check = %v, want a validation error", err)
				}
				return
			}
			if err != nil || v.Server.LogLevel != tt.want {
				t.Fatalf("kept as %q (%v), want %q", v.Server.LogLevel, err, tt.want)
			}
		})
	}
}

// sample has a field of each kind a setting may be, for the conversions to be
// tried on before any setting is of it.
type sample struct {
	Text  string
	Count int
	Share float64
	On    bool
	Wait  time.Duration
}

func TestConversions(t *testing.T) {
	tests := []struct {
		field     string
		value     any
		text      string
		json      string
		shown     any
		badText   string
		wrongJSON string
	}{
		{"Text", "hello", "hello", `"hello"`, "hello", "", `3`},
		{"Count", 42, "42", `42`, 42, "forty-two", `1.5`},
		{"Share", 2.5, "2.5", `2.5`, 2.5, "half", `"2.5"`},
		{"On", true, "true", `true`, true, "yes", `"true"`},
		{"Wait", 90 * time.Minute, "1h30m", `" 1h30m "`, "1h30m", "90", `5400`},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			var s sample
			rv := reflect.ValueOf(&s).Elem().FieldByName(tt.field)
			rv.Set(reflect.ValueOf(tt.value))
			if got := toText(rv); got != tt.text {
				t.Errorf("toText = %q, want %q", got, tt.text)
			}
			if got := shown(rv); got != tt.shown {
				t.Errorf("shown = %v, want %v", got, tt.shown)
			}

			// What the table holds and what the API sends both come back as
			// the value.
			for _, read := range []func(reflect.Value) error{
				func(rv reflect.Value) error { return fromText(rv, tt.text) },
				func(rv reflect.Value) error { return fromJSON(rv, json.RawMessage(tt.json)) },
			} {
				var back sample
				brv := reflect.ValueOf(&back).Elem().FieldByName(tt.field)
				if err := read(brv); err != nil || brv.Interface() != tt.value {
					t.Errorf("read back %v (%v), want %v", brv.Interface(), err, tt.value)
				}
			}

			if tt.badText != "" {
				if err := fromText(rv, tt.badText); err == nil {
					t.Errorf("fromText(%q) was read", tt.badText)
				}
			}
			for _, raw := range []string{tt.wrongJSON, `null`, ` null `, ``} {
				if err := fromJSON(rv, json.RawMessage(raw)); !errors.Is(err, errWrongType) {
					t.Errorf("fromJSON(%q) = %v, want errWrongType", raw, err)
				}
			}
			if got := rv.Interface(); got != tt.value {
				t.Errorf("what was refused changed the value to %v", got)
			}
		})
	}
}

func TestATypeTheTableCannotHold(t *testing.T) {
	var s struct{ Tags []string }
	rv := reflect.ValueOf(&s).Elem().Field(0)
	if err := fromText(rv, "a,b"); err == nil {
		t.Error("fromText took a list")
	}
	if err := fromJSON(rv, json.RawMessage(`["a"]`)); !errors.Is(err, errWrongType) {
		t.Errorf("fromJSON = %v, want errWrongType", err)
	}
	defer func() {
		if recover() == nil {
			t.Error("toText wrote a list as text")
		}
	}()
	toText(rv)
}

func TestFormatDuration(t *testing.T) {
	for in, want := range map[time.Duration]string{
		10 * time.Minute: "10m", time.Hour: "1h", 90 * time.Minute: "1h30m", 15 * time.Second: "15s",
		90 * time.Second: "1m30s", 0: "0s", time.Hour + 30*time.Second: "1h0m30s",
	} {
		if got := formatDuration(in); got != want {
			t.Errorf("formatDuration(%s) = %q, want %q", in, got, want)
		}
	}
}

// A setting declared wrongly stops the server's tests, rather than being
// left out of the settings without a word.
func TestSettingsDeclaredWrongly(t *testing.T) {
	type Section struct {
		A string `setting:"a"`
	}
	tests := []struct {
		name string
		typ  reflect.Type
		want string
	}{
		{"a section without its tag", reflect.TypeFor[struct{ S Section }](), "section tag"},
		{"a section that is not a struct", reflect.TypeFor[struct {
			S string `section:"s"`
		}](), "section tag"},
		{"a field without a setting tag", reflect.TypeFor[struct {
			S struct{ A string } `section:"s"`
		}](), "setting tag"},
		{"an option", reflect.TypeFor[struct {
			S struct {
				A string `setting:"a,secret"`
			} `section:"s"`
		}](), "setting tag"},
		{"a dot in a name", reflect.TypeFor[struct {
			S struct {
				A string `setting:"a.b"`
			} `section:"s"`
		}](), "setting tag"},
		{"a type the table cannot hold", reflect.TypeFor[struct {
			S struct {
				A []string `setting:"a"`
			} `section:"s"`
		}](), "cannot hold"},
		{"two settings with one name", reflect.TypeFor[struct {
			S struct {
				A string `setting:"a"`
				B string `setting:"a"`
			} `section:"s"`
		}](), "two settings"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if p, _ := recover().(string); !strings.Contains(p, tt.want) {
					t.Fatalf("panicked with %q, want it to mention %q", p, tt.want)
				}
			}()
			listFields(tt.typ)
		})
	}

	got := listFields(reflect.TypeFor[struct {
		S Section `section:"s"`
	}]())
	if len(got) != 1 || got[0].whole != "s.a" {
		t.Fatalf("a section declared rightly gave %+v", got)
	}
}
