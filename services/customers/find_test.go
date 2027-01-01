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
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// The search box finds the customers on the lists that what is typed is found
// in, as the list does, a few at a time with how many there are in all: those
// whose name starts with it first, then the rest, each by name. The archived
// are left out, as they are of the list.
func TestFind(t *testing.T) {
	w := newWorld(t, oneCurrency())
	several(t, w, "Pine Harbor Supply", "Harbor & Pine Dental", "Old Harbor Mill", "Harborview Inn", "Alder Dental Care")
	// A contact found by what is typed, on a customer whose name is not.
	if err := w.db.Model(&models.Customer{}).Where("name = ?", "Alder Dental Care").
		Updates(map[string]any{"contact": "Nora Harbison", "phone": "(802) 555-0142"}).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		text  string
		limit int
		want  []string
		total int64
	}{
		{"starting with it first", "harb", 10,
			[]string{"Harbor & Pine Dental", "Harborview Inn", "Alder Dental Care", "Pine Harbor Supply"}, 4},
		{"whatever its case, and trimmed", "  HARB ", 10,
			[]string{"Harbor & Pine Dental", "Harborview Inn", "Alder Dental Care", "Pine Harbor Supply"}, 4},
		{"a few of them", "harb", 3, []string{"Harbor & Pine Dental", "Harborview Inn", "Alder Dental Care"}, 4},
		{"only those starting with it, when there are enough", "harb", 2,
			[]string{"Harbor & Pine Dental", "Harborview Inn"}, 4},
		{"not by a contact it is not in", "harbor", 10,
			[]string{"Harbor & Pine Dental", "Harborview Inn", "Pine Harbor Supply"}, 3},
		{"none starting with it", "dental", 10, []string{"Alder Dental Care", "Harbor & Pine Dental"}, 2},
		{"by phone", "555-0142", 3, []string{"Alder Dental Care"}, 1},
		{"nothing", "brightwater", 3, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, total, err := w.svc.Find(t.Context(), tt.text, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			if got := names(found); !slices.Equal(got, tt.want) || total != tt.total {
				t.Errorf("Find(%q) = %q of %d, want %q of %d", tt.text, got, total, tt.want, tt.total)
			}
			if found == nil {
				t.Error("Find gave nil, want an empty list for the box to show")
			}
		})
	}
}

// With nothing found, the box offers the customer whose name is nearest what
// was typed: within a slip of typing or a few, the fewer the shorter it is,
// of the whole name or as many of its words in a row as were typed. Nothing
// is offered for less than three letters, nor for a name too far off, nor an
// archived customer's.
func TestNearest(t *testing.T) {
	w := newWorld(t, oneCurrency())
	several(t, w, "Brightwater Studio", "Harbor & Pine Dental", "Old Bluebird Bakery", "Bluebird Books")
	tests := []struct {
		name string
		text string
		want string
	}{
		{"a letter left out", "brightwatr", "Brightwater Studio"},
		{"two letters swapped", "harbro", "Harbor & Pine Dental"},
		{"two words in a row", "pine dentl", "Harbor & Pine Dental"},
		{"the whole name", "harbor & pine dentle", "Harbor & Pine Dental"},
		{"whatever its case", "BRIGHTWATR", "Brightwater Studio"},
		// Five letters allow one slip, so "bluebrd" (seven) allows two, and
		// finds Bluebird Books, the archived bakery left out.
		{"not an archived customer's", "bluebrd", "Bluebird Books"},
		{"too far off for its length", "hrabr", ""},
		{"too short to say", "hb", ""},
		{"nothing like it", "zzzzzzzz", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := w.svc.Nearest(t.Context(), tt.text)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if c != nil {
				got = c.Name
				if c.Slug == "" || c.Email == "" || c.Contact == "" {
					t.Errorf("Nearest gave %+v, want what a suggestion shows of it", c)
				}
			}
			if got != tt.want {
				t.Errorf("Nearest(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}

	t.Run("the first by name of two as near", func(t *testing.T) {
		w := newWorld(t, oneCurrency())
		several(t, w, "Cedar Hall", "Cedar Mill")
		c, err := w.svc.Nearest(t.Context(), "cedar hill")
		if err != nil || c == nil || c.Name != "Cedar Hall" {
			t.Errorf("Nearest(cedar hill) = %+v, %v, want Cedar Hall", c, err)
		}
	})
}

// A record opened lately is a customer named by their address name, archived
// or not; an address name nobody has is left out.
func TestBySlugs(t *testing.T) {
	w := newWorld(t, oneCurrency())
	several(t, w, "Harbor & Pine Dental", "Old Mill Bakery", "Birchwood Books")
	found, err := w.svc.BySlugs(t.Context(), []string{"old-mill-bakery", "nobody", "harbor-pine-dental"})
	if err != nil {
		t.Fatal(err)
	}
	got := names(found)
	slices.Sort(got)
	if want := []string{"Harbor & Pine Dental", "Old Mill Bakery"}; !slices.Equal(got, want) {
		t.Errorf("BySlugs = %q, want %q", got, want)
	}
	none, err := w.svc.BySlugs(t.Context(), nil)
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("BySlugs(nothing) = %v, %v, want an empty list", none, err)
	}
}
