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
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// actionSubscriptionPaused is the subscriptions' own action for a pause
// (services/subscriptions' ActionPaused), which autopay logs when it pauses
// a subscription after its last try: the payments are made before the
// subscriptions, and cannot name it from there.
const actionSubscriptionPaused = "subscriptions.paused"

// afterLastUncollectible is Settings › Autopay's After the last try that
// marks the invoice uncollectible, rather than keeping it due.
const afterLastUncollectible = "uncollectible"

// ComingCharge is a charge autopay is to make for a run of a subscription
// that has yet to issue its invoice, as the email before it names it: whose
// it is, the subscription and its name, the run's day and the month it bills
// for in the customer's words, what its invoice comes to, worked out today,
// in its currency's minor units, and the day autopay charges it, the run's
// own or the day its invoice is due.
type ComingCharge struct {
	CustomerID     uint64
	SubscriptionID uint64
	Name           string
	RunOn          string
	Month          string
	Amount         int64
	Currency       string
	On             string
}

// ComingCharges are the runs to come whose invoices autopay charges on a day
// (services/subscriptions), for the email before each charge, and on a day
// from one day through another ("" for any day through it), for Emails'
// Coming up (TriesComing, BeforeComing); the day autopay next charges a
// customer an invoice, read through tx, which the email with the receipt of
// a payment autopay made names, "" for none; and the first charge of each
// subscription it charges, the soonest first, without its amount, of which
// Settings › Server says the soonest that autopay will make (NextTry).
type ComingCharges interface {
	AutopayComing(ctx context.Context, on string) ([]ComingCharge, error)
	AutopayCharges(ctx context.Context, from, through string) ([]ComingCharge, error)
	AutopayNext(ctx context.Context, tx *gorm.DB, c models.Customer) (string, error)
	AutopayFirst(ctx context.Context) ([]ComingCharge, error)
}

// Charging is what autopay's charges need that is made after the service:
// the runs to come, which its emails before a charge name, as the email with
// the receipt of one names the next, and admin's address, PUBLIC_URL's
// /admin, where its email to staff opens the invoice.
type Charging struct {
	Coming    ComingCharges
	AdminPage string
}

// ChargeWith gives autopay what it needs that is made after the service
// (Charging), before its worker starts. Without it, no email before a charge
// names a run to come, and staff's email opens nothing.
func (s *Service) ChargeWith(c Charging) { s.charging = c }

// autopayLanded does autopay's bookkeeping through tx once what came of try
// is kept, for a try of autopay's; any other is none of its business. A try
// that went through, or a bank charge under way, which counts as one that
// went through (a bank that returns it leaves the invoice to be paid by
// hand, and nothing tries it again), marks its invoice charged. One declined
// is a try made, counted on the invoice with its day: the invoice is tried
// again on the next day Settings › Autopay sets, and the customer told
// (autopayDeclined), or, after the last, it is given up on (gaveUp); one
// whose bank, or PayPal, wants the customer to approve the payment is tried
// no more, as no try could be approved (wantsApproval). A card the provider
// is still working on is neither yet. Either way the invoice is no longer
// held, for its next try to be made when it falls due.
func (s *Service) autopayLanded(ctx context.Context, tx *gorm.DB, try models.PaymentTry) error {
	if !try.Autopay || (try.Status == models.TryProcessing && try.PaymentID == nil) {
		return nil
	}
	var inv models.Invoice
	err := db.LockForUpdate(tx.WithContext(ctx)).
		Where("id IN (?)", tx.Model(&models.PaymentTryInvoice{}).Select("invoice_id").Where("try_id = ?", try.ID)).
		Take(&inv).Error
	if err != nil {
		return fmt.Errorf("find the invoice autopay's try %d was for: %w", try.ID, err)
	}
	if try.Status == models.TrySucceeded || try.Status == models.TryProcessing {
		inv.AutopayState = models.AutopayCharged
		count(&inv, try, s.Today())
		return saveAutopay(ctx, tx, inv)
	}
	// A try declined after the invoice was paid some other way, voided, or
	// left to be paid by hand changes nothing more.
	if !inv.AutopayTrying() {
		return saveAutopay(ctx, tx, inv)
	}
	count(&inv, try, s.Today())
	if try.FailureCode == provider.CodeAuthenticationRequired {
		return s.wantsApproval(ctx, tx, inv, try)
	}
	inv.AutopayState = models.AutopayRetrying
	return s.autopayDeclined(ctx, tx, inv, try)
}

