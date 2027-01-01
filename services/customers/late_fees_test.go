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

package customers_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/services/customers"
)

// A customer is in late fees unless the form leaves them out, from the start
// or later; a form that says nothing of it leaves them as they are, and the
// trail names the change.
func TestACustomerLeftOutOfLateFees(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	if c.LateFeesOff {
		t.Fatalf("added with nothing said = %+v, want them in late fees", c)
	}
	in := harbor()
	in.LateFees = ptr(false)
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || !got.LateFeesOff {
		t.Fatalf("left out = %+v, %v", got, err)
	}
	entries := w.entries(t)
	var d struct{ Fields []string }
	if err := json.Unmarshal([]byte(entries[len(entries)-1].Details), &d); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Fields, []string{"late_fees"}) {
		t.Errorf("fields %q, want late_fees", d.Fields)
	}
	in.LateFees = nil
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || !got.LateFeesOff {
		t.Fatalf("saved saying nothing of it = %+v, %v; want them left out still", got, err)
	}
	if n := len(w.entries(t)); n != len(entries) {
		t.Errorf("%d entries after saving nothing new, want %d", n, len(entries))
	}
	in.LateFees = ptr(true)
	if got, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil || got.LateFeesOff {
		t.Fatalf("put back = %+v, %v", got, err)
	}

	out := w.add(t, customers.Input{Name: "Juniper Ridge Veterinary", Email: "billing@juniper.example", LateFees: ptr(false)})
	if stored := w.stored(t, out.ID); !stored.LateFeesOff {
		t.Errorf("added left out = %+v", stored)
	}
}
