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

package payments

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// The actions autopay's charges are logged under, each about the invoice it
// charged, whose history lists them: a try declined, with tries left; the
// last try declined, the invoice kept due or marked uncollectible and
// autopay paused; and the customer asked, by staff, for another card. A try
// that goes through is the payment it makes, marked as autopay's.
const (
	ActionAutopayDeclined = "payments.autopay_declined"
	ActionAutopayGaveUp   = "payments.autopay_gave_up"
	ActionAutopayAsked    = "payments.autopay_asked"
)

const (
	// AutopayEvery is how often the worker looks for tries to make: a day's
	// tries at the time Settings › Server sets, give or take this, and an
	// invoice sent later in the day charged soon after.
	AutopayEvery = time.Minute
	// AutopayDaily is how often autopay's day comes round, as Settings ›
	// Server lists the worker and says when it is late.
	AutopayDaily = 24 * time.Hour
	// autopayBatch is how many invoices, or customers on autopay, a pass
	// reads at a time; it reads again until none is left.
	autopayBatch = 50
	// chargeHold is how long a server charging an invoice keeps it from the
	// others: longer than a charge and the provider's own retries take, and
	// short enough that one a server stopped holding is tried again soon.
	chargeHold = 10 * time.Minute
	// unreachableWait is how long an invoice waits when the payment provider
	// could not be reached, which is no try: autopay asks again soon.
	unreachableWait = 10 * time.Minute
	// clearingWait is how long an invoice waits while a bank payment is
	// clearing for all of it: the bank answers in days, and whether there
	// is anything left to charge waits for that.
	clearingWait = 24 * time.Hour
	// resendFor is how long a try the provider never answered is sent again
	// under its own reference, which the provider takes as the same payment:
	// within the day its idempotency keys last, with an hour to spare. An
	// older one is given up, and a new try made in its place.
	resendFor = 23 * time.Hour
)

// codeUnanswered is the failure a try keeps when the provider never answered
// it and it was given up, which counts as no try: another is made in its
// place, under its number. It keeps it should its money turn out to have been
// taken after all (collectLate).
const codeUnanswered = "unanswered"

// AutopayPass is what a pass of autopay came to: the tries made, and of them
// those that went through, a bank payment started included, and those
// declined; and the emails it gave the outbox, before a charge and to say
// autopay is paused, each once, however many passes there are.
type AutopayPass struct {
	Tried, Charged, Declined, Told int
}

