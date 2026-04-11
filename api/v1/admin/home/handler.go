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

// Package home is admin's home page: the business it is for, how far setting
// BillCycle up has come, and once anything has been billed, the day's figures
// and what among the invoices and the payments needs somebody.
package home

import (
	"time"

	"github.com/billcycle/billcycle/services/home"
)

// Handler serves the home page.
type Handler struct {
	home *home.Service
}

// NewHandler returns the handler.
func NewHandler(s *home.Service) *Handler {
	return &Handler{home: s}
}

// homeResponse is what the home page shows. Every role opens it, and nothing
// in it is more than every member of staff sees elsewhere: the business's
// name, currency and time zone are on every invoice and date, the address
// mail is from on every email, and every role sees the invoices and the
// payments the figures are added up from and the attention lists.
type homeResponse struct {
	BusinessName string        `json:"business_name"`
	Currency     string        `json:"currency"`
	TimeZone     string        `json:"time_zone"`
	Setup        setupResponse `json:"setup"`
	// Today is the date it is where the business is, which the page is of.
	Today string `json:"today"`
	// Billed is whether an invoice has gone out. Until one has, the page is
	// the first day's, with nothing added up and nothing needing anybody.
	Billed    bool              `json:"billed"`
	Figures   figuresResponse   `json:"figures"`
	Attention attentionResponse `json:"attention"`
}

// setupResponse is how far setting BillCycle up has come, a step at a time.
type setupResponse struct {
	// Business is done once the business has a name.
	Business bool `json:"business"`
	// Payments is done once payments can be taken online; Provider is who
	// takes them, "stripe" or "dev", Live whether Stripe's keys move real
	// money, and Keys whether they are saved, which they may be before the
	// signing secret is.
	Payments bool   `json:"payments"`
	Provider string `json:"provider"`
	Live     bool   `json:"live"`
	Keys     bool   `json:"keys"`
	// Mail is done once the outbox is not held; From is the address it
	// sends from, and Tested whether the last test went through.
	Mail   bool   `json:"mail"`
	From   string `json:"from"`
	Tested bool   `json:"tested"`
	// Team are the people who can sign in.
	Team int `json:"team"`
}

// sumResponse is what some invoices or payments come to, in minor units, and
// how many there are.
type sumResponse struct {
	Total int64 `json:"total"`
	Count int   `json:"count"`
}

// figuresResponse is what the page adds up, in the business's currency (see
// home.Figures): the tiles' outstanding and overdue, with how many days the
// oldest overdue is late, and what was collected over the last 30 days; what
// each month of this year billed and collected, January first; what is owed
// by how long past its due date, not yet due first and over 90 days last; and
// the other currencies, added up apart.
type figuresResponse struct {
	Outstanding      sumResponse     `json:"outstanding"`
	Overdue          sumResponse     `json:"overdue"`
	OldestDays       int             `json:"oldest_days"`
	Collected        sumResponse     `json:"collected"`
	ByMonth          []int64         `json:"by_month"`
	CollectedByMonth []int64         `json:"collected_by_month"`
	Aging            []sumResponse   `json:"aging"`
	Others           []otherResponse `json:"others"`
}

// otherResponse is what is owed and overdue, was billed this year, and was
// collected over the last 30 days, in a currency other than the business's,
// never converted.
type otherResponse struct {
	Currency    string `json:"currency"`
	Outstanding int64  `json:"outstanding"`
	Overdue     int64  `json:"overdue"`
	Billed      int64  `json:"billed"`
	Collected   int64  `json:"collected"`
}

// customerResponse is whose an invoice is, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// attentionResponse is what needs somebody among the invoices and the
// payments: the invoices far overdue, the longest overdue first, with how many
// more there are; the scheduled sends that could not be made; the payments
// disputed over the last three weeks, the latest dispute first, with how many
// more there are; and the bank payments clearing, the earliest started first,
// with how many more there are.
type attentionResponse struct {
	Overdue      []farOverdueResponse `json:"overdue"`
	MoreOverdue  int                  `json:"more_overdue"`
	NotSent      []notSentResponse    `json:"not_sent"`
	Disputed     []disputedResponse   `json:"disputed"`
	MoreDisputed int                  `json:"more_disputed"`
	Clearing     []clearingResponse   `json:"clearing"`
	MoreClearing int                  `json:"more_clearing"`
}

// farOverdueResponse is an invoice far overdue: how many days past its due
// date it is, and how many reminders it has had.
type farOverdueResponse struct {
	Number    string           `json:"number"`
	Customer  customerResponse `json:"customer"`
	Currency  string           `json:"currency"`
	Total     int64            `json:"total"`
	DueOn     string           `json:"due_on"`
	Days      int              `json:"days"`
	Reminders int              `json:"reminders"`
}

