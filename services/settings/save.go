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
	"bytes"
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
	// them. A setting left out stays as it is, and so does a secret sent as
	// null; a secret sent as "" is removed.
	Values map[string]json.RawMessage
	// Recent is whether the password was typed in this session lately
	// (staff.Service.RequireRecent). Without it, a change to a setting that
	// asks for it is refused, for the interface to ask for the password and
	// send the change again.
	Recent bool
	// Check, when set, is asked about a change that would be saved, with
	// the settings before and after it, and refuses it with an error: how
	// staff sign-in is saved only once the directory answers, and never so
	// as to lock out whoever saves it. It is asked last, once nothing else
	// refuses the change, so a change refused anyway costs no question of
	// anything else, and never about a change that changes nothing.
	Check func(ctx context.Context, before, after Values) error
}

// Saved is what a save changed.
type Saved struct {
	// Changed are the settings that changed, by their own names, in the order
	// admin shows them.
	Changed []string
	// Cleared are the secrets removed because the server they were typed for
	// changed, and no new one came with the change (addresses).
	Cleared []string
	// Values are the settings as they now stand.
	Values Values
}

// Preview is what an edit would make the settings, checked, without saving
// anything: what admin's Try runs against before an Admin saves. It applies
// the rules Save does, the secret that does not follow a new server among
// them, so a try cannot send a saved password anywhere a save could not.
//
// It does not ask for a recent password, as nothing is changed: a try with
// the saved password goes only to the server it was typed for.
func (s *Service) Preview(e Edit) (Values, error) {
	next, _, _, err := s.apply(s.Current(), e)
	return next, err
}

// Save changes one section's settings and applies them, here at once and on
// every other instance at its next read of the table.
//
// Settings the environment pins cannot be changed here. Sent unchanged they
// are ignored, so the interface can send the whole form; changed, they are
// refused. A setting that asks for a recent password is changed only with
// e.Recent. A secret bound to a server is removed when the server changes and
// no new secret comes with it (see addresses).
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
	next, changed, cleared, err := s.apply(cur, e)
	if err != nil {
		return Saved{}, err
	}
	if len(changed) == 0 {
		return Saved{Values: cur}, nil
	}
	// Asked after the checks, so that a change that would be refused anyway
	// says why before the password is asked for.
	if !e.Recent && slices.ContainsFunc(changed, func(f field) bool { return f.recent }) {
		return Saved{}, apierr.RecentSignInRequired("For this, type your password again.")
	}
	if e.Check != nil {
		if err := e.Check(ctx, cur, next); err != nil {
			return Saved{}, err
		}
	}

	now := s.now().UTC()
	names := make([]string, 0, len(changed))
	changes := make([]map[string]any, 0, len(changed))
	for _, f := range changed {
		names = append(names, f.name)
		changes = append(changes, change(f, cur, next))
	}
	details := map[string]any{"section": e.Section, "changes": changes}
	if len(cleared) > 0 {
		details["cleared"] = cleared
	}
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		for _, f := range changed {
			if err := s.keep(ctx, tx, f, next); err != nil {
				return err
			}
			if err := s.write(ctx, tx, f, next, now, e.Actor.Name); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, now, audit.Event{Actor: e.Actor, Action: ActionChanged, Details: details})
	})
	if err != nil {
		return Saved{}, fmt.Errorf("save the %s settings: %w", e.Section, err)
	}
	s.log.Info("settings saved", "section", e.Section, "changed", names, "by", e.Actor.Name)
	if err := s.reload(ctx); err != nil {
		// Saved, and every instance reads it at its next poll, this one too.
		s.log.Error("settings saved, but could not be read back; they apply at the next read", "error", err)
	}
	return Saved{Changed: names, Cleared: cleared, Values: s.Current()}, nil
}

// change is one setting's change as the Activity page records it: what it
// was and what it is. A secret's value is never recorded, only that one was
// typed or removed.
func change(f field, cur, next Values) map[string]any {
	if !f.secret {
		return map[string]any{"setting": f.name, "before": f.shown(cur), "after": f.shown(next)}
	}
	if f.text(next) == "" {
		return map[string]any{"setting": f.name, "secret": "removed"}
	}
	return map[string]any{"setting": f.name, "secret": "typed"}
}

