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

package subscriptions

import (
	"cmp"
	"context"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The actions of a cancellation and of a change asked for, each about the
// subscription.
const (
	// ActionCancelled is a subscription its customer cancelled in the
	// portal, and ActionKept one kept after all: by the customer in the
	// portal, or by staff as the customer asked them, which says how. Its
	// end the morning after the day it runs to is an ActionEnded that says
	// it was cancelled.
	ActionCancelled = "subscriptions.cancelled"
	ActionKept      = "subscriptions.kept"
	// ActionChangeAsked is a change to a subscription its customer asked
	// staff for in the portal, which staff are emailed.
	ActionChangeAsked = "subscriptions.change_asked"
)

// What a customer can ask to change, as Ask for a change offers it: more
// seats or services, fewer, a pause for a while, or something else. Ending it
// is not among them: that is cancelling.
const (
	ChangeAdd    = "add"
	ChangeRemove = "remove"
	ChangePause  = "pause"
	ChangeOther  = "other"
)

// changes are what a customer can ask for, in Ask for a change's order.
var changes = []string{ChangeAdd, ChangeRemove, ChangePause, ChangeOther}

const (
	// maxReason is the most bytes of why a customer cancelled that are kept,
	// and maxHow of how they asked staff to keep it.
	maxReason = 500
	maxHow    = 200
	// maxMore is the most bytes of what a customer says of the change they
	// ask for that the email to staff carries.
	maxMore = 2000
	// changesPerHour is how many changes one customer may ask for in an
	// hour. Each is an email to every Admin and member of Billing, and one
	// asked for is answered by a person.
	changesPerHour = 5
)

// Cancel cancels customer c's subscription with id, as by, their account
// owner, asked in the portal, for reason, in their words, which may be empty:
// it runs to the end of the period it last invoiced, the day before its next
// run, with no next run, and ends the morning after. That invoice is still
// owed, and paid as any is. Its customer is emailed at each address their
// invoices go to, and each Admin and member of Billing is told. Only a
// subscription that is running can be cancelled: one scheduled, paused or
// ended is refused, as is one cancelled already.
func (s *Service) Cancel(ctx context.Context, by audit.Actor, c models.Customer, id uint64, reason string) error {
	reason = within(strings.TrimSpace(reason), maxReason)
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := lockedOf(ctx, tx, c.ID, id)
		if err != nil {
			return err
		}
		ends, ok := CancelEnds(*sub)
		switch {
		case sub.Cancelled():
			return apierr.Conflict("It is cancelled already, and runs to %s.", utils.OnFullDay(*sub.CancelEndsOn))
		case !ok:
			return apierr.Conflict("Only a subscription that is running can be cancelled.")
		}
		// Kept to the second, which every engine keeps as it is given: the
		// emails that tell of it are found again by it (cancelKey).
		now := s.now().Truncate(time.Second)
		sub.CancelledAt, sub.CancelledBy, sub.CancelReason, sub.CancelEndsOn = &now, by.Name, reason, &ends
		sub.NextRunOn, sub.UpdatedAt = nil, now
		if err := tx.WithContext(ctx).
			Select("cancelled_at", "cancelled_by", "cancel_reason", "cancel_ends_on", "next_run_on", "updated_at").
			Updates(sub).Error; err != nil {
			return fmt.Errorf("cancel the subscription: %w", err)
		}
		// It adds its share as before, until it ends: the report says it
		// will be lost, and on which day.
		if err := s.marked(ctx, tx, sub, models.RecurringCancelled, sub.Monthly, &ends, now); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionCancelled,
			Details: map[string]any{"name": sub.Name, "ends_on": ends, "reason": reason},
			About:   audit.Subscription(sub.ID, sub.CustomerID),
		}); err != nil {
			return err
		}
		return s.tellCancelled(ctx, tx, sub)
	})
}

