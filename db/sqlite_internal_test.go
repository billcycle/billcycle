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

package db

import "testing"

// A duplicate key on SQLite is named by the columns its message names, without
// the code the engine adds after them. A message that names none, which the
// duplicate key's own codes never send but the function cannot know, names no
// key rather than the whole message, which may say anything.
func TestSQLiteKey(t *testing.T) {
	tests := []struct{ name, msg, want string }{
		{"one column", "UNIQUE constraint failed: widgets.name (2067)", "widgets.name"},
		{"two columns", "UNIQUE constraint failed: widgets.kind, widgets.name (2067)", "widgets.kind, widgets.name"},
		{"no code after it", "UNIQUE constraint failed: widgets.name", "widgets.name"},
		{"no columns named", "database disk image is malformed (11)", ""},
		{"nothing at all", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sqliteKey(tt.msg); got != tt.want {
				t.Fatalf("sqliteKey(%q) = %q, want %q", tt.msg, got, tt.want)
			}
		})
	}
}
