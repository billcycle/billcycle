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
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// cardAlwaysApproves is the stand-in's card whose bank wants every use of it
// approved, numbered as Stripe's is.
const cardAlwaysApproves = "4000002760003184"

// account is the confirmation token the stand-in's bank form makes for the
// test bank's account numbered number.
func account(number string) string { return devpay.BankToken(bankRouting, number) }

// What Activity says of the stand-in's Visa ending 4242 and of the test
// bank's account ending 6789.
var (
	visaSays = map[string]any{"method": "card", "card": "visa", "bank": "", "last4": "4242"}
	bankSays = map[string]any{"method": "bank_account", "card": "", "bank": "TEST BANK", "last4": "6789"}
)

// customerNow is customer c as they stand now, as each request in the portal
// reads them.
func (w *world) customerNow(t *testing.T, c models.Customer) models.Customer {
	t.Helper()
	var out models.Customer
	if err := w.db.Take(&out, c.ID).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// save saves what token stands for, by method, for customer c as they stand
// now, as their contact, failing the test unless it is saved: what Payment
// methods' Add does.
func (w *world) save(t *testing.T, svc *payments.Service, c models.Customer, method, token string,
) models.PaymentMethod {
	t.Helper()
	c = w.customerNow(t, c)
	m, err := svc.SaveMethod(t.Context(), audit.Contact(c), c, payments.MethodChoice{Method: method, Token: token})
	if err != nil {
		t.Fatalf("save a %s: %v", method, err)
	}
	return *m
}

// shown is what a saved method's row shows of it, as a test compares it.
func shown(m models.PaymentMethod) string {
	if m.Kind == models.MethodBankAccount {
		return fmt.Sprintf("%s %s ••%s", m.Kind, m.BankName, m.Last4)
	}
	return fmt.Sprintf("%s %s ••%s %02d/%d", m.Kind, m.CardBrand, m.Last4, m.ExpMonth, m.ExpYear)
}

// savedOf is what customer c's saved methods show, the first first, as svc
// lists them.
func savedOf(t *testing.T, svc *payments.Service, c models.Customer) []string {
	t.Helper()
	ms, err := svc.Methods(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, shown(m))
	}
	return out
}

// refusedAs is err as a refusal with status and code, saying says; it fails
// the test if err is anything else.
func refusedAs(t *testing.T, err error, status int, code apierr.Code, says string) *apierr.Error {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Status != status || e.Code != code || e.Message != says {
		t.Fatalf("got %v, want a %d %s saying %q", err, status, code, says)
	}
	return e
}

// A card a customer gives is saved to their customer at the payment
// provider, made the first time and kept on them, and asked for by its ID
// each time after; it is listed with what of it is shown, the newest first,
// and the trail says who saved it. Nothing is charged.
func TestSavingACard(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	var asked []provider.Customer
	prov := stand()
	prov.customerErr = func(c provider.Customer) error {
		asked = append(asked, c)
		return nil
	}
	svc := paying(t, w, prov)

	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)
	switch {
	case harbor.PaymentProvider != devpay.Name || !strings.HasPrefix(harbor.ProviderCustomer, "cus_dev_"):
		t.Fatalf("the customer at the provider is %q %q", harbor.PaymentProvider, harbor.ProviderCustomer)
	case len(asked) != 1 || asked[0] != (provider.Customer{Email: harbor.Email, Name: harbor.Name, Reference: harbor.Slug}):
		t.Fatalf("the provider was asked to save %+v", asked)
	case shown(visa) != "card visa ••4242 12/2030" || visa.CustomerID != harbor.ID || visa.Provider != devpay.Name ||
		!strings.HasPrefix(visa.ProviderMethod, "pm_dev_visa_4242_") ||
		visa.ProviderCustomer != harbor.ProviderCustomer || visa.SavedBy != audit.Contact(harbor).Name ||
		!visa.CreatedAt.Equal(now):
		t.Fatalf("saved %+v", visa)
	}

	w.clock = now.Add(time.Hour)
	w.save(t, svc, harbor, models.MethodCard, devpay.Token("4000000000000341", 3, 2028))
	if got := w.customerNow(t, harbor); got.ProviderCustomer != harbor.ProviderCustomer || len(asked) != 2 ||
		asked[1].ID != harbor.ProviderCustomer {
		t.Fatalf("saving another kept the customer %q, asking for %+v", got.ProviderCustomer, asked)
	}
	if got, want := savedOf(t, svc, harbor), []string{"card visa ••0341 03/2028", "card visa ••4242 12/2030"}; !slices.Equal(got, want) {
		t.Fatalf("listed %q, want %q", got, want)
	}
	trail := w.trailOf(t, payments.ActionMethodSaved)
	if len(trail) != 2 || trail[0].ActorKind != models.ActorCustomer || trail[0].ActorName != audit.Contact(harbor).Name ||
		trail[0].SubjectKind != models.SubjectCustomer || trail[0].SubjectID == nil || *trail[0].SubjectID != harbor.ID {
		t.Fatalf("the trail has %+v", trail)
	}
	if got := detailsOf(t, trail[0]); !reflect.DeepEqual(got, visaSays) {
		t.Errorf("the trail says %v, want %v", got, visaSays)
	}
	if w.tries(t) != 0 || len(w.made(t)) != 0 {
		t.Error("saving a card charged it")
	}
}

// A bank account is saved the same way, and at once: the customer signed in
// to their bank to give it, which is all the checking it needs. It is shown
// by its bank and the last four digits of its number.
func TestSavingABankAccount(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())

	acct := w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))
	if shown(acct) != "bank_account TEST BANK ••6789" || !strings.HasPrefix(acct.ProviderMethod, "pm_dev_bank_") ||
		acct.ExpMonth != 0 || acct.ExpYear != 0 || acct.CardBrand != "" {
		t.Fatalf("saved %+v", acct)
	}
	trail := w.trailOf(t, payments.ActionMethodSaved)
	if len(trail) != 1 || !reflect.DeepEqual(detailsOf(t, trail[0]), bankSays) {
		t.Fatalf("the trail has %+v", trail)
	}
	if w.tries(t) != 0 {
		t.Error("saving a bank account paid from it")
	}
}

