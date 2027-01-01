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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/testsupport"
)

// online is a payment that came by method through provider, with the
// processing fee given on top, by card of brand when it is a card.
func online(provider, method string, fee int64, brand string) func(*models.Payment) {
	return func(p *models.Payment) {
		p.Provider, p.Method, p.Fee, p.CardBrand = provider, method, fee, brand
	}
}

// kept is a payment the provider kept amount of, in currency.
func kept(amount int64, currency string) func(*models.Payment) {
	return func(p *models.Payment) { p.ProviderFee, p.ProviderFeeCurrency = &amount, currency }
}

// disputed is a payment whose disputes the provider kept amount for, in
// currency.
func disputed(amount int64, currency string) func(*models.Payment) {
	return func(p *models.Payment) { p.DisputeFee, p.DisputeFeeCurrency = &amount, currency }
}

// paidWorld is a year of payments from Harbor & Pine in US dollars, and one
// from Nordlicht in euros.
//
// Stripe took four card payments: a Visa autopay charged, whose fee Stripe
// kept, another Visa it kept a fee of, and a fee for its dispute, a
// Mastercard it has yet to say of, and an American Express it kept a fee of
// in euros, and one for its dispute; and a bank payment autopay charged,
// which cleared, and another still clearing. PayPal took a payment, part
// refunded since, disputed at a cost. The development stand-in for Stripe
// took a Visa, and keeps nothing. Staff recorded a check, a bank transfer
// and cash. A PayPal payment was imported from another BillCycle, through
// no provider here, with the fee on top it carried, what PayPal kept of it,
// and a fee for its dispute. A card declined brought nothing.
func paidWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	harbor := w.customer(t, "Harbor & Pine Dental", "USD")
	nordlicht := w.customer(t, "Nordlicht GmbH", "EUR")
	card := models.MethodCard
	w.pay(t, harbor, "2026-01-15", 10000, online("stripe", card, 300, "visa"), kept(320, "USD"),
		func(p *models.Payment) { p.Autopay = true })
	w.pay(t, harbor, "2026-02-15", 20000, online("stripe", card, 600, "visa"), kept(610, "USD"),
		disputed(1500, "USD"))
	w.pay(t, harbor, "2026-03-15", 5000, online("stripe", card, 150, "mastercard"))
	w.pay(t, harbor, "2026-03-20", 4000, online("stripe", card, 120, "amex"), kept(3, "EUR"), disputed(1500, "EUR"))
	w.pay(t, harbor, "2026-04-30", 30000, cleared("2026-05-04"), kept(240, "USD"),
		func(p *models.Payment) { p.Autopay = true })
	w.pay(t, harbor, "2026-12-18", 30000, online("stripe", models.MethodBankAccount, 0, ""),
		status(models.PaymentPending))
	w.pay(t, harbor, "2026-06-01", 8000, online("paypal", models.MethodPayPal, 280, ""), kept(328, "USD"),
		status(models.PaymentPartRefunded), disputed(2000, "usd"))
	w.pay(t, harbor, "2026-07-01", 2000, online("dev", card, 60, "visa"))
	w.pay(t, harbor, "2026-08-01", 7000)
	w.pay(t, harbor, "2026-09-01", 6000, method(models.MethodTransfer))
	w.pay(t, harbor, "2026-10-01", 1000, method(models.MethodCash))
	w.pay(t, harbor, "2026-10-15", 2500, online("", models.MethodPayPal, 90, ""), kept(117, "USD"),
		disputed(2000, "USD"))
	w.pay(t, harbor, "2026-11-01", 9999, online("stripe", card, 300, "visa"), status(models.PaymentFailed))
	w.pay(t, nordlicht, "2026-05-05", 70000, method(models.MethodTransfer))
	return w
}

