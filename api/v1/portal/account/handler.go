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

// Package account is a signed-in customer's company in the portal: its name,
// address, tax ID and phone as their invoices print them, the addresses their
// invoices go to, each with the person it belongs to, and the language and
// currency they are written to and billed in.
//
// Every change is the customer's contact's, recorded as theirs, which is how
// staff are told of it.
package account

import (
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
)

// Handler serves a customer's company.
type Handler struct {
	customers *customers.Service
}

// NewHandler returns the handler.
func NewHandler(s *customers.Service) *Handler {
	return &Handler{customers: s}
}

// companyRequest is the Company card as it is saved: every field, each time,
// and what it holds in the business's own fields the customer may change,
// by variable.
type companyRequest struct {
	Name         string               `json:"name"`
	AddressLine1 string               `json:"address_line1"`
	AddressLine2 string               `json:"address_line2"`
	City         string               `json:"city"`
	Region       string               `json:"region"`
	Postcode     string               `json:"postcode"`
	TaxID        string               `json:"tax_id"`
	Phone        string               `json:"phone"`
	Fields       customfields.Entered `json:"fields"`
}

func (r companyRequest) company() customers.Company {
	return customers.Company{
		Name: r.Name, TaxID: r.TaxID, Phone: r.Phone, Fields: r.Fields,
		Address: customers.Address{
			Line1: r.AddressLine1, Line2: r.AddressLine2, City: r.City, Region: r.Region, Postcode: r.Postcode,
		},
	}
}

// addressRequest is an address for the customer's invoices to go to.
type addressRequest struct {
	Email string `json:"email"`
}

// currencyRequest is the currency the customer chose.
type currencyRequest struct {
	Currency string `json:"currency"`
}

// languageRequest is the language the customer chose.
type languageRequest struct {
	Language string `json:"language"`
}

// accountResponse is the customer's company as the page shows it: the Company
// card, with the country staff set, which the card does not change; the
// contact, whom invoices name under the company; the addresses invoices go
// to; and the language and currency they are written to and billed in.
// Languages are those the business writes to customers in, and theirs, when
// it is no longer one of them.
// Currencies are those the page offers, the business's one or those offered
// when customers choose (Choose), and Billed whether they have been sent an
// invoice or have paid, after which their currency stays. Fields are the
// business's own fields on customers that the portal shows them. Whose are
// the people at the addresses invoices go to, whom the page names under
// each.
type accountResponse struct {
	Name         string          `json:"name"`
	AddressLine1 string          `json:"address_line1"`
	AddressLine2 string          `json:"address_line2"`
	City         string          `json:"city"`
	Region       string          `json:"region"`
	Postcode     string          `json:"postcode"`
	Country      string          `json:"country"`
	TaxID        string          `json:"tax_id"`
	Phone        string          `json:"phone"`
	Contact      string          `json:"contact"`
	Email        string          `json:"email"`
	SendTo       []string        `json:"send_to"`
	Language     string          `json:"language"`
	Languages    []string        `json:"languages"`
	Currency     string          `json:"currency"`
	Currencies   []string        `json:"currencies"`
	Choose       bool            `json:"choose"`
	Billed       bool            `json:"billed"`
	UpdatedAt    time.Time       `json:"updated_at"`
	Fields       []fieldResponse `json:"fields"`
	Whose        []whoseResponse `json:"whose"`
}

// whoseResponse is the person whose address is one of those invoices go
// to, by the address: their name, and their title at the customer, "" for
// none. An address that is nobody's, or the address of somebody with no
// name of their own, has none.
type whoseResponse struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	Title string `json:"title"`
}

// fieldResponse is one of the business's own fields on customers as Company
// details shows it: its variable, which its value travels by, its name, type
// and choices; what the customer holds in it, as text, or for several of a
// list the list of its choices ("" or [] for nothing); whether they may
// change it there (Edits); and whether they must hold something in it,
// always or while their yes-or-no field with the variable RequiredWhen is
// yes.
type fieldResponse struct {
	Var          string   `json:"var"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Choices      []string `json:"choices"`
	Value        any      `json:"value"`
	Edits        bool     `json:"edits"`
	Required     bool     `json:"required"`
	RequiredWhen string   `json:"required_when"`
}

// newFields are the fields the portal shows, fs, as the page is sent them.
func newFields(fs []customfields.PortalField) []fieldResponse {
	out := make([]fieldResponse, 0, len(fs))
	for _, f := range fs {
		var value any = f.Value
		if f.Kind == models.FieldSeveralOf {
			value = append([]string{}, models.FieldChoices(f.Kind, f.Value)...)
		}
		out = append(out, fieldResponse{
			Var: f.VarName, Name: f.Name, Kind: f.Kind, Choices: append([]string{}, f.Choices...), Value: value,
			Edits: f.CustomerEdits, Required: f.Required, RequiredWhen: f.RequiredWhen,
		})
	}
	return out
}

// answer is customer c's company, as every one of the account's endpoints
// answers.
func (h *Handler) answer(gc *gin.Context, c *models.Customer) {
	fixed, err := h.customers.Fixed(gc.Request.Context(), c.ID)
	if err != nil {
		response.Fail(gc, err)
		return
	}
	fields, err := h.customers.PortalFields(gc.Request.Context(), *c)
	if err != nil {
		response.Fail(gc, err)
		return
	}
	members, err := h.customers.Members(gc.Request.Context(), c.ID)
	if err != nil {
		response.Fail(gc, err)
		return
	}
	choices := h.customers.Choices()
	response.OK(gc, accountResponse{
		Name: c.Name, AddressLine1: c.AddressLine1, AddressLine2: c.AddressLine2, City: c.City, Region: c.Region,
		Postcode: c.Postcode, Country: c.Country, TaxID: c.TaxID, Phone: c.Phone, Contact: c.Contact, Email: c.Email,
		SendTo: append([]string{}, c.SendTo...), Language: c.Language, Languages: languages(choices.Languages, c.Language),
		Currency:   c.Currency,
		Currencies: choices.Currencies, Choose: choices.Choose, Billed: fixed != "", UpdatedAt: c.UpdatedAt,
		Fields: newFields(fields), Whose: whose(c.SendTo, members[c.ID]),
	})
}

// languages are offered, the languages the business writes to customers in,
// with own, the customer's, after them when it is no longer offered: the page
// names the one they have whatever was decided since.
func languages(offered []string, own string) []string {
	if slices.Contains(offered, own) {
		return offered
	}
	return append(slices.Clone(offered), own)
}

// whose names the person of all, a customer's people, at each of the
// addresses in to that is somebody's, in to's order, by what the portal's
// People calls them (models.Member.Known).
func whose(to []string, all []models.Member) []whoseResponse {
	out := []whoseResponse{}
	for _, a := range to {
		i := slices.IndexFunc(all, func(m models.Member) bool { return strings.EqualFold(m.Person.Email, a) })
		if i < 0 {
			continue
		}
		if who := all[i].Known(); who.Named() != "" {
			out = append(out, whoseResponse{Email: a, Name: who.Named(), Title: all[i].Membership.Title})
		}
	}
	return out
}
