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
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
)

// paidByPayPal is Kestrel Law paying the invoice Sam sent with PayPal in the
// portal, with PayPal's fee of 3.5% on it, PayPal's events delivered to the
// server's own address for them and applied: the payment's number, the
// invoice's number and total, and PayPal's fee.
func paidByPayPal(t *testing.T, a *api, sam *http.Cookie) (number, invoice string, total, fee int64) {
	t.Helper()
	a.palIntake()
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/payments", cookie: sam,
		body: map[string]any{"paypal_fee": true, "paypal_fee_percent": 3.5}}), http.StatusOK, "")
	token, ref := opensPayPal(t, a, "/api/v1/portal/payments", kestrel, map[string]any{
		"invoices": []string{sent.Number}, "amount": 0, "method": models.MethodPayPal,
	})
	a.answer(token, devpaypal.AnswerApprove, "maya@kestrel.example")
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments/" + ref + "/returns", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	a.palApplied(sam)
	return decode[triedBody](t, rec).Number, sent.Number, sent.Total, (sent.Total*350 + 5_000) / 10_000
}

// palApplied waits for the events PayPal's stand-in sent to be taken in, and
// has them applied, as the worker would.
func (a *api) palApplied(sam *http.Cookie) {
	a.t.Helper()
	if err := a.pal.Flush(a.t.Context()); err != nil {
		a.t.Fatal(err)
	}
	expect(a.t, a.do(request{method: http.MethodPost, path: devTries, cookie: sam}), http.StatusOK, "")
}

// A PayPal payment goes back through PayPal from its page: part of it with
// PayPal's fee in the same share, then the rest. PayPal's event of each
// finds it recorded already. The invoice it paid names the PayPal account
// it came from, which a refund from the invoice's page goes back to.
func TestRefundingAPayPalPaymentThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	number, invoice, total, fee := paidByPayPal(t, a, sam)
	path := "/api/v1/admin/payments/" + number

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + invoice, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Payments []struct {
			Number     string `json:"number"`
			PayerEmail string `json:"payer_email"`
		} `json:"payments"`
	}](t, rec).Payments; len(got) != 1 || got[0].Number != number || got[0].PayerEmail != "maya@kestrel.example" {
		t.Fatalf("the invoice's payments: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[refundedBody](t, rec); got.Method != models.MethodPayPal || got.Refundable != total+fee ||
		got.RefundableFee != fee {
		t.Fatalf("before any refund: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: path + "/refunds", cookie: sam,
		body: map[string]any{"amount": 5000, "fee": true, "reason": "customer_asked"}})
	expect(t, rec, http.StatusCreated, "")
	got := decode[refundedBody](t, rec)
	if got.Status != models.PaymentPartRefunded || len(got.Refunds) != 1 || got.Refunds[0].Amount != 5000 ||
		got.Refunds[0].Fee <= 0 || got.Refunds[0].RefundedBy != "Sam Ortiz" {
		t.Fatalf("part refunded: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: path + "/refunds", cookie: sam,
		body: map[string]any{"amount": got.Refundable, "fee": true, "reason": "billed_by_mistake"}})
	expect(t, rec, http.StatusCreated, "")
	if got := decode[refundedBody](t, rec); got.Status != models.PaymentRefunded || got.Refundable != 0 ||
		len(got.Refunds) != 2 {
		t.Fatalf("refunded in full: %s", rec.Body)
	}

	a.palApplied(sam)
	var events []models.PaymentEvent
	if err := a.db.Where("event_type = ?", paypal.EventCaptureRefunded).Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := a.db.Model(&models.Refund{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Status != models.EventProcessed || events[1].Status != models.EventProcessed ||
		n != 2 {
		t.Errorf("PayPal's events %+v; %d refunds", events, n)
	}
}

// A credit note's credit goes back through a payment made with PayPal, to
// the PayPal account it came from, which its page names; PayPal's event of
// the refund finds it recorded already.
func TestRefundingACreditNoteToAPayPalPaymentThroughTheAPI(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	number, _, _, _ := paidByPayPal(t, a, sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "reason": "Site down a day", "amount": 5000}})
	expect(t, rec, http.StatusCreated, "")
	note := decode[refundedNoteBody](t, rec).Number

	type paid struct {
		Number     string `json:"number"`
		Method     string `json:"method"`
		Online     bool   `json:"online"`
		PayerEmail string `json:"payer_email"`
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + note, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	want := paid{Number: number, Method: models.MethodPayPal, Online: true, PayerEmail: "maya@kestrel.example"}
	if got := decode[struct {
		Back *struct {
			Payment paid  `json:"payment"`
			Amount  int64 `json:"amount"`
		} `json:"back"`
	}](t, rec).Back; got == nil || got.Payment != want || got.Amount < 5000 {
		t.Fatalf("its page: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/" + note + "/refund", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Status  string `json:"status"`
		Refunds []struct {
			Amount  int64 `json:"amount"`
			Payment paid  `json:"payment"`
		} `json:"refunds"`
	}](t, rec); got.Status != models.CreditNoteRefunded || len(got.Refunds) != 1 || got.Refunds[0].Amount != 5000 ||
		got.Refunds[0].Payment != want {
		t.Fatalf("refunded: %s", rec.Body)
	}

	a.palApplied(sam)
	var e models.PaymentEvent
	if err := a.db.Where("event_type = ?", paypal.EventCaptureRefunded).Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if n := a.rows(&models.Refund{}); e.Status != models.EventProcessed || n != 1 {
		t.Errorf("PayPal's event %+v; %d refunds", e, n)
	}
}

// The development dashboard does to a PayPal payment what PayPal's own
// pages would: a refund there is recorded as one PayPal made, and a dispute
// marks the payment disputed, which Home lists, by PayPal's stand-in. A
// bank's answer is nothing PayPal gives, and nothing of a disputed payment
// can be refunded there.
func TestThePayPalStandInsDashboard(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	number, _, _, _ := paidByPayPal(t, a, sam)
	events := devPayments + number + "/events"
	page := func() refundedBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[refundedBody](t, rec)
	}

	expect(t, a.do(request{method: http.MethodPost, path: events, cookie: sam,
		body: map[string]any{"kind": devpay.SimulateRefund, "amount": 1000}}), http.StatusNoContent, "")
	if got := page(); got.Status != models.PaymentPartRefunded || len(got.Refunds) != 1 || got.Refunds[0].Amount != 1000 ||
		got.Refunds[0].Reason != models.RefundAtProvider || got.Refunds[0].RefundedBy != "PayPal stand-in" {
		t.Fatalf("refunded at PayPal, the payment is %+v", got)
	}

	expect(t, a.do(request{method: http.MethodPost, path: events, cookie: sam,
		body: map[string]any{"kind": devpay.SimulateClear}}), http.StatusUnprocessableEntity, "validation_failed")

	expect(t, a.do(request{method: http.MethodPost, path: events, cookie: sam,
		body: map[string]any{"kind": devpay.SimulateDispute}}), http.StatusNoContent, "")
	if got := page(); got.Status != models.PaymentDisputed {
		t.Fatalf("disputed at PayPal, the payment is %+v", got)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[homeBody](t, rec).Attention.Disputed; len(got) != 1 || got[0].Number != number ||
		got[0].Provider != devpaypal.Name {
		t.Errorf("Home lists %+v", got)
	}
	expect(t, a.do(request{method: http.MethodPost, path: events, cookie: sam,
		body: map[string]any{"kind": devpay.SimulateRefund}}), http.StatusConflict, "conflict")
}
