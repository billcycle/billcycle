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

package taxes_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// By location, a customer pays the rates where their billing address is:
// the state's, then their town's on top, each its own line; and when they
// pay none, the result says why.
func TestWhatACustomerPaysByLocation(t *testing.T) {
	w := newWorld(t, byLocation())
	w.addRegion(t, vermont())
	w.addRegion(t, at("US", "NH", "", "0"))
	// Alaska has no state sales tax, but some of its towns charge their own.
	w.addRegion(t, taxes.RegionInput{
		Country: "US", Region: "AK", Taxes: []taxes.TaxInput{{Rate: "0"}},
		Locals: []taxes.LocalInput{{Town: "Juneau", Rate: "5"}, {Town: "Wasilla", Rate: "0"}},
	})

	state := taxes.Applied{Kind: taxes.KindState, Region: "VT", Rate: 6000}
	tests := []struct {
		name   string
		place  taxes.Place
		exempt bool
		rates  []taxes.Applied
		none   string
	}{
		{"exempt", taxes.Place{Country: "US", Region: "VT", City: "Burlington"}, true, nil, taxes.NoneExempt},
		{"no address", taxes.Place{}, false, nil, taxes.NoneNoPlace},
		{"in the US with no state", taxes.Place{Country: "US", City: "Burlington"}, false, nil, taxes.NoneNoPlace},
		{"another country", taxes.Place{Country: "CA", Region: "ON", City: "Toronto"}, false, nil, taxes.NoneNotRegistered},
		{"a state not listed", taxes.Place{Country: "US", Region: "NY", City: "Albany"}, false, nil, taxes.NoneNotRegistered},
		{"the state's rate", taxes.Place{Country: "US", Region: "VT", City: "Montpelier"}, false, []taxes.Applied{state}, ""},
		{"no town", taxes.Place{Country: "US", Region: "VT"}, false, []taxes.Applied{state}, ""},
		{"a town's rate on top", taxes.Place{Country: "US", Region: "VT", City: "burlington"}, false, []taxes.Applied{
			state, {Kind: taxes.KindLocal, Region: "VT", Town: "Burlington", Rate: 1000},
		}, ""},
		{"a town typed loosely", taxes.Place{Country: "US", Region: "VT", City: "  st.   JOHNSBURY "}, false, []taxes.Applied{
			state, {Kind: taxes.KindLocal, Region: "VT", Town: "St. Johnsbury", Rate: 1000},
		}, ""},
		{"a state with no sales tax", taxes.Place{Country: "US", Region: "NH", City: "Concord"}, false, nil, taxes.NoneNoTax},
		{"a town's rate alone", taxes.Place{Country: "US", Region: "AK", City: "Juneau"}, false, []taxes.Applied{
			{Kind: taxes.KindLocal, Region: "AK", Town: "Juneau", Rate: 5000},
		}, ""},
		{"a town listed at nothing", taxes.Place{Country: "US", Region: "AK", City: "Wasilla"}, false, nil, taxes.NoneNoTax},
		{"a town with no rate of its own", taxes.Place{Country: "US", Region: "AK", City: "Anchorage"}, false, nil, taxes.NoneNoTax},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.For(t.Context(), tt.place, tt.exempt, today)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Rates, tt.rates) || got.None != tt.none || got.By != "location" {
				t.Fatalf("For = %+v, want rates %+v, none %q, by location", got, tt.rates, tt.none)
			}
		})
	}
}

