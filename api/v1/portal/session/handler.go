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

// Package session is signing in to the portal and out of it: a link asked
// for by email, whom it is for, the session it or a password starts, and who
// it is.
package session

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the portal's sign-in, and the customers a person switches
// between with it.
type Handler struct {
	portal   *portal.Service
	invoices *invoices.Service
	cookies  middlewares.Cookies
	// admin is where admin's pages are: a path beside the portal, or the
	// address of admin's own.
	admin string
}

// NewHandler returns the handler. admin is where admin's pages are, for staff
// who stop viewing the portal to go back to.
func NewHandler(s *portal.Service, inv *invoices.Service, cookies middlewares.Cookies, admin string) *Handler {
	return &Handler{portal: s, invoices: inv, cookies: cookies, admin: admin}
}

// linkRequest is the address a sign-in link is asked for, and whether the
// person ticked "Keep me signed in on this device": the device that opens the
// link stays signed in as long as the settings keep one, rather than until
// the browser closes.
type linkRequest struct {
	Email    string `json:"email"`
	Remember bool   `json:"remember"`
}

// linkAskedResponse is the answer to a link asked for, which is the same
// whether one was sent or not: how long a link works, for the page to say.
type linkAskedResponse struct {
	Minutes int `json:"minutes"`
}

// linkCheckRequest is the token of a sign-in link, from after the "#" in its
// address, to be told whom it is for. It is in the body, and never in the
// address, which is written in logs on the way.
type linkCheckRequest struct {
	Token string `json:"token"`
}

// linkCheckResponse is whom a sign-in link is for: the person, by name, ""
// for one known only by their address; the address it was sent to; and the
// customer it opens, unless they are to choose one first, as
// signedInResponse says it. Asked is whether it was asked for on the sign-in
// page, rather than sent by staff or as an invitation, and SignedIn whether
// the browser asking is signed in as that person already. The page signs in
// by itself only with one of those, and says the rest and waits for a press
// without.
type linkCheckResponse struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Customer string `json:"customer"`
	Choose   bool   `json:"choose"`
	Asked    bool   `json:"asked"`
	SignedIn bool   `json:"signed_in"`
}

