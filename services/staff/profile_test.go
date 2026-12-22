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
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

func TestUpdateProfile(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	p := &in.Principal

	got, err := s.UpdateProfile(t.Context(), p, Profile{Name: "  Lee Chen-Park ", Email: "lee@harborpine.example"})
	if err != nil || got.Name != "Lee Chen-Park" || got.Email != "lee@harborpine.example" || got.Username != "lchen" {
		t.Fatalf("UpdateProfile = %+v, %v", got, err)
	}
	if a := reload(t, gdb, lee.ID); a.Name != "Lee Chen-Park" || a.Email != "lee@harborpine.example" {
		t.Fatalf("row %+v", a)
	}
	trail := actions(t, gdb)
	last := trail[len(trail)-1]
	changes, _ := details(t, last)["changes"].([]any)
	if last.Action != ActionProfileChanged || last.ActorName != "Lee Chen" || len(changes) != 2 {
		t.Fatalf("trail ends %+v", last)
	}

	// Nothing changed is nothing recorded.
	if _, err := s.UpdateProfile(t.Context(), p, Profile{Name: "Lee Chen-Park", Email: "lee@harborpine.example"}); err != nil {
		t.Fatal(err)
	}
	if again := actions(t, gdb); len(again) != len(trail) {
		t.Fatalf("%d entries, want %d", len(again), len(trail))
	}
}

// Where password resets go is changed by somebody who typed the password
// lately, and by nobody else at a session left open: until it is typed again
// neither the address nor the name sent with it changes. A name on its own
// asks for nothing.
func TestAnotherEmailAddressNeedsThePasswordTypedLately(t *testing.T) {
	const old, another = "lchen@harborpine.example", "lee@harborpine.example"
	tests := []struct {
		name string
		// since is how long ago the password was typed.
		since time.Duration
		in    Profile
		want  apierr.Code
	}{
		{"another address, the password typed just now", 0, Profile{Name: "Lee Chen", Email: another}, ""},
		{"another address, in its last second", RecentWindow - time.Second, Profile{Name: "Lee Chen", Email: another}, ""},
		{"another address, sixteen minutes on", 16 * time.Minute, Profile{Name: "Lee Chen", Email: another}, apierr.CodeRecentSignInRequired},
		{"both, sixteen minutes on", 16 * time.Minute, Profile{Name: "Lee Chen-Park", Email: another}, apierr.CodeRecentSignInRequired},
		{"the name alone, sixteen minutes on", 16 * time.Minute, Profile{Name: "Lee Chen-Park", Email: old}, ""},
		{"nothing, sixteen minutes on", 16 * time.Minute, Profile{Name: "Lee Chen", Email: old}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			if lee.Email != old {
				t.Fatalf("the address before is %s, want %s", lee.Email, old)
			}
			in := signIn(t, s, "lchen", leePassword, laptop)
			c.advance(tt.since)
			before := footprint(t, gdb, lee.ID)

			got, err := s.UpdateProfile(t.Context(), &in.Principal, tt.in)
			if tt.want == "" {
				if err != nil || got.Name != tt.in.Name || got.Email != tt.in.Email {
					t.Fatalf("UpdateProfile = %+v, %v; want %+v", got, err, tt.in)
				}
				return
			}
			wantCode(t, err, tt.want)
			unchanged(t, gdb, lee.ID, before)

			// Typed again, the same change is made.
			confirmed, err := s.ConfirmPassword(t.Context(), &in.Principal, leePassword, laptop)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := s.UpdateProfile(t.Context(), confirmed, tt.in); err != nil || got.Email != another {
				t.Fatalf("UpdateProfile once the password is typed = %+v, %v", got, err)
			}
		})
	}
}

