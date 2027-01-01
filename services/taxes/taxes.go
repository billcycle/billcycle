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

// Package taxes keeps tax as Settings › Taxes sets it, and works out what a
// customer pays.
//
// There are two ways to charge it, and the business chooses one (the
// taxes.tax_by setting): by where each customer is, from the places the
// business is registered in; or one rate for everyone, from a short list of
// named rates, one the default. Both are kept whichever is chosen, so that
// switching back finds what was there.
//
// A place is a country or one of its regions, and lists every tax charged
// there, each by its own name with its own number and its rate over time: VAT
// in the United Kingdom, the GST and the QST in Quebec. The most exact place
// listed is the one that counts, so Ontario's HST stands in place of the GST
// the rest of Canada pays. In the United States a place is a state, with one
// sales tax, named by the state, and the rates its towns add. The countries
// of the European Union are charged VAT together, at rates BillCycle keeps,
// under one number (eu.go).
//
// A rate changes from a day, never in place: a document issued before the
// change keeps the rate it was issued with, and a change can be set ahead of
// the day it takes effect. Every change is written to the trail in the same
// transaction.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package taxes

import (
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/services/settings"
)

// The actions the trail records.
const (
	ActionRegionAdded   = "taxes.region_added"
	ActionRegionChanged = "taxes.region_changed"
	// ActionRegionRate is a tax's rate changed from a day.
	ActionRegionRate    = "taxes.region_rate_changed"
	ActionRegionRemoved = "taxes.region_removed"
	// ActionEURateReset is a country of the European Union back at its
	// standard rate of VAT, from one set in its place.
	ActionEURateReset = "taxes.eu_rate_reset"
	ActionRateAdded   = "taxes.rate_added"
	ActionRateChanged = "taxes.rate_changed"
	ActionRateRemoved = "taxes.rate_removed"
)

// Settings is where the service reads how tax is charged, and the business's
// time zone, which says what day it is.
type Settings interface {
	Current() settings.Values
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service keeps the taxes.
type Service struct {
	db       *gorm.DB
	settings Settings
	now      func() time.Time
	log      *slog.Logger
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, settings: st, now: now, log: log.With("component", "taxes")}
}

// Today is the date it is now where the business is, as 2006-01-02: the day
// a rate changed now takes effect from, and the earliest one may be set to.
func (s *Service) Today() string {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	return s.now().In(loc).Format(time.DateOnly)
}
