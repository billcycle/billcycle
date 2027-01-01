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

package portal

import (
	"slices"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// Capability is one thing a person signed in to the portal may do for the
// customer whose portal is open, one row of the table of what each role
// allows (abilities). Each of the portal's route groups needs one
// (api/v1/routes.go), and the session answer lists a person's
// (Principal.Capabilities), which the portal's menus and router follow, so
// that the server and the pages are one table. The names are API contract:
// add freely, never repurpose.
type Capability string

// The capabilities, in the order of the table: what each role may see, and
// then what it may do.
const (
	// SeeInvoices is the overview, the invoices, the statement and the
	// credit notes: what every role that signs in is there for.
	SeeInvoices Capability = "invoices"
	// Pay is paying invoices online, once with a card, a bank account or a
	// PayPal account, or from account credit.
	Pay Capability = "pay"
	// PaySaved is paying with one of the customer's saved cards, bank
	// accounts or PayPal accounts, which their people chose to save.
	PaySaved Capability = "pay_saved"
	// SeePayments is the payments, and each one's receipt.
	SeePayments Capability = "payments"
	// SeeSubscriptions is the subscriptions, and what autopay pays of them,
	// read and nothing changed.
	SeeSubscriptions Capability = "subscriptions"
	// AnswerQuotes is the quotes: seeing them, and approving or declining
	// them.
	AnswerQuotes Capability = "quotes"
	// ManageMethods is the saved payment methods and autopay: saving one,
	// removing one, and turning autopay on and off.
	ManageMethods Capability = "methods"
	// ManageAccount is the company's details, its people, and changing or
	// cancelling a subscription: what the customer is, and what it has
	// agreed to.
	ManageAccount Capability = "account"
	// OwnSignIn is the person's own: how they sign in, and the emails they
	// get.
	OwnSignIn Capability = "own"
)

// capabilities are every capability, in the table's order.
var capabilities = []Capability{
	SeeInvoices, Pay, PaySaved, SeePayments, SeeSubscriptions, AnswerQuotes, ManageMethods, ManageAccount, OwnSignIn,
}

// abilities is what each role allows: the one table the routes, the session
// answer, the menus and the router read. An account owner has everything.
// Pays invoices sees and pays invoices, and sees payments and receipts, and
// the subscriptions those come from, with what autopay pays of them, though
// changing autopay or a subscription stays with the owners: a bookkeeper
// keeps the books, and the customer decides what it agrees to. Approves
// quotes sees the invoices and the quotes, and answers the quotes. Email only
// gets copies by email, and cannot sign in at all.
//
// Pays invoices pays with the customer's saved methods: a bookkeeper paying
// the bills pays them as the customer would, with the card or the account
// the customer saved for it. That is this one cell, PaySaved: taken out of
// the row, the Pay page offers them only a card or an account of their own
// that is not saved, and a payment with a saved method is refused.
var abilities = map[string][]Capability{
	models.MemberOwner:  capabilities,
	models.MemberPays:   {SeeInvoices, Pay, PaySaved, SeePayments, SeeSubscriptions, OwnSignIn},
	models.MemberQuotes: {SeeInvoices, AnswerQuotes, OwnSignIn},
	models.MemberEmail:  nil,
}

// IsRole reports whether role is one of the roles a person can have at a
// customer (the models.Member constants).
func IsRole(role string) bool {
	_, ok := abilities[role]
	return ok
}

// CanSignIn reports whether a person with role may sign in to the portal
// at all: every role but Email only.
func CanSignIn(role string) bool { return len(abilities[role]) > 0 }

// Allows reports whether role allows c.
func Allows(role string, c Capability) bool { return slices.Contains(abilities[role], c) }

// Raises reports whether the role to allows anything that the role from does
// not, from Email only up: an account owner made somebody who pays invoices
// is given nothing new, and somebody who pays made one who approves quotes
// is given the quotes.
func Raises(from, to string) bool {
	return slices.ContainsFunc(abilities[to], func(c Capability) bool { return !Allows(from, c) })
}

// Capabilities are what role allows, in the table's order.
func Capabilities(role string) []Capability { return slices.Clone(abilities[role]) }

// Can reports whether the person signed in may do what c allows, by their
// role at the customer whose portal is open. Staff viewing the portal as
// somebody see what that person sees, so it is that person's role: the
// routes that change something refuse staff on their own (Viewing).
func (p *Principal) Can(c Capability) bool { return Allows(p.Member.Role, c) }

// Capabilities are what the person signed in may do at the customer whose
// portal is open, in the table's order.
func (p *Principal) Capabilities() []Capability { return Capabilities(p.Member.Role) }

// Refusal is nil when the person signed in may do what c allows, and their
// role's refusal of it otherwise (Refused), for a check made beyond the
// route's own: paying with a saved method is one, as the route pays either
// way.
func (p *Principal) Refusal(c Capability) error {
	if p.Can(c) {
		return nil
	}
	return Refused(p.Member.Role, c)
}

// roleAllows are the words for what each role that signs in lets a person
// do, as a refusal and the portal's No access page put it: "Your sign-in
// lets you see and pay invoices, but not change payment methods." An account
// owner is refused nothing by their role.
var roleAllows = map[string]apierr.Phrase{
	models.MemberOwner:  "do everything here",
	models.MemberPays:   "see and pay invoices",
	models.MemberQuotes: "see invoices and quotes, and approve or decline quotes",
}

// refusedWords are the words for what a capability does, after "but not".
var refusedWords = map[Capability]apierr.Phrase{
	SeeInvoices:      "see invoices",
	Pay:              "pay invoices",
	PaySaved:         "pay with a saved payment method",
	SeePayments:      "see payments and receipts",
	SeeSubscriptions: "see subscriptions",
	AnswerQuotes:     "see or answer quotes",
	ManageMethods:    "change payment methods",
	ManageAccount:    "change the company's details, its people or its subscriptions",
	OwnSignIn:        "change how you sign in",
}

// Refused is the answer to a person whose role does not allow c: what their
// sign-in lets them do, and what it does not, with both by name for the page
// to word in its own language. Who decides what each person can do is the
// page's to say, from the session.
func Refused(role string, c Capability) error {
	return apierr.Forbidden("Your sign-in lets you %s, but not %s.", roleAllows[role], refusedWords[c]).
		WithDetails(map[string]any{"role": role, "can": string(c)})
}
