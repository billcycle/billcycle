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

package customers

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The lists of customers there are besides those on the lists.
const (
	// StatusArchived is the archived customers, and only them.
	StatusArchived = "archived"
)

// The orders a list of customers comes in.
const (
	// SortName is by name, A to Z, whatever the case.
	SortName = "name"
	// SortNewest is the customers added last first.
	SortNewest = "newest"
)

// ListOptions say which customers a list is of, and in what order.
type ListOptions struct {
	// Status is StatusArchived for the archived customers, or "" for those
	// on the lists.
	Status string
	// Query is found in the name, the contact or the email.
	Query string
	// Portal is how far their contacts have come into the portal: one of
	// the models.Portal standings, or "" for any.
	Portal string
	// Sort is SortName, the default, or SortNewest.
	Sort          string
	Limit, Offset int
}

// List is a page of customers, and how many there are in all with the same
// options.
func (s *Service) List(ctx context.Context, o ListOptions) ([]models.Customer, int64, error) {
	q := s.db.WithContext(ctx).Model(&models.Customer{})
	switch o.Status {
	case "":
		q = q.Where("archived_at IS NULL")
	case StatusArchived:
		q = q.Where("archived_at IS NOT NULL")
	default:
		return nil, 0, apierr.Validation("There is no status %q: it is archived, or left out for the customers on the lists.", o.Status)
	}
	if text := strings.TrimSpace(o.Query); text != "" {
		q = db.Search(q, text, "name", "contact", "email")
	}
	switch o.Portal {
	case "":
	case models.PortalVisited:
		q = q.Where("portal_visited_at IS NOT NULL")
	case models.PortalInvited:
		q = q.Where("portal_visited_at IS NULL AND portal_invited_at IS NOT NULL")
	case models.PortalNever:
		q = q.Where("portal_visited_at IS NULL AND portal_invited_at IS NULL")
	default:
		return nil, 0, apierr.Validation("There is no portal use %q: it is visited, invited or never, or left out for any.", o.Portal)
	}
	switch o.Sort {
	case "", SortName, SortNewest:
	default:
		return nil, 0, apierr.Validation("Customers are sorted by name or newest first, not %q.", o.Sort)
	}
	// A session from here, so the count and the page each start from the
	// conditions rather than one from what the other left.
	q = q.Session(&gorm.Session{})
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the customers: %w", err)
	}
	if o.Sort == SortNewest {
		q = q.Order("created_at DESC").Order("id DESC")
	} else {
		q = q.Order("name_key").Order("id")
	}
	var out []models.Customer
	if err := q.Limit(o.Limit).Offset(o.Offset).Find(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list the customers: %w", err)
	}
	return out, total, nil
}

// Counts are how many customers each tab of the list holds.
type Counts struct {
	// All are the customers on the lists, and Archived those off them.
	All, Archived int64
}

// Counts counts the customers for the tabs of the list.
func (s *Service) Counts(ctx context.Context) (Counts, error) {
	var c Counts
	if err := s.db.WithContext(ctx).Model(&models.Customer{}).Where("archived_at IS NULL").Count(&c.All).Error; err != nil {
		return Counts{}, fmt.Errorf("count the customers: %w", err)
	}
	if err := s.db.WithContext(ctx).Model(&models.Customer{}).Where("archived_at IS NOT NULL").
		Count(&c.Archived).Error; err != nil {
		return Counts{}, fmt.Errorf("count the archived customers: %w", err)
	}
	return c, nil
}

// InUse is how many customers on the lists are billed in each currency and
// written to in each language, for Settings › General to say beside each,
// and how many are on each payment terms, by their days, for Settings ›
// Invoices & quotes to say beside the terms new customers start with.
type InUse struct {
	Currencies map[string]int64
	Languages  map[string]int64
	Terms      map[int]int64
}

// InUse counts the customers on the lists by currency, by language and by
// terms.
func (s *Service) InUse(ctx context.Context) (InUse, error) {
	out := InUse{Currencies: map[string]int64{}, Languages: map[string]int64{}, Terms: map[int]int64{}}
	for _, by := range []struct {
		column string
		into   map[string]int64
	}{{"currency", out.Currencies}, {"language", out.Languages}} {
		var rows []struct {
			Code string
			N    int64
		}
		if err := s.db.WithContext(ctx).Model(&models.Customer{}).Select(by.column + " AS code, COUNT(*) AS n").
			Where("archived_at IS NULL").Group(by.column).Scan(&rows).Error; err != nil {
			return InUse{}, fmt.Errorf("count the customers by %s: %w", by.column, err)
		}
		for _, r := range rows {
			by.into[r.Code] = r.N
		}
	}
	var terms []struct {
		Days int
		N    int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Customer{}).Select("terms_days AS days, COUNT(*) AS n").
		Where("archived_at IS NULL").Group("terms_days").Scan(&terms).Error; err != nil {
		return InUse{}, fmt.Errorf("count the customers by terms: %w", err)
	}
	for _, r := range terms {
		out.Terms[r.Days] = r.N
	}
	return out, nil
}

// Choices are what the customer form offers, as the settings stand.
type Choices struct {
	// Currencies are those a customer may be billed in: the business's
	// one, or those offered when customers choose (Choose), as Settings ›
	// General has it.
	Currencies []string
	Choose     bool
	// Currency, Language and TermsDays are what a new customer starts with.
	Currency  string
	Languages []string
	Language  string
	Terms     []int
	TermsDays int
	// Countries are the codes an address may have, and USRegions those a
	// US address's state is kept as.
	Countries []string
	USRegions []string
	// AskCertificate is whether an exempt customer's certificate number is
	// needed (Settings › Taxes).
	AskCertificate bool
	// RemindBefore and RemindAfter are when reminders go, as Settings › Late
	// fees sets them, which the form says beside the switch that leaves a
	// customer out of them: before the due date or not, and the days after
	// it, which are never nil.
	RemindBefore bool
	RemindAfter  []int
}

// Choices says what the customer form offers.
func (s *Service) Choices() Choices {
	v := s.settings.Current()
	g := v.General
	currencies := []string{g.Currency}
	if g.CustomersChoose {
		currencies = g.Offered()
	}
	return Choices{
		Currencies: currencies, Choose: g.CustomersChoose, Currency: g.Currency,
		Languages: slices.Clone(settings.Languages), Language: g.Language,
		Terms: TermsOffered(), TermsDays: v.Invoicing.PaymentTerms,
		Countries: utils.Countries(), USRegions: utils.USRegions(),
		AskCertificate: v.Taxes.AskCertificate,
		RemindBefore:   v.LateFees.RemindBefore, RemindAfter: append([]int{}, v.LateFees.After()...),
	}
}
