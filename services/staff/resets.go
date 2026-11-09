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
	"errors"
	"fmt"
	"net/mail"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/ratelimit"
	"github.com/billcycle/billcycle/utils"
)

const (
	// A person who did not get the link asks again, and nobody needs more
	// than a few in a quarter of an hour. The bounds keep "Forgot your
	// password?" from being a way to fill somebody's inbox, or to try many
	// usernames from one network.
	resetsPerUsername = 3
	resetsPerNetwork  = 10
	resetWindow       = 15 * time.Minute
	// maxToken is longer than any token BillCycle makes, which is 43
	// characters: anything longer is not one, and is not worth a hash.
	maxToken = 100
)

// Mailer queues an email in the transaction of the change it is about
// (mail.Outbox).
type Mailer interface {
	Queue(ctx context.Context, tx *gorm.DB, m billmail.Message) error
}

// RequestReset emails a link to choose a new password to the account with
// username, when it is turned on and has an email address to send it to.
// The answer is the same whether it does or not, so the sign-in page says
// nothing of who has an account; what was done goes to the log.
//
// The bounds are counted before the account is looked for, so they too
// answer alike for a username nobody has. Making a link and queuing its email
// takes a moment that finding nobody does not, so the answer is given as
// long after it was asked for either way (utils.Evenly): the time it takes
// says no more than its words do.
func (s *Service) RequestReset(ctx context.Context, username string, client Client) error {
	username = NormalizeUsername(username)
	if username == "" {
		return apierr.Validation("Type your username.").WithDetails(map[string]any{"field": "username"})
	}
	if client.IP != "" && !s.limits.Take("staff-reset:addr:"+ratelimit.Network(client.IP), resetsPerNetwork, resetWindow) {
		return apierr.RateLimited("Too many reset links have been asked for from your network. Try again in a few minutes.")
	}
	return utils.Evenly(ctx, s.wait, func() error { return s.requestReset(ctx, username) })
}

// requestReset sends the reset link asked for to the account with username,
// where there is one to send it to (RequestReset).
func (s *Service) requestReset(ctx context.Context, username string) error {
	if len(username) > maxUsername {
		return nil // nobody has one so long
	}
	if !s.limits.Take("staff-reset:user:"+username, resetsPerUsername, resetWindow) {
		s.log.Warn("password reset not sent: asked for too often", "username", username)
		return nil
	}
	a, err := s.byUsername(ctx, username)
	if err != nil {
		return err
	}
	if why := cannotReset(a); why != "" {
		s.log.Info("password reset asked for, and not sent", "username", username, "why", why)
		return nil
	}
	return s.sendReset(ctx, a, audit.System, "")
}

// cannotReset is why a reset link asked for would not be sent to a, or "".
func cannotReset(a *models.Staff) string {
	switch {
	case a == nil:
		return "nobody has the username"
	case a.Disabled:
		return "the account is turned off"
	case a.Source == models.SourceDirectory:
		return "the account signs in with the directory"
	case a.Email == "":
		return "the account has no email address"
	}
	return ""
}

// SendReset emails somebody, from an Admin on Team, a link to choose a new
// password. Unlike a temporary password, it signs nobody out until it is
// used, and nobody but its owner ever knows the password chosen.
func (s *Service) SendReset(ctx context.Context, p *Principal, id uint64) (*models.Staff, error) {
	if id == p.Staff.ID {
		return nil, apierr.Forbidden("Change your own password on your profile.")
	}
	var a models.Staff
	if err := s.db.WithContext(ctx).First(&a, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apierr.NotFound("There is no such member of staff.")
		}
		return nil, fmt.Errorf("read the account: %w", err)
	}
	switch {
	case a.Source == models.SourceDirectory:
		return nil, FromTheDirectory(&a, "Their password is the directory's, so it is reset there.")
	case a.Disabled:
		return nil, apierr.Conflict("%s is turned off. Turn them on first.", a.Name)
	case a.Email == "":
		return nil, apierr.Conflict("%s has no email address to send it to. Set a temporary password for them instead.", a.Name)
	}
	if err := s.sendReset(ctx, &a, p.Actor(), p.Staff.Name); err != nil {
		return nil, err
	}
	return &a, nil
}

