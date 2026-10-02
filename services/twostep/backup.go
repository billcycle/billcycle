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

package twostep

import (
	"crypto/rand"
	"slices"
	"strings"
)

const (
	// backupAlphabet is what backup codes are made of: the digits 2 to 9 and
	// the lower-case letters but i, l and o. None of the 31 can be taken for
	// another, whether a code is read aloud or off paper: there is no 0 to
	// be read as o, and no 1 as l or i.
	backupAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"
	// backupCount is how many backup codes are made at a time.
	backupCount = 10
	// fairBytes is the greatest multiple of 31 a byte can be below: a random
	// byte under it, taken modulo 31, favours no character.
	fairBytes = 256 / len(backupAlphabet) * len(backupAlphabet)
)

// NewBackupCodes is ten new backup codes, in the form they are shown in
// ("7kq2-m9xd"): eight characters in two groups of four, each chosen from 31
// as likely as any other, which is close to 40 bits of chance. A code works
// once, at an account that locks after a few wrong tries. The ten are all
// different, so that each one is a code of its own to use up.
func NewBackupCodes() []string {
	codes := make([]string, 0, backupCount)
	for len(codes) < backupCount {
		if c := newBackupCode(); !slices.Contains(codes, c) {
			codes = append(codes, c)
		}
	}
	return codes
}

// newBackupCode is one backup code. crypto/rand's Read never fails.
func newBackupCode() string {
	var code [8]byte
	var b [1]byte
	for i := 0; i < len(code); {
		_, _ = rand.Read(b[:])
		if c, ok := backupChar(b[0]); ok {
			code[i] = c
			i++
		}
	}
	return string(code[:4]) + "-" + string(code[4:])
}

// backupChar is the character random byte b stands for, or false when b is
// one of the eight bytes from fairBytes up, which are drawn again: each
// character then stands for eight bytes exactly, as a support code's digits
// are drawn.
func backupChar(b byte) (byte, bool) {
	if int(b) >= fairBytes {
		return 0, false
	}
	return backupAlphabet[int(b)%len(backupAlphabet)], true
}

// ReadBackupCode is typed as a backup code, in the form NewBackupCodes gives
// ("7kq2-m9xd"), and whether it can be one: eight of the code's characters,
// read case-blind, with or without the dash, and spaces anywhere. Anything
// else is not a backup code, whatever is kept, so it is refused before any
// is looked at.
func ReadBackupCode(typed string) (string, bool) {
	plain := strings.Map(func(r rune) rune {
		switch {
		case r == ' ' || r == '-':
			return -1
		case 'A' <= r && r <= 'Z':
			return r + ('a' - 'A')
		}
		return r
	}, typed)
	if len(plain) != 8 || strings.Trim(plain, backupAlphabet) != "" {
		return "", false
	}
	return plain[:4] + "-" + plain[4:], true
}
