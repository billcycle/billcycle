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
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// chargesKind has Harbor's autopay on, agreed to in the portal, charging a
// new saved method of kind, while Settings lets it charge all three; and has
// INV-2026-0434, $1,250.00, a run of their subscription Managed IT, wait for
// it to charge it on December 8. It answers the method and the invoice.
func (p *palWorld) chargesKind(t *testing.T, kind string) (models.PaymentMethod, models.Invoice) {
	t.Helper()
	_, inv := p.autopaidByPayPal(t, stay)
	p.setAutopay(t, p.harbor, map[string]any{"autopay": models.AutopayOff, "autopay_method_id": nil})
	if err := p.db.Where("customer_id = ?", p.harbor.ID).Delete(&models.PaymentMethod{}).Error; err != nil {
		t.Fatal(err)
	}
	var m models.PaymentMethod
	switch kind {
	case models.MethodCard:
		m = p.save(t, p.svc, p.harbor, kind, card(cardPays))
	case models.MethodBankAccount:
		m = p.save(t, p.svc, p.harbor, kind, account(accountClears))
	case models.MethodPayPal:
		m = p.withAccount(t, stay)
	}
	p.choose(t, p.svc, p.harbor, m)
	return m, inv
}

// choose has c's contact turn autopay on with m in the portal, or move it
// there, in the words the page shows them.
func (w *world) choose(t *testing.T, svc *payments.Service, c models.Customer, m models.PaymentMethod) {
	t.Helper()
	words := autopayOf(t, svc, c).Words[strconv.FormatUint(m.ID, 10)][models.ChargeOnIssued]
	if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(c), c, m.ID,
		payments.AutopayChoice{ChargeOn: models.ChargeOnIssued, Words: words}); err != nil {
		t.Fatal(err)
	}
}

// disconnected is the service once PayPal is disconnected, as nobody's keys
// are kept for it.
func (p *palWorld) disconnected(t *testing.T) *payments.Service {
	t.Helper()
	return p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, nil), payPage)
}

// billedIn has Harbor billed in currency from now on.
func (p *palWorld) billedIn(t *testing.T, currency string) {
	t.Helper()
	p.setAutopay(t, p.harbor, map[string]any{"currency": currency})
}

