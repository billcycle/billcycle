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
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// The actions a saved card, bank account or PayPal account is logged under,
// each about its customer: saved by the customer in the portal, and removed
// by them, by staff, or at the payment provider.
const (
	ActionMethodSaved   = "payments.method_saved"
	ActionMethodRemoved = "payments.method_removed"
)

// MethodChoice is a card, a bank account or a PayPal account a customer
// saves: what the payment provider's field made of it, and the saved one it
// takes the place of, when it replaces one.
type MethodChoice struct {
	// Method is models.MethodCard, models.MethodBankAccount or
	// models.MethodPayPal.
	Method string
	// Token is the confirmation token the provider's field made of it: the
	// card or the account itself never reaches BillCycle. A PayPal account
	// has none, as PayPal's own page takes it.
	Token string
	// Replaces is the ID of the customer's saved method this one takes the
	// place of, removed once this one is saved; 0 for none.
	Replaces uint64
	// From is the address the card came from, which a card the bank declined
	// to save counts against, as one declined when paying does
	// (tooManyDeclined).
	From string
	// Autopay is what the customer agreed to for autopay to charge it, once
	// saved, in the place of what it charged before; nil leaves autopay as
	// it is, but for one that charged the method this one replaces, which
	// waits for another (autopayLosesMethod).
	Autopay *AutopayChoice
	// Subscription is the customer's subscription whose page a PayPal
	// account is saved from, as they turn autopay on there, which PayPal's
	// page sends them back to; 0 is Payment methods. A card or a bank
	// account is saved on the page itself, and needs none.
	Subscription uint64
}

// Methods are the cards, bank accounts and PayPal accounts customer
// customerID saved, kept by the payment providers this server takes
// payments through, the newest first. Those kept by another, from before
// the server moved to this one, cannot pay through it, and are not listed.
func (s *Service) Methods(ctx context.Context, customerID uint64) ([]models.PaymentMethod, error) {
	out := []models.PaymentMethod{}
	names := s.ProviderNames()
	if len(names) == 0 {
		return out, nil
	}
	if err := s.db.WithContext(ctx).Where("customer_id = ? AND provider IN ?", customerID, names).
		Order("created_at DESC").Order("id DESC").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list the saved payment methods: %w", err)
	}
	return out, nil
}

// Method is customer customerID's saved card or bank account with id, as
// Methods lists it. Anybody else's is not found, as one that does not exist.
func (s *Service) Method(ctx context.Context, customerID, id uint64) (models.PaymentMethod, error) {
	var m models.PaymentMethod
	names := s.ProviderNames()
	if len(names) == 0 {
		return m, noSuchMethod()
	}
	err := s.db.WithContext(ctx).Where("id = ? AND customer_id = ? AND provider IN ?", id, customerID, names).
		Take(&m).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return m, noSuchMethod()
	case err != nil:
		return m, fmt.Errorf("find saved payment method %d: %w", id, err)
	}
	return m, nil
}

func noSuchMethod() error { return apierr.NotFound("There is no such card or bank account saved.") }

// SavedMethod is the saved card, bank account or PayPal account with id,
// whoever's it is, as the development dashboard names one to take off at
// its stand-in; one of a provider this server does not have is not found,
// as Method finds none.
func (s *Service) SavedMethod(ctx context.Context, id uint64) (models.PaymentMethod, error) {
	var m models.PaymentMethod
	err := s.db.WithContext(ctx).Where("id = ? AND provider IN ?", id, s.ProviderNames()).Limit(1).Find(&m).Error
	switch {
	case err != nil:
		return m, fmt.Errorf("find saved payment method %d: %w", id, err)
	case m.ID == 0:
		return m, noSuchMethod()
	}
	return m, nil
}

