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
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// charges are Settings › Autopay as the tests charge by: a declined charge
// tried again 3, 7 and 14 days after the first try, the customer emailed
// after each and 3 days before each charge, and after the last try the
// invoice marked uncollectible and staff told.
func charges() settings.Autopay {
	return settings.Autopay{
		ChargeOn: "customer", EmailBefore: true, EmailBeforeDays: 3, RetryDays: "3,7,14", EmailFailed: true,
		AfterLast: "uncollectible", TellStaff: true, BankAccounts: true,
	}
}

// at is the afternoon of day, 2006-01-02, in New York, as the tests' clock.
func at(t *testing.T, day string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	return d.Add(20 * time.Hour)
}

// autopaid is Harbor Pine Dental, whose contact is Dana Whitlock, with
// autopay on, charging what token saves by method, for their subscription
// Managed IT, which charges itself; and INV-2026-0434, $1,250.00, the
// subscription's run of December 8, sent that day and waiting for autopay to
// charge it then. It is the service, paying through prov, the customer, the
// saved method and the invoice.
func (w *world) autopaid(t *testing.T, prov payments.Online, method, token string,
) (*payments.Service, models.Customer, models.PaymentMethod, models.Invoice) {
	t.Helper()
	svc := paying(t, w, prov)
	w.rules.v.Autopay = charges()
	harbor := w.customer(t, "Harbor Pine Dental", "USD")
	if err := w.db.Model(&harbor).Update("contact", "Dana Whitlock").Error; err != nil {
		t.Fatal(err)
	}
	m := w.save(t, svc, harbor, method, token)
	if err := w.db.Model(&models.Customer{}).Where("id = ?", harbor.ID).
		Updates(map[string]any{"autopay": models.AutopayOn, "autopay_method_id": m.ID}).Error; err != nil {
		t.Fatal(err)
	}
	sub := w.subscribe(t, harbor, "Managed IT", models.SubscriptionActive)
	if err := w.db.Model(&sub).Update("charge_itself", true).Error; err != nil {
		t.Fatal(err)
	}
	inv := w.invoice(t, harbor, "INV-2026-0434", 125000, "2027-01-07")
	if err := w.db.Model(&inv).Updates(map[string]any{
		"issued_on": "2026-12-08", "subscription_id": sub.ID, "run_on": "2026-12-08", "autopay_on": "2026-12-08",
		"autopay_state": models.AutopayWaiting,
	}).Error; err != nil {
		t.Fatal(err)
	}
	svc.ChargeWith(payments.Charging{AdminPage: site + "/admin"})
	return svc, w.customerNow(t, harbor), m, w.reread(t, inv)
}

// pass is what charging autopay's tries due by the day through came to,
// failing the test unless it came to want.
func pass(t *testing.T, svc *payments.Service, through string, want payments.AutopayPass) {
	t.Helper()
	got, err := svc.ChargeAutopay(t.Context(), through, false)
	if err != nil || got != want {
		t.Fatalf("charging through %s: %+v, %v, want %+v", through, got, err, want)
	}
}

// autopayTries are autopay's tries, the first first.
func (w *world) autopayTries(t *testing.T) []models.PaymentTry {
	t.Helper()
	var out []models.PaymentTry
	if err := w.db.Where("autopay = ?", true).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// mailsOf are the emails queued of template, the first first.
func (w *world) mailsOf(t *testing.T, template string) []mailed {
	t.Helper()
	var out []mailed
	for _, m := range w.outbox(t) {
		if m.Template == template {
			out = append(out, m)
		}
	}
	return out
}

// staffed adds the staff autopay tells when it gives up on an invoice, Ada
// Park, an Admin, and Bo Lind, of Billing; and those it does not tell: Cy
// Moss, who only views, Di Hart, an Admin turned off, Ed Vance, of
// Billing, with no address, and Fay Lund, of Billing, who turned the email
// off in her profile.
func (w *world) staffed(t *testing.T) {
	t.Helper()
	for _, s := range []models.Staff{
		{Username: "ada", Name: "Ada Park", Email: "ada@example.com", Role: models.RoleAdmin},
		{Username: "bo", Name: "Bo Lind", Email: "bo@example.com", Role: models.RoleBilling},
		{Username: "cy", Name: "Cy Moss", Email: "cy@example.com", Role: models.RoleViewer},
		{Username: "di", Name: "Di Hart", Email: "di@example.com", Role: models.RoleAdmin, Disabled: true},
		{Username: "ed", Name: "Ed Vance", Role: models.RoleBilling},
		{Username: "fay", Name: "Fay Lund", Email: "fay@example.com", Role: models.RoleBilling, AutopayNoticesOff: true},
	} {
		s.CreatedAt, s.UpdatedAt = now, now
		if err := w.db.Create(&s).Error; err != nil {
			t.Fatal(err)
		}
	}
}

// texts are the strings of a list an email's parameters were given, which
// come back from the outbox as any.
func texts(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		s, _ := x.(string)
		out = append(out, s)
	}
	return out
}

