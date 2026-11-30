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
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock: a few minutes past midnight on December 7 in UTC,
// which is still December 6 where the business is (New York). today is that
// day, the one a rate changed now starts on.
var now = time.Date(2026, 12, 7, 0, 5, 0, 0, time.UTC)

const today = "2026-12-06"

// rules are the business's settings as the service reads them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// byLocation is a business in New York that charges each customer the
// rates where they are, with prices before tax and tax rounded on the total.
func byLocation() *rules {
	return &rules{v: settings.Values{
		General: settings.General{BusinessName: "Fjord Works", Currency: "USD", Language: "en", TimeZone: "America/New_York"},
		Taxes: settings.Taxes{
			By: "location", Prices: "before_tax", Rounding: "total", ShowRates: true, AskCertificate: true,
		},
	}}
}

// oneRate is the same business charging everyone one rate.
func oneRate() *rules {
	r := byLocation()
	r.v.Taxes.By = "one_rate"
	return r
}

// world is a service over a database of its own.
type world struct {
	db    *gorm.DB
	rules *rules
	svc   *taxes.Service
	// clock is what the service's clock says; a test moves it on.
	clock time.Time
}

func newWorld(t *testing.T, r *rules) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, rules: r, clock: now}
	w.svc = taxes.New(gdb, r, taxes.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	return w
}

// errDuplicate is what the database says, translated, of a row with a key
// another row has: one saved by someone else at the same moment.
var errDuplicate = gorm.ErrDuplicatedKey

// sam is the member of staff the tests act as.
var sam = audit.Staff(7, "Sam Ortiz")

// vermont is Vermont as Add a state or region sends it: 6%, with the 1% two
// of its towns add.
func vermont() taxes.RegionInput {
	return taxes.RegionInput{
		Country: "US", Region: "VT", Taxes: []taxes.TaxInput{{Rate: "6", Registration: "SUT-0042871"}},
		Locals: []taxes.LocalInput{{Town: "Burlington", Rate: "1"}, {Town: "St. Johnsbury", Rate: "1"}},
	}
}

// at is a place with its taxes, as Add a state or region sends it: each by
// its name and its rate from today, in pairs, with a number made of the two.
func at(country, region string, taxed ...string) taxes.RegionInput {
	in := taxes.RegionInput{Country: country, Region: region}
	for i := 0; i+1 < len(taxed); i += 2 {
		number := ""
		if taxed[i] != "" {
			number = taxed[i] + "-1"
		}
		in.Taxes = append(in.Taxes, taxes.TaxInput{Name: taxed[i], Rate: taxed[i+1], Registration: number})
	}
	return in
}

// addRegion lists in, failing the test if it cannot.
func (w *world) addRegion(t *testing.T, in taxes.RegionInput) *models.TaxRegion {
	t.Helper()
	r, err := w.svc.AddRegion(t.Context(), sam, in)
	if err != nil {
		t.Fatalf("add %s: %v", in.Region, err)
	}
	return r
}

// addRate adds a named rate, failing the test if it cannot.
func (w *world) addRate(t *testing.T, name, rate string, def bool) *models.TaxRate {
	t.Helper()
	r, err := w.svc.AddRate(t.Context(), sam, taxes.RateInput{Name: name, Rate: rate, Default: def})
	if err != nil {
		t.Fatalf("add %s: %v", name, err)
	}
	return r
}

// customer adds a customer at the place given, as the customers service
// would have kept them, then changed as each edit says. Their name tells
// them apart.
func (w *world) customer(t *testing.T, name string, p taxes.Place, edits ...func(*models.Customer)) *models.Customer {
	t.Helper()
	key := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	c := &models.Customer{
		Slug: key, Name: name, NameKey: strings.ToLower(name), Email: key + "@example.com", EmailKey: key + "@example.com",
		SendTo: []string{}, City: p.City, Region: p.Region, Country: p.Country, TermsDays: 30, Currency: "USD",
		Language: "en", Since: today, AddedBy: "Sam Ortiz", CreatedAt: w.clock, UpdatedAt: w.clock,
	}
	for _, edit := range edits {
		edit(c)
	}
	if err := w.db.Create(c).Error; err != nil {
		t.Fatalf("add customer %s: %v", name, err)
	}
	return c
}

// quote is a quote numbered number to c, standing as status and good
// until until, with a taxed line for each kind and region given in pairs.
func (w *world) quote(t *testing.T, c *models.Customer, number, status, until string, taxed ...string) {
	t.Helper()
	q := &models.Quote{
		CustomerID: c.ID, Number: number, Status: status, Title: number, IssuedOn: today, ValidUntil: until,
		Currency: "USD", SendTo: []string{}, PreparedByID: 1, CreatedBy: "Sam Ortiz", CreatedAt: w.clock,
		UpdatedAt: w.clock,
	}
	if err := w.db.Create(q).Error; err != nil {
		t.Fatalf("add quote %s: %v", number, err)
	}
	for i := 0; i+1 < len(taxed); i += 2 {
		tax := &models.QuoteTax{QuoteID: q.ID, LineNo: i/2 + 1, Kind: taxed[i], Region: taxed[i+1], Rate: 6000}
		if err := w.db.Create(tax).Error; err != nil {
			t.Fatalf("tax quote %s: %v", number, err)
		}
	}
}

// entry is an activity entry as a test reads it, its details decoded.
type entry struct {
	Actor   string
	Action  string
	Details map[string]any
}

// entries are the activity entries, the first first.
func (w *world) entries(t *testing.T) []entry {
	t.Helper()
	var rows []models.Activity
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]entry, 0, len(rows))
	for _, r := range rows {
		e := entry{Actor: r.ActorName, Action: r.Action}
		if err := json.Unmarshal([]byte(r.Details), &e.Details); err != nil {
			t.Fatalf("entry %d's details: %v", r.ID, err)
		}
		out = append(out, e)
	}
	return out
}

// last is the newest activity entry, failing the test when there is none.
func (w *world) last(t *testing.T) entry {
	t.Helper()
	all := w.entries(t)
	if len(all) == 0 {
		t.Fatal("no activity entries")
	}
	return all[len(all)-1]
}

// said is details as JSON, which compares the way a test reads it.
func said(t *testing.T, details any) string {
	t.Helper()
	b, err := json.Marshal(details)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// regionRates are a state's rates as kept, "day=rate" each, the earliest
// first.
func (w *world) regionRates(t *testing.T, regionID uint64) []string {
	t.Helper()
	var rows []models.TaxRegionRate
	if err := w.db.Where("region_id = ?", regionID).Order("starts_on").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%s=%d", r.StartsOn, r.Rate))
	}
	return out
}

// refusal is err as the API error it should be, with the field it names.
func refusal(t *testing.T, err error) (*apierr.Error, string) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want an API error", err)
	}
	field, _ := e.Details["field"].(string)
	return e, field
}
