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

// Package subscriptions is admin's Subscriptions: the list, with its tabs and
// figures; a subscription's page; and the editor a subscription is made and
// changed in, which works out what it bills and its next runs as it is typed.
//
// A subscription is addressed by its ID (/admin/subscriptions/12): it has no
// number of its own, as the invoices it makes have theirs.
package subscriptions

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
)

// Handler serves the subscriptions.
type Handler struct {
	subscriptions *subsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *subsvc.Service) *Handler {
	return &Handler{subscriptions: s}
}

// shownRuns is how many runs to come the editor and a subscription's page
// show: the next three, as drawn.
const shownRuns = 3

// historyLimit is how much of a subscription's history its page shows, the
// latest first; the rest is on Activity.
const historyLimit = 50

// issuedShown is how many of the invoices a subscription issued its page
// lists, the newest, as drawn; the rest are on the customer's invoices.
const issuedShown = 6

// subscriptionRequest is the editor, every field each time it is sent: a
// field left out is emptied. The field names are those a refusal names in
// its details (lines.2.unit_price for the third line's price), for the
// editor to say what is wrong under the field.
type subscriptionRequest struct {
	// Customer is the slug of who it bills.
	Customer string        `json:"customer"`
	Name     string        `json:"name"`
	Lines    []lineRequest `json:"lines"`
	// EveryCount and EveryUnit are how often it runs: every so many days,
	// weeks, months or years. OnDay is the day of the month it runs on, for
	// months and years.
	EveryCount int    `json:"every_count"`
	EveryUnit  string `json:"every_unit"`
	OnDay      int    `json:"on_day"`
	// StartsOn is the day of its first run, as 2026-12-31.
	StartsOn  string `json:"starts_on"`
	TermsDays int    `json:"terms_days"`
	// Ends is never, on, with the day in EndsOn, or after, with how many
	// invoices in EndsAfter.
	Ends       string `json:"ends"`
	EndsOn     string `json:"ends_on"`
	EndsAfter  int    `json:"ends_after"`
	SendItself bool   `json:"send_itself"`
	// ChargeItself has autopay charge each invoice, which it may only
	// while the customer's autopay is on: true while it is off is refused
	// as 409 autopay_off.
	ChargeItself bool `json:"charge_itself"`
	// Note is printed under the lines of each invoice it makes, as an
	// invoice's note to the customer.
	Note string `json:"note"`
	// Made is, for working out only, how many invoices the subscription
	// has made, which an end after so many counts down from.
	Made int `json:"made"`
}

// lineRequest is a line as the editor sends it: as an invoice's, with the
// ID of the subscription's line it was as the editor opened it, 0 or left
// out for a line added, so that a line kept keeps what the editor does not
// show of it.
type lineRequest struct {
	sheet.LineRequest
	ID uint64 `json:"id"`
}

func (r subscriptionRequest) input() subsvc.Input {
	lines, kept := make([]sheet.LineRequest, 0, len(r.Lines)), make([]uint64, 0, len(r.Lines))
	for _, l := range r.Lines {
		lines, kept = append(lines, l.LineRequest), append(kept, l.ID)
	}
	return subsvc.Input{
		Customer: r.Customer, Name: r.Name, Lines: sheet.Inputs(lines), Kept: kept,
		EveryCount: r.EveryCount, EveryUnit: r.EveryUnit, OnDay: r.OnDay, StartsOn: r.StartsOn, TermsDays: r.TermsDays,
		Ends: r.Ends, EndsOnDay: r.EndsOn, EndsAfterRuns: r.EndsAfter, SendItself: r.SendItself,
		ChargeItself: r.ChargeItself, Note: r.Note, Made: r.Made,
	}
}

// customerResponse is who a subscription bills, by the slug their page is
// at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// runResponse is a run to come: the day it makes its invoice, and the day
// that invoice is due.
type runResponse struct {
	On    string `json:"on"`
	DueOn string `json:"due_on"`
}

// billingResponse is a run to come as a subscription's page shows it: as
// runResponse, with what its invoice bills before tax, and of that what
// lines billed once bring, a quote's setup billed with it.
type billingResponse struct {
	runResponse
	Amount int64 `json:"amount"`
	Once   int64 `json:"once"`
}