// What cannot be saved is refused with why, before the provider is asked
// where the server can tell: a way to pay that is not one, or is not offered,
// or details missing. A bank account is saved only for a customer billed in
// US dollars, which is all one pays. A provider not set up, or out of reach,
// is a 503; a card the bank declines is refused in its words, with its code;
// details the provider cannot use are asked for again. Nothing is listed, and
// the trail says nothing.
func TestWhatIsNotSaved(t *testing.T) {
	unreachable := "The payment provider can't be reached just now. Try again in a minute."
	tests := []struct {
		name          string
		method, token string
		currency      string
		// offer changes what Settings › Payments offers, and change the
		// provider, where a case says.
		offer  func(p *settings.Payments)
		change func(prov *online)
		status int
		code   apierr.Code
		says   string
		// detail is the provider's code the refusal carries, where it has
		// one.
		detail string
	}{
		{"no way to pay", "cheque", "ctok", "USD", nil, nil,
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Choose a card or a bank account.", ""},
		{"a card without its details", models.MethodCard, " ", "USD", nil, nil,
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Type the card's details.", ""},
		{"a bank account not chosen", models.MethodBankAccount, "", "USD", nil, nil,
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Choose the bank account.", ""},
		{"cards not offered", models.MethodCard, card(cardPays), "USD",
			func(p *settings.Payments) { p.OfferCards = false }, nil,
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Choose a way to pay that is offered.", ""},
		{"bank accounts not offered", models.MethodBankAccount, account(accountClears), "USD",
			func(p *settings.Payments) { p.OfferBankAccounts = false }, nil,
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Choose a way to pay that is offered.", ""},
		{"a bank account for a customer billed in euros", models.MethodBankAccount, account(accountClears), "EUR", nil, nil,
			http.StatusUnprocessableEntity, apierr.CodeValidation,
			"A bank account can pay only invoices in US dollars.", ""},
		{"a provider not set up", models.MethodCard, card(cardPays), "USD",
			nil, func(prov *online) { prov.ready = false },
			http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"Cards and bank accounts can't be saved just now. Try again later.", ""},
		{"a provider out of reach", models.MethodCard, card(cardPays), "USD",
			nil, func(prov *online) { prov.SetDown(true) },
			http.StatusServiceUnavailable, apierr.CodeUnavailable, unreachable, ""},
		{"a provider failing as it saves", models.MethodBankAccount, account(accountClears), "USD",
			nil, func(prov *online) { prov.saveErr = fmt.Errorf("stripe: %w", provider.ErrUnavailable) },
			http.StatusServiceUnavailable, apierr.CodeUnavailable, unreachable, ""},
		{"a provider that lost the customer as it saves", models.MethodCard, card(cardPays), "USD",
			nil, func(prov *online) { prov.saveErr = fmt.Errorf("stripe: %w", provider.ErrNotFound) },
			http.StatusConflict, apierr.CodeConflict, "The payment provider has no record of that. Try again.", ""},
		{"a card the bank declines", models.MethodCard, card(cardDeclined), "USD", nil, nil,
			http.StatusPaymentRequired, apierr.CodePaymentFailed, "Your card was declined. Nothing was saved.",
			"card_declined"},
		{"a card the field could not make", models.MethodCard, "ctok_dev_nonsense", "USD", nil, nil,
			http.StatusUnprocessableEntity, apierr.CodeCardDetails, "Those details can't be used. Give them again.", ""},
		{"an account at a bank that is not the test bank", models.MethodBankAccount,
			devpay.BankToken("021000021", accountClears), "USD", nil, nil,
			http.StatusUnprocessableEntity, apierr.CodeCardDetails, "Those details can't be used. Give them again.", ""},
		{"a bank account the provider will not save, saying nothing", models.MethodBankAccount,
			account(accountClears), "USD",
			nil, func(prov *online) {
				prov.saved = &provider.Setup{ID: "seti_dev_odd", Status: provider.Failed, Bank: &provider.Bank{}}
			},
			http.StatusPaymentRequired, apierr.CodePaymentFailed, "Your bank account could not be saved. Nothing was saved.",
			""},
		{"a card the provider will not save, saying nothing", models.MethodCard, card(cardPays), "USD", nil,
			func(prov *online) {
				prov.saved = &provider.Setup{ID: "seti_dev_odd", Status: provider.Failed, Card: &provider.Card{}}
			},
			http.StatusPaymentRequired, apierr.CodePaymentFailed, "Your card was declined. Nothing was saved.", ""},
		{"a card still being checked", models.MethodCard, card(cardPays), "USD",
			nil, func(prov *online) {
				prov.saved = &provider.Setup{ID: "seti_dev_slow", Status: provider.Processing}
			},
			http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"Your bank is still checking the card. Look again in a minute.", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Harbor Pine Dental", tt.currency)
			prov := stand()
			if tt.change != nil {
				tt.change(&prov)
			}
			svc := paying(t, w, prov)
			if tt.offer != nil {
				tt.offer(&w.rules.v.Payments)
			}
			_, err := svc.SaveMethod(t.Context(), audit.Contact(c), c,
				payments.MethodChoice{Method: tt.method, Token: tt.token})
			e := refusedAs(t, err, tt.status, tt.code, tt.says)
			if got, _ := e.Details["code"].(string); got != tt.detail {
				t.Errorf("the refusal's code is %q, want %q", got, tt.detail)
			}
			prov.SetDown(false)
			if got := savedOf(t, svc, c); len(got) != 0 || len(w.trailOf(t, payments.ActionMethodSaved)) != 0 {
				t.Fatalf("listed %q", got)
			}
		})
	}
}

// A provider that fails in a way that is nobody's to put right is an error
// of the server's, and nothing is saved; so is one that says a card was saved
// without naming it.
func TestSavingWhenTheProviderFails(t *testing.T) {
	tests := []struct {
		name   string
		change func(prov *online)
	}{
		{"failing", func(prov *online) { prov.saveErr = errors.New("stripe: something broke") }},
		{"saying a card was saved without naming it", func(prov *online) {
			prov.saved = &provider.Setup{ID: "seti_dev_odd", Status: provider.Succeeded}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			tt.change(&prov)
			svc := paying(t, w, prov)
			_, err := svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor,
				payments.MethodChoice{Method: models.MethodCard, Token: card(cardPays)})
			if _, ok := apierr.As(err); err == nil || ok {
				t.Fatalf("got %v, want an error of the server's", err)
			}
			if got := savedOf(t, svc, harbor); len(got) != 0 {
				t.Fatalf("listed %q", got)
			}
		})
	}
}

// A card the bank declines while it is saved counts against the network it
// came from and the customer, as one declined while paying does, so that
// saving cannot try card numbers where paying cannot: five from one network
// within the hour, and the next card from there is refused before the
// provider is asked, saving or paying. A card from another network is saved
// as before.
func TestCardsDeclinedWhileSaving(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	var setups []provider.SetupRequest
	prov := stand()
	prov.setups = &setups
	svc := paying(t, w, prov)
	saveFrom := func(token, address string) error {
		c := w.customerNow(t, harbor)
		_, err := svc.SaveMethod(t.Context(), audit.Contact(c), c,
			payments.MethodChoice{Method: models.MethodCard, Token: token, From: address})
		return err
	}
	for range 4 {
		refusedAs(t, saveFrom(card(cardDeclined), somewhere), http.StatusPaymentRequired, apierr.CodePaymentFailed,
			"Your card was declined. Nothing was saved.")
	}
	refusedAs(t, saveFrom("ctok_dev_nonsense", somewhere), http.StatusUnprocessableEntity, apierr.CodeCardDetails,
		"Those details can't be used. Give them again.")

	asked := len(setups)
	if says, _ := refusedFor(t, saveFrom(card(cardPays), somewhere)); says != "Too many cards have been declined from your network. Try again in an hour." {
		t.Errorf("refused saying %q", says)
	}
	_, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, from(cardPays, somewhere))
	refusedFor(t, err)
	if len(setups) != asked {
		t.Errorf("the provider was asked %d more times", len(setups)-asked)
	}
	if err := saveFrom(card(cardPays), elsewhere); err != nil {
		t.Fatalf("a card from another network: %v", err)
	}
}

// A card whose bank wants it approved is not saved until it is: the refusal
// carries what the browser opens the approval with, and once the customer is
// back, what the provider says of the card then is what is done. Saved, it is
// listed once, however often the customer comes back; refused by the bank,
// it is not saved, in the bank's words.
func TestApprovingACardBeingSaved(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	svc := paying(t, w, prov)
	by := audit.Contact(harbor)
	approve := "Your bank wants you to approve this card."
	start := func(number string) (secret, setup string) {
		t.Helper()
		c := w.customerNow(t, harbor)
		_, err := svc.SaveMethod(t.Context(), by, c, payments.MethodChoice{Method: models.MethodCard, Token: card(number)})
		e := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction, approve)
		secret, _ = e.Details["client_secret"].(string)
		setup, _ = e.Details["setup"].(string)
		if secret == "" || setup == "" {
			t.Fatalf("the refusal carries %v", e.Details)
		}
		return secret, setup
	}
	back := func(setup string) (*models.PaymentMethod, error) {
		return svc.SetupReturned(t.Context(), by, w.customerNow(t, harbor), setup, 0, nil)
	}

	secret, setup := start(cardApproves)
	if got := savedOf(t, svc, harbor); len(got) != 0 {
		t.Fatalf("listed before it was approved: %q", got)
	}
	_, err := back(setup)
	refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction, approve)
	if err := prov.Authenticate(t.Context(), secret, true); err != nil {
		t.Fatal(err)
	}
	m, err := back(setup)
	if err != nil || shown(*m) != "card visa ••3155 12/2030" {
		t.Fatalf("back from approving: %+v, %v", m, err)
	}
	// Listed already, the card is refused by the index on its ID, which is
	// how it is found listed, and no error in the server's log.
	failed := testsupport.Failures(t, w.db)
	again, err := back(setup)
	if err != nil || again.ID != m.ID || len(w.trailOf(t, payments.ActionMethodSaved)) != 1 {
		t.Fatalf("back again: %+v, %v", again, err)
	}
	testsupport.Answered(t, failed())

	secret, setup = start(cardAlwaysApproves)
	if err := prov.Authenticate(t.Context(), secret, false); err != nil {
		t.Fatal(err)
	}
	_, err = back(setup)
	e := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed, "We are unable to authenticate your "+
		"payment method. Please choose a different payment method and try again. Nothing was saved.")
	if e.Details["code"] != "payment_intent_authentication_failure" {
		t.Errorf("the refusal carries %v", e.Details)
	}
	if got := savedOf(t, svc, harbor); !slices.Equal(got, []string{"card visa ••3155 12/2030"}) {
		t.Errorf("listed %q", got)
	}
}

