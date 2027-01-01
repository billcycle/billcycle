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

package payments

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/utils"
)

// ActionCodeSent is a support code emailed to a customer's account owner,
// for them to read back to staff. The code read back is autopay turned on
// (ActionAutopayOn), under an agreement that says it was given with a code.
const ActionCodeSent = "payments.code_sent"

const (
	// CodeLasts is how long a support code works once it is sent.
	CodeLasts = 30 * time.Minute
	// CodeTries is how many wrong codes end one: the fifth wrong one does.
	CodeTries = 5
	// codesPerHour is how many codes staff may send one customer in an
	// hour. Each is an email to the account owner, and a phone call needs
	// one or two.
	codesPerHour = 5
)

// Codes keeps support codes as their keyed hashes (services/secrets), never
// as their digits: what is kept of one is no use to whoever reads it.
type Codes interface {
	HashCode(customer uint64, code string) string
}

// ownCodes keeps support codes under a key made for one service alone (New,
// without Codes).
type ownCodes []byte

func newOwnCodes() ownCodes { return ownCodes(rand.Text()) }

// HashCode is code's keyed hash, for the customer whose ID is customer.
func (k ownCodes) HashCode(customer uint64, code string) string {
	mac := hmac.New(sha256.New, k)
	_, _ = fmt.Fprintf(mac, "%d:%s", customer, code)
	return hex.EncodeToString(mac.Sum(nil))
}

// CodeOffer is what a support code turns a customer's autopay on with: the
// newest saved card, bank account or PayPal account autopay may charge that
// has not run out, the day it charges each invoice (the customer's own
// choice, or the day Settings › Autopay fixes for everyone: Fixed), and the
// words the customer agrees to, as Settings › Autopay words them for that
// method and day, which the agreement keeps.
type CodeOffer struct {
	Method   models.PaymentMethod
	ChargeOn string
	Fixed    bool
	Words    string
}

// codeOffer is what a support code would turn customer c's autopay on with,
// of usable, the methods autopay may charge, newest first; nil when none of
// them has not run out.
func (s *Service) codeOffer(c models.Customer, usable []models.PaymentMethod) *CodeOffer {
	today := s.Today()
	for i := range usable {
		if usable[i].ExpiredBy(today) {
			continue
		}
		day, fixed := s.chargeDay(c)
		return &CodeOffer{Method: usable[i], ChargeOn: day, Fixed: fixed, Words: s.agreementWords(c, &usable[i], "", day)}
	}
	return nil
}

