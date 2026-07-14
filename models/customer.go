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
	"slices"
	"strings"
	"time"
)

// MaxSendTo is the most addresses a customer's invoices, or one invoice, go
// to: plenty for a customer's billing contacts, and few enough that an
// invoice is not a mailing list. So it is also the most emails one sending
// of an invoice or a reminder is.
const MaxSendTo = 20

// Customer is somebody the business bills: a company, or a person.
//
// Its name, and its contact's email, are each one customer's. The form finds
// a second customer with either before one is made, and a unique index has
// the last word. Each is kept a second time folded (NameKey, EmailKey), so
// that "Harbor & Pine" and "harbor & pine" are one name on every engine,
// whatever each engine's own comparison does with case.
//
// A customer is archived, never deleted: its invoices and payments go on
// naming it, and it can be brought back.
type Customer struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Slug names the customer in admin's addresses
	// (/admin/customers/harbor-pine-dental). It is made from the name when
	// the customer is added and kept when the name changes, so that an
	// address already copied goes on working.
	Slug    string `gorm:"column:slug;size:96;not null;uniqueIndex:idx_customers_slug"`
	Name    string `gorm:"column:name;size:255;not null"`
	NameKey string `gorm:"column:name_key;size:255;not null;uniqueIndex:idx_customers_name_key"`
	// Contact is who staff deal with there, and Email is the contact's: where
	// sign-in links and notices go.
	Contact  string `gorm:"column:contact;size:255;not null"`
	Email    string `gorm:"column:email;size:254;not null"`
	EmailKey string `gorm:"column:email_key;size:254;not null;uniqueIndex:idx_customers_email_key"`
	// SendTo is every address the customer's invoices and reminders go to,
	// kept as a JSON list. It starts as the contact's email.
	SendTo []string `gorm:"column:send_to;type:text;not null;serializer:json"`
	Phone  string   `gorm:"column:phone;size:64;not null"`
	// TaxID is printed on the customer's invoices when it is given.
	TaxID string `gorm:"column:tax_id;size:64;not null"`

	// The billing address, as invoices print it. Region is the state or
	// province, by its postal code where it has one (VT), and Country the
	// two-letter code (US): sales tax is worked out from the region and the
	// city.
	AddressLine1 string `gorm:"column:address_line1;size:255;not null"`
	AddressLine2 string `gorm:"column:address_line2;size:255;not null"`
	City         string `gorm:"column:city;size:128;not null"`
	Region       string `gorm:"column:region;size:64;not null"`
	Postcode     string `gorm:"column:postcode;size:32;not null"`
	Country      string `gorm:"column:country;size:2;not null"`

	// TermsDays is how long the customer has to pay: an invoice falls due
	// this many days after it is issued, and 0 is on receipt.
	TermsDays int `gorm:"column:terms_days;not null"`
	// Currency is what the customer is billed in and pays in, by its ISO
	// code. It can change until their first invoice, and stays from then on:
	// nothing is ever converted.
	Currency string `gorm:"column:currency;size:3;not null"`
	// Language is what their documents, emails and portal are written in,
	// by its code (en).
	Language string `gorm:"column:language;size:16;not null"`
	// Since is the day they became a customer, as 2006-01-02: the day they
	// were added, unless an import brings an earlier one.
	Since string `gorm:"column:since;size:10;not null"`
	// AddedBy is who added the customer, as they were named then: a second
	// customer with the same name or email is told who added the first.
	AddedBy string `gorm:"column:added_by;size:255;not null"`

	// ArchivedAt is when the customer was archived, and nil while they are
	// on the lists.
	ArchivedAt *time.Time `gorm:"column:archived_at"`
	CreatedAt  time.Time  `gorm:"column:created_at;not null"`
	// UpdatedAt is when somebody last changed the customer, by the service's
	// clock rather than GORM's.
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`

	// TaxExempt is a customer who pays no tax on any line, wherever they are:
	// a school, a charity, a reseller. ExemptionCertificate is the number of
	// the certificate that says so, as the state issued it, and
	// ExemptionExpires the last day it holds, as 2006-01-02, or empty when it
	// does not run out. Settings › Taxes decides whether the number is asked
	// for. A customer who is not exempt has neither.
	TaxExempt            bool   `gorm:"column:tax_exempt;not null;default:false"`
	ExemptionCertificate string `gorm:"column:exemption_certificate;size:64;not null;default:''"`
	ExemptionExpires     string `gorm:"column:exemption_expires;size:10;not null;default:''"`
	// RemindersOff leaves the customer out of reminders: none of their
	// invoices is reminded of, whatever Settings › Late fees says. The column
	// says what is turned off, so that every customer from before it, and
	// one added with nothing said about it, is reminded; a column defaulting
	// to true would be turned on again by GORM, which leaves a false with a
	// default out of an insert.
	RemindersOff bool `gorm:"column:reminders_off;not null;default:false"`
	// LateFeesOff leaves the customer out of late fees: no invoice sent to
	// them while it is on is sent under the rule, and none of theirs takes a
	// fee while it is, whatever Settings › Late fees says. Unlike reminders,
	// it is staff's alone to turn off.
	LateFeesOff bool `gorm:"column:late_fees_off;not null;default:false"`

	// The contact's way into the portal. PortalPasswordHash is the password
	// they chose for it, hashed (services/password), or "" while they sign
	// in with emailed links alone, which always work; PortalPasswordAt is
	// when they chose it.
	PortalPasswordHash string     `gorm:"column:portal_password_hash;size:255;not null;default:''"`
	PortalPasswordAt   *time.Time `gorm:"column:portal_password_at"`
	// The lock wrong passwords put on it (password.Lockout), on the row as
	// staff's is: wrong passwords in a row, when the last was typed, and
	// when a lock they caused ends.
	PortalFailedSignIns int        `gorm:"column:portal_failed_sign_ins;not null;default:0"`
	PortalFailedAt      *time.Time `gorm:"column:portal_failed_at"`
	PortalLockedUntil   *time.Time `gorm:"column:portal_locked_until"`
	// PortalVisitedAt is when the contact last used the portal: signed in,
	// or came back to a session they had.
	PortalVisitedAt *time.Time `gorm:"column:portal_visited_at"`
	// PortalInvitedAt is when staff last sent the contact a way in: the
	// invitation when the customer was added, or a sign-in link from the
	// customer's form. Until they visit, the customer is invited, not yet
	// signed in.
	PortalInvitedAt *time.Time `gorm:"column:portal_invited_at"`

	// PaymentProvider and ProviderCustomer are the customer as a payment
	// provider keeps them, by the provider's name and its ID for them
	// (Stripe's cus_…): made the first time they save a card or a bank
	// account, which the provider keeps with them, and both "" until then.
	// One from another provider, or one the provider no longer knows, is
	// made again.
	PaymentProvider  string `gorm:"column:payment_provider;size:16;not null;default:''"`
	ProviderCustomer string `gorm:"column:provider_customer;size:255;not null;default:''"`

	// Autopay is whether the customer's saved card or bank account pays their
	// subscriptions' invoices by itself, one of the Autopay states below. It
	// is the customer's, not a subscription's: one method, one charge day and
	// one agreement at a time, which every subscription of theirs is paid
	// under. The column says off by default, so that a customer from before
	// it, or one added with nothing said, is not charged.
	Autopay string `gorm:"column:autopay;size:8;not null;default:'off'"`
	// AutopayMethodID is the saved method autopay charges, and nil while it
	// is off, or paused by that method's removal.
	AutopayMethodID *uint64 `gorm:"column:autopay_method_id"`
	// AutopayChargeOn is the day the customer chose for it to charge each
	// invoice, one of the ChargeOn days below. It is kept while an Admin fixes
	// one day for everyone in Settings › Autopay, and is theirs again when
	// the fix is undone.
	AutopayChargeOn string `gorm:"column:autopay_charge_on;size:8;not null;default:'issued'"`
	// QuotesOff leaves the contact's own address out of where a new quote
	// goes, as they chose on the portal's Emails: its Quotes switch, which is
	// theirs, as Invoices is, and says what is turned off for the reason
	// RemindersOff does. The addresses their invoices go to are not theirs
	// alone, so the switch leaves those as they are (QuotesTo).
	QuotesOff bool `gorm:"column:quotes_off;not null;default:false"`
	// ReceiptsOff leaves the contact's own address out of where a receipt
	// goes, as they chose on the portal's Emails: its Receipts switch, which
	// is theirs as Quotes is, and leaves the addresses their invoices go to
	// as they are (ReceiptsTo).
	ReceiptsOff bool `gorm:"column:receipts_off;not null;default:false"`
	// FeesOff waives the processing fees for the customer: no payment of
	// theirs by card or from a PayPal account costs them more, whatever
	// Settings › Payments sets, and nothing they are shown or sent speaks of
	// a fee. A bank payment never has one either way. It is staff's alone to
	// turn off, as LateFeesOff is, and says what is turned off for the
	// reason RemindersOff does.
	FeesOff bool `gorm:"column:fees_off;not null;default:false"`
	// ExemptionCopyID is the file kept as a copy of an exempt customer's
	// certificate (models.StoredFile, for FileTaxCertificate), as staff
	// attached it on their form; nil for none, and for a customer who is not
	// exempt.
	ExemptionCopyID *uint64 `gorm:"column:exemption_copy_id"`
}

// The states a customer's autopay is in (Customer.Autopay). Paused is on, but
// waiting for another method: the last try of a charge was declined, or the
// method it charged was removed at the payment provider. It goes on again
// when the customer chooses a method for it.
const (
	AutopayOff    = "off"
	AutopayOn     = "on"
	AutopayPaused = "paused"
)

// The days autopay may charge an invoice on: the day it is issued, or its due
// date.
const (
	ChargeOnIssued = "issued"
	ChargeOnDue    = "due"
)

// TableName is the customers table.
func (Customer) TableName() string { return "customers" }

// AutopayCharges reports whether the customer's autopay may charge their
// subscriptions' invoices: it is on, or paused waiting for another method,
// which charges again once they choose one. Only then may a subscription of
// theirs charge itself (Subscription.ChargeItself).
func (c *Customer) AutopayCharges() bool { return c.Autopay == AutopayOn || c.Autopay == AutopayPaused }

// AutopayDay is the day autopay charges the customer's invoices, one of the
// ChargeOn days, given fixed, the day Settings › Autopay fixes for everyone,
// or "" (or anything else) while each customer chooses; and whether the day
// is Settings' rather than the customer's own choice, which is kept while an
// Admin fixes one, to be theirs again when the fix is undone.
func (c *Customer) AutopayDay(fixed string) (string, bool) {
	switch fixed {
	case ChargeOnIssued, ChargeOnDue:
		return fixed, true
	}
	if c.AutopayChargeOn == ChargeOnDue {
		return ChargeOnDue, false
	}
	return ChargeOnIssued, false
}

// Archived reports whether the customer is off the lists.
func (c *Customer) Archived() bool { return c.ArchivedAt != nil }

// How far a customer's people have come into the portal (PortalStanding), as
// admin's lists filter customers.
const (
	// PortalVisited is a customer one of whose people has used the portal.
	PortalVisited = "visited"
	// PortalInvited is a customer whose people staff sent a way in, none of
	// whom has used it.
	PortalInvited = "invited"
	// PortalNever is a customer none of whose people was ever sent one, nor
	// signed in.
	PortalNever = "never"
)

// PortalStanding is how far a customer's people, members, have come into the
// portal, and since when: visited, at the latest visit of any of them;
// invited, at the latest way in staff sent any of them; or never, with no
// time. A visit outweighs an invitation, which matters only until somebody
// signs in.
func PortalStanding(members []Member) (string, *time.Time) {
	var visited, invited *time.Time
	for _, m := range members {
		visited = latest(visited, m.Membership.VisitedAt)
		invited = latest(invited, m.Membership.InvitedAt)
	}
	switch {
	case visited != nil:
		return PortalVisited, visited
	case invited != nil:
		return PortalInvited, invited
	}
	return PortalNever, nil
}

// latest is the later of two times either of which may be unknown.
func latest(a, b *time.Time) *time.Time {
	if b != nil && (a == nil || b.After(*a)) {
		return b
	}
	return a
}

// Place is where the customer is, in a few words, as a list of customers
// shows it under the contact: "Portland, ME", or as much of it as is known.
func (c *Customer) Place() string {
	var parts []string
	for _, p := range []string{c.City, c.Region} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}

// Sent is the customer as a document to them prints them, today: what an
// invoice keeps of them when it is sent (SentAs), and what a statement or a
// receipt, drawn from the customer as they are, prints.
func (c *Customer) Sent() SentCustomer {
	return SentCustomer{
		Name: c.Name, Contact: c.Contact, Email: c.Email, TaxID: c.TaxID,
		AddressLine1: c.AddressLine1, AddressLine2: c.AddressLine2, City: c.City, Region: c.Region,
		Postcode: c.Postcode, Country: c.Country,
	}
}

// NameAt is who an email to address reaches at the customer, by name: the
// contact at the customer's own address, as its form names them; any other
// of its people, members, at theirs (Person.Named); and nobody named at an
// address no person has, where who reads it is not known.
func (c *Customer) NameAt(address string, members []Member) string {
	if strings.EqualFold(address, c.Email) {
		return c.Contact
	}
	for _, m := range members {
		if strings.EqualFold(address, m.Person.Email) {
			return m.Person.Named()
		}
	}
	return ""
}

// QuotesTo is where a new quote to the customer goes, to start with: where
// their invoices go, with the address of each of its people, members, among
// them while their Quotes switch is on, and left out while it is off,
// wherever their invoices go (Membership.QuotesOff).
func (c *Customer) QuotesTo(members []Member) []string {
	return c.withOwn(members, func(m Membership) bool { return m.QuotesOff })
}

// ReceiptsTo is where a receipt for the customer's payment goes: where their
// invoices go, with the address of each of its people, members, among them
// while their Receipts switch is on, and left out while it is off, wherever
// their invoices go (Membership.ReceiptsOff).
func (c *Customer) ReceiptsTo(members []Member) []string {
	return c.withOwn(members, func(m Membership) bool { return m.ReceiptsOff })
}

// withOwn is where the customer's invoices go, with the address of each of
// its people, members, whose switch is on put first, in the order they
// come, when the invoices do not go to it, and the address of each whose
// switch off says is off left out wherever it is: what a switch of theirs on
// the portal's Emails sends to. An address none of them has is kept, as its
// emails are the business's to send.
func (c *Customer) withOwn(members []Member, off func(Membership) bool) []string {
	out := make([]string, 0, len(members)+len(c.SendTo))
	for _, m := range members {
		mine := func(a string) bool { return strings.EqualFold(a, m.Person.Email) }
		if !off(m.Membership) && m.Person.Email != "" && !slices.ContainsFunc(c.SendTo, mine) {
			out = append(out, m.Person.Email)
		}
	}
	for _, a := range c.SendTo {
		i := slices.IndexFunc(members, func(m Member) bool { return strings.EqualFold(a, m.Person.Email) })
		if i >= 0 && off(members[i].Membership) {
			continue
		}
		out = append(out, a)
	}
	return out
}

// CustomerNote is something one member of staff wrote down about a
// customer, for the others. Customers never see notes.
//
// A note is never changed after it is written, only pinned to the top or
// unpinned, so that what was said stays as it was said.
type CustomerNote struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_customer_notes_customer_id"`
	// AuthorID is the member of staff who wrote it, and AuthorName who they
	// were named then, so that the note still reads right once they are
	// renamed or gone.
	AuthorID   uint64    `gorm:"column:author_id;not null"`
	AuthorName string    `gorm:"column:author_name;size:255;not null"`
	Body       string    `gorm:"column:body;type:text;not null"`
	Pinned     bool      `gorm:"column:pinned;not null;default:false"`
	CreatedAt  time.Time `gorm:"column:created_at;not null"`
}

// TableName is the customer_notes table.
func (CustomerNote) TableName() string { return "customer_notes" }
