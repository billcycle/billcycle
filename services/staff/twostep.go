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
	"crypto/hmac"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/twostep"
	"github.com/billcycle/billcycle/services/twostep/qr"
)

// Two-step sign-in.
//
// While Settings › Staff sign-in has it on, a password typed right opens a
// session that may do nothing but take the second step: type the code the
// person's authenticator app shows, or one of their backup codes, or, for
// somebody who has not set two-step up, set it up there and then. The
// account's lock lifts, and the sign-in is noted and recorded, only once it
// is taken: a password typed right is no fresh start for somebody guessing
// codes, as every wrong code counts towards the lock wrong passwords put on
// the account.
//
// It is on for every member of staff or for none, local and directory
// alike. Turning it off keeps each person's key and backup codes, so that
// turning it on again asks nobody to set it up afresh; a session opened
// before it was turned on goes on as it was, and offers to set it up.

// The actions the trail records for two-step sign-in.
const (
	// ActionTwoStepSetUp is somebody setting two-step sign-in up: at a
	// sign-in, or on a new phone from their profile.
	ActionTwoStepSetUp = "staff.two_step_set_up"
	// ActionBackupCodesMade is somebody making themselves ten new backup
	// codes, which end the ones before.
	ActionBackupCodesMade = "staff.backup_codes_made"
	// ActionTwoStepReset is somebody's two-step sign-in reset for a lost
	// phone, by an Admin or on the server.
	ActionTwoStepReset = "staff.two_step_reset"
)

// What a session opened with the password alone has yet to do, while
// two-step sign-in is on (Principal.Needs).
const (
	// NeedsCode is a code from the app, or a backup code.
	NeedsCode = "code"
	// NeedsSetUp is setting two-step sign-in up, by somebody who has not.
	NeedsSetUp = "set_up"
)

// twoStepSetting is the setting that turns two-step sign-in on, by its
// whole name, whose stamp says since when it is on and who turned it on.
const twoStepSetting = "signin.two_step"

// setUpLasts is how long a set-up begun may be finished in: long enough to
// find the phone and install an app, and no longer, as the key it showed was
// on a screen.
const setUpLasts = time.Hour

// Keys seal each member of staff's two-step key and the set-ups begun, and
// hash their backup codes (services/secrets).
type Keys interface {
	SealTwoStep(key []byte, staff uint64) (string, error)
	OpenTwoStep(sealed string, staff uint64) ([]byte, error)
	SealSetUp(plain []byte, staff, session uint64) (string, error)
	OpenSetUp(sealed string, staff, session uint64) ([]byte, error)
	HashBackupCode(staff uint64, code string) string
}

// ownKeys are keys for a service given none, made afresh from a random
// secret: what they seal opens only while the service runs. They are for a
// test, and for the command line, which seals nothing.
func ownKeys() Keys {
	secret := make([]byte, secrets.MinKeySize)
	_, _ = rand.Read(secret)
	// New refuses only a key shorter than MinKeySize.
	k, _ := secrets.New(secret)
	return k
}

// Needs is what p's session has yet to do before anything else: NeedsCode,
// NeedsSetUp, or "" for nothing.
func (p *Principal) Needs() string {
	switch {
	case !p.Session.NeedsTwoStep:
		return ""
	case p.Staff.HasTwoStep():
		return NeedsCode
	}
	return NeedsSetUp
}

// TwoStep is two-step sign-in as it stands for somebody signed in, for the
// pages that say so.
type TwoStep struct {
	// On is whether it is on for all staff. Since and By are when it was
	// turned on and by whom, as Settings › Staff sign-in recorded it; zero
	// while it is off.
	On    bool
	Since time.Time
	By    string
	// SetUp is whether they have set it up, and BackupCodesLeft how many of
	// their backup codes still work.
	SetUp           bool
	BackupCodesLeft int
}

// TwoStepOf is two-step sign-in as it stands for p.
func (s *Service) TwoStepOf(ctx context.Context, p *Principal) (TwoStep, error) {
	out := TwoStep{On: s.policy().TwoStep, SetUp: p.Staff.HasTwoStep()}
	if st, ok := s.settings.Stamp(twoStepSetting); ok && out.On {
		out.Since, out.By = st.At, st.By
	}
	if !out.SetUp {
		return out, nil
	}
	var left int64
	if err := s.db.WithContext(ctx).Model(&models.BackupCode{}).
		Where("staff_id = ? AND used_at IS NULL", p.Staff.ID).Count(&left).Error; err != nil {
		return TwoStep{}, fmt.Errorf("count the backup codes left: %w", err)
	}
	out.BackupCodesLeft = int(left)
	return out, nil
}

