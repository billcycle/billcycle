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
	"net/http"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
)

// The development dashboard has PayPal decide a PayPal payment's dispute,
// as PayPal would once the business had answered it in PayPal's own pages,
// under the names Stripe's stand-in decides one by. Lost, what was left of
// the payment, PayPal's fee with it, went back to the payer, recorded as the
// dispute lost, by PayPal's stand-in, and Home lists it lost; won, the
// payment stands as it did, says so, and can be refunded again. Each is
// decided once, and only once disputed. Either way PayPal keeps its fee for
// the dispute, which the payment's page says.
func TestAPayPalDisputeDecided(t *testing.T) {
	for _, tt := range []struct {
		name   string
		kind   string
		status string
	}{
		{"lost", devpay.SimulateDisputeLost, models.PaymentRefunded},
		{"won", devpay.SimulateDisputeWon, models.PaymentPartRefunded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := standIn(t)
			sam := billing(t, a)
			number, _, total, fee := paidByPayPal(t, a, sam)
			events := devPayments + number + "/events"
			page := func() refundedBody {
				t.Helper()
				rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number, cookie: sam})
				expect(t, rec, http.StatusOK, "")
				return decode[refundedBody](t, rec)
			}
			simulate := func(kind string, status int, code string) {
				t.Helper()
				expect(t, a.do(request{method: http.MethodPost, path: events, cookie: sam,
					body: map[string]any{"kind": kind}}), status, code)
			}

			simulate(tt.kind, http.StatusConflict, "conflict")
			simulate(devpay.SimulateRefund+"s", http.StatusUnprocessableEntity, "validation_failed")
			expect(t, a.do(request{method: http.MethodPost, path: events, cookie: sam,
				body: map[string]any{"kind": devpay.SimulateRefund, "amount": 1000}}), http.StatusNoContent, "")
			simulate(devpay.SimulateDispute, http.StatusNoContent, "")
			simulate(tt.kind, http.StatusNoContent, "")
			got := page()
			if got.Status != tt.status || got.keptForDisputes() != "1500 USD" {
				t.Fatalf("the dispute %s, the payment is %+v, PayPal keeping %s for it", tt.name, got,
					got.keptForDisputes())
			}
			for _, typ := range []string{paypal.EventDisputeUpdated, paypal.EventDisputeResolved} {
				var e models.PaymentEvent
				if err := a.db.Where("event_type = ?", typ).Take(&e).Error; err != nil {
					t.Fatal(err)
				}
				if e.Status != models.EventProcessed || e.Provider != devpaypal.Name {
					t.Errorf("PayPal's %s came to %+v", typ, e)
				}
			}

			rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam})
			expect(t, rec, http.StatusOK, "")
			home := decode[homeBody](t, rec).Attention
			if len(home.Disputed) != 0 {
				t.Errorf("Home lists %+v disputed", home.Disputed)
			}
			if tt.kind == devpay.SimulateDisputeLost {
				if len(got.Refunds) != 2 || got.Refunds[1].Reason != models.RefundDisputeLost ||
					got.Refunds[1].RefundedBy != "PayPal stand-in" || got.Refunds[1].Amount != total+fee-1000 ||
					got.Refundable != 0 {
					t.Errorf("the dispute lost, the payment's refunds are %+v", got.Refunds)
				}
				if len(home.LostDisputes) != 1 || home.LostDisputes[0].Number != number ||
					home.LostDisputes[0].Provider != devpaypal.Name || home.LostDisputes[0].Amount != total+fee-1000 {
					t.Errorf("Home lists %+v lost", home.LostDisputes)
				}
				simulate(devpay.SimulateRefund, http.StatusConflict, "conflict")
			} else {
				if len(got.Refunds) != 1 || a.rows(&models.Activity{}, "action = ?", payments.ActionDisputeWon) != 1 {
					t.Errorf("the dispute won, the payment's refunds are %+v", got.Refunds)
				}
				simulate(devpay.SimulateRefund, http.StatusNoContent, "")
				if got := page(); got.Status != models.PaymentRefunded {
					t.Errorf("refunded after the dispute was won, the payment is %+v", got)
				}
			}
			simulate(tt.kind, http.StatusConflict, "conflict")
		})
	}
}
