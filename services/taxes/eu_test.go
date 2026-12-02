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
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// inTheEU is a business in Germany that charges VAT across the European
// Union, as each edit has it.
func inTheEU(edits ...func(*settings.Taxes)) *rules {
	r := byLocation()
	r.v.Taxes.EUVAT, r.v.Taxes.EUNumber, r.v.Taxes.EUConsumers = true, "DE123456789", "their_rate"
	r.v.Taxes.EUReverse = true
	for _, edit := range edits {
		edit(&r.v.Taxes)
	}
	return r
}

// In the European Union a customer pays the VAT of their own country, at its
// standard rate that day or the one set in its place; or the business's own
// country's, when Settings says so and it has one.
func TestWhatACustomerPaysInTheEU(t *testing.T) {
	var (
		off     = func(x *settings.Taxes) { x.EUVAT = false }
		ours    = func(x *settings.Taxes) { x.EUConsumers = settings.EUOurRate }
		outside = func(x *settings.Taxes) { x.EUNumber = "EU372000041" }
	)
	tests := []struct {
		name    string
		rules   *rules
		country string
		day     string
		rate    int
		of      string // the country whose VAT it is, "" for none
		none    string
	}{
		{"at home", inTheEU(), "DE", today, 19000, "DE", ""},
		{"in another country", inTheEU(), "FI", today, 25500, "FI", ""},
		{"before its rate changed", inTheEU(), "EE", "2025-06-30", 22000, "EE", ""},
		{"from the day it changed", inTheEU(), "EE", "2025-07-01", 24000, "EE", ""},
		{"at the business's own rate", inTheEU(ours), "FI", today, 19000, "DE", ""},
		{"from a business outside it, which has none", inTheEU(ours, outside), "FI", today, 25500, "FI", ""},
		{"at the country's own rate", inTheEU(), "FR", today, 5500, "FR", ""},
		{"before that rate was set", inTheEU(), "FR", "2026-12-05", 20000, "FR", ""},
		{"at a rate of nothing", inTheEU(), "IT", today, 0, "", taxes.NoneNoTax},
		{"outside it", inTheEU(), "NO", today, 0, "", taxes.NoneNotRegistered},
		{"when it is not charged", inTheEU(off), "DE", today, 0, "", taxes.NoneNotRegistered},
		{"when it is not charged, though a rate is set", inTheEU(off), "FR", today, 0, "", taxes.NoneNotRegistered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, tt.rules)
			for country, rate := range map[string]string{"FR": "5.5", "IT": "0"} {
				if err := w.svc.ScheduleEURate(t.Context(), sam, country, rate, today); err != nil {
					t.Fatal(err)
				}
			}
			got, err := w.svc.For(t.Context(), taxes.Place{Country: tt.country, City: "Anywhere"}, false, tt.day)
			var want []taxes.Applied
			if tt.of != "" {
				want = []taxes.Applied{{
					Kind: taxes.KindPlace, Region: tt.of, Name: "VAT", Rate: tt.rate, Registration: tt.rules.v.Taxes.EUNumber,
				}}
			}
			if err != nil || !reflect.DeepEqual(got.Rates, want) || got.None != tt.none {
				t.Fatalf("For = %+v, %v; want %+v, none %q", got, err, want, tt.none)
			}
		})
	}
}

// A region of a country of the Union that is listed by itself pays its own
// taxes and no EU VAT, the rest of the country its VAT; and with one rate
// everywhere nobody pays any.
func TestARegionOfTheEUListedByItself(t *testing.T) {
	w := newWorld(t, inTheEU())
	w.addRegion(t, at("ES", "Canary Islands", "IGIC", "7"))
	for region, want := range map[string]string{"canary islands": "IGIC 7", "Madrid": "VAT 21"} {
		got, err := w.svc.For(t.Context(), taxes.Place{Country: "ES", Region: region}, false, today)
		if err != nil || len(got.Rates) != 1 || got.Rates[0].Name+" "+taxes.FormatRate(got.Rates[0].Rate) != want {
			t.Errorf("in %s: %+v, %v; want %s", region, got, err, want)
		}
	}
	w.rules.v.Taxes.By = "one_rate"
	if got, err := w.svc.For(t.Context(), taxes.Place{Country: "ES"}, false, today); err != nil || got.None != taxes.NoneNoRate {
		t.Errorf("with one rate everywhere: %+v, %v", got, err)
	}
}

