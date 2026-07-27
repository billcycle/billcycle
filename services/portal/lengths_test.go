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

package portal

import (
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// A sign-in link works for as long as the settings say, from when it was
// made, and its email says so. Shortened, the setting stops at once the
// links it no longer covers, whose page says how long a link works now;
// lengthened, it applies to the links made after. An invitation keeps its
// week whatever the setting, and a link to turn autopay on works as long as
// a sign-in link.
func TestSignInLinksLastAsTheSettingsSay(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	r := newRules()
	s := newServiceWith(gdb, c, box, r)
	hp := harbor(t, gdb, c)

	r.set(func(p *settings.Portal) { p.LinkFor = time.Hour })
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
		t.Fatal(err)
	}
	m, hour := box.last(t)
	if s.LinkFor() != time.Hour || m.Params["minutes"] != 60 || m.Expires == nil || !m.Expires.Equal(c.now().Add(time.Hour)) {
		t.Fatalf("asked on an hour's setting: %+v", m)
	}

	// Shortened to ten minutes, the hour's link asked for twenty minutes ago
	// has run out, and says a link works for ten.
	c.advance(20 * time.Minute)
	r.set(func(p *settings.Portal) { p.LinkFor = 10 * time.Minute })
	_, err := s.SignInWithLink(t.Context(), hour, laptop)
	if codeOf(err) != apierr.CodeSignInLinkExpired || !strings.Contains(err.Error(), "within 10 minutes") {
		t.Fatalf("an hour's link on ten minutes' setting = %v", err)
	}

	// Lengthened to half an hour, a link made on ten minutes' keeps its ten.
	if err := s.AskLink(t.Context(), "office@harborpine.example", false, laptop); err != nil {
		t.Fatal(err)
	}
	_, ten := box.last(t)
	r.set(func(p *settings.Portal) { p.LinkFor = 30 * time.Minute })
	c.advance(15 * time.Minute)
	if _, err := s.SignInWithLink(t.Context(), ten, laptop); codeOf(err) != apierr.CodeSignInLinkExpired {
		t.Fatalf("ten minutes' link a quarter of an hour on = %v", err)
	}

	// An invitation keeps its week, even on ten minutes' setting.
	r.set(func(p *settings.Portal) { p.LinkFor = 10 * time.Minute })
	if err := gdb.Transaction(func(tx *gorm.DB) error { return s.Invite(t.Context(), tx, sam, hp, c.now()) }); err != nil {
		t.Fatal(err)
	}
	m, invitation := box.last(t)
	if m.Params["days"] != 7 {
		t.Fatalf("the invitation says %v days", m.Params["days"])
	}
	c.advance(3 * 24 * time.Hour)
	if _, err := s.SignInWithLink(t.Context(), invitation, laptop); err != nil {
		t.Fatalf("an invitation three days on = %v", err)
	}

	// A link to turn autopay on works as long as a sign-in link.
	sub := subscribe(t, gdb, c, hp, "Website care", models.SubscriptionActive)
	if _, err := s.SendAutopayLink(t.Context(), sam, hp.Slug, sub.ID); err != nil {
		t.Fatal(err)
	}
	if m, _ := box.last(t); m.Params["minutes"] != 10 || !m.Expires.Equal(c.now().Add(10*time.Minute)) {
		t.Fatalf("the autopay link %+v", m)
	}
	if links := linksOf(t, gdb, hp.ID); links[len(links)-1].Purpose != models.SignInAutopay {
		t.Fatalf("links %+v", links)
	}
}
