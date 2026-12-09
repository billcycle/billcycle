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

package customers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/utils"
)

// What a customer's contact changes of their own company in the portal. Each
// change is the contact's, recorded as theirs with the fields it changed, as
// staff's form records its own, which is how staff are told of it. A change
// shows on invoices sent after it: those already sent keep what they said.

// Company is the portal's Company card: the company's name, its address but
// for the country, which staff set, its tax ID and its phone, and what it
// holds in the business's own fields on customers, by variable, of which
// only those the portal lets the customer change are changed
// (customfields.SetByCustomer).
type Company struct {
	Name    string
	Address Address
	TaxID   string
	Phone   string
	Fields  customfields.Entered
}

// ChangeCompany saves the Company card over the customer whose address name is
// slug, as their contact, by, saves it. Their country stays as staff set it,
// as the card has none, and nothing is written when nothing changed. A field
// of the business's that they may change and that is required of them must
// hold something, as on staff's form (customfields.MissingByCustomer); one
// they cannot change is left to staff.
//
// A name another customer has is refused without saying whose it is: a
// customer learns nothing of the business's other customers.
func (s *Service) ChangeCompany(ctx context.Context, by audit.Actor, slug string, in Company) (*models.Customer, error) {
	return s.changeOwnHolding(ctx, by, slug, func(tx *gorm.DB, c *models.Customer, now time.Time) ([]string, error) {
		name, err := text("name", in.Name, maxText, "Your company needs a name.")
		if err != nil {
			return nil, err
		}
		taxID, err := text("tax_id", in.TaxID, maxShort, "")
		if err != nil {
			return nil, err
		}
		phone, err := text("phone", in.Phone, maxShort, "")
		if err != nil {
			return nil, err
		}
		typed := in.Address
		typed.Country = c.Country
		where, err := Place(typed)
		if err != nil {
			return nil, err
		}
		c.Name, c.NameKey, c.TaxID, c.Phone = name, utils.FoldName(name), taxID, phone
		c.AddressLine1, c.AddressLine2, c.City = where.Line1, where.Line2, where.City
		c.Region, c.Postcode = where.Region, where.Postcode
		own, err := customfields.SetByCustomer(ctx, tx, c.ID, in.Fields, now)
		if err != nil {
			return nil, err
		}
		if err := customfields.MissingByCustomer(ctx, tx, *c); err != nil {
			return nil, err
		}
		return own, nil
	})
}

// PortalFields are the business's own fields on customers that the portal
// shows customer c on Company details, with what c holds in each
// (customfields.Portal).
func (s *Service) PortalFields(ctx context.Context, c models.Customer) ([]customfields.PortalField, error) {
	return customfields.Portal(ctx, s.db, c)
}

// AddRecipient adds email to the addresses the invoices of the customer whose
// address name is slug go to, as their contact, by, adds it. An address they
// go to already is refused, as is one past the most an invoice goes to.
func (s *Service) AddRecipient(ctx context.Context, by audit.Actor, slug, email string) (*models.Customer, error) {
	return s.changeOwn(ctx, by, slug, func(_ *gorm.DB, c *models.Customer) error {
		e, err := address("email", email)
		if err != nil {
			return err
		}
		switch {
		case e == "":
			return invalid("email", "Type the address to add.")
		case slices.ContainsFunc(c.SendTo, func(o string) bool { return strings.EqualFold(o, e) }):
			return invalid("email", "Your invoices go to %s already.", e)
		case len(c.SendTo) >= models.MaxSendTo:
			return invalid("email", "Invoices can go to %d addresses at most.", models.MaxSendTo)
		}
		c.SendTo = append(c.SendTo, e)
		return nil
	})
}

