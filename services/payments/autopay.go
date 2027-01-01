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
	"encoding/json"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/documents"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The actions autopay is logged under, each about its customer: turned on,
// moved to another saved method, its charge day changed, each with the
// agreement that says so; turned off; and paused, waiting for another method
// once the one it charged is gone or its last try at an invoice was declined.
const (
	ActionAutopayOn     = "payments.autopay_on"
	ActionAutopayMoved  = "payments.autopay_moved"
	ActionAutopayDay    = "payments.autopay_day"
	ActionAutopayOff    = "payments.autopay_off"
	ActionAutopayPaused = "payments.autopay_paused"
)

// The kinds of method the words a customer agrees to can name while it is
// being saved: a card, a bank account or a PayPal account (models.MethodCard,
// models.MethodBankAccount, models.MethodPayPal), or any of them autopay may
// charge, before they have chosen which.
const methodEither = "either"

// AutopayChoice is what a customer agrees to when they turn autopay on, move
// it to another method or change the day it charges: the day they chose, and
// the words they were shown, which are kept, word for word, as their
// agreement.
type AutopayChoice struct {
	// ChargeOn is models.ChargeOnIssued or models.ChargeOnDue. While
	// Settings › Autopay fixes the day for everyone, that day is agreed to,
	// and this is not asked.
	ChargeOn string
	// Words are the words the page showed (Autopay.Words), which must still
	// be the business's.
	Words string
	// From is the address they agreed from, which the agreement keeps.
	From string
}

// Autopay is a customer's autopay, as the portal shows it.
type Autopay struct {
	// Status is one of the models' Autopay states, as autopay stands now
	// (models.Customer.AutopayStatus).
	Status string
	// Method is the saved card, bank account or PayPal account it charges,
	// nil while it is off or paused.
	Method *models.PaymentMethod
	// ChargeOn is the day it charges each invoice: the day Settings ›
	// Autopay fixes for everyone, when it does (Fixed), and the customer's
	// own choice otherwise.
	ChargeOn string
	Fixed    bool
	// Agreement is the agreement in force, nil while autopay is off or
	// paused.
	Agreement *models.AutopayAgreement
	// Methods are the saved methods it may charge, the newest first: the
	// cards, the bank accounts while Settings lets it charge them, and the
	// PayPal account while Settings lets customers save one.
	Methods []models.PaymentMethod
	// Offer is what a new method is saved for it with: the card provider and
	// its field, the customer's currency, the card fee and PayPal's, and the
	// ways one can be saved for autopay now, which leave out bank accounts
	// while it may not charge them, and PayPal while no PayPal account can
	// be saved.
	Offer *ToPay
	// Words are what the customer agrees to, by the method they choose (a
	// saved method by its ID, or one being saved by its kind: card,
	// bank_account, paypal, or either) and the day: both days while the
	// customer chooses, and the fixed one alone while Settings fixes it.
	Words map[string]map[string]string
	// EmailBefore, Retries and EmailFailed are how autopay works now, as
	// Settings › Autopay & retries has it and the portal tells the customer:
	// how many days before each charge they are emailed, 0 while nobody is;
	// the days after a declined first try that it is tried again, none for
	// one try; and whether they are emailed when a try is declined.
	EmailBefore int
	Retries     []int
	EmailFailed bool
	// GaveUp and LeftOut are why it waits while it is paused, which the
	// portal and staff's pages of the customer say. GaveUp is the number of
	// the invoice whose last try was declined, when that paused it. LeftOut
	// is what keeps autopay from the method they chose, when that pauses it,
	// though the method stays saved: its kind, models.MethodBankAccount or
	// models.MethodPayPal, which Settings leaves out; or LeftOutCurrency.
	// Both are "" when the method it charged was taken away, and while
	// autopay is on or off.
	GaveUp  string
	LeftOut string
}

// LeftOutCurrency is Autopay.LeftOut while the method a customer chose can't
// pay the currency they are billed in now, whatever Settings lets autopay
// charge.
const LeftOutCurrency = "currency"

