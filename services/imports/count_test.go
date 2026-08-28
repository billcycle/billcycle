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
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
)

// read reads data as the file source does, choosing as choices say,
// failing the test unless it reads clean.
func read(t *testing.T, data []byte, choices imports.Choices) *imports.Batch {
	t.Helper()
	b, ps, err := imports.FileSource().Read(ctx, imports.Staged{Name: "billcycle-import.zip", Data: data}, choices)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps.List {
		t.Error(p.String())
	}
	if t.Failed() {
		t.FailNow()
	}
	return b
}

// written is f as an import file.
func written(t *testing.T, f *importfile.File) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := importfile.Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTheFileSourceLeavesKindsOut(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave []string
		left  []string
		// unlinked are the invoices and the quotes that come without their
		// products, and credited the invoices that keep what credit notes
		// left out paid of them.
		unlinked, quotes, credited int
		// payments and refunds are how many come, partly the kinds some of
		// whose records are left out, and back what refunds left out gave
		// back of the credit note that comes.
		payments, refunds int
		partly            []string
		back              int64
		// subscriptions are those that come without their products, and
		// started those that come without the quotes that started or grew
		// them.
		subscriptions, started int
		// ran are the invoices that come without the subscriptions whose
		// runs made them, and quoted those without the quotes whose approval
		// made them.
		ran, quoted int
		// projects are the projects that come without their products, and
		// worked the invoices that come without the projects whose work
		// they bill.
		projects, worked int
	}{
		{"nothing", nil, nil, 0, 0, 0, 13, 2, nil, 0, 0, 0, 0, 0, 0, 0},
		{"customers, and what names them", []string{"customers"}, []string{"customers", "quotes", "subscriptions",
			"invoices", "projects", "time_entries", "payments", "credit_notes", "refunds"}, 0, 0, 0, 0, 0, nil, 0, 0, 0,
			0, 0, 0, 0},
		{"tax rates, and the documents that name them, and the projects and time they billed", []string{"tax_rates"},
			[]string{"tax_rates", "quotes", "invoices", "projects", "time_entries", "payments", "credit_notes",
				"refunds"}, 0, 0, 0, 0, 0, nil, 0, 0, 1, 0, 0, 0, 0},
		{"invoices, and what paid them, and the projects and time they billed", []string{"invoices"},
			[]string{"invoices", "projects", "time_entries", "payments", "credit_notes", "refunds"}, 0, 0, 0, 0, 0, nil,
			0, 0, 0, 0, 0, 0, 0},
		{"products, from the documents' lines and the projects too", []string{"products"}, []string{"products"}, 7, 4,
			0, 13, 2, nil, 0, 1, 0, 0, 0, 2, 0},
		{"payments, with their refunds", []string{"payments"}, []string{"payments", "refunds"}, 0, 0, 0, 0, 0, nil,
			12000, 0, 0, 0, 0, 0, 0},
		{"quotes, from the subscriptions and the invoices they started", []string{"quotes"}, []string{"quotes"}, 0, 0,
			0, 13, 2, nil, 0, 0, 1, 0, 1, 0, 0},
		{"subscriptions, from the invoices of their runs", []string{"subscriptions"}, []string{"subscriptions"}, 0, 0,
			0, 13, 2, nil, 0, 0, 0, 13, 0, 0, 0},
		{"projects, from the invoices that billed their work, with their time", []string{"projects"},
			[]string{"projects", "time_entries"}, 0, 0, 0, 13, 2, nil, 0, 0, 0, 0, 0, 0, 2},
		{"time, which nothing names", []string{"time_entries"}, []string{"time_entries"}, 0, 0, 0, 13, 2, nil, 0, 0,
			0, 0, 0, 0, 0},
		{"credit notes, with the payment one went back through", []string{"credit_notes"}, []string{"credit_notes"},
			0, 0, 1, 12, 1, []string{"payments", "refunds"}, 0, 0, 0, 0, 0, 0, 0},
		{"refunds, with the payments they gave back from", []string{"refunds"}, []string{"refunds"}, 0, 0, 0, 11, 0,
			[]string{"payments"}, 12000, 0, 0, 0, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := read(t, imports.Sample(), imports.Choices{Leave: tc.leave})
			if !slices.Equal(b.Left, tc.left) {
				t.Errorf("left = %v, want %v", b.Left, tc.left)
			}
			if len(b.File.Payments) != tc.payments || len(b.File.Refunds) != tc.refunds ||
				!slices.Equal(b.Partly, tc.partly) || b.NotesBack["cn-kestrel-closed"] != tc.back {
				t.Errorf("%d payments and %d refunds come, %v partly, %d back", len(b.File.Payments),
					len(b.File.Refunds), b.Partly, b.NotesBack["cn-kestrel-closed"])
			}
			for _, kind := range importfile.Kinds() {
				if held := b.File.Len(kind) > 0; held == slices.Contains(tc.left, kind) {
					t.Errorf("%s held = %v", kind, held)
				}
			}
			if got := b.Unlinked["invoice_products"]; got != tc.unlinked {
				t.Errorf("unlinked = %d, want %d", got, tc.unlinked)
			}
			if got := b.Unlinked["quote_products"]; got != tc.quotes {
				t.Errorf("quotes unlinked = %d, want %d", got, tc.quotes)
			}
			if got := b.Unlinked["invoice_credit_notes"]; got != tc.credited {
				t.Errorf("credited = %d, want %d", got, tc.credited)
			}
			if got := b.Unlinked["subscription_products"]; got != tc.subscriptions {
				t.Errorf("subscriptions unlinked = %d, want %d", got, tc.subscriptions)
			}
			if got := b.Unlinked["subscription_quotes"]; got != tc.started {
				t.Errorf("subscriptions started = %d, want %d", got, tc.started)
			}
			if got := b.Unlinked["invoice_subscriptions"]; got != tc.ran {
				t.Errorf("invoices ran = %d, want %d", got, tc.ran)
			}
			if got := b.Unlinked["invoice_quotes"]; got != tc.quoted {
				t.Errorf("invoices quoted = %d, want %d", got, tc.quoted)
			}
			if got := b.Unlinked["project_products"]; got != tc.projects {
				t.Errorf("projects unlinked = %d, want %d", got, tc.projects)
			}
			if got := b.Unlinked["invoice_projects"]; got != tc.worked {
				t.Errorf("invoices worked = %d, want %d", got, tc.worked)
			}
			for _, p := range b.File.Projects {
				if p.Product != "" && tc.projects > 0 {
					t.Errorf("%s still names %s", p.ID, p.Product)
				}
			}
			for _, s := range b.File.Subscriptions {
				for _, l := range s.Lines {
					if (l.Product != "" && tc.subscriptions > 0) || (l.Quote != "" && tc.started > 0) {
						t.Errorf("%s still names %s or %s", s.ID, l.Product, l.Quote)
					}
				}
				if s.Quote != "" && tc.started > 0 {
					t.Errorf("%s still names %s", s.ID, s.Quote)
				}
			}
			for _, inv := range b.File.Invoices {
				for _, l := range inv.Lines {
					if l.Product != "" && tc.unlinked > 0 {
						t.Errorf("%s still names %s", inv.ID, l.Product)
					}
				}
				if (inv.Subscription != "" || inv.RunOn != "") && tc.ran > 0 || inv.Quote != "" && tc.quoted > 0 ||
					inv.Project != "" && tc.worked > 0 {
					t.Errorf("%s still names %s on %s, %s or %s", inv.ID, inv.Subscription, inv.RunOn, inv.Quote,
						inv.Project)
				}
			}
			for _, q := range b.File.Quotes {
				for _, l := range q.Lines {
					if l.Product != "" && tc.quotes > 0 {
						t.Errorf("%s still names %s", q.ID, l.Product)
					}
				}
			}
		})
	}
}