// RemoveRecipient takes email off the addresses the invoices of the customer
// whose address name is slug go to, as their contact, by, takes it off, and
// lets it go, unless it is one of their people's (people.LetGo). An address
// they do not go to is not found, and the last one stays, as invoices go
// somewhere.
func (s *Service) RemoveRecipient(ctx context.Context, by audit.Actor, slug, email string) (*models.Customer, error) {
	return s.changeOwn(ctx, by, slug, func(_ *gorm.DB, c *models.Customer) error {
		e := strings.TrimSpace(email)
		i := slices.IndexFunc(c.SendTo, func(o string) bool { return strings.EqualFold(o, e) })
		switch {
		case i < 0:
			return apierr.NotFound("Your invoices do not go to %s.", e)
		case len(c.SendTo) == 1:
			return apierr.Conflict("Invoices go to one address at least, so the last one stays.")
		}
		c.SendTo = slices.Delete(c.SendTo, i, i+1)
		return nil
	})
}

// ChooseInvoices puts the address of the person with personID among those
// the invoices of the customer whose address name is slug go to, or takes it
// off, as they, by, choose on Emails. Off is refused while it is the only
// one, as invoices go somewhere; asking for what is so already changes
// nothing.
func (s *Service) ChooseInvoices(ctx context.Context, by audit.Actor, slug string, personID uint64, on bool,
) (*models.Customer, *models.Member, error) {
	return s.changeMine(ctx, by, slug, personID, func(c *models.Customer, m *models.Member) (string, error) {
		i := slices.IndexFunc(c.SendTo, func(o string) bool { return strings.EqualFold(o, m.Person.Email) })
		switch {
		case on && i < 0 && len(c.SendTo) >= models.MaxSendTo:
			return "", invalid("invoices", "Invoices can go to %d addresses at most.", models.MaxSendTo)
		case on && i < 0:
			c.SendTo = append(c.SendTo, m.Person.Email)
		case !on && i >= 0 && len(c.SendTo) == 1:
			return "", apierr.Conflict("Invoices go to one address at least, so yours stays while it is the only one.")
		case !on && i >= 0:
			c.SendTo = slices.Delete(c.SendTo, i, i+1)
		}
		return "", nil
	})
}

// ChooseQuotes puts the address of the person with personID among those a
// new quote to the customer whose address name is slug goes to, or leaves it
// out, as they, by, choose on Emails: their Quotes switch, which is theirs at
// that customer (models.Customer.QuotesTo). Quotes sent already went where
// they went.
func (s *Service) ChooseQuotes(ctx context.Context, by audit.Actor, slug string, personID uint64, on bool,
) (*models.Customer, *models.Member, error) {
	return s.changeMine(ctx, by, slug, personID, func(_ *models.Customer, m *models.Member) (string, error) {
		return turn(&m.Membership.QuotesOff, on, "quotes"), nil
	})
}

// ChooseReceipts puts the address of the person with personID among those a
// receipt for a payment of the customer whose address name is slug goes to,
// or leaves it out, as they, by, choose on Emails: their Receipts switch,
// which is theirs at that customer (models.Customer.ReceiptsTo). Receipts
// sent already went where they went.
func (s *Service) ChooseReceipts(ctx context.Context, by audit.Actor, slug string, personID uint64, on bool,
) (*models.Customer, *models.Member, error) {
	return s.changeMine(ctx, by, slug, personID, func(_ *models.Customer, m *models.Member) (string, error) {
		return turn(&m.Membership.ReceiptsOff, on, "receipts"), nil
	})
}

// ChooseReminders puts the address of the person with personID among those
// the reminders of the customer whose address name is slug go to, or leaves
// it out, as they, by, choose on Emails: their Reminders switch, which is
// theirs at that customer (models.Invoice.RemindersTo), as their Receipts
// and Quotes are. It is not the switch on the customer's form, which leaves
// the whole customer out of reminders and is staff's: one person's choice
// leaves everybody else's reminders as they were, and staff's stays theirs
// to turn. Each invoice's own stays as it was.
func (s *Service) ChooseReminders(ctx context.Context, by audit.Actor, slug string, personID uint64, on bool,
) (*models.Customer, *models.Member, error) {
	return s.changeMine(ctx, by, slug, personID, func(_ *models.Customer, m *models.Member) (string, error) {
		return turn(&m.Membership.RemindersOff, on, "reminders"), nil
	})
}

