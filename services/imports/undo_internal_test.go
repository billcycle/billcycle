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
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/testsupport"
)

// imported is the sample, imported.
func (l *lab) imported(t *testing.T) models.Import {
	t.Helper()
	return l.importedFrom(t, Sample())
}

// importedFrom is the import file data, imported.
func (l *lab) importedFrom(t *testing.T, data []byte) models.Import {
	t.Helper()
	ready := l.ready(t, data)
	if _, err := l.svc.Import(context.Background(), l.alex, ready.ID, ready.DryRunKey); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	return l.want(t, ready.ID, models.ImportImported)
}

// idOf is the ID the import wrote the record of table with the file's id.
func (l *lab) idOf(t *testing.T, imp models.Import, table, id string) uint64 {
	t.Helper()
	var r models.ImportRow
	if err := l.db.Where("import_id = ? AND table_name = ? AND file_id = ?", imp.ID, table, id).Take(&r).Error; err != nil {
		t.Fatal(err)
	}
	return r.RowID
}

// The tables an import writes, all of which an undo empties.
var undone = []string{
	"custom_fields", "products", "customers", "people", "customer_people", "customer_notes", "quotes", "quote_lines",
	"quote_taxes", "quote_decisions", "subscriptions", "subscription_lines", "subscription_changes", "invoices",
	"invoice_lines", "invoice_taxes", "payments", "payment_allocations", "credit_notes", "credit_note_taxes",
	"credit_note_allocations", "refunds", "refund_allocations", "document_links", "earlier_links", "custom_values",
	"import_rows",
}

