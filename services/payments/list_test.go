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

package payments_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// ledger is a world with payments to list: from Copperline by check on Dec 6
// and by transfer on Nov 20, from Kestrel Law in cash on Oct 2, and from last
// year, all in dollars; and one from Harbor Euro in euros on Dec 1.
func ledger(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	copper := w.customer(t, "Copperline Logistics", "USD")
	kestrel := w.customer(t, "Kestrel Law", "USD")
	euro := w.customer(t, "Harbor Euro", "EUR")
	pay := func(c models.Customer, number string, amount int64, method, reference, day string) {
		inv := w.invoice(t, c, number, amount, "2026-12-31")
		in := check(c, inv, amount)
		in.Method, in.Reference, in.ReceivedOn = method, reference, day
		w.record(t, in)
	}
	pay(copper, "INV-2025-0090", 5000, models.MethodCheck, "1001", "2025-12-30")
	pay(kestrel, "INV-2026-0100", 25000, models.MethodCash, "", "2026-10-02")
	pay(copper, "INV-2026-0200", 145000, models.MethodTransfer, "From Newport Bank", "2026-11-20")
	pay(euro, "INV-2026-0300", 33300, models.MethodOther, "Wise", "2026-12-01")
	pay(copper, "INV-2026-0400", 147500, models.MethodCheck, "10482", "2026-12-06")
	return w
}

// numbers are the payments' numbers, in order.
func numbers(list []payments.Listed) []string {
	out := make([]string, 0, len(list))
	for _, l := range list {
		out = append(out, l.Payment.Number)
	}
	return out
}

// The list is the latest received first, this year's by default, each with
// its customer, and narrows by period, method and search.
func TestListingPayments(t *testing.T) {
	w := ledger(t)
	tests := []struct {
		name string
		o    payments.ListOptions
		want []string
	}{
		{"this year", payments.ListOptions{}, []string{"PAY-2026-0005", "PAY-2026-0004", "PAY-2026-0003", "PAY-2026-0002"}},
		{"any time", payments.ListOptions{When: payments.WhenAnyTime},
			[]string{"PAY-2026-0005", "PAY-2026-0004", "PAY-2026-0003", "PAY-2026-0002", "PAY-2026-0001"}},
		{"the last 30 days", payments.ListOptions{When: payments.WhenLast30Days},
			[]string{"PAY-2026-0005", "PAY-2026-0004", "PAY-2026-0003"}},
		{"last quarter", payments.ListOptions{When: payments.WhenLastQuarter}, []string{}},
		{"checks", payments.ListOptions{Method: models.MethodCheck, When: payments.WhenAnyTime},
			[]string{"PAY-2026-0005", "PAY-2026-0001"}},
		{"a customer", payments.ListOptions{Query: "copper"}, []string{"PAY-2026-0005", "PAY-2026-0003"}},
		{"a reference", payments.ListOptions{Query: "newport"}, []string{"PAY-2026-0003"}},
		{"a number", payments.ListOptions{Query: "pay-2026-0004"}, []string{"PAY-2026-0004"}},
		{"an amount", payments.ListOptions{Query: "$1,450.00"}, []string{"PAY-2026-0003"}},
		{"an amount as German writes it", payments.ListOptions{Query: "1.450,00 $"}, []string{"PAY-2026-0003"}},
		{"an amount in whole units", payments.ListOptions{Query: "250"}, []string{"PAY-2026-0002"}},
		{"an amount in euros", payments.ListOptions{Query: "333"}, []string{"PAY-2026-0004"}},
		{"an invoice it paid", payments.ListOptions{Query: "inv-2026-0200"}, []string{"PAY-2026-0003"}},
		{"a customer's own, as their page lists them", payments.ListOptions{Customer: "copperline-logistics", When: payments.WhenAnyTime},
			[]string{"PAY-2026-0005", "PAY-2026-0003", "PAY-2026-0001"}},
		{"a customer's own, searched", payments.ListOptions{Customer: "copperline-logistics", Query: "newport"},
			[]string{"PAY-2026-0003"}},
		{"a customer there is not", payments.ListOptions{Customer: "nobody-at-all", When: payments.WhenAnyTime}, []string{}},
		{"nothing like it", payments.ListOptions{Query: "zebra"}, []string{}},
		{"an amount past any payment", payments.ListOptions{Query: "99999999999"}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.o.Limit = 50
			list, total, err := w.svc.List(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			if got := numbers(list); !slices.Equal(got, tt.want) || total != int64(len(tt.want)) {
				t.Errorf("listed %v of %d, want %v", got, total, tt.want)
			}
			for _, l := range list {
				if l.Customer.ID != l.Payment.CustomerID {
					t.Errorf("%s is listed with %+v", l.Payment.Number, l.Customer)
				}
			}
		})
	}

	// A page of them, and the count of them all.
	list, total, err := w.svc.List(t.Context(), payments.ListOptions{When: payments.WhenAnyTime, Limit: 2, Offset: 2})
	if err != nil || !slices.Equal(numbers(list), []string{"PAY-2026-0003", "PAY-2026-0002"}) || total != 5 {
		t.Errorf("the second page = %v of %d, %v", numbers(list), total, err)
	}

	// Last quarter, seen from the new year, is this one's last three months.
	w.clock = time.Date(2027, 1, 15, 15, 0, 0, 0, time.UTC)
	list, _, err = w.svc.List(t.Context(), payments.ListOptions{When: payments.WhenLastQuarter, Limit: 50})
	if err != nil || !slices.Equal(numbers(list), []string{"PAY-2026-0005", "PAY-2026-0004", "PAY-2026-0003", "PAY-2026-0002"}) {
		t.Errorf("last quarter, from January = %v, %v", numbers(list), err)
	}
}