// Saving is what the portal's Payment methods page shows a customer.
type Saving struct {
	// Offer is what saving another takes, as paying online is offered to
	// them (ToPay), with nothing to pay: the ways Settings › Payments offers
	// in their currency, PayPal among them while a PayPal account can be
	// saved (canSavePayPal), the card provider and whether it takes them
	// now, and what a card and PayPal cost them more.
	Offer *ToPay
	// Saved are their saved cards, bank accounts and PayPal accounts, the
	// newest first, each way Settings offers or not: one no longer offered
	// is still theirs to remove.
	Saved []models.PaymentMethod
	// CardFees and PayPalFees are what they paid in card fees and in PayPal
	// fees this year (FeesThisYear), which the page sets beside the way to
	// pay none.
	CardFees   int64
	PayPalFees int64
}

// Saving is what customer c's Payment methods page shows.
func (s *Service) Saving(ctx context.Context, c models.Customer) (*Saving, error) {
	saved, err := s.Methods(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	out := &Saving{Offer: s.savable(c, s.currencyOf(c)), Saved: saved}
	// The card's fees first, then PayPal's, always in that order, so that a
	// statement that fails is always the same one.
	if out.CardFees, err = s.FeesThisYear(ctx, c, models.MethodCard); err != nil {
		return nil, err
	}
	if out.PayPalFees, err = s.FeesThisYear(ctx, c, models.MethodPayPal); err != nil {
		return nil, err
	}
	return out, nil
}

// savable is what saving a way to pay in currency offers customer c
// (offer), with PayPal among the ways, and its fee, while a PayPal account
// can be saved (canSavePayPal).
func (s *Service) savable(c models.Customer, currency string) *ToPay {
	out := s.offer(c, currency)
	if !s.canSavePayPal(currency) {
		return out
	}
	return s.withPayPal(c, out)
}

// Saves is what the contact of a customer billed in one currency, who has
// saved nothing yet, could save in the portal's Payment methods now, as the
// customer form's invitation says it before they are invited.
type Saves struct {
	// Ways are the ways they could save (addable), in onlineMethods' order.
	Ways []string
	// Autopay are those of Ways that autopay charges (autopayCharges).
	Autopay []string
}

// SavesIn is what the contact of a customer billed in currency could save
// (Saves). Whether Settings › Customer portal lets them save one at all, and
// turn autopay on, is not asked here: the pages have those switches already.
func (s *Service) SavesIn(currency string) Saves {
	c := models.Customer{Currency: currency}
	card, bank, paypal := s.addable(c, nil)
	can := map[string]bool{models.MethodCard: card, models.MethodBankAccount: bank, models.MethodPayPal: paypal}
	out := Saves{Ways: []string{}, Autopay: []string{}}
	for _, m := range onlineMethods {
		if !can[m] {
			continue
		}
		out.Ways = append(out.Ways, m)
		if s.autopayCharges(c, m) {
			out.Autopay = append(out.Autopay, m)
		}
	}
	return out
}

// SaveMethod saves the card or bank account customer c gave the payment
// provider's field, as by, their contact in the portal: kept by the provider
// with c's customer there, made the first time, and listed with what of it
// is shown. Nothing is charged. A PayPal account is saved through PayPal's
// own page instead, which the customer is sent to (savePayPal).
//
// Only a way to pay Settings › Payments offers is saved, and a bank account
// only for a customer billed in US dollars, which is all one pays. A card
// whose bank wants it approved is refused with what the browser approves it
// with (apierr.PaymentRequiresAction), and saved once it has been
// (SetupReturned). One the bank declined is refused, and counted against
// the network it came from and the customer, as a card declined when paying
// is, so that saving cannot be used to try card numbers where paying cannot.
func (s *Service) SaveMethod(ctx context.Context, by audit.Actor, c models.Customer, in MethodChoice,
) (*models.PaymentMethod, error) {
	method := strings.TrimSpace(in.Method)
	token := strings.TrimSpace(in.Token)
	if method == models.MethodPayPal {
		return nil, s.savePayPal(ctx, c, in)
	}
	saver := s.through(method)
	switch {
	case method != models.MethodCard && method != models.MethodBankAccount:
		return nil, invalid("method", "Choose a card or a bank account.")
	case token == "" && method == models.MethodCard:
		return nil, invalid("token", "Type the card's details.")
	case token == "":
		return nil, invalid("token", "Choose the bank account.")
	case !ready(saver):
		return nil, apierr.Unavailable("Cards and bank accounts can't be saved just now. Try again later.")
	}
	pay := s.settings.Current().Payments
	switch {
	case !offers(pay, method):
		return nil, invalid("method", "Choose a way to pay that is offered.")
	case !offered(pay, method, c.Currency):
		return nil, invalid("method", "A bank account can pay only invoices in US dollars.")
	}
	if err := s.tooManyDeclined(in.From, c); err != nil {
		return nil, err
	}
	if err := s.canAgree(ctx, c, method, in.Autopay); err != nil {
		return nil, err
	}
	replaced, err := s.replaced(ctx, c, in.Replaces)
	if err != nil {
		return nil, err
	}
	customer, err := s.providerCustomer(ctx, &c)
	if err != nil {
		return nil, err
	}
	setup, err := saver.SaveMethod(ctx, provider.SetupRequest{
		Reference: utils.NewToken(), Customer: customer, Method: method, ConfirmationToken: token,
		ReturnURL: s.methodsReturn(in.Replaces), CustomerReference: c.Slug,
	})
	if err != nil {
		if errors.Is(err, provider.ErrCardDetails) {
			s.countDeclined(in.From, c)
		}
		return nil, fromSaving(err)
	}
	return s.methodSaved(ctx, by, c, saver.Name(), setup, replaced, in.From, in.Autopay)
}

// SetupReturned saves the card customer c's bank was asked to approve, once
// the browser is back from approving it, as SaveMethod saves one that needed
// nothing: the card provider is asked to finish the saving, and what it says
// now is what is done. A setup's ID is no proof of whose it is, but the
// customer it was saved to is: anybody else's answers as one that does not
// exist. One saved already, the browser coming back twice, answers what it
// was saved as. What the customer agreed to for autopay before the bank's
// window opened, when they did, is agreed once it is saved, as SaveMethod
// agrees it.
//
// A PayPal account comes back with BillCycle's own reference for its saving
// in the place of a setup's ID, and is saved as payPalReturned says.
func (s *Service) SetupReturned(ctx context.Context, by audit.Actor, c models.Customer, setupID string,
	replaces uint64, autopay *AutopayChoice,
) (*models.PaymentMethod, error) {
	setupID = strings.TrimSpace(setupID)
	notFound := apierr.NotFound("There is no such card being saved.")
	if setupID == "" || len(setupID) > 255 {
		return nil, notFound
	}
	row, found, err := s.savingOf(ctx, setupID)
	switch {
	case err != nil:
		return nil, err
	case found:
		return s.payPalReturned(ctx, by, c, row, notFound)
	case !ready(s.cards):
		return nil, apierr.Unavailable("Cards and bank accounts can't be saved just now. Try again later.")
	}
	setup, err := s.cards.CompleteSetup(ctx, setupID)
	switch {
	case errors.Is(err, provider.ErrNotFound):
		return nil, notFound
	case err != nil:
		return nil, fromSaving(err)
	}
	if c.PaymentProvider != s.cards.Name() || c.ProviderCustomer == "" || setup.Customer != c.ProviderCustomer ||
		setup.CustomerReference != c.Slug {
		return nil, notFound
	}
	replaced, err := s.replaced(ctx, c, replaces)
	if err != nil {
		return nil, err
	}
	return s.methodSaved(ctx, by, c, s.cards.Name(), setup, replaced, "", autopay)
}

// replaced is customer c's saved method with id, which one being saved takes
// the place of; nil for 0, or for one removed since the page that replaces
// it was opened, when the new one is simply added.
func (s *Service) replaced(ctx context.Context, c models.Customer, id uint64) (*models.PaymentMethod, error) {
	if id == 0 {
		return nil, nil
	}
	m, err := s.Method(ctx, c.ID, id)
	if e, ok := apierr.As(err); ok && e.Code == apierr.CodeNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// methodsReturn is where a bank's own approval page sends the customer back
// to, for the few cards whose approval is a page of the bank's rather than a
// window over this one: the portal's Payment methods, told which saved
// method the card replaces, if it does, as Stripe adds which setup it was.
// "" when the service was given no such page.
func (s *Service) methodsReturn(replaces uint64) string {
	if s.methodsPage == "" || replaces == 0 {
		return s.methodsPage
	}
	return s.methodsPage + "?replacing=" + url.QueryEscape(strconv.FormatUint(replaces, 10))
}

// providerCustomer is customer c's customer at the card provider, which keeps
// their saved cards and bank accounts: made, and kept on c, the first time
// they save one, and brought up to date with c's name and email each time
// after. c's columns for it are the card provider's alone. One made at
// another provider, from before the server moved to this one, is made again
// here; so is one the provider no longer knows, its test data cleared, say.
func (s *Service) providerCustomer(ctx context.Context, c *models.Customer) (string, error) {
	name := s.cards.Name()
	who := provider.Customer{Email: c.Email, Name: c.Name, Reference: c.Slug}
	if c.PaymentProvider == name && c.ProviderCustomer != "" {
		who.ID = c.ProviderCustomer
		id, err := s.cards.SaveCustomer(ctx, who)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, provider.ErrNotFound) {
			return "", fromSaving(err)
		}
		s.log.Warn("the payment provider no longer knows the customer; a new one is made there", "customer", c.Slug)
		who.ID = ""
	}
	id, err := s.cards.SaveCustomer(ctx, who)
	if err != nil {
		return "", fromSaving(err)
	}
	id = utils.Truncate(id, 255)
	if err := s.db.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", c.ID).
		Updates(map[string]any{"payment_provider": name, "provider_customer": id}).Error; err != nil {
		return "", fmt.Errorf("keep the customer's ID at the payment provider: %w", err)
	}
	c.PaymentProvider, c.ProviderCustomer = name, id
	return id, nil
}

// methodSaved lists the card or bank account the provider called name saved
// for customer c (setup), as by saved it, in the place of replaced when it
// replaces one, or refuses it with what still stands in the way: the bank's
// approval, or its answer. A card or an account declined counts against from
// and c, as in SaveMethod.
//
// A method is listed once, however many times its setup is landed: the
// unique index on the provider's ID for it refuses it listed again, by the
// browser coming back twice or by two requests at the same moment, and the
// one listed is answered. The one replaced is taken off the provider's
// customer once the new one is listed; failing that only leaves a method
// there that BillCycle no longer lists or charges, so it is logged and no
// more.
func (s *Service) methodSaved(ctx context.Context, by audit.Actor, c models.Customer, name string,
	setup provider.Setup, replaced *models.PaymentMethod, from string, autopay *AutopayChoice,
) (*models.PaymentMethod, error) {
	switch setup.Status {
	case provider.Succeeded:
	case provider.RequiresAction:
		return nil, apierr.PaymentRequiresAction("Your bank wants you to approve this card.").
			WithDetails(map[string]any{"client_secret": setup.ClientSecret, "setup": setup.ID})
	case provider.Processing:
		return nil, apierr.Unavailable("Your bank is still checking the card. Look again in a minute.")
	default:
		s.countDeclined(from, c)
		return nil, notSaved(setup)
	}
	if setup.PaymentMethod == "" {
		return nil, fmt.Errorf("setup %s: saved, the provider says, but naming nothing saved", setup.ID)
	}
	m := models.PaymentMethod{
		CustomerID: c.ID, Provider: name, ProviderMethod: utils.Truncate(setup.PaymentMethod, 191),
		ProviderCustomer: utils.Truncate(setup.Customer, 255), Kind: models.MethodCard,
		SavedBy: utils.Truncate(by.Name, 255), CreatedAt: s.now(),
	}
	switch {
	case setup.Bank != nil:
		m.Kind, m.BankName, m.Last4 = models.MethodBankAccount, utils.Truncate(setup.Bank.Name, 100),
			utils.Truncate(setup.Bank.Last4, 4)
	case setup.Card != nil:
		m.CardBrand, m.Last4 = utils.Truncate(setup.Card.Brand, 32), utils.Truncate(setup.Card.Last4, 4)
		m.ExpMonth, m.ExpYear = setup.Card.ExpMonth, setup.Card.ExpYear
	}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return s.listMethod(ctx, tx, by, &m, replaced, autopay, true)
	})
	listed := db.IsDuplicateKey(err)
	if listed {
		var have models.PaymentMethod
		err = s.db.WithContext(ctx).Where("provider = ? AND provider_method = ?", m.Provider, m.ProviderMethod).
			Take(&have).Error
		m = have
	}
	if err != nil {
		return nil, fmt.Errorf("list the saved payment method: %w", err)
	}
	if replaced != nil && !listed {
		s.detach(ctx, *replaced)
	}
	return &m, nil
}