// Autopay charges the method a customer chose while Settings lets it charge
// one of its kind: a card always; a bank account while Settings › Autopay
// lets it, for a customer billed in US dollars; a PayPal account while
// PayPal takes payments in what they are billed in, and customers may save
// one. Kept from it, their autopay is paused, waiting for another method, and
// says which kind Settings leaves out, or that it can't pay the currency they
// are billed in; an invoice already waiting for its charge reads as one to be
// paid by hand; and paying by hand names no method autopay charges. Nothing
// of that is stored: let charge it again, autopay is on as it was, under the
// agreement it was, and the invoice waits for its day.
func TestWhatAutopayChargesNow(t *testing.T) {
	same := func(p *palWorld) *payments.Service { return p.svc }
	tests := []struct {
		name, kind string
		set        func(t *testing.T, p *palWorld) *payments.Service
		charges    bool
	}{
		{"a card", models.MethodCard, func(_ *testing.T, p *palWorld) *payments.Service { return same(p) }, true},
		{"a card, with the settings off", models.MethodCard, func(_ *testing.T, p *palWorld) *payments.Service {
			p.rules.v.Autopay.BankAccounts, p.rules.v.Payments.PayPalSaving = false, false
			return p.svc
		}, true},
		{"a card, billed in euros", models.MethodCard, func(t *testing.T, p *palWorld) *payments.Service {
			p.billedIn(t, "EUR")
			return p.svc
		}, true},
		{"a bank account", models.MethodBankAccount,
			func(_ *testing.T, p *palWorld) *payments.Service { return same(p) }, true},
		{"a bank account, with the setting off", models.MethodBankAccount,
			func(_ *testing.T, p *palWorld) *payments.Service {
				p.rules.v.Autopay.BankAccounts = false
				return p.svc
			}, false},
		{"a bank account, with the setting off and on again", models.MethodBankAccount,
			func(t *testing.T, p *palWorld) *payments.Service {
				p.rules.v.Autopay.BankAccounts = false
				if got := autopayOf(t, p.svc, p.harbor); got.Status != models.AutopayPaused {
					t.Fatalf("with the setting off, autopay is %s", got.Status)
				}
				p.rules.v.Autopay.BankAccounts = true
				return p.svc
			}, true},
		{"a bank account, billed in euros", models.MethodBankAccount, func(t *testing.T, p *palWorld) *payments.Service {
			p.billedIn(t, "EUR")
			return p.svc
		}, false},
		{"a PayPal account", models.MethodPayPal,
			func(_ *testing.T, p *palWorld) *payments.Service { return same(p) }, true},
		{"a PayPal account, billed in euros", models.MethodPayPal, func(t *testing.T, p *palWorld) *payments.Service {
			p.billedIn(t, "EUR")
			return p.svc
		}, true},
		{"a PayPal account, billed in what PayPal is not offered in", models.MethodPayPal,
			func(t *testing.T, p *palWorld) *payments.Service {
				p.billedIn(t, "HUF")
				return p.svc
			}, false},
		{"a PayPal account, with saving one off", models.MethodPayPal,
			func(_ *testing.T, p *palWorld) *payments.Service {
				p.rules.v.Payments.PayPalSaving = false
				return p.svc
			}, false},
		{"a PayPal account, with saving one off and on again", models.MethodPayPal,
			func(_ *testing.T, p *palWorld) *payments.Service {
				p.rules.v.Payments.PayPalSaving = false
				if n, err := p.svc.AutopayMethodsIn(t.Context(), p.db, p.harbor); err != nil || len(n) != 0 {
					t.Fatalf("with saving off, autopay charges %v, %v", n, err)
				}
				p.rules.v.Payments.PayPalSaving = true
				return p.svc
			}, true},
		{"a PayPal account, with PayPal not offered", models.MethodPayPal,
			func(_ *testing.T, p *palWorld) *payments.Service {
				p.rules.v.Payments.OfferPayPal = false
				return p.svc
			}, false},
		{"a PayPal account, with PayPal disconnected", models.MethodPayPal,
			func(t *testing.T, p *palWorld) *payments.Service { return p.disconnected(t) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			m, inv := p.chargesKind(t, tt.kind)
			svc := tt.set(t, p)
			c := p.customerNow(t, p.harbor)

			methods, err := svc.AutopayMethodsIn(t.Context(), p.db, c)
			if err != nil || (methods[c.ID].ID == m.ID) != tt.charges || (len(methods) == 1) != tt.charges {
				t.Errorf("autopay charges %+v, %v", methods, err)
			}
			a := autopayOf(t, svc, c)
			status, leftOut, state := models.AutopayOn, "", models.AutopayWaiting
			if !tt.charges {
				status, leftOut, state = models.AutopayPaused, tt.kind, models.AutopayStopped
			}
			if !tt.charges && c.Currency != models.BankCurrency {
				leftOut = payments.LeftOutCurrency
			}
			if a.Status != status || (a.Method != nil) != tt.charges || (a.Agreement != nil) != tt.charges ||
				a.LeftOut != leftOut || a.GaveUp != "" {
				t.Errorf("autopay is %s, charging %+v under %+v, with %q left out, given up at %q", a.Status, a.Method,
					a.Agreement, a.LeftOut, a.GaveUp)
			}
			if listed := slices.ContainsFunc(a.Methods, func(x models.PaymentMethod) bool { return x.ID == m.ID }); listed !=
				tt.charges {
				t.Errorf("it may be chosen from %+v", a.Methods)
			}
			at, err := svc.InvoiceAutopay(t.Context(), "INV-2026-0434")
			if err != nil || at.State != state || at.Paused == tt.charges || (at.Method != nil) != tt.charges {
				t.Errorf("its invoice: %+v, %v", at, err)
			}
			read := p.reread(t, inv)
			if err := svc.AutopayStands(t.Context(), p.db, &read); err != nil || read.AutopayState != state {
				t.Errorf("the invoice reads as autopay %s, %v; want %s", read.AutopayState, err, state)
			}
			pay, err := svc.ToPay(t.Context(), c, true)
			if err != nil || (pay.AutopayMethod == m.ID) != tt.charges || (pay.AutopayMethod == 0) == tt.charges {
				t.Errorf("paying by hand names %d as what autopay charges, %v", pay.AutopayMethod, err)
			}
			// The customer and the invoice are stored as they were.
			if c.Autopay != models.AutopayOn || c.AutopayMethodID == nil || *c.AutopayMethodID != m.ID {
				t.Errorf("stored as %s, charging %v", c.Autopay, c.AutopayMethodID)
			}
			if kept := p.reread(t, inv); kept.AutopayState != models.AutopayWaiting {
				t.Errorf("the invoice is stored as autopay %s", kept.AutopayState)
			}
		})
	}
}

