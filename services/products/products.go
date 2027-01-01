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

package products

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// errRace is two products saved at once with a name or a SKU in common, or
// whose SKUs or names make one slug: the index refused the second.
var errRace = errors.New("another product was saved with the same name or SKU at the same moment")

// Get is the product whose address name is slug, archived or not.
func (s *Service) Get(ctx context.Context, slug string) (*models.Product, error) {
	return find(ctx, s.db, slug, false)
}

// Add puts a product on the price list, priced in the business's currency.
func (s *Service) Add(ctx context.Context, by audit.Actor, in Input) (*models.Product, error) {
	now := s.now()
	p := &models.Product{Currency: s.settings.Current().General.Currency, CreatedAt: now, UpdatedAt: now}
	if err := fill(p, in); err != nil {
		return nil, err
	}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := clash(ctx, tx, p); err != nil {
			return err
		}
		// A product is addressed by its SKU, which is how whoever keeps the
		// list knows it, or by its name when it has none.
		base := p.SKU
		if base == "" {
			base = p.Name
		}
		var err error
		if p.Slug, err = FreeSlug(ctx, tx, utils.Slug(base, "product")); err != nil {
			return err
		}
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(p).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
				return errRace
			}
			return fmt.Errorf("add the product: %w", err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionAdded, Details: map[string]any{"name": p.Name, "slug": p.Slug},
			About: audit.Product(p.ID),
		})
	})
	if err != nil {
		return nil, s.raced(ctx, err, p)
	}
	s.log.Info("product added", "product", p.Slug, "by", by.Name)
	return p, nil
}

// Also is more to do in the transaction a product is changed in, given the
// product as it was and as it is: the subscriptions that bill it at its price
// changing with it, when whoever changes it asks for that.
type Also func(ctx context.Context, tx *gorm.DB, before, after models.Product) error

// Change saves the form over the product whose address name is slug. The
// trail names the fields that changed, with the price before and after when
// it is one of them, and nothing is written when none did. An archived
// product can be changed as one on the list can. Each also is done once the
// product is saved, in the same transaction, so that what it changes is
// saved with the product or not at all.
func (s *Service) Change(ctx context.Context, by audit.Actor, slug string, in Input,
	also ...Also,
) (*models.Product, error) {
	var p *models.Product
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if p, err = find(ctx, tx, slug, true); err != nil {
			return err
		}
		before := *p
		if err := fill(p, in); err != nil {
			return err
		}
		fields := changed(&before, p)
		if len(fields) == 0 {
			return nil
		}
		if p.NameKey != before.NameKey || !sameKey(p.SKUKey, before.SKUKey) {
			if err := clash(ctx, tx, p); err != nil {
				return err
			}
		}
		now := s.now()
		p.UpdatedAt = now
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Save(p).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) || db.IsDuplicateKey(err) {
				return errRace
			}
			return fmt.Errorf("change the product: %w", err)
		}
		details := map[string]any{"name": p.Name, "slug": p.Slug, "fields": fields}
		if p.Price != before.Price {
			details["price_before"], details["price_after"], details["currency"] = before.Price, p.Price, p.Currency
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionChanged, Details: details, About: audit.Product(p.ID),
		}); err != nil {
			return err
		}
		for _, do := range also {
			if err := do(ctx, tx, before, *p); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, s.raced(ctx, err, p)
	}
	return p, nil
}

// Archive takes a product off the price list, which leaves the invoices it
// is on as they are. A product archived already stays as it is.
func (s *Service) Archive(ctx context.Context, by audit.Actor, slug string) (*models.Product, error) {
	return s.setArchived(ctx, by, slug, true)
}

// Restore puts an archived product back on the price list.
func (s *Service) Restore(ctx context.Context, by audit.Actor, slug string) (*models.Product, error) {
	return s.setArchived(ctx, by, slug, false)
}

