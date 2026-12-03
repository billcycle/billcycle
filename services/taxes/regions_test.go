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
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// A state is listed with its rate from today, its registration and its
// towns' rates, by its code or its name, and the trail says who listed it
// at what rate.
func TestAddingAState(t *testing.T) {
	w := newWorld(t, byLocation())
	in := vermont()
	in.Country, in.Region, in.Taxes[0].Registration = " us ", "Vermont", "  SUT   0042871 "
	in.Locals[1].Town = "  St.   Johnsbury "
	vt := w.addRegion(t, in)

	if vt.Country != "US" || vt.Region != "VT" || vt.Registration != "SUT 0042871" || !vt.CreatedAt.Equal(now) {
		t.Errorf("listed = %+v", vt)
	}
	if got := w.regionRates(t, vt.ID); !reflect.DeepEqual(got, []string{today + "=6000"}) {
		t.Errorf("rates = %v, want 6%% from today", got)
	}
	var locals []models.TaxLocalRate
	if err := w.db.Where("region_id = ?", vt.ID).Order("town_key").Find(&locals).Error; err != nil {
		t.Fatal(err)
	}
	if len(locals) != 2 || locals[0].Town != "Burlington" || locals[0].TownKey != "burlington" || locals[0].Rate != 1000 ||
		locals[1].Town != "St. Johnsbury" || locals[1].TownKey != "st. johnsbury" {
		t.Errorf("towns = %+v", locals)
	}
	if e := w.last(t); e.Actor != "Sam Ortiz" || e.Action != taxes.ActionRegionAdded || said(t, e.Details) != `{"rate":"6","region":"VT"}` {
		t.Errorf("entry = %+v", e)
	}

	// A state listed already is told so, under the state.
	_, err := w.svc.AddRegion(t.Context(), sam, at("US", "vt", "", "7"))
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "region" ||
		e.Message != "VT is listed already: change its rate or edit it instead." {
		t.Errorf("listed again = %v (%s)", err, field)
	}
}

// What Add a state or region refuses, each under the field it is about,
// with nothing written.
func TestAddingAStateRefuses(t *testing.T) {
	long := strings.Repeat("x", 256)
	many := make([]taxes.LocalInput, 201)
	for i := range many {
		many[i] = taxes.LocalInput{Town: fmt.Sprintf("Town %d", i), Rate: "1"}
	}
	tests := []struct {
		name  string
		edit  func(*taxes.RegionInput)
		field string
		says  string
	}{
		{"no country", func(in *taxes.RegionInput) { in.Country = "" }, "country", "Choose a country."},
		{"a country nobody knows", func(in *taxes.RegionInput) { in.Country = "XX" }, "country", "Choose a country."},
		{"no state", func(in *taxes.RegionInput) { in.Region = " " }, "region", `"" is not a state of the United States.`},
		{"not a state", func(in *taxes.RegionInput) { in.Region = " Vermonty " }, "region", `"Vermonty" is not a state of the United States.`},
		{"no rate", func(in *taxes.RegionInput) { in.Taxes[0].Rate = "" }, "taxes.0.rate", "A rate is a percentage"},
		{"no tax", func(in *taxes.RegionInput) { in.Taxes = nil }, "taxes", "Give the tax charged there, with its rate."},
		{"two taxes of a state's", func(in *taxes.RegionInput) { in.Taxes = append(in.Taxes, in.Taxes[0]) }, "taxes", "A state has one sales tax"},
		{"a registration too long", func(in *taxes.RegionInput) { in.Taxes[0].Registration = long }, "taxes.0.registration", "A registration number is 255 characters at most."},
		{"a town with no name", func(in *taxes.RegionInput) { in.Locals[1].Town = " " }, "locals.1.town", "Each town's rate needs its town."},
		{"a town's name too long", func(in *taxes.RegionInput) { in.Locals[0].Town = long[:129] }, "locals.0.town", "A town's name is 128 characters at most."},
		{"a town's name that is not text", func(in *taxes.RegionInput) { in.Locals[0].Town = "Burl\xffington" }, "locals.0.town", "A town's name is 128 characters at most."},
		{"a town twice", func(in *taxes.RegionInput) { in.Locals[1].Town = "BURLINGTON" }, "locals.1.town", "BURLINGTON is listed twice."},
		{"a town's rate", func(in *taxes.RegionInput) { in.Locals[1].Rate = "one" }, "locals.1.rate", "A rate is a percentage"},
		{"too many towns", func(in *taxes.RegionInput) { in.Locals = many }, "locals", "A state can list 200 towns' rates at most."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, byLocation())
			in := vermont()
			tt.edit(&in)
			_, err := w.svc.AddRegion(t.Context(), sam, in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || !strings.HasPrefix(e.Message, tt.says) {
				t.Fatalf("AddRegion = %v under %q; want %q under %q", err, field, tt.says, tt.field)
			}
			var n int64
			if err := w.db.Model(&models.TaxRegion{}).Count(&n).Error; err != nil || n != 0 || len(w.entries(t)) != 0 {
				t.Fatalf("a refusal wrote something: %d states", n)
			}
		})
	}
}

