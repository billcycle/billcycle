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
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/jobs"
)

// Each worker that runs once a day does at the time Settings › Server sets,
// and until it is set, or while it is not known, at the time it has always
// run at. A worker that does not run once a day has none.
func TestDailyTime(t *testing.T) {
	set := Server{
		SubscriptionsAt: "00:00", MilestonesAt: "00:30", AutopayAt: "01:00", RemindersAt: "08:30",
		DomainCheckAt: "05:00", CardExpiryAt: "23:30",
	}
	for _, tt := range []struct{ worker, byDefault, set string }{
		{jobs.Subscriptions, "06:00", "00:00"},
		{jobs.Milestones, "06:00", "00:30"},
		{jobs.Autopay, "07:00", "01:00"},
		{jobs.Reminders, "07:00", "08:30"},
		{jobs.DomainCheck, "06:00", "05:00"},
		{jobs.CardExpiry, "09:00", "23:30"},
		{jobs.Mail, "", ""},
	} {
		for name, got := range map[string]string{
			"by default": defaults().Server.DailyTime(tt.worker), "not known": (Server{}).DailyTime(tt.worker),
		} {
			if got != tt.byDefault {
				t.Errorf("%s runs at %q %s, want %q", tt.worker, got, name, tt.byDefault)
			}
		}
		if got := set.DailyTime(tt.worker); got != tt.set {
			t.Errorf("%s set to %q runs at %q", tt.worker, tt.set, got)
		}
	}
}

// A day's run comes at its time where the business is, and is the last to
// have come from then until the next day's: at midnight as the day begins,
// and at half past eleven just before it ends. A time the clocks skip as they
// go forward is an hour from it, and still that day's.
func TestTheDayARunIsFor(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	at := func(clock string) time.Time {
		got, err := time.ParseInLocation("2006-01-02 15:04:05", clock, newYork)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, tt := range []struct {
		name, set, now, run, through string
	}{
		{"before six", "06:00", "2027-01-01 05:59:59", "2027-01-01 06:00:00", "2026-12-31"},
		{"at six", "06:00", "2027-01-01 06:00:00", "2027-01-01 06:00:00", "2027-01-01"},
		{"at midnight", "00:00", "2027-01-01 00:00:00", "2027-01-01 00:00:00", "2027-01-01"},
		{"just before midnight", "00:00", "2026-12-31 23:59:59", "2026-12-31 00:00:00", "2026-12-31"},
		{"before the last time of the day", "23:30", "2027-01-01 23:29:00", "2027-01-01 23:30:00", "2026-12-31"},
		{"at the last time of the day", "23:30", "2027-01-01 23:30:00", "2027-01-01 23:30:00", "2027-01-01"},
		{"before a time the clocks skip", "02:30", "2027-03-14 01:00:00", "2027-03-14 01:30:00", "2027-03-13"},
		{"after a time the clocks skip", "02:30", "2027-03-14 04:00:00", "2027-03-14 01:30:00", "2027-03-14"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Server{SubscriptionsAt: tt.set}
			if got := s.RunAt(jobs.Subscriptions, at(tt.now)); !got.Equal(at(tt.run)) {
				t.Errorf("the day's run is at %v, want %v", got, at(tt.run))
			}
			if got := s.RunsThrough(jobs.Subscriptions, at(tt.now)); got != tt.through {
				t.Errorf("runs have come through %s, want %s", got, tt.through)
			}
		})
	}
}

// A worker may run at any half hour of the day, and at no other time: what is
// not one is refused, naming the setting. Spaces around one are not kept.
func TestTheTimesAWorkerMayRunAt(t *testing.T) {
	if len(RunTimes) != 48 || RunTimes[0] != "00:00" || RunTimes[13] != "06:30" || RunTimes[47] != "23:30" ||
		!slices.IsSorted(RunTimes) {
		t.Fatalf("RunTimes = %q", RunTimes)
	}
	fields := map[string]func(*Server) *string{
		"subscriptions_at": func(s *Server) *string { return &s.SubscriptionsAt },
		"milestones_at":    func(s *Server) *string { return &s.MilestonesAt },
		"autopay_at":       func(s *Server) *string { return &s.AutopayAt },
		"reminders_at":     func(s *Server) *string { return &s.RemindersAt },
		"domain_check_at":  func(s *Server) *string { return &s.DomainCheckAt },
		"card_expiry_at":   func(s *Server) *string { return &s.CardExpiryAt },
	}
	for name, field := range fields {
		v := defaults()
		*field(&v.Server) = " 18:30 "
		if v = tidy(v); *field(&v.Server) != "18:30" {
			t.Errorf("%s is kept as %q", name, *field(&v.Server))
		}
		if err := checkServer(v.Server); err != nil {
			t.Errorf("%s at 18:30: %v", name, err)
		}
		for _, wrong := range []string{"", "6:00", "06:15", "24:00", "midnight"} {
			*field(&v.Server) = wrong
			err := checkServer(v.Server)
			if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != name {
				t.Errorf("%s at %q: %v, want it refused", name, wrong, err)
			}
		}
	}
}
