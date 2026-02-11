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

// Package invoices is admin's Invoices: the list of every invoice, and the
// editor a draft is written in, its totals worked out by the server as it is
// typed, so that what the editor shows is what will be kept, to the cent.
//
// A draft is addressed by its ID (/admin/invoices/drafts/12): it has no
// number until it is sent.
package invoices

import (
	"time"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/counters"
	invsvc "github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/taxes"
)

// Handler serves the invoices.
type Handler struct {
	invoices *invsvc.Service
	counters *counters.Service
}

// NewHandler returns the handler. The counters say which number a draft
// will take when it is sent.
func NewHandler(inv *invsvc.Service, cnt *counters.Service) *Handler {
	return &Handler{invoices: inv, counters: cnt}
}

// invoiceRequest is the editor, every field each time it is sent: a field
// left out is emptied. The field names are those a refusal names in its
// details (lines.2.unit_price for the third line's price), for the editor
// to say what is wrong under the field.
type invoiceRequest struct {
	// Customer is the slug of who it is to; a draft being worked out may
	// have none yet.
	Customer string   `json:"customer"`
	SendTo   []string `json:"send_to"`
	Title    string   `json:"title"`
	// IssuedOn and DueOn are days, as 2026-12-31; an empty DueOn is
	// TermsDays after IssuedOn.
	IssuedOn  string `json:"issued_on"`
	TermsDays int    `json:"terms_days"`
	DueOn     string `json:"due_on"`
	Note      string `json:"note"`
	// TermsText is printed at the foot; empty prints the terms in words.
	TermsText string        `json:"terms_text"`
	Lines     []lineRequest `json:"lines"`
}

// lineRequest is one line. Every amount is a whole number, worked out by the
// page from what was typed, so that nothing crosses as a fraction that could
// round: the quantity in thousandths (1500 is one and a half), the price and
// a discount's amount in minor units of the customer's currency, and a
// discount's percent in thousandths of a percent (12500 is 12.5%).
type lineRequest struct {
	// Kind is item or discount; empty is an item.
	Kind string `json:"kind"`
	// Product is the slug of the product the line was filled in from.
	Product         string `json:"product"`
	Description     string `json:"description"`
	Details         string `json:"details"`
	Quantity        int64  `json:"quantity"`
	UnitPrice       int64  `json:"unit_price"`
	Taxable         bool   `json:"taxable"`
	DiscountPercent int    `json:"discount_percent"`
	DiscountAmount  int64  `json:"discount_amount"`
}

func (r invoiceRequest) input() invsvc.Input {
	in := invsvc.Input{
		Customer: r.Customer, SendTo: r.SendTo, Title: r.Title, IssuedOn: r.IssuedOn, TermsDays: r.TermsDays,
		DueOn: r.DueOn, Note: r.Note, TermsText: r.TermsText, Lines: make([]invsvc.LineInput, 0, len(r.Lines)),
	}
	for _, l := range r.Lines {
		in.Lines = append(in.Lines, invsvc.LineInput{
			Kind: l.Kind, Product: l.Product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount,
		})
	}
	return in
}

// workedResponse is a draft's totals as it stands in the editor, in minor
// units: what each line comes to, a discount's below zero; the subtotal, a
// line for each tax, and the total. None says why there is no tax, which
// the editor puts in words: no_customer before one is chosen, or exempt,
// no_place, not_registered, no_tax or no_rate, as the tax engine finds it;
// empty when there are rates. By is how rates are found (location or
// one_rate), and IncludingTax says the tax was taken out of the prices
// rather than added to them.
type workedResponse struct {
	Lines        []int64       `json:"lines"`
	Subtotal     int64         `json:"subtotal"`
	Taxes        []taxResponse `json:"taxes"`
	TaxTotal     int64         `json:"tax_total"`
	Total        int64         `json:"total"`
	None         string        `json:"none"`
	By           string        `json:"by"`
	IncludingTax bool          `json:"including_tax"`
}

func newWorkedResponse(w invsvc.Worked) workedResponse {
	out := workedResponse{
		Lines: w.Lines, Subtotal: w.Subtotal, Taxes: make([]taxResponse, 0, len(w.Taxes)), TaxTotal: w.TaxTotal,
		Total: w.Total, None: w.None, By: w.By, IncludingTax: w.IncludingTax,
	}
	for _, x := range w.Taxes {
		out.Taxes = append(out.Taxes, taxResponse{
			Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: taxes.FormatRate(x.Rate), Base: x.Base,
			Amount: x.Amount,
		})
	}
	return out
}

// taxResponse is one tax under the subtotal: a state's (Region, VT), a
// town's (Region and Town), or one of the business's named rates (Name),
// which the page writes in words; its rate as a percent, as the Taxes page
// writes it ("6.5"); what it is on; and what it comes to.
type taxResponse struct {
	Kind   string `json:"kind"`
	Region string `json:"region"`
	Town   string `json:"town"`
	Name   string `json:"name"`
	Rate   string `json:"rate"`
	Base   int64  `json:"base"`
	Amount int64  `json:"amount"`
}

func newTaxResponse(x *models.InvoiceTax) taxResponse {
	return taxResponse{
		Kind: x.Kind, Region: x.Region, Town: x.Town, Name: x.Name, Rate: taxes.FormatRate(x.Rate), Base: x.Base,
		Amount: x.Amount,
	}
}

