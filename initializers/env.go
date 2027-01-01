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

// Package initializers builds the process's external dependencies — the logger
// and the database handle — from a validated config.
//
// Each function here takes what it needs as arguments and returns what it made.
// Nothing is stored in a package-level variable, so main decides the order
// things are constructed in and every one of them can be built differently in a
// test.
package initializers

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/billcycle/billcycle/utils"
)

// LoadEnv loads a .env file into the environment if one is present.
// utils.ParseEnvFile says what the file may hold.
//
// A missing file is not an error: .env is a convenience for running from a
// checkout, and every deployed form of this server — container, systemd unit,
// Kubernetes — sets real environment variables instead. An unparseable file is
// an error, because it means someone intended settings that are not being
// applied, and starting with silently-default configuration is worse than not
// starting.
//
// Values already present in the environment win, even an empty one, which is
// what makes `DB_DRIVER=postgres ./billcycle` work in a directory that has a
// .env naming SQLite.
func LoadEnv(path string) error {
	if path == "" {
		path = ".env"
	}
	data, err := os.ReadFile(path) //nolint:gosec // the .env where the server runs, or a test's own
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load %s: %w", path, err)
	}
	values, err := utils.ParseEnvFile(data)
	if err != nil {
		return fmt.Errorf("load %s: %w", path, err)
	}
	for name, value := range values {
		if _, set := os.LookupEnv(name); !set {
			// Setenv refuses only a name holding = or a NUL, or a value
			// holding a NUL, and ParseEnvFile has refused all three already.
			_ = os.Setenv(name, value)
		}
	}
	return nil
}
