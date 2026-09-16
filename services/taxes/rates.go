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

package taxes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// maxName is the longest a rate's name may be, in bytes.
const maxName = 255

// RateInput is a named rate as its form sends it. Default makes it the rate
// every customer's taxable lines take.
type RateInput struct {
	Name    string
	Rate    string
	Default bool
}

// AddRate adds a named rate. The first is the default, whatever was asked:
// the one-rate way always has one.
func (s *Service) AddRate(ctx context.Context, by audit.Actor, in RateInput) (*models.TaxRate, error) {
	name, rate, err := rateOf(in)
	if err != nil {
		return nil, err
	}
	now := s.now()
	r := &models.TaxRate{Name: name, NameKey: fold(name), Rate: rate, IsDefault: in.Default, CreatedAt: now, UpdatedAt: now}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var rates []models.TaxRate
		if err := tx.WithContext(ctx).Find(&rates).Error; err != nil {
			return fmt.Errorf("read the rates: %w", err)
		}
		for _, other := range rates {
			if other.NameKey == r.NameKey {
				return namedAlready(other.Name)
			}
		}
		if len(rates) == 0 {
			r.IsDefault = true
		}
		if err := s.onlyDefault(ctx, tx, r); err != nil {
			return err
		}
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(r).Error; err != nil {
			if db.IsDuplicateKey(err) {
				return namedAlready(name)
			}
			return fmt.Errorf("add the rate: %w", err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionRateAdded, Details: map[string]any{"name": name, "rate": FormatRate(rate)},
		})
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// EditRate saves a named rate. The default stays the default until another
// is made it: the one-rate way always has one. The trail names each field
// that changed, before and after, and nothing is written when none did.
func (s *Service) EditRate(ctx context.Context, by audit.Actor, id uint64, in RateInput) (*models.TaxRate, error) {
	name, rate, err := rateOf(in)
	if err != nil {
		return nil, err
	}
	var r *models.TaxRate
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if r, err = findRate(ctx, tx, id); err != nil {
			return err
		}
		if r.IsDefault && !in.Default {
			return invalid("default", "One rate is always the default: make another the default instead.")
		}
		var changes []map[string]any
		change := func(field string, before, after any) {
			changes = append(changes, map[string]any{"field": field, "before": before, "after": after})
		}
		if name != r.Name {
			change("name", r.Name, name)
		}
		if rate != r.Rate {
			change("rate", FormatRate(r.Rate), FormatRate(rate))
		}
		if in.Default != r.IsDefault {
			change("default", r.IsDefault, in.Default)
		}
		if len(changes) == 0 {
			return nil
		}
		if fold(name) != r.NameKey {
			var clash int64
			if err := tx.WithContext(ctx).Model(&models.TaxRate{}).
				Where("name_key = ? AND id <> ?", fold(name), id).Count(&clash).Error; err != nil {
				return fmt.Errorf("look for the name: %w", err)
			}
			if clash > 0 {
				return namedAlready(name)
			}
		}
		was := r.Name
		now := s.now()
		r.Name, r.NameKey, r.Rate, r.IsDefault, r.UpdatedAt = name, fold(name), rate, in.Default, now
		if err := s.onlyDefault(ctx, tx, r); err != nil {
			return err
		}
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Save(r).Error; err != nil {
			if db.IsDuplicateKey(err) {
				return namedAlready(name)
			}
			return fmt.Errorf("change the rate: %w", err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionRateChanged, Details: map[string]any{"name": was, "changes": changes},
		})
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// RemoveRate takes a named rate off the list. The default goes only when it
// is the last: otherwise another is made the default first.
func (s *Service) RemoveRate(ctx context.Context, by audit.Actor, id uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		r, err := findRate(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.IsDefault {
			var others int64
			if err := tx.WithContext(ctx).Model(&models.TaxRate{}).Where("id <> ?", id).Count(&others).Error; err != nil {
				return fmt.Errorf("count the rates: %w", err)
			}
			if others > 0 {
				return apierr.Validation("%s is the default: make another rate the default before removing it.", r.Name)
			}
		}
		if err := tx.WithContext(ctx).Delete(r).Error; err != nil {
			return fmt.Errorf("remove the rate: %w", err)
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionRateRemoved, Details: map[string]any{"name": r.Name, "rate": FormatRate(r.Rate)},
		})
	})
}

// onlyDefault makes every other rate not the default, when r is.
func (s *Service) onlyDefault(ctx context.Context, tx *gorm.DB, r *models.TaxRate) error {
	if !r.IsDefault {
		return nil
	}
	q := tx.WithContext(ctx).Model(&models.TaxRate{}).Where("is_default = ?", true)
	if r.ID != 0 {
		q = q.Where("id <> ?", r.ID)
	}
	if err := q.Updates(map[string]any{"is_default": false, "updated_at": s.now()}).Error; err != nil {
		return fmt.Errorf("make the other rates not the default: %w", err)
	}
	return nil
}

// findRate is the named rate with the ID given, locked for the change.
func findRate(ctx context.Context, tx *gorm.DB, id uint64) (*models.TaxRate, error) {
	var r models.TaxRate
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).Take(&r).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, apierr.NotFound("There is no such rate.")
	case err != nil:
		return nil, fmt.Errorf("read the rate: %w", err)
	}
	return &r, nil
}

// rateOf is a named rate's name and rate as they are kept, or which is
// wrong.
func rateOf(in RateInput) (string, int, error) {
	name := strings.Join(strings.Fields(in.Name), " ")
	switch {
	case name == "":
		return "", 0, invalid("name", "A rate needs a name, which documents print beside it.")
	case len(name) > maxName || !utf8.ValidString(name):
		return "", 0, invalid("name", "A rate's name is %d characters at most.", maxName)
	}
	rate, err := ParseRate("rate", in.Rate)
	return name, rate, err
}

// namedAlready refuses a second rate with a name one has, which the form
// marks.
func namedAlready(name string) error {
	return apierr.Conflict("There is a rate named %s already.", name).WithDetails(map[string]any{"field": "name"})
}
