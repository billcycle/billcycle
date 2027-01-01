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

// Package emails is admin's Emails: every email BillCycle sends, and what
// became of it, for staff to answer "did they get it?", see why one did not
// go, and deal with it. What an email said is kept, but for what opens
// anything, so that it can be shown as it was sent.
package emails

import (
	"context"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/utils"
)

// comingUpWithin is how far ahead Coming up looks, as the drawing has it:
// "the next 14 days".
const comingUpWithin = 14 * 24 * time.Hour

// Invoices are where Coming up finds the invoices scheduled to be sent and
// the reminders coming, and writes when each goes where the business is, and
// what sends a failed invoice email again (services/invoices).
type Invoices interface {
	ComingUp(ctx context.Context, within time.Duration) ([]invoices.Upcoming, error)
	RemindersComing(ctx context.Context, within time.Duration) ([]invoices.Coming, error)
	ComingReminder(ctx context.Context, number, day string, within time.Duration) (invoices.ComingEmail, error)
	ComingInvoice(ctx context.Context, id uint64, within time.Duration) (invoices.ComingEmail, error)
	Local(t time.Time) string
	Resend(ctx context.Context, by audit.Actor, emailID uint64, to string, billing bool) (uint64, error)
}

// Subscriptions are where Coming up finds the runs to come that email their
// invoices, and writes the email a run will send (services/subscriptions).
type Subscriptions interface {
	Coming(ctx context.Context, within time.Duration) ([]subscriptions.Coming, error)
	ComingRun(ctx context.Context, id uint64, on string, within time.Duration) (invoices.ComingEmail, error)
}

// Quotes are where Coming up finds the reminders of quotes in their last
// week to come, and writes the email each will send (services/quotes).
type Quotes interface {
	RemindersComing(ctx context.Context, within time.Duration) ([]quotes.Coming, error)
	ComingReminder(ctx context.Context, number string, within time.Duration) (quotes.Coming, mail.Message, error)
}

// Autopay is where Coming up finds the tries autopay will make and the
// emails before its charges (services/payments).
type Autopay interface {
	TriesComing(ctx context.Context, within time.Duration) ([]payments.ComingTry, error)
	BeforeComing(ctx context.Context, within time.Duration) ([]payments.ComingBefore, error)
}

// Handler serves Emails.
type Handler struct {
	mail          *mail.Service
	invoices      Invoices
	subscriptions Subscriptions
	quotes        Quotes
	autopay       Autopay
}

// NewHandler returns the handler.
func NewHandler(m *mail.Service, i Invoices, s Subscriptions, q Quotes, a Autopay) *Handler {
	return &Handler{mail: m, invoices: i, subscriptions: s, quotes: q, autopay: a}
}

// comingUpResponse is something BillCycle will send in the next 14 days, as
// Coming up lists it: what it is (Kind), when it goes, as a moment and as a
// day and time where the business is (2026-12-09T08:00), how many emails it
// sends, and who it is to, when that is one customer (null for several).
//
// The rest is the kind's own, and the kinds' fields are in structs of their
// own, which JSON leaves out when nil: invoice, a draft scheduled to be sent
// (comingInvoiceResponse); reminder and overdue, a day's reminders of one
// step, before the due date and after it (comingRemindersResponse); runs, a
// day's runs of the subscriptions that email their invoices
// (comingRunsResponse). No two kinds' structs share a field's name, which
// JSON would otherwise leave out of both. A quote's reminder in its last
// week, quote_reminder, has the quote of its own (comingQuoteResponse); a try
// autopay will make, autopay_try, the try (comingTryResponse); and a day's
// emails before autopay's charges, autopay_before, those charges
// (comingBeforeResponse).
type comingUpResponse struct {
	Kind     string            `json:"kind"`
	SendAt   time.Time         `json:"send_at"`
	Local    string            `json:"local"`
	Emails   int               `json:"emails"`
	Customer *customerResponse `json:"customer"`
	*comingInvoiceResponse
	*comingRemindersResponse
	*comingRunsResponse
	Quote  *comingQuoteResponse  `json:"quote,omitempty"`
	Try    *comingTryResponse    `json:"try,omitempty"`
	Before *comingBeforeResponse `json:"before,omitempty"`
}

