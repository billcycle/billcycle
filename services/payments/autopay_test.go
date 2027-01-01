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
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// What the portal shows a customer to agree to, word for word, for Fjord
// Works's 3% + $0.30 card fee.
const (
	agreeOff    = " You can turn this off at any time in the portal."
	agreeFee    = "\n\nA 3% + $0.30 card fee is added to each card payment."
	agreeFeeAll = "\n\nA 3% + $0.30 card fee is added to each card payment. A bank account has none."
)

// agreeTo is what a customer agrees to for autopay to charge what (a method as
// shown, or "this card") on the day when ("on the day it is issued").
func agreeTo(what, when, fee string) string {
	return "You let Fjord Works charge " + what + " for each of your subscription invoices " + when + "." + agreeOff +
		fee
}

// autopayOf is customer c's autopay as svc shows it, failing the test if it
// cannot be read.
func autopayOf(t *testing.T, svc *payments.Service, c models.Customer) *payments.Autopay {
	t.Helper()
	a, err := svc.AutopayOf(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// agreementsOf are customer c's autopay agreements, the first first.
func (w *world) agreementsOf(t *testing.T, c models.Customer) []models.AutopayAgreement {
	t.Helper()
	var out []models.AutopayAgreement
	if err := w.db.Where("customer_id = ?", c.ID).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// A customer turns autopay on with a saved card, agreeing to the words the
// portal showed: autopay charges it, the agreement is kept with the day, the
// method, the words and who agreed, the trail says so, and the contact is
// emailed their copy. Nothing is charged. The same agreement sent again is
// kept once; another day, or another method, is a new agreement in the place
// of the one in force.
func TestTurningAutopayOn(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)

	a := autopayOf(t, svc, harbor)
	id := strconv.FormatUint(visa.ID, 10)
	switch {
	case a.Status != models.AutopayOff || a.Method != nil || a.Agreement != nil || a.Fixed ||
		a.ChargeOn != models.ChargeOnIssued:
		t.Fatalf("before, autopay is %+v", a)
	case len(a.Methods) != 1 || a.Methods[0].ID != visa.ID || !slices.Equal(a.Offer.Methods, []string{models.MethodCard}):
		t.Fatalf("it may charge %+v, or a new %q", a.Methods, a.Offer.Methods)
	case a.Words[id][models.ChargeOnIssued] != agreeTo("Visa ••4242", "on the day it is issued", agreeFee) ||
		a.Words[id][models.ChargeOnDue] != agreeTo("Visa ••4242", "on its due date", agreeFee) ||
		a.Words[models.MethodCard][models.ChargeOnIssued] != agreeTo("this card", "on the day it is issued", agreeFee) ||
		a.Words["either"][models.ChargeOnDue] != agreeTo("this card", "on its due date", agreeFee):
		t.Fatalf("the words are %q", a.Words)
	}

	w.clock = now.Add(time.Hour)
	words := a.Words[id][models.ChargeOnIssued]
	in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: words + "\r\n", From: "203.0.113.9"}
	a, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != models.AutopayOn || a.Method == nil || a.Method.ID != visa.ID || a.Agreement == nil {
		t.Fatalf("after, autopay is %+v", a)
	}
	want := models.AutopayAgreement{
		ID: a.Agreement.ID, CustomerID: harbor.ID, MethodID: visa.ID, Method: "Visa ••4242",
		ChargeOn: models.ChargeOnIssued, Words: words, How: models.AgreedInPortal,
		AgreedBy: audit.Contact(harbor).Name, From: "203.0.113.9", AgreedAt: w.clock,
	}
	if got := *a.Agreement; !got.AgreedAt.Equal(want.AgreedAt) || (func() bool {
		got.AgreedAt = want.AgreedAt
		return got != want
	})() {
		t.Fatalf("kept %+v, want %+v", *a.Agreement, want)
	}
	if got := w.customerNow(t, harbor); got.Autopay != models.AutopayOn || got.AutopayMethodID == nil ||
		*got.AutopayMethodID != visa.ID || got.AutopayChargeOn != models.ChargeOnIssued {
		t.Fatalf("the customer has autopay %q, method %v, on %q", got.Autopay, got.AutopayMethodID, got.AutopayChargeOn)
	}
	trail := w.trailOf(t, payments.ActionAutopayOn)
	if len(trail) != 1 || trail[0].ActorKind != models.ActorCustomer || trail[0].SubjectID == nil ||
		*trail[0].SubjectID != harbor.ID {
		t.Fatalf("the trail has %+v", trail)
	}
	says := detailsOf(t, trail[0])
	if says["charge_on"] != models.ChargeOnIssued || says["card"] != "visa" || says["last4"] != "4242" ||
		says["agreement"] != float64(a.Agreement.ID) {
		t.Errorf("the trail says %v", says)
	}
	mail := w.outbox(t)
	if len(mail) != 1 || mail[0].Template != "autopay_on" || mail[0].ToAddress != harbor.Email ||
		mail[0].Params["method"] != "Visa ••4242" || mail[0].Params["when"] != models.ChargeOnIssued ||
		mail[0].Params["change"] != "on" || !reflect.DeepEqual(mail[0].Params["words"],
		[]any{agreeTo("Visa ••4242", "on the day it is issued", ""), strings.TrimPrefix(agreeFee, "\n\n")}) {
		t.Fatalf("mailed %+v", mail)
	}
	if w.tries(t) != 0 || len(w.made(t)) != 0 {
		t.Error("turning autopay on charged the card")
	}

	if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in); err != nil {
		t.Fatal(err)
	}
	if n := len(w.agreementsOf(t, harbor)); n != 1 || len(w.outbox(t)) != 1 {
		t.Fatalf("the same agreement sent again made %d, and mailed again", n)
	}

	w.clock = now.Add(2 * time.Hour)
	due := payments.AutopayChoice{ChargeOn: models.ChargeOnDue, Words: a.Words[id][models.ChargeOnDue]}
	if a, err = svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, due); err != nil {
		t.Fatal(err)
	}
	if a.ChargeOn != models.ChargeOnDue || a.Agreement.ChargeOn != models.ChargeOnDue ||
		w.customerNow(t, harbor).AutopayChargeOn != models.ChargeOnDue {
		t.Fatalf("after changing the day, autopay is %+v", a)
	}
	mc := w.save(t, svc, harbor, models.MethodCard, devpay.Token("5555555555554444", 8, 2029))
	moved := payments.AutopayChoice{ChargeOn: models.ChargeOnDue,
		Words: agreeTo("Mastercard ••4444", "on its due date", agreeFee)}
	if a, err = svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, mc.ID, moved); err != nil {
		t.Fatal(err)
	}
	if a.Method == nil || a.Method.ID != mc.ID {
		t.Fatalf("after moving it, autopay is %+v", a)
	}
	kept := w.agreementsOf(t, harbor)
	if len(kept) != 3 || kept[0].EndedAt == nil || !kept[0].EndedAt.Equal(now.Add(2*time.Hour)) ||
		kept[0].EndedBy != audit.Contact(harbor).Name || kept[1].EndedAt == nil || kept[2].EndedAt != nil ||
		kept[2].Method != "Mastercard ••4444" {
		t.Fatalf("the agreements are %+v", kept)
	}
	if len(w.trailOf(t, payments.ActionAutopayDay)) != 1 || len(w.trailOf(t, payments.ActionAutopayMoved)) != 1 {
		t.Error("the trail does not have the day changed and the method moved")
	}
	if mail := w.outbox(t); len(mail) != 3 || mail[1].Params["change"] != "day" || mail[2].Params["change"] != "moved" {
		t.Errorf("mailed %+v", mail)
	}
}