// Autopay charges an invoice on its day and not before, with nobody there,
// for all it owes and the card fee: the payment is autopay's, made by
// BillCycle, the invoice is paid and marked charged with its try counted, the
// receipt goes to the customer, and nothing is tried again.
func TestAutopayChargesAnInvoiceOnItsDay(t *testing.T) {
	w := newWorld(t)
	var asked []provider.Request
	prov := stand()
	prov.asked = &asked
	svc, harbor, visa, inv := w.autopaid(t, prov, models.MethodCard, card(cardPays))

	pass(t, svc, "2026-12-07", payments.AutopayPass{})
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
	// 3% of $1,250.00, and 30 cents.
	const fee = 3780
	if len(asked) != 1 {
		t.Fatalf("the provider was asked %d times", len(asked))
	}
	if r := asked[0]; !r.OffSession || r.Customer != harbor.ProviderCustomer || r.PaymentMethod != visa.ProviderMethod ||
		r.ConfirmationToken != "" || r.Method != models.MethodCard || r.Amount != 125000+fee || r.Currency != "USD" ||
		r.Description != "Invoice INV-2026-0434" || r.Reference == "" {
		t.Errorf("the provider was asked %+v", r)
	}
	got := w.reread(t, inv)
	if got.Status != models.InvoicePaid || got.AutopayState != models.AutopayCharged || got.AutopayTries != 1 ||
		got.AutopayFirstOn != "2026-12-08" || got.AutopayLastOn != "2026-12-08" || got.AutopayHeldUntil != nil {
		t.Errorf("the invoice is %s, autopay %s, %d tries, %s to %s, held %v", got.Status, got.AutopayState,
			got.AutopayTries, got.AutopayFirstOn, got.AutopayLastOn, got.AutopayHeldUntil)
	}
	made := w.made(t)
	if len(made) != 1 || !made[0].Autopay || made[0].Amount != 125000 || made[0].Fee != fee || made[0].RecordedBy != "" ||
		made[0].CardBrand != "visa" || made[0].Last4 != "4242" || made[0].Status != models.PaymentSucceeded {
		t.Fatalf("made %+v", made)
	}
	try, shares := w.tryOf(t, asked[0].Reference)
	if !try.Autopay || try.Attempt != 1 || try.CardBrand != "visa" || try.Last4 != "4242" || try.ChargedBy != "" ||
		try.Status != models.TrySucceeded || len(shares) != 1 || shares[inv.ID] != 125000 {
		t.Errorf("the try is %+v, for %v", try, shares)
	}
	trail := w.trailOf(t, payments.ActionPaidOnline)
	if len(trail) != 1 || trail[0].ActorKind != models.ActorSystem || detailsOf(t, trail[0])["autopay"] != true {
		t.Errorf("the trail is %+v", trail)
	}
	if got := w.templatesQueued(t); !slices.Equal(got, []string{mail.TemplateReceipt}) {
		t.Errorf("emailed %q", got)
	}
	pass(t, svc, "2026-12-31", payments.AutopayPass{})
}