// Outside the United States a customer pays the taxes of the most exact place
// listed that they are in, each by its own name with its number: a region's in
// place of its country's, never on top of them, and however its name is
// written.
func TestWhatACustomerPaysInAnyCountry(t *testing.T) {
	w := newWorld(t, byLocation())
	w.addRegion(t, at("CA", "", "GST", "5"))
	w.addRegion(t, at("CA", "Quebec", "GST", "5", "QST", "9.975"))
	w.addRegion(t, at("CA", "ON", "HST", "13"))
	w.addRegion(t, at("GB", "", "VAT", "20"))
	w.addRegion(t, at("IN", "", "IGST", "18"))
	w.addRegion(t, at("IN", "Karnataka", "CGST", "9", "SGST", "9"))
	w.addRegion(t, at("ES", "Santa Cruz de Tenerife", "IGIC", "7"))
	w.addRegion(t, at("ES", "Ceuta", "VAT", "0"))
	w.addRegion(t, at("BR", "São Paulo", "ISS", "5"))

	tax := func(place, name string, rate int) taxes.Applied {
		return taxes.Applied{Kind: taxes.KindPlace, Region: place, Name: name, Rate: rate, Registration: name + "-1"}
	}
	tests := []struct {
		name  string
		place taxes.Place
		rates []taxes.Applied
		none  string
	}{
		{"a whole country", taxes.Place{Country: "GB", Region: "Kent", City: "Dover"}, []taxes.Applied{tax("GB", "VAT", 20000)}, ""},
		{"the rest of a country", taxes.Place{Country: "CA", Region: "AB", City: "Calgary"}, []taxes.Applied{tax("CA", "GST", 5000)}, ""},
		{"a country, its region not given", taxes.Place{Country: "CA"}, []taxes.Applied{tax("CA", "GST", 5000)}, ""},
		{"a province with two", taxes.Place{Country: "CA", Region: "QC", City: "Montréal"}, []taxes.Applied{
			tax("CA-QC", "GST", 5000), tax("CA-QC", "QST", 9975),
		}, ""},
		{"a province kept by its name", taxes.Place{Country: "CA", Region: "Québec"}, []taxes.Applied{
			tax("CA-QC", "GST", 5000), tax("CA-QC", "QST", 9975),
		}, ""},
		{"a province with one in place of the country's", taxes.Place{Country: "CA", Region: "ON"}, []taxes.Applied{tax("CA-ON", "HST", 13000)}, ""},
		{"a state in place of the country", taxes.Place{Country: "IN", Region: "KARNATAKA"}, []taxes.Applied{
			tax("IN-Karnataka", "CGST", 9000), tax("IN-Karnataka", "SGST", 9000),
		}, ""},
		{"a region spaced oddly", taxes.Place{Country: "ES", Region: "santa  cruz de tenerife "}, []taxes.Applied{tax("ES-Santa Cruz de Tenerife", "IGIC", 7000)}, ""},
		{"a region without its accents", taxes.Place{Country: "BR", Region: "Sao Paulo"}, []taxes.Applied{tax("BR-São Paulo", "ISS", 5000)}, ""},
		{"a region that charges none", taxes.Place{Country: "ES", Region: "Ceuta"}, nil, taxes.NoneNoTax},
		{"elsewhere in a country not listed whole", taxes.Place{Country: "ES", Region: "Madrid"}, nil, taxes.NoneNotRegistered},
		{"a country not listed", taxes.Place{Country: "DE", Region: "Bayern"}, nil, taxes.NoneNotRegistered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.For(t.Context(), tt.place, false, today)
			if err != nil || !reflect.DeepEqual(got.Rates, tt.rates) || got.None != tt.none {
				t.Fatalf("For = %+v, %v; want rates %+v, none %q", got, err, tt.rates, tt.none)
			}
		})
	}
}

// A region listed after its country counts from the day it was listed: a
// document dated before then takes the country's taxes, which are what the
// business charged there.
func TestWhatACustomerPaysBeforeARegionWasListed(t *testing.T) {
	w := newWorld(t, byLocation())
	w.addRegion(t, at("CA", "", "GST", "5"))
	w.clock = now.AddDate(0, 0, 10)
	w.addRegion(t, at("CA", "ON", "HST", "13"))
	for day, want := range map[string]string{"2026-12-05": "", "2026-12-15": "GST", "2026-12-16": "HST"} {
		got, err := w.svc.For(t.Context(), taxes.Place{Country: "CA", Region: "ON"}, false, day)
		if err != nil {
			t.Fatal(err)
		}
		name := ""
		if len(got.Rates) == 1 {
			name = got.Rates[0].Name
		}
		if name != want || want == "" && got.None != taxes.NoneNotRegistered {
			t.Errorf("For on %s = %+v, want %q", day, got, want)
		}
	}
}

