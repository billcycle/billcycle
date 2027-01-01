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

package reports_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/testsupport"
)

// state, town and oneRate are tax lines as an invoice keeps them, of base
// at rate, in thousandths of a percent, coming to amount.
func state(region string, rate int, base, amount int64) models.InvoiceTax {
	return models.InvoiceTax{Kind: taxes.KindState, Region: region, Rate: rate, Base: base, Amount: amount}
}

func town(region, name string, rate int, base, amount int64) models.InvoiceTax {
	return models.InvoiceTax{Kind: taxes.KindLocal, Region: region, Town: name, Rate: rate, Base: base, Amount: amount}
}

// abroad is a tax charged by its own name in a place outside the United
// States, by the place's code.
func abroad(place, name string, rate int, base, amount int64) models.InvoiceTax {
	return models.InvoiceTax{Kind: taxes.KindPlace, Region: place, Name: name, Rate: rate, Base: base, Amount: amount}
}

func oneRate(name string, rate int, base, amount int64) models.InvoiceTax {
	return models.InvoiceTax{Kind: taxes.KindRate, Name: name, Rate: rate, Base: base, Amount: amount}
}

// taxedBy is an invoice with the tax lines given, whose tax its total
// adds.
func taxedBy(lines ...models.InvoiceTax) func(*models.Invoice) {
	return func(i *models.Invoice) {
		for _, l := range lines {
			i.TaxTotal += l.Amount
		}
		i.Total = i.Subtotal + i.TaxTotal - i.Deposit
	}
}

// taxed bills c an invoice of subtotal dated issued with the tax lines
// given, as edits then change it.
func (w *world) taxed(t *testing.T, c models.Customer, issued string, subtotal int64, lines []models.InvoiceTax,
	edits ...func(*models.Invoice),
) models.Invoice {
	t.Helper()
	i := w.bill(t, c, issued, subtotal, append([]func(*models.Invoice){taxedBy(lines...)}, edits...)...)
	for n, l := range lines {
		l.InvoiceID, l.LineNo = i.ID, n+1
		if err := w.db.Create(&l).Error; err != nil {
			t.Fatal(err)
		}
	}
	return i
}

// fee adds a late fee of amount to i, taxed at the lines given, removed
// since when removed is.
func (w *world) fee(t *testing.T, i models.Invoice, amount int64, removed bool, lines ...models.LateFeeTax) {
	t.Helper()
	f := models.LateFee{InvoiceID: i.ID, FeeNo: 1, AddedOn: "2026-04-01", AddedAt: now, Amount: amount, Taxes: lines}
	for _, l := range lines {
		f.Tax += l.Amount
	}
	f.Total = f.Amount + f.Tax
	if removed {
		f.FeeNo, f.RemovedAt, f.RemovedBy = 2, &now, "Sam Ortiz"
	}
	if err := w.db.Create(&f).Error; err != nil {
		t.Fatal(err)
	}
}