// cancelled marks the subscription with id cancelled by its customer, as
// the portal leaves one: running to December 31, with no next run.
func (w *world) cancelled(t *testing.T, id uint64) {
	t.Helper()
	if err := w.db.Model(&models.Subscription{}).Where("id = ?", id).Updates(map[string]any{
		"cancelled_at": now, "cancelled_by": "Dana Whitlock", "cancel_ends_on": "2026-12-31", "next_run_on": nil,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

// The last invoice of a subscription its customer cancelled stays owed, and
// is paid as any: autopay charges it on its day, as it would have.
func TestAutopayChargesACancelledSubscriptionsLastInvoice(t *testing.T) {
	w := newWorld(t)
	svc, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
	w.cancelled(t, *inv.SubscriptionID)

	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
	if got := w.reread(t, inv); got.Status != models.InvoicePaid || got.AutopayState != models.AutopayCharged {
		t.Errorf("the invoice is %s, autopay %s", got.Status, got.AutopayState)
	}
}

// A bank account autopay charges pays no card fee, and the bank payment it
// starts counts as charged: a bank that returns it leaves the invoice to be
// paid by hand. The trail says autopay's payment cleared once it does.
func TestAutopayChargesABankAccount(t *testing.T) {
	w := newWorld(t)
	prov := stand()
	box := catching(prov)
	svc, _, _, inv := w.autopaid(t, prov, models.MethodBankAccount, account(accountClears))

	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
	if got := w.reread(t, inv); got.AutopayState != models.AutopayCharged || got.AmountClearing != 125000 {
		t.Errorf("the invoice is autopay %s, clearing %d", got.AutopayState, got.AmountClearing)
	}
	tries := w.autopayTries(t)
	if len(tries) != 1 || tries[0].Fee != 0 || tries[0].Method != models.MethodBankAccount || tries[0].Last4 != "6789" ||
		tries[0].BankName != "TEST BANK" {
		t.Errorf("tried %+v", tries)
	}
	made := w.made(t)
	if len(made) != 1 || !made[0].Autopay || made[0].Fee != 0 {
		t.Fatalf("made %+v", made)
	}
	w.answer(t, prov, box, svc, provider.Result{ID: made[0].ProviderPayment}, devpay.SimulateClear)
	apply(t, svc, 1)
	if trail := w.trailOf(t, payments.ActionCleared); len(trail) != 1 || detailsOf(t, trail[0])["autopay"] != true {
		t.Errorf("the trail says %+v", trail)
	}
}

// A declined charge is tried again on the days Settings › Autopay sets,
// counted from the first try and never twice in a day, the customer told
// each time when the next try is and when the last is; the trail says so,
// about the invoice. After the last try, the invoice is marked uncollectible,
// which reminders leave alone, autopay is paused for the customer, the
// customer is told, and so is each Admin and member of Billing who can be.
func TestAutopayTriesAgainOnTheDaysSet(t *testing.T) {
	w := newWorld(t)
	svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	w.staffed(t)

	days := []struct{ on, next, says string }{
		{"2026-12-08", "2026-12-11", "Friday, December 11"}, {"2026-12-11", "2026-12-15", "Tuesday, December 15"},
		{"2026-12-15", "2026-12-22", "Tuesday, December 22"}, {"2026-12-22", "", ""},
	}
	tried := []string{}
	for i, d := range days {
		w.clock = at(t, d.on)
		pass(t, svc, d.on, payments.AutopayPass{Tried: 1, Declined: 1})
		pass(t, svc, d.on, payments.AutopayPass{})
		tried = append(tried, shortDay(t, d.on))
		got := w.reread(t, inv)
		if got.AutopayTries != i+1 || got.AutopayFirstOn != "2026-12-08" || got.AutopayLastOn != d.on ||
			got.AutopayHeldUntil != nil || got.Status != models.InvoiceDue {
			t.Fatalf("after try %d the invoice is %s, %d tries, %s to %s, held %v", i+1, got.Status, got.AutopayTries,
				got.AutopayFirstOn, got.AutopayLastOn, got.AutopayHeldUntil)
		}
		failed := w.mailsOf(t, mail.TemplateAutopayFailed)
		if len(failed) != i+1 {
			t.Fatalf("after try %d, %d emails say it failed", i+1, len(failed))
		}
		says := failed[i]
		if says.ToAddress != harbor.Email || says.ToName != "Dana Whitlock" || says.Params["first"] != "Dana" ||
			says.Params["number"] != "INV-2026-0434" || says.Params["method"] != "Visa ••9995" ||
			says.Params["reason"] != "Your card has insufficient funds." || says.Params["amount"] != "$1,287.80" ||
			says.Params["invoice_amount"] != "$1,250.00" || says.Params["fee"] != "$37.80" ||
			says.Params["fee_terms"] != "3% + $0.30" || says.Params["of"] != float64(4) ||
			!slices.Equal(texts(says.Params["tried"]), tried) || says.Params["link"] == "" ||
			says.Params["methods"] != methodsPage {
			t.Errorf("email %d says %v", i+1, says.Params)
		}
		if d.next == "" {
			continue
		}
		if says.Params["last"] != false || says.Params["next"] != d.says ||
			says.Params["next_short"] != shortDay(t, d.next) || says.Params["last_of"] != (i == 2) {
			t.Errorf("email %d says the next try is %v, %v, the last %v", i+1, says.Params["next"],
				says.Params["next_short"], says.Params["last_of"])
		}
		if next, ok := got.NextAutopayTry([]int{3, 7, 14}); got.AutopayState != models.AutopayRetrying || !ok ||
			next != d.next {
			t.Errorf("after try %d autopay is %s, next %q", i+1, got.AutopayState, next)
		}
		trail := w.trailOf(t, payments.ActionAutopayDeclined)
		entry := detailsOf(t, trail[len(trail)-1])
		if len(trail) != i+1 || trail[i].ActorKind != models.ActorSystem || trail[i].SubjectID == nil ||
			*trail[i].SubjectID != inv.ID || entry["attempt"] != float64(i+1) || entry["next"] != d.next ||
			entry["of"] != float64(4) || entry["code"] != "insufficient_funds" || entry["amount"] != float64(128780) ||
			entry["number"] != "INV-2026-0434" || entry["last4"] != "9995" || entry["charged"] != nil {
			t.Errorf("after try %d the trail is %+v, saying %v", i+1, trail, entry)
		}
	}

	got := w.reread(t, inv)
	if got.AutopayState != models.AutopayUncollectible || got.Status != models.InvoiceDue || !got.AutopayQuiet() {
		t.Errorf("after the last try the invoice is %s, autopay %s", got.Status, got.AutopayState)
	}
	if last := w.mailsOf(t, mail.TemplateAutopayFailed)[3]; last.Params["last"] != true || last.Params["next"] != "" {
		t.Errorf("the last email says %v", last.Params)
	}
	if c := w.customerNow(t, harbor); c.Autopay != models.AutopayPaused || c.AutopayMethodID != nil {
		t.Errorf("the customer's autopay is %s, charging %v", c.Autopay, c.AutopayMethodID)
	}
	paused := w.trailOf(t, payments.ActionAutopayPaused)
	if len(paused) != 1 || paused[0].ActorKind != models.ActorSystem || detailsOf(t, paused[0])["declined"] != true ||
		detailsOf(t, paused[0])["invoice"] != "INV-2026-0434" {
		t.Errorf("the trail says autopay paused %+v", paused)
	}
	gave := w.trailOf(t, payments.ActionAutopayGaveUp)
	if len(gave) != 1 {
		t.Fatalf("the trail says autopay gave up %d times", len(gave))
	}
	if says := detailsOf(t, gave[0]); says["state"] != models.AutopayUncollectible || says["paused"] != true ||
		says["attempt"] != float64(4) || says["subscription"] != nil {
		t.Errorf("the trail says %v", says)
	}
	told := w.mailsOf(t, mail.TemplateAutopayStopped)
	if len(told) != 2 || told[0].ToAddress != "ada@example.com" || told[1].ToAddress != "bo@example.com" {
		t.Fatalf("staff were told %+v", told)
	}
	if says := told[0].Params; says["link"] != site+"/admin/invoices/INV-2026-0434" || says["uncollectible"] != true ||
		says["subscription"] != "" || says["contact"] != "Dana Whitlock" || says["amount"] != "$1,250.00" ||
		says["customer"] != "Harbor Pine Dental" || len(texts(says["tried"])) != 4 {
		t.Errorf("staff were told %v", says)
	}
	pass(t, svc, "2027-01-31", payments.AutopayPass{})
	if tries := w.autopayTries(t); len(tries) != 4 || tries[3].Attempt != 4 {
		t.Errorf("tried %+v", tries)
	}
}

// shortDay is day, 2006-01-02, as a subject line writes it: "Dec 11".
func shortDay(t *testing.T, day string) string {
	t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	return d.Format("Jan 2")
}

// After the last try, Settings › Autopay may keep the invoice due, which is
// reminded as any other, and pause its subscription, until the customer
// chooses another method or staff resume it; one that is not running is
// left as it is, and so is one its customer cancelled, which runs to its
// last day with no next run for a pause to keep. The subscription's history
// keeps the pause, with no day to end, from which it adds nothing to monthly
// recurring. Settings may leave the customer and staff unemailed.
func TestAutopayAfterItsLastTry(t *testing.T) {
	tests := []struct {
		name, status string
		cancelled    bool
		paused       bool
	}{
		{"an active subscription", models.SubscriptionActive, false, true},
		{"a subscription paused already", models.SubscriptionPaused, false, false},
		{"an ended subscription", models.SubscriptionEnded, false, false},
		{"a cancelled subscription", models.SubscriptionActive, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
			w.staffed(t)
			w.rules.v.Autopay.RetryDays, w.rules.v.Autopay.AfterLast = "", "keep_due"
			w.rules.v.Autopay.PauseSubscription, w.rules.v.Autopay.EmailFailed = true, false
			w.rules.v.Autopay.TellStaff = false
			if err := w.db.Model(&models.Subscription{}).Where("id = ?", *inv.SubscriptionID).
				Update("status", tt.status).Error; err != nil {
				t.Fatal(err)
			}
			if tt.cancelled {
				w.cancelled(t, *inv.SubscriptionID)
			}

			pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
			got := w.reread(t, inv)
			if got.AutopayState != models.AutopayKeptDue || got.AutopayQuiet() || got.AutopayTries != 1 {
				t.Errorf("the invoice is autopay %s, %d tries", got.AutopayState, got.AutopayTries)
			}
			if c := w.customerNow(t, harbor); c.Autopay != models.AutopayPaused {
				t.Errorf("the customer's autopay is %s", c.Autopay)
			}
			var sub models.Subscription
			if err := w.db.Take(&sub, *inv.SubscriptionID).Error; err != nil {
				t.Fatal(err)
			}
			trail := w.trailOf(t, subscriptions.ActionPaused)
			says := detailsOf(t, w.trailOf(t, payments.ActionAutopayGaveUp)[0])
			var history []models.SubscriptionChange
			if err := w.db.Where("subscription_id = ?", sub.ID).Find(&history).Error; err != nil {
				t.Fatal(err)
			}
			kept := fmt.Sprint(len(history))
			if len(history) == 1 {
				h := history[0]
				kept = fmt.Sprintf("%s %s %d>%d %s %v", h.HappenedOn, h.Kind, h.MonthlyBefore, h.MonthlyAfter, h.Currency,
					h.EndsOn)
			}
			if want := fmt.Sprintf("2026-12-08 paused %d>0 USD <nil>", sub.Monthly); tt.paused && kept != want {
				t.Errorf("the history keeps %s, want %s", kept, want)
			} else if !tt.paused && kept != "0" {
				t.Errorf("the history keeps %s, want nothing", kept)
			}
			if tt.paused {
				if sub.Status != models.SubscriptionPaused || sub.PausedUntil != nil || sub.PausedBy != "BillCycle" {
					t.Errorf("the subscription is %s until %v, by %q", sub.Status, sub.PausedUntil, sub.PausedBy)
				}
				if len(trail) != 1 || trail[0].ActorKind != models.ActorSystem ||
					detailsOf(t, trail[0])["autopay"] != "INV-2026-0434" || detailsOf(t, trail[0])["name"] != "Managed IT" {
					t.Errorf("the trail says the subscription paused %+v", trail)
				}
				if says["subscription"] != "Managed IT" || says["state"] != models.AutopayKeptDue {
					t.Errorf("the trail says %v", says)
				}
			} else if sub.Status != tt.status || len(trail) != 0 || says["subscription"] != nil {
				t.Errorf("the subscription is %s, the trail %+v, saying %v", sub.Status, trail, says)
			}
			if tt.cancelled && (!sub.Cancelled() || sub.NextRunOn != nil || sub.PausedBy != "") {
				t.Errorf("the cancelled subscription is %+v", sub)
			}
			if got := w.templatesQueued(t); len(got) != 0 {
				t.Errorf("emailed %q", got)
			}
		})
	}
}

// meanwhile is a provider that does what a test says just before it answers
// each payment it is asked for: what happens while it charges.
type meanwhile struct {
	online
	paying func()
}

func (m meanwhile) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	m.paying()
	return m.online.Pay(ctx, req)
}

// Before its day, an invoice whose customer turned autopay off or paused it,
// whose subscription staff took off autopay, whose method is gone, or whose
// bank account autopay no longer charges, is left to be paid by hand, and
// reminded as any other: nothing is tried, and the provider is not asked.
func TestWhatStopsAutopayCharging(t *testing.T) {
	tests := []struct {
		name, method string
		change       func(w *world, c models.Customer, inv models.Invoice)
	}{
		{"autopay turned off", models.MethodCard, func(w *world, c models.Customer, _ models.Invoice) {
			w.setAutopay(t, c, map[string]any{"autopay": models.AutopayOff, "autopay_method_id": nil})
		}},
		{"autopay paused", models.MethodCard, func(w *world, c models.Customer, _ models.Invoice) {
			w.setAutopay(t, c, map[string]any{"autopay": models.AutopayPaused, "autopay_method_id": nil})
		}},
		{"its subscription taken off autopay", models.MethodCard, func(w *world, _ models.Customer, inv models.Invoice) {
			if err := w.db.Model(&models.Subscription{}).Where("id = ?", *inv.SubscriptionID).
				Update("charge_itself", false).Error; err != nil {
				t.Fatal(err)
			}
		}},
		{"its method gone", models.MethodCard, func(w *world, c models.Customer, _ models.Invoice) {
			w.setAutopay(t, c, map[string]any{"autopay_method_id": 999999})
		}},
		{"bank accounts no longer charged", models.MethodBankAccount, func(w *world, _ models.Customer, _ models.Invoice) {
			w.rules.v.Autopay.BankAccounts = false
		}},
		{"no day to charge it on", models.MethodCard, func(w *world, _ models.Customer, inv models.Invoice) {
			if err := w.db.Model(&inv).Update("autopay_on", "").Error; err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			var asked []provider.Request
			prov := stand()
			prov.asked = &asked
			token := card(cardPays)
			if tt.method == models.MethodBankAccount {
				token = account(accountClears)
			}
			svc, harbor, _, inv := w.autopaid(t, prov, tt.method, token)
			tt.change(w, harbor, inv)

			pass(t, svc, "2026-12-08", payments.AutopayPass{})
			if got := w.reread(t, inv); got.AutopayState != models.AutopayStopped || got.AutopayQuiet() ||
				got.AutopayHeldUntil != nil || got.Status != models.InvoiceDue {
				t.Errorf("the invoice is %s, autopay %s, held %v", got.Status, got.AutopayState, got.AutopayHeldUntil)
			}
			if tries := w.autopayTries(t); len(tries) != 0 || len(asked) != 0 {
				t.Errorf("tried %+v, asking %+v", tries, asked)
			}
		})
	}
}

// setAutopay changes the columns of c's autopay that set says.
func (w *world) setAutopay(t *testing.T, c models.Customer, set map[string]any) {
	t.Helper()
	if err := w.db.Model(&models.Customer{}).Where("id = ?", c.ID).Updates(set).Error; err != nil {
		t.Fatal(err)
	}
}

// While the provider takes no payments, or cannot be reached, no try is
// made: the invoice waits a while and is tried again, a try the provider
// never answered sent again under its reference, which it takes as the same
// payment, until that is too old, when the try is given up and another made.
// Other trouble is reported, and the invoice waits as well.
func TestAutopayWhenTheProviderCannot(t *testing.T) {
	t.Run("not taking payments", func(t *testing.T) {
		w := newWorld(t)
		_, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
		prov := stand()
		prov.ready = false

		pass(t, w.through(prov), "2026-12-08", payments.AutopayPass{})
		if got := w.reread(t, inv); got.AutopayHeldUntil == nil || !got.AutopayHeldUntil.Equal(now.Add(10*time.Minute)) ||
			got.AutopayState != models.AutopayWaiting {
			t.Errorf("the invoice is autopay %s, held until %v", got.AutopayState, got.AutopayHeldUntil)
		}
		ready := w.rebuilt(stand())
		w.clock = now.Add(5 * time.Minute)
		pass(t, ready, "2026-12-08", payments.AutopayPass{})
		w.clock = now.Add(11 * time.Minute)
		pass(t, ready, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
	})

	t.Run("out of reach", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		prov.payErr = provider.ErrUnavailable
		svc, _, _, inv := w.autopaid(t, prov, models.MethodCard, card(cardPays))

		pass(t, svc, "2026-12-08", payments.AutopayPass{})
		tries := w.autopayTries(t)
		if len(tries) != 1 || tries[0].Status != models.TryStarted || tries[0].Attempt != 1 {
			t.Fatalf("tried %+v", tries)
		}
		if got := w.reread(t, inv); got.AutopayTries != 0 || got.AutopayHeldUntil == nil ||
			!got.AutopayHeldUntil.Equal(now.Add(10*time.Minute)) {
			t.Errorf("the invoice has %d tries, held until %v", got.AutopayTries, got.AutopayHeldUntil)
		}
		var asked []provider.Request
		back := stand()
		back.asked = &asked
		w.clock = now.Add(11 * time.Minute)
		pass(t, w.rebuilt(back), "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
		if again := w.autopayTries(t); len(again) != 1 || len(asked) != 1 || asked[0].Reference != tries[0].Reference ||
			again[0].Status != models.TrySucceeded {
			t.Errorf("tried %+v, asking %+v", again, asked)
		}
	})

	t.Run("out of reach a day", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		prov.payErr = provider.ErrUnavailable
		svc, _, _, inv := w.autopaid(t, prov, models.MethodCard, card(cardInsufficient))
		pass(t, svc, "2026-12-08", payments.AutopayPass{})

		w.clock = now.Add(24 * time.Hour)
		pass(t, w.rebuilt(stand()), "2026-12-09", payments.AutopayPass{Tried: 1, Declined: 1})
		tries := w.autopayTries(t)
		if len(tries) != 2 || tries[0].Status != models.TryCanceled || tries[0].FailureCode != "unanswered" ||
			tries[1].Attempt != 1 || tries[1].Status != models.TryFailed {
			t.Fatalf("tried %+v", tries)
		}
		if got := w.reread(t, inv); got.AutopayTries != 1 || got.AutopayFirstOn != "2026-12-09" {
			t.Errorf("the invoice has %d tries from %s", got.AutopayTries, got.AutopayFirstOn)
		}
		if failed := w.mailsOf(t, mail.TemplateAutopayFailed); len(failed) != 1 ||
			!slices.Equal(texts(failed[0].Params["tried"]), []string{"Dec 9"}) {
			t.Errorf("emailed %+v", failed)
		}
	})

	t.Run("other trouble", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		prov.payErr = errors.New("the line went dead")
		svc, _, _, inv := w.autopaid(t, prov, models.MethodCard, card(cardPays))

		got, err := svc.ChargeAutopay(t.Context(), "2026-12-08", false)
		if err == nil || !strings.Contains(err.Error(), "the line went dead") || got != (payments.AutopayPass{}) {
			t.Fatalf("got %+v, %v", got, err)
		}
		if _, ok := apierr.As(err); ok {
			t.Errorf("%v reads as the client's fault", err)
		}
		if got := w.reread(t, inv); got.AutopayHeldUntil == nil || !got.AutopayHeldUntil.Equal(now.Add(10*time.Minute)) {
			t.Errorf("the invoice is held until %v", got.AutopayHeldUntil)
		}
	})

	t.Run("still working on it", func(t *testing.T) {
		w := newWorld(t)
		prov := stand()
		prov.answer = &provider.Result{ID: "pi_dev_working", Status: provider.Processing}
		svc, _, _, inv := w.autopaid(t, prov, models.MethodCard, card(cardPays))

		pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1})
		w.clock = now.Add(11 * time.Minute)
		pass(t, svc, "2026-12-08", payments.AutopayPass{})
		got := w.reread(t, inv)
		if got.AutopayState != models.AutopayWaiting || got.AutopayTries != 0 || got.AutopayHeldUntil == nil ||
			!got.AutopayHeldUntil.Equal(w.clock.Add(10*time.Minute)) {
			t.Errorf("the invoice is autopay %s, %d tries, held until %v", got.AutopayState, got.AutopayTries,
				got.AutopayHeldUntil)
		}
		if tries := w.autopayTries(t); len(tries) != 1 || tries[0].Status != models.TryProcessing {
			t.Errorf("tried %+v", tries)
		}
	})

	t.Run("clearing for all of it", func(t *testing.T) {
		w := newWorld(t)
		svc, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
		if err := w.db.Model(&inv).Update("amount_clearing", 125000).Error; err != nil {
			t.Fatal(err)
		}
		pass(t, svc, "2026-12-08", payments.AutopayPass{})
		if got := w.reread(t, inv); got.AutopayHeldUntil == nil || !got.AutopayHeldUntil.Equal(now.Add(24*time.Hour)) {
			t.Errorf("the invoice is held until %v", got.AutopayHeldUntil)
		}
	})
}