// RunAutopay makes autopay's tries as they fall due, until ctx ends: each day
// from autopay's time, every invoice whose day to be charged has come and
// every declined one whose next try has; before it only those of days gone
// by, a day the server was down. Each pass that tried anything is recorded for
// Settings › Server, and so is the day's first from that time, which also
// queues the day's emails before a charge, and tells whose autopay is paused.
func (s *Service) RunAutopay(ctx context.Context) {
	tick := time.NewTicker(AutopayEvery)
	defer tick.Stop()
	for {
		s.lookAutopay(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// lookAutopay makes the tries due now, and records the pass.
func (s *Service) lookAutopay(ctx context.Context) {
	now := s.now().In(s.zone())
	today := now.Format(time.DateOnly)
	through := s.settings.Current().Server.RunsThrough(jobs.Autopay, now)
	daily := through == today && !s.autopayRan(ctx, today)
	pass, err := s.ChargeAutopay(ctx, through, daily)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		s.log.Error("could not make autopay's tries; trying again in a minute", "error", err)
		if s.runs != nil {
			s.runs.Failed(ctx, jobs.Autopay, err)
		}
		return
	}
	if s.runs != nil && (pass.Tried > 0 || daily) {
		s.runs.Went(ctx, jobs.Autopay, through, pass.Tried)
	}
}

// autopayTime is when autopay charges on day, where day is.
func (s *Service) autopayTime(day time.Time) time.Time {
	return s.settings.Current().Server.RunAt(jobs.Autopay, day)
}

// autopayRan reports whether autopay's pass of day went, by any server, and
// went well: one that met trouble leaves the day's emails before a charge to
// the next, which sends those it could not, each once. Not knowing is taken
// as not.
func (s *Service) autopayRan(ctx context.Context, day string) bool {
	if s.runs == nil {
		return false
	}
	last, ok, err := s.runs.Last(ctx, jobs.Autopay)
	return err == nil && ok && last.Did(day)
}

// ChargeAutopay makes every try autopay has due on or before the day through
// (2006-01-02): each invoice waiting for its day to be charged, once the day
// has come, and each declined one whose next try's day has
// (models.Invoice.NextAutopayTry); and when before is true, the emails before
// a charge that go that day (tellBefore), and first those to the customers
// Settings has paused autopay for (tellPaused), while the invoices it leaves
// them to pay still say autopay was to. Each invoice is tried on its own
// (chargeInvoice), so that one that meets trouble stops no other; the pass
// goes on, and reports the first trouble it met.
func (s *Service) ChargeAutopay(ctx context.Context, through string, before bool) (AutopayPass, error) {
	var pass AutopayPass
	day, err := time.Parse(time.DateOnly, through)
	if err != nil {
		return pass, fmt.Errorf("charge autopay's tries through %q: %w", through, err)
	}
	var trouble error
	if before {
		pass.Told, trouble = s.tellPaused(ctx)
	}
	retries := s.settings.Current().Autopay.Retries()
	var after uint64
	for {
		var due []models.Invoice
		err := s.db.WithContext(ctx).Where("id > ? AND status = ? AND autopay_state IN ?", after, models.InvoiceDue,
			[]string{models.AutopayWaiting, models.AutopayRetrying}).
			Where("(autopay_held_until IS NULL OR autopay_held_until <= ?)", s.now()).
			Order("id").Limit(autopayBatch).Find(&due).Error
		if err != nil {
			return pass, errors.Join(trouble, fmt.Errorf("find the invoices autopay charges: %w", err))
		}
		for _, inv := range due {
			after = inv.ID
			if next, ok := inv.NextAutopayTry(retries); ok && next > through {
				continue
			}
			out, tried, err := s.chargeInvoice(ctx, inv.ID, through, nil)
			if ctx.Err() != nil {
				return pass, ctx.Err()
			}
			if _, refused := apierr.As(err); err != nil && !refused {
				s.log.Error("could not make autopay's try", "invoice", inv.ID, "error", err)
				if trouble == nil {
					trouble = fmt.Errorf("charge invoice %d: %w", inv.ID, err)
				}
				continue
			}
			if !tried {
				continue
			}
			pass.Tried++
			if out != nil && out.Payment != nil {
				pass.Charged++
			} else if err != nil {
				pass.Declined++
			}
		}
		if len(due) < autopayBatch {
			break
		}
	}
	if before {
		told, err := s.tellBefore(ctx, day)
		pass.Told += told
		if err != nil && trouble == nil {
			trouble = err
		}
	}
	return pass, trouble
}

// TryNow makes the next try at the invoice numbered number now, as by, a
// member of staff, rather than on its day: the same try autopay would make,
// counted among its tries, so that the ones after it keep their days, counted
// from the first. No agreement is asked: the customer's agreement to autopay
// covers it. Only an invoice autopay is retrying is tried; a try that is
// declined is refused in the bank's words, as staff's Charge is.
func (s *Service) TryNow(ctx context.Context, by audit.Actor, number string) (*Outcome, error) {
	inv, err := s.openInvoice(ctx, number)
	if err != nil {
		return nil, err
	}
	number = numberOf(inv)
	out, tried, err := s.chargeInvoice(ctx, inv.ID, "", &by)
	if err != nil {
		return nil, err
	}
	if !tried {
		return nil, apierr.Conflict("Autopay is not retrying %s, so there is no try to make now.", number)
	}
	return out, nil
}

// chargeInvoice makes autopay's try at the invoice with id, when it is due by
// the day through, or now for staff (staff not nil, through ""), and reports
// whether it made one: the try is readied with the invoice held (claimCharge),
// the provider is asked for the money with nobody there to approve it, and
// what it answers is landed as a payment online is, autopay's bookkeeping
// with it (autopayLanded). A decline comes back as its refusal, in the bank's
// words, beside whether a try was made.
func (s *Service) chargeInvoice(ctx context.Context, id uint64, through string, staff *audit.Actor,
) (*Outcome, bool, error) {
	var ch *charge
	err := s.onceClear(ctx, func() (left []onItsWay, err error) {
		ch, left, err = s.claimCharge(ctx, id, through, staff)
		return left, err
	})
	if _, refused := apierr.As(err); refused && staff == nil {
		// What the customer left in its way can't be called off yet, as the
		// provider can't be reached, or is still working on it.
		if herr := s.holdCharge(ctx, id, s.now().Add(unreachableWait)); herr != nil {
			return nil, false, herr
		}
	}
	if err != nil || ch == nil {
		return nil, false, err
	}
	by := audit.System
	if staff != nil {
		by = *staff
	}
	// The method's provider is one claimCharge found taking payments.
	res, err := s.through(ch.m.Kind).Pay(ctx, provider.Request{
		Reference: ch.try.Reference, Customer: ch.m.ProviderCustomer, PaymentMethod: ch.m.ProviderMethod,
		OffSession: true, Method: ch.try.Method, Amount: ch.try.Gross(), Currency: ch.try.Currency,
		Description: describe([]string{ch.number}),
	})
	switch {
	case errors.Is(err, provider.ErrUnavailable):
		// Whether the provider took the money is not known: the try stays as
		// it was, to be sent again under its reference once the invoice is
		// tried again, which the provider takes as the same payment, and it is
		// no try of autopay's until it is answered.
		s.log.Warn("the payment provider could not be reached for autopay; it is tried again soon", "invoice", id)
		if herr := s.holdCharge(ctx, id, s.now().Add(unreachableWait)); herr != nil {
			return nil, false, herr
		}
		return nil, false, fromProvider(err)
	case errors.Is(err, provider.ErrCardDetails), errors.Is(err, provider.ErrNotFound):
		// The saved method cannot be charged as it is kept, or is no longer
		// at the provider: nothing was charged, and the try is declined, as
		// the bank's no would be.
		unusable, gone := savedUnusable, savedGone
		if ch.m.Kind == models.MethodPayPal {
			unusable, gone = paypalUnusable, paypalGone
		}
		res = provider.Result{Status: provider.Failed, FailureCode: codeCardDetails, FailureMessage: string(unusable)}
		if errors.Is(err, provider.ErrNotFound) {
			res.FailureCode, res.FailureMessage = codeNotFound, string(gone)
		}
	case err != nil:
		// The try stays held, to be sent again under its reference once the
		// hold lapses.
		return nil, false, fmt.Errorf("charge invoice %d by autopay: %w", id, err)
	}
	out, err := s.land(ctx, by, ch.try.ID, res)
	return out, true, err
}

// charge is a try autopay is about to make, as claimCharge readied it: the
// invoice's number, the customer, the saved card or bank account autopay
// charges, and the try, new or one the provider never answered, sent again.
type charge struct {
	number string
	c      models.Customer
	m      models.PaymentMethod
	try    models.PaymentTry
}

// claimCharge readies autopay's try at the invoice with id, in a transaction
// with the invoice locked, so that of two servers at once one makes it: the
// invoice is held for chargeHold while it is tried (Invoice.AutopayHeldUntil),
// and the try written down before the provider is asked, its reference the
// provider's idempotency key. It readies nothing (nil) when there is nothing
// to try: the invoice paid or voided since, its next try's day not come by
// through, or another server holding it; and for staff, each of those is a
// refusal.
//
// An invoice whose customer turned autopay off or paused it, or whose
// subscription staff took off it, is stopped, and left to be paid by hand
// (autopayMethod); one a bank payment is clearing for all of waits a day for
// the bank's answer; and while the provider of the method it charges takes no
// payments, it waits a while, as no try is made. A try the provider never answered, which a server
// that stopped while asking leaves, is sent again under its reference, which
// the provider takes as the same payment, while that can be; an older one is
// given up, as no try, and a new one made in its place.
//
// Another payment of the invoice that is on its way is waited for, as an
// invoice has one at a time: the customer may be paying it themselves at this
// very moment, and is left to for sweepAfter. One they left waiting longer
// than that, and for staff any left waiting, is answered as left, to be
// called off first (onceClear), and nothing is readied yet.
func (s *Service) claimCharge(ctx context.Context, id uint64, through string, staff *audit.Actor,
) (out *charge, left []onItsWay, err error) {
	// refusal is what staff are told when no try is readied: kept apart from
	// the transaction's errors, so that what it did, stopping or holding the
	// invoice, is kept all the same.
	var refusal error
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		out, left, refusal = nil, nil, nil
		var inv models.Invoice
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&inv, id).Error; err != nil {
			return fmt.Errorf("lock invoice %d: %w", id, err)
		}
		number := numberOf(inv)
		now := s.now()
		refuse := func(err error) error {
			refusal = err
			return nil
		}
		// Staff try again only what autopay is retrying: one waiting for its
		// day is charged on it, as the customer agreed.
		if !inv.AutopayTrying() || (staff != nil && inv.AutopayState != models.AutopayRetrying) {
			return refuse(apierr.Conflict("Autopay is not retrying %s, so there is no try to make now.", number))
		}
		if inv.AutopayHeldUntil != nil && inv.AutopayHeldUntil.After(now) {
			return refuse(apierr.Conflict("Autopay is trying %s just now. Look again in a minute.", number))
		}
		next, ok := inv.NextAutopayTry(s.settings.Current().Autopay.Retries())
		switch {
		case staff == nil && ok && next > through:
			return nil
		case !ok && inv.AutopayState != models.AutopayRetrying:
			// Waiting with no day to be charged on, which sending never
			// leaves: there is nothing to try, and it is left to be paid by
			// hand rather than looked at again each minute.
			if err := stopCharging(ctx, tx, inv.ID); err != nil {
				return err
			}
			return refuse(apierr.Conflict("Autopay has no day to charge %s on.", number))
		}
		var c models.Customer
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the customer of %s: %w", number, err)
		}
		if !ok {
			// Settings › Autopay has fewer tries now than were made: the last
			// was the last after all.
			last, err := lastTry(ctx, tx, inv.ID)
			if err != nil {
				return err
			}
			return s.gaveUp(ctx, tx, &inv, c, last, now)
		}
		m, why, err := s.autopayMethod(ctx, tx, c, inv)
		if err != nil {
			return err
		}
		if why != nil {
			if err := stopCharging(ctx, tx, inv.ID); err != nil {
				return err
			}
			s.log.Info("autopay stopped before charging an invoice", "invoice", number, "why", why.String())
			return refuse(apierr.Conflict("%s", why))
		}
		if inv.Payable() == 0 {
			if err := holdInvoice(ctx, tx, inv.ID, now.Add(clearingWait)); err != nil {
				return err
			}
			return refuse(apierr.Conflict(
				"A bank payment is clearing for all %s owes: there is nothing to charge until the bank answers.", number))
		}
		if !ready(s.through(m.Kind)) {
			if err := holdInvoice(ctx, tx, inv.ID, now.Add(unreachableWait)); err != nil {
				return err
			}
			return refuse(apierr.Unavailable("Payments can't be taken online just now. Try again later."))
		}
		others, err := unsettled(ctx, tx, []uint64{inv.ID})
		if err != nil {
			return err
		}
		// Autopay's own tries are readyTry's to go on with.
		others = slices.DeleteFunc(others, func(w onItsWay) bool { return w.Autopay })
		patience := sweepAfter
		if staff != nil {
			patience = 0
		}
		busy, waiting := inTheWay(others, now, patience)
		switch {
		case busy != nil:
			return refuse(beingPaid(number))
		case len(waiting) > 0:
			left = waiting
			return nil
		}
		try, wait, err := s.readyTry(ctx, tx, inv, c, m, staff, now)
		if err != nil {
			return err
		}
		if wait {
			if err := holdInvoice(ctx, tx, inv.ID, now.Add(chargeHold)); err != nil {
				return err
			}
			return refuse(apierr.Conflict("The payment provider is still working on a try at %s. Look again in a minute.",
				number))
		}
		if err := holdInvoice(ctx, tx, inv.ID, now.Add(chargeHold)); err != nil {
			return err
		}
		out = &charge{number: number, c: c, m: m, try: try}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if staff != nil && refusal != nil {
		return nil, nil, refusal
	}
	return out, left, nil
}