// AutopayOf is customer c's autopay, as the portal shows it.
func (s *Service) AutopayOf(ctx context.Context, c models.Customer) (*Autopay, error) {
	if err := s.db.WithContext(ctx).Take(&c, c.ID).Error; err != nil {
		return nil, fmt.Errorf("read customer %d: %w", c.ID, err)
	}
	saved, err := s.Methods(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	charged, err := s.chargedNow(ctx, s.db, c)
	if err != nil {
		return nil, err
	}
	now := charged[c.ID]
	day, fixed := s.chargeDay(c)
	set := s.settings.Current().Autopay
	out := &Autopay{
		Status: c.AutopayStatus(now.method != nil), Method: now.method,
		ChargeOn: day, Fixed: fixed, Methods: []models.PaymentMethod{},
		Offer: s.savable(c, s.currencyOf(c)), Words: map[string]map[string]string{},
		Retries: append([]int{}, set.Retries()...), EmailFailed: set.EmailFailed,
	}
	if set.EmailBefore {
		out.EmailBefore = set.EmailBeforeDays
	}
	switch {
	case now.leftOut != nil:
		out.LeftOut = s.leftOutBy(c, *now.leftOut)
	case c.Autopay == models.AutopayPaused:
		if out.GaveUp, err = s.gaveUpAt(ctx, c.ID); err != nil {
			return nil, err
		}
	}
	for _, m := range saved {
		if s.autopayCharges(c, m.Kind) {
			out.Methods = append(out.Methods, m)
		}
	}
	kinds := []string{}
	for _, k := range out.Offer.Methods {
		if s.autopayCharges(c, k) {
			kinds = append(kinds, k)
		}
	}
	out.Offer.Methods = kinds
	days := []string{models.ChargeOnIssued, models.ChargeOnDue}
	if fixed {
		days = []string{day}
	}
	words := func(key string, m *models.PaymentMethod, kind string) {
		out.Words[key] = map[string]string{}
		for _, d := range days {
			out.Words[key][d] = s.agreementWords(c, m, kind, d)
		}
	}
	for i, m := range out.Methods {
		words(strconv.FormatUint(m.ID, 10), &out.Methods[i], "")
	}
	for _, kind := range []string{models.MethodCard, models.MethodBankAccount, models.MethodPayPal, methodEither} {
		words(kind, nil, kind)
	}
	if out.Status == models.AutopayOn {
		var a models.AutopayAgreement
		err := s.db.WithContext(ctx).Where("customer_id = ? AND ended_at IS NULL", c.ID).Order("id DESC").
			Limit(1).Find(&a).Error
		if err != nil {
			return nil, fmt.Errorf("read customer %d's autopay agreement: %w", c.ID, err)
		}
		if a.ID != 0 {
			out.Agreement = &a
		}
	}
	return out, nil
}

// gaveUpAt is the number of the invoice whose last try was declined, when
// that is what paused the autopay of the customer with id, and "" when its
// method's going did. Nothing but the trail keeps why: a pause clears the
// method either way, and the card that was declined stays saved. The latest
// pause is the one autopay waits in, as it is on again between any two.
func (s *Service) gaveUpAt(ctx context.Context, id uint64) (string, error) {
	var last models.Activity
	if err := s.db.WithContext(ctx).Select("id", "details").
		Where("customer_id = ? AND action = ?", id, ActionAutopayPaused).Order("id DESC").Limit(1).
		Find(&last).Error; err != nil {
		return "", fmt.Errorf("read why customer %d's autopay is paused: %w", id, err)
	}
	if invoice, declined := declinedAt(last.Details); declined {
		return invoice, nil
	}
	return "", nil
}

// declinedAt reads the details a pause was logged with: the number of the
// invoice whose last try was declined, and whether a decline is what paused
// it. Details that are not what pausing writes, or none at all, say nothing
// of a decline, and the pages say the method is gone.
func declinedAt(details string) (string, bool) {
	var said struct {
		Declined bool   `json:"declined"`
		Invoice  string `json:"invoice"`
	}
	if json.Unmarshal([]byte(details), &said) != nil || !said.Declined {
		return "", false
	}
	return said.Invoice, true
}

// chargeDay is the day autopay charges customer c's invoices, and whether it
// is Settings › Autopay's, fixed for everyone, rather than c's own choice.
func (s *Service) chargeDay(c models.Customer) (string, bool) {
	return c.AutopayDay(s.settings.Current().Autopay.ChargeOn)
}

// autopayCharges reports whether autopay may charge a method of kind for
// customer c: a card; a bank account while Settings › Autopay lets it and
// the bank account can pay what c owes, in US dollars; and a PayPal account
// while PayPal takes payments, Settings › Payments offers it for what c owes
// and lets customers save one. Turning saving off stops autopay charging
// the accounts saved, which stay listed, to pay with by hand. A customer
// whose autopay charges a method of a kind it may no longer is paused until
// it may again, or they choose another (chargedNow).
func (s *Service) autopayCharges(c models.Customer, kind string) bool {
	cur := s.settings.Current()
	switch kind {
	case models.MethodCard:
		return true
	case models.MethodBankAccount:
		return cur.Autopay.BankAccounts && s.currencyOf(c) == models.BankCurrency
	case models.MethodPayPal:
		return ready(s.paypal) && cur.Payments.PayPalSaving &&
			offered(cur.Payments, models.MethodPayPal, s.currencyOf(c))
	}
	return false
}

// onlyCharges is the refusal of a method autopay may not charge for customer
// c, naming those it may (autopayCharges).
func (s *Service) onlyCharges(c models.Customer) error {
	banks, pal := s.autopayCharges(c, models.MethodBankAccount), s.autopayCharges(c, models.MethodPayPal)
	switch {
	case banks && pal:
		return invalid("method", "Autopay charges only a card, a bank account or a PayPal account.")
	case banks:
		return invalid("method", "Autopay charges only a card or a bank account.")
	case pal:
		return invalid("method", "Autopay charges only a card or a PayPal account.")
	}
	return invalid("method", "Autopay charges only a card.")
}

// agreementWords are what customer c agrees to for autopay to charge m, or a
// method of kind being saved, on day: the business's own words, when
// Settings › Autopay has them, as written; BillCycle's otherwise, in c's
// language, naming the method, the day and the fee of each way it may be
// paid, as c pays it (paymentsFor), which is none for a customer whose fees
// are waived. The words for a method not chosen yet name a PayPal account,
// and PayPal's fee, only while one can be saved.
func (s *Service) agreementWords(c models.Customer, m *models.PaymentMethod, kind, day string) string {
	cur := s.settings.Current()
	if own := strings.TrimSpace(cur.Autopay.Agreement); own != "" {
		return own
	}
	pay := s.paymentsFor(c)
	rate, fixed := FeeTerms(pay)
	palRate, palFixed := FeeTermsFor(pay, models.MethodPayPal)
	banks := s.autopayCharges(c, models.MethodBankAccount)
	pal := s.canSavePayPal(s.currencyOf(c))
	if kind == methodEither && !banks && !pal {
		// With only a card to choose, the words name a card.
		kind = models.MethodCard
	}
	return s.receipts.Documents.Agreement(c.Locale(), documents.AgreementTerms{
		Business: cur.General.BusinessName, Method: m, Kind: kind, ChargeOn: day, FeeRate: rate, FeeFixed: fixed,
		PayPalRate: palRate, PayPalFixed: palFixed, Currency: s.currencyOf(c), Banks: banks, PayPal: pal,
	})
}

// AutopayCounts are how many customers on the lists autopay charges now, as
// Settings says beside what would change it: on the issue date of their
// invoices and on the due date (Issued, Due), the day each chose or the one
// Settings › Autopay fixes for everyone; and how many of them pay with a
// bank account and with a PayPal account (Banks, PayPal), whose autopay
// waits for another method once Settings keeps it from theirs.
type AutopayCounts struct {
	Issued, Due   int64
	Banks, PayPal int64
}

// AutopayCounts counts the customers on the lists autopay charges now. One
// whose autopay is paused is counted nowhere, as it charges them on no day,
// and nothing, until they choose another method, whether that is stored or
// Settings keeps autopay from the method they chose (AutopayMethods).
func (s *Service) AutopayCounts(ctx context.Context) (AutopayCounts, error) {
	var rows []struct {
		Chosen   string
		Currency string
		Kind     string
		N        int64
	}
	if err := s.db.WithContext(ctx).Model(&models.Customer{}).
		Select("customers.autopay_charge_on AS chosen, customers.currency AS currency, payment_methods.kind AS kind, "+
			"COUNT(*) AS n").
		Joins("JOIN payment_methods ON payment_methods.id = customers.autopay_method_id AND "+
			"payment_methods.customer_id = customers.id").
		Where("customers.autopay = ? AND customers.archived_at IS NULL", models.AutopayOn).
		Group("customers.autopay_charge_on, customers.currency, payment_methods.kind").Scan(&rows).Error; err != nil {
		return AutopayCounts{}, fmt.Errorf("count the customers autopay charges: %w", err)
	}
	fixed := s.settings.Current().Autopay.ChargeOn
	var out AutopayCounts
	for _, r := range rows {
		c := models.Customer{Currency: r.Currency, AutopayChargeOn: r.Chosen}
		if !s.autopayCharges(c, r.Kind) {
			continue
		}
		if day, _ := c.AutopayDay(fixed); day == models.ChargeOnDue {
			out.Due += r.N
		} else {
			out.Issued += r.N
		}
		switch r.Kind {
		case models.MethodBankAccount:
			out.Banks += r.N
		case models.MethodPayPal:
			out.PayPal += r.N
		}
	}
	return out, nil
}

// SavesPayPal reports whether a customer billed in currency can save a
// PayPal account now, for autopay to charge, which the words BillCycle has
// them agree to name while they can.
func (s *Service) SavesPayPal(currency string) bool { return s.canSavePayPal(currency) }

// TurnOnAutopay turns autopay on for customer c with their saved card, bank
// account or PayPal account with id, as by, their contact in the portal, agreed to in in; or
// moves it there from another method, or changes the day it charges, each a
// new agreement in the place of the one in force. Nothing is charged.
func (s *Service) TurnOnAutopay(ctx context.Context, by audit.Actor, c models.Customer, id uint64,
	in AutopayChoice,
) (*Autopay, error) {
	m, err := s.Method(ctx, c.ID, id)
	if err != nil {
		return nil, err
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return s.agree(ctx, tx, by, c.ID, m, "", in, s.now(), models.AgreedInPortal)
	})
	if err != nil {
		return nil, err
	}
	return s.AutopayOf(ctx, c)
}

