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
	"errors"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// quote keeps a quote for c as the quotes service would have sent it: waiting
// on them until the end of December, adding $390.00 a month, then changed as
// each edit says. Its number tells it apart.
func (w *world) quote(t *testing.T, c *models.Customer, number string, edits ...func(*models.Quote)) models.Quote {
	t.Helper()
	q := models.Quote{
		CustomerID: c.ID, Number: number, Status: models.QuotePending, Title: "Second office",
		IssuedOn: "2026-11-30", ValidUntil: "2026-12-30", Currency: "USD", PreparedByID: 7, Total: 913895,
		MonthlyTotal: 39000, OneTimeAs: models.QuoteOnceInvoice, MonthlyAs: models.QuoteMonthlyOwn,
		CreatedBy: "Sam Ortiz", CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	for _, edit := range edits {
		edit(&q)
	}
	if err := w.db.Create(&q).Error; err != nil {
		t.Fatal(err)
	}
	return q
}

// approved keeps q approved by who on the day on, as staff record a yes.
func (w *world) approved(t *testing.T, q models.Quote, who, on string) {
	t.Helper()
	if err := w.db.Model(&q).Update("status", models.QuoteApproved).Error; err != nil {
		t.Fatal(err)
	}
	d := models.QuoteDecision{
		QuoteID: q.ID, Answer: models.QuoteApproved, Version: q.Version, ByName: who, Through: models.QuoteThroughStaff,
		GivenAs: models.QuoteGivenPhone, GivenOn: on, DecidedAt: now, RecordedBy: "Sam Ortiz",
	}
	if err := w.db.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
}

// A subscription a quote's approval made says which, who approved it and
// when; one made otherwise, or by a quote approved before approvals were
// kept, says nothing of it.
func TestTheApprovalThatMadeASubscription(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	made := w.quote(t, harbor, "QUO-2026-0090")
	w.approved(t, made, "Dana Whitlock", "2026-12-07")
	unkept := w.quote(t, harbor, "QUO-2026-0091", func(q *models.Quote) { q.Status = models.QuoteApproved })
	of := func(id *uint64) models.Subscription {
		sub := w.make(t, care(harbor)).Subscription
		sub.QuoteID = id
		return sub
	}

	tests := []struct {
		name string
		sub  models.Subscription
		want *subscriptions.Approval
	}{
		{"made by an approval", of(&made.ID), &subscriptions.Approval{
			Number: "QUO-2026-0090", Title: "Second office", By: "Dana Whitlock", On: "2026-12-07",
		}},
		{"made otherwise", of(nil), nil},
		{"made before approvals were kept", of(&unkept.ID), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := w.svc.MadeBy(t.Context(), tt.sub)
			if err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
				t.Errorf("made by %+v, want %+v", got, tt.want)
			}
		})
	}

	t.Run("when the database fails", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "quotes"})
		if _, err := w.svc.MadeBy(t.Context(), of(&made.ID)); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("err %v, want the database's", err)
		}
	})
}

