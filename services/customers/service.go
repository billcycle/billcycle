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

// Package customers keeps the business's customers: who they are and where,
// how they are billed, what staff wrote down about them, and whether they are
// on the lists.
//
// A customer's name, and its contact's email, are each one customer's: the
// form asks before saving (Check), and adding or changing one that clashes
// is refused, naming the customer who has it, so that staff can open that
// one rather than make a second. Customers are archived, never deleted.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package customers

import (
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/services/settings"
)

// The actions the trail records.
const (
	ActionAdded      = "customers.added"
	ActionChanged    = "customers.changed"
	ActionArchived   = "customers.archived"
	ActionRestored   = "customers.restored"
	ActionNoteAdded  = "customers.note_added"
	ActionNotePinned = "customers.note_pinned"
	// ActionNoteUnpinned is a pinned note let go of.
	ActionNoteUnpinned = "customers.note_unpinned"
)

// DefaultTermsDays is how long a new customer has to pay, until Settings ›
// Invoices & quotes says otherwise: the drawing's default, Net 30.
const DefaultTermsDays = 30

// TermsOffered are the payment terms the forms offer, in days: due on
// receipt, then net 7 to net 60. A customer brought in with other terms
// keeps them, and the form shows them beside these.
func TermsOffered() []int { return []int{0, 7, 15, 30, 45, 60} }

// Settings is where the service reads the business's rules: the currency or
// currencies its customers are billed in, the languages it writes in, and its
// time zone, which says what day it is.
type Settings interface {
	Current() settings.Values
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service keeps the customers.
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
	return &Service{db: gdb, settings: st, now: now, log: log.With("component", "customers")}
}
