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
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
)

// A payment shared between two invoices takes the first payment number, and
// pays each its share: the one paid in full is paid, the other part paid and
// still due for the rest. The trail says what it paid, and the page what it
// went to.
func TestRecordingAPaymentSharedBetweenInvoices(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	late := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	soon := w.invoice(t, c, "INV-2026-0402", 145000, "2026-12-15")

	f := w.record(t, payments.Input{
		Customer: c.Slug, Amount: 200000, ReceivedOn: "2026-12-06", Method: models.MethodCheck,
		Reference: "  Check   10482 ", Invoices: []payments.Apply{
			{Number: "INV-2026-0358", Amount: 147500}, {Number: " INV-2026-0402 ", Amount: 52500},
		},
	})
	p := f.Payment
	if p.Number != "PAY-2026-0001" || p.Status != models.PaymentSucceeded || p.Amount != 200000 || p.Fee != 0 ||
		p.Currency != "USD" || p.Method != models.MethodCheck || p.Reference != "Check 10482" ||
		p.ReceivedOn != "2026-12-06" || p.RecordedBy != "Sam Ortiz" || p.CustomerID != c.ID ||
		!p.CreatedAt.Equal(now) || !p.UpdatedAt.Equal(now) || p.Gross() != 200000 {
		t.Fatalf("payment = %+v", p)
	}
	if f.Customer.ID != c.ID || len(f.Paid) != 2 || *f.Paid[0].Invoice.Number != "INV-2026-0358" ||
		f.Paid[0].Amount != 147500 || *f.Paid[1].Invoice.Number != "INV-2026-0402" || f.Paid[1].Amount != 52500 {
		t.Fatalf("what it paid = %+v", f.Paid)
	}

	paid := w.reread(t, late)
	if paid.Status != models.InvoicePaid || paid.AmountPaid != 147500 || paid.PaidOn != "2026-12-06" ||
		paid.Balance() != 0 || paid.PartPaid() || !paid.UpdatedAt.Equal(now) {
		t.Errorf("the invoice paid in full = %+v", paid)
	}
	part := w.reread(t, soon)
	if part.Status != models.InvoiceDue || part.AmountPaid != 52500 || part.PaidOn != "" || part.Balance() != 92500 ||
		!part.PartPaid() {
		t.Errorf("the invoice part paid = %+v", part)
	}

	if len(f.Trail) != 1 || f.Trail[0].Action != payments.ActionRecorded || f.Trail[0].ActorName != "Sam Ortiz" ||
		f.Trail[0].SubjectKind != models.SubjectPayment || *f.Trail[0].SubjectID != p.ID ||
		*f.Trail[0].CustomerID != c.ID {
		t.Fatalf("trail = %+v", f.Trail)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(f.Trail[0].Details), &details); err != nil {
		t.Fatal(err)
	}
	want := `{"amount":200000,"currency":"USD","customer":"Copperline Logistics","invoices":[` +
		`{"amount":147500,"number":"INV-2026-0358","paid":true},{"amount":52500,"number":"INV-2026-0402","paid":false}],` +
		`"method":"check","number":"PAY-2026-0001","received_on":"2026-12-06","reference":"Check 10482"}`
	if got, _ := json.Marshal(details); string(got) != want {
		t.Errorf("details = %s\nwant      %s", got, want)
	}

	// The next takes the next number, and a payment from a day not given
	// came in today, where the business is: still the 8th in New York at
	// 8 PM there, though it is the 9th in UTC.
	w.clock = time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)
	in := check(c, soon, 92500)
	in.ReceivedOn = ""
	next := w.record(t, in)
	if next.Payment.Number != "PAY-2026-0002" || next.Payment.ReceivedOn != "2026-12-08" {
		t.Errorf("the next payment = %+v", next.Payment)
	}
	if done := w.reread(t, soon); done.Status != models.InvoicePaid || done.AmountPaid != 145000 ||
		done.PaidOn != "2026-12-08" {
		t.Errorf("the invoice paid in two = %+v", done)
	}
}

