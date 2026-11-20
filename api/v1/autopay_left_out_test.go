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
	"maps"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// autopaid is Kestrel Law on autopay in every place that says so: charging
// one saved method of a kind, with a card saved besides; with a subscription
// it charges, which runs in four days, and a quote that adds to it; an
// invoice due the same day, which autopay waits to charge then; and a draft
// ticked for autopay.
type autopaid struct {
	*api
	sam, kestrel *http.Cookie
	customer     uint64
	care         uint64
	quote        string
	waiting      string
	draft        uint64
	// day is the day n days from the business's today.
	day func(n int) string
}

// onAutopayEverywhere is autopaid with autopay charging a method of kind, on
// a development server that reminds customers of an invoice three days before
// it is due and after, and emails them three days before autopay charges one.
func onAutopayEverywhere(t *testing.T, kind string) *autopaid {
	t.Helper()
	a := standIn(t)
	p := &autopaid{api: a, sam: billing(t, a), kestrel: a.kestrelSignedIn()}
	p.set(t, "late-fees", map[string]any{"remind_before": true, "remind_before_days": 3, "remind_after": "3,7,14"})
	p.set(t, "autopay", map[string]any{"email_before": true})
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/choices", cookie: p.sam})
	expect(t, rec, http.StatusOK, "")
	today, err := time.Parse(time.DateOnly, decode[struct {
		Today string `json:"today"`
	}](t, rec).Today)
	if err != nil {
		t.Fatal(err)
	}
	p.day = func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }

	var c models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&c).Error; err != nil {
		t.Fatal(err)
	}
	p.customer = c.ID
	a.chargesCard(t, c.ID)
	if kind != models.MethodCard {
		if err := a.db.Model(&models.PaymentMethod{}).Where("customer_id = ?", c.ID).Updates(map[string]any{
			"kind": kind, "card_brand": "", "exp_month": 0, "exp_year": 0,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := a.db.Create(&models.PaymentMethod{
		CustomerID: c.ID, Provider: devpay.Name, ProviderMethod: "pm_besides", ProviderCustomer: "cus_written",
		Kind: models.MethodCard, CardBrand: "mastercard", Last4: "4444", ExpMonth: 12, ExpYear: 2030,
		SavedBy: "Nora Fields", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	care := careBody("kestrel-law", p.day(4))
	care["on_day"], care["charge_itself"] = today.AddDate(0, 0, 4).Day(), true
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: p.sam, body: care})
	expect(t, rec, http.StatusCreated, "")
	p.care = decode[subscriptionBody](t, rec).ID
	plan := planBody("kestrel-law", p.day(0))
	plan["monthly_as"], plan["subscription"] = "add", p.care
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: p.sam, body: plan})
	expect(t, rec, http.StatusCreated, "")
	p.quote = decode[struct {
		Number string `json:"number"`
	}](t, rec).Number

	p.waiting = sentDraft(t, a, p.sam).Number
	if err := a.db.Model(&models.Invoice{}).Where("number = ?", p.waiting).Updates(map[string]any{
		"due_on": p.day(4), "autopay_state": models.AutopayWaiting, "autopay_on": p.day(4),
		"sent_at": time.Now().UTC().AddDate(0, 0, -2),
	}).Error; err != nil {
		t.Fatal(err)
	}
	draft := redesignBody("kestrel-law")
	draft["autopay"] = true
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: p.sam, body: draft})
	expect(t, rec, http.StatusCreated, "")
	p.draft = decode[draftBody](t, rec).ID
	return p
}

// set saves the settings body on Settings' page.
func (p *autopaid) set(t *testing.T, page string, body map[string]any) {
	t.Helper()
	expect(t, p.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/" + page, cookie: p.sam, body: body}),
		http.StatusOK, "")
}

// read is what the page at path answers, to the person signed in with cookie.
func read[T any](t *testing.T, p *autopaid, path string, cookie *http.Cookie) T {
	t.Helper()
	rec := p.do(request{method: http.MethodGet, path: "/api/v1" + path, cookie: cookie})
	expect(t, rec, http.StatusOK, "")
	return decode[T](t, rec)
}

