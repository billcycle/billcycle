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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// charges saves c a method of kind and has their autopay on, charging it on
// the day chargeOn says, as the portal leaves it; and returns the method.
func (w *world) charges(t *testing.T, c *models.Customer, kind, chargeOn string) models.PaymentMethod {
	t.Helper()
	m := models.PaymentMethod{
		CustomerID: c.ID, Provider: "stripe", ProviderMethod: "pm_" + c.Slug, ProviderCustomer: "cus_" + c.Slug,
		Kind: kind, SavedBy: c.Contact, CreatedAt: w.clock,
	}
	switch kind {
	case models.MethodCard:
		m.CardBrand, m.Last4, m.ExpMonth, m.ExpYear = "visa", "4242", 8, 2028
	case models.MethodBankAccount:
		m.BankName, m.Last4 = "Chase", "6789"
	}
	if err := w.db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(c).Updates(map[string]any{
		"autopay": models.AutopayOn, "autopay_method_id": m.ID, "autopay_charge_on": chargeOn,
	}).Error; err != nil {
		t.Fatal(err)
	}
	return m
}

// A draft made by hand that staff ticked to be charged by autopay, as its
// customer agreed, waits for autopay once sent while their autopay is on: on
// the day it is sent, or on its due date for a customer charged then, as a
// subscription's run does. One not ticked, and one sent after their autopay
// was paused, waiting for another method, are paid by hand; so is one sent
// while Settings keeps autopay from the method they chose, and one that does
// not take the way that method pays.
func TestADraftAutopayCharges(t *testing.T) {
	const card, bank = models.MethodCard, models.MethodBankAccount
	tests := []struct {
		name, kind, chargeOn string
		ticked               bool
		autopay              string
		// banks is whether Settings › Autopay lets autopay charge bank
		// accounts.
		banks bool
		// off is a way to pay the invoice does not take.
		off       string
		on, state string
	}{
		{"charged when sent", card, models.ChargeOnIssued, true, models.AutopayOn, false, "", today, models.AutopayWaiting},
		{"charged when due", card, models.ChargeOnDue, true, models.AutopayOn, false, "", "2026-12-23", models.AutopayWaiting},
		{"not ticked", card, models.ChargeOnIssued, false, models.AutopayOn, false, "", "", ""},
		{"autopay paused", card, models.ChargeOnIssued, true, models.AutopayPaused, false, "", "", ""},
		{"a bank account", bank, models.ChargeOnIssued, true, models.AutopayOn, true, "", today, models.AutopayWaiting},
		{"a bank account Settings leaves out", bank, models.ChargeOnIssued, true, models.AutopayOn, false, "", "", ""},
		{"not paid by card", card, models.ChargeOnIssued, true, models.AutopayOn, false, card, "", ""},
		{"not paid from a bank account", card, models.ChargeOnIssued, true, models.AutopayOn, false, bank, today,
			models.AutopayWaiting},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.v.Autopay.BankAccounts = tt.banks
			w.vermont(t)
			w.product(t, "design-day", "Design, one day", 120000, false)
			c := w.customer(t, "Kestrel Law", "Burlington", "VT")
			w.charges(t, c, tt.kind, tt.chargeOn)
			in := redesign(c)
			in.Autopay = &tt.ticked
			if tt.off != "" {
				in.WaysOff = []string{tt.off}
			}
			d := w.make(t, in)
			if d.Invoice.AutopayAgreed != tt.ticked {
				t.Fatalf("the draft keeps autopay %t", d.Invoice.AutopayAgreed)
			}
			if tt.autopay != models.AutopayOn {
				if err := w.db.Model(c).Update("autopay", tt.autopay).Error; err != nil {
					t.Fatal(err)
				}
			}
			sent := w.send(t, d, "billing@kestrel.example").Invoice
			if sent.AutopayOn != tt.on || sent.AutopayState != tt.state || sent.AutopayAgreed != tt.ticked {
				t.Errorf("sent on autopay %q from %q, agreed %t", sent.AutopayState, sent.AutopayOn, sent.AutopayAgreed)
			}
		})
	}
}

