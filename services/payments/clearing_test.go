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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// The stand-in's test bank, numbered as Stripe's is: its routing number, and
// the account whose payments clear.
const (
	bankRouting   = "110000000"
	accountClears = "000123456789"
)

// byBank writes down a try at paying amount of invs from c's bank account,
// shared out among them in the order given, each up to what can be paid of
// it, and asks the stand-in of prov for it, from account: what Start and
// PayOnline do once bank accounts are offered, which until then they refuse.
// The customer pays from an invoice's emailed link. It is the try, and what
// the stand-in answered, before either is landed.
func (w *world) byBank(t *testing.T, prov online, c models.Customer, amount int64, invs ...models.Invoice,
) (models.PaymentTry, provider.Result) {
	t.Helper()
	try := models.PaymentTry{
		Reference: utils.NewToken(), CustomerID: c.ID, Status: models.TryStarted, Method: models.MethodBankAccount,
		Amount: amount, Currency: "USD", Provider: prov.name, CreatedAt: w.clock, UpdatedAt: w.clock,
		Through: models.TryThroughLink,
	}
	if err := w.db.Create(&try).Error; err != nil {
		t.Fatal(err)
	}
	left := amount
	for _, inv := range invs {
		share := min(left, inv.Payable())
		if err := w.db.Create(&models.PaymentTryInvoice{TryID: try.ID, InvoiceID: inv.ID, Amount: share}).Error; err != nil {
			t.Fatal(err)
		}
		left -= share
	}
	res, err := prov.Pay(t.Context(), provider.Request{
		Reference: try.Reference, Amount: amount, Currency: "USD", Description: "Invoices",
		Method: provider.MethodBankAccount, ConfirmationToken: devpay.BankToken(bankRouting, accountClears),
	})
	if err != nil || res.Status != provider.Processing {
		t.Fatalf("the stand-in answered %+v, %v", res, err)
	}
	return try, res
}

// landing is a way a bank payment the provider has started is landed: by the
// customer's page, once it has heard back, or by the provider's event.
type landing struct {
	name string
	land func(t *testing.T, w *world, prov online, box *outbox, svc *payments.Service, c models.Customer,
		try models.PaymentTry, res provider.Result)
}

// landings are both ways a bank payment the provider has started is landed.
var landings = []landing{
	{"as its page heard back", func(t *testing.T, w *world, prov online, box *outbox, svc *payments.Service,
		c models.Customer, try models.PaymentTry, res provider.Result,
	) {
		t.Helper()
		if err := w.db.Model(&try).Update("provider_payment", res.ID).Error; err != nil {
			t.Fatal(err)
		}
		out, err := svc.Returned(t.Context(), audit.Contact(c), c, try.Reference)
		if err != nil || out.Payment == nil || out.Payment.Payment.Status != models.PaymentPending ||
			out.Try.Status != models.TryProcessing {
			t.Fatalf("Returned = %+v, %v", out, err)
		}
	}},
	{"by its event", func(t *testing.T, w *world, prov online, box *outbox, svc *payments.Service,
		c models.Customer, try models.PaymentTry, res provider.Result,
	) {
		t.Helper()
		box.takeIn(t, prov, svc, "payment_intent.processing")
		apply(t, svc, 1)
	}},
}

// A bank payment the bank has started is a payment at once: numbered, pending
// until the bank confirms it, dated the day it started, from the bank and
// account the provider names, and carrying no fee. What it brings each
// invoice is held there as clearing, which leaves the invoice due and owing
// all it did, but asks nothing more of it. The trail says who started it and
// the day it should clear, four business days on; no receipt goes until it
// clears. However it lands, and however often, it is made once.
func TestABankPaymentStarts(t *testing.T) {
	for _, tt := range landings {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, later := harborOwes(t, w)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			try, res := w.byBank(t, prov, harbor, 233730+195750, sooner, later)
			tt.land(t, w, prov, box, svc, harbor, try, res)

			made := w.made(t)
			if len(made) != 1 {
				t.Fatalf("made %+v", made)
			}
			p := made[0]
			if p.Number != "PAY-2026-0001" || p.Status != models.PaymentPending || p.Method != models.MethodBankAccount ||
				p.Amount != 233730+195750 || p.Fee != 0 || p.FeeRate != 0 || p.Currency != "USD" ||
				p.ReceivedOn != "2026-12-08" || p.ClearedOn != "" || p.BankName != "TEST BANK" || p.Last4 != "6789" ||
				p.CardBrand != "" || p.Provider != devpay.Name || p.ProviderPayment != res.ID || p.RecordedBy != "" {
				t.Errorf("made %+v", p)
			}
			for _, inv := range []models.Invoice{sooner, later} {
				got := w.reread(t, inv)
				if got.Status != models.InvoiceDue || got.AmountPaid != 0 || got.AmountClearing != inv.Total ||
					got.Balance() != inv.Total || got.Payable() != 0 || got.PaidOn != "" || !got.UpdatedAt.Equal(now) {
					t.Errorf("%s is %s, paid %d, clearing %d", *inv.Number, got.Status, got.AmountPaid, got.AmountClearing)
				}
			}
			kept, shares := w.tryOf(t, try.Reference)
			if kept.Status != models.TryProcessing || kept.PaymentID == nil || *kept.PaymentID != p.ID ||
				kept.ProviderPayment != res.ID || !kept.Settled() || len(shares) != 2 {
				t.Errorf("the try is %+v", kept)
			}
			trail := w.trailOf(t, payments.ActionBankStarted)
			if len(trail) != 1 || trail[0].ActorKind != models.ActorCustomer || trail[0].ActorName != audit.Contact(harbor).Name ||
				trail[0].SubjectKind != models.SubjectPayment || trail[0].SubjectID == nil || *trail[0].SubjectID != p.ID {
				t.Fatalf("the trail says %+v", trail)
			}
			want := map[string]any{
				"number": "PAY-2026-0001", "customer": "Harbor Pine Dental", "amount": float64(233730 + 195750),
				"currency": "USD", "method": "bank_account", "bank": "TEST BANK", "last4": "6789",
				"clears_on": "2026-12-14", "through": models.TryThroughLink,
				"invoices": []any{
					map[string]any{"number": "INV-2026-0406", "amount": float64(233730)},
					map[string]any{"number": "INV-2026-0435", "amount": float64(195750)},
				},
			}
			if got := detailsOf(t, trail[0]); !reflect.DeepEqual(got, want) {
				t.Errorf("the trail says\n%v\nwant\n%v", got, want)
			}
			if len(w.trailOf(t, payments.ActionPaidOnline)) != 0 {
				t.Errorf("paid online %d times", len(w.trailOf(t, payments.ActionPaidOnline)))
			}
			// Each address the invoices go to is told it started, and when it
			// should clear; its receipt waits for that.
			mails := w.outbox(t)
			if len(mails) != len(harbor.SendTo) {
				t.Fatalf("%d emails, want one for each of %q", len(mails), harbor.SendTo)
			}
			for i, m := range mails {
				if m.Template != "bank_started" || m.ToAddress != harbor.SendTo[i] || m.CustomerID == nil ||
					*m.CustomerID != harbor.ID || m.DocumentKind != models.LinkReceipt || m.DocumentID == nil ||
					*m.DocumentID != p.ID || m.AttachPDF {
					t.Errorf("email %d is %+v", i, m.Email)
				}
				want := map[string]any{
					"customer": "Harbor Pine Dental", "first": "", "payment": "PAY-2026-0001", "amount": "$4,294.80",
					"started": "Dec 8, 2026", "clears": "Dec 14, 2026", "clears_long": "Monday, December 14",
					"method": "TEST BANK ••6789", "numbers": []any{"INV-2026-0406", "INV-2026-0435"}, "several": true,
					"invoice": "INV-2026-0406, INV-2026-0435",
				}
				if !reflect.DeepEqual(m.Params, want) {
					t.Errorf("email %d says\n%v\nwant\n%v", i, m.Params, want)
				}
			}

			// Asked again, the page is answered the payment the try is.
			if err := w.db.Model(&try).Update("provider_payment", res.ID).Error; err != nil {
				t.Fatal(err)
			}
			again, err := svc.Returned(t.Context(), audit.Contact(harbor), harbor, try.Reference)
			if err != nil || again.Payment == nil || again.Payment.Payment.ID != p.ID || len(again.Payment.Paid) != 2 {
				t.Fatalf("asked again: %+v, %v", again, err)
			}
			if made := w.made(t); len(made) != 1 || len(w.trailOf(t, payments.ActionBankStarted)) != 1 ||
				len(w.outbox(t)) != len(mails) {
				t.Errorf("made %d payments, the trail says it started %d times, with %d emails", len(made),
					len(w.trailOf(t, payments.ActionBankStarted)), len(w.outbox(t)))
			}
		})
	}
}

