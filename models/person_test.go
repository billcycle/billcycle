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

package models

import "testing"

// A person is called by their name, and by nothing at all when the name they
// have is only their address, however either is written.
func TestNamed(t *testing.T) {
	tests := []struct {
		name string
		p    Person
		want string
	}{
		{"a name", Person{Name: "Dana Whitlock", Email: "office@harborpine.example"}, "Dana Whitlock"},
		{"their address", Person{Name: "office@harborpine.example", Email: "office@harborpine.example"}, ""},
		{"their address in another case", Person{Name: "Office@HarborPine.example ", Email: "office@harborpine.example"}, ""},
		{"nothing", Person{Email: "office@harborpine.example"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.Named(); got != tt.want {
				t.Errorf("Named() = %q, want %q", got, tt.want)
			}
		})
	}
}
