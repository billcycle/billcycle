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
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/testsupport"
)

// staffToTell adds the staff a cancellation or a change asked for is told
// to, an Admin and a member of Billing, and those it is not: an Admin turned
// off, an Admin with no address, and a member of Staff.
func (w *world) staffToTell(t *testing.T) {
	t.Helper()
	for _, s := range []models.Staff{
		{Username: "kim", Name: "Kim Admin", Email: "kim@fjordworks.example", Role: models.RoleAdmin},
		{Username: "bea", Name: "Bea Billing", Email: "bea@fjordworks.example", Role: models.RoleBilling},
		{Username: "dee", Name: "Dee Gone", Email: "dee@fjordworks.example", Role: models.RoleAdmin, Disabled: true},
		{Username: "nan", Name: "Nan Nowhere", Role: models.RoleAdmin},
		{Username: "sid", Name: "Sid Staff", Email: "sid@fjordworks.example", Role: models.RoleStaff},
	} {
		s.CreatedAt, s.UpdatedAt = w.clock, w.clock
		if err := w.db.Create(&s).Error; err != nil {
			t.Fatalf("add %s: %v", s.Name, err)
		}
	}
}

// customerOf is the customer sub bills, as the portal has them signed in,
// with Dana Whitlock their contact, who acts for them there.
func (w *world) customerOf(t *testing.T, sub models.Subscription) models.Customer {
	t.Helper()
	if err := w.db.Model(&models.Customer{}).Where("id = ?", sub.CustomerID).
		Update("contact", "Dana Whitlock").Error; err != nil {
		t.Fatal(err)
	}
	var c models.Customer
	if err := w.db.Take(&c, sub.CustomerID).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

// cancelled is care, active, cancelled by its customer today, and the
// customer.
func (w *world) cancelled(t *testing.T) (models.Subscription, models.Customer) {
	t.Helper()
	sub := w.active(t)
	c := w.customerOf(t, sub)
	if err := w.svc.Cancel(t.Context(), audit.Contact(c), c, sub.ID, "Closing the shop"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	return w.sub(t, sub.ID), c
}

// A customer cancels a running subscription in the portal: it runs to the
// day before its next run, the end of the period its latest invoice billed,
// with no next run, and the morning after that day it ends, its next run
// unmade. The customer is told, once, and staff at General's email, as
// Settings › Customer portal names no other address to tell, rather than
// each Admin and member of Billing; the page finds both emails and the
// invoice still owed.
func TestCancelRunsToTheEndOfThePeriodInvoiced(t *testing.T) {
	w := newWorld(t)
	w.staffToTell(t)
	w.rules.v.General.BillingEmail = "billing@fjordworks.example"
	sub := w.active(t)
	c := w.customerOf(t, sub)
	if ends, ok := subscriptions.CancelEnds(sub); !ok || ends != "2026-12-31" {
		t.Fatalf("it would run to %q (%v), want 2026-12-31", ends, ok)
	}
	// A moment past a second, which is not kept: the second is.
	w.clock = now.Add(1500 * time.Millisecond)
	if err := w.svc.Cancel(t.Context(), audit.Contact(c), c, sub.ID, "  Closing the shop after the holidays  "); err != nil {
		t.Fatal(err)
	}
	after := w.sub(t, sub.ID)
	if !after.Cancelled() || after.Status != models.SubscriptionActive || after.NextRunOn != nil ||
		day(after.CancelEndsOn) != "2026-12-31" || after.CancelledBy != "Dana Whitlock" ||
		after.CancelReason != "Closing the shop after the holidays" || !after.CancelledAt.Equal(now.Add(time.Second)) {
		t.Fatalf("after: %s, next %s, ends %s, by %q for %q at %v", after.Status, day(after.NextRunOn),
			day(after.CancelEndsOn), after.CancelledBy, after.CancelReason, after.CancelledAt)
	}
	if _, ok := subscriptions.CancelEnds(after); ok {
		t.Error("a cancelled subscription can be cancelled again")
	}
	e := w.last(t)
	if e.Action != subscriptions.ActionCancelled || e.Actor != "Dana Whitlock" || e.Kind != models.SubjectSubscription ||
		said(t, e.Details) != `{"ends_on":"2026-12-31","name":"Managed IT \u0026 website care",`+
			`"reason":"Closing the shop after the holidays"}` {
		t.Fatalf("the trail: %+v", e)
	}
	want := []string{
		harbor + ": Your subscription is cancelled: it ends Dec 31",
		"billing@fjordworks.example: Harbor & Pine Dental cancelled their subscription",
	}
	if got := w.mailed(t, 1); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("emails:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	told, err := w.svc.Cancellation(t.Context(), after)
	if err != nil {
		t.Fatal(err)
	}
	if o := told.Owed; o == nil || o.Number != "INV-2026-0001" || o.Payable != 95000 || o.DueOn != "2027-01-07" {
		t.Fatalf("owed %+v, want INV-2026-0001, $950.00, due Jan 7", told.Owed)
	}
	var to []string
	for _, e := range told.Told {
		to = append(to, e.ToAddress)
	}
	if strings.Join(to, " ") != harbor+" billing@fjordworks.example" || subscriptions.ToldStaff(told.Told[0]) ||
		!subscriptions.ToldStaff(told.Told[1]) {
		t.Fatalf("told %v, the customer first", to)
	}

	// It runs to the last day, and ends the morning after, with no run made
	// and nobody emailed.
	if pass := w.runDue(t, "2026-12-31"); pass != (subscriptions.Pass{}) || !w.sub(t, sub.ID).Cancelled() {
		t.Fatalf("on its last day: %+v, cancelled %v", pass, w.sub(t, sub.ID).Cancelled())
	}
	emails := len(w.mailed(t, 0))
	if pass := w.runDue(t, "2027-01-01"); pass != (subscriptions.Pass{}) {
		t.Fatalf("the morning after made %+v", pass)
	}
	ended := w.sub(t, sub.ID)
	if ended.Status != models.SubscriptionEnded || ended.Cancelled() || ended.CancelledAt == nil {
		t.Fatalf("the morning after: %s, cancelled %v", ended.Status, ended.Cancelled())
	}
	if e := w.lastOf(t, subscriptions.ActionEnded); e.Actor != "BillCycle" ||
		said(t, e.Details) != `{"cancelled":true,"name":"Managed IT \u0026 website care","runs":1}` {
		t.Fatalf("the trail: %+v", e)
	}
	if len(w.invoicesOf(t, sub.ID)) != 1 || len(w.mailed(t, 0)) != emails {
		t.Fatalf("the end made %d invoices and %d emails", len(w.invoicesOf(t, sub.ID)), len(w.mailed(t, 0))-emails)
	}
	if err := w.svc.EndOne(t.Context(), sub.ID, "2027-01-02"); err != nil {
		t.Fatalf("ending it again: %v", err)
	}
	if n := len(w.actions(t)); w.actions(t)[n-1] != subscriptions.ActionEnded || w.actions(t)[n-2] == subscriptions.ActionEnded {
		t.Fatalf("ended twice: %v", w.actions(t))
	}
}

// A cancellation tells staff at the address Settings › Customer portal names,
// or at General's email while it names none, once, as the business's billing
// by name, saying it went there; and each Admin and member of Billing when
// there is neither. The page finds the emails that told staff as theirs.
func TestTellStaffAt(t *testing.T) {
	tests := []struct {
		name, at, billing, business string
		want                        []string
		// to is who the email to staff went to, by name, and toldAt the
		// address it says it went to, for the first.
		to, toldAt string
	}{
		{"at the address named", "cancellations@fjordworks.example", "billing@fjordworks.example", "Fjord Works",
			[]string{"cancellations@fjordworks.example: Harbor & Pine Dental cancelled their subscription"},
			"Fjord Works billing", "cancellations@fjordworks.example"},
		{"at General's email, with none named", "", "billing@fjordworks.example", "Fjord Works",
			[]string{"billing@fjordworks.example: Harbor & Pine Dental cancelled their subscription"},
			"Fjord Works billing", "billing@fjordworks.example"},
		{"at the address named, for a business with no name", "cancellations@fjordworks.example", "", "",
			[]string{"cancellations@fjordworks.example: Harbor & Pine Dental cancelled their subscription"},
			"", "cancellations@fjordworks.example"},
		{"each Admin and member of Billing, with neither", "", "", "Fjord Works", []string{
			"kim@fjordworks.example: Harbor & Pine Dental cancelled their subscription",
			"bea@fjordworks.example: Harbor & Pine Dental cancelled their subscription",
		}, "Kim Admin", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.staffToTell(t)
			w.rules.v.Portal.TellStaffAt, w.rules.v.General.BillingEmail = tt.at, tt.billing
			w.rules.v.General.BusinessName = tt.business
			sub, _ := w.cancelled(t)
			want := append([]string{harbor + ": Your subscription is cancelled: it ends Dec 31"}, tt.want...)
			if got := w.mailed(t, 1); strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Fatalf("emails:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			var first models.Email
			if err := w.db.Where("template = ?", mailer.TemplateSubscriptionCancelledStaff).Order("id").
				Take(&first).Error; err != nil {
				t.Fatal(err)
			}
			if at, _ := first.Kept["told_at"].(string); first.ToName != tt.to || at != tt.toldAt {
				t.Errorf("staff were told as %q, saying it went to %q", first.ToName, at)
			}
			told, err := w.svc.Cancellation(t.Context(), sub)
			if err != nil {
				t.Fatal(err)
			}
			staff := 0
			for _, e := range told.Told {
				if subscriptions.ToldStaff(e) {
					staff++
				}
			}
			if len(told.Told) != len(want) || staff != len(tt.want) {
				t.Fatalf("the page finds %d emails, %d to staff", len(told.Told), staff)
			}
		})
	}
}

// Keeping a cancelled subscription, by its customer in the portal or by staff
// as the customer asked them, puts its next run back and clears the
// cancellation, emailing nobody; its next run is made on its day. Cancelled
// again, it is told of again.
func TestKeepPutsItsNextRunBack(t *testing.T) {
	tests := []struct {
		name    string
		keep    func(ctx context.Context, w *world, c models.Customer, id uint64) error
		actor   string
		details string
	}{
		{"by the customer", func(ctx context.Context, w *world, c models.Customer, id uint64) error {
			return w.svc.Keep(ctx, audit.Contact(c), c, id)
		}, "Dana Whitlock", `{"name":"Managed IT \u0026 website care","next_run_on":"2027-01-01"}`},
		{"by staff, as the customer asked", func(ctx context.Context, w *world, _ models.Customer, id uint64) error {
			return w.svc.KeepGoing(ctx, sam, id, "  By phone ")
		}, "Sam Ortiz", `{"how":"By phone","name":"Managed IT \u0026 website care","next_run_on":"2027-01-01"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub, c := w.cancelled(t)
			emails := len(w.mailed(t, 0))
			if err := tt.keep(t.Context(), w, c, sub.ID); err != nil {
				t.Fatal(err)
			}
			after := w.sub(t, sub.ID)
			if after.Cancelled() || after.CancelledAt != nil || after.CancelledBy != "" || after.CancelReason != "" ||
				after.CancelEndsOn != nil || day(after.NextRunOn) != "2027-01-01" ||
				after.Status != models.SubscriptionActive {
				t.Fatalf("after: %s, next %s, cancelled %v by %q for %q to %s", after.Status, day(after.NextRunOn),
					after.CancelledAt, after.CancelledBy, after.CancelReason, day(after.CancelEndsOn))
			}
			if e := w.last(t); e.Action != subscriptions.ActionKept || e.Actor != tt.actor || said(t, e.Details) != tt.details {
				t.Fatalf("the trail: %+v", e)
			}
			if got := len(w.mailed(t, 0)); got != emails {
				t.Fatalf("keeping it sent %d emails", got-emails)
			}
			if pass := w.runDue(t, "2027-01-01"); pass != (subscriptions.Pass{Made: 1, Sent: 1}) {
				t.Fatalf("January made %+v", pass)
			}
		})
	}

	t.Run("cancelled again", func(t *testing.T) {
		w := newWorld(t)
		sub, c := w.cancelled(t)
		if err := w.svc.Keep(t.Context(), audit.Contact(c), c, sub.ID); err != nil {
			t.Fatal(err)
		}
		w.clock = now.Add(time.Minute)
		if err := w.svc.Cancel(t.Context(), audit.Contact(c), c, sub.ID, ""); err != nil {
			t.Fatal(err)
		}
		want := []string{
			harbor + ": Your subscription is cancelled: it ends Dec 31",
			harbor + ": Your subscription is cancelled: it ends Dec 31",
		}
		if got := w.mailed(t, 1); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("emails %v, want the customer's twice", got)
		}
		after := w.sub(t, sub.ID)
		if after.CancelReason != "" || !after.CancelledAt.Equal(now.Add(time.Minute)) {
			t.Fatalf("cancelled again at %v for %q", after.CancelledAt, after.CancelReason)
		}
		told, err := w.svc.Cancellation(t.Context(), after)
		if err != nil {
			t.Fatal(err)
		}
		var emails []models.Email
		if err := w.db.Where("template = ?", "subscription_cancelled").Order("id").Find(&emails).Error; err != nil {
			t.Fatal(err)
		}
		if len(told.Told) != 1 || told.Told[0].ID != emails[1].ID {
			t.Fatalf("told %+v, want only the second cancellation's email", told.Told)
		}
	})
}

// A cancellation is refused for another customer's subscription, as though
// it did not exist, for one cancelled already, and for one that is not
// running; each refusal leaves everything as it was.
func TestCancelRefuses(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, w *world, sub models.Subscription)
		other  bool
		status int
		says   string
	}{
		{"another customer's", nil, true, http.StatusNotFound, "There is no subscription"},
		{"cancelled already", func(t *testing.T, w *world, sub models.Subscription) {
			c := w.customerOf(t, sub)
			if err := w.svc.Cancel(t.Context(), audit.Contact(c), c, sub.ID, ""); err != nil {
				t.Fatal(err)
			}
		}, false, http.StatusConflict, "cancelled already, and runs to December 31, 2026"},
		{"paused", func(t *testing.T, w *world, sub models.Subscription) {
			if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
				t.Fatal(err)
			}
		}, false, http.StatusConflict, "Only a subscription that is running"},
		{"ended", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "status", models.SubscriptionEnded)
		}, false, http.StatusConflict, "Only a subscription that is running"},
		{"scheduled", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "status", models.SubscriptionScheduled)
		}, false, http.StatusConflict, "Only a subscription that is running"},
		{"with no next run", func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "next_run_on", nil)
		}, false, http.StatusConflict, "Only a subscription that is running"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			if tt.change != nil {
				tt.change(t, w, sub)
			}
			c := w.customerOf(t, sub)
			if tt.other {
				c = *w.customer(t, "Wildflower Florist")
			}
			before := w.made(t)
			e, _ := refusal(t, w.svc.Cancel(t.Context(), audit.Contact(c), c, sub.ID, "Too dear"))
			if e.Status != tt.status || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("refused %d %q, want %d %q", e.Status, e.Message, tt.status, tt.says)
			}
			if after := w.made(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// Keeping is refused for one not cancelled, one ended, and another
// customer's; staff must say how the customer asked.
func TestKeepRefuses(t *testing.T) {
	byCustomer := func(ctx context.Context, w *world, c models.Customer, id uint64) error {
		return w.svc.Keep(ctx, audit.Contact(c), c, id)
	}
	byStaff := func(how string) func(ctx context.Context, w *world, c models.Customer, id uint64) error {
		return func(ctx context.Context, w *world, _ models.Customer, id uint64) error {
			return w.svc.KeepGoing(ctx, sam, id, how)
		}
	}
	tests := []struct {
		name   string
		cancel bool
		change func(t *testing.T, w *world, sub models.Subscription)
		other  bool
		keep   func(ctx context.Context, w *world, c models.Customer, id uint64) error
		field  string
		says   string
	}{
		{"not cancelled", false, nil, false, byCustomer, "", "It is not cancelled."},
		{"not cancelled, by staff", false, nil, false, byStaff("By phone"), "", "It is not cancelled."},
		{"ended", true, func(t *testing.T, w *world, sub models.Subscription) {
			w.set(t, sub, "status", models.SubscriptionEnded)
		}, false, byCustomer, "", "has ended"},
		{"another customer's", true, nil, true, byCustomer, "", "There is no subscription"},
		{"by staff, not saying how", true, nil, false, byStaff("  "), "how", "Say how the customer asked"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			c := w.customerOf(t, sub)
			if tt.cancel {
				sub, c = w.cancelledFrom(t, sub, c)
			}
			if tt.change != nil {
				tt.change(t, w, sub)
			}
			if tt.other {
				c = *w.customer(t, "Wildflower Florist")
			}
			before := w.made(t)
			e, field := refusal(t, tt.keep(t.Context(), w, c, sub.ID))
			if field != tt.field || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("refused %q on %q, want %q on %q", e.Message, field, tt.says, tt.field)
			}
			if after := w.made(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// cancelledFrom is sub cancelled by c, as the portal would, and c.
func (w *world) cancelledFrom(t *testing.T, sub models.Subscription, c models.Customer) (models.Subscription, models.Customer) {
	t.Helper()
	if err := w.svc.Cancel(t.Context(), audit.Contact(c), c, sub.ID, ""); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	return w.sub(t, sub.ID), c
}

// A cancelled subscription runs to its day as it is: staff cannot run it,
// pause it, skip its run, change it or set its end, only keep it going or
// end it now, which ends it today, its cancellation kept.
func TestACancelledSubscriptionIsOnlyKeptOrEnded(t *testing.T) {
	tests := []struct {
		name string
		do   func(ctx context.Context, w *world, sub models.Subscription) error
		says string
	}{
		{"run now", func(ctx context.Context, w *world, sub models.Subscription) error {
			return w.svc.RunNow(ctx, sam, sub.ID)
		}, "Its customer cancelled it"},
		{"pause", func(ctx context.Context, w *world, sub models.Subscription) error {
			return w.svc.Pause(ctx, sam, sub.ID, "2027-02-15")
		}, "Its customer cancelled it"},
		{"skip", func(ctx context.Context, w *world, sub models.Subscription) error {
			return w.svc.Skip(ctx, sam, sub.ID, false, "")
		}, "Its customer cancelled it"},
		{"change", func(ctx context.Context, w *world, sub models.Subscription) error {
			var c models.Customer
			if err := w.db.Take(&c, sub.CustomerID).Error; err != nil {
				return err
			}
			in := care(&c)
			in.Name = "Website care"
			_, err := w.svc.Change(ctx, sam, sub.ID, in)
			return err
		}, "Its customer cancelled it"},
		{"end after its next run", func(ctx context.Context, w *world, sub models.Subscription) error {
			return w.svc.End(ctx, sam, sub.ID, subscriptions.EndAfterNext, "", false)
		}, "end it now, or let it run to then"},
		{"end on a day", func(ctx context.Context, w *world, sub models.Subscription) error {
			return w.svc.End(ctx, sam, sub.ID, subscriptions.EndOn, "2026-12-20", false)
		}, "end it now, or let it run to then"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub, _ := w.cancelled(t)
			before := w.made(t)
			e, _ := refusal(t, tt.do(t.Context(), w, sub))
			if e.Status != http.StatusConflict || !strings.Contains(e.Message, tt.says) ||
				!strings.Contains(e.Message, "December 31, 2026") {
				t.Fatalf("refused %d %q, want 409 %q naming its day", e.Status, e.Message, tt.says)
			}
			if after := w.made(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}

	t.Run("end it now", func(t *testing.T) {
		w := newWorld(t)
		sub, _ := w.cancelled(t)
		if err := w.svc.End(t.Context(), sam, sub.ID, subscriptions.EndNow, "", false); err != nil {
			t.Fatal(err)
		}
		after := w.sub(t, sub.ID)
		if after.Status != models.SubscriptionEnded || after.Cancelled() || day(after.CancelEndsOn) != "2026-12-31" {
			t.Fatalf("after: %s, cancelled %v, to %s", after.Status, after.Cancelled(), day(after.CancelEndsOn))
		}
		if err := w.svc.EndOne(t.Context(), sub.ID, "2027-01-01"); err != nil {
			t.Fatal(err)
		}
		if e := w.last(t); e.Actor != "Sam Ortiz" {
			t.Fatalf("ended again by %s", e.Actor)
		}
	})
}

// A change asked for in the portal emails each Admin and member of Billing,
// in the customer's words, with the day it would start from, and the trail
// keeps it; nothing about the subscription changes. A paused one can be
// asked about too.
func TestAskForAChangeTellsStaff(t *testing.T) {
	for _, paused := range []bool{false, true} {
		t.Run(map[bool]string{false: "running", true: "paused"}[paused], func(t *testing.T) {
			w := newWorld(t)
			w.staffToTell(t)
			sub := w.active(t)
			c := w.customerOf(t, sub)
			if paused {
				if err := w.svc.Pause(t.Context(), sam, sub.ID, "2027-02-15"); err != nil {
					t.Fatal(err)
				}
			}
			before := said(t, w.sub(t, sub.ID))
			if err := w.svc.AskForChange(t.Context(), audit.Contact(c), c, sub.ID, subscriptions.ChangeAsked{
				What: subscriptions.ChangeAdd, More: "  Two more seats for the hygienists.  ", From: " 2027-01-01 ",
			}); err != nil {
				t.Fatal(err)
			}
			want := []string{
				"kim@fjordworks.example: Harbor & Pine Dental asked for a change to Managed IT & website care",
				"bea@fjordworks.example: Harbor & Pine Dental asked for a change to Managed IT & website care",
			}
			if got := w.mailed(t, 1); strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Fatalf("emails:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			e := w.last(t)
			if e.Action != subscriptions.ActionChangeAsked || e.Actor != "Dana Whitlock" ||
				said(t, e.Details) != `{"from":"2027-01-01","more":"Two more seats for the hygienists.",`+
					`"name":"Managed IT \u0026 website care","what":"add"}` {
				t.Fatalf("the trail: %+v", e)
			}
			if after := said(t, w.sub(t, sub.ID)); after != before {
				t.Fatalf("asking changed the subscription:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// A change asked for is refused when it does not say what or how, from a day
// that is not one or has passed, for one cancelled, ended or yet to start,
// for another customer's, and past five in an hour.
func TestAskForAChangeRefuses(t *testing.T) {
	ask := subscriptions.ChangeAsked{What: subscriptions.ChangeRemove, More: "One seat fewer."}
	tests := []struct {
		name   string
		in     func(subscriptions.ChangeAsked) subscriptions.ChangeAsked
		change func(t *testing.T, w *world, sub models.Subscription, c models.Customer)
		other  bool
		status int
		field  string
		says   string
	}{
		{"no what", func(in subscriptions.ChangeAsked) subscriptions.ChangeAsked { in.What = "end"; return in },
			nil, false, http.StatusUnprocessableEntity, "what", "Choose what you would like"},
		{"no words", func(in subscriptions.ChangeAsked) subscriptions.ChangeAsked { in.More = "  "; return in },
			nil, false, http.StatusUnprocessableEntity, "more", "Say what you would like changed"},
		{"not a day", func(in subscriptions.ChangeAsked) subscriptions.ChangeAsked { in.From = "January"; return in },
			nil, false, http.StatusUnprocessableEntity, "from", "Choose the day"},
		{"a day gone", func(in subscriptions.ChangeAsked) subscriptions.ChangeAsked { in.From = "2026-12-07"; return in },
			nil, false, http.StatusUnprocessableEntity, "from", "today or a later day"},
		{"cancelled", nil, func(t *testing.T, w *world, sub models.Subscription, c models.Customer) {
			w.cancelledFrom(t, sub, c)
		}, false, http.StatusConflict, "", "It is cancelled"},
		{"ended", nil, func(t *testing.T, w *world, sub models.Subscription, _ models.Customer) {
			w.set(t, sub, "status", models.SubscriptionEnded)
		}, false, http.StatusConflict, "", "running or paused"},
		{"yet to start", nil, func(t *testing.T, w *world, sub models.Subscription, _ models.Customer) {
			w.set(t, sub, "status", models.SubscriptionScheduled)
		}, false, http.StatusConflict, "", "running or paused"},
		{"another customer's", nil, nil, true, http.StatusNotFound, "", "There is no subscription"},
		{"a sixth in an hour", nil, func(t *testing.T, w *world, sub models.Subscription, c models.Customer) {
			for range 5 {
				if err := w.svc.AskForChange(t.Context(), audit.Contact(c), c, sub.ID, ask); err != nil {
					t.Fatal(err)
				}
				w.clock = w.clock.Add(time.Minute)
			}
		}, false, http.StatusTooManyRequests, "", "asked for 5 changes in the last hour"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.staffToTell(t)
			sub := w.active(t)
			c := w.customerOf(t, sub)
			if tt.change != nil {
				tt.change(t, w, sub, c)
			}
			if tt.other {
				c = *w.customer(t, "Wildflower Florist")
			}
			in := ask
			if tt.in != nil {
				in = tt.in(in)
			}
			before := w.made(t)
			e, field := refusal(t, w.svc.AskForChange(t.Context(), audit.Contact(c), c, sub.ID, in))
			if e.Status != tt.status || field != tt.field || !strings.Contains(e.Message, tt.says) {
				t.Fatalf("refused %d %q on %q, want %d %q on %q", e.Status, e.Message, field, tt.status, tt.says,
					tt.field)
			}
			if after := w.made(t); after != before {
				t.Errorf("the refusal changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}

	t.Run("an hour later", func(t *testing.T) {
		w := newWorld(t)
		sub := w.active(t)
		c := w.customerOf(t, sub)
		for range 5 {
			if err := w.svc.AskForChange(t.Context(), audit.Contact(c), c, sub.ID, ask); err != nil {
				t.Fatal(err)
			}
		}
		w.clock = w.clock.Add(time.Hour + time.Second)
		if err := w.svc.AskForChange(t.Context(), audit.Contact(c), c, sub.ID, ask); err != nil {
			t.Fatalf("an hour later: %v", err)
		}
	})
}

// The list's Cancelled tab holds the cancelled subscriptions yet to end,
// which are counted among the active ones too; the figures say how many and
// the soonest day one runs to; and by next run a cancelled one comes by that
// day.
func TestTheListHasTheCancelledOnes(t *testing.T) {
	w := newWorld(t)
	sub, _ := w.cancelled(t)
	// Another customer's, running on, whose next run is after the day the
	// cancelled one runs to.
	other := w.subscribeFor(t, w.customer(t, "Atlas Fabrication"), from("2027-01-15"))
	w.set(t, other, "status", models.SubscriptionActive)

	found, total, err := w.svc.List(t.Context(), subscriptions.ListOptions{Status: subscriptions.StatusCancelled, Limit: 10})
	if err != nil || total != 1 || len(found) != 1 || found[0].Subscription.ID != sub.ID {
		t.Fatalf("the Cancelled tab: %d of %d, %v", len(found), total, err)
	}
	all, _, err := w.svc.List(t.Context(), subscriptions.ListOptions{Limit: 10})
	if err != nil || len(all) != 2 || all[0].Subscription.ID != sub.ID {
		t.Fatalf("by next run: %d, first %d, %v", len(all), all[0].Subscription.ID, err)
	}
	counts, err := w.svc.Counts(t.Context(), subscriptions.ListOptions{})
	if err != nil || counts != (subscriptions.Counts{All: 2, Active: 2, Cancelled: 1}) {
		t.Fatalf("counts %+v, %v", counts, err)
	}
	figures, err := w.svc.Figures(t.Context())
	if err != nil || figures.Active != 2 || figures.Cancelled != 1 || day(figures.CancelledEnds) != "2026-12-31" {
		t.Fatalf("figures: %d active, %d cancelled to %s, %v", figures.Active, figures.Cancelled,
			day(figures.CancelledEnds), err)
	}
	if _, _, err := w.svc.List(t.Context(), subscriptions.ListOptions{Status: "kept"}); err == nil ||
		!strings.Contains(err.Error(), "or cancelled") {
		t.Fatalf("an unknown status: %v", err)
	}

	w.runDue(t, "2027-01-01")
	if counts, _ := w.svc.Counts(t.Context(), subscriptions.ListOptions{}); counts.Cancelled != 0 || counts.Ended != 1 {
		t.Fatalf("once it ended: %+v", counts)
	}
	if figures, _ := w.svc.Figures(t.Context()); figures.Cancelled != 0 || figures.CancelledEnds != nil {
		t.Fatalf("once it ended: %d cancelled to %s", figures.Cancelled, day(figures.CancelledEnds))
	}
}

// Settings › Customer portal says which subscription a customer cancelled
// last, and whose it is: none before the first, the later of two, the one
// before once the later is kept going, and one that has ended as cancelled,
// as its page still says it was.
func TestTheLastCancelled(t *testing.T) {
	w := newWorld(t)
	if last, err := w.svc.LastCancelled(t.Context()); err != nil || last != nil {
		t.Fatalf("before any: %+v, %v", last, err)
	}
	first, c := w.cancelled(t)
	last := func(want models.Subscription, whose string) {
		t.Helper()
		got, err := w.svc.LastCancelled(t.Context())
		if err != nil || got == nil || got.Subscription.ID != want.ID || got.Customer.Name != whose {
			t.Fatalf("LastCancelled = %+v, %v, want %d of %s", got, err, want.ID, whose)
		}
	}
	last(first, c.Name)

	// Another customer's, cancelled an hour later.
	other := w.subscribeFor(t, w.customer(t, "Atlas Fabrication"), from("2027-01-15"))
	w.set(t, other, "status", models.SubscriptionActive)
	w.set(t, other, "cancelled_at", w.clock.Add(time.Hour))
	w.set(t, other, "cancel_ends_on", "2027-01-14")
	last(other, "Atlas Fabrication")

	if err := w.svc.KeepGoing(t.Context(), sam, other.ID, "By phone"); err != nil {
		t.Fatal(err)
	}
	last(first, c.Name)
	w.runDue(t, "2027-01-01")
	if ended := w.sub(t, first.ID); ended.Status != models.SubscriptionEnded {
		t.Fatalf("the first is %s, want it ended", ended.Status)
	}
	last(first, c.Name)
}

// In the portal a cancelled subscription has no next invoice: the one its
// next run would have made is the one it forwent, which keeping it makes.
func TestThePortalShowsTheRunACancellationForwent(t *testing.T) {
	w := newWorld(t)
	sub, c := w.cancelled(t)
	one, err := w.svc.PortalOne(t.Context(), c, sub.ID)
	if err != nil {
		t.Fatal(err)
	}
	if one.Next != nil || one.Forgone == nil || one.Forgone.Run.On != "2027-01-01" ||
		one.Forgone.Sheet.Invoice.Total != 95000 {
		t.Fatalf("next %+v, forgone %+v", one.Next, one.Forgone)
	}
	if err := w.svc.Keep(t.Context(), audit.Contact(c), c, sub.ID); err != nil {
		t.Fatal(err)
	}
	if one, err = w.svc.PortalOne(t.Context(), c, sub.ID); err != nil || one.Forgone != nil || one.Next == nil ||
		one.Next.Run.On != "2027-01-01" {
		t.Fatalf("kept: next %+v, forgone %+v, %v", one.Next, one.Forgone, err)
	}
}

// Each statement a cancellation, keeping, a change asked for or the end of a
// cancelled one sends, failed in turn, is an error that says what was being
// done, and leaves everything as it was.
func TestACancellationThatFailsChangesNothing(t *testing.T) {
	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	op := func(o testsupport.Op, table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: o, Table: table, After: after}
	}
	type action func(ctx context.Context, w *world, sub models.Subscription, c models.Customer) error
	cancel := func(ctx context.Context, w *world, sub models.Subscription, c models.Customer) error {
		return w.svc.Cancel(ctx, audit.Contact(c), c, sub.ID, "")
	}
	keep := func(ctx context.Context, w *world, sub models.Subscription, c models.Customer) error {
		return w.svc.Keep(ctx, audit.Contact(c), c, sub.ID)
	}
	ask := func(ctx context.Context, w *world, sub models.Subscription, c models.Customer) error {
		return w.svc.AskForChange(ctx, audit.Contact(c), c, sub.ID,
			subscriptions.ChangeAsked{What: subscriptions.ChangeOther, More: "Bill us yearly."})
	}
	end := func(ctx context.Context, w *world, sub models.Subscription, _ models.Customer) error {
		return w.svc.EndOne(ctx, sub.ID, "2027-01-01")
	}
	told := func(ctx context.Context, w *world, sub models.Subscription, _ models.Customer) error {
		_, err := w.svc.Cancellation(ctx, sub)
		return err
	}
	tests := []struct {
		name      string
		cancelled bool
		do        action
		fault     testsupport.Fault
		says      string
	}{
		{"cancelling: finding it", false, cancel, q("subscriptions", 0), "find the subscription"},
		{"cancelling: saving it", false, cancel, op(testsupport.Update, "subscriptions", 0), "cancel the subscription"},
		{"cancelling: its history", false, cancel, op(testsupport.Create, "subscription_changes", 0),
			"write the subscription's history"},
		{"cancelling: its trail", false, cancel, op(testsupport.Create, "activity", 0), "record subscriptions.cancelled"},
		{"cancelling: its customer", false, cancel, q("customers", 0), "find the subscription's customer"},
		{"cancelling: what it leaves owed", false, cancel, q("invoices", 0), "find what the subscription leaves owed"},
		{"cancelling: its last invoice", false, cancel, q("invoices", 1), "find the subscription's last invoice"},
		{"cancelling: the customer's email", false, cancel, op(testsupport.Create, "emails", 0),
			"subscription_cancelled"},
		{"cancelling: the staff's email", false, cancel, op(testsupport.Create, "emails", 1),
			"subscription_cancelled_staff"},
		{"keeping: finding it", true, keep, q("subscriptions", 0), "find the subscription"},
		{"keeping: saving it", true, keep, op(testsupport.Update, "subscriptions", 0), "keep the subscription"},
		{"keeping: its history", true, keep, op(testsupport.Delete, "subscription_changes", 0),
			"take the cancellation off the subscription's history"},
		{"keeping: its trail", true, keep, op(testsupport.Create, "activity", 0), "record subscriptions.kept"},
		{"asking: finding it", false, ask, q("subscriptions", 0), "find the subscription"},
		{"asking: counting", false, ask, q("activity", 0), "count the changes asked for"},
		{"asking: its trail", false, ask, op(testsupport.Create, "activity", 0), "record subscriptions.change_asked"},
		{"asking: its customer", false, ask, q("customers", 0), "find the subscription's customer"},
		{"asking: the staff", false, ask, q("staff", 0), "find the staff to tell"},
		{"asking: the email", false, ask, op(testsupport.Create, "emails", 0), "subscription_change"},
		{"ending: finding it", true, end, q("subscriptions", 0), "find the subscription"},
		{"ending: saving it", true, end, op(testsupport.Update, "subscriptions", 0), "end the subscription"},
		{"ending: its history", true, end, op(testsupport.Create, "subscription_changes", 0),
			"write the subscription's history"},
		{"ending: its trail", true, end, op(testsupport.Create, "activity", 0), "record subscriptions.ended"},
		{"its page: what it leaves owed", true, told, q("invoices", 0), "find what the subscription leaves owed"},
		{"its page: who was told", true, told, q("emails", 0), "find who was told of the cancellation"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.staffToTell(t)
			w.rules.v.Portal.TellStaffAt = "cancellations@fjordworks.example"
			sub := w.active(t)
			c := w.customerOf(t, sub)
			if tt.cancelled {
				sub, c = w.cancelledFrom(t, sub, c)
			}
			before := w.made(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				err := tt.do(t.Context(), w, sub, c)
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
				if _, ok := apierr.As(err); ok {
					t.Errorf("the failure %v reads as the client's fault", err)
				}
			})
			if after := w.made(t); after != before {
				t.Errorf("the failure changed what was there:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// A cancelled subscription that cannot end, or cannot even be found, is left
// for the next pass, which ends it; the pass says what failed.
func TestACancelledOneThatCannotEndIsLeftForTheNextPass(t *testing.T) {
	tests := []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"finding them", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions", After: 1},
			"find the cancelled subscriptions that end"},
		{"ending one", testsupport.Fault{Op: testsupport.Update, Table: "subscriptions"}, "end cancelled subscription"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub, _ := w.cancelled(t)
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.svc.RunDue(t.Context(), "2027-01-01")
				if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
					t.Fatalf("got %v, want the failure, saying %q", err, tt.says)
				}
			})
			if after := w.sub(t, sub.ID); !after.Cancelled() {
				t.Fatalf("after the failure: %s, cancelled %v", after.Status, after.Cancelled())
			}
			w.runDue(t, "2027-01-01")
			if after := w.sub(t, sub.ID); after.Status != models.SubscriptionEnded {
				t.Fatalf("the next pass left it %s", after.Status)
			}
		})
	}
}

// A cancellation leaves owed the newest invoice still to pay: none when each
// is paid, and none while a bank payment that pays the rest clears.
func TestACancellationLeavesOwedWhatIsStillToPay(t *testing.T) {
	tests := []struct {
		name   string
		column string
		value  any
	}{
		{"paid", "status", models.InvoicePaid},
		{"clearing", "amount_clearing", 95000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			sub := w.active(t)
			if err := w.db.Model(&models.Invoice{}).Where("subscription_id = ?", sub.ID).
				Update(tt.column, tt.value).Error; err != nil {
				t.Fatal(err)
			}
			sub, _ = w.cancelledFrom(t, sub, w.customerOf(t, sub))
			told, err := w.svc.Cancellation(t.Context(), sub)
			if err != nil || told.Owed != nil || len(told.Told) != 1 {
				t.Fatalf("owed %+v, told %d, %v", told.Owed, len(told.Told), err)
			}
		})
	}
}

// What a change asked for is to says how often it bills, and without a
// mailer nobody is told of it or of a cancellation, which are made all the
// same.
func TestWhatStaffAreToldOfASubscription(t *testing.T) {
	t.Run("every three months", func(t *testing.T) {
		w := newWorld(t)
		w.staffToTell(t)
		one := w.due(t, func(in *subscriptions.Input) { in.EveryCount = 3 })
		w.runDue(t, today)
		sub := w.sub(t, one.Subscription.ID)
		c := w.customerOf(t, sub)
		if err := w.svc.AskForChange(t.Context(), audit.Contact(c), c, sub.ID,
			subscriptions.ChangeAsked{What: subscriptions.ChangePause, More: "Over the summer."}); err != nil {
			t.Fatal(err)
		}
		var e models.Email
		if err := w.db.Where("template = ?", "subscription_change").Order("id").Take(&e).Error; err != nil {
			t.Fatal(err)
		}
		if e.Kept["amount"] != "$950.00 every 3 months" || e.Kept["what"] != "Pause it for a while" || e.Kept["from"] != "" {
			t.Fatalf("kept %v", e.Kept)
		}
	})

	t.Run("without a mailer", func(t *testing.T) {
		w := newWorld(t)
		w.staffToTell(t)
		w.rules.v.Portal.TellStaffAt = "cancellations@fjordworks.example"
		sub := w.active(t)
		c := w.customerOf(t, sub)
		svc := subscriptions.New(w.db, w.rules, w.invoices,
			subscriptions.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
		if err := svc.AskForChange(t.Context(), audit.Contact(c), c, sub.ID,
			subscriptions.ChangeAsked{What: subscriptions.ChangeAdd, More: "A seat."}); err != nil {
			t.Fatal(err)
		}
		if err := svc.Cancel(t.Context(), audit.Contact(c), c, sub.ID, ""); err != nil {
			t.Fatal(err)
		}
		if got := w.mailed(t, 1); len(got) != 0 || !w.sub(t, sub.ID).Cancelled() {
			t.Fatalf("emails %v, cancelled %v", got, w.sub(t, sub.ID).Cancelled())
		}
	})
}
