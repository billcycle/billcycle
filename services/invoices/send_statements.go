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

package invoices

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// Staff send several customers their statements at once from the Aging
// report, whose list by customer is who owes: each is an email of its own,
// in the customer's language and in its template's words, with their PDF
// attached, to every address their invoices go to. To write to one of them
// differently, staff send it from the customer's page (SendStatement).

// MaxStatements is how many customers may be sent their statements in one
// request: each is drawn as it is asked for, and the answer waits for all of
// them. The window sends a longer list a part at a time.
const MaxStatements = 50

// StatementsOffered is what that window opens with: every customer who owes
// anything in Currency, and the days their statements would cover, from From,
// until another is chosen, to Today, each as YYYY-MM-DD where the business
// is.
type StatementsOffered struct {
	Currency  string
	From      string
	Today     string
	Customers []StatementOffered
}

// StatementOffered is one of those customers: what they owe, and what of it
// is overdue; the addresses their invoices go to, which the statement would;
// whether they are archived; and whether they were sent a statement today,
// by which they are passed over (SendStatements).
type StatementOffered struct {
	Slug      string
	Name      string
	Total     int64
	Overdue   int64
	To        []string
	Archived  bool
	SentToday bool
}

// owingCustomer is an invoice owed, as whose it is: the customer, the day it
// is due and what is left to pay of it.
type owingCustomer struct {
	models.Customer
	DueOn string `gorm:"column:due_on"`
	Owed  int64  `gorm:"column:owed"`
}

// StatementsOffered is what the window that sends several customers their
// statements opens with now, for those who owe in currency, the business's
// own when it is empty: the most overdue first, as the Aging report lists
// them.
func (s *Service) StatementsOffered(ctx context.Context, currency string) (StatementsOffered, error) {
	today := s.Today()
	out := StatementsOffered{
		Currency:  cmp.Or(utils.NormalizeCurrency(currency), s.settings.Current().General.Currency),
		From:      startOfLastMonth(today),
		Today:     today,
		Customers: []StatementOffered{},
	}
	if !utils.IsCurrency(out.Currency) {
		return StatementsOffered{}, invalid("currency", "There is no currency %q: it is a code such as USD.", currency)
	}
	had, err := s.hadStatementOn(ctx, today)
	if err != nil {
		return StatementsOffered{}, err
	}
	var owing []owingCustomer
	if err := s.joined(ctx).Where("invoices.status = ? AND invoices.currency = ?", models.InvoiceDue, out.Currency).
		Select("customers.*, invoices.due_on, invoices.total - invoices.amount_paid AS owed").Scan(&owing).Error; err != nil {
		return StatementsOffered{}, fmt.Errorf("find the customers who owe: %w", err)
	}
	at := map[uint64]int{}
	for _, o := range owing {
		i, listed := at[o.ID]
		if !listed {
			i = len(out.Customers)
			at[o.ID] = i
			out.Customers = append(out.Customers, StatementOffered{
				Slug: o.Slug, Name: o.Name, To: invoicedTo(o.Customer), Archived: o.Archived(), SentToday: had[o.ID],
			})
		}
		out.Customers[i].Total += o.Owed
		if o.DueOn < today {
			out.Customers[i].Overdue += o.Owed
		}
	}
	slices.SortFunc(out.Customers, func(a, b StatementOffered) int {
		return cmp.Or(cmp.Compare(b.Overdue, a.Overdue), cmp.Compare(b.Total, a.Total), cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Slug, b.Slug))
	})
	return out, nil
}

// StatementsSent is what sending several customers their statements came to:
// how many were sent theirs, and how many were passed over, having been sent
// one that day already.
type StatementsSent struct {
	Sent  int
	Today int
}

// SendStatements emails each of the customers whose address names are slugs
// their statement, as by chose to: from the day from, or the start of last
// month when it is empty, to today, to every address their invoices go to,
// in the words of its template. An archived customer is sent theirs as
// anybody is.
//
// Choosing several does not look at each, so one sent a statement that day
// already, from their page or with several, is passed over, which the answer
// counts: nobody is sent the same account twice, however often it is asked.
// Whom to write to and from when are checked before anything is sent. Each
// statement is a transaction of its own, so that one sent stays sent whatever
// meets the next. Trouble stops the rest, and is returned; asking again then
// passes over those who have theirs.
func (s *Service) SendStatements(ctx context.Context, by audit.Actor, slugs []string, from string) (StatementsSent, error) {
	switch {
	case len(slugs) == 0:
		return StatementsSent{}, invalid("customers", "Choose who is sent their statement.")
	case len(slugs) > MaxStatements:
		return StatementsSent{}, invalid("customers", "Choose at most %d customers to send statements at once.", MaxStatements)
	}
	today := s.Today()
	from, err := statementFrom(from, today)
	if err != nil {
		return StatementsSent{}, err
	}
	cs, err := s.customersCalled(ctx, slugs)
	if err != nil {
		return StatementsSent{}, err
	}
	had, err := s.hadStatementOn(ctx, today)
	if err != nil {
		return StatementsSent{}, err
	}
	var out StatementsSent
	for _, c := range cs {
		sent := false
		if !had[c.ID] {
			if sent, err = s.sendTheirs(ctx, by, c, from, today); err != nil {
				return out, err
			}
		}
		if sent {
			out.Sent++
		} else {
			out.Today++
		}
	}
	s.log.Info("statements sent", "sent", out.Sent, "today", out.Today, "by", by.Name)
	return out, nil
}

// sendTheirs emails customer c their statement from the day from to today, as
// the window that sends one offers it (StatementEmail), unless they were sent
// one that day meanwhile, and reports whether it did.
func (s *Service) sendTheirs(ctx context.Context, by audit.Actor, c models.Customer, from, today string) (bool, error) {
	subject, message, err := s.statementWords(c, today)
	if err != nil {
		return false, err
	}
	st, err := s.accountOf(ctx, c, from, today)
	if err != nil {
		return false, err
	}
	kept, err := s.sendStatement(ctx, by, c, st, StatementInput{To: invoicedTo(c), Subject: subject, Message: message}, true)
	return kept != nil, err
}

// customersCalled are the customers whose address names are slugs, each once,
// in the order asked. One nobody has is refused.
func (s *Service) customersCalled(ctx context.Context, slugs []string) ([]models.Customer, error) {
	var found []models.Customer
	if err := s.db.WithContext(ctx).Where("slug IN ?", slugs).Find(&found).Error; err != nil {
		return nil, fmt.Errorf("find the customers: %w", err)
	}
	called := make(map[string]models.Customer, len(found))
	for _, c := range found {
		called[c.Slug] = c
	}
	out := make([]models.Customer, 0, len(found))
	for _, slug := range slugs {
		c, ok := called[slug]
		if !ok {
			return nil, apierr.NotFound("There is no customer %q.", slug)
		}
		if !slices.ContainsFunc(out, func(o models.Customer) bool { return o.ID == c.ID }) {
			out = append(out, c)
		}
	}
	return out, nil
}

// hadStatementOn are the customers, by their IDs, who were sent a statement
// that runs to the day until, as one sent on that day does.
func (s *Service) hadStatementOn(ctx context.Context, until string) (map[uint64]bool, error) {
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Statement{}).Where("ends_on = ?", until).
		Pluck("customer_id", &ids).Error; err != nil {
		return nil, fmt.Errorf("find who was sent a statement: %w", err)
	}
	out := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}