// TypeCode takes the code p's authenticator app shows, in a session opened
// with the password while two-step sign-in is on, and lets the session in.
//
// The step the code was made in is kept, in the transaction that lets the
// session in, before it does: a code works once, and no code of an earlier
// step works after it, so one read over a shoulder, or sent twice, is of no
// use. A wrong code counts towards the account's lock as a wrong password
// does, and against the address it came from; text that is not six digits
// is said to be so, and counts for nothing, as a slip of the keyboard is no
// guess. Neither does a code used already, which only its owner could type.
func (s *Service) TypeCode(ctx context.Context, p *Principal, typed string, client Client) (*Principal, error) {
	if p.Needs() != NeedsCode {
		return nil, notWaiting()
	}
	if err := s.tooManyFrom(client); err != nil {
		return nil, err
	}
	now := s.now()
	if err := s.refuseLocked(&p.Staff, now); err != nil {
		return nil, err
	}
	key, err := s.keys.OpenTwoStep(*p.Staff.TwoStepSecret, p.Staff.ID)
	if err != nil {
		s.log.Error("a two-step key cannot be opened, as when SECRET_KEY has changed: an Admin can reset the "+
			"account's two-step sign-in", "username", p.Staff.Username, "error", err)
		return nil, err
	}
	step, err := twostep.Check(key, typed, now, p.Staff.TwoStepLastStep)
	switch {
	case errors.Is(err, twostep.ErrNotACode):
		return nil, notACode()
	case errors.Is(err, twostep.ErrUsedCode):
		return nil, usedCode()
	case err != nil:
		return nil, s.wrongCode(ctx, p, client, "That code is not right. Check your authenticator app and try again.")
	}
	details := map[string]any{"two_step": NeedsCode}
	return s.letIn(ctx, p, now, details, func(tx *gorm.DB, cur *models.Staff) error {
		// Another request may have taken this step, or a later one,
		// meanwhile; and a key set up afresh, or reset, makes other codes.
		if !sameKey(cur, &p.Staff) {
			return apierr.Unauthorized("Sign in to go on.")
		}
		if cur.TwoStepLastStep >= step {
			return usedCode()
		}
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", cur.ID).
			Update("two_step_last_step", step).Error; err != nil {
			return fmt.Errorf("keep the code's step: %w", err)
		}
		cur.TwoStepLastStep = step
		return nil
	})
}

// errNoSuchCode is a backup code that is not one of the account's that
// work, which rolls back what was begun before it is counted as wrong.
var errNoSuchCode = errors.New("staff: no such backup code")

// UseBackupCode takes one of p's backup codes in place of a code from the
// app, in a session opened with the password while two-step sign-in is on,
// and lets the session in. The code never works again; the sign-in records
// how many are left. One that is not theirs, or was used, counts towards the
// account's lock as a wrong code from the app does; text that cannot be a
// backup code is said to be so, and counts for nothing.
func (s *Service) UseBackupCode(ctx context.Context, p *Principal, typed string, client Client) (*Principal, error) {
	if p.Needs() != NeedsCode {
		return nil, notWaiting()
	}
	code, ok := twostep.ReadBackupCode(typed)
	if !ok {
		return nil, apierr.Validation("A backup code is eight letters and digits, such as 7kq2-m9xd.").
			WithDetails(map[string]any{"field": "code"})
	}
	if err := s.tooManyFrom(client); err != nil {
		return nil, err
	}
	now := s.now()
	if err := s.refuseLocked(&p.Staff, now); err != nil {
		return nil, err
	}
	hash := []byte(s.keys.HashBackupCode(p.Staff.ID, code))
	details := map[string]any{"two_step": "backup_code"}
	out, err := s.letIn(ctx, p, now, details, func(tx *gorm.DB, cur *models.Staff) error {
		if !sameKey(cur, &p.Staff) {
			return apierr.Unauthorized("Sign in to go on.")
		}
		var codes []models.BackupCode
		if err := db.LockForUpdate(tx.WithContext(ctx)).Where("staff_id = ? AND used_at IS NULL", cur.ID).
			Order("id").Find(&codes).Error; err != nil {
			return fmt.Errorf("read the backup codes: %w", err)
		}
		// Every code is compared, so that how long it takes says nothing
		// of which matched.
		match := -1
		for i, c := range codes {
			if hmac.Equal([]byte(c.Hash), hash) {
				match = i
			}
		}
		if match < 0 {
			return errNoSuchCode
		}
		if err := tx.WithContext(ctx).Model(&models.BackupCode{}).Where("id = ?", codes[match].ID).
			Update("used_at", now).Error; err != nil {
			return fmt.Errorf("use the backup code: %w", err)
		}
		details["backup_codes_left"] = len(codes) - 1
		return nil
	})
	if errors.Is(err, errNoSuchCode) {
		return nil, s.wrongCode(ctx, p, client, "That is not one of your backup codes, or it has been used.")
	}
	return out, err
}

