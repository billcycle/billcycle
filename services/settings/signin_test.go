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

package settings

import (
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/password"
)

func TestWhatStaffSignInAllows(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*SignIn)
		setting string // "" when it passes
		says    string
	}{
		{"as first start leaves it", func(*SignIn) {}, "", ""},
		{"the least of each", func(s *SignIn) {
			s.PasswordLength, s.LockTries, s.LockMinutes = 12, 3, 1
			s.ResetLinkLasts, s.IdleAfter, s.SessionLasts = 15*time.Minute, 30*time.Minute, 8*time.Hour
		}, "", ""},
		{"the most of each", func(s *SignIn) {
			s.PasswordLength, s.LockTries, s.LockMinutes = 64, 20, 1440
			s.ResetLinkLasts, s.IdleAfter, s.SessionLasts = time.Hour, 4*time.Hour, 24*time.Hour
		}, "", ""},
		{"common passwords allowed", func(s *SignIn) { s.RefuseCommon = false }, "", ""},
		{"two-step sign-in on", func(s *SignIn) { s.TwoStep = true }, "", ""},
		{"passwords of eleven", func(s *SignIn) { s.PasswordLength = 11 }, "password_length",
			"The least length must be a whole number from 12 to 64."},
		{"passwords of 65", func(s *SignIn) { s.PasswordLength = 65 }, "password_length",
			"The least length must be a whole number from 12 to 64."},
		{"a lock after two", func(s *SignIn) { s.LockTries = 2 }, "lock_tries",
			"The wrong tries before a lock must be a whole number from 3 to 20."},
		{"a lock after 21", func(s *SignIn) { s.LockTries = 21 }, "lock_tries",
			"The wrong tries before a lock must be a whole number from 3 to 20."},
		{"a lock of no time", func(s *SignIn) { s.LockMinutes = 0 }, "lock_minutes",
			"The minutes locked must be a whole number from 1 to 1440."},
		{"a lock of a day and a minute", func(s *SignIn) { s.LockMinutes = 1441 }, "lock_minutes",
			"The minutes locked must be a whole number from 1 to 1440."},
		{"a reset link for a day", func(s *SignIn) { s.ResetLinkLasts = 24 * time.Hour }, "reset_link_lasts",
			"How long reset links last must be one of: 15m, 30m, 1h."},
		{"no time unused", func(s *SignIn) { s.IdleAfter = 0 }, "idle_after",
			"How long a session may go unused must be one of: 30m, 1h, 4h."},
		{"a session of a week", func(s *SignIn) { s.SessionLasts = 7 * 24 * time.Hour }, "session_lasts",
			"The longest a session lasts must be one of: 8h, 12h, 24h."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.SignIn)
			err := check(SectionSignIn, tidy(v))
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting || e.Message != tt.says {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
}

// A first start holds staff to the rules customers are always held to, and
// locks an account as a customer's password is locked: what the sign-in
// pages said before there was a setting. Every one asks for the password
// typed lately, whichever way it changes, and the lengths offered are the
// drawing's.
func TestStaffSignInAsFirstStartLeavesIt(t *testing.T) {
	want := SignIn{
		PasswordLength: 12, RefuseCommon: true, LockTries: 5, LockMinutes: 15,
		ResetLinkLasts: 15 * time.Minute, IdleAfter: time.Hour, SessionLasts: 12 * time.Hour,
	}
	if got := defaults().SignIn; got != want {
		t.Errorf("first start = %+v", got)
	}
	if d := defaults().SignIn; d.PasswordLength != password.Standard.MinLength || d.RefuseCommon != password.Standard.RefuseCommon ||
		d.LockTries != password.StandardLock.Tries || time.Duration(d.LockMinutes)*time.Minute != password.StandardLock.For {
		t.Errorf("first start is not what customers are held to: %+v", d)
	}
	for whole, want := range map[string]string{
		"signin.reset_link_lasts": "15m,30m,1h", "signin.idle_after": "30m,1h,4h", "signin.session_lasts": "8h,12h,24h",
	} {
		if got := strings.Join(choices[whole], ","); got != want {
			t.Errorf("choices for %s = %s, want %s", whole, got, want)
		}
	}

	s := newService(t, openDB(t), Options{})
	for _, change := range []map[string]any{
		{"password_length": 16}, {"refuse_common": false}, {"lock_tries": 3}, {"lock_minutes": 60},
		{"reset_link_lasts": "1h"}, {"two_step": true}, {"idle_after": "30m"}, {"session_lasts": "8h"},
	} {
		_, err := s.Save(t.Context(), edit(SectionSignIn, change))
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeRecentSignInRequired {
			t.Errorf("saving %v without the password typed lately = %v, want it asked for", change, err)
		}
		if _, err := s.Save(t.Context(), recent(edit(SectionSignIn, change))); err != nil {
			t.Errorf("saving %v with the password typed lately: %v", change, err)
		}
	}
	if got, want := s.Current().SignIn, (SignIn{
		PasswordLength: 16, LockTries: 3, LockMinutes: 60,
		ResetLinkLasts: time.Hour, TwoStep: true, IdleAfter: 30 * time.Minute, SessionLasts: 8 * time.Hour,
	}); got != want {
		t.Errorf("saved = %+v, want %+v", got, want)
	}
	for _, name := range []string{
		"password_length", "refuse_common", "lock_tries", "lock_minutes", "reset_link_lasts", "two_step", "idle_after",
		"session_lasts",
	} {
		if !viewOf(t, s, SectionSignIn, name).Recent {
			t.Errorf("%s is not marked as asking for the password", name)
		}
	}
}

// A number is a number, and a length is text such as "15m": sent the other
// way, either is refused before it is checked, naming it.
func TestStaffSignInKinds(t *testing.T) {
	s := newService(t, openDB(t), Options{})
	for _, change := range []map[string]any{
		{"password_length": "16"}, {"lock_minutes": 1.5}, {"idle_after": 60}, {"refuse_common": "off"},
	} {
		_, err := s.Save(t.Context(), recent(edit(SectionSignIn, change)))
		e, ok := apierr.As(err)
		for name := range change {
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != name {
				t.Errorf("saving %v = %v, want %s refused", change, err, name)
			}
		}
	}
}

// Two-step sign-in turned on says who turned it on, and when, for the pages
// beyond Settings that say since when it is on; turned off, back at its
// default, it says nobody did. A name that is no setting has no stamp.
func TestWhoTurnedTwoStepOn(t *testing.T) {
	s := newService(t, openDB(t), Options{})
	if st, ok := s.Stamp("signin.two_step"); ok {
		t.Fatalf("as first start leaves it, Stamp = %+v, want none", st)
	}
	if _, err := s.Save(t.Context(), recent(edit(SectionSignIn, map[string]any{"two_step": true}))); err != nil {
		t.Fatal(err)
	}
	if st, ok := s.Stamp("signin.two_step"); !ok || st.By != sam.Name || !st.At.Equal(at) {
		t.Fatalf("turned on, Stamp = %+v, %v, want %s at %v", st, ok, sam.Name, at)
	}
	if _, err := s.Save(t.Context(), recent(edit(SectionSignIn, map[string]any{"two_step": false}))); err != nil {
		t.Fatal(err)
	}
	if st, ok := s.Stamp("signin.two_step"); ok {
		t.Fatalf("turned off again, Stamp = %+v, want none", st)
	}
	if st, ok := s.Stamp("signin.two_steps"); ok {
		t.Fatalf("Stamp of a setting there is not = %+v", st)
	}
}