// comingTryResponse is a try autopay will make, as Coming up lists it: the
// invoice it charges, by its number, or for the invoice a run to come will
// issue, which has none yet ("" and null), the subscription and the day of
// the run; whether it charges a bank account, whose email says that the
// payment started rather than being its receipt; whether it emails when it
// goes through, which a customer whose people all left receipts out is not;
// and whether the customer is emailed when it is declined.
type comingTryResponse struct {
	Number       string                `json:"number"`
	Subscription *subscriptionResponse `json:"subscription"`
	RunOn        string                `json:"run_on"`
	Bank         bool                  `json:"bank"`
	Receipt      bool                  `json:"receipt"`
	Notice       bool                  `json:"notice"`
}

// newComingTry is the try t as Coming up lists it: its emails are those it
// sends when it goes through, or the one when it is declined, when that is
// all it may send.
func newComingTry(t payments.ComingTry, local func(time.Time) string) comingUpResponse {
	try := &comingTryResponse{Bank: t.Bank, Receipt: t.Emails > 0, Notice: t.Notice}
	if t.Invoice != nil {
		try.Number = *t.Invoice.Number
	} else {
		try.Subscription = &subscriptionResponse{ID: t.Run.SubscriptionID, Name: t.Run.Name}
		try.RunOn = t.Run.RunOn
	}
	return comingUpResponse{
		Kind: "autopay_try", SendAt: t.At, Local: local(t.At), Emails: max(t.Emails, 1),
		Customer: &customerResponse{Slug: t.Customer.Slug, Name: t.Customer.Name}, Try: try,
	}
}

// comingBeforeResponse are a day's emails before autopay's charges, as
// Coming up lists them: the day of the charges, as 2026-12-14, and the
// customers they go to, by name, each once.
type comingBeforeResponse struct {
	On        string   `json:"on"`
	Customers []string `json:"customers"`
}

// newComingBefore is the day's emails before autopay's charges b as Coming up
// lists them: to one customer when there is one, and to several otherwise.
func newComingBefore(b payments.ComingBefore, local func(time.Time) string) comingUpResponse {
	names := make([]string, 0, len(b.Customers))
	for _, c := range b.Customers {
		names = append(names, c.Name)
	}
	out := comingUpResponse{
		Kind: mail.TemplateAutopayBefore, SendAt: b.At, Local: local(b.At), Emails: b.Emails,
		Before: &comingBeforeResponse{On: b.On, Customers: names},
	}
	if len(b.Customers) == 1 {
		out.Customer = &customerResponse{Slug: b.Customers[0].Slug, Name: b.Customers[0].Name}
	}
	return out
}

// comingQuoteResponse is the quote a reminder is of, as Coming up lists it:
// its number, which the row opens, what it is for, and its last day, as
// 2026-12-31.
type comingQuoteResponse struct {
	Number     string `json:"number"`
	Title      string `json:"title"`
	ValidUntil string `json:"valid_until"`
}

// newComingQuote is the reminder of a quote c as Coming up lists it.
func newComingQuote(c quotes.Coming, local func(time.Time) string) comingUpResponse {
	return comingUpResponse{
		Kind: mail.TemplateQuoteReminder, SendAt: c.At, Local: local(c.At), Emails: len(c.Quote.SendTo),
		Customer: &customerResponse{Slug: c.Customer.Slug, Name: c.Customer.Name},
		Quote:    &comingQuoteResponse{Number: c.Quote.Number, Title: c.Quote.Title, ValidUntil: c.Quote.ValidUntil},
	}
}

