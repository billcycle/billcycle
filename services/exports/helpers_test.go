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

package exports_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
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
	svc   *exports.Service
	rules *rules
}

// newWorld is a world whose files are kept in parts of partSize, or of
// models.FilePartSize when it is 0.
func newWorld(t *testing.T, partSize int) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	w := &world{db: gdb, rules: business()}
	w.svc = exports.New(gdb, w.rules, sources(t, gdb, w.rules), exports.Options{
		Now: func() time.Time { return now }, Beat: 10 * time.Millisecond, PartSize: partSize, Version: "test",
	}, testsupport.Logger())
	return w
}

// clock is the tests' clock, as the services an export reads take one.
func clock() time.Time { return now }

// sources are what an export reads beside the records, over gdb, as st has
// the settings.
func sources(t *testing.T, gdb *gorm.DB, st *rules) exports.Sources {
	t.Helper()
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	log := testsupport.Logger()
	invoiceService := invoices.New(gdb, st, nil, invoices.Sending{Documents: docs}, invoices.Options{Now: clock}, log)
	paymentService := payments.New(gdb, st, counters.New(gdb, st, counters.Options{Now: clock}, log),
		payments.Receipts{Documents: docs}, payments.Options{Now: clock}, log)
	return exports.Sources{
		Documents: mail.Drawers{
			models.LinkInvoice: invoiceService,
			models.LinkReceipt: paymentService,
			models.DocumentCreditNote: creditnotes.New(gdb, st, creditnotes.Needs{Documents: docs},
				creditnotes.Options{Now: clock}, log),
			models.LinkQuote: quotes.New(gdb, st, quotes.Needs{Documents: docs, Lines: invoiceService},
				quotes.Options{Now: clock}, log),
		},
		Words:         docs,
		Customers:     customers.New(gdb, st, customers.Options{Now: clock}, log),
		Autopay:       paymentService,
		Subscriptions: subscriptions.New(gdb, st, nil, subscriptions.Options{Now: clock}, log),
	}
}

// imported imports the sample import file into w's database, as Alex
// Rivera, the business being in Vermont: eight customers and what each of
// them has, of every kind, made by Alex and Sam Ortiz, who are on the team.
func (w *world) imported(t *testing.T) {
	t.Helper()
	run := w.importFile(t, imports.Sample(), false)
	if run.Import == 0 || run.Result.Problems.Count() != 0 {
		t.Fatalf("the sample was not imported: %+v", run.Result.Problems)
	}
}

// team adds the two members of staff the sample's records name to w's
// team, once, and is Alex Rivera, its Admin, as the trail names him.
func (w *world) team(t *testing.T) audit.Actor {
	t.Helper()
	var had models.Staff
	if err := w.db.Where("username = ?", "alex").Limit(1).Find(&had).Error; err != nil {
		t.Fatal(err)
	}
	if had.ID != 0 {
		return audit.Staff(had.ID, had.Name)
	}
	var by audit.Actor
	for _, st := range []models.Staff{
		{Username: "alex", Name: "Alex Rivera", Email: "alex@northwind.example", Role: models.RoleAdmin},
		{Username: "sortiz", Name: "Sam Ortiz", Email: "sam@northwind.example", Role: models.RoleBilling},
	} {
		st.CreatedAt, st.UpdatedAt = now, now
		if err := w.db.Create(&st).Error; err != nil {
			t.Fatal(err)
		}
		if st.Username == "alex" {
			by = audit.Staff(st.ID, st.Name)
		}
	}
	return by
}

