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

import (
	"strings"
	"time"
)

// Person is somebody who signs in to the portal, or is sent its emails, for
// one customer or for several: a bookkeeper who pays for three customers is
// one person, with one address, one password and one set of devices, and a
// membership of each (Membership).
//
// A person is their address, kept a second time folded (EmailKey) with a
// unique index on it, as a customer's contact's is: signing in finds them by
// it, and adding an address that already signs in adds the customer to that
// sign-in rather than making somebody new. Each customer's contact is one of
// its people.
type Person struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Name is what they are called, or their address when nobody gave them
	// a name, so that every person can be named on a page (Named).
	Name     string `gorm:"column:name;size:255;not null"`
	Email    string `gorm:"column:email;size:254;not null"`
	EmailKey string `gorm:"column:email_key;size:254;not null;uniqueIndex:idx_people_email_key"`
	// Firm is the business they work for when it is not the customer's, as
	// a bookkeeper's is: theirs, whichever customer they sign in for.
	Firm string `gorm:"column:firm;size:255;not null;default:''"`
	// PasswordHash is the password they chose to sign in with, hashed
	// (services/password), or "" while they sign in with emailed links
	// alone, which always work; PasswordAt is when they chose it.
	PasswordHash string     `gorm:"column:password_hash;size:255;not null;default:''"`
	PasswordAt   *time.Time `gorm:"column:password_at"`
	// The lock wrong passwords put on it (password.Lockout), on the row as
	// staff's is: when the last wrong one was typed, when a lock they caused
	// ends, and, below, how many came in a row. It is the person's, so it
	// holds whichever customer they sign in for.
	FailedAt    *time.Time `gorm:"column:failed_at"`
	LockedUntil *time.Time `gorm:"column:locked_until"`
	// SignedInAt is when they last signed in, for any customer of theirs.
	SignedInAt    *time.Time `gorm:"column:signed_in_at"`
	FailedSignIns int        `gorm:"column:failed_sign_ins;not null;default:0"`
	CreatedAt     time.Time  `gorm:"column:created_at;not null"`
	// UpdatedAt is when their own details last changed: their name, their
	// address as written, or their password. It is set by the service's
	// clock rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the people table.
func (Person) TableName() string { return "people" }

// Named is what the person is called by when they are greeted or written to:
// their name, or "" for one known only by their address, whose Name is that
// address, and who is written to by it alone, as a customer whose contact
// has no name always was.
func (p *Person) Named() string {
	if strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(p.Email)) {
		return ""
	}
	return p.Name
}

// What a person can do for a customer (Membership.Role).
const (
	// MemberOwner is an account owner: everything a customer can do in the
	// portal. A customer's contact is always one.
	MemberOwner = "owner"
	// MemberPays sees and pays invoices, and sees payments and receipts.
	MemberPays = "pays"
	// MemberQuotes sees invoices and quotes, and approves or declines
	// quotes.
	MemberQuotes = "quotes"
	// MemberEmail gets copies by email, and cannot sign in.
	MemberEmail = "email"
)

// Membership is a person's place at one customer: what they can do there,
// what they get by email from it, their title there, whether they are its
// contact, and when they were last invited and last came. A person belongs
// to each customer once, which the unique index on the pair holds; its
// first column serves the lookups by customer, and person_id has an index
// of its own for those by person.
//
// It has no foreign keys, as nothing else here does: a customer is never
// deleted, and a membership goes when the person stops belonging.
type Membership struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;uniqueIndex:idx_customer_people_pair,priority:1"`
	PersonID   uint64 `gorm:"column:person_id;not null;uniqueIndex:idx_customer_people_pair,priority:2;index:idx_customer_people_person_id"`
	// Role is one of the Member constants.
	Role string `gorm:"column:role;size:16;not null"`
	// Contact is whether they are the customer's contact, whom
	// customers.contact and customers.email name: one person at each
	// customer with an address, and always an owner.
	Contact bool   `gorm:"column:contact;not null;default:false"`
	Title   string `gorm:"column:title;size:255;not null;default:''"`
	// What they leave out of what the customer is sent, each their own
	// choice for this customer, saying what is turned off for the reason
	// Customer.RemindersOff does: their address left out of where a
	// receipt and a new quote go, and out of reminders. Invoices have no
	// switch of their own: they go to the addresses on the customer's
	// SendTo.
	ReceiptsOff  bool `gorm:"column:receipts_off;not null;default:false"`
	QuotesOff    bool `gorm:"column:quotes_off;not null;default:false"`
	RemindersOff bool `gorm:"column:reminders_off;not null;default:false"`
	// InvitedAt is when staff last sent them a way in to this customer: the
	// invitation, or a sign-in link from the customer's form. VisitedAt is
	// when they last used the portal for this customer: signed in to it, or
	// came back to a session open on it.
	InvitedAt *time.Time `gorm:"column:invited_at"`
	VisitedAt *time.Time `gorm:"column:visited_at"`
	// AddedBy is who added them to the customer, as named then: for a
	// contact, whoever added the customer.
	AddedBy   string    `gorm:"column:added_by;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// UpdatedAt is when staff or the person last changed what they are
	// here: their role, their title, their switches, or whether they are the
	// contact. Visits and invitations have columns of their own.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
	// KnownAs is what an account owner who added them in the portal called
	// them: the name typed, or their address when none was, so that it is
	// "" only for somebody staff or an import added. The customer knows them
	// by it, and by nothing else, until they come to its portal
	// (Member.Known).
	KnownAs string `gorm:"column:known_as;size:255;not null;default:''"`
}

// TableName is the table joining people to customers.
func (Membership) TableName() string { return "customer_people" }

// KnownByName reports whether all the customer knows of the person is an
// address and what an account owner who added them there called them
// (KnownAs): until they come to the portal for it. The contact is named by
// the customer's form, and somebody staff or an import added by who they
// are.
func (m Membership) KnownByName() bool {
	return m.KnownAs != "" && m.VisitedAt == nil && !m.Contact
}

// Member is a person as one customer has them: who they are, and their place
// there. It is not a table: a customer's members are read from both
// (services/people), for what is worked out from them without a query here.
type Member struct {
	Person     Person
	Membership Membership
}

// Known is the person as the customer knows them: how its other people see
// them in the portal, and who the emails it is sent say they are to. It is
// who they are, but for one known by a name alone (KnownByName): the address
// the owner typed may be anybody's, so they are what the owner called them,
// at that address, however it is written, with no firm, and nothing says
// whether the business knew them already, or as whom.
func (m Member) Known() Person {
	if !m.Membership.KnownByName() {
		return m.Person
	}
	p := m.Person
	p.Name, p.Email, p.Firm = m.Membership.KnownAs, p.EmailKey, ""
	return p
}