func billingsOf(runs []subsvc.Billing) []billingResponse {
	out := make([]billingResponse, 0, len(runs))
	for _, r := range runs {
		out = append(out, billingResponse{
			runResponse: runResponse{On: r.On, DueOn: r.DueOn}, Amount: r.Amount, Once: r.Once,
		})
	}
	return out
}

func runsOf(runs []subsvc.Run) []runResponse {
	out := make([]runResponse, 0, len(runs))
	for _, r := range runs {
		out = append(out, runResponse{On: r.On, DueOn: r.DueOn})
	}
	return out
}

// chargesResponse is how autopay pays a subscription's invoices: the
// customer's autopay, on or paused waiting for another method (status); the
// saved card or bank account it charges, null while it is paused; and the day
// it charges each invoice (issued or due), with whether Settings › Autopay
// fixes that day for everyone (fixed) rather than the customer choosing it.
type chargesResponse struct {
	Status   string                 `json:"status"`
	Method   *chargedMethodResponse `json:"method"`
	ChargeOn string                 `json:"charge_on"`
	Fixed    bool                   `json:"fixed"`
}

// chargedMethodResponse is the saved card or bank account autopay charges, as
// a page names it: the way it pays (card or bank_account), the card's brand
// or the account's bank, "" when the payment provider did not say, and the
// last four digits.
type chargedMethodResponse struct {
	Method string `json:"method"`
	Brand  string `json:"brand"`
	Bank   string `json:"bank"`
	Last4  string `json:"last4"`
}

// chargesOf is ch as a page is sent it, null while the invoices are emailed
// to pay.
func chargesOf(ch *subsvc.Charges) *chargesResponse {
	if ch == nil {
		return nil
	}
	out := &chargesResponse{Status: ch.Status, ChargeOn: ch.ChargeOn, Fixed: ch.Fixed}
	if m := ch.Method; m != nil {
		out.Method = &chargedMethodResponse{Method: m.Kind, Brand: m.CardBrand, Bank: m.BankName, Last4: m.Last4}
	}
	return out
}