// signInRequest signs in with a link's token, from after the "#" in its
// address, or else with an email and password, and whether the person ticked
// "Keep me signed in on this device" as they typed it. A link carries its
// own tick, from when it was asked for.
type signInRequest struct {
	Token    string `json:"token"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

// viewRequest is the ticket of a view staff started in admin, from after the
// "#" in the address admin sent the browser to.
type viewRequest struct {
	Ticket string `json:"ticket"`
}

// PersonResponse is who is signed in: a person, by the name and address they
// sign in with, and the firm they work for, "" for none; or the person staff
// see the portal as. FirstName is what the portal calls them, worked out
// here by the one rule the emails follow; both names are "" for a person
// known only by their address.
type PersonResponse struct {
	Name      string `json:"name"`
	FirstName string `json:"first_name"`
	Email     string `json:"email"`
	Firm      string `json:"firm"`
}

// newPersonResponse maps a person.
func newPersonResponse(p models.Person) PersonResponse {
	name := p.Named()
	return PersonResponse{Name: name, FirstName: utils.FirstName(name), Email: p.Email, Firm: p.Firm}
}

// CustomerResponse is the customer they are signed in for, as the portal's
// shell shows it, by its address name too, which tells the frame that a
// switch opened another.
type CustomerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	// Since is the day the business started billing them, for "Account
	// since Apr 2023".
	Since    string `json:"since"`
	Currency string `json:"currency"`
	// Language is what the portal is in for them, as their documents and
	// emails are, and Country where they are, "" where nobody said: its
	// numbers and days are written as they are there.
	Language string `json:"language"`
	Country  string `json:"country"`
}

// viewingResponse is staff viewing the portal as one of the customer's
// people sees it, for the strip that says so: Back is the customer's page in
// admin, wherever admin is, where Stopping viewing goes, and EndsAt when the view ends by
// itself.
type viewingResponse struct {
	Back   string    `json:"back"`
	EndsAt time.Time `json:"ends_at"`
}

// sessionResponse is who is signed in, and for which customer. Role is what
// they are there, "owner", "pays" or "quotes", and Can what that lets them
// do (services/portal/roles.go), which the portal's menus and router
// follow. Accounts is how many customers they may sign in for, which the
// frame offers to switch between from two (GET /portal/accounts). Contact is
// the customer's contact, who decides what each person can do there, as No
// access names them, and null for a customer with none.
type sessionResponse struct {
	Person   PersonResponse      `json:"person"`
	Customer CustomerResponse    `json:"customer"`
	Role     string              `json:"role"`
	Can      []portal.Capability `json:"can"`
	Accounts int                 `json:"accounts"`
	Contact  *PersonResponse     `json:"contact"`
	// Viewing is set while staff view the portal as somebody sees it, and
	// null for a person signed in.
	Viewing *viewingResponse `json:"viewing"`
}

// signedInResponse is a session just started, as sessionResponse says it,
// with the page of the portal the link it was started with opens, as its
// path, or "" for the overview: the page goes there once it has signed in.
// Choose is whether the person is to choose which of their customers to
// open first (Choose an account), which they are only when signed in from
// the sign-in page.
type signedInResponse struct {
	sessionResponse
	Opens  string `json:"opens"`
	Choose bool   `json:"choose"`
}

// newSessionResponse maps a signed-in person, or staff viewing the portal
// as somebody, and what the frame says of them (portal.About).
func (h *Handler) newSessionResponse(p *portal.Principal, a *portal.About) sessionResponse {
	c := p.Customer
	out := sessionResponse{
		Person: newPersonResponse(p.Person),
		Customer: CustomerResponse{
			Slug: c.Slug, Name: c.Name, Since: c.Since, Currency: c.Currency, Language: c.Language, Country: c.Country,
		},
		Role: p.Member.Role, Can: p.Capabilities(), Accounts: a.Accounts,
	}
	if a.Contact != nil {
		contact := newPersonResponse(*a.Contact)
		out.Contact = &contact
	}
	if p.Viewing() {
		out.Viewing = &viewingResponse{Back: h.admin + "/customers/" + c.Slug, EndsAt: p.Session.ExpiresAt}
	}
	return out
}

// switchRequest is the customer to open, by its address name.
type switchRequest struct {
	Slug string `json:"slug"`
}

// owedResponse is what open invoices come to in one currency, in its minor
// units.
type owedResponse struct {
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
}

// accountResponse is a customer the person may sign in for, as Choose an
// account and the switcher list it: by its address name, which opens it;
// what the person is there; whether it is the one open; and where it
// stands, what is left to pay in each currency, its own first and none
// when nothing is owed, how many invoices are late, and whether a bank
// payment is clearing.
type accountResponse struct {
	Slug     string         `json:"slug"`
	Name     string         `json:"name"`
	Role     string         `json:"role"`
	Open     bool           `json:"open"`
	Owed     []owedResponse `json:"owed"`
	Overdue  int            `json:"overdue"`
	Clearing bool           `json:"clearing"`
}

// newAccountResponses maps the accounts of the person signed in as p, with
// where each stands.
func newAccountResponses(p *portal.Principal, all []portal.Account, st map[uint64]invoices.Standing) []accountResponse {
	out := make([]accountResponse, 0, len(all))
	for _, a := range all {
		s := st[a.Customer.ID]
		r := accountResponse{
			Slug: a.Customer.Slug, Name: a.Customer.Name, Role: a.Member.Role, Open: a.Customer.ID == p.Customer.ID,
			Owed: make([]owedResponse, 0, len(s.Owed)), Overdue: s.Overdue, Clearing: s.Clearing,
		}
		for _, o := range s.Owed {
			r.Owed = append(r.Owed, owedResponse{Currency: o.Currency, Total: o.Total})
		}
		out = append(out, r)
	}
	return out
}

// client is the browser asking, as the service records it.
func client(c *gin.Context) portal.Client {
	return portal.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}
