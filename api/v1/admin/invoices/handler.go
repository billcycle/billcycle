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

// Package invoices is admin's Invoices: the list of every invoice; the
// editor a draft is written in, its totals worked out by the server as it is
// typed, so that what the editor shows is what will be kept, to the cent;
// sending a draft; and a sent invoice's page, where it is sent again, its
// link copied, and voided.
//
// A draft is addressed by its ID (/admin/invoices/drafts/12): it has no
// number until it is sent. A sent invoice is addressed by its number
// (/admin/invoices/INV-2026-0001), which never holds a slash: a number is
// part of its PDF's name, so Settings refuses a form with one.
package invoices

import (
	"context"
	"encoding/json"
	"time"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/customfields"
	invsvc "github.com/billcycle/billcycle/services/invoices"
	projsvc "github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the invoices.
type Handler struct {
	invoices *invsvc.Service
	counters *counters.Service
	logos    sheet.Logos
	time     Time
}

// Time puts a project's time not invoiced yet under a draft's lines, as the
// editor's Time from a project does (services/projects).
type Time interface {
	AddTime(ctx context.Context, by audit.Actor, draft uint64, in projsvc.TimeInput) error
}

// NewHandler returns the handler. The counters say which number a draft
// will take when it is sent, logos where the logo an invoice heads with is
// served, and time puts a project's time on a draft.
func NewHandler(inv *invsvc.Service, cnt *counters.Service, logos sheet.Logos, time Time) *Handler {
	return &Handler{invoices: inv, counters: cnt, logos: logos, time: time}
}

// timeRequest is the time chosen on a project to go on a draft, as the
// editor's Time from a project sends it: the project, by its ID, the
// entries, by theirs, and how the lines read, all, task or entry, empty
// being one line for all of it.
type timeRequest struct {
	Project uint64   `json:"project"`
	Entries []uint64 `json:"entries"`
	Lines   string   `json:"lines"`
}

func (r timeRequest) input() projsvc.TimeInput {
	return projsvc.TimeInput{Project: r.Project, Entries: r.Entries, Lines: r.Lines}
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
	// Reminders keeps the invoice in reminders, or leaves it out; left out
	// of the body, a draft's stays as it is and a new one is reminded.
	Reminders *bool `json:"reminders"`
	// Autopay has autopay charge it once sent, as the customer agreed; left
	// out of the body, a draft's stays as it is and a new one is not.
	Autopay *bool `json:"autopay"`
	// LateFees sends it under the late fee's rule, or leaves it out of late
	// fees; left out of the body, a draft's stays as it is and a new one
	// takes them.
	LateFees *bool `json:"late_fees"`
	// WaysOff are the ways to pay it does not take, some of "card",
	// "paypal", "bank_account" and "by_hand", a check or a bank transfer;
	// left out of the body, a draft's stay as they are and a new one takes
	// every way offered. One that is offered stays on.
	WaysOff []string `json:"ways_off"`
	// Parts lets it be paid online in parts while Settings › Payments does;
	// left out of the body, a draft's stays as it is and a new one's may be.
	Parts *bool `json:"parts"`
	// Fields are what the draft holds in the business's own fields on
	// invoices, by variable; a field left out keeps what it holds, and ""
	// or [] empties it.
	Fields customfields.Entered `json:"fields"`
}

func (r invoiceRequest) input() invsvc.Input {
	lines := make([]invsvc.LineInput, 0, len(r.Lines))
	for _, l := range r.Lines {
		in := l.Input()
		in.TimeRef = l.TimeRef
		lines = append(lines, in)
	}
	return invsvc.Input{
		Customer: r.Customer, SendTo: r.SendTo, Title: r.Title, IssuedOn: r.IssuedOn, TermsDays: r.TermsDays,
		DueOn: r.DueOn, Note: r.Note, TermsText: r.TermsText, Lines: lines,
		Reminders: r.Reminders, Autopay: r.Autopay, LateFees: r.LateFees, WaysOff: r.WaysOff, Parts: r.Parts,
		Fields: r.Fields,
	}
}

// lineRequest is one line as the invoice editor sends it: a sheet's line,
// and the reference of the project's time or milestone it bills, sent back
// as the draft gave it, and "" on any other line. A line whose reference
// is left off frees what it billed, as taking the line off does.
type lineRequest struct {
	sheet.LineRequest
	TimeRef string `json:"time_ref"`
}

// draftLine is a line as the editor opens it: a sheet's line, the reference
// of what it bills of a project, for the editor to send back with it, and
// the minutes of time it bills, which its chip says; 0 on a line that bills
// no time.
type draftLine struct {
	sheet.Line
	TimeRef string `json:"time_ref"`
	Minutes int    `json:"minutes"`
}

// workResponse is the project whose work a draft bills: its ID and name, how
// it is billed and at what rate, and the minutes of its time on the draft,
// with who logged them, by name; 0 and none on a draft of a milestone.
type workResponse struct {
	ID       uint64   `json:"id"`
	Name     string   `json:"name"`
	Billing  string   `json:"billing"`
	Rate     int64    `json:"rate"`
	Minutes  int      `json:"minutes"`
	LoggedBy []string `json:"logged_by"`
}

// draftLines are d's lines as the editor opens them.
func draftLines(d *invsvc.Draft) []draftLine {
	out := make([]draftLine, 0, len(d.Lines))
	for i, l := range sheet.Lines(d.Lines, d.Products) {
		ref := d.Lines[i].TimeRef
		out = append(out, draftLine{Line: l, TimeRef: ref, Minutes: d.Time[ref]})
	}
	return out
}

// newWorkResponse is the project whose work d bills, nil for none.
func newWorkResponse(d *invsvc.Draft) *workResponse {
	if d.Project == nil {
		return nil
	}
	out := &workResponse{
		ID: d.Project.ID, Name: d.Project.Name, Billing: d.Project.Billing, Rate: d.Project.Rate,
		LoggedBy: d.LoggedBy,
	}
	for _, minutes := range d.Time {
		out.Minutes += minutes
	}
	return out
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
	Lines        []int64     `json:"lines"`
	Subtotal     int64       `json:"subtotal"`
	Taxes        []sheet.Tax `json:"taxes"`
	TaxTotal     int64       `json:"tax_total"`
	Total        int64       `json:"total"`
	None         string      `json:"none"`
	By           string      `json:"by"`
	IncludingTax bool        `json:"including_tax"`
}

func newWorkedResponse(w invsvc.Worked) workedResponse {
	return workedResponse{
		Lines: w.Lines, Subtotal: w.Subtotal, Taxes: sheet.Worked(w.Taxes), TaxTotal: w.TaxTotal, Total: w.Total,
		None: w.None, By: w.By, IncludingTax: w.IncludingTax,
	}
}

// customerResponse is who an invoice is to, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// draftResponse is a draft as the editor opens it: what it says, its lines
// and its taxes as they were worked out when it was saved, and its totals;
// its scheduled send, null when it has none; whether autopay charges it once
// sent, as ticked; the subscription whose run made it, null for one made by
// hand, whose charging itself puts it on autopay too; and the number of the
// quote holding it, the deposit it asks for, which is opened in its place.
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
	Currency  string            `json:"currency"`
	Note      string            `json:"note"`
	TermsText string            `json:"terms_text"`
	Lines     []draftLine       `json:"lines"`
	Taxes     []sheet.Tax       `json:"taxes"`
	Subtotal  int64             `json:"subtotal"`
	TaxTotal  int64             `json:"tax_total"`
	Total     int64             `json:"total"`
	CreatedBy string            `json:"created_by"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	Schedule  *scheduleResponse `json:"schedule"`
	// Reminders is false for a draft left out of reminders, and LateFees
	// for one left out of late fees.
	Reminders    bool    `json:"reminders"`
	Autopay      bool    `json:"autopay"`
	Subscription *uint64 `json:"subscription"`
	LateFees     bool    `json:"late_fees"`
	// WaysOff are the ways to pay turned off for it, an empty list for none,
	// and Parts is false for one that is paid online all at once.
	WaysOff []string `json:"ways_off"`
	Parts   bool     `json:"parts"`
	// HeldBy is "" for a draft no quote holds.
	HeldBy string `json:"held_by"`
	// Deposit is the deposit it takes off, as it bills the rest of a quote,
	// which Total is less; null when it takes none.
	Deposit *sheet.Deposit `json:"deposit"`
	// Fields are what it holds in the business's own fields on invoices, by
	// variable: text, or for several of a list the list of its choices. A
	// field holding nothing is left out.
	Fields map[string]any `json:"fields"`
	// Project is the project whose time or milestones it bills, which its
	// From project time card names; null for one that bills none.
	Project *workResponse `json:"project"`
}

// scheduleResponse is a draft's scheduled send: when it goes, as a moment and
// as a day and time where the business is (2026-12-09T08:00), as it was
// chosen; who scheduled it, and the addresses its email goes to. A send that
// could not be made says when it found so, FailedAt, and why, in the words
// the send was refused with; both are empty on a send still waiting.
type scheduleResponse struct {
	SendAt      time.Time  `json:"send_at"`
	Local       string     `json:"local"`
	ScheduledBy string     `json:"scheduled_by"`
	To          []string   `json:"to"`
	FailedAt    *time.Time `json:"failed_at"`
	Problem     string     `json:"problem"`
}

func newScheduleResponse(l utils.Locale, send *models.ScheduledSend, local func(time.Time) string) *scheduleResponse {
	if send == nil {
		return nil
	}
	return &scheduleResponse{
		SendAt: send.SendAt, Local: local(send.SendAt), ScheduledBy: send.ScheduledBy, To: send.SendTo,
		FailedAt: send.FailedAt, Problem: apierr.Retold(l, send.Problem),
	}
}

// newDraftResponse is d as the editor opens it, local writing when its send
// goes where the business is.
func newDraftResponse(l utils.Locale, d *invsvc.Draft, local func(time.Time) string) draftResponse {
	inv := d.Invoice
	return draftResponse{
		ID: inv.ID, Status: inv.Status, Customer: customerResponse{Slug: d.Customer.Slug, Name: d.Customer.Name},
		SendTo: inv.SendTo, Title: inv.Title, IssuedOn: inv.IssuedOn, TermsDays: inv.TermsDays, DueOn: inv.DueOn,
		Currency: inv.Currency, Note: inv.Note, TermsText: inv.TermsText, Lines: draftLines(d),
		Taxes: sheet.Taxes(d.Taxes), Subtotal: inv.Subtotal, TaxTotal: inv.TaxTotal, Total: inv.Total,
		CreatedBy: inv.CreatedBy, CreatedAt: inv.CreatedAt, UpdatedAt: inv.UpdatedAt,
		Schedule: newScheduleResponse(l, d.Schedule, local), Reminders: !inv.RemindersOff, Autopay: inv.AutopayAgreed,
		Subscription: inv.SubscriptionID, LateFees: !inv.LateFeesOff, WaysOff: inv.TurnedOff(), Parts: !inv.PartsOff,
		HeldBy:  d.HeldBy,
		Deposit: sheet.NewDeposit(inv, d.DepositNumber), Fields: d.Fields, Project: newWorkResponse(d),
	}
}

// listedResponse is an invoice as the list shows it. Number is empty on a
// draft, which has none until it is sent. Status is where it stands, as the
// tabs name it: draft, due, overdue, paid or void. Schedule is a draft's scheduled
// send, null when it has none.
type listedResponse struct {
	ID       uint64           `json:"id"`
	Number   string           `json:"number"`
	Status   string           `json:"status"`
	Title    string           `json:"title"`
	Customer customerResponse `json:"customer"`
	IssuedOn string           `json:"issued_on"`
	DueOn    string           `json:"due_on"`
	Currency string           `json:"currency"`
	Total    int64            `json:"total"`
	// Balance is what is left to pay, nothing on a draft, a paid or a void
	// invoice; one due that payments have paid some of is part paid.
	Balance int64 `json:"balance"`
	// Clearing is what bank payments still clearing bring it, which the list
	// says under its due day; it stays in Balance until the bank confirms it.
	Clearing  int64             `json:"clearing"`
	UpdatedAt time.Time         `json:"updated_at"`
	Schedule  *scheduleResponse `json:"schedule"`
	// Autopay is where autopay is with it (models.Invoice.AutopayState), ""
	// for one it never charged, which the list marks beside its status.
	Autopay string `json:"autopay"`
	// HeldBy is the number of the quote holding a draft, the deposit it asks
	// for, whose row opens the quote; "" for any other.
	HeldBy string `json:"held_by"`
}

// newListedResponse is l as the list shows it on today to a reader of loc,
// local writing when a send goes where the business is.
func newListedResponse(loc utils.Locale, l *invsvc.Listed, today string, local func(time.Time) string) listedResponse {
	inv := l.Invoice
	number := ""
	if inv.Number != nil {
		number = *inv.Number
	}
	return listedResponse{
		ID: inv.ID, Number: number, Status: inv.Standing(today), Title: inv.Title,
		Customer: customerResponse{Slug: l.Customer.Slug, Name: l.Customer.Name}, IssuedOn: inv.IssuedOn,
		DueOn: inv.DueOn, Currency: inv.Currency, Total: inv.Total, Balance: inv.Balance(), Clearing: inv.AmountClearing,
		UpdatedAt: inv.UpdatedAt, Schedule: newScheduleResponse(loc, l.Schedule, local),
		Autopay: inv.AutopayState, HeldBy: l.HeldBy,
	}
}

// invoicesResponse is a page of invoices, with what the page needs beside
// them: how many each tab holds with the same period, customer and search;
// how many are dated this year, whatever the filters; the customers the
// Customer filter offers, those with invoices; Today, the business's day,
// which each invoice's status was worked out on and an overdue one is late
// by; and Outstanding, what every open invoice comes to in each currency, the
// business's first, whatever the filters.
type invoicesResponse struct {
	response.Page[listedResponse]
	Counts      countsResponse     `json:"counts"`
	Customers   []customerResponse `json:"customers"`
	Today       string             `json:"today"`
	Outstanding []owedResponse     `json:"outstanding"`
}

type countsResponse struct {
	All      int64 `json:"all"`
	Draft    int64 `json:"draft"`
	Due      int64 `json:"due"`
	Overdue  int64 `json:"overdue"`
	Paid     int64 `json:"paid"`
	Void     int64 `json:"void"`
	ThisYear int64 `json:"this_year"`
}

// choicesResponse is what the editor offers and the sheet prints, as the
// settings stand: today, the day a new invoice is dated, and the time zone
// it is the day in, which a send scheduled for later is chosen in; the
// number the next invoice sent takes; the currency a draft is in until it
// has a customer; the terms offered, and those a draft starts with before it
// has a customer; how tax is charged, and whether the sheet shows each
// line's rate; the note on every invoice; who invoices are from; how an
// invoice sent now could be paid online, null while it could not be; the
// customers a draft can be to, those on the lists; and the late fee's rule a
// draft is sent under unless it or its customer is left out, which its terms
// state, null while late fees are off.
type choicesResponse struct {
	Today      string         `json:"today"`
	TimeZone   string         `json:"time_zone"`
	NextNumber string         `json:"next_number"`
	Currency   string         `json:"currency"`
	Terms      []int          `json:"terms"`
	TermsDays  int            `json:"terms_days"`
	TaxBy      string         `json:"tax_by"`
	ShowRates  bool           `json:"show_rates"`
	TaxHeading bool           `json:"tax_heading"`
	Note       string         `json:"note"`
	Business   sheet.Business `json:"business"`
	Paying     *sheet.Paying  `json:"paying"`
	// BankCurrency is the one currency a bank account pays in: the editor's
	// sheet leaves a bank account out of a draft's note on paying in any
	// other, as the server does once it is sent. PayPalRefuses are the
	// currencies PayPal is not offered for, which it leaves PayPal out of
	// likewise.
	BankCurrency  string   `json:"bank_currency"`
	PayPalRefuses []string `json:"paypal_refuses"`
	// Least is the smallest part of an invoice a customer may pay online, in
	// minor units, and 0 while part payments are off, when a draft has none
	// to turn off.
	Least     int64              `json:"least"`
	Customers []customerResponse `json:"customers"`
	LateFee   *sheet.LateFeeRule `json:"late_fee"`
}

// emailRequest is the send window: the addresses the email goes to, its
// subject, its message, paragraphs apart by a blank line, and whether it
// carries the invoice's PDF; left out, it carries it as Settings › Invoices &
// quotes says.
type emailRequest struct {
	To        []string `json:"to"`
	Subject   string   `json:"subject"`
	Message   string   `json:"message"`
	AttachPDF *bool    `json:"attach_pdf"`
}

func (r emailRequest) input() invsvc.SendInput {
	return invsvc.SendInput{To: r.To, Subject: r.Subject, Message: r.Message, AttachPDF: r.AttachPDF}
}

// draftEmailRequest is the send window as it sends a draft: its email, and the
// number the email was written for, the one the window said sending gives. A
// draft that would be given another is refused (number_changed), so that the
// window can write that one in and have the email checked; without a number,
// the email goes as it is written.
type draftEmailRequest struct {
	emailRequest
	Number string `json:"number"`
}

func (r draftEmailRequest) input() invsvc.SendInput {
	in := r.emailRequest.input()
	in.Number = r.Number
	return in
}

// scheduleRequest is the send window as it schedules a draft to be sent
// later: its email, the number the email was written for, and when it goes,
// as a day and a time where the business is (2026-12-09T08:00). The number
// is not checked: the draft takes whichever is next when it goes, and where
// the email names the one it was written for, it names that one instead.
type scheduleRequest struct {
	draftEmailRequest
	At string `json:"at"`
}

func (r scheduleRequest) input() invsvc.ScheduleInput {
	return invsvc.ScheduleInput{SendInput: r.draftEmailRequest.input(), At: r.At}
}

// emailResponse is the email the send window offers, and Preview shows: the
// addresses the invoice goes to, the subject and message its template
// writes, the number it has, or for a draft the one sending would give it, if
// nothing else is sent first, whether it carries the PDF, and the ways its
// button lets the invoice be paid online ("card", "bank_account"), none while
// it only shows it. Credit is, for a draft, what of the customer's account
// credit comes off it as it is sent, as things stand, in minor units.
type emailResponse struct {
	To        []string `json:"to"`
	Subject   string   `json:"subject"`
	Message   string   `json:"message"`
	Number    string   `json:"number"`
	AttachPDF bool     `json:"attach_pdf"`
	Paying    []string `json:"paying"`
	Credit    int64    `json:"credit"`
}

func newEmailResponse(o invsvc.Outgoing) emailResponse {
	paying := o.Paying
	if paying == nil {
		paying = []string{}
	}
	return emailResponse{
		To: o.To, Subject: o.Subject, Message: o.Message, Number: o.Number, AttachPDF: o.AttachPDF, Paying: paying,
		Credit: o.Credit,
	}
}

// voidRequest is the void window: why the invoice is voided, kept with it,
// and its number typed to be sure.
type voidRequest struct {
	Reason  string `json:"reason"`
	Confirm string `json:"confirm"`
}

// sentResponse is a sent invoice as its page shows it. Status is where it
// stands on Today, the business's day: due, overdue or void. Customer is who
// it is to as they are now, for the page to lead to; SentAs is what the
// invoice said of the business and the customer when it was sent, which the
// sheet prints. StaffLink is the address staff copy to open it without
// signing in, empty when none still opens it; History is what has happened
// to it, the latest first.
type sentResponse struct {
	ID         uint64           `json:"id"`
	Number     string           `json:"number"`
	Status     string           `json:"status"`
	Today      string           `json:"today"`
	Customer   customerResponse `json:"customer"`
	SendTo     []string         `json:"send_to"`
	Title      string           `json:"title"`
	IssuedOn   string           `json:"issued_on"`
	TermsDays  int              `json:"terms_days"`
	DueOn      string           `json:"due_on"`
	Currency   string           `json:"currency"`
	Note       string           `json:"note"`
	TermsText  string           `json:"terms_text"`
	Lines      []sheet.Line     `json:"lines"`
	Taxes      []sheet.Tax      `json:"taxes"`
	Subtotal   int64            `json:"subtotal"`
	TaxTotal   int64            `json:"tax_total"`
	Total      int64            `json:"total"`
	SentAt     *time.Time       `json:"sent_at"`
	SentBy     string           `json:"sent_by"`
	VoidedAt   *time.Time       `json:"voided_at"`
	VoidedBy   string           `json:"voided_by"`
	VoidReason string           `json:"void_reason"`
	SentAs     sheet.SentAs     `json:"sent_as"`
	StaffLink  string           `json:"staff_link"`
	// Linked says whether a link to it was ever made: none was for one
	// imported, which came with its sending done elsewhere.
	Linked bool `json:"linked"`
	// AmountPaid is what payments have paid of Total, of which AmountCredit
	// is what the customer's account credit paid, and Balance what is left
	// to pay, nothing on a paid or void invoice; Clearing is what bank
	// payments still clearing bring it, which stays in Balance until the
	// bank confirms it, and is not asked for again meanwhile; PaidOn is the
	// day it was paid in full, where the business is, "" until it is.
	AmountPaid   int64  `json:"amount_paid"`
	AmountCredit int64  `json:"amount_credit"`
	Balance      int64  `json:"balance"`
	Clearing     int64  `json:"clearing"`
	PaidOn       string `json:"paid_on"`
	// Payments are the payments towards it, the first first, each with how
	// much of it went here; ReceiptTo is every address a payment's receipt
	// is emailed to now (models.Customer.ReceiptsTo), and ReminderTo every
	// address a reminder of it is, which leaves out the customer's people
	// who turned their reminders off (models.Invoice.RemindersTo);
	// HandMethods are the ways recording a payment towards it offers; and
	// PaymentFields are the business's own fields such a payment from its
	// customer must hold, which recording it asks for.
	Payments      []paidByResponse  `json:"payments"`
	ReceiptTo     []string          `json:"receipt_to"`
	ReminderTo    []string          `json:"reminder_to"`
	HandMethods   []string          `json:"hand_methods"`
	PaymentFields []askedResponse   `json:"payment_fields"`
	History       []historyResponse `json:"history"`
	// Autopay is where autopay is with it (models.Invoice.AutopayState), ""
	// when autopay never charged it, which its Autopay card says more of.
	Autopay string `json:"autopay"`
	// LateFees are the late fees standing on it, which Total includes, the
	// first added first.
	LateFees []sheet.LateFee `json:"late_fees"`
	// Deposit is the deposit it takes off, as it bills the rest of a quote,
	// which Total is less; null when it takes none.
	Deposit *sheet.Deposit `json:"deposit"`
	// WaysOff are the ways to pay turned off for it on its draft
	// (models.Invoice.WaysOff), by which staff cannot charge it either.
	WaysOff []string `json:"ways_off"`
}

// paidByResponse is a payment towards an invoice as the invoice's Payments
// card lists it: its number and status, how it came, the day it came in and
// who recorded it, and Amount, how much of it went to this invoice, in minor
// units of the invoice's currency. One paid online names the provider it
// came through, which says so in place of who recorded it, and its card by
// brand and last four digits ("Visa ••4242").
//
// Fee is the card fee charged on top, for a payment that paid this invoice
// alone, which the card adds to its amount ("$950.00 + $28.50 card fee"). One
// that paid others too charged its fee for all of them together, and no
// share of it is this invoice's, so it says none here; nor does account
// credit, which paid the invoice later, from what the payment left over.
//
// FromCredit says that Amount came from the account credit the payment
// left, applied on the day AppliedOn, as AppliedBy, by name, applied it,
// rather than as the payment came in. Autopay says autopay charged it, on
// its own, in place of who recorded it.
//
// CreditNote says it is a credit note's credit, applied as FromCredit says,
// whose number is Number; it came in as no payment did, so the rest is
// empty. PayerEmail is the PayPal account one paid with PayPal came from,
// which a refund of it goes back to.
type paidByResponse struct {
	Number     string `json:"number"`
	CreditNote bool   `json:"credit_note"`
	Status     string `json:"status"`
	Method     string `json:"method"`
	Reference  string `json:"reference"`
	ReceivedOn string `json:"received_on"`
	RecordedBy string `json:"recorded_by"`
	Provider   string `json:"provider"`
	Card       string `json:"card"`
	Last4      string `json:"last4"`
	Amount     int64  `json:"amount"`
	Fee        int64  `json:"fee"`
	FromCredit bool   `json:"from_credit"`
	AppliedOn  string `json:"applied_on"`
	AppliedBy  string `json:"applied_by"`
	Autopay    bool   `json:"autopay"`
	PayerEmail string `json:"payer_email"`
}

// historyResponse is one thing that happened to an invoice, as its History
// card says it: who did what, and when. Details are what the action's words
// need, by the names the action gave them.
type historyResponse struct {
	OccurredAt time.Time       `json:"occurred_at"`
	ActorKind  string          `json:"actor_kind"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	Details    json.RawMessage `json:"details"`
}

