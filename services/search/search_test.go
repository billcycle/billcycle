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

package search_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/search"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// customers stands in for the customer service: what it finds, the name it
// offers, and the customers it has by address name, or the failure of each.
type customers struct {
	found      []models.Customer
	total      int64
	findErr    error
	nearest    *models.Customer
	nearestErr error
	slugsErr   error
	all        []models.Customer
	// asked records what each method was asked, for a test to read.
	asked []string
}

func (c *customers) Find(_ context.Context, text string, limit int) ([]models.Customer, int64, error) {
	c.asked = append(c.asked, "find "+text)
	if limit != search.PerGroup {
		return nil, 0, errors.New("asked for a group of the wrong size")
	}
	return c.found, c.total, c.findErr
}

func (c *customers) Nearest(_ context.Context, text string) (*models.Customer, error) {
	c.asked = append(c.asked, "nearest "+text)
	return c.nearest, c.nearestErr
}

func (c *customers) BySlugs(_ context.Context, slugs []string) ([]models.Customer, error) {
	c.asked = append(c.asked, "slugs "+strings.Join(slugs, ","))
	var out []models.Customer
	for _, x := range c.all {
		if slices.Contains(slugs, x.Slug) {
			out = append(out, x)
		}
	}
	return out, c.slugsErr
}

// bills stands in for the invoice service.
type bills struct {
	found   invoices.Found
	findErr error
	owed    map[uint64][]invoices.Owed
	owedErr error
	all     []invoices.Listed
	idsErr  error
	asked   []string
}

func (b *bills) Find(_ context.Context, text string, _ int) (invoices.Found, error) {
	b.asked = append(b.asked, "find "+text)
	return b.found, b.findErr
}

func (b *bills) Owed(_ context.Context, ids []uint64) (map[uint64][]invoices.Owed, error) {
	return b.owed, b.owedErr
}

func (b *bills) ByIDs(_ context.Context, ids []uint64) ([]invoices.Listed, error) {
	var out []invoices.Listed
	for _, l := range b.all {
		if slices.Contains(ids, l.Invoice.ID) {
			out = append(out, l)
		}
	}
	return out, b.idsErr
}

func (b *bills) Today() string { return "2026-12-08" }

// paid stands in for the payment service: its tries are autopay's declined
// at the invoices, and next the days it tries invoices next, by their ids.
type paid struct {
	hits     payments.Hits
	findErr  error
	all      []payments.Hit
	numsErr  error
	tries    payments.TriedHits
	triesErr error
	next     map[uint64]string
	asked    []string
}

func (p *paid) Search(_ context.Context, text string, limit int) (payments.Hits, error) {
	p.asked = append(p.asked, "find "+text)
	if limit != search.PerGroup {
		return payments.Hits{}, errors.New("asked for a group of the wrong size")
	}
	return p.hits, p.findErr
}

func (p *paid) SearchTries(_ context.Context, text string, limit int) (payments.TriedHits, error) {
	p.asked = append(p.asked, "tries "+text)
	if limit != search.PerGroup {
		return payments.TriedHits{}, errors.New("asked for a group of the wrong size")
	}
	return p.tries, p.triesErr
}

// NextTries answers with the days of next for the invoices given, as the
// payment service has them for those autopay retries.
func (p *paid) NextTries(invs []models.Invoice) map[uint64]string {
	out := map[uint64]string{}
	for _, inv := range invs {
		if day, ok := p.next[inv.ID]; ok {
			out[inv.ID] = day
		}
	}
	return out
}

func (p *paid) ByNumbers(_ context.Context, numbers []string) ([]payments.Hit, error) {
	var out []payments.Hit
	for _, l := range p.all {
		if slices.Contains(numbers, l.Payment.Number) {
			out = append(out, l)
		}
	}
	return out, p.numsErr
}

// recurring stands in for the subscription service: the subscriptions its
// list finds, or its failure.
type recurring struct {
	found   []subscriptions.Listed
	total   int64
	findErr error
	asked   []string
}

func (r *recurring) List(_ context.Context, o subscriptions.ListOptions) ([]subscriptions.Listed, int64, error) {
	r.asked = append(r.asked, "find "+o.Query)
	if o != (subscriptions.ListOptions{Query: o.Query, Limit: search.PerGroup}) {
		return nil, 0, errors.New("asked for another list than the first of every subscription found")
	}
	return r.found, r.total, r.findErr
}

