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

// Clash is a customer who already has a name or an email asked about.
type Clash struct {
	// Field is "name" or "email".
	Field    string
	Customer models.Customer
}

// errRace is two customers saved at once with a name or an email in common,
// or whose names make one slug: the index refused the second.
var errRace = errors.New("another customer was saved with the same name or email at the same moment")

// Get is the customer whose address name is slug.
func (s *Service) Get(ctx context.Context, slug string) (*models.Customer, error) {
	return find(ctx, s.db, slug, false)
}

// Check finds the customers who have name or email already, other than the
// one whose ID is except (the one being changed; 0 for a new one). The form
// asks as each is typed, so that a second record is never begun. A name or
// an email left empty is not looked for.
func (s *Service) Check(ctx context.Context, name, email string, except uint64) ([]Clash, error) {
	return clashes(ctx, s.db, utils.FoldName(name), utils.FoldEmail(strings.TrimSpace(email)), except)
}

// Fields is what the customer with id holds in the business's own fields
// (Settings › Custom fields), as their form shows it, by variable
// (customfields.Form).
func (s *Service) Fields(ctx context.Context, id uint64) (map[string]any, error) {
	held, err := customfields.Holding(ctx, s.db, models.FieldOnCustomer, id)
	if err != nil {
		return nil, err
	}
	return customfields.Form(held), nil
}

// Members are the people of each of the customers with ids, by customer,
// each with their place there (people.OfCustomers): what admin's pages say
// of how a customer signs in to the portal comes from them.
func (s *Service) Members(ctx context.Context, ids ...uint64) (map[uint64][]models.Member, error) {
	return people.OfCustomers(ctx, s.db, ids)
}

// Add adds a customer, with nothing billed yet, and invites its contact to
// the portal when in asks, in the same transaction: a customer said to be
// invited always was, and one whose invitation could not be queued is not
// added either, for the form to be saved again. What they hold in the
// business's own fields is kept with them, and a customer without a field
// required of them is not added. Their contact is one of their people from
// the start (people.SetContact), as the invitation is for that person.
func (s *Service) Add(ctx context.Context, by audit.Actor, in Input) (*models.Customer, error) {
	now := s.now()
	c := &models.Customer{AddedBy: by.Name, Since: s.today(now), CreatedAt: now, UpdatedAt: now}
	if err := s.fill(c, in, true); err != nil {
		return nil, err
	}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		found, err := clashes(ctx, tx, c.NameKey, c.EmailKey, 0)
		if err != nil {
			return err
		}
		if len(found) > 0 {
			return conflict(found)
		}
		if c.Slug, err = FreeSlug(ctx, tx, utils.Slug(c.Name, "customer")); err != nil {
			return err
		}
		if err := s.keepCopy(ctx, tx, c, nil); err != nil {
			return err
		}
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(c).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
				return errRace
			}
			return fmt.Errorf("add the customer: %w", err)
		}
		if _, err := customfields.Set(ctx, tx, models.FieldOnCustomer, c.ID, in.Fields, now); err != nil {
			return err
		}
		if err := customfields.Missing(ctx, tx, models.FieldOnCustomer, c.ID, *c); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionAdded, Details: map[string]any{"name": c.Name}, About: audit.Customer(c.ID),
		}); err != nil {
			return err
		}
		if err := people.SetContact(ctx, tx, c, by.Name, now); err != nil {
			return err
		}
		if !in.Invite {
			return nil
		}
		if s.inviter == nil {
			return errors.New("invite the contact: the service has no inviter")
		}
		return s.inviter.Invite(ctx, tx, by, c, now)
	})
	if err != nil {
		return nil, s.raced(ctx, err, c, 0)
	}
	s.log.Info("customer added", "customer", c.Slug, "by", by.Name, "invited", in.Invite)
	return c, nil
}

