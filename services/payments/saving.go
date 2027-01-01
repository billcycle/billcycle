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
	"net/url"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// A PayPal account is saved through PayPal's own page, as a payment with
// PayPal is made: the customer agrees there that the business may charge
// the account, and PayPal sends them back to Payment methods, where it is
// listed. PayPal keeps none of BillCycle's own details with a saving, as
// Stripe keeps a customer's slug with a card being saved, so BillCycle
// writes the saving down before the customer leaves (models.MethodSetup),
// and finds it again by its own reference, which the address PayPal sends
// them back to carries. The reference finishes the saving only for the
// customer it was written down for.

// setupLapses is how long a saving is left started before the sweep calls
// it off, as PayPal would have let its setup token lapse by then. Verify:
// how long a setup token nobody agreed to stays usable at PayPal (three
// days is believed).
const setupLapses = 72 * time.Hour

// codeSaving is the failure code of a saving PayPal refused without naming
// why.
const codeSaving = "not_saved"

// canSavePayPal reports whether a customer billed in currency may save a
// PayPal account now: PayPal takes payments now, Settings › Payments offers
// it for currency and lets customers save one, and PayPal lets the business
// save accounts, as far as Settings › Payments' check has said. The
// development stand-in, which has no keys to check, always does.
func (s *Service) canSavePayPal(currency string) bool {
	cur := s.settings.Current()
	return ready(s.paypal) && offered(cur.Payments, models.MethodPayPal, currency) && cur.Payments.PayPalSaving &&
		(!cur.PayPal.Connected() || cur.PayPal.Vault)
}

// savePayPal starts saving customer c's PayPal account, as by, their contact
// in the portal, asked (SaveMethod): PayPal's own page takes the account, so
// nothing is saved here yet. The saving is written down, PayPal is asked for
// it, and the customer is refused with PayPal's page to go to
// (apierr.PaymentRequiresAction, approve_url), as a PayPal payment is, and
// the reference they come back with (setup).
//
// A customer saves one PayPal account at most: to change it, they remove it
// and add another, so a PayPal account is never replaced as a card is.
//
// What the customer agreed to for autopay to charge the account (in.Autopay)
// is checked now, as a card's is, and kept with the saving, to be agreed to
// once they are back with the account saved (payPalReturned). They come back
// to the page they left: their subscription's, when they turned autopay on
// there, or Payment methods.
func (s *Service) savePayPal(ctx context.Context, c models.Customer, in MethodChoice) error {
	pal := s.through(models.MethodPayPal)
	cur := s.settings.Current()
	currency := s.currencyOf(c)
	switch {
	case !ready(pal) || s.methodsPage == "":
		return apierr.Unavailable("PayPal accounts can't be saved just now. Try again later.")
	case !offers(cur.Payments, models.MethodPayPal):
		return invalid("method", "Choose a way to pay that is offered.")
	case !offered(cur.Payments, models.MethodPayPal, currency):
		return invalid("method", "PayPal can't pay invoices in %s.", currency)
	case !s.canSavePayPal(currency):
		return invalid("method", "PayPal accounts can't be saved here. Add a card or a bank account.")
	case in.Replaces != 0:
		return invalid("replaces", "A PayPal account isn't replaced. Remove it, then add another.")
	}
	if err := s.canAgree(ctx, c, models.MethodPayPal, in.Autopay); err != nil {
		return err
	}
	if _, err := s.payPalAccount(ctx, s.db, c, ""); err != nil {
		return err
	}
	backTo, err := s.savingBackTo(ctx, c, in.Subscription)
	if err != nil {
		return err
	}
	now := s.now()
	row := models.MethodSetup{
		CustomerID: c.ID, Provider: pal.Name(), Reference: utils.NewToken(), Kind: models.MethodPayPal,
		Status: models.SetupStarted, From: utils.Truncate(in.From, 64), BackTo: backTo, CreatedAt: now,
		UpdatedAt: now,
	}
	if a := in.Autopay; a != nil {
		row.Autopay, row.ChargeOn, row.Words = true, strings.TrimSpace(a.ChargeOn), tidyWords(a.Words)
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("write the saving down: %w", err)
	}
	back := row.BackTo + "?saving=" + url.QueryEscape(row.Reference)
	setup, err := pal.SaveMethod(ctx, provider.SetupRequest{
		Reference: row.Reference, Method: models.MethodPayPal, ReturnURL: back, CancelURL: back + "&cancelled=1",
		CustomerReference: c.Slug, Business: cur.General.BusinessName,
	})
	if err == nil && (setup.Status != provider.RequiresAction || setup.ApproveURL == "") {
		err = fmt.Errorf("setup %s: PayPal answered %q, with no page to agree on", setup.ID, setup.Status)
	}
	if err != nil {
		s.endSaving(ctx, row, models.SetupFailed)
		return fromSaving(err)
	}
	if err := s.db.WithContext(ctx).Model(&row).Updates(map[string]any{
		"provider_setup": utils.Truncate(setup.ID, 255), "updated_at": s.now(),
	}).Error; err != nil {
		return fmt.Errorf("keep PayPal's ID for the saving: %w", err)
	}
	return apierr.PaymentRequiresAction("PayPal opens, to save your PayPal account.").
		WithDetails(map[string]any{"approve_url": setup.ApproveURL, "setup": row.Reference})
}

