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

package v1_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/testsupport"
)

// reportOfBody is what a report is of.
type reportOfBody struct {
	Today  string `json:"today"`
	Period *struct {
		Name     string   `json:"name"`
		From     string   `json:"from"`
		To       string   `json:"to"`
		Months   []string `json:"months"`
		Quarters []string `json:"quarters"`
	} `json:"period"`
	Currency   string   `json:"currency"`
	Currencies []string `json:"currencies"`
}

// reportSumBody is what some invoices or payments come to, and how many.
type reportSumBody struct {
	Amount int64 `json:"amount"`
	Count  int   `json:"count"`
}

type revenueReportBody struct {
	reportOfBody
	Billed    reportSumBody `json:"billed"`
	Collected reportSumBody `json:"collected"`
	Open      int64         `json:"open"`
	DaysToPay *float64      `json:"days_to_pay"`
	Months    []struct {
		Month     string `json:"month"`
		Billed    int64  `json:"billed"`
		Collected int64  `json:"collected"`
	} `json:"months"`
	Top []struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Invoices int    `json:"invoices"`
		Billed   int64  `json:"billed"`
		Open     int64  `json:"open"`
	} `json:"top"`
}

type agingReportBody struct {
	reportOfBody
	Spans       []reportSumBody `json:"spans"`
	Outstanding reportSumBody   `json:"outstanding"`
	Overdue     reportSumBody   `json:"overdue"`
	Late        []struct {
		Number   string `json:"number"`
		Title    string `json:"title"`
		Customer string `json:"customer"`
		Slug     string `json:"slug"`
		DueOn    string `json:"due_on"`
		Days     int    `json:"days"`
		Balance  int64  `json:"balance"`
	} `json:"late"`
	Customers []struct {
		Slug    string  `json:"slug"`
		Name    string  `json:"name"`
		Spans   []int64 `json:"spans"`
		Overdue int64   `json:"overdue"`
		Total   int64   `json:"total"`
	} `json:"customers"`
}

// reportWayBody is what came one way.
type reportWayBody struct {
	Method   string `json:"method"`
	Provider string `json:"provider"`
	Payments int    `json:"payments"`
	Amount   int64  `json:"amount"`
	Autopay  int    `json:"autopay"`
	Fees     int64  `json:"fees"`
	Kept     int64  `json:"kept"`
	KeptOf   int64  `json:"kept_of"`
	NotKnown int    `json:"not_known"`
	Disputes int64  `json:"disputes"`
}

type methodsReportBody struct {
	reportOfBody
	Collected reportSumBody   `json:"collected"`
	Online    int64           `json:"online"`
	ByStaff   int64           `json:"by_staff"`
	Autopay   reportSumBody   `json:"autopay"`
	Ways      []reportWayBody `json:"ways"`
	Brands    []struct {
		Brand    string `json:"brand"`
		Payments int    `json:"payments"`
		Amount   int64  `json:"amount"`
	} `json:"brands"`
}

// reportRateBody is the tax at one rate.
type reportRateBody struct {
	Kind         string `json:"kind"`
	Region       string `json:"region"`
	Town         string `json:"town"`
	Name         string `json:"name"`
	Rate         string `json:"rate"`
	Registration string `json:"registration"`
	Invoices     int    `json:"invoices"`
	Taxable      int64  `json:"taxable"`
	Collected    int64  `json:"collected"`
	ToCollect    int64  `json:"to_collect"`
}

