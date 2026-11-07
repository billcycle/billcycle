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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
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

// Reader is the person who reads a customer's emails in the portal: the
// customer whose portal is open, the person's own address, and the topics
// their role at the customer reads on the portal's other pages.
type Reader struct {
	CustomerID uint64
	Email      string
	Topics     []Topic
}

// theirs narrows emails to those r reads: of the kinds that go to customers,
// those about what their role reads elsewhere in the portal, and those sent
// to their own address, whatever they are about, as they have had them. So
// an email that carries a way in to the portal, or a code, is read by
// whoever it was sent to alone, and one to staff by nobody, though it is
// about the customer and kept with them.
//
// An address is matched whatever its case. MySQL's collations leave accents
// out of it as well, as they do in the index that keeps one person to an
// address there, so no two people differ by those alone.
func (r Reader) theirs(emails *gorm.DB) *gorm.DB {
	var kinds, read []string
	for _, k := range Kinds {
		if !k.Customer {
			continue
		}
		kinds = append(kinds, k.Name)
		if slices.Contains(r.Topics, k.Topic) {
			read = append(read, k.Name)
		}
	}
	return emails.Where("emails.customer_id = ? AND emails.staff_id IS NULL", r.CustomerID).
		Where("emails.template IN ? OR (emails.template IN ? AND LOWER(emails.to_address) = ?)",
			read, kinds, utils.FoldEmail(r.Email))
}

// SentTo is the last n sendings of those r reads, the newest first, for the
// portal's Emails. A sending is never more emails than an invoice has
// addresses, so the last n are among the last n × MaxSendTo emails, and
// those are all that is read. One r reads as it came to their own address
// names no other it went to.
func (s *Service) SentTo(ctx context.Context, r Reader, n int) ([]Sending, error) {
	var emails []models.Email
	err := s.db.WithContext(ctx).
		Select("id", "template", "subject", "to_address", "status", "created_at", "sent_at", "document_kind", "document_id").
		Scopes(r.theirs).Order("created_at DESC").Order("id DESC").Limit(n * models.MaxSendTo).
		Find(&emails).Error
	if err != nil {
		return nil, fmt.Errorf("read the emails sent to customer %d: %w", r.CustomerID, err)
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
// again, for r to see in the portal. Only one they read is found, as SentTo
// lists it: any other is answered as one there is none of, so that the
// portal says nothing of the others.
func (s *Service) MessageTo(ctx context.Context, r Reader, id uint64) (Shown, error) {
	l, err := s.find(ctx, id, r.theirs)
	if err != nil {
		return Shown{}, err
	}
	return s.written(ctx, l)
}
