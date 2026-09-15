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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/testsupport"
)

// staged uploads data as Alex Rivera, for this instance to read next.
func (l *lab) staged(t *testing.T, data []byte) *models.Import {
	t.Helper()
	imp, err := l.svc.Stage(context.Background(), l.alex, Upload{Name: "billcycle-import.zip", Data: data})
	if err != nil {
		t.Fatal(err)
	}
	return imp
}

// drain makes every run asked of the service, one after another, as Run
// would, through ctx.
func (l *lab) drain(ctx context.Context) {
	for j, ok := l.svc.next(); ok; j, ok = l.svc.next() {
		l.svc.do(ctx, j)
	}
}

// failingWhile does do with the statements faults describe failing, and
// lets them through again once it is done.
func failingWhile(t *testing.T, gdb *gorm.DB, do func(), faults ...testsupport.Fault) {
	t.Helper()
	t.Run("failing", func(t *testing.T) {
		for _, f := range faults {
			testsupport.Fail(t, gdb, f)
		}
		do()
	})
}

// counted is data uploaded and read, ready for its dry run.
func (l *lab) counted(t *testing.T, data []byte) models.Import {
	t.Helper()
	imp := l.staged(t, data)
	l.drain(context.Background())
	return l.want(t, imp.ID, models.ImportCounted)
}

// ready is data uploaded, read and through its dry run, ready to import.
func (l *lab) ready(t *testing.T, data []byte) models.Import {
	t.Helper()
	imp := l.counted(t, data)
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	return l.want(t, imp.ID, models.ImportReady)
}

// row is the import with id as it is kept.
func (l *lab) row(t *testing.T, id uint64) models.Import {
	t.Helper()
	var imp models.Import
	if err := l.db.Take(&imp, id).Error; err != nil {
		t.Fatal(err)
	}
	return imp
}

// want is the import with id, which must be in status.
func (l *lab) want(t *testing.T, id uint64, status string) models.Import {
	t.Helper()
	imp := l.row(t, id)
	if imp.Status != status {
		t.Fatalf("the import is %s (%s), want %s", imp.Status, imp.Problem, status)
	}
	return imp
}

// set changes the import with id past the service.
func (l *lab) set(t *testing.T, id uint64, cols map[string]any) {
	t.Helper()
	if err := l.db.Model(&models.Import{}).Where("id = ?", id).Updates(cols).Error; err != nil {
		t.Fatal(err)
	}
}