// listMethod lists m through tx, with its trail, puts autopay on it when the
// customer agreed to that, and takes replaced off the list. One listed
// already is refused by the unique index on the provider's ID for it, with
// nothing written (db.IsDuplicateKey).
//
// answered says that the caller answers that refusal itself, as
// methodSaved does by reading the one listed, so the log is told to expect
// it on that insert alone: anything else here refused as a duplicate, and
// the same insert on a path that does not answer it, is logged as the
// error it is.
func (s *Service) listMethod(ctx context.Context, tx *gorm.DB, by audit.Actor, m *models.PaymentMethod,
	replaced *models.PaymentMethod, autopay *AutopayChoice, answered bool,
) error {
	insert := ctx
	if answered {
		insert = db.ExpectDuplicate(ctx)
	}
	if err := tx.WithContext(insert).Create(m).Error; err != nil {
		return err
	}
	details := methodDetails(*m)
	if replaced != nil {
		details["replaces"] = methodDetails(*replaced)
	}
	if err := audit.Record(ctx, tx, m.CreatedAt, audit.Event{
		Actor: by, Action: ActionMethodSaved, About: audit.Customer(m.CustomerID), Details: details,
	}); err != nil {
		return err
	}
	if autopay != nil {
		if err := s.agree(ctx, tx, by, m.CustomerID, *m, m.Kind, *autopay, m.CreatedAt, models.AgreedInPortal); err != nil {
			return err
		}
	}
	if replaced == nil {
		return nil
	}
	return s.unlist(ctx, tx, by, *replaced, m.CreatedAt, m)
}