// readyTry is the try autopay makes at inv now, through tx: one the provider
// never answered, sent again while it can be, or a new one; or wait, when the
// provider has a try at the invoice under way, whose event will say how it
// went. A try too old to send again is given up first, as no try.
func (s *Service) readyTry(ctx context.Context, tx *gorm.DB, inv models.Invoice, c models.Customer,
	m models.PaymentMethod, staff *audit.Actor, now time.Time,
) (try models.PaymentTry, wait bool, err error) {
	var pending models.PaymentTry
	if err := tx.WithContext(ctx).
		Where("autopay = ? AND status IN ? AND payment_id IS NULL", true,
			[]string{models.TryStarted, models.TryProcessing}).
		Where("id IN (?)", tx.Model(&models.PaymentTryInvoice{}).Select("try_id").Where("invoice_id = ?", inv.ID)).
		Order("id DESC").Limit(1).Find(&pending).Error; err != nil {
		return try, false, fmt.Errorf("find autopay's tries at invoice %d: %w", inv.ID, err)
	}
	switch {
	case pending.ID != 0 && pending.Status == models.TryProcessing:
		return try, true, nil
	case pending.ID != 0 && pending.CreatedAt.After(now.Add(-resendFor)):
		// Its provider is asked again from now on (inTheWay).
		if err := tx.WithContext(ctx).Model(&models.PaymentTry{}).Where("id = ?", pending.ID).
			UpdateColumn("updated_at", now).Error; err != nil {
			return try, false, fmt.Errorf("send try %d again: %w", pending.ID, err)
		}
		pending.UpdatedAt = now
		return pending, false, nil
	case pending.ID != 0:
		if err := tx.WithContext(ctx).Model(&models.PaymentTry{}).Where("id = ?", pending.ID).Updates(map[string]any{
			"status": models.TryCanceled, "failure_code": codeUnanswered, "updated_at": now,
			"failure_message": apierr.English("The payment provider never answered this try."),
		}).Error; err != nil {
			return try, false, fmt.Errorf("give up try %d: %w", pending.ID, err)
		}
	}
	try, err = s.newAutopayTry(ctx, tx, inv, c, m, staff, now)
	return try, false, err
}

