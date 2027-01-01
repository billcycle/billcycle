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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// palWorld is a world whose customers pay through two stand-ins side by
// side, as under BILLING_PROVIDER=dev: Stripe's for cards and bank
// accounts, and PayPal's, whose events go to an outbox of the test's own;
// with Settings › Payments offering PayPal at a 3.5% fee. Harbor owes the
// drawing's two invoices.
type palWorld struct {
	*world
	svc    *payments.Service
	cards  online
	pal    *devpaypal.Provider
	sent   *palSent
	harbor models.Customer
}

// palSent keeps the events PayPal's stand-in sends.
type palSent struct {
	mu     sync.Mutex
	header []http.Header
	body   [][]byte
}

func withPayPal(t *testing.T) *palWorld {
	t.Helper()
	w := newWorld(t)
	p := &palWorld{world: w, cards: stand(), sent: &palSent{}}
	p.pal = devpaypal.New(devpaypal.Options{Now: func() time.Time { return w.clock }, PublicURL: site},
		testsupport.Logger())
	p.pal.Attach(func(_ context.Context, header http.Header, body []byte) error {
		p.sent.mu.Lock()
		defer p.sent.mu.Unlock()
		p.sent.header, p.sent.body = append(p.sent.header, header), append(p.sent.body, body)
		return nil
	})
	p.harbor, _, _ = harborOwes(t, w)
	p.svc = p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, p.pal), payPage)
	return p
}

// service is a payment service over the world taking cards through cards
// and PayPal through pal, with page as its Pay page, as Settings › Payments
// has paying with PayPal.
func (p *palWorld) service(t *testing.T, cards, pal payments.Online, page string) *payments.Service {
	t.Helper()
	svc := paying(t, p.world, cards)
	p.rules.v.Payments.OfferPayPal, p.rules.v.Payments.PayPalFee, p.rules.v.Payments.PayPalFeePercent = true, true, 3.5
	if pal == nil {
		return svc
	}
	return payments.New(p.db, p.rules, p.counts, p.world.receipts, payments.Options{
		Cards: cards, PayPal: pal, PayPage: page, MethodsPage: methodsPage, SubscriptionsPage: subsPage, Site: site,
		Now: func() time.Time { return p.clock },
	}, testsupport.Logger())
}

// pays has Harbor pay what is chosen with PayPal, and answers the try, and
// PayPal's page the payer is sent to.
func (p *palWorld) pays(t *testing.T, invoices ...string) (models.PaymentTry, string) {
	t.Helper()
	_, err := p.svc.PayOnline(t.Context(), audit.Contact(p.harbor), p.harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: invoices, Method: models.MethodPayPal},
	})
	e, try := p.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	page, _ := e.Details["approve_url"].(string)
	if e.Message != "PayPal opens, to approve this payment." || e.Details["client_secret"] != nil ||
		page != site+devpaypal.PagePath+try.ProviderPayment {
		t.Fatalf("paying with PayPal: %v %v", e, e.Details)
	}
	return try, page
}