// subscriptionResponse is a subscription as the editor opens it and its page
// shows it. Amounts are in minor units of Currency, the customer's: Amount
// is what each invoice bills before tax, which each invoice works out from
// the customer's rates on the day it is made, and Monthly is its share of
// monthly recurring. NextRunOn is null once it runs no more, and Next is its
// next three runs from it. Ends is never, on or after, with EndsOn or
// EndsAfter, and Runs is how many invoices it has made, which an end after so
// many counts down from. A paused one has the day it runs again from in
// PausedUntil, and who paused it in PausedBy; its Next are from that day.
// ChargeItself is whether it is set to charge itself, and Charges how
// autopay pays its invoices, null while they are emailed to pay; Autopay is
// its customer's autopay (on, paused or off), which says why. Today is the
// business's day, which the page counts the days to a run from. Cancelled
// is its cancellation by its customer, null unless they cancelled it: kept
// once it ends, which says why it did. Note is printed under the lines of
// each invoice it makes.
type subscriptionResponse struct {
	ID           uint64             `json:"id"`
	Status       string             `json:"status"`
	Customer     customerResponse   `json:"customer"`
	Name         string             `json:"name"`
	Currency     string             `json:"currency"`
	EveryCount   int                `json:"every_count"`
	EveryUnit    string             `json:"every_unit"`
	OnDay        int                `json:"on_day"`
	StartsOn     string             `json:"starts_on"`
	NextRunOn    *string            `json:"next_run_on"`
	Ends         string             `json:"ends"`
	EndsOn       *string            `json:"ends_on"`
	EndsAfter    *int               `json:"ends_after"`
	TermsDays    int                `json:"terms_days"`
	SendItself   bool               `json:"send_itself"`
	ChargeItself bool               `json:"charge_itself"`
	Note         string             `json:"note"`
	Charges      *chargesResponse   `json:"charges"`
	Autopay      string             `json:"autopay"`
	Lines        []lineResponse     `json:"lines"`
	Amount       int64              `json:"amount"`
	Monthly      int64              `json:"monthly"`
	Next         []billingResponse  `json:"next"`
	Runs         int                `json:"runs"`
	PausedUntil  *string            `json:"paused_until"`
	PausedBy     string             `json:"paused_by"`
	Cancelled    *cancelledResponse `json:"cancelled"`
	Today        string             `json:"today"`
	CreatedBy    string             `json:"created_by"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
}

// cancelledResponse is a subscription's cancellation by its customer in the
// portal: when, by whom, why in their words (empty when they gave no
// reason), and the day it runs to, after which it ends.
type cancelledResponse struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Reason string    `json:"reason"`
	EndsOn string    `json:"ends_on"`
}

// cancelledOf is sub's cancellation, nil unless its customer cancelled it.
func cancelledOf(sub models.Subscription) *cancelledResponse {
	if sub.CancelledAt == nil || sub.CancelEndsOn == nil {
		return nil
	}
	return &cancelledResponse{
		At: *sub.CancelledAt, By: sub.CancelledBy, Reason: sub.CancelReason, EndsOn: *sub.CancelEndsOn,
	}
}

// autopayOf is customer c's autopay, as a subscription's page says why it
// charges itself or not: on, paused, or off for anything else.
func autopayOf(c models.Customer) string {
	if c.AutopayCharges() {
		return c.Autopay
	}
	return models.AutopayOff
}

// endsOf is how sub ends, as the editor's Ends offers it.
func endsOf(sub models.Subscription) string {
	switch {
	case sub.EndsOn != nil:
		return subsvc.EndsOn
	case sub.EndsAfter != nil:
		return subsvc.EndsAfter
	default:
		return subsvc.EndsNever
	}
}

// newSubscriptionResponse is one as the editor and its page have it, on
// today, the business's day.
func newSubscriptionResponse(one *subsvc.One, today string) subscriptionResponse {
	sub := one.Subscription
	return subscriptionResponse{
		ID: sub.ID, Status: sub.Status, Customer: customerResponse{Slug: one.Customer.Slug, Name: one.Customer.Name},
		Name: sub.Name, Currency: sub.Currency, EveryCount: sub.EveryCount, EveryUnit: sub.EveryUnit, OnDay: sub.OnDay,
		StartsOn: sub.StartsOn, NextRunOn: sub.NextRunOn, Ends: endsOf(sub), EndsOn: sub.EndsOn, EndsAfter: sub.EndsAfter,
		TermsDays: sub.TermsDays, SendItself: sub.SendItself, ChargeItself: sub.ChargeItself, Note: sub.Note,
		Charges: chargesOf(one.Charges), Autopay: autopayOf(one.Customer), Lines: linesOf(one), Amount: sub.Amount,
		Monthly: sub.Monthly, Next: billingsOf(subsvc.Bills(subsvc.Next(sub, shownRuns), one.Lines)), Runs: sub.Runs,
		PausedUntil: sub.PausedUntil, PausedBy: sub.PausedBy, Cancelled: cancelledOf(sub), Today: today,
		CreatedBy: sub.CreatedBy, CreatedAt: sub.CreatedAt, UpdatedAt: sub.UpdatedAt,
	}
}

// lineResponse is a line of a subscription as the editor's are, with its ID,
// which the editor sends back with it when it is saved, and the day of the
// first run that bills it, null for one billed from the next.
type lineResponse struct {
	sheet.Line
	ID       uint64  `json:"id"`
	StartsOn *string `json:"starts_on"`
}

// linesOf are one's lines billed at each run, as the editor's are, each
// naming the product it was filled in from by its slug. Those billed once
// are the runs' to bill, not the editor's to change.
func linesOf(one *subsvc.One) []lineResponse {
	out := make([]lineResponse, 0, len(one.Lines))
	for _, l := range subsvc.Recurring(one.Lines) {
		product := ""
		if l.ProductID != nil {
			product = one.Products[*l.ProductID]
		}
		out = append(out, lineResponse{ID: l.ID, StartsOn: l.StartsOn, Line: sheet.Line{
			Kind: l.Kind, Product: product, Description: l.Description, Details: l.Details, Quantity: l.Quantity,
			UnitPrice: l.UnitPrice, Taxable: l.Taxable, DiscountPercent: l.DiscountPercent,
			DiscountAmount: l.DiscountAmount, Amount: l.Amount,
		}})
	}
	return out
}

// pageResponse is a subscription as its page shows it: the subscription;
// why its next run waits, if it does (archived, currency), or empty; the day
// a skip would move its next run to, null when that run cannot be skipped
// (it is not active, or the run is its last); the newest invoices its runs
// made, the latest first, and this year's count and total, in its currency;
// and its history, the latest first. One its customer cancelled has the
// invoice it leaves owed in Owed, null when each is paid, and in Told the
// emails that told the customer and staff of it, the customer's first.
type pageResponse struct {
	subscriptionResponse
	Waits    string            `json:"waits"`
	SkipTo   *string           `json:"skip_to"`
	Invoices []issuedResponse  `json:"invoices"`
	ThisYear yearResponse      `json:"this_year"`
	History  []historyResponse `json:"history"`
	Owed     *owedResponse     `json:"owed"`
	Told     []toldResponse    `json:"told"`
	// Retrying is the invoice autopay is retrying for the subscription,
	// null while it is retrying none.
	Retrying *retryingResponse `json:"retrying"`
	// Made is the approval of the quote that made it, null for one made
	// otherwise.
	Made *madeResponse `json:"made"`
}

// madeResponse is the approval of a quote that made a subscription: the
// quote's number, who said yes, and the day they said it.
type madeResponse struct {
	Number string `json:"number"`
	By     string `json:"by"`
	On     string `json:"on"`
}

// owedResponse is the invoice a cancelled subscription leaves owed: its
// number, what is left to pay of it, and the day it is due.
type owedResponse struct {
	Number  string `json:"number"`
	Payable int64  `json:"payable"`
	DueOn   string `json:"due_on"`
}

// toldResponse is an email that told of a cancellation, as the page lists
// it: to staff or to the customer, the address it went to, its subject,
// where it stands (queued, sent or failed), and when it was sent, or queued
// while it waits, each leading to the email.
type toldResponse struct {
	ID      uint64    `json:"id"`
	Staff   bool      `json:"staff"`
	To      string    `json:"to"`
	Subject string    `json:"subject"`
	Status  string    `json:"status"`
	At      time.Time `json:"at"`
}

func toldOf(emails []models.Email) []toldResponse {
	out := make([]toldResponse, 0, len(emails))
	for _, e := range emails {
		at := e.CreatedAt
		if e.SentAt != nil {
			at = *e.SentAt
		}
		out = append(out, toldResponse{
			ID: e.ID, Staff: subsvc.ToldStaff(e), To: e.ToAddress, Subject: e.Subject, Status: e.Status, At: at,
		})
	}
	return out
}

// page answers with the subscription with id as its page shows it, which is
// how a subscription is read, and how an action on one answers: with the
// page as the action left it.
func (h *Handler) page(c *gin.Context, id uint64) {
	ctx := c.Request.Context()
	one, err := h.subscriptions.Get(ctx, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	history, err := h.subscriptions.History(ctx, one.Subscription, historyLimit)
	if err != nil {
		response.Fail(c, err)
		return
	}
	issued, err := h.subscriptions.Issued(ctx, one.Subscription, issuedShown)
	if err != nil {
		response.Fail(c, err)
		return
	}
	retrying, err := h.subscriptions.RetryingOf(ctx, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	made, err := h.subscriptions.MadeBy(ctx, one.Subscription)
	if err != nil {
		response.Fail(c, err)
		return
	}
	today := h.subscriptions.Today()
	var skipTo *string
	if to, ok := subsvc.SkipTo(one.Subscription); ok {
		skipTo = &to
	}
	out := pageResponse{
		subscriptionResponse: newSubscriptionResponse(one, today),
		Waits:                subsvc.Waits(one),
		SkipTo:               skipTo,
		Invoices:             issuedOf(issued, today),
		ThisYear:             yearResponse{Count: issued.Count, Total: issued.Total},
		History:              historyOf(history),
		Told:                 []toldResponse{},
		Retrying:             retryingOf(retrying),
	}
	if made != nil {
		out.Made = &madeResponse{Number: made.Number, By: made.By, On: made.On}
	}
	if one.Subscription.CancelledAt != nil {
		cancellation, err := h.subscriptions.Cancellation(ctx, one.Subscription)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if o := cancellation.Owed; o != nil {
			out.Owed = &owedResponse{Number: o.Number, Payable: o.Payable, DueOn: o.DueOn}
		}
		out.Told = toldOf(cancellation.Told)
	}
	response.OK(c, out)
}

// pauseRequest is the day a pause lasts until, as 2006-01-02: the day the
// subscription runs again from.
type pauseRequest struct {
	Until string `json:"until"`
}

// skipRequest is a skip: whether to email the customer that the run's month
// is skipped, and why it is, kept on its history and never said to them.
type skipRequest struct {
	Email bool   `json:"email"`
	Why   string `json:"why"`
}

// endRequest is an end: when (now, after_next or on, with the last day it
// may run on in On) and whether to email the customer.
// keepRequest is how the customer asked staff to keep their cancelled
// subscription going ("By phone"), which the trail keeps.
type keepRequest struct {
	How string `json:"how"`
}

type endRequest struct {
	When  string `json:"when"`
	On    string `json:"on"`
	Email bool   `json:"email"`
}

// issuedResponse is an invoice a run made, as the page lists it: its number,
// null for a draft kept for staff to send; its standing today (draft, due,
// overdue, paid or void); the run's day, whose month it bills; when it was
// issued, made and sent; and what it came to and what of it is paid, and when
// it was paid in full, empty until it is, with the payment that paid it.
// Autopay is where autopay is with it (models.Invoice.AutopayState), and
// NextTry the day of its next try while autopay is retrying it, "" when there
// is none.
type issuedResponse struct {
	ID         uint64            `json:"id"`
	Number     *string           `json:"number"`
	Standing   string            `json:"standing"`
	RunOn      string            `json:"run_on"`
	IssuedOn   string            `json:"issued_on"`
	Total      int64             `json:"total"`
	AmountPaid int64             `json:"amount_paid"`
	PaidOn     string            `json:"paid_on"`
	PaidWith   *paidWithResponse `json:"paid_with"`
	CreatedAt  time.Time         `json:"created_at"`
	SentAt     *time.Time        `json:"sent_at"`
	Autopay    string            `json:"autopay"`
	NextTry    string            `json:"next_try"`
}

// paidWithResponse is how a paid invoice was paid, as a list says it: the
// payment's method and what staff wrote with it, the card or the bank account
// it was paid online with, or the customer's account credit; whether autopay
// charged it, and what it charged, the processing fee with it, which the
// history says of its run ("Ran: INV-2026-0395, charged $978.50"), 0 for a
// payment autopay did not make; and the moment it paid the invoice, at which
// the history tells of it ("INV-2026-0382 paid with PayPal").
type paidWithResponse struct {
	Method    string    `json:"method"`
	Reference string    `json:"reference"`
	Card      string    `json:"card"`
	Bank      string    `json:"bank"`
	Last4     string    `json:"last4"`
	Credit    bool      `json:"credit"`
	Autopay   bool      `json:"autopay"`
	Charged   int64     `json:"charged"`
	PaidAt    time.Time `json:"paid_at"`
}

// yearResponse is how many invoices a subscription issued this year, and
// what they came to.
type yearResponse struct {
	Count int64 `json:"count"`
	Total int64 `json:"total"`
}

func issuedOf(issued subsvc.Issued, today string) []issuedResponse {
	out := make([]issuedResponse, 0, len(issued.Latest))
	for _, inv := range issued.Latest {
		runOn := ""
		if inv.RunOn != nil {
			runOn = *inv.RunOn
		}
		r := issuedResponse{
			ID: inv.ID, Number: inv.Number, Standing: inv.Standing(today), RunOn: runOn, IssuedOn: inv.IssuedOn,
			Total: inv.Total, AmountPaid: inv.AmountPaid, PaidOn: inv.PaidOn, CreatedAt: inv.CreatedAt,
			SentAt: inv.SentAt, Autopay: inv.AutopayState, NextTry: issued.NextTries[inv.ID],
		}
		if p, ok := issued.PaidWith[inv.ID]; ok {
			r.PaidWith = &paidWithResponse{
				Method: p.Payment.Method, Reference: p.Payment.Reference, Card: p.Payment.CardBrand,
				Bank: p.Payment.BankName, Last4: p.Payment.Last4, Credit: p.Credit, Autopay: p.Payment.Autopay,
				PaidAt: p.At(),
			}
			if p.Payment.Autopay {
				r.PaidWith.Charged = p.Payment.Gross()
			}
		}
		out = append(out, r)
	}
	return out
}

// historyResponse is one thing that happened to a subscription, as its
// History card says it: who did what, and when. Details are what the
// action's words need, by the names the action gave them.
type historyResponse struct {
	OccurredAt time.Time       `json:"occurred_at"`
	ActorKind  string          `json:"actor_kind"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	Details    json.RawMessage `json:"details"`
}

