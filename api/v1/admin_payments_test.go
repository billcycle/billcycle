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
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// listedPaymentBody is a payment as the list is sent it.
type listedPaymentBody struct {
	Number     string    `json:"number"`
	Receipt    string    `json:"receipt"`
	Status     string    `json:"status"`
	Customer   namedBody `json:"customer"`
	ReceivedOn string    `json:"received_on"`
	Method     string    `json:"method"`
	Reference  string    `json:"reference"`
	RecordedBy string    `json:"recorded_by"`
	Bank       string    `json:"bank"`
	Last4      string    `json:"last4"`
	Currency   string    `json:"currency"`
	Amount     int64     `json:"amount"`
	Fee        int64     `json:"fee"`
	ClearsOn   string    `json:"clears_on"`
	Failure    string    `json:"failure"`
	Autopay    bool      `json:"autopay"`
}

// sumBody is what payments come to in one currency.
type sumBody struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// waySumsBody is what came by one method, or what one provider kept, in
// each currency.
type waySumsBody struct {
	Method   string    `json:"method"`
	Provider string    `json:"provider"`
	Sums     []sumBody `json:"sums"`
}

// paymentsBody is a page of payments, with the figures above them, and the
// payment providers the Provider filter offers.
type paymentsBody struct {
	Items          []listedPaymentBody `json:"items"`
	Total          int64               `json:"total"`
	ThisYear       int64               `json:"this_year"`
	ThisAutopay    int64               `json:"this_year_autopay"`
	ThisByHand     int64               `json:"this_year_by_hand"`
	Paid           []sumBody           `json:"paid"`
	Fees           []sumBody           `json:"fees"`
	FeesBy         []waySumsBody       `json:"fees_by"`
	Kept           []sumBody           `json:"kept"`
	KeptBy         []waySumsBody       `json:"kept_by"`
	Providers      []string            `json:"providers"`
	Collected      []sumBody           `json:"collected"`
	CollectedCount int64               `json:"collected_count"`
	Clearing       []sumBody           `json:"clearing"`
	ClearingCount  int64               `json:"clearing_count"`
	Failed         int64               `json:"failed"`
}

// paymentBody is a payment as its page is sent it.
type paymentBody struct {
	listedPaymentBody
	ProviderPayment string `json:"provider_payment"`
	ProviderCharge  string `json:"provider_charge"`
	PayerEmail      string `json:"payer_email"`
	ProviderFee     *int64 `json:"provider_fee"`
	FeeCurrency     string `json:"provider_fee_currency"`
	Credit          int64  `json:"credit"`
	GiveBack        int64  `json:"give_back"`
	LeftOver        string `json:"left_over"`
	ClearedOn       string `json:"cleared_on"`
	Contact         string `json:"contact"`
	CreatedAt       string `json:"created_at"`
	Paid            []struct {
		Number     string     `json:"number"`
		Title      string     `json:"title"`
		Amount     int64      `json:"amount"`
		FromCredit bool       `json:"from_credit"`
		AppliedOn  string     `json:"applied_on"`
		AppliedBy  string     `json:"applied_by"`
		RunSent    *time.Time `json:"run_sent"`
	} `json:"paid"`
	Saved *struct {
		ID       uint64 `json:"id"`
		Last4    string `json:"last4"`
		ExpMonth int    `json:"exp_month"`
		ExpYear  int    `json:"exp_year"`
	} `json:"saved"`
	Trail []struct {
		ActorKind string         `json:"actor_kind"`
		ActorName string         `json:"actor_name"`
		Action    string         `json:"action"`
		Details   map[string]any `json:"details"`
	} `json:"trail"`
}

// paymentChoicesBody is what recording a payment offers.
type paymentChoicesBody struct {
	Customers []namedBody `json:"customers"`
	Methods   []string    `json:"methods"`
	Today     string      `json:"today"`
}

// openInvoiceBody is an open invoice as a payment is shared between them.
type openInvoiceBody struct {
	Number    string `json:"number"`
	Title     string `json:"title"`
	DueOn     string `json:"due_on"`
	Currency  string `json:"currency"`
	Total     int64  `json:"total"`
	Balance   int64  `json:"balance"`
	LateFees  int    `json:"late_fees"`
	FeesTotal int64  `json:"fees_total"`
}

// openBody is a customer's open invoices, and the number a payment from them
// would take; the day their next invoice is made, and whether they have the
// portal.
type openBody struct {
	Customer    namedBody         `json:"customer"`
	Currency    string            `json:"currency"`
	Invoices    []openInvoiceBody `json:"invoices"`
	Next        string            `json:"next"`
	Today       string            `json:"today"`
	NextInvoice string            `json:"next_invoice"`
	Portal      bool              `json:"portal"`
}