type taxReportBody struct {
	reportOfBody
	By        string           `json:"by"`
	Collected int64            `json:"collected"`
	Taxable   int64            `json:"taxable"`
	Sales     int64            `json:"sales"`
	Invoices  int              `json:"invoices"`
	Counted   int              `json:"counted"`
	Counts    string           `json:"counts"`
	ToCollect int64            `json:"to_collect"`
	Rates     []reportRateBody `json:"rates"`
	Quarters  []struct {
		Quarter  string `json:"quarter"`
		Invoices int    `json:"invoices"`
		Sales    int64  `json:"sales"`
		Taxable  int64  `json:"taxable"`
		Tax      int64  `json:"tax"`
	} `json:"quarters"`
	EU *struct {
		Country string `json:"country"`
		Rate    string `json:"rate"`
	} `json:"eu"`
	Reversed []struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		TaxID    string `json:"tax_id"`
		Region   string `json:"region"`
		Tax      string `json:"tax"`
		Invoices int    `json:"invoices"`
		Billed   int64  `json:"billed"`
	} `json:"reversed"`
	Regions []struct {
		Country string `json:"country"`
		Region  string `json:"region"`
		Taxes   []struct {
			Name string `json:"name"`
			Rate string `json:"rate"`
		} `json:"taxes"`
		Locals []struct {
			Town string `json:"town"`
			Rate string `json:"rate"`
		} `json:"locals"`
	} `json:"regions"`
	Named []struct {
		Name    string `json:"name"`
		Rate    string `json:"rate"`
		Default bool   `json:"default"`
	} `json:"named"`
	Exempt []struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Certificate string `json:"certificate"`
		Invoices    int    `json:"invoices"`
		Billed      int64  `json:"billed"`
	} `json:"exempt"`
}

// reportFeeBody is a fee's terms.
type reportFeeBody struct {
	On      bool    `json:"on"`
	Percent float64 `json:"percent"`
	Fixed   int     `json:"fixed"`
}

type feesReportBody struct {
	reportOfBody
	Fees     int64 `json:"fees"`
	Kept     int64 `json:"kept"`
	NotKnown int   `json:"not_known"`
	Disputes int64 `json:"disputes"`
	Months   []struct {
		Month string `json:"month"`
		Fees  int64  `json:"fees"`
		Kept  int64  `json:"kept"`
	} `json:"months"`
	Ways  []reportWayBody `json:"ways"`
	Terms struct {
		CardProvider   string        `json:"card_provider"`
		Card           reportFeeBody `json:"card"`
		PayPalProvider string        `json:"paypal_provider"`
		PayPal         bool          `json:"paypal"`
		PayPalFee      reportFeeBody `json:"paypal_fee"`
	} `json:"terms"`
}

type recurringReportBody struct {
	reportOfBody
	Monthly       int64         `json:"monthly"`
	Subscriptions int           `json:"subscriptions"`
	Autopay       *int          `json:"autopay"`
	Gained        reportSumBody `json:"gained"`
	Lost          reportSumBody `json:"lost"`
	Ending        int           `json:"ending"`
	EndsBy        *string       `json:"ends_by"`
	Base          reportSumBody `json:"base"`
	Churn         *float64      `json:"churn"`
	Months        []struct {
		Month         string `json:"month"`
		Monthly       *int64 `json:"monthly"`
		Subscriptions *int   `json:"subscriptions"`
		Gained        int64  `json:"gained"`
		Lost          int64  `json:"lost"`
	} `json:"months"`
	Changes []struct {
		On           string  `json:"on"`
		Kind         string  `json:"kind"`
		Amount       int64   `json:"amount"`
		EndsOn       *string `json:"ends_on"`
		Subscription uint64  `json:"subscription"`
		Name         string  `json:"name"`
		Status       string  `json:"status"`
		Customer     string  `json:"customer"`
	} `json:"changes"`
}

type timeReportBody struct {
	reportOfBody
	Minutes         int   `json:"minutes"`
	Billable        int   `json:"billable"`
	NotInvoiced     int64 `json:"not_invoiced"`
	Unbilled        int   `json:"unbilled"`
	FromTime        int64 `json:"from_time"`
	FromTimeMinutes int   `json:"from_time_minutes"`
	Milestones      int64 `json:"milestones"`
	Projects        []struct {
		ID          uint64 `json:"id"`
		Name        string `json:"name"`
		Billing     string `json:"billing"`
		Customer    string `json:"customer"`
		Logged      int    `json:"logged"`
		Budget      *int   `json:"budget"`
		NotInvoiced *int64 `json:"not_invoiced"`
		Invoiced    *int64 `json:"invoiced"`
	} `json:"projects"`
	People []struct {
		Name     string `json:"name"`
		Minutes  int    `json:"minutes"`
		Billable int    `json:"billable"`
	} `json:"people"`
}

// report reads the report at path, as the person signed in with cookie.
func report[T any](a *api, cookie *http.Cookie, path string) T {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/reports/" + path, cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[T](a.t, rec)
}