func TestUndo(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	if reason, err := l.svc.Refusal(context.Background(), &imp); err != nil || reason != "" {
		t.Fatalf("Refusal = %q, %v", reason, err)
	}
	got, err := l.svc.Undo(context.Background(), l.alex, imp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != models.ImportUndoing || got.RunningKey == nil {
		t.Errorf("asked for, it is %s, running %v", got.Status, got.RunningKey)
	}
	l.drain(context.Background())
	done := l.want(t, imp.ID, models.ImportUndone)
	if done.UndoneAt == nil || done.UndoneBy != "Alex Rivera" || done.RunningKey != nil {
		t.Errorf("undone at %v by %q, running %v", done.UndoneAt, done.UndoneBy, done.RunningKey)
	}
	for _, table := range undone {
		if n := l.rows(t, table); n != 0 {
			t.Errorf("%s keeps %d rows", table, n)
		}
	}
	// Every count the import moved is back where it was, the quotes' too.
	for _, kind := range []string{models.CounterInvoice, models.CounterQuote, models.CounterCreditNote,
		models.CounterPayment} {
		var c models.Counter
		if err := l.db.Where("kind = ?", kind).Take(&c).Error; err != nil || c.Next != 1 || c.Issued != 0 {
			t.Errorf("the %s count goes on from %d, %d issued (%v)", kind, c.Next, c.Issued, err)
		}
	}
	var entry models.Activity
	if err := l.db.Where("action = ?", ActionUndone).Take(&entry).Error; err != nil {
		t.Fatal(err)
	}
	var details struct {
		File string   `json:"file"`
		On   string   `json:"on"`
		Kept []string `json:"kept"`
	}
	if err := json.Unmarshal([]byte(entry.Details), &details); err != nil || details.File != "billcycle-import.zip" ||
		details.On != "2026-12-08" || details.Kept == nil || len(details.Kept) != 0 || entry.ActorName != "Alex Rivera" {
		t.Errorf("details %s (%v), by %s", entry.Details, err, entry.ActorName)
	}
}

// Revoking every link, and links made to last less, leave the import as
// undoable as it was, and the undo takes its links away with the rest.
func TestUndoAfterTheLinksStop(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	if _, err := links.RevokeAll(context.Background(), l.db, testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	l.rules.v.Portal.LinksFor = 30 * 24 * time.Hour
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	l.want(t, imp.ID, models.ImportUndone)
	for _, table := range []string{"document_links", "earlier_links"} {
		if n := l.rows(t, table); n != 0 {
			t.Errorf("%s keeps %d rows", table, n)
		}
	}
}

// A count that moved since the import stays where it is, and the trail says
// so.
func TestUndoKeepsACountMovedSince(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	if err := l.db.Model(&models.Counter{}).Where("kind = ?", models.CounterInvoice).
		Update("next_number", 40).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
		t.Fatal(err)
	}
	l.drain(context.Background())
	l.want(t, imp.ID, models.ImportUndone)
	var entry models.Activity
	if err := l.db.Where("action = ?", ActionUndone).Take(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(entry.Details, `"kept":["invoice"]`) {
		t.Errorf("details %s", entry.Details)
	}
}

func TestUndoRefuses(t *testing.T) {
	later := testNow.Add(time.Hour)
	for _, tc := range []struct {
		name string
		// since does, after the import, what ends its undo.
		since func(t *testing.T, l *lab, imp models.Import)
		says  string
	}{
		{"a customer added", func(t *testing.T, l *lab, _ models.Import) {
			mustCreate(t, l.db, &models.Customer{Name: "Lakeside Clinic", Slug: "lakeside-clinic", UpdatedAt: testNow})
		}, "a customer has been added since"},
		{"a product added", func(t *testing.T, l *lab, _ models.Import) {
			mustCreate(t, l.db, &models.Product{Name: "Backups", Slug: "backups", UpdatedAt: testNow})
		}, "a product has been added since"},
		{"an invoice paid", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.PaymentAllocation{
				PaymentID: l.idOf(t, imp, "payments", "pay-summit-september"),
				InvoiceID: l.idOf(t, imp, "invoices", "inv-2026-0009"), Amount: 100,
			})
		}, "an invoice has been paid since"},
		{"a sign-in to the portal", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.PortalSession{
				CustomerID: l.idOf(t, imp, "customers", "cus-harbor-pine"), TokenHash: "h", CreatedAt: later,
				LastSeenAt: later, ExpiresAt: later,
			})
		}, "a customer has signed in to the portal"},
		{"the portal viewed as a customer", func(t *testing.T, l *lab, imp models.Import) {
			viewer := l.alex.ID
			mustCreate(t, l.db, &models.PortalSession{
				CustomerID: l.idOf(t, imp, "customers", "cus-harbor-pine"), TokenHash: "h", CreatedAt: later,
				LastSeenAt: later, ExpiresAt: later, ViewerID: viewer,
			})
		}, "the portal has been viewed as a customer"},
		{"an email", func(t *testing.T, l *lab, imp models.Import) {
			id := l.idOf(t, imp, "customers", "cus-harbor-pine")
			mustCreate(t, l.db, &models.Email{
				Template: "invoice", Language: "en", Status: "sent", CustomerID: &id, CreatedAt: later, UpdatedAt: later,
			})
		}, "an email has been sent to a customer"},
		{"a statement sent", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.Statement{
				CustomerID: l.idOf(t, imp, "customers", "cus-harbor-pine"), StartsOn: "2026-11-01", EndsOn: "2026-12-21",
				Name: "Statement-HPD-2026-12.pdf", Pages: 1, Content: []byte("%PDF-"), SentBy: "Sam Ortiz", SentAt: later,
			})
		}, "a customer has been sent a statement"},
		{"a link to an invoice", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.DocumentLink{
				Kind: models.LinkInvoice, DocumentID: l.idOf(t, imp, "invoices", "inv-2026-0009"), CreatedAt: later,
				ExpiresAt: later,
			})
		}, "a link to an invoice has been made"},
		{"a receipt's link", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.DocumentLink{
				Kind: models.LinkReceipt, DocumentID: l.idOf(t, imp, "invoices", "inv-2026-0009"), CreatedAt: later,
				ExpiresAt: later,
			})
			mustCreate(t, l.db, &models.Activity{
				OccurredAt: later, ActorKind: models.ActorStaff, ActorName: "Alex Rivera", Action: "staff.signed_in",
				Details: "{}",
			})
		}, ""},
		{"work on a customer's invoice", func(t *testing.T, l *lab, imp models.Import) {
			id := l.idOf(t, imp, "customers", "cus-harbor-pine")
			mustCreate(t, l.db, &models.Activity{
				OccurredAt: later, ActorKind: models.ActorStaff, ActorName: "Alex Rivera", Action: "invoices.sent_again",
				CustomerID: &id, Details: "{}",
			})
		}, string(worked)},
		{"a product changed", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "products", l.idOf(t, imp, "products", "prd-web-care"), "name", "Website care plus")
		}, "a product has changed since"},
		{"an invoice's line changed", func(t *testing.T, l *lab, imp models.Import) {
			var line models.InvoiceLine
			if err := l.db.Where("invoice_id = ?", l.idOf(t, imp, "invoices", "inv-2026-0009")).Take(&line).
				Error; err != nil {
				t.Fatal(err)
			}
			l.change(t, "invoice_lines", line.ID, "description", "Something else")
		}, "an invoice has changed since"},
		{"a quote added", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.Quote{
				CustomerID: l.idOf(t, imp, "customers", "cus-harbor-pine"), Status: models.QuoteDraft,
				Number: "QUO-2026-0009", SendTo: []string{}, CreatedAt: later, UpdatedAt: later,
			})
		}, "a quote has been added since"},
		{"a quote answered", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.QuoteDecision{
				QuoteID: l.idOf(t, imp, "quotes", "q-harbor-refresh"), Answer: models.QuoteApproved, Version: 1,
				Through: models.QuoteThroughLink, GivenOn: "2026-12-08", DecidedAt: later,
			})
		}, "a quote has been answered since"},
		{"a link to a quote", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.DocumentLink{
				Kind: models.LinkQuote, DocumentID: l.idOf(t, imp, "quotes", "q-harbor-refresh"), CreatedAt: later,
				ExpiresAt: later,
			})
		}, "a link to a quote has been made"},
		{"a project from a quote", func(t *testing.T, l *lab, imp models.Import) {
			quote, customer := l.idOf(t, imp, "quotes", "q-juniper-cabling"), l.idOf(t, imp, "customers", "cus-juniper-ridge")
			mustCreate(t, l.db, &models.Project{
				CustomerID: &customer, Name: "Exam-room cabling",
				Status: models.ProjectActive, QuoteID: &quote, CreatedAt: later, UpdatedAt: later,
			})
		}, "a project has been added since"},
		{"a project renamed", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "projects", l.idOf(t, imp, "projects", "prj-harbor-portal"), "name", "Portal")
		}, "a project has changed since"},
		{"a task added", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.ProjectTask{
				ProjectID: l.idOf(t, imp, "projects", "prj-harbor-portal"), Name: "Go live", SortNo: 5, CreatedAt: later,
			})
		}, "a task has been added to a project since"},
		{"a task ticked off", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "project_tasks", l.partOf(t, imp, "project_tasks", "prj-harbor-portal", 3), "done", true)
		}, "a task has changed since"},
		{"a milestone added", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.ProjectMilestone{
				ProjectID: l.idOf(t, imp, "projects", "prj-copperline-fleet"), Name: "Support", Amount: 50000,
				DueOn: "2027-03-01", SortNo: 4, CreatedAt: later,
			})
		}, "a milestone has been added to a project since"},
		{"a milestone moved", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "project_milestones", l.partOf(t, imp, "project_milestones", "prj-copperline-fleet", 2),
				"due_on", "2027-02-01")
		}, "a milestone has changed since"},
		{"time logged on a project", func(t *testing.T, l *lab, imp models.Import) {
			project := l.idOf(t, imp, "projects", "prj-harbor-portal")
			mustCreate(t, l.db, &models.TimeEntry{
				StaffID: *l.alex.ID, ProjectID: &project, WorkedOn: "2026-12-08", Minutes: 60, Billable: true,
				CreatedByID: *l.alex.ID, CreatedAt: later, UpdatedAt: later,
			})
		}, "time has been logged since"},
		{"time logged on no project", func(t *testing.T, l *lab, _ models.Import) {
			mustCreate(t, l.db, &models.TimeEntry{
				StaffID: *l.alex.ID, WorkedOn: "2026-12-08", Minutes: 15, CreatedByID: *l.alex.ID, CreatedAt: later,
				UpdatedAt: later,
			})
		}, "time has been logged since"},
		{"logged time changed", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "time_entries", l.idOf(t, imp, "time_entries", "te-0003"), "note", "Dispatch calls")
		}, "logged time has changed since"},
		{"a timer on a project", func(t *testing.T, l *lab, imp models.Import) {
			project := l.idOf(t, imp, "projects", "prj-billing-move")
			mustCreate(t, l.db, &models.Timer{StaffID: *l.alex.ID, ProjectID: &project, StartedAt: later})
		}, "a timer has been started on a project"},
		{"work on an internal project", func(t *testing.T, l *lab, imp models.Import) {
			project := l.idOf(t, imp, "projects", "prj-billing-move")
			mustCreate(t, l.db, &models.Activity{
				OccurredAt: later, ActorKind: models.ActorStaff, ActorName: "Alex Rivera", Action: "projects.changed",
				SubjectKind: models.SubjectProject, SubjectID: &project, Details: "{}",
			})
		}, string(worked)},
		{"a quote's answer changed", func(t *testing.T, l *lab, imp models.Import) {
			var d models.QuoteDecision
			if err := l.db.Where("quote_id = ?", l.idOf(t, imp, "quotes", "q-juniper-cabling")).Take(&d).
				Error; err != nil {
				t.Fatal(err)
			}
			l.change(t, "quote_decisions", d.ID, "typed_name", "E. Park")
		}, "a quote's answer has changed since"},
		{"a quote's line changed", func(t *testing.T, l *lab, imp models.Import) {
			var line models.QuoteLine
			if err := l.db.Where("quote_id = ?", l.idOf(t, imp, "quotes", "q-harbor-refresh")).Take(&line).
				Error; err != nil {
				t.Fatal(err)
			}
			l.change(t, "quote_lines", line.ID, "description", "Something else")
		}, "a quote has changed since"},
		{"a quote changed", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "quotes", l.idOf(t, imp, "quotes", "q-harbor-refresh"), "title", "Something else")
		}, "a quote has changed since"},
		{"a link to a quote", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.DocumentLink{
				Kind: models.LinkQuote, DocumentID: l.idOf(t, imp, "quotes", "q-harbor-refresh"), CreatedAt: later,
				ExpiresAt: later,
			})
		}, "a link to a quote has been made"},
		{"an earlier link opened", func(t *testing.T, l *lab, imp models.Import) {
			var link models.DocumentLink
			if err := l.db.Take(&link, l.idOf(t, imp, "document_links", "inv-2026-0009")).Error; err != nil {
				t.Fatal(err)
			}
			if _, err := l.links.Seen(context.Background(), l.db, &link); err != nil {
				t.Fatal(err)
			}
		}, "an invoice or a quote has been opened by its earlier link"},
		{"every link revoked", func(t *testing.T, l *lab, _ models.Import) {
			if n, err := links.RevokeAll(context.Background(), l.db, later); err != nil || n != 7 {
				t.Fatalf("revoked %d (%v)", n, err)
			}
		}, ""},
		{"links made to last less", func(t *testing.T, l *lab, _ models.Import) {
			l.rules.v.Portal.LinksFor = 30 * 24 * time.Hour
		}, ""},
		{"an imported link changed", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "document_links", l.idOf(t, imp, "document_links", "q-harbor-refresh"), "expires_at", later)
		}, "a link to an invoice or a quote has changed since"},
		{"an earlier link added", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.EarlierLink{
				ImportID: imp.ID, PathHash: strings.Repeat("0", 64),
				LinkID: l.idOf(t, imp, "document_links", "inv-2026-0009"), CreatedAt: later,
			})
		}, "an earlier link has been added since"},
		{"an earlier link changed", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "earlier_links", l.idOf(t, imp, "earlier_links", ""), "link_id",
				l.idOf(t, imp, "document_links", "inv-2026-0016"))
		}, "an earlier link has changed since"},
		{"a credit note issued", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.CreditNote{
				CustomerID: l.idOf(t, imp, "customers", "cus-harbor-pine"), Number: "CN-2026-0004",
				Status: models.CreditNoteOpen, Reason: "Goodwill", IssuedOn: "2026-12-08", Currency: "USD", Amount: 100,
				Total: 100, Unused: 100, IssuedAt: later, UpdatedAt: later,
			})
		}, "a credit note has been issued since"},
		{"a credit note applied", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.CreditNoteAllocation{
				CreditNoteID: l.idOf(t, imp, "credit_notes", "cn-harbor-workstation"),
				InvoiceID:    l.idOf(t, imp, "invoices", "inv-2026-0013"), Amount: 100, AppliedOn: "2026-12-08",
				AppliedAt: later,
			})
		}, "a credit note has been applied since"},
		{"a credit note's tax changed", func(t *testing.T, l *lab, imp models.Import) {
			var x models.CreditNoteTax
			if err := l.db.Where("credit_note_id = ?", l.idOf(t, imp, "credit_notes", "cn-harbor-workstation")).
				Take(&x).Error; err != nil {
				t.Fatal(err)
			}
			l.change(t, "credit_note_taxes", x.ID, "amount", 600)
		}, "a credit note has changed since"},
		{"a credit note voided", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "credit_notes", l.idOf(t, imp, "credit_notes", "cn-harbor-workstation"), "status",
				models.CreditNoteVoid)
		}, "a credit note has changed since"},
		{"a refund given", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.Refund{
				PaymentID: l.idOf(t, imp, "payments", "pay-copperline-december"), Amount: 100,
				Reason: models.RefundCustomerAsked, RefundedOn: "2026-12-08", RefundedBy: "Alex Rivera", CreatedAt: later,
			})
		}, "a refund has been given since"},
		{"a refund's allocation changed", func(t *testing.T, l *lab, imp models.Import) {
			var x models.RefundAllocation
			if err := l.db.Where("refund_id = ?", l.idOf(t, imp, "refunds", "ref-bluebird-twice")).Take(&x).
				Error; err != nil {
				t.Fatal(err)
			}
			l.change(t, "refund_allocations", x.ID, "amount", 600)
		}, "a refund has changed since"},
		{"a subscription added", func(t *testing.T, l *lab, imp models.Import) {
			next := "2027-01-01"
			mustCreate(t, l.db, &models.Subscription{
				CustomerID: l.idOf(t, imp, "customers", "cus-harbor-pine"), Name: "Backups",
				Status: models.SubscriptionScheduled, Currency: "USD", EveryCount: 1, EveryUnit: models.EveryMonths,
				OnDay: 1, StartsOn: next, NextRunOn: &next, CreatedAt: later, UpdatedAt: later,
			})
		}, "a subscription has been added since"},
		{"a subscription paused", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "subscriptions", l.idOf(t, imp, "subscriptions", "sub-harbor-it"), "status",
				models.SubscriptionPaused)
		}, "a subscription has changed since"},
		{"a line added to a subscription", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.SubscriptionLine{
				SubscriptionID: l.idOf(t, imp, "subscriptions", "sub-harbor-it"), LineNo: 2, Kind: models.LineItem,
				Description: "Backups", Quantity: 1000, UnitPrice: 2500, Amount: 2500,
			})
		}, "a subscription has been added or changed since"},
		{"a subscription's history", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.SubscriptionChange{
				SubscriptionID: l.idOf(t, imp, "subscriptions", "sub-harbor-it"),
				CustomerID:     l.idOf(t, imp, "customers", "cus-harbor-pine"), HappenedOn: "2026-12-08",
				Kind: models.RecurringPaused, MonthlyBefore: 95000, Currency: "USD", CreatedAt: later,
			})
		}, "a subscription has changed since"},
		{"a subscription's history changed", func(t *testing.T, l *lab, imp models.Import) {
			var c models.SubscriptionChange
			if err := l.db.Where("subscription_id = ?", l.idOf(t, imp, "subscriptions", "sub-harbor-it")).Take(&c).
				Error; err != nil {
				t.Fatal(err)
			}
			l.change(t, "subscription_changes", c.ID, "happened_on", "2023-06-01")
		}, "a subscription has changed since"},
		{"a custom field added", func(t *testing.T, l *lab, _ models.Import) {
			mustCreate(t, l.db, &models.CustomField{
				RecordKind: models.FieldOnCustomer, Name: "Region", NameKey: "region", VarName: "region",
				Kind: models.FieldText, Choices: []string{}, SortNo: 5, CreatedAt: later, UpdatedAt: later,
			})
		}, "a custom field has been added since"},
		{"a custom field changed", func(t *testing.T, l *lab, imp models.Import) {
			l.change(t, "custom_fields", l.idOf(t, imp, "custom_fields", "cf-services"), "in_portal", false)
		}, "a custom field has changed since"},
		{"a customer's field filled in", func(t *testing.T, l *lab, imp models.Import) {
			mustCreate(t, l.db, &models.CustomValue{
				FieldID:  l.idOf(t, imp, "custom_fields", "cf-po-required"),
				RecordID: l.idOf(t, imp, "customers", "cus-juniper-ridge"), Value: models.FieldYes, UpdatedAt: later,
			})
		}, "a record's custom fields have been filled in since"},
		{"what a customer holds in a field changed", func(t *testing.T, l *lab, imp models.Import) {
			var v models.CustomValue
			if err := l.db.Where("field_id = ? AND record_id = ?", l.idOf(t, imp, "custom_fields", "cf-services"),
				l.idOf(t, imp, "customers", "cus-harbor-pine")).Take(&v).Error; err != nil {
				t.Fatal(err)
			}
			l.change(t, "custom_values", v.ID, "value", `["Managed IT"]`)
		}, "what a record holds in a custom field has changed since"},
		{"a note gone", func(t *testing.T, l *lab, _ models.Import) {
			if err := l.db.Where("id > 0").Delete(&models.CustomerNote{}).Error; err != nil {
				t.Fatal(err)
			}
		}, "a customer has changed since"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.imported(t)
			tc.since(t, l, imp)
			reason, err := l.svc.Refusal(context.Background(), &imp)
			if err != nil || string(reason) != tc.says {
				t.Fatalf("Refusal = %q, %v, want %q", reason, err, tc.says)
			}
			_, err = l.svc.Undo(context.Background(), l.alex, imp.ID)
			if tc.says == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict ||
				e.Message != "Undo is no longer possible: "+tc.says+"." {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// mustCreate writes row past every service, failing the test if it cannot.
func mustCreate(t *testing.T, gdb *gorm.DB, row any) {
	t.Helper()
	if err := gdb.Create(row).Error; err != nil {
		t.Fatal(err)
	}
}

// partOf is the ID of the row of table, a part of the project the import
// wrote with the file's id, at place among them.
func (l *lab) partOf(t *testing.T, imp models.Import, table, project string, place int) uint64 {
	t.Helper()
	var ids []uint64
	if err := l.db.Table(table).Where("project_id = ? AND sort_no = ?", l.idOf(t, imp, "projects", project), place).
		Pluck("id", &ids).Error; err != nil || len(ids) != 1 {
		t.Fatalf("%s of %s at %d: %v (%v)", table, project, place, ids, err)
	}
	return ids[0]
}

// change sets column of the row of table with id to value, past every
// service.
func (l *lab) change(t *testing.T, table string, id uint64, column string, value any) {
	t.Helper()
	if err := l.db.Table(table).Where("id = ?", id).Update(column, value).Error; err != nil {
		t.Fatal(err)
	}
}

func TestUndoRefusesWhatIsNotImported(t *testing.T) {
	for _, tc := range []struct {
		status string
		says   string
	}{
		{models.ImportCounted, "Only an import that was imported can be undone."},
		{models.ImportUndone, "Only an import that was imported can be undone."},
		{models.ImportUndoing, "An import is running. Try again once it has ended."},
	} {
		t.Run(tc.status, func(t *testing.T) {
			l := newLab(t)
			imp := l.counted(t, Sample())
			l.set(t, imp.ID, map[string]any{"status": tc.status})
			_, err := l.svc.Undo(context.Background(), l.alex, imp.ID)
			if e, ok := apierr.As(err); !ok || e.Message != tc.says {
				t.Errorf("err = %v", err)
			}
		})
	}
	t.Run("an import there is not", func(t *testing.T) {
		l := newLab(t)
		_, err := l.svc.Undo(context.Background(), l.alex, 99)
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeNotFound {
			t.Errorf("err = %v", err)
		}
	})
}

func TestUndoClaims(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	if e, ok := apierr.As(l.svc.claimUndo(context.Background(), 99)); !ok || e.Code != apierr.CodeConflict {
		t.Errorf("claiming the undo of no import: %v", e)
	}
	run := models.ImportRunning
	other := models.Import{
		Source: models.ImportSourceFile, Status: models.ImportDryRunning, FileName: "other.zip", StartedBy: "Sam Ortiz",
		RunningKey: &run, HeartbeatAt: &testNow, CreatedAt: testNow, UpdatedAt: testNow,
	}
	mustCreate(t, l.db, &other)
	_, err := l.svc.Undo(context.Background(), l.alex, imp.ID)
	if e, ok := apierr.As(err); !ok || !strings.Contains(e.Message, "An import is running") {
		t.Errorf("err = %v", err)
	}
	testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Update, Table: "imports"})
	if err := l.svc.claimUndo(context.Background(), imp.ID); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("err = %v", err)
	}
}