// rows is how many rows table holds.
func (l *lab) rows(t *testing.T, table string) int64 {
	t.Helper()
	var n int64
	if err := l.db.Table(table).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// resultOf is the result imp keeps.
func resultOf(t *testing.T, imp models.Import) Result {
	t.Helper()
	var r Result
	if err := json.Unmarshal([]byte(imp.Result), &r); err != nil {
		t.Fatalf("result %q: %v", imp.Result, err)
	}
	return r
}

// The sample's records, kind by kind, as the page lists them.
var sampleBrought = []Brought{
	{Kind: "customers", Count: 8}, {Kind: "invoices", Count: 20}, {Kind: "payments", Count: 13},
	{Kind: "quotes", Count: 5}, {Kind: "subscriptions", Count: 9}, {Kind: "products", Count: 6},
	{Kind: "tax_rates", Count: 3}, {Kind: "projects", Count: 5}, {Kind: "custom_fields", Count: 8},
	{Kind: "credit_notes", Count: 3}, {Kind: "refunds", Count: 2}, {Kind: "time_entries", Count: 35},
}

func TestADryRunWritesNothingAndTheImportKeepsIt(t *testing.T) {
	l := newLab(t)
	ready := l.ready(t, Sample())
	if ready.DryRunKey != dryRunKey(ready.FileSHA256, Choices{}) || ready.DryRunBy != "Alex Rivera" ||
		ready.DryRunAt == nil || ready.RunningKey != nil || ready.Choices != "{}" {
		t.Errorf("ready: key %q, by %q at %v, running %v, choices %s", ready.DryRunKey, ready.DryRunBy, ready.DryRunAt,
			ready.RunningKey, ready.Choices)
	}
	r := resultOf(t, ready)
	if r.Problems.Count() > 0 || !reflect.DeepEqual(r.Brought, sampleBrought) ||
		!reflect.DeepEqual(r.Open, []Open{{Currency: "USD", Outstanding: 923665, Count: 6}}) || len(r.Warnings) == 0 {
		t.Errorf("the dry run came to %+v", r)
	}
	for _, table := range []string{"customers", "invoices", "payments", "import_rows", "activity"} {
		if n := l.rows(t, table); n != 0 {
			t.Errorf("the dry run left %d rows in %s", n, table)
		}
	}
	if n := l.rows(t, "file_parts"); n == 0 {
		t.Error("the dry run deleted the file")
	}

	if _, err := l.svc.Import(context.Background(), l.alex, ready.ID, ready.DryRunKey); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	done := l.want(t, ready.ID, models.ImportImported)
	if done.ImportedAt == nil || done.ImportedBy != "Alex Rivera" || done.StagedUntil != nil || done.RunningKey != nil {
		t.Errorf("imported at %v by %q, staged until %v, running %v", done.ImportedAt, done.ImportedBy,
			done.StagedUntil, done.RunningKey)
	}
	var moved []counters.Moved
	if err := json.Unmarshal([]byte(done.CountersBefore), &moved); err != nil || len(moved) != 4 ||
		moved[0].Kind != models.CounterInvoice || moved[0].After.Next != 18 ||
		moved[1].Kind != models.CounterQuote || moved[1].After.Next != 9 ||
		moved[2].Kind != models.CounterCreditNote || moved[2].After.Next != 4 {
		t.Errorf("counters before: %s (%v)", done.CountersBefore, err)
	}
	var before map[string]uint64
	if err := json.Unmarshal([]byte(done.IDsBefore), &before); err != nil || len(before) != len(carried) {
		t.Errorf("IDs before: %s (%v)", done.IDsBefore, err)
	}
	if r := resultOf(t, done); !reflect.DeepEqual(r.Brought, sampleBrought) {
		t.Errorf("brought %+v", r.Brought)
	}
	if n := l.rows(t, "customers"); n != 8 {
		t.Errorf("imported %d customers", n)
	}
	if n := l.rows(t, "file_parts"); n != 0 {
		t.Errorf("the file keeps %d parts", n)
	}
	var noted int64
	if err := l.db.Model(&models.ImportRow{}).Where("import_id = ?", done.ID).Count(&noted).Error; err != nil ||
		noted == 0 {
		t.Errorf("noted %d rows (%v)", noted, err)
	}
	var entries []models.Activity
	if err := l.db.Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Action != ActionImported || entries[0].ActorName != "Alex Rivera" {
		t.Fatalf("activity: %+v", entries)
	}
	var details struct {
		File    string    `json:"file"`
		Brought []Brought `json:"brought"`
		TookMs  *int64    `json:"took_ms"`
	}
	if err := json.Unmarshal([]byte(entries[0].Details), &details); err != nil || details.File != "billcycle-import.zip" ||
		!reflect.DeepEqual(details.Brought, sampleBrought) || details.TookMs == nil {
		t.Errorf("details %s (%v)", entries[0].Details, err)
	}
}

func TestTheRunnerRunsWhatItIsAskedFor(t *testing.T) {
	l := newLab(t)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		l.svc.Run(ctx)
	}()
	defer func() {
		cancel()
		<-stopped
	}()
	imp := l.staged(t, Sample())
	l.until(t, imp.ID, models.ImportCounted)
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{Leave: []string{"payments"}}); err != nil {
		t.Fatal(err)
	}
	ready := l.until(t, imp.ID, models.ImportReady)
	if ready.DryRunKey != dryRunKey(ready.FileSHA256, Choices{Leave: []string{"payments"}}) {
		t.Errorf("key %q", ready.DryRunKey)
	}
}

