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
	"bytes"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// agreed is a charge to the saved method with id, its agreement ticked.
func agreed(id uint64) payments.ChargeChoice { return payments.ChargeChoice{Method: id, Agreed: true} }

// chargedEntry is the trail's only entry of action, which must be Sam's and
// say it was charged; it fails the test otherwise.
func (w *world) chargedEntry(t *testing.T, action string) map[string]any {
	t.Helper()
	trail := w.trailOf(t, action)
	if len(trail) != 1 {
		t.Fatalf("the trail has %d entries of %s", len(trail), action)
	}
	a := trail[0]
	if a.ActorKind != models.ActorStaff || a.ActorName != "Sam Ortiz" || a.ActorID == nil || *a.ActorID != 7 {
		t.Errorf("the entry is %s's, %s %v", a.ActorName, a.ActorKind, a.ActorID)
	}
	out := detailsOf(t, a)
	if out["charged"] != true {
		t.Errorf("the entry says %v", out)
	}
	return out
}

// numbered is the invoice numbered number.
func (w *world) numbered(t *testing.T, number string) models.Invoice {
	t.Helper()
	var inv models.Invoice
	if err := w.db.Where("number = ?", number).Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	return inv
}

// setStatus puts the invoice numbered number in status, as voiding it, say,
// would have.
func (w *world) setStatus(t *testing.T, number, status string) {
	t.Helper()
	if err := w.db.Model(&models.Invoice{}).Where("number = ?", number).Update("status", status).Error; err != nil {
		t.Fatal(err)
	}
}

// templatesQueued is the template of every email queued, the first first.
func (w *world) templatesQueued(t *testing.T) []string {
	t.Helper()
	out := []string{}
	for _, m := range w.outbox(t) {
		out = append(out, m.Template)
	}
	return out
}

// rebuilt is a service of w's with prov, as w's rules stand now, where
// paying would set them again.
func (w *world) rebuilt(prov online) *payments.Service {
	return payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: prov, PayPage: payPage, MethodsPage: methodsPage, Now: func() time.Time { return w.clock },
	}, testsupport.Logger())
}

// A customer's saved card is charged for all that an invoice of theirs still
// owes, with the card fee, and for nothing else: the provider is asked with
// nobody there, for the customer the card is saved to. The payment is the
// staff member's who charged it, and so are the try and the trail, which says
// it was charged; the invoice is paid, and its receipt goes to the customer.
func TestChargingASavedCard(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	var asked []provider.Request
	prov := stand()
	prov.asked = &asked
	svc := paying(t, w, prov)
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)

	out, err := svc.Charge(t.Context(), sam, " INV-2026-0406 ", agreed(visa.ID))
	if err != nil || out.Payment == nil {
		t.Fatalf("charge: %+v, %v", out, err)
	}
	// 3% of $2,337.30, and 30 cents.
	const fee = 7042
	if p := out.Payment.Payment; p.Method != models.MethodCard || p.Amount != 233730 || p.Fee != fee ||
		p.Status != models.PaymentSucceeded || p.RecordedBy != "Sam Ortiz" || p.CardBrand != "visa" || p.Last4 != "4242" ||
		p.Provider != devpay.Name {
		t.Errorf("charged %+v", p)
	}
	if len(asked) != 1 {
		t.Fatalf("the provider was asked %d times", len(asked))
	}
	if r := asked[0]; !r.OffSession || r.Customer != harbor.ProviderCustomer || r.PaymentMethod != visa.ProviderMethod ||
		r.ConfirmationToken != "" || r.SaveCard || r.Method != models.MethodCard || r.Amount != 233730+fee ||
		r.Currency != "USD" || r.Description != "Invoice INV-2026-0406" || r.ReturnURL != "" {
		t.Errorf("the provider was asked %+v", r)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoicePaid || got.AmountPaid != 233730 {
		t.Errorf("INV-2026-0406 is %s, paid %d", got.Status, got.AmountPaid)
	}
	if got := w.reread(t, later); got.Status != models.InvoiceDue || got.AmountPaid != 0 {
		t.Errorf("INV-2026-0435 is %s, paid %d", got.Status, got.AmountPaid)
	}
	try, _ := w.tryOf(t, out.Try.Reference)
	if try.Status != models.TrySucceeded || try.ChargedBy != "Sam Ortiz" || try.ChargedByID == nil || *try.ChargedByID != 7 {
		t.Errorf("the try is %+v", try)
	}
	if says := w.chargedEntry(t, payments.ActionPaidOnline); says["fee"] != float64(fee) || says["card"] != "visa" {
		t.Errorf("the trail says %v", says)
	}
	mails := w.outbox(t)
	if len(mails) != 1 || mails[0].Template != mail.TemplateReceipt || mails[0].ToAddress != harbor.SendTo[0] {
		t.Errorf("emailed %+v", mails)
	}
}

