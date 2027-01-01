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
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/subscriptions"
)

// A subscription is saved with its lines, in its customer's currency,
// scheduled to make its first invoice the day it starts, with what each
// invoice comes to before tax and its share of monthly recurring; the trail
// says who made it, about the subscription and its customer.
func TestMake(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Harbor & Pine Dental")
	p := w.product(t, "web-care", "Website care", 90000)

	one := w.make(t, care(c))
	sub := one.Subscription
	if sub.ID == 0 || sub.CustomerID != c.ID || sub.Status != models.SubscriptionScheduled || sub.Currency != "USD" {
		t.Errorf("made %+v", sub)
	}
	if sub.Name != "Managed IT & website care" || sub.EveryCount != 1 || sub.EveryUnit != models.EveryMonths ||
		sub.OnDay != 1 || sub.StartsOn != "2027-01-01" || sub.NextRunOn == nil || *sub.NextRunOn != "2027-01-01" ||
		sub.EndsOn != nil || sub.EndsAfter != nil || sub.TermsDays != 30 || !sub.SendItself {
		t.Errorf("made %+v", sub)
	}
	if sub.Amount != 95000 || sub.Monthly != 95000 {
		t.Errorf("amount %d, monthly %d", sub.Amount, sub.Monthly)
	}
	if sub.CreatedBy != "Sam Ortiz" || !sub.CreatedAt.Equal(now) || !sub.UpdatedAt.Equal(now) {
		t.Errorf("made by %q at %v, saved %v", sub.CreatedBy, sub.CreatedAt, sub.UpdatedAt)
	}
	wantLines := []string{
		`1 item "Website care, {month} {year}" 1000×90000 90000`,
		`2 item "Changes" 1000×10000 10000`,
		`3 discount "Loyalty discount" 0×0 -5000`,
	}
	if got := lineWords(one.Lines); !slices.Equal(got, wantLines) {
		t.Errorf("lines %q, want %q", got, wantLines)
	}
	if one.Lines[0].ProductID == nil || *one.Lines[0].ProductID != p.ID || one.Lines[1].ProductID != nil ||
		one.Products[p.ID] != "web-care" || len(one.Products) != 1 || one.Lines[1].Details != "An hour a month." ||
		!one.Lines[1].Taxable || one.Customer.ID != c.ID {
		t.Errorf("lines %+v, products %v", one.Lines, one.Products)
	}

	// What was returned is what was kept.
	got, err := w.svc.Get(t.Context(), sub.ID)
	if err != nil {
		t.Fatal(err)
	}
	got.Subscription.CreatedAt, got.Subscription.UpdatedAt = sub.CreatedAt, sub.UpdatedAt
	if said(t, got) != said(t, one) {
		t.Errorf("read back\n%s\nwant\n%s", said(t, got), said(t, one))
	}

	e := w.last(t)
	if e.Actor != "Sam Ortiz" || e.Action != subscriptions.ActionMade || e.Customer == nil || *e.Customer != c.ID ||
		e.Kind != models.SubjectSubscription || e.Subject == nil || *e.Subject != sub.ID ||
		e.Details["name"] != "Managed IT & website care" {
		t.Errorf("recorded %+v", e)
	}
	delete(e.Details, "name")
	if said(t, e.Details) != `{"amount":95000,"currency":"USD","every_count":1,"every_unit":"months"}` {
		t.Errorf("recorded %s", said(t, e.Details))
	}
}

