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

package exports_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/utils"
)

// A period for the accountant is two dates, the last on or after the
// first; anything else is refused, naming the box to correct.
func TestAPeriodForTheAccountant(t *testing.T) {
	w := newWorld(t, 0)
	for _, tt := range []struct {
		name, from, until, field, message string
	}{
		{"no first day", " ", "2026-12-31", "from", "Choose the first day of the period."},
		{"no last day", "2026-01-01", "", "until", "Choose the last day of the period."},
		{"a day that is not", "2026-02-30", "2026-12-31", "from", `"2026-02-30" is not a date, written as 2026-12-31.`},
		{"a date written otherwise", "2026-01-01", "12/31/2026", "until",
			`"12/31/2026" is not a date, written as 2026-12-31.`},
		{"the last before the first", "2026-12-01", "2026-11-30", "until",
			"Until is before From: a period ends on or after the day it starts."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.Accountant(ctx, alex, utils.English, tt.from, tt.until)
			e := wantCode(t, err, apierr.CodeValidation)
			if e.Message != tt.message || e.Details["field"] != tt.field {
				t.Errorf("refused %q on %v", e.Message, e.Details)
			}
		})
	}
	e, err := w.svc.Accountant(ctx, alex, utils.English, " 2026-12-01 ", "2026-12-01")
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != models.ExportAccountant || e.FromOn != "2026-12-01" || e.UntilOn != "2026-12-01" ||
		e.FileName != "billcycle-accountant-2026-12-01-to-2026-12-01.zip" {
		t.Errorf("a day's export is %+v", e)
	}
}

// One export for the accountant is made at a time, and its refusal says
// whose is under way and of what period; an export of everything is made
// beside it.
func TestOneExportForTheAccountantAtATime(t *testing.T) {
	w := newWorld(t, 0)
	if _, err := w.svc.Accountant(ctx, alex, utils.English, "2026-11-01", "2026-11-30"); err != nil {
		t.Fatal(err)
	}
	_, err := w.svc.Accountant(ctx, alex, utils.English, "2026-01-01", "2026-12-08")
	e := wantCode(t, err, apierr.CodeConflict)
	if e.Message != "Alex Rivera is making an export for your accountant already, of Nov 1, 2026 to Nov 30, 2026. "+
		"Start yours once it is made." {
		t.Errorf("refused: %q", e.Message)
	}
	if _, err := w.svc.Everything(ctx, alex, utils.English); err != nil {
		t.Errorf("everything beside it: %v", err)
	}
}