// comingInvoiceResponse is a scheduled invoice as Coming up lists it: the
// draft it sends, what it is for and what it comes to.
type comingInvoiceResponse struct {
	DraftID  uint64 `json:"draft_id"`
	Title    string `json:"title"`
	Total    int64  `json:"total"`
	Currency string `json:"currency"`
}

// comingRemindersResponse are a day's reminders of one step as Coming up
// lists them: the day the invoices are due, which they share, how many
// invoices there are, and, when there is one, its number, as the row names
// it (empty for several).
type comingRemindersResponse struct {
	DueOn    string `json:"due_on"`
	Invoices int    `json:"invoices"`
	Number   string `json:"number"`
}

// newComingInvoice is the scheduled send u as Coming up lists it, local
// writing when it goes where the business is.
func newComingInvoice(u invoices.Upcoming, local func(time.Time) string) comingUpResponse {
	return comingUpResponse{
		Kind: "invoice", SendAt: u.Send.SendAt, Local: local(u.Send.SendAt), Emails: len(u.Send.SendTo),
		Customer: &customerResponse{Slug: u.Customer.Slug, Name: u.Customer.Name},
		comingInvoiceResponse: &comingInvoiceResponse{
			DraftID: u.Invoice.ID, Title: u.Invoice.Title, Total: u.Invoice.Total, Currency: u.Invoice.Currency,
		},
	}
}

// newComingReminders is the day's reminders r as Coming up lists them: the
// reminder before the due date, or the overdue email after it.
func newComingReminders(r invoices.Coming, local func(time.Time) string) comingUpResponse {
	out := comingUpResponse{
		Kind: mail.TemplateReminder, SendAt: r.At, Local: local(r.At), Emails: r.Emails,
		comingRemindersResponse: &comingRemindersResponse{DueOn: r.DueOn, Invoices: len(r.Invoices)},
	}
	if r.Step == invoices.StepAfter {
		out.Kind = mail.TemplateOverdue
	}
	if len(r.Invoices) == 1 {
		l := r.Invoices[0]
		out.Customer = &customerResponse{Slug: l.Customer.Slug, Name: l.Customer.Name}
		out.Number = *l.Invoice.Number
	}
	return out
}

// comingRunsResponse are a day's runs as Coming up lists them: how many
// invoices they make, each emailed, and of how many subscriptions; how many
// of those invoices autopay charges that day, each sending its receipt; and
// the first, which the row opens.
type comingRunsResponse struct {
	Runs          int               `json:"runs"`
	Subscriptions int               `json:"subscriptions"`
	Autopay       int               `json:"autopay"`
	Run           comingRunResponse `json:"run"`
}

// comingRunResponse is a run to come: the subscription, the day the run is
// for, and what its invoice will come to, in minor units of its currency, as
// it would be made today.
type comingRunResponse struct {
	Subscription subscriptionResponse `json:"subscription"`
	On           string               `json:"on"`
	Total        int64                `json:"total"`
	Currency     string               `json:"currency"`
}

// subscriptionResponse is a subscription, by the ID its page is at, and what
// it bills for.
type subscriptionResponse struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// newComingRuns is the day's runs c as Coming up lists them, local writing
// when they go where the business is: to one customer when there is one run,
// and to several otherwise; autopay is how many of their invoices autopay
// charges that day with a receipt. A day lists a run only when there is one.
func newComingRuns(c subscriptions.Coming, autopay int, local func(time.Time) string) comingUpResponse {
	first := c.Runs[0]
	subs := map[uint64]bool{}
	for _, r := range c.Runs {
		subs[r.Subscription.ID] = true
	}
	out := comingUpResponse{
		Kind: "runs", SendAt: c.At, Local: local(c.At), Emails: c.Emails,
		comingRunsResponse: &comingRunsResponse{
			Runs: len(c.Runs), Subscriptions: len(subs), Autopay: autopay,
			Run: comingRunResponse{
				Subscription: subscriptionResponse{ID: first.Subscription.ID, Name: first.Subscription.Name},
				On:           first.On, Total: first.Invoice.Total, Currency: first.Invoice.Currency,
			},
		},
	}
	if len(c.Runs) == 1 {
		out.Customer = &customerResponse{Slug: first.Customer.Slug, Name: first.Customer.Name}
	}
	return out
}