// Payments online are listed by the way they were paid, as those recorded
// are, and by the provider they came through, as those recorded are by
// being by hand, and found by the provider's IDs for them, which staff copy
// from Stripe's dashboard or PayPal's: Stripe's payment and charge, PayPal's
// order and capture. The search box finds them by the same. A provider this
// server does not have but BillCycle knows lists what came through it.
func TestFindingPaymentsOnline(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Blue Heron Inn", "USD")
	online := func(number string, amount int64, set map[string]any) {
		t.Helper()
		inv := w.invoice(t, c, number, amount, "2026-12-31")
		f := w.record(t, check(c, inv, amount))
		// Recorded by hand, then made what paying online would have made
		// of it, which is all a list reads.
		if err := w.db.Model(&models.Payment{}).Where("id = ?", f.Payment.ID).Updates(set).Error; err != nil {
			t.Fatal(err)
		}
	}
	online("INV-2026-0410", 26000, map[string]any{
		"method": models.MethodPayPal, "reference": "", "provider": "paypal", "provider_payment": "5O190127TN364715T",
		"provider_charge": "7KX40912TB3385519", "payer_email": "stay@blueheroninn.example",
	})
	online("INV-2026-0411", 95000, map[string]any{
		"method": models.MethodCard, "reference": "", "provider": "stripe", "provider_payment": "pi_3QabcStripe0042",
		"provider_charge": "ch_3QabcStripe0042", "card_brand": "visa", "last4": "4242",
	})
	online("INV-2026-0412", 65000, map[string]any{
		"method": models.MethodBankAccount, "reference": "", "provider": "stripe", "provider_payment": "pi_3QbankStripe0043",
		"bank_name": "Ledyard Bank", "last4": "3307",
	})
	w.record(t, check(c, w.invoice(t, c, "INV-2026-0413", 5000, "2026-12-31"), 5000))
	for _, tt := range []struct {
		name string
		o    payments.ListOptions
		want []string
	}{
		{"with PayPal", payments.ListOptions{Method: models.MethodPayPal}, []string{"PAY-2026-0001"}},
		{"by card", payments.ListOptions{Method: models.MethodCard}, []string{"PAY-2026-0002"}},
		{"from a bank account", payments.ListOptions{Method: models.MethodBankAccount}, []string{"PAY-2026-0003"}},
		{"by check", payments.ListOptions{Method: models.MethodCheck}, []string{"PAY-2026-0004"}},
		{"PayPal's capture", payments.ListOptions{Query: "7KX40912TB3385519"}, []string{"PAY-2026-0001"}},
		{"PayPal's order, whatever its case", payments.ListOptions{Query: "5o190127tn364715t"}, []string{"PAY-2026-0001"}},
		{"Stripe's payment", payments.ListOptions{Query: "pi_3QabcStripe0042"}, []string{"PAY-2026-0002"}},
		{"Stripe's charge", payments.ListOptions{Query: "ch_3QabcStripe0042"}, []string{"PAY-2026-0002"}},
		{"part of Stripe's IDs", payments.ListOptions{Query: "Stripe004"}, []string{"PAY-2026-0003", "PAY-2026-0002"}},
		{"Stripe's payment, with PayPal", payments.ListOptions{Query: "pi_3QabcStripe0042", Method: models.MethodPayPal},
			[]string{}},
		{"through PayPal", payments.ListOptions{Provider: "paypal"}, []string{"PAY-2026-0001"}},
		{"through Stripe", payments.ListOptions{Provider: "stripe"}, []string{"PAY-2026-0003", "PAY-2026-0002"}},
		{"Stripe's cards", payments.ListOptions{Provider: "stripe", Method: models.MethodCard}, []string{"PAY-2026-0002"}},
		{"by hand", payments.ListOptions{Provider: payments.ByHand}, []string{"PAY-2026-0004"}},
		{"through the stand-in", payments.ListOptions{Provider: "dev"}, []string{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.o.Limit = 50
			list, total, err := w.svc.List(t.Context(), tt.o)
			if err != nil {
				t.Fatal(err)
			}
			if got := numbers(list); !slices.Equal(got, tt.want) || total != int64(len(tt.want)) {
				t.Errorf("listed %v of %d, want %v", got, total, tt.want)
			}
		})
	}
	for text, want := range map[string]string{"7KX40912TB3385519": "PAY-2026-0001", "ch_3QabcStripe0042": "PAY-2026-0002"} {
		got, err := w.svc.Search(t.Context(), text, 3)
		if err != nil || !slices.Equal(hitNumbers(got.Payments), []string{want}) || got.Total != 1 {
			t.Errorf("the search box finds %v of %d for %s, %v; want %s", hitNumbers(got.Payments), got.Total, text, err, want)
		}
	}
}