// RemoveMethod takes customer c's saved card, bank account or PayPal account
// with id off their list, and off their customer at the payment provider
// that keeps it,
// so that it is never charged again, as by removed it: their contact in the
// portal, or staff. The provider is asked first, as a method it still kept
// would still be chargeable there; one it no longer knows is removed all the
// same. Only a method of a provider this server has is found to remove. One
// removed already is not found, as one never saved; two removals at the same
// moment take it off once, with one entry on its trail.
//
// The customer moves autopay off the method it charges before removing it,
// as the portal tells them. Staff may remove that one too, as the drawing
// has them do for a customer: autopay then waits for the customer to choose
// another, as it does when the provider loses the method (unlist).
func (s *Service) RemoveMethod(ctx context.Context, by audit.Actor, c models.Customer, id uint64) error {
	m, err := s.Method(ctx, c.ID, id)
	if err != nil {
		return err
	}
	if by.Kind != models.ActorStaff {
		if err := s.chargedByAutopay(ctx, c, m); err != nil {
			return err
		}
	}
	if err := s.named(m.Provider).RemoveMethod(ctx, m.ProviderMethod); err != nil &&
		!errors.Is(err, provider.ErrNotFound) {
		return fromSaving(err)
	}
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return s.unlist(ctx, tx, by, m, s.now(), nil)
	})
}