// Asked of several customers, only those autopay charges are answered: not
// one whose autopay is off or paused, or whose method is gone, or is another
// customer's. Invoices autopay is not to charge read as they are.
func TestWhatAutopayChargesSeveral(t *testing.T) {
	w := newWorld(t)
	svc, harbor, saved, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
	set := func(name string, set map[string]any) models.Customer {
		t.Helper()
		c := w.customer(t, name, "USD")
		w.setAutopay(t, c, set)
		return w.customerNow(t, c)
	}
	others := []models.Customer{
		set("Kestrel Law", map[string]any{"autopay": models.AutopayOff}),
		set("Juniper Ridge Veterinary", map[string]any{"autopay": models.AutopayPaused}),
		set("Copperline Logistics", map[string]any{"autopay": models.AutopayOn, "autopay_method_id": 999999}),
		set("Osprey Outfitters", map[string]any{"autopay": models.AutopayOn, "autopay_method_id": saved.ID}),
		set("Tidewater Marina", map[string]any{"autopay": models.AutopayOn}),
	}
	got, err := svc.AutopayMethodsIn(t.Context(), w.db, append(others, w.customerNow(t, harbor))...)
	if err != nil || len(got) != 1 || got[harbor.ID].ID != saved.ID {
		t.Fatalf("autopay charges %+v, %v; want Harbor's card alone", got, err)
	}

	waits := w.reread(t, inv)
	charged := models.Invoice{CustomerID: others[0].ID, Status: models.InvoicePaid, AutopayState: models.AutopayCharged}
	byHand := models.Invoice{CustomerID: others[0].ID, Status: models.InvoiceDue}
	off := models.Invoice{CustomerID: others[0].ID, Status: models.InvoiceDue, AutopayState: models.AutopayRetrying}
	if err := svc.AutopayStands(t.Context(), w.db, &waits, &charged, &byHand, &off); err != nil {
		t.Fatal(err)
	}
	if waits.AutopayState != models.AutopayWaiting || charged.AutopayState != models.AutopayCharged ||
		byHand.AutopayState != "" || off.AutopayState != models.AutopayStopped {
		t.Errorf("read as %q, %q, %q and %q", waits.AutopayState, charged.AutopayState, byHand.AutopayState,
			off.AutopayState)
	}
	if err := svc.AutopayStands(t.Context(), w.db); err != nil {
		t.Errorf("reading no invoices: %v", err)
	}
}

// chargesItself has the subscription with id charge itself, or not, as staff
// turn it on and off.
func (w *world) chargesItself(t *testing.T, id uint64, on bool) {
	t.Helper()
	if err := w.db.Model(&models.Subscription{}).Where("id = ?", id).Update("charge_itself", on).Error; err != nil {
		t.Fatal(err)
	}
}

