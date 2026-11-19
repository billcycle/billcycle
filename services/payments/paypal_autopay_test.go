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
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// The fee words under what a customer agrees to in the PayPal world: PayPal's
// fee alone, for a PayPal account, and both, for a card or a PayPal account
// not chosen yet.
const (
	palFee     = "\n\nA 3.5% processing fee is added to each PayPal payment."
	palFeeBoth = "\n\nA 3% + $0.30 card fee is added to each card payment, and 3.5% to each PayPal payment."
)

// savesForAutopay has Harbor start saving a PayPal account through p's
// service with autopay to charge it, agreeing to words on the day it is
// issued, from the subscription with id (0 for Payment methods), and answers
// the saving's reference and PayPal's page, or the refusal.
func (p *palWorld) savesForAutopay(t *testing.T, words string, sub uint64) (string, string, error) {
	t.Helper()
	_, err := p.svc.SaveMethod(t.Context(), audit.Contact(p.harbor), p.harbor, payments.MethodChoice{
		Method: models.MethodPayPal, From: savedFrom, Subscription: sub,
		Autopay: &payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: words, From: savedFrom},
	})
	e, ok := apierr.As(err)
	if !ok || e.Code != apierr.CodePaymentRequiresAction {
		return "", "", err
	}
	ref, _ := e.Details["setup"].(string)
	page, _ := e.Details["approve_url"].(string)
	return ref, page, nil
}

// While a PayPal account can be saved, autopay offers one, with PayPal's fee,
// lists the account saved among what it may charge, and names it in the
// words: a PayPal account's own, and those for a method not chosen yet. A
// customer saving one for autopay has what they agree to checked before
// PayPal is asked, kept with the saving, and agreed to once they are back
// with the account saved, dated then: autopay charges the account, the
// agreement keeps the words and where they agreed from, and the contact is
// emailed their copy. Begun on a subscription's page, PayPal's page sends
// them back to it; somebody else's subscription is not found.
func TestSavingAPayPalAccountForAutopay(t *testing.T) {
	p := savingPal(t)
	sub := p.subscribe(t, p.harbor, "Managed IT", models.SubscriptionActive)
	words := agreeTo("this PayPal account", "on the day it is issued", palFee)
	a := autopayOf(t, p.svc, p.harbor)
	if !slices.Equal(a.Offer.Methods, []string{models.MethodCard, models.MethodPayPal}) ||
		a.Offer.PayPalFeePercent != 3.5 || a.Words[models.MethodPayPal][models.ChargeOnIssued] != words ||
		a.Words["either"][models.ChargeOnDue] != agreeTo("this card or PayPal account", "on its due date", palFeeBoth) {
		t.Fatalf("autopay offers %v at %v%%, in the words %q", a.Offer.Methods, a.Offer.PayPalFeePercent, a.Words)
	}

	_, _, err := p.savesForAutopay(t, agreeTo("this PayPal account", "on the day it is issued", ""), sub.ID)
	refusedAs(t, err, http.StatusConflict, apierr.CodeWordsChanged,
		"What you agree to has changed. Read it again before you turn autopay on.")
	lumen := p.customer(t, "Lumen Studio", "USD")
	theirs := p.subscribe(t, lumen, "Hosting", models.SubscriptionActive)
	_, _, err = p.savesForAutopay(t, words, theirs.ID)
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, "There is no such subscription.")

	ref, page, err := p.savesForAutopay(t, words, sub.ID)
	if err != nil || ref == "" {
		t.Fatalf("saving for autopay: %q, %v", ref, err)
	}
	row := p.savingNamed(t, ref)
	if !row.Autopay || row.ChargeOn != models.ChargeOnIssued || row.Words != words || row.From != savedFrom ||
		row.BackTo != subsPage+"/"+strconv.FormatUint(sub.ID, 10) {
		t.Errorf("the saving keeps %+v", row)
	}
	back := p.agrees(t, page, devpaypal.AnswerApprove, stay)
	if back.Scheme+"://"+back.Host+back.Path != row.BackTo || back.Query().Get("saving") != ref {
		t.Errorf("PayPal sends them back to %s", back)
	}
	if got := p.customerNow(t, p.harbor); got.Autopay == models.AutopayOn {
		t.Fatal("autopay was turned on before the account was saved")
	}

	p.clock = p.clock.Add(10 * time.Minute)
	m, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	harbor := p.customerNow(t, p.harbor)
	if harbor.Autopay != models.AutopayOn || harbor.AutopayMethodID == nil || *harbor.AutopayMethodID != m.ID {
		t.Errorf("autopay is %s with %v", harbor.Autopay, harbor.AutopayMethodID)
	}
	agreed := p.agreementsOf(t, harbor)
	if len(agreed) != 1 || agreed[0].MethodID != m.ID || agreed[0].Method != "PayPal" || agreed[0].Words != words ||
		agreed[0].From != savedFrom || agreed[0].How != models.AgreedInPortal || !agreed[0].AgreedAt.Equal(p.clock) {
		t.Errorf("agreed %+v", agreed)
	}
	if mails := p.mailsOf(t, mail.TemplateAutopayOn); len(mails) != 1 || mails[0].Params["method"] != "PayPal" {
		t.Errorf("emailed %+v", mails)
	}
	if again, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil); err != nil ||
		again.ID != m.ID || len(p.agreementsOf(t, harbor)) != 1 {
		t.Errorf("coming back again = %+v, %v", again, err)
	}

	a = autopayOf(t, p.svc, harbor)
	if len(a.Methods) != 1 || a.Methods[0].ID != m.ID || a.Method == nil || a.Method.ID != m.ID ||
		a.Words[strconv.FormatUint(m.ID, 10)][models.ChargeOnIssued] !=
			agreeTo("the PayPal account "+stay, "on the day it is issued", palFee) {
		t.Errorf("autopay charges %+v, of %+v, in the words %q", a.Method, a.Methods, a.Words)
	}
	err = p.svc.RemoveMethod(t.Context(), audit.Contact(harbor), harbor, m.ID)
	refusedAs(t, err, http.StatusConflict, apierr.CodeInUse,
		"Autopay charges this PayPal account. Move autopay to another, or turn it off, first.")
}