// The portal tells a customer on each subscription of the quotes waiting on
// them that approving would add to it, the earliest first: not one that ran
// out or was answered, one that starts a subscription of its own or adds
// nothing a month, nor one whose subscription can no longer take its lines.
func TestTheQuotesWaitingToJoinASubscriptionInThePortal(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	care := w.subscribeFor(t, harbor, from(today))
	backups := w.subscribeFor(t, harbor, from(today), named("Backups"))
	w.set(t, backups, "status", models.SubscriptionEnded)
	w.set(t, backups, "next_run_on", nil)
	joining := func(sub models.Subscription, edits ...func(*models.Quote)) func(*models.Quote) {
		return func(q *models.Quote) {
			q.MonthlyAs, q.SubscriptionID = models.QuoteMonthlyAdd, &sub.ID
			for _, edit := range edits {
				edit(q)
			}
		}
	}
	w.quote(t, harbor, "QUO-2026-0092", joining(care, func(q *models.Quote) { q.MonthlyTotal = 15000 }))
	w.quote(t, harbor, "QUO-2026-0090", joining(care))
	w.quote(t, harbor, "QUO-2026-0089", joining(care, func(q *models.Quote) { q.ValidUntil = "2026-12-07" }))
	w.quote(t, harbor, "QUO-2026-0088", joining(care, func(q *models.Quote) { q.Status = models.QuoteApproved }))
	w.quote(t, harbor, "QUO-2026-0087", joining(care, func(q *models.Quote) { q.MonthlyAs = models.QuoteMonthlyOwn }))
	w.quote(t, harbor, "QUO-2026-0086", joining(care, func(q *models.Quote) { q.MonthlyTotal = 0 }))
	w.quote(t, harbor, "QUO-2026-0085", joining(backups))
	want := []subscriptions.Waiting{{Number: "QUO-2026-0090", Monthly: 39000}, {Number: "QUO-2026-0092", Monthly: 15000}}

	got, err := w.svc.Portal(t.Context(), *harbor)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range got {
		if mine := p.Subscription.ID == care.ID; mine && !slices.Equal(p.Waiting, want) || !mine && p.Waiting != nil {
			t.Errorf("%s has %+v waiting", p.Subscription.Name, p.Waiting)
		}
	}
	one, err := w.svc.PortalOne(t.Context(), *harbor, care.ID)
	if err != nil || !slices.Equal(one.Waiting, want) {
		t.Errorf("its page has %+v waiting, %v", one, err)
	}

	t.Run("when the database fails", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "quotes"})
		if _, err := w.svc.Portal(t.Context(), *harbor); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("err %v, want the database's", err)
		}
	})
}

