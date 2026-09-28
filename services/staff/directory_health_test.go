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
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// The directory's health is asked at most once a minute, whoever asks: once
// more at once for Check now, and for settings that changed; and, after the
// directory refused the bind account, not for 15 minutes, Check now or not,
// unless the settings changed. While the directory is off nothing is asked.
func TestTheDirectorysHealthIsAskedAtMostOnceAMinute(t *testing.T) {
	server := company(t, nil, nil, nil)
	s, _, c, p := withDirectory(t, server)
	asked := 0
	// ask is what DirectoryHealth says, and whether the directory was asked
	// for it.
	ask := func(fresh bool) (DirectoryHealth, bool) {
		t.Helper()
		h, on := s.DirectoryHealth(t.Context(), fresh)
		if !on {
			t.Fatal("the directory is off")
		}
		now := len(server.Asked())
		defer func() { asked = now }()
		return h, now > asked
	}

	steps := []struct {
		name     string
		before   func()
		fresh    bool
		asks     bool
		answered bool
		next     time.Duration
	}{
		{name: "first", asks: true, answered: true, next: HealthEvery},
		{name: "within the minute", before: func() { c.advance(30 * time.Second) }},
		{name: "Check now", fresh: true, asks: true, answered: true, next: HealthEvery},
		{name: "once the minute is up", before: func() { c.advance(HealthEvery) }, asks: true, answered: true, next: HealthEvery},
		{
			name:   "with the bind account's password changed",
			before: func() { p.set(func(v *settings.SignIn) { v.BindPassword = "not the password" }) },
			asks:   true, next: HealthLeftAlone,
		},
		{name: "a minute after it refused", before: func() { c.advance(2 * HealthEvery) }, fresh: true},
		{name: "15 minutes after", before: func() { c.advance(HealthLeftAlone) }, asks: true, next: HealthLeftAlone},
		{
			name:   "put right",
			before: func() { p.set(func(v *settings.SignIn) { v.BindPassword = dirBindPW }) },
			asks:   true, answered: true, next: HealthEvery,
		},
	}
	var last DirectoryHealth
	for _, step := range steps {
		if step.before != nil {
			step.before()
		}
		h, asks := ask(step.fresh)
		if asks != step.asks {
			t.Fatalf("%s: asked the directory: %v", step.name, asks)
		}
		if !asks {
			if h.AskedAt != last.AskedAt {
				t.Fatalf("%s: the answer was not the last one: %+v", step.name, h)
			}
			continue
		}
		if h.AskedAt != c.now() || h.Next != c.now().Add(step.next) {
			t.Fatalf("%s: asked at %v, next at %v", step.name, h.AskedAt, h.Next)
		}
		if answered := h.Server == server.Address(); answered != step.answered || answered == h.RefusedAccount() {
			t.Fatalf("%s: answered by %q, failed %+v", step.name, h.Server, h.Failed)
		}
		last = h
	}

	p.set(func(v *settings.SignIn) { v.Directory = false })
	if h, on := s.DirectoryHealth(t.Context(), true); on || h.Server != "" || len(server.Asked()) != asked {
		t.Fatalf("off: %+v, %v", h, on)
	}
}

// Saved settings that cannot be used, which no save lets through, are said
// to be so, and asked again a minute later.
func TestTheDirectorysHealthWithSettingsThatCannotWork(t *testing.T) {
	s, _, c, p := withDirectory(t, company(t, nil, nil, nil))
	p.set(func(v *settings.SignIn) { v.DirectoryServers = "dc1" })
	h, on := s.DirectoryHealth(t.Context(), false)
	if !on || h.Unusable == "" || h.Server != "" || h.Next != c.now().Add(HealthEvery) {
		t.Fatalf("health %+v", h)
	}
}

// What the check before a save found is the directory's health for the
// settings saved: the dot beside Staff sign-in says it at once, and the
// directory is not asked again for it.
func TestTheCheckBeforeASaveTellsTheDirectorysHealth(t *testing.T) {
	server := company(t, []dirPerson{farah}, []dirPerson{farah}, nil)
	s, gdb, c, p := withDirectory(t, server)
	addStaff(t, gdb, c, "lee", "Lee Chen", models.RoleAdmin, leePassword)
	on := p.Current().SignIn
	off := on
	off.Directory = false
	local := &Principal{Staff: models.Staff{ID: 1, Name: "Lee Chen", Source: models.SourceLocal, Role: models.RoleAdmin}}
	if _, err := s.CheckSignIn(t.Context(), local, off, on); err != nil {
		t.Fatal(err)
	}
	checked := len(server.Asked())
	h, _ := s.DirectoryHealth(t.Context(), false)
	if h.Server != server.Address() || h.AskedAt != c.now() || len(server.Asked()) != checked {
		t.Fatalf("health %+v, asked %d more", h, len(server.Asked())-checked)
	}
}
