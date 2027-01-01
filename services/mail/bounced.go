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

package mail

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// A mail server that takes an email answers only for itself. When a server
// further on will not have it, because the mailbox is full, say, or is no
// more, a notice comes back by email, hours or days later, to the address
// the email was sent from. services/bounces reads those notices and tells
// Bounced of each, so that an email nobody got does not stay among those
// that were sent.

// Bounce is what a mail server's notice says of an email.
type Bounce struct {
	// MessageID is the Message-ID the email went with, which is how the
	// notice says which it is about.
	MessageID string
	// Address is who it could not be delivered to, as the notice has it: at
	// times another than it was sent to, which that one forwards to. "" for
	// a notice that does not say.
	Address string
	// Reply is what the server that would not have it said, such as "552
	// 5.2.2 Mailbox full"; "" for a notice that does not say.
	Reply string
	// Delayed is whether the email is still being tried, rather than given
	// up on.
	Delayed bool
	// At is when the notice came.
	At time.Time
}

// noReason is what is said of an email that came back without why.
const noReason = "it was sent back without saying why"

// Bounced records what b says of the email it names: one that could not be
// delivered is failed from then on, for staff to deal with as they do any
// other failure, and one that is only late has that in its history. It
// reports whether it recorded anything: a notice is read more than once, by
// each instance and again after a restart, and one about an email that is
// none of BillCycle's, or that has failed already, says nothing new.
func (s *Service) Bounced(ctx context.Context, b Bounce) (bool, error) {
	if b.MessageID == "" {
		return false, nil // an email not sent yet has none
	}
	var e models.Email
	recorded := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		recorded = false
		err := db.LockForUpdate(tx).Select("id", "template", "status", "to_address", "sent_at").
			Where("message_id = ? AND status = ?", b.MessageID, models.EmailSent).Order("id").Take(&e).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the email a notice names: %w", err)
		}
		attempt := models.EmailAttempt{EmailID: e.ID, AttemptedAt: noticeAt(b.At, e.SentAt),
			Result: models.AttemptBounced, Reply: b.said(e.ToAddress)}
		// The email is written to for a delay as well, so that of two
		// servers of a cluster recording one notice at once, one is made to
		// look again, and finds it recorded.
		updates := map[string]any{"updated_at": s.now().UTC()}
		if b.Delayed {
			attempt.Result = models.AttemptDelayed
			var same int64
			if err := tx.Model(&models.EmailAttempt{}).Where("email_id = ? AND result = ? AND attempted_at = ?",
				e.ID, attempt.Result, attempt.AttemptedAt).Count(&same).Error; err != nil {
				return fmt.Errorf("read email %d's history: %w", e.ID, err)
			}
			if same > 0 {
				return nil
			}
		} else {
			updates["status"], updates["bounced_at"] = models.EmailFailed, attempt.AttemptedAt
			updates["last_error"] = attempt.Reply
		}
		if err := tx.Model(&models.Email{}).Where("id = ?", e.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("record that email %d came back: %w", e.ID, err)
		}
		if err := tx.Create(&attempt).Error; err != nil {
			return fmt.Errorf("record in its history that email %d came back: %w", e.ID, err)
		}
		recorded = true
		return nil
	})
	if err != nil {
		return false, err
	}
	if recorded {
		s.log.Warn("a mail server wrote back about an email", "id", e.ID, "template", e.Template,
			"delayed", b.Delayed, "said", b.said(e.ToAddress))
	}
	return recorded, nil
}

// said is what b's server said, after the address it said it of when that is
// not to, where the email was sent.
func (b Bounce) said(to string) string {
	reply := b.Reply
	if reply == "" {
		reply = noReason
	}
	if b.Address != "" && !strings.EqualFold(b.Address, to) {
		reply = b.Address + ": " + reply
	}
	return clipped(reply)
}

// noticeAt is when a notice came, for an email's history: to the second, as
// every engine keeps the same, and never before the email went, however the
// mail server's clock runs.
func noticeAt(at time.Time, sent *time.Time) time.Time {
	at = at.UTC().Truncate(time.Second)
	if sent != nil && at.Before(*sent) {
		return sent.UTC()
	}
	return at
}