// turn sets the switch that off says is off as on says, and names it field
// when that changed it, or says "" when it was so already.
func turn(off *bool, on bool, field string) string {
	if *off == !on {
		return ""
	}
	*off = !on
	return field
}

// ChooseCurrency bills the customer whose address name is slug in currency,
// as their contact, by, chooses it: one of the currencies offered, when
// Settings › General lets customers choose, and only before their first
// invoice or payment, as nothing already billed or paid is converted.
func (s *Service) ChooseCurrency(ctx context.Context, by audit.Actor, slug, currency string) (*models.Customer, error) {
	return s.changeOwn(ctx, by, slug, func(tx *gorm.DB, c *models.Customer) error {
		g := s.settings.Current().General
		cur := utils.NormalizeCurrency(currency)
		switch {
		case cur == c.Currency:
			return nil
		case !g.CustomersChoose:
			return invalid("currency", "%s bills everyone in %s.", g.BusinessName, g.Currency)
		case !slices.Contains(g.Offered(), cur):
			return invalid("currency", "%q is not one of the currencies offered.", strings.TrimSpace(currency))
		}
		by, err := FixedIn(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		if by != "" {
			return apierr.Conflict("Your invoices and payments are in %s, so it stays.", c.Currency)
		}
		c.Currency = cur
		return nil
	})
}

// ChooseLanguage writes to the customer whose address name is slug in
// language, as their contact, by, chooses it: one of those the business
// writes to customers in. Their documents, emails and portal are in it from
// then on, but for what was already sent, which stays as it was sent.
func (s *Service) ChooseLanguage(ctx context.Context, by audit.Actor, slug, language string) (*models.Customer, error) {
	return s.changeOwn(ctx, by, slug, func(_ *gorm.DB, c *models.Customer) error {
		language := strings.TrimSpace(language)
		if language != c.Language && !slices.Contains(s.settings.Current().General.Written(), language) {
			return invalid("language", "%q is not one of the languages offered.", language)
		}
		c.Language = language
		return nil
	})
}

// What fixes the currency a customer is billed in, for good: nothing
// already billed or paid is converted.
const (
	// FixedByInvoices is a customer who has been sent an invoice, void or
	// not.
	FixedByInvoices = "invoices"
	// FixedByPayments is a customer who has paid, though never sent an
	// invoice: a payment recorded by hand that went to no invoice. What a
	// payment brings beyond its invoices is account credit, in the currency
	// it came in, which a change would leave where nothing could use it.
	FixedByPayments = "payments"
)

// Fixed is what fixes the currency the customer with id is billed in:
// FixedByInvoices, FixedByPayments, or "" while it can still be changed.
func (s *Service) Fixed(ctx context.Context, id uint64) (string, error) {
	return FixedIn(ctx, s.db, id)
}

// FixedIn is Fixed, read through q: a transaction, or the database of an
// import that changes customers' currencies, which cannot use the service.
func FixedIn(ctx context.Context, q *gorm.DB, id uint64) (string, error) {
	var n int64
	if err := q.WithContext(ctx).Model(&models.Invoice{}).Where("customer_id = ? AND number IS NOT NULL", id).
		Count(&n).Error; err != nil {
		return "", fmt.Errorf("find whether the customer was billed: %w", err)
	}
	if n > 0 {
		return FixedByInvoices, nil
	}
	if err := q.WithContext(ctx).Model(&models.Payment{}).Where("customer_id = ?", id).Count(&n).Error; err != nil {
		return "", fmt.Errorf("find whether the customer has paid: %w", err)
	}
	if n > 0 {
		return FixedByPayments, nil
	}
	return "", nil
}

// changeOwn makes edit to the customer whose address name is slug, as their
// contact, by, makes it in the portal: in a transaction that locks them,
// recording the fields that changed as staff's form does, and writing
// nothing when none did.
func (s *Service) changeOwn(ctx context.Context, by audit.Actor, slug string,
	edit func(tx *gorm.DB, c *models.Customer) error,
) (*models.Customer, error) {
	return s.changeOwnHolding(ctx, by, slug, func(tx *gorm.DB, c *models.Customer, _ time.Time) ([]string, error) {
		return nil, edit(tx, c)
	})
}

// changeOwnHolding is changeOwn for an edit that may change, at now, what the
// customer holds in the business's own fields too, and names those whose
// values it changed, which the trail names after the customer's own.
func (s *Service) changeOwnHolding(ctx context.Context, by audit.Actor, slug string,
	edit func(tx *gorm.DB, c *models.Customer, now time.Time) ([]string, error),
) (*models.Customer, error) {
	var c *models.Customer
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if c, err = find(ctx, tx, slug, true); err != nil {
			return err
		}
		before := *c
		before.SendTo = slices.Clone(c.SendTo)
		now := s.now()
		own, err := edit(tx, c, now)
		if err != nil {
			return err
		}
		fields := append(changed(&before, c), own...)
		if len(fields) == 0 {
			return nil
		}
		if c.NameKey != before.NameKey {
			found, err := clashes(ctx, tx, c.NameKey, "", c.ID)
			if err != nil {
				return err
			}
			if len(found) > 0 {
				return s.nameTaken()
			}
		}
		c.UpdatedAt = now
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Save(c).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
				return s.nameTaken()
			}
			return fmt.Errorf("change the customer: %w", err)
		}
		if err := letGo(ctx, tx, c, before.SendTo, now); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionChanged, Details: map[string]any{"name": c.Name, "fields": fields},
			About: audit.Customer(c.ID),
		})
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// changeMine makes edit at the customer whose address name is slug as the
// person with personID, signed in as by, makes it on Emails: to the
// customer, as changeOwn does, and to their place there, which is locked as
// the customer is and saved when edit names the switch of theirs, field, it
// turned. The trail names that switch among the customer's fields, as it did
// when the switches were the customer's. A person no longer one of the
// customer's people has been signed out of it meanwhile, and is asked to sign
// in again. It answers with the customer and the person as they now are.
func (s *Service) changeMine(ctx context.Context, by audit.Actor, slug string, personID uint64,
	edit func(c *models.Customer, m *models.Member) (string, error),
) (*models.Customer, *models.Member, error) {
	var m *models.Member
	c, err := s.changeOwnHolding(ctx, by, slug, func(tx *gorm.DB, c *models.Customer, now time.Time) ([]string, error) {
		place, err := people.MembershipOf(ctx, tx, c.ID, personID, true)
		if err != nil {
			return nil, err
		}
		if place == nil {
			return nil, apierr.Unauthorized("Sign in to go on.")
		}
		var who models.Person
		if err := tx.WithContext(ctx).Where("id = ?", personID).Take(&who).Error; err != nil {
			return nil, fmt.Errorf("read the person: %w", err)
		}
		m = &models.Member{Person: who, Membership: *place}
		field, err := edit(c, m)
		if err != nil || field == "" {
			return nil, err
		}
		if err := people.Change(ctx, tx, &m.Membership, now); err != nil {
			return nil, err
		}
		return []string{field}, nil
	})
	if err != nil {
		return nil, nil, err
	}
	return c, m, nil
}

// nameTaken refuses a company name another customer has, as the portal says
// it: without whose it is.
func (s *Service) nameTaken() error {
	return invalid("name", "That name cannot be used here. Ask %s to change it for you.",
		s.settings.Current().General.BusinessName)
}
