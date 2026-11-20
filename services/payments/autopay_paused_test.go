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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// morning is the first pass of the day before the invoice waiting is
// charged, which comes to telling want customers something.
func (p *palWorld) morning(t *testing.T, svc *payments.Service, want int) {
	t.Helper()
	p.clock = p.clock.Add(time.Minute)
	got, err := svc.ChargeAutopay(t.Context(), "2026-12-07", true)
	if err != nil || got != (payments.AutopayPass{Told: want}) {
		t.Fatalf("the morning's pass came to %+v, %v; want %d told", got, err, want)
	}
}

// The contact of a customer whose autopay Settings pauses, or the currency
// they are billed in, is emailed so by the next morning's pass: why, what it
// charged, which invoices wait for them to pay, but none a bank payment is
// clearing for all of, and where to choose another method. They are told
// once, however many mornings it stays paused, and again only when it is
// paused again after charging them meanwhile.
func TestACustomerIsToldTheirAutopayIsPaused(t *testing.T) {
	tests := []struct {
		name, kind            string
		charge                func(t *testing.T, p *palWorld, on bool)
		why, method, currency string
	}{
		{"bank accounts left out", models.MethodBankAccount, func(_ *testing.T, p *palWorld, on bool) {
			p.rules.v.Autopay.BankAccounts = on
		}, models.MethodBankAccount, "6789", "USD"},
		{"PayPal accounts left out", models.MethodPayPal, func(_ *testing.T, p *palWorld, on bool) {
			p.rules.v.Payments.PayPalSaving = on
		}, models.MethodPayPal, "PayPal (" + stay + ")", "USD"},
		{"billed in a currency it can't pay", models.MethodBankAccount, func(t *testing.T, p *palWorld, on bool) {
			p.billedIn(t, map[bool]string{true: "USD", false: "EUR"}[on])
		}, payments.LeftOutCurrency, "6789", "EUR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			_, inv := p.chargesKind(t, tt.kind)
			clears := p.invoice(t, p.harbor, "INV-2026-0499", 40000, "2027-01-20")
			if err := p.db.Model(&clears).Updates(map[string]any{
				"autopay_state": models.AutopayWaiting, "autopay_on": "2027-01-20", "amount_clearing": 40000,
			}).Error; err != nil {
				t.Fatal(err)
			}
			p.morning(t, p.svc, 0)

			tt.charge(t, p, false)
			p.morning(t, p.svc, 1)
			p.morning(t, p.svc, 0)
			told := p.mailsOf(t, mail.TemplateAutopayPaused)
			if len(told) != 1 || told[0].ToAddress != p.harbor.Email || told[0].CustomerID == nil ||
				*told[0].CustomerID != p.harbor.ID {
				t.Fatalf("emailed %+v", told)
			}
			says := told[0].Params
			if says["why"] != tt.why || !strings.Contains(fmt.Sprint(says["method"]), tt.method) ||
				says["currency"] != tt.currency || says["customer"] != p.harbor.Name ||
				!strings.HasSuffix(fmt.Sprint(says["methods"]), "/payment-methods") {
				t.Errorf("the email says %v", says)
			}
			waits, _ := says["invoices"].([]any)
			if len(waits) != 1 || !strings.Contains(fmt.Sprint(waits[0]), *inv.Number) {
				t.Errorf("the email lists %v, want %s alone", waits, *inv.Number)
			}

			tt.charge(t, p, true)
			p.morning(t, p.svc, 0)
			tt.charge(t, p, false)
			p.morning(t, p.svc, 1)
			if again := p.mailsOf(t, mail.TemplateAutopayPaused); len(again) != 2 {
				t.Errorf("paused again, they were emailed %d times in all, want 2", len(again))
			}
		})
	}
}

// Nobody is told autopay is paused who has no autopay to pause, or who was
// told another way: a customer archived, or whose autopay is off, or stored
// as paused; one whose method is gone; and one under no agreement. Nor is one
// with no address to write to, until they have one, or anybody without an
// outbox. The pass that charges, and tells nobody anything, tells them
// nothing either.
func TestWhoIsNotToldTheirAutopayIsPaused(t *testing.T) {
	set := func(p *palWorld, t *testing.T, column string, value any) {
		p.setAutopay(t, p.harbor, map[string]any{column: value})
	}
	tests := []struct {
		name string
		do   func(t *testing.T, p *palWorld)
	}{
		{"archived", func(t *testing.T, p *palWorld) { set(p, t, "archived_at", now) }},
		{"off", func(t *testing.T, p *palWorld) { set(p, t, "autopay", models.AutopayOff) }},
		{"paused", func(t *testing.T, p *palWorld) { set(p, t, "autopay", models.AutopayPaused) }},
		{"its method gone", func(t *testing.T, p *palWorld) { set(p, t, "autopay_method_id", 999999) }},
		{"no address", func(t *testing.T, p *palWorld) { set(p, t, "email", " ") }},
		{"no agreement", func(t *testing.T, p *palWorld) {
			if err := p.db.Model(&models.AutopayAgreement{}).Where("customer_id = ?", p.harbor.ID).
				Update("ended_at", now).Error; err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			p.chargesKind(t, models.MethodBankAccount)
			p.rules.v.Autopay.BankAccounts = false
			tt.do(t, p)
			p.morning(t, p.svc, 0)
			if got := p.mailsOf(t, mail.TemplateAutopayPaused); len(got) != 0 {
				t.Errorf("emailed %+v", got)
			}
			if tt.name == "no address" {
				set(p, t, "email", p.harbor.Email)
				p.morning(t, p.svc, 1)
			}
		})
	}

	p := savingPal(t)
	p.chargesKind(t, models.MethodBankAccount)
	p.rules.v.Autopay.BankAccounts = false
	pass(t, p.svc, "2026-12-07", payments.AutopayPass{})
	p.receipts.Outbox = nil
	p.morning(t, payments.New(p.db, p.rules, p.counts, p.receipts,
		payments.Options{Now: func() time.Time { return p.clock }}, testsupport.Logger()), 0)
	if got := p.mailsOf(t, mail.TemplateAutopayPaused); len(got) != 0 {
		t.Errorf("without the morning's emails, or an outbox: %+v", got)
	}
}

