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

package models

import "time"

// Tax is kept two ways, as Settings › Taxes offers them: by where each
// customer is (TaxRegion, with its TaxRegionRate and TaxLocalRate rows), or
// one rate for everyone (TaxRate). Which one the business goes by is a
// setting; both are kept, so that switching back finds what was there.
//
// Every rate is in thousandths of a percent, so that the three decimals a
// state may give (8.875%) are kept exactly: 6% is 6000, 6.5% is 6500.

// TaxRegion is a tax the business is registered to collect in a place, with
// the number it was registered under: a state of the United States, a
// province or a region of another country, or a whole country. A place that
// charges two taxes, as Quebec charges the GST and the QST, has a row for
// each. Its rate is in TaxRegionRate, and the rates a state's towns add in
// TaxLocalRate. A customer pays the taxes of the most exact place listed that
// their billing address is in, and one who is in none pays no tax.
type TaxRegion struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Country is the two-letter code (US), and Region the state or region as
	// a customer's address keeps it (VT), or empty for the whole country.
	Country string `gorm:"column:country;size:2;not null;uniqueIndex:idx_tax_regions_tax"`
	Region  string `gorm:"column:region;size:64;not null;uniqueIndex:idx_tax_regions_tax"`
	// Name is what the tax is called there, as documents print it: VAT, GST.
	// A state's sales tax has none, as documents name it by the state.
	Name string `gorm:"column:name;size:64;not null;default:'';uniqueIndex:idx_tax_regions_tax"`
	// Registration is the number the business is registered under for it, as
	// whoever gave it wrote it; empty where none is needed.
	Registration string `gorm:"column:registration;size:255;not null"`
	// ReverseCharge is whether a customer there with a Tax ID accounts for
	// the tax themselves, so that they are charged none. It is the place's,
	// and the same on each of its taxes; a state's is always false.
	ReverseCharge bool      `gorm:"column:reverse_charge;not null;default:false"`
	CreatedAt     time.Time `gorm:"column:created_at;not null"`
	UpdatedAt     time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the tax_regions table.
func (TaxRegion) TableName() string { return "tax_regions" }

// TaxRegionRate is a tax's rate from a day on: the rate in force on a day
// is the one that starts latest on or before it. A change is a new row from
// the day it takes effect, so that a document issued before it keeps the
// rate it was issued with, and one can be set ahead of the day.
type TaxRegionRate struct {
	ID       uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	RegionID uint64 `gorm:"column:region_id;not null;uniqueIndex:idx_tax_region_rates_day"`
	// StartsOn is the first day the rate applies, as 2006-01-02 in the
	// business's time zone.
	StartsOn  string    `gorm:"column:starts_on;size:10;not null;uniqueIndex:idx_tax_region_rates_day"`
	Rate      int       `gorm:"column:rate;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

// TableName is the tax_region_rates table.
func (TaxRegionRate) TableName() string { return "tax_region_rates" }

// TaxLocalRate is what a town adds to its state's rate, for a customer whose
// billing address is in it. The town is matched folded (TownKey), as a
// customer's city was typed in any case.
type TaxLocalRate struct {
	ID        uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	RegionID  uint64    `gorm:"column:region_id;not null;uniqueIndex:idx_tax_local_rates_town"`
	Town      string    `gorm:"column:town;size:128;not null"`
	TownKey   string    `gorm:"column:town_key;size:128;not null;uniqueIndex:idx_tax_local_rates_town"`
	Rate      int       `gorm:"column:rate;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
}

// TableName is the tax_local_rates table.
func (TaxLocalRate) TableName() string { return "tax_local_rates" }

// TaxRate is a named rate of the one-rate way. Every customer's taxable
// lines take the default one; the others are kept by name, as documents
// that used them name them.
type TaxRate struct {
	ID        uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	Name      string    `gorm:"column:name;size:255;not null"`
	NameKey   string    `gorm:"column:name_key;size:255;not null;uniqueIndex:idx_tax_rates_name_key"`
	Rate      int       `gorm:"column:rate;not null"`
	IsDefault bool      `gorm:"column:is_default;not null;default:false"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null;autoUpdateTime:false"`
}

// TableName is the tax_rates table.
func (TaxRate) TableName() string { return "tax_rates" }