// answers is the payer answering on PayPal's page, as payer, and where it
// sends them back to.
func (p *palWorld) answers(t *testing.T, try models.PaymentTry, answer, payer string) *url.URL {
	t.Helper()
	back, err := p.pal.Approve(t.Context(), try.ProviderPayment, answer, payer)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(back)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// events takes in the events PayPal's stand-in sent, and applies them.
func (p *palWorld) events(t *testing.T) {
	t.Helper()
	if err := p.pal.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.sent.mu.Lock()
	header, body := p.sent.header, p.sent.body
	p.sent.header, p.sent.body = nil, nil
	p.sent.mu.Unlock()
	for i := range body {
		if err := p.svc.Receive(t.Context(), devpaypal.Name, header[i], bytes.NewReader(body[i])); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.svc.ApplyEvents(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// receiptsQueued is how many receipts were queued.
func (p *palWorld) receiptsQueued(t *testing.T) int {
	t.Helper()
	n := 0
	for _, m := range p.outbox(t) {
		if m.Template == mail.TemplateReceipt {
			n++
		}
	}
	return n
}

// A customer pays with PayPal on PayPal's page: the try is written with
// PayPal's fee, the page sends them back to the page they paid on, told
// which payment to ask after, and once back the payment is captured and made,
// with the account it came from, its capture and what PayPal kept of it, and
// its receipt. Asked again, it answers the same.
func TestPayingWithPayPal(t *testing.T) {
	p := withPayPal(t)
	try, _ := p.pays(t, "INV-2026-0406", "INV-2026-0435")
	fee := payments.PayPalFee(p.rules.v.Payments, 429480)
	if try.Method != models.MethodPayPal || try.Provider != devpaypal.Name || try.Status != models.TryRequiresAction ||
		try.Fee != fee || fee != 15032 || try.FeeRate != 3500 || try.Amount != 429480 {
		t.Fatalf("the try is %+v", try)
	}
	if o, err := p.pal.Order(t.Context(), try.ProviderPayment); err != nil || o.Business != "Fjord Works" ||
		o.Amount != try.Gross() || o.Description != "Invoices INV-2026-0406, INV-2026-0435" {
		t.Errorf("PayPal was asked for %+v, %v", o, err)
	}
	back := p.answers(t, try, devpaypal.AnswerApprove, "office@harborpine.example")
	if q := back.Query(); back.Scheme+"://"+back.Host+back.Path != payPage || q.Get("paying") != try.Reference ||
		q.Get("token") != try.ProviderPayment || q.Has("cancelled") {
		t.Errorf("PayPal sent the payer back to %s", back)
	}

	out, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
	if err != nil || out.Payment == nil {
		t.Fatalf("Returned = %+v, %v", out, err)
	}
	pay := out.Payment.Payment
	if pay.Method != models.MethodPayPal || pay.Provider != devpaypal.Name || pay.PayerEmail != "office@harborpine.example" ||
		pay.ProviderPayment != try.ProviderPayment || !strings.HasPrefix(pay.ProviderCharge, "CAPDEV") ||
		pay.Fee != fee || pay.FeeRate != 3500 || pay.Amount != 429480 || pay.Status != models.PaymentSucceeded ||
		pay.ProviderFee == nil || *pay.ProviderFee != 15562 || pay.ProviderFeeCurrency != "USD" {
		t.Errorf("paid %+v", pay)
	}
	if n := p.receiptsQueued(t); n != len(p.harbor.SendTo) {
		t.Errorf("%d receipts queued, want one to each of %v", n, p.harbor.SendTo)
	}
	again, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
	if err != nil || again.Payment == nil || again.Payment.Payment.ID != pay.ID {
		t.Errorf("Returned again = %+v, %v", again, err)
	}
	// PayPal's event of the capture finds the payment made already.
	p.events(t)
	if got := p.world.events(t); len(got) != 1 || got[0].Status != models.EventProcessed ||
		got[0].EventType != paypal.EventCaptureCompleted || got[0].PayerEmail != "office@harborpine.example" {
		t.Errorf("events %+v", got)
	}
}

// Back from PayPal's page without paying, the customer is sent to the page
// they paid on, told they gave up; nothing waits but the try, which the
// sweep calls off once PayPal would have let it lapse.
func TestLeavingPayPal(t *testing.T) {
	p := withPayPal(t)
	try, _ := p.pays(t, "INV-2026-0406")
	back := p.answers(t, try, devpaypal.AnswerCancel, "")
	if q := back.Query(); q.Get("paying") != try.Reference || q.Get("cancelled") != "1" ||
		q.Get("token") != try.ProviderPayment {
		t.Errorf("PayPal sent the payer back to %s", back)
	}

	// Looked at too soon, the try waits; later, it is asked after and waits
	// still, until PayPal would have let it lapse.
	if n, err := p.svc.Sweep(t.Context()); n != 0 || err != nil {
		t.Errorf("Sweep at once = %d, %v", n, err)
	}
	p.clock = p.clock.Add(11 * time.Minute)
	if n, err := p.svc.Sweep(t.Context()); n != 0 || err != nil {
		t.Errorf("Sweep after 11 minutes = %d, %v", n, err)
	}
	if got, _ := p.tryOf(t, try.Reference); got.Status != models.TryRequiresAction || !got.UpdatedAt.Equal(p.clock) {
		t.Errorf("after the sweep, the try is %+v", got)
	}
	p.clock = p.clock.Add(3 * time.Hour)
	if n, err := p.svc.Sweep(t.Context()); n != 1 || err != nil {
		t.Errorf("Sweep after three hours = %d, %v", n, err)
	}
	got, _ := p.tryOf(t, try.Reference)
	if got.Status != models.TryCanceled || got.FailureCode != "left" || got.PaymentID != nil {
		t.Errorf("given up, the try is %+v", got)
	}
	_, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
	if e, _ := p.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed); e.Message !=
		"The payment was called off. Nothing was charged." {
		t.Errorf("back after all = %v", e)
	}
}

// PayPal declining the payer's funding as the payment is captured declines
// it in PayPal's words, and nothing is charged; a payer who must act again
// is sent back to PayPal's page.
func TestPayPalDeclining(t *testing.T) {
	p := withPayPal(t)
	try, _ := p.pays(t, "INV-2026-0406")
	p.answers(t, try, devpaypal.AnswerDecline, "")
	_, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
	e, got := p.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentFailed)
	if e.Message != "PayPal declined the payment. Nothing was charged." || e.Details["code"] != "instrument_declined" ||
		got.Status != models.TryFailed || got.PayerEmail != devpaypal.DefaultPayer || p.receiptsQueued(t) != 0 {
		t.Errorf("declined: %v %v, the try %+v", e, e.Details, got)
	}

	try, _ = p.pays(t, "INV-2026-0406")
	p.answers(t, try, devpaypal.AnswerApprove, "action@harborpine.example")
	_, err = p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
	if e, _ := p.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction); e.Details["approve_url"] !=
		site+devpaypal.PagePath+try.ProviderPayment {
		t.Errorf("to act again: %v %v", e, e.Details)
	}
}

// A capture PayPal holds back waits, as a card the provider is still working
// on does: no payment, no receipt, until PayPal's event settles it. Completed,
// it is made, with its receipt; denied, the try fails, and nobody is told.
func TestPayPalPending(t *testing.T) {
	for _, tt := range []struct {
		kind     string
		status   string
		payment  bool
		receipts int
	}{
		{devpaypal.SimulateComplete, models.TrySucceeded, true, 1},
		{devpaypal.SimulateDeny, models.TryFailed, false, 0},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			p := withPayPal(t)
			try, _ := p.pays(t, "INV-2026-0406")
			p.answers(t, try, devpaypal.AnswerPending, "")
			out, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
			if err != nil || out.Payment != nil || out.Try.Status != models.TryProcessing || p.receiptsQueued(t) != 0 {
				t.Fatalf("pending, Returned = %+v, %v", out, err)
			}
			// Asked after again, it is pending still.
			out, err = p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
			if err != nil || out.Payment != nil || out.Try.Status != models.TryProcessing {
				t.Errorf("pending, Returned again = %+v, %v", out, err)
			}
			if err := p.pal.Simulate(t.Context(), try.ProviderPayment, tt.kind); err != nil {
				t.Fatal(err)
			}
			p.events(t)
			got, _ := p.tryOf(t, try.Reference)
			if got.Status != tt.status || (got.PaymentID != nil) != tt.payment ||
				p.receiptsQueued(t) != tt.receipts*len(p.harbor.SendTo) {
				t.Errorf("settled, the try is %+v, with %d receipts", got, p.receiptsQueued(t))
			}
		})
	}
}

