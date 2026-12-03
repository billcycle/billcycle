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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// VAT is what the European Union's tax is called on documents.
const VAT = "VAT"

// rateFrom is a rate from a day on, as 2006-01-02; from "", it is from before
// any day that matters here.
type rateFrom struct {
	from string
	rate int
}

// standardRates are the standard rates of VAT in the countries of the
// European Union, in thousandths of a percent, as the Commission lists them
// (Your Europe, VAT rules and rates; checked 2026-12-28), with the changes of
// the last two years, so that a document dated before one is charged what was
// charged then. A change to come is added to its country's once it is law,
// and counts from its day; until an update of BillCycle brings it, the
// business can set the new rate itself (ScheduleEURate).
var standardRates = map[string][]rateFrom{
	"AT": {{"", 20000}},
	"BE": {{"", 21000}},
	"BG": {{"", 20000}},
	"CY": {{"", 19000}},
	"CZ": {{"", 21000}},
	"DE": {{"", 19000}},
	"DK": {{"", 25000}},
	"EE": {{"", 22000}, {"2025-07-01", 24000}},
	"ES": {{"", 21000}},
	"FI": {{"", 25500}},
	"FR": {{"", 20000}},
	"GR": {{"", 24000}},
	"HR": {{"", 25000}},
	"HU": {{"", 27000}},
	"IE": {{"", 23000}},
	"IT": {{"", 22000}},
	"LT": {{"", 21000}},
	"LU": {{"", 17000}},
	"LV": {{"", 21000}},
	"MT": {{"", 18000}},
	"NL": {{"", 21000}},
	"PL": {{"", 23000}},
	"PT": {{"", 23000}},
	"RO": {{"", 19000}, {"2025-08-01", 21000}},
	"SE": {{"", 25000}},
	"SI": {{"", 22000}},
	"SK": {{"", 20000}, {"2025-01-01", 23000}},
}

// standardVAT is the standard rate of VAT in a country of the European Union
// on a day.
func standardVAT(country, day string) int {
	var rate int
	for _, r := range standardRates[country] {
		if r.from <= day {
			rate = r.rate
		}
	}
	return rate
}

// ofEU reports whether a listed tax is the VAT of a whole country of the
// European Union: the rates set in place of its standard one, which count
// while EU VAT is charged. A region listed by itself, such as the Canary
// Islands, is a place like any other.
func ofEU(t *models.TaxRegion) bool { return t.Region == "" && utils.InEU(t.Country) }

// euVAT is what a customer in a country of the European Union pays: the VAT
// of their country, or of the business's own, as Settings says; or none, by
// the reverse charge, when their Tax ID is a VAT number of a country other
// than the business's own, the one they are in.
//
// The number is read by its shape alone, which finds the mistyped. Whether it
// is anybody's is for the business to ask the Commission (docs/taxes.md).
func (s *Service) euVAT(ctx context.Context, t settings.Taxes, p Place, day string) (Result, error) {
	country := t.EUCountryFor(p.Country)
	_, own, err := ownRates(ctx, s.db, country)
	if err != nil {
		return Result{}, err
	}
	rate := euRateOn(country, own, day)
	if rate == 0 {
		return Result{None: NoneNoTax}, nil
	}
	vat := []Applied{{Kind: KindPlace, Region: country, Name: VAT, Rate: rate, Registration: t.EUNumber}}
	if !t.EUReverse || strings.TrimSpace(p.TaxID) == "" || p.Country == t.EUHome() {
		return Result{Rates: vat}, nil
	}
	if utils.VATCountry(utils.VATNumber(p.TaxID)) != p.Country {
		return Result{Rates: vat, BadNumber: true}, nil
	}
	vat[0].Region = p.Country
	return Result{Rates: reversed(vat)}, nil
}

// euRateOn is the rate of VAT in a country of the European Union on a day:
// the last of its own rates, set in place of the standard one, to have
// started, or the standard rate. own are in the order they start.
func euRateOn(country string, own []models.TaxRegionRate, day string) int {
	rate := standardVAT(country, day)
	for _, r := range own {
		if r.StartsOn <= day {
			rate = r.Rate
		}
	}
	return rate
}

// ownRates are the rates set in place of a country's standard one, in the
// order they start, with the listed tax they are of; nil and none when none
// are.
func ownRates(ctx context.Context, tx *gorm.DB, country string) (*models.TaxRegion, []models.TaxRegionRate, error) {
	var listed []models.TaxRegion
	if err := tx.WithContext(ctx).Where("country = ? AND region = ?", country, "").Order("id").Limit(1).
		Find(&listed).Error; err != nil {
		return nil, nil, fmt.Errorf("look for the country's own rates: %w", err)
	}
	if len(listed) == 0 {
		return nil, nil, nil
	}
	var rates []models.TaxRegionRate
	if err := tx.WithContext(ctx).Where("region_id = ?", listed[0].ID).Order("starts_on").Find(&rates).
		Error; err != nil {
		return nil, nil, fmt.Errorf("read the country's own rates: %w", err)
	}
	return &listed[0], rates, nil
}