// agree records, through tx, customer customerID's agreement that autopay
// charges m on the day in chose, in the words in says they were shown,
// given how (models.AgreedInPortal, or AgreedByCode with by the member of
// staff they read the code to); ends the agreement it takes the place of;
// and turns autopay on with m. A method being saved (kind, its kind, rather
// than "") may have been shown the words for either kind, the customer not
// having chosen which when they read them.
//
// The words must be the business's for m and the day as they are now: words
// that have changed since the page showed them are refused with the words as
// they are now (apierr.WordsChanged), so that the customer agrees to what is
// kept. The same agreement given twice, the browser sending it again, is
// kept once.
func (s *Service) agree(ctx context.Context, tx *gorm.DB, by audit.Actor, customerID uint64,
	m models.PaymentMethod, kind string, in AutopayChoice, now time.Time, how string,
) error {
	var c models.Customer
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&c, customerID).Error; err != nil {
		return fmt.Errorf("lock customer %d: %w", customerID, err)
	}
	if !s.autopayCharges(c, m.Kind) {
		return s.onlyCharges(c)
	}
	day, fixed := s.chargeDay(c)
	if !fixed {
		day = strings.TrimSpace(in.ChargeOn)
		if day != models.ChargeOnIssued && day != models.ChargeOnDue {
			return invalid("charge_on", "Choose when autopay charges.")
		}
	}
	words := s.agreementWords(c, &m, "", day)
	shown := tidyWords(in.Words)
	if shown != words && (kind == "" || (shown != s.agreementWords(c, nil, kind, day) &&
		shown != s.agreementWords(c, nil, methodEither, day))) {
		if kind != "" {
			words = s.agreementWords(c, nil, kind, day)
		}
		return apierr.WordsChanged("What you agree to has changed. Read it again before you turn autopay on.").
			WithDetails(map[string]any{"words": words})
	}
	var was models.AutopayAgreement
	if err := tx.WithContext(ctx).Where("customer_id = ? AND ended_at IS NULL", c.ID).Order("id DESC").Limit(1).
		Find(&was).Error; err != nil {
		return fmt.Errorf("read customer %d's autopay agreement: %w", c.ID, err)
	}
	charged, err := s.AutopayMethodsIn(ctx, tx, c)
	if err != nil {
		return err
	}
	// Autopay that charges nothing now is turned on, whether it was off or
	// paused, as the customer is told it was; one that does is moved, or has
	// its day changed.
	from, on := charged[c.ID]
	if on && was.ID != 0 && was.MethodID == m.ID && was.ChargeOn == day && was.Words == shown {
		return nil
	}
	action := ActionAutopayOn
	switch {
	case !on:
	case from.ID != m.ID:
		action = ActionAutopayMoved
	default:
		action = ActionAutopayDay
	}
	if was.ID != 0 {
		if err := s.endAgreement(ctx, tx, was.ID, by.Name, now); err != nil {
			return err
		}
	}
	method := s.receipts.Documents.Method(c.Language, models.Payment{
		Method: m.Kind, CardBrand: m.CardBrand, BankName: m.BankName, Last4: m.Last4,
	})
	a := models.AutopayAgreement{
		CustomerID: c.ID, MethodID: m.ID, Method: utils.Truncate(method, 128), ChargeOn: day, Words: shown,
		How: how, AgreedBy: utils.Truncate(by.Name, 255), From: utils.Truncate(in.From, 64),
		AgreedAt: now,
	}
	if err := tx.WithContext(ctx).Create(&a).Error; err != nil {
		return fmt.Errorf("keep customer %d's autopay agreement: %w", c.ID, err)
	}
	updates := map[string]any{"autopay": models.AutopayOn, "autopay_method_id": m.ID}
	if !fixed {
		updates["autopay_charge_on"] = day
	}
	if err := tx.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", c.ID).Updates(updates).Error; err != nil {
		return fmt.Errorf("turn autopay on for customer %d: %w", c.ID, err)
	}
	// Autopay turned on from off pays each of the customer's subscriptions,
	// as the words they agreed to say it does. Autopay coming back from a
	// pause, with the method they chose in place of the one that went, pays
	// those it paid before, which leaves off any staff took off it.
	if !c.AutopayCharges() {
		if err := chargeSubscriptions(ctx, tx, c.ID, true); err != nil {
			return err
		}
	}
	details := methodDetails(m)
	details["charge_on"], details["agreement"] = day, a.ID
	staff := ""
	if how == models.AgreedByCode {
		// Activity says who read the code back: the contact it was
		// emailed to. The email names who they read it to.
		details["how"], details["read_by"], staff = how, contactOf(c), by.Name
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: action, About: audit.Customer(c.ID), Details: details,
	}); err != nil {
		return err
	}
	return s.tellAutopay(ctx, tx, c, action, method, day, shown, how, staff)
}

