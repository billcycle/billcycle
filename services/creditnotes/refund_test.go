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

package creditnotes_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// paid records a check from customer c, received on day, paying amount of
// the invoice numbered number, and answers the payment.
func (w *world) paid(t *testing.T, c models.Customer, number, day string, amount int64) models.Payment {
	t.Helper()
	f, err := w.pays.Record(t.Context(), sam, payments.Input{
		Customer: c.Slug, Amount: amount, ReceivedOn: day, Method: models.MethodCheck, Reference: "3134",
		Invoices: []payments.Apply{{Number: number, Amount: amount}},
	})
	if err != nil {
		t.Fatalf("record %d towards %s: %v", amount, number, err)
	}
	return f.Payment
}

// payment is the payment numbered number as it stands.
func (w *world) payment(t *testing.T, number string) models.Payment {
	t.Helper()
	var p models.Payment
	if err := w.db.Where("number = ?", number).Take(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// A credit note's credit goes back through the customer's latest payment
// with room for it, as much as that payment paid invoices, and what does not
// fit stays credit, for the next refund to take through the payment before
// it. The invoices those payments paid stay paid, and the trail says where
// each refund went.
func TestRefundGivesTheCreditBack(t *testing.T) {
	w := newWorld(t)
	willow := w.customer(t, "Willow Creek Vineyard")
	first := w.invoice(t, willow, "INV-2026-0401", 50000, 0)
	second := w.invoice(t, willow, "INV-2026-0402", 30000, 0)
	w.paid(t, willow, "INV-2026-0401", "2026-12-01", 50000)
	w.paid(t, willow, "INV-2026-0402", "2026-12-03", 30000)
	n := w.issue(t, creditnotes.Input{Customer: willow.Slug, Reason: "Wine club page late", Amount: 21000})
	if n.Back == nil || n.Back.Payment.Number != "PAY-2026-0002" || n.Back.Room != 30000 {
		t.Fatalf("a refund would go back through %+v, want the latest payment, with all it paid", n.Back)
	}

	w.clock = now.Add(time.Hour)
	o, err := w.svc.Refund(t.Context(), sam, n.Note.Number)
	if err != nil {
		t.Fatal(err)
	}
	if o.Note.Status != models.CreditNoteRefunded || o.Note.Unused != 0 || o.Back != nil || len(o.Refunds) != 1 ||
		o.Refunds[0].Amount != 21000 || o.Refunds[0].Payment.Number != "PAY-2026-0002" ||
		o.Refunds[0].On != "2026-12-08" || o.Refunds[0].By != "Sam Ortiz" || !o.Refunds[0].At.Equal(w.clock) {
		t.Fatalf("refunded, the credit note is %+v with refunds %+v", o.Note, o.Refunds)
	}
	if p := w.payment(t, "PAY-2026-0002"); p.Status != models.PaymentPartRefunded {
		t.Errorf("the payment it went back through is %s, want part refunded", p.Status)
	}
	for _, inv := range []models.Invoice{first, second} {
		if got := w.reread(t, inv); got.Status != models.InvoicePaid || got.AmountPaid != inv.Total {
			t.Errorf("%s is %s with %d paid, want it paid still", *inv.Number, got.Status, got.AmountPaid)
		}
	}
	trail := w.trail(t, creditnotes.ActionRefunded)
	want := map[string]any{
		"number": "CN-2026-0001", "customer": "Willow Creek Vineyard", "amount": 21000.0, "currency": "USD",
		"left": 0.0, "payment": "PAY-2026-0002", "method": "check", "reference": "3134", "card": "", "bank": "",
		"last4": "", "online": false,
	}
	if len(trail) != 1 || fmt.Sprint(trail[0]) != fmt.Sprint(want) {
		t.Errorf("the trail says %v, want %v", trail, want)
	}
	if h := o.History[0]; h.Action != creditnotes.ActionRefunded || h.ActorName != "Sam Ortiz" {
		t.Errorf("the history starts %+v, want the refund", h)
	}
	_, err = w.svc.Refund(t.Context(), sam, n.Note.Number)
	refused(t, err, 409, "", "Nothing is left of CN-2026-0001 to refund.")

	// The next is more than the latest payment has room for: what fits goes
	// back through it, and the rest through the payment before it.
	more := w.issue(t, creditnotes.Input{Customer: willow.Slug, Reason: "Tasting room photos", Amount: 40000})
	o, err = w.svc.Refund(t.Context(), sam, more.Note.Number)
	if err != nil {
		t.Fatal(err)
	}
	if o.Note.Status != models.CreditNoteOpen || o.Note.Unused != 31000 || len(o.Refunds) != 1 ||
		o.Refunds[0].Amount != 9000 || o.Back == nil || o.Back.Payment.Number != "PAY-2026-0001" ||
		o.Back.Room != 50000 {
		t.Fatalf("refunded in part, the credit note is %+v with refunds %+v, back %+v", o.Note, o.Refunds, o.Back)
	}
	if p := w.payment(t, "PAY-2026-0002"); p.Status != models.PaymentRefunded {
		t.Errorf("the payment all of which went back is %s, want refunded", p.Status)
	}
	o, err = w.svc.Refund(t.Context(), sam, more.Note.Number)
	if err != nil {
		t.Fatal(err)
	}
	if o.Note.Status != models.CreditNoteRefunded || o.Note.Unused != 0 || len(o.Refunds) != 2 ||
		o.Refunds[1].Payment.Number != "PAY-2026-0001" || o.Refunds[1].Amount != 31000 {
		t.Fatalf("refunded again, the credit note is %+v with refunds %+v", o.Note, o.Refunds)
	}
	if left := w.trail(t, creditnotes.ActionRefunded)[1]["left"]; left != 31000.0 {
		t.Errorf("the trail says %v was left after the part, want 31000", left)
	}

	// The list says where each went.
	listed, _, err := w.svc.List(t.Context(), creditnotes.ListOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || len(listed[0].Refunds) != 2 || len(listed[1].Refunds) != 1 ||
		listed[1].Refunds[0].Payment.Number != "PAY-2026-0002" {
		t.Errorf("listed %+v", listed)
	}
	f, err := w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if f.Refunded.Count != 2 || fmt.Sprint(f.Refunded.Amounts) != "[{USD 61000}]" {
		t.Errorf("the Refunded figure is %+v", f.Refunded)
	}
}

// Refunded as it is issued, a credit note goes back through a payment that
// paid the invoice it is for, rather than the customer's latest, all of it
// at once, and its email says so. New credit note offers that payment, and
// holds the amount to what it has room for.
func TestIssueRefundsAtOnce(t *testing.T) {
	w := newWorld(t)
	old := w.customer(t, "Old Mill Brewing")
	inv := w.invoice(t, old, "INV-2026-0322", 78000, 0)
	other := w.invoice(t, old, "INV-2026-0330", 10000, 0)
	w.paid(t, old, "INV-2026-0322", "2026-12-02", 30000)
	w.paid(t, old, "INV-2026-0330", "2026-12-05", 10000)

	worked, err := w.svc.WorkOut(t.Context(), creditnotes.Input{
		Customer: old.Slug, Invoice: "INV-2026-0322", Amount: 15000, Refund: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if worked.Back == nil || worked.Back.Payment.Number != "PAY-2026-0001" || worked.Back.Room != 30000 ||
		worked.Limit != 30000 {
		t.Fatalf("worked out, a refund goes back through %+v, up to %d", worked.Back, worked.Limit)
	}
	worked, err = w.svc.WorkOut(t.Context(), creditnotes.Input{Customer: old.Slug, Amount: 15000, Refund: true})
	if err != nil {
		t.Fatal(err)
	}
	if worked.Back == nil || worked.Back.Payment.Number != "PAY-2026-0002" || worked.Limit != 10000 {
		t.Fatalf("worked out for no invoice, a refund goes back through %+v, up to %d", worked.Back, worked.Limit)
	}

	o := w.issue(t, creditnotes.Input{
		Customer: old.Slug, Invoice: "INV-2026-0322", Reason: "Calendar late", Amount: 15000, Refund: true, Email: true,
	})
	if o.Note.Status != models.CreditNoteRefunded || o.Note.Unused != 0 || len(o.Refunds) != 1 ||
		o.Refunds[0].Payment.Number != "PAY-2026-0001" || o.Refunds[0].Amount != 15000 {
		t.Fatalf("issued and refunded, it is %+v with refunds %+v", o.Note, o.Refunds)
	}
	if got := w.reread(t, inv); got.Balance() != 48000 {
		t.Errorf("%s owes %d, want what it owed before", *inv.Number, got.Balance())
	}
	if got := w.reread(t, other); got.Status != models.InvoicePaid {
		t.Errorf("%s is %s", *other.Number, got.Status)
	}
	sent := w.outbox(t)
	if len(sent) != 2 || sent[0].Params["refunded"] != "$150.00" || sent[0].Params["refunded_all"] != true ||
		sent[0].Params["refunded_to"] != "" || sent[0].Params["kept"] != "" {
		t.Errorf("the email says %v", sent[0].Params)
	}
	var kinds []string
	for _, h := range o.History {
		kinds = append(kinds, h.Action)
	}
	if fmt.Sprint(kinds) != "[credit_notes.refunded credit_notes.issued]" {
		t.Errorf("the history is %v", kinds)
	}
}

// New credit note refuses a refund it cannot give: with Apply, with nothing
// paid to refund it through, or for more than can go back; and a credit note
// with nothing left, or a customer whose payments have no room, cannot be
// refunded from its page. A payment's own account credit, and one made
// through a payment provider the server no longer takes payments through,
// are no room for a credit note's credit.
func TestRefundRefuses(t *testing.T) {
	w := newWorld(t)
	summit := w.customer(t, "Summit Peak HOA")
	w.invoice(t, summit, "INV-2026-0432", 12000, 0)
	w.overpaid(t, summit, "PAY-2026-0901", "2026-11-20", 5000)
	online := w.overpaid(t, summit, "PAY-2026-0902", "2026-11-21", 7000)
	if err := w.db.Model(&online).Updates(map[string]any{"provider": "stripe", "unapplied": 0}).Error; err != nil {
		t.Fatal(err)
	}
	issue := func(in creditnotes.Input) error {
		in.Customer, in.Reason = summit.Slug, "Down a day"
		_, err := w.svc.Issue(t.Context(), sam, in)
		return err
	}
	refused(t, issue(creditnotes.Input{Invoice: "INV-2026-0432", Amount: 100, Apply: true, Refund: true}), 422,
		"refund", "Apply it now or refund it, not both.")
	refused(t, issue(creditnotes.Input{Invoice: "INV-2026-0432", Amount: 100, Refund: true}), 422, "refund",
		"Nothing has been paid on INV-2026-0432 to refund.")
	refused(t, issue(creditnotes.Input{Amount: 100, Refund: true}), 422, "refund",
		"Summit Peak HOA has paid nothing to refund.")
	worked, err := w.svc.WorkOut(t.Context(), creditnotes.Input{Customer: summit.Slug, Amount: 100, Refund: true})
	if err != nil || worked.Back != nil || worked.Limit != 0 {
		t.Errorf("worked out with nothing to refund through: %+v (%v)", worked, err)
	}

	kept := w.issue(t, creditnotes.Input{Customer: summit.Slug, Reason: "Down a day", Amount: 2000})
	_, err = w.svc.Refund(t.Context(), sam, kept.Note.Number)
	refused(t, err, 409, "", "Nothing Summit Peak HOA paid can take a refund now.")
	_, err = w.svc.Refund(t.Context(), sam, "CN-2026-9999")
	refused(t, err, 404, "", `There is no credit note "CN-2026-9999".`)

	w.paid(t, summit, "INV-2026-0432", "2026-12-01", 300)
	refused(t, issue(creditnotes.Input{Amount: 500, Refund: true}), 422, "amount",
		"No more than $3.00 can go back through PAY-2026-0001.")
}

// A credit note's history says the payment provider confirmed each refund
// made online, by the first event about the refund's payment that told of a
// refund after it, before the next refund of that payment; an event that
// failed to apply, or one about a refund before it, says nothing of it.
func TestHistoryTellsTheProviderConfirmedTheRefund(t *testing.T) {
	w := newWorld(t)
	willow := w.customer(t, "Willow Creek Vineyard")
	w.invoice(t, willow, "INV-2026-0401", 50000, 0)
	p := w.paid(t, willow, "INV-2026-0401", "2026-12-01", 50000)
	n := w.issue(t, creditnotes.Input{Customer: willow.Slug, Reason: "Late", Amount: 21000})
	at := now.Add(time.Hour)
	// The payment came through Stripe, as far as the history is concerned:
	// the refund itself is recorded as RefundNote recorded it.
	r := models.Refund{
		PaymentID: p.ID, Amount: 21000, Reason: models.RefundCreditNote, Note: "Late", RefundedOn: "2026-12-08",
		RefundedBy: "Sam Ortiz", CreatedAt: at, CreditNoteID: &n.Note.ID, ProviderRefund: "re_1",
	}
	later := models.Refund{
		PaymentID: p.ID, Amount: 100, Reason: models.RefundCustomerAsked, RefundedOn: "2026-12-08",
		RefundedBy: "Sam Ortiz", CreatedAt: at.Add(time.Hour), ProviderRefund: "re_2",
	}
	for _, x := range []*models.Refund{&r, &later} {
		if err := w.db.Create(x).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := w.db.Model(&models.CreditNote{}).Where("id = ?", n.Note.ID).
		Updates(map[string]any{"unused": 0, "status": models.CreditNoteRefunded}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&p).Updates(map[string]any{
		"provider": "stripe", "method": models.MethodCard, "card_brand": "mastercard", "last4": "8812",
	}).Error; err != nil {
		t.Fatal(err)
	}
	event := func(id, status string, received time.Time) {
		t.Helper()
		e := models.PaymentEvent{
			Provider: "stripe", EventID: id, EventType: "charge.refunded", Kind: "refunded", OccurredAt: received,
			ReceivedAt: received, Payload: "{}", Status: status, PaymentID: &p.ID, CreatedAt: received,
			UpdatedAt: received,
		}
		if err := w.db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
	event("evt_before", models.EventProcessed, at.Add(-time.Minute))
	event("evt_failed", models.EventFailed, at.Add(time.Minute))
	event("evt_ours", models.EventProcessed, at.Add(3*time.Minute))
	event("evt_again", models.EventProcessed, at.Add(4*time.Minute))
	event("evt_later", models.EventProcessed, at.Add(90*time.Minute))

	o, err := w.svc.One(t.Context(), n.Note.Number)
	if err != nil {
		t.Fatal(err)
	}
	var confirmed []creditnotes.Happened
	for _, h := range o.History {
		if h.Action == creditnotes.Confirmed {
			confirmed = append(confirmed, h)
		}
	}
	var d map[string]any
	if len(confirmed) != 1 || !confirmed[0].At.Equal(at.Add(3*time.Minute)) ||
		json.Unmarshal([]byte(confirmed[0].Details), &d) != nil || d["provider"] != "stripe" ||
		d["type"] != "charge.refunded" {
		t.Errorf("the provider confirmed %+v, want the first event after the refund", confirmed)
	}

	// Its email, sent again, says the card it went back to.
	if _, err := w.svc.SendAgain(t.Context(), sam, n.Note.Number); err != nil {
		t.Fatal(err)
	}
	if sent := w.outbox(t); len(sent) != 2 || sent[0].Params["refunded_to"] != "Mastercard ••8812" ||
		sent[0].Params["refunded_all"] != true || sent[0].Params["refunded"] != "$210.00" {
		t.Errorf("the email sent again says %v", sent[0].Params)
	}

	// With no event after it, nothing is said.
	if err := w.db.Where("event_id IN ?", []string{"evt_ours", "evt_again"}).Delete(&models.PaymentEvent{}).
		Error; err != nil {
		t.Fatal(err)
	}
	o, err = w.svc.One(t.Context(), n.Note.Number)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range o.History {
		if h.Action == creditnotes.Confirmed {
			t.Errorf("the history says %+v, with no event about the refund", h)
		}
	}
}

// The trail tells of a refund at the moment it was given, however long the
// credit note took to change after it, so that the payment provider's word on
// the refund, which comes while it is given, follows it in the history.
func TestTheTrailTellsOfARefundAsItWasGiven(t *testing.T) {
	w := newWorld(t)
	willow := w.customer(t, "Willow Creek Vineyard")
	w.invoice(t, willow, "INV-2026-0401", 50000, 0)
	w.paid(t, willow, "INV-2026-0401", "2026-12-01", 50000)
	n := w.issue(t, creditnotes.Input{Customer: willow.Slug, Reason: "Wine club page late", Amount: 21000})
	// The credit notes' clock moves on a second each time it is read, as time
	// passes while the credit note changes.
	ticking := creditnotes.New(w.db, w.rules, creditnotes.Needs{Taxes: w.taxes, Credit: w.pays},
		creditnotes.Options{Now: func() time.Time {
			w.clock = w.clock.Add(time.Second)
			return w.clock
		}}, testsupport.Logger())
	o, err := ticking.Refund(t.Context(), sam, n.Note.Number)
	if err != nil {
		t.Fatal(err)
	}
	var entry models.Activity
	if err := w.db.Where("action = ?", creditnotes.ActionRefunded).Take(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if len(o.Refunds) != 1 || !entry.OccurredAt.Equal(o.Refunds[0].At) {
		t.Errorf("the trail tells of the refund at %v, want %v, as it was given", entry.OccurredAt, o.Refunds)
	}
}

// A refund the database fails to give, or to read back, is refused as the
// server's fault, leaving nothing written; and so is a credit note's page, the
// list, the figures or New credit note when what they read of refunds fails.
func TestRefundWhenTheDatabaseFails(t *testing.T) {
	type do func(w *world, c models.Customer) error
	refund := func(w *world, _ models.Customer) error {
		_, err := w.svc.Refund(t.Context(), sam, "CN-2026-0001")
		return err
	}
	issue := func(invoice string) do {
		return func(w *world, c models.Customer) error {
			_, err := w.svc.Issue(t.Context(), sam, creditnotes.Input{
				Customer: c.Slug, Invoice: invoice, Reason: "Late", Amount: 1000, Refund: true,
			})
			return err
		}
	}
	one := func(number string) do {
		return func(w *world, _ models.Customer) error {
			_, err := w.svc.One(t.Context(), number)
			return err
		}
	}
	list := func(w *world, _ models.Customer) error {
		_, _, err := w.svc.List(t.Context(), creditnotes.ListOptions{Limit: 10})
		return err
	}
	figures := func(w *world, _ models.Customer) error {
		_, err := w.svc.Figures(t.Context())
		return err
	}
	workOut := func(w *world, c models.Customer) error {
		_, err := w.svc.WorkOut(t.Context(), creditnotes.Input{Customer: c.Slug, Invoice: "INV-2026-0402"})
		return err
	}
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    do
		says  string
	}{
		{"the credit note", q("credit_notes", 0), refund, "find credit note CN-2026-0001"},
		{"its customer", q("customers", 0), refund, "find credit note CN-2026-0001's customer"},
		{"the payments", q("payments", 0), refund, "find the payments a refund can go back through"},
		{"their refunds", q("refunds", 0), refund, "read what went back of the payments"},
		{"the payments that paid the invoice", q("payment_allocations", 0), issue("INV-2026-0402"),
			"find the payments that paid the invoice"},
		{"locking the payment", q("payments", 1), refund, "find payment PAY-2026-0001"},
		{"the payment's refunds", q("refunds", 1), refund, "read the payment's refunds so far"},
		{"recording it", testsupport.Fault{Op: testsupport.Create, Table: "refunds"}, refund,
			"record the refund of CN-2026-0001"},
		{"marking the payment", testsupport.Fault{Op: testsupport.Update, Table: "payments"}, refund,
			"mark PAY-2026-0001 refunded"},
		{"marking the credit note", testsupport.Fault{Op: testsupport.Update, Table: "credit_notes"}, refund,
			"mark credit note CN-2026-0001 refunded"},
		{"the trail", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, refund,
			"record credit_notes.refunded"},
		{"refunding as it is issued", q("payments", 0), issue(""), "find the payments a refund can go back through"},
		{"recording it as it is issued", testsupport.Fault{Op: testsupport.Create, Table: "refunds"}, issue(""),
			"record the refund of CN-2026-0003"},
		{"its refunds", q("refunds", 0), one("CN-2026-0002"), "find the credit notes' refunds"},
		{"their payments", q("payments", 0), one("CN-2026-0002"), "find the payments the credit went back through"},
		{"the next refund of the payment", q("refunds", 1), one("CN-2026-0002"),
			"read what went back of PAY-2026-0001 after credit note CN-2026-0002"},
		{"the provider's word", q("payment_events", 0), one("CN-2026-0002"),
			"read the payment provider's word on credit note CN-2026-0002's refund"},
		{"where it would go back", q("refunds", 1), one("CN-2026-0001"), "read what went back of the payments"},
		{"the list's refunds", q("refunds", 0), list, "find the credit notes' refunds"},
		{"the Refunded figure", testsupport.Fault{Op: testsupport.Row, Table: "refunds"}, figures,
			"add up what went back of this year's credit notes"},
		{"where New credit note's would go back", q("payments", 0), workOut,
			"find the payments a refund can go back through"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			willow := w.customer(t, "Willow Creek Vineyard")
			w.invoice(t, willow, "INV-2026-0401", 50000, 0)
			w.invoice(t, willow, "INV-2026-0402", 30000, 0)
			p := w.paid(t, willow, "INV-2026-0401", "2026-12-01", 50000)
			w.issue(t, creditnotes.Input{Customer: willow.Slug, Reason: "Late", Amount: 21000})
			w.issue(t, creditnotes.Input{Customer: willow.Slug, Reason: "Later", Amount: 1000, Refund: true})
			if err := w.db.Model(&p).Update("provider", "stripe").Error; err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(tt.name, "the next refund") && !strings.Contains(tt.name, "provider's word") {
				if err := w.db.Model(&p).Update("provider", "").Error; err != nil {
					t.Fatal(err)
				}
			}
			var refunds, entries int64
			w.db.Model(&models.Refund{}).Count(&refunds)
			w.db.Model(&models.Activity{}).Count(&entries)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(w, willow)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			var refundsAfter, entriesAfter int64
			w.db.Model(&models.Refund{}).Count(&refundsAfter)
			w.db.Model(&models.Activity{}).Count(&entriesAfter)
			if refundsAfter != refunds || entriesAfter != entries {
				t.Errorf("a failed statement left %d refunds and %d entries, from %d and %d", refundsAfter,
					entriesAfter, refunds, entries)
			}
		})
	}
}

// drawing draws credit notes as the documents do, keeping what it was given
// to draw.
type drawing struct {
	*documents.Service
	drawn []documents.CreditNote
}

func (d *drawing) CreditNote(n documents.CreditNote, opt documents.Options) (*documents.File, error) {
	d.drawn = append(d.drawn, n)
	return d.Service.CreditNote(n, opt)
}

// A credit note's PDF is drawn with what of it went back, each with the day
// and the payment it went back through, which says where.
func TestTheRefundedCreditNotePDF(t *testing.T) {
	w := newWorld(t)
	willow := w.customer(t, "Willow Creek Vineyard")
	w.invoice(t, willow, "INV-2026-0401", 50000, 0)
	w.paid(t, willow, "INV-2026-0401", "2026-12-01", 50000)
	w.issue(t, creditnotes.Input{Customer: willow.Slug, Reason: "Wine club page late", Amount: 21000, Refund: true})
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	d := &drawing{Service: docs}
	svc := creditnotes.New(w.db, w.rules, creditnotes.Needs{Taxes: w.taxes, Credit: w.pays, Documents: d},
		creditnotes.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	if _, err := svc.PDF(t.Context(), "CN-2026-0001"); err != nil {
		t.Fatal(err)
	}
	if len(d.drawn) != 1 || len(d.drawn[0].Refunds) != 1 {
		t.Fatalf("drew %+v", d.drawn)
	}
	if r := d.drawn[0].Refunds[0]; r.On != "2026-12-08" || r.Amount != 21000 || r.Payment.Number != "PAY-2026-0001" {
		t.Errorf("drew the refund %+v", r)
	}
}