// own are a country's own rates as kept, "day=rate" each, the earliest first,
// or nil when it has none and is not listed.
func (w *world) own(t *testing.T, country string) []string {
	t.Helper()
	var listed []models.TaxRegion
	if err := w.db.Where("country = ?", country).Find(&listed).Error; err != nil {
		t.Fatal(err)
	}
	if len(listed) == 0 {
		return nil
	}
	return w.regionRates(t, listed[0].ID)
}

// The rate of a country of the Union is set from a day, in place of its
// standard one, and changed again as any tax's is. Set back to the standard
// rate, it is not kept: what the country charges is its standard rate, and
// follows it.
func TestSettingTheRateOfAnEUCountry(t *testing.T) {
	w := newWorld(t, inTheEU())
	set := func(rate, from string, want ...string) {
		t.Helper()
		if err := w.svc.ScheduleEURate(t.Context(), sam, "DE", rate, from); err != nil {
			t.Fatalf("set %s from %s: %v", rate, from, err)
		}
		if got := w.own(t, "DE"); !reflect.DeepEqual(got, want) {
			t.Errorf("after %s from %s, own rates = %v, want %v", rate, from, got, want)
		}
	}
	set("21", "2027-01-01", "2027-01-01=21000")
	if e := w.last(t); e.Action != taxes.ActionRegionRate ||
		said(t, e.Details) != `{"after":"21","before":"19","country":"DE","from":"2027-01-01","name":"VAT","region":""}` {
		t.Errorf("entry = %+v", e)
	}
	set("20", "2027-07-01", "2027-01-01=21000", "2027-07-01=20000")
	// The first set back to the standard rate goes; the one after it stays.
	set("19", "2027-01-01", "2027-07-01=20000")
	set("19", "2027-07-01")
	if listed := w.listed(t); len(listed) != 0 {
		t.Errorf("listed = %v, want no country with no rate of its own", listed)
	}
}

// What setting a rate refuses, under the field it is about.
func TestSettingTheRateOfAnEUCountryRefuses(t *testing.T) {
	w := newWorld(t, inTheEU())
	tests := []struct {
		name, country, rate, from string
		status                    int
		field, says               string
	}{
		{"outside the Union", "NO", "25", today, http.StatusNotFound, "", "not a country of the European Union"},
		{"no rate", "DE", "", today, http.StatusUnprocessableEntity, "rate", ""},
		{"no day", "DE", "21", "soon", http.StatusUnprocessableEntity, "from", "the day the new rate starts"},
		{"a day gone by", "DE", "21", "2026-12-05", http.StatusUnprocessableEntity, "from", "today at the earliest"},
		{"the rate it has", "DE", "19", today, http.StatusUnprocessableEntity, "rate", "Germany's rate on that day already"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := w.svc.ScheduleEURate(t.Context(), sam, tt.country, tt.rate, tt.from)
			e, field := refusal(t, err)
			if e.Status != tt.status || field != tt.field || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("refused with %d under %q: %s", e.Status, field, e.Message)
			}
		})
	}
	if w.own(t, "DE") != nil || len(w.entries(t)) != 0 {
		t.Error("a refusal kept something")
	}

	// Somebody else sets the country's first rate at the same moment.
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "tax_regions", Err: errDuplicate})
	if e, _ := refusal(t, w.svc.ScheduleEURate(t.Context(), sam, "DE", "21", today)); e.Status != http.StatusConflict {
		t.Errorf("at the same moment: %v", e)
	}
}

