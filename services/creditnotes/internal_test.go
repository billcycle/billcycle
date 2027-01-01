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

package creditnotes

import (
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// zoned are settings naming the time zone tz.
type zoned string

func (z zoned) Current() settings.Values {
	return settings.Values{General: settings.General{TimeZone: string(z)}}
}

// A credit note is dated by the day where the business is, or in UTC when
// Settings names no zone this server knows; the server's own clock is the
// one used unless a test gives another.
func TestToday(t *testing.T) {
	late := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	clock := func() time.Time { return late }
	tests := []struct{ zone, want string }{
		{"America/New_York", "2026-12-08"},
		{"Nowhere/Atlantis", "2026-12-09"},
	}
	for _, tt := range tests {
		s := New(nil, zoned(tt.zone), Needs{}, Options{Now: clock}, testsupport.Logger())
		if got := s.Today(); got != tt.want {
			t.Errorf("Today in %s = %s, want %s", tt.zone, got, tt.want)
		}
	}
	if got := New(nil, zoned("UTC"), Needs{}, Options{}, testsupport.Logger()).Today(); len(got) != len(time.DateOnly) {
		t.Errorf("Today by the server's clock = %q", got)
	}
}

// An invoice with no number, a draft, which no credit note is ever for, has
// none to name.
func TestNumberOfADraft(t *testing.T) {
	if got := numberOf(models.Invoice{}); got != "" {
		t.Errorf("numberOf a draft = %q", got)
	}
}