// An invoice is paid in full on the day the last of its money came in, not
// the day staff got round to entering it: here each check pays an equal part
// of it, and every one came in before the tests' clock, the 8th.
func TestTheDayAnInvoiceWasPaidInFull(t *testing.T) {
	tests := []struct {
		name string
		// came is the day each check came in, in the order they are entered.
		came []string
		want string
	}{
		{"a check entered a week after it came", []string{"2026-12-01"}, "2026-12-01"},
		{"the later check entered last", []string{"2026-12-01", "2026-12-04"}, "2026-12-04"},
		// The second check came first, but until the other came on the 4th,
		// half the invoice was still owed.
		{"the earlier check entered last", []string{"2026-12-04", "2026-12-01"}, "2026-12-04"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Copperline Logistics", "USD")
			inv := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
			for i, day := range tc.came {
				in := check(c, inv, inv.Total/int64(len(tc.came)))
				in.ReceivedOn = day
				w.record(t, in)
				if got := w.reread(t, inv); i < len(tc.came)-1 && (got.Status != models.InvoiceDue || got.PaidOn != "") {
					t.Errorf("part paid on %s, the invoice is %s, paid on %q", day, got.Status, got.PaidOn)
				}
			}
			if got := w.reread(t, inv); got.Status != models.InvoicePaid || got.PaidOn != tc.want {
				t.Errorf("the invoice is %s, paid on %q, want paid on %s", got.Status, got.PaidOn, tc.want)
			}
		})
	}
}

// Each method staff record is taken, with or without a reference.
func TestEachMethodByHand(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Osprey Charter Services", "USD")
	for i, method := range models.MethodsByHand {
		inv := w.invoice(t, c, "INV-2026-"+string(rune('1'+i))+"000", 7900, "2026-12-16")
		in := check(c, inv, 7900)
		in.Method, in.Reference = method, ""
		if f := w.record(t, in); f.Payment.Method != method || f.Payment.Reference != "" {
			t.Errorf("%s: %+v", method, f.Payment)
		}
	}
}