// through is a service of w's paying through prov, as w's rules stand now,
// with what autopay's charges need.
func (w *world) through(prov payments.Online) *payments.Service {
	svc := payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: prov, PayPage: payPage, MethodsPage: methodsPage, Now: func() time.Time { return w.clock },
	}, testsupport.Logger())
	svc.ChargeWith(payments.Charging{AdminPage: site + "/admin"})
	return svc
}

// A saved method the provider cannot charge as it is kept, or no longer has,
// and a payment it would have the customer approve, which nobody is there to,
// are declined tries, as the bank's no is. The last leaves the invoice to the
// customer, kept due, as no later try could be approved either.
func TestAutopayTriesDeclinedBeforeTheBank(t *testing.T) {
	tests := []struct {
		name        string
		prov        func(online) online
		code, state string
	}{
		{"the card can't be used", func(o online) online { o.payErr = provider.ErrCardDetails; return o },
			"card_details", models.AutopayRetrying},
		{"the card is gone", func(o online) online { o.payErr = provider.ErrNotFound; return o }, "not_found",
			models.AutopayRetrying},
		{"the bank wants it approved", func(o online) online {
			o.answer = &provider.Result{ID: "pi_dev_approve", Status: provider.RequiresAction, ClientSecret: "secret"}
			return o
		}, provider.CodeAuthenticationRequired, models.AutopayKeptDue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			_, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			pass(t, w.through(tt.prov(stand())), "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
			tries := w.autopayTries(t)
			if len(tries) != 1 || tries[0].FailureCode != tt.code || tries[0].Status != models.TryFailed {
				t.Fatalf("tried %+v", tries)
			}
			if got := w.reread(t, inv); got.AutopayState != tt.state || got.AutopayTries != 1 {
				t.Errorf("the invoice is autopay %s, %d tries", got.AutopayState, got.AutopayTries)
			}
		})
	}
}

