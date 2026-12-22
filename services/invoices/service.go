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
// be changed or deleted. Sending gives it the next number, keeps what it
// says of who it is from and to, and emails each address a link that opens
// it without signing in; a sent invoice is voided rather than deleted, and
// keeps its number.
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
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/utils"
)

// The actions the trail records, each about the invoice and concerning its
// customer, whose page lists them.
const (
	ActionDraftMade    = "invoices.draft_made"
	ActionDraftChanged = "invoices.draft_changed"
	ActionDraftDeleted = "invoices.draft_deleted"
	ActionSent         = "invoices.sent"
	ActionSentAgain    = "invoices.sent_again"
	ActionVoided       = "invoices.voided"
	// ActionViewed is a customer opening an invoice from a link for the
	// first time, and ActionLinkRenewed one asking for a fresh link in place
	// of one that ran out.
	ActionViewed      = "invoices.viewed"
	ActionLinkRenewed = "invoices.link_renewed"
	// ActionScheduled is a draft set to be sent later, ActionUnscheduled
	// the send called off, and ActionNotSent one BillCycle could not make
	// when it fell due. The send itself is ActionSent, by BillCycle.
	ActionScheduled   = "invoices.scheduled"
	ActionUnscheduled = "invoices.unscheduled"
	ActionNotSent     = "invoices.not_sent"
	// ActionReminded is an invoice's customer reminded to pay it, before it
	// is due or after, by BillCycle as Settings › Late fees sets it.
	ActionReminded = "invoices.reminded"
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

// Counters give a document its number, and say which it would be given
// (services/counters).
type Counters interface {
	Issue(ctx context.Context, tx *gorm.DB, name string) (counters.Number, error)
	NextNumber(ctx context.Context, name string) (string, error)
}

// Outbox queues email through the transaction of the change it is about,
// and hands over an invoice's email that failed to be sent again, then marks
// it sent again (services/mail).
type Outbox interface {
	Queue(ctx context.Context, tx *gorm.DB, m mail.Message) error
	Unhandled(ctx context.Context, tx *gorm.DB, id uint64) (models.Email, error)
	Resent(ctx context.Context, tx *gorm.DB, id uint64, by audit.Actor, key string) (uint64, error)
}

// Customers changes where a customer's invoices go, through the transaction
// of the send that found an address wrong (services/customers).
type Customers interface {
	Readdress(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64, from, to string) error
}

// Words writes the parts of an email that are offered to be changed before
// it is sent, in the language it is written in (mail.Renderer).
type Words interface {
	Block(lang, template, block string, params map[string]any) (string, error)
}

// Documents draws a sent invoice, and a customer's statement, as PDFs
// (services/documents), and writes the terms of an invoice sent under the
// late fee's rule, as its foot prints them, the line a quote's deposit is
// billed with, and what paid a payment, as a receipt names it, which names
// the method autopay charges in a reminder too.
type Documents interface {
	Invoice(inv documents.Invoice, opt documents.Options) (*documents.File, error)
	Statement(st documents.Statement, opt documents.Options) (*documents.File, error)
	LateFeeTerms(l utils.Locale, days int, r models.SentLateFee, currency string) string
	DepositLine(lang, title string, percent int, number string) (what, details string)
	Method(lang string, p models.Payment) string
}

// Sending is what sending an invoice needs beside the invoices: a number for
// it, the links that open it, the PDF it is drawn as and the logo that heads
// it (nil heads it with none), the email that carries them, and the
// customer's addresses, which sending a failed email again may change.
type Sending struct {
	Counters  Counters
	Links     *links.Service
	Documents Documents
	Logos     documents.Logos
	Outbox    Outbox
	Words     Words
	Customers Customers
}

// Runs keeps how the workers that make scheduled sends and send reminders
// fared at each run, for Settings › Server, and says how the last went, which
// is how the reminders worker knows the day's reminders went (services/jobs).
type Runs interface {
	Done(ctx context.Context, name string)
	Counted(ctx context.Context, name string, n int)
	Failed(ctx context.Context, name string, problem error)
	Last(ctx context.Context, name string) (models.JobRun, bool, error)
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// Runs records each run of the workers; nil records nothing, and leaves
	// the reminders worker nothing to say the day's reminders went but its
	// own memory.
	Runs Runs
	// Paying says how an invoice sent now can be paid online, which it
	// keeps with what it said, and a statement says of today, and what
	// autopay charges now; nil means it cannot be, and that autopay charges
	// nothing.
	Paying Paying
	// Credit is the customers' account credit, which comes off an invoice
	// on its own as it is sent; nil means none does.
	Credit Credit
	// InvoicesPage is the portal's Invoices, PUBLIC_URL's /invoices, which a
	// statement's email leads whoever can sign in to them to.
	InvoicesPage string
}

// Credit is the customers' account credit (the payments' service), which is
// money of theirs: an invoice sent takes what it can of it, in the send's
// transaction, so that it never asks for what was paid already, and its email
// and Preview say what is left to pay.
type Credit interface {
	// Spendable is how much account credit c has, in the currency they are
	// billed in.
	Spendable(ctx context.Context, c models.Customer) (int64, error)
	// CreditSent applies what it can of c's account credit to inv, an
	// invoice of theirs just sent, through tx, as by sent it, and says how
	// much it applied.
	CreditSent(ctx context.Context, tx *gorm.DB, by audit.Actor, inv models.Invoice, c models.Customer) (int64, error)
}

// Paying is how an invoice in currency can be paid online now (the payments'
// service): nil while it cannot be. Paying is as Settings › Payments has it,
// what the editor shows; PayingOn is for inv, to customer c, by the ways it
// takes, c's processing fees perhaps waived: what the invoice says and its
// emails.
//
// It says what autopay charges now, too, which no invoice, statement or
// reminder works out for itself: AutopayMethodsIn is the saved method it
// charges the invoices of each customer it charges at all, and AutopayStands
// has invoices read say where it stands with each.
type Paying interface {
	Paying(currency string) *models.SentPaying
	PayingOn(inv models.Invoice, c models.Customer) *models.SentPaying
	AutopayMethodsIn(ctx context.Context, q *gorm.DB, cs ...models.Customer) (map[uint64]models.PaymentMethod, error)
	AutopayStands(ctx context.Context, q *gorm.DB, invs ...*models.Invoice) error
}

// Service keeps the invoices.
type Service struct {
	db       *gorm.DB
	settings Settings
	taxes    Taxes
	sending  Sending
	now      func() time.Time
	runs     Runs
	paying   Paying
	credit   Credit
	// invoicesPage is where a statement's email leads (Options).
	invoicesPage string
	log          *slog.Logger
	// quotes is the quotes' part of the morning pass (MorningWith), nil
	// until it is given.
	quotes QuotePass
}

// QuotePass is the quotes' part of the reminders worker's morning pass
// (services/quotes): reminding customers of the quotes in their last week,
// after the invoices' reminders, and then throwing away the deposit drafts
// of the quotes that ran out. It is handed over by main, as the quotes work
// their lines out through the invoices, and so cannot be imported here.
type QuotePass interface {
	RemindDue(ctx context.Context) (int, error)
	DropLapsed(ctx context.Context) error
}

// MorningWith gives the morning pass the quotes' part of it. main gives it
// once the quotes are built, before the worker runs.
func (s *Service) MorningWith(q QuotePass) { s.quotes = q }

// New returns the service.
func New(gdb *gorm.DB, st Settings, tx Taxes, send Sending, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{
		db: gdb, settings: st, taxes: tx, sending: send, now: now, runs: opts.Runs, paying: opts.Paying,
		credit: opts.Credit, invoicesPage: opts.InvoicesPage, log: log.With("component", "invoices"),
	}
}

// Today is the date it is now where the business is, as 2006-01-02: the day
// a new invoice is dated unless another is chosen.
func (s *Service) Today() string { return s.now().In(s.zone()).Format(time.DateOnly) }

// zone is where the business is, as Settings › General says, whose time
// says what day it is and when a send goes; UTC when it names no zone this
// server knows.
func (s *Service) zone() *time.Location {
	loc, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}
