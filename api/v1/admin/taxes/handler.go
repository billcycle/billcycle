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

// Package taxes is admin's Settings › Taxes, past its settings: the places
// the business collects tax in, with their taxes, each at its rate over time,
// and their towns' rates, the named rates of the one-rate way, and what a
// place pays, for the customer form to say as an address is typed. Beside the
// rates and the exemptions it says what this year's tax came to, as Reports ›
// Tax collected adds it up.
//
// Every rate goes both ways as the percentage written out ("6.5"), never as
// a number with a fraction a float could get wrong.
package taxes

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/reports"
	taxsvc "github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the taxes.
type Handler struct {
	taxes   *taxsvc.Service
	reports *reports.Service
}

// NewHandler returns the handler, which reads this year's tax from the
// reports.
func NewHandler(s *taxsvc.Service, r *reports.Service) *Handler {
	return &Handler{taxes: s, reports: r}
}

// answer is the page as a change left it, which every change answers with,
// so that the counts beside each state are right without a second request.
func (h *Handler) answer(c *gin.Context, status int) {
	page, err := h.taxes.Page(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	year, err := h.reports.TaxYear(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	if status == http.StatusCreated {
		response.Created(c, newPageResponse(&page, &year))
		return
	}
	response.OK(c, newPageResponse(&page, &year))
}

// regionRequest is Add a state or region: the country by its code, its state
// or region by its code or name, empty for the whole country, the taxes
// charged there, and for a US state its towns' rates. The field names are
// those a refusal names in its details; a tax's are taxes.N.name, .rate and
// .registration, and a town's locals.N.town and .rate.
//
// ReverseCharge leaves the taxes of a place outside the United States to a
// customer there with a Tax ID.
type regionRequest struct {
	Country       string         `json:"country"`
	Region        string         `json:"region"`
	Taxes         []taxRequest   `json:"taxes"`
	Locals        []localRequest `json:"locals"`
	ReverseCharge bool           `json:"reverse_charge"`
}

// regionEditRequest is Edit of a listed place: its taxes and its towns'
// rates, all of them each time, a tax left out being taken off; and its
// reverse charge.
type regionEditRequest struct {
	Taxes         []taxRequest   `json:"taxes"`
	Locals        []localRequest `json:"locals"`
	ReverseCharge bool           `json:"reverse_charge"`
}

// taxRequest is a tax of a place: its name, which a US state's has none of;
// its rate from today, as a percentage written out; and its registration
// number. ID is a listed tax's own when Edit sends it, whose rate is not
// changed here, and 0 or left out for a new one.
type taxRequest struct {
	ID           uint64 `json:"id"`
	Name         string `json:"name"`
	Rate         string `json:"rate"`
	Registration string `json:"registration"`
}

func charged(in []taxRequest) []taxsvc.TaxInput {
	out := make([]taxsvc.TaxInput, 0, len(in))
	for _, x := range in {
		out = append(out, taxsvc.TaxInput{ID: x.ID, Name: x.Name, Rate: x.Rate, Registration: x.Registration})
	}
	return out
}

type localRequest struct {
	Town string `json:"town"`
	Rate string `json:"rate"`
}

func locals(in []localRequest) []taxsvc.LocalInput {
	out := make([]taxsvc.LocalInput, 0, len(in))
	for _, l := range in {
		out = append(out, taxsvc.LocalInput{Town: l.Town, Rate: l.Rate})
	}
	return out
}

// scheduleRequest changes a tax's rate from a day, as 2006-01-02, today or
// later.
type scheduleRequest struct {
	Rate string `json:"rate"`
	From string `json:"from"`
}

// rateRequest is a named rate of the one-rate way. Default makes it the one
// every customer's taxable lines take.
type rateRequest struct {
	Name    string `json:"name"`
	Rate    string `json:"rate"`
	Default bool   `json:"default"`
}

func (r rateRequest) input() taxsvc.RateInput {
	return taxsvc.RateInput{Name: r.Name, Rate: r.Rate, Default: r.Default}
}

// pageResponse is Settings › Taxes as it stands.
type pageResponse struct {
	// Today is the day where the business is, the earliest a rate can
	// change from, as 2006-01-02.
	Today string `json:"today"`
	// Countries are the codes of the countries a place can be listed in.
	Countries []string          `json:"countries"`
	Regions   []regionResponse  `json:"regions"`
	EU        euResponse        `json:"eu"`
	Elsewhere elsewhereResponse `json:"elsewhere"`
	Rates     []rateResponse    `json:"rates"`
	Exempt    []exemptResponse  `json:"exempt"`
	// Collected is the tax collected this year in each currency there is
	// anything to report in, the business's own first, and ExemptInvoices
	// how many invoices the exempt customers were sent this year, both as
	// Reports › Tax collected says them. Counts is when an invoice's tax
	// counted in them: paid or issued.
	Counts         string              `json:"counts"`
	Collected      []collectedResponse `json:"collected"`
	ExemptInvoices int                 `json:"exempt_invoices"`
}

// collectedResponse is the tax collected in one currency, in its minor
// units.
type collectedResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// regionResponse is a listed place: a US state, a region of another country,
// or a whole country (region ""), by the ID of the first of its taxes, by
// which it is edited and taken off; its taxes; a state's towns' rates; its
// reverse charge; how many customers pay the taxes, and how many of those are
// in the towns; and the open quotes they are on.
type regionResponse struct {
	ID            uint64              `json:"id"`
	Country       string              `json:"country"`
	Region        string              `json:"region"`
	Taxes         []regionTaxResponse `json:"taxes"`
	Locals        []localResponse     `json:"locals"`
	ReverseCharge bool                `json:"reverse_charge"`
	Customers     int                 `json:"customers"`
	InTowns       int                 `json:"in_towns"`
	Quotes        []quoteResponse     `json:"quotes"`
}

// regionTaxResponse is a tax of a place: its name, "" for a US state's sales
// tax; its registration number; its rate today; and the next change set for
// it, null for none.
type regionTaxResponse struct {
	ID           uint64          `json:"id"`
	Name         string          `json:"name"`
	Registration string          `json:"registration"`
	Rate         string          `json:"rate"`
	Next         *changeResponse `json:"next"`
}

// quoteResponse is an open quote a place's taxes are on: its number and the
// name of the customer it is to.
type quoteResponse struct {
	Number   string `json:"number"`
	Customer string `json:"customer"`
}

type changeResponse struct {
	Rate string `json:"rate"`
	From string `json:"from"`
}

// newChangeResponse is a change to come, or nil for none.
func newChangeResponse(c *taxsvc.Change) *changeResponse {
	if c == nil {
		return nil
	}
	return &changeResponse{Rate: taxsvc.FormatRate(c.Rate), From: c.From}
}

type localResponse struct {
	Town string `json:"town"`
	Rate string `json:"rate"`
}

func newRegionResponse(r *taxsvc.Region) regionResponse {
	out := regionResponse{
		ID: r.ID, Country: r.Country, Region: r.Region, Taxes: make([]regionTaxResponse, 0, len(r.Taxes)),
		Locals: make([]localResponse, 0, len(r.Locals)), ReverseCharge: r.ReverseCharge,
		Customers: r.Customers, InTowns: r.InTowns,
	}
	for _, x := range r.Taxes {
		out.Taxes = append(out.Taxes, regionTaxResponse{
			ID: x.ID, Name: x.Name, Registration: x.Registration, Rate: taxsvc.FormatRate(x.Rate),
			Next: newChangeResponse(x.Next),
		})
	}
	for _, l := range r.Locals {
		out.Locals = append(out.Locals, localResponse{Town: l.Town, Rate: taxsvc.FormatRate(l.Rate)})
	}
	out.Quotes = newQuoteResponses(r.Quotes)
	return out
}

func newQuoteResponses(in []taxsvc.OpenQuote) []quoteResponse {
	out := make([]quoteResponse, 0, len(in))
	for _, q := range in {
		out = append(out, quoteResponse{Number: q.Number, Customer: q.Customer})
	}
	return out
}

// euResponse is VAT in the European Union: how many customers are in it,
// whether they are charged or not (the taxes.tax_eu_vat setting), and its
// countries, by code.
type euResponse struct {
	Customers int                 `json:"customers"`
	Countries []euCountryResponse `json:"countries"`
}

// euCountryResponse is a country of the European Union: its rate of VAT today
// and the next change to it, null for none; its standard rate today; whether
// the rate, or the change, was set in place of that (own); how many customers
// are there; and the open quotes its VAT is on.
type euCountryResponse struct {
	Country   string          `json:"country"`
	Rate      string          `json:"rate"`
	Next      *changeResponse `json:"next"`
	Standard  string          `json:"standard"`
	Own       bool            `json:"own"`
	Customers int             `json:"customers"`
	Quotes    []quoteResponse `json:"quotes"`
}

func newEUResponse(eu *taxsvc.EU) euResponse {
	out := euResponse{Customers: eu.Customers, Countries: make([]euCountryResponse, 0, len(eu.Countries))}
	for i := range eu.Countries {
		c := &eu.Countries[i]
		out.Countries = append(out.Countries, euCountryResponse{
			Country: c.Country, Rate: taxsvc.FormatRate(c.Rate), Next: newChangeResponse(c.Next),
			Standard: taxsvc.FormatRate(c.Standard), Own: c.Own, Customers: c.Customers, Quotes: newQuoteResponses(c.Quotes),
		})
	}
	return out
}

// elsewhereResponse are the customers in no listed place: how many, the
// places they are in with how many are in each, the states first, and how
// many have an address that says neither a country nor, in the United
// States, a state.
type elsewhereResponse struct {
	Customers int             `json:"customers"`
	Places    []countResponse `json:"places"`
	NoPlace   int             `json:"no_place"`
}

// countResponse is how many customers are in a place: a US state or a
// Canadian province (its country, with its own code) or another country (its
// code, and region "").
type countResponse struct {
	Country   string `json:"country"`
	Region    string `json:"region"`
	Customers int    `json:"customers"`
}

// rateResponse is a named rate, with how many of the invoices paid this
// year were taxed at it, by its name.
type rateResponse struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	Rate     string `json:"rate"`
	Default  bool   `json:"default"`
	Invoices int    `json:"invoices"`
}

func newRateResponse(r *models.TaxRate, invoices int) rateResponse {
	return rateResponse{
		ID: r.ID, Name: r.Name, Rate: taxsvc.FormatRate(r.Rate), Default: r.IsDefault, Invoices: invoices,
	}
}

// exemptResponse is a customer marked exempt, with their certificate's
// number and the day it runs out, each empty when not given.
type exemptResponse struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Certificate string `json:"certificate"`
	Expires     string `json:"expires"`
}