func TestTheFileSourceRefuses(t *testing.T) {
	sample := imports.Sample()
	f := read(t, sample, imports.Choices{}).File
	f.Products = nil
	for i := range f.Invoices {
		for j := range f.Invoices[i].Lines {
			f.Invoices[i].Lines[j].Product = ""
		}
	}
	for i := range f.Quotes {
		for j := range f.Quotes[i].Lines {
			f.Quotes[i].Lines[j].Product = ""
		}
	}
	for i := range f.Subscriptions {
		for j := range f.Subscriptions[i].Lines {
			f.Subscriptions[i].Lines[j].Product = ""
		}
	}
	for i := range f.Projects {
		f.Projects[i].Product = ""
	}
	withoutProducts := written(t, f)
	for _, tc := range []struct {
		name  string
		data  []byte
		leave []string
	}{
		{"a kind the file does not hold", withoutProducts, []string{"products"}},
		{"a kind BillCycle does not read", sample, []string{"expenses"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := imports.FileSource().Read(ctx, imports.Staged{Data: tc.data}, imports.Choices{Leave: tc.leave})
			wantCode(t, err, apierr.CodeValidation)
		})
	}
}

func TestTheFileSourceGivesTheFilesProblems(t *testing.T) {
	b, ps, err := imports.FileSource().Read(ctx, imports.Staged{Data: []byte("not a zip")}, imports.Choices{})
	if err != nil || b != nil || ps.Count() != 1 || imports.FileSource().Name() != models.ImportSourceFile {
		t.Errorf("batch %v, problems %+v, err %v", b, ps, err)
	}
}