// askedResponse is one of the business's own fields as a form asks for it:
// by its variable, which the value travels by, with its name, its type and
// the choices of a list. Every field asked of a payment is required of it,
// so Required is always true and RequiredWhen, the variable of the
// customer's field it depends on, always "": the server has already seen
// that the customer's answer makes it required.
type askedResponse struct {
	Var          string   `json:"var"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Choices      []string `json:"choices"`
	Required     bool     `json:"required"`
	RequiredWhen string   `json:"required_when"`
}

// newSentResponse is s as its page shows it on today, the business's day,
// with the logo it was sent with, which logos say where to find. Its lines
// name no product: a sent invoice is printed as it was sent, whatever the
// price list says now.
func newSentResponse(ctx context.Context, s *invsvc.Sent, today string, logos sheet.Logos) sentResponse {
	inv := s.Invoice
	out := sentResponse{
		ID: inv.ID, Number: *inv.Number, Status: inv.Standing(today), Today: today,
		Customer: customerResponse{Slug: s.Customer.Slug, Name: s.Customer.Name}, SendTo: inv.SendTo, Title: inv.Title,
		IssuedOn: inv.IssuedOn, TermsDays: inv.TermsDays, DueOn: inv.DueOn, Currency: inv.Currency, Note: inv.Note,
		TermsText: inv.TermsText, Lines: sheet.Lines(s.Lines, nil), Taxes: sheet.Taxes(s.Taxes),
		Subtotal: inv.Subtotal, TaxTotal: inv.TaxTotal, Total: inv.Total, SentAt: inv.SentAt, SentBy: inv.SentBy,
		VoidedAt: inv.VoidedAt, VoidedBy: inv.VoidedBy, VoidReason: inv.VoidReason,
		SentAs: sheet.NewSentAs(ctx, inv.SentAs, logos), StaffLink: s.StaffLink, Linked: s.Linked, AmountPaid: inv.AmountPaid,
		AmountCredit: inv.AmountCredit, Balance: inv.Balance(),
		Clearing: inv.AmountClearing, PaidOn: inv.PaidOn,
		Payments: make([]paidByResponse, 0, len(s.Payments)), ReceiptTo: s.ReceiptsTo, HandMethods: s.HandMethods,
		History: make([]historyResponse, 0, len(s.History)), Autopay: inv.AutopayState, LateFees: sheet.LateFees(s.Fees),
		Deposit: sheet.NewDeposit(inv, s.Deposit), PaymentFields: make([]askedResponse, 0, len(s.PaymentFields)),
		ReminderTo: s.RemindersTo, WaysOff: inv.TurnedOff(),
	}
	for _, f := range s.PaymentFields {
		out.PaymentFields = append(out.PaymentFields, askedResponse{
			Var: f.VarName, Name: f.Name, Kind: f.Kind, Choices: f.Choices, Required: true,
		})
	}
	for _, p := range s.Payments {
		paid := paidByResponse{
			Number: p.Number(), CreditNote: p.CreditNote != nil, Status: p.Payment.Status, Method: p.Payment.Method,
			Reference: p.Payment.Reference, ReceivedOn: p.Payment.ReceivedOn, RecordedBy: p.Payment.RecordedBy,
			Provider: p.Payment.Provider, Card: p.Payment.CardBrand, Last4: p.Payment.Last4, Amount: p.Amount,
			FromCredit: p.Credit, AppliedOn: p.AppliedOn, AppliedBy: p.AppliedBy, Autopay: p.Payment.Autopay,
			PayerEmail: p.Payment.PayerEmail,
		}
		if p.Amount == p.Payment.Amount && !p.Credit {
			paid.Fee = p.Payment.Fee
		}
		out.Payments = append(out.Payments, paid)
	}
	for _, a := range s.History {
		// The details are written as a JSON object (services/audit), and
		// sent as they are; an entry whose details are not one has none to
		// give.
		details := json.RawMessage(a.Details)
		if !json.Valid(details) {
			details = json.RawMessage("{}")
		}
		out.History = append(out.History, historyResponse{
			OccurredAt: a.OccurredAt, ActorKind: a.ActorKind, ActorName: a.ActorName, Action: a.Action, Details: details,
		})
	}
	return out
}

// overdueResponse is what is overdue: how many invoices, which the rail
// counts beside Invoices, and what they come to in each currency, by its
// code; RemindAfter, the days after the due date that reminders go out on
// their own, the soonest first, which is empty when none do; and FeesAfter,
// how many days after the due date the first late fee is added, null while
// none are.
type overdueResponse struct {
	Count       int64          `json:"count"`
	Totals      []owedResponse `json:"totals"`
	RemindAfter []int          `json:"remind_after"`
	FeesAfter   *int           `json:"fees_after"`
}

// owedResponse is what invoices come to in one currency, in its minor units.
type owedResponse struct {
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
}

func newOverdueResponse(o invsvc.OverdueSum, after []int, feesAfter int) overdueResponse {
	out := overdueResponse{Count: o.Count, Totals: make([]owedResponse, 0, len(o.Totals)), RemindAfter: after}
	if out.RemindAfter == nil {
		out.RemindAfter = []int{}
	}
	if feesAfter > 0 {
		out.FeesAfter = &feesAfter
	}
	out.Totals = append(out.Totals, owedOf(o.Totals)...)
	return out
}

func owedOf(sums []invsvc.Owed) []owedResponse {
	out := make([]owedResponse, 0, len(sums))
	for _, o := range sums {
		out = append(out, owedResponse{Currency: o.Currency, Total: o.Total})
	}
	return out
}

// remindersRequest is the invoices chosen on the list to remind, by their
// IDs, which a draft has as well as a sent invoice.
type remindersRequest struct {
	IDs []uint64 `json:"ids"`
}

// remindedResponse is what reminding several invoices at once came to: how
// many were sent a reminder, and how many were passed over, by why: left out
// of reminders (or their customer archived), reminded already today, or not
// open.
type remindedResponse struct {
	Sent    int `json:"sent"`
	LeftOut int `json:"left_out"`
	Today   int `json:"today"`
	NotOpen int `json:"not_open"`
}

func newRemindedResponse(r invsvc.Reminded) remindedResponse {
	return remindedResponse{Sent: r.Sent, LeftOut: r.LeftOut, Today: r.Today, NotOpen: r.NotOpen}
}
