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
	"math"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// TopCustomers is how many customers Revenue's Top customers lists, the
// most billed first: eight, as drawn.
const TopCustomers = 8

// Revenue is what was billed and what came in over a period, in one
// currency.
type Revenue struct {
	Of
	// Billed is what the invoices dated in the period come to, sent and not
	// voided since, with the late fees standing on them and before any
	// credit note, as home's chart adds them up. Collected is what payments
	// brought in on the days of the period, whatever went back since and
	// without the processing fee on top, as home counts what was collected.
	// Counted the same way, the two pages say the same of a year.
	Billed    Sum
	Collected Sum
	// Open is what is still owed today on the invoices dated in the period.
	Open int64
	// DaysToPay is how many days the invoices paid in the period took to be
	// paid, on average: from the day each is dated to the day the last of it
	// came in, each invoice counting once, whatever it came to. An invoice
	// autopay paid any of is left out, as autopay pays on the day it is set
	// to, which says nothing of how soon customers pay; so is one no payment
	// paid any of, settled by a credit note. Nil when no invoice is left.
	DaysToPay *float64
	// Months are what each month of the period billed and collected, the
	// first first.
	Months []Month
	// Top are the customers billed the most in the period, TopCustomers of
	// them, the most first.
	Top []Customer
}

// Month is what was billed and what was collected in one month, as
// 2006-01.
type Month struct {
	Month     string
	Billed    int64
	Collected int64
}

// Customer is what a customer was billed over a period, in how many
// invoices, and what they owe today on any invoice in the report's
// currency: the name and the slug their page is at are as they are now.
type Customer struct {
	Slug     string
	Name     string
	Invoices int
	Billed   int64
	Open     int64
}

// Revenue adds up what was billed and what came in over the period named,
// in currency, as the Revenue tab shows them.
func (s *Service) Revenue(ctx context.Context, name, currency string) (Revenue, error) {
	of, err := s.of(ctx, name, currency)
	if err != nil {
		return Revenue{}, err
	}
	p, cur := of.Period, of.Currency
	out := Revenue{Of: of, Months: make([]Month, len(p.Months)), Top: []Customer{}}
	for i, m := range p.Months {
		out.Months[i].Month = m
	}

	billed, err := s.invoices.Billed(ctx, p.From, p.To)
	if err != nil {
		return Revenue{}, err
	}
	customers := map[string]*Customer{}
	for _, b := range billed {
		if b.Currency != cur {
			continue
		}
		out.Billed.add(b.Total)
		if i := inMonth(p.Months, b.IssuedOn); i >= 0 {
			out.Months[i].Billed += b.Total
		}
		c := customers[b.Slug]
		if c == nil {
			c = &Customer{Slug: b.Slug, Name: b.Customer}
			customers[b.Slug] = c
		}
		c.Invoices++
		c.Billed += b.Total
	}

	came, err := s.payments.Received(ctx, p.From, p.To)
	if err != nil {
		return Revenue{}, err
	}
	for _, r := range came {
		if r.Currency != cur {
			continue
		}
		out.Collected.add(r.Amount)
		if i := inMonth(p.Months, r.ReceivedOn); i >= 0 {
			out.Months[i].Collected += r.Amount
		}
	}

	owing, err := s.invoices.Owing(ctx)
	if err != nil {
		return Revenue{}, err
	}
	for _, o := range owing {
		if o.Currency != cur {
			continue
		}
		if o.IssuedOn >= p.From && o.IssuedOn <= p.To {
			out.Open += o.Total
		}
		if c := customers[o.Slug]; c != nil {
			c.Open += o.Total
		}
	}

	top := slices.SortedFunc(maps.Values(customers), func(a, b *Customer) int {
		return cmp.Or(cmp.Compare(b.Billed, a.Billed), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Slug, b.Slug))
	})
	for _, c := range top[:min(len(top), TopCustomers)] {
		out.Top = append(out.Top, *c)
	}

	if out.DaysToPay, err = s.daysToPay(ctx, p, cur); err != nil {
		return Revenue{}, err
	}
	return out, nil
}

// daysToPay is how many days, on average, the invoices in currency paid in
// p took to be paid, to the tenth of a day (Revenue.DaysToPay).
func (s *Service) daysToPay(ctx context.Context, p Period, currency string) (*float64, error) {
	// Each use of the subquery is a statement of its own, as a chained one
	// would carry the second's condition into the first.
	paidBy := func() *gorm.DB {
		return s.db.Model(&models.PaymentAllocation{}).Select("1").
			Joins("JOIN payments ON payments.id = payment_allocations.payment_id").
			Where("payment_allocations.invoice_id = invoices.id")
	}
	var paid []struct{ IssuedOn, PaidOn string }
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).
		Where("invoices.status = ? AND invoices.currency = ? AND invoices.paid_on >= ? AND invoices.paid_on <= ?",
			models.InvoicePaid, currency, p.From, p.To).
		Where("EXISTS (?)", paidBy()).
		Where("NOT EXISTS (?)", paidBy().Where("payments.autopay = ?", true)).
		Select("invoices.issued_on, invoices.paid_on").Scan(&paid).Error; err != nil {
		return nil, fmt.Errorf("find the invoices paid: %w", err)
	}
	if len(paid) == 0 {
		return nil, nil
	}
	total := 0
	for _, i := range paid {
		issued, err := time.Parse(time.DateOnly, i.IssuedOn)
		if err != nil {
			return nil, fmt.Errorf("read the day an invoice is dated: %w", err)
		}
		on, err := time.Parse(time.DateOnly, i.PaidOn)
		if err != nil {
			return nil, fmt.Errorf("read the day an invoice was paid: %w", err)
		}
		// A payment received before the day its invoice is dated took no
		// days, rather than fewer than none.
		total += max(0, int(on.Sub(issued).Hours()/24))
	}
	days := math.Round(float64(total)/float64(len(paid))*10) / 10
	return &days, nil
}
