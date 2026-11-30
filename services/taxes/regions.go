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
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// The longest each field may be, in bytes, which is never more characters
// than its column holds on any engine; and the most towns a state may list,
// more than any state has with a rate of its own.
const (
	maxRegistration = 255
	maxTown         = 128
	maxLocals       = 200
)

// RegionInput is a state as Add a state or region sends it.
type RegionInput struct {
	Country      string
	Region       string
	Rate         string
	Registration string
	Locals       []LocalInput
}

// RegionEdit is what Edit changes of a listed state: its registration and
// its towns' rates. Its own rate changes from a day (ScheduleRate).
type RegionEdit struct {
	Registration string
	Locals       []LocalInput
}

// LocalInput is a town's rate, as the forms send it.
type LocalInput struct {
	Town string
	Rate string
}

// AddRegion lists a state, charged from today at the rate given: from now
// on, a customer whose billing address is there pays it.
func (s *Service) AddRegion(ctx context.Context, by audit.Actor, in RegionInput) (*models.TaxRegion, error) {
	if c := strings.ToUpper(strings.TrimSpace(in.Country)); c != "US" {
		return nil, invalid("country", "Only states of the United States can be listed.")
	}
	code := utils.Region("US", in.Region)
	if !slices.Contains(utils.Regions("US"), code) {
		return nil, invalid("region", "%q is not a state of the United States.", strings.TrimSpace(in.Region))
	}
	rate, err := ParseRate("rate", in.Rate)
	if err != nil {
		return nil, err
	}
	registration, err := registrationOf(in.Registration)
	if err != nil {
		return nil, err
	}
	locals, err := localsOf(in.Locals)
	if err != nil {
		return nil, err
	}
	now := s.now()
	region := &models.TaxRegion{Country: "US", Region: code, Registration: registration, CreatedAt: now, UpdatedAt: now}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var listed int64
		if err := tx.WithContext(ctx).Model(&models.TaxRegion{}).
			Where("country = ? AND region = ?", region.Country, code).Count(&listed).Error; err != nil {
			return fmt.Errorf("look for the state: %w", err)
		}
		if listed > 0 {
			return listedAlready(code)
		}
		if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(region).Error; err != nil {
			if db.IsDuplicateKey(err) {
				return listedAlready(code)
			}
			return fmt.Errorf("list the state: %w", err)
		}
		first := models.TaxRegionRate{RegionID: region.ID, StartsOn: s.Today(), Rate: rate, CreatedAt: now}
		if err := tx.WithContext(ctx).Create(&first).Error; err != nil {
			return fmt.Errorf("set the state's rate: %w", err)
		}
		if err := putLocals(ctx, tx, region.ID, locals, now); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionRegionAdded, Details: map[string]any{"region": code, "rate": FormatRate(rate)},
		})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("state listed for sales tax", "region", code, "by", by.Name)
	return region, nil
}

// EditRegion saves a listed state's registration and its towns' rates. The
// trail names what changed, and nothing is written when nothing did.
func (s *Service) EditRegion(ctx context.Context, by audit.Actor, id uint64, in RegionEdit) (*models.TaxRegion, error) {
	registration, err := registrationOf(in.Registration)
	if err != nil {
		return nil, err
	}
	locals, err := localsOf(in.Locals)
	if err != nil {
		return nil, err
	}
	var region *models.TaxRegion
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if region, err = findRegion(ctx, tx, id); err != nil {
			return err
		}
		var before []models.TaxLocalRate
		if err := tx.WithContext(ctx).Where("region_id = ?", id).Find(&before).Error; err != nil {
			return fmt.Errorf("read the towns' rates: %w", err)
		}
		var fields []string
		if registration != region.Registration {
			fields = append(fields, "registration")
		}
		if !sameLocals(before, locals) {
			fields = append(fields, "locals")
		}
		if len(fields) == 0 {
			return nil
		}
		now := s.now()
		region.Registration, region.UpdatedAt = registration, now
		if err := tx.WithContext(ctx).Save(region).Error; err != nil {
			return fmt.Errorf("change the state: %w", err)
		}
		if slices.Contains(fields, "locals") {
			if err := tx.WithContext(ctx).Where("region_id = ?", id).Delete(&models.TaxLocalRate{}).Error; err != nil {
				return fmt.Errorf("take off the towns' rates: %w", err)
			}
			if err := putLocals(ctx, tx, id, locals, now); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionRegionChanged, Details: map[string]any{"region": region.Region, "fields": fields},
		})
	})
	if err != nil {
		return nil, err
	}
	return region, nil
}

// RemoveRegion stops charging tax in a state: from now on, a customer there
// pays none. Documents already issued keep the tax they were issued with.
func (s *Service) RemoveRegion(ctx context.Context, by audit.Actor, id uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		region, err := findRegion(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, rows := range []any{&models.TaxLocalRate{}, &models.TaxRegionRate{}} {
			if err := tx.WithContext(ctx).Where("region_id = ?", id).Delete(rows).Error; err != nil {
				return fmt.Errorf("take off the state's rates: %w", err)
			}
		}
		if err := tx.WithContext(ctx).Delete(region).Error; err != nil {
			return fmt.Errorf("take off the state: %w", err)
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionRegionRemoved, Details: map[string]any{"region": region.Region},
		})
	})
}

