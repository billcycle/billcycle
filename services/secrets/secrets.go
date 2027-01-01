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

// Package secrets turns the server's one secret, SECRET_KEY, into the keys
// that seal what BillCycle keeps but must not give up to whoever copies its
// database:
//
//   - setting secrets: AES-256-GCM over the passwords and keys admin's
//     settings hold (the mail server's password, and the payment providers'
//     keys when they come), so the settings table can be read, backed up and
//     copied without giving them up;
//   - mail parameters: AES-256-GCM over what a queued email needs until it is
//     sent, such as a password reset link;
//   - two-step keys: AES-256-GCM over the key each member of staff's
//     authenticator app makes codes from, bound to their account, and over a
//     set-up begun until it is finished;
//   - and keyed hashes of the codes BillCycle checks without keeping them:
//     support codes, and staff's backup codes.
//
// The secret is expanded with HKDF into one key per purpose, so no key is ever
// used for two things. Changing SECRET_KEY makes every sealed setting
// unreadable: the server then goes on without them, and says so, until they
// are typed in again. Each is a credential its own service can replace, so a
// leak of one is answered there, and by typing the new one into admin.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// MinKeySize is the least SECRET_KEY may hold: 256 bits.
const MinKeySize = 32

// Secrets holds the keys derived from SECRET_KEY.
type Secrets struct {
	setting cipher.AEAD
	mail    cipher.AEAD
	twoStep cipher.AEAD
	links   []byte
	codes   []byte
	backup  []byte
}

// New derives the purpose keys from key.
func New(key []byte) (*Secrets, error) {
	if len(key) < MinKeySize {
		return nil, fmt.Errorf("the secret key must be at least %d bytes, got %d", MinKeySize, len(key))
	}
	setting, err := derive(key, "setting secrets")
	if err != nil {
		return nil, err
	}
	mail, err := derive(key, "mail parameters")
	if err != nil {
		return nil, err
	}
	links, err := hkdf.Key(sha256.New, key, nil, "billcycle document links v1", 32)
	if err != nil {
		return nil, fmt.Errorf("derive the key for document links: %w", err)
	}
	codes, err := hkdf.Key(sha256.New, key, nil, "billcycle support codes v1", 32)
	if err != nil {
		return nil, fmt.Errorf("derive the key for support codes: %w", err)
	}
	twoStep, err := derive(key, "two-step keys")
	if err != nil {
		return nil, err
	}
	backup, err := hkdf.Key(sha256.New, key, nil, "billcycle backup codes v1", 32)
	if err != nil {
		return nil, fmt.Errorf("derive the key for backup codes: %w", err)
	}
	return &Secrets{setting: setting, mail: mail, twoStep: twoStep, links: links, codes: codes, backup: backup}, nil
}

