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
// their contact gets by email, which they change themselves, and the emails
// their company was sent, each of which opens as it landed.
//
// Invoices go to the addresses on Company details, and the contact's own is
// one of them or not by their switch here. A new quote goes there too, and to
// the contact's own address while their Quotes switch is on, whatever their
// Invoices switch says. Reminders are the customer's own, the switch staff
// have on the customer's form. Sign-in links always go, so they have no
// switch to turn.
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
)

// Handler serves the Emails page.
type Handler struct {
	customers *customers.Service
	mail      *mail.Service
}

// NewHandler returns the handler.
func NewHandler(c *customers.Service, m *mail.Service) *Handler {
	return &Handler{customers: c, mail: m}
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

// emailsResponse is the page: the address the contact gets email at; whether
// invoices go to it, and whether it is the only address they go to, which
// keeps them coming; whether new quotes go to it; whether the customer is in
// reminders; and the last sendings to the company, the newest first.
type emailsResponse struct {
	Email     string            `json:"email"`
	Invoices  bool              `json:"invoices"`
	Only      bool              `json:"only"`
	Quotes    bool              `json:"quotes"`
	Reminders bool              `json:"reminders"`
	Sent      []sendingResponse `json:"sent"`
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
// shows that invoice.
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

// answer is the page for customer c, as each of its endpoints answers.
func (h *Handler) answer(gc *gin.Context, c *models.Customer) {
	sent, err := h.mail.SentTo(gc.Request.Context(), c.ID, sentShown)
	if err != nil {
		response.Fail(gc, err)
		return
	}
	mine := slices.ContainsFunc(c.SendTo, func(a string) bool { return strings.EqualFold(a, c.Email) })
	out := emailsResponse{
		Email: c.Email, Invoices: mine, Only: mine && len(c.SendTo) == 1, Quotes: !c.QuotesOff,
		Reminders: !c.RemindersOff,
		Sent:      make([]sendingResponse, 0, len(sent)),
	}
	for _, s := range sent {
		out.Sent = append(out.Sent, sendingResponse{
			ID: s.ID, Template: s.Template, Subject: s.Subject, At: s.At, To: s.To, Status: s.Status,
		})
	}
	response.OK(gc, out)
}