// Coming back from a bank's approval names a setup, which is no proof of
// whose it is: one saved to another customer at the provider, or named for a
// customer with none there, answers as one that does not exist, as does one
// the provider never made. A provider not set up, or out of reach, is a 503.
func TestASetupComesBackOnlyToItsCustomer(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	lumen := w.customer(t, "Lumen Studio", "USD")
	quarry := w.customer(t, "Quarry Road Bakery", "USD")
	prov := stand()
	svc := paying(t, w, prov)
	_, err := svc.SaveMethod(t.Context(), audit.Contact(lumen), lumen,
		payments.MethodChoice{Method: models.MethodCard, Token: card(cardApproves)})
	theirs, _ := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction,
		"Your bank wants you to approve this card.").Details["setup"].(string)
	w.save(t, svc, harbor, models.MethodCard, card(cardPays))

	noSuch := "There is no such card being saved."
	tests := []struct {
		name   string
		c      models.Customer
		setup  string
		change func(prov *online)
		status int
		code   apierr.Code
		says   string
	}{
		{"none named", harbor, "", nil, http.StatusNotFound, apierr.CodeNotFound, noSuch},
		{"a name too long to be one", harbor, strings.Repeat("s", 256), nil, http.StatusNotFound, apierr.CodeNotFound, noSuch},
		{"one the provider never made", harbor, "seti_dev_nothing", nil, http.StatusNotFound, apierr.CodeNotFound, noSuch},
		{"another customer's", harbor, theirs, nil, http.StatusNotFound, apierr.CodeNotFound, noSuch},
		{"for a customer with none at the provider", quarry, theirs, nil, http.StatusNotFound, apierr.CodeNotFound, noSuch},
		{"while the provider is not set up", harbor, theirs, func(prov *online) { prov.ready = false },
			http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"Cards and bank accounts can't be saved just now. Try again later."},
		{"while the provider is out of reach", harbor, theirs,
			func(prov *online) { prov.setupErr = fmt.Errorf("stripe: %w", provider.ErrUnavailable) },
			http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"The payment provider can't be reached just now. Try again in a minute."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := prov
			if tt.change != nil {
				tt.change(&p)
			}
			c := w.customerNow(t, tt.c)
			_, err := paying(t, w, p).SetupReturned(t.Context(), audit.Contact(c), c, tt.setup, 0, nil)
			refusedAs(t, err, tt.status, tt.code, tt.says)
		})
	}
	if got := savedOf(t, svc, lumen); len(got) != 0 {
		t.Errorf("Lumen's card was saved: %q", got)
	}
}

