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
	"fmt"
	"log/slog"
	"strings"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
)

// The sections, by the names admin and the settings table have for them.
const (
	SectionServer = "server"
)

// Sections is every section, in the order admin shows them.
var Sections = []string{SectionServer}

// Values is every setting, as the server goes by it now.
//
// Each field of a section is one setting, named by its setting tag, and the
// section tags are the sections' names. A setting's whole name, as the table
// and config.SettingVariables have it, is the two joined by a dot.
//
// Values is copied whole by assignment, which is how Current and the hooks
// each get a copy of their own. listFields allows settings of a few plain
// kinds only, none of which a copy shares with what it was copied from.
type Values struct {
	Server Server `section:"server"`
}

// Server is about the server itself.
type Server struct {
	// LogLevel is how much the server logs: debug, info, warn or error.
	LogLevel string `setting:"log_level"`
}

// Level is LogLevel as the logger takes it. The setting passed its checks to
// be here, so anything else is not met.
func (s Server) Level() slog.Level {
	switch s.LogLevel {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}

// FromConfig is the settings with nothing saved: what each variable says, or
// its default.
func FromConfig(cfg config.Config) Values {
	return Values{
		Server: Server{LogLevel: levelName(cfg.App.LogLevel)},
	}
}

// levelName is the setting's word for a level config has read.
func levelName(l slog.Level) string {
	switch l {
	case slog.LevelDebug:
		return "debug"
	case slog.LevelWarn:
		return "warn"
	case slog.LevelError:
		return "error"
	}
	return "info"
}

// tidy is the settings as they are kept: spaces trimmed, and a word with more
// than one spelling given one.
func tidy(v Values) Values {
	level := strings.ToLower(strings.TrimSpace(v.Server.LogLevel))
	if level == "warning" {
		// LOG_LEVEL takes either spelling, so what is saved does too.
		level = "warn"
	}
	v.Server.LogLevel = level
	return v
}

// check says what is wrong with one section, in words for admin.
func check(section string, v Values) error {
	switch section {
	case SectionServer:
		return checkServer(v.Server)
	}
	return fmt.Errorf("settings: no section %q", section)
}

func checkServer(s Server) error {
	switch s.LogLevel {
	case "debug", "info", "warn", "error":
		return nil
	}
	return apierr.Validation("The log level must be debug, info, warn or error.").
		WithDetails(map[string]any{"setting": "log_level"})
}