// The zone somebody sees times in is the business's, kept as "", until they
// choose another, and again once they choose the business's. A change that
// says nothing of it leaves it as it is, and one to what it is already is no
// change; any other is on the trail with what it was before.
func TestChoosingTheTimeZoneToSeeTimesIn(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	if got := reload(t, gdb, lee.ID).TimeZone; got != "" {
		t.Fatalf("a new account sees times in %q, want the business's", got)
	}

	tests := []struct {
		name    string
		zone    *string
		want    string
		changed bool
	}{
		{"nothing said of it", nil, "", false},
		{"the business's, as it is", ptr(""), "", false},
		{"Central", ptr("America/Chicago"), "America/Chicago", true},
		{"nothing said of it once one is chosen", nil, "America/Chicago", false},
		{"the one it is", ptr("America/Chicago"), "America/Chicago", false},
		{"another, with a space after its name", ptr("Asia/Kolkata "), "Asia/Kolkata", true},
		{"the business's again", ptr(""), "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c.advance(time.Minute)
			was, trail, before := reload(t, gdb, lee.ID), actions(t, gdb), footprint(t, gdb, lee.ID)
			got, err := s.UpdateProfile(t.Context(), &in.Principal, Profile{Name: was.Name, Email: was.Email, TimeZone: tt.zone})
			if err != nil || got.TimeZone != tt.want {
				t.Fatalf("UpdateProfile = %+v, %v; want times in %q", got, err, tt.want)
			}
			if !tt.changed {
				unchanged(t, gdb, lee.ID, before)
				return
			}
			if a := reload(t, gdb, lee.ID); a.TimeZone != tt.want || !a.UpdatedAt.Equal(c.now()) || !got.UpdatedAt.Equal(c.now()) {
				t.Fatalf("kept %q at %s", a.TimeZone, a.UpdatedAt)
			}
			again := actions(t, gdb)
			if len(again) != len(trail)+1 {
				t.Fatalf("%d entries, want one more than %d", len(again), len(trail))
			}
			last := again[len(again)-1]
			want := []any{map[string]any{"field": "time_zone", "before": was.TimeZone, "after": tt.want}}
			if last.Action != ActionProfileChanged || !reflect.DeepEqual(details(t, last)["changes"], want) {
				t.Fatalf("the trail ends %+v, want %v", last, want)
			}
		})
	}

	// Changed with the name, it is one entry, which says both.
	if _, err := s.UpdateProfile(t.Context(), &in.Principal, Profile{
		Name: "Lee Chen-Park", Email: "lchen@harborpine.example", TimeZone: ptr("Europe/London"),
	}); err != nil {
		t.Fatal(err)
	}
	trail := actions(t, gdb)
	want := []any{
		map[string]any{"field": "name", "before": "Lee Chen", "after": "Lee Chen-Park"},
		map[string]any{"field": "time_zone", "before": "", "after": "Europe/London"},
	}
	if got := details(t, trail[len(trail)-1])["changes"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("the trail ends with %v, want %v", got, want)
	}
}

// Somebody chooses the language they read admin in, and its emails to them,
// as they choose their time zone: nothing said of it changes nothing, and it
// can be given up again for their browser's.
func TestChoosingTheLanguageToReadAdminIn(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	if got := reload(t, gdb, lee.ID).Language; got != "" {
		t.Fatalf("a new account reads admin in %q, want none chosen", got)
	}

	tests := []struct {
		name     string
		language *string
		want     string
		changed  bool
	}{
		{"nothing said of it", nil, "", false},
		{"none chosen, as it is", ptr(""), "", false},
		{"German", ptr("de"), "de", true},
		{"nothing said of it once one is chosen", nil, "de", false},
		{"the one it is", ptr("de"), "de", false},
		{"another, with a space after it", ptr("pt-BR "), "pt-BR", true},
		{"their browser's again", ptr(""), "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c.advance(time.Minute)
			was, trail, before := reload(t, gdb, lee.ID), actions(t, gdb), footprint(t, gdb, lee.ID)
			got, err := s.UpdateProfile(t.Context(), &in.Principal, Profile{Name: was.Name, Email: was.Email, Language: tt.language})
			if err != nil || got.Language != tt.want {
				t.Fatalf("UpdateProfile = %+v, %v; want admin in %q", got, err, tt.want)
			}
			if !tt.changed {
				unchanged(t, gdb, lee.ID, before)
				return
			}
			if a := reload(t, gdb, lee.ID); a.Language != tt.want || !a.UpdatedAt.Equal(c.now()) {
				t.Fatalf("kept %q at %s", a.Language, a.UpdatedAt)
			}
			again := actions(t, gdb)
			if len(again) != len(trail)+1 {
				t.Fatalf("%d entries, want one more than %d", len(again), len(trail))
			}
			want := []any{map[string]any{"field": "language", "before": was.Language, "after": tt.want}}
			if last := again[len(again)-1]; last.Action != ActionProfileChanged || !reflect.DeepEqual(details(t, last)["changes"], want) {
				t.Fatalf("the trail ends %+v, want %v", last, want)
			}
		})
	}
}

func TestProfilesThatAreRefused(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	before := footprint(t, gdb, in.Staff.ID)
	seenIn := func(zone string) Profile {
		return Profile{Name: "Lee Chen", Email: "lchen@harborpine.example", TimeZone: &zone}
	}
	readIn := func(language string) Profile {
		return Profile{Name: "Lee Chen", Email: "lchen@harborpine.example", Language: &language}
	}

	tests := []struct {
		name  string
		in    Profile
		field string
	}{
		{"no name", Profile{Name: "  ", Email: "lee@harborpine.example"}, "name"},
		{"a name too long", Profile{Name: strings.Repeat("L", 256), Email: "lee@harborpine.example"}, "name"},
		{"no email", Profile{Name: "Lee Chen", Email: ""}, "email"},
		{"not an address", Profile{Name: "Lee Chen", Email: "lee at harborpine"}, "email"},
		{"a name and an address", Profile{Name: "Lee Chen", Email: "Lee <lee@harborpine.example>"}, "email"},
		{"no domain to speak of", Profile{Name: "Lee Chen", Email: "lee@localhost"}, "email"},
		{"two addresses", Profile{Name: "Lee Chen", Email: "lee@harborpine.example, sam@harborpine.example"}, "email"},
		// 255 bytes: one more than an address can have and still be delivered
		// to, which is all the outbox will send to.
		{"an address too long to deliver to", Profile{Name: "Lee Chen", Email: strings.Repeat("l", 64) + "@" + strings.Repeat("h", 186) + ".com"}, "email"},
		{"a time zone nobody keeps", seenIn("Mars/Olympus_Mons"), "time_zone"},
		{"a time zone by its everyday name", seenIn("Central"), "time_zone"},
		{"the server's own time zone", seenIn("Local"), "time_zone"},
		{"a file for a time zone", seenIn("../../etc/passwd"), "time_zone"},
		{"a language BillCycle does not write in", readIn("sv"), "language"},
		{"a language by its name", readIn("German"), "language"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.UpdateProfile(t.Context(), &in.Principal, tt.in)
			if codeOf(err) != apierr.CodeValidation || detail(err, "field") != tt.field {
				t.Fatalf("UpdateProfile = %v, want a problem with %s", err, tt.field)
			}
			unchanged(t, gdb, in.Staff.ID, before)
		})
	}
}