// The reports add up what was sent and paid as admin's home does wherever
// the two show the same figure: Kestrel Law's redesign paid in full by
// check, another a month and a half overdue and partly paid, and a third
// in another currency, which every report names and adds up apart.
func TestReportsAgreeWithHome(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := time.Now().UTC()
	year := today.Format("2006")

	// Before anything is sent there is nothing to add up, and every list is
	// empty rather than missing.
	r := report[revenueReportBody](a, sam, "revenue")
	if r.Today != today.Format(time.DateOnly) || r.Period == nil || r.Period.Name != "this-year" ||
		r.Period.From != year+"-01-01" || r.Period.To != year+"-12-31" || len(r.Period.Months) != 12 ||
		r.Period.Months[0] != year+"-01" || !slices.Equal(r.Period.Quarters, []string{
		year + "-Q1", year + "-Q2", year + "-Q3", year + "-Q4",
	}) || r.Currency != "USD" || !slices.Equal(r.Currencies, []string{"USD"}) || r.Billed != (reportSumBody{}) ||
		r.DaysToPay != nil || len(r.Months) != 12 || r.Top == nil || len(r.Top) != 0 {
		t.Fatalf("before anything is sent: %+v", r)
	}

	paid, late, cad := sentDraft(t, a, sam), sentDraft(t, a, sam), sentDraft(t, a, sam)
	lateOn := today.AddDate(0, 0, -45).Format(time.DateOnly)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", late.ID).Update("due_on", lateOn).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", cad.ID).Update("currency", "CAD").Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(paid.Total, paid.Number, paid.Total)}), http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(5000, late.Number, 5000)}), http.StatusCreated, "")
	owed := late.Total - 5000

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	h := decode[homeBody](t, rec).Figures

	// Revenue: what was billed and collected this year, month by month as
	// home's chart has it, what is still open on this year's invoices, and
	// the redesign paid the day it was sent.
	r = report[revenueReportBody](a, sam, "revenue")
	var billed, collected int64
	for i, m := range r.Months {
		if m.Month != r.Period.Months[i] || m.Billed != h.ByMonth[i] || m.Collected != h.CollectedByMonth[i] {
			t.Errorf("%s: %+v, home %d and %d", r.Period.Months[i], m, h.ByMonth[i], h.CollectedByMonth[i])
		}
		billed, collected = billed+m.Billed, collected+m.Collected
	}
	if !slices.Equal(r.Currencies, []string{"USD", "CAD"}) || r.Billed != (reportSumBody{paid.Total + late.Total, 2}) ||
		r.Billed.Amount != billed || r.Collected != (reportSumBody{paid.Total + 5000, 2}) ||
		r.Collected.Amount != collected || r.Open != owed || r.DaysToPay == nil || *r.DaysToPay != 0 ||
		len(r.Top) != 1 || r.Top[0].Slug != "kestrel-law" || r.Top[0].Name != "Kestrel Law" || r.Top[0].Invoices != 2 ||
		r.Top[0].Billed != paid.Total+late.Total || r.Top[0].Open != owed {
		t.Fatalf("revenue: %+v", r)
	}
	// In the other currency, what home counts apart.
	r = report[revenueReportBody](a, sam, "revenue?currency=cad")
	if r.Currency != "CAD" || len(h.Others) != 1 || r.Billed != (reportSumBody{h.Others[0].Billed, 1}) ||
		r.Collected != (reportSumBody{}) || r.Open != cad.Total {
		t.Fatalf("revenue in CAD: %+v", r)
	}

	// Aging: what is owed today, by home's spans.
	g := report[agingReportBody](a, sam, "aging")
	spans := make([]countedBody, 0, len(g.Spans))
	for _, s := range g.Spans {
		spans = append(spans, countedBody{s.Amount, s.Count})
	}
	if g.Period != nil || !slices.Equal(spans, h.Aging) || g.Outstanding != (reportSumBody{owed, 1}) ||
		g.Outstanding.Amount != h.Outstanding.Total || g.Overdue != (reportSumBody{owed, 1}) ||
		g.Overdue.Amount != h.Overdue.Total || len(g.Late) != 1 || g.Late[0].Number != late.Number ||
		g.Late[0].Title != "Website redesign" || g.Late[0].Customer != "Kestrel Law" || g.Late[0].Slug != "kestrel-law" ||
		g.Late[0].DueOn != lateOn || g.Late[0].Days != 45 || g.Late[0].Balance != owed || len(g.Customers) != 1 ||
		!slices.Equal(g.Customers[0].Spans, []int64{0, 0, owed, 0, 0}) || g.Customers[0].Overdue != owed ||
		g.Customers[0].Total != owed {
		t.Fatalf("aging: %+v, home %+v", g, h.Aging)
	}

	// By method: two checks, which staff recorded.
	m := report[methodsReportBody](a, sam, "methods")
	if m.Collected != (reportSumBody{paid.Total + 5000, 2}) || m.Online != 0 || m.ByStaff != paid.Total+5000 ||
		m.Autopay != (reportSumBody{}) || len(m.Ways) != 1 ||
		m.Ways[0] != (reportWayBody{Method: models.MethodCheck, Payments: 2, Amount: paid.Total + 5000}) ||
		m.Brands == nil || len(m.Brands) != 0 {
		t.Fatalf("by method: %+v", m)
	}

	// Tax collected: the redesign's, paid, at Vermont's rate and
	// Burlington's, and the overdue one's still to collect.
	x := report[taxReportBody](a, sam, "tax")
	var tax, taxable, toCollect int64
	rates := make([]reportRateBody, 0, len(paid.Taxes))
	for i, l := range paid.Taxes {
		tax, taxable, toCollect = tax+l.Amount, max(taxable, l.Base), toCollect+late.Taxes[i].Amount
		rates = append(rates, reportRateBody{
			Kind: l.Kind, Region: l.Region, Town: l.Town, Rate: l.Rate, Invoices: 1, Taxable: l.Base,
			Collected: l.Amount, ToCollect: late.Taxes[i].Amount,
		})
	}
	rates[0].Registration = "SUT-0042871"
	quarter := fmt.Sprintf("%s-Q%d", year, (int(today.Month())+2)/3)
	if x.By != "location" || x.Collected != tax || x.Taxable != taxable || x.Sales != paid.Total-tax || x.Invoices != 1 ||
		x.Counts != "paid" || x.Counted != 1 || x.ToCollect != toCollect || !slices.Equal(x.Rates, rates) || len(x.Quarters) != 4 ||
		len(x.Regions) != 1 || x.Regions[0].Country != "US" || x.Regions[0].Region != "VT" ||
		len(x.Regions[0].Taxes) != 1 || x.Regions[0].Taxes[0].Name != "" || x.Regions[0].Taxes[0].Rate != "6" ||
		len(x.Regions[0].Locals) != 1 ||
		x.Regions[0].Locals[0].Town != "Burlington" || x.Regions[0].Locals[0].Rate != "1" || x.Named == nil ||
		x.Exempt == nil || len(x.Exempt) != 0 {
		t.Fatalf("tax collected: %+v, want rates %+v", x, rates)
	}
	for _, q := range x.Quarters {
		want := q.Quarter == quarter
		if (q.Invoices == 1) != want || (q.Tax == tax) != want || (q.Sales == paid.Total-tax) != want {
			t.Errorf("quarter %+v", q)
		}
	}

	// Counted when an invoice is issued, the overdue one's is in it too.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam,
		body: map[string]any{"tax_counts": "issued"}}), http.StatusOK, "")
	x = report[taxReportBody](a, sam, "tax")
	if x.Counts != "issued" || x.Collected != tax+toCollect || x.Counted != 2 || x.Invoices != 2 || x.ToCollect != toCollect ||
		x.Sales != paid.Total-tax+late.Total-toCollect {
		t.Fatalf("tax by the day of issue: %+v", x)
	}

	// Fees collected: none, as nothing was paid online, and the fees
	// customers would pay are as Settings › Payments has them at first:
	// none charged, at the percents it offers, and PayPal offered once it
	// is connected.
	f := report[feesReportBody](a, sam, "fees")
	if f.Fees != 0 || f.Kept != 0 || f.NotKnown != 0 || len(f.Months) != 12 || f.Ways == nil || len(f.Ways) != 0 ||
		f.Terms.CardProvider != "stripe" || f.Terms.Card != (reportFeeBody{Percent: 3}) ||
		f.Terms.PayPalProvider != "paypal" || !f.Terms.PayPal || f.Terms.PayPalFee != (reportFeeBody{Percent: 3.5}) {
		t.Fatalf("fees collected: %+v", f)
	}
}