// CancelEnds is the day sub would run to if its customer cancelled it now:
// the day before its next run, the last of the period its latest invoice
// billed. Keeping it puts back the day after, which is that next run, so
// nothing else need be kept. It is false for one that cannot be cancelled:
// one that is not running, or is cancelled already.
func CancelEnds(sub models.Subscription) (string, bool) {
	if sub.Status != models.SubscriptionActive || sub.NextRunOn == nil || sub.Cancelled() {
		return "", false
	}
	return day(*sub.NextRunOn).AddDate(0, 0, -1).Format(time.DateOnly), true
}

// Keep undoes the cancellation of customer c's subscription with id, as by,
// their account owner, asked in the portal: its next run is put back, and it
// runs on as before. Nobody is emailed: it is as it was.
func (s *Service) Keep(ctx context.Context, by audit.Actor, c models.Customer, id uint64) error {
	return s.keep(ctx, by, &c.ID, id, "")
}

// KeepGoing undoes the cancellation of the subscription with id, as by, a
// member of staff, did when its customer asked them, how ("By phone"), which
// the trail keeps. Nobody is emailed.
func (s *Service) KeepGoing(ctx context.Context, by audit.Actor, id uint64, how string) error {
	how = within(strings.TrimSpace(how), maxHow)
	if how == "" {
		return invalid("how", "Say how the customer asked to keep it.")
	}
	return s.keep(ctx, by, nil, id, how)
}

// keep puts back the next run of the cancelled subscription with id, of the
// customer with the ID customer when that is given, and clears its
// cancellation, as by did, the way how says when staff did.
func (s *Service) keep(ctx context.Context, by audit.Actor, customer *uint64, id uint64, how string) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var sub *models.Subscription
		var err error
		if customer != nil {
			sub, err = lockedOf(ctx, tx, *customer, id)
		} else {
			sub, err = locked(ctx, tx, id)
		}
		if err != nil {
			return err
		}
		switch {
		case sub.Status == models.SubscriptionEnded:
			return apierr.Conflict("This subscription has ended, and makes no more invoices.")
		case !sub.Cancelled():
			return apierr.Conflict("It is not cancelled.")
		}
		next := day(*sub.CancelEndsOn).AddDate(0, 0, 1).Format(time.DateOnly)
		sub.NextRunOn, sub.CancelledAt, sub.CancelledBy, sub.CancelReason, sub.CancelEndsOn = &next, nil, "", "", nil
		sub.UpdatedAt = s.now()
		if err := tx.WithContext(ctx).
			Select("next_run_on", "cancelled_at", "cancelled_by", "cancel_reason", "cancel_ends_on", "updated_at").
			Updates(sub).Error; err != nil {
			return fmt.Errorf("keep the subscription: %w", err)
		}
		// Kept, it was never lost: its cancellation changed nothing it adds,
		// and the report should not say it will end.
		if err := tx.WithContext(ctx).Where("subscription_id = ? AND kind = ?", sub.ID, models.RecurringCancelled).
			Delete(&models.SubscriptionChange{}).Error; err != nil {
			return fmt.Errorf("take the cancellation off the subscription's history: %w", err)
		}
		ds := map[string]any{"name": sub.Name, "next_run_on": next}
		if how != "" {
			ds["how"] = how
		}
		return audit.Record(ctx, tx, sub.UpdatedAt, audit.Event{
			Actor: by, Action: ActionKept, Details: ds, About: audit.Subscription(sub.ID, sub.CustomerID),
		})
	})
}

// endCancelled ends, as BillCycle, every cancelled subscription whose last
// day is before the day through: the morning after it, as the runs are made.
// Nobody is emailed, as the customer was told when they cancelled. One that
// meets trouble is left for the next pass, and stops no other; the first
// trouble is reported.
func (s *Service) endCancelled(ctx context.Context, through string) error {
	var due []uint64
	if err := s.db.WithContext(ctx).Model(&models.Subscription{}).
		Where("cancelled_at IS NOT NULL AND status <> ? AND cancel_ends_on < ?", models.SubscriptionEnded, through).
		Order("id").Pluck("id", &due).Error; err != nil {
		return fmt.Errorf("find the cancelled subscriptions that end: %w", err)
	}
	var trouble error
	for _, id := range due {
		if err := s.endOne(ctx, id, through); err != nil {
			s.log.Error("could not end a cancelled subscription", "subscription", id, "error", err)
			if trouble == nil {
				trouble = fmt.Errorf("end cancelled subscription %d: %w", id, err)
			}
		}
	}
	return trouble
}

