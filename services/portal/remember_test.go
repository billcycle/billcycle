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
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/settings"
)

// A device stays signed in for long only when the person ticks it as their
// own: a link they asked for with the tick, or a password typed with it,
// starts a session that lasts as long as the settings keep a device signed
// in, thirty days at first, with a cookie that lasts as long. Without it, a
// session lasts twelve hours from its last use, with a cookie that ends with
// the browser. A link nobody asked for on the sign-in page, an invitation or
// one staff sent, never keeps anybody signed in.
func TestADeviceIsKeptSignedInOnlyWhenAsked(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	s := newService(gdb, c, box)
	hp := harbor(t, gdb, c)

	kept := askAndKeep(t, s, box, "office@harborpine.example", laptop)
	if links := linksOf(t, gdb, hp.ID); !links[len(links)-1].Remember {
		t.Fatalf("the link asked for with the tick %+v", links[len(links)-1])
	}
	if !kept.Session.Remember || !kept.Session.ExpiresAt.Equal(c.now().Add(thirtyDays)) ||
		s.CookieFor(&kept.Session) != thirtyDays {
		t.Fatalf("kept signed in %+v, its cookie for %v", kept.Session, s.CookieFor(&kept.Session))
	}
	once := askAndSignIn(t, s, box, "office@harborpine.example", phone)
	if once.Session.Remember || !once.Session.ExpiresAt.Equal(c.now().Add(unremembered)) || s.CookieFor(&once.Session) != 0 {
		t.Fatalf("not kept %+v, its cookie for %v", once.Session, s.CookieFor(&once.Session))
	}

	// Used now and then, the session nobody kept goes on; left twelve hours,
	// it ends, and the kept one does not.
	c.advance(unremembered - time.Second)
	p, err := s.Authenticate(t.Context(), once.Token)
	if err != nil || !p.Renewed || !p.Session.ExpiresAt.Equal(c.now().Add(unremembered)) {
		t.Fatalf("used within twelve hours = %+v, %v", p, err)
	}
	c.advance(unremembered)
	if _, err := s.Authenticate(t.Context(), once.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("twelve hours unused = %v", err)
	}
	if p, err := s.Authenticate(t.Context(), kept.Token); err != nil || !p.Session.ExpiresAt.Equal(c.now().Add(thirtyDays)) {
		t.Fatalf("the kept one = %+v, %v", p, err)
	}

	// A password typed with the tick keeps the device signed in; without it,
	// not.
	choosePassword(t, gdb, c, hp, danaPassword)
	for _, tt := range []struct {
		remember bool
		lasts    time.Duration
	}{{true, thirtyDays}, {false, unremembered}} {
		in, err := s.SignInWithPassword(t.Context(), "office@harborpine.example", danaPassword, tt.remember, laptop)
		if err != nil || in.Session.Remember != tt.remember || !in.Session.ExpiresAt.Equal(c.now().Add(tt.lasts)) {
			t.Fatalf("with a password, ticked %v = %+v, %v", tt.remember, in, err)
		}
	}

	// Neither an invitation nor a link staff sent is kept.
	for name, send := range map[string]func() error{
		"an invitation": func() error {
			return gdb.Transaction(func(tx *gorm.DB) error { return s.Invite(t.Context(), tx, sam, hp, c.now()) })
		},
		"a link staff sent": func() error {
			_, err := s.SendLink(t.Context(), sam, hp.Slug, kept.Person.ID)
			return err
		},
	} {
		if err := send(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_, token := box.last(t)
		in, err := s.SignInWithLink(t.Context(), token, laptop)
		if err != nil || in.Session.Remember || !in.Session.ExpiresAt.Equal(c.now().Add(unremembered)) {
			t.Fatalf("signed in with %s = %+v, %v", name, in, err)
		}
	}
}

// How long a device stays signed in follows the settings as they are when
// it is used. Shortened, it ends at once the sessions it no longer covers,
// which are no longer listed among the places the person is signed in, nor
// counted when they sign out everywhere else, and the cookie is written for
// the shorter time. Lengthened, it applies to each session from its next
// use: until then a session ends when it would have.
func TestStayingSignedInFollowsTheSettings(t *testing.T) {
	gdb, c, box := openDB(t), newClock(), &postbox{}
	r := newRules()
	s := newServiceWith(gdb, c, box, r)
	harbor(t, gdb, c)
	first := askAndKeep(t, s, box, "office@harborpine.example", laptop)
	askAndKeep(t, s, box, "office@harborpine.example", phone)

	c.advance(2 * 24 * time.Hour)
	r.set(func(p *settings.Portal) { p.StayFor = 24 * time.Hour })
	fresh := askAndKeep(t, s, box, "office@harborpine.example", laptop)
	if !fresh.Session.ExpiresAt.Equal(c.now().Add(24*time.Hour)) || s.CookieFor(&fresh.Session) != 24*time.Hour {
		t.Fatalf("a session started on a day's setting %+v, its cookie for %v", fresh.Session, s.CookieFor(&fresh.Session))
	}
	signing, err := s.SigningIn(t.Context(), &fresh.Principal)
	if err != nil || len(signing.Sessions) != 1 || signing.Sessions[0].ID != fresh.Session.ID {
		t.Fatalf("signed in at %+v, %v; want only the fresh one", signing, err)
	}
	if n, err := s.EndOthers(t.Context(), &fresh.Principal); err != nil || n != 0 {
		t.Fatalf("signing out elsewhere ended %d, %v; want none counted", n, err)
	}
	if _, err := s.Authenticate(t.Context(), first.Token); codeOf(err) != apierr.CodeUnauthorized {
		t.Fatalf("used two days on, a day's setting = %v", err)
	}

	r.set(func(p *settings.Portal) { p.StayFor = 90 * 24 * time.Hour })
	c.advance(23 * time.Hour)
	p, err := s.Authenticate(t.Context(), fresh.Token)
	if err != nil || !p.Session.ExpiresAt.Equal(c.now().Add(90*24*time.Hour)) || s.CookieFor(&p.Session) != 90*24*time.Hour {
		t.Fatalf("used within the day, on ninety days' = %+v, %v", p, err)
	}
	c.advance(60 * 24 * time.Hour)
	if _, err := s.Authenticate(t.Context(), fresh.Token); err != nil {
		t.Fatalf("used sixty days on, on ninety days' = %v", err)
	}
	// A session nobody kept is not covered by the setting at all.
	once := askAndSignIn(t, s, box, "office@harborpine.example", phone)
	if !once.Session.ExpiresAt.Equal(c.now().Add(unremembered)) {
		t.Fatalf("not kept, on ninety days' %+v", once.Session)
	}
}