// What a payment cannot be is refused, naming the field, and leaves
// everything as it was, its number unused.
func TestRecordingRefuses(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Copperline Logistics", "USD")
	other := w.customer(t, "Kestrel Law", "USD")
	euro := w.customer(t, "Harbor Euro", "EUR")
	open := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	second := w.invoice(t, c, "INV-2026-0402", 145000, "2026-12-15")
	theirs := w.invoice(t, other, "INV-2026-0410", 50000, "2026-12-20")
	inEuros := w.invoice(t, euro, "INV-2026-0411", 50000, "2026-12-20")
	void := w.invoice(t, c, "INV-2026-0300", 10000, "2026-10-01")
	if err := w.db.Model(&void).Update("status", models.InvoiceVoid).Error; err != nil {
		t.Fatal(err)
	}
	// An invoice of Copperline's in euros, which no customer of one currency
	// has but one who chose another since.
	mixed := w.invoice(t, c, "INV-2026-0420", 20000, "2026-12-30")
	if err := w.db.Model(&mixed).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}
	paid := w.invoice(t, c, "INV-2026-0301", 10000, "2026-10-01")
	w.record(t, check(c, paid, 10000))
	_ = inEuros

	both := func(a, b int64) []payments.Apply {
		return []payments.Apply{{Number: "INV-2026-0358", Amount: a}, {Number: "INV-2026-0402", Amount: b}}
	}
	tests := []struct {
		name   string
		change func(*payments.Input)
		field  string
		says   string
	}{
		{"no method", func(in *payments.Input) { in.Method = "" }, "method",
			"Choose how it came: a check, a bank transfer, cash or some other way."},
		{"a card", func(in *payments.Input) { in.Method = "card" }, "method",
			"Choose how it came: a check, a bank transfer, cash or some other way."},
		{"no amount", func(in *payments.Input) { in.Amount = 0 }, "amount", "Type the amount received."},
		{"less than nothing", func(in *payments.Input) { in.Amount = -100 }, "amount", "Type the amount received."},
		{"too much", func(in *payments.Input) { in.Amount = 1_000_000_000_001 }, "amount", "That is more than a payment can be."},
		{"a day that is not one", func(in *payments.Input) { in.ReceivedOn = "Dec 6" }, "received_on", "That is not a day."},
		{"tomorrow", func(in *payments.Input) { in.ReceivedOn = "2026-12-09" }, "received_on", "That day has not come yet."},
		{"a reference that is not text", func(in *payments.Input) { in.Reference = "\xff" }, "reference", "That is not text."},
		{"a reference too long", func(in *payments.Input) { in.Reference = strings.Repeat("r", 201) }, "reference",
			"That is too long: 200 characters at most."},
		{"no invoices", func(in *payments.Input) { in.Invoices = nil }, "invoices",
			"Choose the invoices it pays, keep it as account credit, or mark it to give back."},
		{"an invoice twice", func(in *payments.Input) {
			in.Invoices = []payments.Apply{{Number: "INV-2026-0358", Amount: 100}, {Number: "INV-2026-0358", Amount: 100}}
		}, "invoices", "INV-2026-0358 is listed twice."},
		{"nothing to an invoice", func(in *payments.Input) { in.Invoices = both(147500, 0) }, "invoices",
			"Apply more than nothing to INV-2026-0402, or untick it."},
		{"a customer there is not", func(in *payments.Input) { in.Customer = "nobody" }, "customer",
			"There is no such customer. Choose one from the list."},
		{"another customer's invoice", func(in *payments.Input) {
			in.Invoices = []payments.Apply{{Number: *theirs.Number, Amount: 1000}}
		}, "invoices", "INV-2026-0410 is not one of Copperline Logistics's open invoices."},
		{"an invoice there is not", func(in *payments.Input) {
			in.Invoices = []payments.Apply{{Number: "INV-2026-9999", Amount: 1000}}
		}, "invoices", "INV-2026-9999 is not one of Copperline Logistics's open invoices."},
		{"a void invoice", func(in *payments.Input) {
			in.Invoices = []payments.Apply{{Number: *void.Number, Amount: 1000}}
		}, "invoices", "INV-2026-0300 is not one of Copperline Logistics's open invoices."},
		{"a paid invoice", func(in *payments.Input) {
			in.Invoices = []payments.Apply{{Number: *paid.Number, Amount: 1000}}
		}, "invoices", "INV-2026-0301 is not one of Copperline Logistics's open invoices."},
		{"more than an invoice is owed", func(in *payments.Input) { in.Amount, in.Invoices = 147600, both(147600, 0)[:1] },
			"invoices", "INV-2026-0358 is owed $1,475.00, so no more than that can go to it."},
		{"more applied than received", func(in *payments.Input) { in.Invoices = both(147500, 100) }, "invoices",
			"That applies $1,476.00, more than the $1,475.00 received."},
		{"less applied than received", func(in *payments.Input) { in.Amount = 300000 }, "left_over",
			"$1,525.00 of the $3,000.00 received goes to no invoice: keep it as account credit, mark it to give " +
				"back, or apply it to Copperline Logistics's invoices."},
		{"something else done with what is left", func(in *payments.Input) { in.Amount, in.LeftOver = 300000, "refund" },
			"left_over", "Keep what is left over as account credit, or mark it to give back."},
		{"credit in a currency they are not billed in", func(in *payments.Input) {
			in.Amount, in.LeftOver = 21000, payments.LeftCredit
			in.Invoices = []payments.Apply{{Number: *mixed.Number, Amount: 20000}}
		}, "left_over", "Copperline Logistics is billed in USD now, so what is left of a payment in EUR cannot be " +
			"kept as their account credit. Apply all of it to the invoices, or mark what is left to give back."},
		{"two currencies", func(in *payments.Input) {
			in.Amount, in.Invoices = 21000, []payments.Apply{{Number: *open.Number, Amount: 1000}, {Number: *mixed.Number, Amount: 20000}}
		}, "invoices", "INV-2026-0358 is in USD and INV-2026-0420 in EUR: a payment is in one currency."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.snapshot(t)
			in := check(c, open, 147500)
			tt.change(&in)
			_, err := w.svc.Record(t.Context(), sam, in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q (%s)", e.Code, e.Message, field)
			}
			if after := w.snapshot(t); after != before {
				t.Error("a refused payment changed something")
			}
		})
	}
	// Nothing refused used a number.
	if f := w.record(t, check(c, second, 1000)); f.Payment.Number != "PAY-2026-0002" {
		t.Errorf("after the refusals, the payment took %s", f.Payment.Number)
	}
}