// endOne ends the subscription with id, as BillCycle, when it is still
// cancelled and its last day is before through: its customer may have kept it,
// or staff ended it, since it was found.
func (s *Service) endOne(ctx context.Context, id uint64, through string) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := locked(ctx, tx, id)
		if err != nil {
			return err
		}
		if !sub.Cancelled() || *sub.CancelEndsOn >= through {
			return nil
		}
		before := sub.Recurring()
		sub.Status, sub.NextRunOn, sub.PausedUntil, sub.PausedBy = models.SubscriptionEnded, nil, nil, ""
		sub.UpdatedAt = s.now()
		if err := tx.WithContext(ctx).Select("status", "next_run_on", "paused_until", "paused_by", "updated_at").
			Updates(sub).Error; err != nil {
			return fmt.Errorf("end the subscription: %w", err)
		}
		if err := s.ended(ctx, tx, sub, true, before, sub.UpdatedAt); err != nil {
			return err
		}
		return audit.Record(ctx, tx, sub.UpdatedAt, audit.Event{
			Actor: audit.System, Action: ActionEnded,
			Details: map[string]any{"name": sub.Name, "runs": sub.Runs, "cancelled": true},
			About:   audit.Subscription(sub.ID, sub.CustomerID),
		})
	})
}

// ChangeAsked is a change a customer asks for: What is one of the changes,
// More says what, in their words, and From is the day it would start from
// (2006-01-02), or empty for as soon as can be.
type ChangeAsked struct {
	What, More, From string
}

// AskForChange emails each Admin and member of Billing the change to
// customer c's subscription with id that by, their account owner, asked for in
// the portal, with the customer's address to answer at, and the trail keeps
// it. Nothing changes until staff change the subscription. One cancelled,
// ended or yet to start is refused, as is a customer who asked for more
// changes in the last hour than staff can be asked to read.
func (s *Service) AskForChange(ctx context.Context, by audit.Actor, c models.Customer, id uint64,
	in ChangeAsked,
) error {
	in.More, in.From = within(strings.TrimSpace(in.More), maxMore), strings.TrimSpace(in.From)
	if !slices.Contains(changes, in.What) {
		return invalid("what", "Choose what you would like.")
	}
	if in.More == "" {
		return invalid("more", "Say what you would like changed.")
	}
	if in.From != "" {
		if _, err := time.Parse(time.DateOnly, in.From); err != nil {
			return invalid("from", "Choose the day it would start from.")
		}
		if in.From < s.Today() {
			return invalid("from", "Choose today or a later day.")
		}
	}
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		sub, err := lockedOf(ctx, tx, c.ID, id)
		if err != nil {
			return err
		}
		switch {
		case sub.Cancelled():
			return apierr.Conflict("It is cancelled: keep it first, or ask after it ends for a new one.")
		case sub.Status != models.SubscriptionActive && sub.Status != models.SubscriptionPaused:
			return apierr.Conflict("Only a subscription that is running or paused can be changed.")
		}
		now := s.now()
		var asked int64
		if err := tx.WithContext(ctx).Model(&models.Activity{}).
			Where("action = ? AND customer_id = ? AND occurred_at > ?", ActionChangeAsked, c.ID, now.Add(-time.Hour)).
			Count(&asked).Error; err != nil {
			return fmt.Errorf("count the changes asked for: %w", err)
		}
		if asked >= changesPerHour {
			return apierr.RateLimited("You have asked for %d changes in the last hour. Wait a while, or email us.",
				asked)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionChangeAsked,
			Details: map[string]any{"name": sub.Name, "what": in.What, "more": in.More, "from": in.From},
			About:   audit.Subscription(sub.ID, sub.CustomerID),
		}); err != nil {
			return err
		}
		customer, err := billed(ctx, tx, sub)
		if err != nil {
			return err
		}
		return s.tellStaff(ctx, tx, customer, mailer.TemplateSubscriptionChange, func(l utils.Locale) map[string]any {
			from := ""
			if in.From != "" {
				from = l.FullDay(in.From)
			}
			params := map[string]any{
				"customer": customer.Name, "name": sub.Name, "by": by.Name, "email": customer.Email, "what": in.What,
				"more": in.More, "from": from, "link": s.adminPage + "/subscriptions/" + fmt.Sprint(sub.ID),
			}
			everyAmount(params, "amount", l, *sub)
			return params
		}, fmt.Sprintf("subscription_change:%d:%d", sub.ID, now.UnixNano()))
	})
}

