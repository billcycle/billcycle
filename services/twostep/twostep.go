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

// Package twostep is two-step sign-in's codes: the secret a member of
// staff's authenticator app keeps, the link that hands it over in a QR code,
// the six digits the app shows (TOTP, RFC 6238), and the backup codes that
// stand in for the app when a phone is lost.
//
// Any authenticator app works, so the codes are the ones every app computes
// unless it is told otherwise: HMAC-SHA-1, six digits, a new code every 30
// seconds. The package keeps nothing: sealing the secret, keeping the last
// step taken and hashing the backup codes are for whoever calls it.
package twostep

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // TOTP is HMAC-SHA-1 in every authenticator app; SHA-1's collisions do not weaken HMAC
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// digits is how long a code is, and stepSeconds how long one lasts:
	// RFC 6238's time step. Both are what an app assumes when a link does
	// not say, and the link says them as well (Link).
	digits      = 6
	stepSeconds = 30
	// secretBytes is a new secret's length: 160 bits, the length RFC 4226
	// recommends (section 4, R6).
	secretBytes = 20
)

var (
	// ErrNotACode is typed text that is not six digits, spaces aside: a
	// slip, not a guess at the code.
	ErrNotACode = errors.New("twostep: not six digits")
	// ErrWrongCode is six digits that are not the code, now or a step to
	// either side.
	ErrWrongCode = errors.New("twostep: not the code")
	// ErrUsedCode is the code of a step already taken: right, but used once
	// already, which RFC 6238 section 5.2 says must never work again.
	ErrUsedCode = errors.New("twostep: the code was used already")
)

// base32Key is how a secret is written for an app: RFC 4648 base32, which
// every app reads, in capitals and without the padding, which the link's
// format says to leave out.
var base32Key = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret is a new secret for a member of staff's authenticator app.
// crypto/rand's Read never fails.
func NewSecret() []byte {
	secret := make([]byte, secretBytes)
	_, _ = rand.Read(secret)
	return secret
}

// Key is secret as it is typed into an app that cannot scan the QR code, in
// groups of four so that it can be read off the screen
// ("GEZD GNBV GY3T QOJQ …"). Apps ignore the spaces.
func Key(secret []byte) string {
	plain := base32Key.EncodeToString(secret)
	groups := make([]string, 0, (len(plain)+3)/4)
	for i := 0; i < len(plain); i += 4 {
		groups = append(groups, plain[i:min(i+4, len(plain))])
	}
	return strings.Join(groups, " ")
}

// Code is the code an app shows at, for secret.
func Code(secret []byte, at time.Time) string {
	return totp(secret, step(at), digits)
}

// Check is the step whose code typed is, for secret, at now: the step now
// falls in, or one to either side, so that a phone whose clock is a little
// off, or a code typed just as it changed, still works (RFC 6238 section 5.2
// allows one step of delay). A step at or before last, the step of the last
// code taken, is refused, so that no code works twice; the caller keeps the
// step returned as the new last, before it lets anyone in.
//
// typed is six digits, with spaces anywhere ("482 913", as the field shows
// it); anything else is ErrNotACode. Six digits that are the code of none of
// those steps are ErrWrongCode, or ErrUsedCode when they are the code of a
// step already taken.
func Check(secret []byte, typed string, now time.Time, last int64) (int64, error) {
	code := strings.ReplaceAll(typed, " ", "")
	if len(code) != digits || strings.Trim(code, "0123456789") != "" {
		return 0, ErrNotACode
	}
	at := step(now)
	taken, used := int64(-1), false
	// Each step's code is made and compared, in the same time whatever the
	// digits, so that how long a check takes says nothing about how close a
	// guess came.
	for s := max(at-1, 0); s <= at+1; s++ {
		if subtle.ConstantTimeCompare([]byte(code), []byte(totp(secret, s, digits))) == 0 {
			continue
		}
		if s <= last {
			used = true
			continue
		}
		// Two steps share a code once in a million. Then the later step is
		// taken, so that the same digits cannot be taken again for it.
		taken = s
	}
	switch {
	case taken >= 0:
		return taken, nil
	case used:
		return 0, ErrUsedCode
	}
	return 0, ErrWrongCode
}

// step is the step at falls in: RFC 6238's T, the 30-second steps since the
// Unix epoch. A clock before 1970 is in the first: what it shows is wrong in
// any case, and step 0 is never taken.
func step(at time.Time) int64 {
	return max(at.Unix(), 0) / stepSeconds
}

// totp is the code of step s under secret, n digits long: HOTP with the
// step as its counter. Codes are six digits; RFC 6238's own examples are
// eight, which the tests check against.
func totp(secret []byte, s int64, n int) string {
	return hotp(secret, uint64(s), n) //nolint:gosec // a step is never below zero (step), so it converts as it is
}

// hotp is RFC 4226's HOTP: the code for counter under secret, n digits long.
func hotp(secret []byte, counter uint64, n int) string {
	mac := hmac.New(sha1.New, secret) //nolint:gosec // what every authenticator app computes; HMAC needs no collision resistance
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	// Dynamic truncation (RFC 4226 section 5.3): the last four bits choose
	// which four bytes are the number, less its top bit, so that it reads
	// the same signed or not.
	at := sum[len(sum)-1] & 0x0f
	number := binary.BigEndian.Uint32(sum[at:at+4]) & 0x7fffffff
	modulus := uint32(1)
	for range n {
		modulus *= 10
	}
	return fmt.Sprintf("%0*d", n, number%modulus)
}