// ScheduleEURate sets the rate of VAT in a country of the European Union from
// a day, today or later, in place of its standard rate: for a change BillCycle
// has not heard of, or a business whose goods all have another rate there. It
// is changed as a listed tax's is (ScheduleRate), and set back to the
// standard rate, it is not kept.
func (s *Service) ScheduleEURate(ctx context.Context, by audit.Actor, country, typed, from string) error {
	if !utils.InEU(country) {
		return notInEU()
	}
	rate, starts, err := s.changeOf(typed, from)
	if err != nil {
		return err
	}
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		t, own, err := ownRates(ctx, db.LockForUpdate(tx), country)
		if err != nil {
			return err
		}
		before := euRateOn(country, own, starts)
		if before == rate {
			return invalid("rate", "That is %s's rate on that day already.", utils.CountryName(country))
		}
		if t == nil {
			now := s.now()
			t = &models.TaxRegion{Country: country, Name: VAT, CreatedAt: now, UpdatedAt: now}
			if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(t).Error; err != nil {
				if db.IsDuplicateKey(err) {
					return apierr.Conflict("Somebody else has just changed %s's rate. Look at it again first.",
						utils.CountryName(country))
				}
				return fmt.Errorf("keep the country's own rate: %w", err)
			}
		}
		return s.startRate(ctx, tx, by, t, before, rate, starts)
	})
}

// ResetEURate takes back every rate set for a country of the European Union,
// those to come with the one that counts now: from now on it is charged its
// standard rate.
func (s *Service) ResetEURate(ctx context.Context, by audit.Actor, country string) error {
	if !utils.InEU(country) {
		return notInEU()
	}
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		t, own, err := ownRates(ctx, db.LockForUpdate(tx), country)
		if err != nil {
			return err
		}
		if t == nil {
			return apierr.NotFound("%s is charged its standard rate already.", utils.CountryName(country))
		}
		if err := dropTax(ctx, tx, t); err != nil {
			return err
		}
		today := s.Today()
		return audit.Record(ctx, tx, s.now(), audit.Event{Actor: by, Action: ActionEURateReset, Details: map[string]any{
			"country": country, "name": VAT, "before": FormatRate(euRateOn(country, own, today)),
			"after": FormatRate(standardVAT(country, today)),
		}})
	})
}

func notInEU() error { return apierr.NotFound("That is not a country of the European Union.") }

// EU is VAT in the European Union as Settings › Taxes shows it: how many
// customers are in it, whether they are charged or not, and each of its
// countries, by code.
type EU struct {
	Customers int
	Countries []EUCountry
}

// Country is the country with the code given, or nil when the Union has none.
func (e *EU) Country(code string) *EUCountry {
	i := slices.IndexFunc(e.Countries, func(c EUCountry) bool { return c.Country == code })
	if i < 0 {
		return nil
	}
	return &e.Countries[i]
}

// EUCountry is a country of the European Union: its rate of VAT today and the
// next change to it, its standard rate today, whether the rate, or a change
// to come, was set in place of that; how many customers are there; and the
// open quotes its VAT is on.
type EUCountry struct {
	Country   string
	Rate      int
	Next      *Change
	Standard  int
	Own       bool
	Customers int
	Quotes    []OpenQuote
}

// euOf is the European Union's countries on the day given, with the rates set
// for them among the taxes listed and their rates, in the order they start.
func euOf(listed []models.TaxRegion, rates []models.TaxRegionRate, today string) EU {
	out := EU{Countries: make([]EUCountry, 0, len(standardRates))}
	for _, country := range utils.EUCountries() {
		var own []models.TaxRegionRate
		if i := slices.IndexFunc(listed, func(t models.TaxRegion) bool { return t.Country == country && ofEU(&t) }); i >= 0 {
			for _, r := range rates {
				if r.RegionID == listed[i].ID {
					own = append(own, r)
				}
			}
		}
		c := EUCountry{
			Country: country, Rate: euRateOn(country, own, today), Standard: standardVAT(country, today), Own: len(own) > 0,
			Quotes: []OpenQuote{},
		}
		var days []string
		for _, r := range own {
			days = append(days, r.StartsOn)
		}
		for _, r := range standardRates[country] {
			days = append(days, r.from)
		}
		slices.Sort(days)
		for _, day := range days {
			if rate := euRateOn(country, own, day); day > today && rate != c.Rate {
				c.Next = &Change{Rate: rate, From: day}
				break
			}
		}
		out.Countries = append(out.Countries, c)
	}
	return out
}