// For your accountant is a ZIP of five CSV files, each record counted in
// the one period of the day it happened, from the period's first day to
// its last, both included: the invoices and the credit notes issued, the
// invoices as they were issued; the late fees added to them, by the day
// each was added, with where each stands; the payments whose money came
// in, by the day it did,
// which for a bank payment is the day it cleared; and the refunds made.
// What was voided is there with its status; a draft, never issued, a
// payment still clearing and one that failed are not. Each amount is in
// its own currency, beside it, and nothing is added up across them.
func TestForYourAccountant(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	odd := w.odd(t)
	w.canadian(t)
	w.running(t)
	export := func(from, until string) map[string][]byte {
		t.Helper()
		e, err := w.svc.Accountant(ctx, alex, utils.English, from, until)
		if err != nil {
			t.Fatal(err)
		}
		if got := w.waitFor(t, e.ID); got.Status != models.ExportMade {
			t.Fatalf("the export is %s: %s", got.Status, got.Problem)
		}
		data := w.download(t, e.ID)
		if got := members(t, data); !slices.Equal(got, []string{
			"invoices.csv", "late-fees.csv", "payments.csv", "credit-notes.csv", "refunds.csv",
		}) {
			t.Fatalf("the export holds %q", got)
		}
		return unzip(t, data)
	}
	files := export("2026-11-01", "2026-12-03")

	t.Run("the trail", func(t *testing.T) {
		var entry models.Activity
		if err := w.db.Where("action = ? AND details LIKE ?", exports.ActionExported, "%accountant%").Take(&entry).
			Error; err != nil {
			t.Fatal(err)
		}
		var details map[string]any
		if err := json.Unmarshal([]byte(entry.Details), &details); err != nil {
			t.Fatal(err)
		}
		if details["file"] != "billcycle-accountant-2026-11-01-to-2026-12-03.zip" || details["from"] != "2026-11-01" ||
			details["until"] != "2026-12-03" {
			t.Errorf("the trail says %v", details)
		}
	})

	t.Run("invoices issued", func(t *testing.T) {
		got := rows(t, files["invoices.csv"])
		if !slices.Equal(got[0], []string{
			"Invoice", "Title", "Customer", "Issued", "Due", "Currency", "Subtotal", "Tax", "Total", "Balance", "Status",
		}) {
			t.Errorf("head: %q", got[0])
		}
		byNumber := map[string][]string{}
		for _, row := range got[1:] {
			byNumber[row[0]] = row
		}
		if numbers := slices.Sorted(maps.Keys(byNumber)); !slices.Equal(numbers, slices.Sorted(slices.Values([]string{
			"INV-2026-0009", "INV-2026-0010", "INV-2026-0012", "INV-2026-0013", "INV-2026-0014", "INV-2026-0015",
			"INV-2026-0016", "INV-2026-0017", *odd.deposit.Number, *odd.rest.Number, "INV-2026-0201",
		}))) {
			t.Errorf("invoices: %q", numbers)
		}
		if got[1][0] != "INV-2026-0201" {
			t.Errorf("the latest first, not %q", got[1][0])
		}
		for number, want := range map[string][]string{
			// As it was issued, without the late fee added since, which is
			// in what it owes now, as it is late.
			"INV-2026-0010": {"2026-11-20", "2026-12-05", "USD", "1080.00", "62.30", "1142.30", "1168.80", "Overdue"},
			"INV-2026-0015": {"2026-11-02", "2026-11-17", "USD", "650.00", "0.00", "650.00", "", "Void"},
			// The rest of what the kitchen display's quote billed once, less
			// its deposit.
			*odd.rest.Number: {"2026-11-24", odd.rest.DueOn, "USD", "712.50", "0.00", "712.50", "712.50", "Due"},
			"INV-2026-0201":  {"2026-12-03", "2027-01-02", "CAD", "500.00", "25.00", "525.00", "325.00", "Part paid"},
		} {
			if row := byNumber[number]; len(row) < 3 || !slices.Equal(row[3:], want) {
				t.Errorf("%s: %q, want %q", number, row, want)
			}
		}
	})

	t.Run("late fees added", func(t *testing.T) {
		if got := rows(t, files["late-fees.csv"]); !slices.EqualFunc(got, [][]string{
			{"Invoice", "Customer", "Added", "Currency", "Late fee", "Tax", "Total", "Status"},
			{"INV-2026-0010", "Juniper Ridge Veterinary", "2026-12-03", "USD", "25.00", "1.50", "26.50", "Charged"},
		}, slices.Equal) {
			t.Errorf("late fees: %q", got)
		}
	})

	t.Run("payments whose money came in", func(t *testing.T) {
		got := rows(t, files["payments.csv"])
		var seen [][]string
		for _, row := range got[1:] {
			// Whose, when, in what, how much and where it stands.
			seen = append(seen, []string{row[2], row[3], row[6], row[7], row[9]})
		}
		slices.SortFunc(seen, func(a, b []string) int { return compareRows(a, b) })
		// Copperline's bank payment cleared on Dec 4, after the period; the
		// payments still clearing, Harbor's returned by its bank and
		// Lakeshore's declined card brought nothing.
		want := [][]string{
			{"Bluebird Bakery", "2026-11-01", "USD", "650.00", "Succeeded"},
			{"Bluebird Bakery", "2026-11-02", "USD", "650.00", "Refunded"},
			{"Bluebird Bakery", "2026-11-23", "USD", "237.50", "Succeeded"},
			{"Copperline Logistics", "2026-12-03", "USD", "450.00", "Succeeded"},
			{"Harbor & Pine Dental", "2026-12-03", "USD", "1604.10", "Disputed"},
			{"Juniper Ridge Veterinary", "2026-11-30", "USD", "350.00", "Refunded"},
			{"Kestrel Law", "2026-12-01", "USD", "2045.25", "Part refunded"},
			{"Lakeshore Rowing Club", "2026-12-03", "CAD", "200.00", "Succeeded"},
		}
		if !slices.EqualFunc(seen, want, slices.Equal) {
			t.Errorf("payments:\n got %q\nwant %q", seen, want)
		}
	})

	t.Run("credit notes issued", func(t *testing.T) {
		got := rows(t, files["credit-notes.csv"])
		var seen []string
		for _, row := range got[1:] {
			seen = append(seen, row[0]+" "+row[2]+" "+row[9])
		}
		slices.Sort(seen)
		if !slices.Equal(seen, []string{"CN-2026-0002 2026-12-03 Applied", "CN-2026-0101 2026-11-24 Void"}) {
			t.Errorf("credit notes: %q", seen)
		}
	})

	t.Run("refunds made", func(t *testing.T) {
		got := rows(t, files["refunds.csv"])
		var seen [][]string
		for _, row := range got[1:] {
			// Of what, when, how much and why.
			seen = append(seen, []string{row[0], row[2], row[5], row[6]})
		}
		if want := [][]string{
			{odd.atProvider.Number, "2026-12-03", "500.00", "Given back at the payment provider"},
			{odd.feeBack.Number, "2026-12-02", "4.81", "Customer asked"},
			{odd.feeBack.Number, "2026-12-02", "155.99", "Customer asked"},
			{odd.feeBack.Number, "2026-12-02", "200.00", "Customer asked"},
			{"PAY-2026-0010", "2026-11-03", "650.00", "November's website and online ordering was billed twice, and " +
				"paid twice by card: the second payment went back."},
		}; !slices.EqualFunc(seen, want, slices.Equal) {
			t.Errorf("refunds:\n got %q\nwant %q", seen, want)
		}
	})

	t.Run("each counted in one period", func(t *testing.T) {
		after := export("2026-12-04", "2026-12-31")
		var paid []string
		for _, row := range rows(t, after["payments.csv"])[1:] {
			paid = append(paid, row[0]+" "+row[3]+" "+row[9])
		}
		// The bank payment that cleared on Dec 4, counted then, after the
		// two checks of Dec 8 that paid nothing.
		if want := []string{
			odd.partBack.Number + " 2026-12-08 Part refunded", odd.giveBack.Number + " 2026-12-08 Succeeded",
			odd.cleared.Number + " 2026-12-04 Succeeded",
		}; !slices.Equal(paid, want) {
			t.Errorf("payments: %q, want %q", paid, want)
		}
		if got := rows(t, after["refunds.csv"]); len(got) != 2 || got[1][0] != odd.partBack.Number ||
			got[1][2] != "2026-12-08" {
			t.Errorf("refunds: %q", got)
		}
		for _, name := range []string{"invoices.csv", "late-fees.csv"} {
			if got := rows(t, after[name]); len(got) != 1 {
				t.Errorf("%s: %q", name, got)
			}
		}
	})
}