// Every customer Settings pauses autopay for is told, however many there are.
// One who cannot be told now is by the next pass, which tells nobody else
// again.
func TestEveryCustomerWhoseAutopayIsPausedIsTold(t *testing.T) {
	const more, first = 51, 10
	p := savingPal(t)
	m, _ := p.chargesKind(t, models.MethodBankAccount)
	for i := range more {
		c := p.customer(t, fmt.Sprintf("Customer %d", i), "USD")
		theirs := m
		theirs.ID, theirs.CustomerID, theirs.ProviderMethod = 0, c.ID, fmt.Sprintf("bank-%d", i)
		if err := p.db.Create(&theirs).Error; err != nil {
			t.Fatal(err)
		}
		if err := p.db.Create(&models.AutopayAgreement{
			CustomerID: c.ID, MethodID: theirs.ID, Method: "Chase ••6789", ChargeOn: models.ChargeOnIssued,
			Words: "You let Fjord Works charge it.", How: models.AgreedInPortal, AgreedBy: "Dana Whitlock", AgreedAt: now,
		}).Error; err != nil {
			t.Fatal(err)
		}
		p.setAutopay(t, c, map[string]any{"autopay": models.AutopayOn, "autopay_method_id": theirs.ID})
	}
	p.rules.v.Autopay.BankAccounts = false
	t.Run("with the outbox failing after a few", func(t *testing.T) {
		testsupport.Fail(t, p.db, testsupport.Fault{Op: testsupport.Create, Table: "emails", After: first})
		got, err := p.svc.ChargeAutopay(t.Context(), "2026-12-07", true)
		if got.Told != first || err == nil || !strings.Contains(err.Error(), "autopay is paused") {
			t.Fatalf("came to %+v, %v; want %d told, and the failure", got, err, first)
		}
	})
	p.morning(t, p.svc, more+1-first)
	to := map[uint64]int{}
	for _, e := range p.mailsOf(t, mail.TemplateAutopayPaused) {
		to[*e.CustomerID]++
	}
	for id, n := range to {
		if n != 1 {
			t.Errorf("customer %d was emailed %d times", id, n)
		}
	}
	if len(to) != more+1 {
		t.Errorf("%d customers were emailed, want %d", len(to), more+1)
	}
}

// A statement that fails as customers are told autopay is paused is
// reported, and nobody is noted as told who was not.
func TestTellingThatAutopayIsPausedThatFails(t *testing.T) {
	fault := func(op testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: table, After: after}
	}
	const query, create, update = testsupport.Query, testsupport.Create, testsupport.Update
	tests := []struct {
		name  string
		fault testsupport.Fault
		// told is whether they were told before, and autopay charges them
		// again.
		told bool
		says string
	}{
		{"who is on autopay", fault(query, "customers", 0), false, "find the customers on autopay"},
		{"what it charges", fault(query, "payment_methods", 0), false, "find the method autopay charges"},
		{"who was told", fault(query, "autopay_agreements", 0), false, "find who was told autopay is paused"},
		{"the customer", fault(query, "customers", 1), false, "lock customer"},
		{"what it charges them", fault(query, "payment_methods", 1), false, "find the method autopay charges"},
		{"their agreement", fault(query, "autopay_agreements", 1), false, "autopay agreement"},
		{"their invoices", fault(query, "invoices", 0), false, "find the invoices autopay would have charged"},
		{"noting it", fault(update, "autopay_agreements", 0), false, "note that customer"},
		{"the email", fault(create, "emails", 0), false, "autopay is paused"},
		{"noting that it charges again", fault(update, "autopay_agreements", 0), true, "note whose autopay charges again"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			p.chargesKind(t, models.MethodBankAccount)
			p.rules.v.Autopay.BankAccounts = false
			if tt.told {
				p.morning(t, p.svc, 1)
				p.rules.v.Autopay.BankAccounts = true
			}
			testsupport.Fail(t, p.db, tt.fault)
			if got, err := p.svc.ChargeAutopay(t.Context(), "2026-12-07", true); got.Told != 0 || err == nil ||
				!strings.Contains(err.Error(), tt.says) {
				t.Errorf("came to %+v, %v; want the failure, saying %q", got, err, tt.says)
			}
		})
	}

	// Nothing half done is left by a failure: the next pass tells them.
	p := savingPal(t)
	p.chargesKind(t, models.MethodBankAccount)
	p.rules.v.Autopay.BankAccounts = false
	t.Run("then told", func(t *testing.T) {
		testsupport.Fail(t, p.db, fault(create, "emails", 0))
		if got, err := p.svc.ChargeAutopay(t.Context(), "2026-12-07", true); got.Told != 0 || err == nil {
			t.Fatalf("with the outbox failing: %+v, %v", got, err)
		}
	})
	p.morning(t, p.svc, 1)
}
