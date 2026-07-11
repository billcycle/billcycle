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

// Package quotes is work offered to customers before it is billed: each
// quote, its lines billed once or every month, worked out with the
// customer's tax rates as invoices' are; numbered from a count of its own when
// it is first saved, so a draft has its number; changed and thrown away
// while it is a draft; listed with the figures over the list; and drawn as
// its PDF.
//
// A quote's lines billed once are worked out as an invoice's would be on the
// day the quote is dated, the tax with them; those billed every month are
// worked out apart, before tax, as each invoice that bills them later is
// taxed on its own day (invoices.WorkLines).
package quotes

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/links"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// The trail's words for what is done with a quote while it is a draft: made
// at its first save, when it is numbered; changed; and thrown away.
const (
	ActionDraftMade    = "quotes.draft_made"
	ActionDraftChanged = "quotes.draft_changed"
	ActionDraftDeleted = "quotes.draft_deleted"
)

// Settings are the business's settings as they stand: how long a quote is
// good for, how documents are drawn and named, who the business is, and its
// time zone, whose day a quote is dated by.
type Settings interface {
	Current() settings.Values
}

// Lines work a quote's lines out for its customer on the day it is dated, as
// an invoice's are (services/invoices).
type Lines interface {
	WorkLines(ctx context.Context, c *models.Customer, on string, in []invoices.LineInput) (invoices.Checked, error)
}

// Counters number quotes, from a count of their own (services/counters): the
// next number, as New quote says it will be, and the number given, through
// the transaction a quote is first saved in.
type Counters interface {
	NextNumber(ctx context.Context, name string) (string, error)
	Issue(ctx context.Context, tx *gorm.DB, name string) (counters.Number, error)
}

// Documents draw a quote as its PDF, and write BillCycle's own terms on
// quotes, which a customer agrees to as they approve one while Settings has
// none of the business's (services/documents).
type Documents interface {
	Quote(q documents.Quote, opt documents.Options) (*documents.File, error)
	QuoteTerms(lang string) string
}

// Outbox queues email through the transaction of the change it is about
// (services/mail).
type Outbox interface {
	Queue(ctx context.Context, tx *gorm.DB, m mailer.Message) error
}

// Words writes the parts of an email that are offered to be changed before
// it is sent, in the language it is written in (mail.Renderer).
type Words interface {
	Block(lang, template, block string, params map[string]any) (string, error)
}

// Subscriptions are the customers' subscriptions, as a quote's lines billed
// every month are added to one of them (services/subscriptions): the one a
// quote names, and whether it can take them; and, in the transaction
// approving the quote, the lines added to it, or to one of its own, with
// those billed once that it bills with them; and once it is approved, their
// start moved to a later run.
type Subscriptions interface {
	Get(ctx context.Context, id uint64) (*subscriptions.One, error)
	CannotTake(sub models.Subscription, currency string) error
	Grow(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64, c models.Customer, q models.Quote,
		lines, once []models.QuoteLine) (*models.Subscription, error)
	Start(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, q models.Quote,
		lines, once []models.QuoteLine) (*models.Subscription, error)
	MoveStart(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64, q models.Quote, on string) error
}

// Invoices are what a quote's one-time part is billed by (services/invoices):
// the draft of the deposit it asks for, kept in step with it through the
// transaction it is saved or sent in, and thrown away with it; in the
// transaction approving the quote, the deposit or the invoice for all of it,
// made and sent; and later, the draft of the rest.
type Invoices interface {
	KeepDeposit(ctx context.Context, tx *gorm.DB, by audit.Actor, q models.Quote, c models.Customer) error
	DropDeposit(ctx context.Context, tx *gorm.DB, quote uint64) error
	SendDeposit(ctx context.Context, tx *gorm.DB, by audit.Actor, q models.Quote, c models.Customer,
	) (*models.Invoice, error)
	MakeRun(ctx context.Context, tx *gorm.DB, c models.Customer, run invoices.Run) (*models.Invoice, error)
	DraftRest(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, rest invoices.Rest,
	) (*models.Invoice, error)
	SendDue(ctx context.Context) (int, error)
}

// Files keep the proof of a yes a customer gave staff (services/files): the
// file as it is chosen, unkept; kept through the transaction that records
// the approval with it; and named on the quote's page.
type Files interface {
	Put(ctx context.Context, u files.Upload) (*models.StoredFile, error)
	Keep(ctx context.Context, tx *gorm.DB, purpose string, id uint64) error
	Info(ctx context.Context, id uint64) (*models.StoredFile, error)
}

// Needs are what the service works with beside the database and the
// settings: what works its lines out, what numbers it, and what draws it,
// with the logo that heads it (nil heads it with none); to send it, the
// links that open it, the outbox its emails go through, and the words its
// email is offered with; the subscriptions what it bills every month joins;
// the invoices that bill the rest; and the files that keep the proof of a
// yes given to staff.
type Needs struct {
	Lines         Lines
	Counters      Counters
	Documents     Documents
	Logos         documents.Logos
	Links         *links.Service
	Outbox        Outbox
	Words         Words
	Subscriptions Subscriptions
	Invoices      Invoices
	Files         Files
}

// Options are the service's settings for tests; the zero value is what the
// server runs with.
type Options struct {
	// Now is the clock; nil means db.Now.
	Now func() time.Time
	// AdminPage is admin's address, which staff told of a customer's answer
	// open the quote from.
	AdminPage string
	// Site is the address customers sign in at, as they type it, where a
	// quote's PDF says they can answer it too.
	Site string
}

// Service is the quotes.
type Service struct {
	db       *gorm.DB
	settings Settings
	lines    Lines
	counters Counters
	docs     Documents
	logos    documents.Logos
	links    *links.Service
	outbox   Outbox
	words    Words
	subs     Subscriptions
	bills    Invoices
	files    Files
	now      func() time.Time
	admin    string
	site     string
	log      *slog.Logger
}

// New returns the service, which reads and writes through gdb, and works
// with what needs gives it.
func New(gdb *gorm.DB, st Settings, needs Needs, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{
		db: gdb, settings: st, lines: needs.Lines, counters: needs.Counters, docs: needs.Documents,
		logos: needs.Logos, links: needs.Links, outbox: needs.Outbox, words: needs.Words, subs: needs.Subscriptions,
		bills: needs.Invoices, files: needs.Files, now: now, admin: opts.AdminPage, site: opts.Site,
		log: log.With("component", "quotes"),
	}
}

// Today is the date it is now where the business is, as 2006-01-02: the day a
// new quote is dated, and the day a pending one is expired after its last.
func (s *Service) Today() string { return s.now().In(s.zone()).Format(time.DateOnly) }

// zone is where the business is, as Settings › General says; UTC when it
// names no zone this server knows.
func (s *Service) zone() *time.Location {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// local is the day t falls on where the business is, as 2006-01-02.
func (s *Service) local(t time.Time) string { return t.In(s.zone()).Format(time.DateOnly) }

// SentOn is the day q was last sent, where the business is, as 2006-01-02;
// "" for a draft.
func (s *Service) SentOn(q models.Quote) string {
	if q.SentAt == nil {
		return ""
	}
	return s.local(*q.SentAt)
}
