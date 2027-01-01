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

// Package audit records who did what, for admin's Activity page.
//
// An entry is written through the transaction that makes the change it
// describes, so the trail can neither claim something that was rolled back nor
// miss something that was not. Its details never hold a secret: a setting that
// is one is named as replaced, never shown.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// Actor is who did something.
type Actor struct {
	// Kind is one of the models.Actor constants.
	Kind string
	// ID is the staff member's or the customer's, and nil for the system.
	ID *uint64
	// Name is who they are, as the page shows them.
	Name string
}

// System is BillCycle itself: a worker, or a command run on the server.
var System = Actor{Kind: models.ActorSystem, Name: "BillCycle"}

// Staff is a member of staff signed in to admin.
func Staff(id uint64, name string) Actor { return Actor{Kind: models.ActorStaff, ID: &id, Name: name} }

// Contact is customer c's contact, signed in to the portal, named as the trail
// names them: by their name, or by their address when c names no contact.
func Contact(c models.Customer) Actor {
	id, name := c.ID, c.Contact
	if name == "" {
		name = c.Email
	}
	return Actor{Kind: models.ActorCustomer, ID: &id, Name: name}
}

// Person is a person signed in to the portal for the customer with
// customerID, named as the trail names them: by their name, which is their
// address when none was given. The entry is the customer's, as one by their
// contact is, so that what any of a customer's people do shows among that
// customer's activity, and a filter on the customer finds it.
func Person(p models.Person, customerID uint64) Actor {
	return Actor{Kind: models.ActorCustomer, ID: &customerID, Name: p.Name}
}

// Event is one thing that happened.
type Event struct {
	Actor  Actor
	Action string
	// Details are what the page says beyond the action, as a JSON object.
	Details map[string]any
	// About is what the event is about, for the page to lead to, and the
	// customer it concerns, for the customer's own page to list. Nothing in
	// particular when it is zero.
	About Subject
}

// Subject is what an activity entry is about: one of the models.Subject
// kinds and its ID, and the customer it concerns, which is the subject
// itself for a customer and the invoice's customer for an invoice.
type Subject struct {
	Kind       string
	ID         uint64
	CustomerID uint64
}

// Customer is a customer as the subject of an entry.
func Customer(id uint64) Subject {
	return Subject{Kind: models.SubjectCustomer, ID: id, CustomerID: id}
}

// Product is a product as the subject of an entry. It concerns no customer.
func Product(id uint64) Subject {
	return Subject{Kind: models.SubjectProduct, ID: id}
}

// Invoice is an invoice as the subject of an entry, which concerns the
// customer it is to.
func Invoice(id, customerID uint64) Subject {
	return Subject{Kind: models.SubjectInvoice, ID: id, CustomerID: customerID}
}

// Payment is a payment as the subject of an entry, which concerns the
// customer it came from.
func Payment(id, customerID uint64) Subject {
	return Subject{Kind: models.SubjectPayment, ID: id, CustomerID: customerID}
}

// Subscription is a subscription as the subject of an entry, which concerns
// the customer it bills.
func Subscription(id, customerID uint64) Subject {
	return Subject{Kind: models.SubjectSubscription, ID: id, CustomerID: customerID}
}

// CreditNote is a credit note as the subject of an entry, which concerns the
// customer it credits.
func CreditNote(id, customerID uint64) Subject {
	return Subject{Kind: models.SubjectCreditNote, ID: id, CustomerID: customerID}
}

// Quote is a quote as the subject of an entry, which concerns the customer
// it is for.
func Quote(id, customerID uint64) Subject {
	return Subject{Kind: models.SubjectQuote, ID: id, CustomerID: customerID}
}

// Project is a project as the subject of an entry, which concerns the
// customer it is for, and no customer when it is the business's own.
func Project(id uint64, customerID *uint64) Subject {
	s := Subject{Kind: models.SubjectProject, ID: id}
	if customerID != nil {
		s.CustomerID = *customerID
	}
	return s
}

type requestKey struct{}

// request is where a request came from, as the entries recorded during it are
// stamped.
type request struct {
	id, ip string
}

// WithRequest returns ctx carrying the request's ID and the address it came
// from, which every entry recorded under it is stamped with: the ID meets the
// entry with the log, and the address is the page's "From".
func WithRequest(ctx context.Context, id, ip string) context.Context {
	return context.WithValue(ctx, requestKey{}, request{id: id, ip: ip})
}

type sessionKey struct{}

// session is how the member of staff making a request signed in.
type session struct {
	staffID uint64
	via     string
}

// WithSession returns ctx carrying how the member of staff with staffID
// opened the session the request came with: models.SourceLocal or
// models.SourceDirectory. Every entry they record under it, whichever
// service records it, says in its details' "via" that they signed in with
// the directory, which the page's "From" reads out; a BillCycle password
// is the usual way, and goes unsaid.
func WithSession(ctx context.Context, staffID uint64, via string) context.Context {
	return context.WithValue(ctx, sessionKey{}, session{staffID: staffID, via: via})
}

// how is e's details with how its actor signed in added, when ctx says they
// did so with the directory. Details that already say how something was
// done keep what they say, and so does an entry by anybody else made during
// the request.
func how(ctx context.Context, e Event) map[string]any {
	s, ok := ctx.Value(sessionKey{}).(session)
	if !ok || s.via != models.SourceDirectory || e.Actor.Kind != models.ActorStaff ||
		e.Actor.ID == nil || *e.Actor.ID != s.staffID {
		return e.Details
	}
	if _, said := e.Details["via"]; said {
		return e.Details
	}
	// A copy, since the caller's map may be recorded again, or read.
	details := make(map[string]any, len(e.Details)+1)
	maps.Copy(details, e.Details)
	details["via"] = s.via
	return details
}

// Record writes e through tx, which is the transaction making the change.
func Record(ctx context.Context, tx *gorm.DB, now time.Time, e Event) error {
	details := "{}"
	if said := how(ctx, e); len(said) > 0 {
		// Written as typed, "Harbor & Pine" and not "Harbor \u0026 Pine":
		// the details are read as JSON, never put in a page as they are,
		// and someone reading the table should see what was said.
		var b strings.Builder
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(said); err != nil {
			return fmt.Errorf("encode the details of %s: %w", e.Action, err)
		}
		details = strings.TrimSuffix(b.String(), "\n")
	}
	from, _ := ctx.Value(requestKey{}).(request)
	row := models.Activity{
		OccurredAt: now.UTC(),
		ActorKind:  e.Actor.Kind,
		ActorID:    e.Actor.ID,
		ActorName:  utils.Truncate(e.Actor.Name, 255),
		Action:     e.Action,
		Details:    details,
		IPAddress:  utils.Truncate(from.ip, 45),
		RequestID:  utils.Truncate(from.id, 64),
	}
	if e.About.Kind != "" {
		row.SubjectKind, row.SubjectID = e.About.Kind, &e.About.ID
	}
	if e.About.CustomerID != 0 {
		row.CustomerID = &e.About.CustomerID
	}
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("record %s: %w", e.Action, err)
	}
	return nil
}