// A subscription bills a customer on the lists, says what it bills for and
// bills something, on a schedule there is, from today or later; nothing is
// saved otherwise.
func TestMakeRefuses(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(t *testing.T, w *world, in *subscriptions.Input)
		field string
		says  string
	}{
		{"for nobody", func(t *testing.T, w *world, in *subscriptions.Input) { in.Customer = " " },
			"customer", "Choose who the subscription bills."},
		{"for a customer nobody has", func(t *testing.T, w *world, in *subscriptions.Input) { in.Customer = "nobody" },
			"customer", `There is no customer "nobody".`},
		{"for an archived customer", func(t *testing.T, w *world, in *subscriptions.Input) {
			in.Customer = w.customer(t, "Old Mill", func(c *models.Customer) { c.ArchivedAt = &now }).Slug
		}, "customer", "Old Mill is archived: bring them back to bill them."},
		{"for nothing named", func(t *testing.T, w *world, in *subscriptions.Input) { in.Name = "  " },
			"name", "Say what it bills for, as each invoice will."},
		{"with a name too long", func(t *testing.T, w *world, in *subscriptions.Input) { in.Name = strings.Repeat("a", 256) },
			"name", "That is too long: 255 characters at most."},
		{"with a name that is not text", func(t *testing.T, w *world, in *subscriptions.Input) { in.Name = "\xff" },
			"name", "That is not text."},
		{"billing nothing", func(t *testing.T, w *world, in *subscriptions.Input) { in.Lines = nil },
			"lines", "Add what each invoice bills."},
		{"with a line that cannot be kept", func(t *testing.T, w *world, in *subscriptions.Input) {
			in.Lines[1].Quantity = 0
		}, "lines.1.quantity", "A quantity is above 0, and a million at most."},
		{"from a product nobody has", func(t *testing.T, w *world, in *subscriptions.Input) {
			in.Lines[0].Product = "nobody"
		}, "lines.0.product", `There is no product "nobody".`},
		{"every so many fortnights", func(t *testing.T, w *world, in *subscriptions.Input) { in.EveryUnit = "fortnights" },
			"every_unit", "A subscription runs every so many days, weeks, months or years."},
		{"every no months", func(t *testing.T, w *world, in *subscriptions.Input) { in.EveryCount = 0 },
			"every_count", "A subscription runs every 1 to 99 days, weeks, months or years."},
		{"every hundred weeks", func(t *testing.T, w *world, in *subscriptions.Input) {
			in.EveryCount, in.EveryUnit = 100, models.EveryWeeks
		}, "every_count", "A subscription runs every 1 to 99 days, weeks, months or years."},
		{"on no day of the month", func(t *testing.T, w *world, in *subscriptions.Input) { in.OnDay = 0 },
			"on_day", "A day of the month is 1 to 31."},
		{"on the 32nd", func(t *testing.T, w *world, in *subscriptions.Input) {
			in.EveryUnit, in.OnDay = models.EveryYears, 32
		}, "on_day", "A day of the month is 1 to 31."},
		{"starting never", func(t *testing.T, w *world, in *subscriptions.Input) { in.StartsOn = "" },
			"starts_on", "Say when its first invoice is made."},
		{"starting on no date", func(t *testing.T, w *world, in *subscriptions.Input) { in.StartsOn = "soon" },
			"starts_on", `"soon" is not a date, written as 2026-12-31.`},
		{"starting yesterday", func(t *testing.T, w *world, in *subscriptions.Input) { in.StartsOn = "2026-12-07" },
			"starts_on", "A subscription starts today or later."},
		{"with terms past a year", func(t *testing.T, w *world, in *subscriptions.Input) { in.TermsDays = 366 },
			"terms_days", "Terms are 0 to 365 days."},
		{"ending before it starts", func(t *testing.T, w *world, in *subscriptions.Input) {
			in.Ends, in.EndsOnDay = subscriptions.EndsOn, "2026-12-31"
		}, "ends_on", "It cannot end before it starts."},
		{"ending on no day", func(t *testing.T, w *world, in *subscriptions.Input) { in.Ends = subscriptions.EndsOn },
			"ends_on", "Say the last day it runs on."},
		{"ending after no invoices", func(t *testing.T, w *world, in *subscriptions.Input) {
			in.Ends = subscriptions.EndsAfter
		}, "ends_after", "It ends after 1 to 999 invoices."},
		{"ending somehow else", func(t *testing.T, w *world, in *subscriptions.Input) { in.Ends = "someday" },
			"ends", "A subscription ends never, on a day, or after so many invoices."},
		{"with a note too long", func(t *testing.T, w *world, in *subscriptions.Input) {
			in.Note = strings.Repeat("a", 1001)
		}, "note", "That is too long: 1000 characters at most."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			in := care(w.customer(t, "Harbor & Pine Dental"))
			tt.edit(t, w, &in)
			_, err := w.svc.Make(t.Context(), sam, in)
			e, field := refusal(t, err)
			if e.Code != apierr.CodeValidation || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q (%s), want %q (%s)", e.Code, e.Message, field, tt.says, tt.field)
			}
			var n int64
			if err := w.db.Model(&models.Subscription{}).Count(&n).Error; err != nil || n != 0 {
				t.Errorf("%d subscriptions kept (%v)", n, err)
			}
		})
	}
}