func TestUndoCannotSeeWhetherItCan(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	testsupport.Fail(t, l.db, testsupport.Fault{Op: testsupport.Query, Table: "activity"})
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("err = %v", err)
	}
}

// What was done since the undo was asked for, and before it ran, ends it as
// it would have been refused.
func TestAnUndoRefusedAsItRuns(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, l.db, &models.Customer{Name: "Lakeside Clinic", Slug: "lakeside-clinic", UpdatedAt: testNow})
	l.drain(context.Background())
	got := l.want(t, imp.ID, models.ImportImported)
	if got.Problem != "Undo is no longer possible: a customer has been added since." || got.RunningKey != nil {
		t.Errorf("problem %q, running %v", got.Problem, got.RunningKey)
	}
	if n := l.rows(t, "invoices"); n != 20 {
		t.Errorf("%d invoices kept", n)
	}
}

func TestAnUndoThatFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
		// cols break the import's row first.
		cols map[string]any
	}{
		{"reading the import", testsupport.Fault{Op: testsupport.Query, Table: "imports"}, nil},
		{"the counts it moved", testsupport.Fault{}, map[string]any{"counters_before": "{"}},
		{"what it came to", testsupport.Fault{}, map[string]any{"result": "{"}},
		{"where the tables stood", testsupport.Fault{}, map[string]any{"ids_before": "{"}},
		{"looking for rows added", testsupport.Fault{Op: testsupport.Query, Table: "payment_allocations"}, nil},
		{"looking for rows naming it", testsupport.Fault{Op: testsupport.Query, Table: "portal_sessions"}, nil},
		// After the two namers of document links, the links it made opened.
		{"looking for an earlier link opened", testsupport.Fault{Op: testsupport.Query, Table: "document_links",
			After: 2}, nil},
		{"looking at the activity", testsupport.Fault{Op: testsupport.Query, Table: "activity"}, nil},
		{"reading what it wrote", testsupport.Fault{Op: testsupport.Query, Table: "import_rows"}, nil},
		{"summing a row", testsupport.Fault{Op: testsupport.Query, Table: "payment_allocations", After: 1}, nil},
		// After the reading of each table's rows, to sum them.
		{"reading what it wrote, to delete", testsupport.Fault{Op: testsupport.Query, Table: "import_rows",
			After: len(carried)}, nil},
		{"deleting a row", testsupport.Fault{Op: testsupport.Delete, Table: "customers"}, nil},
		{"putting a count back", testsupport.Fault{Op: testsupport.Update, Table: "counters"}, nil},
		{"forgetting what it wrote", testsupport.Fault{Op: testsupport.Delete, Table: "import_rows"}, nil},
		{"its entry", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, nil},
		{"keeping it undone", testsupport.Fault{Op: testsupport.Update, Table: "imports"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			imp := l.imported(t)
			if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
				t.Fatal(err)
			}
			if tc.cols != nil {
				l.set(t, imp.ID, tc.cols)
			}
			j, _ := l.svc.next()
			if tc.fault.Op == "" {
				l.svc.do(context.Background(), j)
			} else {
				failingWhile(t, l.db, func() { l.svc.do(context.Background(), j) }, tc.fault)
			}
			got := l.row(t, imp.ID)
			if tc.fault.Op == testsupport.Update && tc.fault.Table == "imports" {
				// What it came to cannot be kept either: it waits to be found
				// stopped.
				if got.Status != models.ImportUndoing {
					t.Errorf("the import is %s", got.Status)
				}
				return
			}
			if got.Status != models.ImportImported || got.Problem != string(undoFailed) || got.RunningKey != nil {
				t.Errorf("the import is %s (%q), running %v", got.Status, got.Problem, got.RunningKey)
			}
			if n := l.rows(t, "invoices"); n != 20 {
				t.Errorf("%d invoices kept", n)
			}
		})
	}
}