// quoted stands in for the quote service: the quotes its list finds, every
// quote there is for those asked for by number, or its failures.
type quoted struct {
	found   []quotes.Listed
	total   int64
	all     []quotes.Listed
	findErr error
	numsErr error
	asked   []string
}

func (q *quoted) List(_ context.Context, o quotes.ListOptions) ([]quotes.Listed, int64, error) {
	q.asked = append(q.asked, "find "+o.Query)
	if o != (quotes.ListOptions{Query: o.Query, When: quotes.WhenAnyTime, Limit: search.PerGroup}) {
		return nil, 0, errors.New("asked for another list than the first of every quote found, whenever dated")
	}
	return q.found, q.total, q.findErr
}

func (q *quoted) ByNumbers(_ context.Context, numbers []string) ([]quotes.Listed, error) {
	var out []quotes.Listed
	for _, l := range q.all {
		if slices.Contains(numbers, l.Quote.Number) {
			out = append(out, l)
		}
	}
	return out, q.numsErr
}

var (
	harbor = models.Customer{ID: 1, Slug: "harbor-pine-dental", Name: "Harbor & Pine Dental"}
	pine   = models.Customer{ID: 2, Slug: "pine-harbor-supply", Name: "Pine Harbor Supply"}
	number = "INV-2026-0406"
	sent   = invoices.Listed{Invoice: models.Invoice{ID: 12, Number: &number, Title: "Workstations"}, Customer: harbor}
	draft  = invoices.Listed{Invoice: models.Invoice{ID: 13, Title: "Portal integration"}, Customer: harbor}
	office = quotes.Listed{Quote: models.Quote{ID: 4, Number: "QUO-2026-0090", Title: "Second office"}, Customer: harbor}
	care   = subscriptions.Listed{
		Subscription: models.Subscription{ID: 3, CustomerID: harbor.ID, Name: "Website care"}, Customer: harbor,
	}
	tried = payments.FailedTry{
		AutopayTry: payments.AutopayTry{Attempt: 2, Status: models.TryFailed}, Invoice: "INV-2026-0434", Customer: harbor,
	}
	check = payments.Hit{
		Listed: payments.Listed{
			Payment: models.Payment{ID: 7, Number: "PAY-2026-0414", Amount: 115625}, Customer: harbor,
		},
		Invoices: []string{"INV-2026-0406"},
	}
)

func refused(t *testing.T, err error, field string) {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Code != apierr.CodeValidation || e.Details["field"] != field {
		t.Errorf("err = %v, want it refused for %s", err, field)
	}
}