// The tick is kept with the draft until it is changed: a save that leaves it
// out keeps it, and one that says otherwise changes it. Ticked while the
// customer's autopay is off, it is refused under the field, as only their
// agreement lets autopay charge them; their autopay paused, waiting for
// another method, still charges what it is ticked for once it has one.
func TestTheAutopayTickOnADraft(t *testing.T) {
	w := newWorld(t)
	w.vermont(t)
	w.product(t, "design-day", "Design, one day", 120000, false)
	c := w.customer(t, "Kestrel Law", "Burlington", "VT")
	w.charges(t, c, models.MethodCard, models.ChargeOnIssued)
	yes, no := true, false
	in := redesign(c)
	in.Autopay = &yes
	id := w.make(t, in).Invoice.ID

	// The unticking save changes nothing else, so it is the tick that
	// makes it a change.
	in.Autopay = nil
	in.Title = "Website redesign, first half"
	kept, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil || !kept.Invoice.AutopayAgreed {
		t.Fatalf("left out, the tick is %+v (%v)", kept, err)
	}
	in.Autopay = &no
	unticked, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil || unticked.Invoice.AutopayAgreed {
		t.Fatalf("unticked, it is %+v (%v)", unticked, err)
	}
	// Ticking it again is a change of its own, though nothing else is.
	in.Autopay = &yes
	ticked, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil || !ticked.Invoice.AutopayAgreed {
		t.Fatalf("ticked again, it is %+v (%v)", ticked, err)
	}

	if err := w.db.Model(c).Update("autopay", models.AutopayPaused).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
		t.Errorf("ticked while autopay is paused: %v", err)
	}
	if err := w.db.Model(c).Update("autopay", models.AutopayOff).Error; err != nil {
		t.Fatal(err)
	}
	for name, save := range map[string]func() error{
		"made": func() error { _, err := w.svc.Create(t.Context(), sam, in); return err },
		"changed": func() error {
			_, err := w.svc.Change(t.Context(), sam, id, in)
			return err
		},
	} {
		e, field := refusal(t, save())
		if e.Code != apierr.CodeAutopayOff || field != "autopay" ||
			e.Message != "Autopay is off for Kestrel Law: they pay this invoice from the email or the portal." {
			t.Errorf("%s while autopay is off: %s %q under %q", name, e.Code, e.Message, field)
		}
	}
	// Left out, or unticked, it saves.
	for _, tick := range []*bool{nil, &no} {
		in.Autopay = tick
		if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
			t.Errorf("saved with autopay %v while it is off: %v", tick, err)
		}
	}
}

// waitingFor is a business that reminds and adds late fees, whose customer
// Kestrel Law chose the bank account their autopay charges: with an invoice
// due in three days, which autopay waits to charge, and one due 14 days ago,
// which it is trying again. It answers the customer and the two.
func waitingFor(t *testing.T) (*world, *models.Customer, []*invoices.Sent) {
	t.Helper()
	w := remindingFees(t)
	c := w.fields(t)
	w.charges(t, c, models.MethodBankAccount, models.ChargeOnDue)
	w.subscribe(t, c)
	to := []string{"billing@kestrel.example"}
	soon, late := w.owing(t, c, "Due in three days", "2026-12-11", to), w.owing(t, c, "Two weeks late", "2026-11-24", to)
	w.autopayAt(t, soon, models.AutopayWaiting)
	w.autopayAt(t, late, models.AutopayRetrying)
	return w, c, []*invoices.Sent{soon, late}
}

// madeBySubscription has the invoices with ids be of the one subscription
// there is, which charges itself or not, as staff turn it on and off.
func (w *world) madeBySubscription(t *testing.T, ids []uint64, itself bool) {
	t.Helper()
	var sub models.Subscription
	if err := w.db.Take(&sub).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&sub).Update("charge_itself", itself).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Invoice{}).Where("id IN ?", ids).Update("subscription_id", sub.ID).Error; err != nil {
		t.Fatal(err)
	}
}