// The sweep captures a payment its customer approved and never came back
// for, which lands with its receipt as if they had, and is found by them
// coming back after all; one still in its first minutes is left alone.
func TestSweepingApprovedPayPal(t *testing.T) {
	p := withPayPal(t)
	try, _ := p.pays(t, "INV-2026-0406")
	p.answers(t, try, devpaypal.AnswerApprove, "office@harborpine.example")
	if n, err := p.svc.Sweep(t.Context()); n != 0 || err != nil {
		t.Fatalf("Sweep at once = %d, %v", n, err)
	}
	p.clock = p.clock.Add(11 * time.Minute)
	if n, err := p.svc.Sweep(t.Context()); n != 1 || err != nil {
		t.Fatalf("Sweep = %d, %v", n, err)
	}
	got, _ := p.tryOf(t, try.Reference)
	if got.Status != models.TrySucceeded || got.PaymentID == nil || p.receiptsQueued(t) != len(p.harbor.SendTo) {
		t.Errorf("swept, the try is %+v", got)
	}
	out, err := p.svc.Returned(t.Context(), audit.Contact(p.harbor), p.harbor, try.Reference)
	if err != nil || out.Payment == nil || out.Payment.Payment.ID != *got.PaymentID {
		t.Errorf("back after the sweep, Returned = %+v, %v", out, err)
	}
	if trail := p.trailOf(t, payments.ActionPaidOnline); len(trail) != 1 || trail[0].ActorKind != models.ActorCustomer {
		t.Errorf("the trail says %+v", trail)
	}
}