// customerResponse is who an invoice is to, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// draftResponse is a draft as the editor opens it: what it says, its lines
// and its taxes as they were worked out when it was saved, and its totals.
type draftResponse struct {
	ID        uint64           `json:"id"`
	Status    string           `json:"status"`
	Customer  customerResponse `json:"customer"`
	SendTo    []string         `json:"send_to"`
	Title     string           `json:"title"`
	IssuedOn  string           `json:"issued_on"`
	TermsDays int              `json:"terms_days"`
	DueOn     string           `json:"due_on"`
	// Currency is the customer's, which the amounts are in.
	Currency  string         `json:"currency"`
	Note      string         `json:"note"`
	TermsText string         `json:"terms_text"`
	Lines     []lineResponse `json:"lines"`
	Taxes     []taxResponse  `json:"taxes"`
	Subtotal  int64          `json:"subtotal"`
	TaxTotal  int64          `json:"tax_total"`
	Total     int64          `json:"total"`
	CreatedBy string         `json:"created_by"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// lineResponse is a line as it was saved, with what it came to. Product is
// the slug of the product it was filled in from, or empty.
type lineResponse struct {
	Kind            string `json:"kind"`
	Product         string `json:"product"`
	Description     string `json:"description"`
	Details         string `json:"details"`
	Quantity        int64  `json:"quantity"`
	UnitPrice       int64  `json:"unit_price"`
	Taxable         bool   `json:"taxable"`
	DiscountPercent int    `json:"discount_percent"`
	DiscountAmount  int64  `json:"discount_amount"`
	Amount          int64  `json:"amount"`
}

func newDraftResponse(d *invsvc.Draft) draftResponse {
	inv := d.Invoice
	out := draftResponse{
		ID: inv.ID, Status: inv.Status, Customer: customerResponse{Slug: d.Customer.Slug, Name: d.Customer.Name},
		SendTo: inv.SendTo, Title: inv.Title, IssuedOn: inv.IssuedOn, TermsDays: inv.TermsDays, DueOn: inv.DueOn,
		Currency: inv.Currency, Note: inv.Note, TermsText: inv.TermsText, Lines: make([]lineResponse, 0, len(d.Lines)),
		Taxes: make([]taxResponse, 0, len(d.Taxes)), Subtotal: inv.Subtotal, TaxTotal: inv.TaxTotal, Total: inv.Total,
		CreatedBy: inv.CreatedBy, CreatedAt: inv.CreatedAt, UpdatedAt: inv.UpdatedAt,
	}
	for _, l := range d.Lines {
		product := ""
		if l.ProductID != nil {
			product = d.Products[*l.ProductID]
		}
		out.Lines = append(out.Lines, lineResponse{
			Kind: l.Kind, Product: product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Amount: l.Amount,
		})
	}
	for i := range d.Taxes {
		out.Taxes = append(out.Taxes, newTaxResponse(&d.Taxes[i]))
	}
	return out
}

// listedResponse is an invoice as the list shows it. Number is empty on a
// draft, which has none until it is sent.
type listedResponse struct {
	ID        uint64           `json:"id"`
	Number    string           `json:"number"`
	Status    string           `json:"status"`
	Title     string           `json:"title"`
	Customer  customerResponse `json:"customer"`
	IssuedOn  string           `json:"issued_on"`
	DueOn     string           `json:"due_on"`
	Currency  string           `json:"currency"`
	Total     int64            `json:"total"`
	UpdatedAt time.Time        `json:"updated_at"`
}

func newListedResponse(l *invsvc.Listed) listedResponse {
	inv := l.Invoice
	number := ""
	if inv.Number != nil {
		number = *inv.Number
	}
	return listedResponse{
		ID: inv.ID, Number: number, Status: inv.Status, Title: inv.Title,
		Customer: customerResponse{Slug: l.Customer.Slug, Name: l.Customer.Name}, IssuedOn: inv.IssuedOn,
		DueOn: inv.DueOn, Currency: inv.Currency, Total: inv.Total, UpdatedAt: inv.UpdatedAt,
	}
}

// invoicesResponse is a page of invoices, with what the page needs beside
// them: how many each tab holds with the same period, customer and search;
// how many are dated this year, whatever the filters; and the customers the
// Customer filter offers, those with invoices.
type invoicesResponse struct {
	response.Page[listedResponse]
	Counts    countsResponse     `json:"counts"`
	Customers []customerResponse `json:"customers"`
}

type countsResponse struct {
	All      int64 `json:"all"`
	Draft    int64 `json:"draft"`
	ThisYear int64 `json:"this_year"`
}

// choicesResponse is what the editor offers and the sheet prints, as the
// settings stand: today, the day a new invoice is dated; the number the
// next invoice sent takes; the currency a draft is in until it has a
// customer; the terms offered, and those a draft starts with before it has
// a customer; how tax is charged, and whether the sheet shows each line's
// rate; the note on every invoice; who invoices are from; and the customers
// a draft can be to, those on the lists.
type choicesResponse struct {
	Today      string             `json:"today"`
	NextNumber string             `json:"next_number"`
	Currency   string             `json:"currency"`
	Terms      []int              `json:"terms"`
	TermsDays  int                `json:"terms_days"`
	TaxBy      string             `json:"tax_by"`
	ShowRates  bool               `json:"show_rates"`
	Note       string             `json:"note"`
	Business   businessResponse   `json:"business"`
	Customers  []customerResponse `json:"customers"`
}

// businessResponse is who an invoice is from, as Settings › General has it:
// what the sheet prints at its head and its foot, and how it writes a date
// in English (month_day_year, day_month_year, numeric or iso).
type businessResponse struct {
	Name       string `json:"name"`
	LegalName  string `json:"legal_name"`
	Address    string `json:"address"`
	TaxNumber  string `json:"tax_number"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
	Website    string `json:"website"`
	DateFormat string `json:"date_format"`
}