// An invoice autopay waits to charge, or is trying again, reads everywhere as
// one to be paid by hand while Settings keeps autopay from the bank account
// its customer chose: on its own page, on the list, wherever it is looked up
// and on the portal's page. So it is reminded, before its due date and after,
// and takes its late fee, as any other does, as nothing else asks for the
// money. So does one whose subscription staff took off autopay. Its stored
// state stays as it was, so once Settings lets autopay charge the account
// again, or the subscription is put back, it waits for autopay as before.
func TestAnInvoiceAutopayNoLongerCharges(t *testing.T) {
	const waiting, retrying, stopped = models.AutopayWaiting, models.AutopayRetrying, models.AutopayStopped
	// byHand are the reminders to come of the two while they are paid by hand.
	byHand := []string{
		"2026-12-08T07:00 before 3, due 2026-12-11: Due in three days (1 emails)",
		"2026-12-08T07:00 after 14, due 2026-11-24: Two weeks late (1 emails)",
		"2026-12-14T07:00 after 3, due 2026-12-11: Due in three days (1 emails)",
		"2026-12-18T07:00 after 7, due 2026-12-11: Due in three days (1 emails)",
	}
	tests := []struct {
		name string
		// banks are what Settings › Autopay says, one after another, of
		// charging bank accounts; and itself, when the two are a
		// subscription's, whether that charges itself, one after another.
		banks  []bool
		itself []bool
		states []string
		coming []string
		// asked is how many of the two are reminded today, and fees how many
		// late fees are added.
		asked, fees int
	}{
		{"the setting on", []bool{true}, nil, []string{waiting, retrying}, []string{}, 0, 0},
		{"the setting off", []bool{false}, nil, []string{stopped, stopped}, byHand, 2, 1},
		{"off and on again", []bool{false, true}, nil, []string{waiting, retrying}, []string{}, 0, 0},
		{"a subscription's", []bool{true}, []bool{true}, []string{waiting, retrying}, []string{}, 0, 0},
		{"its subscription taken off autopay", []bool{true}, []bool{false}, []string{stopped, stopped}, byHand, 2, 1},
		{"taken off and put back", []bool{true}, []bool{false, true}, []string{waiting, retrying}, []string{}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, c, sent := waitingFor(t)
			for _, on := range tt.banks {
				w.rules.v.Autopay.BankAccounts = on
			}
			ids := []uint64{sent[0].Invoice.ID, sent[1].Invoice.ID}
			for _, on := range tt.itself {
				w.madeBySubscription(t, ids, on)
			}
			said := map[string][]string{}
			reads := func(where string, inv models.Invoice) {
				if said[where] == nil {
					said[where] = make([]string, len(ids))
				}
				said[where][slices.Index(ids, inv.ID)] = inv.AutopayState
			}
			for _, s := range sent {
				number := *s.Invoice.Number
				page, err := w.svc.Sent(t.Context(), number)
				if err != nil {
					t.Fatal(err)
				}
				reads("its page", page.Invoice)
				theirs, err := w.svc.PortalInvoice(t.Context(), *c, number)
				if err != nil {
					t.Fatal(err)
				}
				reads("the portal's page", theirs.Invoice)
				found, err := w.svc.Find(t.Context(), number, 5)
				if err != nil || len(found.Invoices) != 1 {
					t.Fatalf("Find(%s) = %+v, %v", number, found, err)
				}
				reads("the search", found.Invoices[0].Invoice)
			}
			list, _, err := w.svc.List(t.Context(), invoices.ListOptions{When: invoices.WhenAnyTime, Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			byIDs, err := w.svc.ByIDs(t.Context(), ids)
			if err != nil {
				t.Fatal(err)
			}
			for where, ls := range map[string][]invoices.Listed{"the list": list, "by its id": byIDs} {
				for _, l := range ls {
					reads(where, l.Invoice)
				}
			}
			for _, where := range []string{"its page", "the portal's page", "the search", "the list", "by its id"} {
				if !slices.Equal(said[where], tt.states) {
					t.Errorf("on %s, autopay is %q with the two, want %q", where, said[where], tt.states)
				}
			}

			coming, err := w.svc.RemindersComing(t.Context(), 14*24*time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			if rows := comingRows(w.svc, coming); !slices.Equal(rows, tt.coming) {
				t.Errorf("the reminders coming are %q, want %q", rows, tt.coming)
			}
			w.addFees(t, tt.fees)
			w.remindDue(t, tt.asked)

			kept := make([]string, len(ids))
			for i, id := range ids {
				var inv models.Invoice
				if err := w.db.Take(&inv, id).Error; err != nil {
					t.Fatal(err)
				}
				kept[i] = inv.AutopayState
			}
			if !slices.Equal(kept, []string{waiting, retrying}) {
				t.Errorf("the two are kept as %q, want as they were", kept)
			}
		})
	}
}

// Whatever reads where autopay stands with an invoice, unable to read the
// method it charges, fails, saying so, and sends nothing.
func TestWhereAutopayStandsCannotBeRead(t *testing.T) {
	tests := []struct {
		name string
		// after is how many times the method is read before the one that
		// fails.
		after int
		do    func(t *testing.T, w *world, c *models.Customer, sent []*invoices.Sent, draft uint64) error
	}{
		{"sending an invoice", 0, func(t *testing.T, w *world, _ *models.Customer, _ []*invoices.Sent, draft uint64) error {
			_, err := w.svc.Send(t.Context(), sam, draft, letter("billing@kestrel.example"))
			return err
		}},
		{"its page", 0, func(t *testing.T, w *world, _ *models.Customer, sent []*invoices.Sent, _ uint64) error {
			_, err := w.svc.Sent(t.Context(), *sent[0].Invoice.Number)
			return err
		}},
		{"the portal's page", 0, func(t *testing.T, w *world, c *models.Customer, sent []*invoices.Sent, _ uint64) error {
			_, err := w.svc.PortalInvoice(t.Context(), *c, *sent[0].Invoice.Number)
			return err
		}},
		{"the list", 0, func(t *testing.T, w *world, _ *models.Customer, _ []*invoices.Sent, _ uint64) error {
			_, _, err := w.svc.List(t.Context(), invoices.ListOptions{When: invoices.WhenAnyTime, Limit: 10})
			return err
		}},
		{"the statement's invoices", 0,
			func(t *testing.T, w *world, c *models.Customer, _ []*invoices.Sent, _ uint64) error {
				_, err := w.svc.Statement(t.Context(), c.Slug, "")
				return err
			}},
		{"what the statement says autopay pays", 1,
			func(t *testing.T, w *world, c *models.Customer, _ []*invoices.Sent, _ uint64) error {
				_, err := w.svc.Statement(t.Context(), c.Slug, "")
				return err
			}},
		{"finding who to remind", 0, func(t *testing.T, w *world, _ *models.Customer, _ []*invoices.Sent, _ uint64) error {
			_, err := w.svc.RemindDue(t.Context())
			return err
		}},
		{"reminding one", 1, func(t *testing.T, w *world, _ *models.Customer, _ []*invoices.Sent, _ uint64) error {
			_, err := w.svc.RemindDue(t.Context())
			return err
		}},
		{"reminding by hand", 0, func(t *testing.T, w *world, _ *models.Customer, sent []*invoices.Sent, _ uint64) error {
			_, err := w.svc.Remind(t.Context(), sam, *sent[0].Invoice.Number)
			return err
		}},
		{"reminding those chosen", 0,
			func(t *testing.T, w *world, _ *models.Customer, sent []*invoices.Sent, _ uint64) error {
				_, err := w.svc.RemindChosen(t.Context(), sam, []uint64{sent[0].Invoice.ID})
				return err
			}},
		{"finding who takes a late fee", 0,
			func(t *testing.T, w *world, _ *models.Customer, _ []*invoices.Sent, _ uint64) error {
				_, err := w.svc.AddLateFees(t.Context())
				return err
			}},
		{"adding a late fee", 1, func(t *testing.T, w *world, _ *models.Customer, _ []*invoices.Sent, _ uint64) error {
			_, err := w.svc.AddLateFees(t.Context())
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, c, sent := waitingFor(t)
			ticked := true
			in := redesign(c)
			in.Lines, in.Autopay = in.Lines[:1], &ticked
			draft := w.make(t, in).Invoice.ID
			before := w.snapshot(t)
			testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods", After: tt.after})
			err := tt.do(t, w, c, sent, draft)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), "find the method autopay charges") {
				t.Fatalf("err = %v, want the failure", err)
			}
			if after := w.snapshot(t); after != before {
				t.Errorf("it changed something all the same:\n%s\nwas\n%s", after, before)
			}
		})
	}
}