// sendReset makes a link for a and queues the email that carries it, in one
// transaction, so that there is never a link without its email, or an email
// with a link that does not work. by is the Admin who sent it, or "".
func (s *Service) sendReset(ctx context.Context, a *models.Staff, actor audit.Actor, by string) error {
	if s.mailer == nil {
		return errors.New("send a reset link: the service has no mailer")
	}
	token := utils.NewToken()
	// A link keeps the time it was sent with, whatever the settings say
	// after: the email says when it stops working.
	now, lasts := s.now(), s.policy().ResetLinkLasts
	expires := now.Add(lasts)
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		if err := tx.WithContext(ctx).Create(&models.PasswordReset{
			StaffID: a.ID, TokenHash: utils.HashToken(token), SentBy: by, CreatedAt: now, ExpiresAt: expires,
		}).Error; err != nil {
			return fmt.Errorf("make a reset link: %w", err)
		}
		// Staff have no language of their own yet, so it is in English, the
		// one BillCycle writes in. It expires with the link: a link that ran
		// out before the email could go is not sent at all.
		if err := s.mailer.Queue(ctx, tx, billmail.Message{
			Template: billmail.TemplatePasswordReset,
			To:       mail.Address{Name: a.Name, Address: a.Email},
			StaffID:  &a.ID,
			Params: map[string]any{
				"name": a.Name, "username": a.Username, "link": s.resetURL + "#" + token,
				"minutes": int(lasts / time.Minute), "by": by,
			},
			Expires: &expires,
		}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: actor, Action: ActionResetSent, Details: map[string]any{"staff_id": a.ID, "name": a.Name, "to": a.Email},
		})
	})
	if err != nil {
		return err
	}
	s.log.Info("password reset link queued", "username", a.Username, "by", actor.Name)
	return nil
}

// ResetCheck is who a reset link is for, until when it works, what the new
// password is held to, and what CheckReset found of the password typed so
// far.
type ResetCheck struct {
	Staff     models.Staff
	ExpiresAt time.Time
	Rules     password.Rules
	// Common is set when the password is on the list of common and leaked
	// passwords, while common passwords are refused.
	Common bool
}

// CheckReset reads the link token came in, for the page it opens to say
// whose password it chooses and the rules it is held to, or that the link no
// longer works; and says whether plain, as typed so far, is a common
// password, for the page to tick the rules off as it goes. Reset checks
// every rule again.
func (s *Service) CheckReset(ctx context.Context, token, plain string, client Client) (ResetCheck, error) {
	r, a, err := s.resetFor(ctx, s.db, token, client, false)
	if err != nil {
		return ResetCheck{}, err
	}
	rules := s.passwordRules()
	out := ResetCheck{Staff: *a, ExpiresAt: r.ExpiresAt, Rules: rules}
	// Counted by the page, like a first password's: one too short or too
	// long to be chosen by any rules is on no list.
	if utf8.RuneCountInString(plain) >= password.MinLength && len(plain) <= password.MaxLength {
		out.Common = rules.RefuseCommon && password.IsCommon(plain)
	}
	return out, nil
}

