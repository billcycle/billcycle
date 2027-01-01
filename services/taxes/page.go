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
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// Page is Settings › Taxes as it stands: the places listed, the customers in
// each and elsewhere, the named rates, and the customers who are exempt.
type Page struct {
	// Today is the day where the business is, the earliest a rate can
	// change from.
	Today   string
	Regions []Region
	// EU is VAT in the European Union, whose countries are no Regions.
	EU        EU
	Elsewhere Elsewhere
	Rates     []models.TaxRate
	Exempt    []Exempt
}

// Region is a listed place: a US state, a region of another country, or a
// whole country (Region empty), by the ID of the first of its taxes, by which
// it is changed; the taxes charged there; a state's towns' rates in the order
// they were given; and how many customers pay them, and how many of those are
// in the towns. A customer archived is not counted. Quotes are the open
// quotes its taxes are on, which a change names: each shows the rate of the
// day it was sent until it is sent again. ReverseCharge leaves its taxes to
// a customer there with a Tax ID.
type Region struct {
	ID            uint64
	Country       string
	Region        string
	Taxes         []RegionTax
	Locals        []models.TaxLocalRate
	ReverseCharge bool
	Customers     int
	InTowns       int
	Quotes        []OpenQuote
}

// RegionTax is a tax of a place: its rate today, and the next change set for
// it if any.
type RegionTax struct {
	models.TaxRegion
	Rate int
	Next *Change
}

// OpenQuote is an open quote a state's rate taxes, by its number and the
// name of the customer it is to, as a change names it: "QUO-2026-0091
// (Harbor & Pine Dental)".
type OpenQuote struct {
	Number   string
	Customer string
}

// Change is a state's rate from a day.
type Change struct {
	Rate int
	From string
}

// Elsewhere are the customers in no listed place, who pay no tax by
// location: how many, the places they are in with how many are in each, and
// how many have an address that says neither a country nor, in the United
// States, a state.
type Elsewhere struct {
	Customers int
	Places    []Count
	NoPlace   int
}

// Count is how many customers are in a place: a US state or a Canadian
// province, by its country and its code, or another country, by its code
// alone, since those two are where tax is charged by state or province. The
// country is kept beside the code because one can be both: CA is California
// and Canada.
type Count struct {
	Country   string
	Region    string
	Customers int
}

// Exempt is a customer marked exempt, with their certificate as far as it
// was given.
type Exempt struct {
	Slug                 string
	Name                 string
	ExemptionCertificate string
	ExemptionExpires     string
}

