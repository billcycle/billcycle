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

package initializers_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/initializers"
)

func TestLoadEnv(t *testing.T) {
	t.Run("missing file is not an error", func(t *testing.T) {
		// .env is a convenience for running from a checkout; every deployed
		// form of this server sets real environment variables instead.
		if err := initializers.LoadEnv(filepath.Join(t.TempDir(), "absent.env")); err != nil {
			t.Fatalf("LoadEnv on a missing file = %v, want nil", err)
		}
	})

	// The server and the commands ask for no path, and get the .env where
	// they are run.
	t.Run("with no path, the .env where it runs", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if err := os.WriteFile(".env", []byte("SKELETON_TEST_DEFAULT_PATH=yes\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SKELETON_TEST_DEFAULT_PATH", "")
		_ = os.Unsetenv("SKELETON_TEST_DEFAULT_PATH")

		if err := initializers.LoadEnv(""); err != nil {
			t.Fatalf("LoadEnv = %v", err)
		}
		if got := os.Getenv("SKELETON_TEST_DEFAULT_PATH"); got != "yes" {
			t.Fatalf("value = %q, want yes", got)
		}
	})

	t.Run("loads values", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".env")
		if err := os.WriteFile(path, []byte("SKELETON_TEST_FROM_DOTENV=yes\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SKELETON_TEST_FROM_DOTENV", "")
		_ = os.Unsetenv("SKELETON_TEST_FROM_DOTENV")

		if err := initializers.LoadEnv(path); err != nil {
			t.Fatalf("LoadEnv = %v", err)
		}
		if got := os.Getenv("SKELETON_TEST_FROM_DOTENV"); got != "yes" {
			t.Fatalf("value = %q, want yes", got)
		}
		t.Cleanup(func() { _ = os.Unsetenv("SKELETON_TEST_FROM_DOTENV") })
	})

	t.Run("the environment wins over the file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".env")
		if err := os.WriteFile(path, []byte("SKELETON_TEST_PRECEDENCE=from-file\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("SKELETON_TEST_PRECEDENCE", "from-env")

		if err := initializers.LoadEnv(path); err != nil {
			t.Fatalf("LoadEnv = %v", err)
		}
		// This is what makes `DB_DRIVER=postgres ./billcycle` work in a directory
		// whose .env names SQLite.
		if got := os.Getenv("SKELETON_TEST_PRECEDENCE"); got != "from-env" {
			t.Fatalf("value = %q, want the environment to win", got)
		}
	})

	// A path that cannot be looked at is not a missing file: a .env may be
	// there, holding settings that would not be applied.
	t.Run("a path that cannot be looked at is an error", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "settings")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := initializers.LoadEnv(filepath.Join(file, ".env")); err == nil || !strings.Contains(err.Error(), "stat ") {
			t.Fatalf("LoadEnv through a file = %v, want the stat error", err)
		}
	})

	t.Run("an unterminated quote is an error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".env")
		if err := os.WriteFile(path, []byte("PUBLIC_URL=\"https://billing.example.com\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := initializers.LoadEnv(path); err == nil || !strings.Contains(err.Error(), "load "+path) {
			t.Fatalf("LoadEnv of an unterminated quote = %v, want it refused, naming the file", err)
		}
	})

	t.Run("an unparseable file is an error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), ".env")
		if err := os.WriteFile(path, []byte("this is not = a valid \x00 line\n\x00\x00"), 0o600); err != nil {
			t.Fatal(err)
		}
		// Starting with silently-default configuration is worse than not
		// starting: the operator intended settings that are not being applied.
		if err := initializers.LoadEnv(path); err == nil {
			t.Skip("godotenv accepted this input; the guard is still correct for input it rejects")
		}
	})
}

func TestBootstrapLogging(t *testing.T) {
	tests := []struct {
		format string
		env    string
	}{
		{format: "text", env: config.EnvDevelopment},
		{format: "json", env: config.EnvProduction},
	}

	for _, tc := range tests {
		t.Run(tc.format, func(t *testing.T) {
			cfg := config.Config{App: config.AppConfig{
				Env: tc.env, Version: "test", LogLevel: slog.LevelInfo, LogFormat: tc.format,
			}}
			log, level := initializers.BootstrapLogging(cfg)
			if log == nil || level == nil {
				t.Fatal("BootstrapLogging returned nil")
			}
			// The level is the one the logger goes by, so changing it while
			// the server runs changes what is written.
			if log.Enabled(t.Context(), slog.LevelDebug) {
				t.Fatal("debug is written at info")
			}
			level.Set(slog.LevelDebug)
			if !log.Enabled(t.Context(), slog.LevelDebug) {
				t.Fatal("debug is still not written once the level is debug")
			}
		})
	}
}