// lockedOf is customer's subscription with id, locked for the rest of tx.
// Another customer's is not found, as one that does not exist, so that a
// customer learns nothing of anybody else's.
func lockedOf(ctx context.Context, tx *gorm.DB, customer, id uint64) (*models.Subscription, error) {
	sub, err := locked(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if sub.CustomerID != customer {
		return nil, noSubscription(id)
	}
	return sub, nil
}

// Owed is the newest invoice a subscription issued that is still to pay,
// which a cancellation leaves owed: its number, what is left to pay of it,
// when it is due, and the day of the run that made it, whose month names it
// ("December's invoice").
type Owed struct {
	Number  string
	Payable int64
	DueOn   string
	RunOn   string
}

// stillOwed is the newest invoice the subscription with id issued that is
// still to pay, through tx, or nil when every one is paid.
func stillOwed(ctx context.Context, tx *gorm.DB, id uint64) (*Owed, error) {
	owed, err := owedBy(ctx, tx, []uint64{id})
	if err != nil {
		return nil, fmt.Errorf("find what the subscription leaves owed: %w", err)
	}
	return owed[id], nil
}

// owedBy is what each of the subscriptions with ids leaves owed, through tx,
// by the subscription's ID: its newest invoice still due, when there is
// something left to pay of it. One whose every invoice is paid is left out.
// The error is the database's, for the caller to say what it was finding.
func owedBy(ctx context.Context, tx *gorm.DB, ids []uint64) (map[uint64]*Owed, error) {
	var due []models.Invoice
	if err := tx.WithContext(ctx).Where("subscription_id IN ? AND status = ?", ids, models.InvoiceDue).
		Order("run_on DESC").Order("id DESC").Find(&due).Error; err != nil {
		return nil, err
	}
	out := map[uint64]*Owed{}
	newest := map[uint64]bool{}
	for _, inv := range due {
		id := *inv.SubscriptionID
		if newest[id] {
			continue
		}
		newest[id] = true
		if inv.Payable() > 0 && inv.Number != nil {
			owed := &Owed{Number: *inv.Number, Payable: inv.Payable(), DueOn: inv.DueOn}
			if inv.RunOn != nil {
				owed.RunOn = *inv.RunOn
			}
			out[id] = owed
		}
	}
	return out, nil
}

// tellCancelled emails, through tx, the customer of sub, which was just
// cancelled, that it is, and each Admin and member of Billing that the
// customer cancelled it: when it ends, what it leaves owed, and the reason
// they gave.
func (s *Service) tellCancelled(ctx context.Context, tx *gorm.DB, sub *models.Subscription) error {
	c, err := billed(ctx, tx, sub)
	if err != nil {
		return err
	}
	owed, err := stillOwed(ctx, tx, sub.ID)
	if err != nil {
		return err
	}
	ends := *sub.CancelEndsOn
	var runs []string
	if err := tx.WithContext(ctx).Model(&models.Invoice{}).
		Where("subscription_id = ? AND status IN ? AND run_on IS NOT NULL", sub.ID, sent).
		Order("run_on DESC").Limit(1).Pluck("run_on", &runs).Error; err != nil {
		return fmt.Errorf("find the subscription's last invoice: %w", err)
	}
	at := sub.CancelledAt.In(s.zone())
	on := at.Format(time.DateOnly)
	// both are what the customer's email and staff's both say, in l.
	both := func(l utils.Locale) map[string]any {
		// The last month is the one its latest invoice bills, which is the
		// last: "No more invoices or charges after December's".
		last := ""
		if len(runs) == 1 {
			last = l.MonthName(day(runs[0]))
		}
		params := map[string]any{
			"by": sub.CancelledBy, "reason": sub.CancelReason, "ends": s.writeDay(l, ends), "ends_short": l.MonthDay(ends),
			"ends_long": l.LongDay(ends), "ends_full": l.FullDay(ends), "last_month": last, "owed": owed != nil,
			"next_month": l.MonthName(day(ends).AddDate(0, 0, 1)),
		}
		everyAmount(params, "amount", l, *sub)
		if owed != nil {
			params["owed_number"], params["owed_amount"] = owed.Number, l.Money(owed.Payable, sub.Currency)
			params["owed_due"], params["owed_due_long"] = l.MonthDay(owed.DueOn), l.LongDay(owed.DueOn)
		}
		return params
	}
	theirs := both(c.Locale())
	theirs["cancelled"] = s.writeDay(c.Locale(), on)
	theirs["link"] = s.portalPage + "/subscriptions/" + fmt.Sprint(sub.ID)
	ours := func(l utils.Locale) map[string]any {
		params := both(l)
		params["customer"], params["name"], params["when"] = c.Name, sub.Name, l.At(l.LongDay(on), at)
		params["link"] = s.adminPage + "/subscriptions/" + fmt.Sprint(sub.ID)
		return params
	}
	key := cancelKey(*sub)
	if err := s.tellOnce(ctx, tx, c, sub, mailer.TemplateSubscriptionCancelled, theirs, key); err != nil {
		return err
	}
	return s.tellStaffAt(ctx, tx, c, ours, key)
}

// tellStaffAt queues, through tx, the email that tells staff customer c
// cancelled, with the params of a language, once for the cancellation named
// by key: to the one
// address Settings › Customer portal tells staff at, or General's email while
// it names none, so that a business can send it where cancellations are
// dealt with rather than to everybody who bills. That address is the
// business's billing, by name, and the email says at its foot that it went
// there (told_at). It is nobody's own, so it is written to in the language
// new customers start with. An install with neither, which setup asks for,
// tells each Admin and member of Billing, as every cancellation did before
// there was an address to name.
func (s *Service) tellStaffAt(ctx context.Context, tx *gorm.DB, c models.Customer,
	params func(utils.Locale) map[string]any, key string,
) error {
	v := s.settings.Current()
	to := cmp.Or(v.Portal.TellStaffAt, v.General.BillingEmail)
	if to == "" {
		return s.tellStaff(ctx, tx, c, mailer.TemplateSubscriptionCancelledStaff, params, key)
	}
	if s.mailer == nil {
		return nil
	}
	loc := utils.Locale(v.General.Language)
	at := params(loc)
	at["told_at"] = to
	return s.mailer.Queue(ctx, tx, mailer.Message{
		Template: mailer.TemplateSubscriptionCancelledStaff, Language: loc.Language(),
		To: mail.Address{Name: billingOf(v), Address: to}, CustomerID: &c.ID, Params: at, DedupeKey: key + ":staff",
	})
}

// billingOf is the name the business's billing goes by, as the email that
// tells it of a cancellation is addressed: "Fjord Works billing", or the
// business's own in a language that puts the two together another way, and
// no name while the business has none.
func billingOf(v settings.Values) string {
	if v.General.BusinessName == "" || v.General.Language != "en" {
		return v.General.BusinessName
	}
	return v.General.BusinessName + " billing"
}

// ToldStaff says whether e, one of the emails that told of a cancellation
// (Cancellation), told staff rather than the customer: sent to a member of
// staff, as it was before Settings › Customer portal named one address to
// tell, or to that address.
func ToldStaff(e models.Email) bool {
	return e.StaffID != nil || e.Template == mailer.TemplateSubscriptionCancelledStaff
}

// cancelKey names sub's cancellation, which its emails are keyed by: a
// subscription cancelled, kept and cancelled again is told of twice.
func cancelKey(sub models.Subscription) string {
	return fmt.Sprintf("subscription_cancelled:%d:%d", sub.ID, sub.CancelledAt.Unix())
}

// Cancellation is what a cancelled subscription's page says beside it: the
// invoice it leaves owed, nil when every one is paid, and the emails that told
// its customer and staff of it, the customer's first.
type Cancellation struct {
	Owed *Owed
	Told []models.Email
}

// Cancellation is what sub, which its customer cancelled, leaves owed, and
// who was told of it.
func (s *Service) Cancellation(ctx context.Context, sub models.Subscription) (*Cancellation, error) {
	owed, err := stillOwed(ctx, s.db, sub.ID)
	if err != nil {
		return nil, err
	}
	out := &Cancellation{Owed: owed}
	// Each email's key is the cancellation's and a suffix. LIKE reads each
	// underscore in it as any one character, which takes in the key itself,
	// and no other key differs from it only there. The customer's is queued
	// first, so the order they were made in puts it first.
	if err := s.db.WithContext(ctx).Where("dedupe_key LIKE ?", cancelKey(sub)+":%").
		Order("id").Find(&out.Told).Error; err != nil {
		return nil, fmt.Errorf("find who was told of the cancellation: %w", err)
	}
	return out, nil
}

// Cancelled is a subscription its customer cancelled, and the customer.
type Cancelled struct {
	Subscription models.Subscription
	Customer     models.Customer
}

// LastCancelled is the subscription a customer cancelled last, whether it
// still runs to its last day or has ended, and whose it is, which Settings ›
// Customer portal says under the switch that lets customers cancel; nil
// before the first. One kept going is cancelled no more, as keeping it
// clears its cancellation.
func (s *Service) LastCancelled(ctx context.Context) (*Cancelled, error) {
	var sub models.Subscription
	if err := s.db.WithContext(ctx).Where("cancelled_at IS NOT NULL").Order("cancelled_at DESC").Order("id DESC").
		Limit(1).Find(&sub).Error; err != nil {
		return nil, fmt.Errorf("find the last subscription cancelled: %w", err)
	}
	if sub.ID == 0 {
		return nil, nil
	}
	var c models.Customer
	if err := s.db.WithContext(ctx).Take(&c, sub.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("find the cancelled subscription's customer: %w", err)
	}
	return &Cancelled{Subscription: sub, Customer: c}, nil
}

// tellStaff queues, through tx, the email template with the params of their
// language to each Admin and each member of Billing, about customer c, once
// for the change named by key: a change asked for, which whoever bills them
// may make, and a cancellation where no address is named to tell
// (tellStaffAt). One who is turned off, or has no address, is left out.
func (s *Service) tellStaff(ctx context.Context, tx *gorm.DB, c models.Customer, template string,
	params func(utils.Locale) map[string]any, key string,
) error {
	if s.mailer == nil {
		return nil
	}
	var staff []models.Staff
	if err := tx.WithContext(ctx).Where("role IN ? AND disabled = ? AND email <> ?",
		[]string{models.RoleAdmin, models.RoleBilling}, false, "").Order("id").Find(&staff).Error; err != nil {
		return fmt.Errorf("find the staff to tell: %w", err)
	}
	first := s.settings.Current().General.Language
	for _, a := range staff {
		loc := a.Locale(first)
		if err := s.mailer.Queue(ctx, tx, mailer.Message{
			Template: template, Language: loc.Language(), To: mail.Address{Name: a.Name, Address: a.Email},
			StaffID: &a.ID, CustomerID: &c.ID, Params: params(loc), DedupeKey: fmt.Sprintf("%s:%d", key, a.ID),
		}); err != nil {
			return err
		}
	}
	return nil
}

// everyAmount puts what sub bills before tax in params under name, as l
// writes an amount, and beside it how often: the unit and how many of it,
// which the email says in words, "$125.00 a month" and "$300.00 every 3
// months".
func everyAmount(params map[string]any, name string, l utils.Locale, sub models.Subscription) {
	params[name], params[name+"_unit"] = l.Money(sub.Amount, sub.Currency), sub.EveryUnit
	params[name+"_every"] = sub.EveryCount
}
