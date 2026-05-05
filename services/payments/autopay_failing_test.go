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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// Staff see where autopay is with an invoice: waiting for its day with no
// tries, a try under way while the provider has not answered, then each try
// it made, with what it charged, the card fee with it, the bank's words for
// one declined and who tried it now, the next try's day while it retries,
// and how many tries there are in all. A try given up unanswered is no try.
// Once a try goes through, it names the payment it made, and there is no
// next try. An invoice that is not there is not found.
func TestAnInvoicesAutopay(t *testing.T) {
	w := newWorld(t)
	svc, harbor, _, _ := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	look := func() *payments.InvoiceAutopay {
		t.Helper()
		got, err := svc.InvoiceAutopay(t.Context(), " INV-2026-0434 ")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	waiting := look()
	if waiting.Number != "INV-2026-0434" || waiting.Customer.ID != harbor.ID || waiting.State != models.AutopayWaiting ||
		waiting.On != "2026-12-08" || waiting.Next != "" || waiting.Of != 4 || len(waiting.Tries) != 0 ||
		!waiting.Asked || waiting.AfterLast != "uncollectible" {
		t.Fatalf("waiting: %+v", waiting)
	}

	away := stand()
	away.payErr = provider.ErrUnavailable
	pass(t, w.through(away), "2026-12-08", payments.AutopayPass{})
	if asking := look(); len(asking.Tries) != 1 || asking.Tries[0].Status != models.TryStarted {
		t.Fatalf("asking: %+v", asking)
	}

	w.clock = now.Add(24 * time.Hour)
	pass(t, svc, "2026-12-09", payments.AutopayPass{Tried: 1, Declined: 1})
	_, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
	refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed,
		"Your card has insufficient funds. Nothing was charged.")
	retrying := look()
	if retrying.State != models.AutopayRetrying || retrying.Next != "2026-12-16" || retrying.Of != 4 ||
		len(retrying.Tries) != 2 {
		t.Fatalf("retrying: %+v", retrying)
	}
	first := retrying.Tries[0]
	if first.Attempt != 1 || first.Status != models.TryFailed || first.Amount != 128780 || first.Fee != 3780 ||
		first.Currency != "USD" || first.Method != models.MethodCard || first.CardBrand != "visa" ||
		first.Last4 != "9995" || first.Code != "insufficient_funds" ||
		first.Reason != "Your card has insufficient funds." || first.By != "" || first.Payment != "" ||
		!first.At.Equal(w.clock) {
		t.Errorf("the first try: %+v", first)
	}
	if second := retrying.Tries[1]; second.Attempt != 2 || second.By != "Sam Ortiz" {
		t.Errorf("the second try: %+v", second)
	}

	failed, err := svc.FailedTries(t.Context(), 10, 0)
	if err != nil || failed.Total != 2 || len(failed.Items) != 2 {
		t.Fatalf("failed: %+v, %v", failed, err)
	}
	latest, older := failed.Items[0], failed.Items[1]
	if latest.Attempt != 2 || latest.Invoice != "INV-2026-0434" || latest.Customer.Slug != "harbor-pine-dental" ||
		latest.Next != "2026-12-16" || older.Attempt != 1 || older.Next != "" || older.Reason == "" {
		t.Errorf("failed tries: %+v", failed.Items)
	}
	paged, err := svc.FailedTries(t.Context(), 1, 1)
	if err != nil || paged.Total != 2 || len(paged.Items) != 1 || paged.Items[0].Attempt != 1 {
		t.Errorf("the second page: %+v, %v", paged, err)
	}

	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	w.setAutopay(t, harbor, map[string]any{"autopay_method_id": visa.ID})
	out, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
	if err != nil || out.Payment == nil {
		t.Fatalf("try now: %+v, %v", out, err)
	}
	charged := look()
	if charged.State != models.AutopayCharged || charged.Next != "" || len(charged.Tries) != 3 ||
		charged.Tries[2].Status != models.TrySucceeded || charged.Tries[2].Last4 != "4242" ||
		charged.Tries[2].Payment != out.Payment.Payment.Number || charged.Tries[2].Code != "" {
		t.Errorf("charged: %+v", charged)
	}
	if failed, err := svc.FailedTries(t.Context(), 10, 0); err != nil || failed.Total != 2 ||
		failed.Items[0].Next != "" {
		t.Errorf("failed once charged: %+v, %v", failed, err)
	}

	_, err = svc.InvoiceAutopay(t.Context(), "INV-2026-9999")
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, `There is no invoice "INV-2026-9999".`)
}

