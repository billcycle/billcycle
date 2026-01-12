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

package staff

import (
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

func TestUpdateProfile(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	p := &in.Principal

	got, err := s.UpdateProfile(t.Context(), p, Profile{Name: "  Lee Chen-Park ", Email: "lee@harborpine.example"})
	if err != nil || got.Name != "Lee Chen-Park" || got.Email != "lee@harborpine.example" || got.Username != "lchen" {
		t.Fatalf("UpdateProfile = %+v, %v", got, err)
	}
	if a := reload(t, gdb, lee.ID); a.Name != "Lee Chen-Park" || a.Email != "lee@harborpine.example" {
		t.Fatalf("row %+v", a)
	}
	trail := actions(t, gdb)
	last := trail[len(trail)-1]
	changes, _ := details(t, last)["changes"].([]any)
	if last.Action != ActionProfileChanged || last.ActorName != "Lee Chen" || len(changes) != 2 {
		t.Fatalf("trail ends %+v", last)
	}

	// Nothing changed is nothing recorded.
	if _, err := s.UpdateProfile(t.Context(), p, Profile{Name: "Lee Chen-Park", Email: "lee@harborpine.example"}); err != nil {
		t.Fatal(err)
	}
	if again := actions(t, gdb); len(again) != len(trail) {
		t.Fatalf("%d entries, want %d", len(again), len(trail))
	}
}

func TestProfilesThatAreRefused(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)

	tests := []struct {
		name  string
		in    Profile
		field string
	}{
		{"no name", Profile{Name: "  ", Email: "lee@harborpine.example"}, "name"},
		{"a name too long", Profile{Name: strings.Repeat("L", 256), Email: "lee@harborpine.example"}, "name"},
		{"no email", Profile{Name: "Lee Chen", Email: ""}, "email"},
		{"not an address", Profile{Name: "Lee Chen", Email: "lee at harborpine"}, "email"},
		{"a name and an address", Profile{Name: "Lee Chen", Email: "Lee <lee@harborpine.example>"}, "email"},
		{"no domain to speak of", Profile{Name: "Lee Chen", Email: "lee@localhost"}, "email"},
		{"two addresses", Profile{Name: "Lee Chen", Email: "lee@harborpine.example, sam@harborpine.example"}, "email"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.UpdateProfile(t.Context(), &in.Principal, tt.in)
			if codeOf(err) != apierr.CodeValidation || detail(err, "field") != tt.field {
				t.Fatalf("UpdateProfile = %v, want a problem with %s", err, tt.field)
			}
		})
	}
}