// importFile imports the import file data into w's database, as Alex
// Rivera, once his team is there, or works its import out and keeps
// nothing when dryRun is set, and is what came of it.
func (w *world) importFile(t *testing.T, data []byte, dryRun bool) *imports.DirectRun {
	t.Helper()
	by := w.team(t)
	log := testsupport.Logger()
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := mail.NewRenderer("https://billing.northwind.example", w.rules.Current, nil)
	if err != nil {
		t.Fatal(err)
	}
	uses := imports.Uses{
		Invoices: invoices.New(w.db, w.rules, nil, invoices.Sending{}, invoices.Options{Now: clock}, log),
		Counters: counters.New(w.db, w.rules, counters.Options{Now: clock}, log),
		Links:    links.New(w.db, keys, "https://billing.northwind.example", clock, w.rules),
		Inviter: portal.New(w.db, portal.Options{
			Mailer: mail.NewOutbox(keys, renderer, clock), LinkURL: "https://billing.northwind.example/sign-in/link",
			Settings: w.rules, Now: clock,
		}, log),
		AboutRecords: activity.AboutRecords,
	}
	svc := imports.New(w.db, w.rules, uses, imports.Options{Now: clock}, log)
	run, err := svc.RunDirect(ctx, imports.Direct{Name: imports.SampleName, Data: data, By: by, DryRun: dryRun})
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// everything makes an export of everything, and is what its file holds, by
// the name of each file in it.
func (w *world) everything(t *testing.T) map[string][]byte {
	t.Helper()
	w.running(t)
	e, err := w.svc.Everything(ctx, alex, utils.English)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.waitFor(t, e.ID); got.Status != models.ExportMade {
		t.Fatalf("the export is %s: %s", got.Status, got.Problem)
	}
	return unzip(t, w.download(t, e.ID))
}

// unzip is what the ZIP data holds, by the name of each file in it.
func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string][]byte, len(z.File))
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = b
	}
	return out
}

// rows are the rows of the CSV file data, its head first, read as a
// spreadsheet reads it once it has taken the byte order mark as UTF-8's.
func rows(t *testing.T, data []byte) [][]string {
	t.Helper()
	text, ok := strings.CutPrefix(string(data), "\uFEFF")
	if !ok {
		t.Fatalf("the file does not start with the byte order mark: %q", data[:min(len(data), 16)])
	}
	out, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// alex is the Admin the tests export as.
var alex = audit.Staff(3, "Alex Rivera")

// ctx is the tests' context, which never ends.
var ctx = context.Background()

// wantCode fails the test unless err is an apierr.Error with code.
func wantCode(t *testing.T, err error, code apierr.Code) *apierr.Error {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
	return e
}

// running runs the service's maker until the test ends.
func (w *world) running(t *testing.T) {
	t.Helper()
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.svc.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
}

// waitFor waits until the export with id is no longer being made, and is
// it as it then stands. One of everything draws every PDF there is, which
// takes a busy machine minutes with the race detector on.
func (w *world) waitFor(t *testing.T, id uint64) *models.Export {
	t.Helper()
	deadline := time.Now().Add(5 * time.Minute)
	for {
		e, err := w.svc.One(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if e.Status != models.ExportMaking {
			return e
		}
		if time.Now().After(deadline) {
			t.Fatalf("export %d is still being made after five minutes: %d of %d", id, e.Done, e.Total)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// download is the file of the export with id, whole, read as a download
// reads it.
func (w *world) download(t *testing.T, id uint64) []byte {
	t.Helper()
	f, err := exports.OpenFile(ctx, w.svc, id)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f.Body)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(data)) != f.Size {
		t.Fatalf("read %d bytes of a file of %d", len(data), f.Size)
	}
	return data
}

// members are the names of what the ZIP data holds, in its order.
func members(t *testing.T, data []byte) []string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(z.File))
	for _, f := range z.File {
		out = append(out, f.Name)
	}
	return out
}

// parts are the part numbers kept for the export with id.
func (w *world) parts(t *testing.T, id uint64) []int {
	t.Helper()
	var nos []int
	if err := w.db.Model(&models.FilePart{}).Where("owner_kind = ? AND owner_id = ?", models.FilePartExport, id).
		Order("part_no").Pluck("part_no", &nos).Error; err != nil {
		t.Fatal(err)
	}
	return nos
}