// Change saves the form over the customer whose address name is slug. The
// trail names the fields that changed, the business's own by their names,
// and nothing is written when none did. The currency they are billed in
// stays once anything fixes it (Fixed), as it does when they choose it in
// the portal. A field required of them that holds nothing refuses the form
// until it is filled in, as the form marks it. A contact renamed is renamed
// among their people too, and a new address moves the contact to the person
// who has it (people.SetContact), who is an account owner from then on: once
// there is something for them to own (ContactHeld), only a role that gives
// sign-ins changes it (Who.SignIns). An address that reaches them no longer,
// neither their people's nor one their invoices go to, is off the links it
// was sent, and off what is still open of theirs (people.LetGo).
func (s *Service) Change(ctx context.Context, by Who, slug string, in Input) (*models.Customer, error) {
	var c *models.Customer
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if c, err = find(ctx, tx, slug, true); err != nil {
			return err
		}
		before := *c
		before.SendTo = slices.Clone(c.SendTo)
		if err := s.fill(c, in, false); err != nil {
			return err
		}
		if c.EmailKey != before.EmailKey && !by.SignIns {
			held, err := contactHeld(ctx, tx, c.ID)
			if err != nil {
				return err
			}
			if held {
				return notTheirs("email", "Only Admins and Billing can change %s's email now: "+
					"whoever has the new address could sign in as an account owner.", before.Name)
			}
		}
		now := s.now()
		own, err := customfields.Set(ctx, tx, models.FieldOnCustomer, c.ID, in.Fields, now)
		if err != nil {
			return err
		}
		if err := customfields.Missing(ctx, tx, models.FieldOnCustomer, c.ID, *c); err != nil {
			return err
		}
		fields := append(changed(&before, c), own...)
		if len(fields) == 0 {
			return nil
		}
		if c.Currency != before.Currency {
			by, err := FixedIn(ctx, tx, c.ID)
			if err != nil {
				return err
			}
			if by != "" {
				return invalid("currency", "%s has invoices or payments in %s, so it stays: nothing is ever converted.",
					before.Name, before.Currency)
			}
		}
		if c.NameKey != before.NameKey || c.EmailKey != before.EmailKey {
			found, err := clashes(ctx, tx, c.NameKey, c.EmailKey, c.ID)
			if err != nil {
				return err
			}
			if len(found) > 0 {
				return conflict(found)
			}
		}
		if err := s.keepCopy(ctx, tx, c, before.ExemptionCopyID); err != nil {
			return err
		}
		c.UpdatedAt = now
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Save(c).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
				return errRace
			}
			return fmt.Errorf("change the customer: %w", err)
		}
		if c.Contact != before.Contact || c.Email != before.Email {
			if err := people.SetContact(ctx, tx, c, by.Name, now); err != nil {
				return err
			}
		}
		if err := letGo(ctx, tx, c, before.SendTo, now); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by.Actor, Action: ActionChanged, Details: map[string]any{"name": c.Name, "fields": fields},
			About: audit.Customer(c.ID),
		})
	})
	if err != nil {
		return nil, s.raced(ctx, err, c, idOf(c))
	}
	return c, nil
}

// ContactHeld reports whether giving the customer with id another address
// for their contact takes a role that gives sign-ins (Who.SignIns), as it
// gives whoever has the address a sign-in with everything the customer has:
// once the contact has signed in for them, an invoice or a quote has been
// sent to them, or they have saved a way to pay. Until then there is nothing
// there to be given, and whoever changes customers can put right an address
// mistyped as the customer was added.
func (s *Service) ContactHeld(ctx context.Context, id uint64) (bool, error) {
	return contactHeld(ctx, s.db, id)
}