// compareRows orders rows by their cells, the first that differs first.
func compareRows(a, b []string) int {
	for i := range min(len(a), len(b)) {
		switch {
		case a[i] < b[i]:
			return -1
		case a[i] > b[i]:
			return 1
		}
	}
	return len(a) - len(b)
}

// canadian adds to w's records a customer in Canada, billed in Canadian
// dollars: an invoice issued on Dec 3, 2026 for 500.00 with 25.00 of GST,
// of which 200.00 was paid that day, 75.00 more is clearing, and a card
// declined the day before.
func (w *world) canadian(t *testing.T) {
	t.Helper()
	at := time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC)
	club := &models.Customer{
		Slug: "lakeshore-rowing-club", Name: "Lakeshore Rowing Club", NameKey: "lakeshore rowing club",
		Email: "treasurer@lakeshorerowing.example", EmailKey: "treasurer@lakeshorerowing.example", Currency: "CAD",
		Country: "CA", Since: "2026-12-01", Language: "en", TermsDays: 30, CreatedAt: at, UpdatedAt: at,
	}
	if err := w.db.Create(club).Error; err != nil {
		t.Fatal(err)
	}
	inv := &models.Invoice{
		CustomerID: club.ID, Status: models.InvoiceDue, Number: of("INV-2026-0201"), IssuedOn: "2026-12-03",
		DueOn: "2027-01-02", TermsDays: 30, Currency: "CAD", SendTo: []string{club.Email}, Subtotal: 50000,
		TaxTotal: 2500, Total: 52500, AmountPaid: 20000, AmountClearing: 7500, CreatedBy: "Alex Rivera",
		CreatedAt: at, UpdatedAt: at, SentAt: &at, SentBy: "Alex Rivera",
	}
	if err := w.db.Create(inv).Error; err != nil {
		t.Fatal(err)
	}
	for _, p := range []models.Payment{
		{Number: "PAY-2026-0201", Status: models.PaymentSucceeded, Method: models.MethodTransfer, Amount: 20000,
			ReceivedOn: "2026-12-03", RecordedBy: "Sam Ortiz"},
		{Number: "PAY-2026-0202", Status: models.PaymentPending, Method: models.MethodBankAccount, Amount: 7500,
			ReceivedOn: "2026-12-03"},
		{Number: "PAY-2026-0203", Status: models.PaymentFailed, Method: models.MethodCard, Amount: 30000,
			ReceivedOn: "2026-12-02"},
	} {
		p.CustomerID, p.Currency, p.CreatedAt, p.UpdatedAt = club.ID, "CAD", at, at
		if err := w.db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		if p.Status == models.PaymentFailed {
			continue
		}
		if err := w.db.Create(&models.PaymentAllocation{PaymentID: p.ID, InvoiceID: inv.ID, Amount: p.Amount}).
			Error; err != nil {
			t.Fatal(err)
		}
	}
}