// The sweep waits for PayPal when it cannot be reached, asking again once its
// answer is not coming any more, and while it takes no payments here; and has
// nothing to do on a server without PayPal.
func TestSweepingWithoutPayPal(t *testing.T) {
	p := withPayPal(t)
	try, _ := p.pays(t, "INV-2026-0406")
	p.clock = p.clock.Add(time.Hour)
	gone := provider.NewSwitch(devpaypal.Name, nil)
	if n, err := p.service(t, p.cards, gone, payPage).Sweep(t.Context()); n != 0 || err != nil {
		t.Errorf("Sweep with PayPal taking nothing = %d, %v", n, err)
	}
	if got, _ := p.tryOf(t, try.Reference); got.Status != models.TryRequiresAction {
		t.Errorf("the try is %+v", got)
	}
	if n, err := p.meanwhile(t, palMeanwhile{never: provider.ErrUnavailable}).Sweep(t.Context()); n != 0 || err != nil {
		t.Errorf("Sweep with PayPal out of reach = %d, %v", n, err)
	}
	if got, _ := p.tryOf(t, try.Reference); got.Status != models.TryStarted {
		t.Errorf("not answered for, the try is %+v", got)
	}
	p.clock = p.clock.Add(76 * time.Second)
	if n, err := p.svc.Sweep(t.Context()); n != 0 || err != nil {
		t.Errorf("Sweep once PayPal is back = %d, %v", n, err)
	}
	if got, _ := p.tryOf(t, try.Reference); got.Status != models.TryRequiresAction {
		t.Errorf("answered for, the try is %+v", got)
	}
	if n, err := p.service(t, p.cards, nil, payPage).Sweep(t.Context()); n != 0 || err != nil {
		t.Errorf("Sweep without PayPal = %d, %v", n, err)
	}
}

