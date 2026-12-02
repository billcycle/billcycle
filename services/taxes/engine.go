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
	"fmt"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// Place is where a customer is, as their billing address has it: the
// two-letter country, the state or region as the address keeps it (VT), and
// the town; and their Tax ID there, by which a business may account for a tax
// itself (KindReverse).
type Place struct {
	Country string
	Region  string
	City    string
	TaxID   string
}

// The kinds of rate a customer can pay, each a line of its own on a
// document: a US state's, a town's on top of it, a tax charged by its own
// name in any other country (VAT, GST), or the one-rate way's.
//
// KindReverse is the reverse charge: a tax of another country that the
// customer, a business with a number of its own there, accounts for itself. It
// is a line at 0% like the others, since the document has to say that the tax
// is left to the customer, and on what.
const (
	KindState   = "state"
	KindLocal   = "local"
	KindPlace   = "place"
	KindRate    = "rate"
	KindReverse = "reverse"
)

// Applied is a rate a customer's taxable lines take, with what it is named
// by: the state's code for a state's and a town's, the town for a town's, and
// the tax's own name for the others, a tax of a place with that place's code
// (PlaceCode). Registration is the number a tax of a place is collected
// under, which the documents that charge it print; a state's is not printed.
type Applied struct {
	Kind         string
	Region       string
	Town         string
	Name         string
	Rate         int
	Registration string
}

// PlaceCode is a place outside the United States as a document's tax lines
// keep it: its country's code, and for one of its regions a hyphen and the
// region as addresses keep it. "DE", "CA-QC", "ES-Canary Islands".
func PlaceCode(country, region string) string {
	if region == "" {
		return country
	}
	return country + "-" + region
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
// found, the taxes.tax_by setting, which a page says under them. BadNumber is
// a customer in the European Union who is charged its VAT though they have a
// Tax ID, as it is not a VAT number of their country: a page says that too,
// as it is usually mistyped.
type Result struct {
	Rates     []Applied
	None      string
	By        string
	BadNumber bool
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
	var listed []models.TaxRegion
	if err := s.db.WithContext(ctx).Where("country = ?", p.Country).Order("id").Find(&listed).Error; err != nil {
		return Result{}, fmt.Errorf("read the taxes there: %w", err)
	}
	for _, there := range levels(listed, p.Country, p.Region) {
		rates, started, err := s.ratesOf(ctx, there, p.City, day)
		switch {
		case err != nil:
			return Result{}, err
		case started && len(rates) == 0:
			return Result{None: NoneNoTax}, nil
		case started:
			if there[0].ReverseCharge && strings.TrimSpace(p.TaxID) != "" {
				rates = reversed(rates)
			}
			return Result{Rates: rates}, nil
		}
	}
	if t.ChargesEUVAT() && utils.InEU(p.Country) {
		return s.euVAT(ctx, t, p, day)
	}
	return Result{None: NoneNotRegistered}, nil
}

// ratesOf are the rates of the taxes a place lists on a day, with the town's
// on top of a state's, and whether any had started by then. Before the place
// was listed the business did not collect its taxes, which is the same as it
// not being listed.
func (s *Service) ratesOf(ctx context.Context, there []models.TaxRegion, city, day string) ([]Applied, bool, error) {
	var out []Applied
	var started bool
	for i := range there {
		rate, ok, err := rateOn(ctx, s.db, there[i].ID, day)
		if err != nil {
			return nil, false, err
		}
		started = started || ok
		if rate > 0 {
			out = append(out, applied(&there[i], rate))
		}
	}
	state := there[0]
	key := fold(city)
	if !started || key == "" || state.Country != "US" {
		return out, started, nil
	}
	var locals []models.TaxLocalRate
	if err := s.db.WithContext(ctx).Where("region_id = ? AND town_key = ?", state.ID, key).
		Limit(1).Find(&locals).Error; err != nil {
		return nil, false, fmt.Errorf("read the town's tax: %w", err)
	}
	for _, l := range locals {
		if l.Rate > 0 {
			out = append(out, Applied{Kind: KindLocal, Region: state.Region, Town: l.Town, Rate: l.Rate})
		}
	}
	return out, true, nil
}

// levels are the taxes, of those listed, that can be charged in region of
// country, the most exact place first: those of the region, when it is
// listed itself, then those of the whole country. A region's stand in place
// of its country's, never on top of them, so that Ontario's HST is not
// charged with the GST the rest of Canada pays, and Quebec lists both of the
// taxes charged there. The country's count only on a day before the region
// was listed. A whole country of the European Union is never one of them:
// what is listed of it is the rate of its VAT, which euVAT charges.
func levels(listed []models.TaxRegion, country, region string) [][]models.TaxRegion {
	var there, whole []models.TaxRegion
	for _, t := range listed {
		switch {
		case t.Country != country || ofEU(&t):
		case t.Region == "":
			whole = append(whole, t)
		case sameRegion(country, t.Region, region):
			there = append(there, t)
		}
	}
	return slices.DeleteFunc([][]models.TaxRegion{there, whole}, func(ts []models.TaxRegion) bool { return len(ts) == 0 })
}

// applied is a tax of a place at the rate given, as a customer's lines take
// it.
func applied(t *models.TaxRegion, rate int) Applied {
	if t.Country == "US" {
		return Applied{Kind: KindState, Region: t.Region, Rate: rate}
	}
	return Applied{
		Kind: KindPlace, Region: PlaceCode(t.Country, t.Region), Name: t.Name, Rate: rate, Registration: t.Registration,
	}
}

// reversed are the rates given as a customer who accounts for the taxes
// themselves takes them: at nothing, by the same names, each with the number
// the business is registered under, which the document prints with theirs.
func reversed(rates []Applied) []Applied {
	for i := range rates {
		rates[i].Kind, rates[i].Rate = KindReverse, 0
	}
	return rates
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

// rateOn is a tax's rate on a day, and false when none had started by then.
func rateOn(ctx context.Context, tx *gorm.DB, regionID uint64, day string) (int, bool, error) {
	var rates []models.TaxRegionRate
	if err := tx.WithContext(ctx).Where("region_id = ? AND starts_on <= ?", regionID, day).
		Order("starts_on DESC").Limit(1).Find(&rates).Error; err != nil {
		return 0, false, fmt.Errorf("read the tax's rate: %w", err)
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

// sameRegion reports whether two names are one region of country, as an
// address may have either: the same state or province however it is written,
// and elsewhere the same name in any case, with its accents or without them,
// as a customer in São Paulo may write Sao Paulo.
func sameRegion(country, a, b string) bool {
	plain := func(name string) string {
		return strings.Map(func(r rune) rune {
			if r >= 0x0300 && r <= 0x036f { // the accents, once each stands apart from its letter
				return -1
			}
			return r
		}, norm.NFD.String(fold(utils.Region(country, name))))
	}
	return plain(a) == plain(b)
}