// contactHeld is ContactHeld, read through q.
func contactHeld(ctx context.Context, q *gorm.DB, id uint64) (bool, error) {
	for _, by := range []*gorm.DB{
		q.Model(&models.Membership{}).Where("contact = ? AND visited_at IS NOT NULL", true),
		q.Model(&models.Invoice{}).Where("number IS NOT NULL"),
		q.Model(&models.Quote{}).Where("status <> ?", models.QuoteDraft),
		q.Model(&models.PaymentMethod{}),
	} {
		var n int64
		if err := by.WithContext(ctx).Where("customer_id = ?", id).Count(&n).Error; err != nil {
			return false, fmt.Errorf("find whether the customer's contact is held: %w", err)
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

// Readdress puts to in place of from among the addresses the customer with
// id's invoices go to, through tx, the transaction of what found from wrong:
// a failed invoice email sent again to another address, with "Make it the
// billing email" ticked. The trail says the invoice recipients changed, as
// the form's save would, and from is let go as it would let it go, with to in
// its place on what is still open of theirs (people.LetGo). An address their
// invoices do not go to is refused, as there is nothing to put in its place;
// one they go to already is not added twice; and from itself, in any case,
// changes nothing.
func (s *Service) Readdress(ctx context.Context, tx *gorm.DB, by audit.Actor, id uint64, from, to string) error {
	if strings.EqualFold(from, to) {
		return nil
	}
	var c models.Customer
	err := db.LockForUpdate(tx.WithContext(ctx)).Take(&c, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apierr.NotFound("There is no customer %d.", id)
	}
	if err != nil {
		return fmt.Errorf("read the customer: %w", err)
	}
	same := func(address string) func(string) bool {
		return func(a string) bool { return strings.EqualFold(a, address) }
	}
	at := slices.IndexFunc(c.SendTo, same(from))
	if at < 0 {
		return apierr.Conflict("%s's invoices do not go to %s, so there is nothing to put in its place.", c.Name, from)
	}
	if slices.ContainsFunc(c.SendTo, same(to)) {
		c.SendTo = slices.Delete(c.SendTo, at, at+1)
	} else {
		c.SendTo[at] = to
	}
	now := s.now()
	c.UpdatedAt = now
	if err := tx.WithContext(ctx).Model(&c).Select("send_to", "updated_at").Updates(&c).Error; err != nil {
		return fmt.Errorf("change where the customer's invoices go: %w", err)
	}
	if err := people.LetGo(ctx, tx, &c, from, to, now); err != nil {
		return err
	}
	return audit.Record(ctx, tx, now, audit.Event{
		Actor: by, Action: ActionChanged, Details: map[string]any{"name": c.Name, "fields": []string{"send_to"}},
		About: audit.Customer(c.ID),
	})
}

// Archive takes a customer off the lists, keeping their invoices and
// payments, and ends their subscriptions, in the same transaction: nobody
// archived is billed. A subscription ended stays ended, so a customer with
// one that has not is only archived by a role that bills (Who.Bills), as
// ending one takes. A customer archived already stays as they are.
func (s *Service) Archive(ctx context.Context, by Who, slug string) (*models.Customer, error) {
	return s.setArchived(ctx, by, slug, true)
}

// Restore puts an archived customer back on the lists. The subscriptions
// archiving ended stay ended: billing them again is a new subscription.
func (s *Service) Restore(ctx context.Context, by audit.Actor, slug string) (*models.Customer, error) {
	return s.setArchived(ctx, Who{Actor: by}, slug, false)
}

func (s *Service) setArchived(ctx context.Context, by Who, slug string, archived bool) (*models.Customer, error) {
	var c *models.Customer
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if c, err = find(ctx, tx, slug, true); err != nil {
			return err
		}
		if c.Archived() == archived {
			return nil
		}
		if archived && !by.Bills {
			var n int64
			if err := tx.WithContext(ctx).Model(&models.Subscription{}).
				Where("customer_id = ? AND status <> ?", c.ID, models.SubscriptionEnded).Count(&n).Error; err != nil {
				return fmt.Errorf("find whether the customer has a subscription: %w", err)
			}
			if n > 0 {
				return apierr.Forbidden("Only Admins and Billing can archive a customer with a subscription, " +
					"as archiving ends it for good.")
			}
		}
		now := s.now()
		action, verb := ActionRestored, "restore"
		c.ArchivedAt = nil
		if archived {
			action, verb, c.ArchivedAt = ActionArchived, "archive", &now
		}
		c.UpdatedAt = now
		if err := tx.WithContext(ctx).Model(c).Select("archived_at", "updated_at").Updates(c).Error; err != nil {
			return fmt.Errorf("%s the customer: %w", verb, err)
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by.Actor, Action: action, Details: map[string]any{"name": c.Name}, About: audit.Customer(c.ID),
		}); err != nil {
			return err
		}
		// Nobody archived is billed, so their subscriptions end with the
		// archive, each end recorded after it.
		if !archived || s.subscriptions == nil {
			return nil
		}
		return s.subscriptions.EndAll(ctx, tx, by.Actor, c.ID)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// find is the customer whose address name is slug, locked for the
// transaction when lock is set.
func find(ctx context.Context, tx *gorm.DB, slug string, lock bool) (*models.Customer, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = db.LockForUpdate(q)
	}
	var c models.Customer
	if err := q.Where("slug = ?", slug).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no customer %q.", slug)
		}
		return nil, fmt.Errorf("read the customer: %w", err)
	}
	return &c, nil
}