// Recording a payment says when credit left over comes off, the day the
// customer's next invoice is made, and that the payment shows in their
// portal once any of their people was sent a way in.
func TestRecordingAPaymentSaysWhatComesOfIt(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	path := "/api/v1/admin/payments/open/kestrel-law"
	rec := a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if open := decode[openBody](t, rec); open.NextInvoice != "" || open.Portal ||
		!strings.Contains(rec.Body.String(), `"next_invoice":""`) {
		t.Fatalf("with no subscription and never invited: %s", rec.Body)
	}

	start := firstOfMonths(2)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
		body: careBody("kestrel-law", start)}), http.StatusCreated, "")
	if err := a.db.Model(&models.Membership{}).Where("invited_at IS NULL").Update("invited_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	if open := decode[openBody](t, a.do(request{method: http.MethodGet, path: path, cookie: sam})); open.NextInvoice != start ||
		!open.Portal {
		t.Errorf("with a subscription and invited: %+v", open)
	}
}

// checkBody is check 3134 from Kestrel Law for amount, shared between the
// invoices numbered, each number followed by how much goes to it.
func checkBody(amount int64, shares ...any) map[string]any {
	invs := make([]map[string]any, 0, len(shares)/2)
	for i := 0; i+1 < len(shares); i += 2 {
		invs = append(invs, map[string]any{"number": shares[i], "amount": shares[i+1]})
	}
	return map[string]any{
		"customer": "kestrel-law", "amount": amount, "method": "check", "reference": "3134", "invoices": invs,
	}
}