// The event of a bank payment the bank has started says whose it is, its
// money, and the bank and account it comes from.
func TestTheEventOfABankPaymentStarted(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try, _ := w.byBank(t, prov, harbor, 233730, sooner)
	box.takeIn(t, prov, svc, "payment_intent.processing")
	apply(t, svc, 1)
	p := w.made(t)[0]
	e := w.eventOf(t, "payment_intent.processing")
	if e.Status != models.EventProcessed || e.TryID == nil || *e.TryID != try.ID || e.PaymentID == nil ||
		*e.PaymentID != p.ID || e.CustomerID == nil || *e.CustomerID != harbor.ID || e.Amount != 233730 ||
		e.Currency != "USD" || e.BankName != "TEST BANK" || e.Last4 != "6789" || e.CardBrand != "" {
		t.Errorf("the event came to %+v", e)
	}
}

// What a bank payment would bring an invoice that was paid some other way
// before it started is held on none: it stays on the payment, unapplied, for
// staff to give back, and the trail says so.
func TestABankPaymentStartedForWhatWasPaidMeanwhile(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try, res := w.byBank(t, prov, harbor, 233730+195750, sooner, later)
	w.record(t, check(harbor, sooner, sooner.Total))
	landings[1].land(t, w, prov, box, svc, harbor, try, res)

	p := w.made(t)[1]
	if p.Status != models.PaymentPending || p.Amount != 233730+195750 {
		t.Fatalf("made %+v", p)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoicePaid || got.AmountClearing != 0 {
		t.Errorf("the sooner is %s, clearing %d", got.Status, got.AmountClearing)
	}
	if got := w.reread(t, later); got.AmountClearing != 195750 || got.Payable() != 0 {
		t.Errorf("the later is clearing %d", got.AmountClearing)
	}
	details := detailsOf(t, w.trailOf(t, payments.ActionBankStarted)[0])
	if details["unapplied"] != float64(233730) || len(details["invoices"].([]any)) != 1 {
		t.Errorf("the trail says %v", details)
	}
}

// What a bank payment still clearing brings an invoice is not asked for
// again, anywhere it could be paid: the Pay page and the invoice's link leave
// out an invoice it brings all of, and ask only what is left of one it brings
// part of; a try at paying more is refused; and staff can record no more of it
// by hand than is left.
func TestWhatIsClearingIsNotAskedForAgain(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try, res := w.byBank(t, prov, harbor, 233730, sooner)
	landings[1].land(t, w, prov, box, svc, harbor, try, res)
	part, partRes := w.byBank(t, prov, harbor, 100000, later)
	landings[0].land(t, w, prov, box, svc, harbor, part, partRes)
	sooner, later = w.reread(t, sooner), w.reread(t, later)

	pay, err := svc.ToPay(t.Context(), harbor, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []payments.Owing{{
		Number: "INV-2026-0435", Title: later.Title, DueOn: "2027-01-02", Owed: 95750,
		Methods: []string{models.MethodCard, models.MethodBankAccount}, Parts: true,
	}}
	if !reflect.DeepEqual(pay.Invoices, want) || pay.Owed != 95750 {
		t.Errorf("the Pay page offers %+v, %d", pay.Invoices, pay.Owed)
	}
	if got := svc.ToPayInvoice(sooner, harbor); len(got.Invoices) != 0 || got.Owed != 0 {
		t.Errorf("the sooner's link offers %+v", got.Invoices)
	}
	if got := svc.ToPayInvoice(later, harbor); len(got.Invoices) != 1 || got.Owed != 95750 {
		t.Errorf("the later's link offers %+v", got.Invoices)
	}
	open, err := svc.Open(t.Context(), harbor.Slug)
	if err != nil || len(open.Invoices) != 1 || *open.Invoices[0].Number != "INV-2026-0435" {
		t.Errorf("Record offers %+v, %v", open, err)
	}

	for _, tt := range []struct {
		name string
		pay  func() error
		says string
	}{
		{"paying one it brings all of", func() error {
			_, err := svc.Start(t.Context(), harbor, payments.Choice{
				Invoices: []string{"INV-2026-0406", "INV-2026-0435"}, Method: models.MethodCard,
			})
			return err
		}, "A bank payment is clearing for all INV-2026-0406 owes, so nothing more is due on it."},
		{"paying more than is left of one", func() error {
			_, err := svc.Start(t.Context(), harbor, payments.Choice{
				Invoices: []string{"INV-2026-0435"}, Amount: 195750, Method: models.MethodCard,
			})
			return err
		}, "That is more than the $957.50 owed."},
		{"recording more than is left of one", func() error {
			_, err := svc.Record(t.Context(), sam, check(harbor, later, 95751))
			return err
		}, "INV-2026-0435 is owed $1,957.50, and a bank payment of $1,000.00 towards it is clearing, so no more " +
			"than $957.50 can go to it."},
		{"recording any of one it brings all of", func() error {
			_, err := svc.Record(t.Context(), sam, check(harbor, sooner, 100))
			return err
		}, "INV-2026-0406 is owed $2,337.30, and a bank payment of $2,337.30 towards it is clearing, so no more " +
			"than $0.00 can go to it."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			e, field := refusal(t, tt.pay())
			if e.Code != apierr.CodeValidation || field == "" || e.Message != tt.says {
				t.Errorf("got %s on %q: %q; want %q", e.Code, field, e.Message, tt.says)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}

	// What is left of the later is paid by card as any invoice is.
	out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0435"}, Method: models.MethodCard}, Token: card(cardPays),
	})
	if err != nil || out.Payment.Payment.Amount != 95750 {
		t.Fatalf("PayOnline = %+v, %v", out, err)
	}
	if got := w.reread(t, later); got.Status != models.InvoiceDue || got.AmountPaid != 95750 ||
		got.AmountClearing != 100000 || got.Payable() != 0 {
		t.Errorf("the later is %s, paid %d, clearing %d", got.Status, got.AmountPaid, got.AmountClearing)
	}
	// Its receipt says what is left to pay of the later, which is the bank
	// payment still clearing: that has paid nothing yet.
	if _, err := svc.Receipt(t.Context(), out.Payment.Payment.Number); err != nil {
		t.Fatal(err)
	}
	drawn := w.paper.drawn[len(w.paper.drawn)-1]
	if len(drawn.Lines) != 1 || drawn.Lines[0].Paid != 95750 || drawn.Lines[0].Left != 100000 {
		t.Errorf("the receipt says %+v", drawn.Lines)
	}
}

// A card try started before a bank payment brought all of an invoice, and
// landed after, pays the invoice nothing: what it was for of it stays on the
// payment, unapplied, as money that was paid some other way meanwhile does.
func TestACardTryLandedOnceABankPaymentStarted(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	by := audit.Contact(harbor)
	_, err := svc.PayOnline(t.Context(), by, harbor, both(cardApproves, 0))
	e, card := w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
	bank, res := w.byBank(t, prov, harbor, 233730, sooner)
	landings[0].land(t, w, prov, box, svc, harbor, bank, res)
	if err := prov.Authenticate(t.Context(), e.Details["client_secret"].(string), true); err != nil {
		t.Fatal(err)
	}
	out, err := svc.Returned(t.Context(), by, harbor, card.Reference)
	if err != nil {
		t.Fatal(err)
	}
	if paid := out.Payment.Paid; len(paid) != 1 || *paid[0].Invoice.Number != "INV-2026-0435" || paid[0].Amount != 195750 {
		t.Errorf("the card paid %+v", paid)
	}
	if got := w.reread(t, sooner); got.AmountPaid != 0 || got.AmountClearing != 233730 {
		t.Errorf("the sooner is paid %d, clearing %d", got.AmountPaid, got.AmountClearing)
	}
	if got := w.reread(t, later); got.Status != models.InvoicePaid {
		t.Errorf("the later is %s", got.Status)
	}
	if details := detailsOf(t, w.trailOf(t, payments.ActionPaidOnline)[0]); details["unapplied"] != float64(233730) {
		t.Errorf("the trail says %v", details)
	}
}

// The day a bank payment should clear is four business days after it
// started, and only a bank payment still clearing has one.
func TestWhenABankPaymentShouldClear(t *testing.T) {
	for _, tt := range []struct {
		name           string
		method, status string
		started, want  string
	}{
		{"started on a Tuesday", models.MethodBankAccount, models.PaymentPending, "2026-12-08", "2026-12-14"},
		{"started on a Friday", models.MethodBankAccount, models.PaymentPending, "2026-12-04", "2026-12-10"},
		{"cleared", models.MethodBankAccount, models.PaymentSucceeded, "2026-12-08", ""},
		{"returned", models.MethodBankAccount, models.PaymentFailed, "2026-12-08", ""},
		{"a card", models.MethodCard, models.PaymentSucceeded, "2026-12-08", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := models.Payment{Method: tt.method, Status: tt.status, ReceivedOn: tt.started}
			if got := payments.ClearsOn(p); got != tt.want {
				t.Errorf("ClearsOn = %q, want %q", got, tt.want)
			}
		})
	}
}

// Each statement a bank payment's start sends, failed in turn, is an error
// that says what was being done, never the client's fault, and starts
// nothing: no payment, number, share, clearing, trail or email is made, and
// the try is left as it was, to be landed again.
func TestEveryStatementABankPaymentsStartSendsThatFails(t *testing.T) {
	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the payment", testsupport.Fault{Op: testsupport.Create, Table: "payments"}, "record the payment"},
		{"what it brings", testsupport.Fault{Op: testsupport.Create, Table: "payment_allocations"},
			"record what the payment brings"},
		{"what is clearing", testsupport.Fault{Op: testsupport.Update, Table: "invoices"},
			"hold what is clearing on INV-2026-0406"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record payments.bank_started"},
		{"the invoices' titles", testsupport.Fault{Op: testsupport.Query, Table: "invoice_lines"},
			"find what the invoices were for"},
		{"the customer's people", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			"read the customers' people"},
		{"the email", testsupport.Fault{Op: testsupport.Create, Table: "emails"}, "queue the bank_started email"},
		{"what came of the try", testsupport.Fault{Op: testsupport.Update, Table: "payment_tries"},
			"keep what came of try"},
		{"reading back the payment", testsupport.Fault{Op: testsupport.Query, Table: "payments"},
			"read back the payment"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, _ := harborOwes(t, w)
			// Untitled, the invoice is named by its first line, which is read.
			if err := w.db.Model(&sooner).Update("title", "").Error; err != nil {
				t.Fatal(err)
			}
			prov := stand()
			svc := paying(t, w, prov)
			try, res := w.byBank(t, prov, harbor, 233730, sooner)
			if err := w.db.Model(&try).Update("provider_payment", res.ID).Error; err != nil {
				t.Fatal(err)
			}
			before := w.snapshot(t)

			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := svc.Returned(t.Context(), audit.Contact(harbor), harbor, try.Reference)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("a failed statement left something changed:\nbefore %+v\nafter  %+v", before, after)
			}
		})
	}
}