// An invoice autopay waits to charge, or is trying again, reads as one to be
// paid by hand from the moment staff take its subscription off autopay,
// rather than from the day autopay finds that out: on its own card, and among
// the tries that failed and the invoices failing. Another subscription's
// reads as it is, and so does it again once the subscription is put back.
func TestAnInvoiceOfASubscriptionTakenOffAutopay(t *testing.T) {
	w := newWorld(t)
	svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardInsufficient))
	if _, err := svc.ChargeAutopay(t.Context(), "2026-12-08", false); err != nil {
		t.Fatal(err)
	}
	other := w.subscribe(t, harbor, "Backups", models.SubscriptionActive)
	w.chargesItself(t, other.ID, true)
	for _, tt := range []struct {
		on              bool
		waits, retrying string
		next            string
		failing         int
	}{
		{true, models.AutopayWaiting, models.AutopayRetrying, "2026-12-11", 1},
		{false, models.AutopayStopped, models.AutopayStopped, "", 0},
		{true, models.AutopayWaiting, models.AutopayRetrying, "2026-12-11", 1},
	} {
		w.chargesItself(t, *inv.SubscriptionID, tt.on)
		waits, retrying, others := w.reread(t, inv), w.reread(t, inv), w.reread(t, inv)
		waits.AutopayState, others.SubscriptionID = models.AutopayWaiting, &other.ID
		if err := svc.AutopayStands(t.Context(), w.db, &waits, &retrying, &others); err != nil {
			t.Fatal(err)
		}
		if waits.AutopayState != tt.waits || retrying.AutopayState != tt.retrying ||
			others.AutopayState != models.AutopayRetrying {
			t.Errorf("charging itself %v: read as %q and %q, and another's as %q", tt.on, waits.AutopayState,
				retrying.AutopayState, others.AutopayState)
		}
		at, err := svc.InvoiceAutopay(t.Context(), *inv.Number)
		if err != nil || at.State != tt.retrying || at.Next != tt.next {
			t.Errorf("charging itself %v: its card says %+v, %v", tt.on, at, err)
		}
		tries, err := svc.FailedTries(t.Context(), 10, 0)
		if err != nil || len(tries.Items) != 1 || tries.Items[0].Next != tt.next {
			t.Errorf("charging itself %v: the failed tries are %+v, %v", tt.on, tries, err)
		}
		if failing, err := svc.FailingInvoices(t.Context()); err != nil || len(failing) != tt.failing {
			t.Errorf("charging itself %v: failing are %+v, %v", tt.on, failing, err)
		}
	}
}

// An invoice waiting for autopay to charge a bank account is left to be paid
// by hand once its day comes with Settings keeping autopay from one, and
// charged on it after all when Settings lets it again before then.
func TestAnInvoiceWaitingAsSettingsChanges(t *testing.T) {
	tests := []struct {
		name  string
		back  bool
		state string
		pass  payments.AutopayPass
	}{
		{"kept off until its day", false, models.AutopayStopped, payments.AutopayPass{}},
		{"on again before it", true, models.AutopayCharged, payments.AutopayPass{Tried: 1, Charged: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, _, _, inv := w.autopaid(t, stand(), models.MethodBankAccount, account(accountClears))
			w.rules.v.Autopay.BankAccounts = false
			if at, err := svc.InvoiceAutopay(t.Context(), "INV-2026-0434"); err != nil ||
				at.State != models.AutopayStopped {
				t.Fatalf("with the setting off: %+v, %v", at, err)
			}
			w.rules.v.Autopay.BankAccounts = tt.back
			pass(t, svc, "2026-12-08", tt.pass)
			if got := w.reread(t, inv); got.AutopayState != tt.state {
				t.Errorf("the invoice is autopay %s, want %s", got.AutopayState, tt.state)
			}
		})
	}
}