// savingBackTo is the portal's page PayPal's sends customer c back to from
// saving their account: their subscription with id, when they began on its
// page, or Payment methods for 0, or while the service has no page of
// subscriptions. Only the address is the server's own: the browser names a
// subscription of c's, or none.
func (s *Service) savingBackTo(ctx context.Context, c models.Customer, id uint64) (string, error) {
	if id == 0 || s.subsPage == "" {
		return s.methodsPage, nil
	}
	var n int64
	if err := s.db.WithContext(ctx).Model(&models.Subscription{}).Where("id = ? AND customer_id = ?", id, c.ID).
		Count(&n).Error; err != nil {
		return "", fmt.Errorf("find the subscription the saving began on: %w", err)
	}
	if n == 0 {
		return "", apierr.NotFound("There is no such subscription.")
	}
	return s.subsPage + "/" + strconv.FormatUint(id, 10), nil
}

// payPalAccount is customer c's saved PayPal account, read through tx, or
// a refusal when they have one already that is not token, the account at
// PayPal being saved ("" for none yet): one at most is saved (savePayPal).
// It is nil when they have none.
func (s *Service) payPalAccount(ctx context.Context, tx *gorm.DB, c models.Customer, token string,
) (*models.PaymentMethod, error) {
	var have models.PaymentMethod
	if err := tx.WithContext(ctx).Where("customer_id = ? AND kind = ? AND provider IN ?", c.ID, models.MethodPayPal,
		s.ProviderNames()).Order("id").Limit(1).Find(&have).Error; err != nil {
		return nil, fmt.Errorf("find the customer's saved PayPal account: %w", err)
	}
	switch {
	case have.ID == 0:
		return nil, nil
	case token == "" || have.ProviderMethod != utils.Truncate(token, 191):
		return nil, apierr.Conflict("Your PayPal account is saved already. Remove it to save another.")
	}
	return &have, nil
}

// savingOf is the saving with BillCycle's reference ref, and whether there
// is one.
func (s *Service) savingOf(ctx context.Context, ref string) (models.MethodSetup, bool, error) {
	var row models.MethodSetup
	if err := s.db.WithContext(ctx).Where("reference = ?", ref).Limit(1).Find(&row).Error; err != nil {
		return row, false, fmt.Errorf("find the saving: %w", err)
	}
	return row, row.ID != 0, nil
}

