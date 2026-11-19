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

package invoices_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// An invoice sent to a customer whose processing fees are waived says it can
// be paid online with no fee, as their statement does, and as every email
// about an invoice of theirs says from then on, the page its link opens
// offering no fee. One sent before the fees were waived keeps the fee it was
// sent with, as an invoice keeps all it said.
func TestAWaivedCustomersInvoicesSayNoFee(t *testing.T) {
	w := newWorld(t)
	drawn := w.drawing()
	ways := []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}
	fees := &models.SentPaying{Site: "billing.example", Methods: ways, FeeRate: 3000, FeeFixed: 30, PayPalFeeRate: 3500}
	none := &models.SentPaying{Site: "billing.example", Methods: ways}
	online := &paysOnline{Service: w.payments, now: fees}
	w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }, Paying: online}, testsupport.Logger())
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.fields(t)
	kept := func(id uint64) *models.SentPaying {
		t.Helper()
		var inv models.Invoice
		if err := w.db.Take(&inv, id).Error; err != nil {
			t.Fatal(err)
		}
		return inv.SentAs.Paying
	}
	lastSays := func() string {
		t.Helper()
		mails := w.outbox(t)
		return said(t, mails[len(mails)-1].Params["paying"])
	}
	const (
		withFees = `{"bank":true,"card":true,"fee":"3% + $0.30","paypal":true,"paypal_fee":"3.5%"}`
		noFee    = `{"bank":true,"card":true,"fee":"","paypal":true,"paypal_fee":""}`
	)

	before := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	if got := kept(before.Invoice.ID); !reflect.DeepEqual(got, fees) {
		t.Errorf("sent with the fees, it keeps %+v, want %+v", got, fees)
	}
	if got := lastSays(); got != withFees {
		t.Errorf("its email says %s, want %s", got, withFees)
	}

	if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).Update("fees_off", true).Error; err != nil {
		t.Fatal(err)
	}
	after := w.send(t, w.make(t, redesign(c)), "billing@kestrel.example")
	if got := kept(after.Invoice.ID); !reflect.DeepEqual(got, none) {
		t.Errorf("sent with the fees waived, it keeps %+v, want %+v", got, none)
	}
	if online.customer == nil || online.customer.ID != c.ID || !online.customer.FeesOff {
		t.Errorf("how it can be paid was asked for %+v", online.customer)
	}
	if got := lastSays(); got != noFee {
		t.Errorf("its email says %s, want %s", got, noFee)
	}
	if got := kept(before.Invoice.ID); !reflect.DeepEqual(got, fees) {
		t.Errorf("the invoice sent before now says %+v, want what it was sent with", got)
	}
	w.remind(t, *before.Invoice.Number)
	if got := lastSays(); got != noFee {
		t.Errorf("a reminder of the invoice sent before says %s, want %s", got, noFee)
	}
	if _, err := w.svc.Statement(t.Context(), c.Slug, ""); err != nil {
		t.Fatal(err)
	}
	if got := drawn.statements[0].Paying; !reflect.DeepEqual(got, none) {
		t.Errorf("the statement says %+v, want %+v", got, none)
	}
}