func TestNeeds(t *testing.T) {
	f := read(t, imports.Sample(), imports.Choices{}).File
	needs := imports.Needs(f, "payments")
	needs[0] = "changed"
	// The sample's projects are customers' too, and one's milestone was
	// billed; internal projects with none billed need nothing.
	internal := &importfile.File{Projects: []importfile.Project{{ID: "p1", Billing: "internal"}}}
	for _, tc := range []struct {
		name string
		f    *importfile.File
		kind string
		want []string
	}{
		{"payments", f, "payments", []string{"customers", "invoices"}},
		{"quotes", f, "quotes", []string{"customers", "tax_rates"}},
		{"credit notes", f, "credit_notes", []string{"customers", "tax_rates", "invoices"}},
		{"refunds", f, "refunds", []string{"invoices", "payments"}},
		{"customers", f, "customers", nil},
		{"projects", f, "projects", []string{"customers", "invoices"}},
		{"internal projects", internal, "projects", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := imports.Needs(tc.f, tc.kind); !slices.Equal(got, tc.want) {
				t.Errorf("%s need %v, want %v", tc.kind, got, tc.want)
			}
		})
	}
}

// count stages data and counts it, failing the test if it cannot.
func (w *world) count(t *testing.T, data []byte) models.Import {
	t.Helper()
	imp := w.stage(t, "billcycle-import.zip", data)
	if err := w.svc.Count(ctx, imp.ID); err != nil {
		t.Fatal(err)
	}
	return w.imp(t, imp.ID)
}