// A late fee is in late-fees.csv of the period it was added, whatever
// became of it since, so that the period exported again has the same rows
// and only where each stands changes: charged, then removed, on the day
// staff removed it, which no later period counts; and still removed once
// its invoice was voided after.
func TestALateFeeStaysInThePeriodItWasAdded(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	w.running(t)
	d := w.desk(t)
	addLateFee(t, w, "INV-2026-0010", "2026-12-06")
	head := []string{"Invoice", "Customer", "Added", "Currency", "Late fee", "Tax", "Total", "Status"}
	fee := func(status string) [][]string {
		return [][]string{
			head, {"INV-2026-0010", "Juniper Ridge Veterinary", "2026-12-06", "USD", "25.00", "0.00", "25.00", status},
		}
	}
	added := func() [][]string { return lateFeesIn(t, w, "2026-12-01", "2026-12-06") }
	if got, want := added(), fee("Charged"); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("as it was added: %q, want %q", got, want)
	}

	d.on("2026-12-07")
	if _, err := d.bills.RemoveLateFee(ctx, d.alex, "INV-2026-0010", 1); err != nil {
		t.Fatal(err)
	}
	if got, want := added(), fee("Removed 2026-12-07"); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("once removed: %q, want %q", got, want)
	}
	if got := lateFeesIn(t, w, "2026-12-07", "2026-12-31"); !slices.EqualFunc(got, [][]string{head}, slices.Equal) {
		t.Errorf("the period it was removed in: %q", got)
	}

	d.on("2026-12-08")
	if _, err := d.bills.Void(ctx, d.alex, "INV-2026-0010", "Billed in error", "INV-2026-0010"); err != nil {
		t.Fatal(err)
	}
	if got, want := added(), fee("Removed 2026-12-07"); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("once its invoice was voided: %q, want %q", got, want)
	}
}

// A late fee whose invoice was voided since is void with it, as nobody
// owes it: the fees charged, which are what late fees brought in, are
// those BillCycle's own late fee figures count.
func TestALateFeeOnAVoidedInvoice(t *testing.T) {
	w := newWorld(t, 0)
	w.imported(t)
	w.running(t)
	d := w.desk(t)
	addLateFee(t, w, "INV-2026-0010", "2026-12-06")
	d.on("2026-12-07")
	if _, err := d.bills.Void(ctx, d.alex, "INV-2026-0010", "Billed in error", "INV-2026-0010"); err != nil {
		t.Fatal(err)
	}
	got := lateFeesIn(t, w, "2026-01-01", "2026-12-31")
	if want := []string{"INV-2026-0010", "Juniper Ridge Veterinary", "2026-12-06", "USD", "25.00", "0.00", "25.00",
		"Void"}; len(got) != 2 || !slices.Equal(got[1], want) {
		t.Errorf("late fees: %q, want %q", got, want)
	}
	figures, err := d.bills.LateFeeFigures(ctx)
	if err != nil {
		t.Fatal(err)
	}
	charged := 0
	for _, row := range got[1:] {
		if row[7] == "Charged" {
			charged++
		}
	}
	if int64(charged) != figures.Count {
		t.Errorf("%d fees charged, and BillCycle's figures count %d", charged, figures.Count)
	}
}

// addLateFee adds a late fee of 25.00, untaxed, to the invoice numbered
// number on day, the first it took, as BillCycle's morning would have.
func addLateFee(t *testing.T, w *world, number, day string) {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Where("number = ?", number).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	fee := models.LateFee{
		InvoiceID: inv.ID, FeeNo: 1, AddedOn: day, AddedAt: at.Add(11 * time.Hour), Base: inv.Total, Rate: 1500,
		Smallest: 2500, Amount: 2500, Taxes: []models.LateFeeTax{}, Total: 2500,
	}
	if err := w.db.Create(&fee).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(map[string]any{
		"total": inv.Total + fee.Total, "amount_fees": inv.AmountFees + fee.Total,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

// lateFeesIn is late-fees.csv of an export for the accountant of the days
// from from to until, made as Alex asked.
func lateFeesIn(t *testing.T, w *world, from, until string) [][]string {
	t.Helper()
	e, err := w.svc.Accountant(ctx, alex, utils.English, from, until)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.waitFor(t, e.ID); got.Status != models.ExportMade {
		t.Fatalf("the export is %s: %s", got.Status, got.Problem)
	}
	return rows(t, unzip(t, w.download(t, e.ID))["late-fees.csv"])
}