// Its schedule and its end are kept as chosen: every so many days or weeks
// keep no day of the month, and an end is a day or a count of invoices.
func TestMakeSchedules(t *testing.T) {
	tests := []struct {
		name string
		edit func(in *subscriptions.Input)
		want func(sub models.Subscription) bool
	}{
		{"every two weeks, from today", func(in *subscriptions.Input) {
			in.EveryCount, in.EveryUnit, in.OnDay, in.StartsOn = 2, models.EveryWeeks, 15, today
		}, func(sub models.Subscription) bool {
			return sub.OnDay == 0 && sub.StartsOn == today && *sub.NextRunOn == today && sub.Monthly == 205833
		}},
		{"a quarter, ending on a day", func(in *subscriptions.Input) {
			in.EveryCount, in.Ends, in.EndsOnDay = 3, subscriptions.EndsOn, "2027-12-31"
		}, func(sub models.Subscription) bool {
			return sub.EndsOn != nil && *sub.EndsOn == "2027-12-31" && sub.EndsAfter == nil && sub.Monthly == 31667
		}},
		{"a year, after twelve invoices", func(in *subscriptions.Input) {
			in.EveryUnit, in.Ends, in.EndsAfterRuns, in.EndsOnDay = models.EveryYears, subscriptions.EndsAfter, 12, "x"
		}, func(sub models.Subscription) bool {
			return sub.EndsAfter != nil && *sub.EndsAfter == 12 && sub.EndsOn == nil && sub.Monthly == 7917
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			in := care(w.customer(t, "Harbor & Pine Dental"))
			tt.edit(&in)
			if one := w.make(t, in); !tt.want(one.Subscription) {
				t.Errorf("kept %+v", one.Subscription)
			}
		})
	}
}

