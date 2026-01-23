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

package home

import (
	"context"
	"errors"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// current is the settings as the server goes by them.
type current settings.Values

func (c current) Current() settings.Values { return settings.Values(c) }

// mailer is an outbox held or not, and how its last test went.
type mailer struct {
	held, tested bool
	err          error
}

func (m mailer) Held() bool                           { return m.held }
func (m mailer) Tested(context.Context) (bool, error) { return m.tested, m.err }

// team is everyone who can sign in, and everyone turned off.
type team []models.Staff

func (t team) Team(context.Context) ([]models.Staff, error) { return t, nil }

// unreadable is a team that cannot be read.
type unreadable struct{ err error }

func (u unreadable) Team(context.Context) ([]models.Staff, error) { return nil, u.err }

// business is Fjord Works's General settings, Sending mail left to them.
func business() settings.Values {
	var v settings.Values
	v.General.BusinessName, v.General.BillingEmail = "Fjord Works", "billing@fjord.example"
	v.General.Currency, v.General.TimeZone = "USD", "America/New_York"
	return v
}

func TestHome(t *testing.T) {
	sam := models.Staff{Name: "Sam Ortiz", Role: models.RoleAdmin}
	lee := models.Staff{Name: "Lee Park", Role: models.RoleBilling}
	gone := models.Staff{Name: "Ana Ruiz", Role: models.RoleStaff, Disabled: true}

	tests := []struct {
		name     string
		settings func() settings.Values
		mail     mailer
		team     team
		want     Setup
	}{
		{"the first start: nothing set but the first Admin", func() settings.Values { return settings.Values{} },
			mailer{held: true}, team{sam}, Setup{Team: 1}},
		{"the business named, mail ready and tested, and a second person",
			business, mailer{tested: true}, team{sam, lee},
			Setup{Business: true, Mail: true, From: "billing@fjord.example", Tested: true, Team: 2}},
		{"mail from an address of its own, not tested yet", func() settings.Values {
			v := business()
			v.Mail.FromAddress = "accounts@fjord.example"
			return v
		}, mailer{}, team{sam}, Setup{Business: true, Mail: true, From: "accounts@fjord.example", Team: 1}},
		{"mail held, though tested before; somebody turned off is not counted",
			business, mailer{held: true, tested: true}, team{sam, gone},
			Setup{Business: true, From: "billing@fjord.example", Tested: true, Team: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := tt.settings()
			got, err := New(current(v), tt.mail, tt.team).Home(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got.BusinessName != v.General.BusinessName || got.Currency != v.General.Currency ||
				got.TimeZone != v.General.TimeZone || got.Setup != tt.want {
				t.Fatalf("got %+v, want the setup %+v", got, tt.want)
			}
		})
	}
}

// A question the page cannot answer is an error, not a step left undone.
func TestHomeWhenAQuestionCannotBeAnswered(t *testing.T) {
	broken := errors.New("the database went away")
	tests := []struct {
		name string
		mail Mailer
		team Team
	}{
		{"how the last test of mail went", mailer{err: broken}, team{}},
		{"who is on the team", mailer{tested: true}, unreadable{err: broken}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := New(current(business()), tt.mail, tt.team).Home(t.Context())
			if !errors.Is(err, broken) || got != (Home{}) {
				t.Fatalf("Home() = %+v, %v; want %v", got, err, broken)
			}
		})
	}
}