// offSession is what Stripe says of a payment made with nobody there whose
// bank wants it approved: words for the developer, which BillCycle says in
// its own.
const offSession = "This payment requires authentication. If the customer is off session, ask them to return to " +
	"your application and complete the payment."

// A try whose bank wants the customer to approve the payment, which nobody is
// there to do, is the last autopay makes at the invoice, as every other would
// be declined the same way: the invoice is kept due, whatever Settings ›
// Autopay does after the last try, and reminded as any other, for the
// customer to pay, who is emailed so when Settings says to. Their autopay
// stays on and their subscription runs on, and staff are not emailed, as
// autopay stopped at this invoice alone.
func TestAutopayAndAPaymentTheBankWantsApproved(t *testing.T) {
	for _, email := range []bool{true, false} {
		t.Run(fmt.Sprintf("emailing %v", email), func(t *testing.T) {
			w := newWorld(t)
			_, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			w.staffed(t)
			w.rules.v.Autopay.EmailFailed, w.rules.v.Autopay.PauseSubscription = email, true
			prov := stand()
			prov.answer = &provider.Result{ID: "pi_dev_approve", Status: provider.Failed,
				FailureCode: provider.CodeAuthenticationRequired, FailureMessage: offSession}
			svc := w.through(prov)

			pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
			got := w.reread(t, inv)
			if _, next := got.NextAutopayTry([]int{3, 7, 14}); got.Status != models.InvoiceDue ||
				got.AutopayState != models.AutopayKeptDue || got.AutopayTries != 1 || got.AutopayQuiet() || next {
				t.Errorf("the invoice is %s, autopay %s, %d tries, a next try %v", got.Status, got.AutopayState,
					got.AutopayTries, next)
			}
			for _, day := range []string{"2026-12-11", "2026-12-15", "2026-12-22"} {
				pass(t, svc, day, payments.AutopayPass{})
			}
			if c := w.customerNow(t, harbor); c.Autopay != models.AutopayOn {
				t.Errorf("the customer's autopay is %s", c.Autopay)
			}
			var sub models.Subscription
			if err := w.db.Take(&sub, *inv.SubscriptionID).Error; err != nil || sub.Status != models.SubscriptionActive {
				t.Errorf("the subscription is %s, %v", sub.Status, err)
			}
			trail := w.trailOf(t, payments.ActionAutopayDeclined)
			if len(trail) != 1 || detailsOf(t, trail[0])["next"] != "" ||
				detailsOf(t, trail[0])["code"] != provider.CodeAuthenticationRequired {
				t.Errorf("the trail says %+v", trail)
			}
			if gaveUp := w.trailOf(t, payments.ActionAutopayGaveUp); len(gaveUp) != 0 {
				t.Errorf("the trail says autopay gave up: %+v", gaveUp)
			}
			_, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
			refusedAs(t, err, http.StatusConflict, apierr.CodeConflict,
				"Autopay is not retrying INV-2026-0434, so there is no try to make now.")
			if d, err := svc.DeclinedTry(t.Context(), "INV-2026-0434", 1); err != nil || d.Said != "" || d.Next != "" {
				t.Errorf("its page says the next try is %+v, %v", d, err)
			}
			want := []string{}
			if email {
				want = []string{mail.TemplateAutopayFailed}
			}
			if queued := w.templatesQueued(t); !slices.Equal(queued, want) {
				t.Fatalf("emailed %q, want %q", queued, want)
			}
			if !email {
				return
			}
			says := w.mailsOf(t, mail.TemplateAutopayFailed)[0].Params
			if says["approve"] != true || says["last"] != false || says["next"] != "" || says["reason"] != offSession ||
				says["link"] == "" {
				t.Errorf("the email says %v", says)
			}
		})
	}
}