// ScheduleRate changes a state's rate from a day, today or later: a
// document issued before that day keeps the rate it was issued with. A
// second change for the same day replaces the first, and a change to the
// rate the state already has then takes back any change set for that day.
func (s *Service) ScheduleRate(ctx context.Context, by audit.Actor, id uint64, typed, from string) error {
	rate, err := ParseRate("rate", typed)
	if err != nil {
		return err
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(from))
	if err != nil {
		return invalid("from", "Give the day the new rate starts on.")
	}
	starts := day.Format(time.DateOnly)
	if starts < s.Today() {
		return invalid("from", "A new rate can start today at the earliest: documents already issued keep theirs.")
	}
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		region, err := findRegion(ctx, tx, id)
		if err != nil {
			return err
		}
		before, _, err := rateOn(ctx, tx, id, starts)
		if err != nil {
			return err
		}
		if before == rate {
			return invalid("rate", "That is %s's rate on that day already.", region.Region)
		}
		now := s.now()
		var same []models.TaxRegionRate
		if err := tx.WithContext(ctx).Where("region_id = ? AND starts_on = ?", id, starts).Find(&same).Error; err != nil {
			return fmt.Errorf("read the state's rates: %w", err)
		}
		if len(same) > 0 {
			same[0].Rate = rate
			err = tx.WithContext(ctx).Save(&same[0]).Error
		} else {
			err = tx.WithContext(ctx).Create(&models.TaxRegionRate{RegionID: id, StartsOn: starts, Rate: rate, CreatedAt: now}).Error
		}
		if err != nil {
			return fmt.Errorf("set the state's rate: %w", err)
		}
		if err := tidyRates(ctx, tx, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionRegionRate, Details: map[string]any{
				"region": region.Region, "before": FormatRate(before), "after": FormatRate(rate), "from": starts,
			},
		})
	})
}

// tidyRates takes out each of a state's rates that changes nothing: one the
// same as the rate before it, as setting a day's rate back to what it was
// leaves. The first stays: it is the day the state was listed.
func tidyRates(ctx context.Context, tx *gorm.DB, regionID uint64) error {
	var rates []models.TaxRegionRate
	if err := tx.WithContext(ctx).Where("region_id = ?", regionID).Order("starts_on").Find(&rates).Error; err != nil {
		return fmt.Errorf("read the state's rates: %w", err)
	}
	var idle []uint64
	for i := 1; i < len(rates); i++ {
		if rates[i].Rate == rates[i-1].Rate {
			idle = append(idle, rates[i].ID)
		}
	}
	if len(idle) == 0 {
		return nil
	}
	if err := tx.WithContext(ctx).Where("id IN ?", idle).Delete(&models.TaxRegionRate{}).Error; err != nil {
		return fmt.Errorf("take off a rate that changes nothing: %w", err)
	}
	return nil
}

// findRegion is the listed state with the ID given, locked for the change.
func findRegion(ctx context.Context, tx *gorm.DB, id uint64) (*models.TaxRegion, error) {
	var region models.TaxRegion
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).Take(&region).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, apierr.NotFound("That state is not listed.")
	case err != nil:
		return nil, fmt.Errorf("read the state: %w", err)
	}
	return &region, nil
}

// listedAlready refuses a state listed already, which the form marks.
func listedAlready(code string) error {
	return apierr.Conflict("%s is listed already: change its rate or edit it instead.", code).
		WithDetails(map[string]any{"field": "region"})
}

// registrationOf is a registration number as it is kept: trimmed, with its
// runs of spaces made one.
func registrationOf(typed string) (string, error) {
	r := strings.Join(strings.Fields(typed), " ")
	if len(r) > maxRegistration {
		return "", invalid("registration", "A registration number is %d characters at most.", maxRegistration)
	}
	return r, nil
}

// localsOf is the towns' rates as they are kept, in the order given, or
// which town is wrong. Each town is listed once.
func localsOf(in []LocalInput) ([]models.TaxLocalRate, error) {
	if len(in) > maxLocals {
		return nil, invalid("locals", "A state can list %d towns' rates at most.", maxLocals)
	}
	out := make([]models.TaxLocalRate, 0, len(in))
	seen := map[string]bool{}
	for i, l := range in {
		town := strings.Join(strings.Fields(l.Town), " ")
		field := fmt.Sprintf("locals.%d.", i)
		switch {
		case town == "":
			return nil, invalid(field+"town", "Each town's rate needs its town.")
		case len(town) > maxTown || !utf8.ValidString(town):
			return nil, invalid(field+"town", "A town's name is %d characters at most.", maxTown)
		case seen[fold(town)]:
			return nil, invalid(field+"town", "%s is listed twice.", town)
		}
		seen[fold(town)] = true
		rate, err := ParseRate(field+"rate", l.Rate)
		if err != nil {
			return nil, err
		}
		out = append(out, models.TaxLocalRate{Town: town, TownKey: fold(town), Rate: rate})
	}
	return out, nil
}

// putLocals writes a state's towns' rates.
func putLocals(ctx context.Context, tx *gorm.DB, regionID uint64, locals []models.TaxLocalRate, now time.Time) error {
	for i := range locals {
		locals[i].RegionID, locals[i].CreatedAt = regionID, now
		if err := tx.WithContext(ctx).Create(&locals[i]).Error; err != nil {
			return fmt.Errorf("set %s's rate: %w", locals[i].Town, err)
		}
	}
	return nil
}

// sameLocals reports whether two lists of towns' rates say the same, in any
// order: each town, as it is written, at the same rate.
func sameLocals(a, b []models.TaxLocalRate) bool {
	key := func(l models.TaxLocalRate) string { return fmt.Sprintf("%s\x00%d", l.Town, l.Rate) }
	as, bs := make([]string, 0, len(a)), make([]string, 0, len(b))
	for _, l := range a {
		as = append(as, key(l))
	}
	for _, l := range b {
		bs = append(bs, key(l))
	}
	slices.Sort(as)
	slices.Sort(bs)
	return slices.Equal(as, bs)
}