// apply is cur with e made to it, tidied and checked, the settings that
// changed, and the secrets removed because their server changed.
func (s *Service) apply(cur Values, e Edit) (Values, []field, []string, error) {
	if !isSection(e.Section) {
		return cur, nil, nil, apierr.NotFound("There are no %s settings.", e.Section)
	}
	next := cur
	typed := map[string]bool{}
	// In order, so an edit with two mistakes is always told about the same
	// one first.
	for _, name := range slices.Sorted(maps.Keys(e.Values)) {
		f, ok := findField(e.Section, name)
		if !ok {
			return cur, nil, nil, apierr.Validation("There is no setting called %s here.", name).
				WithDetails(map[string]any{"setting": name})
		}
		raw := e.Values[name]
		if f.secret && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			// Kept: the interface never has it to send back.
			continue
		}
		var probe Values
		if err := f.setJSON(&probe, raw); err != nil {
			return cur, nil, nil, apierr.Validation("%s must be %s.", name, kindWords[f.kind()]).
				WithDetails(map[string]any{"setting": name})
		}
		probe = tidy(probe)
		if f.required && f.text(probe) == "" {
			return cur, nil, nil, invalid(f.section, f.name, "%s cannot be empty.")
		}
		if variable := s.opts.Pins[f.whole]; variable != "" {
			// Sent unchanged, as the whole form is: nothing to do.
			if f.text(probe) == f.text(cur) {
				continue
			}
			return cur, nil, nil, apierr.Pinned("%s is set by %s on the server, and can only be changed there.", name, variable).
				WithDetails(map[string]any{"setting": name, "variable": variable})
		}
		f.copySetting(&next, probe)
		typed[f.whole] = true
	}
	next = tidy(next)

	// A kept secret goes only to the server it was typed for.
	var cleared []string
	for _, secret := range slices.Sorted(maps.Keys(addresses)) {
		sf, _ := findWhole(secret)
		if sf.section != e.Section || typed[secret] || s.opts.Pins[secret] != "" || sf.text(next) == "" {
			continue
		}
		moved := slices.ContainsFunc(addresses[secret], func(where string) bool {
			af, _ := findWhole(where)
			return af.text(next) != af.text(cur)
		})
		if moved {
			sf.copySetting(&next, Values{})
			cleared = append(cleared, sf.name)
		}
	}

	if err := check(e.Section, next); err != nil {
		// A secret removed with its server, and asked for by the check, is
		// told about as what it is: typed for the server before.
		if ae, ok := apierr.As(err); ok {
			if name, _ := ae.Details["setting"].(string); slices.Contains(cleared, name) {
				return cur, nil, nil, invalid(e.Section, name, "%s was typed for the server before it changed: type it again for this one.")
			}
		}
		return cur, nil, nil, err
	}
	var changed []field
	for _, f := range fieldsOf(e.Section) {
		if f.text(next) != f.text(cur) {
			changed = append(changed, f)
		}
	}
	return next, changed, cleared, nil
}

// keep keeps the file a setting that names one now names, through tx: one
// that is not there, or was uploaded for another setting, is refused beside
// the setting. A setting back to none keeps nothing, and the file it named
// stays kept, as a document sent with it may name it still.
func (s *Service) keep(ctx context.Context, tx *gorm.DB, f field, v Values) error {
	purpose, ok := pictures[f.whole]
	if !ok {
		return nil
	}
	id, _ := f.of(&v).Interface().(int)
	if id <= 0 {
		return nil
	}
	if s.opts.Files == nil {
		return fmt.Errorf("keep the file %s names: there are no files here", f.whole)
	}
	if err := s.opts.Files.Keep(ctx, tx, purpose, uint64(id)); err != nil {
		if ae, ok := apierr.As(err); ok {
			return apierr.Validation("%s", ae.Told()).WithDetails(map[string]any{"setting": f.name})
		}
		return err
	}
	return nil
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
	if f.secret {
		sealed, err := s.keys.SealSetting(value, f.whole)
		if err != nil {
			return fmt.Errorf("seal %s: %w", f.whole, err)
		}
		value = sealed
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
var kindWords = map[string]apierr.Phrase{
	"text":     "text",
	"integer":  "a whole number",
	"number":   "a number",
	"boolean":  "true or false",
	"duration": "a length of time, such as 30s, 10m or 12h",
}