// Edit saves a state's registration and its towns, and the trail names
// which of them changed. Nothing is written when nothing did, which is the
// same towns at the same rates in any order.
func TestEditingAState(t *testing.T) {
	w := newWorld(t, byLocation())
	vt := w.addRegion(t, vermont())
	edit := func(e taxes.RegionEdit) *models.TaxRegion {
		t.Helper()
		got, err := w.svc.EditRegion(t.Context(), sam, vt.ID, e)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	number := func(n string) []taxes.TaxInput { return []taxes.TaxInput{{ID: vt.ID, Registration: n}} }
	same := taxes.RegionEdit{Taxes: number("SUT-0042871"), Locals: []taxes.LocalInput{
		{Town: "St. Johnsbury", Rate: "1.000"}, {Town: "Burlington", Rate: "1"},
	}}
	w.clock = now.Add(time.Hour)
	if got := edit(same); !got.UpdatedAt.Equal(now) || len(w.entries(t)) != 1 {
		t.Errorf("nothing changed, yet the state was saved (%v) or the trail written", got.UpdatedAt)
	}

	got := edit(taxes.RegionEdit{Taxes: number("SUT-0042872"), Locals: same.Locals})
	if got.Registration != "SUT-0042872" || !got.UpdatedAt.Equal(now.Add(time.Hour)) {
		t.Errorf("edited = %+v", got)
	}
	if e := w.last(t); e.Action != taxes.ActionRegionChanged || said(t, e.Details) != `{"fields":["registration"],"region":"VT"}` {
		t.Errorf("entry = %+v", e)
	}

	// A town's name written another way is a change; so is a town's rate.
	edit(taxes.RegionEdit{Taxes: number("SUT-0042872"), Locals: []taxes.LocalInput{
		{Town: "St. johnsbury", Rate: "1"}, {Town: "Burlington", Rate: "1"},
	}})
	if e := w.last(t); said(t, e.Details) != `{"fields":["locals"],"region":"VT"}` {
		t.Errorf("entry = %+v", e)
	}
	edit(taxes.RegionEdit{Taxes: number(""), Locals: []taxes.LocalInput{{Town: "Winooski", Rate: "1"}}})
	if e := w.last(t); said(t, e.Details) != `{"fields":["registration","locals"],"region":"VT"}` {
		t.Errorf("entry = %+v", e)
	}
	var locals []models.TaxLocalRate
	if err := w.db.Where("region_id = ?", vt.ID).Find(&locals).Error; err != nil {
		t.Fatal(err)
	}
	if len(locals) != 1 || locals[0].Town != "Winooski" || locals[0].TownKey != "winooski" {
		t.Errorf("towns = %+v, want Winooski alone", locals)
	}

	// What it refuses, it refuses under the field it is about.
	for name, e := range map[string]taxes.RegionEdit{
		"taxes":                {},
		"taxes.0.registration": {Taxes: number(strings.Repeat("x", 256))},
		"locals.0.rate":        {Taxes: number(""), Locals: []taxes.LocalInput{{Town: "Winooski", Rate: "110"}}},
	} {
		if _, err := w.svc.EditRegion(t.Context(), sam, vt.ID, e); err == nil {
			t.Errorf("EditRegion took a bad %s", name)
		} else if _, field := refusal(t, err); field != name {
			t.Errorf("EditRegion refused %q, want %q", field, name)
		}
	}
	if _, err := w.svc.EditRegion(t.Context(), sam, vt.ID+100, same); err == nil {
		t.Error("EditRegion found a state never listed")
	} else if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound || e.Message != "That place is not listed." {
		t.Errorf("EditRegion of a state never listed = %v", err)
	}
}

// A state taken off goes with its rates and its towns, and the trail says
// which it was.
func TestRemovingAState(t *testing.T) {
	w := newWorld(t, byLocation())
	vt := w.addRegion(t, vermont())
	nh := w.addRegion(t, at("US", "NH", "", "0"))
	if err := w.svc.ScheduleRate(t.Context(), sam, vt.ID, "6.5", "2027-01-01"); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.RemoveRegion(t.Context(), sam, vt.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []any{&models.TaxRegionRate{}, &models.TaxLocalRate{}} {
		var n int64
		if err := w.db.Model(table).Where("region_id = ?", vt.ID).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%T rows left: %d, %v", table, n, err)
		}
	}
	var left []models.TaxRegion
	if err := w.db.Find(&left).Error; err != nil || len(left) != 1 || left[0].ID != nh.ID {
		t.Errorf("states left = %+v, %v; want New Hampshire alone", left, err)
	}
	if e := w.last(t); e.Action != taxes.ActionRegionRemoved || said(t, e.Details) != `{"region":"VT"}` {
		t.Errorf("entry = %+v", e)
	}
	if err := w.svc.RemoveRegion(t.Context(), sam, vt.ID); err == nil {
		t.Error("RemoveRegion took off a state twice")
	} else if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound {
		t.Errorf("RemoveRegion again = %v", err)
	}
}

// A state's rate changes from a day, today or later. A second change for
// the same day replaces the first, and one back to the rate before takes
// the change away; the trail says each, with the rate before it.
func TestChangingAStatesRate(t *testing.T) {
	w := newWorld(t, byLocation())
	vt := w.addRegion(t, vermont())
	schedule := func(rate, from string) {
		t.Helper()
		if err := w.svc.ScheduleRate(t.Context(), sam, vt.ID, rate, from); err != nil {
			t.Fatalf("schedule %s from %s: %v", rate, from, err)
		}
	}
	check := func(want ...string) {
		t.Helper()
		if got := w.regionRates(t, vt.ID); !reflect.DeepEqual(got, want) {
			t.Errorf("rates = %v, want %v", got, want)
		}
	}

	schedule("6.5", " 2027-01-01 ")
	check(today+"=6000", "2027-01-01=6500")
	if e := w.last(t); e.Action != taxes.ActionRegionRate ||
		said(t, e.Details) != `{"after":"6.5","before":"6","from":"2027-01-01","region":"VT"}` {
		t.Errorf("entry = %+v", e)
	}
	schedule("6.75", "2027-01-01")
	check(today+"=6000", "2027-01-01=6750")
	if e := w.last(t); said(t, e.Details) != `{"after":"6.75","before":"6.5","from":"2027-01-01","region":"VT"}` {
		t.Errorf("entry = %+v", e)
	}
	schedule("6", "2027-01-01")
	check(today + "=6000")

	// From today, the rate today is the one changed.
	schedule("7", today)
	check(today + "=7000")

	// Two changes ahead, and the later set back to the earlier's rate.
	schedule("7.5", "2027-01-01")
	schedule("8", "2027-07-01")
	schedule("7.5", "2027-07-01")
	check(today+"=7000", "2027-01-01=7500")
}

// What a change of rate refuses, under the field it is about.
func TestChangingAStatesRateRefuses(t *testing.T) {
	w := newWorld(t, byLocation())
	vt := w.addRegion(t, vermont())
	if err := w.svc.ScheduleRate(t.Context(), sam, vt.ID, "6.5", "2027-01-01"); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, rate, from, field, says string
	}{
		{"no rate", "", "2027-01-01", "rate", "A rate is a percentage"},
		{"no day", "7", "", "from", "Give the day the new rate starts on."},
		{"not a day", "7", "2027-02-30", "from", "Give the day the new rate starts on."},
		{"a day gone", "7", "2026-12-05", "from", "A new rate can start today at the earliest: documents already issued keep theirs."},
		{"the rate today", "6", today, "rate", "That is VT's rate on that day already."},
		{"the rate set for that day", "6.5", "2027-01-01", "rate", "That is VT's rate on that day already."},
		{"the rate in force then", "6.5", "2027-03-01", "rate", "That is VT's rate on that day already."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := w.svc.ScheduleRate(t.Context(), sam, vt.ID, tt.rate, tt.from)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || !strings.HasPrefix(e.Message, tt.says) {
				t.Fatalf("ScheduleRate = %v under %q; want %q under %q", err, field, tt.says, tt.field)
			}
		})
	}
	if got := w.regionRates(t, vt.ID); !reflect.DeepEqual(got, []string{today + "=6000", "2027-01-01=6500"}) {
		t.Errorf("a refusal changed the rates: %v", got)
	}
	err := w.svc.ScheduleRate(t.Context(), sam, vt.ID+100, "7", "2027-01-01")
	if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound {
		t.Errorf("ScheduleRate of a state never listed = %v", err)
	}
}

