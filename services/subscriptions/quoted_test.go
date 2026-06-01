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
			Number: "QUO-2026-0090", By: "Dana Whitlock", On: "2026-12-07",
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
