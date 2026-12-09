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
	"cmp"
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
// than its column holds on any engine; and the most taxes a place and towns
// a state may list, more than any has. A region leaves room for its country
// in front of it, as a document's tax lines keep a place (PlaceCode).
const (
	maxRegion       = 60
	maxTaxName      = 64
	maxRegistration = 255
	maxTown         = 128
	maxTaxes        = 5
	maxLocals       = 200
)

// RegionInput is a place as Add a state or region sends it: its country, its
// state or region, empty for the whole country, the taxes charged there, and
// for a US state the rates its towns add. ReverseCharge leaves the taxes to a
// customer there with a Tax ID, which a US state's sales tax never is.
type RegionInput struct {
	Country       string
	Region        string
	Taxes         []TaxInput
	Locals        []LocalInput
	ReverseCharge bool
}

// TaxInput is a tax of a place: what it is called there (VAT, GST), which a
// US state's sales tax has no need of and is not kept; its rate from today;
// and the number the business is registered under for it. ID is a listed
// tax's own when Edit saves it, whose rate is left as it is, since that
// changes from a day (ScheduleRate), and 0 for a tax to add.
type TaxInput struct {
	ID           uint64
	Name         string
	Rate         string
	Registration string
}

// RegionEdit is a listed place as Edit saves it: all of its taxes, those left
// out being taken off, all of a state's towns' rates, and whether the taxes are
// left to a customer with a Tax ID.
type RegionEdit struct {
	Taxes         []TaxInput
	Locals        []LocalInput
	ReverseCharge bool
}

// LocalInput is a town's rate, as the forms send it.
type LocalInput struct {
	Town string
	Rate string
}

// taxRow is a tax as it was typed, made fit to keep, with its place's reverse
// charge.
type taxRow struct {
	id           uint64
	name         string
	registration string
	rate         int
	reverse      bool
}

// AddRegion lists a place, charged from today at the rates given: from now
// on, a customer whose billing address is there pays them. It returns the
// first of its taxes, by whose ID the place is changed.
func (s *Service) AddRegion(ctx context.Context, by audit.Actor, in RegionInput) (*models.TaxRegion, error) {
	country, region, err := placeOf(in.Country, in.Region)
	if err != nil {
		return nil, err
	}
	rows, err := taxesOf(country, in.Taxes, in.ReverseCharge)
	if err != nil {
		return nil, err
	}
	locals, err := localsOf(country, in.Locals)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var first *models.TaxRegion
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		there, err := listedAt(ctx, tx, country, region)
		if err != nil {
			return err
		}
		if len(there) > 0 {
			return listedAlready(country, region)
		}
		first = nil
		for _, r := range rows {
			added, err := s.addTax(ctx, tx, country, region, r, now)
			if err != nil {
				return err
			}
			if first == nil {
				first = added
			}
		}
		if err := putLocals(ctx, tx, first.ID, locals, now); err != nil {
			return err
		}
		details := map[string]any{"region": region}
		if country == "US" {
			details["rate"] = FormatRate(rows[0].rate)
		} else {
			charged := make([]map[string]any, len(rows))
			for i, r := range rows {
				charged[i] = map[string]any{"name": r.name, "rate": FormatRate(r.rate)}
			}
			details["country"], details["taxes"] = country, charged
			if in.ReverseCharge {
				details["reverse_charge"] = true
			}
		}
		return audit.Record(ctx, tx, now, audit.Event{Actor: by, Action: ActionRegionAdded, Details: details})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("place listed for tax", "country", country, "region", region, "by", by.Name)
	return first, nil
}