// A payment made online is counted by its card, through its provider, with
// the fee its customer paid on top, as one whose kept fee the provider has
// yet to say, which the stand-in never does, and, once disputed, with what
// the provider kept for the dispute, as the stand-in says. Tax charged at
// one rate is counted at it, and a customer marked exempt is listed with
// their certificate.
func TestReportsOfAPaymentOnline(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	a.intake()
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/taxes/rates", cookie: sam,
		body: map[string]any{"name": "Sales tax", "rate": "6"}}), http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/taxes", cookie: sam,
		body: map[string]any{"tax_by": "one_rate"}}), http.StatusOK, "")
	harbor := harborPine()
	harbor["tax_exempt"], harbor["exemption_certificate"] = true, "EX-2231"
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harbor}),
		http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"card_fee": true, "card_fee_percent": 3, "card_fee_fixed": 0}}), http.StatusOK, "")
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: a.kestrelSignedIn(),
		body: paying(sent.Number, cardPays)}), http.StatusCreated, "")
	fee := payments.CardFee(a.settings.Current().Payments, sent.Total)
	expect(t, a.do(request{method: http.MethodPost, path: devPayments + payNumber("0001") + "/events", cookie: sam,
		body: map[string]any{"kind": devpay.SimulateDispute}}), http.StatusNoContent, "")
	card := reportWayBody{
		Method: models.MethodCard, Provider: devpay.Name, Payments: 1, Amount: sent.Total, Fees: fee, NotKnown: 1,
		Disputes: 1500,
	}

	m := report[methodsReportBody](a, sam, "methods")
	if m.Collected != (reportSumBody{sent.Total, 1}) || m.Online != sent.Total || m.ByStaff != 0 ||
		!slices.Equal(m.Ways, []reportWayBody{card}) || len(m.Brands) != 1 || m.Brands[0].Brand != "visa" ||
		m.Brands[0].Payments != 1 || m.Brands[0].Amount != sent.Total {
		t.Fatalf("by method: %+v", m)
	}

	f := report[feesReportBody](a, sam, "fees")
	month := slices.Index(f.Period.Months, time.Now().UTC().Format("2006-01"))
	if f.Fees != fee || f.Kept != 0 || f.NotKnown != 1 || f.Disputes != 1500 ||
		!slices.Equal(f.Ways, []reportWayBody{card}) || f.Months[month].Fees != fee ||
		f.Terms.CardProvider != devpay.Name || f.Terms.Card != (reportFeeBody{On: true, Percent: 3}) ||
		f.Terms.PayPalProvider != devpaypal.Name {
		t.Fatalf("fees collected: %+v", f)
	}

	x := report[taxReportBody](a, sam, "tax")
	// Each is of this year in the business's currency, the one there is.
	for _, of := range []reportOfBody{m.reportOfBody, f.reportOfBody, x.reportOfBody} {
		if of.Today == "" || of.Period == nil || of.Period.Name != "this-year" || of.Currency != "USD" ||
			!slices.Equal(of.Currencies, []string{"USD"}) {
			t.Fatalf("a report is of %+v", of)
		}
	}
	if len(sent.Taxes) != 1 {
		t.Fatalf("taxed %+v, want at the one rate", sent.Taxes)
	}
	l := sent.Taxes[0]
	if x.By != "one_rate" || x.Collected != l.Amount || !slices.Equal(x.Rates, []reportRateBody{{
		Kind: l.Kind, Name: "Sales tax", Rate: "6", Invoices: 1, Taxable: l.Base, Collected: l.Amount,
	}}) || len(x.Named) != 1 || x.Named[0].Name != "Sales tax" || x.Named[0].Rate != "6" || !x.Named[0].Default ||
		len(x.Exempt) != 1 || x.Exempt[0].Slug != "harbor-pine-dental" || x.Exempt[0].Name != "Harbor & Pine Dental" ||
		x.Exempt[0].Certificate != "EX-2231" || x.Exempt[0].Invoices != 0 || x.Exempt[0].Billed != 0 {
		t.Fatalf("tax collected: %+v", x)
	}
}

