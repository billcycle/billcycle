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

// Package emails is a signed-in customer's Emails page in the portal: what
// the person signed in gets by email from that customer, which they change
// themselves, and the emails the company was sent, each of which opens as it
// landed: those about what their role opens elsewhere in the portal, and
// those sent to their own address (reader).
//
// Invoices go to the addresses on Company details, and the person's own is
// one of them or not by their switch here. A new quote goes there too, and to
// the person's own address while their Quotes switch is on, whatever their
// Invoices switch says; a receipt goes so by their Receipts switch, and a
// reminder of an invoice that went to their address by their Reminders
// switch, whoever sends it. All three are theirs at this customer alone: the
// switch staff have on the customer's form, which leaves the whole customer
// out of reminders, is staff's, and none here turns it. Autopay's emails and
// support codes always go to the account owner, and sign-in links always go,
// so they have no switch to turn: the page says when autopay emails, as
// Settings › Autopay & retries has it, and how long a support code works.
package emails

import (
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/people"
	portalsvc "github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/settings"
)

// Settings are the settings as they stand, of which the page reads how
// autopay emails a customer.
type Settings interface {
	Current() settings.Values
}

// Handler serves the Emails page.
type Handler struct {
	customers *customers.Service
	mail      *mail.Service
	settings  Settings
}

// NewHandler returns the handler.
func NewHandler(c *customers.Service, m *mail.Service, s Settings) *Handler {
	return &Handler{customers: c, mail: m, settings: s}
}

// sentShown is how many sendings the page lists: the last 10, as drawn.
const sentShown = 10

// choiceRequest is a switch, turned on or off. On is a pointer so that a
// request that says neither is refused rather than taken for off.
type choiceRequest struct {
	On *bool `json:"on"`
}

// choice is the switch the request turned, and whether it turned one: a
// request that did not has been answered.
func choice(c *gin.Context) (on, ok bool) {
	var req choiceRequest
	if !response.Bind(c, &req) {
		return false, false
	}
	if req.On == nil {
		response.Fail(c, apierr.Validation("Say whether it is on: give on as true or false."))
		return false, false
	}
	return *req.On, true
}

// emailsResponse is the page: the address the person signed in gets email
// at; whether invoices go to it, and whether it is the only address they go
// to, which keeps them coming; whether new quotes, receipts and reminders go
// to it; how many days before each charge
// autopay emails the account owner, 0 while it does not, and whether it
// emails them when a charge fails; how many minutes a support code works;
// and the last sendings to the company of those they read, the newest first.
//
// Others are the customer's other people, for an account owner, who
// changes what they get on People: the page's Everyone else. It is null for
// anybody else, whose page has no such card, as People is not theirs to
// open.
type emailsResponse struct {
	Email         string            `json:"email"`
	Invoices      bool              `json:"invoices"`
	Only          bool              `json:"only"`
	Quotes        bool              `json:"quotes"`
	Receipts      bool              `json:"receipts"`
	Reminders     bool              `json:"reminders"`
	AutopayBefore int               `json:"autopay_before"`
	AutopayFailed bool              `json:"autopay_failed"`
	CodeMinutes   int               `json:"code_minutes"`
	Sent          []sendingResponse `json:"sent"`
	Others        []otherResponse   `json:"others"`
}

// otherResponse is another of the customer's people as Everyone else lists
// them: their name, empty for one known only by their address, their
// address, and what they get by email, as People says it: whether the
// invoices go to their address, and their own switches.
type otherResponse struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Invoices  bool   `json:"invoices"`
	Receipts  bool   `json:"receipts"`
	Quotes    bool   `json:"quotes"`
	Reminders bool   `json:"reminders"`
}

// sendingResponse is one row of the list: an email sent to every address in
// To at once, opening as the first of them got it (ID).
type sendingResponse struct {
	ID       uint64    `json:"id"`
	Template string    `json:"template"`
	Subject  string    `json:"subject"`
	At       time.Time `json:"at"`
	To       []string  `json:"to"`
	Status   string    `json:"status"`
}

// messageResponse is an email as it landed: who it was from and to, its
// subject and when, what it said written again, whether a link in it was
// left out of what was kept, and the invoice it carried, when the portal
// shows that invoice, or the quote or the statement.
type messageResponse struct {
	ID          uint64           `json:"id"`
	Template    string           `json:"template"`
	Subject     string           `json:"subject"`
	FromName    string           `json:"from_name"`
	FromAddress string           `json:"from_address"`
	ToName      string           `json:"to_name"`
	ToAddress   string           `json:"to_address"`
	SentAt      *time.Time       `json:"sent_at"`
	CreatedAt   time.Time        `json:"created_at"`
	Hidden      bool             `json:"hidden"`
	HTML        string           `json:"html"`
	Invoice     *invoiceResponse `json:"invoice"`
	Quote       *quoteResponse   `json:"quote"`
	// Statement is the statement it carried; null when it carried none.
	Statement *statementResponse `json:"statement"`
}

