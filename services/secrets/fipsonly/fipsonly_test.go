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

//go:debug fips140=only

// Package fipsonly_test runs services/secrets in FIPS 140-only mode
// (GODEBUG=fips140=only). Go reads the mode once, as a program starts, so a
// test can have it only in a test binary of its own, which this package is:
// it has no code but its test.
package fipsonly_test

import (
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/secrets"
)

// In FIPS 140-only mode Go refuses GCM under nonces it does not make itself,
// which is how settings and queued emails are sealed. The server refuses to
// start, saying why, rather than seal with what the mode forbids.
func TestNewRefusesFIPS140OnlyMode(t *testing.T) {
	s, err := secrets.New(make([]byte, secrets.MinKeySize))
	// The step is ours to name; the reason is Go's, held only to saying
	// which mode refused it, so that a new Go wording it otherwise does not
	// fail the test.
	step, mode := "make the cipher for setting secrets: ", "FIPS 140-only mode"
	if err == nil || !strings.HasPrefix(err.Error(), step) || !strings.Contains(err.Error(), mode) || s != nil {
		t.Fatalf("New = %v, %v; want it refused at %q, for %s", s, err, step, mode)
	}
}