// A profile that cannot be saved, at whichever step, is left as it was, and
// nothing is recorded of it.
func TestAProfileThatCannotBeSaved(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		{"reading the account", "read the account", testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
		{"saving the profile", "save the profile", testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
		{"recording it", "record " + ActionProfileChanged, testsupport.Fault{Op: testsupport.Create, Table: "activity"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			in := signIn(t, s, "lchen", leePassword, laptop)
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.UpdateProfile(t.Context(), &in.Principal, Profile{
					Name: "Lee Chen-Park", Email: "lee@harborpine.example", TimeZone: ptr("America/Chicago"),
				})
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("UpdateProfile = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// The emails to staff are each on until somebody turns them off for
// themselves, which the trail is not told of; turning them to what they
// are already changes nothing.
func TestNotices(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	if got := NoticesOf(lee); got != (Notices{Quotes: true, Autopay: true}) {
		t.Fatalf("a new account gets %+v, want both", got)
	}
	trail := actions(t, gdb)

	tests := []struct {
		name string
		in   Notices
	}{
		{"the quotes' off", Notices{Autopay: true}},
		{"both off", Notices{}},
		{"autopay's back on", Notices{Autopay: true}},
		{"both on", Notices{Quotes: true, Autopay: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c.advance(time.Minute)
			got, err := s.SetNotices(t.Context(), &in.Principal, tt.in)
			if err != nil || NoticesOf(got) != tt.in {
				t.Fatalf("SetNotices = %+v, %v", got, err)
			}
			if a := reload(t, gdb, lee.ID); NoticesOf(&a) != tt.in || !a.UpdatedAt.Equal(c.now()) {
				t.Fatalf("kept %+v at %s", NoticesOf(&a), a.UpdatedAt)
			}
		})
	}
	if again := actions(t, gdb); len(again) != len(trail) {
		t.Fatalf("%d entries, want the %d there were", len(again), len(trail))
	}

	before := footprint(t, gdb, lee.ID)
	c.advance(time.Minute)
	if got, err := s.SetNotices(t.Context(), &in.Principal, Notices{Quotes: true, Autopay: true}); err != nil ||
		got.Username != "lchen" {
		t.Fatalf("SetNotices = %+v, %v", got, err)
	}
	unchanged(t, gdb, lee.ID, before)
}

func TestNoticesThatCannotBeSaved(t *testing.T) {
	steps := []struct {
		name, said string
		fault      testsupport.Fault
	}{
		{"reading the account", "read the account", testsupport.Fault{Op: testsupport.Query, Table: "staff"}},
		{"saving them", "save the notices", testsupport.Fault{Op: testsupport.Update, Table: "staff"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			in := signIn(t, s, "lchen", leePassword, laptop)
			c.advance(time.Minute)
			before := footprint(t, gdb, lee.ID)

			err := whileFailing(t, gdb, tt.fault, func() error {
				_, err := s.SetNotices(t.Context(), &in.Principal, Notices{})
				return err
			})
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("SetNotices = %v, want the failure to %s", err, tt.said)
			}
			unchanged(t, gdb, lee.ID, before)
		})
	}
}

// The longest address that can be delivered to, 254 bytes, is taken as it is.
func TestTheLongestAddressThatCanBeDeliveredTo(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	in := signIn(t, s, "lchen", leePassword, laptop)
	email := strings.Repeat("l", 64) + "@" + strings.Repeat("h", 185) + ".com"
	if len(email) != models.MaxToAddress {
		t.Fatalf("the address is %d bytes, want %d", len(email), models.MaxToAddress)
	}
	got, err := s.UpdateProfile(t.Context(), &in.Principal, Profile{Name: "Lee Chen", Email: email})
	if err != nil || got.Email != email {
		t.Fatalf("UpdateProfile = %+v, %v; want the address kept", got, err)
	}
}