// With no failed tries, there are none to list; and an invoice with more
// tries made than Settings › Autopay & retries now has days for counts the
// tries it made.
func TestNoFailedTries(t *testing.T) {
	w := newWorld(t)
	svc, _, _, _ := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	failed, err := svc.FailedTries(t.Context(), 10, 0)
	if err != nil || failed.Total != 0 || failed.Items == nil || len(failed.Items) != 0 {
		t.Fatalf("failed: %+v, %v", failed, err)
	}

	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	w.clock = now.Add(72 * time.Hour)
	pass(t, svc, "2026-12-11", payments.AutopayPass{Tried: 1, Declined: 1})
	w.rules.v.Autopay.RetryDays = ""
	got, err := svc.InvoiceAutopay(t.Context(), "INV-2026-0434")
	if err != nil || got.Of != 2 || got.Next != "" || len(got.Tries) != 2 {
		t.Errorf("cut short: %+v, %v", got, err)
	}
}

// Each statement reading an invoice's autopay, or autopay's failed tries,
// that fails says what it was doing.
func TestReadingAutopayTriesThatFails(t *testing.T) {
	look := func(svc *payments.Service) error {
		_, err := svc.InvoiceAutopay(t.Context(), "INV-2026-0434")
		return err
	}
	list := func(svc *payments.Service) error {
		_, err := svc.FailedTries(t.Context(), 10, 0)
		return err
	}
	fault := func(op testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: table, After: after}
	}
	tests := []struct {
		name   string
		number string
		fault  testsupport.Fault
		read   func(*payments.Service) error
		says   string
	}{
		{"the invoice", cardInsufficient, fault(testsupport.Query, "invoices", 0), look, "find invoice INV-2026-0434"},
		{"its customer", cardInsufficient, fault(testsupport.Query, "customers", 0), look,
			"find the customer of INV-2026-0434"},
		{"its tries", cardInsufficient, fault(testsupport.Query, "payment_tries", 0), look,
			"find autopay's tries at INV-2026-0434"},
		{"the payments they made", cardPays, fault(testsupport.Query, "payments", 0), look,
			"find the payments autopay's tries made"},
		{"counting the failed", cardInsufficient, fault(testsupport.Query, "payment_tries", 0), list,
			"count autopay's failed tries"},
		{"listing them", cardInsufficient, fault(testsupport.Query, "payment_tries", 1), list,
			"list autopay's failed tries"},
		{"the invoices tried", cardInsufficient, fault(testsupport.Query, "payment_try_invoices", 0), list,
			"find the invoices autopay tried"},
		{"reading them", cardInsufficient, fault(testsupport.Query, "invoices", 0), list,
			"read the invoices autopay tried"},
		{"whose they are", cardInsufficient, fault(testsupport.Query, "customers", 0), list,
			"find whose invoices autopay tried"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, _, _, _ := w.autopaid(t, stand(), models.MethodCard, card(tt.number))
			if _, err := svc.ChargeAutopay(t.Context(), "2026-12-08", false); err != nil {
				t.Fatal(err)
			}
			testsupport.Fail(t, w.db, tt.fault)
			if err := tt.read(svc); err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("got %v, want it to say %q", err, tt.says)
			}
		})
	}
}