// clearedAt is the moment the tests' bank payments clear, or come back: the
// Monday after they started, 10:00 AM where the business is.
var clearedAt = time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)

// started is a bank payment from c's account for amount of invs, which the
// provider has started, landed by its event: the try, and what the stand-in
// answered for it.
func (w *world) started(t *testing.T, prov online, box *outbox, svc *payments.Service, c models.Customer,
	amount int64, invs ...models.Invoice,
) (models.PaymentTry, provider.Result) {
	t.Helper()
	try, res := w.byBank(t, prov, c, amount, invs...)
	landings[1].land(t, w, prov, box, svc, c, try, res)
	return try, res
}

// answer has the stand-in of prov clear bank payment res, or have its bank
// return it, as kind says, at clearedAt, and takes in the event it sends,
// which waits to be applied.
func (w *world) answer(t *testing.T, prov online, box *outbox, svc *payments.Service, res provider.Result,
	kind string,
) {
	t.Helper()
	w.clock = clearedAt
	if err := prov.Provider.Simulate(t.Context(), devpay.Simulation{Kind: kind, PaymentID: res.ID}); err != nil {
		t.Fatal(err)
	}
	typ := "payment_intent.succeeded"
	if kind == devpay.SimulateReturn {
		typ = "payment_intent.payment_failed"
	}
	box.takeIn(t, prov, svc, typ)
}

// toldAgain tells svc of the payment res again, by an event of its own, and
// has it applied: what a provider sends twice, or late.
func (w *world) toldAgain(t *testing.T, prov online, svc *payments.Service, res provider.Result, id string) {
	t.Helper()
	tell(t, w, prov, provider.Event{ID: id, Type: "payment_intent.succeeded", Kind: provider.EventPayment, PaymentID: res.ID})
	apply(t, svc, 1)
}

// templatesOf is the template of each of mails, in order.
func templatesOf(mails []models.Email) []string {
	out := []string{}
	for _, m := range mails {
		out = append(out, m.Template)
	}
	return out
}