// Each report is of one of the periods the page offers, and in a currency
// written as its code; anything else is refused, naming the field.
func TestReportsRefuseWhatIsNoReport(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	tests := []struct{ path, field string }{
		{"revenue?period=last-week", "period"},
		{"methods?period=yesterday", "period"},
		{"tax?period=next-year", "period"},
		{"fees?period=forever", "period"},
		{"aging?currency=dollars", "currency"},
		{"revenue?currency=12", "currency"},
		{"mrr?period=last-week", "period"},
		{"time?currency=dollars", "currency"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/reports/" + tt.path, cookie: sam})
			expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
			if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
				t.Errorf("field %v, want %s: %s", got, tt.field, rec.Body)
			}
		})
	}

	// Each period the page offers is one.
	for _, p := range []string{"this-year", "last-12-months", "this-quarter", "last-year"} {
		if got := report[revenueReportBody](a, sam, "revenue?period="+p).Period.Name; got != p {
			t.Errorf("period %q, want %q", got, p)
		}
	}
}

// Admins, Billing and Viewers read the reports, as they read the records;
// Staff do not, and nobody signed out does.
func TestWhoReadsReports(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("pnair", "Priya Nair", models.RoleBilling, patPassword)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	cookies := map[string]*http.Cookie{
		"an Admin": a.signIn("sortiz", samPassword, computerUA),
		"Billing":  a.signIn("pnair", patPassword, computerUA),
		"a Viewer": a.signIn("kpark", kimPassword, computerUA),
		"Staff":    a.signIn("lchen", leePassword, computerUA),
		"nobody":   nil,
	}
	status := map[string]int{
		"an Admin": http.StatusOK, "Billing": http.StatusOK, "a Viewer": http.StatusOK,
		"Staff": http.StatusForbidden, "nobody": http.StatusUnauthorized,
	}
	for who, cookie := range cookies {
		for _, path := range []string{"revenue", "aging", "mrr", "methods", "tax", "fees", "time"} {
			t.Run(who+" "+path, func(t *testing.T) {
				expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/reports/" + path, cookie: cookie}),
					status[who], "")
			})
		}
	}
}

