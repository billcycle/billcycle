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

package models

import "time"

// ScheduledSend is a draft invoice set to be sent later: when, and the email
// it goes with, as the send window had it when it was scheduled. A draft has
// one at most.
//
// The draft keeps no number while it waits, so that one called off leaves no
// gap in the year's numbers: it takes the next when it goes. Its email was
// written for the number the window said it would take, WrittenFor, which
// other invoices sent in the meantime may have taken; where the email names
// it, it is written as the number given when it goes.
//
// A send that could not be made, because what it needs changed while it
// waited (the customer was archived, say), is kept with why, FailedAt and
// Problem, for the draft to say so until somebody sends it, schedules it
// again or lets it go. A waiting send has neither.
//
// Nothing claims a send for the instance making it, as the outbox claims an
// email: a send is made in one transaction that locks its draft and finds the
// send still waiting first, so of two instances at it together, the second
// finds it made.
type ScheduledSend struct {
	ID        uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	InvoiceID uint64 `gorm:"column:invoice_id;not null;uniqueIndex:idx_scheduled_sends_invoice_id"`
	// SendAt is when it goes, which the worker looks for every minute.
	SendAt time.Time `gorm:"column:send_at;not null;index:idx_scheduled_sends_send_at"`
	// SendTo, Subject and Message are the email, as the send window had
	// them, less any address let go since (people.LetGo), and WrittenFor
	// the number it was written for.
	SendTo     []string `gorm:"column:send_to;type:text;not null;serializer:json"`
	Subject    string   `gorm:"column:subject;size:255;not null"`
	Message    string   `gorm:"column:message;type:text;not null"`
	WrittenFor string   `gorm:"column:written_for;size:64;not null"`
	// ScheduledBy is who scheduled it, by name: the invoice says they sent
	// it when it goes.
	ScheduledBy string    `gorm:"column:scheduled_by;size:255;not null"`
	CreatedAt   time.Time `gorm:"column:created_at;not null"`
	// FailedAt is when it could not be made, and Problem why, in the words
	// the send was refused with.
	FailedAt *time.Time `gorm:"column:failed_at"`
	Problem  string     `gorm:"column:problem;size:1000;not null"`
	// AttachPDF is whether the email carries the invoice's PDF, as the send
	// window said.
	AttachPDF bool `gorm:"column:attach_pdf;not null;default:false"`
}

// TableName is the scheduled_sends table.
func (ScheduledSend) TableName() string { return "scheduled_sends" }

// Waiting reports whether the send is still to be made, rather than one
// that could not be.
func (s *ScheduledSend) Waiting() bool { return s.FailedAt == nil }