// usable are customer c's saved methods autopay may charge, newest first.
func (s *Service) usable(ctx context.Context, c models.Customer) ([]models.PaymentMethod, error) {
	saved, err := s.Methods(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	out := []models.PaymentMethod{}
	for _, m := range saved {
		if s.autopayCharges(c, m.Kind) {
			out = append(out, m)
		}
	}
	return out, nil
}

// openCode is customer customerID's support code that still works at now,
// read through q, or nil when none does.
func openCode(ctx context.Context, q *gorm.DB, customerID uint64, now time.Time) (*models.SupportCode, error) {
	var code models.SupportCode
	err := q.WithContext(ctx).
		Where("customer_id = ? AND used_at IS NULL AND ended_at IS NULL AND expires_at > ?", customerID, now).
		Order("id DESC").Limit(1).Find(&code).Error
	if err != nil {
		return nil, fmt.Errorf("read customer %d's support code: %w", customerID, err)
	}
	if code.ID == 0 {
		return nil, nil
	}
	return &code, nil
}

// SendCode emails the account owner of the customer whose slug is slug a new
// support code, as by, a member of staff, asked for it: six random digits,
// which work once, for CodeLasts and CodeTries, and end any code sent
// before. Read back to staff, the code turns autopay on with what was
// offered when it was sent (EnterCode). It goes only to the address the
// customer's details have, never to one typed by staff; only while Settings
// lets staff turn autopay on with one; and only to a customer whose autopay
// charges nothing now, off or paused for whatever reason (AutopayMethodsIn),
// and who has a card or bank account it may charge.
func (s *Service) SendCode(ctx context.Context, by audit.Actor, slug string) (*StaffAutopay, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if !s.settings.Current().Autopay.SupportCode {
		return nil, apierr.SupportCodesOff("Settings › Autopay & retries does not let staff turn autopay on with a " +
			"support code.")
	}
	if err := s.autopayNotOn(ctx, s.db, c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.Email) == "" {
		return nil, apierr.NoOwnerAddress("%s has no email address for the code to go to. Add one to their details.",
			c.Name)
	}
	usable, err := s.usable(ctx, c)
	if err != nil {
		return nil, err
	}
	offer := s.codeOffer(c, usable)
	if offer == nil {
		return nil, apierr.NoAutopayMethod("%s has no saved card or bank account for autopay to charge. Only the "+
			"customer saves one, in the portal.", c.Name)
	}
	if !s.limits.Take("support-code:"+strconv.FormatUint(c.ID, 10), codesPerHour, time.Hour) {
		return nil, apierr.RateLimited("%d codes were sent to %s in the last hour. Wait a while before sending "+
			"another.", codesPerHour, c.Name)
	}
	digits, now := newCode(), s.now()
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		// The customer is locked so that two codes sent at once end one
		// another in turn. Autopay turned on meanwhile needs no code: the
		// one sent then is refused (EnterCode).
		var locked models.Customer
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&locked, c.ID).Error; err != nil {
			return fmt.Errorf("lock customer %d: %w", c.ID, err)
		}
		// A new code ends any sent before, so that only the latest email
		// can be read back.
		if err := tx.WithContext(ctx).Model(&models.SupportCode{}).
			Where("customer_id = ? AND used_at IS NULL AND ended_at IS NULL", locked.ID).
			UpdateColumn("ended_at", now).Error; err != nil {
			return fmt.Errorf("end customer %d's earlier support codes: %w", locked.ID, err)
		}
		expires := now.Add(CodeLasts)
		code := models.SupportCode{
			CustomerID: locked.ID, SentTo: locked.Email, AskedBy: utils.Truncate(by.Name, 255),
			MethodID: offer.Method.ID, ChargeOn: offer.ChargeOn, Words: offer.Words,
			Hash: s.codes.HashCode(locked.ID, digits), ExpiresAt: expires, CreatedAt: now,
		}
		if err := tx.WithContext(ctx).Create(&code).Error; err != nil {
			return fmt.Errorf("keep customer %d's support code: %w", locked.ID, err)
		}
		if s.receipts.Outbox != nil {
			at, loc := expires.In(s.zone()), locked.Locale()
			err := s.receipts.Outbox.Queue(ctx, tx, mailer.Message{
				Template: mailer.TemplateSupportCode, Language: locked.Language,
				To: mail.Address{Name: locked.Contact, Address: locked.Email}, CustomerID: &locked.ID,
				Params: map[string]any{
					"customer": locked.Name, "first": utils.FirstName(locked.Contact),
					"code": digits[:3] + " " + digits[3:], "minutes": int(CodeLasts / time.Minute),
					"until": loc.Time(at), "until_day": loc.Time(at) + ", " + loc.MonthDay(at.Format(time.DateOnly)),
					"asked_by": by.Name,
				},
				// A code that can no longer be read back is not worth
				// sending late.
				Expires: &expires,
			})
			if err != nil {
				return err
			}
		}
		details := methodDetails(offer.Method)
		details["to"], details["expires_at"] = locked.Email, expires
		return audit.Record(ctx, tx, now, audit.Event{
			Actor: by, Action: ActionCodeSent, About: audit.Customer(locked.ID), Details: details,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.AutopayFor(ctx, slug)
}

// autopayNotOn refuses to turn on the autopay of customer c, read through q,
// that charges a method of theirs now (AutopayMethodsIn), and nothing else:
// one that is paused, waiting for another method, goes on again as one that
// is off does.
func (s *Service) autopayNotOn(ctx context.Context, q *gorm.DB, c models.Customer) error {
	charged, err := s.AutopayMethodsIn(ctx, q, c)
	if err != nil {
		return err
	}
	if _, on := charged[c.ID]; on {
		return apierr.AutopayOn("Autopay is on for %s already.", c.Name)
	}
	return nil
}

// newCode is six random digits, each code as likely as any other: a random
// number is taken only below the greatest multiple of a million it can be,
// so that the remainder favours none. crypto/rand's Read never fails.
func newCode() string {
	var b [4]byte
	for {
		_, _ = rand.Read(b[:])
		if n := binary.BigEndian.Uint32(b[:]); n < 4_294_000_000 {
			return fmt.Sprintf("%06d", n%1_000_000)
		}
	}
}

// errWordsMoved rolls back a code read back after the business's words for
// what it turns on changed, which EnterCode then refuses.
var errWordsMoved = errors.New("the words changed since the code was sent")

// EnterCode turns on the autopay of the customer whose slug is slug, with the
// support code they read back to by, a member of staff: the latest one sent,
// while it works. Autopay goes on with the card or bank account and the day
// it was sent for, under an agreement that keeps the words it was sent
// with, says it was given with a code, and names by as who took it; and the
// customer is emailed that autopay is on, as from the portal.
//
// A wrong code counts against the code's tries, and the last wrong one ends
// it. A code that ran out, was ended, or was never sent says to send a new
// one, as does one whose method is gone or whose words changed since.
func (s *Service) EnterCode(ctx context.Context, by audit.Actor, slug, typed string) (*StaffAutopay, error) {
	c, err := s.customerBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	digits := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, typed)
	if len(digits) != 6 || strings.Trim(digits, "0123456789") != "" {
		return nil, invalid("code", "Type the 6 digits they read you.")
	}
	now := s.now()
	// A refusal that keeps what the try changed, a wrong code counted, is
	// answered once the transaction is committed.
	var refusal error
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		refusal = nil
		var locked models.Customer
		if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&locked, c.ID).Error; err != nil {
			return fmt.Errorf("lock customer %d: %w", c.ID, err)
		}
		if err := s.autopayNotOn(ctx, tx, locked); err != nil {
			return err
		}
		code, err := openCode(ctx, tx, locked.ID, now)
		if err != nil {
			return err
		}
		if code == nil {
			refusal = apierr.SupportCodeExpired("The code no longer works. Send a new one.")
			return nil
		}
		if !hmac.Equal([]byte(s.codes.HashCode(locked.ID, digits)), []byte(code.Hash)) {
			refusal, err = s.wrongCode(ctx, tx, *code, now)
			return err
		}
		var m models.PaymentMethod
		if err := tx.WithContext(ctx).Where("id = ? AND customer_id = ?", code.MethodID, locked.ID).Limit(1).
			Find(&m).Error; err != nil {
			return fmt.Errorf("read saved payment method %d: %w", code.MethodID, err)
		}
		if m.ID == 0 || s.named(m.Provider) == nil || m.ExpiredBy(s.Today()) ||
			!s.autopayCharges(locked, m.Kind) {
			refusal = apierr.SupportCodeExpired("The card or bank account the code was sent for can no longer be " +
				"charged. Send a new code.")
			return s.endCode(ctx, tx, code.ID, now)
		}
		if err := tx.WithContext(ctx).Model(&models.SupportCode{}).Where("id = ?", code.ID).
			UpdateColumn("used_at", now).Error; err != nil {
			return fmt.Errorf("use support code %d: %w", code.ID, err)
		}
		err = s.agree(ctx, tx, by, locked.ID, m, "", AutopayChoice{ChargeOn: code.ChargeOn, Words: code.Words}, now,
			models.AgreedByCode)
		if isCode(err, apierr.CodeWordsChanged) {
			return errWordsMoved
		}
		return err
	})
	switch {
	case errors.Is(err, errWordsMoved):
		return nil, apierr.SupportCodeExpired("What the customer agrees to has changed since the code was sent. " +
			"Send a new one.")
	case err != nil:
		return nil, err
	case refusal != nil:
		return nil, refusal
	}
	return s.AutopayFor(ctx, slug)
}