// contactOf is who at customer c reads their emails, by name: their
// contact, or the customer's name when they name none.
func contactOf(c models.Customer) string {
	if strings.TrimSpace(c.Contact) != "" {
		return c.Contact
	}
	return c.Name
}

// chargeSubscriptions turns Charge by itself on, through tx, for each of
// customer customerID's subscriptions that has not ended when on is true, or
// off for every one when it is false. An ended one makes no more invoices,
// so it is left as it ended. Nothing else of a subscription changes: it is
// not an edit of it, so it keeps the time it was last changed, which
// UpdateColumn leaves as it is.
func chargeSubscriptions(ctx context.Context, tx *gorm.DB, customerID uint64, on bool) error {
	q := tx.WithContext(ctx).Model(&models.Subscription{}).Where("customer_id = ?", customerID)
	if on {
		q = q.Where("status <> ?", models.SubscriptionEnded)
	}
	if err := q.UpdateColumn("charge_itself", on).Error; err != nil {
		return fmt.Errorf("charge customer %d's subscriptions by autopay: %w", customerID, err)
	}
	return nil
}

// tidyWords are words as the page sent them, with Windows' line ends made
// plain and the space around them trimmed, as Settings keeps its own.
func tidyWords(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

// endAgreement ends the agreement with id through tx, as by ended it.
func (s *Service) endAgreement(ctx context.Context, tx *gorm.DB, id uint64, by string, now time.Time) error {
	err := tx.WithContext(ctx).Model(&models.AutopayAgreement{}).Where("id = ? AND ended_at IS NULL", id).
		Updates(map[string]any{"ended_at": now, "ended_by": utils.Truncate(by, 255)}).Error
	if err != nil {
		return fmt.Errorf("end autopay agreement %d: %w", id, err)
	}
	return nil
}

// tellAutopay queues, through tx, the email that tells customer c's contact
// autopay is on, or now charges another method or on another day (action),
// with the words they agreed to: the copy of their agreement they keep. It
// goes to the contact alone, who agreed, as the portal's Emails says. how is
// how they agreed, and staff, with a support code, who they read it to.
func (s *Service) tellAutopay(ctx context.Context, tx *gorm.DB, c models.Customer, action, method, day,
	words, how, staff string,
) error {
	if s.receipts.Outbox == nil {
		return nil
	}
	return s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
		Template: mailer.TemplateAutopayOn, Language: c.Language,
		To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID,
		Params: map[string]any{
			"customer": c.Name, "first": utils.FirstName(c.Contact), "method": method, "when": day,
			"change": strings.TrimPrefix(action, "payments.autopay_"), "words": strings.Split(words, "\n\n"),
			"how": how, "staff": staff,
		},
	})
}