// While Settings › Autopay charges everyone on one day, the words are that
// day's alone, the customer is not asked, and their own choice is kept for
// when the day is theirs again; a business's own words are agreed to as
// written; a bank account can be charged while Settings lets it.
func TestWhatAutopayIsAgreedTo(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	bank := w.save(t, svc, harbor, models.MethodBankAccount, account("000123456789"))
	harbor = w.customerNow(t, harbor)
	id := strconv.FormatUint(bank.ID, 10)

	w.rules.v.Autopay.BankAccounts = true
	w.rules.v.Autopay.ChargeOn = models.ChargeOnDue
	a := autopayOf(t, svc, harbor)
	if !a.Fixed || a.ChargeOn != models.ChargeOnDue || len(a.Words[id]) != 1 ||
		a.Words[id][models.ChargeOnDue] != agreeTo("TEST BANK ••6789", "on its due date", "") ||
		a.Words["either"][models.ChargeOnDue] != agreeTo("this card or bank account", "on its due date", agreeFeeAll) ||
		!slices.Equal(a.Offer.Methods, []string{models.MethodCard, models.MethodBankAccount}) {
		t.Fatalf("with the day fixed, autopay is %+v", a)
	}
	in := payments.AutopayChoice{Words: a.Words[id][models.ChargeOnDue]}
	if a, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, bank.ID, in); err != nil ||
		a.Agreement.ChargeOn != models.ChargeOnDue {
		t.Fatalf("turning it on with the day fixed: %+v, %v", a, err)
	}
	if got := w.customerNow(t, harbor).AutopayChargeOn; got != models.ChargeOnIssued {
		t.Errorf("the customer's own choice became %q", got)
	}

	w.rules.v.Autopay.Agreement = "I authorize Fjord Works LLC to charge my saved method."
	if a := autopayOf(t, svc, harbor); a.Words[id][models.ChargeOnDue] != w.rules.v.Autopay.Agreement ||
		a.Words[models.MethodCard][models.ChargeOnDue] != w.rules.v.Autopay.Agreement {
		t.Fatalf("with the business's own words, the words are %q", a.Words)
	}
}