// NewTwoStep is two-step sign-in being set up, on a phone of somebody's:
// what their authenticator app is given, and the backup codes that go with
// it, shown once. None of it works until it is finished (FinishTwoStep),
// which SetUp carries to, sealed, for the browser to hold meanwhile: the
// server keeps nothing of a set-up begun.
type NewTwoStep struct {
	// Key is the app's key in groups of four, for typing in when the QR
	// code cannot be scanned, and Link the otpauth link the QR code holds,
	// drawn as SVG.
	Key  string
	Link string
	QR   string
	// BackupCodes are the ten codes that work in place of a code from the
	// app, once each, from when it is finished.
	BackupCodes []string
	// SetUp is the key and the codes, sealed for p's account in p's
	// session alone.
	SetUp string
}

// setUp is a set-up begun, as SetUp seals it.
type setUp struct {
	Key   []byte   `json:"key"`
	Codes []string `json:"codes"`
	Begun int64    `json:"begun"`
}

// BeginTwoStep makes a new key and backup codes for p, to set two-step
// sign-in up with: at a sign-in that asks for it, or on a new phone. The
// app names the business, as Settings › General names it, and p by their
// username. Until it is finished, whatever p set up before goes on working.
func (s *Service) BeginTwoStep(p *Principal) (*NewTwoStep, error) {
	if !s.policy().TwoStep {
		return nil, twoStepOff()
	}
	key, codes := twostep.NewSecret(), twostep.NewBackupCodes()
	link := twostep.Link(s.settings.Current().General.BusinessName, p.Staff.Username, key)
	// A link is never too long for a QR code: Link cuts the business's
	// name and the username to what fits.
	code, err := qr.Encode(link)
	if err != nil {
		return nil, fmt.Errorf("draw the QR code: %w", err)
	}
	// Bytes, strings and a number always marshal.
	plain, _ := json.Marshal(setUp{Key: key, Codes: codes, Begun: s.now().Unix()})
	sealed, err := s.keys.SealSetUp(plain, p.Staff.ID, p.Session.ID)
	if err != nil {
		return nil, fmt.Errorf("seal the set-up: %w", err)
	}
	return &NewTwoStep{Key: twostep.Key(key), Link: link, QR: code.SVG(), BackupCodes: codes, SetUp: sealed}, nil
}