// A card or a bank account saved in the place of another is listed, and the
// other is taken off the list, then off the customer at the provider: the
// trail says which replaced which. A bank's own approval page, for a card
// with one, sends the customer back to Payment methods told which one is
// being replaced. One replaced already, or never theirs, leaves the new one
// simply added; and the provider failing to take the old one off leaves it
// there, never listed or charged again.
func TestReplacingAMethod(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	lumen := w.customer(t, "Lumen Studio", "USD")
	var setups []provider.SetupRequest
	prov := stand()
	prov.setups = &setups
	box := catching(prov)
	svc := paying(t, w, prov)
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	replace := func(svc *payments.Service, token, method string, replaces uint64) models.PaymentMethod {
		t.Helper()
		c := w.customerNow(t, harbor)
		m, err := svc.SaveMethod(t.Context(), audit.Contact(c), c,
			payments.MethodChoice{Method: method, Token: token, Replaces: replaces})
		if err != nil {
			t.Fatal(err)
		}
		return *m
	}

	w.clock = now.Add(time.Hour)
	acct := replace(svc, account(accountClears), models.MethodBankAccount, visa.ID)
	if got := savedOf(t, svc, harbor); !slices.Equal(got, []string{shown(acct)}) {
		t.Fatalf("listed %q", got)
	}
	if want := methodsPage + "?replacing=" + strconv.FormatUint(visa.ID, 10); len(setups) != 2 ||
		setups[0].ReturnURL != methodsPage || setups[1].ReturnURL != want {
		t.Errorf("the provider was asked to save %+v", setups)
	}
	saved, removed := w.trailOf(t, payments.ActionMethodSaved), w.trailOf(t, payments.ActionMethodRemoved)
	if len(saved) != 2 || len(removed) != 1 || removed[0].ActorName != audit.Contact(harbor).Name ||
		removed[0].SubjectID == nil || *removed[0].SubjectID != harbor.ID {
		t.Fatalf("the trail has %+v and %+v", saved, removed)
	}
	if got := detailsOf(t, saved[1])["replaces"]; !reflect.DeepEqual(got, visaSays) {
		t.Errorf("the new one replaces %v", got)
	}
	if got := detailsOf(t, removed[0]); !reflect.DeepEqual(got["replaced_by"], bankSays) || got["last4"] != "4242" {
		t.Errorf("the old one says %v", got)
	}
	if sent := box.of(t, prov, "payment_method.detached"); len(sent) != 1 ||
		!bytes.Contains(sent[0].body, []byte(visa.ProviderMethod)) {
		t.Errorf("the provider took off %d", len(sent))
	}

	theirs := w.save(t, svc, lumen, models.MethodCard, card(cardPays))
	w.clock = now.Add(2 * time.Hour)
	replace(svc, card(cardInsufficient), models.MethodCard, visa.ID)
	w.clock = now.Add(3 * time.Hour)
	replace(svc, devpay.Token("5555555555554444", 1, 2031), models.MethodCard, theirs.ID)
	want := []string{"card mastercard ••4444 01/2031", "card visa ••9995 12/2030", shown(acct)}
	if got := savedOf(t, svc, harbor); !slices.Equal(got, want) || len(w.trailOf(t, payments.ActionMethodRemoved)) != 1 {
		t.Fatalf("listed %q, want %q", got, want)
	}
	if got := savedOf(t, svc, lumen); len(got) != 1 {
		t.Fatalf("Lumen's are %q", got)
	}

	stuck := prov
	stuck.removeErr = fmt.Errorf("stripe: %w", provider.ErrUnavailable)
	w.clock = now.Add(4 * time.Hour)
	replace(paying(t, w, stuck), devpay.Token("4000000000000341", 3, 2028), models.MethodCard, acct.ID)
	want = []string{"card visa ••0341 03/2028", want[0], want[1]}
	if got := savedOf(t, svc, harbor); !slices.Equal(got, want) || len(w.trailOf(t, payments.ActionMethodRemoved)) != 2 {
		t.Fatalf("listed %q, want %q", got, want)
	}
}

// A customer removes a saved card or bank account from Payment methods: it is
// taken off their customer at the provider first, as one still kept there
// could still be charged, and then off the list, and the trail says who
// removed it. One removed already, or another customer's, is not found; one
// the provider no longer has is removed all the same; and while the provider
// cannot be reached, nothing is removed.
func TestRemovingAMethod(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	lumen := w.customer(t, "Lumen Studio", "USD")
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	theirs := w.save(t, svc, lumen, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)
	by := audit.Contact(harbor)
	noSuch := "There is no such card or bank account saved."

	down := prov
	down.removeErr = fmt.Errorf("stripe: %w", provider.ErrUnavailable)
	refusedAs(t, paying(t, w, down).RemoveMethod(t.Context(), by, harbor, visa.ID), http.StatusServiceUnavailable,
		apierr.CodeUnavailable, "The payment provider can't be reached just now. Try again in a minute.")
	refusedAs(t, svc.RemoveMethod(t.Context(), by, harbor, theirs.ID), http.StatusNotFound, apierr.CodeNotFound, noSuch)
	if len(savedOf(t, svc, harbor)) != 1 || len(savedOf(t, svc, lumen)) != 1 {
		t.Fatal("a method was removed")
	}

	if err := svc.RemoveMethod(t.Context(), by, harbor, visa.ID); err != nil {
		t.Fatal(err)
	}
	removed := w.trailOf(t, payments.ActionMethodRemoved)
	switch {
	case len(savedOf(t, svc, harbor)) != 0:
		t.Fatal("still listed")
	case len(removed) != 1 || removed[0].ActorKind != models.ActorCustomer || removed[0].ActorName != by.Name ||
		removed[0].SubjectID == nil || *removed[0].SubjectID != harbor.ID:
		t.Fatalf("the trail has %+v", removed)
	case !reflect.DeepEqual(detailsOf(t, removed[0]), visaSays):
		t.Errorf("the trail says %v", detailsOf(t, removed[0]))
	}
	if sent := box.of(t, prov, "payment_method.detached"); len(sent) != 1 ||
		!bytes.Contains(sent[0].body, []byte(visa.ProviderMethod)) {
		t.Errorf("the provider took off %d", len(sent))
	}
	refusedAs(t, svc.RemoveMethod(t.Context(), by, harbor, visa.ID), http.StatusNotFound, apierr.CodeNotFound, noSuch)

	acct := w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))
	gone := prov
	gone.removeErr = fmt.Errorf("stripe: %w", provider.ErrNotFound)
	if err := paying(t, w, gone).RemoveMethod(t.Context(), by, harbor, acct.ID); err != nil {
		t.Fatal(err)
	}
	if len(savedOf(t, svc, harbor)) != 0 || len(w.trailOf(t, payments.ActionMethodRemoved)) != 2 {
		t.Error("one the provider no longer had is still listed")
	}

	// Removed by another request while the provider was asked: once is
	// enough, and the trail says so once.
	again := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	racing := prov
	racing.removing = func() {
		if err := w.db.Delete(&models.PaymentMethod{}, again.ID).Error; err != nil {
			t.Error(err)
		}
	}
	if err := paying(t, w, racing).RemoveMethod(t.Context(), by, harbor, again.ID); err != nil {
		t.Fatal(err)
	}
	if n := len(w.trailOf(t, payments.ActionMethodRemoved)); n != 2 {
		t.Errorf("the trail has %d removals, want the 2 before", n)
	}
}