// A bank payment the bank confirms clears on the day the provider says so:
// the payment succeeds, keeping its number and the day it started, and is
// dated the day it cleared; what it brought each invoice moves from clearing
// to paid, and an invoice it leaves owing nothing is paid on that day; the
// receipt goes to every address the invoices go to, saying it cleared that
// day; and the trail says it cleared, in the provider's name. The try
// succeeds. The provider's word that it started, come late, changes nothing,
// and nor does its word that it cleared, told again, or the page asking after
// it, which says whom the receipt went to apart from whom the email that it
// started went to.
func TestABankPaymentClears(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try, res := w.byBank(t, prov, harbor, 233730+100000, sooner, later)
	landings[0].land(t, w, prov, box, svc, harbor, try, res)
	before := w.snapshot(t)
	box.takeIn(t, prov, svc, "payment_intent.processing")
	apply(t, svc, 1)
	if after := w.snapshot(t); after != before {
		t.Errorf("the provider's word that it started changed what was there:\nbefore %s\nafter  %s", before, after)
	}
	mailed := len(w.outbox(t))

	w.answer(t, prov, box, svc, res, devpay.SimulateClear)
	apply(t, svc, 1)

	made := w.made(t)
	if len(made) != 1 {
		t.Fatalf("made %+v", made)
	}
	p := made[0]
	if p.Number != "PAY-2026-0001" || p.Status != models.PaymentSucceeded || p.Amount != 333730 || p.Fee != 0 ||
		p.ReceivedOn != "2026-12-08" || p.ClearedOn != "2026-12-14" || p.ClearedAt == nil ||
		!p.ClearedAt.Equal(clearedAt) || !p.UpdatedAt.Equal(clearedAt) || payments.ClearsOn(p) != "" {
		t.Errorf("made %+v", p)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoicePaid || got.AmountPaid != 233730 ||
		got.AmountClearing != 0 || got.PaidOn != "2026-12-14" || !got.UpdatedAt.Equal(clearedAt) {
		t.Errorf("the sooner is %s on %q, paid %d, clearing %d", got.Status, got.PaidOn, got.AmountPaid, got.AmountClearing)
	}
	if got := w.reread(t, later); got.Status != models.InvoiceDue || got.AmountPaid != 100000 ||
		got.AmountClearing != 0 || got.Payable() != 95750 || got.PaidOn != "" {
		t.Errorf("the later is %s, paid %d, clearing %d", got.Status, got.AmountPaid, got.AmountClearing)
	}
	kept, _ := w.tryOf(t, try.Reference)
	if kept.Status != models.TrySucceeded || kept.PaymentID == nil || *kept.PaymentID != p.ID ||
		!kept.UpdatedAt.Equal(clearedAt) {
		t.Errorf("the try is %+v", kept)
	}
	trail := w.trailOf(t, payments.ActionCleared)
	if len(trail) != 1 || trail[0].ActorKind != models.ActorSystem || trail[0].ActorName != "Stripe stand-in" ||
		trail[0].SubjectKind != models.SubjectPayment || trail[0].SubjectID == nil || *trail[0].SubjectID != p.ID ||
		!trail[0].OccurredAt.Equal(clearedAt) {
		t.Fatalf("the trail says %+v", trail)
	}
	want := map[string]any{
		"number": "PAY-2026-0001", "customer": "Harbor Pine Dental", "amount": float64(333730), "currency": "USD",
		"method": "bank_account", "bank": "TEST BANK", "last4": "6789", "started_on": "2026-12-08",
		"cleared_on": "2026-12-14",
		"invoices": []any{
			map[string]any{"number": "INV-2026-0406", "amount": float64(233730), "paid": true},
			map[string]any{"number": "INV-2026-0435", "amount": float64(100000), "paid": false},
		},
	}
	if got := detailsOf(t, trail[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("the trail says\n%v\nwant\n%v", got, want)
	}
	// The receipt goes now, to each address, dated the day it cleared.
	mails := w.outbox(t)[mailed:]
	opens := w.linksOf(t, p.ID)
	if len(mails) != len(harbor.SendTo) || len(opens) != len(harbor.SendTo) {
		t.Fatalf("%d emails and %d links, want one of each for each of %q", len(mails), len(opens), harbor.SendTo)
	}
	for i, m := range mails {
		if m.Template != "receipt" || m.ToAddress != harbor.SendTo[i] || m.DocumentKind != models.LinkReceipt ||
			m.DocumentID == nil || *m.DocumentID != p.ID {
			t.Errorf("email %d is %+v", i, m.Email)
		}
		want := map[string]any{
			"customer": "Harbor Pine Dental", "first": "", "receipt": "RCT-2026-0001", "amount": "$3,337.30",
			"paid": "Dec 8, 2026", "cleared": "Dec 14", "method": "TEST BANK ••6789",
			"numbers": []any{"INV-2026-0406", "INV-2026-0435"},
			"several": true, "invoice": "INV-2026-0406, INV-2026-0435", "left": "$957.50",
			"link": w.links.URL(opens[i]),
		}
		if !reflect.DeepEqual(m.Params, want) {
			t.Errorf("email %d says\n%v\nwant\n%v", i, m.Params, want)
		}
	}

	// Told again, or asked after, it is what it became.
	before = w.snapshot(t)
	w.toldAgain(t, prov, svc, res, "evt_dev_again")
	out, err := svc.Returned(t.Context(), audit.Contact(harbor), harbor, try.Reference)
	if err != nil || out.Payment == nil || out.Payment.Payment.ID != p.ID ||
		out.Payment.Payment.Status != models.PaymentSucceeded || out.Try.Status != models.TrySucceeded {
		t.Fatalf("asked after it: %+v, %v", out, err)
	}
	// Whom its receipt went to is said apart from whom the email that it
	// started went to, which carried none of it.
	receipts := slices.Repeat([]string{"receipt"}, len(harbor.SendTo))
	if got := templatesOf(out.Payment.Emails); !slices.Equal(got, receipts) {
		t.Errorf("the receipt went in %q, want %q", got, receipts)
	}
	started := slices.Repeat([]string{"bank_started"}, len(harbor.SendTo))
	if got := templatesOf(out.Payment.Told); !slices.Equal(got, started) {
		t.Errorf("told of it in %q, want %q", got, started)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("told again, it changed:\nbefore %s\nafter  %s", before, after)
	}
}

// The page after paying shows a bank payment while it clears, naming nobody
// its receipt went to, as none has gone, and once it has cleared, naming
// them; one the bank returned paid nothing, and is not found, as a declined
// card's try never is.
func TestThePageAfterPayingByBank(t *testing.T) {
	for _, tt := range []struct {
		name, answer, status string
		receipts             int
	}{
		{"while it clears", "", models.PaymentPending, 0},
		{"once it has cleared", devpay.SimulateClear, models.PaymentSucceeded, 1},
		{"once the bank has returned it", devpay.SimulateReturn, "", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, _ := harborOwes(t, w)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			_, res := w.started(t, prov, box, svc, harbor, 233730, sooner)
			if tt.answer != "" {
				w.answer(t, prov, box, svc, res, tt.answer)
				apply(t, svc, 1)
			}
			number := w.made(t)[0].Number
			f, err := svc.PortalPayment(t.Context(), harbor, number)
			if tt.status == "" {
				if e, ok := apierr.As(err); !ok || e.Status != http.StatusNotFound {
					t.Fatalf("got %+v, %v; want not found", f, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if f.Payment.Status != tt.status || len(f.Paid) != 1 || f.Paid[0].Invoice.ID != sooner.ID ||
				len(f.Emails) != tt.receipts*len(harbor.SendTo) {
				t.Errorf("found %s, paying %+v, its receipt in %d emails", f.Payment.Status, f.Paid, len(f.Emails))
			}
			// Its receipt waits until it clears.
			if _, err := svc.PortalReceipt(t.Context(), harbor, number); (err == nil) != (tt.receipts > 0) {
				t.Errorf("its receipt: %v", err)
			}
		})
	}
}

// A bank payment the bank returns pays nothing: it fails, keeping its number
// and what it was for; what it brought each invoice comes off what is
// clearing there, so that the invoice is owed it again and can be paid again;
// the try keeps the bank's code and words, which the page asking after it is
// told; each address the invoices go to is emailed why, with no link for
// several invoices, as no one link opens them; and the trail says it came
// back, in the provider's name. Told again, nothing more happens.
func TestABankPaymentReturned(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try, res := w.started(t, prov, box, svc, harbor, 233730+195750, sooner, later)
	mailed := len(w.outbox(t))
	w.answer(t, prov, box, svc, res, devpay.SimulateReturn)
	apply(t, svc, 1)

	const why = "The bank account has insufficient funds to cover this payment."
	made := w.made(t)
	if len(made) != 1 {
		t.Fatalf("made %+v", made)
	}
	p := made[0]
	if p.Number != "PAY-2026-0001" || p.Status != models.PaymentFailed || p.ReceivedOn != "2026-12-08" ||
		p.ClearedOn != "" || p.ClearedAt != nil || !p.UpdatedAt.Equal(clearedAt) || payments.ClearsOn(p) != "" {
		t.Errorf("made %+v", p)
	}
	var shares []models.PaymentAllocation
	if err := w.db.Where("payment_id = ?", p.ID).Find(&shares).Error; err != nil || len(shares) != 2 {
		t.Errorf("what it was for is %+v, %v", shares, err)
	}
	for _, inv := range []models.Invoice{sooner, later} {
		got := w.reread(t, inv)
		if got.Status != models.InvoiceDue || got.AmountPaid != 0 || got.AmountClearing != 0 ||
			got.Payable() != inv.Total || !got.UpdatedAt.Equal(clearedAt) {
			t.Errorf("%s is %s, paid %d, clearing %d", *inv.Number, got.Status, got.AmountPaid, got.AmountClearing)
		}
	}
	kept, _ := w.tryOf(t, try.Reference)
	if kept.Status != models.TryFailed || kept.PaymentID == nil || *kept.PaymentID != p.ID ||
		kept.FailureCode != "insufficient_funds" || kept.FailureMessage != why || !kept.UpdatedAt.Equal(clearedAt) {
		t.Errorf("the try is %+v", kept)
	}
	trail := w.trailOf(t, payments.ActionReturned)
	if len(trail) != 1 || trail[0].ActorKind != models.ActorSystem || trail[0].ActorName != "Stripe stand-in" ||
		trail[0].SubjectKind != models.SubjectPayment || trail[0].SubjectID == nil || *trail[0].SubjectID != p.ID {
		t.Fatalf("the trail says %+v", trail)
	}
	want := map[string]any{
		"number": "PAY-2026-0001", "customer": "Harbor Pine Dental", "amount": float64(429480), "currency": "USD",
		"method": "bank_account", "bank": "TEST BANK", "last4": "6789", "code": "insufficient_funds", "reason": why,
		"invoices": []any{
			map[string]any{"number": "INV-2026-0406", "amount": float64(233730)},
			map[string]any{"number": "INV-2026-0435", "amount": float64(195750)},
		},
	}
	if got := detailsOf(t, trail[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("the trail says\n%v\nwant\n%v", got, want)
	}
	if len(w.trailOf(t, payments.ActionCleared)) != 0 {
		t.Error("the trail says it cleared")
	}
	mails := w.outbox(t)[mailed:]
	if len(mails) != len(harbor.SendTo) {
		t.Fatalf("%d emails, want one for each of %q", len(mails), harbor.SendTo)
	}
	for i, m := range mails {
		if m.Template != "bank_returned" || m.ToAddress != harbor.SendTo[i] || m.DocumentKind != models.LinkReceipt ||
			m.DocumentID == nil || *m.DocumentID != p.ID {
			t.Errorf("email %d is %+v", i, m.Email)
		}
		want := map[string]any{
			"customer": "Harbor Pine Dental", "first": "", "payment": "PAY-2026-0001", "amount": "$4,294.80",
			"started": "Dec 8, 2026", "method": "TEST BANK ••6789", "numbers": []any{"INV-2026-0406", "INV-2026-0435"},
			"several": true, "invoice": "INV-2026-0406, INV-2026-0435", "reason": why,
		}
		if !reflect.DeepEqual(m.Params, want) {
			t.Errorf("email %d says\n%v\nwant\n%v", i, m.Params, want)
		}
	}

	// The page asking after it is told the bank's words, and both invoices
	// can be paid again.
	_, err := svc.Returned(t.Context(), audit.Contact(harbor), harbor, try.Reference)
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodePaymentFailed || e.Message != why+" Nothing was charged." ||
		e.Details["code"] != "insufficient_funds" {
		t.Errorf("asked after it: %v", err)
	}
	pay, err := svc.ToPay(t.Context(), harbor, true)
	if err != nil || len(pay.Invoices) != 2 || pay.Owed != 429480 {
		t.Errorf("the Pay page offers %+v, %v", pay, err)
	}
	// Its page tells of the emails that said it started and that it came
	// back, the first first, and of no receipt.
	found, err := svc.Get(t.Context(), p.Number)
	if err != nil {
		t.Fatal(err)
	}
	n := len(harbor.SendTo)
	if got, want := templatesOf(found.Told), append(slices.Repeat([]string{"bank_started"}, n),
		slices.Repeat([]string{"bank_returned"}, n)...); !slices.Equal(got, want) || len(found.Emails) != 0 {
		t.Errorf("told of it in %q, want %q; the receipt went in %d", got, want, len(found.Emails))
	}

	before := w.snapshot(t)
	w.toldAgain(t, prov, svc, res, "evt_dev_again")
	if after := w.snapshot(t); after != before {
		t.Errorf("told again, it changed:\nbefore %s\nafter  %s", before, after)
	}
}

// A bank payment for one invoice that the bank returns is emailed with a
// link of each address's own to that invoice, whose button offers to pay it
// again while it can be paid online, and only shows it while it cannot.
func TestABankPaymentForOneInvoiceReturned(t *testing.T) {
	for _, tt := range []struct {
		name   string
		site   string
		paying bool
	}{
		{"paying online", "billing.example", true},
		{"no longer paying online", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, _ := harborOwes(t, w)
			harbor.SendTo = []string{"billing@harbor.example", "dana@harbor.example"}
			if err := w.db.Save(&harbor).Error; err != nil {
				t.Fatal(err)
			}
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			if tt.site != "" {
				svc = payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
					Cards: prov, PayPage: payPage, Site: tt.site, Now: func() time.Time { return w.clock },
				}, testsupport.Logger())
			}
			_, res := w.started(t, prov, box, svc, harbor, 233730, sooner)
			mailed := len(w.outbox(t))
			w.answer(t, prov, box, svc, res, devpay.SimulateReturn)
			apply(t, svc, 1)

			var opens []models.DocumentLink
			if err := w.db.Where("kind = ? AND document_id = ?", models.LinkInvoice, sooner.ID).Order("id").
				Find(&opens).Error; err != nil {
				t.Fatal(err)
			}
			mails := w.outbox(t)[mailed:]
			if len(mails) != 2 || len(opens) != 2 {
				t.Fatalf("%d emails and %d links to the invoice", len(mails), len(opens))
			}
			for i, m := range mails {
				if opens[i].Email != harbor.SendTo[i] || m.ToAddress != harbor.SendTo[i] ||
					m.Params["link"] != w.links.URL(opens[i]) || m.Params["paying"] != tt.paying ||
					m.Params["several"] != false || m.Params["invoice"] != "INV-2026-0406 · Work for INV-2026-0406" {
					t.Errorf("email %d says %v, by link %+v", i, m.Params, opens[i])
				}
			}
		})
	}
}

// A bank payment called off at the provider while it cleared comes back as
// one returned does, without a reason, and so does one the bank returned
// without a word; the page asking after either is told what came of it.
func TestABankPaymentThatCameBackWithoutAWord(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status provider.Status
		try    string
		told   string
	}{
		{"called off", provider.Canceled, models.TryCanceled, "The payment was called off. Nothing was charged."},
		{"returned", provider.Failed, models.TryFailed, "Your bank returned the payment. Nothing was charged."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, _ := harborOwes(t, w)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			try, res := w.started(t, prov, box, svc, harbor, 233730, sooner)
			off := prov
			off.read = &provider.Result{ID: res.ID, Reference: try.Reference, Status: tt.status, Amount: 233730,
				Currency: "usd"}
			w.clock = clearedAt
			w.toldAgain(t, off, paying(t, w, off), res, "evt_dev_off")

			if p := w.made(t)[0]; p.Status != models.PaymentFailed {
				t.Errorf("the payment is %s", p.Status)
			}
			kept, _ := w.tryOf(t, try.Reference)
			if kept.Status != tt.try || kept.FailureCode != "" || kept.FailureMessage != "" {
				t.Errorf("the try is %+v", kept)
			}
			if got := w.reread(t, sooner); got.AmountClearing != 0 || got.Payable() != 233730 {
				t.Errorf("the invoice is clearing %d", got.AmountClearing)
			}
			details := detailsOf(t, w.trailOf(t, payments.ActionReturned)[0])
			if details["code"] != "" || details["reason"] != "" {
				t.Errorf("the trail says %v", details)
			}
			for _, m := range w.outbox(t) {
				if m.Template == "bank_returned" && m.Params["reason"] != "" {
					t.Errorf("the email says %v", m.Params)
				}
			}
			_, err := svc.Returned(t.Context(), audit.Contact(harbor), harbor, try.Reference)
			if e, ok := apierr.As(err); !ok || e.Message != tt.told {
				t.Errorf("asked after it: %v", err)
			}
		})
	}
}

