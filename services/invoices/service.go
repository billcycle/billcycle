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

// Package invoices keeps the invoices: the drafts staff write for a
// customer, their lines, the tax on them, and what they say beside them.
//
// A draft's totals are worked out from its lines whenever it is saved, by
// the customer's tax rates on the day it is dated, and kept with it, so that
// a list reads them rather than working each out again. WorkOut does the
// same for a draft as it is being typed, without saving it, so that the
// editor's totals are the server's to the cent.
//
// A draft has no number until it is sent, and is the only invoice that can
// be changed or deleted.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package invoices

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
)

// The actions the trail records, each about the invoice and concerning its
// customer, whose page lists them.
const (
	ActionDraftMade    = "invoices.draft_made"
	ActionDraftChanged = "invoices.draft_changed"
	ActionDraftDeleted = "invoices.draft_deleted"
)

// Settings is where the service reads the business's rules: how tax is
// worked out (Settings › Taxes) and where the business is, whose time zone
// says what day it is.
type Settings interface {
	Current() settings.Values
}

// Taxes says which rates a customer pays on a day (services/taxes).
type Taxes interface {
	For(ctx context.Context, p taxes.Place, exempt bool, day string) (taxes.Result, error)
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service keeps the invoices.
type Service struct {
	db       *gorm.DB
	settings Settings
	taxes    Taxes
	now      func() time.Time
	log      *slog.Logger
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, tx Taxes, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, settings: st, taxes: tx, now: now, log: log.With("component", "invoices")}
}

// Today is the date it is now where the business is, as 2006-01-02: the day
// a new invoice is dated unless another is chosen.
func (s *Service) Today() string {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	return s.now().In(loc).Format(time.DateOnly)
}
