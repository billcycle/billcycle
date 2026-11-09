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
// how they are billed, what they hold in the business's own fields, what
// staff wrote down about them, and whether they are on the lists.
//
// A customer's name, and its contact's email, are each one customer's: the
// form asks before saving (Check), and adding or changing one that clashes
// is refused, naming the customer who has it, so that staff can open that
// one rather than make a second. Customers are archived, never deleted.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail. What a role may do only to some
// customers, or with some of what is sent, it is told with them (Who).
package customers

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/ratelimit"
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

// TermsOffered are the payment terms the forms offer, in days: due on
// receipt, then net 7 to net 60, as Settings › Invoices & quotes offers them
// for new customers. A customer brought in with other terms keeps them, and
// the form shows them beside these.
func TermsOffered() []int { return slices.Clone(settings.PaymentTermsDays) }

// Who is the member of staff changing a customer, as their session says:
// whom the trail names, whether their role lets them give its people a
// sign-in to the portal, or one that does more (SignIns), and whether it lets
// them bill it, and so end its subscriptions (Bills), as archiving it does.
// Whoever changes customers changes the rest without either: their details,
// what each of their people gets by email, and those who only get copies.
type Who struct {
	audit.Actor
	SignIns, Bills bool
}

// Settings is where the service reads the business's rules: the currency or
// currencies its customers are billed in, the languages it writes in, and its
// time zone, which says what day it is.
type Settings interface {
	Current() settings.Values
}

// Inviter invites a customer's people to the portal (services/portal): its
// contact, in the transaction that adds the customer, and anyone added later
// who can sign in, in the transaction that adds them.
type Inviter interface {
	Invite(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, now time.Time) error
	InvitePerson(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, m *models.Member, now time.Time) error
}

// Files keep the copy of an exempt customer's certificate (services/files):
// the file as it is chosen, unkept; kept through the transaction that saves
// the customer naming it; and named on their page.
type Files interface {
	Put(ctx context.Context, u files.Upload) (*models.StoredFile, error)
	Keep(ctx context.Context, tx *gorm.DB, purpose string, id uint64) error
	Info(ctx context.Context, id uint64) (*models.StoredFile, error)
}

// Subscriptions end a customer's subscriptions as they are archived
// (services/subscriptions), through the archive's transaction, so that the
// two are made together or not at all.
type Subscriptions interface {
	EndAll(ctx context.Context, tx *gorm.DB, by audit.Actor, customer uint64) error
}

// Options configure the service.
type Options struct {
	// Inviter invites a new customer's contact to the portal when the form
	// asks, and anyone added to its people who can sign in; nil refuses to
	// add either, as no invitation could be sent.
	Inviter Inviter
	// Files keep the copies of the certificates of exempt customers; nil
	// refuses a copy, as none could be kept.
	Files Files
	// Limits counts the people each customer adds in the portal, shared
	// with the rest of the server's limits; nil gives the service its own.
	Limits *ratelimit.Memory
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service keeps the customers.
type Service struct {
	db       *gorm.DB
	settings Settings
	inviter  Inviter
	files    Files
	limits   *ratelimit.Memory
	now      func() time.Time
	log      *slog.Logger
	// subscriptions are ended as their customer is archived (ArchiveWith).
	subscriptions Subscriptions
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	limits := opts.Limits
	if limits == nil {
		limits = ratelimit.NewMemory(now)
	}
	return &Service{
		db: gdb, settings: st, inviter: opts.Inviter, files: opts.Files, limits: limits, now: now,
		log: log.With("component", "customers"),
	}
}

// ArchiveWith gives archiving the subscriptions it ends. main gives them
// once they are built, before the server takes a request: they bill
// through the invoices, which read the customers, and so are built after
// the customers. Without them, archiving leaves the subscriptions as they
// are.
func (s *Service) ArchiveWith(subs Subscriptions) { s.subscriptions = subs }