// A payment's page has the card it was paid with as the customer has it
// saved, for its expiry, by its brand and last four digits; none once the
// card is no longer saved, and none for a bank account. Reading the card
// failing fails the page with what was being done.
func TestAPaymentsPageHasTheCardItWasPaidWith(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	acct := w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))
	byCard, err := svc.Charge(t.Context(), sam, "INV-2026-0406", agreed(visa.ID))
	if err != nil || byCard.Payment == nil {
		t.Fatalf("charge the card: %+v, %v", byCard, err)
	}
	byBank, err := svc.Charge(t.Context(), sam, "INV-2026-0435", agreed(acct.ID))
	if err != nil || byBank.Payment == nil {
		t.Fatalf("charge the bank account: %+v, %v", byBank, err)
	}
	if got := byCard.Payment.Saved; got == nil || got.ID != visa.ID || got.ExpMonth != visa.ExpMonth ||
		got.ExpYear != visa.ExpYear || visa.ExpYear == 0 {
		t.Errorf("paid with %+v, saved as %+v", got, visa)
	}
	if got := byBank.Payment.Saved; got != nil {
		t.Errorf("a bank payment was paid with %+v", got)
	}

	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
		_, err := svc.Get(t.Context(), byCard.Payment.Payment.Number)
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find the card the payment was paid with") {
			t.Fatalf("got %v", err)
		}
	})

	if err := svc.RemoveKept(t.Context(), sam, "harbor-pine-dental", visa.ID); err != nil {
		t.Fatal(err)
	}
	if f, err := svc.Get(t.Context(), byCard.Payment.Payment.Number); err != nil || f.Saved != nil {
		t.Errorf("once removed, paid with %+v (%v)", f, err)
	}
}

// A saved bank account is charged as one the customer pays from: the payment
// starts at once, clearing until the bank confirms it, with no fee, and the
// customer is emailed that it started. It is the staff member's, as a card's
// charge is, and stays theirs once the bank confirms it.
func TestChargingASavedBankAccount(t *testing.T) {
	w := newWorld(t)
	harbor, _, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	acct := w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))

	out, err := svc.Charge(t.Context(), sam, "INV-2026-0435", agreed(acct.ID))
	if err != nil || out.Payment == nil {
		t.Fatalf("charge: %+v, %v", out, err)
	}
	p := out.Payment.Payment
	if p.Method != models.MethodBankAccount || p.Amount != 195750 || p.Fee != 0 || p.Status != models.PaymentPending ||
		p.RecordedBy != "Sam Ortiz" || p.BankName != "TEST BANK" || p.Last4 != "6789" {
		t.Errorf("charged %+v", p)
	}
	if got := w.reread(t, later); got.Status != models.InvoiceDue || got.AmountClearing != 195750 {
		t.Errorf("INV-2026-0435 is %s, clearing %d", got.Status, got.AmountClearing)
	}
	if says := w.chargedEntry(t, payments.ActionBankStarted); says["bank"] != "TEST BANK" {
		t.Errorf("the trail says %v", says)
	}
	if got := w.templatesQueued(t); !slices.Equal(got, []string{mail.TemplateBankStarted}) {
		t.Errorf("emailed %q", got)
	}

	w.answer(t, prov, box, svc, provider.Result{ID: p.ProviderPayment}, devpay.SimulateClear)
	apply(t, svc, 1)
	if got := w.payment(t, p.ID); got.Status != models.PaymentSucceeded || got.RecordedBy != "Sam Ortiz" {
		t.Errorf("cleared, it is %+v", got)
	}
	if got := w.reread(t, later); got.Status != models.InvoicePaid {
		t.Errorf("cleared, INV-2026-0435 is %s", got.Status)
	}
}