// unlist takes m off its customer's list through tx, with its trail, as by
// removed it, or replaced it with replacedBy; nil is removed and no more. One
// gone already, taken off by another request since it was read, is nothing
// more to do.
func (s *Service) unlist(ctx context.Context, tx *gorm.DB, by audit.Actor, m models.PaymentMethod, now time.Time,
	replacedBy *models.PaymentMethod,
) error {
	res := tx.WithContext(ctx).Where("id = ?", m.ID).Delete(&models.PaymentMethod{})
	if res.Error != nil {
		return fmt.Errorf("take saved payment method %d off the list: %w", m.ID, res.Error)
	}
	if res.RowsAffected == 0 {
		return nil
	}
	details := methodDetails(m)
	if replacedBy != nil {
		details["replaced_by"] = methodDetails(*replacedBy)
	}
	if err := audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionMethodRemoved, About: audit.Customer(m.CustomerID), Details: details,
	}); err != nil {
		return err
	}
	return s.autopayLosesMethod(ctx, tx, by, m, now)
}

// detach takes m, replaced by another, off its customer at the provider that
// keeps it, once the new one is listed: a provider this server has, as only
// a method of one is found to replace. Failing only leaves it there, never
// listed or charged by BillCycle, so it is logged and no more.
func (s *Service) detach(ctx context.Context, m models.PaymentMethod) {
	if err := s.named(m.Provider).RemoveMethod(ctx, m.ProviderMethod); err != nil &&
		!errors.Is(err, provider.ErrNotFound) {
		s.log.Warn("could not take a replaced card or bank account off the payment provider's customer",
			"method", m.ID, "error", err)
	}
}