// TurnOffAutopay turns customer c's autopay off, as by turned it off: no
// invoice of theirs is charged by itself again until it is turned on, and
// those issued already wait to be paid. The method stays saved, and the
// agreement is ended. Autopay off already is nothing more to do. Nobody is
// emailed: the customer turned it off, or staff did with them.
func (s *Service) TurnOffAutopay(ctx context.Context, by audit.Actor, c models.Customer) (*Autopay, error) {
	now := s.now()
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var locked models.Customer
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&locked, c.ID).Error; err != nil {
			return fmt.Errorf("lock customer %d: %w", c.ID, err)
		}
		if locked.Autopay != models.AutopayOn && locked.Autopay != models.AutopayPaused {
			return nil
		}
		return s.stopAutopay(ctx, tx, by, locked, models.AutopayOff, ActionAutopayOff, nil, now)
	})
	if err != nil {
		return nil, err
	}
	return s.AutopayOf(ctx, c)
}

// stopAutopay puts customer c's autopay, locked through tx, in state (off,
// or paused waiting for another method), as by did, and ends the agreement in
// force, logged as action with details beside the method it charged.
func (s *Service) stopAutopay(ctx context.Context, tx *gorm.DB, by audit.Actor, c models.Customer, state,
	action string, details map[string]any, now time.Time,
) error {
	if err := tx.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", c.ID).
		Updates(map[string]any{"autopay": state, "autopay_method_id": nil}).Error; err != nil {
		return fmt.Errorf("stop autopay for customer %d: %w", c.ID, err)
	}
	// Autopay off charges none of their subscriptions, and turned on again
	// charges every one; a pause leaves each as it was, to be charged again
	// once the customer chooses another method.
	if state == models.AutopayOff {
		if err := chargeSubscriptions(ctx, tx, c.ID, false); err != nil {
			return err
		}
	}
	var open []models.AutopayAgreement
	if err := tx.WithContext(ctx).Where("customer_id = ? AND ended_at IS NULL", c.ID).Find(&open).Error; err != nil {
		return fmt.Errorf("read customer %d's autopay agreement: %w", c.ID, err)
	}
	if details == nil {
		details = map[string]any{}
	}
	for _, a := range open {
		if err := s.endAgreement(ctx, tx, a.ID, by.Name, now); err != nil {
			return err
		}
		details["method_name"], details["agreement"] = a.Method, a.ID
	}
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: action, About: audit.Customer(c.ID), Details: details,
	})
}

