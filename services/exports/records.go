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

package exports

import (
	"context"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// records are what an export of everything holds, as one moment had them
// (load), with what the lists show beside them and what the import file
// carries of each.
//
// They are held in memory while the export is written, as an import holds
// the records of its file while it reads them: what the file is made of is
// written part by part as it goes, and each PDF is drawn on its own, so
// that the records are the most an export holds at once.
type records struct {
	// today is the day it was where the business is as they were read, and
	// zone the business's time zone, which says the day of a moment.
	today string
	zone  *time.Location

	// staff are the team's names by their IDs; usernames their usernames,
	// by which an import file names them; and named the usernames by the
	// names records keep of who did what, the first of the team to have
	// each.
	staff     map[uint64]string
	usernames map[uint64]string
	named     map[string]string

	customers []models.Customer
	customer  map[uint64]*models.Customer
	// members are each customer's people, by the customer's ID, in the
	// order they were added: who they are, without what they sign in
	// with, and their place there.
	members map[uint64][]models.Member
	notes   map[uint64][]models.CustomerNote

	subscriptions []models.Subscription
	subscription  map[uint64]*models.Subscription
	subLines      map[uint64][]models.SubscriptionLine
	// changes are each subscription's history, the oldest first, which
	// says the day it was paused and the day it ended.
	changes map[uint64][]models.SubscriptionChange

	invoices []models.Invoice
	invoice  map[uint64]*models.Invoice
	// scheduled are the drafts waiting to be sent at a time chosen, by the
	// invoice's ID.
	scheduled map[uint64]bool
	lines     map[uint64][]models.InvoiceLine
	taxes     map[uint64][]models.InvoiceTax
	// fees are the late fees standing on each invoice, the first added
	// first; feesAdded are all that were ever added to it, those staff
	// removed since among them, as the accountant's late-fees.csv counts
	// each in the period it was added whatever became of it.
	fees      map[uint64][]models.LateFee
	feesAdded map[uint64][]models.LateFee

	payments []models.Payment
	payment  map[uint64]*models.Payment
	// failures are why each payment that failed did, by its ID, in the
	// provider's words, as the list says it.
	failures    map[uint64]string
	allocations map[uint64][]models.PaymentAllocation
	refunds     []models.Refund
	refundOffs  map[uint64][]models.RefundAllocation

	creditNotes []models.CreditNote
	creditNote  map[uint64]*models.CreditNote
	noteTaxes   map[uint64][]models.CreditNoteTax
	noteShares  map[uint64][]models.CreditNoteAllocation

	quotes     []models.Quote
	quote      map[uint64]*models.Quote
	quoteLines map[uint64][]models.QuoteLine
	quoteTaxes map[uint64][]models.QuoteTax
	// decision is the answer each quote was given, by its ID: one at
	// most, the answer it stands on.
	decision map[uint64]*models.QuoteDecision

	products []models.Product

	projects   []models.Project
	project    map[uint64]*models.Project
	tasks      map[uint64]string
	taskLists  map[uint64][]models.ProjectTask
	milestones map[uint64][]models.ProjectMilestone
	entries    []models.TimeEntry

	// fields are the custom fields, in the order Settings lists them, and
	// values what each record holds in them, by the kind of record and
	// its ID.
	fields []models.CustomField
	values map[held][]models.CustomValue
	// earlier are the hashes of the earlier links that lead to each
	// invoice and quote, by the kind of its link and its ID.
	earlier map[held][]string
}

// held names a record by its kind and ID: what holds custom fields' values
// (models.FieldOnCustomer and the like), or what an earlier link leads to
// (models.LinkInvoice, models.LinkQuote).
type held struct {
	kind string
	id   uint64
}

// day is the day moment t was where the business is, as days are kept:
// "2026-12-07"; "" for none.
func (r *records) day(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(r.zone).Format(time.DateOnly)
}

// customerName is the name of the customer with id, "" for none.
func (r *records) customerName(id *uint64) string {
	if id == nil {
		return ""
	}
	if c, ok := r.customer[*id]; ok {
		return c.Name
	}
	return ""
}

// invoiceNumber is the number of the invoice with id, "" for none and for a
// draft, which has none yet.
func (r *records) invoiceNumber(id *uint64) string {
	if id == nil {
		return ""
	}
	if inv, ok := r.invoice[*id]; ok && inv.Number != nil {
		return *inv.Number
	}
	return ""
}

// linked is an earlier link's hash, with the kind of document and the ID
// of the document its link opens.
type linked struct {
	PathHash   string
	Kind       string
	DocumentID uint64
}

// read are the rows load reads beside the records' own lists, which index
// keeps by what each belongs to.
type read struct {
	staff       []models.Staff
	people      []models.Person
	places      []models.Membership
	notes       []models.CustomerNote
	subLines    []models.SubscriptionLine
	changes     []models.SubscriptionChange
	sends       []models.ScheduledSend
	lines       []models.InvoiceLine
	taxes       []models.InvoiceTax
	fees        []models.LateFee
	tries       []models.PaymentTry
	allocations []models.PaymentAllocation
	refundOffs  []models.RefundAllocation
	noteTaxes   []models.CreditNoteTax
	noteShares  []models.CreditNoteAllocation
	quoteLines  []models.QuoteLine
	quoteTaxes  []models.QuoteTax
	decisions   []models.QuoteDecision
	tasks       []models.ProjectTask
	milestones  []models.ProjectMilestone
	values      []models.CustomValue
	earlier     []linked
}

// load reads every record an export of everything holds, in one
// transaction that sees one moment (db.WithSnapshot): an invoice and the
// payments towards it are read as they stood together, so that what an
// export says adds up as the import file of it is checked to. also, when
// given, reads what else it needs in the same transaction, once the
// records are read, as an export of everything reads what the list of
// customers shows beside each (besides).
//
// What anyone signs in with is never read: a person is read without
// their password's hash, and nothing is read of sessions, saved cards and
// bank accounts, document links or mail, but for the card or bank account
// each customer's autopay charges, as the list names it.
func (s *Service) load(ctx context.Context, also func(tx *gorm.DB, r *records) error) (*records, error) {
	r := &records{zone: s.zone()}
	r.today = s.now().In(r.zone).Format(time.DateOnly)
	var rd read
	err := db.WithSnapshot(ctx, s.db, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx)
		reads := []struct {
			what  string
			read  *gorm.DB
			into  any
			order string
		}{
			{"staff", q.Select("id", "name", "username"), &rd.staff, "id"},
			{"customers", q, &r.customers, "name_key, id"},
			{"people", q.Select("id", "name", "email", "signed_in_at", "password_at"), &rd.people, "id"},
			{"customers' people", q, &rd.places, "id"},
			{"customers' notes", q, &rd.notes, "id"},
			{"subscriptions", q, &r.subscriptions, "id"},
			{"subscriptions' lines", q, &rd.subLines, "subscription_id, line_no, id"},
			{"subscriptions' history", q, &rd.changes, "id"},
			{"invoices", q, &r.invoices, "issued_on DESC, id DESC"},
			{"invoices' lines", q, &rd.lines, "invoice_id, line_no, id"},
			{"invoices' taxes", q, &rd.taxes, "invoice_id, line_no, id"},
			{"late fees", q, &rd.fees, "invoice_id, fee_no, id"},
			{"scheduled sends", q.Select("id", "invoice_id", "failed_at"), &rd.sends, "id"},
			{"payments", q, &r.payments, "received_on DESC, id DESC"},
			{"failed payments' tries", q.Select("id", "payment_id", "failure_message").
				Where("payment_id IS NOT NULL AND failure_message <> ''"), &rd.tries, "id"},
			{"what the payments paid", q, &rd.allocations, "id"},
			{"refunds", q, &r.refunds, "refunded_on DESC, id DESC"},
			{"what the refunds came off", q, &rd.refundOffs, "id"},
			{"credit notes", q, &r.creditNotes, "issued_on DESC, id DESC"},
			{"credit notes' taxes", q, &rd.noteTaxes, "credit_note_id, id"},
			{"what the credit notes paid", q, &rd.noteShares, "id"},
			{"quotes", q, &r.quotes, "issued_on DESC, id DESC"},
			{"quotes' lines", q, &rd.quoteLines, "quote_id, line_no, id"},
			{"quotes' taxes", q, &rd.quoteTaxes, "quote_id, line_no, id"},
			{"quotes' answers", q, &rd.decisions, "id"},
			{"products", q, &r.products, "name_key, id"},
			{"projects", q, &r.projects, "name, id"},
			{"projects' tasks", q, &rd.tasks, "project_id, sort_no, id"},
			{"projects' milestones", q, &rd.milestones, "project_id, sort_no, id"},
			{"time", q, &r.entries, "worked_on DESC, id DESC"},
			{"custom fields", q, &r.fields, "sort_no, id"},
			{"what records hold in custom fields", q, &rd.values, "id"},
			{"earlier links", q.Table("earlier_links").
				Select("earlier_links.path_hash", "document_links.kind", "document_links.document_id").
				Joins("JOIN document_links ON document_links.id = earlier_links.link_id"), &rd.earlier,
				"earlier_links.id"},
		}
		for _, read := range reads {
			if err := read.read.Order(read.order).Find(read.into).Error; err != nil {
				return fmt.Errorf("read the %s: %w", read.what, err)
			}
		}
		if also == nil {
			return nil
		}
		return also(tx, r)
	})
	if err != nil {
		return nil, err
	}
	r.index(&rd)
	return r, nil
}