// addTax lists a tax of a place, charged from today at r's rate.
func (s *Service) addTax(ctx context.Context, tx *gorm.DB, country, region string, r taxRow, now time.Time) (
	*models.TaxRegion, error,
) {
	t := &models.TaxRegion{
		Country: country, Region: region, Name: r.name, Registration: r.registration, ReverseCharge: r.reverse,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := tx.WithContext(db.ExpectDuplicate(ctx)).Create(t).Error; err != nil {
		if db.IsDuplicateKey(err) {
			return nil, listedAlready(country, region)
		}
		return nil, fmt.Errorf("list the tax: %w", err)
	}
	first := models.TaxRegionRate{RegionID: t.ID, StartsOn: s.Today(), Rate: r.rate, CreatedAt: now}
	if err := tx.WithContext(ctx).Create(&first).Error; err != nil {
		return nil, fmt.Errorf("set the tax's rate: %w", err)
	}
	return t, nil
}

// EditRegion saves the place that the tax with the ID given is charged in:
// the names and the numbers of its taxes, those added and taken off, whether
// they are left to a customer with a Tax ID, and a state's towns' rates. The
// trail names what changed, and nothing is written when nothing did. It
// returns the first of the place's taxes.
func (s *Service) EditRegion(ctx context.Context, by audit.Actor, id uint64, in RegionEdit) (*models.TaxRegion, error) {
	var first *models.TaxRegion
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		place, err := findRegion(ctx, tx, id)
		if err != nil {
			return err
		}
		rows, err := taxesOf(place.Country, in.Taxes, in.ReverseCharge)
		if err != nil {
			return err
		}
		locals, err := localsOf(place.Country, in.Locals)
		if err != nil {
			return err
		}
		there, err := listedAt(ctx, tx, place.Country, place.Region)
		if err != nil {
			return err
		}
		ids := idsOf(there)
		for i, r := range rows {
			if r.id != 0 && !slices.Contains(ids, r.id) {
				return invalid(fmt.Sprintf("taxes.%d.name", i),
					"Somebody has taken that tax off since. Take it off here too, or add it again.")
			}
		}
		var before []models.TaxLocalRate
		if err := tx.WithContext(ctx).Where("region_id IN ?", ids).Find(&before).Error; err != nil {
			return fmt.Errorf("read the towns' rates: %w", err)
		}
		now := s.now()
		var fields []string
		changed := func(field string) {
			if !slices.Contains(fields, field) {
				fields = append(fields, field)
			}
		}

		// The taxes taken off go first and those renamed next, so that a name
		// one had can be given to another.
		for i := range there {
			if !slices.ContainsFunc(rows, func(r taxRow) bool { return r.id == there[i].ID }) {
				changed("taxes")
				if err := dropTax(ctx, tx, &there[i]); err != nil {
					return err
				}
			}
		}
		first = nil
		keep := func(t *models.TaxRegion) {
			if first == nil || t.ID < first.ID {
				first = t
			}
		}
		for i, r := range rows {
			if r.id == 0 {
				continue
			}
			kept := &there[slices.Index(ids, r.id)]
			keep(kept)
			renamed, renumbered := kept.Name != r.name, kept.Registration != r.registration
			if renamed {
				changed("taxes")
			}
			if renumbered {
				changed("registration")
			}
			left := kept.ReverseCharge != r.reverse
			if left {
				changed("reverse_charge")
			}
			if renamed || renumbered || left {
				kept.Name, kept.Registration, kept.ReverseCharge, kept.UpdatedAt = r.name, r.registration, r.reverse, now
				if err := tx.WithContext(db.ExpectDuplicate(ctx)).Save(kept).Error; err != nil {
					if db.IsDuplicateKey(err) {
						return apierr.Conflict("Another tax there is still called %s: give that one its new name first.", r.name).
							WithDetails(map[string]any{"field": fmt.Sprintf("taxes.%d.name", i)})
					}
					return fmt.Errorf("change the tax: %w", err)
				}
			}
		}
		for _, r := range rows {
			if r.id == 0 {
				changed("taxes")
				added, err := s.addTax(ctx, tx, place.Country, place.Region, r, now)
				if err != nil {
					return err
				}
				keep(added)
			}
		}
		if !sameLocals(before, locals) {
			changed("locals")
			if err := tx.WithContext(ctx).Where("region_id IN ?", ids).Delete(&models.TaxLocalRate{}).Error; err != nil {
				return fmt.Errorf("take off the towns' rates: %w", err)
			}
			if err := putLocals(ctx, tx, first.ID, locals, now); err != nil {
				return err
			}
		}
		if len(fields) == 0 {
			return nil
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionRegionChanged, Details: placed(place, map[string]any{"fields": fields}),
		})
	})
	if err != nil {
		return nil, err
	}
	return first, nil
}