// newAutopayTry writes down, through tx, autopay's next try at inv: the one
// after the last it made, for all that can be paid of inv now, charged to m,
// with the fee Settings › Payments sets for its way to pay (FeeFor), which
// autopay pays as a payment online does, and c, its customer, does not while
// their fees are waived (paymentsFor); as staff, who tried it now, or by
// itself (nil).
func (s *Service) newAutopayTry(ctx context.Context, tx *gorm.DB, inv models.Invoice, c models.Customer,
	m models.PaymentMethod, staff *audit.Actor, now time.Time,
) (models.PaymentTry, error) {
	amount := inv.Payable()
	pay := s.paymentsFor(c)
	fee := FeeFor(pay, m.Kind, amount)
	rate, fixed := FeeTermsFor(pay, m.Kind)
	try := models.PaymentTry{
		Reference: utils.NewToken(), CustomerID: c.ID, Status: models.TryStarted, Method: m.Kind,
		Amount: amount, Fee: fee, FeeRate: rate, FeeFixed: fixed, Currency: inv.Currency,
		Provider: s.through(m.Kind).Name(), CreatedAt: now, UpdatedAt: now, Autopay: true, Attempt: inv.AutopayTries + 1,
		CardBrand: m.CardBrand, BankName: m.BankName, Last4: m.Last4, PayerEmail: m.PayerEmail,
	}
	if staff != nil {
		try.ChargedBy, try.ChargedByID = utils.Truncate(staff.Name, 255), staff.ID
	}
	if err := tx.WithContext(ctx).Create(&try).Error; err != nil {
		return try, fmt.Errorf("write autopay's try down: %w", err)
	}
	row := models.PaymentTryInvoice{TryID: try.ID, InvoiceID: inv.ID, Amount: amount}
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		return try, fmt.Errorf("write down what autopay's try is for: %w", err)
	}
	s.log.Info("autopay try started", "try", try.ID, "invoice", inv.ID, "attempt", try.Attempt,
		"amount", try.Amount, "fee", try.Fee)
	return try, nil
}

