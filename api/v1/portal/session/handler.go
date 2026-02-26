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
// for by email, the session it or a password starts, and who it is.
package session

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the portal's sign-in.
type Handler struct {
	portal  *portal.Service
	cookies middlewares.Cookies
}

// NewHandler returns the handler.
func NewHandler(s *portal.Service, cookies middlewares.Cookies) *Handler {
	return &Handler{portal: s, cookies: cookies}
}

// linkRequest is the address a sign-in link is asked for.
type linkRequest struct {
	Email string `json:"email"`
}

// linkAskedResponse is the answer to a link asked for, which is the same
// whether one was sent or not: how long a link works, for the page to say.
type linkAskedResponse struct {
	Minutes int `json:"minutes"`
}

// signInRequest signs in with a link's token, from after the "#" in its
// address, or else with an email and password.
type signInRequest struct {
	Token    string `json:"token"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// PersonResponse is who is signed in: the customer's contact, until people
// of their own come with the People page. FirstName is what the portal calls
// them, worked out here by the one rule the emails follow, "" when no
// contact is named.
type PersonResponse struct {
	Name      string `json:"name"`
	FirstName string `json:"first_name"`
	Email     string `json:"email"`
}

// CustomerResponse is the customer they are signed in for, as the portal's
// shell shows it.
type CustomerResponse struct {
	Name string `json:"name"`
	// Since is the day the business started billing them, for "Account
	// since Apr 2023".
	Since    string `json:"since"`
	Currency string `json:"currency"`
	Language string `json:"language"`
}

type sessionResponse struct {
	Person   PersonResponse   `json:"person"`
	Customer CustomerResponse `json:"customer"`
}

// newSessionResponse maps a signed-in contact.
func newSessionResponse(p *portal.Principal) sessionResponse {
	c := p.Customer
	return sessionResponse{
		Person:   PersonResponse{Name: c.Contact, FirstName: utils.FirstName(c.Contact), Email: c.Email},
		Customer: CustomerResponse{Name: c.Name, Since: c.Since, Currency: c.Currency, Language: c.Language},
	}
}

// client is the browser asking, as the service records it.
func client(c *gin.Context) portal.Client {
	return portal.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}