// palAsks is PayPal's stand-in, keeping what it is asked to pay.
type palAsks struct {
	*devpaypal.Provider
	asked *[]provider.Request
}

func (a palAsks) Pay(ctx context.Context, req provider.Request) (provider.Result, error) {
	*a.asked = append(*a.asked, req)
	return a.Provider.Pay(ctx, req)
}

// A customer's saved PayPal account is charged as their card is: PayPal is
// asked with nobody there, from the account saved, for all that the invoice
// owes and PayPal's fee. The payment is the staff member's who charged it,
// paid from the account, and so are the try and the trail; the invoice is
// paid, its receipt goes to the customer, and PayPal's event of the capture
// makes nothing more of it.
func TestChargingASavedPayPalAccount(t *testing.T) {
	p := savingPal(t)
	var asked []provider.Request
	p.svc = p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, palAsks{Provider: p.pal, asked: &asked}), payPage)
	p.rules.v.Payments.PayPalSaving = true
	m := p.saves(t, stay)

	out, err := p.svc.Charge(t.Context(), sam, "INV-2026-0406", agreed(m.ID))
	if err != nil || out.Payment == nil {
		t.Fatalf("charge: %+v, %v", out, err)
	}
	// 3.5% of $2,337.30.
	const fee = 8181
	if got := out.Payment.Payment; got.Method != models.MethodPayPal || got.Amount != 233730 || got.Fee != fee ||
		got.Status != models.PaymentSucceeded || got.RecordedBy != "Sam Ortiz" || got.PayerEmail != stay ||
		got.Provider != devpaypal.Name || got.ProviderCharge == "" {
		t.Errorf("charged %+v", got)
	}
	if len(asked) != 1 {
		t.Fatalf("PayPal was asked %d times", len(asked))
	}
	if r := asked[0]; !r.OffSession || r.PaymentMethod != m.ProviderMethod || r.Customer != m.ProviderCustomer ||
		r.Method != models.MethodPayPal || r.Amount != 233730+fee || r.Currency != "USD" ||
		r.Description != "Invoice INV-2026-0406" || r.ReturnURL != "" {
		t.Errorf("PayPal was asked %+v", r)
	}
	try, _ := p.tryOf(t, out.Try.Reference)
	if try.Status != models.TrySucceeded || try.ChargedBy != "Sam Ortiz" || try.PayerEmail != stay ||
		try.FeeRate != 3500 {
		t.Errorf("the try is %+v", try)
	}
	if says := p.chargedEntry(t, payments.ActionPaidOnline); says["fee"] != float64(fee) ||
		says["method"] != models.MethodPayPal {
		t.Errorf("the trail says %v", says)
	}
	if got := p.numbered(t, "INV-2026-0406"); got.Status != models.InvoicePaid || got.AmountPaid != 233730 {
		t.Errorf("INV-2026-0406 is %s, paid %d", got.Status, got.AmountPaid)
	}
	p.events(t)
	if got := p.made(t); len(got) != 1 || got[0].Status != models.PaymentSucceeded {
		t.Errorf("made %+v", got)
	}
	if got := p.templatesQueued(t); !slices.Equal(got, []string{mail.TemplateReceipt}) {
		t.Errorf("emailed %q", got)
	}
}

