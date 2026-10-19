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
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// The address Harbor saves, and where it agrees to saving it from.
const (
	stay      = "office@harborpine.example"
	savedFrom = "203.0.113.7"
)

// savingPal is the world withPayPal makes, where customers may save a PayPal
// account, as Settings › Payments lets them by default.
func savingPal(t *testing.T) *palWorld {
	t.Helper()
	p := withPayPal(t)
	p.rules.v.Payments.PayPalSaving = true
	return p
}

// startsSaving has c start saving a PayPal account through svc, and answers
// the saving's reference and PayPal's page it is agreed to on.
func (p *palWorld) startsSaving(t *testing.T, svc *payments.Service, c models.Customer) (string, string) {
	t.Helper()
	_, err := svc.SaveMethod(t.Context(), audit.Contact(c), c, payments.MethodChoice{
		Method: models.MethodPayPal, Token: "ignored", From: savedFrom,
	})
	e := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction,
		"PayPal opens, to save your PayPal account.")
	ref, _ := e.Details["setup"].(string)
	page, _ := e.Details["approve_url"].(string)
	if ref == "" || !strings.HasPrefix(page, site+devpaypal.PagePath+"STDEV") || e.Details["client_secret"] != nil {
		t.Fatalf("saving with PayPal: %v %v", e, e.Details)
	}
	return ref, page
}

