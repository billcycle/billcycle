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

// Package people is a signed-in customer's People page in the portal: who
// signs in for their company, what each can do, and what each gets by email,
// which its account owners change, as staff do on the customer's People
// tab.
//
// Each change is the owner's, recorded as theirs on the customer's
// Activity, which is how the business is told of it. The owner signed in
// has no Edit of their own, nor of the contact; and the page says nothing of
// the other customers a person signs in for but that there are some, as a
// customer learns nothing of the business's other customers. Of somebody an
// owner added, who has not come to the portal for this customer yet, it says
// only what the owner typed (customers.OwnPeople).
package people

import (
	"time"

	"github.com/billcycle/billcycle/models"
	custsvc "github.com/billcycle/billcycle/services/customers"
	portalsvc "github.com/billcycle/billcycle/services/portal"
)

// Handler serves the People page.
type Handler struct {
	customers *custsvc.Service
}

// NewHandler returns the handler.
func NewHandler(c *custsvc.Service) *Handler {
	return &Handler{customers: c}
}

// personRequest is a person as Add someone and Edit send them: their name
// and address, of which Edit's address is not read, as it is who they are;
// what they can do (one of the models.Member constants); and what they get
// by email: whether the invoices go to their address, and their own
// switches.
type personRequest struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	Invoices  bool   `json:"invoices"`
	Receipts  bool   `json:"receipts"`
	Quotes    bool   `json:"quotes"`
	Reminders bool   `json:"reminders"`
}

func (r personRequest) input() custsvc.PersonInput {
	return custsvc.PersonInput{
		Name: r.Name, Email: r.Email, Role: r.Role,
		Invoices: r.Invoices, Receipts: r.Receipts, Quotes: r.Quotes, Reminders: r.Reminders,
	}
}

// The other customers a person signs in for, as the page says them: none,
// some, at each of which they pay, as a bookkeeper does, or some at which
// they do anything else.
const (
	elsewhereNone    = ""
	elsewherePays    = "pays"
	elsewhereSignsIn = "signs_in"
)

// personResponse is one of the customer's people as the page lists them, by
// the ID of the person, which Edit names: their name, empty for one known
// only by their address; their address and firm; what they can do there,
// whether they are the contact and whether they are the person signed in
// (you), who have no Edit; whether they can sign in at all; what they get
// by email; and when they last came to the portal for this customer, null
// for never.
//
// Elsewhere is whether they sign in for other customers of the business
// with the same sign-in, without naming them: elsewherePays when they pay
// at each, elsewhereSignsIn when they do anything else at one, and
// elsewhereNone when they sign in here alone. NameFixed is a name that is
// not this customer's to change: the contact's, which the customer's form
// keeps, or that of somebody who belongs to another customer too. Neither
// is said of somebody the owner added until they come, whose name is what
// the owner typed.
type personResponse struct {
	ID        uint64     `json:"id"`
	Name      string     `json:"name"`
	Email     string     `json:"email"`
	Firm      string     `json:"firm"`
	Role      string     `json:"role"`
	Contact   bool       `json:"contact"`
	You       bool       `json:"you"`
	SignsIn   bool       `json:"signs_in"`
	Invoices  bool       `json:"invoices"`
	Receipts  bool       `json:"receipts"`
	Quotes    bool       `json:"quotes"`
	Reminders bool       `json:"reminders"`
	VisitedAt *time.Time `json:"visited_at"`
	Elsewhere string     `json:"elsewhere"`
	NameFixed bool       `json:"name_fixed"`
}

// newPersonResponse is p as the page lists them to the person with self.
func newPersonResponse(p custsvc.Person, self uint64) personResponse {
	m := p.Membership
	return personResponse{
		ID: p.Person.ID, Name: p.Person.Named(), Email: p.Person.Email, Firm: p.Person.Firm, Role: m.Role,
		Contact: m.Contact, You: p.Person.ID == self, SignsIn: portalsvc.CanSignIn(m.Role), Invoices: p.Invoices,
		Receipts: !m.ReceiptsOff, Quotes: !m.QuotesOff, Reminders: !m.RemindersOff, VisitedAt: m.VisitedAt,
		Elsewhere: elsewhere(p), NameFixed: m.Contact || p.Shared,
	}
}

// elsewhere is what the page says of the other customers p signs in for.
func elsewhere(p custsvc.Person) string {
	if len(p.Also) == 0 {
		return elsewhereNone
	}
	for _, a := range p.Also {
		if a.Membership.Role != models.MemberOwner && a.Membership.Role != models.MemberPays {
			return elsewhereSignsIn
		}
	}
	return elsewherePays
}