// A PayPal account is refused as a card is: PayPal declining its funding,
// and PayPal wanting its payer to approve the payment, which nobody is there
// to do, in PayPal's words; one taken off at PayPal as no longer saved; and
// PayPal while Settings › Payments no longer offers it, or while PayPal
// takes no payments. Nothing is charged, and the invoice still owes it all.
func TestChargesOfPayPalRefused(t *testing.T) {
	tests := []struct {
		name, payer string
		// meanwhile happens before the charge, to the account saved.
		meanwhile func(t *testing.T, p *palWorld, m models.PaymentMethod)
		status    int
		code      apierr.Code
		says      string
		// declined is the code the refusal carries, "" for none.
		declined string
	}{
		{"declined by PayPal", "declined@harborpine.example", nil,
			http.StatusPaymentRequired, apierr.CodePaymentFailed, "PayPal declined the payment. Nothing was charged.",
			"instrument_declined"},
		{"the payer wanted", "action@harborpine.example", nil,
			http.StatusPaymentRequired, apierr.CodePaymentFailed,
			"PayPal wants the customer to approve this payment themselves. Nothing was charged.",
			provider.CodeAuthenticationRequired},
		{"taken off at PayPal", stay,
			func(t *testing.T, p *palWorld, m models.PaymentMethod) {
				if err := p.pal.RemoveMethod(t.Context(), m.ProviderMethod); err != nil {
					t.Fatal(err)
				}
			},
			http.StatusConflict, apierr.CodeConflict, "That PayPal account is no longer saved.", ""},
		{"PayPal no longer offered", stay,
			func(_ *testing.T, p *palWorld, _ models.PaymentMethod) { p.rules.v.Payments.OfferPayPal = false },
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Settings › Payments no longer offers PayPal.", ""},
		{"PayPal taking no payments", stay,
			func(t *testing.T, p *palWorld, _ models.PaymentMethod) {
				p.svc = p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, nil), payPage)
			},
			http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"Payments can't be taken online just now. Try again later.", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			m := p.saves(t, tt.payer)
			if tt.meanwhile != nil {
				tt.meanwhile(t, p, m)
			}
			_, err := p.svc.Charge(t.Context(), sam, "INV-2026-0406", agreed(m.ID))
			e := refusedAs(t, err, tt.status, tt.code, tt.says)
			if tt.declined != "" {
				try, _ := p.tryOf(t, e.Details["reference"].(string))
				if e.Details["code"] != tt.declined || try.Status != models.TryFailed || try.FailureCode != tt.declined ||
					try.ChargedBy != "Sam Ortiz" {
					t.Errorf("the refusal carries %v, the try is %+v", e.Details, try)
				}
			}
			if got := p.numbered(t, "INV-2026-0406"); got.Status != models.InvoiceDue || len(p.made(t)) != 0 {
				t.Errorf("INV-2026-0406 is %s, with %d payments", got.Status, len(p.made(t)))
			}
		})
	}
}

// A charge the provider was still working on when it answered is landed by
// the provider's event as the staff member's, not the customer's: the
// payment and its trail are theirs.
func TestAChargeLandedByItsEvent(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	slow := stand()
	slow.answer = &provider.Result{ID: "pi_dev_slow", Status: provider.Processing}

	out, err := paying(t, w, slow).Charge(t.Context(), sam, "INV-2026-0406", agreed(visa.ID))
	if err != nil || out.Payment != nil || out.Try.Status != models.TryProcessing {
		t.Fatalf("charge: %+v, %v", out, err)
	}
	through := stand()
	through.read = &provider.Result{
		ID: "pi_dev_slow", Status: provider.Succeeded, Amount: out.Try.Gross(), Currency: "usd",
		Reference: out.Try.Reference, Card: &provider.Card{Brand: "visa", Last4: "4242"},
	}
	tell(t, w, through, provider.Event{
		ID: "evt_dev_slow", Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: "pi_dev_slow",
	})
	apply(t, paying(t, w, through), 1)

	made := w.made(t)
	if len(made) != 1 || made[0].RecordedBy != "Sam Ortiz" || made[0].Status != models.PaymentSucceeded {
		t.Fatalf("made %+v", made)
	}
	w.chargedEntry(t, payments.ActionPaidOnline)
	if got := w.reread(t, sooner); got.Status != models.InvoicePaid {
		t.Errorf("INV-2026-0406 is %s", got.Status)
	}
}