// derive is the cipher for one purpose. The purpose and a version are the
// HKDF info, so a key made for one can never open what another sealed.
func derive(key []byte, purpose string) (cipher.AEAD, error) {
	k, err := hkdf.Key(sha256.New, key, nil, "billcycle "+purpose+" v1", 32)
	if err != nil {
		return nil, fmt.Errorf("derive the key for %s: %w", purpose, err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, fmt.Errorf("make the cipher for %s: %w", purpose, err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("make the cipher for %s: %w", purpose, err)
	}
	return aead, nil
}

// SealSetting seals the secret a setting holds, for the setting whose whole
// name is name.
//
// The name is bound in as additional data, so a sealed value copied onto
// another setting's row does not open there: a password typed for the mail
// server cannot be moved into another setting's row and sent somewhere it was
// never typed for.
func (s *Secrets) SealSetting(value, name string) (string, error) {
	return seal(s.setting, []byte(value), "setting:"+name)
}

// OpenSetting opens what SealSetting sealed for name.
func (s *Secrets) OpenSetting(sealed, name string) (string, error) {
	b, err := open(s.setting, sealed, "setting:"+name)
	if err != nil {
		return "", fmt.Errorf("open the setting %s: %w", name, err)
	}
	return string(b), nil
}

// SealParams seals what a queued email needs until it is sent.
func (s *Secrets) SealParams(params []byte) (string, error) {
	return seal(s.mail, params, "mail-params")
}

// OpenParams opens what SealParams sealed.
func (s *Secrets) OpenParams(sealed string) ([]byte, error) {
	b, err := open(s.mail, sealed, "mail-params")
	if err != nil {
		return nil, fmt.Errorf("open an email's parameters: %w", err)
	}
	return b, nil
}

// SealWritten seals a queued email as it was written to be sent, links and
// codes in it, until it is sent: bound apart from its params, so that
// neither opens as the other.
func (s *Secrets) SealWritten(email []byte) (string, error) {
	return seal(s.mail, email, "mail-written")
}

// OpenWritten opens what SealWritten sealed.
func (s *Secrets) OpenWritten(sealed string) ([]byte, error) {
	b, err := open(s.mail, sealed, "mail-written")
	if err != nil {
		return nil, fmt.Errorf("open an email as it was written: %w", err)
	}
	return b, nil
}

// SignLink is the signature a document link carries for what it opens,
// named by what: an HMAC with a key of its own, so that a link can be checked
// and written again while the database holds none of it, and a change to what
// it names is a link that opens nothing.
func (s *Secrets) SignLink(what string) []byte {
	mac := hmac.New(sha256.New, s.links)
	mac.Write([]byte(what))
	return mac.Sum(nil)
}

// HashCode is what a support code sent for customer is kept as: an HMAC
// with a key of its own over the customer and the code's digits, in hex. The
// database alone cannot tell which of the million codes a row holds, and a
// code read back for one customer never matches another's.
func (s *Secrets) HashCode(customer uint64, code string) string {
	mac := hmac.New(sha256.New, s.codes)
	_, _ = fmt.Fprintf(mac, "%d:%s", customer, code)
	return hex.EncodeToString(mac.Sum(nil))
}

// SealTwoStep seals the key a member of staff's authenticator app makes
// codes from, for the account whose ID is staff.
//
// The account is bound in as additional data, so a key copied onto another
// account's row does not open there: whoever can write to the database
// cannot give one account the codes of another's phone.
func (s *Secrets) SealTwoStep(key []byte, staff uint64) (string, error) {
	return seal(s.twoStep, key, fmt.Sprintf("two-step:%d", staff))
}

// OpenTwoStep opens what SealTwoStep sealed for staff.
func (s *Secrets) OpenTwoStep(sealed string, staff uint64) ([]byte, error) {
	b, err := open(s.twoStep, sealed, fmt.Sprintf("two-step:%d", staff))
	if err != nil {
		return nil, fmt.Errorf("open the two-step key of staff %d: %w", staff, err)
	}
	return b, nil
}

// SealSetUp seals two-step sign-in being set up, a new key and the backup
// codes that go with it, for the browser to hold until the code the app
// shows finishes it: for the account whose ID is staff, in the session
// whose ID is session alone, so that nothing else can finish it.
func (s *Secrets) SealSetUp(plain []byte, staff, session uint64) (string, error) {
	return seal(s.twoStep, plain, fmt.Sprintf("two-step-setup:%d:%d", staff, session))
}

// OpenSetUp opens what SealSetUp sealed for staff and session.
func (s *Secrets) OpenSetUp(sealed string, staff, session uint64) ([]byte, error) {
	b, err := open(s.twoStep, sealed, fmt.Sprintf("two-step-setup:%d:%d", staff, session))
	if err != nil {
		return nil, fmt.Errorf("open a two-step set-up: %w", err)
	}
	return b, nil
}

// HashBackupCode is what a backup code of the member of staff whose ID is
// staff is kept as: an HMAC with a key of its own over the account and the
// code, as ReadBackupCode reads it, in hex, as a support code is kept
// (HashCode). The database alone cannot tell which code a row holds, and
// one account's code never matches another's.
func (s *Secrets) HashBackupCode(staff uint64, code string) string {
	mac := hmac.New(sha256.New, s.backup)
	_, _ = fmt.Fprintf(mac, "%d:%s", staff, code)
	return hex.EncodeToString(mac.Sum(nil))
}

// seal is plain sealed under a fresh nonce, which leads it, in base64: the
// settings table and the outbox keep text.
func seal(aead cipher.AEAD, plain []byte, ad string) (string, error) {
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("make a nonce: %w", err)
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, []byte(ad))), nil
}

func open(aead cipher.AEAD, sealed, ad string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, err
	}
	if len(raw) < aead.NonceSize() {
		return nil, errors.New("too short to have been sealed")
	}
	return aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], []byte(ad))
}
