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
	"strings"
	"testing"
)

func TestLoadDefaultsValidate(t *testing.T) {
	t.Setenv("DB_DRIVER", "")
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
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
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_MAX_OPEN_CONNS", "1")
	t.Setenv("DB_MAX_IDLE_CONNS", "1")
	if _, err := Load().Validate(); err != nil {
		t.Fatalf("Validate() = %v, want one connection to be enough on SQLite", err)
	}
}