// A check that pays one of Kestrel Law's invoices and some of another is
// recorded from what recording offers. It is then on the list, with the
// figures above it, and on its own page; each invoice's page lists it; and
// the invoice it paid in full is paid wherever it is seen: on the list's
// Paid tab, by its link and in the portal.
func TestPaymentsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	first, second := sentDraft(t, a, sam), sentDraft(t, a, sam)
	// The business is in UTC, as a new one is.
	today := time.Now().UTC().Format(time.DateOnly)
	number := "PAY-" + today[:4] + "-0001"

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/choices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	choices := decode[paymentChoicesBody](t, rec)
	if len(choices.Customers) != 1 || choices.Customers[0] != (namedBody{Slug: "kestrel-law", Name: "Kestrel Law"}) ||
		!slices.Equal(choices.Methods, []string{"check", "transfer", "other"}) || choices.Today != today {
		t.Fatalf("choices: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/open/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	open := decode[openBody](t, rec)
	want := openInvoiceBody{
		Number: first.Number, Title: "Website redesign", DueOn: first.DueOn, Currency: "USD", Total: first.Total,
		Balance: first.Total,
	}
	if open.Customer.Name != "Kestrel Law" || open.Currency != "USD" || len(open.Invoices) != 2 ||
		open.Invoices[0] != want || open.Invoices[1].Number != second.Number || open.Next != number ||
		open.Today != today || !strings.Contains(rec.Body.String(), `"payment_fields":[]`) {
		t.Fatalf("open: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(first.Total+10000, first.Number, first.Total, second.Number, 10000)})
	expect(t, rec, http.StatusCreated, "")
	created := rec.Body.String()
	made := decode[paymentBody](t, rec)
	listed := listedPaymentBody{
		Number: number, Receipt: "RCT" + number[3:], Status: "succeeded",
		Customer:   namedBody{Slug: "kestrel-law", Name: "Kestrel Law"},
		ReceivedOn: today, Method: "check", Reference: "3134", RecordedBy: "Sam Ortiz", Currency: "USD",
		Amount: first.Total + 10000,
	}
	if made.listedPaymentBody != listed || made.CreatedAt == "" || len(made.Paid) != 2 ||
		made.Paid[0].Number != first.Number || made.Paid[0].Title != "Website redesign" ||
		made.Paid[0].Amount != first.Total || made.Paid[1].Number != second.Number || made.Paid[1].Amount != 10000 ||
		made.Paid[0].RunSent != nil || made.Saved != nil || len(made.Trail) != 1 || made.Trail[0].Action != "payments.recorded" || made.Trail[0].ActorKind != "staff" ||
		made.Trail[0].ActorName != "Sam Ortiz" || made.Trail[0].Details["reference"] != "3134" ||
		made.ProviderFee != nil || made.FeeCurrency != "" || !strings.Contains(created, `"provider_fee":null`) {
		t.Fatalf("recorded: %s", created)
	}

	// Its page is what recording it answered.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); got != created {
		t.Fatalf("its page:\n%s\nrecorded:\n%s", got, created)
	}

	// Its receipt shares its number, shown in the browser or saved, under
	// the name Settings gives documents.
	receipt := "RCT" + number[3:]
	for _, c := range []struct{ query, kind string }{{"", "inline"}, {"?download=1", "attachment"}} {
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number + "/receipt" + c.query, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		h := rec.Header()
		if h.Get("Content-Type") != "application/pdf" || h.Get("Cache-Control") != "no-store" ||
			h.Get("Content-Disposition") != c.kind+`; filename="`+receipt+` Kestrel Law.pdf"; filename*=UTF-8''`+receipt+`%20Kestrel%20Law.pdf` ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("the receipt%s is %v", c.query, h)
		}
	}

	// The list finds it by its reference, its customer and its amount, and
	// the figures above it count it whatever the filters, but for whose
	// payments they are: a customer's page lists theirs alone, with their
	// figures.
	tests := []struct {
		query string
		want  int64
		// counted is how many payments the figures count.
		counted int64
	}{
		{"", 1, 1}, {"?q=3134", 1, 1}, {"?q=kestrel", 1, 1}, {"?q=2,374.12", 1, 1}, {"?q=nobody", 0, 1},
		{"?method=check", 1, 1}, {"?method=cash", 0, 1}, {"?when=last-30-days", 1, 1}, {"?when=any-time", 1, 1},
		{"?customer=kestrel-law&when=any-time", 1, 1}, {"?customer=nobody-here&when=any-time", 0, 0},
	}
	for _, tt := range tests {
		t.Run("listed"+tt.query, func(t *testing.T) {
			rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments" + tt.query, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			got := decode[paymentsBody](t, rec)
			sum := []sumBody{{Currency: "USD", Amount: (first.Total + 10000) * tt.counted}}
			// The check was recorded by hand, as every payment counted is,
			// and none of them autopay made.
			if got.Total != tt.want || int64(len(got.Items)) != tt.want || got.ThisYear != tt.counted ||
				got.ThisByHand != tt.counted || got.ThisAutopay != 0 ||
				got.CollectedCount != tt.counted || !slices.Equal(got.Paid, sum) || !slices.Equal(got.Collected, sum) {
				t.Fatalf("listed: %s", rec.Body)
			}
			if tt.want > 0 && got.Items[0] != listed {
				t.Fatalf("listed as %+v", got.Items[0])
			}
		})
	}

	// The invoice it paid in full is paid, and lists it with its share.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + first.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	paid := decode[sentBody](t, rec)
	by := paidByBody{
		Number: number, Status: "succeeded", Method: "check", Reference: "3134", ReceivedOn: today,
		RecordedBy: "Sam Ortiz", Amount: first.Total,
	}
	if paid.Status != "paid" || paid.AmountPaid != first.Total || paid.Balance != 0 || paid.PaidOn != today ||
		len(paid.Payments) != 1 || paid.Payments[0] != by ||
		!slices.Equal(historyOf(paid), []string{"payments.recorded", "invoices.sent", "invoices.draft_made"}) {
		t.Fatalf("the paid invoice: %s", rec.Body)
	}

	// The other is owed the rest.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + second.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	part := decode[sentBody](t, rec)
	by.Amount = 10000
	if part.Status != "due" || part.AmountPaid != 10000 || part.Balance != second.Total-10000 || part.PaidOn != "" ||
		len(part.Payments) != 1 || part.Payments[0] != by {
		t.Fatalf("the part-paid invoice: %s", rec.Body)
	}

	// The list's Paid tab has the one, counted, and the other is listed by
	// what is left to pay of it.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices?status=paid", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	tab := decode[invoicesBody](t, rec)
	if tab.Total != 1 || tab.Items[0].Number != first.Number || tab.Items[0].Balance != 0 || tab.Counts.Paid != 1 ||
		tab.Counts.Due != 1 {
		t.Fatalf("the Paid tab: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices?status=due", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if due := decode[invoicesBody](t, rec); due.Total != 1 || due.Items[0].Balance != second.Total-10000 {
		t.Fatalf("the Due tab: %s", rec.Body)
	}

	// What is left open to pay is the other, and the next payment takes the
	// next number.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/open/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	open = decode[openBody](t, rec)
	if len(open.Invoices) != 1 || open.Invoices[0].Number != second.Number ||
		open.Invoices[0].Balance != second.Total-10000 || open.Next != "PAY-"+today[:4]+"-0002" {
		t.Fatalf("open once paid: %s", rec.Body)
	}

	// Its link and the portal show it paid.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/links/" + tokenOf(t, first.StaffLink)})
	expect(t, rec, http.StatusOK, "")
	if got := decode[sheetBody](t, rec); got.Status != "paid" || got.AmountPaid != first.Total || got.Balance != 0 ||
		got.PaidOn != today {
		t.Fatalf("by its link: %s", rec.Body)
	}
	cookie := a.kestrelSignedIn()
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices/" + first.Number, cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	if got := decode[portalInvoiceBody](t, rec); got.Status != "paid" || got.Balance != 0 || got.PaidOn != today ||
		len(got.Payments) != 1 || got.Payments[0].Number != number || got.Payments[0].Receipt != "RCT"+number[3:] ||
		got.Payments[0].ReceivedOn != today || got.Payments[0].Method != "check" || got.Payments[0].Reference != "3134" ||
		got.Payments[0].Amount != first.Total {
		t.Fatalf("in the portal: %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "recorded_by") {
		t.Errorf("the portal says who recorded the payment: %s", rec.Body)
	}
	// The portal's overview has the other alone to pay, by what is left of it.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/overview", cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	if got := decode[overviewBody](t, rec); len(got.Open) != 1 || got.Open[0].Number != second.Number ||
		got.Open[0].Total != second.Total || got.Open[0].Balance != second.Total-10000 ||
		len(got.Owed) != 1 || got.Owed[0].Total != second.Total-10000 {
		t.Fatalf("the portal's overview: %s", rec.Body)
	}
	// And so does the customer's page, whose Balance is what is left of it,
	// not what it came to.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/account", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[standingBody](t, rec); len(got.Open) != 1 || got.Open[0].Number != second.Number ||
		got.Open[0].Total != second.Total || got.Open[0].Balance != second.Total-10000 || got.Open[0].Clearing != 0 {
		t.Fatalf("the customer's page: %s", rec.Body)
	}
}

// A Viewer and Staff see the payments but record none, nor see what
// recording offers; Billing record them; and nobody signed out reaches any of
// it.
func TestWhoRecordsAPayment(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	a.member("lchen", "Lee Chen", models.RoleStaff, leePassword)
	a.member("pjones", "Pat Jones", models.RoleBilling, patPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pjones", patPassword, computerUA)
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(100, sent.Number, 100)}), http.StatusCreated, "")
	one := "/api/v1/admin/payments/PAY-" + time.Now().UTC().Format("2006") + "-0001"
	choices, open := "/api/v1/admin/payments/choices", "/api/v1/admin/payments/open/kestrel-law"
	record := func() map[string]any { return checkBody(100, sent.Number, 100) }

	tests := []struct {
		name   string
		cookie *http.Cookie
		req    request
		status int
	}{
		{"a Viewer lists them", kim, request{method: http.MethodGet, path: "/api/v1/admin/payments"}, http.StatusOK},
		{"a Viewer opens one", kim, request{method: http.MethodGet, path: one}, http.StatusOK},
		{"a Viewer opens its receipt", kim, request{method: http.MethodGet, path: one + "/receipt"}, http.StatusOK},
		{"a Viewer reads what recording offers", kim, request{method: http.MethodGet, path: choices}, http.StatusForbidden},
		{"a Viewer reads what is open", kim, request{method: http.MethodGet, path: open}, http.StatusForbidden},
		{"a Viewer records one", kim, request{method: http.MethodPost, path: "/api/v1/admin/payments", body: record()},
			http.StatusForbidden},
		{"a Viewer keeps money to give back as credit", kim, request{method: http.MethodPost, path: one + "/credit"},
			http.StatusForbidden},
		{"Staff list them", lee, request{method: http.MethodGet, path: "/api/v1/admin/payments"}, http.StatusOK},
		{"Staff read what recording offers", lee, request{method: http.MethodGet, path: choices}, http.StatusForbidden},
		{"Staff record one", lee, request{method: http.MethodPost, path: "/api/v1/admin/payments", body: record()},
			http.StatusForbidden},
		{"Staff keep money to give back as credit", lee, request{method: http.MethodPost, path: one + "/credit"},
			http.StatusForbidden},
		{"Billing read what recording offers", pat, request{method: http.MethodGet, path: choices}, http.StatusOK},
		{"Billing read what is open", pat, request{method: http.MethodGet, path: open}, http.StatusOK},
		{"Billing record one", pat, request{method: http.MethodPost, path: "/api/v1/admin/payments", body: record()},
			http.StatusCreated},
		{"nobody lists them", nil, request{method: http.MethodGet, path: "/api/v1/admin/payments"}, http.StatusUnauthorized},
		{"nobody opens a receipt", nil, request{method: http.MethodGet, path: one + "/receipt"}, http.StatusUnauthorized},
		{"nobody records one", nil, request{method: http.MethodPost, path: "/api/v1/admin/payments", body: record()},
			http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = tt.cookie
			expect(t, a.do(tt.req), tt.status, "")
		})
	}
	if n := a.rows(&models.Payment{}); n != 2 {
		t.Fatalf("%d payments, want Sam's and Pat's", n)
	}
}

// What cannot be read or recorded is refused before anything is written: a
// body that is not a payment, a payment the service refuses (naming the
// field), a payment or a customer nobody has, and a period, a way or a tab
// the list does not know.
func TestPaymentsRefuseWhatTheyCannotDo(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	tomorrow := time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)
	with := func(change func(map[string]any)) map[string]any {
		body := checkBody(100, sent.Number, 100)
		change(body)
		return body
	}

	tests := []struct {
		name   string
		req    request
		status int
		code   string
		field  string
	}{
		{"a body that is not a payment", request{method: http.MethodPost, path: "/api/v1/admin/payments", body: "check"},
			http.StatusUnprocessableEntity, "validation_failed", ""},
		{"a payment of nothing", request{method: http.MethodPost, path: "/api/v1/admin/payments",
			body: with(func(b map[string]any) { b["amount"] = 0 })}, http.StatusUnprocessableEntity, "validation_failed", "amount"},
		{"a payment from tomorrow", request{method: http.MethodPost, path: "/api/v1/admin/payments",
			body: with(func(b map[string]any) { b["received_on"] = tomorrow })}, http.StatusUnprocessableEntity,
			"validation_failed", "received_on"},
		{"a payment by card", request{method: http.MethodPost, path: "/api/v1/admin/payments",
			body: with(func(b map[string]any) { b["method"] = "card" })}, http.StatusUnprocessableEntity, "validation_failed",
			"method"},
		{"a payment from nobody", request{method: http.MethodPost, path: "/api/v1/admin/payments",
			body: with(func(b map[string]any) { b["customer"] = "nobody" })}, http.StatusUnprocessableEntity,
			"validation_failed", "customer"},
		{"a payment that pays more than is owed", request{method: http.MethodPost, path: "/api/v1/admin/payments",
			body: checkBody(sent.Total+1, sent.Number, sent.Total+1)}, http.StatusUnprocessableEntity, "validation_failed",
			"invoices"},
		{"a payment that goes nowhere", request{method: http.MethodPost, path: "/api/v1/admin/payments",
			body: checkBody(100)}, http.StatusUnprocessableEntity, "validation_failed", "invoices"},
		{"a payment that leaves some over, unsaid", request{method: http.MethodPost, path: "/api/v1/admin/payments",
			body: checkBody(sent.Total+100, sent.Number, sent.Total)}, http.StatusUnprocessableEntity, "validation_failed",
			"left_over"},
		{"credit that is not a request", request{method: http.MethodPost, path: "/api/v1/admin/payments/credit",
			body: "credit"}, http.StatusUnprocessableEntity, "validation_failed", ""},
		{"credit of nothing", request{method: http.MethodPost, path: "/api/v1/admin/payments/credit",
			body: map[string]any{"invoice": sent.Number, "amount": 0}}, http.StatusUnprocessableEntity,
			"validation_failed", "amount"},
		{"credit to an invoice nobody has", request{method: http.MethodPost, path: "/api/v1/admin/payments/credit",
			body: map[string]any{"invoice": "INV-1999-0042", "amount": 100}}, http.StatusNotFound, "not_found", ""},
		{"credit the customer does not have", request{method: http.MethodPost, path: "/api/v1/admin/payments/credit",
			body: map[string]any{"invoice": sent.Number, "amount": 100}}, http.StatusConflict, "conflict", ""},
		{"the credit of nobody", request{method: http.MethodGet, path: "/api/v1/admin/payments/credit/nobody"},
			http.StatusNotFound, "not_found", ""},
		{"a payment nobody has", request{method: http.MethodGet, path: "/api/v1/admin/payments/PAY-1999-0042"},
			http.StatusNotFound, "not_found", ""},
		{"the receipt of a payment nobody has", request{method: http.MethodGet,
			path: "/api/v1/admin/payments/PAY-1999-0042/receipt"}, http.StatusNotFound, "not_found", ""},
		{"the open invoices of nobody", request{method: http.MethodGet, path: "/api/v1/admin/payments/open/nobody"},
			http.StatusNotFound, "not_found", ""},
		{"a period the list does not know", request{method: http.MethodGet, path: "/api/v1/admin/payments?when=last-week"},
			http.StatusUnprocessableEntity, "validation_failed", "when"},
		{"a way the list does not know", request{method: http.MethodGet, path: "/api/v1/admin/payments?method=venmo"},
			http.StatusUnprocessableEntity, "validation_failed", "method"},
		{"a provider the list does not know", request{method: http.MethodGet,
			path: "/api/v1/admin/payments?provider=venmo"}, http.StatusUnprocessableEntity, "validation_failed", "provider"},
		{"a tab the list does not have", request{method: http.MethodGet, path: "/api/v1/admin/payments?show=failed"},
			http.StatusUnprocessableEntity, "validation_failed", "show"},
	}
	counts := func() []int64 {
		return []int64{a.rows(&models.Payment{}), a.rows(&models.PaymentAllocation{}), a.rows(&models.Activity{}),
			a.rows(&models.Invoice{}, "amount_paid > 0")}
	}
	before := counts()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.cookie = sam
			rec := a.do(tt.req)
			expect(t, rec, tt.status, tt.code)
			if tt.field != "" {
				if got := decode[errorBody](t, rec).Details["field"]; got != tt.field {
					t.Errorf("field %v, want %s", got, tt.field)
				}
			}
		})
	}
	if after := counts(); !slices.Equal(after, before) {
		t.Errorf("a refusal wrote: payments, shares, entries and invoices paid went from %v to %v", before, after)
	}

	// A paid invoice is not voided: the payment would be left paying nothing.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(100, sent.Number, 100)}), http.StatusCreated, "")
	rec := a.do(request{method: http.MethodPut, path: "/api/v1/admin/invoices/" + sent.Number + "/void", cookie: sam,
		body: map[string]any{"reason": "Billed twice.", "confirm": sent.Number}})
	expect(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "refund the payment first") {
		t.Fatalf("void refused with %s", rec.Body)
	}
}