func TestCountTheSample(t *testing.T) {
	w := newWorld(t)
	imp := w.count(t, imports.Sample())
	if imp.Status != models.ImportCounted || imp.WrittenBy != "BillCycle's sample" || imp.WrittenAt == nil ||
		!imp.WrittenAt.Equal(time.Date(2026, 12, 4, 15, 15, 0, 0, time.UTC)) {
		t.Fatalf("counted %s, written by %q at %v", imp.Status, imp.WrittenBy, imp.WrittenAt)
	}
	var found imports.Found
	if err := json.Unmarshal([]byte(imp.Found), &found); err != nil {
		t.Fatal(err)
	}
	want := []imports.FoundKind{
		{Kind: "customers", Count: 8, Logins: 5},
		{Kind: "invoices", Count: 20, Needs: []string{"customers", "tax_rates"}, First: "INV-2025-0418",
			Last: "INV-2026-0017", Linked: 4},
		{Kind: "payments", Count: 13, Needs: []string{"customers", "invoices"}},
		{Kind: "quotes", Count: 5, Needs: []string{"customers", "tax_rates"}, Linked: 3},
		{Kind: "subscriptions", Count: 9, Needs: []string{"customers"}},
		{Kind: "products", Count: 6},
		{Kind: "tax_rates", Count: 3},
		{Kind: "projects", Count: 5, Needs: []string{"customers", "invoices"}},
		{Kind: "custom_fields", Count: 8},
		{Kind: "credit_notes", Count: 3, Needs: []string{"customers", "tax_rates", "invoices"}},
		{Kind: "refunds", Count: 2, Needs: []string{"invoices", "payments"}},
		{Kind: "time_entries", Count: 35, Needs: []string{"projects", "invoices"}},
	}
	if !reflect.DeepEqual(found.Kinds, want) {
		t.Errorf("found %+v,\nwant %+v", found.Kinds, want)
	}
}

func TestCountAFileWithNoNumbersAndNoProducts(t *testing.T) {
	w := newWorld(t)
	f := read(t, imports.Sample(), imports.Choices{Leave: []string{"products"}}).File
	for i := range f.Invoices {
		f.Invoices[i].Number = ""
	}
	var found imports.Found
	if err := json.Unmarshal([]byte(w.count(t, written(t, f)).Found), &found); err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, k := range found.Kinds {
		kinds = append(kinds, k.Kind)
	}
	if !slices.Equal(kinds, []string{"customers", "invoices", "payments", "quotes", "subscriptions", "tax_rates",
		"projects", "custom_fields", "credit_notes", "refunds", "time_entries"}) {
		t.Errorf("found %v", kinds)
	}
	if inv := found.Kinds[1]; inv.First != "" || inv.Last != "" {
		t.Errorf("first %q, last %q", inv.First, inv.Last)
	}
}

func TestCountKeepsTheProblems(t *testing.T) {
	w := newWorld(t)
	imp := w.count(t, []byte("not a zip"))
	var result imports.Result
	if err := json.Unmarshal([]byte(imp.Result), &result); err != nil {
		t.Fatal(err)
	}
	if imp.Status != models.ImportProblems || result.Problems.Count() != 1 ||
		result.Problems.List[0].Text != "this is not a ZIP file, which an import file is." {
		t.Errorf("status %s, result %+v", imp.Status, result)
	}
}

func TestCountLetsBe(t *testing.T) {
	w := newWorld(t)
	imp := w.stage(t, "billcycle-import.zip", imports.Sample())
	w.set(t, imp.ID, map[string]any{"status": models.ImportCancelled})
	if err := w.svc.Count(ctx, imp.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.imp(t, imp.ID); got.Status != models.ImportCancelled || got.Found != "" {
		t.Errorf("an import given up is %s, found %q", got.Status, got.Found)
	}
}

func TestCountRefuses(t *testing.T) {
	w := newWorld(t)
	wantCode(t, w.svc.Count(ctx, 99), apierr.CodeNotFound)
	// An import whose file is no longer kept.
	imp := w.keep(t, models.Import{Status: models.ImportCounting}, false)
	wantCode(t, w.svc.Count(ctx, imp), apierr.CodeNotFound)
}

func TestCountFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"reading the import", testsupport.Fault{Op: testsupport.Query, Table: "imports"}},
		{"keeping what was counted", testsupport.Fault{Op: testsupport.Update, Table: "imports"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			imp := w.stage(t, "billcycle-import.zip", imports.Sample())
			testsupport.Fail(t, w.db, tc.fault)
			wantInjected(t, w.svc.Count(ctx, imp.ID))
		})
	}
}