// A charge declined after the invoice was paid some other way changes
// nothing more of it but that it is no longer held; one that goes through
// all the same marks it charged, the money kept as the customer's account
// credit, as a payment online's would be.
func TestAutopayChargingAnInvoicePaidMeanwhile(t *testing.T) {
	tests := []struct {
		number, state string
		tries         int
	}{
		{cardInsufficient, models.AutopayWaiting, 0},
		{cardPays, models.AutopayCharged, 1},
	}
	for _, tt := range tests {
		t.Run(tt.number, func(t *testing.T) {
			w := newWorld(t)
			_, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(tt.number))
			prov := meanwhile{online: stand(), paying: func() { w.record(t, check(harbor, inv, 125000)) }}

			got, err := w.through(prov).ChargeAutopay(t.Context(), "2026-12-08", false)
			if err != nil || got.Tried != 1 {
				t.Fatalf("got %+v, %v", got, err)
			}
			after := w.reread(t, inv)
			if after.Status != models.InvoicePaid || after.AutopayState != tt.state || after.AutopayTries != tt.tries ||
				after.AutopayHeldUntil != nil {
				t.Errorf("the invoice is %s, autopay %s, %d tries, held %v", after.Status, after.AutopayState,
					after.AutopayTries, after.AutopayHeldUntil)
			}
			if trail := w.trailOf(t, payments.ActionAutopayDeclined); len(trail) != 0 {
				t.Errorf("the trail says %+v", trail)
			}
		})
	}
}