func historyOf(entries []models.Activity) []historyResponse {
	out := make([]historyResponse, 0, len(entries))
	for _, a := range entries {
		// The details are written as a JSON object (services/audit), and
		// sent as they are; an entry whose details are not one has none to
		// give.
		details := json.RawMessage(a.Details)
		if !json.Valid(details) {
			details = json.RawMessage("{}")
		}
		out = append(out, historyResponse{
			OccurredAt: a.OccurredAt, ActorKind: a.ActorKind, ActorName: a.ActorName, Action: a.Action, Details: details,
		})
	}
	return out
}

// workedResponse is the editor as it stands, worked out without saving it:
// what each line comes to, a discount's below zero; what each invoice bills
// before tax; and the next three runs of a subscription starting on the day
// typed.
type workedResponse struct {
	Lines  []int64       `json:"lines"`
	Amount int64         `json:"amount"`
	Next   []runResponse `json:"next"`
}

// listedResponse is a subscription as the list shows it: who it bills, what
// for and how often, what each invoice bills before tax and its share of
// monthly recurring, its next run (for a paused one, the run it resumes
// with, as its page says), null once it runs no more, whether each invoice
// is emailed on the day, as a customer's page says, how autopay pays them,
// null while they are emailed to pay, its cancellation by its customer,
// null unless they cancelled it, how many invoices it issued this year, as a
// customer's page says, and the invoice autopay is retrying for it, null
// while it is retrying none.
type listedResponse struct {
	ID         uint64             `json:"id"`
	Status     string             `json:"status"`
	Customer   customerResponse   `json:"customer"`
	Name       string             `json:"name"`
	Currency   string             `json:"currency"`
	EveryCount int                `json:"every_count"`
	EveryUnit  string             `json:"every_unit"`
	OnDay      int                `json:"on_day"`
	NextRunOn  *string            `json:"next_run_on"`
	EndsOn     *string            `json:"ends_on"`
	Amount     int64              `json:"amount"`
	Monthly    int64              `json:"monthly"`
	SendItself bool               `json:"send_itself"`
	Charges    *chargesResponse   `json:"charges"`
	Cancelled  *cancelledResponse `json:"cancelled"`
	ThisYear   int64              `json:"this_year"`
	Retrying   *retryingResponse  `json:"retrying"`
}

