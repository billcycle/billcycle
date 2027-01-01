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

package utils

import (
	"net/mail"
	"strings"
)

// IsEmailAddress reports whether s is an email address on its own, with a
// dot in its domain. mail.ParseAddress takes "Dana <dana@…>" too, which is
// a name and an address rather than an address, and an address with no dot
// in its domain reaches nobody outside a test. Whoever keeps one trims it
// first, and checks its length against what they deliver to.
func IsEmailAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && strings.Contains(s[strings.LastIndexByte(s, '@')+1:], ".")
}

// FoldEmail is an address folded for comparing. An address's mailbox may in
// principle tell case apart, but none that bills does, so the customers keep
// each contact's folded, with a unique index on it, and the portal finds who
// is signing in by it.
func FoldEmail(address string) string { return strings.ToLower(address) }