// notSentResponse is a draft whose scheduled send could not be made, when it
// was to go, and why.
type notSentResponse struct {
	InvoiceID uint64           `json:"invoice_id"`
	Customer  customerResponse `json:"customer"`
	Problem   string           `json:"problem"`
	FailedAt  time.Time        `json:"failed_at"`
}

// disputedResponse is a payment the card holder's bank disputed: its number,
// whose it is, what was charged, the card fee with it, the provider it came
// through, and when the provider told of the dispute.
type disputedResponse struct {
	Number     string           `json:"number"`
	Customer   customerResponse `json:"customer"`
	Currency   string           `json:"currency"`
	Amount     int64            `json:"amount"`
	Provider   string           `json:"provider"`
	DisputedAt time.Time        `json:"disputed_at"`
}

// clearingResponse is a bank payment still clearing: its number, whose it is,
// what is on its way, the bank and the last four digits of the account it
// comes from, and the day it started.
type clearingResponse struct {
	Number    string           `json:"number"`
	Customer  customerResponse `json:"customer"`
	Currency  string           `json:"currency"`
	Amount    int64            `json:"amount"`
	Bank      string           `json:"bank"`
	Last4     string           `json:"last4"`
	StartedOn string           `json:"started_on"`
}

func toResponse(h home.Home) homeResponse {
	s, f := h.Setup, h.Figures
	out := homeResponse{
		BusinessName: h.BusinessName, Currency: h.Currency, TimeZone: h.TimeZone,
		Setup: setupResponse{
			Business: s.Business, Payments: s.Payments, Provider: s.Provider, Live: s.Live, Keys: s.Keys,
			Mail: s.Mail, From: s.From, Tested: s.Tested, Team: s.Team,
		},
		Today: h.Today, Billed: h.Billed,
		Figures: figuresResponse{
			Outstanding: sumResponse(f.Outstanding), Overdue: sumResponse(f.Overdue), OldestDays: f.OldestDays,
			Collected: sumResponse(f.Collected), ByMonth: f.ByMonth[:], CollectedByMonth: f.CollectedByMonth[:],
			Aging: make([]sumResponse, 0, len(f.Aging)), Others: make([]otherResponse, 0, len(f.Others)),
		},
		Attention: attentionResponse{
			Overdue:      make([]farOverdueResponse, 0, len(h.Attention.Overdue)),
			MoreOverdue:  h.Attention.MoreOverdue,
			NotSent:      make([]notSentResponse, 0, len(h.Attention.NotSent)),
			Disputed:     make([]disputedResponse, 0, len(h.Attention.Disputed)),
			MoreDisputed: h.Attention.MoreDisputed,
			Clearing:     make([]clearingResponse, 0, len(h.Attention.Clearing)),
			MoreClearing: h.Attention.MoreClearing,
		},
	}
	for _, a := range f.Aging {
		out.Figures.Aging = append(out.Figures.Aging, sumResponse(a))
	}
	for _, o := range f.Others {
		out.Figures.Others = append(out.Figures.Others, otherResponse(o))
	}
	for _, o := range h.Attention.Overdue {
		out.Attention.Overdue = append(out.Attention.Overdue, farOverdueResponse{
			Number: o.Number, Customer: customerResponse{Slug: o.Slug, Name: o.Customer},
			Currency: o.Currency, Total: o.Total, DueOn: o.DueOn, Days: o.Days, Reminders: o.Reminders,
		})
	}
	for _, n := range h.Attention.NotSent {
		out.Attention.NotSent = append(out.Attention.NotSent, notSentResponse{
			InvoiceID: n.InvoiceID, Customer: customerResponse{Slug: n.Slug, Name: n.Customer},
			Problem: n.Problem, FailedAt: n.FailedAt.UTC(),
		})
	}
	for _, d := range h.Attention.Disputed {
		out.Attention.Disputed = append(out.Attention.Disputed, disputedResponse{
			Number: d.Number, Customer: customerResponse{Slug: d.Slug, Name: d.Customer},
			Currency: d.Currency, Amount: d.Amount, Provider: d.Provider, DisputedAt: d.DisputedAt.UTC(),
		})
	}
	for _, c := range h.Attention.Clearing {
		out.Attention.Clearing = append(out.Attention.Clearing, clearingResponse{
			Number: c.Number, Customer: customerResponse{Slug: c.Slug, Name: c.Customer},
			Currency: c.Currency, Amount: c.Amount, Bank: c.Bank, Last4: c.Last4, StartedOn: c.StartedOn,
		})
	}
	return out
}
