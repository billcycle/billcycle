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
// BillCycle up has come, and once anything has been billed, the day's figures,
// the days the subscriptions run on next, and what among the invoices, the
// payments and the subscriptions needs somebody.
package home

import (
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/home"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/utils"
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
// mail is from on every email, and every role sees the invoices, the
// payments and the subscriptions the figures are added up from and the
// attention lists.
type homeResponse struct {
	BusinessName string        `json:"business_name"`
	Currency     string        `json:"currency"`
	TimeZone     string        `json:"time_zone"`
	Setup        setupResponse `json:"setup"`
	// Today is the date it is where the business is, which the page is of.
	Today string `json:"today"`
	// Billed is whether an invoice has gone out. Until one has, the page is
	// the first day's, with nothing added up and nothing needing anybody.
	Billed  bool            `json:"billed"`
	Figures figuresResponse `json:"figures"`
	// Runs are the next four days subscriptions run on, the soonest first,
	// for Next runs: empty on the first day.
	Runs      []dayResponse     `json:"runs"`
	Attention attentionResponse `json:"attention"`
}

// setupResponse is how far setting BillCycle up has come, a step at a time.
type setupResponse struct {
	// Business is done once the business has a name.
	Business bool `json:"business"`
	// Payments is done once payments can be taken online, through either
	// provider. Cards is whether cards and bank accounts can be, Provider
	// who takes them, "stripe" or "dev", Live whether Stripe's keys move
	// real money, and Keys whether they are saved, which they may be before
	// the signing secret is. PayPal is whether PayPal accounts can pay, and
	// PayPalLive whether PayPal's keys are live.
	Payments   bool   `json:"payments"`
	Cards      bool   `json:"cards"`
	Provider   string `json:"provider"`
	Live       bool   `json:"live"`
	Keys       bool   `json:"keys"`
	PayPal     bool   `json:"paypal"`
	PayPalLive bool   `json:"paypal_live"`
	// Mail is done once the outbox is not held; From is the address it
	// sends from, and Tested whether the last test went through.
	Mail   bool   `json:"mail"`
	From   string `json:"from"`
	Tested bool   `json:"tested"`
	// Team are the people who can sign in.
	Team int `json:"team"`
	// Customers are how many customers there are, archived ones too.
	Customers int64 `json:"customers"`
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
// by how long past its due date, not yet due first and over 90 days last; the
// other currencies, added up apart; and monthly recurring.
type figuresResponse struct {
	Outstanding      sumResponse       `json:"outstanding"`
	Overdue          sumResponse       `json:"overdue"`
	OldestDays       int               `json:"oldest_days"`
	Collected        sumResponse       `json:"collected"`
	ByMonth          []int64           `json:"by_month"`
	CollectedByMonth []int64           `json:"collected_by_month"`
	Aging            []sumResponse     `json:"aging"`
	Others           []otherResponse   `json:"others"`
	Recurring        recurringResponse `json:"recurring"`
}

// recurringResponse is monthly recurring: the monthly share of every active
// subscription in the business's currency, in minor units; how many are
// active, in any currency, and how many of those autopay charges; and the
// monthly share in each other currency, never converted.
type recurringResponse struct {
	Monthly int64            `json:"monthly"`
	Active  int64            `json:"active"`
	Autopay int64            `json:"autopay"`
	Others  []amountResponse `json:"others"`
}

// amountResponse is an amount in a currency, in its minor units.
type amountResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// dayResponse is a day subscriptions run on: how many invoices their runs
// make, what those come to before tax in each currency, the business's
// first, and how many autopay charges, as things stand.
type dayResponse struct {
	On      string           `json:"on"`
	Count   int              `json:"count"`
	Amounts []amountResponse `json:"amounts"`
	Charged int              `json:"charged"`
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

// attentionResponse is what needs somebody among the invoices, the payments
// and the subscriptions: the invoices far overdue, the longest overdue
// first, with how many more there are; the late fees added over the last two
// weeks that stand on invoices still owed, the newest first, with how many
// more there are; the scheduled sends that could not be made; the payments disputed over the last three weeks, the latest dispute
// first, with how many more there are, and those whose disputes were lost
// over the same weeks, the latest first, with how many more there are, and
// what disputes' ends told staff to look into over the same weeks, the
// latest first, with how many more there are; the
// subscriptions their customers cancelled that are yet to end, the soonest
// to end first, with how many more there are; the bank payments clearing,
// the earliest started first, with how many more there are; and the invoices
// autopay could not charge, those it is retrying first, with how many more
// there are.
type attentionResponse struct {
	Overdue          []farOverdueResponse  `json:"overdue"`
	MoreOverdue      int                   `json:"more_overdue"`
	LateFees         []lateFeeResponse     `json:"late_fees"`
	MoreLateFees     int                   `json:"more_late_fees"`
	NotSent          []notSentResponse     `json:"not_sent"`
	Disputed         []disputedResponse    `json:"disputed"`
	MoreDisputed     int                   `json:"more_disputed"`
	LostDisputes     []lostDisputeResponse `json:"lost_disputes"`
	MoreLostDisputes int                   `json:"more_lost_disputes"`
	DisputeNotes     []disputeNoteResponse `json:"dispute_notes"`
	MoreDisputeNotes int                   `json:"more_dispute_notes"`
	Cancelled        []cancelledResponse   `json:"cancelled"`
	MoreCancelled    int                   `json:"more_cancelled"`
	Clearing         []clearingResponse    `json:"clearing"`
	MoreClearing     int                   `json:"more_clearing"`
	Autopay          []failingResponse     `json:"autopay"`
	MoreAutopay      int                   `json:"more_autopay"`
}

// cancelledResponse is a subscription its customer cancelled that is yet to
// end: which it is, what each invoice bills before tax and how often, whose
// it is, the day it runs to, and the newest invoice it leaves to pay, null
// when each is paid.
type cancelledResponse struct {
	Subscription cancelledSubscriptionResponse `json:"subscription"`
	Customer     customerResponse              `json:"customer"`
	EndsOn       string                        `json:"ends_on"`
	Owed         *owedResponse                 `json:"owed"`
}

// cancelledSubscriptionResponse is a subscription as a row of Needs
// attention names it: "Online store hosting · $125.00 a month".
type cancelledSubscriptionResponse struct {
	ID         uint64 `json:"id"`
	Name       string `json:"name"`
	Currency   string `json:"currency"`
	Amount     int64  `json:"amount"`
	EveryCount int    `json:"every_count"`
	EveryUnit  string `json:"every_unit"`
	OnDay      int    `json:"on_day"`
}

// owedResponse is the newest invoice a cancelled subscription leaves to pay:
// its number, and the day of the run that made it, whose month names it.
type owedResponse struct {
	Number string `json:"number"`
	RunOn  string `json:"run_on"`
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

// lateFeeResponse is a late fee just added to an invoice still owed: the
// invoice's number, whose it is, what the fee added to it, in the invoice's
// currency, the day it was added, and how many days past its due date the
// invoice is.
type lateFeeResponse struct {
	Number   string           `json:"number"`
	Customer customerResponse `json:"customer"`
	Currency string           `json:"currency"`
	Amount   int64            `json:"amount"`
	AddedOn  string           `json:"added_on"`
	Days     int              `json:"days"`
}

// notSentResponse is a draft whose scheduled send could not be made, when it
// was to go, and why.
type notSentResponse struct {
	InvoiceID uint64           `json:"invoice_id"`
	Customer  customerResponse `json:"customer"`
	Problem   string           `json:"problem"`
	FailedAt  time.Time        `json:"failed_at"`
}

// disputedResponse is a payment the card holder's bank, or its PayPal payer,
// disputed: its number, whose it is, what was charged, the card or PayPal
// fee with it, the provider it came through, and when the provider told of
// the dispute.
type disputedResponse struct {
	Number     string           `json:"number"`
	Customer   customerResponse `json:"customer"`
	Currency   string           `json:"currency"`
	Amount     int64            `json:"amount"`
	Provider   string           `json:"provider"`
	DisputedAt time.Time        `json:"disputed_at"`
}

// lostDisputeResponse is a payment whose dispute was lost: its number, whose
// it is, what the dispute took back, the provider it came through, and the
// day the loss was recorded on, where the business is, as YYYY-MM-DD.
type lostDisputeResponse struct {
	Number   string           `json:"number"`
	Customer customerResponse `json:"customer"`
	Currency string           `json:"currency"`
	Amount   int64            `json:"amount"`
	Provider string           `json:"provider"`
	LostOn   string           `json:"lost_on"`
}

// disputeNoteResponse is what a dispute's end told staff to look into: its
// kind (payments.NoteReversed and the rest), the payment's number and whose
// it is, the amount the kind says (payments.DisputeNote), in currency, the
// provider it came through, and when the provider told of it.
type disputeNoteResponse struct {
	Kind     string           `json:"kind"`
	Number   string           `json:"number"`
	Customer customerResponse `json:"customer"`
	Currency string           `json:"currency"`
	Amount   int64            `json:"amount"`
	Provider string           `json:"provider"`
	At       time.Time        `json:"at"`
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

// failingResponse is an invoice autopay could not charge: its number, whose
// it is, what is still owed of it, how many tries the bank declined, and
// where autopay is with it, "retrying", with the day of its next try, "" when
// none is left, or "kept_due" or "uncollectible" after the last try, or
// "kept_due" after one whose bank wanted the customer to approve it; paused
// is whether autopay is paused for the customer now.
type failingResponse struct {
	Number   string           `json:"number"`
	Customer customerResponse `json:"customer"`
	Currency string           `json:"currency"`
	Amount   int64            `json:"amount"`
	State    string           `json:"state"`
	Tries    int              `json:"tries"`
	Next     string           `json:"next"`
	Paused   bool             `json:"paused"`
}

func toResponse(l utils.Locale, h home.Home) homeResponse {
	s, f := h.Setup, h.Figures
	out := homeResponse{
		BusinessName: h.BusinessName, Currency: h.Currency, TimeZone: h.TimeZone,
		Setup: setupResponse{
			Business: s.Business, Payments: s.Payments, Cards: s.Cards, Provider: s.Provider, Live: s.Live,
			Keys: s.Keys, PayPal: s.PayPal, PayPalLive: s.PayPalLive,
			Mail: s.Mail, From: s.From, Tested: s.Tested, Team: s.Team, Customers: s.Customers,
		},
		Today: h.Today, Billed: h.Billed,
		Figures: figuresResponse{
			Outstanding: sumResponse(f.Outstanding), Overdue: sumResponse(f.Overdue), OldestDays: f.OldestDays,
			Collected: sumResponse(f.Collected), ByMonth: f.ByMonth[:], CollectedByMonth: f.CollectedByMonth[:],
			Aging: make([]sumResponse, 0, len(f.Aging)), Others: make([]otherResponse, 0, len(f.Others)),
			Recurring: recurringResponse{
				Monthly: f.Recurring.Monthly, Active: f.Recurring.Active, Autopay: f.Recurring.Autopay,
				Others: amounts(f.Recurring.Others),
			},
		},
		Runs: make([]dayResponse, 0, len(h.Runs)),
		Attention: attentionResponse{
			Overdue:          make([]farOverdueResponse, 0, len(h.Attention.Overdue)),
			MoreOverdue:      h.Attention.MoreOverdue,
			LateFees:         make([]lateFeeResponse, 0, len(h.Attention.LateFees)),
			MoreLateFees:     h.Attention.MoreLateFees,
			NotSent:          make([]notSentResponse, 0, len(h.Attention.NotSent)),
			Disputed:         make([]disputedResponse, 0, len(h.Attention.Disputed)),
			MoreDisputed:     h.Attention.MoreDisputed,
			LostDisputes:     make([]lostDisputeResponse, 0, len(h.Attention.LostDisputes)),
			MoreLostDisputes: h.Attention.MoreLostDisputes,
			DisputeNotes:     make([]disputeNoteResponse, 0, len(h.Attention.DisputeNotes)),
			MoreDisputeNotes: h.Attention.MoreDisputeNotes,
			Cancelled:        make([]cancelledResponse, 0, len(h.Attention.Cancelled)),
			MoreCancelled:    h.Attention.MoreCancelled,
			Clearing:         make([]clearingResponse, 0, len(h.Attention.Clearing)),
			MoreClearing:     h.Attention.MoreClearing,
			Autopay:          make([]failingResponse, 0, len(h.Attention.Autopay)),
			MoreAutopay:      h.Attention.MoreAutopay,
		},
	}
	for _, d := range h.Runs {
		out.Runs = append(out.Runs, dayResponse{On: d.On, Count: d.Count, Amounts: amounts(d.Amounts), Charged: d.Charged})
	}
	for _, e := range h.Attention.Cancelled {
		sub := e.Subscription
		row := cancelledResponse{
			Subscription: cancelledSubscriptionResponse{
				ID: sub.ID, Name: sub.Name, Currency: sub.Currency, Amount: sub.Amount, EveryCount: sub.EveryCount,
				EveryUnit: sub.EveryUnit, OnDay: sub.OnDay,
			},
			Customer: customerResponse{Slug: e.Customer.Slug, Name: e.Customer.Name},
		}
		if sub.CancelEndsOn != nil {
			row.EndsOn = *sub.CancelEndsOn
		}
		if e.Owed != nil {
			row.Owed = &owedResponse{Number: e.Owed.Number, RunOn: e.Owed.RunOn}
		}
		out.Attention.Cancelled = append(out.Attention.Cancelled, row)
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
	for _, f := range h.Attention.LateFees {
		out.Attention.LateFees = append(out.Attention.LateFees, lateFeeResponse{
			Number: f.Number, Customer: customerResponse{Slug: f.Slug, Name: f.Customer},
			Currency: f.Currency, Amount: f.Total, AddedOn: f.AddedOn, Days: f.Days,
		})
	}
	for _, n := range h.Attention.NotSent {
		out.Attention.NotSent = append(out.Attention.NotSent, notSentResponse{
			InvoiceID: n.InvoiceID, Customer: customerResponse{Slug: n.Slug, Name: n.Customer},
			Problem: apierr.Retold(l, n.Problem), FailedAt: n.FailedAt.UTC(),
		})
	}
	for _, d := range h.Attention.Disputed {
		out.Attention.Disputed = append(out.Attention.Disputed, disputedResponse{
			Number: d.Number, Customer: customerResponse{Slug: d.Slug, Name: d.Customer},
			Currency: d.Currency, Amount: d.Amount, Provider: d.Provider, DisputedAt: d.DisputedAt.UTC(),
		})
	}
	for _, d := range h.Attention.LostDisputes {
		out.Attention.LostDisputes = append(out.Attention.LostDisputes, lostDisputeResponse{
			Number: d.Number, Customer: customerResponse{Slug: d.Slug, Name: d.Customer},
			Currency: d.Currency, Amount: d.Amount, Provider: d.Provider, LostOn: d.LostOn,
		})
	}
	for _, n := range h.Attention.DisputeNotes {
		out.Attention.DisputeNotes = append(out.Attention.DisputeNotes, disputeNoteResponse{
			Kind: n.Kind, Number: n.Number, Customer: customerResponse{Slug: n.Slug, Name: n.Customer},
			Currency: n.Currency, Amount: n.Amount, Provider: n.Provider, At: n.At.UTC(),
		})
	}
	for _, c := range h.Attention.Clearing {
		out.Attention.Clearing = append(out.Attention.Clearing, clearingResponse{
			Number: c.Number, Customer: customerResponse{Slug: c.Slug, Name: c.Customer},
			Currency: c.Currency, Amount: c.Amount, Bank: c.Bank, Last4: c.Last4, StartedOn: c.StartedOn,
		})
	}
	for _, f := range h.Attention.Autopay {
		out.Attention.Autopay = append(out.Attention.Autopay, failingResponse{
			Number: f.Number, Customer: customerResponse{Slug: f.Slug, Name: f.Customer},
			Currency: f.Currency, Amount: f.Amount, State: f.State, Tries: f.Tries, Next: f.Next, Paused: f.Paused,
		})
	}
	return out
}

// amounts are sums in their currencies, as the page reads them; empty, not
// null, when there are none.
func amounts(sums []subscriptions.Sum) []amountResponse {
	out := make([]amountResponse, 0, len(sums))
	for _, s := range sums {
		out = append(out, amountResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
}
