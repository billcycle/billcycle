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

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// listed are the taxes kept, in the order they were listed, as text: where
// each is charged, its name and its number.
func (w *world) listed(t *testing.T) []string {
	t.Helper()
	var rows []models.TaxRegion
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, strings.Join([]string{taxes.PlaceCode(r.Country, r.Region), r.Name, r.Registration}, " "))
	}
	return out
}

// taxID is the ID of a tax listed, by where it is charged and its name. The
// next one listed need not have the next number: a cluster leaves some out.
func (w *world) taxID(t *testing.T, country, region, name string) uint64 {
	t.Helper()
	var r models.TaxRegion
	if err := w.db.Where("country = ? AND region = ? AND name = ?", country, region, name).Take(&r).Error; err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// A country, or a region of it, is listed with every tax charged there, each
// at its rate from today, and the trail names them. A state's sales tax is
// named by the state alone, so a name given it is not kept.
func TestAddingAPlaceInAnyCountry(t *testing.T) {
	w := newWorld(t, byLocation())
	qc := w.addRegion(t, taxes.RegionInput{Country: "ca", Region: "québec", Taxes: []taxes.TaxInput{
		{Name: "  GST ", Rate: "5", Registration: "123456789  RT0001"},
		{Name: "QST", Rate: "9.975", Registration: "1234567890 TQ0001"},
	}})
	if got, want := w.listed(t), []string{"CA-QC GST 123456789 RT0001", "CA-QC QST 1234567890 TQ0001"}; !reflect.DeepEqual(got, want) {
		t.Errorf("listed = %q, want %q", got, want)
	}
	if qc.Name != "GST" {
		t.Errorf("AddRegion = %+v, want the first of its taxes", qc)
	}
	if got := w.regionRates(t, w.taxID(t, "CA", "QC", "QST")); !reflect.DeepEqual(got, []string{today + "=9975"}) {
		t.Errorf("the QST's rates = %v, want 9.975%% from today", got)
	}
	if e := w.last(t); e.Action != taxes.ActionRegionAdded || said(t, e.Details) !=
		`{"country":"CA","region":"QC","taxes":[{"name":"GST","rate":"5"},{"name":"QST","rate":"9.975"}]}` {
		t.Errorf("entry = %+v", e)
	}

	// The rest of the country is a place of its own, and so is a state, whose
	// tax has no name.
	w.addRegion(t, at("CA", "", "GST", "5"))
	w.addRegion(t, at("US", "VT", "Sales tax", "6"))
	if got := w.listed(t)[2:]; !reflect.DeepEqual(got, []string{"CA GST GST-1", "US-VT  Sales tax-1"}) {
		t.Errorf("listed = %q", got)
	}

	// Each is listed once, however it is written, and told so under what
	// names it.
	for _, tt := range []struct {
		in          taxes.RegionInput
		field, says string
	}{
		{at("CA", "Quebec", "PST", "7"), "region", "QC is listed already: change its rate or edit it instead."},
		{at("CA", " ", "PST", "7"), "country", "Canada is listed already: change its rate or edit it instead."},
	} {
		_, err := w.svc.AddRegion(t.Context(), sam, tt.in)
		if e, field := refusal(t, err); e.Status != http.StatusConflict || field != tt.field || e.Message != tt.says {
			t.Errorf("listed again = %v (%s), want %q under %s", err, field, tt.says, tt.field)
		}
	}
}

// What Add a state or region refuses of a place outside the United States,
// each under the field it is about, with nothing written.
func TestAddingAPlaceRefuses(t *testing.T) {
	long := strings.Repeat("x", 65)
	tests := []struct {
		name  string
		in    taxes.RegionInput
		field string
		says  string
	}{
		{"not a province", at("CA", " Acadia ", "GST", "5"), "region", `"Acadia" is not a province of Canada.`},
		{"a region's name too long", at("DE", long[:61], "VAT", "19"), "region", "A region's name is 60 characters at most."},
		{"a region's name that is not text", at("DE", "Bay\xffern", "VAT", "19"), "region", "A region's name is 60 characters at most."},
		{"no name", at("GB", "", " ", "20"), "taxes.0.name", "Say what the tax is called there, such as VAT or GST."},
		{"a name too long", at("GB", "", long, "20"), "taxes.0.name", "A tax's name is 64 characters at most."},
		{"a name twice", at("CA", "QC", "GST", "5", "gst", "9.975"), "taxes.1.name", "gst is listed twice."},
		{"a rate", at("CA", "QC", "GST", "5", "QST", "some"), "taxes.1.rate", "A rate is a percentage"},
		{"too many", at("CA", "QC", "a", "1", "b", "1", "c", "1", "d", "1", "e", "1", "f", "1"), "taxes", "A place can list 5 taxes at most."},
		{"a town's rate", taxes.RegionInput{
			Country: "GB", Taxes: []taxes.TaxInput{{Name: "VAT", Rate: "20"}},
			Locals: []taxes.LocalInput{{Town: "Dover", Rate: "1"}},
		}, "locals", "Only the towns of a US state have rates of their own here."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, byLocation())
			_, err := w.svc.AddRegion(t.Context(), sam, tt.in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || !strings.HasPrefix(e.Message, tt.says) {
				t.Fatalf("AddRegion = %v under %q; want %q under %q", err, field, tt.says, tt.field)
			}
			if got := w.listed(t); len(got) != 0 || len(w.entries(t)) != 0 {
				t.Fatalf("a refusal wrote something: %q", got)
			}
		})
	}
}