// customerResponse is who something is to, by the slug their page is at.
type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// emailResponse is one email as Emails lists it.
type emailResponse struct {
	ID uint64 `json:"id"`
	// Template is the kind of email, such as password_reset, and Language
	// the language it was written in.
	Template  string `json:"template"`
	Language  string `json:"language"`
	ToName    string `json:"to_name"`
	ToAddress string `json:"to_address"`
	// StaffID is the member of staff it was about, such as the one whose
	// password it resets; null for any other.
	StaffID *uint64 `json:"staff_id"`
	Subject string  `json:"subject"`
	// Status is queued, sent or failed.
	Status   string `json:"status"`
	Attempts int    `json:"attempts"`
	// NextAttemptAt is when a queued email is tried next; null once it is
	// done with.
	NextAttemptAt *time.Time `json:"next_attempt_at"`
	// ExpiresAt is when the link in it runs out, after which it is not sent;
	// null for an email with no such link.
	ExpiresAt *time.Time `json:"expires_at"`
	// LastError is why the last try did not send it, or why it failed.
	LastError string     `json:"last_error"`
	SentAt    *time.Time `json:"sent_at"`
	// BouncedAt is when the notice came that a server further on could not
	// deliver it, for one that failed so after it was sent; null for any
	// other.
	BouncedAt *time.Time `json:"bounced_at"`
	CreatedAt time.Time  `json:"created_at"`
	// Customer is who the email is about, as they are now; null when it is
	// about nobody, as an email to staff is.
	Customer *customerResponse `json:"customer"`
	// Handled is whether a failed email was dealt with, by sending it again
	// or marking it handled, so that it no longer waits on Failed.
	Handled bool `json:"handled"`
	// Resendable is whether it can be sent again from Emails: an invoice's
	// email that failed, which nobody has dealt with, whose invoice is not
	// void.
	Resendable bool `json:"resendable"`
}

// newEmailResponse is l as whoever reads loc is told it: what went wrong is
// kept in English, or as the mail server said it.
func newEmailResponse(loc utils.Locale, l *mail.Listed) emailResponse {
	out := emailResponse{
		ID: l.ID, Template: l.Template, Language: l.Language, ToName: l.ToName, ToAddress: l.ToAddress,
		StaffID: l.StaffID, Subject: l.Subject, Status: l.Status, Attempts: l.Attempts,
		NextAttemptAt: l.NextAttemptAt, ExpiresAt: l.ExpiresAt, LastError: apierr.Retold(loc, l.LastError),
		SentAt: l.SentAt, BouncedAt: l.BouncedAt, CreatedAt: l.CreatedAt, Handled: l.HandledAt != nil, Resendable: l.Resendable(),
	}
	if l.CustomerSlug != "" {
		out.Customer = &customerResponse{Slug: l.CustomerSlug, Name: l.CustomerName}
	}
	return out
}

// invoiceResponse is the invoice an email carried, by its number and its
// status as it is now, for the record to lead to.
type invoiceResponse struct {
	Number string `json:"number"`
	Status string `json:"status"`
}

func newInvoiceResponse(a mail.About) *invoiceResponse {
	if a.InvoiceNumber == "" {
		return nil
	}
	return &invoiceResponse{Number: a.InvoiceNumber, Status: a.InvoiceStatus}
}

// creditNoteResponse is the credit note an email carried, by its number, for
// the record to lead to.
type creditNoteResponse struct {
	Number string `json:"number"`
}

func newCreditNoteResponse(a mail.About) *creditNoteResponse {
	if a.CreditNoteNumber == "" {
		return nil
	}
	return &creditNoteResponse{Number: a.CreditNoteNumber}
}