// A check that comes to more than the invoice it pays keeps the rest as the
// customer's account credit, and one for no invoice keeps all of it, when the
// request says to; the payment's page says how much.
func TestKeepingAccountCreditThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)

	body := checkBody(sent.Total+7500, sent.Number, sent.Total)
	body["left_over"] = "credit"
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	if made := decode[paymentBody](t, rec); made.Credit != 7500 || len(made.Paid) != 1 ||
		made.Trail[0].Details["credit"] != float64(7500) {
		t.Fatalf("recorded: %s", rec.Body)
	}

	all := checkBody(5000)
	all["left_over"] = "credit"
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: all})
	expect(t, rec, http.StatusCreated, "")
	if made := decode[paymentBody](t, rec); made.Credit != 5000 || made.Amount != 5000 || len(made.Paid) != 0 ||
		made.Currency != "USD" {
		t.Fatalf("recorded for no invoice: %s", rec.Body)
	}
}

// A check that comes to more than the invoice it pays can mark the rest to
// give back, when the request says to, which is then no account credit: the
// payment's page says how much is to give back, and the customers list gives
// the customer none. Those who record payments can keep it as credit after
// all, once; a payment nobody has is not found.
func TestMarkingMoneyToGiveBackThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)

	body := checkBody(sent.Total+7500, sent.Number, sent.Total)
	body["left_over"] = "give_back"
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	made := decode[paymentBody](t, rec)
	if made.Credit != 0 || made.GiveBack != 7500 || made.LeftOver != "give_back" ||
		made.Trail[0].Details["give_back"] != float64(7500) {
		t.Fatalf("recorded: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + made.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paymentBody](t, rec); got.Credit != 0 || got.GiveBack != 7500 || got.LeftOver != "give_back" {
		t.Errorf("the payment's page: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if listed := decode[balancesBody](t, rec); len(listed.Items) != 1 || listed.Items[0].Credit != 0 {
		t.Errorf("the customers list: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/credit/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[creditBody](t, rec); got.Amount != 0 || len(got.From) != 0 {
		t.Errorf("the customer's credit: %s", rec.Body)
	}

	keep := "/api/v1/admin/payments/" + made.Number + "/credit"
	rec = a.do(request{method: http.MethodPost, path: keep, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paymentBody](t, rec); got.Credit != 7500 || got.GiveBack != 0 || got.LeftOver != "credit" ||
		got.Trail[0].Action != "payments.kept_as_credit" {
		t.Errorf("kept as credit: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/credit/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[creditBody](t, rec); got.Amount != 7500 || len(got.From) != 1 || got.From[0].Amount != 7500 {
		t.Errorf("the customer's credit once kept: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: keep, cookie: sam})
	expect(t, rec, http.StatusConflict, "conflict")
	if !strings.Contains(rec.Body.String(), "Nothing of "+made.Number+" is marked to give back.") {
		t.Errorf("kept twice: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/PAY-1999-0042/credit", cookie: sam}),
		http.StatusNotFound, "not_found")
}

// creditBody is a customer's account credit as staff are sent it.
type creditBody struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	From     []struct {
		Number     string `json:"number"`
		ReceivedOn string `json:"received_on"`
		Amount     int64  `json:"amount"`
	} `json:"from"`
}

// appliedBody is an invoice as account credit applied to it left it.
type appliedBody struct {
	Number       string `json:"number"`
	Status       string `json:"status"`
	AmountPaid   int64  `json:"amount_paid"`
	AmountCredit int64  `json:"amount_credit"`
	Balance      int64  `json:"balance"`
	PaidOn       string `json:"paid_on"`
}

// A customer's account credit is read by their slug, with the payments it
// is held on, and applied to an invoice of theirs by those who record
// payments: the invoice is paid that much more, and says how much of it
// credit paid; its page lists the share as credit, with the day and who
// applied it, and its history says so; the payment's page lists the share
// too, and holds that much less credit. More than there is is refused under
// the amount. A Viewer sees the credit, but applies none.
func TestApplyingAccountCreditThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	sent := sentDraft(t, a, sam)
	all := checkBody(5000)
	all["left_over"] = "credit"
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: all})
	expect(t, rec, http.StatusCreated, "")
	made := decode[paymentBody](t, rec)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if listed := decode[balancesBody](t, rec); len(listed.Items) != 1 || listed.Items[0].Credit != 5000 {
		t.Errorf("the customers list: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[customerBody](t, rec); got.Fixed != "invoices" {
		t.Errorf("the customer's currency is fixed by %q", got.Fixed)
	}

	credit := func(cookie *http.Cookie) creditBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/credit/kestrel-law", cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		return decode[creditBody](t, rec)
	}
	if got := credit(kim); got.Amount != 5000 || got.Currency != "USD" || len(got.From) != 1 ||
		got.From[0].Number != made.Number || got.From[0].Amount != 5000 || got.From[0].ReceivedOn != made.ReceivedOn {
		t.Fatalf("credit: %+v", got)
	}
	apply := func(cookie *http.Cookie, amount int64) *httptest.ResponseRecorder {
		return a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/credit", cookie: cookie,
			body: map[string]any{"invoice": sent.Number, "amount": amount}})
	}
	expect(t, apply(kim, 1000), http.StatusForbidden, "forbidden")
	rec = apply(sam, 5001)
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Details["field"] != "amount" ||
		got.Error != "Kestrel Law has $50.00 of credit, so no more than that can be applied." {
		t.Errorf("refused: %s", rec.Body)
	}

	rec = apply(sam, 3000)
	expect(t, rec, http.StatusOK, "")
	if got := decode[appliedBody](t, rec); got.Number != sent.Number || got.Status != "due" || got.AmountPaid != 3000 ||
		got.AmountCredit != 3000 || got.Balance != sent.Total-3000 || got.PaidOn != "" {
		t.Errorf("applied: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + sent.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	page := decode[sentBody](t, rec)
	if page.AmountCredit != 3000 || len(page.Payments) != 1 || page.Payments[0].Number != made.Number ||
		page.Payments[0].Amount != 3000 || !page.Payments[0].FromCredit || page.Payments[0].AppliedBy != "Sam Ortiz" ||
		page.Payments[0].AppliedOn != made.ReceivedOn || historyOf(page)[0] != "payments.credit_applied" {
		t.Errorf("the invoice's page: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + made.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paymentBody](t, rec); got.Credit != 2000 || len(got.Paid) != 1 || got.Paid[0].Number != sent.Number ||
		!got.Paid[0].FromCredit || got.Paid[0].AppliedOn != made.ReceivedOn || got.Paid[0].AppliedBy != "Sam Ortiz" {
		t.Errorf("the payment's page: %s", rec.Body)
	}
	if got := credit(sam); got.Amount != 2000 || len(got.From) != 1 || got.From[0].Amount != 2000 {
		t.Errorf("credit left: %+v", got)
	}

	// What is left comes off the next invoice as it is sent, as the email
	// the send window offers says beforehand.
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	draft := fmt.Sprintf("/api/v1/admin/invoices/drafts/%d", d.ID)
	rec = a.do(request{method: http.MethodGet, path: draft + "/email", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[offeredBody](t, rec); got.Credit != 2000 {
		t.Errorf("the email offered: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: draft + "/send", cookie: sam, body: sendBody("billing@kestrel.example")})
	expect(t, rec, http.StatusOK, "")
	if got := decode[sentBody](t, rec); got.AmountCredit != 2000 || got.AmountPaid != 2000 ||
		got.Balance != got.Total-2000 || historyOf(got)[0] != "payments.credit_applied" {
		t.Errorf("sent: %s", rec.Body)
	}
	if got := credit(sam); got.Amount != 0 || len(got.From) != 0 {
		t.Errorf("credit left after the send: %+v", got)
	}
}

// A database that fails is a 500 that says nothing of why, from each of the
// payments' endpoints, and a payment it fails is not recorded.
func TestPaymentsWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(100, sent.Number, 100)}), http.StatusCreated, "")
	one := "/api/v1/admin/payments/PAY-" + time.Now().UTC().Format("2006") + "-0001"
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"listing", q("payments", 0), request{method: http.MethodGet, path: "/api/v1/admin/payments"}},
		{"the figures", q("payments", 2), request{method: http.MethodGet, path: "/api/v1/admin/payments"}},
		{"opening one", q("payments", 0), request{method: http.MethodGet, path: one}},
		{"listing refunds", q("refunds", 0), request{method: http.MethodGet, path: "/api/v1/admin/payments/refunds"}},
		{"its receipt", q("payment_allocations", 0), request{method: http.MethodGet, path: one + "/receipt"}},
		{"what recording offers", q("customers", 0), request{method: http.MethodGet, path: "/api/v1/admin/payments/choices"}},
		{"what is open", q("customers", 0), request{method: http.MethodGet, path: "/api/v1/admin/payments/open/kestrel-law"}},
		{"what a payment must hold", q("custom_fields", 0),
			request{method: http.MethodGet, path: "/api/v1/admin/payments/open/kestrel-law"}},
		{"when their next invoice is made", q("subscriptions", 0),
			request{method: http.MethodGet, path: "/api/v1/admin/payments/open/kestrel-law"}},
		{"recording one", trail, request{method: http.MethodPost, path: "/api/v1/admin/payments",
			body: checkBody(100, sent.Number, 100)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counts := func() []int64 {
				return []int64{a.rows(&models.Payment{}), a.rows(&models.PaymentAllocation{}), a.rows(&models.Activity{}),
					a.rows(&models.Invoice{}, "amount_paid = ?", 100)}
			}
			before := counts()
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				tt.req.cookie = sam
				failed(t, a.do(tt.req))
			})
			if after := counts(); !slices.Equal(after, before) {
				t.Errorf("the failure wrote: %v, then %v", before, after)
			}
		})
	}
}