// agrees is the payer answering on PayPal's page, as payer, and where it
// sends them back to.
func (p *palWorld) agrees(t *testing.T, page, answer, payer string) *url.URL {
	t.Helper()
	back, err := p.pal.Approve(t.Context(), strings.TrimPrefix(page, site+devpaypal.PagePath), answer, payer)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(back)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// saves is Harbor saving a PayPal account through the stand-in, as payer
// agrees to it, and the account listed.
func (p *palWorld) saves(t *testing.T, payer string) models.PaymentMethod {
	t.Helper()
	ref, page := p.startsSaving(t, p.svc, p.harbor)
	p.agrees(t, page, devpaypal.AnswerApprove, payer)
	m, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return *m
}

// savingNamed is the saving with reference ref.
func (p *palWorld) savingNamed(t *testing.T, ref string) models.MethodSetup {
	t.Helper()
	var row models.MethodSetup
	if err := p.db.Where("reference = ?", ref).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row
}

// eventsOf are the payment events of kind, the first first.
func (p *palWorld) eventsOf(t *testing.T, kind provider.EventKind) []models.PaymentEvent {
	t.Helper()
	var out []models.PaymentEvent
	if err := p.db.Where("kind = ?", string(kind)).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// A customer saves a PayPal account on PayPal's page: the saving is written
// down before they go, they come back to Payment methods told which saving
// it was, and once back the account is listed with its address and PayPal's
// customer, with its trail; coming back twice answers the same account, and
// PayPal's event of it fills in whose it is.
func TestSavingAPayPalAccount(t *testing.T) {
	p := savingPal(t)
	ref, page := p.startsSaving(t, p.svc, p.harbor)
	row := p.savingNamed(t, ref)
	if row.CustomerID != p.harbor.ID || row.Provider != devpaypal.Name || row.Kind != models.MethodPayPal ||
		row.Status != models.SetupStarted || row.BackTo != methodsPage || row.From != savedFrom || row.MethodID != nil ||
		row.ProviderSetup != strings.TrimPrefix(page, site+devpaypal.PagePath) || row.Autopay || row.Words != "" {
		t.Fatalf("the saving %+v", row)
	}
	back := p.agrees(t, page, devpaypal.AnswerApprove, stay)
	if !strings.HasPrefix(back.String(), methodsPage+"?") || back.Query().Get("saving") != ref ||
		back.Query().Get("cancelled") != "" {
		t.Errorf("sent back to %s", back)
	}

	m, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != models.MethodPayPal || m.Provider != devpaypal.Name || m.PayerEmail != stay ||
		!strings.HasPrefix(m.ProviderMethod, "PTDEV") || m.ProviderCustomer == "" || m.CustomerID != p.harbor.ID ||
		m.SavedBy != audit.Contact(p.harbor).Name || m.Last4 != "" || m.CardBrand != "" {
		t.Errorf("listed %+v", m)
	}
	if row := p.savingNamed(t, ref); row.Status != models.SetupSaved || row.MethodID == nil || *row.MethodID != m.ID {
		t.Errorf("the saving once saved %+v", row)
	}
	again, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, " "+ref+" ", 0, nil)
	if err != nil || again.ID != m.ID {
		t.Errorf("back twice = %+v, %v", again, err)
	}
	listed, err := p.svc.Methods(t.Context(), p.harbor.ID)
	if err != nil || len(listed) != 1 || listed[0].ID != m.ID {
		t.Errorf("Methods = %+v, %v", listed, err)
	}
	trail := p.trailOf(t, payments.ActionMethodSaved)
	if len(trail) != 1 || !strings.Contains(trail[0].Details, `"email":"`+stay+`"`) ||
		!strings.Contains(trail[0].Details, `"method":"paypal"`) {
		t.Errorf("the trail %+v", trail)
	}

	p.events(t)
	saved := p.eventsOf(t, provider.EventMethodSaved)
	if len(saved) != 1 || saved[0].Status != models.EventProcessed || saved[0].CustomerID == nil ||
		*saved[0].CustomerID != p.harbor.ID || saved[0].PayerEmail != stay || saved[0].ProviderMethod != m.ProviderMethod {
		t.Errorf("the event of it %+v", saved)
	}
}

// PayPal's event of an account BillCycle never listed, saved by other
// software on the same PayPal account, say, or whose customer never came
// back, is ignored; the database failing as it is looked for is an error,
// and the event is not processed.
func TestAPayPalAccountSavedElsewhere(t *testing.T) {
	p := savingPal(t)
	_, page := p.startsSaving(t, p.svc, p.harbor)
	p.agrees(t, page, devpaypal.AnswerApprove, stay)
	if _, err := p.pal.CompleteSetup(t.Context(), strings.TrimPrefix(page, site+devpaypal.PagePath)); err != nil {
		t.Fatal(err)
	}
	p.events(t)
	if saved := p.eventsOf(t, provider.EventMethodSaved); len(saved) != 1 || saved[0].Status != models.EventIgnored ||
		saved[0].CustomerID != nil {
		t.Errorf("the event of it %+v", saved)
	}

	p = savingPal(t)
	p.saves(t, stay)
	if err := p.pal.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	for i, body := range p.sent.body {
		if err := p.svc.Receive(t.Context(), devpaypal.Name, p.sent.header[i], bytes.NewReader(body)); err != nil {
			t.Fatal(err)
		}
	}
	p.breaks(t, "query", "payment_methods")
	if _, err := p.svc.ApplyEvents(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("ApplyEvents with the database gone = %v", err)
	}
	if saved := p.eventsOf(t, provider.EventMethodSaved); len(saved) != 1 || saved[0].Status == models.EventProcessed {
		t.Errorf("the event of it %+v", saved)
	}
}

// What a PayPal account is not saved for, before PayPal is asked: PayPal not
// taking payments, or no Payment methods page to come back to; PayPal not
// offered, or not for what the customer is billed in; saving turned off, or
// PayPal not letting the business save accounts; replacing one, or autopay
// in words that are not the business's; and a second account.
func TestSavingAPayPalAccountRefused(t *testing.T) {
	tests := []struct {
		name   string
		change func(p *palWorld) *payments.Service
		in     payments.MethodChoice
		status int
		code   apierr.Code
		says   string
	}{
		{"PayPal not taking payments", func(p *palWorld) *payments.Service { return p.service(t, p.cards, nil, payPage) },
			payments.MethodChoice{}, http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"PayPal accounts can't be saved just now. Try again later."},
		{"nowhere to come back to", func(p *palWorld) *payments.Service {
			return payments.New(p.db, p.rules, p.counts, p.receipts, payments.Options{
				Cards: p.cards, PayPal: provider.NewSwitch(devpaypal.Name, p.pal), PayPage: payPage, Site: site,
				Now: func() time.Time { return p.clock },
			}, testsupport.Logger())
		}, payments.MethodChoice{}, http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"PayPal accounts can't be saved just now. Try again later."},
		{"PayPal not offered", func(p *palWorld) *payments.Service {
			p.rules.v.Payments.OfferPayPal = false
			return p.svc
		}, payments.MethodChoice{}, http.StatusUnprocessableEntity, apierr.CodeValidation,
			"Choose a way to pay that is offered."},
		{"not in the customer's currency", func(p *palWorld) *payments.Service {
			p.harbor = p.customer(t, "Tisza Studio", "HUF")
			return p.svc
		}, payments.MethodChoice{}, http.StatusUnprocessableEntity, apierr.CodeValidation, "PayPal can't pay invoices in HUF."},
		{"saving off", func(p *palWorld) *payments.Service {
			p.rules.v.Payments.PayPalSaving = false
			return p.svc
		}, payments.MethodChoice{}, http.StatusUnprocessableEntity, apierr.CodeValidation,
			"PayPal accounts can't be saved here. Add a card or a bank account."},
		{"PayPal not letting the business", func(p *palWorld) *payments.Service {
			p.rules.v.PayPal.ClientID, p.rules.v.PayPal.Secret, p.rules.v.PayPal.WebhookID = "AXq7", "EJk2", "6RJ4"
			return p.svc
		}, payments.MethodChoice{}, http.StatusUnprocessableEntity, apierr.CodeValidation,
			"PayPal accounts can't be saved here. Add a card or a bank account."},
		{"replacing one", func(p *palWorld) *payments.Service { return p.svc }, payments.MethodChoice{Replaces: 9},
			http.StatusUnprocessableEntity, apierr.CodeValidation,
			"A PayPal account isn't replaced. Remove it, then add another."},
		{"for autopay, in words not the business's", func(p *palWorld) *payments.Service { return p.svc },
			payments.MethodChoice{Autopay: &payments.AutopayChoice{ChargeOn: models.ChargeOnIssued}},
			http.StatusConflict, apierr.CodeWordsChanged,
			"What you agree to has changed. Read it again before you turn autopay on."},
		{"a second account", func(p *palWorld) *payments.Service {
			p.saves(t, stay)
			return p.svc
		}, payments.MethodChoice{}, http.StatusConflict, apierr.CodeConflict,
			"Your PayPal account is saved already. Remove it to save another."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			svc := tt.change(p)
			in := tt.in
			in.Method = models.MethodPayPal
			_, err := svc.SaveMethod(t.Context(), audit.Contact(p.harbor), p.harbor, in)
			refusedAs(t, err, tt.status, tt.code, tt.says)
			var n int64
			if err := p.db.Model(&models.MethodSetup{}).Where("customer_id = ?", p.harbor.ID).
				Where("status = ?", models.SetupStarted).Count(&n).Error; err != nil || n != 0 {
				t.Errorf("%d savings started, %v", n, err)
			}
		})
	}
}