func newListedResponse(l *subsvc.Listed) listedResponse {
	sub := l.Subscription
	return listedResponse{
		ID: sub.ID, Status: sub.Status, Customer: customerResponse{Slug: l.Customer.Slug, Name: l.Customer.Name},
		Name: sub.Name, Currency: sub.Currency, EveryCount: sub.EveryCount, EveryUnit: sub.EveryUnit, OnDay: sub.OnDay,
		NextRunOn: subsvc.NextOn(sub), EndsOn: sub.EndsOn, Amount: sub.Amount, Monthly: sub.Monthly,
		SendItself: sub.SendItself, Charges: chargesOf(l.Charges), Cancelled: cancelledOf(sub),
		ThisYear: l.ThisYear,
		Retrying: retryingOf(l.Retrying),
	}
}

// subscriptionsResponse is a page of subscriptions, with what the page needs
// beside them: how many each tab holds with the same customer and search;
// the figures, whatever the filters; and Today, the business's day, which a
// run is counted to.
type subscriptionsResponse struct {
	response.Page[listedResponse]
	Counts  countsResponse  `json:"counts"`
	Figures figuresResponse `json:"figures"`
	Today   string          `json:"today"`
}

type countsResponse struct {
	All       int64 `json:"all"`
	Active    int64 `json:"active"`
	Scheduled int64 `json:"scheduled"`
	Paused    int64 `json:"paused"`
	Ended     int64 `json:"ended"`
	Cancelled int64 `json:"cancelled"`
	Failing   int64 `json:"failing"`
}

