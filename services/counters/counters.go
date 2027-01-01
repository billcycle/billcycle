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

// Package counters numbers documents. Each kind of document has a count of
// its own, and a document takes the next number from it in the transaction
// that issues it, with the count's row locked: two documents issued at the
// same moment take one number each, in turn, and an issue that fails gives
// its number back along with everything else it did. So each number is given
// once, and none is missed.
//
// A count can be raised by hand and never lowered, which would give a number
// a second time. The numbers a raise passes over are never given, and the
// trail records them as skipped on purpose. When the business starts its
// counts again each year, a count's first number in a new year, in the
// business's time, is 1.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package counters

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
)

// ActionRaised is a count raised by hand.
const ActionRaised = "counters.raised"

// MaxNext is the highest a count can be raised to: nine digits, more than any
// business numbers, which keeps a slip of the finger from making every number
// after it twenty digits long.
const MaxNext int64 = 999_999_999

// kind is a kind of document that is numbered: its name, what lowering its
// count is refused with, and how its numbers are written, as the form and
// the fewest digits of the place in the count.
type kind struct {
	name string
	down apierr.Phrase
	form func(settings.Invoicing) (string, int)
}

// words are the kind's name as an error says it: "credit note".
func (k kind) words() string { return strings.ReplaceAll(k.name, "_", " ") }

// kinds are the kinds of document numbered, in the order Settings › Invoices
// & quotes lists them.
var kinds = []kind{
	{models.CounterInvoice, "The next invoice is already %s: a number can go up, never down.",
		func(x settings.Invoicing) (string, int) { return x.InvoiceFormat, x.InvoiceDigits }},
	{models.CounterQuote, "The next quote is already %s: a number can go up, never down.",
		func(x settings.Invoicing) (string, int) { return x.QuoteFormat, x.QuoteDigits }},
	{models.CounterCreditNote, "The next credit note is already %s: a number can go up, never down.",
		func(x settings.Invoicing) (string, int) { return x.CreditNoteFormat, x.CreditNoteDigits }},
	{models.CounterPayment, "The next payment is already %s: a number can go up, never down.",
		func(x settings.Invoicing) (string, int) { return x.PaymentFormat, x.PaymentDigits }},
}

// Kinds are the names of the kinds of document numbered, in order.
func Kinds() []string {
	names := make([]string, len(kinds))
	for i, k := range kinds {
		names[i] = k.name
	}
	return names
}

// kindNamed is the kind called name, and a refusal when there is none.
func kindNamed(name string) (kind, error) {
	for _, k := range kinds {
		if k.name == name {
			return k, nil
		}
	}
	return kind{}, apierr.NotFound("There is no %q count.", name)
}

// Settings is where the service reads how numbers are written, whether each
// year starts again at 1, and the business's time zone, which says what year
// it is.
type Settings interface {
	Current() settings.Values
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service keeps the counts.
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
	return &Service{db: gdb, settings: st, now: now, log: log.With("component", "counters")}
}

// Count is one kind's count as it stands.
type Count struct {
	Kind string
	// Year is the year the count is in, in the business's time: this year,
	// or a later one the count has given numbers in already, which it keeps,
	// so that a year's numbers are never given twice.
	Year int
	// Next is the place in the count the next document takes.
	Next int64
	// Issued is how many numbers the count has given in Year, and Skipped
	// how many a raise passed over in it.
	Issued, Skipped int64
	// RaisedAt and RaisedBy are when the count was last raised in Year, and
	// who raised it: nil and "" when it was not.
	RaisedAt *time.Time
	RaisedBy string
}

// Number is the number a document is given: its place in the count, the year
// the count was in, and what the number says, written as the form was then.
type Number struct {
	Seq  int64
	Year int
	Text string
}

