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
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/utils"
)

// maxNote is a few paragraphs: a note is a reminder for the next person, not
// a document.
const maxNote = 4000

// excerpt is how much of a note the trail keeps: enough to know it again.
const excerpt = 120

// Notes are what staff wrote about the customer, the pinned first, then the
// newest.
func (s *Service) Notes(ctx context.Context, customerID uint64) ([]models.CustomerNote, error) {
	var notes []models.CustomerNote
	if err := s.db.WithContext(ctx).Where("customer_id = ?", customerID).
		Order("pinned DESC").Order("created_at DESC").Order("id DESC").Find(&notes).Error; err != nil {
		return nil, fmt.Errorf("read the notes: %w", err)
	}
	return notes, nil
}

// AddNote writes down a note about the customer whose address name is slug,
// by the member of staff by is.
func (s *Service) AddNote(ctx context.Context, by audit.Actor, slug, body string) (*models.CustomerNote, error) {
	body = strings.TrimSpace(body)
	switch {
	case body == "":
		return nil, invalid("body", "Write the note first.")
	case !utf8.ValidString(body):
		return nil, invalid("body", "That is not text.")
	case len(body) > maxNote:
		return nil, invalid("body", "That note is too long: %d characters at most.", maxNote)
	case by.ID == nil:
		return nil, apierr.Forbidden("Only a member of staff writes notes.")
	}
	var n models.CustomerNote
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := find(ctx, tx, slug, false)
		if err != nil {
			return err
		}
		now := s.now()
		n = models.CustomerNote{CustomerID: c.ID, AuthorID: *by.ID, AuthorName: by.Name, Body: body, CreatedAt: now}
		if err := tx.WithContext(ctx).Create(&n).Error; err != nil {
			return fmt.Errorf("add the note: %w", err)
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionNoteAdded, About: audit.Customer(c.ID),
			Details: map[string]any{"name": c.Name, "note": utils.Truncate(body, excerpt)},
		})
	})
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// PinNote pins a note about the customer whose address name is slug to the
// top of their notes, or lets go of it.
func (s *Service) PinNote(ctx context.Context, by audit.Actor, slug string, id uint64, pinned bool) (*models.CustomerNote, error) {
	var n models.CustomerNote
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		c, err := find(ctx, tx, slug, false)
		if err != nil {
			return err
		}
		if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id = ? AND customer_id = ?", id, c.ID).First(&n).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apierr.NotFound("%s has no note %d.", c.Name, id)
			}
			return fmt.Errorf("read the note: %w", err)
		}
		if n.Pinned == pinned {
			return nil
		}
		n.Pinned = pinned
		if err := tx.WithContext(ctx).Model(&n).Update("pinned", pinned).Error; err != nil {
			return fmt.Errorf("pin the note: %w", err)
		}
		action := ActionNoteUnpinned
		if pinned {
			action = ActionNotePinned
		}
		return audit.Record(ctx, tx, s.now(), audit.Event{
			Actor: by, Action: action, About: audit.Customer(c.ID),
			Details: map[string]any{"name": c.Name, "note": utils.Truncate(n.Body, excerpt)},
		})
	})
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// Activity is what happened with the customer, newest first: the most recent
// limit entries about them or anything of theirs.
func (s *Service) Activity(ctx context.Context, customerID uint64, limit int) ([]models.Activity, error) {
	var out []models.Activity
	if err := s.db.WithContext(ctx).Where("customer_id = ?", customerID).
		Order("occurred_at DESC").Order("id DESC").Limit(limit).Find(&out).Error; err != nil {
		return nil, fmt.Errorf("read the customer's activity: %w", err)
	}
	return out, nil
}