// index keeps the records read by their IDs, and what each holds by what
// it belongs to, as the files look them up.
func (r *records) index(rd *read) {
	r.staff = make(map[uint64]string, len(rd.staff))
	r.usernames = make(map[uint64]string, len(rd.staff))
	r.named = map[string]string{}
	for _, st := range rd.staff {
		r.staff[st.ID], r.usernames[st.ID] = st.Name, st.Username
		if _, ok := r.named[st.Name]; !ok {
			r.named[st.Name] = st.Username
		}
	}
	r.customer = byID(r.customers, func(c *models.Customer) uint64 { return c.ID })
	people := byID(rd.people, func(p *models.Person) uint64 { return p.ID })
	r.members = map[uint64][]models.Member{}
	for _, m := range rd.places {
		member := models.Member{Membership: m}
		if p, ok := people[m.PersonID]; ok {
			member.Person = *p
		}
		r.members[m.CustomerID] = append(r.members[m.CustomerID], member)
	}
	r.notes = byParent(rd.notes, func(n *models.CustomerNote) uint64 { return n.CustomerID })
	r.subscription = byID(r.subscriptions, func(s *models.Subscription) uint64 { return s.ID })
	r.subLines = byParent(rd.subLines, func(l *models.SubscriptionLine) uint64 { return l.SubscriptionID })
	r.changes = byParent(rd.changes, func(c *models.SubscriptionChange) uint64 { return c.SubscriptionID })
	r.invoice = byID(r.invoices, func(inv *models.Invoice) uint64 { return inv.ID })
	r.scheduled = map[uint64]bool{}
	for _, send := range rd.sends {
		if inv, ok := r.invoice[send.InvoiceID]; ok && inv.Status == models.InvoiceDraft && send.Waiting() {
			r.scheduled[send.InvoiceID] = true
		}
	}
	r.lines = byParent(rd.lines, func(l *models.InvoiceLine) uint64 { return l.InvoiceID })
	r.taxes = byParent(rd.taxes, func(x *models.InvoiceTax) uint64 { return x.InvoiceID })
	r.feesAdded = byParent(rd.fees, func(f *models.LateFee) uint64 { return f.InvoiceID })
	standing := slices.DeleteFunc(slices.Clone(rd.fees), func(f models.LateFee) bool { return !f.Standing() })
	r.fees = byParent(standing, func(f *models.LateFee) uint64 { return f.InvoiceID })
	r.payment = byID(r.payments, func(p *models.Payment) uint64 { return p.ID })
	r.failures = map[uint64]string{}
	for _, t := range rd.tries {
		if p, ok := r.payment[*t.PaymentID]; ok && p.Status == models.PaymentFailed {
			r.failures[p.ID] = t.FailureMessage
		}
	}
	r.allocations = byParent(rd.allocations, func(a *models.PaymentAllocation) uint64 { return a.PaymentID })
	r.refundOffs = byParent(rd.refundOffs, func(a *models.RefundAllocation) uint64 { return a.RefundID })
	r.creditNote = byID(r.creditNotes, func(n *models.CreditNote) uint64 { return n.ID })
	r.noteTaxes = byParent(rd.noteTaxes, func(x *models.CreditNoteTax) uint64 { return x.CreditNoteID })
	r.noteShares = byParent(rd.noteShares, func(a *models.CreditNoteAllocation) uint64 { return a.CreditNoteID })
	r.quote = byID(r.quotes, func(q *models.Quote) uint64 { return q.ID })
	r.quoteLines = byParent(rd.quoteLines, func(l *models.QuoteLine) uint64 { return l.QuoteID })
	r.quoteTaxes = byParent(rd.quoteTaxes, func(x *models.QuoteTax) uint64 { return x.QuoteID })
	r.decision = byID(rd.decisions, func(d *models.QuoteDecision) uint64 { return d.QuoteID })
	r.project = byID(r.projects, func(p *models.Project) uint64 { return p.ID })
	r.tasks = make(map[uint64]string, len(rd.tasks))
	for _, t := range rd.tasks {
		r.tasks[t.ID] = t.Name
	}
	r.taskLists = byParent(rd.tasks, func(t *models.ProjectTask) uint64 { return t.ProjectID })
	r.milestones = byParent(rd.milestones, func(m *models.ProjectMilestone) uint64 { return m.ProjectID })
	kinds := make(map[uint64]string, len(r.fields))
	for _, f := range r.fields {
		kinds[f.ID] = f.RecordKind
	}
	r.values = map[held][]models.CustomValue{}
	for _, v := range rd.values {
		if kind, ok := kinds[v.FieldID]; ok {
			at := held{kind, v.RecordID}
			r.values[at] = append(r.values[at], v)
		}
	}
	r.earlier = map[held][]string{}
	for _, l := range rd.earlier {
		at := held{l.Kind, l.DocumentID}
		r.earlier[at] = append(r.earlier[at], l.PathHash)
	}
}

// byID keeps rows by their IDs, each a pointer into rows.
func byID[T any](rows []T, id func(*T) uint64) map[uint64]*T {
	out := make(map[uint64]*T, len(rows))
	for i := range rows {
		out[id(&rows[i])] = &rows[i]
	}
	return out
}

// byParent keeps rows by the ID of what each belongs to, in the order they
// were read.
func byParent[T any](rows []T, parent func(*T) uint64) map[uint64][]T {
	out := map[uint64][]T{}
	for _, row := range rows {
		p := parent(&row)
		out[p] = append(out[p], row)
	}
	return out
}
