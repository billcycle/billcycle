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

package counters_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: ten in the morning in New York, on December 8,
// 2026.
var now = time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business numbers its invoices as a first start leaves it, INV-2026-0001
// on, starting again each year in New York's time.
func business() *rules {
	return &rules{v: settings.Values{
		General:   settings.General{TimeZone: "America/New_York"},
		Invoicing: settings.Invoicing{InvoiceFormat: "INV-{year}-{number}", InvoiceDigits: 4, RestartEachYear: true},
	}}
}

// world is a service over a database of its own.
type world struct {
	db    *gorm.DB
	svc   *counters.Service
	rules *rules
	// clock is what the service's clock says; a test moves it on.
	clock time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: business(), clock: now}
	w.svc = counters.New(gdb, w.rules, counters.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	return w
}

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// issue gives the next invoice number in a transaction of its own, as
// sending an invoice will, failing the test if it cannot.
func (w *world) issue(t *testing.T) counters.Number {
	t.Helper()
	n, err := w.tryIssue(t)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// tryIssue gives the next invoice number in a transaction of its own.
func (w *world) tryIssue(t *testing.T) (counters.Number, error) {
	t.Helper()
	var n counters.Number
	err := db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		n, err = w.svc.Issue(t.Context(), tx, models.CounterInvoice)
		return err
	})
	return n, err
}

// count is the invoice count as Settings shows it.
func (w *world) count(t *testing.T) counters.Count {
	t.Helper()
	cs, err := w.svc.Counts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// One count of each kind, in the order the kinds are listed, the
	// invoices' first.
	kinds := make([]string, len(cs))
	for i, c := range cs {
		kinds[i] = c.Kind
	}
	if !slices.Equal(kinds, counters.Kinds()) || kinds[0] != models.CounterInvoice {
		t.Fatalf("counts = %+v, want one of each kind, the invoices' first", cs)
	}
	return cs[0]
}

// rows are the counters table.
func (w *world) rows(t *testing.T) []models.Counter {
	t.Helper()
	var rows []models.Counter
	if err := w.db.Order("kind").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// entries are the activity entries, the first first.
func (w *world) entries(t *testing.T) []models.Activity {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// snapshot is everything the service writes, as text, to tell whether a
// failure changed any of it.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	rows, err := json.Marshal(w.rows(t))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s\n%d entries", rows, len(w.entries(t)))
}
