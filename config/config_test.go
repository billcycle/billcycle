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

package config

import (
	"log/slog"
	"strings"
	"testing"
)

// clearEnv unsets every variable these tests read, so a developer's own shell, which
// may well point DB_DRIVER at a database, cannot change what they find.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"APP_ENV", "APP_VERSION", "LOG_LEVEL", "LOG_FORMAT", "PUBLIC_URL",
		"ADDR", "TRUSTED_PROXIES", "HSTS_ENABLED", "METRICS_TOKEN",
		"SERVER_READ_HEADER_TIMEOUT", "SERVER_READ_TIMEOUT", "SERVER_WRITE_TIMEOUT",
		"SERVER_IDLE_TIMEOUT", "SERVER_SHUTDOWN_TIMEOUT",
		"DB_DRIVER", "DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD", "DB_SSLMODE",
		"DB_MAX_OPEN_CONNS", "DB_MAX_IDLE_CONNS", "DB_CONN_MAX_LIFETIME", "DB_CONN_MAX_IDLE_TIME",
		"DB_CONNECT_RETRIES", "DB_CONNECT_BACKOFF", "DB_SLOW_QUERY_THRESHOLD",
	} {
		t.Setenv(k, "")
	}
}

func TestLoadDefaultsValidate(t *testing.T) {
	clearEnv(t)
	cfg := Load()
	if _, err := cfg.Validate(); err != nil {
		t.Fatalf("defaults must validate: %v", err)
	}
	if cfg.Database.Driver != DriverSQLite {
		t.Fatalf("default driver = %q, want %q", cfg.Database.Driver, DriverSQLite)
	}
}

func TestValidateRejects(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"bad env", map[string]string{"APP_ENV": "staging"}, "APP_ENV"},
		{"bad log format", map[string]string{"LOG_FORMAT": "xml"}, "LOG_FORMAT"},
		{"bad addr", map[string]string{"ADDR": "nope"}, "ADDR"},
		{"a public address with no scheme", map[string]string{"PUBLIC_URL": "billing.example.com"}, "PUBLIC_URL"},
		{"a public address with a path", map[string]string{"PUBLIC_URL": "https://example.com/billing"}, "no path"},
		{"a public address that is not the web's", map[string]string{"PUBLIC_URL": "ftp://example.com"}, "PUBLIC_URL"},
		{"plain http in production", map[string]string{"APP_ENV": EnvProduction, "PUBLIC_URL": "http://billing.example.com"}, "https in production"},
		{"bad driver", map[string]string{"DB_DRIVER": "oracle"}, "DB_DRIVER"},
		{"postgres without user", map[string]string{"DB_DRIVER": "postgres"}, "DB_USER"},
		{"idle above open", map[string]string{"DB_MAX_OPEN_CONNS": "2", "DB_MAX_IDLE_CONNS": "3"}, "DB_MAX_IDLE_CONNS"},
		// The migration lock holds one connection and the migrations need another.
		{"one connection on postgres", map[string]string{
			"DB_DRIVER": "postgres", "DB_HOST": "db", "DB_NAME": "billcycle", "DB_USER": "billcycle",
			"DB_MAX_OPEN_CONNS": "1", "DB_MAX_IDLE_CONNS": "1",
		}, "at least 2"},
		{"one connection on mariadb", map[string]string{
			"DB_DRIVER": "mariadb", "DB_HOST": "db", "DB_NAME": "billcycle", "DB_USER": "billcycle",
			"DB_MAX_OPEN_CONNS": "1", "DB_MAX_IDLE_CONNS": "1",
		}, "at least 2"},
		// A value that does not parse stops the server rather than leaving the
		// default in place of what somebody meant.
		{"a number that is not one", map[string]string{"DB_MAX_OPEN_CONNS": "ten"}, `DB_MAX_OPEN_CONNS="ten"`},
		{"neither yes nor no", map[string]string{"HSTS_ENABLED": "of"}, `HSTS_ENABLED="of"`},
		{"a length of time with no unit", map[string]string{"SERVER_READ_TIMEOUT": "30"}, `SERVER_READ_TIMEOUT="30"`},
		{"a proxy that is not an address", map[string]string{"TRUSTED_PROXIES": "10.0.0.0/8,proxy.internal"}, `TRUSTED_PROXIES="proxy.internal"`},
		{"no time to shut down in", map[string]string{"SERVER_SHUTDOWN_TIMEOUT": "0s"}, "SERVER_SHUTDOWN_TIMEOUT"},
		{"no connections", map[string]string{"DB_MAX_OPEN_CONNS": "0"}, "DB_MAX_OPEN_CONNS"},
		{"fewer than no idle connections", map[string]string{"DB_MAX_IDLE_CONNS": "-1"}, "DB_MAX_IDLE_CONNS"},
		{"fewer than no retries", map[string]string{"DB_CONNECT_RETRIES": "-1"}, "DB_CONNECT_RETRIES"},
		// A relative path is resolved against the working directory, which for a
		// service is rarely where anyone expects.
		{"a relative SQLite path with directories", map[string]string{"DB_NAME": "var/lib/billcycle.db"}, "DB_NAME"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			_, err := Load().Validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() = %v, want an error naming %s", err, tt.want)
			}
		})
	}
}