// A customer who leaves PayPal's page without agreeing comes back told so,
// and the saving waits on PayPal's page should they come back by it; once
// PayPal would have let it lapse, the sweep calls it off, and coming back
// for it then says so.
func TestLeavingPayPalBeforeSaving(t *testing.T) {
	p := savingPal(t)
	ref, page := p.startsSaving(t, p.svc, p.harbor)
	back := p.agrees(t, page, devpaypal.AnswerCancel, "")
	if back.Query().Get("saving") != ref || back.Query().Get("cancelled") != "1" {
		t.Errorf("sent back to %s", back)
	}
	_, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	if e := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction,
		"PayPal opens, to save your PayPal account."); e.Details["approve_url"] != page || e.Details["setup"] != ref {
		t.Errorf("back without agreeing: %v", e.Details)
	}

	p.clock = p.clock.Add(71 * time.Hour)
	if n, err := p.svc.Sweep(t.Context()); n != 0 || err != nil {
		t.Errorf("Sweep in time = %d, %v", n, err)
	}
	p.clock = p.clock.Add(2 * time.Hour)
	if n, err := p.svc.Sweep(t.Context()); n != 1 || err != nil {
		t.Errorf("Sweep once lapsed = %d, %v", n, err)
	}
	if row := p.savingNamed(t, ref); row.Status != models.SetupCanceled {
		t.Errorf("the saving %+v", row)
	}
	_, err = p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict, "That saving was called off. Add your PayPal account again.")

	p.clock = p.clock.Add(80 * time.Hour)
	p.startsSaving(t, p.svc, p.harbor)
	p.clock = p.clock.Add(80 * time.Hour)
	p.breaks(t, "update", "method_setups")
	if _, err := p.svc.Sweep(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("Sweep with the database gone = %v", err)
	}
}

// PayPal refusing to save the account is said so, and the saving kept as
// failed; coming back for it again says so again. Another customer's
// saving is not found, as one never made, and nor is a saving none of
// BillCycle's that names nothing PayPal has.
func TestPayPalRefusingToSave(t *testing.T) {
	p := savingPal(t)
	ref, page := p.startsSaving(t, p.svc, p.harbor)
	other := p.customer(t, "Wildflower Florist", "USD")
	if _, err := p.svc.SetupReturned(t.Context(), audit.Contact(other), other, ref, 0, nil); !isNotFound(err) {
		t.Errorf("another customer's return: %v", err)
	}
	p.agrees(t, page, devpaypal.AnswerDecline, "")
	_, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	if e := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed,
		"PayPal didn't save your PayPal account. Nothing was saved."); e.Details["code"] != "instrument_declined" {
		t.Errorf("refused with %v", e.Details)
	}
	if row := p.savingNamed(t, ref); row.Status != models.SetupFailed || row.MethodID != nil {
		t.Errorf("the saving %+v", row)
	}
	_, err = p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	if e := refusedAs(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed,
		"PayPal didn't save your PayPal account. Nothing was saved."); e.Details["code"] != "not_saved" {
		t.Errorf("refused again with %v", e.Details)
	}
	if got, err := p.svc.Methods(t.Context(), p.harbor.ID); err != nil || len(got) != 0 {
		t.Errorf("Methods = %+v, %v", got, err)
	}
}

