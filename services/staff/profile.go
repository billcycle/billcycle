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

package staff

import (
	"context"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// Profile is what somebody changes about themselves on their profile.
type Profile struct {
	Name  string
	Email string
	// TimeZone is the zone admin shows them its times in, by its IANA name,
	// or "" for the business's. Nil leaves it as it is.
	TimeZone *string
	// Language is the language admin and what is emailed to them are in, or
	// "" for none chosen. Nil leaves it as it is.
	Language *string
}

// UpdateProfile changes p's name and email, and the time zone and language
// admin is in for them. The username is not theirs to change: it is what they
// sign in with, and what others know them by. Nor are the name and email of
// a directory account, whose zone and language are all it changes here.
//
// Another email address needs the password typed lately, as what is sent
// there can choose a new one: a session left open does not say where that
// goes. A new name, another zone or another language is theirs to change as
// they are.
func (s *Service) UpdateProfile(ctx context.Context, p *Principal, in Profile) (*models.Staff, error) {
	name, email := strings.TrimSpace(in.Name), strings.TrimSpace(in.Email)
	// What the directory says of somebody is not held to what may be typed
	// here: it may have no email for them, which is no reason to keep them
	// from choosing their zone or their language.
	if p.Staff.Source != models.SourceDirectory {
		var err error
		if name, err = cleanName(name); err != nil {
			return nil, err
		}
		if email, err = cleanEmail(email); err != nil {
			return nil, err
		}
	}
	zone, err := cleanZone(in.TimeZone)
	if err != nil {
		return nil, err
	}
	language, err := cleanLanguage(in.Language)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var out *models.Staff
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		a, err := lockStaff(ctx, tx, p.Staff.ID)
		if err != nil {
			return err
		}
		next := *a
		switch {
		case a.Source != models.SourceDirectory:
			next.Name, next.Email = name, email
		case strings.TrimSpace(a.Name) != name || strings.TrimSpace(a.Email) != email:
			return apierr.Conflict("Your name and email are the directory's, and are changed there.")
		}
		if next.Email != a.Email {
			if err := s.RequireRecent(p); err != nil {
				return err
			}
		}
		if zone != nil {
			next.TimeZone = *zone
		}
		if language != nil {
			next.Language = *language
		}
		var changes []map[string]any
		for _, c := range []struct{ field, before, after string }{
			{"name", a.Name, next.Name}, {"email", a.Email, next.Email}, {"time_zone", a.TimeZone, next.TimeZone},
			{"language", a.Language, next.Language},
		} {
			if c.before != c.after {
				changes = append(changes, map[string]any{"field": c.field, "before": c.before, "after": c.after})
			}
		}
		out = &next
		if len(changes) == 0 {
			return nil
		}
		next.UpdatedAt = now
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", a.ID).Updates(map[string]any{
			"name": next.Name, "email": next.Email, "time_zone": next.TimeZone, "language": next.Language,
			"updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("save the profile: %w", err)
		}
		// Recorded under the name they had when they made the change, so
		// the entry reads right beside the ones before it.
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: p.Actor(), Action: ActionProfileChanged, Details: map[string]any{"changes": changes},
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Notices are the emails to staff somebody can turn off for themselves:
// Quotes, the one telling them a customer approved or declined a quote, and
// Autopay, the one telling them autopay stopped after its last try failed.
// Each goes to Admins and Billing alone.
type Notices struct {
	Quotes  bool
	Autopay bool
}

// NoticesOf are the notices a gets, as their profile shows them.
func NoticesOf(a *models.Staff) Notices {
	return Notices{Quotes: !a.QuoteNoticesOff, Autopay: !a.AutopayNoticesOff}
}

// SetNotices turns the notices of whoever p is on and off, as in says, and
// returns their account as it then is. It is theirs alone, so the trail is
// not told: what reaches a person's own inbox is nobody else's business.
func (s *Service) SetNotices(ctx context.Context, p *Principal, in Notices) (*models.Staff, error) {
	now := s.now()
	var out *models.Staff
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		a, err := lockStaff(ctx, tx, p.Staff.ID)
		if err != nil {
			return err
		}
		out = a
		if NoticesOf(a) == in {
			return nil
		}
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", a.ID).Updates(map[string]any{
			"quote_notices_off": !in.Quotes, "autopay_notices_off": !in.Autopay, "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("save the notices: %w", err)
		}
		a.QuoteNoticesOff, a.AutopayNoticesOff, a.UpdatedAt = !in.Quotes, !in.Autopay, now
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// cleanName is a person's name as it is kept: without spaces around it, and
// not empty.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", apierr.Validation("A name is needed.").WithDetails(map[string]any{"field": "name"})
	case len(name) > 255 || !utf8.ValidString(name):
		return "", apierr.Validation("That name is too long.").WithDetails(map[string]any{"field": "name"})
	}
	return name, nil
}

// cleanEmail is an email address as it is kept: one address, on its own,
// which is where notices and password resets go.
func cleanEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	bad := apierr.Validation("That is not an email address.").WithDetails(map[string]any{"field": "email"})
	if email == "" {
		return "", apierr.Validation("An email address is needed.").WithDetails(map[string]any{"field": "email"})
	}
	// ParseAddress takes a name and an address ("Lee <lee@…>") too; only the
	// address on its own is kept, so it must be all that was typed.
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > models.MaxToAddress || !strings.Contains(email[strings.LastIndexByte(email, '@')+1:], ".") {
		return "", bad
	}
	return email, nil
}

// cleanZone is the time zone somebody chose to see times in, as it is kept:
// one the server knows by its name, as the business's own must be, or "" for
// the business's. Nil, for none chosen, stays nil.
func cleanZone(zone *string) (*string, error) {
	if zone == nil {
		return nil, nil
	}
	name := strings.TrimSpace(*zone)
	if name != "" && !settings.IsZone(name) {
		return nil, apierr.Validation("The time zone must be one by its name, such as America/New_York.").
			WithDetails(map[string]any{"field": "time_zone"})
	}
	return &name, nil
}

// cleanLanguage is the language somebody chose to read admin in, as it is
// kept: one BillCycle writes in, or "" for none chosen. Nil, for nothing
// said of it, stays nil.
func cleanLanguage(language *string) (*string, error) {
	if language == nil {
		return nil, nil
	}
	name := strings.TrimSpace(*language)
	if name != "" && !slices.Contains(utils.Languages(), name) {
		return nil, apierr.Validation("%q is not a language BillCycle writes in.", name).
			WithDetails(map[string]any{"field": "language"})
	}
	return &name, nil
}