// isCode reports whether err is a client error with code.
func isCode(err error, code apierr.Code) bool {
	e, ok := apierr.As(err)
	return ok && e.Code == code
}

// wrongCode counts a wrong try at code through tx, ending it at the last,
// and is the refusal to answer with: the tries left, or that it no longer
// works.
func (s *Service) wrongCode(ctx context.Context, tx *gorm.DB, code models.SupportCode, now time.Time) (error, error) {
	tries := code.Tries + 1
	updates := map[string]any{"tries": tries}
	if tries >= CodeTries {
		updates["ended_at"] = now
	}
	if err := tx.WithContext(ctx).Model(&models.SupportCode{}).Where("id = ?", code.ID).Updates(updates).
		Error; err != nil {
		return nil, fmt.Errorf("count a wrong try at support code %d: %w", code.ID, err)
	}
	if tries >= CodeTries {
		return apierr.SupportCodeExpired("That was not the code either, and it was the last try: the code no " +
			"longer works. Send a new one."), nil
	}
	left := CodeTries - tries
	wrong := apierr.SupportCodeWrong("That is not the code. It can be tried %d more times.", left)
	if left == 1 {
		wrong = apierr.SupportCodeWrong("That is not the code. It can be tried 1 more time.")
	}
	return wrong.WithDetails(map[string]any{"field": "code", "tries_left": left}), nil
}