// An agreement that can no longer be kept once the customer is back, its
// words changed while they were at PayPal, is refused with the words as they
// are now: the account is not listed, and is taken off PayPal, and the saving
// is called off, to be begun again. Saved without autopay, the account is
// listed with autopay left as it was.
func TestSavingAPayPalAccountForAutopayWhoseWordsChanged(t *testing.T) {
	p := savingPal(t)
	ref, page, err := p.savesForAutopay(t, agreeTo("this PayPal account", "on the day it is issued", palFee), 0)
	if err != nil {
		t.Fatal(err)
	}
	if row := p.savingNamed(t, ref); row.BackTo != methodsPage {
		t.Errorf("the saving comes back to %s", row.BackTo)
	}
	p.agrees(t, page, devpaypal.AnswerApprove, stay)
	p.events(t)
	p.rules.v.Payments.PayPalFeePercent = 4
	_, err = p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	e := refusedAs(t, err, http.StatusConflict, apierr.CodeWordsChanged,
		"What you agree to has changed. Read it again before you turn autopay on.")
	if e.Details["words"] != agreeTo("this PayPal account", "on the day it is issued",
		"\n\nA 4% processing fee is added to each PayPal payment.") {
		t.Errorf("the words now are given as %q", e.Details["words"])
	}
	if got, err := p.svc.Methods(t.Context(), p.harbor.ID); err != nil || len(got) != 0 {
		t.Errorf("Methods = %+v, %v", got, err)
	}
	if row := p.savingNamed(t, ref); row.Status != models.SetupCanceled || row.MethodID != nil {
		t.Errorf("the saving is %+v", row)
	}
	p.events(t)
	if removed := p.eventsOf(t, provider.EventMethodRemoved); len(removed) != 1 {
		t.Errorf("PayPal said %d accounts were removed", len(removed))
	}
	if got := p.customerNow(t, p.harbor); got.Autopay == models.AutopayOn || len(p.agreementsOf(t, got)) != 0 {
		t.Errorf("autopay is %s", got.Autopay)
	}

	m := p.saves(t, stay)
	if got := p.customerNow(t, p.harbor); got.Autopay == models.AutopayOn || m.PayerEmail != stay {
		t.Errorf("saved without autopay, autopay is %s, for %+v", got.Autopay, m)
	}
}