// FinishTwoStep finishes setting two-step sign-in up with the code the
// app shows, which proves it holds the key BeginTwoStep made: that key and
// its backup codes are p's from now on, and the old phone's codes, and the
// old backup codes, stop working. A session set up at sign-in is let in,
// as typing a code would let it in. A wrong code here is a slip, not a
// guess, as the key was shown to this session, and counts for nothing.
func (s *Service) FinishTwoStep(ctx context.Context, p *Principal, sealed, typed string) (*Principal, error) {
	if !s.policy().TwoStep {
		return nil, twoStepOff()
	}
	var begun setUp
	plain, err := s.keys.OpenSetUp(sealed, p.Staff.ID, p.Session.ID)
	if err != nil || json.Unmarshal(plain, &begun) != nil || len(begun.Key) == 0 || len(begun.Codes) == 0 {
		return nil, setUpEnded()
	}
	now := s.now()
	if now.Sub(time.Unix(begun.Begun, 0)) >= setUpLasts {
		return nil, setUpEnded()
	}
	step, err := twostep.Check(begun.Key, typed, now, -1)
	switch {
	case errors.Is(err, twostep.ErrNotACode):
		return nil, notACode()
	case err != nil:
		return nil, apierr.Validation("That is not the code the app shows for this key. Check that the app was set " +
			"up with this key, and that the phone's clock is right.").WithDetails(map[string]any{"field": "code"})
	}
	key, err := s.keys.SealTwoStep(begun.Key, p.Staff.ID)
	if err != nil {
		return nil, fmt.Errorf("seal the two-step key: %w", err)
	}
	take := func(tx *gorm.DB, cur *models.Staff) error {
		// A set-up at sign-in is for somebody who has none, read again
		// under the lock: once one is set up, in another session, it is
		// that phone's code this session types. Its password alone never
		// puts a new phone in place of one.
		if p.Session.NeedsTwoStep && cur.HasTwoStep() {
			return apierr.Unauthorized("Sign in to go on.")
		}
		if err := s.keepBackupCodes(ctx, tx, cur.ID, begun.Codes, now); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", cur.ID).Updates(map[string]any{
			"two_step_secret": key, "two_step_set_at": now, "two_step_last_step": step, "updated_at": now,
		}).Error; err != nil {
			return fmt.Errorf("keep the two-step key: %w", err)
		}
		details := map[string]any{}
		if cur.HasTwoStep() {
			details["new_phone"] = true
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: p.Actor(), Action: ActionTwoStepSetUp, Details: details,
		}); err != nil {
			return err
		}
		cur.TwoStepSecret, cur.TwoStepSetAt, cur.TwoStepLastStep = &key, &now, step
		return nil
	}
	if p.Session.NeedsTwoStep {
		return s.letIn(ctx, p, now, map[string]any{"two_step": NeedsSetUp}, take)
	}
	out := *p
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		cur, err := lockStaff(ctx, tx, p.Staff.ID)
		if err != nil {
			return err
		}
		if err := take(tx, cur); err != nil {
			return err
		}
		out.Staff = *cur
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("set up two-step sign-in on a new phone", "username", out.Staff.Username)
	return &out, nil
}

// NewBackupCodes makes p ten new backup codes, shown once, which end the
// ones before, used or not.
func (s *Service) NewBackupCodes(ctx context.Context, p *Principal) ([]string, error) {
	if !s.policy().TwoStep {
		return nil, twoStepOff()
	}
	codes, now := twostep.NewBackupCodes(), s.now()
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		cur, err := lockStaff(ctx, tx, p.Staff.ID)
		if err != nil {
			return err
		}
		// Read under the lock, as an Admin may have reset it meanwhile.
		if !cur.HasTwoStep() {
			return apierr.Conflict("Set two-step sign-in up first: its backup codes come with it.")
		}
		if err := s.keepBackupCodes(ctx, tx, cur.ID, codes, now); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{Actor: p.Actor(), Action: ActionBackupCodesMade})
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("made new backup codes", "username", p.Staff.Username)
	return codes, nil
}

// TwoStepReset is somebody whose two-step sign-in was to be reset: whether
// it was, as it is only for somebody who had set it up, and how many
// sessions they had, which ended.
type TwoStepReset struct {
	Staff     models.Staff
	Reset     bool
	SignedOut int
}

// ResetTwoStep resets somebody's two-step sign-in, for a lost phone: their
// key and backup codes go, they are signed out everywhere, and they set it
// up again at their next sign-in. Nobody resets their own: they set it up on
// a new phone from their profile, with a backup code if the phone is gone.
// Nothing changes for somebody who has not set it up.
func (s *Service) ResetTwoStep(ctx context.Context, p *Principal, id uint64) (*TwoStepReset, error) {
	if id == p.Staff.ID {
		return nil, apierr.Forbidden("Set yours up on a new phone from your profile.")
	}
	return s.resetTwoStep(ctx, p.Actor(), id, nil)
}

