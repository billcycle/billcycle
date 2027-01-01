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

package invoices_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// onAutopay turns c's autopay on with a Visa card, charging a subscription
// of theirs to Website care, as the portal and the subscription's editor
// leave it.
func (w *world) onAutopay(t *testing.T, c *models.Customer) {
	t.Helper()
	w.charges(t, c, models.MethodCard, models.ChargeOnIssued)
	w.subscribe(t, c)
}

// subscribe gives c a subscription to Website care that charges itself.
func (w *world) subscribe(t *testing.T, c *models.Customer) {
	t.Helper()
	if err := w.db.Create(&models.Subscription{
		CustomerID: c.ID, Name: "Website care", Status: models.SubscriptionActive, Currency: c.Currency,
		EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, StartsOn: "2027-01-01", TermsDays: 30,
		SendItself: true, ChargeItself: true, Amount: 90000, Monthly: 90000, CreatedBy: "Sam Ortiz",
		CreatedAt: w.clock, UpdatedAt: w.clock,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

// A reminder before an invoice is due, to a customer whose autopay pays a
// subscription of theirs, names the card autopay charges, which the email
// says pays the subscription, as the drawing's does, while the invoice can
// be paid online and is not one autopay is to charge; the email Coming up
// opens says so too. The overdue email after the due date does not, nor
// does a reminder while autopay is off, or while Settings keeps autopay from
// the bank account they chose.
func TestARemindersSaysWhatAutopayPays(t *testing.T) {
	const card, bank = models.MethodCard, models.MethodBankAccount
	tests := []struct {
		name string
		// charges is the kind autopay charges, "" for a customer not on
		// autopay.
		charges string
		trying  bool
		online  bool
		want    any
	}{
		{"on autopay", card, false, true, "Visa ••4242"},
		{"an invoice autopay is to charge", card, true, true, nil},
		{"nothing payable online", card, false, false, nil},
		{"autopay off", "", false, true, nil},
		{"a bank account Settings leaves out", bank, false, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := reminding(t)
			w.rules.v.LateFees.SkipAutopay = false
			online := &paysOnline{Service: w.payments}
			if tt.online {
				online.now = &models.SentPaying{Site: "billing.example", Methods: []string{models.MethodCard}, FeeRate: 3000}
			}
			w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending,
				invoices.Options{Now: func() time.Time { return w.clock }, Paying: online}, testsupport.Logger())
			c := w.fields(t)
			if tt.charges != "" {
				w.charges(t, c, tt.charges, models.ChargeOnIssued)
				w.subscribe(t, c)
			}
			soon := w.owing(t, c, "Due in three days", "2026-12-11", []string{"billing@kestrel.example"})
			late := w.owing(t, c, "Three days late", "2026-12-05", []string{"billing@kestrel.example"})
			if tt.trying {
				w.autopayAt(t, soon, models.AutopayWaiting)
			}

			coming, err := w.svc.ComingReminder(t.Context(), *soon.Invoice.Number, "2026-12-08", 14*24*time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			if got := coming.Message.Params["autopay"]; got != tt.want {
				t.Errorf("Coming up's reminder says autopay charges %v, want %v", got, tt.want)
			}
			w.remindDue(t, 2)
			for _, m := range w.reminders(t) {
				want := tt.want
				if m.Params["number"] == *late.Invoice.Number {
					want = nil
				}
				if got := m.Params["autopay"]; got != want {
					t.Errorf("the %s of %s says autopay charges %v, want %v", m.Template, m.Params["number"], got, want)
				}
			}
		})
	}
}

// A reminder that cannot read what autopay pays is not sent.
func TestARemindThatCannotReadAutopay(t *testing.T) {
	w := reminding(t)
	online := &paysOnline{Service: w.payments,
		now: &models.SentPaying{Site: "billing.example", Methods: []string{models.MethodCard}}}
	w.svc = invoices.New(w.db, w.rules, w.taxes, w.sending,
		invoices.Options{Now: func() time.Time { return w.clock }, Paying: online}, testsupport.Logger())
	c := w.fields(t)
	w.onAutopay(t, c)
	soon := w.owing(t, c, "Due in three days", "2026-12-11", []string{"billing@kestrel.example"})
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"})
	if _, err := w.svc.ComingReminder(t.Context(), *soon.Invoice.Number, "2026-12-08", 14*24*time.Hour); !errors.Is(err,
		testsupport.ErrInjected) || !strings.Contains(err.Error(), "find the method autopay charges") {
		t.Errorf("ComingReminder = %v, want the failure", err)
	}
	if n, err := w.svc.RemindDue(t.Context()); n != 0 || !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("RemindDue = %d, %v; want the failure", n, err)
	}
	if got := w.reminders(t); len(got) != 0 {
		t.Errorf("reminded all the same: %+v", got)
	}
}
