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
	"reflect"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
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
// It is the try, and what the stand-in answered, before either is landed.
func (w *world) byBank(t *testing.T, prov online, c models.Customer, amount int64, invs ...models.Invoice,
) (models.PaymentTry, provider.Result) {
	t.Helper()
	try := models.PaymentTry{
		Reference: utils.NewToken(), CustomerID: c.ID, Status: models.TryStarted, Method: models.MethodBankAccount,
		Amount: amount, Currency: "USD", Provider: prov.name, CreatedAt: w.clock, UpdatedAt: w.clock,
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
				"clears_on": "2026-12-14",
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

	pay, err := svc.ToPay(t.Context(), harbor)
	if err != nil {
		t.Fatal(err)
	}
	want := []payments.Owing{{Number: "INV-2026-0435", Title: later.Title, DueOn: "2027-01-02", Owed: 95750}}
	if !reflect.DeepEqual(pay.Invoices, want) || pay.Owed != 95750 {
		t.Errorf("the Pay page offers %+v, %d", pay.Invoices, pay.Owed)
	}
	if got := svc.ToPayInvoice(sooner); len(got.Invoices) != 0 || got.Owed != 0 {
		t.Errorf("the sooner's link offers %+v", got.Invoices)
	}
	if got := svc.ToPayInvoice(later); len(got.Invoices) != 1 || got.Owed != 95750 {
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