// An invoice another server tried between this one finding it due and
// locking it, the try declined and the next set for a later day, is left
// for that day: no try is made, and nothing of it changes.
func TestAutopayChargingAnInvoiceTriedMeanwhile(t *testing.T) {
	w := newWorld(t)
	svc, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
	var (
		tried    bool
		tryFails error
	)
	name := "test:tried by another server once found due"
	if err := w.db.Callback().Query().After("gorm:query").Register(name, func(tx *gorm.DB) {
		if tx.Statement.Table != "invoices" || tried {
			return
		}
		tried = true
		tryFails = w.db.Model(&models.Invoice{}).Where("id = ?", inv.ID).Updates(map[string]any{
			"autopay_state": models.AutopayRetrying, "autopay_tries": 1, "autopay_first_on": "2026-12-08",
			"autopay_last_on": "2026-12-08",
		}).Error
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.db.Callback().Query().Remove(name) })

	pass(t, svc, "2026-12-08", payments.AutopayPass{})
	if !tried || tryFails != nil {
		t.Fatalf("the other server's try: made %v, %v", tried, tryFails)
	}
	after := w.reread(t, inv)
	if after.Status != models.InvoiceDue || after.AutopayState != models.AutopayRetrying || after.AutopayTries != 1 ||
		after.AutopayHeldUntil != nil {
		t.Errorf("the invoice is %s, autopay %s, %d tries, held %v", after.Status, after.AutopayState,
			after.AutopayTries, after.AutopayHeldUntil)
	}
	if n := w.tries(t); n != 0 {
		t.Errorf("%d tries made", n)
	}
}

