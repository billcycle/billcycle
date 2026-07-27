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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// notReady has p pay through a card provider that takes no payments yet,
// with PayPal as it was, PayPal accounts still saved.
func notReady(t *testing.T, p *palWorld) {
	cards := stand()
	cards.ready = false
	p.svc = p.service(t, cards, provider.NewSwitch(devpaypal.Name, p.pal), payPage)
	p.rules.v.Payments.PayPalSaving = true
}

// Staff ask a customer's account owner for a payment method from the
// customer's page: the email names the ways the customer can add in the
// portal now, with their payment methods to add it at, and the trail says
// who asked and where it went, about the customer. A card and a bank account
// are named while Settings › Payments offers them and the card provider
// takes them; a PayPal account while one can be saved and none is.
func TestAskingForAMethod(t *testing.T) {
	tests := []struct {
		name               string
		set                func(t *testing.T, p *palWorld)
		card, bank, paypal bool
	}{
		{"every way", func(*testing.T, *palWorld) {}, true, true, true},
		{"a PayPal account saved already", func(t *testing.T, p *palWorld) { p.saves(t, stay) }, true, true, false},
		{"PayPal accounts not saved", func(_ *testing.T, p *palWorld) { p.rules.v.Payments.PayPalSaving = false },
			true, true, false},
		{"bank accounts not offered", func(_ *testing.T, p *palWorld) { p.rules.v.Payments.OfferBankAccounts = false },
			true, false, true},
		{"the card provider taking none yet", notReady, false, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			tt.set(t, p)
			to, err := p.svc.AskForMethod(t.Context(), sam, " harbor-pine-dental ")
			if err != nil || to != p.harbor.Email {
				t.Fatalf("asked at %q, %v", to, err)
			}
			asked := p.mailsOf(t, mail.TemplateMethodRequest)
			if len(asked) != 1 || asked[0].ToAddress != p.harbor.Email || asked[0].CustomerID == nil ||
				*asked[0].CustomerID != p.harbor.ID {
				t.Fatalf("emailed %+v", asked)
			}
			if says := asked[0].Params; says["customer"] != "Harbor Pine Dental" || says["first"] != "" ||
				says["card"] != tt.card || says["bank"] != tt.bank || says["paypal"] != tt.paypal ||
				says["by"] != "Sam Ortiz" || says["methods"] != methodsPage {
				t.Errorf("the email says %v", says)
			}
			trail := p.trailOf(t, payments.ActionMethodAsked)
			if len(trail) != 1 || trail[0].ActorName != "Sam Ortiz" || trail[0].ActorKind != models.ActorStaff ||
				trail[0].CustomerID == nil || *trail[0].CustomerID != p.harbor.ID {
				t.Fatalf("the trail is %+v", trail)
			}
			if says := detailsOf(t, trail[0]); len(says) != 1 || says["to"] != p.harbor.Email {
				t.Errorf("the trail says %v", says)
			}
		})
	}
}

// Nobody is asked who cannot sign in to the portal, who has no address to
// ask at, or who can add nothing there now; nor a customer nobody has. None
// of them is emailed, and the trail says nothing.
func TestAskingForAMethodRefused(t *testing.T) {
	const nothing = "Harbor Pine Dental can't add a payment method in the portal now: Settings › Payments offers " +
		"none they can save."
	tests := []struct {
		name   string
		slug   string
		set    func(t *testing.T, p *palWorld)
		status int
		code   apierr.Code
		says   string
	}{
		{"a customer nobody has", "nobody", func(*testing.T, *palWorld) {}, http.StatusNotFound, apierr.CodeNotFound,
			`There is no customer "nobody".`},
		{"an archived customer", "harbor-pine-dental", func(t *testing.T, p *palWorld) {
			if err := p.db.Model(&p.harbor).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
		}, http.StatusConflict, apierr.CodeConflict,
			"Harbor Pine Dental is archived, so their contact cannot sign in to the portal. Bring them back first."},
		{"a customer with no address", "harbor-pine-dental", func(t *testing.T, p *palWorld) {
			if err := p.db.Model(&p.harbor).Update("email", "").Error; err != nil {
				t.Fatal(err)
			}
		}, http.StatusConflict, apierr.CodeNoOwnerAddress,
			"Harbor Pine Dental has no email address to ask at. Add one to their details."},
		{"saving turned off in the portal", "harbor-pine-dental", func(_ *testing.T, p *palWorld) {
			p.rules.v.Portal.SaveMethods = false
		}, http.StatusConflict, apierr.CodeConflict, "Harbor Pine Dental can't add a payment method in the portal now: " +
			"Settings › Customer portal does not let customers save one."},
		{"no way offered", "harbor-pine-dental", func(_ *testing.T, p *palWorld) {
			p.rules.v.Payments.OfferCards, p.rules.v.Payments.OfferBankAccounts = false, false
			p.rules.v.Payments.OfferPayPal = false
		}, http.StatusConflict, apierr.CodeConflict, nothing},
		{"the card provider taking none yet, and a PayPal account saved", "harbor-pine-dental",
			func(t *testing.T, p *palWorld) {
				p.saves(t, stay)
				notReady(t, p)
			}, http.StatusConflict, apierr.CodeConflict, nothing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			tt.set(t, p)
			to, err := p.svc.AskForMethod(t.Context(), sam, tt.slug)
			refusedAs(t, err, tt.status, tt.code, tt.says)
			if to != "" || len(p.mailsOf(t, mail.TemplateMethodRequest)) != 0 ||
				len(p.trailOf(t, payments.ActionMethodAsked)) != 0 {
				t.Errorf("asked at %q all the same", to)
			}
		})
	}
}

// Each statement asking for a method sends, failed in turn, fails the ask
// with what it was doing, as no fault of the client's; and a service with no
// outbox asks nobody.
func TestAskingForAMethodFailing(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the customer"},
		{"their saved methods", testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"},
			"list the saved payment methods"},
		{"the email", testsupport.Fault{Op: testsupport.Create, Table: "emails"}, "email"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record payments.method_asked"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := savingPal(t)
			testsupport.Fail(t, p.db, tt.fault)
			_, err := p.svc.AskForMethod(t.Context(), sam, "harbor-pine-dental")
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("%v reads as the client's fault", err)
			}
		})
	}

	t.Run("without an outbox", func(t *testing.T) {
		w := newWorld(t)
		harborOwes(t, w)
		quiet := payments.New(w.db, w.rules, w.counts, payments.Receipts{Documents: w.paper, Links: w.links},
			payments.Options{Cards: stand(), MethodsPage: methodsPage, Now: func() time.Time { return w.clock }},
			testsupport.Logger())
		_, err := quiet.AskForMethod(t.Context(), sam, "harbor-pine-dental")
		if err == nil || !strings.Contains(err.Error(), "no outbox") {
			t.Fatalf("asking: %v", err)
		}
		if _, ok := apierr.As(err); ok {
			t.Errorf("%v reads as the client's fault", err)
		}
	})
}