// autopayLosesMethod pauses, through tx, the autopay of m's customer that
// charges m, which is going: removed at the payment provider, or replaced by
// a method the customer did not choose for autopay. It waits for them to
// choose another, as by, who took m away, left it. Autopay that charges
// another method, or none, is left as it is.
func (s *Service) autopayLosesMethod(ctx context.Context, tx *gorm.DB, by audit.Actor, m models.PaymentMethod,
	now time.Time,
) error {
	var c models.Customer
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&c, m.CustomerID).Error; err != nil {
		return fmt.Errorf("lock customer %d: %w", m.CustomerID, err)
	}
	if c.Autopay != models.AutopayOn || c.AutopayMethodID == nil || *c.AutopayMethodID != m.ID {
		return nil
	}
	return s.stopAutopay(ctx, tx, by, c, models.AutopayPaused, ActionAutopayPaused, methodDetails(m), now)
}

// chargedByAutopay refuses the removal of customer c's saved method m while
// autopay charges it: the customer moves autopay first, or turns it off. One
// Settings keeps autopay from may be removed, as autopay waits for another in
// its place already, and then waits on whatever Settings says
// (autopayLosesMethod).
func (s *Service) chargedByAutopay(ctx context.Context, c models.Customer, m models.PaymentMethod) error {
	var now models.Customer
	if err := s.db.WithContext(ctx).Take(&now, c.ID).Error; err != nil {
		return fmt.Errorf("read customer %d: %w", c.ID, err)
	}
	charged, err := s.AutopayMethodsIn(ctx, s.db, now)
	if err != nil {
		return err
	}
	if charged[now.ID].ID != m.ID {
		return nil
	}
	switch m.Kind {
	case models.MethodBankAccount:
		return apierr.InUse("Autopay charges this bank account. Move autopay to another, or turn it off, first.")
	case models.MethodPayPal:
		return apierr.InUse("Autopay charges this PayPal account. Move autopay to another, or turn it off, first.")
	}
	return apierr.InUse("Autopay charges this card. Move autopay to another, or turn it off, first.")
}

