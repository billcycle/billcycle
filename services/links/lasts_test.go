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

package links_test

import (
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/settings"
)

// lasting is Settings › Customer portal with links in emails lasting for.
type lasting struct{ v settings.Values }

func (l *lasting) Current() settings.Values { return l.v }

func lastingFor(d time.Duration) *lasting {
	v := settings.FromConfig(config.Config{})
	v.Portal.LinksFor = d
	return &lasting{v: v}
}

// A link opens its document for as long as the settings say links in emails
// last, from when it was made. Shortened, the setting stops at once the
// links it no longer covers, which then say they stopped when it says;
// lengthened, it applies to the links made after, each keeping the end it was
// made with. Revoked, a link stops when it was revoked, sooner than either.
func TestALinkLastsAsTheSettingsSay(t *testing.T) {
	_, gdb, clock := newLinks(t, 1)
	ctx := t.Context()
	rules := lastingFor(30 * 24 * time.Hour)
	svc := links.New(gdb, mustSecrets(t, 1), site, clock.clock, rules)
	made := clock.now
	month, err := svc.Make(ctx, gdb, models.LinkQuote, 3, "billing@harborpine.example", "")
	if err != nil {
		t.Fatal(err)
	}
	if !month.ExpiresAt.Equal(made.Add(30*24*time.Hour)) || svc.Lasts() != 30*24*time.Hour {
		t.Fatalf("made on a month's setting %+v", month)
	}

	// Lengthened to a year: the month-old link keeps its month, and a new
	// one is made for the year.
	rules.v.Portal.LinksFor = 365 * 24 * time.Hour
	year, err := svc.Make(ctx, gdb, models.LinkQuote, 3, "billing@harborpine.example", "")
	if err != nil {
		t.Fatal(err)
	}
	clock.now = made.Add(31 * 24 * time.Hour)
	if svc.Opens(month) || !svc.Stops(month).Equal(month.ExpiresAt) || !svc.Opens(year) {
		t.Fatalf("a month on, on a year's setting: the month's opens %v, the year's %v", svc.Opens(month), svc.Opens(year))
	}

	// Shortened to two months: the year's link stops two months after it was
	// made, and says so.
	rules.v.Portal.LinksFor = 60 * 24 * time.Hour
	clock.now = made.Add(61 * 24 * time.Hour)
	if svc.Opens(year) || !svc.Stops(year).Equal(year.CreatedAt.Add(60*24*time.Hour)) {
		t.Fatalf("on two months' setting the year's link stops %v, opens %v", svc.Stops(year), svc.Opens(year))
	}

	// Revoked, it stopped then.
	revoked := made.Add(24 * time.Hour)
	year.RevokedAt = &revoked
	if !svc.Stops(year).Equal(revoked) {
		t.Fatalf("revoked, it stops %v, want %v", svc.Stops(year), revoked)
	}
}