func newPageResponse(p *taxsvc.Page, y *reports.Year) pageResponse {
	out := pageResponse{
		Today:     p.Today,
		Countries: utils.Countries(),
		Regions:   make([]regionResponse, 0, len(p.Regions)),
		EU:        newEUResponse(&p.EU),
		Elsewhere: elsewhereResponse{
			Customers: p.Elsewhere.Customers, Places: make([]countResponse, 0, len(p.Elsewhere.Places)),
			NoPlace: p.Elsewhere.NoPlace,
		},
		Rates:          make([]rateResponse, 0, len(p.Rates)),
		Exempt:         make([]exemptResponse, 0, len(p.Exempt)),
		Counts:         y.Counts,
		Collected:      make([]collectedResponse, 0, len(y.Collected)),
		ExemptInvoices: y.Exempt,
	}
	for i := range p.Regions {
		out.Regions = append(out.Regions, newRegionResponse(&p.Regions[i]))
	}
	for _, c := range p.Elsewhere.Places {
		out.Elsewhere.Places = append(out.Elsewhere.Places, countResponse{Country: c.Country, Region: c.Region, Customers: c.Customers})
	}
	for i := range p.Rates {
		out.Rates = append(out.Rates, newRateResponse(&p.Rates[i], y.Rates[p.Rates[i].Name]))
	}
	for _, c := range y.Collected {
		out.Collected = append(out.Collected, collectedResponse{Currency: c.Currency, Amount: c.Amount})
	}
	for _, e := range p.Exempt {
		out.Exempt = append(out.Exempt, exemptResponse{
			Slug: e.Slug, Name: e.Name, Certificate: e.ExemptionCertificate, Expires: e.ExemptionExpires,
		})
	}
	return out
}