// autopayMethod is the saved method autopay charges inv, c's, with now, read
// through tx, or why it charges nothing: c's autopay charges none
// (chargedNow), being off, or paused waiting for another method, or theirs
// one that is gone or that Settings keeps autopay from; or inv is one staff
// turned the method's way to pay off for; or its subscription was taken off
// autopay by staff.
func (s *Service) autopayMethod(ctx context.Context, tx *gorm.DB, c models.Customer, inv models.Invoice,
) (models.PaymentMethod, utils.Worded, error) {
	var none models.PaymentMethod
	charged, err := s.chargedNow(ctx, tx, c)
	if err != nil {
		return none, nil, err
	}
	now, number := charged[c.ID], numberOf(inv)
	switch {
	case now.gone:
		return none, apierr.Sentence("The method autopay charged is no longer saved, so %s is paid by hand.", number), nil
	case now.leftOut != nil && now.leftOut.Kind == models.MethodPayPal:
		return none, apierr.Sentence("Autopay no longer charges PayPal accounts, so %s is paid by hand.", number), nil
	case now.leftOut != nil:
		return none, apierr.Sentence("Autopay no longer charges bank accounts, so %s is paid by hand.", number), nil
	case now.method == nil:
		return none, apierr.Sentence("Autopay is not on for %s, so %s is paid by hand.", c.Name, number), nil
	case !inv.Takes(now.method.Kind):
		return none, apierr.Sentence("%s can't be paid %s, which autopay would charge, so it is paid by hand.", number,
			waySaid(now.method.Kind)), nil
	}
	if inv.SubscriptionID != nil {
		var sub models.Subscription
		if err := tx.WithContext(ctx).Select("id", "charge_itself").Take(&sub, *inv.SubscriptionID).Error; err != nil {
			return none, nil, fmt.Errorf("find the subscription of %s: %w", number, err)
		}
		if !sub.ChargeItself {
			return none, apierr.Sentence("Its subscription is no longer charged by autopay, so %s is paid by hand.", number), nil
		}
	}
	return *now.method, nil, nil
}