// Saved methods kept by a provider the server no longer takes payments
// through cannot pay through the one it does: they are neither listed nor
// found, to remove or to pay with. With no provider at all, nothing is
// listed, and nothing can be saved.
func TestMethodsKeptElsewhere(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	old := models.PaymentMethod{
		CustomerID: harbor.ID, Provider: "stripe", ProviderMethod: "pm_1Old", ProviderCustomer: "cus_Old",
		Kind: models.MethodCard, CardBrand: "visa", Last4: "4242", ExpMonth: 1, ExpYear: 2029, SavedBy: "Ana",
		CreatedAt: now,
	}
	if err := w.db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	by := audit.Contact(harbor)
	noSuch := "There is no such card or bank account saved."
	cannot := "Cards and bank accounts can't be saved just now. Try again later."

	svc := paying(t, w, stand())
	if got := savedOf(t, svc, harbor); len(got) != 0 {
		t.Fatalf("listed %q", got)
	}
	_, err := svc.Method(t.Context(), harbor.ID, old.ID)
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, noSuch)
	refusedAs(t, svc.RemoveMethod(t.Context(), by, harbor, old.ID), http.StatusNotFound, apierr.CodeNotFound, noSuch)
	_, err = svc.PayOnline(t.Context(), by, harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0406"}, Method: models.MethodCard}, Saved: old.ID,
	})
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, noSuch)

	ms, err := w.svc.Methods(t.Context(), harbor.ID)
	if err != nil || ms == nil || len(ms) != 0 {
		t.Fatalf("with no provider, Methods = %v, %v", ms, err)
	}
	_, err = w.svc.Method(t.Context(), harbor.ID, old.ID)
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, noSuch)
	_, err = w.svc.SaveMethod(t.Context(), by, harbor, payments.MethodChoice{Method: models.MethodCard, Token: card(cardPays)})
	refusedAs(t, err, http.StatusServiceUnavailable, apierr.CodeUnavailable, cannot)
	_, err = w.svc.SetupReturned(t.Context(), by, harbor, "seti_dev_any", 0, nil)
	refusedAs(t, err, http.StatusServiceUnavailable, apierr.CodeUnavailable, cannot)
}

// The customer a saved method is kept with at the provider is made once and
// kept on the customer. One kept by another provider, from before the server
// moved to this one, is made again at this one; so is one this provider no
// longer knows. While the provider cannot be reached, nothing is saved, and
// the customer keeps what they had.
func TestTheCustomerAtTheProvider(t *testing.T) {
	unreachable := func(provider.Customer) error { return fmt.Errorf("stripe: %w", provider.ErrUnavailable) }
	tests := []struct {
		name string
		// provider and id are the customer kept on them before.
		provider, id string
		fail         func(c provider.Customer) error
		// asked are the IDs the provider was asked to save the customer by.
		asked []string
		// made is whether a new customer is made and kept; failed whether
		// the saving fails.
		made, failed bool
	}{
		{"none yet", "", "", nil, []string{""}, true, false},
		{"one kept by another provider", "stripe", "cus_Live", nil, []string{""}, true, false},
		{"one this provider no longer knows", devpay.Name, "cus_gone", nil, []string{"cus_gone", ""}, true, false},
		{"one this provider has", devpay.Name, "cus_dev_kept", nil, []string{"cus_dev_kept"}, false, false},
		{"one this provider has, while it is out of reach", devpay.Name, "cus_dev_kept", unreachable,
			[]string{"cus_dev_kept"}, false, true},
		{"none yet, while the provider is out of reach", "", "", unreachable, []string{""}, false, true},
		{"one it no longer knows, while it is out of reach", devpay.Name, "cus_gone",
			func(c provider.Customer) error {
				if c.ID == "" {
					return fmt.Errorf("stripe: %w", provider.ErrUnavailable)
				}
				return nil
			},
			[]string{"cus_gone", ""}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			if err := w.db.Model(&harbor).Updates(map[string]any{
				"payment_provider": tt.provider, "provider_customer": tt.id,
			}).Error; err != nil {
				t.Fatal(err)
			}
			var asked []string
			prov := stand()
			prov.customerErr = func(c provider.Customer) error {
				asked = append(asked, c.ID)
				if tt.fail != nil {
					return tt.fail(c)
				}
				return nil
			}
			svc := paying(t, w, prov)
			c := w.customerNow(t, harbor)
			m, err := svc.SaveMethod(t.Context(), audit.Contact(c), c,
				payments.MethodChoice{Method: models.MethodCard, Token: card(cardPays)})
			if tt.failed {
				refusedAs(t, err, http.StatusServiceUnavailable, apierr.CodeUnavailable,
					"The payment provider can't be reached just now. Try again in a minute.")
			} else if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(asked, tt.asked) {
				t.Errorf("the provider was asked for %q, want %q", asked, tt.asked)
			}
			kept := w.customerNow(t, harbor)
			switch {
			case tt.made && (kept.PaymentProvider != devpay.Name || !strings.HasPrefix(kept.ProviderCustomer, "cus_dev_") ||
				kept.ProviderCustomer == tt.id || m.ProviderCustomer != kept.ProviderCustomer):
				t.Errorf("kept %q %q", kept.PaymentProvider, kept.ProviderCustomer)
			case !tt.made && (kept.PaymentProvider != tt.provider || kept.ProviderCustomer != tt.id):
				t.Errorf("kept %q %q, want what they had", kept.PaymentProvider, kept.ProviderCustomer)
			}
		})
	}
}

// Payment methods tells a customer what they paid in card fees this year:
// the fees of their card payments whose money came in this year, given back
// since or not, and none of a bank payment's, of last year's or of another
// customer's. PayPal's are added up the same way, in
// TestSavingPayPalOffered.
func TestFeesThisYear(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	w.invoice(t, harbor, "INV-2025-0102", 10000, "2025-12-31")
	lumen := w.customer(t, "Lumen Studio", "USD")
	w.invoice(t, lumen, "INV-2026-0440", 50000, "2026-12-20")
	quarry := w.customer(t, "Quarry Road Bakery", "USD")
	svc := paying(t, w, stand())
	pay := func(c models.Customer, number, method, token string) models.Payment {
		t.Helper()
		out, err := svc.PayOnline(t.Context(), audit.Contact(c), c, payments.OnlineChoice{
			Choice: payments.Choice{Invoices: []string{number}, Method: method}, Token: token,
		})
		if err != nil || out.Payment == nil {
			t.Fatalf("pay %s: %+v, %v", number, out, err)
		}
		return out.Payment.Payment
	}

	this := pay(harbor, "INV-2026-0406", models.MethodCard, card(cardPays))
	pay(harbor, "INV-2026-0435", models.MethodBankAccount, account(accountClears))
	last := pay(harbor, "INV-2025-0102", models.MethodCard, card(cardPays))
	if err := w.db.Model(&last).Update("received_on", "2025-12-30").Error; err != nil {
		t.Fatal(err)
	}
	pay(lumen, "INV-2026-0440", models.MethodCard, card(cardPays))

	if got, err := svc.FeesThisYear(t.Context(), harbor, models.MethodCard); err != nil || this.Fee == 0 || got != this.Fee {
		t.Errorf("Harbor paid %d, %v; want %d", got, err, this.Fee)
	}
	if got, err := svc.FeesThisYear(t.Context(), quarry, models.MethodCard); err != nil || got != 0 {
		t.Errorf("Quarry paid %d, %v; want none", got, err)
	}
}

