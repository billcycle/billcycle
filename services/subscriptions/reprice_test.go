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

package subscriptions_test

import (
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// priceCare saves website care on the price list at price, as its window
// would, doing also in the same transaction.
func (w *world) priceCare(t *testing.T, price int64, also ...products.Also) error {
	t.Helper()
	svc := products.New(w.db, w.rules, products.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	_, err := svc.Change(t.Context(), sam, "web-care", products.Input{
		Name: "Website care", Kind: models.ProductRecurring, Unit: "month", Price: price,
	}, also...)
	return err
}

// billed is what each invoice of the subscription with id comes to before
// tax, with each of its lines' price and amount.
func (w *world) billed(t *testing.T, id uint64) []int64 {
	t.Helper()
	var lines []models.SubscriptionLine
	if err := w.db.Where("subscription_id = ?", id).Order("line_no").Find(&lines).Error; err != nil {
		t.Fatal(err)
	}
	sub := w.sub(t, id)
	out := []int64{sub.Amount, sub.Monthly}
	for _, l := range lines {
		out = append(out, l.UnitPrice, l.Amount)
	}
	return out
}

// A new price given to the subscriptions that bill the product at its price
// changes what each one bills from its next run, its customer emailed the
// new amount and the trail keeping who changed it. Those that do not bill it
// at that price keep theirs: one priced apart from the product, one in
// another currency, one cancelled, ended or paused to its end, and one whose
// customer is archived. Not asked, a new price changes none of them.
func TestANewPriceChangesTheSubscriptionsThatBillIt(t *testing.T) {
	w := newWorld(t)
	p := w.product(t, "web-care", "Website care", 90000)
	made := func(name string, edit func(in *subscriptions.Input), customer ...func(*models.Customer)) uint64 {
		t.Helper()
		in := care(w.customer(t, name, customer...))
		if edit != nil {
			edit(&in)
		}
		return w.make(t, in).Subscription.ID
	}
	harbor := made("Harbor & Pine Dental", nil, func(c *models.Customer) { c.Contact = "Dana Whitlock" })
	w.set(t, w.sub(t, harbor), "status", models.SubscriptionActive)
	maple := made("Maple Street Yoga", nil)
	juniper := made("Juniper Ridge Veterinary", nil)
	w.set(t, w.sub(t, juniper), "status", models.SubscriptionPaused)
	w.set(t, w.sub(t, juniper), "paused_until", "2027-04-01")

	agreed := made("Kestrel Law", func(in *subscriptions.Input) { in.Lines[0].UnitPrice = 80000 })
	loonie := made("Northern Lights Outfitters", nil, func(c *models.Customer) { c.Currency = "CAD" })
	cancelled := made("Wildflower Florist", nil)
	w.set(t, w.sub(t, cancelled), "status", models.SubscriptionActive)
	w.set(t, w.sub(t, cancelled), "cancelled_at", now)
	w.set(t, w.sub(t, cancelled), "cancel_ends_on", "2026-12-31")
	w.set(t, w.sub(t, cancelled), "next_run_on", nil)
	ended := made("Old Mill Brewing Co.", nil)
	w.set(t, w.sub(t, ended), "status", models.SubscriptionEnded)
	w.set(t, w.sub(t, ended), "next_run_on", nil)
	toItsEnd := made("Fox Hollow Farm", nil)
	w.set(t, w.sub(t, toItsEnd), "status", models.SubscriptionPaused)
	w.set(t, w.sub(t, toItsEnd), "paused_until", "2027-06-01")
	w.set(t, w.sub(t, toItsEnd), "ends_on", "2027-03-31")
	archived := made("Quarry Road Auto", nil)
	if err := w.db.Model(&models.Customer{}).Where("slug = ?", "quarry-road-auto").Update("archived_at", now).
		Error; err != nil {
		t.Fatal(err)
	}
	kept := []uint64{agreed, loonie, cancelled, ended, toItsEnd, archived}
	keeps := map[uint64][]int64{}
	for _, id := range kept {
		keeps[id] = w.billed(t, id)
	}

	if n, err := w.svc.ThatBill(t.Context(), *p); err != nil || n != 3 {
		t.Fatalf("%d bill it (%v), want Harbor & Pine, Maple Street and Juniper Ridge", n, err)
	}
	w.clock = now.Add(time.Hour)
	if err := w.priceCare(t, 95000, w.svc.Repricer(sam)); err != nil {
		t.Fatal(err)
	}

	// Each invoice is website care at $950.00 and an hour's changes, less
	// 5%: $997.50 where it was $950.00.
	for _, id := range []uint64{harbor, maple, juniper} {
		if got, want := w.billed(t, id), []int64{99750, 99750, 95000, 95000, 10000, 10000, 0, -5250}; !slices.Equal(got,
			want) {
			t.Errorf("subscription %d bills %v, want %v", id, got, want)
		}
		if s := w.sub(t, id); !s.UpdatedAt.Equal(w.clock) {
			t.Errorf("subscription %d last changed %s, want now", id, s.UpdatedAt)
		}
	}
	for _, id := range kept {
		if got := w.billed(t, id); !slices.Equal(got, keeps[id]) {
			t.Errorf("subscription %d bills %v, want it kept as %v", id, got, keeps[id])
		}
	}
	if got := w.mailed(t, 0); !slices.Equal(got, []string{
		"harbor-and-pine-dental@example.com: Managed IT & website care changes to $997.50 a month",
		"maple-street-yoga@example.com: Managed IT & website care changes to $997.50 a month",
		"juniper-ridge-veterinary@example.com: Managed IT & website care changes to $997.50 a month",
	}) {
		t.Fatalf("emails %q", got)
	}
	if got := w.toldOf(t, 0); got["first"] != "Dana" || billedAs(got, "amount") != "$997.50, 1 months" ||
		billedAs(got, "before") != "$950.00, 1 months" || got["next"] != "Jan 1, 2027" {
		t.Errorf("told Harbor & Pine %v", got)
	}
	if got := w.toldOf(t, 2); got["next"] != "Apr 1, 2027" {
		t.Errorf("told Juniper Ridge %v, want it from the run it resumes with", got)
	}
	if e := w.last(t); e.Actor != "Sam Ortiz" || e.Action != subscriptions.ActionChanged || *e.Subject != juniper ||
		e.Details["amount"] != float64(99750) || e.Details["amount_before"] != float64(95000) ||
		e.Details["product"] != "Website care" {
		t.Errorf("the trail's last %+v", e)
	}

	// They bill it at its new price now, and keep it when it changes again
	// without them.
	if n, err := w.svc.ThatBill(t.Context(), models.Product{ID: p.ID, Price: 95000, Currency: "USD"}); err != nil ||
		n != 3 {
		t.Fatalf("%d bill it at its new price (%v), want 3", n, err)
	}
	if err := w.priceCare(t, 99000); err != nil {
		t.Fatal(err)
	}
	if got := w.billed(t, harbor); got[0] != 99750 || got[2] != 95000 {
		t.Errorf("Harbor & Pine bills %v, want it kept", got)
	}
	if got := w.mailed(t, 3); len(got) != 0 {
		t.Errorf("emails %q, want none", got)
	}
}

// A subscription autopay paused after its last try at an invoice, with no
// day to run again from, still bills the product: a new price changes it,
// and its customer is told the new amount from the run it would resume with
// today, which is the run it resumes with when it is. One with no run left
// after today bills it no more.
func TestANewPriceChangesOneAutopayPaused(t *testing.T) {
	w := newWorld(t)
	p := w.product(t, "web-care", "Website care", 90000)
	id := w.make(t, care(w.customer(t, "Harbor & Pine Dental"))).Subscription.ID
	w.set(t, w.sub(t, id), "status", models.SubscriptionPaused)
	over := w.make(t, care(w.customer(t, "Maple Street Yoga"))).Subscription.ID
	w.set(t, w.sub(t, over), "status", models.SubscriptionPaused)
	w.set(t, w.sub(t, over), "ends_on", "2026-12-31")
	if n, err := w.svc.ThatBill(t.Context(), *p); err != nil || n != 1 {
		t.Fatalf("%d bill it (%v), want the one with a run left", n, err)
	}
	if err := w.priceCare(t, 95000, w.svc.Repricer(sam)); err != nil {
		t.Fatal(err)
	}
	if got := w.billed(t, id); got[0] != 99750 {
		t.Errorf("it bills %v, want the new price", got)
	}
	if got := w.toldOf(t, 0); billedAs(got, "amount") != "$997.50, 1 months" || got["next"] != "Jan 1, 2027" {
		t.Errorf("told %v", got)
	}
	if got := w.mailed(t, 1); len(got) != 0 {
		t.Errorf("emails %q, want the one", got)
	}
	if err := w.svc.Resume(t.Context(), sam, id); err != nil {
		t.Fatal(err)
	}
	if s := w.sub(t, id); s.Status != models.SubscriptionActive || s.NextRunOn == nil || *s.NextRunOn != "2027-01-01" {
		t.Errorf("resumed, it is %s from %v, want active from the day told", s.Status, s.NextRunOn)
	}
}

// A product changed but for its price changes no subscription. One whose
// discount takes all of it bills nothing at either price: its line takes the
// new price, and nobody is told of an amount that stays as it was.
func TestANewPriceTellsOnlyOfANewAmount(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	in := care(w.customer(t, "Harbor & Pine Dental"))
	in.Lines[2].DiscountPercent = 100000
	id := w.make(t, in).Subscription.ID
	if err := w.db.Model(&models.Product{}).Where("slug = ?", "web-care").Update("description", "Backups.").
		Error; err != nil {
		t.Fatal(err)
	}
	entries := w.entries(t)

	// Its description emptied, at the price it had.
	if err := w.priceCare(t, 90000, w.svc.Repricer(sam)); err != nil {
		t.Fatal(err)
	}
	if got := w.entries(t); got != entries+1 {
		t.Errorf("%d entries, want the product's change alone", got-entries)
	}
	if err := w.priceCare(t, 95000, w.svc.Repricer(sam)); err != nil {
		t.Fatal(err)
	}
	if got, want := w.billed(t, id), []int64{0, 0, 95000, 95000, 10000, 10000, 0, -105000}; !slices.Equal(got, want) {
		t.Errorf("bills %v, want %v", got, want)
	}
	if got := w.mailed(t, 0); len(got) != 0 {
		t.Errorf("emails %q, want none", got)
	}
}

// A new price that would take an invoice past the most one can come to is
// refused, and the product and its subscriptions keep their price.
func TestANewPriceAnInvoiceCannotTake(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	in := care(w.customer(t, "Harbor & Pine Dental"))
	in.Lines[0].Quantity = 20000
	w.make(t, in)
	before := w.snapshot(t)

	err := w.priceCare(t, products.MaxPrice, w.svc.Repricer(sam))
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation {
		t.Fatalf("got %v, want the invoice refused", err)
	}
	if after := w.snapshot(t); after != before {
		t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
	}
	var p models.Product
	if err := w.db.Where("slug = ?", "web-care").Take(&p).Error; err != nil || p.Price != 90000 {
		t.Errorf("the product %+v (%v), want its price kept", p, err)
	}
}

// A subscription that has stopped running since it was found billing the
// product, or no longer bills it at that price, is left as it is.
func TestANewPriceLeavesWhatChangedSinceItWasFound(t *testing.T) {
	w := newWorld(t)
	p := w.product(t, "web-care", "Website care", 90000)
	after := *p
	after.Price = 95000
	cancelled := w.make(t, care(w.customer(t, "Wildflower Florist"))).Subscription
	w.set(t, cancelled, "cancelled_at", now)
	w.set(t, cancelled, "cancel_ends_on", "2026-12-31")
	w.set(t, cancelled, "next_run_on", nil)
	in := care(w.customer(t, "Kestrel Law"))
	in.Lines[0].UnitPrice = 80000
	agreed := w.make(t, in).Subscription
	before := w.snapshot(t)

	for _, id := range []uint64{cancelled.ID, agreed.ID} {
		if err := w.svc.RepriceOne(t.Context(), w.db, sam, id, *p, after); err != nil {
			t.Fatalf("subscription %d: %v", id, err)
		}
	}
	if got := w.snapshot(t); got != before {
		t.Errorf("changed what was there:\nbefore %s\nafter  %s", before, got)
	}
}