// until waits for the import with id to be in status, which a runner in
// the background puts it in.
func (l *lab) until(t *testing.T, id uint64, status string) models.Import {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); ; {
		imp := l.row(t, id)
		if imp.Status == status {
			return imp
		}
		if time.Now().After(deadline) {
			t.Fatalf("the import is %s, want %s", imp.Status, status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestADryRunOfOtherChoicesIsANewDryRun(t *testing.T) {
	l := newLab(t)
	ready := l.ready(t, Sample())
	leave := Choices{Leave: []string{"payments", "products", "payments"}}
	if _, err := l.svc.DryRun(context.Background(), l.alex, ready.ID, leave); err != nil {
		t.Fatal(err)
	}
	if got := l.want(t, ready.ID, models.ImportWaiting); got.DryRunKey != "" {
		t.Errorf("the earlier dry run's key is kept: %q", got.DryRunKey)
	}
	l.drain(context.Background())
	again := l.want(t, ready.ID, models.ImportReady)
	if again.DryRunKey != dryRunKey(again.FileSHA256, Choices{Leave: []string{"products", "payments"}}) {
		t.Errorf("key %q", again.DryRunKey)
	}
	_, err := l.svc.Import(context.Background(), l.alex, ready.ID, ready.DryRunKey)
	if e, ok := apierr.As(err); !ok || e.Message != "Do a dry run of these choices first." {
		t.Errorf("importing by the earlier key: %v", err)
	}
	if _, err := l.svc.Import(context.Background(), l.alex, ready.ID, again.DryRunKey); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	l.want(t, ready.ID, models.ImportImported)
	if n := l.rows(t, "payments"); n != 0 {
		t.Errorf("payments left out: %d imported", n)
	}
	if n := l.rows(t, "products"); n != 0 {
		t.Errorf("products left out: %d imported", n)
	}
}

func TestADryRunKnowsItsChoicesAnyWay(t *testing.T) {
	a := dryRunKey("sum", Choices{Leave: []string{"payments", "products"}})
	if b := dryRunKey("sum", Choices{Leave: []string{"products", "payments", "products"}}); a != b {
		t.Errorf("the same choices made otherwise: %s, %s", a, b)
	}
	if b := dryRunKey("other", Choices{Leave: []string{"payments", "products"}}); a == b {
		t.Error("another file has the same key")
	}
	if b := dryRunKey("sum", Choices{}); a == b {
		t.Error("other choices have the same key")
	}
	if b := dryRunKey("sum", Choices{Leave: []string{"payments", "products"}, LeaveLinks: true}); a == b {
		t.Error("leaving the earlier links out has the same key")
	}
	// Choices that keep the earlier links are known as they were before
	// the links could be left out.
	h := sha256.Sum256([]byte("sum\n" + `{"leave":["payments","products"]}`))
	if a != hex.EncodeToString(h[:]) {
		t.Errorf("the key is %s", a)
	}
}

// The import is of its dry run's choices, the earlier links' too: it is
// refused by the key of a dry run of others, and brings what its own left
// out none of.
func TestTheImportIsOfItsDryRunsChoices(t *testing.T) {
	ctx := context.Background()
	l := newLab(t)
	ready := l.ready(t, Sample())
	if _, err := l.svc.DryRun(ctx, l.alex, ready.ID, Choices{LeaveLinks: true}); err != nil {
		t.Fatal(err)
	}
	l.drain(ctx)
	again := l.want(t, ready.ID, models.ImportReady)
	if again.DryRunKey == ready.DryRunKey || again.Choices != `{"leave_links":true}` ||
		!l.get(t, ready.ID).Choices.LeaveLinks {
		t.Fatalf("the dry run is %q of %s", again.DryRunKey, again.Choices)
	}
	_, err := l.svc.Import(ctx, l.alex, ready.ID, ready.DryRunKey)
	if e, ok := apierr.As(err); !ok || e.Message != "Do a dry run of these choices first." {
		t.Errorf("importing by the earlier key: %v", err)
	}
	if _, err := l.svc.Import(ctx, l.alex, ready.ID, again.DryRunKey); err != nil {
		t.Fatal(err)
	}
	l.drain(ctx)
	l.want(t, ready.ID, models.ImportImported)
	for _, table := range []string{"document_links", "earlier_links"} {
		if n := l.rows(t, table); n != 0 {
			t.Errorf("%d rows in %s", n, table)
		}
	}
}

func TestDryRunRefuses(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cols    map[string]any
		choices Choices
		code    apierr.Code
		says    string
	}{
		{"while it is read", map[string]any{"status": models.ImportCounting}, Choices{}, apierr.CodeConflict,
			"still reading"},
		{"while it waits", map[string]any{"status": models.ImportWaiting}, Choices{}, apierr.CodeConflict,
			"An import is running"},
		{"during a dry run", map[string]any{"status": models.ImportDryRunning}, Choices{}, apierr.CodeConflict,
			"An import is running"},
		{"while it imports", map[string]any{"status": models.ImportImporting}, Choices{}, apierr.CodeConflict,
			"An import is running"},
		{"while it is undone", map[string]any{"status": models.ImportUndoing}, Choices{}, apierr.CodeConflict,
			"An import is running"},
		{"once imported", map[string]any{"status": models.ImportImported}, Choices{}, apierr.CodeConflict,
			"can no longer have a dry run"},
		{"once cancelled", map[string]any{"status": models.ImportCancelled}, Choices{}, apierr.CodeConflict,
			"can no longer have a dry run"},
		{"once undone", map[string]any{"status": models.ImportUndone}, Choices{}, apierr.CodeConflict,
			"can no longer have a dry run"},
		{"a file never read", map[string]any{"status": models.ImportProblems, "found": ""}, Choices{},
			apierr.CodeConflict, "This file cannot be read"},
		{"a reading that failed", map[string]any{"status": models.ImportFailed, "found": ""}, Choices{},
			apierr.CodeConflict, "This file cannot be read"},
		{"a kind the file does not hold", map[string]any{}, Choices{Leave: []string{"expenses"}},
			apierr.CodeValidation, "The file holds no expenses to leave out."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.counted(t, Sample())
			l.set(t, imp.ID, tc.cols)
			_, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, tc.choices)
			if e, ok := apierr.As(err); !ok || e.Code != tc.code || !strings.Contains(e.Message, tc.says) {
				t.Errorf("err = %v, want %s saying %q", err, tc.code, tc.says)
			}
		})
	}
	t.Run("an import there is not", func(t *testing.T) {
		l := newLab(t)
		_, err := l.svc.DryRun(context.Background(), l.alex, 99, Choices{})
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeNotFound {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("what was found, unreadable", func(t *testing.T) {
		l := newLab(t)
		imp := l.counted(t, Sample())
		l.set(t, imp.ID, map[string]any{"found": "{"})
		if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err == nil {
			t.Error("a dry run of what cannot be read")
		}
	})
}

func TestImportRefuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		cols map[string]any
		key  string
		says string
	}{
		{"before a dry run", map[string]any{"status": models.ImportCounted, "dry_run_key": ""}, "",
			"Do a dry run of these choices first."},
		{"by another key", map[string]any{}, "other", "Do a dry run of these choices first."},
		{"after a dry run with problems", map[string]any{"status": models.ImportProblems}, "",
			"Do a dry run of these choices first."},
		{"while another runs", map[string]any{"status": models.ImportWaiting}, "", "An import is running"},
		{"while it imports", map[string]any{"status": models.ImportImporting}, "", "An import is running"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.ready(t, Sample())
			l.set(t, imp.ID, tc.cols)
			key := tc.key
			if key == "" {
				key = imp.DryRunKey
			}
			_, err := l.svc.Import(context.Background(), l.alex, imp.ID, key)
			if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict || !strings.Contains(e.Message, tc.says) {
				t.Errorf("err = %v, want %q", err, tc.says)
			}
		})
	}
	t.Run("an import there is not", func(t *testing.T) {
		l := newLab(t)
		_, err := l.svc.Import(context.Background(), l.alex, 99, "key")
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeNotFound {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("choices that cannot be read", func(t *testing.T) {
		l := newLab(t)
		imp := l.ready(t, Sample())
		l.set(t, imp.ID, map[string]any{"choices": "{"})
		if _, err := l.svc.Import(context.Background(), l.alex, imp.ID, imp.DryRunKey); err == nil {
			t.Error("an import of choices that cannot be read")
		}
	})
}

// On SQLite, which holds every other change while an import writes, a file
// that took longer than 20 seconds to write in its dry run is imported with
// the command instead.
func TestTheSQLiteBound(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ms      int64
		refused bool
	}{
		{"20 seconds", 20_000, false},
		{"25 seconds", 25_000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.ready(t, Sample())
			l.set(t, imp.ID, map[string]any{"dry_run_ms": tc.ms})
			_, err := l.svc.Import(context.Background(), l.alex, imp.ID, imp.DryRunKey)
			if !tc.refused || !db.SingleWriter(l.db) {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Message != "This file takes 25 seconds to write, and BillCycle on SQLite holds every other "+
				"change meanwhile. Import it with the command, with BillCycle stopped, or move to PostgreSQL first." {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestSpoken(t *testing.T) {
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{0, "less than a second"},
		{400 * time.Millisecond, "less than a second"},
		{time.Second, "1 second"},
		{20*time.Second + 400*time.Millisecond, "20 seconds"},
		{time.Minute, "1 minute"},
		{72 * time.Second, "1 minute 12 seconds"},
		{125 * time.Second, "2 minutes 5 seconds"},
	} {
		if got := Spoken(tc.d); got != tc.want {
			t.Errorf("Spoken(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestADryRunWithProblems(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	usd := f.Manifest.Totals.Invoices["USD"]
	usd.Total = "1.00"
	f.Manifest.Totals.Invoices["USD"] = usd
	imp := l.counted(t, fileOf(t, f))
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	got := l.want(t, imp.ID, models.ImportProblems)
	r := resultOf(t, got)
	if got.DryRunKey != "" || got.DryRunAt == nil || r.Problems.Count() != 1 ||
		r.Problems.List[0].File != "manifest.json" {
		t.Errorf("key %q at %v, problems %+v", got.DryRunKey, got.DryRunAt, r.Problems)
	}
	if n := l.rows(t, "customers"); n != 0 {
		t.Errorf("%d customers written", n)
	}
}

func TestADryRunIntoABillCycleNoLongerEmpty(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	if err := l.db.Create(&models.Customer{Name: "Harbor & Pine Dental", Slug: "harbor-pine-dental", UpdatedAt: testNow}).
		Error; err != nil {
		t.Fatal(err)
	}
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	r := resultOf(t, l.want(t, imp.ID, models.ImportProblems))
	want := "BillCycle already holds customers or documents, and an import file goes only into an empty BillCycle. " +
		"Add records beside them from a CSV file."
	if r.Problems.Count() != 1 || r.Problems.List[0].String() != want {
		t.Errorf("problems %+v", r.Problems)
	}
}

func TestARunWaitsItsTurn(t *testing.T) {
	l := newLab(t)
	l.svc.beat = 5 * time.Millisecond
	imp := l.counted(t, Sample())
	// Another import's run holds the right to run, as one on another
	// server would, saying it runs.
	run := models.ImportRunning
	other := models.Import{
		Source: models.ImportSourceFile, Status: models.ImportImporting, FileName: "other.zip", StartedBy: "Sam Ortiz",
		RunningKey: &run, HeartbeatAt: &testNow, CreatedAt: testNow, UpdatedAt: testNow,
	}
	if err := l.db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	// Each beat it waits, the run's claim is refused by the index on the
	// right to run, which is how it learns another holds it, and no error
	// in the server's log.
	failed := testsupport.Failures(t, l.db)
	done := make(chan struct{})
	go func() {
		defer close(done)
		l.drain(context.Background())
	}()
	time.Sleep(50 * time.Millisecond)
	l.want(t, imp.ID, models.ImportWaiting)
	l.set(t, other.ID, map[string]any{"status": models.ImportImported, "running_key": nil})
	<-done
	l.want(t, imp.ID, models.ImportReady)
	testsupport.Answered(t, failed())
}

func TestARunGivenUpWhileItWaits(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	if err := l.svc.Cancel(context.Background(), imp.ID); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	if got := l.want(t, imp.ID, models.ImportCancelled); got.Result != "" {
		t.Errorf("the run kept %s", got.Result)
	}
}

func TestAClaimThatFails(t *testing.T) {
	l := newLab(t)
	l.svc.beat = 5 * time.Millisecond
	imp := l.counted(t, Sample())
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Update, Table: "imports"})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	j, _ := l.svc.next()
	if l.svc.claim(ctx, j) {
		t.Error("claimed through a failing database")
	}
}

// failStale fails a run whose server stopped with it, which says nothing
// for longer than two minutes; on SQLite, whose database is one server's,
// that is done as the server starts, and never while it runs.
func TestAStaleRunIsFailed(t *testing.T) {
	l := newLab(t)
	run := models.ImportRunning
	long := testNow.Add(-3 * time.Minute)
	keep := func(status string, key *string, heard time.Time) uint64 {
		imp := models.Import{
			Source: models.ImportSourceFile, Status: status, FileName: "x.zip", StartedBy: "Sam Ortiz", RunningKey: key,
			HeartbeatAt: &heard, CreatedAt: testNow, UpdatedAt: testNow,
		}
		if err := l.db.Create(&imp).Error; err != nil {
			t.Fatal(err)
		}
		return imp.ID
	}
	gone, waits, lively := keep(models.ImportImporting, &run, long), keep(models.ImportWaiting, nil, long),
		keep(models.ImportDryRunning, nil, testNow)
	if err := l.svc.failStale(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint64{gone, waits} {
		got := l.row(t, id)
		if db.SingleWriter(l.db) {
			if got.Status == models.ImportFailed {
				t.Errorf("SQLite failed a run while running")
			}
			continue
		}
		if got.Status != models.ImportFailed || got.Problem != stopped || got.RunningKey != nil {
			t.Errorf("a stale run is %s (%q), running %v", got.Status, got.Problem, got.RunningKey)
		}
	}
	if got := l.row(t, lively); got.Status != models.ImportDryRunning {
		t.Errorf("a run that spoke lately is %s", got.Status)
	}
}

// staleReads is how many reads of the imports the look for stopped runs
// (failStale) makes before what follows it, when it finds none: none on
// SQLite, which looks only as it starts, and one elsewhere.
func staleReads(gdb *gorm.DB) int {
	if db.SingleWriter(gdb) {
		return 0
	}
	return 1
}

// stopped keeps a dry run its server stopped with an hour ago, still
// holding the right to run.
func (l *lab) stopped(t *testing.T) uint64 {
	t.Helper()
	run := models.ImportRunning
	heard := testNow.Add(-time.Hour)
	imp := models.Import{
		Source: models.ImportSourceFile, Status: models.ImportDryRunning, FileName: "x.zip", StartedBy: "Sam Ortiz",
		RunningKey: &run, HeartbeatAt: &heard, CreatedAt: testNow, UpdatedAt: testNow,
	}
	if err := l.db.Create(&imp).Error; err != nil {
		t.Fatal(err)
	}
	return imp.ID
}

// Looking for the stopped runs and marking them fail as the database does,
// as the server starts and, elsewhere than on SQLite, while it runs.
func TestMarkingTheStoppedRunsFails(t *testing.T) {
	for _, fault := range []testsupport.Fault{
		{Op: testsupport.Query, Table: "imports"},
		{Op: testsupport.Update, Table: "imports"},
	} {
		t.Run(string(fault.Op), func(t *testing.T) {
			l := newLab(t)
			id := l.stopped(t)
			testsupport.Fail(t, l.db, fault)
			if err := l.svc.failRuns(context.Background(), nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("as the server starts: err = %v", err)
			}
			err := l.svc.failStale(context.Background())
			if db.SingleWriter(l.db) != (err == nil) || (err != nil && !errors.Is(err, testsupport.ErrInjected)) {
				t.Errorf("while it runs: err = %v", err)
			}
			if fault.Op == testsupport.Update {
				if got := l.row(t, id); got.Status != models.ImportDryRunning {
					t.Errorf("the run is %s", got.Status)
				}
			}
		})
	}
}

func TestStartTakesUpWhatTheServerLeft(t *testing.T) {
	l := newLab(t)
	unread := l.staged(t, Sample())
	l.svc.next()
	run := models.ImportRunning
	left := models.Import{
		Source: models.ImportSourceFile, Status: models.ImportDryRunning, FileName: "x.zip", StartedBy: "Sam Ortiz",
		RunningKey: &run, HeartbeatAt: &testNow, CreatedAt: testNow, UpdatedAt: testNow,
	}
	if err := l.db.Create(&left).Error; err != nil {
		t.Fatal(err)
	}
	l.svc.start(context.Background())
	got := l.row(t, left.ID)
	if db.SingleWriter(l.db) != (got.Status == models.ImportFailed && got.Problem == stopped) {
		t.Errorf("a run the server left is %s (%q)", got.Status, got.Problem)
	}
	if j, ok := l.svc.next(); !ok || j.kind != runCount || j.id != unread.ID {
		t.Errorf("asked for %+v, %v", j, ok)
	}
}

func TestStartFails(t *testing.T) {
	for _, fault := range []testsupport.Fault{
		{Op: testsupport.Update, Table: "imports"},
		{Op: testsupport.Query, Table: "imports"},
	} {
		t.Run(string(fault.Op), func(t *testing.T) {
			l := newLab(t)
			// A run the server left, which SQLite marks failed as it starts.
			l.stopped(t)
			testsupport.Fail(t, l.db, fault)
			l.svc.start(context.Background())
			if _, ok := l.svc.next(); ok {
				t.Error("a run was asked for")
			}
		})
	}
}

func TestARunThatFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
		// commit is whether the run is the import, after its dry run.
		commit bool
	}{
		{"reading the import", testsupport.Fault{Op: testsupport.Query, Table: "imports"}, false},
		{"reading its file", testsupport.Fault{Op: testsupport.Query, Table: "file_parts"}, false},
		{"checking it", testsupport.Fault{Op: testsupport.Query, Table: "staff"}, false},
		{"seeing BillCycle is empty", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, false},
		{"writing it", testsupport.Fault{Op: testsupport.Create, Table: "customers"}, false},
		{"deleting its file", testsupport.Fault{Op: testsupport.Delete, Table: "file_parts"}, true},
		{"its entry", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.counted(t, Sample())
			j := job{kind: runDry, id: imp.ID, by: l.alex}
			if tc.commit {
				imp = l.ready(t, Sample())
				j = job{kind: runImport, id: imp.ID, by: l.alex}
			}
			imp.Status = l.row(t, imp.ID).Status
			if _, err := l.svc.queue(context.Background(), &imp, j); err != nil {
				t.Fatal(err)
			}
			l.svc.next()
			failingWhile(t, l.db, func() { l.svc.do(context.Background(), j) }, tc.fault)
			got := l.want(t, imp.ID, models.ImportFailed)
			if got.Problem != failed || got.RunningKey != nil || got.DryRunKey != "" {
				t.Errorf("failed with %q, running %v, key %q", got.Problem, got.RunningKey, got.DryRunKey)
			}
			if n := l.rows(t, "customers"); n != 0 {
				t.Errorf("%d customers written", n)
			}
		})
	}
}

func TestKeepingTheImportFails(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Update, Table: "imports"})
	l.workOut(t, Sample(), Choices{}, func(tx *gorm.DB, w *work) {
		if err := l.svc.imported(context.Background(), tx, &imp, w, 0); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestARunTheServerStopped(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The server stops as the run writes its invoices.
	if err := l.db.Callback().Create().Before("gorm:create").Register("test:stop", func(tx *gorm.DB) {
		if tx.Statement.Table == "invoices" {
			cancel()
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(ctx)
	got := l.want(t, imp.ID, models.ImportFailed)
	if got.Problem != stopped || got.RunningKey != nil {
		t.Errorf("failed with %q, running %v", got.Problem, got.RunningKey)
	}
	if n := l.rows(t, "customers"); n != 0 {
		t.Errorf("%d customers written", n)
	}
}

func TestARunThatCannotSayHowItEnded(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	j := job{kind: runDry, id: imp.ID, by: l.alex}
	l.set(t, imp.ID, map[string]any{"status": models.ImportDryRunning, "running_key": models.ImportRunning})
	testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Update, Table: "imports"})
	l.svc.settle(context.Background(), j, outcome{imp: &imp}, nil)
	if got := l.row(t, imp.ID); got.Status != models.ImportDryRunning {
		t.Errorf("the import is %s", got.Status)
	}
}

func TestReadingAFileThatFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		// fault makes the reading fail, and its marking failed too when
		// both is set.
		fault testsupport.Fault
		both  bool
		// stop ends the server first.
		stop bool
		want string
	}{
		{"its file gone", testsupport.Fault{Op: testsupport.Query, Table: "file_parts"}, false, false, models.ImportFailed},
		{"and saying so", testsupport.Fault{Op: testsupport.Query, Table: "file_parts"}, true, false,
			models.ImportCounting},
		{"as the server stops", testsupport.Fault{Op: testsupport.Query, Table: "file_parts"}, false, true,
			models.ImportCounting},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.staged(t, Sample())
			l.svc.next()
			testsupport.Fail(t, l.db, tc.fault)
			if tc.both {
				testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Update, Table: "imports"})
			}
			ctx, cancel := context.WithCancel(context.Background())
			if tc.stop {
				cancel()
			}
			l.svc.count(ctx, imp.ID)
			cancel()
			got := l.row(t, imp.ID)
			if got.Status != tc.want || (tc.want == models.ImportFailed && got.Problem != unread) {
				t.Errorf("the import is %s (%q)", got.Status, got.Problem)
			}
			if _, ok := l.svc.Progress(imp.ID); ok {
				t.Error("the reading's progress is kept")
			}
		})
	}
}

// How far a write has come is told as each record is written, of how many
// it writes.
func TestProgress(t *testing.T) {
	l := newLab(t)
	ctx := context.Background()
	b, _, err := FileSource().Read(ctx, Staged{Data: Sample()}, Choices{})
	if err != nil {
		t.Fatal(err)
	}
	w := l.svc.newWork(b, l.alex)
	var told []Progress
	w.progress = func(p Progress) { told = append(told, p) }
	if err := w.check(ctx); err != nil {
		t.Fatal(err)
	}
	err = db.WithTx(ctx, l.db, 0, func(tx *gorm.DB) error {
		if err := w.write(ctx, tx); err != nil {
			return err
		}
		return errKept
	})
	if !errors.Is(err, errKept) {
		t.Fatal(err)
	}
	if len(told) != 115 || told[0] != (Progress{Phase: PhaseWriting, Total: 114}) ||
		told[114] != (Progress{Phase: PhaseWriting, Done: 114, Total: 114}) {
		t.Errorf("told %d times, first %+v, last %+v", len(told), told[0], told[len(told)-1])
	}
	l.svc.mark(7, Progress{Phase: PhaseChecking})
	if p, ok := l.svc.Progress(7); !ok || p.Phase != PhaseChecking {
		t.Errorf("progress %+v, %v", p, ok)
	}
	l.svc.forget(7)
	if _, ok := l.svc.Progress(7); ok {
		t.Error("forgotten progress is kept")
	}
}

// A run on PostgreSQL, MySQL or MariaDB says it is still running every beat,
// with how far it has come, from another connection; on SQLite nothing can
// write while it does, and it says nothing.
func TestHeartbeat(t *testing.T) {
	l := newLab(t)
	l.svc.beat = 5 * time.Millisecond
	imp := l.counted(t, Sample())
	l.set(t, imp.ID, map[string]any{"status": models.ImportDryRunning, "running_key": models.ImportRunning})
	l.svc.mark(imp.ID, Progress{Phase: PhaseWriting, Done: 5, Total: 44})
	if !db.SingleWriter(l.db) {
		// The first beat is written and every later one fails, which a run
		// only logs. The fault goes in before the beats start, as GORM's
		// callbacks must not change while another goroutine runs a statement
		// through them.
		testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Update, Table: "imports", After: 1})
	}
	stop := l.svc.heartbeat(context.Background(), imp.ID)
	if db.SingleWriter(l.db) {
		time.Sleep(30 * time.Millisecond)
		stop()
		if got := l.row(t, imp.ID); got.Done != 0 {
			t.Errorf("SQLite said %d done", got.Done)
		}
		return
	}
	for deadline := time.Now().Add(time.Minute); l.row(t, imp.ID).Done != 5; {
		if time.Now().After(deadline) {
			t.Fatal("the run never said how far it had come")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
	stop()
	if got := l.row(t, imp.ID); got.Phase != PhaseWriting || got.Total != 44 {
		t.Errorf("said %s, %d of %d", got.Phase, got.Done, got.Total)
	}
}

// A run that writes for longer than a beat is kept all the same, and so is
// its undo: a beat changes the import's own row from another connection
// while the run's transaction is open, and the run changes that row as it
// ends, which MariaDB with snapshot isolation on refuses a transaction at
// REPEATABLE READ (db.WithTxReadCommitted). Each run waits here, as it puts
// its entry on the trail, for a beat to say how far it has come. On SQLite
// nothing says so while a run writes (TestHeartbeat), and nothing waits.
func TestARunLongerThanABeat(t *testing.T) {
	l := newLab(t)
	l.svc.beat = 5 * time.Millisecond
	imp := l.ready(t, Sample())
	var (
		waiting bool
		beats   int
	)
	// The hook goes on before the runs start, as GORM's callbacks must not
	// change while the heartbeat runs a statement through them.
	name := "test:a beat as the run ends"
	if err := l.db.Callback().Create().Before("gorm:create").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table != (models.Activity{}).TableName() || !waiting {
			return
		}
		waiting = false
		p, _ := l.svc.Progress(imp.ID)
		for deadline := time.Now().Add(time.Minute); ; time.Sleep(time.Millisecond) {
			if got := l.row(t, imp.ID); got.Phase == p.Phase && got.Done == p.Done && got.Total == p.Total {
				beats++
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("no beat said %+v", p)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.db.Callback().Create().Remove(name) })

	if _, err := l.svc.Import(context.Background(), l.alex, imp.ID, imp.DryRunKey); err != nil {
		t.Fatal(err)
	}
	waiting = !db.SingleWriter(l.db)
	l.drain(context.Background())
	l.want(t, imp.ID, models.ImportImported)
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
		t.Fatal(err)
	}
	waiting = !db.SingleWriter(l.db)
	l.drain(context.Background())
	l.want(t, imp.ID, models.ImportUndone)
	want := 2
	if db.SingleWriter(l.db) {
		want = 0
	}
	if beats != want {
		t.Errorf("the runs waited for %d beats, want %d", beats, want)
	}
}

