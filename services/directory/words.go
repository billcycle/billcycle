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

package directory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-ldap/ldap/v3"

	"github.com/billcycle/billcycle/apierr"
)

// activeDirectory is what the codes mean that Active Directory adds to its
// result 49, invalid credentials. Those that have words for the person
// themself it only gives to whoever typed the right password. The others it
// gives to anybody, whatever they typed, and to say them would tell a
// stranger who has an account: 775 for one, which says that an account is
// locked, comes back for a wrong password as well.
var activeDirectory = map[string]struct {
	means  string
	toThem apierr.Phrase
}{
	"525": {"nobody has that username", ""},
	"52e": {"the password is wrong", ""},
	"530": {"they may not sign in at this time of day",
		"The directory does not let you sign in at this time of day."},
	"531": {"they may not sign in from this computer",
		"The directory does not let you sign in from here."},
	"532": {"the password has expired",
		"Your directory password has expired. Change it where you change your work password, then sign in again."},
	"533": {"the account is turned off",
		"Your directory account is turned off. Ask whoever looks after the directory."},
	"701": {"the account has expired",
		"Your directory account has expired. Ask whoever looks after the directory."},
	"773": {"the password must be changed first",
		"Your directory password must be changed first. Change it where you change your work password, then sign in again."},
	"775": {"the account is locked", ""},
}

// subCode is what stands behind "data" when Active Directory says, for
// example, "80090308: LdapErr: DSID-0C090447, comment: AcceptSecurityContext
// error, data 52e, v4563".
func subCode(err error) string {
	_, after, _ := strings.Cut(err.Error(), ", data ")
	code, _, _ := strings.Cut(after, ",")
	return code
}

// told is what a server answered, or why it did not, as the Test shows it,
// without what it was sent that is nobody else's.
func (d *Directory) told(err error, s *server, secrets ...string) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("nothing came back on port %s in %.0f seconds", s.port, d.wait.Seconds())
	}
	return clean(answer(err), secrets...)
}

// answer is what a directory answered, in the words of its result code and
// with the number after them, "invalid credentials (LDAP 49)", and then what
// else it said. What the library says of a connection is said as it is.
func answer(err error) string {
	said, ok := errors.AsType[*ldap.Error](err)
	switch {
	case !ok:
		return cut(err.Error())
	case said.ResultCode >= ldap.ErrorNetwork:
		return cut(said.Err.Error())
	}
	text := fmt.Sprintf("%s (LDAP %d)",
		cmp.Or(strings.ToLower(ldap.LDAPResultCodeMap[said.ResultCode]), "an answer"), said.ResultCode)
	if code := subCode(said); activeDirectory[code].means != "" {
		return text + ": " + code + ", " + activeDirectory[code].means
	}
	if more := cut(said.Err.Error()); more != "" {
		text += ": " + more
	}
	return text
}

// cut is what somebody else's server said, as one line of a length that
// people read.
func cut(text string) string {
	const longest = 500
	letters := []rune(strings.Join(strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " "))
	if len(letters) > longest {
		return string(letters[:longest]) + "…"
	}
	return string(letters)
}

// brief has an error say no more than a line. Some directories say a lot.
func brief(err error) error { return briefly{err} }

type briefly struct{ error }

func (b briefly) Error() string { return cut(b.error.Error()) }
func (b briefly) Unwrap() error { return b.error }

// without takes out of an error what is for nobody's log. Some directories
// repeat what they do not take, and that can be a password, or a password
// that somebody typed as their username.
func without(err error, secrets ...string) error {
	return withoutSecrets{err, clean(err.Error(), secrets...)}
}

type withoutSecrets struct {
	error

	text string
}

func (w withoutSecrets) Error() string { return w.text }
func (w withoutSecrets) Unwrap() error { return w.error }

// clean is a text without some secrets, as they are written in it: as they
// are, in quotes, and in a filter.
func clean(text string, secrets ...string) string {
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		for _, written := range []string{secret, strings.Trim(strconv.Quote(secret), `"`), ldap.EscapeFilter(secret)} {
			text = strings.ReplaceAll(text, written, "…")
		}
	}
	return text
}
