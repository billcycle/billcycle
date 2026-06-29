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

package devpaypal_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// The address Blue Heron Inn saves, and the pages a saving comes back to.
const (
	stay   = "stay@blueheroninn.example"
	saved  = site + "/portal/payment-methods?saving=ref-7"
	cancel = site + "/portal/payment-methods?saving=ref-7&cancelled=1"
)

// save is an account being saved with reference ref, waiting for its payer.
func save(t *testing.T, p *devpaypal.Provider, ref string) provider.Setup {
	t.Helper()
	setup, err := p.SaveMethod(t.Context(), provider.SetupRequest{
		Reference: ref, Method: provider.MethodPayPal, ReturnURL: saved, CancelURL: cancel, Business: "Fjord Works",
	})
	if err != nil {
		t.Fatal(err)
	}
	return setup
}

// saveAs is an account saved, as payer agreed to it on the page.
func saveAs(t *testing.T, p *devpaypal.Provider, payer string) provider.Setup {
	t.Helper()
	setup := save(t, p, "ref-"+payer)
	if _, err := p.Approve(t.Context(), setup.ID, devpaypal.AnswerApprove, payer); err != nil {
		t.Fatal(err)
	}
	done, err := p.CompleteSetup(t.Context(), setup.ID)
	if err != nil || done.Status != provider.Succeeded {
		t.Fatalf("CompleteSetup = %+v, %v", done, err)
	}
	return done
}

// An account being saved waits for its payer on the stand-in's page, the
// same one for the same reference; once they agree it is saved as they come
// back, with PayPal's event, its address in its ID, and the same account
// answered again.
func TestSaving(t *testing.T) {
	p, s := stand(t)
	setup := save(t, p, "ref-7")
	if setup.Status != provider.RequiresAction || setup.ApproveURL != site+devpaypal.PagePath+setup.ID ||
		len(setup.ID) != 17 || !strings.HasPrefix(setup.ID, "STDEV") {
		t.Fatalf("SaveMethod = %+v", setup)
	}
	if again := save(t, p, "ref-7"); again.ID != setup.ID {
		t.Errorf("the same reference made setup %s, then %s", setup.ID, again.ID)
	}
	page, err := p.Order(t.Context(), setup.ID)
	if want := (devpaypal.Order{Token: setup.ID, Business: "Fjord Works", Open: true, Saving: true}); err != nil ||
		page != want {
		t.Errorf("Order = %+v, %v", page, err)
	}
	if got, err := p.CompleteSetup(t.Context(), setup.ID); err != nil || got.Status != provider.RequiresAction {
		t.Errorf("CompleteSetup before an answer = %+v, %v", got, err)
	}
	back, err := p.Approve(t.Context(), setup.ID, devpaypal.AnswerApprove, " "+stay+" ")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(back)
	if q := u.Query(); !strings.HasPrefix(back, site+"/portal/payment-methods?") || q.Get("saving") != "ref-7" ||
		q.Get("approval_token_id") != setup.ID || q.Get("cancelled") != "" {
		t.Errorf("sent back to %s", back)
	}
	if got, err := p.Setup(t.Context(), setup.ID); err != nil || got.Status != provider.Processing {
		t.Errorf("Setup once agreed to = %+v, %v", got, err)
	}
	done, err := p.CompleteSetup(t.Context(), setup.ID)
	if err != nil || done.Status != provider.Succeeded || !strings.HasPrefix(done.PaymentMethod, "PTDEV") ||
		done.PayerEmail != stay || done.Customer == "" || done.ID != setup.ID {
		t.Fatalf("CompleteSetup = %+v, %v", done, err)
	}
	if again, err := p.CompleteSetup(t.Context(), setup.ID); err != nil || again != done {
		t.Errorf("CompleteSetup again = %+v, %v", again, err)
	}
	if got, err := p.Setup(t.Context(), setup.ID); err != nil || got != done {
		t.Errorf("Setup once saved = %+v, %v", got, err)
	}
	if types := s.types(t, p); len(types) != 1 || types[0] != paypal.EventTokenCreated {
		t.Fatalf("events %v", types)
	}
	ev, err := p.ParseEvent(s.body[0])
	if err != nil || ev.Kind != provider.EventMethodSaved || ev.PaymentMethodID != done.PaymentMethod ||
		ev.CustomerID != done.Customer {
		t.Errorf("the event = %+v, %v", ev, err)
	}
	if page, err := p.Order(t.Context(), setup.ID); err != nil || page.Open {
		t.Errorf("Order once answered = %+v, %v", page, err)
	}
	if again, err := p.Approve(t.Context(), setup.ID, devpaypal.AnswerDecline, "other@example.com"); err != nil ||
		again != back {
		t.Errorf("answered again, sent to %s, %v", again, err)
	}
}

