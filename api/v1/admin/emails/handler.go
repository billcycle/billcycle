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
// became of it, for staff to answer "did they get it?" and see why one did
// not go. What an email said is not kept once it is done with, only its
// subject and the server's answers.
package emails

import (
	"context"
	"time"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
)

// comingUpWithin is how far ahead Coming up looks, as the drawing has it:
// "the next 14 days".
const comingUpWithin = 14 * 24 * time.Hour

// Scheduled is where Coming up finds the invoices scheduled to be sent, and
// writes when each goes where the business is (services/invoices).
type Scheduled interface {
	ComingUp(ctx context.Context, within time.Duration) ([]invoices.Upcoming, error)
	Local(t time.Time) string
}

// Handler serves Emails.
type Handler struct {
	mail      *mail.Service
	scheduled Scheduled
}

// NewHandler returns the handler.
func NewHandler(m *mail.Service, s Scheduled) *Handler { return &Handler{mail: m, scheduled: s} }

// comingUpResponse is something BillCycle will send in the next 14 days, as
// Coming up lists it: what it is (Kind), when it goes, as a moment and as a
// day and time where the business is (2026-12-09T08:00), and how many emails
// it sends. So far that is only invoice, a draft scheduled to be sent, with
// the draft it sends (DraftID), who it is to, what it is for and what it
// comes to; reminders and subscriptions join as they are built.
type comingUpResponse struct {
	Kind     string           `json:"kind"`
	SendAt   time.Time        `json:"send_at"`
	Local    string           `json:"local"`
	Emails   int              `json:"emails"`
	DraftID  uint64           `json:"draft_id"`
	Customer customerResponse `json:"customer"`
	Title    string           `json:"title"`
	Total    int64            `json:"total"`
	Currency string           `json:"currency"`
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
	CreatedAt time.Time  `json:"created_at"`
}

func newEmailResponse(e *models.Email) emailResponse {
	return emailResponse{
		ID: e.ID, Template: e.Template, Language: e.Language, ToName: e.ToName, ToAddress: e.ToAddress,
		StaffID: e.StaffID, Subject: e.Subject, Status: e.Status, Attempts: e.Attempts,
		NextAttemptAt: e.NextAttemptAt, ExpiresAt: e.ExpiresAt, LastError: e.LastError,
		SentAt: e.SentAt, CreatedAt: e.CreatedAt,
	}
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
// those waiting to send, the Outbox's; and those that failed.
type countsResponse struct {
	All    int64 `json:"all"`
	Queued int64 `json:"queued"`
	Failed int64 `json:"failed"`
}

// emailDetailResponse is one email, its message ID at the mail server, and
// each try at sending it, the first first.
type emailDetailResponse struct {
	emailResponse
	// MessageID is the Message-ID it was sent with, by which the mail
	// server's own log finds it; "" until it is sent.
	MessageID string        `json:"message_id"`
	Tries     []tryResponse `json:"tries"`
}

// tryResponse is one try at sending an email, and what the server answered.
type tryResponse struct {
	At time.Time `json:"at"`
	// Result is sent, retry (tried again later) or failed.
	Result string `json:"result"`
	Reply  string `json:"reply"`
}