// Edit saves a place's taxes together: one renamed or given another number,
// one added from today, and one taken off with its rates, whose name another
// can then have. A listed tax's rate is left as it is, whatever is sent.
func TestEditingAPlacesTaxes(t *testing.T) {
	w := newWorld(t, byLocation())
	sk := w.addRegion(t, at("CA", "SK", "GST", "5", "Old", "7"))
	edit := func(in ...taxes.TaxInput) *models.TaxRegion {
		t.Helper()
		got, err := w.svc.EditRegion(t.Context(), sam, sk.ID, taxes.RegionEdit{Taxes: in})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	old := w.taxID(t, "CA", "SK", "Old")
	edit(taxes.TaxInput{ID: sk.ID, Name: "GST", Rate: "50", Registration: "GST-1"}, taxes.TaxInput{Name: "PST", Rate: "6"})
	if got, want := w.listed(t), []string{"CA-SK GST GST-1", "CA-SK PST "}; !reflect.DeepEqual(got, want) {
		t.Errorf("listed = %q, want %q", got, want)
	}
	if got := w.regionRates(t, sk.ID); !reflect.DeepEqual(got, []string{today + "=5000"}) {
		t.Errorf("the GST's rates = %v, want it left as it was", got)
	}
	if got := w.regionRates(t, old); len(got) != 0 {
		t.Errorf("the rates of the tax taken off = %v, want none left", got)
	}
	if e := w.last(t); e.Action != taxes.ActionRegionChanged || said(t, e.Details) != `{"country":"CA","fields":["taxes"],"region":"SK"}` {
		t.Errorf("entry = %+v", e)
	}

	// The first may go too: the place is then changed by the next one's ID.
	pst := w.taxID(t, "CA", "SK", "PST")
	if got := edit(taxes.TaxInput{ID: pst, Name: "GST", Registration: "PST-1"}); got.ID != pst {
		t.Errorf("EditRegion = %+v, want the tax left", got)
	}
	if got := w.listed(t); !reflect.DeepEqual(got, []string{"CA-SK GST PST-1"}) {
		t.Errorf("listed = %q, want the PST under the name the GST had", got)
	}
	if e := w.last(t); said(t, e.Details) != `{"country":"CA","fields":["taxes","registration"],"region":"SK"}` {
		t.Errorf("entry = %+v", e)
	}

	// One taken off since by somebody else cannot be saved.
	_, err := w.svc.EditRegion(t.Context(), sam, pst, taxes.RegionEdit{Taxes: []taxes.TaxInput{
		{ID: pst, Name: "GST"}, {ID: old, Name: "Old"},
	}})
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "taxes.1.name" ||
		e.Message != "Somebody has taken that tax off since. Take it off here too, or add it again." {
		t.Errorf("EditRegion of a tax gone = %v under %q", err, field)
	}
}

// A place's taxes cannot swap names in one save, as each is kept by the name
// it has there; the form is told which to rename first. Nor is a tax listed
// by somebody else at the same moment a failure of the server's.
func TestEditingAPlaceIntoAClash(t *testing.T) {
	w := newWorld(t, byLocation())
	qc := w.addRegion(t, at("CA", "QC", "GST", "5", "QST", "9.975"))
	_, err := w.svc.EditRegion(t.Context(), sam, qc.ID, taxes.RegionEdit{Taxes: []taxes.TaxInput{
		{ID: qc.ID, Name: "QST"}, {ID: w.taxID(t, "CA", "QC", "QST"), Name: "GST"},
	}})
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "taxes.0.name" ||
		e.Message != "Another tax there is still called QST: give that one its new name first." {
		t.Errorf("EditRegion swapping names = %v under %q", err, field)
	}
	if got := w.listed(t); !reflect.DeepEqual(got, []string{"CA-QC GST GST-1", "CA-QC QST QST-1"}) {
		t.Errorf("listed = %q, want both left as they were", got)
	}

	gb := w.addRegion(t, at("GB", "", "VAT", "20"))
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Create, Table: "tax_regions", Err: errDuplicate})
	_, err = w.svc.EditRegion(t.Context(), sam, gb.ID, taxes.RegionEdit{Taxes: []taxes.TaxInput{
		{ID: gb.ID, Name: "VAT"}, {Name: "Levy", Rate: "1"},
	}})
	if e, field := refusal(t, err); e.Status != http.StatusConflict || field != "country" {
		t.Errorf("EditRegion = %v under %q, want a conflict", err, field)
	}
}

