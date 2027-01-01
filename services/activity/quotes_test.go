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

package activity_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/quotes"
)

// An entry about a quote leads to it by its number, with where it stands,
// and to nothing once the draft is thrown away; it is in the quotes' area.
func TestListLeadsToTheQuote(t *testing.T) {
	tr := newTrail(t)
	q := models.Quote{
		CustomerID: tr.harbor.ID, Number: "QUO-2026-0093", Status: models.QuoteDraft, Title: "Second office",
		IssuedOn: "2026-12-02", ValidUntil: "2027-01-01", Currency: "USD", PreparedByID: tr.sam.ID, Total: 15000,
		CreatedBy: "Sam Ortiz", CreatedAt: day, UpdatedAt: day,
	}
	if err := tr.db.Create(&q).Error; err != nil {
		t.Fatal(err)
	}
	sam := audit.Staff(tr.sam.ID, tr.sam.Name)
	for i, about := range []audit.Subject{audit.Quote(q.ID, tr.harbor.ID), audit.Quote(9999, tr.harbor.ID)} {
		if err := audit.Record(t.Context(), tr.db, day.AddDate(0, 0, 10+i), audit.Event{
			Actor: sam, Action: quotes.ActionDraftMade, Details: map[string]any{"number": "QUO-2026-0093"},
			About: about,
		}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _, err := tr.svc.List(t.Context(), activity.ListOptions{Area: activity.AreaQuotes, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, fmt.Sprintf("%q %q %s", e.QuoteNumber, e.QuoteStatus, e.CustomerSlug))
	}
	want := []string{`"" "" harbor-pine-dental`, `"QUO-2026-0093" "draft" harbor-pine-dental`}
	if !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
	if got := activity.AreaOf(quotes.ActionDraftDeleted); got != activity.AreaQuotes {
		t.Errorf("AreaOf(%q) = %q, want the quotes'", quotes.ActionDraftDeleted, got)
	}
}