func TestCancel(t *testing.T) {
	t.Run("an import read", func(t *testing.T) {
		l := newLab(t)
		imp := l.counted(t, Sample())
		if err := l.svc.Cancel(context.Background(), imp.ID); err != nil {
			t.Fatal(err)
		}
		if got := l.want(t, imp.ID, models.ImportCancelled); got.StagedUntil != nil {
			t.Errorf("staged until %v", got.StagedUntil)
		}
		if n := l.rows(t, "file_parts"); n != 0 {
			t.Errorf("the file keeps %d parts", n)
		}
	})
	for _, tc := range []struct {
		status, says string
	}{
		{models.ImportDryRunning, "An import is running"},
		{models.ImportImporting, "An import is running"},
		{models.ImportImported, "can no longer be cancelled"},
		{models.ImportCancelled, "can no longer be cancelled"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			l := newLab(t)
			imp := l.counted(t, Sample())
			l.set(t, imp.ID, map[string]any{"status": tc.status})
			err := l.svc.Cancel(context.Background(), imp.ID)
			if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict || !strings.Contains(e.Message, tc.says) {
				t.Errorf("err = %v, want %q", err, tc.says)
			}
		})
	}
	t.Run("an import there is not", func(t *testing.T) {
		l := newLab(t)
		if e, ok := apierr.As(l.svc.Cancel(context.Background(), 99)); !ok || e.Code != apierr.CodeNotFound {
			t.Errorf("err = %v", e)
		}
	})
	t.Run("an import moved on meanwhile", func(t *testing.T) {
		l := newLab(t)
		imp := l.counted(t, Sample())
		imp.Status = models.ImportReady
		if e, ok := apierr.As(l.svc.cancel(context.Background(), &imp)); !ok || e.Code != apierr.CodeConflict {
			t.Errorf("err = %v", e)
		}
	})
	for _, fault := range []testsupport.Fault{
		{Op: testsupport.Update, Table: "imports"},
		{Op: testsupport.Delete, Table: "file_parts"},
	} {
		t.Run("failing to "+string(fault.Op), func(t *testing.T) {
			l := newLab(t)
			imp := l.counted(t, Sample())
			testsupport.Fail(t, l.db, fault)
			if err := l.svc.cancel(context.Background(), &imp); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestAskingForARunFails(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	stale := imp
	stale.Status = models.ImportReady
	if _, err := l.svc.queue(context.Background(), &stale, job{kind: runDry, id: imp.ID}); err == nil {
		t.Error("asked for a run of an import that moved on")
	}
	testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Update, Table: "imports"})
	if _, err := l.svc.queue(context.Background(), &imp, job{kind: runDry, id: imp.ID}); !errors.Is(err,
		testsupport.ErrInjected) {
		t.Errorf("err = %v", err)
	}
}

func TestReadingTheImportFails(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Query, Table: "imports", After: staleReads(l.db)})
	if _, err := l.svc.current(context.Background(), imp.ID); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("err = %v", err)
	}
}

