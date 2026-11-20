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

// Package exports takes everything out of BillCycle: an export of
// everything, as CSV files, the PDF of every document sent, the files
// staff uploaded and an import file that another BillCycle reads; and a
// period's figures for the business's accountant, as CSV files. Each is made in the background, as
// a ZIP written part by part into the database, kept a day for whoever
// asked for it to download, and listed after that as expired.
package exports

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// KeptFor is how long an export's file is kept once it is made, for
// whoever asked for it to download: a day, after which the sweep deletes
// it, as it holds every record of a business.
const KeptFor = 24 * time.Hour

// Settings is where the service reads the business's settings: its time
// zone, which says the day an export is made on and which days a period
// holds, and how it writes days.
type Settings interface {
	Current() settings.Values
}

// Documents draws each kind of document BillCycle sends as its PDF, by its
// kind and ID (mail.Drawers): an invoice, a quote, a receipt and a credit
// note, as the email that carries one attaches it.
type Documents interface {
	Attachment(ctx context.Context, kind string, id uint64) (*mail.Attachment, error)
}

// Words names a country by its code, in a language, as a document names it
// (services/documents): "United States"; and a tax by its name alone, as a
// document names it before its rate: "Vermont sales tax".
type Words interface {
	Country(lang, code string) string
	TaxName(lang string, x models.InvoiceTax) string
}

// Customers says what the list of customers shows beside each one
// (services/customers): what they owe, what of it is overdue and their
// credit, read through q, the transaction an export of everything reads
// every record in.
type Customers interface {
	BalancesIn(ctx context.Context, q *gorm.DB, cs []models.Customer) (map[uint64]customers.Balance, error)
}

// Autopay says which saved method autopay charges now for each customer the
// list of customers shows one beside (services/payments), read through q as
// Customers is.
type Autopay interface {
	AutopayMethodsIn(ctx context.Context, q *gorm.DB, cs ...models.Customer) (map[uint64]models.PaymentMethod, error)
}

// Subscriptions says which of each customer's subscriptions the list of
// customers shows (services/subscriptions), read through q as Customers is.
type Subscriptions interface {
	OfCustomersIn(ctx context.Context, q *gorm.DB, ids []uint64) (map[uint64]subscriptions.Shown, error)
}

// Sources are the services an export reads beside the records themselves:
// what draws the documents, and what says what the lists say beside the
// records, so that the files say it as the pages do.
type Sources struct {
	Documents     Documents
	Words         Words
	Customers     Customers
	Autopay       Autopay
	Subscriptions Subscriptions
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// Beat is how often a making says it is still alive; zero means every
	// two seconds. Tests shorten it.
	Beat time.Duration
	// PartSize is the most each part of a file holds; zero means
	// models.FilePartSize. Tests shorten it, to make a file of many parts
	// from a few records.
	PartSize int
	// Version is BillCycle's version, which the import file of an export
	// of everything says wrote it.
	Version string
}

// Service makes the exports, keeps their files for a day, and lets them
// be downloaded. The making runs in the background on the instance that
// was asked for it (Run), each export in its own goroutine, as one of each
// kind is made at a time and the two kinds may be made together.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
type Service struct {
	db       *gorm.DB
	settings Settings
	sources  Sources
	now      func() time.Time
	beat     time.Duration
	partSize int
	version  string
	log      *slog.Logger
	// since is when the service was made, as the server started: on
	// SQLite, an export asked for before it and still being made was left
	// by the server that ran before (startUp).
	since time.Time
	// mu guards the exports asked of this instance and not yet begun, and
	// how far each one being made here has come. wake tells Run that one
	// was asked for.
	mu       sync.Mutex
	jobs     []uint64
	progress map[uint64]Progress
	wake     chan struct{}
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, src Sources, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	every := opts.Beat
	if every <= 0 {
		every = beat
	}
	size := opts.PartSize
	if size <= 0 {
		size = models.FilePartSize
	}
	return &Service{
		db: gdb, settings: st, sources: src, now: now, beat: every, partSize: size, version: opts.Version, since: now(),
		log: log.With("component", "exports"), progress: map[uint64]Progress{}, wake: make(chan struct{}, 1),
	}
}

// zone is the business's time zone, which says what day it is where the
// business is; UTC when it names none BillCycle knows.
func (s *Service) zone() *time.Location {
	zone, err := time.LoadLocation(s.settings.Current().General.TimeZone)
	if err != nil {
		return time.UTC
	}
	return zone
}

// Today is the day it is where the business is, as days are kept:
// 2026-12-07. The page starts For your accountant's period from it.
func (s *Service) Today() string { return s.now().In(s.zone()).Format(time.DateOnly) }
