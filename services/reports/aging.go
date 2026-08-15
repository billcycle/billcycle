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

package reports

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/billcycle/billcycle/services/home"
)

// Spans is how many spans of lateness Aging adds up by: not yet due, then
// 1 to 30 days past due, 31 to 60, 61 to 90, and over 90, as home does.
const Spans = 5

// Aging is what is owed today in one currency, by how late it is: in each
// of home's spans (home.Span), what is owed in all and what of it is
// overdue, as home adds them up, so that the two say the same; the invoices
// overdue, the longest overdue first; and each customer who owes anything,
// in the same spans, the most overdue first.
type Aging struct {
	Of
	Spans       [Spans]Sum
	Outstanding Sum
	Overdue     Sum
	Late        []Late
	Customers   []Owed
}

// Late is an invoice overdue: what it is for, whose it is, by name and the
// slug their page is at, the day it was due, how many days past that it is,
// and what is left to pay of it.
type Late struct {
	Number   string
	Title    string
	Customer string
	Slug     string
	DueOn    string
	Days     int
	Balance  int64
}

// Owed is what a customer owes in each span, what of it is overdue, and
// what in all.
type Owed struct {
	Slug    string
	Name    string
	Spans   [Spans]int64
	Overdue int64
	Total   int64
}

// Aging adds up what is owed today in currency by how late it is, as the
// Aging tab shows it.
func (s *Service) Aging(ctx context.Context, currency string) (Aging, error) {
	today := s.today()
	of, err := s.inCurrency(ctx, Of{Today: today.Format(time.DateOnly)}, currency)
	if err != nil {
		return Aging{}, err
	}
	owing, err := s.invoices.Owing(ctx)
	if err != nil {
		return Aging{}, err
	}
	out := Aging{Of: of, Late: []Late{}, Customers: []Owed{}}
	day := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	customers := map[string]*Owed{}
	// What is owed comes the earliest due first, which is the longest
	// overdue first.
	for _, o := range owing {
		if o.Currency != of.Currency {
			continue
		}
		due, err := time.Parse(time.DateOnly, o.DueOn)
		if err != nil {
			return Aging{}, fmt.Errorf("read %s's due date: %w", o.Number, err)
		}
		days := int(day.Sub(due).Hours() / 24)
		span := home.Span(days)
		out.Spans[span].add(o.Total)
		out.Outstanding.add(o.Total)
		c := customers[o.Slug]
		if c == nil {
			c = &Owed{Slug: o.Slug, Name: o.Customer}
			customers[o.Slug] = c
		}
		c.Spans[span] += o.Total
		c.Total += o.Total
		if days > 0 {
			out.Overdue.add(o.Total)
			c.Overdue += o.Total
			out.Late = append(out.Late, Late{
				Number: o.Number, Title: o.Title, Customer: o.Customer, Slug: o.Slug, DueOn: o.DueOn, Days: days,
				Balance: o.Total,
			})
		}
	}
	for _, c := range slices.SortedFunc(maps.Values(customers), func(a, b *Owed) int {
		return cmp.Or(cmp.Compare(b.Overdue, a.Overdue), cmp.Compare(b.Total, a.Total), cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Slug, b.Slug))
	}) {
		out.Customers = append(out.Customers, *c)
	}
	return out, nil
}