// One PayPal account at most: a second saving started in another tab before
// the first was listed is refused as its customer comes back, and its
// account taken off PayPal, as nothing would ever charge it; the same
// account agreed to twice is one account. A customer whose first return was
// cut short before the saving was marked saved is answered the account it
// listed.
func TestOnePayPalAccount(t *testing.T) {
	p := savingPal(t)
	first, firstPage := p.startsSaving(t, p.svc, p.harbor)
	second, secondPage := p.startsSaving(t, p.svc, p.harbor)
	p.agrees(t, firstPage, devpaypal.AnswerApprove, stay)
	p.agrees(t, secondPage, devpaypal.AnswerApprove, "other@harborpine.example")
	m, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, first, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, second, 0, nil)
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict,
		"Your PayPal account is saved already. Remove it to save another.")
	if row := p.savingNamed(t, second); row.Status != models.SetupCanceled {
		t.Errorf("the second saving %+v", row)
	}
	p.events(t)
	removed := p.eventsOf(t, provider.EventMethodRemoved)
	if len(removed) != 1 || removed[0].ProviderMethod == m.ProviderMethod || removed[0].Status != models.EventIgnored {
		t.Errorf("taken off PayPal: %+v", removed)
	}
	if got, err := p.svc.Methods(t.Context(), p.harbor.ID); err != nil || len(got) != 1 || got[0].ID != m.ID {
		t.Errorf("Methods = %+v, %v", got, err)
	}

	// The first return, cut short after listing the account.
	if err := p.db.Model(&models.MethodSetup{}).Where("reference = ?", first).
		Updates(map[string]any{"status": models.SetupStarted, "method_id": nil}).Error; err != nil {
		t.Fatal(err)
	}
	again, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, first, 0, nil)
	if err != nil || again.ID != m.ID {
		t.Errorf("back again = %+v, %v", again, err)
	}
	if row := p.savingNamed(t, first); row.Status != models.SetupSaved || row.MethodID == nil || *row.MethodID != m.ID {
		t.Errorf("the first saving %+v", row)
	}
	if n := len(p.trailOf(t, payments.ActionMethodSaved)); n != 1 {
		t.Errorf("%d saved on the trail", n)
	}

	// A saving marked saved whose account is gone since.
	if err := p.svc.RemoveMethod(t.Context(), audit.Contact(p.harbor), p.harbor, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, first, 0, nil); !isNotFound(err) {
		t.Errorf("back for one removed: %v", err)
	}
	if err := p.db.Model(&models.MethodSetup{}).Where("reference = ?", first).Update("method_id", nil).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, first, 0, nil); !isNotFound(err) {
		t.Errorf("back for a saving that names nothing: %v", err)
	}
}

// A saved PayPal account pays any invoice without the customer leaving the
// page, with PayPal's fee and its receipt; PayPal wanting the payer on its
// page all the same sends them there; a refusal of its funding is said in
// PayPal's words; and one PayPal no longer has, or that PayPal no longer
// pays, is refused.
func TestPayingWithASavedPayPalAccount(t *testing.T) {
	p := savingPal(t)
	m := p.saves(t, stay)
	pay := func(svc *payments.Service, invoice string, id uint64) (*payments.Outcome, error) {
		return svc.PayOnline(t.Context(), audit.Contact(p.harbor), p.harbor, payments.OnlineChoice{
			Choice: payments.Choice{Invoices: []string{invoice}, Method: models.MethodCard}, Saved: id, From: savedFrom,
		})
	}
	toPay, err := p.svc.ToPay(t.Context(), p.harbor, true)
	if err != nil || len(toPay.Saved) != 1 || toPay.Saved[0].ID != m.ID {
		t.Fatalf("ToPay = %+v, %v", toPay, err)
	}
	out, err := pay(p.svc, "INV-2026-0406", m.ID)
	if err != nil {
		t.Fatal(err)
	}
	fee := payments.PayPalFee(p.rules.v.Payments, 233730)
	got := out.Payment.Payment
	if out.Try.Method != models.MethodPayPal || out.Try.Provider != devpaypal.Name || got.Fee != fee || fee == 0 ||
		got.Amount != 233730 || got.PayerEmail != stay || got.ProviderCharge == "" || p.receiptsQueued(t) != 1 {
		t.Errorf("paid %+v, the try %+v", got, out.Try)
	}
	p.events(t)

	acts := p.withAccount(t, "action@harborpine.example")
	_, err = pay(p.svc, "INV-2026-0435", acts.ID)
	e, try := p.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	if e.Message != "PayPal opens, to approve this payment." || e.Details["approve_url"] != site+devpaypal.PagePath+try.ProviderPayment {
		t.Errorf("wanted on PayPal's page: %v %v", e, e.Details)
	}
	p.answers(t, try, devpaypal.AnswerApprove, "")
	if done, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference); err != nil ||
		done.Payment == nil {
		t.Errorf("back from PayPal's page = %+v, %v", done, err)
	}

	later := p.invoice(t, p.harbor, "INV-2026-0440", 9900, "2027-01-20")
	declined := p.withAccount(t, "declined@harborpine.example")
	_, err = pay(p.svc, *later.Number, declined.ID)
	if e, _ := p.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed); e.Message !=
		"PayPal declined the payment. Nothing was charged." {
		t.Errorf("declined: %v", e)
	}

	if err := p.pal.RemoveMethod(t.Context(), declined.ProviderMethod); err != nil {
		t.Fatal(err)
	}
	_, err = pay(p.svc, *later.Number, declined.ID)
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict, "That PayPal account is no longer saved. Pay another way.")

	nowhere := p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, p.pal), "")
	_, err = pay(nowhere, *later.Number, declined.ID)
	refusedAs(t, err, http.StatusServiceUnavailable, apierr.CodeUnavailable,
		"Payments can't be taken online just now. Try again later.")

	p.rules.v.Payments.OfferPayPal = false
	if toPay, err := p.svc.ToPay(t.Context(), p.harbor, true); err != nil || len(toPay.Saved) != 0 {
		t.Errorf("ToPay with PayPal not offered = %+v, %v", toPay, err)
	}
	_, err = pay(p.svc, *later.Number, declined.ID)
	refusedAs(t, err, http.StatusUnprocessableEntity, apierr.CodeValidation, "Choose a way to pay that is offered.")
}

