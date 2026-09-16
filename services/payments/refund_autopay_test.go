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
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// Money that paid an invoice autopay was still to charge, by hand before its
// day, given back to the payer, leaves the invoice to be paid by hand, as the
// refund's trail says: autopay never charges the saved card for it by
// itself, nor emails before a charge, and the customer's autopay stays on
// for their other invoices. Given back in part, the same. One autopay
// charged itself has nothing left to charge, and is left as it is.
func TestAnInvoiceWhoseMoneyWentBackIsLeftToBePaidByHand(t *testing.T) {
	byHand := func(t *testing.T, svc *payments.Service, harbor models.Customer) {
		t.Helper()
		if _, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, payments.OnlineChoice{
			Choice: payments.Choice{Invoices: []string{"INV-2026-0434"}, Method: models.MethodCard},
			Token:  card(cardPays),
		}); err != nil {
			t.Fatal(err)
		}
	}
	byAutopay := func(t *testing.T, svc *payments.Service, _ models.Customer) {
		t.Helper()
		pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
	}
	byStaff := func(amount int64) func(*testing.T, *world, online, *outbox, *payments.Service, models.Payment) {
		return func(t *testing.T, _ *world, _ online, _ *outbox, svc *payments.Service, p models.Payment) {
			t.Helper()
			if _, err := svc.Refund(t.Context(), sam, p.Number, payments.RefundInput{
				Amount: amount, Reason: models.RefundCustomerAsked,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	atTheProvider := func(t *testing.T, _ *world, prov online, box *outbox, svc *payments.Service, p models.Payment) {
		t.Helper()
		if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{
			Kind: devpay.SimulateRefund, PaymentID: p.ProviderPayment, Amount: p.Gross(),
		}); err != nil {
			t.Fatal(err)
		}
		box.takeIn(t, prov, svc, "charge.refunded")
		apply(t, svc, 1)
	}
	for _, tt := range []struct {
		name     string
		pay      func(*testing.T, *payments.Service, models.Customer)
		giveBack func(*testing.T, *world, online, *outbox, *payments.Service, models.Payment)
		// state is where autopay is with the invoice after; said what the
		// refund's trail says of it.
		state string
		said  any
	}{
		{"paid by hand and refunded", byHand, byStaff(125000), models.AutopayStopped, models.AutopayStopped},
		{"paid by hand and refunded in part", byHand, byStaff(50000), models.AutopayStopped, models.AutopayStopped},
		{"paid by hand and refunded at the provider", byHand, atTheProvider, models.AutopayStopped,
			models.AutopayStopped},
		{"charged by autopay and refunded", byAutopay, byStaff(125000), models.AutopayCharged, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			prov := stand()
			box := catching(prov)
			svc, harbor, _, inv := w.autopaid(t, prov, models.MethodCard, card(cardPays))
			tt.pay(t, svc, harbor)
			made := w.made(t)
			if paid := w.reread(t, inv); len(made) != 1 || paid.Status != models.InvoicePaid {
				t.Fatalf("paid: %+v, invoice %s", made, paid.Status)
			}
			tt.giveBack(t, w, prov, box, svc, made[0])

			got := w.reread(t, inv)
			if got.Status != models.InvoiceDue || got.AutopayState != tt.state || got.AutopayHeldUntil != nil {
				t.Errorf("given back: invoice %s, autopay %q, held %v; want due, %q", got.Status, got.AutopayState,
					got.AutopayHeldUntil, tt.state)
			}
			offs, _ := w.detailsOf(t)["invoices"].([]any)
			if len(offs) != 1 || offs[0].(map[string]any)["autopay"] != tt.said {
				t.Errorf("the refund's trail says %v of the invoice, want autopay %v", offs, tt.said)
			}
			before, err := svc.ChargeAutopay(t.Context(), "2026-12-05", true)
			if err != nil || before != (payments.AutopayPass{}) {
				t.Errorf("the day's emails before a charge: %+v, %v; want none", before, err)
			}
			tries := len(w.autopayTries(t))
			pass(t, svc, "2026-12-20", payments.AutopayPass{})
			if len(w.autopayTries(t)) != tries || len(w.made(t)) != 1 {
				t.Errorf("autopay charged the card again: tries %+v", w.autopayTries(t))
			}
			if c := w.customerNow(t, harbor); c.Autopay != models.AutopayOn {
				t.Errorf("the customer's autopay is %q, want it on", c.Autopay)
			}
		})
	}
}