// A state's rate is the one in force on the day asked about: a document
// issued before a change keeps the rate before it, and before the state was
// listed the business did not collect tax there.
func TestWhatACustomerPaysOnADay(t *testing.T) {
	w := newWorld(t, byLocation())
	vt := w.addRegion(t, vermont())
	if err := w.svc.ScheduleRate(t.Context(), sam, vt.ID, "6.5", "2027-01-01"); err != nil {
		t.Fatal(err)
	}
	montpelier := taxes.Place{Country: "US", Region: "VT", City: "Montpelier"}
	for day, want := range map[string]int{"2026-12-06": 6000, "2026-12-31": 6000, "2027-01-01": 6500, "2031-06-30": 6500} {
		got, err := w.svc.For(t.Context(), montpelier, false, day)
		if err != nil || len(got.Rates) != 1 || got.Rates[0].Rate != want {
			t.Errorf("For on %s = %+v, %v; want %d", day, got, err, want)
		}
	}
	if got, err := w.svc.For(t.Context(), montpelier, false, "2026-12-05"); err != nil || got.None != taxes.NoneNotRegistered {
		t.Errorf("For before VT was listed = %+v, %v; want not registered", got, err)
	}
}

// The one-rate way, every customer pays the default rate wherever they are,
// unless they are exempt; with no default, or one of nothing, nobody pays.
func TestWhatACustomerPaysTheOneRateWay(t *testing.T) {
	w := newWorld(t, oneRate())
	w.addRegion(t, vermont())
	anywhere := taxes.Place{Country: "US", Region: "NY", City: "Albany"}
	check := func(name string, exempt bool, rates []taxes.Applied, none string) {
		t.Helper()
		got, err := w.svc.For(t.Context(), anywhere, exempt, today)
		if err != nil || !reflect.DeepEqual(got.Rates, rates) || got.None != none || got.By != "one_rate" {
			t.Errorf("%s: For = %+v, %v; want rates %+v, none %q", name, got, err, rates, none)
		}
	}
	check("no rates", false, nil, taxes.NoneNoRate)

	sales := w.addRate(t, "Sales tax", "0", false)
	check("a default of nothing", false, nil, taxes.NoneNoRate)

	if _, err := w.svc.EditRate(t.Context(), sam, sales.ID, taxes.RateInput{Name: "Sales tax", Rate: "7.25", Default: true}); err != nil {
		t.Fatal(err)
	}
	w.addRate(t, "Reduced", "2", false)
	check("the default", false, []taxes.Applied{{Kind: taxes.KindRate, Name: "Sales tax", Rate: 7250}}, "")
	check("exempt", true, nil, taxes.NoneExempt)

	// Nor does an address matter: one with none pays the same.
	got, err := w.svc.For(t.Context(), taxes.Place{}, false, today)
	if err != nil || len(got.Rates) != 1 || got.Rates[0].Rate != 7250 {
		t.Errorf("For with no address = %+v, %v; want the default", got, err)
	}
}

