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

// Package reports is admin's Reports: revenue, what is owed by how late it
// is, monthly recurring, how customers paid, the sales tax collected, the
// processing fees and the time logged and invoiced, each in one currency
// and most over a period, added up from the records as they are asked for.
//
// Every amount is in minor units of the report's currency, never
// converted, and every rate of tax goes as the percentage written out
// ("6.5"), as Settings › Taxes has them.
package reports

import (
	"github.com/billcycle/billcycle/services/reports"
	taxsvc "github.com/billcycle/billcycle/services/taxes"
)

// Handler serves the reports.
type Handler struct {
	reports *reports.Service
}

// NewHandler returns the handler.
func NewHandler(s *reports.Service) *Handler { return &Handler{reports: s} }

// ofResponse is what a report is of: the day it is where the business is,
// the period (null for Aging, which is of today), the currency, and every
// currency there is anything to report in, the business's first.
type ofResponse struct {
	Today      string          `json:"today"`
	Period     *periodResponse `json:"period"`
	Currency   string          `json:"currency"`
	Currencies []string        `json:"currencies"`
}

// periodResponse is a period: its name, its first and last days, both
// included, and its months (2026-01) and quarters (2026-Q1), the first
// first.
type periodResponse struct {
	Name     string   `json:"name"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Months   []string `json:"months"`
	Quarters []string `json:"quarters"`
}

func newOfResponse(o *reports.Of) ofResponse {
	out := ofResponse{Today: o.Today, Currency: o.Currency, Currencies: o.Currencies}
	if p := o.Period; p.Name != "" {
		out.Period = &periodResponse{Name: p.Name, From: p.From, To: p.To, Months: p.Months, Quarters: p.Quarters}
	}
	return out
}

// sumResponse is what some invoices, payments or subscriptions come to, and
// how many there are.
type sumResponse struct {
	Amount int64 `json:"amount"`
	Count  int   `json:"count"`
}

func newSumResponse(s reports.Sum) sumResponse { return sumResponse{Amount: s.Amount, Count: s.Count} }

// revenueResponse is the Revenue tab: what was billed and collected, what is
// still open on the period's invoices, the days invoices took to be paid
// (null when none was paid), each month's figures, and the customers billed
// the most.
type revenueResponse struct {
	ofResponse
	Billed    sumResponse        `json:"billed"`
	Collected sumResponse        `json:"collected"`
	Open      int64              `json:"open"`
	DaysToPay *float64           `json:"days_to_pay"`
	Months    []monthResponse    `json:"months"`
	Top       []customerResponse `json:"top"`
}

type monthResponse struct {
	Month     string `json:"month"`
	Billed    int64  `json:"billed"`
	Collected int64  `json:"collected"`
}

// customerResponse is a customer billed in the period: in how many invoices,
// for what, and what they owe today in the report's currency.
type customerResponse struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Invoices int    `json:"invoices"`
	Billed   int64  `json:"billed"`
	Open     int64  `json:"open"`
}

func newRevenueResponse(r *reports.Revenue) revenueResponse {
	out := revenueResponse{
		ofResponse: newOfResponse(&r.Of), Billed: newSumResponse(r.Billed), Collected: newSumResponse(r.Collected),
		Open: r.Open, DaysToPay: r.DaysToPay, Months: make([]monthResponse, 0, len(r.Months)),
		Top: make([]customerResponse, 0, len(r.Top)),
	}
	for _, m := range r.Months {
		out.Months = append(out.Months, monthResponse{Month: m.Month, Billed: m.Billed, Collected: m.Collected})
	}
	for _, c := range r.Top {
		out.Top = append(out.Top, customerResponse{
			Slug: c.Slug, Name: c.Name, Invoices: c.Invoices, Billed: c.Billed, Open: c.Open,
		})
	}
	return out
}

// agingResponse is the Aging tab: what is owed in each span of lateness
// (not yet due, 1 to 30 days, 31 to 60, 61 to 90, over 90), in all and
// overdue, the invoices overdue, the longest first, and each customer who
// owes anything, the most overdue first.
type agingResponse struct {
	ofResponse
	Spans       []sumResponse  `json:"spans"`
	Outstanding sumResponse    `json:"outstanding"`
	Overdue     sumResponse    `json:"overdue"`
	Late        []lateResponse `json:"late"`
	Customers   []owedResponse `json:"customers"`
}

// lateResponse is an invoice overdue, with how many days past its due date
// it is and what is left to pay of it.
type lateResponse struct {
	Number   string `json:"number"`
	Title    string `json:"title"`
	Customer string `json:"customer"`
	Slug     string `json:"slug"`
	DueOn    string `json:"due_on"`
	Days     int    `json:"days"`
	Balance  int64  `json:"balance"`
}

// owedResponse is what a customer owes in each span, overdue, and in all.
type owedResponse struct {
	Slug    string  `json:"slug"`
	Name    string  `json:"name"`
	Spans   []int64 `json:"spans"`
	Overdue int64   `json:"overdue"`
	Total   int64   `json:"total"`
}

func newAgingResponse(a *reports.Aging) agingResponse {
	out := agingResponse{
		ofResponse: newOfResponse(&a.Of), Spans: make([]sumResponse, 0, len(a.Spans)),
		Outstanding: newSumResponse(a.Outstanding), Overdue: newSumResponse(a.Overdue),
		Late: make([]lateResponse, 0, len(a.Late)), Customers: make([]owedResponse, 0, len(a.Customers)),
	}
	for _, s := range a.Spans {
		out.Spans = append(out.Spans, newSumResponse(s))
	}
	for _, l := range a.Late {
		out.Late = append(out.Late, lateResponse{
			Number: l.Number, Title: l.Title, Customer: l.Customer, Slug: l.Slug, DueOn: l.DueOn, Days: l.Days,
			Balance: l.Balance,
		})
	}
	for _, c := range a.Customers {
		out.Customers = append(out.Customers, owedResponse{
			Slug: c.Slug, Name: c.Name, Spans: c.Spans[:], Overdue: c.Overdue, Total: c.Total,
		})
	}
	return out
}

// methodsResponse is the By method tab: what came in, online, by staff and
// by autopay, each way it came, the most first, and the cards by brand.
type methodsResponse struct {
	ofResponse
	Collected sumResponse     `json:"collected"`
	Online    int64           `json:"online"`
	ByStaff   int64           `json:"by_staff"`
	Autopay   sumResponse     `json:"autopay"`
	Ways      []wayResponse   `json:"ways"`
	Brands    []brandResponse `json:"brands"`
}

// wayResponse is what came one way: a method, through the provider named
// ("" for staff), in how many payments, how many of them autopay charged,
// the fees customers paid on top, what the provider kept of the payments
// whose fee it said and what those came to (kept_of), how many it has yet
// to say of (not_known), which count for nothing kept, and what it kept
// besides for their disputes (disputes).
type wayResponse struct {
	Method   string `json:"method"`
	Provider string `json:"provider"`
	Payments int    `json:"payments"`
	Amount   int64  `json:"amount"`
	Autopay  int    `json:"autopay"`
	Fees     int64  `json:"fees"`
	Kept     int64  `json:"kept"`
	KeptOf   int64  `json:"kept_of"`
	NotKnown int    `json:"not_known"`
	Disputes int64  `json:"disputes"`
}

func newWayResponse(w reports.Way) wayResponse {
	return wayResponse{
		Method: w.Method, Provider: w.Provider, Payments: w.Payments, Amount: w.Amount, Autopay: w.Autopay,
		Fees: w.Fees, Kept: w.Kept, KeptOf: w.KeptOf, NotKnown: w.NotKnown, Disputes: w.Disputes,
	}
}

// brandResponse is what came by card with one brand ("" when the provider
// did not say it).
type brandResponse struct {
	Brand    string `json:"brand"`
	Payments int    `json:"payments"`
	Amount   int64  `json:"amount"`
}

func newMethodsResponse(m *reports.Methods) methodsResponse {
	out := methodsResponse{
		ofResponse: newOfResponse(&m.Of), Collected: newSumResponse(m.Collected), Online: m.Online,
		ByStaff: m.ByStaff, Autopay: newSumResponse(m.Autopay), Ways: make([]wayResponse, 0, len(m.Ways)),
		Brands: make([]brandResponse, 0, len(m.Brands)),
	}
	for _, w := range m.Ways {
		out.Ways = append(out.Ways, newWayResponse(w))
	}
	for _, b := range m.Brands {
		out.Brands = append(out.Brands, brandResponse{Brand: b.Brand, Payments: b.Payments, Amount: b.Amount})
	}
	return out
}

// taxResponse is the Tax collected tab: the tax on the invoices that count in
// the period, by the day they were paid or issued (counts is paid or issued),
// less the credit notes', what it was on, the sales, how many invoices were
// taxed and how many counted, and what is still to collect; each rate, each
// quarter; and how tax is worked out now (by is location or one_rate), with
// the customers marked exempt.
type taxResponse struct {
	ofResponse
	By        string             `json:"by"`
	Counts    string             `json:"counts"`
	Collected int64              `json:"collected"`
	Taxable   int64              `json:"taxable"`
	Sales     int64              `json:"sales"`
	Invoices  int                `json:"invoices"`
	Counted   int                `json:"counted"`
	ToCollect int64              `json:"to_collect"`
	Rates     []rateResponse     `json:"rates"`
	Quarters  []quarterResponse  `json:"quarters"`
	Regions   []regionResponse   `json:"regions"`
	EU        *euResponse        `json:"eu"`
	Named     []namedResponse    `json:"named"`
	Reversed  []reversedResponse `json:"reversed"`
	Exempt    []exemptResponse   `json:"exempt"`
}

// rateResponse is the tax at one rate: kind is state, local (a town's), place
// (a tax of another country) or rate (a named rate's), named by its region,
// town or name.
type rateResponse struct {
	Kind         string `json:"kind"`
	Region       string `json:"region"`
	Town         string `json:"town"`
	Name         string `json:"name"`
	Rate         string `json:"rate"`
	Registration string `json:"registration"`
	Invoices     int    `json:"invoices"`
	Taxable      int64  `json:"taxable"`
	Collected    int64  `json:"collected"`
	ToCollect    int64  `json:"to_collect"`
}

type quarterResponse struct {
	Quarter  string `json:"quarter"`
	Invoices int    `json:"invoices"`
	Sales    int64  `json:"sales"`
	Taxable  int64  `json:"taxable"`
	Tax      int64  `json:"tax"`
}

// regionResponse is a place tax is charged in: a US state, a region of
// another country, or a whole country (region ""); its taxes, each by its
// name, which a state's has none of, at its rate today; and a state's towns'
// rates.
type regionResponse struct {
	Country string           `json:"country"`
	Region  string           `json:"region"`
	Taxes   []chargeResponse `json:"taxes"`
	Locals  []localResponse  `json:"locals"`
}

type chargeResponse struct {
	Name string `json:"name"`
	Rate string `json:"rate"`
}

type localResponse struct {
	Town string `json:"town"`
	Rate string `json:"rate"`
}

type namedResponse struct {
	Name    string `json:"name"`
	Rate    string `json:"rate"`
	Default bool   `json:"default"`
}

// reversedResponse is a customer who accounts for a tax themselves (tax, of the
// place whose code region is), the Tax ID their invoices said, and what those
// paid in the period billed them that it would have been charged on, less the
// credit notes issued in it.
type reversedResponse struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	TaxID    string `json:"tax_id"`
	Region   string `json:"region"`
	Tax      string `json:"tax"`
	Invoices int    `json:"invoices"`
	Billed   int64  `json:"billed"`
}

// exemptResponse is a customer marked exempt, their certificate's number
// ("" when not given), and what they were sent in the period.
type exemptResponse struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Certificate string `json:"certificate"`
	Invoices    int    `json:"invoices"`
	Billed      int64  `json:"billed"`
}

// euResponse is VAT in the European Union as it is charged now: the country
// whose rate every customer there pays, with its rate, both "" while each pays
// their own country's. It is null when it is not charged.
type euResponse struct {
	Country string `json:"country"`
	Rate    string `json:"rate"`
}

func newTaxResponse(x *reports.Tax) taxResponse {
	out := taxResponse{
		ofResponse: newOfResponse(&x.Of), By: x.By, Counts: x.Counts, Collected: x.Collected, Taxable: x.Taxable, Sales: x.Sales,
		Invoices: x.Invoices, Counted: x.Counted, ToCollect: x.ToCollect, Rates: make([]rateResponse, 0, len(x.Rates)),
		Quarters: make([]quarterResponse, 0, len(x.Quarters)), Regions: make([]regionResponse, 0, len(x.Regions)),
		Named: make([]namedResponse, 0, len(x.Named)), Reversed: make([]reversedResponse, 0, len(x.Reversed)),
		Exempt: make([]exemptResponse, 0, len(x.Exempt)),
	}
	for _, r := range x.Rates {
		out.Rates = append(out.Rates, rateResponse{
			Kind: r.Kind, Region: r.Region, Town: r.Town, Name: r.Name, Rate: taxsvc.FormatRate(r.Rate),
			Registration: r.Registration, Invoices: r.Invoices, Taxable: r.Taxable, Collected: r.Collected,
			ToCollect: r.ToCollect,
		})
	}
	for _, q := range x.Quarters {
		out.Quarters = append(out.Quarters, quarterResponse{
			Quarter: q.Quarter, Invoices: q.Invoices, Sales: q.Sales, Taxable: q.Taxable, Tax: q.Tax,
		})
	}
	for _, r := range x.Regions {
		region := regionResponse{
			Country: r.Country, Region: r.Region, Taxes: make([]chargeResponse, 0, len(r.Taxes)),
			Locals: make([]localResponse, 0, len(r.Locals)),
		}
		for _, x := range r.Taxes {
			region.Taxes = append(region.Taxes, chargeResponse{Name: x.Name, Rate: taxsvc.FormatRate(x.Rate)})
		}
		for _, l := range r.Locals {
			region.Locals = append(region.Locals, localResponse{Town: l.Town, Rate: taxsvc.FormatRate(l.Rate)})
		}
		out.Regions = append(out.Regions, region)
	}
	if x.EU != nil {
		out.EU = &euResponse{Country: x.EU.Country}
		if x.EU.Country != "" {
			out.EU.Rate = taxsvc.FormatRate(x.EU.Rate)
		}
	}
	for _, n := range x.Named {
		out.Named = append(out.Named, namedResponse{Name: n.Name, Rate: taxsvc.FormatRate(n.Rate), Default: n.Default})
	}
	for _, r := range x.Reversed {
		out.Reversed = append(out.Reversed, reversedResponse{
			Slug: r.Slug, Name: r.Name, TaxID: r.TaxID, Region: r.Region, Tax: r.Tax, Invoices: r.Invoices, Billed: r.Billed,
		})
	}
	for _, e := range x.Exempt {
		out.Exempt = append(out.Exempt, exemptResponse{
			Slug: e.Slug, Name: e.Name, Certificate: e.Certificate, Invoices: e.Invoices, Billed: e.Billed,
		})
	}
	return out
}

// feesResponse is the Fees collected tab: the fees customers paid and what
// the providers kept, how many payments' fees the providers have yet to
// say (not_known), what they kept besides for disputes (disputes), each
// month, each way payments came online, and the fees customers pay now.
type feesResponse struct {
	ofResponse
	Fees     int64              `json:"fees"`
	Kept     int64              `json:"kept"`
	NotKnown int                `json:"not_known"`
	Disputes int64              `json:"disputes"`
	Months   []feeMonthResponse `json:"months"`
	Ways     []wayResponse      `json:"ways"`
	Terms    termsResponse      `json:"terms"`
}

type feeMonthResponse struct {
	Month string `json:"month"`
	Fees  int64  `json:"fees"`
	Kept  int64  `json:"kept"`
}

// termsResponse is the fees customers pay now: by card, through the card
// provider named, and from a PayPal account, through the PayPal provider
// named, while PayPal is offered (paypal).
type termsResponse struct {
	CardProvider   string      `json:"card_provider"`
	Card           feeResponse `json:"card"`
	PayPalProvider string      `json:"paypal_provider"`
	PayPal         bool        `json:"paypal"`
	PayPalFee      feeResponse `json:"paypal_fee"`
}

// feeResponse is a fee's terms: whether it is charged, its percent, and its
// fixed part in minor units.
type feeResponse struct {
	On      bool    `json:"on"`
	Percent float64 `json:"percent"`
	Fixed   int     `json:"fixed"`
}

func newFeesResponse(f *reports.Fees) feesResponse {
	t := f.Terms
	out := feesResponse{
		ofResponse: newOfResponse(&f.Of), Fees: f.Fees, Kept: f.Kept, NotKnown: f.NotKnown, Disputes: f.Disputes,
		Months: make([]feeMonthResponse, 0, len(f.Months)), Ways: make([]wayResponse, 0, len(f.Ways)),
		Terms: termsResponse{
			CardProvider: t.CardProvider, Card: feeResponse{On: t.Card.On, Percent: t.Card.Percent, Fixed: t.Card.Fixed},
			PayPalProvider: t.PayPalProvider, PayPal: t.PayPal,
			PayPalFee: feeResponse{On: t.PayPalFee.On, Percent: t.PayPalFee.Percent, Fixed: t.PayPalFee.Fixed},
		},
	}
	for _, m := range f.Months {
		out.Months = append(out.Months, feeMonthResponse{Month: m.Month, Fees: m.Fees, Kept: m.Kept})
	}
	for _, w := range f.Ways {
		out.Ways = append(out.Ways, newWayResponse(w))
	}
	return out
}

// recurringResponse is the Monthly recurring tab: monthly recurring at the
// end of the period, or today while it runs, from how many subscriptions,
// and how many of them charge themselves (null for a period over before
// today); what the period gained and lost, each from how many
// subscriptions; how many cancelled still run, to be lost once they end,
// and the last day the last of them runs to (null with none); monthly
// recurring the day before the period began, and churn, what the period
// lost of it, as a percentage to the tenth (null with nothing to lose);
// each month's figures; and the changes in the period, the oldest first.
type recurringResponse struct {
	ofResponse
	Monthly       int64                     `json:"monthly"`
	Subscriptions int                       `json:"subscriptions"`
	Autopay       *int                      `json:"autopay"`
	Gained        sumResponse               `json:"gained"`
	Lost          sumResponse               `json:"lost"`
	Ending        int                       `json:"ending"`
	EndsBy        *string                   `json:"ends_by"`
	Base          sumResponse               `json:"base"`
	Churn         *float64                  `json:"churn"`
	Months        []recurringMonthResponse  `json:"months"`
	Changes       []recurringChangeResponse `json:"changes"`
}

// recurringMonthResponse is a month's monthly recurring at its end, or today
// in this month, from how many subscriptions, both null for a month to
// come, and what it gained and lost.
type recurringMonthResponse struct {
	Month         string `json:"month"`
	Monthly       *int64 `json:"monthly"`
	Subscriptions *int   `json:"subscriptions"`
	Gained        int64  `json:"gained"`
	Lost          int64  `json:"lost"`
}

// recurringChangeResponse is a change to a subscription's monthly
// recurring: the day, its kind (started, paused, resumed, changed,
// cancelled or ended), what it gained each month, or below zero what it
// lost (for a cancellation, what it will lose once it ends), and a
// cancellation's last day or a pause's end, or null; with the
// subscription's ID, its name and status as they are now (cancelled for one
// that runs to its end), and its customer's name.
type recurringChangeResponse struct {
	On           string  `json:"on"`
	Kind         string  `json:"kind"`
	Amount       int64   `json:"amount"`
	EndsOn       *string `json:"ends_on"`
	Subscription uint64  `json:"subscription"`
	Name         string  `json:"name"`
	Status       string  `json:"status"`
	Customer     string  `json:"customer"`
}

func newRecurringResponse(r *reports.Recurring) recurringResponse {
	out := recurringResponse{
		ofResponse: newOfResponse(&r.Of), Monthly: r.Monthly, Subscriptions: r.Subscriptions, Autopay: r.Autopay,
		Gained: newSumResponse(r.Gained), Lost: newSumResponse(r.Lost), Ending: r.Ending, EndsBy: r.EndsBy,
		Base: newSumResponse(r.Base), Churn: r.Churn, Months: make([]recurringMonthResponse, 0, len(r.Months)),
		Changes: make([]recurringChangeResponse, 0, len(r.Changes)),
	}
	for _, m := range r.Months {
		out.Months = append(out.Months, recurringMonthResponse{
			Month: m.Month, Monthly: m.Monthly, Subscriptions: m.Subscriptions, Gained: m.Gained, Lost: m.Lost,
		})
	}
	for _, c := range r.Changes {
		out.Changes = append(out.Changes, recurringChangeResponse{
			On: c.On, Kind: c.Kind, Amount: c.Amount, EndsOn: c.EndsOn, Subscription: c.SubscriptionID, Name: c.Name,
			Status: c.Status, Customer: c.Customer,
		})
	}
	return out
}

// timeResponse is the Time tab: the minutes the team logged this week, all
// of them and those billable; what the billable time on projects by the hour
// in the currency still to invoice comes to, a draft's included, in how many
// minutes; what the invoices sent this year billed of time, in how many
// minutes, and of milestones; the projects under way and those done this
// year; and each person's time this week.
type timeResponse struct {
	ofResponse
	Minutes         int                   `json:"minutes"`
	Billable        int                   `json:"billable"`
	NotInvoiced     int64                 `json:"not_invoiced"`
	Unbilled        int                   `json:"unbilled"`
	FromTime        int64                 `json:"from_time"`
	FromTimeMinutes int                   `json:"from_time_minutes"`
	Milestones      int64                 `json:"milestones"`
	Projects        []timeProjectResponse `json:"projects"`
	People          []timePersonResponse  `json:"people"`
}

// timeProjectResponse is a project as the Time tab lists it: how it is
// billed, its customer's name, empty for an internal project; the minutes
// logged on it and its budget's, null for none; what of its time is still
// to invoice, null but by the hour; and what its invoices billed of its time
// or milestones, null for an internal project.
type timeProjectResponse struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Billing     string `json:"billing"`
	Customer    string `json:"customer"`
	Logged      int    `json:"logged"`
	Budget      *int   `json:"budget"`
	NotInvoiced *int64 `json:"not_invoiced"`
	Invoiced    *int64 `json:"invoiced"`
}

// timePersonResponse is a member of staff's time this week, all of it and
// what is billable.
type timePersonResponse struct {
	Name     string `json:"name"`
	Minutes  int    `json:"minutes"`
	Billable int    `json:"billable"`
}

func newTimeResponse(r *reports.Time) timeResponse {
	out := timeResponse{
		ofResponse: newOfResponse(&r.Of), Minutes: r.Minutes, Billable: r.Billable, NotInvoiced: r.NotInvoiced,
		Unbilled: r.Unbilled, FromTime: r.FromTime, FromTimeMinutes: r.FromTimeMinutes, Milestones: r.Milestones,
		Projects: make([]timeProjectResponse, 0, len(r.Projects)), People: make([]timePersonResponse, 0, len(r.People)),
	}
	for _, p := range r.Projects {
		out.Projects = append(out.Projects, timeProjectResponse{
			ID: p.ID, Name: p.Name, Billing: p.Billing, Customer: p.Customer, Logged: p.Logged, Budget: p.Budget,
			NotInvoiced: p.NotInvoiced, Invoiced: p.Invoiced,
		})
	}
	for _, p := range r.People {
		out.People = append(out.People, timePersonResponse{Name: p.Name, Minutes: p.Minutes, Billable: p.Billable})
	}
	return out
}