// PayPal is offered for paying, between a card and a bank account, with its
// fee, while it takes payments and Settings › Payments offers it for the
// currency owed, and an invoice sent now names it so; never for saving; and
// cards still pay through their own provider beside it.
func TestWhenPayPalIsOffered(t *testing.T) {
	p := withPayPal(t)
	to, err := p.svc.ToPay(t.Context(), p.harbor, true)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(to.Methods, []string{models.MethodCard, models.MethodPayPal, models.MethodBankAccount}) ||
		to.PayPalFeePercent != 3.5 || to.PayPalFeeFixed != 0 || to.FeePercent != 3 {
		t.Errorf("ToPay = %+v", to)
	}
	inv := p.reread(t, p.invoice(t, p.harbor, "INV-2026-0440", 9900, "2027-01-20"))
	if got := p.svc.ToPayInvoice(inv, p.harbor); !slices.Contains(got.Methods, models.MethodPayPal) {
		t.Errorf("ToPayInvoice = %+v", got)
	}
	if paying := p.svc.Paying("USD"); paying == nil || !slices.Contains(paying.Methods, models.MethodPayPal) ||
		paying.PayPalFeeRate != 3500 {
		t.Errorf("Paying = %+v", paying)
	}
	if saving, err := p.svc.Saving(t.Context(), p.harbor); err != nil || slices.Contains(saving.Offer.Methods, models.MethodPayPal) {
		t.Errorf("Saving = %+v, %v", saving, err)
	}
	payByCard(t, p.svc, p.harbor, "INV-2026-0440")

	p.rules.v.Payments.PayPalFee = false
	if to, _ := p.svc.ToPay(t.Context(), p.harbor, true); to.PayPalFeePercent != 0 || !slices.Contains(to.Methods, models.MethodPayPal) {
		t.Errorf("with no fee, ToPay = %+v", to)
	}
	p.rules.v.Payments.OfferPayPal = false
	if to, _ := p.svc.ToPay(t.Context(), p.harbor, true); slices.Contains(to.Methods, models.MethodPayPal) {
		t.Errorf("not offered, ToPay = %+v", to)
	}
	p.rules.v.Payments.OfferPayPal = true
	gone := p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, nil), payPage)
	if to, _ := gone.ToPay(t.Context(), p.harbor, true); slices.Contains(to.Methods, models.MethodPayPal) {
		t.Errorf("PayPal taking nothing, ToPay = %+v", to)
	}
	_, err = gone.Start(t.Context(), p.harbor, payments.Choice{Invoices: []string{"INV-2026-0406"}, Method: models.MethodPayPal})
	if e, ok := apierr.As(err); !ok || e.Status != http.StatusServiceUnavailable {
		t.Errorf("paying with PayPal taking nothing: %v", err)
	}

	forints := p.customer(t, "Kertész Fogászat", "HUF")
	p.invoice(t, forints, "INV-2026-0441", 990000, "2027-01-20")
	if to, _ := p.svc.ToPay(t.Context(), forints, true); slices.Contains(to.Methods, models.MethodPayPal) {
		t.Errorf("in forints, ToPay = %+v", to)
	}
	_, err = p.svc.Start(t.Context(), forints, payments.Choice{Invoices: []string{"INV-2026-0441"}, Method: models.MethodPayPal})
	if e, field := refusal(t, err); field != "method" || e.Message != "PayPal can't pay invoices in HUF." {
		t.Errorf("paying forints with PayPal: %v", err)
	}
}

// A return finds only the customer's own try, and from an invoice's link
// only a try that paid that invoice alone; a server with no page for PayPal
// to send the customer back to takes no PayPal payment.
func TestComingBackFromPayPal(t *testing.T) {
	p := withPayPal(t)
	try, _ := p.pays(t, "INV-2026-0406")
	p.answers(t, try, devpaypal.AnswerApprove, "")
	other := p.customer(t, "Wildflower Florist", "USD")
	if _, err := p.svc.Returned(t.Context(), audit.Contact(other), other, try.Reference); !isNotFound(err) {
		t.Errorf("another customer's return: %v", err)
	}
	later := p.reread(t, p.invoice(t, p.harbor, "INV-2026-0440", 9900, "2027-01-20"))
	if _, err := p.svc.ReturnedFor(t.Context(), audit.Contact(p.harbor), p.harbor, later.ID, try.Reference); !isNotFound(err) {
		t.Errorf("another invoice's link: %v", err)
	}
	var sooner models.Invoice
	if err := p.db.Where("number = ?", "INV-2026-0406").Take(&sooner).Error; err != nil {
		t.Fatal(err)
	}
	out, err := p.svc.ReturnedFor(t.Context(), audit.Contact(p.harbor), p.harbor, sooner.ID, try.Reference)
	if err != nil || out.Payment == nil {
		t.Errorf("its own invoice's link: %+v, %v", out, err)
	}
	p.invoice(t, p.harbor, "INV-2026-0442", 9900, "2027-01-20")
	both, _ := p.pays(t, "INV-2026-0440", "INV-2026-0442")
	if _, err := p.svc.ReturnedFor(t.Context(), audit.Contact(p.harbor), p.harbor, later.ID, both.Reference); !isNotFound(err) {
		t.Errorf("a link's return of a try that paid another invoice too: %v", err)
	}

	nowhere := p.service(t, p.cards, provider.NewSwitch(devpaypal.Name, p.pal), "")
	_, err = nowhere.PayOnline(t.Context(), audit.Contact(p.harbor), p.harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0440"}, Method: models.MethodPayPal},
	})
	if e, ok := apierr.As(err); !ok || e.Status != http.StatusServiceUnavailable {
		t.Errorf("with nowhere to come back to: %v", err)
	}
	// From a link, PayPal sends the payer back to the link's page.
	_, err = nowhere.PayOnline(t.Context(), audit.Contact(p.harbor), p.harbor, payments.OnlineChoice{
		Choice:   payments.Choice{Invoices: []string{"INV-2026-0440"}, Method: models.MethodPayPal},
		ReturnTo: site + "/i/abc",
	})
	e, waiting := p.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	back := p.answers(t, waiting, devpaypal.AnswerCancel, "")
	if !strings.HasPrefix(back.String(), site+"/i/abc?") || back.Query().Get("paying") != waiting.Reference {
		t.Errorf("from a link, %v sent back to %s", e, back)
	}
}