// Each read the engine makes, failed, is an error that says what was being
// read, and how tax is charged still comes back with it.
func TestWhatACustomerPaysWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		name  string
		rules *rules
		fault testsupport.Fault
		says  string
	}{
		{"the state", byLocation(), testsupport.Fault{Op: testsupport.Query, Table: "tax_regions"}, "read the taxes there"},
		{"the state's rate", byLocation(), testsupport.Fault{Op: testsupport.Query, Table: "tax_region_rates"}, "read the tax's rate"},
		{"the town's", byLocation(), testsupport.Fault{Op: testsupport.Query, Table: "tax_local_rates"}, "read the town's tax"},
		{"the default", oneRate(), testsupport.Fault{Op: testsupport.Query, Table: "tax_rates"}, "read the default rate"},
		{"an EU country's own rate", inTheEU(), testsupport.Fault{Op: testsupport.Query, Table: "tax_regions", After: 1}, "the country's own rates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, tt.rules)
			w.addRegion(t, vermont())
			testsupport.Fail(t, w.db, tt.fault)
			place := taxes.Place{Country: "US", Region: "VT", City: "Burlington"}
			if tt.rules.v.Taxes.EUVAT {
				place = taxes.Place{Country: "DE"}
			}
			got, err := w.svc.For(t.Context(), place, false, today)
			if err == nil || !strings.Contains(err.Error(), tt.says) || got.By != tt.rules.v.Taxes.By {
				t.Fatalf("For = %+v, %v; want an error saying %q", got, err, tt.says)
			}
		})
	}
}

// Today is the day where the business is; a time zone that cannot be read
// is taken as UTC, and a service with no clock given reads the real one.
func TestToday(t *testing.T) {
	w := newWorld(t, byLocation())
	if got := w.svc.Today(); got != today {
		t.Errorf("Today in New York = %s, want %s", got, today)
	}
	w.rules.v.General.TimeZone = "Nowhere/Else"
	if got := w.svc.Today(); got != "2026-12-07" {
		t.Errorf("Today in a zone that cannot be read = %s, want the day in UTC", got)
	}
	real := taxes.New(w.db, byLocation(), taxes.Options{}, testsupport.Logger())
	if _, err := time.Parse(time.DateOnly, real.Today()); err != nil {
		t.Errorf("Today by the real clock = %q: %v", real.Today(), err)
	}
}

// A place can leave its taxes to its customers with a Tax ID: each is named, at
// nothing, with the number the business is registered under. A customer with no
// Tax ID pays them, and in a place that leaves them to nobody, so does
// everybody. A state never leaves its sales tax to anybody.
func TestWhoAccountsForTheTaxesOfAPlace(t *testing.T) {
	w := newWorld(t, byLocation())
	for _, in := range []taxes.RegionInput{at("CA", "QC", "GST", "5", "QST", "9.975"), at("US", "VT", "", "6")} {
		in.ReverseCharge = true
		w.addRegion(t, in)
	}
	w.addRegion(t, at("NO", "", "VAT", "25"))
	left := func(name string) taxes.Applied {
		return taxes.Applied{Kind: taxes.KindReverse, Region: "CA-QC", Name: name, Registration: name + "-1"}
	}
	for _, tt := range []struct {
		name  string
		place taxes.Place
		want  []taxes.Applied
	}{
		{"with a Tax ID", taxes.Place{Country: "CA", Region: "QC", TaxID: "812345678"}, []taxes.Applied{left("GST"), left("QST")}},
		{"with none", taxes.Place{Country: "CA", Region: "QC"}, []taxes.Applied{
			{Kind: taxes.KindPlace, Region: "CA-QC", Name: "GST", Rate: 5000, Registration: "GST-1"},
			{Kind: taxes.KindPlace, Region: "CA-QC", Name: "QST", Rate: 9975, Registration: "QST-1"},
		}},
		{"in a place that leaves them to nobody", taxes.Place{Country: "NO", TaxID: "987654321MVA"}, []taxes.Applied{
			{Kind: taxes.KindPlace, Region: "NO", Name: "VAT", Rate: 25000, Registration: "VAT-1"},
		}},
		{"in a state", taxes.Place{Country: "US", Region: "VT", TaxID: "12-3456789"}, []taxes.Applied{
			{Kind: taxes.KindState, Region: "VT", Rate: 6000},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.For(t.Context(), tt.place, false, today)
			if err != nil || !reflect.DeepEqual(got.Rates, tt.want) || got.BadNumber {
				t.Fatalf("For = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}
