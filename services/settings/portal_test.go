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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
)

// The portal tells staff at an address or nowhere in particular, keeps each of
// its three lengths to those offered, says a notice in at most 300 characters,
// and shows it between two days, the second not before the first. Anything
// else is refused, said in words by what it is called.
func TestWhatThePortalAllows(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Portal)
		setting string // "" when it passes
		says    string
	}{
		{"as first start leaves it", func(*Portal) {}, "", ""},
		{"everything off", func(p *Portal) { *p = Portal{LinkFor: time.Hour, StayFor: 24 * time.Hour, LinksFor: 8760 * time.Hour} }, "", ""},
		{"staff told at an address, in capitals", func(p *Portal) { p.TellStaffAt = " Billing@Fjord.example " }, "", ""},
		{"the shortest lengths", func(p *Portal) {
			p.LinkFor, p.StayFor, p.LinksFor = 10*time.Minute, 24*time.Hour, 30*24*time.Hour
		}, "", ""},
		{"a notice of 300 characters", func(p *Portal) { p.Notice = strings.Repeat("a", 300) }, "", ""},
		{"a notice for one day", func(p *Portal) { p.NoticeFrom, p.NoticeUntil = "2026-12-24", "2026-12-24" }, "", ""},
		{"a notice from a day, until taken down", func(p *Portal) { p.NoticeFrom = "2026-12-20" }, "", ""},
		{"not an address", func(p *Portal) { p.TellStaffAt = "billing" }, "tell_staff_at",
			"The address staff are told at must be an email address, such as billing@example.com."},
		{"an address with a name", func(p *Portal) { p.TellStaffAt = "Billing <billing@example.com>" }, "tell_staff_at",
			"The address staff are told at must be an email address, such as billing@example.com."},
		{"an address too long", func(p *Portal) { p.TellStaffAt = strings.Repeat("a", 250) + "@example.com" },
			"tell_staff_at", "The address staff are told at must be an email address, such as billing@example.com."},
		{"a link for five minutes", func(p *Portal) { p.LinkFor = 5 * time.Minute }, "link_for",
			"How long sign-in links last must be one of: 10m, 15m, 30m, 1h."},
		{"signed in for a year", func(p *Portal) { p.StayFor = 8760 * time.Hour }, "stay_for",
			"How long a device stays signed in must be one of: 24h, 168h, 720h, 2160h."},
		{"links for ever", func(p *Portal) { p.LinksFor = 0 }, "links_for",
			"How long links in emails last must be one of: 720h, 1440h, 2160h, 8760h."},
		{"a notice of 301 characters", func(p *Portal) { p.Notice = strings.Repeat("a", 301) }, "notice",
			"The notice is at most 300 characters."},
		{"a day as words", func(p *Portal) { p.NoticeFrom = "Dec 20" }, "notice_from",
			"The first day the notice is shown must be a day, such as 2026-12-20."},
		{"a day that is not one", func(p *Portal) { p.NoticeUntil = "2027-02-30" }, "notice_until",
			"The last day the notice is shown must be a day, such as 2026-12-20."},
		{"ending before it starts", func(p *Portal) { p.NoticeFrom, p.NoticeUntil = "2027-01-02", "2026-12-20" },
			"notice_until", "The last day the notice is shown cannot be before the first day it is shown."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.Portal)
			v = tidy(v)
			err := check(SectionPortal, v)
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

// A first start lets customers do everything in the portal and invites them,
// tells staff at the billing email, lasts a sign-in link 15 minutes, a device
// 30 days and an emailed link 90, lets them choose a password, pay and approve
// from the link, and shows no notice. What a form sends is kept tidied: the
// address in lower case, the notice one line, the days trimmed. The three
// lengths ask for the password typed lately, whichever way they change.
func TestThePortalAsFirstStartLeavesIt(t *testing.T) {
	want := Portal{
		Pay: true, Approve: true, SaveMethods: true, Autopay: true, CompanyDetails: true, People: true, Cancel: true,
		Invite: true, LinkFor: 15 * time.Minute, Passwords: true, StayFor: 720 * time.Hour,
		LinksFor: 2160 * time.Hour, ApproveFromLink: true, PayFromLink: true,
	}
	if got := defaults().Portal; got != want {
		t.Errorf("first start = %+v", got)
	}
	s := newService(t, openDB(t), Options{})
	saved, err := s.Save(t.Context(), edit(SectionPortal, map[string]any{
		"pay": false, "approve": false, "save_methods": false, "autopay": false, "company_details": false,
		"people": false, "cancel": false, "tell_staff_at": " Billing@Fjord.example ", "invite": false,
		"passwords": false, "approve_from_link": false, "pay_from_link": false,
		"notice": "  Our office is closed\nDecember 24 to January 1.  ", "notice_from": " 2026-12-20 ",
		"notice_until": "2027-01-02",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := saved.Values.Portal, (Portal{
		TellStaffAt: "billing@fjord.example", LinkFor: 15 * time.Minute, StayFor: 720 * time.Hour,
		LinksFor: 2160 * time.Hour, Notice: "Our office is closed December 24 to January 1.", NoticeFrom: "2026-12-20",
		NoticeUntil: "2027-01-02",
	}); got != want || len(saved.Changed) != 15 {
		t.Errorf("saved = %+v, changed %v", got, saved.Changed)
	}
	for whole, want := range map[string]string{
		"portal.link_for": "10m,15m,30m,1h", "portal.stay_for": "24h,168h,720h,2160h",
		"portal.links_for": "720h,1440h,2160h,8760h",
	} {
		if got := strings.Join(choices[whole], ","); got != want {
			t.Errorf("choices for %s = %s, want %s", whole, got, want)
		}
	}
	for _, length := range []map[string]any{{"link_for": "1h"}, {"stay_for": "24h"}, {"links_for": "8760h"}} {
		_, err := s.Save(t.Context(), edit(SectionPortal, length))
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeRecentSignInRequired {
			t.Errorf("saving %v without the password typed lately = %v, want it asked for", length, err)
		}
		e := edit(SectionPortal, length)
		e.Recent = true
		if _, err := s.Save(t.Context(), e); err != nil {
			t.Errorf("saving %v with the password typed lately: %v", length, err)
		}
	}
	if got := s.Current().Portal; got.LinkFor != time.Hour || got.StayFor != 24*time.Hour || got.LinksFor != 8760*time.Hour {
		t.Errorf("lengths saved = %v, %v, %v", got.LinkFor, got.StayFor, got.LinksFor)
	}
}

// A notice shows from the start of its first day to the end of its last,
// where the business is: on the morning of the 20th in New York it is still
// the 19th nowhere that matters, and late on January 2nd it is already the
// 3rd in London. With no days it shows from now until it is taken down; with
// no words it never does.
func TestWhenTheNoticeShows(t *testing.T) {
	ny := func(day string, hour int) time.Time {
		zone, err := time.LoadLocation("America/New_York")
		if err != nil {
			t.Fatal(err)
		}
		d, err := time.ParseInLocation(time.DateOnly, day, zone)
		if err != nil {
			t.Fatal(err)
		}
		return d.Add(time.Duration(hour) * time.Hour).UTC()
	}
	tests := []struct {
		name         string
		notice, from string
		until, zone  string
		now          time.Time
		want         bool
	}{
		{"none written", "", "", "", "America/New_York", ny("2026-12-21", 9), false},
		{"no days", "Closed.", "", "", "America/New_York", ny("2026-12-21", 9), true},
		{"the night before it starts", "Closed.", "2026-12-20", "2027-01-02", "America/New_York", ny("2026-12-19", 23), false},
		{"the first minute of its first day", "Closed.", "2026-12-20", "2027-01-02", "America/New_York", ny("2026-12-20", 0), true},
		{"the last hour of its last day", "Closed.", "2026-12-20", "2027-01-02", "America/New_York", ny("2027-01-02", 23), true},
		{"the day after", "Closed.", "2026-12-20", "2027-01-02", "America/New_York", ny("2027-01-03", 0), false},
		{"from a day, until taken down", "Closed.", "2026-12-20", "", "America/New_York", ny("2027-06-01", 12), true},
		{"until a day, from now", "Closed.", "", "2027-01-02", "America/New_York", ny("2026-12-01", 12), true},
		{"in UTC, past New York's midnight", "Closed.", "", "2027-01-02", "UTC", ny("2027-01-02", 20), false},
		{"a zone that is not one counts as UTC", "Closed.", "", "2027-01-02", "Nowhere/Else", ny("2027-01-02", 20), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			v.General.TimeZone = tt.zone
			v.Portal.Notice, v.Portal.NoticeFrom, v.Portal.NoticeUntil = tt.notice, tt.from, tt.until
			if got := v.Shows(tt.now); got != tt.want {
				t.Errorf("Shows(%s) = %t, want %t", tt.now, got, tt.want)
			}
		})
	}
}

// The notice every customer's page shows is the one saved, by the service's
// clock, while it shows, and nothing before its first day or after its last.
func TestTheNoticeNow(t *testing.T) {
	s := newService(t, openDB(t), Options{})
	if got := s.Notice(); got != "" {
		t.Fatalf("before one is written: %q", got)
	}
	today := at.In(time.UTC).Format(time.DateOnly)
	tomorrow := at.In(time.UTC).AddDate(0, 0, 1).Format(time.DateOnly)
	tests := []struct {
		name, from, until, want string
	}{
		{"with no days", "", "", "Closed for the holidays."},
		{"from today", today, "", "Closed for the holidays."},
		{"from tomorrow", tomorrow, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.Save(t.Context(), edit(SectionPortal, map[string]any{
				"notice": "Closed for the holidays.", "notice_from": tt.from, "notice_until": tt.until,
			})); err != nil {
				t.Fatal(err)
			}
			if got := s.Notice(); got != tt.want {
				t.Errorf("Notice() = %q, want %q", got, tt.want)
			}
		})
	}
}

// A setting sent as the wrong kind is refused before it is checked: a length
// is text such as "15m", not a number of minutes.
func TestAPortalLengthIsText(t *testing.T) {
	s := newService(t, openDB(t), Options{})
	e := edit(SectionPortal, map[string]any{"link_for": 15})
	e.Recent = true
	_, err := s.Save(t.Context(), e)
	var ae *apierr.Error
	if !errors.As(err, &ae) || ae.Code != apierr.CodeValidation || ae.Details["setting"] != "link_for" {
		t.Fatalf("saving minutes as a number = %v, want it refused", err)
	}
}

// Each switch turns off only its own: what it names is refused, naming the
// business and the setting, and every other switch still allows its own. A
// name that is no switch's allows nothing.
func TestEachSwitchTurnsOffItsOwn(t *testing.T) {
	all := []Switch{SwitchPay, SwitchApprove, SwitchSaveMethods, SwitchAutopay, SwitchCompanyDetails, SwitchPeople,
		SwitchCancel, SwitchPasswords, SwitchApproveFromLink, SwitchPayFromLink}
	for _, sw := range all {
		t.Run(string(sw), func(t *testing.T) {
			v := defaults()
			v.General.BusinessName = "Fjord Works"
			if err := v.TurnedOff(sw); err != nil {
				t.Fatalf("on, it is refused: %v", err)
			}
			s := newService(t, openDB(t), Options{})
			saved, err := s.Save(t.Context(), edit(SectionPortal, map[string]any{string(sw): false}))
			if err != nil {
				t.Fatal(err)
			}
			v = saved.Values
			v.General.BusinessName = "Fjord Works"
			says := "Fjord Works has turned this off in the portal."
			if sw == SwitchApproveFromLink || sw == SwitchPayFromLink {
				says = "Fjord Works has turned this off for links in emails."
			}
			e, ok := apierr.As(v.TurnedOff(sw))
			if !ok || e.Code != apierr.CodeTurnedOff || e.Message != says || e.Details["setting"] != string(sw) {
				t.Fatalf("off, it is answered %v", e)
			}
			for _, other := range all {
				if other != sw && !v.Portal.Allows(other) {
					t.Errorf("turning %s off turned %s off too", sw, other)
				}
			}
		})
	}
	if defaults().Portal.Allows("notice") {
		t.Error("a name that is no switch's allows something")
	}
	v := defaults()
	v.Portal.Pay, v.Portal.PayFromLink = false, false
	for sw, want := range map[Switch]string{
		SwitchPay: "This is turned off in the portal.", SwitchPayFromLink: "This is turned off for links in emails.",
	} {
		if e, ok := apierr.As(v.TurnedOff(sw)); !ok || e.Message != want {
			t.Errorf("before the business has a name, %s is answered %v", sw, e)
		}
	}
}