// clashes are the customers other than except with the folded name or email
// given; an empty one is not looked for.
func clashes(ctx context.Context, tx *gorm.DB, name, email string, except uint64) ([]Clash, error) {
	var out []Clash
	for _, by := range []struct{ field, column, key string }{
		{"name", "name_key", name},
		{"email", "email_key", email},
	} {
		if by.key == "" {
			continue
		}
		var c models.Customer
		err := tx.WithContext(ctx).Where(by.column+" = ? AND id <> ?", by.key, except).First(&c).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
		case err != nil:
			return nil, fmt.Errorf("look for a customer with that %s: %w", by.field, err)
		default:
			out = append(out, Clash{Field: by.field, Customer: c})
		}
	}
	return out, nil
}

// conflict refuses a customer that clashes, in the words the form shows under
// the first field, with every clash in the details for the notice above the
// form: who has the name or the email, who added them, and when.
func conflict(found []Clash) error {
	first := found[0]
	err := apierr.Conflict("A customer has this name.")
	if first.Field == "email" {
		err = apierr.Conflict("Used by %s.", first.Customer.Name)
	}
	list := make([]map[string]any, 0, len(found))
	for _, c := range found {
		list = append(list, map[string]any{
			"field": c.Field, "slug": c.Customer.Slug, "name": c.Customer.Name,
			"added_by": c.Customer.AddedBy, "added_at": c.Customer.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return err.WithDetails(map[string]any{"field": first.Field, "clashes": list})
}

// raced turns the index's refusal of a customer saved at the same moment as
// another into what the form would have said had it been a moment later:
// the clash, when there is one now, or a request to try again when the other
// was a different customer whose name made the same slug.
func (s *Service) raced(ctx context.Context, err error, c *models.Customer, except uint64) error {
	if !errors.Is(err, errRace) {
		return err
	}
	found, checkErr := clashes(ctx, s.db, c.NameKey, c.EmailKey, except)
	if checkErr != nil {
		return checkErr
	}
	if len(found) > 0 {
		return conflict(found)
	}
	return apierr.Conflict("Another customer was saved at the same moment. Save again.")
}

// idOf is c's ID, or 0 before it was read.
func idOf(c *models.Customer) uint64 {
	if c == nil {
		return 0
	}
	return c.ID
}

// FreeSlug is base, or base with the first number after it that no customer
// has, archived customers included, and none of admin's own addresses, as
// read through tx: what a customer added there is addressed by. An import
// names the customers it writes by it too.
func FreeSlug(ctx context.Context, tx *gorm.DB, base string) (string, error) {
	var taken []string
	if err := tx.WithContext(ctx).Model(&models.Customer{}).
		Where("slug = ? OR slug LIKE ?", base, base+"-%").Pluck("slug", &taken).Error; err != nil {
		return "", fmt.Errorf("look for a free address: %w", err)
	}
	for n := 1; ; n++ {
		slug := numbered(base, n)
		if !slices.Contains(taken, slug) && !slices.Contains(reservedSlugs, slug) {
			return slug, nil
		}
	}
}

// sameFile reports whether a and b name the same file, or both none.
func sameFile(a, b *uint64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// changed names the fields of the form that differ between before and after,
// as the trail lists them. The copy of a certificate is a change of the
// certificate, as the form has it beside its number.
func changed(before, after *models.Customer) []string {
	var fields []string
	for _, f := range []struct {
		name string
		same bool
	}{
		{"name", before.Name == after.Name},
		{"contact", before.Contact == after.Contact},
		{"email", before.Email == after.Email},
		{"send_to", slices.Equal(before.SendTo, after.SendTo)},
		{"phone", before.Phone == after.Phone},
		{"tax_id", before.TaxID == after.TaxID},
		{"address", before.AddressLine1 == after.AddressLine1 && before.AddressLine2 == after.AddressLine2 &&
			before.City == after.City && before.Region == after.Region && before.Postcode == after.Postcode &&
			before.Country == after.Country},
		{"terms_days", before.TermsDays == after.TermsDays},
		{"currency", before.Currency == after.Currency},
		{"language", before.Language == after.Language},
		{"tax_exempt", before.TaxExempt == after.TaxExempt},
		{"exemption_certificate", before.ExemptionCertificate == after.ExemptionCertificate &&
			before.ExemptionExpires == after.ExemptionExpires && sameFile(before.ExemptionCopyID, after.ExemptionCopyID)},
		{"fees", before.FeesOff == after.FeesOff},
		{"reminders", before.RemindersOff == after.RemindersOff},
		{"late_fees", before.LateFeesOff == after.LateFeesOff},
	} {
		if !f.same {
			fields = append(fields, f.name)
		}
	}
	return fields
}