// What is not charged is refused before the provider is asked, and nothing is
// written down: a charge whose agreement was not ticked; an invoice nobody
// has, a draft, or one with nothing owed; a card or bank account that is not
// the invoice's customer's; a way Settings › Payments no longer offers; and
// any charge while the provider takes no payments.
func TestWhatIsNotCharged(t *testing.T) {
	tests := []struct {
		name   string
		number string
		// method is which saved method is charged: "" for Harbor's card,
		// "bank" for their bank account, "lumen" for another customer's card.
		method string
		agreed bool
		// meanwhile happens before the charge.
		meanwhile func(t *testing.T, w *world, svc *payments.Service, prov *online)
		status    int
		code      apierr.Code
		says      string
	}{
		{"the agreement not ticked", "INV-2026-0406", "", false, nil,
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Tick that the customer agreed to this charge."},
		{"an invoice nobody has", "INV-2026-9999", "", true, nil,
			http.StatusNotFound, apierr.CodeNotFound, `There is no invoice "INV-2026-9999".`},
		{"an invoice paid already", "INV-2026-0406", "", true,
			func(t *testing.T, w *world, _ *payments.Service, _ *online) {
				w.record(t, check(w.named(t, "harbor-pine-dental"), w.numbered(t, "INV-2026-0406"), 233730))
			},
			http.StatusConflict, apierr.CodeConflict, "INV-2026-0406 is paid already."},
		{"a void invoice", "INV-2026-0406", "", true,
			func(t *testing.T, w *world, _ *payments.Service, _ *online) {
				w.setStatus(t, "INV-2026-0406", models.InvoiceVoid)
			},
			http.StatusConflict, apierr.CodeConflict, "INV-2026-0406 is void: nothing is owed on it."},
		{"a draft", "INV-2026-0406", "", true,
			func(t *testing.T, w *world, _ *payments.Service, _ *online) {
				w.setStatus(t, "INV-2026-0406", models.InvoiceDraft)
			},
			http.StatusNotFound, apierr.CodeNotFound, `There is no invoice "INV-2026-0406".`},
		{"another customer's card", "INV-2026-0406", "lumen", true, nil,
			http.StatusNotFound, apierr.CodeNotFound, "There is no such card or bank account saved."},
		{"cards no longer offered", "INV-2026-0406", "", true,
			func(t *testing.T, w *world, _ *payments.Service, _ *online) { w.rules.v.Payments.OfferCards = false },
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Settings › Payments no longer offers cards."},
		{"bank accounts no longer offered", "INV-2026-0406", "bank", true,
			func(t *testing.T, w *world, _ *payments.Service, _ *online) {
				w.rules.v.Payments.OfferBankAccounts = false
			},
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Settings › Payments no longer offers bank accounts."},
		{"a provider not taking payments", "INV-2026-0406", "", true,
			func(t *testing.T, w *world, _ *payments.Service, prov *online) { prov.ready = false },
			http.StatusServiceUnavailable, apierr.CodeUnavailable, "Payments can't be taken online just now. Try again later."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			lumen := w.customer(t, "Lumen Studio", "USD")
			var asked []provider.Request
			prov := stand()
			prov.asked = &asked
			svc := paying(t, w, prov)
			methods := map[string]models.PaymentMethod{
				"":      w.save(t, svc, harbor, models.MethodCard, card(cardPays)),
				"bank":  w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears)),
				"lumen": w.save(t, svc, lumen, models.MethodCard, card(cardPays)),
			}
			if tt.meanwhile != nil {
				tt.meanwhile(t, w, svc, &prov)
				svc = w.rebuilt(prov)
			}
			before := w.tries(t)
			_, err := svc.Charge(t.Context(), sam, tt.number,
				payments.ChargeChoice{Method: methods[tt.method].ID, Agreed: tt.agreed})
			refusedAs(t, err, tt.status, tt.code, tt.says)
			if len(asked) != 0 || w.tries(t) != before {
				t.Errorf("the provider was asked %d times, and %d tries written", len(asked), w.tries(t)-before)
			}
		})
	}
}

