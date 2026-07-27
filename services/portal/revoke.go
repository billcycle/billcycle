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

package portal

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/links"
)

// ActionLinksRevoked is every link in emails stopped at once, from Settings
// › Customer portal, with why and how many.
const ActionLinksRevoked = "portal.links_revoked"

// maxWhy is how long the reason for revoking every link may be, in
// characters: a sentence or two, as Activity shows it.
const maxWhy = 500

// Revoked is every link in emails stopped at once: when, by whom, and how
// many of each kind stopped, the links to invoices, quotes and receipts, and
// the sign-in links not yet used.
type Revoked struct {
	At          time.Time
	By          string
	Links       int64
	SignInLinks int64
}

// RevokeEveryLink stops at once, as by, a member of staff, did for the reason
// given, which is required, every link sent so far that opens something
// without signing in: each link to an invoice, a quote or a receipt that
// might still open it (links.RevokeAll), and each sign-in link not used yet,
// whether asked for, sent by staff, an invitation or one to turn on
// autopay, which ends now. Whoever opens one is told it has run out, and
// offered a fresh one where the page offers one once a link runs out: an
// invoice's or a quote's, by email to the address it went to, and a sign-in
// link's, by asking. A receipt's link has no fresh one.
//
// Nobody is signed out: a session is no link, and a customer signed in is
// the person the links were for. Links made after work as usual. Activity
// records it, with why and how many stopped, in the transaction that stops
// them.
func (s *Service) RevokeEveryLink(ctx context.Context, by audit.Actor, reason string) (Revoked, error) {
	why := strings.TrimSpace(reason)
	switch {
	case why == "":
		return Revoked{}, apierr.Validation("Say why every link is revoked.").WithDetails(map[string]any{"field": "reason"})
	case utf8.RuneCountInString(why) > maxWhy:
		return Revoked{}, apierr.Validation("Say why in %d characters at most.", maxWhy).
			WithDetails(map[string]any{"field": "reason"})
	}
	out := Revoked{At: s.now(), By: by.Name}
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		n, err := links.RevokeAll(ctx, tx, out.At)
		if err != nil {
			return err
		}
		res := tx.WithContext(ctx).Model(&models.SignInLink{}).Where("used_at IS NULL AND expires_at > ?", out.At).
			Update("expires_at", out.At)
		if res.Error != nil {
			return fmt.Errorf("end the sign-in links: %w", res.Error)
		}
		out.Links, out.SignInLinks = n, res.RowsAffected
		return audit.Record(ctx, tx, out.At, audit.Event{Actor: by, Action: ActionLinksRevoked, Details: map[string]any{
			"reason": why, "count": n + res.RowsAffected, "links": n, "sign_in_links": res.RowsAffected,
		}})
	})
	if err != nil {
		return Revoked{}, err
	}
	s.log.Info("every link revoked", "links", out.Links, "sign_in_links", out.SignInLinks, "by", by.Name)
	return out, nil
}

// LastRevoked is when every link was last revoked, by whom, and how many
// stopped, which Settings › Customer portal says beside Revoke every link;
// nil before the first. The trail keeps it, as it keeps every time.
func (s *Service) LastRevoked(ctx context.Context) (*Revoked, error) {
	var last models.Activity
	if err := s.db.WithContext(ctx).Where("action = ?", ActionLinksRevoked).Order("occurred_at DESC").
		Order("id DESC").Limit(1).Find(&last).Error; err != nil {
		return nil, fmt.Errorf("find when every link was last revoked: %w", err)
	}
	if last.ID == 0 {
		return nil, nil
	}
	// The counts are the entry's own, written above; an entry that could not
	// be read would still say when and by whom, which is what the page asks.
	var counts struct {
		Links       int64 `json:"links"`
		SignInLinks int64 `json:"sign_in_links"`
	}
	_ = json.Unmarshal([]byte(last.Details), &counts)
	// The moment is said in UTC, as RevokeEveryLink says it: PostgreSQL's
	// driver reads it back in this server's own zone.
	return &Revoked{
		At: last.OccurredAt.UTC(), By: last.ActorName, Links: counts.Links, SignInLinks: counts.SignInLinks,
	}, nil
}
