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

package imports

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/settings"
)

// Settings is where the service reads the business's settings: its time
// zone, its currencies, and how its documents are numbered.
type Settings interface {
	Current() settings.Values
}

// Invoices are what an import asks of the invoices (invoices.Service): what
// a sent invoice says beside its lines, frozen as it is sent, and what the
// open invoices come to, which the totals are checked against; each
// through the import's transaction.
type Invoices interface {
	SentAsFor(ctx context.Context, tx *gorm.DB, c models.Customer, currency string, id uint64) (*models.SentAs, error)
	OutstandingIn(ctx context.Context, q *gorm.DB) ([]invoices.Owed, error)
}

// Counters moves the counts of Settings › Invoices & quotes on from the
// numbers an import brought, and puts them back as an undo takes the
// import out (counters.Service).
type Counters interface {
	Imported(ctx context.Context, tx *gorm.DB, name string, held []counters.Held) (counters.Moved, error)
	Beside(ctx context.Context, tx *gorm.DB, name string, held []counters.Held, give int) (counters.Moved, []string,
		error)
	PutBack(ctx context.Context, tx *gorm.DB, m counters.Moved) (bool, error)
}

// Links makes the document links an import's earlier links lead to
// (links.Service), each through the import's transaction.
type Links interface {
	Make(ctx context.Context, tx *gorm.DB, kind string, doc uint64, email, name string) (models.DocumentLink, error)
}

// Inviter invites the people who had a login to the portal as an import
// ends (portal.Service), each as staff invite one from a customer's
// People tab, through the import's transaction.
type Inviter interface {
	InvitePerson(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, m *models.Member,
		now time.Time) error
}

// Uses are the services an import works through, and AboutRecords says
// whether Activity's entries of an action are about the business's records
// (activity.AboutRecords), which ends an import's undo.
type Uses struct {
	Invoices     Invoices
	Counters     Counters
	Links        Links
	Inviter      Inviter
	AboutRecords func(action string) bool
	// Templates are the email templates staff wrote, which undo will not
	// leave writing a custom field it takes away; nil is none.
	Templates customfields.Templates
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// Beat is how often a run says it is still running, and a run that
	// waits its turn tries again; zero means every two seconds. Tests
	// shorten it.
	Beat time.Duration
}

// Service brings records in from import files: it keeps each file while it
// is worked on, reads it, checks it, writes it, and takes it back out.
// Reading, the dry run and the import run in the background, one at a
// time, on the instance that was asked for them (Run).
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
type Service struct {
	db       *gorm.DB
	settings Settings
	uses     Uses
	now      func() time.Time
	beat     time.Duration
	log      *slog.Logger

	// mu guards the runs asked of this instance and not yet begun, and how
	// far each run under way here has come. wake tells Run that a run was
	// asked for.
	mu       sync.Mutex
	jobs     []job
	progress map[uint64]Progress
	wake     chan struct{}
}

// New returns the service.
func New(gdb *gorm.DB, st Settings, uses Uses, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	every := opts.Beat
	if every <= 0 {
		every = beat
	}
	return &Service{
		db: gdb, settings: st, uses: uses, now: now, beat: every, log: log.With("component", "imports"),
		progress: map[uint64]Progress{}, wake: make(chan struct{}, 1),
	}
}