// methodDetails is what Activity says of a saved method: what it is and what
// of it is shown, as a payment's details say what paid it, and a PayPal
// account's address.
func methodDetails(m models.PaymentMethod) map[string]any {
	out := map[string]any{"method": m.Kind, "card": m.CardBrand, "bank": m.BankName, "last4": m.Last4}
	if m.PayerEmail != "" {
		out["email"] = m.PayerEmail
	}
	return out
}

// notSaved is the refusal of a card or a bank account the provider would not
// save, in the words it gave, as a decline when paying is said (declined),
// with the provider's code, which the page's own words go by.
func notSaved(setup provider.Setup) error {
	said := strings.TrimSpace(setup.FailureMessage)
	switch {
	case said == "" && setup.Bank != nil:
		said = "Your bank account could not be saved."
	case said == "":
		said = "Your card was declined."
	}
	return apierr.PaymentFailed("%s Nothing was saved.", said).WithDetails(map[string]any{"code": setup.FailureCode})
}

// fromSaving is what a customer is told of an error from the payment provider
// while a card, a bank account or a PayPal account is saved or removed, as
// fromProvider says
// one while paying; but a record the provider has lost is the customer's
// there, or the setup's, and is tried again.
func fromSaving(err error) error {
	switch {
	case errors.Is(err, provider.ErrNotFound):
		return apierr.Conflict("The payment provider has no record of that. Try again.").Wrap(err)
	case errors.Is(err, provider.ErrCardDetails):
		return apierr.CardDetails("Those details can't be used. Give them again.").Wrap(err)
	}
	return fromProvider(err)
}

