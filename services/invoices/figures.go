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

package invoices

import (
	"context"
	"fmt"
	"time"

	"github.com/billcycle/billcycle/models"
)

// What admin's home page and the reports add up and list from the
// invoices: what is owed, what was billed in a period, how often each
// invoice owed has been reminded, and the scheduled sends that could not be
// made. Each is read as rows and added up by the caller, rather than by the
// database, whose sums are a different type on each engine; a business has
// never so many that it matters.

// Owing is an invoice somebody owes: sent, and neither paid nor void. Total
// is what is left to pay of it: its total, less what payments have paid.
// IssuedOn is the day it is dated, by which a report finds what is still
// owed on the invoices of a period, and Title what it is for, which the
// Aging report lists under its number.
type Owing struct {
	ID       uint64
	Number   string
	Title    string
	Currency string
	Total    int64
	IssuedOn string
	DueOn    string
	// Customer and Slug are the customer's name and the slug their page is
	// at, as they are now.
	Customer string
	Slug     string
}

// Owing reads every invoice owed, the earliest due first, and of those due
// on the same day the first sent.
func (s *Service) Owing(ctx context.Context) ([]Owing, error) {
	out := []Owing{}
	if err := s.joined(ctx).Where("invoices.status = ?", models.InvoiceDue).
		Select("invoices.id, invoices.number, invoices.title, invoices.currency, " +
			"invoices.total - invoices.amount_paid AS total, " +
			"invoices.issued_on, invoices.due_on, " +
			"customers.name AS customer, customers.slug").
		Order("invoices.due_on").Order("invoices.id").Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("find the invoices owed: %w", err)
	}
	return out, nil
}

// Billed is an invoice that went out, by the day it is dated, in its
// currency, and whose it is: the customer's name and the slug their page is
// at, as they are now, by which a report adds up what each customer was
// billed.
type Billed struct {
	IssuedOn string
	Currency string
	Total    int64
	Customer string
	Slug     string
}

// Billed reads the invoices dated from from to to, both days included, that
// were sent and not voided since: what was billed then. A void invoice is
// left out, as it is billed again by the one made in its place.
func (s *Service) Billed(ctx context.Context, from, to string) ([]Billed, error) {
	out := []Billed{}
	if err := s.joined(ctx).
		Where("invoices.status <> ? AND invoices.status <> ? AND invoices.issued_on >= ? AND invoices.issued_on <= ?",
			models.InvoiceDraft, models.InvoiceVoid, from, to).
		Select("invoices.issued_on, invoices.currency, invoices.total, customers.name AS customer, customers.slug").
		Order("invoices.issued_on").Order("invoices.id").Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("find the invoices billed: %w", err)
	}
	return out, nil
}

// AnySent is whether an invoice has ever been sent, void since or not: until
// one has, nothing has been billed, and home is the first day's page.
func (s *Service) AnySent(ctx context.Context) (bool, error) {
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).Where("number IS NOT NULL").
		Limit(1).Pluck("id", &ids).Error; err != nil {
		return false, fmt.Errorf("find whether an invoice was sent: %w", err)
	}
	return len(ids) > 0, nil
}

// RemindersSent counts the reminders each invoice of ids has had, before its
// due date and after, on their own or by hand: the entries Activity keeps of
// them. An invoice never reminded is not in the answer.
func (s *Service) RemindersSent(ctx context.Context, ids []uint64) (map[uint64]int, error) {
	out := map[uint64]int{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		SubjectID uint64
		N         int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Activity{}).Select("subject_id, COUNT(*) AS n").
		Where("action = ? AND subject_kind = ? AND subject_id IN ?", ActionReminded, models.SubjectInvoice, ids).
		Group("subject_id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("count the invoices' reminders: %w", err)
	}
	for _, r := range rows {
		out[r.SubjectID] = int(r.N)
	}
	return out, nil
}

// NotSent is a draft whose scheduled send could not be made, which keeps why
// until somebody sends it, schedules it again or dismisses it.
type NotSent struct {
	InvoiceID uint64
	Customer  string
	Slug      string
	Problem   string
	FailedAt  time.Time
}

// NotSent reads the scheduled sends that could not be made, the first to
// fail first.
func (s *Service) NotSent(ctx context.Context) ([]NotSent, error) {
	out := []NotSent{}
	if err := s.db.WithContext(ctx).Model(&models.ScheduledSend{}).
		Joins("JOIN invoices ON invoices.id = scheduled_sends.invoice_id").
		Joins("JOIN customers ON customers.id = invoices.customer_id").
		Where("scheduled_sends.failed_at IS NOT NULL").
		Select("scheduled_sends.invoice_id, customers.name AS customer, customers.slug, " +
			"scheduled_sends.problem, scheduled_sends.failed_at").
		Order("scheduled_sends.failed_at").Order("scheduled_sends.id").Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("find the sends not made: %w", err)
	}
	return out, nil
}
