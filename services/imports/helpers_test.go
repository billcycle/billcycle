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

package imports_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: the afternoon of Dec 8, 2026, in New York.
var now = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// business is a business in Vermont, with BillCycle's settings as a new
// install has them otherwise.
func business() *rules {
	v := settings.FromConfig(config.Config{})
	v.General.BusinessName = "Northwind IT"
	v.General.TimeZone = "America/New_York"
	return &rules{v: v}
}

// world is a service over a database of its own.
type world struct {
	db    *gorm.DB
	svc   *imports.Service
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
	clock := func() time.Time { return w.clock }
	w.svc = imports.New(gdb, w.rules, uses(gdb, w.rules, clock), imports.Options{Now: clock}, testsupport.Logger())
	return w
}

// uses are the invoices, the counts, the links and the portal an import
// works through, over gdb, as st has the settings, on clock.
func uses(gdb *gorm.DB, st imports.Settings, clock func() time.Time) imports.Uses {
	log := testsupport.Logger()
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		panic(err)
	}
	renderer, err := mail.NewRenderer("https://billing.northwind.example", st.Current, nil)
	if err != nil {
		panic(err)
	}
	return imports.Uses{
		Invoices: invoices.New(gdb, st, nil, invoices.Sending{}, invoices.Options{Now: clock}, log),
		Counters: counters.New(gdb, st, counters.Options{Now: clock}, log),
		Links:    links.New(gdb, keys, "https://billing.northwind.example", clock, st),
		Inviter: portal.New(gdb, portal.Options{
			Mailer: mail.NewOutbox(keys, renderer, clock), LinkURL: "https://billing.northwind.example/sign-in/link",
			Settings: st, Now: clock,
		}, log),
		AboutRecords: activity.AboutRecords,
	}
}

// alex is the Admin the tests import as.
var alex = audit.Staff(3, "Alex Rivera")

// ctx is the tests' context, which never ends.
var ctx = context.Background()

// wantCode fails the test unless err is an apierr.Error with code.
func wantCode(t *testing.T, err error, code apierr.Code) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
}

// wantInjected fails the test unless err is the failure a test injected.
func wantInjected(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, testsupport.ErrInjected) {
		t.Fatalf("err = %v, want the injected failure", err)
	}
}