// Reset chooses a new password with a reset link, which then works no more,
// nor does any other sent to the same person. It ends every session the
// account had, lifts a lock and replaces a temporary password: whoever has
// the email has the account, as they would by asking for a link anyway. It
// returns the account, for the sign-in page to fill in its username.
func (s *Service) Reset(ctx context.Context, token, plain string, client Client) (*models.Staff, error) {
	// The link first, so that a spent one says so before the password is
	// held to the rules, and no hash is worked for a link that is no use.
	if _, _, err := s.resetFor(ctx, s.db, token, client, false); err != nil {
		return nil, err
	}
	if err := checkNew(s.passwordRules(), plain, "password"); err != nil {
		return nil, err
	}
	hash, err := s.hash(ctx, plain)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var out *models.Staff
	var signedOut int
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		// Read again, locked: two pages using one link at once choose one
		// password between them, not two.
		r, a, err := s.resetFor(ctx, tx, token, client, true)
		if err != nil {
			return err
		}
		updates := lockoutColumns(password.Lockout{})
		updates["password_hash"], updates["password_changed_at"], updates["updated_at"] = hash, now, now
		updates["temporary_hash"], updates["temporary_set_by"] = "", ""
		updates["temporary_set_at"], updates["temporary_expires_at"], updates["temporary_used_at"] = nil, nil, nil
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", a.ID).Updates(updates).Error; err != nil {
			return fmt.Errorf("save the password: %w", err)
		}
		if err := tx.WithContext(ctx).Model(&models.PasswordReset{}).Where("staff_id = ? AND used_at IS NULL", a.ID).
			Update("used_at", now).Error; err != nil {
			return fmt.Errorf("spend the reset links: %w", err)
		}
		ended, err := endOthers(ctx, tx, a.ID, 0)
		if err != nil {
			return err
		}
		signedOut = len(ended)
		details := map[string]any{"signed_out": signedOut}
		if r.SentBy != "" {
			details["sent_by"] = r.SentBy
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.Staff(a.ID, a.Name), Action: ActionPasswordReset, Details: details,
		}); err != nil {
			return err
		}
		a.PasswordHash, a.PasswordChangedAt, a.UpdatedAt = hash, &now, now
		a.TemporaryHash, a.TemporarySetBy, a.TemporarySetAt, a.TemporaryExpiresAt, a.TemporaryUsedAt = "", "", nil, nil, nil
		a.FailedSignIns, a.LastFailedSignInAt, a.LockedUntil = 0, nil, nil
		out = a
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("chose a password with a reset link", "username", out.Username, "signed_out", signedOut)
	return out, nil
}

// resetFor is the reset a token is for and its account, read through q, and
// locked when lock is set, or the answer for a link that no longer works.
//
// A token BillCycle never made counts against the network it came from as a
// wrong password does: no guesser finds a link, but one trying is slowed as
// one trying passwords is.
func (s *Service) resetFor(ctx context.Context, q *gorm.DB, token string, client Client, lock bool,
) (*models.PasswordReset, *models.Staff, error) {
	if err := s.tooManyFrom(client); err != nil {
		return nil, nil, err
	}
	if token == "" || len(token) > maxToken {
		return nil, nil, s.resetExpired()
	}
	read := q.WithContext(ctx)
	if lock {
		read = db.LockForUpdate(read)
	}
	var r models.PasswordReset
	err := read.Where("token_hash = ?", utils.HashToken(token)).First(&r).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		s.countFrom(client)
		return nil, nil, s.resetExpired()
	case err != nil:
		return nil, nil, fmt.Errorf("read the reset link: %w", err)
	}
	var a *models.Staff
	if lock {
		a, err = lockStaff(ctx, q, r.StaffID)
	} else {
		a = new(models.Staff)
		err = q.WithContext(ctx).First(a, r.StaffID).Error
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read the account of a reset link: %w", err)
	}
	if r.UsedAt != nil || !s.now().Before(r.ExpiresAt) || a.Disabled || changedSince(a, r.CreatedAt) {
		return nil, nil, s.resetExpired()
	}
	return &r, a, nil
}

// changedSince reports whether a's password changed after t, by whatever way:
// one chosen, or a temporary one set by an Admin.
func changedSince(a *models.Staff, t time.Time) bool {
	return (a.PasswordChangedAt != nil && a.PasswordChangedAt.After(t)) ||
		(a.TemporarySetAt != nil && a.TemporarySetAt.After(t))
}

// resetExpired is the answer to a link that no longer works, however it came
// to be so, saying how long one sent now works.
func (s *Service) resetExpired() error {
	return apierr.ResetLinkExpired("This link no longer works. A reset link works once, within %s, "+
		"and not after the password has changed.", lengthSaid(s.policy().ResetLinkLasts))
}

// lengthSaid is how long a reset link works, as a sentence says it and as
// the pages and the email do: whole hours in hours, one of them as "an
// hour", and anything else in minutes.
func lengthSaid(d time.Duration) string {
	switch {
	case d == time.Hour:
		return "an hour"
	case d%time.Hour == 0:
		return fmt.Sprintf("%d hours", d/time.Hour)
	}
	return fmt.Sprintf("%d minutes", d/time.Minute)
}