// taxResponse is what a place pays today, for the customer form to say as
// the address is typed: how tax is charged (location or one_rate), the rates
// its taxable lines take, the state's before its town's, and when there are
// none, why (taxsvc's None words). bad_number is a customer in the European
// Union charged its VAT because their Tax ID is not one of their country's.
type taxResponse struct {
	By        string            `json:"by"`
	Rates     []appliedResponse `json:"rates"`
	None      string            `json:"none"`
	BadNumber bool              `json:"bad_number"`
}

// appliedResponse is one rate a place pays: a state's (kind state, with the
// state's code), a town's (kind local, with the town), a tax of any other
// country (kind place, with the place's code and the tax's name), the same
// left to a customer with a Tax ID (kind reverse, at 0), or the one-rate
// way's (kind rate, with its name).
type appliedResponse struct {
	Kind   string `json:"kind"`
	Region string `json:"region"`
	Town   string `json:"town"`
	Name   string `json:"name"`
	Rate   string `json:"rate"`
}

func newTaxResponse(r taxsvc.Result) taxResponse {
	out := taxResponse{By: r.By, Rates: make([]appliedResponse, 0, len(r.Rates)), None: r.None, BadNumber: r.BadNumber}
	for _, a := range r.Rates {
		out.Rates = append(out.Rates, appliedResponse{
			Kind: a.Kind, Region: a.Region, Town: a.Town, Name: a.Name, Rate: taxsvc.FormatRate(a.Rate),
		})
	}
	return out
}
