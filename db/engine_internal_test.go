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

func TestVersionNumber(t *testing.T) {
	tests := []struct{ said, want string }{
		{"17.2 (Debian 17.2-1.pgdg120+1)", "17.2"},
		{"11.4.2-MariaDB-ubu2404", "11.4.2"},
		{"8.4.3", "8.4.3"},
		{" 3.47.2\n", "3.47.2"},
		// Nothing to cut, or nothing that starts with a number: kept whole.
		{"devel", "devel"},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.said, func(t *testing.T) {
			if got := versionNumber(tt.said); got != tt.want {
				t.Fatalf("versionNumber(%q) = %q, want %q", tt.said, got, tt.want)
			}
		})
	}
}
