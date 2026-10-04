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
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/testsupport"
)

// The development stand-in's dashboard and outage switch, and the hurrying of
// the events' tries, below admin.
const (
	devPayments = "/api/v1/admin/dev/payments/"
	devOutage   = "/api/v1/admin/dev/outage"
	devTries    = "/api/v1/admin/dev/payment-events/tries"
)

// triesBody is how many events waiting for a try were tried.
type triesBody struct {
	Tried int `json:"tried"`
}

// intake has the stand-in send its events to the server's own address for
// them, as Stripe sends its own, where main has it hand them to the payments
// service directly.
func (a *api) intake() {
	a.t.Helper()
	a.bank.Attach(func(ctx context.Context, header http.Header, body []byte) error {
		r := a.do(request{method: http.MethodPost, path: "/api/v1/webhooks/dev", raw: body,
			header: map[string]string{devpay.SignatureHeader: header.Get(devpay.SignatureHeader)}})
		if r.Code != http.StatusNoContent {
			return fmt.Errorf("the intake answered %d %s", r.Code, r.Body)
		}
		return nil
	})
}

// A payment refunded at the stand-in, as in Stripe's dashboard, is recorded
// by the time the answer comes. With the stand-in out of reach, a dispute's
// event fails, and hurried until its tries run out, waits for staff; once
// the stand-in is back, a replay applies it, and the payment is disputed.
// The bank decides the dispute for the card holder, and what was left of the
// payment goes back to them, recorded as the dispute lost.
func TestTheStandInsDashboard(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	a.intake()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)}), http.StatusCreated, "")
	number := payNumber("0001")
	page := func() refundedBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[refundedBody](t, rec)
	}

	expect(t, a.do(request{method: http.MethodPost, path: devPayments + number + "/events", cookie: sam,
		body: map[string]any{"kind": devpay.SimulateRefund, "amount": 1000}}), http.StatusNoContent, "")
	if got := page(); got.Status != models.PaymentPartRefunded || len(got.Refunds) != 1 || got.Refunds[0].Amount != 1000 {
		t.Fatalf("refunded at the stand-in, the payment is %+v", got)
	}
	if e := a.standInEvent("charge.refunded"); e.Status != models.EventProcessed || e.Attempts != 1 {
		t.Fatalf("the refund's event is %+v", e)
	}

	expect(t, a.do(request{method: http.MethodPut, path: devOutage, cookie: sam, body: map[string]any{"on": true}}),
		http.StatusNoContent, "")
	expect(t, a.do(request{method: http.MethodPost, path: devPayments + number + "/events", cookie: sam,
		body: map[string]any{"kind": devpay.SimulateDispute}}), http.StatusNoContent, "")
	disputed := a.standInEvent("charge.dispute.created")
	if disputed.Status != models.EventPending || disputed.Attempts != 1 ||
		disputed.LastError != "The payment provider could not be reached." {
		t.Fatalf("the dispute's event, the stand-in out of reach, is %+v", disputed)
	}
	for _, want := range []int{1, 1, 0} {
		rec := a.do(request{method: http.MethodPost, path: devTries, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if got := decode[triesBody](t, rec); got.Tried != want {
			t.Fatalf("hurried, %d tried, want %d", got.Tried, want)
		}
	}
	if e := a.standInEvent("charge.dispute.created"); e.Status != models.EventFailed || e.Attempts != 3 {
		t.Fatalf("out of tries, the dispute's event is %+v", e)
	}
	if got := page(); got.Status != models.PaymentPartRefunded {
		t.Fatalf("the dispute not applied, the payment is %+v", got)
	}

	expect(t, a.do(request{method: http.MethodPut, path: devOutage, cookie: sam, body: map[string]any{"on": false}}),
		http.StatusNoContent, "")
	rec := a.do(request{method: http.MethodPost, path: eventsPath + "/" + disputed.EventID + "/replays", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[paymentEventDetailBody](t, rec); got.Status != models.EventProcessed {
		t.Fatalf("replayed, the dispute's event is %s", rec.Body)
	}
	if got := page(); got.Status != models.PaymentDisputed || got.keptForDisputes() != "1500 USD" {
		t.Fatalf("the dispute applied, the payment is %+v, the stand-in keeping %s for it", got, got.keptForDisputes())
	}

	expect(t, a.do(request{method: http.MethodPost, path: devPayments + number + "/events", cookie: sam,
		body: map[string]any{"kind": devpay.SimulateDisputeLost}}), http.StatusNoContent, "")
	got := page()
	if got.Status != models.PaymentRefunded || len(got.Refunds) != 2 || got.Refunds[1].Reason != models.RefundDisputeLost ||
		got.Refunds[0].Amount+got.Refunds[1].Amount != got.Amount+got.Fee || got.Refundable != 0 ||
		got.keptForDisputes() != "1500 USD" {
		t.Fatalf("the dispute lost, the payment is %+v", got)
	}
	if e := a.standInEvent("charge.dispute.closed"); e.Status != models.EventProcessed {
		t.Fatalf("the dispute's end is %+v", e)
	}
	expect(t, a.do(request{method: http.MethodPost, path: devPayments + number + "/events", cookie: sam,
		body: map[string]any{"kind": devpay.SimulateDisputeWon}}), http.StatusConflict, "")

	// The card holder's bank decides for the business after all: the loss
	// stays on the payment's page, reversed today, and what it took is the
	// payment's again, to refund; the stand-in keeps its fee, as Stripe
	// does outside Mexico.
	expect(t, a.do(request{method: http.MethodPost, path: devPayments + number + "/events", cookie: sam,
		body: map[string]any{"kind": devpay.SimulateDisputeReversed}}), http.StatusNoContent, "")
	got = page()
	if got.Status != models.PaymentPartRefunded || len(got.Refunds) != 2 || got.Refunds[0].ReversedOn != "" ||
		got.Refunds[1].Reason != models.RefundDisputeLost || got.Refunds[1].ReversedOn == "" ||
		got.Refunds[1].ReversedOn < got.Refunds[1].RefundedOn ||
		got.Refundable+got.RefundableFee != got.Amount+got.Fee-got.Refunds[0].Amount ||
		got.keptForDisputes() != "1500 USD" {
		t.Fatalf("the loss reversed, the payment is %+v", got)
	}
	if e := a.standInEvent("charge.dispute.funds_reinstated"); e.Status != models.EventProcessed {
		t.Fatalf("the money back is %+v", e)
	}
	expect(t, a.do(request{method: http.MethodPost, path: devPayments + number + "/events", cookie: sam,
		body: map[string]any{"kind": devpay.SimulateDisputeReversed}}), http.StatusConflict, "")
}

// A bank payment still clearing clears from the dashboard, as its bank would
// days later, and the invoice it brought all of is paid; another, returned,
// leaves its invoice owed again. Each is one the stand-in forgot, as it
// forgets everything when the server stops, and records again from what the
// payment was.
func TestTheStandInsDashboardAnswersForTheBank(t *testing.T) {
	for _, tt := range []struct {
		kind            string
		payment, status string
		paid            bool
	}{
		{devpay.SimulateClear, models.PaymentSucceeded, models.InvoicePaid, true},
		{devpay.SimulateReturn, models.PaymentFailed, models.InvoiceDue, false},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			a := standIn(t)
			sam := billing(t, a)
			a.intake()
			sent := sentDraft(t, a, sam)
			// A bank payment for all of it, started, as the Pay page starts one.
			var inv models.Invoice
			if err := a.db.Where("number = ?", sent.Number).Take(&inv).Error; err != nil {
				t.Fatal(err)
			}
			now := time.Now().UTC()
			p := models.Payment{
				Number: payNumber("0001"), CustomerID: inv.CustomerID, Status: models.PaymentPending,
				Method: models.MethodBankAccount, Amount: inv.Total, Currency: inv.Currency,
				ReceivedOn: now.Format(time.DateOnly), Provider: devpay.Name, ProviderPayment: "pi_dev_forgotten",
				BankName: "TEST BANK", Last4: "6789", CreatedAt: now, UpdatedAt: now,
			}
			if err := a.db.Create(&p).Error; err != nil {
				t.Fatal(err)
			}
			for _, row := range []any{
				&models.PaymentAllocation{PaymentID: p.ID, InvoiceID: inv.ID, Amount: inv.Total},
				&models.PaymentTry{
					Reference: "forgotten", CustomerID: inv.CustomerID, Status: models.TryProcessing,
					Method: models.MethodBankAccount, Amount: inv.Total, Currency: inv.Currency, Provider: devpay.Name,
					ProviderPayment: "pi_dev_forgotten", PaymentID: &p.ID, CreatedAt: now, UpdatedAt: now,
				},
			} {
				if err := a.db.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := a.db.Model(&inv).Update("amount_clearing", inv.Total).Error; err != nil {
				t.Fatal(err)
			}

			expect(t, a.do(request{method: http.MethodPost, path: devPayments + p.Number + "/events", cookie: sam,
				body: map[string]any{"kind": tt.kind}}), http.StatusNoContent, "")
			if err := a.db.Take(&p, p.ID).Error; err != nil || p.Status != tt.payment {
				t.Errorf("the payment is %s, %v", p.Status, err)
			}
			if err := a.db.Take(&inv, inv.ID).Error; err != nil || inv.Status != tt.status || inv.AmountClearing != 0 ||
				(inv.AmountPaid == inv.Total) != tt.paid {
				t.Errorf("the invoice is %s, paid %d, clearing %d, %v", inv.Status, inv.AmountPaid, inv.AmountClearing, err)
			}
		})
	}
}

// The dashboard refuses what it cannot do: a payment nobody paid through the
// stand-in, one there is no such payment, something it does not do, and a
// refund of more than is left.
func TestWhatTheStandInsDashboardRefuses(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	a.intake()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(100, sent.Number, 100)}), http.StatusCreated, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
		body: paying(sent.Number, cardPays)}), http.StatusCreated, "")
	byHand, online := payNumber("0001"), payNumber("0002")

	for _, tt := range []struct {
		name, number string
		body         map[string]any
		status       int
		code         string
	}{
		{"paid by hand", byHand, map[string]any{"kind": devpay.SimulateRefund}, http.StatusConflict, "conflict"},
		{"no such payment", payNumber("0099"), map[string]any{"kind": devpay.SimulateRefund}, http.StatusNotFound, "not_found"},
		{"something it doesn't do", online, map[string]any{"kind": "autopay"}, http.StatusUnprocessableEntity, "validation_failed"},
		{"more than is left", online, map[string]any{"kind": devpay.SimulateRefund, "amount": sent.Balance},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"not JSON", online, nil, http.StatusUnprocessableEntity, "validation_failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := request{method: http.MethodPost, path: devPayments + tt.number + "/events", cookie: sam, body: tt.body}
			if tt.body == nil {
				req.raw = []byte("{")
			}
			expect(t, a.do(req), tt.status, tt.code)
		})
	}
	expect(t, a.do(request{method: http.MethodPut, path: devOutage, cookie: sam, raw: []byte("{")}),
		http.StatusUnprocessableEntity, "validation_failed")
}