// Payment methods shows a customer their saved cards and bank accounts, the
// newest first, whether or not Settings still offers their way; what saving
// another takes, as paying online is offered to them; and what they paid in
// card fees this year. The Pay page offers only the saved ones whose way is
// offered. With no provider, nothing is saved, and nothing can be.
func TestWhatPaymentMethodsShows(t *testing.T) {
	w := newWorld(t)
	harbor, _, later := harborOwes(t, w)
	prov := stand()
	svc := paying(t, w, prov)
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	w.clock = now.Add(time.Hour)
	acct := w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))
	harbor = w.customerNow(t, harbor)
	out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0406"}}, Saved: visa.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.Saving(t.Context(), harbor)
	switch {
	case err != nil:
		t.Fatal(err)
	case len(got.Saved) != 2 || got.Saved[0].ID != acct.ID || got.Saved[1].ID != visa.ID:
		t.Errorf("saved %+v", got.Saved)
	case got.CardFees != out.Payment.Payment.Fee || got.CardFees == 0:
		t.Errorf("card fees %d, want %d", got.CardFees, out.Payment.Payment.Fee)
	case !got.Offer.Ready || got.Offer.Provider != devpay.Name || got.Offer.Currency != "USD" ||
		!slices.Equal(got.Offer.Methods, []string{models.MethodCard, models.MethodBankAccount}) ||
		got.Offer.FeePercent != 3 || got.Offer.FeeFixed != 30:
		t.Errorf("saving another takes %+v", got.Offer)
	}
	toPay, err := svc.ToPay(t.Context(), harbor, true)
	if err != nil || len(toPay.Saved) != 2 || toPay.Saved[0].ID != acct.ID {
		t.Fatalf("Pay offers %+v, %v", toPay, err)
	}
	// Whoever may not pay with a saved one is offered what is owed, and
	// none of them.
	if mine, err := svc.ToPay(t.Context(), harbor, false); err != nil || len(mine.Saved) != 0 ||
		len(mine.Invoices) != len(toPay.Invoices) || mine.Owed != toPay.Owed {
		t.Fatalf("without the saved ones, Pay offers %+v, %v", mine, err)
	}

	w.rules.v.Payments.OfferBankAccounts = false
	if got, err := svc.Saving(t.Context(), harbor); err != nil || len(got.Saved) != 2 ||
		!slices.Equal(got.Offer.Methods, []string{models.MethodCard}) {
		t.Errorf("with bank accounts no longer offered, the page shows %+v, %v", got, err)
	}
	if toPay, err := svc.ToPay(t.Context(), harbor, true); err != nil || len(toPay.Saved) != 1 || toPay.Saved[0].ID != visa.ID {
		t.Errorf("with bank accounts no longer offered, Pay offers %+v, %v", toPay, err)
	}
	if inv := svc.ToPayInvoice(w.reread(t, later), harbor); inv.Saved == nil || len(inv.Saved) != 0 {
		t.Errorf("an invoice's link offers %+v", inv.Saved)
	}

	none, err := w.svc.Saving(t.Context(), harbor)
	if err != nil || none.Offer.Ready || none.Saved == nil || len(none.Saved) != 0 || none.CardFees != out.Payment.Payment.Fee {
		t.Errorf("with no provider, the page shows %+v, %v", none, err)
	}
}

// A customer pays with a card or a bank account they saved, chosen by its ID,
// which decides the way they pay whatever the choice says: the provider is
// asked to charge it for the customer it is kept with, with no token for a
// field to have made. Another customer's is not found, and one taken off at
// the provider since, in its dashboard, is refused with a way on. Whoever
// may not pay with a saved one is refused as their caller says, with nothing
// tried.
func TestPayingWithASavedMethod(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	w.invoice(t, harbor, "INV-2026-0441", 50000, "2027-01-09")
	lumen := w.customer(t, "Lumen Studio", "USD")
	w.invoice(t, lumen, "INV-2026-0440", 50000, "2026-12-20")
	var asked []provider.Request
	prov := stand()
	prov.asked = &asked
	svc := paying(t, w, prov)
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	acct := w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))
	harbor = w.customerNow(t, harbor)
	payWith := func(c models.Customer, number, method string, saved uint64) (*payments.Outcome, error) {
		return svc.PayOnline(t.Context(), audit.Contact(c), c, payments.OnlineChoice{
			Choice: payments.Choice{Invoices: []string{number}, Method: method}, Saved: saved,
		})
	}

	out, err := payWith(harbor, "INV-2026-0406", models.MethodBankAccount, visa.ID)
	if err != nil || out.Payment == nil {
		t.Fatalf("pay by the saved card: %+v, %v", out, err)
	}
	if p := out.Payment.Payment; p.Method != models.MethodCard || p.CardBrand != "visa" || p.Last4 != "4242" ||
		p.Fee == 0 || p.Status != models.PaymentSucceeded {
		t.Errorf("paid %+v", p)
	}
	if r := asked[0]; r.ConfirmationToken != "" || r.Customer != harbor.ProviderCustomer ||
		r.PaymentMethod != visa.ProviderMethod || r.Method != models.MethodCard {
		t.Errorf("the provider was asked %+v", r)
	}

	out, err = payWith(harbor, "INV-2026-0435", models.MethodCard, acct.ID)
	if err != nil || out.Payment == nil {
		t.Fatalf("pay by the saved account: %+v, %v", out, err)
	}
	if p := out.Payment.Payment; p.Method != models.MethodBankAccount || p.BankName != "TEST BANK" ||
		p.Last4 != "6789" || p.Fee != 0 || p.Status != models.PaymentPending {
		t.Errorf("paid %+v", p)
	}

	_, err = payWith(lumen, "INV-2026-0440", models.MethodCard, visa.ID)
	refusedAs(t, err, http.StatusNotFound, apierr.CodeNotFound, "There is no such card or bank account saved.")

	tried := len(asked)
	notYours := apierr.Forbidden("Your sign-in lets you pay invoices, but not with a saved payment method.")
	_, err = svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0441"}}, Saved: visa.ID, SavedRefused: notYours,
	})
	if !errors.Is(err, notYours) || len(asked) != tried {
		t.Fatalf("a saved card refused to whoever pays = %v, with %d asked of the provider", err, len(asked)-tried)
	}

	if err := prov.RemoveMethod(t.Context(), visa.ProviderMethod); err != nil {
		t.Fatal(err)
	}
	_, err = payWith(harbor, "INV-2026-0441", models.MethodCard, visa.ID)
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict, "That card or bank account is no longer saved. Pay another way.")
}

