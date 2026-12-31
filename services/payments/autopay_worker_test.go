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
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/testsupport"
)

// alsoWaiting adds INV-2026-0435, $500.00, the next run of the subscription
// INV-2026-0434 was made by, waiting for autopay to charge it on day.
func (w *world) alsoWaiting(t *testing.T, c models.Customer, first models.Invoice, day string) models.Invoice {
	t.Helper()
	inv := w.invoice(t, c, "INV-2026-0435", 50000, "2027-01-08")
	if err := w.db.Model(&inv).Updates(map[string]any{
		"issued_on": "2026-12-08", "subscription_id": *first.SubscriptionID, "run_on": "2026-12-09", "autopay_on": day,
		"autopay_state": models.AutopayWaiting,
	}).Error; err != nil {
		t.Fatal(err)
	}
	return w.reread(t, inv)
}

// The worker makes autopay's tries as they fall due: from autopay's time,
// where the business is, those of the day, the day's first look also
// emailing before the charges to come, unless the day's went well already;
// before that time, only those of days gone by. A look that tried anything
// is recorded, and the day's first; one that fails is recorded as failing;
// one stopped midway is not recorded.
func TestTheAutopayWorker(t *testing.T) {
	// early is 6:00 AM in New York on December 8, and late 8:00 AM.
	early := time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)
	late := time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC)
	ranAt := time.Date(2026, 12, 8, 12, 5, 0, 0, time.UTC)
	// caughtUp is a look at 3:00 AM that caught up the day before.
	caughtUp := &models.JobRun{LastRunAt: time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC), DoneThrough: "2026-12-07"}
	tests := []struct {
		name  string
		clock time.Time
		// at is autopay's time, "" for the one it has by default.
		at         string
		last       *models.JobRun
		first, but string
		emailed    bool
	}{
		{"before the hour", early, "", nil, "2026-12-07", "2026-12-08", false},
		{"at the hour", late, "", nil, "2026-12-08", "2026-12-11", true},
		{"after a look since the hour", late, "", &models.JobRun{LastRunAt: ranAt, DoneThrough: "2026-12-08"},
			"2026-12-08", "2026-12-11", false},
		{"after a failing look since the hour", late, "",
			&models.JobRun{LastRunAt: ranAt, DoneThrough: "2026-12-07", FailingSince: &ranAt},
			"2026-12-08", "2026-12-11", true},
		{"at the time set", early, "06:00", nil, "2026-12-08", "2026-12-11", true},
		{"before the time set", late, "18:30", nil, "2026-12-07", "2026-12-08", false},
		{"the time moved to before a look that caught up", early, "01:00", caughtUp, "2026-12-08", "2026-12-11", true},
		{"the time moved to later once the day's went", late, "07:30",
			&models.JobRun{LastRunAt: ranAt, DoneThrough: "2026-12-08"}, "2026-12-08", "2026-12-11", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			_, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			if err := w.db.Model(&inv).Update("autopay_on", tt.first).Error; err != nil {
				t.Fatal(err)
			}
			other := w.alsoWaiting(t, harbor, inv, tt.but)
			w.clock, w.rules.v.Server.AutopayAt = tt.clock, tt.at
			l := newLooks()
			l.autopay = tt.last
			run(t, working(t, w, stand(), l).RunAutopay)

			l.next(t, "autopay: "+tt.first+", counted 1")
			if got := w.reread(t, inv); got.Status != models.InvoicePaid {
				t.Errorf("%s is %s", *got.Number, got.Status)
			}
			if got := w.reread(t, other); got.Status != models.InvoiceDue || got.AutopayTries != 0 {
				t.Errorf("%s is %s, with %d tries", *got.Number, got.Status, got.AutopayTries)
			}
			if told := w.mailsOf(t, mail.TemplateAutopayBefore); (len(told) == 1) != tt.emailed {
				t.Errorf("emailed before a charge %d times", len(told))
			}
		})
	}

	t.Run("failing", func(t *testing.T) {
		w := newWorld(t)
		w.autopaid(t, stand(), models.MethodCard, card(cardPays))
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
		l := newLooks()
		run(t, working(t, w, stand(), l).RunAutopay)
		l.next(t, "autopay: failed: find the invoices autopay charges: "+testsupport.ErrInjected.Error())
	})

	t.Run("stopped mid-look", func(t *testing.T) {
		w := newWorld(t)
		_, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
		ctx, stop := context.WithCancel(t.Context())
		l := newLooks()
		worker := payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
			Cards: meanwhile{online: stand(), paying: stop}, Now: func() time.Time { return w.clock }, Runs: l,
		}, testsupport.Logger())
		done := make(chan struct{})
		go func() {
			defer close(done)
			worker.RunAutopay(ctx)
		}()
		select {
		case <-done:
		case <-time.After(time.Minute):
			t.Fatal("the worker did not stop")
		}
		select {
		case got := <-l.ran:
			t.Errorf("the look was kept: %q", got)
		default:
		}
		if got := w.reread(t, inv); got.Status != models.InvoiceDue {
			t.Errorf("the invoice is %s", got.Status)
		}
	})

	t.Run("keeping no record", func(t *testing.T) {
		w := newWorld(t)
		_, _, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
		run(t, w.through(stand()).RunAutopay)
		deadline := time.Now().Add(time.Minute)
		for w.reread(t, inv).Status != models.InvoicePaid {
			if time.Now().After(deadline) {
				t.Fatal("the invoice was never charged")
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
}

// Each statement autopay sends, failed in turn, fails what it was doing with
// what that was, as no fault of the client's.
func TestEveryAutopayChargeStatementThatFails(t *testing.T) {
	charge := func(through string, before bool) func(*world, *payments.Service) error {
		return func(_ *world, svc *payments.Service) error {
			_, err := svc.ChargeAutopay(t.Context(), through, before)
			return err
		}
	}
	declined := func(w *world, svc *payments.Service) {
		pass(t, svc, "2026-12-08", payments.AutopayPass{Tried: 1, Declined: 1})
	}
	steps := map[string]struct {
		number string
		setup  func(*world, *payments.Service)
		step   func(*world, *payments.Service) error
	}{
		"charge":  {cardPays, nil, charge("2026-12-08", false)},
		"decline": {cardInsufficient, nil, charge("2026-12-08", false)},
		"give up": {cardInsufficient, func(w *world, _ *payments.Service) {
			w.rules.v.Autopay.RetryDays, w.rules.v.Autopay.PauseSubscription = "", true
		}, charge("2026-12-08", false)},
		"cut": {cardInsufficient, func(w *world, svc *payments.Service) {
			declined(w, svc)
			w.rules.v.Autopay.RetryDays = ""
		}, charge("2026-12-11", false)},
		"stop": {cardPays, func(w *world, svc *payments.Service) {
			w.setAutopay(t, w.named(t, "harbor-pine-dental"), map[string]any{"autopay": models.AutopayOff})
		}, charge("2026-12-08", false)},
		"unreachable": {cardPays, nil, func(w *world, _ *payments.Service) error {
			prov := stand()
			prov.payErr = provider.ErrUnavailable
			_, err := w.through(prov).ChargeAutopay(t.Context(), "2026-12-08", false)
			return err
		}},
		"unanswered": {cardPays, func(w *world, _ *payments.Service) {
			prov := stand()
			prov.payErr = provider.ErrUnavailable
			pass(t, w.through(prov), "2026-12-08", payments.AutopayPass{})
			w.clock = now.Add(24 * time.Hour)
		}, charge("2026-12-09", false)},
		"dayless": {cardPays, func(w *world, _ *payments.Service) {
			if err := w.db.Model(&models.Invoice{}).Where("number = ?", "INV-2026-0434").
				Update("autopay_on", "").Error; err != nil {
				t.Fatal(err)
			}
		}, charge("2026-12-08", false)},
		"ask": {cardInsufficient, declined, func(_ *world, svc *payments.Service) error {
			return svc.AskForCard(t.Context(), sam, "INV-2026-0434")
		}},
		// A try whose bank wants the customer to approve the payment.
		"approve": {cardPays, nil, func(w *world, _ *payments.Service) error {
			prov := stand()
			prov.answer = &provider.Result{ID: "pi_dev_approve", Status: provider.Failed,
				FailureCode: provider.CodeAuthenticationRequired, FailureMessage: offSession}
			_, err := w.through(prov).ChargeAutopay(t.Context(), "2026-12-08", false)
			return err
		}},
		"try now": {cardInsufficient, declined, func(_ *world, svc *payments.Service) error {
			_, err := svc.TryNow(t.Context(), sam, "INV-2026-0434")
			return err
		}},
		"clearing": {cardPays, func(w *world, _ *payments.Service) {
			if err := w.db.Model(&models.Invoice{}).Where("number = ?", "INV-2026-0434").
				Update("amount_clearing", 125000).Error; err != nil {
				t.Fatal(err)
			}
		}, charge("2026-12-08", false)},
		"not ready": {cardPays, nil, func(w *world, _ *payments.Service) error {
			prov := stand()
			prov.ready = false
			_, err := w.through(prov).ChargeAutopay(t.Context(), "2026-12-08", false)
			return err
		}},
		"working": {cardPays, func(w *world, _ *payments.Service) {
			prov := stand()
			prov.answer = &provider.Result{ID: "pi_dev_working", Status: provider.Processing}
			pass(t, w.through(prov), "2026-12-08", payments.AutopayPass{Tried: 1})
			w.clock = now.Add(11 * time.Minute)
		}, charge("2026-12-08", false)},
		"again": {cardPays, func(w *world, _ *payments.Service) {
			down := stand()
			down.payErr = provider.ErrUnavailable
			pass(t, w.through(down), "2026-12-08", payments.AutopayPass{})
			w.clock = now.Add(11 * time.Minute)
		}, charge("2026-12-08", false)},
		"left": {cardPays, func(w *world, svc *payments.Service) {
			c := w.named(t, "harbor-pine-dental")
			_, err := svc.PayOnline(t.Context(), audit.Contact(c), c, one("INV-2026-0434", cardApproves))
			w.declinedWith(t, err, http.StatusPaymentRequired, apierr.CodePaymentRequiresAction)
			w.clock = now.Add(time.Hour)
		}, func(w *world, _ *payments.Service) error {
			down := stand()
			down.cancelErr = provider.ErrUnavailable
			_, err := w.through(down).ChargeAutopay(t.Context(), "2026-12-08", false)
			return err
		}},
		"bank": {"", nil, charge("2026-12-08", false)},
		"before": {cardPays, func(w *world, svc *payments.Service) {
			c := w.named(t, "harbor-pine-dental")
			svc.ChargeWith(payments.Charging{Coming: coming{runs: []payments.ComingCharge{{
				CustomerID: c.ID, SubscriptionID: 404, Name: "Backups", RunOn: "2026-12-08", Month: "December 2026",
				Amount: 20000, Currency: "USD",
			}}}})
		}, charge("2026-12-05", true)},
	}
	fault := func(op testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		step  string
		says  string
	}{
		{"the invoices due", fault(testsupport.Query, "invoices", 0), "charge", "find the invoices autopay charges"},
		{"locking the invoice", fault(testsupport.Query, "invoices", 1), "charge", "lock invoice"},
		{"its customer", fault(testsupport.Query, "customers", 0), "charge", "find the customer of INV-2026-0434"},
		{"its subscription", fault(testsupport.Query, "subscriptions", 0), "charge",
			"find the subscription of INV-2026-0434"},
		{"the method", fault(testsupport.Query, "payment_methods", 0), "charge", "find the method autopay charges"},
		{"others on their way", fault(testsupport.Query, "payment_tries", 0), "charge", "find the payments on their way"},
		{"holding it while one can't be called off", fault(testsupport.Update, "invoices", 0), "left", "hold invoice"},
		{"the tries made", fault(testsupport.Query, "payment_tries", 1), "charge", "find autopay's tries at invoice"},
		{"sending one again", fault(testsupport.Update, "payment_tries", 0), "again", "send try"},
		{"writing the try", fault(testsupport.Create, "payment_tries", 0), "charge", "write autopay's try down"},
		{"what it is for", fault(testsupport.Create, "payment_try_invoices", 0), "charge",
			"write down what autopay's try is for"},
		{"holding the invoice", fault(testsupport.Update, "invoices", 0), "charge", "hold invoice"},
		{"holding it while it clears", fault(testsupport.Update, "invoices", 0), "clearing", "hold invoice"},
		{"holding it while payments wait", fault(testsupport.Update, "invoices", 0), "not ready", "hold invoice"},
		{"holding it while the provider works", fault(testsupport.Update, "invoices", 0), "working", "hold invoice"},
		{"keeping a bank charge", fault(testsupport.Update, "invoices", 2), "bank", "keep where autopay is with invoice"},
		{"keeping it given up", fault(testsupport.Update, "invoices", 1), "give up", "keep where autopay is with invoice"},
		{"stopping a dayless invoice", fault(testsupport.Update, "invoices", 0), "dayless", "stop autopay charging invoice"},
		{"the invoice charged", fault(testsupport.Query, "invoices", 4), "charge", "find the invoice autopay's try"},
		{"keeping it charged", fault(testsupport.Update, "invoices", 2), "charge", "keep where autopay is with invoice"},
		{"locking the customer declined", fault(testsupport.Query, "customers", 1), "decline",
			"find the customer of invoice"},
		{"keeping it declined", fault(testsupport.Update, "invoices", 1), "decline", "keep where autopay is with invoice"},
		{"the trail of the decline", fault(testsupport.Create, "activity", 0), "decline", "record payments.autopay_declined"},
		{"keeping it to approve", fault(testsupport.Update, "invoices", 1), "approve",
			"keep where autopay is with invoice"},
		{"the customer to approve it", fault(testsupport.Query, "customers", 1), "approve",
			"find the customer of invoice"},
		{"the trail of one to approve", fault(testsupport.Create, "activity", 0), "approve",
			"record payments.autopay_declined"},
		{"the days tried", fault(testsupport.Query, "payment_tries", 3), "decline", "find autopay's tries at invoice"},
		{"its link", fault(testsupport.Create, "document_links", 0), "decline", "link"},
		{"its email", fault(testsupport.Create, "emails", 0), "decline", "email"},
		{"pausing autopay", fault(testsupport.Update, "customers", 0), "give up", "stop autopay for customer"},
		{"locking the subscription", fault(testsupport.Query, "subscriptions", 1), "give up", "lock subscription"},
		{"pausing the subscription", fault(testsupport.Update, "subscriptions", 0), "give up", "pause subscription"},
		{"the history of the pause", fault(testsupport.Create, "subscription_changes", 0), "give up",
			"write subscription"},
		{"the trail of the pause", fault(testsupport.Create, "activity", 1), "give up", "record subscriptions.paused"},
		{"the trail of giving up", fault(testsupport.Create, "activity", 2), "give up",
			"record payments.autopay_gave_up"},
		{"the customer's email", fault(testsupport.Create, "emails", 0), "give up", "email"},
		{"the staff", fault(testsupport.Query, "staff", 0), "give up", "find the staff to tell"},
		{"the days tried for staff", fault(testsupport.Query, "payment_tries", 4), "give up",
			"find autopay's tries at invoice"},
		{"the staff's email", fault(testsupport.Create, "emails", 1), "give up", "email"},
		{"the last try", fault(testsupport.Query, "payment_tries", 0), "cut", "find autopay's last try at invoice"},
		{"stopping", fault(testsupport.Update, "invoices", 0), "stop", "stop autopay charging invoice"},
		{"holding it out of reach", fault(testsupport.Update, "invoices", 1), "unreachable", "hold invoice"},
		{"giving up the try", fault(testsupport.Update, "payment_tries", 0), "unanswered", "give up try"},
		{"asking: the invoice", fault(testsupport.Query, "invoices", 1), "ask", "lock invoice INV-2026-0434"},
		{"asking: the customer", fault(testsupport.Query, "customers", 0), "ask", "find the customer of INV-2026-0434"},
		{"asking: the last try", fault(testsupport.Query, "payment_tries", 0), "ask",
			"find autopay's last try at invoice"},
		{"asking: the email", fault(testsupport.Create, "emails", 0), "ask", "email"},
		{"asking: the trail", fault(testsupport.Create, "activity", 0), "ask", "record payments.autopay_asked"},
		{"trying now: the invoice", fault(testsupport.Query, "invoices", 0), "try now", "find invoice INV-2026-0434"},
		{"before: the invoices", fault(testsupport.Query, "invoices", 1), "before",
			"find the invoices autopay charges on 2026-12-08"},
		{"before: the invoice", fault(testsupport.Query, "invoices", 2), "before", "find invoice"},
		{"before: its customer", fault(testsupport.Query, "customers", 1), "before", "find the customer of invoice"},
		{"before: its method", fault(testsupport.Query, "payment_methods", 1), "before", "find the method"},
		{"before: its link", fault(testsupport.Create, "document_links", 0), "before", "link"},
		{"before: its email", fault(testsupport.Create, "emails", 0), "before", "email"},
		{"before: the run's customer", fault(testsupport.Query, "customers", 2), "before", "find customer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			s := steps[tt.step]
			method, token := models.MethodCard, card(s.number)
			if s.number == "" {
				method, token = models.MethodBankAccount, account(accountClears)
			}
			svc, _, _, _ := w.autopaid(t, stand(), method, token)
			w.staffed(t)
			if s.setup != nil {
				s.setup(w, svc)
			}
			testsupport.Fail(t, w.db, tt.fault)
			err := s.step(w, svc)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
		})
	}
}