// RemoveRegion stops charging tax in the place that the tax with the ID given
// is charged in, all of its taxes together: from now on, a customer there
// pays what their country lists, or none. Documents already issued keep the
// tax they were issued with.
func (s *Service) RemoveRegion(ctx context.Context, by audit.Actor, id uint64) error {
	return db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		place, err := findRegion(ctx, tx, id)
		if err != nil {
			return err
		}
		there, err := listedAt(ctx, tx, place.Country, place.Region)
		if err != nil {
			return err
		}
		for i := range there {
			if err := tx.WithContext(ctx).Where("region_id = ?", there[i].ID).Delete(&models.TaxLocalRate{}).
				Error; err != nil {
				return fmt.Errorf("take off the towns' rates: %w", err)
			}
			if err := dropTax(ctx, tx, &there[i]); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: ActionRegionRemoved, Details: placed(place, map[string]any{}),
		})
	})
}

// dropTax takes a tax off its place, with its rates.
func dropTax(ctx context.Context, tx *gorm.DB, t *models.TaxRegion) error {
	if err := tx.WithContext(ctx).Where("region_id = ?", t.ID).Delete(&models.TaxRegionRate{}).Error; err != nil {
		return fmt.Errorf("take off the tax's rates: %w", err)
	}
	if err := tx.WithContext(ctx).Delete(t).Error; err != nil {
		return fmt.Errorf("take off the tax: %w", err)
	}
	return nil
}

// placed is what the trail says of a change to a place: where it is, by its
// state's code in the United States and with its country elsewhere, and more.
func placed(t *models.TaxRegion, more map[string]any) map[string]any {
	more["region"] = t.Region
	if t.Country != "US" {
		more["country"] = t.Country
	}
	return more
}

// ScheduleRate changes the rate of the tax with the ID given from a day,
// today or later: a document issued before that day keeps the rate it was
// issued with. A second change for the same day replaces the first, and a
// change to the rate the tax already has then takes back any change set for
// that day.
func (s *Service) ScheduleRate(ctx context.Context, by audit.Actor, id uint64, typed, from string) error {
	rate, starts, err := s.changeOf(typed, from)
	if err != nil {
		return err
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
			return invalid("rate", "That is %s's rate on that day already.", cmp.Or(region.Name, region.Region))
		}
		return s.startRate(ctx, tx, by, region, before, rate, starts)
	})
}

// changeOf is a change of rate as it was typed: the new rate, and the day it
// starts, as 2006-01-02.
func (s *Service) changeOf(typed, from string) (int, string, error) {
	rate, err := ParseRate("rate", typed)
	if err != nil {
		return 0, "", err
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(from))
	if err != nil {
		return 0, "", invalid("from", "Give the day the new rate starts on.")
	}
	starts := day.Format(time.DateOnly)
	if starts < s.Today() {
		return 0, "", invalid("from", "A new rate can start today at the earliest: documents already issued keep theirs.")
	}
	return rate, starts, nil
}