// A card the bank declines is refused in the bank's words, with the
// provider's code, and so is one whose bank wants the customer to approve
// the payment, which nobody is there to do, in BillCycle's. Nothing is
// charged, the try keeps why, and the invoice still owes it all. Declines are not counted against
// the customer, who can still pay with another card in the portal.
func TestChargesTheBankDeclines(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, _ := harborOwes(t, w)
	prov := stand()
	svc := paying(t, w, prov)
	short := w.save(t, svc, harbor, models.MethodCard, card(cardInsufficient))
	c := w.customerNow(t, harbor)
	_, err := svc.SaveMethod(t.Context(), audit.Contact(c), c,
		payments.MethodChoice{Method: models.MethodCard, Token: card(cardAlwaysApproves)})
	e := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction,
		"Your bank wants you to approve this card.")
	if err := prov.Authenticate(t.Context(), e.Details["client_secret"].(string), true); err != nil {
		t.Fatal(err)
	}
	asks, err := svc.SetupReturned(t.Context(), audit.Contact(c), w.customerNow(t, harbor), e.Details["setup"].(string), 0, nil)
	if err != nil {
		t.Fatal(err)
	}

	for range 6 {
		_, err = svc.Charge(t.Context(), sam, "INV-2026-0406", agreed(short.ID))
		e = refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed,
			"Your card has insufficient funds. Nothing was charged.")
		if e.Details["code"] != "insufficient_funds" {
			t.Errorf("the refusal carries %v", e.Details)
		}
	}
	try, _ := w.tryOf(t, e.Details["reference"].(string))
	if try.Status != models.TryFailed || try.FailureCode != "insufficient_funds" || try.ChargedBy != "Sam Ortiz" {
		t.Errorf("the try is %+v", try)
	}

	_, err = svc.Charge(t.Context(), sam, "INV-2026-0406", agreed(asks.ID))
	e = refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed,
		"The bank wants the customer to approve this payment themselves. Nothing was charged.")
	if e.Details["code"] != provider.CodeAuthenticationRequired {
		t.Errorf("the refusal carries %v", e.Details)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoiceDue || got.AmountPaid != 0 || len(w.made(t)) != 0 {
		t.Errorf("INV-2026-0406 is %s, paid %d, by %d payments", got.Status, got.AmountPaid, len(w.made(t)))
	}

	paid, err := svc.PayOnline(t.Context(), audit.Contact(c), w.customerNow(t, harbor), from(cardPays, somewhere))
	if err != nil || paid.Payment == nil {
		t.Errorf("the customer pays: %+v, %v", paid, err)
	}
}

// A charge the provider did not answer stays started, as whether it took the
// money is not known, and is refused as the provider being out of reach. A
// card or bank account the provider no longer has is refused as no longer
// saved, and the charge failed, as nothing was charged.
func TestChargesTheProviderDoesNotAnswer(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   apierr.Code
		says   string
		state  string
		kept   string
	}{
		{"out of reach", provider.ErrUnavailable, http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"The payment provider can't be reached just now. Try again in a minute.", models.TryStarted, ""},
		{"the card gone", provider.ErrNotFound, http.StatusConflict, apierr.CodeConflict,
			"That card or bank account is no longer saved.", models.TryFailed, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			svc := paying(t, w, stand())
			visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
			down := stand()
			down.payErr = tt.err
			_, err := paying(t, w, down).Charge(t.Context(), sam, "INV-2026-0406", agreed(visa.ID))
			e := refusedAs(t, err, tt.status, tt.code, tt.says)
			if !errors.Is(e, tt.err) {
				t.Errorf("the refusal wraps %v", e.Unwrap())
			}
			var try models.PaymentTry
			if err := w.db.Take(&try).Error; err != nil || try.Status != tt.state || try.FailureCode != tt.kept ||
				try.ChargedBy != "Sam Ortiz" {
				t.Errorf("the try is %+v, %v", try, err)
			}
		})
	}
}

// Staff see a customer's saved cards and bank accounts, the newest first,
// with what charging one offers: whether the provider takes payments now,
// the ways offered in the customer's currency, and the card fee. A customer
// nobody has is not found.
func TestWhatStaffSeeOfSavedMethods(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	w.clock = w.clock.Add(time.Minute)
	w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))

	k, err := svc.Kept(t.Context(), " harbor-pine-dental ")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(k.Saved))
	for _, m := range k.Saved {
		got = append(got, shown(m)+" by "+m.SavedBy)
	}
	// Harbor names no contact, so the trail and the list name them by their
	// address.
	by := "harbor-pine-dental@example.com"
	want := []string{"bank_account TEST BANK ••6789 by " + by, "card visa ••4242 12/2030 by " + by}
	if k.Customer.ID != harbor.ID || !slices.Equal(got, want) {
		t.Errorf("kept for %s: %q", k.Customer.Name, got)
	}
	if o := k.Offer; !o.Ready || o.Provider != devpay.Name || o.Currency != "USD" ||
		!slices.Equal(o.Methods, []string{models.MethodCard, models.MethodBankAccount}) || o.FeePercent != 3 || o.FeeFixed != 30 {
		t.Errorf("offered %+v", o)
	}

	_, err = svc.Kept(t.Context(), "nobody")
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, `There is no customer "nobody".`)
}

