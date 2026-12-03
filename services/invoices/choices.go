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
	"context"
	"fmt"
	"slices"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// Choices are what the editor offers, and what the sheet prints beside a
// draft, as the settings stand.
type Choices struct {
	// Today is the day a new invoice is dated.
	Today string
	// Currency is what a draft is in until it has a customer, whose own
	// then wins: the business's (Settings › General).
	Currency string
	// Terms are the payment terms offered, in days, and TermsDays those a
	// draft starts with until it has a customer, whose own then win: new
	// customers' (Settings › Invoices & quotes).
	Terms     []int
	TermsDays int
	// TaxBy is how a customer's rates are found, ShowRates whether the
	// sheet prints the rate beside each taxable line, and TaxHeading whether
	// an invoice that charges tax is headed "Tax invoice" (Settings ›
	// Taxes).
	TaxBy      string
	ShowRates  bool
	TaxHeading bool
	// Note is printed at the foot of every invoice (Settings › Invoices &
	// quotes).
	Note string
	// Business is who an invoice is from (Settings › General).
	Business settings.General
	// Paying is how an invoice sent now could be paid online, which its
	// note on paying says, in the currency every way pays in; nil while it
	// could not be. BankCurrency is the one a bank account pays in, which
	// the editor leaves a bank account out for any other, and PayPalRefuses
	// those PayPal is not offered for, which it leaves PayPal out for.
	Paying        *models.SentPaying
	BankCurrency  string
	PayPalRefuses []string
	// Least is the smallest part of an invoice a customer may pay online, in
	// minor units, which the editor's part payments follow; 0 while Settings
	// › Payments has them off, when it offers none.
	Least int64
	// LateFee is the late fee's rule a draft is sent under unless it or its
	// customer is left out, which its terms state; nil while late fees are
	// off (Settings › Late fees).
	LateFee *models.SentLateFee
}

// Choices says what the editor offers and the sheet prints.
func (s *Service) Choices() Choices {
	v := s.settings.Current()
	return Choices{
		Today: s.Today(), Currency: v.General.Currency, Terms: slices.Clone(settings.PaymentTermsDays),
		TermsDays: v.Invoicing.PaymentTerms, TaxBy: v.Taxes.By, ShowRates: v.Taxes.ShowRates,
		TaxHeading: v.Taxes.Heading,
		Note:       v.Invoicing.InvoiceNote, Business: v.General, Paying: s.payingNow(models.BankCurrency),
		BankCurrency: models.BankCurrency, PayPalRefuses: slices.Clone(models.PayPalRefuses), Least: v.Payments.Least(),
		LateFee: v.LateFees.Rule(),
	}
}

// Billable are the customers a draft can be to: those on the lists, by name.
func (s *Service) Billable(ctx context.Context) ([]models.Customer, error) {
	var out []models.Customer
	if err := s.db.WithContext(ctx).Where("archived_at IS NULL").Order("name_key").Order("id").
		Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list the customers on the lists: %w", err)
	}
	return out, nil
}