// The portal tells a customer how autopay works as Settings › Autopay &
// retries has it now: how many days before each charge they are emailed,
// none while nobody is; the days a declined charge is tried again, none
// for one try; and whether they are emailed when a try is declined.
func TestHowAutopayWorksIsTold(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	for _, c := range []struct {
		name        string
		before      bool
		days        int
		retries     string
		failed      bool
		wantBefore  int
		wantRetries []int
	}{
		{"as set", true, 3, "3,7,14", true, 3, []int{3, 7, 14}},
		{"nobody emailed first", false, 3, "3,7,14", false, 0, []int{3, 7, 14}},
		{"tried once", true, 7, "", true, 7, []int{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w.rules.v.Autopay.EmailBefore, w.rules.v.Autopay.EmailBeforeDays = c.before, c.days
			w.rules.v.Autopay.RetryDays, w.rules.v.Autopay.EmailFailed = c.retries, c.failed
			a := autopayOf(t, svc, harbor)
			if a.EmailBefore != c.wantBefore || a.Retries == nil || !slices.Equal(a.Retries, c.wantRetries) ||
				a.EmailFailed != c.failed {
				t.Errorf("autopay tells %d days before, retries %v, emailed when declined %v",
					a.EmailBefore, a.Retries, a.EmailFailed)
			}
		})
	}
}

// Autopay is refused a method it may not charge, a day not offered, somebody
// else's method, and words that have changed since the page showed them,
// which come back as they are now; nothing is agreed.
func TestWhatAutopayRefuses(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	lumen := w.customer(t, "Lumen Studio", "USD")
	svc := paying(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	bank := w.save(t, svc, harbor, models.MethodBankAccount, account("000123456789"))
	theirs := w.save(t, svc, lumen, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)
	words := agreeTo("Visa ••4242", "on the day it is issued", agreeFee)
	tests := []struct {
		name   string
		id     uint64
		in     payments.AutopayChoice
		status int
		code   apierr.Code
		says   string
	}{
		{"a bank account, while Settings lets it charge only cards", bank.ID,
			payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: words}, http.StatusUnprocessableEntity,
			apierr.CodeValidation, "Autopay charges only a card."},
		{"no day", visa.ID, payments.AutopayChoice{Words: words}, http.StatusUnprocessableEntity,
			apierr.CodeValidation, "Choose when autopay charges."},
		{"another day", visa.ID, payments.AutopayChoice{ChargeOn: "monthly", Words: words},
			http.StatusUnprocessableEntity, apierr.CodeValidation, "Choose when autopay charges."},
		{"somebody else's card", theirs.ID, payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: words},
			http.StatusNotFound, apierr.CodeNotFound, "There is no such card or bank account saved."},
		{"words that have changed", visa.ID, payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
			Words: agreeTo("Visa ••4242", "on the day it is issued", "")}, http.StatusConflict,
			apierr.CodeWordsChanged, "What you agree to has changed. Read it again before you turn autopay on."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, tt.id, tt.in)
			e := refusedAs(t, err, tt.status, tt.code, tt.says)
			if tt.code == apierr.CodeWordsChanged && e.Details["words"] != words {
				t.Errorf("the words now are given as %q", e.Details["words"])
			}
			if len(w.agreementsOf(t, harbor)) != 0 || w.customerNow(t, harbor).Autopay != models.AutopayOff {
				t.Error("a refused agreement was kept")
			}
		})
	}
}