// withAccount lists a PayPal account of payer's for Harbor, saved at the
// stand-in, beside any they have, as only another tab could.
func (p *palWorld) withAccount(t *testing.T, payer string) models.PaymentMethod {
	t.Helper()
	setup, err := p.pal.SaveMethod(t.Context(), provider.SetupRequest{
		Reference: "ref-" + payer, Method: provider.MethodPayPal, ReturnURL: methodsPage, CancelURL: methodsPage,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.pal.Approve(t.Context(), setup.ID, devpaypal.AnswerApprove, payer); err != nil {
		t.Fatal(err)
	}
	done, err := p.pal.CompleteSetup(t.Context(), setup.ID)
	if err != nil {
		t.Fatal(err)
	}
	m := models.PaymentMethod{
		CustomerID: p.harbor.ID, Provider: devpaypal.Name, ProviderMethod: done.PaymentMethod,
		ProviderCustomer: done.Customer, Kind: models.MethodPayPal, PayerEmail: payer, SavedBy: "Dana", CreatedAt: p.clock,
	}
	if err := p.db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	return m
}

// A PayPal account its payer takes the business off, in PayPal's own
// settings, is taken off the list as PayPal's event arrives, with its trail
// and the event saying whose it was; one the customer removed is taken off
// PayPal, whose event then finds nothing to do.
func TestPayPalAccountRemoved(t *testing.T) {
	p := savingPal(t)
	m := p.saves(t, stay)
	p.events(t)
	if err := p.pal.RemoveMethod(t.Context(), m.ProviderMethod); err != nil {
		t.Fatal(err)
	}
	p.events(t)
	if got, err := p.svc.Methods(t.Context(), p.harbor.ID); err != nil || len(got) != 0 {
		t.Errorf("Methods = %+v, %v", got, err)
	}
	removed := p.eventsOf(t, provider.EventMethodRemoved)
	if len(removed) != 1 || removed[0].Status != models.EventProcessed || removed[0].CustomerID == nil ||
		*removed[0].CustomerID != p.harbor.ID || removed[0].PayerEmail != stay {
		t.Errorf("the event %+v", removed)
	}
	trail := p.trailOf(t, payments.ActionMethodRemoved)
	if len(trail) != 1 || trail[0].ActorKind != models.ActorSystem || trail[0].ActorName != "PayPal stand-in" {
		t.Errorf("the trail %+v", trail)
	}

	m = p.saves(t, stay)
	if err := p.svc.RemoveMethod(t.Context(), audit.Contact(p.harbor), p.harbor, m.ID); err != nil {
		t.Fatal(err)
	}
	p.events(t)
	if removed := p.eventsOf(t, provider.EventMethodRemoved); len(removed) != 2 || removed[1].Status != models.EventIgnored {
		t.Errorf("the event of one removed here %+v", removed)
	}
}

// Payment methods offers a PayPal account to save, with PayPal's fee, while
// one can be saved, and says what was paid in each fee this year; staff are
// told whether one can be saved, and see the one saved, with PayPal among
// the ways a saved one is charged by while PayPal takes payments, saving or
// not.
func TestSavingPayPalOffered(t *testing.T) {
	p := savingPal(t)
	saving, err := p.svc.Saving(t.Context(), p.harbor)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(saving.Offer.Methods, ","); got != "card,paypal,bank_account" ||
		saving.Offer.PayPalFeePercent != 3.5 || saving.CardFees != 0 || saving.PayPalFees != 0 {
		t.Errorf("Saving = %s, %+v", got, saving)
	}
	m := p.saves(t, stay)
	if _, err := p.svc.PayOnline(t.Context(), audit.Contact(p.harbor), p.harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0406"}}, Saved: m.ID,
	}); err != nil {
		t.Fatal(err)
	}
	saving, err = p.svc.Saving(t.Context(), p.harbor)
	if err != nil || saving.PayPalFees != payments.PayPalFee(p.rules.v.Payments, 233730) || saving.CardFees != 0 ||
		len(saving.Saved) != 1 {
		t.Errorf("Saving after paying = %+v, %v", saving, err)
	}
	if kept, err := p.svc.Kept(t.Context(), p.harbor.Slug); err != nil || !kept.PayPal || len(kept.Saved) != 1 ||
		strings.Join(kept.Offer.Methods, ",") != "card,paypal,bank_account" || kept.Offer.PayPalFeePercent != 3.5 {
		t.Errorf("Kept = %+v, %v", kept, err)
	}
	if pay, err := p.svc.ToPay(t.Context(), p.harbor, true); err != nil || !pay.PayPalSaving {
		t.Errorf("ToPay = %+v, %v, want PayPal accounts saved", pay, err)
	}
	p.rules.v.Payments.PayPalSaving = false
	if pay, err := p.svc.ToPay(t.Context(), p.harbor, true); err != nil || pay.PayPalSaving {
		t.Errorf("ToPay with saving off = %+v, %v", pay, err)
	}
	if saving, err := p.svc.Saving(t.Context(), p.harbor); err != nil ||
		strings.Join(saving.Offer.Methods, ",") != "card,bank_account" || len(saving.Saved) != 1 {
		t.Errorf("Saving with saving off = %+v, %v", saving, err)
	}
	if kept, err := p.svc.Kept(t.Context(), p.harbor.Slug); err != nil || kept.PayPal || len(kept.Saved) != 1 ||
		strings.Join(kept.Offer.Methods, ",") != "card,paypal,bank_account" {
		t.Errorf("Kept with saving off = %+v, %v", kept, err)
	}
}

// What the contact of a customer billed in each currency could save before
// they are invited, as the customer form says it: each way Settings ›
// Payments offers in that currency whose provider takes it now, PayPal while
// an account can be saved, in the order the pages list them; and of those,
// the ones autopay charges, a bank account only while Settings › Autopay
// lets it.
func TestWhatANewContactCouldSave(t *testing.T) {
	p := savingPal(t)
	keyless := stand()
	keyless.ready = false
	noCards := p.service(t, keyless, provider.NewSwitch(devpaypal.Name, p.pal), payPage)
	p.rules.v.Payments.PayPalSaving = true
	base := p.rules.v
	tests := []struct {
		name     string
		currency string
		change   func()
		// keyless is a card provider that takes nothing now.
		keyless       bool
		ways, autopay string
	}{
		{
			name: "every way, autopay charging bank accounts", currency: "USD",
			change: func() { p.rules.v.Autopay.BankAccounts = true },
			ways:   "card,paypal,bank_account", autopay: "card,paypal,bank_account",
		},
		{
			name: "a bank account autopay does not charge", currency: "USD",
			ways: "card,paypal,bank_account", autopay: "card,paypal",
		},
		{name: "no bank account outside US dollars", currency: "CAD", ways: "card,paypal", autopay: "card,paypal"},
		{name: "no PayPal in a currency it refuses", currency: "HUF", ways: "card", autopay: "card"},
		{
			name: "no PayPal account while Payments saves none", currency: "USD",
			change: func() { p.rules.v.Payments.PayPalSaving = false },
			ways:   "card,bank_account", autopay: "card",
		},
		{
			name: "no cards offered", currency: "USD",
			change: func() { p.rules.v.Payments.OfferCards = false },
			ways:   "paypal,bank_account", autopay: "paypal",
		},
		{name: "a card provider without keys", currency: "USD", keyless: true, ways: "paypal", autopay: "paypal"},
		{
			name: "nothing offered", currency: "USD",
			change: func() {
				p.rules.v.Payments.OfferCards, p.rules.v.Payments.OfferBankAccounts = false, false
				p.rules.v.Payments.OfferPayPal = false
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p.rules.v = base
			if tt.change != nil {
				tt.change()
			}
			svc := p.svc
			if tt.keyless {
				svc = noCards
			}
			got := svc.SavesIn(tt.currency)
			if got.Ways == nil || got.Autopay == nil || strings.Join(got.Ways, ",") != tt.ways ||
				strings.Join(got.Autopay, ",") != tt.autopay {
				t.Errorf("SavesIn(%s) = %+v, want %s and autopay %s", tt.currency, got, tt.ways, tt.autopay)
			}
		})
	}
}

// palFaults is PayPal's stand-in, answering or failing where a test says.
type palFaults struct {
	*devpaypal.Provider
	saveErr, completeErr, removeErr error
	saved, completed                *provider.Setup
}

func (f palFaults) Ready() bool { return true }

func (f palFaults) SaveMethod(ctx context.Context, req provider.SetupRequest) (provider.Setup, error) {
	switch {
	case f.saveErr != nil:
		return provider.Setup{}, f.saveErr
	case f.saved != nil:
		return *f.saved, nil
	}
	return f.Provider.SaveMethod(ctx, req)
}

func (f palFaults) CompleteSetup(ctx context.Context, id string) (provider.Setup, error) {
	switch {
	case f.completeErr != nil:
		return provider.Setup{}, f.completeErr
	case f.completed != nil:
		return *f.completed, nil
	}
	return f.Provider.CompleteSetup(ctx, id)
}

func (f palFaults) RemoveMethod(ctx context.Context, id string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	return f.Provider.RemoveMethod(ctx, id)
}

// What PayPal says as an account is saved, when it is not the account
// saved, is said in the customer's words, and the saving kept as failed
// where PayPal will never save it.
func TestSavingWithPayPalFailing(t *testing.T) {
	tests := []struct {
		name     string
		faults   palFaults
		atReturn bool
		status   int
		code     apierr.Code
		says     string
		ends     string
	}{
		{"PayPal out of reach", palFaults{saveErr: provider.ErrUnavailable}, false, http.StatusServiceUnavailable,
			apierr.CodeUnavailable, "", models.SetupFailed},
		{"no page to agree on", palFaults{saved: &provider.Setup{ID: "STDEVX", Status: provider.Succeeded}}, false,
			http.StatusInternalServerError, "", "", models.SetupFailed},
		{"a saving PayPal lost", palFaults{completeErr: provider.ErrNotFound}, true, http.StatusPaymentRequired,
			apierr.CodePaymentFailed, "PayPal didn't save your PayPal account. Nothing was saved.", models.SetupFailed},
		{"PayPal out of reach on the way back", palFaults{completeErr: provider.ErrUnavailable}, true,
			http.StatusServiceUnavailable, apierr.CodeUnavailable, "", models.SetupStarted},
		{"still saving", palFaults{completed: &provider.Setup{Status: provider.Processing}}, true,
			http.StatusServiceUnavailable, apierr.CodeUnavailable,
			"PayPal is still saving your account. Look again in a minute.", models.SetupStarted},
		{"refused, no code given", palFaults{completed: &provider.Setup{Status: provider.Canceled}}, true,
			http.StatusPaymentRequired, apierr.CodePaymentFailed,
			"PayPal didn't save your PayPal account. Nothing was saved.", models.SetupFailed},
		{"saved as nothing", palFaults{completed: &provider.Setup{Status: provider.Succeeded}}, true,
			http.StatusInternalServerError, "", "", models.SetupStarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			faults := tt.faults
			faults.Provider = p.pal
			healthy := p.svc
			p.svc = p.service(t, p.cards, faults, payPage)
			p.rules.v.Payments.PayPalSaving = true
			svc := p.svc
			if tt.atReturn {
				svc = healthy
			}
			_, err := svc.SaveMethod(t.Context(), audit.Contact(p.harbor), p.harbor, payments.MethodChoice{
				Method: models.MethodPayPal,
			})
			if tt.atReturn {
				e, _ := refusal(t, err)
				ref, _ := e.Details["setup"].(string)
				page, _ := e.Details["approve_url"].(string)
				p.agrees(t, page, devpaypal.AnswerApprove, stay)
				_, err = p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
			}
			e, ok := apierr.As(err)
			switch {
			case tt.status == http.StatusInternalServerError && ok:
				t.Errorf("got a refusal %v, want an error", err)
			case tt.status != http.StatusInternalServerError && (!ok || e.Status != tt.status || e.Code != tt.code ||
				(tt.says != "" && e.Message != tt.says)):
				t.Errorf("got %v, want a %d %s", err, tt.status, tt.code)
			}
			var row models.MethodSetup
			if err := p.db.Where("customer_id = ?", p.harbor.ID).Order("id DESC").Take(&row).Error; err != nil {
				t.Fatal(err)
			}
			if row.Status != tt.ends {
				t.Errorf("the saving %+v", row)
			}
		})
	}
}