// A bank payment that brought no invoice anything, as every one it was for
// was paid some other way before it started, clears with all of it kept as
// the customer's account credit, which its receipt says, or comes back, with
// no invoice to owe again, and so with nothing to email.
func TestABankPaymentThatBroughtNothing(t *testing.T) {
	for _, kind := range []string{devpay.SimulateClear, devpay.SimulateReturn} {
		t.Run(kind, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, _ := harborOwes(t, w)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			try, res := w.byBank(t, prov, harbor, 233730, sooner)
			w.record(t, check(harbor, sooner, sooner.Total))
			landings[1].land(t, w, prov, box, svc, harbor, try, res)
			mailed := len(w.outbox(t))
			w.answer(t, prov, box, svc, res, kind)
			apply(t, svc, 1)

			p := w.made(t)[1]
			want, action := models.PaymentSucceeded, payments.ActionCleared
			if kind == devpay.SimulateReturn {
				want, action = models.PaymentFailed, payments.ActionReturned
			}
			if p.Status != want {
				t.Errorf("the payment is %s", p.Status)
			}
			if got := w.reread(t, sooner); got.Status != models.InvoicePaid || got.AmountPaid != sooner.Total ||
				got.AmountClearing != 0 {
				t.Errorf("the invoice is %s, paid %d, clearing %d", got.Status, got.AmountPaid, got.AmountClearing)
			}
			if details := detailsOf(t, w.trailOf(t, action)[0]); len(details["invoices"].([]any)) != 0 {
				t.Errorf("the trail says %v", details)
			}
			went := w.outbox(t)[mailed:]
			switch {
			case kind == devpay.SimulateReturn && len(went) != 0:
				t.Errorf("%d emails went", len(went))
			case kind == devpay.SimulateClear && (len(went) != 1 || went[0].Template != mail.TemplateReceipt ||
				went[0].Params["credit"] != "$2,337.30" || went[0].Params["invoice"] != nil):
				t.Errorf("the emails that went: %+v", went)
			}
		})
	}
}