// statementResponse is the statement an email carried, by its ID, which its
// PDF in the portal is at.
type statementResponse struct {
	ID uint64 `json:"id"`
}

// newStatementResponse is the statement an email carried, unless it carried
// none.
func newStatementResponse(a mail.About) *statementResponse {
	if a.StatementID == 0 {
		return nil
	}
	return &statementResponse{ID: a.StatementID}
}

// quoteResponse is the quote an email carried, by its number, which its page
// in the portal is at.
type quoteResponse struct {
	Number string `json:"number"`
}

// newQuoteResponse is the quote an email is about, unless it is gone.
func newQuoteResponse(a mail.About) *quoteResponse {
	if a.QuoteNumber == "" {
		return nil
	}
	return &quoteResponse{Number: a.QuoteNumber}
}

// invoiceResponse is the invoice an email carried, by its number, which its
// page in the portal is at.
type invoiceResponse struct {
	Number string `json:"number"`
}

// newInvoiceResponse is the invoice an email is about, unless it is gone or
// void: the portal shows neither.
func newInvoiceResponse(a mail.About) *invoiceResponse {
	if a.InvoiceNumber == "" || a.InvoiceStatus == models.InvoiceVoid {
		return nil
	}
	return &invoiceResponse{Number: a.InvoiceNumber}
}

// reader is m, the person signed in, as they read the emails sent to
// customer c: of each topic their role opens the pages of, and those sent to
// their own address.
func reader(c *models.Customer, m *models.Member) mail.Reader {
	r := mail.Reader{CustomerID: c.ID, Email: m.Person.Email}
	for _, t := range mail.Topics {
		if portalsvc.Allows(m.Membership.Role, portalsvc.Capability(t)) {
			r.Topics = append(r.Topics, t)
		}
	}
	return r
}

// answer is the page for customer c as m, the person signed in, has it, as
// each of its endpoints answers.
func (h *Handler) answer(gc *gin.Context, c *models.Customer, m *models.Member) {
	sent, err := h.mail.SentTo(gc.Request.Context(), reader(c, m), sentShown)
	if err != nil {
		response.Fail(gc, err)
		return
	}
	others, err := h.others(gc, c, m)
	if err != nil {
		response.Fail(gc, err)
		return
	}
	mine := slices.ContainsFunc(c.SendTo, func(a string) bool { return strings.EqualFold(a, m.Person.Email) })
	auto := h.settings.Current().Autopay
	out := emailsResponse{
		Email: m.Person.Email, Invoices: mine, Only: mine && len(c.SendTo) == 1, Quotes: !m.Membership.QuotesOff,
		Receipts: !m.Membership.ReceiptsOff, Reminders: !m.Membership.RemindersOff, AutopayFailed: auto.EmailFailed,
		CodeMinutes: int(payments.CodeLasts / time.Minute), Sent: make([]sendingResponse, 0, len(sent)),
		Others: others,
	}
	if auto.EmailBefore {
		out.AutopayBefore = auto.EmailBeforeDays
	}
	for _, s := range sent {
		out.Sent = append(out.Sent, sendingResponse{
			ID: s.ID, Template: s.Template, Subject: s.Subject, At: s.At, To: s.To, Status: s.Status,
		})
	}
	response.OK(gc, out)
}

// others are customer c's people but m, the person signed in, as Everyone
// else lists them, by what the portal's People calls each (people.Known),
// when m is an account owner; nil for anybody else.
func (h *Handler) others(gc *gin.Context, c *models.Customer, m *models.Member) ([]otherResponse, error) {
	if !portalsvc.Allows(m.Membership.Role, portalsvc.ManageAccount) {
		return nil, nil
	}
	all, err := h.customers.Members(gc.Request.Context(), c.ID)
	if err != nil {
		return nil, err
	}
	out := []otherResponse{}
	for _, o := range people.Known(all[c.ID]) {
		if o.Person.ID == m.Person.ID {
			continue
		}
		invoices := slices.ContainsFunc(c.SendTo, func(a string) bool { return strings.EqualFold(a, o.Person.Email) })
		out = append(out, otherResponse{
			Name: o.Person.Named(), Email: o.Person.Email, Invoices: invoices, Receipts: !o.Membership.ReceiptsOff,
			Quotes: !o.Membership.QuotesOff, Reminders: !o.Membership.RemindersOff,
		})
	}
	return out, nil
}