// says is what each place says of autopay, in a few words: Kestrel Law's own
// and staff's of theirs, the list of customers and its filter, the
// subscription and the quote adding to it, the invoice it waits to charge on
// its page, the list and the search, the next charge Settings › Server
// names, Coming up, Home's next runs, the draft as it is then sent, and
// whether staff may send a support code or a link to turn autopay on.
func (p *autopaid) says(t *testing.T) map[string]string {
	t.Helper()
	paid := func(ch *chargesBody) string {
		switch {
		case ch == nil:
			return "emailed"
		case ch.Method == nil:
			return ch.Status + " without a method"
		}
		return ch.Status + " with a method"
	}
	out := map[string]string{}
	staff := read[staffAutopayBody](t, p, "/admin/payments/autopay/kestrel-law", p.sam)
	theirs := read[autopayBody](t, p, "/portal/autopay", p.kestrel)
	out["staff's view"], out["the portal"] = staff.Status+staff.LeftOut, theirs.Status+theirs.LeftOut
	listed := read[listedBillingPage](t, p, "/admin/customers?autopay=on", p.sam)
	out["the customers"] = fmt.Sprintf("%d on autopay, %s", listed.Total, listed.Items[0].Autopay.Status)

	sub := read[chargedSubscriptionBody](t, p, fmt.Sprintf("/admin/subscriptions/%d", p.care), p.sam)
	out["the subscription"] = sub.Autopay + ": " + paid(sub.Charges)
	quote := read[struct {
		Subscription struct {
			Charges *chargesBody `json:"charges"`
		} `json:"subscription"`
	}](t, p, "/admin/quotes/"+p.quote, p.sam)
	out["the quote"] = paid(quote.Subscription.Charges)

	type waiting struct {
		Number  string `json:"number"`
		Autopay string `json:"autopay"`
	}
	out["the invoice"] = read[waiting](t, p, "/admin/invoices/"+p.waiting, p.sam).Autopay
	for _, inv := range read[struct {
		Items []waiting `json:"items"`
	}](t, p, "/admin/invoices", p.sam).Items {
		if inv.Number == p.waiting {
			out["the invoices"] = inv.Autopay
		}
	}
	out["the search"] = p.searched(p.sam, p.waiting).Invoices.Items[0].Autopay

	for _, w := range read[serverBody](t, p, "/admin/server", p.sam).Workers {
		if w.Name == "autopay" && w.NextOn != nil {
			out["the next charge"] = *w.NextOn
		}
	}
	runs, rows := 0, map[string]int{}
	for _, row := range read[struct {
		Items []comingAutopayBody `json:"items"`
	}](t, p, "/admin/emails/coming-up", p.sam).Items {
		rows[row.Kind]++
		runs += row.Autopay
	}
	// A run charged to a bank account is a try of its own, as the bank takes
	// days to answer, and one charged to anything else is on the run's row.
	out["coming up"] = fmt.Sprintf("%d charges, %d before, %d reminders", runs+rows["autopay_try"],
		rows["autopay_before"], rows["reminder"]+rows["overdue"])
	charged := 0
	for _, day := range read[struct {
		Runs []struct {
			Charged int `json:"charged"`
		} `json:"runs"`
	}](t, p, "/admin/home", p.sam).Runs {
		charged += day.Charged
	}
	out["home"] = strconv.Itoa(charged) + " of the next runs charged"

	rec := p.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", p.draft),
		cookie: p.sam, body: sendBody("billing@kestrel.example")})
	expect(t, rec, http.StatusOK, "")
	out["an invoice sent"] = decode[waiting](t, rec).Autopay
	asked := func(path string, body any) string {
		rec := p.do(request{method: http.MethodPost, path: path, cookie: p.sam, body: body})
		if rec.Code < http.StatusMultipleChoices {
			return "sent"
		}
		return decode[errorBody](t, rec).Code
	}
	out["the support code"] = asked(codePath, nil)
	out["the link"] = asked(linkPath, map[string]any{"subscription": p.care})
	return out
}