// A payment's trail entry whose details are not JSON, as a row brought in
// from elsewhere might be, is sent with none rather than spoiling the page.
func TestAPaymentsTrailEntryWithoutDetails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(100, sent.Number, 100)})
	expect(t, rec, http.StatusCreated, "")
	made := decode[paymentBody](t, rec)
	if err := a.db.Model(&models.Activity{}).Where("action = ?", "payments.recorded").Update("details", "").Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/payments/%s", made.Number), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paymentBody](t, rec); len(got.Trail) != 1 || len(got.Trail[0].Details) != 0 {
		t.Fatalf("the trail: %s", rec.Body)
	}
}

// The bank payments still clearing are listed on their own, from the bank
// and account they come from, with the day each should clear about, and the
// figures say what is clearing whatever the tab; one the bank returned is
// listed with all the rest, with the bank's reason.
func TestTheBankPaymentsClearingThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	var inv models.Invoice
	if err := a.db.Where("number = ?", sent.Number).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	today := now.Format(time.DateOnly)
	// bank is a bank payment from Kestrel Law of amount of the invoice, in
	// state status, and the try it was paid by, which kept why it failed.
	bank := func(n, status string, amount int64, why string) {
		p := models.Payment{
			Number: payNumber(n), CustomerID: inv.CustomerID, Status: status, Method: models.MethodBankAccount,
			Amount: amount, Currency: inv.Currency, ReceivedOn: today, Provider: "dev", ProviderPayment: "pi_dev_" + n,
			BankName: "TEST BANK", Last4: "6789", CreatedAt: now, UpdatedAt: now,
		}
		if err := a.db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		try := models.PaymentTry{
			Reference: "try-" + n, CustomerID: inv.CustomerID, Status: models.TryProcessing,
			Method: models.MethodBankAccount, Amount: amount, Currency: inv.Currency, Provider: "dev",
			ProviderPayment: p.ProviderPayment, FailureMessage: why, PaymentID: &p.ID, CreatedAt: now, UpdatedAt: now,
		}
		if why != "" {
			try.Status = models.TryFailed
		}
		if err := a.db.Create(&try).Error; err != nil {
			t.Fatal(err)
		}
	}
	bank("0001", models.PaymentFailed, 30000, "The bank account has insufficient funds to cover this payment.")
	bank("0002", models.PaymentPending, 50000, "")
	clears := utils.BusinessDaysAfter(today, 4)
	if err := a.db.Model(&inv).Update("amount_clearing", 50000).Error; err != nil {
		t.Fatal(err)
	}

	// The invoice says what is clearing towards it, and still owes all of it.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if list := decode[invoicesBody](t, rec); len(list.Items) != 1 || list.Items[0].Clearing != 50000 ||
		list.Items[0].Balance != inv.Total || list.Items[0].Status != "due" {
		t.Errorf("invoices: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + sent.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[sentBody](t, rec); got.Clearing != 50000 || got.Balance != inv.Total {
		t.Errorf("its page: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers/kestrel-law/account", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[standingBody](t, rec); len(got.Open) != 1 || got.Open[0].Clearing != 50000 ||
		got.Open[0].Balance != inv.Total {
		t.Errorf("the customer's page: %s", rec.Body)
	}

	// Each one's page says the same, with whom the customer's emails go to,
	// and the day one cleared.
	for _, tt := range []struct {
		n, failure, clearsOn, clearedOn string
	}{
		{"0001", "The bank account has insufficient funds to cover this payment.", "", ""},
		{"0002", "", clears, ""},
	} {
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + payNumber(tt.n), cookie: sam})
		expect(t, rec, http.StatusOK, "")
		got := decode[paymentBody](t, rec)
		if got.Failure != tt.failure || got.ClearsOn != tt.clearsOn || got.ClearedOn != tt.clearedOn ||
			got.Contact != "Maya Brooks" || got.Bank != "TEST BANK" {
			t.Errorf("%s: %s", tt.n, rec.Body)
		}
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments?show=pending", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got := decode[paymentsBody](t, rec)
	want := listedPaymentBody{
		Number: payNumber("0002"), Receipt: strings.Replace(payNumber("0002"), "PAY", "RCT", 1), Status: "pending",
		Customer: namedBody{Slug: "kestrel-law", Name: "Kestrel Law"}, ReceivedOn: today, Method: "bank_account",
		Bank: "TEST BANK", Last4: "6789", Currency: "USD", Amount: 50000, ClearsOn: clears,
	}
	if got.Total != 1 || len(got.Items) != 1 || got.Items[0] != want || got.ClearingCount != 1 ||
		!slices.Equal(got.Clearing, []sumBody{{Currency: "USD", Amount: 50000}}) || got.CollectedCount != 0 {
		t.Errorf("clearing: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got = decode[paymentsBody](t, rec)
	if got.Total != 2 || len(got.Items) != 2 || got.Items[0].ClearsOn != clears || got.Items[1].Status != "failed" ||
		got.Items[1].ClearsOn != "" || got.Items[1].Failure != "The bank account has insufficient funds to cover this payment." ||
		got.ClearingCount != 1 || got.ThisYear != 1 {
		t.Errorf("all: %s", rec.Body)
	}

	// Once it has cleared, its page says the day it did, and no longer when
	// it should.
	if err := a.db.Model(&models.Payment{}).Where("number = ?", payNumber("0002")).
		Updates(map[string]any{"status": models.PaymentSucceeded, "cleared_on": today}).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + payNumber("0002"), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if page := decode[paymentBody](t, rec); page.ClearedOn != today || page.ClearsOn != "" || page.Status != "succeeded" {
		t.Errorf("cleared: %s", rec.Body)
	}
}
