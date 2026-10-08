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
	"errors"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// The email with the receipt of a payment autopay made says so beside how
// it was paid, and the day autopay next charges an invoice the same way,
// when one is to come, as the drawing's does: none is while the runs to
// come are not given.
func TestTheReceiptOfAPaymentAutopayMade(t *testing.T) {
	tests := []struct {
		name   string
		coming payments.ComingCharges
		next   any
	}{
		{"with an invoice to come", coming{next: "2027-01-01"}, "January 1, 2027"},
		{"with nothing to come", coming{}, nil},
		{"with the runs to come not given", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, _, _, _ := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			svc.ChargeWith(payments.Charging{Coming: tt.coming, AdminPage: site + "/admin"})
			pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
			got := w.mailsOf(t, mail.TemplateReceipt)
			if len(got) != 1 || got[0].Params["autopay"] != true || got[0].Params["autopay_next"] != tt.next ||
				got[0].Params["method"] != "Visa ••4242" {
				t.Fatalf("the receipts emailed are %+v", got)
			}
		})
	}

	// A day to come that cannot be read fails the payment's landing, as
	// anything else it writes would, and emails no receipt.
	t.Run("with the runs to come failing", func(t *testing.T) {
		w := newWorld(t)
		svc, _, _, _ := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
		trouble := errors.New("the runs could not be read")
		svc.ChargeWith(payments.Charging{Coming: coming{nextErr: trouble}})
		if _, err := svc.ChargeAutopay(t.Context(), "2026-12-08", false); !errors.Is(err, trouble) {
			t.Errorf("got %v, want the failure", err)
		}
		if got := w.mailsOf(t, mail.TemplateReceipt); len(got) != 0 {
			t.Errorf("the receipts emailed are %+v", got)
		}
	})
}

// What the email with a receipt says of autopay's next charge is said only
// of a payment autopay made, while the customer's autopay is on and charges
// the method it came from: a method of another kind, or another card, is
// not the same way, and neither is one gone. What cannot be read fails it.
func TestTheDayAutopayNextCharges(t *testing.T) {
	w := newWorld(t)
	svc, harbor, visa, _ := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
	svc.ChargeWith(payments.Charging{Coming: coming{next: "2027-01-01"}})
	paid := models.Payment{Method: models.MethodCard, CardBrand: "visa", Last4: visa.Last4, Autopay: true}
	other := func(edit func(*models.PaymentMethod)) *uint64 {
		m := visa
		m.ID, m.ProviderMethod = 0, "pm_other"
		edit(&m)
		if err := w.db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
		return &m.ID
	}
	gone := uint64(9999)
	tests := []struct {
		name string
		p    func(*models.Payment)
		c    func(*models.Customer)
		want string
	}{
		{"the card autopay charged", nil, nil, "2027-01-01"},
		{"a payment autopay did not make", func(p *models.Payment) { p.Autopay = false }, nil, ""},
		{"autopay off", nil, func(c *models.Customer) { c.Autopay = models.AutopayOff }, ""},
		{"autopay waiting for a method", nil, func(c *models.Customer) { c.AutopayMethodID = nil }, ""},
		{"another card", nil, func(c *models.Customer) {
			c.AutopayMethodID = other(func(m *models.PaymentMethod) { m.Last4 = "1881" })
		}, ""},
		{"a bank account", nil, func(c *models.Customer) {
			c.AutopayMethodID = other(func(m *models.PaymentMethod) {
				m.ProviderMethod, m.Kind, m.CardBrand, m.BankName = "pm_bank", models.MethodBankAccount, "", "Ledyard Bank"
			})
		}, ""},
		{"a method gone", nil, func(c *models.Customer) { c.AutopayMethodID = &gone }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, c := paid, harbor
			if tt.p != nil {
				tt.p(&p)
			}
			if tt.c != nil {
				tt.c(&c)
			}
			got, err := svc.AutopayNext(t.Context(), w.db, p, c)
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v, want %q", got, err, tt.want)
			}
		})
	}

	t.Run("failing to read the method", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
		if _, err := svc.AutopayNext(t.Context(), w.db, paid, harbor); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("got %v, want the failure", err)
		}
	})
	t.Run("failing to read the runs to come", func(t *testing.T) {
		trouble := errors.New("the runs could not be read")
		svc.ChargeWith(payments.Charging{Coming: coming{nextErr: trouble}})
		if _, err := svc.AutopayNext(t.Context(), w.db, paid, harbor); !errors.Is(err, trouble) {
			t.Errorf("got %v, want the failure", err)
		}
	})
}

// A receipt is drawn with the address customers sign in at, where the
// receipt of a payment autopay made says autopay can be changed or turned
// off.
func TestAReceiptKnowsWhereToSignIn(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	f := w.record(t, check(c, inv, 100000))
	svc := payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Site: "billing.example", Now: func() time.Time { return w.clock },
	}, testsupport.Logger())
	if _, err := svc.Receipt(t.Context(), f.Payment.Number); err != nil {
		t.Fatal(err)
	}
	if got := w.paper.drawn[len(w.paper.drawn)-1]; got.Site != "billing.example" {
		t.Errorf("the receipt is drawn for %q", got.Site)
	}
}