// Turning autopay off stops it charging and ends the agreement, emailing
// nobody; the methods stay saved. Off already, it is nothing more to do.
func TestTurningAutopayOff(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)
	in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
		Words: agreeTo("Visa ••4242", "on the day it is issued", agreeFee)}
	if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in); err != nil {
		t.Fatal(err)
	}
	mailed := len(w.outbox(t))

	w.clock = now.Add(time.Hour)
	a, err := svc.TurnOffAutopay(t.Context(), sam, harbor)
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != models.AutopayOff || a.Method != nil || a.Agreement != nil || len(a.Methods) != 1 {
		t.Fatalf("after, autopay is %+v", a)
	}
	kept := w.agreementsOf(t, harbor)
	if len(kept) != 1 || kept[0].EndedAt == nil || !kept[0].EndedAt.Equal(w.clock) || kept[0].EndedBy != "Sam Ortiz" {
		t.Fatalf("the agreement is %+v", kept)
	}
	trail := w.trailOf(t, payments.ActionAutopayOff)
	if len(trail) != 1 || trail[0].ActorName != "Sam Ortiz" {
		t.Fatalf("the trail has %+v", trail)
	}
	if says := detailsOf(t, trail[0]); says["method_name"] != "Visa ••4242" ||
		says["agreement"] != float64(kept[0].ID) {
		t.Errorf("the trail says %v", says)
	}
	if len(w.outbox(t)) != mailed {
		t.Error("turning autopay off emailed somebody")
	}

	if _, err := svc.TurnOffAutopay(t.Context(), sam, harbor); err != nil {
		t.Fatal(err)
	}
	if len(w.trailOf(t, payments.ActionAutopayOff)) != 1 {
		t.Error("turning it off again did something")
	}
}

