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
	"net/http"
	"reflect"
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
	svc, harbor, saved, _ := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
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
		!waiting.Asked || waiting.AfterLast != "uncollectible" || waiting.Paused || waiting.Method == nil ||
		waiting.Method.ID != saved.ID || waiting.Amount != 128780 || waiting.Fee != 3780 {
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

	// Paused, with the card it charged gone, there is no card to say.
	w.setAutopay(t, harbor, map[string]any{"autopay": models.AutopayPaused})
	if err := w.db.Delete(&models.PaymentMethod{}, visa.ID).Error; err != nil {
		t.Fatal(err)
	}
	if paused := look(); !paused.Paused || paused.Method != nil || paused.Fee != 0 {
		t.Errorf("paused: %+v", paused)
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

// Typing an invoice's number in admin's search box finds autopay's tries
// the bank declined against it, the latest first, the latest with the
// invoice's next try; typing what no invoice's number holds, or nothing,
// finds none. The next tries are those of the invoices autopay retries.
func TestSearchingAutopayTries(t *testing.T) {
	w := newWorld(t)
	svc, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	other := w.invoice(t, w.customer(t, "Osprey Outfitters", "USD"), "INV-2026-0435", 40000, "2027-01-08")
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	w.clock = now.Add(24 * time.Hour)
	if _, err := svc.TryNow(t.Context(), sam, "INV-2026-0434"); err == nil {
		t.Fatal("tried now, and the card paid")
	}

	found, err := svc.SearchTries(t.Context(), " 0434 ", 3)
	if err != nil || found.Total != 2 || len(found.Tries) != 2 {
		t.Fatalf("found %+v, %v", found, err)
	}
	if latest, first := found.Tries[0], found.Tries[1]; latest.Attempt != 2 || latest.Invoice != "INV-2026-0434" ||
		latest.Customer.Slug != "harbor-pine-dental" || latest.Next != "2026-12-15" || latest.By != "Sam Ortiz" ||
		first.Attempt != 1 || first.Next != "" || first.Reason != "Your card has insufficient funds." {
		t.Errorf("found %+v", found.Tries)
	}
	if one, err := svc.SearchTries(t.Context(), "inv-2026-0434", 1); err != nil || one.Total != 2 ||
		len(one.Tries) != 1 || one.Tries[0].Attempt != 2 {
		t.Errorf("one of them: %+v, %v", one, err)
	}
	for _, text := range []string{"0435", "ATT-1", "  "} {
		if none, err := svc.SearchTries(t.Context(), text, 3); err != nil || none.Total != 0 || none.Tries == nil ||
			len(none.Tries) != 0 {
			t.Errorf("%q found %+v, %v", text, none, err)
		}
	}

	if next := svc.NextTries([]models.Invoice{w.reread(t, inv), w.reread(t, other)}); len(next) != 1 ||
		next[inv.ID] != "2026-12-15" {
		t.Errorf("next tries %v", next)
	}
}

// Home lists the invoices still owed that autopay could not charge: those
// it is retrying, the soonest next try first, one the retry days set now
// leave no try for last among them, then those it gave up on after the last
// try, the latest given up first, each with what is still owed of it and
// whether autopay is paused for its customer. One given up on is left out
// while its customer's cancelled subscription runs to its end, but not once
// it has ended, nor while autopay still retries it; one waiting for its day,
// one paid and one void are none of them. Nor is one it was retrying whose
// customer it charges nothing now, until it charges them again.
func TestTheInvoicesAutopayIsFailingToCharge(t *testing.T) {
	w := newWorld(t)
	svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	failing := func() []payments.FailingInvoice {
		t.Helper()
		got, err := svc.FailingInvoices(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := failing(); got == nil || len(got) != 0 {
		t.Fatalf("with one invoice waiting for its day: %+v", got)
	}

	w.setAutopay(t, harbor, map[string]any{"autopay": models.AutopayPaused})
	osprey := w.customer(t, "Osprey Outfitters", "USD")
	visa := w.save(t, svc, osprey, models.MethodCard, card(cardPays))
	w.setAutopay(t, osprey, map[string]any{"autopay": models.AutopayOn, "autopay_method_id": visa.ID})
	backups := w.subscribe(t, harbor, "Backups", models.SubscriptionActive)
	w.cancelled(t, backups.ID)
	hosting := w.subscribe(t, osprey, "Hosting", models.SubscriptionActive)
	w.chargesItself(t, hosting.ID, true)
	w.cancelled(t, hosting.ID)
	old := w.subscribe(t, harbor, "Old hosting", models.SubscriptionEnded)
	w.cancelled(t, old.ID)
	state := func(inv models.Invoice, set map[string]any) {
		t.Helper()
		if err := w.db.Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(set).Error; err != nil {
			t.Fatal(err)
		}
	}
	tried := func(state string, tries int, first, last string) map[string]any {
		return map[string]any{
			"autopay_state": state, "autopay_tries": tries, "autopay_first_on": first, "autopay_last_on": last,
		}
	}
	state(inv, tried(models.AutopayRetrying, 2, "2026-12-08", "2026-12-11"))
	state(w.invoice(t, osprey, "INV-2026-0440", 40000, "2027-01-08"),
		tried(models.AutopayRetrying, 1, "2026-12-09", "2026-12-09"))
	state(w.invoice(t, osprey, "INV-2026-0441", 30000, "2027-01-02"),
		tried(models.AutopayRetrying, 4, "2026-11-20", "2026-12-04"))
	kept := w.invoice(t, harbor, "INV-2026-0442", 125000, "2026-12-01")
	state(kept, tried(models.AutopayKeptDue, 4, "2026-11-01", "2026-12-05"))
	state(kept, map[string]any{"amount_paid": 25000})
	ended := w.invoice(t, harbor, "INV-2026-0443", 95000, "2026-12-20")
	state(ended, tried(models.AutopayUncollectible, 4, "2026-11-10", "2026-12-07"))
	state(ended, map[string]any{"subscription_id": old.ID})
	given := w.invoice(t, harbor, "INV-2026-0444", 95000, "2026-12-20")
	state(given, tried(models.AutopayKeptDue, 4, "2026-11-10", "2026-12-08"))
	state(given, map[string]any{"subscription_id": backups.ID})
	cancelled := w.invoice(t, osprey, "INV-2026-0445", 95000, "2027-01-09")
	state(cancelled, tried(models.AutopayRetrying, 1, "2026-12-10", "2026-12-10"))
	state(cancelled, map[string]any{"subscription_id": hosting.ID})
	state(w.invoice(t, harbor, "INV-2026-0446", 95000, "2027-01-09"),
		map[string]any{"autopay_state": models.AutopayWaiting, "autopay_on": "2026-12-12"})
	void := w.invoice(t, harbor, "INV-2026-0447", 95000, "2027-01-09")
	state(void, tried(models.AutopayRetrying, 1, "2026-12-10", "2026-12-10"))
	state(void, map[string]any{"status": models.InvoiceVoid})
	paid := w.invoice(t, harbor, "INV-2026-0448", 95000, "2027-01-09")
	state(paid, tried(models.AutopayKeptDue, 4, "2026-11-10", "2026-12-09"))
	state(paid, map[string]any{"status": models.InvoicePaid, "amount_paid": 95000})

	harborIs := func(number string, amount int64, state string, tries int, next string) payments.FailingInvoice {
		return payments.FailingInvoice{
			Number: number, Slug: "harbor-pine-dental", Customer: "Harbor Pine Dental", Currency: "USD",
			Amount: amount, State: state, Tries: tries, Next: next, Paused: true,
		}
	}
	ospreyIs := func(number string, amount int64, tries int, next string) payments.FailingInvoice {
		return payments.FailingInvoice{
			Number: number, Slug: "osprey-outfitters", Customer: "Osprey Outfitters", Currency: "USD",
			Amount: amount, State: models.AutopayRetrying, Tries: tries, Next: next,
		}
	}
	want := []payments.FailingInvoice{
		ospreyIs("INV-2026-0440", 40000, 1, "2026-12-12"),
		ospreyIs("INV-2026-0445", 95000, 1, "2026-12-13"),
		ospreyIs("INV-2026-0441", 30000, 4, ""),
		harborIs("INV-2026-0443", 95000, models.AutopayUncollectible, 4, ""),
		harborIs("INV-2026-0442", 100000, models.AutopayKeptDue, 4, ""),
	}
	if got := failing(); !reflect.DeepEqual(got, want) {
		t.Fatalf("failing:\n%+v\nwant\n%+v", got, want)
	}

	w.setAutopay(t, harbor, map[string]any{"autopay": models.AutopayOn})
	if got := failing(); len(got) != len(want)+1 || got[2].Number != "INV-2026-0434" || got[2].Next != "2026-12-15" ||
		got[2].Paused {
		t.Errorf("with autopay charging Harbor again: %+v", got)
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
	failing := func(svc *payments.Service) error {
		_, err := svc.FailingInvoices(t.Context())
		return err
	}
	searching := func(svc *payments.Service) error {
		_, err := svc.SearchTries(t.Context(), "0434", 3)
		return err
	}
	declined := func(svc *payments.Service) error {
		_, err := svc.DeclinedTry(t.Context(), "INV-2026-0434", 1)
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
		{"the card it charges", cardInsufficient, fault(testsupport.Query, "payment_methods", 0), look,
			"find the method autopay charges"},
		{"where it stands", cardInsufficient, fault(testsupport.Query, "payment_methods", 1), look,
			"find the method autopay charges"},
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
		{"whose they are", cardInsufficient, fault(testsupport.Query, "customers", 1), list,
			"find whose invoices autopay tried"},
		{"what it charges them", cardInsufficient, fault(testsupport.Query, "payment_methods", 0), list,
			"find the method autopay charges"},
		{"searching them", cardInsufficient, fault(testsupport.Query, "payment_tries", 0), searching,
			"count autopay's failed tries"},
		{"the invoices failing", cardInsufficient, fault(testsupport.Query, "invoices", 0), failing,
			"find the invoices autopay is failing to charge"},
		{"whose invoices are failing", cardInsufficient, fault(testsupport.Query, "customers", 0), failing,
			"find whose invoices autopay is failing to charge"},
		{"what it charges those failing", cardInsufficient, fault(testsupport.Query, "payment_methods", 0), failing,
			"find the method autopay charges"},
		{"where it stands with those failing", cardInsufficient, fault(testsupport.Query, "payment_methods", 1), failing,
			"find the method autopay charges"},
		{"a declined try's invoice", cardInsufficient, fault(testsupport.Query, "invoices", 0), declined,
			"find invoice INV-2026-0434"},
		{"the declined try", cardInsufficient, fault(testsupport.Query, "payment_tries", 0), declined,
			"find autopay's try 1 at INV-2026-0434"},
		{"where autopay is with its invoice", cardInsufficient, fault(testsupport.Query, "customers", 0), declined,
			"find the customer of INV-2026-0434"},
		// A try is named by its number at the invoice, and once found, by
		// the ID the database gave it, which %d stands for.
		{"the card it charged", cardInsufficient, fault(testsupport.Query, "payment_methods", 2), declined,
			"find the card autopay's try %d charged"},
		{"the email it sent", cardInsufficient, fault(testsupport.Query, "emails", 0), declined,
			"find the email that said autopay's try %d failed"},
		{"what the provider said of it", cardInsufficient, fault(testsupport.Query, "payment_events", 0), declined,
			"read what the payment provider said of autopay's try %d"},
		{"what the trail said of it", cardInsufficient, fault(testsupport.Query, "activity", 0), declined,
			"read what the trail said of autopay's try %d"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, _, _, _ := w.autopaid(t, stand(), models.MethodCard, card(tt.number))
			if _, err := svc.ChargeAutopay(t.Context(), "2026-12-08", false); err != nil {
				t.Fatal(err)
			}
			says := tt.says
			if strings.Contains(says, "%d") {
				says = fmt.Sprintf(says, w.autopayTries(t)[0].ID)
			}
			testsupport.Fail(t, w.db, tt.fault)
			if err := tt.read(svc); err == nil || !strings.Contains(err.Error(), says) {
				t.Errorf("got %v, want it to say %q", err, says)
			}
		})
	}
}