// figuresResponse is what the list's figures say: monthly recurring in the
// business's currency, from how many active subscriptions in any currency,
// and in each other currency apart, never converted; the part of it autopay
// is set to collect, from how many of them, in the same way; how many of the
// active ones their customers cancelled, and the soonest day one of them runs
// to, null while none is cancelled; and the next day any subscription runs,
// null while none is to.
type figuresResponse struct {
	Currency       string           `json:"currency"`
	Monthly        int64            `json:"monthly"`
	Active         int64            `json:"active"`
	Others         []sumResponse    `json:"others"`
	AutopayCount   int64            `json:"autopay_count"`
	AutopayMonthly int64            `json:"autopay_monthly"`
	AutopayOthers  []sumResponse    `json:"autopay_others"`
	Cancelled      int64            `json:"cancelled"`
	CancelledEnds  *string          `json:"cancelled_ends"`
	Next           *nextRunResponse `json:"next"`
	Failing        int              `json:"failing"`
	Soonest        *soonestResponse `json:"soonest"`
}

// sumResponse is an amount in a currency, in its minor units.
type sumResponse struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// nextRunResponse is the next day subscriptions run: how many run that day,
// and what their invoices bill before tax, in each currency, the business's
// first.
type nextRunResponse struct {
	On      string        `json:"on"`
	Count   int64         `json:"count"`
	Amounts []sumResponse `json:"amounts"`
}