// By method adds up what came in, as Revenue counts it, what came online,
// by autopay and by staff, and what came each way, a method through the
// provider it came through or recorded by staff, the most first, with what
// autopay charged, the fees customers paid, what the provider kept of the
// payments whose fee it said in the report's currency, and what it kept
// besides for their disputes, said in it; and what came by card, by brand.
// A payment that came through no provider here counts no fee, as its way
// shows none: one imported carries its fees for its own page.
func TestMethods(t *testing.T) {
	w := paidWorld(t)
	m, err := w.svc.Methods(t.Context(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if m.Collected != (reports.Sum{Amount: 95500, Count: 11}) || m.Online != 79000 || m.ByStaff != 16500 ||
		m.Autopay != (reports.Sum{Amount: 40000, Count: 2}) {
		t.Fatalf("Methods = collected %+v, online %d, by staff %d, autopay %+v", m.Collected, m.Online, m.ByStaff,
			m.Autopay)
	}
	var ways []string
	for _, w := range m.Ways {
		ways = append(ways, fmt.Sprintf("%+v", w))
	}
	if got, want := strings.Join(ways, "\n"), strings.Join([]string{
		"{Method:card Provider:stripe Payments:4 Amount:39000 Autopay:1 Fees:1170 Kept:930 KeptOf:30000 NotKnown:2 " +
			"Disputes:1500}",
		"{Method:bank_account Provider:stripe Payments:1 Amount:30000 Autopay:1 Fees:0 Kept:240 KeptOf:30000 " +
			"NotKnown:0 Disputes:0}",
		"{Method:paypal Provider:paypal Payments:1 Amount:8000 Autopay:0 Fees:280 Kept:328 KeptOf:8000 NotKnown:0 " +
			"Disputes:2000}",
		"{Method:check Provider: Payments:1 Amount:7000 Autopay:0 Fees:0 Kept:0 KeptOf:0 NotKnown:0 Disputes:0}",
		"{Method:transfer Provider: Payments:1 Amount:6000 Autopay:0 Fees:0 Kept:0 KeptOf:0 NotKnown:0 Disputes:0}",
		"{Method:paypal Provider: Payments:1 Amount:2500 Autopay:0 Fees:0 Kept:0 KeptOf:0 NotKnown:0 Disputes:0}",
		"{Method:card Provider:dev Payments:1 Amount:2000 Autopay:0 Fees:60 Kept:0 KeptOf:0 NotKnown:1 Disputes:0}",
		"{Method:cash Provider: Payments:1 Amount:1000 Autopay:0 Fees:0 Kept:0 KeptOf:0 NotKnown:0 Disputes:0}",
	}, "\n"); got != want {
		t.Fatalf("ways =\n%s\nwant\n%s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", m.Brands),
		"[{Brand:visa Payments:3 Amount:32000} {Brand:mastercard Payments:1 Amount:5000} "+
			"{Brand:amex Payments:1 Amount:4000}]"; got != want {
		t.Fatalf("brands = %s, want %s", got, want)
	}

	m, err = w.svc.Methods(t.Context(), "", "EUR")
	if err != nil || m.Collected.Amount != 70000 || m.ByStaff != 70000 || len(m.Ways) != 1 || len(m.Brands) != 0 {
		t.Fatalf("Methods in euros = %+v, %v", m, err)
	}
	m, err = w.svc.Methods(t.Context(), "last-year", "")
	if err != nil || m.Collected.Count != 0 || m.Ways == nil || len(m.Ways) != 0 || m.Brands == nil {
		t.Fatalf("last year's methods = %+v, %v", m, err)
	}
	_, err = w.svc.Methods(t.Context(), "weekly", "")
	refused(t, err, "period")
}

// Each read that fails says what it was reading.
func TestMethodsThatCannotBeRead(t *testing.T) {
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		want  string
	}{
		{"the currencies", testsupport.Fault{Op: testsupport.Query, Table: "payments"}, "find the currencies billed in"},
		{"what came in", testsupport.Fault{Op: testsupport.Row, Table: "payments"}, "find how the money came in"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := paidWorld(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.Methods(t.Context(), "", ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