// Autopay may charge a PayPal account only while PayPal takes payments and
// Settings › Payments offers it, for what the customer owes, and lets
// customers save one; otherwise turning it on with one is refused, naming
// what autopay charges, and the account stays listed, to pay with by hand.
func TestWhatAutopayChargesOfPayPal(t *testing.T) {
	tests := []struct {
		name   string
		change func(p *palWorld) *payments.Service
		says   string
	}{
		{"saving off", func(p *palWorld) *payments.Service {
			p.rules.v.Payments.PayPalSaving = false
			return p.svc
		}, "Autopay charges only a card."},
		{"saving off, with bank accounts", func(p *palWorld) *payments.Service {
			p.rules.v.Payments.PayPalSaving, p.rules.v.Autopay.BankAccounts = false, true
			return p.svc
		}, "Autopay charges only a card or a bank account."},
		{"PayPal not offered", func(p *palWorld) *payments.Service {
			p.rules.v.Payments.OfferPayPal = false
			return p.svc
		}, "Autopay charges only a card."},
		{"PayPal taking no payments", func(p *palWorld) *payments.Service {
			return p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, nil), payPage)
		}, "Autopay charges only a card."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			m := p.saves(t, stay)
			svc := tt.change(p)
			_, err := svc.TurnOnAutopay(t.Context(), audit.Contact(p.harbor), p.harbor, m.ID, payments.AutopayChoice{
				ChargeOn: models.ChargeOnIssued, Words: agreeTo("the PayPal account "+stay, "on the day it is issued", palFee),
			})
			refusedAs(t, err, http.StatusUnprocessableEntity, apierr.CodeValidation, tt.says)
			if a := autopayOf(t, svc, p.harbor); len(a.Methods) != 0 || slices.Contains(a.Offer.Methods, models.MethodPayPal) {
				t.Errorf("autopay may charge %+v, and offers %v", a.Methods, a.Offer.Methods)
			}
		})
	}
	// A bank account, while autopay charges a PayPal account and no bank
	// account.
	p := savingPal(t)
	bank := p.save(t, p.svc, p.harbor, models.MethodBankAccount, account(accountClears))
	_, err := p.svc.TurnOnAutopay(t.Context(), audit.Contact(p.harbor), p.harbor, bank.ID, payments.AutopayChoice{})
	refusedAs(t, err, http.StatusUnprocessableEntity, apierr.CodeValidation,
		"Autopay charges only a card or a PayPal account.")
	// A way to pay none of the three, while autopay charges all three; the
	// bank account autopay charges then cannot be removed.
	p.rules.v.Autopay.BankAccounts = true
	visa := p.save(t, p.svc, p.harbor, models.MethodCard, card(cardPays))
	if err := p.db.Model(&models.PaymentMethod{}).Where("id = ?", visa.ID).Update("kind", "giro").Error; err != nil {
		t.Fatal(err)
	}
	_, err = p.svc.TurnOnAutopay(t.Context(), audit.Contact(p.harbor), p.harbor, visa.ID, payments.AutopayChoice{})
	refusedAs(t, err, http.StatusUnprocessableEntity, apierr.CodeValidation,
		"Autopay charges only a card, a bank account or a PayPal account.")
	if _, err := p.svc.TurnOnAutopay(t.Context(), audit.Contact(p.harbor), p.harbor, bank.ID, payments.AutopayChoice{
		ChargeOn: models.ChargeOnIssued,
		Words:    agreeTo("TEST BANK ••6789", "on the day it is issued", ""),
	}); err != nil {
		t.Fatal(err)
	}
	err = p.svc.RemoveMethod(t.Context(), audit.Contact(p.harbor), p.harbor, bank.ID)
	refusedAs(t, err, http.StatusConflict, apierr.CodeInUse,
		"Autopay charges this bank account. Move autopay to another, or turn it off, first.")
}

