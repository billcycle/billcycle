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
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// records are what an export of everything holds, as one moment had them
// (load), with what the lists show beside them.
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

	staff     map[uint64]string
	customers []models.Customer
	customer  map[uint64]*models.Customer
	// members are each customer's people, by the customer's ID, as far as
	// how far they came into the portal says.
	members map[uint64][]models.Member

	subscriptions []models.Subscription
	invoices      []models.Invoice
	invoice       map[uint64]*models.Invoice
	// scheduled are the drafts waiting to be sent at a time chosen, by the
	// invoice's ID.
	scheduled map[uint64]bool

	payments []models.Payment
	payment  map[uint64]*models.Payment
	// failures are why each payment that failed did, by its ID, in the
	// provider's words, as the list says it.
	failures map[uint64]string
	refunds  []models.Refund

	creditNotes []models.CreditNote
	creditNote  map[uint64]*models.CreditNote

	quotes   []models.Quote
	products []models.Product

	projects []models.Project
	project  map[uint64]*models.Project
	tasks    map[uint64]string
	entries  []models.TimeEntry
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

// load reads every record an export of everything holds, in one
// transaction that sees one moment (db.WithSnapshot): an invoice and the
// payments towards it are read as they stood together, so that what an
// export says adds up as the import file of it is checked to. also, when
// given, reads what else it needs in the same transaction, once the
// records are read, as an export of everything reads what the list of
// customers shows beside each (besides).
func (s *Service) load(ctx context.Context, also func(tx *gorm.DB, r *records) error) (*records, error) {
	r := &records{zone: s.zone()}
	r.today = s.now().In(r.zone).Format(time.DateOnly)
	err := db.WithSnapshot(ctx, s.db, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx)
		var staff []models.Staff
		var members []models.Membership
		var sends []models.ScheduledSend
		var tries []models.PaymentTry
		var tasks []models.ProjectTask
		reads := []struct {
			what  string
			read  *gorm.DB
			into  any
			order string
		}{
			{"staff", q.Select("id", "name"), &staff, "id"},
			{"customers", q, &r.customers, "name_key, id"},
			{"customers' people", q.Select("id", "customer_id", "invited_at", "visited_at"), &members, "id"},
			{"subscriptions", q, &r.subscriptions, "id"},
			{"invoices", q, &r.invoices, "issued_on DESC, id DESC"},
			{"scheduled sends", q.Select("id", "invoice_id", "failed_at"), &sends, "id"},
			{"payments", q, &r.payments, "received_on DESC, id DESC"},
			{"failed payments' tries", q.Select("id", "payment_id", "failure_message").
				Where("payment_id IS NOT NULL AND failure_message <> ''"), &tries, "id"},
			{"refunds", q, &r.refunds, "refunded_on DESC, id DESC"},
			{"credit notes", q, &r.creditNotes, "issued_on DESC, id DESC"},
			{"quotes", q, &r.quotes, "issued_on DESC, id DESC"},
			{"products", q, &r.products, "name_key, id"},
			{"projects", q, &r.projects, "name, id"},
			{"projects' tasks", q.Select("id", "name"), &tasks, "id"},
			{"time", q, &r.entries, "worked_on DESC, id DESC"},
		}
		for _, read := range reads {
			if err := read.read.Order(read.order).Find(read.into).Error; err != nil {
				return fmt.Errorf("read the %s: %w", read.what, err)
			}
		}
		r.index(staff, members, sends, tries, tasks)
		if also == nil {
			return nil
		}
		return also(tx, r)
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// index keeps the records read by their IDs, as the files look them up.
func (r *records) index(staff []models.Staff, members []models.Membership, sends []models.ScheduledSend,
	tries []models.PaymentTry, tasks []models.ProjectTask) {
	r.staff = make(map[uint64]string, len(staff))
	for _, st := range staff {
		r.staff[st.ID] = st.Name
	}
	r.customer = make(map[uint64]*models.Customer, len(r.customers))
	for i := range r.customers {
		r.customer[r.customers[i].ID] = &r.customers[i]
	}
	r.members = map[uint64][]models.Member{}
	for _, m := range members {
		r.members[m.CustomerID] = append(r.members[m.CustomerID], models.Member{Membership: m})
	}
	r.invoice = make(map[uint64]*models.Invoice, len(r.invoices))
	for i := range r.invoices {
		r.invoice[r.invoices[i].ID] = &r.invoices[i]
	}
	r.scheduled = map[uint64]bool{}
	for _, send := range sends {
		if inv, ok := r.invoice[send.InvoiceID]; ok && inv.Status == models.InvoiceDraft && send.Waiting() {
			r.scheduled[send.InvoiceID] = true
		}
	}
	r.payment = make(map[uint64]*models.Payment, len(r.payments))
	for i := range r.payments {
		r.payment[r.payments[i].ID] = &r.payments[i]
	}
	r.failures = map[uint64]string{}
	for _, t := range tries {
		if p, ok := r.payment[*t.PaymentID]; ok && p.Status == models.PaymentFailed {
			r.failures[p.ID] = t.FailureMessage
		}
	}
	r.creditNote = make(map[uint64]*models.CreditNote, len(r.creditNotes))
	for i := range r.creditNotes {
		r.creditNote[r.creditNotes[i].ID] = &r.creditNotes[i]
	}
	r.project = make(map[uint64]*models.Project, len(r.projects))
	for i := range r.projects {
		r.project[r.projects[i].ID] = &r.projects[i]
	}
	r.tasks = make(map[uint64]string, len(tasks))
	for _, t := range tasks {
		r.tasks[t.ID] = t.Name
	}
}