// What a payment brings beyond what its invoices are given is kept as the
// customer's account credit when staff say so: the payment keeps it, and the
// trail and the receipt say it. A payment for no invoice at all is all
// credit, in the currency the customer is billed in.
func TestKeepingWhatIsLeftOverAsCredit(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	late := w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	soon := w.invoice(t, c, "INV-2026-0402", 145000, "2026-12-15")

	f := w.record(t, emailed(payments.Input{
		Customer: c.Slug, Amount: 300000, ReceivedOn: "2026-12-06", Method: models.MethodCheck, Reference: "Check 10482",
		Invoices: []payments.Apply{{Number: "INV-2026-0358", Amount: 147500}, {Number: "INV-2026-0402", Amount: 145000}},
		LeftOver: payments.LeftCredit,
	}))
	if p := f.Payment; p.Amount != 300000 || p.Unapplied != 7500 || p.Currency != "USD" || len(f.Paid) != 2 {
		t.Fatalf("payment = %+v, paid %+v", p, f.Paid)
	}
	for _, inv := range []models.Invoice{late, soon} {
		if got := w.reread(t, inv); got.Status != models.InvoicePaid || got.Balance() != 0 {
			t.Errorf("%s is %s, owing %d", *inv.Number, got.Status, got.Balance())
		}
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(f.Trail[0].Details), &details); err != nil || details["credit"] != float64(7500) {
		t.Errorf("the trail says %v, %v", details, err)
	}
	mails := w.outbox(t)
	if len(mails) != 2 || mails[0].Params["credit"] != "$75.00" || mails[0].Params["left"] != "$0.00" ||
		mails[0].Params["invoice"] != "INV-2026-0358, INV-2026-0402" {
		t.Fatalf("emails %+v", mails)
	}

	euro := w.customer(t, "Maison Verte", "EUR")
	all := w.record(t, emailed(payments.Input{
		Customer: euro.Slug, Amount: 50000, ReceivedOn: "2026-12-07", Method: models.MethodTransfer,
		LeftOver: payments.LeftCredit,
	}))
	if p := all.Payment; p.Number != "PAY-2026-0002" || p.Unapplied != 50000 || p.Currency != "EUR" ||
		p.CustomerID != euro.ID || len(all.Paid) != 0 {
		t.Fatalf("the payment for no invoice = %+v, paid %+v", p, all.Paid)
	}
	details = nil
	if err := json.Unmarshal([]byte(all.Trail[0].Details), &details); err != nil || details["credit"] != float64(50000) ||
		len(details["invoices"].([]any)) != 0 {
		t.Errorf("the trail says %v, %v", details, err)
	}
	went := w.outbox(t)[2:]
	ls := w.linksOf(t, all.Payment.ID)
	want := map[string]any{
		"customer": "Maison Verte", "first": "", "receipt": "RCT-2026-0002", "amount": "€500.00", "paid": "Dec 7, 2026",
		"method": "Bank transfer", "numbers": []any{}, "several": false, "credit": "€500.00", "link": w.links.URL(ls[0]),
	}
	if len(went) != 1 || !reflect.DeepEqual(went[0].Params, want) {
		t.Errorf("the receipt says %+v,\nwant %v", went, want)
	}
}