// The dashboard is for whoever holds the provider's keys, an Admin, and
// hurrying the events' tries for whoever may replay one, Billing too; nobody
// signed out reaches either.
func TestWhoUsesTheStandInsDashboard(t *testing.T) {
	a := standIn(t)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	a.member("pking", "Pat King", models.RoleViewer, patPassword)
	lee := a.signIn("lchen", leePassword, computerUA)
	pat := a.signIn("pking", patPassword, computerUA)
	for _, tt := range []struct {
		name   string
		req    request
		status int
	}{
		{"Billing at the dashboard", request{method: http.MethodPost, path: devPayments + payNumber("0001") + "/events", cookie: lee,
			body: map[string]any{"kind": devpay.SimulateDispute}}, http.StatusForbidden},
		{"Billing at the outage", request{method: http.MethodPut, path: devOutage, cookie: lee, body: map[string]any{"on": true}},
			http.StatusForbidden},
		{"Billing hurrying", request{method: http.MethodPost, path: devTries, cookie: lee}, http.StatusOK},
		{"a Viewer hurrying", request{method: http.MethodPost, path: devTries, cookie: pat}, http.StatusForbidden},
		{"nobody at the outage", request{method: http.MethodPut, path: devOutage, body: map[string]any{"on": true}},
			http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if rec := a.do(tt.req); rec.Code != tt.status {
				t.Fatalf("%s %s = %d %s, want %d", tt.req.method, tt.req.path, rec.Code, rec.Body, tt.status)
			}
		})
	}
}