func TestAnUndoTheServerStopped(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	if _, err := l.svc.Undo(context.Background(), l.alex, imp.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := l.db.Callback().Delete().Before("gorm:delete").Register("test:stop", func(tx *gorm.DB) {
		if tx.Statement.Table == "invoices" {
			cancel()
		}
	}); err != nil {
		t.Fatal(err)
	}
	l.drain(ctx)
	got := l.want(t, imp.ID, models.ImportImported)
	if got.Problem != string(undoStopped) || got.RunningKey != nil {
		t.Errorf("problem %q, running %v", got.Problem, got.RunningKey)
	}
	if n := l.rows(t, "invoices"); n != 20 {
		t.Errorf("%d invoices kept", n)
	}
}

// An undo stopped with its server is found so, as a run is, and its import
// is imported again.
func TestAStoppedUndoIsImportedAgain(t *testing.T) {
	l := newLab(t)
	imp := l.imported(t)
	long := testNow.Add(-3 * time.Minute)
	l.set(t, imp.ID, map[string]any{
		"status": models.ImportUndoing, "running_key": models.ImportRunning, "heartbeat_at": long,
	})
	if db.SingleWriter(l.db) {
		l.svc.start(context.Background())
	} else if err := l.svc.failStale(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := l.want(t, imp.ID, models.ImportImported)
	if got.Problem != string(undoStopped) || got.RunningKey != nil {
		t.Errorf("problem %q, running %v", got.Problem, got.RunningKey)
	}
}