// A search finds what is typed among the customers, with what each owes, and
// among the invoices, saying whose they all are when they are, and the days
// autopay tries those it retries next; among the payments, the
// subscriptions, and autopay's tries at the invoices; nothing typed finds
// nothing, and a search longer than anybody types is refused.
func TestSearch(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		c := &customers{found: []models.Customer{harbor, pine}, total: 5}
		b := &bills{
			found: invoices.Found{Invoices: []invoices.Listed{sent, draft}, Total: 14, Of: &harbor},
			owed:  map[uint64][]invoices.Owed{harbor.ID: {{Currency: "USD", Total: 429480}}},
		}
		p := &paid{
			hits:  payments.Hits{Payments: []payments.Hit{check}, Total: 4},
			tries: payments.TriedHits{Tries: []payments.FailedTry{tried}, Total: 2},
			next:  map[uint64]string{12: "2026-12-09", 99: "2026-12-10"},
		}
		rr := &recurring{found: []subscriptions.Listed{care}, total: 2}
		qq := &quoted{found: []quotes.Listed{office}, total: 3}
		r, err := search.New(c, b, p, rr, qq).Search(t.Context(), "  harbor ")
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Customers) != 2 || r.CustomersTotal != 5 || r.Customers[0].Customer.Name != harbor.Name ||
			!slices.Equal(r.Customers[0].Owed, []invoices.Owed{{Currency: "USD", Total: 429480}}) {
			t.Errorf("customers = %+v of %d, want both, Harbor owing $4,294.80", r.Customers, r.CustomersTotal)
		}
		if r.Customers[1].Owed == nil || len(r.Customers[1].Owed) != 0 {
			t.Errorf("Pine Harbor owes %v, want an empty list", r.Customers[1].Owed)
		}
		if len(r.Invoices) != 2 || r.InvoicesTotal != 14 || r.InvoicesOf != &harbor {
			t.Errorf("invoices = %d of %d, all of %v, want 2 of 14, all Harbor's", len(r.Invoices), r.InvoicesTotal,
				r.InvoicesOf)
		}
		if len(r.Quotes) != 1 || r.QuotesTotal != 3 || r.Quotes[0].Quote.Number != "QUO-2026-0090" {
			t.Errorf("quotes = %+v of %d, want the second office's of 3", r.Quotes, r.QuotesTotal)
		}
		if len(r.Payments) != 1 || r.PaymentsTotal != 4 || r.Payments[0].Payment.Number != "PAY-2026-0414" {
			t.Errorf("payments = %+v of %d, want the check of 4", r.Payments, r.PaymentsTotal)
		}
		if len(r.Subscriptions) != 1 || r.SubscriptionsTotal != 2 || r.Subscriptions[0].Subscription.ID != 3 {
			t.Errorf("subscriptions = %+v of %d, want Website care of 2", r.Subscriptions, r.SubscriptionsTotal)
		}
		if len(r.Tries) != 1 || r.TriesTotal != 2 || r.Tries[0].Attempt != 2 ||
			len(r.NextTries) != 1 || r.NextTries[12] != "2026-12-09" {
			t.Errorf("tries = %+v of %d, next %v, want the second of 2, and the invoice found's next", r.Tries,
				r.TriesTotal, r.NextTries)
		}
		if r.Suggestion != nil || r.Today != "2026-12-08" {
			t.Errorf("suggestion %v on %s, want none, on the business's day", r.Suggestion, r.Today)
		}
		if want := []string{"find harbor"}; !slices.Equal(c.asked, want) || !slices.Equal(b.asked, want) ||
			!slices.Equal(p.asked, []string{"find harbor", "tries harbor"}) || !slices.Equal(rr.asked, want) ||
			!slices.Equal(qq.asked, want) {
			t.Errorf("asked %q, %q, %q, %q and %q, want the search trimmed and nothing offered", c.asked, b.asked,
				p.asked, rr.asked, qq.asked)
		}
	})

	t.Run("nothing found offers the nearest name", func(t *testing.T) {
		c := &customers{nearest: &harbor}
		r, err := search.New(c, &bills{}, &paid{}, &recurring{}, &quoted{}).Search(t.Context(), "harbro")
		if err != nil {
			t.Fatal(err)
		}
		if r.Suggestion != &harbor || r.Customers == nil {
			t.Errorf("results = %+v, want Harbor offered", r)
		}
		if !slices.Contains(c.asked, "nearest harbro") {
			t.Errorf("asked %q, want the nearest name asked for", c.asked)
		}
	})

	t.Run("an invoice found offers nothing", func(t *testing.T) {
		c := &customers{nearest: &harbor}
		r, err := search.New(c, &bills{found: invoices.Found{Invoices: []invoices.Listed{sent}, Total: 1}}, &paid{}, &recurring{}, &quoted{}).
			Search(t.Context(), "0406")
		if err != nil || r.Suggestion != nil || slices.Contains(c.asked, "nearest 0406") {
			t.Errorf("Search(0406) = %+v, %v, asked %q, want no name offered", r, err, c.asked)
		}
	})

	t.Run("a quote found offers nothing", func(t *testing.T) {
		c := &customers{nearest: &harbor}
		r, err := search.New(c, &bills{}, &paid{}, &recurring{}, &quoted{found: []quotes.Listed{office}, total: 1}).
			Search(t.Context(), "office")
		if err != nil || r.Suggestion != nil || slices.Contains(c.asked, "nearest office") {
			t.Errorf("Search(office) = %+v, %v, asked %q, want no name offered", r, err, c.asked)
		}
	})

	t.Run("a payment found offers nothing", func(t *testing.T) {
		c := &customers{nearest: &harbor}
		r, err := search.New(c, &bills{}, &paid{hits: payments.Hits{Payments: []payments.Hit{check}, Total: 1}}, &recurring{}, &quoted{}).
			Search(t.Context(), "3134")
		if err != nil || r.Suggestion != nil || slices.Contains(c.asked, "nearest 3134") {
			t.Errorf("Search(3134) = %+v, %v, asked %q, want no name offered", r, err, c.asked)
		}
	})

	t.Run("a subscription found offers nothing", func(t *testing.T) {
		c := &customers{nearest: &harbor}
		r, err := search.New(c, &bills{}, &paid{}, &recurring{found: []subscriptions.Listed{care}, total: 1},
			&quoted{}).Search(t.Context(), "website")
		if err != nil || r.Suggestion != nil || slices.Contains(c.asked, "nearest website") {
			t.Errorf("Search(website) = %+v, %v, asked %q, want no name offered", r, err, c.asked)
		}
	})

	t.Run("a try found offers nothing", func(t *testing.T) {
		c := &customers{nearest: &harbor}
		p := &paid{tries: payments.TriedHits{Tries: []payments.FailedTry{tried}, Total: 1}}
		r, err := search.New(c, &bills{}, p, &recurring{}, &quoted{}).Search(t.Context(), "0434")
		if err != nil || r.Suggestion != nil || slices.Contains(c.asked, "nearest 0434") {
			t.Errorf("Search(0434) = %+v, %v, asked %q, want no name offered", r, err, c.asked)
		}
	})

	t.Run("nothing typed", func(t *testing.T) {
		c, b, p, rr, qq := &customers{}, &bills{}, &paid{}, &recurring{}, &quoted{}
		r, err := search.New(c, b, p, rr, qq).Search(t.Context(), "   ")
		if err != nil || r.Customers == nil || r.Invoices == nil || r.Quotes == nil || r.Payments == nil ||
			r.Subscriptions == nil || r.Tries == nil || r.NextTries == nil ||
			len(c.asked)+len(b.asked)+len(p.asked)+len(rr.asked)+len(qq.asked) != 0 {
			t.Errorf("Search(nothing) = %+v, %v, asked %q %q %q %q %q, want nothing found and nothing asked", r, err,
				c.asked, b.asked, p.asked, rr.asked, qq.asked)
		}
	})

	t.Run("as long as a search may be", func(t *testing.T) {
		_, err := search.New(&customers{}, &bills{}, &paid{}, &recurring{}, &quoted{}).Search(t.Context(), strings.Repeat("é", search.MaxQuery))
		if err != nil {
			t.Errorf("a search of %d characters: %v", search.MaxQuery, err)
		}
	})
	t.Run("longer", func(t *testing.T) {
		_, err := search.New(&customers{}, &bills{}, &paid{}, &recurring{}, &quoted{}).Search(t.Context(),
			strings.Repeat("é", search.MaxQuery+1))
		refused(t, err, "q")
	})

	broken := errors.New("the database went away")
	for name, svc := range map[string]*search.Service{
		"finding customers": search.New(&customers{findErr: broken}, &bills{}, &paid{}, &recurring{}, &quoted{}),
		"what they owe": search.New(&customers{found: []models.Customer{harbor}, total: 1}, &bills{owedErr: broken},
			&paid{}, &recurring{}, &quoted{}),
		"finding invoices":      search.New(&customers{}, &bills{findErr: broken}, &paid{}, &recurring{}, &quoted{}),
		"finding payments":      search.New(&customers{}, &bills{}, &paid{findErr: broken}, &recurring{}, &quoted{}),
		"finding subscriptions": search.New(&customers{}, &bills{}, &paid{}, &recurring{findErr: broken}, &quoted{}),
		"finding quotes":        search.New(&customers{}, &bills{}, &paid{}, &recurring{}, &quoted{findErr: broken}),
		"finding tries":         search.New(&customers{}, &bills{}, &paid{triesErr: broken}, &recurring{}, &quoted{}),
		"the nearest name":      search.New(&customers{nearestErr: broken}, &bills{}, &paid{}, &recurring{}, &quoted{}),
	} {
		t.Run("a failure "+name, func(t *testing.T) {
			if _, err := svc.Search(t.Context(), "harbor"); !errors.Is(err, broken) {
				t.Errorf("err = %v, want the failure passed on", err)
			}
		})
	}
}