// TwoStepFromServer resets somebody's two-step sign-in from the command
// line, as an Admin would on Team: the way back in for a lone Admin who has
// lost both their phone and their backup codes.
func (s *Service) TwoStepFromServer(ctx context.Context, username string) (*TwoStepReset, error) {
	a, err := s.byUsername(ctx, NormalizeUsername(username))
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, apierr.NotFound("Nobody has the username %q.", NormalizeUsername(username))
	}
	return s.resetTwoStep(ctx, audit.System, a.ID, map[string]any{"via": viaCommandLine})
}

// resetTwoStep resets the two-step sign-in of the account whose ID is id,
// as actor, recording details beside it.
func (s *Service) resetTwoStep(ctx context.Context, actor audit.Actor, id uint64, details map[string]any) (*TwoStepReset,
	error,
) {
	out := &TwoStepReset{}
	a, err := s.change(ctx, actor, id, func(tx *gorm.DB, a *models.Staff) (string, map[string]any, error) {
		if !a.HasTwoStep() {
			return "", nil, nil
		}
		ended, err := endOthers(ctx, tx, a.ID, 0)
		if err != nil {
			return "", nil, err
		}
		if err := tx.WithContext(ctx).Where("staff_id = ?", a.ID).Delete(&models.BackupCode{}).Error; err != nil {
			return "", nil, fmt.Errorf("end the backup codes: %w", err)
		}
		out.Reset, out.SignedOut = true, len(ended)
		a.TwoStepSecret, a.TwoStepSetAt, a.TwoStepLastStep = nil, nil, 0
		recorded := map[string]any{"signed_out": len(ended)}
		maps.Copy(recorded, details)
		return ActionTwoStepReset, recorded, nil
	})
	if err != nil {
		return nil, err
	}
	out.Staff = *a
	return out, nil
}

// TwoStepCount is how many of the staff who can sign in have set two-step
// sign-in up, and how many can sign in, for Settings › Staff sign-in to
// say. Who can sign in is every account turned on, but a directory account
// while the directory is off, or whose groups give it no role.
func (s *Service) TwoStepCount(ctx context.Context) (setUp, of int, err error) {
	var team []models.Staff
	if err := s.db.WithContext(ctx).Select("id", "source", "role", "two_step_secret").
		Where("disabled = ?", false).Find(&team).Error; err != nil {
		return 0, 0, fmt.Errorf("read the team: %w", err)
	}
	directory := s.policy().Directory
	for _, a := range team {
		if a.Source == models.SourceDirectory && (!directory || a.Role == "") {
			continue
		}
		of++
		if a.HasTwoStep() {
			setUp++
		}
	}
	return setUp, of, nil
}

// letIn lets in a session that has taken its second step, in one
// transaction: take does to the account, read under a lock, what the step
// does, and may refuse; then the lock wrong tries put on the account
// lifts, and the sign-in is noted and recorded, with details and with how
// the session was opened, and the session may do what any may.
func (s *Service) letIn(ctx context.Context, p *Principal, now time.Time, details map[string]any,
	take func(tx *gorm.DB, cur *models.Staff) error,
) (*Principal, error) {
	out := *p
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		cur, err := lockStaff(ctx, tx, p.Staff.ID)
		if err != nil {
			return err
		}
		if l := lockoutOf(cur); l.Locked(now) {
			return s.accountLocked(l.LockedUntil)
		}
		var sess models.StaffSession
		if err := tx.WithContext(ctx).Where("id = ?", p.Session.ID).First(&sess).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apierr.Unauthorized("Sign in to go on.")
			}
			return fmt.Errorf("read the session: %w", err)
		}
		if !sess.NeedsTwoStep {
			return notWaiting()
		}
		if err := take(tx, cur); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Model(&models.Staff{}).Where("id = ?", cur.ID).
			Updates(signedInColumns(now)).Error; err != nil {
			return fmt.Errorf("note the sign-in: %w", err)
		}
		if err := tx.WithContext(ctx).Model(&models.StaffSession{}).Where("id = ?", sess.ID).
			Update("needs_two_step", false).Error; err != nil {
			return fmt.Errorf("let the session in: %w", err)
		}
		if p.Session.Via == models.SourceDirectory {
			details["via"] = models.SourceDirectory
		}
		if cur.MustChoosePassword() {
			details["temporary"] = true
		}
		if err := audit.Record(ctx, tx, now, audit.Event{
			Actor: audit.Staff(cur.ID, cur.Name), Action: ActionSignedIn, Details: details,
		}); err != nil {
			return err
		}
		cur.FailedSignIns, cur.LastFailedSignInAt, cur.LockedUntil, cur.LastSignInAt = 0, nil, nil, &now
		out.Staff, out.Session.NeedsTwoStep = *cur, false
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.Info("signed in to admin with two-step sign-in", "username", out.Staff.Username, "step", details["two_step"])
	return &out, nil
}