// The provider's events keep saved methods as it has them: a card its
// network renewed or replaced shows what it does now, and one taken off its
// customer in the provider's dashboard is taken off the list, in the
// provider's name. An event about one BillCycle does not list, or removed
// itself, is ignored. Each event's row says whose method it was about.
func TestSavedMethodsAndTheirEvents(t *testing.T) {
	t.Run("a card its network changed", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		svc := paying(t, w, prov)
		visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
		acct := w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))
		// As the network had it before: the card this one replaced.
		if err := w.db.Model(&visa).Updates(map[string]any{
			"card_brand": "mastercard", "last4": "4444", "exp_month": 1, "exp_year": 2027,
		}).Error; err != nil {
			t.Fatal(err)
		}

		tell(t, w, prov, provider.Event{
			ID: "evt_dev_renewed", Type: "payment_method.automatically_updated", Kind: provider.EventCardChanged,
			PaymentMethodID: visa.ProviderMethod,
		})
		apply(t, svc, 1)
		if got := savedOf(t, svc, harbor); !slices.Equal(got, []string{shown(acct), "card visa ••4242 12/2030"}) {
			t.Errorf("listed %q", got)
		}
		e := w.eventOf(t, "payment_method.automatically_updated")
		if e.Status != models.EventProcessed || e.CustomerID == nil || *e.CustomerID != harbor.ID ||
			e.CardBrand != "visa" || e.Last4 != "4242" {
			t.Errorf("the event is kept as %+v", e)
		}

		for _, id := range []string{acct.ProviderMethod, "pm_dev_visa_1881_01_2029_0a1b2c3d"} {
			tell(t, w, prov, provider.Event{
				ID: "evt_dev_" + id, Type: "payment_method.updated", Kind: provider.EventCardChanged, PaymentMethodID: id,
			})
			apply(t, svc, 1)
		}
		var ignored int64
		if err := w.db.Model(&models.PaymentEvent{}).Where("event_type = ? AND status = ?", "payment_method.updated",
			models.EventIgnored).Count(&ignored).Error; err != nil || ignored != 2 {
			t.Errorf("%d ignored, %v", ignored, err)
		}
	})

	t.Run("a card that cannot be read back", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		visa := w.save(t, paying(t, w, prov), harbor, models.MethodCard, card(cardPays))
		prov.cardErr = fmt.Errorf("stripe: %w", provider.ErrUnavailable)
		svc := paying(t, w, prov)
		tell(t, w, prov, provider.Event{
			ID: "evt_dev_renewed", Type: "payment_method.updated", Kind: provider.EventCardChanged,
			PaymentMethodID: visa.ProviderMethod,
		})
		apply(t, svc, 1)
		if e := w.eventOf(t, "payment_method.updated"); e.Status != models.EventPending ||
			e.LastError != "The payment provider could not be reached." || e.CustomerID == nil {
			t.Errorf("the event is kept as %+v", e)
		}
	})

	t.Run("a card removed while it was read back", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		visa := w.save(t, paying(t, w, prov), harbor, models.MethodCard, card(cardPays))
		prov.cardRead = func() {
			if err := w.db.Delete(&models.PaymentMethod{}, visa.ID).Error; err != nil {
				t.Error(err)
			}
		}
		svc := paying(t, w, prov)
		tell(t, w, prov, provider.Event{
			ID: "evt_dev_renewed", Type: "payment_method.updated", Kind: provider.EventCardChanged,
			PaymentMethodID: visa.ProviderMethod,
		})
		apply(t, svc, 1)
		if e := w.eventOf(t, "payment_method.updated"); e.Status != models.EventIgnored {
			t.Errorf("the event is kept as %+v", e)
		}
	})

	t.Run("one removed in the provider's dashboard", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		box := catching(prov)
		svc := paying(t, w, prov)
		visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
		if err := prov.RemoveMethod(t.Context(), visa.ProviderMethod); err != nil {
			t.Fatal(err)
		}
		box.takeIn(t, prov, svc, "payment_method.detached")
		apply(t, svc, 1)

		removed := w.trailOf(t, payments.ActionMethodRemoved)
		switch {
		case len(savedOf(t, svc, harbor)) != 0:
			t.Error("still listed")
		case len(removed) != 1 || removed[0].ActorKind != models.ActorSystem || removed[0].ActorName != "Stripe stand-in" ||
			removed[0].SubjectID == nil || *removed[0].SubjectID != harbor.ID:
			t.Errorf("the trail has %+v", removed)
		}
		e := w.eventOf(t, "payment_method.detached")
		if e.Status != models.EventProcessed || e.CustomerID == nil || *e.CustomerID != harbor.ID ||
			e.CardBrand != "visa" || e.Last4 != "4242" || e.ProviderMethod != visa.ProviderMethod {
			t.Errorf("the event is kept as %+v", e)
		}
	})

	t.Run("one BillCycle removed itself", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, _ := harborOwes(t, w)
		prov := stand()
		box := catching(prov)
		svc := paying(t, w, prov)
		visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
		harbor = w.customerNow(t, harbor)
		if err := svc.RemoveMethod(t.Context(), audit.Contact(harbor), harbor, visa.ID); err != nil {
			t.Fatal(err)
		}
		box.takeIn(t, prov, svc, "payment_method.detached")
		apply(t, svc, 1)
		if e := w.eventOf(t, "payment_method.detached"); e.Status != models.EventIgnored || e.CustomerID != nil {
			t.Errorf("the event is kept as %+v", e)
		}
		if removed := w.trailOf(t, payments.ActionMethodRemoved); len(removed) != 1 ||
			removed[0].ActorKind != models.ActorCustomer {
			t.Errorf("the trail has %+v", removed)
		}
	})
}

