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

// Package creditnotes is money given back to customers against what they were
// billed: each credit note, issued at once and never changed after, numbered
// from a count of its own so the year's numbers have no gaps; its PDF, drawn
// from the record as it stands; the email that carries it; and the lists of
// credit notes and of the account credit customers hold.
//
// A credit note's credit is its customer's account credit, held on the
// credit note itself (models.CreditNote.Unused) and spent by services/payments
// with what payments left over, the oldest first: applied at once to the
// invoice it was issued for, when staff choose that as they issue it; or
// kept, to come off the customer's next invoice as it is sent, or to be
// applied by staff, or used by the customer in the portal, before then.
package creditnotes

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
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
)

// The trail's words for what is done with a credit note: issued, and emailed
// to the customer again from its page.
const (
	ActionIssued = "credit_notes.issued"
	ActionSent   = "credit_notes.sent"
)

// Settings are the business's settings as they stand: its name and where it
// is, how documents are drawn and named, and its time zone, whose day a
// credit note is dated by.
type Settings interface {
	Current() settings.Values
}

// Taxes are the rates a customer pays where they are, on a day
// (services/taxes), which a taxable credit note takes off too.
type Taxes interface {
	For(ctx context.Context, p taxes.Place, exempt bool, day string) (taxes.Result, error)
}

// Counters number credit notes, from a count of their own (services/counters):
// the next number, as New credit note says it will be, and the number given,
// through the transaction a credit note is issued in.
type Counters interface {
	NextNumber(ctx context.Context, name string) (string, error)
	Issue(ctx context.Context, tx *gorm.DB, name string) (counters.Number, error)
}

// Credit is the customers' account credit, which services/payments keeps and
// spends: a credit note applied at once to the invoice it is issued for,
// through the transaction it is issued in, and the invoice each customer can
// apply what they hold to now; and the payments a credit note's credit goes
// back through as money: the one it would go back through now, and the
// refund through it, in the credit note's transaction.
type Credit interface {
	ApplyNote(ctx context.Context, tx *gorm.DB, by audit.Actor, inv models.Invoice, c models.Customer,
		n models.CreditNote) error
	UseOn(ctx context.Context, cs []models.Customer) (map[uint64]*models.Invoice, error)
	NoteBackFor(ctx context.Context, tx *gorm.DB, customerID uint64, currency string, invoiceID *uint64) (
		*payments.NoteBack, error)
	RefundNote(ctx context.Context, tx *gorm.DB, by audit.Actor, n models.CreditNote, number string, amount int64) (
		models.Refund, models.Payment, error)
}

// Documents draws a credit note as its PDF (services/documents), and names
// the card or bank account a payment came from as a customer reads it, as
// the email says where a refund went.
type Documents interface {
	CreditNote(n documents.CreditNote, opt documents.Options) (*documents.File, error)
	Method(lang string, p models.Payment) string
}

// Outbox queues email through the transaction of the change it is about
// (services/mail).
type Outbox interface {
	Queue(ctx context.Context, tx *gorm.DB, m mailer.Message) error
}

// Needs are the services a credit note is issued, spent, drawn and emailed
// with; the logos say what it heads with (nil heads it with none).
type Needs struct {
	Taxes     Taxes
	Counters  Counters
	Credit    Credit
	Documents Documents
	Logos     documents.Logos
	Outbox    Outbox
}

// Options are the service's settings for tests; the zero value is what the
// server runs with.
type Options struct {
	// Now is the clock; nil means db.Now.
	Now func() time.Time
}

// Service is the credit notes.
type Service struct {
	db       *gorm.DB
	settings Settings
	needs    Needs
	now      func() time.Time
	log      *slog.Logger
}

// New returns the service, which reads and writes through gdb and is issued,
// spent, drawn and emailed with what needs gives it.
func New(gdb *gorm.DB, st Settings, needs Needs, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, settings: st, needs: needs, now: now, log: log.With("component", "credit_notes")}
}

// Today is the date it is now where the business is, as 2006-01-02: the day a
// credit note issued now is dated.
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