// The editor's figures are worked out as it is typed, before it has a
// customer or a name: what each line comes to, the amount, and the next
// three runs from the day it starts, each with its due day, stopping at its
// end.
func TestWorkOut(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	in := care(&models.Customer{})
	in.Name = ""
	got, err := w.svc.WorkOut(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"Lines":[90000,10000,-5000],"Amount":95000,"Next":[{"On":"2027-01-01","DueOn":"2027-01-31"},` +
		`{"On":"2027-02-01","DueOn":"2027-03-03"},{"On":"2027-03-01","DueOn":"2027-03-31"}]}`
	if said(t, got) != want {
		t.Errorf("worked out %s, want %s", said(t, got), want)
	}

	in.Lines, in.Ends, in.EndsAfterRuns = nil, subscriptions.EndsAfter, 2
	got, err = w.svc.WorkOut(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if said(t, got) != `{"Lines":[],"Amount":0,"Next":[{"On":"2027-01-01","DueOn":"2027-01-31"},`+
		`{"On":"2027-02-01","DueOn":"2027-03-03"}]}` {
		t.Errorf("worked out %s", said(t, got))
	}

	in.EveryUnit = "fortnights"
	_, err = w.svc.WorkOut(t.Context(), in)
	if _, field := refusal(t, err); field != "every_unit" {
		t.Errorf("refused %s", field)
	}
	in = care(&models.Customer{})
	in.Lines[0].Product = "nobody"
	_, err = w.svc.WorkOut(t.Context(), in)
	if _, field := refusal(t, err); field != "lines.0.product" {
		t.Errorf("refused %s", field)
	}
}

// Changing a subscription saves the editor over it: its lines are replaced,
// the trail says what it billed before when the amount changed, and a save
// with nothing changed writes nothing. Until it makes an invoice its customer
// and its start can change too.
func TestChange(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	c := w.customer(t, "Harbor & Pine Dental")
	one := w.make(t, care(c))
	id := one.Subscription.ID

	before := w.entries(t)
	same, err := w.svc.Change(t.Context(), sam, id, care(c))
	if err != nil {
		t.Fatal(err)
	}
	if w.entries(t) != before || !same.Subscription.UpdatedAt.Equal(now) || len(same.Lines) != 3 {
		t.Errorf("an unchanged save wrote: %d entries, saved %v", w.entries(t)-before, same.Subscription.UpdatedAt)
	}

	w.clock = now.Add(3600e9)
	other := w.customer(t, "Copperline Logistics")
	in := care(other)
	in.Name, in.StartsOn, in.OnDay, in.TermsDays = "Fleet dashboard hosting", "2026-12-15", 15, 15
	in.Lines = in.Lines[1:2]
	in.Lines[0].UnitPrice = 145000
	changed, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil {
		t.Fatal(err)
	}
	sub := changed.Subscription
	if sub.CustomerID != other.ID || sub.Name != "Fleet dashboard hosting" || sub.StartsOn != "2026-12-15" ||
		*sub.NextRunOn != "2026-12-15" || sub.OnDay != 15 || sub.TermsDays != 15 || sub.Amount != 145000 ||
		sub.Monthly != 145000 || sub.Status != models.SubscriptionScheduled || !sub.UpdatedAt.Equal(w.clock) ||
		!sub.CreatedAt.Equal(now) || sub.CreatedBy != "Sam Ortiz" {
		t.Errorf("changed to %+v", sub)
	}
	if got := lineWords(changed.Lines); !slices.Equal(got, []string{`1 item "Changes" 1000×145000 145000`}) {
		t.Errorf("lines %q", got)
	}
	var lines int64
	if err := w.db.Model(&models.SubscriptionLine{}).Count(&lines).Error; err != nil || lines != 1 {
		t.Errorf("%d lines kept (%v)", lines, err)
	}
	e := w.last(t)
	if e.Action != subscriptions.ActionChanged || *e.Customer != other.ID || *e.Subject != id ||
		e.Details["amount_before"] != float64(95000) || e.Details["amount"] != float64(145000) {
		t.Errorf("recorded %+v", e)
	}

	// The amount unchanged, the trail says nothing of what it was.
	in.Name = "Fleet dashboard"
	if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
		t.Fatal(err)
	}
	if e := w.last(t); e.Details["amount_before"] != nil || e.Details["name"] != "Fleet dashboard" {
		t.Errorf("recorded %+v", e)
	}
}

// The customer is emailed when what each invoice bills changes: the new
// amount and the old, from its next run, or for one paused, from the run it
// resumes with. A change to anything else tells nobody, nor does one that
// gives it another customer, who never had the old amount, or that ends it.
func TestChangeTellsTheCustomerANewAmount(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	c := w.customer(t, "Harbor & Pine Dental", func(c *models.Customer) { c.Contact = "Dana Whitlock" })
	one := w.make(t, care(c))
	id := one.Subscription.ID
	change := func(t *testing.T, edit func(in *subscriptions.Input)) {
		t.Helper()
		in := care(c)
		edit(&in)
		if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
			t.Fatal(err)
		}
	}

	change(t, func(in *subscriptions.Input) { in.Lines[1].UnitPrice = 30000 })
	if got := w.mailed(t, 0); !slices.Equal(got, []string{
		"harbor-and-pine-dental@example.com: Managed IT & website care changes to $1,140.00 a month",
	}) {
		t.Fatalf("emails %q", got)
	}
	if got := w.toldOf(t, 0); got["first"] != "Dana" || got["customer"] != "Harbor & Pine Dental" ||
		billedAs(got, "amount") != "$1,140.00, 1 months" || billedAs(got, "before") != "$950.00, 1 months" || got["next"] != "Jan 1, 2027" {
		t.Errorf("told %v", got)
	}

	// Paused from February to April, it bills the new amount from April.
	w.set(t, w.sub(t, id), "status", models.SubscriptionPaused)
	w.set(t, w.sub(t, id), "paused_until", "2027-04-01")
	change(t, func(in *subscriptions.Input) { in.Lines[1].UnitPrice = 20000 })
	if got := w.toldOf(t, 1); billedAs(got, "amount") != "$1,045.00, 1 months" || billedAs(got, "before") != "$1,140.00, 1 months" ||
		got["next"] != "Apr 1, 2027" {
		t.Errorf("told %v", got)
	}

	// Its name changed, nobody is told; nor, given another customer, is the
	// one chosen; nor anybody when the change ends it.
	w.set(t, w.sub(t, id), "status", models.SubscriptionScheduled)
	w.set(t, w.sub(t, id), "paused_until", nil)
	change(t, func(in *subscriptions.Input) {
		in.Name = "Website care"
		in.Lines[1].UnitPrice = 20000
	})
	other := w.customer(t, "Copperline Logistics")
	change(t, func(in *subscriptions.Input) {
		in.Customer = other.Slug
		in.Lines[1].UnitPrice = 40000
	})
	w.set(t, w.sub(t, id), "status", models.SubscriptionActive)
	w.set(t, w.sub(t, id), "starts_on", "2026-11-01")
	change(t, func(in *subscriptions.Input) {
		in.Customer, in.StartsOn = other.Slug, "2026-11-01"
		in.Lines[1].UnitPrice = 50000
		in.Ends, in.EndsOnDay = subscriptions.EndsOn, "2026-12-20"
	})
	if s := w.sub(t, id); s.Status != models.SubscriptionEnded {
		t.Errorf("status %s, want it ended", s.Status)
	}
	if got := w.mailed(t, 2); len(got) != 0 {
		t.Errorf("emails %q, want none", got)
	}
}

// A subscription autopay paused after its last try at an invoice, with no
// day to run again from, stays paused when it is changed, and its customer
// is told a new amount from the run it would resume with today. A change
// that leaves it no run after today ends it.
func TestChangingOneAutopayPaused(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	c := w.customer(t, "Harbor & Pine Dental")
	id := w.make(t, care(c)).Subscription.ID
	w.set(t, w.sub(t, id), "status", models.SubscriptionPaused)
	w.set(t, w.sub(t, id), "starts_on", "2026-11-01")
	in := care(c)
	in.StartsOn = "2026-11-01"
	in.Lines[1].UnitPrice = 30000
	if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
		t.Fatal(err)
	}
	if s := w.sub(t, id); s.Status != models.SubscriptionPaused || s.PausedUntil != nil {
		t.Errorf("it is %s until %v, want it paused still", s.Status, s.PausedUntil)
	}
	if got := w.toldOf(t, 0); billedAs(got, "amount") != "$1,140.00, 1 months" || billedAs(got, "before") != "$950.00, 1 months" ||
		got["next"] != "Jan 1, 2027" {
		t.Errorf("told %v", got)
	}

	in.Ends, in.EndsOnDay = subscriptions.EndsOn, "2026-12-20"
	if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
		t.Fatal(err)
	}
	if s := w.sub(t, id); s.Status != models.SubscriptionEnded {
		t.Errorf("with no run left, it is %s, want it ended", s.Status)
	}
}

// toldOf is what the email queued after skip others was written with,
// opened as the mail worker opens it.
func (w *world) toldOf(t *testing.T, skip int) map[string]any {
	t.Helper()
	var e models.Email
	if err := w.db.Order("id").Offset(skip).Limit(1).Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	raw, err := w.keys.OpenParams(e.ParamsSealed)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Whatever is different is a change, saved and recorded, even when what each
// invoice bills comes to the same: a line's words, the product it came from,
// the lines it is split into, and when it ends.
func TestChangeSeesEveryDifference(t *testing.T) {
	tests := []struct {
		name   string
		change func(in *subscriptions.Input)
	}{
		{"a line's details", func(in *subscriptions.Input) { in.Lines[1].Details = "Two hours a month." }},
		{"the product a line came from", func(in *subscriptions.Input) { in.Lines[0].Product = "" }},
		{"a line split in two", func(in *subscriptions.Input) {
			half := in.Lines[0]
			half.UnitPrice /= 2
			in.Lines = append([]invoices.LineInput{half, half}, in.Lines[1:]...)
		}},
		{"the day it ends", func(in *subscriptions.Input) {
			in.Ends, in.EndsOnDay = subscriptions.EndsOn, "2027-12-31"
		}},
		{"the invoices it ends after", func(in *subscriptions.Input) {
			in.Ends, in.EndsAfterRuns = subscriptions.EndsAfter, 12
		}},
		{"its note", func(in *subscriptions.Input) { in.Note = "Thank you for being with us." }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.product(t, "web-care", "Website care", 90000)
			c := w.customer(t, "Harbor & Pine Dental")
			one := w.make(t, care(c))
			before := w.entries(t)
			w.clock = now.Add(time.Hour)

			in := care(c)
			tt.change(&in)
			changed, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in)
			if err != nil {
				t.Fatal(err)
			}
			if w.entries(t) != before+1 || !changed.Subscription.UpdatedAt.Equal(w.clock) {
				t.Errorf("saved %v with %d entries", changed.Subscription.UpdatedAt, w.entries(t)-before)
			}
			if changed.Subscription.Amount != one.Subscription.Amount {
				t.Errorf("billing %d, not %d", changed.Subscription.Amount, one.Subscription.Amount)
			}
		})
	}
}

// A start already past may stay as it is, but a new one is today or later;
// once a subscription has made an invoice its customer stays, and its start
// and next run are its own; an ended one is kept as it ended; and there must
// be one to change.
func TestChangeRefuses(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	c := w.customer(t, "Harbor & Pine Dental")
	in := care(c)
	in.StartsOn = today
	one := w.make(t, in)
	id := one.Subscription.ID

	w.clock = now.AddDate(0, 0, 2)
	in.Name = "Website care"
	if _, err := w.svc.Change(t.Context(), sam, id, in); err != nil {
		t.Errorf("a past start kept: %v", err)
	}
	in.StartsOn = "2026-12-09"
	_, err := w.svc.Change(t.Context(), sam, id, in)
	if e, field := refusal(t, err); field != "starts_on" || e.Message != "A subscription starts today or later." {
		t.Errorf("refused %q (%s)", e.Message, field)
	}

	w.set(t, one.Subscription, "status", models.SubscriptionActive)
	w.set(t, one.Subscription, "next_run_on", "2027-01-08")
	_, err = w.svc.Change(t.Context(), sam, id, care(w.customer(t, "Copperline Logistics")))
	if e, field := refusal(t, err); field != "customer" ||
		e.Message != "It bills the same customer for good once it has made an invoice." {
		t.Errorf("refused %q (%s)", e.Message, field)
	}
	in = care(c)
	in.StartsOn, in.OnDay = "2027-03-01", 20
	changed, err := w.svc.Change(t.Context(), sam, id, in)
	if err != nil {
		t.Fatal(err)
	}
	if sub := changed.Subscription; sub.StartsOn != today || *sub.NextRunOn != "2027-01-08" || sub.OnDay != 20 ||
		sub.Status != models.SubscriptionActive {
		t.Errorf("an active one changed to %+v", sub)
	}

	w.set(t, one.Subscription, "status", models.SubscriptionEnded)
	_, err = w.svc.Change(t.Context(), sam, id, in)
	if e, _ := refusal(t, err); e.Code != apierr.CodeConflict || e.Message != "This subscription has ended, and is kept as it ended." {
		t.Errorf("refused %s %q", e.Code, e.Message)
	}
	// The one subscription made is the only ID there is.
	_, err = w.svc.Change(t.Context(), sam, id+1, in)
	if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound ||
		e.Message != fmt.Sprintf("There is no subscription %d.", id+1) {
		t.Errorf("refused %s %q", e.Code, e.Message)
	}
	_, err = w.svc.Change(t.Context(), sam, id, subscriptions.Input{})
	if _, field := refusal(t, err); field != "every_unit" {
		t.Errorf("refused %s", field)
	}
}

// A subscription is read by its ID, and its history is what the trail says
// of it, the newest first, with autopay's tries at the invoices it issued:
// each the bank declined, and autopay giving up after the last. A new card
// asked for is not among them, nor is what another's invoice tells.
func TestGetAndHistory(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	c := w.customer(t, "Harbor & Pine Dental")
	one := w.make(t, care(c))
	in := care(c)
	in.Name = "Website care"
	w.clock = now.Add(60e9)
	if _, err := w.svc.Change(t.Context(), sam, one.Subscription.ID, in); err != nil {
		t.Fatal(err)
	}
	other := w.make(t, care(c))
	w.declined(t, one.Subscription, "INV-2026-0412", "2026-12-01", 2, "2026-12-04")
	w.declined(t, other.Subscription, "INV-2026-0413", "2026-12-01", 1, "2026-12-01")
	mine, theirs := w.invoicesOf(t, one.Subscription.ID)[0], w.invoicesOf(t, other.Subscription.ID)[0]
	for _, e := range []struct {
		inv    models.Invoice
		action string
	}{
		{mine, payments.ActionAutopayDeclined}, {mine, payments.ActionAutopayAsked}, {mine, payments.ActionAutopayGaveUp},
		{theirs, payments.ActionAutopayDeclined},
	} {
		w.clock = w.clock.Add(60e9)
		if err := audit.Record(t.Context(), w.db, w.clock, audit.Event{
			Actor: audit.System, Action: e.action, About: audit.Invoice(e.inv.ID, c.ID),
		}); err != nil {
			t.Fatal(err)
		}
	}

	history, err := w.svc.History(t.Context(), one.Subscription, 10)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, h := range history {
		actions = append(actions, h.Action)
	}
	if !slices.Equal(actions, []string{
		payments.ActionAutopayGaveUp, payments.ActionAutopayDeclined, subscriptions.ActionChanged,
		subscriptions.ActionMade,
	}) {
		t.Errorf("history %v", actions)
	}
	if history, err := w.svc.History(t.Context(), one.Subscription, 1); err != nil || len(history) != 1 {
		t.Errorf("history of one: %d (%v)", len(history), err)
	}

	_, err = w.svc.Get(t.Context(), 99)
	if e, _ := refusal(t, err); e.Code != apierr.CodeNotFound || e.Message != "There is no subscription 99." {
		t.Errorf("refused %s %q", e.Code, e.Message)
	}
}

// A subscription's history tells of its customer's news that touches it,
// from its making until it ended: autopay turned on and off, and one of
// their people invited to the portal. What came before it was made, after
// it ended, or of another customer is not its news, nor is autopay moved to
// another method, or a sign-in link sent. One that came across ended in an
// import, with no end on its trail, ended by the moment it came.
func TestHistoryTellsOfItsCustomer(t *testing.T) {
	w := newWorld(t)
	w.product(t, "web-care", "Website care", 90000)
	c := w.customer(t, "Harbor & Pine Dental")
	other := w.customer(t, "Juniper Ridge Inn")
	record := func(about uint64, action string) {
		t.Helper()
		w.clock = w.clock.Add(time.Minute)
		if err := audit.Record(t.Context(), w.db, w.clock, audit.Event{
			Actor: sam, Action: action, About: audit.Customer(about),
		}); err != nil {
			t.Fatal(err)
		}
	}
	record(c.ID, payments.ActionAutopayOn)
	w.clock = w.clock.Add(time.Minute)
	one := w.make(t, care(c))
	w.clock = w.clock.Add(time.Minute)
	two := w.make(t, care(c))
	record(c.ID, portal.ActionInvited)
	record(c.ID, portal.ActionLinkSent)
	record(c.ID, payments.ActionAutopayMoved)
	record(other.ID, payments.ActionAutopayOn)
	record(c.ID, payments.ActionAutopayOff)
	off := w.clock
	w.clock = w.clock.Add(time.Minute)
	if err := w.svc.End(t.Context(), sam, one.Subscription.ID, subscriptions.EndNow, "", false); err != nil {
		t.Fatal(err)
	}
	record(c.ID, payments.ActionAutopayOn)
	ended, err := w.svc.Get(t.Context(), one.Subscription.ID)
	if err != nil {
		t.Fatal(err)
	}
	cameEnded := two.Subscription
	cameEnded.Status, cameEnded.UpdatedAt = models.SubscriptionEnded, off

	for _, tc := range []struct {
		name string
		sub  models.Subscription
		want []string
	}{
		{"while it runs", two.Subscription, []string{
			payments.ActionAutopayOn, payments.ActionAutopayOff, portal.ActionInvited, subscriptions.ActionMade,
		}},
		{"once it ended", ended.Subscription, []string{
			subscriptions.ActionEnded, payments.ActionAutopayOff, portal.ActionInvited, subscriptions.ActionMade,
		}},
		{"came across ended", cameEnded, []string{
			payments.ActionAutopayOff, portal.ActionInvited, subscriptions.ActionMade,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			history, err := w.svc.History(t.Context(), tc.sub, 10)
			if err != nil {
				t.Fatal(err)
			}
			var actions []string
			for _, h := range history {
				actions = append(actions, h.Action)
				if h.SubjectKind == models.SubjectCustomer && (h.SubjectID == nil || *h.SubjectID != c.ID) {
					t.Errorf("%s is about customer %v", h.Action, h.SubjectID)
				}
			}
			if !slices.Equal(actions, tc.want) {
				t.Errorf("history %v, want %v", actions, tc.want)
			}
		})
	}
}

// The runs to come start at the next run, each due its terms after, and stop
// at the end; one with no next run has none.
func TestNext(t *testing.T) {
	next, ends := "2027-01-01", "2027-02-15"
	sub := models.Subscription{
		EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, NextRunOn: &next, EndsOn: &ends, TermsDays: 15,
	}
	if got := said(t, subscriptions.Next(sub, 3)); got != `[{"On":"2027-01-01","DueOn":"2027-01-16"},`+
		`{"On":"2027-02-01","DueOn":"2027-02-16"}]` {
		t.Errorf("next %s", got)
	}
	sub.NextRunOn = nil
	if got := said(t, subscriptions.Next(sub, 3)); got != `[]` {
		t.Errorf("next %s", got)
	}
}

// The next run the pages show is the next run, or for one paused the run it
// resumes with; none once there is no run to come.
func TestNextOn(t *testing.T) {
	next, until, ends := "2027-01-01", "2027-02-10", "2027-02-15"
	for _, tt := range []struct {
		name   string
		status string
		next   *string
		until  *string
		want   string
	}{
		{"running", models.SubscriptionActive, &next, nil, "2027-01-01"},
		{"to start", models.SubscriptionScheduled, &next, nil, "2027-01-01"},
		{"paused till its last run is past", models.SubscriptionPaused, &next, &until, ""},
		{"paused for a month", models.SubscriptionPaused, &next, &next, "2027-01-01"},
		{"cancelled", models.SubscriptionActive, nil, nil, ""},
		{"ended", models.SubscriptionEnded, nil, nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sub := models.Subscription{
				Status: tt.status, EveryCount: 1, EveryUnit: models.EveryMonths, OnDay: 1, NextRunOn: tt.next,
				PausedUntil: tt.until, EndsOn: &ends,
			}
			got := ""
			if on := subscriptions.NextOn(sub); on != nil {
				got = *on
			}
			if got != tt.want {
				t.Errorf("NextOn = %q, want %q", got, tt.want)
			}
		})
	}
}

// billedAs is the amount an email is written with under name and how often it is
// billed, for the email's language to say: "$950.00, 1 months".
func billedAs(params map[string]any, name string) string {
	return fmt.Sprintf("%v, %v %v", params[name], params[name+"_every"], params[name+"_unit"])
}
