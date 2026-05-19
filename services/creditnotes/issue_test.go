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
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
)

// A credit note kept as credit is numbered from its own count, dated today
// where the business is, and holds all it credits as the customer's account
// credit, for their next invoice, which its page names; its email goes to
// every address the customer's invoices go to, its PDF attached, saying it
// stays on their account until then; and the trail says who issued it.
func TestIssueKeepsTheCreditForTheNextInvoice(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Summit Peak HOA")
	w.subscription(t, c, 12000, "2027-01-01")
	o := w.issue(t, creditnotes.Input{
		Customer: c.Slug, Reason: "  Community website down Nov 12–14 ", Amount: 15000, Email: true,
	})
	n := o.Note
	if n.Number != "CN-2026-0001" || n.Status != models.CreditNoteOpen || n.Reason != "Community website down Nov 12–14" ||
		n.IssuedOn != "2026-12-08" || n.Currency != "USD" || n.Amount != 15000 || n.TaxTotal != 0 || n.Total != 15000 ||
		n.Unused != 15000 || n.Taxable || n.InvoiceID != nil || n.IssuedBy != "Sam Ortiz" || !n.IssuedAt.Equal(now) {
		t.Errorf("issued %+v", n)
	}
	if len(o.Taxes) != 0 || len(o.Applied) != 0 || o.Invoice != "" || o.Customer.ID != c.ID {
		t.Errorf("its page has taxes %+v, applied %+v, invoice %q", o.Taxes, o.Applied, o.Invoice)
	}
	if o.Next == nil || *o.Next != (creditnotes.Next{On: "2027-01-01", Amount: 12000}) {
		t.Errorf("next invoice %+v, want the subscription's on Jan 1", o.Next)
	}
	if o.UseOn != nil {
		t.Errorf("it can be applied to %v, with no invoice open", o.UseOn)
	}
	if len(o.History) != 1 || o.History[0].Action != creditnotes.ActionIssued || o.History[0].ActorName != "Sam Ortiz" {
		t.Errorf("history %+v, want its issue", o.History)
	}
	credit, err := w.pays.CreditOf(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if credit.Amount != 15000 || len(credit.Notes) != 1 || credit.Notes[0].Number != "CN-2026-0001" {
		t.Errorf("account credit %+v, want the credit note's", credit)
	}

	sent := w.outbox(t)
	if len(sent) != 2 {
		t.Fatalf("queued %d emails, want one to each of the customer's addresses", len(sent))
	}
	for i, m := range sent {
		if m.Template != mail.TemplateCreditNote || m.ToAddress != c.SendTo[i] || m.DocumentKind != models.DocumentCreditNote ||
			m.DocumentID == nil || *m.DocumentID != n.ID || !m.AttachPDF || m.CustomerID == nil || *m.CustomerID != c.ID ||
			m.DedupeKey == nil || *m.DedupeKey != fmt.Sprintf("credit_note:%d:issued:c%d", n.ID, i) {
			t.Errorf("email %d: %+v", i, m.Email)
		}
		want := map[string]any{
			"customer": "Summit Peak HOA", "first": "Gerald", "number": "CN-2026-0001", "issued": "Dec 8, 2026",
			"reason": "Community website down Nov 12–14", "amount": "$150.00", "applied": []any{}, "owes": "",
			"paid": false, "kept": "$150.00", "next": "January 1, 2027", "refunded": "", "refunded_all": false,
			"refunded_to": "",
		}
		if fmt.Sprint(m.Params) != fmt.Sprint(want) {
			t.Errorf("email %d says %v, want %v", i, m.Params, want)
		}
	}
	if sent[0].ToName != "Gerald Park" {
		t.Errorf("the contact's email is to %q, want them by name", sent[0].ToName)
	}

	issued := w.trail(t, creditnotes.ActionIssued)
	want := `[map[amount:15000 currency:USD customer:Summit Peak HOA number:CN-2026-0001 ` +
		`reason:Community website down Nov 12–14 to:[summit-peak-hoa@example.com accounts@summit-peak-hoa.example]]]`
	if fmt.Sprint(issued) != want {
		t.Errorf("the trail says %v, want %v", issued, want)
	}

	// The next one takes the next number, and kept unsent, queues nothing.
	if o := w.issue(t, creditnotes.Input{Customer: c.Slug, Reason: "Again", Amount: 100}); o.Note.Number != "CN-2026-0002" {
		t.Errorf("the next credit note is %s", o.Note.Number)
	}
	if got := len(w.outbox(t)); got != 2 {
		t.Errorf("the outbox holds %d emails, want the first credit note's two alone", got)
	}
}

// A taxable credit note takes the customer's rates that day off too, each on
// a line of its own; applied now, the invoice it is for takes all of it, and
// owes that much less, which the email says; or is paid by it, which the
// email says instead. Its page's history leaves the share to the issue.
func TestIssueAppliesTheCreditNow(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Riverside Bakery")
	inv := w.invoice(t, c, "INV-2026-0322", 78000, 5100)
	o := w.issue(t, creditnotes.Input{
		Customer: c.Slug, Invoice: "INV-2026-0322", Reason: "Menu page late", Amount: 10000, Taxable: true,
		Apply: true, Email: true,
	})
	n := o.Note
	if n.Status != models.CreditNoteApplied || n.TaxTotal != 700 || n.Total != 10700 || n.Unused != 0 || !n.Taxable ||
		n.InvoiceID == nil || *n.InvoiceID != inv.ID || o.Invoice != "INV-2026-0322" {
		t.Errorf("issued %+v for %q", n, o.Invoice)
	}
	var taxes []string
	for _, x := range o.Taxes {
		taxes = append(taxes, fmt.Sprintf("%s %s %d on %d: %d", x.Kind, x.Town, x.Rate, x.Base, x.Amount))
	}
	if want := []string{"state  6000 on 10000: 600", "local Woodstock 1000 on 10000: 100"}; !slices.Equal(taxes, want) {
		t.Errorf("taxes %q, want %q", taxes, want)
	}
	if len(o.Applied) != 1 || o.Applied[0] != (creditnotes.Applied{
		Invoice: "INV-2026-0322", On: "2026-12-08", At: o.Applied[0].At, Amount: 10700, By: "Sam Ortiz",
		How: payments.CreditAtIssue,
	}) {
		t.Errorf("applied %+v", o.Applied)
	}
	if got := w.reread(t, inv); got.Balance() != 67300 || got.AmountCredit != 10700 || got.Status != models.InvoiceDue {
		t.Errorf("the invoice owes %d, credit paid %d, and is %s", got.Balance(), got.AmountCredit, got.Status)
	}
	if o.Next != nil || o.UseOn != nil {
		t.Errorf("used up, it names the next invoice %+v and one to apply it to %+v", o.Next, o.UseOn)
	}
	if len(o.History) != 1 || o.History[0].Action != creditnotes.ActionIssued {
		t.Errorf("history %+v, want the issue alone", o.History)
	}
	if hows := w.trail(t, payments.ActionCreditApplied); len(hows) != 1 || hows[0]["how"] != payments.CreditAtIssue {
		t.Errorf("the invoice's trail says %v", hows)
	}
	m := w.outbox(t)[0]
	if fmt.Sprint(m.Params["applied"]) != "[INV-2026-0322]" || m.Params["owes"] != "$673.00" || m.Params["paid"] != false ||
		m.Params["kept"] != "" || m.Params["amount"] != "$107.00" {
		t.Errorf("the email says %v", m.Params)
	}
	issued := w.trail(t, creditnotes.ActionIssued)[0]
	if issued["invoice"] != "INV-2026-0322" || issued["applied"] != true || issued["amount"] != float64(10700) {
		t.Errorf("the trail says %v", issued)
	}

	// Paid in full by one, the email says so.
	small := w.invoice(t, c, "INV-2026-0323", 5000, 0)
	w.issue(t, creditnotes.Input{
		Customer: c.Slug, Invoice: "INV-2026-0323", Reason: "Refund of the fee", Amount: 5000, Apply: true,
		Email: true,
	})
	if got := w.reread(t, small); got.Status != models.InvoicePaid || got.Balance() != 0 {
		t.Errorf("the invoice is %s and owes %d", got.Status, got.Balance())
	}
	m = w.outbox(t)[2]
	if m.Params["paid"] != true || m.Params["owes"] != "" {
		t.Errorf("the email says %v", m.Params)
	}
}

// What a credit note can never be issued as is refused under the field to
// fix, and records nothing, its number not taken.
func TestIssueRefuses(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Harbor Dental")
	other := w.customer(t, "Willow Creek")
	w.invoice(t, c, "INV-2026-0100", 20000, 1300)
	clearing := w.invoice(t, c, "INV-2026-0101", 20000, 0)
	if err := w.db.Model(&clearing).Update("amount_clearing", 15000).Error; err != nil {
		t.Fatal(err)
	}
	paid := w.invoice(t, c, "INV-2026-0102", 20000, 0)
	if err := w.db.Model(&paid).Update("status", models.InvoicePaid).Error; err != nil {
		t.Fatal(err)
	}
	w.invoice(t, other, "INV-2026-0103", 20000, 0)
	nowhere := w.customer(t, "Nowhere Inc")
	if err := w.db.Model(&nowhere).Updates(map[string]any{"send_to": "[]", "email": ""}).Error; err != nil {
		t.Fatal(err)
	}
	ok := creditnotes.Input{Customer: c.Slug, Reason: "Down a day", Amount: 1000}
	with := func(f func(*creditnotes.Input)) creditnotes.Input {
		in := ok
		f(&in)
		return in
	}
	tests := []struct {
		name, field, says string
		in                creditnotes.Input
	}{
		{"no customer", "customer", "Choose the customer", with(func(in *creditnotes.Input) { in.Customer = " " })},
		{"a customer nobody has", "customer", `There is no customer "nobody"`,
			with(func(in *creditnotes.Input) { in.Customer = "nobody" })},
		{"no reason", "reason", "Say why the credit is given", with(func(in *creditnotes.Input) { in.Reason = "  " })},
		{"a reason too long", "reason", "Keep the reason to 1000 characters",
			with(func(in *creditnotes.Input) { in.Reason = strings.Repeat("é", 1001) })},
		{"nothing", "amount", "Give the amount", with(func(in *creditnotes.Input) { in.Amount = 0 })},
		{"applied to no invoice", "invoice", "Choose the invoice to apply",
			with(func(in *creditnotes.Input) { in.Apply = true })},
		{"someone else's invoice", "invoice", "INV-2026-0103 is not one of Harbor Dental's open invoices",
			with(func(in *creditnotes.Input) { in.Invoice = "INV-2026-0103" })},
		{"a paid invoice", "invoice", "INV-2026-0102 is not one of Harbor Dental's open invoices",
			with(func(in *creditnotes.Input) { in.Invoice = "INV-2026-0102" })},
		{"an invoice there is not", "invoice", "INV-2026-9999 is not one of",
			with(func(in *creditnotes.Input) { in.Invoice = "INV-2026-9999" })},
		{"more than the invoice came to", "amount", "INV-2026-0100 came to $200.00, so the credit can be no more",
			with(func(in *creditnotes.Input) { in.Invoice, in.Amount = "INV-2026-0100", 20001 })},
		{"more with its tax", "amount", "With its tax the credit comes to $201.16, more than INV-2026-0100's total",
			with(func(in *creditnotes.Input) { in.Invoice, in.Amount, in.Taxable = "INV-2026-0100", 18800, true })},
		{"more than it owes", "amount", "INV-2026-0100 is owed $200.00, so no more than that can be applied",
			with(func(in *creditnotes.Input) { in.Invoice, in.Amount, in.Apply = "INV-2026-0100", 20001, true })},
		{"more than can be paid while a bank payment clears", "amount",
			"INV-2026-0101 is owed $200.00, and a bank payment of $150.00 towards it is clearing, so no more than " +
				"$50.00 can be applied",
			with(func(in *creditnotes.Input) { in.Invoice, in.Amount, in.Apply = "INV-2026-0101", 5001, true })},
		{"emailed with nowhere to send it", "email", "Nowhere Inc has no address their invoices go to",
			with(func(in *creditnotes.Input) { in.Customer, in.Email = nowhere.Slug, true })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.Issue(t.Context(), sam, tt.in)
			refused(t, err, 422, tt.field, tt.says)
		})
	}
	var count int64
	if err := w.db.Model(&models.CreditNote{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("%d credit notes kept (%v), want none", count, err)
	}
	if o := w.issue(t, ok); o.Note.Number != "CN-2026-0001" {
		t.Errorf("the first credit note issued after the refusals is %s", o.Note.Number)
	}

	// The tax engine failing is no refusal, and keeps nothing either.
	w.taxes.err = errors.New("the rates are unreadable")
	_, err := w.svc.Issue(t.Context(), sam, ok)
	if err == nil || !strings.Contains(err.Error(), "find the tax rates: the rates are unreadable") {
		t.Errorf("Issue with the rates unreadable = %v", err)
	}
	if _, ok := apierr.As(err); ok {
		t.Errorf("the failure %v reads as the client's fault", err)
	}
}

// New credit note is worked out as it is filled in, recording nothing: the
// number it would take; the customer's open invoices, to choose the one it is
// for; the tax each of their rates would take off, nothing unless it is
// taxable; the most it may come to, the invoice's total kept as credit and
// what can be paid of it applied now; and what the invoice owes before and
// after.
func TestWorkOut(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Riverside Bakery")
	first := w.invoice(t, c, "INV-2026-0322", 78000, 5100)
	w.invoice(t, c, "INV-2026-0323", 9000, 0)
	paid := w.invoice(t, c, "INV-2026-0324", 9000, 0)
	if err := w.db.Model(&paid).Update("status", models.InvoicePaid).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&first).Update("amount_paid", 8000).Error; err != nil {
		t.Fatal(err)
	}

	blank, err := w.svc.WorkOut(t.Context(), creditnotes.Input{})
	if err != nil {
		t.Fatal(err)
	}
	if blank.Number != "CN-2026-0001" || blank.Customer != nil || len(blank.Invoices) != 0 || len(blank.Rates) != 0 {
		t.Errorf("worked out with nothing chosen: %+v", blank)
	}

	tests := []struct {
		name string
		in   creditnotes.Input
		want string
	}{
		{"the customer alone", creditnotes.Input{Customer: c.Slug, Amount: 10000},
			"[INV-2026-0322 INV-2026-0323] <nil> [0 0] 10000+0=10000 limit 0 owes 0 after 0"},
		{"taxable", creditnotes.Input{Customer: c.Slug, Amount: 10000, Taxable: true},
			"[INV-2026-0322 INV-2026-0323] <nil> [600 100] 10000+700=10700 limit 0 owes 0 after 0"},
		{"kept, for an invoice", creditnotes.Input{Customer: c.Slug, Invoice: "INV-2026-0322", Amount: 10000},
			"[INV-2026-0322 INV-2026-0323] INV-2026-0322 [0 0] 10000+0=10000 limit 78000 owes 70000 after 0"},
		{"applied now", creditnotes.Input{Customer: c.Slug, Invoice: "INV-2026-0322", Amount: 10000, Taxable: true,
			Apply: true},
			"[INV-2026-0322 INV-2026-0323] INV-2026-0322 [600 100] 10000+700=10700 limit 70000 owes 70000 after 59300"},
		{"an amount below nothing", creditnotes.Input{Customer: c.Slug, Amount: -5, Taxable: true},
			"[INV-2026-0322 INV-2026-0323] <nil> [0 0] 0+0=0 limit 0 owes 0 after 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.WorkOut(t.Context(), tt.in)
			if err != nil {
				t.Fatal(err)
			}
			var invs []string
			for _, inv := range got.Invoices {
				invs = append(invs, *inv.Number)
			}
			var on any = nil
			if got.Invoice != nil {
				on = *got.Invoice.Number
			}
			var taxes []int64
			for _, r := range got.Rates {
				taxes = append(taxes, r.Amount)
			}
			said := fmt.Sprintf("%v %v %v %d+%d=%d limit %d owes %d after %d", invs, on, taxes, got.Amount,
				got.TaxTotal, got.Total, got.Limit, got.Owes, got.After)
			if said != tt.want {
				t.Errorf("worked out %s, want %s", said, tt.want)
			}
			if got.Number != "CN-2026-0001" || got.Customer == nil || got.Customer.ID != c.ID {
				t.Errorf("number %s, customer %+v", got.Number, got.Customer)
			}
		})
	}

	for _, tt := range []struct {
		name, field, says string
		in                creditnotes.Input
	}{
		{"a customer nobody has", "customer", "There is no customer", creditnotes.Input{Customer: "nobody"}},
		{"an invoice not open", "invoice", "INV-2026-0324 is not one of Riverside Bakery's open invoices",
			creditnotes.Input{Customer: c.Slug, Invoice: "INV-2026-0324"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.WorkOut(t.Context(), tt.in)
			refused(t, err, 422, tt.field, tt.says)
		})
	}
	w.taxes.err = errors.New("the rates are unreadable")
	if _, err := w.svc.WorkOut(t.Context(), creditnotes.Input{Customer: c.Slug}); err == nil {
		t.Error("worked out with the rates unreadable")
	}
	var count int64
	if err := w.db.Model(&models.CreditNote{}).Count(&count).Error; err != nil || count != 0 {
		t.Errorf("%d credit notes kept (%v), want none", count, err)
	}
}