// A bank payment BillCycle first hears of once it has cleared, its start
// missed, is made cleared: dated the day it came in, which is the day it
// cleared, with the invoices paid that day and the receipt sent. The start,
// told late, changes nothing.
func TestABankPaymentHeardOfOnceItCleared(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try, res := w.byBank(t, prov, harbor, 233730, sooner)
	w.answer(t, prov, box, svc, res, devpay.SimulateClear)
	apply(t, svc, 1)

	made := w.made(t)
	if len(made) != 1 {
		t.Fatalf("made %+v", made)
	}
	p := made[0]
	if p.Status != models.PaymentSucceeded || p.ReceivedOn != "2026-12-14" || p.ClearedOn != "2026-12-14" ||
		p.ClearedAt == nil || !p.ClearedAt.Equal(clearedAt) || p.BankName != "TEST BANK" {
		t.Errorf("made %+v", p)
	}
	if got := w.reread(t, sooner); got.Status != models.InvoicePaid || got.PaidOn != "2026-12-14" ||
		got.AmountClearing != 0 {
		t.Errorf("the invoice is %s on %q, clearing %d", got.Status, got.PaidOn, got.AmountClearing)
	}
	if kept, _ := w.tryOf(t, try.Reference); kept.Status != models.TrySucceeded {
		t.Errorf("the try is %s", kept.Status)
	}
	if len(w.trailOf(t, payments.ActionPaidOnline)) != 1 || len(w.trailOf(t, payments.ActionBankStarted)) != 0 ||
		len(w.trailOf(t, payments.ActionCleared)) != 0 {
		t.Error("the trail says otherwise")
	}
	before := w.snapshot(t)
	box.takeIn(t, prov, svc, "payment_intent.processing")
	apply(t, svc, 1)
	if after := w.snapshot(t); after != before {
		t.Errorf("the start, told late, changed:\nbefore %s\nafter  %s", before, after)
	}
}

