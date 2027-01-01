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
	"net/http"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// Payments' figures count the tries the bank declined, everybody's or one
// customer's. Each has a page of its own, by its invoice's number and its
// number there: the try as staff see it, the invoice it was at, whether it
// is the latest, with the invoice's next try then, the day the next try was
// to be when it was declined, as the customer was told, the card it charged
// as it is saved now, the email that told the customer, and what the
// payment provider said of it. An entry in the trail that is not autopay's
// own words says nothing of it. A try that went through, one that is not
// there, and an invoice that is not there are not found; and once the card
// is removed, there is none to say.
func TestADeclinedTry(t *testing.T) {
	w := newWorld(t)
	svc, harbor, saved, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	if _, err := svc.TryNow(t.Context(), sam, "INV-2026-0434"); err == nil {
		t.Fatal("trying now went through")
	}
	// The two count on Payments' Failed tab, everybody's and Harbor's alike,
	// and nobody else's.
	for slug, want := range map[string]int64{"": 2, "harbor-pine-dental": 2, "nobody-at-all": 0} {
		if f, err := svc.Figures(t.Context(), slug); err != nil || f.Failed != want {
			t.Errorf("the figures of %q: %+v, %v", slug, f, err)
		}
	}
	look := func(attempt uint64) *payments.DeclinedTry {
		t.Helper()
		got, err := svc.DeclinedTry(t.Context(), " INV-2026-0434 ", attempt)
		if err != nil {
			t.Fatalf("try %d: %v", attempt, err)
		}
		return got
	}

	first := look(1)
	if first.Tried.Attempt != 1 || first.Tried.Status != models.TryFailed || first.Tried.Amount != 128780 ||
		first.Tried.Fee != 3780 || first.Tried.Code != "insufficient_funds" || first.Tried.By != "" ||
		first.Try.FeeRate == 0 || first.Try.Provider != devpay.Name || first.Invoice.ID != inv.ID ||
		first.Number != "INV-2026-0434" || first.Customer.ID != harbor.ID || first.State != models.AutopayRetrying ||
		first.Latest || first.Next != "2026-12-15" || first.Of != 4 || first.Said != "2026-12-11" ||
		first.Charged == nil || first.Charged.ID != saved.ID || len(first.Events) != 0 {
		t.Errorf("the first try: %+v", first)
	}
	if len(first.Emails) != 1 || first.Emails[0].Template != mail.TemplateAutopayFailed ||
		first.Emails[0].ToName != "Dana Whitlock" {
		t.Errorf("the first try's emails: %+v", first.Emails)
	}

	second := look(2)
	e := models.PaymentEvent{
		Provider: devpay.Name, EventID: "evt_declined", EventType: "payment_intent.payment_failed", Kind: "failed",
		Status: models.EventProcessed, OccurredAt: now, ReceivedAt: now, CreatedAt: now, UpdatedAt: now,
		Payload: `{"id":"evt_declined"}`, TryID: &second.Try.ID,
	}
	// An entry about the invoice in the trail's words that are not autopay's
	// says nothing of the try.
	odd := models.Activity{
		OccurredAt: now, ActorKind: "system", ActorName: "BillCycle", Action: payments.ActionAutopayDeclined,
		Details: "not words", SubjectKind: models.SubjectInvoice, SubjectID: &inv.ID,
	}
	for _, row := range []any{&e, &odd} {
		if err := w.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	second = look(2)
	if !second.Latest || second.Tried.By != "Sam Ortiz" || second.Said != "2026-12-15" ||
		second.Next != "2026-12-15" || len(second.Events) != 1 || second.Events[0].EventID != "evt_declined" ||
		len(second.Emails) != 1 {
		t.Errorf("the second try: %+v", second)
	}

	// Once the card is removed, there is none to say.
	if err := w.db.Delete(&models.PaymentMethod{}, saved.ID).Error; err != nil {
		t.Fatal(err)
	}
	if gone := look(1); gone.Charged != nil {
		t.Errorf("with the card removed: %+v", gone.Charged)
	}

	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	w.setAutopay(t, harbor, map[string]any{"autopay_method_id": visa.ID})
	if out, err := svc.TryNow(t.Context(), sam, "INV-2026-0434"); err != nil || out.Payment == nil {
		t.Fatalf("try now: %+v, %v", out, err)
	}
	for _, tt := range []struct {
		name    string
		number  string
		attempt uint64
		says    string
	}{
		{"one that went through", "INV-2026-0434", 3, "Autopay has no failed try 3 at INV-2026-0434."},
		{"one never made", "INV-2026-0434", 4, "Autopay has no failed try 4 at INV-2026-0434."},
		{"one past counting", "INV-2026-0434", 1 << 40, "Autopay has no failed try 1099511627776 at INV-2026-0434."},
		{"an invoice not there", "INV-2026-9999", 1, `There is no invoice "INV-2026-9999".`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.DeclinedTry(t.Context(), tt.number, tt.attempt)
			refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, tt.says)
		})
	}
	// The try that went through leaves the declined ones as they were, but
	// for the invoice's next try, which there is none of now.
	if after := look(2); after.State != models.AutopayCharged || after.Next != "" || after.Said != "2026-12-15" {
		t.Errorf("once charged: %+v", after)
	}
}