// wantsApproval keeps, through tx, that try at inv, which is locked and has
// it counted, was declined by a bank, or PayPal, that wants the customer to
// approve the payment themselves. Nobody is there to approve a payment
// autopay makes, and every try it made would be declined the same way, so
// it tries the invoice no more: the invoice is kept due, for the customer
// to pay from its link, approving the payment as they do, and reminders go
// to them as for any other invoice. The trail says so, about the invoice,
// and the customer is emailed, when Settings › Autopay says to email them
// after a declined try. Their autopay stays on, and their subscription runs
// on: it was this payment the bank wanted approved, not the card, and the
// next may go through as it is.
func (s *Service) wantsApproval(ctx context.Context, tx *gorm.DB, inv models.Invoice, try models.PaymentTry) error {
	ap := s.settings.Current().Autopay
	inv.AutopayState = models.AutopayKeptDue
	if err := saveAutopay(ctx, tx, inv); err != nil {
		return err
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
		return fmt.Errorf("find the customer of invoice %d: %w", inv.ID, err)
	}
	retries := ap.Retries()
	details := triedDetails(inv, c, try)
	details["of"], details["next"] = len(retries)+1, ""
	if err := audit.Record(ctx, tx, s.now(), audit.Event{
		Actor: triedBy(try), Action: ActionAutopayDeclined, About: audit.Invoice(inv.ID, c.ID), Details: details,
	}); err != nil {
		return err
	}
	s.log.Info("autopay try declined, the customer to approve it; the invoice is left to them", "invoice",
		numberOf(inv), "attempt", try.Attempt, "code", try.FailureCode)
	if !ap.EmailFailed {
		return nil
	}
	return s.mailFailed(ctx, tx, inv, c, try, "", retries)
}

// count counts try, made today, among inv's tries: the first's day is kept,
// for the days of the next to be counted from it.
func count(inv *models.Invoice, try models.PaymentTry, today string) {
	inv.AutopayTries = max(inv.AutopayTries, try.Attempt)
	if inv.AutopayFirstOn == "" {
		inv.AutopayFirstOn = today
	}
	inv.AutopayLastOn = today
}

// saveAutopay writes where autopay is with inv through tx, once what came of
// a try is known, which holds it no longer: nothing else of the invoice,
// which is no edit of it, so it keeps the time it was last changed.
func saveAutopay(ctx context.Context, tx *gorm.DB, inv models.Invoice) error {
	err := tx.WithContext(ctx).Model(&models.Invoice{}).Where("id = ?", inv.ID).UpdateColumns(map[string]any{
		"autopay_state": inv.AutopayState, "autopay_tries": inv.AutopayTries, "autopay_first_on": inv.AutopayFirstOn,
		"autopay_last_on": inv.AutopayLastOn, "autopay_held_until": nil,
	}).Error
	if err != nil {
		return fmt.Errorf("keep where autopay is with invoice %d: %w", inv.ID, err)
	}
	return nil
}