// statementResponse is the statement an email carried, by its ID and its
// customer's slug, which its PDF is at.
type statementResponse struct {
	ID       uint64 `json:"id"`
	Customer string `json:"customer"`
}

func newStatementResponse(a mail.About) *statementResponse {
	if a.StatementID == 0 {
		return nil
	}
	return &statementResponse{ID: a.StatementID, Customer: a.CustomerSlug}
}

// newQuoteAbout is the quote an email carried, as a mail says it, a; nil when
// it carried none.
func newQuoteAbout(a mail.About) *quoteAbout {
	if a.QuoteNumber == "" {
		return nil
	}
	return &quoteAbout{Number: a.QuoteNumber}
}

// emailsResponse is a page of the emails asked for, with how many there are
// on each of Emails' tabs, whatever the filters, and whether the outbox is
// held for want of a mail server, which its tab says.
type emailsResponse struct {
	response.Page[emailResponse]
	Counts countsResponse `json:"counts"`
	Held   bool           `json:"held"`
}

// countsResponse is how many emails there are: every one, the Sent tab's;
// those waiting to send, the Outbox's; and the failures nobody has dealt
// with yet, Failed's.
type countsResponse struct {
	All    int64 `json:"all"`
	Queued int64 `json:"queued"`
	Failed int64 `json:"failed"`
}

// failedResponse is how many emails failed that nobody has dealt with yet.
type failedResponse struct {
	Count int64 `json:"count"`
}

// emailDetailResponse is one email, its message ID at the mail server, and
// each try at sending it, the first first, with what it carried, who it was
// from, and how a failure was dealt with.
type emailDetailResponse struct {
	emailResponse
	// MessageID is the Message-ID it was sent with, by which the mail
	// server's own log finds it; "" until it is sent.
	MessageID string        `json:"message_id"`
	Tries     []tryResponse `json:"tries"`
	// Invoice is the invoice it carried; null when it carried none.
	Invoice *invoiceResponse `json:"invoice"`
	// CreditNote is the credit note it carried; null when it carried none.
	CreditNote *creditNoteResponse `json:"credit_note"`
	// Quote is the quote it carried; null when it carried none.
	Quote *quoteAbout `json:"quote"`
	// FromName and FromAddress are who it was from when it was last tried;
	// "" until it was.
	FromName    string `json:"from_name"`
	FromAddress string `json:"from_address"`
	// HandledAt and HandledBy are when a failed email was dealt with, and by
	// whom; ResentAs is the email that sent it again, when that is how.
	HandledAt *time.Time `json:"handled_at"`
	HandledBy string     `json:"handled_by"`
	ResentAs  *uint64    `json:"resent_as"`
	// Kept is whether what it said was kept, which See the message shows;
	// false for an email from before it was.
	Kept bool `json:"kept"`
	// Billing is whether the address it went to is one the customer's
	// invoices go to, which Resend offers to put another in place of.
	Billing bool `json:"billing"`
}

func newEmailDetailResponse(loc utils.Locale, r *mail.Record) emailDetailResponse {
	out := emailDetailResponse{
		emailResponse: newEmailResponse(loc, &r.Listed), MessageID: r.MessageID, Tries: make([]tryResponse, 0, len(r.Tries)),
		Invoice: newInvoiceResponse(r.About), CreditNote: newCreditNoteResponse(r.About),
		Quote: newQuoteAbout(r.About), FromName: r.FromName,
		FromAddress: r.FromAddress, HandledAt: r.HandledAt, HandledBy: r.HandledBy, ResentAs: r.ResentAs,
		Kept: r.Kept != nil, Billing: r.Billing,
	}
	for _, t := range r.Tries {
		out.Tries = append(out.Tries, tryResponse{At: t.AttemptedAt, Result: t.Result, Reply: apierr.Retold(loc, t.Reply)})
	}
	return out
}

