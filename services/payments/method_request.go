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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// ActionMethodAsked is the trail's name for staff asking a customer's
// account owner, by email, to add a payment method in the portal, about the
// customer.
const ActionMethodAsked = "payments.method_asked"

// savingOff is the refusal to staff asking customer c for a payment method
// while Settings › Customer portal does not let customers save one: asking
// would send them to a page that may not.
func savingOff(c models.Customer) error {
	return apierr.Conflict("%s can't add a payment method in the portal now: Settings › Customer portal does not "+
		"let customers save one.", c.Name)
}

// AskForMethod emails the account owner of the customer whose slug is slug,
// as by, a member of staff, asked, to add a card, bank account or PayPal
// account in the portal, with their payment methods to add it at: Ask for a
// method, on the customer's Payment methods tab. Only the customer adds one,
// so asking is all staff can do. It is the ask for a new card (AskForCard)
// for a customer with no invoice autopay was declined at, so it names none,
// and the email names only the ways the customer can add now (addable). It
// answers with the address it went to, and the trail says so, about the
// customer.
//
// None is asked of a customer archived, who cannot sign in to the portal,
// of one with no address to ask at, or of one who can add nothing now: while
// Settings › Customer portal does not let customers save a method, or
// Settings › Payments offers none they can save.
func (s *Service) AskForMethod(ctx context.Context, by audit.Actor, slug string) (string, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return "", err
	}
	switch {
	case c.Archived():
		return "", apierr.Conflict("%s is archived, so their contact cannot sign in to the portal. Bring them back "+
			"first.", c.Name)
	case strings.TrimSpace(c.Email) == "":
		return "", apierr.NoOwnerAddress("%s has no email address to ask at. Add one to their details.", c.Name)
	case !s.settings.Current().Portal.Allows(settings.SwitchSaveMethods):
		return "", savingOff(c)
	case s.receipts.Outbox == nil:
		return "", fmt.Errorf("ask %s for a payment method: the service has no outbox", c.Name)
	}
	saved, err := s.Methods(ctx, c.ID)
	if err != nil {
		return "", err
	}
	card, bank, paypal := s.addable(c, saved)
	if !card && !bank && !paypal {
		return "", apierr.Conflict("%s can't add a payment method in the portal now: Settings › Payments offers "+
			"none they can save.", c.Name)
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
			Template: mailer.TemplateMethodRequest, Language: c.Language,
			To: mail.Address{Name: c.Contact, Address: c.Email}, CustomerID: &c.ID,
			Params: map[string]any{
				"customer": c.Name, "first": utils.FirstName(c.Contact), "card": card, "bank": bank, "paypal": paypal,
				"by": by.Name, "methods": s.methodsPage,
			},
		}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionMethodAsked, About: audit.Customer(c.ID), Details: map[string]any{"to": c.Email},
		})
	})
	if err != nil {
		return "", err
	}
	return c.Email, nil
}

// addable is what customer c, whose saved methods are saved, may add in the
// portal's Payment methods now, as the page offers it: a card and a bank
// account while Settings › Payments offers them in their currency and the
// card provider takes them, and a PayPal account while one can be saved and
// none is, as a customer saves one at most (savable).
func (s *Service) addable(c models.Customer, saved []models.PaymentMethod) (card, bank, paypal bool) {
	offer := s.savable(c, s.currencyOf(c))
	for _, m := range offer.Methods {
		switch m {
		case models.MethodCard:
			card = offer.Ready
		case models.MethodBankAccount:
			bank = offer.Ready
		case models.MethodPayPal:
			paypal = !slices.ContainsFunc(saved, func(m models.PaymentMethod) bool { return m.Kind == models.MethodPayPal })
		}
	}
	return card, bank, paypal
}