// Page reads Settings › Taxes.
func (s *Service) Page(ctx context.Context) (Page, error) {
	out := Page{Today: s.Today(), Regions: []Region{}, Exempt: []Exempt{}, Elsewhere: Elsewhere{Places: []Count{}}}
	q := s.db.WithContext(ctx)

	// The places are listed in the order they were added, which is usually
	// the business's own first, and a place's taxes and a state's towns in
	// the order they were typed: the list reads as whoever keeps it wrote it.
	var listed []models.TaxRegion
	if err := q.Order("id").Find(&listed).Error; err != nil {
		return Page{}, fmt.Errorf("read the places: %w", err)
	}
	var rates []models.TaxRegionRate
	if err := q.Order("region_id").Order("starts_on").Find(&rates).Error; err != nil {
		return Page{}, fmt.Errorf("read the taxes' rates: %w", err)
	}
	var locals []models.TaxLocalRate
	if err := q.Order("region_id").Order("id").Find(&locals).Error; err != nil {
		return Page{}, fmt.Errorf("read the towns' rates: %w", err)
	}
	// at is where the place t is charged in is listed.
	at := func(t *models.TaxRegion) int {
		return slices.IndexFunc(out.Regions, func(r Region) bool { return r.Country == t.Country && r.Region == t.Region })
	}
	out.EU = euOf(listed, rates, out.Today)
	for i := range listed {
		t := &listed[i]
		if ofEU(t) {
			continue
		}
		tax := RegionTax{TaxRegion: *t}
		for _, rate := range rates {
			switch {
			case rate.RegionID != t.ID:
			case rate.StartsOn <= out.Today:
				tax.Rate = rate.Rate
			case tax.Next == nil:
				tax.Next = &Change{Rate: rate.Rate, From: rate.StartsOn}
			}
		}
		if at(t) < 0 {
			out.Regions = append(out.Regions, Region{
				ID: t.ID, Country: t.Country, Region: t.Region, Locals: []models.TaxLocalRate{}, Quotes: []OpenQuote{},
				ReverseCharge: t.ReverseCharge,
			})
		}
		r := &out.Regions[at(t)]
		r.Taxes = append(r.Taxes, tax)
		for _, l := range locals {
			if l.RegionID == t.ID {
				r.Locals = append(r.Locals, l)
			}
		}
	}

	// An open quote is one sent and waiting on an answer that has not run
	// out, as the quotes' list counts it. One with a line a place taxes is
	// named once, however many of its lines and however many taxes, with the
	// name its customer goes by now.
	var open []struct{ Kind, Region, Number, Name string }
	if err := q.Table("quote_taxes").
		Select("DISTINCT quote_taxes.kind, quote_taxes.region, quotes.number, customers.name").
		Joins("JOIN quotes ON quotes.id = quote_taxes.quote_id").
		Joins("JOIN customers ON customers.id = quotes.customer_id").
		Where("quote_taxes.kind IN ? AND quotes.status = ? AND quotes.valid_until >= ?",
			[]string{KindState, KindPlace}, models.QuotePending, out.Today).
		Order("quotes.number").Scan(&open).Error; err != nil {
		return Page{}, fmt.Errorf("read the open quotes: %w", err)
	}
	for _, o := range open {
		if i := slices.IndexFunc(out.Regions, func(r Region) bool { return r.TaxedAs(o.Kind, o.Region) }); i >= 0 {
			out.Regions[i].Quotes = append(out.Regions[i].Quotes, OpenQuote{Number: o.Number, Customer: o.Name})
		}
		if c := out.EU.Country(o.Region); c != nil && o.Kind == KindPlace {
			c.Quotes = append(c.Quotes, OpenQuote{Number: o.Number, Customer: o.Name})
		}
	}

	var places []struct {
		Country, Region, City string
		N                     int
	}
	if err := q.Model(&models.Customer{}).Select("country, region, city, COUNT(*) AS n").
		Where("archived_at IS NULL").Group("country, region, city").Scan(&places).Error; err != nil {
		return Page{}, fmt.Errorf("count the customers by place: %w", err)
	}
	for _, p := range places {
		if there := levels(listed, p.Country, p.Region); len(there) > 0 {
			r := &out.Regions[at(&there[0][0])]
			r.Customers += p.N
			if fold(p.City) != "" && slices.ContainsFunc(r.Locals, func(l models.TaxLocalRate) bool { return l.TownKey == fold(p.City) }) {
				r.InTowns += p.N
			}
			continue
		}
		if c := out.EU.Country(p.Country); c != nil {
			out.EU.Customers += p.N
			c.Customers += p.N
			if s.settings.Current().Taxes.EUVAT {
				continue
			}
		}
		e := &out.Elsewhere
		e.Customers += p.N
		where := Count{Country: p.Country}
		if len(utils.Regions(p.Country)) > 0 {
			where.Region = utils.Region(p.Country, p.Region)
		}
		if where.Country == "" || where.Country == "US" && where.Region == "" {
			e.NoPlace += p.N
			continue
		}
		i := slices.IndexFunc(e.Places, func(c Count) bool { return c.Country == where.Country && c.Region == where.Region })
		if i < 0 {
			e.Places = append(e.Places, where)
			i = len(e.Places) - 1
		}
		e.Places[i].Customers += p.N
	}
	// The states first, as the page lists them, then the other countries.
	slices.SortFunc(out.Elsewhere.Places, func(a, b Count) int {
		return cmp.Or(cmp.Compare(boolRank(a.Country != "US"), boolRank(b.Country != "US")),
			cmp.Compare(a.Country, b.Country), cmp.Compare(a.Region, b.Region))
	})

	if err := q.Order("name_key").Find(&out.Rates).Error; err != nil {
		return Page{}, fmt.Errorf("read the rates: %w", err)
	}
	// The default first, as the list shows it: the rate every customer pays.
	slices.SortStableFunc(out.Rates, func(a, b models.TaxRate) int {
		return cmp.Compare(boolRank(b.IsDefault), boolRank(a.IsDefault))
	})

	if err := q.Model(&models.Customer{}).Select("slug, name, exemption_certificate, exemption_expires").
		Where("tax_exempt = ? AND archived_at IS NULL", true).Order("name_key").Scan(&out.Exempt).Error; err != nil {
		return Page{}, fmt.Errorf("read the exempt customers: %w", err)
	}
	return out, nil
}

// TaxedAs reports whether a document's tax line of this kind and region is
// for one of r's taxes: a state's by its code, any other place's by PlaceCode.
func (r *Region) TaxedAs(kind, region string) bool {
	if kind == KindState {
		return r.Country == "US" && r.Region == region
	}
	return kind == KindPlace && PlaceCode(r.Country, r.Region) == region
}

// boolRank is true as 1 and false as 0, for sorting by it.
func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}
