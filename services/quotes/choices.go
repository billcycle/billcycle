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

package quotes

import (
	"context"
	"fmt"
	"slices"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
)

// Choices are what the editor offers and the sheet prints, as the settings
// stand: a member of staff who writes quotes may not be one who reads the
// settings.
type Choices struct {
	// Today is the day a new quote is dated, and Days how many days after it
	// a new quote is good for until (Settings › Invoices & quotes).
	Today string
	Days  int
	// Next is the number the next quote saved will be given.
	Next string
	// Currency is what a quote is in until it has a customer, whose own then
	// wins: the business's (Settings › General).
	Currency string
	// TaxBy is how a customer's rates are found, and ShowRates whether the
	// sheet prints the rate beside each taxable line (Settings › Taxes).
	TaxBy     string
	ShowRates bool
	// Business is who a quote is from (Settings › General).
	Business settings.General
	// Customers are those a quote can be for: on the lists, by name.
	Customers []models.Customer
	// Preparers are the members of staff who may be named as having prepared
	// a quote: those who write them, with their accounts on, by name.
	Preparers []Person
	// Deposit is the deposit a new quote asks for, a whole percent of what
	// it comes to once, 0 for none (Settings › Invoices & quotes).
	Deposit int
}

// Choices are the editor's choices.
func (s *Service) Choices(ctx context.Context) (Choices, error) {
	v := s.settings.Current()
	next, err := s.counters.NextNumber(ctx, models.CounterQuote)
	if err != nil {
		return Choices{}, err
	}
	out := Choices{
		Today: s.Today(), Days: v.Invoicing.QuoteDays, Next: next, Currency: v.General.Currency, TaxBy: v.Taxes.By,
		ShowRates: v.Taxes.ShowRates, Business: v.General, Preparers: []Person{}, Deposit: v.Invoicing.QuoteDeposit,
	}
	if err := s.db.WithContext(ctx).Where("archived_at IS NULL").Order("name_key").Order("id").
		Find(&out.Customers).Error; err != nil {
		return Choices{}, fmt.Errorf("list the customers on the lists: %w", err)
	}
	var roles []string
	for _, r := range staff.Roles {
		if slices.Contains(staff.RolePermissions(r), staff.WriteDocuments) {
			roles = append(roles, r)
		}
	}
	var team []models.Staff
	if err := s.db.WithContext(ctx).Select("id", "name").Where("disabled = ? AND role IN ?", false, roles).
		Order("name").Order("id").Find(&team).Error; err != nil {
		return Choices{}, fmt.Errorf("list who writes quotes: %w", err)
	}
	for _, m := range team {
		out.Preparers = append(out.Preparers, Person{ID: m.ID, Name: m.Name})
	}
	return out, nil
}