// A database that fails while a report is added up is a 500 that says
// nothing of why.
func TestReportsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	for _, path := range []string{"revenue", "aging", "mrr", "methods", "tax", "fees", "time"} {
		t.Run(path, func(t *testing.T) {
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "customers"})
			failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/reports/" + path, cookie: sam}))
		})
	}
}

// Monthly recurring follows the subscriptions as staff and customers act on
// them, and says what home says: Kestrel Law's, started now, is this
// month's gain, and running though Kestrel cancelled it, with autopay on,
// one more that ends; Harbor & Pine's, yet to start, adds nothing.
func TestRecurringReportFollowsTheSubscriptions(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	subscribe := func(customer, start string) subscriptionBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
			body: careBody(customer, start)})
		expect(t, rec, http.StatusCreated, "")
		return decode[subscriptionBody](t, rec)
	}
	kestrel := subscribe("kestrel-law", firstOfMonths(1))
	subscribe("harbor-pine-dental", firstOfMonths(2))
	if r := report[recurringReportBody](a, sam, "mrr"); r.Monthly != 0 || r.Subscriptions != 0 || r.Autopay == nil ||
		*r.Autopay != 0 || r.Changes == nil || len(r.Changes) != 0 || r.Churn != nil || len(r.Months) != 12 {
		t.Fatalf("before any starts: %+v", r)
	}

	expect(t, a.do(request{method: http.MethodPost, cookie: sam,
		path: fmt.Sprintf("/api/v1/admin/subscriptions/%d/run-now", kestrel.ID)}), http.StatusOK, "")
	a.kestrelTurnsOnAutopay(t)
	expect(t, a.do(request{method: http.MethodPost, cookie: a.kestrelSignedIn(), body: map[string]any{},
		path: fmt.Sprintf("/api/v1/portal/subscriptions/%d/cancel", kestrel.ID)}), http.StatusOK, "")

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	h := decode[homeBody](t, rec).Figures.Recurring
	r := report[recurringReportBody](a, sam, "mrr")
	today := r.Today
	month := -1
	for i, m := range r.Months {
		if m.Month == today[:7] {
			month = i
		}
	}
	ends := time.Now().UTC().AddDate(0, 1, -time.Now().UTC().Day()).Format(time.DateOnly)
	if r.Monthly != h.Monthly || r.Monthly != kestrel.Monthly || r.Subscriptions != int(h.Active) ||
		r.Autopay == nil || *r.Autopay != int(h.Autopay) || r.Gained != (reportSumBody{kestrel.Monthly, 1}) ||
		r.Lost != (reportSumBody{}) || r.Ending != 1 || r.EndsBy == nil || *r.EndsBy != ends || month < 0 ||
		r.Months[month].Monthly == nil || *r.Months[month].Monthly != kestrel.Monthly ||
		r.Months[month].Gained != kestrel.Monthly {
		t.Fatalf("monthly recurring: %+v, home %+v", r, h)
	}
	if len(r.Changes) != 2 {
		t.Fatalf("changes %+v, want its start and its cancellation", r.Changes)
	}
	for i, want := range []struct {
		kind   string
		amount int64
	}{{"started", kestrel.Monthly}, {"cancelled", -kestrel.Monthly}} {
		c := r.Changes[i]
		if c.On != today || c.Kind != want.kind || c.Amount != want.amount || c.Subscription != kestrel.ID ||
			c.Name != "Managed IT" || c.Status != "cancelled" || c.Customer != "Kestrel Law" {
			t.Errorf("change %d: %+v, want %s of %d", i, c, want.kind, want.amount)
		}
	}
	if c := r.Changes[1]; c.EndsOn == nil || *c.EndsOn != ends {
		t.Errorf("the cancellation runs to %v, want %s", c.EndsOn, ends)
	}
}

