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

package projects

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/staff"
)

// Choices are what the project window offers, as things stand: the
// customers a project may be for, those on the list, with the currency each
// is billed in; who may lead one, the members of staff who log time; and,
// for the customer asked about, the quotes a project by the hour may start
// from, and what they hold in the business's own fields on customers, which
// say whether a field on projects required while one of theirs is yes is
// required of their project. An internal project is kept in the business's
// currency.
type Choices struct {
	Today     string
	Currency  string
	Customers []models.Customer
	Leads     []models.Staff
	Quotes    []Startable
	Theirs    []customfields.Held
}

// Choices are the window's choices, with the quotes of the customer whose
// slug is customer, and none when it is empty.
func (s *Service) Choices(ctx context.Context, customer string) (Choices, error) {
	out := Choices{
		Today: s.Today(), Currency: s.settings.Current().General.Currency, Customers: []models.Customer{},
		Leads: []models.Staff{}, Quotes: []Startable{},
	}
	q := s.db.WithContext(ctx)
	if err := q.Where("archived_at IS NULL").Order("name_key").Order("id").Find(&out.Customers).Error; err != nil {
		return Choices{}, fmt.Errorf("list the customers a project may be for: %w", err)
	}
	if err := q.Select("id", "name").Where("disabled = ? AND role IN ?", false, Leading()).Order("name").Order("id").
		Find(&out.Leads).Error; err != nil {
		return Choices{}, fmt.Errorf("list who may lead a project: %w", err)
	}
	if customer == "" {
		return out, nil
	}
	var c models.Customer
	if err := q.Where("slug = ?", customer).Take(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Choices{}, apierr.NotFound("There is no customer %q.", customer)
		}
		return Choices{}, fmt.Errorf("read the customer: %w", err)
	}
	var err error
	if out.Quotes, err = s.startables(ctx, c); err != nil {
		return Choices{}, err
	}
	if out.Theirs, err = customfields.Holding(ctx, s.db, models.FieldOnCustomer, c.ID); err != nil {
		return Choices{}, err
	}
	return out, nil
}

// Leading are the roles whose members may lead a project: those who log
// time, as whoever leads one is told how its hours stand.
func Leading() []string {
	var out []string
	for _, r := range staff.Roles {
		if slices.Contains(staff.RolePermissions(r), staff.LogTime) {
			out = append(out, r)
		}
	}
	return out
}