// payPalReturned saves the PayPal account customer c agreed to on PayPal's
// page, once they are back with the saving's reference (row), as
// SetupReturned saves a card: PayPal is asked to finish the saving, and
// what it says now is what is done. Only c's own saving is found. One saved
// already, the customer coming back twice, answers the account it was saved
// as; one PayPal refused or that was called off answers so. A customer back
// without having agreed, by the browser's own button, is sent to PayPal's
// page again.
//
// The account is listed with its address, which it is shown by, and
// PayPal's customer it is saved to, with autopay on it when the customer
// agreed to that before they left, the agreement dated now, as it is kept
// from now; the saving is marked saved in the same transaction, which also
// refuses a second PayPal account, should the customer have saved another
// in another tab meanwhile, and an agreement that can no longer be kept, its
// words changed since, say. The account is then taken off PayPal, as nothing
// would ever list or charge it, and the saving called off, to be begun
// again. The customer's row is held meanwhile, so that two returns at the
// same moment list one account between them.
func (s *Service) payPalReturned(ctx context.Context, by audit.Actor, c models.Customer, row models.MethodSetup,
	notFound error,
) (*models.PaymentMethod, error) {
	if row.CustomerID != c.ID || row.Kind != models.MethodPayPal {
		return nil, notFound
	}
	switch row.Status {
	case models.SetupSaved:
		if row.MethodID == nil {
			return nil, notFound
		}
		m, err := s.Method(ctx, c.ID, *row.MethodID)
		if err != nil {
			return nil, err
		}
		return &m, nil
	case models.SetupFailed:
		return nil, payPalNotSaved(codeSaving)
	case models.SetupCanceled:
		return nil, apierr.Conflict("That saving was called off. Add your PayPal account again.")
	}
	pal := s.named(row.Provider)
	if !ready(pal) {
		return nil, apierr.Unavailable("PayPal accounts can't be saved just now. Try again later.")
	}
	setup, err := pal.CompleteSetup(ctx, row.ProviderSetup)
	switch {
	case errors.Is(err, provider.ErrNotFound):
		s.endSaving(ctx, row, models.SetupFailed)
		return nil, payPalNotSaved(codeSaving)
	case err != nil:
		return nil, fromSaving(err)
	}
	switch setup.Status {
	case provider.Succeeded:
	case provider.RequiresAction:
		return nil, apierr.PaymentRequiresAction("PayPal opens, to save your PayPal account.").
			WithDetails(map[string]any{"approve_url": setup.ApproveURL, "setup": row.Reference})
	case provider.Processing:
		return nil, apierr.Unavailable("PayPal is still saving your account. Look again in a minute.")
	default:
		s.endSaving(ctx, row, models.SetupFailed)
		return nil, payPalNotSaved(setup.FailureCode)
	}
	if setup.PaymentMethod == "" {
		return nil, fmt.Errorf("setup %s: saved, PayPal says, but naming nothing saved", setup.ID)
	}
	m := models.PaymentMethod{
		CustomerID: c.ID, Provider: row.Provider, ProviderMethod: utils.Truncate(setup.PaymentMethod, 191),
		ProviderCustomer: utils.Truncate(setup.Customer, 255), Kind: models.MethodPayPal,
		PayerEmail: utils.Truncate(setup.PayerEmail, 255), SavedBy: utils.Truncate(by.Name, 255), CreatedAt: s.now(),
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&models.Customer{}, c.ID).Error; err != nil {
			return fmt.Errorf("hold the customer: %w", err)
		}
		have, err := s.payPalAccount(ctx, tx, c, setup.PaymentMethod)
		switch {
		case err != nil:
			return err
		case have != nil:
			// Listed by the customer's first return, which did not live to
			// mark the saving saved.
			m = *have
		default:
			// The customer is held and their accounts read first, so a
			// duplicate key here is not one this answers, and is logged.
			if err := s.listMethod(ctx, tx, by, &m, nil, agreedBefore(row), false); err != nil {
				return err
			}
		}
		return tx.WithContext(ctx).Model(&models.MethodSetup{}).Where("id = ?", row.ID).Updates(map[string]any{
			"status": models.SetupSaved, "method_id": m.ID, "updated_at": s.now(),
		}).Error
	})
	if _, ok := apierr.As(err); ok {
		s.endSaving(ctx, row, models.SetupCanceled)
		if rerr := pal.RemoveMethod(ctx, setup.PaymentMethod); rerr != nil && !errors.Is(rerr, provider.ErrNotFound) {
			s.log.Warn("could not take a PayPal account not listed off PayPal", "customer", c.Slug, "error", rerr)
		}
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("list the saved PayPal account: %w", err)
	}
	return &m, nil
}

// agreedBefore is what the customer agreed to for autopay before they left
// to save an account (row), nil for none.
func agreedBefore(row models.MethodSetup) *AutopayChoice {
	if !row.Autopay {
		return nil
	}
	return &AutopayChoice{ChargeOn: row.ChargeOn, Words: row.Words, From: row.From}
}

// endSaving marks row, a saving that never got as far as an account listed,
// ended with status, unless it ended meanwhile. Failing only leaves it
// started, which the sweep calls off later, so it is logged and no more.
func (s *Service) endSaving(ctx context.Context, row models.MethodSetup, status string) {
	if err := s.db.WithContext(ctx).Model(&models.MethodSetup{}).
		Where("id = ? AND status = ?", row.ID, models.SetupStarted).
		Updates(map[string]any{"status": status, "updated_at": s.now()}).Error; err != nil {
		s.log.Warn("could not mark a saving ended", "saving", row.ID, "error", err)
	}
}

// payPalNotSaved is the refusal of a PayPal account PayPal would not save,
// with its code, which the page's own words go by.
func payPalNotSaved(code string) error {
	if code == "" {
		code = codeSaving
	}
	return apierr.PaymentFailed("PayPal didn't save your PayPal account. Nothing was saved.").
		WithDetails(map[string]any{"code": code})
}

// lapseSavings calls off the savings left started past setupLapses, whose
// customers never came back from PayPal's page, as PayPal will have let
// them lapse by then, and answers how many it called off. A customer who
// comes back for one later is told it was called off.
func (s *Service) lapseSavings(ctx context.Context) (int, error) {
	res := s.db.WithContext(ctx).Model(&models.MethodSetup{}).
		Where("status = ? AND created_at < ?", models.SetupStarted, s.now().Add(-setupLapses)).
		Updates(map[string]any{"status": models.SetupCanceled, "updated_at": s.now()})
	if res.Error != nil {
		return 0, fmt.Errorf("call off the savings left at PayPal: %w", res.Error)
	}
	return int(res.RowsAffected), nil
}