// The Time report says what the Projects and Time pages say of the same
// time: Sam's hour and a half on the office move this week, billable and
// still to invoice at its rate, half an hour past its budget.
func TestTimeReportAgreesWithTheProjects(t *testing.T) {
	w := newTimeWorld(t)
	a := w.a
	today := w.week(t, "").Today
	w.log(t, w.sam, map[string]any{
		"worked_on": today, "project": w.move, "task": w.survey, "minutes": 90, "billable": true,
	})
	r := report[timeReportBody](a, w.sam, "time")
	week := w.week(t, "")
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/projects", cookie: w.sam})
	expect(t, rec, http.StatusOK, "")
	f := decode[struct {
		Figures struct {
			Time struct {
				Minutes int `json:"minutes"`
				Amounts []struct {
					Currency string `json:"currency"`
					Amount   int64  `json:"amount"`
				} `json:"amounts"`
			} `json:"time"`
		} `json:"figures"`
	}](t, rec).Figures.Time
	if r.Period != nil || r.Currency != "USD" || r.Minutes != week.Minutes || r.Billable != week.Billable ||
		r.Minutes != 90 || len(f.Amounts) != 1 || r.NotInvoiced != f.Amounts[0].Amount || r.NotInvoiced != 20250 ||
		r.Unbilled != f.Minutes || r.FromTime != 0 || r.Milestones != 0 || len(r.People) != 1 ||
		r.People[0].Name != "Sam Ortiz" || r.People[0].Minutes != 90 || r.People[0].Billable != 90 {
		t.Fatalf("time: %+v, week %d/%d, projects %+v", r, week.Minutes, week.Billable, f)
	}
	if len(r.Projects) != 2 {
		t.Fatalf("projects %+v", r.Projects)
	}
	portal, move := r.Projects[0], r.Projects[1]
	if portal.ID != w.portal || portal.Billing != "fixed" || portal.Customer != "Kestrel Law" || portal.Logged != 0 ||
		portal.Budget != nil || portal.NotInvoiced != nil || portal.Invoiced == nil || *portal.Invoiced != 0 {
		t.Errorf("the portal: %+v", portal)
	}
	if move.ID != w.move || move.Name != "Office move" || move.Logged != 90 || move.Budget == nil || *move.Budget != 60 ||
		move.NotInvoiced == nil || *move.NotInvoiced != 20250 || move.Invoiced == nil || *move.Invoiced != 0 {
		t.Errorf("the office move: %+v", move)
	}
}