// isNotFound reports whether err is a 404.
func isNotFound(err error) bool {
	e, ok := apierr.As(err)
	return ok && e.Status == http.StatusNotFound
}

// errBroken is the database failing, where a test says.
var errBroken = errors.New("the database is gone")

// breaks has the database fail each op ("query", "update" or "create") of
// table from now on, and close hit the first time it does.
func (w *world) breaks(t *testing.T, op, table string) chan struct{} {
	t.Helper()
	hit := make(chan struct{})
	var once sync.Once
	fail := func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			once.Do(func() { close(hit) })
			_ = tx.AddError(errBroken)
		}
	}
	name := "test:break " + op + " " + table
	var err error
	switch op {
	case "query":
		err = w.db.Callback().Query().Before("gorm:query").Register(name, fail)
		t.Cleanup(func() { _ = w.db.Callback().Query().Remove(name) })
	case "update":
		err = w.db.Callback().Update().Before("gorm:update").Register(name, fail)
		t.Cleanup(func() { _ = w.db.Callback().Update().Remove(name) })
	default:
		err = w.db.Callback().Create().Before("gorm:create").Register(name, fail)
		t.Cleanup(func() { _ = w.db.Callback().Create().Remove(name) })
	}
	if err != nil {
		t.Fatal(err)
	}
	return hit
}

// The sweep stops at the database failing, and says so, whatever it was
// doing; the worker that runs it goes on.
func TestSweepingFails(t *testing.T) {
	for _, tt := range []struct {
		name, op, table string
		answer          string
		later           time.Duration
	}{
		{"finding the tries", "query", "payment_tries", devpaypal.AnswerApprove, 11 * time.Minute},
		{"finding the customer", "query", "customers", devpaypal.AnswerApprove, 11 * time.Minute},
		{"making the payment", "create", "payments", devpaypal.AnswerApprove, 11 * time.Minute},
		{"calling one off", "update", "payment_tries", devpaypal.AnswerCancel, 4 * time.Hour},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := withPayPal(t)
			try, _ := p.pays(t, "INV-2026-0406")
			p.answers(t, try, tt.answer, "")
			p.clock = p.clock.Add(tt.later)
			p.breaks(t, tt.op, tt.table)
			if n, err := p.svc.Sweep(t.Context()); n != 0 || !errors.Is(err, errBroken) {
				t.Errorf("Sweep = %d, %v", n, err)
			}
		})
	}
	p := withPayPal(t)
	hit := p.breaks(t, "query", "payment_tries")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { p.svc.RunEvents(ctx); close(done) }()
	<-hit
	cancel()
	<-done
}