// autopayDeclined keeps, through tx, that try at inv, which is locked and has
// it counted, was declined: inv is tried again on the next day Settings ›
// Autopay sets, as the days stand now, the trail says so, about the
// invoice, and the customer is emailed when Settings says to; with no try
// left, autopay gives up on it (gaveUp).
func (s *Service) autopayDeclined(ctx context.Context, tx *gorm.DB, inv models.Invoice, try models.PaymentTry) error {
	ap := s.settings.Current().Autopay
	retries := ap.Retries()
	// The customer is locked, as turning autopay on locks them: autopay
	// paused after the last try is never lost to a method chosen at the
	// same moment, nor that choice to the pause.
	var c models.Customer
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&c, inv.CustomerID).Error; err != nil {
		return fmt.Errorf("find the customer of invoice %d: %w", inv.ID, err)
	}
	next, ok := inv.NextAutopayTry(retries)
	if !ok {
		return s.gaveUp(ctx, tx, &inv, c, try, s.now())
	}
	if err := saveAutopay(ctx, tx, inv); err != nil {
		return err
	}
	details := triedDetails(inv, c, try)
	details["of"], details["next"] = len(retries)+1, next
	if err := audit.Record(ctx, tx, s.now(), audit.Event{
		Actor: triedBy(try), Action: ActionAutopayDeclined, About: audit.Invoice(inv.ID, c.ID), Details: details,
	}); err != nil {
		return err
	}
	s.log.Info("autopay try declined", "invoice", numberOf(inv), "attempt", try.Attempt, "code", try.FailureCode,
		"next", next)
	if !ap.EmailFailed {
		return nil
	}
	return s.mailFailed(ctx, tx, inv, c, try, next, retries)
}

// triedBy is who made try, as the trail names them: the member of staff who
// tried it now, or BillCycle, whose worker made it.
func triedBy(try models.PaymentTry) audit.Actor {
	if staff, ok := chargedBy(try); ok {
		return staff
	}
	return audit.System
}

// triedDetails are what the trail says of try, autopay's at inv, c's: the
// invoice, the try and its money, what it charged, and what the bank said.
func triedDetails(inv models.Invoice, c models.Customer, try models.PaymentTry) map[string]any {
	out := map[string]any{
		"number": numberOf(inv), "customer": c.Name, "attempt": try.Attempt, "try": try.ID,
		"amount": try.Gross(), "currency": try.Currency, "method": try.Method, "card": try.CardBrand,
		"bank": try.BankName, "last4": try.Last4, "code": try.FailureCode, "reason": try.FailureMessage,
	}
	if try.ChargedBy != "" {
		out["charged"] = true
	}
	return out
}

// gaveUp gives up on inv, locked through tx, c's, after its last try, last,
// was declined: it stays due, or is marked uncollectible, as Settings ›
// Autopay says, which reminders leave alone; autopay is paused for c until
// they choose another card or bank account for it; the invoice's
// subscription is paused too, when Settings says to, until then or until
// staff resume it; the trail says so, about the invoice; and the customer and
// staff are emailed, as Settings says.
func (s *Service) gaveUp(ctx context.Context, tx *gorm.DB, inv *models.Invoice, c models.Customer,
	last models.PaymentTry, now time.Time,
) error {
	ap := s.settings.Current().Autopay
	inv.AutopayState = models.AutopayKeptDue
	if ap.AfterLast == afterLastUncollectible {
		inv.AutopayState = models.AutopayUncollectible
	}
	if err := saveAutopay(ctx, tx, *inv); err != nil {
		return err
	}
	number := numberOf(*inv)
	paused := c.Autopay == models.AutopayOn
	if paused {
		details := methodDetails(models.PaymentMethod{
			Kind: last.Method, CardBrand: last.CardBrand, BankName: last.BankName, Last4: last.Last4,
		})
		details["declined"], details["invoice"] = true, number
		if err := s.stopAutopay(ctx, tx, audit.System, c, models.AutopayPaused, ActionAutopayPaused, details,
			now); err != nil {
			return err
		}
	}
	sub := ""
	if ap.PauseSubscription && inv.SubscriptionID != nil {
		var err error
		on := now.In(s.zone()).Format(time.DateOnly)
		if sub, err = pauseSubscription(ctx, tx, *inv.SubscriptionID, number, now, on); err != nil {
			return err
		}
	}
	details := triedDetails(*inv, c, last)
	details["state"], details["paused"] = inv.AutopayState, paused
	if sub != "" {
		details["subscription"] = sub
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: audit.System, Action: ActionAutopayGaveUp, About: audit.Invoice(inv.ID, c.ID), Details: details,
	}); err != nil {
		return err
	}
	s.log.Warn("autopay gave up on an invoice after its last try", "invoice", number, "state", inv.AutopayState,
		"tries", inv.AutopayTries)
	contact := ""
	if ap.EmailFailed {
		if err := s.mailFailed(ctx, tx, *inv, c, last, "", ap.Retries()); err != nil {
			return err
		}
		contact = c.Contact
	}
	if !ap.TellStaff {
		return nil
	}
	return s.tellStaff(ctx, tx, *inv, c, last, sub, contact)
}