// endCode ends the support code with id through tx, at now.
func (s *Service) endCode(ctx context.Context, tx *gorm.DB, id uint64, now time.Time) error {
	if err := tx.WithContext(ctx).Model(&models.SupportCode{}).Where("id = ?", id).
		UpdateColumn("ended_at", now).Error; err != nil {
		return fmt.Errorf("end support code %d: %w", id, err)
	}
	return nil
}

// ClearCodes deletes the support codes that no longer work: used, ended, or
// past their time. Only their hashes were kept, and once a code cannot be
// read back nothing needs it: the agreement and Activity say what it did.
// The clean-up runs it (staff's AlsoSweep), so that Settings › Server shows
// one clean-up.
func (s *Service) ClearCodes(ctx context.Context) error {
	res := s.db.WithContext(ctx).
		Where("used_at IS NOT NULL OR ended_at IS NOT NULL OR expires_at <= ?", s.now()).
		Delete(&models.SupportCode{})
	if res.Error != nil {
		return fmt.Errorf("delete the support codes that no longer work: %w", res.Error)
	}
	if res.RowsAffected > 0 {
		s.log.Debug("deleted support codes that no longer work", "count", res.RowsAffected)
	}
	return nil
}

// CodeUsed is a customer's autopay turned on with a support code: who took
// the code, for whom, and when.
type CodeUsed struct {
	By       string
	Customer models.Customer
	At       time.Time
}

// LastCodeUsed is the last time staff turned a customer's autopay on with a
// support code, which Settings › Autopay & retries says beside the switch
// that lets them; nil before the first. The agreements keep it for good,
// where the codes are cleared away.
func (s *Service) LastCodeUsed(ctx context.Context) (*CodeUsed, error) {
	var a models.AutopayAgreement
	if err := s.db.WithContext(ctx).Where("how = ?", models.AgreedByCode).Order("agreed_at DESC").Order("id DESC").
		Limit(1).Find(&a).Error; err != nil {
		return nil, fmt.Errorf("read the last autopay turned on with a support code: %w", err)
	}
	if a.ID == 0 {
		return nil, nil
	}
	var c models.Customer
	if err := s.db.WithContext(ctx).Take(&c, a.CustomerID).Error; err != nil {
		return nil, fmt.Errorf("read customer %d: %w", a.CustomerID, err)
	}
	return &CodeUsed{By: a.AgreedBy, Customer: c, At: a.AgreedAt}, nil
}