// Each statement listing, saving, removing or paying with a saved method
// sends, failed in turn, is an error that says what was being done, never
// the client's fault, and leaves the list, the customers and the trail as
// they were.
func TestEverySavedMethodStatementThatFails(t *testing.T) {
	// a is what each case acts on: Harbor with their Visa saved, a card being
	// saved for them that their bank has approved, and Lumen with nothing
	// saved.
	type a struct {
		w             *world
		prov          online
		svc           *payments.Service
		harbor, lumen models.Customer
		visa          models.PaymentMethod
		approved      string
	}
	save := func(replaces bool) func(a a) error {
		return func(a a) error {
			in := payments.MethodChoice{Method: models.MethodCard, Token: card(cardInsufficient)}
			if replaces {
				in.Replaces = a.visa.ID
			}
			_, err := a.svc.SaveMethod(t.Context(), audit.Contact(a.harbor), a.harbor, in)
			return err
		}
	}
	steps := map[string]func(a a) error{
		"list": func(a a) error {
			_, err := a.svc.Methods(t.Context(), a.harbor.ID)
			return err
		},
		"find": func(a a) error {
			_, err := a.svc.Method(t.Context(), a.harbor.ID, a.visa.ID)
			return err
		},
		"save": save(false), "replace": save(true),
		"save for Lumen": func(a a) error {
			_, err := a.svc.SaveMethod(t.Context(), audit.Contact(a.lumen), a.lumen,
				payments.MethodChoice{Method: models.MethodCard, Token: card(cardPays)})
			return err
		},
		"come back": func(a a) error {
			_, err := a.svc.SetupReturned(t.Context(), audit.Contact(a.harbor), a.harbor, a.approved, a.visa.ID, nil)
			return err
		},
		"remove": func(a a) error {
			return a.svc.RemoveMethod(t.Context(), audit.Contact(a.harbor), a.harbor, a.visa.ID)
		},
		"fees": func(a a) error {
			_, err := a.svc.FeesThisYear(t.Context(), a.harbor, models.MethodCard)
			return err
		},
		"show the page": func(a a) error {
			_, err := a.svc.Saving(t.Context(), a.harbor)
			return err
		},
		"show Pay": func(a a) error {
			_, err := a.svc.ToPay(t.Context(), a.harbor, true)
			return err
		},
		"pay": func(a a) error {
			_, err := a.svc.PayOnline(t.Context(), audit.Contact(a.harbor), a.harbor, payments.OnlineChoice{
				Choice: payments.Choice{Invoices: []string{"INV-2026-0406"}}, Saved: a.visa.ID,
			})
			return err
		},
		"take an event in": func(a a) error {
			p := a.prov
			p.verify = func(http.Header, []byte) error { return nil }
			p.parse = func([]byte) (provider.Event, error) {
				return provider.Event{
					ID: "evt_dev_gone", Type: "payment_method.detached", Kind: provider.EventMethodRemoved,
					PaymentMethodID: a.visa.ProviderMethod,
				}, nil
			}
			return paying(t, a.w, p).Receive(t.Context(), devpay.Name, nil, strings.NewReader("{}"))
		},
	}
	methods := func(op testsupport.Op, after int) []testsupport.Fault {
		return []testsupport.Fault{{Op: op, Table: "payment_methods", After: after}}
	}
	tests := []struct {
		name   string
		faults []testsupport.Fault
		step   string
		says   string
	}{
		{"listing", methods(testsupport.Query, 0), "list", "list the saved payment methods"},
		{"finding one", methods(testsupport.Query, 0), "find", "find saved payment method"},
		{"saving: the one it replaces", methods(testsupport.Query, 0), "replace", "find saved payment method"},
		{"saving: the customer at the provider", []testsupport.Fault{{Op: testsupport.Update, Table: "customers"}},
			"save for Lumen", "keep the customer's ID at the payment provider"},
		{"saving: listing it", methods(testsupport.Create, 0), "save", "list the saved payment method"},
		{"saving: its trail", []testsupport.Fault{{Op: testsupport.Create, Table: "activity"}}, "save",
			"record payments.method_saved"},
		{"saving: taking the one it replaces off", methods(testsupport.Delete, 0), "replace",
			"take saved payment method"},
		{"saving: the trail of the one it replaces", []testsupport.Fault{{Op: testsupport.Create, Table: "activity",
			After: 1}}, "replace", "record payments.method_removed"},
		{"saving: reading back one listed already", []testsupport.Fault{
			{Op: testsupport.Create, Table: "payment_methods", Err: gorm.ErrDuplicatedKey},
			{Op: testsupport.Query, Table: "payment_methods"},
		}, "save", "list the saved payment method"},
		{"coming back: the one it replaces", methods(testsupport.Query, 0), "come back", "find saved payment method"},
		{"removing: finding it", methods(testsupport.Query, 0), "remove", "find saved payment method"},
		{"removing: taking it off", methods(testsupport.Delete, 0), "remove", "take saved payment method"},
		{"removing: its trail", []testsupport.Fault{{Op: testsupport.Create, Table: "activity"}}, "remove",
			"record payments.method_removed"},
		{"the card fees", []testsupport.Fault{{Op: testsupport.Query, Table: "payments"}}, "fees",
			"add up the customer's card fees"},
		{"the page: the saved methods", methods(testsupport.Query, 0), "show the page", "list the saved payment methods"},
		{"the page: the card fees", []testsupport.Fault{{Op: testsupport.Query, Table: "payments"}}, "show the page",
			"add up the customer's card fees"},
		{"the page: PayPal's fees", []testsupport.Fault{{Op: testsupport.Query, Table: "payments", After: 1}},
			"show the page", "add up the customer's paypal fees"},
		{"Pay: the saved methods", methods(testsupport.Query, 0), "show Pay", "list the saved payment methods"},
		{"paying with one: finding it", methods(testsupport.Query, 0), "pay", "find saved payment method"},
		{"an event about one: whose it is", methods(testsupport.Query, 0), "take an event in",
			"find the saved payment method event evt_dev_gone is about"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			lumen := w.customer(t, "Lumen Studio", "USD")
			prov := stand()
			svc := paying(t, w, prov)
			visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
			harbor = w.customerNow(t, harbor)
			_, err := svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor,
				payments.MethodChoice{Method: models.MethodCard, Token: card(cardApproves)})
			e, _ := apierr.As(err)
			secret, _ := e.Details["client_secret"].(string)
			approved, _ := e.Details["setup"].(string)
			if err := prov.Authenticate(t.Context(), secret, true); err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)

			// The faults hold for the subtest alone, so that what is there
			// afterwards can be read.
			t.Run("failing", func(t *testing.T) {
				for _, f := range tt.faults {
					testsupport.Fail(t, w.db, f)
				}
				err := steps[tt.step](a{w, prov, svc, harbor, lumen, visa, approved})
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

// Each statement applying an event about a saved method sends, failed in
// turn, fails the try with what was being done, for staff to see, and leaves
// the list as it was. One that also fails the keeping of why stops the
// worker's look, to try again at its next.
func TestEverySavedMethodEventStatementThatFails(t *testing.T) {
	changed := func(m models.PaymentMethod) provider.Event {
		return provider.Event{
			ID: "evt_dev_renewed", Type: "payment_method.updated", Kind: provider.EventCardChanged,
			PaymentMethodID: m.ProviderMethod,
		}
	}
	removed := func(m models.PaymentMethod) provider.Event {
		return provider.Event{
			ID: "evt_dev_gone", Type: "payment_method.detached", Kind: provider.EventMethodRemoved,
			PaymentMethodID: m.ProviderMethod,
		}
	}
	tests := []struct {
		name  string
		event func(m models.PaymentMethod) provider.Event
		fault testsupport.Fault
		says  string
		// stops is whether keeping why it failed fails too.
		stops bool
	}{
		{"a card changed: whether it is listed", changed,
			testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, "find the saved payment method", true},
		{"a card changed: bringing it up to date", changed,
			testsupport.Fault{Op: testsupport.Update, Table: "payment_methods"}, "bring saved card", false},
		{"one removed: finding it", removed,
			testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, "find the saved payment method", true},
		{"one removed: taking it off", removed,
			testsupport.Fault{Op: testsupport.Delete, Table: "payment_methods"}, "take saved payment method", false},
		{"one removed: its trail", removed,
			testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record payments.method_removed", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			prov := stand()
			svc := paying(t, w, prov)
			ev := tt.event(w.save(t, svc, harbor, models.MethodCard, card(cardPays)))
			tell(t, w, prov, ev)
			before := w.snapshot(t)

			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				pass, err := svc.ApplyEvents(t.Context())
				switch {
				case tt.stops && (!errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says)):
					t.Fatalf("got %v, want the look stopped, saying %q", err, tt.says)
				case !tt.stops && (err != nil || pass.Tried != 1):
					t.Fatalf("ApplyEvents = %+v, %v", pass, err)
				}
			})
			e := w.eventOf(t, ev.Type)
			if !tt.stops && (e.Status != models.EventPending || !strings.Contains(e.LastError, tt.says) ||
				!strings.Contains(e.LastError, testsupport.ErrInjected.Error())) {
				t.Errorf("the event is kept as %+v", e)
			}
			if after := w.snapshot(t); after.methods != before.methods || after.activity != before.activity {
				t.Error("a failed statement left something changed")
			}
		})
	}
}