// A database that fails while the dashboard has the events tried, or while
// their tries are hurried, is a 500 that says nothing of why; the event the
// dashboard made is kept, for the worker to try.
func TestTheStandInsDashboardWhenTheDatabaseFails(t *testing.T) {
	holding := testsupport.Fault{Op: testsupport.Update, Table: "payment_events"}
	t.Run("trying what it made", func(t *testing.T) {
		a := standIn(t)
		sam := billing(t, a)
		kestrel := a.kestrelSignedIn()
		a.intake()
		sent := sentDraft(t, a, sam)
		expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: kestrel,
			body: paying(sent.Number, cardPays)}), http.StatusCreated, "")
		testsupport.Fail(t, a.db, holding)
		failed(t, a.do(request{method: http.MethodPost, path: devPayments + payNumber("0001") + "/events", cookie: sam,
			body: map[string]any{"kind": devpay.SimulateRefund}}))
		if e := a.standInEvent("charge.refunded"); e.Status != models.EventPending || e.Attempts != 0 {
			t.Fatalf("the refund's event is %+v, want it kept for the worker", e)
		}
	})
	t.Run("hurrying", func(t *testing.T) {
		a := standIn(t)
		a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
		sam := a.signIn("sortiz", samPassword, computerUA)
		testsupport.Fail(t, a.db, holding)
		failed(t, a.do(request{method: http.MethodPost, path: devTries, cookie: sam}))
	})
}
