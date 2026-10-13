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
	"strconv"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// An empty page is today and empty lists, never nil ones, which the API
// would send as null.
func TestTheTaxesPageEmpty(t *testing.T) {
	w := newWorld(t, byLocation())
	p, err := w.svc.Page(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if p.Today != today || p.Regions == nil || len(p.Regions) != 0 || len(p.Rates) != 0 ||
		p.Exempt == nil || len(p.Exempt) != 0 || p.Elsewhere.Places == nil || p.Elsewhere.Customers != 0 {
		t.Errorf("empty page = %+v", p)
	}
}

// The page lists each state, in the order the states were added, with its
// rate today and the next change set for it, its towns in the order they
// were typed, and how many customers are there and in those towns;
// the customers in no listed state, and where they are; the named rates,
// the default first; and the customers who are exempt. A customer archived
// is in none of it.
func TestTheTaxesPage(t *testing.T) {
	w := newWorld(t, byLocation())
	in := vermont()
	in.Locals = []taxes.LocalInput{{Town: "St. Johnsbury", Rate: "1"}, {Town: "Burlington", Rate: "1"}}
	vt := w.addRegion(t, in)
	w.addRegion(t, taxes.RegionInput{Country: "US", Region: "NH", Rate: "0", Registration: ""})
	if err := w.svc.ScheduleRate(t.Context(), sam, vt.ID, "6.5", "2027-01-01"); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.ScheduleRate(t.Context(), sam, vt.ID, "7", "2027-07-01"); err != nil {
		t.Fatal(err)
	}
	w.addRate(t, "Sales tax", "6", false)
	w.addRate(t, "Reduced", "2", false)
	w.addRate(t, "Alpine", "1", false)

	archived := func(c *models.Customer) { c.ArchivedAt = &now }
	exempt := func(certificate, expires string) func(*models.Customer) {
		return func(c *models.Customer) {
			c.TaxExempt, c.ExemptionCertificate, c.ExemptionExpires = true, certificate, expires
		}
	}
	us := func(region, city string) taxes.Place { return taxes.Place{Country: "US", Region: region, City: city} }
	w.customer(t, "Birchwood Books", us("VT", "Burlington"), exempt("EX-1", "2027-06-30"))
	w.customer(t, "Old Mill Bakery", us("VT", "Burlington"), archived, exempt("EX-2", ""))
	row := w.customer(t, "Maple Row", us("VT", "Montpelier"))
	w.customer(t, "Caledonia Gear", us("VT", "st. johnsbury"), exempt("", ""))
	w.customer(t, "Granite Paper", us("NH", "Concord"))
	w.customer(t, "Hudson Print", us("NY", "Albany"))
	w.customer(t, "Lakeview Dental", us("NY", "Buffalo"))
	w.customer(t, "Maple Leaf Signs", taxes.Place{Country: "CA", Region: "ON", City: "Toronto"})
	w.customer(t, "Golden State Prints", us("CA", "Fresno"))
	w.customer(t, "Nowhere Co", taxes.Place{})
	w.customer(t, "Somewhere Co", us("", "Springfield"))

	// The open quotes each state's rate taxes, by number with the name of
	// the customer each is to, once each: not a draft, one answered, one run
	// out, nor one taxed only by its town.
	maple := w.customer(t, "Maple Row Two", us("VT", "Montpelier"))
	w.quote(t, maple, "QUO-2026-0012", models.QuotePending, today, taxes.KindState, "VT", taxes.KindState, "VT")
	w.quote(t, row, "QUO-2026-0011", models.QuotePending, "2027-01-05", taxes.KindState, "VT")
	w.quote(t, maple, "QUO-2026-0013", models.QuoteDraft, "2027-01-05", taxes.KindState, "VT")
	w.quote(t, maple, "QUO-2026-0014", models.QuoteApproved, "2027-01-05", taxes.KindState, "VT")
	w.quote(t, maple, "QUO-2026-0015", models.QuotePending, "2026-12-05", taxes.KindState, "VT")
	w.quote(t, maple, "QUO-2026-0016", models.QuotePending, "2027-01-05", taxes.KindLocal, "VT")
	w.quote(t, maple, "QUO-2026-0017", models.QuotePending, "2027-01-05", taxes.KindState, "NH")
	w.quote(t, maple, "QUO-2026-0018", models.QuotePending, "2027-01-05", taxes.KindState, "NY")
	w.quote(t, maple, "QUO-2026-0019", models.QuotePending, "2027-01-05")

	p, err := w.svc.Page(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var regions []string
	for _, r := range p.Regions {
		s := r.Region + " " + taxes.FormatRate(r.Rate) + " reg=" + r.Registration
		if r.Next != nil {
			s += " next=" + taxes.FormatRate(r.Next.Rate) + "@" + r.Next.From
		}
		for _, l := range r.Locals {
			s += " " + l.Town + "+" + taxes.FormatRate(l.Rate)
		}
		s += " customers=" + strconv.Itoa(r.Customers) + " in-towns=" + strconv.Itoa(r.InTowns)
		var quotes []string
		for _, q := range r.Quotes {
			quotes = append(quotes, q.Number+" ("+q.Customer+")")
		}
		s += " quotes=" + strings.Join(quotes, ",")
		regions = append(regions, s)
	}
	want := []string{
		"VT 6 reg=SUT-0042871 next=6.5@2027-01-01 St. Johnsbury+1 Burlington+1 customers=4 in-towns=2 " +
			"quotes=QUO-2026-0011 (Maple Row),QUO-2026-0012 (Maple Row Two)",
		"NH 0 reg= customers=1 in-towns=0 quotes=QUO-2026-0017 (Maple Row Two)",
	}
	if !reflect.DeepEqual(regions, want) {
		t.Errorf("regions =\n%s\nwant\n%s", strings.Join(regions, "\n"), strings.Join(want, "\n"))
	}
	// California and Canada share a code, and are two places.
	wantPlaces := []taxes.Count{
		{Country: "US", Region: "CA", Customers: 1}, {Country: "US", Region: "NY", Customers: 2},
		{Country: "CA", Customers: 1},
	}
	if e := p.Elsewhere; e.Customers != 6 || !reflect.DeepEqual(e.Places, wantPlaces) || e.NoPlace != 2 {
		t.Errorf("elsewhere = %+v", e)
	}
	var rates []string
	for _, r := range p.Rates {
		rates = append(rates, r.Name)
	}
	if !reflect.DeepEqual(rates, []string{"Sales tax", "Alpine", "Reduced"}) {
		t.Errorf("rates = %v, want the default first, then by name", rates)
	}
	wantExempt := []taxes.Exempt{
		{Slug: "birchwood-books", Name: "Birchwood Books", ExemptionCertificate: "EX-1", ExemptionExpires: "2027-06-30"},
		{Slug: "caledonia-gear", Name: "Caledonia Gear"},
	}
	if !reflect.DeepEqual(p.Exempt, wantExempt) {
		t.Errorf("exempt = %+v", p.Exempt)
	}
}

// Each read the page makes, failed, is an error that says what was being
// read.
func TestTheTaxesPageWhenTheDatabaseFails(t *testing.T) {
	tests := []struct {
		fault testsupport.Fault
		says  string
	}{
		{testsupport.Fault{Op: testsupport.Query, Table: "tax_regions"}, "read the states"},
		{testsupport.Fault{Op: testsupport.Query, Table: "tax_region_rates"}, "read the states' rates"},
		{testsupport.Fault{Op: testsupport.Query, Table: "tax_local_rates"}, "read the towns' rates"},
		{testsupport.Fault{Op: testsupport.Row, Table: "quote_taxes"}, "read the open quotes"},
		{testsupport.Fault{Op: testsupport.Row, Table: "customers"}, "count the customers by place"},
		{testsupport.Fault{Op: testsupport.Query, Table: "tax_rates"}, "read the rates"},
		{testsupport.Fault{Op: testsupport.Row, Table: "customers", After: 1}, "read the exempt customers"},
	}
	for _, tt := range tests {
		t.Run(tt.says, func(t *testing.T) {
			w := newWorld(t, byLocation())
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Page(t.Context()); err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("Page = %v, want an error saying %q", err, tt.says)
			}
		})
	}
}