// Staff remove a customer's saved card or bank account, at the provider and
// from the list, and the trail says who did. One that is another customer's,
// or a customer nobody has, is not found.
func TestStaffRemovingASavedMethod(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	lumen := w.customer(t, "Lumen Studio", "USD")
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	theirs := w.save(t, svc, lumen, models.MethodCard, card(cardPays))

	err := svc.RemoveKept(t.Context(), sam, "harbor-pine-dental", theirs.ID)
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, "There is no such card or bank account saved.")
	err = svc.RemoveKept(t.Context(), sam, "nobody", visa.ID)
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, `There is no customer "nobody".`)

	if err := svc.RemoveKept(t.Context(), sam, "harbor-pine-dental", visa.ID); err != nil {
		t.Fatal(err)
	}
	if got := savedOf(t, svc, harbor); len(got) != 0 {
		t.Errorf("still listed: %q", got)
	}
	if sent := box.of(t, prov, "payment_method.detached"); len(sent) != 1 ||
		!bytes.Contains(sent[0].body, []byte(visa.ProviderMethod)) {
		t.Errorf("the provider took off %d", len(sent))
	}
	trail := w.trailOf(t, payments.ActionMethodRemoved)
	if len(trail) != 1 || trail[0].ActorName != "Sam Ortiz" || trail[0].ActorKind != models.ActorStaff {
		t.Errorf("the trail is %+v", trail)
	}
}

// Each statement of staff's list, a removal and a charge, failed in turn,
// fails it with what was being done, as no fault of the client's, and
// leaves the list and the trail as they were.
func TestEveryChargeStatementThatFails(t *testing.T) {
	steps := map[string]func(svc *payments.Service, visa models.PaymentMethod) error{
		"list": func(svc *payments.Service, _ models.PaymentMethod) error {
			_, err := svc.Kept(t.Context(), "harbor-pine-dental")
			return err
		},
		"remove": func(svc *payments.Service, visa models.PaymentMethod) error {
			return svc.RemoveKept(t.Context(), sam, "harbor-pine-dental", visa.ID)
		},
		"charge": func(svc *payments.Service, visa models.PaymentMethod) error {
			_, err := svc.Charge(t.Context(), sam, "INV-2026-0406", agreed(visa.ID))
			return err
		},
	}
	fault := func(op testsupport.Op, table string) []testsupport.Fault {
		return []testsupport.Fault{{Op: op, Table: table}}
	}
	tests := []struct {
		name   string
		faults []testsupport.Fault
		step   string
		says   string
	}{
		{"listing: the customer", fault(testsupport.Query, "customers"), "list", "find the customer"},
		{"listing: the methods", fault(testsupport.Query, "payment_methods"), "list", "list the saved payment methods"},
		{"removing: the customer", fault(testsupport.Query, "customers"), "remove", "find the customer"},
		{"charging: the invoice", fault(testsupport.Query, "invoices"), "charge", "find invoice INV-2026-0406"},
		{"charging: its customer", fault(testsupport.Query, "customers"), "charge",
			"find the customer of INV-2026-0406"},
		{"charging: the card", fault(testsupport.Query, "payment_methods"), "charge", "find saved payment method"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			svc := paying(t, w, stand())
			visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
			before := w.snapshot(t)

			// The faults hold for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				for _, f := range tt.faults {
					testsupport.Fail(t, w.db, f)
				}
				err := steps[tt.step](svc, visa)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after.methods != before.methods || after.activity != before.activity {
				t.Error("a failed statement left something changed")
			}
		})
	}
}
