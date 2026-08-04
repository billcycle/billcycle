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

// Package activity is admin's Activity: who did what, staff, customers and
// BillCycle itself, newest first, for whoever is asking why something
// changed. Entries are read here and never written: each was written by the
// service that made its change.
package activity

import (
	"encoding/json"
	"time"

	activitysvc "github.com/billcycle/billcycle/services/activity"
)

// Handler serves Activity.
type Handler struct {
	activity *activitysvc.Service
}

// NewHandler returns the handler.
func NewHandler(a *activitysvc.Service) *Handler { return &Handler{activity: a} }

// entryResponse is one entry as the page lists it. Details are what the
// action's words need, by the names the action gave them, and the page also
// opens them, a setting's value before and after included.
type entryResponse struct {
	ID         uint64    `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
	// ActorKind is staff, customer or system, and ActorName the name they
	// had when they acted.
	ActorKind string `json:"actor_kind"`
	ActorName string `json:"actor_name"`
	// ActorUsername and ActorRole are the member of staff's as they are now,
	// for the filter and the panel; empty for anybody else, and for somebody
	// no longer on the team.
	ActorUsername string `json:"actor_username"`
	ActorRole     string `json:"actor_role"`
	Action        string `json:"action"`
	// Area is the part of the business it is in: sign_ins, settings,
	// invoices, customers, products, or other for an action no area names.
	Area    string          `json:"area"`
	Details json.RawMessage `json:"details"`
	// Customer is the customer it concerns, as they are now, for the page
	// to lead to; null for none.
	Customer *customerResponse `json:"customer"`
	// Product is the product it is about, as it is now, for the page to
	// lead to; null for none.
	Product *productResponse `json:"product"`
	// Invoice is the invoice it is about, as it is now, for the page to
	// lead to: a draft to its editor, a sent one to its page. Null for none,
	// and for one deleted since.
	Invoice *invoiceResponse `json:"invoice"`
	// Subscription is the subscription it is about, as it is now, for the
	// page to lead to; null for none.
	Subscription *subscriptionResponse `json:"subscription"`
	// CreditNote is the credit note it is about, for the page to lead to;
	// null for none.
	CreditNote *creditNoteResponse `json:"credit_note"`
	// Quote is the quote it is about, for the page to lead to; null for
	// none, and for a draft deleted since.
	Quote *quoteResponse `json:"quote"`
	// Project is the project it is about, as it is now, for the page to
	// lead to; null for none.
	Project *projectResponse `json:"project"`
	// IPAddress is the address the request came from; empty for what
	// BillCycle did by itself.
	IPAddress string `json:"ip_address"`
}

type customerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type productResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// invoiceResponse is an invoice an entry is about: its number, empty on a
// draft, and its status.
type invoiceResponse struct {
	ID     uint64 `json:"id"`
	Number string `json:"number"`
	Status string `json:"status"`
}

// subscriptionResponse is a subscription an entry is about, by its ID and
// its name.
type subscriptionResponse struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// creditNoteResponse is a credit note an entry is about, by its number.
type creditNoteResponse struct {
	Number string `json:"number"`
}

// quoteResponse is a quote an entry is about, by its number, and where it
// stands now: a draft's entry leads to its editor.
type quoteResponse struct {
	Number string `json:"number"`
	Status string `json:"status"`
}

// projectResponse is a project an entry is about, by its ID and its name.
type projectResponse struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

func newEntryResponse(e *activitysvc.Entry) entryResponse {
	// The details are written as a JSON object (services/audit), and sent
	// as they are; an entry whose details are not one has none to give.
	details := json.RawMessage(e.Details)
	if !json.Valid(details) {
		details = json.RawMessage("{}")
	}
	out := entryResponse{
		ID: e.ID, OccurredAt: e.OccurredAt, ActorKind: e.ActorKind, ActorName: e.ActorName,
		ActorUsername: e.ActorUsername, ActorRole: e.ActorRole, Action: e.Action, Area: activitysvc.AreaOf(e.Action),
		Details: details, IPAddress: e.IPAddress,
	}
	if e.CustomerSlug != "" {
		out.Customer = &customerResponse{Slug: e.CustomerSlug, Name: e.CustomerName}
	}
	if e.ProductSlug != "" {
		out.Product = &productResponse{Slug: e.ProductSlug, Name: e.ProductName}
	}
	if e.InvoiceID != 0 {
		out.Invoice = &invoiceResponse{ID: e.InvoiceID, Number: e.InvoiceNumber, Status: e.InvoiceStatus}
	}
	if e.SubscriptionID != 0 {
		out.Subscription = &subscriptionResponse{ID: e.SubscriptionID, Name: e.SubscriptionName}
	}
	if e.CreditNoteNumber != "" {
		out.CreditNote = &creditNoteResponse{Number: e.CreditNoteNumber}
	}
	if e.QuoteNumber != "" {
		out.Quote = &quoteResponse{Number: e.QuoteNumber, Status: e.QuoteStatus}
	}
	if e.ProjectID != 0 {
		out.Project = &projectResponse{ID: e.ProjectID, Name: e.ProjectName}
	}
	return out
}

// choicesResponse is what the filters offer: the people who have acted, by
// username and name; whether BillCycle and customers have; and the areas
// with entries, in the page's order.
type choicesResponse struct {
	People    []personResponse `json:"people"`
	BillCycle bool             `json:"billcycle"`
	Customers bool             `json:"customers"`
	Areas     []string         `json:"areas"`
}

type personResponse struct {
	Username string `json:"username"`
	Name     string `json:"name"`
}