// Whether autopay charges a customer is the same answer in every place:
// their method, while Settings lets autopay charge one of its kind, and
// PayPal is connected for a PayPal account, and the customer is billed in US
// dollars for a bank account. Kept from it, their autopay is paused, waiting
// for another method, and each place says so as it does of any paused one,
// the portal and staff's page of the customer with why; the invoice it
// waited to charge is reminded as one paid by hand is, one sent is paid by
// hand, and staff may send a support code or a link to turn autopay on
// again. Let charge it again, every place says it is on, as though nothing
// had happened.
func TestEveryPlaceSaysWhetherAutopayCharges(t *testing.T) {
	banks := func(on bool) func(*testing.T, *autopaid) {
		return func(t *testing.T, p *autopaid) { p.set(t, "autopay", map[string]any{"bank_accounts": on}) }
	}
	saving := func(on bool) func(*testing.T, *autopaid) {
		return func(t *testing.T, p *autopaid) { p.set(t, "payments", map[string]any{"paypal_saving": on}) }
	}
	euros := func(t *testing.T, p *autopaid) {
		if err := p.db.Model(&models.Customer{}).Where("id = ?", p.customer).Update("currency", "EUR").Error; err != nil {
			t.Fatal(err)
		}
	}
	const card, bank, pal = models.MethodCard, models.MethodBankAccount, models.MethodPayPal
	type steps = []func(*testing.T, *autopaid)
	tests := []struct {
		name, kind string
		// then are what changes once autopay charges the method, in turn;
		// and leftOut is what then keeps autopay from it, "" while nothing
		// does.
		then    steps
		leftOut string
	}{
		{"a card, with every other kind left out", card, steps{banks(false), saving(false)}, ""},
		{"a bank account", bank, nil, ""},
		{"a bank account, with the setting off", bank, steps{banks(false)}, bank},
		{"a bank account, with the setting off and on again", bank, steps{banks(false), banks(true)}, ""},
		{"a bank account, billed in euros", bank, steps{euros}, "currency"},
		{"a PayPal account", pal, nil, ""},
		{"a PayPal account, with saving one off", pal, steps{saving(false)}, pal},
		{"a PayPal account, with saving one off and on again", pal, steps{saving(false), saving(true)}, ""},
		{"a PayPal account, with PayPal disconnected", pal,
			steps{func(_ *testing.T, p *autopaid) { p.paypal.Set(nil) }}, pal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := onAutopayEverywhere(t, tt.kind)
			for _, step := range tt.then {
				step(t, p)
			}
			want := map[string]string{
				"staff's view": "on", "the portal": "on", "the customers": "1 on autopay, on",
				"the subscription": "on: on with a method", "the quote": "on with a method",
				"the invoice": "waiting", "the invoices": "waiting", "the search": "waiting",
				"the next charge": p.day(4), "coming up": "2 charges, 1 before, 0 reminders",
				"home": "4 of the next runs charged", "an invoice sent": "waiting", "the support code": "autopay_on",
				"the link": "autopay_on",
			}
			if tt.leftOut != "" {
				want = map[string]string{
					"staff's view": "paused" + tt.leftOut, "the portal": "paused" + tt.leftOut,
					"the customers": "1 on autopay, paused", "the subscription": "paused: paused without a method",
					"the quote": "paused without a method", "the invoice": "stopped", "the invoices": "stopped",
					"the search": "stopped", "coming up": "0 charges, 0 before, 3 reminders",
					"home": "0 of the next runs charged", "an invoice sent": "", "the support code": "sent",
					"the link": "sent",
				}
			}
			got := p.says(t)
			for place, say := range want {
				if got[place] != say {
					t.Errorf("%s: %q, want %q", place, got[place], say)
				}
			}
			if !maps.Equal(got, want) {
				t.Errorf("every place says\n%v\nwant\n%v", got, want)
			}
		})
	}
}