// keepBackupCodes ends an account's backup codes and keeps codes in their
// place, as keyed hashes of the codes as ReadBackupCode reads them, in tx.
func (s *Service) keepBackupCodes(ctx context.Context, tx *gorm.DB, staffID uint64, codes []string, now time.Time) error {
	if err := tx.WithContext(ctx).Where("staff_id = ?", staffID).Delete(&models.BackupCode{}).Error; err != nil {
		return fmt.Errorf("end the backup codes: %w", err)
	}
	rows := make([]models.BackupCode, 0, len(codes))
	for _, c := range codes {
		code, _ := twostep.ReadBackupCode(c)
		rows = append(rows, models.BackupCode{StaffID: staffID, Hash: s.keys.HashBackupCode(staffID, code), CreatedAt: now})
	}
	if err := tx.WithContext(ctx).Create(&rows).Error; err != nil {
		return fmt.Errorf("keep the backup codes: %w", err)
	}
	return nil
}

// wrongCode counts a wrong code, from the app or a backup code, against p's
// account and the address it came from, as a wrong password is counted
// (failed), and answers it: says so, with the lock wrong tries put on an
// account, or that the account is locked now.
func (s *Service) wrongCode(ctx context.Context, p *Principal, client Client, says string) error {
	if answer := s.failed(ctx, p.Staff.ID, p.Staff.Username, client); !isWrongPassword(answer) {
		return answer
	}
	l := s.lock()
	return apierr.TwoStepCodeWrong("%s", says).
		WithDetails(map[string]any{"tries": l.Tries, "minutes": int(l.For / time.Minute)})
}

// refuseLocked answers while wrong tries have locked an account, as SignIn
// does: by the account's own lock, or by the one kept in memory while the
// database would not count them.
func (s *Service) refuseLocked(a *models.Staff, now time.Time) error {
	if l := lockoutOf(a); l.Locked(now) {
		return s.accountLocked(l.LockedUntil)
	}
	if l := s.unknown.Get(a.Username); l.Locked(now) {
		return s.accountLocked(l.LockedUntil)
	}
	return nil
}

// sameKey reports whether an account read now has the two-step key it had
// when the request began.
func sameKey(now, then *models.Staff) bool {
	return now.TwoStepSecret != nil && then.TwoStepSecret != nil && *now.TwoStepSecret == *then.TwoStepSecret
}

// signedInColumns are what letting somebody in writes to their account: the
// lock lifted, and when.
func signedInColumns(now time.Time) map[string]any {
	updates := lockoutColumns(password.Lockout{})
	updates["last_sign_in_at"], updates["updated_at"] = now, now
	return updates
}

// notWaiting is the answer to a code, or a set-up, for a session that is
// not waiting for one: it typed its code already, or was opened without.
func notWaiting() error {
	return apierr.Conflict("This session is not waiting for a code.")
}

// notACode is the answer to text that cannot be a code from the app.
func notACode() error {
	return apierr.Validation("Type the 6 digits your authenticator app shows.").
		WithDetails(map[string]any{"field": "code"})
}

// usedCode is the answer to a code that was taken already: the app's next
// one works.
func usedCode() error {
	return apierr.Validation("That code has been used. Type the next one your app shows.").
		WithDetails(map[string]any{"field": "code", "used": true})
}

// twoStepOff is the answer to setting two-step sign-in up, or making backup
// codes, while it is off: the profile offers neither then, and this answers
// a page opened before it was turned off.
func twoStepOff() error {
	return apierr.Conflict("Two-step sign-in is off. An Admin turns it on in Settings › Staff sign-in.")
}

// setUpEnded is the answer to finishing a set-up that cannot be finished:
// begun too long ago, in another session, or never.
func setUpEnded() error {
	return apierr.Conflict("That set-up has ended. Start again for a new key.").
		WithDetails(map[string]any{"field": "set_up"})
}