// A tab, a method, a provider or a period there is not is refused, naming
// the filter.
func TestListRefuses(t *testing.T) {
	svc := inProduction(newWorld(t))
	for _, tt := range []struct {
		o     payments.ListOptions
		field string
		says  string
	}{
		{payments.ListOptions{Show: "failed"}, "show", `There is no tab "failed": it is pending, or none for every payment.`},
		{payments.ListOptions{Method: "venmo"}, "method",
			`There is no method "venmo": it is card, bank_account, paypal, check, transfer, cash, other.`},
		{payments.ListOptions{When: "fortnight"}, "when",
			`There is no period "fortnight": it is this-year, last-30-days, last-quarter, any-time.`},
		{payments.ListOptions{Provider: "venmo"}, "provider",
			`There is no provider "venmo": it is stripe, paypal, dev, dev_paypal, or by-hand for the payments recorded by hand.`},
	} {
		_, _, err := svc.List(t.Context(), tt.o)
		e, field := refusal(t, err)
		if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
			t.Errorf("refused %s %q (%s)", e.Code, e.Message, field)
		}
	}
}

// The figures count this year's payments, and add up what came in over the
// last 30 days in each currency, the business's first, leaving a failed try
// out of both.
func TestFigures(t *testing.T) {
	w := ledger(t)
	failed := models.Payment{
		Number: "PAY-2026-0099", CustomerID: 1, Status: models.PaymentFailed, Method: "card", Amount: 99900,
		Currency: "USD", ReceivedOn: "2026-12-07", Unapplied: 99900, CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&failed).Error; err != nil {
		t.Fatal(err)
	}
	f, err := w.svc.Figures(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if f.ThisYear != 4 || f.CollectedCount != 3 ||
		!slices.Equal(f.Paid, []payments.Sum{{Currency: "USD", Amount: 317500}, {Currency: "EUR", Amount: 33300}}) ||
		!slices.Equal(f.Collected, []payments.Sum{{Currency: "USD", Amount: 292500}, {Currency: "EUR", Amount: 33300}}) {
		t.Errorf("figures = %+v", f)
	}

	// A customer's are theirs alone, in their own currency first: last
	// year's check from Copperline is not this year's.
	tests := []struct {
		customer string
		want     payments.Figures
	}{
		{"copperline-logistics", payments.Figures{
			ThisYear: 2, Paid: []payments.Sum{{Currency: "USD", Amount: 292500}},
			Collected: []payments.Sum{{Currency: "USD", Amount: 292500}}, CollectedCount: 2,
		}},
		{"harbor-euro", payments.Figures{
			ThisYear: 1, Paid: []payments.Sum{{Currency: "EUR", Amount: 33300}},
			Collected: []payments.Sum{{Currency: "EUR", Amount: 33300}}, CollectedCount: 1,
		}},
		{"nobody-at-all", payments.Figures{
			Paid: []payments.Sum{{Currency: "USD"}}, Collected: []payments.Sum{{Currency: "USD"}},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.customer, func(t *testing.T) {
			got, err := w.svc.Figures(t.Context(), tt.customer)
			if err != nil || got.ThisYear != tt.want.ThisYear || got.CollectedCount != tt.want.CollectedCount ||
				!slices.Equal(got.Paid, tt.want.Paid) || !slices.Equal(got.Collected, tt.want.Collected) {
				t.Errorf("figures = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}

	// With nothing paid, nothing is collected, in the business's currency.
	empty, err := newWorld(t).svc.Figures(t.Context(), "")
	if err != nil || empty.ThisYear != 0 || empty.CollectedCount != 0 ||
		!slices.Equal(empty.Paid, []payments.Sum{{Currency: "USD"}}) ||
		!slices.Equal(empty.Collected, []payments.Sum{{Currency: "USD"}}) {
		t.Errorf("figures with no payments = %+v, %v", empty, err)
	}
}

// The figures say how this year's payments came, as a customer's Payments
// tab says under their count: how many autopay made, a bank payment still
// clearing among them, and how many staff recorded by hand. A failed try and
// last year's count in neither.
func TestFiguresSayHowTheyCame(t *testing.T) {
	w := ledger(t)
	var kestrel models.Customer
	if err := w.db.Where("slug = ?", "kestrel-law").First(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	for i, p := range []struct {
		method  string
		autopay bool
		status  string
		day     string
	}{
		{models.MethodCard, true, models.PaymentSucceeded, "2026-11-01"},
		{models.MethodBankAccount, true, models.PaymentPending, "2026-12-01"},
		{models.MethodPayPal, false, models.PaymentSucceeded, "2026-12-02"},
		{models.MethodCard, true, models.PaymentFailed, "2026-12-03"},
		{models.MethodCard, true, models.PaymentSucceeded, "2025-11-01"},
	} {
		in := models.Payment{
			Number: fmt.Sprintf("PAY-2026-%04d", 50+i), CustomerID: kestrel.ID, Status: p.status, Method: p.method,
			Autopay: p.autopay, Amount: 1000, Currency: "USD", ReceivedOn: p.day, Unapplied: 1000,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := w.db.Create(&in).Error; err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name                   string
		customer               string
		count, autopay, byHand int64
	}{
		{"Kestrel's cash, two autopay made and one by PayPal", "kestrel-law", 4, 2, 1},
		{"Copperline's transfer and check, both recorded", "copperline-logistics", 2, 0, 2},
		{"everybody's: the four recorded and Kestrel's three online", "", 7, 2, 4},
		{"a customer with none", "nobody-at-all", 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.Figures(t.Context(), tt.customer)
			if err != nil || got.ThisYear != tt.count || got.ThisYearAutopay != tt.autopay ||
				got.ThisYearByHand != tt.byHand {
				t.Errorf("this year %d, by autopay %d, by hand %d, %v; want %d, %d, %d", got.ThisYear,
					got.ThisYearAutopay, got.ThisYearByHand, err, tt.count, tt.autopay, tt.byHand)
			}
		})
	}
}

// The payments that came through a provider this year are counted by its
// name, as Settings › Payments says them, refunded ones among them, as
// Figures counts this year's: not those recorded by hand or come through
// another provider, a failed try, or last year's.
func TestPaymentsThroughAProviderThisYear(t *testing.T) {
	w := ledger(t)
	for _, p := range []struct{ number, provider, method, status, on string }{
		{"PAY-2026-0091", "paypal", "paypal", models.PaymentSucceeded, "2026-12-02"},
		{"PAY-2026-0092", "paypal", "paypal", models.PaymentRefunded, "2026-03-15"},
		{"PAY-2026-0093", "paypal", "paypal", models.PaymentFailed, "2026-12-03"},
		{"PAY-2025-0094", "paypal", "paypal", models.PaymentSucceeded, "2025-12-30"},
		{"PAY-2026-0095", "stripe", models.MethodCard, models.PaymentSucceeded, "2026-12-04"},
	} {
		if err := w.db.Create(&models.Payment{
			Number: p.number, CustomerID: 1, Status: p.status, Method: p.method, Amount: 1000, Currency: "USD",
			ReceivedOn: p.on, Provider: p.provider, Unapplied: 1000, CreatedAt: now, UpdatedAt: now,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		provider string
		want     int64
	}{
		{"paypal", 2},
		{"stripe", 1},
		{"gone", 0},
	}
	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			if got, err := w.svc.ThroughThisYear(t.Context(), tt.provider); err != nil || got != tt.want {
				t.Fatalf("ThroughThisYear = %d, %v; want %d", got, err, tt.want)
			}
		})
	}
}

// The money received is every payment that came in between two days, both
// included, the earliest first, in its own currency, leaving out a failed try
// and anything outside the days. A disputed payment came in, and counts until
// the card's bank decides.
func TestReceived(t *testing.T) {
	w := ledger(t)
	failed := models.Payment{
		Number: "PAY-2026-0099", CustomerID: 1, Status: models.PaymentFailed, Method: "card", Amount: 99900,
		Currency: "USD", ReceivedOn: "2026-12-02", Unapplied: 99900, CreatedAt: now, UpdatedAt: now,
	}
	disputed := models.Payment{
		Number: "PAY-2026-0098", CustomerID: 1, Status: models.PaymentDisputed, Method: "card", Amount: 22000,
		Currency: "USD", ReceivedOn: "2026-12-03", Unapplied: 22000, CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create([]*models.Payment{&failed, &disputed}).Error; err != nil {
		t.Fatal(err)
	}
	got, err := w.svc.Received(t.Context(), "2026-11-20", "2026-12-06")
	want := []payments.Received{
		{ReceivedOn: "2026-11-20", Currency: "USD", Amount: 145000},
		{ReceivedOn: "2026-12-01", Currency: "EUR", Amount: 33300},
		{ReceivedOn: "2026-12-03", Currency: "USD", Amount: 22000},
		{ReceivedOn: "2026-12-06", Currency: "USD", Amount: 147500},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("received = %+v, %v; want %+v", got, err, want)
	}
	none, err := w.svc.Received(t.Context(), "2027-01-01", "2027-01-31")
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("received in a month with nothing = %#v, %v; want an empty list", none, err)
	}
}

// What came in is what Received counts, a payment at a time, with how each
// came: by the day a bank payment cleared, through which provider, with
// which card, whether autopay charged it, and what the provider kept of it,
// nil until the provider says. A payment still clearing has brought nothing
// in yet.
func TestCameIn(t *testing.T) {
	w := ledger(t)
	kept := int64(395)
	for _, p := range []models.Payment{
		{
			Number: "PAY-2026-0097", Status: models.PaymentPartRefunded, Method: models.MethodCard, Amount: 10000,
			Fee: 300, ReceivedOn: "2026-12-02", Provider: "stripe", CardBrand: "visa", Autopay: true, ProviderFee: &kept,
			ProviderFeeCurrency: "USD",
		},
		{
			Number: "PAY-2026-0096", Status: models.PaymentSucceeded, Method: models.MethodBankAccount, Amount: 20000,
			ReceivedOn: "2026-11-28", ClearedOn: "2026-12-04", Provider: "stripe",
		},
		{
			Number: "PAY-2026-0095", Status: models.PaymentPending, Method: models.MethodBankAccount, Amount: 30000,
			ReceivedOn: "2026-12-05", Provider: "stripe",
		},
	} {
		p.CustomerID, p.Currency, p.Unapplied, p.CreatedAt, p.UpdatedAt = 1, "USD", p.Amount, now, now
		if err := w.db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
	}
	got, err := w.svc.CameIn(t.Context(), "2026-12-01", "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	var came []string
	for _, c := range got {
		fee := "unknown"
		if c.ProviderFee != nil {
			fee = fmt.Sprintf("%d %s", *c.ProviderFee, c.ProviderFeeCurrency)
		}
		came = append(came, fmt.Sprintf("%s %s %d+%d %s %q %q autopay=%v kept %s", c.CameOn, c.Currency, c.Amount,
			c.Fee, c.Method, c.Provider, c.CardBrand, c.Autopay, fee))
	}
	if got, want := strings.Join(came, "\n"), strings.Join([]string{
		`2026-12-01 EUR 33300+0 other "" "" autopay=false kept unknown`,
		`2026-12-02 USD 10000+300 card "stripe" "visa" autopay=true kept 395 USD`,
		`2026-12-04 USD 20000+0 bank_account "stripe" "" autopay=false kept unknown`,
		`2026-12-06 USD 147500+0 check "" "" autopay=false kept unknown`,
	}, "\n"); got != want {
		t.Errorf("came in =\n%s\nwant\n%s", got, want)
	}
	none, err := w.svc.CameIn(t.Context(), "2027-01-01", "2027-01-31")
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("came in in a month with nothing = %#v, %v; want an empty list", none, err)
	}
}

// A payment's page has its customer, what it paid, its trail, and what the
// payment provider said of it, the latest first, without what the provider
// sent; a number no payment has is not found.
func TestGettingAPayment(t *testing.T) {
	w := ledger(t)
	var p, other models.Payment
	if err := w.db.Where("number = ?", "PAY-2026-0003").Take(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Where("number <> ?", "PAY-2026-0003").Take(&other).Error; err != nil {
		t.Fatal(err)
	}
	for i, e := range []models.PaymentEvent{
		{EventID: "evt_first", EventType: "payment_intent.processing", PaymentID: &p.ID},
		{EventID: "evt_then", EventType: "payment_intent.succeeded", PaymentID: &p.ID},
		{EventID: "evt_other", EventType: "payment_intent.succeeded", PaymentID: &other.ID},
		{EventID: "evt_nobodys", EventType: "customer.updated", Status: models.EventIgnored},
	} {
		at := now.Add(time.Duration(i) * time.Minute)
		e.Provider, e.Kind, e.OccurredAt, e.ReceivedAt, e.CreatedAt, e.UpdatedAt = "stripe", "payment", at, at, at, at
		if e.Status == "" {
			e.Status = models.EventProcessed
		}
		e.Payload = `{"id":"` + e.EventID + `"}`
		if err := w.db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
	f, err := w.svc.Get(t.Context(), " PAY-2026-0003 ")
	if err != nil {
		t.Fatal(err)
	}
	if f.Payment.Number != "PAY-2026-0003" || f.Customer.Name != "Copperline Logistics" || len(f.Paid) != 1 ||
		*f.Paid[0].Invoice.Number != "INV-2026-0200" || f.Paid[0].Amount != 145000 || len(f.Trail) != 1 {
		t.Errorf("payment = %+v", f)
	}
	var said []string
	for _, e := range f.Events {
		said = append(said, e.EventID+" "+e.EventType+" "+e.Status)
		if e.Payload != "" || e.ReceivedAt.IsZero() || e.Provider != "stripe" {
			t.Errorf("event %s = %+v", e.EventID, e)
		}
	}
	if want := []string{
		"evt_then payment_intent.succeeded processed", "evt_first payment_intent.processing processed",
	}; !slices.Equal(said, want) {
		t.Errorf("the provider's events = %v; want %v", said, want)
	}
	_, err = w.svc.Get(t.Context(), "PAY-2026-0999")
	if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound || e.Message != "There is no payment PAY-2026-0999." {
		t.Errorf("a number nobody has = %v", err)
	}
}

// A customer's open invoices are those due, the soonest due first, with the
// number the payment would take; their paid and void invoices, and another
// customer's, are not among them.
func TestACustomersOpenInvoices(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Osprey Charter Services", "USD")
	other := w.customer(t, "Kestrel Law", "USD")
	later := w.invoice(t, c, "INV-2026-0429", 7900, "2026-12-16")
	first := w.invoice(t, c, "INV-2026-0281", 242000, "2026-09-04")
	same := w.invoice(t, c, "INV-2026-0282", 1000, "2026-09-04")
	paid := w.invoice(t, c, "INV-2026-0200", 5000, "2026-08-01")
	w.record(t, check(c, paid, 5000))
	void := w.invoice(t, c, "INV-2026-0201", 5000, "2026-08-01")
	if err := w.db.Model(&void).Update("status", models.InvoiceVoid).Error; err != nil {
		t.Fatal(err)
	}
	w.invoice(t, other, "INV-2026-0300", 5000, "2026-08-01")

	o, err := w.svc.Open(t.Context(), " osprey-charter-services ")
	if err != nil {
		t.Fatal(err)
	}
	var got []uint64
	for _, inv := range o.Invoices {
		got = append(got, inv.ID)
	}
	if o.Customer.ID != c.ID || !slices.Equal(got, []uint64{first.ID, same.ID, later.ID}) || o.Next != "PAY-2026-0002" {
		t.Errorf("open = %+v, %v", o, got)
	}

	none, err := w.svc.Open(t.Context(), "kestrel-law")
	if err != nil || len(none.Invoices) != 1 {
		t.Errorf("Kestrel's open invoices = %+v, %v", none, err)
	}
	_, err = w.svc.Open(t.Context(), "nobody")
	if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound || e.Message != `There is no customer "nobody".` {
		t.Errorf("a customer there is not = %v", err)
	}
}

// Recording a payment says it shows in the customer's portal only once any
// of their people was sent a way in, or signed in.
func TestWhetherAPayerHasThePortal(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Osprey Charter Services", "USD")
	for _, tc := range []struct {
		name   string
		column string
		want   bool
	}{
		{"never sent one", "", false},
		{"invited", "invited_at", true},
		{"signed in", "visited_at", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := w.db.Model(&models.Membership{}).Where("customer_id = ?", c.ID).
				Updates(map[string]any{"invited_at": nil, "visited_at": nil}).Error; err != nil {
				t.Fatal(err)
			}
			if tc.column != "" {
				if err := w.db.Model(&models.Membership{}).Where("customer_id = ?", c.ID).
					Update(tc.column, now).Error; err != nil {
					t.Fatal(err)
				}
			}
			o, err := w.svc.Open(t.Context(), c.Slug)
			if err != nil {
				t.Fatal(err)
			}
			if o.Portal != tc.want {
				t.Errorf("portal = %v, want %v", o.Portal, tc.want)
			}
		})
	}
}

// The customers a payment can come from are those on the lists, by name.
func TestPayers(t *testing.T) {
	w := newWorld(t)
	w.customer(t, "Osprey Charter Services", "USD")
	gone := w.customer(t, "Atlas Fabrication", "USD")
	w.customer(t, "Blue Heron Inn", "USD")
	if err := w.db.Model(&gone).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	got, err := w.svc.Payers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range got {
		names = append(names, c.Name)
	}
	if !slices.Equal(names, []string{"Blue Heron Inn", "Osprey Charter Services"}) {
		t.Errorf("payers = %v", names)
	}
}

// With no clock given, the service's is the server's.
func TestTheClockIsTheServersWhenNoneIsGiven(t *testing.T) {
	w := newWorld(t)
	svc := payments.New(w.db, w.rules, nil, payments.Receipts{}, payments.Options{}, testsupport.Logger())
	zone, _ := time.LoadLocation("America/New_York")
	// Read on each side, for a test run as the day turns.
	before := time.Now().In(zone).Format(time.DateOnly)
	got := svc.Today()
	after := time.Now().In(zone).Format(time.DateOnly)
	if got != before && got != after {
		t.Errorf("Today = %s, want %s", got, before)
	}
}

// Today is the business's day, and a zone this server does not know is UTC.
func TestToday(t *testing.T) {
	w := newWorld(t)
	w.clock = time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	if got := w.svc.Today(); got != "2026-12-08" {
		t.Errorf("Today in New York = %s", got)
	}
	w.rules.v.General.TimeZone = "Nowhere/Atlantis"
	if got := w.svc.Today(); got != "2026-12-09" {
		t.Errorf("Today in a zone not known = %s", got)
	}
}