// Were an invoice ever to owe less, when a bank payment towards it clears,
// than the payment was clearing towards it, the invoice is paid what it owes
// and the rest stays on the payment, unapplied, as money that came for an
// invoice paid meanwhile does: one that owes nothing is paid nothing, and is
// left out of the receipt.
func TestABankPaymentClearedForMoreThanIsOwed(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	_, res := w.started(t, prov, box, svc, harbor, 233730+195750, sooner, later)
	// Something BillCycle does not know of pays all of the sooner, and part of
	// the later, while the payment clears.
	if err := w.db.Model(&sooner).Updates(map[string]any{
		"status": models.InvoicePaid, "amount_paid": sooner.Total, "paid_on": "2026-12-10",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&later).Update("amount_paid", 95750).Error; err != nil {
		t.Fatal(err)
	}
	mailed := len(w.outbox(t))
	w.answer(t, prov, box, svc, res, devpay.SimulateClear)
	apply(t, svc, 1)

	p := w.made(t)[0]
	if got := w.reread(t, sooner); got.Status != models.InvoicePaid || got.AmountPaid != sooner.Total ||
		got.AmountClearing != 0 || got.PaidOn != "2026-12-10" {
		t.Errorf("the sooner is %s on %q, paid %d, clearing %d", got.Status, got.PaidOn, got.AmountPaid,
			got.AmountClearing)
	}
	if got := w.reread(t, later); got.Status != models.InvoicePaid || got.AmountPaid != later.Total ||
		got.AmountClearing != 0 || got.PaidOn != "2026-12-14" {
		t.Errorf("the later is %s on %q, paid %d, clearing %d", got.Status, got.PaidOn, got.AmountPaid, got.AmountClearing)
	}
	var shares []models.PaymentAllocation
	if err := w.db.Where("payment_id = ?", p.ID).Find(&shares).Error; err != nil || len(shares) != 1 ||
		shares[0].InvoiceID != later.ID || shares[0].Amount != 100000 {
		t.Errorf("what it paid is %+v, %v", shares, err)
	}
	details := detailsOf(t, w.trailOf(t, payments.ActionCleared)[0])
	if details["unapplied"] != float64(233730+95750) || len(details["invoices"].([]any)) != 1 {
		t.Errorf("the trail says %v", details)
	}
	for _, m := range w.outbox(t)[mailed:] {
		if m.Params["invoice"] != "INV-2026-0435 · Work for INV-2026-0435" || m.Params["left"] != "$0.00" {
			t.Errorf("the receipt says %v", m.Params)
		}
	}
}

// What the provider answers of a bank payment clearing that it can never
// come to, such as wanting the customer to approve it, is BillCycle's
// mistake: the event fails, saying so, to be tried again, and nothing
// changes.
func TestABankPaymentClearingAnsweredAsItCannotBe(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, _ := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	try, res := w.started(t, prov, box, svc, harbor, 233730, sooner)
	odd := prov
	odd.read = &provider.Result{ID: res.ID, Reference: try.Reference, Status: provider.RequiresAction,
		Amount: 233730, Currency: "usd"}
	before := w.snapshot(t)
	tell(t, w, odd, provider.Event{ID: "evt_dev_odd", Type: "payment_intent.requires_action",
		Kind: provider.EventPayment, PaymentID: res.ID})
	apply(t, paying(t, w, odd), 1)
	says := fmt.Sprintf("BillCycle could not apply it: try %d: the provider answered \"requires_action\" of a bank "+
		"payment clearing, which it cannot come to", try.ID)
	if e := w.eventOf(t, "payment_intent.requires_action"); e.Status != models.EventPending || e.LastError != says {
		t.Errorf("the event is %+v, want it to say %q", e, says)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("it changed what was there:\nbefore %s\nafter  %s", before, after)
	}
}

// Each statement clearing a bank payment, or landing its return, sends,
// failed in turn, fails the event, saying what was being done, to be tried
// again, and changes nothing. A failed read of the payment fails the look
// instead, as the event's failure is kept with the payment it is about, which
// cannot then be read either.
func TestEveryStatementABankPaymentsAnswerSendsThatFails(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	u := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Update, Table: table} }
	c := func(table string) testsupport.Fault { return testsupport.Fault{Op: testsupport.Create, Table: table} }
	const cleared, returned, less = devpay.SimulateClear, devpay.SimulateReturn, "less"
	for _, tt := range []struct {
		name, kind string
		fault      testsupport.Fault
		// says is what the event's failure says, naming the payment, the
		// try and the invoice by the IDs the database gave them, or look
		// what the look fails with.
		says, look string
	}{
		{"locking the payment", cleared, q("payments", 0), "", "find the payment event"},
		{"finding the customer", cleared, q("customers", 1), "find the customer of PAY-2026-0001", ""},
		{"reading what it brought", cleared, q("payment_allocations", 0), "read what PAY-2026-0001 brought", ""},
		{"locking the invoices", cleared, q("invoices", 0), "find the invoices PAY-2026-0001 went to", ""},
		{"marking it cleared", cleared, u("payments"), "mark PAY-2026-0001 cleared", ""},
		{"finding the day it was paid", cleared, testsupport.Fault{Op: testsupport.Row, Table: "payment_allocations"},
			"find the day INV-2026-0406 was paid", ""},
		{"paying the invoice", cleared, u("invoices"), "mark INV-2026-0406 paid", ""},
		{"telling the trail", cleared, c("activity"), "record payments.cleared", ""},
		{"naming the invoices", cleared, q("invoice_lines", 0), "find what the invoices were for", ""},
		{"making the receipt's link", cleared, c("document_links"), "make a link to receipt {payment}", ""},
		{"queueing the receipt", cleared, c("emails"), "queue the receipt email", ""},
		{"keeping what came of the try", cleared, u("payment_tries"), "keep what came of try {try}", ""},
		{"reading it back", cleared, q("payments", 1), "", "find the payment event"},
		{"keeping what it paid", less, u("payment_allocations"), "keep what PAY-2026-0001 paid INV-2026-0435", ""},
		{"letting go of what it paid nothing", less, testsupport.Fault{Op: testsupport.Delete, Table: "payment_allocations"},
			"keep what PAY-2026-0001 paid INV-2026-0406", ""},
		{"taking what clears off one owing nothing", less, u("invoices"), "take what is clearing off INV-2026-0406", ""},
		{"keeping what went to no invoice", less, testsupport.Fault{Op: testsupport.Update, Table: "payments", After: 1},
			"keep what of PAY-2026-0001 went to no invoice", ""},
		{"finding whose it was", returned, q("customers", 1), "find the customer of PAY-2026-0001", ""},
		{"reading what it was for", returned, q("payment_allocations", 0), "read what PAY-2026-0001 brought", ""},
		{"marking it returned", returned, u("payments"), "mark PAY-2026-0001 returned", ""},
		{"taking what clears off", returned, u("invoices"), "take what is clearing off INV-2026-0406", ""},
		{"telling the trail it came back", returned, c("activity"), "record payments.returned", ""},
		{"naming the invoice", returned, q("invoice_lines", 0), "find what the invoices were for", ""},
		{"naming the people", returned, q("customer_people", 0), "read the customers' people", ""},
		{"making the invoice's link", returned, c("document_links"), "make a link to invoice {invoice}", ""},
		{"queueing the email", returned, c("emails"), "queue the bank_returned email", ""},
		{"keeping why the try failed", returned, u("payment_tries"), "keep what came of try {try}", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, later := harborOwes(t, w)
			// Untitled, the invoices are named by their first lines, which are
			// read.
			if err := w.db.Model(&models.Invoice{}).Where("id > 0").Update("title", "").Error; err != nil {
				t.Fatal(err)
			}
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			invs := []models.Invoice{sooner}
			if tt.kind == less {
				invs = append(invs, later)
			}
			try, res := w.started(t, prov, box, svc, harbor, 233730+195750*int64(len(invs)-1), invs...)
			var paid models.Payment
			if err := w.db.Where("number = ?", "PAY-2026-0001").Take(&paid).Error; err != nil {
				t.Fatal(err)
			}
			says := strings.NewReplacer("{payment}", fmt.Sprint(paid.ID), "{try}", fmt.Sprint(try.ID),
				"{invoice}", fmt.Sprint(sooner.ID)).Replace(tt.says)
			kind := tt.kind
			if kind == less {
				kind = devpay.SimulateClear
				if err := w.db.Model(&sooner).Updates(map[string]any{
					"status": models.InvoicePaid, "amount_paid": sooner.Total, "paid_on": "2026-12-10",
				}).Error; err != nil {
					t.Fatal(err)
				}
				if err := w.db.Model(&later).Update("amount_paid", 95750).Error; err != nil {
					t.Fatal(err)
				}
			}
			w.answer(t, prov, box, svc, res, kind)
			before := w.snapshot(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				pass, err := svc.ApplyEvents(t.Context())
				if tt.look != "" {
					if _, ok := apierr.As(err); ok || !errors.Is(err, testsupport.ErrInjected) ||
						!strings.Contains(err.Error(), tt.look) {
						t.Errorf("the look failed with %v, want %q", err, tt.look)
					}
					return
				}
				if err != nil || pass.Tried != 1 {
					t.Fatalf("ApplyEvents = %+v, %v", pass, err)
				}
			})
			if after := w.snapshot(t); after != before {
				t.Errorf("a failed statement left something changed:\nbefore %+v\nafter  %+v", before, after)
			}
			if tt.look != "" {
				return
			}
			var e struct{ LastError string }
			if err := w.db.Raw("SELECT last_error FROM payment_events WHERE status = ?", models.EventPending).
				Scan(&e).Error; err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(e.LastError, "BillCycle could not apply it: ") || !strings.Contains(e.LastError, says) ||
				!strings.Contains(e.LastError, testsupport.ErrInjected.Error()) {
				t.Errorf("the event says %q, want %q", e.LastError, says)
			}
		})
	}
}

// A bank payment's receipt counts what was paid before it as of the moment
// it cleared, when its money came in: a card that paid what was left of an
// invoice while it cleared counts on the bank payment's receipt, which leaves
// nothing to pay, and the card's receipt still says, as it did when it was
// given, that the bank payment's share was left to pay.
func TestTheReceiptOfABankPaymentThatCleared(t *testing.T) {
	w := newWorld(t)
	harbor, _, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	_, res := w.started(t, prov, box, svc, harbor, 100000, later)
	w.clock = now.Add(time.Hour)
	out, err := svc.PayOnline(t.Context(), audit.Contact(harbor), harbor, payments.OnlineChoice{
		Choice: payments.Choice{Invoices: []string{"INV-2026-0435"}, Method: models.MethodCard}, Token: card(cardPays),
	})
	if err != nil || out.Payment.Payment.Amount != 95750 {
		t.Fatalf("PayOnline = %+v, %v", out, err)
	}
	// The card's own word that it succeeded comes with the bank's, and lands
	// as nothing new.
	w.answer(t, prov, box, svc, res, devpay.SimulateClear)
	apply(t, svc, 2)
	if got := w.reread(t, later); got.Status != models.InvoicePaid || got.PaidOn != "2026-12-14" {
		t.Errorf("the invoice is %s on %q", got.Status, got.PaidOn)
	}

	for _, tt := range []struct {
		number     string
		paid, left int64
	}{
		{"PAY-2026-0001", 100000, 0},
		{out.Payment.Payment.Number, 95750, 100000},
	} {
		if _, err := svc.Receipt(t.Context(), tt.number); err != nil {
			t.Fatal(err)
		}
		drawn := w.paper.drawn[len(w.paper.drawn)-1]
		if drawn.Payment.Number != tt.number || len(drawn.Lines) != 1 || drawn.Lines[0].Paid != tt.paid ||
			drawn.Lines[0].Left != tt.left {
			t.Errorf("the receipt of %s says %+v", tt.number, drawn.Lines)
		}
	}
}