// FeesThisYear is what customer c paid in fees this year for paying with
// kind, a card or a PayPal account, in their currency, as Payment methods
// tells them beside the way to pay none: the fees of their payments made
// with kind received this year whose money came in.
func (s *Service) FeesThisYear(ctx context.Context, c models.Customer, kind string) (int64, error) {
	year, _ := s.since(WhenThisYear)
	var fees []int64
	if err := s.db.WithContext(ctx).Model(&models.Payment{}).
		Where("customer_id = ? AND method = ? AND status IN ? AND received_on >= ? AND received_on <= ?",
			c.ID, kind, collected, year[0], year[1]).Pluck("fee", &fees).Error; err != nil {
		return 0, fmt.Errorf("add up the customer's %s fees: %w", kind, err)
	}
	var sum int64
	for _, f := range fees {
		sum += f
	}
	return sum, nil
}

// aboutMethod fills in whose saved card, bank account or PayPal account e
// names, and what of it is shown, through tx, as about does for a payment:
// so that the row of an event about a method says whose it is, which once it
// is taken off its customer nothing else could. One BillCycle does not list
// says nothing.
func (s *Service) aboutMethod(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent) error {
	if e.ProviderMethod == "" {
		return nil
	}
	var m models.PaymentMethod
	if err := tx.WithContext(ctx).Where("provider = ? AND provider_method = ?", e.Provider, e.ProviderMethod).
		Limit(1).Find(&m).Error; err != nil {
		return fmt.Errorf("find the saved payment method event %s is about: %w", e.EventID, err)
	}
	if m.ID != 0 {
		e.CustomerID = &m.CustomerID
		e.CardBrand, e.BankName, e.Last4 = m.CardBrand, m.BankName, m.Last4
		if m.PayerEmail != "" {
			e.PayerEmail = m.PayerEmail
		}
	}
	return nil
}

// listsCard reports whether the saved card e names is listed, read before e
// is applied, so that a card BillCycle does not list is never read back.
func (s *Service) listsCard(ctx context.Context, e models.PaymentEvent) (bool, error) {
	var n int64
	if err := s.db.WithContext(ctx).Model(&models.PaymentMethod{}).
		Where("provider = ? AND provider_method = ? AND kind = ?", e.Provider, e.ProviderMethod, models.MethodCard).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("look for saved card %s: %w", e.ProviderMethod, err)
	}
	return n > 0, nil
}

// applyCardChanged brings what is shown of a saved card up to date through
// tx, as its network changed it (card): a new expiry date, or the number of
// the card that replaced it. A card removed since it was read back is
// nothing to it, and the event is ignored.
func (s *Service) applyCardChanged(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent, card provider.Card,
) (string, error) {
	res := tx.WithContext(ctx).Model(&models.PaymentMethod{}).
		Where("provider = ? AND provider_method = ? AND kind = ?", e.Provider, e.ProviderMethod, models.MethodCard).
		Updates(map[string]any{
			"card_brand": utils.Truncate(card.Brand, 32), "last4": utils.Truncate(card.Last4, 4),
			"exp_month": card.ExpMonth, "exp_year": card.ExpYear,
		})
	if res.Error != nil {
		return "", fmt.Errorf("bring saved card %s up to date: %w", e.ProviderMethod, res.Error)
	}
	if res.RowsAffected == 0 {
		return models.EventIgnored, nil
	}
	e.CardBrand, e.Last4 = utils.Truncate(card.Brand, 32), utils.Truncate(card.Last4, 4)
	return models.EventProcessed, nil
}