// pauseSubscription pauses, through tx, the subscription with id, as
// BillCycle, after autopay's last try at its invoice numbered number was
// declined: with no day it runs again from, so that it makes no invoice
// until its customer chooses another card or bank account for autopay, or
// staff resume it (services/subscriptions). One not active is left as it is,
// and so is one its customer cancelled: it makes no more invoices, and
// resuming it would give it a next run again, undoing the cancellation.
// Its history (models.SubscriptionChange) keeps the pause as on, the day
// it is where the business is, from which it adds nothing to monthly
// recurring. Its name is returned when it was paused.
func pauseSubscription(ctx context.Context, tx *gorm.DB, id uint64, number string, now time.Time, on string,
) (string, error) {
	var sub models.Subscription
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&sub, id).Error; err != nil {
		return "", fmt.Errorf("lock subscription %d: %w", id, err)
	}
	if sub.Status != models.SubscriptionActive || sub.Cancelled() {
		return "", nil
	}
	if err := tx.WithContext(ctx).Model(&models.Subscription{}).Where("id = ?", id).UpdateColumns(map[string]any{
		"status": models.SubscriptionPaused, "paused_until": nil, "paused_by": audit.System.Name, "updated_at": now,
	}).Error; err != nil {
		return "", fmt.Errorf("pause subscription %d: %w", id, err)
	}
	paused := sub.Change(models.RecurringPaused, on, sub.Monthly, 0, nil, now)
	if err := tx.WithContext(ctx).Create(&paused).Error; err != nil {
		return "", fmt.Errorf("write subscription %d's history: %w", id, err)
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: audit.System, Action: actionSubscriptionPaused, About: audit.Subscription(sub.ID, sub.CustomerID),
		Details: map[string]any{"name": sub.Name, "autopay": number},
	}); err != nil {
		return "", err
	}
	return sub.Name, nil
}

// methodWords are the method try charged, as lang names one in an email:
// "Visa ••4242" (methodNamed).
func (s *Service) methodWords(lang string, try models.PaymentTry) string {
	return s.methodNamed(lang, models.PaymentMethod{
		Kind: try.Method, CardBrand: try.CardBrand, BankName: try.BankName, Last4: try.Last4,
		PayerEmail: try.PayerEmail,
	})
}

// methodNamed is m as lang names it in an email: "Visa ••4242", or a PayPal
// account by its address too, "PayPal (stay@blueheroninn.example)", as
// "PayPal" alone names no account in particular.
func (s *Service) methodNamed(lang string, m models.PaymentMethod) string {
	name := s.receipts.Documents.Method(lang, models.Payment{
		Method: m.Kind, CardBrand: m.CardBrand, BankName: m.BankName, Last4: m.Last4,
	})
	if m.Kind == models.MethodPayPal && m.PayerEmail != "" {
		return name + " (" + m.PayerEmail + ")"
	}
	return name
}

// feeTerms are the card fee's terms as an email in l writes them, by the rate
// and fixed part a try kept: "3%", "2.9% + $0.30", or "" for none kept.
func feeTerms(l utils.Locale, rate int, fixed int64, currency string) string {
	parts := []string{}
	if rate > 0 {
		parts = append(parts, l.Percent(rate))
	}
	if fixed > 0 {
		parts = append(parts, l.Money(fixed, currency))
	}
	return strings.Join(parts, " + ")
}