// Taken back, every rate set for a country goes, those to come too, and it is
// charged its standard rate; one with none set is told so.
func TestTakingBackTheRateOfAnEUCountry(t *testing.T) {
	w := newWorld(t, inTheEU())
	for rate, from := range map[string]string{"7": today, "8": "2027-01-01"} {
		if err := w.svc.ScheduleEURate(t.Context(), sam, "DE", rate, from); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.svc.ResetEURate(t.Context(), sam, "DE"); err != nil {
		t.Fatal(err)
	}
	if e := w.last(t); w.own(t, "DE") != nil || e.Action != taxes.ActionEURateReset ||
		said(t, e.Details) != `{"after":"19","before":"7","country":"DE","name":"VAT"}` {
		t.Errorf("own = %v, entry = %+v", w.own(t, "DE"), e)
	}
	for country, status := range map[string]int{"DE": http.StatusNotFound, "NO": http.StatusNotFound} {
		if e, _ := refusal(t, w.svc.ResetEURate(t.Context(), sam, country)); e.Status != status {
			t.Errorf("taking %s's back again: %v", country, e)
		}
	}
}

// A whole country of the Union is not listed as a place, and its own rate is
// not changed as one: its VAT is under EU VAT. A region of it is a place.
func TestAnEUCountryIsNotListedAsAPlace(t *testing.T) {
	w := newWorld(t, inTheEU())
	_, err := w.svc.AddRegion(t.Context(), sam, at("DE", "", "VAT", "19"))
	if e, field := refusal(t, err); field != "region" || !strings.Contains(e.Message, "Germany is in the European Union") {
		t.Errorf("adding Germany: %v", err)
	}
	if err := w.svc.ScheduleEURate(t.Context(), sam, "DE", "7", today); err != nil {
		t.Fatal(err)
	}
	var de models.TaxRegion
	if err := w.db.Take(&de).Error; err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"change": w.svc.ScheduleRate(t.Context(), sam, de.ID, "8", today),
		"remove": w.svc.RemoveRegion(t.Context(), sam, de.ID),
	} {
		if e, _ := refusal(t, err); e.Status != http.StatusNotFound {
			t.Errorf("%s by its ID: %v", name, err)
		}
	}
	w.addRegion(t, at("DE", "Helgoland", "Local tax", "0"))
}