// A card saved with autopay, as the portal's Turn on autopay and Use it for
// autopay save one, is charged by autopay once it is saved, under the words
// shown for either kind or for its own; words that have changed are refused
// before anything is saved. The method autopay charges cannot be removed;
// replaced with autopay, autopay moves to the new one, and without, it
// waits for the customer to choose one.
func TestSavingAMethodForAutopay(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	svc := paying(t, w, stand())
	harbor = w.customerNow(t, harbor)
	either := agreeTo("this card", "on the day it is issued", agreeFee)

	_, err := svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor, payments.MethodChoice{
		Method: models.MethodCard, Token: card(cardPays),
		Autopay: &payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: "I agree."},
	})
	refusedAs(t, err, http.StatusConflict, apierr.CodeWordsChanged,
		"What you agree to has changed. Read it again before you turn autopay on.")
	if got := savedOf(t, svc, harbor); len(got) != 0 {
		t.Fatalf("words that changed saved %q", got)
	}
	_, err = svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor, payments.MethodChoice{
		Method: models.MethodBankAccount, Token: account("000123456789"),
		Autopay: &payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: either},
	})
	refusedAs(t, err, http.StatusUnprocessableEntity, apierr.CodeValidation, "Autopay charges only a card.")
	_, err = svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor, payments.MethodChoice{
		Method: models.MethodCard, Token: card(cardPays), Autopay: &payments.AutopayChoice{Words: either},
	})
	refusedAs(t, err, http.StatusUnprocessableEntity, apierr.CodeValidation, "Choose when autopay charges.")

	// Turning autopay on as a card is saved is turning it on, which
	// Settings › Customer portal can keep with staff: nothing is saved.
	w.rules.v.Portal.Autopay = false
	_, err = svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor, payments.MethodChoice{
		Method: models.MethodCard, Token: card(cardPays),
		Autopay: &payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: either},
	})
	refusedAs(t, err, http.StatusForbidden, apierr.CodeTurnedOff, "Fjord Works has turned this off in the portal.")
	if got := savedOf(t, svc, harbor); len(got) != 0 {
		t.Fatalf("autopay turned off saved %q", got)
	}
	w.rules.v.Portal.Autopay = true

	// With bank accounts allowed, the words shown before the customer chose
	// a card name either.
	w.rules.v.Autopay.BankAccounts = true
	either = agreeTo("this card or bank account", "on the day it is issued", agreeFeeAll)
	visa, err := svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor, payments.MethodChoice{
		Method: models.MethodCard, Token: card(cardPays),
		Autopay: &payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: either},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := autopayOf(t, svc, harbor)
	if a.Status != models.AutopayOn || a.Method == nil || a.Method.ID != visa.ID || a.Agreement.Words != either {
		t.Fatalf("saved with autopay, autopay is %+v", a)
	}
	err = svc.RemoveMethod(t.Context(), audit.Contact(harbor), harbor, visa.ID)
	refusedAs(t, err, http.StatusConflict, apierr.CodeInUse,
		"Autopay charges this card. Move autopay to another, or turn it off, first.")

	// Replaced with autopay, the new card is what it charges.
	mc, err := svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor, payments.MethodChoice{
		Method: models.MethodCard, Token: devpay.Token("5555555555554444", 8, 2029), Replaces: visa.ID,
		Autopay: &payments.AutopayChoice{ChargeOn: models.ChargeOnDue,
			Words: agreeTo("this card", "on its due date", agreeFeeAll)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if a := autopayOf(t, svc, harbor); a.Status != models.AutopayOn || a.Method == nil || a.Method.ID != mc.ID ||
		a.ChargeOn != models.ChargeOnDue || len(w.trailOf(t, payments.ActionAutopayPaused)) != 0 {
		t.Fatalf("replaced with autopay, autopay is %+v", a)
	}

	// Replaced without, it waits for another.
	w.save(t, svc, harbor, models.MethodCard, devpay.Token("4000000000000341", 3, 2028))
	again, err := svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor, payments.MethodChoice{
		Method: models.MethodCard, Token: card(cardPays), Replaces: mc.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	a = autopayOf(t, svc, harbor)
	if a.Status != models.AutopayPaused || a.Method != nil || a.Agreement != nil || len(a.Methods) != 2 ||
		a.Methods[0].ID != again.ID {
		t.Fatalf("replaced without autopay, autopay is %+v", a)
	}
	trail := w.trailOf(t, payments.ActionAutopayPaused)
	if len(trail) != 1 || trail[0].ActorKind != models.ActorCustomer {
		t.Fatalf("the trail has %+v", trail)
	}
	if says := detailsOf(t, trail[0]); says["last4"] != "4444" || says["method_name"] != "Mastercard ••4444" {
		t.Errorf("the trail says %v", says)
	}
	for _, ag := range w.agreementsOf(t, harbor) {
		if ag.EndedAt == nil {
			t.Errorf("agreement %d holds with nothing to charge", ag.ID)
		}
	}

	// Choosing another ends the pause.
	in := payments.AutopayChoice{ChargeOn: models.ChargeOnDue,
		Words: agreeTo("Visa ••4242", "on its due date", agreeFeeAll)}
	if a, err = svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, again.ID, in); err != nil ||
		a.Status != models.AutopayOn {
		t.Fatalf("choosing another: %+v, %v", a, err)
	}
	if got := w.trailOf(t, payments.ActionAutopayOn); len(got) != 2 {
		t.Errorf("going on again is logged %d times as on", len(got))
	}
}

// A card the bank must approve is saved for autopay once it has been, as the
// customer agreed before the bank's window.
func TestApprovingACardSavedForAutopay(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	svc := paying(t, w, prov)
	harbor = w.customerNow(t, harbor)
	choice := &payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
		Words: agreeTo("this card", "on the day it is issued", agreeFee)}
	_, err := svc.SaveMethod(t.Context(), audit.Contact(harbor), harbor,
		payments.MethodChoice{Method: models.MethodCard, Token: card(cardApproves), Autopay: choice})
	e, _ := apierr.As(err)
	secret, _ := e.Details["client_secret"].(string)
	if err := prov.Authenticate(t.Context(), secret, true); err != nil {
		t.Fatal(err)
	}
	m, err := svc.SetupReturned(t.Context(), audit.Contact(harbor), w.customerNow(t, harbor),
		e.Details["setup"].(string), 0, choice)
	if err != nil {
		t.Fatal(err)
	}
	if a := autopayOf(t, svc, harbor); a.Status != models.AutopayOn || a.Method == nil || a.Method.ID != m.ID {
		t.Fatalf("approved, autopay is %+v", a)
	}
}