// The subscription a saving began on not found for the database failing is
// an error, and nothing is saved.
func TestSavingForAutopayFromASubscriptionThatFails(t *testing.T) {
	p := savingPal(t)
	sub := p.subscribe(t, p.harbor, "Managed IT", models.SubscriptionActive)
	testsupport.Fail(t, p.db, testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"})
	_, _, err := p.savesForAutopay(t, agreeTo("this PayPal account", "on the day it is issued", palFee), sub.ID)
	if err == nil || !strings.Contains(err.Error(), "find the subscription the saving began on") {
		t.Errorf("got %v", err)
	}
	var n int64
	if err := p.db.Model(&models.MethodSetup{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("%d savings, %v", n, err)
	}
}

// autopaidByPayPal is Harbor with autopay on, charging a PayPal account of
// payer's, for their subscription Managed IT, which charges itself; and
// INV-2026-0434, $1,250.00, the subscription's run of December 8, waiting
// for autopay to charge it then, as autopaid makes one for a card.
func (p *palWorld) autopaidByPayPal(t *testing.T, payer string) (models.PaymentMethod, models.Invoice) {
	t.Helper()
	p.rules.v.Autopay = charges()
	if err := p.db.Model(&p.harbor).Update("contact", "Dana Whitlock").Error; err != nil {
		t.Fatal(err)
	}
	m := p.withAccount(t, payer)
	if err := p.db.Model(&models.Customer{}).Where("id = ?", p.harbor.ID).
		Updates(map[string]any{"autopay": models.AutopayOn, "autopay_method_id": m.ID}).Error; err != nil {
		t.Fatal(err)
	}
	sub := p.subscribe(t, p.harbor, "Managed IT", models.SubscriptionActive)
	if err := p.db.Model(&sub).Update("charge_itself", true).Error; err != nil {
		t.Fatal(err)
	}
	inv := p.invoice(t, p.harbor, "INV-2026-0434", 125000, "2027-01-07")
	if err := p.db.Model(&inv).Updates(map[string]any{
		"issued_on": "2026-12-08", "subscription_id": sub.ID, "run_on": "2026-12-08", "autopay_on": "2026-12-08",
		"autopay_state": models.AutopayWaiting,
	}).Error; err != nil {
		t.Fatal(err)
	}
	p.svc.ChargeWith(payments.Charging{AdminPage: site + "/admin"})
	p.harbor = p.customerNow(t, p.harbor)
	return m, p.reread(t, inv)
}

// Settings counts the customers whose autopay charges a PayPal account now:
// not one whose autopay is paused, nor one taken off the lists. Customers can
// save one while Payments allows it, and not in a currency PayPal is not
// offered in.
func TestCountingTheCustomersAutopayChargesAPayPalAccount(t *testing.T) {
	p := savingPal(t)
	count := func(want int64) {
		t.Helper()
		if n, err := p.svc.OnPayPal(t.Context()); err != nil || n != want {
			t.Fatalf("OnPayPal = %d, %v; want %d", n, err, want)
		}
	}
	count(0)
	p.autopaidByPayPal(t, stay)
	count(1)
	for _, change := range []map[string]any{
		{"autopay": models.AutopayPaused},
		{"autopay": models.AutopayOn, "archived_at": p.clock},
	} {
		if err := p.db.Model(&models.Customer{}).Where("id = ?", p.harbor.ID).Updates(change).Error; err != nil {
			t.Fatal(err)
		}
		count(0)
	}

	if !p.svc.SavesPayPal("USD") || p.svc.SavesPayPal("HUF") {
		t.Fatal("PayPal accounts are saved in the wrong currencies")
	}
	p.rules.v.Payments.PayPalSaving = false
	if p.svc.SavesPayPal("USD") {
		t.Fatal("a PayPal account can be saved with Payments not allowing it")
	}
}

// Autopay charges a saved PayPal account with nobody there, as it charges a
// card, with PayPal's fee: the payment is autopay's, paid from the account,
// and the receipt goes to the customer, with the email before the charge
// naming the fee first.
func TestAutopayChargesAPayPalAccount(t *testing.T) {
	p := savingPal(t)
	_, inv := p.autopaidByPayPal(t, stay)
	// 3.5% of $1,250.00.
	const fee = 4375

	if got, err := p.svc.ChargeAutopay(t.Context(), "2026-12-05", true); err != nil ||
		got != (payments.AutopayPass{Told: 1}) {
		t.Fatalf("the day's emails: %+v, %v", got, err)
	}
	told := p.mailsOf(t, mail.TemplateAutopayBefore)
	if len(told) != 1 || told[0].Params["amount"] != "$1,293.75" || told[0].Params["fee"] != "$43.75" ||
		told[0].Params["fee_terms"] != "3.5%" || told[0].Params["paypal"] != true ||
		told[0].Params["method"] != "PayPal ("+stay+")" {
		t.Errorf("emailed %+v", told)
	}
	pass(t, p.svc, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
	got := p.reread(t, inv)
	if got.Status != models.InvoicePaid || got.AutopayState != models.AutopayCharged || got.AutopayTries != 1 {
		t.Errorf("the invoice is %s, autopay %s, %d tries", got.Status, got.AutopayState, got.AutopayTries)
	}
	made := p.made(t)
	if len(made) != 1 || !made[0].Autopay || made[0].Method != models.MethodPayPal || made[0].Amount != 125000 ||
		made[0].Fee != fee || made[0].PayerEmail != stay || made[0].Provider != devpaypal.Name {
		t.Fatalf("made %+v", made)
	}
	tries := p.autopayTries(t)
	if len(tries) != 1 || tries[0].Method != models.MethodPayPal || tries[0].PayerEmail != stay ||
		tries[0].FeeRate != 3500 || tries[0].Status != models.TrySucceeded {
		t.Errorf("tries %+v", tries)
	}
	if got := p.templatesQueued(t); !slices.Equal(got, []string{mail.TemplateAutopayBefore, mail.TemplateReceipt}) {
		t.Errorf("emailed %q", got)
	}
}

// A payment from the PayPal account autopay charges says, on its page, since
// when the account is saved for autopay and who agreed, from the agreement
// autopay charges it under; one without an agreement holding, or once
// autopay is paused, whether that is stored or Settings pauses it, says
// nothing of it.
func TestAPaymentFromThePayPalAccountAutopayCharges(t *testing.T) {
	p := savingPal(t)
	m, _ := p.autopaidByPayPal(t, stay)
	pass(t, p.svc, "2026-12-08", payments.AutopayPass{Tried: 1, Charged: 1})
	number := p.made(t)[0].Number
	since := func() *models.AutopayAgreement {
		t.Helper()
		f, err := p.svc.Get(t.Context(), number)
		if err != nil {
			t.Fatal(err)
		}
		return f.AutopaySince
	}
	if got := since(); got != nil {
		t.Fatalf("saved for autopay under %+v, with no agreement", got)
	}

	agreed := time.Date(2026, 12, 3, 15, 21, 0, 0, time.UTC)
	for i, a := range []models.AutopayAgreement{
		{MethodID: m.ID, Method: "PayPal", How: models.AgreedInPortal, AgreedBy: "Martha Quinn", AgreedAt: agreed},
		// An agreement that ended, and one for another method, are not it.
		{MethodID: m.ID, Method: "PayPal", How: models.AgreedInPortal, AgreedBy: "Dana Whitlock",
			AgreedAt: agreed.Add(time.Hour), EndedAt: &agreed},
		{MethodID: m.ID + 100, Method: "Visa ••4242", How: models.AgreedInPortal, AgreedBy: "Dana Whitlock",
			AgreedAt: agreed.Add(2 * time.Hour)},
	} {
		a.CustomerID, a.ChargeOn, a.Words = p.harbor.ID, models.ChargeOnIssued, "I agree."+strconv.Itoa(i)
		if err := p.db.Create(&a).Error; err != nil {
			t.Fatal(err)
		}
	}
	if got := since(); got == nil || got.AgreedBy != "Martha Quinn" || got.How != models.AgreedInPortal ||
		!got.AgreedAt.Equal(agreed) {
		t.Fatalf("saved for autopay under %+v", got)
	}

	for table, says := range map[string]string{
		"payment_methods":    "find the method autopay charges",
		"autopay_agreements": "find the agreement autopay charges the PayPal account under",
	} {
		t.Run("failing to read the "+table, func(t *testing.T) {
			testsupport.Fail(t, p.db, testsupport.Fault{Op: testsupport.Query, Table: table})
			if _, err := p.svc.Get(t.Context(), number); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), says) {
				t.Fatalf("got %v", err)
			}
		})
	}

	p.rules.v.Payments.PayPalSaving = false
	if got := since(); got != nil {
		t.Fatalf("saved for autopay under %+v, with Settings letting nobody save one", got)
	}
	p.rules.v.Payments.PayPalSaving = true
	if err := p.db.Model(&models.Customer{}).Where("id = ?", p.harbor.ID).
		Update("autopay", models.AutopayPaused).Error; err != nil {
		t.Fatal(err)
	}
	if got := since(); got != nil {
		t.Fatalf("saved for autopay under %+v, with autopay paused", got)
	}
}

// Autopay stops at an invoice it would charge to a PayPal account once
// customers may no longer save one, leaving it to be paid by hand; and one
// PayPal no longer has, which PayPal has yet to say, is a try declined.
func TestAutopayAndAPayPalAccountItNoLongerCharges(t *testing.T) {
	p := savingPal(t)
	_, inv := p.autopaidByPayPal(t, stay)
	p.rules.v.Payments.PayPalSaving = false
	pass(t, p.svc, "2026-12-08", payments.AutopayPass{})
	if got := p.reread(t, inv); got.AutopayState != models.AutopayStopped || got.Status != models.InvoiceDue {
		t.Errorf("the invoice is %s, autopay %s", got.Status, got.AutopayState)
	}

	p = savingPal(t)
	m, _ := p.autopaidByPayPal(t, stay)
	if err := p.pal.RemoveMethod(t.Context(), m.ProviderMethod); err != nil {
		t.Fatal(err)
	}
	pass(t, p.svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	tries := p.autopayTries(t)
	if len(tries) != 1 || tries[0].FailureCode != "not_found" ||
		tries[0].FailureMessage != "The saved PayPal account is no longer there." {
		t.Errorf("tries %+v", tries)
	}
}

// A PayPal account whose funding PayPal declines is tried again on the days
// Settings › Autopay sets, as a card is, and the customer is emailed, with
// PayPal's fee; one PayPal would have its payer approve fails at once, as
// nobody is there to, and, as a card whose bank wants the customer, is tried
// no more: the invoice is kept due for the customer to pay, and their
// autopay stays on.
func TestAutopayDeclinedByPayPal(t *testing.T) {
	for _, tt := range []struct {
		payer, code string
		// approve is whether PayPal wants the payer to approve the payment.
		approve bool
	}{
		{"declined@harborpine.example", "instrument_declined", false},
		{"action@harborpine.example", provider.CodeAuthenticationRequired, true},
	} {
		t.Run(tt.code, func(t *testing.T) {
			p := savingPal(t)
			_, inv := p.autopaidByPayPal(t, tt.payer)
			pass(t, p.svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
			state := models.AutopayRetrying
			if tt.approve {
				state = models.AutopayKeptDue
			}
			got := p.reread(t, inv)
			if got.Status != models.InvoiceDue || got.AutopayState != state || got.AutopayTries != 1 {
				t.Errorf("the invoice is %s, autopay %s, %d tries", got.Status, got.AutopayState, got.AutopayTries)
			}
			tries := p.autopayTries(t)
			if len(tries) != 1 || tries[0].Status != models.TryFailed || tries[0].FailureCode != tt.code ||
				tries[0].PayerEmail != tt.payer || tries[0].Fee != 4375 {
				t.Errorf("tries %+v", tries)
			}
			// Staff's pages are given the account's address, to name it by.
			if a, err := p.svc.InvoiceAutopay(t.Context(), "INV-2026-0434"); err != nil || len(a.Tries) != 1 ||
				a.Tries[0].Method != models.MethodPayPal || a.Tries[0].PayerEmail != tt.payer {
				t.Errorf("staff are shown %+v, %v", a, err)
			}
			failed := p.mailsOf(t, mail.TemplateAutopayFailed)
			if len(failed) != 1 || failed[0].Params["fee"] != "$43.75" || failed[0].Params["fee_terms"] != "3.5%" ||
				failed[0].Params["paypal"] != true || failed[0].Params["bank"] != false ||
				failed[0].Params["method"] != "PayPal ("+tt.payer+")" || failed[0].Params["approve"] != tt.approve ||
				failed[0].Params["last"] != false {
				t.Errorf("emailed %+v", failed)
			}
			if err := p.svc.AskForCard(t.Context(), sam, "INV-2026-0434"); err != nil {
				t.Fatal(err)
			}
			if asked := p.mailsOf(t, mail.TemplateAutopayNewCard); len(asked) != 1 || asked[0].Params["paypal"] != true ||
				asked[0].Params["method"] != "PayPal ("+tt.payer+")" || asked[0].Params["approve"] != tt.approve {
				t.Errorf("asked %+v", asked)
			}
			if tt.approve {
				// Nothing tries it again, nobody's autopay is paused, and staff
				// are not emailed: autopay stopped at this invoice alone.
				p.staffed(t)
				for _, day := range []string{"2026-12-11", "2026-12-15", "2026-12-22"} {
					pass(t, p.svc, day, payments.AutopayPass{})
				}
				if harbor := p.customerNow(t, p.harbor); harbor.Autopay != models.AutopayOn {
					t.Errorf("autopay is %s for Harbor", harbor.Autopay)
				}
				if stopped := p.mailsOf(t, mail.TemplateAutopayStopped); len(stopped) != 0 {
					t.Errorf("staff were told %+v", stopped)
				}
				return
			}
			pass(t, p.svc, "2026-12-10", payments.AutopayPass{})
			pass(t, p.svc, "2026-12-11", payments.AutopayPass{Tried: 1, Declined: 1})
			// The last try declined too, staff are told, by PayPal's name for it.
			p.staffed(t)
			pass(t, p.svc, "2026-12-15", payments.AutopayPass{Tried: 1, Declined: 1})
			pass(t, p.svc, "2026-12-22", payments.AutopayPass{Tried: 1, Declined: 1})
			stopped := p.mailsOf(t, mail.TemplateAutopayStopped)
			if len(stopped) == 0 || stopped[0].Params["paypal"] != true ||
				stopped[0].Params["method"] != "PayPal ("+tt.payer+")" {
				t.Errorf("staff were told %+v", stopped)
			}
		})
	}
}

// A PayPal account its payer takes the business off, in PayPal's own
// settings, pauses the autopay that charged it, as PayPal's event arrives,
// and the customer is emailed so: the invoices autopay would have charged,
// which now wait, and where to choose another method. An account autopay
// does not charge goes with no email, as does a card taken off at Stripe.
func TestAPayPalAccountRemovedPausesAutopay(t *testing.T) {
	p := savingPal(t)
	m, inv := p.autopaidByPayPal(t, stay)
	later := p.invoice(t, p.harbor, "INV-2026-0440", 40000, "2027-01-20")
	if err := p.db.Model(&later).Update("autopay_state", models.AutopayRetrying).Error; err != nil {
		t.Fatal(err)
	}
	p.events(t)
	if err := p.pal.RemoveMethod(t.Context(), m.ProviderMethod); err != nil {
		t.Fatal(err)
	}
	p.events(t)
	harbor := p.customerNow(t, p.harbor)
	if harbor.Autopay != models.AutopayPaused || harbor.AutopayMethodID != nil {
		t.Errorf("autopay is %s with %v", harbor.Autopay, harbor.AutopayMethodID)
	}
	told := p.mailsOf(t, mail.TemplateAutopayRemoved)
	if len(told) != 1 || told[0].ToAddress != harbor.Email || told[0].ToName != "Dana Whitlock" {
		t.Fatalf("emailed %+v", told)
	}
	says := told[0].Params
	list, _ := says["invoices"].([]any)
	first, _ := list[0].(map[string]any)
	if says["email"] != stay || says["first"] != "Dana" || says["methods"] != methodsPage || len(list) != 2 ||
		first["number"] != "INV-2026-0434" || first["amount"] != "$1,250.00" || first["due"] == "" {
		t.Errorf("the email says %v", says)
	}
	if got := p.reread(t, inv); got.AutopayState != models.AutopayWaiting {
		t.Errorf("the invoice is autopay %s", got.AutopayState)
	}

	// Saved again, without autopay, and removed again: nothing to pause.
	m = p.saves(t, stay)
	p.events(t)
	if err := p.pal.RemoveMethod(t.Context(), m.ProviderMethod); err != nil {
		t.Fatal(err)
	}
	p.events(t)
	if told := p.mailsOf(t, mail.TemplateAutopayRemoved); len(told) != 1 {
		t.Errorf("emailed %d times", len(told))
	}
}

// Reading whose account it was failing is an error, and the event waits to
// be applied again.
func TestAPayPalAccountRemovedWhenTheDatabaseFails(t *testing.T) {
	for _, f := range []testsupport.Fault{
		{Op: testsupport.Query, Table: "customers"},
		{Op: testsupport.Query, Table: "invoices"},
	} {
		t.Run(f.Table, func(t *testing.T) {
			p := savingPal(t)
			m, _ := p.autopaidByPayPal(t, stay)
			p.events(t)
			if err := p.pal.RemoveMethod(t.Context(), m.ProviderMethod); err != nil {
				t.Fatal(err)
			}
			testsupport.Fail(t, p.db, f)
			p.events(t)
			removed := p.eventsOf(t, provider.EventMethodRemoved)
			if len(removed) != 1 || removed[0].Status == models.EventProcessed {
				t.Errorf("the event %+v", removed)
			}
		})
	}
}

// A service without an outbox pauses autopay all the same, emailing nobody.
func TestAPayPalAccountRemovedWithoutAnOutbox(t *testing.T) {
	p := savingPal(t)
	m, _ := p.autopaidByPayPal(t, stay)
	p.svc = payments.New(p.db, p.rules, p.counts, payments.Receipts{Documents: p.paper, Links: p.links},
		payments.Options{
			Cards: p.cards, PayPal: provider.NewSwitch(devpaypal.Name, p.pal), MethodsPage: methodsPage,
			Now: func() time.Time { return p.clock },
		}, testsupport.Logger())
	p.events(t)
	if err := p.pal.RemoveMethod(t.Context(), m.ProviderMethod); err != nil {
		t.Fatal(err)
	}
	p.events(t)
	if got := p.customerNow(t, p.harbor); got.Autopay != models.AutopayPaused || len(p.outbox(t)) != 0 {
		t.Errorf("autopay is %s, with %d emails", got.Autopay, len(p.outbox(t)))
	}
}
