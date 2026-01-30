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

package taxes

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
)

// Place is where a customer is, as their billing address has it: the
// two-letter country, the state as the address keeps it (VT), and the town.
type Place struct {
	Country string
	Region  string
	City    string
}

// The kinds of rate a customer can pay, each a line of its own on a
// document: a state's, a town's on top of it, or the one-rate way's.
const (
	KindState = "state"
	KindLocal = "local"
	KindRate  = "rate"
)

// Applied is a rate a customer's taxable lines take, with what it is named
// by: the state's code for a state's and a town's, the town for a town's,
// and the rate's own name for the one-rate way's.
type Applied struct {
	Kind   string
	Region string
	Town   string
	Name   string
	Rate   int
}

// Why a customer pays no tax, when they pay none.
const (
	// NoneExempt is a customer marked exempt.
	NoneExempt = "exempt"
	// NoneNoPlace is an address with no country, or in the United States
	// with no state, so nobody can say which rates it pays.
	NoneNoPlace = "no_place"
	// NoneNotRegistered is a place the business does not collect tax in.
	NoneNotRegistered = "not_registered"
	// NoneNoTax is a state the business lists with no sales tax, and no
	// town's rate for the customer's town.
	NoneNoTax = "no_tax"
	// NoneNoRate is the one-rate way with no default rate, or one of 0%.
	NoneNoRate = "no_rate"
)

// Result is what a customer pays: the rates their taxable lines take, the
// state's before its town's, or why there are none; and how they were
// found, the taxes.tax_by setting, which a page says under them.
type Result struct {
	Rates []Applied
	None  string
	By    string
}

// For is what a customer at the place given pays on the day given, as
// 2006-01-02: a document's issue day, or today for one not issued yet.
func (s *Service) For(ctx context.Context, p Place, exempt bool, day string) (Result, error) {
	t := s.settings.Current().Taxes
	r, err := s.find(ctx, t, p, exempt, day)
	r.By = t.By
	return r, err
}

func (s *Service) find(ctx context.Context, t settings.Taxes, p Place, exempt bool, day string) (Result, error) {
	if exempt {
		return Result{None: NoneExempt}, nil
	}
	if !t.ByLocation() {
		return s.oneRate(ctx)
	}
	if p.Country == "" || p.Country == "US" && p.Region == "" {
		return Result{None: NoneNoPlace}, nil
	}
	var region models.TaxRegion
	err := s.db.WithContext(ctx).Where("country = ? AND region = ?", p.Country, p.Region).Take(&region).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return Result{None: NoneNotRegistered}, nil
	case err != nil:
		return Result{}, fmt.Errorf("read the state's tax: %w", err)
	}
	rate, ok, err := rateOn(ctx, s.db, region.ID, day)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		// Listed since the day asked about: the business did not collect
		// tax there then, which is the same as not being registered there.
		return Result{None: NoneNotRegistered}, nil
	}
	var out Result
	if rate > 0 {
		out.Rates = append(out.Rates, Applied{Kind: KindState, Region: region.Region, Rate: rate})
	}
	if key := fold(p.City); key != "" {
		var locals []models.TaxLocalRate
		if err := s.db.WithContext(ctx).Where("region_id = ? AND town_key = ?", region.ID, key).
			Limit(1).Find(&locals).Error; err != nil {
			return Result{}, fmt.Errorf("read the town's tax: %w", err)
		}
		for _, l := range locals {
			if l.Rate > 0 {
				out.Rates = append(out.Rates, Applied{Kind: KindLocal, Region: region.Region, Town: l.Town, Rate: l.Rate})
			}
		}
	}
	if len(out.Rates) == 0 {
		out.None = NoneNoTax
	}
	return out, nil
}

// oneRate is what every customer pays the one-rate way: the default rate.
func (s *Service) oneRate(ctx context.Context) (Result, error) {
	var rates []models.TaxRate
	if err := s.db.WithContext(ctx).Where("is_default = ?", true).Limit(1).Find(&rates).Error; err != nil {
		return Result{}, fmt.Errorf("read the default rate: %w", err)
	}
	if len(rates) == 0 || rates[0].Rate == 0 {
		return Result{None: NoneNoRate}, nil
	}
	return Result{Rates: []Applied{{Kind: KindRate, Name: rates[0].Name, Rate: rates[0].Rate}}}, nil
}

// rateOn is a state's rate on a day, and false when none had started by
// then.
func rateOn(ctx context.Context, tx *gorm.DB, regionID uint64, day string) (int, bool, error) {
	var rates []models.TaxRegionRate
	if err := tx.WithContext(ctx).Where("region_id = ? AND starts_on <= ?", regionID, day).
		Order("starts_on DESC").Limit(1).Find(&rates).Error; err != nil {
		return 0, false, fmt.Errorf("read the state's rate: %w", err)
	}
	if len(rates) == 0 {
		return 0, false, nil
	}
	return rates[0].Rate, true, nil
}

// fold is a town or a rate's name folded for comparing: in lower case, each
// accented letter written one way, and its words one space apart, so that a
// customer's city typed "st. johnsbury" is in St. Johnsbury.
func fold(name string) string {
	return strings.ToLower(norm.NFC.String(strings.Join(strings.Fields(name), " ")))
}