func (s *Service) setArchived(ctx context.Context, by audit.Actor, slug string, archived bool) (*models.Product, error) {
	var p *models.Product
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if p, err = find(ctx, tx, slug, true); err != nil {
			return err
		}
		if p.Archived() == archived {
			return nil
		}
		now := s.now()
		action, verb := ActionRestored, "restore"
		p.ArchivedAt = nil
		if archived {
			action, verb, p.ArchivedAt = ActionArchived, "archive", &now
		}
		p.UpdatedAt = now
		if err := tx.WithContext(ctx).Model(p).Select("archived_at", "updated_at").Updates(p).Error; err != nil {
			return fmt.Errorf("%s the product: %w", verb, err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: action, Details: map[string]any{"name": p.Name, "slug": p.Slug},
			About: audit.Product(p.ID),
		})
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// find is the product whose address name is slug, locked for the
// transaction when lock is set.
func find(ctx context.Context, tx *gorm.DB, slug string, lock bool) (*models.Product, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = db.LockForUpdate(q)
	}
	var p models.Product
	if err := q.Where("slug = ?", slug).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no product %q.", slug)
		}
		return nil, fmt.Errorf("read the product: %w", err)
	}
	return &p, nil
}

// clash refuses p when another product, archived ones included, has its name
// or its SKU, saying so under the field and naming the product that has it,
// so that staff can open that one rather than make a second.
func clash(ctx context.Context, tx *gorm.DB, p *models.Product) error {
	for _, by := range []struct {
		field, column string
		key           *string
	}{
		{"name", "name_key", &p.NameKey},
		{"sku", "sku_key", p.SKUKey},
	} {
		if by.key == nil {
			continue
		}
		var other models.Product
		err := tx.WithContext(ctx).Where(by.column+" = ? AND id <> ?", *by.key, p.ID).First(&other).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			continue
		case err != nil:
			return fmt.Errorf("look for a product with that %s: %w", by.field, err)
		}
		return conflict(by.field, &other)
	}
	return nil
}

// conflict is the refusal of a name or a SKU other has, in the words the form
// shows under the field, with the product that has it in the details.
func conflict(field string, other *models.Product) error {
	var err *apierr.Error
	switch {
	case field == "name" && other.Archived():
		err = apierr.Conflict("An archived product is called that: bring it back rather than add it again.")
	case field == "name":
		err = apierr.Conflict("Another product is called that.")
	case other.Archived():
		err = apierr.Conflict("%s, which is archived, has that SKU.", other.Name)
	default:
		err = apierr.Conflict("%s has that SKU.", other.Name)
	}
	return err.WithDetails(map[string]any{
		"field": field, "slug": other.Slug, "name": other.Name, "archived": other.Archived(),
	})
}

// raced turns the index's refusal of a product saved at the same moment as
// another into what the form would have said had it been a moment later:
// the clash, when there is one now, or a request to save again when the
// other was a different product whose SKU or name made the same slug.
func (s *Service) raced(ctx context.Context, err error, p *models.Product) error {
	if !errors.Is(err, errRace) {
		return err
	}
	if checkErr := clash(ctx, s.db, p); checkErr != nil {
		return checkErr
	}
	return apierr.Conflict("Another product was saved at the same moment. Save again.")
}

// reservedSlugs are addresses admin's pages use beside a product's own:
// /products/new is the form for a new one.
var reservedSlugs = []string{"new"}

// FreeSlug is base, or base with the first number after it that no product
// has, archived products included, and none of admin's own addresses, as
// read through tx: what a product added there is addressed by. An import
// names the products it writes by it too.
func FreeSlug(ctx context.Context, tx *gorm.DB, base string) (string, error) {
	var taken []string
	if err := tx.WithContext(ctx).Model(&models.Product{}).
		Where("slug = ? OR slug LIKE ?", base, base+"-%").Pluck("slug", &taken).Error; err != nil {
		return "", fmt.Errorf("look for a free address: %w", err)
	}
	for n := 1; ; n++ {
		slug := base
		if n > 1 {
			slug = fmt.Sprintf("%s-%d", base, n)
		}
		if !slices.Contains(taken, slug) && !slices.Contains(reservedSlugs, slug) {
			return slug, nil
		}
	}
}

// changed names the fields of the form that differ between before and after,
// as the trail lists them.
func changed(before, after *models.Product) []string {
	var fields []string
	for _, f := range []struct {
		name string
		same bool
	}{
		{"name", before.Name == after.Name},
		{"sku", before.SKU == after.SKU},
		{"kind", before.Kind == after.Kind},
		{"unit", before.Unit == after.Unit},
		{"price", before.Price == after.Price},
		{"taxable", before.Taxable == after.Taxable},
		{"description", before.Description == after.Description},
	} {
		if !f.same {
			fields = append(fields, f.name)
		}
	}
	return fields
}
