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
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// The tests' clock: the afternoon of Dec 8, 2026, in New York.
var testNow = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// testRules are the business's settings as a test has them.
type testRules struct{ v settings.Values }

func (r *testRules) Current() settings.Values { return r.v }

// lab is a service over a database of its own, for the tests that work an
// import out piece by piece, with Alex Rivera on Team to import as.
type lab struct {
	db    *gorm.DB
	svc   *Service
	rules *testRules
	alex  audit.Actor
	// links are the links the import makes for earlier links, as the site
	// reads them.
	links *links.Service
	// inviter is the portal, as it invites the people who had a login.
	inviter *portal.Service
}

func newLab(t *testing.T) *lab {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	v := settings.FromConfig(config.Config{})
	v.General.BusinessName, v.General.TimeZone = "Northwind IT", "America/New_York"
	l := &lab{db: gdb, rules: &testRules{v: v}}
	clock := func() time.Time { return testNow }
	log := testsupport.Logger()
	keys := testKeys(t)
	l.links = links.New(gdb, keys, "https://billing.northwind.example", clock, l.rules)
	renderer, err := mail.NewRenderer("https://billing.northwind.example", l.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.inviter = portal.New(gdb, portal.Options{
		Mailer: mail.NewOutbox(keys, renderer, clock), LinkURL: "https://billing.northwind.example/sign-in/link",
		Settings: l.rules, Now: clock,
	}, log)
	l.svc = New(gdb, l.rules, Uses{
		Invoices:     invoices.New(gdb, l.rules, nil, invoices.Sending{}, invoices.Options{Now: clock}, log),
		Counters:     counters.New(gdb, l.rules, counters.Options{Now: clock}, log),
		Links:        l.links,
		Inviter:      l.inviter,
		AboutRecords: aboutRecords,
	}, Options{Now: clock}, log)
	alex := models.Staff{
		Username: "alex", Name: "Alex Rivera", Email: "alex@northwind.example", Role: models.RoleAdmin,
		CreatedAt: testNow, UpdatedAt: testNow,
	}
	if err := gdb.Create(&alex).Error; err != nil {
		t.Fatal(err)
	}
	l.alex = audit.Staff(alex.ID, alex.Name)
	return l
}

// testKeys are the keys the tests' links are signed with.
func testKeys(t *testing.T) *secrets.Secrets {
	t.Helper()
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// aboutRecords is activity.AboutRecords, which these tests cannot import,
// as the trail's areas name the imports' own actions: sign-ins, the
// settings and the imports are not about records, and the rest are.
func aboutRecords(action string) bool {
	return !strings.HasPrefix(action, "staff.") && !strings.HasPrefix(action, "settings.") &&
		!strings.HasPrefix(action, "data.")
}

// sample is the sample file, read, for a test to change before writing it
// again (fileOf).
func sample(t *testing.T) *importfile.File {
	t.Helper()
	f, ps := importfile.Read(Sample())
	if ps.Count() > 0 {
		t.Fatalf("the sample: %v", ps.List)
	}
	return f
}

// fileOf is f as an import file.
func fileOf(t *testing.T, f *importfile.File) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := importfile.Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// errKept rolls back the transaction a test writes in, once it has looked.
var errKept = errors.New("kept")

// workOut reads data as choices say and works its import out: checked, and
// unless that stops it, written in a transaction that look, when given, is
// handed before it is rolled back.
func (l *lab) workOut(t *testing.T, data []byte, choices Choices, look func(tx *gorm.DB, w *work)) *work {
	t.Helper()
	w, err := l.tryWorkOut(data, choices, look)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (l *lab) tryWorkOut(data []byte, choices Choices, look func(tx *gorm.DB, w *work)) (*work, error) {
	ctx := context.Background()
	b, ps, err := FileSource().Read(ctx, Staged{Data: data}, choices)
	if err != nil {
		return nil, err
	}
	if ps.Count() > 0 {
		return nil, errors.New(ps.List[0].String())
	}
	w := l.svc.newWork(b, l.alex)
	if err := w.check(ctx); err != nil {
		return w, err
	}
	if w.problems.Count() > 0 {
		return w, nil
	}
	err = db.WithTx(ctx, l.db, 0, func(tx *gorm.DB) error {
		if err := w.write(ctx, tx); err != nil {
			return err
		}
		if look != nil {
			look(tx, w)
		}
		return errKept
	})
	if errors.Is(err, errKept) {
		return w, nil
	}
	return w, err
}

// said are the problems w noted, as the page lists them.
func said(w *work) string {
	var out []string
	for _, p := range w.problems.List {
		out = append(out, p.String())
	}
	return strings.Join(out, "\n")
}

// warning is the warning w gave with code, or nil.
func warning(w *work, code string) *Warning {
	for _, x := range w.warnings {
		if x.Code == code {
			return x
		}
	}
	return nil
}

// unlinked is how many records w said named what link names, left out: 0
// for none.
func unlinked(w *work, link string) int {
	for _, x := range w.warnings {
		if x.Code == WarnUnlinked && x.Values["link"] == link {
			return x.Count
		}
	}
	return 0
}