// Staff may make the next try at an invoice autopay is retrying now, rather
// than on its day: it is counted among the invoice's tries, as staff's, so
// that the ones after it keep their days, counted from the first, and one
// declined is refused in the bank's words. Only an invoice autopay is
// retrying is tried, and not while it is being tried.
func TestTryingNow(t *testing.T) {
	w := newWorld(t)
	svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	const notRetrying = "Autopay is not retrying INV-2026-0434, so there is no try to make now."

	_, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict, notRetrying)
	_, err = svc.TryNow(t.Context(), sam, "INV-2026-9999")
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, `There is no invoice "INV-2026-9999".`)
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})

	_, err = svc.TryNow(t.Context(), sam, " INV-2026-0434 ")
	refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed,
		"Your card has insufficient funds. Nothing was charged.")
	got := w.reread(t, inv)
	if next, ok := got.NextAutopayTry([]int{3, 7, 14}); got.AutopayTries != 2 || !ok || next != "2026-12-15" {
		t.Errorf("the invoice has %d tries, the next on %q", got.AutopayTries, next)
	}
	trail := w.trailOf(t, payments.ActionAutopayDeclined)
	if len(trail) != 2 || trail[1].ActorKind != models.ActorStaff || trail[1].ActorName != "Sam Ortiz" ||
		detailsOf(t, trail[1])["charged"] != true || detailsOf(t, trail[1])["attempt"] != float64(2) {
		t.Errorf("the trail is %+v", trail)
	}
	if tries := w.autopayTries(t); len(tries) != 2 || tries[1].ChargedBy != "Sam Ortiz" || tries[1].Attempt != 2 {
		t.Errorf("tried %+v", tries)
	}
	// Tried twice on one day, the customer is told of the day once.
	if failed := w.mailsOf(t, mail.TemplateAutopayFailed); len(failed) != 2 ||
		!slices.Equal(texts(failed[1].Params["tried"]), []string{"Dec 8"}) {
		t.Errorf("emailed %+v", failed)
	}

	held := w.clock.Add(time.Minute)
	if err := w.db.Model(&inv).Update("autopay_held_until", held).Error; err != nil {
		t.Fatal(err)
	}
	_, err = svc.TryNow(t.Context(), sam, "INV-2026-0434")
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict,
		"Autopay is trying INV-2026-0434 just now. Look again in a minute.")
	if err := w.db.Model(&inv).Update("autopay_held_until", nil).Error; err != nil {
		t.Fatal(err)
	}

	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	w.setAutopay(t, harbor, map[string]any{"autopay_method_id": visa.ID})
	out, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
	if err != nil || out.Payment == nil {
		t.Fatalf("try now: %+v, %v", out, err)
	}
	if p := out.Payment.Payment; !p.Autopay || p.RecordedBy != "Sam Ortiz" || p.Last4 != "4242" {
		t.Errorf("made %+v", p)
	}
	if got := w.reread(t, inv); got.Status != models.InvoicePaid || got.AutopayState != models.AutopayCharged ||
		got.AutopayTries != 3 {
		t.Errorf("the invoice is %s, autopay %s, %d tries", got.Status, got.AutopayState, got.AutopayTries)
	}
	_, err = svc.TryNow(t.Context(), sam, "INV-2026-0434")
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict, "INV-2026-0434 is paid already.")
}

// An invoice autopay is retrying whose customer turned autopay off since is
// left to be paid by hand, and staff are told so; one with fewer retry days
// now than tries made has had its last try, and is given up on.
func TestTryingNowWhatAutopayNoLongerCharges(t *testing.T) {
	t.Run("autopay off", func(t *testing.T) {
		w := newWorld(t)
		svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
		pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
		w.setAutopay(t, harbor, map[string]any{"autopay": models.AutopayOff, "autopay_method_id": nil})

		_, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
		refusedAs(t, err, http.StatusConflict, apierr.CodeConflict,
			"Autopay is not on for Harbor Pine Dental, so INV-2026-0434 is paid by hand.")
		if got := w.reread(t, inv); got.AutopayState != models.AutopayStopped {
			t.Errorf("the invoice is autopay %s", got.AutopayState)
		}
	})

	t.Run("fewer tries now", func(t *testing.T) {
		w := newWorld(t)
		svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
		pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
		w.setAutopay(t, harbor, map[string]any{"autopay": models.AutopayOff, "autopay_method_id": nil})
		w.rules.v.Autopay.RetryDays = ""

		_, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
		refusedAs(t, err, http.StatusConflict, apierr.CodeConflict,
			"Autopay is not retrying INV-2026-0434, so there is no try to make now.")
		if got := w.reread(t, inv); got.AutopayState != models.AutopayUncollectible {
			t.Errorf("the invoice is autopay %s", got.AutopayState)
		}
		// Autopay was off already, so it is not paused.
		says := detailsOf(t, w.trailOf(t, payments.ActionAutopayGaveUp)[0])
		if says["paused"] != false || len(w.trailOf(t, payments.ActionAutopayPaused)) != 0 {
			t.Errorf("the trail says %v", says)
		}
		if c := w.customerNow(t, harbor); c.Autopay != models.AutopayOff {
			t.Errorf("the customer's autopay is %s", c.Autopay)
		}
	})
}

// With Settings › Autopay emailing nobody after a declined try, the customer
// is not emailed, and the invoice is tried again all the same; a day that is
// not one charges nothing.
func TestAutopayDeclinedQuietly(t *testing.T) {
	w := newWorld(t)
	svc, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	w.rules.v.Autopay.EmailFailed = false

	_, err := svc.ChargeAutopay(t.Context(), "Tuesday", false)
	if err == nil || !strings.Contains(err.Error(), `"Tuesday"`) {
		t.Errorf("charging through Tuesday: %v", err)
	}
	pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	if got := w.reread(t, inv); got.AutopayState != models.AutopayRetrying {
		t.Errorf("the invoice is autopay %s", got.AutopayState)
	}
	if got := w.templatesQueued(t); len(got) != 0 {
		t.Errorf("emailed %q", got)
	}
}