// A customer whose autopay Settings pauses chooses again as any paused one
// does: staff may turn it on with a support code, which charges the newest
// method autopay may; they may choose another in the portal, which turns
// autopay on rather than moving it, as they were told it was paused; and they
// may remove the method it no longer charges, which it then waits in place of
// whatever Settings says.
func TestChoosingAgainWhileSettingsPausesAutopay(t *testing.T) {
	// paused is Harbor, whose autopay charged a bank account until Settings
	// kept it from one, with that account and the service.
	paused := func(t *testing.T) (*world, *payments.Service, models.Customer, models.PaymentMethod) {
		t.Helper()
		w := newWorld(t)
		svc := coding(t, w, stand())
		w.rules.v.Autopay.BankAccounts = true
		harbor := w.customer(t, "Harbor Pine Dental", "USD")
		bank := w.save(t, svc, harbor, models.MethodBankAccount, account(accountClears))
		w.choose(t, svc, harbor, bank)
		w.rules.v.Autopay.BankAccounts = false
		return w, svc, w.customerNow(t, harbor), bank
	}
	turnedOn := func(t *testing.T, w *world, svc *payments.Service, c models.Customer, visa models.PaymentMethod) {
		t.Helper()
		a := autopayOf(t, svc, c)
		if a.Status != models.AutopayOn || a.Method == nil || a.Method.ID != visa.ID || a.LeftOut != "" {
			t.Errorf("autopay is %s, charging %+v, %q left out", a.Status, a.Method, a.LeftOut)
		}
		var said []models.Activity
		if err := w.db.Where("action IN ?", []string{payments.ActionAutopayOn, payments.ActionAutopayMoved}).
			Order("id DESC").Find(&said).Error; err != nil {
			t.Fatal(err)
		}
		if len(said) != 2 || said[0].Action != payments.ActionAutopayOn {
			t.Errorf("the trail says %+v", said)
		}
		if agreed := w.agreementsOf(t, c); len(agreed) != 2 || agreed[0].EndedAt == nil || agreed[1].EndedAt != nil {
			t.Errorf("the agreements are %+v", agreed)
		}
	}

	t.Run("with a support code", func(t *testing.T) {
		w, svc, harbor, _ := paused(t)
		_, err := svc.SendCode(t.Context(), sam, harbor.Slug)
		refused(t, err, apierr.CodeNoAutopayMethod, http.StatusConflict, "has no saved card or bank account")
		visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
		sent, err := svc.SendCode(t.Context(), sam, harbor.Slug)
		if err != nil || sent.Code == nil || sent.ByCode == nil || sent.ByCode.Method.ID != visa.ID ||
			sent.LeftOut != models.MethodBankAccount {
			t.Fatalf("sent %+v, %v", sent, err)
		}
		if _, err := svc.EnterCode(t.Context(), sam, harbor.Slug, w.codeSent(t)); err != nil {
			t.Fatal(err)
		}
		turnedOn(t, w, svc, harbor, visa)
	})

	t.Run("a code sent before Settings let autopay charge them again", func(t *testing.T) {
		w, svc, harbor, _ := paused(t)
		w.save(t, svc, harbor, models.MethodCard, card(cardPays))
		if _, err := svc.SendCode(t.Context(), sam, harbor.Slug); err != nil {
			t.Fatal(err)
		}
		w.rules.v.Autopay.BankAccounts = true
		_, err := svc.EnterCode(t.Context(), sam, harbor.Slug, w.codeSent(t))
		refused(t, err, apierr.CodeAutopayOn, http.StatusConflict, "Autopay is on for Harbor Pine Dental already.")
	})

	t.Run("in the portal", func(t *testing.T) {
		w, svc, harbor, _ := paused(t)
		visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
		w.choose(t, svc, harbor, visa)
		turnedOn(t, w, svc, harbor, visa)
	})

	t.Run("removing the method left out", func(t *testing.T) {
		w, svc, harbor, bank := paused(t)
		if err := svc.RemoveMethod(t.Context(), audit.Contact(harbor), harbor, bank.ID); err != nil {
			t.Fatal(err)
		}
		if c := w.customerNow(t, harbor); c.Autopay != models.AutopayPaused || c.AutopayMethodID != nil {
			t.Errorf("stored as %s, charging %v", c.Autopay, c.AutopayMethodID)
		}
		w.rules.v.Autopay.BankAccounts = true
		if a := autopayOf(t, svc, harbor); a.Status != models.AutopayPaused || a.LeftOut != "" || a.GaveUp != "" {
			t.Errorf("autopay is %s, %q left out, given up at %q", a.Status, a.LeftOut, a.GaveUp)
		}
	})
}