// Counts are every kind's count as it stands now, in order. A kind that has
// numbered nothing yet starts at 1, and a count last moved in an earlier year
// is read as the new year leaves it. Reading writes nothing.
func (s *Service) Counts(ctx context.Context) ([]Count, error) {
	var rows []models.Counter
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the counts: %w", err)
	}
	stored := make(map[string]models.Counter, len(rows))
	for _, c := range rows {
		stored[c.Kind] = c
	}
	v := s.settings.Current()
	year := yearIn(s.now(), v.General.TimeZone)
	out := make([]Count, 0, len(kinds))
	for _, k := range kinds {
		c, ok := stored[k.name]
		if !ok {
			c = fresh(k.name, year)
		}
		out = append(out, countOf(rolled(c, year, v.Invoicing.RestartEachYear)))
	}
	return out, nil
}

// NextNumber is the number the next document of the kind named takes, as
// the count and the form stand now, for an editor to show before the
// document is issued: another document issued first takes it instead.
// Reading writes nothing.
func (s *Service) NextNumber(ctx context.Context, name string) (string, error) {
	k, err := kindNamed(name)
	if err != nil {
		return "", err
	}
	counts, err := s.Counts(ctx)
	if err != nil {
		return "", err
	}
	// Counts are in the kinds' order, every kind among them.
	c := counts[slices.Index(Kinds(), k.name)]
	form, digits := k.form(s.settings.Current().Invoicing)
	return Format(form, digits, c.Year, c.Next), nil
}

// Raise moves the count of the kind named up to next, the place the next
// document then takes. The numbers between are never given, and the trail
// records them as skipped on purpose. A count is never lowered, which would
// give a number a second time: a next at or below where the count stands is
// refused, saying where that is.
func (s *Service) Raise(ctx context.Context, by audit.Actor, name string, next int64) (Count, error) {
	k, err := kindNamed(name)
	if err != nil {
		return Count{}, err
	}
	if next > MaxNext {
		return Count{}, refused("The next number can be 999,999,999 at most.")
	}
	var (
		c    models.Counter
		from int64
	)
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		v, now := s.settings.Current(), s.now()
		var err error
		if c, err = locked(ctx, tx, k, yearIn(now, v.General.TimeZone), v.Invoicing.RestartEachYear, now); err != nil {
			return err
		}
		form, digits := k.form(v.Invoicing)
		if next <= c.Next {
			return refused(string(k.down), Format(form, digits, c.Year, c.Next))
		}
		from = c.Next
		c.Next, c.Skipped, c.RaisedAt, c.RaisedBy, c.UpdatedAt = next, c.Skipped+next-from, &now, by.Name, now
		if err := save(ctx, tx, c, k); err != nil {
			return err
		}
		// The numbers are written out as they stood, so that the entry says
		// what was skipped in the words of the day, whatever the form says
		// later.
		return audit.Record(ctx, tx, now, audit.Event{Actor: by, Action: ActionRaised, Details: map[string]any{
			"kind": k.name, "year": c.Year, "from": from, "to": next,
			"number":        Format(form, digits, c.Year, next),
			"first_skipped": Format(form, digits, c.Year, from),
			"last_skipped":  Format(form, digits, c.Year, next-1),
		}})
	})
	if err != nil {
		return Count{}, err
	}
	s.log.Info("count raised", "kind", k.name, "from", from, "to", next, "by", by.Name)
	return countOf(c), nil
}

// Issue gives the next number of the kind named to the document tx is
// issuing, and moves the count on. tx must be the transaction that issues the
// document: the count stays locked until it ends, so that a second document
// waits for this one's number to be given or given back, and the number goes
// back with everything else when the issue fails.
func (s *Service) Issue(ctx context.Context, tx *gorm.DB, name string) (Number, error) {
	k, err := kindNamed(name)
	if err != nil {
		return Number{}, err
	}
	v, now := s.settings.Current(), s.now()
	c, err := locked(ctx, tx, k, yearIn(now, v.General.TimeZone), v.Invoicing.RestartEachYear, now)
	if err != nil {
		return Number{}, err
	}
	form, digits := k.form(v.Invoicing)
	n := Number{Seq: c.Next, Year: c.Year, Text: Format(form, digits, c.Year, c.Next)}
	c.Next, c.Issued, c.UpdatedAt = c.Next+1, c.Issued+1, now
	if err := save(ctx, tx, c, k); err != nil {
		return Number{}, err
	}
	return n, nil
}