// PayPal no longer taking payments as the customer comes back is said so,
// and the saving waits; a second account PayPal will not take back off is
// refused all the same.
func TestComingBackToSavePayPalFails(t *testing.T) {
	p := savingPal(t)
	ref, page := p.startsSaving(t, p.svc, p.harbor)
	p.agrees(t, page, devpaypal.AnswerApprove, stay)
	gone := p.service(t, p.cards, nil, payPage)
	_, err := gone.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
	refusedAs(t, err, http.StatusServiceUnavailable, apierr.CodeUnavailable,
		"PayPal accounts can't be saved just now. Try again later.")

	p.rules.v.Payments.PayPalSaving = true
	second, secondPage := p.startsSaving(t, p.svc, p.harbor)
	p.agrees(t, secondPage, devpaypal.AnswerApprove, "other@harborpine.example")
	if _, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil); err != nil {
		t.Fatal(err)
	}
	stuck := p.service(t, p.cards, palFaults{Provider: p.pal, removeErr: provider.ErrUnavailable}, payPage)
	_, err = stuck.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, second, 0, nil)
	refusedAs(t, err, http.StatusConflict, apierr.CodeConflict,
		"Your PayPal account is saved already. Remove it to save another.")
}

// The database failing as a saving is written down, as PayPal's ID for it
// is kept, as one is found again, or as the account is listed, is an error;
// one failing as a saving is marked failed leaves it started, for the sweep.
func TestSavingPayPalWithTheDatabaseFailing(t *testing.T) {
	for _, tt := range []struct {
		name, op, table string
		atReturn        bool
	}{
		{"writing the saving down", "create", "method_setups", false},
		{"keeping PayPal's ID", "update", "method_setups", false},
		{"finding the saving", "query", "method_setups", true},
		{"finding their PayPal account", "query", "payment_methods", false},
		{"holding the customer", "query", "customers", true},
		{"listing the account", "create", "payment_methods", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			var ref string
			if tt.atReturn {
				var page string
				ref, page = p.startsSaving(t, p.svc, p.harbor)
				p.agrees(t, page, devpaypal.AnswerApprove, stay)
			}
			p.breaks(t, tt.op, tt.table)
			var err error
			if tt.atReturn {
				_, err = p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil)
			} else {
				_, err = p.svc.SaveMethod(t.Context(), audit.Contact(p.harbor), p.harbor, payments.MethodChoice{
					Method: models.MethodPayPal,
				})
			}
			if !errors.Is(err, errBroken) {
				t.Errorf("got %v", err)
			}
		})
	}
	p := savingPal(t)
	faults := p.service(t, p.cards, palFaults{Provider: p.pal, saveErr: provider.ErrUnavailable}, payPage)
	p.rules.v.Payments.PayPalSaving = true
	p.breaks(t, "update", "method_setups")
	_, err := faults.SaveMethod(t.Context(), audit.Contact(p.harbor), p.harbor, payments.MethodChoice{
		Method: models.MethodPayPal,
	})
	refusedAs(t, err, http.StatusServiceUnavailable, apierr.CodeUnavailable,
		"The payment provider can't be reached just now. Try again in a minute.")
	var row models.MethodSetup
	if err := p.db.Where("customer_id = ?", p.harbor.ID).Take(&row).Error; err != nil || row.Status != models.SetupStarted {
		t.Errorf("the saving %+v, %v", row, err)
	}
}

