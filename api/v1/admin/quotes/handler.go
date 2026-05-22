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

// Package quotes is admin's Quotes: the list, with its figures and the count
// the rail says; New quote, which works a quote out as it is typed and saves
// it as a draft, numbered as it is first saved; and a draft, which is changed
// or thrown away, and drawn as its PDF.
//
// A quote is addressed by its number (/admin/quotes/QUO-2026-0093), which it
// takes at its first save and never changes.
package quotes

import (
	"time"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	invsvc "github.com/billcycle/billcycle/services/invoices"
	qsvc "github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/taxes"
)

// Handler serves the quotes.
type Handler struct {
	quotes *qsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *qsvc.Service) *Handler {
	return &Handler{quotes: s}
}

// quoteRequest is the editor, every field each time it is saved: the
// customer's slug, "" for none yet; the addresses it goes to; what it is
// for; the day it is dated and the last day it can be approved, as
// 2026-12-31; the note printed under its lines; the ID of the member of
// staff who prepared it, 0 to keep who did, and for a new quote whoever
// saves it; and its lines. A refusal names the field to fix in its details
// by these names.
type quoteRequest struct {
	Customer   string        `json:"customer"`
	SendTo     []string      `json:"send_to"`
	Title      string        `json:"title"`
	IssuedOn   string        `json:"issued_on"`
	ValidUntil string        `json:"valid_until"`
	Note       string        `json:"note"`
	PreparedBy uint64        `json:"prepared_by"`
	Lines      []lineRequest `json:"lines"`
}

// lineRequest is a line as an invoice's is, which is billed once, or every
// month when Monthly says so.
type lineRequest struct {
	sheet.LineRequest
	Monthly bool `json:"monthly"`
}

func (r quoteRequest) input() qsvc.Input {
	lines := make([]invsvc.LineInput, 0, len(r.Lines))
	for _, l := range r.Lines {
		in := l.Input()
		in.Monthly = l.Monthly
		lines = append(lines, in)
	}
	return qsvc.Input{
		Customer: r.Customer, SendTo: r.SendTo, Title: r.Title, IssuedOn: r.IssuedOn, ValidUntil: r.ValidUntil,
		Note: r.Note, PreparedBy: r.PreparedBy, Lines: lines,
	}
}

// workedResponse is a quote's totals as it stands in the editor, in minor
// units: what each line comes to, a discount's below zero; the subtotal of
// the lines billed once, a line for each tax on them, and their total; and
// what the lines billed every month come to, before tax. None, By and
// IncludingTax say how the tax was found, as an invoice's do.
type workedResponse struct {
	Lines        []int64     `json:"lines"`
	Subtotal     int64       `json:"subtotal"`
	Taxes        []sheet.Tax `json:"taxes"`
	TaxTotal     int64       `json:"tax_total"`
	Total        int64       `json:"total"`
	Monthly      int64       `json:"monthly"`
	None         string      `json:"none"`
	By           string      `json:"by"`
	IncludingTax bool        `json:"including_tax"`
}

func newWorkedResponse(w invsvc.Worked) workedResponse {
	return workedResponse{
		Lines: w.Lines, Subtotal: w.Subtotal, Taxes: sheet.Worked(w.Taxes), TaxTotal: w.TaxTotal, Total: w.Total,
		Monthly: w.Monthly, None: w.None, By: w.By, IncludingTax: w.IncludingTax,
	}
}

// customerResponse is who a quote is for, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// personResponse is a member of staff, by their ID and their name.
type personResponse struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// lineResponse is a line as it was saved, as an invoice's is, and whether it
// is billed every month.
type lineResponse struct {
	sheet.Line
	Monthly bool `json:"monthly"`
}