// triedDays are the days autopay's tries at the invoice with id were made,
// read through tx: those that counted, declined or gone through, the first
// first. A day tried twice, as
// when staff try again now on the day autopay tried, is named once: "Tried:
// Dec 23 and Dec 23" reads as a mistake.
func (s *Service) triedDays(ctx context.Context, tx *gorm.DB, id uint64) ([]string, error) {
	var tries []models.PaymentTry
	if err := tx.WithContext(ctx).Select("id", "created_at").
		Where("autopay = ? AND failure_code <> ? AND status IN ?", true, codeUnanswered,
			[]string{models.TryFailed, models.TryCanceled, models.TrySucceeded, models.TryProcessing}).
		Where("id IN (?)", tx.Model(&models.PaymentTryInvoice{}).Select("try_id").Where("invoice_id = ?", id)).
		Order("attempt").Order("id").Find(&tries).Error; err != nil {
		return nil, fmt.Errorf("find autopay's tries at invoice %d: %w", id, err)
	}
	out := make([]string, len(tries))
	for i, t := range tries {
		out[i] = t.CreatedAt.In(s.zone()).Format(time.DateOnly)
	}
	// The tries are in the order they were made, so one day's are side by
	// side.
	return slices.Compact(out), nil
}

// monthDays are days as l writes them in a subject line: "Dec 2".
func monthDays(l utils.Locale, days []string) []string {
	out := make([]string, len(days))
	for i, day := range days {
		out[i] = l.MonthDay(day)
	}
	return out
}

// mailFailed queues, through tx, the email that tells c's account owner try,
// autopay's at inv, was declined: when, why in the bank's words, the
// days tried, and the next try, on next, with how many there are in all by
// retries; or, with next "", that it was the last, and autopay is paused; or
// that the bank, or PayPal, wants them to approve the payment, which the
// email says in BillCycle's words (approve), as the provider words that one
// for its developers, and that autopay tries it no more. It opens the
// invoice by a link of its own, to pay it now.
func (s *Service) mailFailed(ctx context.Context, tx *gorm.DB, inv models.Invoice, c models.Customer,
	try models.PaymentTry, next string, retries []int,
) error {
	if s.receipts.Outbox == nil {
		return nil
	}
	tried, err := s.triedDays(ctx, tx, inv.ID)
	if err != nil {
		return err
	}
	format, loc := s.settings.Current().General.DateFormat, c.Locale()
	approve := try.FailureCode == provider.CodeAuthenticationRequired
	params := map[string]any{
		"customer": c.Name, "first": utils.FirstName(c.Contact), "method": s.methodWords(c.Language, try),
		"bank": try.Method == models.MethodBankAccount, "paypal": try.Method == models.MethodPayPal,
		"number": numberOf(inv), "tried_on": loc.FullDay(s.Today()), "reason": reasonOf(loc, try),
		"amount": loc.Money(try.Gross(), try.Currency), "invoice_amount": loc.Money(try.Amount, try.Currency),
		"fee": "", "fee_terms": "", "tried": monthDays(loc, tried), "due": loc.Day(format, inv.DueOn),
		"of":   len(retries) + 1,
		"last": next == "" && !approve, "approve": approve, "methods": s.methodsPage, "next": "", "next_short": "",
		"last_of": false, "last_on": "",
	}
	if try.Fee > 0 {
		params["fee"], params["fee_terms"] = loc.Money(try.Fee, try.Currency), feeTerms(loc, try.FeeRate, try.FeeFixed,
			try.Currency)
	}
	if next != "" {
		lastOn := next
		if first, err := time.Parse(time.DateOnly, inv.AutopayFirstOn); err == nil && len(retries) > 0 {
			lastOn = max(next, first.AddDate(0, 0, retries[len(retries)-1]).Format(time.DateOnly))
		}
		params["next"], params["next_short"] = loc.LongDay(next), loc.MonthDay(next)
		params["last_of"], params["last_on"] = inv.AutopayTries == len(retries), loc.LongDay(lastOn)
	}
	l, err := s.receipts.Links.Make(ctx, tx, models.LinkInvoice, inv.ID, c.Email, c.Contact)
	if err != nil {
		return err
	}
	params["link"] = s.receipts.Links.URL(l)
	return s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
		Template: mailer.TemplateAutopayFailed, Language: c.Language,
		To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID, Params: params,
		Document:  &mailer.Document{Kind: models.LinkInvoice, ID: inv.ID},
		DedupeKey: failedKey(try),
	})
}