func sumsOf(sums []subsvc.Sum) []sumResponse {
	out := make([]sumResponse, 0, len(sums))
	for _, s := range sums {
		out = append(out, sumResponse{Currency: s.Currency, Amount: s.Amount})
	}
	return out
}

func newFiguresResponse(f subsvc.Figures) figuresResponse {
	out := figuresResponse{
		Currency: f.Currency, Monthly: f.Monthly, Active: f.Active, Others: sumsOf(f.Others),
		AutopayCount: f.AutopayCount, AutopayMonthly: f.AutopayMonthly, AutopayOthers: sumsOf(f.AutopayOthers),
		Cancelled: f.Cancelled, CancelledEnds: f.CancelledEnds,
	}
	if f.Next != nil {
		out.Next = &nextRunResponse{On: f.Next.On, Count: f.Next.Count, Amounts: sumsOf(f.Next.Amounts)}
	}
	out.Failing = f.Failing
	if r := retryingOf(f.Soonest); r != nil {
		out.Soonest = &soonestResponse{Customer: f.SoonestCustomer, retryingResponse: *r}
	}
	return out
}

// retryingResponse is an invoice a subscription made that autopay is
// retrying: its number and the day it was issued, how many of autopay's
// tries the bank declined, the day of the next try, and the day of the try
// after that, "" when the next is the last.
type retryingResponse struct {
	Invoice  string `json:"invoice"`
	IssuedOn string `json:"issued_on"`
	Tries    int    `json:"tries"`
	Next     string `json:"next"`
	Then     string `json:"then"`
}

func retryingOf(r *subsvc.Retrying) *retryingResponse {
	if r == nil {
		return nil
	}
	return &retryingResponse{Invoice: r.Invoice, IssuedOn: r.IssuedOn, Tries: r.Tries, Next: r.Next, Then: r.Then}
}

// soonestResponse is the subscription autopay is failing for that it tries
// next, as the Failing figure names it: whose it is, and the invoice tried.
type soonestResponse struct {
	Customer string `json:"customer"`
	retryingResponse
}

// failingResponse is how many subscriptions autopay is failing for, which
// admin's rail counts beside Subscriptions.
type failingResponse struct {
	Count int `json:"count"`
}
