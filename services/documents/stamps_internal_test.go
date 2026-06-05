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

package documents

import (
	"math"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadStamps(t *testing.T) {
	stamps := service(t).stamps
	// The kit's large stamps, at the screen's size: a Due stamp 28px tall
	// in its art is about 71 by 49 pixels once turned.
	if due := stamps["due"]; math.Abs(due.w-70.8) > 0.5 || math.Abs(due.h-49.2) > 0.5 || len(due.png) == 0 {
		t.Errorf("the due stamp is %v by %v", due.w, due.h)
	}
	if len(stamps) != 6 || stamps["overdue"].w <= stamps["due"].w || len(stamps["paid"].png) == 0 {
		t.Errorf("the stamps are %d", len(stamps))
	}
	// A quote's too, in the colours the screen gives them.
	for _, state := range []string{"pending", "approved", "declined"} {
		if len(stamps[state].png) == 0 || stamps[state].w <= stamps["due"].w {
			t.Errorf("the %s stamp is %v by %v", state, stamps[state].w, stamps[state].h)
		}
	}
	due, _ := stampFiles.ReadFile("stamps/due.png")
	invoices := fstest.MapFS{"stamps/due.png": {Data: due}, "stamps/overdue.png": {Data: due}, "stamps/paid.png": {Data: due}}
	for name, files := range map[string]fstest.MapFS{
		"overdue stamp": {"stamps/due.png": {Data: due}},
		"due stamp":     {"stamps/due.png": {Data: []byte("not a picture")}, "stamps/overdue.png": {Data: due}},
		"paid stamp":    {"stamps/due.png": {Data: due}, "stamps/overdue.png": {Data: due}},
		"pending stamp": invoices,
	} {
		if _, err := loadStamps(files); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("loadStamps = %v, want it to name the %s", err, name)
		}
	}
}