// holdInvoice keeps autopay from the invoice with id until, through tx.
func holdInvoice(ctx context.Context, tx *gorm.DB, id uint64, until time.Time) error {
	if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", id).
		UpdateColumn("autopay_held_until", until).Error; err != nil {
		return fmt.Errorf("hold invoice %d from autopay: %w", id, err)
	}
	return nil
}

// holdCharge holds the invoice with id from autopay until, in a transaction
// of its own.
func (s *Service) holdCharge(ctx context.Context, id uint64, until time.Time) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return holdInvoice(ctx, tx, id, until)
	})
}

// stopCharging stops autopay charging the invoice with id, through tx: it is
// left to be paid by hand, reminded as any other.
func stopCharging(ctx context.Context, tx *gorm.DB, id uint64) error {
	if err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", id).UpdateColumns(map[string]any{
		"autopay_state": models.AutopayStopped, "autopay_held_until": nil,
	}).Error; err != nil {
		return fmt.Errorf("stop autopay charging invoice %d: %w", id, err)
	}
	return nil
}

// lastTry is the last try autopay made at the invoice with id that counted,
// read through tx: declined or gone through, not one given up unanswered.
func lastTry(ctx context.Context, tx *gorm.DB, id uint64) (models.PaymentTry, error) {
	var t models.PaymentTry
	err := tx.WithContext(ctx).Where("autopay = ? AND failure_code <> ?", true, codeUnanswered).
		Where("id IN (?)", tx.Model(&models.PaymentTryInvoice{}).Select("try_id").Where("invoice_id = ?", id)).
		Order("attempt DESC").Order("id DESC").Limit(1).Find(&t).Error
	if err != nil {
		return t, fmt.Errorf("find autopay's last try at invoice %d: %w", id, err)
	}
	return t, nil
}