// A method the payment provider says was removed there pauses the autopay
// that charged it, for the customer to choose another.
func TestAMethodRemovedAtTheProviderPausesAutopay(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)
	in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
		Words: agreeTo("Visa ••4242", "on the day it is issued", agreeFee)}
	if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in); err != nil {
		t.Fatal(err)
	}
	if err := prov.RemoveMethod(t.Context(), visa.ProviderMethod); err != nil {
		t.Fatal(err)
	}
	box.takeIn(t, prov, svc, "payment_method.detached")
	apply(t, svc, 1)
	if a := autopayOf(t, svc, harbor); a.Status != models.AutopayPaused || a.Method != nil {
		t.Fatalf("with its card removed at the provider, autopay is %+v", a)
	}
	if trail := w.trailOf(t, payments.ActionAutopayPaused); len(trail) != 1 || trail[0].ActorKind != models.ActorSystem {
		t.Fatalf("the trail has %+v", trail)
	}
}

// Each statement autopay makes, failed in turn, fails what was being done
// with what it was doing, and leaves autopay as it was.
func TestEveryAutopayStatementThatFails(t *testing.T) {
	type a struct {
		w      *world
		svc    *payments.Service
		harbor models.Customer
		visa   models.PaymentMethod
		mc     models.PaymentMethod
	}
	on := func(id func(a) uint64, day string) func(a) error {
		return func(a a) error {
			m := a.visa
			if id(a) == a.mc.ID {
				m = a.mc
			}
			name := map[uint64]string{a.visa.ID: "Visa ••4242", a.mc.ID: "Mastercard ••4444"}[m.ID]
			when := map[string]string{models.ChargeOnIssued: "on the day it is issued",
				models.ChargeOnDue: "on its due date"}[day]
			_, err := a.svc.TurnOnAutopay(t.Context(), audit.Contact(a.harbor), a.harbor, m.ID,
				payments.AutopayChoice{ChargeOn: day, Words: agreeTo(name, when, agreeFee)})
			return err
		}
	}
	visa := func(a a) uint64 { return a.visa.ID }
	mc := func(a a) uint64 { return a.mc.ID }
	steps := map[string]func(a a) error{
		"show": func(a a) error {
			_, err := a.svc.AutopayOf(t.Context(), a.harbor)
			return err
		},
		"move":   on(mc, models.ChargeOnIssued),
		"again":  on(visa, models.ChargeOnIssued),
		"change": on(visa, models.ChargeOnDue),
		"off": func(a a) error {
			_, err := a.svc.TurnOffAutopay(t.Context(), sam, a.harbor)
			return err
		},
		"remove": func(a a) error {
			return a.svc.RemoveMethod(t.Context(), audit.Contact(a.harbor), a.harbor, a.mc.ID)
		},
		"save": func(a a) error {
			_, err := a.svc.SaveMethod(t.Context(), audit.Contact(a.harbor), a.harbor, payments.MethodChoice{
				Method: models.MethodCard, Token: card(cardPays),
				Autopay: &payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
					Words: agreeTo("this card", "on the day it is issued", agreeFee)},
			})
			return err
		},
		"replace": func(a a) error {
			_, err := a.svc.SaveMethod(t.Context(), audit.Contact(a.harbor), a.harbor, payments.MethodChoice{
				Method: models.MethodCard, Token: card(cardPays), Replaces: a.visa.ID,
			})
			return err
		},
	}
	fail := func(op testsupport.Op, table string, after int) []testsupport.Fault {
		return []testsupport.Fault{{Op: op, Table: table, After: after}}
	}
	// %d in what a failure says is the customer's ID, as the database gave
	// it.
	tests := []struct {
		name   string
		faults []testsupport.Fault
		step   string
		says   string
	}{
		{"showing: the customer", fail(testsupport.Query, "customers", 0), "show", "read customer"},
		{"showing: the agreement", fail(testsupport.Query, "autopay_agreements", 0), "show",
			"read customer %d's autopay agreement"},
		{"showing: the methods", fail(testsupport.Query, "payment_methods", 0), "show",
			"list the saved payment methods"},
		{"agreeing: the customer", fail(testsupport.Query, "customers", 0), "move", "lock customer"},
		{"agreeing: the agreement in force", fail(testsupport.Query, "autopay_agreements", 0), "move",
			"read customer %d's autopay agreement"},
		{"agreeing: ending it", fail(testsupport.Update, "autopay_agreements", 0), "move", "end autopay agreement"},
		{"agreeing: keeping the new", fail(testsupport.Create, "autopay_agreements", 0), "move",
			"keep customer %d's autopay agreement"},
		{"agreeing: the customer's autopay", fail(testsupport.Update, "customers", 0), "change",
			"turn autopay on for customer %d"},
		{"agreeing: the trail", fail(testsupport.Create, "activity", 0), "move", "record payments.autopay_moved"},
		{"agreeing: the email", fail(testsupport.Create, "emails", 0), "move", "queue"},
		{"turning off: the customer", fail(testsupport.Query, "customers", 0), "off", "lock customer"},
		{"turning off: the customer's autopay", fail(testsupport.Update, "customers", 0), "off",
			"stop autopay for customer %d"},
		{"turning off: the agreement", fail(testsupport.Query, "autopay_agreements", 0), "off",
			"read customer %d's autopay agreement"},
		{"turning off: ending it", fail(testsupport.Update, "autopay_agreements", 0), "off", "end autopay agreement"},
		{"turning off: the trail", fail(testsupport.Create, "activity", 0), "off", "record payments.autopay_off"},
		{"removing: whether autopay charges it", fail(testsupport.Query, "customers", 0), "remove", "read customer"},
		{"saving: the customer", fail(testsupport.Query, "customers", 0), "save", "read customer"},
		{"saving: agreeing", fail(testsupport.Create, "autopay_agreements", 0), "save",
			"keep customer %d's autopay agreement"},
		{"replacing: the customer", fail(testsupport.Query, "customers", 0), "replace", "lock customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, _ := harborOwes(t, w)
			svc := paying(t, w, stand())
			visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
			m := w.save(t, svc, harbor, models.MethodCard, devpay.Token("5555555555554444", 8, 2029))
			harbor = w.customerNow(t, harbor)
			in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
				Words: agreeTo("Visa ••4242", "on the day it is issued", agreeFee)}
			if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, visa.ID, in); err != nil {
				t.Fatal(err)
			}
			before := w.customerNow(t, harbor)
			agreements := w.agreementsOf(t, harbor)

			t.Run("failing", func(t *testing.T) {
				for _, f := range tt.faults {
					testsupport.Fail(t, w.db, f)
				}
				err := steps[tt.step](a{w, svc, harbor, visa, m})
				says := tt.says
				if strings.Contains(says, "%d") {
					says = fmt.Sprintf(says, harbor.ID)
				}
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), says) {
					t.Fatalf("got %v, want the failure, saying %q", err, says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			after := w.customerNow(t, harbor)
			if after.Autopay != before.Autopay || *after.AutopayMethodID != *before.AutopayMethodID ||
				after.AutopayChargeOn != before.AutopayChargeOn ||
				!reflect.DeepEqual(w.agreementsOf(t, harbor), agreements) {
				t.Error("a failed statement left autopay changed")
			}
		})
	}
}