// What the payer answers is what becomes of the saving: declined, PayPal
// refuses to save the account as they come back; given up, they go back by
// the cancel address and the saving waits as it was; an answer the page has
// no button for is refused; and an address left out, or typed too long, is
// PayPal's own default, or cut.
func TestSavingAnswers(t *testing.T) {
	p, _ := stand(t)
	ctx := t.Context()

	declined := save(t, p, "ref-1")
	if _, err := p.Approve(ctx, declined.ID, devpaypal.AnswerDecline, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := p.CompleteSetup(ctx, declined.ID); err != nil || got.Status != provider.Failed ||
		got.FailureCode != "instrument_declined" || got.PaymentMethod != "" {
		t.Errorf("CompleteSetup declined = %+v, %v", got, err)
	}

	left := save(t, p, "ref-2")
	back, err := p.Approve(ctx, left.ID, devpaypal.AnswerCancel, "")
	u, _ := url.Parse(back)
	if err != nil || u.Query().Get("cancelled") != "1" || u.Query().Get("approval_token_id") != left.ID {
		t.Errorf("given up, sent to %s, %v", back, err)
	}
	if got, err := p.CompleteSetup(ctx, left.ID); err != nil || got.Status != provider.RequiresAction {
		t.Errorf("CompleteSetup given up = %+v, %v", got, err)
	}

	waiting := save(t, p, "ref-3")
	if _, err := p.Approve(ctx, waiting.ID, devpaypal.AnswerPending, ""); err == nil {
		t.Error("a saving was left pending")
	} else if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation {
		t.Errorf("an answer with no button = %v", err)
	}

	if got := saveAs(t, p, ""); got.PayerEmail != devpaypal.DefaultPayer {
		t.Errorf("saved as %q", got.PayerEmail)
	}
	long := strings.Repeat("a", 90) + "@example.com"
	got := saveAs(t, p, long)
	if got.PayerEmail != long[:84] || len(got.PaymentMethod) > 128 {
		t.Errorf("saved as %q, %d long", got.PayerEmail, len(got.PaymentMethod))
	}
	if again, err := p.Pay(ctx, provider.Request{
		Reference: "ref-long", Amount: 100, Currency: "USD", Method: provider.MethodPayPal, PaymentMethod: got.PaymentMethod,
	}); err != nil || again.PayerEmail != long[:84] {
		t.Errorf("paid from the long one = %+v, %v", again, err)
	}
}

// What a saving is never asked: a card, no reference, no way back. A setup
// token the stand-in never made is not found.
func TestSavingRefuses(t *testing.T) {
	p, _ := stand(t)
	for name, change := range map[string]func(*provider.SetupRequest){
		"a card":         func(r *provider.SetupRequest) { r.Method = provider.MethodCard },
		"no reference":   func(r *provider.SetupRequest) { r.Reference = "" },
		"no way back":    func(r *provider.SetupRequest) { r.ReturnURL = "" },
		"no way to quit": func(r *provider.SetupRequest) { r.CancelURL = "" },
	} {
		t.Run(name, func(t *testing.T) {
			req := provider.SetupRequest{Reference: "ref-1", Method: provider.MethodPayPal, ReturnURL: saved, CancelURL: cancel}
			change(&req)
			if got, err := p.SaveMethod(t.Context(), req); err == nil {
				t.Fatalf("SaveMethod = %+v", got)
			}
		})
	}
	if _, err := p.SaveMethod(t.Context(), provider.SetupRequest{Method: provider.MethodCard}); !errors.Is(err,
		errors.ErrUnsupported) {
		t.Errorf("saving a card = %v", err)
	}
	for name, call := range map[string]func() error{
		"Setup":         func() error { _, err := p.Setup(t.Context(), "STDEVX"); return err },
		"CompleteSetup": func() error { _, err := p.CompleteSetup(t.Context(), "STDEVX"); return err },
	} {
		if err := call(); !errors.Is(err, provider.ErrNotFound) {
			t.Errorf("%s = %v", name, err)
		}
	}
}

// An invoice is paid from an account saved as the order is made, with
// PayPal's event, the same order for the same reference, even once the
// server has restarted, and with nobody there, as autopay pays; "declined@"
// is refused as PayPal refuses its funding, with no order made, and
// "action@" waits on the page, as PayPal may ask, until the payer approves it
// there, or fails at once with nobody there to.
func TestPayingFromAnAccount(t *testing.T) {
	p, s := stand(t)
	ctx := t.Context()
	token := saveAs(t, p, stay).PaymentMethod
	s.types(t, p)
	pay := func(p *devpaypal.Provider, ref, token string) (provider.Result, error) {
		return p.Pay(ctx, provider.Request{
			Reference: ref, Amount: 233730, Currency: "usd", Description: "Invoice INV-2026-0406",
			Method: provider.MethodPayPal, PaymentMethod: token, ReturnURL: site + "/pay?paying=" + ref,
			CancelURL: site + "/pay?paying=" + ref + "&cancelled=1",
		})
	}

	res, err := pay(p, "ref-1", token)
	if err != nil || res.Status != provider.Succeeded || res.ChargeID == "" || res.PayerEmail != stay ||
		res.Amount != 233730 || res.Currency != "USD" || res.ApproveURL != "" || !kept(res) {
		t.Fatalf("Pay = %+v, %v", res, err)
	}
	if again, err := pay(p, "ref-1", token); err != nil || !same(again, res) {
		t.Errorf("the same reference again = %+v, %v", again, err)
	}
	if types := s.types(t, p); len(types) != 2 || types[1] != paypal.EventCaptureCompleted {
		t.Errorf("events %v", types)
	}

	later, _ := stand(t)
	if res, err := pay(later, "ref-2", token); err != nil || res.Status != provider.Succeeded || res.PayerEmail != stay {
		t.Errorf("Pay after a restart = %+v, %v", res, err)
	}

	declined := saveAs(t, p, "declined@example.com").PaymentMethod
	if res, err := pay(p, "ref-3", declined); err != nil || res.Status != provider.Failed ||
		res.FailureCode != "instrument_declined" || res.ID != "" || res.Reference != "ref-3" {
		t.Errorf("Pay declined = %+v, %v", res, err)
	}

	acts := saveAs(t, p, "action@example.com").PaymentMethod
	for name, token := range map[string]string{"declined": declined, "wanting its payer": acts} {
		t.Run("nobody there, "+name, func(t *testing.T) {
			res, err := p.Pay(ctx, provider.Request{
				Reference: "ref-away-" + name, Amount: 233730, Currency: "usd", Method: provider.MethodPayPal,
				PaymentMethod: token, OffSession: true,
			})
			want := map[string]string{"declined": "instrument_declined", "wanting its payer": "authentication_required"}
			if err != nil || res.Status != provider.Failed || res.FailureCode != want[name] || res.ID != "" ||
				res.ApproveURL != "" {
				t.Errorf("Pay = %+v, %v", res, err)
			}
		})
	}
	if res, err := p.Pay(ctx, provider.Request{
		Reference: "ref-away", Amount: 233730, Currency: "usd", Method: provider.MethodPayPal, PaymentMethod: token,
		OffSession: true,
	}); err != nil || res.Status != provider.Succeeded || res.PayerEmail != stay {
		t.Errorf("Pay with nobody there = %+v, %v", res, err)
	}
	res, err = pay(p, "ref-4", acts)
	if err != nil || res.Status != provider.RequiresAction || res.ApproveURL != site+devpaypal.PagePath+res.ID {
		t.Fatalf("Pay wanting the payer = %+v, %v", res, err)
	}
	if _, err := p.Approve(ctx, res.ID, devpaypal.AnswerApprove, ""); err != nil {
		t.Fatal(err)
	}
	if done, err := p.Complete(ctx, res.ID); err != nil || done.Status != provider.Succeeded {
		t.Errorf("Complete once approved = %+v, %v", done, err)
	}

	for name, token := range map[string]string{
		"none of the stand-in's":  "8kk8451t",
		"no address after it":     "PTDEV0A1B2C3D-",
		"no hex before it":        "PTDEVWXYZWXYZ-c3RheQ",
		"no base64 after it":      "PTDEV0A1B2C3D-***",
		"no dash between the two": "PTDEV0A1B2C3DXc3RheQ",
	} {
		t.Run(name, func(t *testing.T) {
			if res, err := pay(p, "ref-"+name, token); !errors.Is(err, provider.ErrNotFound) {
				t.Errorf("Pay = %+v, %v", res, err)
			}
		})
	}
}

// An account removed is taken off with PayPal's event, which names PayPal's
// customer while the stand-in remembers it, and is never paid from again;
// removing it twice does nothing more, and an ID that is no payment token is
// not found.
func TestRemoving(t *testing.T) {
	p, s := stand(t)
	ctx := t.Context()
	done := saveAs(t, p, stay)
	if err := p.RemoveMethod(ctx, done.PaymentMethod); err != nil {
		t.Fatal(err)
	}
	if err := p.RemoveMethod(ctx, done.PaymentMethod); err != nil {
		t.Errorf("removed again: %v", err)
	}
	types := s.types(t, p)
	if len(types) != 2 || types[1] != paypal.EventTokenDeleted {
		t.Fatalf("events %v", types)
	}
	ev, err := p.ParseEvent(s.body[1])
	if err != nil || ev.Kind != provider.EventMethodRemoved || ev.PaymentMethodID != done.PaymentMethod ||
		ev.CustomerID != done.Customer {
		t.Errorf("the event = %+v, %v", ev, err)
	}
	if res, err := p.Pay(ctx, provider.Request{
		Reference: "ref-1", Amount: 100, Currency: "USD", Method: provider.MethodPayPal, PaymentMethod: done.PaymentMethod,
	}); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("paid from one removed = %+v, %v", res, err)
	}
	if err := p.RemoveMethod(ctx, "8kk8451t"); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("removed one never saved: %v", err)
	}

	later, ls := stand(t)
	if err := later.RemoveMethod(ctx, done.PaymentMethod); err != nil {
		t.Fatal(err)
	}
	ls.types(t, later)
	if ev, err := later.ParseEvent(ls.body[0]); err != nil || ev.Kind != provider.EventMethodRemoved ||
		ev.CustomerID != "" {
		t.Errorf("the event after a restart = %+v, %v", ev, err)
	}
}