// applyMethodRemoved takes a saved card, bank account or PayPal account the
// provider says was taken off its customer off the list too, through tx, as
// the provider removed it: somebody did, in its dashboard, or a PayPal payer
// took the business off their account. One BillCycle removed itself is gone
// already, and the event that tells of that is ignored.
//
// Autopay that charged it pauses (unlist). A PayPal account's payer took
// the business off it in PayPal's own settings, unasked, so the customer is
// emailed that autopay is paused, and why (tellRemoved); a card or bank
// account taken off at Stripe pauses autopay with no email, as Payment
// events says of Stripe's event.
func (s *Service) applyMethodRemoved(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent) (string, error) {
	var m models.PaymentMethod
	if err := tx.WithContext(ctx).Where("provider = ? AND provider_method = ?", e.Provider, e.ProviderMethod).
		Limit(1).Find(&m).Error; err != nil {
		return "", fmt.Errorf("find saved payment method %s: %w", e.ProviderMethod, err)
	}
	if m.ID == 0 {
		return models.EventIgnored, nil
	}
	var c models.Customer
	if err := tx.WithContext(ctx).Take(&c, m.CustomerID).Error; err != nil {
		return "", fmt.Errorf("find the customer of saved payment method %d: %w", m.ID, err)
	}
	pauses := m.Kind == models.MethodPayPal && c.Autopay == models.AutopayOn && c.AutopayMethodID != nil &&
		*c.AutopayMethodID == m.ID
	by := audit.Actor{Kind: models.ActorSystem, Name: providerName(m.Provider)}
	if err := s.unlist(ctx, tx, by, m, s.now(), nil); err != nil {
		return "", err
	}
	if pauses {
		if err := s.tellRemoved(ctx, tx, c, m); err != nil {
			return "", err
		}
	}
	e.CustomerID = &m.CustomerID
	e.CardBrand, e.BankName, e.Last4 = m.CardBrand, m.BankName, m.Last4
	if m.PayerEmail != "" {
		e.PayerEmail = m.PayerEmail
	}
	return models.EventProcessed, nil
}

// tellRemoved queues, through tx, the email that tells customer c's contact
// autopay is paused, as the PayPal account it charged, m, was removed in
// PayPal's own settings: the invoices autopay would have charged, which now
// wait to be paid, and where to choose another method for it.
func (s *Service) tellRemoved(ctx context.Context, tx *gorm.DB, c models.Customer, m models.PaymentMethod) error {
	if s.receipts.Outbox == nil {
		return nil
	}
	var invs []models.Invoice
	if err := tx.WithContext(ctx).Where("customer_id = ? AND status = ? AND autopay_state IN ?", c.ID,
		models.InvoiceDue, []string{models.AutopayWaiting, models.AutopayRetrying}).
		Order("due_on").Order("id").Find(&invs).Error; err != nil {
		return fmt.Errorf("find the invoices autopay would have charged: %w", err)
	}
	format := s.settings.Current().General.DateFormat
	waiting := make([]map[string]any, 0, len(invs))
	for _, inv := range invs {
		waiting = append(waiting, map[string]any{
			"number": numberOf(inv), "amount": utils.Money(inv.Payable(), inv.Currency),
			"due": utils.WriteDay(format, inv.DueOn),
		})
	}
	return s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
		Template: mailer.TemplateAutopayRemoved, Language: c.Language,
		To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID,
		Params: map[string]any{
			"customer": c.Name, "first": utils.FirstName(c.Contact), "email": m.PayerEmail, "invoices": waiting,
			"methods": s.methodsPage,
		},
		DedupeKey: fmt.Sprintf("autopay_removed:%d", m.ID),
	})
}

// applyMethodSaved confirms an account saved, as PayPal tells of one once a
// payment token is made of what its payer agreed to. BillCycle lists the
// account itself as the customer comes back, so the event is processed when
// it names one listed, filling in whose it is, and ignored otherwise, as an
// account saved by other software on the same PayPal account would be.
func (s *Service) applyMethodSaved(ctx context.Context, tx *gorm.DB, e *models.PaymentEvent) (string, error) {
	if err := s.aboutMethod(ctx, tx, e); err != nil {
		return "", err
	}
	if e.CustomerID == nil {
		return models.EventIgnored, nil
	}
	return models.EventProcessed, nil
}