// A duplicate key as the PayPal account is listed is none the saving
// answers: the customer is held and their accounts read first. So nothing
// tells the log to expect it, and the log writes it as the error it is.
// The account listed already for another customer stands for a clash
// nothing foresees.
func TestAPayPalAccountRefusedAsListedAlready(t *testing.T) {
	p := savingPal(t)
	ref, page := p.startsSaving(t, p.svc, p.harbor)
	p.agrees(t, page, devpaypal.AnswerApprove, stay)
	saved, err := p.pal.CompleteSetup(t.Context(), strings.TrimPrefix(page, site+devpaypal.PagePath))
	if err != nil {
		t.Fatal(err)
	}
	osprey := p.customer(t, "Osprey Outfitters", "USD")
	if err := p.db.Create(&models.PaymentMethod{
		CustomerID: osprey.ID, Provider: devpaypal.Name, ProviderMethod: saved.PaymentMethod,
		Kind: models.MethodPayPal, SavedBy: "Sam Ortiz", CreatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	failed := testsupport.Failures(t, p.db)
	if _, err := p.svc.SetupReturned(t.Context(), audit.Contact(p.harbor), p.harbor, ref, 0, nil); !db.IsDuplicateKey(err) {
		t.Errorf("got %v, want the duplicate key", err)
	}
	met := 0
	for _, f := range failed() {
		if !db.IsDuplicateKey(f.Err) {
			continue
		}
		met++
		if f.Expected {
			t.Errorf("the duplicate key was marked expected, so the log leaves it out: %s", f.SQL)
		}
	}
	if met == 0 {
		t.Error("no duplicate key was met")
	}
}