// Each of a place's taxes changes from a day by itself, and the trail names
// it; and the place is taken off whole.
func TestChangingAndRemovingAPlace(t *testing.T) {
	w := newWorld(t, byLocation())
	qc := w.addRegion(t, at("CA", "QC", "GST", "5", "QST", "9.975"))
	gb := w.addRegion(t, at("GB", "", "VAT", "20"))
	qst := w.taxID(t, "CA", "QC", "QST")
	if err := w.svc.ScheduleRate(t.Context(), sam, qst, "10", "2027-01-01"); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(w.regionRates(t, qc.ID), w.regionRates(t, qst)); got != "["+today+"=5000] ["+today+"=9975 2027-01-01=10000]" {
		t.Errorf("rates = %s, want the QST's changed alone", got)
	}
	if e := w.last(t); e.Action != taxes.ActionRegionRate || said(t, e.Details) !=
		`{"after":"10","before":"9.975","country":"CA","from":"2027-01-01","name":"QST","region":"QC"}` {
		t.Errorf("entry = %+v", e)
	}
	err := w.svc.ScheduleRate(t.Context(), sam, qst, "10", "2027-01-01")
	if e, _ := refusal(t, err); e.Message != "That is QST's rate on that day already." {
		t.Errorf("the same again = %v", err)
	}

	// Either of its taxes names the place to take off.
	if err := w.svc.RemoveRegion(t.Context(), sam, qst); err != nil {
		t.Fatal(err)
	}
	if got := w.listed(t); !reflect.DeepEqual(got, []string{"GB VAT VAT-1"}) {
		t.Errorf("listed = %q, want the United Kingdom alone", got)
	}
	if e := w.last(t); e.Action != taxes.ActionRegionRemoved || said(t, e.Details) != `{"country":"CA","region":"QC"}` {
		t.Errorf("entry = %+v", e)
	}
	if got := w.regionRates(t, gb.ID); !reflect.DeepEqual(got, []string{today + "=20000"}) {
		t.Errorf("the United Kingdom's rates = %v, want them left", got)
	}
}