// reasonOf is why try was declined, as an email in l gives it: in the words
// the provider gave, or in BillCycle's own where they are its.
func reasonOf(l utils.Locale, try models.PaymentTry) string {
	return apierr.Retold(l, strings.TrimSpace(try.FailureMessage))
}

// tellStaff queues, through tx, the email that tells each Admin and each
// member of Billing autopay stopped after its last try at inv, c's, last,
// was declined: what became of the invoice, whether its subscription,
// sub, was paused, and whom of the customer's was emailed, contact. Each is
// written to in their own language, and the email opens the invoice in
// admin. One who is turned off, has no address, or turned the email off in
// their profile, is left out.
func (s *Service) tellStaff(ctx context.Context, tx *gorm.DB, inv models.Invoice, c models.Customer,
	last models.PaymentTry, sub, contact string,
) error {
	if s.receipts.Outbox == nil {
		return nil
	}
	var staff []models.Staff
	if err := tx.WithContext(ctx).Where("role IN ? AND disabled = ? AND email <> ? AND autopay_notices_off = ?",
		[]string{models.RoleAdmin, models.RoleBilling}, false, "", false).Order("id").Find(&staff).Error; err != nil {
		return fmt.Errorf("find the staff to tell: %w", err)
	}
	tried, err := s.triedDays(ctx, tx, inv.ID)
	if err != nil {
		return err
	}
	number, first := numberOf(inv), s.settings.Current().General.Language
	for _, a := range staff {
		loc := a.Locale(first)
		if err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateAutopayStopped, Language: loc.Language(),
			To: mail.Address{Name: a.Name, Address: a.Email}, StaffID: &a.ID, CustomerID: &c.ID,
			Params: map[string]any{
				"customer": c.Name, "number": number, "amount": loc.Money(inv.Payable(), inv.Currency),
				"reason": reasonOf(loc, last), "tried": monthDays(loc, tried), "method": s.methodWords(loc.Language(), last),
				"paypal":        last.Method == models.MethodPayPal,
				"uncollectible": inv.AutopayState == models.AutopayUncollectible, "subscription": sub, "contact": contact,
				"link": s.charging.AdminPage + "/invoices/" + number,
			},
			Document:  &mailer.Document{Kind: models.LinkInvoice, ID: inv.ID},
			DedupeKey: fmt.Sprintf("autopay_stopped:%d:%d", inv.ID, a.ID),
		}); err != nil {
			return err
		}
	}
	return nil
}

