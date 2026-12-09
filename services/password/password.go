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

// Package password hashes and checks passwords, says whether a new one may
// be used, and locks whoever too many wrong ones are typed for: the
// passwords of staff with local accounts, and those customers choose for the
// portal.
//
// The hash is Argon2id in the PHC string form. Memory-hard is the point: a
// password here guards the business's billing, and a copy of the database
// must not be a quick way to it.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// The cost of a hash. A hash made with less is redone at the next sign-in
// (NeedsRehash), so raising one here strengthens every password as it is next
// used, with nothing to migrate.
const (
	timeCost    uint32 = 1
	memoryCost  uint32 = 64 * 1024 // KiB
	parallelism uint8  = 4
	saltLength         = 16
	keyLength   uint32 = 32
)

// The limits on a new password.
const (
	// MinLength is twelve characters, as the drawings of the first password
	// and of Staff sign-in say: long enough to be out of reach of guessing
	// at a lock after a few tries, short enough to type. No rules allow
	// fewer: the list of common passwords holds none shorter (IsCommon).
	MinLength = 12
	// MaxLength bounds the work one sign-in can ask for, in bytes.
	MaxLength = 1024
)

// Rules are what a new password is held to. Staff's follow Settings › Staff
// sign-in; customers' are always Standard.
type Rules struct {
	// MinLength is the fewest characters it may have. Fewer than the
	// package's MinLength are taken as that many.
	MinLength int
	// RefuseCommon refuses a password on the list of common and leaked
	// ones (IsCommon).
	RefuseCommon bool
}

// Standard are the rules BillCycle starts with: at least MinLength
// characters, and none of the common ones. Customers' passwords are always
// held to them, and so is the first Admin's, chosen before any setting can
// be.
var Standard = Rules{MinLength: MinLength, RefuseCommon: true}

// least is the fewest characters r allows.
func (r Rules) least() int { return max(r.MinLength, MinLength) }

// The rules a new password is held to, by the names the API gives them, so
// that the page can mark the one that was not met.
const (
	RuleLength    = "length"
	RuleTooLong   = "too_long"
	RuleBlank     = "blank"
	RuleCommon    = "common"
	RuleTemporary = "temporary"
	// RuleEmail is a password that is the address it signs in with, which
	// the caller checks, as only the caller knows the address.
	RuleEmail = "email"
)

var (
	// ErrMismatch is a password that is not the one hashed.
	ErrMismatch = errors.New("the password does not match")
	// ErrInvalidHash is a stored hash this package cannot read, which is a
	// fault in the database rather than a wrong password.
	ErrInvalidHash = errors.New("the stored password hash is not valid")
)

// Problem is a new password that breaks one of the rules.
type Problem struct {
	// Rule is one of the Rule constants.
	Rule string
	// Message says what is wrong, in words fit to show whoever chose it,
	// in English (apierr.Retold).
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Breaks is a new password that breaks rule, as format says with args.
func Breaks(rule, format string, args ...any) *Problem {
	return &Problem{Rule: rule, Message: fmt.Sprintf(format, args...)}
}

// Validate says which of the rules plain breaks as a new password, as a
// *Problem, or returns nil. That it is not the temporary password it
// replaces is the caller's to check, as only the caller knows it
// (RuleTemporary).
func (r Rules) Validate(plain string) error {
	switch n := utf8.RuneCountInString(plain); {
	case len(plain) > MaxLength:
		return Breaks(RuleTooLong, "A password can be at most %d bytes long.", MaxLength)
	case strings.TrimSpace(plain) == "":
		return Breaks(RuleBlank, "A password cannot be only spaces.")
	case n < r.least():
		return Breaks(RuleLength, "A password needs at least %d characters.", r.least())
	case r.RefuseCommon && IsCommon(plain):
		return Breaks(RuleCommon, "That password is too common: it is on a list of passwords people often use, or "+
			"that have leaked. Choose another.")
	}
	return nil
}

// Hash returns the hash to store for plain, which the rules it was chosen
// under have passed. Hash holds it only to what no rules allow (Rules with
// none set): a common password is the rules' to refuse, as they may let one
// through, and a password hashed again at sign-in was chosen under rules
// that may since have changed.
func Hash(plain string) (string, error) {
	if err := (Rules{}).Validate(plain); err != nil {
		return "", err
	}
	salt := make([]byte, saltLength)
	// Read never fails: without randomness it ends the program instead.
	_, _ = rand.Read(salt)
	key := argon2.IDKey([]byte(plain), salt, timeCost, memoryCost, parallelism, keyLength)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryCost, timeCost, parallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify checks plain against a hash Hash made, in constant time. A password
// too long to have been hashed is a mismatch, checked without hashing it, so
// nobody can make a sign-in do unbounded work.
func Verify(plain, encoded string) error {
	params, salt, want, err := decode(encoded)
	if err != nil {
		return err
	}
	if len(plain) > MaxLength {
		return ErrMismatch
	}
	got := argon2.IDKey([]byte(plain), salt, params.time, params.memory, params.parallelism, params.keyLen)
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return ErrMismatch
	}
	return nil
}

// NeedsRehash reports whether a hash was made at less than today's cost, or
// cannot be read at all.
func NeedsRehash(encoded string) bool {
	params, _, _, err := decode(encoded)
	if err != nil {
		return true
	}
	return params.memory < memoryCost || params.time < timeCost || params.parallelism < parallelism
}

// Dummy is a hash of no password anybody has, for checking a password against
// when there is no account to check it against: the answer then takes as long
// as a real check, and does not say which usernames exist. It is made the
// first time it is needed, as a hash takes a moment.
var Dummy = sync.OnceValue(func() string { return dummyOf("not a password anybody has, or ever will") })

// dummyOf is the dummy hash of phrase, which passes the rules unless the code
// is wrong. A phrase that does not stops the server rather than leave Dummy
// empty: every check against it would then find a hash it cannot read rather
// than a mismatch, and a username nobody has would be answered differently
// from one somebody has.
func dummyOf(phrase string) string {
	h, err := Hash(phrase)
	if err != nil {
		panic("password: make the dummy hash: " + err.Error())
	}
	return h
}

// hashParams are the costs a stored hash was made with.
type hashParams struct {
	memory      uint32
	time        uint32
	parallelism uint8
	keyLen      uint32
}

// decode reads a PHC string, refusing anything Hash would not have made: a
// hash that says it was made at no cost must not be believed.
func decode(encoded string) (hashParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return hashParams{}, nil, nil, ErrInvalidHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return hashParams{}, nil, nil, ErrInvalidHash
	}
	var p hashParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.parallelism); err != nil {
		return hashParams{}, nil, nil, ErrInvalidHash
	}
	// A cost of nothing is a forged or broken hash; one far above today's
	// would let a planted row make each sign-in take the server's memory.
	if p.memory == 0 || p.time == 0 || p.parallelism == 0 ||
		p.memory > 4*memoryCost || p.time > 16*timeCost || p.parallelism > 4*parallelism {
		return hashParams{}, nil, nil, ErrInvalidHash
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return hashParams{}, nil, nil, ErrInvalidHash
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(key) < 16 || len(key) > 64 {
		return hashParams{}, nil, nil, ErrInvalidHash
	}
	p.keyLen = uint32(len(key)) //nolint:gosec // between 16 and 64, checked on the line above
	return p, salt, key, nil
}