// credit issues c a credit note of amount on day, taxed at the lines given,
// in the state given.
func (w *world) credit(t *testing.T, c models.Customer, day, status string, amount int64,
	lines ...models.CreditNoteTax,
) {
	t.Helper()
	n := models.CreditNote{
		CustomerID: c.ID, Number: fmt.Sprintf("CN-%s-%d", day, amount), Status: status, Reason: "Returned",
		IssuedOn: day, Currency: c.Currency, Amount: amount, Taxable: len(lines) > 0, IssuedBy: "Sam Ortiz",
		IssuedAt: now, UpdatedAt: now,
	}
	for _, l := range lines {
		n.TaxTotal += l.Amount
	}
	n.Total, n.Unused = n.Amount+n.TaxTotal, n.Amount+n.TaxTotal
	if err := w.db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	for _, l := range lines {
		l.CreditNoteID = n.ID
		if err := w.db.Create(&l).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// taxWorld is a year of sales tax, by location. Vermont charges 6%, and
// 1% more in Burlington, Stowe and Rutland; Maine 5.5%; New Hampshire
// nothing. There are named rates too, for one rate everywhere: Sales tax,
// the default, at 6%, and Reduced, at 2%.
//
// Harbor & Pine, in Burlington, paid for a firewall in February, both
// rates on it; paid the deposit of a quote in September, billed with no
// tax, and its rest in November, taxed on all of the work; owes for a
// workstation, both rates on it, part paid, and a late fee taxed at the
// state's rate; paid for one last December;
// and was given a credit note in November for a returned part, both rates
// on it, and one in June since voided. Kestrel, in Montpelier, paid in May
// for equipment and services, the state's rate on the equipment, and for a
// late fee taxed at it, a fee removed since aside; and in August for
// services alone. Pine Ridge, in Maine, owes for a printer. Mapleton, exempt,
// paid in March and owes for November. Nordlicht, in euros, paid in April at
// the named rate.
func taxWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	sam := audit.Staff(1, "Sam Ortiz")
	if _, err := w.taxes.AddRegion(t.Context(), sam, taxes.RegionInput{
		Country: "US", Region: "VT", Taxes: []taxes.TaxInput{{Rate: "6", Registration: "Vermont account 4021-7781"}},
		Locals: []taxes.LocalInput{{Town: "Burlington", Rate: "1"}, {Town: "Stowe", Rate: "1"}, {Town: "Rutland", Rate: "1"}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, r := range []taxes.RegionInput{
		{Country: "US", Region: "ME", Taxes: []taxes.TaxInput{{Rate: "5.5", Registration: "Maine registration 1186-0042"}}},
		{Country: "US", Region: "NH", Taxes: []taxes.TaxInput{{Rate: "0"}}},
	} {
		if _, err := w.taxes.AddRegion(t.Context(), sam, r); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []taxes.RateInput{{Name: "Sales tax", Rate: "6", Default: true}, {Name: "Reduced", Rate: "2"}} {
		if _, err := w.taxes.AddRate(t.Context(), sam, r); err != nil {
			t.Fatal(err)
		}
	}

	harbor := w.customer(t, "Harbor & Pine Dental", "USD")
	kestrel := w.customer(t, "Kestrel Law", "USD", func(c *models.Customer) { c.City = "Montpelier" })
	pine := w.customer(t, "Pine Ridge Printing", "USD", func(c *models.Customer) { c.City, c.Region = "Portland", "ME" })
	mapleton := w.customer(t, "Mapleton Library Foundation", "USD", func(c *models.Customer) {
		c.TaxExempt, c.ExemptionCertificate = true, "EX-2231"
	})
	w.customer(t, "Old Mill Library", "USD", func(c *models.Customer) { c.TaxExempt, c.ArchivedAt = true, &now })
	nordlicht := w.customer(t, "Nordlicht GmbH", "EUR")

	w.taxed(t, harbor, "2026-02-01", 89000,
		[]models.InvoiceTax{state("VT", 6000, 89000, 5340), town("VT", "Burlington", 1000, 89000, 890)},
		paidOn("2026-02-10"))
	w.bill(t, harbor, "2026-08-25", 20000, paidOn("2026-09-01"))
	w.taxed(t, harbor, "2026-11-10", 50000,
		[]models.InvoiceTax{state("VT", 6000, 50000, 3000), town("VT", "Burlington", 1000, 50000, 500)},
		func(i *models.Invoice) { i.Deposit, i.Total = 20000, i.Total-20000 }, paidOn("2026-11-20"))
	workstation := w.taxed(t, harbor, "2026-10-01", 10000,
		[]models.InvoiceTax{state("VT", 6000, 10000, 600), town("VT", "Burlington", 1000, 10000, 100)},
		lateFee(1060), partPaid(5000))
	w.fee(t, workstation, 1000, false, models.LateFeeTax{Kind: taxes.KindState, Region: "VT", Rate: 6000, Amount: 60})
	w.taxed(t, harbor, "2025-12-01", 1000, []models.InvoiceTax{state("VT", 6000, 1000, 60)}, paidOn("2025-12-20"))
	w.credit(t, harbor, "2026-11-25", models.CreditNoteOpen, 10000,
		models.CreditNoteTax{Kind: taxes.KindState, Region: "VT", Rate: 6000, Base: 10000, Amount: 600},
		models.CreditNoteTax{Kind: taxes.KindLocal, Region: "VT", Town: "Burlington", Rate: 1000, Base: 10000, Amount: 100})
	w.credit(t, harbor, "2026-06-01", models.CreditNoteVoid, 5000,
		models.CreditNoteTax{Kind: taxes.KindState, Region: "VT", Rate: 6000, Base: 5000, Amount: 300})
	w.credit(t, harbor, "2025-11-01", models.CreditNoteApplied, 5000,
		models.CreditNoteTax{Kind: taxes.KindState, Region: "VT", Rate: 6000, Base: 5000, Amount: 300})

	equipment := w.taxed(t, kestrel, "2026-04-01", 100000, []models.InvoiceTax{state("VT", 6000, 50000, 3000)},
		lateFee(2650), paidOn("2026-05-15"))
	w.fee(t, equipment, 2500, false, models.LateFeeTax{Kind: taxes.KindState, Region: "VT", Rate: 6000, Amount: 150})
	w.fee(t, equipment, 1650, true, models.LateFeeTax{Kind: taxes.KindState, Region: "VT", Rate: 6000, Amount: 99})
	w.taxed(t, kestrel, "2026-07-20", 40000, []models.InvoiceTax{state("VT", 6000, 0, 0)}, paidOn("2026-08-01"))

	w.taxed(t, pine, "2026-12-05", 20000, []models.InvoiceTax{state("ME", 5500, 20000, 1100)})
	w.bill(t, mapleton, "2026-02-15", 159000, paidOn("2026-03-01"))
	w.bill(t, mapleton, "2026-11-01", 1000)
	w.taxed(t, nordlicht, "2026-03-20", 10000, []models.InvoiceTax{oneRate("Sales tax", 6000, 10000, 600)},
		paidOn("2026-04-01"))
	return w
}

// rates is what a report says at each rate, as text.
func rates(rs []reports.Rate) string {
	var out []string
	for _, r := range rs {
		where := r.Region + " " + r.Town + r.Name
		out = append(out, fmt.Sprintf("%s %s %d %q: %d invoices, %d taxable, %d collected, %d to collect",
			r.Kind, strings.TrimSpace(where), r.Rate, r.Registration, r.Invoices, r.Taxable, r.Collected, r.ToCollect))
	}
	return strings.Join(out, "\n")
}

// Tax collected adds up the tax of the invoices paid in the period, their
// late fees' standing among it, less that of the credit notes issued in it
// but the void, at each rate and in each quarter, by the day the invoice
// was paid; what was taxable is what the most was on, once an invoice; the
// sales are what was billed before tax, a deposit billed before taken off;
// and the tax of what is owed now is still to collect. Each state charging
// tax is listed, by location, with its registration, though nothing was
// collected there; a state charging none is not.
func TestTax(t *testing.T) {
	w := taxWorld(t)
	x, err := w.svc.Tax(t.Context(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if x.By != "location" || x.Counts != "paid" || x.Collected != 12180 || x.Taxable != 181500 || x.Sales != 430500 ||
		x.Invoices != 3 || x.Counted != 6 || x.ToCollect != 1860 {
		t.Fatalf("Tax = by %s, %s, collected %d, taxable %d, sales %d, %d of %d invoices, %d to collect",
			x.By, x.Counts, x.Collected, x.Taxable, x.Sales, x.Invoices, x.Counted, x.ToCollect)
	}
	// It is of this year, in the business's currency, as every report is.
	if x.Today != "2026-12-20" || x.Period.Name != reports.ThisYear || x.Period.From != "2026-01-01" ||
		x.Currency != "USD" || !slices.Equal(x.Currencies, []string{"USD", "EUR"}) {
		t.Fatalf("Tax is of %+v, %+v", x.Of, x.Period)
	}
	if got, want := rates(x.Rates), strings.Join([]string{
		`state VT 6000 "Vermont account 4021-7781": 3 invoices, 181500 taxable, 10890 collected, 660 to collect`,
		`local VT Burlington 1000 "": 2 invoices, 129000 taxable, 1290 collected, 100 to collect`,
		`state ME 5500 "Maine registration 1186-0042": 0 invoices, 0 taxable, 0 collected, 1100 to collect`,
	}, "\n"); got != want {
		t.Fatalf("rates =\n%s\nwant\n%s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", x.Quarters),
		"[{Quarter:2026-Q1 Invoices:2 Sales:248000 Taxable:89000 Tax:6230} "+
			"{Quarter:2026-Q2 Invoices:1 Sales:102500 Taxable:52500 Tax:3150} "+
			"{Quarter:2026-Q3 Invoices:2 Sales:60000 Taxable:0 Tax:0} "+
			"{Quarter:2026-Q4 Invoices:1 Sales:20000 Taxable:40000 Tax:2800}]"; got != want {
		t.Fatalf("quarters =\n%s\nwant\n%s", got, want)
	}
	if got, want := fmt.Sprintf("%+v %+v", x.Regions, x.Named),
		"[{Country:US Region:VT Taxes:[{Name: Rate:6000}] "+
			"Locals:[{Town:Burlington Rate:1000} {Town:Stowe Rate:1000} {Town:Rutland Rate:1000}]} "+
			"{Country:US Region:ME Taxes:[{Name: Rate:5500}] Locals:[]} "+
			"{Country:US Region:NH Taxes:[{Name: Rate:0}] Locals:[]}] "+
			"[{Name:Sales tax Rate:6000 Default:true} {Name:Reduced Rate:2000 Default:false}]"; got != want {
		t.Fatalf("how tax is worked out =\n%s\nwant\n%s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", x.Exempt),
		"[{Slug:mapleton-library-foundation Name:Mapleton Library Foundation Certificate:EX-2231 Invoices:2 "+
			"Billed:160000}]"; got != want {
		t.Fatalf("exempt = %s, want %s", got, want)
	}

	// In euros, the named rate collected, and each state is listed at
	// nothing.
	x, err = w.svc.Tax(t.Context(), "", "EUR")
	if err != nil || x.Collected != 600 || len(x.Exempt) != 0 || rates(x.Rates) != strings.Join([]string{
		`state VT 6000 "Vermont account 4021-7781": 0 invoices, 0 taxable, 0 collected, 0 to collect`,
		`state ME 5500 "Maine registration 1186-0042": 0 invoices, 0 taxable, 0 collected, 0 to collect`,
		`rate Sales tax 6000 "": 1 invoices, 10000 taxable, 600 collected, 0 to collect`,
	}, "\n") {
		t.Fatalf("Tax in euros = %+v, %v\n%s", x, err, rates(x.Rates))
	}

	// Last quarter of the year alone.
	x, err = w.svc.Tax(t.Context(), "this-quarter", "")
	if err != nil || x.Collected != 2800 || len(x.Quarters) != 1 || x.Quarters[0].Quarter != "2026-Q4" {
		t.Fatalf("this quarter's tax = %+v, %v", x, err)
	}
	_, err = w.svc.Tax(t.Context(), "fortnight", "")
	refused(t, err, "period")
}

// By the day invoices are issued, the year has the tax of every invoice dated
// in it but a void one's, paid or not, and a late fee's on the day it was
// added, whenever its invoice was issued. What is owed is still to collect.
func TestTaxByTheDayInvoicesAreIssued(t *testing.T) {
	w := taxWorld(t)
	w.rules.v.Taxes.Counts = settings.TaxCountsIssued
	owes := w.customer(t, "Juniper Florist", "USD")
	old := w.taxed(t, owes, "2025-11-15", 3000, []models.InvoiceTax{state("VT", 6000, 3000, 180)}, lateFee(530))
	w.fee(t, old, 500, false, models.LateFeeTax{Kind: taxes.KindState, Region: "VT", Rate: 6000, Amount: 30})
	w.taxed(t, owes, "2026-04-02", 9000, []models.InvoiceTax{state("VT", 6000, 9000, 540)},
		func(i *models.Invoice) { i.Status = models.InvoiceVoid })
	x, err := w.svc.Tax(t.Context(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if x.Counts != "issued" || x.Collected != 14070 || x.Taxable != 213000 || x.Sales != 463000 || x.Invoices != 5 ||
		x.Counted != 9 || x.ToCollect != 2070 {
		t.Errorf("Tax = %s, collected %d, taxable %d, sales %d, %d of %d invoices, %d to collect",
			x.Counts, x.Collected, x.Taxable, x.Sales, x.Invoices, x.Counted, x.ToCollect)
	}
	if got, want := rates(x.Rates), strings.Join([]string{
		`state VT 6000 "Vermont account 4021-7781": 4 invoices, 193000 taxable, 11580 collected, 870 to collect`,
		`local VT Burlington 1000 "": 3 invoices, 139000 taxable, 1390 collected, 100 to collect`,
		`state ME 5500 "Maine registration 1186-0042": 1 invoices, 20000 taxable, 1100 collected, 1100 to collect`,
	}, "\n"); got != want {
		t.Errorf("rates =\n%s\nwant\n%s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", x.Quarters),
		"[{Quarter:2026-Q1 Invoices:2 Sales:248000 Taxable:89000 Tax:6230} "+
			"{Quarter:2026-Q2 Invoices:1 Sales:104000 Taxable:54000 Tax:3240} "+
			"{Quarter:2026-Q3 Invoices:2 Sales:60000 Taxable:0 Tax:0} "+
			"{Quarter:2026-Q4 Invoices:4 Sales:51000 Taxable:70000 Tax:4600}]"; got != want {
		t.Errorf("quarters =\n%s\nwant\n%s", got, want)
	}

	// Last year has the two invoices dated in it, the paid and the owed.
	x, err = w.svc.Tax(t.Context(), "last-year", "")
	if err != nil || x.Collected != 60+180-300 || x.Counted != 2 || x.Invoices != 2 {
		t.Errorf("last year's = %+v, %v", x, err)
	}

	// A late fee whose day does not read as one is an error.
	if err := w.db.Model(&models.LateFee{}).Where("invoice_id = ?", old.ID).Update("added_on", "2026-01-9").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Tax(t.Context(), "", ""); err == nil || !strings.Contains(err.Error(), "read the day an invoice counts") {
		t.Errorf("a fee added on no day: %v", err)
	}
}

// With one rate everywhere, the default rate is listed though nothing was
// collected at it, the other named rates are not, and the states are listed
// only where something was collected or is still to collect.
func TestTaxOfOneRate(t *testing.T) {
	w := taxWorld(t)
	w.rules.v.Taxes.By = "one_rate"
	x, err := w.svc.Tax(t.Context(), "last-year", "")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rates(x.Rates), strings.Join([]string{
		`state VT 6000 "Vermont account 4021-7781": 1 invoices, -4000 taxable, -240 collected, 660 to collect`,
		`local VT Burlington 1000 "": 0 invoices, 0 taxable, 0 collected, 100 to collect`,
		`state ME 5500 "Maine registration 1186-0042": 0 invoices, 0 taxable, 0 collected, 1100 to collect`,
		`rate Sales tax 6000 "": 0 invoices, 0 taxable, 0 collected, 0 to collect`,
	}, "\n"); got != want || x.By != "one_rate" || len(x.Quarters) != 4 || x.Quarters[3].Tax != -240 {
		t.Fatalf("rates =\n%s\nwant\n%s\nquarters %+v", got, want, x.Quarters)
	}
}

// A place outside the United States is reported tax by tax, each by its name
// and number, the places in the order they are listed: one that is listed is
// there though nothing was collected in it, and one taken off since comes
// after them, its number no longer known.
func TestTaxOfOtherCountries(t *testing.T) {
	w := newWorld(t)
	sam := audit.Staff(1, "Sam Ortiz")
	for _, r := range []taxes.RegionInput{
		{Country: "GB", Taxes: []taxes.TaxInput{{Name: "VAT", Rate: "20", Registration: "GB123456789"}}},
		{Country: "CA", Region: "QC", Taxes: []taxes.TaxInput{
			{Name: "GST", Rate: "5", Registration: "123456789 RT0001"},
			{Name: "QST", Rate: "9.975", Registration: "1234567890 TQ0001"},
		}},
	} {
		if _, err := w.taxes.AddRegion(t.Context(), sam, r); err != nil {
			t.Fatal(err)
		}
	}
	atelier := w.customer(t, "Atelier Nord", "CAD", func(c *models.Customer) { c.City, c.Region, c.Country = "Montréal", "QC", "CA" })
	w.taxed(t, atelier, "2026-02-01", 10000,
		[]models.InvoiceTax{abroad("CA-QC", "GST", 5000, 10000, 500), abroad("CA-QC", "QST", 9975, 10000, 998)},
		paidOn("2026-02-10"))
	w.taxed(t, atelier, "2026-03-01", 2000, []models.InvoiceTax{abroad("NO", "VAT", 25000, 2000, 500)}, paidOn("2026-03-10"))

	x, err := w.svc.Tax(t.Context(), "", "CAD")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rates(x.Rates), strings.Join([]string{
		`place GB VAT 20000 "GB123456789": 0 invoices, 0 taxable, 0 collected, 0 to collect`,
		`place CA-QC GST 5000 "123456789 RT0001": 1 invoices, 10000 taxable, 500 collected, 0 to collect`,
		`place CA-QC QST 9975 "1234567890 TQ0001": 1 invoices, 10000 taxable, 998 collected, 0 to collect`,
		`place NO VAT 25000 "": 1 invoices, 2000 taxable, 500 collected, 0 to collect`,
	}, "\n"); got != want || x.Collected != 1998 {
		t.Fatalf("collected %d; rates =\n%s\nwant\n%s", x.Collected, got, want)
	}
	if got, want := fmt.Sprintf("%+v", x.Regions),
		"[{Country:GB Region: Taxes:[{Name:VAT Rate:20000}] Locals:[]} "+
			"{Country:CA Region:QC Taxes:[{Name:GST Rate:5000} {Name:QST Rate:9975}] Locals:[]}]"; got != want {
		t.Fatalf("how tax is worked out =\n%s\nwant\n%s", got, want)
	}
}

// VAT in the European Union is reported by the country it is of, under the one
// number it is all charged under, whether that is the customer's country or
// the business's own; the business's own is there though nothing was sold in
// it. A region listed by itself keeps its own number.
func TestTaxInTheEU(t *testing.T) {
	w := newWorld(t)
	w.rules.v.Taxes = settings.Taxes{By: "location", EUVAT: true, EUNumber: "DE123456789", EUConsumers: "their_rate"}
	if _, err := w.taxes.AddRegion(t.Context(), audit.Staff(1, "Sam Ortiz"), taxes.RegionInput{
		Country: "ES", Region: "Canary Islands", Taxes: []taxes.TaxInput{{Name: "IGIC", Rate: "7", Registration: "B12345678"}},
	}); err != nil {
		t.Fatal(err)
	}
	atelier := w.customer(t, "Atelier Bleu", "EUR", func(c *models.Customer) { c.City, c.Country = "Rennes", "FR" })
	w.taxed(t, atelier, "2026-02-01", 10000, []models.InvoiceTax{abroad("FR", "VAT", 20000, 10000, 2000)}, paidOn("2026-02-10"))

	read := func(want ...string) reports.Tax {
		t.Helper()
		x, err := w.svc.Tax(t.Context(), "", "EUR")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := rates(x.Rates), strings.Join(want, "\n"); got != want {
			t.Errorf("rates =\n%s\nwant\n%s", got, want)
		}
		return x
	}
	canaries := `place ES-Canary Islands IGIC 7000 "B12345678": 0 invoices, 0 taxable, 0 collected, 0 to collect`
	france := `place FR VAT 20000 "DE123456789": 1 invoices, 10000 taxable, 2000 collected, 0 to collect`
	x := read(canaries, `place DE VAT 19000 "DE123456789": 0 invoices, 0 taxable, 0 collected, 0 to collect`, france)
	if x.EU == nil || *x.EU != (reports.EU{}) {
		t.Errorf("each pays their own country's: %+v", x.EU)
	}
	w.rules.v.Taxes.EUConsumers = settings.EUOurRate
	x = read(canaries, `place DE VAT 19000 "DE123456789": 0 invoices, 0 taxable, 0 collected, 0 to collect`, france)
	if x.EU == nil || *x.EU != (reports.EU{Country: "DE", Rate: 19000}) {
		t.Errorf("each pays Germany's: %+v", x.EU)
	}
	// Under a number of no country, no country is the business's own; and
	// charged no longer, what was collected is still there.
	w.rules.v.Taxes.EUNumber = "EU372000041"
	read(canaries, strings.Replace(france, "DE123456789", "EU372000041", 1))
	w.rules.v.Taxes.EUVAT = false
	if x = read(canaries, strings.Replace(france, "DE123456789", "", 1)); x.EU != nil {
		t.Errorf("not charged: %+v", x.EU)
	}
}

// What cannot be read is an error that says what.
func TestTaxThatCannotBeRead(t *testing.T) {
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the currencies", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the currencies billed in"},
		{"the invoices paid", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, "find the invoices that count"},
		{"their tax", testsupport.Fault{Op: testsupport.Row, Table: "invoice_taxes"}, "find the tax lines"},
		{"their late fees", testsupport.Fault{Op: testsupport.Query, Table: "late_fees"}, "find the late fees"},
		{"the credit notes", testsupport.Fault{Op: testsupport.Row, Table: "credit_notes"}, "find the credit notes issued"},
		{"their tax", testsupport.Fault{Op: testsupport.Row, Table: "credit_note_taxes"}, "find the tax lines"},
		{"the tax owed", testsupport.Fault{Op: testsupport.Row, Table: "invoice_taxes", After: 1}, "find the tax lines"},
		{"the late fees owed", testsupport.Fault{Op: testsupport.Query, Table: "late_fees", After: 1},
			"find the late fees"},
		{"the states", testsupport.Fault{Op: testsupport.Query, Table: "tax_regions"}, "read the places"},
		{"the exempt", testsupport.Fault{Op: testsupport.Row, Table: "customers", After: 2}, "find the exempt customers"},
		{"what they were billed", testsupport.Fault{Op: testsupport.Row, Table: "invoices", After: 1},
			"find the invoices billed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := taxWorld(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Tax(t.Context(), "", ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}

	// A day that does not read as one is an error that says whose.
	for _, tt := range []struct{ name, want string }{
		{"an invoice paid", "read the day an invoice counts"},
		{"a credit note", "read the day a credit note is dated"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Harbor & Pine Dental", "USD")
			if tt.name == "an invoice paid" {
				w.bill(t, c, "2026-01-05", 1000, paidOn("2026-01-9"))
			} else {
				w.credit(t, c, "2026-01-9", models.CreditNoteOpen, 1000)
			}
			if _, err := w.svc.Tax(t.Context(), "", ""); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

// Settings › Taxes says of this year what the Tax collected tab says of it:
// what was collected in each currency, the business's first; how many
// invoices paid this year each named rate taxed, in any currency; and how
// many invoices the exempt customers were sent this year, in any currency.
func TestTaxYear(t *testing.T) {
	w := taxWorld(t)
	brauhaus := w.customer(t, "Brauhaus eG", "EUR", func(c *models.Customer) { c.TaxExempt = true })
	w.bill(t, brauhaus, "2026-06-01", 5000)
	w.bill(t, brauhaus, "2025-06-01", 5000, paidOn("2025-07-01"))
	w.taxed(t, w.customer(t, "Cedar & Stone", "USD"), "2026-05-01", 10000,
		[]models.InvoiceTax{oneRate("Reduced", 2000, 10000, 200)}, paidOn("2026-05-10"))

	y, err := w.svc.TaxYear(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%s %+v %v %d", y.Counts, y.Collected, y.Rates, y.Exempt); got !=
		"paid [{Currency:USD Amount:12380} {Currency:EUR Amount:600}] map[Reduced:1 Sales tax:1] 3" {
		t.Fatalf("this year = %s", got)
	}
	for _, c := range y.Collected {
		x, err := w.svc.Tax(t.Context(), reports.ThisYear, c.Currency)
		if err != nil || x.Collected != c.Amount {
			t.Fatalf("the Tax collected tab says %d in %s, %v; Settings › Taxes %d", x.Collected, c.Currency, err,
				c.Amount)
		}
	}

	// What cannot be read is an error that says what.
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the currencies", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the currencies billed in"},
		{"the invoices paid", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, "find the invoices that count"},
		{"the exempt", testsupport.Fault{Op: testsupport.Row, Table: "customers"}, "find the exempt customers"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.TaxYear(t.Context()); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

// What a customer was billed that a tax was left to them on is reported by
// itself, by the Tax ID each invoice was under, less what credit notes took
// off it: the rates have none of it, nor does what was taxable, though it is
// all in what was billed.
func TestTaxLeftToCustomers(t *testing.T) {
	left := func(place string, base int64) []models.InvoiceTax {
		return []models.InvoiceTax{{Kind: taxes.KindReverse, Region: place, Name: "VAT", Base: base}}
	}
	under := func(taxID string) func(*models.Invoice) {
		return func(i *models.Invoice) { i.SentAs = &models.SentAs{Customer: models.SentCustomer{TaxID: taxID}} }
	}
	world := func(t *testing.T) *world {
		w := newWorld(t)
		in := func(country, taxID string) func(*models.Customer) {
			return func(c *models.Customer) { c.Country, c.TaxID = country, taxID }
		}
		werk := w.customer(t, "Werk Drei", "EUR", in("DE", "DE111111111"))
		atelier := w.customer(t, "Atelier Bleu", "EUR", in("FR", "FR12345678901"))
		amis := w.customer(t, "Amis du Livre", "EUR", in("FR", "FR98765432109"))
		w.taxed(t, werk, "2026-02-01", 10000, left("DE", 8000), paidOn("2026-02-10"), under("DE123456789"))
		w.taxed(t, werk, "2026-03-01", 5000, left("DE", 5000), paidOn("2026-03-10"), under("DE111111111"))
		w.taxed(t, atelier, "2026-04-01", 7000, left("FR", 7000), paidOn("2026-04-10"), under("FR12345678901"))
		// An invoice of services alone, whose late fee is left to them.
		fee := w.taxed(t, atelier, "2026-05-01", 3000, left("FR", 0), paidOn("2026-05-10"), under("FR12345678901"))
		w.fee(t, fee, 100, false, models.LateFeeTax{Kind: taxes.KindReverse, Region: "FR", Name: "VAT"})
		w.credit(t, atelier, "2026-06-01", models.CreditNoteOpen, 2000, models.CreditNoteTax{
			Kind: taxes.KindReverse, Region: "FR", Name: "VAT", Base: 2000,
		})
		// One made before invoices kept what they said is under what the
		// customer has now, and one owed is not counted until it is paid.
		w.taxed(t, amis, "2026-07-01", 900, left("FR", 900), paidOn("2026-07-10"))
		w.taxed(t, amis, "2026-08-01", 4000, left("FR", 4000), under("FR98765432109"))
		return w
	}
	w := world(t)
	read := func(want ...string) reports.Tax {
		t.Helper()
		x, err := w.svc.Tax(t.Context(), "", "EUR")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range x.Reversed {
			got = append(got, fmt.Sprintf("%s %s (%s) %s %s: %d invoices, %d", r.Region, r.Name, r.Slug, r.TaxID, r.Tax, r.Invoices, r.Billed))
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("left to customers:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		return x
	}
	x := read(
		"DE Werk Drei (werk-drei) DE111111111 VAT: 1 invoices, 5000",
		"DE Werk Drei (werk-drei) DE123456789 VAT: 1 invoices, 8000",
		"FR Amis du Livre (amis-du-livre) FR98765432109 VAT: 1 invoices, 900",
		"FR Atelier Bleu (atelier-bleu) FR12345678901 VAT: 2 invoices, 5100",
	)
	if len(x.Rates) != 0 || x.Taxable != 0 || x.Invoices != 0 || x.ToCollect != 0 || x.Sales != 24000 || x.Counted != 5 {
		t.Errorf("tax = %+v, want none, of 24000 on 5 invoices", x)
	}
	// By the day they were issued, the one owed is counted too, and the late
	// fee by itself, which is no invoice more.
	w.rules.v.Taxes.Counts = settings.TaxCountsIssued
	if x = read(
		"DE Werk Drei (werk-drei) DE111111111 VAT: 1 invoices, 5000",
		"DE Werk Drei (werk-drei) DE123456789 VAT: 1 invoices, 8000",
		"FR Amis du Livre (amis-du-livre) FR98765432109 VAT: 2 invoices, 4900",
		"FR Atelier Bleu (atelier-bleu) FR12345678901 VAT: 1 invoices, 5100",
	); x.Sales != 28000 || x.Counted != 6 || x.Invoices != 0 {
		t.Errorf("tax = %+v, want none, of 28000 on 6 invoices", x)
	}

	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the customers", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, "find the customers who account"},
		{"the invoices", testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1}, "find the Tax IDs"},
	} {
		t.Run("cannot read "+tt.name, func(t *testing.T) {
			w := world(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Tax(t.Context(), "", "EUR"); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
