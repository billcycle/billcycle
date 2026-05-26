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

// Package search is what admin's search box finds: the customers, the
// invoices, the quotes, the payments and the subscriptions what is typed is
// found in, a customer to offer when it is found in nothing, and what each
// record somebody opened lately is now.
package search

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/subscriptions"
)

const (
	// PerGroup is how many of each kind a search shows, as the drawing's
	// groups do, best first; a line under them leads to the rest.
	PerGroup = 3
	// MaxQuery is the longest search, in characters. Nobody types more into
	// a search box, and a search for more is work for nothing.
	MaxQuery = 100
	// MaxOpened is how many records opened lately are asked about at once:
	// the box shows four, and keeps a few more in case some have gone.
	MaxOpened = 10
)

// The kinds of record a reference to one opened lately names.
const (
	// KindCustomer is a customer, by their address name: customer:harbor-pine-dental.
	KindCustomer = "customer"
	// KindInvoice is an invoice, by its ID, which it keeps when a draft is
	// sent and numbered: invoice:12.
	KindInvoice = "invoice"
	// KindPayment is a payment, by its number, which it has from the moment
	// it is recorded: payment:PAY-2026-0414.
	KindPayment = "payment"
	// KindQuote is a quote, by its number, which it has from its first save:
	// quote:QUO-2026-0093.
	KindQuote = "quote"
)

// Customers are the business's customers (customers.Service).
type Customers interface {
	Find(ctx context.Context, text string, limit int) ([]models.Customer, int64, error)
	Nearest(ctx context.Context, text string) (*models.Customer, error)
	BySlugs(ctx context.Context, slugs []string) ([]models.Customer, error)
}

// Invoices are the invoices (invoices.Service).
type Invoices interface {
	Find(ctx context.Context, text string, limit int) (invoices.Found, error)
	Owed(ctx context.Context, customers []uint64) (map[uint64][]invoices.Owed, error)
	ByIDs(ctx context.Context, ids []uint64) ([]invoices.Listed, error)
	Today() string
}

// Payments are the payments, and autopay's tries at the invoices
// (payments.Service).
type Payments interface {
	Search(ctx context.Context, text string, limit int) (payments.Hits, error)
	ByNumbers(ctx context.Context, numbers []string) ([]payments.Hit, error)
	SearchTries(ctx context.Context, text string, limit int) (payments.TriedHits, error)
	NextTries(invs []models.Invoice) map[uint64]string
}

// Subscriptions are the subscriptions (subscriptions.Service).
type Subscriptions interface {
	List(ctx context.Context, o subscriptions.ListOptions) ([]subscriptions.Listed, int64, error)
}

// Quotes are the quotes (quotes.Service).
type Quotes interface {
	List(ctx context.Context, o quotes.ListOptions) ([]quotes.Listed, int64, error)
	ByNumbers(ctx context.Context, numbers []string) ([]quotes.Listed, error)
}

// Service finds what the search box shows.
type Service struct {
	customers     Customers
	invoices      Invoices
	payments      Payments
	subscriptions Subscriptions
	quotes        Quotes
}

// New returns the service.
func New(c Customers, i Invoices, p Payments, subs Subscriptions, q Quotes) *Service {
	return &Service{customers: c, invoices: i, payments: p, subscriptions: subs, quotes: q}
}

// Customer is a customer the box shows, with what they owe in each currency,
// empty when nothing.
type Customer struct {
	Customer models.Customer
	Owed     []invoices.Owed
}

// Results is what a search finds: up to PerGroup customers, invoices,
// quotes, payments and subscriptions, the customers and the invoices the
// best first, the quotes and the payments the latest, and the subscriptions
// in the order their list keeps, the next to run first and those ended last,
// and how many of each there are in all; InvoicesOf, the customer whose invoices those found all
// are, when they are all of theirs; and, when nothing is found, Suggestion,
// the customer whose name is nearest what was typed, or nil. Today is the
// business's day, which each invoice's standing is worked out on. Tries are
// autopay's tries the bank declined at the invoices whose numbers were
// typed, the latest PerGroup, and TriesTotal how many there are; NextTries
// are the days autopay tries the invoices found next, by their ids, for
// those it retries.
type Results struct {
	Customers          []Customer
	CustomersTotal     int64
	Invoices           []invoices.Listed
	InvoicesTotal      int64
	InvoicesOf         *models.Customer
	Quotes             []quotes.Listed
	QuotesTotal        int64
	Payments           []payments.Hit
	PaymentsTotal      int64
	Subscriptions      []subscriptions.Listed
	SubscriptionsTotal int64
	Suggestion         *models.Customer
	Today              string
	Tries              []payments.FailedTry
	TriesTotal         int64
	NextTries          map[uint64]string
}

