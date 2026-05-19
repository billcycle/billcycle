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
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/payments"
)

// kept adds a credit note to c as one issued on day would be, for amount, of
// which used was applied to inv, and returns it.
func (w *world) kept(t *testing.T, c models.Customer, number, day string, amount, used int64,
	inv *models.Invoice,
) models.CreditNote {
	t.Helper()
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	at = at.Add(15 * time.Hour)
	n := models.CreditNote{
		CustomerID: c.ID, Number: number, Status: models.CreditNoteOpen, Reason: "Why " + number, IssuedOn: day,
		Currency: c.Currency, Amount: amount, Total: amount, Unused: amount - used, IssuedBy: "Sam Ortiz",
		IssuedAt: at, UpdatedAt: at,
	}
	if used == amount {
		n.Status = models.CreditNoteApplied
	}
	if err := w.db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	if used > 0 {
		share := models.CreditNoteAllocation{
			CreditNoteID: n.ID, InvoiceID: inv.ID, Amount: used, AppliedOn: day, AppliedAt: at, AppliedBy: "Sam Ortiz",
		}
		if err := w.db.Create(&share).Error; err != nil {
			t.Fatal(err)
		}
	}
	return n
}

// overpaid adds a payment to c that left credit over, as one recorded on day
// would be.
func (w *world) overpaid(t *testing.T, c models.Customer, number, day string, credit int64) models.Payment {
	t.Helper()
	p := models.Payment{
		Number: number, CustomerID: c.ID, Status: models.PaymentSucceeded, Method: models.MethodCheck,
		Currency: c.Currency, Amount: credit, Unapplied: credit, ReceivedOn: day, RecordedBy: "Sam Ortiz",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// Credit notes lists every credit note, the newest first, each with its
// customer and the shares of it invoices took, in pages, or one customer's;
// its figures count this year's credit notes and every customer's account
// credit, whatever it came from, in the currency they are billed in.
func TestListAndFigures(t *testing.T) {
	w := newWorld(t)
	summit := w.customer(t, "Summit Peak HOA")
	brightwater := w.customer(t, "Brightwater Orthodontics")
	euro := w.customer(t, "Alpine Chalets")
	if err := w.db.Model(&euro).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}
	euro.Currency = "EUR"
	inv := w.invoice(t, brightwater, "INV-2026-0068", 50000, 0)
	w.kept(t, brightwater, "CN-2025-0009", "2025-11-20", 4000, 4000, &inv)
	w.kept(t, brightwater, "CN-2026-0001", "2026-02-10", 22100, 22100, &inv)
	w.kept(t, summit, "CN-2026-0002", "2026-12-02", 15000, 0, nil)
	w.kept(t, euro, "CN-2026-0003", "2026-12-03", 9000, 2000, &inv)
	w.overpaid(t, summit, "PAY-2026-0001", "2026-11-01", 2500)
	w.overpaid(t, brightwater, "PAY-2026-0002", "2026-11-02", 700)

	list, total, err := w.svc.List(t.Context(), creditnotes.ListOptions{Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range list {
		got = append(got, fmt.Sprintf("%s %s %d", x.Note.Number, x.Customer.Slug, len(x.Applied)))
	}
	want := []string{
		"CN-2026-0003 alpine-chalets 1", "CN-2026-0002 summit-peak-hoa 0", "CN-2026-0001 brightwater-orthodontics 1",
	}
	if total != 4 || !slices.Equal(got, want) {
		t.Errorf("listed %q of %d, want %q of 4", got, total, want)
	}
	if a := list[2].Applied[0]; a.Invoice != "INV-2026-0068" || a.Amount != 22100 || a.On != "2026-02-10" || a.How != "" {
		t.Errorf("the share %+v", a)
	}
	rest, _, err := w.svc.List(t.Context(), creditnotes.ListOptions{Limit: 3, Offset: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 1 || rest[0].Note.Number != "CN-2025-0009" {
		t.Errorf("the second page %+v", rest)
	}
	theirs, total, err := w.svc.List(t.Context(), creditnotes.ListOptions{Customer: summit.Slug, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(theirs) != 1 || theirs[0].Note.Number != "CN-2026-0002" {
		t.Errorf("Summit's credit notes %+v of %d", theirs, total)
	}
	none, total, err := w.svc.List(t.Context(), creditnotes.ListOptions{Customer: w.customer(t, "New Co").Slug, Limit: 50})
	if err != nil || total != 0 || len(none) != 0 {
		t.Errorf("a customer with none lists %+v of %d (%v)", none, total, err)
	}
	_, _, err = w.svc.List(t.Context(), creditnotes.ListOptions{Customer: "nobody", Limit: 50})
	refused(t, err, 422, "customer", `There is no customer "nobody"`)

	f, err := w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if said := fmt.Sprintf("%+v", f); said != "{Issued:{Count:3 Amounts:[{Currency:USD Amount:37100} {Currency:EUR Amount:9000}]} "+
		"Applied:{Count:2 Amounts:[{Currency:USD Amount:22100} {Currency:EUR Amount:2000}]} "+
		"Refunded:{Count:0 Amounts:[{Currency:USD Amount:0}]} "+
		"Held:{Count:3 Amounts:[{Currency:USD Amount:18200} {Currency:EUR Amount:7000}]}}" {
		t.Errorf("figures %s", said)
	}
}

// With no credit notes and no credit, the figures are nothing, in the
// business's currency.
func TestFiguresOfNothing(t *testing.T) {
	w := newWorld(t)
	f, err := w.svc.Figures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	nothing := "{Count:0 Amounts:[{Currency:USD Amount:0}]}"
	if said := fmt.Sprintf("%+v", f); said != "{Issued:"+nothing+" Applied:"+nothing+" Refunded:"+nothing+" Held:"+nothing+"}" {
		t.Errorf("figures %s, want nothing", said)
	}
	hs, err := w.svc.Holdings(t.Context())
	if err != nil || len(hs) != 0 {
		t.Errorf("holdings %+v (%v), want none", hs, err)
	}
}

// Account credit lists each customer holding credit, by name: what payments
// left over on one row, then each credit note's, the oldest first; with
// their next invoice, the first of their subscriptions to run next, and the
// open invoice it can be applied to now. Credit held in another currency than
// the customer is billed in now, which cannot be spent, is left out.
func TestHoldings(t *testing.T) {
	w := newWorld(t)
	summit := w.customer(t, "Summit Peak HOA")
	brightwater := w.customer(t, "Brightwater Orthodontics")
	w.kept(t, summit, "CN-2026-0004", "2026-12-04", 5000, 0, nil)
	w.kept(t, summit, "CN-2026-0002", "2026-12-02", 15000, 0, nil)
	w.overpaid(t, summit, "PAY-2026-0001", "2026-11-01", 2500)
	w.overpaid(t, summit, "PAY-2026-0003", "2026-11-03", 500)
	w.overpaid(t, brightwater, "PAY-2026-0002", "2026-11-02", 700)
	w.subscription(t, summit, 12000, "2027-01-01")
	soon := w.subscription(t, summit, 9000, "2026-12-20")
	w.subscription(t, summit, 4000, "2026-12-20")
	w.invoice(t, summit, "INV-2026-0432", 30000, 0)
	euro := w.customer(t, "Alpine Chalets")
	w.kept(t, euro, "CN-2026-0005", "2026-12-05", 9000, 0, nil)
	if err := w.db.Model(&euro).Update("currency", "EUR").Error; err != nil {
		t.Fatal(err)
	}

	hs, err := w.svc.Holdings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range hs {
		from := "payments"
		if h.Note != nil {
			from = h.Note.Number
		}
		next, on := "none", "none"
		if h.Next != nil {
			next = fmt.Sprintf("%s %d", h.Next.On, h.Next.Amount)
		}
		if h.UseOn != nil {
			on = *h.UseOn.Number
		}
		got = append(got, fmt.Sprintf("%s %s %d next %s on %s", h.Customer.Slug, from, h.Amount, next, on))
	}
	want := []string{
		"brightwater-orthodontics payments 700 next none on none",
		"summit-peak-hoa payments 3000 next 2026-12-20 9000 on INV-2026-0432",
		"summit-peak-hoa CN-2026-0002 15000 next 2026-12-20 9000 on INV-2026-0432",
		"summit-peak-hoa CN-2026-0004 5000 next 2026-12-20 9000 on INV-2026-0432",
	}
	if !slices.Equal(got, want) {
		t.Errorf("holdings\n%q, want\n%q", got, want)
	}

	// A paused subscription's next invoice is the run it resumes with; one
	// paused for good makes none; a run the worker has yet to make is
	// today's; an archived customer's make none.
	until := "2027-02-01"
	if err := w.db.Model(&soon).Updates(map[string]any{
		"status": models.SubscriptionPaused, "paused_until": until,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Subscription{}).Where("amount = ?", 4000).Update("next_run_on", "2026-12-01").
		Error; err != nil {
		t.Fatal(err)
	}
	if o := w.one(t, "CN-2026-0002"); o.Next == nil || *o.Next != (creditnotes.Next{On: "2026-12-08", Amount: 4000}) {
		t.Errorf("next invoice %+v, want the run the worker has yet to make, today", o.Next)
	}
	if err := w.db.Model(&models.Subscription{}).Where("amount = ?", 4000).Update("status", models.SubscriptionEnded).
		Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Subscription{}).Where("amount = ?", 12000).Update("next_run_on", "2027-03-01").
		Error; err != nil {
		t.Fatal(err)
	}
	if o := w.one(t, "CN-2026-0002"); o.Next == nil || *o.Next != (creditnotes.Next{On: "2027-02-01", Amount: 9000}) {
		t.Errorf("next invoice %+v, want the paused one's resuming run", o.Next)
	}
	if err := w.db.Model(&soon).Update("paused_until", nil).Error; err != nil {
		t.Fatal(err)
	}
	if o := w.one(t, "CN-2026-0002"); o.Next == nil || o.Next.On != "2027-03-01" {
		t.Errorf("next invoice %+v, want the active one's, the paused one waiting", o.Next)
	}
	if err := w.db.Model(&summit).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	if o := w.one(t, "CN-2026-0002"); o.Next != nil {
		t.Errorf("an archived customer's next invoice %+v", o.Next)
	}
}

// one is the credit note numbered number's page, failing the test if it
// cannot be read.
func (w *world) one(t *testing.T, number string) *creditnotes.One {
	t.Helper()
	o, err := w.svc.One(t.Context(), number)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// Credit kept comes off the customer's next invoice as it is sent, the
// oldest first whatever it came from; the credit note's page lists the
// share, saying it came off as the invoice was sent, and the history says
// so in the credit note's terms: what it gave, not what the invoice took in
// all.
func TestCreditComesOffTheNextInvoice(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Summit Peak HOA")
	w.overpaid(t, c, "PAY-2026-0001", "2026-11-01", 2500)
	w.issue(t, creditnotes.Input{Customer: c.Slug, Reason: "Down a day", Amount: 15000})
	w.clock = now.Add(24 * time.Hour)
	inv := w.invoice(t, c, "INV-2026-0500", 12000, 0)
	took, err := w.pays.CreditSent(t.Context(), w.db, sam, inv, c)
	if err != nil || took != 12000 {
		t.Fatalf("CreditSent = %d, %v", took, err)
	}
	o := w.one(t, "CN-2026-0001")
	if o.Note.Unused != 5500 || len(o.Applied) != 1 || o.Applied[0].Amount != 9500 || o.Applied[0].How != payments.CreditAtSend ||
		o.Applied[0].On != "2026-12-09" {
		t.Errorf("credit note %+v applied %+v", o.Note, o.Applied)
	}
	if o.UseOn != nil {
		t.Errorf("it can be applied to %+v, with no invoice left owing", o.UseOn)
	}
	if len(o.History) != 2 || o.History[0].Action != payments.ActionCreditApplied ||
		o.History[0].Details != `{"amount":9500,"how":"sent","invoice":"INV-2026-0500"}` ||
		o.History[1].Action != creditnotes.ActionIssued {
		t.Errorf("history %+v", o.History)
	}

	// The next invoice takes the rest, and the customer applies what is
	// left in the portal to one more; each share says how it came.
	second := w.invoice(t, c, "INV-2026-0501", 3000, 0)
	if _, err := w.pays.CreditSent(t.Context(), w.db, sam, second, c); err != nil {
		t.Fatal(err)
	}
	third := w.invoice(t, c, "INV-2026-0502", 9000, 0)
	if _, _, err := w.pays.UseCredit(t.Context(), sam, c, *third.Number); err != nil {
		t.Fatal(err)
	}
	o = w.one(t, "CN-2026-0001")
	var hows []string
	for _, a := range o.Applied {
		hows = append(hows, fmt.Sprintf("%s %d %s", a.Invoice, a.Amount, a.How))
	}
	if want := []string{"INV-2026-0500 9500 sent", "INV-2026-0501 3000 sent", "INV-2026-0502 2500 customer"}; !slices.Equal(hows, want) {
		t.Errorf("applied %q, want %q", hows, want)
	}
	if o.Note.Status != models.CreditNoteApplied || o.Note.Unused != 0 {
		t.Errorf("used up, it is %s holding %d", o.Note.Status, o.Note.Unused)
	}
}
