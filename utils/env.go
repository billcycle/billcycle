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

// Package utils holds small helpers that do not belong to any one part of the
// server. Everything here is a pure function over its arguments or over the
// environment, with no state and no dependency on the rest of the codebase, so
// that config can use it before anything else has been constructed.
package utils

import (
	"os"
	"strings"
)

// GetEnv reads a variable, falling back to def when it is unset OR set to the
// empty string.
//
// Treating "" as unset is the important half. Container orchestrators routinely
// materialise every declared variable, so a value left blank in a compose file
// or a Kubernetes manifest arrives as an empty string rather than as an absent
// key. Honouring that literally would mean an unfilled field silently overrides
// a sensible default with nothing, and the failure surfaces much later as a
// connection to host "" or a listen address with no port.
func GetEnv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// GetEnvAsSlice reads a comma-separated variable, trimming each element and
// dropping empty ones, and falls back to def when nothing is left.
//
// Dropping empties matters because a trailing comma is the most common way to
// write one of these by hand, and an empty element in a list of trusted proxies
// or name servers is never what was meant.
func GetEnvAsSlice(key string, def []string) []string {
	raw := GetEnv(key, "")
	if raw == "" {
		return def
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}