// Search finds text among the customers, the invoices, the quotes, the
// payments and the subscriptions. The quotes are found as their list finds
// them, whenever they are dated, and the subscriptions by what they bill for
// and their customer's name, as theirs does, so that the box's line to the
// rest leads to a list of the same ones. Nothing typed finds nothing.
func (s *Service) Search(ctx context.Context, text string) (Results, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > MaxQuery {
		return Results{}, apierr.Validation("A search is at most %d characters.", MaxQuery).
			WithDetails(map[string]any{"field": "q"})
	}
	out := Results{
		Customers: []Customer{}, Invoices: []invoices.Listed{}, Quotes: []quotes.Listed{}, Payments: []payments.Hit{},
		Subscriptions: []subscriptions.Listed{}, Today: s.invoices.Today(),
		Tries: []payments.FailedTry{}, NextTries: map[uint64]string{},
	}
	if text == "" {
		return out, nil
	}
	found, total, err := s.customers.Find(ctx, text, PerGroup)
	if err != nil {
		return Results{}, err
	}
	if out.Customers, err = s.owing(ctx, found); err != nil {
		return Results{}, err
	}
	out.CustomersTotal = total
	inv, err := s.invoices.Find(ctx, text, PerGroup)
	if err != nil {
		return Results{}, err
	}
	out.Invoices, out.InvoicesTotal, out.InvoicesOf = inv.Invoices, inv.Total, inv.Of
	if out.Quotes, out.QuotesTotal, err = s.quotes.List(ctx,
		quotes.ListOptions{Query: text, When: quotes.WhenAnyTime, Limit: PerGroup}); err != nil {
		return Results{}, err
	}
	paid, err := s.payments.Search(ctx, text, PerGroup)
	if err != nil {
		return Results{}, err
	}
	out.Payments, out.PaymentsTotal = paid.Payments, paid.Total
	if out.Subscriptions, out.SubscriptionsTotal, err = s.subscriptions.List(ctx,
		subscriptions.ListOptions{Query: text, Limit: PerGroup}); err != nil {
		return Results{}, err
	}
	tried, err := s.payments.SearchTries(ctx, text, PerGroup)
	if err != nil {
		return Results{}, err
	}
	out.Tries, out.TriesTotal = tried.Tries, tried.Total
	out.NextTries = s.nextTries(out.Invoices)
	// A name is offered only when nothing at all is found: a check's number
	// that finds its payment has found what was looked for.
	if out.CustomersTotal == 0 && out.InvoicesTotal == 0 && out.QuotesTotal == 0 && out.PaymentsTotal == 0 &&
		out.SubscriptionsTotal == 0 && out.TriesTotal == 0 {
		if out.Suggestion, err = s.customers.Nearest(ctx, text); err != nil {
			return Results{}, err
		}
	}
	return out, nil
}

// owing is the customers with what each owes.
func (s *Service) owing(ctx context.Context, found []models.Customer) ([]Customer, error) {
	ids := make([]uint64, 0, len(found))
	for _, c := range found {
		ids = append(ids, c.ID)
	}
	owed, err := s.invoices.Owed(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Customer, 0, len(found))
	for _, c := range found {
		out = append(out, Customer{Customer: c, Owed: append([]invoices.Owed{}, owed[c.ID]...)})
	}
	return out, nil
}

// nextTries are the days autopay tries the invoices of listed it retries
// next, by their ids, which their lines say.
func (s *Service) nextTries(listed []invoices.Listed) map[uint64]string {
	invs := make([]models.Invoice, 0, len(listed))
	for _, l := range listed {
		invs = append(invs, l.Invoice)
	}
	return s.payments.NextTries(invs)
}

// Opened is a record somebody opened lately, as it is now: a customer, an
// invoice, a quote or a payment, whichever the reference named.
type Opened struct {
	Kind     string
	Customer *Customer
	Invoice  *invoices.Listed
	Quote    *quotes.Listed
	Payment  *payments.Hit
}

