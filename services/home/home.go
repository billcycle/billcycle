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

// Package home says what admin's home page shows. Until anything has been
// billed, that is the first day's page: the business it is for, and how far
// setting BillCycle up has come. The figures, what needs somebody and what
// runs next join it with the records they are counted from.
package home

import (
	"context"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// Settings are the settings as the server goes by them (settings.Service).
type Settings interface {
	Current() settings.Values
}

// Mailer says whether the outbox is held, and how the last test of Sending
// mail went (mail.Service).
type Mailer interface {
	Held() bool
	Tested(ctx context.Context) (bool, error)
}

// Team is everyone who can sign in to admin, and everyone turned off
// (staff.Service).
type Team interface {
	Team(ctx context.Context) ([]models.Staff, error)
}

// Service reads what the home page shows.
type Service struct {
	settings Settings
	mail     Mailer
	team     Team
}

// New returns the service.
func New(s Settings, m Mailer, t Team) *Service {
	return &Service{settings: s, mail: m, team: t}
}

// Home is what the home page shows.
type Home struct {
	// BusinessName, Currency and TimeZone are the business's, as Settings ›
	// General has them: the name heads the page, the figures are in the
	// currency, and setting up the business is done in their words.
	BusinessName string
	Currency     string
	TimeZone     string
	Setup        Setup
}

// Setup is how far setting BillCycle up has come, a step at a time, for the
// list the first day's page opens with. Each step is one somebody can take
// today; taking payments online and bringing the customers in join the list
// as BillCycle comes to do them.
type Setup struct {
	// Business is done once the business has a name, the first thing setup
	// asks for: every invoice and email carries it.
	Business bool
	// Mail is done once the outbox is not held: there is a mail server, or
	// MAIL_SENDER=log, and an address to send from, which is From.
	Mail bool
	From string
	// Tested is whether the last test of Sending mail went through.
	Tested bool
	// Team are the people who can sign in, those turned off left out. The
	// step is done once there is somebody besides whoever set BillCycle up.
	Team int
}

// Home reads what the home page shows.
func (s *Service) Home(ctx context.Context) (Home, error) {
	v := s.settings.Current()
	tested, err := s.mail.Tested(ctx)
	if err != nil {
		return Home{}, err
	}
	team, err := s.team.Team(ctx)
	if err != nil {
		return Home{}, err
	}
	signsIn := 0
	for _, m := range team {
		if !m.Disabled {
			signsIn++
		}
	}
	return Home{
		BusinessName: v.General.BusinessName, Currency: v.General.Currency, TimeZone: v.General.TimeZone,
		Setup: Setup{
			Business: v.General.BusinessName != "",
			Mail:     !s.mail.Held(), From: v.From().Address, Tested: tested,
			Team: signsIn,
		},
	}, nil
}