// Settings says how many customers autopay charges now: on each day, the one
// each chose while each chooses, and the one an Admin fixes for everyone
// while one is fixed, though each choice is kept; and to a bank account and
// to a PayPal account. Only customers on the lists whom autopay charges are
// counted: not one whose autopay is paused or off, whose method is gone, or
// whose method Settings keeps it from, nor one taken off the lists.
func TestCountingTheCustomersAutopayCharges(t *testing.T) {
	p := savingPal(t)
	p.rules.v.Autopay.BankAccounts = true
	count := func(t *testing.T, want payments.AutopayCounts) {
		t.Helper()
		if got, err := p.svc.AutopayCounts(t.Context()); err != nil || got != want {
			t.Fatalf("AutopayCounts = %+v, %v; want %+v", got, err, want)
		}
	}
	count(t, payments.AutopayCounts{})
	issued, due := models.ChargeOnIssued, models.ChargeOnDue
	for i, x := range []struct {
		autopay, day, kind, currency string
		archived                     bool
	}{
		{models.AutopayOn, issued, models.MethodCard, "USD", false},
		{models.AutopayOn, due, models.MethodCard, "EUR", false},
		{models.AutopayOn, due, models.MethodBankAccount, "USD", false},
		{models.AutopayOn, issued, models.MethodBankAccount, "", false},
		{models.AutopayOn, due, models.MethodPayPal, "USD", false},
		// Not one of these.
		{models.AutopayOn, issued, models.MethodBankAccount, "EUR", false},
		{models.AutopayOn, issued, models.MethodPayPal, "HUF", false},
		{models.AutopayOn, issued, "", "USD", false},
		{models.AutopayPaused, due, models.MethodCard, "USD", false},
		{models.AutopayOff, issued, models.MethodPayPal, "USD", false},
		{models.AutopayOn, due, models.MethodBankAccount, "USD", true},
	} {
		c := p.customer(t, fmt.Sprintf("Customer %d", i+1), "USD")
		set := map[string]any{"autopay": x.autopay, "autopay_charge_on": x.day, "currency": x.currency}
		if x.kind != "" {
			m := models.PaymentMethod{CustomerID: c.ID, Provider: "stand-in", ProviderMethod: fmt.Sprintf("pm_%d", i+1),
				Kind: x.kind, SavedBy: c.Name, CreatedAt: p.clock}
			if err := p.db.Create(&m).Error; err != nil {
				t.Fatal(err)
			}
			set["autopay_method_id"] = m.ID
		}
		if x.archived {
			set["archived_at"] = p.clock
		}
		p.setAutopay(t, c, set)
	}
	tests := []struct {
		name string
		set  func(v *settings.Values)
		want payments.AutopayCounts
	}{
		{"as each chose", func(*settings.Values) {}, payments.AutopayCounts{Issued: 2, Due: 3, Banks: 2, PayPal: 1}},
		{"nothing fixed, as each chose", func(v *settings.Values) { v.Autopay.ChargeOn = "" },
			payments.AutopayCounts{Issued: 2, Due: 3, Banks: 2, PayPal: 1}},
		{"fixed on the issue date", func(v *settings.Values) { v.Autopay.ChargeOn = issued },
			payments.AutopayCounts{Issued: 5, Banks: 2, PayPal: 1}},
		{"fixed on the due date", func(v *settings.Values) { v.Autopay.ChargeOn = due },
			payments.AutopayCounts{Due: 5, Banks: 2, PayPal: 1}},
		{"kept from bank accounts", func(v *settings.Values) { v.Autopay.BankAccounts = false },
			payments.AutopayCounts{Issued: 1, Due: 2, PayPal: 1}},
		{"kept from PayPal accounts", func(v *settings.Values) { v.Payments.PayPalSaving = false },
			payments.AutopayCounts{Issued: 2, Due: 2, Banks: 2}},
		{"with PayPal not offered", func(v *settings.Values) { v.Payments.OfferPayPal = false },
			payments.AutopayCounts{Issued: 2, Due: 2, Banks: 2}},
	}
	saved := p.rules.v
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p.rules.v = saved
			tt.set(&p.rules.v)
			count(t, tt.want)
		})
	}
}