// Format writes the number at place seq in year as form says: {year} is the
// year, and {number} the place, with zeros in front to make digits.
func Format(form string, digits, year int, seq int64) string {
	return strings.NewReplacer("{year}", strconv.Itoa(year), "{number}", fmt.Sprintf("%0*d", digits, seq)).Replace(form)
}

// locked is kind k's count as it stands in year, read through tx and locked
// until tx ends, so that whatever else would move it waits its turn. A kind
// that has numbered nothing yet has its row made first, so that there is a
// row to lock; when another transaction makes it at the same moment, that one
// is waited for, and its row is the one locked.
func locked(ctx context.Context, tx *gorm.DB, k kind, year int, restart bool, now time.Time) (models.Counter, error) {
	c, err := lockedRow(ctx, tx, k.name)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		row := fresh(k.name, year)
		row.UpdatedAt = now
		if err := tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return c, fmt.Errorf("start the %s count: %w", k.words(), err)
		}
		c, err = lockedRow(ctx, tx, k.name)
	}
	if err != nil {
		return c, fmt.Errorf("read the %s count: %w", k.words(), err)
	}
	return rolled(c, year, restart), nil
}

// lockedRow is the count row of the kind named, locked for tx.
func lockedRow(ctx context.Context, tx *gorm.DB, name string) (models.Counter, error) {
	var c models.Counter
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("kind = ?", name).Take(&c).Error
	return c, err
}

// save writes c over its row: every column, the zeros and nils a new year
// leaves included, which a struct's Updates would pass over.
func save(ctx context.Context, tx *gorm.DB, c models.Counter, k kind) error {
	err := tx.WithContext(ctx).Model(&models.Counter{}).Where("kind = ?", c.Kind).Updates(map[string]any{
		"year": c.Year, "next_number": c.Next, "issued": c.Issued, "skipped": c.Skipped,
		"raised_at": c.RaisedAt, "raised_by": c.RaisedBy, "updated_at": c.UpdatedAt,
	}).Error
	if err != nil {
		return fmt.Errorf("move the %s count on: %w", k.words(), err)
	}
	return nil
}

// fresh is the count of the kind named before it has given anything, in
// year.
func fresh(name string, year int) models.Counter {
	return models.Counter{Kind: name, Year: year, Next: 1}
}

// rolled is c as it stands in year. A count last moved in an earlier year has
// given nothing in this one and been raised by nobody, and it starts at 1 when
// the business starts its counts again each year. A count in a later year
// than this one, which a business that moves its time zone back across a new
// year has, keeps its year, so that the numbers it gave are not given again.
func rolled(c models.Counter, year int, restart bool) models.Counter {
	if year <= c.Year {
		return c
	}
	c.Year, c.Issued, c.Skipped, c.RaisedAt, c.RaisedBy = year, 0, 0, nil, ""
	if restart {
		c.Next = 1
	}
	return c
}

// yearIn is the year it is at now in zone, the business's time zone, or in
// UTC when the zone is one this server does not know.
func yearIn(now time.Time, zone string) int {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	return now.In(loc).Year()
}

// countOf is c as the service gives it.
func countOf(c models.Counter) Count {
	return Count{
		Kind: c.Kind, Year: c.Year, Next: c.Next, Issued: c.Issued, Skipped: c.Skipped,
		RaisedAt: c.RaisedAt, RaisedBy: c.RaisedBy,
	}
}

// refused is a refusal of the next number typed, said under its field.
func refused(format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": "next"})
}
