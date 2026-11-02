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

// Who an activity entry says did something.
const (
	// ActorStaff is a member of staff, signed in to admin.
	ActorStaff = "staff"
	// ActorCustomer is a customer, or a person acting for one, in the portal.
	ActorCustomer = "customer"
	// ActorSystem is BillCycle itself: a worker, or a command run on the
	// server.
	ActorSystem = "system"
)

// Activity is one thing that happened that somebody may ask about later: who
// did it, when, from where, and what it changed. Admin's Activity page lists
// them, newest first.
//
// An entry is written in the same transaction as the change it describes, so
// the trail can neither claim what was rolled back nor miss what was not. It
// has no foreign keys: it outlives what it is about, and the people in it.
type Activity struct {
	ID         uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	OccurredAt time.Time `gorm:"column:occurred_at;not null;index:idx_activity_occurred_at"`
	// ActorKind is one of the Actor constants.
	ActorKind string `gorm:"column:actor_kind;size:16;not null"`
	// ActorID is the staff member's or the customer's ID, and nil for the
	// system.
	ActorID *uint64 `gorm:"column:actor_id"`
	// ActorName is who it was as they were named at the time, so the entry
	// still reads right once they are renamed or gone.
	ActorName string `gorm:"column:actor_name;size:255;not null"`
	// Action is what happened, as a dotted name ("settings.changed").
	Action string `gorm:"column:action;size:64;not null;index:idx_activity_action"`
	// Details are what the page needs to say more, as a JSON object: for a
	// settings change, each setting before and after. Never a secret.
	Details string `gorm:"column:details;type:text;not null"`
	// IPAddress is where the request that did it came from, as the trusted
	// proxies report it, and empty for the system.
	IPAddress string `gorm:"column:ip_address;size:45;not null"`
	// RequestID meets the entry with the server's log lines for the same
	// request.
	RequestID string `gorm:"column:request_id;size:64;not null"`

	// CustomerID is the customer the entry concerns, if any, so that a
	// customer's page can list everything that happened with them: their own
	// changes and those of their invoices alike.
	CustomerID *uint64 `gorm:"column:customer_id;index:idx_activity_customer_id"`
	// SubjectKind and SubjectID are what the entry is about ("customer",
	// 12), for the page to lead to; empty and nil for an entry about nothing
	// in particular, such as a sign-in.
	SubjectKind string  `gorm:"column:subject_kind;size:32;not null;default:'';index:idx_activity_subject,priority:1"`
	SubjectID   *uint64 `gorm:"column:subject_id;index:idx_activity_subject,priority:2"`
}

// TableName is the activity table.
func (Activity) TableName() string { return "activity" }

// The kinds of thing an activity entry can be about.
const (
	SubjectCustomer     = "customer"
	SubjectProduct      = "product"
	SubjectInvoice      = "invoice"
	SubjectPayment      = "payment"
	SubjectSubscription = "subscription"
	SubjectCreditNote   = "credit_note"
	SubjectQuote        = "quote"
	SubjectProject      = "project"
)