// Failing to read what autopay charges is an error wherever it is asked, and
// never answered as charging nothing.
func TestWhatAutopayChargesNowThatFails(t *testing.T) {
	methods := testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}
	second := testsupport.Fault{Op: testsupport.Query, Table: "payment_methods", After: 1}
	// words are what Harbor agrees to for their card on the due date.
	var words string
	tests := []struct {
		name  string
		fault testsupport.Fault
		ask   func(w *world, svc *payments.Service, c models.Customer, m models.PaymentMethod, inv models.Invoice) error
	}{
		{"what it charges", methods, func(w *world, svc *payments.Service, c models.Customer, _ models.PaymentMethod,
			_ models.Invoice,
		) error {
			_, err := svc.AutopayMethodsIn(t.Context(), w.db, c)
			return err
		}},
		{"whose an invoice is", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, func(w *world,
			svc *payments.Service, _ models.Customer, _ models.PaymentMethod, inv models.Invoice,
		) error {
			return svc.AutopayStands(t.Context(), w.db, &inv)
		}},
		{"what was taken off autopay", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, func(w *world,
			svc *payments.Service, _ models.Customer, _ models.PaymentMethod, inv models.Invoice,
		) error {
			return svc.AutopayStands(t.Context(), w.db, &inv)
		}},
		{"where it stands with an invoice", methods, func(w *world, svc *payments.Service, _ models.Customer,
			_ models.PaymentMethod, inv models.Invoice,
		) error {
			return svc.AutopayStands(t.Context(), w.db, &inv)
		}},
		{"a customer's autopay", second, func(_ *world, svc *payments.Service, c models.Customer, _ models.PaymentMethod,
			_ models.Invoice,
		) error {
			_, err := svc.AutopayOf(t.Context(), c)
			return err
		}},
		{"what they can pay online", second, func(_ *world, svc *payments.Service, c models.Customer,
			_ models.PaymentMethod, _ models.Invoice,
		) error {
			_, err := svc.ToPay(t.Context(), c, true)
			return err
		}},
		{"turning it on", second, func(_ *world, svc *payments.Service, c models.Customer, m models.PaymentMethod,
			_ models.Invoice,
		) error {
			_, err := svc.TurnOnAutopay(t.Context(), audit.Contact(c), c, m.ID, payments.AutopayChoice{
				ChargeOn: models.ChargeOnDue, Words: words,
			})
			return err
		}},
		{"removing a method", second, func(_ *world, svc *payments.Service, c models.Customer, m models.PaymentMethod,
			_ models.Invoice,
		) error {
			return svc.RemoveMethod(t.Context(), audit.Contact(c), c, m.ID)
		}},
		{"sending a support code", methods, func(w *world, svc *payments.Service, c models.Customer,
			_ models.PaymentMethod, _ models.Invoice,
		) error {
			w.rules.v.Autopay.SupportCode = true
			_, err := svc.SendCode(t.Context(), sam, c.Slug)
			return err
		}},
		{"reading one back", methods, func(_ *world, svc *payments.Service, c models.Customer, _ models.PaymentMethod,
			_ models.Invoice,
		) error {
			_, err := svc.EnterCode(t.Context(), sam, c.Slug, "123456")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, harbor, m, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			c := w.customerNow(t, harbor)
			words = autopayOf(t, svc, c).Words[strconv.FormatUint(m.ID, 10)][models.ChargeOnDue]
			testsupport.Fail(t, w.db, tt.fault)
			err := tt.ask(w, svc, c, m, inv)
			if !errors.Is(err, testsupport.ErrInjected) {
				t.Fatalf("got %v, want the failure", err)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
		})
	}
}