// The page shows each country of the Union with its rate, the next change to
// it, and its customers and open quotes; its customers are among those paying
// no tax only while its VAT is not charged.
func TestTheEUOnTheTaxesPage(t *testing.T) {
	w := newWorld(t, inTheEU())
	w.addRegion(t, at("ES", "Canary Islands", "IGIC", "7"))
	for _, set := range [][3]string{{"FR", "5.5", today}, {"DE", "21", "2027-01-01"}, {"DE", "20", "2027-07-01"}} {
		if err := w.svc.ScheduleEURate(t.Context(), sam, set[0], set[1], set[2]); err != nil {
			t.Fatal(err)
		}
	}
	atelier := w.customer(t, "Atelier Bleu", taxes.Place{Country: "FR", City: "Rennes"})
	w.customer(t, "Werk Drei", taxes.Place{Country: "DE", City: "Köln"})
	w.customer(t, "Werk Vier", taxes.Place{Country: "DE", City: "Kiel"})
	w.customer(t, "Isla Verde", taxes.Place{Country: "ES", Region: "Canary Islands"})
	w.customer(t, "Nordlys", taxes.Place{Country: "NO", City: "Bergen"})
	w.quote(t, atelier, "QUO-2026-0030", models.QuotePending, "2027-01-05", taxes.KindPlace, "FR")

	page, err := w.svc.Page(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if page.EU.Customers != 3 || len(page.EU.Countries) != 27 || page.Elsewhere.Customers != 1 {
		t.Errorf("%d customers in %d countries, %d elsewhere", page.EU.Customers, len(page.EU.Countries), page.Elsewhere.Customers)
	}
	of := func(country string) taxes.EUCountry { return *page.EU.Country(country) }
	for country, want := range map[string]taxes.EUCountry{
		"DE": {
			Country: "DE", Rate: 19000, Next: &taxes.Change{Rate: 21000, From: "2027-01-01"}, Standard: 19000, Own: true,
			Customers: 2, Quotes: []taxes.OpenQuote{},
		},
		"FR": {
			Country: "FR", Rate: 5500, Standard: 20000, Own: true, Customers: 1,
			Quotes: []taxes.OpenQuote{{Number: "QUO-2026-0030", Customer: "Atelier Bleu"}},
		},
		"ES": {Country: "ES", Rate: 21000, Standard: 21000, Quotes: []taxes.OpenQuote{}},
	} {
		if got := of(country); !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %+v, want %+v", country, got, want)
		}
	}
	if len(page.Regions) != 1 || page.Regions[0].Region != "Canary Islands" || page.Regions[0].Customers != 1 {
		t.Errorf("listed = %+v, want the Canary Islands alone", page.Regions)
	}

	// Before a standard rate changes, the page says what is coming.
	w.clock = time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	if page, err = w.svc.Page(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := of("EE"); got.Rate != 22000 || got.Own || got.Next == nil || *got.Next != (taxes.Change{Rate: 24000, From: "2025-07-01"}) {
		t.Errorf("Estonia before its rate changed = %+v", got)
	}

	w.rules.v.Taxes.EUVAT = false
	if page, err = w.svc.Page(t.Context()); err != nil || page.EU.Customers != 3 || page.Elsewhere.Customers != 4 {
		t.Errorf("not charged: %d in the Union, %d elsewhere, %v", page.EU.Customers, page.Elsewhere.Customers, err)
	}
}

// A business in another country of the Union, by a VAT number of that country,
// is charged no VAT, as it accounts for it itself; one in the business's own
// country is charged as anybody is. So is one whose Tax ID is not a number of
// the country they are in, which is said, as it is usually mistyped; and
// everybody is while Settings has the reverse charge off.
func TestWhoAccountsForTheVATInTheEU(t *testing.T) {
	var (
		off     = func(x *settings.Taxes) { x.EUReverse = false }
		ours    = func(x *settings.Taxes) { x.EUConsumers = settings.EUOurRate }
		outside = func(x *settings.Taxes) { x.EUNumber = "EU372000041" }
	)
	reversed := func(country string) taxes.Applied { return taxes.Applied{Kind: taxes.KindReverse, Region: country} }
	charged := func(country string, rate int) taxes.Applied {
		return taxes.Applied{Kind: taxes.KindPlace, Region: country, Rate: rate}
	}
	for _, tt := range []struct {
		name    string
		rules   *rules
		country string
		taxID   string
		want    taxes.Applied
		bad     bool
	}{
		{"in another country", inTheEU(), "FR", "FR12345678901", reversed("FR"), false},
		{"as people type it", inTheEU(), "FR", " fr 40-303.265 045", reversed("FR"), false},
		{"in Greece, whose numbers start with EL", inTheEU(), "GR", "EL123456789", reversed("GR"), false},
		{"while consumers pay the business's own rate", inTheEU(ours), "FR", "FR12345678901", reversed("FR"), false},
		{"for a business outside it", inTheEU(outside), "DE", "DE123456780", reversed("DE"), false},
		{"at home", inTheEU(), "DE", "DE123456780", charged("DE", 19000), false},
		{"with no Tax ID", inTheEU(), "FR", " ", charged("FR", 20000), false},
		{"with a mistyped one", inTheEU(), "FR", "FR4030326504", charged("FR", 20000), true},
		{"with another country's", inTheEU(), "FR", "BE0123456789", charged("FR", 20000), true},
		{"with one of the business's own country", inTheEU(ours), "FR", "DE123456780", charged("DE", 19000), true},
		{"with the reverse charge off", inTheEU(off), "FR", "FR12345678901", charged("FR", 20000), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, tt.rules)
			tt.want.Name, tt.want.Registration = "VAT", tt.rules.v.Taxes.EUNumber
			got, err := w.svc.For(t.Context(), taxes.Place{Country: tt.country, TaxID: tt.taxID}, false, today)
			if err != nil || !reflect.DeepEqual(got.Rates, []taxes.Applied{tt.want}) || got.None != "" || got.BadNumber != tt.bad {
				t.Fatalf("For = %+v, %v; want %+v, bad number %v", got, err, tt.want, tt.bad)
			}
		})
	}
}
