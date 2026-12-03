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
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// snapshot is everything the service writes, as text, to tell whether a
// failure changed any of it.
func (w *world) snapshot(t *testing.T) string {
	t.Helper()
	var (
		regions []models.TaxRegion
		rates   []models.TaxRegionRate
		locals  []models.TaxLocalRate
		named   []models.TaxRate
		n       int64
	)
	for _, rows := range []any{&regions, &rates, &locals, &named} {
		if err := w.db.Order("id").Find(rows).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := w.db.Model(&models.Activity{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%+v\n%+v\n%+v\n%+v\n%d entries", regions, rates, locals, named, n)
}

// Each statement a change sends, failed in turn, is an error that says what
// was being done, and leaves the states, their rates, the named rates and
// the trail as they were: a change is all written or none of it.
func TestEveryStatementThatFailsChangesNothing(t *testing.T) {
	// Each change is made to a world with Vermont listed, 6.5% set for it
	// from New Year, France's VAT set at 5.5%, and two named rates, Sales tax
	// the default.
	type ids struct{ vt, sales, reduced uint64 }
	var (
		addRegion = func(w *world, _ ids) error {
			_, err := w.svc.AddRegion(t.Context(), sam, taxes.RegionInput{
				Country: "US", Region: "AK", Taxes: []taxes.TaxInput{{Rate: "0"}},
				Locals: []taxes.LocalInput{{Town: "Juneau", Rate: "5"}},
			})
			return err
		}
		editRegion = func(w *world, id ids) error {
			_, err := w.svc.EditRegion(t.Context(), sam, id.vt, taxes.RegionEdit{
				Taxes:  []taxes.TaxInput{{ID: id.vt, Registration: "SUT-1"}},
				Locals: []taxes.LocalInput{{Town: "Winooski", Rate: "1"}},
			})
			return err
		}
		// swapTax takes Vermont's tax off and lists another in its place.
		swapTax = func(w *world, id ids) error {
			_, err := w.svc.EditRegion(t.Context(), sam, id.vt, taxes.RegionEdit{Taxes: []taxes.TaxInput{{Rate: "5"}}})
			return err
		}
		removeRegion = func(w *world, id ids) error { return w.svc.RemoveRegion(t.Context(), sam, id.vt) }
		// scheduleNew sets a rate for a day with none; scheduleSame changes
		// the one set for New Year; scheduleBack sets it back, which tidies
		// the change away.
		scheduleNew  = func(w *world, id ids) error { return w.svc.ScheduleRate(t.Context(), sam, id.vt, "7", "2027-07-01") }
		scheduleSame = func(w *world, id ids) error { return w.svc.ScheduleRate(t.Context(), sam, id.vt, "6.75", "2027-01-01") }
		scheduleBack = func(w *world, id ids) error { return w.svc.ScheduleRate(t.Context(), sam, id.vt, "6", "2027-01-01") }
		// scheduleEU sets a country of the Union's first rate of its own;
		// resetEU takes one back.
		scheduleEU = func(w *world, _ ids) error { return w.svc.ScheduleEURate(t.Context(), sam, "DE", "21", today) }
		resetEU    = func(w *world, _ ids) error { return w.svc.ResetEURate(t.Context(), sam, "FR") }
		addRate    = func(w *world, _ ids) error {
			_, err := w.svc.AddRate(t.Context(), sam, taxes.RateInput{Name: "Alpine", Rate: "1", Default: true})
			return err
		}
		// editDefault makes Reduced the default and renames it; editRate
		// changes Reduced's rate alone.
		editDefault = func(w *world, id ids) error {
			_, err := w.svc.EditRate(t.Context(), sam, id.reduced, taxes.RateInput{Name: "Lower", Rate: "2", Default: true})
			return err
		}
		editRate = func(w *world, id ids) error {
			_, err := w.svc.EditRate(t.Context(), sam, id.reduced, taxes.RateInput{Name: "Reduced", Rate: "3"})
			return err
		}
		removeDefault = func(w *world, id ids) error { return w.svc.RemoveRate(t.Context(), sam, id.sales) }
		removeRate    = func(w *world, id ids) error { return w.svc.RemoveRate(t.Context(), sam, id.reduced) }
	)
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(*world, ids) error
		says  string
	}{
		{"add a state: looking for it", q("tax_regions", 0), addRegion, "look for the place"},
		{"add a state: listing it", op(testsupport.Create, "tax_regions", 0), addRegion, "list the tax"},
		{"add a state: its rate", op(testsupport.Create, "tax_region_rates", 0), addRegion, "set the tax's rate"},
		{"add a state: a town's rate", op(testsupport.Create, "tax_local_rates", 0), addRegion, "set Juneau's rate"},
		{"add a state: the trail", op(testsupport.Create, "activity", 0), addRegion, "record taxes.region_added"},

		{"edit a state: reading it", q("tax_regions", 0), editRegion, "read the tax"},
		{"edit a state: its taxes", q("tax_regions", 1), editRegion, "look for the place"},
		{"edit a state: taking a tax off", op(testsupport.Delete, "tax_regions", 0), swapTax, "take off the tax"},
		{"edit a state: adding a tax", op(testsupport.Create, "tax_regions", 0), swapTax, "list the tax"},
		{"edit a state: its towns", q("tax_local_rates", 0), editRegion, "read the towns' rates"},
		{"edit a state: saving it", op(testsupport.Update, "tax_regions", 0), editRegion, "change the tax"},
		{"edit a state: taking off its towns", op(testsupport.Delete, "tax_local_rates", 0), editRegion, "take off the towns' rates"},
		{"edit a state: a town's rate", op(testsupport.Create, "tax_local_rates", 0), editRegion, "set Winooski's rate"},
		{"edit a state: the trail", op(testsupport.Create, "activity", 0), editRegion, "record taxes.region_changed"},

		{"remove a state: reading it", q("tax_regions", 0), removeRegion, "read the tax"},
		{"remove a state: its taxes", q("tax_regions", 1), removeRegion, "look for the place"},
		{"remove a state: its towns", op(testsupport.Delete, "tax_local_rates", 0), removeRegion, "take off the towns' rates"},
		{"remove a state: its rates", op(testsupport.Delete, "tax_region_rates", 0), removeRegion, "take off the tax's rates"},
		{"remove a state: its tax", op(testsupport.Delete, "tax_regions", 0), removeRegion, "take off the tax"},
		{"remove a state: the trail", op(testsupport.Create, "activity", 0), removeRegion, "record taxes.region_removed"},

		{"change a rate: reading the tax", q("tax_regions", 0), scheduleNew, "read the tax"},
		{"change a rate: the rate then", q("tax_region_rates", 0), scheduleNew, "read the tax's rate"},
		{"change a rate: the day's", q("tax_region_rates", 1), scheduleNew, "read the tax's rates"},
		{"change a rate: adding it", op(testsupport.Create, "tax_region_rates", 0), scheduleNew, "set the tax's rate"},
		{"change a rate: changing the day's", op(testsupport.Update, "tax_region_rates", 0), scheduleSame, "set the tax's rate"},
		{"change a rate: reading them to tidy", q("tax_region_rates", 2), scheduleNew, "read the tax's rates"},
		{"change a rate: tidying", op(testsupport.Delete, "tax_region_rates", 0), scheduleBack, "take off a rate that changes nothing"},
		{"change a rate: the trail", op(testsupport.Create, "activity", 0), scheduleNew, "record taxes.region_rate_changed"},

		{"an EU country's rate: looking for it", q("tax_regions", 0), scheduleEU, "look for the country's own rates"},
		{"an EU country's rate: keeping it", op(testsupport.Create, "tax_regions", 0), scheduleEU, "keep the country's own rate"},
		{"an EU country's rate: setting it", op(testsupport.Create, "tax_region_rates", 0), scheduleEU, "set the tax's rate"},
		{"an EU country's rate: the trail", op(testsupport.Create, "activity", 0), scheduleEU, "record taxes.region_rate_changed"},
		{"an EU country's rate back: looking for it", q("tax_regions", 0), resetEU, "look for the country's own rates"},
		{"an EU country's rate back: its rates", q("tax_region_rates", 0), resetEU, "read the country's own rates"},
		{"an EU country's rate back: taking it off", op(testsupport.Delete, "tax_regions", 0), resetEU, "take off the tax"},
		{"an EU country's rate back: the trail", op(testsupport.Create, "activity", 0), resetEU, "record taxes.eu_rate_reset"},

		{"add a rate: reading the rates", q("tax_rates", 0), addRate, "read the rates"},
		{"add a rate: the default", op(testsupport.Update, "tax_rates", 0), addRate, "make the other rates not the default"},
		{"add a rate: adding it", op(testsupport.Create, "tax_rates", 0), addRate, "add the rate"},
		{"add a rate: the trail", op(testsupport.Create, "activity", 0), addRate, "record taxes.rate_added"},

		{"edit a rate: reading it", q("tax_rates", 0), editDefault, "read the rate"},
		{"edit a rate: looking for the name", q("tax_rates", 1), editDefault, "look for the name"},
		{"edit a rate: the default", op(testsupport.Update, "tax_rates", 0), editDefault, "make the other rates not the default"},
		{"edit a rate: saving it", op(testsupport.Update, "tax_rates", 0), editRate, "change the rate"},
		{"edit a rate: the trail", op(testsupport.Create, "activity", 0), editRate, "record taxes.rate_changed"},

		{"remove a rate: reading it", q("tax_rates", 0), removeRate, "read the rate"},
		{"remove a rate: counting the others", q("tax_rates", 1), removeDefault, "count the rates"},
		{"remove a rate: removing it", op(testsupport.Delete, "tax_rates", 0), removeRate, "remove the rate"},
		{"remove a rate: the trail", op(testsupport.Create, "activity", 0), removeRate, "record taxes.rate_removed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, byLocation())
			vt := w.addRegion(t, vermont())
			if err := w.svc.ScheduleRate(t.Context(), sam, vt.ID, "6.5", "2027-01-01"); err != nil {
				t.Fatal(err)
			}
			if err := w.svc.ScheduleEURate(t.Context(), sam, "FR", "5.5", today); err != nil {
				t.Fatal(err)
			}
			sales := w.addRate(t, "Sales tax", "6", false)
			reduced := w.addRate(t, "Reduced", "2", false)
			before := w.snapshot(t)
			w.clock = now.Add(time.Hour)

			// The fault holds for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w, ids{vt: vt.ID, sales: sales.ID, reduced: reduced.ID})
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