// What a payment brings beyond what its invoices are given is marked to give
// back when staff say so: the payment keeps it apart from account credit,
// which it is not, and the trail and the receipt say it. A payment for no
// invoice at all can be all to give back, and one for invoices in a currency
// the customer is no longer billed in can leave something to give back, as
// it is not credit. A payment its invoices take all of marks nothing.
func TestMarkingWhatIsLeftOverToGiveBack(t *testing.T) {
	w := newWorld(t)
	c := w.copperline(t)
	w.invoice(t, c, "INV-2026-0358", 147500, "2026-11-14")
	w.invoice(t, c, "INV-2026-0402", 145000, "2026-12-15")

	f := w.record(t, emailed(payments.Input{
		Customer: c.Slug, Amount: 300000, ReceivedOn: "2026-12-06", Method: models.MethodCheck, Reference: "Check 10482",
		Invoices: []payments.Apply{{Number: "INV-2026-0358", Amount: 147500}, {Number: "INV-2026-0402", Amount: 145000}},
		LeftOver: payments.LeftGiveBack,
	}))
	if p := f.Payment; p.Unapplied != 7500 || p.GiveBack != 7500 || p.LeftOver != models.LeftGiveBack || p.Credit() != 0 {
		t.Fatalf("payment = %+v", p)
	}
	var details map[string]any
	if err := json.Unmarshal([]byte(f.Trail[0].Details), &details); err != nil || details["give_back"] != float64(7500) ||
		details["credit"] != nil {
		t.Errorf("the trail says %v, %v", details, err)
	}
	mails := w.outbox(t)
	if len(mails) != 2 || mails[0].Params["give_back"] != "$75.00" || mails[0].Params["credit"] != nil {
		t.Fatalf("emails %+v", mails)
	}
	if credit, err := w.svc.CreditOf(t.Context(), c); err != nil || credit.Amount != 0 || len(credit.On) != 0 {
		t.Errorf("Copperline's credit is %+v, %v", credit, err)
	}

	all := w.record(t, payments.Input{
		Customer: c.Slug, Amount: 50000, ReceivedOn: "2026-12-07", Method: models.MethodTransfer,
		LeftOver: payments.LeftGiveBack,
	})
	if p := all.Payment; p.GiveBack != 50000 || p.Unapplied != 50000 || p.Currency != "USD" || len(all.Paid) != 0 {
		t.Fatalf("the payment for no invoice = %+v, paid %+v", p, all.Paid)
	}

	mixed := w.invoice(t, c, "INV-2026-0420", 20000, "2026-12-30")
	if err := w.db.Model(&mixed).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}
	euros := w.record(t, payments.Input{
		Customer: c.Slug, Amount: 21000, ReceivedOn: "2026-12-07", Method: models.MethodTransfer,
		Invoices: []payments.Apply{{Number: "INV-2026-0420", Amount: 20000}}, LeftOver: payments.LeftGiveBack,
	})
	if p := euros.Payment; p.Currency != "EUR" || p.GiveBack != 1000 || p.LeftOver != models.LeftGiveBack {
		t.Fatalf("the payment in euros = %+v", p)
	}

	exact := w.invoice(t, c, "INV-2026-0430", 10000, "2026-12-30")
	paid := w.record(t, payments.Input{
		Customer: c.Slug, Amount: 10000, ReceivedOn: "2026-12-07", Method: models.MethodCash,
		Invoices: []payments.Apply{{Number: *exact.Number, Amount: 10000}}, LeftOver: payments.LeftGiveBack,
	})
	if p := paid.Payment; p.GiveBack != 0 || p.Unapplied != 0 || p.LeftOver != "" {
		t.Errorf("a payment its invoice took all of = %+v", p)
	}
}