// What each record opened lately is now comes back in the order asked, once
// each, without those gone since; a reference that names no record, or more
// of them than the box keeps, is refused.
func TestOpened(t *testing.T) {
	archived := pine
	gone := time.Date(2026, 11, 2, 15, 0, 0, 0, time.UTC)
	archived.ArchivedAt = &gone
	c := &customers{all: []models.Customer{harbor, archived}}
	b := &bills{all: []invoices.Listed{sent, draft}, owed: map[uint64][]invoices.Owed{harbor.ID: {{Currency: "USD", Total: 1}}}}
	svc := search.New(c, b, &paid{all: []payments.Hit{check}, next: map[uint64]string{12: "2026-12-09"}}, &recurring{},
		&quoted{all: []quotes.Listed{office}})

	t.Run("in order, once each, without what is gone", func(t *testing.T) {
		l, err := svc.Opened(t.Context(), []string{
			"invoice:13", "customer:harbor-pine-dental", "quote:QUO-2026-0001", "customer:gone", "invoice:13",
			"payment:PAY-2026-0414", "customer:pine-harbor-supply", "payment:PAY-2026-0999", "invoice:12",
			"quote:QUO-2026-0090",
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, o := range l.Items {
			switch {
			case o.Kind == search.KindCustomer && o.Customer != nil && o.Invoice == nil && o.Quote == nil &&
				o.Payment == nil:
				got = append(got, o.Customer.Customer.Slug)
			case o.Kind == search.KindInvoice && o.Invoice != nil && o.Customer == nil && o.Quote == nil &&
				o.Payment == nil:
				got = append(got, o.Invoice.Invoice.Title)
			case o.Kind == search.KindQuote && o.Quote != nil && o.Customer == nil && o.Invoice == nil &&
				o.Payment == nil:
				got = append(got, o.Quote.Quote.Number)
			case o.Kind == search.KindPayment && o.Payment != nil && o.Customer == nil && o.Invoice == nil &&
				o.Quote == nil:
				got = append(got, o.Payment.Payment.Number)
			default:
				t.Errorf("an item of kind %q with %v and %v", o.Kind, o.Customer, o.Invoice)
			}
		}
		want := []string{
			"Portal integration", "harbor-pine-dental", "PAY-2026-0414", "pine-harbor-supply", "Workstations",
			"QUO-2026-0090",
		}
		if !slices.Equal(got, want) || l.Today != "2026-12-08" || len(l.NextTries) != 1 ||
			l.NextTries[12] != "2026-12-09" {
			t.Errorf("Opened = %q on %s, next %v, want %q", got, l.Today, l.NextTries, want)
		}
		if owed := l.Items[1].Customer.Owed; len(owed) != 1 || owed[0].Total != 1 {
			t.Errorf("Harbor owes %v, want what the invoices say", owed)
		}
	})

	t.Run("nothing asked", func(t *testing.T) {
		l, err := svc.Opened(t.Context(), nil)
		if err != nil || l.Items == nil || len(l.Items) != 0 {
			t.Errorf("Opened(nothing) = %+v, %v, want an empty list", l, err)
		}
	})

	for _, raw := range []string{
		"customer:", "invoice:", "invoice:twelve", "invoice:0", "invoice:-3", "payment:", "quote:", "estimate:4", "harbor",
	} {
		t.Run("refused: "+raw, func(t *testing.T) {
			_, err := svc.Opened(t.Context(), []string{"customer:harbor-pine-dental", raw})
			refused(t, err, "r")
		})
	}
	t.Run("as many as are asked about at once", func(t *testing.T) {
		if _, err := svc.Opened(t.Context(), slices.Repeat([]string{"invoice:12"}, search.MaxOpened)); err != nil {
			t.Errorf("%d references: %v", search.MaxOpened, err)
		}
	})
	t.Run("more", func(t *testing.T) {
		_, err := svc.Opened(t.Context(), slices.Repeat([]string{"invoice:12"}, search.MaxOpened+1))
		refused(t, err, "r")
	})

	broken := errors.New("the database went away")
	for name, svc := range map[string]*search.Service{
		"finding customers": search.New(&customers{slugsErr: broken}, &bills{}, &paid{}, &recurring{}, &quoted{}),
		"what they owe":     search.New(&customers{all: []models.Customer{harbor}}, &bills{owedErr: broken}, &paid{}, &recurring{}, &quoted{}),
		"finding invoices":  search.New(&customers{}, &bills{idsErr: broken}, &paid{}, &recurring{}, &quoted{}),
		"finding payments":  search.New(&customers{}, &bills{}, &paid{numsErr: broken}, &recurring{}, &quoted{}),
		"finding quotes":    search.New(&customers{}, &bills{}, &paid{}, &recurring{}, &quoted{numsErr: broken}),
	} {
		t.Run("a failure "+name, func(t *testing.T) {
			_, err := svc.Opened(t.Context(), []string{"customer:harbor-pine-dental", "invoice:12"})
			if !errors.Is(err, broken) {
				t.Errorf("err = %v, want the failure passed on", err)
			}
		})
	}
}