// Lately is what the records opened lately are now, in the order they were
// asked about, with the business's day for the invoices' and the quotes'
// standings, and the days autopay tries the invoices among them it retries
// next, by their ids.
type Lately struct {
	Items     []Opened
	Today     string
	NextTries map[uint64]string
}

// ref is a reference to a record opened lately, read: key is a customer's
// slug or a quote's or a payment's number, id an invoice's.
type ref struct {
	kind, key string
	id        uint64
}

// Opened says what each record named by refs is now, in their order, each
// reference being "customer:<slug>", "invoice:<id>", "quote:<number>" or
// "payment:<number>".
// The browser keeps the references, and asks: what each was when it was
// opened would be out of date (a balance paid since, a draft since sent). A
// record gone since, or never there, is left out, as is a second reference
// to one.
func (s *Service) Opened(ctx context.Context, refs []string) (Lately, error) {
	if len(refs) > MaxOpened {
		return Lately{}, apierr.Validation("At most %d records opened lately are asked about at once, not %d.",
			MaxOpened, len(refs)).WithDetails(map[string]any{"field": "r"})
	}
	read := make([]ref, 0, len(refs))
	var slugs, numbers, quoted []string
	var ids []uint64
	for _, raw := range refs {
		kind, key, _ := strings.Cut(raw, ":")
		switch kind {
		case KindCustomer:
			if key != "" {
				read = append(read, ref{kind: kind, key: key})
				slugs = append(slugs, key)
				continue
			}
		case KindPayment:
			if key != "" {
				read = append(read, ref{kind: kind, key: key})
				numbers = append(numbers, key)
				continue
			}
		case KindQuote:
			if key != "" {
				read = append(read, ref{kind: kind, key: key})
				quoted = append(quoted, key)
				continue
			}
		case KindInvoice:
			if id, err := strconv.ParseUint(key, 10, 64); err == nil && id > 0 {
				read = append(read, ref{kind: kind, id: id})
				ids = append(ids, id)
				continue
			}
		}
		return Lately{}, apierr.Validation("%q names no record: it is customer:<slug>, invoice:<id>, "+
			"quote:<number> or payment:<number>.", raw).
			WithDetails(map[string]any{"field": "r"})
	}
	customers, err := s.customers.BySlugs(ctx, slugs)
	if err != nil {
		return Lately{}, err
	}
	people, err := s.owing(ctx, customers)
	if err != nil {
		return Lately{}, err
	}
	bySlug := make(map[string]*Customer, len(people))
	for i := range people {
		bySlug[people[i].Customer.Slug] = &people[i]
	}
	listed, err := s.invoices.ByIDs(ctx, ids)
	if err != nil {
		return Lately{}, err
	}
	byID := make(map[uint64]*invoices.Listed, len(listed))
	for i := range listed {
		byID[listed[i].Invoice.ID] = &listed[i]
	}
	found, err := s.quotes.ByNumbers(ctx, quoted)
	if err != nil {
		return Lately{}, err
	}
	byQuote := make(map[string]*quotes.Listed, len(found))
	for i := range found {
		byQuote[found[i].Quote.Number] = &found[i]
	}
	paid, err := s.payments.ByNumbers(ctx, numbers)
	if err != nil {
		return Lately{}, err
	}
	byNumber := make(map[string]*payments.Hit, len(paid))
	for i := range paid {
		byNumber[paid[i].Payment.Number] = &paid[i]
	}
	out := Lately{Items: []Opened{}, Today: s.invoices.Today(), NextTries: s.nextTries(listed)}
	var seen []ref
	for _, r := range read {
		if slices.Contains(seen, r) {
			continue
		}
		seen = append(seen, r)
		switch {
		case r.kind == KindCustomer && bySlug[r.key] != nil:
			out.Items = append(out.Items, Opened{Kind: r.kind, Customer: bySlug[r.key]})
		case r.kind == KindInvoice && byID[r.id] != nil:
			out.Items = append(out.Items, Opened{Kind: r.kind, Invoice: byID[r.id]})
		case r.kind == KindQuote && byQuote[r.key] != nil:
			out.Items = append(out.Items, Opened{Kind: r.kind, Quote: byQuote[r.key]})
		case r.kind == KindPayment && byNumber[r.key] != nil:
			out.Items = append(out.Items, Opened{Kind: r.kind, Payment: byNumber[r.key]})
		}
	}
	return out, nil
}