// startRate starts t at the rate given on a day, in place of the rate before
// that it would have then, and writes it to the trail.
func (s *Service) startRate(ctx context.Context, tx *gorm.DB, by audit.Actor, t *models.TaxRegion, before, rate int,
	starts string,
) error {
	now := s.now()
	var same []models.TaxRegionRate
	if err := tx.WithContext(ctx).Where("region_id = ? AND starts_on = ?", t.ID, starts).Find(&same).Error; err != nil {
		return fmt.Errorf("read the tax's rates: %w", err)
	}
	var err error
	if len(same) > 0 {
		same[0].Rate = rate
		err = tx.WithContext(ctx).Save(&same[0]).Error
	} else {
		err = tx.WithContext(ctx).Create(&models.TaxRegionRate{RegionID: t.ID, StartsOn: starts, Rate: rate, CreatedAt: now}).Error
	}
	if err != nil {
		return fmt.Errorf("set the tax's rate: %w", err)
	}
	if err := tidyRates(ctx, tx, t); err != nil {
		return err
	}
	details := map[string]any{"before": FormatRate(before), "after": FormatRate(rate), "from": starts}
	if t.Name != "" {
		details["name"] = t.Name
	}
	return audit.Record(ctx, tx, now, audit.Event{Actor: by, Action: ActionRegionRate, Details: placed(t, details)})
}

// tidyRates takes out each of a tax's rates that changes nothing: one the
// same as the rate before it, as setting a day's rate back to what it was
// leaves. The first of a listed tax stays, as it is the day the tax was
// listed; the first set for a country of the European Union goes when it is
// the standard rate then, and with no other left, so does the country, whose
// standard rates are all it charges.
func tidyRates(ctx context.Context, tx *gorm.DB, t *models.TaxRegion) error {
	var rates []models.TaxRegionRate
	if err := tx.WithContext(ctx).Where("region_id = ?", t.ID).Order("starts_on").Find(&rates).Error; err != nil {
		return fmt.Errorf("read the tax's rates: %w", err)
	}
	var idle []uint64
	kept := -1
	for _, r := range rates {
		before := kept
		if before < 0 && ofEU(t) {
			before = standardVAT(t.Country, r.StartsOn)
		}
		if r.Rate == before {
			idle = append(idle, r.ID)
			continue
		}
		kept = r.Rate
	}
	if len(idle) == 0 {
		return nil
	}
	if kept < 0 {
		return dropTax(ctx, tx, t)
	}
	if err := tx.WithContext(ctx).Where("id IN ?", idle).Delete(&models.TaxRegionRate{}).Error; err != nil {
		return fmt.Errorf("take off a rate that changes nothing: %w", err)
	}
	return nil
}

// findRegion is the listed tax with the ID given, locked for the change. The
// rate of a whole country of the European Union is not one: it is changed by
// its country (ScheduleEURate).
func findRegion(ctx context.Context, tx *gorm.DB, id uint64) (*models.TaxRegion, error) {
	var region models.TaxRegion
	err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ?", id).Take(&region).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound), err == nil && ofEU(&region):
		return nil, apierr.NotFound("That place is not listed.")
	case err != nil:
		return nil, fmt.Errorf("read the tax: %w", err)
	}
	return &region, nil
}

// listedAt are the taxes a place lists itself, in the order they were
// listed: a region's own, or a whole country's.
func listedAt(ctx context.Context, tx *gorm.DB, country, region string) ([]models.TaxRegion, error) {
	var listed []models.TaxRegion
	if err := tx.WithContext(ctx).Where("country = ?", country).Order("id").Find(&listed).Error; err != nil {
		return nil, fmt.Errorf("look for the place: %w", err)
	}
	return slices.DeleteFunc(listed, func(t models.TaxRegion) bool {
		return !sameRegion(country, t.Region, region)
	}), nil
}

// idsOf are the IDs of the taxes given, in their order.
func idsOf(ts []models.TaxRegion) []uint64 {
	ids := make([]uint64, len(ts))
	for i, t := range ts {
		ids[i] = t.ID
	}
	return ids
}

// listedAlready refuses a place listed already, which the form marks: by its
// region, or by its country when it is the whole of one.
func listedAlready(country, region string) error {
	field, name := "region", any(region)
	if region == "" {
		field, name = "country", utils.InCountry(country)
	}
	return apierr.Conflict("%s is listed already: change its rate or edit it instead.", name).
		WithDetails(map[string]any{"field": field})
}