// quoteResponse is a quote as the editor opens it: what it says, its lines
// and its taxes as they were worked out when it was saved, and its totals.
// Status is where it stands, as the tabs name it.
type quoteResponse struct {
	Number     string           `json:"number"`
	Status     string           `json:"status"`
	Customer   customerResponse `json:"customer"`
	SendTo     []string         `json:"send_to"`
	Title      string           `json:"title"`
	IssuedOn   string           `json:"issued_on"`
	ValidUntil string           `json:"valid_until"`
	// Currency is the customer's, which the amounts are in.
	Currency     string         `json:"currency"`
	Note         string         `json:"note"`
	PreparedBy   personResponse `json:"prepared_by"`
	Lines        []lineResponse `json:"lines"`
	Taxes        []sheet.Tax    `json:"taxes"`
	Subtotal     int64          `json:"subtotal"`
	TaxTotal     int64          `json:"tax_total"`
	Total        int64          `json:"total"`
	MonthlyTotal int64          `json:"monthly_total"`
	CreatedBy    string         `json:"created_by"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

func newQuoteResponse(o *qsvc.One, today string) quoteResponse {
	q := o.Quote
	lines := make([]lineResponse, 0, len(o.Lines))
	for _, l := range o.Lines {
		product := ""
		if l.ProductID != nil {
			product = o.Products[*l.ProductID]
		}
		lines = append(lines, lineResponse{Line: sheet.Line{
			Kind: l.Kind, Product: product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Amount: l.Amount,
		}, Monthly: l.Monthly})
	}
	ts := make([]sheet.Tax, 0, len(o.Taxes))
	for _, x := range o.Taxes {
		ts = append(ts, sheet.Tax{
			Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: taxes.FormatRate(x.Rate), Base: x.Base,
			Amount: x.Amount,
		})
	}
	return quoteResponse{
		Number: q.Number, Status: q.Standing(today), Customer: customerResponse{Slug: o.Customer.Slug, Name: o.Customer.Name},
		SendTo: q.SendTo, Title: q.Title, IssuedOn: q.IssuedOn, ValidUntil: q.ValidUntil, Currency: q.Currency,
		Note: q.Note, PreparedBy: personResponse{ID: o.Preparer.ID, Name: o.Preparer.Name}, Lines: lines, Taxes: ts,
		Subtotal: q.Subtotal, TaxTotal: q.TaxTotal, Total: q.Total, MonthlyTotal: q.MonthlyTotal,
		CreatedBy: q.CreatedBy, CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt,
	}
}

// listedResponse is a quote as the list shows it. Status is where it stands,
// as the tabs name it: draft, pending, approved, declined or expired. Total
// is what it comes to once, with tax, and MonthlyTotal what it bills every
// month, before tax.
type listedResponse struct {
	Number       string           `json:"number"`
	Status       string           `json:"status"`
	Title        string           `json:"title"`
	Customer     customerResponse `json:"customer"`
	IssuedOn     string           `json:"issued_on"`
	ValidUntil   string           `json:"valid_until"`
	Currency     string           `json:"currency"`
	Total        int64            `json:"total"`
	MonthlyTotal int64            `json:"monthly_total"`
}

func newListedResponse(q models.Quote, c models.Customer, today string) listedResponse {
	return listedResponse{
		Number: q.Number, Status: q.Standing(today), Title: q.Title,
		Customer: customerResponse{Slug: c.Slug, Name: c.Name}, IssuedOn: q.IssuedOn, ValidUntil: q.ValidUntil,
		Currency: q.Currency, Total: q.Total, MonthlyTotal: q.MonthlyTotal,
	}
}

// quotesResponse is a page of the list, with the tabs' counts, the customers
// the Customer filter offers, the figures, and today, which each quote's
// standing was worked out on.
type quotesResponse struct {
	response.Page[listedResponse]
	Counts    countsResponse     `json:"counts"`
	Customers []customerResponse `json:"customers"`
	Figures   figuresResponse    `json:"figures"`
	Today     string             `json:"today"`
}

type countsResponse struct {
	All      int64 `json:"all"`
	Draft    int64 `json:"draft"`
	Pending  int64 `json:"pending"`
	Approved int64 `json:"approved"`
	Declined int64 `json:"declined"`
	Expired  int64 `json:"expired"`
	ThisYear int64 `json:"this_year"`
}

// figuresResponse are the list's figures: the quotes waiting on customers,
// those approved this year, how many of this year's were decided, and the
// drafts, with the newest of them, null when there are none.
type figuresResponse struct {
	Waiting  figureResponse  `json:"waiting"`
	Approved figureResponse  `json:"approved"`
	Decided  int64           `json:"decided"`
	Drafts   int64           `json:"drafts"`
	Newest   *listedResponse `json:"newest"`
}

// figureResponse is how many quotes, and what they come to once and every
// month in each currency, the business's first.
type figureResponse struct {
	Count   int64         `json:"count"`
	Once    []sumResponse `json:"once"`
	Monthly []sumResponse `json:"monthly"`
}

type sumResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

func newFigureResponse(f qsvc.Figure) figureResponse {
	out := figureResponse{Count: f.Count, Once: make([]sumResponse, 0, len(f.Once)),
		Monthly: make([]sumResponse, 0, len(f.Monthly))}
	for _, s := range f.Once {
		out.Once = append(out.Once, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	for _, s := range f.Monthly {
		out.Monthly = append(out.Monthly, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
}

// choicesResponse is what the editor offers and the sheet prints, as the
// settings stand: today, the day a new quote is dated, and how many days
// after it a new quote is good for; the number the next quote saved takes;
// the currency a quote is in until it has a customer; how tax is charged,
// and whether the sheet shows each line's rate; who quotes are from; the
// customers a quote can be for; and who can be named as having prepared
// one.
type choicesResponse struct {
	Today      string             `json:"today"`
	Days       int                `json:"days"`
	NextNumber string             `json:"next_number"`
	Currency   string             `json:"currency"`
	TaxBy      string             `json:"tax_by"`
	ShowRates  bool               `json:"show_rates"`
	Business   sheet.Business     `json:"business"`
	Customers  []customerResponse `json:"customers"`
	Preparers  []personResponse   `json:"preparers"`
}

// waitingResponse is how many quotes wait on their customers, which the rail
// says beside Quotes.
type waitingResponse struct {
	Count int64 `json:"count"`
}