func TestARunOfASourceThatFails(t *testing.T) {
	sources["failing"] = failing{}
	t.Cleanup(func() { delete(sources, "failing") })
	l := newLab(t)
	imp := l.counted(t, Sample())
	l.set(t, imp.ID, map[string]any{"source": "failing"})
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	if got := l.want(t, imp.ID, models.ImportFailed); got.Problem != failed {
		t.Errorf("failed with %q", got.Problem)
	}
}

func TestARunOfAFileThatNoLongerReads(t *testing.T) {
	l := newLab(t)
	imp := l.counted(t, Sample())
	if _, err := l.svc.DryRun(context.Background(), l.alex, imp.ID, Choices{}); err != nil {
		t.Fatal(err)
	}
	// The file kept is not what was counted, as no file kept by BillCycle
	// ever is: what the source says stops it, it says.
	if err := l.db.Model(&models.FilePart{}).Where("owner_id = ?", imp.ID).Update("data", []byte("PK")).
		Error; err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	if r := resultOf(t, l.want(t, imp.ID, models.ImportProblems)); r.Problems.Count() == 0 || len(r.Brought) > 0 {
		t.Errorf("came to %+v", r)
	}
	if !slices.Contains(open, models.ImportProblems) {
		t.Error("problems are not open")
	}
}