// A line a quote added keeps the quote when the subscription is saved in its
// editor, which sends back the ID of each line it opened: changed or not,
// in its place or moved, so long as the line is still there. A line the
// editor sends twice, as a line copied is, keeps it once; a line added, or
// one naming a line the subscription does not have, has none.
func TestSavingASubscriptionKeepsTheQuotesLines(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	harbor := w.customer(t, "Harbor & Pine Dental")
	q := w.quote(t, harbor, "QUO-2026-0090")
	other := w.make(t, care(harbor))
	// quoted makes a subscription whose second line the quote added, and the
	// editor's lines for it, which ask, as it opened them, with their IDs.
	quoted := func(t *testing.T) (*subscriptions.One, subscriptions.Input) {
		t.Helper()
		one := w.make(t, care(harbor))
		if err := w.db.Model(&one.Lines[1]).Update("quote_id", q.ID).Error; err != nil {
			t.Fatal(err)
		}
		in := care(harbor)
		in.Kept = []uint64{one.Lines[0].ID, one.Lines[1].ID, one.Lines[2].ID}
		return one, in
	}
	marks := func(t *testing.T, id uint64) []bool {
		t.Helper()
		var lines []models.SubscriptionLine
		if err := w.db.Where("subscription_id = ?", id).Order("line_no").Find(&lines).Error; err != nil {
			t.Fatal(err)
		}
		out := make([]bool, 0, len(lines))
		for _, l := range lines {
			out = append(out, l.QuoteID != nil && *l.QuoteID == q.ID)
		}
		return out
	}

	tests := []struct {
		name string
		edit func(one *subscriptions.One, in *subscriptions.Input)
		want []bool
	}{
		{"saved as it was", func(*subscriptions.One, *subscriptions.Input) {}, []bool{false, true, false}},
		{"its line changed", func(_ *subscriptions.One, in *subscriptions.Input) {
			in.Lines[1].UnitPrice = 12000
		}, []bool{false, true, false}},
		{"its line moved to the top", func(one *subscriptions.One, in *subscriptions.Input) {
			in.Lines[0], in.Lines[1] = in.Lines[1], in.Lines[0]
			in.Kept = []uint64{one.Lines[1].ID, one.Lines[0].ID, one.Lines[2].ID}
		}, []bool{true, false, false}},
		{"a line emptied above it", func(_ *subscriptions.One, in *subscriptions.Input) {
			in.Lines[0] = invoices.LineInput{}
		}, []bool{true, false}},
		{"its line copied", func(one *subscriptions.One, in *subscriptions.Input) {
			in.Lines = slices.Insert(in.Lines, 2, in.Lines[1])
			in.Kept = []uint64{one.Lines[0].ID, one.Lines[1].ID, one.Lines[1].ID, one.Lines[2].ID}
		}, []bool{false, true, false, false}},
		{"its line removed", func(one *subscriptions.One, in *subscriptions.Input) {
			in.Lines = slices.Delete(in.Lines, 1, 2)
			in.Kept = []uint64{one.Lines[0].ID, one.Lines[2].ID}
		}, []bool{false, false}},
		{"sent without the IDs", func(_ *subscriptions.One, in *subscriptions.Input) {
			in.Kept = nil
		}, []bool{false, false, false}},
		{"naming another subscription's line", func(_ *subscriptions.One, in *subscriptions.Input) {
			in.Kept = []uint64{0, other.Lines[1].ID, 0}
		}, []bool{false, false, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			one, in := quoted(t)
			tt.edit(one, &in)
			if _, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in); err != nil {
				t.Fatal(err)
			}
			if got := marks(t, one.Subscription.ID); !slices.Equal(got, tt.want) {
				t.Errorf("the quote's lines %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("nothing is written when nothing changed", func(t *testing.T) {
		one, in := quoted(t)
		before := w.entries(t)
		got, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		if n := w.entries(t); n != before || got.Lines[1].ID != one.Lines[1].ID {
			t.Errorf("%d entries and line %d, want %d and line %d as kept", n, got.Lines[1].ID, before,
				one.Lines[1].ID)
		}
	})
}

// The portal says which quote's approval made a subscription, and which
// lines of its next invoice the quote bills once with it; one made otherwise
// says neither.
func TestTheQuoteThatMadeASubscriptionInThePortal(t *testing.T) {
	w := newWorld(t)
	one := w.due(t)
	harbor := w.customerOf(t, one.Subscription)
	q := w.quote(t, &harbor, "QUO-2026-0091", func(q *models.Quote) { q.Title = "Website care and setup" })
	w.approved(t, q, "Hannah Lee", "2026-12-03")
	w.set(t, one.Subscription, "quote_id", q.ID)
	w.added(t, one.Subscription.ID, line("Website setup", 60000, "", true))
	other := w.subscribeFor(t, &harbor, from(today), named("Backups"))

	subs, err := w.svc.Portal(t.Context(), harbor)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[uint64]subscriptions.Portal{}
	for _, p := range subs {
		byID[p.Subscription.ID] = p
	}
	made := byID[one.Subscription.ID]
	if want := (subscriptions.Approval{
		Number: "QUO-2026-0091", Title: "Website care and setup", By: "Hannah Lee", On: "2026-12-03",
	}); made.MadeBy == nil || *made.MadeBy != want {
		t.Errorf("made by %+v, want %+v", made.MadeBy, want)
	}
	if made.Next == nil || !slices.Equal(made.Next.Once, []bool{false, false, false, true}) ||
		len(made.Next.Sheet.Lines) != 4 || made.Next.Sheet.Lines[3].Description != "Website setup" {
		t.Errorf("the next invoice %+v", made.Next)
	}
	if p := byID[other.ID]; p.MadeBy != nil || p.Next == nil || slices.Contains(p.Next.Once, true) {
		t.Errorf("one made otherwise: made by %+v, next %+v", p.MadeBy, p.Next)
	}

	t.Run("when the database fails", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Row, Table: "quotes"})
		if _, err := w.svc.Portal(t.Context(), harbor); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("err %v, want the database's", err)
		}
	})
}