// A bank payment still clearing has no receipt for staff to open until its
// bank confirms it, and one its bank returned has none at all.
func TestNoReceiptOfABankPaymentThatBroughtNothingIn(t *testing.T) {
	for _, tt := range []struct {
		name string
		kind string
		says string
	}{
		{"clearing", "", "PAY-2026-0001 is still clearing, so it has no receipt until the bank confirms it."},
		{"returned", devpay.SimulateReturn, "The bank returned PAY-2026-0001, so it has no receipt."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, sooner, _ := harborOwes(t, w)
			prov := stand()
			box := catching(prov)
			svc := paying(t, w, prov)
			_, res := w.started(t, prov, box, svc, harbor, 233730, sooner)
			if tt.kind != "" {
				w.answer(t, prov, box, svc, res, tt.kind)
				apply(t, svc, 1)
			}
			_, err := svc.Receipt(t.Context(), "PAY-2026-0001")
			if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict || e.Message != tt.says {
				t.Errorf("got %v, want %q", err, tt.says)
			}
			if len(w.paper.drawn) != 0 {
				t.Errorf("drew %+v", w.paper.drawn)
			}
		})
	}
}

// The bank payments still clearing are listed on their own, as the Clearing
// tab has them, however long ago each started, and counted with what they
// are for; one the bank returned is listed with the rest, saying why. Their
// money comes in on the day it clears: a payment started more than 30 days
// ago is among the last 30 days' when it cleared within them, and among the
// year's money of the year it cleared in.
func TestWhatIsClearingIsListedAndCounted(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	_, cleared := w.started(t, prov, box, svc, harbor, 100000, sooner)
	_, returned := w.started(t, prov, box, svc, harbor, 50000, later)
	w.started(t, prov, box, svc, harbor, 20000, sooner)
	w.answer(t, prov, box, svc, cleared, devpay.SimulateClear)
	apply(t, svc, 1)
	w.answer(t, prov, box, svc, returned, devpay.SimulateReturn)
	apply(t, svc, 1)

	list, total, err := svc.List(t.Context(), payments.ListOptions{Limit: 50})
	if err != nil || total != 3 || !slices.Equal(numbers(list), []string{"PAY-2026-0003", "PAY-2026-0002", "PAY-2026-0001"}) {
		t.Fatalf("listed %v of %d, %v", numbers(list), total, err)
	}
	for _, l := range list {
		want := ""
		if l.Payment.Number == "PAY-2026-0002" {
			want = "The bank account has insufficient funds to cover this payment."
		}
		if l.Failure != want {
			t.Errorf("%s is listed as failing for %q, want %q", l.Payment.Number, l.Failure, want)
		}
	}
	clearing := func(t *testing.T) {
		t.Helper()
		list, total, err := svc.List(t.Context(), payments.ListOptions{Show: payments.ShowPending, Limit: 50})
		if err != nil || total != 1 || !slices.Equal(numbers(list), []string{"PAY-2026-0003"}) {
			t.Errorf("clearing: listed %v of %d, %v", numbers(list), total, err)
		}
	}
	clearing(t)
	usd := func(amount int64) []payments.Sum { return []payments.Sum{{Currency: "USD", Amount: amount}} }
	f, err := svc.Figures(t.Context(), "")
	if err != nil || f.ThisYear != 2 || !slices.Equal(f.Paid, usd(100000)) || f.CollectedCount != 1 ||
		!slices.Equal(f.Collected, usd(100000)) || f.ClearingCount != 1 || !slices.Equal(f.Clearing, usd(20000)) {
		t.Errorf("figures = %+v, %v", f, err)
	}
	got, err := svc.Received(t.Context(), "2026-12-01", "2026-12-31")
	if want := []payments.Received{{ReceivedOn: "2026-12-14", Currency: "USD", Amount: 100000}}; err != nil ||
		!slices.Equal(got, want) {
		t.Errorf("received = %+v, %v; want %+v", got, err, want)
	}

	// In the new year, more than 30 days after they started but not after
	// the one cleared: what is clearing is still listed, though it is no
	// longer this year's, and what cleared is among the last 30 days' money,
	// though not this year's.
	w.clock = time.Date(2027, 1, 12, 15, 0, 0, 0, time.UTC)
	clearing(t)
	if list, _, err := svc.List(t.Context(), payments.ListOptions{Limit: 50}); err != nil || len(list) != 0 {
		t.Errorf("this year's are %v, %v", numbers(list), err)
	}
	f, err = svc.Figures(t.Context(), "")
	if err != nil || f.ThisYear != 0 || !slices.Equal(f.Paid, usd(0)) || f.CollectedCount != 1 ||
		!slices.Equal(f.Collected, usd(100000)) || f.ClearingCount != 1 || !slices.Equal(f.Clearing, usd(20000)) {
		t.Errorf("figures in the new year = %+v, %v", f, err)
	}

	// The returned payment's page says why, as the list does, and the one
	// clearing has nothing to say.
	for number, want := range map[string]string{
		"PAY-2026-0002": "The bank account has insufficient funds to cover this payment.", "PAY-2026-0003": "",
	} {
		if f, err := svc.Get(t.Context(), number); err != nil || f.Failure != want {
			t.Errorf("%s is found failing for %q, %v; want %q", number, f.Failure, err, want)
		}
	}

	// Why a payment failed cannot be read, so neither the list nor the
	// payment's page can be made.
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_tries"})
		_, _, err := svc.List(t.Context(), payments.ListOptions{When: payments.WhenAnyTime, Limit: 50})
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find why the payments failed") {
			t.Errorf("listing = %v", err)
		}
		_, err = svc.Get(t.Context(), "PAY-2026-0002")
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find why the payments failed") {
			t.Errorf("getting = %v", err)
		}
	})
}

// Home lists the bank payments still clearing, the earliest started first,
// though it was the last to start here, each with whose it is, what is on its
// way and the bank account it comes from: one the bank cleared or returned is
// no longer among them. With none clearing, the list is empty rather than
// missing.
func TestTheBankPaymentsClearingAsHomeListsThem(t *testing.T) {
	w := newWorld(t)
	harbor, sooner, later := harborOwes(t, w)
	prov := stand()
	box := catching(prov)
	svc := paying(t, w, prov)
	if got, err := svc.Clearing(t.Context()); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("with nothing clearing: %+v, %v", got, err)
	}
	_, cleared := w.started(t, prov, box, svc, harbor, 100000, sooner)
	_, returned := w.started(t, prov, box, svc, harbor, 50000, later)
	w.started(t, prov, box, svc, harbor, 20000, later)
	w.clock = time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC)
	w.started(t, prov, box, svc, harbor, 30000, sooner)
	w.answer(t, prov, box, svc, cleared, devpay.SimulateClear)
	apply(t, svc, 1)
	w.answer(t, prov, box, svc, returned, devpay.SimulateReturn)
	apply(t, svc, 1)

	clearing := func(number string, amount int64, started string) payments.Clearing {
		return payments.Clearing{
			Number: number, Slug: harbor.Slug, Customer: "Harbor Pine Dental", Currency: "USD", Amount: amount,
			Bank: "TEST BANK", Last4: "6789", StartedOn: started,
		}
	}
	want := []payments.Clearing{clearing("PAY-2026-0004", 30000, "2026-12-05"), clearing("PAY-2026-0003", 20000, "2026-12-08")}
	if got, err := svc.Clearing(t.Context()); err != nil || !slices.Equal(got, want) {
		t.Fatalf("clearing = %+v, %v; want %+v", got, err, want)
	}

	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "payments"})
	got, err := svc.Clearing(t.Context())
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find the bank payments clearing") ||
		got != nil {
		t.Errorf("with the database failing: %+v, %v", got, err)
	}
}