// placeOf is the place named as it is kept: a US state or a Canadian
// province by its postal code, any other region as it was typed, and a whole
// country by its code alone; or which of the two is wrong. The United States
// charges no sales tax of its own, so there it takes a state; and a country
// of the European Union is charged VAT with the others, so there it takes a
// region that has taxes of its own.
func placeOf(country, region string) (string, string, error) {
	c := strings.ToUpper(strings.TrimSpace(country))
	if !utils.IsCountry(c) {
		return "", "", invalid("country", "Choose a country.")
	}
	r := utils.Region(c, region)
	known := slices.Contains(utils.Regions(c), r)
	switch {
	case c == "US" && !known:
		return "", "", invalid("region", "%q is not a state of the United States.", strings.TrimSpace(region))
	case c == "CA" && !known && r != "":
		return "", "", invalid("region", "%q is not a province of Canada.", strings.TrimSpace(region))
	case r == "" && utils.InEU(c):
		return "", "", invalid("region", "%s is in the European Union, and its VAT is charged under EU VAT. Name a region "+
			"that has taxes of its own, as the Canary Islands have.", utils.InCountry(c))
	case len(r) > maxRegion || !utf8.ValidString(r):
		return "", "", invalid("region", "A region's name is %d characters at most.", maxRegion)
	}
	return c, r, nil
}

// taxesOf is a place's taxes as they are kept, in the order given, or which
// is wrong. Each has a name of its own but a state's sales tax, which is the
// only one a state has: what its towns charge is listed under it. reverse is
// whether they are left to a customer with a Tax ID, which a state's is not.
func taxesOf(country string, in []TaxInput, reverse bool) ([]taxRow, error) {
	switch {
	case len(in) == 0:
		return nil, invalid("taxes", "Give the tax charged there, with its rate.")
	case country == "US" && len(in) > 1:
		return nil, invalid("taxes", "A state has one sales tax: what its towns charge is listed under it.")
	case len(in) > maxTaxes:
		return nil, invalid("taxes", "A place can list %d taxes at most.", maxTaxes)
	}
	out := make([]taxRow, 0, len(in))
	seen := map[string]bool{}
	for i, x := range in {
		field := fmt.Sprintf("taxes.%d.", i)
		r := taxRow{id: x.ID, name: strings.Join(strings.Fields(x.Name), " "), reverse: reverse && country != "US"}
		switch {
		case country == "US":
			r.name = ""
		case r.name == "":
			return nil, invalid(field+"name", "Say what the tax is called there, such as VAT or GST.")
		case len(r.name) > maxTaxName || !utf8.ValidString(r.name):
			return nil, invalid(field+"name", "A tax's name is %d characters at most.", maxTaxName)
		case seen[fold(r.name)]:
			return nil, invalid(field+"name", "%s is listed twice.", r.name)
		}
		seen[fold(r.name)] = true
		if r.registration = strings.Join(strings.Fields(x.Registration), " "); len(r.registration) > maxRegistration {
			return nil, invalid(field+"registration", "A registration number is %d characters at most.", maxRegistration)
		}
		if x.ID == 0 {
			var err error
			if r.rate, err = ParseRate(field+"rate", x.Rate); err != nil {
				return nil, err
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// localsOf is the towns' rates as they are kept, in the order given, or
// which town is wrong. Each town is listed once, and only a US state's towns
// have rates of their own.
func localsOf(country string, in []LocalInput) ([]models.TaxLocalRate, error) {
	switch {
	case len(in) > 0 && country != "US":
		return nil, invalid("locals", "Only the towns of a US state have rates of their own here.")
	case len(in) > maxLocals:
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
		locals[i].ID, locals[i].RegionID, locals[i].CreatedAt = 0, regionID, now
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