// tryResponse is one try at sending an email, and what the server answered.
type tryResponse struct {
	At time.Time `json:"at"`
	// Result is sent, retry (tried again later) or failed.
	Result string `json:"result"`
	Reply  string `json:"reply"`
}

// comingMessageResponse is an email not sent yet, as it will be sent, for
// the page that shows it as a mail app would: its template; who it will be
// from and to, the first of the addresses it goes to, and how many there are
// in all, each sent the same but for its link; its subject; when it goes, as
// a moment and as a day and time where the business is; what it is about;
// and what it says. A reminder is about an invoice, a scheduled invoice
// about the draft it sends, which has no number until it goes, a run about
// its subscription, whose invoice is not made until then, and a quote's
// reminder about the quote; each leaves the others null.
type comingMessageResponse struct {
	Template    string               `json:"template"`
	Subject     string               `json:"subject"`
	FromName    string               `json:"from_name"`
	FromAddress string               `json:"from_address"`
	ToName      string               `json:"to_name"`
	ToAddress   string               `json:"to_address"`
	Addresses   int                  `json:"addresses"`
	SendAt      time.Time            `json:"send_at"`
	Local       string               `json:"local"`
	Invoice     *invoiceResponse     `json:"invoice"`
	Draft       *comingDraftResponse `json:"draft"`
	Run         *comingRunAbout      `json:"run"`
	Quote       *quoteAbout          `json:"quote"`
	HTML        string               `json:"html"`
}

// quoteAbout is the quote an email is about, by its number, which opens its
// page.
type quoteAbout struct {
	Number string `json:"number"`
}

// comingRunAbout is the subscription whose run a coming email is, and the
// number its invoice would take if it went now, which the email names.
type comingRunAbout struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Number string `json:"number"`
}

// comingDraftResponse is the draft a scheduled invoice sends, and the number
// it would be given if it went now, which the email names.
type comingDraftResponse struct {
	ID     uint64 `json:"id"`
	Number string `json:"number"`
}

// newComingMessage is e, written as shown, as the page shows it, with when it
// goes where the business is (local); what it is about is the caller's.
func newComingMessage(e invoices.ComingEmail, shown mail.Coming, local string) comingMessageResponse {
	return comingMessageResponse{
		Template: e.Message.Template, Subject: shown.Subject, FromName: shown.FromName, FromAddress: shown.FromAddress,
		ToName: e.Message.To.Name, ToAddress: e.Message.To.Address, Addresses: e.Addresses,
		SendAt: e.At, Local: local, HTML: shown.HTML,
	}
}

// messageResponse is an email as See the message shows it: who it was from
// and to, its subject and when, over what it said, written again with each
// link leading nowhere. SentAt is null for an email that was not sent, which
// the page dates by CreatedAt, when it was queued. Hidden is whether a link
// in it was not kept, which the page says beside the invoice it was about.
type messageResponse struct {
	ID          uint64           `json:"id"`
	Template    string           `json:"template"`
	Status      string           `json:"status"`
	Subject     string           `json:"subject"`
	FromName    string           `json:"from_name"`
	FromAddress string           `json:"from_address"`
	ToName      string           `json:"to_name"`
	ToAddress   string           `json:"to_address"`
	SentAt      *time.Time       `json:"sent_at"`
	CreatedAt   time.Time        `json:"created_at"`
	Invoice     *invoiceResponse `json:"invoice"`
	// CreditNote is the credit note it carried; null when it carried none.
	CreditNote *creditNoteResponse `json:"credit_note"`
	// Quote is the quote it carried; null when it carried none.
	Quote *quoteAbout `json:"quote"`
	// Statement is the statement it carried; null when it carried none.
	Statement *statementResponse `json:"statement"`
	Hidden    bool               `json:"hidden"`
	HTML      string             `json:"html"`
}

// resendRequest is the Resend window: the address to send to, and whether
// it goes in place of the one that failed among those the customer's
// invoices go to.
type resendRequest struct {
	To      string `json:"to"`
	Billing bool   `json:"billing"`
}