// AskForCard emails the account owner of the customer whose invoice is
// numbered number, as by, a member of staff, asked, for another card or bank
// account for autopay: what autopay could not charge, why in the bank's
// words, and when it tries again, with their payment methods to choose
// another at. The trail says so, about the invoice. Only an invoice autopay
// was declined at is asked about: one it is retrying, or gave up on; and
// only while Settings › Customer portal lets customers save a method.
//
// When the bank, or PayPal, wanted the customer to approve the payment
// (approve), the card is as good as it was, and autopay tries the invoice no
// more, so another would not pay it: the email asks them instead to pay the
// invoice now, by a link of its own, approving the payment as they do, and
// says why in BillCycle's words. That needs no method saved.
func (s *Service) AskForCard(ctx context.Context, by audit.Actor, number string) error {
	inv, err := s.openInvoice(ctx, number)
	if err != nil {
		return err
	}
	number = numberOf(inv)
	if s.receipts.Outbox == nil {
		return fmt.Errorf("ask for another card for %s: the service has no outbox", number)
	}
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var locked models.Invoice
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&locked, inv.ID).Error; err != nil {
			return fmt.Errorf("lock invoice %s: %w", number, err)
		}
		declinedAt := locked.AutopayState == models.AutopayRetrying || locked.AutopayState == models.AutopayKeptDue ||
			locked.AutopayState == models.AutopayUncollectible
		if locked.Status != models.InvoiceDue || !declinedAt {
			return apierr.Conflict("Autopay was not declined at %s, so there is no card to ask for.", number)
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, locked.CustomerID).Error; err != nil {
			return fmt.Errorf("find the customer of %s: %w", number, err)
		}
		last, err := lastTry(ctx, tx, locked.ID)
		if err != nil {
			return err
		}
		approve := last.FailureCode == provider.CodeAuthenticationRequired
		if !approve && !s.settings.Current().Portal.Allows(settings.SwitchSaveMethods) {
			return savingOff(c)
		}
		next, loc := "", c.Locale()
		if day, ok := locked.NextAutopayTry(s.settings.Current().Autopay.Retries()); ok {
			next = loc.LongDay(day)
		}
		params := map[string]any{
			"customer": c.Name, "first": utils.FirstName(c.Contact), "method": s.methodWords(c.Language, last),
			"bank": last.Method == models.MethodBankAccount, "paypal": last.Method == models.MethodPayPal,
			"number": number,
			"amount": loc.Money(locked.Payable(), locked.Currency), "reason": reasonOf(loc, last),
			"approve": approve, "next": next, "by": by.Name, "methods": s.methodsPage,
		}
		if approve {
			l, err := s.receipts.Links.Make(ctx, tx, models.LinkInvoice, locked.ID, c.Email, c.Contact)
			if err != nil {
				return err
			}
			params["link"] = s.receipts.Links.URL(l)
		}
		if err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateAutopayNewCard, Language: c.Language,
			To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID,
			Document: &mailer.Document{Kind: models.LinkInvoice, ID: locked.ID}, Params: params,
		}); err != nil {
			return err
		}
		details := triedDetails(locked, c, last)
		details["to"] = c.Email
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionAutopayAsked, About: audit.Invoice(locked.ID, c.ID), Details: details,
		})
	})
}

// tellBefore queues the emails before a charge that go on the day through,
// when Settings › Autopay sends them: to the account owner of each
// customer autopay will charge on the day the setting's days after, for each
// invoice waiting for that day and each run to come that issues an invoice
// autopay charges then (ComingCharges). Each goes once, however many passes
// ask (its dedupe key, the subscription's run, which the invoice and the run
// to come share), and each on its own, so that one that meets trouble stops
// no other; the first trouble is reported. It reports how many it gave the
// outbox.
func (s *Service) tellBefore(ctx context.Context, through time.Time) (int, error) {
	ap := s.settings.Current().Autopay
	if !ap.EmailBefore || s.receipts.Outbox == nil {
		return 0, nil
	}
	on := through.AddDate(0, 0, ap.EmailBeforeDays).Format(time.DateOnly)
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Invoice{}).
		Where("status = ? AND autopay_state = ? AND autopay_on = ?", models.InvoiceDue, models.AutopayWaiting, on).
		Order("id").Pluck("id", &ids).Error; err != nil {
		return 0, fmt.Errorf("find the invoices autopay charges on %s: %w", on, err)
	}
	told := 0
	var trouble error
	tell := func(what string, err error, ok bool) {
		switch {
		case err != nil:
			s.log.Error("could not email before an autopay charge", "for", what, "error", err)
			if trouble == nil {
				trouble = fmt.Errorf("email before charging %s: %w", what, err)
			}
		case ok:
			told++
		}
	}
	for _, id := range ids {
		ok, err := s.tellInvoice(ctx, id, on)
		tell(fmt.Sprintf("invoice %d", id), err, ok)
	}
	if s.charging.Coming == nil {
		return told, trouble
	}
	runs, err := s.charging.Coming.AutopayComing(ctx, on)
	if err != nil {
		tell("the runs to come", err, false)
		return told, trouble
	}
	for _, r := range runs {
		ok, err := s.tellRun(ctx, r, on)
		tell(fmt.Sprintf("subscription %d's run on %s", r.SubscriptionID, r.RunOn), err, ok)
	}
	return told, trouble
}

