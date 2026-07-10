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

package mail

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// Sending is what the portal lists of the emails a customer was sent: the
// emails one change sent at once, as one row. An invoice sent to three
// addresses is three emails, each with a link of its own, and one sending.
type Sending struct {
	// ID is the email to the first address it went to, which the row opens.
	ID       uint64
	Template string
	Subject  string
	// At is when that email went, or when it was queued while it waits.
	At time.Time
	// To is every address it went to, in the order they were queued.
	To []string
	// Status is the sending's as a whole: failed when any of it failed, so
	// that an address that refused it is not hidden behind those that took
	// it; queued while any of it waits; sent when all of it went.
	Status string
}

// sendingGap is the longest between two emails of one sending, one queued
// after the other. They are queued in the one transaction that sends a
// document, which takes moments; the same document sent again comes from
// somebody asking again, seconds later at the soonest, and to an address the
// first sending had, which starts a sending of its own anyway.
const sendingGap = 2 * time.Second

// SentTo is the last n sendings to the customer with customerID, the newest
// first, for the portal's Emails. A sending is never more emails than an
// invoice has addresses, so the last n are among the last n × MaxSendTo
// emails, and those are all that is read.
func (s *Service) SentTo(ctx context.Context, customerID uint64, n int) ([]Sending, error) {
	var emails []models.Email
	err := s.db.WithContext(ctx).
		Select("id", "template", "subject", "to_address", "status", "created_at", "sent_at", "document_kind", "document_id").
		Where("customer_id = ?", customerID).Order("created_at DESC").Order("id DESC").Limit(n * models.MaxSendTo).
		Find(&emails).Error
	if err != nil {
		return nil, fmt.Errorf("read the emails sent to customer %d: %w", customerID, err)
	}
	found := sendings(emails)
	return found[:min(n, len(found))], nil
}

// sendings is emails, the newest first, as the sendings they were, the
// newest first: each run of emails with the same template, subject and
// document, each queued within sendingGap of the one after it and to an
// address the run has not had, is one.
func sendings(emails []models.Email) []Sending {
	var runs [][]models.Email
	for _, e := range emails {
		if last := len(runs) - 1; last >= 0 && sentWith(runs[last], e) {
			runs[last] = append(runs[last], e)
			continue
		}
		runs = append(runs, []models.Email{e})
	}
	out := make([]Sending, 0, len(runs))
	for _, run := range runs {
		slices.Reverse(run)
		first := run[0]
		sending := Sending{ID: first.ID, Template: first.Template, Subject: first.Subject, At: first.CreatedAt,
			Status: models.EmailSent}
		if first.SentAt != nil {
			sending.At = *first.SentAt
		}
		for _, e := range run {
			sending.To = append(sending.To, e.ToAddress)
			if e.Status == models.EmailFailed || (e.Status == models.EmailQueued && sending.Status == models.EmailSent) {
				sending.Status = e.Status
			}
		}
		out = append(out, sending)
	}
	return out
}

// sentWith reports whether e went in the same sending as run, the newest
// first, e being older than all of them.
func sentWith(run []models.Email, e models.Email) bool {
	newest, next := run[0], run[len(run)-1]
	return e.Template == newest.Template && e.Subject == newest.Subject && e.DocumentKind == newest.DocumentKind &&
		sameDocument(e.DocumentID, newest.DocumentID) && next.CreatedAt.Sub(e.CreatedAt) <= sendingGap &&
		!slices.ContainsFunc(run, func(o models.Email) bool { return strings.EqualFold(o.ToAddress, e.ToAddress) })
}

// sameDocument reports whether two emails' documents are the same row, or
// both none.
func sameDocument(a, b *uint64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// MessageTo is what the email with id said, as See the message writes it
// again, for the customer with customerID to see in the portal. Only an email
// they were sent is found: any other is answered as one there is none of, so
// that the portal says nothing of anybody else's.
func (s *Service) MessageTo(ctx context.Context, customerID, id uint64) (Shown, error) {
	l, err := s.find(ctx, id)
	if err != nil {
		return Shown{}, err
	}
	if l.CustomerID == nil || *l.CustomerID != customerID {
		return Shown{}, apierr.NotFound("There is no email %d.", id)
	}
	return s.written(ctx, l)
}