// A state listed by someone else at the same moment is told it is listed
// already, as the form would have said a moment later.
func TestAddingAStateListedAtTheSameMoment(t *testing.T) {
	w := newWorld(t, byLocation())
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "tax_regions", Err: errDuplicate})
	_, err := w.svc.AddRegion(t.Context(), sam, vermont())
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "region" {
		t.Fatalf("AddRegion = %v, want listed already", err)
	}
}

// Whether a place leaves its taxes to customers with a Tax ID is kept on each
// of them, those added to it later too, and changed for all of them at once.
// The trail says so, and the page.
func TestThePlaceThatLeavesItsTaxes(t *testing.T) {
	w := newWorld(t, byLocation())
	in := at("CA", "QC", "GST", "5")
	in.ReverseCharge = true
	gst := w.addRegion(t, in)
	if e, want := w.last(t), `{"country":"CA","region":"QC","reverse_charge":true,"taxes":[{"name":"GST","rate":"5"}]}`; said(t, e.Details) != want {
		t.Errorf("entry = %+v, want %s", e, want)
	}
	kept := func(want string) {
		t.Helper()
		var listed []models.TaxRegion
		if err := w.db.Order("id").Find(&listed).Error; err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, x := range listed {
			got = append(got, fmt.Sprintf("%s %v", x.Name, x.ReverseCharge))
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("kept %q, want %q", got, want)
		}
	}
	edit := taxes.RegionEdit{Taxes: []taxes.TaxInput{
		{ID: gst.ID, Name: "GST", Registration: "GST-1"}, {Name: "QST", Rate: "9.975"},
	}, ReverseCharge: true}
	save := func(fields string) {
		t.Helper()
		if _, err := w.svc.EditRegion(t.Context(), sam, gst.ID, edit); err != nil {
			t.Fatal(err)
		}
		if e, want := w.last(t), `{"country":"CA","fields":[`+fields+`],"region":"QC"}`; said(t, e.Details) != want {
			t.Errorf("entry = %+v, want %s", e, want)
		}
	}
	save(`"taxes"`)
	kept("GST true, QST true")
	page, err := w.svc.Page(t.Context())
	if err != nil || len(page.Regions) != 1 || !page.Regions[0].ReverseCharge {
		t.Errorf("the page = %+v, %v; want one place that leaves its taxes", page.Regions, err)
	}
	edit.Taxes[1] = taxes.TaxInput{ID: w.taxID(t, "CA", "QC", "QST"), Name: "QST"}
	edit.ReverseCharge = false
	save(`"reverse_charge"`)
	kept("GST false, QST false")
}
