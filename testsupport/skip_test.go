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

package testsupport_test

import (
	"testing"

	"github.com/billcycle/billcycle/testsupport"
)

// An engine named with no DSN to reach it skips the test that asked for it
// rather than failing it, which is what lets the suite run on a laptop with
// no engine installed. Each subtest asks for one with its DSN set empty, and
// must end skipped without going on past OpenDB, so each prints a SKIP line
// that says which setting it lacked; the parent test passes.
func TestOpenDBSkipsAnEngineWithNoDSN(t *testing.T) {
	tests := []struct{ dialect, dsn string }{
		{"postgres", testsupport.EnvPostgresDSN},
		{"mysql", testsupport.EnvMySQLDSN},
		{"mariadb", testsupport.EnvMySQLDSN},
	}
	for _, tt := range tests {
		var asked *testing.T
		wentOn := false
		t.Run(tt.dialect, func(t *testing.T) {
			asked = t
			t.Setenv(testsupport.EnvDialect, tt.dialect)
			t.Setenv(tt.dsn, "")
			testsupport.OpenDB(t)
			wentOn = true
		})
		if !asked.Skipped() || wentOn {
			t.Errorf("%s with %s empty: skipped %v, went on past OpenDB %v",
				tt.dialect, tt.dsn, asked.Skipped(), wentOn)
		}
	}
}