// canAgree refuses, before a method of kind is saved for customer c with
// autopay to charge it (in; nil is no autopay, which needs nothing), what
// agree would refuse once it is saved: autopay while Settings › Customer
// portal does not let customers turn it on, a kind autopay may not charge, a
// day not offered, or words that are no longer the business's. The card is
// then never saved at the provider for an agreement that cannot be kept.
func (s *Service) canAgree(ctx context.Context, c models.Customer, kind string, in *AutopayChoice) error {
	if in == nil {
		return nil
	}
	if err := s.settings.Current().TurnedOff(settings.SwitchAutopay); err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Take(&c, c.ID).Error; err != nil {
		return fmt.Errorf("read customer %d: %w", c.ID, err)
	}
	if !s.autopayCharges(c, kind) {
		return s.onlyCharges(c)
	}
	day, fixed := s.chargeDay(c)
	if !fixed {
		day = strings.TrimSpace(in.ChargeOn)
		if day != models.ChargeOnIssued && day != models.ChargeOnDue {
			return invalid("charge_on", "Choose when autopay charges.")
		}
	}
	shown := tidyWords(in.Words)
	if want := s.agreementWords(c, nil, kind, day); shown != want &&
		shown != s.agreementWords(c, nil, methodEither, day) {
		return apierr.WordsChanged("What you agree to has changed. Read it again before you turn autopay on.").
			WithDetails(map[string]any{"words": want})
	}
	return nil
}
