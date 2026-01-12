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

package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// ActionChanged is the Activity page's action for a change to the settings.
const ActionChanged = "settings.changed"

// Edit is a change to one section.
type Edit struct {
	Section string
	// Actor is who is making it, as the Activity page and the line under each
	// setting name them.
	Actor audit.Actor
	// Values are the settings to change, by their own names, as the API sent
	// them. A setting left out stays as it is.
	Values map[string]json.RawMessage
}

// Saved is what a save changed.
type Saved struct {
	// Changed are the settings that changed, by their own names, in the order
	// admin shows them.
	Changed []string
	// Values are the settings as they now stand.
	Values Values
}

// Preview is what an edit would make the settings, checked, without saving
// anything: what admin's Try runs against before an Admin saves. It applies
// the rules Save does, so a try cannot do anything a save could not.
func (s *Service) Preview(e Edit) (Values, error) {
	next, _, err := s.apply(s.Current(), e)
	return next, err
}

// Save changes one section's settings and applies them, here at once and on
// every other instance at its next read of the table.
//
// Settings the environment pins cannot be changed here. Sent unchanged they
// are ignored, so the interface can send the whole form; changed, they are
// refused.
func (s *Service) Save(ctx context.Context, e Edit) (Saved, error) {
	s.saving.Lock()
	defer s.saving.Unlock()

	// Read first, so the save starts from the table as it stands rather than
	// from what this instance last read up to a poll ago: a change made
	// through another instance in between is then neither undone nor
	// recorded as this one's.
	if err := s.reload(ctx); err != nil {
		return Saved{}, err
	}
	cur := s.Current()
	next, changed, err := s.apply(cur, e)
	if err != nil {
		return Saved{}, err
	}
	if len(changed) == 0 {
		return Saved{Values: cur}, nil
	}

	now := s.now().UTC()
	names := make([]string, 0, len(changed))
	changes := make([]map[string]any, 0, len(changed))
	for _, f := range changed {
		names = append(names, f.name)
		changes = append(changes, map[string]any{"setting": f.name, "before": f.shown(cur), "after": f.shown(next)})
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		for _, f := range changed {
			if err := s.write(ctx, tx, f, next, now, e.Actor.Name); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor:   e.Actor,
			Action:  ActionChanged,
			Details: map[string]any{"section": e.Section, "changes": changes},
		})
	})
	if err != nil {
		return Saved{}, fmt.Errorf("save the %s settings: %w", e.Section, err)
	}
	s.log.Info("settings saved", "section", e.Section, "changed", names, "by", e.Actor.Name)
	if err := s.reload(ctx); err != nil {
		// Saved, and every instance reads it at its next poll, this one too.
		s.log.Error("settings saved, but could not be read back; they apply at the next read", "error", err)
	}
	return Saved{Changed: names, Values: s.Current()}, nil
}

// apply is cur with e made to it, tidied and checked, and the settings that
// changed.
func (s *Service) apply(cur Values, e Edit) (Values, []field, error) {
	if !isSection(e.Section) {
		return cur, nil, apierr.NotFound("There are no %s settings.", e.Section)
	}
	next := cur
	// In order, so an edit with two mistakes is always told about the same
	// one first.
	for _, name := range slices.Sorted(maps.Keys(e.Values)) {
		f, ok := findField(e.Section, name)
		if !ok {
			return cur, nil, apierr.Validation("There is no setting called %s here.", name).
				WithDetails(map[string]any{"setting": name})
		}
		var probe Values
		if err := f.setJSON(&probe, e.Values[name]); err != nil {
			return cur, nil, apierr.Validation("%s must be %s.", name, kindWords[f.kind()]).
				WithDetails(map[string]any{"setting": name})
		}
		probe = tidy(probe)
		if f.required && f.text(probe) == "" {
			return cur, nil, invalid(f.section, f.name, "%s cannot be empty.")
		}
		if variable := s.opts.Pins[f.whole]; variable != "" {
			// Sent unchanged, as the whole form is: nothing to do.
			if f.text(probe) == f.text(cur) {
				continue
			}
			return cur, nil, apierr.Pinned("%s is set by %s on the server, and can only be changed there.", name, variable).
				WithDetails(map[string]any{"setting": name, "variable": variable})
		}
		f.copySetting(&next, probe)
	}
	next = tidy(next)
	if err := check(e.Section, next); err != nil {
		return cur, nil, err
	}
	var changed []field
	for _, f := range fieldsOf(e.Section) {
		if f.text(next) != f.text(cur) {
			changed = append(changed, f)
		}
	}
	return next, changed, nil
}

// write saves one setting's row, or removes it when the setting is back to
// its default: the table holds only what was changed.
func (s *Service) write(ctx context.Context, tx *gorm.DB, f field, v Values, now time.Time, by string) error {
	value := f.text(v)
	if value == f.text(s.opts.Defaults) {
		if err := tx.WithContext(ctx).Where("name = ?", f.whole).Delete(&models.Setting{}).Error; err != nil {
			return fmt.Errorf("reset %s: %w", f.whole, err)
		}
		return nil
	}
	row := models.Setting{Name: f.whole, Value: value, UpdatedAt: now, UpdatedBy: by}
	err := tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at", "updated_by"}),
	}).Create(&row).Error
	if err != nil {
		return fmt.Errorf("save %s: %w", f.whole, err)
	}
	return nil
}

// kindWords say what a setting of each kind must be sent as.
var kindWords = map[string]string{
	"text":     "text",
	"integer":  "a whole number",
	"number":   "a number",
	"boolean":  "true or false",
	"duration": "a length of time, such as 30s, 10m or 12h",
}
