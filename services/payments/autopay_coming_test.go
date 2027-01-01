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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// Autopay's next try is the soonest of the days set on the invoices it waits
// to charge or is retrying, and of the days it charges runs to come; a day
// gone by is today's. An invoice of a customer whose autopay is off, of a
// subscription it no longer charges, one with no try left, one paid, and
// one a bank payment is clearing for all of, have none: autopay will not
// try them. Nor has a run to come of a customer whose saved method autopay
// would not charge, or while its provider takes no payments, as Emails'
// Coming up leaves them out: another's after it is the day.
func TestAutopaysNextTry(t *testing.T) {
	// The world's invoice waits to be charged today, 2026-12-08, and the days
	// after a declined try are 3, 7 and 14.
	type change = func(*testing.T, *world, models.Customer, models.Invoice)
	invoice := func(values map[string]any) change {
		return func(t *testing.T, w *world, _ models.Customer, inv models.Invoice) {
			if err := w.db.Model(&inv).Updates(values).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	retrying := func(tries int) map[string]any {
		return map[string]any{
			"autopay_state": models.AutopayRetrying, "autopay_tries": tries, "autopay_first_on": "2026-12-08",
			"autopay_last_on": "2026-12-08",
		}
	}
	charged := invoice(map[string]any{"autopay_state": models.AutopayCharged})
	// runs are the first charges of runs to come that a test gives.
	type runs = func(*testing.T, *world, models.Customer, models.Invoice) []payments.ComingCharge
	// of are those of the customer's subscription on the days given.
	of := func(days ...string) runs {
		return func(_ *testing.T, _ *world, c models.Customer, inv models.Invoice) []payments.ComingCharge {
			var out []payments.ComingCharge
			for _, on := range days {
				out = append(out, payments.ComingCharge{
					CustomerID: c.ID, SubscriptionID: *inv.SubscriptionID, Name: "Managed IT", RunOn: on, On: on,
				})
			}
			return out
		}
	}
	tests := []struct {
		name    string
		change  change
		runs    runs
		keyless bool
		want    string
	}{
		{"an invoice waiting for today", nil, nil, false, "2026-12-08"},
		{"an invoice waiting for its day", invoice(map[string]any{"autopay_on": "2026-12-20"}), nil, false,
			"2026-12-20"},
		{"a day gone by", invoice(map[string]any{"autopay_on": "2026-12-01"}), nil, false, "2026-12-08"},
		{"an invoice autopay is retrying", invoice(retrying(1)), nil, false, "2026-12-11"},
		{"a run to come charged sooner", invoice(map[string]any{"autopay_on": "2026-12-20"}), of("2026-12-10"),
			false, "2026-12-10"},
		{"a run to come charged later", invoice(map[string]any{"autopay_on": "2026-12-20"}), of("2027-01-01"),
			false, "2026-12-20"},
		{"a run to come alone", charged, of("2027-01-01"), false, "2027-01-01"},
		{"no try left", invoice(retrying(4)), nil, false, ""},
		{"an invoice paid", invoice(map[string]any{"status": models.InvoicePaid}), nil, false, ""},
		{"a bank payment clearing for all of it", invoice(map[string]any{"amount_clearing": 125000}), nil, false,
			""},
		{"a subscription autopay no longer charges", func(t *testing.T, w *world, _ models.Customer, inv models.Invoice) {
			if err := w.db.Model(&models.Subscription{}).Where("id = ?", *inv.SubscriptionID).
				Update("charge_itself", false).Error; err != nil {
				t.Fatal(err)
			}
		}, nil, false, ""},
		{"a customer whose autopay is off", func(t *testing.T, w *world, c models.Customer, _ models.Invoice) {
			if err := w.db.Model(&c).Update("autopay", models.AutopayOff).Error; err != nil {
				t.Fatal(err)
			}
		}, nil, false, ""},
		{"a run to come of a method autopay would not charge", func(t *testing.T, w *world, c models.Customer,
			inv models.Invoice,
		) {
			charged(t, w, c, inv)
			w.rules.v.Autopay.BankAccounts = false
			if err := w.db.Model(&models.PaymentMethod{}).Where("id = ?", *c.AutopayMethodID).
				Update("kind", models.MethodBankAccount).Error; err != nil {
				t.Fatal(err)
			}
		}, of("2027-01-01"), false, ""},
		{"a run to come while its provider takes no payments", charged, of("2027-01-01"), true, ""},
		{"a run autopay would not charge, then one it would", invoice(map[string]any{"autopay_on": "2026-12-20"}),
			func(t *testing.T, w *world, c models.Customer, inv models.Invoice) []payments.ComingCharge {
				// Kestrel Law's autopay charges a method no longer saved.
				kestrel := w.customer(t, "Kestrel Law", "USD")
				sub := w.subscribe(t, kestrel, "Bookkeeping", models.SubscriptionActive)
				if err := w.db.Model(&kestrel).Updates(map[string]any{
					"autopay": models.AutopayOn, "autopay_method_id": *c.AutopayMethodID + 1000,
				}).Error; err != nil {
					t.Fatal(err)
				}
				if err := w.db.Model(&sub).Update("charge_itself", true).Error; err != nil {
					t.Fatal(err)
				}
				return append([]payments.ComingCharge{{
					CustomerID: kestrel.ID, SubscriptionID: sub.ID, Name: "Bookkeeping", RunOn: "2026-12-10",
					On: "2026-12-10",
				}}, of("2026-12-15")(t, w, c, inv)...)
			}, false, "2026-12-15"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, harbor, _, inv := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			if tt.change != nil {
				tt.change(t, w, harbor, inv)
			}
			var firsts []payments.ComingCharge
			if tt.runs != nil {
				firsts = tt.runs(t, w, harbor, inv)
			}
			if tt.keyless {
				keyless := stand()
				keyless.ready = false
				svc = paying(t, w, keyless)
			}
			svc.ChargeWith(payments.Charging{Coming: coming{firsts: firsts}})
			got, err := svc.NextTry(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Autopay's next try that cannot be read fails, saying what was being done.
func TestAutopaysNextTryThatFails(t *testing.T) {
	trouble := errors.New("the runs could not be read")
	// sooner is the first charge of a run to come before the invoice's day,
	// whose customer is looked up.
	sooner := []payments.ComingCharge{{CustomerID: 1, SubscriptionID: 1, Name: "Managed IT", RunOn: "2026-12-01",
		On: "2026-12-01"}}
	tests := []struct {
		name   string
		fault  *testsupport.Fault
		coming coming
		says   string
	}{
		{"the invoices", &testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, coming{},
			"find the invoices autopay charges"},
		{"their customers", &testsupport.Fault{Op: testsupport.Query, Table: "customers"}, coming{},
			"find the customers autopay charges"},
		{"the methods", &testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, coming{},
			"find the method autopay charges"},
		{"the runs to come", nil, coming{firstErr: trouble}, trouble.Error()},
		{"the customer of a run to come", &testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1},
			coming{firsts: sooner}, "find customer 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			svc, _, _, _ := w.autopaid(t, stand(), models.MethodCard, card(cardPays))
			svc.ChargeWith(payments.Charging{Coming: tt.coming})
			if tt.fault != nil {
				testsupport.Fail(t, w.db, *tt.fault)
			}
			if _, err := svc.NextTry(t.Context()); err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}

// comingUp is what a test of what is coming up asks about: the world, the
// service, the customer, the subscription autopay charges and the invoice it
// waits to charge, as autopaid makes them; the runs to come the test says
// autopay charges; and the last day whose charges are made, when the test
// says.
type comingUp struct {
	w    *world
	svc  *payments.Service
	c    models.Customer
	sub  uint64
	inv  models.Invoice
	runs []payments.ComingCharge
	done string
}

// change changes the invoice autopay waits to charge.
func (u *comingUp) change(t *testing.T, values map[string]any) {
	t.Helper()
	if err := u.w.db.Model(&u.inv).Updates(values).Error; err != nil {
		t.Fatal(err)
	}
}

// set sets a column of the customer's row in table, or of the
// subscription's in subscriptions.
func (u *comingUp) set(t *testing.T, table, column string, value any) {
	t.Helper()
	id := u.c.ID
	if table == "subscriptions" {
		id = u.sub
	}
	if err := u.w.db.Table(table).Where("id = ?", id).Update(column, value).Error; err != nil {
		t.Fatal(err)
	}
}

// run is a run to come of the customer's subscription on the day on, charged
// that day.
func (u *comingUp) run(on string, amount int64) payments.ComingCharge {
	return payments.ComingCharge{
		CustomerID: u.c.ID, SubscriptionID: u.sub, Name: "Managed IT", RunOn: on, Month: "December",
		Amount: amount, Currency: "USD", On: on,
	}
}

// comingWorld is Harbor Pine Dental on autopay, charging method, as
// autopaid makes them, and a test's changes to it; the service is asked as
// the changes leave it, autopay's work done through the day done when a test
// sets it.
func comingWorld(t *testing.T, method, token string, change func(*testing.T, *comingUp)) *comingUp {
	t.Helper()
	w := newWorld(t)
	svc, harbor, _, inv := w.autopaid(t, stand(), method, token)
	u := &comingUp{w: w, svc: svc, c: harbor, sub: *inv.SubscriptionID, inv: inv}
	if change != nil {
		change(t, u)
	}
	if u.done != "" {
		l := newLooks()
		l.autopay = &models.JobRun{Name: jobs.Autopay, DoneThrough: u.done}
		u.svc = working(t, w, stand(), l)
	}
	u.svc.ChargeWith(payments.Charging{Coming: coming{runs: u.runs}})
	return u
}

// utc is the moment, as the tests write it.
func utc(at time.Time) string { return at.UTC().Format("Jan 2 15:04") }

// Autopay's tries to come are at each invoice it waits to charge or is
// retrying, on its day at 7:00 in New York, or now once the day has come, or
// when an invoice held is let go; and at the invoice of each run to come its
// customer's autopay charges; within 14 days. Each sends its receipt when it
// goes through, to each address the customer's receipts go to, or for a bank
// account the word its payment started, to each address their invoices go
// to; and a notice when declined, while Settings › Autopay says so. A try
// that would send nothing, or that autopay will not make, is left out.
func TestAutopaysTriesComing(t *testing.T) {
	invoice := func(values map[string]any) func(*testing.T, *comingUp) {
		return func(t *testing.T, u *comingUp) { u.change(t, values) }
	}
	charged := map[string]any{"autopay_state": models.AutopayCharged}
	runs := func(runs ...func(*comingUp) payments.ComingCharge) func(*testing.T, *comingUp) {
		return func(t *testing.T, u *comingUp) {
			u.change(t, charged)
			for _, r := range runs {
				u.runs = append(u.runs, r(u))
			}
		}
	}
	on := func(day string, amount int64) func(*comingUp) payments.ComingCharge {
		return func(u *comingUp) payments.ComingCharge { return u.run(day, amount) }
	}
	tests := []struct {
		name   string
		method string
		change func(*testing.T, *comingUp)
		want   []string
	}{
		{"an invoice waiting for today", models.MethodCard, nil,
			[]string{"INV-2026-0434 Dec 8 20:00: 1 email, notice"}},
		{"before autopay's hour", models.MethodCard, func(t *testing.T, u *comingUp) {
			u.w.clock = time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)
		}, []string{"INV-2026-0434 Dec 8 12:00: 1 email, notice"}},
		{"before the time set", models.MethodCard, func(_ *testing.T, u *comingUp) {
			u.w.rules.v.Server.AutopayAt = "18:30"
		}, []string{"INV-2026-0434 Dec 8 23:30: 1 email, notice"}},
		{"beyond 14 days at the time set", models.MethodCard, func(t *testing.T, u *comingUp) {
			invoice(map[string]any{"autopay_on": "2026-12-22"})(t, u)
			u.w.rules.v.Server.AutopayAt = "18:30"
		}, nil},
		{"its day to come", models.MethodCard, invoice(map[string]any{"autopay_on": "2026-12-12"}),
			[]string{"INV-2026-0434 Dec 12 12:00: 1 email, notice"}},
		{"the last day in sight", models.MethodCard, invoice(map[string]any{"autopay_on": "2026-12-22"}),
			[]string{"INV-2026-0434 Dec 22 12:00: 1 email, notice"}},
		{"beyond 14 days", models.MethodCard, invoice(map[string]any{"autopay_on": "2026-12-23"}), nil},
		{"held a while", models.MethodCard,
			invoice(map[string]any{"autopay_held_until": now.Add(10 * time.Minute)}),
			[]string{"INV-2026-0434 Dec 8 20:10: 1 email, notice"}},
		{"retrying", models.MethodCard, invoice(map[string]any{
			"autopay_state": models.AutopayRetrying, "autopay_tries": 1, "autopay_first_on": "2026-12-08",
			"autopay_last_on": "2026-12-08",
		}), []string{"INV-2026-0434 Dec 11 12:00: 1 email, notice"}},
		{"its customer's autopay off", models.MethodCard, func(t *testing.T, u *comingUp) {
			u.set(t, "customers", "autopay", models.AutopayOff)
		}, nil},
		{"a bank account", models.MethodBankAccount, nil,
			[]string{"INV-2026-0434 Dec 8 20:00: 1 email, bank, notice"}},
		{"no receipt, but a notice", models.MethodCard, func(t *testing.T, u *comingUp) {
			u.set(t, "customers", "send_to", "[]")
			if err := u.w.db.Model(&models.Membership{}).Where("customer_id = ?", u.c.ID).
				Update("receipts_off", true).Error; err != nil {
				t.Fatal(err)
			}
		}, []string{"INV-2026-0434 Dec 8 20:00: 0 emails, notice"}},
		{"neither", models.MethodCard, func(t *testing.T, u *comingUp) {
			u.w.rules.v.Autopay.EmailFailed = false
			if err := u.w.db.Model(&models.Membership{}).Where("customer_id = ?", u.c.ID).
				Update("receipts_off", true).Error; err != nil {
				t.Fatal(err)
			}
		}, nil},
		{"no notice", models.MethodCard, func(t *testing.T, u *comingUp) { u.w.rules.v.Autopay.EmailFailed = false },
			[]string{"INV-2026-0434 Dec 8 20:00: 1 email"}},
		{"runs to come", models.MethodCard,
			runs(on("2026-12-15", 125000), on("2026-12-23", 125000), on("2026-12-10", 125000)),
			[]string{
				"Managed IT of Dec 10 Dec 10 12:00: 1 email, notice", "Managed IT of Dec 15 Dec 15 12:00: 1 email, notice",
			}},
		{"a run of nothing", models.MethodCard, runs(on("2026-12-15", 0)), nil},
		{"a run its subscription no longer charges", models.MethodCard, func(t *testing.T, u *comingUp) {
			runs(on("2026-12-15", 125000))(t, u)
			u.set(t, "subscriptions", "charge_itself", false)
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := card(cardPays)
			if tt.method == models.MethodBankAccount {
				token = account(accountClears)
			}
			u := comingWorld(t, tt.method, token, tt.change)
			got, err := u.svc.TriesComing(t.Context(), 14*24*time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, try := range got {
				what := ""
				if try.Invoice != nil {
					what = *try.Invoice.Number
				} else {
					what = try.Run.Name + " of " + dayAsSaid(try.Run.RunOn)
				}
				line := fmt.Sprintf("%s %s: %d email", what, utc(try.At), try.Emails)
				if try.Emails != 1 {
					line += "s"
				}
				if try.Bank {
					line += ", bank"
				}
				if try.Notice {
					line += ", notice"
				}
				if try.Customer.ID != u.c.ID {
					t.Errorf("%s is %s's", line, try.Customer.Name)
				}
				said = append(said, line)
			}
			if strings.Join(said, "; ") != strings.Join(tt.want, "; ") {
				t.Errorf("got %q, want %q", said, tt.want)
			}
		})
	}

	t.Run("while the provider takes no payments", func(t *testing.T) {
		u := comingWorld(t, models.MethodCard, card(cardPays), nil)
		keyless := stand()
		keyless.ready = false
		got, err := paying(t, u.w, keyless).TriesComing(t.Context(), 14*24*time.Hour)
		if err != nil || len(got) != 0 {
			t.Fatalf("got %+v, %v, want none", got, err)
		}
	})
}

// dayAsSaid writes a day as the tests' lines do: "Dec 15".
func dayAsSaid(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return d.Format("Jan 2")
}

// Autopay's tries to come that cannot be read fail, saying what was being
// done.
func TestAutopaysTriesComingThatFail(t *testing.T) {
	trouble := errors.New("the runs could not be read")
	charged := func(t *testing.T, u *comingUp) {
		u.change(t, map[string]any{"autopay_state": models.AutopayCharged})
		u.runs = []payments.ComingCharge{u.run("2026-12-15", 125000)}
	}
	tests := []struct {
		name   string
		change func(*testing.T, *comingUp)
		fault  *testsupport.Fault
		err    error
		says   string
	}{
		{"the invoices", nil, &testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, nil,
			"find the invoices autopay charges"},
		{"their customers", nil, &testsupport.Fault{Op: testsupport.Query, Table: "customers"}, nil,
			"find the customers autopay charges"},
		{"the methods", nil, &testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, nil,
			"find the method autopay charges"},
		{"the receipts' addresses", nil, &testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, nil,
			"read the customers' people"},
		{"the runs to come", charged, nil, trouble, trouble.Error()},
		{"a run's customer", charged, &testsupport.Fault{Op: testsupport.Query, Table: "customers"}, nil,
			"find customer"},
		{"a run's subscription", charged, &testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, nil,
			"find the subscription of"},
		{"a run's receipts' addresses", charged, &testsupport.Fault{Op: testsupport.Query, Table: "customer_people"},
			nil, "read the customers' people"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := comingWorld(t, models.MethodCard, card(cardPays), tt.change)
			u.svc.ChargeWith(payments.Charging{Coming: coming{runs: u.runs, err: tt.err}})
			if tt.fault != nil {
				testsupport.Fail(t, u.w.db, *tt.fault)
			}
			if _, err := u.svc.TriesComing(t.Context(), 14*24*time.Hour); err == nil ||
				!strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}

// The emails before autopay's charges to come go at 7:00 in New York on the
// day Settings › Autopay's days before each charge, a row for each day, or
// now for today's, until the day's first pass from 7:00 has sent them: one
// for each invoice waiting for its day and each run to come, to its
// customer, named once a day. A charge whose day has come too near, or whose
// email is beyond 14 days, autopay does not charge, or with the emails off,
// has none.
func TestTheEmailsBeforeAutopaysChargesComing(t *testing.T) {
	invoice := func(day string) func(*testing.T, *comingUp) {
		return func(t *testing.T, u *comingUp) { u.change(t, map[string]any{"autopay_on": day}) }
	}
	tests := []struct {
		name   string
		change func(*testing.T, *comingUp)
		want   []string
	}{
		{"a charge in three days", invoice("2026-12-11"),
			[]string{"Dec 8 20:00, charged Dec 11: Harbor Pine Dental, 1 email"}},
		{"before autopay's hour", func(t *testing.T, u *comingUp) {
			invoice("2026-12-11")(t, u)
			u.w.clock = time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)
		}, []string{"Dec 8 12:00, charged Dec 11: Harbor Pine Dental, 1 email"}},
		{"once today's have gone", func(t *testing.T, u *comingUp) {
			invoice("2026-12-11")(t, u)
			u.done = "2026-12-08"
		}, nil},
		{"today's, when a pass before 7:00 went", func(t *testing.T, u *comingUp) {
			invoice("2026-12-11")(t, u)
			u.done = "2026-12-07"
		}, []string{"Dec 8 20:00, charged Dec 11: Harbor Pine Dental, 1 email"}},
		{"before the time set", func(t *testing.T, u *comingUp) {
			invoice("2026-12-11")(t, u)
			u.w.rules.v.Server.AutopayAt = "18:30"
		}, []string{"Dec 8 23:30, charged Dec 11: Harbor Pine Dental, 1 email"}},
		{"once today's have gone, their time moved to later since", func(t *testing.T, u *comingUp) {
			invoice("2026-12-11")(t, u)
			u.done, u.w.rules.v.Server.AutopayAt = "2026-12-08", "18:30"
		}, nil},
		{"a charge in a week", invoice("2026-12-15"),
			[]string{"Dec 12 12:00, charged Dec 15: Harbor Pine Dental, 1 email"}},
		{"the last in sight", invoice("2026-12-25"),
			[]string{"Dec 22 12:00, charged Dec 25: Harbor Pine Dental, 1 email"}},
		{"beyond 14 days", invoice("2026-12-26"), nil},
		{"too near", invoice("2026-12-10"), nil},
		{"with a run the same day", func(t *testing.T, u *comingUp) {
			invoice("2026-12-15")(t, u)
			u.runs = []payments.ComingCharge{u.run("2026-12-15", 125000), u.run("2026-12-20", 125000)}
		}, []string{
			"Dec 12 12:00, charged Dec 15: Harbor Pine Dental, 2 emails",
			"Dec 17 12:00, charged Dec 20: Harbor Pine Dental, 1 email",
		}},
		{"its customer's autopay off", func(t *testing.T, u *comingUp) {
			invoice("2026-12-15")(t, u)
			u.runs = []payments.ComingCharge{u.run("2026-12-20", 125000)}
			u.set(t, "customers", "autopay", models.AutopayOff)
		}, nil},
		{"the emails off", func(t *testing.T, u *comingUp) {
			invoice("2026-12-15")(t, u)
			u.w.rules.v.Autopay.EmailBefore = false
		}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := comingWorld(t, models.MethodCard, card(cardPays), tt.change)
			got, err := u.svc.BeforeComing(t.Context(), 14*24*time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, b := range got {
				var names []string
				for _, c := range b.Customers {
					names = append(names, c.Name)
				}
				line := fmt.Sprintf("%s, charged %s: %s, %d email", utc(b.At), dayAsSaid(b.On), strings.Join(names, ", "),
					b.Emails)
				if b.Emails != 1 {
					line += "s"
				}
				said = append(said, line)
			}
			if strings.Join(said, "; ") != strings.Join(tt.want, "; ") {
				t.Errorf("got %q, want %q", said, tt.want)
			}
		})
	}

	t.Run("no day in sight", func(t *testing.T) {
		u := comingWorld(t, models.MethodCard, card(cardPays), func(t *testing.T, u *comingUp) {
			u.change(t, map[string]any{"autopay_on": "2026-12-11"})
			u.done = "2026-12-08"
		})
		got, err := u.svc.BeforeComing(t.Context(), time.Hour)
		if err != nil || len(got) != 0 {
			t.Fatalf("got %+v, %v, want none", got, err)
		}
	})
}

// The emails before autopay's charges to come that cannot be read fail,
// saying what was being done.
func TestTheEmailsBeforeAutopaysChargesComingThatFail(t *testing.T) {
	trouble := errors.New("the runs could not be read")
	invoice := func(t *testing.T, u *comingUp) { u.change(t, map[string]any{"autopay_on": "2026-12-15"}) }
	runs := func(t *testing.T, u *comingUp) {
		u.change(t, map[string]any{"autopay_state": models.AutopayCharged})
		u.runs = []payments.ComingCharge{u.run("2026-12-15", 125000)}
	}
	tests := []struct {
		name   string
		change func(*testing.T, *comingUp)
		fault  *testsupport.Fault
		err    error
		says   string
	}{
		{"the invoices", invoice, &testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, nil,
			"find the invoices autopay charges from 2026-12-11"},
		{"an invoice's customer", invoice, &testsupport.Fault{Op: testsupport.Query, Table: "customers"}, nil,
			"find the customer of invoice"},
		{"an invoice's method", invoice, &testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"}, nil,
			"find the method autopay charges"},
		{"the runs to come", runs, nil, trouble, trouble.Error()},
		{"a run's customer", runs, &testsupport.Fault{Op: testsupport.Query, Table: "customers"}, nil,
			"find customer"},
		{"a run's subscription", runs, &testsupport.Fault{Op: testsupport.Query, Table: "subscriptions"}, nil,
			"find the subscription of"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := comingWorld(t, models.MethodCard, card(cardPays), tt.change)
			u.svc.ChargeWith(payments.Charging{Coming: coming{runs: u.runs, err: tt.err}})
			if tt.fault != nil {
				testsupport.Fail(t, u.w.db, *tt.fault)
			}
			if _, err := u.svc.BeforeComing(t.Context(), 14*24*time.Hour); err == nil ||
				!strings.Contains(err.Error(), tt.says) {
				t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