// tellInvoice queues the email before autopay charges the invoice with id on
// the day on, when it still waits for that day and autopay still charges it,
// and reports whether it did.
func (s *Service) tellInvoice(ctx context.Context, id uint64, on string) (bool, error) {
	told := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var inv models.Invoice
		if err := tx.WithContext(ctx).Take(&inv, id).Error; err != nil {
			return fmt.Errorf("find invoice %d: %w", id, err)
		}
		if inv.Status != models.InvoiceDue || inv.AutopayState != models.AutopayWaiting || inv.AutopayOn != on {
			return nil
		}
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, inv.CustomerID).Error; err != nil {
			return fmt.Errorf("find the customer of invoice %d: %w", id, err)
		}
		m, why, err := s.autopayMethod(ctx, tx, c, inv)
		if err != nil || why != nil {
			return err
		}
		params := s.beforeParams(c, m, inv.Payable(), inv.Currency, on)
		params["number"], params["title"], params["month"] = numberOf(inv), "", ""
		l, err := s.receipts.Links.Make(ctx, tx, models.LinkInvoice, inv.ID, c.Email, c.Contact)
		if err != nil {
			return err
		}
		params["link"] = s.receipts.Links.URL(l)
		told = true
		return s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateAutopayBefore, Language: c.Language,
			To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID, Params: params,
			Document: &mailer.Document{Kind: models.LinkInvoice, ID: inv.ID}, DedupeKey: beforeKey(inv),
		})
	})
	return told, err
}

// beforeKey is the dedupe key of the email before autopay charges inv: its
// subscription's run, which the email for the run to come shares, so that
// one sent before the run was made is not sent again for its invoice.
func beforeKey(inv models.Invoice) string {
	if inv.SubscriptionID != nil && inv.RunOn != nil {
		return fmt.Sprintf("autopay_before:%d:%s", *inv.SubscriptionID, *inv.RunOn)
	}
	return fmt.Sprintf("autopay_before:invoice:%d", inv.ID)
}

// tellRun queues the email before autopay charges, on the day on, the
// invoice the run to come r will issue, while its customer's autopay still
// charges it, and reports whether it did. The run has no invoice yet, so the
// email names the subscription and the month instead, and opens nothing.
func (s *Service) tellRun(ctx context.Context, r ComingCharge, on string) (bool, error) {
	told := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var c models.Customer
		if err := tx.WithContext(ctx).Take(&c, r.CustomerID).Error; err != nil {
			return fmt.Errorf("find customer %d: %w", r.CustomerID, err)
		}
		m, why, err := s.autopayMethod(ctx, tx, c, models.Invoice{SubscriptionID: &r.SubscriptionID})
		if err != nil || why != nil {
			return err
		}
		params := s.beforeParams(c, m, r.Amount, r.Currency, on)
		params["number"], params["title"], params["month"] = "", r.Name, r.Month
		told = true
		return s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateAutopayBefore, Language: c.Language,
			To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID, Params: params,
			DedupeKey: fmt.Sprintf("autopay_before:%d:%s", r.SubscriptionID, r.RunOn),
		})
	})
	return told, err
}

// beforeParams are what the email before a charge of amount, in currency,
// to c's m on the day on says of it, with the fee m adds, a card's or
// PayPal's, as the try will carry it (newAutopayTry): none while c's fees
// are waived.
func (s *Service) beforeParams(c models.Customer, m models.PaymentMethod, amount int64, currency, on string,
) map[string]any {
	pay := s.paymentsFor(c)
	fee := FeeFor(pay, m.Kind, amount)
	rate, fixed := FeeTermsFor(pay, m.Kind)
	loc := c.Locale()
	params := map[string]any{
		"customer": c.Name, "first": utils.FirstName(c.Contact), "method": s.methodNamed(c.Language, m),
		"paypal": m.Kind == models.MethodPayPal,
		"amount": loc.Money(amount+fee, currency), "invoice_amount": loc.Money(amount, currency), "fee": "",
		"fee_terms": "", "on": loc.LongDay(on), "on_short": loc.MonthDay(on), "methods": s.methodsPage,
	}
	if fee > 0 {
		params["fee"], params["fee_terms"] = loc.Money(fee, currency), feeTerms(loc, rate, fixed, currency)
	}
	return params
}