// SQLite has no migration lock to hold a connection, so one is enough there.
func TestOneConnectionIsEnoughOnSQLite(t *testing.T) {
	clearEnv(t)
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_MAX_OPEN_CONNS", "1")
	t.Setenv("DB_MAX_IDLE_CONNS", "1")
	if _, err := Load().Validate(); err != nil {
		t.Fatalf("Validate() = %v, want one connection to be enough on SQLite", err)
	}
}

// Production on SQLite works and is a choice to make knowingly, and an open /metrics is
// a fair trade on a private network and a poor one on a public one, so both warn
// rather than refuse.
func TestValidateWarnings(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", EnvProduction)
	t.Setenv("PUBLIC_URL", "https://billing.example.com")

	warnings, err := Load().Validate()
	if err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if got := strings.Join(warnings, "; "); len(warnings) != 2 || !strings.Contains(got, "METRICS_TOKEN") || !strings.Contains(got, "SQLite") {
		t.Fatalf("warnings = %q, want one about METRICS_TOKEN and one about SQLite", warnings)
	}

	t.Setenv("METRICS_TOKEN", "a-token")
	if warnings, _ := Load().Validate(); len(warnings) != 1 {
		t.Fatalf("with a metrics token, warnings = %q, want only the one about SQLite", warnings)
	}

	t.Setenv("APP_ENV", EnvDevelopment)
	if warnings, _ := Load().Validate(); len(warnings) != 0 {
		t.Fatalf("in development, warnings = %q, want none", warnings)
	}
}

// The public address is kept without the slash it may be written with, and
// decides whether the cookies are Secure.
func TestPublicURL(t *testing.T) {
	tests := []struct {
		value  string
		want   string
		secure bool
	}{
		{"", "http://localhost:8080", false},
		{"https://billing.example.com/", "https://billing.example.com", true},
		{"http://192.0.2.10:8080", "http://192.0.2.10:8080", false},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("PUBLIC_URL", tt.value)
			cfg := Load()
			if cfg.App.PublicURL != tt.want || cfg.App.SecureCookies() != tt.secure {
				t.Fatalf("PUBLIC_URL=%q gave %q (secure %v)", tt.value, cfg.App.PublicURL, cfg.App.SecureCookies())
			}
			if _, err := cfg.Validate(); err != nil {
				t.Fatalf("refused: %v", err)
			}
		})
	}
}

func TestParseLogLevel(t *testing.T) {
	tests := map[string]slog.Level{
		"debug":   slog.LevelDebug,
		"DEBUG":   slog.LevelDebug,
		"info":    slog.LevelInfo,
		"warn":    slog.LevelWarn,
		"warning": slog.LevelWarn,
		"error":   slog.LevelError,
		" error ": slog.LevelError,
		// An unrecognised level is info rather than a refusal to start, unlike the
		// other values Load reads: a typo in how much to log is not worth an outage,
		// and info is what an unset LOG_LEVEL gives anyway.
		"verbose": slog.LevelInfo,
		"":        slog.LevelInfo,
	}

	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("LOG_LEVEL", in)
			cfg := Load()
			if cfg.App.LogLevel != want {
				t.Errorf("LOG_LEVEL=%q gave %v, want %v", in, cfg.App.LogLevel, want)
			}
			if _, err := cfg.Validate(); err != nil {
				t.Errorf("LOG_LEVEL=%q was refused: %v", in, err)
			}
		})
	}
}
